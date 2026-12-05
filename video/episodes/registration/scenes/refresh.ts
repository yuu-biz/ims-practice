// Probe scene: the refresh REGISTER before the binding expires. Built
// only from the parts the main video already has (map, route, shelf,
// callout), to see how much a new scene costs.
import { ramp, window } from '../../../src/anim.ts';
import { NODES } from '../topology.ts';
import { callout, map, route, shelf, type Hop, type SceneCtx } from '../../../src/kit.ts';

const WIDE = { x: 960, y: 540, zoom: 1 };

export function refresh(s: SceneCtx) {
  const { d, t, b } = s;
  const req: Hop[] = [
    { from: 'ue', to: 'pcscf', at: b.send, dur: 1.6 },
    { from: 'pcscf', to: 'icscf', at: b.send + 2.4, dur: 1.6 },
    { from: 'icscf', to: 'scscf', at: b.toS, dur: 1.6 },
  ];
  const res: Hop[] = [
    { from: 'scscf', to: 'icscf', at: b.ok, dur: 1.5 },
    { from: 'icscf', to: 'pcscf', at: b.ok + 1.8, dur: 1.5 },
    { from: 'pcscf', to: 'ue', at: b.ok + 3.6, dur: 1.5 },
  ];
  // the time left on the binding: low before the refresh, back to 3600 after
  const left = t < b.timer ? 240 - Math.round(t * 4) : 3600;
  const fresh = t >= b.timer;
  d.withCamera(WIDE, () => {
    map(d, {
      ue: { focus: window(t, 0, b.send + 1), badge: t > b.ok + 5.4 ? '登録済み（更新）' : '登録済み', badgeRole: 'ok' },
      pcscf: { badge: '鍵を保持', badgeRole: 'key' },
      icscf: { focus: window(t, b.send + 4, b.toS + 1) },
      scscf: { focus: window(t, b.toS + 1.5, b.ok + 1), badge: '登録済み', badgeRole: 'ok' },
      hss: { badge: '登録済み：この S-CSCF', badgeRole: 'ok', focus: window(t, b.uar + 1, b.saa + 1.5) },
    }, { protectedLink: 1 });
    shelf(d, 'ue', [{ label: 'CK', role: 'key', lock: true }, { label: 'IK', role: 'key', lock: true }]);
    shelf(d, 'pcscf', [{ label: 'CK', role: 'key' }, { label: 'IK', role: 'key' }]);
    shelf(d, 'scscf', [{ label: `期限 ${left} 秒`, role: fresh ? 'ok' : 'focus' }]);

    const m = route(d, t, req, 'sipReq');
    if (m.pos && t < b.toS + 2.2) d.envelope(m.pos.x, m.pos.y - 20, 'REGISTER', 'sipReq', { scale: 0.75, sub: '更新', alpha: m.alpha });
    const q = route(d, t, [{ from: 'icscf', to: 'hss', at: b.uar, dur: 1.5 }], 'dia');
    if (q.pos && t < b.uaa) d.envelope(q.pos.x - 70, q.pos.y, '担当は？', 'dia', { scale: 0.78, alpha: q.alpha });
    const a = route(d, t, [{ from: 'hss', to: 'icscf', at: b.uaa, dur: 1.5 }], 'diaRes');
    if (a.pos && t < b.toS) d.envelope(a.pos.x + 80, a.pos.y, 'この S-CSCF', 'diaRes', { scale: 0.78, alpha: a.alpha });
    callout(d, '保護された区間から・登録済みの連絡先', { x: 1480, y: 770 }, { x: 1580, y: 700 }, { alpha: window(t, b.check, b.noChallenge), role: 'ok', size: 30 });
    callout(d, '新しい 401 は出さない（この実装）', { x: 1480, y: 770 }, { x: 1580, y: 700 }, { alpha: window(t, b.noChallenge, b.sar), role: 'focus', size: 30 });
    const sar = route(d, t, [{ from: 'scscf', to: 'hss', at: b.sar, dur: 1.5 }], 'dia');
    if (sar.pos && t < b.saa) d.envelope(sar.pos.x + 90, sar.pos.y, '更新しました', 'dia', { scale: 0.78, alpha: sar.alpha });
    route(d, t, [{ from: 'hss', to: 'scscf', at: b.saa, dur: 1.5 }], 'diaRes');
    const ok = route(d, t, res, 'sipRes');
    if (ok.pos) d.envelope(ok.pos.x, ok.pos.y + 22, '200 OK', 'sipRes', { scale: 0.75, sub: 'expires=3600', alpha: ok.alpha * (1 - ramp(t, b.ok + 5.6, 0.4)) });
  });
  // the protected link stays drawn as on the main map
  const mid = { x: (NODES.ue.x + NODES.pcscf.x) / 2, y: NODES.ue.y };
  d.panel(mid.x - 30, mid.y - 30, 60, 60, { fill: d.c('panel'), edge: d.c('lockedLink'), lw: 4, r: 30 });
  d.lock(mid.x, mid.y + 2, 1.1, d.c('lockedLink'));
}
