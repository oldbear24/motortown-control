# Maps and roads

**The map draws itself:** every road that a member drives appears on it and stays. Routes, production chains and jobs measure their distances along these
roads; ways that nobody has driven yet are straight lines and marked as such. Bridges look like crossings, because the recording has no height. This is the organization's own data and needs no
preparation. Roads from hidden positions are not drawn.

The game's own map is not included, because it belongs to its developers. You can add images, road data or a complete world file. Import only
material that you made or are allowed to use, and enter its source and license. Everything you import stays on your server and is visible to the
members of your organization only.

## Coordinates

Positions are the game's world coordinates in metres (the game sends centimetres). X points to the right and Y down, which
keeps left and right correct. North is up, as on the map in the game: a recorded drive lies exactly on the road of a published map in this
orientation.

## Map image

An owner or administrator adds a PNG, JPEG or WebP image of up to 40 MB under **App → Maps and roads** and calibrates it: stop
at a place that you recognize on the image, click it and choose **Use my position**. Repeat this at places that are far apart and
not on one line.

You can add several images, for example one for each region. All calibrated images are shown together.

| Points | Result |
|---|---|
| 2 | Scale, rotation and offset. Accuracy unknown |
| 3 | Also different scales and skew. Accuracy unknown |
| 4 or more | Best fit with an average error in metres |

## World file

One zip file adds everything at once: **App → Maps and roads → Import world file**. The images need no calibration, and the pages **Production**
and **Routes** use its sites. A new file with the same name replaces the old one. The map also appears in the Windows app.

The zip file contains the images and `world.json`:

```json
{
  "format": 2, "name": "My island", "version": "1", "source": "Own drawing", "license": "Own work", "attribution": "",
  "images": [ { "file": "map.webp", "widthPx": 2000, "heightPx": 1000, "minX": -1000, "minY": -500, "maxX": 1000, "maxY": 500 } ],
  "cargos": [ { "id": "ore", "name": "Iron ore", "massKg": 1000 }, { "id": "coil", "name": "Steel coil" } ],
  "sites": [
    { "id": "mine", "name": "North mine", "kind": "Mine", "area": "North", "x": -400, "y": -200,
      "recipes": [ { "out": [ { "of": ["ore"], "n": 1 } ], "seconds": 60 } ] },
    { "id": "ramp", "name": "Ore ramp", "kind": "Ramp", "x": 480, "y": 190, "accepts": ["ore"], "feeds": ["mill"] },
    { "id": "mill", "name": "Steel mill", "kind": "Factory", "x": 500, "y": 200,
      "recipes": [ { "in": [ { "of": ["ore"], "n": 20 } ], "out": [ { "of": ["coil"], "n": 1 } ], "seconds": 120 } ] }
  ],
  "stops": [ { "name": "Town hall", "x": 10, "y": 20 } ],
  "places": [ { "kind": "fuel", "name": "Harbour fuel", "x": 300, "y": -200, "note": "Diesel" }, { "kind": "town", "name": "Newport", "x": 200, "y": 200 } ]
}
```

- `minX` and `minY` are the left and upper edge of an image in metres. Several images of up to 3,000 pixels need less memory on phones than a big one.
- `of` lists the kinds of cargo of which any will do. A recipe without `in` runs by itself. One without `out` uses the cargo up, or makes the site
  faster if `speed` is above 1.
- `roads` is an optional network with `nodes` and `edges` as described [below](#roads). Distances of routes, production chains and jobs then follow it.
- `places` are points of interest (format 2, since version 0.4.0). Known kinds: `town`, `landmark`, `fuel`, `charger`, `car_wash`, `weigh_station`,
  `dealer`, `parking_large`, `parking`, `house`, `race_track`. Others are shown with a general icon.
- `accepts` is what can be delivered, `feeds` the sites that use it. That describes factories with separate ramps.

At most 64 MB, 40 images, 2,000 kinds of cargo, 5,000 sites and 5,000 places.

## Roads

Road distances need a JSON file with nodes and directed connections:

```json
{
  "nodes": [ { "id": "depot", "x": -140, "y": 690 }, { "id": "mill", "x": 560, "y": 820 } ],
  "edges": [ { "from": "depot", "to": "mill", "lengthM": 740, "speedKmh": 50, "class": "street", "twoWay": true } ]
}
```

- `x`, `y`, `lengthM`: metres. Without `lengthM`, the straight distance between the nodes is used, so give curves several nodes.
- `speedKmh`: typical speed. If any connection has none, travel times need an average speed entered in the route.
- `twoWay`: without it, a connection can only be driven from `from` to `to`.

At most 100,000 nodes, 400,000 connections and 20 MB. An imported network cannot be changed; import a new version instead.
Stops attach to the nearest point of a road within 100 m. If a stop is further away or no connection exists, the planner says so
and shows no distance. [`roads.json`](../data/demo/synthetic-map/roads.json) of the fictional demo town is an example.
