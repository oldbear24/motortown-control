import PocketBase, { BaseAuthStore, ClientResponseError, type RecordModel } from "pocketbase";

export const pb = new PocketBase(window.location.origin);
pb.autoCancellation(false);

const prefix = "/api/fleet/v1";
const refreshKey = "fleet.session";

/** Renews the sign-in once a day, so that people who use the app stay signed in. */
export async function keepSignedIn(now = Date.now()): Promise<void> {
  if (!pb.authStore.isValid || now - Number(localStorage.getItem(refreshKey) ?? 0) < 86_400_000) return;
  localStorage.setItem(refreshKey, String(now));
  try {
    await pb.collection("users").authRefresh();
  } catch (e) {
    // The account was removed or its password was changed. Other failures are temporary.
    if (e instanceof ClientResponseError && [401, 403, 404].includes(e.status)) pb.authStore.clear();
  }
}


export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code: string,
    readonly requestId: string,
  ) {
    super(message);
  }
}

async function request(method: string, path: string, body?: unknown): Promise<Response> {
  const file = body instanceof Blob;
  const headers: Record<string, string> = {};
  if (pb.authStore.isValid) headers.Authorization = `Bearer ${pb.authStore.token}`;
  if (body !== undefined) headers["Content-Type"] = file ? "application/octet-stream" : "application/json";
  let res: Response;
  try {
    res = await fetch(prefix + path, { method, headers, body: body === undefined ? undefined : file ? body : JSON.stringify(body) });
  } catch {
    throw new ApiError("The server cannot be reached. Check your connection.", 0, "offline", "");
  }
  if (res.ok) return res;
  const error = (await res.json().catch(() => ({}))) as { code?: string; message?: string; requestId?: string };
  if (res.status === 401 && pb.authStore.isValid && error.code === "unauthorized") pb.authStore.clear();
  throw new ApiError(error.message || `The server answered with status ${res.status}.`, res.status, error.code ?? "", error.requestId ?? "");
}

interface AuthResponse {
  token: string;
  record: RecordModel;
}

function signedIn(r: AuthResponse): void {
  localStorage.setItem(refreshKey, String(Date.now()));
  pb.authStore.save(r.token, r.record);
}

/** The administrator has to choose a name before a profile can be created. */
export class ProfileNeeded extends Error {}

/**
 * Signs in with e-mail and password. Administrators may use the same form: they receive
 * their ordinary profile, and the administrator token is forgotten at once.
 */
export async function signIn(email: string, password: string, profileName?: string): Promise<void> {
  const identity = email.trim();
  const wrong = (e: unknown) => e instanceof ClientResponseError && e.status === 400;
  try {
    if (profileName === undefined) {
      signedIn(await pb.collection("users").authWithPassword(identity, password));
      return;
    }
  } catch (e) {
    if (!wrong(e)) throw e;
  }
  const admin = new PocketBase(window.location.origin, new BaseAuthStore());
  try {
    await admin.collection("_superusers").authWithPassword(identity, password);
  } catch (e) {
    if (wrong(e)) throw new Error("The e-mail address or password is wrong.", { cause: e });
    if (e instanceof ClientResponseError && e.status === 401) throw new Error("This administrator uses a second factor. Sign in at /_/ and create an ordinary account there.", { cause: e });
    throw e;
  }
  const res = await fetch(`${prefix}/superuser/profile`, { method: "POST", headers: { "Content-Type": "application/json", Authorization: `Bearer ${admin.authStore.token}` }, body: JSON.stringify({ name: profileName ?? "" }) });
  const body = (await res.json()) as AuthResponse & { code?: string; message?: string };
  if (body.code === "profile_needed") throw new ProfileNeeded();
  if (!res.ok) throw new Error(body.message ?? "Signing in failed.");
  signedIn(body);
}

/** Opens Discord in a small window. The invitation lets a closed server accept a new account. */
export async function signInWithDiscord(invitation?: string): Promise<void> {
  signedIn(await pb.collection("users").authWithOAuth2({ provider: "discord", createData: invitation ? { invitation } : {} }));
}

export async function setUpServer(code: string, account: { email: string; name: string; password: string }): Promise<void> {
  signedIn(await call<AuthResponse>("POST", "/setup", { code, ...account }));
}

export interface ServerConfig {
  version: string;
  schemaVersion: number;
  allowRegistration: boolean;
  agentDownload: boolean;
  discord: boolean;
  discordSignup: boolean;
  setupNeeded: boolean;
}

export async function call<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await request(method, path, body);
  return (res.status === 204 ? undefined : await res.json()) as T;
}

export function query(params: Record<string, string | number | undefined>): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== "") q.set(k, String(v));
  return q.size ? `?${q}` : "";
}

/** Downloads through fetch because a plain link cannot carry the sign-in token. */
export async function download(path: string, filename: string): Promise<void> {
  saveBlob(await (await request("GET", path)).blob(), filename);
}

export function saveBlob(blob: Blob, filename: string): void {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
}

/** Turns any failure into a sentence for the user. */
export function errorText(error: unknown): string {
  if (error instanceof ClientResponseError) {
    if (error.status === 0) return "The server cannot be reached. Check your connection.";
    const fields = Object.entries((error.response.data ?? {}) as Record<string, { message?: string }>)
      .map(([name, e]) => (e.message ? `${name}: ${e.message}` : ""))
      .filter(Boolean);
    if (fields.length) return fields.join(" ");
    if (error.status === 403 || error.status === 404) return "You cannot change this, or it no longer exists.";
    if (error.status === 429) return "Too many attempts. Wait a minute and try again.";
    return error.response.message || "The request failed.";
  }
  if (error instanceof ApiError) return error.requestId && error.status >= 500 ? `${error.message} (${error.requestId})` : error.message;
  return error instanceof Error ? error.message : "Something went wrong.";
}
