import { type Progress, type Target, type Way, angle, follow } from "./guide";

/**
 * What the second screen says while driving. The Windows app speaks by the same rules, and
 * both are tested with the same drives (internal/agent/voice/testdata/drives.json).
 */
export interface Moment {
  /** Seconds of any clock. */
  t: number;
  target: Target | null;
  /** undefined while the way is being looked for, null when there is no such place. */
  way: Way | null | undefined;
  x: number;
  y: number;
  headingDeg: number | null;
  speedKmh: number;
}

const offWayM = 60;
const thereM = 120;
const awayM = 500;
const thenM = 150;
const followM = 2000;
const wrongDeg = 130;
const wrongAfter = 3;
const wrongAgain = 30;
const repeatS = 90;
const leastKmh = 5;

export function spokenMetres(m: number): string {
  if (m >= 9950) return `${Math.round(m / 1000)} kilometres`;
  if (m >= 950) {
    const km = Math.round(m / 100) / 10;
    return km === 1 ? "1 kilometre" : `${km} kilometres`;
  }
  if (m >= 100) return `${Math.round(m / 50) * 50} metres`;
  return `${Math.max(10, Math.round(m / 10) * 10)} metres`;
}

export function spokenMinutes(s: number): string {
  const m = Math.round(s / 60);
  if (m <= 1) return "about a minute";
  if (m < 60) return `about ${m} minutes`;
  return `about ${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} minutes` : ""}`;
}

const words = { left: "turn left", right: "turn right", back: "turn around" };
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const clean = (s: string) => s.trim().split(/\s+/).join(" ");
const idOf = (t: { x: number; y: number }) => `${Math.round(t.x / 10)},${Math.round(t.y / 10)}`;

/** Remembers what has been said, and returns what has to be said now: usually nothing. */
export class Announcer {
  private target = "";
  private arrived = false;
  private turns = new Map<string, { ahead: number; now: number }>();
  private last = "";
  private passed = false;
  private wrong = 0;
  private since = 0;
  private turned = false;

  private reset(target: string): void {
    this.target = target;
    this.arrived = this.passed = this.turned = false;
    this.turns = new Map();
    this.last = "";
    this.wrong = this.since = 0;
  }

  next(s: Moment): string[] {
    if (!s.target) {
      this.reset("");
      return [];
    }
    if (s.way === undefined) return [];
    const fresh = this.target !== s.target.key;
    if (fresh) this.reset(s.target.key);
    const { way } = s;
    if (!way) return fresh ? [s.target.nearest === "charger" ? "No charger is known." : "No fuel station is known."] : [];
    const out: string[] = [];
    const name = clean(way.name || s.target.to?.label || "");
    const p = follow(way, s);
    const straight = Math.hypot(way.x - s.x, way.y - s.y);
    const there = p.leftM < thereM && straight < thereM;
    if (fresh && !there) {
      const time = way.seconds != null && way.lengthM > 0 ? `, ${spokenMinutes((way.seconds * p.leftM) / way.lengthM)}.` : ".";
      out.push(`${s.target.what} ${name}. ${spokenMetres(p.leftM)}${way.road ? time : " in a straight line. No road is known there."}`);
    }
    if (there) {
      if (!this.arrived) out.push(`You have arrived at ${name}.`);
      this.arrived = true;
      return out;
    }
    if (straight > awayM) this.arrived = false;
    if (!way.road || p.offM > offWayM || this.arrived) return out;

    if (s.headingDeg !== null && s.speedKmh >= leastKmh && Math.abs(angle(s.headingDeg, p.directionDeg)) > wrongDeg) {
      if (!this.turned) {
        this.turned = true;
        this.since = s.t;
      }
      if (s.t - this.since >= wrongAfter && (this.wrong === 0 || s.t - this.wrong >= wrongAgain)) {
        this.wrong = s.t;
        out.push("Turn around when you can.");
      }
      return out;
    }
    this.turned = false;
    this.turn(s, p, out);
    return out;
  }

  private turn(s: Moment, p: Progress, out: string[]): void {
    if (this.passed && (!p.next || idOf(p.next) !== this.last)) {
      this.passed = false;
      const free = p.next?.inM ?? p.leftM;
      if (free >= followM) out.push(`Follow the road for ${spokenMetres(free)}.`);
    }
    if (!p.next) return;
    const then = p.then && p.then.inM - p.next.inM <= thenM ? `, then ${words[p.then.to]}` : "";
    const v = s.speedKmh / 3.6;
    const key = idOf(p.next);
    const near = Math.min(Math.max(v * 4, 30), 120);
    const ahead = Math.min(Math.max(v * 15, 150), 500);
    const was = this.turns.get(key) ?? { ahead: 0, now: 0 };
    const recent = (t: number) => t !== 0 && s.t - t < repeatS;
    if (p.next.inM <= near && !recent(was.now)) {
      out.push(`${capital(words[p.next.to])}${then}.`);
      was.now = was.ahead = s.t;
      this.last = key;
      this.passed = true;
    } else if (p.next.inM > near * 1.5 && p.next.inM <= ahead && !recent(was.ahead)) {
      out.push(`In ${spokenMetres(p.next.inM)}, ${words[p.next.to]}${then}.`);
      was.ahead = s.t;
      if (then && p.then) this.turns.set(idOf(p.then), { ahead: s.t, now: this.turns.get(idOf(p.then))?.now ?? 0 });
    }
    this.turns.set(key, was);
  }
}

/**
 * How a message on the CB radio is read aloud. Words that were lost in the noise become a
 * pause. It is empty when nothing could be understood.
 */
export function spokenRadio(from: string, text: string): string {
  if (!text.replace(/[…\s]/g, "")) return "";
  return `${clean(from)} on the CB: ${clean(text).replace(/\b10-(\d)/g, "ten $1")}`;
}

export const canSpeak = () => "speechSynthesis" in window && "SpeechSynthesisUtterance" in window;

/** Reads a sentence aloud with an English voice, if this device has one. */
export function speak(text: string): void {
  if (!canSpeak()) return;
  const said = new SpeechSynthesisUtterance(text);
  const english = speechSynthesis.getVoices().filter((v) => v.lang.toLowerCase().startsWith("en"));
  const voice = english.find((v) => v.default) ?? english.find((v) => v.localService) ?? english[0];
  said.lang = voice?.lang ?? "en-GB";
  if (voice) said.voice = voice;
  speechSynthesis.speak(said);
}

/** The noise and the tone of a radio, before somebody speaks and after the own message. */
export function squelch(): void {
  if (!("AudioContext" in window)) return;
  const audio = new AudioContext();
  const start = audio.currentTime;
  const noise = audio.createBufferSource();
  const hiss = audio.createBuffer(1, audio.sampleRate * 0.16, audio.sampleRate);
  const data = hiss.getChannelData(0);
  for (let i = 0; i < data.length; i++) data[i] = Math.random() * 2 - 1;
  noise.buffer = hiss;
  const tone = audio.createOscillator();
  tone.frequency.value = 1050;
  for (const [source, volume, from, to] of [[noise, 0.05, 0, 0.16], [tone, 0.06, 0.16, 0.28]] as const) {
    const gain = audio.createGain();
    gain.gain.value = volume;
    source.connect(gain).connect(audio.destination);
    source.start(start + from);
    source.stop(start + to);
  }
  tone.onended = () => void audio.close();
}

const pauseMs = 15 * 60_000;
/** New warnings, each kind once in 15 minutes, because a value moves around its limit. */
export function freshWarnings(told: Map<string, number>, now: number, list: { kind: string; message: string }[]): string[] {
  const out: string[] = [];
  for (const w of list) {
    if (now - (told.get(w.kind) ?? Number.NEGATIVE_INFINITY) <= pauseMs) continue;
    told.set(w.kind, now);
    out.push(w.message);
  }
  return out;
}
