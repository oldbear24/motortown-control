package trips

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

// Earning is what one transport brought. The money is by how much the balance of the
// driver rose at the delivery. Deliveries without a rise or with a hidden balance are
// counted, but not used for the averages, because what they paid is not known.
type Earning struct {
	FromName   string  `json:"fromName"`
	ToName     string  `json:"toName"`
	Cargo      string  `json:"cargo"`
	CargoName  string  `json:"cargoName"` // known from jobs only
	Deliveries int     `json:"deliveries"`
	Kg         float64 `json:"kg"`
	PaidTimes  int     `json:"paidTimes"`
	Paid       float64 `json:"paid"`
	PaidKg     float64 `json:"paidKg"`
	Seconds    float64 `json:"seconds"` // from loading to unloading, of the paid ones
}

func earnings(e *core.RequestEvent) error {
	company := e.Request.URL.Query().Get("company")
	if _, _, err := kit.Require(e, company); err != nil {
		return err
	}
	from, to, err := parseRange(e)
	if err != nil {
		return err
	}
	list, err := e.App.FindRecordsByFilter("handlings", "company = {:c} && kg < 0 && open = false && at >= {:from} && at < {:to}", "-at", maxTripsQuery, 0,
		dbx.Params{"c": company, "from": from.Format(types.DefaultDateLayout), "to": to.Format(types.DefaultDateLayout)})
	if err != nil {
		return err
	}
	if failed := e.App.ExpandRecords(list, []string{"order"}, nil); len(failed) > 0 {
		for _, err := range failed {
			return err
		}
	}
	type key struct{ from, to, cargo string }
	rows := map[key]*Earning{}
	for _, h := range list {
		k, cargo := key{h.GetString("fromName"), h.GetString("siteName"), ""}, ""
		// The ramps of a factory lie side by side. A job knows which one was meant.
		if o := h.ExpandedOne("order"); o != nil {
			k, cargo = key{o.GetString("fromName"), o.GetString("toName"), o.GetString("cargoName")}, o.GetString("cargo")
		}
		if k.from == "" || k.to == "" {
			continue // without both places there is nothing to compare
		}
		r := rows[k]
		if r == nil {
			r = &Earning{FromName: k.from, ToName: k.to, Cargo: cargo, CargoName: k.cargo}
			rows[k] = r
		}
		kg := -h.GetFloat("kg")
		r.Deliveries++
		r.Kg += kg
		if paid := optional(h, "paid"); paid != nil && *paid > 0 {
			r.PaidTimes++
			r.Paid += *paid
			r.PaidKg += kg
			r.Seconds += h.GetDateTime("at").Time().Sub(h.GetDateTime("loadedAt").Time()).Seconds()
		}
	}
	out := make([]*Earning, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b *Earning) int {
		return cmp.Or(cmp.Compare(b.Paid, a.Paid), cmp.Compare(b.Deliveries, a.Deliveries), cmp.Compare(a.FromName+a.ToName+a.CargoName, b.FromName+b.ToName+b.CargoName))
	})
	return e.JSON(http.StatusOK, map[string]any{"transports": out})
}
