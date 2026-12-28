package auth

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

var errInvitation = kit.Fail(http.StatusNotFound, "invitation_invalid", "This invitation is not valid any more. Ask for a new one.")

func (s *Service) createInvitation(e *core.RequestEvent) error {
	var in struct {
		Company string `json:"company"`
		Role    string `json:"role"`
		Label   string `json:"label"`
		MaxUses int    `json:"maxUses"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, member, err := kit.Require(e, in.Company, kit.Managers...)
	if err != nil {
		return err
	}
	if !s.perUser.Allow("invite:" + user.Id) {
		return kit.ErrRateLimited
	}
	if !slices.Contains([]string{kit.Admin, kit.Dispatcher, kit.Viewer}, in.Role) {
		return kit.BadRequest("Choose a role for the invitation.")
	}
	if in.Role == kit.Admin && member.GetString("role") != kit.Owner {
		return kit.ErrForbidden
	}
	if in.MaxUses < 1 || in.MaxUses > 50 {
		return kit.BadRequest("An invitation can be used 1 to 50 times.")
	}
	selector, secret := kit.RandomCode(12), kit.RandomToken()
	expires := time.Now().UTC().Add(s.cfg.InviteTTL)
	c, err := e.App.FindCachedCollectionByNameOrId("invitations")
	if err != nil {
		return err
	}
	r := core.NewRecord(c)
	r.Load(map[string]any{"company": in.Company, "createdBy": user.Id, "role": in.Role, "label": strings.TrimSpace(in.Label),
		"selector": selector, "digest": kit.Digest(secret), "expiresAt": expires, "maxUses": in.MaxUses})
	err = e.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(r); err != nil {
			return err
		}
		return kit.Audit(tx, in.Company, user.Id, "invitation.create", "invitations", r.Id, in.Role)
	})
	if err != nil {
		return err
	}
	// The secret is part of the URL fragment, so browsers never send it to a server log.
	token := selector + "." + secret
	return e.JSON(http.StatusCreated, map[string]any{"id": r.Id, "token": token, "expiresAt": expires,
		"url": strings.TrimRight(s.cfg.PublicURL, "/") + "/invite#" + token})
}

func (s *Service) revokeInvitation(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("invitations", e.Request.PathValue("id"))
	if err != nil {
		return kit.ErrNotFound
	}
	user, _, err := kit.Require(e, r.GetString("company"), kit.Managers...)
	if err != nil {
		return err
	}
	r.Set("revokedAt", time.Now().UTC())
	if err := e.App.Save(r); err != nil {
		return err
	}
	if err := kit.Audit(e.App, r.GetString("company"), user.Id, "invitation.revoke", "invitations", r.Id, ""); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

func findInvitation(app core.App, token string) (*core.Record, error) {
	selector, secret, ok := strings.Cut(token, ".")
	if !ok || len(token) > 200 {
		return nil, errInvitation
	}
	r, err := app.FindFirstRecordByData("invitations", "selector", selector)
	if err != nil || !kit.DigestMatches(secret, r.GetString("digest")) {
		return nil, errInvitation
	}
	if !r.GetDateTime("revokedAt").IsZero() || time.Now().After(r.GetDateTime("expiresAt").Time()) ||
		r.GetInt("useCount") >= r.GetInt("maxUses") {
		return nil, errInvitation
	}
	return r, nil
}

func (s *Service) previewInvitation(e *core.RequestEvent) error {
	if !s.perIP.Allow("invite:" + e.RealIP()) {
		return kit.ErrRateLimited
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	r, err := findInvitation(e.App, in.Token)
	if err != nil {
		return err
	}
	c, err := e.App.FindRecordById("companies", r.GetString("company"))
	if err != nil {
		return errInvitation
	}
	inviter := ""
	if u, err := e.App.FindRecordById("users", r.GetString("createdBy")); err == nil {
		inviter = u.GetString("name")
	}
	alreadyMember := false
	if e.Auth != nil {
		_, err := kit.Membership(e.App, c.Id, e.Auth.Id)
		alreadyMember = err == nil
	}
	return e.JSON(http.StatusOK, map[string]any{"companyId": c.Id, "companyName": c.GetString("name"), "role": r.GetString("role"),
		"invitedBy": inviter, "alreadyMember": alreadyMember, "expiresAt": r.GetDateTime("expiresAt")})
}

func (s *Service) acceptInvitation(e *core.RequestEvent) error {
	if !s.perIP.Allow("invite:" + e.RealIP()) {
		return kit.ErrRateLimited
	}
	var in struct {
		Token         string   `json:"token"`
		ShareLocation *bool    `json:"shareLocation"`
		Account       *Account `json:"account"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	if in.ShareLocation == nil {
		return kit.BadRequest("Choose whether to share your location.")
	}
	var companyID string
	err := e.App.RunInTransaction(func(tx core.App) error {
		inv, err := findInvitation(tx, in.Token) // re-checked inside the transaction
		if err != nil {
			return err
		}
		companyID = inv.GetString("company")
		user := e.Auth
		if user == nil || user.Collection().Name != "users" {
			if in.Account == nil {
				return kit.ErrUnauthorized
			}
			if user, err = CreateUser(tx, *in.Account); err != nil {
				return err
			}
		}
		if _, err := kit.Membership(tx, companyID, user.Id); err == nil {
			return kit.Fail(http.StatusConflict, "already_member", "You are already a member of this organization.")
		}
		inv.Set("useCount", inv.GetInt("useCount")+1)
		if err := tx.Save(inv); err != nil {
			return err
		}
		if err := addMember(tx, companyID, user.Id, inv.GetString("role"), *in.ShareLocation); err != nil {
			return err
		}
		return kit.Audit(tx, companyID, user.Id, "member.join", "memberships", user.Id, inv.GetString("role"))
	})
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]string{"companyId": companyID})
}

func (s *Service) loadMember(e *core.RequestEvent) (target, actor *core.Record, err error) {
	target, err = e.App.FindRecordById("memberships", e.Request.PathValue("id"))
	if err != nil {
		return nil, nil, kit.ErrNotFound
	}
	_, actor, err = kit.Require(e, target.GetString("company"))
	return target, actor, err
}

func (s *Service) changeRole(e *core.RequestEvent) error {
	target, actor, err := s.loadMember(e)
	if err != nil {
		return err
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	role, old := actor.GetString("role"), target.GetString("role")
	if !slices.Contains(kit.Managers, role) || old == kit.Owner || ((old == kit.Admin || in.Role == kit.Admin) && role != kit.Owner) {
		return kit.ErrForbidden
	}
	if !slices.Contains([]string{kit.Admin, kit.Dispatcher, kit.Viewer}, in.Role) {
		return kit.BadRequest("Unknown role.")
	}
	target.Set("role", in.Role)
	err = e.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(target); err != nil {
			return err
		}
		return kit.Audit(tx, target.GetString("company"), actor.GetString("user"), "member.role", "memberships", target.Id, old+" -> "+in.Role)
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// removeMember also handles leaving. The member's agents lose access at the same moment.
func (s *Service) removeMember(e *core.RequestEvent) error {
	target, actor, err := s.loadMember(e)
	if err != nil {
		return err
	}
	company, userID, actorID := target.GetString("company"), target.GetString("user"), actor.GetString("user")
	if target.GetString("role") == kit.Owner {
		return kit.Fail(http.StatusConflict, "owner_cannot_leave", "The owner cannot leave. Delete the organization instead.")
	}
	if userID != actorID {
		role := actor.GetString("role")
		if !slices.Contains(kit.Managers, role) || (target.GetString("role") == kit.Admin && role != kit.Owner) {
			return kit.ErrForbidden
		}
	}
	err = e.App.RunInTransaction(func(tx core.App) error {
		agents, err := tx.FindRecordsByFilter("agents", "company = {:c} && registeredBy = {:u}", "", 0, 0,
			dbx.Params{"c": company, "u": userID})
		if err != nil {
			return err
		}
		for _, a := range agents {
			if err := RevokeAgent(tx, a); err != nil {
				return err
			}
		}
		if err := tx.Delete(target); err != nil {
			return err
		}
		return kit.Audit(tx, company, actorID, "member.remove", "memberships", userID, "")
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// RevokeAgent invalidates all credentials of an agent and removes its live state.
func RevokeAgent(tx core.App, agent *core.Record) error {
	now := time.Now().UTC()
	creds, err := tx.FindAllRecords("agent_credentials", dbx.HashExp{"agent": agent.Id})
	if err != nil {
		return err
	}
	for _, c := range creds {
		if c.GetDateTime("revokedAt").IsZero() {
			c.Set("revokedAt", now)
			if err := tx.Save(c); err != nil {
				return err
			}
		}
	}
	live, err := tx.FindAllRecords("live_vehicle_states", dbx.HashExp{"agent": agent.Id})
	if err != nil {
		return err
	}
	for _, l := range live {
		if err := tx.Delete(l); err != nil {
			return err
		}
	}
	if agent.GetDateTime("revokedAt").IsZero() {
		agent.Set("revokedAt", now)
	}
	return tx.Save(agent)
}

// setSharing changes the caller's own location sharing. Turning it off removes the
// current position at once; ingest stops storing new ones.
func (s *Service) setSharing(e *core.RequestEvent) error {
	var in struct {
		Company       string `json:"company"`
		ShareLocation bool   `json:"shareLocation"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, member, err := kit.Require(e, in.Company)
	if err != nil {
		return err
	}
	err = e.App.RunInTransaction(func(tx core.App) error {
		member.Set("shareLocation", in.ShareLocation)
		if err := tx.Save(member); err != nil {
			return err
		}
		if !in.ShareLocation {
			live, err := tx.FindAllRecords("live_vehicle_states", dbx.HashExp{"company": in.Company, "driver": user.Id})
			if err != nil {
				return err
			}
			for _, l := range live {
				l.Set("position", nil)
				l.Set("positionWithheld", true)
				if err := tx.Save(l); err != nil {
					return err
				}
			}
		}
		return kit.Audit(tx, in.Company, user.Id, "member.share_location", "memberships", member.Id, map[bool]string{true: "on", false: "off"}[in.ShareLocation])
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}
