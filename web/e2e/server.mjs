// Starts a server with an empty, temporary database for the browser tests.
import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

// On Windows the server is stopped without a chance to clean up, so older runs are removed here.
for (const name of readdirSync(tmpdir())) {
  const old = join(tmpdir(), name);
  if (/^fleet-(e2e|agent)-\w{6}$/.test(name) && Date.now() - statSync(old).mtimeMs > 3_600_000) rmSync(old, { recursive: true, force: true });
}

const exe = resolve("..", "bin", process.platform === "win32" ? "server.exe" : "server");
const dir = mkdtempSync(join(tmpdir(), "fleet-e2e-"));
const env = { ...process.env, PB_DATA_DIR: dir, APP_PUBLIC_DIR: resolve("dist"), APP_HTTP_ADDR: `127.0.0.1:${process.env.E2E_PORT}`, APP_PUBLIC_URL: `http://localhost:${process.env.E2E_PORT}` };
const made = spawnSync(exe, ["create-user", "owner@example.test", "Olga Owner"], { env, input: "owner test password\n", encoding: "utf8" });
if (made.status !== 0) throw new Error(`create-user failed: ${made.stderr}`);
const server = spawn(exe, ["serve"], { env, stdio: "inherit" });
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
