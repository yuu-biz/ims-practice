import type { Pt } from './anim.ts';
import type { Draw } from './draw.ts';
import type { Role } from './theme.ts';

// The stage of an episode: its logical functions, where each sits, and
// the quiet links between them. An episode keeps the same places in every
// scene, so a viewer who saw where a function is can find it again. The
// layout belongs to the episode (episodes/<name>/topology.ts); the
// drawing here works for any layout.
export type NodeDef = { role: string; name: string; x: number; y: number; w: number; h: number; shape: 'phone' | 'box' | 'db' };
export type Link = { a: string; b: string; protect?: boolean }; // protect: drawn as the protected link when a scene asks for it
export type Topology = {
  nodes: Record<string, NodeDef>;
  links: Link[];
  mini?: { x: number; y: number; w: number; h: number }; // the area the mini map shows; default: around all nodes
};

export function node(topo: Topology, id: string): NodeDef {
  const n = topo.nodes[id];
  if (!n) throw new Error(`no node "${id}" in this episode's topology; known: ${Object.keys(topo.nodes).join(', ')}`);
  return n;
}

// Where a message between two nodes starts and ends. Nodes on one row
// connect side to side; a node on another row connects from its top or
// bottom edge. Requests and responses use different lanes so that a 401
// does not draw over the REGISTER it answers.
export function anchors(topo: Topology, from: string, to: string, lane: 'req' | 'res' = 'req'): [Pt, Pt] {
  const a = node(topo, from), b = node(topo, to);
  if (a.y !== b.y) {
    const [upper, lower] = a.y < b.y ? [a, b] : [b, a];
    const dx = lane === 'req' ? -18 : 18;
    const top = { x: lower.x + dx + (upper.x - lower.x) * 0.15, y: lower.y - lower.h / 2 - 6 };
    const bottom = { x: upper.x + dx + (lower.x - upper.x) * 0.35, y: upper.y + upper.h / 2 + 6 };
    return a === upper ? [bottom, top] : [top, bottom];
  }
  const dir = Math.sign(b.x - a.x);
  const dy = lane === 'req' ? -30 : 30;
  return [
    { x: a.x + (dir * a.w) / 2 + dir * 8, y: a.y + dy },
    { x: b.x - (dir * b.w) / 2 - dir * 8, y: b.y + dy },
  ];
}

export type NodeLook = { alpha?: number; focus?: number; dim?: number; badge?: string; badgeRole?: Role; scale?: number };

export function drawNode(d: Draw, n: NodeDef, look: NodeLook = {}) {
  const alpha = (look.alpha ?? 1) * (1 - 0.65 * (look.dim ?? 0));
  if (alpha <= 0.001) return;
  d.withAlpha(alpha, () => {
    d.withScale(n.x, n.y, look.scale ?? 1, () => {
      const x = n.x - n.w / 2, y = n.y - n.h / 2;
      const focus = look.focus ?? 0;
      const edge = focus > 0 ? d.c('focus') : d.c('panelEdge');
      const lw = 3 + 4 * focus;
      if (n.shape === 'db') drawCylinder(d, x, y, n.w, n.h, edge, lw);
      else d.panel(x, y, n.w, n.h, { edge, lw, r: n.shape === 'phone' ? 34 : 18, shadow: true });
      if (n.shape === 'phone') {
        // speaker slot, so the box reads as a handset
        d.roundRect(n.x - 30, y + 16, 60, 8, 4);
        d.ctx.fillStyle = d.c('panelEdge');
        d.ctx.fill();
      }
      d.text(n.role, n.x, n.y - 16, { size: 38, bold: true, align: 'center' });
      d.text(n.name, n.x, n.y + 38, { size: 30, mono: true, role: 'inkSoft', align: 'center' });
      if (look.badge) {
        const bw = d.measure(look.badge, 28, true) + 40;
        const by = n.shape === 'db' ? y - 34 : y + n.h + 34;
        const col = d.c(look.badgeRole ?? 'inkSoft');
        d.panel(n.x - bw / 2, by - 24, bw, 48, { fill: d.c('panel'), edge: col, lw: 3, r: 24 });
        d.text(look.badge, n.x, by + 1, { size: 28, bold: true, color: col, align: 'center' });
      }
    });
  });
}

function drawCylinder(d: Draw, x: number, y: number, w: number, h: number, edge: string, lw: number) {
  const { ctx } = d;
  const ry = 22;
  ctx.save();
  ctx.shadowColor = d.theme.dark ? 'rgba(0,0,0,0.5)' : 'rgba(40,30,10,0.16)';
  ctx.shadowBlur = 24;
  ctx.shadowOffsetY = 6;
  ctx.beginPath();
  ctx.moveTo(x, y + ry);
  ctx.lineTo(x, y + h - ry);
  ctx.ellipse(x + w / 2, y + h - ry, w / 2, ry, 0, Math.PI, 0, true);
  ctx.lineTo(x + w, y + ry);
  ctx.ellipse(x + w / 2, y + ry, w / 2, ry, 0, 0, Math.PI, true);
  ctx.closePath();
  ctx.fillStyle = d.c('panel');
  ctx.fill();
  ctx.shadowColor = 'transparent';
  ctx.lineWidth = lw;
  ctx.strokeStyle = edge;
  ctx.stroke();
  ctx.beginPath();
  ctx.ellipse(x + w / 2, y + ry, w / 2, ry, 0, 0, Math.PI);
  ctx.stroke();
  ctx.restore();
}

// The quiet links between the functions: where SIP and Diameter can go.
export function drawLinks(d: Draw, alpha = 1, protectedLink = 0) {
  const topo = d.topo;
  d.withAlpha(alpha, () => {
    for (const l of topo.links) {
      const a = node(topo, l.a), b = node(topo, l.b);
      const dir = Math.sign(b.x - a.x);
      const [p, q] = a.y !== b.y ? anchors(topo, l.a, l.b) : [{ x: a.x + (dir * a.w) / 2, y: a.y }, { x: b.x - (dir * b.w) / 2, y: b.y }];
      const isProtected = !!l.protect && protectedLink > 0;
      d.line(p, q, { color: isProtected ? d.c('lockedLink') : d.c('bgGrid'), lw: isProtected ? 10 : 8, alpha: isProtected ? protectedLink : 1 });
    }
  });
}

export function miniArea(topo: Topology) {
  if (topo.mini) return topo.mini;
  const ns = Object.values(topo.nodes);
  const x0 = Math.min(...ns.map((n) => n.x - n.w / 2)) - 80, x1 = Math.max(...ns.map((n) => n.x + n.w / 2)) + 80;
  const y0 = Math.min(...ns.map((n) => n.y - n.h / 2)) - 80, y1 = Math.max(...ns.map((n) => n.y + n.h / 2)) + 80;
  return { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
}
