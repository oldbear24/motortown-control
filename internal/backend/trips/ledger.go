package trips

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/orders"
	"github.com/oldbear24/motortown-control/internal/backend/routing"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	pumpM         = 150.0 // the vehicle stands next to the place that the map names
	latestEntries = 50
)

// saveLedger stores the changes of the balance. An entry is final once the vehicle has left.
func saveLedger(tx core.App, session *core.Record, list []drive.Entry, first int64) error {
	stored, err := tx.FindAllRecords("ledger", dbx.HashExp{"session": session.Id})
	if err != nil {
		return err
	}
	type key struct {
		kind string
		seq  int64
	}
	known := map[key]*core.Record{}
	for _, r := range stored {
		known[key{r.GetString("kind"), int64(r.GetInt("sequence"))}] = r
	}
	c, err := tx.FindCachedCollectionByNameOrId("ledger")
	if err != nil {
		return err
	}
	company := session.GetString("company")
	found := map[key]bool{}
	for _, x := range list {
		found[key{x.Kind, x.Seq}] = true
		r := known[key{x.Kind, x.Seq}]
		if r != nil && !r.GetBool("open") {
			continue
		}
		if r == nil {
			r = core.NewRecord(c)
			r.Load(map[string]any{"company": company, "session": session.Id, "driver": session.GetString("driver"), "sequence": x.Seq, "at": x.At, "kind": x.Kind,
				"position": x.Pos, "place": placeOf(tx, company, x.Kind, x.Pos)})
		}
		r.Load(map[string]any{"amount": x.Amount, "fuelL": x.FuelL, "energyKwh": x.EnergyKwh, "open": x.Open})
		if err := tx.Save(r); err != nil {
			return err
		}
	}
	for k, r := range known {
		switch {
		case !r.GetBool("open"):
		case k.seq < first: // a trip started before the vehicle was fast enough
			r.Set("open", false)
			if err := tx.Save(r); err != nil {
				return err
			}
		case !found[k]: // what the money was for became clear only later
			if err := tx.Delete(r); err != nil {
				return err
			}
		}
	}
	return nil
}

// placeOf names where money was spent or earned, or returns "".
func placeOf(app core.App, company, kind string, p *protocol.Position) string {
	if p == nil {
		return ""
	}
	switch kind {
	case drive.Fuel:
		return routing.PlaceNear(app, company, p.X, p.Y, pumpM, "fuel", "charger")
	case drive.Delivery:
		_, name := orders.Nearest(app, company, p)
		return name
	}
	return ""
}

// Account is what one vehicle earned and cost, as far as the balance of its drivers shows
// it. Money is nil when no drive of the vehicle had a visible balance.
type Account struct {
	Vehicle   string  `json:"vehicle"` // empty: not linked to a vehicle of the fleet
	Model     string  `json:"model"`
	Trips     int     `json:"trips"`
	DistanceM float64 `json:"distanceM"`
	// The trips with a visible balance. Only they can be compared with the money.
	MoneyTrips int     `json:"moneyTrips"`
	MoneyM     float64 `json:"moneyM"`
	MoneyS     float64 `json:"moneyS"`
	Money      *Money  `json:"money"`
}

// Money is split by what a change of the balance was probably for.
type Money struct {
	Delivery float64 `json:"delivery"`
	Income   float64 `json:"income"`
	Fuel     float64 `json:"fuel"`
	Road     float64 `json:"road"`
	Repair   float64 `json:"repair"`
	Other    float64 `json:"other"`
}

func (m *Money) add(kind string, amount float64) {
	switch kind {
	case drive.Delivery:
		m.Delivery += amount
	case drive.OtherIncome:
		m.Income += amount
	case drive.Fuel:
		m.Fuel += amount
	case drive.OnTheRoad:
		m.Road += amount
	case drive.Repair:
		m.Repair += amount
	default:
		m.Other += amount
	}
}

// Station is what fuel or electricity cost at one place.
type Station struct {
	Place    string         `json:"place"`
	Electric bool           `json:"electric"`
	Visits   int            `json:"visits"`
	Paid     float64        `json:"paid"`
	Amount   float64        `json:"amount"` // litres or kWh
	Last     float64        `json:"last"`   // price of the last visit
	LastAt   types.DateTime `json:"lastAt"`
}

func accounts(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	company := q.Get("company")
	if _, _, err := kit.Require(e, company); err != nil {
		return err
	}
	from, to, err := parseRange(e)
	if err != nil {
		return err
	}
	params := dbx.Params{"c": company, "from": from.Format(types.DefaultDateLayout), "to": to.Format(types.DefaultDateLayout), "driver": q.Get("driver"), "vehicle": q.Get("vehicle")}
	const who = `({:driver} = '' OR x.[[driver]] = {:driver}) AND ({:vehicle} = '' OR s.[[vehicle]] = {:vehicle})`

	var trips []struct {
		Vehicle  string  `db:"vehicle"`
		Model    string  `db:"model"`
		N        int     `db:"n"`
		Metres   float64 `db:"metres"`
		MoneyN   int     `db:"moneyN"`
		MoneyM   float64 `db:"moneyM"`
		MoneySec float64 `db:"moneyS"`
	}
	model := `COALESCE(json_extract(s.[[vehicleRef]], '$.name'), '')`
	paid := `json_extract(x.[[stats]], '$.earned') IS NOT NULL`
	if err := e.App.DB().NewQuery(`SELECT s.[[vehicle]] AS vehicle, ` + model + ` AS model, COUNT(*) AS n, COALESCE(SUM(CAST(x.[[distanceM]] AS REAL)), 0) AS metres,
		COALESCE(SUM(` + paid + `), 0) AS moneyN, COALESCE(SUM(CASE WHEN ` + paid + ` THEN CAST(x.[[distanceM]] AS REAL) END), 0) AS moneyM,
		COALESCE(SUM(CASE WHEN ` + paid + ` THEN x.[[durationS]] END), 0) AS moneyS
		FROM {{trips}} x JOIN {{sessions}} s ON s.[[id]] = x.[[session]]
		WHERE x.[[company]] = {:c} AND x.[[startedAt]] >= {:from} AND x.[[startedAt]] < {:to} AND ` + who + ` GROUP BY 1, 2`).Bind(params).All(&trips); err != nil {
		return err
	}
	type key struct{ vehicle, model string }
	keyOf := func(vehicle, model string) key {
		if vehicle != "" {
			return key{vehicle, ""} // a linked vehicle is one, whatever the game calls it
		}
		return key{"", model}
	}
	rows := map[key]*Account{}
	of := func(vehicle, model string) *Account {
		k := keyOf(vehicle, model)
		if rows[k] == nil {
			rows[k] = &Account{Vehicle: vehicle, Model: model}
		}
		return rows[k]
	}
	for _, t := range trips {
		a := of(t.Vehicle, t.Model)
		a.Trips, a.DistanceM = a.Trips+t.N, a.DistanceM+t.Metres
		a.MoneyTrips, a.MoneyM, a.MoneyS = a.MoneyTrips+t.MoneyN, a.MoneyM+t.MoneyM, a.MoneyS+t.MoneySec
		if t.MoneyN > 0 && a.Money == nil {
			a.Money = &Money{}
		}
	}

	type entry struct {
		ID      string         `db:"id" json:"id"`
		At      types.DateTime `db:"at" json:"at"`
		Driver  string         `db:"driver" json:"driver"`
		Vehicle string         `db:"vehicle" json:"vehicle"`
		Model   string         `db:"model" json:"model"`
		Kind    string         `db:"kind" json:"kind"`
		Amount  float64        `db:"amount" json:"amount"`
		FuelL   *float64       `db:"fuelL" json:"fuelL"`
		Energy  *float64       `db:"energyKwh" json:"energyKwh"`
		Place   string         `db:"place" json:"place"`
	}
	var entries []entry
	number := func(field string) string { return `CAST(NULLIF(x.[[` + field + `]], 'null') AS REAL) AS ` + field }
	if err := e.App.DB().NewQuery(`SELECT x.[[id]], x.[[at]], x.[[driver]], s.[[vehicle]], ` + model + ` AS model, x.[[kind]], x.[[amount]], ` + number("fuelL") + `, ` + number("energyKwh") + `, x.[[place]]
		FROM {{ledger}} x JOIN {{sessions}} s ON s.[[id]] = x.[[session]]
		WHERE x.[[company]] = {:c} AND x.[[at]] >= {:from} AND x.[[at]] < {:to} AND ` + who + ` ORDER BY x.[[at]] DESC`).Bind(params).All(&entries); err != nil {
		return err
	}
	type pump struct {
		place    string
		electric bool
	}
	stations := map[pump]*Station{}
	for _, x := range entries {
		a := of(x.Vehicle, x.Model)
		if a.Money == nil {
			a.Money = &Money{}
		}
		a.Money.add(x.Kind, x.Amount)
		amount, electric := x.FuelL, false
		if amount == nil {
			amount, electric = x.Energy, true
		}
		if x.Kind != drive.Fuel || amount == nil || *amount < 1 {
			continue
		}
		k := pump{x.Place, electric}
		s := stations[k]
		if s == nil { // the newest entry comes first
			s = &Station{Place: k.place, Electric: electric, Last: x.Amount / *amount, LastAt: x.At}
			stations[k] = s
		}
		s.Visits, s.Paid, s.Amount = s.Visits+1, s.Paid+x.Amount, s.Amount+*amount
	}
	list := make([]*Account, 0, len(rows))
	for _, a := range rows {
		list = append(list, a)
	}
	slices.SortFunc(list, func(a, b *Account) int {
		return cmp.Or(cmp.Compare(b.DistanceM, a.DistanceM), cmp.Compare(a.Vehicle+a.Model, b.Vehicle+b.Model))
	})
	pumps := make([]*Station, 0, len(stations))
	for _, s := range stations {
		pumps = append(pumps, s)
	}
	slices.SortFunc(pumps, func(a, b *Station) int {
		return cmp.Or(cmp.Compare(a.Paid/a.Amount, b.Paid/b.Amount), cmp.Compare(a.Place, b.Place))
	})
	latest := append([]entry{}, entries[:min(len(entries), latestEntries)]...)
	return e.JSON(http.StatusOK, map[string]any{"vehicles": list, "stations": pumps, "latest": latest})
}
