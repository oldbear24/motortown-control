# 0003 – Nullable metrics are stored in JSON fields

**Status:** accepted, 2026-12-28

PocketBase `number` fields cannot hold null: a missing value becomes `0`. An unknown fuel level would then be
indistinguishable from an empty tank, which the specification forbids.

Every metric that can be unknown (speed, fuel, position, fuel used, earnings, and so on) is stored in a `json`
field, which preserves `null`. Plain `number` fields are used only where a value always exists, such as a
sequence number.
