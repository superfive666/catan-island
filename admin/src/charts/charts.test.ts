// F-07 bar, F-08 line, F-09 donut, F-10 matrix renderers (docs/ADMIN-DESIGN.md §12.2).
import { describe, expect, it } from "vitest";
import { allAttributes } from "../test/fake.ts";
import { barChart } from "./bar.ts";
import { donut } from "./donut.ts";
import { lineChart } from "./line.ts";
import { matrix } from "./matrix.ts";
import { M } from "./core.ts";

const FRAME = { width: 600, height: 240 };
const noNaN = (svg: Element): void => {
  for (const v of allAttributes(svg)) expect(v).not.toMatch(/NaN|Infinity|undefined/);
};

describe("F-07 bar chart", () => {
  it("draws N bars with heights proportional to the values", () => {
    const values = [10, 20, 40, 5];
    const out = barChart({
      ...FRAME,
      label: "test",
      categories: ["a", "b", "c", "d"],
      series: [{ key: "v", label: "V", color: "gold", values }],
    });
    const bars = [...out.svg.querySelectorAll(".bar")];
    expect(bars).toHaveLength(4);
    const hs = bars.map((b) => Number(b.getAttribute("data-h")));
    const unit = (hs[2] ?? 0) / 40;
    values.forEach((v, i) => expect(Math.abs((hs[i] ?? 0) - v * unit)).toBeLessThanOrEqual(0.5));
    expect(out.empty).toBe(false);
    noNaN(out.svg);
  });

  it("all-zero data → baseline bars, empty overlay, no NaN", () => {
    const out = barChart({
      ...FRAME,
      label: "test",
      categories: ["a", "b", "c"],
      series: [{ key: "v", label: "V", color: "gold", values: [0, 0, 0] }],
      expected: [0, 0, 0],
    });
    expect(out.empty).toBe(true);
    expect(out.count).toBe(0);
    expect(out.svg.querySelector(".empty-overlay, .chart-empty")).not.toBeNull();
    for (const b of out.svg.querySelectorAll(".bar")) expect(Number(b.getAttribute("data-h"))).toBe(0);
    noNaN(out.svg);
  });

  it("garbage values never leak NaN", () => {
    const out = barChart({
      ...FRAME,
      label: "test",
      categories: ["a", "b"],
      series: [{ key: "v", label: "V", color: "gold", values: [Number.NaN, Number.POSITIVE_INFINITY] }],
    });
    noNaN(out.svg);
  });
});

describe("F-08 line chart", () => {
  const series = (n: number) => [
    {
      key: "a",
      label: "A",
      color: "gold" as const,
      values: Array.from({ length: n }, (_, i) => (i * 7) % 13),
      area: true,
    },
  ];

  it.each([1, 366])("%d points render valid paths", (n) => {
    const out = lineChart({
      ...FRAME,
      label: "t",
      labels: Array.from({ length: n }, (_, i) => `d${i}`),
      series: series(n),
    });
    noNaN(out.svg);
    expect(out.svg.querySelectorAll(n === 1 ? ".point" : ".line")).toHaveLength(1);
  });

  it("the tooltip picks the nearest point", () => {
    const out = lineChart({ ...FRAME, label: "t", labels: ["a", "b", "c", "d"], series: series(4) });
    const x2 = out.anchor(2).x;
    const x3 = out.anchor(3).x;
    expect(out.nearest(x2 + (x3 - x2) * 0.4)).toBe(2);
    expect(out.nearest(x2 + (x3 - x2) * 0.6)).toBe(3);
    expect(out.nearest(-1000)).toBe(0);
    expect(out.tip(2).title).toBe("c");
  });

  it("stacked and empty data stay finite", () => {
    const out = lineChart({
      ...FRAME,
      label: "t",
      labels: ["a", "b"],
      stacked: true,
      series: [
        { key: "a", label: "A", color: "gold", values: [0, 0] },
        { key: "b", label: "B", color: "lagoon", values: [0, 0] },
      ],
    });
    expect(out.empty).toBe(true);
    noNaN(out.svg);
  });
});

describe("F-09 donut", () => {
  const seg = (values: number[]) =>
    values.map((value, i) => ({ key: `k${i}`, label: `K${i}`, color: "gold" as const, value }));
  const spans = (svg: Element): number[] =>
    [...svg.querySelectorAll(".arc")].map((a) => Number(a.getAttribute("data-a1")) - Number(a.getAttribute("data-a0")));

  it("arcs cover 360° within 0.01", () => {
    const out = donut({ ...FRAME, label: "t", segments: seg([3, 1, 7, 2]) });
    const total = spans(out.svg).reduce((a, v) => a + v, 0);
    expect(Math.abs(total - 360)).toBeLessThan(0.01);
    noNaN(out.svg);
  });

  it("one non-zero segment is a full ring", () => {
    const out = donut({ ...FRAME, label: "t", segments: seg([0, 5, 0]) });
    expect(spans(out.svg)).toEqual([360]);
    expect(out.svg.querySelector("circle.arc")).not.toBeNull();
  });

  it("total 0 is the empty state", () => {
    const out = donut({ ...FRAME, label: "t", segments: seg([0, 0]) });
    expect(out.empty).toBe(true);
    expect(out.svg.querySelectorAll(".arc")).toHaveLength(0);
    noNaN(out.svg);
  });
});

describe("F-10 matrix", () => {
  const RES = ["brick", "lumber", "wool", "grain", "ore"];
  const opacity = (svg: Element): number[] =>
    [...svg.querySelectorAll(".cell-bg")].map((c) =>
      c.classList.contains("cell-zero") ? 0 : Number(c.getAttribute("fill-opacity")),
    );

  it("25 cells, the max is the strongest, labels in resource order", () => {
    const values = RES.map((_, r) => RES.map((__, c) => (r === 3 && c === 1 ? 50 : r + c)));
    const out = matrix({ ...FRAME, label: "t", rows: RES, cols: RES, values });
    expect(out.svg.querySelectorAll(".cell")).toHaveLength(25);
    const ops = opacity(out.svg);
    expect(ops.indexOf(Math.max(...ops))).toBe(3 * 5 + 1);
    const labels = [...out.svg.querySelectorAll(".matrix-label text")].map((t) => t.textContent);
    expect(labels.slice(0, 5)).toEqual(RES);
    expect(labels.slice(5)).toEqual(RES);
    noNaN(out.svg);
  });

  it("all-zero is neutral", () => {
    const out = matrix({ ...FRAME, label: "t", rows: RES, cols: RES, values: RES.map(() => RES.map(() => 0)) });
    expect(out.empty).toBe(true);
    for (const c of out.svg.querySelectorAll(".cell-bg")) expect(c.classList.contains("cell-zero")).toBe(true);
    noNaN(out.svg);
  });
});

it("margins are positive", () => expect(M.left).toBeGreaterThan(0));
