# Motor Town Fleet Manager

A self-hosted companion for **Motor Town: Behind The Wheel**. Create an organization, invite the people you play
with and see each other's vehicle, speed, fuel, engine temperature and position on a shared live map. Plan routes and
review recorded trips. It works on public multiplayer servers without any server access.

![Shared live map](docs/images/map.png)

*All pictures show the built-in demo with a fictional town and simulated vehicles.*

| Driving | Trip | Phone |
|---|---|---|
| ![Driving page](docs/images/driving.png) | ![Trip page](docs/images/trip.png) | ![Map on a phone](docs/images/phone-map.png) |

> **Status:** the telemetry has been verified with a recording of a real drive (protocol 1.2). A run on a public multiplayer
> server is still to be confirmed. See [docs/STATUS.md](docs/STATUS.md).

## Start it with Docker

You need Docker with Compose. One file is enough:

```sh
mkdir motortown-fleet && cd motortown-fleet
curl -fsSLO https://raw.githubusercontent.com/oldbear24/motortown-control/main/deploy/compose.yaml
echo "APP_ALLOW_REGISTRATION=true" > .env
docker compose up -d
```

Docker downloads the ready-made image for PC (amd64) and ARM (arm64) servers. Then:

1. Open <http://localhost:8090>, create your account and your organization.
2. Set `APP_ALLOW_REGISTRATION=false` in `.env` and run `docker compose up -d` again. People you invite can still register.
3. Under **Agents**, choose **Connect my PC** and follow the steps. The page offers the Windows agent for download.
4. Under **Organization**, choose **Invite people** and send them the link.

Friends on other computers need an address with HTTPS. If you have a domain, [compose.https.yaml](deploy/compose.https.yaml)
sets up certificates automatically. [Deployment](docs/deployment.md) covers this, Coolify, Unraid and backups.

## How it works

The game sends telemetry about **your own** vehicle to a small Windows agent on your PC. The agent forwards one sample per
second to your server over HTTPS and catches up after an interruption. Members see each other because **each of them runs an
agent**; nothing is read from the game server, and everybody can hide their own position.

## What is and is not possible

| | |
|---|---|
| Position, speed, gear, RPM, coolant temperature, fuel, weights, trailers, odometer | Yes, for the vehicle a member is driving |
| Other members on the map | Yes, if they run the agent and share their position |
| **Company AI drivers: live position, status, fuel, income** | **No.** The game does not currently provide this through verified supported sources. You can manage AI vehicles and note what you see in the game |
| Players outside your organization | No, by design |
| Income of a trip | Entered by hand; the game reports no payment events |
| Road distances | Only with road data you import; otherwise straight lines, labelled as such |
| Map of the game world | Not included. Import an image you may use, or work with the coordinate grid |

Details and evidence: [capability matrix](docs/multiplayer-capabilities.md).

## Documentation

[Agent setup](docs/agent-setup.md) · [Deployment](docs/deployment.md) · [Coolify](deploy/coolify.md) ·
[Maps and roads](docs/map-import.md) · [Architecture](docs/architecture.md) · [API](docs/API.md) ·
[Security](docs/security.md) · [Telemetry protocol](docs/telemetry-protocol.md) · [Decisions](docs/decisions)

## Development

Go 1.27 and Node 22. `make build`, `make test`, `make lint` and `make e2e`, or see the [Makefile](Makefile) for the plain
commands. On Windows, `scripts/smoke-test.ps1` checks the whole path without the game.

This is an unofficial fan project and is not affiliated with the developers of Motor Town. It contains no game assets.
