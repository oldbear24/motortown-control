# 0012 – Travel times, accounts, laps, problem places, goals and the voice

**Status:** accepted, 2026-12-29 (requested by the project owner)

**Travel times** are learned, not assumed. A finished trip adds its time and way to cells of 50 m, by direction, driver, model and whether cargo was on board. An estimate takes
the most similar drives that are known for each piece of road; a piece that nobody has driven gets the average pace, and the answer says which part was measured. Standing for up
to a minute counts, because traffic lights are part of a way. Longer stops do not. Nothing is estimated below 2 km of known drives. Older drives fade after 20 passes. The way
itself is still the shortest one. Stored tracks are used, so drives from before the update count too.

**Accounts:** the balance is the only trace of money. In the recorded drive it changed once, by −104 at 83 km/h, so a drop while driving is a toll or a fine. While standing, a
drop within 30 seconds of a rising tank is fuel, and of falling wear or damage a repair. Everything else is "other" and is left out of the profit unless the user includes it,
because it may be a house or another vehicle. All of it is called an estimate, and every single entry can be looked up. A price per litre is the drop divided by what was filled up.

**Laps** come from the timer of the game, which sends no message for a finished lap. A lap counts when the time of the last lap changes, or when the timer of a single-lap course
stops with all checkpoints passed. The game has no name or number for a track, so laps belong together when start, finish, length and three places in between agree. The way of a
lap is stored with it, so laps can be compared after the tracks have expired. Laps with holes in the data are left out. This follows the description of the protocol; a real race
has not been recorded yet.

**Problem places** are counted for finished trips in cells of 50 m and kept for 90 days. Lost time is driving at less than half of the limit, except for the way out of and into a
place, loading, refuelling and stops of more than two minutes.

**Goals and badges** count what the telemetry shows. Nobody enters progress. Badges stay when a trip is deleted.

**The voice** of the app belongs to the program and not to its window, because the game covers the window or the window is closed. It uses the speech of Windows (SAPI), so no text
leaves the PC. On a phone, the browser speaks. Both follow the same rules, tested with the same drives (`internal/agent/voice/testdata/drives.json`). It is off until the driver
turns it on, and tests never make a sound. The sentences are English, so an English voice is chosen when there is one.
