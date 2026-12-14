# 各ページに残した構図

番号はデッキのスライド選択欄に表示する 1 始まりの番号です。ID は日英共通です。「保持」は、そのページの原稿と図の種類を維持し、共通の描画変更を適用したものです。Book 欄はそのシーンの図を使う章を示します。各図の段階は [デッキ別の一覧](inventory.md) から確認できます。

## 00-go

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | このリポジトリを読むための Go / Go for reading this repository | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `3` | コードの形 / The shape of the code | 保持 |  |
| 4 | `packages` | ディレクトリ 1 つがパッケージ 1 つ | 保持 |  |
| 5 | `5` | 毎ページで出会う書き方 / What you meet on every page | 保持 |  |
| 6 | `bytes` | バイト列を組み立てる | 保持 |  |
| 7 | `interfaces` | 小さなインタフェース | 保持 | [go-reading](../../docs/book/ja/go-reading.md) |
| 8 | `switch` | インタフェースと型の switch | 保持 |  |
| 9 | `errors` | エラーは値 | 保持 |  |
| 10 | `select` | context.Context で待つのをやめる | 保持 |  |
| 11 | `goroutines` | goroutine と channel | 保持 | [go-reading](../../docs/book/ja/go-reading.md) |
| 12 | `locks` | ロックは利用者ごとにかける | 保持 | [design-registration-order](../../docs/book/ja/design-registration-order.md)、[go-reading](../../docs/book/ja/go-reading.md) |
| 13 | `generics` | ジェネリクスは小さな道具だけ | 保持 |  |
| 14 | `14` | 仕様の形をしたパッケージを読む / Reading a spec-shaped package | 保持 |  |
| 15 | `terms` | 仕様の用語から型へ | 保持 | [go-reading](../../docs/book/ja/go-reading.md) |
| 16 | `rp-bytes` | Marshal と ParseRP を試験で確かめる | 保持 |  |
| 17 | `17` | 参照 / Reference | 保持 |  |
| 18 | `18` | 読む順番 / Reading order | 保持 |  |
| 19 | `19` | 試験のファイルと Example / Test files and Examples | 保持 |  |
| 20 | `20` | 表駆動の試験 / Table-driven tests | 保持 |  |
| 21 | `21` | 自分で動かす場合（試験を選ぶ） / Running it yourself: choosing the tests | 保持 |  |
| 22 | `22` | 自分で動かす場合（コンテナの Go とホストの Go） / Running it yourself: Go in a container, Go on the host | 保持 |  |
| 23 | `23` | なぜ Go なのか / Why Go | 保持 |  |
| 24 | `24` | 参考資料 / Where to read more | 保持 |  |

## 01-packages

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | このリポジトリのパッケージ構成 / The package layout of this repository | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `one-binary` | 実行ファイルは 3 つ | 保持 | [overview](../../docs/book/ja/overview.md) |
| 4 | `layers` | internal/ を層で見る | 保持 |  |
| 5 | `state` | 状態は Store に置く | 保持 | [design-shared-state](../../docs/book/ja/design-shared-state.md)、[overview](../../docs/book/ja/overview.md) |
| 6 | `boundaries` | 差し替えられる境界 | 保持 |  |
| 7 | `trace` | REGISTER をコードで追う | 保持 |  |
| 8 | `trace-scscf` | S-CSCF が認証を求めるコード | 保持 |  |
| 9 | `9` | 参照 / Reference | 保持 |  |
| 10 | `10` | リポジトリの一番上 / The top of the repository | 保持 |  |
| 11 | `11` | Compose のノードと役割 / The nodes of the Compose setup and their roles | 保持 |  |
| 12 | `12` | 役割のパッケージ（CSCF と HSS） / The role packages: CSCFs and HSS | 保持 |  |
| 13 | `13` | 役割のパッケージ（AS、メディア、UE、観測） / The role packages: AS, media, UE, observation | 保持 |  |
| 14 | `14` | プロトコルのパッケージ / The protocol packages | 保持 |  |
| 15 | `15` | そのほかのパッケージ / The other packages | 保持 |  |
| 16 | `16` | コードを読むときの手がかり / Three handles for reading the code | 保持 |  |
| 17 | `17` | 試験で全体を動かす / Tests that run the whole system | 保持 |  |
| 18 | `18` | 参考資料 / Where to read more | 保持 |  |

## 02-network

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | この IMS の地図 / The map of this IMS | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `jobs` | IMS が SIP のプロキシに足したもの | 保持 | [overview](../../docs/book/ja/overview.md) |
| 4 | `backbone` | 信号の通り道 | 保持 |  |
| 5 | `sip-points` | SIP を運ぶ参照点 | 保持 | [overview](../../docs/book/ja/overview.md) |
| 6 | `diameter-points` | Diameter を運ぶ参照点 | 保持 | [overview](../../docs/book/ja/overview.md) |
| 7 | `other-points` | HTTP、H.248、メディアの参照点 | 保持 |  |
| 8 | `reading-map` | 地図のどこをどこで読むか | 保持 |  |
| 9 | `9` | 参照 / Reference | 保持 |  |
| 10 | `10` | UE の近くのノード / The nodes at the edge | 保持 |  |
| 11 | `11` | ホーム網のノード / The nodes of the home network | 保持 |  |
| 12 | `12` | アプリケーションサーバー、SC、MRF / The application servers, the SC and the MRF | 保持 |  |
| 13 | `13` | 網の境界と、網を外から見る道具 / The border, and what watches from outside | 保持 |  |
| 14 | `14` | この地図に無いもの / What this map leaves out | 保持 |  |
| 15 | `15` | 地図はリポジトリのどこにあるか / Where the map is in the repository | 保持 |  |

## 03-captures

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | キャプチャの読み方とラボ / Reading a capture, and the Lab | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `one-file` | キャプチャは 1 つのファイルにまとまる | 保持 | [observing](../../docs/book/ja/observing.md) |
| 4 | `peers` | 登録の前から記録されているもの | 保持 |  |
| 5 | `copies` | ラボに届くメッセージのコピー | 保持 | [observing](../../docs/book/ja/observing.md) |
| 6 | `one-arrow` | シーケンス図の組み立て方 | 保持 | [observing](../../docs/book/ja/observing.md) |
| 7 | `infer` | ラボが推定する Cx と Rx | 保持 | [observing](../../docs/book/ja/observing.md) |
| 8 | `transactions` | キャプチャの中のトランザクションとダイアログ | 保持 | [observing](../../docs/book/ja/observing.md) |
| 9 | `dialogs` | 1 つの通話に複数のダイアログ | 保持 | [observing](../../docs/book/ja/observing.md) |
| 10 | `not-captured` | キャプチャに写らないメッセージ | 保持 |  |
| 11 | `11` | 参照 / Reference | 保持 |  |
| 12 | `12` | 表示フィルタ / The display filter | 保持 |  |
| 13 | `13` | シーケンス図と音声 / The ladder, and the audio | 保持 |  |
| 14 | `14` | 各パネルの内容 / What each panel shows | 保持 |  |

## 04-registration

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | UE が IMS に登録する流れ / A UE registers with the IMS | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `nodes` | 登場するノード | 保持 |  |
| 4 | `overview` | 全体の流れ | 保持 | [overview](../../docs/book/ja/overview.md)、[registration](../../docs/book/ja/registration.md)、[registration-two-registers](../../docs/book/ja/registration-two-registers.md) |
| 5 | `first-register` | 最初の REGISTER と DNS（1、2） | 保持 |  |
| 6 | `select` | I-CSCF が UAR で HSS に尋ねる（3、4） | 保持 | [registration-two-registers](../../docs/book/ja/registration-two-registers.md) |
| 7 | `challenge` | S-CSCF が認証を求める（5、6） | 調整。N1 の保存元と保存先を対応づけ、401 の送出で区切る。 | [registration-two-registers](../../docs/book/ja/registration-two-registers.md) |
| 8 | `second-register` | 2 回目の REGISTER（7、8） | 調整。UE が 401 で受け取った N1 を、response と Authorization に結びつける。 | [registration-two-registers](../../docs/book/ja/registration-two-registers.md) |
| 9 | `accept` | SAR と 200 OK（9、10） | 段階を分割。認証待ちの記録を読む動作を照合から分け、受信した nonce と保存値の役割を示す。 | [registration-two-registers](../../docs/book/ja/registration-two-registers.md) |
| 10 | `routes` | Path と Service-Route の使い分け | 構図を変更。経路の両端を固定し、両方向とも P-CSCF で変わるヘッダを示す。 | [registration-routes](../../docs/book/ja/registration-routes.md) |
| 11 | `11` | ここまでで登録は完了 / The UE is registered | 保持 |  |
| 12 | `pcscf-subscribe` | P-CSCF が登録の状態を購読する（11、12） | 保持 | [registration-lifecycle](../../docs/book/ja/registration-lifecycle.md) |
| 13 | `ue-subscribe` | UE も登録の状態を購読する（13、14） | 保持 | [registration-lifecycle](../../docs/book/ja/registration-lifecycle.md) |
| 14 | `third-party` | アプリケーションサーバーへの第三者登録（15〜18） | 保持 | [registration-lifecycle](../../docs/book/ja/registration-lifecycle.md) |
| 15 | `deregister` | 登録の解除 | 保持 | [registration-lifecycle](../../docs/book/ja/registration-lifecycle.md) |
| 16 | `registration-order` | REGISTER の順序を Call-ID と CSeq で比べる | 保持 | [design-registration-order](../../docs/book/ja/design-registration-order.md)、[registration-stale-deregistration](../../docs/book/ja/registration-stale-deregistration.md) |
| 17 | `failures` | 失敗の例 | 保持 | [registration-lifecycle](../../docs/book/ja/registration-lifecycle.md) |
| 18 | `18` | 参照 / Reference | 保持 |  |
| 19 | `19` | ラボで同じ流れを見る / The same flow in the Lab | 保持 |  |
| 20 | `20` | 手順を書いたコード / The code of the steps | 保持 |  |
| 21 | `21` | 自分で動かす場合 / If you want to run it | 保持 |  |

## 05-call

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | 音声通話の流れ / A voice call through the IMS | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `nodes` | 登場するノード | 保持 |  |
| 4 | `overview` | 全体の流れ | 保持 | [call](../../docs/book/ja/call.md)、[overview](../../docs/book/ja/overview.md) |
| 5 | `orig-pcscf` | INVITE と発信側の P-CSCF（1、2） | 保持 |  |
| 6 | `orig-scscf` | S-CSCF が番号を SIP URI に変える（3） | 保持 | [call](../../docs/book/ja/call.md) |
| 7 | `entry` | I-CSCF と LIR（4、5） | 保持 | [call](../../docs/book/ja/call.md) |
| 8 | `term` | 着信側の S-CSCF と P-CSCF（6、7） | 保持 | [call](../../docs/book/ja/call.md) |
| 9 | `shape` | 183 と PRACK の全体の形（8、9） | 保持 | [call-signaling](../../docs/book/ja/call-signaling.md) |
| 10 | `answer` | UE 2 が信頼性のある 183 で答える（8） | 保持 | [call-signaling](../../docs/book/ja/call-signaling.md) |
| 11 | `prack` | UE 1 が PRACK で 183 を確認する（9） | 保持 |  |
| 12 | `shape-confirm` | 200 OK と ACK の全体の形（10、11） | 保持 | [call](../../docs/book/ja/call.md) |
| 13 | `confirm` | 180、200 OK、ACK（10、11） | 保持 |  |
| 14 | `media` | 音声が中継ノードを通る（12） | 保持 | [call](../../docs/book/ja/call.md)、[overview](../../docs/book/ja/overview.md) |
| 15 | `shape-bye` | BYE の全体の形（13） | 保持 | [call](../../docs/book/ja/call.md)、[call-signaling](../../docs/book/ja/call-signaling.md) |
| 16 | `bye` | 通話を切る（13） | 保持 |  |
| 17 | `failures` | 失敗の例 | 保持 |  |
| 18 | `unregistered` | 未登録の着信者への INVITE の全体の形 | 保持 | [call-signaling](../../docs/book/ja/call-signaling.md) |
| 19 | `unknown-number` | 失敗の例（存在しない番号） | 保持 | [call-signaling](../../docs/book/ja/call-signaling.md) |
| 20 | `rollback` | UE 1へ488が届く前に中継先を戻す | 追加。488 に対して実際の中継先を戻す順序を示す。 | [design-media-rollback](../../docs/book/ja/design-media-rollback.md) |
| 21 | `20` | 参照 / Reference | 保持 |  |
| 22 | `21` | コードの場所 / Where the code is | 保持 |  |
| 23 | `22` | 自分で動かす場合 / Running it yourself | 保持 |  |

## 06-sms

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | SMS の流れ / A short message through the IMS | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `layers` | SMS over IP の位置づけ | 調整。TP、RP、SIP で包む値と包まれる値を示す。 |  |
| 4 | `nodes` | 登場するノード | 保持 |  |
| 5 | `ifc` | S-CSCF が IP-SM-GW を選ぶしくみ | 保持 | [sms](../../docs/book/ja/sms.md) |
| 6 | `overview` | 全体の流れ（MESSAGE は 6 通） | 保持 | [design-sms-duplicates](../../docs/book/ja/design-sms-duplicates.md)、[sms](../../docs/book/ja/sms.md) |
| 7 | `register` | IP-SM-GW が利用者の登録を知る（R1〜R5） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 8 | `submit` | UE 1 がショートメッセージを送る（1〜4） | 保持 |  |
| 9 | `sc-accept` | SC が受け付ける（5） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 10 | `submit-report` | submit report が UE 1 に戻る（6、7） | 保持 |  |
| 11 | `sc-deliver` | SC が配達を始める（8） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 12 | `mt` | MESSAGE が UE 2 に届く（8〜10） | 保持 |  |
| 13 | `delivery-report` | delivery report（11、12） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 14 | `status-report` | status report（13〜15） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 15 | `absent` | UE 2 が受け取れず、SC が預かる（A1〜A4） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 16 | `alert` | UE 2 が戻ったことを SC に知らせる（A5〜A7） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 17 | `resend` | SC が送り直す（A8、A9） | 保持 |  |
| 18 | `memory` | UE 2 のメモリがいっぱい（B1〜B4） | 保持 |  |
| 19 | `memory-back` | メモリが空いたことを知らせる（B5〜B8） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 20 | `retry` | 再送と配達の報告（D1〜D3） | 保持 | [sms](../../docs/book/ja/sms.md) |
| 21 | `failures` | 失敗するとき | 保持 |  |
| 22 | `summary` | まとめ | 保持 |  |
| 23 | `23` | 参照 / Reference | 保持 |  |
| 24 | `24` | ボディを読む（RP 層） / Read the body: the RP layer | 保持 |  |
| 25 | `25` | ボディを読む（TP 層と文字） / Read the body: the TP layer and the text | 保持 |  |
| 26 | `26` | Wireshark の表示フィルタ / Wireshark display filters | 保持 |  |
| 27 | `27` | コードの場所 / Where the code is | 保持 |  |
| 28 | `28` | 自分で動かす場合 / If you want to run it | 保持 |  |

## 07-mmtel

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | MMTel AS の付加サービス / Supplementary services with the MMTel AS | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `where` | 付加サービスはどこで動くか | 保持 | [services](../../docs/book/ja/services.md) |
| 4 | `nodes` | 登場するノード | 保持 |  |
| 5 | `ifc` | 要求を AS に届ける 4 つのフィルタ条件 | 保持 | [design-as-unavailable](../../docs/book/ja/design-as-unavailable.md)、[mmtel](../../docs/book/ja/mmtel.md)、[services](../../docs/book/ja/services.md) |
| 6 | `sescase` | 発信側か着信側かを伝える P-Served-User | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 7 | `odi` | ODI と 3 つのダイアログ | 保持 | [design-as-unavailable](../../docs/book/ja/design-as-unavailable.md)、[mmtel](../../docs/book/ja/mmtel.md)、[services](../../docs/book/ja/services.md) |
| 8 | `document` | 設定の置き場所（simservs の文書） | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 9 | `ut` | Ut で CFU を有効にする | 保持 |  |
| 10 | `ut-change` | 規則を 1 つだけ PUT する | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 11 | `normal` | AS を通る通常の通話と TIP | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 12 | `oir` | OIR（発信者が識別子を隠す） | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 13 | `cfu` | CFU（すべての着信を転送する） | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 14 | `cfb` | CFB（着信者が話し中） | 保持 |  |
| 15 | `cfnr` | CFNR（誰も応答しない） | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 16 | `cfnr-divert` | CFNR の 199 と転送 | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 17 | `cfnl` | CFNL（着信者が登録していない） | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 18 | `barring` | 発着信の規制 | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 19 | `cw-hold` | CW と HOLD | 保持 | [mmtel](../../docs/book/ja/mmtel.md) |
| 20 | `20` | 参照 / Reference | 保持 |  |
| 21 | `21` | 着信側のコードを読む順番 / The order in the code: terminating | 保持 |  |
| 22 | `22` | 3 つのダイアログはキャプチャでどう見えるか / What three dialogs do to the capture | 保持 |  |
| 23 | `23` | HTTP Digest のチャレンジをコードで見る / The HTTP Digest challenge in the code | 保持 |  |
| 24 | `24` | IR.92 が求めること / What IR.92 asks for | 保持 |  |
| 25 | `25` | 簡略化していること / What this project simplifies | 保持 |  |
| 26 | `26` | コードの場所 / Where the code is | 保持 |  |
| 27 | `27` | 自分で動かす場合（通話と Ut） / Run it yourself: calls and Ut | 保持 |  |
| 28 | `28` | 自分で動かす場合（キャプチャとラボ） / Run it yourself: the capture and the Lab | 保持 |  |
| 29 | `29` | 自分で動かす場合（試験と後片付け） / Run it yourself: tests and clean-up | 保持 |  |

## 08-mrf

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | MRF による音声ガイダンス、呼び出し音、会議 / Announcements, tones and conferences with the MRF | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `roles` | MRF とは | 保持 | [mrf](../../docs/book/ja/mrf.md)、[services](../../docs/book/ja/services.md) |
| 4 | `early` | 応答の前に届く音声 | 保持 | [mrf](../../docs/book/ja/mrf.md) |
| 5 | `announce` | 通話を断る前の音声ガイダンス | 保持 | [mrf](../../docs/book/ja/mrf.md) |
| 6 | `cat` | CAT（着信側が選ぶ呼び出し音） | 保持 | [mrf](../../docs/book/ja/mrf.md) |
| 7 | `create` | 3 人の会議 | 保持 |  |
| 8 | `psi` | 会議の URI は PSI | 保持 | [mrf](../../docs/book/ja/mrf.md) |
| 9 | `refer` | 相手を REFER で招く | 保持 |  |
| 10 | `mix` | フォーカスと混ぜ合わせ | 調整。phone1 に届く B + C を二つの入力と対応づける。 | [mrf](../../docs/book/ja/mrf.md) |
| 11 | `rejoin` | 会議に戻る | 保持 | [mrf](../../docs/book/ja/mrf.md) |
| 12 | `12` | 参照 / Reference | 保持 |  |
| 13 | `13` | 3 つの参照点 / The three reference points | 保持 |  |
| 14 | `14` | 登場するノード / The nodes | 保持 |  |
| 15 | `15` | RFC 4240 で AS が MRF に頼む / How the AS asks: RFC 4240 | 保持 |  |
| 16 | `16` | 呼び出し音を止めて比べる / The same call with the tone off | 保持 |  |
| 17 | `17` | 割込通話と保留 / Call waiting and hold | 保持 |  |
| 18 | `18` | 会議イベントパッケージ / The conference event package | 保持 |  |
| 19 | `19` | Wireshark の表示フィルタ / Wireshark display filters | 保持 |  |
| 20 | `20` | 簡略化していること / What this project simplifies | 保持 |  |
| 21 | `21` | コードの場所 / Where the code is | 保持 |  |
| 22 | `22` | 自分で動かす場合（音声ガイダンスとラボ） / Run it yourself: the announcement and the Lab | 保持 |  |
| 23 | `23` | 自分で動かす場合（キャプチャと後片付け） / Run it yourself: the capture and clean-up | 保持 |  |

## 09-volte

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | VoLTE の呼の流れ / The VoLTE call flow | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `3` | ソフトフォンの通話から変わること / What changes from the softphone's call | 保持 |  |
| 4 | `nodes` | 登場するノード | 保持 | [access-and-borders](../../docs/book/ja/access-and-borders.md) |
| 5 | `attach` | attach と P-CSCF の発見 | 保持 | [volte](../../docs/book/ja/volte.md) |
| 6 | `challenge` | IMS-AKA の最初の REGISTER と 401（1〜6） | 保持 | [volte](../../docs/book/ja/volte.md) |
| 7 | `answer` | IMS-AKA で網を認証して認証応答を返す（7〜12） | 保持 | [access-and-borders](../../docs/book/ja/access-and-borders.md)、[volte](../../docs/book/ja/volte.md) |
| 8 | `identity` | ISIM の無い端末の識別子 | 保持 |  |
| 9 | `9` | Rx でのポリシー制御と VoLTE の通話 / Policy control over Rx, and the VoLTE call | 保持 |  |
| 10 | `signalling-path` | 信号の経路の AAR（#786） | 保持 | [volte](../../docs/book/ja/volte.md) |
| 11 | `media` | 通話のメディアの AAR | 保持 | [access-and-borders](../../docs/book/ja/access-and-borders.md)、[volte](../../docs/book/ja/volte.md) |
| 12 | `precondition` | プリコンディション（資源がそろうまで鳴らさない） | 調整。local と remote の充足、呼出しの開始を個別に追う。 | [volte](../../docs/book/ja/volte.md) |
| 13 | `release` | 網が bearer を落とす | 保持 | [volte](../../docs/book/ja/volte.md) |
| 14 | `14` | 参照 / Reference | 保持 |  |
| 15 | `15` | EPC スタブが残すものと省くもの / What the EPC stub keeps, and what it leaves out | 保持 |  |
| 16 | `16` | attach のほかの見どころ / Attach: what else to see | 保持 |  |
| 17 | `17` | UE とアクセス網の境界をコードで見る / The boundary between the UE and the access network, in the code | 保持 |  |
| 18 | `18` | IMS-AKA の鍵 / The keys of IMS AKA | 保持 |  |
| 19 | `19` | IMS-AKA の前半と後半で見えること / IMS AKA: what the two parts show | 保持 |  |
| 20 | `20` | 認証ベクトルをコードで見る / The authentication vector, in the code | 保持 |  |
| 21 | `21` | ESP を使わない sec-agree / The security agreement without ESP | 保持 |  |
| 22 | `22` | 通話のメディアの AAR を読む / Reading the AAR for the media of a call | 保持 |  |
| 23 | `23` | 音声を運ぶ dedicated bearer / The dedicated bearer that carries the voice | 保持 |  |
| 24 | `24` | プリコンディションの行を読む / Read the precondition lines | 保持 |  |
| 25 | `25` | 呼び出しの条件をコードで見る / When the callee may ring, in the code | 保持 |  |
| 26 | `26` | コーデックの offer と answer / The offer and the answer of the codecs | 保持 |  |
| 27 | `27` | AMR のフレーム、RTCP、DTMF / AMR frames, RTCP and DTMF | 保持 |  |
| 28 | `28` | セッションタイマー、Reason、早期メディア、保留 / Session timer, Reason, early media, hold | 保持 |  |
| 29 | `29` | bearer が落ちたときの見え方 / How it looks when the bearer is lost | 保持 |  |
| 30 | `30` | IR.92 が求めること / What IR.92 asks for | 保持 |  |
| 31 | `31` | 作っていないもの / What is not built | 保持 |  |
| 32 | `32` | 簡略化していること / What this project simplifies | 保持 |  |
| 33 | `33` | Wireshark の表示フィルタ / Wireshark display filters | 保持 |  |
| 34 | `code` | コードの場所 | 保持 |  |
| 35 | `35` | 自分で動かす場合 / If you want to run it yourself | 保持 |  |

## 10-interconnect

| 番号 | ID | 見出し | 原稿と構図 | Book の章 |
| ---: | --- | --- | --- | --- |
| 1 | `1` | 境界でつながる 2 つの IMS 網 / Two IMS networks joined at the border | 保持 |  |
| 2 | `2` | このデッキで分かること / What this deck covers | 保持 |  |
| 3 | `networks` | 2 つの網 | 保持 | [access-and-borders](../../docs/book/ja/access-and-borders.md) |
| 4 | `legs` | IBCF は B2BUA | 保持 | [access-and-borders](../../docs/book/ja/access-and-borders.md) |
| 5 | `refpoints` | 境界の 4 つの参照点 | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 6 | `overview` | 網 A から網 B への通話 | 保持 |  |
| 7 | `exit` | 網 A が相手網を見つけて送り出す（1〜4） | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 8 | `entry` | 網 B に入って UE B1 に届くまで（5〜7） | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 9 | `four-dialogs` | 1 つの通話の 4 つのダイアログ | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 10 | `dialogs` | 境界まわりの 3 つのダイアログと 3 つの Call-ID | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 11 | `media` | メディアが 2 つの TrGW を通る（9） | 保持 | [access-and-borders](../../docs/book/ja/access-and-borders.md)、[interconnect](../../docs/book/ja/interconnect.md) |
| 12 | `mismatch` | 2 つの取り決めが食い違うとき | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 13 | `screen` | 相手網でない送信元からの要求 | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 14 | `sms` | 網をまたぐショートメッセージ | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 15 | `sms-b` | TFR は名前で IP-SM-GW に届く | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 16 | `sms-absent` | UE B1 がショートメッセージを受けないとき | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 17 | `conference` | 境界を越える会議 | 保持 | [interconnect](../../docs/book/ja/interconnect.md) |
| 18 | `18` | 参照 / Reference | 保持 |  |
| 19 | `19` | 両方の網のノード / The nodes of both networks | 保持 |  |
| 20 | `20` | 3 つのキャプチャに写るもの / What the three captures hold | 保持 |  |
| 21 | `21` | 網の構成を隠す / Topology hiding | 保持 |  |
| 22 | `22` | 事業者どうしの取り決め / The agreement of two operators | 保持 |  |
| 23 | `23` | IBCF が起動し直したとき / When an IBCF instance starts again | 保持 |  |
| 24 | `24` | Wireshark の表示フィルタ / Wireshark display filters | 保持 |  |
| 25 | `25` | 簡略化していること / What this project simplifies | 保持 |  |
| 26 | `26` | コードの場所 / Where the code is | 保持 |  |
| 27 | `27` | 自分で動かす場合 / If you want to run it yourself | 保持 |  |
| 28 | `28` | この先に読むもの / Where to go from here | 保持 |  |
