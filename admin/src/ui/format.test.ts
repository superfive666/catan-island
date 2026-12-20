// F-05 number, percent and duration formatting (docs/ADMIN-DESIGN.md §12.2).
import { describe, expect, it } from "vitest";
import { DASH, compact, duration, int, pct, signed, truncate } from "./format.ts";

describe("F-05 format", () => {
  it.each([
    [999, "999"],
    [12345, "12.3k"],
    [1234567, "1.23M"],
    [9007199254740991, "9007.2T"],
    [0, "0"],
  ])("compact(%d) = %s", (n, want) => expect(compact(n)).toBe(want));

  it("percent and durations", () => {
    expect(pct(0.1704)).toBe("17.0%");
    expect(duration(3725)).toBe("1h 2m");
    expect(duration(59)).toBe("59s");
  });

  it("null and undefined are an em dash", () => {
    expect(compact(null)).toBe(DASH);
    expect(int(undefined)).toBe(DASH);
    expect(pct(null)).toBe(DASH);
    expect(duration(null)).toBe(DASH);
  });

  it("int groups thousands; signed and truncate", () => {
    expect(int(1234567)).toBe("1,234,567");
    expect(signed(3)).toBe("+3");
    expect(truncate("abcdefgh", 4).length).toBeLessThanOrEqual(4);
  });
});
