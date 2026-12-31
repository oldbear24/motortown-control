package trips

import (
	"encoding/json"
	"io"
	"net/http"
	"path"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
)

// agentMaps lists the calibrated map images of the organization for the Windows app.
func agentMaps(e *core.RequestEvent, a *pairing.Agent) error {
	maps, err := e.App.FindRecordsByFilter("map_datasets", "company = {:c} && kind = 'image' && image != ''", "created", 100, 0, dbx.Params{"c": a.Company.Id})
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, m := range maps {
		transform := m.GetString("transform")
		if transform == "" || transform == "null" {
			continue
		}
		credit := m.GetString("attribution")
		if credit == "" {
			credit = m.GetString("source")
		}
		// The file name is random, so it changes together with the picture.
		out = append(out, map[string]any{"id": m.Id, "file": m.GetString("image"), "width": m.GetInt("widthPx"), "height": m.GetInt("heightPx"),
			"transform": json.RawMessage(transform), "attribution": credit})
	}
	places, err := agentPlaces(e.App, a.Company.Id)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"maps": out, "places": places})
}

type agentPlace struct {
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Note string  `json:"note,omitempty"`
}

// agentPlaces lists everything that has a name: points of interest and production sites of
// the world, and the places that the organization has entered itself.
func agentPlaces(app core.App, company string) ([]agentPlace, error) {
	out := []agentPlace{}
	if w, err := app.FindRecordsByFilter("worlds", "company = {:c}", "-created", 1, 0, dbx.Params{"c": company}); err == nil && len(w) > 0 {
		var data struct{ Places, Sites []agentPlace }
		if json.Unmarshal([]byte(w[0].GetString("data")), &data) == nil {
			out = append(out, data.Places...)
			for _, s := range data.Sites {
				s.Kind = "site"
				out = append(out, s)
			}
		}
	}
	own, err := app.FindRecordsByFilter("map_points", "company = {:c}", "created", 1000, 0, dbx.Params{"c": company})
	if err != nil {
		return nil, err
	}
	for _, p := range own {
		out = append(out, agentPlace{Kind: p.GetString("type"), Name: p.GetString("label"), X: p.GetFloat("x"), Y: p.GetFloat("y")})
	}
	return out, nil
}

func agentMapFile(e *core.RequestEvent, a *pairing.Agent) error {
	m, err := e.App.FindRecordById("map_datasets", e.Request.PathValue("id"))
	if err != nil || m.GetString("company") != a.Company.Id || m.GetString("image") == "" {
		return kit.ErrNotFound
	}
	files, err := e.App.NewFilesystem()
	if err != nil {
		return err
	}
	defer files.Close()
	r, err := files.GetReader(path.Join(m.BaseFilesPath(), m.GetString("image")))
	if err != nil {
		return kit.ErrNotFound
	}
	defer r.Close()
	e.Response.Header().Set("Content-Type", r.ContentType())
	e.Response.WriteHeader(http.StatusOK)
	_, err = io.Copy(e.Response, r)
	if err != nil {
		panic(http.ErrAbortHandler) // the answer has started
	}
	return nil
}
