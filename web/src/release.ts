/** Mirrors components.schemas.AppRelease in contracts/openapi.yaml. */
export interface AppRelease {
  version_name: string;
  version_code: number;
  sha256: string;
  size_bytes: number;
  url: string;
}

/** Default APK location (served by the Go server); override at build time with VITE_APK_URL. */
export const DEFAULT_APK_URL = "/download/catan-island.apk";
export const RELEASE_ENDPOINT = "/api/v1/app/latest";

const VERSION_RE = /^[0-9A-Za-z][0-9A-Za-z.+_-]{0,31}$/;
const SHA256_RE = /^[0-9a-f]{64}$/;
const MAX_APK_BYTES = 1 << 30;

/**
 * Resolves the download link. Only root-relative paths and https URLs are accepted, so a mistyped build variable can
 * never yield a `javascript:` or protocol-relative link; anything else falls back to the default.
 */
export function apkUrl(raw: string | undefined): string {
  const v = raw?.trim() ?? "";
  if (v.includes("\\")) return DEFAULT_APK_URL; // browsers read "/\host" as protocol-relative
  if (/^\/(?!\/)/.test(v)) return v;
  try {
    if (new URL(v).protocol === "https:") return v;
  } catch {
    // not an absolute URL
  }
  return DEFAULT_APK_URL;
}

/** Validates an untrusted /app/latest body; null for anything that does not match the contract. */
export function parseRelease(body: unknown): AppRelease | null {
  if (typeof body !== "object" || body === null) return null;
  const r = body as Record<string, unknown>;
  const { version_name, version_code, sha256, size_bytes, url } = r;
  if (typeof version_name !== "string" || !VERSION_RE.test(version_name)) return null;
  if (typeof version_code !== "number" || !Number.isInteger(version_code) || version_code < 1) return null;
  if (typeof sha256 !== "string" || !SHA256_RE.test(sha256)) return null;
  if (typeof size_bytes !== "number" || !Number.isInteger(size_bytes) || size_bytes < 1) return null;
  if (size_bytes > MAX_APK_BYTES || typeof url !== "string") return null;
  return { version_name, version_code, sha256, size_bytes, url };
}

/** Decimal units, as Android's Files app shows them: "8.4 MB", "640 kB". */
export function formatSize(bytes: number): string {
  const kb = Math.max(1, Math.round(bytes / 1000));
  return kb < 1000 ? `${kb} kB` : `${(bytes / 1_000_000).toFixed(1)} MB`;
}

/** The line under the download button; the APK is still linked when no release metadata is available. */
export function releaseLine(release: AppRelease | null): string {
  return release
    ? `Version ${release.version_name} · ${formatSize(release.size_bytes)} · Android 8+`
    : "Android 8+ · release coming soon";
}

/** Fetches release metadata; every failure (404, network, timeout, bad body) degrades to null. */
export async function fetchRelease(fetcher: typeof fetch, timeoutMs = 6000): Promise<AppRelease | null> {
  try {
    const res = await fetcher(RELEASE_ENDPOINT, {
      headers: { Accept: "application/json" },
      signal: AbortSignal.timeout(timeoutMs),
    });
    return res.ok ? parseRelease(await res.json()) : null;
  } catch {
    return null;
  }
}
