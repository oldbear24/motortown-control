# Project status

Last updated: 2026-12-28. Specification: [`motor-town-claude-implementation-plan.md`](../motor-town-claude-implementation-plan.md).

✅ done and tested · 🟡 built, a named check is open · ⛔ blocked · ⬜ not built

## Milestones

| Phase | State | Open |
|---|---|---|
| 0 – Feasibility | 🟡 | Recording from a real drive (request 1) |
| 1 – Vertical slice | ✅ | Real telemetry follows with request 1; until then shown with the demo and native-format test packets |
| 2 – Map, fleet, routes | ✅ | Orientation of the in-game map (request 2) |
| 3 – Trips, analytics | ✅ | |
| 4 – Multiplayer | 🟡 | Shared map ✅; public multiplayer run open; live AI data ⛔; dedicated server connector ⬜ |
| 5 – Release | 🟡 | First release, test on a clean Windows PC, Coolify run, one-hour load test |

## Requirement changes since the specification

| Date | Change | Effect |
|---|---|---|
| 2026-12-28 | Users create organizations themselves and invite others; members see each other's information and location | Shared map moved into the core. Every member may pair their own agent ([ADR 0004](decisions/0004-organizations-and-location-sharing.md)) |
| 2026-12-28 | Coolant temperature is displayed | Live gauge, trip chart, and the game's own overheating flag |
| 2026-12-28 | Public GitHub repository, builds in GitHub Actions, simple Docker start | Single Compose file; the image includes the Windows agent |
| 2026-12-28 | The admin page must not open at startup | PocketBase's installer is disabled and tested |

## Telemetry fields

The decoder follows the protocol document installed with the game (revision 3) and reproduces all of its sample values that
we read, for protocol 1.0, 1.1 and 1.2. The document says that its samples are synthetic. **No field has been confirmed with a
recording from the running game yet.**

| Kind | Fields |
|---|---|
| Documented and implemented | Position, direction, speed, RPM, gear, inputs, fuel or battery, coolant temperature, overheating, engine damage, odometer, weights, trailers, speed limit, route distance, autopilot, vehicle key and name, money (opt-in) |
| Estimated, labelled as such | Distance from speed when no position exists; route times and income from the user's assumptions |
| Not in the protocol | Server, player, ownership, payment events, map name, other players, company AI vehicles |

## Company AI vehicles

Neither the native protocol nor the documented dedicated server API contains them ([matrix](multiplayer-capabilities.md)). Live
AI markers and status badges therefore do not exist. AI vehicles are fleet entries with notes that carry an author and a time.

## Test evidence (2026-12-28)

| Check | Result |
|---|---|
| Go unit and integration tests | Pass on Windows and, with the race detector, on Linux in CI |
| Official protocol samples | Pass on the development PC; skipped where the game is not installed |
| Decoder fuzzing | 45 s in CI, no crash |
| Isolation of organizations: REST, custom routes, realtime, relations, all roles | Pass |
| Pairing: expired, replayed, concurrent, guessed codes; revocation, rotation | Pass |
| Outage, PC shutdown during it, replay without gaps or duplicates | Pass; the outage lasted seconds, not the 30 minutes of the test matrix |
| Browser tests: two people, invitation, shared map, hiding, routes, trips, phone width | 12 of 12 pass in Chrome, on Windows and in CI |
| Whole path on Windows 11 with native-format packets | Pass (`scripts/smoke-test.ps1`) |
| Docker image, Compose, restart with data, README quick start from one file, backup script | Pass in CI. Docker is not installed on the development PC |
| Tray program: start, pairing data, upload, revocation | Pass on Windows in CI; menu not tested |
| Backup and restore | Pass as an automated test |
| Load: 10 agents, 20 dashboards | Pass for 40 s; numbers in [architecture.md](architecture.md) |
| Known vulnerabilities | None in called Go code or npm packages; one low alert without a fix ([security.md](security.md)) |

## Requests to the project owner

1. **Record real telemetry.** Turn on telemetry in the game ([steps](agent-setup.md)), stop the agent and run
   `agent capture --out captures/driving.capture.jsonl --duration 60s` while driving. Note speed, fuel and coolant temperature
   shown in the game at one moment. Useful scenarios: standing, accelerating, refuelling, with a trailer, leaving and entering a
   vehicle, and **once on a public multiplayer server**. The files stay on your PC.
2. **Compare the map direction:** drive towards north on the in-game map and note where the arrow points on our map.
3. **Try the tray program** on your PC. Its start and data path are tested automatically, its menu is not.
4. Optional: a map image that you may use, and the current dedicated server ReadMe if you run a server.
5. Decide on a license for the public repository. Without one, others may read the code but not reuse it.

## Deviations from the plan

- Tracks replace per-minute rollups (see architecture.md).
- `internal/backend/realtime` does not exist: PocketBase's realtime needed no additional code.
- The dedicated server connector was not built. The available description is unofficial, lacks coordinate units and the changed
  authentication, and there is no server to test with.
- The visible UI import (OCR) was not built; manual observations cover the need.
