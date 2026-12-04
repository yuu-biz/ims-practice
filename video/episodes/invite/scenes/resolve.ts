// S02: the S-CSCF serves A's side of the call and turns the number into
// a SIP URI with ENUM.
import { ramp, window } from '../../../src/anim.ts';
import { callout, map, route, type Hop, type SceneCtx } from '../../../src/kit.ts';
import { NODES } from '../topology.ts';
import { invite, WIDE } from './common.ts';
import { TEL } from './send.ts';

export function s02(s: SceneCtx) {
  const { d, t, b } = s;
  const hops: Hop[] = [
    { from: 'ueA', to: 'pcscf', at: -20, dur: 1.8 },
    { from: 'pcscf', to: 'scscf', at: -10, dur: 1.8 },
    { from: 'scscf', to: 'icscf', at: b.toI, dur: 1.8 },
  ];
  const S = NODES.scscf;
  d.withCamera(WIDE, () => {
    map(d, {
      scscf: { focus: window(t, 0, b.toI + 0.4), badge: t > b.arrived + 0.6 && t < b.toI + 1 ? '発信側として処理' : undefined, badgeRole: 'focus' },
      dns: { focus: window(t, b.enumQ + 0.8, b.newUri + 1) },
      icscf: { focus: window(t, b.toI + 1.5, s.dur + 1) },
    });
    const m = route(d, t, hops, 'sipReq', { inset: 95 });
    invite(d, m, t < b.newUri ? '宛先は電話番号' : '宛先は SIP の URI');

    // the lookup: S-CSCF asks the DNS, the DNS answers
    route(d, t, [{ from: 'scscf', to: 'dns', at: b.enumQ, dur: 1.4 }], 'dns');
    route(d, t, [{ from: 'dns', to: 'scscf', at: b.enumA, dur: 1.4 }], 'dnsRes');
    d.chip(S.x + 40, 410, '2.0.1.0.5.5.5.2.0.2.1.e164.arpa', 'inkSoft', { scale: 0.6, align: 'left', alpha: window(t, b.enumQ + 0.5, b.enumA - 0.1) });
    d.chip(S.x + 40, 410, 'sip:+12025550102@…', 'sip', { scale: 0.7, align: 'left', alpha: window(t, b.enumA + 1.4, b.newUri - 0.1) });

    // what S-CSCF holds below its box
    const reg = window(t, b.reg, b.tel - 0.1);
    d.chip(S.x, 745, 'A は登録済み', 'ok', { scale: 0.85, alpha: reg });
    d.withAlpha(reg, () => d.check(S.x - 180, 745, ramp(t, b.reg + 0.2, 0.5), 'ok', 36));
    d.chip(S.x, 745, TEL, 'focus', { scale: 0.85, alpha: window(t, b.tel, b.newUri) });
    callout(d, 'sip:+12025550102@\nims.mnc001.mcc001.3gppnetwork.org', { x: S.x, y: 775 }, { x: S.x, y: 705 }, { alpha: window(t, b.newUri, b.toI + 0.8), role: 'sip', size: 30 });
  });
}
