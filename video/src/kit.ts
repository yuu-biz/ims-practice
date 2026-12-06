import { ramp, type Pt } from './anim.ts';
import { Draw, H, W, type MsgKind } from './draw.ts';
import { anchors, drawLinks, drawNode, miniArea, node, type NodeLook } from './map.ts';
import type { Role } from './theme.ts';

export type Beats = Record<string, number>;
export type SceneCtx = { d: Draw; t: number; b: Beats; dur: number };
export type SceneDraw = (s: SceneCtx) => void;

export type Chip = { label: string; role: Role; alpha?: number; lock?: boolean; outline?: boolean };

export const SHELF_SCALE = 0.74;

// Values a node keeps, in a row on top of its box.
export function shelf(d: Draw, id: string, chips: Chip[], o: { y?: number; scale?: number } = {}) {
  const n = node(d.topo, id);
  const sc = o.scale ?? SHELF_SCALE;
  const gap = 12;
  const widths = chips.map((c) => d.measure(c.label, 34 * sc, true, true) + 52 * sc + (c.lock ? 34 * sc : 0));
  const total = widths.reduce((a, b) => a + b, 0) + gap * (chips.length - 1);
  let x = n.x - total / 2;
  const y = o.y ?? n.y - n.h / 2 - 40;
  chips.forEach((c, i) => {
    d.chip(x, y, c.label, c.role, { scale: sc, alpha: c.alpha, lock: c.lock, outline: c.outline, align: 'left' });
    x += widths[i] + gap;
  });
}

// Where the i-th of `count` chips sits on a node's shelf, for chips that
// fly in and land there.
export function shelfSlot(d: Draw, id: string, labels: string[], i: number, o: { y?: number; scale?: number } = {}): Pt {
  const n = node(d.topo, id);
  const sc = o.scale ?? SHELF_SCALE;
  const gap = 12;
  const widths = labels.map((l) => d.measure(l, 34 * sc, true, true) + 52 * sc);
  const total = widths.reduce((a, b) => a + b, 0) + gap * (labels.length - 1);
  let x = n.x - total / 2;
  for (let k = 0; k < i; k++) x += widths[k] + gap;
  return { x: x + widths[i] / 2, y: o.y ?? n.y - n.h / 2 - 40 };
}

export function map(d: Draw, looks: Partial<Record<string, NodeLook>> = {}, o: { links?: number; protectedLink?: number } = {}) {
  drawLinks(d, o.links ?? 1, o.protectedLink ?? 0);
  for (const [id, n] of Object.entries(d.topo.nodes)) drawNode(d, n, looks[id] ?? {});
}

// A small copy of the map, so a close-up still says where we are.
export function miniMap(d: Draw, x: number, y: number, scale: number, here: string[], alpha = 1, extra?: (d: Draw) => void) {
  d.withAlpha(alpha, () => {
    const { ctx } = d;
    const area = miniArea(d.topo);
    d.panel(x - 14, y - 14, area.w * scale + 28, area.h * scale + 28, { fill: d.c('panel'), edge: d.c('panelEdge'), lw: 2, r: 12 });
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(scale, scale);
    ctx.translate(-area.x, -area.y);
    drawLinks(d, 1);
    for (const [id, n] of Object.entries(d.topo.nodes)) {
      const on = here.includes(id);
      d.panel(n.x - n.w / 2, n.y - n.h / 2, n.w, n.h, { fill: on ? d.c('focus') : d.c('panel'), edge: on ? d.c('focus') : d.c('panelEdge'), lw: 10, r: 24 });
      d.text(n.name, n.x, n.y, { size: 70, bold: true, mono: true, align: 'center', color: on ? d.c('panel') : d.c('inkSoft') });
    }
    extra?.(d);
    ctx.restore();
  });
}

export function header(d: Draw, chapterIndex: number, chapters: string[], title: string, alpha = 1) {
  d.withAlpha(alpha, () => {
    d.text(title, 64, 62, { size: 36, bold: true, role: 'inkSoft' });
    const n = chapters.length;
    const gap = 30;
    const x0 = W - 64 - (n - 1) * gap;
    for (let i = 0; i < n; i++) {
      const x = x0 + i * gap;
      const { ctx } = d;
      ctx.beginPath();
      ctx.arc(x, 62, i === chapterIndex ? 10 : 7, 0, Math.PI * 2);
      ctx.fillStyle = i < chapterIndex ? d.c('inkSoft') : i === chapterIndex ? d.c('focus') : d.c('panelEdge');
      ctx.fill();
    }
  });
}

export function caption(d: Draw, text: string, alpha: number) {
  if (alpha <= 0.001 || !text) return;
  const size = 50;
  const w = d.measure(text, size, true) + 96;
  const lines = text.split('\n').length;
  const h = lines * size * 1.35 + 44;
  const y = H - 60 - h / 2;
  d.withAlpha(alpha, () => {
    d.panel(W / 2 - w / 2, y - h / 2, w, h, { fill: d.c('captionBg'), lw: 0, r: 16 });
    d.text(text, W / 2, y + 2, { size, bold: true, color: d.c('captionInk'), align: 'center' });
  });
}

// A label that points at something, for naming a value or a step at the
// moment it matters.
export function callout(d: Draw, text: string, at: Pt, to: Pt | null, o: { size?: number; role?: Role; alpha?: number; bold?: boolean } = {}) {
  const size = o.size ?? 34;
  const w = d.measure(text, size, o.bold ?? true) + 40;
  const lines = text.split('\n').length;
  const h = lines * size * 1.35 + 22;
  d.withAlpha(o.alpha ?? 1, () => {
    if (to) d.line(at, to, { color: d.c(o.role ?? 'focus'), lw: 3 });
    d.panel(at.x - w / 2, at.y - h / 2, w, h, { fill: d.c('panel'), edge: d.c(o.role ?? 'focus'), lw: 3, r: 12 });
    d.text(text, at.x, at.y + 1, { size, bold: o.bold ?? true, color: d.c(o.role ?? 'focus'), align: 'center' });
  });
}

// The contents of one message, shown large for a moment. Each line is a
// header name and a short meaning; the meaning is what the viewer needs,
// the header name is there to match a capture.
export type CardLine = { name: string; value: string; role?: Role; alpha?: number };
export function msgCard(d: Draw, x: number, y: number, w: number, title: string, kind: MsgKind, lines: CardLine[], alpha = 1) {
  const s = d.msgStyle(kind);
  const lh = 62;
  const h = 96 + lines.length * lh;
  d.withAlpha(alpha, () => {
    d.panel(x, y, w, h, { shadow: true, edge: s.color, lw: 4, dash: s.dash.length ? [18, 10] : [] });
    d.text(title, x + 36, y + 50, { size: 42, bold: true, color: s.color });
    lines.forEach((l, i) => {
      const ly = y + 116 + i * lh;
      d.withAlpha(l.alpha ?? 1, () => {
        d.text(l.name, x + 36, ly, { size: 28, mono: true, role: 'inkSoft' });
        d.text(l.value, x + 330, ly, { size: 32, bold: true, role: l.role ?? 'ink' });
      });
    });
  });
  return h;
}

// The frame of a close-up inside one node, with the small map that says
// which node it is.
export function insideFrame(d: Draw, title: string, here: string, alpha = 1) {
  d.withAlpha(alpha, () => {
    d.panel(36, 128, W - 72, 712, { fill: d.c('bg'), edge: d.c('focus'), lw: 4, r: 28 });
    d.text(title, 80, 176, { size: 40, bold: true, role: 'focus' });
    miniMap(d, 1262, 20, 0.15, [here], 1);
  });
}

export function cover(d: Draw, alpha: number) {
  if (alpha <= 0) return;
  d.withAlpha(alpha, () => {
    d.ctx.fillStyle = d.c('bg');
    d.ctx.fillRect(0, 0, W, H);
  });
}

// lane: this hop's lane when it differs from the route's, for a message
// that goes out on one lane and comes back on the other
export type Hop = { from: string; to: string; at: number; dur: number; lane?: 'req' | 'res' };

// One message passing node by node. Draws the line of each hop that has
// started (older hops fade) and returns where the envelope is. Between
// hops the envelope is inside a node, so it fades out at one side of the
// box and in at the other; it never sits on top of a box.
//   lane    requests take the upper lane, responses the lower one
//   inset   how far inside each end the envelope runs (wider envelopes need more)
//   appear  show the envelope at the start of the first hop from this time
//           on, for the moment between making a message and sending it
export function route(d: Draw, t: number, hops: Hop[], kind: MsgKind, o: { lane?: 'req' | 'res'; inset?: number; appear?: number } = {}) {
  const lane = o.lane ?? (kind.endsWith('Res') ? 'res' : 'req');
  let pos: Pt | null = null;
  let alpha = 0;
  hops.forEach((h, i) => {
    const p = ramp(t, h.at, h.dur);
    const waiting = i === 0 && o.appear !== undefined && p <= 0;
    if (p <= 0 && !waiting) return;
    const [a, b] = anchors(d.topo, h.from, h.to, h.lane ?? lane);
    const len = Math.hypot(b.x - a.x, b.y - a.y);
    const ux = (b.x - a.x) / len, uy = (b.y - a.y) / len;
    const inset = Math.min(o.inset ?? 70, len / 2 - 1);
    const s = { x: a.x + ux * inset, y: a.y + uy * inset };
    const e = { x: b.x - ux * inset, y: b.y - uy * inset };
    if (waiting) {
      pos = s;
      alpha = ramp(t, o.appear!, 0.4);
      return;
    }
    const later = hops[i + 1] ? ramp(t, hops[i + 1].at, hops[i + 1].dur) : 0;
    d.travel(a, b, p, kind, { alpha: 1 - 0.65 * later });
    pos ={ x: s.x + (e.x - s.x) * p, y: s.y + (e.y - s.y) * p };
    const next = hops[i + 1];
    const out = next ? ramp(t, Math.max(h.at + h.dur, next.at - 0.3), Math.max(0.12, Math.min(0.3, next.at - h.at - h.dur))) : 0;
    alpha = Math.min(i === 0 ? 1 : ramp(t, h.at, 0.25), 1 - out);
  });
  return { pos: pos as Pt | null, alpha };
}

export const R = (t: number) => (start: number, dur: number) => ramp(t, start, dur);
