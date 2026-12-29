import { useMemo } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApp } from "../../app/context";
import { useCollection, useNow } from "../../lib/data";
import { parseTime } from "../../lib/format";
import { describe, freshness } from "../../lib/freshness";
import type { LiveState, Order } from "../../types";
import { jobText } from "../jobs/jobs";
import { Cockpit, useScreenOn } from "./Cockpit";

/** For a phone or tablet next to the monitor. */
export default function CockpitPage() {
  const { company, user, thresholds } = useApp();
  const [params] = useSearchParams();
  const driver = params.get("driver") || user.id;
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const orders = useCollection<Order>("orders", company.id);
  const now = useNow();
  const navigate = useNavigate();
  useScreenOn();
  const state = useMemo(() => (live.data ?? []).filter((s) => s.driver === driver).sort((a, b) => parseTime(b.observedAt) - parseTime(a.observedAt))[0], [live.data, driver]);
  const fresh = !!state && ["live", "stale"].includes(freshness(state, now, thresholds));
  const job = orders.data?.find((o) => o.status === "taken" && o.assignee === driver);
  return (
    <Cockpit m={fresh ? state.metrics : {}} rangeM={fresh ? state.rangeM : null} warnings={fresh ? state.warnings : null}
      job={job && `Job: ${jobText(job)}`} status={state ? describe(state, now, thresholds) : "No driving data yet"} onClose={() => navigate("/driving")} />
  );
}
