# Maps and roads

The project contains no map of the game. Without one, the map shows a coordinate grid in metres, your places and your tracks.
Import only material that you made or are allowed to use, and enter its source and license. **Do not import images or data
extracted from the game.**

## Coordinates

Positions are the game's world coordinates in metres (the game sends centimetres). X points to the right and Y down, which
keeps left and right correct. Which direction is north on the in-game map is not verified, so an uncalibrated grid may appear
rotated compared with it.

## Map image

An owner or administrator adds a PNG, JPEG or WebP image of up to 40 MB under **Agents → Maps and roads** and calibrates it: stop
at a place that you recognize on the image, click it and choose **Use my position**. Repeat this at places that are far apart and
not on one line.

| Points | Result |
|---|---|
| 2 | Scale, rotation and offset. Accuracy unknown |
| 3 | Also different scales and skew. Accuracy unknown |
| 4 or more | Best fit with an average error in metres |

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
Stops attach to the nearest point of a road within 75 m. If a stop is further away or no connection exists, the planner says so
and shows no distance. [`roads.json`](../data/demo/synthetic-map/roads.json) of the fictional demo town is an example.
