import { TransportError } from "./errors.js";

export interface HttpResponse<T = unknown> {
  status: number;
  body: T | undefined;
}

export interface HttpOptions {
  fetch: typeof fetch;
  timeoutMs: number;
}

/**
 * Send a request and read a JSON body. Throws `TransportError` only when no
 * HTTP answer arrived (offline, DNS, TLS, timeout); any HTTP status is returned.
 */
export async function requestJson<T>(
  opts: HttpOptions,
  url: string,
  init: { method: "GET" | "POST"; headers?: Record<string, string>; form?: Record<string, string> },
): Promise<HttpResponse<T>> {
  const controller = typeof AbortController === "function" ? new AbortController() : undefined;
  const timer = controller ? setTimeout(() => controller.abort(), opts.timeoutMs) : undefined;
  const headers: Record<string, string> = { Accept: "application/json", ...init.headers };
  let body: string | undefined;
  if (init.form) {
    headers["Content-Type"] = "application/x-www-form-urlencoded";
    body = formEncode(init.form);
  }
  let response: Response;
  try {
    response = await opts.fetch(url, { method: init.method, headers, body, signal: controller?.signal });
  } catch (cause) {
    throw new TransportError(`Request to ${url} failed`, { cause });
  } finally {
    if (timer !== undefined) clearTimeout(timer);
  }
  let parsed: T | undefined;
  try {
    const text = await response.text();
    parsed = text ? (JSON.parse(text) as T) : undefined;
  } catch {
    parsed = undefined;
  }
  return { status: response.status, body: parsed };
}

export function formEncode(values: Record<string, string>): string {
  return Object.entries(values)
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
    .join("&");
}

export function trimSlash(url: string): string {
  return url.replace(/\/+$/, "");
}
