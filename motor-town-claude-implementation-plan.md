# Motor Town Fleet Manager — Claude Code implementation plan
**Revision:** 1.0 · 2026-12-28  
**Target:** Browser-first, self-hosted application for Motor Town: Behind the Wheel, with a lightweight Windows agent.  
**Primary use case:** A player on a public multiplayer server, without server administrator access. Also support private/dedicated servers when an authorized API is available.

## 1. Instructions for Claude Code

You are the lead developer. Build this project in the current repository as a maintainable, testable application. Use PocketBase as the central backend to minimize development effort. Do not build a parallel generic backend, auth system, database ORM or custom websocket broker unless a measured requirement makes it necessary.

1. Inspect the repository, existing conventions, and available toolchain before changing anything.
2. If starting with an empty repository, use the structure and stack below. Preserve existing project conventions where reasonable.
3. Create `docs/STATUS.md` and `docs/decisions/` first. Track each milestone, blockers, test evidence, protocol findings and decisions. Update status after each phase.
4. Implement Phase 0 before promising live data. The game must provide real data for every live metric. Never invent packet layouts, AI vehicle positions or fuel levels.
5. Keep unavailable metrics nullable and visibly marked unavailable. Clearly distinguish genuine, estimated, simulated, and last-known data.
6. Build a vertical slice early: agent -> PocketBase -> browser. Use a clearly labeled simulator for automated tests and development.
7. Make small, coherent commits. Add tests alongside each feature and run the relevant checks before committing. Do not push, publish or deploy externally without authorization.
8. Do not access other players' private data, bypass multiplayer restrictions, intercept protected traffic, inject code into the game, or automate gameplay. Prefer explicitly supported local telemetry, authorized server APIs, user-provided data and optional user-triggered import.
9. Do not extract, redistribute or recreate proprietary game maps or visual assets. Support licensed/authorized map assets supplied by the administrator, with attribution documented.
10. If actual gameplay fixtures, a private server credential, permitted map resources or a Windows test machine are required, list the exact user action needed and continue all independent work.

**Definition of success:** A player can install a small Windows agent, pair it with their browser account, enable Motor Town telemetry, see current driving data and map position where available, review trips, maintain a fleet inventory, and plan routes. Live company AI tracking is enabled only if an authorized, reliable source is demonstrated.

---

## 2. Scope and priorities

| Priority | Feature | Delivery rule |
|---|---|---|
| P0 | Account login, workspaces/companies and agent pairing | Required |
| P0 | Official local UDP telemetry ingestion | Required; verify actual packet layout |
| P0 | Live browser dashboard and agent health | Required |
| P0 | Fleet inventory, personal/AI distinction, manual vehicle/route assignment | Required |
| P0 | Interactive map and route editor | Required; authorized map or coordinate-grid fallback |
| P0 | Docker deployment and Windows release | Required |
| P1 | GPS trails, trip recording and analytics | Based on verified telemetry fields |
| P1 | AI fleet status and positions | Conditional on authorized data source |
| P1 | Dedicated server API connector | Optional and requires server owner approval |
| P1 | Road graph routing and profitability estimator | Requires reliable map/road or user-entered data |
| P2 | Shared live fleet, notifications, Discord webhooks, mobile PWA | After secure core |
| P2 | Automatic update distribution, advanced analytics and export | After reliable MVP |

Multiplayer is not an optional add-on: model each session against a game server namespace, and isolate companies and users. Own UDP telemetry should not depend on access to the game server API. Multiplayer AI fleet data is a separate capability.

### Not in scope
Driving bots, automatic route execution, game modification/injection, obtaining hidden server information, modifying game saves, remote game administration, public leaderboard of unrelated players, paid SaaS/billing, or replacing the in-game company system. Route planning is advisory and changes only the companion application's records.

---

## 3. Known facts and verification boundaries

- Motor Town update 0.7.20 documents outbound UDP driving telemetry in Motor Town and Forza Data Out formats; patch notes mention trailer count, cargo weight of connected trailers and combined gross weight for Motor Town UDP telemetry v1.2.
- Community setup documentation gives Options > Gameplay > Enable Telemetry Output, format Motor Town v1, target address 127.0.0.1 and port 33330 as a usable local setup. Confirm actual labels/defaults in the installed game.
- Native telemetry is for the vehicle the local player drives. Verify how it behaves when not driving, disconnected, switching vehicles, paused, or connected to public multiplayer.
- The documented dedicated server API includes version, player list with coordinates/current vehicle, delivery sites and housing. It does NOT document a fleet-wide AI vehicle position/status endpoint in the referenced documentation. New game versions may differ.
- In version 0.7.21, the server API credential setting reportedly changed from HostWebAPIServerPassword to HostWebAPIServerApiKey. Review the current distributed dedicated server ReadMe and sample configuration before implementing its authentication scheme.
- Do not infer vehicle ownership from the model name or assume a player's location is an AI company vehicle's location.
- Use only data provided by the game through supported interfaces or explicitly supplied by the user. An optional screen-based import can read only currently visible company data, with user consent and no gameplay automation; do not pretend this produces continuous GPS tracking.

### Reference sources (verify current versions and licenses)
- Official game patch notes: https://store.steampowered.com/news/app/1369670/view/689774035226069101
- 0.7.21 patch notes mirror: https://steamdb.info/patchnotes/27589408/
- Dedicated server API (community interpretation): https://docs.motortown.info/
- Community telemetry project/setup: https://github.com/EkoZilla/MotorHub
- PocketBase docs: https://pocketbase.io/docs/
- Extending PocketBase in Go: https://pocketbase.io/docs/go-overview/
- PocketBase auth: https://pocketbase.io/docs/authentication/
- Deployment guidance: https://pocketbase.io/docs/going-to-production/

Review source licenses before reuse. Prefer official protocol documentation or independently validated packet fixtures. Do not copy code with incompatible or absent licensing. Do not treat community documentation as a guaranteed protocol contract.

---

## 4. Architecture — PocketBase-first

### Stack
- **Backend:** PocketBase embedded in a Go application (single process), with small custom Go routes and hooks for agent enrollment, telemetry ingestion, validation and rollups.
- **Database:** PocketBase-managed SQLite, migrations committed to Git. No additional DB service for MVP.
- **Frontend:** React, TypeScript (strict), Vite, Tailwind or an equivalent small component system; TanStack Query for custom REST calls, official PocketBase JS SDK for authentication, CRUD and realtime collection subscriptions.
- **Map:** Leaflet + CRS.Simple for the fictional game world. No street-map provider for in-game geography. Separate coordinate transform, map source and route graph.
- **Charts:** Recharts or equivalent, with responsive and accessible data tables.
- **Agent:** Go, Windows x64, standalone binary. Go UDP listener, HTTPS client, local durable bounded spool, Windows Credential Manager/DPAPI for secrets. User-level tray process or scheduled task; Windows service optional.
- **Communication:** Agent-initiated HTTPS requests with bounded JSON batches. PocketBase SDK realtime (SSE) to update browser state. Add WSS for agent streaming only if latency measurements justify it.
- **Hosting:** Single Docker container with persisted PocketBase data directory, behind Coolify/Traefik HTTPS. Build and serve frontend from the same origin as PocketBase.
- **Dependency policy:** Pin supported toolchain versions and exact PocketBase release at project creation; commit lockfiles, audit dependencies and read migration notes before upgrades.

PocketBase accelerates this project because it supplies auth collections, access rules, admin UI, database migrations, realtime subscriptions and CRUD. Use custom code only for domain behavior and agent transport. PocketBase is still a pre-1.0 product and its documentation cautions against production-critical use without accepting migration/compatibility work. This home-hosted gaming project is an appropriate initial scope; preserve a storage abstraction for potential future migration if scale demands it.

### Data flow

```mermaid
flowchart LR
  G[Motor Town client] -->|Native UDP on localhost| A[Windows Go agent]
  M[Optional authorized data source] --> A
  A -->|HTTPS pairing and telemetry batches| P[PocketBase + Go routes]
  P --> D[(SQLite / pb_data)]
  P -->|Realtime SSE + REST| B[React browser / phone]
  B -->|Fleet and route CRUD| P
  S[Optional authorized dedicated API] --> P
```

The agent never needs an inbound internet port, admin access to a public game server, SSH access, or a PocketBase administrator credential. The backend never connects directly to the gaming PC. Default UDP listener is local loopback; a remote LAN source is opt-in. The game API, if used, must be accessed only within its authorized network or protected channel.

### Technical targets (validate, not claims)
- Dashboard shows a new sampled active-vehicle snapshot within 2 seconds on a healthy local connection.
- Agent sends nominal 1 Hz browser-grade samples, with configurable downsampling and optional burst data for diagnostics. Do not persist the game's full-rate raw UDP stream by default.
- Agent reconnects with exponential backoff and jitter; offline queue bounded by an explicit time/size budget.
- Start with one self-hosted instance, up to 10 connected agents and 20 dashboard viewers as a test target; scale only after measuring.
- No privileged Windows process needed for ordinary operation; small idle resource usage and no effect on game input.

---

## 5. Repository layout

```text
/
  README.md
  AGENTS.md
  .env.example
  Makefile
  go.mod
  go.sum
  cmd/
    server/main.go
    agent/main.go
    telemetry-fixture/main.go
  internal/
    backend/
      migrations/
      auth/
      pairing/
      ingest/
      fleet/
      trips/
      routing/
      realtime/
      jobs/
      integrations/
    agent/
      config/
      credentials/
      udp/
      decoder/
      providers/
      transport/
      spool/
      diagnostics/
      tray/
    shared/
      protocol/
      units/
  web/
    src/
      app/
      features/
        auth/
        dashboard/
        fleet/
        map/
        routes/
        trips/
        settings/
      components/
      lib/
      types/
    package.json
    package-lock.json
    vite.config.ts
  data/
    demo/
      synthetic-map/
      synthetic-telemetry/
    maps/                # metadata and licensed/user-provided imports
  deploy/
    Dockerfile
    compose.yaml
    coolify.md
  scripts/
    build-agent.ps1
    smoke-test.ps1
    backup.sh
  docs/
    STATUS.md
    architecture.md
    telemetry-protocol.md
    agent-setup.md
    multiplayer-capabilities.md
    map-import.md
    API.md
    security.md
    deployment.md
    decisions/
  .github/workflows/
    ci.yml
    release.yml
```

Do not commit game binaries, copyrighted map tiles, raw user identifiers, live credentials, personally identifying packet captures or the production PocketBase data directory. Commit synthetic and sanitized protocol test fixtures where permitted.

---

## 6. Data acquisition and telemetry contract

### Provider model
Separate data acquisition from presentation:

| Provider | Where it runs | Capabilities |
|---|---|---|
| Native UDP | Windows agent | Personally driven vehicle; exact fields determined by verification |
| Dedicated API | Backend on authorized network | Documented server, player and cargo information; no assumed AI fleet endpoint |
| Manual/import | Browser | Owned fleet, routes and user-entered known values |
| Optional visible UI import | Agent or browser | User-approved snapshot of visible company fields; no hidden data or continuous location guarantee |
| Synthetic demo | Agent/tests | Fake data with a permanent demo/source label; never mixed into real workspaces |

Each provider publishes capability metadata for supported fields. A capability must not be enabled without a real verified source. Values that are missing, unavailable, obsolete or invalid are distinct.

### Phase 0 packet study
1. Confirm the game version and telemetry setting on a real installation. Create a capture utility receiving only the intentionally configured localhost UDP stream.
2. Save a short sanitized capture for each validation scenario: stationary, accelerating, braking, shifting, steering, fuel changes (if emitted), attached trailer, entering/exiting a vehicle, public multiplayer, and disconnecting. Obtain a user-approved game screenshot or notes for numerical comparison.
3. Record payload length, version markers, endianness, update frequency, field units and invalid values. Compare against official documentation or licensed public references. Do not infer semantics from one packet alone.
4. Implement a versioned decoder with length checks, finite numeric checks and limits. Unknown packet versions must be rejected or handled explicitly. Never silently parse a different structure.
5. Unit-test exact known values and malformed/truncated/oversized packets. Fuzz the decoder. Document each field as verified, unknown, or absent.
6. Determine whether coordinates, game session identity, vehicle model/ID, speed, RPM, gears, fuel, cargo and trailer information are actually emitted. If vehicle identity is absent, allow manually linking the live session to an owned fleet record instead of guessing.
7. Collect evidence for public multiplayer in `docs/multiplayer-capabilities.md` and create a feature matrix listing verified and unsupported fields.

### Normalized schema (application-owned, NOT the game packet format)

```json
{
  "schemaVersion": 1,
  "batchId": "random-uuid",
  "agentSessionId": "random-uuid",
  "samples": [
    {
      "sequence": 1,
      "capturedAt": "2026-12-28T15:00:00Z",
      "source": "native_udp",
      "gameVersion": null,
      "gameServerRef": null,
      "vehicleRef": null,
      "position": null,
      "speedKmh": 72.0,
      "rpm": 1850,
      "gear": null,
      "fuelL": null,
      "fuelPercent": null,
      "grossWeightKg": null,
      "trailerCargoWeightKg": null,
      "trailerCount": null,
      "headingDeg": null,
      "isDriving": true
    }
  ]
}
```

The numeric values shown are examples only. Use explicit SI units or documented converted values, never treat unknown fuel as zero. Use nulls for unavailable fields. Retain source and observed timestamp separately from server receive time. Do not store any user/company ownership claims from telemetry without checking server-side authorization.

### Live state and lifecycle
- Separate agent connectivity (heartbeat) from game connectivity (valid packet received) from driving status (verified signal). A connected agent can have no game running.
- On no packets for 5 seconds mark game data stale; after 15 seconds show no telemetry. These thresholds are configurable and tested.
- Distinguish stale last-known position from current position. Never extrapolate AI vehicles as if tracked live.
- Track session start/end and vehicle switches from confirmed signals or manual association. If these cannot be detected, use explicit recording controls.
- Deduplicate by agent + agentSessionId + sequence; accept bounded out-of-order batches while avoiding regression of newest live state.
- Server restarts and agent clock skew must not corrupt latest snapshots or trip totals.

---

## 7. PocketBase collection design

Use committed Go migrations and collection API rules. Index foreign keys and common time queries. Separate hot telemetry from durable configuration. PocketBase generates record IDs; external IDs remain explicit. All tenant-owned records have a company relation.

| Collection | Fields / intent |
|---|---|
| users (auth) | Display name, verified email as configured, preferences |
| companies | Name, owner relation, timezone, currency label, default map |
| memberships | Company, user, role owner/admin/dispatcher/viewer; unique company/user |
| agents | Company, registeredBy, name, platform, version, capabilities, lastSeen, state, revocation |
| pairing_codes | Company, createdBy, hashed one-time secret, expiry, attempt count, usedAt |
| agent_credentials | Agent, token digest, issuedAt, expiresAt/revokedAt; API rules locked |
| game_servers | Company, name, mode public/private, authorized source metadata; no plaintext secrets here |
| vehicles | Company, user/owner relation as needed, label, model, in-game external ID nullable, type, driverType, capacity, active, assignedRoute |
| live_vehicle_states | Company, agent, vehicle relation nullable, session identity, source, latest metrics, coordinates nullable, observedAt, receivedAt, status, quality |
| telemetry_samples | Company, agent, session, sequence, capturedAt, normalized data; unique dedup key |
| sessions | Company, agent, server, vehicle nullable, start/end, quality and metadata |
| trips | Company, vehicle/session, startedAt, endedAt, distance, duration, fuel usage nullable, earnings nullable, source/confidence |
| trip_breadcrumbs | Trip, capturedAt, coordinates, sequence; downsampled |
| routes | Company, name, type, map dataset, loop, status, estimation assumptions |
| route_stops | Route, order, coordinates, label, dwellSeconds, action, optional POI |
| map_datasets | Map ID, version, coordinate bounds/transform, source/license, image/tile metadata |
| map_points | Map dataset, type, label, X/Y/Z optional, source and verification state |
| route_graphs | Map dataset, graph version, license, checksum and metadata |
| notifications | Company, recipient, type, source entity, severity, createdAt, readAt |
| integration_configs | Company, type, enabled, encrypted secret reference; no client-readable secrets |
| audit_events | Company, actor, action, object type/id, timestamp; restricted reads |

### Rules and permissions
- Auth collection with normal user roles. Disable public registration initially or require explicit invitation.
- Owners/admins manage company memberships, agents and integrations; dispatcher manages routes and fleet; viewer reads allowed records.
- Enforce membership on list, view, create, update and delete independently. Avoid relying on UI controls for protection. Prevent unauthorized company or owner relation reassignment.
- Raw credentials, enrollment digests, integration secrets and internal logs are inaccessible through ordinary collection APIs.
- Agents cannot access normal collection APIs or obtain another company's records. Custom token verification resolves the server-side company and agent record; payload-supplied ownership is ignored or cross-checked.
- Telemetry ingest and internal rollups are server-only. Browser write access to calculated/live records is disallowed.
- Use least privilege for optional API connectors; restrict server administrative endpoints to separate authorized tools, not this app.
- Test access using two independent accounts/companies, all roles, revoked tokens, and direct API attempts. Include PocketBase realtime subscription isolation tests.

### Storage and retention
Persist current state as one bounded record per active session/vehicle. At 1 sample/s, 10 continuously driving agents generate up to 864,000 samples/day, so raw retention must be short or further sampled. Start with a configurable 24-hour detailed sample retention, compact per-trip and per-minute rollups, and longer retention for downsampled tracks (e.g. 30 days). Keep trip summaries and fleet configuration until explicitly deleted. Make purge jobs batched, observable, restart-safe and configurable. Measure DB growth and backups before increasing rates.

---

## 8. Backend API, pairing and agent

### Routes (prefix /api/fleet/v1)
Use PocketBase registration/hook APIs appropriate to the pinned release. Prefer built-in collections for normal CRUD, and version custom endpoints.

| Method | Path | Purpose |
|---|---|---|
| GET | /health | Minimal health check without sensitive data |
| POST | /pairing/codes | Authenticated owner/admin creates short-lived one-use enrollment |
| POST | /agents/pair | Enroll agent with code; return agent ID and scoped credential once |
| POST | /agents/heartbeat | Agent updates health and capability info |
| POST | /agents/telemetry | Authenticated batch ingest; validate/normalize/deduplicate |
| POST | /agents/revoke | Owner/admin revokes agent credential |
| POST | /agents/rotate | Authenticated scoped credential rotation |
| GET | /trips/:id/track | Authorized downsampled trip points |
| POST | /routes/preview | Validate ordered stops and compute path/estimates if graph available |
| GET | /analytics/summary | Tenant-scoped rollups for time filters |
| GET | /capabilities | Tenant-scoped available data capabilities and current state |

Use a consistent error format with code, human-readable safe message and request ID. Limit payload sizes, sample count, rate and timestamp skew. Use transactional writes and return acknowledged batch/sequence information. An acknowledged batch must be durable. Retry transient errors; never retry permanent validation errors forever.

### Enrollment sequence
1. User logs into dashboard, selects company, clicks Add Agent.
2. Backend creates high-entropy one-use code with short TTL, stores only hash/digest, rate-limits attempts and associates creator/company.
3. Agent CLI or tray asks for server HTTPS URL and code; submits enrollment.
4. Server atomically consumes code, issues unique scoped agent token, returns it once.
5. Agent stores token in Windows Credential Manager or DPAPI-protected user data. Never print it in logs or store it in plaintext config.
6. Agent connects, heartbeat appears in dashboard, user confirms live telemetry after enabling game output.
7. Revoking the agent stops further ingest; final known data is retained per retention policy unless user requests removal.

### Agent implementation details
- CLI commands: `agent pair`, `agent run`, `agent status`, `agent doctor`, `agent unpair`, `agent version`. Add tray UI once CLI is stable.
- Configuration resides under %LOCALAPPDATA%/MotorTownFleetAgent; no secrets in ordinary JSON config.
- Default UDP target/listen 127.0.0.1:33330 as an example; configurable. Game instructions show the selected values dynamically.
- Separate UDP receive, normalize, sample, spool, upload and heartbeat goroutines. Use context cancellation, bounded channels and backpressure. Do not block receive on network I/O.
- Batched uploads every second (configurable); gzip only after measurement. Offline queue capped by age and disk size with explicit drop counters and warning.
- Exponential backoff with jitter, request timeouts, certificate validation, no insecure TLS bypass. Honor server rate limits.
- Diagnostics show UDP bytes/packets, malformed packets, detected format, last valid packet time, current source, upload latency, queued samples, dropped samples and connection state. Redact secrets and user identifiers in export.
- Windows x64 build, version metadata, clean exit, optional run-at-login in user context, no admin requirement by default. Windows release builds tested on Windows, even if cross-compiled in CI.
- Accept simulated source only in explicitly selected demo mode and route it to a demo workspace.
- No remote shell, arbitrary command execution, game input automation or generic file-upload endpoint.

### Session and trip calculations
Use elapsed time and verified position to compute distance where coordinate scale is known; reject teleport-like jumps/map transitions. When coordinates are not available, integrate validated speed over time as an estimate and label it. Fuel usage only from verified fuel readings/known refueling events; do not count fuel refills as consumption. Earnings only from verified events or manual entry. Store method/confidence on each result. Show missing data and do not claim profit when expenses/earnings are unknown.

---

## 9. Browser interface

Design an original dark/light fleet-control dashboard, responsive at desktop, tablet and phone widths. Default desktop layout has compact sidebar, live map as the focal workspace, and fleet/status panel. Use accessible controls, readable labels, color plus text statuses, keyboard navigation, empty/error/loading states.

### Pages
1. **Login/onboarding:** create company (if authorized), select workspace, add agent wizard with copyable code and exact telemetry settings. Show live health checklist.
2. **Overview:** own connection state, known tracked vehicles, configured fleet size, current trip, last sync and recent notifications. Don't equate registered vehicle count with live data coverage.
3. **Live map:** zoom/pan, layers, filters, selected tracked vehicle, last-known markers labeled with age, live personal path, route preview, imported POIs. Clear stale/disconnected states.
4. **My driving:** speed, RPM, gear, fuel, gross/cargo weights and other verified fields, time-series graphs, current trip, record/export. Show unavailable fields as such.
5. **Fleet:** add/import owned vehicles, assign names/models/types, manual/AI/human driver designation, assign route, filter by source/status, last observation and data coverage. Live AI data appears only when supported.
6. **Route planner:** create, name, duplicate, save, reorder, delete stops, click map to add stop, loop toggle, bus/cargo/taxi types, distance/ETA estimate, route comparison. Users can copy a stop list for configuring the actual game manually.
7. **Trips:** history, selected trip track, charts, distance, duration, fuel, revenue (when available), export CSV with source/units.
8. **Analytics:** fleet/trip rollups, earnings/hour only when reliable, filters and missing-data disclosure. Separate estimates vs observations.
9. **Agents/settings:** online status, capabilities, queue/drop counters, agent version, server association, revoke/rotate, map sources, data retention and authorized integration config.
10. **Company:** members, roles, invitations, audit log and company switching.

No mock data in the production workspace. A distinct demo mode with simulated movement and a synthetic coordinate map is useful for onboarding, screenshots and E2E tests.

---

## 10. Map and routing

### Coordinate model
Use a plain in-game Cartesian world coordinate system (X/Y, optional Z) and Leaflet CRS.Simple. Do not feed real-world geolocation, public OSM routing, or the user's real street address into the game map.

Map dataset is versioned per game/world. Keep source coordinate units, axis orientation and transform explicit. Leaflet generally takes Y then X; centralize conversion. If units or axis orientation are uncertain, make calibration a setup task. Add two or more calibration points, preferably three non-collinear points for affine transform validation. Store transform plus residual error and test with known landmarks. No confident distance/ETA until scale verified.

### Map sources
- Administrator supplies an image, tiles or coordinate dataset they own/have permission to use, with documented source/license. Provide an import workflow with bounds, dimensions and calibration.
- Fallback to an original coordinate grid, named user-entered POIs and recorded trails. The demo uses a clearly fictional synthetic map with no copied game assets.
- Optional connector for authorized delivery sites gives coordinates and names; map them only after calibration.
- Do not claim a road route exists just because endpoints can be connected by a straight line.

### Route planner algorithm
Build ordered waypoint editor first; manual straight-line or recorded trail distances only with explicit labels. Once an authorized road graph is available, represent directed edges with length, travel time, road class and optionally vehicle restrictions/turn penalties. Run Dijkstra or A* for each consecutive stop; for loops include last-to-first. Report disconnected nodes clearly. Snap only within configurable threshold and show snap offset. Do not invent traffic or road restriction data.

Provide three objectives when data supports them: shortest distance, estimated fastest time, and estimated profitability. Include explicit configurable average speed and stop dwell assumptions. Route profitability model:
- Cycle minutes = travel + dwell + loading/unloading + turnaround.
- Estimated gross/hour = expected paid revenue per cycle × 60 / cycle minutes.
- Estimated net/hour = estimated gross/hour - user-estimated hourly operating costs.
- Do not use any default game payment as fact without verified data. Label assumptions and allow unknown values.
- Future multi-vehicle routing can compare capacity, stops, return trips and cargo compatibility; no autonomous gameplay commands.

---

## 11. Multiplayer AI fleet investigation — hard gate

Goal: determine what is possible on a normal public multiplayer server with no admin privileges.

1. Ask player to provide an example of current in-game company list and what fields are visible, via screenshot or manual export if supported.
2. Review native telemetry documentation and actual fixtures for AI fleet capabilities; do not assume there are any.
3. Check current official/authorized documentation for other supported exports. Test optional dedicated API only with server owner authorization; use a read-only adapter for documented informational endpoints.
4. Build capability table for each field: identity, position, speed, assigned route, driving/idle/loading/stuck, fuel, cargo, revenue. For each, record source, test evidence, timestamp semantics and public/private availability.
5. If a safe, supported source exposes fleet data, implement an independent provider with tests and ownership filtering. Merge by reliable vehicle identity, not display name; preserve source/quality. If an API returns other players, restrict ingestion to explicitly authorized company participants rather than collecting unrelated data.
6. If no such source exists, ship manual fleet records and route management, user-entered observations and last-known/unknown statuses. Optionally prototype opt-in UI snapshot import with explicit consent and verified OCR extraction; user confirms results before saving.
7. Communicate the exact limitation in README and the dashboard: the game does not currently provide this field through verified supported sources available to this installation. Never substitute simulated AI positions for live data.

**Acceptance gate:** no live AI markers/status badges unless source validation, correct ownership association and stale-data behavior are demonstrated in a real multiplayer run.

---

## 12. Security and reliability

- HTTPS reverse proxy with same-origin frontend. No certificates disabled. WebSocket/SSE proxy buffering/timeouts configured as appropriate; no public UDP port.
- Use PocketBase auth and scoped read/write rules; no superuser token embedded in browser or agent. Private superuser management behind restricted admin access; protect admin credentials and enable available security controls.
- Separate enrollment tokens and daily credentials. Store server-side token digests, enforce expiry/revocation, rotate with narrowly scoped routes. Use constant-time digest comparison where applicable.
- Prevent cross-tenant access through direct REST, custom routes, realtime subscriptions, IDs/filters and relation expansions.
- Use strict request schemas, payload limits, rate limits and bounded queue/retention. Validate URL destinations for optional integrations to avoid SSRF; restrict allowed private API targets by admin policy. Don't expose raw API credentials in URLs/logs or the browser.
- Protect stored integration secrets with deployment-provided encryption key/secret manager; fail closed if missing. Never place secrets in source control, ordinary logs or container images.
- Use standard headers, CSP compatible with authorized map assets, safe text rendering, no untrusted HTML, sanitized CSV exports (formula injection handling).
- Minimal diagnostic logging, no packet dumps by default. User can delete trips and remove agents; provide company-level data export/deletion with confirmation.
- Structured logs, request IDs, metrics for ingest failures, queue size, DB sizes, last rollup, stale states, and backup freshness. Do not log full telemetry unless explicit local diagnostics approved.
- Run backup/restore drills and consider crash recovery/concurrency. Single writer architecture first; do not attempt unsafe multi-instance SQLite sharing.

---

## 13. Deployment and CI/CD

### Local development
- Backend Go project serves PocketBase APIs and migrations; frontend runs Vite dev server with local proxy. Provide documented make/task commands.
- Use a separate development DB and explicitly generated test credentials.
- `make dev`, `make test`, `make lint`, `make build`, `make demo` (or equivalent).
- Simulator sends labeled normalized synthetic samples through real enrollment and ingest; separately test actual UDP decoding with sanitized raw fixture packets.

### Docker / Coolify / Unraid
- Multi-stage Docker build: Node frontend build, Go server build, lean runtime. Serve SPA + API from single origin.
- Persist /app/pb_data (or explicit actual runtime path) on a volume. Never persist data only in the image filesystem.
- Container runs non-root; ownership of data volume documented. Healthcheck uses minimal endpoint. Set log rotation.
- Example Compose includes image/build, a volume, internal port, environment configuration and restart policy. No unnecessary database container.
- Coolify routes HTTPS to server port; ensure TLS and SSE work. Keep game server API and PocketBase admin endpoints protected; no password in query logs.
- Example env: APP_PUBLIC_URL, PB_DATA_DIR, APP_ENCRYPTION_KEY, telemetry retention and max batch settings; secrets supplied in deployment UI, not committed.
- Document initial admin setup and disable/limit open registrations. Do not create default public credentials.
- Scheduled PocketBase-consistent backups, copy off-host, retention and restore verification. Back up authorized map datasets and migration/version metadata as needed. Upgrade only after tested backup/restore and changelog review.

### GitHub Actions
- CI on PR: Go format/vet/test/race where supported; decoder fuzz smoke, integration tests; TypeScript check, lint, frontend tests, production build; Docker build validation.
- CI on main may run tests but does not publish artifacts or deploy by default. User preference: release/build workflow separately manual via workflow_dispatch or approved tag policy.
- Release workflow packages Windows agent exe and checksums, publishes versioned Docker image and creates draft release notes only when explicitly triggered. No fabricated code signing; sign if user configures certificates and secrets.
- Use semantic versioning of application and independent protocol schema version. Pin action versions and least privilege permissions. Track changelog from actual merged changes.

---

## 14. Phases and acceptance criteria

### Phase 0 — Feasibility and scaffolding (blocking for real telemetry)
- [ ] Initialize repo, docs, CI basics and version-pinned dependencies.
- [ ] Verify native UDP settings, packet format and multiplayer behavior.
- [ ] Document field matrix with excerpts/evidence, limitations and licenses.
- [ ] Build UDP capture/doctor and safe decoder test fixtures.
- [ ] Assess AI fleet and map sources independently; mark blocked features.
**Exit:** Actual packet decoding has evidence, or explicit pending fixture request exists; no guessed protocol deployed.

### Phase 1 — PocketBase vertical slice
- [ ] Embed PocketBase, auth/migrations, company and membership access rules.
- [ ] Implement secure pairing/revocation, versioned ingest and agent heartbeat.
- [ ] Browser login, pairing wizard, connection status and live own telemetry card via PocketBase subscriptions.
- [ ] CLI agent receives data, spools/reconnects and sends batches.
- [ ] Automated simulator and E2E integration test.
**Exit:** A newly paired agent sends real verified or explicitly demo telemetry, browser reflects it without refresh, cross-company access denied, revoke blocks uploads.

### Phase 2 — Mapping, fleet and routes
- [ ] Coordinate-grid map, licensed/user map import/calibration.
- [ ] Fleet CRUD, manual and AI-driver designation, source coverage, stale states.
- [ ] Own GPS marker and breadcrumb visualization only if coordinate fields verified.
- [ ] Ordered route stops, loop, manual graph-independent preview and copy/export.
- [ ] Authorized graph routing when a suitable graph exists.
**Exit:** User can manage fleet and plan/save routes without any server admin access; map never presents unverified GPS or straight lines as routed roads.

### Phase 3 — Trip history and analytics
- [ ] Trip lifecycle with verified signals/manual fallback.
- [ ] History, downsampling, charting, CSV, retention rollups and purge.
- [ ] Estimates for route distance/ETA and financial metrics with data completeness.
**Exit:** Recorded trip is reproducible from supported data, calculations are unit-tested, unknown fuel/revenue remains unknown.

### Phase 4 — Multiplayer extension
- [ ] Real AI source validation or documented capability blocker.
- [ ] Optional authorized dedicated API adapter and visible snapshot import if justified.
- [ ] Shared dashboards with role controls and company switches.
- [ ] Alerts with deduplication/cooldowns and optional Discord.
**Exit:** Every displayed AI observation has provenance/age and is scoped to the intended fleet. Lack of live AI data does not break personal telemetry or planning.

### Phase 5 — Release and operational hardening
- [ ] Tray UI, user-level autostart, diagnostics, token storage and clean uninstall steps.
- [ ] Docker image, Compose, Coolify instructions, Windows build and checksums.
- [ ] Backup/restore, load, authorization regression and real public multiplayer smoke test.
- [ ] README screenshots of demo UI and operator/user guides.
**Exit:** First-time user can deploy, pair Windows agent and see verified real telemetry in a browser; releases are reproducible; remaining conditional features are disclosed.

---

## 15. Testing matrix

| Test | Expected result |
|---|---|
| Valid native packet fixtures | Exact documented/verified fields and units |
| Truncated/unknown/malformed UDP | Rejected safely; bounded error counters |
| UDP flood / disconnected network | No unbounded memory/spool growth |
| Pairing expired/code replay/concurrent use | No second enrollment; safe errors |
| Revoked or invalid agent credential | Upload denied, no record modified |
| Retry same batch after timeout | Idempotent; no duplicate sample or trip distance |
| Old batch after new one | Stored if allowed; does not overwrite more recent state |
| Agent/game stops | Correct distinct statuses and last-known labels |
| Two companies and deliberate foreign IDs | No cross-tenant read/write/SSE leakage |
| Player changes vehicle or server | New session/association or explicit unknown, no incorrect ownership |
| Route graph disconnected | Meaningful unavailable result, not fabricated path |
| Missing map or uncalibrated map | Coordinate-grid fallback and no claimed road/distance precision |
| Unknown fuel, revenue, GPS | Null/Unavailable, not zero or mock |
| Trip pause, teleport, refill | No invalid distance/fuel accumulation |
| Offline 30 min then reconnect | Bounded durable queue, replay/dedup, visible drops if cap exceeded |
| 10 agents/20 viewers for 1 hour (initial target) | Record latency, CPU, memory, SQLite growth; meet agreed budget or optimize |
| Windows 11 standard user | Agent starts, pairs, receives UDP and exits cleanly |
| Public multiplayer real session | Own telemetry visible without admin access, unsupported AI clearly identified |
| Docker restart + tested restore | Data retained/restored, migrations and rollups consistent |
| Mobile and desktop | Usable layout, route editor, no inaccessible required controls |

Use Go unit/integration tests, frontend Vitest/Testing Library, and Playwright E2E using isolated demo data. For game validation, maintain a manual checklist; screenshots/logs must be sanitized. Do not claim live functionality based solely on a simulator.

---

## 16. First-run instructions for user (draft)

1. Deploy server container on Coolify/Unraid, set HTTPS domain, initialize admin, create an ordinary account and company.
2. Open dashboard, select Add Agent and generate a one-time pairing code.
3. Download verified Windows agent release and pair using domain + code. Start the agent.
4. In Motor Town enable telemetry in Gameplay settings, select Motor Town v1 where available, point destination to 127.0.0.1 and use the exact UDP port from the agent settings (example 33330).
5. Join multiplayer, get into a vehicle and drive. Dashboard should show fresh sample data; doctor should distinguish agent online, UDP received and valid decode.
6. Import a permitted map dataset or calibrate the coordinate grid when location telemetry has been verified.
7. Add owned fleet manually initially and create routes. Enable any AI live provider only after capability validation.
8. If data are unavailable, open agent diagnostics, verify game packet format and port, then export a redacted diagnostic report.

---

## 17. Deliverables and completion checklist

- Complete source repository and pinned dependencies.
- Go server with PocketBase migrations and tenant isolation tests.
- Browser frontend with original responsive fleet UI.
- Windows agent source and build instructions / tested release artifact.
- Demo simulator and sanitized packet fixtures, where available.
- Dockerfile, Compose, Coolify deployment and backup/restore docs.
- Verified capability matrix and protocol documentation.
- Versioned application API documentation.
- CI, manual release workflow, changelog, security documentation.
- Clear list of verified, estimated, missing, and conditional features.

**Finish by reporting:** commits/files changed; tests actually run and their outcomes; current verified public-multiplayer telemetry fields; AI fleet capability findings; deployment commands; outstanding requests for packet samples, permitted map assets or Windows manual tests. Do not describe pending or simulated features as working live.

## 18. Suggested initial Claude Code prompt

Read this implementation plan in full and treat it as the project specification. Inspect the repository and implement Phase 0 and Phase 1 first using embedded PocketBase and Go. Keep the public multiplayer use case and feature-verification gates. Start by writing the capability matrix, creating a versioned telemetry receiver/decoder interface, secure pairing, tenant-scoped schema migrations, and an end-to-end demo vertical slice. If real Motor Town UDP fixtures are unavailable, provide the user with a minimal capture/diagnostics utility and precise collection instructions, while continuing independent implementation. Do not guess the packet format. Run tests after each phase and record concrete results in docs/STATUS.md. Then proceed through the remaining unblocked milestones. Use safe default settings and avoid unnecessary dependencies.
