import { type ChildProcess, spawn, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const exe = resolve("..", "bin", process.platform === "win32" ? "agent.exe" : "agent");

/** Runs the real agent program with its own data directory. */
export class TestAgent {
  private readonly dir = mkdtempSync(join(tmpdir(), "fleet-agent-"));
  private process: ChildProcess | null = null;
  private readonly env = { ...process.env, MTFLEET_AGENT_DIR: this.dir, MTFLEET_INSECURE_CREDENTIALS: "1" };

  pair(server: string, name: string, code: string): void {
    const r = spawnSync(exe, ["pair", "--server", server, "--name", name], { env: this.env, input: `${code}\n`, encoding: "utf8" });
    if (r.status !== 0) throw new Error(`pairing failed: ${r.stderr}`);
    if (r.stdout.includes("mtfa_") || r.stderr.includes("mtfa_")) throw new Error("the agent printed its credential");
  }
  start(vehicle: number): void {
    this.process = spawn(exe, ["run", "--demo", "--vehicle", String(vehicle)], { env: this.env, stdio: "ignore" });
  }
  async stop(): Promise<void> {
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
