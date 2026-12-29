import { expect, test } from "@playwright/test";
import { TestAgent } from "./agent";

// A normal organization has no prepared map. Its first drive takes place 50 km away from
// the origin, as in the real game, and has to be visible anyway.
test("the map finds the vehicle and draws the roads it drives", async ({ page }) => {
  const agent = new TestAgent();
  try {
    await page.goto("/");
    await page.getByLabel("E-mail").fill("owner@example.test");
    await page.getByLabel("Password").fill("owner test password");
    await page.getByRole("button", { name: "Sign in" }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await page.goto("/welcome");
    await page.getByLabel("Organization name").fill("Real Drivers");
    await page.getByRole("button", { name: "Create organization" }).click();
    await page.getByRole("button", { name: "Connect my PC" }).click();
    await page.getByText("Use a pairing code instead").click();
    await page.getByRole("button", { name: "Create pairing code" }).click();
    agent.pair(new URL(page.url()).origin, "Game PC", await page.getByTestId("pairing-code").innerText(), false);
    await expect(page.getByText("Game PC is connected")).toBeVisible();

    await page.goto("/map"); // open before the first position arrives
    await expect(page.getByText("This map draws itself")).toBeVisible();
    agent.startNative(43_339, 50_000);
    const map = page.getByRole("application");
    const marker = page.locator(".vehicle-marker");
    const visible = async () => {
      const [m, v] = [await map.boundingBox(), await marker.boundingBox()];
      return !!m && !!v && v.x > m.x && v.y > m.y && v.x + v.width < m.x + m.width && v.y + v.height < m.y + m.height;
    };
    await expect.poll(visible).toBe(true);
    await expect(page.locator(".leaflet-driven-pane")).toHaveAttribute("data-pieces", /^[1-9]\d+$/, { timeout: 60_000 });
    await expect(page.getByText("This map draws itself")).toHaveCount(0);

    await page.goto("/map"); // and after a reload
    await expect.poll(visible).toBe(true);
    await expect(page.locator(".leaflet-driven-pane canvas").first()).toBeAttached();
    await page.goto("/routes/new"); // the planner starts in the same area
    await expect(page.locator(".leaflet-driven-pane")).toHaveAttribute("data-pieces", /^[1-9]\d+$/);
  } finally {
    await agent.dispose();
  }
});

test("several map images are calibrated and shown together", async ({ page }) => {
  await page.goto("/");
  await page.getByLabel("E-mail").fill("owner@example.test");
  await page.getByLabel("Password").fill("owner test password");
  const picture = await page.screenshot(); // any picture will do
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("button", { name: "Sign out" }).waitFor();
  await page.goto("/welcome");
  await page.getByLabel("Organization name").fill("Picture Map");
  await page.getByRole("button", { name: "Create organization" }).click();
  await expect(page.getByRole("heading", { name: "Windows app", exact: true })).toBeVisible();

  for (const [name, east] of [["West", 0], ["East", 2720]] as const) {
    await page.getByRole("button", { name: "Add map image" }).click();
    const add = page.getByRole("dialog", { name: "Add map image" });
    await add.getByLabel("File").setInputFiles({ name: `${name}.png`, mimeType: "image/png", buffer: picture });
    await add.getByLabel("Name").fill(name);
    await add.getByLabel("Source").fill("Own drawing");
    await add.getByLabel("License").fill("Own work");
    await add.getByRole("button", { name: "Add map", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: `Calibrate ${name}` });
    const image = dialog.getByRole("img", { name: "Map to calibrate" });
    await expect(image).toBeVisible();
    // Four places; each pixel of the 1360 × 860 picture is two metres wide.
    const places = [[100, 100], [700, 120], [150, 300], [720, 310]] as const;
    for (const [i, [x, y]] of places.entries()) {
      await image.click({ position: { x, y } });
      const px = Number(await dialog.getByLabel(`Point ${i + 1} px`).inputValue());
      const py = Number(await dialog.getByLabel(`Point ${i + 1} py`).inputValue());
      await dialog.getByLabel(`Point ${i + 1} x`, { exact: true }).fill(String(east + px * 2));
      await dialog.getByLabel(`Point ${i + 1} y`, { exact: true }).fill(String(py * 2));
    }
    await dialog.getByRole("button", { name: "Save calibration" }).click();
    await expect(page.getByRole("row", { name: new RegExp(name) })).toContainText("Checked, about 0.0 m off");
  }
  await page.goto("/map");
  const images = page.locator("img.world-image");
  await expect(images).toHaveCount(2);
  const layout = async () => {
    const [west, east, frame] = [await images.nth(0).boundingBox(), await images.nth(1).boundingBox(), await page.getByRole("application").boundingBox()];
    if (!west || !east || !frame) return "not visible";
    const [left, right] = west.x < east.x ? [west, east] : [east, west];
    if (Math.abs(left.x + left.width - right.x) >= 2 || Math.abs(left.y - right.y) >= 2) return "they do not join";
    // Both have to be inside the first view, which is chosen when everything is loaded.
    return left.x >= frame.x && right.x + right.width <= frame.x + frame.width ? "both visible and joined" : "outside the first view";
  };
  await expect.poll(layout).toBe("both visible and joined");
});
