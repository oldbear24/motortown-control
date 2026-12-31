# Application API, version 1

Prefix `/api/fleet/v1`. JSON bodies; unknown fields are rejected. Signed-in users send `Authorization: Bearer <PocketBase
token>`, agents `Authorization: Bearer mtfa_…`. Reading lists and simple edits use PocketBase's
[record API](https://pocketbase.io/docs/api-records/) under `/api/collections/…` with the rules from the migrations.

Errors: `{"code": "forbidden", "message": "Your role does not allow this action.", "requestId": "…"}`. The ID is also in the
`X-Request-Id` header. Items of other organizations answer `404`, like missing ones.

| Method and path | Who | Purpose |
|---|---|---|
| GET `/health`, `/config` | Everybody | Health; version and enabled features |
| POST `/register` | Everybody, if enabled | Create an account |
| POST `/setup` | Holder of the setup code | First administrator and profile |
| POST `/superuser/profile` | Superuser | Sign in as the own ordinary profile |
| POST `/companies` | User | Create an organization |
| GET `/companies/{id}/export` | Owner, administrator | All data as JSON |
| POST `/companies/{id}/delete` | Owner | Delete; needs `confirmName` |
| POST `/invitations`, `/invitations/{id}/revoke` | Owner, administrator | Create (the token is returned once), withdraw |
| POST `/invitations/preview`, `/invitations/accept` | Holder of the link | Show; join, optionally with a new account |
| PATCH, DELETE `/members/{id}` | Owner, administrator, oneself | Change a role; remove or leave |
| POST `/members/share` | Member | Own location sharing on or off |
| POST `/pairing/codes` | Member | One-time code for an own agent |
| POST `/agents/revoke` | Owner, administrator, agent's user | Revoke an agent |
| POST `/agents/pair` | Holder of a code | Enroll; returns the credential once |
| POST `/agents/heartbeat`, `/telemetry`, `/rotate`, `/unpair` | Agent | State, samples, new credential, give up access |
| GET `/agents/team`, `/agents/driven?after=`, `/agents/maps`, `/agents/maps/{id}` | Agent | Live state, driven roads and map images of its organization |
| GET `/map/driven?company=&after=` | Member | Driven roads as `x1, y1, x2, y2`; `cursor` loads only new ones |
| POST `/map/driven/clear` | Owner, administrator | Clear the driven roads |
| GET `/capabilities?company=` | Member | Available data, thresholds, retention, server time |
| GET `/live/history?agent=&minutes=` | Member | Detailed samples of up to 60 minutes |
| POST `/sessions/{id}/vehicle` | Driver, dispatcher and above | Link a drive to a fleet vehicle. `remember` also applies it to earlier and later drives of the same driver with the same model and number |
| POST `/orders`, DELETE `/orders/{id}` | Dispatcher and above | Create jobs (up to 50); delete one |
| POST `/orders/{id}/take`, `/release`, `/done`, `/reopen` | Member; afterwards its driver or a dispatcher | Take, give back, finish or repeat a job |
| GET `/agents/orders`, POST `/agents/orders/{id}/{action}` | Agent | Open jobs and the own ones; the same actions |
| POST `/routes/distances`, `/agents/distances` | Member; agent | Up to 100 distances by known roads, otherwise straight, with `seconds` from earlier drives; `loaded` says for each whether there is cargo |
| POST `/navigation`, `/agents/navigation` | Member; agent | The way `from` a position `to` a place, or to the `nearest` `fuel` or `charger`, with turns. `seconds`, `times` and `measured` come from earlier drives. The position is not stored |
| POST `/cb`, `/agents/cb` | Member; agent | Say a `text` of up to 120 characters on a `channel` from 1 to 40. Needs a current drive with a shared position. Returns how many drivers were `inRange` |
| GET `/agents/cb` | Agent | What its user has heard and said on the CB during the last 10 minutes |
| GET `/earnings?company=&from=&to=` | Member | What transports paid, from the rise of the balance while unloading |
| GET `/accounts?company=&from=&to=&driver=&vehicle=` | Member | Income and costs of every vehicle, fuel prices and the latest changes of the balance |
| GET `/map/problems?company=&kind=&from=&to=&driver=` | Member | Places with `brake`, `turn`, `speeding`, `hot` or `slow` |
| GET `/goals?company=`, `/badges?company=` | Member | Goals with their progress; badges with the values of every member |
| POST `/goals`, DELETE `/goals/{id}` | Dispatcher and above | Set or delete a goal |
| GET `/laps/{id}/trace` | Member | The driven way of a lap or of a time in a challenge: seconds, x, y, km/h |
| PATCH `/race-tracks/{id}` | Whoever has driven it, dispatcher and above | Rename a track |
| POST `/challenges` | Member | Create a time challenge with `start`, `end` and an optional point `via` |
| GET `/challenges/{id}/times` | Member | Best time of every driver, and the latest ones |
| DELETE `/challenges/{id}` | Its creator, dispatcher and above | Delete it with its times |
| GET `/push`, POST `/push/subscribe`, `/push/unsubscribe`, `/push/test` | User | Notifications for the own browser |
| GET `/ranking?company=&from=&to=` | Member | Totals and averages of every driver |
| POST `/worlds/import?company=` | Owner, administrator | Import a [world file](map-import.md#world-file) as the request body, up to 64 MB |
| GET `/trips/{id}/track` | Member | Up to 2,000 track points with all values; `via` is the way from the previous point, `break` marks gaps |
| PATCH `/trips/{id}` | Driver, dispatcher and above | `earnings`, `costs`, `notes`; `null` means unknown |
| GET `/trips/export?company=&from=&to=` | Member | CSV |
| GET `/analytics/summary?company=&from=&to=` | Member | Totals with the number of trips that have a value |
| POST `/routes/save` | Dispatcher and above | Save a route with all stops; `updated` detects conflicts |
| POST `/routes/preview` | Member | Legs, distance and estimates; `graph: "driven"` uses the roads that members have driven |
| POST `/route-graphs`, GET `/route-graphs/{id}/geometry` | Administrator; member | Import roads; lines for drawing |
| GET, POST `/integrations/discord` | Owner, administrator | State; configuration. The URL is never returned |
| POST `/notifications/read` | Member | Mark own notifications as read |
| GET `/ops/metrics` | Superuser | Row counts, job state, database size, newest backup |

## Telemetry batch

Up to 200 samples and 1 MB. Types: [`internal/shared/protocol`](../internal/shared/protocol/protocol.go).

```json
{
  "schemaVersion": 3, "batchId": "uuid", "agentSessionId": "uuid", "sessionOrdinal": 12,
  "sentAt": "2026-12-28T15:00:01Z", "sessionEnded": false,
  "samples": [{ "sequence": 1, "capturedAt": "2026-12-28T15:00:00Z", "source": "native_udp", "speedKmh": 72.0,
                "coolantTempC": 91.5, "fuelL": null, "position": { "x": 123.45, "y": -60.0, "z": 1.0 }, "isDriving": true }]
}
```

Schema 2 added the engine, wheel, weather and race values, schema 3 the remaining values of the game; older versions are still accepted. Samples may be as old as `maxAgeHours` in
`/config`. Distances are metres, `null` means not available. The answer
`{"accepted": 1, "duplicates": 0, "rejected": 0, "highestSequence": 1, …}` means that the batch is stored durably. Agents
repeat a batch after `429`, `5xx` and connection failures, and drop it after other `4xx` answers.
