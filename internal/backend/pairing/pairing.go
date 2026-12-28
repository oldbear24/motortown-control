// Package pairing enrolls agents and authenticates their requests.
package pairing

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/auth"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	bodyLimit   = 16 << 10
	tokenPrefix = "mtfa_"
	selectorLen = 5
	secretLen   = 15 // 75 bits, single use, valid for minutes and limited to maxAttempts
	maxAttempts = 5
	maxAgents   = 10 // active agents per user and company
)

var (
	errCode  = kit.Fail(http.StatusUnauthorized, "pairing_code_invalid", "The pairing code is not valid. Create a new one in the dashboard.")
	errAgent = kit.Fail(http.StatusUnauthorized, "agent_unauthorized", "This agent is not authorized. Pair it again.")
)

// Service holds the feature's dependencies.
type Service struct {
	cfg     kit.Config
	perIP   *kit.Limiter
	perUser *kit.Limiter
	perAg   *kit.Limiter
}

// Register installs the routes and returns the service for agent authentication.
func Register(se *core.ServeEvent, cfg kit.Config) *Service {
	s := &Service{cfg: cfg, perIP: kit.NewLimiter(6*time.Second, 10), perUser: kit.NewLimiter(5*time.Second, 10),
		perAg: kit.NewLimiter(100*time.Millisecond, 100)}
	g := se.Router.Group(kit.Prefix)
	g.POST("/pairing/codes", kit.Handle(s.createCode))
	g.POST("/agents/pair", kit.Handle(s.pair))
	g.POST("/agents/heartbeat", kit.Handle(s.heartbeat)).BindFunc(kit.NoActivityLog())
	g.POST("/agents/rotate", kit.Handle(s.rotate))
	g.POST("/agents/revoke", kit.Handle(s.revoke))
	g.POST("/agents/unpair", kit.Handle(s.unpair))
	return s
}

// createCode lets every member enroll an agent, because an agent belongs to the person
// who drives. Members could otherwise not appear on the shared map (ADR 0004).
func (s *Service) createCode(e *core.RequestEvent) error {
	var in struct {
		Company string `json:"company"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company)
	if err != nil {
		return err
	}
	if !s.perUser.Allow(user.Id) {
		return kit.ErrRateLimited
	}
	selector, secret := kit.RandomCode(selectorLen), kit.RandomCode(secretLen)
	expires := time.Now().UTC().Add(s.cfg.PairingTTL)
	err = e.App.RunInTransaction(func(tx core.App) error {
		// A new code replaces the user's previous unused codes.
		if _, err := tx.DB().Delete("pairing_codes", dbx.HashExp{"company": in.Company, "createdBy": user.Id, "usedAt": ""}).Execute(); err != nil {
			return err
		}
		c, err := tx.FindCachedCollectionByNameOrId("pairing_codes")
		if err != nil {
			return err
		}
		r := core.NewRecord(c)
		r.Load(map[string]any{"company": in.Company, "createdBy": user.Id, "selector": selector,
			"digest": kit.Digest(secret), "expiresAt": expires})
		if err := tx.Save(r); err != nil {
			return err
		}
		return kit.Audit(tx, in.Company, user.Id, "pairing.code", "pairing_codes", r.Id, "")
	})
	if err != nil {
		return err
	}
	full := selector + secret
	code := strings.Join([]string{full[:5], full[5:10], full[10:15], full[15:]}, "-")
	return e.JSON(http.StatusCreated, map[string]any{"code": code, "expiresAt": expires})
}

func (s *Service) pair(e *core.RequestEvent) error {
	if !s.perIP.Allow(e.RealIP()) {
		return kit.ErrRateLimited
	}
	var in protocol.PairRequest
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 || len(in.Platform) > 40 || len(in.Version) > 40 {
		return kit.BadRequest("Invalid agent name, platform or version.")
	}
	code := kit.NormalizeCode(in.Code)
	if len(code) != selectorLen+secretLen {
		return errCode
	}
	var out protocol.PairResponse
	wrongSecret := false
	err := e.App.RunInTransaction(func(tx core.App) error {
		r, err := tx.FindFirstRecordByData("pairing_codes", "selector", code[:selectorLen])
		if err != nil {
			return errCode
		}
		if !r.GetDateTime("usedAt").IsZero() || r.GetInt("attemptCount") >= maxAttempts ||
			time.Now().After(r.GetDateTime("expiresAt").Time()) {
			return errCode
		}
		if !kit.DigestMatches(code[selectorLen:], r.GetString("digest")) {
			wrongSecret = true // must be committed, so it is not reported as an error here
			r.Set("attemptCount", r.GetInt("attemptCount")+1)
			return tx.Save(r)
		}
		companyID, userID := r.GetString("company"), r.GetString("createdBy")
		if _, err := kit.Membership(tx, companyID, userID); err != nil {
			return errCode // the creator left in the meantime
		}
		company, err := tx.FindRecordById("companies", companyID)
		if err != nil {
			return errCode
		}
		active, err := tx.CountRecords("agents", dbx.HashExp{"company": companyID, "registeredBy": userID, "revokedAt": ""})
		if err != nil {
			return err
		}
		if active >= maxAgents {
			return kit.Fail(http.StatusConflict, "too_many_agents", "Revoke an old agent before adding another one.")
		}
		r.Set("usedAt", time.Now().UTC())
		if err := tx.Save(r); err != nil {
			return err
		}
		c, err := tx.FindCachedCollectionByNameOrId("agents")
		if err != nil {
			return err
		}
		agent := core.NewRecord(c)
		agent.Load(map[string]any{"company": companyID, "registeredBy": userID, "name": in.Name,
			"platform": in.Platform, "version": in.Version})
		if err := tx.Save(agent); err != nil {
			return err
		}
		token, expires, err := s.issue(tx, agent.Id)
		if err != nil {
			return err
		}
		out = protocol.PairResponse{AgentID: agent.Id, Token: token, ExpiresAt: expires,
			CompanyName: company.GetString("name"), Demo: company.GetBool("isDemo")}
		return kit.Audit(tx, companyID, userID, "agent.pair", "agents", agent.Id, in.Name)
	})
	if err != nil {
		return err
	}
	if wrongSecret {
		return errCode
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) issue(tx core.App, agentID string) (string, time.Time, error) {
	c, err := tx.FindCachedCollectionByNameOrId("agent_credentials")
	if err != nil {
		return "", time.Time{}, err
	}
	secret, expires := kit.RandomToken(), time.Now().UTC().Add(s.cfg.AgentTokenTTL).Truncate(time.Second)
	r := core.NewRecord(c)
	r.Load(map[string]any{"agent": agentID, "digest": kit.Digest(secret), "expiresAt": expires})
	if err := tx.Save(r); err != nil {
		return "", time.Time{}, err
	}
	return tokenPrefix + r.Id + "_" + secret, expires, nil
}

// Agent is an authenticated agent. Company and user come from the server's own records;
// nothing in a payload can change them.
type Agent struct {
	Record     *core.Record
	Company    *core.Record
	Membership *core.Record
	credential *core.Record
}

// Authenticate resolves the agent of a request.
func (s *Service) Authenticate(e *core.RequestEvent) (*Agent, error) {
	token, ok := strings.CutPrefix(e.Request.Header.Get("Authorization"), "Bearer "+tokenPrefix)
	id, secret, ok2 := strings.Cut(token, "_")
	if !ok || !ok2 || len(token) > 200 {
		return nil, errAgent
	}
	cred, err := e.App.FindRecordById("agent_credentials", id)
	if err != nil || !kit.DigestMatches(secret, cred.GetString("digest")) {
		return nil, errAgent
	}
	if !cred.GetDateTime("revokedAt").IsZero() || time.Now().After(cred.GetDateTime("expiresAt").Time()) {
		return nil, errAgent
	}
	agent, err := e.App.FindRecordById("agents", cred.GetString("agent"))
	if err != nil || !agent.GetDateTime("revokedAt").IsZero() {
		return nil, errAgent
	}
	if !s.perAg.Allow(agent.Id) {
		return nil, kit.ErrRateLimited
	}
	company, err := e.App.FindRecordById("companies", agent.GetString("company"))
	if err != nil {
		return nil, errAgent
	}
	member, err := kit.Membership(e.App, company.Id, agent.GetString("registeredBy"))
	if err != nil {
		return nil, errAgent
	}
	if cred.GetDateTime("firstUsedAt").IsZero() {
		if err := s.activate(e.App, cred); err != nil {
			return nil, err
		}
	}
	return &Agent{Record: agent, Company: company, Membership: member, credential: cred}, nil
}

// activate marks a credential as used and revokes the ones it replaces. The old
// credential stays valid until then, so a lost rotation response cannot lock an agent out.
func (s *Service) activate(app core.App, cred *core.Record) error {
	return app.RunInTransaction(func(tx core.App) error {
		others, err := tx.FindRecordsByFilter("agent_credentials", "agent = {:a} && id != {:id} && revokedAt = ''", "", 0, 0,
			dbx.Params{"a": cred.GetString("agent"), "id": cred.Id})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, o := range others {
			o.Set("revokedAt", now)
			if err := tx.Save(o); err != nil {
				return err
			}
		}
		cred.Set("firstUsedAt", now)
		return tx.Save(cred)
	})
}

func (s *Service) rotate(e *core.RequestEvent) error {
	a, err := s.Authenticate(e)
	if err != nil {
		return err
	}
	var out protocol.RotateResponse
	err = e.App.RunInTransaction(func(tx core.App) error {
		// Drop replacements that were issued but never used.
		if _, err := tx.DB().Delete("agent_credentials", dbx.HashExp{"agent": a.Record.Id, "firstUsedAt": ""}).Execute(); err != nil {
			return err
		}
		var err error
		out.Token, out.ExpiresAt, err = s.issue(tx, a.Record.Id)
		if err != nil {
			return err
		}
		return kit.Audit(tx, a.Company.Id, a.Record.GetString("registeredBy"), "agent.rotate", "agents", a.Record.Id, "")
	})
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) heartbeat(e *core.RequestEvent) error {
	a, err := s.Authenticate(e)
	if err != nil {
		return err
	}
	var in protocol.Heartbeat
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	if in.SentAt.IsZero() || len(in.Version) > 40 || len(in.Platform) > 40 || len(in.DetectedFormat) > 60 ||
		len(in.ListenAddress) > 60 || len(in.Capabilities) > 60 {
		return kit.BadRequest("Invalid heartbeat.")
	}
	for _, c := range in.Capabilities {
		if len(c) > 40 {
			return kit.BadRequest("Invalid capability name.")
		}
	}
	if !slices.Contains([]protocol.GameState{protocol.GameNoData, protocol.GameInvalidData, protocol.GameReceiving, protocol.GameInterrupted}, in.GameState) {
		return kit.BadRequest("Unknown game state.")
	}
	now := time.Now().UTC()
	r := a.Record
	r.Set("lastSeen", now)
	r.Set("version", in.Version)
	r.Set("platform", in.Platform)
	r.Set("gameState", string(in.GameState))
	r.Set("capabilities", in.Capabilities)
	r.Set("clockOffsetMs", now.Sub(in.SentAt).Milliseconds())
	r.Set("health", map[string]any{
		"detectedFormat": in.DetectedFormat, "lastPacketAt": in.LastPacketAt, "packetsReceived": in.PacketsReceived,
		"packetsInvalid": in.PacketsInvalid, "queuedSamples": in.QueuedSamples, "droppedSamples": in.DroppedSamples,
		"uploadLatencyMs": in.UploadLatencyMs, "listenAddress": in.ListenAddress, "demoMode": in.DemoMode,
	})
	if err := e.App.Save(r); err != nil {
		return err
	}
	return e.JSON(http.StatusOK, protocol.HeartbeatAck{ServerTime: now, AgentID: r.Id,
		CompanyName: a.Company.GetString("name"), SharePosition: a.Membership.GetBool("shareLocation")})
}

// unpair lets an agent revoke itself when it is removed from a PC.
func (s *Service) unpair(e *core.RequestEvent) error {
	a, err := s.Authenticate(e)
	if err != nil {
		return err
	}
	err = e.App.RunInTransaction(func(tx core.App) error {
		if err := auth.RevokeAgent(tx, a.Record); err != nil {
			return err
		}
		return kit.Audit(tx, a.Company.Id, a.Record.GetString("registeredBy"), "agent.unpair", "agents", a.Record.Id, "")
	})
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]bool{"revoked": true})
}

// revoke is allowed for managers and for the agent's own user.
func (s *Service) revoke(e *core.RequestEvent) error {
	var in struct {
		AgentID string `json:"agentId"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	agent, err := e.App.FindRecordById("agents", in.AgentID)
	if err != nil {
		return kit.ErrNotFound
	}
	company := agent.GetString("company")
	user, _, err := kit.Require(e, company, kit.Managers...)
	if errors.Is(err, kit.ErrForbidden) && e.Auth.Id == agent.GetString("registeredBy") {
		user, err = e.Auth, nil
	}
	if err != nil {
		return err
	}
	err = e.App.RunInTransaction(func(tx core.App) error {
		if err := auth.RevokeAgent(tx, agent); err != nil {
			return err
		}
		return kit.Audit(tx, company, user.Id, "agent.revoke", "agents", agent.Id, agent.GetString("name"))
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}
