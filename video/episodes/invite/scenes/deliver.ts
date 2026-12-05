// S03: the I-CSCF asks the HSS who serves B, the INVITE returns to the
// S-CSCF, which now serves B's side, rewrites the destination from B's
// registration (shown inside the node), and the INVITE reaches B through
// the P-CSCF.
import { camera, ease, mixPt, ramp, window } from '../../../src/anim.ts';
import { cover, insideFrame, map, route, type Hop, type SceneCtx } from '../../../src/kit.ts';
import { NODES } from '../topology.ts';
import { ghost, invite, WIDE } from './common.ts';


export function s03(s: SceneCtx) {
  const { d, t, b } = s;
  const S = NODES.scscf;
  const r = (a: number, du: number, c = ease.inOut) => ramp(t, a, du, c);
  const hops: Hop[] = [
    { from: 'ueA', to: 'pcscf', at: -40, dur: 1.8 },
    { from: 'pcscf', to: 'scscf', at: -30, dur: 1.8 },
    { from: 'scscf', to: 'icscf', at: -20, dur: 1.8 },
    { from: 'icscf', to: 'scscf', at: b.toS2, dur: 1.8, lane: 'res' },
    { from: 'scscf', to: 'pcscf', at: b.toP2, dur: 1.8, lane: 'res' },
    { from: 'pcscf', to: 'ueB', at: b.toB, dur: 1.8 },
  ];
  // the close-up on the S-CSCF opens during the "term" cue and closes
  // before the INVITE leaves for the P-CSCF
  const leave = b.toP2 - 1.5;
  const inside = r(b.term + 2.4, 0.5) * (1 - r(leave, 0.5));
  const cam = camera(t, [
    { at: 0, dur: 0, view: WIDE },
    { at: b.term + 0.2, dur: 2.2, view: { x: S.x, y: S.y, zoom: 6.5 } },
    { at: leave + 0.3, dur: 1.8, view: WIDE },
  ]);
  const omit = r(b.omit, 0.6);

  d.withCamera(cam, () => {
    map(d, {
      icscf: { focus: window(t, 0, b.lir + 0.4) },
      hss: { focus: window(t, b.lir + 1.2, b.lia + 2.6) },
      scscf: {
        focus: window(t, b.back, b.toP2 + 0.2),
        badge: t > b.term + 0.3 && t < b.omit ? '着信側として処理' : undefined, badgeRole: 'focus',
      },
      pcscf: {
        focus: window(t, b.toP2 + 1.5, b.toB + 0.4),
        badge: t > b.pTerm + 0.2 && t < b.omit ? '着信側の通過' : undefined, badgeRole: 'focus',
      },
      ueB: { focus: window(t, b.toB + 1.6, s.dur + 1) },
    });
    const m = route(d, t, hops, 'sipReq', { inset: 95 });
    const sub = t < b.contact + 1.2 ? '宛先は SIP の URI' : '宛先は B の Contact';
    invite(d, m, sub, (1 - inside) * (1 - r(b.done + 0.3, 0.4)));

    // the HSS lookup: the INVITE waits at the I-CSCF
    const q = route(d, t, [{ from: 'icscf', to: 'hss', at: b.lir, dur: 1.6 }], 'dia');
    if (q.pos && t < b.lia) d.envelope(q.pos.x + 100, q.pos.y, 'LIR', 'dia', { scale: 0.78, alpha: q.alpha, sub: 'B の公開の名前' });
    const a = route(d, t, [{ from: 'hss', to: 'icscf', at: b.lia, dur: 1.6 }], 'diaRes');
    if (a.pos && t < b.toS2) d.envelope(a.pos.x + 100, a.pos.y, 'LIA', 'diaRes', { scale: 0.78, alpha: a.alpha, sub: 'Server-Name: S-CSCF' });

    d.chip(NODES.ueB.x - NODES.ueB.w / 2 - 30, NODES.ueB.y, 'INVITE が着いた', 'ok', { scale: 0.9, align: 'right', alpha: r(b.done, 0.4) });

    // what this video leaves out
    ghost(d, NODES.scscf.x, 760, 'MMTel AS', '付加サービス', omit, { x: NODES.scscf.x, y: NODES.scscf.y + 85 });
    ghost(d, NODES.pcscf.x, 760, 'IMS-AGW', '音声の中継ノード', omit, { x: NODES.pcscf.x, y: NODES.pcscf.y + 85 });
  });
  cover(d, inside);

  // inside the S-CSCF: B's registration on the left, the INVITE on the right
  if (inside <= 0) return;
  d.withAlpha(inside, () => {
    insideFrame(d, '通話の担当（S-CSCF）の中：B を担当する側', 'scscf');
    d.panel(80, 240, 740, 440, { fill: d.c('panel'), edge: d.c('panelEdge'), lw: 3, r: 20 });
    d.text('覚えている B の登録', 120, 292, { size: 38, bold: true, role: 'inkSoft' });
    d.chip(120, 410, 'Contact', 'sip', { scale: 1.5, align: 'left' });
    d.text('B が今いる場所', 440, 410, { size: 36, role: 'inkSoft' });
    d.chip(120, 560, 'Path', 'sip', { scale: 1.5, align: 'left' });
    d.text('登録のとき通った P-CSCF', 330, 560, { size: 36, role: 'inkSoft' });

    d.panel(1000, 240, 840, 440, { fill: d.c('panel'), edge: d.c('sip'), lw: 4, r: 20 });
    d.text('INVITE', 1040, 292, { size: 38, bold: true, role: 'sip' });
    d.text('Request-URI', 1040, 410, { size: 30, mono: true, role: 'inkSoft' });
    d.text('Route', 1040, 560, { size: 30, mono: true, role: 'inkSoft' });
    const toContact = r(b.contact + 0.2, 1.0);
    const toPath = r(b.path, 1.0);
    d.text('B の公開の名前', 1320, 410, { size: 36, role: 'ink', alpha: 1 - r(b.contact + 0.8, 0.3) });
    d.text('（まだ無い）', 1320, 560, { size: 36, role: 'inkFaint', alpha: 1 - r(b.path + 0.8, 0.3) });
    if (toContact > 0) {
      const p = mixPt({ x: 120, y: 410 }, { x: 1320, y: 410 }, toContact);
      d.chip(p.x, p.y, 'Contact', 'sip', { scale: 1.5, align: 'left' });
    }
    if (toPath > 0) {
      const p = mixPt({ x: 120, y: 560 }, { x: 1320, y: 560 }, toPath);
      d.chip(p.x, p.y, 'Path', 'sip', { scale: 1.5, align: 'left' });
    }
    d.text('書き換え', 910, 350, { size: 34, bold: true, role: 'focus', align: 'center', alpha: r(b.contact, 0.4) });
    d.line({ x: 830, y: 460 }, { x: 975, y: 460 }, { color: d.c('focus'), lw: 6, alpha: r(b.contact, 0.4) });
    d.arrowHead({ x: 830, y: 460 }, { x: 990, y: 460 }, d.c('focus'), false, r(b.contact, 0.4), 30);
    d.text('このあと INVITE は Path に沿って、B の P-CSCF へ向かう', 960, 750, { size: 38, bold: true, role: 'sip', align: 'center', alpha: r(b.path + 1.3, 0.5) });
  });
}
