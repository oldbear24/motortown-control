import { type ReactNode, useCallback, useEffect, useMemo, useState } from "react";
import { type Theme, applyTheme, currentTheme } from "../app/theme";
import { Button, Check, Empty, Input, Loaded, Notice, Page, Panel, Select, Status, Table, cx, useFeedback } from "../components/ui";
import { type ConditionTrip, Change, ConditionView, tripDate, worst } from "../features/condition/ConditionView";
import { Dashboard } from "../features/driving/Dashboard";
import { History } from "../features/driving/History";
import { WorldMapView, useWorldMap } from "../features/map/WorldMapView";
import type { VehicleMarker } from "../features/map/worldMap";
import { methodText, segments } from "../features/trips/track";
import { corners, firstView } from "../lib/coords";
import { age, dateTime, distance, duration, num, withUnit } from "../lib/format";
import { ageSeconds, defaultThresholds, describe, freshness } from "../lib/freshness";
import type { Position, TrackPoint } from "../types";
import { type AppState, type LiveSample, type LocalTrip, local, useAppState, useHistory, useLive, useMaps, useRoads, useTeam, useTrack, useTrips } from "./local";
import { UpdateNotice, UpdateSettings } from "./Updates";

const none: TrackPoint[] = [];

type View = "drive" | "map" | "trips" | "condition" | "connect";
const views: [View, string][] = [["drive", "Driving"], ["map", "Map"], ["trips", "Trips"], ["condition", "Condition"], ["connect", "Connection"]];

export function DesktopApp() {
  const state = useAppState();
  const [view, setView] = useState<View>("drive");
  const [trip, setTrip] = useState("");
  return (
    <div className="flex h-dvh flex-col sm:flex-row">
      <aside className="shrink-0 bg-[#0b5cad] p-2 sm:w-56">
        <div className="flex h-full flex-col justify-between gap-4 rounded-lg border-2 border-white p-2 sm:p-3">
          <nav aria-label="Main" className="flex gap-1 sm:grid">
            <p className="mb-3 hidden px-3 pt-2 text-xl leading-tight font-extrabold text-white sm:block">Motor Town Fleet</p>
            {views.map(([v, label]) => (
              <button key={v} type="button" aria-current={view === v ? "page" : undefined} onClick={() => { setView(v); setTrip(""); }} className={cx("min-h-10 flex-1 rounded-md px-3 pt-0.5 text-left font-semibold", view === v ? "bg-white text-[#0b5cad]" : "text-white/90 hover:bg-white/12")}>
                {label}
              </button>
            ))}
          </nav>
          {state.data && <SideStatus s={state.data} />}
        </div>
      </aside>
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        {state.data && <UpdateNotice s={state.data} />}
        {state.data?.status.demo && <p className="bg-marker px-4 pt-1.5 pb-1 text-center font-semibold text-[#17232d]">Demo: this drive is simulated.</p>}
        <main className="min-h-0 flex-1 overflow-y-auto">
          <Loaded query={state}>
            {(s) => (
              <>
                {view === "drive" && <DriveView s={s} />}
                {view === "map" && <MapView s={s} />}
                {view === "trips" && <TripsView open={trip} setOpen={setTrip} />}
                {view === "condition" && <CarView show={(id) => { setTrip(id); setView("trips"); }} />}
                {view === "connect" && <ConnectView s={s} />}
              </>
            )}
          </Loaded>
        </main>
      </div>
    </div>
  );
}

const connectionText: Record<AppState["status"]["connection"], string> = {
  local: "Only on this PC", connecting: "Connecting", online: "Sending to your organization", offline: "Server not reachable", unauthorized: "Access was revoked", outdated: "Server must be updated",
};

function SideStatus({ s }: { s: AppState }) {
  return (
    <div className="hidden gap-2 px-1 text-sm text-white sm:grid">
      <p>
        <span className="block font-semibold">{s.status.gameState === "receiving" ? "Recording your drive" : "Waiting for the game"}</span>
        <span className="text-white/80">{s.connected ? s.status.company : "No account needed"}</span>
      </p>
      <p className="text-white/80">{connectionText[s.status.connection]}{s.connected && s.status.queuedSamples > 5 ? `, ${num(s.status.queuedSamples)} seconds to send` : ""}</p>
    </div>
  );
}

function DriveView({ s }: { s: AppState }) {
  const live = useLive();
  const history = useHistory();
  const sample = live.data?.sample;
  const fresh = !!sample && (live.data?.ageMs ?? 0) < 5000;
  if (s.status.gameState === "invalid")
    return (
      <Page title="Driving">
        <Notice tone="bad">
          <p className="font-semibold">The game sends data in another format.</p>
          <p>Open Options, Gameplay in the game and set the telemetry output format to “Motor Town v1”.</p>
        </Notice>
      </Page>
    );
  if (!sample)
    return (
      <Page title="Driving">
        <Empty title="Waiting for the game">
          <GameSettings port={s.settings.port} />
        </Empty>
      </Page>
    );
  return (
    <Page title="Driving">
      <Dashboard title={sample.vehicleRef?.name || "Unknown vehicle"} subtitle={sample.moneyBalance == null ? "" : `Your money: ${num(sample.moneyBalance)}`} m={fresh ? sample : {}} vehicle={sample.vehicleRef} position={fresh ? sample.position : null} status={fresh ? <Status tone={sample.paused ? "warn" : "good"}>{sample.paused ? "Game paused" : (sample.speedKmh ?? 0) >= 2 ? "Driving" : "Stopped"}</Status> : <Status tone="idle">Not driving now</Status>} />
      <History title="Last 10 minutes" points={history.data ?? none} />
    </Page>
  );
}

function GameSettings({ port }: { port: string }) {
  return (
    <>
      <p>In Motor Town, open Options, Gameplay and set these values. Then take the driver's seat of a vehicle.</p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1 rounded bg-surface p-4 text-ink [&_dd]:font-semibold">
        <dt>Enable Telemetry Output</dt><dd>On</dd>
        <dt>Telemetry Output Format</dt><dd>Motor Town v1</dd>
        <dt>Telemetry Target Address</dt><dd>127.0.0.1</dd>
        <dt>Telemetry Port</dt><dd>{port}</dd>
      </dl>
    </>
  );
}

function MapView({ s }: { s: AppState }) {
  const [map, setMap] = useWorldMap();
  const live = useLive();
  const roads = useRoads("/roads");
  const teamRoads = useRoads("/team/roads", s.connected);
  const team = useTeam(s.connected);
  const maps = useMaps();
  useEffect(() => map?.setImages(maps.data ?? []), [map, maps.data]);
  const [follow, setFollow] = useState(true);
  const [fitted, setFitted] = useState(false);
  const sample: LiveSample | null | undefined = live.data?.sample;
  const own = !!sample && (live.data?.ageMs ?? 0) < 5000;
  const offset = team.data ? Date.parse(team.data.serverTime) - team.dataUpdatedAt : 0;
  const now = Date.now() + offset;
  const others = (team.data?.members ?? []).filter((m) => !m.own);
  const markers: VehicleMarker[] = others.flatMap((m) => {
    const current = freshness(m, now, defaultThresholds) === "live";
    return m.position ? [{ id: m.id, name: m.name, position: m.position, headingDeg: m.metrics.headingDeg, current, own: false, detail: current ? withUnit(m.metrics.speedKmh, "km/h") : `Last seen ${age(ageSeconds(m, now))}` }] : [];
  });
  if (sample?.position) markers.push({ id: "own", name: "You", position: sample.position, headingDeg: sample.headingDeg, current: own, own: true, detail: own ? withUnit(sample.speedKmh, "km/h") : "Not driving now" });
  useEffect(() => map?.setVehicles(markers));
  const lines = useMemo(() => (roads.data?.lines ?? []).concat(teamRoads.data?.lines ?? []), [roads.data, teamRoads.data]);
  useEffect(() => map?.setDriven(lines), [map, lines]);
  const known = useMemo(() => {
    const p: { x: number; y: number }[] = [];
    for (let i = 0; i < lines.length; i += 4) p.push({ x: lines[i] as number, y: lines[i + 1] as number });
    return corners(p);
  }, [lines]);
  const vehicles = markers.map((m) => m.position);
  const ready = !!live.data && !!roads.data && (!s.connected || !team.isPending);
  useEffect(() => {
    if (!map || !ready || fitted) return;
    const view = firstView(vehicles, known);
    if (!view.length) return;
    map.fit(view);
    setFitted(true);
  }, [map, ready, fitted, vehicles, known]);
  const x = sample?.position?.x;
  const y = sample?.position?.y;
  useEffect(() => {
    if (map && follow && x !== undefined && y !== undefined) map.panTo({ x, y });
  }, [map, follow, x, y]);
  return (
    <div className="flex h-full flex-col lg:flex-row">
      <h1 className="sr-only">Map</h1>
      <div className="relative min-h-[50dvh] flex-1">
        <WorldMapView onReady={setMap} label="Map of the roads you have driven" />
        {ready && !lines.length && !maps.data?.length && <p className="absolute top-3 left-3 z-[500] max-w-80 rounded-md bg-surface px-3 py-2 text-sm shadow">This map draws itself: roads appear as you drive them.</p>}
      </div>
      <section aria-label="Drivers" className="w-full shrink-0 overflow-y-auto border-line bg-surface p-4 lg:w-72 lg:border-l">
        <div className="grid gap-3">
          <Check label="Follow my vehicle" checked={follow} onChange={setFollow} disabled={!sample?.position} />
          <div className="grid grid-cols-2 gap-2">
            <Button disabled={!vehicles.length} onClick={() => { setFollow(false); map?.fit(vehicles); }}>Vehicles</Button>
            <Button disabled={!known.length} onClick={() => { setFollow(false); map?.fit([...known, ...vehicles]); }}>Whole map</Button>
          </div>
        </div>
        {s.connected ? (
          <>
            <h2 className="mt-6 mb-1">{team.data?.company ?? s.status.company}</h2>
            {team.error && <p className="text-soft">Other drivers are not available at the moment. Your own drive is still recorded.</p>}
            <ul className="divide-y divide-line">
              {others.map((m) => (
                <li key={m.id} className="py-2.5">
                  <span className="flex items-baseline justify-between gap-2">
                    <strong className="truncate">{m.name}</strong>
                    <Status tone={freshness(m, now, defaultThresholds) === "live" ? "good" : "idle"}>{describe(m, now, defaultThresholds)}</Status>
                  </span>
                  <span className="block truncate text-soft">{m.vehicle || "Unknown vehicle"}</span>
                  {!m.position && <span className="text-sm text-soft">{m.positionWithheld ? "Does not share the position" : "No position received"}</span>}
                </li>
              ))}
              {!others.length && !team.error && <li className="py-2.5 text-soft">No other member has driven yet.</li>}
            </ul>
          </>
        ) : (
          <p className="mt-6 text-sm text-soft">Connect the app to an organization to see other drivers here.</p>
        )}
      </section>
    </div>
  );
}

function CarView({ show }: { show: (trip: string) => void }) {
  const trips = useTrips();
  const list = (trips.data ?? []).map((t): ConditionTrip => {
    const model = t.vehicleRef?.name || "Unknown vehicle";
    return { ...t, vehicle: t.vehicleRef?.key || model, vehicleName: model };
  });
  return (
    <Page title="Vehicle condition" intro="Tyre wear, engine damage and temperatures of every trip.">
      <Loaded query={trips}>{() => <ConditionView trips={list} link={(t) => <button type="button" onClick={() => show(t.id)} className="font-semibold text-sign underline">{tripDate(t)}</button>} />}</Loaded>
    </Page>
  );
}

function TripsView({ open, setOpen }: { open: string; setOpen: (trip: string) => void }) {
  const trips = useTrips();
  const trip = trips.data?.find((t) => t.id === open);
  if (trip) return <TripView trip={trip} back={() => setOpen("")} />;
  return (
    <Page title="Trips" intro="Every drive is recorded on this PC, also without a connection.">
      <Loaded query={trips}>
        {(list) =>
          !list.length ? (
            <Empty title="No trips yet">
              <p>A trip starts by itself once your vehicle has moved 100 metres.</p>
            </Empty>
          ) : (
            <Table caption="Trips" head={["Started", "Vehicle", "Distance", "Time", "Fuel used", "Organization"]}>
              {list.map((t) => (
                <tr key={t.id}>
                  <td>
                    <button type="button" onClick={() => setOpen(t.id)} className="font-semibold text-sign underline">{dateTime(t.startedAt)}</button>
                    {t.active && <span className="block text-sm"><Status tone="good">In progress</Status></span>}
                  </td>
                  <td>{t.vehicleRef?.name || "Unknown"}</td>
                  <td>{t.distanceMethod === "speed_estimate" && "about "}{distance(t.distanceM)}</td>
                  <td>{duration(t.durationS)}</td>
                  <td>{t.energyUsedKwh !== null ? withUnit(t.energyUsedKwh, "kWh", 1) : withUnit(t.fuelUsedL, "L", 1)}</td>
                  <td>{t.synced ? <Status tone="good">Sent</Status> : <span className="text-soft">Only on this PC</span>}</td>
                </tr>
              ))}
            </Table>
          )
        }
      </Loaded>
    </Page>
  );
}

function TripView({ trip, back }: { trip: LocalTrip; back: () => void }) {
  const { say, fail, confirm } = useFeedback();
  const [map, setMap] = useWorldMap();
  const roads = useRoads("/roads");
  const maps = useMaps();
  useEffect(() => map?.setImages(maps.data ?? []), [map, maps.data]);
  const track = useTrack(trip.id, trip.endedAt);
  const parts = useMemo(() => segments(track.data ?? []), [track.data]);
  useEffect(() => map?.setDriven(roads.data?.lines ?? []), [map, roads.data]);
  useEffect(() => {
    map?.setTrail(parts);
    if (parts.length) map?.fit(parts.flat(), 0);
  }, [map, parts]);
  const onMoment = useCallback((p: Position | null) => map?.setCursor(p), [map]);
  const remove = async () => {
    if (!(await confirm({ title: "Delete this trip?", body: trip.synced ? "It is deleted from this PC. Your organization keeps the copy it received." : "It is deleted from this PC and will not be sent to an organization.", action: "Delete trip" }))) return;
    try {
      await local("POST", `/trips/${encodeURIComponent(trip.id)}/delete`);
      say("Trip deleted");
      back();
    } catch (e) {
      fail(e);
    }
  };
  return (
    <Page title={trip.vehicleRef?.name || "Trip"} intro={dateTime(trip.startedAt)} actions={<><Button onClick={back}>All trips</Button>{!trip.active && <Button tone="remove" onClick={() => void remove()}>Delete trip</Button>}</>}>
      <div className="h-80 overflow-hidden rounded-lg border border-line">
        <WorldMapView onReady={setMap} label="Map with the recorded track" />
      </div>
      <Panel>
        <dl className="grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-4 [&_dd]:text-xl [&_dd]:font-bold [&_dt]:text-sm [&_dt]:text-soft">
          <div><dt>Distance</dt><dd>{distance(trip.distanceM)}</dd><p className="text-sm text-soft">{methodText[trip.distanceMethod]}</p></div>
          <div><dt>Duration</dt><dd>{duration(trip.durationS)}</dd><p className="text-sm text-soft">{duration(trip.movingS)} moving</p></div>
          <div><dt>Average while moving</dt><dd>{withUnit(trip.avgMovingSpeedKmh, "km/h")}</dd><p className="text-sm text-soft">Highest {withUnit(trip.maxSpeedKmh, "km/h")}</p></div>
          <div><dt>Most worn tyre</dt><dd><Change from={worst(trip.condition, "start")} to={worst(trip.condition, "end")} /></dd></div>
          <div><dt>Engine damage</dt><dd><Change from={trip.condition?.engineStart ?? null} to={trip.condition?.engineEnd ?? null} /></dd></div>
          <div><dt>Highest coolant temperature</dt><dd>{withUnit(trip.condition?.maxCoolantC, "°C")}</dd></div>
          <div><dt>Fuel used</dt><dd>{trip.energyUsedKwh !== null ? withUnit(trip.energyUsedKwh, "kWh", 1) : withUnit(trip.fuelUsedL, "L", 1)}</dd></div>
        </dl>
      </Panel>
      <History title="During the trip" points={track.data ?? none} vehicle={trip.vehicleRef} onMoment={onMoment} />
    </Page>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Panel title={title}>
      <div className="grid max-w-xl gap-4">{children}</div>
    </Panel>
  );
}

function ConnectView({ s }: { s: AppState }) {
  const { say, fail, confirm } = useFeedback();
  const [server, setServer] = useState(s.lastServer);
  const [name, setName] = useState("My PC");
  const [history, setHistory] = useState(true);
  const [port, setPort] = useState(s.settings.port);
  const [theme, setTheme] = useState<Theme>(currentTheme);
  const [busy, setBusy] = useState(false);
  const act = async (work: () => Promise<unknown>, done?: string) => {
    setBusy(true);
    try {
      await work();
      if (done) say(done);
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  };
  const disconnect = async () => {
    if (!(await confirm({ title: `Disconnect from ${s.status.company}?`, body: "The app keeps recording on this PC. Drives that were sent stay in the organization.", action: "Disconnect" }))) return;
    await act(async () => {
      const { told } = await local<{ told: boolean }>("POST", "/disconnect");
      if (!told) fail(new Error("The server could not be told about it. Please revoke this PC on the website."));
    }, "Disconnected");
  };
  return (
    <Page title="Connection" intro="The app works completely without an account. Connect it to share your position and trips with other players.">
      {s.connected ? (
        <Section title={s.status.company || "Your organization"}>
          <p><Status tone={s.status.connection === "online" ? "good" : s.status.connection === "connecting" ? "idle" : "warn"}>{connectionText[s.status.connection]}</Status></p>
          {s.status.lastError && s.status.connection !== "online" && <Notice tone="warn">{s.status.lastError.charAt(0).toUpperCase() + s.status.lastError.slice(1)}. Your drives are kept and sent later.</Notice>}
          {s.status.sharePosition === false && <p>Your position is hidden from other members. You can change this on the website.</p>}
          {s.status.queuedSamples > 0 && <p>{num(s.status.queuedSamples)} seconds of driving are waiting to be sent.</p>}
          <p className="text-soft">{s.status.server}</p>
          <div className="flex flex-wrap gap-2">
            <Button tone="primary" onClick={() => void act(() => local("POST", "/website"))}>Open the website</Button>
            <Button busy={busy} onClick={() => void disconnect()}>Disconnect</Button>
          </div>
        </Section>
      ) : s.waitingForBrowser ? (
        <Section title="Continue in your browser">
          <p>Sign in there, for example with Discord, choose your organization and allow this PC. Then come back here.</p>
          <p role="status"><Status tone="warn">Waiting for the browser</Status></p>
          <Button className="justify-self-start" onClick={() => void act(() => local("POST", "/connect/cancel"))}>Cancel</Button>
        </Section>
      ) : (
        <Section title="Connect to an organization">
          {s.connectProblem && <Notice tone="bad">{s.connectProblem}</Notice>}
          <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void act(() => local("POST", "/connect", { server, name, history })); }}>
            <Input label="Address of the website" required placeholder="https://fleet.example.com" value={server} onChange={(e) => setServer(e.target.value)} />
            <Input label="Name of this PC" hint="Members of the organization see it." required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />
            {s.unsentTrips > 0 && <Check label={`Also send my earlier trips (${num(s.unsentTrips)})`} hint="Trips of the last 30 days that are only on this PC so far." checked={history} onChange={setHistory} />}
            <Button tone="primary" type="submit" busy={busy} className="justify-self-start">Sign in with the browser</Button>
          </form>
        </Section>
      )}
      <Section title="Game">
        <GameSettings port={s.settings.port} />
        <form className="flex flex-wrap items-end gap-3" onSubmit={(e) => { e.preventDefault(); void act(() => local("POST", "/settings", { port }), "Saved. Restart the app and set the same port in the game."); }}>
          <div className="w-40"><Input label="Port" inputMode="numeric" value={port} onChange={(e) => setPort(e.target.value)} /></div>
          <Button type="submit" disabled={port === s.settings.port}>Change port</Button>
        </form>
      </Section>
      <Section title="App">
        {s.settings.autostartAvailable && <Check label="Start with Windows" hint="The app waits in the notification area next to the clock." checked={s.settings.autostart} onChange={(on) => void act(() => local("POST", "/settings", { autostart: on }), on ? "The app starts with Windows" : "The app does not start with Windows")} />}
        <Check label="Send my money balance too" hint="Off by default. The balance is always visible to you on this PC." checked={s.settings.shareMoney} onChange={(on) => void act(() => local("POST", "/settings", { shareMoney: on }), "Saved. It applies after the next start.")} />
        <UpdateSettings s={s} />
        <div className="w-56">
          <Select label="Appearance" value={theme} onChange={(e) => { const t = e.target.value as Theme; setTheme(t); applyTheme(t); }} options={[["system", "Automatic"], ["light", "Day"], ["dark", "Night"]]} />
        </div>
        <p className="text-sm text-soft">Closing the window does not stop the recording. To quit, use the icon next to the clock. Version {s.status.version}, {num(s.status.storeBytes / 1_048_576, 1)} MB of drives stored on this PC.</p>
      </Section>
    </Page>
  );
}
