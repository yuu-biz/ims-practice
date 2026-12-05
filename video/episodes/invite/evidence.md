# 説明と根拠の対応（invite）

種別は次の四つです。

- 標準: 公開標準が定めること。
- 実装: このリポジトリの実装の選択。
- 模式: 説明のために選んだ表し方や例の値。
- 実測: 動かして観察したこと。

## 確かめたことと確かめていないこと

- 読んだもの: 手順書 `docs/guide/ja/call.md`（手順 1 から 7 と、シーケンス図、「登場するノード」）、Book `docs/book/ja/call.md`（INVITE の道筋、Route で立場を見分ける節）、コード（下の表の行）。
- 実行した試験: `internal/ue` の `TestCallThroughTheWholeIMS` を `golang:1.27.4-alpine` のコンテナで実行し、成功（`out/invite/gotest-call.log`）。この試験は 1 つのプロセスの中で IMS 全体を動かし、A の呼が B に着いて応答され、音声が往復するところまで通る。ホップごとのヘッダは検査していないので、ホップごとの主張はコードの読みと手順書による。
- 実行していないもの: Compose の e2e と pcap の確認。この制作は動画の試作で、信号の流れを変えていない。
- 標準の条項: 画面と字幕には条項番号を出さない。下の表の「手順書が挙げる条項」は、手順書が本文に書いている条項番号の写しで、この制作では標準の本文を読み直していない。

## 画面の主張と根拠

| 場面 | 主張と条件 | 種別 | 根拠 |
| --- | --- | --- | --- |
| S01 | A と B は同じ網に登録済みで、どちらも同じ P-CSCF と S-CSCF が担当する | 実装（ラボの構成） | 手順書「登場するノード」（`docs/guide/ja/call.md` 26-40 行）。P-CSCF は両方の UE を担当、S-CSCF も両方を担当 |
| S01 | A の INVITE の宛先（Request-URI）は電話番号の `tel:+1-202-555-0102`。A は B の居場所を知らない | 実装・模式 | 手順書手順 1（126 行）。番号は 555-0100 から 0199 の架空用の範囲（40 行付近の注記） |
| S01 | INVITE の Route は、P-CSCF と、登録で受け取った Service-Route | 標準・実装 | `internal/ue/call.go:25-27`（routeSet）、`call.go:103-111`（Invite に Route と SDP のオファーを渡す）。手順書が挙げる条項: TS 24.229 5.1.2A.1.1（手順書 127 行） |
| S01 | Supported に 100rel、timer、199、precondition を入れる | 標準・実装 | 手順書 128 行（RFC 3262、RFC 4028、RFC 6228、RFC 3312）。カードには手順書の並びを写した |
| S01 | SDP のオファーは A の受け取り先（アドレスとポート）を示す | 標準 | 手順書 131 行（RFC 3264）。カードでは中身を一語にまとめた |
| S01 | P-CSCF は、一番上の Route に自分のユーザー部「term」が無ければ、A から出ていく側の通過と判断する | 実装 | `internal/pcscf/session.go:100-103`、「term」を Path に入れるのは `internal/pcscf/pcscf.go:1066`。標準が求めるのは、発信側と着信側を見分けることで、見分ける印を「term」にするのはこの実装の選択。手順書が挙げる条項: TS 24.229 5.2.6.2（手順書 137 行） |
| S01 | P-CSCF は P-Asserted-Identity に A の公開の名前を入れ、網の中ではこれを信用する | 標準・実装 | `internal/pcscf/session.go:164-167`。手順書 140 行（TS 24.229 5.2.6.3.3 と書いてある） |
| S01 | P-CSCF は Record-Route に自分を入れ、このあとの要求も自分を通るようにする | 標準・実装 | `internal/pcscf/session.go:211-218`。手順書 141 行 |
| S01 | P-CSCF は、A の INVITE を S-CSCF へ送る | 実装 | `internal/pcscf/session.go:153-161`（Route を登録の Service-Route にそろえる）。手順書 135 行。送る先は Route の先頭の S-CSCF |
| S01 | メディアの中継ノードの制御（SDP の書き換え）は動画では省く | 省略 | 手順書 142 行。最後の字幕で、省いたと言う |
| S02 | S-CSCF は、Route の先頭のユーザー部「orig」で、A 側の担当として動く。この印は A の登録の 200 OK で配った Service-Route にある | 標準・実装 | `internal/scscf/session.go:74`（`top.User == "orig"`）、`internal/scscf/scscf.go:577`（Service-Route に `orig` を入れる）。手順書が挙げる条項: TS 24.229 5.4.3.1（手順書 150 行） |
| S02 | S-CSCF は A が登録済みかを確かめる | 標準・実装 | `internal/scscf/session.go:126-140`（登録が無ければ 403） |
| S02 | 宛先は電話番号のまま。S-CSCF が DNS の ENUM で SIP の URI に変える | 標準・実装 | `internal/scscf/session.go:170-185`。手順書 150-154 行（RFC 6116、TS 24.229 5.4.3.2 手順 10）。Book 127 行 |
| S02 | 番号は逆順に並べた数字を `e164.arpa` の下に置いたドメイン名で引く（`2.0.1.0.5.5.5.2.0.2.1.e164.arpa`） | 標準・実装 | 手順書 152 行。ラボのゾーン `deploy/compose/dns/e164.arpa.zone` 14 行 |
| S02 | 返る URI は `sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org`（ラボの値） | 模式（ラボの値） | ゾーンの 14 行。手順書 153 行 |
| S02 | S-CSCF は Record-Route に自分を入れる | 標準・実装 | `internal/scscf/session.go:195-197`。Book 150 行 |
| S02 | 新しい宛先のドメインを I-CSCF に回す | 実装 | 手順書 160 行（NAPTR と SRV で引く）。DNS のこの引き方は図に出さない |
| S03 | I-CSCF は B の公開の名前を入れた LIR を HSS に送る（Cx、Diameter） | 標準・実装 | `internal/icscf/session.go:81-85`。手順書 166 行（TS 29.228 6.1.4、コマンド 302） |
| S03 | HSS は B を担当する S-CSCF の Server-Name を LIA で返す | 標準・実装 | `internal/icscf/session.go:92-112`。手順書 166 行 |
| S03 | I-CSCF は、その S-CSCF を Route の一番上に入れて INVITE を転送する。Record-Route は付けない | 標準・実装 | `internal/icscf/session.go:127`（toSCSCF）、同 `:144-151`。手順書 168 行。字幕では Record-Route を付けないことは言わない |
| S03 | このラボでは B の担当も同じ S-CSCF なので、INVITE は同じノードに戻る | 実装（ラボの構成） | 手順書 183 行、Book 160 行 |
| S03 | 戻った INVITE の Route に「orig」は無く、S-CSCF は B を担当する側として動く | 標準・実装 | `internal/scscf/session.go:74-82`（`orig` でなければ着信側の `default`）。手順書 176 行（TS 24.229 5.4.3.3） |
| S03 | S-CSCF は B の登録を見つけて、宛先を B が登録した Contact にし、登録のときの Path を Route に入れる | 標準・実装 | `internal/scscf/session.go:321`（RegistrationOf）、`:350-353`（RequestURI に Contact、Path を Route に）。手順書 180-181 行 |
| S03 | P-CSCF は、一番上の Route の「term」で、B へ向かう側の通過と判断する | 実装 | `internal/pcscf/session.go:100-103`。手順書 187 行 |
| S03 | P-CSCF は INVITE を、B の Contact ではなく、B の REGISTER が来たアドレスへ送る | 実装 | `internal/pcscf/session.go:198-200`。手順書 191 行（NAT の内側の UE にはそちらでしか届かない） |
| S03 | 省いたもの: MMTel AS（発信側と着信側で 1 回ずつ、S-CSCF から呼ばれる）と、音声の中継ノードの制御 | 省略 | 手順書 120 行、142 行、150 行、176 行。最後の字幕で言う |
| 全体 | この呼は成功する。INVITE はそのまま B に着き、B は応答する | 実測 | `TestCallThroughTheWholeIMS` の成功（上の「確かめたこと」） |

## 画面に出した値と名前

- 電話番号 `+1-202-555-0102` は、手順書の例で、架空用の範囲の値。
- 役割名（「網の窓口」など）は説明のための呼び名。登録の回と同じにした。
- 場面の図の「A」「B」は端末の呼び名で、手順書の UE 1 と UE 2 にあたる。
- ENUM の問い合わせと答えの線は、DNS の信号を表す。SIP と Diameter のどちらでもないので、灰色の点線で描いた。
