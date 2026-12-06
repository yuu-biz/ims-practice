// Helpers that only this episode needs.
import type { Pt } from '../../../src/anim.ts';
import type { Draw } from '../../../src/draw.ts';

export const WIDE = { x: 960, y: 540, zoom: 1 };

export function invite(d: Draw, m: { pos: Pt | null; alpha: number }, sub: string, extra = 1) {
  if (!m.pos) return;
  const { x, y } = m.pos;
  d.withAlpha(m.alpha * extra, () => d.envelope(x, y - 20, 'INVITE', 'sipReq', { scale: 0.8, sub }));
}

// What a node does not do in this video: a dashed box under the node
// that would call it.
export function ghost(d: Draw, x: number, y: number, name: string, what: string, alpha: number, to: Pt) {
  d.withAlpha(alpha, () => {
    d.line(to, { x, y: y - 46 }, { color: d.c('inkFaint'), lw: 3, dash: [6, 8] });
    d.panel(x - 190, y - 46, 380, 92, { fill: d.c('bg'), edge: d.c('inkFaint'), lw: 3, r: 14, dash: [12, 8] });
    d.text(name, x, y - 14, { size: 28, bold: true, mono: true, role: 'inkSoft', align: 'center' });
    d.text(what, x, y + 20, { size: 26, role: 'inkSoft', align: 'center' });
  });
}
