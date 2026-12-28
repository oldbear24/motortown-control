# Project status

Last updated: 2026-12-28. Specification: [`motor-town-claude-implementation-plan.md`](../motor-town-claude-implementation-plan.md).

Legend: ✅ done and tested · 🟡 built, verification pending · ⛔ blocked · ⬜ not started

## Milestones

| Phase | State | Notes |
|---|---|---|
| 0 – Feasibility | 🟡 | Official protocol document found in the game install; real capture still pending |
| 1 – Vertical slice | ⬜ | |
| 2 – Map, fleet, routes | ⬜ | |
| 3 – Trips, analytics | ⬜ | |
| 4 – Multiplayer | ⬜ | Live AI fleet data ⛔ (no supported source) |
| 5 – Release | ⬜ | |

## Requirement changes since the specification

| Date | Change | Effect |
|---|---|---|
| 2026-12-28 | Users can create an organization themselves and invite others; members see each other's info and location on the map | Shared live fleet moves from P2 to P0. See [ADR 0004](decisions/0004-organizations-and-location-sharing.md) |

## Environment findings

- Windows 11 Pro, Go 1.27.0, Node 22.23.4. Docker, WSL and `make` are not installed on the development machine.
- Motor Town is installed (Steam build 27623177). Telemetry output is currently **disabled** in the game's settings. This project never edits game settings.
