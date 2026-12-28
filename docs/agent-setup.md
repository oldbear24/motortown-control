# Connecting your PC

You need Windows 10 or 11 (64-bit), Motor Town and an account on your organization's server. Administrator rights are not needed.

1. In the dashboard, open **Agents** and choose **Connect my PC**. Download `agent.exe` and `MotorTownFleetAgent.exe` into one
   folder, for example `C:\Users\you\MotorTownFleet`. If your server does not offer them, take them from a release or build them
   with `scripts/build-agent.ps1`. The programs are not signed, so Windows SmartScreen may ask. Compare the checksum with
   `SHA256SUMS` when in doubt.
2. Open a terminal in that folder and run the command that the dashboard shows. Enter the pairing code when asked.
3. In the game, open **Options → Gameplay**:

   | Setting | Value |
   |---|---|
   | Enable Telemetry Output | On |
   | Telemetry Output Format | Motor Town v1 |
   | Telemetry Target Address | 127.0.0.1 |
   | Telemetry Port | 33330 |

4. Start `MotorTownFleetAgent.exe`. A round icon appears in the notification area; its tooltip says what is going on.
   `agent autostart on` or the icon's menu starts it at login.
5. Take the driver's seat. Your vehicle appears on the map within a few seconds.

## If nothing arrives

`agent doctor` checks the settings, pairing, server, clock and telemetry in that order.

| Message | What to do |
|---|---|
| Nothing received | Telemetry is on, address and port match, and you are **driving**. Walking and riding along send nothing |
| Wrong format | Select "Motor Town v1", not the Forza-compatible format |
| Port in use | Another telemetry program is running. Use `agent set port 33331` and the same port in the game |
| Server not reachable | Samples are kept for up to 20 hours and sent later |
| Not authorized | The agent was revoked. Run `agent unpair`, then pair again |

`agent doctor --export report.json` writes a report without credentials, server address, names or positions.

## Privacy

The agent sends the values listed in [telemetry-protocol.md](telemetry-protocol.md). Your money balance is left out unless you
run `agent set share-money on`. Everything is stored in `%LOCALAPPDATA%\MotorTownFleetAgent`; the credential is encrypted for
your Windows user. The agent does not read or change the game, its files or its memory.

## Removing it

Quit the agent, run `agent unpair` and delete the two programs. This revokes access, turns off the start at login and deletes the
local data. Your trips stay in the organization.

## Several PCs, or the game on another PC

Pair every PC separately. If the game runs on another PC in your network, run `agent set allow-lan on`, allow the UDP port in
the Windows firewall for private networks and enter the agent PC's address in the game.
