# Motor Town Fleet Manager

A companion for **Motor Town: Behind The Wheel** in two parts:

- A **Windows app** that shows your speed, engine, coolant temperature, fuel, tyres and more, records your trips with every value of the game, follows tyre wear and draws a map
  of the roads you drive. It works offline and needs no account.
- A **website** for you and your friends, on your own server. Create an organization, invite people and see each other live on the map.
  Turn production chains into jobs, find the way with spoken directions, see what each vehicle earns, reach goals together, and race the clock. It works on public multiplayer servers without any server access.

![Shared live map](docs/images/map.png)

*All pictures show the built-in demo with a fictional town and simulated vehicles.*

| Windows app | Second screen | History of a trip | Phone |
|---|---|---|---|
| ![Windows app](docs/images/app.png) | ![Second screen with the next turn and a map](docs/images/second-screen.png) | ![Tyre temperatures of a trip](docs/images/tyres.png) | ![Map on a phone](docs/images/phone-map.png) |

> **Status:** the telemetry has been verified with a recording of a real drive (protocol 1.2). A run on a public multiplayer
> server is still to be confirmed. See [docs/STATUS.md](docs/STATUS.md).

## Windows app

Download `MotorTownFleet.exe` from the [releases](https://github.com/oldbear24/motortown-control/releases) or from your own server,
start it, and turn on telemetry in the game. [Instructions](docs/windows-app.md)

## Website with Docker

You need Docker with Compose. One file is enough:

```sh
mkdir motortown-fleet && cd motortown-fleet
curl -fsSLO https://raw.githubusercontent.com/oldbear24/motortown-control/main/deploy/compose.yaml
docker compose up -d
docker compose logs fleet
```

1. The log shows a setup link. Open it to create the administrator, which is also your normal account, and then your organization.
2. Under **Organization**, choose **Invite people** and send them the link. They create an account with it, or sign in with Discord.
3. Under **App**, choose **Connect my PC** to download the Windows app and connect it.

To sign in with Discord, [set two values](docs/deployment.md#discord).

Friends on other computers need an address with HTTPS. If you have a domain, [compose.https.yaml](deploy/compose.https.yaml)
sets up certificates automatically. [Deployment](docs/deployment.md) covers this, Coolify, Unraid and backups.

## How it works

The game sends telemetry about **your own** vehicle to the Windows app on your PC. Connected to an organization, the app forwards one
sample per second to your server over HTTPS and catches up after an interruption. Members see each other because **each of them runs
the app**; nothing is read from the game server, and everybody can hide their own position.

## What is and is not possible

| | |
|---|---|
| Every value of the game's telemetry, live and in the history: position, engine, fuel, tyres, brakes, weights, weather, race times and more | Yes, for the vehicle a member is driving |
| Production chains, cargo routes, points of interest | With a world file that you import; prices and stocks are not in the telemetry |
| Jobs that complete themselves | Yes, from position and cargo weight. The game does not say which cargo it is |
| Other members on the map | Yes, if they run the app and share their position |
| **Company AI drivers: live position, status, fuel, income** | **No.** The game does not currently provide this through verified supported sources. You can manage AI vehicles and note what you see in the game |
| Players outside your organization | No, by design |
| Income of a trip | Entered by hand; the game reports no payment events |
| What a delivery earned, and what fuel, tolls and repairs cost | Estimated from your balance if you share it; the game reports no payments |
| Travel times and arrival | From your own drives on these roads |
| Laps | Those that the game times in races, time attacks and autocross. It does not name its tracks |
| CB radio | Short messages between members who drive near each other. It is part of this project, not of the game |
| Navigation with turns | To any place, along known roads. One-way roads and bridges are only known if the world file has them |
| Road distances | For roads that members have driven, or with road data you import; otherwise straight lines, labelled as such |
| Map of the game world | Draws itself from the roads you drive. The game's own map is not included; you can import images or a [world file](docs/map-import.md#world-file) that you may use |

Details and evidence: [capability matrix](docs/multiplayer-capabilities.md).

## Documentation

[Windows app](docs/windows-app.md) · [Deployment](docs/deployment.md) · [Coolify](deploy/coolify.md) ·
[Maps and roads](docs/map-import.md) · [Architecture](docs/architecture.md) · [API](docs/API.md) ·
[Security](docs/security.md) · [Telemetry protocol](docs/telemetry-protocol.md) · [Decisions](docs/decisions)

## Development

Go 1.27 and Node 22. `make build`, `make test`, `make lint` and `make e2e`, or see the [Makefile](Makefile) for the plain
commands. On Windows, `scripts/smoke-test.ps1` checks the whole path without the game.

This is an unofficial fan project and is not affiliated with the developers of Motor Town. It contains no game assets.
