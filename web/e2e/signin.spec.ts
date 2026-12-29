import { readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { type Page, expect, test } from "@playwright/test";

test.describe.configure({ mode: "serial" });

const boss = { email: "boss@example.test", password: "the boss password" };

async function login(page: Page, who: { email: string; password: string }) {
  await page.goto("/");
  await page.getByLabel("E-mail").fill(who.email);
  await page.getByLabel("Password").fill(who.password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
}

test("a phone can get notifications", async ({ page, context }) => {
  // A real push service is not reachable here. The browser hands the message to the worker
  // of the website itself. Only in CI, because it could appear on the screen of a PC.
  test.skip(!process.env.CI);
  await context.grantPermissions(["notifications"]);
  await page.goto("/login");
  await page.evaluate(async () => {
    await navigator.serviceWorker.register("/sw.js");
    await navigator.serviceWorker.ready;
  });
  const devtools = await context.newCDPSession(page);
  const registration = new Promise<string>((done) => devtools.on("ServiceWorker.workerRegistrationUpdated", (e) => e.registrations[0] && done(e.registrations[0].registrationId)));
  await devtools.send("ServiceWorker.enable");
  await devtools.send("ServiceWorker.deliverPushMessage", { origin: new URL(page.url()).origin, registrationId: await registration, data: JSON.stringify({ title: "New job", body: "Coal, Coal Pit to Steel Mill", path: "/jobs", tag: "jobs" }) });
  await expect.poll(() => page.evaluate(async () => (await (await navigator.serviceWorker.ready).getNotifications()).map((n) => `${n.title}: ${n.body}`))).toEqual(["New job: Coal, Coal Pit to Steel Mill"]);
});

test("the setup link from the log creates the administrator with a profile", async ({ page, baseURL }) => {
  const log = readFileSync(join(tmpdir(), `fleet-e2e-${new URL(baseURL ?? "").port}.log`), "utf8");
  const code = /\/setup#(\w{20})/.exec(log)?.[1];
  expect(code).toBeTruthy();
  await page.goto("/");
  await page.getByRole("link", { name: "Set it up" }).click();
  await page.getByLabel("Setup code").fill("wrong");
  const fill = async (repeat: string) => {
    await page.getByLabel("Your name").fill("Boss");
    await page.getByLabel("E-mail").fill(boss.email);
    await page.getByLabel("Password", { exact: true }).fill(boss.password);
    await page.getByLabel("Repeat the password").fill(repeat);
    await page.getByRole("button", { name: "Create administrator" }).click();
  };
  await fill("something else");
  await expect(page.getByRole("alert")).toHaveText("The two passwords are different.");
  await fill(boss.password);
  await expect(page.getByRole("alert")).toContainText("The setup code is not valid.");

  await page.goto("about:blank");
  await page.goto(`/setup#${code}`);
  await fill(boss.password);
  await expect(page.getByRole("heading", { name: "Welcome, Boss" })).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByText("This server has no administrator yet.")).toHaveCount(0);
  await login(page, boss);
  await expect(page.getByRole("heading", { name: "Welcome, Boss" })).toBeVisible();
});

test("an administrator without a profile creates one on the normal login page", async ({ page, request }) => {
  const auth = await (await request.post("/api/collections/_superusers/auth-with-password", { data: { identity: boss.email, password: boss.password } })).json();
  const second = { email: "second@example.test", password: "the second password" };
  const made = await request.post("/api/collections/_superusers/records", { headers: { Authorization: auth.token }, data: { email: second.email, password: second.password, passwordConfirm: second.password } });
  expect(made.ok()).toBe(true);
  await login(page, second);
  await expect(page.getByRole("heading", { name: "Create your profile" })).toBeVisible();
  await page.getByLabel("Name").fill("Second");
  await page.getByRole("button", { name: "Create profile" }).click();
  await expect(page.getByRole("heading", { name: "Welcome, Second" })).toBeVisible();
  // The browser keeps the ordinary token only.
  const stored = await page.evaluate(() => JSON.stringify(localStorage));
  expect(stored).toContain("second@example.test");
  expect(stored).not.toContain("_superusers");
  await page.evaluate(() => localStorage.clear());
  await login(page, second);
  await expect(page.getByRole("heading", { name: "Welcome, Second" })).toBeVisible();
});

test("signing in with Discord returns to the page", async ({ page, context, request }) => {
  const problems: string[] = [];
  page.on("console", (m) => m.type() === "error" && problems.push(m.text()));
  // Discord itself is simulated: it "confirms" at once. The exchange of the code between the
  // servers is covered by the Go tests.
  await context.route("https://discord.com/**", (route) => {
    const asked = new URL(route.request().url()).searchParams;
    expect(asked.get("code_challenge")).toBeTruthy();
    expect(asked.get("redirect_uri")).toMatch(/\/api\/oauth2-redirect$/);
    return route.fulfill({ status: 302, headers: { location: `${asked.get("redirect_uri")}?code=from-discord&state=${asked.get("state")}` } });
  });
  await context.route("**/api/collections/users/auth-with-oauth2*", async (route) => {
    expect(route.request().postDataJSON()).toMatchObject({ provider: "discord", code: "from-discord" });
    const real = await request.post("/api/collections/users/auth-with-password", { data: { identity: boss.email, password: boss.password } });
    await route.fulfill({ json: await real.json() });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Continue with Discord" }).click();
  await expect(page.getByRole("heading", { name: "Welcome, Boss" })).toBeVisible();
  expect(problems).toEqual([]);
});

test("the profile page changes name and password", async ({ page }) => {
  await login(page, boss);
  await page.getByLabel("Organization name").fill("Boss Lines");
  await page.getByRole("button", { name: "Create organization" }).click();
  await page.getByRole("link", { name: "Boss", exact: true }).click();
  await expect(page.getByRole("button", { name: "Connect Discord" })).toBeVisible();
  await page.getByLabel("Name shown to other members").fill("Big Boss");
  await page.getByRole("button", { name: "Save name" }).click();
  await expect(page.getByRole("link", { name: "Big Boss" })).toBeVisible();
  await page.getByLabel("Current password").fill(boss.password);
  await page.getByLabel("New password", { exact: true }).fill("a newer password");
  await page.getByLabel("Repeat the new password").fill("a newer password");
  await page.getByRole("button", { name: "Change password" }).click();
  await expect(page.getByText("Password changed.")).toBeVisible();
  await page.reload(); // still signed in on this device
  await expect(page.getByRole("heading", { name: "My profile" })).toBeVisible();
});
