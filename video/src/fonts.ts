// BIZ UDPGothic and BIZ UDGothic (SIL OFL 1.1) as fontsource ships them:
// one file per unicode range and weight, all under one family name. The
// copies that come with Windows are not OFL; do not register those.
import { GlobalFonts } from '@napi-rs/canvas';
import { readdirSync } from 'node:fs';
import { join } from 'node:path';

for (const [pkg, family] of [['biz-udpgothic', 'IMS UDP'], ['biz-udgothic', 'IMS UD']]) {
  const dir = join('node_modules/@fontsource', pkg, 'files');
  for (const f of readdirSync(dir)) {
    if (f.endsWith('.woff2') && /-(400|700)-normal/.test(f)) GlobalFonts.registerFromPath(join(dir, f), family);
  }
}
