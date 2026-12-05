export const clamp = (v: number, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, v));
export const lerp = (a: number, b: number, p: number) => a + (b - a) * p;

export const ease = {
  linear: (p: number) => p,
  inOut: (p: number) => (p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2),
  out: (p: number) => 1 - Math.pow(1 - p, 3),
  in: (p: number) => p * p * p,
  back: (p: number) => {
    const c = 1.4;
    return 1 + (c + 1) * Math.pow(p - 1, 3) + c * Math.pow(p - 1, 2);
  },
};

// Progress of a change that starts at `start` and lasts `dur` seconds,
// seen at time t: 0 before, 1 after.
export function ramp(t: number, start: number, dur: number, curve: (p: number) => number = ease.inOut) {
  if (dur <= 0) return t >= start ? 1 : 0;
  return curve(clamp((t - start) / dur));
}

// Visible from `start` to `end`, fading in and out over `fade` seconds.
export function window(t: number, start: number, end: number, fade = 0.35) {
  return Math.min(ramp(t, start, fade, ease.out), 1 - ramp(t, end - fade, fade, ease.in));
}

export type Pt = { x: number; y: number };
export const mixPt = (a: Pt, b: Pt, p: number): Pt => ({ x: lerp(a.x, b.x, p), y: lerp(a.y, b.y, p) });

// Camera keyframes: the camera holds a view until the next key starts
// moving towards it.
export type View = { x: number; y: number; zoom: number };
export type CamKey = { at: number; dur: number; view: View };
// The point the camera moves to travels on a straight line across the
// screen while the zoom changes by a constant ratio per frame, so a
// zoom into one box does not sweep large copies of its neighbours
// across the screen on the way.
export function camera(t: number, keys: CamKey[], screen = { w: 1920, h: 1080 }): View {
  let v = keys[0].view;
  const cx = screen.w / 2, cy = screen.h / 2;
  for (const k of keys) {
    const p = ramp(t, k.at, k.dur);
    if (p <= 0) break;
    const target = k.view;
    const sx0 = (target.x - v.x) * v.zoom + cx;
    const sy0 = (target.y - v.y) * v.zoom + cy;
    const zoom = v.zoom * Math.pow(target.zoom / v.zoom, p);
    const sx = lerp(sx0, cx, p), sy = lerp(sy0, cy, p);
    v = { x: target.x - (sx - cx) / zoom, y: target.y - (sy - cy) / zoom, zoom };
  }
  return v;
}
