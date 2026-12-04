import type { ApiEnvelope } from "./types";

/**
 * Resolve API base URL cleanly for both Next.js SSR (inside Docker network)
 * and Browser/LAN clients.
 */
export function getApiBaseUrl(): string {
  if (typeof window === "undefined") {
    return (
      process.env.INTERNAL_API_URL ??
      process.env.NEXT_PUBLIC_API_URL ??
      "http://localhost:8080/api/v1"
    );
  }
  return process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";
}

export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";

export interface ApiFetchResult<T> {
  status: number;
  envelope: ApiEnvelope<T>;
}

export async function apiFetchWithStatus<T>(
  path: string,
  options?: RequestInit & { idempotencyKey?: string }
): Promise<ApiFetchResult<T>> {
  const headers = new Headers(options?.headers);
  if (!headers.has("Content-Type") && !(typeof FormData !== "undefined" && options?.body instanceof FormData)) {
    headers.set("Content-Type", "application/json");
  }
  if (options?.idempotencyKey) {
    headers.set("Idempotency-Key", options.idempotencyKey);
  }

  const baseUrl = getApiBaseUrl().replace(/\/+$/, "");
  const normalizedPath = path.startsWith("/") ? path : `/${path}`;

  const res = await fetch(`${baseUrl}${normalizedPath}`, {
    credentials: "include",
    ...options,
    headers,
    cache: "no-store",
  });

  const fallbackMeta = { timestamp_wib: new Date().toISOString() };
  try {
    const body = (await res.json()) as ApiEnvelope<T>;
    return { status: res.status, envelope: body };
  } catch {
    return {
      status: res.status,
      envelope: {
        success: false,
        error: {
          code: res.status === 404 ? "ENDPOINT_NOT_READY" : "INVALID_RESPONSE",
          message:
            res.status === 404
              ? "Layanan autentikasi backend belum tersedia di server."
              : "Server mengembalikan respons yang tidak dapat diproses.",
        },
        meta: fallbackMeta,
      },
    };
  }
}

export async function apiFetch<T>(
  path: string,
  options?: RequestInit & { idempotencyKey?: string }
): Promise<ApiEnvelope<T>> {
  const { envelope } = await apiFetchWithStatus<T>(path, options);
  return envelope;
}

/**
 * Format ISO timestamp into WIB (Asia/Jakarta) per URS 2.1.
 */
export function formatWIB(iso?: string | null): string {
  if (!iso) return "Belum tersedia";
  return (
    new Intl.DateTimeFormat("id-ID", {
      timeZone: "Asia/Jakarta",
      dateStyle: "medium",
      timeStyle: "short",
    }).format(new Date(iso)) + " WIB"
  );
}
