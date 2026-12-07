# 網をまたぐ SMS

この記録は、MSISDN を持つ利用者のショートメッセージを、2 つの網のあいだで標準の経路（SMS-GMSC、S6c、SGd）で運ぶための設計です。標準が定めることは、調査の記録 [sms.md](../background/sms.md) の「網をまたぐ MT のショートメッセージ（MSISDN のある利用者）」にあります。網の中の SMS の作りは [sms.md](sms.md)、IBCF と TrGW の作りは調査の記録 [interconnect.md](../background/interconnect.md) にあります。

論点ごとに選んだ案と理由、比べたほかの案と採らなかった理由は「決めたこと」に、作る前に確かめることは「確かめること」にあります。

## 今の作りと、変える理由

この設計の前の網間接続の構成（`deploy/interconnect`）では、どちらの網も SC のノードを使いませんでした。IP-SM-GW の中の SC のスタブ（`internal/sc`）が、自網の HSS にいない番号を ENUM で引き、IP-SM-GW が RP-DATA を入れた MESSAGE を、受信者の番号の SIP URI に宛てて IBCF から送っていました。受信側の網では、着信側の iFC が MESSAGE を IP-SM-GW に渡していました。

この経路は、MSISDN を持つ受信者について標準に無い動きです。

- TS 23.204 6.4 では、送信者の網の SMS-GMSC が受信者の HSS に S6c で問い合わせ、受信者の網の IP-SM-GW に SGd で届けます。
- SIP で IMS 網のあいだを運ぶのは、MSISDN の無い利用者のための手順です（TS 23.204 6.0a、6.3a、6.4a）。TS 24.341 5.3.3.5.2 の手順 d は、IP-SM-GW がこの手順に進むのを、TP-DA が dummy MSISDN のときに限ります。
- その作りでは、受信者の網から delivery report が戻らないので、送信者の status report が TP-ST 1（転送したが届いたかは分からない）になっていました。標準の経路では TFA が配達の結果を運ぶので、送信者は届いたかどうかを知ります。

このプロジェクトは、学びやすさを理由に、実際の網で起きない動きを選びません。そこで、標準の経路を作り、今の SIP の経路を外します。

## 選んだ作り

「決めたこと」の案を組み合わせた全体です。

- 各網に、Diameter の中継のエージェント（DEA）を 1 つずつ置きます。新しい役割 `dea` で、RFC 6733 2.8.1 のリレーとして働きます。網のあいだの Diameter は、DEA どうしの接続（`nni0` の上、3868 番）だけを通ります。
- 各網に SC のノード（役割 `sc`）を置き、IP-SM-GW は SGd でそれを使います。網 B にも `sc-b` を追加します。IP-SM-GW の中の SC のスタブは、網間接続の構成では使いません。
- SC（SMS-GMSC）は、受信者の MSISDN の番号の範囲から、受信者の網の MCC と MNC を設定で知り、TS 23.003 19.2 の realm（`epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org`）を Destination-Realm にして SRR を送ります。自網の範囲なら今までどおり自網の HSS の組へ、ほかの網の範囲なら DEA へ送ります。
- 受信者の網の HSS は SRR を IP-SM-GW に回し、IP-SM-GW が自分のアドレスと MT Correlation ID で答えます（TS 29.338 5.3.1.1.3、TS 24.341 5.3.3.3）。網の中の SMS の流れも変えるので、網間接続より先に、別の作業として作ります（「決めたこと」の「HSS が SRR を IP-SM-GW に回す」）。
- SC は SRA の Serving-Node に TFR を送ります。宛先の台に直接つながっていなければ DEA へ送ります。DEA は Destination-Realm で相手網の DEA へ、相手網の DEA は Destination-Host で IP-SM-GW へ送ります。
- 配達に失敗したら、受信者の網の IP-SM-GW が、自網の HSS に RDR を送って MWD に SC のアドレスを書かせ、自分の UNRI を立て、UE にまた届くようになったときの通知を HSS に申し込みます（TS 23.204 6.5a step 17、18）。送信者の網の SC も、DEA を通して受信者の網の HSS に RDR を送りますが、HSS はその中身を無視します（6.5a step 19）。受信者が戻ると、その HSS は、設定にある送信者の網の SC の名前と realm で ALR を送ります（DEA を通ります）。IP-SM-GW が報告する作りも網の中の SMS の流れを変えるので、網間接続より先に作ります（「決めたこと」の「配達の結果を HSS に報告するノード」）。
- SIP の経路（スタブの ENUM、IP-SM-GW から IBCF への MESSAGE、相手網からの MESSAGE を受ける処理、着信側の iFC）は外しました。IBCF は変えません。

## 信号の流れ

網 A の UE A1 が網 B の UE B1 に送り、B1 が受け取る場合です。網の中の区間（UE と IP-SM-GW のあいだ、SC が UE A1 に返す submit report と status report）は、網の中の SMS と同じなので省きます。

```text
 SC-A        DEA-A          DEA-B        HSS-B        IP-SM-GW-B     UE B1
  |  SRR (1)    |              |            |               |            |
  |------------>|  SRR (2)     |            |               |            |
  |             |------------->|  SRR (3)   |               |            |
  |             |              |----------->|  SRR (4)      |            |
  |             |              |            |-------------->|            |
  |             |              |            |  SRA (6)      |            |
  |             |              |            |<--------------|            |
  |             |              |  SRA       |               |            |
  |             |  SRA         |<-----------|               |            |
  |  SRA        |<-------------|            |               |            |
  |<------------|              |            |               |            |
  |  TFR (7)    |              |            |               |            |
  |------------>|  TFR         |            |               |            |
  |             |------------->|  TFR (8)   |               |            |
  |             |              |--------------------------->|  MESSAGE   |
  |             |              |            |               |----------->|
  |             |              |            |               |  delivery  |
  |             |              |            |               |  report    |
  |             |              |  TFA (9)   |               |<-----------|
  |             |  TFA         |<---------------------------|            |
  |  TFA        |<-------------|            |               |            |
  |<------------|              |            |               |            |
```

1. SC-A は、`+1202555015x` が網 B（MCC 001、MNC 02）の範囲だと設定で知り、Destination-Realm を `epc.mnc002.mcc001.3gppnetwork.org` にして SRR を DEA-A に送ります。Destination-Host は入れません（TS 29.338 5.3.1.1.2）。
2. DEA-A は経路表で、この realm を DEA-B へ送ります。Route-Record に SC-A を追加し、Hop-by-Hop Identifier を替えます（RFC 6733 6.1.9）。
3. DEA-B は経路表で、この realm の S6c を HSS-B へ送ります。
4. HSS-B は、利用者の IP-SM-GW が登録されているので、プロキシとして SRR を IP-SM-GW-B に回します（TS 29.338 5.3.1.1.3）。
5. IP-SM-GW-B は、登録のときに Sh で読んだ IMSI で受信者を知っているので、HSS-B に問い合わせずに答えます（TS 24.341 5.3.3.3）。知らない利用者のときだけ、自分の SRR で HSS-B に問い合わせ、HSS-B はそれを回さずに自分で答えます（TS 23.204 6.4 step 3b、NOTE 1）。標準の中の食い違いと、こう決めた理由は「決めたこと」の「HSS が SRR を IP-SM-GW に回す」にあります。
6. IP-SM-GW-B は、MT Correlation ID を作って、受け取った IMSI と一緒に保存先に置き、User-Name に MT Correlation ID、Serving-Node に自分の名前、realm、番号を入れて答えます（TS 23.204 6.4 step 3c、TS 23.040 3.2.7a）。答えは来た経路を戻ります。
7. SC-A は、Destination-Host を IP-SM-GW-B、Destination-Realm を `ims.mnc002.mcc001.3gppnetwork.org` にした TFR を DEA-A に送ります。User-Name は MT Correlation ID です。
8. DEA-B は、Destination-Host が自分の相手の表にあるので、IP-SM-GW-B に直接送ります（RFC 6733 6.1.5）。IP-SM-GW-B は MT Correlation ID から IMSI を引き、今までどおり UE B1 に届けます。
9. delivery report を受けた IP-SM-GW-B は TFA を返し、TFA は来た経路を戻ります。SC-A は、送信者が求めていれば TP-ST 0（SME が受け取った）の status report を UE A1 に送ります。

逆向き（網 B から網 A）も、網を入れ替えた同じ流れです。

## 網の構成

| ノード | 網 A | 網 B |
| --- | --- | --- |
| DEA | 新しい `dea-a`。`ims0` の 172.28.0.92 と `nni0` の 172.28.2.12。Origin-Host `dea.epc.mnc001.mcc001.3gppnetwork.org`、Origin-Realm `epc.mnc001.mcc001.3gppnetwork.org` | 新しい `dea-b`。`ims1` の 172.28.1.92 と `nni0` の 172.28.2.22。名前は `mnc002` で同じ形 |
| SC | 今の `sc`（`+12025550100`）をそのまま使う | 新しい `sc-b`（`+12025550150`）。172.28.1.71 |
| 網のあいだの名前 | `dea.nni.mnc001.example.net`（172.28.2.12） | `dea.nni.mnc002.example.net`（172.28.2.22） |

DEA の経路表（網 A の例）です。網 B は網を入れ替えたものです。

| realm | アプリケーション | 扱い | 送る先 |
| --- | --- | --- | --- |
| `epc.mnc002.mcc001.3gppnetwork.org` | どれでも | RELAY | DEA-B |
| `ims.mnc002.mcc001.3gppnetwork.org` | どれでも | RELAY | DEA-B |
| `epc.mnc001.mcc001.3gppnetwork.org` | S6c | RELAY | HSS-A の組 |
| `ims.mnc001.mcc001.3gppnetwork.org` | S6c、SGd | RELAY | Destination-Host の台（SC-A と IP-SM-GW-A は DEA-A に接続を開いている） |

- 網の中のノードのうち、DEA につながるのは SC と IP-SM-GW（接続を開く側）と HSS（DEA が接続を開く側）です。I-CSCF、S-CSCF、MMTel AS の Cx と Sh は、今までどおり DEA を通りません。網の外に出る Diameter だけを DEA に通すためです。
- DEA どうしは、手動で設定した相手として接続します。IR.88 v28.0 3.1.3.4 が、網どうしの Diameter の相手を静的な設定にすることを勧めているためです。
- DEA は、`ims0` と `nni0` のそれぞれのアドレスで、内側と外側の 2 つの側に待ち受けます。外側では、設定にある相手網の DEA の接続だけを受けます（「決めたこと」の「DEA が受ける相手」）。
- `nni0` に出る Diameter のノードは DEA だけです。網の中のノードの IP アドレスは、相手網のキャプチャに現れません。

## 部品ごとの変更

| 部品 | 変えること | 根拠 |
| --- | --- | --- |
| `internal/diameter` | リレーのエージェントの部品を追加します。realm と Application-Id の経路表（既定の項目も持てる）、Destination-Host が相手の表にあるときの直接の転送、Route-Record の追加と DIAMETER_LOOP_DETECTED、送る候補が Route-Record にあるときの除外、Hop-by-Hop Identifier の付け替えと答えでの復元、経路の無い realm への DIAMETER_REALM_NOT_SERVED、送れないときの DIAMETER_UNABLE_TO_DELIVER、CER での Relay の Application-Id（0xffffffff）です。知らない AVP も、中身を読まずにそのまま送ります。go-diameter v4.6.0 は辞書に無い AVP を `datatype.Unknown` として残し、復号の誤りを返すので、その誤りで中継を止めずに元のバイト列のまま送れることを、作る前に試作で確かめます。`PeerGroup` の相手がエージェントのときは、Destination-Host のある要求もその組の台に送れるようにします。今は Destination-Host の台そのものにしか送らないためです。 | RFC 6733 2.4、2.7、2.8.1、6.1、6.1.3、6.1.5、6.1.6、6.1.7、6.1.9、6.2.2、7.1.3 |
| 役割 `dea`（`cmd/ims`、`internal/config`） | 経路表と相手を設定で持つ役割を追加します。状態はトランザクションの状態（送った要求の Hop-by-Hop Identifier と送り元）だけで、プロセスの中に持ちます。台を増やすには、相手の側で DEA を複数の相手として並べます。経路表の相手は、設定に書いた Diameter の相手の Origin-Host で指します。 | RFC 6733 2.8 は、エージェントにトランザクションの状態を持たせます。IR.88 v28.0 3.1.3.3 Figure 5 は、DEA を 2 台にする例を示します |
| DEA の待ち時間 | DEA が送った要求を答えまで覚えておく時間を、SC が TFA を待つ時間（`cmd/ims` の `scAnswerTimeout`）より長くします。TFA は UE の delivery report のあとに返るので、Diameter の普通の Answer timer では足りません。SC の待ち時間と同じく、IP-SM-GW の待ち時間の定数から作ります。 | RFC 6733 5.5.4、6.1.9（エージェントが送った要求を、答えまで覚えておくこと） |
| SC（`internal/smsc`、`cmd/ims/sc.go`） | 番号の範囲から受信者の網の MCC と MNC を引く設定を追加し、自網でなければ realm を作って DEA の組に S6c を送ります。TFR は、宛先の台に直接の接続があればそれで、無ければ DEA の組で送ります。ほかの網の IP-SM-GW には、同じ realm のほかの台を試す切り替えを行いません（SC はほかの網の台を知らないため）。SC は DEA に接続を開く側で、網の外の HSS からの ALR も、その接続で受けます。TFA を待つ時間は今までどおり、IP-SM-GW が配達の結果を待つ時間より長くします。 | TS 29.338 5.3.1.1.2、6.3.1.2、TS 23.003 19.2。待つ時間は TS 23.204 6.5a NOTE 1（SMS-GMSC のタイマーが短いと IP-SM-GW の配達に足りない） |
| HSS（`internal/hss`） | 自分で処理する realm に `epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org` を加えます。設定の `service_centres` に、ほかの網の SC（番号、`hosts`、`realm`）を書けるようにし、自網の外の realm の SC への ALR を、DEA が開いた接続で送ります。SRR を IP-SM-GW に回す作りと、SMS-GMSC の RDR の中身を無視する作りは、これより先に入れる別の作業です（「決めたこと」の「HSS が SRR を IP-SM-GW に回す」と「配達の結果を HSS に報告するノード」）。 | RFC 6733 6.1.4、TS 29.338 5.3.1.1.3、5.3.1.2、IR.88 v28.0 3.1.3.4 |
| IP-SM-GW（`internal/ipsmgw`） | SRR に答える役割（MT Correlation ID の払い出し、IMSI との対応を保存先に置くこと、利用者を知らないときだけ HSS に問い合わせること）、TFR の User-Name の MT Correlation ID から IMSI を引くこと、配達に失敗したときの RDR は、先に入れる別の作業で作ります（「決めたこと」の「HSS が SRR を IP-SM-GW に回す」と「配達の結果を HSS に報告するノード」）。この作業では、DEA にも接続を開き、DEA から来る TFR を受けます。IBCF へ送る `exitIBCF` と `leaveThroughIBCF`、相手網からの MESSAGE を受ける `shortMessageFromPeer`、結果の `Forwarded`、設定の `ipsmgw.ibcf` は、SIP の経路を外す作業で外しました。 | TS 24.341 5.3.3.3、TS 23.204 6.4 step 3b、3c と 5、6.5a step 17 と 18、TS 23.040 3.2.7a |
| SC のスタブ（`internal/sc`） | `SetPeerNetworks`、`peerUserOf`、TP-ST 1 の `statusForwardedUnconfirmed` を、SIP の経路を外す作業で外しました。 | 「今の作りと、変える理由」 |
| IBCF（`internal/ibcf`）と取り決め | コードは変えません。MESSAGE は II-NNI の任意のメソッドとして残ります（TS 29.165 Table 6.1）。取り決めの `methods.message` も残します。 | － |
| iFC（`deploy/compose/hss.yaml`、`deploy/interconnect/b/hss.yaml`） | 着信側の MESSAGE を IP-SM-GW に渡す優先度 2 の条件を、SIP の経路を外す作業で外しました。相手網から SIP でショートメッセージが来なくなるためです。コピー（`deploy/interconnect/a`、`deploy/k8s/base/config`）と冗長構成の `deploy/redundancy/hss.yaml` からも外しました。 | TS 23.204 6.4a は MSISDN の無い利用者の手順 |
| 設定の検査（`internal/config`） | 役割 `dea` の節、SC の番号の範囲、HSS の自分で処理する realm を読み、重なった番号の範囲と、経路表が指す相手の無い設定を断ります。 | － |
| `deploy/interconnect` | `dea-a`、`dea-b`、`sc-b` のサービスと設定、両方の網の DNS（DEA の名前）、IP-SM-GW の設定（スタブをやめて SC と DEA を相手にする）、HSS の設定（ほかの網の SC）、`copies.go` の生成元を変えます。プロファイル `network-b-no-message.yaml` は、網間接続の切り替えの作業で外しました（「決めたこと」の「取り決めに MESSAGE が無い場面」）。 | － |
| Kubernetes（`deploy/k8s`） | 網間接続の構成は無いので、`deploy/compose` の設定をコピーした `base/config` を作り直すだけです（iFC の条件と、SC の新しい設定の項目）。 | － |
| 試験 | `internal/diameter` に中継の試験（経路表、ループ、Hop-by-Hop の復元、Route-Record、届かない宛先）を追加します。2 つの網を 1 つのプロセスの中で動かす試験を、`internal/ipsmgw` の `interconnect_test.go` と `internal/sc` の `interconnect_test.go` から、SC、2 つの DEA、HSS、IP-SM-GW をつないだ形に作り直します。網 B の UE が登録していないときの ABSENT_USER、IP-SM-GW-B から HSS-B への RDR、SC-A から HSS-B への RDR（HSS-B が中身を無視すること）、登録のあとの ALR と送り直しも、この試験で確かめます。 | － |
| `scripts/e2e-interconnect.sh` | ショートメッセージの場面の確認を、TP-ST 0 の status report と、各キャプチャの Diameter に替えます。網 A のキャプチャでは SC-A から DEA-A への SRR（Destination-Realm が `epc.mnc002`）と TFR、網のあいだのキャプチャでは DEA どうしの SRR、SRA、TFR、TFA と、SM-RP-UI の中の TPDU、網 B のキャプチャでは HSS-B から IP-SM-GW-B へ回した SRR です。受信者が登録していないときの場面も追加します。網 B のキャプチャで IP-SM-GW-B から HSS-B への RDR、網のあいだのキャプチャで SC-A から HSS-B への RDR と、受信者が登録したあとの HSS-B から SC-A への ALR、続く SRR と TFR を確かめます。網のあいだと相手網のキャプチャに、網の中の IP アドレスが無いことは、Diameter を含めて確かめます。相手網のホスト名が無いことの確認は、SIP に限ります（「決めたこと」の「DEA はトポロジーを秘匿しない」）。 | － |
| 手順書（`docs/guide/{en,ja}/interconnect.md`、`sms.md`、`capture.md`） | 網をまたぐショートメッセージの節を、上の流れとシーケンス図に書き直します。表示フィルタの表も替えます（e2e のスクリプトが英語版の表を読みます）。簡略化の表を直し、DEA がトポロジーを秘匿しないことと、その結果、網の中のノードの Diameter の名前が相手網に見えることを書きます。 | － |
| Book（`docs/book/{ja,en}/interconnect.md`、`sms.md`） | `interconnect.md` の「網をまたぐショートメッセージ」を、標準の経路で書き直します。番号の範囲から realm を作る判断、DEA の経路表、HSS が SRR を回す判断、MT Correlation ID を、判断する関数と試験に結び付けます。`sms.md` の、SRR が IP-SM-GW に回ることは、先に入れる別の作業で書き足してあるものとします。`design-sms-duplicates.md` は、中継のエージェントが送り直しをそのまま渡すことを、TFR の送り直しの説明に追加するかを見ます。図はデッキ `slides/decks/{en,ja}/10-interconnect.md` のシーンから描き直します。 | － |
| 用語集（`docs/glossary.md`） | DEA、DRA、MT Correlation ID、SMS Router、Route-Record を追加します。 | － |
| 設計の記録と調査の記録 | [sms.md](sms.md) の「SC」と「HSS の S6c の作り」の行、[interconnect.md](../background/interconnect.md) の「網をまたぐ SMS」の節を直します。 | － |

## 簡略化すること

どれも「省く」もので、違う動きに変えるものではありません。コードの `SIMPLIFIED:` と、手順書の簡略化の表に書きます。

| 省くこと | 理由 | 根拠 |
| --- | --- | --- |
| 番号ポータビリティ。番号の範囲は設定の表で、移転した番号を引くデータベースは持ちません | 2 つの網の番号は重ならず、移転のシナリオを作らないため | TS 29.338 5.3.1.1.2 NOTE 2、GSMA NG.111 v4.0 2.4 |
| MAP への切り替え（IWF）。MCC と MNC を得られない番号は、SC が断ります | MAP を作らないため | TS 29.338 5.3.1.1.2 |
| HSS が複数あるときのユーザの識別子から HSS を探す仕組み（SLF にあたるもの） | HSS の台はすべての加入者を持つサーバーファームで、どの台も答えられるため | TS 29.338 5.4 |
| DEA のトポロジーの秘匿。網の中のノードの Diameter の名前（SC の Origin-Host、SRA の Serving-Node の IP-SM-GW の名前、Route-Record）は、相手網に届きます。網の中のノードの IP アドレスは、DEA だけが網の境界に出るので届きません | リレーは Origin-Host を変えてはならず、名前を置き換える手順を決めた 3GPP の条項も無いため。置き換えるなら、このプロジェクトが手順を決めることになる | RFC 6733 6.3、IR.88 v28.0 3.1.3.2 |
| DEA のプロキシとしての働き（受け入れの制御、方針、AVP の検査、フィルタ） | 中継に要らないため | IR.88 v28.0 3.1.3.2 |
| DEA の次の宛先を NAPTR と SRV で探すこと | 網どうしは静的な設定を勧められているため | IR.88 v28.0 3.1.3.4 |
| 受信網での SM-RP-OA と送り元の網の照合（受信網が、SC のアドレスと送り元が同じ網かを確かめてよいとするもの） | 任意の確認で、この構成では送り元が DEA の相手に限られるため | TS 23.040 8.1.2、8.1.3（MAP の場合として書かれている） |
| ほかの網の IP-SM-GW の台の切り替え | SC はほかの網の台を知らないため。ショートメッセージは預かったまま次の再送か ALR を待つ | TS 29.338 6.2.2.3、RFC 6733 5.5.4 |
| Diameter の SCTP（網どうしも TCP） | 今の S6c と SGd と同じ | TS 29.338 4.6、IR.88 v28.0 3.1.2 |
| MSISDN の無い利用者の SIP の経路（6.3a、6.4a） | このプロジェクトの利用者はすべて MSISDN を持つため。作るなら別の作業にする（「決めたこと」の「今の SIP の経路を外す」） | TS 23.204 6.0a、TS 24.341 5.3.3.5 |

## 決めたこと

### HSS が SRR を IP-SM-GW に回す

HSS は、利用者の IP-SM-GW が登録されていれば、プロキシとして SRR を IP-SM-GW に回します。IP-SM-GW は、MT Correlation ID を作って IMSI との対応を保存先に置き、自分の名前と MT Correlation ID で答えます。HSS は、IP-SM-GW から来た SRR を回しません（6.4 NOTE 1）。

IP-SM-GW が回された SRR に答える前に HSS へ問い合わせるかは、標準の中で食い違っています。TS 29.338 5.2.1.4 と TS 23.204 6.4 step 3b は、IP-SM-GW がいつも自分の SRR を HSS に送るとします。TS 24.341 5.3.3.3 は、MSISDN に当たるパブリックユーザ識別子を知っていれば問い合わせずに自分のアドレスで答え、知らないときだけ HSS に問い合わせるとします。この作りは TS 24.341 5.3.3.3 に従います。IP-SM-GW 自身の手順の条項であり、この網の IP-SM-GW は登録のときに Sh で IMSI を読んで知っているからです。いつも問い合わせると、MSC も SGSN も持たないこの網の HSS は DIAMETER_ERROR_ABSENT_USER で答え、TS 29.338 5.2.1.3 によって MWD に SC を書きます。それを避けるには、IP-SM-GW から来た SRR では MWD を書かない、という条項に無い決まりを HSS に追加することになります。

その代わり、SC への SRA には MWD-Status が入りません。今の SC は、MWD-Status に印があるときだけ配達の成功を HSS に報告しています。そこで IP-SM-GW が、TFR を配り終えるたびに、成功を RDR で HSS に報告します（TS 23.204 6.5 step 7、HSS が IP-SM-GW からの報告を受けることは 5.3.2）。IP-SM-GW は HSS の印を知らないので、毎回送ります。

HSS が回す先の IP-SM-GW の台とつながっていないときは、S6c を名乗ってつながっている同じ網のほかの IP-SM-GW の台に回します。IP-SM-GW の状態は台のあいだで共有しているので、どの台も答えられます。RFC 6733 6.1 のとおり DIAMETER_UNABLE_TO_DELIVER で答えると、1 台がつながっていないだけでその利用者へのショートメッセージが届かなくなり、複数の台で動かす意味が薄れます。今の SC が同じ realm のほかの台に回しているのと同じ考えです。網の中の SMS の流れも変わるので、網間接続の切り替えより先に、別の Issue と PR で作ります。網間接続の作業は、この作りの上に積みます。

理由です。

- TS 29.338 5.3.1.1.3 は、IP-SM-GW が登録されていれば HSS が SRR を回すとします（shall）。TS 23.204 6.4 step 3a から 3c と 5.3.2、GSMA IR.92 v24.0 6.1 も同じ動きを求めます。今の HSS は自分で答えており、標準と違う動きです。
- 今の `SIMPLIFIED:` は、ホーム網を通す強制を行わないことを理由にしています。網をまたぐと、この強制が意味を持つ場面そのものになり、理由が当たりません。HSS が答えたままだと、受信者の IMSI が送信者の網に渡ります。TS 23.040 3.2.7a の NOTE は、MT Correlation ID でこれを避けるとしています。
- 網の中の SMS の手順書、Book、デッキ、`scripts/e2e-sms.sh` が変わる大きな変更です。網間接続より先に入れれば、網間接続の手順書を 1 回で書けます。

比べた案は、今のまま HSS が答えることです。変更は小さいのですが、上のとおり標準の shall と違うので採りません。

### 配達の結果を HSS に報告するノード

配達に失敗したら、IP-SM-GW が HSS に RDR を送り、自分の UNRI を立て、UE にまた届くようになったときの 1 回限りの通知を HSS に申し込みます（TS 23.204 6.5a step 17、18）。HSS は、SMS-GMSC から来た RDR の中身を無視します（6.5 step 8、6.5a step 19）。これも網の中の SMS の流れを変えるので、「HSS が SRR を IP-SM-GW に回す」と同じく、網間接続の切り替えより先に、網の中の SMS の作業として作ります。

理由です。

- TS 23.204 5.3.2 は、HSS が SMS-GMSC の代わりに IP-SM-GW から配達の報告を受けるとします。IP-SM-GW は、すべてのドメインで届かなかったことを知っているノードです（6.5a）。
- 今の作り（[sms.md](sms.md) の「失敗の報告を送らないこと」）は、IP-SM-GW が失敗を報告せず、HSS が SMS-GMSC の報告で MWD を書きます。網をまたぐと、HSS が中身を使う報告が、送信者の網の SC から来ることになります。
- IP-SM-GW が利用者を知っていて HSS に問い合わせないので、SC への SRA に MWD-Status は入りません。SC が MWD-Status を見て配達の成功を HSS に報告する今の作り（[sms.md](sms.md) の「配達の成功の報告」）の代わりに、IP-SM-GW が配り終えるたびに成功を RDR で報告します。

送信者の網の SC は、今までどおり TS 29.338 5.2.3.2 の条件で RDR を送ります。網をまたぐときは DEA を通って受信者の網の HSS に届き、HSS は中身を無視します。

比べた案は、今のまま SMS-GMSC の報告で HSS が MWD を書くことです。HSS に shall で無視させる報告を使うことになるので採りません。


### 受信者がほかの網だと SC が知る方法

SC の設定に、番号の範囲と、その範囲の網の MCC と MNC を書きます。SC は、先頭の桁の一致が最も長い項目を選び、自網でなければ TS 23.003 19.2 の realm を作ります。

理由は、TS 29.338 5.3.1.1.2 の「SMS-GMSC が MSISDN から MCC と MNC を得られる場合」そのものだからです。判断が SC の 1 つの関数に収まり、試験と Book で追えます。番号ポータビリティは扱わず、簡略化の表に書きます。

| 比べた案 | 採らなかった理由 |
| --- | --- |
| SC は自網の DEA に送り、DEA がプロキシとして番号から realm を入れる（5.3.1.1.2 のもう 1 つの形。NOTE 2 の番号ポータビリティのデータベースを DEA に置ける） | DEA が S6c を読むプロキシになり、Destination-Realm を書き換える。番号ポータビリティを扱わないこの構成では、リレーより大きい作りに見合う場面が無い |
| ENUM の結果のドメインから MCC と MNC を読む | ENUM は SIP の経路のためのもので、S6c の経路づけの標準の方法ではない |

### 網どうしの Diameter のつなぎ方

網ごとに DEA を 1 つ置き、RFC 6733 2.8.1 のリレーとして働かせます。2 つの DEA は `nni0` の上で直接つなぎます。

理由です。

- GSMA IR.88 v28.0 3.1.3.2 は、DEA を網に出入りする唯一の Diameter の地点とし、3.1.3.3 は DEA どうしを直接つなぐ形（Bilateral Transport only）を挙げます。
- `nni0` に出るのが IBCF、TrGW、DEA だけになり、網の中のノードが網をまたいで届かないという今の網間接続の構成の方針を保てます。
- リレーはアプリケーションを読まないので、S6c と SGd のどちらも同じ部品で中継できます。IR.88 3.1.3.2 も、外の網の相手には Relay の Application-Id を示すことを勧めます。

| 比べた案 | 採らなかった理由 |
| --- | --- |
| SC、HSS、IP-SM-GW を `nni0` につなぎ、相手網のノードと直接 Diameter をつなぐ | 網の中のノードが網の境界に出て、網の中の IP アドレスが相手網に届く。IR.88 が網の唯一の出入り口とする DEA と違う形になる |
| 網のあいだに 1 台の中継（IPX の Diameter のエージェントにあたる）を置く | IPX の役まで作ることになり、2 つの網では要らない |

### realm の名前

ノードの Origin-Realm は今の `ims.mnc<MNC>.mcc<MCC>.3gppnetwork.org` のままにします。HSS は `epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org` の realm も自分で処理する realm に持ち、DEA は相手網の両方の realm を相手網の DEA へ送ります。

理由は、設定の変更が小さく、S6c の網のあいだの経路づけには TS 23.003 19.2 の realm を使えるからです（TS 29.338 5.3.1.1.2、IR.88 v28.0 3.1.3.4）。

比べた案は、SMS のノード（SC、IP-SM-GW、HSS）の Origin-Realm を `epc.` にすることです。網のあいだに出る realm は 1 つになりますが、HSS は Cx と S6c を 1 つの Diameter のノードで話すので Origin-Realm を分けられず、IP-SM-GW の Sh にも影響するので採りません。

### 今の SIP の経路を外す

MSISDN のある利用者のショートメッセージを、SIP の MESSAGE で IBCF から相手網に送る経路を外しました。MSISDN の無い利用者の手順（TS 24.341 5.3.3.5）は、作るなら別の Issue にします。

理由です。

- MSISDN のある受信者を SIP で網のあいだに運ぶ手順は、標準にありません（TS 24.341 5.3.3.5.2 の手順 d）。残すと、標準に無い動きが残ります。
- 外せば、着信側の iFC の否定の条件と、相手網からの MESSAGE を受ける処理が要らなくなります。

ショートメッセージが IBCF を通る様子は見られなくなります。

| 比べた案 | 採らなかった理由 |
| --- | --- |
| MSISDN の無い利用者の手順として作り直す | dummy MSISDN、XML の本文、Feature-Caps、MSISDN-less correlation ID、HSS-ID が要り、MSISDN の無い利用者を UE と HSS に作る必要がある。網をまたぐ標準の経路とは別の主題 |
| 標準の経路を追加し、SIP の経路も残す | 標準に無い動きで、この設計が直す対象そのもの |

### DEA はトポロジーを秘匿しない

DEA は、網の中のノードの Diameter の名前を置き換えません。`scripts/e2e-interconnect.sh` の、相手網のホスト名がキャプチャに無いことの確認は、SIP に限ります。網の中の IP アドレスが相手網のキャプチャに無いことの確認は、Diameter を含むすべての信号で続けます。秘匿しないことは、省いたこととして手順書の簡略化の表と `SIMPLIFIED:` に書きます。

理由です。

- リレーは Origin-Host を変えてはなりません（RFC 6733 6.3）。SC の名前は相手網の HSS と IP-SM-GW に届き、SRA の Serving-Node の IP-SM-GW の名前は送信者の網に届きます。
- IR.88 v28.0 3.1.3.2 は DEA に秘匿を勧めますが、どの AVP をどう置き換えるかを決めた 3GPP の条項は見つかりませんでした。置き換えるなら、手順をこのプロジェクトが決めることになり、ALR の Destination-Host の名前を DEA が戻す仕組みも要ります。
- 網の境界での秘匿（THIG）は IBCF の SIP の手順で、SIP の確認はそのまま続けます。網の中の IP アドレスは、DEA だけが網の境界に出るので相手網に届きません。

比べた案は、DEA をプロキシにして名前を置き換えることです。上の理由で採りません。

### 取り決めに MESSAGE が無い場面

Compose の場面と `network-b-no-message.yaml` を外し、手順書と Book の食い違いの場面を 2 つにします。`internal/ibcf` の `TestMismatchedProfiles` の 405 は残します。

理由は、ショートメッセージが IBCF を通らなくなると、この場面を作る MESSAGE が網の中に無くなるためです。場面を残すためだけに MESSAGE を作ると、実際の網で起きない動きになります。

比べた案は、UE に page-mode の MESSAGE（`text/plain`）を送る命令を追加して場面を残すことです。UE に新しい機能が要り、IR.92 の UE の必須の要件でもないので採りません。

### SC のスタブ（`internal/sc`）

網をまたぐ部分（`SetPeerNetworks`、`peerUserOf`、`statusForwardedUnconfirmed`）だけを外し、スタブは残しました。

網間接続の構成がスタブを使わなくなると、Compose と Kubernetes のどの構成もスタブを使わず、使うのは `internal/ipsmgw` などの、IMS 全体を 1 つのプロセスで動かす試験だけになります。スタブを外して試験も `internal/smsc` で組む案は、使う場所の無い境界を残さずに済みますが、試験の作り直しが大きく、網をまたぐ SMS とは別の主題なので、この作業には入れません。

### HSS がほかの網の SC の名前を知る方法

HSS の設定の `service_centres` に、ほかの網の SC の番号、`hosts`、`realm` を書きます。

理由は、今の作りの延長で ALR の Destination-Host と Destination-Realm が決まり（TS 29.338 5.3.1.2）、事業者どうしが交換する接続の設定として扱えるためです。相手網の SC の台が変わると、こちらの設定も変えることになります。

比べた案は、RDR の Origin-Host と Origin-Realm から覚えることです。HSS が MWD を書く RDR は IP-SM-GW が送るので（「配達の結果を HSS に報告するノード」）、その Origin-Host は SC ではありません。SMS-GMSC と SMS-IWMSC が別のノードの網でも当たらないので採りません。

### DEA の保守と指標

DEA には指標（中継した要求と答えの数）だけを付け、保守用の API（運用から外す操作）はこの作業に入れません。

理由は、中継の動きを見せるのに要るのは指標で、保守の操作は、ほかの役割と同じ形で別の作業にできるためです。

### DEA が受ける相手

DEA は 2 つの側で待ち受けます。内側は `diameter` の節の `listen`（`ims0` の DEA のアドレス）で、網の中のノードを受けます。外側は `dea` の節の `external_listen`（`nni0` の DEA のアドレス）で、種類 `dea` の相手だけを受けます。外側が CER を受けるのは、Origin-Host が種類 `dea` の相手の `origin_host` で、接続の送信元が、その相手の `address` のホストが指すアドレスのときだけです。内側は、種類 `dea` の相手の Origin-Host を名乗る CER を断り、ほかの CER は前と同じく受けます。断る CER には DIAMETER_UNKNOWN_PEER の CEA を返し、接続を閉じます。どちらのリスナーにも `0.0.0.0` は使えず、2 つのアドレスは違うものにします。`internal/diameter` のサーバーには、CER を受けるかを尋ねる方針（`Admission`）を追加しました。方針を持たないサーバーの動きは変わりません。

CER の段階で相手を選ぶことは、基本のプロトコルの能力の交換の一部です。受けた接続に来る要求ごとの受け入れの制御（プロキシの働き。「簡略化すること」の表）とは別のもので、こちらは今までどおり省きます。

理由です。

- 前の作りでは、DEA は `0.0.0.0:3868` で待ち受け、どの CER も受けていました。コードから読むと、`nni0` の上のどのホストも、好きな Origin-Host を名乗って DEA-A に接続できます。網の中の SC の名前を先に名乗れば、本物の SC の接続は 2 本目として断られます（RFC 6733 5.6 の R-Reject）。
- RFC 6733 5.3 は、知らない相手の CER を受けるかを局所的な方針に任せています。断るときは、黙って捨てるか DIAMETER_UNKNOWN_PEER で答え、どちらでも接続を閉じます。知っている相手とは、相手の表（2.6）の静的な項目です。
- IR.88 v28.0 3.1.3.4 と 6.5.2.6 は、網どうしの相手を静的な設定にすることを勧めます。6.5.2.4 は、Bilateral の形では、送信元の IP アドレスが Origin-Realm と Origin-Host の示す網のものかを確かめ、CER の確認に失敗したら DIAMETER_UNKNOWN_PEER で答えるとしています。6.5.2.2 は、相手網のアドレスの範囲の代わりに、DEA の決まったアドレスを使ってよいとしています。
- 内側で網の中のノードを受け続けるのは、SC と IP-SM-GW が、DEA の設定に載らないまま DEA に接続するためです。網の中のノードの名前を DEA に持たせると、ノードを増やすたびに DEA の設定も変えることになります。

比べた案です。

| 案 | 採らなかった理由 |
| --- | --- |
| 待ち受けは 1 つのまま、送信元のアドレスで側を分ける | どのアドレスがどの網のものかを、DEA の設定に別に書くことになる。IBCF と同じく網ごとのアドレスで待ち受けるほうが、側の分かれ方が設定とキャプチャで同じに見える |
| 外側で Origin-Host だけを確かめる | 相手網の DEA がつながっていないあいだ、網のあいだのホストがその名前を名乗れる。IR.88 6.5.2.4 は送信元のアドレスも確かめるとしている |
| 断る CER に答えずに接続を閉じる | RFC 6733 5.3 は認めているが、IR.88 6.5.2.4 は DIAMETER_UNKNOWN_PEER で答えるとしている |
| 相手が接続してくるアドレスを、IBCF の `sources` のような別の項目に書く | この構成では、DEA が接続する名前のアドレスと、相手が接続してくるアドレスが同じなので、新しい項目が要らない。相手が別のアドレスから接続する網では、その項目が要る |

`scripts/e2e-interconnect.sh` は、`nni0` の上に DEA-B でないホストを 3 つ置き、DEA-A がそれぞれの CER を DIAMETER_UNKNOWN_PEER で断ることを、ログとキャプチャで確かめます。ホストは、DEA-A だけを相手に持つ役割 `dea` のノードで、第 3 の網の DEA、網 A の SC、DEA-B の名前を名乗ります。Diameter の CER を送るツールをイメージに追加せずに済むよう、`ims` をそのまま使います。

## 確かめること

作る前か、作る作業の中で確かめることです。

- **TTC の国内の標準。** 網どうしの SMS について、TTC に国内の標準があるかを確かめられませんでした。ttc.or.jp は 503 を返し、Internet Archive への接続も切られました。[profiles.md](../background/profiles.md) にある JJ-90.30 の記録には、ショートメッセージの項目がありません。読めるようになったら、国内の違いを接続先ごとの設定として加えられるかを見ます。
- **知らない利用者の SRR に HSS が何を答えるか。** IP-SM-GW が利用者を知らずに自分の SRR を送ったとき、CS と PS の serving node の無いこの構成の HSS は DIAMETER_ERROR_ABSENT_USER で答えます（TS 29.338 5.2.1.3）。問い合わせが届いた時点で UNRI が立っていなければ、その答えにも IMSI を入れます（Table 5.2.1.1-2。[sms.md](sms.md) の「不在の SRA の User-Name」）。IP-SM-GW はこの誤りを SC に返します。この場合の MWD の書き方は、「HSS が SRR を IP-SM-GW に回す」の作業で、試験とともに確かめます。
- **1 回限りの通知の申し込み。** 「配達の結果を HSS に報告するノード」の作業で調べ、次のとおり決めました。
  - TS 23.204 V19.1.0 6.5a step 18 は、IP-SM-GW が UE にまた届くようになったときの 1 回限りの通知を HSS に申し込み、HSS が転送の層に、UE に届くようになったら知らせるよう指示するとします。6.5b step 2 は、HSS が MME などから UE に届くようになったと知らされたら（2b）、申し込んだ IP-SM-GW に知らせ（2c）、UE が IMS に登録していれば IP-SM-GW が Ready for SM を送る（2d）とします。5.3.2 は、配達の失敗のあとで UE に転送の層で届くようになったことを IP-SM-GW に知らせる機能を HSS に求めます。どれも、どのインタフェースのどの手順かは書いていません。
  - TS 29.328 V20.0.0 には、これに当たる手順があります。AS が Sh-Subs-Notif で UE reachability for IP（Data-Reference 25）を申し込むもので、Table 6.1.3.1 はこの申し込みに One-Time-Notification を必須とします。7.6.17 は、この情報が URRP-MME と URRP-SGSN の変化、つまり MME と SGSN からの UE の活動の知らせと、AMF で UE に届くようになったことを表すとします。変更履歴には「IP-SM-GW UE reachability handling over Sh」（CP-100033）があります。ただし、6.5a step 18 をこの手順で運ぶと書いた条項は見つけていないので、[確かめられなかった条項](../unverified-clauses.md)に記録しました。
  - この作りでは、申し込みを省きます。通知のもとになるのは MME、SGSN、AMF が HSS に伝える UE の活動ですが、このプロジェクトの EPC には HSS と話す MME が無く、申し込んでも通知は来ないためです。UE が IMS で戻ったことは、今までどおり reg イベントの購読と、利用者からの要求で IP-SM-GW が知ります（6.5b の、IP-SM-GW が自分で UE に届くと分かった場合）。省いたことは、`internal/ipsmgw/sgd.go` の `SIMPLIFIED:` と、SMS の手順書の簡略化の表に書きました。Sh の購読の手順そのものを省いていることは、`internal/sh` の `SIMPLIFIED:` にあります。
  - 比べた案は、申し込みと HSS の記録だけを作ることです。HSS が通知を送る場面がこの構成には無く、Sh の購読の手順（SNR と SNA、HSS が持つ購読の記録）を新しく作るのに見合わないので採りません。
- **go-diameter の振る舞い。** 中継のエージェントの作業で、試験を書いて確かめました（`internal/diameter/relay_test.go`）。結果は次のとおりで、作りはこれに合わせました。
  - 辞書に無い AVP は `datatype.Unknown` として残り、復号の誤りになりません。書き戻すと、元のバイト列と同じになります。
  - 辞書に無いアプリケーションのメッセージでは、基本の AVP（Destination-Realm、Route-Record など）も `datatype.Unknown` になります。そこで、経路の AVP を読む部品は `datatype.Unknown` のバイト列も DiameterIdentity として読みます。
  - 辞書にある AVP の中身が型に合わないと、go-diameter はメッセージと一緒に誤りを返します。今までは、どのノードもこれを読めないストリームとして扱い、接続を RST で切っていました。リレーのノードは、AVP の長さの合計がヘッダの Message Length と合うときだけ、このメッセージを受け取り、その AVP を届いたバイト列のまま送ります。ほかのノードは今までどおり接続を切ります。
  - AVP の Length がメッセージの終わりを越えるときと、AVP のヘッダが途中で切れているときも、go-diameter は同じ形の誤りを返します。このときはその AVP から後ろが読まれず、残りを送ると短い要求になります。リレーのノードはそうした要求に DIAMETER_INVALID_AVP_LENGTH で答え、その AVP のヘッダのコピーを Failed-AVP に入れます（RFC 6733 7.1.5、7.5）。答えのメッセージでこうなったときは、今までどおり接続を切ります。
  - `PeerGroup` は、Destination-Host のある要求をその名前の台にしか送っていませんでした。CEA で Relay の Application Id を示した相手にも送るようにしました（名前の台が組にあれば、その台が先です）。

## 作業の大きさと PR の分け方

合わせて、Go のコードが試験を含めて 5500 行から 7500 行、文書が英語と日本語で 2000 行から 3000 行の見込みです。そのうち、網の中の SMS の 2 つの作業（SRR を回すことと、IP-SM-GW の報告）が、Go で 2000 行ほど、文書で 800 行ほどです。どの PR も、その時点の構成のふるまいを変えないか、変えたふるまいの手順書を同じ PR に入れるので、CI を通せます。

1. **HSS が SRR を IP-SM-GW に回し、IP-SM-GW が MT Correlation ID で答える。** 網の中の SMS の作業で、別の Issue と PR にします。IP-SM-GW が配達の成功を RDR で報告することも入ります。網の中の SMS の流れが変わるので、SMS の手順書、Book、デッキ、`scripts/e2e-sms.sh` を同じ PR で直します。HSS のプロキシの働きに要る転送の部品（Route-Record と Hop-by-Hop Identifier の扱い）は、ここで `internal/diameter` に入れ、次の DEA でも使います。
2. **IP-SM-GW が配達の失敗を HSS に報告する。** 同じく網の中の SMS の作業です。IP-SM-GW の RDR と UNRI、1 回限りの通知の申し込み、HSS が SMS-GMSC の RDR の中身を無視することです。SMS の手順書、Book、デッキ、`scripts/e2e-sms.sh` を同じ PR で直します。SRR を回す作業と同じ Issue の 2 つ目の PR にするか、別の Issue にするかは、その Issue で決めます。
3. **Diameter の中継のエージェント。** `internal/diameter` のリレーの部品、役割 `dea`、設定、試験、指標です。どの構成もまだ使わないので、e2e は変わりません。
4. **SC の網の外への送り方。** 番号の範囲の設定、realm の作り方、DEA の組への S6c と TFR、DEA に開いた接続での ALR の受け取りです。設定に範囲が無ければ今までどおりなので、Compose の構成は変わりません。
5. **HSS の realm と、網の外の SC への ALR。** `epc.` の realm、`service_centres` のほかの網の SC、DEA が開いた接続での ALR です。
6. **網間接続の構成を標準の経路に切り替える。** `deploy/interconnect` の DEA と `sc-b`、設定、DNS、`scripts/e2e-interconnect.sh`（TP-ST 0、Diameter のキャプチャ、IP-SM-GW-B と SC-A の RDR と HSS-B の ALR の場面、ホスト名の確認を SIP に限ること）、網間接続の手順書と Book とデッキ、用語集、この記録と調査の記録の直しです。信号の流れが変わるので、手順書とシーケンス図を同じ PR に入れます。入りました。作る中で、次のことを決めました。
   - IP-SM-GW も種類 `dea` の相手を持てるようにしました。DEA が Destination-Host で TFR を届けるには、IP-SM-GW が DEA に接続を開いている必要があるためです。IP-SM-GW はこの接続で何も送りません。
   - e2e の「受信者が登録していないとき」の場面は、UE B1 が登録したまま 480 を返す形にしました。登録を解いた UE には、IP-SM-GW が HSS から登録を外すので、HSS が SRR を回さずに自分で DIAMETER_ERROR_ABSENT_USER を答えます。そのときは TFR が出ず、IP-SM-GW の RDR も SC の RDR も出ません。この場面で見せたい 2 つの RDR と、登録し直したあとの ALR が出るのは、IP-SM-GW が配達に失敗するときです（TS 23.204 6.5a）。UE B1 の 480 は、ショートメッセージが届かない UE について網が返す 480 の代わりです。S-CSCF は、利用者の contact に送れるものが残っていないときに 480 を返し（TS 24.229 5.4.3.3 の手順 10、`internal/scscf/session.go`）、P-CSCF は、contact に登録が無いときに 480 を返します（`internal/pcscf/session.go`）。IP-SM-GW には、どれも同じ 480 として届き、不在の加入者になります（`internal/ipsmgw/servicecentre.go` の `failedMessageOutcomes`）。MESSAGE を受け取ったうえでショートメッセージを断る UE は、delivery report の RP-ERROR で答えます。RP-Cause 22 ならメモリが一杯で、UE のメモリの通知で終わる別の場面になり（`scripts/e2e-sms.sh` の c）、ほかの原因なら不在ではない誤りで、ALR で終わりません。どちらでもこの場面にならないので、UE の 480 を使いました。UE B1 の受信の止め方と登録し直しは、`ue ctl` に追加した `sms-availability` と `register` で行います。
   - 2 つの網を 1 つのプロセスで動かす試験は、`internal/ipsmgw/othernetwork_test.go` に新しく置きました。`internal/ipsmgw` と `internal/sc` の `interconnect_test.go` は SIP の経路の部品を試すもので、SIP の経路を外す作業で、その部品と一緒に外しました。設定の組み合わせは、`internal/config/interconnect_test.go` の `TestInterconnectShortMessagesGoThroughTheDEAs` が 2 つの網のファイルを読んで確かめます。
   - プロファイル `network-b-no-message.yaml` とその場面は、この作業で外しました。ショートメッセージが IBCF を通らなくなると、場面を作る MESSAGE が無くなるためです。
   - 「簡略化すること」の表のうち、番号ポータビリティ、DEA のトポロジーの秘匿、DEA のプロキシの働き、DEA の静的な経路、ほかの網の IP-SM-GW の台の切り替えは、コードの `SIMPLIFIED:` と手順書の表にあります。MAP への切り替えは番号ポータビリティと同じ `SIMPLIFIED:` に入っています。SLF にあたる仕組み、Diameter の SCTP、SM-RP-OA の照合、MSISDN の無い利用者の SIP の経路の 4 つは、コードに `SIMPLIFIED:` が無く、手順書の表にもありません。
7. **今の SIP の経路を外す。** スタブの ENUM、IP-SM-GW の IBCF への送信と相手網からの MESSAGE を受ける処理、`ipsmgw.ibcf` の設定、着信側の iFC（Compose と Kubernetes のコピー）、`network-b-no-message.yaml` の場面と、その手順書と Book の記述です。網間接続の切り替えで使われなくなったものだけを外します。入りました。外す前に、どの部品もほかに呼ぶところが無いことを確かめました。作る中で、次のことを決めました。
   - 着信側の iFC を先に外し、続けて相手網からの MESSAGE を受ける処理を外しました。条件が無ければ、相手網からの MESSAGE は IP-SM-GW に届かないためです。IP-SM-GW は、網から MS の向きの RP-DATA を、着信側で届いたものも、UE からのものと同じく cause 98 の RP-ERROR で断ります。冗長構成の `deploy/redundancy/hss.yaml` にも同じ条件があったので、一緒に外しました。手順書、Book、デッキは、利用者に宛てた MESSAGE に一致する条件が無いことと、その理由（IP-SM-GW の MESSAGE が戻るループと、相手網からは SGd で届くこと。TS 23.218 5.2.3 NOTE 5）を説明する形にしました。
   - 送る側の部品（スタブの ENUM、IP-SM-GW の `exitIBCF` と `leaveThroughIBCF`、`Forwarded` と TP-ST 1、`ipsmgw.ibcf`）は、1 つの作業で外しました。スタブが相手網の利用者を見つけるのは `ipsmgw.ibcf` があるときだけで、`Forwarded` を TP-ST 1 にするのもスタブなので、別々に外すと、途中の段階に使われない部品が残るためです。設定は知らない項目を断るので、`ipsmgw.ibcf` を書いた設定は、読み込みで断られます。
   - ENUM のゾーン（網 A の `5.1.0.5.5.5.2.0.2.1.e164.arpa.zone`、網 B の `e164.arpa.zone`）は残しました。S-CSCF が相手網の番号への通話を IBCF に送るのに使うためです。外したのは、スタブが ENUM を引く処理だけです。
   - IBCF の MESSAGE の扱いと、取り決めの `methods.message` は残しました。MESSAGE は II-NNI の任意のメソッドです（TS 29.165 Table 6.1）。`internal/ibcf` の `TestMismatchedProfiles` の 405 も残しました。

この順に積みます。SC と HSS の作業は、中継のエージェントのあとで並べて進められます。

## 採らなかった案

論点ごとに比べた案は「決めたこと」にあります。ここには、論点の前に外した案を挙げます。

| 案 | 採らなかった理由 |
| --- | --- |
| MAP で網のあいだをつなぐ | GSMA NG.111 v4.0 7.1 のとおり今の網どうしの SMS の多くは MAP だが、MAP には TCAP、SCCP、M3UA、SCTP が要る。要件は SMS を Diameter（SGd と S6c）で運ぶことにしており、CS 網との接続は対象外 |
