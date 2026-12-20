// Scales for the SVG charts (docs/ADMIN-DESIGN.md §10.5): nice 1-2-5 ticks, linear, band, and day-label thinning.
// Every function is total: zero, negative or non-finite inputs never produce NaN.

/** Finite non-negative number or 0. */
export function clean(n: number | null | undefined): number {
  return typeof n === "number" && Number.isFinite(n) ? n : 0;
}

/** Nice ticks from 0 to at least `max`, 1-2-5 steps, 4–6 ticks. max ≤ 0 gives [0, 1] so scales stay finite. */
export function niceTicks(max: number, target = 5): { max: number; ticks: number[] } {
  const m = clean(max);
  if (m <= 0) return { max: 1, ticks: [0, 1] };
  const raw = m / Math.max(1, target - 1);
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 5, 10].map((k) => k * mag).find((st) => m / st <= target) ?? 10 * mag;
  const top = Math.ceil(m / step) * step;
  const ticks: number[] = [];
  for (let v = 0; v <= top + step / 2; v += step) ticks.push(Number(v.toPrecision(12)));
  return { max: top, ticks };
}

/** Linear map from [0, dmax] to [r0, r1]. */
export function linear(dmax: number, r0: number, r1: number): (v: number) => number {
  const d = dmax > 0 ? dmax : 1;
  return (v) => r0 + ((r1 - r0) * clean(v)) / d;
}

/** Band scale: n equal bands over [r0, r1]; `inner` is the fraction of the band a mark uses. */
export function band(
  n: number,
  r0: number,
  r1: number,
  inner = 0.6,
): { x: (i: number) => number; step: number; bw: number } {
  const count = Math.max(1, n);
  const step = (r1 - r0) / count;
  const bw = step * inner;
  return { x: (i) => r0 + step * i + (step - bw) / 2, step, bw };
}

/** Evenly spaced point positions over [r0, r1]; a single point sits in the middle. */
export function points(n: number, r0: number, r1: number): (i: number) => number {
  if (n <= 1) return () => (r0 + r1) / 2;
  return (i) => r0 + ((r1 - r0) * i) / (n - 1);
}

/** Which of n labels to show so that at most `max` appear, always including the last. */
export function thinLabels(n: number, max = 8): number[] {
  if (n <= 0) return [];
  if (n <= max) return Array.from({ length: n }, (_, i) => i);
  const step = Math.ceil(n / max);
  const out: number[] = [];
  for (let i = n - 1; i >= 0; i -= step) out.unshift(i);
  return out;
}

/** Index of the position closest to x. */
export function nearestIndex(positions: number[], x: number): number {
  let best = 0;
  let dist = Infinity;
  positions.forEach((p, i) => {
    const d = Math.abs(p - x);
    if (d < dist) {
      dist = d;
      best = i;
    }
  });
  return best;
}
