import { type FormEvent, useState } from "react";
import { cx } from "../../components/ui";

export const cbChannels = 40;
const longest = 120;

export interface CbMessage {
  id: string;
  channel: number;
  from: string;
  own: boolean;
  /** As it was heard: words that were lost in the noise are "…". */
  text: string;
  /** From 1 to 9, and null for an own message. */
  signal: number | null;
  at: string;
}
export interface Cb {
  on: boolean;
  channel: number;
  set: (next: { on?: boolean; channel?: number }) => void;
  /** The oldest first. undefined while they are loading. */
  messages: CbMessage[] | undefined;
  /** Says how many drivers were in range. */
  talk: (channel: number, text: string) => Promise<{ inRange: number }>;
  problem?: string | undefined;
}

/** What truckers say, for one tap while driving. */
const phrases: [string, string][] = [
  ["10-4", "Understood"],
  ["What's your 10-20?", "Where are you?"],
  ["Breaker, anybody out there?", "Calling everybody"],
  ["Bear ahead, slow down", "Police"],
  ["Wait for me", "I fall behind"],
  ["10-33, I need help", "Emergency"],
  ["10-7, taking a break", "Not available"],
  ["Keep the shiny side up", "Have a good trip"],
];

/** Shows lost words as noise. */
export function Heard({ text }: { text: string }) {
  return <>{text.split("…").map((part, i) => <span key={i}>{i > 0 && <span className="text-[#7d8d99] italic"><span aria-hidden>krrsh</span><span className="sr-only">lost in the noise</span></span>}{part}</span>)}</>;
}

const clock = (at: string) => new Date(at).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

/** A CB radio: a channel, a signal, and short messages that only drivers in range hear. */
export function CbRadio({ cb, driving }: { cb: Cb; driving: boolean }) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<{ text: string; bad?: boolean } | null>(null);
  const list = cb.on ? (cb.messages ?? []).filter((m) => m.channel === cb.channel).reverse() : [];
  const signal = list.find((m) => !m.own)?.signal ?? null;
  const tune = (by: number) => cb.set({ channel: ((cb.channel - 1 + by + cbChannels) % cbChannels) + 1 });
  const talk = async (message: string) => {
    if (busy || !message.trim()) return false;
    setBusy(true);
    try {
      const { inRange } = await cb.talk(cb.channel, message.trim());
      setNote({ text: inRange ? `${inRange === 1 ? "One driver is" : `${inRange} drivers are`} in range.` : "Nobody is in range." });
      return true;
    } catch (e) {
      setNote({ text: e instanceof Error ? e.message : "The message was not sent.", bad: true });
      return false;
    } finally {
      setBusy(false);
    }
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void talk(text).then((sent) => sent && setText(""));
  };
  const closed = !cb.on || busy || !driving;
  const knob = "grid size-[max(44px,9vmin)] place-items-center rounded-full border-2 border-[#3b4a57] bg-[#22303c] text-[5vmin] leading-none font-bold disabled:opacity-40";
  return (
    <section aria-label="CB radio" className="grid gap-[1.5vmin] rounded-lg border-2 border-[#33424f] bg-[#111a22] p-[2vmin]">
      <div className="flex flex-wrap items-center gap-[2.5vmin]">
        <button type="button" className={knob} aria-label="Channel down" disabled={!cb.on} onClick={() => tune(-1)}>−</button>
        <p className="rounded bg-[#1a0503] px-[2vmin] pt-[0.8vmin] text-center leading-none tabular-nums" aria-label={cb.on ? `Channel ${cb.channel}` : "Radio off"}>
          <span aria-hidden className={cx("block text-[11vmin] font-extrabold", cb.on ? "text-[#ff5a4d]" : "text-[#3d1512]")}>{cb.on ? String(cb.channel).padStart(2, "0") : "88"}</span>
          <span aria-hidden className="block pb-[0.8vmin] text-[2.2vmin] text-[#b8675f]">Channel</span>
        </p>
        <button type="button" className={knob} aria-label="Channel up" disabled={!cb.on} onClick={() => tune(1)}>+</button>
        <div className="min-w-[18vmin] flex-1" role="img" aria-label={signal === null ? "No signal" : `Signal ${signal} of 9`}>
          <span aria-hidden className="flex gap-[0.5vmin]">
            {Array.from({ length: 9 }, (_, i) => <span key={i} className={cx("h-[3vmin] flex-1 rounded-sm", i < (signal ?? 0) ? (signal !== null && signal < 4 ? "bg-[#ffb81c]" : "bg-[#58c281]") : "bg-[#22303c]")} />)}
          </span>
          <span aria-hidden className="text-[2.4vmin] text-[#a5b3bd]">Signal {signal ?? "–"}</span>
        </div>
        <button type="button" aria-pressed={cb.on} onClick={() => cb.set({ on: !cb.on })} className={cx("min-h-12 rounded-md border border-[#33424f] px-4 text-[max(14px,3vmin)]", cb.on && "bg-[#eef2f0] font-bold text-[#17232d]")}>{cb.on ? "Radio on" : "Radio off"}</button>
      </div>
      {cb.problem ? <p role="alert" className="text-[max(14px,3vmin)] text-[#ff8d83]">{cb.problem}</p> : !driving && <p className="text-[max(14px,3vmin)] text-[#a5b3bd]">The CB works while you drive and share your position.</p>}
      <ul aria-label="Heard on this channel" className="grid max-h-[26vmin] content-start gap-[0.8vmin] overflow-y-auto text-[max(15px,3.6vmin)] leading-snug">
        {list.slice(0, 20).map((m) => (
          <li key={m.id} className={cx("break-words", m.own && "text-[#a5b3bd]")}>
            <span className="mr-[1.5vmin] text-[max(12px,2.6vmin)] text-[#a5b3bd]">{clock(m.at)}</span>
            <strong>{m.own ? "You" : m.from}:</strong> <Heard text={m.text} />
          </li>
        ))}
        {!list.length && <li className="text-[#a5b3bd]">{cb.on ? "Nothing heard on this channel." : "Turn the radio on to hear others."}</li>}
      </ul>
      <div role="group" aria-label="Quick messages" className="grid grid-cols-2 gap-[1vmin] landscape:grid-cols-4">
        {phrases.map(([phrase, meaning]) => (
          <button key={phrase} type="button" disabled={closed} onClick={() => void talk(phrase)} className="min-h-12 rounded-md bg-[#22303c] px-[1.5vmin] py-[0.6vmin] text-left leading-tight hover:bg-[#2c3d4b] disabled:opacity-40">
            <span className="block text-[max(14px,2.8vmin)] font-bold">{phrase}</span>
            <span className="block text-[max(12px,2.3vmin)] text-[#a5b3bd]">{meaning}</span>
          </button>
        ))}
      </div>
      <form onSubmit={submit} className="flex gap-[1.5vmin]">
        <input aria-label="Message" placeholder="Say something" maxLength={longest} disabled={!cb.on || !driving} value={text} onChange={(e) => setText(e.target.value)} className="min-h-12 min-w-0 flex-1 rounded-md border border-[#33424f] bg-[#16202a] px-4 text-[max(16px,3.2vmin)] disabled:opacity-40" />
        <button type="submit" disabled={closed || !text.trim()} className="min-h-12 rounded-md bg-[#ffb81c] px-[4vmin] text-[max(16px,3.2vmin)] font-bold text-[#1f1500] disabled:opacity-40">Send</button>
      </form>
      <p role="status" aria-label="Transmission" className={cx("min-h-[1.4em] text-[max(13px,2.6vmin)]", note?.bad ? "text-[#ff8d83]" : "text-[#a5b3bd]")}>{note?.text ?? "Drivers further away hear you with more noise, and beyond a few kilometres not at all."}</p>
    </section>
  );
}
