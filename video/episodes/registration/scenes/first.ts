// The first REGISTER, and how the S-CSCF gets the material for its
// question from the HSS.
import { camera, ease, mixPt, ramp, window } from '../../../src/anim.ts';
import { NODES } from '../topology.ts';
import { callout, cover, insideFrame, map, msgCard, route, shelf, type Hop, type SceneCtx } from '../../../src/kit.ts';

const WIDE = { x: 960, y: 540, zoom: 1 };

// S07: UE -> P-CSCF -> I-CSCF (asks the HSS) -> S-CSCF.
export function s07(s: SceneCtx) {
  const { d, t, b } = s;
  const hops: Hop[] = [
    { from: 'ue', to: 'pcscf', at: b.toP, dur: 1.8 },
    { from: 'pcscf', to: 'icscf', at: b.toI, dur: 1.8 },
    { from: 'icscf', to: 'scscf', at: b.toS, dur: 1.8 },
  ];
  d.withCamera(WIDE, () => {
    map(d, {
      ue: { focus: window(t, 0, b.toP + 1) },
      pcscf: { focus: window(t, b.toP + 1.5, b.toI + 1.5) },
      icscf: { focus: window(t, b.toI + 1.5, b.toS + 1) },
      scscf: { focus: window(t, b.toS + 1.5, s.dur + 1), badge: t > b.arrived ? '本人の確認が要る' : undefined, badgeRole: 'focus' },
      hss: { focus: window(t, b.uar + 1.2, b.uaa + 1) },
    });
    const m = route(d, t, hops, 'sipReq');
    const env = m.pos ?? { x: NODES.ue.x + NODES.ue.w / 2 + 70, y: NODES.ue.y - 30 };
    const withPath = t > b.toI;
    d.withAlpha(ramp(t, b.card + 6.5, 0.6) * (m.pos ? m.alpha : 1) * (1 - ramp(t, b.arrived + 1.5, 0.5)), () => {
      d.envelope(env.x, env.y - 20, 'REGISTER', 'sipReq', { scale: 0.75, sub: withPath ? '＋Path' : '答えなし' });
    });
    callout(d, '自分を通る道（Path）を書き足す', { x: 680, y: 770 }, { x: 680, y: 660 }, { alpha: window(t, b.toI - 0.6, b.uar - 0.3), role: 'sip', size: 32 });

    // the I-CSCF asks the HSS who should serve the user
    const q = route(d, t, [{ from: 'icscf', to: 'hss', at: b.uar, dur: 1.6 }], 'dia');
    if (q.pos && t < b.uaa) d.envelope(q.pos.x - 70, q.pos.y, '担当は？', 'dia', { scale: 0.78, alpha: q.alpha });
    const a = route(d, t, [{ from: 'hss', to: 'icscf', at: b.uaa, dur: 1.6 }], 'diaRes');
    if (a.pos && t < b.toS) d.envelope(a.pos.x + 80, a.pos.y, '必要な条件', 'diaRes', { scale: 0.78, alpha: a.alpha, sub: '担当はまだ無い' });
    callout(d, '条件に合う S-CSCF を選ぶ', { x: 1120, y: 770 }, { x: 1120, y: 660 }, { alpha: window(t, b.choose, b.toS + 0.8), role: 'focus', size: 32 });
    callout(d, '答えの無い REGISTER', { x: 1580, y: 770 }, { x: 1580, y: 700 }, { alpha: window(t, b.arrived, s.dur), role: 'focus', size: 32 });
  });
  msgCard(d, 120, 120, 1120, 'REGISTER（1回目）', 'sipReq', [
    { name: 'To', value: '公開の名前（IMPU）' },
    { name: 'Authorization', value: '認証用の名前（IMPI）　答えはまだ無い', role: 'secret' },
    { name: 'Contact', value: 'この端末の連絡先' },
    { name: 'Expires', value: '希望する期限' },
  ], window(t, b.card, b.toP - 0.3, 0.5));
}

// S08: the S-CSCF asks the HSS for an authentication vector.
export function s08(s: SceneCtx) {
  const { d, t, b } = s;
  const r = (a: number, du: number, c = ease.inOut) => ramp(t, a, du, c);
  const inside = r(b.zoom + 2.2, 0.5) * (1 - r(b.leave, 0.5));
  const cam = camera(t, [
    { at: 0, dur: 0, view: WIDE },
    { at: b.zoom, dur: 2.4, view: { x: NODES.hss.x, y: NODES.hss.y, zoom: 6.5 } },
    { at: b.leave + 0.4, dur: 2.4, view: WIDE },
  ]);
  const vector = ['RAND', 'AUTN', 'XRES', 'CK', 'IK'] as const;
  const roleOf = { RAND: 'challenge', AUTN: 'challenge', XRES: 'expected', CK: 'key', IK: 'key' } as const;
  const kept = r(b.keep, 1.0);
  d.withCamera(cam, () => {
    map(d, {
      scscf: { focus: window(t, 0, b.zoom), badge: t > b.keep + 0.6 ? '認証待ち' : undefined, badgeRole: 'focus' },
      hss: { focus: window(t, b.mar + 1.4, b.leave + 3), badge: t > b.hssNote ? '担当：この S-CSCF（登録はまだ）' : undefined, badgeRole: 'inkSoft' },
    });
    const q = route(d, t, [{ from: 'scscf', to: 'hss', at: b.mar, dur: 1.8 }], 'dia');
    if (q.pos && t < b.zoom + 1) d.envelope(q.pos.x + 90, q.pos.y, '認証の材料を', 'dia', { scale: 0.78, alpha: q.alpha });
    const a = route(d, t, [{ from: 'hss', to: 'scscf', at: b.maa, dur: 1.8 }], 'diaRes');
    if (a.pos && t < b.keep + 0.4) d.envelope(a.pos.x + 110, a.pos.y, '認証ベクトル', 'diaRes', { scale: 0.78, alpha: a.alpha, sub: 'RAND・AUTN・XRES・CK・IK' });
    if (kept > 0) shelf(d, 'scscf', [{ label: 'XRES', role: 'expected', lock: true, alpha: kept }, { label: 'CK', role: 'key', alpha: kept }, { label: 'IK', role: 'key', alpha: kept }]);
    callout(d, 'RAND と AUTN は、401 で端末へ', { x: 1580, y: 770 }, { x: 1580, y: 700 }, { alpha: window(t, b.keep + 1.0, b.hssNote - 0.2), role: 'challenge', size: 30 });
  });
  cover(d, inside);

  // inside the HSS
  if (inside <= 0) return;
  d.withAlpha(inside, () => {
    insideFrame(d, '加入者情報（HSS）の中', 'hss');
    d.chip(230, 300, 'K', 'secret', { lock: true, scale: 1.4 });
    d.text('この利用者の鍵', 330, 300, { size: 32, bold: true, role: 'secret' });
    d.chip(230, 450, 'SQN', 'inkSoft', { scale: 1.1 });
    d.text('問いに付ける番号', 330, 450, { size: 30, role: 'inkSoft' });
    const fresh = r(b.calc - 2.5, 0.8, ease.out);
    d.withScale(230, 600, d.pop(fresh), () => d.chip(230, 600, 'RAND', 'challenge', { scale: 1.2 }));
    d.text('新しく作った乱数', 350, 600, { size: 30, role: 'challenge', alpha: fresh });
    callout(d, 'K は HSS の外へ出ない', { x: 330, y: 760 }, null, { alpha: window(t, b.vectorName + 1, b.leave), role: 'secret', size: 34 });

    const calc = { x: 900, y: 450 };
    const busy = window(t, b.calc, b.vector + 1.5, 0.4);
    d.panel(calc.x - 200, calc.y - 62, 400, 124, { fill: d.c('panel'), edge: busy > 0.5 ? d.c('focus') : d.c('panelEdge'), lw: 3 + 3 * busy, r: 16 });
    d.text('計算', calc.x, calc.y - 18, { size: 40, bold: true, align: 'center' });
    d.text('K・RAND・SQN から', calc.x, calc.y + 30, { size: 28, role: 'inkSoft', align: 'center' });
    const feed = r(b.calc, 1.4);
    d.withAlpha(feed * (1 - r(b.calc + 1.4, 0.3)), () => {
      for (const [label, role, y] of [['K', 'secret', 300], ['SQN', 'inkSoft', 450], ['RAND', 'challenge', 600]] as const) {
        const p = mixPt({ x: 230, y }, calc, feed);
        d.chip(p.x, p.y, label, role, { scale: 0.8 });
      }
    });
    // five values come out: the authentication vector
    const x0 = 1330;
    vector.forEach((v, i) => {
      const p = r(b.vector + i * 0.35, 0.8, ease.out);
      if (p <= 0) return;
      const to = { x: x0 + (i % 2) * 250, y: 300 + Math.floor(i / 2) * 150 };
      const at = mixPt(calc, to, p);
      d.chip(at.x, at.y, v, roleOf[v], { scale: 1.25 });
    });
    d.withAlpha(r(b.vectorName, 0.6), () => {
      d.panel(1220, 220, 560, 500, { fill: 'rgba(0,0,0,0)', edge: d.c('diameter'), lw: 4, r: 20, dash: [12, 8] });
      d.text('認証ベクトル', 1500, 770, { size: 38, bold: true, color: d.c('diameter'), align: 'center' });
    });
  });
}
