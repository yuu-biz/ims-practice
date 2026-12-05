// The answer travels, the S-CSCF checks it and records the binding, and
// the 200 OK tells the handset what it can use from now on.
import { camera, ease, mixPt, ramp, window, type Pt } from '../../../src/anim.ts';
import { NODES } from '../topology.ts';
import { callout, cover, insideFrame, map, msgCard, route, shelf, type Hop, type SceneCtx } from '../../../src/kit.ts';
import type { Draw } from '../../../src/draw.ts';

const WIDE = { x: 960, y: 540, zoom: 1 };

function protectedLock(d: Draw, a: number) {
  const mid = { x: (NODES.ue.x + NODES.pcscf.x) / 2, y: NODES.ue.y };
  d.withAlpha(a, () => {
    d.panel(mid.x - 30, mid.y - 30, 60, 60, { fill: d.c('panel'), edge: d.c('lockedLink'), lw: 4, r: 30 });
    d.lock(mid.x, mid.y + 2, 1.1, d.c('lockedLink'));
  });
}

// S11: the second REGISTER, with the answer, reaches the same S-CSCF.
export function s11(s: SceneCtx) {
  const { d, t, b } = s;
  const hops: Hop[] = [
    { from: 'ue', to: 'pcscf', at: b.toP, dur: 1.8 },
    { from: 'pcscf', to: 'icscf', at: b.toI, dur: 1.8 },
    { from: 'icscf', to: 'scscf', at: b.toS, dur: 1.8 },
  ];
  d.withCamera(WIDE, () => {
    map(d, {
      ue: { focus: window(t, 0, b.toP + 1) },
      pcscf: { focus: window(t, b.toP + 1.5, b.toI + 1.5), badge: '鍵を保持', badgeRole: 'key' },
      icscf: { focus: window(t, b.toI + 1.5, b.toS + 1) },
      scscf: { focus: window(t, b.toS + 1.5, s.dur + 1), badge: '認証待ち', badgeRole: 'focus' },
      hss: { focus: window(t, b.uar + 1.2, b.uaa + 1), badge: '担当：この S-CSCF（登録はまだ）', badgeRole: 'inkSoft' },
    }, { protectedLink: 1 });
    protectedLock(d, 1);
    shelf(d, 'ue', [{ label: 'CK', role: 'key', lock: true }, { label: 'IK', role: 'key', lock: true }]);
    shelf(d, 'pcscf', [{ label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
    shelf(d, 'scscf', [{ label: 'XRES', role: 'expected', lock: true }, { label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
    const m = route(d, t, hops, 'sipReq');
    const env = m.pos ?? { x: NODES.ue.x + NODES.ue.w / 2 + 70, y: NODES.ue.y - 30 };
    d.withAlpha((m.pos ? m.alpha : ramp(t, 0.2, 0.5)) * (1 - ramp(t, b.toS + 2.2, 0.5)), () => {
      d.envelope(env.x, env.y - 20, 'REGISTER', 'sipReq', { scale: 0.75, sub: t > b.toI ? 'response＋保護済みの印' : 'response 入り' });
    });
    callout(d, '「保護された区間から届いた」と書き添える', { x: 760, y: 770 }, { x: 680, y: 660 }, { alpha: window(t, b.toI - 0.8, b.uar - 0.3), role: 'lockedLink', size: 30 });
    const q = route(d, t, [{ from: 'icscf', to: 'hss', at: b.uar, dur: 1.6 }], 'dia');
    if (q.pos && t < b.uaa) d.envelope(q.pos.x - 70, q.pos.y, '担当は？', 'dia', { scale: 0.78, alpha: q.alpha });
    const a = route(d, t, [{ from: 'hss', to: 'icscf', at: b.uaa, dur: 1.6 }], 'diaRes');
    if (a.pos && t < b.toS) d.envelope(a.pos.x + 80, a.pos.y, 'この S-CSCF', 'diaRes', { scale: 0.78, alpha: a.alpha, sub: '前に書き留めた名前' });
  });
}

// S12: the S-CSCF computes the expected answer and compares, then tells
// the HSS and stores the binding.
export function s12(s: SceneCtx) {
  const { d, t, b } = s;
  const r = (a: number, du: number, c = ease.inOut) => ramp(t, a, du, c);
  const inside = r(b.zoom + 2.2, 0.5) * (1 - r(b.leave, 0.5));
  const cam = camera(t, [
    { at: 0, dur: 0, view: WIDE },
    { at: b.zoom, dur: 2.4, view: { x: NODES.scscf.x, y: NODES.scscf.y, zoom: 6.5 } },
    { at: b.leave + 0.4, dur: 2.4, view: WIDE },
  ]);
  const registered = t > b.state;
  d.withCamera(cam, () => {
    map(d, {
      pcscf: { badge: '鍵を保持', badgeRole: 'key' },
      scscf: { focus: window(t, b.leave + 2, s.dur + 1), badge: registered ? '登録済み' : '認証待ち', badgeRole: registered ? 'ok' : 'focus' },
      hss: { focus: window(t, b.sar + 1.4, b.store), badge: t > b.saa + 1.6 ? '登録済み：この S-CSCF' : '担当：この S-CSCF（登録はまだ）', badgeRole: t > b.saa + 1.6 ? 'ok' : 'inkSoft' },
    }, { protectedLink: 1 });
    protectedLock(d, 1);
    shelf(d, 'ue', [{ label: 'CK', role: 'key', lock: true }, { label: 'IK', role: 'key', lock: true }]);
    shelf(d, 'pcscf', [{ label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
    if (t < b.store) shelf(d, 'scscf', [{ label: 'XRES', role: 'expected', lock: true }, { label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
    const q = route(d, t, [{ from: 'scscf', to: 'hss', at: b.sar, dur: 1.6 }], 'dia');
    if (q.pos && t < b.saa) d.envelope(q.pos.x + 90, q.pos.y, '登録しました', 'dia', { scale: 0.78, alpha: q.alpha });
    const a = route(d, t, [{ from: 'hss', to: 'scscf', at: b.saa, dur: 1.6 }], 'diaRes');
    if (a.pos && t < b.store + 0.5) d.envelope(a.pos.x + 100, a.pos.y, 'サービスの情報', 'diaRes', { scale: 0.78, alpha: a.alpha, sub: '利用者のプロファイル' });
    if (registered) callout(d, '認証待ち → 登録済み', { x: 1580, y: 780 }, { x: 1580, y: 705 }, { alpha: r(b.state, 0.5), role: 'ok', size: 32 });
  });
  // the record card, linked to the S-CSCF
  const rec = r(b.store, 0.8, ease.out);
  d.withAlpha(rec * (1 - inside), () => {
    d.panel(110, 130, 880, 280, { shadow: true, edge: d.c('ok'), lw: 4, r: 20 });
    d.text('S-CSCF に保存した届け先の記録', 150, 180, { size: 34, bold: true, role: 'ok' });
    const rows = [['公開の名前', 'この利用者'], ['連絡先（Contact）', 'この端末'], ['経路（Path）', 'P-CSCF 経由'], ['期限', '3600 秒（この例）']];
    rows.forEach(([k, v], i) => {
      const y = 232 + i * 44;
      d.withAlpha(r(b.store + 0.4 + i * 0.5, 0.5), () => {
        d.text(k, 150, y, { size: 30, role: 'inkSoft' });
        d.text(v, 520, y, { size: 32, bold: true });
      });
    });
    d.line({ x: 990, y: 300 }, { x: 1450, y: 480 }, { color: d.c('ok'), lw: 3, dash: [8, 8] });
  });
  cover(d, inside);
  if (inside <= 0) return;

  d.withAlpha(inside, () => {
    insideFrame(d, '登録の担当（S-CSCF）の中', 'scscf');
    // left: what arrived
    d.text('届いた答え', 260, 270, { size: 32, bold: true, role: 'inkSoft', align: 'center' });
    const recv: Pt = { x: 260, y: 345 };
    d.chip(recv.x, recv.y, 'response', 'answer', { outline: true, scale: 1.1 });
    // centre: what the S-CSCF kept since the 401
    d.panel(480, 228, 800, 590, { fill: d.c('panel'), edge: d.c('panelEdge'), lw: 3, r: 24, shadow: true });
    d.text('401 のときから持っている値', 520, 272, { size: 30, bold: true, role: 'inkSoft' });
    d.chip(600, 340, 'XRES', 'expected', { lock: true, scale: 1.05 });
    d.chip(790, 340, 'CK', 'key', { scale: 1.05 });
    d.chip(930, 340, 'IK', 'key', { scale: 1.05 });
    d.chip(1110, 340, 'nonce', 'challenge', { scale: 1.05 });
    const calc = { x: 880, y: 480 };
    const busy = window(t, b.calc, b.compare + 1, 0.4);
    d.panel(calc.x - 250, calc.y - 66, 500, 132, { fill: d.c('panel'), edge: busy > 0.5 ? d.c('focus') : d.c('panelEdge'), lw: 3 + 3 * busy, r: 16 });
    d.text('期待する答えの計算', calc.x, calc.y - 22, { size: 36, bold: true, align: 'center' });
    d.text('端末と同じ AKAv2-SHA-256', calc.x, calc.y + 28, { size: 28, role: 'inkSoft', align: 'center' });
    const feed = r(b.calc, 1.3);
    d.withAlpha(feed * (1 - r(b.calc + 1.3, 0.3)), () => {
      for (const [label, role, x] of [['XRES', 'expected', 600], ['CK', 'key', 790], ['IK', 'key', 930], ['nonce', 'challenge', 1110]] as const) {
        const p = mixPt({ x, y: 340 }, calc, feed);
        d.chip(p.x, p.y, label, role, { scale: 0.75 });
      }
    });
    const out = r(b.expected, 0.9, ease.out);
    const cmpY = 640;
    d.withAlpha(out, () => {
      const p = mixPt(calc, { x: 700, y: cmpY }, out);
      d.chip(p.x, p.y, '期待する答え', 'expected', { outline: true, scale: 1.0 });
    });
    const move = r(b.compare, 1.2);
    if (move > 0) {
      const p = mixPt(recv, { x: 1060, y: cmpY }, move);
      d.chip(p.x, p.y, 'response', 'answer', { outline: true, scale: 1.1 - 0.1 * move });
    }
    d.text('＝', 890, cmpY, { size: 56, bold: true, role: 'ok', align: 'center', alpha: r(b.compare + 1.4, 0.4) });
    d.check(1190, cmpY, r(b.compare + 1.4, 0.6), 'ok', 46);
    d.text('一致：K を持つ SIM からの答え', 880, 735, { size: 32, bold: true, role: 'ok', align: 'center', alpha: r(b.compare + 2, 0.5) });
    // right: the other checks
    const checks = ['同じ呼び出し（Call-ID）', '出した問い（nonce）への答え', '401 で示した方式'];
    d.text('ほかにも確かめる', 1580, 238, { size: 32, bold: true, role: 'inkSoft', align: 'center', alpha: r(b.checks, 0.5) });
    checks.forEach((c, i) => {
      const p = r(b.checks + 0.6 + i * 1.2, 0.5);
      d.withAlpha(p, () => {
        d.panel(1340, 300 + i * 120, 480, 90, { fill: d.c('panel'), edge: d.c('panelEdge'), lw: 3, r: 14 });
        d.text(c, 1380, 345 + i * 120, { size: 28, bold: true });
      });
      d.check(1780, 345 + i * 120, r(b.checks + 1.0 + i * 1.2, 0.5), 'ok', 36);
    });
  });
}

// S13: 200 OK, rspauth, and the two routes: Path and Service-Route.
export function s13(s: SceneCtx) {
  const { d, t, b } = s;
  const r = (a: number, du: number, c = ease.inOut) => ramp(t, a, du, c);
  const hops: Hop[] = [
    { from: 'scscf', to: 'icscf', at: b.send, dur: 1.6 },
    { from: 'icscf', to: 'pcscf', at: b.send + 1.9, dur: 1.6 },
    { from: 'pcscf', to: 'ue', at: b.send + 3.8, dur: 1.6 },
  ];
  const routes = t > b.path - 0.5;
  d.withCamera(WIDE, () => {
    map(d, {
      ue: { focus: window(t, b.rsp - 1, b.path - 0.5), badge: routes ? undefined : t > b.store + 1 ? '登録済み' : undefined, badgeRole: 'ok' },
      pcscf: { badge: routes ? undefined : '鍵を保持', badgeRole: 'key' },
      scscf: { badge: routes ? undefined : '登録済み', badgeRole: 'ok' },
      hss: { badge: '登録済み：この S-CSCF', badgeRole: 'ok' },
    }, { protectedLink: 1 });
    protectedLock(d, 1);
    const ueShelf = t > b.store ? [{ label: '期限', role: 'ok' as const }, { label: 'Service-Route', role: 'sip' as const }] : [{ label: 'CK', role: 'key' as const, lock: true }, { label: 'IK', role: 'key' as const, lock: true }];
    shelf(d, 'ue', ueShelf, { y: t > b.store ? NODES.ue.y - NODES.ue.h / 2 - 40 : undefined });
    shelf(d, 'pcscf', [{ label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
    shelf(d, 'scscf', [{ label: '届け先の記録', role: 'ok' }]);
    const m = route(d, t, hops, 'sipRes');
    if (m.pos) d.envelope(m.pos.x, m.pos.y + 22, '200 OK', 'sipRes', { scale: 0.75, alpha: m.alpha * (1 - r(b.send + 6.0, 0.4)) });
    callout(d, 'rspauth を確かめる：網も答えを知っていた', { x: 520, y: 770 }, { x: 260, y: 660 }, { alpha: window(t, b.rsp, b.store), role: 'ok', size: 30 });
    d.check(370, 470, window(t, b.rsp + 0.6, b.store, 0.3), 'ok', 44);

    // the two routes, in opposite directions, remembered by different ends
    const pathP = r(b.path, 1.6);
    const srP = r(b.sroute, 1.6);
    const y1 = 700, y2 = 790;
    if (srP > 0) {
      d.travel({ x: NODES.ue.x, y: y1 }, { x: NODES.scscf.x, y: y1 }, srP, 'sipReq', { lw: 6 });
      d.text('Service-Route：端末からサービスへ（端末が覚える）', 900, y1 - 34, { size: 30, bold: true, color: d.c('sip'), align: 'center', alpha: r(b.sroute + 0.8, 0.5) });
    }
    if (pathP > 0) {
      d.travel({ x: NODES.scscf.x, y: y2 }, { x: NODES.ue.x, y: y2 }, pathP, 'sipRes', { lw: 6 });
      d.text('Path：網からこの端末へ（S-CSCF が覚える）', 900, y2 - 34, { size: 30, bold: true, color: d.c('sip'), align: 'center', alpha: r(b.path + 0.8, 0.5) });
    }
  });
  msgCard(d, 110, 120, 1180, '200 OK', 'sipRes', [
    { name: 'Contact', value: '登録した連絡先と期限（例：3600 秒）' },
    { name: 'Service-Route', value: 'これから発信に使う道', role: 'sip' },
    { name: 'P-Associated-URI', value: '使える公開の名前' },
    { name: 'Authentication-Info', value: 'rspauth（網も答えを知っていた印）', role: 'ok' },
  ], window(t, b.card, b.send - 0.2, 0.5));
}
