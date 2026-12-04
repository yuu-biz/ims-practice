// Checks that the OFL BIZ UD fonts, split by fontsource into many
// unicode-range files, draw every character the video uses. It renders
// each character with the registered family and with a family that does
// not exist; a glyph that falls back draws the same pixels as the
// missing family does.
import { createCanvas } from '@napi-rs/canvas';
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fromArgs } from '../src/episode.ts';
import '../src/fonts.ts';

// captions and titles, plus every string literal in the scene code and
// the stage (the names of the roles)
const { name, scenes } = await fromArgs();
const dir = join('episodes', name, 'scenes');
const sources = [...readdirSync(dir).map((f) => join(dir, f)), join('episodes', name, 'topology.ts')];
const drawn = sources.flatMap((f) => readFileSync(f, 'utf8').match(/'[^'\n]*'|"[^"\n]*"|`[^`]*`/g) ?? []).join('');
const text = scenes.flatMap((s) => [s.title, ...s.caps.map((c) => c.text)]).join('') + drawn;
const chars = [...new Set([...text.replace(/\s/g, '')])];
const c = createCanvas(64, 64);
const x = c.getContext('2d');
const draw = (font: string, ch: string) => {
  x.clearRect(0, 0, 64, 64);
  x.font = font;
  x.fillText(ch, 4, 48);
  return Buffer.from(x.getImageData(0, 0, 64, 64).data).toString('base64');
};
const missing: string[] = [];
for (const ch of chars) {
  for (const w of ['', 'bold ']) {
    if (draw(`${w}40px "IMS UDP"`, ch) === draw(`${w}40px "No Such Family"`, ch)) missing.push(`${w}${ch}`);
  }
}
const sample = createCanvas(1400, 260);
const s = sample.getContext('2d');
s.fillStyle = '#fff';
s.fillRect(0, 0, 1400, 260);
s.fillStyle = '#000';
s.font = '48px "IMS UDP"';
s.fillText('端末の中では、SIM が問いを確かめる。401 は失敗ではない', 20, 80);
s.font = 'bold 48px "IMS UDP"';
s.fillText('届け先の記録（Contact・Path・期限）認証ベクトル', 20, 160);
s.font = '40px "IMS UD"';
s.fillText('WWW-Authenticate: Digest algorithm=AKAv2-SHA-256', 20, 230);
writeFileSync('out/font-probe.png', await sample.encode('png'));
console.log(JSON.stringify({ chars: chars.length, missing }));
