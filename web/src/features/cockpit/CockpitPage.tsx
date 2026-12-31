import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApp } from "../../app/context";
import { call } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { parseTime } from "../../lib/format";
import { describe, freshness } from "../../lib/freshness";
import type { CbHeard, LiveState, MapPoint, Order } from "../../types";
import { useWorldMap } from "../map/WorldMapView";
import { usePlaces } from "../map/places";
import { useMapLayers } from "../map/useMapLayers";
import { useEconomy } from "../production/economy";
import { Cockpit, useScreenOn } from "./Cockpit";
import type { Cb } from "./CbRadio";
import { namedPlaces } from "./Destinations";
import { type AskWay, type Choice, type Mate, type Measure, Upkeep, storeChoice, storedChoice } from "./guide";
import { canSpeak, speak } from "./voice";

const voiceKey = "fleet.voice";
const radioKey = "fleet.cb";
const oldRadioMs = 30 * 60_000;

function storedRadio(): { on: boolean; channel: number } {
  const usual = { on: true, channel: 19 };
  try {
    const r = JSON.parse(localStorage.getItem(radioKey) ?? "{}") as Partial<typeof usual>;
    return { on: r.on !== false, channel: Number.isInteger(r.channel) && (r.channel as number) >= 1 && (r.channel as number) <= 40 ? (r.channel as number) : usual.channel };
  } catch {
    return usual;
  }
}

/** What this member has heard on the CB radio. The server sends only that. */
function useRadio(): Cb {
  const { company, user, memberName } = useApp();
  const heard = useCollection<CbHeard>("cb_messages", company.id);
  const [radio, setRadio] = useState(storedRadio);
  const [opened] = useState(() => Date.now());
  const messages = useMemo(() => heard.data?.filter((m) => parseTime(m.created) > opened - oldRadioMs)
    .map((m) => ({ id: m.id, channel: m.channel, from: memberName(m.sender), own: m.sender === user.id, text: m.text, signal: m.signal, at: m.created })), [heard.data, opened, memberName, user.id]);
  const talk = useCallback<Cb["talk"]>((channel, text) => call("POST", "/cb", { company: company.id, channel, text }), [company.id]);
  const set = (next: Partial<typeof radio>) => {
    const all = { ...radio, ...next };
    setRadio(all);
    localStorage.setItem(radioKey, JSON.stringify(all));
  };
  return { ...radio, messages, talk, set, problem: heard.isError ? "The CB is not available at the moment." : undefined };
}

/** For a phone or tablet next to the monitor. */
export default function CockpitPage() {
  const { company, user, thresholds, memberName } = useApp();
  const [params] = useSearchParams();
  const driver = params.get("driver") || user.id;
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const orders = useCollection<Order>("orders", company.id);
  const now = useNow();
  const navigate = useNavigate();
  useScreenOn();
  const [map, setMap] = useWorldMap();
  useMapLayers(map, { places: true, roads: true }, false);
  const { economy } = useEconomy(company.id);
  usePlaces(map, economy?.places);
  const points = useCollection<MapPoint>("map_points", company.id);
  const places = useMemo(() => namedPlaces(economy, points.data), [economy, points.data]);
  const cb = useRadio();
  const state = useMemo(() => (live.data ?? []).filter((s) => s.driver === driver).sort((a, b) => parseTime(b.observedAt) - parseTime(a.observedAt))[0], [live.data, driver]);
  const fresh = !!state && ["live", "stale"].includes(freshness(state, now, thresholds));
  const job = orders.data?.find((o) => o.status === "taken" && o.assignee === driver);
  const me = useMemo(() => (fresh && state?.position ? { x: state.position.x, y: state.position.y, headingDeg: state.metrics.headingDeg } : null), [fresh, state]);
  const mates = useMemo(
    () => (live.data ?? []).flatMap((s): Mate[] => (s.driver !== driver && s.position && freshness(s, now, thresholds) === "live"
      ? [{ id: s.id, name: memberName(s.driver), x: s.position.x, y: s.position.y, headingDeg: s.metrics.headingDeg, speedKmh: s.metrics.speedKmh, fuelPercent: s.metrics.fuelPercent }] : [])),
    [live.data, driver, now, thresholds, memberName],
  );
  const [choice, setChoice] = useState(() => storedChoice(company.id));
  const choose = useCallback((next: Choice) => {
    setChoice(next);
    storeChoice(company.id, next);
  }, [company.id]);
  const [upkeep] = useState(() => new Upkeep());
  const fuelPercent = state?.metrics.fuelPercent;
  useEffect(() => {
    if (!me) return;
    const next = upkeep.next(choice, fuelPercent, me);
    if (next !== choice) choose(next);
  }, [upkeep, choice, choose, fuelPercent, me]);
  const ask = useCallback<AskWay>((body) => call("POST", "/navigation", { company: company.id, driver, ...body }), [company.id, driver]);
  // A browser speaks only after a click on this page, so the choice is made again every time.
  const [on, setOn] = useState(false);
  const voice = useMemo(() => canSpeak() ? { on, paused: !on && localStorage.getItem(voiceKey) === "1", say: speak, set: (next: boolean) => {
    setOn(next);
    localStorage.setItem(voiceKey, next ? "1" : "0");
    if (next) speak("Voice directions are on.");
    else speechSynthesis.cancel();
  } } : undefined, [on]);
  const measure = useCallback<Measure>((pairs) => call("POST", "/routes/distances", { company: company.id, pairs }), [company.id]);
  return (
    <Cockpit m={fresh ? state.metrics : {}} vehicle={state?.vehicleRef} me={me} mates={mates} rangeM={fresh ? state.rangeM : null} warnings={fresh ? state.warnings : null} job={job}
      status={state ? describe(state, now, thresholds) : "No driving data yet"} ask={ask} measure={measure} voice={voice}
      choice={choice} onChoice={choose} places={places} cb={driver === user.id ? cb : undefined} onMap={setMap} onClose={() => navigate("/driving")} />
  );
}
