// The whole exchange at a glance, what happens after registration, and
// what changed.
import { ease, lerp, ramp, window } from '../../../src/anim.ts';
import { W, type MsgKind } from '../../../src/draw.ts';
import { callout, type SceneCtx } from '../../../src/kit.ts';

const COLS = { ue: 230, pcscf: 600, icscf: 970, scscf: 1340, hss: 1700 } as const;
type Col = keyof typeof COLS;
const NAMES: Record<Col, string> = { ue: 'UE', pcscf: 'P-CSCF', icscf: 'I-CSCF', scscf: 'S-CSCF', hss: 'HSS' };

const ROWS: [Col, Col, string, MsgKind, number][] = [
  ['ue', 'pcscf', 'REGISTER', 'sipReq', 1], ['pcscf', 'icscf', 'REGISTER', 'sipReq', 1],
  ['icscf', 'hss', '担当は？', 'dia', 0], ['hss', 'icscf', '必要な条件', 'diaRes', 0],
  ['icscf', 'scscf', 'REGISTER', 'sipReq', 1],
  ['scscf', 'hss', '認証の材料を', 'dia', 0], ['hss', 'scscf', '認証ベクトル', 'diaRes', 0],
  ['scscf', 'icscf', '401', 'sipRes', 2], ['icscf', 'pcscf', '401', 'sipRes', 2], ['pcscf', 'ue', '401', 'sipRes', 2],
  ['ue', 'pcscf', 'REGISTER（答え）', 'sipReq', 3], ['pcscf', 'icscf', 'REGISTER（答え）', 'sipReq', 3],
  ['icscf', 'hss', '担当は？', 'dia', 0], ['hss', 'icscf', 'この S-CSCF', 'diaRes', 0],
  ['icscf', 'scscf', 'REGISTER（答え）', 'sipReq', 3],
  ['scscf', 'hss', '登録しました', 'dia', 0], ['hss', 'scscf', 'サービスの情報', 'diaRes', 0],
  ['scscf', 'icscf', '200 OK', 'sipRes', 4], ['icscf', 'pcscf', '200 OK', 'sipRes', 4], ['pcscf', 'ue', '200 OK', 'sipRes', 4],
];

// S14: the sequence of this example, drawn row by row.
export function s14(s: SceneCtx) {
  const { d, t, b } = s;
  const top = 200, step = 30;
  for (const c of Object.keys(COLS) as Col[]) {
    const x = COLS[c];
    d.panel(x - 90, 120, 180, 56, { fill: d.c('panel'), lw: 3, r: 12 });
    d.text(NAMES[c], x, 149, { size: 28, bold: true, mono: true, align: 'center' });
    d.line({ x, y: 180 }, { x, y: top + ROWS.length * step + 10 }, { color: d.c('panelEdge'), lw: 3, dash: [6, 8] });
  }
  const hl = (g: number) => (g === 1 || g === 3 ? window(t, b.registers, b.challenge + 0.2, 0.4) : g === 2 ? window(t, b.challenge, b.caveat, 0.4) : 0);
  ROWS.forEach(([from, to, label, kind, group], i) => {
    const p = ramp(t, b.draw + i * 0.42, 0.5);
    if (p <= 0) return;
    const y = top + i * step;
    const a = { x: COLS[from], y }, z = { x: COLS[to], y };
    const h = hl(group);
    const dim = t > b.registers && h < 0.5 ? 0.35 : 1;
    d.withAlpha(dim, () => {
      d.travel(a, z, p, kind, { lw: 4 + 2 * h });
      d.text(label, (a.x + z.x) / 2, y - 13, { size: 24 + 4 * h, bold: true, color: d.msgStyle(kind).color, align: 'center', alpha: p });
    });
  });
  // the groups that matter
  const g1 = window(t, b.registers, b.challenge + 0.2, 0.4);
  const g2 = window(t, b.challenge, b.caveat, 0.4);
  callout(d, 'REGISTER 1回目', { x: 1890 - 130, y: top + 2 * step }, null, { alpha: g1, role: 'sip', size: 32 });
  callout(d, 'REGISTER 2回目', { x: 1890 - 130, y: top + 12 * step }, null, { alpha: g1, role: 'sip', size: 32 });
  callout(d, '問い（401）1回', { x: 1890 - 130, y: top + 8 * step }, null, { alpha: g2, role: 'focus', size: 32 });
}

// S15: after registration. No call yet; the binding expires unless the
// handset refreshes it.
export function s15(s: SceneCtx) {
  const { d, t, b } = s;
  d.ctx.save();
  d.ctx.translate(0, 80);
  // the handset's registration state, with the time left
  const total = 3600;
  // The clock runs fast: the first stretch stops well before 0, the
  // second reaches 0 exactly at the expiry.
  const run1 = (total * 0.85) / (b.refresh - b.timer);
  const run2 = total / (b.expire - b.refresh - 4);
  const left = t < b.timer ? total
    : t < b.refresh ? Math.max(0, total - Math.round((t - b.timer) * run1))
    : t < b.refresh + 4 ? total
    : t < b.expire ? Math.max(0, total - Math.round((t - b.refresh - 4) * run2)) : 0;
  d.text('（時間を早送りして表示）', 400, 540, { size: 26, role: 'inkSoft', align: 'center', alpha: ramp(t, b.timer, 0.5) });
  const expired = t > b.expire + 4.2;
  d.panel(120, 160, 560, 340, { shadow: true, edge: expired ? d.c('fail') : d.c('ok'), lw: 4, r: 24 });
  d.text('端末の登録', 400, 220, { size: 38, bold: true, align: 'center' });
  d.text(expired ? '期限切れ' : '登録済み', 400, 300, { size: 52, bold: true, role: expired ? 'fail' : 'ok', align: 'center' });
  d.text(`残り ${left} 秒`, 400, 400, { size: 48, bold: true, mono: true, role: left < 600 ? 'focus' : 'ink', align: 'center' });
  d.text('3600 秒はこの例のラボで網が決めた値', 400, 460, { size: 24, role: 'inkSoft', align: 'center', alpha: ramp(t, b.timer, 0.6) });

  // a call is a different procedure
  const call = window(t, 0.4, b.timer + 2, 0.5);
  d.withAlpha(call, () => {
    d.panel(800, 160, 1000, 340, { fill: d.c('panel'), edge: d.c('panelEdge'), lw: 3, r: 24, dash: [14, 10] });
    d.text('通話は、まだ始まっていない', 1300, 220, { size: 38, bold: true, align: 'center' });
    d.envelope(1060, 330, 'INVITE', 'sipReq', { scale: 0.85, sub: '相手を呼び出す' });
    d.text('→', 1300, 330, { size: 56, bold: true, role: 'inkFaint', align: 'center' });
    d.panel(1400, 290, 300, 80, { fill: d.c('panel'), edge: d.c('media'), lw: 3, r: 40 });
    d.text('声（RTP）', 1550, 330, { size: 32, bold: true, color: d.c('media'), align: 'center' });
    d.text('別の手順。登録はその前の準備', 1300, 440, { size: 30, role: 'inkSoft', align: 'center' });
  });

  // refresh before expiry
  const re = window(t, b.refresh - 1, b.expire - 0.5, 0.5);
  d.withAlpha(re, () => {
    d.panel(800, 160, 1000, 340, { fill: d.c('panel'), edge: d.c('ok'), lw: 4, r: 24 });
    d.text('期限の前に更新する', 1300, 220, { size: 38, bold: true, role: 'ok', align: 'center' });
    const p = ramp(t, b.refresh, 1.6);
    const q = ramp(t, b.refresh + 2.0, 1.6);
    d.travel({ x: 880, y: 320 }, { x: 1720, y: 320 }, p, 'sipReq', { lw: 5 });
    if (p > 0 && p < 1) d.envelope(lerp(880, 1720, p), 290, 'REGISTER', 'sipReq', { scale: 0.6 });
    d.travel({ x: 1720, y: 400 }, { x: 880, y: 400 }, q, 'sipRes', { lw: 5 });
    if (q > 0 && q < 1) d.envelope(lerp(1720, 880, q), 430, '200 OK', 'sipRes', { scale: 0.6 });
    d.text('保護された区間を通る更新', 1300, 470, { size: 28, role: 'inkSoft', align: 'center' });
  });

  // without a refresh, the binding goes
  const ex = ramp(t, b.expire, 0.6);
  d.withAlpha(ex, () => {
    d.panel(800, 160, 1000, 340, { fill: d.c('panel'), edge: d.c('fail'), lw: 4, r: 24 });
    d.text('更新しないと', 1300, 220, { size: 38, bold: true, role: 'fail', align: 'center' });
    const gone = ramp(t, b.expire + 4.2, 1.0);
    d.panel(1000, 280, 600, 110, { fill: d.c('panel'), edge: d.c('ok'), lw: 3, r: 16, dash: [10, 8] });
    d.text('S-CSCF の届け先の記録', 1300, 335, { size: 34, bold: true, role: 'ok', align: 'center', alpha: 1 - gone });
    d.line({ x: 1010, y: 335 }, { x: lerp(1010, 1590, gone), y: 335 }, { color: d.c('fail'), lw: 6 });
    d.text('この端末へ電話を届けられない', 1300, 450, { size: 32, bold: true, role: 'fail', align: 'center', alpha: gone });
  });
  callout(d, 'この例の実装は、保護された区間からの更新に新しい問いを出さない', { x: W / 2, y: 640 }, null, { alpha: window(t, b.refresh + 4.5, b.expire - 0.5), role: 'inkSoft', size: 30, bold: false });
  d.ctx.restore();
}

// S16: before and after, for each role.
export function s16(s: SceneCtx) {
  const { d, t, b } = s;
  d.ctx.save();
  d.ctx.translate(0, 50);
  const rows: [string, string, string][] = [
    ['端末', 'IP 接続と窓口の場所だけ', '期限、Service-Route、保護された区間'],
    ['網の窓口', 'この端末を知らない', '鍵 CK・IK、この端末への経路'],
    ['登録の担当', '記録なし', '届け先の記録（名前・連絡先・Path・期限）'],
    ['加入者情報', '契約の情報', '担当の S-CSCF と、登録済みの状態'],
  ];
  const x0 = 110, x1 = 420, x2 = 860, y0 = 200;
  d.text('前', x1 + 200, y0 - 40, { size: 40, bold: true, role: 'inkSoft', align: 'center', alpha: ramp(t, 0.4, 0.5) });
  d.text('後', x2 + 470, y0 - 40, { size: 40, bold: true, role: 'ok', align: 'center', alpha: ramp(t, b.after, 0.5) });
  rows.forEach(([who, before, after], i) => {
    const y = y0 + 40 + i * 140;
    d.withAlpha(ramp(t, 0.6 + i * 0.4, 0.5), () => {
      d.text(who, x0, y, { size: 38, bold: true });
      d.panel(x1, y - 50, 410, 100, { fill: d.c('panel'), edge: d.c('panelEdge'), lw: 3, r: 14 });
      d.text(before, x1 + 205, y, { size: 30, role: 'inkSoft', align: 'center' });
    });
    const p = ramp(t, b.after + i * 2.6, 0.7, ease.out);
    d.withAlpha(p, () => {
      d.text('→', (x1 + 410 + x2) / 2, y, { size: 44, bold: true, role: 'ok', align: 'center' });
      d.panel(x2, y - 50, 940, 100, { fill: d.c('panel'), edge: d.c('ok'), lw: 4, r: 14 });
      d.text(after, x2 + 470, y, { size: 34, bold: true, align: 'center' });
    });
  });
  d.ctx.restore();
}

// S17: sources and credits.
export function s17(s: SceneCtx) {
  const { d, t } = s;
  const a = ramp(t, 0.3, 0.8);
  d.withAlpha(a, () => {
    d.text('この動画の根拠', 160, 160, { size: 44, bold: true });
    const lines = [
      '3GPP TS 24.229 V18.11.0（IMS の SIP 手順）、TS 33.203 V18.1.0（IMS AKA と保護）',
      'RFC 3310、RFC 4169（AKA を使う Digest）、RFC 3327（Path）、RFC 3608（Service-Route）、RFC 3261（登録）',
      '実装例：ims-practice（コミット f8414c13）の S-CSCF、UE、HSS、P-CSCF、AKA の実装と試験',
      '実装例のラボは、既定では端末と窓口のあいだの IPsec を省いている（キャプチャを読みやすくするため）。',
      '画面の値と名前は説明のための例。3600 秒はこの例のラボの設定。',
    ];
    lines.forEach((l, i) => d.text(l, 160, 240 + i * 58, { size: 30, role: i >= 3 ? 'inkSoft' : 'ink' }));
    d.text('素材', 160, 580, { size: 44, bold: true });
    d.text('フォント：BIZ UDPゴシック、BIZ UDゴシック（SIL Open Font License 1.1）', 160, 650, { size: 30 });
    d.text('音楽と効果音：この動画のためにプログラムで合成したもの', 160, 704, { size: 30 });
  });
}
