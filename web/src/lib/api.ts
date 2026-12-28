import PocketBase, { ClientResponseError } from "pocketbase";

export const pb = new PocketBase(window.location.origin);
pb.autoCancellation(false);

const prefix = "/api/fleet/v1";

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
  const headers: Record<string, string> = {};
  if (pb.authStore.isValid) headers.Authorization = `Bearer ${pb.authStore.token}`;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  let res: Response;
  try {
    res = await fetch(prefix + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError("The server cannot be reached. Check your connection.", 0, "offline", "");
  }
  if (res.ok) return res;
  const error = (await res.json().catch(() => ({}))) as { code?: string; message?: string; requestId?: string };
  if (res.status === 401 && pb.authStore.isValid && error.code === "unauthorized") pb.authStore.clear();
  throw new ApiError(error.message || `The server answered with status ${res.status}.`, res.status, error.code ?? "", error.requestId ?? "");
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
