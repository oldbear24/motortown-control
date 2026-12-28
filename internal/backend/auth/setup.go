package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

// setupCode protects the creation of the first administrator. Like PocketBase, the server
// writes a link into its own log, which only its operator can read. A stranger who finds a
// fresh server cannot claim it. The code changes with every start.
type setupCode struct {
	mu   sync.Mutex
	code string
	done bool
}

func hasSuperuser(app core.App) (bool, error) {
	n, err := app.CountRecords(core.CollectionNameSuperusers, dbx.Not(dbx.HashExp{"email": core.DefaultInstallerEmail}))
	return n > 0, err
}

func newSetupCode(app core.App, publicURL string) *setupCode {
	s := &setupCode{code: kit.RandomCode(20)}
	if s.needed(app) {
		fmt.Printf("\nThis server has no administrator yet. To create one, open:\n  %s/setup#%s\n\n", strings.TrimRight(publicURL, "/"), s.code)
	}
	return s
}

func (s *setupCode) needed(app core.App) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.done {
		// An unreadable database must not open the setup.
		has, err := hasSuperuser(app)
		s.done = has || err != nil
	}
	return !s.done
}

var errSetup = kit.Fail(http.StatusForbidden, "setup_code_invalid", "The setup code is not valid. Use the link from the newest start in the server's log.")

// runSetup creates the first administrator together with an ordinary profile.
func (s *Service) runSetup(e *core.RequestEvent) error {
	if !s.perIP.Allow("setup:" + e.RealIP()) {
		return kit.ErrRateLimited
	}
	var in struct {
		Code string `json:"code"`
		Account
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	if !s.setup.needed(e.App) {
		return kit.Fail(http.StatusConflict, "already_set_up", "This server already has an administrator. Sign in instead.")
	}
	if !kit.DigestMatches(kit.NormalizeCode(in.Code), kit.Digest(s.setup.code)) {
		return errSetup
	}
	var user *core.Record
	err := e.App.RunInTransaction(func(tx core.App) error {
		if has, err := hasSuperuser(tx); err != nil || has {
			return errors.Join(err, kit.ErrForbidden)
		}
		var err error
		if user, err = findOrCreateUser(tx, in.Account); err != nil {
			return err
		}
		c, err := tx.FindCachedCollectionByNameOrId(core.CollectionNameSuperusers)
		if err != nil {
			return err
		}
		admin := core.NewRecord(c)
		admin.SetEmail(user.Email())
		admin.SetPassword(in.Password)
		return tx.Save(admin)
	})
	if err != nil {
		return err
	}
	return signIn(e, user)
}

// signIn answers with a token for the account.
func signIn(e *core.RequestEvent, user *core.Record) error {
	// PocketBase reads the body again for its rules, but it has been consumed already.
	e.Request.Body, e.Request.ContentLength = http.NoBody, 0
	return apis.RecordAuthResponse(e, user, "", nil)
}

// findOrCreateUser returns the ordinary account with this address. An existing account is
// used as it is; in particular, its password stays the same.
func findOrCreateUser(app core.App, a Account) (*core.Record, error) {
	if u, err := app.FindAuthRecordByEmail("users", strings.ToLower(strings.TrimSpace(a.Email))); err == nil {
		return u, nil
	}
	return CreateUser(app, a)
}

// superuserProfile signs an administrator in as an ordinary user, because organizations,
// maps and trips belong to ordinary users. The page then uses only the ordinary token.
func (s *Service) superuserProfile(e *core.RequestEvent) error {
	if !e.HasSuperuserAuth() {
		return kit.ErrForbidden
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, err := e.App.FindAuthRecordByEmail("users", e.Auth.Email())
	if err != nil {
		if strings.TrimSpace(in.Name) == "" {
			return kit.Fail(http.StatusConflict, "profile_needed", "Choose the name that other members see.")
		}
		// The profile is entered through the administrator's own password, so it gets a
		// random one. It can be changed on the profile page.
		if user, err = CreateUser(e.App, Account{Email: e.Auth.Email(), Name: in.Name, Password: kit.RandomToken()}); err != nil {
			return err
		}
	}
	return signIn(e, user)
}
