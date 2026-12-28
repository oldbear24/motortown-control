# Changelog

The application uses semantic versioning. The upload schema has its own version (currently 1).

## 0.2.0 – 2026-12-28

- **Windows app** instead of the agent: shows all telemetry, records trips and works offline without an account. It can be connected
  through the browser at any time and then sends earlier drives of up to 30 days. It takes over an existing connection.
- **The map** opens at the vehicles instead of an empty place, draws the roads that members drive, and shows several images together.
- More telemetry: power, torque, boost, consumption, temperature and wear of every tyre, brakes, weather, race times.
- Sign-in with Discord, setup of the first administrator in the browser, administrators on the normal login page, profile page.
- Road distances start at the nearest point of a road.

Servers have to be updated before the new app can send to them. Agents of version 0.1.0 keep working.

## 0.1.0 – 2026-12-28

First version, verified with a recorded drive:

- Organizations with self-service creation, invitation links, roles and a shared live map with a personal location switch.
- Windows agent for the native telemetry protocol 1.0 to 1.2: offline queue, encrypted credential, diagnostics, recording
  tool, tray program and start at login.
- Live driving page with coolant temperature, fuel, weights and speed limit; alerts, optionally to Discord.
- Fleet list with manual observations for company AI vehicles.
- Route planner with road graphs, estimates from your own assumptions, comparison and a stop list for the game.
- Automatic trips with tracks, analytics that disclose missing data, CSV export and retention.
- Import and calibration of own map images.
- Docker image that includes the agent, Compose files, backups and a manual release workflow.
