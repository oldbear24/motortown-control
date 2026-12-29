# Architecture

```mermaid
flowchart LR
  G[Motor Town] -->|UDP 127.0.0.1:33330| A[Windows app]
  A --> L[(Local SQLite)]
  A -->|HTTPS, 1 sample per second| S[Go server with embedded PocketBase]
  S --> D[(SQLite)]
  S -->|REST and SSE| B[Browser]
```

One server process and one SQLite writer. The app works without the server and only makes outgoing connections. PocketBase provides accounts, access rules,
collections and realtime; Go code adds what needs a transaction or a calculation.

## Server (`internal/backend`)

| Package | Responsibility |
|---|---|
| `kit` | Configuration, error format, strict JSON, roles, secrets, rate limits |
| `migrations` | Collections, indexes and access rules |
| `auth` | Registration, organizations, invitations, members, export, demo data |
| `pairing` | One-time codes, agent credentials, heartbeat, rotation, revocation |
| `ingest` | Validation, deduplication, sessions, live state |
| `trips` | Trip calculation, track, history, analytics, CSV |
| `routing` | Routes, road graphs, estimates, map calibration |
| `fleet` | Hooks that keep every relation inside one company |
| `jobs`, `integrations` | Trips every 15 s, warnings, weekly summary, retention; Discord |
| `orders`, `worlds` | Jobs for members, matched with loading and unloading; imported worlds |
| `challenges` | Time challenges: finds valid times in the drives |
| `goals`, `races` | Goals and badges; laps from the timer of the game and their tracks |
| `push` | Notifications for browsers and phones (Web Push) |

### Ingest

A batch is one transaction. Samples are unique by session and sequence, so a retry changes nothing. The live record is
replaced only by a higher `(session ordinal, sequence)`. The ordinal is a counter stored by the agent, so neither replayed
batches nor a wrong PC clock can move the live state backwards. A clock error above two seconds is measured when a session
starts and then applied to the whole session, which keeps time differences exact.

### Trips

`trips.Compute` is a pure function of the stored samples. New samples mark a session as dirty; a job recalculates it, so work
survives a restart. A trip starts with movement and ends after 10 minutes of standing, a gap of 2 minutes or the end of the
session. Movements under 100 m are ignored. Distance comes from positions, else the odometer, else speed over time, and the
method is stored. Jumps that are impossible at the reported speed are not counted. Rising fuel is a refuel.

Tracks keep all values every 5 s while driving and every 30 s while standing, plus the positions in between, so the line follows the road. They
replace the per-minute rollups suggested by the plan. The condition of the vehicle is stored with the trip and outlives its track. Points of open
drives stay in memory (`drive.Buffer`), so only new samples are read.

From the same points come loading and unloading, the ledger of the balance, laps and problem places. Finished trips teach the server the speeds of the roads
(`routing.Learn`, ADR 0012); it remembers up to which sample a trip was learned, so nothing counts twice.

## Windows app (`cmd/app`, `internal/agent`)

UDP receive → decode → sample and session → local database, each step with a bounded queue. `runner.Engine` works the same with and
without a connection. While connected, it uploads from the database: the open drive first, then older ones in order. `ui` is the
interface for the window, `store` the database, `voice` the rules of the spoken directions and `speech` the voice of Windows. `cmd/agent` is the same engine on the command line.

Samples carry the time of the game's own clock, so a busy PC that reads packets late does not distort speed or distance. A session ends
after 2 minutes of silence, a vehicle change, a game restart or 12 hours.

Trips, tracks and roads are calculated by `internal/shared/drive`, which the server uses too.

## Web (`web/src`)

React with TanStack Query. `lib/data.ts` loads a collection once and applies realtime events to it, and reloads after a
reconnect. Ages are calculated with the server's clock. `features/map/worldMap.ts` contains all Leaflet code. `src/desktop` is the
interface of the Windows app and shares these components.

## Capacity

Measured on the development PC with `make load` (40 s, 2026-12-28): 10 PCs at 1 Hz with full tyre data and 20 dashboards. All 8,000
updates arrived; median 22 ms, 95 % within 231 ms, slowest 904 ms. The database grows by about 2.3 KB per sample, or about 2 GB if ten
people drove for 24 hours, which is also where the default retention stops it. Since schema 3, a sample of a vehicle with six wheels takes 2.6 KB, and tracks take 1.7 MB per hour of
driving; `APP_TRACK_RETENTION` (30 days) limits them. Adding 15 samples to a drive of 2 hours takes 13 ms. The one-hour run of the test matrix is open.
