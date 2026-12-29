# 0009 – Jobs, warnings and derived values

**Status:** accepted, 2026-12-29 (requested by the project owner)

The game reports no deliveries, no driving style and no range. These values are calculated and described as such.

- **Loading and unloading** is a change of the cargo weight below 20 km/h within one stop. A different number of trailers is coupling. Cargo lost at speed
  does not count. A stop ends when the vehicle leaves it, so a job counts after driving away. The name of the cargo is not in the telemetry.
- **A job** completes itself if its driver loaded within 250 m of the start and then unloaded within 250 m of the destination, after taking it. The weight
  of a piece varies in the game, so 90 % of the expected weight is enough. Everything can be corrected by hand. Without a shared position, nothing is
  detected.
- **Warnings** use one set of rules for app and server (`internal/shared/warn`). The limits are ours: coolant 100 °C, tyres 70 and 90 %, engine damage 50 %,
  fuel 15 %, range below 110 % of the remaining way. The overheating flag comes from the game.
- **Driving style** counts braking with more than 0.4 g over a second and turns with more than 0.4 g, only while the player drives. Rankings use averages,
  need 5 km, and leave out drivers whose values are unknown.
- **Driven roads** become a network by joining recorded pieces within 6 m and closing gaps of up to 20 m. Both directions are allowed, and height is
  unknown, so distances are approximate at one-way roads and bridges.
- **Roads of a world file** are preferred over driven roads. They are stored like an imported road file, belong to the world, and are replaced and deleted
  with it. The map does not draw them when the world has images, because these show the roads already. Real road data stays out of this repository
  (ADR 0002).
- In the code, jobs of members are called `orders`, because `jobs` are the background jobs of the server.
