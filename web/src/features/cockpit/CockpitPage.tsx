import { useCallback, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApp } from "../../app/context";
import { call } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { parseTime } from "../../lib/format";
import { describe, freshness } from "../../lib/freshness";
import type { LiveState, Order } from "../../types";
import { useWorldMap } from "../map/WorldMapView";
import { usePlaces } from "../map/places";
import { useMapLayers } from "../map/useMapLayers";
import { useEconomy } from "../production/economy";
import { Cockpit, useScreenOn } from "./Cockpit";
import type { AskWay, Mate, Measure } from "./guide";
import { canSpeak, speak } from "./voice";

const voiceKey = "fleet.voice";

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
  const state = useMemo(() => (live.data ?? []).filter((s) => s.driver === driver).sort((a, b) => parseTime(b.observedAt) - parseTime(a.observedAt))[0], [live.data, driver]);
  const fresh = !!state && ["live", "stale"].includes(freshness(state, now, thresholds));
  const job = orders.data?.find((o) => o.status === "taken" && o.assignee === driver);
  const me = useMemo(() => (fresh && state?.position ? { x: state.position.x, y: state.position.y, headingDeg: state.metrics.headingDeg } : null), [fresh, state]);
  const mates = useMemo(
    () => (live.data ?? []).flatMap((s): Mate[] => (s.driver !== driver && s.position && freshness(s, now, thresholds) === "live"
      ? [{ id: s.id, name: memberName(s.driver), x: s.position.x, y: s.position.y, headingDeg: s.metrics.headingDeg, speedKmh: s.metrics.speedKmh, fuelPercent: s.metrics.fuelPercent }] : [])),
    [live.data, driver, now, thresholds, memberName],
  );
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
      status={state ? describe(state, now, thresholds) : "No driving data yet"} ask={ask} measure={measure} voice={voice} onMap={setMap} onClose={() => navigate("/driving")} />
  );
}
