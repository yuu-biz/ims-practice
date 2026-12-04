import type { SKRSContext2D } from '@napi-rs/canvas';
import { fonts, type Role, type Theme } from './theme.ts';
import { clamp, ease, lerp, type Pt, type View } from './anim.ts';
import type { Topology } from './map.ts';

export const W = 1920;
export const H = 1080;

export type Align = 'left' | 'center' | 'right';
export type TextOpts = { size?: number; role?: Role; color?: string; align?: Align; bold?: boolean; mono?: boolean; alpha?: number; baseline?: CanvasTextBaseline };

// Message kinds differ by line pattern and head shape as well as colour,
// so that they stay apart in a grey-scale print or for a viewer who
// cannot tell the colours apart.
export type MsgKind = 'sipReq' | 'sipRes' | 'dia' | 'diaRes' | 'dns' | 'dnsRes';

export class Draw {
  ctx: SKRSContext2D;
  theme: Theme;
  topo: Topology;
  constructor(ctx: SKRSContext2D, theme: Theme, topo: Topology = { nodes: {}, links: [] }) {
    this.ctx = ctx;
    this.theme = theme;
    this.topo = topo;
  }

  c(role: Role) {
    return this.theme.roles[role];
  }

  background() {
    const { ctx } = this;
    ctx.fillStyle = this.c('bg');
    ctx.fillRect(0, 0, W, H);
  }

  // World-space drawing goes through the camera; screen-space overlays
  // (header, captions) are drawn after restore().
  withCamera(v: View, body: () => void) {
    const { ctx } = this;
    ctx.save();
    ctx.translate(W / 2, H / 2);
    ctx.scale(v.zoom, v.zoom);
    ctx.translate(-v.x, -v.y);
    body();
    ctx.restore();
  }

  withAlpha(a: number, body: () => void) {
    if (a <= 0.001) return;
    const { ctx } = this;
    ctx.save();
    ctx.globalAlpha *= clamp(a);
    body();
    ctx.restore();
  }

  font(size: number, bold = false, mono = false) {
    return `${bold ? 'bold ' : ''}${size}px ${mono ? fonts.mono : fonts.ui}`;
  }

  text(s: string, x: number, y: number, o: TextOpts = {}) {
    const { ctx } = this;
    const size = o.size ?? 36;
    ctx.save();
    if (o.alpha !== undefined) ctx.globalAlpha *= clamp(o.alpha);
    ctx.font = this.font(size, o.bold, o.mono);
    ctx.fillStyle = o.color ?? this.c(o.role ?? 'ink');
    ctx.textAlign = o.align ?? 'left';
    ctx.textBaseline = o.baseline ?? 'middle';
    const lines = s.split('\n');
    const lh = size * 1.35;
    const y0 = y - ((lines.length - 1) * lh) / 2;
    lines.forEach((line, i) => ctx.fillText(line, x, y0 + i * lh));
    ctx.restore();
  }

  measure(s: string, size: number, bold = false, mono = false) {
    this.ctx.font = this.font(size, bold, mono);
    return Math.max(...s.split('\n').map((l) => this.ctx.measureText(l).width));
  }

  roundRect(x: number, y: number, w: number, h: number, r: number) {
    const { ctx } = this;
    ctx.beginPath();
    ctx.roundRect(x, y, w, h, r);
  }

  panel(x: number, y: number, w: number, h: number, o: { fill?: string; edge?: string; lw?: number; r?: number; dash?: number[]; shadow?: boolean } = {}) {
    const { ctx } = this;
    ctx.save();
    if (o.shadow) {
      ctx.shadowColor = this.theme.dark ? 'rgba(0,0,0,0.5)' : 'rgba(40,30,10,0.16)';
      ctx.shadowBlur = 24;
      ctx.shadowOffsetY = 6;
    }
    this.roundRect(x, y, w, h, o.r ?? 18);
    ctx.fillStyle = o.fill ?? this.c('panel');
    ctx.fill();
    ctx.shadowColor = 'transparent';
    if (o.lw !== 0) {
      ctx.lineWidth = o.lw ?? 3;
      ctx.strokeStyle = o.edge ?? this.c('panelEdge');
      ctx.setLineDash(o.dash ?? []);
      ctx.stroke();
    }
    ctx.restore();
  }

  line(a: Pt, b: Pt, o: { color?: string; lw?: number; dash?: number[]; alpha?: number } = {}) {
    const { ctx } = this;
    ctx.save();
    if (o.alpha !== undefined) ctx.globalAlpha *= clamp(o.alpha);
    ctx.strokeStyle = o.color ?? this.c('inkFaint');
    ctx.lineWidth = o.lw ?? 3;
    ctx.setLineDash(o.dash ?? []);
    ctx.lineCap = 'round';
    ctx.beginPath();
    ctx.moveTo(a.x, a.y);
    ctx.lineTo(b.x, b.y);
    ctx.stroke();
    ctx.restore();
  }

  msgStyle(kind: MsgKind) {
    switch (kind) {
      case 'sipReq': return { color: this.c('sip'), dash: [] as number[], open: false };
      case 'sipRes': return { color: this.c('sip'), dash: [18, 12], open: true };
      case 'dia': return { color: this.c('diameter'), dash: [4, 10], open: false };
      case 'diaRes': return { color: this.c('diameter'), dash: [4, 10], open: true };
      case 'dns': return { color: this.c('media'), dash: [2, 7], open: false };
      case 'dnsRes': return { color: this.c('media'), dash: [2, 7], open: true };
    }
  }

  // A message on its way from a to b, p in 0..1. The line grows behind
  // the head, so the viewer sees where it left from and where it is now.
  travel(a: Pt, b: Pt, p: number, kind: MsgKind, o: { lw?: number; alpha?: number; head?: boolean } = {}) {
    if (p <= 0) return;
    const s = this.msgStyle(kind);
    const q = clamp(p);
    const end = { x: lerp(a.x, b.x, q), y: lerp(a.y, b.y, q) };
    this.line(a, end, { color: s.color, lw: o.lw ?? 5, dash: s.dash, alpha: o.alpha });
    if (o.head !== false) this.arrowHead(a, end, s.color, s.open, o.alpha ?? 1, (o.lw ?? 5) * 4.2);
  }

  arrowHead(a: Pt, tip: Pt, color: string, open: boolean, alpha = 1, size = 22) {
    const ang = Math.atan2(tip.y - a.y, tip.x - a.x);
    const { ctx } = this;
    ctx.save();
    ctx.globalAlpha *= alpha;
    ctx.translate(tip.x, tip.y);
    ctx.rotate(ang);
    ctx.beginPath();
    ctx.moveTo(0, 0);
    ctx.lineTo(-size, -size * 0.55);
    ctx.lineTo(-size, size * 0.55);
    ctx.closePath();
    ctx.lineWidth = 4;
    ctx.strokeStyle = color;
    ctx.lineJoin = 'round';
    if (open) {
      ctx.fillStyle = this.c('bg');
      ctx.fill();
      ctx.stroke();
    } else {
      ctx.fillStyle = color;
      ctx.fill();
    }
    ctx.restore();
  }

  // An envelope-like card for one message. Requests have a solid edge,
  // responses a dashed one, matching the line they travel on.
  envelope(x: number, y: number, label: string, kind: MsgKind, o: { scale?: number; alpha?: number; sub?: string } = {}) {
    const s = this.msgStyle(kind);
    const sc = o.scale ?? 1;
    const size = 34 * sc;
    const tw = this.measure(label, size, true, false);
    const sw = o.sub ? this.measure(o.sub, size * 0.62) : 0;
    const w = Math.max(tw, sw) + 56 * sc;
    const h = (o.sub ? 96 : 68) * sc;
    this.withAlpha(o.alpha ?? 1, () => {
      this.panel(x - w / 2, y - h / 2, w, h, { edge: s.color, lw: 4 * sc, r: 10 * sc, dash: s.dash.length ? [14 * sc, 8 * sc] : [], shadow: true });
      // the flap of the envelope
      const { ctx } = this;
      ctx.save();
      ctx.strokeStyle = s.color;
      ctx.globalAlpha *= 0.35;
      ctx.lineWidth = 2.5 * sc;
      ctx.beginPath();
      ctx.moveTo(x - w / 2 + 8 * sc, y - h / 2 + 6 * sc);
      ctx.lineTo(x, y - h / 2 + 22 * sc);
      ctx.lineTo(x + w / 2 - 8 * sc, y - h / 2 + 6 * sc);
      ctx.stroke();
      ctx.restore();
      this.text(label, x, y + (o.sub ? -10 * sc : 4 * sc), { size, bold: true, color: s.color, align: 'center' });
      if (o.sub) this.text(o.sub, x, y + 26 * sc, { size: size * 0.62, role: 'inkSoft', align: 'center' });
    });
    return { w, h };
  }

  // A value, such as RAND or K. The bar on the left tells what kind of
  // value it is; the lock tells that it never leaves its owner.
  chip(x: number, y: number, label: string, role: Role, o: { scale?: number; alpha?: number; lock?: boolean; note?: string; outline?: boolean; align?: Align } = {}) {
    const sc = o.scale ?? 1;
    const size = 34 * sc;
    const tw = this.measure(label, size, true, true);
    const lockW = o.lock ? 34 * sc : 0;
    const w = tw + 52 * sc + lockW;
    const h = 60 * sc;
    const left = o.align === 'left' ? x : o.align === 'right' ? x - w : x - w / 2;
    this.withAlpha(o.alpha ?? 1, () => {
      const col = this.c(role);
      this.panel(left, y - h / 2, w, h, { fill: this.c('panel'), edge: col, lw: 3 * sc, r: 12 * sc, dash: o.outline ? [8 * sc, 6 * sc] : [] });
      const { ctx } = this;
      ctx.save();
      this.roundRect(left, y - h / 2, 14 * sc, h, 12 * sc);
      ctx.fillStyle = col;
      ctx.fill();
      ctx.restore();
      this.text(label, left + 30 * sc, y + 2 * sc, { size, bold: true, mono: true, color: col });
      if (o.lock) this.lock(left + w - 26 * sc, y, sc * 0.9, col);
      if (o.note) this.text(o.note, left + w / 2, y + h / 2 + 26 * sc, { size: 24 * sc, role: 'inkSoft', align: 'center' });
    });
    return { w, h, left };
  }

  lock(x: number, y: number, sc: number, color: string) {
    const { ctx } = this;
    ctx.save();
    ctx.strokeStyle = color;
    ctx.fillStyle = color;
    ctx.lineWidth = 3.2 * sc;
    ctx.beginPath();
    ctx.arc(x, y - 6 * sc, 8 * sc, Math.PI, 0);
    ctx.stroke();
    this.roundRect(x - 12 * sc, y - 6 * sc, 24 * sc, 18 * sc, 3 * sc);
    ctx.fill();
    ctx.restore();
  }

  check(x: number, y: number, p: number, role: Role = 'ok', size = 40) {
    if (p <= 0) return;
    const { ctx } = this;
    ctx.save();
    ctx.strokeStyle = this.c(role);
    ctx.lineWidth = size * 0.2;
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    const pts = [{ x: x - size * 0.5, y }, { x: x - size * 0.12, y: y + size * 0.38 }, { x: x + size * 0.55, y: y - size * 0.45 }];
    const l1 = Math.hypot(pts[1].x - pts[0].x, pts[1].y - pts[0].y);
    const l2 = Math.hypot(pts[2].x - pts[1].x, pts[2].y - pts[1].y);
    const d = clamp(p) * (l1 + l2);
    ctx.beginPath();
    ctx.moveTo(pts[0].x, pts[0].y);
    if (d <= l1) ctx.lineTo(lerp(pts[0].x, pts[1].x, d / l1), lerp(pts[0].y, pts[1].y, d / l1));
    else {
      ctx.lineTo(pts[1].x, pts[1].y);
      const q = (d - l1) / l2;
      ctx.lineTo(lerp(pts[1].x, pts[2].x, q), lerp(pts[1].y, pts[2].y, q));
    }
    ctx.stroke();
    ctx.restore();
  }

  // A pop-in scale for things that appear: 0 -> slight overshoot -> 1.
  pop(p: number) {
    return p <= 0 ? 0 : ease.back(clamp(p));
  }

  withScale(cx: number, cy: number, s: number, body: () => void) {
    if (s <= 0.001) return;
    const { ctx } = this;
    ctx.save();
    ctx.translate(cx, cy);
    ctx.scale(s, s);
    ctx.translate(-cx, -cy);
    body();
    ctx.restore();
  }
}
