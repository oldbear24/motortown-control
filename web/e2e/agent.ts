import { type ChildProcess, spawn, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const exe = resolve("..", "bin", process.platform === "win32" ? "agent.exe" : "agent");

const fixture = resolve("..", "bin", process.platform === "win32" ? "telemetry-fixture.exe" : "telemetry-fixture");

/** Runs the real agent program with its own data directory. */
export class TestAgent {
  private readonly dir = mkdtempSync(join(tmpdir(), "fleet-agent-"));
  private process: ChildProcess | null = null;
  private game: ChildProcess | null = null;
  private readonly env = { ...process.env, MTFLEET_AGENT_DIR: this.dir, MTFLEET_INSECURE_CREDENTIALS: "1" };

  pair(server: string, name: string, code: string): void {
    const r = spawnSync(exe, ["pair", "--server", server, "--name", name], { env: this.env, input: `${code}\n`, encoding: "utf8" });
    if (r.status !== 0) throw new Error(`pairing failed: ${r.stderr}`);
    if (r.stdout.includes("mtfa_") || r.stderr.includes("mtfa_")) throw new Error("the agent printed its credential");
  }
  start(vehicle: number): void {
    this.process = spawn(exe, ["run", "--demo", "--vehicle", String(vehicle)], { env: this.env, stdio: "ignore" });
  }
  /** Receives native packets of a simulated game that runs far away from the world's origin. */
  startNative(port: number, offset: number): void {
    const set = spawnSync(exe, ["set", "port", String(port)], { env: this.env, encoding: "utf8" });
    if (set.status !== 0) throw new Error(`setting the port failed: ${set.stderr}`);
    this.process = spawn(exe, ["run"], { env: this.env, stdio: "ignore" });
    this.game = spawn(fixture, ["--target", `127.0.0.1:${port}`, "--duration", "80s", "--offset", String(offset)], { stdio: "ignore" });
  }
  async stop(): Promise<void> {
    this.game?.kill();
    const p = this.process;
    this.process = null;
    if (p && p.exitCode === null) {
      const gone = new Promise((done) => p.once("exit", done));
      p.kill();
      await gone;
    }
  }
  async dispose(): Promise<void> {
    await this.stop();
    rmSync(this.dir, { recursive: true, force: true, maxRetries: 5 });
  }
}
