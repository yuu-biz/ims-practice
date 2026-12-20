# IMS 網どうしを相互接続する

[English](../en/interconnect.md)

> 網 A から網 B に電話をかけた例では、境界のキャプチャに写る INVITE の送り手と受け手は両側の IBCF です。同じ通話の音声は両側の TrGW の間を流れます。

この手順書では、2 つの事業者の IMS 網をつなぎ、一方の網からもう一方の網への通話と折り返しの通話、両方の向きのショートメッセージを追います。各網の境界には、SIP を扱う IBCF と、メディアを中継する TrGW と、網のあいだでショートメッセージが通る Diameter を中継する Diameter Edge Agent（DEA）があります。それぞれがメッセージのどこを変えるか、各網のキャプチャに相手網の何が見えるか、2 つの事業者の取り決めが食い違うと何が起きるかを見ていきます。

次の版に従います。TS 24.229 V20.1.0、TS 29.165 V20.0.0（II-NNI）、TS 23.204 V19.1.0 と TS 24.341 V19.0.0（SMS over IP）、TS 23.040 V20.0.0、TS 29.338 V19.3.0（S6c と SGd）、TS 23.003 V20.1.0、GSMA IR.88 v28.0（網のあいだの Diameter）、TS 32.409 V19.0.0（性能の測定）、TS 24.147 V19.0.0（会議）、RFC 3261、RFC 3312、RFC 3966、RFC 6733 です。以下の条項の番号は、これらの版のものです。

## 始める前に

- [音声通話の流れを追う](call.md)、[SMS の流れを追う](sms.md)、[MMTel AS の付加サービス](mmtel.md) を読んでおいてください。この手順書はそこで説明したことを前提にします。網 A の INVITE は、今までどおりすべて MMTel AS を通ります。
- 略語の意味は [用語集](../../glossary.md) にあります。

## 2 つの網

網 A は `compose.yaml` の網で、ほかの手順書の自網です。網 B は相手網で、別の事業者の 2 つ目の IMS です。同じイメージを別の設定で動かし、ドメイン、番号、加入者を網 A と分けています。`deploy/interconnect/compose.yaml` を `compose.yaml` に重ねて追加します。`compose.yaml` は変えていません。網 B のサービスの名前は `-b` で終わります。`scscf-b` は網 B の S-CSCF で、`scscf` は網 A の S-CSCF です。ノードの設定ファイルは、網ごとに `deploy/interconnect/a` と `deploy/interconnect/b` にあります。

```text
       網 A（ims0）                    網のあいだ（nni0）           網 B（ims1）
     172.28.0.0/24                   172.28.2.0/24               172.28.1.0/24

 UE A1  P-CSCF  S-CSCF            .10         .20               I-CSCF  S-CSCF  P-CSCF  UE B1
   |      |       |    IBCF-A  ---------- Ici ----------  IBCF-B    |       |       |      |
   |      |       |-----(.90)                                (.90)--|       |       |      |
   |     AGW            TrGW-A ---------- Izi ----------  TrGW-B                          |
   |    (.50)-----------(.91) .11                    .21  (.91)---------------------------|
   |
  IP-SM-GW  SC         DEA-A  -------- Diameter --------  DEA-B    HSS  SC  IP-SM-GW
   (.70)   (.71)-------(.92) .12                    .22  (.92)------(.10)(.71) (.70)
```

網のあいだのブリッジ `nni0` には、IBCF、TrGW、DEA しかつながっていません。網 A の中のノードは、網 B の中のノードに直接は届きません。すべて境界を通ります。キャプチャはブリッジごとに 1 つずつ取ります。網 A は `captures/ims-*.pcap`、網 B は `captures/b/ims-*.pcap`、網のあいだは `captures/nni/ims-*.pcap` です。

| ノード | 網 A | 網 B |
| --- | --- | --- |
| ドメイン | `ims.mnc001.mcc001.3gppnetwork.org`（試験用の PLMN 001/01） | `ims.mnc002.mcc001.3gppnetwork.org`（試験用の PLMN 001/02） |
| UE 1 | UE A1、172.28.0.100、`+1-202-555-0101` | UE B1、172.28.1.100、`+1-202-555-0151` |
| UE 2 | UE A2、172.28.0.101、`+1-202-555-0102` | UE B2、172.28.1.101、`+1-202-555-0152` |
| P-CSCF | 172.28.0.40。メディア中継ノードは 172.28.0.50 | 172.28.1.40。メディア中継ノードは無い |
| I-CSCF | 172.28.0.20 | 172.28.1.20 |
| S-CSCF | 172.28.0.30 | 172.28.1.30 |
| MMTel AS | 172.28.0.75 | 無い |
| IP-SM-GW | 172.28.0.70 | 172.28.1.70 |
| SC | 172.28.0.71、`+12025550100` | 172.28.1.71、`+12025550150` |
| HSS | 172.28.0.10 | 172.28.1.10 |
| DNS | 172.28.0.2 | 172.28.1.2 |
| IBCF | IBCF-A。網の中は 172.28.0.90、網のあいだは 172.28.2.10 | IBCF-B。網の中は 172.28.1.90、網のあいだは 172.28.2.20 |
| TrGW | TrGW-A。網の中は 172.28.0.91、網のあいだは 172.28.2.11 | TrGW-B。網の中は 172.28.1.91、網のあいだは 172.28.2.21 |
| DEA | DEA-A。網の中は 172.28.0.92、網のあいだは 172.28.2.12。`dea.epc.mnc001.mcc001.3gppnetwork.org` | DEA-B。網の中は 172.28.1.92、網のあいだは 172.28.2.22。`dea.epc.mnc002.mcc001.3gppnetwork.org` |

網 B は、シナリオに要る最小限のノードだけにしました。MMTel AS、EPC と PCRF、P-CSCF のメディア中継ノード、ラボはありません。番号はすべて、北米番号計画が架空の番号に取ってある 555-0100 から 555-0199 の範囲です。鍵もすべて試験用の値です。

## IBCF と TrGW の仕事

TS 29.165 は、IMS 網どうしのあいだのインタフェースを II-NNI と呼びます。参照点は 2 つあります（TS 29.165 5.1）。IBCF どうしの Ici は SIP を、TrGW どうしの Izi はメディアを運びます。自網の中では、IBCF は Mx で CSCF とやり取りします。TrGW へ向かう参照点は Ix です（TS 29.165 3.2）。

IBCF には 2 つの側があります。このプロジェクトの IBCF は **B2BUA** で（TS 24.229 5.10.5、TS 29.165 5.2.1）、側ごとに UA を 1 つ持ちます。内側の UA は自網のアドレスで、外側の UA は網のあいだのアドレスで待ちます。内側に届いた要求は網から出ていくので、IBCF はその**出口**です（TS 24.229 5.10.2）。外側に届いた要求は網に入ってくるので、IBCF はその**入口**です（5.10.3）。IBCF は、届いた要求を送ってきた側とのダイアログで受け止め、もう一方の側とのダイアログで新しい要求を送ります。ダイアログごとに、Call-ID、タグ、CSeq、Via、Contact が別々です。一方のダイアログから他方へ何をコピーするかは、相手網との取り決めで決まります。このプロジェクトでは、この取り決めを**相互接続プロファイル**と呼びます。

- 信頼ドメインの外に出してはいけないヘッダを消します（TS 24.229 4.4）。
- メソッド、オプションタグ、ヘッダを調べます（5.10.6）。
- 番号を取り決めの形式に直します（TS 29.165 8.1）。
- 相手網が受けないコーデックを SDP から外します（TS 29.165 7.1）。
- メディアを TrGW に通し、TrGW のアドレスを SDP に書きます（TS 24.229 6.7.1.4.1）。

一方の網の中でメッセージを運ぶための値は、相手網とのダイアログに入りません。網 A のノードの Via、Route、Record-Route、Contact と、網 A の Call-ID とタグは、網 B に届きません。B2BUA は、こうして自網の構成を隠します。TS 24.229 5.10.4 は、要求をプロキシとして通す IBCF のための別のやり方を書いています。そうした値を暗号化したトークンに封じるやり方です。B2BUA には封じるものがありません。届いたまま境界を越える Contact は、利用者の 1 台の端末だけに届く URI（GRUU）と会議のフォーカスのものだけです（「境界を越える会議」を見てください）。

TrGW は、ここでも役割 `agw` のメディア中継ノードです。2 つのブリッジにつながっています。ターミネーション `core` は自網を、`access` は相手網の TrGW を向きます。TS 29.165 3.2 は、IBCF と TrGW のあいだの参照点を Ix と呼び、そのプロトコルは H.248 です（TS 29.238）。このプロジェクトの IBCF は、P-CSCF がメディア中継ノードに使うのと同じ HTTP の制御 API と同じクライアントで、中継ノードを動かします。操作の名前は H.248 のコマンドのものです。Add は両側にターミネーションを 1 つずつ持つコンテキストを確保し、Modify はターミネーションにその側のメディアの宛先を伝え、Subtract はコンテキストを解放します（`internal/ibcf/trgw.go` のインタフェース `TrGW`）。中継ノードは両方のターミネーションに同じアドレスを書きます。そこで IBCF は、それぞれの側の SDP に、その網での TrGW のアドレスと、中継ノードが選んだポートを書きます。

TrGW のターミネーションは、どちらも**ラッチしません**。届いたパケットの送信元ではなく、その側の最新の SDP が示す宛先へ送ります。P-CSCF の中継ノードでは、UE を向くターミネーションがラッチします。UE は、SDP に現れない NAT の内側にいることがあるためです。網の境界では、標準が宛先を SDP で決めています。IMS-ALG としての IBCF は、SDP のアドレスを宛先として TrGW に伝えます（TS 29.162 9.1.1.2）。あとの SDP で、ある側がメディアを別のアドレスやポートに移すと、TrGW の結び付けもそれに合わせます（9.1.3）。IBCF と TrGW のあいだのプロトコルには、ラッチを求める手段がありません。その H.248 のプロファイルに、ラッチを運ぶ H.248.37 のパッケージが無いためです（TS 29.238 Table 5.14.1.1、Table 5.14.2.1）。このプロジェクトでは、そうした SDP のたびに、IBCF が新しいアドレスを持つ `Modify` を TrGW に送ります。中継ノードはこのターミネーションでラッチしないので、その宛先へ送ります。`internal/ibcf/relay_trgw_test.go` の試験 `TestTrGWPeerSendsToTheNewAddressOfThePeer` が、相手網のメディアをこうして移します。

呼の 2 つのダイアログは、その INVITE を受けた IBCF のプロセスの中にあります。IBCF の各台は、自分のダイアログの Contact に自分の台の名前を書きます。そのため、呼のあとの要求はその台に戻り、新しい呼は網のどの台に届いてもかまいません。複数の台で仕事を分けられるように、IBCF は全部の呼の表を持ちません。各台は、自分の呼の記録を自分の名前の下に置きます。

## 動かす

`scripts/e2e-interconnect.sh` が、この手順書のことを全部行い、3 つのキャプチャで確かめます。手で動かすときは次のようにします。

1. 2 つの網を起動します。

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml up -d --build
   ```

   IBCF は、2 つの URI と相手網の名前を付けて `"msg":"IBCF ready"` をログに出します。

2. 1 つ目の端末で、UE B1 に着信を待たせます。UE シミュレータには網 B の設定をフラグで渡します。

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue-b1 answer \
     -domain ims.mnc002.mcc001.3gppnetwork.org \
     -impi 001020000000001@ims.mnc002.mcc001.3gppnetwork.org \
     -impu sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org \
     -password test-password-b1 \
     -pcscf 172.28.1.40:5060 -pcscf-uri sip:pcscf.ims.mnc002.mcc001.3gppnetwork.org:5060
   ```

3. 2 つ目の端末で、UE A1 から番号で電話をかけます。

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue call tel:+12025550151
   ```

   UE A1 は `183`、`180`、`200` をログに出し、続けて `"msg":"call answered"` を出します。相手のアドレスは網 A のメディア中継ノード `172.28.0.50` です。UE B1 は `"msg":"media negotiated"` をログに出し、相手のアドレスは TrGW-B の `172.28.1.91` です。どちらの UE にも、相手網のことは何も伝わりません。

4. 折り返すときは、UE A2 に着信を待たせ（`run --rm ue2 answer -impi 001010000000002@... -impu sip:+12025550102@... -password test-password-2`）、UE B1 から手順 2 のフラグで `tel:+12025550102` にかけます。

5. ショートメッセージを送るときは、UE B1 を登録したままにし（手順 2 のフラグで `run --rm ue-b1 register`）、UE A1 から送ります。

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue sms -status-report +12025550151 "Hello UE-B1"
   ```

   UE A1 は `"status":0` を付けて `"msg":"status report"` をログに出します。UE B1 が受け取ったということです。

6. 返信を送るときは、手順 5 の UE B1 の登録を止め、UE A1 を登録したままにし（`run --rm ue register`）、UE B1 から、手順 2 のフラグに網 B の SC の番号 `-sc +12025550150` を加えて送ります。

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue-b1 sms <手順 2 のフラグ> -sc +12025550150 -status-report +12025550101 "Hello UE-A1"
   ```

   UE B1 は、送るときに自分で登録します。別の登録が残っていると、status report がそちらに届くことがあります。

7. ショートメッセージが UE B1 を待つ様子を見るときは、手順 6 の UE A1 の登録を止めます。同じ `ue` のサービスを 2 つ同時に動かさないためです。そのうえで、UE B1 を制御 API を持つ常駐の電話として動かし、ショートメッセージを受けないようにします。

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run -d --name ue-b1 ue-b1 serve -control 0.0.0.0:8090 <手順 2 のフラグ>
   docker exec ue-b1 ue ctl sms-availability off
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue sms +12025550151 "Are you back yet?"
   ```

   UE B1 はショートメッセージに 480 を返し、網 A の SC がそれを預かります。`docker exec ue-b1 ue ctl sms-availability on` のあと `docker exec ue-b1 ue ctl register` とすると、UE B1 に届きます（[受信者がショートメッセージを受けないとき](#受信者がショートメッセージを受けないとき)）。`docker rm -f ue-b1` でその UE を終えます。

## 網 A から網 B への通話

```text
UE A1  P-CSCF  S-CSCF  MMTel  DNS-A  IBCF-A ║ IBCF-B  I-CSCF  HSS-B  S-CSCF  P-CSCF  UE B1
  |INVITE |      |       |      |      |    ║   |       |       |       |       |      |
  |------>|----->|------>| (1)  |      |    ║   |       |       |       |       |      |
  |       |      |<------|      |      |    ║   |       |       |       |       |      |
  |       |      | ENUM (2)     |      |    ║   |       |       |       |       |      |
  |       |      |------------->|      |    ║   |       |       |       |       |      |
  |       |      |   INVITE (3) |      |    ║   |       |       |       |       |      |
  |       |      |-------------------->|    ║   |       |       |       |       |      |
  |       |      |       |      |      |  INVITE (4)    |       |       |       |      |
  |       |      |       |      |      |=============>|(5)     |       |       |      |
  |       |      |       |      |      |    ║   |------>| LIR (6)       |       |      |
  |       |      |       |      |      |    ║   |       |<----->|       |       |      |
  |       |      |       |      |      |    ║   |       |-------------->|------>|----->|
  |       |      |       |      |      |    ║   |       |       |  183  |       | (7)  |
  |       |      |       |      |      |    ║   |<------|<--------------|<------|<-----|
  |<------|<-----|<------|<-----------------|<=============|      |       |       |      |
  | PRACK、180、PRACK、200、ACK (8)。A1-AS、AS-IBCF-A、IBCF-A-IBCF-B、IBCF-B-B1 の 4 つのダイアログそれぞれで |
  |<================= RTP。AGW、TrGW-A、TrGW-B を通る (9) ==============================>|
```

二重線が網の境界 `nni0` です。ここに見える INVITE の Call-ID を UE A1 や UE B1 のキャプチャで探しても見つかりません。この Call-ID が識別するのは、二つの IBCF の間のダイアログだからです。

この通話のダイアログは 4 つです。UE A1 と MMTel AS、MMTel AS と IBCF-A、IBCF-A と IBCF-B、IBCF-B と UE B1 のあいだです。MMTel AS と各 IBCF は B2BUA なので、それぞれが 1 つのダイアログを終え、自分の Call-ID で次のダイアログを始めます。P-CSCF、S-CSCF、I-CSCF はプロキシで、渡すダイアログをそのまま保ちます。網 B には、この通話の経路に AS がないので、網 B の側でダイアログは増えません。

### 1. UE A1 が番号に電話をかける

UE A1 は、いつもの通話と同じように `tel:+12025550151` へ INVITE を送ります。P-CSCF は S-CSCF に渡します。S-CSCF は発信側の iFC で MMTel AS に送り、AS から戻ってきます（MMTel の手順書を見てください）。ここまでは、番号が別の網のものだと誰も知りません。

### 2. ENUM で網 B が分かる

呼び出す AS が残っていなければ、S-CSCF は番号を ENUM で変換します（TS 24.229 5.4.3.2 の手順 10）。網 A の DNS には、網 B の番号のためのゾーン `5.1.0.5.5.5.2.0.2.1.e164.arpa` があります。`1.5.1.0.5.5.5.2.0.2.1.e164.arpa` を引くと、次のレコードが返ります。

```text
NAPTR 10 100 "u" "E2U+sip" "!^.*$!sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone!" .
```

結果は、網 B のドメインの SIP URI に、国際形式の番号と `user=phone` を入れたものです。non-roaming の II-NNI ならどこでも使える形です（TS 29.165 8.1）。レコードに書くのは番号で、加入者の私的な識別子ではありません。それは網 B の中だけのものです。

### 3. S-CSCF が IBCF-A に送る

ドメインは網 A のものではありません。TS 24.229 5.4.3.2 の手順 11 は、相互接続の機能が要る宛先への要求を、自網の IBCF を通して送るように求めます。手順 12 は、網が構成を隠すときに IBCF を Route の先頭に入れるとしています。IBCF の URI は S-CSCF の設定 `ibcf` にあります（`deploy/interconnect/a/scscf.yaml`）。

```text
INVITE sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone SIP/2.0
Route: <sip:ibcf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
Record-Route: <sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
```

S-CSCF は今までどおり Record-Route に自分を入れます（手順 13）。ダイアログの中の要求も S-CSCF を通ります。設定 `ibcf` が無ければ、S-CSCF は網 B のドメインに自分で送ろうとします。しかし網 B には届きません。

### 4. IBCF-A が出口として働く

IBCF-A は、網 A とのダイアログの UAS として内側で要求を受け、TS 24.229 5.10.2.2 の手順に従います。

- Route の先頭から自分の URI を外します（手順 1A）。
- Request-URI のホストから相手網を探し、プロファイル `deploy/interconnect/profiles/network-b.yaml` を選びます。
- 要求のコピーにプロファイルを当てます（下の節で説明します）。信頼ドメイン、ヘッダの規則、番号、コーデックです。P-Charging-Function-Addresses は消します（手順 9）。
- TrGW-A にコンテキストを作ります。ターミネーション `core` には、網 A がメディアを受けるアドレス（メディア中継ノードの 172.28.0.50）を教えます。SDP の `c=` と `o=` には、もう一方のターミネーションのアドレス 172.28.2.11 を書きます（TS 24.229 6.7.1.4.1）。
- 網 B とのダイアログの UAC として、外側から新しい INVITE を送ります。Call-ID と From のタグは新しく作り、Via と Contact は自分のもの、CSeq は 1 です。Route には、プロファイルにある入口の IBCF-B を入れます（5.10.2.2 NOTE 3）。新しい INVITE には、コピーのヘッダのうち 1 つのダイアログに属さないもの、ボディ、発信者の Supported と Session-Expires を入れます。

Record-Route には自分を入れません（手順 2B）。呼のあとの要求は、それぞれのダイアログの相手として IBCF に届くためです。ただし、Contact を届いたまま渡すときは別です（「境界を越える会議」を見てください）。SDP 付きの INVITE は 1300 バイトを超えるので、TCP で送ります（RFC 3261 18.1.1。TS 24.229 4.2A がこれを指しています）。

### 5. IBCF-B が入口として働く

IBCF-B は外側で要求を受けます。送信元のアドレス 172.28.2.10 が網 A のプロファイルにあるので、網 A からの要求だと分かります。プロファイル `deploy/interconnect/profiles/network-a.yaml` を当て、Route から自分の URI を外します（TS 24.229 5.10.3.2 の手順 1C）。Route が残っていないので、設定した I-CSCF へ、自分のダイアログで新しい INVITE を送ります（手順 4）。メディアも同じように TrGW-B に通します。網 B に届く SDP は 172.28.1.91 を指します。

### 6. 網 B の I-CSCF が着信者を探す

Request-URI は、国際形式の番号と `user=phone` を持つ SIP URI です。HSS は UE B1 を tel URI で知っていて、この SIP URI では知りません。そこで I-CSCF は、HSS に LIR を送る前に Request-URI を `tel:+12025550151` に置き換えます（TS 24.229 5.3.2.1 の手順 1 の b）。網 B の S-CSCF には tel URI が届き、あとはいつもの着信と同じように、網 B の P-CSCF を通って UE B1 に届きます。

### 7. 応答が戻る

UE B1 は、SDP のアンサーを付けた信頼性のある 183 で応答します。各 IBCF は、それをもう一方のダイアログで自分の 183 として渡します。そのとき、プロファイルが通すヘッダだけをコピーします。IBCF-B は TrGW-B に UE B1 のアドレスを教え、SDP に 172.28.2.21 を書きます。IBCF-A は TrGW-A に 172.28.2.21 を教え、網 A へ向けた SDP に 172.28.0.91 を書きます。

### 8. 呼の残り

PRACK、ACK、BYE は、ダイアログごとにあります。IBCF は、着信側の信頼性のある応答に、発信側がそのコピーに PRACK を返してから PRACK を返します。そのため PRACK は、今までどおり端から端まで届きます（RFC 3262）。

IBCF が暫定応答を信頼性のあるコピーで渡すのは、その応答が信頼性のある形で届き、かつ発信側の INVITE が 100rel を提示しているときだけです。100rel なしで届いた応答は、信頼性のないコピーで渡します。そうした応答の SDP はアンサーではありません。信頼性のあるコピーにすると、発信側はそれをアンサーと受け取り、2xx に入った本当のアンサーを読まなくなります（RFC 3261 13.2.1）。どの暫定応答を信頼性のある形で送るかは UAS が決めてよく（RFC 3262 3）、発信側のダイアログでは IBCF が UAS です。100rel を提示しなかった発信側は、コピーをすべて信頼性のない形で受け取り、2xx だけからアンサーを読みます。そのため、着信側がアンサーを信頼性のある 183 に入れ、200 には入れなかったときは、IBCF はその発信側に送る 200 に 183 のアンサーを入れます（`internal/b2bua` の `TestAnUnreliable183IsCopiedUnreliably` と `TestThe2xxCarriesTheAnswerThatTheCallerGotUnreliably`）。

SDP を持つ PRACK、UPDATE、re-INVITE は、INVITE と同じように TrGW を通ります（「TrGW が SDP を受け取らないとき」を見てください）。一方の側が切ると、IBCF はそのダイアログで BYE に応答し、もう一方のダイアログで自分の BYE を同じ Reason で送ります（RFC 3326）。一方のダイアログが失われたとき、たとえば相手が要求に 481 を返したときも同じです（RFC 3261 12.2.1.2）。そのあとで TrGW のコンテキストを解放します。

IBCF が送る INVITE は、その先で分かれる（フォークする）ことがあります。1 人の利用者が持つ何台かの UE が、それぞれ自分の early dialog で応答するときです（RFC 3261 13.2.2.4）。IBCF は、発信側から見れば 1 つの UAS です。UAS は、1 つの要求へのすべての応答に、同じ To のタグを付けます（8.2.6.2）。そのため、向こう側の early dialog がいくつあっても、発信側と IBCF の early dialog は 1 つです。発信側は、そのダイアログで最初に届いたセッション記述をアンサーとし、あとのものは無視します（13.2.1）。そこで IBCF は、最初にセッション記述を送ってきたダイアログのものを渡し、ほかのダイアログの応答はセッション記述を外して渡します。外したものは、ダイアログごとに保持しておきます。

ここまでは、最初のダイアログが続いているあいだのことです。199（RFC 6228）でそのダイアログが終わったあとは、発信側のオファーへのアンサーとして次に届いたセッション記述を、そのまま発信側に渡します。プリコンディションを使う UAS は、発信側がリソースを確保したと分かってから利用者を呼び出すので、発信側がそのアンサーを受け取る必要があるためです（RFC 3312）。発信側と IBCF の early dialog は 1 つのまま続くので、発信側はこの 199 を見ません。そのため、すでにアンサーを受け取っている発信側は、次のセッション記述を無視して、持っているものを使い続けます（13.2.1）。IBCF は、そのセッション記述を発信側が持っているものとして数えるので、そのダイアログが応えても、自分からはオファーしません。

どれかのダイアログが 200 で応えたら、IBCF は TrGW をそのダイアログに向けます。200 の SDP か、そのダイアログが最後に送った SDP を使います。発信側がセッション記述を受け取ったダイアログとは別のダイアログの 200 は、SDP を外して発信側に届きます。ただし、信頼性のある暫定応答がアンサーを運んでいなければ、2xx がアンサーを運ばなければなりません（13.2.1）。最初のダイアログが 100rel なしの 183 でセッション記述を送ったときなどです。そのときの 200 には、最初のダイアログのアンサーをもう一度入れます（`internal/b2bua` の `TestAnswerAfterAnUnreliableSessionOfAnotherEarlyDialog`）。

応えたダイアログが、発信側がセッション記述を受け取ったダイアログでなければ、IBCF は、発信側が 200 に ACK を返したあとで、応えたダイアログのセッションを発信側にオファーします。発信側の INVITE が Allow に UPDATE を入れていれば UPDATE で（RFC 3311）、入れていなければ re-INVITE で送ります（RFC 3261 14.1）。オファーを送らないと、発信側のメディアは最初のダイアログが選んだコーデックのままになるためです。このオファーの `o=` 行は、発信側が受け取ったセッション記述のものと同じで、版の番号（version）だけを 1 上げます（RFC 3264 8）。SDP は、ほかのものと同じく TrGW を通ります。

オファーの無い INVITE のあとでは、応えたダイアログの 200 が、その UAS のオファーを運びます。そのときは、発信側のアンサーを ACK に入れて、その UAS に送ります（13.2.2.4）。発信側のオファーと行き違いになったオファーには 491（Request Pending）が返るので、少し待ってから送り直します。送るのは合わせて 3 回までです（14.1）。`internal/ibcf` の試験が、両方の場合を見せます（`TestForkBeyondTheBorder`）。スクリプトにはフォークの場面はありません。

### 9. メディア

RTP は、UE A1、網 A のメディア中継ノード、TrGW-A、網のあいだ、TrGW-B、UE B1 の順に流れます。スクリプトは、UE A1 が送った PCMU のペイロードと、UE B1 が受けたものが同じであることを確かめます。

UE B1 から UE A2 への折り返しも、網の役割を入れ替えるだけで同じです。網 B の ENUM は `sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org;user=phone` を返し、網 B の S-CSCF は IBCF-B に送ります。網 A の I-CSCF が `tel:+12025550102` に直します。網 A の中では、着信側として UE A2 の MMTel AS を通ります。

## 各キャプチャに見えるもの

| キャプチャ | 見えるもの | 見えてはいけないもの |
| --- | --- | --- |
| `captures/ims-*.pcap`（網 A） | 網 B の番号の ENUM、IBCF を Route に入れた S-CSCF から IBCF-A への INVITE、IBCF-A が中継する網 B のメッセージ。SC から DEA-A への SRR、TFR、RDR と、DEA-A が網 B から運んでくるもの | 172.28.1.0/24 のアドレスと、SIP と SDP の中の網 B のノードのホスト名 |
| `captures/nni/ims-*.pcap`（網のあいだ） | 2 つの IBCF、2 つの TrGW、2 つの DEA だけ。IBCF の外側の名前を持つ 1 つの Via と Contact。IBCF が作った Call-ID。網のあいだの TrGW のアドレスを持つ SDP。TrGW どうしの RTP。DEA どうしの S6c と SGd。TFR の SM-RP-UI には TPDU が入っている | どちらの網内のアドレスも（Diameter の中も含めて）、SIP と SDP に入ったノードのホスト名も、網 A の IMSI から作った識別子も、Record-Route も |
| `captures/b/ims-*.pcap`（網 B） | IBCF-B から I-CSCF への INVITE とその先、tel URI、TrGW-B を指す SDP。DEA-B が運んでくる網 A の SC の要求と、HSS が IP-SM-GW に回す SRR | 172.28.0.0/24 のアドレス、SIP と SDP の中の網 A のノードのホスト名、網 A の IMSI から作った識別子 |

これがトポロジーの秘匿の確認です。相手網のキャプチャに、自網の中のアドレスが現れてはいけません。スクリプトは、IP のヘッダとフレームの全体からアドレスを探します。文字として探すほか、Diameter ではアドレスの 4 オクテットとしても探します。また、SIP と SDP の中で、相手網のドメインの前に `pcscf`、`scscf`、`icscf`、`mmtel`、`agw`、`ipsmgw`、`hss`、`ibcf`、`trgw` などのノードの名前が付いていないかも探します。網 B のキャプチャと網のあいだのキャプチャにある SIP からは網 A の IMSI で始まるユーザー部を、Diameter からは網 A の IMSI そのものを探し、1 つも見つかりません。網 A のキャプチャと網のあいだのキャプチャでは、同じように網 B の IMSI を探します。

自網の名前のうち、相手網に見えてよいものもあります。ドメインそのものは、利用者の識別子に現れます。たとえば From と P-Asserted-Identity の `sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org` です。網をまたぐのは、利用者の番号の識別子です。相手網は、折り返すためにこれが要ります。番号とドメインからは、網の中のノードも IMSI も分かりません。

ショートメッセージの Diameter は、送信者の網にあるノードの名前を相手網に運び、その逆も運びます。SC の Origin-Host と Session-Id、Route-Record、SRA と TFR の IP-SM-GW の名前、ALR の SC の名前です。リレーのエージェントは Origin-Host をそのまま渡し（RFC 6733 6.3）、このプロジェクトの DEA はどの名前も置き換えません。IP アドレスは相手網に届きません。相手網につながるのは DEA だけだからです。そのため、スクリプトがノードの名前を探すのは SIP と SDP だけです（[このプロジェクトで簡略化していること](#このプロジェクトで簡略化していること)）。IMSI は届きません。SRA と TFR は、受信者を MT Correlation ID で示します。MT Correlation ID は、IMSI と同じ 6 桁で始まり、そのあとに自分の 9 桁が続きます（TS 23.040 3.2.7a）。

## キャプチャで見る境界まわりの 3 つのダイアログ

UE A1 から UE B1 への通話には、ダイアログが 4 つあります（「網 A から網 B への通話」を見てください）。この節とスクリプトは、そのうち境界のまわりの 3 つを、キャプチャごとに 1 つずつ比べます。網 A のキャプチャの S-CSCF から IBCF-A への INVITE が 2 つ目で、MMTel AS が作ったものです。網のあいだの INVITE が 3 つ目、網 B のキャプチャの IBCF-B から I-CSCF への INVITE が 4 つ目です。UE A1 と MMTel AS のあいだの 1 つ目も網 A のキャプチャにありますが、境界を越えないので、この比較には入れません。

網のあいだのキャプチャを開き、172.28.2.10 から出た INVITE を見ます。ヘッダは次のとおりです（一部を省いています）。

```text
INVITE sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone SIP/2.0
Via: SIP/2.0/TCP ibcf.nni.mnc001.example.net:5060;branch=z9hG4bKW6NI6...;rport
Max-Forwards: 65
Route: <sip:ibcf.nni.mnc002.example.net:5060;lr>
From: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;tag=5MWO4Z6R4C
To: <tel:+12025550151>
Call-ID: FMZQJ3BZL2YI4ILP6CEIPAUT5Z
CSeq: 1 INVITE
Contact: <sip:ibcf.nni.mnc001.example.net:5060>
Supported: 100rel, timer, 199, precondition, replaces
```

- **Via**: IBCF-A の 1 つだけです。網 A のノードは、IBCF-A に届いた INVITE に自分の Via を入れました。その INVITE は IBCF-A で終わっています。
- **Record-Route**: ありません。IBCF-A がこのダイアログの相手なので、網 B の要求は Contact を見て IBCF-A に届きます。
- **Contact**: IBCF-A の外側の名前です。網 B からの PRACK、ACK、BYE はここに届きます。
- **Call-ID、From のタグ、CSeq**: IBCF-A が作ったものです。網 A のキャプチャで S-CSCF から IBCF-A への INVITE と、網 B のキャプチャで IBCF-B から I-CSCF への INVITE と、Call-ID を比べてください。この 3 つは、どれも別の Call-ID を持っています。網 A のキャプチャにある UE A1 から P-CSCF への INVITE には、1 つ目のダイアログの Call-ID があり、これが 4 つ目です。
- **Max-Forwards**: IBCF-A は、プロキシと同じように 1 つ減らしています（RFC 3261 16.6 の手順 3）。2 つの網が呼を回し続けても、いずれ止まるようにするためです。
- **Supported**: UE A1 のものを、プロファイルの規則を当てたあとでコピーしています。UE A1 の使えない拡張を網 B が使わないようにするためです。`replaces` もこの中にあります。どちらの IBCF も渡す Replaces にもう一方の側のダイアログを書くためです（「境界を越える会議」を見てください）。

UE B1 に届く INVITE の Contact は、IBCF-B の内側の名前 `sip:ibcf.ims.mnc002.mcc001.3gppnetwork.org:5060` です。発信側がそこに付けていた機能タグも付いています（RFC 3840）。どちらの UE も、自網の IBCF としかやり取りしません。

## 境界を越える会議

Contact をいつも替えるわけではありません。TS 24.229 5.10.5 は、GRUU の Contact と、その URI で相手が何をできるかを示す機能タグを持つ Contact を、届いたまま渡すよう IBCF に求めています。例に挙がっているのは、会議のフォーカスのタグ `isfocus` です。その Contact の URI は会議の URI です。参加者はこの URI を保持して会議の状態を購読し（TS 24.147 5.3.1.3.2）、この URI で会議に入り直します（5.10.5 の NOTE）。こうした Contact を渡すとき、IBCF は Record-Route に自分の URI を入れます。相手が会議の URI に送る要求が、IBCF を通るようにするためです。

それでも IBCF は B2BUA のままです。網 A のフォーカスが網 B の利用者を招く場合で見ます。フォーカスは自分が受け持つ PSI である会議の URI の代わりに、`orig` を付けて網 A の S-CSCF へ INVITE を送ります。S-CSCF は HSS から受け取った PSI ユーザーのプロファイルでこの PSI を担当し、UE A1 の発信と同じように INVITE の送り先を決めます。ENUM で番号が網 B の SIP URI になるので、INVITE は IBCF-A から出ていきます（[フォーカスが相手を招く方法](mrf.md#フォーカスが相手を招く方法)）。

```text
フォーカス（MMTel AS）  S-CSCF-A   IBCF-A ║ IBCF-B   UE B1
  | INVITE tel:+12025550151 |    ║   |        |
  | Route: <S-CSCF-A;lr;orig>    ║   |        |
  | Contact: <conf>;isfocus |    ║   |        |
  |---------------->|       |    ║   |        |  P-Asserted-Identity: <conf>、S-CSCF が担当する PSI
  |                 |------>|==========>|------->|  どの INVITE も Contact: <conf>;isfocus
  |                 |       | Record-Route:     |  Record-Route は網のあいだで IBCF-A、網 B で IBCF-B
  |                 |       |    ║   |        |
  |   SUBSCRIBE sip:conf（ダイアログの中）        |
  |<----------------|<------|<==========|<-------|
  |   NOTIFY        |       |    ║   |        |
  |---------------->|------>|==========>|------->|
```

- 網のあいだの INVITE も、UE B1 に届く INVITE も、Contact に `isfocus` 付きの会議の URI を持ちます。UE B1 は、自分が入った会議の URI を知ります。
- 各 IBCF は Record-Route に自分の名前を入れます。IBCF-A は網のあいだで外側の名前を、IBCF-B は網 B の中で内側の名前を入れます。網のあいだの Record-Route は、これだけです。網 A の中では S-CSCF-A も Record-Route に入るので、IBCF-A とフォーカスのあいだのダイアログ内の要求は S-CSCF-A を通ります。
- UE B1 がダイアログの中で送る要求は、Request-URI が会議の URI で、Route に IBCF-B があります。IBCF-B は、呼のほかの要求と同じく、網 B とのダイアログでこれを受け止めます。そして IBCF-A とのダイアログで、会議の URI に宛てた自分の要求を送ります。IBCF-A も、フォーカスに向けて同じことをします。
- フォーカスから見た UE B1 の側の Contact は、IBCF-A の内側の名前から変わりません。UE B1 の Contact にはそうしたタグが無いので、IBCF-A が替えます。

向きが逆でも同じです。フォーカスが 200 の Contact に `isfocus` を付けて応えると、各 IBCF は自分の 200 でその Contact を渡し、その Record-Route に自分を入れます。

GSMA IR.92 2.3.3 の 3 者通話では、フォーカスの INVITE に Replaces も入ります。呼をまとめる UE と招かれる利用者との呼を指す Replaces で（TS 24.147 5.3.2.5.4）、招かれた利用者はその呼の代わりに新しい呼を受けます。Replaces はダイアログを Call-ID と両端のタグで指し、その値は INVITE を受ける UA から見たものです。to-tag はその UA 自身のタグです（RFC 3891 3）。途中の B2BUA はそれぞれの側に自分のダイアログを持ち、Call-ID もタグも側ごとに違います。そこで B2BUA はどれも、Replaces に書くダイアログを、もう一方の側のもの、つまり次の宛先が知っているものに替えます。UE A1 の呼では MMTel AS がこれをします（TS 24.229 5.7.5.1）。IBCF も、IMS-ALG として自分の 2 つのダイアログの識別子を対応づけるので（5.10.5）、同じことをします。IBCF は Replaces が指すダイアログから `Store` の中の呼を探し、呼を持つのが IBCF の別の台でも見つけます。見つけた呼のもう一方の側のダイアログを書いて、INVITE を送ります。UE B1 は自分のダイアログを見つけ、新しい呼を受けて、古い呼を BYE で終えます。

```text
UE A1     フォーカス（MMTel AS） S-CSCF-A   IBCF-A ║ IBCF-B    UE B1
  | REFER: Refer-To は B1、ダイアログ 1 の Replaces  |          |
  |-------------->|               |         |  ║   |          |  ダイアログ 1: UE A1 と AS
  |               | INVITE、ダイアログ 2 の Replaces |          |
  |               |-------------->|-------->|  ║   |          |  ダイアログ 2: AS と IBCF-A
  |               |               |         | INVITE、ダイアログ 3 の Replaces
  |               |               |         |=======>|          |  ダイアログ 3: 網のあいだの IBCF-A と IBCF-B
  |               |               |         |  ║   | INVITE、ダイアログ 4 の Replaces
  |               |               |         |  ║   |--------->|  ダイアログ 4: IBCF-B と UE B1
  |               |               |         |  ║   |<---------|  200 OK: UE B1 が新しい呼を受ける
  |               |               |         |  ║   |<---------|  ダイアログ 4 の BYE: 古い呼が終わる
```

ダイアログ 1 から 4 はどれも UE A1 と UE B1 の古い呼のもので、この呼は途中の UA と B2BUA の 2 つずつのあいだにダイアログを 1 つずつ持ちます。各網のプロキシは図から省いています。IBCF の呼を指さない Replaces は届いたまま渡します。TS 24.229 5.7.5.1 も、AS が自分のダイアログを指さない Replaces を届いたまま渡すとしています。IBCF の先の B2BUA がそのダイアログを持っているかもしれないためです。どのノードも持っていなければ、端の UA が 481（Call/Transaction Does Not Exist）を返します（RFC 3891 3）。IBCF が `Store` を読めないときは、どちらなのか分からないので、INVITE に 500（Server Internal Error）を返します。

スクリプトはこうして UE A1 の UE B1 との呼と UE A2 との呼をまとめます。見えるものは次のとおりです。

- **網 A のキャプチャ**: S-CSCF から IBCF-A へのフォーカスの INVITE があります。Contact に `isfocus` を持ち、Replaces の Call-ID は、UE A1 が UE B1 にかけた呼で S-CSCF が IBCF-A に送った INVITE のものです。ダイアログ 2 です。
- **網のあいだのキャプチャ**: IBCF-A から IBCF-B への INVITE があります。Replaces の Call-ID は、網のあいだでの同じ呼のものに替わっています。ダイアログ 3 です。
- **網 B のキャプチャ**: UE B1 に届く INVITE があります。Replaces の Call-ID は、UE B1 自身の呼のものです。ダイアログ 4 です。UE B1 はこれに 200 を返し、古い呼は BYE で終わります。

網 B の利用者は会議の URI に INVITE を送って会議に入ります（TS 24.147 5.3.1.4.1）。会議を抜けた参加者が戻るときも同じです。スクリプトでは、呼をまとめたあとで UE B1 が会議を抜け、会議の URI に発信して戻ります。スクリプトは会議の URI を UE A1 から読み取り（`ue ctl conference`）、UE B1 に渡します。この INVITE はどのダイアログにも属さない要求で、新しい呼です。ほかの呼と同じく、網 B の P-CSCF と S-CSCF、IBCF-B を通って網のあいだに出て、IBCF-A から網 A に入ります。IBCF-A はこれを網 A の I-CSCF に渡します。URI が公開サービス識別子のサブドメインにあるので、I-CSCF は HSS に何も問い合わせず、`conf.ims.mnc001.mcc001.3gppnetwork.org` の NAPTR と SRV のレコードを引いて（RFC 3263）、そこに書かれた MMTel AS へ INVITE を送ります（TS 24.229 5.3.2.1 の手順 3）。フォーカスは自分の網の利用者と同じように UE B1 を迎え入れ（[会議に戻る](mrf.md#会議に戻る)）、`isfocus` を付けた会議の URI を Contact に入れて応えます。

```text
UE B1   P-CSCF-B  S-CSCF-B  IBCF-B ║ IBCF-A   I-CSCF-A   DNS    MMTel AS（フォーカス）
  | INVITE sip:conf-...@conf.ims.mnc001.mcc001.3gppnetwork.org     |
  |------->|-------->|------->|=========>|------->|        |        |
  |        |         |        |    ║     |        |------->|        |  NAPTR conf.ims.mnc001...
  |        |         |        |    ║     |        |<-------|        |  SRV _sip._udp.conf...: mmtel
  |        |         |        |    ║     |        |---------------->|  HSS への LIR は無い
  |        |         |        |    ║     |        |<----------------|  200 OK、Contact: <conf>;isfocus
  |<-------|<--------|<-------|<=========|<-------|        |        |  Record-Route は網のあいだで IBCF-A、網 B で IBCF-B
```

見えるものは次のとおりです。

- **網 B のキャプチャ**: UE B1 が会議の URI に送る INVITE と、S-CSCF から IBCF-B への INVITE があります。UE B1 に届く 200 は Contact に `isfocus` 付きの会議の URI を、Record-Route に IBCF-B を持ちます。UE A1 が会議を抜けると、フォーカスが BYE で UE B1 の呼を終えます。
- **網のあいだのキャプチャ**: IBCF-B から IBCF-A への INVITE と、IBCF-A の 200 があります。200 の Contact は網 B と同じ `isfocus` 付きの会議の URI です。Record-Route は、IBCF-A の外側の名前を持つ 1 つだけです。
- **網 A のキャプチャ**: IBCF-A から I-CSCF への INVITE、I-CSCF がサブドメインを引く NAPTR の問い合わせ、MMTel AS を示す SRV の応答、I-CSCF から AS への INVITE とその 200 があります。会議の URI について HSS に問い合わせる LIR はありません。

IBCF は、その URI の中を何も隠しません。フォーカスが書いたものが、そのまま相手網に見えます。このプロジェクトの MMTel AS は、会議の URI をホームドメインのサブドメイン `conf.ims.mnc001.mcc001.3gppnetwork.org` に作り、ポート番号を付けません。このサブドメインはノードの名前ではないので、会議の URI が網 B に網 A のノードの名前を見せることはありません。スクリプトは網 B と網のあいだのキャプチャで `isfocus` 付きの Contact をすべて調べます。ノードの名前を含むものも、ポート番号を持つものもありません。

参加者は、まずダイアログの外で、会議の URI に SUBSCRIBE を送ります（TS 24.147 5.3.1.2）。これは境界を越えません。参加者の網の IBCF が、自分で 403（Forbidden）を返します。5.10.1 は、局所的な方針で要求を断ることを IBCF に認めています（[このプロジェクトで簡略化していること](#このプロジェクトで簡略化していること)）。403 を受けた参加者は、TS 24.147 5.3.1.2 のとおり、会議のセッションのダイアログ内で SUBSCRIBE を送り直します。こちらは、取り決めが SUBSCRIBE と NOTIFY を許していれば、呼のほかの要求と同じく境界を越えます。取り決めに SUBSCRIBE が無ければ、IBCF はどちらにも 405（Method Not Allowed）を返します。取り決めに無いほかのメソッドと同じです。

境界を越えるフォーカスの INVITE は、`internal/ibcf` の試験が 1 つのプロセスの中で両方の向きに動かします（`TestConferenceFocusAcrossTheBorder`、`TestConferenceFocusAnswersAcrossTheBorder`）。`internal/mmtel` の `TestConferenceInvitesAUserOfAnotherNetwork` は、このプロジェクトのフォーカスと網 A の S-CSCF を 1 つのプロセスで動かし、網 B の利用者には IBCF-A の代わりに UA を置きます。UE A1 がその利用者との通話と網 A の利用者との通話を 1 つの会議にまとめ、3 人が互いの音声を聞きます。

`internal/ibcf` の `TestReplacesNamesTheDialogOfTheNextHop` は、Replaces を入れた INVITE を、呼を持つ台とは別の IBCF-A の台を通して、両方の IBCF に通します。`TestAReplacesOfNoCallCrossesAsItCame` は、どの呼も指さない Replaces を通します。`TestConferenceMergesAUserOfTheOtherNetwork` は、このプロジェクトの会議の AS を網 A のフォーカスにして、両方の網の IBCF を通して呼をまとめます。網 B の利用者は、網 A の UE との呼の代わりにフォーカスの呼を受けます。

IBCF は会議の状態も読みません。会議の状態は NOTIFY のボディで運ばれます。TS 24.229 5.10.6.3 は、メディアのアドレスを変換するときに SDP を書き換えるよう IBCF に求め、ほかのボディの扱いは局所的な方針に任せています。例に挙がっているのは、そのまま渡すこと、ボディを取り除くこと、要求を断ることです。このプロジェクトの IBCF は SDP 以外のボディをそのまま渡します。そのため、網 B に何が見えるかはフォーカスが決めます。RFC 4575 5.7 は `<endpoint>` ごとのキーをフォーカスが作るとし、例として Contact と GRUU を挙げています。網 A のフォーカスが参加者の Contact として持っているのは、網 A の UE のアドレスです。網 B の参加者では、参加者の Contact の代わりに IBCF-A が入れた、IBCF-A の内部の名前です。そこで、このプロジェクトの MMTel AS は `<endpoint>` を Contact ではなく `urn:uuid:` の URI で名付けます。会議の状態には、網 A のアドレスもノードの名前も載りません。`internal/ibcf` の `TestConferenceStateAcrossTheBorder` が、このプロジェクトの会議の AS を網 A のフォーカスにして、これを確かめます。

## 相手網でない送信元からの要求

IBCF-A は、外側では、網 B のプロファイルに載せたアドレス（`ibcf.yaml` の `sources`）からの要求だけを受けます。スクリプトは、網のあいだにあり、IBCF-B でも TrGW でもない 172.28.2.99 から、IBCF-A に INVITE と MESSAGE を送ります。IBCF-A は、どちらにも応答せずに捨てます。100（Trying）も、誤りの応答も返しません。網の境界は、取り決めを結んでいない送り手には何も応答しません。そこに SIP のノードがあることさえ、相手に知らせないためです。

```text
172.28.2.99 のホスト        IBCF-A ║ 網 A
  |  INVITE                    |   ║
  |--------------------------->| x ║   （捨てる。172.28.2.99 から送る相手網は無い）
  |  MESSAGE                   |   ║
  |--------------------------->| x ║
  |                            |   ║
  |  （何も返ってこない）      |   ║   （網 A には何も入らない）
```

IBCF-A の SIP のスタックは、手持ちのどのトランザクションにも属さない要求を受けると、何かをする前に、その要求を入れてよいかを IBCF に問い合わせます（`IBCF.Screen`）。相手網でない送信元からの要求なら、IBCF は入れないと返します。スタックはその要求を捨てます。トランザクションを作らず、応答を返さず、要求を先へ渡しません。CANCEL と ACK を含むどのメソッドでも同じです。再送も、そのたびに問い合わせて捨てます。捨てた要求のことは何も記録していないためです。一方、IBCF がすでに通したトランザクションに属する要求（相手網の INVITE の再送など）は、改めて問い合わせません。

見えるものは次のとおりです。

- **網のあいだのキャプチャ**: 172.28.2.99 から IBCF-A への INVITE と MESSAGE があります。172.28.2.99 へ返るのは、IBCF-A の MAC アドレスを知らせる ARP の応答だけです。これは、網のあいだのどのホストにも返ります（`ip.dst == 172.28.2.99` では何も見つかりません）。**Statistics > Flow Graph** では、どちらの要求も応答の無い矢印として描かれます。
- **網 A のキャプチャ**: このホストのものは何もありません。From が `+12025550198` の要求はありません。
- **IBCF-A のログ**: 要求ごとに、`"msg":"discarded a request from an address of no peer network"` が、メソッド、送信元、Call-ID と一緒に出ます。続いて、SIP のスタックの `"msg":"dropped request that the screen refused"` が出ます。

相手網からの要求を境界が断るときは、応答を返します。取り決めの外のメソッドへの 405 などです。相手網は取り決めの内側にいるので、応答で何がいけなかったかを伝えます。TS 24.229 5.10.1 は、IBCF が局所的な方針で 4xx を返して要求を断ることを認めています。TS 24.229 には、P-CSCF にも似た決まりがあります（5.2.6.3.2A）。REGISTER 以外の要求で、UE の IP の対応付け（IP association）のどれにも当たらないものは、100（Trying）を返さずに捨てます。

## IBCF の台が起動し直したとき

呼の 2 つのダイアログは、その INVITE を受けた IBCF の台で動くプロセスの中にあります。そのプロセスが止まると、呼も止まります。しかし両側はそれを知りません。どちらも自分のダイアログを持ち続け、TrGW も呼のコンテキストを持ち続けます。TS 24.229 5.10.2.2 の手順 2 と 5.10.3.2 の手順 2 は、トランスポートプレーンを制御する IBCF に、呼の Contact、CSeq、Record-Route を記録しておくよう求めています。IBCF が自分でセッションを解放できるようにするためです（5.10.2.4、5.10.3.4）。

IBCF の各台は、こうした記録を自分の呼ごとに `Store` に置きます。置き場所は自分の名前の下です。記録には、TrGW のコンテキストと、呼が応答されたあとは 2 つのダイアログが入ります。呼の中で要求が来るたびに、ダイアログを書き直します。TS 24.229 5.10.2.3 と 5.10.3.3 が、後続の要求ごとに Contact と CSeq を記録するよう求めているためです。re-INVITE や UPDATE で、相手が別の Contact に移ることがあります（RFC 3261 12.2）。同じ名前で起動し直した台は、最初に自分の記録を読みます。記録ごとに TrGW のコンテキストを解放し、2 つのダイアログのそれぞれで BYE を送ります。BYE の CSeq は、記録の値より十分に大きくします。記録を書いたあとも、ダイアログが進んでいたかもしれないためです（RFC 3261 12.2.2）。IBCF は、記録ごとに `"msg":"ending a call that an earlier process of this instance left"` をログに出します。

1 つの台の記録はその台の名前の下にあるので、各台は自分の記録だけを、起動したときに 1 回読みます。網の全部の呼を探すことはしません。応答された呼の記録は 2 つのダイアログそれぞれの下にも置きます。Replaces を入れた INVITE を受けた台は、Replaces が指すダイアログから、その 1 件の記録を読みます。呼を持つのがどの台でも同じです（「境界を越える会議」を見てください）。

記録が残るのは、記録を持つ `Store` が残るあいだだけです。ノードの設定に種類が `valkey` の `store` の節があると、ノードは IBCF に `ibcfstore.Store` を渡します。この `Store` は、記録をその Valkey のサーバーに置きます。記録は `ibcf:call:<台>:<ID>` に、台の呼の ID は整列集合（sorted set）の `ibcf:call-ids:<台>` に、ダイアログを持つ呼の台と ID は `ibcf:dialog:<Call-ID>:<自分の tag>:<相手の tag>` に置きます。どのキーも節の `prefix` のあとに続きます。`<台>` は、自網での IBCF の URI のホストです。呼が始まるときと終わるときは、整列集合に自分の ID を 1 つ追加するか消すだけです。そのため、同じ台の呼どうしが 1 つの一覧を取り合うことはありません。作り直した IBCF のコンテナは、サーバーから整列集合を 1 ページずつ読んで、その ID ごとに記録を読み、止まったプロセスの呼を上のとおりに終わらせます。

新しいプロセスは、UA を動かす前に自分の記録を読みます。読めなければ、起動しません。記録を持たずに呼を受けた台は、前のプロセスの呼をいつまでも終わらせないためです。このときノードは `"msg":"node failed"` を、`ibcf: cannot read the calls that an earlier process of <台> left` で始まるエラーと一緒にログに出し、止まります。保存先が応答するようになってから、もう一度起動してください。IBCF の台がいくつもある網では、そのあいだ、ほかの台が新しい呼を受けます。

`store` の節の無いノードは、記録をプロセスのメモリの中に置きます（`ibcf.MemoryStore`）。記録はプロセスと一緒に消えます。この手順書の網の IBCF のノードには `store` の節が無いので、作り直した IBCF のコンテナは空の `Store` で起動し、何も読まず、何も終わらせません。通話中に IBCF-A を作り直すと、次のようになります。

- IBCF-A は `"msg":"ending a call that an earlier process of this instance left"` をログに出しません。
- その呼の中で当事者が送る要求、たとえば UE A1 が切るときの BYE には、新しいプロセスが 481（Call/Transaction Does Not Exist）を返します。新しいプロセスは、そのダイアログを知らないためです（RFC 3261 12.2.2）。IBCF-A の向こう側の当事者には、BYE が届きません。
- TrGW-A は、その呼のコンテキストを持ち続けます。解放するものがいません。

解放そのものは、`internal/ibcf` の試験が見せます。`TestRestartedInstanceEndsTheCallsItLeft` では、台の最初のプロセスが境界を越える呼を持ち、呼を終えずに止まります。次のプロセスは、2 つのダイアログの両方で BYE を送り、TrGW のコンテキストを解放します。この試験は 2 通りに動きます。1 つは、何代かのプロセスがプログラムの中の `Store` を共有する形です。もう 1 つは、Valkey のサーバーの代わりになる共有の保存先の上で、プロセスごとに自分の `ibcfstore.Store` を作る形です。`TestRestartedInstanceEndsACallAtItsNewTarget` は、re-INVITE で当事者が移った先の Contact に BYE が届くことを見せます。

## 呼の中の re-INVITE

通話中の当事者は re-INVITE でセッションを変えます。UE A1 が通話を保留するとき（TS 24.610）や、メディアを別のポートに移すときです。途中の IBCF はこの re-INVITE を、呼の中で届くほかの要求と同じように中継し、応答も最終応答だけでなくすべて中継します。

相手はオファーへのアンサーを信頼性のある 183 に入れて返し、新しいセッションのリソースが確保されるのを待ってから変えることがあります（RFC 3312、TS 24.229 6.1.4.2 の項目 b）。このとき、183 と、それを確認する PRACK と、リソースの確保を伝える UPDATE は、どれも 2 つの IBCF を越えます。それぞれが自分のダイアログのメッセージとして進みます。

```text
 UE A1         IBCF-A          IBCF-B          UE B1
 |  re-INVITE: offer, Require: precondition     |
 |------------->|  re-INVITE     |              |
 |              |===============>|  re-INVITE   |
 |              |                |------------->|
 |              |                |  183: answer, Require: 100rel, RSeq
 |              |  183: RSeq     |<-------------|
 |              |<===============|              |
 |  183: RSeq   |                |              |
 |<-------------|                |              |
 |  PRACK: RAck |                |              |
 |------------->|                |              |
 |  200         |                |              |
 |<-------------|  PRACK: RAck   |              |
 |              |===============>|              |
 |              |  200           |              |
 |              |<===============|  PRACK: RAck |
 |              |                |------------->|
 |              |                |  200         |
 |              |                |<-------------|
 |  UPDATE: リソースを確保した                  |
 |------------->|  UPDATE        |              |
 |              |===============>|  UPDATE      |
 |              |                |------------->|
 |              |                |  200: answer |
 |              |  200: answer   |<-------------|
 |              |<===============|              |
 |  200: answer |                |              |
 |<-------------|                |              |
 |              |                |  200: re-INVITE への応答
 |              |  200           |<-------------|
 |              |<===============|              |
 |  200         |                |              |
 |<-------------|                |              |
 |  ACK         |                |              |
 |------------->|  ACK           |              |
 |              |===============>|  ACK         |
 |              |                |------------->|
```

- **183 はそれが進むダイアログのものです。** RSeq もそのダイアログのもので、確認する PRACK も同じです。IBCF は、re-INVITE を送った側が自分のコピーを確認してから、もう一方のレグの 183 を自分の PRACK で確認します。そのため PRACK は、IBCF が無いときと同じように端から端まで届きます（RFC 3262 4）。相手の 200 を待つと、その間に送った側が PRACK を再送するので（RFC 3261 17.1.2.2）、どの IBCF もボディの無い PRACK には UA と同じようにすぐ 200 を返し、それから自分の PRACK を先へ送ります。PRACK の RAck は自分のダイアログの RSeq と CSeq を書きます（RFC 3262 7.2）。片方が PRACK に入れた新しいオファーは、その PRACK に入って先へ進み（RFC 3262 5）、ほかの SDP と同じように TrGW を通ります。
- **信頼性のあるコピーは信頼性のある応答にだけ作ります。** IBCF が暫定応答を信頼性のあるコピーで渡すのは、その応答が信頼性のある形で届き、かつ re-INVITE が 100rel を提示しているときです。100rel なしで届いた応答は、re-INVITE が 100rel を提示していても、信頼性のないコピーで渡します。そうした応答の SDP はアンサーではありません。信頼性のあるコピーにすると、re-INVITE を送った側はそれをアンサーと受け取り、あとから来る本当のアンサーを読まなくなります（RFC 3261 13.2.1）。どの暫定応答を信頼性のある形で送るかは UAS が決めてよく（RFC 3262 3）、そのダイアログでは IBCF が UAS です。こうした応答の SDP も TrGW を通します。送った側がこれからそのアドレスでメディアを受けることがあるためです。
- **アンサーは 183 に入ったので、re-INVITE への 200 は SDP を持ちません**（RFC 3261 13.2.1、RFC 3262 5）。100rel を提示しなかった側は、コピーを信頼性のない形で受け取っているので、2xx の SDP だけをアンサーとして読みます。そこで IBCF は届いた 200 の空のボディではなく、信頼性のある 183 のアンサーを入れた 200 をその側に送ります。
- **re-INVITE は自分の PRACK と UPDATE を待たせません。** IBCF は片方から届いた要求を届いた順に先へ送り、1 つ前が応答を得てから次を送ります。相手が逆の順で受け取らないようにするためです（RFC 3261 12.2.2）。re-INVITE に最終応答が来るのはこの流れの最後なので、相手が信頼性のある暫定応答を返し、IBCF がそれを信頼性のあるコピーで渡した時点で、そのあとの要求を送れるようにします。そのときには相手が re-INVITE を受け取っていて、IBCF が付けた CSeq も決まっています。最終応答まで待つと、そのコピーへの PRACK と、そのあとの UPDATE が送れません。そうした応答が無ければ、re-INVITE は最終応答まで、2xx がオファーを運ぶときは ACK まで順番を持ちます。
- **PRACK が来なければ re-INVITE も終わります。** re-INVITE を送った側が信頼性のある 183 を 64\*T1、32 秒の間に確認しないと、IBCF は re-INVITE を 500 で終えます。RFC 3262 3 が UAS にそう求めています。すると、もう一方のレグの 183 も PRACK を得られません。相手もその 183 を送ってから 32 秒後に、同じように自分の re-INVITE を終えます。RFC 3262 3 は 2xx 以外の最終応答を PRACK の前に送ることを UAS に認めているので、相手の誤りの応答はその PRACK を待たず、IBCF がすぐに渡します。
- **re-INVITE への CANCEL も境界を越えます。** UE A1 は新しいセッションのリソースを確保できず、アンサーを受け取る前に変更をあきらめて、自分の re-INVITE を取り消すことがあります（RFC 3261 9.1、TS 24.229 6.1.4.2 の項目 b）。IBCF はその CANCEL に 200 を返し、受け取った CANCEL の Reason を付けた自分の CANCEL で、もう一方のダイアログの re-INVITE を取り消します（RFC 3261 9.2、RFC 3326 2）。CANCEL を送れるのは、取り消す要求に暫定応答が返ってからです（RFC 3261 9.1）。そのため、IBCF 自身の re-INVITE が相手の最初の応答をまだ待っているあいだに届いた CANCEL は、その応答が返った時点で出ていきます。
- **取り消された re-INVITE の最終応答は相手が決め、IBCF は自分で作りません。**セッションの変更がもう済んでいるかどうかは、相手にしか分からないためです。相手は、変更していなければ 487（Request Terminated）を返し、セッションは前のままです（RFC 3261 14.1）。変更を済ませていれば、CANCEL を受けたあとでも 2xx を返します（RFC 6141 3.3、3.8）。IBCF はどちらもそのまま渡すので、両側のセッションは同じままです。487 もほかと同じ 2xx 以外の最終応答なので、TrGW のターミネーションは断られたオファーのあとと同じように戻ります。その戻し方は次の節にあり、`TestCancelledReInvitePutsTheTrGWBack` が確かめます。

この回の UE A1 はアンサーの入った信頼性のある 183 のあとで取り消し、UE B1 の 487 が UE A1 まで届きます。

```text
 UE A1         IBCF-A          IBCF-B          UE B1
 |  answer の入った信頼性のある 183 とその PRACK が往復したあと
 |  CANCEL: Reason: SIP;cause=487               |
 |------------->|                |              |
 |  200: CANCEL への応答         |              |
 |<-------------|  CANCEL: Reason: SIP;cause=487
 |              |===============>|              |
 |              |  200: CANCEL への応答         |
 |              |<===============|  CANCEL: Reason: SIP;cause=487
 |              |                |------------->|
 |              |                |  200: CANCEL への応答
 |              |                |<-------------|
 |              |                |  487: re-INVITE への応答
 |              |  487           |<-------------|
 |              |<===============|              |
 |  487         |                |              |
 |<-------------|                |              |
 |  ACK         |                |              |
 |------------->|  ACK           |              |
 |              |===============>|  ACK         |
 |              |                |------------->|
```

このプロジェクトの UE は re-INVITE に最終応答だけを返し、取り消すこともないので、スクリプトのキャプチャにはこれらの流れが出てきません。`internal/b2bua` の試験が、これらの流れを 1 つのプロセスの中で動かします。信頼性のある 183、その PRACK、UPDATE、200 の流れは `TestReliable183ToAReINVITECrossesBothLegs` が、信頼性のない 2 通りのコピーは `TestAnUnreliable183ToAReINVITEIsCopiedUnreliably` と `TestAReINVITEWithout100relKeepsTheAnswerForThe2xx` が、CANCEL とそれが受け取る最終応答は `TestTheCancelOfARelayedReInviteReachesTheFarLeg`、`TestACancelledRelayedReInviteThatTheFarLegAnswersWith2xx`、`TestACancelledRelayedReInviteBeforeAnyAnswerGetsTheFarLegsFinalResponse` が確かめます。MMTel AS も同じように中継します（[付加サービスの手順書](mmtel.md)を参照）。

## TrGW が SDP を受け取らないとき

呼の SDP は、どれも TrGW を通ります。INVITE のオファーも、そのあとの SDP も同じです。UPDATE のオファー、保留のときの re-INVITE のオファー、PRACK の SDP などです。IBCF は SDP ごとに、送った側に面したターミネーションへ、その側がこれからどこで受けるかを `Modify` で伝えます。そのあとで、もう一方の側に向けた TrGW のアドレスを SDP に書きます（TS 24.229 6.7.1.4.1、TS 29.162 9.1.1、9.1.3）。この `Modify` が失敗すると、IBCF は先へ渡す自分の SDP を作れません。届いた SDP には、送った側のアドレスが書いてあります。網内のノードのアドレスか、相手網の TrGW のアドレスです。TS 24.229 5.10.6.3 は、TrGW がアドレスを変換するときは 6.7.1 のとおりに SDP を変えるよう IBCF に求めています。この SDP ではそれができないので、IBCF はこの SDP を境界の向こうへ渡しません。越えると、向こう側は TrGW を通らずに、そのアドレスへ直接 RTP を送ります。網 B は、網 A の中のアドレスを知ることにもなります。

### 要求の SDP

そのような SDP の入った要求は先へ進まず、IBCF が自分で 500（Server Internal Error、RFC 3261 21.5.1）を返します。IBCF がまったく読めない SDP には、境界の検査と同じく 488（Not Acceptable Here）を返し、TrGW には何も頼みません。呼の最初の SDP でも同じです。プロファイルにコーデックの一覧が無いと、境界の検査はその SDP を読まないためです。呼を始める INVITE なら、これで終わりです。発信側は 500 か 488 を受け取り、相手網には INVITE が届かず、IBCF は確保したコンテキストがあれば解放します。呼の中の要求では、そのあとどうなるかが TrGW の応答で決まります。

**TrGW が `Modify` を断り、何も変えなかったとき。** 呼は続きます。

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B
 | 新しい SDP の offer の入った re-INVITE           |
 |------------->|                 |                |
 |              | Modify。UE A1 がこれから受けるアドレス
 |              |---------------->|                |
 |              | 誤り。何も変えていない           |
 |              |<----------------|                |
 |  500         |                 |                |  re-INVITE は先へ進まない
 |<-------------|                 |                |
 |  ACK         |                 |                |
 |------------->|                 |                |
```

- **2xx 以外の最終応答を受け取ると、セッションは要求の前のままです。** re-INVITE については RFC 3261 14.1 が、UPDATE については RFC 3311 5.3 がそう定めています。ダイアログが終わるのは、481 か 408 を受け取ったときと、応答が無かったときだけです（RFC 3261 12.2.1.2）。そのため、IBCF はどれも返しません。メディアは、最後のオファーとアンサーのとおりに TrGW を通り続けます。
- **途中でオファーを先へ渡した IBCF は、自分の TrGW を元に戻します。** IBCF-B が UE A1 のオファーを断ったとき、IBCF-A は、そのオファーの書くアドレスへ送るよう、もう TrGW-A に伝えています。TS 29.162 9.1.1.2 が、オファーを受け取った時点でそうしてよいとしているためです。500 を受け取った UE A1 は、最後のオファーとアンサーのメディアのままです。そこで IBCF-A は、もう一度 `Modify` を送り、TrGW-A がそこへ送るよう戻します。UE B1 の 488 のような、2xx 以外のどの最終応答でも、要求に応答が無かったときでも同じです。TS 29.162 9.1.3 にも TS 24.229 6.7.1 にも、このための手順はありません。RFC 3261 14.1 と RFC 3311 5.3 が残すセッションから、こうなります。TrGW-A がこの `Modify` も受け取らないと、そのターミネーションは、UE A1 がもう受けないアドレスへ送り続けます。そのときは、下のとおり IBCF-A が呼を解放します。
- **信頼性のない暫定応答のアンサーでは、2 つのターミネーションを戻します。** 相手はアンサーを信頼性のない 183 に入れて別のポートで示し、そのあとオファーを断ることがあります。IBCF はこの 183 を先へ渡し、その SDP も TrGW に通します。相手がこれからそのポートでメディアを受けることがあるためです。ただし、そうした応答のセッション記述はアンサーではありません（RFC 3261 13.2.1）。誤りの応答のあとのセッションは最後のオファーとアンサーのものです。そこで IBCF は呼の 2 つのターミネーションを両方戻します。オファーで動かしたものと、183 で動かしたものです。

  信頼性のある 183 のアンサーのあとも、プリコンディションの有無によらず、両方を re-INVITE の前のオファーとアンサーが示す先へ戻します。そのオファーとアンサーは成立していますが、誤りの応答のあと、セッションは re-INVITE の前のままです（RFC 3261 14.1、RFC 6337 3.4）。VoLTE の呼のようにアンサーにプリコンディションが入っていたときは、新しいメディアの用意ができただけです（RFC 6141 3.3）。そのあと相手が、自分の網でリソースを確保できずに 580（Precondition Failure）を返したとき（TS 24.229 6.1.4.3）や、CANCEL のあとに 487 を返したときは、相手は何も変えていません。プリコンディションの無いアンサーのあとは、変更は済んだものとして数えます（同じ条項）。この条項に従う UAS なら re-INVITE に 2xx を返すので、そのあとの誤りの応答は、この条項に従わない UAS か、行き違ったメッセージのあとに来たものです（RFC 6141 3.7）。この誤りの応答は、実際にはセッションを戻す変更を求めるもので、UAC はそれを断れません（RFC 6141 3.2）。そのあと UAC は re-INVITE の前のセッションをもう一度オファーします（RFC 6141 3.4）。このオファーはほかのオファーと同じく TrGW を通ります。IBCF が従うのは、誤りの応答のあとのセッションです。UAS も戻ったかどうかは IBCF には分からず、戻っていない UAS は、この新しいオファーでそのセッションにそろいます。そのあと別のポートを示す信頼性のある 183 が来ても、新しいアンサーにはなりません。信頼性のある応答のうちアンサーになるのは最初の SDP だけです（RFC 6337 3.1.1）。各ターミネーションは、あとの 183 が動かした先から戻ります。`TestRejectedOfferAfterAPreviewGoesBackToTheLastOfferAndAnswer`、`TestRejectedOfferAfterAReliableAnswerGoesBack`、`TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt` がこれを確かめます。

  誤りの応答の前に re-INVITE の中の UPDATE がオファーとアンサーを済ませていたときも同じです。UE がリソースを確保したことを伝える UPDATE にはプリコンディションがあり、これも何も実行しません（RFC 3312 7、RFC 6141 3.3）。メディアをもう一度動かす UPDATE のように、プリコンディションの無いものは変更を実行しています。そのあとの誤りの応答も、RFC 6141 3.3 に従わない UAS か、行き違ったメッセージのあとに来たものです。どちらでも、途中でオファーとアンサーが済んでいても、UAC のセッションは re-INVITE の前のものに戻ります（RFC 6337 3.4）。そのため各ターミネーションは今の送り先から戻ります。UPDATE だけが動かしたターミネーションも戻ります。`TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt` がこれを確かめます。誤りの応答が通るときにまだアンサーを待っている UPDATE は、re-INVITE の中でまだ何もしていません（RFC 3264 4）。その UPDATE を送った側は、オファーを送った時点から、オファーが示す先と、最後のオファーとアンサーが示す先の両方で受けられるようにしています（RFC 3264 8.3.1）。そのため、その側に面したターミネーションはそのままでかまいません。誤りの応答はそのターミネーションをそのままにし、もう一方のターミネーションと、IBCF が呼について保存しているオファーとアンサーを戻します。そのままにするのは、UPDATE の 200 が届いたときに、TrGW を保存しているオファーとアンサーに合わせるためです。誤りの応答のあとで UPDATE に 200 が返ると、もう一方のターミネーションがそのアンサーへ動き、IBCF は UPDATE のオファーとアンサーを保存します。UPDATE が失敗すれば、そのターミネーションも戻ります（RFC 3311 5.3）。このように行き違ったあと、それぞれの当事者がどちらのセッションを持つかは、UAC の新しいオファーに任されています（RFC 6141 3.5、3.4）。UPDATE を生かすのは RFC の規則ではなく、この実装の選択です。UPDATE も re-INVITE とともに消えたと扱う当事者もありえ、新しいオファーまでは両者の見方が食い違うことがあります。`TestUPDATEAnsweredAfterTheErrorOfItsReINVITE` がこれを確かめます。
- **信頼性のある 183 のオファーと、その PRACK のアンサーも数えます。** オファーの無い re-INVITE に、相手が信頼性のある 183 でオファーを返すことがあります。そのときは PRACK がアンサーを運びます（RFC 3262 5）。そのあとのオファーが誤りの応答を受け取ると、IBCF はターミネーションを、この 183 と PRACK が書くアドレスへ戻します。PRACK がオファーに答える前に re-INVITE そのものが失敗したときは（RFC 3262 3 は相手にこれを許しています）、オファーとアンサーは成立していません（RFC 6141 3.3）。相手に面したターミネーションを、最後のオファーとアンサーが示す先へ戻します。PRACK が答えたあとなら、そのオファーとアンサーは成立していますが、信頼性のある 183 のアンサーのあとと同じく、誤りの応答のあとのセッションは re-INVITE の前のものです（RFC 3261 14.1、RFC 6141 3.1）。両方のターミネーションを、re-INVITE の前のオファーとアンサーが示す先へ戻します。`TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack` と `TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack` がこの 2 通りを確かめます。発信側は、誤りの応答が届く前に、アンサーを入れた PRACK を送っていることがあります。IBCF が誤りの応答を渡す前にその PRACK が IBCF に届けば、PRACK は着信側へ渡り、着信側はそれも処理します（RFC 3262 3）。その SDP は何にも答えていません。SDP は TrGW のアドレスを示し、TrGW には何も伝えません。`TestPRACKAfterTheFailureOfItsReINVITEChangesNothing` がこれを確かめます。誤りの応答を渡したあとに届いた PRACK には、その区間の UAS である IBCF が自分で 200 を返します。また、相手が INVITE のアンサーを信頼性のない 183 にだけ入れ、SDP の無い 200 を返すこともあります。RFC 3261 13.3.1.4 では、この 200 がアンサーを運ぶことになっています。発信側は、最初に受け取ったセッション記述をアンサーとして扱い、そのまま使います（RFC 3261 13.2.1、RFC 6337 3.1.1）。そこで IBCF は、200 が届いた時点で、その 183 をアンサーとして数えます。この 2 通りは `TestRejectedOfferGoesBackToTheAnswerInAPRACK` と `TestRejectedOfferAfterAPreviewGoesBackToTheLastOfferAndAnswer` が確かめます。
- **最後のオファーとアンサーは、要求が失敗した時点のものです。** re-INVITE への 2xx が相手側の UPDATE と行き違い、その UPDATE が 491 で断られることがあります（RFC 6337 4.1）。その UPDATE のあとのセッションは、re-INVITE とその 2xx のものです（RFC 3311 5.3）。そのため、UPDATE のオファーが動かしたターミネーションは、その 2xx のアンサーへ戻ります。`TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer` がこれを確かめます。
- **網 B からのオファー** では、たとえば UE B1 の UPDATE のオファーでは、網 B に面したターミネーションに `Modify` を送ります。500 は IBCF-B へ返り、IBCF-B がそれを UE B1 に渡します。UE A1 には何も届きません。
- **送った側は、あとでオファーを送り直せます**（RFC 3261 21.5.1）。
- **どの応答が「何も変えていない」ことを表すか。** メディア中継ノードは、誤りを返した要求を何も実行しません。制御 API で返したときも、H.248 の Error 記述子で返したときも同じです。例外は、そのコンテキストやターミネーションが無いという誤りで、次に扱います。

UE A1 の re-INVITE のオファーを IBCF-B が断ったときは、IBCF-A が TrGW-A を元に戻します。

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          TrGW-B
 | 新しい SDP の offer の入った re-INVITE           |               |
 |------------->| Modify。UE A1 がこれから受けるアドレス           |
 |              |---------------->|                |               |
 |              |  re-INVITE      |                |               |
 |              |=================================>| Modify        |
 |              |                 |                |-------------->|
 |              |                 |                | 誤り。何も変えていない
 |              |                 |                |<--------------|
 |              |  500            |                |               |
 |              |<=================================|               |
 |              | Modify。UE A1 がそれまで受けていたアドレス        |
 |              |---------------->|                |               |
 |  500         |                 |                |               |
 |<-------------|                 |                |               |
```

**TrGW が時間内に応答しないとき、コンテキストを失っているとき。** IBCF は 500 を返し、そのあとで呼を解放します。

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          UE B1
 | re-INVITE    |                 |                |               |
 |------------->| Modify          |                |               |
 |              |---------------->|                |               |
 |              | 時間内に応答が無い、またはコンテキストが無い
 |  500         |                 |                |               |
 |<-------------|                 |                |               |
 |  BYE         |                 |                |               |
 |<-------------|  BYE            |                |               |
 |              |=================================>|  BYE          |
 |              |                 |                |-------------->|
 |              | Subtract        |                |               |  IBCF-B も TrGW-B のコンテキストを解放する
 |              |---------------->|                |               |
```

- **応答が遅れた TrGW は、`Modify` を実行したかもしれません。** そのときターミネーションは、UE A1 が 500 を受け取った SDP のアドレスへ送ります。UE A1 は、もうそこではメディアを受けません。IBCF にはどちらか分からないので、呼を終わらせます。
- **コンテキストを失った TrGW** は、コンテキストを持たずに起動し直したときのように、もう呼のメディアを運んでいません。このあとのオファーも、同じように断ります。
- **TS 24.229 5.10.2.4 と 5.10.3.4** は、トランスポートプレーンを制御する IBCF が、トランスポートプレーンの異常を知ったときに、自分で呼を解放することを認めています。IBCF は、2 つのダイアログについて記録しておいたことから、両側に BYE を送ります。相手網の IBCF は、ほかの BYE のときと同じく、自分のダイアログとコンテキストを終わらせます。この 2 つの条項は BYE に Reason を求めていないので、IBCF は Reason を入れません。
- **呼が応答される前**は、BYE を送るダイアログがまだありません。発信側は INVITE への 500 を受け取り（RFC 3261 21.5.1）、向こう側へ送った INVITE は取り消されます（RFC 3261 9.1）。TS 24.229 5.10.2.4 と 5.10.3.4 が扱うのは BYE だけです。

**要求が、着信側の信頼性のある応答への PRACK のとき。** TrGW の応答にかかわらず、IBCF は INVITE を終わらせます。着信側の信頼性のある応答には PRACK が届かなくなり、着信側が INVITE を 5xx で終わらせるのは、その応答が PRACK を 64*T1、つまり 32 秒待ったあとになるためです（RFC 3262 3）。発信側の PRACK は、発信側が受け取った信頼性のある応答に合っているので、IBCF は 200 を返します（RFC 3262 3）。そのあとで INVITE に 500 を返し、着信側に CANCEL を送ります。RFC 6337 2.3 は、PRACK の中身を受け入れられない UAS が、INVITE を誤りの応答で終わらせることを認めています。新しいオファーの入った PRACK には、200 ではなく 500 を返します。その 200 にはアンサーを入れる必要があるためです（RFC 3262 5）。100rel を必須にした発信側は、すべての暫定応答を信頼性のある形で受け取ります（RFC 3262 3）。着信側が 100rel を付けずに送った応答のコピーも同じです。そうしたコピーへの、新しいオファーの入った PRACK は、UPDATE として先へ送ります（RFC 3311 5.1）。IBCF はそれを UPDATE と同じように断るので、呼が続くこともあります。

`internal/ibcf` の試験は、一方の側の `Modify` を断る TrGW を使って、これらの流れを 1 つのプロセスの中で動かします。`TestRejectedOfferPutsTheTrGWBack`、`TestRejectedOfferEndsTheCallWhenTheTrGWDoesNotGoBack`、`TestRefusedOfferOfTheINVITEIsRejected`、`TestRefusedOfferWithinTheCallIsRejected`、`TestOfferWithinTheCallEndsTheCallWhenTheTrGWMayHaveTakenIt`、`TestRefusedSDPOfAPRACKEndsTheINVITE`、`TestRefusedOfferOfAPRACKSentOnAsAnUPDATEKeepsTheCall` です。

### 応答と ACK の SDP

応答と ACK は、誰も断れません。それに、送った側は、その SDP が表すセッションをもう受け入れています。オファーにアンサーを返したか、2xx でオファーしたかのどちらかです。それでも IBCF は、上と同じ理由で、その SDP を先へ渡しません。そのため、TrGW の応答にかかわらず、呼は続けられません。IBCF は上と同じく呼を解放します。呼が応答されたあとは、TS 24.229 5.10.2.4 と 5.10.3.4 のとおりに両側に BYE を送り、応答される前は RFC 3261 の 500 と CANCEL で終わらせます。応答は境界を越えません。

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          UE B1
 | INVITE       |                 |                |               |
 |------------->|=================================>|-------------->|
 |              |                 |                | answer の入った 183
 |              |<=================================|<--------------|
 |              | Modify。TrGW-B が受けるアドレス  |               |
 |              |---------------->|                |               |
 |              | 誤り            |                |               |
 |              |<----------------|                |               |
 |  500         |                 |                |               |  183 は先へ進まない
 |<-------------|  CANCEL         |                |               |
 |              |=================================>|  CANCEL       |
 |              |                 |                |-------------->|
 |              | Subtract        |                |               |
 |              |---------------->|                |               |
```

- **INVITE への暫定応答**、たとえばアンサーの入った信頼性のある 183 では、発信側は INVITE への 500 を受け取り、着信側へ送った INVITE は取り消されます。
- **INVITE への 200** では、発信側はその代わりに 500 を受け取ります。IBCF は 200 に ACK を返し、着信側に BYE を送ります。
- **呼の中の要求への 2xx** では、要求はその代わりに 500 を受け取り、両側に BYE が届きます。網 B からの要求、たとえば UE B1 の UPDATE は、IBCF-B を通って IBCF-A に届きます。IBCF-B は、先に送られた 500 より前に、IBCF-A の BYE を受け取ることがあります。そのときは、ダイアログが終わって残った要求として、UPDATE に 487（Request Terminated）を返します（RFC 3261 15.1.2）。
- **ACK のアンサー** では、つまり 200 にオファーが入っていた INVITE のあとでは、IBCF は 200 にそのアンサーを入れずに ACK を返し、両側に BYE を送ります。RFC 3261 13.2.2.4 は、2xx のオファーを受け入れない UAC に、ACK に正しいアンサーを入れるよう求めています。そこで ACK には、オファーのすべてのストリームを、同じ順序でポート 0 にして断る SDP を入れ（RFC 3264 6）、すぐに BYE を送ります。

IBCF が読めない SDP が応答に入っていたときも、同じように呼を終わらせます。オファーの無い INVITE への 183 や 200 に入ったオファーなどです。

`internal/ibcf` の試験 `TestRefusedAnswerOfTheINVITEEndsTheCall`、`TestRefusedAnswerWithinTheCallEndsTheCall`、`TestRefusedAnswerInTheACKEndsTheCall` が、網に入る SDP と網から出る SDP のそれぞれについて、これらの流れを見せます。IBCF が読めない SDP についての流れは、`TestUnreadableSDPOfTheINVITEIsRejected`、`TestUnreadableOfferInAResponseEndsTheCall`、`TestUnreadableSDPWithinTheCallGets488` が見せます。

## 境界のトラヒックの統計

IBCF の各台は、通したものと断ったものを、相手網ごとに数えます。事業者が見るための統計です。TS 32.409 4.11 は、IBCF が数える測定として、他の網のドメインからのセッションとそこへのセッション、それらへの 403（Forbidden）を挙げています。次のカウンタは、それを相手網ごとに分け、ほかの断り方も数えます。

| カウンタ | ラベル | 数えるもの |
| --- | --- | --- |
| `ims_ibcf_session_attempts_total` | `peer`、`direction` | IBCF が境界の向こうへ送った最初の INVITE（TS 32.409 4.11.1、4.11.3） |
| `ims_ibcf_session_failures_total` | `peer`、`direction`、`status` | それに境界の向こうから戻った、2xx 以外の最終応答。4.11.4 の 403 もここに入る |
| `ims_ibcf_requests_rejected_total` | `peer`、`direction`、`method`、`status` | IBCF が先へ送らず、自分で応答した要求。プロファイルによる拒否（405、420、488、404）、ダイアログの外の SUBSCRIBE への 403、相手が応答しないときの 504、どの相手網にも向かわない要求への 404（相手網は `other`） |
| `ims_ibcf_requests_discarded_total` | `reason`、`method` | 応答せずに捨てた要求。理由は、相手網でないアドレスからの要求なら `unknown_source` です。IBCF の SIP のスタックが、要求を入れてよいかを IBCF に問い合わせたとき（`IBCF.Screen`）に数えます。応答が無いので、1 つ上の行では数えません。 |

`direction` は、自網から出ていく要求なら `exit`、入ってくる要求なら `entry` です。どのラベルも、値の集合が決まっています。設定した相手網の名前、TS 29.165 Table 6.1 のメソッド、IBCF が返す応答コードです。それ以外の値は `other` で数えます。IBCF は、渡された `internal/metrics` のレジストリにカウンタを登録します。レジストリは Prometheus のテキストの形式で書き出します。Compose が動かす IBCF のノードは、そのレジストリを外に出しません。数はプロセスの中にとどまり、この手順書の網では見えません。`internal/ibcf` の試験は、レジストリから値を読んでいます。

## 信頼ドメイン

2 つの事業者には取り決めがあるので、互いに相手の信頼ドメインに入ります（プロファイルの `trusted: true`、TS 24.229 4.4.1）。P-Asserted-Identity は境界を越え、UE B1 は発信者が誰かを知ります（4.4.2）。P-Access-Network-Info と P-Charging-Vector も越えます。P-Charging-Function-Addresses は決して越えません（5.10.2.2 の手順 9）。

`trusted: false` にすると、IBCF は TS 24.229 4.4 のヘッダを境界で消します。UE B1 には、発信者の番号の無い着信が届きます。P-Charging-Vector も消え（5.10.3.2）、着信した網の I-CSCF が新しい icid-value を付けます（5.3.2.1）。スクリプトのシナリオでは使っていません。プロファイルを書き換えて試してください。

## プロファイル

網 A の網 B との取り決めは `deploy/interconnect/profiles/network-b.yaml`、網 B の網 A との取り決めは `network-a.yaml` です。TS 29.165 の Annex C は、こうした選択を、2 つの事業者が書き込む選択項目（option item）として並べています。プロファイルの項目は、このプロジェクトの IBCF が使うものだけです。

| 項目 | 決めること | 参照 |
| --- | --- | --- |
| `name`、`domain` | 相手網と、SIP URI にして送る番号のホスト | TS 29.165 8.1 |
| `trusted` | 相手が信頼ドメインに入るか | TS 24.229 4.4 |
| `transports` | 送るときのトランスポート。先に書いたものを優先する | TS 29.165 6.2 |
| `methods` | 取り決めで使う任意のメソッド（MESSAGE など） | TS 29.165 Table 6.1 |
| `option_tags` | オプションタグごとの `pass`、`remove`、`reject`。`remove` は境界を越える要求と、IBCF 自身が相手網に送るすべてのものからオプションタグを外し、`reject` では、その機能を必須にした要求に IBCF が 420 を返す | TS 29.165 Table 6.1.3.1（100rel は項目 18、precondition は項目 20）、RFC 3261 8.2.2.3 |
| `headers` | ヘッダを消したり書き換えたりする事業者の規則 | TS 24.229 5.10.6.2 |
| `number_format`、`local_numbers`、`allow_local_numbers` | 番号の形式と、国内形式の番号を国際形式にする方法 | TS 29.165 8.1、RFC 3966 5.1.5 |
| `codecs` | 相手網が受けるペイロードの形式 | TS 29.165 7.1 |

`IBCF_A_PROFILE` と `IBCF_B_PROFILE` で、IBCF に別のファイルを選べます。Compose はその IBCF を新しいプロファイルで起動し直します。その IBCF を通る通話中の呼は失われます。呼のダイアログは止まったプロセスの中にあり、新しいプロセスにはその記録が無いためです（「IBCF の台が起動し直したとき」の節）。プロファイルは呼のあいだに変えてください。

`deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` は、TTC JJ-90.30 にならった、日本の網間接続の形を示す例です。どのシナリオも使いません。示しているのはプロファイルの形で、標準の値ではありません（[TS 29.165、GSMA IR.95、TTC との対応](#ts-29165gsma-ir95ttc-との対応)）。

## プロファイルが食い違うとき

次のシナリオは、食い違った取り決めで呼が失敗する様子と、取り決めを直して通る様子を見せます。スクリプトは次の 2 つを実行します。コマンドの前に `C="docker compose -f compose.yaml -f deploy/interconnect/compose.yaml"` としておきます。UE B1 には、「動かす」の節のように着信を待たせておきます。

| シナリオ | 食い違ったプロファイル | 起きること | 直したプロファイル |
| --- | --- | --- | --- |
| コーデック | `IBCF_B_PROFILE=network-a-amr-wb-only.yaml $C up -d ibcf-b` | 網 B は AMR-WB だけを受け、UE A1 は PCMU をオファーします。IBCF-B はオファーから音声のコーデックを全部外し、488（Not Acceptable Here）を返します（TS 29.165 7.1）。 | PCMU を載せた `network-a.yaml` |
| 番号 | `IBCF_A_PROFILE=network-b-local-numbers.yaml $C up -d ibcf-a` のあと `$C run --rm ue call "sip:2025550151;phone-context=+1@ims.mnc002.mcc001.3gppnetwork.org;user=phone"` | IBCF-A は国内形式の番号をそのまま通します。網 B のプロファイルは国際形式の番号しか認めないので（TS 29.165 8.1）、IBCF-B は局所的な方針で INVITE に 404（Not Found）を返します（TS 24.229 5.10.1）。 | `network-b-global-numbers.yaml`。IBCF-A が送る前に `+12025550151` に直す |

失敗させているのは、取り決めに従った IBCF です。UE ではありません。網のあいだの INVITE と網 B に届く INVITE を比べたり、488 を送った IBCF のキャプチャを見たりしてください。取り決めに無いメソッドには、IBCF が 405（Method Not Allowed）を返します（TS 29.165 Table 6.1）。スクリプトのシナリオはそうした要求を送りません。`internal/ibcf` の `TestMismatchedProfiles` が、MESSAGE で確かめています。

プリコンディションの仕組みも、II-NNI では任意の機能です（TS 29.165 Table 6.1.3.1 の項目 20）。使うかどうかは事業者が取り決めます（Table C.3.1.2）。ただし、呼がこの仕組みを使うかどうかを決めるのは、境界ではなく呼の両端です。Supported に `precondition` を入れるだけの INVITE には、この仕組みを持たない着信者が、プリコンディションの無いアンサーを返します（RFC 3312 11）。この仕組みを必須にした INVITE には、その着信者が 420 を返します（RFC 3261 8.2.2.3）。プロファイルに `precondition: reject` と書くと、発信側のダイアログの UAS として、IBCF が自分でその 420 を返します。プロファイルで precondition を `remove` にはできません。tag だけが消え、SDP にはプリコンディションの属性が残るためです。

`remove` は `100rel` や `timer` のように、ヘッダだけで成り立つ機能のためのものです。IBCF は境界を越える要求から、どちら向きでもその tag を外します。相手網とのダイアログで IBCF 自身の UA が送るもの、つまりダイアログの中の要求と応答の Supported と、信頼性のある暫定応答の Require からも外します。さらに、相手網からの要求はその tag を外してから読むので、IBCF のほうからも相手網とその機能を使いません。`100rel: remove` なら、IBCF が相手網に送る 183 は信頼性のある暫定応答にならず、相手網もその 183 に PRACK を返しません（RFC 3262 3）。自網とのダイアログでは、IBCF はこれまでどおりその機能を使います。

## 網をまたぐショートメッセージ

ほかの網の利用者へのショートメッセージは、SIP ではなく Diameter で境界を越えます。送信者の網の SC は、TS 23.204 6.4 の SMS-GMSC として働きます。受信者の網の HSS に S6c で配送先を問い合わせ、その網の IP-SM-GW に SGd でショートメッセージを渡します。どちらも、2 つの網の Diameter Edge Agent（DEA）を通ります。網のあいだにつながる Diameter のノードは、DEA だけです（[Diameter Edge Agent（DEA）](#diameter-edge-agentdea)）。網の中の区間、つまり UE と IP-SM-GW のあいだと、IP-SM-GW と SC のあいだは、[SMS の手順書](sms.md) と同じです。

```text
UE A1  IP-SM-GW-A  SC-A   DEA-A  ║  DEA-B   HSS-B  IP-SM-GW-B   UE B1
  |MESSAGE |         |      |    ║    |       |        |          |
  |------->| OFR (1) |      |    ║    |       |        |          |
  |        |-------->|      |    ║    |       |        |          |
  | submit report    | SRR (2)   ║    |       |        |          |
  |<-------|<--------|----->|==========>| (3) |        |          |
  |        |         |      |    ║    |------>| SRR (4)|          |
  |        |         |      |    ║    |       |------->| (5)      |
  |        |         |  SRA、MT Correlation ID (6)     |          |
  |        |         |<-----|<==========|<----|<-------|          |
  |        |         | TFR (7)   ║    |       |        |          |
  |        |         |----->|==========>|--------------->| (8)    |
  |        |         |      |    ║    |       |        | MESSAGE  |
  |        |         |      |    ║    |       |        |--------->|
  |        |         |      |    ║    |       |        |<---------|
  |        |         |  TFA (9)  ║    |       | delivery report   |
  |        |         |<-----|<==========|<---------------|        |
  | status report、TP-ST 0  ║    |       |        |          |
  |<-------|<--------|      |    ║    |       |        |          |
```

1. UE A1 は、SMS の手順書と同じように、自網の SC にショートメッセージを送ります。網 A の IP-SM-GW が、それを OFR で SC に渡します。SC は、受け取る前に、その番号の利用者がいるかを確かめます（TS 23.040 8.2.2）。この確認の SRR は、手順 2 の SRR と同じ経路を通ります。UE A1 には submit report が届きます。
2. SC は、`+12025550151` の網を `number_ranges`（`deploy/interconnect/a/sc.yaml`）で引きます。範囲 `+1202555015` は網 B で、MCC は 001、MNC は 02 です。SC は、網 B の TS 23.003 19.2 の realm `epc.mnc002.mcc001.3gppnetwork.org` を Destination-Realm に入れ、Destination-Host を入れずに、SRR を DEA-A に送ります。SC が知っているのは受信者の網の MCC と MNC で、その網の HSS の名前ではないためです（TS 29.338 5.3.1.1.2）。
3. DEA-A は、この realm の経路で DEA-B に送り、SRR は網のあいだを渡ります。DEA-A は、要求が来た相手である SC の Route-Record を追加し、自分の接続の Hop-by-Hop Identifier に付け替えます（RFC 6733 6.1.9）。
4. DEA-B は、この realm の S6c の経路で、網 B の HSS に送ります。網 B の HSS は、自網のドメインに加えて `epc.mnc002.mcc001.3gppnetwork.org` も自分で処理します。
5. UE B1 には網 B の IP-SM-GW が登録されているので、HSS は Diameter のプロキシとして SRR をその IP-SM-GW に回します（TS 29.338 5.3.1.1.3）。
6. IP-SM-GW は、登録で UE B1 を知っているので、HSS に代わって応答します。serving node には自分の名前を、User-Name には IMSI の代わりに MT Correlation ID を入れます（TS 23.204 6.4 の手順 3c、TS 23.040 3.2.7a）。応答は、要求が来た経路を戻ります。UE B1 の IMSI は網 B の外に出ません。
7. SC は、SRA が名指した IP-SM-GW に TFR を送ります。Destination-Host は `ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`、Destination-Realm は `ims.mnc002.mcc001.3gppnetwork.org`、User-Name は MT Correlation ID です（TS 29.338 6.3.1.2）。SC はそのノードと接続していないので、TFR は DEA-A に行きます。DEA-A は、この realm の経路で DEA-B に送ります。
8. その IP-SM-GW は DEA-B に接続しているので、DEA-B は Destination-Host でそこに送ります（RFC 6733 6.1.5）。IP-SM-GW は、MT Correlation ID から UE B1 を引き、自網のショートメッセージと同じように SMS-DELIVER を MESSAGE で届けます。RP-OA は網 A の SC です。UE B1 は `"from":"+12025550101"` を付けて `"msg":"sms received"` をログに出します。
9. UE B1 の delivery report で IP-SM-GW の配達が終わり、IP-SM-GW は TFA を返します。TFA は DEA を通って戻ります。これで網 A の SC は、ショートメッセージが届いたことを知り、UE A1 への status report は TP-ST 0（SME がショートメッセージを受け取った）になります（TS 23.040 9.2.3.15）。網 B の IP-SM-GW は、自網の中と同じく、配達を自網の HSS に報告します。

網 A のキャプチャでは、SRR、TFR とそれらの応答は、SC（172.28.0.71）と DEA-A（172.28.0.92）のあいだにあります。網のあいだでは DEA-A（172.28.2.12）と DEA-B（172.28.2.22）のあいだにあり、TFR の SM-RP-UI に TPDU が入っています。網 B では、SRR は DEA-B から HSS へ行き、HSS から IP-SM-GW へは、DEA-B の Route-Record を付けて回ります。

### 逆の向き（網 B から網 A へ）

UE B1 から UE A1 へのショートメッセージも、網を入れ替えて同じ手順をたどります。UE B1 は網 B の SC `+12025550150` に送り（`-sc +12025550150`）、網 B の IP-SM-GW が SGd でそれを渡します。網 B の SC は、`+12025550101` を網 A の範囲 `+120255501` で引き、realm `epc.mnc001.mcc001.3gppnetwork.org` で、DEA-B と DEA-A を通して網 A の HSS に SRR を送ります。網 A の HSS は、それを網 A の IP-SM-GW に回し、TFR は DEA を通ってその IP-SM-GW に届きます。UE A1 は `"from":"+12025550151"` を付けて `"msg":"sms received"` をログに出します。SMS-DELIVER の RP-OA は網 B の SC `12025550150` で、UE B1 への status report は TP-ST 0 になります。

### 受信者がショートメッセージを受けないとき

スクリプトは続けて、UE B1 を登録したままにして、どのショートメッセージにも 480（Temporarily Unavailable）を返させます。そこへ UE A1 がもう 1 通送ります。ショートメッセージは網 A の SC で待ち、UE B1 が戻ってから届きます。

```text
 SC-A    DEA-A  ║  DEA-B   HSS-B  IP-SM-GW-B   UE B1
  | SRR、SRA、TFR は前と同じ ║    |        |          |
  |----->|==========>|------------------->| MESSAGE  |
  |      |  ║        |      |        |--------->|
  |      |  ║        |      |        |<---------| 480 (1)
  |  TFA、DIAMETER_ERROR_ABSENT_USER (2)  |          |
  |<-----|<==========|<-------------------|          |
  |      |  ║        |      | RDR (3) |          |
  |      |  ║        |      |<--------|          |
  | RDR (4)  ║       |      |        |          |
  |----->|==========>|----->|        |          |
  |      |  ║        |      |        | REGISTER (5)
  |      |  ║        |      | Ready-For-SM      |<---------|
  |      |  ║        |      |<--------|          |
  |      | ALR (6)   |      |        |          |
  |<-----|<==========|<-----|        |          |
  | SRR、SRA、TFR、TFA (7)   |        |          |
  |----->|==========>|------------------->|--------->|
```

1. 網 B の IP-SM-GW は MESSAGE を届け、UE B1 は 480 を返します。この 480 は、ショートメッセージが届かない UE について網が返す 480 の代わりです。S-CSCF は、利用者の contact に送れるものが残っていないときに 480 を返します（TS 24.229 5.4.3.3 の手順 10）。IP-SM-GW には同じ 480 が届き、不在の加入者として扱います。MESSAGE を受け取ったうえでショートメッセージを断る UE は、480 ではなく、delivery report の RP-ERROR を返します。RP-Cause 22 はメモリが一杯であることで、UE のメモリの通知で終わります（[SMS の手順書](sms.md)）。ほかの原因は、知らせで終わらない誤りです。
2. IP-SM-GW は TFR に DIAMETER_ERROR_ABSENT_USER で応答し、その応答は DEA を通って戻ります。網 A の SC はショートメッセージを預かったままにします。
3. 網 B の IP-SM-GW は、SM-Delivery-Cause を ABSENT_USER にし、ショートメッセージの SC のアドレス `12025550100` を入れた RDR で、不在を自網の HSS に報告します（TS 23.204 6.5a の手順 17）。HSS は、そのアドレスを UE B1 の message waiting data に書き、UNRI を立てます。
4. 網 A の SC も、SMS-GMSC として同じ失敗を報告します（TS 29.338 5.2.3.2）。その RDR は、SRR と同じく realm `epc.mnc002.mcc001.3gppnetwork.org` で、DEA を通って網 B の HSS に届きます。HSS はこれに応答しますが、IP-SM-GW が報告しているので、中身は使いません（TS 23.204 6.5a の手順 19）。
5. UE B1 は、ショートメッセージをまた受けるようにし、登録し直します。UE B1 がするのはそれだけです。第三者 REGISTER で網 B の IP-SM-GW は UE B1 が戻ったことを知り、自網の中と同じく Ready-For-SM で HSS に伝えます（TS 23.204 6.5b の手順 2）。
6. 網 B の HSS は、message waiting data にあるアドレスの SC に ALR を送ります。`deploy/interconnect/b/hss.yaml` の `service_centres` は、そのアドレスに名前 `sc.ims.mnc001.mcc001.3gppnetwork.org` と realm `ims.mnc001.mcc001.3gppnetwork.org` を与えます。この realm は網 B のものではないので、ALR は DEA-B が開いた接続で DEA-B に送られます。Destination-Host はその名前、Destination-Realm はその realm です（TS 29.338 5.3.1.2）。DEA-B は DEA-A に送り、DEA-A は、SC が開いた接続でその SC に送ります。
7. SC は届け直します。新しい SRR を HSS がまた IP-SM-GW に回し、その応答の MT Correlation ID で新しい TFR を送ります。今度は UE B1 が受け取ります。

UE B1 の 2 つの操作は、`ue ctl sms-availability off` と `ue ctl register` です（「動かす」の節にあります）。網 B の HSS は、手順 3 のあとで `"service_centres":["12025550100"]` と `"unri":true` を付けた `"msg":"message waiting data"` をログに出し、手順 4 の報告は中身を使わない報告としてログに出します。

`internal/ipsmgw/othernetwork_test.go` の `TestShortMessageFromAnotherNetworkThroughTheDEAs` は、この手順を 1 つのプロセスの中で動かします。受信者の網の HSS と IP-SM-GW、送信者の網の SC、2 つの DEA を、本物の Diameter の接続でつなぎます。HSS に届いた SRR の realm と Route-Record、回された SRR、DEA を通って IMSI の代わりに MT Correlation ID で届く TFR、不在の 2 つの報告、DEA を通る ALR、2 回目の配達、TP-ST 0 の status report を確かめます。

## Diameter Edge Agent（DEA）

この手順書の網は、どちらも Diameter Edge Agent（DEA）を置いています。役割 `dea` のノードで、`deploy/interconnect/a/dea.yaml` の `dea-a` と `deploy/interconnect/b/dea.yaml` の `dea-b` です。DEA は網の境界にある Diameter のリレーのエージェントで、ほかの網とのあいだで Diameter が網に出入りする唯一の地点になります（GSMA IR.88 3.1.3.2）。網の中でほかの網に届く Diameter のノードが DEA に接続します。ほかの網への要求を DEA を通して送る SC と、ほかの網の SC の TFR をその接続で受け取る IP-SM-GW です。DEA は自網の HSS と、相手の網ごとの DEA に接続します。この手順書の 2 つの DEA は、網のあいだで直接つながります。GSMA IR.88 3.1.3.3 が Bilateral Transport only と呼ぶ形で、2 つの DEA のあいだに Diameter のエージェントはありません。それぞれ、相手網が網のあいだの DNS に載せている名前（DEA-B なら `dea.nni.mnc002.example.net`）で接続します。I-CSCF、S-CSCF、MMTel AS は、今までどおり DEA を通さずに Cx と Sh で HSS と話します。DEA を通るのは、網の外に出る Diameter だけです。

リレーは要求のヘッダと経路の AVP だけを読み、ほかは読みません（RFC 6733 2.8.1、6.1.9）。そのため、1 つのノードで S6c も SGd も、ほかのアプリケーションも同じように中継します。CER と CEA ではアプリケーションの代わりに Relay の Application Id（0xffffffff）を示し、相手はそれをすべてのアプリケーションに対応しているものと受け取ります（RFC 6733 2.4）。GSMA IR.88 3.1.3.4 は、リレーがほかの網に向けてこれを示すとしています。

DEA は要求ごとに次の順で判断します（`internal/diameter/relay.go` の `relay`）。

1. Route-Record に自分の名前があれば、要求が一回りして戻ってきたので、DIAMETER_LOOP_DETECTED で応答します（RFC 6733 6.1.3）。
2. DEA 自身に宛てた要求（Destination-Host が DEA のもの、Destination-Host も Destination-Realm も無いもの、P ビットが 0 のもの）は、DEA のアプリケーションに宛てたものです。DEA はアプリケーションを持たないので、DIAMETER_APPLICATION_UNSUPPORTED で応答します（RFC 6733 3、6.1.4）。
3. Destination-Host が DEA に接続している相手なら、その相手が最初の送り先です（RFC 6733 6.1.5）。ほかの網から名前で指されるノード（たとえば、SRR に自分の名前で応答した IP-SM-GW）には、この経路で要求が届きます。
4. 経路表で、Destination-Realm と Application Id から送り先を決めます。その realm のそのアプリケーションの経路、その realm のすべてのアプリケーションの経路、既定の経路の順に探します（RFC 6733 2.7、6.1.6）。どの経路も指さない realm には DIAMETER_REALM_NOT_SERVED で応答します。
5. 要求の Route-Record にすでにある送り先と、そのアプリケーションも Relay の Application Id も示さなかった送り先は外します（RFC 6733 6.1.7、2.7）。送り先が残らないときと、どの送り先も要求を受け取らなかったときは、DIAMETER_UNABLE_TO_DELIVER で応答します。

要求は受け取ったままの形で、AVP の後ろに、受け取った相手の Route-Record を追加し、次の接続の Hop-by-Hop Identifier を付けて送ります。End-to-End Identifier、Origin-Host、そのほかの AVP は、DEA の辞書に無いアプリケーションのものも、送り手が書いたまま残ります（RFC 6733 6.1.9、6.3）。辞書のとおりに復号できない AVP も同じです。

AVP の Length がメッセージの終わりを越える要求と、AVP のヘッダが途中で切れている要求は、そのままの形で送れません。DEA はこれに DIAMETER_INVALID_AVP_LENGTH で応答し、その AVP のヘッダのコピーを Failed-AVP に入れます（RFC 6733 7.1.5、7.5）。

応答は要求の Hop-by-Hop Identifier に戻して、要求を受け取った相手に返します。Result-Code は応答したノードが書いたままです（RFC 6733 6.2.2）。

応答が来る前に送り先が接続を閉じたときは、その送り先が要求を受け取っていたかもしれないので、経路の次の送り先に T フラグを付けて送ります（RFC 6733 5.5.4）。

送り先が DIAMETER_TOO_BUSY で応答したときも、経路の次の送り先に送ります。RFC 6733 7.1.3 はこの応答を受けたノードにほかの相手へ送るよう求めています。ただし、DEA はこの応答のために T フラグを付けません。これはエラーの応答で、RFC 6733 3 はエラーの応答を受けた要求を送り直すときに T フラグを立てることを禁じています。その前の送り先が応答しないまま接続を閉じていたときは、要求がすでに受け取られたかもしれないので、TOO_BUSY のあとの送り先にも T フラグを付けて送ります。T フラグを付けて届いた要求は、どの送り先にも T フラグを付けたまま送ります（RFC 6733 3）。送り先が残っていなければ、DIAMETER_TOO_BUSY の応答を返します。

DEA が持つのはトランザクションの状態（次へ送った要求と、それを受け取った相手）だけで、プロセスの中に持ちます（RFC 6733 2.8.1）。DEA は応答を、SC が TFR の応答を待つ時間より長く待ちます。TFR の応答は UE がショートメッセージを受け取ったあとに返るので、SC のほうが先に待つのをやめるようにするためです（`cmd/ims/dea.go` の `deaAnswerTimeout`）。DEA を複数台にするときは、両側の相手が複数の相手として DEA を並べます。

DEA-A の設定 `deploy/interconnect/a/dea.yaml` には、次の節があります。相手は `diameter` の節に書き、経路はその `origin_host` で相手を指します。`external_listen` はほかの網に向いた側です（[DEA の 2 つの側](#dea-の-2-つの側)）。`peers` の無い経路は DEA に接続してくるノードの realm を、要求の Destination-Host だけで受け持ちます。`applications` には `cx`、`sh`、`rx`、`s6c`、`sgd` を書けます。書かない経路はすべてのアプリケーションの経路です。`default_route` の `peers` はどの経路にも当たらない要求を受け持ちます。

```yaml
node: dea-a
roles: [dea]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
diameter:
  origin_host: dea.epc.mnc001.mcc001.3gppnetwork.org
  origin_realm: epc.mnc001.mcc001.3gppnetwork.org
  listen: 172.28.0.92:3868
  peers:
    - {address: dea.nni.mnc002.example.net:3868, origin_host: dea.epc.mnc002.mcc001.3gppnetwork.org, kind: dea}
    - {address: hss.ims.mnc001.mcc001.3gppnetwork.org:3868, origin_host: hss.ims.mnc001.mcc001.3gppnetwork.org, kind: hss}
dea:
  external_listen: 172.28.2.12:3868
  routes:
    - realm: epc.mnc002.mcc001.3gppnetwork.org
      peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]
    - realm: ims.mnc002.mcc001.3gppnetwork.org
      peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]
    - realm: epc.mnc001.mcc001.3gppnetwork.org
      applications: [s6c]
      peers: [hss.ims.mnc001.mcc001.3gppnetwork.org]
    - realm: ims.mnc001.mcc001.3gppnetwork.org
      applications: [s6c, sgd]
```

`epc.mnc001.mcc001.3gppnetwork.org` の経路は、ほかの網から来る、HSS の利用者への要求を HSS に届けます。利用者の MCC と MNC だけを番号から知るほかの網のノードは、この realm を Destination-Realm に入れます（TS 29.338 5.3.1.1.2、TS 23.003 19.2）。GSMA IR.88 3.1.3.4 は、加入者のこうした realm をすべて HSS が扱うとしています。そこで HSS は、ホーム網のドメインと自分の Origin-Realm に加えて、この realm も自分で処理します。この realm は、`home_domain` に TS 23.003 13.2 の形で書かれた MCC と MNC から作ります（`internal/config/roles.go` の `homeNetworkRealm`）。MCC と MNC を含まない `home_domain` からは作りません。

ほかの realm に宛てた要求と、Destination-Host でほかのノードを指す要求は、HSS に宛てたものではありません（RFC 6733 6.1.4）。HSS はエージェントではないので、そうした要求を次へ送れません（`internal/diameter/messages.go` の `LocalConsumption`）。Destination-Host の無い要求には、realm が分からないときの Result-Code である DIAMETER_REALM_NOT_SERVED で応答します。DEA が、どの経路も指さない realm に返すのと同じ値です。Destination-Host がほかのノードを指す要求には、DIAMETER_UNABLE_TO_DELIVER で応答します（RFC 6733 6.1、7.1.3）。

`ims.mnc001.mcc001.3gppnetwork.org` の経路には `peers` がありません。網 B の SC の TFR は Destination-Host で網 A の IP-SM-GW を指し、網 B の HSS の ALR は網 A の SC を指します。どちらのノードも DEA-A に接続しています。DEA-A の名前は realm `epc.mnc001.mcc001.3gppnetwork.org` にあり、網 A の DNS がこの名前を解決します（`deploy/interconnect/a/dns`）。これで網 A の HSS は、DEA-A を自網の realm の相手として扱います。

ほかの網のサービスセンタへの HSS の通知は、DEA を通って戻ります。HSS は設定の `service_centres` で番号からサービスセンタを引きます。ほかの網のサービスセンタの項目には、`deploy/interconnect/a/hss.yaml` のように、その網の `realm` も書きます。

```yaml
hss:
  service_centres:
    - address: "12025550100"
      hosts: [sc.ims.mnc001.mcc001.3gppnetwork.org]
    - address: "12025550150"
      hosts: [sc.ims.mnc002.mcc001.3gppnetwork.org]
      realm: ims.mnc002.mcc001.3gppnetwork.org
```

Alert-Service-Centre は、ホーム網のサービスセンタのときと同じく、Destination-Host でサービスセンタを、Destination-Realm でその realm を指します（TS 29.338 5.3.1.2）。realm がホーム網のものでなければ、HSS は DEA が開いた接続でこれを DEA に送り、DEA はその realm で、続いて Destination-Host で、相手まで中継します。HSS は、ホーム網の realm の相手のうち、CER で Relay の Application Id を示したものを DEA とみなします（`internal/hss/s6c.go` の `relays`）。HSS のインスタンスに DEA がつながっていなければ通知は送らず、アドレスは message waiting data に残って、利用者が次に戻るときを待ちます。`realm` の無い項目はホーム網のサービスセンタで、HSS はそのサービスセンタが開いた接続で通知します。その様子は [SMS の手順書](sms.md) にあります。

役割 `dea` のノードはほかの Diameter の役割を持ちません。DEA は受け取った要求と送った要求、その応答を、保守用の待ち受けの `/metrics` で、`role="dea"` を付けて `ims_diameter_requests_total` と `ims_diameter_answers_total` に数えます。

### DEA の 2 つの側

DEA は、網ごとに 1 つずつ、2 つの側で待ち受けます。`diameter` の節の `listen`（`ims0` の 172.28.0.92）は網内のノードのための内側、`dea` の節の `external_listen`（`nni0` の 172.28.2.12）はほかの網の DEA のための外側です。網のあいだのホストが届くのは、外側だけです。知らない相手の CER を受けるかどうかは、RFC 6733 5.3 がノードの局所的な方針に任せています。DEA のそれぞれの側は、新しい接続ごとに、その CER を見て受けるかを決めます（`cmd/ims/dea.go` の `deaSides`）。

- 外側は、`diameter` の節の、種類 `dea` の相手だけを受けます。CER の Origin-Host はその相手の `origin_host` でなければならず、接続はその `address` のホストが指すアドレスから来ていなければなりません。`dea.nni.mnc002.example.net` なら 172.28.2.22 です。これは、ほかの網の相手について GSMA IR.88 3.1.3.4 が勧める、相手の表（RFC 6733 2.6）の静的な項目です。IR.88 6.5.2.4 は、そうした相手の送信元のアドレスが、Origin-Host の示す網のものかを DEA が確かめるとしています。アドレスを確かめなければ、DEA-B がつながっていないあいだに、網のあいだのホストが DEA-B の名前を名乗れてしまいます。
- 内側は、網の中のノードを受けます。DEA の設定には、それらのノードは載っていません。SC と IP-SM-GW は、DEA の相手として書かれないまま DEA に接続します。種類 `dea` の相手の Origin-Host は断ります。それらの相手は外側だけで接続するためです。

受けない CER には、DIAMETER_UNKNOWN_PEER（3010）の CEA で応答し、接続を閉じます。RFC 6733 5.3 は、そうした CER に応答せずに捨てることも認めており、どちらの場合も接続を閉じます。IR.88 6.5.2.4 はこの応答を返すよう求めています。相手には状態機械も相手の表の項目も作らないので、要求がその相手へ送られることも、その相手から届くこともありません。DIAMETER_UNKNOWN_PEER はプロトコルの誤りなので、CEA には E ビットが立ち、Origin-Host、Origin-Realm、Result-Code だけが入ります（RFC 6733 7.1.3、7.2）。`internal/diameter` のサーバーは、接続を相手の状態機械に渡す前に、その側の方針で受ける相手かどうかを確かめます（`internal/diameter/peer.go` の `Admission` と `Server.handshake`）。HSS のサーバーのように方針を持たないサーバーは、どの相手も受けます。この確認は、どの接続も始めに行う、基本プロトコルで能力を交換する手順の一部です。受けた接続に来る要求については、DEA は今までどおり経路のほかは何も確かめません（[このプロジェクトで簡略化していること](#このプロジェクトで簡略化していること)）。

`external_listen` は必ず書きます。どちらの待ち受けにもアドレスとポートを書き、`0.0.0.0` は使えません。2 つのアドレスは違うものにします。すべてのアドレスで待ち受けると、網のあいだからの接続を内側でも受けてしまうためです。

スクリプトは、網のあいだに DEA-B でないホストを 3 つ起動します。どれも、DEA-A だけを相手に持つ役割 `dea` のノードです。172.28.2.96 は第 3 の網の DEA の名前（`dea.epc.mnc099.mcc001.3gppnetwork.org`）を名乗ります。この網は網 A と取り決めを結んでいません。172.28.2.97 は網 A の SC の名前を、172.28.2.98 は DEA-B の名前を名乗ります。

```text
172.28.2.98 のホスト                   DEA-A（172.28.2.12）  ║ 網 A
  |  CER、Origin-Host dea.epc.mnc002...  |                  ║
  |------------------------------------->|                  ║  （DEA-B の名前だが、172.28.2.22 からではない）
  |  CEA、DIAMETER_UNKNOWN_PEER、E ビット |                  ║
  |<-------------------------------------|                  ║
  |  （DEA-A が接続を閉じる）            |                  ║  （網 A には何も入らない）
```

見えるものは次のとおりです。

- **網のあいだのキャプチャ**: 各ホストから 172.28.2.12 への CER と、Result-Code が 3010 で E ビットの立った DEA-A の CEA（`diameter.flags.error == 1`）、そのあとの DEA-A の FIN があります。DEA-A とこれらのホストのあいだに、ほかの Diameter のメッセージはありません。ホストは動いているあいだ、Tc（30 秒）ごとに CER を送り直します。
- **網 A のキャプチャ**: これらのホストのものは何もありません。
- **DEA-A のログ**: CER ごとに、`"msg":"refused a CER from an unknown peer"` が、CER の名乗る `peer`、`remote_addr`、`reason` と一緒に出ます。`reason` は、はじめの 2 つのホストでは `the Origin-Host is that of no DEA of another network in the configuration`、3 つ目では `the connection comes from 172.28.2.98, which is no address of dea.nni.mnc002.example.net` です。続いて CEA の行が、`"command":"CEA"` と `"result_code":3010` で出ます。DEA-A と DEA-B のあいだの接続は開いたままです。

IBCF は、相手網でないアドレスからの SIP の要求には何も応答しません（[相手網でない送信元からの要求](#相手網でない送信元からの要求)）。DEA は、IR.88 6.5.2.4 のとおり CER には応答し、そのホストからはほかに何も受けません。

`cmd/ims/dea_test.go` の `TestTheSidesOfTheDEATakeTheirOwnPeers` と `TestTheDEARefusesUnknownPeersOnTheLink` が、それぞれの側が受けるものを確かめます。後者は実際の接続で確かめます。`internal/diameter/peer_test.go` の `TestAServerRefusesTheCERsOfUnknownPeers` が、CEA とその E ビット、閉じた接続を確かめます。

## ほかの網に送る SC

この手順書の 2 つの網の SC は、どちらも相手網の加入者に標準の経路で届けます。TS 23.204 6.4 の SMS-GMSC として、受信者の網の HSS に S6c で問い合わせ、その HSS が指す serving node に SGd でショートメッセージを渡します。どちらも自網の DEA を通ります。

SC は、受信者の網を番号から知ります。`sc` の節の `number_ranges` は、各接頭辞で始まる番号の網の MCC と MNC を示します。SC 自身の網の MCC と MNC は、HSS と同じく、`home_domain` に入っているもの（TS 23.003 13.2）です。SC は受信者ごとに、番号の先頭に一致する接頭辞のうち最も長い範囲を選びます（`internal/smsc/networks.go` の `routeTo`）。

1. 自網の範囲なら、SRR と RDR を自網の HSS に送ります。範囲を設定しないときと同じです。
2. ほかの網の範囲なら、その網の realm `epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org` を作ります。MCC も MNC も 3 桁で書くので、2 桁の MNC には先頭に 0 を付けます（TS 23.003 19.2）。SRR と RDR は、Destination-Realm にこの realm を入れ、Destination-Host を入れません。SC が知っているのは受信者の MCC と MNC で、HSS の名前ではないからです（TS 29.338 5.3.1.1.2）。送り先は種類 `dea` の相手、つまり SC の網の DEA で、DEA がこの realm で中継します。
3. どの範囲にも入らなければ、SC はショートメッセージを断ります。OFA には「invalid SME address」が、submit report には TP-FCS 0xC3 が入ります。

ほかの網の SRA は、serving node を示します。たとえば、HSS の代わりに応答した IP-SM-GW で、User-Name には IMSI の代わりに MT Correlation ID が入ります（TS 23.204 6.4 の手順 3c）。TFR は、Destination-Host にそのノードを、Destination-Realm にその realm を入れます（TS 29.338 6.3.1.2）。そのノードが SC に接続していればその接続で、していなければ DEA に送り、DEA が Destination-Host と realm で中継します（同じファイルの `mtForward`）。SC が TFA を待つ時間は、自網のときと同じです（`cmd/ims/sc.go` の `scAnswerTimeout`）。DEA は、それより長く待ちます。DEA が複数あるとき、TFR は 1 つの DEA を通り、その DEA にこの待ち時間をすべて充てます。次の DEA に送るのは、最初の DEA が受け取らなかったときだけです。IP-SM-GW は UE がショートメッセージを受け取ってから応答するので、それより前に別の DEA を通してコピーを送っても、同じ IP-SM-GW にもう一度届くだけだからです。受信者が不在だったときは、あとでほかの網の HSS が DEA を通して SC に知らせます。ALR は、SC が自網の DEA に開いた接続で SC に届きます。

`number_ranges` が無ければ、受信者はすべて SC の網の加入者です。`deploy/compose/sc.yaml` はこの形です。網 A の SC の `deploy/interconnect/a/sc.yaml` には、次の設定があります。網 B の番号 `+1202555015x` は網 A の範囲の内側にあり、長いほうの接頭辞が選ばれます。

```yaml
home_domain: ims.mnc001.mcc001.3gppnetwork.org
sc:
  address: "+12025550100"
  number_ranges:
    - {prefix: "+120255501", mcc: "001", mnc: "01"}
    - {prefix: "+1202555015", mcc: "001", mnc: "02"}
diameter:
  origin_host: sc.ims.mnc001.mcc001.3gppnetwork.org
  origin_realm: ims.mnc001.mcc001.3gppnetwork.org
  listen: 0.0.0.0:3868
  peers:
    - {address: hss.ims.mnc001.mcc001.3gppnetwork.org:3868, origin_host: hss.ims.mnc001.mcc001.3gppnetwork.org, kind: hss}
    - {address: dea.epc.mnc001.mcc001.3gppnetwork.org:3868, origin_host: dea.epc.mnc001.mcc001.3gppnetwork.org, kind: dea}
```

設定は、`home_domain` が `ims.mnc<MNC>.mcc<MCC>.3gppnetwork.org` の形でなく SC の網の MCC と MNC が分からないのに範囲を書いたもの、同じ接頭辞を 2 回書いたもの、SC の網の範囲が 1 つも無いもの、ほかの網の範囲があるのに種類 `dea` の相手が無いもの、そうした範囲が無いのに種類 `dea` の相手があるものを断ります。

`cmd/ims/sc_interconnect_test.go` の `TestTheSCReachesAnotherNetworkThroughTheDEAs` は、SC、2 つの DEA、それぞれの網の HSS と IP-SM-GW の代わりを 1 つのプロセスで動かし、網 B の不在の加入者へのショートメッセージを追います。DEA を通る SRR、TFR、RDR、戻ってくる知らせ、2 回目の TFR が届いたあとの status report です。

`internal/config/interconnect_test.go` の `TestInterconnectShortMessagesGoThroughTheDEAs` は、2 つの網の設定ファイルを読み、その経路について両方の網の設定が合っていることを確かめます。それぞれの SC の番号の範囲が、相手網の HSS が処理する realm を与えること、それぞれの DEA が相手網の realm を相手の DEA に、自網のその realm を自網の HSS に送ること、各網の SC と IP-SM-GW が自網の DEA に接続すること、各 HSS が相手網の SC を名前と realm で指すことです。

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `sip.Method == "INVITE" && count(sip.Via) == 1` | 網のあいだで、IBCF が送った INVITE。どれも自分の Via だけを持つ。 |
| `sip.Call-ID == "<Call-ID>"` | 1 つのダイアログ。網のあいだの Call-ID は、どちらの網のキャプチャにも現れない。 |
| `sip.Route contains "ibcf"` | IBCF へ向かう要求と、IBCF から出た要求。 |
| `sip.r-uri contains "user=phone"` | SIP URI に番号を入れた要求。S-CSCF から、相手網の I-CSCF までに現れる。 |
| `sip.r-uri == "tel:+12025550151"` | 網 B の I-CSCF が tel URI に直したあとの INVITE。 |
| `sdp.connection_info.address == 172.28.2.11` | 網のあいだの TrGW-A のアドレスを持つ SDP。 |
| `rtp && ip.addr == 172.28.2.0/24` | TrGW どうしの RTP（`rtp.heuristic_rtp` を有効にする）。 |
| `dns.qry.name contains "5.1.0.5.5.5.2.0.2.1.e164.arpa"` | 網 B の番号の ENUM。 |
| `sip.Replaces` | UE B1 の呼を引き継ぐフォーカスの INVITE。Replaces の Call-ID は、キャプチャごとに、その側での UE B1 の呼のもの。 |
| `sip.Status-Code in {404, 488}` | 食い違いのシナリオで返る拒否の応答。 |
| `gsm_sms.sms_text` | デコードしたショートメッセージ。各網の中の MESSAGE と、網のあいだの TFR の SM-RP-UI に見える。 |
| `diameter && ip.addr == 172.28.2.0/24` | 網のあいだで、2 つの DEA のあいだの Diameter。 |
| `diameter.Destination-Realm contains "epc.mnc"` | SC が受信者の網に送る SRR と RDR。TS 23.003 19.2 の realm を入れ、Destination-Host は入れない。 |
| `diameter.cmd.code == 8388647 && diameter.Route-Record` | DEA か、プロキシとしての HSS が先へ送った SRR。来た相手ごとに Route-Record が付く。 |
| `diameter.cmd.code == 8388648` | HSS の ALR。網のあいだでは、網 B の HSS から網 A の SC へのもの。 |
| `ip.addr == 172.28.0.0/24 \|\| frame contains "172.28.0."` | 網 B と網のあいだのキャプチャで、網 A の中のもの。何も見つからないのが正しい。 |
| `diameter.Host-IP-Address.IPv4 == 172.28.0.0/24` | 網 B と網のあいだのキャプチャで、網 A のノードを名乗る CER の Host-IP-Address。何も見つからないのが正しい。アドレスは AVP から読み、フレームのどこかにある 3 オクテットでは探さない。3 オクテットは、シーケンス番号や乱数にたまたま現れるため。 |
| `diameter && frame contains "001010000000001"` | 網 B と網のあいだのキャプチャで、Diameter の中の UE A1 の IMSI。何も見つからないのが正しい。 |
| `ip.addr == 172.28.2.99` | 網のあいだで、相手網でないホストの要求。応答は 1 つも無い。 |
| `diameter.Result-Code == 3010` | 網のあいだで、DEA-B でないホストの CER を DEA-A が断る CEA。 |

網のあいだのキャプチャで **Statistics > Flow Graph** を開くと、2 つの IBCF のあいだのシーケンス図が描けます。

`scripts/e2e-interconnect.sh` は、この表のフィルタをすべて、このシナリオの 3 つのキャプチャに当てます。どのフィルタも、どれかのキャプチャでフレームを見つけなければなりません。何も見つからないのが正しいフィルタは、網 B と網のあいだのキャプチャで、フレームを 1 つも見つけてはいけません。そうでなければ、試験は失敗します。`<Call-ID>` を含むフィルタは、tshark が読めれば足ります。

## TS 29.165、GSMA IR.95、TTC との対応

| TS 29.165 | このプロジェクト |
| --- | --- |
| 5.1、Ici と Izi | 2 つの IBCF と 2 つの TrGW がつながる `nni0` |
| 6.1.1.2、Table 6.1（メソッド） | プロファイルの `methods`。必須のメソッドには取り決めが要らない |
| 6.1.3、Table 6.1.3.1（機能） | `option_tags`、`trusted`、`headers` |
| 6.2（トランスポート） | `transports`。1300 バイトを超えるメッセージは、それでも TCP で送る |
| 7.1（コーデック） | `codecs`。IBCF はコーデックを外すだけで、変換はしない |
| 8.1（番号） | `number_format` と `local_numbers`。I-CSCF の tel URI への置き換え |
| Annex C（選択項目） | プロファイルのファイル全体 |

GSMA IR.95 は、IMS 網のあいだの SIP と SDP の GSMA のプロファイルです。IR.95 が TS 29.165 をどう絞っているかは、この手順書では扱いません。

日本の IMS 事業者網どうしの相互接続の標準は TTC JJ-90.30 です。`deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` は、こうした国の標準が TS 29.165 の上に加える取り決めの例です。たとえば、SIP は UDP だけにし、どのオファーにも G.711 を入れます。示しているのはファイルの形で、標準の中身ではありません。値は標準の本文で確かめてください。国の標準が決めることのうち 2 種類は、このプロジェクトのプロファイルでは書けません。すべてのセッションにセッションタイマーを掛けることと、P-Asserted-Identity の tel URI の数を限ることです。JJ-90.31（キャリア ENUM）と JJ-90.32（事業者のあいだの DNS）は、ここで各網の DNS が行っていることについての日本の標準です。

## コードのある場所

| パッケージかファイル | 中身 |
| --- | --- |
| `internal/interconnect` | プロファイルと、IBCF が各メッセージに行うこと。`screen.go`（メソッド、オプションタグ、ヘッダの規則）、`trust.go`（信頼ドメイン、プライバシー）、`number.go`（番号）、`codec.go`（コーデック）、`leg.go`（一方のダイアログから他方へコピーするヘッダ）、`border.go`（TS 24.229 5.10.2 と 5.10.3 の順番）。 |
| `internal/b2bua` | 呼の 2 つのダイアログを結ぶ中継。応答と PRACK、2xx とその ACK、ダイアログ内の要求、フォークしたときの early dialog、呼の終わり。何を渡すかは IBCF が決める（`Hooks`）。 |
| `internal/ibcf` | 役割 IBCF。2 つの UA、出口と入口（`ibcf.go`）、呼の INVITE と、2 つのダイアログのあいだで渡すもの（`call.go`）、ショートメッセージ（`message.go`）、TrGW（`trgw.go`、`media.go`）。試験では 2 つの網を 1 つのプロセスの中で動かす。 |
| `internal/scscf/session.go` | `exitIBCF`。別の網への要求を IBCF に送る。 |
| `internal/icscf/session.go` | `telURIOf`。SIP URI の番号を tel URI に直す。 |
| `internal/hss/s6c.go`、`internal/ipsmgw/sgd.go` | ほかの網からのショートメッセージ。SRR を IP-SM-GW に回し（`forwardToIPSMGW`）、ほかの網のサービスセンタに DEA を通して知らせる（`alertServiceCentre`）HSS と、MT Correlation ID で応答して TFR を受け取る IP-SM-GW。 |
| `internal/config/ibcf.go` | 役割 ibcf の設定とプロファイルのファイル。 |
| `internal/diameter/relay.go`、`cmd/ims/dea.go`、`internal/config/dea.go` | DEA。経路表と、次の送り先を選ぶ順、応答を待つ時間、それぞれの側が受ける相手、役割 dea の設定。 |
| `internal/smsc/networks.go`、`cmd/ims/sc.go` | ほかの網に送る SC。番号の範囲、網の realm、要求ごとの送り先。 |
| `deploy/interconnect/` | Compose のオーバーライド用のファイル、2 つの網の設定、網のあいだの名前を載せた各網の DNS、プロファイル。 |
| `scripts/e2e-interconnect.sh` | この手順書のシナリオと確認。 |

## このプロジェクトで簡略化していること

それぞれ、コードに `SIMPLIFIED:` のコメントがあります。`grep -rn "SIMPLIFIED:" internal/ibcf internal/b2bua internal/interconnect internal/diameter/relay.go internal/smsc` で、SMS の手順書のものと一緒に一覧できます。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| IBCF、TS 24.229 5.10.2.4、5.10.3.4 | IBCF が自分から呼を終えるのは、2 つのダイアログの一方が失われたとき、呼の SDP を TrGW が受け取らないとき、呼のコンテキストを TrGW が持っていないと監査で分かったとき、同じ台で前のプロセスの代わりに起動したときだけです。続きは[TrGW のコンテキストを失った呼](#trgw-のコンテキストを失った呼)。 | このプロジェクトの TrGW は異常を IBCF に知らせず、このプロジェクトの台は同じ名前で起動し直すため。 |
| IBCF、TS 24.229 5.10.5 | 3xx の Contact は境界を越えません。相手網からの転送の応答は、転送先を持たずに発信者に届きます。 | 3xx の Contact は次に試す宛先で、ダイアログのものではないため。このプロジェクトのノードは、どれも 3xx を返しません。 |
| IBCF、RFC 3891 3 | early dialog を指す Replaces は、届いたまま渡します。そのため、向こう端の UA はそのダイアログを見つけられません。 | IBCF が呼の記録にダイアログを書くのは、2 つとも確定してからです。このプロジェクトには、early dialog を置き換えるノードがありません。 |
| IBCF、RFC 3515 2.1 | Replaces を入れた Refer-To は、届いたまま渡します。相手網の利用者を相手網の別の利用者へ転送すると、その Replaces を入れた INVITE を受けた利用者は、自分のダイアログを見つけられません。 | このプロジェクトには呼の転送がありません（TS 24.629）。呼を会議にまとめる UE は自分の網のフォーカスに REFER を送ります。 |
| IBCF、TS 24.229 5.10.2.2、5.10.3.2 | ダイアログの外の要求のうち、境界を越えるのは INVITE と MESSAGE だけです。OPTIONS には IBCF が自分で応答し、SUBSCRIBE には 403 を、PUBLISH には 405 を返します。相手網の会議の参加者は、TS 24.147 5.3.1.2 が 403 のあとに求めるとおり、会議のセッションのダイアログ内で会議を購読します。MESSAGE への暫定応答は、その側にとどまります。 | ダイアログの外の SUBSCRIBE は、それ自身のダイアログを作ります。IBCF は、呼のダイアログと同じく、それを両側で持たなければなりません。B2BUA のその部分は作っていません。 |
| IBCF、TS 29.238、TS 29.165 3.2 | IBCF は、Ix の H.248 ではなく、メディア中継ノードの HTTP の制御 API で TrGW を動かします。 | P-CSCF が同じ API で動かしている中継ノードを使うため。H.248 のメッセージは `internal/h248` で見られます。 |
| IBCF、TS 24.229 5.10.2.1、5.10.3.1、TS 29.165 5.3.1 | non-roaming の II-NNI だけです。REGISTER は通しません（405）。Path、復旧の手順、`iotl` はありません。 | ローミングはこのプロジェクトの範囲の外のため。 |
| IBCF、TS 24.229 5.10.2.2、5.10.3.2 | 課金のデータ（P-Charging-Function-Addresses、fe-identifier）、私設網の通信、緊急呼、発信者番号の検証を扱わず、IBCF からセッションタイマーも求めません。 | このプロジェクトのノードは課金の記録を作らず、ほかのものもこのプロジェクトに無いため。 |
| IBCF、TS 24.229 6.7.1.4.1 | IPv4 だけです。IPv4 と IPv6 の変換と `altc` はありません。 | 2 つの網が IPv4 だけのため。 |
| IBCF、TS 24.229 6.7.1.4.1、RFC 3264 6 | TrGW に通すのは最初の音声のストリームだけです。 | UE は音声のストリームを 1 つだけオファーするため。 |
| IBCF、TS 29.238 Table 5.17.2.1.1 | TrGW のコンテキストの解放に失敗しても、やり直しません。1 台の IBCF が使う TrGW は 1 台です。 | 残ったコンテキストが使うのは TrGW のポートだけで、相互接続を見せるには網ごとに 1 台の TrGW で足りるため。 |
| TrGW、TS 29.162 10.2.0 | TrGW の相手網に向いたターミネーションは、届いたパケットを送信元のポートだけで絞り込み、アドレスでは絞り込みません。相手の SDP と違うアドレスから届いたものは、通したうえで数えます。自分の網に向いたターミネーションは、アドレスとポートの両方で絞り込みます。TrGW はこの絞り込みに対応するものとされ、IBCF は要るときにターミネーションごとにそれを求めます（TS 29.235 A.7.1.2.2.3。TS 29.162 10.2.2 がこれを当てはめます）。 | 相手網の TrGW は、SDP のアドレスから送ってくるとは限らないため。SDP のポートからは送ってくるものとしています（symmetric RTP、RFC 4961）。どの呼の相手も同じ相手網の TrGW なので、呼を見分けられるのはポートです。 |
| IBCF、TS 24.229 Annex I、RFC 4694 | ホストの無い Request-URI（tel URI や `rn` 付きのもの）からは相手網を選べません。 | S-CSCF が ENUM の SIP URI を送り、番号の範囲の表は無いため。 |
| 境界、TS 29.165 7.1 | コーデックの変換をしません。応答の SDP に相手網が受けるコーデックが残らなくても、そのまま送ります。 | 変換には TrGW にコーデックが要り、このプロジェクトのノードは AMR の符号化も復号もしないため。 |
| 境界、TS 29.165 6.1.4 | multipart のボディに入った SDP は絞りません。 | このプロジェクトのノードは、それを境界の外に送らないため。 |
| 境界、TS 26.114 6.2.5.2 | 残ったコーデックに合わせて `b=AS` を計算し直しません。 | いちばん広いコーデックの値で足りるため。 |
| 境界、TS 24.229 5.10.8 | Privacy の無い要求を、Privacy を求めたものとして扱う局所的な方針はありません。 | シナリオに要らないため。 |
| SC、TS 29.338 5.3.1.1.2 | 番号の網は、設定の番号の範囲だけで決めます。NOTE 2 が網のエージェントに許す番号ポータビリティのデータベースは引かないので、ほかの網に移った番号も、範囲のとおりに送ります。どの範囲にも入らない番号は断り、MAP への変換の機能に渡しません。 | このプロジェクトの 2 つの網の番号は重ならず、移る番号も無いため。このプロジェクトに MAP は無いため。 |
| SC、TS 29.338 6.2.2.3、RFC 6733 5.5.4 | ほかの網の IP-SM-GW に送る TFR は、SRA が示した台が配達を始めなかったときも、その IP-SM-GW のほかの台には送りません。ショートメッセージは、次の再送か知らせを待ちます。 | SC が知っているのは SRA が示した serving node だけで、その網のほかのノードを知らないため。 |
| DEA、GSMA IR.88 3.1.3.2 | DEA はトポロジーを秘匿しません。後ろにあるノードの Diameter の名前（要求の Origin-Host、Route-Record、SRA の IP-SM-GW の名前、ALR の SC の名前）は、そのまま相手網に届き、相手網のキャプチャに見えます。IP アドレスは届きません。相手網につながるのは DEA だけだからです。 | リレーは Origin-Host を変えてはならず（RFC 6733 6.3）、トポロジーを秘匿するエージェントがどの AVP をどう書き換えるかを決めた 3GPP の条項も無いため。 |
| DEA、GSMA IR.88 3.1.3.2 | DEA は、プロキシのエージェントの働き（受け入れの制御、方針、アプリケーションの AVP の検査、フィルタ）をしません。 | 要求の中継には、どれも要らないため。 |
| DEA、GSMA IR.88 3.1.3.4 | DEA は、次の宛先を設定の経路表だけで決め、DNS の NAPTR と SRV の問い合わせでは探しません。 | IR.88 が、相手網の相手には静的な経路表を勧めているため。 |

### TrGW のコンテキストを失った呼

コンテキストをプロセスに持つ TrGW は、起動し直すとコンテキストを失います。その呼の当事者はそれを知らず、TrGW が新しい呼に渡すポートへ送り続けます。TrGW は HTTP の制御 API で自分からは IBCF に何も知らせないので、IBCF は応答済みの呼ごとに、5 秒ごとに TrGW にコンテキストを問い合わせます。コンテキストのターミネーションの Audit Value（Iq では TS 29.334 5.17.3.10）で、API では `GET /contexts/{id}` です。コンテキストを持っていないと TrGW が答えたら、その呼のメディアは失われているので、IBCF は呼の SDP でコンテキストが無いと分かったときと同じく、両方の側に BYE を送って呼を解放します（TS 24.229 5.10.2.4、5.10.3.4）。ゲートウェイが失ったターミネーションの呼について IMS-ALG がとる処置です（TS 23.334 6.1.5.1）。起動し直したゲートウェイは H.248 でそれをコントローラに知らせ、コントローラはそのコンテキストをすべて失われたとみなしてよいことになっています（RFC 3525 7.2.8）。相手網の IBCF は、ほかの BYE と同じく自分のダイアログとコンテキストを終え、相手網の TrGW は失われたポートへ送るのをやめます。監査に答えない TrGW や、ほかのエラーを返した TrGW は、保存先にコンテキストを置いていて、それを持って戻った TrGW のように、まだコンテキストを持っているかもしれません。そのときは呼を続け、次の監査でまた問い合わせます。

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          UE B1
 |              | GET /contexts/{id} (every 5 s)   |               |
 |              |---------------->|                |               |
 |              |  404 no_context |                |               |  TrGW-A restarted without it
 |              |<----------------|                |               |
 |  BYE         |                 |                |               |
 |<-------------|  BYE            |                |               |
 |              |=================================>|  BYE          |
 |              |                 |                |-------------->|
 |              |                 |                |               |  IBCF-B releases TrGW-B's context
```

`internal/ibcf` の試験 `TestTheIBCFReleasesACallWhoseTrGWLostTheContext` がこの流れを示します。二度と起動しない台の記録は、TrGW のコンテキストと一緒に `Store` に残ります。

## 後片付け

```sh
docker compose -f compose.yaml -f deploy/interconnect/compose.yaml --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

すべてのプロファイルのノードと UE を止め、イメージは残します。次の手順書をビルドし直さずに始められます。イメージも削除するときは、[システムを止める](capture.md#システムを止める)を見てください。

`scripts/e2e-interconnect.sh` はプロジェクト名 `ims-practice-interconnect` で動き、`E2E_KEEP=1` を付けないかぎり、終わるとコンテナを自分で片付けます。
