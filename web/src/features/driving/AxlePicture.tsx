import type { ReactNode } from "react";
import { axles } from "./values";

/** The vehicle from above: each row is an axle, the front is at the top. */
export function AxlePicture<T extends { f: number; r: number }>({ label, wheels, tile }: { label: string; wheels: T[]; tile: (w: T) => ReactNode }) {
  const tiles = (list: T[]) => list.map((w) => <div key={w.r}>{tile(w)}</div>);
  return (
    <ol className="grid gap-3" aria-label={label}>
      {axles(wheels).map((axle, i) => (
        <li key={i} className="grid grid-cols-[1fr_auto_1fr] items-center gap-2">
          <div className="flex justify-end gap-2">{tiles(axle.filter((w) => w.r < 0 || axle.length === 1))}</div>
          <span aria-hidden className="h-1.5 w-8 rounded bg-line sm:w-14" />
          <div className="flex gap-2">{axle.length > 1 && tiles(axle.filter((w) => w.r >= 0))}</div>
        </li>
      ))}
    </ol>
  );
}
