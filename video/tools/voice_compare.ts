// Writes a page for listening to the same lines in several voices, side
// by side, from folders that tools/voice.ts filled. Usage (and the
// options of src/episode.ts, which choose the lines):
//   node tools/voice_compare.ts --dirs voicevox=out/voice/a,irodori=out/voice/b --out out/compare/index.html
// For each folder it shows the engine and options from engine.json,
// the time the engine took, each line's length, and what the lengths do
// to the scenes. It plays the clips; it does not judge them.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, relative, resolve as resolvePath } from 'node:path';
import { fromArgs } from '../src/episode.ts';
import { resolve } from '../src/timeline.ts';

const { args, ep, pace, scenes } = await fromArgs();
const dirs = (args.get('dirs') ?? '').split(',').filter(Boolean).map((kv) => {
  const at = kv.indexOf('=');
  if (at < 1) throw new Error(`--dirs: ${kv} is not label=folder`);
  return { label: kv.slice(0, at), dir: kv.slice(at + 1) };
});
if (!dirs.length) throw new Error('--dirs label=folder,... is required');
const out = args.get('out') ?? 'out/compare/index.html';
mkdirSync(dirname(out), { recursive: true });

const ids = scenes.map((s) => s.id);
const runs = dirs.map(({ label, dir }) => {
  const placed = resolve(ep, { ids, pace, voiceDir: dir });
  const info = existsSync(join(dir, 'engine.json')) ? JSON.parse(readFileSync(join(dir, 'engine.json'), 'utf8')) : null;
  const lines = placed.flatMap((s) => s.lines);
  const speech = lines.reduce((a, l) => a + l.secs, 0);
  const chars = lines.reduce((a, l) => a + [...l.say.replace(/\s/g, '')].length, 0);
  return { label, dir, info, placed, lines, speech, chars, missing: lines.filter((l) => !l.recorded).length };
});

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const src = (file: string) => relative(dirname(resolvePath(out)), resolvePath(file)).split('\\').join('/');
const sum = (r: (typeof runs)[number]) => r.placed.reduce((a, s) => a + s.dur, 0);
const engineSecs = (r: (typeof runs)[number]) => r.info?.runs?.reduce((a: number, x: { engineSeconds: number }) => a + x.engineSeconds, 0);

const head = runs.map((r) => `<th>${esc(r.label)}</th>`).join('');
const rows: string[] = [];
for (const [si, sc] of scenes.entries()) {
  rows.push(`<tr class="scene"><td colspan="${runs.length + 1}">${sc.id} ${esc(sc.title)}</td></tr>`);
  for (const [li, l] of sc.lines.entries()) {
    const cells = runs.map((r) => {
      const x = r.placed[si].lines[li];
      return x.recorded ? `<td><audio controls preload="none" src="${esc(src(x.file))}"></audio><div>${x.secs.toFixed(2)} 秒</div></td>` : '<td class="none">無い</td>';
    });
    const speak = l.speak === l.say ? '' : `<div class="speak">読み: ${esc(l.speak)}</div>`;
    rows.push(`<tr><td class="line">${esc(l.say)}${speak}</td>${cells.join('')}</tr>`);
  }
}
const summary = runs.map((r) => `<tr><th>${esc(r.label)}</th><td>${esc(r.info?.engine ?? '?')}</td><td><code>${esc(JSON.stringify(r.info?.options ?? {}))}</code></td>`
  + `<td>${r.lines.length - r.missing} / ${r.lines.length}</td><td>${r.speech.toFixed(1)}</td><td>${(r.chars / r.speech).toFixed(2)}</td>`
  + `<td>${sum(r).toFixed(1)}</td><td>${engineSecs(r)?.toFixed(1) ?? '?'}</td></tr>`).join('');

writeFileSync(out, `<!doctype html>
<html lang="ja"><head><meta charset="utf-8"><title>声の聴き比べ</title>
<style>
body { font-family: sans-serif; margin: 16px; }
table { border-collapse: collapse; margin-bottom: 24px; }
th, td { border: 1px solid #ccc; padding: 4px 8px; vertical-align: top; font-size: 14px; }
.scene td { background: #eee; font-weight: bold; }
.line { max-width: 28em; }
.speak { color: #666; font-size: 12px; }
.none { color: #999; }
audio { width: 220px; }
</style></head><body>
<h1>声の聴き比べ（${esc(ep.title)}、${ids.join('、')}）</h1>
<p>どの声も、同じ文を、両端の無音を切り、同じ音量にそろえて、48 kHz の 16 ビットに直したもの。速さは各エンジンの既定。場面の長さは、この声で台本の時間を解決したもの。</p>
<table><tr><th></th><th>エンジン</th><th>設定</th><th>行</th><th>声の合計（秒）</th><th>1 秒の字数</th><th>場面の合計（秒）</th><th>合成の時間（秒）</th></tr>${summary}</table>
<table><tr><th>文</th>${head}</tr>${rows.join('\n')}</table>
</body></html>
`, 'utf8');
console.log(JSON.stringify({ out, engines: runs.map((r) => ({ label: r.label, lines: r.lines.length, missing: r.missing, speech: +r.speech.toFixed(1), scenes: +sum(r).toFixed(1) })) }));
