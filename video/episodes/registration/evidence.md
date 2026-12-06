# 説明と根拠の対応（registration）

種別は次の四つです。

- 標準: 公開標準が定めること。
- 実装: このリポジトリの実装の選択。
- 模式: 説明のために選んだ表し方や例の値。
- 実測: 動かして観察したこと。

## 確かめたことと、根拠の読み方

- 読んだもの: 手順書 `docs/guide/ja/registration.md`（登場するノード、手順 1 から 10）、`docs/guide/ja/volte.md`（「IMS-AKA を 1 段ずつ追う」と「ESP を使わない sec-agree」）、`docs/guide/ja/README.md`（224-225 行）。Book の `network-layers.md`、`phone-call.md`（40 行）、`connect-then-register.md`、`first-registration.md`、`registration.md`（44 行）、`registration-routes.md`（1-30 行）、`registration-two-registers.md`（98 行）、`registration-lifecycle.md`（22 行、252 行、259 行、385 行、412 行）。コードと RFC は下の表の行と節。
- コードの行番号はコミット `776de664` のもの。画面の S17 が挙げるコミット `f8414c13` と比べると、表が引くファイル（`internal/aka`、`internal/scscf`、`internal/ue` の `aka.go`、`ue.go`、`phone.go`、`internal/pcscf` の `pcscf.go`、`secagree.go`、`internal/icscf`、`internal/hss/hss.go`、`internal/ims/refresh.go`、`deploy/compose/scscf.yaml`）と、下の 2 つの試験のファイルに差分は無い。
- 実行した試験: `internal/` が `776de664` と同じ木で、`golang:1.27.4-alpine` のコンテナで次の 2 つを実行し、どちらも成功した。
  - `internal/ue` の `TestIMSAKAAnswersWithAKAv2`（`internal/ue/aka_ims_test.go:368-410`）。UE と IMS 全体を 1 つのプロセスで動かす。保護されていないポートを REGISTER と 401 が通ること、最初の REGISTER の Authorization に algorithm が無いこと、401 が AKAv2-SHA-256、AKAv1-MD5 の順に示すこと、答えの REGISTER が保護ポートを通り、algorithm=AKAv2-SHA-256 で 64 桁の response を持つこと、登録が済むことを確かめる。
  - `internal/scscf` の `TestRegistrationWithIMSAKA`（`internal/scscf/aka_test.go:107-144`）。同じプロセスで動かすこの実装の HSS を相手にした S-CSCF に、P-CSCF が転送する形の REGISTER を送る。401 の ik と ck が USIM の導く IK と CK に等しいこと、答えに 200 と XRES から計算した rspauth が返ること、前の nonce と response を繰り返す保護された再登録に 401 ではなく 200 が返ること、SAR が REGISTRATION、RE_REGISTRATION、USER_DEREGISTRATION の順に出ることを確かめる。
- Compose の e2e と pcap は、この表の根拠にしていない。ホップごとのヘッダと Diameter の主張は、コードの読みと、手順書が載せたキャプチャの記録（`docs/guide/ja/volte.md` 118-153 行）による。
- 3GPP の条項: 手順書か Book が本文に書いている条項番号の写しで、版はその文書が示すもの。入門の Book の章は Release 18 の版（`docs/book/ja/preface.md` 66 行）、`registration.md` の手順書も Release 18（11 行）、`volte.md` の手順書は TS 24.229 V20.1.0、TS 33.203 V20.0.0、TS 33.102 V19.1.0（9 行）。
- RFC: 表に書いた節は、RFC Editor の本文で読んだもの。

## 参照した標準の所在

| 標準 | 表で使う版 | 所在 |
| --- | --- | --- |
| TS 23.002 | V18.0.0 | <https://www.3gpp.org/DynaReport/23002.htm> |
| TS 23.228 | V18.12.0 | <https://www.3gpp.org/DynaReport/23228.htm> |
| TS 24.229 | V18.11.0、V20.1.0（行ごとに書く） | <https://www.3gpp.org/DynaReport/24229.htm> |
| TS 29.228 | V18.0.0 | <https://www.3gpp.org/DynaReport/29228.htm> |
| TS 29.229 | V18.1.0 | <https://www.3gpp.org/DynaReport/29229.htm> |
| TS 33.102 | V19.1.0 | <https://www.3gpp.org/DynaReport/33102.htm> |
| TS 33.203 | V18.1.0、V20.0.0（行ごとに書く） | <https://www.3gpp.org/DynaReport/33203.htm> |
| RFC 3261 | 10.2.1.1、10.2.2、10.2.4、10.3 | <https://www.rfc-editor.org/rfc/rfc3261#section-10> |
| RFC 3310 | 3.2、3.3、3.5 | <https://www.rfc-editor.org/rfc/rfc3310#section-3.2> |
| RFC 3327 | 5.3、5.4 | <https://www.rfc-editor.org/rfc/rfc3327#section-5.3> |
| RFC 3608 | 6.1 | <https://www.rfc-editor.org/rfc/rfc3608#section-6.1> |
| RFC 4169 | 2.1 | <https://www.rfc-editor.org/rfc/rfc4169#section-2.1> |

## 画面の主張と根拠

| 場面 | 主張と条件 | 種別 | 根拠 |
| --- | --- | --- | --- |
| S01 | 電波とインターネットが使えても、電話を受ける準備（IMS への登録）は別に済ませる必要がある | 標準 | Book `connect-then-register.md` 17 行（TS 23.228 V18.12.0 5.1.0、5.2.2.3）、29 行（TS 33.203 V18.1.0 6.1.1。IMS のサービスの前に、公開の名前の登録と IMS での認証が要る） |
| S01 | 端末の画面（電波の棒、4G、読み込むページ、灰色の電話の札） | 模式 | `connect-then-register.md` 17 行の「アンテナと 4G の表示は接続まで、音声通話は登録まで」に合わせた絵 |
| S02 | 携帯の網は、アクセス網、パケットコア、IMS の三層に分けて見られる | 標準・模式 | Book `network-layers.md` 7-13 行（TS 23.002 V18.0.0 3.2 は網をアクセス網とコア網に分け、コア網を CS、PS、IMS に分ける）。三層の分け方は Book の説明の区分 |
| S02 | パケットコアは IP の通り道を用意し、インターネットへの道もここを通る | 標準 | `network-layers.md` 12 行、17 行（PDN GW がパケットコアの出口で、その先に IMS とインターネットがある） |
| S02 | IMS は電話などのサービスを受け持ち、登録の相手は IMS | 標準 | `network-layers.md` 13 行、`connect-then-register.md` 14 行 |
| S02 | 動画は IMS 用の IP 接続ができたところから始める | 模式（例の条件） | `connect-then-register.md` 12 行（パケットコアが IMS 用の接続を設定し、IP アドレスを割り当てる）。Book `first-registration.md` 9 行も同じ前提 |
| S02 | 端末は P-CSCF の場所をもう知っている | 標準・実装 | `connect-then-register.md` 13 行（TS 23.228 V18.12.0 5.1.1.0 が知り方を 3 つ挙げる）。この実装では EPC のスタブが、デフォルトベアラを設定するメッセージで P-CSCF のアドレスを渡す（同 51-70 行） |
| S03 | 電話には合図と声の二つの仕事がある。合図は SIP、声は RTP | 標準 | Book `phone-call.md` 40 行（TS 23.228 V18.12.0 4.0） |
| S03 | 登録は合図の側の準備で、登録が済んでも声はまだ流れない | 標準 | Book `first-registration.md` 22 行（登録は通話を確立する手順でも、音声を流し始める手順でもない） |
| S04 | 例の条件: VoLTE の端末、初めての登録、SIM の鍵で認証（IMS AKA）、一回で成功 | 模式（例の選び方） | Book `first-registration.md` 5-12 行と同じ条件 |
| S04 | 条件が変わると、やり取りの数も変わる | 標準 | `first-registration.md` 14 行（SQN がずれれば再同期で 1 往復増え、期限前の再登録ではチャレンジを省くこともある） |
| S05 | 端末（UE）は登録を申し込む側 | 標準 | 手順書 `registration.md` 22 行 |
| S05 | P-CSCF は端末からの SIP を最初に受け取る | 標準 | Book `network-layers.md` 59 行（TS 23.228 V18.12.0 4.6.1） |
| S05 | I-CSCF はこの利用者を受け持つ S-CSCF へ要求を回す | 標準 | `network-layers.md` 60 行（4.6.2） |
| S05 | S-CSCF は本人を確かめ、登録を受け付けて覚えておく | 標準 | `network-layers.md` 61 行（4.6.3） |
| S05 | HSS は契約の情報と認証の材料を持つ | 標準 | `network-layers.md` 62 行 |
| S05 | どれも役割の名前で、1 台ずつの機械とは限らない | 実装 | 手順書 `docs/guide/ja/README.md` 224-225 行（1 つのイメージの役割を設定ファイルが決め、1 つの役割を何台にも広げられる）。`deploy/compose/scscf.yaml:4`（`roles: [scscf]`） |
| S05 | 役割の呼び名（「網の窓口」「担当への案内」など） | 模式 | 説明のための呼び名。`episodes/registration/topology.ts` の `role` |
| S06 | 登録で作るのは届け先の記録。公開の名前、連絡先、経路（Path）、期限 | 標準・実装 | Book `first-registration.md` 20 行、36 行。RFC 3327 5.3（レジストラは Path の並びを、その Contact に結び付けて保存する）。`internal/scscf/scscf.go:517-544`、`internal/scscf/store.go:95-110`（Registration に公開の名前、Contact、Path、期限を持つ） |
| S06 | 公開の名前（IMPU）は電話番号や SIP の URI | 標準 | Book `connect-then-register.md` 39 行、44 行（TS 23.228 V18.12.0 4.3.3.2） |
| S06 | 連絡先（Contact）は、今この端末に届くアドレス | 標準 | `connect-then-register.md` 41 行、45 行 |
| S06 | 期限が来て更新が無ければ、記録は消える | 標準・実装 | RFC 3261 10.2.2（登録は更新されなければ期限で消える）。`internal/scscf/scscf.go:1124-1150`（期限の過ぎた登録を消す） |
| S06 | 本人を確かめるときは、別の名前（IMPI）を使う | 標準 | `connect-then-register.md` 38 行、43 行（TS 23.228 V18.12.0 4.3.3.1） |
| S06 | 契約の情報は前から HSS にあり、登録は加入者を新しく作ることではない | 標準 | Book `first-registration.md` 10 行 |
| S07 | 最初の REGISTER は、公開の名前（To）、認証用の名前（Authorization の username）、連絡先（Contact）を持ち、答えは無い | 標準・実装・実測 | `internal/ue/ue.go:397-411`、`internal/ue/aka.go:216-218`。手順書 `volte.md` 140 行（TS 24.229 V20.1.0 5.1.1.2.2）。Book `first-registration.md` 30 行。最初の REGISTER の Authorization に algorithm が無いことは試験が確かめる |
| S07 | カードの「Expires: 希望する期限」 | 模式 | この UE は希望する期限を、Expires ヘッダではなく Contact の `expires` パラメータで送る（`internal/ue/ue.go:405`、手順書 `registration.md` 113 行の `expires=600000`）。RFC 3261 10.2.1.1 はどちらで示してもよいとする |
| S07 | 端末はまず P-CSCF へ送る | 標準・実装 | `internal/ue/ue.go:414-416`（UE の要求はすべて P-CSCF へ）。Book `first-registration.md` 30 行 |
| S07 | P-CSCF は自分を通る道（Path）を書き足し、ホーム網の入口の I-CSCF へ回す | 標準・実装 | `internal/pcscf/pcscf.go:908-919`（Path に自分の URI、Require に path）。手順書 `registration.md` 119-123 行（RFC 3263 の手順で I-CSCF を DNS で引く）、129-131 行（TS 24.229 V18.11.0 5.2.2.1、RFC 3327） |
| S07 | I-CSCF は HSS に、この利用者の担当を問い合わせる | 標準・実装 | `internal/icscf/icscf.go:159-165`（UAR）。手順書 `registration.md` 140 行（TS 24.229 V18.11.0 5.3.1.2、TS 29.228 V18.0.0 6.1.1） |
| S07 | 初めての登録なので担当はまだ無く、I-CSCF が条件に合う S-CSCF を選ぶ | 標準・実装 | `internal/hss/hss.go:913-914`（DIAMETER_FIRST_REGISTRATION と Server-Capabilities）、`internal/icscf/icscf.go:180-191`（Server-Name が無ければ能力から選ぶ）。手順書 `registration.md` 149 行（TS 29.229 V18.1.0 6.2.1.1、TS 29.228 V18.0.0 6.7） |
| S07 | 封筒の「担当は？」「必要な条件」 | 模式 | UAR と UAA を役割の言葉で書いた。画面に Diameter のコマンド名は出さない |
| S07 | S-CSCF は答えの無い REGISTER を受け取り、まず本人かどうかを確かめる | 標準・実装 | `internal/scscf/aka.go:27-35`（保護されていない REGISTER は MAR と 401 へ進む）。手順書 `volte.md` 142 行（`integrity-protected="no"` は IMS-AKA の最初の登録、TS 24.229 V20.1.0 5.4.1.1） |
| S08 | S-CSCF は HSS に認証の材料を求める | 標準・実装 | `internal/scscf/aka.go:145-168`（MAR）。手順書 `registration.md` 161 行（TS 24.229 V18.11.0 5.4.1.2.1、TS 29.228 V18.0.0 6.3） |
| S08 | HSS は利用者の鍵 K と、新しく作った乱数 RAND から計算する。問いに付ける番号 SQN も使う | 標準・実装 | `internal/hss/hss.go:1048-1072`（SQN_HE を進め、新しい RAND を作る）、`internal/aka/aka.go:65-76`。手順書 `volte.md` 143 行（TS 33.102 V19.1.0 6.3.2） |
| S08 | 出てくるのは RAND、AUTN、XRES、CK、IK の五つで、この一式を認証ベクトルと呼ぶ | 標準・実装 | Book `first-registration.md` 32 行（TS 33.203 V18.1.0 6.1.1）。`internal/aka/aka.go:69-75` |
| S08 | 計算の箱の「K・RAND・SQN から」 | 模式 | 五つの値を一つの計算の箱で描いた。MAC は K、RAND、SQN、AMF から（`internal/aka/aka.go:67`）、XRES、CK、IK は K と RAND から作る（同 68-73 行） |
| S08 | HSS が送るのは一式だけで、K は HSS の外へ出ない | 標準・実装 | `first-registration.md` 32 行、48 行（TS 33.203 V18.1.0 6.1.0）。`internal/hss/hss.go:997-1005`（MAA にはベクトルを入れる） |
| S08 | S-CSCF は XRES と鍵 CK・IK を手元に置いて待つ。RAND と AUTN は 401 で端末へ | 標準・実装 | `internal/scscf/aka.go:169-190`。Book `first-registration.md` 72-97 行、109 行。手順書 `volte.md` 144 行の最後の文 |
| S08 | S-CSCF の札「認証待ち」 | 模式 | 状態の呼び名。実装が保存するのは待っているチャレンジ（`internal/scscf/aka.go:187`） |
| S08 | HSS は担当の S-CSCF を書き留めるが、まだ登録済みではない | 標準・実装 | `internal/hss/hss.go:1017-1021`（MAR の処理の中で、登録の状態を変えずに名前と認証中の印を保存する。印は `hss.go:1211` で入る）。Book `first-registration.md` 32 行、110 行、114 行。手順書 `registration.md` 174 行。画面では MAA のあとに札が出るが、実装は MAA を返す前に書き留める |
| S09 | S-CSCF は受け取った値で問いを作り、401 で返す | 標準・実装 | `internal/scscf/aka.go:191-200`。手順書 `volte.md` 144 行（TS 24.229 V20.1.0 5.4.1.2.1A） |
| S09 | 401 は失敗ではなく「答えてください」という応答 | 標準 | Book `first-registration.md` 3 行。RFC 3310 3.2（サーバーは AKA の値を nonce に入れて問いを作る） |
| S09 | カードの `algorithm=AKAv2-SHA-256（AKAv1-MD5 も併記）` | 標準・実装・実測 | `internal/scscf/aka.go:115-136`、`:193-199`。手順書 `volte.md` 144 行（TS 33.203 V20.0.0 6.1.1）、Book `first-registration.md` 66 行（TS 33.203 V18.1.0 6.1.1）。この順は試験が確かめる |
| S09 | nonce は RAND と AUTN で、端末への問い | 標準・実装 | RFC 3310 3.2。`internal/aka/digest.go:11-16` |
| S09 | 同じ 401 に、P-CSCF あての鍵 CK と IK が入る | 標準・実装 | `internal/scscf/aka.go:196-197`。手順書 `volte.md` 144 行（TS 24.229 V20.1.0 5.4.1.2.1A）。Book `first-registration.md` 33 行 |
| S09 | 401 は来た道を戻る | 標準 | 手順書 `registration.md` 157 行（応答は Via の一覧を逆にたどる）、193 行（各ノードが自分の Via を外して戻す） |
| S09 | P-CSCF は CK と IK を取り出して手元に残し、端末に届く問いの材料は RAND と AUTN だけ | 標準・実装 | `internal/pcscf/secagree.go:809-841`。手順書 `volte.md` 145 行（TS 24.229 V20.1.0 5.2.2.2）。Book `first-registration.md` 33 行 |
| S09 | P-CSCF の札「鍵を保持」 | 模式 | 状態の呼び名。鍵は一時的なセキュリティアソシエーションと一緒に保存される（`internal/pcscf/secagree.go:840-841`） |
| S10 | SIM（USIM / ISIM）には、網（HSS）と共有する鍵 K がある | 標準・実装 | `internal/aka/usim.go:5-14`。手順書 `volte.md` 109-114 行（USIM と HSS が同じ K と OPc を持つ） |
| S10 | K は SIM の外へ出ず、どの信号にも載らない | 標準 | Book `first-registration.md` 48 行（TS 33.203 V18.1.0 6.1.0） |
| S10 | SIM は K、RAND、AUTN の中の番号 SQN から MAC を計算し、AUTN の MAC と一致すれば、K を知るホーム網が作った問いだと分かる | 標準・実装 | `internal/aka/usim.go:55-62`。手順書 `volte.md` 146 行（TS 33.102 V19.1.0 6.3.3）。RFC 3310 3.3。Book `first-registration.md` 34 行 |
| S10 | 「SQN（隠した番号）」と「MAC（網が付けた印）」 | 標準 | 手順書 `volte.md` 187 行（AUTN は SQN ⊕ AK、AMF、MAC-A を並べたもの）。`internal/aka/usim.go:57-58` |
| S10 | SQN も確かめ、前に使った問いの使い回しではないと分かる。SIM は受け入れた最後の番号 SQN_MS を持つ | 標準・実装 | `internal/aka/usim.go:11-13`、`:63-66`、`:71-79`。手順書 `volte.md` 146 行（TS 33.102 V19.1.0 6.3.3、C.2） |
| S10 | 確かめが通ると、SIM は RES と鍵 CK・IK を作る | 標準・実装 | `internal/aka/usim.go:66-68`。Book `first-registration.md` 34 行 |
| S10 | 計算の箱の「K・RAND・SQN から」が、RES、CK、IK を作る場面でも出ている | 模式 | RES、CK、IK は K と RAND から作る（`internal/aka/usim.go:67-68`）。箱は MAC の計算と一つにまとめて描いた |
| S10 | CK と IK は P-CSCF が受け取った鍵と同じ値で、送らなくても両端で同じ鍵がそろう | 標準・実装・実測 | HSS と SIM は同じ関数で K と RAND から作る（`internal/aka/aka.go:72-73`、`internal/aka/usim.go:68`）。`TestRegistrationWithIMSAKA`（`internal/scscf/aka_test.go:117-119`。401 の ik と ck が USIM の導く値に等しい）。手順書 `volte.md` 188 行 |
| S10 | 端末は RES と鍵から SIP で送る答え（response）を計算する。方式は AKAv2-SHA-256 | 標準・実装・実測 | `internal/ue/aka.go:102-110`、`:423-429`、`internal/aka/digest.go:68-82`。RFC 4169 2.1（パスワードは RES、IK、CK を鍵にした PRF の base64）。試験が algorithm と 64 桁の response を確かめる |
| S10 | 送るのは RES そのものではなく、RES と鍵から計算した答えだけ | 標準 | Book `first-registration.md` 50 行。RFC 4169 2.1 |
| S10 | K、RES、CK、IK は端末に残る | 標準・実装 | `internal/ue/aka.go:259-272`（CK と IK は一時的なアソシエーションに、RES から作ったパスワードは答えの記録に残り、REGISTER には response だけが入る）。Book `first-registration.md` 48 行 |
| S10 | 答えを 2 回目の REGISTER に入れる | 標準・実装 | `internal/ue/aka.go:270-276` |
| S10 | 同じ鍵を持つ端末と窓口のあいだは、この鍵で保護できる（標準では IPsec） | 標準 | Book `first-registration.md` 34 行（CK と IK で P-CSCF とのあいだの SIP を保護するアソシエーションを準備する）。手順書 `volte.md` 210 行（TS 33.203 V20.0.0 7.1。ESP の鍵は IK と CK から導く）。同 212 行は、IPsec を使わない形として TLS の上の AKAv2-SHA-256 を挙げる（TS 24.229 V20.1.0 4.2B.1） |
| S10 | 保護するのは端末と窓口のあいだで、通話の声の暗号化とは別 | 標準 | `first-registration.md` 34 行（保護するのは SIP）。手順書 `volte.md` 237 行（ESP に置き換わるのは UE と P-CSCF のあいだの SIP）。Book `network-layers.md` 64 行（音声は CSCF を経由しない） |
| S10、S11 | 端末と窓口のあいだの錠の印 | 模式 | 標準の保護を描いた。この実装の既定の構成は、アソシエーションを取り決めるが ESP をかけない（手順書 `volte.md` 210-212 行、Book `first-registration.md` 137 行）ので、画面は既定の構成のキャプチャではない |
| S11 | 答えを入れた REGISTER が、保護された区間を通って窓口へ | 標準・実装 | `internal/ue/aka.go:259-276`（一時的なアソシエーションを作ってから送る）。手順書 `volte.md` 147 行（TS 33.203 V20.0.0 7.1） |
| S11 | 窓口は「保護された区間から届いた」と書き添えて、ホーム網へ回す | 実装 | `internal/pcscf/secagree.go:717-721`（`integrity-protected="yes"`）。手順書 `volte.md` 148 行 |
| S11 | I-CSCF がもう一度 HSS に聞くと、書き留めてあった担当の名前が返る | 標準・実装 | `internal/hss/hss.go:908-911`、`internal/icscf/icscf.go:180`。手順書 `registration.md` 208-210 行（TS 29.228 V18.0.0 6.1.1.1）。Book `registration-two-registers.md` 98 行 |
| S11 | 答えは、問いを出した同じ S-CSCF に届く | 標準 | Book `first-registration.md` 35 行、116 行（担当を覚えているのは I-CSCF ではなく HSS） |
| S12 | S-CSCF は手元の XRES と鍵から、端末と同じ方法で期待する答えを計算し、届いた答えと比べる | 標準・実装 | `internal/scscf/scscf.go:476-479`、`internal/scscf/store.go:83-93`（AKAv2-SHA-256 では XRES、IK、CK からパスワードを作る）。RFC 4169 2.1（サーバーは RES の代わりに XRES を使う）。手順書 `volte.md` 149 行（TS 24.229 V20.1.0 5.4.1.2.2） |
| S12 | 一致すれば、鍵 K を持つ SIM からの答えだと分かる | 標準 | Book `first-registration.md` 36 行、46 行 |
| S12 | 答えのほかに、同じ呼び出し（Call-ID）、出した問い（nonce）への答え、401 で示した方式かを確かめる | 標準・実装 | `internal/scscf/scscf.go:468-484`（Call-ID とレルムが違えば誤り、示していない algorithm も誤り、nonce が違えば新しい問いを出す）。手順書 `volte.md` 149 行（示していない algorithm の response は 403、TS 24.229 V20.1.0 5.4.1.2.2、5.4.1.2.3A）。Book `first-registration.md` 99 行 |
| S12 | S-CSCF は HSS に登録を伝え、この利用者のサービスの情報を受け取る | 標準・実装 | `internal/scscf/scscf.go:507-516`、`:528-538`、`internal/hss/hss.go:1132-1137`。手順書 `registration.md` 222 行（SAR と User-Data、TS 29.228 V18.0.0 Annex E）。Book `first-registration.md` 36 行 |
| S12 | 届け先の記録（公開の名前、連絡先、経路、期限）を保存する | 標準・実装 | `internal/scscf/scscf.go:517-563` |
| S12 | S-CSCF の札が「認証待ち」から「登録済み」に変わる | 模式 | 状態の呼び名。実装はチャレンジを消し（`internal/scscf/aka.go:73`）、登録を保存する（`internal/scscf/scscf.go:557`） |
| S12 | HSS の札「登録済み：この S-CSCF」 | 標準・実装 | `internal/hss/hss.go:1133-1134`。Book `first-registration.md` 110 行 |
| S13 | 200 OK は、Contact と期限、Service-Route、P-Associated-URI（使える公開の名前）、Authentication-Info を返す | 標準・実装 | `internal/scscf/scscf.go:572-595`。手順書 `registration.md` 228-234 行（TS 24.229 V18.11.0 5.4.1.2.2F）。RFC 3261 10.3 手順 8（現在の登録先を `expires` 付きで返す） |
| S13 | 200 OK も来た道を戻る | 標準 | 手順書 `registration.md` 157 行。`volte.md` 133-135 行（S-CSCF、I-CSCF、P-CSCF、UE の順） |
| S13 | 端末は rspauth を確かめる。網も正しい答えを知っていた、という印 | 標準・実装・実測 | `internal/scscf/scscf.go:587-593`、`internal/ue/ue.go:343-345`、`:471-507`。RFC 3310 3.5（サーバーは XRES をパスワードにして response-auth を作る）、RFC 4169 2.1。`TestRegistrationWithIMSAKA`（`aka_test.go:126-130`） |
| S13 | 端末は期限、発信に使う経路（Service-Route）、使える公開の名前を覚える | 標準・実装 | `internal/ue/ue.go:346-358`、`:509-523`。Book `first-registration.md` 37 行、107 行 |
| S13 | Path は網からこの端末へ届ける道で、S-CSCF が覚える | 標準・実装 | RFC 3327 5.3、5.4（ホームのプロキシは保存した Path を Route に入れて Contact へ送る）。Book `registration-routes.md` 15 行、`first-registration.md` 122 行。`internal/scscf/scscf.go:522` |
| S13 | Service-Route は端末からサービスへ向かう道で、端末が覚える | 標準・実装 | RFC 3608 6.1（UA は Service-Route を保存し、発信する最初の要求の Route に使う）。Book `registration-routes.md` 16 行（UE が保存し、P-CSCF も同じ 200 OK から記録する）、`first-registration.md` 123 行。`internal/ue/ue.go:510` |
| S14 | この例のやり取りの並び（REGISTER、担当の問い合わせ、認証の材料、401、答えの REGISTER、担当の問い合わせ、登録の通知、200 OK） | 標準・実装 | 手順書 `volte.md` 118-135 行（キャプチャの記録）。Book `first-registration.md` 26 行の図 |
| S14 | この例では、端末が送る REGISTER は 2 回、認証の問い（401）は 1 回 | 実装・実測 | `internal/ue/aka.go:225-280`（最初の REGISTER に 401 が返れば、答えを入れた REGISTER を送り直す）。手順書 `volte.md` 118-135 行（キャプチャの記録）。`TestIMSAKAAnswersWithAKAv2`（`internal/ue/aka_ims_test.go:375-403`）は、保護されていないポートを REGISTER と 401 がこの順に通り、答えの REGISTER が保護ポートを通って登録が済むことを確かめる |
| S14 | 再同期が要る場合などはやり取りが増え、いつも 2 回とは限らない | 標準・実装 | Book `first-registration.md` 14 行。`internal/scscf/aka.go:41-44`、`:203-214`（auts の付いた REGISTER には新しいベクトルで問い直す） |
| S14 | 行の名前（「担当は？」「認証の材料を」「登録しました」など） | 模式 | UAR、MAR、SAR とその応答を役割の言葉で書いた |
| S15 | 登録が済んでも通話は始まっていない。電話をかけるときは INVITE で相手を呼び出し、そのあと声が流れる | 標準 | Book `first-registration.md` 22 行、139 行 |
| S15 | 期限はこの例で 3600 秒で、網が決めた | 実装 | `deploy/compose/scscf.yaml:10-16`、`internal/scscf/scscf.go:337`（求めた期限と上限の短い方）、`internal/ue/ue.go:86-87`（UE は 600000 秒を求める）。RFC 3261 10.3 手順 7（レジストラは求めより短い期限を選べる）。Book `registration.md` 44 行 |
| S15 | 期限が来る前に、端末はもう一度 REGISTER を送って更新する | 標準・実装 | RFC 3261 10.2.4。`internal/ims/refresh.go:5-15`、`internal/ue/phone.go:279`。Book `registration-lifecycle.md` 252 行（TS 24.229 5.1.1.4.1。3600 秒の登録なら期限の 600 秒前。版は同じ章の 22 行が示す V18.11.0） |
| S15 | 残り秒数の時計 | 模式 | 画面に「時間を早送りして表示」と書いた。時計は残り約 540 秒で更新を描くが、実装は期限の 600 秒前に送る（`internal/ims/refresh.go:11-12`） |
| S15 | 更新のたびに 401 が来るとは限らない。この例の実装は、保護された区間からの更新に新しい問いを出さない | 標準・実装・実測 | Book `first-registration.md` 131 行（TS 24.229 V18.11.0 5.4.1.2.2 の手順 1 は、保護された REGISTER を認証し直すかを S-CSCF に任せる）。`internal/scscf/aka.go:81-113`。`TestRegistrationWithIMSAKA`（`aka_test.go:132-136`） |
| S15 | 更新は保護された区間を通る | 標準・実装 | 手順書 `volte.md` 153 行（TS 24.229 V20.1.0 5.1.1.4.2）。`internal/ue/aka.go:215-225` |
| S15 | 更新しなければ届け先の記録は消え、この端末へ電話を届けられなくなる | 標準・実装 | RFC 3261 10.2.2。`internal/scscf/scscf.go:1124-1150`。Book `registration-lifecycle.md` 385 行、412 行、`first-registration.md` 129 行 |
| S16 | 端末: 前は IP 接続と窓口の場所だけ、後は期限、Service-Route、保護された区間 | 標準・実装 | Book `first-registration.md` 107 行。前の欄は USIM の長期鍵を書いていない |
| S16 | 網の窓口: 前はこの端末を知らない、後は鍵 CK・IK と、この端末への経路 | 標準・模式 | Book `first-registration.md` 108 行（登録の前は何も無く、後は端末の IP アドレスと公開の名前の対応、Service-Route、確立したアソシエーション。401 のあとから CK と IK を持つ） |
| S16 | 登録の担当: 前は記録なし、後は届け先の記録 | 標準・実装 | Book `first-registration.md` 109 行 |
| S16 | 加入者情報: 前は契約の情報、後は担当の S-CSCF と登録済みの状態 | 標準・実装 | Book `first-registration.md` 110 行 |
| S16 | 四つの役割にそれぞれ新しい状態ができた（I-CSCF は持たない） | 標準 | Book `first-registration.md` 116 行 |
| S16 | 登録とは、この利用者に、この端末へ、この経路で、この期限まで届けられる状態を作ること。電話をかける手順はこの準備の上で動く | 標準 | Book `first-registration.md` 20 行、22 行 |
| S17 | 根拠として TS 24.229 V18.11.0、TS 33.203 V18.1.0 を挙げる | 標準 | Book の入門の章が使う版（`docs/book/ja/preface.md` 66 行）。この表では、端末と窓口のあいだの保護と IMS-AKA の手順の一部を、手順書 `volte.md` が示す TS 24.229 V20.1.0、TS 33.203 V20.0.0 の条項で引いた |
| S17 | 根拠として RFC 3310、RFC 4169、RFC 3327、RFC 3608、RFC 3261 を挙げる | 標準 | 上の「参照した標準の所在」の節 |
| S17 | 実装例はコミット `f8414c13` の S-CSCF、UE、HSS、P-CSCF、AKA の実装と試験 | 実装 | 表が引くファイルは `f8414c13` と `776de664` で同じ（上の「確かめたこと」） |
| S17 | 実装例のラボは、既定では端末と窓口のあいだの IPsec を省いている（キャプチャを読みやすくするため） | 実装 | 手順書 `volte.md` 210-212 行、Book `first-registration.md` 137 行 |
| S17 | 画面の値と名前は説明のための例で、3600 秒はこの例のラボの設定 | 模式・実装 | `deploy/compose/scscf.yaml:16` |
| S17 | フォントは BIZ UDPゴシックと BIZ UDゴシック（SIL Open Font License 1.1） | 実装（素材） | `video/src/fonts.ts:1-3`（fontsource の版だけを読み込む）。`video/package.json` の `@fontsource/biz-udpgothic` と `@fontsource/biz-udgothic`（5.3.0）。どちらのパッケージの LICENSE も SIL Open Font License 1.1 |
| S17 | 音楽と効果音は、この動画のためにプログラムで合成した | 実装（素材） | `video/audio/make_audio.py:1` |
| P3 | 期限が近づくと、端末は更新の REGISTER を保護された区間で送る | 標準・実装 | S15 の更新の行と同じ |
| P3 | I-CSCF が HSS に聞くと、担当の S-CSCF の名前が返る | 標準・実装 | `internal/hss/hss.go:898-902`（登録済みなら DIAMETER_SUBSEQUENT_REGISTRATION と Server-Name）。手順書 `registration.md` 210 行 |
| P3 | S-CSCF は、保護された区間から届いたことと、登録済みの連絡先かを確かめる | 実装 | `internal/scscf/scscf.go:336-337`、`internal/scscf/aka.go:50-52`、`:85-110`（登録が無ければ 500、Contact が違えば 403） |
| P3 | この実装は新しい問い（401）を出さない。網の判断で改めて認証することもある | 標準・実装・実測 | S15 の同じ行と同じ |
| P3 | HSS に更新を伝え、期限を延ばす | 標準・実装・実測 | `internal/scscf/scscf.go:507-521`（登録済みなら RE_REGISTRATION の SAR）。`TestRegistrationWithIMSAKA`（`aka_test.go:140-143`）。Book `registration-lifecycle.md` 259 行 |
| P3 | 200 OK が新しい期限（expires=3600）を端末に伝える | 標準・実装 | `internal/scscf/scscf.go:584-586`。RFC 3261 10.3 手順 8 |
| P3 | 期限の札が残り 240 秒前後から始まり、更新で 3600 秒に戻る | 模式 | 実装は期限の 600 秒前に更新を送る（`internal/ims/refresh.go:11-12`） |
| P3 | 更新は期限が来る前に繰り返し、更新が止まれば記録は期限で消える | 標準・実装 | S15 の最後の行と同じ |

## 画面に出した値と名前

- 電話番号、IMSI、鍵の値は画面に出していない。「この利用者」「この端末」は名前の例。
- 3600 秒は、この例のラボの S-CSCF が決めた上限で、網によって違う。
- 役割名（「網の窓口」など）は説明のための呼び名で、INVITE の回と同じにした。
- Diameter のコマンド名（UAR、MAR、SAR）は画面に出さず、封筒には「担当は？」「認証の材料を」「登録しました」と役割の言葉を書いた。
- 「認証待ち」「鍵を保持」「登録済み」の札は、ノードが持つ状態の呼び名。
- 錠の印の付いた値は、その場に残り、送られない値。端末と窓口のあいだの錠の印は、標準の保護を表す。
