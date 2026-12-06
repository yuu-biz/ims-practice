// The 401 and what the handset does with it. These two scenes are the
// trial clip: a message arrives, a node checks it, new values are
// computed, and the long-term key and RES stay where they are.
import { camera, ease, mixPt, ramp, window, type Pt } from '../../../src/anim.ts';
import { H, W } from '../../../src/draw.ts';
import { NODES, anchors } from '../topology.ts';
import { callout, map, miniMap, route, shelf, shelfSlot, type Hop, type SceneCtx } from '../../../src/kit.ts';

const WIDE = { x: 960, y: 540, zoom: 1 };

// S09: the S-CSCF answers the first REGISTER with 401. The P-CSCF keeps
// CK and IK; RAND and AUTN reach the handset.
export function s09(s: SceneCtx) {
  const { d, t, b } = s;
  const r = (a: number, du: number, c = ease.inOut) => ramp(t, a, du, c);

  const zoomIn = r(b.zoomUE, 2.4, ease.in);
  const cam = camera(t, [
    { at: 0, dur: 0, view: WIDE },
    { at: b.zoomUE, dur: 2.4, view: { x: NODES.ue.x, y: NODES.ue.y, zoom: 7 } },
  ]);

  const keysOut = r(b.strip, 1.6);
  const pcscfKeys = ['CK', 'IK'];

  d.withCamera(cam, () => {
    map(d, {
      scscf: { badge: '認証待ち', badgeRole: 'focus', focus: window(t, 0, b.send + 1) },
      pcscf: { focus: window(t, b.strip - 1, b.toUE + 0.5), badge: keysOut > 0.9 ? '鍵を保持' : undefined, badgeRole: 'key' },
      ue: { focus: window(t, b.toUE + 1.5, s.dur + 1) },
    });
    shelf(d, 'scscf', [{ label: 'XRES', role: 'expected', lock: true }, { label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);

    // the 401 goes back the way the REGISTER came: S-CSCF, I-CSCF, P-CSCF, UE
    const hops: Hop[] = [
      { from: 'scscf', to: 'icscf', at: b.send, dur: 1.6 },
      { from: 'icscf', to: 'pcscf', at: b.send + 1.9, dur: 1.6 },
      { from: 'pcscf', to: 'ue', at: b.toUE, dur: 1.8 },
    ];
    const m = route(d, t, hops, 'sipRes');
    const ready = r(b.card + 0.5, 0.5);
    const env = m.pos ?? { x: NODES.scscf.x - NODES.scscf.w / 2 - 70, y: NODES.scscf.y + 30 };
    const what = keysOut > 0.5 ? 'RAND・AUTN' : 'RAND・AUTN・CK・IK';
    d.withAlpha(Math.min(ready, m.pos ? m.alpha : 1) * (1 - r(b.toUE + 2.0, 0.4)), () => {
      d.envelope(env.x, env.y + 22, '401', 'sipRes', { scale: 0.8, sub: what });
    });
    // CK and IK lift out of the 401 at the P-CSCF and stay there
    pcscfKeys.forEach((k, i) => {
      if (keysOut <= 0) return;
      const [, arrive] = anchors('icscf', 'pcscf', 'res');
      const from = { x: arrive.x + 60, y: arrive.y + 40 };
      const to = shelfSlot(d, 'pcscf', pcscfKeys, i);
      const p = mixPt(from, to, keysOut);
      d.chip(p.x, p.y, k, 'key', { scale: 0.45 + 0.17 * keysOut });
    });
    // RAND and AUTN land in the handset
    const landed = r(b.toUE + 1.8, 0.6);
    if (landed > 0) shelf(d, 'ue', [{ label: 'RAND', role: 'challenge', alpha: landed }, { label: 'AUTN', role: 'challenge', alpha: landed }]);

    callout(d, '401 =「答えてください」', { x: 1520, y: 770 }, { x: 1520, y: 720 }, { alpha: window(t, b.meaning, b.send + 0.5), size: 38 });
    callout(d, 'CK・IK は窓口で取り出す', { x: 680, y: 770 }, { x: 680, y: 720 }, { alpha: window(t, b.strip + 0.4, b.toUE - 0.2), role: 'key', size: 34 });
  });

  // what the 401 holds, shown once, large, before it leaves
  const cardA = window(t, b.card, b.send - 0.2, 0.5);
  d.withAlpha(cardA, () => {
    const x = 210, y = 160, w = 900, h = 330;
    d.panel(x, y, w, h, { shadow: true, edge: d.c('sip'), lw: 4, dash: [18, 10] });
    d.text('401 Unauthorized', x + 40, y + 52, { size: 44, bold: true, color: d.c('sip') });
    d.text('WWW-Authenticate: Digest algorithm=AKAv2-SHA-256（AKAv1-MD5 も併記）', x + 40, y + 108, { size: 26, mono: true, role: 'inkSoft' });
    const row1 = y + 186;
    d.chip(x + 40, row1, 'RAND', 'challenge', { align: 'left' });
    d.chip(x + 230, row1, 'AUTN', 'challenge', { align: 'left' });
    d.text('nonce（端末への問い）', x + 430, row1, { size: 32, bold: true, role: 'challenge' });
    const row2 = y + 270;
    d.chip(x + 40, row2, 'CK', 'key', { align: 'left' });
    d.chip(x + 180, row2, 'IK', 'key', { align: 'left' });
    d.text('鍵（窓口のP-CSCFあて）', x + 330, row2, { size: 32, bold: true, role: 'key' });
  });

  // fade to the inside of the handset at the end of the zoom
  d.withAlpha(ramp(t, b.zoomUE + 1.6, 0.8), () => {
    d.ctx.fillStyle = d.c('bg');
    d.ctx.fillRect(0, 0, W, H);
  });
  void zoomIn;
}

// S10: inside the handset. The SIM checks AUTN, derives RES, CK and IK,
// and the handset computes the answer from them. Only the answer leaves.
export function s10(s: SceneCtx) {
  const { d, t, b } = s;
  const r = (a: number, du: number, c = ease.inOut) => ramp(t, a, du, c);

  const exit = t >= b.zoomOut ? 1 : 0;
  const inside = r(0, 0.7) * (1 - r(b.zoomOut, 0.5));

  // ----- the map, seen again at the end: the protected link appears
  if (exit > 0) {
    const cam = camera(t, [
      { at: 0, dur: 0, view: { x: NODES.ue.x, y: NODES.ue.y, zoom: 7 } },
      { at: b.zoomOut + 0.4, dur: 2.6, view: WIDE },
    ]);
    d.withCamera(cam, () => {
      const lock = r(b.protect, 1.4);
      map(d, {
        ue: { focus: window(t, b.protect - 0.5, b.protectEnd) },
        pcscf: { focus: window(t, b.protect - 0.5, b.protectEnd), badge: '鍵を保持', badgeRole: 'key' },
        scscf: { badge: '認証待ち', badgeRole: 'focus' },
      }, { protectedLink: lock });
      shelf(d, 'ue', [{ label: 'CK', role: 'key', lock: true }, { label: 'IK', role: 'key', lock: true }]);
      shelf(d, 'pcscf', [{ label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
      shelf(d, 'scscf', [{ label: 'XRES', role: 'expected', lock: true }, { label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
      if (lock > 0) {
        const mid = { x: (NODES.ue.x + NODES.pcscf.x) / 2, y: NODES.ue.y };
        d.withScale(mid.x, mid.y, d.pop(lock), () => {
          d.panel(mid.x - 34, mid.y - 34, 68, 68, { fill: d.c('panel'), edge: d.c('lockedLink'), lw: 4, r: 34 });
          d.lock(mid.x, mid.y + 2, 1.3, d.c('lockedLink'));
        });
        callout(d, '端末と窓口のあいだだけを保護する', { x: 450, y: 760 }, { x: mid.x, y: mid.y + 40 }, { alpha: window(t, b.protect + 0.8, b.protectEnd), role: 'lockedLink' });
      }
    });
  }
  if (inside <= 0) return;

  d.withAlpha(inside, () => {
    // the frame that says where we are, and the small map
    d.panel(36, 128, W - 72, 712, { fill: d.c('bg'), edge: d.c('focus'), lw: 4, r: 28 });
    d.text('端末の中', 80, 176, { size: 40, bold: true, role: 'focus' });
    miniMap(d, 1262, 20, 0.15, ['ue'], 1);

    // left: the question that arrived
    const open = r(b.split, 1.4);
    d.text('届いた問い', 250, 238, { size: 32, bold: true, role: 'inkSoft', align: 'center' });
    const randAt = { x: 250, y: 300 };
    const autnAt = { x: 250, y: 392 };
    d.chip(randAt.x, randAt.y, 'RAND', 'challenge', { scale: 1.1 });
    d.chip(autnAt.x, autnAt.y, 'AUTN', 'challenge', { scale: 1.1 });
    const sqnAt = { x: 250, y: 565 };
    const macAt = { x: 250, y: 708 };
    d.withAlpha(open, () => {
      d.line({ x: 250, y: 427 }, { x: 250, y: 462 }, { color: d.c('challenge'), lw: 3 });
      d.panel(96, 462, 308, 348, { fill: d.c('panel'), edge: d.c('challenge'), lw: 3, r: 14, dash: [8, 6] });
      d.text('AUTN の中身', 250, 500, { size: 30, bold: true, role: 'challenge', align: 'center' });
      d.chip(sqnAt.x, sqnAt.y, 'SQN', 'challenge', { outline: true });
      d.text('（隠した番号）', 250, 615, { size: 26, role: 'inkSoft', align: 'center' });
      d.chip(macAt.x, macAt.y, 'MAC', 'challenge');
      d.text('（網が付けた印）', 250, 756, { size: 26, role: 'inkSoft', align: 'center' });
    });

    // centre: the SIM card
    const sim = { x: 470, y: 160, w: 820, h: 650 };
    d.panel(sim.x, sim.y, sim.w, sim.h, { fill: d.c('panel'), edge: d.c('secret'), lw: 4, r: 30, shadow: true });
    d.text('SIM（USIM / ISIM）', sim.x + 32, sim.y + 46, { size: 36, bold: true, role: 'secret' });
    const kAt = { x: sim.x + 95, y: sim.y + 128 };
    d.withScale(kAt.x, kAt.y, 1 + 0.12 * window(t, b.key, b.key + 3.5, 0.5), () => {
      d.chip(kAt.x, kAt.y, 'K', 'secret', { lock: true, scale: 1.3 });
    });
    d.text('網（HSS）と共有する鍵', kAt.x + 95, kAt.y, { size: 30, bold: true, role: 'secret' });
    const msAt = { x: sim.x + 660, y: sim.y + 128 };
    d.text('受け入れた最後の番号', msAt.x, msAt.y - 52, { size: 26, role: 'inkSoft', align: 'center' });
    d.chip(msAt.x, msAt.y, 'SQN_MS', 'inkSoft', { scale: 0.9 });
    d.check(msAt.x + 120, msAt.y, r(b.sqn + 0.3, 0.6), 'ok', 40);
    callout(d, 'K は SIM の外へ出ない', { x: sim.x + 410, y: sim.y + 198 }, null, { alpha: window(t, b.keyStays, b.keyStays + 5.6), role: 'secret', size: 32 });

    // the calculation inside the SIM
    const calc = { x: sim.x + 410, y: sim.y + 300 };
    const busy = window(t, b.mac, b.derive + 2.5, 0.4);
    d.panel(calc.x - 200, calc.y - 62, 400, 124, { fill: d.c('panel'), edge: busy > 0.5 ? d.c('focus') : d.c('panelEdge'), lw: 3 + 3 * busy, r: 16 });
    d.text('計算', calc.x, calc.y - 18, { size: 40, bold: true, align: 'center' });
    d.text('K・RAND・SQN から', calc.x, calc.y + 30, { size: 28, role: 'inkSoft', align: 'center' });

    // copies of K, RAND and SQN go into the calculation; the K chip stays
    const feed = r(b.mac, 1.4);
    d.withAlpha(feed * (1 - r(b.mac + 1.4, 0.3)), () => {
      for (const [label, role, from] of [['K', 'secret', kAt], ['RAND', 'challenge', randAt], ['SQN', 'challenge', sqnAt]] as const) {
        const p = mixPt(from, calc, feed);
        d.chip(p.x, p.y, label, role, { scale: 0.8 });
      }
    });

    // check 1: the MAC the SIM computes against the MAC in AUTN
    const cmpY = sim.y + 455;
    const xmacOut = r(b.mac + 1.6, 1.0, ease.out);
    d.withAlpha(xmacOut * (1 - r(b.derive - 0.6, 0.5)), () => {
      const p = mixPt(calc, { x: calc.x - 190, y: cmpY }, xmacOut);
      d.chip(p.x, p.y, '計算したMAC', 'challenge', { outline: true, scale: 0.95 });
      const macIn = r(b.mac + 2.2, 1.2);
      const q = mixPt(macAt, { x: calc.x + 170, y: cmpY }, macIn);
      d.chip(q.x, q.y, 'MAC', 'challenge', { scale: 0.95 });
      d.text('＝', calc.x + 30, cmpY, { size: 56, bold: true, alpha: r(b.match, 0.4), role: 'ok', align: 'center' });
      d.check(calc.x + 290, cmpY, r(b.match, 0.6), 'ok', 46);
      d.text('一致：K を知るホーム網が作った問い', calc.x, cmpY + 70, { size: 30, bold: true, role: 'ok', align: 'center', alpha: r(b.match + 0.4, 0.5) });
    });
    d.text('SQN が新しい：使い回しではない', msAt.x - 20, msAt.y + 60, { size: 26, bold: true, role: 'ok', align: 'center', alpha: window(t, b.sqn + 0.3, b.derive + 6) });

    // the SIM derives RES, CK and IK: new values, out of the calculation
    const rowY = sim.y + 560;
    const resAt = { x: sim.x + 200, y: rowY };
    const ckAt = { x: sim.x + 410, y: rowY };
    const ikAt = { x: sim.x + 600, y: rowY };
    const derived = [['RES', 'answer', resAt], ['CK', 'key', ckAt], ['IK', 'key', ikAt]] as const;
    derived.forEach(([label, role, pos], k) => {
      const p = r(b.derive + k * 0.5, 0.9, ease.out);
      if (p <= 0) return;
      const at = mixPt(calc, pos, p);
      d.chip(at.x, at.y, label, role, { lock: t > b.stays, scale: 1.15 });
    });

    // right: outside the SIM, the handset computes the answer
    const ans = { x: 1590, y: 470 };
    callout(d, 'P-CSCF が受け取った\nCK・IK と同じ値', { x: 1590, y: 560 }, { x: ikAt.x + 70, y: ikAt.y }, { alpha: window(t, b.sameKeys, b.answer - 0.3), role: 'key', size: 32 });
    d.withAlpha(r(b.answer, 0.6), () => {
      d.panel(ans.x - 245, ans.y - 90, 490, 180, { fill: d.c('panel'), edge: window(t, b.answer + 0.8, b.response + 1.2) > 0.5 ? d.c('focus') : d.c('panelEdge'), lw: 4, r: 16 });
      d.text('答えの計算', ans.x, ans.y - 42, { size: 38, bold: true, align: 'center' });
      d.text('AKAv2-SHA-256', ans.x, ans.y + 8, { size: 28, mono: true, role: 'inkSoft', align: 'center' });
      d.text('RES・IK・CK と nonce などから', ans.x, ans.y + 50, { size: 26, role: 'inkSoft', align: 'center' });
    });
    // copies of RES, CK and IK go in; the originals stay in the SIM
    const feed2 = r(b.answer + 0.8, 1.4);
    d.withAlpha(feed2 * (1 - r(b.answer + 2.2, 0.3)), () => {
      for (const [label, role, from] of derived) {
        const p = mixPt(from, ans, feed2);
        d.chip(p.x, p.y, label, role, { scale: 0.8 });
      }
    });
    // the answer: a new value, drawn with a dashed edge unlike RES
    const resp = r(b.response, 1.0, ease.out);
    const respAt = mixPt(ans, { x: ans.x, y: ans.y + 185 }, resp);
    callout(d, 'RES そのものではなく、\n計算した答え', { x: 1590, y: 760 }, null, { alpha: window(t, b.response + 0.4, b.stays), role: 'answer', size: 30 });

    // the answer goes into the second REGISTER; nothing else leaves
    const pack = r(b.pack, 1.2);
    const regAt = { x: 1590, y: 250 };
    d.withAlpha(pack, () => d.envelope(regAt.x, regAt.y, 'REGISTER（2回目）', 'sipReq', { scale: 0.95 }));
    if (resp > 0) {
      const p = pack > 0 ? mixPt(respAt, { x: regAt.x, y: regAt.y + 72 }, pack) : respAt;
      d.chip(p.x, p.y, 'response', 'answer', { outline: true, scale: 1.1 - 0.3 * pack, alpha: resp });
    }
    callout(d, '送るのは答えだけ', { x: 1590, y: 760 }, null, { alpha: window(t, b.stays, b.zoomOut), role: 'focus', size: 34 });
  });
}
