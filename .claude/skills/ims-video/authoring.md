# 台本と場面のコードの書き方

パスはキット（`video/`）からの相対です。

## 台本（episodes/&lt;name&gt;/script.ts）

回は `Episode` を `episode` の名前で書き出します。

```ts
import type { Episode } from '../../src/timeline.ts';
import { topology } from './topology.ts';
import { s01, s02 } from './scenes/intro.ts';

export const episode: Episode = {
  title: '発信して相手を呼び出す',
  chapters: ['前提', '呼び出し', '応答'],
  topology,
  pace: { speakCps: 6, pause: 0.8, gap: 0.4, lead: 0.8, voiceLead: 0.15, maxCps: 7 },
  readings: { 'S-CSCF': 'エス シーエスシーエフ' },
  scenes: [
    {
      id: 'S01', chapter: 0, title: '最初の INVITE', draw: s01,
      cues: [
        { text: '発信側の端末が INVITE を送る。', min: 4.2, beats: { card: -0.3, toP: 2.0 }, sfx: [['arrive', 3.8]] },
        { text: 'P-CSCF は、登録のときに覚えた経路で\nS-CSCF へ回す。', beats: { toS: 0.5 } },
        { min: 3, beats: { zoom: 0.2 } },
      ],
    },
  ],
};
```

- cue の `beats` と `sfx` の秒はその cue の頭から数えます。負の秒も書けます。前の cue のうちに動き始めるときに使います。効果音は場面の頭より前に置けません。beat の名前は 1 つの場面の中で 1 回だけ使います。
- 字幕の無い cue はカメラの移動や題名のような、字幕を出さずに見せる時間です。長さは `min` か `hold` で決めます。
- `hold` は、長さを固定したい cue（題名、出典）にだけ書きます。`hold` の cue は、声や `pace` を変えても長さが変わりません。
- 効果音の種類は 5 つです。`arrive`（信号がノードに着く）、`match`（二つの値が一致する）、`done`（状態に達する）、`lift`（値を取り出して残す）、`swell`（新しい段に入る）。
- 場面の `music` は BGM の混み具合です（0 はパッドだけ、1 は時々、2 は毎拍）。説明の詰まった場面ほど静かにします。
- 1 つの cue で新しく分かることは 1 つにします。字幕は 2 行まで、1 行は画面の幅に収まる長さです（`tools/check.ts` が測る）。

## 舞台（episodes/&lt;name&gt;/topology.ts）

役割ごとに、画面の名前（`role`）、略称（`name`）、中心の座標、大きさ、形（`phone`、`box`、`db`）を書きます。手本の `episodes/registration/topology.ts` は 4 つの役割を y=560 の 1 行に並べ、HSS を上の行に置いています。

- 信号が通る順に左から並べます。同じ役割は全場面で同じ位置に置き、視聴者が一度見た位置で探せるようにします。
- 役割を置けるのは y=110〜830 のあいだです。上に章の見出し、下に 2 行の字幕（y=841 から）が来ます。主な行の下には状態の印（`badge`、箱の下 34 px）や値の札のために 150 px ほど空けます。
- 同じ行の箱と箱のあいだは 200 px 以上空けます。信号の封筒は幅 160〜190 px で、箱の縁から 70 px 内側を走るので、狭いと封筒が箱に重なります。`tools/check.ts` は 150 px 未満を警告します。
- 別の行の役割は、箱の上下の縁から斜めの線でつながります（`anchors()`）。真上か真下に近い位置に置くと、線が短く読みやすくなります。
- 線（`links`）は、信号が通りうる役割のあいだだけに引きます。`protect: true` の線は、場面が `map(d, looks, { protectedLink: p })` で求めたときに保護された区間の色になります。
- 場面のコードは座標を `NODES` から、信号の始点と終点を、その回の `anchors()` から取ります。

## 場面のコード（episodes/&lt;name&gt;/scenes/*.ts）

場面は `(s: SceneCtx) => void` の関数です。`s.t` が場面の頭からの秒、`s.b` が beat の時刻（場面の頭から）、`s.dur` が場面の長さ、`s.d` が描画の道具です。

```ts
import { camera, ramp, window } from '../../../src/anim.ts';
import { callout, map, route, shelf, type SceneCtx } from '../../../src/kit.ts';
import { NODES } from '../topology.ts';

export function s01(s: SceneCtx) {
  const { d, t, b } = s;
  const cam = camera(t, [
    { at: 0, dur: 0, view: { x: 960, y: 540, zoom: 1 } },
    { at: b.zoom, dur: 2.4, view: { x: NODES.pcscf.x, y: NODES.pcscf.y, zoom: 6.5 } },
  ]);
  d.withCamera(cam, () => {
    map(d, { ue: { focus: window(t, 0, b.toP + 1) } });
    const m = route(d, t, [{ from: 'ue', to: 'pcscf', at: b.toP, dur: 1.8 }], 'sipReq');
    if (m.pos) d.withAlpha(m.alpha, () => d.envelope(m.pos!.x, m.pos!.y, 'INVITE', 'sipReq', { scale: 0.8 }));
    shelf(d, 'pcscf', [{ label: 'Path', role: 'sip', alpha: ramp(t, b.toP + 1.8, 0.5) }]);
  });
}
```

- 時刻は beat からの相対で書きます（`b.toP + 1.8`）。場面の頭からの秒を直接書いてよいのは、場面の頭の数秒の登場だけです。
- 次の cue に向けて消すものは、次の cue の beat から引いた時刻で消します（`window(t, b.meaning, b.send - 0.2)`）。`tools/pace.ts` は、cue の終わりの 0.8 秒の動きを「次へ移るための動き」として扱います。
- 結果（値の札、状態の印）は、矢印が着いたあとに出します。信号の 1 区間は 1.6〜1.8 秒が目安です。
- 要求と応答は、線の種類と頭の形でも区別されます（SIP の要求は実線、SIP の応答は破線で頭が開く、Diameter は点線、DNS は灰色の細かい点線）。`route()` の `kind`（`sipReq`、`sipRes`、`dia`、`diaRes`、`dns`、`dnsRes`）で選びます。要求は上の車線、応答は下の車線を通ります。行って戻る信号（S-CSCF から I-CSCF へ行き、S-CSCF に戻る）は、区間ごとに `lane` を書きます。
- 前の場面で起きたことの結果は、この場面の頭から出ている状態として描きます。前の場面の信号を負の時刻で描き直すと、前の場面の長さを変えたときにずれます。
- `tools/check.ts` は、場面の関数の本文にある `b.名前` だけを読みます。補助の関数には `b` を渡さず、`b.toP + 1.8` のように計算した時刻を渡します。
- ノードの中を見せるときは、`camera()` でそのノードに 6.5〜7 倍まで寄り、`insideFrame()` で枠と小さな地図を出し、終わったら全体に戻ります。

## 部品

| 部品 | 使いどころ |
| --- | --- |
| `map(d, looks, o)` | 舞台の全体。役割ごとに `focus`（強調）、`dim`、`badge`（状態の印。箱の下、`db` の形では上）、`alpha` |
| `route(d, t, hops, kind, o)` | 信号が役割を順に渡る。区間の線を描き、封筒の位置と透明度を返す。区間ごとに `lane` を変えられる。`o.inset` は封筒が箱の縁から走る内側の距離（既定 70 px）、`o.appear` は最初の区間の前に封筒を出しておく時刻 |
| `d.envelope(x, y, label, kind, o)` | 信号の封筒。`sub` に中身の要約 |
| `msgCard(d, x, y, w, title, kind, lines)` | 信号の中身を、出ていく前に一度、大きく見せるカード。(x, y) は左上で、値の列は x+330 から始まるので、幅は 330 に値の幅を足した長さにする |
| `shelf(d, id, chips)`、`shelfSlot()` | 役割が持つ値を箱の上に並べる。飛んできて棚に着く札の行き先 |
| `d.chip(x, y, label, role, o)` | 値の札。`lock` は外へ出ない値、`outline` は計算した値 |
| `callout(d, text, at, to, o)` | 値や段階に名前を付ける吹き出し |
| `insideFrame(d, title, here)`、`miniMap()` | ノードの中を見せる枠と、今どこかを示す小さな地図 |
| `camera(t, keys)` | 寄りと引き。倍率は比で補間し、画面上の位置は直線で動く |
| `cover(d, a)`、`d.check()`、`d.pop()` | 場面の切り替え、一致の印、出てくる動き |

値と信号の色は、役割の名前で指定します（`src/theme.ts`）。`secret`（外へ出ない鍵）、`challenge`（問いの材料）、`key`（導いた鍵）、`answer` と `expected`（答えと期待する答え）、`sip`、`diameter`、`focus`、`ok`。場面のコードに色の値を書きません。新しい意味が要るときは、両方のテーマに役割を足します。

部品で足りないときは、まず場面のファイルの中に関数を書きます。2 つ目の回で同じものが要ったら、`src/kit.ts` に移します。
