import type { Warning } from "../../types";

/** What the driver should know now. The rules are the same on the server and in the app. */
export function Warnings({ list }: { list: Warning[] | null | undefined }) {
  if (!list?.length) return null;
  return (
    <ul aria-label="Warnings" className="grid gap-2">
      {list.map((w) => (
        <li key={w.kind} role="alert" className={w.severity === "critical" ? "rounded-md bg-bad px-4 py-3 text-lg font-bold text-surface" : "rounded-md bg-warn-soft px-4 py-3 font-semibold"}>
          <span aria-hidden>▲ </span>
          {w.message}
        </li>
      ))}
    </ul>
  );
}
