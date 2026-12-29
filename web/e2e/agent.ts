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

  pair(server: string, name: string, code: string, demo = true): void {
    const r = spawnSync(exe, ["pair", "--server", server, "--name", name, ...(demo ? ["--demo"] : [])], { env: this.env, input: `${code}\n`, encoding: "utf8" });
    if (r.status !== 0) throw new Error(`pairing failed: ${r.stderr}`);
    if (r.stdout.includes("mtfa_") || r.stderr.includes("mtfa_")) throw new Error("the agent printed its credential");
  }
  start(vehicle: number): void {
    this.process = spawn(exe, ["run", "--demo", "--vehicle", String(vehicle)], { env: this.env, stdio: "ignore" });
  }
  /** Receives native packets of a simulated game that runs far away from the world's origin. */
  startNative(port: number, offset: number, args: string[] = []): void {
    const set = spawnSync(exe, ["set", "port", String(port)], { env: this.env, encoding: "utf8" });
    if (set.status !== 0) throw new Error(`setting the port failed: ${set.stderr}`);
    this.process = spawn(exe, ["run"], { env: this.env, stdio: "ignore" });
    this.game = spawn(fixture, ["--target", `127.0.0.1:${port}`, "--duration", "80s", "--offset", String(offset), ...args], { stdio: "ignore" });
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

const app = resolve("..", "bin", process.platform === "win32" ? "app.exe" : "app");

/** The Windows app without its window: the same interface, served to the test browser. */
export class TestApp {
  private readonly dir = mkdtempSync(join(tmpdir(), "fleet-agent-"));
  private readonly env = { ...process.env, MTFLEET_AGENT_DIR: this.dir, MTFLEET_INSECURE_CREDENTIALS: "1" };
  private process: ChildProcess | null = null;
  private game: ChildProcess | null = null;
  private output = "";

  constructor(private readonly udp: number) {
    const set = spawnSync(exe, ["set", "port", String(udp)], { env: this.env, encoding: "utf8" });
    if (set.status !== 0) throw new Error(set.stderr);
  }
  async start(): Promise<string> {
    this.output = "";
    this.process = spawn(app, [], { env: this.env, stdio: ["ignore", "pipe", "pipe"] });
    this.process.stdout?.on("data", (d) => (this.output += String(d)));
    this.process.stderr?.on("data", (d) => (this.output += String(d)));
    return this.wait(/READY (\S+)/);
  }
  /** Waits until the app has said a sentence. Without its window it writes instead of speaking. */
  async says(text: string): Promise<void> {
    await this.wait(new RegExp(`(SAY ${text})`));
  }
  /** The address that the app would have opened in the default browser. */
  opened = () => this.wait(/OPEN (\S+)/);
  private async wait(pattern: RegExp): Promise<string> {
    for (let i = 0; i < 100; i++) {
      const m = pattern.exec(this.output);
      if (m?.[1]) return m[1];
      await new Promise((r) => setTimeout(r, 100));
    }
    throw new Error(`the app did not answer: ${this.output}`);
  }
  drive(vehicle: number, args: string[] = []): void {
    this.game = spawn(fixture, ["--target", `127.0.0.1:${this.udp}`, "--duration", "170s", "--offset", "50000", "--vehicle", String(vehicle), ...args], { stdio: "ignore" });
  }
  park(): void {
    this.game?.kill();
    this.game = null;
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
    this.park();
    await this.stop();
    rmSync(this.dir, { recursive: true, force: true, maxRetries: 5 });
  }
}
