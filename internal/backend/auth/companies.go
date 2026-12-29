// Package auth implements registration, organizations, invitations and membership.
package auth

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	bodyLimit         = 8 << 10
	maxOwnedCompanies = 20
)

// Service holds the feature's dependencies.
type Service struct {
	cfg     kit.Config
	version string
	setup   *setupCode
	perIP   *kit.Limiter
	perUser *kit.Limiter
}

// Register installs the routes.
func Register(se *core.ServeEvent, cfg kit.Config, version string) {
	s := &Service{cfg: cfg, version: version,
		perIP: kit.NewLimiter(6*time.Second, 15), perUser: kit.NewLimiter(2*time.Second, 20)}
	g := se.Router.Group(kit.Prefix)
	g.GET("/config", kit.Handle(s.config))
	g.POST("/register", kit.Handle(s.register))
	s.setup = newSetupCode(se.App, cfg.PublicURL)
	g.POST("/setup", kit.Handle(s.runSetup))
	g.POST("/superuser/profile", kit.Handle(s.superuserProfile))
	g.POST("/companies", kit.Handle(s.createCompany))
	g.POST("/companies/{id}/delete", kit.Handle(s.deleteCompany))
	g.GET("/companies/{id}/export", kit.Handle(s.exportCompany))
	g.POST("/invitations", kit.Handle(s.createInvitation))
	g.POST("/invitations/{id}/revoke", kit.Handle(s.revokeInvitation))
	g.POST("/invitations/preview", kit.Handle(s.previewInvitation))
	g.POST("/invitations/accept", kit.Handle(s.acceptInvitation))
	g.POST("/members/share", kit.Handle(s.setSharing))
	g.PATCH("/members/{id}", kit.Handle(s.changeRole))
	g.DELETE("/members/{id}", kit.Handle(s.removeMember))
}

func (s *Service) config(e *core.RequestEvent) error {
	_, err := os.Stat(filepath.Join(s.cfg.PublicDir, "download", "MotorTownFleet.exe"))
	return e.JSON(http.StatusOK, map[string]any{
		"version": s.version, "schemaVersion": protocol.SchemaVersion, "allowRegistration": s.cfg.AllowRegistration,
		"agentDownload": err == nil, // the container image includes the matching agent
		"discord":       s.cfg.DiscordClientID != "", "discordSignup": s.cfg.DiscordSignup,
		"setupNeeded": s.setup.needed(e.App), "maxAgeHours": s.cfg.TrackRetention.Hours(), // of uploaded drives
	})
}

// Account is used by registration and by invitations.
type Account struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

// CreateUser creates an ordinary account.
func CreateUser(app core.App, a Account) (*core.Record, error) {
	a.Email, a.Name = strings.ToLower(strings.TrimSpace(a.Email)), strings.TrimSpace(a.Name)
	if a.Name == "" || len(a.Name) > 60 {
		return nil, kit.BadRequest("Enter a name of up to 60 characters.")
	}
	if len(a.Password) < 10 || len(a.Password) > 71 {
		return nil, kit.BadRequest("Use a password of 10 to 71 characters.")
	}
	c, err := app.FindCachedCollectionByNameOrId("users")
	if err != nil {
		return nil, err
	}
	u := core.NewRecord(c)
	u.SetEmail(a.Email)
	u.Set("name", a.Name)
	u.SetPassword(a.Password)
	if err := app.Save(u); err != nil {
		return nil, kit.Fail(http.StatusBadRequest, "account_rejected",
			"The account could not be created. Check the e-mail address, or sign in if you already have an account.")
	}
	return u, nil
}

// SetPassword replaces a forgotten password and signs the user out everywhere.
func SetPassword(app core.App, email, password string) error {
	if len(password) < 10 || len(password) > 71 {
		return kit.BadRequest("Use a password of 10 to 71 characters.")
	}
	u, err := app.FindAuthRecordByEmail("users", strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return kit.Fail(http.StatusNotFound, "not_found", "There is no account with this e-mail address.")
	}
	u.SetPassword(password)
	u.RefreshTokenKey()
	return app.Save(u)
}

func (s *Service) register(e *core.RequestEvent) error {
	if !s.cfg.AllowRegistration {
		return kit.Fail(http.StatusForbidden, "registration_disabled", "Registration is by invitation only.")
	}
	if !s.perIP.Allow("register:" + e.RealIP()) {
		return kit.ErrRateLimited
	}
	var in Account
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	u, err := CreateUser(e.App, in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, map[string]string{"id": u.Id})
}

// CreateCompany creates an organization together with its owner membership.
func CreateCompany(app core.App, owner *core.Record, name, timezone, currency string, demo bool) (*core.Record, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return nil, kit.BadRequest("Enter an organization name of up to 80 characters.")
	}
	if timezone != "" {
		if _, err := time.LoadLocation(timezone); err != nil {
			return nil, kit.BadRequest("Unknown time zone.")
		}
	}
	if len(currency) > 12 {
		return nil, kit.BadRequest("The currency label is too long.")
	}
	var company *core.Record
	err := app.RunInTransaction(func(tx core.App) error {
		owned, err := tx.CountRecords("companies", dbx.HashExp{"owner": owner.Id})
		if err != nil {
			return err
		}
		if owned >= maxOwnedCompanies {
			return kit.Fail(http.StatusConflict, "too_many_companies", "You already own the maximum number of organizations.")
		}
		cc, err := tx.FindCachedCollectionByNameOrId("companies")
		if err != nil {
			return err
		}
		company = core.NewRecord(cc)
		company.Load(map[string]any{"name": name, "owner": owner.Id, "timezone": timezone, "currencyLabel": currency, "isDemo": demo})
		if err := tx.Save(company); err != nil {
			return err
		}
		if err := addMember(tx, company.Id, owner.Id, kit.Owner, true); err != nil {
			return err
		}
		if demo {
			if err := seedDemo(tx, company.Id, owner.Id); err != nil {
				return err
			}
		}
		return kit.Audit(tx, company.Id, owner.Id, "company.create", "companies", company.Id, "")
	})
	return company, err
}

func addMember(app core.App, company, user, role string, share bool) error {
	c, err := app.FindCachedCollectionByNameOrId("memberships")
	if err != nil {
		return err
	}
	m := core.NewRecord(c)
	m.Load(map[string]any{"company": company, "user": user, "role": role, "shareLocation": share})
	return app.Save(m)
}

func (s *Service) createCompany(e *core.RequestEvent) error {
	user, err := kit.User(e)
	if err != nil {
		return err
	}
	if !s.perUser.Allow("company:" + user.Id) {
		return kit.ErrRateLimited
	}
	var in struct {
		Name          string `json:"name"`
		Timezone      string `json:"timezone"`
		CurrencyLabel string `json:"currencyLabel"`
		Demo          bool   `json:"demo"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	c, err := CreateCompany(e.App, user, in.Name, in.Timezone, in.CurrencyLabel, in.Demo)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, map[string]string{"id": c.Id})
}

// bulkTables are emptied with plain SQL before a company is deleted. Cascading through
// hundreds of thousands of sample records one by one would block the single writer.
var bulkTables = []string{"telemetry_samples", "trip_breadcrumbs", "driven_roads", "road_speeds", "road_problems"}

func (s *Service) deleteCompany(e *core.RequestEvent) error {
	id := e.Request.PathValue("id")
	if _, _, err := kit.Require(e, id, kit.Owner); err != nil {
		return err
	}
	var in struct {
		ConfirmName string `json:"confirmName"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	err := e.App.RunInTransaction(func(tx core.App) error {
		c, err := tx.FindRecordById("companies", id)
		if err != nil {
			return kit.ErrNotFound
		}
		if in.ConfirmName != c.GetString("name") {
			return kit.BadRequest("Type the organization name exactly to confirm.")
		}
		for _, t := range bulkTables {
			if _, err := tx.DB().Delete(t, dbx.HashExp{"company": id}).Execute(); err != nil {
				return err
			}
		}
		return tx.Delete(c)
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// exportTables lists what belongs to a data export. Credentials, codes, invitations and
// integration secrets are deliberately absent.
var exportTables = []string{"vehicles", "routes", "route_stops", "map_points", "game_servers", "worlds", "vehicle_links", "sessions", "trips",
	"trip_breadcrumbs", "orders", "handlings", "challenges", "challenge_runs", "ledger", "goals", "badges", "race_tracks", "race_laps", "audit_events"}

func (s *Service) exportCompany(e *core.RequestEvent) error {
	id := e.Request.PathValue("id")
	user, _, err := kit.Require(e, id, kit.Managers...)
	if err != nil {
		return err
	}
	if !s.perUser.Allow("export:" + user.Id) {
		return kit.ErrRateLimited
	}
	c, err := e.App.FindRecordById("companies", id)
	if err != nil {
		return kit.ErrNotFound
	}
	if err := kit.Audit(e.App, id, user.Id, "company.export", "companies", id, ""); err != nil {
		return err
	}
	e.Response.Header().Set("Content-Type", "application/json")
	e.Response.Header().Set("Content-Disposition", `attachment; filename="motortown-export.json"`)
	e.Response.WriteHeader(http.StatusOK)
	if err := writeExport(e.App, e.Response, c); err != nil {
		// The answer has started. Breaking it off tells the client that it is incomplete.
		e.App.Logger().Error("export failed", "company", id, "error", err.Error())
		panic(http.ErrAbortHandler)
	}
	return nil
}

// writeExport writes page by page: the tracks of an active organization do not fit into
// the memory of a small server at once.
func writeExport(app core.App, w io.Writer, c *core.Record) error {
	const page = 500
	head, err := json.Marshal(c.PublicExport())
	if err != nil {
		return err
	}
	out := bufio.NewWriter(w)
	fmt.Fprintf(out, `{"exportedAt":%q,"schemaVersion":1,"company":%s`, time.Now().UTC().Format(time.RFC3339), head)
	for _, t := range exportTables {
		fmt.Fprintf(out, `,%q:[`, t)
		for n, last := 0, ""; ; {
			records, err := app.FindRecordsByFilter(t, "company = {:c} && id > {:last}", "id", page, 0, dbx.Params{"c": c.Id, "last": last})
			if err != nil {
				return err
			}
			for _, r := range records {
				row, err := json.Marshal(r.PublicExport())
				if err != nil {
					return err
				}
				if n > 0 {
					out.WriteByte(',')
				}
				out.Write(row)
				n, last = n+1, r.Id
			}
			if len(records) < page {
				break
			}
		}
		out.WriteByte(']')
	}
	out.WriteByte('}')
	return out.Flush() // reports the first error of all writes
}
