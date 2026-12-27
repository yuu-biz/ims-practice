# VoLTE の呼の流れ

[English](../en/volte.md)

> この通話で着信側が 180 を返すのは、両端の音声用ベアラがそろってからです。

この手順書では、[UE が IMS に登録する流れを追う](registration.md) と [音声通話の流れを追う](call.md) のソフトフォンに、VoLTE の端末が加えるものを追います。アクセス網、sec-agree を伴う IMS-AKA、Rx でのポリシー制御と、VoLTE の端末がかける通話です。2 台の UE シミュレータが EPC のスタブに attach し、IMS-AKA で登録し、プリコンディションを使って AMR-WB で互いに通話します。PCRF はそれぞれの UE に音声用のベアラを作ります。最後に網が片方のベアラを解放し、P-CSCF が通話を終わらせます。

この手順書は次の版に沿っています。TS 24.229 V20.1.0、TS 29.214 V20.0.0 (Rx)、TS 29.213 (SDP から Rx への対応)、TS 24.301 V20.1.0 (EPS のメッセージ)、TS 26.114 V20.1.1 (メディアの扱い)、TS 33.203 V20.0.0 と TS 33.102 V19.1.0 (IMS-AKA)、TS 35.206 と TS 35.208 (MILENAGE)、RFC 3310 (Digest AKA)、RFC 3329 (sec-agree)、RFC 3312 (プリコンディション)、RFC 4867 (AMR のペイロード形式)、RFC 4028 (セッションタイマー)、GSMA IR.92 v24.0 です。以下の条項番号はこれらの版のものです。セキュリティのネゴシエーションで使う完全性アルゴリズム `hmac-sha2-256-128` と、TS 33.203 の Annex I にあるその鍵の導出方法は、TS 33.203 の Release 19 (V19.0.0) からあります。それより前の版には、どちらもありません。

## 始める前に

- [UE が IMS に登録する流れを追う](registration.md)、[音声通話の流れを追う](call.md)、[MMTel AS の付加サービス](mmtel.md) を読んでおくこと。この手順書はそこで説明したことをそのまま使います。I-CSCF と S-CSCF を通る REGISTER、通話の INVITE、PRACK、ACK、メディアの中継、MMTel AS が 1 つの通話から作る 3 つのダイアログです。
- 略語の説明は [用語集](../../glossary.md) にあります。
- [動かしてみる](#動かしてみる)より前の節にあるコマンド (`curl` や `docker compose`) は、その節の構成が動いていることを前提にしています。読みながら試すときは、先にその節で網を起動します。

## VoLTE の端末とソフトフォンの違い

ほかの手順書の UE はソフトフォンです。P-CSCF のアドレスは設定で与えられ、SIP Digest とパスワードで認証し、G.711 (PCMU) をオファーします。VoLTE の端末 (IR.92) は、次の 5 つの点で違います。

1. **アクセス網**: 端末はまず EPC に attach します。網は IP アドレス、P-CSCF のアドレス、SIP に使うデフォルトベアラを渡します。通話ごとに、音声用の 2 本目のベアラを作ります (IR.92 4.4)。
2. **IMS-AKA**: 端末は USIM の鍵を持っていることを、網は同じ鍵を持っていることを、互いに証明し (相互認証)、セキュリティアソシエーションをネゴシエーションします (TS 33.203 6.1.1、7)。パスワードはありません。既定では、両端はアソシエーションをネゴシエーションして保護ポートを使うところまでを行い、IPsec の ESP はかけません。そのため、登録した端末の SIP も、ソフトフォンのものと同じようにキャプチャで読めます。[ESP をかけた sec-agree](#esp-をかけた-sec-agree)で、実際の VoLTE の端末と同じように信号を保護できます。
3. **ポリシー制御**: P-CSCF は通話ごとに必要なメディアを Rx で PCRF に伝え、PCRF はアクセス網にそのリソースを確保させます (TS 29.214 4.4.1)。アクセス網がベアラを失うと PCRF が P-CSCF に通知し、P-CSCF が通話を終わらせます (TS 24.229 5.2.8.1.2、IR.92 2.4.2.3)。
4. **VoLTE の通話**: 着信側は、両方のベアラがそろうまで呼び出しを始めません (RFC 3312、IR.92 2.4.1)。音声は AMR-WB で (IR.92 3.2.1)、RTCP、telephone-event の DTMF、セッションタイマー、BYE の Reason が付きます。
5. **識別子**: 端末の SIM カードには USIM があり ISIM が無いので、端末は IMSI から識別子を作ります。網が規制する一時的なパブリックユーザ識別子で登録し、網が返す既定のパブリックユーザ識別子で通話します (「ISIM の無い端末の識別子」を参照)。

ソフトフォンはこれまでどおり動きます。EPC スタブを通らない UE については PCRF に IP-CAN セッションが無いので、P-CSCF はその UE をポリシー制御なしで扱います。

## 登場するノード

| ノード | アドレス | この手順書での役割 |
| --- | --- | --- |
| volte10 | 172.28.0.120 | 発信側。`tel:+12025550110`。加入者 10 で、USIM には MILENAGE のテストセット 1 (TS 35.208 4.3.1) の K と OPc がある。 |
| volte12 | 172.28.0.121 | 着信側。`tel:+12025550112`。加入者 12 で、テストセット 3 (4.3.3) の K と OPc を持つ。 |
| ue2 | 172.28.0.101 | ソフトフォンに近い UE。PCMU だけをオファーし、SIP Digest を使う。`tel:+12025550102`。 |
| SIPp | 172.28.0.102 | このプロジェクトの外で開発されたユーザーエージェント (SIP の試験ツール)。加入者 11 として IMS-AKA で登録する。 |
| EPC スタブと PCRF | 172.28.0.80 | 役割 `epc`。UE 向けの API を HTTP のポート 8080 で、PCRF を Diameter のポート 3868 で動かす (`pcrf.ims.mnc001.mcc001.3gppnetwork.org`)。 |
| P-CSCF | 172.28.0.40 | SIP の 5060 番と、IMS-AKA で登録する UE 向けの保護サーバーポート 5064 番。PCRF に対する Rx のクライアント。 |
| S-CSCF | 172.28.0.30 | IMS-AKA で認証を求める。 |
| HSS | 172.28.0.10 | 認証ベクトルを作る (MAR と MAA)。 |
| MMTel AS | 172.28.0.75 | [MMTel AS の付加サービス](mmtel.md) と同じく、すべての通話を処理する。 |
| メディアの中継ノード | 172.28.0.50 | RTP、RTCP、telephone-event を復号せずに中継する。 |
| ラボ | 172.28.0.60 | volte10 と volte12 を操作し、シーケンス図に Rx を出し、網側から手順を始める EPC スタブの API を、ホストから使えるように中継する。 |

volte10 と volte12 は `compose.yaml` のプロファイル `volte` のサービスです。鍵は `deploy/compose/hss.yaml` にあり、`deploy/compose/epc.yaml` が加入者ごとにコンテナのアドレスを割り当てています。

## アクセス網 (EPC スタブ)

### スタブが省くこと

実際の EPC では、UE、eNodeB、MME の間を NAS のメッセージが S1 で運ばれ、UE のパケットは GTP-U のトンネルで PDN GW に届きます。スタブはメッセージとその名前を残し、ほかを省きます。

- UE とスタブは TS 24.301 (8.2、8.3) の ESM と EMM のメッセージを、HTTP で JSON としてやり取りします。名前は仕様のとおりで、URL では小文字にしています。たとえば `POST /ues/001010000000010/attach-request` です。網から送るメッセージは、UE のイベントストリーム `GET /ues/<IMSI>/events` に Server-Sent Events で届きます。
- 加入者ごとに静的なアドレスがあり (TS 23.401 5.3.1.1)、コンテナは Docker のネットワークでそのアドレスをすでに持っています。トンネルは使わず、UE のパケットは P-CSCF と中継ノードにそのまま届きます。
- PCRF と PDN GW は Gx (TS 29.212) でやり取りする代わりに、役割 `epc` の中で PDN 接続の状態を共有します。
- 無線、NAS のセキュリティ、attach の認証はありません。ベアラは状態として記録するだけで、スタブは QoS を適用せず、パケットをベアラに振り分けることもしません。

`ue` コマンドは `-epc` にスタブの URL を渡すと attach します。IMSI は `-impi` のユーザー部です。

### attach

`scripts/e2e-volte.sh` を 1 回動かしたときのキャプチャです。

```text
#681  volte10 -> EPC  GET  /system-information                 the cell: MCC 001, MNC 01, TAC 1, ECI 257
#685  volte10 -> EPC  GET  /ues/001010000000010/events         the event stream stays open
#690  volte10 -> EPC  POST /ues/001010000000010/attach-request ATTACH REQUEST with a PDN CONNECTIVITY REQUEST for APN ims
#692  EPC -> volte10  200  ATTACH ACCEPT with ACTIVATE DEFAULT EPS BEARER CONTEXT REQUEST
#694  volte10 -> EPC  POST /ues/001010000000010/attach-complete
```

ATTACH ACCEPT は ESM のメッセージのコンテナに IMS の APN のデフォルトベアラを入れています。

```json
"esm_message_container": {
  "eps_bearer_identity": 5,
  "eps_qos": {"qci": 5},
  "access_point_name": "ims",
  "pdn_address": {"pdn_type_value": "IPv4", "ipv4_address": "172.28.0.120"},
  "protocol_configuration_options": {"containers": [{"id": "000CH", "contents": "172.28.0.40"}]}
}
```

- `eps_bearer_identity` は、UE のベアラを識別する番号 (EBI) です。ESM のメッセージはこの番号でベアラを指定します (TS 24.301)。EBI 5 のベアラがデフォルトベアラです。QCI は IMS の信号用の 5 です (IR.92 4.4.1、TS 23.203 6.1.7)。
- PDN のアドレスは加入者の静的なアドレスです。UE はこれが P-CSCF に届くときの自分のアドレスと同じかを確かめ、違えば止まります。
- プロトコル設定オプション (PCO) は、識別子 `000CH` のコンテナで P-CSCF のアドレスを運びます (TS 24.008 10.5.6.3)。これは TS 24.229 L.2.2.1 の方法 II で、IR.92 4.5 が求める方法です。一覧の先頭のアドレスがいちばん優先されます。UE は一覧を受け取りますが、使うのは先頭のアドレスだけです。PCO にはアドレスしか無いので、UE はそのアドレスのポート 5060 に送ります。

UE はセルの情報を P-Access-Network-Info にも書きます。`3GPP-E-UTRAN-FDD;utran-cell-id-3gpp=0010100010000101` は、MCC 001、MNC 01、16 進 4 桁の TAC、16 進 7 桁の ECI です (TS 24.229 7.2A.4.3、L.3.1.1)。

### ベアラ

音声用のベアラは、PCRF が通話のメディアを許可したときに、通話ごとに作られます (TS 24.229 L.2.2.5.1)。スタブはそれを UE のイベントストリームで送ります。

```text
event: ACTIVATE DEDICATED EPS BEARER CONTEXT REQUEST
data: {"eps_bearer_identity":6,"linked_eps_bearer_identity":5,
       "eps_qos":{"qci":1,"maximum_bit_rate_for_uplink":80,"maximum_bit_rate_for_downlink":41,
                  "guaranteed_bit_rate_for_uplink":80,"guaranteed_bit_rate_for_downlink":41},
       "tft":{"tft_operation_code":"create new TFT","packet_filters":[ ... RTP and RTCP to and from the relay ... ]}}
```

この例では音声用に割り当てられた EBI が 6、`linked_eps_bearer_identity` が指す既存のベアラが 5 です。5 が 6 に変わったわけではなく、SIP に使うベアラを残したまま音声用のベアラが加わります。

QCI 1 は、帯域を保証する (GBR) 会話音声用の QCI です (IR.92 4.4.2)。ビットレートの単位は kbit/s で、P-CSCF が求めた帯域から決まります。トラフィックフローテンプレート (TFT) には 4 つのパケットフィルタがあります。UE と、中継ノードのアクセス側のターミネーションとの間の RTP と RTCP を、それぞれ上りと下りで指定します。UE は `POST .../activate-dedicated-eps-bearer-context-accept` で応答し、このベアラを通話のリソースとして扱います (IR.92 2.4.3.1)。通話が終わると、ストリームに `DEACTIVATE EPS BEARER CONTEXT REQUEST` が届き、UE は `deactivate-eps-bearer-context-accept` で応答します。

## IMS-AKA の手順を順に追う

### 鍵

| ノード | 保持する値 | 設定の場所 |
| --- | --- | --- |
| volte10 の USIM | K、OPc、SQN_MS | `ue` コマンドの `-k`、`-opc`、`-sqn` (`compose.yaml`) |
| HSS | 同じ加入者の K、OPc、AMF、SQN_HE | `deploy/compose/hss.yaml` の加入者 10 の `aka:` |

K と OPc は MILENAGE のテストセット 1 の値です。OPc は事業者の OP と K から作ります (TS 35.206 4.1)。SIPp のように OP を渡すときは、`-opc` の代わりに `-op` を使います。共有するのはこれだけで、ほかの値は網と UE がそれぞれ、これらの値とランダムなチャレンジから計算します。

### シーケンス図

```text
#698  volte10:5060 -> P-CSCF:5060  REGISTER   Security-Client, Require: sec-agree, Authorization with no algorithm and an empty response
#709  P-CSCF -> I-CSCF             REGISTER   Authorization: ... integrity-protected="no"
#712  I-CSCF -> HSS                UAR / UAA
#721  I-CSCF -> S-CSCF             REGISTER
#724  S-CSCF -> HSS                MAR        SIP-Auth-Data-Item: SIP-Authentication-Scheme Digest-AKAv1-MD5
#726  HSS -> S-CSCF                MAA 2001   SIP-Authenticate (RAND, AUTN), SIP-Authorization (XRES), Confidentiality-Key, Integrity-Key
#727  S-CSCF -> I-CSCF             401        two WWW-Authenticate: the nonce, algorithm=AKAv2-SHA-256 then AKAv1-MD5, ik, ck
#734  I-CSCF -> P-CSCF             401
#737  P-CSCF:5060 -> volte10:5060  401        ik and ck taken out, Security-Server added
#740  volte10:5062 -> P-CSCF:5064  REGISTER   Security-Client, Security-Verify, Authorization with algorithm=AKAv2-SHA-256 and its response
#749  P-CSCF -> I-CSCF             REGISTER   Authorization: ... integrity-protected="yes"
#752  I-CSCF -> HSS                UAR / UAA
#760  I-CSCF -> S-CSCF             REGISTER
#764  S-CSCF -> HSS                SAR / SAA
#771  S-CSCF -> I-CSCF             200 OK
#776  I-CSCF -> P-CSCF             200 OK
#783  P-CSCF:5064 -> volte10:5062  200 OK
#786  P-CSCF -> PCRF               AAR        the signalling path of 172.28.0.120 (「Rx でのポリシー制御」を参照)
#793  PCRF -> P-CSCF               AAA 2001
```

1. **保護されていない REGISTER (#698)**: UE は最初の REGISTER を、自分のポート 5060 から P-CSCF のポート 5060 に送ります。そこへ送る REGISTER はこれだけです (TS 24.229 5.1.1.2.2)。`Require: sec-agree` と `Proxy-Require: sec-agree` を付け、自分のセキュリティアソシエーションを `Security-Client: ipsec-3gpp;alg=hmac-sha2-256-128;ealg=null;spi-c=...;spi-s=...;port-c=52975;port-s=5062` で提示します (RFC 3329 2.3.1、TS 33.203 Annex H)。Authorization の username にはプライベートユーザ識別子を入れ、nonce と response は空にします。algorithm は入れず、チャレンジが示すものの中から UE が選びます。
2. **P-CSCF が Security-Client を保存する (#709)**: P-CSCF は sec-agree を伴う Security-Client があることから、IMS-AKA を選びます (TS 24.229 5.2.2.1)。Security-Client を外して保存し、Authorization に `integrity-protected="no"` を入れます。この REGISTER はまだ保護されていないからです (5.2.2.2)。
3. **S-CSCF がベクトルを求める (#724)**: `integrity-protected="no"` は、IMS-AKA の最初の登録という意味です (5.4.1.1)。MAR は方式 `Digest-AKAv1-MD5` の項目を 1 つ求めます (TS 29.229 6.3.9)。この方式名は Digest AKA のどちらの版も指します。HSS が作るベクトルはどちらの版でも同じで、版で変わるのは、そのベクトルからパスワードを作る手順だけです (6.3.9 の NOTE 1)。
4. **HSS がベクトルを作る (#726)**: HSS は SQN_HE を進め、RAND を作り、MILENAGE で XRES、CK、IK、AUTN を計算します (TS 33.102 6.3.2、TS 35.206)。SIP-Authenticate は RAND と AUTN を並べた 32 オクテット、SIP-Authorization は XRES、Confidentiality-Key と Integrity-Key は CK と IK です (TS 29.228 6.3)。
5. **401 (#727)**: S-CSCF は RAND と AUTN を base64 にして nonce に入れ (RFC 3310 3.2)、IK と CK を P-CSCF 向けに `ik` と `ck` のパラメータに入れます (TS 24.229 5.4.1.2.1A)。WWW-Authenticate は提示する algorithm ごとに 1 つ入れ、優先する順に並べます。先に `algorithm=AKAv2-SHA-256`、次に後方互換のために残されている `algorithm=AKAv1-MD5` です (TS 33.203 6.1.1)。どちらも 1 つの認証ベクトルを指すので、nonce は同じです。Authorization でどちらかの algorithm を指定してきた REGISTER には、その 1 つだけを返します。AKAv1-MD5 にしか対応しない外部のユーザーエージェントは、この形で登録します (5.4.1.2.1A の項目 1 c)。UE の認証応答を確かめるために、RAND、XRES、IK、CK を保存します。
6. **P-CSCF が一時的なアソシエーションを作る (#737)**: P-CSCF は 401 から `ik` と `ck` を外します。鍵が UE まで運ばれることはありません。そのうえで自分のアソシエーションを `Security-Server: ipsec-3gpp;q=0.1;alg=hmac-sha2-256-128;ealg=null;spi-c=...;spi-s=...;port-c=50711;port-s=5064` で提示します (5.2.2.2、TS 33.203 7.2)。
7. **UE が網を確かめる (#740)**: USIM は AUTN の MAC を計算し、AUTN の中の MAC と比べます。一致すれば、網が K を持っていると分かります。SQN が、受け入れ済みの値より新しいことも確かめ (TS 33.102 6.3.3、C.2)、RES、CK、IK を計算します。
8. **アソシエーションを通る REGISTER (#740)**: UE は保護サーバーポート 5062 から、P-CSCF の保護サーバーポート 5064 に認証応答を送ります (TS 33.203 7.1)。UE が要求を保護サーバーポートから送るのは、ESP をかけない既定の構成での動作です。ESP をかけた構成では、要求は UE の保護クライアントポートから出ます ([ESP を使わない sec-agree](#esp-を使わない-sec-agree))。Security-Client をもう一度入れ、Security-Server を `Security-Verify` にコピーします。途中で強いアルゴリズムの提案が削除されていないか (ダウングレード攻撃) を、P-CSCF が確かめられるようにするためです (RFC 3329)。UE は、自分が対応する algorithm のうち 401 で最初に並んでいるチャレンジを選び、その algorithm を Authorization に書きます (TS 24.229 5.1.1.5.1)。ここでは `AKAv2-SHA-256` です。AKAv2-SHA-256 のパスワードは、`RES || IK || CK` を鍵にして文字列 `http-digest-akav2-password` の HMAC-SHA-256 を取り、base64 にした値です。Digest は SHA-256 なので、response は 16 進で 64 桁になり、UE が RES だけでなくセッション鍵も持っていることを示します (RFC 4169 2.1)。`AKAv1-MD5` では、パスワードは RES そのもので、Digest は MD5 です (RFC 3310 3.3)。
9. **P-CSCF がネゴシエーションの結果を確かめる (#749)**: REGISTER は UE のアドレスとポートから保護ポートに届き、Security-Verify は P-CSCF が送ったものと一致します。1300 バイトを超える REGISTER は TCP で別のポートから届きます。そのときは、P-CSCF は UE のポートを Via から取ります。P-CSCF は Authorization に `integrity-protected="yes"` を入れます。
10. **S-CSCF が RES を確かめる (#760、#764)**: S-CSCF は、UE が書いた algorithm のパスワードを認証ベクトルから作り、その Digest を計算して比べます。401 で提示していない algorithm の response は、403 で拒否します (TS 24.229 5.4.1.2.2、5.4.1.2.3A)。一致したので、SAR を送って UE を登録します。
11. **200 OK (#783)**: 200 はアソシエーションを通って戻り、アソシエーションはこれで確立します。有効期間は登録に合わせて決まります (5.2.2.2)。これ以降、UE はすべての要求をポート 5064 に送り、Route の P-CSCF の URI にもそのポートを書きます。P-CSCF は UE の 5062 番に送ります。P-CSCF が追加した Path も保護ポートを指します。
12. **信号の経路 (#786)**: UE が登録されると、P-CSCF は、UE が信号用のベアラを失ったときの通知を PCRF に要求します (TS 29.214 A.4)。TS 29.213 B.1 の流れのとおり、要求するのは最初の登録が成功したあとなので、認証に失敗した UE のために Rx のセッションを開くことはありません。200 OK とこの AAR のどちらを先に P-CSCF が送るかは決まっていません。

再登録と登録の解除は、新しいチャレンジなしにアソシエーションを通ります (TS 24.229 5.1.1.4.2、5.1.1.6.2)。登録の解除に 200 OK を返したあとも、P-CSCF はアソシエーションを 32 秒 (64×T1) 残します。登録の解除を通知する NOTIFY が、アソシエーションを通って UE に届くようにするためです。この NOTIFY の Record-Route は保護ポート 5064 を指します (TS 24.229 5.2.5.1 の項目 2、5.2.5.2、5.2.6.4.5)。

### 網が登録を終わらせたとき

S-CSCF は、自分から登録を終わらせることがあります。そのときは reg イベントの NOTIFY で、UE の contact を `terminated` にして通知します。S-CSCF は、同じ内容を、P-CSCF 自身の購読に対する NOTIFY でも P-CSCF に送ります。P-CSCF はその NOTIFY で、UE とのアソシエーションを終わらせ (TS 24.229 5.2.5.2)、信号の経路に使う Rx のセッションを解放します。アソシエーションは、UE への NOTIFY が届くあいだだけ残します。UE は、自分への NOTIFY を受けたら、自分のアソシエーションを消します (5.1.1.7)。`event="deactivated"` なら、UE は登録をやり直します (5.1.1.7)。アソシエーションはもう残っていないので、最初と同じように登録します。上の 1 から 12 がもう一度起き、AAR も新しく送られます。シーケンス図は、P-CSCF への NOTIFY と Rx のメッセージを省いています。

```text
 UE                         P-CSCF                     S-CSCF
 |                            |  NOTIFY                  |
 |  NOTIFY (to 5062)          |  event="deactivated"     |
 |<---------------------------|<-------------------------|
 |  200 OK                    |                          |
 |--------------------------->|------------------------->|
 |                            |                          |
 |  REGISTER from 5060 to 5060: empty nonce,             |
 |  no Security-Verify        |                          |
 |--------------------------->|------------------------->|
 |  401, a new Security-Server|                          |
 |<---------------------------|<-------------------------|
 |  REGISTER from 5062 to 5064|                          |
 |--------------------------->|------------------------->|
 |  200 OK                    |                          |
 |<---------------------------|<-------------------------|
 |  SUBSCRIBE (reg event)     |                          |
 |--------------------------->|------------------------->|
```

最初の REGISTER は保護されておらず、Authorization の nonce と response は空です。IMS-AKA の初期登録は、いつもこの形です (5.1.1.2.2)。S-CSCF は新しいベクトルでチャレンジを返し、P-CSCF は新しいアソシエーションを Security-Server で提示します。UE はそのアソシエーションを通して認証応答を返し、Security-Verify にその Security-Server をコピーします。REGISTER は、上のシーケンス図と同じく I-CSCF を通ります。200 OK のあと、UE は自分の登録状態をもう一度購読します (5.1.1.3)。

### 認証ベクトルを手で確かめる

計算に使う値はすべてキャプチャにあります。ここでは volte10 のある登録の値で示します。自分のキャプチャでは RAND も cnonce も違うので、その値に置き換えます。

- 401 の nonce は `sUr3Jqwn3AiGpqDGx4msLEZCHVKz2wAAlJATffjznNc=` です。`echo sUr3Jqwn3AiGpqDGx4msLEZCHVKz2wAAlJATffjznNc= | base64 -d | od -An -tx1` で、MAA の SIP-Authenticate と同じ 32 オクテットになります。前半が RAND の `b14af726ac27dc0886a6a0c6c789ac2c`、後半が AUTN の `46421d52b3db 0000 9490137df8f39cd7` です。
- AUTN は SQN ⊕ AK (6 オクテット)、AMF (2 オクテット)、MAC-A (8 オクテット) を並べたものです (TS 33.102 6.3.2)。AMF は hss.yaml でこの加入者に設定した `0000` です。SQN は AK との排他的論理和で秘匿されていて、AK は K と RAND からしか計算できません。この RAND では AK が `46421d52b3fa` なので、SQN は `000000000021` です。
- MAA の SIP-Authorization は XRES の `927f738d28dc1790` です。Confidentiality-Key と Integrity-Key は CK の `426e3860ff991cbdce252d8f4f855e83` と IK の `2a37b2d133a48ce4c44d33c8d20306d5` で、S-CSCF が出す 401 の `ck` と `ik` も同じ値です。
- 2 回目の REGISTER は `algorithm=AKAv2-SHA-256` なので、response は RFC 4169 2.1 のパスワードで計算した Digest です。パスワードは、`XRES || IK || CK` を鍵にした文字列 `http-digest-akav2-password` の HMAC-SHA-256 を base64 にした値で、Digest のハッシュは SHA-256 です。その REGISTER の値 (username、realm、nonce、nc、cnonce、qop、uri) を使うと、シェルで同じ response を計算できます。下の nc と cnonce は例の値です。

  ```sh
  user=001010000000010@ims.mnc001.mcc001.3gppnetwork.org
  realm=scscf.ims.mnc001.mcc001.3gppnetwork.org
  nonce=sUr3Jqwn3AiGpqDGx4msLEZCHVKz2wAAlJATffjznNc=
  xres=927f738d28dc1790
  ik=2a37b2d133a48ce4c44d33c8d20306d5
  ck=426e3860ff991cbdce252d8f4f855e83
  password=$(printf 'http-digest-akav2-password' |
    openssl dgst -sha256 -mac HMAC -macopt "hexkey:$xres$ik$ck" -binary | base64)
  echo "$password"   # MiSVTc03KvZ/I89LcpBiqj4dhonB2xvGG4KqOSKw8Jo=
  ha1=$(printf '%s:%s:%s' "$user" "$realm" "$password" | sha256sum | cut -d' ' -f1)
  ha2=$(printf 'REGISTER:sip:ims.mnc001.mcc001.3gppnetwork.org' | sha256sum | cut -d' ' -f1)
  printf '%s:%s:00000001:OPSWEFQXM5HAX4ZR:auth:%s' "$ha1" "$nonce" "$ha2" | sha256sum
  # cfd063bc7027416e5ecce467555e7542a8065341d98155fc233bd155489239da
  ```

  SIPp のように `algorithm=AKAv1-MD5` で認証応答を返す端末では、パスワードは XRES の 8 オクテットそのもので、Digest のハッシュは MD5 です (RFC 3310 3.3)。同じ値なら、`ha1` は `{ printf '%s:%s:' "$user" "$realm"; printf '\x92\x7f\x73\x8d\x28\xdc\x17\x90'; } | md5sum` の出力になり、`ha2` と response も `md5sum` で計算すると `3f158cbe664b17c52742ad50ff25d9f5` になります。

キャプチャの RAND はランダムなので、MILENAGE の出力は TS 35.208 の表の値になりません。表で確かめられるのは計算そのものです。加入者 10 の K と OPc はテストセット 1 と同じなので、そのテストセットの RAND、SQN、AMF を与えると、HSS のコードは TS 35.208 4.3.1 の出力をそのまま出します。

```sh
go test ./internal/aka -run TestAuthenticationVectorFromTestSet1 -v
go test ./internal/milenage -run TestConformanceTestSets -v   # all 20 sets of TS 35.208 4.3
```

### ESP を使わない sec-agree

標準では 401 のあとのメッセージをすべて IPsec の ESP で保護します。UE と P-CSCF の保護ポートの間に 2 組のセキュリティアソシエーションを作り、その鍵を IK と CK から導出します (TS 33.203 7.1)。このプロジェクトは既定では、アソシエーションをネゴシエーションし、IK と CK とともに P-CSCF の SA の表に保存し、保護ポートも使いますが、ESP はかけません。メッセージはアソシエーションのアドレスとポートから保護サーバーポートに届いたときに、保護されたものとみなします。Security-Client は `ealg=null` で、実際のパケットには暗号化も完全性保護もかかっていません。

このプロジェクトは既定では信号を暗号化しません。キャプチャで中身を読めるようにするためで、登録した VoLTE の UE の SIP も、ソフトフォンのものと同じように Wireshark で読めます。保護しない IMS-AKA は標準にありません。標準で IPsec を使わない構成は、TLS で保護した AKAv2-SHA-256 だけです (TS 24.229 4.2B.1)。そのため、これはこのプロジェクト独自の簡略化です。暗号化を null にした ESP なら、キャプチャの中身は同じように読めます。下の「ESP をかけた sec-agree」でその構成に切り替えられます。TLS はどちらの構成でも使いません。

ESP が無いので、実際の網と 2 つの点が違います。

- どちらの側も保護サーバーポートから送るので、保護クライアントポート (`port-c`) はネゴシエーションするだけで、使いません。
- TCP の要求は、接続ごとに変わるエフェメラルポートから届きます。VoLTE の INVITE は 1300 バイトより大きいので TCP で送られ (RFC 3261 18.1.1)、P-CSCF は TCP の要求の UE を Via の sent-by で識別します。認証応答を運ぶ REGISTER は 1300 バイト前後の大きさなので、TCP で送られるかどうかは SPI の桁数で変わります。TCP と UDP は同じアソシエーションを使うので (TS 33.203 7.1)、P-CSCF はこの REGISTER のアソシエーションも Via の sent-by で探します。この sent-by を認証するものは無いので、UE と同じ IP アドレスを持つホストなら、UE の保護サーバーポートを sent-by に書けます。ESP をかければ、送信元はアソシエーションで認証されます。

保護されたとみなすのは、保護サーバーポートに届いたメッセージだけです。そのため、確立したアソシエーションを持つ UE のアドレスとポートから REGISTER 以外の要求がポート 5060 に届いたら、その要求は保護されていません。P-CSCF はこの要求を破棄し、100 (Trying) も含めて何も返さず、どこにも転送しません。ログには `discarded an unprotected request from a UE with security associations` と書きます (TS 24.229 5.2.1 NOTE 8、TS 33.203 7.1)。

### ESP をかけた sec-agree

同じ網で、信号を実際に保護することもできます。完全性の保護は両端がネゴシエーションで決めたアルゴリズムで行い、暗号化は null にします。暗号化するかどうかを決めるのは P-CSCF です。ESP の完全性の保護は、TS 33.203 6.3 がどの場合にも求めています。一方、秘匿は P-CSCF のポリシーが求めるときにだけかけます (5.1.3 の項目 2、6.2)。`ealg=null` も、sec-agree が運ぶ値の 1 つです (Annex H)。つまり、暗号化を null にした網は実際の事業者も運用できる構成で、その SIP はそのまま読めます。下の[秘匿までかけた ESP](#秘匿までかけた-esp)では、秘匿までかけます。

ESP を有効にした構成で起動します。

```sh
docker compose -f compose.yaml -f deploy/esp/esp.yaml --profile volte up -d --build
```

この構成は、P-CSCF と 2 台の VoLTE の UE に NET_ADMIN と保護クライアントポートを与えます。P-CSCF では `sec_agree.esp.protected_client_port`、UE では `-port-c` です。どちらの端も、このポートを開いて自分の要求をそこから送り、認証を伴う登録のたびに 4 つのセキュリティアソシエーションをカーネルに入れます。カーネルは両端の保護ポート間のパケットを保護し、そこに ESP 無しで届いたパケットを破棄します。

ESP をかける UE は、自分が対応する暗号化アルゴリズムを提示します。TS 33.203 5.1.3 の項目 1 が、どの UE にもそう求めています。`Security-Client` には `ealg=aes-cbc` と `ealg=null` が並び、どちらにも同じ SPI と保護ポートが入ります。P-CSCF は自分のポリシーが許可するアルゴリズムを提示し、両端は P-CSCF の一覧のうち UE も提示している最初の組み合わせを選びます (7.2)。この構成は秘匿をかけないので、401 の `Security-Server` は `ealg=null` だけを `q=0.1` で示します。UE が何を提示していても、両端が作るのは暗号化を null にしたアソシエーションです。

コンテナは自分のカーネルを持ちません。エンジンが動くマシンのカーネルを使うので、セキュリティアソシエーションもそのカーネルに入り、アソシエーションを保持する Linux カーネルの XFRM と、その ESP への対応が必要です。たいていの Linux のカーネルには、どちらもあります。Windows でも、Docker Desktop が WSL2 をバックエンドにすると、エンジンは専用の Linux カーネルの上で動くので、やはりあります。ノードは NET_ADMIN で必要なものを読み込むので、手で用意するものはありません。カーネルにこれらが無い環境では、ノードはアソシエーションを入れられません。P-CSCF は `ip xfrm` のエラーを添えて `the store failed` をログに書き、REGISTER に 500 を返します。保護のない信号に切り替わることはなく、登録そのものが失敗します。

キャプチャでは、最初の REGISTER と 401、そしてほかのノードどうしのやり取りは今までどおりに見えます。登録した VoLTE の UE と P-CSCF の間には SIP が無くなり、`ESP (SPI=0x...)` だけが並びます。SPI は Security-Client と Security-Server に書かれていた値なので、どのパケットがどのアソシエーションを通ったかが分かります。ポートでも同じことが分かります。UE の要求は保護クライアントポート 5063 から P-CSCF の保護サーバーポート 5064 へ、その応答は逆向きに流れます。P-CSCF の要求は保護クライアントポート 5065 から UE の保護サーバーポート 5062 へ、その応答もまた逆向きです。

アソシエーションは各コンテナのカーネルの中にあり、UE が登録しているあいだ残ります。

```sh
docker compose exec pcscf ip xfrm state
docker compose exec pcscf ip xfrm policy
```

state の 1 つ 1 つがアソシエーションです。両端のアドレス、`proto esp` と SPI、`mode transport`、IK_ESP と完全性チェック値の長さ (128 ビット) を付けた完全性アルゴリズム、そして鍵が空の null 暗号が並びます。IK_ESP は IK そのものではありません。Annex I が、TS 33.220 Annex B.2.0 の鍵導出関数で CK と IK から作ります。policy は、アソシエーションを 1 組のポートに結び付けるもので、UDP と TCP に 1 つずつあります。2 つのトランスポートが同じアソシエーションを使うためです (TS 33.203 7.1)。ノードは、利用者がシェルから実行できるのと同じコマンドを実行します。次のブロックは `ip xfrm state` の出力ではなく、ノードがカーネルに入れるアソシエーションの 1 つを、`ip xfrm` のコマンドで書いたものです (`internal/ipsec/ipsec.go` の `Setup`)。

```sh
ip xfrm state add src 172.28.0.120 dst 172.28.0.40 proto esp spi 0x3b9b0ea3 \
  reqid 1000017571 mode transport replay-window 32 \
  auth-trunc 'hmac(sha256)' 0x<IK_ESP> 128 enc 'ecb(cipher_null)' ''
```

カーネルに有効期間は設定しません。TS 33.203 7.1 は、セキュリティアソシエーションの有効期間の管理を SIP のアプリケーションに任せています (7.4)。有効期間は、認証応答を待つあいだは認証を終えるのに必要な時間、200 (OK) で確立したあとは登録の残りの時間です。その時間が過ぎると P-CSCF と UE が消すので、応答しなくなった UE のアソシエーションは、登録が終わらなくても消えます。

ESP の中の SIP を読むには、完全性チェック値の長さを Wireshark に教えます。長さは完全性のアルゴリズムから決まります。**Edit > Preferences > Protocols > ESP** で **Attempt to detect/decode encrypted ESP payloads** にチェックを入れ、**ESP SAs** を開いて、次の 1 行を追加します。

| Protocol | Src IP | Dest IP | SPI | Encryption | Encryption Key | Authentication | Authentication Key |
| --- | --- | --- | --- | --- | --- | --- | --- |
| IPv4 | `*` | `*` | `*` | `NULL` | | `HMAC-SHA-256-128 [RFC4868]` | |

鍵はどちらも不要です。暗号化されていませんし、Wireshark は完全性を確かめないためです。同じ設定をコマンドで書くと、キャプチャの SIP はこう読めます。

```sh
tshark -r captures/ims-*.pcap -o esp.enable_encryption_decode:TRUE \
  -o 'uat:esp_sa:"IPv4","*","*","*","NULL","","HMAC-SHA-256-128 [RFC4868]",""' \
  -d tcp.port==5062,sip -d tcp.port==5064,sip \
  -Y 'esp && sip'
```

2 つの `-d` は、保護ポートを TCP の SIP として扱うためのものです。SIP はポート 5060 に登録されていて、それ以外のポートではヒューリスティックで判定しますが、ESP の中では判定に使える情報が減ります。Wireshark では、そのストリームのパケットを選んで **Decode As** するのと同じことです。

同じ画面には、行を追加せずに済む設定もあります。**Attempt to detect/decode NULL encrypted ESP payloads** (`esp.enable_null_encryption_decode_heuristic`) です。この設定は、完全性チェック値の長さを設定から読む代わりに自分で推定します。12、16、24、32 オクテットの順に試し、padding と次ヘッダが整う最初の長さを使います。キャプチャを 1 つ見るだけなら、これが一番早い方法です。上の表の行ではアルゴリズムを指定するので、長さは推定せずに決まります。e2e のスクリプトが表の行を使うのは、そのためです。

ESP をかけても、実際の網と 4 つの点が違います。1 つ目に、保護クライアントポートは、どちらの端でも設定に書いた 1 つのポートで、UE が変わっても認証をやり直しても同じです。TS 33.203 7.4.0 は、認証を伴う再登録のたびに変えることを求めています。2 つ目に、P-CSCF は、要求を受けたのと同じソケットからコアへ転送します。そのためコアには保護サーバーポートからの要求が届きますが、そのパケットを保護するアソシエーションはありません。P-CSCF 自身が UE に送る要求は保護クライアントポートから、それ以外は待ち受けているポートから出ます。3 つ目に、セキュリティアソシエーションは、それを作った 1 台の P-CSCF のカーネルにしかありません。SA の表は複数の P-CSCF で共有できますが、ある 1 台を通して登録した UE が別の 1 台に送ると、アソシエーションが無いものとして扱われ、登録をやり直します。4 つ目は、P-CSCF のコンテナを作り直したときの動作です。新しいコンテナのカーネルにはアソシエーションが 1 つも無く、P-CSCF は、共有した保存先の SA の表からそれを復元しません。UE が登録し直すまで、その UE には着信が届きません。

SA の表にある鍵だけでは、アソシエーションを元どおりに復元できません。アソシエーションはパケットの数も数えていて、TS 33.203 6.3 が両端で有効にするよう求めるリプレイ防止は、一度受けたシーケンス番号のパケットを破棄します (RFC 4303 3.4.3)。このカウンタはカーネルにしかありません。同じ鍵でアソシエーションを手で入れ直すと、P-CSCF はシーケンス番号を 1 から数え直し、UE は、最初に届いた INVITE を含む 8 個のパケットを、一度受けたものとして破棄しました。通話がつながるのは 18 秒遅れました。P-CSCF の側も、前に受けたパケットをもう一度受け入れるようになります。正しい番号から続けるには、パケットが通るたびにカウンタを保存先に書く必要があります。

### 秘匿までかけた ESP

信号を秘匿するかどうかを決めるのは P-CSCF です (TS 33.203 5.1.3 の項目 2)。ファイルを 1 つ重ねると、秘匿までかかります。

```sh
docker compose -f compose.yaml -f deploy/esp/esp.yaml \
  -f deploy/esp/encryption.yaml --profile volte up -d --build
```

上の構成から変わるのは 2 つで、どちらも P-CSCF です。`sec_agree.esp` に `confidentiality: true` が増えるので、P-CSCF は `ealg=aes-cbc` を `q=0.2` で、`ealg=null` を `q=0.1` で提示し、aes-cbc も提示した UE には AES-CBC を選びます (7.2)。もう 1 つは `wireshark_sa_file: /captures/esp_sa` で、この節の残りで扱う鍵のファイルです。そのために、キャプチャを置くディレクトリを P-CSCF にもマウントします。UE は何も変わりません。保護クライアントポートを持つ UE は、自分が対応する暗号化アルゴリズムをすでに提示しています。

鍵の長さが 128 ビットの AES-CBC は RFC 3602 の暗号化アルゴリズムで、その鍵は CK そのものです。CK がすでに 128 ビットなので、Annex I では鍵を拡張しません。完全性のアルゴリズムと IK_ESP は変わらないので、1 つのセキュリティアソシエーションが鍵を 2 つ持つようになります。

```sh
docker compose exec pcscf ip xfrm state
```

上と同じく、ノードがカーネルに入れるアソシエーションを `ip xfrm` のコマンドで書くと次のとおりです。変わるのは `enc` の部分だけです。

```sh
ip xfrm state add src 172.28.0.120 dst 172.28.0.40 proto esp spi 0x3b9b0ea3 \
  reqid 1000017571 mode transport replay-window 32 \
  auth-trunc 'hmac(sha256)' 0x<IK_ESP> 128 enc 'cbc(aes)' 0x<CK_ESP>
```

Annex H はほかに `aes-gcm` と `aes-gcm-us` の 2 つの暗号化アルゴリズムを挙げています。どちらも RFC 4106 の AES-GCM で、完全性チェック値は 16 オクテット、違うのは salt の作り方です。AES-GCM は完全性の保護も兼ねるので、`alg=null` と組み合わせ、別の完全性アルゴリズムは使いません。Annex H と Annex I は `aes-cbc` と `aes-gcm` を推奨していないと書いているので、ここで標準が推奨する暗号化アルゴリズムは、salt を一意にする AES-GCM だけです。

一方、同じ標準が参照する規定では、結論が異なります。TS 33.203 7.1 はどの暗号化アルゴリズムを使うかを TS 33.210 5.3.3 に委ねます。5.3.3 は RFC 8221 の適合条件に従うよう求めており、RFC 8221 では鍵の長さが 128 ビットの AES-CBC が、実装しなければならないアルゴリズムの 1 つです。RFC 8221 の 3 章は、手動の鍵設定 (manual keying) では、AES-GCM を含むカウンタモードのアルゴリズムを使ってはならないとしています。鍵交換のプロトコルが無いので、カウンタや nonce の再利用を防げないからです。そのうえで、手動の鍵設定に適した、実装しなければならない暗号化アルゴリズムは AES-CBC だけだと書いています。IMS-AKA のセキュリティアソシエーションは、認証で得た鍵を使う手動の鍵設定に当たります (Annex H)。`aes-gcm-us` の一意な salt は、3GPP によるこの危険への対策で、Annex I はアソシエーションごとに別の salt を作ります。

このプロジェクトが実装したのは AES-CBC です。RFC 8221 が実装を必須とし、手動の鍵設定でも使えるとしているアルゴリズムだからです。上の構成の完全性アルゴリズムとそのまま組み合わせられ、暗号化の鍵の導出も不要です。sec-agree では `aes-cbc` も指定できるので (Annex H)、事業者は AES-CBC の網も運用できます。

キャプチャでは、登録した VoLTE の UE と P-CSCF の間に読める SIP が無くなります。上の構成の設定では、もう SIP は見つかりません。完全性チェック値の長さは合っているのに、その下にあるのが暗号文だからです。平文のまま残るのは、最初の REGISTER とその 401、そしてほかのノードどうしのやり取りだけです。両端がどのアルゴリズムに決めたかは、その REGISTER と 401 の sec-agree に出ます。`Security-Client` と `Security-Server` の `ealg=aes-cbc` です。

鍵はキャプチャの中にありません。`ik` と `ck` を運ぶ 401 は P-CSCF より先には進まず、P-CSCF が応答から外してから UE に渡します。そもそも IK_ESP は、Annex I が鍵導出関数でそこから作る値です。そこで P-CSCF が鍵を書き出します。`wireshark_sa_file` を設定すると、認証ごとに 4 つのセキュリティアソシエーションをそのファイルに追加します。形式は Wireshark の ESP SAs の表に入れる行と同じで、キャプチャを読む人が鍵を入れるのはこの表です。

```sh
cat captures/esp_sa
```

```text
"IPv4","172.28.0.121","172.28.0.40","0x4ec1f1d4","AES-CBC [RFC3602]","0x<CK_ESP>","HMAC-SHA-256-128 [RFC4868]","0x<IK_ESP>"
"IPv4","172.28.0.40","172.28.0.121","0x94c0a72e","AES-CBC [RFC3602]","0x<CK_ESP>","HMAC-SHA-256-128 [RFC4868]","0x<IK_ESP>"
```

上は 1 回の認証で追加する 4 行のうち、最初の 2 行です。UE の保護クライアントポートから P-CSCF の保護サーバーポートへのアソシエーションと、その逆向きのアソシエーションです。残りの 2 行は、P-CSCF の保護クライアントポートと UE の保護サーバーポートのあいだの 2 つで、SPI が違います。1 行が 1 つのアソシエーションです。2 つのアドレス、SPI、暗号化アルゴリズムと CK_ESP、完全性のアルゴリズムと IK_ESP が並びます。1 回の認証で作る 4 つのアソシエーションは、どちらの鍵も同じで (TS 33.203 6.2、6.3)、アドレスと SPI だけが違います。このファイルからは何も消えません。キャプチャはアソシエーションより長く残るので、記録したすべての登録の行が残っていなければならないためです。

ファイルにある鍵はこの構成にいる試験用の加入者のものです。学習者がキャプチャを読めるように、平文で書いてあります。実際の加入者の網はこのようなファイルを書きません。だから P-CSCF が書くのは、構成がファイルを指定したときだけです。鍵のファイルは、キャプチャと同じディレクトリに置きます。鍵を読める人の範囲が、キャプチャを読める人の範囲と同じになります。

**Edit > Preferences > Protocols > ESP** で **Attempt to detect/decode encrypted ESP payloads** にチェックを入れ、**ESP SAs** を開いて、ファイルの行をアソシエーションごとに 1 行ずつ追加します。列はファイルの項目と同じ順です。コマンドラインでは 1 行が 1 つの `-o` になるので、ファイルの行の数だけ `-o` を並べると、2 台の UE の SIP を ESP から復号して読めます。

```sh
esp_sa=()
while IFS= read -r row; do esp_sa+=(-o "uat:esp_sa:$row"); done <captures/esp_sa
tshark -r captures/ims-*.pcap -o esp.enable_encryption_decode:TRUE "${esp_sa[@]}" \
  -d tcp.port==5062,sip -d tcp.port==5064,sip \
  -Y 'esp && sip'
```

暗号化しないときと同じく、2 つの `-d` は保護ポートの TCP を SIP として扱う指定です。

Wireshark は 1 つのパケットを、アドレスと SPI が合う最初の行で読みます。2 台の UE の行を並べても互いに影響せず、前の登録の行はどのパケットにも合わないだけです。アドレスや SPI を `*` にした行は、どのパケットにも合います。UE が 1 台なら動きますが、2 台目の UE のパケットには違う鍵が使われます。

### SIPp

SIPp は `images/softphone/sipp/register-aka.xml` のシナリオで、IMS-AKA で登録します。SIPp はすべてを 1 つのポート 5060 から送るので、そのポートが保護サーバーポートにもなります。SIPp 3.7 は K と OP を文字列のバイトとして受け取るので、加入者 11 の鍵は印字できる文字列の `ims-practice-K01` と `ims-practice-OP1` にしました。hss.yaml にはその 16 進と、その OP から MILENAGE で作った OPc を書いています。SIPp は RES と Digest を自分で計算するので、S-CSCF の計算を、このプロジェクトの外で書かれたコードの計算結果と比べられます。SIPp が対応するのは AKAv1-MD5 だけです。最初の REGISTER でその algorithm を指定するので、チャレンジもその 1 つになります。volte10 と volte12 は algorithm を指定せず、AKAv2-SHA-256 で認証応答を返します。

## ISIM の無い端末の識別子

volte10 と volte12 の SIM カードには USIM があり、ISIM はありません。USIM には IMSI と鍵があっても、IMS の識別子はありません。そこで端末は IMSI (ここでは 001010000000010) から識別子を作ります (TS 24.229 5.1.1.1A、TS 23.003 13.2、13.3、13.4B)。

| 識別子 | 値 | 現れる場所 |
| --- | --- | --- |
| ホーム網のドメイン | `ims.mnc001.mcc001.3gppnetwork.org` | REGISTER の Request-URI。 |
| プライベートユーザ識別子 (private user identity) | `001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | Authorization の `username` と、Cx の User-Name。 |
| 一時的なパブリックユーザ識別子 (temporary public user identity) | `sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | REGISTER の From と To、Cx の Public-Identity。ほかには現れない。 |

一時的なパブリックユーザ識別子には IMSI が入っているので、網の外には出しません。TS 23.228 E.3.1 は、運用者がこの識別子を規制 (barring) することを強く推奨しています。規制すると、この識別子は登録にだけ使われ、見えるのは CSCF と HSS だけになり、端末も利用者に見せません。この網の HSS はこの識別子を規制しています。`deploy/compose/hss.yaml` の加入では `barred_identities` に載せてあり、SAA のユーザープロファイルでは `<BarringIndication>` が付きます (TS 29.228 B.2.1)。同じ暗黙の登録セットには利用者の番号の識別子 `sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org` と `tel:+12025550110` があり、こちらは規制されていません。

それぞれのノードは次のように動作します。

1. **HSS**: 一時的な識別子の UAR は成功します。その暗黙の登録セットに、規制されていない識別子があるためです。規制された識別子しかないセットなら、DIAMETER_AUTHORIZATION_REJECTED を返します (TS 29.228 6.1.1.1 の手順 4)。
2. **登録のときの S-CSCF**: プロファイルの識別子のうち、規制されていない最初のものが既定のパブリックユーザ識別子です (TS 29.228 6.5.1.1)。200 OK の P-Associated-URI には規制されていない識別子だけを、既定の識別子を先頭にして並べます (TS 24.229 5.4.1.2.2F)。reg イベントでも、それらだけを通知します (5.4.2.1.2)。AS への第三者 REGISTER の To には、既定の識別子を入れます (5.4.1.7)。
3. **UE**: P-Associated-URI の最初の URI を、既定のパブリックユーザ識別子として保持します。登録した識別子はこの一覧に無いので、規制されたものとして扱います (5.1.1.2.1)。INVITE と MESSAGE の From には既定の識別子を書き、reg イベントもこの識別子で購読します (5.1.1.3)。端末の状態にも既定の識別子を表示します。登録を終えるまでは、識別子を何も表示しません。規制された一時的な識別子は、UE がだれにも見せないためです (5.1.1.1A)。それまでは、Ut の要求も送りません。Ut の要求には、既定の識別子を XUI として使うためです。
4. **P-CSCF**: UE の P-Preferred-Identity が P-Associated-URI のどれかと一致すれば、その識別子を、そうでなければ既定の識別子を P-Asserted-Identity に入れます (5.2.6.3.1)。UE シミュレータは P-Preferred-Identity を送らないので、P-Asserted-Identity は既定の識別子になります。
5. **ほかの要求での S-CSCF**: 規制された識別子が利用者 (served user) として発信する要求には 403 を (5.4.3.2 の手順 1)、規制された識別子宛ての要求には 404 を返します (5.4.3.3 の手順 1)。番号の識別子を Sh で HSS に問い合わせた AS にも、規制された識別子は返りません (TS 29.328 7.6.2)。

VoLTE の通話のキャプチャでは次のようになります。

```text
REGISTER  volte10 -> P-CSCF  To: <sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org>
200 OK    P-CSCF -> volte10  P-Associated-URI: <sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>
                             P-Associated-URI: <tel:+12025550110>
INVITE    volte10 -> P-CSCF  From: <sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>;tag=...
INVITE    P-CSCF -> S-CSCF   P-Asserted-Identity: <sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>
MESSAGE   volte10 -> P-CSCF  From: <sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>;tag=...
```

Wireshark のフィルタ `sip && !(sip.CSeq.method == "REGISTER") && frame contains "sip:001010000000010@ims"` に合うパケットはありません。Contact にも IMSI は入りません。`sip.Contact contains "001010000000010"` に合うパケットもありません。TS 24.229 5.1.1.2.1 の項目 c は、Contact の URI のユーザー部を、世界で一意で、私的な情報を明かさないものにするよう求めています。そこで UE はプライベートユーザ識別子から K を鍵にして導出した UUID をユーザー部に入れます。このプロジェクトのほかの UE も同じで、ソフトフォンはパスワードを鍵にします。ほかの手順書のソフトフォンには、SIM カードがそもそもありません。識別子は IMC に入っているのと同じように設定で与えられます (TS 24.229 5.1.1.1B.1)。ソフトフォンは規制されていないパブリックユーザ識別子を登録し、それをそのまま使います。

ENUM は VoLTE の UE の番号を、一時的な識別子ではなく番号の SIP URI に変えます。`tel:+12025550112` への通話が着信してよい識別子に届くようにするためです (`deploy/compose/dns/e164.arpa.zone`)。

## Rx でのポリシー制御

P-CSCF はポリシーと課金の制御のアプリケーション機能 (AF) で、アクセス網にどのメディアを通すかは PCRF が決めます (TS 29.214 4 章)。Rx のセッションは、それぞれ 1 つの Diameter セッションです。登録した UE ごとに信号の経路のセッションが 1 つ、通話ごとに両側のメディアのセッションが 1 つずつあります。

### 信号の経路

登録のすぐあとの AAR (#786) には Media-Component-Description が 1 つあります。Media-Component-Number は 0、Flow-Number も 0 で、`Flow-Usage` は AF_SIGNALLING です。`Specific-Action` は INDICATION_OF_LOSS_OF_BEARER (2) と INDICATION_OF_RELEASE_OF_BEARER (4) の 2 つで、`Framed-IP-Address` は 172.28.0.120 です (TS 29.214 4.4.5)。PCRF はこのアドレスで UE の IP-CAN セッションと結び付け、2001 で応答します。

ue2 や pjsua のように attach していない UE では、PCRF は IP-CAN セッションを見つけられず、Experimental-Result-Code の IP-CAN_SESSION_NOT_AVAILABLE (5065) で応答します。P-CSCF はその UE をポリシー制御なしで扱い、通話の AAR も送りません。そのため、ソフトフォンの登録でも、この AAR と 5065 がキャプチャに出ます。

200 OK はこの AAA が戻る前に UE へ送られます。そのため、登録したばかりの UE には、P-CSCF がその UE の IP-CAN セッションの有無を確認する前に通話が届き、UE が応答することもあります。AAA が来るまでは、P-CSCF はそうした通話でもメディアの AAR を送ります。PCRF は UE の IP-CAN セッションに結び付けるか、attach していない UE なら 5065 で応答します。5065 のときは、通話をポリシー制御なしで続けます。

### 通話のメディア

両側の P-CSCF は、通話の SDP のアンサーがそろうと AAR を送ります (TS 29.214 A.1)。着信側の P-CSCF は volte12 から 183 を受けたとき、発信側の P-CSCF は volte10 に向かう 183 を受けたときです。上の実行の、着信側の AAR (#1036) は次のとおりです。この AAR が[プリコンディション](#プリコンディション)のシーケンスのどこに入るかは、下のシーケンスの #1036 に示しています。

| AVP | 値 | 意味 |
| --- | --- | --- |
| `AF-Application-Identifier` | `urn:urn-7:3gpp-service.ims.icsi.mmtel` | サービス。S-CSCF が付けた P-Asserted-Service から取る。送るのは着信側の P-CSCF だけ (「このプロジェクトで簡略化していること」を参照)。 |
| `Media-Component-Description` | 番号 1 | 1 つ目の m= の行 (TS 29.213 6.2 Table 6.2.1)。 |
| `Media-Sub-Component` | フロー 1 と 2 | RTP と RTCP。それぞれに 2 つの `Flow-Description` がある。`permit in 17 from 172.28.0.121 to 172.28.0.50 40004` と `permit out 17 from 172.28.0.50 to 172.28.0.121 60734`。メディアのもう一方の端は中継ノード。 |
| `Media-Type` | `AUDIO` | |
| `Max-Requested-Bandwidth-UL` と `-DL` | 80000 と 41000 | オファーとアンサーの b=AS から決めた値。単位は bit/s。 |
| `RR-Bandwidth`、`RS-Bandwidth` | 4000、0 | b=RR と b=RS から。 |
| `Flow-Status` | `ENABLED` (2) | 方向の属性 sendrecv から。 |
| `Codec-Data` | `uplink offer m=audio ...` と `downlink answer m=audio ...` | オファーとアンサーの m= の行と属性。 |
| `Specific-Action` | 2、4、9 | ベアラの喪失と解放、リソースの割り当ての失敗の通知を要求する。 |
| `Service-Info-Status` | FINAL_SERVICE_INFORMATION | オファーだけでなくアンサーに基づいた情報。 |
| `Framed-IP-Address` | 172.28.0.121 | UE。PCRF はこれで IP-CAN セッションを見つける。 |
| `Rx-Request-Type` | INITIAL_REQUEST | 通話用の新しい Rx のセッション。 |

これらの AVP のもとにする `b=` の行は、`m=audio` の部分にあるものです。そこに無ければ、P-CSCF は最初の `m=` の行より前にある行を使います。この行はセッション全体に適用されます (RFC 3556 4 章)。

PCRF は音声を QCI 1 で許可し (TS 29.213 6.3、IR.92 4.4.2)、2001 で応答します。スタブはその応答を送ってから専用ベアラを作ります。AAA は PCC ルールを適用する前か、それと並行して返すものだからです (TS 29.214 4.4.1)。そのあと UPDATE や保留で新しい SDP のオファーとアンサーがあるたびに、同じセッションで `Rx-Request-Type: UPDATE_REQUEST` の AAR が送られます。保留中は、発信側の `Flow-Status` が `ENABLED-UPLINK` (0)、着信側が `ENABLED-DOWNLINK` (1) になります。

### 通話の終わり

BYE が通ると、両側の P-CSCF は STR で Rx のセッションを終えます。`Termination-Cause` は DIAMETER_LOGOUT です (TS 29.214 4.4.4)。PCRF は STA で応答し、スタブは DEACTIVATE EPS BEARER CONTEXT REQUEST でベアラを解放します。

### 網がベアラを解放する

スタブは、無線接続が切れたときと同じようにベアラを非活性化できます。網が始める EPS ベアラコンテキストの非活性化です (TS 24.301 6.4.4.2)。`/network-initiated/ues/<IMSI>/bearers/<EBI>` への DELETE でこの手順が始まります。`<EBI>` は解放するベアラの EBI です。[ベアラ](#ベアラ)の例では、音声用のベアラが 6 です。`/network-initiated/ues/<IMSI>/detach` への POST では、網が始める detach (5.5.2.3) が始まります。ラボの **Access network (EPC)** のパネルには、ベアラの隣と UE の隣に、それぞれを開始するボタンがあります ([ラボの手順書](lab.md) の「ベアラを解放し、UE を detach する」)。ラボは要求をそのまま EPC スタブに中継するので、[動かしてみる](#動かしてみる)の構成で volte10 と volte12 が通話しているあいだに、ホストから次のように操作することもできます。

```sh
curl http://localhost:8080/api/epc/ues/001010000000010                       # the bearers of volte10
curl -X DELETE http://localhost:8080/api/epc/network-initiated/ues/001010000000010/bearers/6    # deactivate the voice bearer
```

```text
#7775 Lab -> EPC        DELETE /network-initiated/ues/001010000000010/bearers/6
#7776 EPC -> volte10    DEACTIVATE EPS BEARER CONTEXT REQUEST (event stream)
#7778 PCRF -> P-CSCF    ASR   Abort-Cause BEARER_RELEASED (0)
#7785 P-CSCF -> PCRF    ASA 2001
#7787 P-CSCF -> PCRF    STR
#7804 P-CSCF -> S-CSCF  BYE   in volte10's name, Reason: SIP;cause=503;text="Service Unavailable"
#7806 P-CSCF -> volte10 BYE   Reason: SIP;cause=503
#7872 P-CSCF -> volte12 BYE   through the S-CSCF and the MMTel AS, with the same Reason
#7885 EPC -> volte12    DEACTIVATE EPS BEARER CONTEXT REQUEST
```

音声のベアラがセッションのメディアをすべて運んでいたので、PCRF は失ったフローを RAR で通知するのではなく ASR で Rx のセッション全体を終えます (TS 29.214 4.4.6.1、4.4.6.2)。P-CSCF は ASR に応答し、STR でセッションを終え、自分で通話を解放します。served user の名前で相手側に BYE を送り、このプロジェクトでは served user の UE にも BYE を送ります (TS 24.229 5.2.8.1.2、IR.92 2.4.2.3)。BYE は、P-CSCF が `Store` に保存したダイアログの情報 (Contact、タグ、CSeq、経路) から作ります。P-CSCF は 2 つの BYE に応答が来るまでダイアログを残し、その間にどちらかの側がダイアログの中で送った要求には、自分で 481 を返します (TS 24.229 5.2.8.1.3)。volte10 は自分では BYE を送りません。volte12 の通話が終わると、その P-CSCF が volte12 の Rx のセッションを終え、スタブが volte12 のベアラも解放します。

通話に応答する前にベアラを失うこともあります。そのとき P-CSCF は INVITE の処理を中止し、発信側に 500 を返し、着信側への INVITE を 503 を示す Reason 付きの CANCEL で取り消します (TS 24.229 5.2.8.1.1)。着信側が CANCEL を受け取る直前に 200 を返していると、200 と CANCEL が行き違いになります (RFC 3261 9.1)。発信側には 500 を返していてこの 200 は送れないので、P-CSCF が発信側の名前で、200 とその再送のそれぞれに ACK を送ります。そのあとで P-CSCF は上と同じ形の BYE を着信側に送り、200 で確立したダイアログを解放します (5.2.8.1.2)。

## プリコンディション

VoLTE では、音声を流せる準備が整う前に相手の端末が呼び出しを始めないようにします。プリコンディションの仕組み (RFC 3312) では、両側が SDP で自分のリソースを確保したかを示し、着信側は必須のプリコンディションがすべて満たされてから呼び出しを始めます。IR.92 2.4.1 はこの仕組みを求め、状態の更新に UPDATE を使うよう求めています。INVITE は `Supported: 100rel, timer, 199, precondition` で、Require には入れません (TS 24.229 5.1.3.1)。

```text
#871  volte10 -> P-CSCF  INVITE       offer, curr:qos local none
#1026 P-CSCF -> volte12  INVITE       through the S-CSCFs and the MMTel AS of each user
#1030 volte12 -> P-CSCF  183          Require: 100rel, precondition; answer, conf:qos remote sendrecv
#1036 P-CSCF -> PCRF     AAR          volte12's media; the stub sets up volte12's bearer (#1040, #1046)
#1083 P-CSCF -> PCRF     AAR          volte10's media; the stub sets up volte10's bearer (#1087, #1089)
#1094 P-CSCF -> volte10  183
#1099 volte10 -> P-CSCF  PRACK        and its 200 (#1120)
#1126 volte10 -> P-CSCF  UPDATE       curr:qos local sendrecv
#1212 P-CSCF -> volte12  UPDATE
#1216 volte12 -> P-CSCF  200 (UPDATE) curr:qos local sendrecv, curr:qos remote sendrecv
#1219 volte12 -> P-CSCF  180          only now: every mandatory precondition is met
#1370 volte12 -> P-CSCF  200 (INVITE)
#1429 P-CSCF -> volte10  200 (INVITE) and the ACK (#1432)
```

SDP ごとのプリコンディションの行です。どの行もその SDP を送った側から見た値です (local は送った側の区間です)。

| 段階 | 送った側 | `curr:qos local` | `curr:qos remote` | `des:qos` | `conf:qos` |
| --- | --- | --- | --- | --- | --- |
| INVITE | volte10 | none | none | mandatory local sendrecv、optional remote sendrecv | |
| 183 | volte12 | none | none | mandatory local sendrecv、mandatory remote sendrecv | remote sendrecv |
| UPDATE | volte10 | sendrecv | none | mandatory local sendrecv、mandatory remote sendrecv | |
| UPDATE への 200 | volte12 | sendrecv | sendrecv | mandatory local sendrecv、mandatory remote sendrecv | |

- 発信側は segmented status type を使います。示せるのは自分の区間のリソースを確保したかどうかだけです (TS 24.229 6.1.2)。
- 着信側は 183 で、発信側の区間の strength を mandatory に上げ、`conf:qos remote sendrecv` で、発信側のリソースがそろったことの通知を求めます (RFC 3312 7 章)。
- UE は通話のメディアを TFT に含む専用ベアラを受けると、自分のリソースを確保したものとみなします (TS 24.229 L.2.2.5.1B、IR.92 2.4.3.1)。UPDATE は PRACK への 200 を受けてから送ります。
- 着信側は、必須のプリコンディションがすべて満たされるまで呼び出しを始めません (RFC 3312 6 章)。キャプチャでも、volte12 の 180 は UPDATE への 200 のあとです。発信側では、180 が UPDATE への 200 より先に届くことがあります。P-CSCF が、新しいアンサーの AAR に応答が返るまで、その 200 の転送を保留するためです。

ue2 のように EPC スタブを使わない UE は、最初からリソースがあるとみなし、`curr:qos local sendrecv` で応答します。`-no-preconditions` を付けた UE はこの仕組みを使いません。

## コーデック

### オファーとアンサー

```text
m=audio 53946 RTP/AVP 96 97 98 99 0 100 101
b=AS:80
b=RS:0
b=RR:4000
a=rtpmap:96 AMR-WB/16000/1
a=fmtp:96 mode-change-capability=2; max-red=0
a=rtpmap:97 AMR-WB/16000/1
a=fmtp:97 mode-change-capability=2; max-red=0; octet-align=1
a=rtpmap:98 AMR/8000/1
a=fmtp:98 mode-change-capability=2; max-red=0
a=rtpmap:99 AMR/8000/1
a=fmtp:99 mode-change-capability=2; max-red=0; octet-align=1
a=rtpmap:0 PCMU/8000
a=rtpmap:100 telephone-event/16000
a=fmtp:100 0-15
a=rtpmap:101 telephone-event/8000
a=fmtp:101 0-15
a=ptime:20
a=maxptime:240
```

- AMR-WB を先に、次に AMR を、それぞれ RFC 4867 の 2 つのペイロード形式で並べます。IR.92 3.2.5 が発信側に優先するよう求める bandwidth-efficient (96、98) と、octet-aligned (97、99) です。mode-set は付けないので、すべてのモードを使えます (IR.92 2.4.3.2)。
- PCMU はソフトフォンと、日本の網間接続の標準 TTC JJ-90.30 ([網間接続の手順書](interconnect.md)) のために最後に残しています。そのため b=AS はヘッダを含めた PCMU の帯域の 80 kbit/s になり、P-CSCF が PCRF に求める上りの帯域もこの値になります。
- telephone-event は音声のコーデックそれぞれのクロックで入れます (TS 26.114 Annex G)。
- b=RS:0 と b=RR:4000 は送信者と受信者の RTCP の帯域です。単位は bit/s です (RFC 3556 2 章)。UE は報告の間隔をこれから計算し (RFC 3550 6.3.1)、5 秒より短くはしません。両方が 0 なら RTCP を送りません (IR.92 3.2.4)。RTP を送っていないあいだの UE が使える帯域は b=RR だけです。そのため b=RR が 0 なら、受信だけをしている UE は RTCP を送らず、通話の終わりの BYE も送りません (RFC 3556 2 章、RFC 3550 6.3.7)。b=RS が 0 でも、RTP を送っている UE は RTCP を送ります。このときは、受信者と同じく b=RR の帯域を分け合って使います (RFC 3556 2 章)。最初の `m=` の行より前にある `b=RS` と `b=RR` の行は、このストリームにも適用されます。`m=audio` の部分に同じ行があれば、そちらが優先されます (RFC 3556 4 章)。

volte12 は `m=audio 60734 RTP/AVP 96 100` のアンサーを返します。bandwidth-efficient の AMR-WB と telephone-event/16000 で、`b=AS:41` です。PCMU にしか対応しない ue2 は `m=audio ... RTP/AVP 0 101` のアンサーを返し、VoLTE の UE はそのあと PCMU で通話します (並びは `ue -codecs` で変えられます)。

### フレーム

UE は AMR の符号化も復号もしません。RFC 4867 5 章の格納形式で用意したフレームを送ります。`internal/ue/speech` に組み込んだ試験音 (cgo を使うツール `tools/amrgen` で作ったもので、製品のビルドには入りません) か、`-amr-in` で渡したファイルです。RTP のパケット化は UE が自分で行います。

```text
Adaptive Multi-Rate
    [Payload decoded as: RFC 3267 bandwidth-efficient mode (1)]
    1111 .... = CMR: No mode request (15)
    .... 0... = F bit: Last frame in this payload
    .... .100  0... .... = FT bits: AMR-WB 23.85 kbit/s (8) / Frame OK
    .1.. .... = Q bit: Ok
```

1 つのパケットに 20 ms のフレームが 1 つ入ります。4 ビットのコーデックモード要求 (CMR)、F、FT、Q からなる目次 (ToC、Table of Contents) のエントリ、音声のビットの順です (RFC 4867 4.3)。受けた側は `-received-out` で、受け取ったフレームを格納形式に戻して書き出します。送った側が `-sent-out` で書いたものとビット単位で比べられ、e2e のスクリプトがその比較をしています。

### 通話の音声を聞く

ここには音声を復号するものがありません。UE はフレームを運ぶだけで、音にするのは手元のマシンの再生ソフトです。その再生ソフトは FFmpeg です。AMR と AMR-WB のデコーダを内蔵し、`ffplay` も含みます。入れるかどうかは学習者が決めます。このプロジェクトは FFmpeg を同梱も取得もせず、コンテナの中では音声を復号しません。

下の 3 つのやり方は、どれもこの手順書の網が動いていること (`docker compose up -d --build`) が前提です。そして、どれか 1 つだけを動かします。`volte` プロファイルの UE と、`docker compose run` で 1 回だけ動かす UE は、volte10 と volte12 のアドレスを共有するためです。

**手元のマシンで聞く。** まず `volte` プロファイルの volte12 を起動します。この UE は着信を待ち、自分で応答します。次に UE を手元のマシン向けにビルドし、コンテナとは別に、手元のマシンの上で実行します。手元の UE が使う、ホストに公開された P-CSCF と中継ノードのポートは、[音声通話の流れを追う](call.md) の「自分のマシンから話す」にあります。`-codecs` で AMR-WB を求めます (`-epc` の無い UE は自分からは AMR-WB をオファーしません)。`-play` を付けると、受け取った音声をその場で再生します。

```sh
docker compose --profile volte up -d --no-deps volte12
go build -o ue ./cmd/ue
./ue call -pcscf 127.0.0.1:5060 -listen 127.0.0.1:0 -media-listen 127.0.0.1:0 \
  -codecs AMR-WB,AMR,PCMU -play tel:+12025550112
```

`go build` は手元の Go でビルドします。`go.mod` に書いたバージョンの Go が無くても、`GOTOOLCHAIN=auto` ならそのバージョンをダウンロードします。Go を入れずにコンテナでビルドするときは、手元のマシンのオペレーティングシステムとアーキテクチャを `GOOS` と `GOARCH` で渡します。渡さないと Linux のバイナリになり、Mac や Windows では実行できません。たとえば Apple シリコンの Mac では次のようにします。Windows では `-e GOOS=windows -e GOARCH=amd64` で `ue.exe` を作ります (Git Bash では先頭に `MSYS_NO_PATHCONV=1` を付けます)。

```sh
docker run --rm -v "$PWD:/src" -w /src -e GOOS=darwin -e GOARCH=arm64 \
  golang:1.27.4-alpine go build -o ue ./cmd/ue
```

volte12 は AMR-WB で応答して試験音を流し、その音が聞こえます。UE は `ffplay` を自分で起動し、通話のコーデックに合ったオプションを渡して、通話のあいだフレームを書き込みます。`PATH` に無いときは `-player /path/to/ffplay` で場所を指定します。指定できるのは `ffplay` か、ffplay と同じオプションを受け付けるプログラムです。再生ソフトが無ければ、UE はそのことを 1 度だけログに出し、通話はそのまま続きます。再生ソフトが止まったときや、通話に追いつかなくなったときも同じです。

UE は AMR と AMR-WB のフレームを、パケットが届いたときではなく、時刻に合わせて書き込みます。最初のフレームを 60 ms 待たせ、そのあとは 20 ms ごとに 1 フレームを、RTP のタイムスタンプが示す位置の順に書き込みます (TS 26.114 8.2)。DTX を使う送信側は、無音のあいだ SID フレームを 160 ms ごとに送り、その間のパケットは送りません。タイムスタンプはそのあいだも時間の分だけ進みます (RFC 3550 5.1)。そこで UE は、ある位置の時刻が来てもフレームが届いていなければ、NO_DATA のフレームを書き込みます。これで、無音のあとの音声も、無音の前と同じ遅れで再生されます。

時刻に間に合わなかったフレームは、それより新しいフレームをまだ書き込んでいなければ、遅れて書き込みます。その遅れは次の無音の区間で NO_DATA のフレームを省いて取り戻します。

FFmpeg のデコーダは SID フレームから音を作らないので、`-play` は代わりに無音のフレームを再生ソフトに渡します。端末ならコンフォートノイズ (無音のあいだに流す小さな雑音) を作る区間が、ここでは無音になります。

**コンテナから聞く。** コンテナの中の UE には音を出す装置がありません。スピーカーは手元のマシンにあります。`-received-out -` は、通話のあいだストリームを標準出力へ書くので、手元の再生ソフトがパイプで読めます。プロファイルの UE が同じアドレスを使っているので、先に止めます。

```sh
docker compose --profile volte rm -sf volte10 volte12
```

1 つ目の端末で、volte12 に着信を待たせ、聞こえたものを再生ソフトに渡します。

```sh
docker compose run --rm -T --no-deps volte12 answer -epc http://172.28.0.80:8080 \
  -impi 001010000000012@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:001010000000012@ims.mnc001.mcc001.3gppnetwork.org \
  -k fec86ba6eb707ed08905757b1bb44b8f -opc 1006020f0a478bf6b699f15c062e42b3 \
  -received-out - | ffplay -nodisp -autoexit -i -
```

2 つ目の端末で、volte10 から volte12 を呼びます。volte10 は 3 秒間、試験音を流してから切断します。

```sh
docker compose run --rm --no-deps volte10 call -epc http://172.28.0.80:8080 \
  -impi 001010000000010@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org \
  -k 465b5ce8b199b49faa5f0a2ee238a6bc -opc cd63cb71954a9f4e48a5994e37a02baf \
  -tone 3s tel:+12025550112
```

`-T` は、Docker が疑似端末を割り当てないようにするものです。疑似端末を割り当てると、音声のバイトが書き換えられます。UE の JSON のログは標準エラー出力に移るので、パイプを通るのは音声だけです。再生ソフトは最初にストリームの中身を調べます。ffplay では 1 秒ほどかかり、その分だけ聞こえる音は通話より遅れます。再生ソフトを閉じても、止まるのは音だけで、通話は続きます。PCMU の通話では、ペイロードがそのまま流れるので、`ffplay -f mulaw -ar 8000 -ac 1 -i -` で再生できます。AMR と AMR-WB は、RFC 4867 5 章の格納形式を読める再生ソフトなら、ffplay でなくても再生できます。このストリームには、SID フレームが届いたまま入っています。そのため、DTX を使う通話が時間どおりに再生されるのは、SID フレームを復号できる再生ソフトだけです。ffplay は SID フレームを読み飛ばすので、ffplay でそうした通話を聞くときは `-play` を使います。

**通話のあとで聞く。** `-` の代わりにパスを渡すと、UE は通話が終わるときに録音をまとめて書きます。`scripts/e2e-volte.sh` は、volte10 が送ったものと volte12 が受け取ったものを `captures/` に残します。

```sh
ffplay captures/volte12-received.amr
ffmpeg -i captures/volte12-received.amr captures/volte12-received.wav
```

聞こえるのは、相手の UE が流した試験音か、相手に `-amr-in` で渡したファイルです。1 つも受け取らなかった通話では、ファイルはマジックナンバーだけになり、ストリームは空になります。マジックナンバーは最初のフレームと一緒に書き出すためです。保留や、試験音より長い通話のように、通話の中に音の無い区間があると、そこは NO_DATA のフレームとして格納され、録音の時間の進みが保たれます (RFC 4867 5.3)。AMR-WB のデコーダはこれを無音にしますが、FFmpeg にある狭帯域の AMR のデコーダは読み飛ばします。SID フレームはどちらのデコーダも読み飛ばします。そのため、音の無い区間がある AMR の通話と、DTX を使う通話のファイルは、再生すると通話より短くなります。より新しいフレームを再生ソフトに渡したあとで届いたフレームは、聞こえる音には入りません。通話が終わってから書くファイルには、正しい位置に入ります。通話の途中で送信元が変わって SSRC が別の値になると、タイムスタンプも別の値から始まります (RFC 3550 5.1)。新しい送信元のフレームは、その最初のパケットが届いた時刻の位置から格納します。

Wireshark はキャプチャの中のフレームを表示します。RTP を再生できるのは、使っている Wireshark のビルドが復号できるコーデックだけです (**Help > About Wireshark > Plugins** に一覧があります)。

### RTCP と DTMF

両方の UE は、RTCP の送信者レポート (RFC 3550 6.4.1) を、中継ノードを通して RTP の 1 つ上のポートに送ります (RFC 3550 11、IR.92 3.2.4)。DTMF の数字は RTP のストリームの中で telephone-event として送ります (RFC 4733)。1 つの数字は連続する複数のパケットで表し、最後の 3 つのパケットでは終わりを示す E ビットが 1 になります。中継ノードはそのまま渡します。

## セッションタイマー、Reason、early media

- **セッションタイマー**: INVITE には `Supported: timer` と `Session-Expires: 1800` があります (IR.92 2.2.8)。着信側の 200 には `Require: timer` と `Session-Expires: 1800;refresher=uac` があります (RFC 4028 9 章)。発信側は 900 秒ごとに UPDATE でセッションを更新し、更新が来なければどちらの側もセッションを終えます。
- **Reason**: UE の BYE には `Reason: RELEASE_CAUSE;cause=1;text="User ends call"` があります (TS 24.229 7.2A.18.11、IR.92 2.2.4)。メディアのベアラを失って終えた通話では cause が 3 になります。P-CSCF が送る BYE には `Reason: SIP;cause=503` があります。
- **early media**: INVITE には `P-Early-Media: supported` があります (RFC 5009、IR.92 2.2.7)。この手順書の通話では、着信者の volte12 にカスタム呼び出し音 (CAT) を設定していないので、180 は early media を認める `P-Early-Media` を伴わずに届きます。そのため 180 のあと、発信側の UE は自分で呼び出し音を鳴らし、そのことを状態に表示します。同じ網でも、MMTel AS が MRF の音声ガイダンスや CAT を流すときは、`P-Early-Media: sendonly` で early media を認めます ([mrf.md](mrf.md))。UE は 199 (RFC 6228) にも対応しています。199 は CFNR で MMTel AS が送ります ([mmtel.md](mmtel.md))。

## 保留、再開、DTMF

`scripts/e2e-volte.sh` がラボから操作する通話です。

```text
#4604 volte10 -> P-CSCF  INVITE      to volte12, set up as above
#5820 volte10 -> relay   telephone-event 1, end   ... then 5, 9 and # (event 11)
#5953 volte10 -> P-CSCF  re-INVITE   a=sendonly: on hold
#6003 volte12 -> P-CSCF  200         a=recvonly
#6151 volte10 -> P-CSCF  re-INVITE   a=sendrecv: resumed
#6201 volte12 -> P-CSCF  200         a=sendrecv
#6347 volte10 -> P-CSCF  BYE
```

re-INVITE は MMTel AS をそのまま通り (TS 24.610 4.5.2.1)、新しいアンサーのたびに両方の Rx のセッションが更新されます。

### 保留のアンサーが信頼性のある 183 で届くとき

re-INVITE は、ダイアログの中で送るほかの要求と同じく Supported に `100rel` を入れるので、相手は保留へのアンサーを 200 ではなく信頼性のある暫定応答で返すことがあります (RFC 3262 5)。UE は 183 にボディの無い PRACK を返し、183 が届くとすぐにそのアンサーを受け取ります。re-INVITE を終える 200 には SDP が無く、あってもアンサーとして扱いません (RFC 3261 13.2.1)。

```text
UE -> peer  re-INVITE      a=sendonly: on hold
peer -> UE  183            Require: 100rel, RSeq: 1; the answer, a=recvonly
UE -> peer  PRACK          RAck: the RSeq of the 183 and the CSeq of the re-INVITE; no body
peer -> UE  200 (PRACK)
peer -> UE  200 (INVITE)   no SDP: the 183 had the answer
UE -> peer  ACK
```

このような 183 のあとでも、re-INVITE が失敗することがあります。プリコンディションを使わないときは、183 のオファーとアンサーで相手のセッションはすでに変わっているので (RFC 6141 3.3)、両側のセッションの状態が一致しなくなります。UE は相手のメディアとその向きも含めて保留の前のセッションに戻り、そのセッションを新しい re-INVITE でオファーして、両側のセッションの状態を一致させます (RFC 6141 3.4)。

```text
UE -> peer  re-INVITE      a=sendonly: on hold
peer -> UE  183            Require: 100rel, RSeq: 1; the answer, a=recvonly
UE -> peer  PRACK
peer -> UE  200 (PRACK)
peer -> UE  500 (INVITE)
UE -> peer  ACK
UE -> peer  re-INVITE      a=sendrecv: the session before the hold
peer -> UE  200 (INVITE)   the answer, a=sendrecv
UE -> peer  ACK
```

プリコンディションを使うときは、183 のオファーとアンサーで新しいパラメータの準備が整うだけで、相手がそのパラメータでメディアを送ったときに使い始めたことになります (RFC 6141 3.3)。UE は re-INVITE の失敗を、相手が新しいパラメータを使わなかったものとみなします。メディアを見て確かめることはしません ([このプロジェクトで簡略化していること](call.md#このプロジェクトで簡略化していること))。UE は保留の前のセッションに戻り、新しい re-INVITE は送りません。P-CSCF も同じように扱います。メディア中継ノードを re-INVITE の前のセッションに戻し、そのセッションのメディアを PCRF にもう一度渡します ([相手がオファーを拒否したとき](call.md#相手がオファーを拒否したとき))。この網には信頼性のある 183 で re-INVITE に応答するノードが無いので、`scripts/e2e-volte.sh` のキャプチャにこのやり取りはありません。`internal/ue/holdprack_test.go` の試験では、試験のコードが相手の役をします。

## 動かしてみる

`scripts/e2e-volte.sh` は、この手順書の流れをすべて実行し、キャプチャで各メッセージを順に確かめます。キャプチャは `captures/` に、登録、通話、Rx、EPC スタブの API のフレームは `e2e-out/volte-ladder.txt` に、AMR-WB の録音は `captures/volte10-sent.amr` と `captures/volte12-received.amr` に、UE のログと、手元のマシンの UE が受け取った音声は `e2e-out/` に残ります。かかる時間は 2 分ほどです。

`scripts/e2e-esp.sh` は、UE と P-CSCF のあいだの信号に IPsec の ESP をかけて登録と通話を行い、キャプチャに加えてカーネルのセキュリティアソシエーションも確かめます。その構成を手で起動する方法と、取れたキャプチャの読み方は、[ESP をかけた sec-agree](#esp-をかけた-sec-agree)にあります。

`scripts/e2e-esp-encryption.sh` は、同じ流れを P-CSCF の秘匿のポリシーを追加した構成で実行します。アソシエーションが AES-CBC を使っていること、暗号化が null のときの設定ではキャプチャに SIP が見つからないこと、P-CSCF が書いた鍵で REGISTER と通話を復号できることを確かめます。その構成の起動とキャプチャの読み方は、[秘匿までかけた ESP](#秘匿までかけた-esp)にあります。

### ラボで

```sh
docker compose up -d --build
docker compose --profile volte up -d --no-deps volte10 volte12
```

`--no-deps` を付けるのは、UE が依存する P-CSCF や EPC などのノードを Compose に作り直させないためです。新しくビルドしたあとは、Compose がそれらのノードのイメージを変わったものとみなして作り直すことがあり、作り直したノードは Diameter の接続を失っています。

http://localhost:8080 を開きます。volte10 と volte12 のカードには、登録済みと表示されます。volte10 から `tel:+12025550112` に発信すると、volte12 は呼び出し時間のあとで自分で応答します。カードには保留、再開、DTMF のボタンがあり、通話のコーデックとプリコンディションの表が出ます。通話のシーケンス図には、P-CSCF の隣に PCRF の列があります。上の `curl` で音声のベアラを解放すると、P-CSCF が通話を終わらせるところを見られます。

### コマンドラインで

プロファイルの VoLTE の UE と単発のコマンドは、volte10 と volte12 のアドレスを共有します。先にプロファイルを止めてください (`docker compose --profile volte rm -sf volte10 volte12`)。そのあとで、volte12 に着信を待たせます。このコマンドは通話が終わるまで戻りません。

```sh
docker compose run --rm --no-deps volte12 answer -epc http://172.28.0.80:8080 \
  -impi 001010000000012@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:001010000000012@ims.mnc001.mcc001.3gppnetwork.org \
  -k fec86ba6eb707ed08905757b1bb44b8f -opc 1006020f0a478bf6b699f15c062e42b3 \
  -received-out /captures/volte12-received.amr
```

別の端末で、volte10 から volte12 に発信します。

```sh
docker compose run --rm --no-deps volte10 call -epc http://172.28.0.80:8080 \
  -impi 001010000000010@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org \
  -k 465b5ce8b199b49faa5f0a2ee238a6bc -opc cd63cb71954a9f4e48a5994e37a02baf \
  -sent-out /captures/volte10-sent.amr tel:+12025550112
```

VoLTE の UE に使うフラグです。

| フラグ | 意味 |
| --- | --- |
| `-epc URL` | 先に EPC スタブに attach し、P-CSCF のアドレスを PCO から取る。 |
| `-k`、`-opc` か `-op`、`-sqn` | SIP Digest の代わりに、これらの鍵で IMS-AKA を使う。 |
| `-port-s` | 保護サーバーポート。既定は 5062。 |
| `-codecs` | オファーする音声のコーデック。`AMR-WB,AMR,PCMU` のように書く。既定は、`-epc` があればすべて、無ければ PCMU。 |
| `-no-preconditions` | プリコンディションの仕組みを使わない。 |
| `-amr-in`、`-sent-out`、`-received-out` | AMR か AMR-WB のファイルを再生し、送ったフレームと受け取ったフレームをファイルに書き出す。`-received-out -` は、受け取ったフレームを通話の最中に標準出力へ書く。 |
| `-play`、`-player` | `-play` は、受け取った音声を通話の最中に手元の再生ソフトで再生する。`-player` は、再生に使うプログラムを指定する。 |

SIPp は IMS-AKA で登録し、登録を解除します。

```sh
docker compose --profile ue build softphone
docker compose run --rm --entrypoint sipp softphone -sf /etc/sipp/register-aka.xml -m 1 -t u1 -p 5060 172.28.0.40:5060
```

## キャプチャを開く

`captures/` の最新のファイルを Wireshark で開き、次の表示フィルタをかけます。

```text
(sip && !(sip.CSeq.method in {"SUBSCRIBE", "NOTIFY", "MESSAGE"})) || diameter.cmd.code in {265, 274, 275, 303} || (http && ip.addr == 172.28.0.80)
```

登録、通話、Rx、MAR と、EPC スタブの API が出ます。Wireshark は AMR-WB のフレームを、キャプチャにある SDP に従ってデコードします。ペイロードタイプ、AMR-WB であること、bandwidth-efficient であることは、rtpmap と fmtp の行から決まります。その SDP が無いときは、**Preferences > Protocols > AMR** で Wideband AMR とペイロード形式を選び、RTP のポートに **Decode As** を使います。**Telephony > VoIP Calls** は、ダイアログを 1 つずつ別の通話として並べます。

## Wireshark の表示フィルタ

| フィルタ | 表示される内容 |
| --- | --- |
| `sip.Security-Client \|\| sip.Security-Server \|\| sip.Security-Verify` | sec-agree のメッセージ。 |
| `sip.WWW-Authenticate contains "AKAv2-SHA-256" \|\| sip.WWW-Authenticate contains "AKAv1-MD5"` | IMS-AKA のチャレンジ。algorithm を指定しなかった UE への 401 には、どちらも 1 つずつ入っている。`contains "ck="` で、S-CSCF が P-CSCF に送る 401 が見つかる。 |
| `udp.port == 5064 \|\| tcp.port == 5064` | P-CSCF の保護サーバーポートを通るメッセージ。 |
| `diameter.3GPP-SIP-Authentication-Scheme == "Digest-AKAv1-MD5"` | IMS-AKA の MAR と MAA。 |
| `diameter.cmd.code in {265, 258, 274, 275}` | Rx。AAR と AAA、RAR と RAA、ASR と ASA、STR と STA。 |
| `diameter.Flow-Usage == 2` | 信号の経路の AAR。 |
| `diameter.Codec-Data` | 通話のメディアの AAR。 |
| `diameter.Experimental-Result-Code == 5065` | IP-CAN_SESSION_NOT_AVAILABLE。attach していない UE。 |
| `diameter.Abort-Cause` | PCRF の ASR。 |
| `http && ip.addr == 172.28.0.80` | EPC スタブの API。`frame contains "EPS BEARER CONTEXT"` でベアラのメッセージが見つかる。 |
| `sip.Require contains "precondition"` | プリコンディションの 183。`sdp.media_attr contains "qos"` でプリコンディションの行がすべて見つかる。 |
| `amr` | AMR と AMR-WB のフレーム。`amr.wb.cmr` と `amr.wb.toc.ft` は AMR-WB の CMR とフレームの種類。 |
| `rtcp`、`rtpevent` | RTCP と telephone-event。 |
| `sip.Session-Expires`、`sip.Reason` | セッションタイマーと、BYE や CANCEL の理由。 |

`scripts/e2e-volte.sh` は、この表のフィルタをすべて、このシナリオのキャプチャに適用します。フレームが 1 つも見つからないフィルタがあれば、試験は失敗します。

## コードの場所

| パッケージかファイル | 中身 |
| --- | --- |
| `internal/accessapi` | アクセス網のスタブ (EPC と 5GC) が、UE の側で共通に使う部分。JSON の要求、UE へのイベントストリーム、UE が使うクライアント。 |
| `internal/epc` | EPC スタブと PCRF。網が始める手順の経路 (`http.go`)、メッセージ (`api.go`)、PDN 接続とベアラ (`network.go`)、Rx (`pcrf.go`)。 |
| `internal/ue/access.go`、`access_epc.go` | UE の `AccessNetwork` と、スタブの API のクライアント。 |
| `internal/milenage`、`internal/aka` | MILENAGE (TS 35.206)、認証ベクトル、USIM の確認、再同期、RFC 3310 の Digest。 |
| `internal/hss`、`internal/cx` | 加入者の AKA の情報、MAR と MAA。 |
| `internal/scscf/aka.go` | S-CSCF の IMS-AKA のチャレンジと確認。 |
| `internal/pcscf/secagree.go` | P-CSCF の sec-agree と SA の表。 |
| `internal/ue/aka.go` | UE の USIM と、UE 側の sec-agree。 |
| `internal/policy`、`internal/rx` | P-CSCF のポリシー制御のインタフェース、TS 29.213 の SDP から Rx への対応、Rx のメッセージとクライアント。 |
| `internal/pcscf/policy.go`、`setup.go`、`session.go`、`release.go`、`dialog.go` | AF としての P-CSCF。信号の経路、通話の AAR、STR、保存したダイアログからの網による解放。 |
| `internal/precondition` | RFC 3312 のプリコンディションの表と、その SDP の属性。 |
| `internal/sdp` | VoLTE のオファーとアンサー。複数のコーデック、fmtp、メディアごとの b= の行。 |
| `internal/amr`、`internal/rtcp`、`internal/rtp` | RFC 4867 のペイロード形式と格納形式、RTCP、telephone-event。 |
| `internal/ue/session.go`、`call.go`、`media.go` | UE の VoLTE の通話。オファーとアンサー、プリコンディション、保留、DTMF、AMR、RTCP。 |
| `internal/sip` | UPDATE、re-INVITE、セッションタイマー、199、Reason と、MMTel AS が使う B2BUA の部品。 |
| `internal/lab/epc.go`、`causes.go` | ラボによるスタブの API の中継と、Rx のセッションと通話との結び付け。 |
| `internal/ue/volte_epc_test.go`、`volte_aka_test.go` | 1 つのプロセスの中で IMS 全体を通る VoLTE の通話。 |

## このプロジェクトで簡略化していること

各項目には、コードに `SIMPLIFIED:` のコメントがあります。`grep -rn "SIMPLIFIED:" internal cmd` ですべてを一覧できます。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| EPC スタブ、TS 24.301、TS 36.413 | NAS の符号化、S1-AP、無線が無い。メッセージは HTTP と JSON で、URL の IMSI が S1 の接続の代わりになる。セキュリティ、GUTI、トラッキングエリアの更新、網の側のタイマーも無い。 | 学習者が読むのは手順で、符号化ではない。 |
| EPC スタブ、TS 36.331 | システム情報は HTTP のリソースにした。 | それを報知する無線が無い。 |
| EPC スタブ、TS 23.401 5.3.1.1 | アドレスは加入者ごとの静的なもので、プールも GTP-U も SGi も無い。 | コンテナにそのアドレスを割り当ててあるので、パケットにトンネルは不要。 |
| EPC スタブ、TS 23.401 5.3.2.1 | attach に認証、NAS のセキュリティ、S6a が無く、ATTACH REJECT も送らない。扱う PDN 接続は、attach の中で確立する IMS の APN への接続だけ。実際の網は attach でどの APN も受け付け (IR.92 4.4.1 の Note 1)、ほかの APN で attach した UE は、あとから IMS の APN への PDN 接続を求める。 | スタブは設定にある IMSI だけを扱う。IMS の信号と音声に必要なのは、IMS の APN への PDN 接続だけ。 |
| EPC スタブ、TS 29.212 | Gx が無い。PCRF と PDN GW は `MemoryStore` の中の PDN 接続を共有する。 | スタブは両方の役割を持つ 1 つのノードなので、2 つは同じ `MemoryStore` を使い、あいだに網が無いため。 |
| EPC スタブ、ITU-T X.731 8.1.1.3 | `hss` と `epc` の役割を持つノードは、両方の役割で 1 つの Diameter のポートを共有する。HSS を運用から外すと、Rx で PCRF に接続する P-CSCF も拒否され、HSS が接続を閉じるときには、その Rx の接続も閉じる。`hss` と `sc` の役割を持つノードも、同じようにポートを共有する。 | HSS の管理上の状態 (administrative state) は、HSS のサービスだけを止めるべきもの。ノードは、すべての役割への接続を Diameter の 1 つのポートで受け付け、ドレインはそのポート全体に作用するため。このプロジェクトの構成では、これらの役割はどれも別々のノードで動く。 |
| EPC スタブ、TS 24.301 6.4.3、6.4.4.2 | PCC ルールが変わっても MODIFY EPS BEARER CONTEXT REQUEST を送らない。解放の要求を送った時点でベアラの状態を消し、T3495 も使わない。 | スタブは QoS を適用せず、UE にはベアラの有無だけが必要。 |
| PCRF、TS 29.213 6.3 | 許可するのは音声だけで、QCI は 1。保証ビットレートは最大ビットレートと同じで、RTCP の分は別にしない。 | この網の通話は音声のストリームが 1 本だけ。 |
| PCRF、TS 29.214 4.4.2、5.3.16 | どの AAR もサービスの情報をすべて含むとみなす。 | P-CSCF は毎回 SDP 全体から情報を作る。 |
| PCRF、TS 24.008 10.5.6.12 | アドレスのマスクに対応しない。マスクのある Flow-Description は FILTER_RESTRICTIONS で拒否する。 | スタブの TFT では、パケットフィルタが相手のアドレスをマスク無しで持つ。また、P-CSCF はホストのアドレスしか書かない。 |
| P-CSCF、TS 29.213 7.3.7 | DRA を使わず、設定した 1 つの PCRF に送る。 | PCRF は EPC スタブのもので、スタブは 1 つのノードとして動き、すべての UE の IP-CAN セッションを持つため。 |
| P-CSCF、RFC 6733 8.5.2 と 7.1.5 | Rx のクライアントは、読める RAR と ASR には、P-CSCF に記録の無いセッションのものにも DIAMETER_SUCCESS で応答する。本来返す値は DIAMETER_UNKNOWN_SESSION_ID。そうした ASR のあとも STR を送る。P-CSCF はその通知に対応するダイアログを見つけられず、ログに残すだけ。 | クライアントは自分では状態を保持せず、P-CSCF がダイアログと一緒に保存した Session-Id を使うため。EPC のスタブの PCRF は、RAA の結果をログに残すだけで、ASA は何も読まない。 |
| P-CSCF、TS 29.213 Table 6.2.1、6.2.2 | TCP のメディア、b=TIAS に対応しない。ストリームが片方向になったときは、新しい向きのフローだけを残す。 | この網の通話はどれも使わない。 |
| P-CSCF、TS 29.214 A.1 | AF-Application-Identifier を送るのは着信側の P-CSCF だけ。 | 発信側は Feature-Caps から取るが、それを書くノードが無い。 |
| P-CSCF、TS 29.214 4.4.2 | サービス情報の変更を拒否されても、ログに書くだけ。 | そのときには相手がすでに応答している。TS 24.229 が拒否されたリソースを扱うのは最初の INVITE だけ。 |
| P-CSCF、TS 29.214 A.3 | 分岐した INVITE の early dialog を区別しない。 | S-CSCF は分岐しない。 |
| P-CSCF、TS 24.229 5.2.8.1.1、5.2.8.1.2 | メディアを取り除く SIP のメッセージを待たずに、すぐに解放する。信号を失った UE のほかのセッションは、それぞれのベアラ喪失の通知を受けたときに解放する。 | 通話ごとに音声のストリームは 1 本で、P-CSCF は UE ごとのダイアログの索引を持たない。 |
| P-CSCF、TS 24.229 5.2.8.1.2 | 確立した通話がリソースを失ったとき、ベアラを失ったことを served user の UE が自分で検知するのを待たない。この節は相手側にだけ BYE を送るが、P-CSCF は相手側の名前で UE にも BYE を送る。 | 網が音声のベアラだけを解放したあとも、UE には信号の経路が残っているため。ベアラを失ったことに対処しない UE は、BYE が来なければ、網が終えた通話にとどまってしまう。 |
| P-CSCF、TS 24.229 5.2.8.1.4、5.2.8.3 | P-CSCF を通る BYE なしに終わったダイアログは `Store` に残る。応答済みのものは、`Store` にあるあいだ `ims_answered_sessions` にも残る。プロセスの中の `Store` ではプロセスが終わるまで、共有の保存先では保存先を空にするまで残る。 | 利用者ごとのダイアログの索引か、P-CSCF のセッションタイマーが必要なため。 |
| P-CSCF、RFC 3264、RFC 3262 | SDP の無い最初の INVITE には、中継のコンテキストも許可も無い。SDP の無い re-INVITE は呼の中継のコンテキストを使い、PCRF は、その 2xx か信頼性のある 1xx のオファーと、ACK か PRACK のアンサーのメディアを許可する。 | UE シミュレータはいつも INVITE でオファーする。 |
| P-CSCF と UE、TS 33.203 5.1.3、7.1、7.2 | 既定では IPsec の ESP をかけない。アソシエーションはネゴシエーションして保存し、保護サーバーポートを使い、クライアントポートは使わない。UE は `ealg=null` だけを提示し、自分が対応する暗号化アルゴリズム (AES-CBC) を提示しない。5.1.3 の項目 1 は、どの UE にも必ず提示するよう求めている。`deploy/esp` の構成では ESP をかけ、このポートも開く。アソシエーションは、それを作った 1 台の P-CSCF のカーネルにあり、共有した Store の SA の表では共有されない。 | どちらでもキャプチャを読めるようにするため。保護しない IMS-AKA は標準に無い。ESP をかけない UE は、どのアルゴリズムを提示しても暗号化しない。カーネルにあるのは、その 1 台が作ったアソシエーションだけ。 |
| P-CSCF、TS 33.203 6.3 | ESP をかけるとき、コンテナを作り直した P-CSCF は、共有した保存先に SA の表が残っていても、セキュリティアソシエーションをカーネルに復元しない。作り直す前に登録した UE への着信は、UE が登録し直すまで 504 で失敗する。 | リプレイ防止のシーケンス番号はカーネルにしか無い。鍵だけを復元すると、UE は P-CSCF のパケットをリプレイとみなして破棄し、P-CSCF はリプレイされたパケットを受け入れる。 |
| P-CSCF と UE、TS 33.203 7.4.0 | ESP をかけるとき、保護クライアントポートはどちらの端も設定に書いた 1 つのポートで、UE が変わっても認証をやり直しても同じ。標準は、認証を伴う再登録のたびに変えることを求めている。 | アソシエーションの組ごとに別のポートにすると、組ごとにソケットが必要になるため。UE が違えば、アソシエーションはアドレスで区別できる。 |
| UE、TS 33.203 7.4.1a | ESP をかけるとき、古いアソシエーションの上で始めた再登録が失敗しても、UE は古いアソシエーションを残さない。7.4.1a は残すよう求めている。古いアソシエーションは、すでに無くなっている。新しいアソシエーションは同じポートに結び付くので、UE が認証応答を返したときに、カーネルの中で古いアソシエーションと入れ替わっている。UE も古いアソシエーションの記録を消し、保護しないで登録し直す。 | 上の行のとおり、保護クライアントポートは UE の設定に書いた 1 つのポートだから。7.4.1a は、アソシエーションがもう使えないとみなした UE に、保護しないで登録し直すよう求めている。 |
| P-CSCF、TS 24.229 5.2.2.3 | UE は要求が届いたアドレスとポートで識別する。TCP の要求と、ESP をかけたときのすべての要求は、Via の sent-by で識別する。 | ESP が無いと、TCP の接続は毎回変わるエフェメラルポートから来て、その sent-by を認証するものも無い。ESP をかけると、すべての要求が保護クライアントポートから来る。このポートは記録を探すキーになっておらず、送信元はセキュリティアソシエーションで認証される。 |
| AKA、TS 33.102 C.2.2、C.3.4 | 受け入れる SQN の古さの限度 L を使わず、IND をドメインごとに分けない。 | Profile 2 は L の値を示していない。IMS は 1 つのドメインで、MAR ごとにベクトルは 1 つ。 |
| UE、TS 24.301、TS 36.331 | UE のパケットは Docker のネットワークにそのまま出る。 | 無線もトンネルも無い。 |
| UE、TS 24.229 7.2A.4.3 | アクセスの種類はいつも `3GPP-E-UTRAN-FDD`。 | スタブはセルの複信方式を伝えない。 |
| UE、TS 24.229 L.2.2.5.1B | 音声のベアラを、TFT と照らし合わせずにすべての通話のリソースとみなす。 | IR.92 4.4.2 では、1 本の音声のベアラがすべての通話の音声を運ぶ。 |
| UE、TS 26.114 8.2.2 | AMR と AMR-WB のジッタバッファの遅延は 60 ms の固定。端末は測ったジッタに合わせて遅延を変える。送信側の時計が UE より速くても、再生を追いつかせない。 | シミュレータの通話は、フレームがたまるほど長くない。60 ms より遅れて届いたフレームも再生される。 |
| UE、TS 24.229 L.2.2.1 | UE は PCO で P-CSCF のアドレスの一覧を受け取るが、使うのは先頭のアドレスだけ。TS 24.229 5.1.1.2.1 と 5.1.2A.1.6 が一覧のほかの P-CSCF を使わせる登録の失敗でも、UE は同じ P-CSCF を通って登録し直す。 | このプロジェクトのどの構成でも、EPC のスタブが渡すアドレスは 1 つのため。 |
| UE、TS 24.301 5.5.2.3.4、IR.92 2.4.2.1 | 網が「re-attach not required」で EMM cause を付けずに detach したあと、T3402 (既定は 12 分) が切れてから attach をやり直し (TS 24.301 5.2.2.3.3)、登録し直すこと。アクセス網のイベントストリームが途切れたあと、PDN 接続を確立し直すこと。UE シミュレータはエラーで止まり、IMS に届かなくなった登録の解除も送らない。 | シミュレータの 1 回の実行が扱う attach は 1 回だけで、SIP のトランスポート、Contact、通話のメディアのリソースを、その attach の PDN アドレスに合わせて一度だけ用意するため。 |
| UE、TS 24.229 6.1.1 | アンサーの前にベアラを失っても、プリコンディションの表を変えるだけで、通話は網が終わらせる。 | 解放は P-CSCF が行う (5.2.8.1.1)。 |
| UE、TS 24.229 5.1.3.1、5.1.4A.1 | ダイアログの中で送るすべての要求の Supported に precondition を入れる。 | すべての通話に 1 つの Supported を使う。プリコンディションを使わない相手は無視する。 |
| UE、IR.92 3.2.1、RFC 4867 8.3.1 | フレームは符号化したときのモードのまま送り、CMR に従わない。UE のオファーへのアンサーが mode-set を付けたとき、その mode-set に無いモードのフレームは送らない。相手に届く音は、その分だけ途切れる。 | UE は符号化できない。 |
| UE、RFC 4867 8.3.1 | オファーにある AMR と AMR-WB のペイロードタイプのうち、録音を符号化したモードが mode-set に無いものは、アンサーから外す。UE はオファーの次の形式を選び、残る形式が無ければ 488 で拒否する。符号化できる UE なら、どの mode-set にも従える。 | UE はあらかじめ符号化したフレームを送るので、そのモードを変えられないため。 |
| UE、IR.92 2.6 | User-Agent は IR.92 の例に従い、GSMA RCC.07 の規則には従っていない。 | このプロジェクトのノードは、どれも User-Agent によって動作を変えない。 |
| UE、TS 24.229 9.2.1、5.1.2A.1.1 | `-epc` の無い UE は、P-CSCF のアドレスを設定から取る。P-CSCF の URI はいつも設定から取る。 | ソフトフォンの経路を残すため。P-CSCF は自分の Route をホスト名で識別する。 |
| UE、RFC 3550 8.2 | 新しい SSRC が来ると統計をやり直す。 | 相手は唯一の送信元。 |
| AMR、RFC 4867 4.4 | フレームの CRC、robust sorting、インタリーブ、複数のチャネルに対応しない。 | IR.92 はどれもオファーしない。 |
| AMR、IR.92 3.2.5 | 最初に受けたフレームより前のフレームは破棄する。 | それが届くのは、ストリームの始めの順序が入れ替わったときだけ。 |
| RTCP、RFC 3550 6.2、6.3.4 から 6.3.7、A.1 | 短い最小間隔、reconsideration、新しい送信元の確認期間 (probation) を設けない。 | 通話のメンバーはちょうど 2 つで、変わらない。 |
| DTMF、RFC 4733 2.5.1.3 | 65535 タイムスタンプ単位より長い数字は拒否する。 | UE が送るのは短い数字だけ。 |
| 中継ノード、RFC 3605、RFC 5761、RFC 4961 | RTCP は RTP の 1 つ上のポートにあるとみなし、アクセス側のターミネーションは、制御する側が再ラッチを要求しない限り、ラッチしたアドレスを通話のあいだ変えない。 | この網の UE は a=rtcp も rtcp-mux も送らず、通話中に移動しない。 |
| プリコンディション、RFC 4032 4.1、4.2 | ストリームが新しいアドレスに移ったことを検知しない。 | UE は通話のあいだアドレスを変えない。 |
| SDP、RFC 8866 5.7 | c= には IPv4 のユニキャストのアドレスだけを受け付ける。 | この網のノードはどれも IPv4 を使う。 |
| SDP、TS 26.114 5.2.1.1 | NR のアクセスで使うオファー (`sdp.VoNRCodecs`) に EVS を入れない。そのため超広帯域の音声もオファーしない。LTE と同じオファーになる。 | UE には EVS のコーデックが無い。EVS のペイロードタイプをオファーすると、UE が送れない EVS Primary のビットレートを示すことになる。 |
| UA、RFC 3261 12.2.1.2 | PRACK の失敗などで early dialog を失っても、ログに書くだけ。 | いずれにしても、INVITE への最終応答で通話が終わる。 |
| UA、RFC 3261 13.2.2.4 | 2xx にオファーがあったダイアログを BYE で終えるときは、すべてのストリームを拒否するアンサーを入れた ACK を先に送る。UA が読めない SDP のオファーには、ボディの無い ACK を送る。 | そのとき UA には自分のセッションが無く、読めないオファーのどのストリームを拒否すればよいか分からない。 |
| UA、RFC 4028 7.1、10 | timer を Supported に入れるのは INVITE とそのダイアログの要求だけ。更新に失敗してもログに書くだけで、期限切れでセッションが終わる。 | セッションタイマーは通話のダイアログのもので、ダイアログの中の要求に認証を求めるノードは無い。 |

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

すべてのプロファイルのノードと UE を止め、イメージは残します。次の手順書をビルドし直さずに始められます。イメージも削除するときは、[システムを止める](capture.md#システムを止める)を見てください。
