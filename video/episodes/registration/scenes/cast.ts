// Who takes part, and what registration leaves behind.
import { ease, ramp, window } from '../../../src/anim.ts';
import { drawLinks, drawNode } from '../../../src/map.ts';
import { NODES, type NodeId } from '../topology.ts';
import { callout, type SceneCtx } from '../../../src/kit.ts';

const WIDE = { x: 960, y: 540, zoom: 1 };

// S05: the five roles, one at a time, by what they do.
export function s05(s: SceneCtx) {
  const { d, t, b } = s;
  const order: [NodeId, number, string][] = [
    ['ue', b.ue, '登録を申し込む'],
    ['pcscf', b.pcscf, '端末の SIP を最初に受け取る'],
    ['icscf', b.icscf, '担当の S-CSCF へ回す'],
    ['scscf', b.scscf, '本人を確かめ、登録を覚える'],
    ['hss', b.hss, '契約と認証の材料を持つ'],
  ];
  d.withCamera(WIDE, () => {
    drawLinks(d, ramp(t, b.hss + 1, 1));
    for (const [id, at, job] of order) {
      const a = ramp(t, at, 0.7, ease.out);
      const focus = window(t, at, at + 8, 0.4);
      const later = order.findIndex((o) => o[0] === id);
      const next = order[later + 1]?.[1] ?? b.note;
      drawNode(d, NODES[id], { alpha: a, focus, scale: 0.9 + 0.1 * a });
      const n = NODES[id];
      const below = id === 'hss' ? n.y - n.h / 2 - 50 : n.y + n.h / 2 + 50;
      d.text(job, n.x, below, { size: 30, bold: true, role: t < next ? 'ink' : 'inkSoft', align: 'center', alpha: a });
    }
    // logical roles, not boxes in a rack
    const note = ramp(t, b.note, 0.8);
    d.withAlpha(note, () => {
      d.panel(70, 120, 1780, 640, { fill: 'rgba(0,0,0,0)', edge: d.c('focus'), lw: 4, r: 30, dash: [16, 12] });
    });
  });
}

// S06: what a registration records at the S-CSCF.
export function s06(s: SceneCtx) {
  const { d, t, b } = s;
  d.withCamera(WIDE, () => {
    for (const id of ['scscf', 'hss'] as NodeId[]) drawNode(d, NODES[id], { focus: id === 'scscf' ? 1 : 0 });
  });
  // the record card
  const card = { x: 90, y: 150, w: 980, h: 640 };
  const a = ramp(t, 1.2, 0.7);
  d.withAlpha(a, () => {
    d.panel(card.x, card.y, card.w, card.h, { shadow: true, edge: d.c('focus'), lw: 4, r: 24 });
    d.text('S-CSCF が作る「届け先の記録」', card.x + 40, card.y + 56, { size: 40, bold: true, role: 'focus' });
  });
  const rows: [string, string, string, number][] = [
    ['誰として', '公開の名前（IMPU）', '電話番号や SIP の URI', b.who],
    ['どの端末へ', '連絡先（Contact）', '今この端末に届くアドレス', b.where],
    ['どの経路で', '経路（Path）', '窓口を通って届ける道', b.path],
    ['いつまで', '期限', '更新しないと消える', b.until],
  ];
  rows.forEach(([q, name, note, at], i) => {
    const y = card.y + 160 + i * 118;
    const p = ramp(t, at, 0.6, ease.out);
    const hl = window(t, at, at + 7.5, 0.4);
    d.withAlpha(p, () => {
      d.panel(card.x + 30, y - 46, card.w - 60, 92, { fill: hl > 0.5 ? d.c('bg') : d.c('panel'), edge: hl > 0.5 ? d.c('focus') : d.c('panelEdge'), lw: 2 + 2 * hl, r: 14 });
      d.text(q, card.x + 60, y, { size: 36, bold: true, role: 'focus' });
      d.text(name, card.x + 300, y - 16, { size: 34, bold: true });
      d.text(note, card.x + 300, y + 24, { size: 26, role: 'inkSoft' });
    });
  });
  // the private identity, used to authenticate, is a different name
  const impi = ramp(t, b.impi, 0.7, ease.out);
  d.withAlpha(impi, () => {
    d.panel(1250, 690, 620, 140, { shadow: true, edge: d.c('secret'), lw: 4, r: 20, dash: [12, 8] });
    d.text('認証用の名前（IMPI）', 1560, 735, { size: 34, bold: true, role: 'secret', align: 'center' });
    d.text('本人を確かめるときに使う', 1560, 787, { size: 28, role: 'inkSoft', align: 'center' });
  });
  // the subscription was there before
  callout(d, '契約の情報は前からここにある', { x: 1640, y: 110 }, { x: 1500, y: 190 }, { alpha: ramp(t, b.hss, 0.6), role: 'ok', size: 30 });
}
