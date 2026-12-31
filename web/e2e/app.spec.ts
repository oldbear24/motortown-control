import { type Page, expect, test } from "@playwright/test";
import { TestApp } from "./agent";
import { world } from "./zip";

test.describe.configure({ mode: "serial", timeout: 150_000 });

const app = new TestApp(43_351);
let page: Page;
const problems: string[] = [];

const open = (view: string) => page.getByRole("button", { name: view, exact: true }).click();

test.beforeAll(async ({ browser }) => {
  page = await (await browser.newContext({ viewport: { width: 1200, height: 800 } })).newPage();
  page.on("pageerror", (e) => problems.push(e.message));
  page.on("console", (m) => m.type() === "error" && problems.push(m.text()));
});
test.afterAll(() => app.dispose());

test("the app works without an account", async () => {
  await page.goto(await app.start());
  await expect(page.getByText("Waiting for the game").first()).toBeVisible();
  await expect(page.getByText("No account needed")).toBeVisible();
  await expect(page.locator("dd", { hasText: "43351" })).toBeVisible(); // the port for the game
  app.drive(2);
  await expect(page.getByRole("heading", { name: "DEMO Semi Truck" })).toBeVisible();
  await expect(page.getByText("Coolant temperature").first()).toBeVisible();
  await expect(page.getByRole("list", { name: "Axles from front to rear" }).getByRole("listitem")).toHaveCount(3);
  await expect(page.getByText("Torque").first()).toBeVisible();
  // The styles of the shared components are part of the app build.
  const sign = page.getByRole("img", { name: "Speed limit 90 km/h" });
  expect(await sign.evaluate((e) => [getComputedStyle(e).width, getComputedStyle(e).borderRadius !== "0px"])).toEqual(["80px", true]);
  await expect(page.getByRole("heading", { name: "Surroundings" }).first()).toBeVisible();
  await open("Map");
  await expect(page.locator(".vehicle-marker", { hasText: "You" })).toContainText("km/h");
  await expect(page.locator(".leaflet-driven-pane")).toHaveAttribute("data-pieces", /^[1-9]\d+$/, { timeout: 60_000 });
  await open("Trips");
  await expect(page.getByRole("row", { name: /DEMO Semi Truck/ })).toContainText("Only on this PC");
  await open("Connection");
  await page.getByLabel("Read directions and warnings aloud").click();
  await expect(page.getByLabel("Read directions and warnings aloud")).toBeChecked();
  await app.says("Voice directions are on.");
  await open("Driving");
  await page.getByRole("button", { name: "Large gauges" }).click();
  await page.getByRole("button", { name: "Cargo", exact: true }).click();
  await expect(page.getByRole("img", { name: "DEMO Semi Truck with 1 trailer, 14,500 kg of cargo" })).toBeVisible();
  await page.getByRole("button", { name: "Values" }).click();
  await page.getByRole("button", { name: "Voice on" }).click();
  await expect(page.getByRole("button", { name: "Voice off" })).toBeVisible();
  await page.getByRole("button", { name: "Close" }).click();
});

test("a drive survives closing the app", async () => {
  app.park();
  await page.goto("about:blank"); // the page would report the missing program as an error
  await app.stop();
  await page.goto(await app.start());
  await open("Trips");
  const trip = page.getByRole("row", { name: /DEMO Semi Truck/ });
  await expect(trip).toBeVisible();
  await expect(trip).not.toContainText("In progress");
  await trip.getByRole("button").click();
  await expect(page.getByText("Measured from positions")).toBeVisible();
  await expect(page.locator(".leaflet-trail-pane path").first()).toBeAttached();
  // Every value of the drive can be looked up, also tyre wear, and wear over all trips.
  await page.getByRole("button", { name: "Tyres and brakes" }).click();
  await expect(page.getByRole("figure", { name: /Wear, rear axle/ })).toBeVisible();
  const slider = page.getByRole("slider");
  await slider.fill(String(Number(await slider.getAttribute("min")) + 5000));
  await expect(page.getByText("Transmission", { exact: true })).toBeVisible();
  await expect(page.locator(".leaflet-route-pane path")).toBeAttached();
  await open("Condition");
  await expect(page.getByRole("figure", { name: /Wear, front axle/ })).toBeVisible();
  await page.getByRole("table", { name: "Condition by trip" }).getByRole("button").click();
  await expect(page.getByText("Measured from positions")).toBeVisible();
});

test("it is connected through the browser and sends the earlier drive", async ({ browser, baseURL }) => {
  await open("Connection");
  await page.getByLabel("Address of the website").fill("http://localhost:1");
  await page.getByRole("button", { name: "Sign in with the browser" }).click();
  await expect(page.getByText("The server cannot be reached.")).toBeVisible();
  await page.getByLabel("Address of the website").fill(baseURL ?? "");
  await page.getByLabel("Name of this PC").fill("Game PC");
  await expect(page.getByLabel("Also send my earlier trips (1)")).toBeChecked();
  await page.getByRole("button", { name: "Sign in with the browser" }).click();
  await expect(page.getByText("Waiting for the browser")).toBeVisible();

  const web = await (await browser.newContext()).newPage();
  web.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && problems.push(m.text()));
  await web.goto(await app.opened());
  await web.getByLabel("E-mail").fill("owner@example.test");
  await web.getByLabel("Password").fill("owner test password");
  await web.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(web.getByRole("heading", { name: "Connect “Game PC”" })).toBeVisible();
  await web.getByLabel("Organization", { exact: true }).selectOption("new");
  await web.getByLabel("Name of the new organization").fill("App Drivers");
  await web.getByRole("button", { name: "Connect this PC" }).click();
  await expect(web.getByRole("heading", { name: "Your PC is connected" })).toBeVisible();

  await expect(page.getByRole("heading", { name: "App Drivers" })).toBeVisible();
  await expect(page.getByText("Sending to your organization").first()).toBeVisible();
  await open("Trips");
  await expect(page.getByRole("row", { name: /DEMO Semi Truck/ })).toContainText("Sent");

  // The website shows the drive that took place before the account existed.
  await web.goto(`${baseURL}/trips`);
  await expect(web.getByRole("row", { name: /DEMO Semi Truck/ })).toBeVisible({ timeout: 45_000 });
  app.drive(1);
  await web.goto(`${baseURL}/driving`);
  await expect(web.getByRole("heading", { name: "Tyres and brakes" })).toBeVisible();
  await expect(web.getByRole("list", { name: "Axles from front to rear" }).getByRole("listitem")).toHaveCount(3);
  await expect(web.getByRole("list", { name: "Weight by wheel, from front to rear" }).getByRole("listitem")).toHaveCount(3);
  await expect(web.getByRole("img", { name: "DEMO Tipper, 9,200 kg of cargo" })).toBeVisible();
  // The map that the organization imports appears in the app too.
  await web.goto(`${baseURL}/agents`);
  await web.getByLabel("World file").setInputFiles({ name: "world.zip", mimeType: "application/zip", buffer: world(await web.screenshot()) });
  await expect(web.getByText(/^Test Island imported/)).toBeVisible();
  await web.goto(`${baseURL}/production?cargo=Coil`);
  await web.getByRole("button", { name: "Create 2 jobs for members" }).click();
  await expect(web.getByRole("heading", { name: "Open jobs" })).toBeVisible();
  await web.context().close();
  await open("Jobs");
  await page.getByRole("listitem").filter({ hasText: "30 × Coal" }).getByRole("button", { name: "Take job" }).click({ timeout: 30_000 });
  await expect(page.getByRole("heading", { name: "My jobs" })).toBeVisible();
  await open("Driving");
  await expect(page.getByText("30 × Coal, Coal Pit to Steel Mill")).toBeVisible();
  await page.getByRole("button", { name: "Large gauges" }).click();
  await expect(page.getByText("Job: 30 × Coal, Coal Pit to Steel Mill")).toBeVisible();
  await expect(page.getByRole("status", { name: "Navigation" })).toContainText("Load at Coal Pit", { timeout: 30_000 });
  await page.getByRole("button", { name: "Map", exact: true }).click();
  await expect(page.locator(".vehicle-marker", { hasText: "You" })).toBeVisible();
  // A destination stays when the large gauges are closed, because the app may speak.
  await page.getByRole("button", { name: "Destination", exact: true }).click();
  await page.getByRole("button", { name: /Newport/ }).click();
  await expect(page.getByRole("status", { name: "Navigation" })).toContainText("Drive to Newport");
  await page.getByRole("button", { name: "CB", exact: true }).click();
  await page.getByRole("button", { name: "Channel up" }).click();
  await expect(page.getByLabel("Channel 20")).toBeVisible();
  await page.getByRole("button", { name: /^10-4/ }).click();
  await expect(page.getByRole("status", { name: "Transmission" })).toHaveText("Nobody is in range.");
  await expect(page.getByRole("list", { name: "Heard on this channel" })).toContainText("You: 10-4");
  await page.getByRole("button", { name: "Values" }).click();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Cancel destination" }).click();
  await expect(page.getByRole("heading", { name: "Destination" })).toHaveCount(0);
  await open("Map");
  await expect(page.locator("img.world-image")).toHaveCount(2, { timeout: 45_000 });
  await expect(page.locator(".place-marker")).toHaveCount(1);
  await expect.poll(() => page.locator("img.world-image").first().evaluate((i) => (i as HTMLImageElement).naturalWidth)).toBeGreaterThan(100);
});

test("disconnecting returns to local recording", async () => {
  await open("Connection");
  await page.getByRole("button", { name: "Disconnect" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Disconnect" }).click();
  await expect(page.getByRole("heading", { name: "Connect to an organization" })).toBeVisible();
  await open("Map");
  await expect(page.locator("img.world-image")).toHaveCount(0); // it belongs to the organization
  await open("Driving");
  await expect(page.getByRole("heading", { name: "DEMO Tipper" })).toBeVisible();
  expect(problems.filter((p) => !p.includes("400"))).toEqual([]);
});

test("the interface refuses other websites", async ({ request }) => {
  const base = new URL(page.url()).origin;
  expect((await request.post(`${base}/local/disconnect`)).status()).toBe(403);
  expect((await request.get(`${base}/local/state`, { headers: { Host: "evil.example" } })).status()).toBe(403);
});
