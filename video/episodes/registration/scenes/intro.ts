// Before registration: what already works when the phone has signal,
// the three layers of a mobile network, the two jobs of a phone call,
// and the conditions of the example.
import { ease, lerp, ramp, window } from '../../../src/anim.ts';
import { W, type Draw } from '../../../src/draw.ts';
import { callout, type SceneCtx } from '../../../src/kit.ts';

function phone(d: Draw, x: number, y: number, s: { bars: number; page: number; call: number; callOk?: number }) {
  const w = 360, h = 680;
  d.panel(x - w / 2, y - h / 2, w, h, { fill: d.c('panel'), edge: d.c('ink'), lw: 6, r: 56, shadow: true });
  d.roundRect(x - 50, y - h / 2 + 22, 100, 12, 6);
  d.ctx.fillStyle = d.c('panelEdge');
  d.ctx.fill();
  // status bar: signal bars and the network type
  for (let i = 0; i < 4; i++) {
    const on = s.bars > i / 4 + 0.05;
    const bh = 12 + i * 8;
    d.roundRect(x - w / 2 + 40 + i * 16, y - h / 2 + 90 - bh, 11, bh, 3);
    d.ctx.fillStyle = on ? d.c('ink') : d.c('panelEdge');
    d.ctx.fill();
  }
  d.text('4G', x - w / 2 + 125, y - h / 2 + 76, { size: 28, bold: true, alpha: s.bars });
  // a web page loading
  const top = y - h / 2 + 130;
  d.panel(x - w / 2 + 28, top, w - 56, 300, { fill: d.c('bg'), lw: 2, r: 14 });
  for (let i = 0; i < 6; i++) {
    const p = ramp(s.page, i * 0.12, 0.3);
    if (p <= 0) continue;
    const lw = (i === 0 ? 0.7 : 0.9 - (i % 3) * 0.15) * (w - 110) * p;
    d.roundRect(x - w / 2 + 52, top + 30 + i * 42, lw, i === 0 ? 26 : 16, 6);
    d.ctx.fillStyle = i === 0 ? d.c('inkSoft') : d.c('panelEdge');
    d.ctx.fill();
  }
  // the phone app: grey until IMS registration is done
  const cy = y + 190;
  const ok = s.callOk ?? 0;
  d.withAlpha(s.call, () => {
    d.panel(x - 130, cy - 70, 260, 140, { fill: d.c('panel'), edge: ok > 0.5 ? d.c('ok') : d.c('inkFaint'), lw: 4, r: 24, dash: ok > 0.5 ? [] : [10, 8] });
    d.text('電話', x, cy - 22, { size: 40, bold: true, role: ok > 0.5 ? 'ok' : 'inkFaint', align: 'center' });
    d.text(ok > 0.5 ? '使える' : '準備がまだ', x, cy + 30, { size: 28, bold: true, role: ok > 0.5 ? 'ok' : 'inkFaint', align: 'center' });
  });
}

// S01: signal and data work, the phone service is not ready yet.
export function s01(s: SceneCtx) {
  const { d, t, b } = s;
  const out = ramp(t, b.title, 1.0);
  d.withAlpha(1 - out, () => {
    phone(d, 640, 500, { bars: ramp(t, 1.0, 2.0), page: ramp(t, b.net, 3.0), call: ramp(t, b.call, 0.8) });
    d.check(1040, 300, ramp(t, 2.6, 0.5), 'ok', 50);
    d.text('電波', 1100, 300, { size: 48, bold: true, alpha: ramp(t, 2.6, 0.5) });
    d.check(1040, 420, ramp(t, b.net + 2.0, 0.5), 'ok', 50);
    d.text('インターネット', 1100, 420, { size: 48, bold: true, alpha: ramp(t, b.net + 2.0, 0.5) });
    const q = ramp(t, b.call + 0.6, 0.6);
    d.withAlpha(q, () => {
      d.text('？', 1062, 560, { size: 64, bold: true, role: 'focus', align: 'center' });
      d.text('電話を受ける準備', 1100, 560, { size: 48, bold: true, role: 'focus' });
    });
  });
  const ti = ramp(t, b.title + 0.6, 1.2, ease.out);
  d.withAlpha(ti, () => {
    d.text('IMS に登録するとは何か', W / 2, 430 - 20 * (1 - ti), { size: 96, bold: true, align: 'center' });
    d.text('VoLTE の電話が使えるようになるまで', W / 2, 560, { size: 46, role: 'inkSoft', align: 'center' });
    d.line({ x: W / 2 - 300, y: 640 }, { x: W / 2 + 300, y: 640 }, { color: d.c('focus'), lw: 6 });
  });
}

// S02: access network, packet core, IMS.
export function s02(s: SceneCtx) {
  const { d, t, b } = s;
  const layers = [
    { key: 'access', x: 560, label: 'アクセス網', job: '電波で端末を\n網につなぐ', at: b.access },
    { key: 'core', x: 1000, label: 'パケットコア', job: 'IP の通り道を\n用意する', at: b.core },
    { key: 'ims', x: 1480, label: 'IMS', job: '電話などの\nサービスを受け持つ', at: b.ims },
  ];
  const appear = (i: number) => ramp(t, 0.6 + i * 0.5, 0.8, ease.out);
  // the handset
  d.withAlpha(appear(0), () => {
    d.panel(120, 320, 170, 260, { fill: d.c('panel'), edge: d.c('ink'), lw: 5, r: 30, shadow: true });
    d.text('端末', 205, 450, { size: 38, bold: true, align: 'center' });
  });
  layers.forEach((l, i) => {
    const a = appear(i + 1);
    const focus = window(t, l.at, l.at + 8.5, 0.4);
    d.withAlpha(a, () => {
      d.panel(l.x - 180, 300, 360, 300, { fill: d.c('panel'), edge: focus > 0.5 ? d.c('focus') : d.c('panelEdge'), lw: 3 + 4 * focus, r: 22, shadow: true });
      d.text(l.label, l.x, 360, { size: 44, bold: true, align: 'center' });
      d.text(l.job, l.x, 480, { size: 34, role: focus > 0.5 ? 'ink' : 'inkSoft', align: 'center', alpha: 0.35 + 0.65 * ramp(t, l.at, 0.6) });
    });
  });
  // links between them
  const link = (x1: number, x2: number, a: number) => d.line({ x: x1, y: 450 }, { x: x2, y: 450 }, { color: d.c('panelEdge'), lw: 8, alpha: a });
  link(290, 380, appear(1));
  link(740, 820, appear(2));
  link(1180, 1300, appear(3));
  // the internet, reached through the packet core, beside IMS
  d.withAlpha(ramp(t, b.core + 2.5, 0.8), () => {
    d.line({ x: 1000, y: 300 }, { x: 1000, y: 230 }, { color: d.c('panelEdge'), lw: 8 });
    d.panel(860, 140, 280, 90, { fill: d.c('panel'), edge: d.c('panelEdge'), lw: 3, r: 45 });
    d.text('インターネット', 1000, 186, { size: 32, bold: true, role: 'inkSoft', align: 'center' });
  });
  // the starting point of this video
  const done = ramp(t, b.start, 0.8);
  d.check(560 + 140, 330, ramp(t, b.start, 0.5), 'ok', 46);
  d.check(1000 + 140, 330, ramp(t, b.start + 0.4, 0.5), 'ok', 46);
  d.withAlpha(done, () => {
    d.line({ x: 205, y: 650 }, { x: 1480, y: 650 }, { color: d.c('ok'), lw: 6, dash: [16, 10] });
    d.line({ x: 205, y: 580 }, { x: 205, y: 650 }, { color: d.c('ok'), lw: 6, dash: [16, 10] });
    d.line({ x: 1480, y: 600 }, { x: 1480, y: 650 }, { color: d.c('ok'), lw: 6, dash: [16, 10] });
    d.text('IMS 用の IP 接続', 840, 690, { size: 30, bold: true, role: 'ok', align: 'center' });
  });
  callout(d, '窓口（P-CSCF）の場所も分かっている', { x: 1480, y: 770 }, { x: 1480, y: 650 }, { alpha: ramp(t, b.start + 2.5, 0.6), role: 'ok', size: 32 });
  d.text('この動画はここから', 1480, 268, { size: 34, bold: true, role: 'focus', align: 'center', alpha: ramp(t, b.start + 1.2, 0.6) });
}

// S03: a call has two jobs, signalling and carrying the voice.
export function s03(s: SceneCtx) {
  const { d, t, b } = s;
  const a = ramp(t, 0.5, 0.8);
  const sig = window(t, b.sig, b.voice + 0.2, 0.4);
  const voice = window(t, b.voice, b.focus, 0.4);
  const dimVoice = ramp(t, b.focus, 0.8);
  d.withAlpha(a, () => {
    for (const [x, name] of [[200, '端末 A'], [1720, '端末 B']] as const) {
      d.panel(x - 90, 330, 180, 400, { fill: d.c('panel'), edge: d.c('ink'), lw: 5, r: 34, shadow: true });
      d.text(name, x, 530, { size: 36, bold: true, align: 'center' });
    }
    // the signalling lane
    d.withAlpha(1, () => {
      d.panel(330, 330, 1260, 150, { fill: d.c('panel'), edge: sig > 0.5 || dimVoice > 0.5 ? d.c('sip') : d.c('panelEdge'), lw: 3 + 3 * Math.max(sig, dimVoice), r: 20 });
      d.text('合図', 380, 380, { size: 40, bold: true, color: d.c('sip') });
      d.text('誰を、どこで呼び出すか（SIP）', 380, 438, { size: 32, role: 'inkSoft' });
    });
    // the voice lane
    d.withAlpha(1 - 0.7 * dimVoice, () => {
      d.panel(330, 580, 1260, 150, { fill: d.c('panel'), edge: voice > 0.5 ? d.c('media') : d.c('panelEdge'), lw: 3 + 3 * voice, r: 20 });
      d.text('声', 380, 630, { size: 40, bold: true, color: d.c('media') });
      d.text('話した声を運ぶ（RTP）', 380, 688, { size: 32, role: 'inkSoft' });
    });
  });
  // envelopes moving on the signalling lane while it is explained
  for (let k = 0; k < 3; k++) {
    const p = ((t - b.sig - k * 1.6) / 4.8) % 1;
    if (t < b.sig + k * 1.6 || t > b.voice) continue;
    d.envelope(lerp(900, 1500, p), 405, 'SIP', 'sipReq', { scale: 0.6, alpha: Math.sin(Math.PI * p) });
  }
  // dots of voice on the voice lane
  if (t > b.voice && t < b.focus + 1) {
    for (let k = 0; k < 12; k++) {
      const p = ((t - b.voice) * 0.25 + k / 12) % 1;
      const x = lerp(820, 1540, p);
      const y = 655 + Math.sin((t * 4 + k) * 1.3) * 18;
      d.ctx.beginPath();
      d.ctx.arc(x, y, 9, 0, Math.PI * 2);
      d.ctx.fillStyle = d.c('media');
      d.ctx.globalAlpha = Math.sin(Math.PI * p) * (1 - dimVoice);
      d.ctx.fill();
      d.ctx.globalAlpha = 1;
    }
  }
  callout(d, '登録はこちらの準備', { x: 1260, y: 260 }, { x: 1260, y: 330 }, { alpha: ramp(t, b.focus + 0.4, 0.6), role: 'sip', size: 36 });
  d.text('登録しても、まだ流れない', 1180, 790, { size: 34, bold: true, role: 'inkSoft', align: 'center', alpha: ramp(t, b.focus + 3, 0.6) });
}

// S04: the conditions of the example.
export function s04(s: SceneCtx) {
  const { d, t } = s;
  const rows = [
    ['VoLTE の端末', 'LTE で IMS の電話を使う'],
    ['初めての登録', 'この端末の登録はまだ無い'],
    ['SIM の鍵で認証', 'IMS AKA という方式'],
    ['一回で成功する', '再同期などの例外は扱わない'],
  ];
  d.text('この動画で追う例', W / 2, 220, { size: 52, bold: true, align: 'center', alpha: ramp(t, 0.4, 0.6) });
  rows.forEach(([head, note], i) => {
    const a = ramp(t, 1.2 + i * 1.3, 0.6, ease.out);
    const y = 330 + i * 120;
    d.withAlpha(a, () => {
      d.panel(420, y - 48, 1080, 96, { fill: d.c('panel'), lw: 3, r: 18, shadow: true });
      d.text(String(i + 1), 480, y, { size: 44, bold: true, role: 'focus', align: 'center' });
      d.text(head, 540, y, { size: 42, bold: true });
      d.text(note, 960, y, { size: 32, role: 'inkSoft' });
    });
  });
}
