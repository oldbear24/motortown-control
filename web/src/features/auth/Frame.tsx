import { type ReactNode, useEffect } from "react";

/** Sign-in pages stand on the same blue sign as the navigation. */
export function Frame({ title, children }: { title: string; children: ReactNode }) {
  useEffect(() => {
    document.title = `${title} – Motor Town Fleet`;
  }, [title]);
  return (
    <main className="grid min-h-dvh content-center justify-items-center gap-6 p-4">
      <p className="rounded-xl bg-[#0b5cad] p-1.5">
        <span className="block rounded-lg border-2 border-white px-6 pt-3 pb-2 text-2xl font-extrabold text-white">Motor Town Fleet</span>
      </p>
      <div className="w-full max-w-md rounded-xl border border-line bg-surface p-6">
        <h1 className="mb-4">{title}</h1>
        {children}
      </div>
    </main>
  );
}
