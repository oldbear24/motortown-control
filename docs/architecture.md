# Architecture

```mermaid
flowchart LR
  G[Motor Town] -->|UDP 127.0.0.1:33330| A[Windows agent]
  A -->|HTTPS, 1 sample per second| S[Go server with embedded PocketBase]
  S --> D[(SQLite)]
  S -->|REST and SSE| B[Browser]
```

One process and one SQLite writer. The agent only makes outgoing connections. PocketBase provides accounts, access rules,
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
| `jobs`, `integrations` | Trips every 15 s, alerts, retention; Discord |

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

Tracks are thinned to points at least 5 s and 5 m apart. They replace the per-minute rollups suggested by the plan: they
carry the same measures at a finer resolution and also feed the charts.

## Agent (`internal/agent`)

UDP receive → decode → sample and session → queue → upload, each in its own goroutine with a bounded queue. While the server
is reachable, samples stay in memory. When it is not, they are written to disk in files of 15, up to 50 MB or 20 hours; then
the oldest are dropped and counted. Samples carry the time of the game's own clock, so a busy PC that
reads packets late does not distort speed or distance. A session ends after 2 minutes of silence, a vehicle change, a game restart or 12 hours.

## Web (`web/src`)

React with TanStack Query. `lib/data.ts` loads a collection once and applies realtime events to it, and reloads after a
reconnect. Ages are calculated with the server's clock. `features/map/worldMap.ts` contains all Leaflet code.

## Capacity

Measured on the development PC with `make load` (40 s, 2026-12-28): 10 agents at 1 Hz and 20 dashboards. All 8,020 updates
arrived; median 9 ms, 95 % within 63 ms, slowest 457 ms. The database grows by about 1.2 KB per sample, or about 1 GB if ten
people drove for 24 hours, which is also where the default retention stops it. The one-hour run of the test matrix is open.
