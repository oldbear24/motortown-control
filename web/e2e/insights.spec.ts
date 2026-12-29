import { type APIRequestContext, type Page, expect, test } from "@playwright/test";
import { world } from "./zip";

// Goals, badges, profit, laps, problem places and the voice, with drives that are sent
// directly to the server. All places are fictional.
test.describe.configure({ mode: "serial", timeout: 120_000 });

const api = "/api/fleet/v1";
let page: Page;
let company = "";
const problems: string[] = [];

interface Person {
  token: string;
  agent: string;
  sessions: number;
}
type Sample = Record<string, unknown> & { speedKmh: number; position: { x: number; y: number; z: number } };

async function post<T>(request: APIRequestContext, path: string, token: string, data: unknown): Promise<T> {
  const r = await request.post(path, { headers: token ? { Authorization: `Bearer ${token}` } : {}, data });
  if (!r.ok()) throw new Error(`${path}: ${r.status()} ${await r.text()}`);
  return (r.status() === 204 ? undefined : await r.json()) as T;
}
async function pair(request: APIRequestContext, token: string, name: string): Promise<Person> {
  const { code } = await post<{ code: string }>(request, `${api}/pairing/codes`, token, { company });
  const agent = await post<{ token: string }>(request, `${api}/agents/pair`, "", { code, name, platform: "test", version: "1" });
  return { token, agent: agent.token, sessions: 0 };
}
/** One sample a second, ending some seconds ago. */
async function send(request: APIRequestContext, who: Person, samples: Sample[], agoS: number, ended = true): Promise<void> {
  who.sessions++;
  const end = Date.now() - agoS * 1000;
  const all = samples.map((s, i) => ({ sequence: i + 1, capturedAt: new Date(end - (samples.length - 1 - i) * 1000).toISOString(), source: "native_udp", isDriving: true, paused: false, ignition: true, vehicleRef: { key: "Test_Truck", name: "Test Truck", gameId: "4" }, headingDeg: 0, ...s }));
  for (let i = 0; i < all.length; i += 200) {
    const last = i + 200 >= all.length;
    const r = await post<{ rejected: number }>(request, `${api}/agents/telemetry`, who.agent, { schemaVersion: 3, batchId: `batch-${who.sessions}-${i}-${agoS}`, agentSessionId: `session-${String(who.sessions).padStart(4, "0")}`, sessionOrdinal: who.sessions, sentAt: new Date().toISOString(), sessionEnded: ended && last, samples: all.slice(i, i + 200) });
    expect(r.rejected).toBe(0);
  }
}

/** Fills up, loads at the mine, drives 2 km along X with a toll and too fast, and is paid. */
function haul(kmh: number, pay: number): Sample[] {
  const out: Sample[] = [];
  const add = (x: number, speedKmh: number, kg: number, money: number, fuelL: number, more = {}) => out.push({ position: { x, y: 49_800, z: 0 }, speedKmh, cargoWeightKg: kg, trailerCount: 0, moneyBalance: money, fuelL, speedLimitKmh: 60, coolantTempC: 85, ...more });
  for (let i = 0; i < 10; i++) add(50_300, 0, 0, i < 4 ? 20_000 : 19_100, i < 4 ? 100 : 160);
  for (let i = 0; i < 6; i++) add(50_300, 0, 2000 * i, 19_100, 160);
  for (let m = 0; m < 2000; m += kmh / 3.6) add(50_300 + m, kmh, 10_000, m > 900 ? 19_000 : 19_100, 160, m > 1000 && m < 1300 ? { coolantTempC: 104 } : {});
  for (let i = 0; i < 8; i++) add(52_300, 0, Math.max(0, 10_000 - 2500 * i), i > 4 ? 19_000 + pay : 19_000, 160);
  for (let i = 1; i < 12; i++) add(52_300 + 20 * i, 72, 0, 19_000 + pay, 160);
  return out;
}

/** Rounds of 1 km on a circle, measured by the timer of the game. */
function laps(...speeds: number[]): Sample[] {
  const out: Sample[] = [];
  let [lap, into, m, last] = [1, 0, 0, undefined as number | undefined];
  const add = (v: number) => {
    const a = (m / 1000) * 2 * Math.PI;
    out.push({ position: { x: 49_000 + 159 * Math.cos(a), y: 51_500 + 159 * Math.sin(a), z: 0 }, speedKmh: v * 3.6, race: { kind: "event", lap, laps: speeds.length, elapsedS: out.length, lapS: into, ...(last !== undefined && { lastLapS: last }) } });
  };
  while (lap <= speeds.length) {
    const v = speeds[lap - 1] as number;
    add(v);
    [into, m] = [into + 1, m + v];
    if (m >= 1000) {
      const over = (m - 1000) / v;
      [last, m, into, lap] = [Math.round((into - over) * 1000) / 1000, m - 1000, over, lap + 1];
    }
  }
  add(speeds.at(-1) as number);
  return out;
}

let olga: Person;
let petr: Person;

test.beforeAll(async ({ browser, request }) => {
  const context = await browser.newContext({ viewport: { width: 1360, height: 860 } });
  page = await context.newPage();
  page.on("pageerror", (e) => problems.push(e.message));
  page.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && problems.push(m.text()));
  // The browser must not make a sound: the sentences are written down instead.
  await page.addInitScript(() => {
    const spoken: string[] = [];
    Object.assign(window, { spoken });
    Object.defineProperty(window, "speechSynthesis", { value: { speak: (u: { text: string }) => spoken.push(u.text), cancel: () => undefined, getVoices: () => [] } });
    Object.defineProperty(window, "SpeechSynthesisUtterance", { value: class { constructor(readonly text: string) {} } });
  });
  const login = await post<{ token: string }>(request, "/api/collections/users/auth-with-password", "", { identity: "owner@example.test", password: "owner test password" });
  company = (await post<{ id: string }>(request, `${api}/companies`, login.token, { name: "Insight Haulage", timezone: "Europe/Prague", currencyLabel: "coins" })).id;
  await page.goto("/");
  await page.evaluate((id) => localStorage.setItem("fleet.company", id), company);
  await page.getByLabel("E-mail").fill("owner@example.test");
  await page.getByLabel("Password").fill("owner test password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Insight Haulage" })).toBeVisible();
  await page.goto("/agents");
  await page.getByLabel("World file").setInputFiles({ name: "world.zip", mimeType: "application/zip", buffer: world(await page.screenshot()) });
  await expect(page.getByText("Test Island imported")).toBeVisible();

  olga = await pair(request, login.token, "Olga PC");
  const inv = await post<{ token: string }>(request, `${api}/invitations`, login.token, { company, role: "viewer", maxUses: 1 });
  await post(request, `${api}/invitations/accept`, "", { token: inv.token, shareLocation: true, account: { email: "petr.insight@example.test", name: "Petr", password: "a password for tests" } });
  const friend = await post<{ token: string }>(request, "/api/collections/users/auth-with-password", "", { identity: "petr.insight@example.test", password: "a password for tests" });
  petr = await pair(request, friend.token, "Petr PC");
});

test("a goal is set, and the drives of everybody add to it", async ({ request }) => {
  await page.getByRole("link", { name: "Goals" }).click();
  await expect(page.getByText("No goals yet")).toBeVisible();
  await page.getByRole("button", { name: "Add goal" }).click();
  const dialog = page.getByRole("dialog", { name: "Add goal" });
  await dialog.getByLabel("Target in tonnes").fill("30");
  await dialog.getByRole("button", { name: "Add goal" }).click();
  await expect(page.getByRole("heading", { name: "30 t delivered" })).toBeVisible();
  await expect(page.getByRole("heading", { name: /Haulier not earned yet/ })).toBeVisible();

  await post(request, `${api}/challenges`, olga.token, { company, name: "Mine road", start: { x: 50_500, y: 49_800 }, end: { x: 52_000, y: 49_800 } });
  await send(request, olga, haul(72, 5000), 2400);
  await send(request, petr, haul(90, 4000), 2100);
  await send(request, olga, haul(80, 6000), 1800);
  await send(request, olga, laps(24, 26), 1200);
  await send(request, petr, laps(25, 27.5), 900);
  await expect(page.getByText(/Reached$/)).toBeVisible({ timeout: 90_000 });
  await expect(page.getByText("Olga Owner 20 t, Petr 10 t")).toBeVisible();
  await expect(page.getByRole("heading", { name: /Haulier level 1 of 4/ })).toBeVisible({ timeout: 70_000 });
  await page.getByLabel("Badges of").selectOption({ label: "Petr" });
  await expect(page.getByRole("heading", { name: /Racer level 1 of 3/ })).toBeVisible();
});

test("the overview tells about the goal and the badge", async () => {
  await page.goto("/");
  await expect(page.getByText("Goal reached: 30 t delivered this week.")).toBeVisible({ timeout: 70_000 });
  await expect(page.getByText(/New badge: .*Haulier \(deliver 10 t\)/)).toBeVisible();
});

test("analytics show the profit of a vehicle and the price of fuel", async () => {
  await page.goto("/analytics");
  const profit = page.getByRole("table", { name: "Profit by vehicle" }).getByRole("row", { name: /Test Truck/ });
  await expect(profit).toContainText("15,000 coins"); // three deliveries
  await expect(profit).toContainText("2,700 coins"); // three fillings
  await expect(profit).toContainText("300 coins"); // three tolls
  await expect(profit).toContainText("12,000 coins");
  await expect(page.getByRole("table", { name: "Fuel prices" }).getByRole("row", { name: /Harbour fuel/ })).toContainText("15.00 coins per L");
  await page.locator("summary", { hasText: "Latest changes of the balance" }).click();
  await expect(page.getByRole("table", { name: "Latest changes of the balance" }).getByRole("row", { name: /Toll or fine/ })).toHaveCount(3);
});

test("laps are compared, and the track gets a name", async () => {
  await page.getByRole("link", { name: "Races" }).click();
  await expect(page.getByRole("heading", { name: "Laps: Track near Newport" })).toBeVisible();
  const table = page.getByRole("table", { name: "Laps" });
  await expect(table.getByRole("row")).toHaveCount(5);
  await expect(table.getByRole("row").nth(1)).toContainText("Petr");
  await expect(page.locator("p", { hasText: /^Olga Owner: 0:38/ })).toContainText("slower than Petr: 0:36.");
  await expect(page.locator(".leaflet-trail-pane path")).toHaveCount(16);
  await page.locator("summary", { hasText: "Every part of the lap" }).click();
  await expect(page.getByRole("table", { name: "Every part of the lap" }).getByRole("row", { name: /lost/ }).first()).toBeVisible();
  await page.getByRole("button", { name: "Rename track" }).click();
  await page.getByRole("dialog").getByLabel("Name").fill("Oval");
  await page.getByRole("button", { name: "Save name" }).click();
  await expect(page.getByRole("heading", { name: "Laps: Oval" })).toBeVisible();
  await page.getByRole("link", { name: "Challenges" }).click();
  await page.locator("summary", { hasText: "Compare two drivers" }).click();
  await expect(page.getByText(/faster than|slower than/)).toBeVisible();
});

test("the map shows problem places", async () => {
  await page.goto("/map");
  await page.locator("summary", { hasText: "Problem places" }).click();
  await page.getByLabel("Show", { exact: true }).selectOption({ label: "Hot engine" });
  const list = page.getByRole("button", { name: /^Near Newport/ });
  await expect(list.first()).toBeVisible();
  const circles = page.locator(".leaflet-trail-pane path");
  expect(await circles.count()).toBeGreaterThan(3);
  await list.first().click();
  await circles.last().click();
  await expect(page.locator(".leaflet-popup")).toContainText(/on [23] trips/);
  await page.getByLabel("Driver", { exact: true }).selectOption({ label: "Petr" });
  await expect(page.locator(".leaflet-trail-pane path").first()).toBeVisible();
  await page.getByLabel("Show", { exact: true }).selectOption({ label: "Sharp turns" });
  await expect(page.getByText("Nothing in this period.")).toBeVisible();
});

test("the second screen knows the arrival and speaks when it is asked to", async ({ request }) => {
  const { ids } = await post<{ ids: string[] }>(request, `${api}/orders`, olga.token, { company, orders: [{ cargoName: "Ore", from: { name: "Far Ramp", x: 52_250, y: 49_800 }, to: { name: "Mill", x: 50_300, y: 49_800 } }] });
  await post(request, `${api}/orders/${ids[0]}/take`, olga.token, undefined);
  // She drives on the known road at the moment.
  const now = haul(72, 0).slice(16, 60);
  await send(request, olga, now, 0, false);
  await page.goto("/cockpit");
  const sign = page.getByRole("status", { name: "Navigation" });
  await expect(sign).toContainText("Load at Far Ramp");
  await expect(sign).toContainText(/min, arrival about \d\d:\d\d|less than a minute, arrival/i);
  const spoken = () => page.evaluate(() => (window as unknown as { spoken: string[] }).spoken);
  expect(await spoken()).toEqual([]);
  await page.getByRole("button", { name: "Voice off" }).click();
  await expect.poll(spoken).toContainEqual(expect.stringMatching(/^Load at Far Ramp\. [\d.]+ (kilometres?|metres), about /));
  expect(await spoken()).toContain("Voice directions are on.");
  await page.reload();
  await expect(page.getByRole("button", { name: "Turn voice on again" })).toBeVisible();
  expect(problems).toEqual([]);
});
