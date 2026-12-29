// Package fleet enforces tenant integrity of records. PocketBase rules decide who may
// call the API; these hooks make sure that no write, from any code path, links records
// of different companies.
package fleet

import (
	"errors"
	"slices"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

// memberFields are user relations that must point to a member of the record's company.
var memberFields = map[string][]string{
	"vehicles":      {"assignedUser", "observedBy"},
	"agents":        {"registeredBy"},
	"notifications": {"recipient"},
	"routes":        {"updatedBy"},
	"vehicle_links": {"user"},
	"orders":        {"assignee", "createdBy"},
	"challenges":    {"createdBy"},
}

// Register installs the guards.
func Register(app core.App) {
	app.OnRecordValidate().BindFunc(func(e *core.RecordEvent) error {
		if err := checkTenant(e.App, e.Record); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordCreateRequest("vehicles").BindFunc(stampObservation)
	app.OnRecordUpdateRequest("vehicles").BindFunc(stampObservation)
	app.OnRecordCreateRequest("map_points").BindFunc(func(e *core.RecordRequestEvent) error {
		if !e.HasSuperuserAuth() {
			e.Record.Set("source", "manual") // clients cannot claim a verified origin
			e.Record.Set("verified", false)
		}
		return e.Next()
	})
	app.OnRecordUpdateRequest("map_points").BindFunc(func(e *core.RecordRequestEvent) error {
		if !e.HasSuperuserAuth() {
			e.Record.Set("source", e.Record.Original().GetString("source"))
			e.Record.Set("verified", e.Record.Original().GetBool("verified"))
		}
		return e.Next()
	})
	app.OnRecordCreate("users").BindFunc(hideEmail)
	app.OnRecordUpdate("users").BindFunc(hideEmail)

	for _, name := range []string{"vehicles", "routes", "map_datasets", "route_graphs", "trips"} {
		app.OnRecordDeleteRequest(name).BindFunc(func(e *core.RecordRequestEvent) error {
			if err := e.Next(); err != nil {
				return err
			}
			if e.Auth != nil && e.Auth.Collection().Name == "users" {
				return kit.Audit(e.App, e.Record.GetString("company"), e.Auth.Id, name+".delete", name, e.Record.Id, "")
			}
			return nil
		})
	}
}

func hideEmail(e *core.RecordEvent) error {
	e.Record.SetEmailVisibility(false)
	return e.Next()
}

// checkTenant rejects a changed company and relations into another company.
func checkTenant(app core.App, r *core.Record) error {
	if r.Collection().Fields.GetByName("company") == nil {
		return nil
	}
	company := r.GetString("company")
	if !r.IsNew() && r.Original().GetString("company") != company {
		return apis.NewBadRequestError("The company of a record cannot be changed.", nil)
	}
	for _, f := range r.Collection().Fields {
		rel, ok := f.(*core.RelationField)
		if !ok || rel.Name == "company" {
			continue
		}
		target, err := app.FindCachedCollectionByNameOrId(rel.CollectionId)
		if err != nil {
			return err
		}
		isMember := slices.Contains(memberFields[r.Collection().Name], rel.Name)
		if target.Fields.GetByName("company") == nil && !isMember {
			continue
		}
		// Unchanged relations were checked when they were written. A referenced record may
		// legitimately have been deleted, or a member may have left, in the meantime.
		if !r.IsNew() && r.Original().GetString(rel.Name) == r.GetString(rel.Name) {
			continue
		}
		for _, id := range r.GetStringSlice(rel.Name) {
			if isMember {
				if _, err := kit.Membership(app, company, id); err != nil {
					return apis.NewBadRequestError("The selected user is not a member of this company.", nil)
				}
				continue
			}
			other, err := app.FindRecordById(target, id)
			if err != nil || other.GetString("company") != company {
				return apis.NewBadRequestError("A referenced record does not exist in this company.", nil)
			}
		}
	}
	return nil
}

// stampObservation gives a manual vehicle observation a trustworthy author and time.
func stampObservation(e *core.RecordRequestEvent) error {
	if e.HasSuperuserAuth() {
		return e.Next()
	}
	if e.Auth == nil {
		return errors.New("unauthenticated vehicle write")
	}
	old := e.Record.Original()
	changed := e.Record.IsNew() || old.GetString("observedStatus") != e.Record.GetString("observedStatus") ||
		old.GetString("observedNote") != e.Record.GetString("observedNote")
	switch {
	case e.Record.GetString("observedStatus") == "" && e.Record.GetString("observedNote") == "":
		e.Record.Set("observedAt", "")
		e.Record.Set("observedBy", "")
	case changed:
		e.Record.Set("observedAt", types.NowDateTime().Time().Truncate(time.Second))
		e.Record.Set("observedBy", e.Auth.Id)
	default:
		e.Record.Set("observedAt", old.Get("observedAt"))
		e.Record.Set("observedBy", old.Get("observedBy"))
	}
	return e.Next()
}
