# IMS 教材の描画と操作の検証

日英各11デッキの原稿と生成器を、作業ツリーに差分のなかった `work` の `49b6b8c7` と比較した。各言語の原稿258ページに、通常のページとシーンの段階を合わせて870の停止位置がある。

[代表場面の変更前後](comparison.png) · [3テーマの同一場面](themes.png) · [全ページの変更箇所](pages.md) · [各章と図の対応](inventory.md)

## 図から何を読めるか

|画面|静止した画面で追えること|表示の検証|
|---|---|---|
|登録の nonce|S-CSCF が生成した N1 と認証待ちの記録に保存した N1 が、PutChallenge の両端に残る。次の REGISTER では response の検証と nonce の照合を追える。|[生成から照合まで](editorial/nonce-stops.png)|
|Path と Service-Route|UE、P-CSCF、S-CSCF の位置を保ったまま要求の向きが変わる。右欄で P-CSCF の前後の Route を比べられる。|[保存する側と使う側](editorial/routes-stops.png)|
|メディアの再交渉|例示ポート A の合意、提案 B、先に B に切り替えた中継先を区別する。新しいアンサーの成立前に拒否された例で、復旧の成功を確認してから 488 を UE に渡す。|[復旧の停止点](editorial/rollback-stops.png)・[Book の幅390px](book/rollback-ja-390.png)|

最初の2場面は同じ停止点を旧版から撮影した。復旧場面の比較元は当時の Book の図。参考パッケージの6場面も Chromium で進めて一時停止し、停止中にも送受信者や値の持ち主を読める点を採り入れた。参考画面の配色と段階数は、現在の原稿と出力先に合わせて選び直した。

## 検証範囲

- HTML は Chromium で日英両方の全停止位置を順送り、逆送り、直接リンクからの再読み込みで比較した。デッキ本文に加えて外部資源の読み込みがないこと、使用フォント、文字のはみ出しも調べた。[操作と画面サイズ別の結果](browser.md)
- PPTX は LibreOffice で全22ファイルを PDF に描画した。代表場面ではチェックポイントの信号と値を読み、値を書き換えたコピーを再描画した。[比較画像と編集試験](pptx/README.md)
- Book は日英それぞれ25章のリンク、引用、図の対応を検査し、参照される SVG 240枚を既定テーマで再生成した。3テーマの代表図を幅390pxと720pxで描画した。スマートフォンでは細かなフィールドに原寸表示を使える。[幅別の比較](editorial/book-sizes.png)
- Go 1.27.4 でスライドの7パッケージを試験した。S-CSCF、P-CSCF、プリコンディション、ミキサー、MRFC、SMS、IP-SM-GW、Diameter の各パッケージの試験も通った。元のデッキの知識の移行表、用語集、日本語、公開文面、リンクの検査を実行した。

全停止位置の縮小図は [日本語](contact-sheets/ja) と [英語](contact-sheets/en) にデッキ名で保存した。縮小図は構図の連続を見るための一覧で、文字の読みやすさは実寸の代表画像で確認できる。各出力の作り方とテーマ追加方法は [著者向け手順](../README.ja.md) を参照。

### デッキごとの停止位置

Chromium の検査ログから集計した。各言語で、幅1280pxと390pxのどちらも全位置に直接移動した。全22ファイルで順送りとの差、文字のはみ出し、追加のネットワーク要求は0件だった。

| デッキ | 停止位置（各言語） | 実際に描いた全画面 |
| --- | ---: | --- |
| 00-go | 60 | [日本語](contact-sheets/ja/00-go.jpg) · [英語](contact-sheets/en/00-go.jpg) |
| 01-packages | 31 | [日本語](contact-sheets/ja/01-packages.jpg) · [英語](contact-sheets/en/01-packages.jpg) |
| 02-network | 40 | [日本語](contact-sheets/ja/02-network.jpg) · [英語](contact-sheets/en/02-network.jpg) |
| 03-captures | 40 | [日本語](contact-sheets/ja/03-captures.jpg) · [英語](contact-sheets/en/03-captures.jpg) |
| 04-registration | 92 | [日本語](contact-sheets/ja/04-registration.jpg) · [英語](contact-sheets/en/04-registration.jpg) |
| 05-call | 104 | [日本語](contact-sheets/ja/05-call.jpg) · [英語](contact-sheets/en/05-call.jpg) |
| 06-sms | 123 | [日本語](contact-sheets/ja/06-sms.jpg) · [英語](contact-sheets/en/06-sms.jpg) |
| 07-mmtel | 93 | [日本語](contact-sheets/ja/07-mmtel.jpg) · [英語](contact-sheets/en/07-mmtel.jpg) |
| 08-mrf | 73 | [日本語](contact-sheets/ja/08-mrf.jpg) · [英語](contact-sheets/en/08-mrf.jpg) |
| 09-volte | 113 | [日本語](contact-sheets/ja/09-volte.jpg) · [英語](contact-sheets/en/09-volte.jpg) |
| 10-interconnect | 101 | [日本語](contact-sheets/ja/10-interconnect.jpg) · [英語](contact-sheets/en/10-interconnect.jpg) |

## 全件検査で直した表示差

変更前の環境では英語の MMTel 表紙と VoLTE の見出しが、細字で測った高さに太字を描いて折り返した。見出しの測定にも表示と同じ字の太さを使うよう直した。登録の長いフィールドは値を省略せず、対になる欄の余白を調整した。

途中版では、日本語の VoLTE の長いシーンで操作バーが2行になると、順送りで表示した図と URL から開いた図の縮尺が異なった。ボタンを並べた後の表示領域を測り直して修正した。横向き端末では、画面下のボタンで段階を再演したときに図が画面外に残ったため、操作したボタンにフォーカスを残して場面を表示し直す。実際のクリックで開始直後の見出しと図を検査する。

通話デッキには復旧場面を追加した。番号で開く参照ページは従来の宛先を原稿に記録し、日英の `#20`、`#21`、`#22` は以前と同じ見出しを開く。挿入前に存在した1,722のアドレスを生成済み HTML と照合した。

## 再現する

リポジトリの `slides/` で実行する。別のテーマを書き出す例では Book の正本と生成先を分ける。

```sh
go run ./cmd/slides figures
go run ./cmd/slides check
go run ./cmd/slides build
go test -timeout 500s ./...
node check-html.js
go run ./cmd/slides -theme forest -out /tmp/ims-forest build
go run ./cmd/slides -theme forest -out /tmp/ims-forest figures
python review/contact_sheets.py dist /tmp/ims-contact-sheets
```

Playwright の通常の Chromium を使う検査はローカル HTML を直接開く。今回の管理環境では生成先をループバックで配信し、`CHROMIUM_PATH=/usr/bin/chromium` と、末尾が `/` の `SLIDES_CHECK_BASE_URL` を指定した。図やスクリプトは HTML 内に収まる。

## 残る確認

Microsoft PowerPoint 実機、Safari、Firefox、スクリーンリーダーによる通読は今回の試験範囲外。検証時のラテン文字は主に Liberation Sans、日本語は Noto Sans CJK JP で描画した。別のフォント環境で折返しが変わる場合は、同じ検査と代表ページの描画で確認する。

既存の学習単位29件について、`slides check` は記録したコミットから実装または試験が変わっていることを通知する。元の版にもある再読候補で、章全体を再検証した記録は更新していない。
