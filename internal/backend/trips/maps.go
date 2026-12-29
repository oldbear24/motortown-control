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
	return e.JSON(http.StatusOK, map[string]any{"maps": out})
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
