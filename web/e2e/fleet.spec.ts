import { type Browser, type BrowserContext, type Page, expect, test } from "@playwright/test";
import { TestAgent } from "./agent";

test.describe.configure({ mode: "serial" });

const agents = { olga: new TestAgent(), petr: new TestAgent() };
let olga: Page;
let petr: Page;
let invite = "";
const problems: string[] = [];
const contexts: BrowserContext[] = [];

async function person(browser: Browser, name: string): Promise<Page> {
  const context = await browser.newContext();
  contexts.push(context);
  const page = await context.newPage();
  // Any script error or CSP violation fails the run.
  page.on("pageerror", (e) => problems.push(`${name}: ${e.message}`));
  page.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && problems.push(`${name}: ${m.text()}`));
  return page;
}

async function connect(page: Page, agent: TestAgent, pc: string, vehicle: number): Promise<void> {
  await page.goto("/agents");
  await page.getByRole("button", { name: "Connect my PC" }).click();
  await page.getByText("Use a pairing code instead").click();
  await page.getByRole("button", { name: "Create pairing code" }).click();
  const code = await page.getByTestId("pairing-code").innerText();
  agent.pair(new URL(page.url()).origin, pc, code);
  await expect(page.getByText(`${pc} is connected`)).toBeVisible();
  agent.start(vehicle);
  await expect(page.getByText("Everything works. Your vehicle is on the map.")).toBeVisible();
  await page.getByRole("button", { name: "Close" }).click();
}

test.beforeAll(async ({ browser }) => {
  olga = await person(browser, "Olga");
  petr = await person(browser, "Petr");
});
test.afterAll(async () => {
  await Promise.all([agents.olga.dispose(), agents.petr.dispose()]);
  await Promise.all(contexts.map((c) => c.close()));
});

test("a user signs in and creates an organization", async () => {
  await olga.goto("/");
  await olga.getByLabel("E-mail").fill("owner@example.test");
  await olga.getByLabel("Password").fill("wrong password");
  await olga.getByRole("button", { name: "Sign in" }).click();
  await expect(olga.getByRole("alert")).toHaveText("The e-mail address or password is wrong.");
  await expect(olga.getByText("This server has no administrator yet.")).toBeVisible();
  await olga.getByLabel("Password").fill("owner test password");
  await olga.getByRole("button", { name: "Sign in" }).click();
  await olga.getByRole("button", { name: "Sign out" }).waitFor();
  await olga.goto("/welcome"); // she may have an organization from another test already
  await olga.getByLabel("Organization name").fill("Lomnice Transport");
  await olga.getByLabel("Make it a demo").check();
  await olga.getByRole("button", { name: "Create organization" }).click();
  await expect(olga.getByText("all vehicles and positions are simulated")).toBeVisible();
  await expect(olga.getByRole("application")).toBeVisible();
});

test("she connects her PC and sees herself on the map without reloading", async () => {
  await connect(olga, agents.olga, "Olga PC", 0);
  await olga.getByRole("link", { name: "Map", exact: true }).first().click();
  const marker = olga.locator(".vehicle-marker", { hasText: "Olga Owner" });
  await expect(marker).toContainText("km/h");
  const before = await marker.evaluate((e) => e.style.transform);
  await expect.poll(() => marker.evaluate((e) => e.style.transform)).not.toBe(before);
});

test("she invites a friend, who registers and sees her on the map", async () => {
  await olga.goto("/organization");
  await olga.getByRole("button", { name: "Invite people" }).click();
  await olga.getByRole("button", { name: "Create link" }).click();
  invite = await olga.getByTestId("invite-link").innerText();
  await olga.getByRole("button", { name: "Done" }).click();

  await petr.goto(invite);
  await expect(petr.getByText("Olga Owner invites you to Lomnice Transport as driver")).toBeVisible();
  await petr.getByLabel("Your name").fill("Petr Friend");
  await petr.getByLabel("E-mail").fill("petr@example.test");
  await petr.getByLabel("Password").fill("petr test password");
  await expect(petr.getByLabel("Show my position on the shared map")).toBeChecked();
  await petr.getByRole("button", { name: "Join Lomnice Transport" }).click();
  await expect(petr.getByRole("heading", { name: "Windows app", exact: true })).toBeVisible();
  await petr.goto("/map");
  await expect(petr.locator(".vehicle-marker", { hasText: "Olga Owner" })).toContainText("km/h");
});

test("the friend's vehicle appears on her open map", async () => {
  await olga.goto("/map");
  await expect(olga.locator(".vehicle-marker", { hasText: "Olga Owner" })).toBeVisible();
  await connect(petr, agents.petr, "Petr PC", 1);
  await expect(olga.locator(".vehicle-marker", { hasText: "Petr Friend" })).toContainText("km/h");
  await expect(olga.getByRole("region", { name: "Drivers" }).getByText("Tipper 2")).toBeVisible();
});

test("the second screen shows the convoy and the way to fuel", async () => {
  await olga.goto("/cockpit");
  await olga.getByRole("button", { name: "Convoy" }).click();
  await expect(olga.getByRole("listitem").filter({ hasText: "Petr Friend" })).toContainText(/km\/h.*(ahead|behind|Here)/s);
  await olga.getByRole("button", { name: "Map", exact: true }).click();
  await expect(olga.locator(".vehicle-marker", { hasText: "Petr Friend" })).toBeAttached();
  await olga.getByRole("button", { name: "Nearest fuel" }).click();
  await expect(olga.getByRole("status", { name: "Navigation" })).toContainText(/Refuel at|No fuel station is known/);
  await olga.getByRole("button", { name: "Cancel fuel" }).click(); // she has no job, so there is no way to show
  await expect(olga.getByRole("status", { name: "Navigation" })).toHaveCount(0);
  await olga.getByRole("button", { name: "Values" }).click();
  await olga.getByRole("button", { name: "Close" }).click();
});

test("a place on the map becomes the destination", async () => {
  await olga.goto("/map");
  await olga.locator('.leaflet-marker-icon[title="Harbor"]').click();
  await olga.getByRole("button", { name: "Drive here" }).click();
  await expect(olga.getByRole("status", { name: "Navigation" })).toContainText("Drive to Harbor");
  await olga.getByRole("button", { name: "Cancel destination" }).click();
});

test("they talk on the CB radio", async () => {
  await petr.goto("/cockpit");
  await olga.goto("/cockpit");
  await olga.getByRole("button", { name: "CB", exact: true }).click();
  await expect(olga.getByLabel("Channel 19")).toBeVisible();
  await olga.getByRole("textbox", { name: "Message" }).fill("<b>Follow me</b> to the harbour");
  await olga.getByRole("button", { name: "Send" }).click();
  await expect(olga.getByRole("status", { name: "Transmission" })).toHaveText("One driver is in range.");
  // The simulated vehicles are near each other, so nothing is lost. The text is no HTML.
  await expect(petr.getByRole("status", { name: "Heard on the CB" })).toContainText("Olga Owner: <b>Follow me</b> to the harbour");
  await petr.getByRole("button", { name: "CB", exact: true }).click();
  await petr.getByRole("button", { name: /^10-4/ }).click();
  await expect(olga.getByRole("list", { name: "Heard on this channel" })).toContainText("Petr Friend: 10-4");
  await olga.getByRole("button", { name: "Channel up" }).click();
  await expect(olga.getByRole("list", { name: "Heard on this channel" })).toContainText("Nothing heard");
  await olga.getByRole("button", { name: "Channel down" }).click();
  if (process.env.SHOTS) {
    await olga.setViewportSize({ width: 1180, height: 760 });
    await olga.screenshot({ path: `${process.env.SHOTS}/cb.png` });
    await olga.getByRole("button", { name: "Destination", exact: true }).click();
    await olga.waitForTimeout(1000);
    await olga.screenshot({ path: `${process.env.SHOTS}/destination.png` });
    await petr.setViewportSize({ width: 390, height: 800 });
    await petr.screenshot({ path: `${process.env.SHOTS}/cb-phone.png` });
    await petr.setViewportSize({ width: 1360, height: 860 });
    await olga.setViewportSize({ width: 1360, height: 860 });
  }
  await olga.getByRole("button", { name: "Values" }).click();
  await petr.getByRole("button", { name: "Values" }).click();
  await olga.goto("/map");
});

test("hiding the location removes the friend from her map at once", async () => {
  await petr.goto("/organization");
  await petr.getByLabel("Show my position on the shared map").uncheck();
  await expect(olga.locator(".vehicle-marker", { hasText: "Petr Friend" })).toHaveCount(0);
  await expect(olga.getByText("Does not share the position")).toBeVisible();
  await petr.getByLabel("Show my position on the shared map").check();
  await expect(olga.locator(".vehicle-marker", { hasText: "Petr Friend" })).toBeVisible();
});

test("the driving page shows live values with the coolant temperature", async () => {
  await olga.goto("/driving");
  await expect(olga.getByText("City bus 7")).toBeVisible();
  await expect(olga.getByText("Coolant temperature").first()).toBeVisible();
  await expect(olga.getByText("°C").first()).toBeVisible();
  await expect(olga.getByRole("img", { name: "Speed limit 50 km/h" })).toBeVisible();
});

test("a driver cannot edit the fleet, and AI vehicles show no invented status", async () => {
  await petr.goto("/fleet");
  await expect(petr.getByText("Company bus 12")).toBeVisible();
  await expect(petr.getByRole("button", { name: "Add vehicle" })).toHaveCount(0);
  await expect(petr.getByRole("row", { name: /Company bus 12/ })).toContainText("Unknown");
});

test("she plans a route on the roads", async () => {
  await olga.goto("/routes/new");
  await olga.getByLabel("Name", { exact: true }).fill("Test line");
  const map = olga.getByRole("application");
  await expect(olga.locator(".stop-marker").first()).toBeVisible();
  const places = olga.locator('.leaflet-marker-icon[title="Harbor"], .leaflet-marker-icon[title="Main Depot"], .leaflet-marker-icon[title="Central Station"]');
  await expect(places).toHaveCount(3);
  const frame = await map.boundingBox();
  if (!frame) throw new Error("no map");
  await places.nth(0).click(); // a place itself
  const box = await places.nth(1).boundingBox();
  if (!box) throw new Error("no place");
  await map.click({ position: { x: box.x - frame.x + box.width / 2 + 16, y: box.y - frame.y + box.height / 2 } }); // close to a place
  await places.nth(2).click();
  await expect(olga.getByLabel("Name of stop 3")).toBeVisible();
  const estimate = olga.getByRole("region", { name: "Estimate" });
  await expect(estimate).toContainText(/Distance by road\s*[\d.]+ km/);
  await expect(olga.getByLabel("Name of stop 1")).not.toHaveValue("");
  await olga.getByRole("button", { name: "Move stop 1 down" }).click();
  await olga.getByRole("button", { name: "Save route" }).click();
  await expect(olga.getByText("Route saved")).toBeVisible();
  await olga.reload();
  await expect(olga.getByLabel("Name of stop 3")).toBeVisible();
  await expect(estimate).toContainText(/Distance by road\s*[\d.]+ km/);
});

test("a trip is recorded with a track", async () => {
  await olga.goto("/trips");
  const trip = olga.getByRole("row", { name: /Olga Owner/ });
  await expect(trip).toBeVisible({ timeout: 45_000 });
  await trip.getByRole("link").click();
  await expect(olga.getByText("Measured from positions")).toBeVisible();
  await expect(olga.getByRole("figure", { name: /Coolant temperature/ })).toBeVisible();
  await expect(olga.locator(".leaflet-trail-pane path").first()).toBeAttached();
});

test("a stopped agent becomes a last known position, a revoked one disappears", async () => {
  await olga.goto("/map");
  await agents.petr.stop();
  await expect(olga.locator(".vehicle-marker.old", { hasText: "Petr Friend" })).toContainText("Last seen", { timeout: 30_000 });
  await olga.goto("/agents");
  await olga.getByRole("button", { name: "Revoke Petr PC" }).click();
  await olga.getByRole("button", { name: "Revoke access" }).click();
  await expect(olga.getByRole("row", { name: /Petr PC/ })).toHaveCount(0);
  await olga.goto("/map");
  await expect(olga.locator(".vehicle-marker", { hasText: "Olga Owner" })).toBeVisible();
  await expect(olga.locator(".vehicle-marker", { hasText: "Petr Friend" })).toHaveCount(0);
});

test("every page works on a phone", async () => {
  await olga.setViewportSize({ width: 390, height: 800 });
  for (const path of ["/cockpit", "/", "/map", "/driving", "/fleet", "/routes", "/routes/new", "/trips", "/analytics", "/agents", "/organization", "/jobs", "/ranking", "/challenges", "/profile"]) {
    await olga.goto(path);
    await expect(olga.locator("h1").first()).toBeAttached();
    const overflow = await olga.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(overflow, `horizontal overflow on ${path}`).toBeLessThanOrEqual(0);
  }
  await olga.getByRole("button", { name: "More" }).click();
  await olga.getByRole("link", { name: "Analytics" }).last().click();
  await expect(olga.getByRole("heading", { name: "Analytics" })).toBeVisible();
  await olga.setViewportSize({ width: 1360, height: 860 });
});

test("a used invitation is rejected and no script errors occurred", async ({ browser }) => {
  const stranger = await person(browser, "stranger");
  await stranger.goto(invite);
  await expect(stranger.getByText("This invitation is not valid any more.")).toBeVisible();
  expect(problems).toEqual([]);
});
