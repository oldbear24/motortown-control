import { type Page, test } from "@playwright/test";
import { TestAgent, TestApp } from "./agent";

// Creates the pictures in docs/images. Run: SCREENSHOTS=1 npx playwright test screenshots
test.skip(!process.env.SCREENSHOTS, "only on request");
test.describe.configure({ timeout: 240_000 });

const out = "../docs/images";

async function join(page: Page, agent: TestAgent, pc: string, vehicle: number) {
  await page.goto("/agents");
  await page.getByRole("button", { name: "Connect my PC" }).click();
  await page.getByText("Use a pairing code instead").click();
  await page.getByRole("button", { name: "Create pairing code" }).click();
  agent.pair(new URL(page.url()).origin, pc, await page.getByTestId("pairing-code").innerText());
  agent.start(vehicle);
  await page.getByText("Telemetry received").waitFor();
}

test("screenshots of the demo", async ({ browser }) => {
  const agents = [new TestAgent(), new TestAgent(), new TestAgent()];
  const app = new TestApp(43_371);
  try {
    const desktop = await (await browser.newContext({ viewport: { width: 1200, height: 800 }, colorScheme: "light" })).newPage();
    await desktop.goto(await app.start());
    app.drive(2);
    const context = await browser.newContext({ viewport: { width: 1360, height: 850 }, colorScheme: "light" });
    const page = await context.newPage();
    await page.goto("/");
    await page.getByLabel("E-mail").fill("owner@example.test");
    await page.getByLabel("Password").fill("owner test password");
    await page.getByRole("button", { name: "Sign in" }).click();
    await page.getByLabel("Organization name").fill("Lomnice Transport");
    await page.getByLabel("Make it a demo").check();
    await page.getByRole("button", { name: "Create organization" }).click();
    await join(page, agents[0] as TestAgent, "Olga PC", 0);
    await page.screenshot({ path: `${out}/connect.png` });
    for (const [i, name] of [[1, "Petr Novak"], [2, "Jana Mala"]] as const) {
      await page.goto("/organization");
      await page.getByRole("button", { name: "Invite people" }).click();
      await page.getByRole("button", { name: "Create link" }).click();
      const link = await page.getByTestId("invite-link").innerText();
      const other = await (await browser.newContext({ viewport: { width: 1360, height: 850 } })).newPage();
      await other.goto(link);
      await other.getByLabel("Your name").fill(name);
      await other.getByLabel("E-mail").fill(`user${i}@example.test`);
      await other.getByLabel("Password").fill("a demo password");
      if (i === 1) await other.screenshot({ path: `${out}/invite.png` });
      await other.getByRole("button", { name: /^Join/ }).click();
      await other.getByRole("heading", { name: "Windows app", exact: true }).waitFor();
      await join(other, agents[i] as TestAgent, `${name.split(" ")[0]} PC`, i);
      await other.close();
    }
    await page.waitForTimeout(20_000);
    await desktop.screenshot({ path: `${out}/app.png` });
    app.park();
    await page.waitForTimeout(55_000); // let charts, trips and the engine temperature develop
    const shot = async (path: string, name: string) => {
      await page.goto(path);
      await page.waitForTimeout(2500);
      await page.screenshot({ path: `${out}/${name}.png` });
    };
    await shot("/map", "map");
    await shot("/driving", "driving");
    await shot("/", "overview");
    await shot("/fleet", "fleet");
    await shot("/analytics", "analytics");
    await page.goto("/routes");
    await page.getByRole("link", { name: "Line 7 Town loop" }).click();
    await page.waitForTimeout(2000);
    await page.screenshot({ path: `${out}/route.png` });
    await page.goto("/trips");
    await page.getByRole("row", { name: /Jana Mala/ }).getByRole("link").first().click();
    await page.waitForTimeout(2500);
    await page.screenshot({ path: `${out}/trip.png`, fullPage: false });
    await page.getByRole("button", { name: "Tyres and brakes" }).click();
    await page.getByLabel("Show").selectOption("tire");
    await page.getByRole("heading", { name: "During the trip" }).scrollIntoViewIfNeeded();
    await page.locator("main").evaluate((m) => m.scrollBy(0, 480));
    await page.waitForTimeout(500);
    await page.screenshot({ path: `${out}/tyres.png` });
    await page.setViewportSize({ width: 1180, height: 760 });
    await page.goto("/cockpit");
    await page.getByRole("button", { name: "Map", exact: true }).click();
    await page.getByRole("button", { name: "Nearest fuel" }).click();
    await page.waitForTimeout(3000);
    await page.screenshot({ path: `${out}/second-screen.png` });
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.emulateMedia({ colorScheme: "dark" });
    await shot("/map", "map-night");
    await shot("/driving", "driving-night");
    await page.setViewportSize({ width: 390, height: 800 });
    await shot("/map", "phone-map");
    await shot("/driving", "phone-driving");
  } finally {
    await app.dispose();
    await Promise.all(agents.map((a) => a.dispose()));
  }
});
