import { type Page, expect, test } from "@playwright/test";
import { TestAgent } from "./agent";
import { world } from "./zip";

test.describe.configure({ mode: "serial", timeout: 150_000 });

const agent = new TestAgent();
let page: Page;
const problems: string[] = [];

test.beforeAll(async ({ browser }) => {
  page = await (await browser.newContext()).newPage();
  page.on("pageerror", (e) => problems.push(e.message));
  page.on("console", (m) => m.type() === "error" && !/status of 4\d\d/.test(m.text()) && problems.push(m.text()));
});
test.afterAll(() => agent.dispose());

test("a world file brings the map and the production sites", async () => {
  await page.goto("/");
  const picture = await page.screenshot(); // any picture will do
  await page.getByLabel("E-mail").fill("owner@example.test");
  await page.getByLabel("Password").fill("owner test password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("button", { name: "Sign out" }).waitFor();
  await page.goto("/welcome");
  await page.getByLabel("Organization name").fill("Haulage");
  await page.getByRole("button", { name: "Create organization" }).click();
  await page.getByRole("link", { name: "Production" }).click();
  await page.getByRole("link", { name: "Import a world file" }).click();
  await page.getByLabel("World file").setInputFiles({ name: "x.zip", mimeType: "application/zip", buffer: Buffer.from("no zip") });
  await expect(page.getByText("The file cannot be imported: it is not a zip file.")).toBeVisible();
  await page.getByLabel("World file").setInputFiles({ name: "world.zip", mimeType: "application/zip", buffer: world(picture) });
  await expect(page.getByText("Test Island imported: 2 map images and 4 production sites")).toBeVisible();
  await expect(page.getByRole("row", { name: /Test Island/ })).toContainText("2 map images, 4 sites, 3 kinds of cargo");
  await page.goto("/map");
  await expect(page.locator("img.world-image")).toHaveCount(2);
  await page.getByLabel("Production sites (4)").check();
  await expect(page.locator(".leaflet-roads-pane path")).toHaveCount(4);
  await expect(page.locator(".town-name", { hasText: "Newport" })).toBeVisible();
  const places = page.locator(".place-marker");
  await expect(places).toHaveCount(1); // fuel; houses are off at first
  await page.getByLabel("Houses (1)").check();
  await expect(places).toHaveCount(2);
  await page.getByTitle("Fuel: Harbour fuel").click();
  await expect(page.locator(".leaflet-popup", { hasText: "Diesel" })).toBeVisible();
  await page.getByLabel("Houses (1)").uncheck();
});

test("a production chain becomes a cargo route", async () => {
  await page.goto("/production"); // starts with the product that needs the most
  const chain = page.getByRole("table", { name: /Transports of this production chain/ });
  await expect(chain.getByRole("row")).toHaveCount(3);
  await expect(chain.getByRole("row", { name: /20 × Iron Ore/ })).toContainText("Ore Ramp");
  await page.getByLabel("Times").fill("2");
  await expect(chain.getByRole("row", { name: /60 × Coal/ })).toContainText("Steel Mill");
  await page.getByRole("button", { name: "Plan as one cargo route" }).click();
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Steel Coil chain");
  await expect(page.getByText("Load 40 × Iron Ore", { exact: true })).toBeVisible();
  await page.getByLabel("Add a known place").selectOption({ label: "Coal Pit" });
  await page.getByLabel("Select stop 5").click();
  await page.getByLabel("Cargo").selectOption({ label: "Coal" });
  await page.getByLabel("Amount").fill("12");
  await expect(page.getByText("Load 12 × Coal", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Save route" }).click();
  await expect(page).toHaveURL(/\/routes\/[a-z0-9]{15}$/);
  await page.reload();
  await expect(page.getByText("Load 12 × Coal", { exact: true })).toBeVisible();

  await page.goto("/production?cargo=Coil");
  await page.getByRole("button", { name: "Create 2 routes, one per transport" }).click();
  await expect(page.getByRole("link", { name: "Iron Ore: North Mine to Ore Ramp" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Coal: Coal Pit to Steel Mill" })).toBeVisible();
});

test("a chain becomes jobs, and a member takes one", async () => {
  await page.goto("/production?cargo=Coil");
  await page.getByRole("button", { name: "Create 2 jobs for members" }).click();
  const open = page.locator("section", { has: page.getByRole("heading", { name: "Open jobs" }) });
  await expect(open.getByRole("listitem")).toHaveCount(2);
  await expect(open.getByText(/2\.1 km straight/)).toBeVisible();
  await open.getByRole("listitem").filter({ hasText: "20 × Iron Ore" }).getByRole("button", { name: "Take job" }).click();
  const mine = page.locator("section", { has: page.getByRole("heading", { name: "My jobs" }) });
  await expect(mine.getByText("you: not loaded yet")).toBeVisible();
  await page.getByRole("button", { name: "Add job" }).click();
  const dialog = page.getByRole("dialog", { name: "Add job" });
  await dialog.getByLabel("Cargo").fill("Coal");
  await dialog.getByLabel("Load at").fill("coal pit");
  await dialog.getByLabel("Deliver to").fill("nowhere");
  await dialog.getByRole("button", { name: "Add job" }).click();
  await expect(page.getByText("Choose both places from the list.")).toBeVisible();
  await dialog.getByLabel("Deliver to").fill("Steel Mill");
  await dialog.getByRole("button", { name: "Add job" }).click();
  await expect(open.getByText("Coal, Coal Pit to Steel Mill", { exact: true })).toBeVisible();
});

// The game gives the vehicles of players negative IDs, which are not unique.
test("a vehicle is linked once and stays linked", async () => {
  await page.goto("/agents");
  await page.getByRole("button", { name: "Connect my PC" }).click();
  await page.getByText("Use a pairing code instead").click();
  await page.getByRole("button", { name: "Create pairing code" }).click();
  agent.pair(new URL(page.url()).origin, "Game PC", await page.getByTestId("pairing-code").innerText(), false);
  await expect(page.getByText("Game PC is connected")).toBeVisible();
  const drive = () => agent.startNative(43_361, 50_000, ["--vehicle", "2", "--id", "-6"]);
  drive();
  await page.goto("/driving");
  await expect(page.getByRole("heading", { name: "DEMO Semi Truck" })).toBeVisible();
  await page.getByRole("button", { name: "Link vehicle" }).click();
  const dialog = page.getByRole("dialog", { name: "Which fleet vehicle is this?" });
  await expect(dialog.getByLabel("Remember this for my next drives")).toBeChecked();
  await dialog.getByLabel("Name").fill("My Semi");
  await dialog.getByRole("button", { name: "Add and link" }).click();
  await expect(page.getByRole("heading", { name: "My Semi" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Show trip" })).toBeVisible({ timeout: 60_000 });

  // The job, and the same drive on a phone next to the monitor.
  await expect(page.getByText("20 × Iron Ore, North Mine to Ore Ramp")).toBeVisible();
  await page.setViewportSize({ width: 844, height: 390 });
  await page.getByRole("button", { name: "Second screen" }).click();
  await expect(page.getByText("Job: 20 × Iron Ore, North Mine to Ore Ramp")).toBeVisible();
  await expect(page.getByText("Coolant")).toBeVisible();
  await expect(page.getByRole("navigation")).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.getByRole("button", { name: "Close" }).click();
  await page.setViewportSize({ width: 1360, height: 860 });

  await agent.stop(); // the app is restarted, so a new drive begins
  drive();
  await expect(page.getByText("A trip is recorded automatically after the first 100 metres.")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("heading", { name: "My Semi" })).toBeVisible();

  await page.getByRole("button", { name: "Change vehicle" }).click();
  await dialog.getByLabel("Fleet vehicle").selectOption({ label: "Not linked" });
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("heading", { name: "DEMO Semi Truck" })).toBeVisible();
  await page.getByRole("button", { name: "Link vehicle" }).click();
  await dialog.getByLabel("Fleet vehicle").selectOption({ label: "My Semi (DEMO Semi Truck)" });
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("heading", { name: "My Semi" })).toBeVisible();
});

test("tyre wear and everything else can be looked up later", async () => {
  await page.goto("/trips");
  const trip = page.getByRole("row", { name: /My Semi/ }).last();
  await expect(trip).toContainText("%");
  await trip.getByRole("link").click();
  await expect(page.locator("img.world-image")).toHaveCount(2);
  await page.getByRole("button", { name: "Tyres and brakes" }).click();
  const rear = page.getByRole("figure", { name: /Wear, rear axle/ });
  await expect(rear.locator(".recharts-line")).toHaveCount(2);
  await rear.getByRole("button", { name: "Show table" }).click();
  await expect(rear.getByRole("row").nth(1)).toContainText("6.0");
  for (const subject of ["Driving", "Engine and fuel", "Load and route", "Movement", "Lights and signals", "Surroundings"]) await expect(page.getByRole("button", { name: subject, exact: true })).toBeVisible();
  await page.getByRole("slider").fill("0");
  await expect(page.getByRole("row", { name: /Rear axle, left/ })).toContainText("Asphalt");
  await expect(page.getByText("Fuel for 100 tonne-km")).toBeVisible();
  await page.goto("/jobs");
  await page.getByRole("button", { name: "Mark as done" }).click();
  await expect(page.locator("section", { has: page.getByRole("heading", { name: "Done" }) }).getByText(/Olga Owner/)).toBeVisible();
  await page.goto("/ranking");
  await expect(page.getByRole("listitem").filter({ hasText: "Olga Owner" })).toContainText("1");
  await page.getByLabel("Ranked by").selectOption({ label: "Jobs done" });
  await expect(page.getByRole("row", { name: /Olga Owner/ })).toBeVisible();
  await page.goto("/routes/new"); // distances follow the roads of the drive
  await expect(page.getByLabel("Roads")).toHaveValue("driven");
  await page.goto("/condition");
  await expect(page.getByLabel("Vehicle")).toHaveValue(/^[a-z0-9]{15}$/);
  await expect(page.getByRole("figure", { name: /Wear, front axle/ }).locator(".recharts-line").first()).toBeVisible();
  expect(problems).toEqual([]);
});
