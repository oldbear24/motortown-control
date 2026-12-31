# The Windows app

`MotorTownFleet.exe` shows the game's telemetry, records your drives and draws a map of the roads you have driven. It needs no
account and no internet connection. You can connect it to an organization at any time; earlier drives are sent then.

You need Windows 10 or 11 (64-bit). Windows 11 includes the WebView2 component for the window; on Windows 10, the app offers to
install it if it is missing. Administrator rights are not needed.

## Start

1. Download `MotorTownFleet.exe` from your server (**App → Connect my PC**) or from the project's
   [releases](https://github.com/oldbear24/motortown-control/releases), put it into a folder of your choice and start it. The program
   is not signed, so Windows SmartScreen may ask. Compare the checksum with `SHA256SUMS` when in doubt.
2. In the game, open **Options → Gameplay**:

   | Setting | Value |
   |---|---|
   | Enable Telemetry Output | On |
   | Telemetry Output Format | Motor Town v1 |
   | Telemetry Target Address | 127.0.0.1 |
   | Telemetry Port | 33330 |

3. Take the driver's seat. The values appear at once, and a trip is recorded after 100 metres.

Closing the window does not stop the recording. The app stays in the notification area next to the clock; its icon tells the state
and has the menu item **Quit**.

## Connect to an organization

Open **Connection**, enter the address of the website and choose **Sign in with the browser**. Sign in there, for example with
Discord, choose or create an organization and select **Connect this PC**. The app never sees your password.

If you keep **Also send my earlier trips** selected, drives of the last 30 days are uploaded as well. Without a connection to the
server, the app keeps recording and catches up later. The map of the organization is copied to your PC. **Disconnect** returns to recording on
this PC only and removes that copy.

## Warnings, jobs and large gauges

The app warns about hot coolant (from 100 °C, before the game reports overheating), worn tyres, engine damage and fuel that does not last to your
destination. It plays a tone, so you notice it in the game; turn it off under **Connection → Play a tone for warnings**. The game sends the coolant
temperature, but not its level.

**Connection → Read directions and warnings aloud** makes the app speak: "In 300 metres, turn left." You hear it while the game covers the window and also when the window is
closed. It leads to your destination or your job, or to fuel when it gets low, and needs a connection and known roads. The voice is the one of Windows, so nothing is sent anywhere. The sentences
are English. If Windows has no English voice, add one in its settings under Time and language, Speech.

**Jobs** lists the transports of your organization. Take one and drive: it completes itself when your cargo was loaded near the start and unloaded near the
destination, and you drive away. This needs your shared position. The nearest jobs come first.

**Driving → Large gauges** fills a second monitor; on a phone or tablet, open **Driving → Second screen** on the website. Both show:

- the way to your job, with the next turn and the time of arrival. The time comes from earlier drives on these roads. The way to the nearest fuel station appears by itself when the fuel gets low, or with **Nearest fuel**;
- **Destination**: any place by its name, or the nearest of a kind. On the map, select a place or a point and choose **Drive here**. The destination goes before
  the job and ends after you were there. **Cancel** on the sign ends whatever is shown: fuel, the destination or the way to the job;
- a map that follows you, and the **convoy**: how far the other members are ahead of you or behind you;
- the **CB** radio: choose a channel, tap a quick message or write one. Everybody of your organization who drives nearby on the same channel hears it. From 3 km on,
  words are lost in the noise, and beyond 6 km nobody hears you. It needs your shared position. With **Voice** on, messages are read aloud.

This needs a connection and known roads: from a world file, or driven before. Elsewhere, an arrow points straight to the place. One-way roads and bridges
are only known if the world file has them. **Voice** turns the spoken directions on. A phone speaks only after you have tapped it, once each time you open the page.

**Trips** can be played back on the map and compared with another drive on the same road.

## Updates

The app keeps itself up to date. New versions come from the server you are connected to, otherwise from the project's page on GitHub. Only versions
with the project's signature are accepted.

The previous version stays next to the app as `MotorTownFleet.old.exe` for a minute after the start of the new one. If you start it by accident, the new
version runs instead (from version 0.7.0).

An update never interrupts a drive: the app loads and installs it when the game has sent nothing for 2 minutes and the window is closed. While the
window is open, you see **Restart and update** instead. Turn this off under **Connection → Update automatically**.

If the folder of the program is write-protected, for example below `C:\Program Files`, move the program to another folder.

## Vehicle and cargo

**Driving** shows your vehicle from the side with its trailers and the cargo on board; **Large gauges → Cargo** shows the same picture large. Yellow means
loaded. The game sends the weight of the cargo, but not what it is: the name comes from the job you took and loaded for. With several trailers, the game only
tells their cargo together. The shape of the vehicle is a guess from its name and weight, and the wheels of trailers are drawn as outlines, because the game
does not send them.

**Weight on the wheels** is the average of the last ten seconds. It is most exact while you stand on level ground.

## Looking things up

**Driving → All values from the game** lists everything the game sends. **Trips** shows charts for every subject, for example the wear and temperature of
each tyre, and with the slider everything at one moment. **Condition** follows tyre wear and engine damage over all your trips.

## If nothing appears

| What you see | What to do |
|---|---|
| Waiting for the game | Telemetry is on, address and port match, and you are **driving**. Walking and riding along send nothing |
| The game sends data in another format | Select "Motor Town v1", not the Forza-compatible format |
| Another program uses this port | Quit it, or set another port in the app under **Connection** and in the game |
| Server not reachable | Nothing is lost. Drives are sent as soon as the server answers |
| Access was revoked | Disconnect and connect again |
| Server must be updated | The server is older than the app. Drives stay on your PC until its operator updates it |

## Privacy

Everything is stored in `%LOCALAPPDATA%\MotorTownFleetAgent`. Without a connection, none of it leaves your PC; the app only asks GitHub once a day whether there is a new version, which you can turn off. With one, the app sends
one sample per second with the values listed in [telemetry-protocol.md](telemetry-protocol.md); your money balance is left out unless
you turn it on. The access key is encrypted for your Windows user. The app does not read or change the game, its files or its memory.

Detailed samples are kept for 30 days or up to 500 MB (about 50 hours of driving); trips, tracks and the map stay until you delete them.

## Coming from agent 0.1.0

Quit the old agent, delete `agent.exe` and `MotorTownFleetAgent.exe`, and start the app. It takes over the connection and drives
that were not sent yet. If you had turned on the start at login, turn it on again in the app.

## Removing it

Choose **Disconnect** if the app is connected, turn off **Start with Windows**, quit it and delete the program. To delete your
recorded drives too, delete the folder named above.

## Command line

`agent.exe` is a separate tool for diagnostics. It uses the same data, so quit the app first.

| Command | Purpose |
|---|---|
| `agent doctor` | Checks settings, connection, clock and telemetry; `--export` writes a report without personal data |
| `agent capture --out FILE` | Records raw packets for checking the protocol. The file stays on your PC |
| `agent run`, `agent pair`, `agent unpair`, `agent status` | The app's functions without a window |
| `agent set allow-lan on` | Receives telemetry from another PC in your network |

`MotorTownFleet.exe --demo` simulates a drive. It has its own data and can only be connected to a demo organization.
