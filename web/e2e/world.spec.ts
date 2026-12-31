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
  const next = page.locator("section", { has: page.getByRole("heading", { name: "What next?" }) });
  await expect(next.getByLabel("Start from")).toHaveValue("Newport");
  await expect(next.getByRole("listitem").first()).toContainText(/empty, then .* with cargo/);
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
  const sign = page.getByRole("status", { name: "Navigation" });
  await expect(sign).toContainText("Load at North Mine"); // the test world has no roads there
  await page.getByRole("button", { name: "Map", exact: true }).click();
  await expect(page.locator(".vehicle-marker", { hasText: "You" })).toBeVisible();
  await expect(page.locator("img.world-image")).toHaveCount(2);
  await page.getByRole("button", { name: "Nearest fuel" }).click();
  await expect(sign).toContainText("Refuel at Harbour fuel");
  await page.getByRole("button", { name: "Cancel fuel" }).click();
  await expect(sign).toContainText("North Mine");
  // Any place can be the destination: by its name, and on the map.
  await page.getByRole("button", { name: "Destination", exact: true }).click();
  await page.getByRole("searchbox", { name: "Search places" }).fill("steel");
  await page.getByRole("button", { name: /Steel Mill/ }).click();
  await expect(sign).toContainText("Drive to Steel Mill");
  await page.getByRole("button", { name: "Cancel destination" }).click();
  await expect(sign).toContainText("Load at North Mine");
  await page.getByRole("application").click({ position: { x: 60, y: 60 } });
  await page.getByRole("button", { name: "Drive here" }).click();
  await expect(sign).toContainText(/Drive to the chosen point, \d+ m/); // the map shows less than a kilometre
  await page.reload(); // it is still the destination, also after looking elsewhere
  await expect(sign).toContainText("Drive to the chosen point");
  await page.getByRole("button", { name: "Cancel destination" }).click();
  await page.getByRole("button", { name: "Cancel directions" }).click();
  await expect(sign).toHaveCount(0);
  await page.getByRole("button", { name: "Way to the job" }).click();
  await expect(sign).toContainText("Load at North Mine");
  await page.getByRole("button", { name: "Convoy" }).click();
  await expect(page.getByText("Nobody else is driving with a visible position.")).toBeVisible();
  await page.getByRole("button", { name: "Values" }).click();
  await page.getByRole("button", { name: "Close" }).click();
  await page.setViewportSize({ width: 1360, height: 860 });
  await expect(page.getByRole("link", { name: "Show trip" })).toBeVisible(); // loaded again after the reload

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

test("a challenge takes the times of earlier drives", async () => {
  await page.goto("/challenges");
  await expect(page.getByText("No challenges yet")).toBeVisible();
  await page.getByRole("button", { name: "New challenge" }).click();
  const map = page.getByRole("application");
  await expect(page.getByText("Click the start on the map.")).toBeVisible();
  await map.click({ position: { x: 200, y: 200 } });
  await expect(page.getByText("Click the finish on the map.")).toBeVisible();
  await map.click({ position: { x: 420, y: 260 } });
  await page.getByLabel("Name").fill("Coast road");
  await page.getByRole("button", { name: "Create challenge" }).click();
  await expect(page.getByRole("heading", { name: "Best times: Coast road" })).toBeVisible();

  // A second one on the road that was driven before.
  const make = () => page.evaluate(async () => {
    const { token } = JSON.parse(localStorage.getItem("pocketbase_auth") ?? "{}") as { token: string };
    const ask = async (method: string, path: string, body?: unknown) => (await fetch(path, { method, headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" }, body: body ? JSON.stringify(body) : undefined })).json();
    const company = ((await ask("GET", "/api/collections/companies/records?sort=-created")) as { items: { id: string }[] }).items[0]?.id;
    const trips = (await ask("GET", `/api/collections/trips/records?sort=-startedAt&filter=${encodeURIComponent(`company = "${company}"`)}`)) as { items: { id: string }[] };
    const { points } = (await ask("GET", `/api/fleet/v1/trips/${trips.items[0]?.id}/track`)) as { points: { position: { x: number; y: number } }[] };
    const places = points.map((p) => ({ x: p.position.x, y: p.position.y }));
    const start = places[1];
    if (!start) return "";
    const far = (p: { x: number; y: number }) => Math.hypot(p.x - start.x, p.y - start.y);
    const end = places.slice(0, -1).reduce((a, b) => (far(b) > far(a) ? b : a), start);
    if (far(end) < 300) return ""; // the vehicle is still on its way
    return JSON.stringify(await ask("POST", "/api/fleet/v1/challenges", { company, name: "Town sprint", start, end }));
  });
  await expect.poll(make, { timeout: 60_000, intervals: [2000] }).toContain('"id"');
  await page.getByRole("button", { name: "Town sprint" }).click();
  await expect(page.getByRole("table", { name: "Best times" }).getByRole("row", { name: /Olga Owner \(you\)/ })).toContainText(/0:\d\d\.\d\d/, { timeout: 45_000 });
});

test("tyre wear and everything else can be looked up later", async () => {
  await page.goto("/trips");
  // Drives of more than 500 m can be compared, and the latest one is still going on.
  await expect(page.getByRole("row").nth(1)).toContainText(/[6-9]\d\d m|\d\.\d km/, { timeout: 60_000 });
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
  const slider = page.getByRole("slider", { name: /^Time/ });
  await slider.fill((await slider.getAttribute("min")) ?? "");
  await expect(page.getByRole("row", { name: /Rear axle, left/ })).toContainText("Asphalt");
  const begin = await page.getByText(/^Time: /).innerText();
  await page.getByRole("button", { name: "Play" }).click();
  await expect(page.getByText(begin, { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Pause" }).click();
  await page.getByLabel("Other drive").selectOption({ index: 1 });
  await expect(page.getByText(/of the same road|no road of at least/)).toBeVisible();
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
