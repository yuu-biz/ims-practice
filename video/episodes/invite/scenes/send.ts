// S01: UE A sends the INVITE; the P-CSCF finds that it comes from the UE
// and puts the caller's name on it.
import { ramp, window } from '../../../src/anim.ts';
import { callout, map, msgCard, route, type Hop, type SceneCtx } from '../../../src/kit.ts';
import { NODES } from '../topology.ts';
import { invite, WIDE } from './common.ts';

export const TEL = 'tel:+1-202-555-0102';
const SUB = '宛先は電話番号';

export function s01(s: SceneCtx) {
  const { d, t, b } = s;
  const hops: Hop[] = [
    { from: 'ueA', to: 'pcscf', at: b.toP, dur: 1.8 },
    { from: 'pcscf', to: 'scscf', at: b.toS, dur: 1.8 },
  ];
  d.withCamera(WIDE, () => {
    map(d, {
      ueA: { focus: window(t, b.q, b.toP + 1.4) },
      ueB: { focus: window(t, 0, b.card + 0.4), badge: t > b.card + 0.8 && t < b.toP + 1 ? '居場所を A は知らない' : undefined, badgeRole: 'inkSoft' },
      pcscf: { focus: window(t, b.toP + 1.5, b.toS + 0.4), badge: t > b.orig + 0.8 ? '発信側の通過' : undefined, badgeRole: 'focus' },
      scscf: { focus: window(t, b.toS + 1.4, s.dur + 1) },
    });
    const m = route(d, t, hops, 'sipReq', { inset: 95, appear: b.toP - 0.4 });
    invite(d, m, SUB, 1 - ramp(t, b.card - 0.3, 0.3) * (1 - ramp(t, b.toP - 0.4, 0.4)));

    // what the P-CSCF finds in the Route, then what it adds
    callout(d, '「term」の印が無い', { x: NODES.pcscf.x, y: 790 }, { x: NODES.pcscf.x, y: 705 }, { alpha: window(t, b.orig + 0.6, b.pai - 0.1), role: 'focus', size: 32 });
    d.chip(NODES.pcscf.x, 735, 'P-Asserted-Identity', 'sip', { scale: 0.85, note: 'A の公開の名前', alpha: ramp(t, b.pai, 0.5) * (1 - ramp(t, b.toS + 1.2, 0.5)) });
  });
  msgCard(d, 900, 110, 980, 'INVITE（A が送る）', 'sipReq', [
    { name: 'Request-URI', value: `電話番号 ${TEL}`, role: 'focus' },
    { name: 'Route', value: 'P-CSCF ＋ Service-Route' },
    { name: 'Supported', value: '100rel, timer, 199, precondition' },
    { name: 'SDP', value: 'A の音声の受け取り先（オファー）' },
  ], window(t, b.card, b.toP - 0.3, 0.5));
}
