# 0007 – All values, world files and vehicle links

**Status:** accepted, 2026-12-29 (requested by the project owner)

## Every value of the game

- The app reads all values of protocol 1.2 except those without a meaning for a driver (list in
  [telemetry-protocol.md](../telemetry-protocol.md)). Upload schema 3 carries them.
- Tracks keep all values every 5 seconds instead of four of them. The condition of the vehicle (wear of each tyre, engine damage, highest
  temperatures) belongs to the trip and is kept as long as the trip.
- `web/src/features/driving/values.ts` is the only list of values for the pages. A Go test writes samples that use every field, and a test of
  the website fails if one of them is not in the list. A new value can therefore not be forgotten.

## World files

- An organization can import one zip file with map images, cargo, production sites and bus stops
  ([format](../map-import.md#world-file)). Production chains and cargo routes are calculated from it.
- The project contains neither such a file nor data of the game, because the repository is public. The owner uses a private file on their own
  server. Extracting it from the game would need its encryption key and is not supported.

## Linking vehicles

The game gives vehicles of players negative IDs, which are not unique. The first version refused to remember a link for them, so it was lost
with every drive. Now the driver's own choice counts per model: "when I drive this model, it is this vehicle". This is still nothing that the
software guesses. It cannot tell two vehicles of the same model apart, and the dialog says so.
