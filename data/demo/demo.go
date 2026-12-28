// Package demo contains the original, fictional demo world "Lomnice Bay". It has no
// relation to the game's map and is used only in demo organizations and tests.
package demo

import _ "embed"

// Roads is the road graph in the import format of the server.
//
//go:embed synthetic-map/roads.json
var Roads []byte

// Loops are closed drives through named nodes of the graph, one per simulated vehicle.
var Loops = [][]string{
	{"harbor", "quay", "market", "station", "mill", "depot", "harbor"},
	{"depot", "quarry", "ridge", "lake", "mill", "depot"},
	{"market", "terminal", "airfield", "farm", "station", "market"},
}

// Places are the named points of interest.
var Places = []struct{ Node, Label, Type string }{
	{"harbor", "Harbor", "delivery"}, {"market", "Market Square", "bus_stop"}, {"station", "Central Station", "bus_stop"},
	{"mill", "Old Mill", "bus_stop"}, {"depot", "Main Depot", "depot"}, {"quarry", "Granite Quarry", "delivery"},
	{"airfield", "Airfield", "taxi"}, {"terminal", "Freight Terminal", "delivery"}, {"farm", "Hill Farm", "delivery"},
	{"beach", "Beach Garage", "garage"}, {"lake", "Lake Fuel Stop", "fuel"},
}
