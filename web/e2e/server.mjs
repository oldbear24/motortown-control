// Starts a server with an empty, temporary database for the browser tests.
import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, openSync, readdirSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

// On Windows the server is stopped without a chance to clean up, so older runs are removed here.
for (const name of readdirSync(tmpdir())) {
  if (!/^fleet-(e2e|agent)-\w{6}$/.test(name)) continue;
  const old = join(tmpdir(), name);
  const changed = statSync(old, { throwIfNoEntry: false })?.mtimeMs; // another run may remove it at this moment
  if (changed !== undefined && Date.now() - changed > 3_600_000) rmSync(old, { recursive: true, force: true });
}

const exe = resolve("..", "bin", process.platform === "win32" ? "server.exe" : "server");
const dir = mkdtempSync(join(tmpdir(), "fleet-e2e-"));
const env = { ...process.env, PB_DATA_DIR: dir, APP_PUBLIC_DIR: resolve("dist"), APP_HTTP_ADDR: `127.0.0.1:${process.env.E2E_PORT}`, APP_PUBLIC_URL: `http://localhost:${process.env.E2E_PORT}`, APP_DISCORD_CLIENT_ID: "e2e", APP_DISCORD_CLIENT_SECRET: "e2e" };
const made = spawnSync(exe, ["create-user", "owner@example.test", "Olga Owner"], { env, input: "owner test password\n", encoding: "utf8" });
if (made.status !== 0) throw new Error(`create-user failed: ${made.stderr}`);
// The log is needed by the test of the setup link.
const log = openSync(join(tmpdir(), `fleet-e2e-${process.env.E2E_PORT}.log`), "w");
const server = spawn(exe, ["serve"], { env, stdio: ["ignore", log, "inherit"] });
const stop = () => server.kill();
process.on("SIGTERM", stop);
process.on("SIGINT", stop);
server.on("exit", (code) => {
  try {
    rmSync(dir, { recursive: true, force: true });
  } catch {
    // The operating system cleans its temporary directory.
  }
  process.exit(code ?? 0);
});
