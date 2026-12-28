# Capability matrix: public multiplayer without admin access

Evidence: **D** = official document, **C** = community document, **O** = observed in a real recording.

## Own vehicle (native UDP)

| Data | Available | Evidence |
|---|---|---|
| Position, heading, speed, RPM, gear, inputs | Yes, while driving | D, O |
| Fuel, coolant temperature, odometer, weights, trailers, vehicle key and name | Yes, protocol 1.1/1.2 | D, O |
| Works as a multiplayer client | Stated: a client sends its local vehicle state | D. The recording of 2026-12-28 does not show whether it was made in multiplayer |
| While walking or as a passenger | No, the stream stops | D |
| Server name or identity | No – selected manually | D |

## Organization members

| Data | Available | How |
|---|---|---|
| Other members' position and driving state | Yes, if **they** run the connected app and share their location | Their own app uploads it; not taken from the game server |
| Players outside the organization | No | Out of scope by design |

## Company AI vehicles

| Field | Native UDP | Dedicated server API | Result |
|---|---|---|---|
| Identity | No (D) | Not documented (C) | ⛔ manual entry |
| Position, speed | No (D) | Not documented (C) | ⛔ unavailable |
| Assigned route | No (D) | Not documented (C) | ⛔ manual entry |
| Driving / idle / loading / stuck | No (D) | Not documented (C) | ⛔ manual observation |
| Fuel, cargo, revenue | No (D) | Not documented (C) | ⛔ unavailable |

`aiDriving` in the native protocol describes autopilot in the vehicle the player is sitting in. It is **not** a
company AI driver and is never shown as one.

**Gate result:** live AI tracking stays disabled. AI vehicles are managed as manual records whose observations
carry an author and a time.

## Dedicated server API (server owner only)

An [unofficial adaptation](https://docs.motortown.info/) of the server ReadMe documents version, player count and
list, delivery sites, housing and moderation calls. Authentication is a `password` query parameter over plain
HTTP, port 8080. The page does not mention the API key setting reported for 0.7.21, does not state coordinate
units and carries no license. It must be checked against the current server ReadMe before use.
