// F-30 motion pass (docs/ADMIN-DESIGN.md §18 M-1): spring math, keyframe geometry, particle bounds and the
// reduced-motion branches of every DOM helper.
import { readFileSync } from "node:fs";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  beam,
  installFx,
  islandOpen,
  jellyPress,
  jellyRelease,
  liquidDrop,
  recentPointer,
  restack,
  ripple,
  unfold,
} from "./fx.ts";
import {
  islandFrames,
  jellyFrames,
  revealFrames,
  revealRadius,
  squashFor,
  stackOffsets,
  stretchEdges,
  stretchFrames,
} from "./frames.ts";
import { DISSOLVE, canvasPad, dissolve, dissolveMs, gridStep, particleAt, seedParticles } from "./particles.ts";
import { JELLY, LEAD, SOFT, TRAIL, springAt, springDuration, springLinear, springSamples } from "./spring.ts";

const peak = (s: typeof JELLY): number => Math.max(...springSamples(s, 400));
const scaleOf = (f: Keyframe): [number, number] => String(f.scale).split(" ").map(Number) as [number, number];

function motion(reduce: boolean): void {
  vi.stubGlobal("matchMedia", (q: string) => ({ matches: reduce && q.includes("reduce"), media: q }) as MediaQueryList);
}

afterEach(() => {
  vi.unstubAllGlobals();
  document.body.replaceChildren();
});

describe("F-30 springs", () => {
  it("starts at 0, settles at 1, and JELLY overshoots far more than SOFT", () => {
    for (const s of [JELLY, SOFT, LEAD, TRAIL]) {
      expect(springAt(s, 0)).toBe(0);
      expect(Math.abs(1 - springAt(s, springDuration(s) / 1000))).toBeLessThan(0.003);
    }
    expect(peak(JELLY)).toBeGreaterThan(1.2);
    expect(peak(SOFT)).toBeGreaterThan(1);
    expect(peak(SOFT)).toBeLessThan(1.08);
    expect(peak(LEAD)).toBeLessThan(1.02);
  });

  it("settle durations stay in the quick range", () => {
    expect(springDuration(JELLY)).toBeLessThanOrEqual(1000);
    expect(springDuration(SOFT)).toBeLessThanOrEqual(600);
  });

  it("tokens.css carries the generated linear() easings", () => {
    const flat = (t: string): string => t.replace(/\s+/g, "");
    const css = flat(readFileSync("src/styles/tokens.css", "utf8"));
    expect(css).toContain(flat(`--spring: ${springLinear(JELLY)};`));
    expect(css).toContain(flat(`--spring-ms: ${springDuration(JELLY)}ms;`));
    expect(css).toContain(flat(`--spring-soft: ${springLinear(SOFT)};`));
    expect(css).toContain(flat(`--spring-soft-ms: ${springDuration(SOFT)}ms;`));
  });
});

describe("F-30 keyframes", () => {
  it("jelly: squash first, rest last, axes overshoot in counter-phase", () => {
    const sq = squashFor(40, 36);
    const { frames } = jellyFrames(sq);
    expect(scaleOf(frames[0]!)).toEqual([Number(sq[0].toFixed(4)), Number(sq[1].toFixed(4))]);
    expect(frames.at(-1)!.scale).toBe("1.0000 1.0000");
    expect(frames.some((f) => scaleOf(f)[0] < 1 && scaleOf(f)[1] > 1)).toBe(true);
  });

  it("squash is bounded for tiny and huge elements", () => {
    for (const [w, h] of [
      [1, 1],
      [36, 36],
      [600, 40],
    ] as const) {
      const [sx, sy] = squashFor(w, h);
      expect(sx).toBeGreaterThan(1);
      expect(sx).toBeLessThanOrEqual(1.06);
      expect(sy).toBeLessThan(1);
      expect(sy).toBeGreaterThanOrEqual(0.9);
    }
    expect(squashFor(600, 40)[0]).toBeLessThan(1.02);
  });

  it("island: starts as the capsule, ends untransformed, height lags width", () => {
    const from = { x: 900, y: 15, w: 150, h: 34 };
    const to = { x: 400, y: 120, w: 600, h: 400 };
    const { frames, duration } = islandFrames(from, to, { lagMs: 80, steps: 40 });
    expect(frames[0]).toEqual({
      transform: "translate(275px, -105px)",
      clipPath: "inset(0px 225px 366px 225px round 17px)",
    });
    expect(frames.at(-1)).toEqual({ transform: "translate(0px, 0px)", clipPath: "inset(0px 0px 0px 0px round 22px)" });
    const at80 = Math.round((80 / duration) * 40);
    const f = frames[at80]!;
    const side = Number(/inset\(0px ([\d.]+)px/.exec(String(f.clipPath))![1]);
    const bottom = Number(/inset\(0px [\d.]+px ([\d.]+)px/.exec(String(f.clipPath))![1]);
    expect(side).toBeLessThan(225);
    expect(bottom).toBeGreaterThan(360);
  });

  it("liquid stretch: lead edge first, wider than either tab mid-flight, exact at the end", () => {
    const from = { x: 0, w: 80 };
    const to = { x: 300, w: 90 };
    const [l, r] = stretchEdges(from, to, 120);
    expect(r - l).toBeGreaterThan(90);
    expect(r).toBeGreaterThan(l + 2);
    const { frames } = stretchFrames(from, to, 600);
    expect(frames[0]!.clipPath).toBe("inset(0px 520px 0px 0px round 6px)");
    expect(frames.at(-1)!.clipPath).toBe("inset(0px 210px 0px 300px round 6px)");
    const [ll, rr] = stretchEdges(to, from, 120);
    expect(ll).toBeLessThan(300);
    expect(rr).toBeGreaterThan(80);
  });

  it("reveal radius reaches the farthest corner", () => {
    expect(revealRadius({ x: 0, y: 0 }, 300, 400)).toBe(500);
    expect(revealRadius({ x: 150, y: 200 }, 300, 400)).toBe(250);
    expect(revealFrames({ x: 10, y: 20 }, 100, 100)[1]!.clipPath).toBe("circle(121px at 10px 20px)");
  });

  it("card stack: collapsed peeks, open spreads by height + gap", () => {
    expect(stackOffsets([60, 80, 70], 8, 10)).toEqual([
      { y: -0, open: -0, scale: 1 },
      { y: -10, open: -68, scale: 0.95 },
      { y: -20, open: -156, scale: 0.9 },
    ]);
  });
});

describe("F-30 particles", () => {
  const solid = (): string => "#fff";

  it("grid step respects the cap", () => {
    for (const [w, h] of [
      [480, 420],
      [380, 64],
      [1, 1],
      [2000, 1000],
    ] as const) {
      const step = gridStep(w, h, DISSOLVE.maxParticles);
      expect(step).toBeGreaterThanOrEqual(2);
      expect(Math.ceil(w / step) * Math.ceil(h / step)).toBeLessThanOrEqual(DISSOLVE.maxParticles);
      expect(seedParticles(w, h, solid).length).toBeLessThanOrEqual(DISSOLVE.maxParticles);
    }
  });

  it("every particle stays on the padded canvas for its whole life", () => {
    const w = 480;
    const h = 420;
    const pad = canvasPad();
    const ps = seedParticles(w, h, solid, () => 0.999);
    for (const p of ps) {
      for (let t = 0; t <= dissolveMs(); t += 20) {
        const st = particleAt(p, t);
        if (!st) continue;
        expect(st.x).toBeGreaterThanOrEqual(-pad.left);
        expect(st.x + p.size).toBeLessThanOrEqual(w + pad.right);
        expect(st.y).toBeGreaterThanOrEqual(-pad.top);
        expect(st.y + p.size).toBeLessThanOrEqual(h + pad.bottom);
        expect(st.alpha).toBeGreaterThan(0);
        expect(st.alpha).toBeLessThanOrEqual(1);
      }
      expect(particleAt(p, dissolveMs())).toBeNull();
    }
  });

  it("detaches right to left and skips transparent samples", () => {
    const ps = seedParticles(
      100,
      10,
      (x) => (x < 50 ? null : "#abc"),
      () => 0.5,
    );
    expect(ps.every((p) => p.x >= 48)).toBe(true);
    const right = ps.reduce((a, b) => (b.x > a.x ? b : a));
    const left = ps.reduce((a, b) => (b.x < a.x ? b : a));
    expect(right.delay).toBeLessThan(left.delay);
    expect(particleAt(right, right.delay - 1)).toBeNull();
    expect(ps.every((p) => p.dx > 0 && p.dy < 0)).toBe(true);
  });
});

describe("F-30 reduced motion and fallbacks", () => {
  function pressable(): HTMLButtonElement {
    const b = document.createElement("button");
    b.className = "btn";
    b.animate = vi.fn(() => ({ cancel: vi.fn(), onfinish: null }) as unknown as Animation);
    document.body.append(b);
    return b;
  }

  it("reduced motion: no jelly, ripple, droplet, island, fold or particles", async () => {
    motion(true);
    const b = pressable();
    jellyPress(b);
    jellyRelease(b);
    ripple(b, 5, 5);
    expect(b.animate).not.toHaveBeenCalled();
    expect(b.querySelector(".ripple-host")).toBeNull();
    const goo = pressable();
    liquidDrop(goo, { x: 0, w: 40 });
    expect(goo.querySelector(".seg-drop")).toBeNull();
    expect(islandOpen(pressable(), b)).toBe(false);
    const d = document.createElement("details");
    unfold(d);
    expect(d.classList.contains("unfolding")).toBe(false);
    expect(await dissolve(b, true)).toBe(false);
  });

  it("full motion: press squashes then springs back, ripple appears and cleans itself up", () => {
    vi.useFakeTimers();
    motion(false);
    const b = pressable();
    jellyPress(b);
    jellyRelease(b);
    expect(b.animate).toHaveBeenCalledTimes(2);
    ripple(b, 5, 5);
    expect(b.querySelector(".ripple-host .ripple")).not.toBeNull();
    vi.advanceTimersByTime(1000);
    expect(b.querySelector(".ripple-host")).toBeNull();
    vi.useRealTimers();
  });

  it("installFx records the press point and delegates to pressables only", () => {
    motion(false);
    const off = installFx();
    const b = pressable();
    const plain = document.createElement("div");
    document.body.append(plain);
    plain.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, clientX: 7, clientY: 9, button: 0 }));
    expect(recentPointer()).toEqual({ x: 7, y: 9 });
    expect(b.animate).not.toHaveBeenCalled();
    b.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, clientX: 3, clientY: 4, button: 0 }));
    expect(b.animate).toHaveBeenCalledTimes(1);
    expect(recentPointer(performance.now() + 5000)).toBeNull();
    expect(document.getElementById("hm-goo")).not.toBeNull();
    off();
  });

  it("beam toggles on and fades out; restack numbers the deck newest first", () => {
    vi.useFakeTimers();
    const el = document.createElement("div");
    beam(el, true);
    expect(el.classList.contains("beam")).toBe(true);
    beam(el, false);
    expect(el.classList.contains("beam-out")).toBe(true);
    vi.advanceTimersByTime(400);
    expect(el.className).toBe("");
    const host = document.createElement("div");
    for (let i = 0; i < 3; i++) host.append(Object.assign(document.createElement("div"), { className: "toast" }));
    restack(host);
    expect([...host.children].map((c) => (c as HTMLElement).dataset.depth)).toEqual(["2", "1", "0"]);
    vi.useRealTimers();
  });
});
