import { useQuery } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { Link } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Dialog, Empty, Input, Loaded, Notice, Page, Panel, useFeedback } from "../../components/ui";
import { call } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { age, distance, minutes, num, parseTime } from "../../lib/format";
import type { Economy } from "../production/economy";
import { useEconomy } from "../production/economy";
import type { Order, Site } from "../../types";
import { NextPanel } from "./NextPanel";
import { jobText, progress } from "./jobs";

export interface Way {
  m: number;
  road: boolean;
  /** How long earlier drives took, or null when too little has been driven. */
  seconds: number | null;
  /** Part of the way that somebody has driven before, from 0 to 1. */
  measured: number;
}
/** Distances by the roads that are known, otherwise in a straight line. */
export function useDistances(company: string, pairs: [number, number, number, number][], /** Whether the vehicle carries cargo on each of them. */ loaded: boolean[] = pairs.map(() => true)) {
  return useQuery({
    queryKey: ["distances", company, pairs, loaded],
    enabled: pairs.length > 0,
    staleTime: 60_000,
    placeholderData: (old) => old,
    queryFn: async () => (await call<{ distances: Way[] }>("POST", "/routes/distances", { company, pairs: pairs.slice(0, 100), loaded: loaded.slice(0, 100) })).distances,
  });
}
export const wayText = (w: Pick<Way, "m" | "road"> & { seconds?: number | null } | undefined) => (w ? `${distance(w.m)}${w.road ? " by road" : " straight"}${w.seconds != null ? `, about ${minutes(w.seconds)}` : ""}` : "");

export default function JobsPage() {
  const { company, user, can, memberName, membership } = useApp();
  const { say, fail, confirm } = useFeedback();
  const orders = useCollection<Order>("orders", company.id);
  const { economy } = useEconomy(company.id);
  const now = useNow();
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState("");
  const list = orders.data ?? [];
  const of = (status: Order["status"]) => list.filter((o) => o.status === status);
  const mine = of("taken").filter((o) => o.assignee === user.id);
  const others = of("taken").filter((o) => o.assignee !== user.id);
  const open = of("open");
  const done = of("done").sort((a, b) => parseTime(b.doneAt) - parseTime(a.doneAt)).slice(0, 15);
  const measured = [...mine, ...others, ...open];
  const ways = useDistances(company.id, measured.map((o) => [o.fromX, o.fromY, o.toX, o.toY]));
  const act = async (o: Order, action: "take" | "release" | "done" | "reopen", text: string) => {
    setBusy(o.id);
    try {
      await call("POST", `/orders/${o.id}/${action}`);
      say(text);
    } catch (e) {
      fail(e);
    }
    setBusy("");
  };
  const remove = async (o: Order) => {
    if (!(await confirm({ title: "Delete this job?", body: jobText(o), action: "Delete job" }))) return;
    try {
      await call("DELETE", `/orders/${o.id}`);
      say("Job deleted");
    } catch (e) {
      fail(e);
    }
  };
  const card = (o: Order) => (
    <li key={o.id} className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2 py-3 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <p className="font-semibold">{jobText(o)}</p>
        <p className="text-soft">
          {o.status !== "done" && wayText(ways.data?.[measured.indexOf(o)])}
          {o.status === "taken" && `, ${o.assignee === user.id ? "you" : memberName(o.assignee)}: ${progress(o).toLowerCase()}`}
          {o.status === "done" && `${memberName(o.assignee)}, ${age((now - parseTime(o.doneAt)) / 1000)}${o.automatic ? ", detected automatically" : ""}${o.earned ? `, balance +${num(o.earned)} ${company.currencyLabel}`.trimEnd() : ""}`}
        </p>
        {(o.chain || o.note) && <p className="text-sm text-soft">{[o.chain, o.note].filter(Boolean).join(". ")}</p>}
      </div>
      <div className="flex flex-wrap gap-2">
        {o.status === "open" && <Button tone="primary" busy={busy === o.id} onClick={() => void act(o, "take", "The job is yours")}>Take job</Button>}
        {o.status === "taken" && (o.assignee === user.id || can.plan) && (
          <>
            <Button busy={busy === o.id} onClick={() => void act(o, "done", "Job done")}>Mark as done</Button>
            <Button tone="quiet" onClick={() => void act(o, "release", "The job is open again")}>Give back</Button>
          </>
        )}
        {o.status === "done" && (o.assignee === user.id || can.plan) && <Button tone="quiet" onClick={() => void act(o, "reopen", "The job is open again")}>Repeat</Button>}
        {can.plan && <Button tone="remove" onClick={() => void remove(o)}>Delete</Button>}
      </div>
    </li>
  );
  const section = (title: string, items: Order[]) => items.length > 0 && <Panel title={title}><ul className="divide-y divide-line">{items.map(card)}</ul></Panel>;
  return (
    <Page title="Jobs" intro="Take a job, drive it, and it completes itself when your cargo is unloaded at the destination." actions={can.plan && <Button tone="primary" onClick={() => setAdding(true)}>Add job</Button>}>
      {!membership.shareLocation && <Notice tone="info">You hide your position, so your deliveries are not detected. Mark your jobs as done yourself.</Notice>}
      {orders.data && <NextPanel open={open} />}
      <Loaded query={orders}>
        {() =>
          !list.length ? (
            <Empty title="No jobs yet">
              <p>{can.plan ? "Create jobs from a production chain, or add a single one here." : "Somebody who plans in your organization can create jobs."}</p>
              {can.plan && <Link to="/production" className="font-semibold text-sign underline">Open production chains</Link>}
            </Empty>
          ) : (
            <>
              {section("My jobs", mine)}
              {section("Open jobs", open)}
              {section("Other drivers", others)}
              {section("Done", done)}
              <p className="text-sm text-soft">Deliveries are recognized by position and weight: the cargo has to be loaded near the start and unloaded near the destination, and the job counts once you drive away. The game does not say which cargo it is.</p>
            </>
          )
        }
      </Loaded>
      <Dialog title="Add job" open={adding} onClose={() => setAdding(false)}>
        <AddJob economy={economy} onDone={() => setAdding(false)} />
      </Dialog>
    </Page>
  );
}

function AddJob({ economy, onDone }: { economy: Economy | null; onDone: () => void }) {
  const { company } = useApp();
  const { say, fail } = useFeedback();
  const [f, setF] = useState({ cargo: "", amount: "", from: "", to: "", note: "" });
  const [busy, setBusy] = useState(false);
  const sites = [...(economy?.sites.values() ?? [])];
  const cargos = [...(economy?.cargos.values() ?? [])];
  const byName = <T extends { name: string }>(list: T[], name: string) => list.find((x) => x.name.toLowerCase() === name.trim().toLowerCase());
  const save = async (e: FormEvent) => {
    e.preventDefault();
    const [from, to] = [byName(sites, f.from), byName(sites, f.to)];
    if (!from || !to) return fail(new Error("Choose both places from the list."));
    const cargo = byName(cargos, f.cargo);
    setBusy(true);
    try {
      await createJobs(company.id, [{ cargo: cargo?.id ?? "", cargoName: f.cargo, amount: Number(f.amount) > 0 ? Number(f.amount) : null, massKg: cargo?.massKg ?? null, from, to, chain: "", note: f.note }]);
      say("Job added");
      onDone();
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  if (!sites.length)
    return (
      <Notice tone="info">
        Jobs need places. Import a <Link to="/agents#maps" className="underline">world file</Link> first.
      </Notice>
    );
  return (
    <form className="grid gap-4" onSubmit={(e) => void save(e)}>
      <datalist id="job-cargo">{cargos.map((c) => <option key={c.id} value={c.name} />)}</datalist>
      <datalist id="job-sites">{sites.map((s) => <option key={s.id} value={s.name}>{s.area}</option>)}</datalist>
      <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
        <Input label="Cargo" required maxLength={80} list="job-cargo" value={f.cargo} onChange={(e) => setF({ ...f, cargo: e.target.value })} />
        <Input label="Amount" type="number" min={1} value={f.amount} onChange={(e) => setF({ ...f, amount: e.target.value })} />
      </div>
      <Input label="Load at" required list="job-sites" value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} />
      <Input label="Deliver to" required list="job-sites" value={f.to} onChange={(e) => setF({ ...f, to: e.target.value })} />
      <Input label="Note" maxLength={300} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} />
      <Button tone="primary" type="submit" busy={busy}>Add job</Button>
    </form>
  );
}

export interface NewJob {
  cargo: string;
  cargoName: string;
  amount: number | null;
  massKg: number | null;
  from: Site;
  to: Site;
  chain: string;
  note: string;
}
export function createJobs(company: string, jobs: NewJob[]) {
  const place = (s: Site) => ({ id: s.id, name: s.name, x: s.x, y: s.y });
  return call<{ ids: string[] }>("POST", "/orders", { company, orders: jobs.map((j) => ({ ...j, from: place(j.from), to: place(j.to) })) });
}
