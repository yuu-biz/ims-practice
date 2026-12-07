# SMS over IP、iFC、IP-SM-GW、Sh の調査

この文書は、SMS over IP と、それに関わる iFC、IP-SM-GW、Sh について、仕様が定めることと、この実装の作りを調べた記録です。決めた設計は [docs/design/sms.md](../design/sms.md) にあります。仕様の本文は写さず、要点を言い換えて書きます。条項を引くときは版も書きます。

## 読んだ資料

| 仕様 | 版 |
| --- | --- |
| TS 23.204（SMS over IP、Stage 2） | V19.1.0 |
| TS 24.341（SMS over IP、Stage 3） | V19.0.0 |
| TS 24.011（RP 層） | V20.0.0 |
| TS 23.040（TP 層） | V20.0.0 |
| TS 23.038（文字の符号化） | V20.0.0 |
| TS 29.228（iFC の XML、Sh のデータ） | V20.0.0 |
| TS 24.229 | V20.1.0 |
| TS 23.218 | V19.0.0 |
| TS 29.328、TS 29.329（Sh） | V20.0.0、V19.1.0 |
| TS 29.338（SGd、S6c） | V19.3.0 |
| TS 29.002（MAP。7.6.8、12.4、ReadyForSM-Arg の ASN.1 だけ） | V19.1.0 |
| TS 29.272（S6a と S6d。NOR と Alert-Reason だけ） | V19.6.0 |
| TS 29.311（サービス層の相互接続） | V19.0.0 |
| RFC 6733（Diameter の基本。1.3.4、2.4、2.7、2.8、5.5.4、6.1、6.2、6.3、7.1.3、11.2.1 だけ） | － |
| GSMA IR.92 | v24.0 |
| TS 23.003（番号と名前。13.2、19.2 だけ） | V20.1.0 |
| GSMA IR.88 EPS Roaming Guidelines（3.1.2、3.1.3 だけ） | v28.0 |
| GSMA NG.111 SMS Evolution（2.4、7 章、Annex D、Annex G だけ） | v4.0 |

Wireshark はソース（master、release-4.2、release-3.6）を読みました。実行はしていません。

## MO の流れ（UE-A が送る）

根拠は TS 24.341 5.3.1.2、5.3.3.4.1、B.5 と、TS 23.204 6.3 です。

1. UE-A が MESSAGE を送ります。Request-URI と To は SC の PSI、From は送信者の IMPU、Content-Type は `application/vnd.3gpp.sms` です。本文は RP-DATA（MS→N）で、中に SMS-SUBMIT が入ります。UE は Call-ID を覚えておきます。
2. S-CSCF は発信側の iFC が一致するので、Route を「AS の URI、ODI 付きの自分の URI」にして IP-SM-GW へ送ります（TS 24.229 5.4.3.2 step 5）。このとき tel URI の P-Asserted-Identity を追加します（step 9a）。
3. IP-SM-GW は終端の UA として 202 を返します（TS 24.229 5.7.2）。要求を S-CSCF に戻しません。
4. IP-SM-GW は TPDU を SC に渡します。送信者の E.164 番号は tel URI の P-Asserted-Identity から取ります。
5. SC が受け付けると、IP-SM-GW は新しい MESSAGE で submit report を UE-A に送ります（TS 24.341 5.3.3.4.3）。`Accept-Contact: *;+g.3gpp.smsip;require;explicit`、`Request-Disposition: fork`、元の Call-ID を入れた `In-Reply-To` を付け、本文は RP-ACK か RP-ERROR です。UE-A は 200 を返します。

## MT の流れ（UE-B が受ける）

根拠は TS 24.341 5.3.3.4.2、5.3.2.4、B.6 と、TS 23.204 6.4、6.5 です。

1. IP-SM-GW は MESSAGE を UE-B の IMPU 宛てに送ります。同じ Accept-Contact と `Request-Disposition: no-fork` を付け、本文は RP-DATA（N→MS）で、中に SMS-DELIVER が入ります。
2. S-CSCF は RFC 3841 の caller preferences で連絡先を選びます（TS 24.229 5.4.3.3 step 9）。
3. UE-B は 200 を返します。これはまだ delivery report ではありません。
4. UE-B は新しい MESSAGE で delivery report を IP-SM-GW に送ります。宛先は受けた MESSAGE の P-Asserted-Identity から取り、`In-Reply-To` に受けた Call-ID を入れます。本文は RP-ACK（SMS-DELIVER-REPORT）か RP-ERROR です。
5. UE-B の S-CSCF はこの MESSAGE を iFC で IP-SM-GW に送ります。delivery report は SM を送ったのと同じ IP-SM-GW に届く必要があります（TS 23.204 6.5 step 3）。
6. TP-SRR が立っていれば、SC は SMS-STATUS-REPORT を作り、IP-SM-GW が RP-DATA（N→MS）で UE-A に送ります（TS 24.341 5.3.3.4.4）。

## 登録

根拠は TS 23.204 6.1、TS 24.341 5.3.3.2、B.3 です。

- UE は Contact に `+g.3gpp.smsip` を付けます（TS 24.341 5.3.2.2）。IR.92 でも必須です。
- REGISTER に一致する iFC で、S-CSCF は IP-SM-GW へ第三者 REGISTER を送ります（TS 24.229 5.4.1.7）。iFC の ServiceInfo に入れた MSISDN が、本文の `application/3gpp-ims+xml` で届きます（5.4.1.7A）。
- IP-SM-GW は 200 を返し、reg イベントを購読し、HSS に「この MSISDN は IP-SM-GW 経由で受けられる」と登録します。Diameter では Sh の PUR を使います。

## IP-SM-GW と SC

- IP-SM-GW は E、Gd、Gdd、SGd で SMS-IWMSC や SMS-GMSC につなぎます（TS 23.204 5.2.4）。Diameter では SGd（TS 29.338 6.2）の OFR と TFR、経路の問い合わせは S6c の SRR です。
- TS 24.341 B.5 は、例の中で IP-SM-GW が SC に直接届くと仮定しています。これを根拠に、SC を IP-SM-GW の中のスタブにできます。その場合は、SGd、S6c、SRI-for-SM、CS と PS の振り分け、蓄積と再送を省いたことを `SIMPLIFIED:` に書きます。

## 本文の RP 層と TP 層

- RP 層（TS 24.011 V20.0.0）
  - 1 オクテット目の下位 3 ビットが MTI です（8.2.2）。0 と 1 が RP-DATA（MS→N と N→MS）、2 と 3 が RP-ACK、4 と 5 が RP-ERROR、6 が RP-SMMA です。
  - 次が Message Reference です（8.2.3）。RP-ACK と RP-ERROR を元の要求に対応づけます。
  - RP-DATA は MTI、MR、RP-OA、RP-DA、RP-User-Data の順です。MS→N では RP-OA が空で RP-DA が SC のアドレス、N→MS ではその逆です。アドレスの長さはオクテット数です（8.2.5.1、8.2.5.2）。
  - RP-ERROR は RP-Cause が必須です（8.2.5.4）。
- TP 層（TS 23.040 V20.0.0）
  - SMS-SUBMIT（9.2.2.2）、SMS-DELIVER（9.2.2.1）、SMS-SUBMIT-REPORT（9.2.2.2a）、SMS-DELIVER-REPORT（9.2.2.1a）、SMS-STATUS-REPORT（9.2.2.3）。
  - TP のアドレスの長さは「意味のある半オクテットの数」です（9.1.2.5）。RP のアドレスと数え方が違うので、取り違えやすいところです。
  - TP-UDL は 7 ビットなら septet の数、UCS2 ならオクテットの数です（9.2.3.16）。
- 符号化（TS 23.038 V20.0.0）
  - DCS の 0x00 が GSM 7 ビットの既定アルファベット、0x08 が UCS2 です（4 章）。7 ビットの詰め方は 6.1.2.1.1、文字表は 6.2.1 です。
- テキストの SMS に最小限要るもの。RP-DATA、SUBMIT、DELIVER、RP-ACK です。SUBMIT-REPORT と DELIVER-REPORT は、学習のために付けます。連結 SMS（UDH）と有効期間は後回しにできます。

## iFC と S-CSCF

- iFC の XML は TS 29.228 の Annex B.2.2、B.2.3（説明）、Annex C（例）、Annex E（スキーマ）、Annex F（照合の規則）にあります。
  - `InitialFilterCriteria` は `Priority`、`TriggerPoint`（`ConditionTypeCNF` と `SPT`）、`ApplicationServer`（`ServerName`、`DefaultHandling`、`ServiceInfo`）を持ちます。
  - SPT は `RequestURI`、`Method`、`SIPHeader`、`SessionCase`、`SessionDescription` のどれか 1 つを持ちます。SessionCase の 0 は ORIGINATING_REGISTERED、1 は TERMINATING_REGISTERED です。
- SMS で使う iFC
  - MO 用。`Method=MESSAGE` かつ Content-Type が `application/vnd.3gpp.sms` かつ `SessionCase=0`。
  - 第三者 REGISTER 用。`Method=REGISTER`。ServiceInfo に MSISDN を入れます。
  - 着信側（SessionCase=1）の MESSAGE を拾う iFC は入れません。IP-SM-GW が出した MT の MESSAGE が IP-SM-GW に戻り、ループするためです（TS 23.218 5.2.3 NOTE 5）。ほかの網から届く短メッセージのためには、IP-SM-GW 自身の MESSAGE を否定の条件で除いた着信側の iFC を入れます（[docs/design/sms.md](../design/sms.md)）。
- S-CSCF の手順（TS 24.229 V20.1.0）
  - 発信側は 5.4.3.2、着信側は 5.4.3.3 です。Route の先頭に自分の ODI が無ければ iFC の一覧を作り、ODI があればその続きから評価します。
  - AS が応答しないときは DefaultHandling に従います。
  - ODI（5.4.3.4）から処理を続けるために、S-CSCF は served user、発信か着信か、iFC の一覧と次の位置、着信側なら保存した Request-URI、icid を覚えておく必要があります。今の `session()` は Route の user part の `orig` で発信と着信を分けているので、ODI にもこれを持たせる必要があります。
  - AS が自分で出す要求（TS 24.229 5.7.3）は、Request-URI を served user、P-Asserted-Identity を AS の URI にし、登録先の S-CSCF か網の入口（I-CSCF）へ送ります。

## Sh（TS 29.328 V20.0.0、TS 29.329 V19.1.0）

- Application-ID は 16777217 です。コマンドは UDR/UDA 306、PUR/PUA 307、SNR/SNA 308、PNR/PNA 309 です。
- IP-SM-GW の登録は PUR に Data-Reference 24（SMSRegistrationInfo）を入れて送ります（TS 29.328 6.1.2）。
- UDR では MSISDN（17）、IMSPublicIdentity（10、MSISDN から IMPU を引ける）、S-CSCFName（12）を引けます。

## Wireshark

- `packet-gsm_a_rp.c` が `application/vnd.3gpp.sms` を media_type の表に登録しています。SIP の本文は RP の dissector に渡り、その中の TPDU は `gsm_sms` に渡ります。設定は要らない見込みです。
- フィルタの例。`gsm_a.rp.msg_type`、`gsm_sms.tp-mti`、`gsm_sms.tp-da`、`gsm_sms.sms_text`。
- 実際にデコードできるかは、SMS の e2e（`scripts/e2e-sms.sh`）で確かめます。

## IR.92 v24.0 の SMS の必須の要件（6 章）

- UE は SMS over IP の送信と受信の役割を持ちます。status report、delivery report、memory available の通知（RP-SMMA）は、UE と網の両方に必須です。
- 網は IP-SM-GW の役割を持ちます。経路の問い合わせ（TS 24.341 5.3.3.3）と、transport layer interworking（5.3.3.4）が必須です。

## 今のコードとの差

この節は、SMS の実装を始める前のコードとの差を記録したものです。ここに挙げた差は、どれも埋めました。

- `internal/cx/userdata.go` のユーザプロファイルに iFC がありません。S-CSCF はプロファイルを保存していません。
- `sip` に MESSAGE がありません（RFC 3428）。
- S-CSCF は Contact のパラメータを捨てているので、RFC 3841 の照合と、reg イベントの `<unknown-param>` ができません。tel URI の P-Asserted-Identity も追加していません。
- reg イベントの購読は本人と Path にしか許していません。TS 24.229 5.4.2.1.1 は、iFC に載っている AS にも許しています。

## 設計の選択

決めた設計は [docs/design/sms.md](../design/sms.md) にあります。ここには、選んだものと、検討したほかの案を並べます。

| 決めること | 選んだもの | ほかの案 |
| --- | --- | --- |
| IP-SM-GW の置き場所 | `cmd/ims` の新しい役割 `ipsmgw`（役割は設定で切り替える）。複数台で動かせる | なし |
| SC | `ipsmgw` の中の別パッケージのスタブ（TS 24.341 B.5 の仮定）。SGd と S6c は `SIMPLIFIED:` | 役割 `smsc` を別に作り、SGd と S6c を実装する（SMS over NAS で扱う） |
| MT の送り先 | I-CSCF（網の入口）へ送り、LIR で S-CSCF を探す。今の着信の流れをそのまま使える | 第三者 REGISTER で知った S-CSCF へ直接送る。Sh の S-CSCFName で引く |
| 受信者の決め方 | SC スタブが TP-DA の MSISDN から Sh UDR で IMPU を引く。SRI-for-SM の代わりであることを `SIMPLIFIED:` に書く | なし |
| iFC の範囲 | Priority、CNF と DNF、ConditionNegated、SPT の Method、SIPHeader、SessionCase（0 と 1）、RequestURI、DefaultHandling、ServiceInfo、第三者 REGISTER | SessionDescription、RegistrationType、未登録の場合などは後回しにして `SIMPLIFIED:` |
| ODI の状態（各役割を複数台で動かせるようにするため） | ランダムな ID にし、状態を S-CSCF の Store に期限付きで置く | 状態をトークンに埋め込み、HMAC で守る |
| IP-SM-GW の状態 | すべて Store の境界の向こうに置き、どの台が delivery report を受けても処理できるようにする | なし |

SC のスタブは、HSS とアクセス網のスタブと同じく、差し替えられる境界に含めます。

## 実装で決めたこと（IP-SM-GW と SC）

IP-SM-GW と SC のスタブを作るときに、仕様の読み方を次のように決めました。

- 登録。IP-SM-GW は第三者 REGISTER に 200 を返し、service-info の MSISDN を覚えて、reg イベントを購読します（TS 24.341 5.3.3.2、TS 24.229 5.7.1.1）。HSS に PUR を送るのは、`+g.3gpp.smsip` を付けた連絡先があるかどうかが NOTIFY で変わったときです。第三者 REGISTER では HSS を更新しません。購読の状態は Store に置くので、NOTIFY はどの台が受けても処理できます。購読の期間は、登録の期間に RFC 3680 4.4 の 161 秒を足した長さにします。再登録の第三者 REGISTER が届くたびにダイアログの中で購読を更新するので、購読のためのタイマーは要りません。登録が終わると、S-CSCF が NOTIFY で購読を終わらせます。PUR の User-Identity は service-info の MSISDN で、MSISDN が無いときだけ To のパブリックユーザ識別子にします。
- 送り先。IP-SM-GW が出す MESSAGE は Route を付けず、ホームドメインを DNS で引いて見つけた I-CSCF へ送ります。submit report は MO の MESSAGE の 1 つ目の P-Asserted-Identity へ送り、SMS-DELIVER と status report は SC が Sh で引いた tel URI へ送ります（TS 23.204 6.4 step 6）。
- 状態。配達の途中の状態（MESSAGE の Call-ID をキーにした配達と、RP-MR の数）は IP-SM-GW の Store に置き、status report に要る値は SC の Store に置きます。delivery report を受けた台が配達を Store から取り出して終わらせるので、MESSAGE を送った台と別の台でも処理できます。delivery report を待つタイマー（TR1N、64 秒）だけは、送った台のプロセスの中で動きます。

誤りのときに返す値は次の表のとおりです。

| 場合 | 決める部品 | 返す値 | 根拠 |
| --- | --- | --- | --- |
| RP-DATA か RP-SMMA を読めない | IP-SM-GW | RP-ERROR（RP-Cause 96） | TS 24.341 5.3.3.4.1、TS 24.011 9.3.4 |
| RP-MTI が予約の値 | IP-SM-GW | RP-ERROR（RP-Cause 97） | TS 24.011 9.3.3 |
| UE から N→MS の RP-DATA が来た | IP-SM-GW | RP-ERROR（RP-Cause 98） | TS 24.011 9.3.3 |
| RP-DA の番号計画が E.164 でない | IP-SM-GW | RP-ERROR（RP-Cause 96） | TS 23.040 9.1.2.5 |
| RP-DA が設定した SC の番号と違う | IP-SM-GW | RP-ERROR（RP-Cause 21） | TS 24.011 に決まりがないので、このプロジェクトで決めた |
| SMS-SUBMIT を読めない | IP-SM-GW | RP-ERROR（RP-Cause 96） | TS 24.011 Table 8.4 part 1 |
| P-Asserted-Identity に tel URI がない | IP-SM-GW | RP-ERROR（RP-Cause 50） | MSISDN のない利用者として扱う |
| TP-DA の番号を持つ利用者がいない、または TP-DA が国際番号でない | SC | RP-ERROR（RP-Cause 1、TP-FCS C3） | TS 24.011 E-2、TS 23.040 9.1.2.5、9.2.3.22 |
| Sh の UDR に答えがない | SC | RP-ERROR（RP-Cause 41、TP-FCS C2） | TS 24.011 E-2、TS 23.040 9.2.3.22 |
| MT の MESSAGE が失敗した | IP-SM-GW | 応答コードを MAP の user error に変える。480 は Absent Subscriber SM、404 と 604 は Unidentified subscriber、486、600、603 は Subscriber busy for MT SMS、401 と 407 は Illegal Subscriber、ほかのコードと応答がないときは System Failure | TS 24.341 5.3.3.4.2、TS 29.311 Table 6.1.4.4.1.1 |
| UE が RP-ERROR を返した | IP-SM-GW | RP-Cause 22 は memory capacity exceeded、ほかは protocol error | TS 24.011 Table 8.4 part 2 |
| delivery report が来ない | IP-SM-GW | System Failure | このプロジェクトで決めた |
| 配達に失敗したときの status report | SC | 不在、話中、System Failure、メモリ不足は TP-ST 0x62、ほかは 0x43 | TS 23.040 9.2.3.15。スタブは再送しないので、どちらも SC がもう送らないことを示す値 |

実装のときに、TS 29.311 V19.0.0、RFC 3428 の 7 章、RFC 3841 の 9.1 と 9.2、RFC 3261 の 8.2.3 と 20.21 も読みました。

## UE がまた受け取れることを、IP-SM-GW が HSS に知らせる経路

IP-SM-GW は、UE がまたショートメッセージを受け取れるようになったことを HSS に知らせます。知らせは 2 つです。UE にまた届くようになったこと（UE が要求を送った、登録し直した）と、UE のメモリに空きができたこと（RP-SMMA）です。HSS はこれを受けて、MWD にある SC に ALR を送ります。実際の網がこの 2 つをどのインタフェースのどの手順で運ぶかを、次のとおり調べました。

| 仕様と条項 | 書いてあること |
| --- | --- |
| TS 23.204 V19.1.0 5.2.3 | IP-SM-GW と HLR/HSS のあいだのインタフェースの用途に、メモリ不足が解けたことを HLR/HSS に知らせることを挙げます。置けるインタフェースは Sh と、J か S6c のどちらかです。どの用途をどのインタフェースで運ぶかは書いていません。 |
| TS 23.204 V19.1.0 6.5b | IP-SM-GW は、UE に SMS over IP で届くと分かったら、自分の UNRI を落として HLR/HSS に知らせます。step 2a は IMS への登録で、HLR/HSS の UNRI は TS 23.040 のとおりに更新されます。step 2d では、IP-SM-GW が Ready for SM を HLR/HSS に送ります。 |
| TS 23.204 V19.1.0 6.6 step 3 | IP-SM-GW は、UE のメモリに空きができたことを HLR/HSS に知らせます。メッセージの名前は書いていません。 |
| TS 23.040 V20.0.0 3.2.6 の 2c と 2f | HLR/HSS が 2 つの知らせを受けたときの動きです。2c は IMS への登録か、UE がまた使えるようになったことで、UNRI を落として SC に知らせます。2f はメモリの空きで、SC に知らせて UNRI を落とします。 |
| TS 23.040 V20.0.0 3.2.8 の Case 1 | HLR は MS Memory Capacity Available の知らせを受けたら、SC に知らせ、MWD を更新し、MCEF を落とします。IP-SM-GW 経由で届く UE なら UNRI も落とします。2f が触れていない MCEF を落とす根拠です。 |
| TS 23.040 V20.0.0 10.3 | ReadyForSM（operation 11）を TS 29.002 の手順とし、VLR、SGSN、MME から HLR への知らせとして説明します。IP-SM-GW には触れていません。 |
| TS 24.341 V19.0.0 5.3.3.4.1 | RP-SMMA を受けた IP-SM-GW は、受信者の MSISDN を RP の IMSI の欄に入れ、それを適切なメッセージで HSS に渡します。どのメッセージかは書いていません。 |
| TS 29.002 V19.1.0 12.4.1 | MAP-READY-FOR-SM は、IP-SM-GW と HLR のあいだでも使います。IP-SM-GW は、利用者がメモリの空きを示したときと、message waiting flag が立っている利用者に IMS で届くようになったときに、このサービスを始めます。 |
| TS 29.002 V19.1.0 7.6.8.8、7.6.8.10A、ReadyForSM-Arg | Alert Reason の値は ms-Present と memoryAvailable です。Additional Alert Reason Indicator は、IMS での動きによる知らせであることを示します。ASN.1 の注釈は、IP-SM-GW からの知らせにだけこの印を付けるとしています。利用者は IMSI で名指しします。 |
| TS 29.338 V19.3.0 Table 5.3.2.2/1 | S6c のコマンドは SRR/SRA、ALR/ALA、RDR/RDA の 3 組だけです。IP-SM-GW は SRR（5.2.1.1、SMS Router の機能として）と RDR（5.2.3.1）を送る側に入ります。ALR は HSS から SMS-IWMSC への知らせで、IP-SM-GW から HSS へ「また受け取れる」と知らせるコマンドはありません。 |
| TS 29.328 V20.0.0 6.1.2.1 step 4b、7.6.16、7.6.17 | SMSRegistrationInfo の Sh-Update は、IP-SM-GW の番号を登録するか消すかだけです。SMSRegistrationInfo に知らせの要素はありません。UE reachability for IP は、HSS から AS へ知らせる向きのデータです（TS 23.204 6.5b step 2c）。 |
| TS 29.329 V19.1.0 6.3.4 | Data-Reference の値に、AS から HSS へ知らせるためのものはありません。SMSRegistrationInfo（24）と UEReachabilityForIP（25）は上のとおりです。 |
| TS 29.311 V19.0.0 | サービス層の相互接続の仕様で、この知らせには触れていません。 |
| TS 29.272 V19.6.0 5.2.5.1、7.3.49、7.3.83 | MME と SGSN は、同じ知らせを S6a と S6d の Notify-Request（NOR）で運びます。NOR-Flags の Ready for SM from MME と Ready for SM from SGSN、それに Alert-Reason（AVP コード 1434、UE_PRESENT（0）と UE_MEMORY_AVAILABLE（1））です。5.2.5.1.3 は、Alert-Reason のある NOR を受けた HSS に、MAP の Ready for SM を受けたときと同じ動きをさせます。つまり MAP-READY-FOR-SM の Diameter 版ですが、MME と SGSN のための手順で、IP-SM-GW はこのインタフェースに入りません。 |
| TS 24.011 V20.0.0 Table 8.4（part 3）と E4 | メモリの知らせへの RP-ERROR に使える原因は 30、38、41、42、47、69、95 から 99、111 です。30（Unknown Subscriber）は、HLR に登録されていない加入者、つまり IMSI か番号が割り当てられていない加入者を示します。 |
| TS 23.040 V20.0.0 11.2 | ReadyForSM（Alert Reason が memory available）の return error を、IP-SM-GW、MSC、SGSN が UE に返す RP-ERROR の原因に対応づける表です。DataMissing、UnexpectedDataValue、System Failure は 38、UnknownSubscriber は 30、FacilityNotSupported は 69、下位の層の失敗（タイマーの満了、トランザクションの中断など）は 38 です。 |
| RFC 6733 1.3.4、2.4、11.2.1 | Diameter のアプリケーションには、IANA が割り当てた Application-Id が要ります（2.4）。実験用の Application-Id の範囲はありません。既存のアプリケーションにコマンドを追加するときは、新しいアプリケーションを作らなければなりません（1.3.4、MUST）。コマンドコードの 16777214 と 16777215 は実験用で、相互接続は保証されません（11.2.1）。そのため、S6c に実験用のコマンドを追加することも、割り当ての無い Application-Id で新しいアプリケーションを作ることも、どちらも RFC 6733 の MUST に反します。 |

Wireshark 4.6.9（CI のキャプチャのイメージの版）のソースも読みました。`dictionary.xml` は 16777214 を実験用のコードとして、名前を付けていません。`packet-diameter.c` は、辞書に無いコマンドに expert の警告 `diameter.cmd.code.unknown`（PI_UNDECODED、PI_WARN）を付けます。Alert-Reason（`diameter.Alert-Reason`）と User-Identifier は辞書にあります。

分かったことをまとめます。

- 標準でこの 2 つの知らせを IP-SM-GW から運ぶのは、J インタフェースの MAP-READY-FOR-SM だけです。
- Diameter で IP-SM-GW から HSS へ送る標準の手順は、S6c にも Sh にもありません。S6a と S6d には同じ知らせがありますが、MME と SGSN のものです。
- IMS への登録で届くようになった場合だけは、Diameter の標準の経路があります。IP-SM-GW が SMSRegistrationInfo の Sh-Update で自分を登録すれば、HSS は 2c のとおりに UNRI を落として SC に知らせます。
- これまでの作りは、SMSRegistrationInfo の Sh-Update にこのプロジェクトの名前空間の要素を追加して、2 つの知らせを運んでいました。標準の HSS はこの PUR を step 4b の登録として扱います。S6c に対応している印も無いので、HSS が覚えている IP-SM-GW の Diameter 名がどうなるかも定まりません。標準のメッセージの意味を変えているので、この形はやめます。

選んだ作りは、[docs/design/sms.md](../design/sms.md) の「IP-SM-GW から HSS への Ready-For-SM」にあります。

## 網をまたぐ MT のショートメッセージ（MSISDN のある利用者）

網 A の UE-A が、網 B の UE-B（MSISDN を持つ）にショートメッセージを送るとき、標準ではどのノードがどの順番で何を運ぶかを調べました。版は「読んだ資料」の表のものです。網 A は送信者の網で、SC と SMS-GMSC を持ちます。網 B は受信者のホーム網で、HSS と IP-SM-GW を持ちます。

### 標準の経路

MO の側（UE-A から網 A の SC まで）は、網の中の SMS と変わりません。UE-A は RP-DA に自網の SC の番号を入れ、IP-SM-GW-A が SGd の OFR で SMS-IWMSC に渡します（TS 23.204 6.3 step 6）。網をまたぐのは、SC が受信者に配達する MT の側です。

1. 網 A の SMS-SC が SMS-DELIVER を SMS-GMSC に渡します（TS 23.204 6.4 step 2）。SMS-GMSC は、受信者の HLR/HSS に経路を問い合わせ、結果に従って配達します。途中でほかの網を通ってよく、受信者のホーム網に SMS Router があればそこを通ります（TS 23.040 5.2.1）。問い合わせる相手は、送信者の網の HSS ではなく、受信者の HLR/HSS です。
2. SMS-GMSC は、受信者の MSISDN で HSS に SRR を送ります（TS 23.204 6.4 step 3a、TS 29.338 5.2.1）。宛先の決め方は TS 29.338 5.3.1.1.2 にあります。
   - HSS の名前とホーム網のドメイン名を知っていれば、Destination-Host と Destination-Realm の両方を入れます。
   - MSISDN から MCC と MNC だけを得られるなら、TS 23.003 19.2 の形のドメイン（`epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org`）を作って Destination-Realm に入れ、次の Diameter のノードへ送ります。
   - MSISDN から MCC と MNC を得られなければ、自網の中の Diameter のノードに送ってよく、Destination-Realm は事業者が決めます。経路の途中のノードが、番号ポータビリティを解決するか、番号の CC と NDC から、受信者の網の MCC と MNC を得て、同じ形の realm を入れます。
   - どれもできなければ、SMS-GMSC の網の中で、同じ要求を MAP の手順（たとえば IWF を通す）に替えます。
   - NOTE 1 は、網のあいだの経路づけが、S6a と S6d と同じく MCC と MNC から作ったドメイン名によるものであり、MSISDN から MCC と MNC を得るのは SMS-GMSC の網の仕事であるとします。NOTE 2 は、番号ポータビリティを、番号ポータビリティのデータベースを引く途中の Diameter のエージェントで解決できるとします。
3. 要求が受信者のホーム網に入ったら、HSS が複数あればユーザの識別子から HSS を探します（TS 29.338 5.3.1.1.3、5.4）。HSS が複数あるときは、ほかの網の SMS-GMSC から来る要求を受けるリレーやプロキシのエージェントに、この解決を行うプロキシのエージェントを設定しておきます（5.4）。そのため、SMS-GMSC と SMS Router が送る要求の Destination-Host は、ABNF で任意です。
4. HSS は、ホーム網に SMS Router があるか、利用者の IP-SM-GW が登録されていれば、Diameter のプロキシとして SRR をその SMS Router か IP-SM-GW へ回します。宛先には SMS Router か IP-SM-GW の Diameter のアドレスを入れます（TS 29.338 5.3.1.1.3、shall）。TS 23.204 6.4 step 3a と 5.3.2 も、HSS が SRR を IP-SM-GW に回し、答えを問い合わせた側に返すとします。IP-SM-GW から来た SRR は回しません（6.4 NOTE 1）。HSS と IP-SM-GW のあいだに J か S6c を置くことは必須で、その理由がこの SRR を回すことです（TS 23.204 5.2.3）。
5. 回された SRR を受けた IP-SM-GW は、自分の SRR で HSS に問い合わせ、受信者の IMSI と、今の MSC、SGSN、MME、SMSF のアドレスを受け取ります（TS 23.204 6.4 step 3b、5.2.3）。HSS は、IP-SM-GW から来た SRR を IP-SM-GW に回しません（6.4 NOTE 1）。TS 29.338 5.2.1.4 も、SRR を受けた SMS Router に HSS へ SRR を送らせます。一方、TS 24.341 5.3.3.3 は、IP-SM-GW が MSISDN に結び付いたパブリックユーザ識別子を知っていれば自分のアドレスを返すとし、HSS への問い合わせは、知らないときの手順として書きます。その問い合わせが誤りなら、IP-SM-GW はその誤りを SMS-GMSC に返します。
6. IP-SM-GW は自分のアドレスで答えます（TS 23.204 5.3.1.1、TS 24.341 5.3.3.3）。MT Correlation ID を作って受信者の IMSI と一緒に覚え、SRA の User-Name に IMSI の代わりにこれを入れ、Serving-Node には自分 1 つだけを入れます（TS 23.204 6.4 step 3c、TS 29.338 Table 5.2.1.1-2、5.2.1.4）。MT Correlation ID は、受信者のホーム網の MCC（3 桁）と MNC（3 桁）に、乱数で選んだ 9 桁の Sender ID を続けたもので、IMSI と同じ形をしています。MNC が 2 桁の網では、MNC のあとに MSIN の最初の 1 桁を続けて 3 桁にします。Sender ID は、使われているあいだ一意でなければなりません（TS 23.040 3.2.7a）。本物の IMSI を送る側の網に渡さずに済み、届いた MT-Forward がどの問い合わせから来たかを確かめられます（同じ節）。GSMA IR.92 6.1 は、網の IP-SM-GW に、この問い合わせに答えることを必須にしています。
7. SMS-GMSC は SRA の Serving-Node の Diameter 名に TFR を送ります。Destination-Host と Destination-Realm の両方を入れます（TS 29.338 6.2.2.3、6.3.1.2。TFR の Destination-Host は ABNF で必須）。User-Name は SRA で受け取った値、つまり MT Correlation ID です（TS 23.204 6.4 step 4）。SMS-GMSC は、宛先が SMS Router かどうかを知りません（6.2.2.3 NOTE 1）。
8. IP-SM-GW は、MT Correlation ID を受けたときはドメイン選択をし、IMS を選べば、IMSI に結び付いた tel URI 宛ての MESSAGE で UE-B に届けます（TS 23.204 6.4 step 5、6）。ここから先は、網の中の MT と同じです。
9. UE-B の delivery report を受けた IP-SM-GW は、TFA で SMS-GMSC に結果を返します（TS 23.204 6.5 step 6）。SMS-GMSC は SC に報告し、SC は送信者が求めていれば status report を作ります。

### 失敗したときと、受信者が戻ったとき

- IP-SM-GW は、すべてのドメインで届かなかったら、失敗の delivery report を SMS-GMSC に返し、HSS に RDR を送り、自分の UNRI を立てます（TS 23.204 6.5a step 16、17）。HSS は MWD に SC のアドレスと失敗の理由を書きます。続けて IP-SM-GW は、UE にまた届くようになったときの 1 回限りの通知を HSS に申し込み、HSS はその申し込みを記録して、UE に届くようになったら知らせるよう転送の層に指示します（6.5a step 18）。成功したときも、IP-SM-GW は RDR を送ってよい（may）とされます（6.5 step 7）。
- 6.5a step 18 の申し込みを運ぶ手順は、TS 23.204 には書かれていません。TS 29.328 V20.0.0 には、AS が Sh-Subs-Notif で UE reachability for IP（Data-Reference 25）を申し込む手順があり、この申し込みには One-Time-Notification が必須です（Table 6.1.3.1）。この情報は、MME と SGSN からの UE の活動の知らせ（URRP-MME と URRP-SGSN）と、AMF で UE に届くようになったことを表します（7.6.17）。TS 23.204 6.5b step 2 の、MME などが HSS に知らせ（2b）、HSS が申し込んだ IP-SM-GW に知らせる（2c）流れと形が合いますが、step 18 をこの手順で運ぶと書いた条項は見つけていません。
- IP-SM-GW が RDR を送る条件は TS 29.338 5.2.3.3 にあります。失敗の理由が不在、unidentified user、メモリ不足のどれかで、SC のアドレスがまだ MWD に無いか、HSS の印が立っていないか（IP-SM-GW は MAP_INFORM_SERVICE_CENTRE で知る）、不在の診断が HSS の持つものと違うときです。SM-Delivery-Cause の値は UE_MEMORY_CAPACITY_EXCEEDED（0）、ABSENT_USER（1）、SUCCESSFUL_TRANSFER（2）の 3 つです（5.3.3.19）。Absent User の原因には、診断（Absent-User-Diagnostic-SM）があれば付けます（Table 5.2.3.1-1）。値は TS 23.040 3.3.2 の Table 1a で、IMS では 11（HSS/HLR に IMS で登録していない）と 12（IP-SM-GW で応答が無い）です。
- SMS-GMSC も RDR を受信者の HSS に送ってよいのですが、HSS はその中身を無視します（TS 23.204 6.5 step 8、6.5a step 19）。HSS は、SMS-GMSC の代わりに IP-SM-GW からの報告を受けます（5.3.2）。RDR の Destination-Realm と Destination-Host の決め方は、SRR と同じ TS 29.338 5.3.1.1 です。
- 受信者がまた受け取れるようになると、HSS は MWD にある SC に ALR を送ります（TS 23.204 5.3.2、6.5b、TS 29.338 5.2.2）。HSS が MWD に SMS-SC の名前とそのホーム網のドメイン名を持っていれば、Destination-Host と Destination-Realm の両方を入れ、持っていなければ MAP で送ります（TS 29.338 5.3.1.2）。網をまたぐ場合は、網 B の HSS から網 A の SMS-IWMSC への ALR になります。HSS がその名前をどこから得るかは、5.3.1.2 に書かれていません。RDR の情報要素にも、SC の Diameter の名前はありません（Table 5.2.3.1-1）。
- SMS Router を置く網では、網の外のノードに返す serving node を、ホーム網のノード（SMS Router など）に限ります（TS 29.338 5.2.3.4）。

### 関わる Diameter のノードと realm

| 区間 | 要求 | Destination-Realm | Destination-Host |
| --- | --- | --- | --- |
| 網 A の SMS-GMSC から網 B の HSS | SRR、RDR（S6c） | 網 B の `epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org`（TS 29.338 5.3.1.1.2、TS 23.003 19.2） | 名前を知っていれば入れる。知らなければ入れない |
| 網 B の HSS から IP-SM-GW | 回した SRR | － | IP-SM-GW の Diameter のアドレスを宛先に入れる（5.3.1.1.3）。realm の扱いは書かれていない |
| 網 A の SMS-GMSC から網 B の IP-SM-GW | TFR（SGd） | SRA の Serving-Node の realm | SRA の Serving-Node の Diameter 名（6.3.1.2、必須） |
| 網 B の HSS から網 A の SMS-IWMSC | ALR（S6c） | MWD にある SMS-SC のドメイン名 | MWD にある SMS-SC の名前（5.3.1.2） |
| 網 B の IP-SM-GW から網 B の HSS | IP-SM-GW 自身の SRR（TS 23.204 6.4 step 3b）、RDR | HSS の realm | 任意 |

- TS 23.003 13.2 が IMS のホーム網のドメイン名を `ims.mnc<MNC>.mcc<MCC>.3gppnetwork.org` とし、19.2 が EPC のホーム網の realm を `epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org` とします。MNC が 2 桁なら先頭に 0 を付けて 3 桁にします。S6c を網のあいだで経路づけるときに使うのは 19.2 の形です（TS 29.338 5.3.1.1.2）。
- GSMA IR.88 v28.0 3.1.3.4 は、国際の網での Diameter の経路づけを Destination-Realm で行い、19.2 の標準の realm を使うことを必須にしています。MCC と MNC を複数持つ網は、それぞれの realm を受けられなければならず、DEA と HSS が、その網の加入者に関わるすべての realm を受け持ちます。
- RFC 6733 6.1.4 では、Destination-Host が無い要求は、Destination-Realm がそのノードが自分で処理すると設定した realm で、アプリケーションに対応していれば、そのノードが処理します。自分で処理する realm は設定で決まるので、HSS は自分の Origin-Realm とは別の realm（`epc.` の形）も受け持てます。

### Diameter のエージェントと DEA

RFC 6733 の定めです。

- エージェントには、リレー、プロキシ、リダイレクト、トランスレーションがあります（2.8）。リレーは、Destination-Realm などで経路表を引いて次のノードに送り、経路の AVP のほかは変えません。トランザクションの状態は持ち、セッションの状態は持ちません。どのアプリケーションも中継するので、CER で Relay の Application-Id（0xffffffff）を示します（2.8.1、2.4）。プロキシは、方針に従ってメッセージを変えられ、対応するアプリケーションだけを示します（2.8.2）。
- 経路表の主キーは realm、副キーは Application-Id で、項目ごとに LOCAL、RELAY、PROXY、REDIRECT の扱いと、送る先のサーバーを持ちます。既定の項目を 1 つ持てます。送る先は、そのメッセージの Application-Id か Relay を示していなければならず、そうでなければ DIAMETER_UNABLE_TO_DELIVER です（2.7）。
- 要求を受けたノードは、自分あての要求なら処理し（6.1.4）、Destination-Host が自分の相手の表にあればその相手に送り（6.1.5）、そうでなければ realm と Application-Id で経路を選びます（6.1.6）。どれもできなければ DIAMETER_UNABLE_TO_DELIVER を返します（6.1）。Destination-Host の相手が相手の表に無ければ、realm だけで経路を選びます（6.1）。
- リレーとプロキシは、受けた要求の Route-Record に自分が入っていれば DIAMETER_LOOP_DETECTED を返し（6.1.3）、送る先の候補が Route-Record にあればその経路を避けます（6.1.7）。送るときは、要求を受け取った相手の名前を Route-Record に追加し、Hop-by-Hop Identifier を自分の値に替えて、元の値と送り元を覚えます（6.1.9）。答えは元の Hop-by-Hop Identifier に戻して、要求をくれた相手に返します。失敗の Result-Code は変えません（6.2.2）。リレーは Origin-Host を変えてはなりません（6.3）。

GSMA IR.88 v28.0 3.1.3.2 は、網の端に置く Diameter のエージェントを DEA（Diameter Edge Agent）と呼び、Diameter のアプリケーションの層で、網に出入りする唯一の地点とします。置くことを強く勧めます（必須ではありません）。DEA は、realm の経路表に従って、あるアプリケーションにはプロキシとして、ほかにはリレーとして振る舞えます。外の網の相手には Relay の Application-Id を示すことを勧めます。網どうしは、DEA どうしを直接つなぐ形（Bilateral Transport only）か、IPX の Diameter のエージェントを通す形でつなぎます（3.1.3.3）。DEA か IPX のエージェントは、網の中のノードとアドレスを外の網に見せないトポロジーの秘匿も行います（3.1.3.2）。次の宛先は、手動で設定した表、NAPTR、SRV の順で探し、網どうしでは手動で設定した表を勧めます（3.1.3.4）。IR.88 は EPS のローミングの文書ですが、DEA は網に出入りするすべての Diameter の口として書かれています。

### 網どうしの SMS が実際にどう運ばれているか

GSMA NG.111 v4.0 の記述です。

- 網どうしのショートメッセージは、今は SS7 の MAP で運ばれています。受信者の網では、SMS ファイアウォールか SMS Router が、入ってくるショートメッセージをすべてホーム網を通して届けます（ホームルーティング、7.1）。
- アクセスが 4G、IMS、5G に変わっても、網のあいだを MAP のままにし、受信者の網でホームルーティングを行えば、送る側の網にアクセスの種類を見せずに済みます（7.2.1）。網のあいだを Diameter か HTTP/2 に移すことは考えられていますが、番号ポータビリティの解決を作り直す必要があり、移行は遅いとしています（7.2.2、Table 2）。
- 番号ポータビリティを番号の範囲で経路づけると、ショートメッセージは番号の範囲を持つ網に届き、そこから移転先の網に回されます。送る網と受信者の網のあいだに信号のつながりが無ければ届きません（2.4）。
- IMS の SMS では、IP-SM-GW が HSS から回された SRI-for-SM に自分のアドレスで答え、MT Correlation ID を IMSI の欄に入れて SC に返す流れを例に挙げています（Annex D.3）。
- 5G の網のあいだの SMS の流れの例（Annex G.2.1）では、網 1 の SMS-GMSC が網 2 の UDM に経路を問い合わせ、網 2 の SMSF に届け、届いたあとで網 2 の UDM に配達の結果を報告しています。N32 の上のローミング（G.1）と網のあいだの接続（G.2）は、どちらも 3GPP が決めておらず、GSMA が示した案です（G.1、G.2 の冒頭）。

### MSISDN の無い利用者の経路

- 受信者が MSISDN を持たず SIP URI で指されるときか、送信者が MSISDN を持たないときは、送信側の IP-SM-GW がまず受信側の IMS 網へ直接届けます（TS 23.204 6.0a.1、6.3a）。受信側の網の IP-SM-GW が UE-B に届け（6.4a）、一時的な失敗なら MSISDN-less correlation ID を返し、送信側はそれと一緒にショートメッセージを SC に渡して、あとの送り直しを SC に任せます（6.3a.2）。
- TS 24.341 5.3.3.5.2 の手順 d は、IP-SM-GW がこの経路を使うのを、TP-DA が TS 23.003 の dummy MSISDN のときに限ります。そうでなければ 5.3.3.4.1 の手順（SC に渡す）に進みます。このときの MESSAGE は、IP-SM-GW 自身の SIP URI を From と P-Asserted-Identity にし、`+g.3gpp.smsip-msisdn-less` の Feature-Caps と、送信者を入れた XML と RP-DATA の multipart の本文を持ちます。
- つまり、MSISDN のある受信者に宛てたショートメッセージを、SIP で IMS 網のあいだに運ぶ手順は標準にありません。

### 国内標準（TTC）

TTC の文書は、今回も読めませんでした。ttc.or.jp は 503 を返し、Internet Archive への接続は切られました。[profiles.md](profiles.md) にある JJ-90.30 の記録（SIP の II-NNI の国内の補い）に、ショートメッセージの項目はありません。網どうしのショートメッセージについて、TTC に国内の標準があるかどうかは分かっていません。

### 今の作りとの差

この節は、網をまたぐ SMS を標準の経路に切り替える前の作りとの差です。切り替えのあとで、1 つ目の項目の SIP の経路は外しました（[網をまたぐ SMS](../design/sms-interconnect.md)）。

- 今の網間接続の構成（`deploy/interconnect`）では、どちらの網の IP-SM-GW も SC のスタブ（`internal/sc`）を使います。スタブは自網の HSS に利用者がいない番号を ENUM で引き、IP-SM-GW が RP-DATA を入れた MESSAGE を、受信者の番号の SIP URI に宛てて IBCF から送ります。受信側の網では、着信側の iFC が MESSAGE を IP-SM-GW に渡します。MSISDN のある利用者について、標準に無い経路で運んでいます。
- SC（`internal/smsc`）は、S6c の要求を自網の HSS の組にだけ送り、TFR を IP-SM-GW が SC に開いた接続でだけ送ります。網の外の HSS と IP-SM-GW には届きません。
- HSS は、利用者に IP-SM-GW が登録されていれば SRR をその IP-SM-GW に回し、IP-SM-GW が自分のアドレスと MT Correlation ID で答えます（`internal/hss/s6c.go` の `forwardToIPSMGW`、`internal/ipsmgw/routing.go`）。受信者の IMSI は SC に渡りません。
- HSS は ALR を SC が開いた接続でだけ送ります（`internal/hss/s6c.go` の `SIMPLIFIED:`）。網の外の SC には届きません。
- `internal/diameter` には、リレーとプロキシのエージェントがありません。CER で相手が Relay を示したときに共通のアプリケーションがあるとみなすところ（`fsm.go` の `hasCommonApplication`）だけがあります。

決めた作りは [docs/design/sms-interconnect.md](../design/sms-interconnect.md) にあります。

上の差は、この調べのときのものです。いまは、`internal/diameter` に DEA のリレー（`relay.go`）があり、SC は番号の範囲でほかの網の受信者を見つけて DEA を通して S6c と SGd を送り、HSS は自網の `epc.` の realm を処理してほかの網の SC に DEA を通して ALR を送ります。網間接続の構成（`deploy/interconnect`）は、各網に DEA と SC を置き、この標準の経路でショートメッセージを運びます。SC のスタブの ENUM と IBCF を通る MESSAGE の経路は、どの構成も使っていません。

## 確かめられなかったこと

- TS 29.002（MAP）は、7.6.8、12.4、ReadyForSM-Arg の ASN.1 だけを読みました。RFC 3840 と TS 24.229 5.7.1.3A は読んでいません。RFC 3428 と RFC 3841 は、上の「実装で決めたこと」に書いた章だけを読みました。
- UCS2 のバイト順と、BMP の外の文字の扱い。
- IR.92 Annex C.3 の SMS_Over_IP_Networks_Indication の既定値。
- IP-SM-GW が HSS への登録に MAP と Sh のどちらをよく使うか。仕様からは決められません。
- Diameter だけで HSS とつながる商用の IP-SM-GW が、UE にまた届くようになったこととメモリの空きを、HSS にどう知らせているか。公開の仕様には、MAP の READY_FOR_SM のほかに手順がありません。
- Rel-17 以降の SBI で、IP-SM-GW が UDM に同じことを知らせられるか。TS 29.503 の UECM に、これにあたる表示があるかもしれませんが、読んでいません。このプロジェクトの HSS は Diameter だけを話すので、調べていません。
- Sh-Data の XML で SMSRegistrationInfo の要素がどういう形か。
- 今の P-CSCF と I-CSCF が MESSAGE を正しく中継するか。
- 網どうしの SMS について、TTC の国内の標準があるか。ttc.or.jp が 503 を返し、Internet Archive への接続も切られたので、JJ-90.30 の目次も読み直せていません。
- GSMA IR.88 の v28.0 より新しい版（v29.0、v30.0）。www.gsma.com が 403 を返しました。GSMA IR.21、IR.67、IR.75、AA.51 と TS 29.305（IWF）は読んでいません。
- DEA が行うトポロジーの秘匿の具体的な手順。IR.88 v28.0 3.1.3.2 は秘匿を行うとだけ書き、どの AVP をどう書き換えるかを決めた 3GPP の条項は見つけていません。
- TS 29.002 の MAP の SRI-for-SM、MT-Forward-SM、ReportSM-DeliveryStatus の手順と、MAP のホームルーティングの細かい手順は読んでいません。この調べものは Diameter の経路だけを扱います。
- TS 29.338 5.3.1.2 で、HSS が MWD に持つ SMS-SC の名前とドメイン名をどこから得るか。読んだ範囲には書かれていません。
