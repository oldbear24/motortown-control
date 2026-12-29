# Notes for contributors and coding agents

- The specification is `motor-town-claude-implementation-plan.md`; changes to it are recorded in `docs/decisions/`.
  Update `docs/STATUS.md` when a milestone or its evidence changes.
- **Never invent data.** Unknown values are `null` from the decoder to the page, never `0`. A nullable number is stored in a
  PocketBase `json` field (ADR 0003). Simulated data exists only in demo organizations.
- Do not copy the game's protocol document, its samples, maps or other assets into the repository (ADR 0002).
- Do not automate or modify the game, and do not add an AI fleet provider without the evidence in section 11 of the plan.
- Schema changes are Go migrations in `internal/backend/migrations`. Add a new file once a version has been released.
- Every collection rule and custom route needs a case in `internal/backend/access_test.go`: another company, every role,
  and realtime.
- Custom routes return errors through `kit.Handle` and read bodies with `kit.Decode`.
- User text is rendered as text only. Conversions between game metres and the map are in `web/src/lib/coords.ts`.
- Starting the server must never open a browser window, and tests must not show windows. The real window is tested in CI.
- `internal/shared/drive` decides what a trip is, for the server and the app. Local data of the app must survive every update.
- A new sample field needs a new `SchemaVersion`: servers reject unknown fields, and apps do not send to older servers. Add it to
  `web/src/features/driving/values.ts` and run `UPDATE_GOLDEN=1 go test ./internal/agent/providers`; tests fail until it is shown.
- An update of the app must never interrupt a drive, open a window or run without a valid signature (`scripts/update-test.ps1`).
- World files with data of the game are private. Never commit one, nor data from it; tests use fictional places.
- Before committing: `gofmt`, `go vet ./...`, `go test ./...`, and in `web`: `npm run lint`, `npm test`, `npm run build`,
  `npm run build:app`.
