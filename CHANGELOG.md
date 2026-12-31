# Changelog

The application uses semantic versioning. The upload schema has its own version (currently 3).

## 0.8.0 – 2026-12-31

- **Navigation to any place:** choose **Destination** on the second screen or in the app's large gauges, search by name or take the nearest place of a kind, with
  the distance by road. Or select a place or any point on the map and choose **Drive here**. It ends by itself after you were there. In the app, the voice leads
  you there while the window is closed.
- **Cancel** on the navigation sign: fuel, a destination, or the way to the job. Fuel can now be cancelled without a job too; it asks again after you have refuelled.
- **CB radio** on the second screen and in the large gauges: 40 channels, quick messages and short texts. Only members who drive within about 6 km hear you, and
  from 3 km on, words are lost in the noise. With the voice on, messages are read aloud. They are deleted after 12 hours.
- The map of the app also shows the places that your organization has entered itself, and its production sites.
- Fixed: the large gauges and the second screen could stop working when new places or roads arrived after leaving their map.
- Fixed: without a position, the navigation sign said "Looking for the way" forever.

Update the server first; the app follows by itself.

## 0.7.0 – 2026-12-30

- **Vehicle and cargo:** a picture of your vehicle with its trailers behind it and what they carry now, under **Driving**, **My driving** and as **Cargo** on
  the second screen. Your axles are where they really are; the trailers are drawn alike, because the game does not send their shape. The cargo has a name when
  you loaded it for a job. With a trailer, you also see how much of it rests on your vehicle and how much on its own wheels.
- **Weight on the wheels:** how many kilograms each wheel, axle and side carries, live, and over a trip under **Tyres and brakes**.
- The tyres of a trailer cannot be shown: the game only sends the wheels of the vehicle that you drive. The page now says so.
- Fixed: when the app had updated itself while you quit it, the previous version could be started by accident. It now starts the new one.
- Fixed: at full steering lock, the front wheels of some trucks were shown as two axles.

## 0.6.0 – 2026-12-29

- **Spoken directions:** the app says the next turn on the way to your job, also while the game covers its window, and reads warnings aloud. On a phone, the
  second screen speaks. Off until you turn it on under **Connection** or with **Voice**.
- **Real travel times:** the server learns how fast you drive each road, by vehicle and with or without cargo. The second screen shows the arrival, and jobs,
  routes and "What next?" show the time from your own drives. The tracks of the last 30 days count from the start.
- **Profit by vehicle:** income, fuel, tolls and repairs from the changes of your balance, and what fuel costs at each station. This is an estimate and needs
  **Send my money balance too** in the app.
- **Goals** for a week or a month, such as 500 tonnes together, and **badges** for every member.
- **Races:** every lap that the game has timed, by track, and where you won or lost time against another lap. Times of challenges can be compared as well.
- **Problem places** on the map: hard braking, sharp turns, speeding, hot engines and lost time.
- Notifications for reached goals and new badges.

Update the server first; the app follows by itself.

## 0.5.0 – 2026-12-29

- **Navigation** on the second screen and in the app's large gauges: the way to load and deliver your job, with the next turn, and to the nearest fuel station
  or charger. It switches to fuel by itself when the fuel gets low. It uses the roads of the world file or the driven ones.
- **Live map and convoy** on the second screen: who is ahead, who is behind and how far by road, and who falls behind.
- **What transports earn:** by how much the balance rises while unloading, as an average for each transport, per tonne and per hour. The game reports no
  payments, so this is an estimate, and it needs **Send my money balance too** in the app.
- **What next?** suggests a job or cargo near you with the least empty driving, or with the most money.
- **Replay** of every trip on the map, up to 60 times as fast, and a comparison of two drives on the same road: speed and lead over the distance.
- **Challenges:** choose a start and a finish on the map. Every drive between them is timed by itself.
- **Notifications on phones and in browsers**, also while the website is closed: jobs, friends who start to drive, beaten times and warnings. Off until you
  turn them on in your profile, for every device separately. This needs HTTPS.
- In the app, jobs are sorted by the distance from your vehicle.
- **Fixed:** `scripts/backup.sh` could reject a good backup when the database was large.

Update the server first; the app follows by itself.

## 0.4.0 – 2026-12-29

- **The Windows app updates itself.** It takes new versions from the server it is connected to, or from GitHub without a connection. It installs them
  only while you are not driving and the window is closed; with an open window it shows a button. Updates need the project's signature. You can turn
  this off under **Connection**.
- **Jobs:** a production chain becomes jobs that members take, on the website or in the app. A job completes itself when cargo was loaded at the start and
  unloaded at the destination, recognized by position and weight.
- **Warnings** for hot coolant, overheating, worn tyres, engine damage, and fuel that does not last to the destination: in the app with a tone, on the
  website, and on Discord.
- **Points of interest** on the map: towns, fuel, chargers, car washes, weigh stations, dealers, parking, houses, race tracks. They need a new world file
  (format 2), which can also contain the road network.
- **Real distances:** routes, production chains and jobs follow the roads of the world file, or the roads that members have driven.
- **Second screen** with large gauges for a phone or tablet, and in the app.
- **Ranking** by distance, deliveries, calm driving, fuel and speed limits, and a weekly summary on Discord.
- More from the telemetry: driving style, consumption for 100 km and for the cargo, 0 to 100 km/h, braking distance, how long tyres last.
- **Vehicle links are more exact:** the number that the game gives to owned vehicles tells two trucks of the same model apart. It is valid for one driver
  only; until now it was wrongly used for everybody. Existing links are kept for the drivers who made these drives.

Update the server first. This version of the app has to be downloaded by hand once more; later ones arrive by themselves after the server has been
updated.

## 0.3.0 – 2026-12-29

- **Every value of the game is recorded, kept and shown**, live and for any moment of a trip. New are for example ABS, traction control, slip,
  springs, wheel loads, forces, lean, gears, lights and race checkpoints. Before, tyre wear and most other values were lost after 24 hours.
- **Vehicle condition:** tyre wear for every wheel, engine damage and temperatures over all trips.
- **World files:** one import adds the map, production sites and bus stops. The map also appears in the Windows app and works offline there.
- **Production chains:** what is made from what, where to load and deliver, and the way from raw material to product. A chain becomes one cargo
  route or one route per transport. Route stops can name cargo and amount.
- **Fixed: linking a vehicle** is remembered, also for vehicles without a unique ID, and applies to earlier drives. New vehicles can be added in
  the dialog, trips can be linked afterwards, and unlinking works.
- Tracks follow the road exactly. Long drives need far less computing time. Pages are not wider than the screen any more.

Update the server first; the new app waits until then. Older apps keep working. Trips of the last 24 hours on the server, and of the last 30 days in
the app, get the new values afterwards as far as they were recorded.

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
