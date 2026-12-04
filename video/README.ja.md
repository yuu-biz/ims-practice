# IMS の解説動画の制作キット

[English](README.md)

日本語字幕、BGM と効果音、読み上げは任意の解説動画（1920×1080、30fps）を作るソースです。画面は自前の描画コードが 1 フレームずつ 2D キャンバスに描き、ffmpeg が H.264 と AAC にまとめます。音楽と効果音も Python のスクリプトで合成します。外部の素材はフォントだけです。

最初の回は「IMS に登録するとは何か」（`episodes/registration/`）です。

## 必要なもの

- Node.js 24 以上（TypeScript をそのまま実行する）
- Python 3.10 以上と NumPy（音の合成）
- ffmpeg（libx264 と AAC を含むもの）
- フォントは npm の `@fontsource/biz-udpgothic` と `@fontsource/biz-udgothic`（SIL OFL 1.1）。`npm ci` で入る。Windows に同梱の BIZ UD フォントは Microsoft の製品条件のファイルなので使わない。
- 仮の読み上げを作るときだけ、Windows と PowerShell 7

```sh
npm ci
npx tsc -p .          # 型の検査
node tools/check.ts   # 台本の検査
npm test              # 時間の解決の試験（読み、フレームの時刻）
```

## フォルダー

| 場所 | 中身 |
| --- | --- |
| `src/` | どの回にも使う描画、時間、書き出しのコード |
| `episodes/<name>/script.ts` | 回の台本。場面と cue の列、間合いの設定、読みの辞書 |
| `episodes/<name>/topology.ts` | 回の舞台。役割の位置と、役割のあいだの線 |
| `episodes/<name>/scenes/` | 場面ごとの描画のコード |
| `audio/make_audio.py` | BGM、効果音、読み上げの合成 |
| `tools/` | 検査とビルドの道具 |
| `out/` | 書き出したもの（Git に入れない） |

## 作る

```sh
# 全編（字幕の書き出し、音、画、合成までを一度に）
bash tools/build.sh out/registration.mp4

# 一部の場面だけ、間合いを変えて、読み上げを混ぜて
bash tools/build.sh out/clip.mp4 --scenes S09,S10 --pace speakCps=7,pause=0.5 --voice on

# 別のテーマ
bash tools/build.sh out/registration-night.mp4 --theme night
```

`tools/build.sh` の出力ファイルのあとの引数は、すべての道具が共通に受け付けます。

| 引数 | 意味 |
| --- | --- |
| `--episode <name>` | 回（既定は `registration`） |
| `--scenes S09,S10` | 場面を選ぶ。`probe: true` の場面は名前を挙げたときだけ入る |
| `--pace speakCps=7,pause=0.5` | 回の間合いの設定を、この実行だけ変える |
| `--voice-dir <dir>` | 読み上げのファイルの場所（既定は `out/voice/<回>`）。`none` で、ファイルを無視して文字数の見積もりだけで長さを決める |

`tools/env.local.sh`（Git に入れない）があれば、画を描く段を共通の資源ロックの中で動かし、ジョブの開始、終了、終了コードを `IMS_JOB_LOG`（既定は `out/resource_jobs.tsv`）に足します。書き方は `tools/env.local.sh.example` にあります。

## 間合いを直す

cue の長さは、`hold` を書いた cue を除き、次のうち最も長いものです。

- 動きの最小（`min`）
- 読む 1 文の長さに、頭の `voiceLead` とあとの間 `pause` を足した長さ。読み上げのファイルがあればその長さ、無ければ文字数を `speakCps` で割った見積もり
- 字幕を 1 秒 7 字（`maxCps`）で読む長さ

1 つの cue の長さが変わると、そのあとの cue の時刻がすべてずれて付いてきます。描画のコードは beat の名前で時刻を読むので、直す必要はありません。

読み上げのファイルは `--voice on` で混ぜないときも長さを決めます。ファイルがあると `speakCps` は効かないので、全体の速さは読み直して変えます（仮の声なら `scratch_voice.ps1 -Rate 3 -All`）。ファイルは Git に入らないので、凍結した版はファイルのフォルダーを動画と一緒に保管します。

```sh
node tools/pace.ts            # 間が余っている cue を多い順に。out/pace.csv に全 cue
node tools/pace.ts --suggest  # 動きの終わりから、cue ごとの min の案
```

## 読み上げを合わせる

1. `node src/export.ts` が、読み上げ原稿 `out/narration.md` と、cue ごとの声のファイルの一覧 `out/voice.json` を書きます。
   1 か所だけの読みは、字幕か `say` にルビの形で書きます。`網《もう》`（《 の前に続く漢字が対象）か、`｜S-CSCF《エス シーエスシーエフ》`（｜ から対象）です。画面と `narration.md` には対象の字が出て、音声合成には読みが渡ります。回の `readings` の辞書は、それ以外の部分に当たります。
2. 仮の声で長さを測るときは `pwsh tools/scratch_voice.ps1` を流します。Windows の音声は公開する動画に使えるかを確かめていないので、尺を測ることと聞いてみることにだけ使います。
3. 本番の声は `voice.json` の `file` の名前（16 ビット PCM の WAV）で置きます。名前は音声合成に渡す文（読みの辞書を当てた文）から決まるので、文か読みを直した cue だけ録り直しになります。
4. もう一度書き出すと、cue の長さが声の長さに合います。`--voice on` で作ると、声が混ざり、BGM は声の下で下がります。

## 見る

```sh
# 場面ごとの確認用シート（字幕ごとに 1 枚、3 列）
node src/render.ts --sheets out/sheets
node src/render.ts --sheets out/sheets --scenes S10 --theme night

# 決めた時刻から 0.3 秒おきの 12 枚を並べた帯（信号の途中と、動きの順序を見る）
node src/render.ts --scenes S10 --strip S10@19.5

# 決めた時刻の静止画
node src/render.ts --scenes S10 --stills S10@19.5,S10@52
```

静止画とシートは配置を見るためのものです。動きと間合いは書き出した MP4 を再生して確かめます。

## 確かめる

| 道具 | 確かめること |
| --- | --- |
| `node tools/check.ts` | 描画が読む beat が台本にあるか。字幕の行数、幅、読む速さ。声が cue と字幕の中に収まるか。舞台の役割が見出しと字幕のあいだにあり、箱どうしが離れているか。使われなくなった声のファイル |
| `npm test` | 読みと声のファイル名、フレームの時刻、時間の解決が断る入力 |
| `node tools/pace.ts` | cue ごとの長さと、必要な時間の差 |
| `node tools/frame_hash.ts` | 場面ごとの描画のハッシュ。コードを整理したあとで絵が変わっていないか |
| `node tools/font_probe.ts` | 字幕と場面のコードの字が、すべてフォントにあるか |
| `bash tools/qa.sh out/x.mp4` | 最後までのデコード、黒画面、静止、無音、音量、縮小表示、SHA-256 |

## 書き出されるもの

`node src/export.ts --out out` が次を書き出します。`tools/build.sh` も実行し、出力ファイルと同じ名前のフォルダー（`out/clip.mp4` なら `out/clip/`）に書きます。

- `captions.srt`: 字幕。
- `timeline.json`: 場面、効果音、読み上げの時刻。音の合成が読む。
- `timeline.csv`: cue ごとの開始、長さ、長さを決めたもの（`hold`、`min`、`speech`、`reading`）。
- `narration.md`: 読み上げ原稿。
- `voice.json`: 読み上げのファイル名、読みの文、音声合成に渡す文（読みの辞書を当てたもの）、録音の有無。

## 既知の制約

- 字幕は画に焼き込んである。SRT は別に出すが、動画ファイルには入れていない。
- 幅 390 px 程度に縮めると、字幕と箱の名前は読めるが、値の札は読めない。
- 音は生成のたびに同じになる（乱数の種を固定）。ただし ffmpeg の版が違うと AAC の符号化結果は一致しない。
- 部品（`src/kit.ts`）は信号の行き来と、ノードの中の値を見せる題材に合わせてある。ほかの見せ方が要る回では、場面のファイルの中で描く。
