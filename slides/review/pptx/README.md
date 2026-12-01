# 編集できるチェックポイントの検証

LibreOfficeDev 26.8.0.0.alpha0 で生成した PPTX を開き、PDF に書き出しました。下の画像はそのページを 1280 × 720 で描いたものです。基準は `49b6b8c7` の日本語デッキです。

|場面|基準|改修後の日本語版|改修後の英語版|
|---|---|---|---|
|S-CSCF が生成した N1 を認証待ちに保存する|[20 ページ](nonce-before.png)|[20 ページ](nonce-ja.png)|[20 ページ](nonce-en.png)|
|着信要求が保存済みの Path を通る|[35 ページ](routes-before.png)|[37 ページ](routes-ja.png)|[37 ページ](routes-en.png)|
|新しいアンサーが成立する前に 488 を受け、中継先の復旧が成功する|このチェックポイントは今回追加|[89 ページ](rollback-ja.png)|[89 ページ](rollback-en.png)|

N1 の保存を示すページは、ノードを開いた範囲に寄り、作業中と保存済みの N1 を同時に表示します。LibreOffice で一度描くと、部分名と最初の値の枠の間に余白がほとんどありませんでした。外側の部品を長方形に変えたあと、両言語で見出しの下に余白があることを確認しました。同じ段階の配色も比較できます。[Editorial](nonce-ja.png)・[Forest](nonce-forest.png)・[Graphite](nonce-graphite.png)

着信側の図では S-CSCF から P-CSCF、UE までの矢印をたどれます。登録時に保存した Contact と Path は S-CSCF の下に残ります。復旧のページには合意済みの A、新しい提案 B の拒否、実際の中継先 B → A を並べています。中継ノードからの HTTP 200 が戻る時点でページを止め、UE への 488 転送は次のページで示します。

## 閲覧と編集を確かめる

日英それぞれの 11 ファイルを LibreOffice で PDF に変換し、全 1,474 ページで PPTX と PDF のページ数が合うことと、テキストを取り出せることを調べました。組み込みの ECMA-376 スキーマで全 3,322 パーツを検証しました。検証範囲は既存のスキーマ試験に合わせ、外部スキーマを要する core properties は除きました。

下のコマンドは、代表場面の図形を名前で探し、日英 6 枚の画像を保存します。日英それぞれで認証待ちの `value stored-nonce` を選び、既存のテキストランの値を `N1` から `N-EDIT` に変えた一時コピーも作ります。そのコピーを LibreOffice で開き直し、同じページに編集後の値が描かれるところまで確かめました。Microsoft PowerPoint 実機での表示と操作は今回の試験範囲外です。全ページについて調べたのは機械的な項目で、折り返しと矢印を目視した範囲は表の代表場面です。

```sh
python slides/review/pptx/render_checkpoints.py slides/dist /tmp/checkpoints
```

使用した道具は python-pptx 1.0.2、LibreOffice、Poppler の pdftoppm と pdftotext です。
