package kit

import (
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// Roles, strongest first.
const (
	Owner      = "owner"
	Admin      = "admin"
	Dispatcher = "dispatcher"
	Viewer     = "viewer"
)

// Role sets.
var (
	Managers = []string{Owner, Admin}
	Planners = []string{Owner, Admin, Dispatcher}
)

// User returns the signed-in ordinary user. Superusers are not application users.
func User(e *core.RequestEvent) (*core.Record, error) {
	if e.Auth == nil || e.Auth.Collection().Name != "users" {
		return nil, ErrUnauthorized
	}
	return e.Auth, nil
}

// Membership returns the user's membership or ErrNotFound, so that foreign companies
// cannot be distinguished from missing ones.
func Membership(app core.App, companyID, userID string) (*core.Record, error) {
	if companyID == "" || userID == "" {
		return nil, ErrNotFound
	}
	m, err := app.FindFirstRecordByFilter("memberships", "company = {:c} && user = {:u}",
		dbx.Params{"c": companyID, "u": userID})
	if err != nil {
		return nil, ErrNotFound
	}
	return m, nil
}

// Require returns the signed-in user and membership. With roles given, the membership
// must have one of them.
func Require(e *core.RequestEvent, companyID string, roles ...string) (*core.Record, *core.Record, error) {
	user, err := User(e)
	if err != nil {
		return nil, nil, err
	}
	m, err := Membership(e.App, companyID, user.Id)
	if err != nil {
		return nil, nil, err
	}
	if len(roles) > 0 && !slices.Contains(roles, m.GetString("role")) {
		return nil, nil, ErrForbidden
	}
	return user, m, nil
}

// Audit records a security-relevant action. detail must never contain secrets.
func Audit(app core.App, company, actor, action, objectType, objectID, detail string) error {
	c, err := app.FindCachedCollectionByNameOrId("audit_events")
	if err != nil {
		return err
	}
	r := core.NewRecord(c)
	r.Load(map[string]any{"company": company, "actor": actor, "action": action,
		"objectType": objectType, "objectId": objectID, "detail": detail})
	return app.Save(r)
}
