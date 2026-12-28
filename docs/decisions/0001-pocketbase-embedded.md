# 0001 – PocketBase embedded in one Go server

**Status:** accepted, 2026-12-28

PocketBase v0.40.6 is embedded as a Go library and pinned in `go.mod`. It provides auth, access rules,
migrations, the admin UI and SSE realtime. Custom Go code covers only pairing, ingest, trips, routing and
organization workflows.

- Single process, single SQLite writer. Running several instances against one data directory is unsupported.
- PocketBase is pre-1.0: read its changelog and test a backup restore before every upgrade.
- Collections are created by committed Go migrations. Admin UI schema edits are not the source of truth.
