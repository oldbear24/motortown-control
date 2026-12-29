import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useState } from "react";
import { useApp } from "../../app/context";
import { Button, Check, Dialog, Empty, Input, Loaded, Page, Panel, Select, Status, cx, useFeedback } from "../../components/ui";
import { call } from "../../lib/api";
import { useNow } from "../../lib/data";
import { num } from "../../lib/format";
import { type Badge, type Goal, type Measure, amount, goalState, goalTitle, levelOf, measureNames, useBadges, useGoals } from "./goals";

/** A bar whose text beside it says the same. */
export function Bar({ share, done }: { share: number; done?: boolean }) {
  return (
    <div aria-hidden className="h-2.5 overflow-hidden rounded-full bg-sunken">
      <div className={cx("h-full rounded-full", done ? "bg-good" : "bg-sign")} style={{ width: `${Math.min(100, Math.max(0, share * 100))}%` }} />
    </div>
  );
}

export function GoalCard({ goal, children }: { goal: Goal; children?: ReactNode }) {
  const { company, memberName } = useApp();
  const now = useNow();
  const state = goalState(goal, now, company.currencyLabel);
  const until = new Date(Date.parse(goal.to) - 1).toLocaleDateString("en-GB", { day: "numeric", month: "long", timeZone: company.timezone || "UTC" });
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4">
        <h3 className="text-lg">{goalTitle(goal, company.currencyLabel)}</h3>
        <Status tone={state.tone}>{state.text}</Status>
      </div>
      <Bar share={goal.value / goal.target} done={goal.value >= goal.target} />
      <p>
        <strong>{amount(goal.measure, goal.value, company.currencyLabel)}</strong> of {amount(goal.measure, goal.target, company.currencyLabel)}
        <span className="text-soft">, {goal.repeat ? `every ${goal.period}, this one until ${until}` : `until ${until}`}</span>
      </p>
      {goal.drivers.length > 0 && <p className="text-soft">{goal.drivers.slice(0, 6).map((d) => `${memberName(d.driver)} ${amount(goal.measure, d.value, company.currencyLabel)}`).join(", ")}</p>}
      {children}
    </div>
  );
}

export default function GoalsPage() {
  const { company, can, members, memberName, user } = useApp();
  const { say, fail, confirm } = useFeedback();
  const client = useQueryClient();
  const goals = useGoals(company.id);
  const badges = useBadges(company.id);
  const [adding, setAdding] = useState(false);
  const [member, setMember] = useState(user.id);
  const reload = () => client.invalidateQueries({ queryKey: ["goals", company.id] });
  const remove = async (g: Goal) => {
    if (!(await confirm({ title: `Delete the goal “${goalTitle(g, company.currencyLabel)}”?`, body: "What was driven stays.", action: "Delete goal" }))) return;
    try {
      await call("DELETE", `/goals/${g.id}`);
      await reload();
      say("Goal deleted");
    } catch (e) {
      fail(e);
    }
  };
  return (
    <Page title="Goals" intro="Reach something together, and collect badges. Everything is counted from your drives." actions={can.plan && <Button tone="primary" onClick={() => setAdding(true)}>Add goal</Button>}>
      <Loaded query={goals}>
        {(list) =>
          !list.length ? (
            <Empty title="No goals yet"><p>{can.plan ? "For example 500 tonnes in a week. Everybody sees who added how much." : "Somebody who plans in your organization can set goals."}</p></Empty>
          ) : (
            <div className="grid gap-5 lg:grid-cols-2">
              {list.map((g) => (
                <Panel key={g.id}>
                  <GoalCard goal={g}>{can.plan && <Button tone="remove" className="-ml-3.5 justify-self-start" onClick={() => void remove(g)}>Delete goal</Button>}</GoalCard>
                </Panel>
              ))}
            </div>
          )
        }
      </Loaded>
      <Loaded query={badges}>
        {(list) => (
          <Panel title="Badges" actions={members.length > 1 && <div className="w-56"><Select label="Badges of" value={member} onChange={(e) => setMember(e.target.value)} options={members.map((m): [string, string] => [m.user, m.user === user.id ? `${memberName(m.user)} (you)` : memberName(m.user)])} /></div>}>
            <ul className="grid gap-x-8 gap-y-6 sm:grid-cols-2 lg:grid-cols-3">{list.map((b) => <BadgeCard key={b.key} badge={b} member={member} />)}</ul>
          </Panel>
        )}
      </Loaded>
      <p className="text-sm text-soft">Badges count everything that a member has driven in this organization. A hard moment is braking or a turn with more than 0.4 g. New badges and reached goals are told on the overview, on Discord and, if you turn it on in your profile, on your phone.</p>
      <Dialog title="Add goal" open={adding} onClose={() => setAdding(false)}>
        <AddGoal onDone={() => { setAdding(false); void reload(); }} />
      </Dialog>
    </Page>
  );
}

const roman = ["", "I", "II", "III", "IV", "V"];

/** A round road sign with the level that was reached. */
function BadgeCard({ badge, member }: { badge: Badge; member: string }) {
  const level = levelOf(badge, member);
  const next = badge.steps[level];
  const value = badge.values?.[member] ?? 0;
  return (
    <li className="grid grid-cols-[3.5rem_minmax(0,1fr)] items-start gap-3">
      <span className={cx("grid size-14 place-items-center rounded-full pt-1 text-xl font-extrabold", level ? "border-4 border-sign bg-surface text-ink" : "border-2 border-dashed border-line text-soft")}>{roman[level] || "–"}</span>
      <div className="grid gap-1.5">
        <h3>{badge.name} <span className="font-normal text-soft">{level ? `level ${level} of ${badge.steps.length}` : "not earned yet"}</span></h3>
        {next ? (
          <>
            <Bar share={value / next.target} />
            <p className="text-sm">{next.text}<span className="text-soft">, now {num(value, value >= 100 || Number.isInteger(value) ? 0 : 1)}</span></p>
          </>
        ) : <p className="text-sm">{badge.steps.at(-1)?.text}. That is the highest level.</p>}
      </div>
    </li>
  );
}

function AddGoal({ onDone }: { onDone: () => void }) {
  const { company } = useApp();
  const { say, fail } = useFeedback();
  const [f, setF] = useState({ name: "", measure: "delivered" as Measure, target: "", period: "week", repeat: false });
  const [busy, setBusy] = useState(false);
  const units: Record<Measure, string> = { delivered: "tonnes", distance: "km", jobs: "jobs", deliveries: "deliveries", earned: company.currencyLabel || "money" };
  const save = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      await call("POST", "/goals", { company: company.id, ...f, target: Number(f.target) });
      say("Goal added");
      onDone();
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  return (
    <form className="grid gap-4" onSubmit={(e) => void save(e)}>
      <div className="grid gap-4 sm:grid-cols-2">
        <Select label="What counts" value={f.measure} onChange={(e) => setF({ ...f, measure: e.target.value as Measure })} options={measureNames} />
        <Input label={`Target in ${units[f.measure]}`} type="number" required min={0.1} step="any" value={f.target} onChange={(e) => setF({ ...f, target: e.target.value })} />
      </div>
      <Select label="Period" value={f.period} onChange={(e) => setF({ ...f, period: e.target.value })} options={[["week", "This week, Monday to Sunday"], ["month", "This month"]]} />
      <Check label={`Start again every ${f.period}`} checked={f.repeat} onChange={(repeat) => setF({ ...f, repeat })} />
      <Input label="Name" hint="Leave it empty to use the target as the name." maxLength={60} value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
      {f.measure === "earned" && <p className="text-sm text-soft">Only members who send their money balance add to this goal.</p>}
      <Button tone="primary" type="submit" busy={busy}>Add goal</Button>
    </form>
  );
}
