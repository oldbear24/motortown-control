package trips

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
)

// RegisterTeam installs what the Windows app shows of the organization. An agent may read
// exactly what its user, a member, sees on the shared map, and nothing else.
func RegisterTeam(se *core.ServeEvent, agents *pairing.Service) {
	g := se.Router.Group(kit.Prefix)
	g.GET("/agents/team", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		return team(e, a)
	})).BindFunc(kit.NoActivityLog())
	g.GET("/agents/maps", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		return agentMaps(e, a)
	})).BindFunc(kit.NoActivityLog())
	g.GET("/agents/maps/{id}", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		return agentMapFile(e, a)
	})).BindFunc(kit.NoActivityLog())
	roads := g.GET("/agents/driven", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		return drivenPage(e, a.Company.Id)
	}))
	roads.BindFunc(kit.NoActivityLog())
	roads.Bind(apis.Gzip())
}

// TeamMember is one live record.
type TeamMember struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Own        bool            `json:"own"`
	Vehicle    string          `json:"vehicle"`
	Status     string          `json:"status"`
	ObservedAt time.Time       `json:"observedAt"`
	Position   json.RawMessage `json:"position"`
	Withheld   bool            `json:"positionWithheld"`
	Metrics    json.RawMessage `json:"metrics"`
}

func team(e *core.RequestEvent, a *pairing.Agent) error {
	live, err := e.App.FindRecordsByFilter("live_vehicle_states", "company = {:c}", "", 500, 0, dbx.Params{"c": a.Company.Id})
	if err != nil {
		return err
	}
	e.App.ExpandRecords(live, []string{"driver", "vehicle"}, nil)
	raw := func(r *core.Record, field string) json.RawMessage {
		if s := r.GetString(field); s != "" {
			return json.RawMessage(s)
		}
		return json.RawMessage("null")
	}
	out := make([]TeamMember, 0, len(live))
	for _, r := range live {
		m := TeamMember{ID: r.Id, Own: r.GetString("agent") == a.Record.Id, Status: r.GetString("status"), ObservedAt: r.GetDateTime("observedAt").Time(),
			Position: raw(r, "position"), Withheld: r.GetBool("positionWithheld"), Metrics: raw(r, "metrics")}
		if d := r.ExpandedOne("driver"); d != nil {
			m.Name = d.GetString("name")
		}
		if v := r.ExpandedOne("vehicle"); v != nil {
			m.Vehicle = v.GetString("label")
		} else {
			var ref struct {
				Name string `json:"name"`
			}
			_ = r.UnmarshalJSONField("vehicleRef", &ref)
			m.Vehicle = ref.Name
		}
		out = append(out, m)
	}
	return e.JSON(http.StatusOK, map[string]any{"serverTime": time.Now().UTC(), "company": a.Company.GetString("name"),
		"sharePosition": a.Membership.GetBool("shareLocation"), "members": out})
}
