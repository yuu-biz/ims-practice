# 代表場面の画面と操作

基準は `work` の `49b6b8c7`。変更前の原稿・生成器を別のディレクトリに取り出し、変更後と同じ Chromium 156.0.8078.79、1280 × 720 で撮影した。旧版には中継先の復旧を扱うスライドがないため、比較の左下には当時の Book の SVG を元の寸法で開いた画面を載せた。[変更前後](comparison.png)

|場面|試作で見つけたことと修正|停止位置を順に読む|
|---|---|---|
|N1 の生成・保存|初版は H(A1) と N1 が同じ強さで、保存の瞬間も直前の MAA に目が向いた。S-CSCF に寄り、作業中と保存済みの N1 に同じ強調を付けた。照合条件は後の段階で読める。|[生成、保存、401、照合](editorial/nonce-stops.png)|
|Path と Service-Route|最初の Path の画面では矢印の送り手が図の外にいた。UE、P-CSCF、S-CSCF を同じ地図に収め、P-CSCF の前後で Route がどう変わるかを右に並べた。|[保存、着信、発信、両方の経路](editorial/routes-stops.png)|
|中継先の復旧|当初は制御要求とその応答を一度に見せた。操作を別の停止位置に分け、アンサー成立前の 488、A への復旧成功、UE への通知を順にたどれる。|[合意、先行変更、復旧成功、転送](editorial/rollback-stops.png)|

登録のシーケンス図、両区間の資源を確かめる VoLTE、DEA が Diameter の応答を保留中の要求に照合する場面も描画した。[その他の三場面](editorial/other-scenes.png)

## テーマを見比べる

同じ三場面を同じ大きさでビルドした。Editorial を既定に選んだ。生成した N1 と保存した N1 が紙面の黄土色の面として浮き、Path の青い信号線と黒いノード名を別々に追える。本文や Book の余白にも明るい背景が続く。Graphite は暗い背景で強調線がよく立ち、小さいシーケンス図では先行した行より現在の行が目に入りやすい。Forest は淡緑の地に赤褐色の SIP が映える。正常状態と注目対象はともに緑系なので、ラベル、枠、線幅で区別できることも確認した。[三テーマの同一場面](themes.png)

|テーマ|N1|経路|復旧|Book の幅 390 / 720|
|---|---|---|---|---|
|Editorial|[日英と四画面幅](editorial/nonce-sizes.png)|[経路](editorial/routes-sizes.png)|[復旧](editorial/rollback-sizes.png)|[日英の SVG](editorial/book-sizes.png)|
|Graphite|[日英と四画面幅](graphite/nonce-sizes.png)|[経路](graphite/routes-sizes.png)|[復旧](graphite/rollback-sizes.png)|[日英の SVG](graphite/book-sizes.png)|
|Forest|[日英と四画面幅](forest/nonce-sizes.png)|[経路](forest/routes-sizes.png)|[復旧](forest/rollback-sizes.png)|[日英の SVG](forest/book-sizes.png)|

各画像の元の表示領域は 1920 × 1080、1280 × 720、640 × 360、390 × 844。横向きの小画面では、N1 の保存先、P-CSCF を挟んだ向き、488 を受けたあとの復旧確認を最初の画面で追える。補足はスクロールして読む。Book の図は本文への埋め込みを想定して幅に合わせて描画し、図の前後関係と見出しを確認した。390 ピクセルで細かい AVP や各行を精読するには拡大が要る。本文の具体値と図のキャプションも併せて参照できる。

### 文字と線のコントラスト

テーマの RGB を sRGB の相対輝度に変換して求めた比。本文と背景ノードの文字、プロトコルの線は、それぞれ舞台背景に対する値。注目枠は選択中の塗りに対する値。凡例とイベントには線種とプロトコル名も付く。

| テーマ | 本文 | 背景ノードの文字 | 注目枠 | SIP | Diameter | メディア |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Editorial | 12.89 | 6.30 | 5.06 | 7.33 | 5.75 | 6.64 |
| Forest | 10.94 | 5.96 | 5.49 | 7.14 | 7.16 | 7.34 |
| Graphite | 13.37 | 8.57 | 6.72 | 8.85 | 10.64 | 8.52 |

`TestThemeContrast` と同じ計算で小数第2位まで丸めた。回帰試験では、紙面、ノード、注目面、処理の面でも文字の比を検査する。

## プレイヤーで確かめたこと

- 初期状態で再生が止まり、キーボードの前後、先頭、末尾、段階ボタン、スライド選択、日英リンクが対応する位置へ移った。段階ボタンと選択欄でキーボードフォーカスを確認した。
- MAA の転送中に OS の低モーション設定を切り替えると、移動中の印が消え、直接開いた停止状態と図の変換、表示中の本文、イベント状態が一致した。段階の再演、早送り中の逆方向入力、連続再生中の別シーンへの移動、再読み込みも確認した。[MAA 転送の途中](editorial/in-flight.png)
- Xorg の仮想ディスプレイで通常の Chromium を起動し、MAA の転送中に再生を有効にして別タブを開いた。元のタブの可視性は hidden になり、再生ボタンが停止に戻り、途中の表示が消えた。タブに戻ると同じ `#challenge/maa` に止まっていた。
- 検証はローカル HTTP で行った。この環境の Chromium は file URL への直接移動を制限する。Safari、Firefox、実機のタッチ操作、スクリーンリーダーは今回の試験範囲外。

次の例は生成済みの HTML を描画し、同じ停止位置の検査を繰り返す。Python の Playwright と Pillow を使う。Book の代替テーマを表示する場合は、そのテーマを書き出した Book ディレクトリを `--book` に渡す。

```sh
cd slides
python review/capture.py dist /tmp/ims-editorial-review \
  --browser /usr/bin/chromium --matrix --storyboards --book ../docs/book
```
