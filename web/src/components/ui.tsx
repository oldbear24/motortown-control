import { type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes, type TextareaHTMLAttributes, createContext, useCallback, useContext, useEffect, useId, useMemo, useRef, useState } from "react";
import { errorText } from "../lib/api";

export function cx(...parts: (string | false | null | undefined)[]): string {
  return parts.filter(Boolean).join(" ");
}

type Tone = "primary" | "plain" | "danger" | "quiet" | "remove";
const tones: Record<Tone, string> = {
  primary: "bg-sign text-sign-ink hover:brightness-110",
  plain: "bg-surface text-ink border border-line hover:border-soft",
  danger: "bg-bad text-surface hover:brightness-110",
  quiet: "text-sign hover:underline underline-offset-4",
  remove: "text-bad hover:underline underline-offset-4",
};

export function Button({ tone = "plain", busy, className, children, ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { tone?: Tone; busy?: boolean }) {
  return (
    <button type="button" {...rest} disabled={rest.disabled || busy} aria-busy={busy || undefined} className={cx("inline-flex min-h-10 items-center justify-center gap-2 rounded-md px-3.5 pt-0.5 font-semibold transition disabled:opacity-55", tones[tone], className)}>
      {children}
    </button>
  );
}

const control = "min-h-10 w-full rounded-md border border-line bg-surface px-3 pt-0.5 text-ink";

export function Field({ label, hint, children }: { label: string; hint?: ReactNode; children: (id: string, hintId: string | undefined) => ReactNode }) {
  const id = useId();
  const hintId = hint ? `${id}-hint` : undefined;
  return (
    <div className="grid min-w-0 content-start gap-1">
      <label htmlFor={id} className="font-semibold">
        {label}
      </label>
      {children(id, hintId)}
      {hint && (
        <p id={hintId} className="text-sm text-soft">
          {hint}
        </p>
      )}
    </div>
  );
}

export function Input({ label, hint, className, ...rest }: InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: ReactNode }) {
  return (
    <Field label={label} hint={hint}>
      {(id, hintId) => <input id={id} aria-describedby={hintId} {...rest} className={cx(control, className)} />}
    </Field>
  );
}

export function TextArea({ label, hint, ...rest }: TextareaHTMLAttributes<HTMLTextAreaElement> & { label: string; hint?: ReactNode }) {
  return (
    <Field label={label} hint={hint}>
      {(id, hintId) => <textarea id={id} aria-describedby={hintId} rows={3} {...rest} className={cx(control, "py-2")} />}
    </Field>
  );
}

export function Select({ label, hint, options, ...rest }: SelectHTMLAttributes<HTMLSelectElement> & { label: string; hint?: ReactNode; options: [value: string, text: string][] }) {
  return (
    <Field label={label} hint={hint}>
      {(id, hintId) => (
        <select id={id} aria-describedby={hintId} {...rest} className={control}>
          {options.map(([value, text]) => (
            <option key={value} value={value}>
              {text}
            </option>
          ))}
        </select>
      )}
    </Field>
  );
}

export function Check({ label, hint, checked, onChange, disabled }: { label: string; hint?: ReactNode; checked: boolean; onChange: (on: boolean) => void; disabled?: boolean }) {
  const id = useId();
  return (
    <div className="flex items-start gap-3">
      <input id={id} type="checkbox" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} aria-describedby={hint ? `${id}-hint` : undefined} className="mt-0.5 size-5 shrink-0 accent-sign" />
      <div>
        <label htmlFor={id} className="font-semibold">
          {label}
        </label>
        {hint && (
          <p id={`${id}-hint`} className="text-sm text-soft">
            {hint}
          </p>
        )}
      </div>
    </div>
  );
}

const statusTone = { good: "text-good", warn: "text-warn", bad: "text-bad", idle: "text-soft" };
const statusShape = { good: "●", warn: "▲", bad: "■", idle: "○" };

/** Shape, colour and text say the same thing, so colour is never needed to understand it. */
export function Status({ tone, children }: { tone: keyof typeof statusTone; children: ReactNode }) {
  return (
    <span className={cx("inline-flex items-baseline gap-1.5 font-semibold", statusTone[tone])}>
      <span aria-hidden className="text-[0.7em]">
        {statusShape[tone]}
      </span>
      {children}
    </span>
  );
}

export function Panel({ title, actions, children, className }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={cx("min-w-0 rounded-lg border border-line bg-surface p-4 sm:p-5", className)}>
      {(title || actions) && (
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          {title && <h2>{title}</h2>}
          {actions}
        </div>
      )}
      {children}
    </section>
  );
}

export function Page({ title, intro, actions, children }: { title: string; intro?: ReactNode; actions?: ReactNode; children: ReactNode }) {
  useEffect(() => {
    document.title = `${title} – Motor Town Fleet`;
  }, [title]);
  return (
    <div className="mx-auto grid max-w-6xl grid-cols-[minmax(0,1fr)] gap-5 p-4 pb-24 sm:p-6 lg:pb-8">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div className="max-w-2xl">
          <h1>{title}</h1>
          {intro && <p className="mt-1 text-soft">{intro}</p>}
        </div>
        {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
      </header>
      {children}
    </div>
  );
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="rounded-lg border border-dashed border-soft/50 p-6">
      <h3>{title}</h3>
      {children && <div className="mt-1 grid max-w-prose justify-items-start gap-3 text-soft">{children}</div>}
    </div>
  );
}

export function Notice({ tone, children }: { tone: "info" | "warn" | "bad"; children: ReactNode }) {
  const style = { info: "bg-sign-soft", warn: "bg-warn-soft", bad: "bg-bad-soft" }[tone];
  return (
    <div role={tone === "bad" ? "alert" : undefined} className={cx("rounded-md px-4 py-3", style)}>
      {children}
    </div>
  );
}

/** One place for loading, error and data states of a query. */
export function Loaded<T>({ query, children }: { query: { data: T | undefined; error: unknown; isPending: boolean; refetch: () => unknown }; children: (data: T) => ReactNode }) {
  if (query.data !== undefined) return <>{children(query.data)}</>;
  if (query.error)
    return (
      <Notice tone="bad">
        <p>{errorText(query.error)}</p>
        <Button className="mt-2" onClick={() => void query.refetch()}>
          Try again
        </Button>
      </Notice>
    );
  return (
    <p role="status" className="py-6 text-soft">
      Loading…
    </p>
  );
}

export function Dialog({ title, open, onClose, children, wide }: { title: string; open: boolean; onClose: () => void; children: ReactNode; wide?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => {
    const d = ref.current;
    if (open && d && !d.open) d.showModal();
    if (!open && d?.open) d.close();
  }, [open]);
  return (
    <dialog ref={ref} aria-labelledby={id} onClose={onClose} onCancel={onClose} className={cx("m-auto max-h-[92dvh] w-[calc(100%-2rem)] overflow-auto rounded-xl bg-surface p-5 text-ink sm:p-6", wide ? "max-w-3xl" : "max-w-lg")}>
      {open && (
        <>
          <div className="mb-4 flex items-start justify-between gap-4">
            <h2 id={id}>{title}</h2>
            <button type="button" onClick={onClose} aria-label="Close" className="-mt-1 grid size-9 place-items-center rounded-md text-xl leading-none text-soft hover:bg-sunken">
              ×
            </button>
          </div>
          {children}
        </>
      )}
    </dialog>
  );
}

interface Toast {
  id: number;
  text: string;
  bad: boolean;
}
interface Feedback {
  say: (text: string) => void;
  fail: (error: unknown) => void;
  confirm: (question: { title: string; body: ReactNode; action: string }) => Promise<boolean>;
}
const FeedbackContext = createContext<Feedback | null>(null);

export function FeedbackProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const [question, setQuestion] = useState<{ title: string; body: ReactNode; action: string; done: (yes: boolean) => void } | null>(null);
  const next = useRef(0);
  const push = useCallback((text: string, bad: boolean) => {
    const id = ++next.current;
    setToasts((t) => [...t.slice(-2), { id, text, bad }]);
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), bad ? 9000 : 4000);
  }, []);
  const value = useMemo<Feedback>(
    () => ({
      say: (text) => push(text, false),
      fail: (error) => push(errorText(error), true),
      confirm: (q) => new Promise((done) => setQuestion({ ...q, done })),
    }),
    [push],
  );
  const answer = (yes: boolean) => {
    question?.done(yes);
    setQuestion(null);
  };
  return (
    <FeedbackContext value={value}>
      {children}
      <Dialog title={question?.title ?? ""} open={!!question} onClose={() => answer(false)}>
        <div className="max-w-prose">{question?.body}</div>
        <div className="mt-5 flex justify-end gap-2">
          <Button onClick={() => answer(false)}>Cancel</Button>
          <Button tone="danger" onClick={() => answer(true)}>
            {question?.action}
          </Button>
        </div>
      </Dialog>
      <div aria-live="polite" className="pointer-events-none fixed inset-x-4 bottom-20 z-[2000] grid justify-items-center gap-2 lg:bottom-6">
        {toasts.map((t) => (
          <div key={t.id} role={t.bad ? "alert" : "status"} className={cx("max-w-lg rounded-md px-4 py-2.5 font-semibold shadow-lg", t.bad ? "bg-bad text-surface" : "bg-ink text-surface")}>
            {t.text}
          </div>
        ))}
      </div>
    </FeedbackContext>
  );
}

export function useFeedback(): Feedback {
  const f = useContext(FeedbackContext);
  if (!f) throw new Error("FeedbackProvider is missing");
  return f;
}

export function Tabs<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: readonly (readonly [T, string])[]; onChange: (v: T) => void }) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-1">
      {options.map(([v, text]) => (
        <button key={v} type="button" aria-pressed={v === value} onClick={() => onChange(v)} className={cx("min-h-9 rounded-md px-3 pt-0.5 font-semibold", v === value ? "bg-sign text-sign-ink" : "bg-ground hover:bg-sunken")}>
          {text}
        </button>
      ))}
    </div>
  );
}

export function Copy({ text, label = "Copy" }: { text: string; label?: string }) {
  const { say, fail } = useFeedback();
  return (
    <Button
      onClick={() => {
        navigator.clipboard.writeText(text).then(
          () => say("Copied"),
          () => fail(new Error("The browser did not allow copying. Select the text and copy it yourself.")),
        );
      }}
    >
      {label}
    </Button>
  );
}

export function Table({ head, children, caption }: { head: ReactNode[]; children: ReactNode; caption: string }) {
  return (
    <div className="-mx-4 overflow-x-auto sm:mx-0">
      <table className="w-full min-w-max border-collapse text-left">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr className="border-b border-line text-sm text-soft">
            {head.map((h, i) => (
              <th key={i} scope="col" className="px-4 py-2 font-semibold sm:px-3">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="[&_td]:px-4 [&_td]:py-2.5 sm:[&_td]:px-3 [&_tr]:border-b [&_tr]:border-line/60 [&_tr:last-child]:border-0">{children}</tbody>
      </table>
    </div>
  );
}
