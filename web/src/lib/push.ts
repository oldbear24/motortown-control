import { call } from "./api";

export const pushKinds = [
  ["jobs", "Jobs", "A new job, or one that you planned is done."],
  ["friends", "Friends", "A member starts to drive."],
  ["records", "Challenges", "Somebody beat your best time."],
  ["goals", "Goals and badges", "A goal is reached, or you earned a badge."],
  ["warnings", "Warnings", "Your own vehicle and the connection of your PC."],
] as const;
export type PushKind = (typeof pushKinds)[number][0];
const kindsKey = "fleet.push";

export const pushSupported = () => "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
/** On an iPhone, only a website on the home screen may send notifications. */
export const needsHomeScreen = () => /iPhone|iPad/.test(navigator.userAgent) && !window.matchMedia("(display-mode: standalone)").matches;

export function chosenKinds(): PushKind[] {
  try {
    const stored = JSON.parse(localStorage.getItem(kindsKey) ?? "null") as unknown;
    if (Array.isArray(stored)) return pushKinds.map(([k]) => k).filter((k) => stored.includes(k));
  } catch {
    // The stored choice is damaged, so the default is used.
  }
  return ["jobs", "friends", "records", "goals"];
}

async function subscription(): Promise<PushSubscription | null> {
  if (!pushSupported()) return null;
  const worker = await navigator.serviceWorker.getRegistration("/sw.js");
  return (await worker?.pushManager.getSubscription()) ?? null;
}
export const pushActive = async () => !!(await subscription());

const bytes = (text: string) => Uint8Array.from(atob(text.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));

/** Turns notifications on, or changes what this device gets. */
export async function enablePush(kinds: PushKind[]): Promise<void> {
  if ((await Notification.requestPermission()) !== "granted") throw new Error("Your browser blocks notifications from this website. Allow them in the settings of the browser.");
  const { publicKey } = await call<{ publicKey: string }>("GET", "/push");
  await navigator.serviceWorker.register("/sw.js");
  const worker = await navigator.serviceWorker.ready;
  let s = await worker.pushManager.getSubscription();
  // After a change of the server's key, the old subscription is worthless.
  const old = s?.options.applicationServerKey;
  if (s && old && btoa(String.fromCharCode(...new Uint8Array(old))) !== btoa(String.fromCharCode(...bytes(publicKey)))) {
    await s.unsubscribe();
    s = null;
  }
  s ??= await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(publicKey) });
  const { endpoint, keys } = s.toJSON();
  await call("POST", "/push/subscribe", { endpoint, p256dh: keys?.p256dh, auth: keys?.auth, kinds });
  localStorage.setItem(kindsKey, JSON.stringify(kinds));
}

export async function disablePush(): Promise<void> {
  const s = await subscription();
  if (!s) return;
  await call("POST", "/push/unsubscribe", { endpoint: s.endpoint }).finally(() => s.unsubscribe());
}

export async function testPush(): Promise<void> {
  const s = await subscription();
  if (!s) throw new Error("Turn notifications on first.");
  await call("POST", "/push/test", { endpoint: s.endpoint });
}
