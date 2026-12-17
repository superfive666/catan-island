import { describe, expect, it } from "vitest";
import {
  apkUrl,
  DEFAULT_APK_URL,
  fetchRelease,
  formatSize,
  parseRelease,
  RELEASE_ENDPOINT,
  releaseLine,
} from "./release";

const valid = {
  version_name: "0.1.0",
  version_code: 1,
  sha256: "9f2b6c0e4d1a8b7c3e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5",
  size_bytes: 8421376,
  url: "/download/catan-island.apk",
};

describe("apkUrl", () => {
  it.each([
    [undefined, DEFAULT_APK_URL],
    ["  ", DEFAULT_APK_URL],
    ["/files/c.apk", "/files/c.apk"],
    [" https://cdn.example/c.apk ", "https://cdn.example/c.apk"],
    ["http://cdn.example/c.apk", DEFAULT_APK_URL],
    ["//evil.example/c.apk", DEFAULT_APK_URL],
    ["/\\evil.example/c.apk", DEFAULT_APK_URL],
    ["javascript:alert(1)", DEFAULT_APK_URL],
    ["c.apk", DEFAULT_APK_URL],
  ])("%s -> %s", (input, want) => {
    expect(apkUrl(input)).toBe(want);
  });
});

describe("parseRelease", () => {
  it("accepts the contract example", () => {
    expect(parseRelease(valid)).toEqual(valid);
  });
  it.each([
    null,
    "x",
    { ...valid, sha256: "ABC" },
    { ...valid, version_code: 0 },
    { ...valid, size_bytes: 1.5 },
    { ...valid, version_name: "<b>1</b>" },
    { ...valid, url: 3 },
  ])("rejects %j", (body) => {
    expect(parseRelease(body)).toBeNull();
  });
});

describe("formatSize", () => {
  it.each([
    [640_000, "640 kB"],
    [8_421_376, "8.4 MB"],
    [1, "1 kB"],
  ])("%d -> %s", (bytes, want) => {
    expect(formatSize(bytes)).toBe(want);
  });
});

describe("releaseLine", () => {
  it("shows version and size", () => {
    expect(releaseLine(valid)).toBe("Version 0.1.0 · 8.4 MB · Android 8+");
  });
  it("still names the platform without a release", () => {
    expect(releaseLine(null)).toBe("Android 8+ · release coming soon");
  });
});

describe("fetchRelease", () => {
  const respond = (status: number, body: unknown): typeof fetch =>
    (async (input: RequestInfo | URL) => {
      expect(String(input)).toBe(RELEASE_ENDPOINT);
      return new Response(JSON.stringify(body), { status });
    }) as typeof fetch;

  it("returns the release", async () => {
    expect(await fetchRelease(respond(200, valid))).toEqual(valid);
  });
  it("degrades on 404, bad bodies and network errors", async () => {
    expect(await fetchRelease(respond(404, { error: {} }))).toBeNull();
    expect(await fetchRelease(respond(200, { nope: true }))).toBeNull();
    expect(await fetchRelease((async () => Promise.reject(new Error("offline"))) as typeof fetch)).toBeNull();
  });
});
