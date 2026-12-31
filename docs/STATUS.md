# Project status

Last updated: 2026-12-31. Specification: [`motor-town-claude-implementation-plan.md`](../motor-town-claude-implementation-plan.md).

✅ done and tested · 🟡 built, a named check is open · ⛔ blocked · ⬜ not built

## Milestones

| Phase | State | Open |
|---|---|---|
| 0 – Feasibility | 🟡 | Real drive recorded and verified ✅; public multiplayer to be confirmed (request 1) |
| 1 – Vertical slice | ✅ | The recorded drive was replayed through the real agent and server |
| 2 – Map, fleet, routes | ✅ | |
| 3 – Trips, analytics | ✅ | |
| 4 – Multiplayer | 🟡 | Shared map ✅; public multiplayer run open; live AI data ⛔; dedicated server connector ⬜ |
| 5 – Release | 🟡 | Version 0.8.0: image published, release is a draft; test on a clean Windows PC, Coolify run, one-hour load test |

## Requirement changes since the specification

| Date | Change | Effect |
|---|---|---|
| 2026-12-31 | Navigation to any place, fuel can be cancelled, CB radio | Texts instead of voice, heard only in range, both chosen by the owner ([ADR 0013](decisions/0013-destinations-and-cb-radio.md)) |
| 2026-12-30 | A picture of truck and trailers with the current cargo | On the driving pages and the second screen. The kind of vehicle is guessed from the name and the weight; the name of the cargo comes from the job |
| 2026-12-30 | Weight on every wheel; state of trailer tyres | The weight comes from the wheel loads of the game. Trailer tyres are ⛔: the game does not send them ([evidence](telemetry-protocol.md#weight-on-the-wheels-2026-12-30)) |
| 2026-12-29 | Jobs, warnings, driven distances, second screen, ranking, points of interest | Loading and unloading are derived from the weight; thresholds of our own are named in the code and the manual |
| 2026-12-29 | Navigation, earnings, suggestions, replay, convoy, challenges, notifications on phones | Payments are derived from the balance ([ADR 0011](decisions/0011-navigation-earnings-challenges-push.md)) |
| 2026-12-29 | Spoken directions, real travel times, profit by vehicle, goals and badges, race page, problem map | Learned from drives and derived from the balance and the race timer ([ADR 0012](decisions/0012-learned-from-drives.md)) |
| 2026-12-29 | Vehicle IDs were misunderstood | A positive ID is a number in the list of one owner; links now belong to a driver (ADR 0010) |
| 2026-12-29 | World files may contain a road network | Routes, chains and jobs use it. One-way roads and heights are unknown unless the file has them |
| 2026-12-29 | The app updates itself | Signed updates from the own server or GitHub ([ADR 0008](decisions/0008-automatic-updates.md)) |
| 2026-12-28 | Users create organizations themselves and invite others; members see each other's information and location | Shared map moved into the core. Every member may pair their own agent ([ADR 0004](decisions/0004-organizations-and-location-sharing.md)) |
| 2026-12-28 | Coolant temperature is displayed | Live gauge, trip chart, and the game's own overheating flag |
| 2026-12-28 | Public GitHub repository, builds in GitHub Actions, simple Docker start | Single Compose file; the image includes the Windows agent |
| 2026-12-28 | The admin page must not open at startup | PocketBase's installer is disabled and tested |
| 2026-12-28 | The map was empty | It opened at the origin of the game world. It now opens at the vehicles and draws driven roads |
| 2026-12-28 | Windows app instead of the agent, more telemetry, offline and without registration | [ADR 0005](decisions/0005-windows-app.md) |
| 2026-12-29 | Everything the game sends is recorded and shown, with history of tyre wear | All values in tracks, condition per trip ([ADR 0007](decisions/0007-everything-is-kept.md)) |
| 2026-12-29 | The real map, for private use | World files. The file itself is not part of the repository. This replaces the rule of the plan not to use the game's map, for the owner's own server only |
| 2026-12-29 | Cargo routes and production chains | Page **Production**, cargo at route stops |
| 2026-12-29 | "Link vehicle does not work" | Links are remembered per driver and model |
| 2026-12-28 | Discord login; administrators create their profile on the normal login page | [ADR 0006](decisions/0006-signing-in.md) |

## Telemetry fields

The decoder follows the protocol document installed with the game (revision 3) and reproduces all of its sample values that
we read, for protocol 1.0, 1.1 and 1.2. **A recording of a real drive confirms protocol 1.2**: 3,395 packets, none rejected, all
115,430 compared values equal to the game's own example decoder, and position, speed and odometer agree within about 1 %. Which
fields were seen and which were not is listed in [telemetry-protocol.md](telemetry-protocol.md).

| Kind | Fields |
|---|---|
| Documented and implemented | All values of protocol 1.2, except the three named in telemetry-protocol.md. Money only if the driver allows it |
| Estimated, labelled as such | Distance from speed when no position exists; route times and income from the user's assumptions |
| Not in the protocol | Wheels and tyres of trailers, server, player, ownership, payment events, map name, other players, company AI vehicles |

## Company AI vehicles

Neither the native protocol nor the documented dedicated server API contains them ([matrix](multiplayer-capabilities.md)). Live
AI markers and status badges therefore do not exist. AI vehicles are fleet entries with notes that carry an author and a time.

## Test evidence (2026-12-30)

| Check | Result |
|---|---|
| Go unit and integration tests | Pass on Windows and, with the race detector, on Linux in CI |
| Official protocol samples | Pass on the development PC; skipped where the game is not installed |
| Recorded drive replayed through agent and server | 999 m by position, 1,010 m by odometer, 8.17 L of fuel, no gaps or jumps |
| Decoder fuzzing | 45 s in CI, no crash |
| Isolation of organizations: REST, custom routes, realtime, relations, all roles | Pass |
| Pairing: expired, replayed, concurrent, guessed codes; revocation, rotation | Pass |
| Outage, PC shutdown during it, replay without gaps or duplicates | Pass; the outage lasted seconds, not the 30 minutes of the test matrix |
| Every value that the app can send is stored in the history and shown on the pages | Pass: compared field by field |
| A published map against the recorded drive | The drive lies on the road, in the right lane |
| Road network of a real map against the recorded drive | 999 m by road, 998 m driven; at most 5 m beside the road |
| Linking by number: two vehicles of one model, another driver, links of version 0.3.0 | Pass on the server |
| Linking a vehicle with a negative ID, restart, next drive | Pass in the browser and on the server |
| Jobs: loading, unloading, coupling a trailer, lost cargo, two deliveries, hidden position, foreign organizations | Pass with simulated weights. **Not yet seen with real cargo:** the recording had an empty trailer |
| Weight on the wheels against the weight of the vehicle | Real drives: within about 3 % while standing for 15 of 19 models ([numbers](telemetry-protocol.md#weight-on-the-wheels-2026-12-30)) |
| Navigation on a real map with the recorded drive | The way follows the road and names the next turn and the nearest fuel station. **Not yet driven in the game** |
| Earnings: payment, toll on the way, hidden balance | Pass with simulated balances. In the recording, the balance changed once, by a toll. **A real payment has not been seen yet** |
| Accounts: fuel, toll, repair, delivery in two parts, other purchases, leaving the vehicle for a moment, hidden balance | Pass; the ledger adds up to the change of the balance. **Only the toll has been seen in a real drive** |
| Travel times: two drives, with and without cargo, the way back, unknown roads, calculated twice | Pass. On the real map, 4.4 km: 186 s estimated, 185 s driven |
| Laps: late reports, pause, holes, joining later, disqualification, courses of one lap | Pass with simulated timers. **A real race has not been recorded yet** |
| Voice: six whole drives with the same sentences in the app and on the website; speech of Windows into memory, without sound | Pass. **Not yet heard in the game** |
| Destination: search, map, arrival, cancelling fuel, a destination and a job; kept while the window of the app is closed | Pass. **Not yet driven in the game** |
| CB radio: in range, out of range, hidden position, parked, another organization, realtime, all roles, deletion after 12 hours | Pass. **Not yet used by two real drivers** |
| Challenges: speeds up to 288 km/h, laps, shortcuts, autopilot, pause, respawn, holes | Pass |
| Notifications: encryption against the example of RFC 8291, unknown services, ended subscriptions, shared devices | Pass. The worker shows a message in Chrome in CI. **Not yet sent to a real phone** |
| Browser tests: 39, for the website, sign-in, maps, production, linking, history, goals, profit, laps, problem places, voice and the app from an offline drive to the website | Pass in Chrome on Windows; in CI with every change |
| Whole path on Windows 11 with native-format packets | Pass (`scripts/smoke-test.ps1`) |
| Docker image, Compose, restart with data, README quick start from one file, backup script | Pass in CI. Docker is not installed on the development PC |
| The app with its real window: recording, upload, closing the window, second start | Pass on Windows in CI. The menu of the tray icon is not tested |
| Upgrade from 0.1.0 to 0.2.0 (published images) and from the last published version to the current one, with data | In CI with every change of `main` |
| Automatic update: foreign signature, during a drive, hidden and open window, restart, no window opens by itself | Pass with real programs, without a window on the development PC (`scripts/update-test.ps1`), with the window in CI. **Real updates** on the owner's PC: 0.4.0 to 0.5.0 worked; 0.5.0 to 0.6.0 was installed while quitting, then the previous version was started by accident. Fixed in 0.7.0 |
| Sign-in with Discord | Pass against a simulated Discord. Not tried with a real Discord application |
| Backup and restore | Pass as an automated test |
| Load: 10 PCs, 20 dashboards | Pass for 40 s; numbers in [architecture.md](architecture.md) |
| Known vulnerabilities | None in called Go code or npm packages; one low alert without a fix ([security.md](security.md)) |

## Requests to the project owner

1. **Deliver one real load** with a job taken and **Send my money balance too** turned on (restart the app after that), and fill up on the way. It shows whether jobs
   complete themselves, and whether payments and fuel are recognized. Compare it with **Analytics → Latest changes of the balance**.
   Also useful: one race or time attack in the game, and a drive with **Read directions and warnings aloud**.
2. **Turn on notifications** on your phone (My profile) and press **Send a test**.
3. **Was the recording made on a public multiplayer server?** If not, please make another one there. Also useful: refuelling, a loaded
   trailer, and leaving and entering a vehicle, with the speed, fuel and coolant temperature that the game shows at one moment.
4. **Look at the vehicle ID** under Driving → All values for: a truck from your garage, the same truck after storing it and after restarting the game, and a
   rented one. That confirms or corrects [the meaning of the ID](telemetry-protocol.md#vehicle-id).
5. **Try the app** on your PC, including the menu of the icon next to the clock.
6. **Create the Discord application** ([steps](deployment.md#discord)) and try to sign in.
7. Optional: the current dedicated server ReadMe if you run a server.
8. Decide on a license for the public repository. Without one, others may read the code but not reuse it.

## Deviations from the plan

- Tracks replace per-minute rollups (see architecture.md).
- `internal/backend/realtime` does not exist: PocketBase's realtime needed no additional code.
- The dedicated server connector was not built. The available description is unofficial, lacks coordinate units and the changed
  authentication, and there is no server to test with.
- The visible UI import (OCR) was not built; manual observations cover the need.
