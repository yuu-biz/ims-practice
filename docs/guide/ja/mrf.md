# MRF による音声ガイダンス、呼び出し音、会議

[English](../en/mrf.md)

> 規制された発信の例では、発信者に拒否応答が届く前に音声ガイダンスが流れます。キャプチャでは、AS が音声ガイダンスを要求し、MRFC が再生を制御する信号を確かめられます。

この手順書では、網が自分で再生し、ミキシングするメディアを追います。規制した通話を拒否する前の音声ガイダンス、着信側の利用者が発信者のために選ぶ呼び出し音 (CAT、customized alerting tone)、通話中の利用者への 2 つ目の着信 (割込通話、CW)、3 者会議の 4 つです。何を流すかは MMTel AS が決め、制御を担当する MRFC と、メディアの処理を担当する MRFP からなる MRF が再生します。どの手順もキャプチャで確かめられます。

この手順書は次の版に沿っています。TS 23.228 V20.1.0、TS 24.229 V20.1.0、TS 24.182 V19.0.0 (CAT)、TS 24.628 V19.0.0 (音声ガイダンスと early media)、TS 24.611 V19.0.0 (規制)、TS 24.615 V19.0.0 (CW)、TS 24.147 V19.0.0 (会議)、TS 24.605 V19.0.0 (CONF のサービス)、TS 24.607 V19.1.0 (OIR)、TS 24.608 V19.0.0 (TIR)、TS 23.333 V19.0.0 (MRFP)、RFC 4240 (netann)、RFC 4575 (会議イベントパッケージ)、GSMA IR.92 v24.0 です。以下の条項番号はこれらの版のものです。

## 始める前に

- [MMTel AS の付加サービス](mmtel.md) を読んでおいてください。この手順書は、そこで説明した内容を前提にします。1 つの通話に 3 つのダイアログを持つ B2BUA としての AS、利用者が Ut で設定するサービス、P-Served-User です。
- ここでの通話が使う信頼性のある暫定応答 (PRACK) とプリコンディションは、[音声通話の流れを追う](call.md) にあります。
- 略語の意味は [用語集](../../glossary.md) にあります。

## MRF とは

MRF は、IMS の中でメディアを自分で生成するノードです (TS 23.228 4.7)。音声ガイダンス、トーン、ミキシングした会議の音声を生成します。MRF は 2 つに分かれます。

- **MRFC** は SIP でサービスの要求を受け付けます。AS が INVITE でサービスを要求すると、MRFC は必要なメディアのリソースを決めます。
- **MRFP** は RTP を処理します。ターミネーションに音声ガイダンスを流したり、複数のターミネーションの音声をミキシングして、それぞれのターミネーションに送ったりします (TS 23.333 6.2.9)。

この 2 つと AS は、3 つの参照点で接続します (TS 23.218)。

| 参照点 | どこの間か | このプロジェクトでは |
| --- | --- | --- |
| Mr' | AS と MRFC | SIP。MMTel AS から MRFC に直接送ります。S-CSCF からの Mr は使いません。 |
| Mp | MRFC と MRFP | 標準では H.248 です (TS 29.333)。ここでは 8080 番ポートの小さな HTTP API で、H.248 のコマンドごとに操作が 1 つあります。ターミネーションの追加、変更 (モード、相手のアドレス、再生)、削除と、再生の終わりを通知する Notify です。 |
| Cr | AS と MRFC | 流す音声の取得と、メディア制御の命令。実装していません。MRFP は、あらかじめ WAV ファイルとして用意した音声だけを再生します。 |

MRFP は、P-CSCF が制御するメディア中継ノード (agw ノード) と同じ中継の実装に、音声ガイダンスとミキシングの機能を追加したものです。

## RFC 4240 で AS が MRF にサービスを要求する

AS は、MRFC への INVITE の Request-URI のユーザー部でサービスを指定します。形式は RFC 4240 が規定しています。

| Request-URI | サービス |
| --- | --- |
| `sip:annc@mrfc.ims.mnc001.mcc001.3gppnetwork.org:5060;play=/provisioned/notice` | 音声ガイダンス `notice` を 1 回流します (RFC 4240 3)。 |
| `sip:annc@...;play=/provisioned/cat1;repeat=forever` | AS がダイアログを終えるまで `cat1` を流し続けます。 |
| `sip:conf=conf-dqbrsch57wy3@mrfc...` | 会議 `conf-dqbrsch57wy3` に参加します。最初の INVITE がこの会議を作ります (RFC 4240 5)。 |

音声ガイダンスを要求する INVITE には SDP を付けません。そのため MRFC は、MRFP のターミネーションのオファーを 200 に入れて返し、AS はアンサーを ACK に入れます。MRFP は ACK を受けてから流し始め (TS 24.229 5.8.2.2.1)、終わりのある再生 (回数を決めた繰り返しを含む) が済むと、MRFC が BYE でダイアログを終了します (5.8.3.2.1)。この手順により、AS は、発信者がメディアを受信できるようになってから再生を始められます。

通話に応答する前に発信者へ音声を届けるため、AS は TS 24.628 Annex G のゲートウェイのモデルを使います。AS は発信者のオファーに MRFP の SDP をアンサーとして返し、`P-Early-Media: sendonly` で early media を許可します (RFC 5009)。発信者の UE は、自分で生成する呼び出し音の代わりに、網から届いた音声を再生します (TS 24.628 4.7.2.1)。

## 登場するノード

| ノード | アドレス | ここでの役割 |
| --- | --- | --- |
| UE 1 | 172.28.0.100 | 音声ガイダンスと CAT の発信者。`tel:+12025550101`。 |
| UE 2 | 172.28.0.101 | CAT を設定した着信者。`tel:+12025550102`。 |
| phone1、phone2、phone3 | 172.28.0.110、.111、.112 | `phones` プロファイルの UE シミュレータ。加入者 1、2、3 で、ラボから操作します。2 つ目の着信と会議に使います。 |
| P-CSCF と agw | 172.28.0.40、172.28.0.50 | ほかの通話と同じです。UE と MRFP の間の RTP は agw を通ります。 |
| MMTel AS | 172.28.0.75 | 何を流すかを決めます。会議ではフォーカスになります。 |
| MRFC | 172.28.0.85 | 役割 `mrfc`。`mrfc.ims.mnc001.mcc001.3gppnetwork.org`。 |
| MRFP | 172.28.0.86 | 役割 `mrfp`。制御の API は 8080 番ポート、RTP は 40100 番から 40199 番のポートです。 |

`deploy/compose/mmtel.yaml` には、MRFC (`mrfc:`) と、通話を拒否する前に流す音声ガイダンス (`announcement: notice`) を書いてあります。`deploy/compose/mrfp.yaml` は、`notice`、`cat1`、`cat2` の名前を `deploy/announcements` の WAV ファイルに対応させます。これらのファイルは `go generate ./deploy/announcements` で作ります。`notice` は音程が順に上がる 3 つの音、CAT 用の 2 つは短いメロディーで、どれも 8 kHz、16 ビット、モノラルです。

## 動かしてみる

`scripts/e2e-mrf.sh` は、以下の操作をすべて実行し、キャプチャで確かめます。キャプチャは `captures/` に、通話と MRF のフレームは `e2e-out/mrf-ladder.txt` に、CAT のあいだに UE 1 が受け取った音声は `captures/mrf-cat-received.raw` に、UE のログは `e2e-out/` に残ります。ビルドのあと 1 分ほどかかります。

手動で実行するときは、ラボを使います ([ラボの手順書](lab.md) の「UE シミュレータを操作する」を参照)。

```sh
docker compose up -d --build
docker compose --profile phones up -d phone1 phone2 phone3
```

加入者 2 に呼び出し音 `cat1` を設定します。設定するのは事業者で、OAM から行います。OAM のポートはホストに公開していないので、要求は OAM のコンテナの中から送ります。BusyBox の `wget` は `GET` と `POST` のほかのメソッドを送れず、`PUT` も送れないので、要求の全文を作って `nc` に渡します。

```sh
docker compose exec oam sh -c '
body="{\"tone\":\"cat1\",\"active\":true}"
printf "PUT /oam/v1/subscriptions/001010000000002@ims.mnc001.mcc001.3gppnetwork.org/customized-alerting-tone HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
  nc -w 5 127.0.0.1 8080'
```

そのあと http://localhost:8080 を開き、`phone1` から `phone2` に発信します。2 つ目の着信と会議は、ラボの手順書にある、2 つ目の着信を受けて会議を作る手順に従います。通話のシーケンス図には、通話のダイアログと並んで、AS と MRFC のダイアログも描かれます。どちらも P-Charging-Vector の icid-value が同じだからです。

## キャプチャを開く

`captures/` の最新のファイルを Wireshark で開き、次の表示フィルタを使います。

```text
(sip && !(sip.CSeq.method in {"REGISTER", "SUBSCRIBE", "NOTIFY", "MESSAGE"})) || (sip.Event contains "conference") || (sip.Event contains "refer") || (http && ip.addr == 172.28.0.86)
```

**Telephony > RTP > RTP Streams** に、MRFP (172.28.0.86) のストリームが並びます。**Play Streams** で再生できます。RTP のストリームによっては、対応する SDP を Wireshark が読む前に始まります。すべてを RTP としてデコードするには、**Analyze > Enabled Protocols > RTP > rtp_udp** を有効にします (tshark では `-o rtp.heuristic_rtp:TRUE`)。

## 通話を拒否する前の音声ガイダンス

UE 1 は `ue xcap set baoc on` で発信を規制し、UE 2 に発信します。UE 1 の AS は通話を規制しますが (TS 24.611 4.5.2.4.1)、603 を返す前に `notice` を流します (TS 24.628 4.2.4)。

```text
#547  UE 1   -> P-CSCF C1 INVITE tel:+12025550102
#688  MMTel  -> MRFC   M  INVITE   sip:annc@mrfc...;play=/provisioned/notice, no SDP
#710  MRFC   -> MMTel  M  200 OK   SDP offer: the MRFP 172.28.0.86, PCMU, sendonly
#723  P-CSCF -> UE 1   C1 183      Require: 100rel, P-Early-Media: sendonly, SDP answer from the MRFP
#727  UE 1   -> P-CSCF C1 PRACK
#747  MMTel  -> MRFC   M  ACK      SDP answer: UE 1's media, recvonly
#763  MRFP   -> agw       RTP      PCMU, notice, on to UE 1 (#766)
#894  MRFC   -> MMTel  M  BYE      notice has played, 1.11 s after the ACK
#915  P-CSCF -> UE 1   C1 603      Reason: SIP;cause=603;text="Decline"
```

- **AS は PRACK を待ってから ACK を送ります。** UE 1 が SDP を受け取る前に再生が始まって、音声ガイダンスの冒頭のフレームが失われるのを防ぐためです。
- **603 には Reason が付きます。** 発信者にはすでに early dialog があるので、拒否の理由を Reason で通知します (TS 24.628 4.2.4)。
- INVITE で 100rel を提示していない (信頼性のある暫定応答を受け付けない) 発信者や、プリコンディションを必須にした発信者には、すぐに 603 を返します。MRFC は SDP にプリコンディションの属性を入れないためです。

## CAT (着信側の利用者が選ぶ呼び出し音)

利用者の CAT は、事業者が HSS に設定します (TS 24.182 4.5.2)。ここでは OAM が、`PUT /oam/v1/subscriptions/{プライベートユーザ識別子}/customized-alerting-tone` に `{"tone": "cat1", "active": true}` を送り、それを HSS へ渡して設定します。利用者が自分で設定する標準の手段はありません (4.8)。UE 2 の着信側の AS は、着信のたびにこの設定を Sh で読みます (Service-Indication が `Customized-Alerting-Tone` の UDR)。そして、UE 2 に INVITE を送る前に MRFC に呼び出し音を要求し、UE 2 が呼び出し中のあいだ UE 1 に流します (TS 24.182 4.5.5.3.7)。

```text
#1564  8.738 UE 1   -> P-CSCF C1 INVITE tel:+12025550102
#1763  8.771 MMTel  -> MRFC   M  INVITE   sip:annc@mrfc...;play=/provisioned/cat1;repeat=forever
#1771  8.773 MRFC   -> MMTel  M  200 OK   SDP offer of the MRFP
#1792  8.777 P-CSCF -> UE 2   C3 INVITE
#1836  8.781 P-CSCF -> UE 1   C1 183      UE 2's answer with the precondition table, as it came
#1898  8.789 UE 2   -> P-CSCF C3 180      UE 2 alerts its user
#1944  8.795 P-CSCF -> UE 1   C1 UPDATE   P-Early-Media: sendonly, SDP of the MRFP: sendonly, a=content:g.3gpp.cat
#1968  8.799 MMTel  -> MRFC   M  ACK      the tone starts
#2068  8.820 MRFP   -> agw       RTP      cat1, on to UE 1 (#2069)
#2390 11.777 UE 2   -> P-CSCF C3 200 OK   UE 2 answers
#2415 11.781 MMTel  -> MRFC   M  BYE      the tone stops
#2459 11.787 P-CSCF -> UE 1   C1 UPDATE   SDP of UE 2: UE 1's media moves to UE 2
#2512 11.792 P-CSCF -> UE 1   C1 200 OK   (INVITE)
```

末尾近くの BYE で終わるのは、MRFC との呼び出し音用のダイアログです。その次の UPDATE には UE 2 の SDP が入り、UE 1 のメディアの相手が、呼び出し音を流す MRFP から、応答した UE 2 に切り替わります。

- **UE 1 はプリコンディションを使います。** そのため UE 2 の 183 は内容を変えずに UE 1 へ中継され、呼び出し音は UE 2 が呼び出しを始めたあとの UPDATE で届きます (TS 24.182 4.5.5.3.7 b 1)。プリコンディションを使わない発信者には、18x そのものに呼び出し音の SDP が入ります。
- **`a=content:g.3gpp.cat`** (RFC 4796) は、その SDP が呼び出し音のメディアであることを示します。`P-Early-Media: sendonly` は、その音声を許可します (TS 24.182 4.5.5.3.7 b 2)。
- **応答のとき**、AS は MRFC とのダイアログを終了し、200 の前に、UPDATE で UE 1 のメディアの相手を UE 2 に切り替えます。TS 24.628 Annex G のゲートウェイのモデルです。P-CSCF は、中継ノードにある UE 1 のコンテキストで、コア側のターミネーションに、この UPDATE のアドレスを設定します。このターミネーションはラッチしないので、UE 1 の音声は、この時点から UE 2 に送られ、呼び出し音を送っていた MRFP には送られません ([音声通話の流れを追う](call.md))。スクリプトは、応答のあとにそれぞれの UE が相手の送ったものを受け取ったかを確かめます。
- **UE 1 のログ**には `"msg":"ringback before the answer","ringback":"network"` が出ます。スクリプトは、UE 1 が受け取った最初の 1 秒を、`deploy/announcements/cat1.wav` を G.711 μ-law で符号化したものと比べます。両者は全バイトが一致します。

続いてスクリプトは CAT を無効にし (`"active": false`)、もう一度発信します。UE 2 の 180 は P-Early-Media なしで UE 1 に届き、MRFC への INVITE も MRFP からの RTP もありません。UE 1 のログには `"ringback":"local"` が出て、UE 1 は自分の呼び出し音を流します (TS 24.628 4.7.2.1)。

## 割込通話と保留

phone1 が phone2 に発信し、そのあと phone3 が phone1 に発信します。IR.92 は、割込通話を、網ではなく UE で実現するよう求めています (2.3.4)。

```text
#5176 22.239 phone1   -> P-CSCF A1 INVITE tel:+12025550102
#5609 23.269 P-CSCF -> phone1   A1 200 OK   phone2 answered
#6320 27.322 phone3   -> P-CSCF    INVITE tel:+12025550101
#6443 27.345 P-CSCF -> phone1   A2 INVITE
#6556 27.362 phone1   -> P-CSCF A2 180      Alert-Info: <urn:alert:service:call-waiting>
#6593 27.364 P-CSCF -> phone3      180      without that Alert-Info
#6763 31.786 phone1   -> P-CSCF A1 INVITE   re-INVITE, a=sendonly: phone2 on hold
#6888 31.800 phone1   -> P-CSCF A2 200 OK   phone1 answers phone3
#7771 37.996 phone1   -> P-CSCF A2 INVITE   Swap: phone3 on hold
#7885 38.011 phone1   -> P-CSCF A1 INVITE   Swap: phone2 back, a=sendrecv
```

- **phone1 は、call-waiting の Alert-Info を付けて 180 を返します** (TS 24.615 4.5.5.3.2、RFC 7462)。自動では応答しません。
- **phone1 の AS は、phone3 への 180 から Alert-Info を削除します。** `deploy/compose/hss.yaml` の CW の事業者の設定が、割込通話であることを発信者に通知しない設定になっているためです (TS 24.615 4.5.5.2.3)。通知する設定なら、AS は Alert-Info をそのまま中継し、音声ガイダンスを設定してあれば、応答を待っている発信者に 1 回流します。
- **割込の着信に応答すると、先の通話は保留になります。** オファーを `sendonly` にした re-INVITE を送ります (TS 24.615 4.5.5.3.3、TS 24.610)。**Swap** は一方の通話を保留にし、もう一方の保留を解除します。

## 3 者会議

phone1 は確立した通話が 2 つある状態で、**Merge** を押します。phone1 は会議ファクトリの URI に INVITE を送って会議を作り、フォーカスである MMTel AS に、相手ごとに REFER を送ります。REFER の Refer-To には、phone1 とその相手の通話を置き換える Replaces が入っています (TS 24.147 5.3.1.3.3 の option 2b。IR.92 2.3.3 が求める方法です)。

```text
#8090 40.809 phone1   -> P-CSCF F  INVITE sip:mmtel@conf-factory.ims.mnc001.mcc001.3gppnetwork.org
#8122 40.816 MMTel  -> MRFC   M1 INVITE sip:conf=conf-dqbrsch57wy3@mrfc..., with phone1's offer
#8146 40.821 P-CSCF -> phone1   F  200 OK  Contact: <sip:conf-dqbrsch57wy3@conf.ims.mnc001.mcc001.3gppnetwork.org>;isfocus
#8155 40.822 phone1   -> P-CSCF F  SUBSCRIBE sip:conf-dqbrsch57wy3@conf...  Event: conference
#8174 40.825 S-CSCF -> DNS       NAPTR? conf.ims.mnc001.mcc001.3gppnetwork.org
#8180 40.826 DNS    -> S-CSCF    SRV _sip._udp.conf...: 5060 mmtel.ims.mnc001.mcc001.3gppnetwork.org
#8183 40.826 S-CSCF -> MMTel  F  SUBSCRIBE sip:conf-dqbrsch57wy3@conf...
#8210 40.829 phone1   -> P-CSCF F  REFER   Refer-To: <sip:+12025550102@...;user=phone?Replaces=...>
#8244 40.833 P-CSCF -> phone1   F  200 OK  (REFER), not 202
#8271 40.837 MMTel  -> MRFC   M2 INVITE sip:conf=conf-dqbrsch57wy3@mrfc..., no SDP
#8276 40.838 MRFC   -> MMTel  M2 200 OK  SDP offer of a new termination of the MRFP
#8356 40.855 P-CSCF -> phone2      INVITE  Replaces: phone2's call with phone1, the MRFP's offer
#8360 40.856 phone2   -> P-CSCF    183     phone2's answer
#8499 40.869 phone2   -> P-CSCF    200 OK  without SDP
#8539 40.873 phone2   -> P-CSCF    BYE     the call that was replaced
#8562 40.875 MMTel  -> MRFC   M2 ACK     phone2's answer from its 183
#8619 40.879 P-CSCF -> phone1   F  NOTIFY  Event: conference, phone1 and phone2
#8631 40.880 phone1   -> P-CSCF F  REFER   the same for phone3
#9198 40.934 P-CSCF -> phone1   F  NOTIFY  Event: conference, three users
```

- **会議の URI はホーム網の公開サービス識別子 (PSI) です** (TS 23.228 4.3.6)。形は `sip:conf-<id>@conf.ims.mnc001.mcc001.3gppnetwork.org` です。ドメインは事業者が決め、ポート番号は付けません。網の外で使われる可能性がある PSI には、ポート番号を付けないほうがよいためです (TS 23.003 13.5)。この URI は特定のノードの名前を含みません。サブドメインの `conf` は、AS が提供するすべての会議を表します。このサブドメインの NAPTR と SRV のレコードが、会議を提供する AS を指します (`deploy/compose/dns`)。S-CSCF は、phone1 の SUBSCRIBE も、フォーカスとのダイアログ内の要求も、ほかのホスト宛ての要求と同じく、RFC 3263 の手順で名前解決してフォーカスへ送ります。これは TS 23.228 5.4.12.3 のサブドメインを使う方法です。ほかの網からの要求は I-CSCF から入ります。I-CSCF にはこのサブドメインを設定してあり (`deploy/compose/icscf.yaml` の `psi_subdomains`)、HSS に問い合わせずに、同じく DNS で名前解決して要求を送ります (TS 24.229 5.3.2.1 の手順 3)。1 つの会議の状態は、そのダイアログとともに、AS の 1 つのインスタンスにあります。AS を複数台にするときは、インスタンスごとにサブドメインを分け、会議への要求が、DNS でその会議のあるインスタンスに解決されるようにします。
- **ファクトリの URI も PSI です。** こちらは発信側の PSI です (TS 23.228 5.4.12.1)。ファクトリの URI への INVITE は、会議を作成する利用者のほかの INVITE と同じく、その利用者の発信側の iFC に従って AS に届きます。AS は、会議を作る前に、この INVITE に作成者の発信側のサービスを適用します。S-CSCF は、最初の要求を Request-URI に従って転送する前に、その利用者の iFC を評価するからです (TS 24.229 5.4.3.2 の手順 5)。フォーカスが独立したアプリケーションサーバーのときも、発信側のサービスを適用したあとの INVITE が、同じように届きます。発信の規制も、ほかの発信と同じようにこの INVITE に適用されます。発信を規制している利用者が会議を作ろうとすると、自分の AS が 603 (Decline) を返し、会議は作られません (TS 24.611 4.5.2.4.1)。このような PSI を使えるのは、ホーム網の利用者だけです。
- **AS は会議のフォーカスであり、通知サービスでもあります** (TS 24.147 4)。参加者それぞれとのあいだにダイアログがあり、参加者ごとに、メディアのための MRFC とのダイアログもあります。
- **MRFC は、最初の `conf=` の INVITE で、会議をミキシングするコンテキストを MRFP に作り**、そのあとの INVITE ごとにターミネーションを追加します。MRFP は、それぞれの参加者に、ほかの参加者の音声をミキシングして送ります (TS 23.333 6.2.9)。キャプチャでは、MRFP から agw への 3 つのストリームと、その逆の 3 つが見えます。スクリプトは、ある参加者が受け取るミキシングした音声が、どの参加者 1 人のトーンよりも大きいことを確かめます。
- **1 パケットに入れる音声の長さは、参加者の UE が選びます。** MRFC のアンサーにある `a=maxptime:240` のとおり、1 つのパケットには 240 ms までの音声を入れられます (RFC 8866 6.5)。MRFP は 20 ms 単位でミキシングします。参加者ごとに、受け取ったパケットのサンプルを 20 ms のフレームにまとめ直し、20 ms ごとに各参加者のフレームを 1 つずつミキシングし、20 ms のパケットで送ります。参加者の UE は、パケットの長さを途中で変えてもかまいません。長いパケットのうち、まだミキシングしていないサンプルは、ミキシングするまで保持します。
- **招待された相手もプリコンディションを使います。** そのため、それぞれが MRFP のオファーに信頼性のある 183 で応答し、200 には SDP を付けません。AS はそのアンサーを M2 の ACK に入れて MRFC に渡します (RFC 3262 5)。
- **保留の要求が取り消されたときは、参加者の音声はミキシングの対象のままです。** 参加者は、re-INVITE で会議を保留にし、保留を解除します。AS はそのオファーを、参加者ごとの MRFC とのダイアログで MRFC に渡します。MRFC は、応答する前に、参加者のターミネーションへの Modify で MRFP にオファーの内容を設定します。参加者がアンサーを受け取った時点で、ターミネーションがそのアンサーのとおりに送信しているようにするためです。MRFC が 200 を返す前に参加者が re-INVITE を取り消すと、MRFC はそれに 487 で応答し (RFC 3261 9.2)、その要求は何も変えていないことになります (RFC 3261 12.2.2、RFC 6141 3.1)。そこで MRFC は、もう 1 度 Modify を送り、ターミネーションのモード、相手のアドレス、ペイロードタイプを、最後に成立したオファーとアンサーのものに戻します。MRFP が Modify を拒否したとき (500) と、MRFC がオファーに応答できないとき (488) も、同じように戻します。200 のあとに届いた CANCEL は何も変えず、保留はそのまま残ります。次の図は説明のための例で、実際のキャプチャではありません。

  ```text
  party  -> MMTel  INVITE   re-INVITE, a=sendonly: hold
  MMTel  -> MRFC   INVITE   the same offer, in the party's dialog with the MRFC
  MRFC   -> MRFP   Modify   the party's termination: recvonly, to the hold address
  party  -> MMTel  CANCEL
  MRFC   -> MMTel  487      (INVITE)
  MRFC   -> MRFP   Modify   back to sendrecv, the earlier address and payload type
  ```

  `internal/mrfc` の `TestACancelledHoldPutsThePartyBackInTheMix` と `TestACancelledResumeKeepsTheHold` は、Modify への MRFP の応答を遅らせたまま re-INVITE を取り消して、これを確かめます。
- **フォーカスは REFER を 200 (OK) で受け付けます。** RFC 3515 では、202 (Accepted) で応答することになっていました。RFC 7647 5 がこれを改め、REFER を受け付ける側は 200 を送り、202 を送ってはいけないことになりました。古い UA から 202 を受けた側は、200 と同じに扱います。RFC 6665 8.3.1 の SUBSCRIBE についての規定と同じです。改めた理由は、202 で伝わる情報は 200 と変わらず、途中のプロキシが 202 を吸収し、REFER の送信元まで届かないこともあるからです。TS 24.147 は RFC 3515 を、RFC 6665 と RFC 7647 による改訂を含めて参照していて、その流れの例でも 200 を返しています (A.4.4.1)。
- **REFER はそれぞれ refer イベントの購読を作ります** (RFC 3515 2.4.4)。フォーカスはすぐに、処理中であること (sipfrag のボディの `SIP/2.0 100 Trying`) を NOTIFY で通知します。相手への INVITE に最終応答が届いたら、その応答を最後の NOTIFY で通知し、Subscription-State を `terminated;reason=noresource` にします (2.4.7)。購読の有効期間は 4 分で、INVITE の処理にかかりうる時間より長くしてあります (3.4)。先に 4 分が過ぎたら、フォーカスは `terminated;reason=timeout` で購読を終えます (RFC 6665 4.2.1.4)。phone1 の側も、最後の `expires` が示した時刻に購読を終え、`active;expires=0` を受けたときはすぐに終えます (4.1.3)。
- **NOTIFY** には conference-info の XML (RFC 4575) が入っていて、参加者ごとに `<user>` と、`<status>` が `connected` の `<endpoint>` があります。`<user>` の `entity` は、網が保証した参加者の識別子です。`<endpoint>` の `entity` はフォーカスが生成する識別用のキーで、`urn:uuid:` の URI です。RFC 4575 5.7 は、このキーの決め方をフォーカスに任せ、例として Contact と GRUU を挙げています。GRUU は、利用者の特定の 1 台の端末を指す URI です (RFC 5627)。フォーカスは Contact を使いません。Contact は参加者の UE のアドレスなので、NOTIFY に入れると、ほかの網の購読者を含むすべての購読者に UE のアドレスが伝わってしまいます ([境界を越える会議](interconnect.md#境界を越える会議))。ラボの UE の各カードは、参加者の一覧を **Conference** の行に表示します。phone1 は購読が切れる前に更新します。更新されなかった購読は期限の時刻に終わり、フォーカスはそのとき `terminated;reason=timeout` の NOTIFY を送ります。そのあと、この購読には何も送りません (RFC 6665 4.2.1.4)。
- **NOTIFY の応答待ちは、購読ごとに独立しています。** フォーカスは、1 つの購読への NOTIFY を、前の NOTIFY に最終応答が届いてから 1 つずつ送ります。こうして NOTIFY は順に届きます。応答しない購読者がいても、参加する利用者への 200 も、ほかの購読者への NOTIFY も遅れません。

  応答しない購読者は、有効期限より早く購読が終了します。NOTIFY を送ってから 32 秒が過ぎて Timer F が切れても応答が無ければ、フォーカスはその購読を終えます。408 (Request Timeout) を受けたときも終えます。408 はタイムアウトと同じ扱いになるためです (RFC 5057 5.1)。481 のように、購読者の側にもう購読が無いことを示す応答を受けたときも同じです (RFC 6665 4.2.2)。そのあと、フォーカスはこの購読に何も送りません。最後の NOTIFY も送りません。再び通信できるようになった UE は、もう一度購読するものとされています (4.2.2)。

  購読が会議のセッションと同じダイアログ内にあれば、こうした失敗で終わるのはその購読だけです。セッションは同じダイアログで続き、参加者は会議に残ります (RFC 5057 5.1、5.2)。481 が示すのは、ダイアログのうちその用途 (usage) の状態が相手に無いことで、ダイアログそのものが無いことではありません。408 はタイムアウトと同じ扱いで、タイムアウトが影響するのは、その要求が属する用途だけです。

  `internal/mmtel` の `TestA481ToANOTIFYWithinTheDialogEndsOnlyThatSubscription` は、そうした NOTIFY に 481 で応答します。そのあと参加者は同じダイアログの re-INVITE で会議を保留にし、ほかの購読者にはその変化が NOTIFY で届きます。購読が終わったこの参加者には、フォーカスは保留を通知する NOTIFY を送りません。
- **匿名を要求した参加者は、会議の状態に識別子なしで記載されます。** フォーカスは匿名の要求に対応しなければならず、文書のどの URI でも識別子を明かさないことが推奨されています (RFC 4575 8.2)。このフォーカスは、どの URI にも識別子を入れません。利用者は Privacy ヘッダで匿名を要求します (RFC 3323 4.2)。`id`、`user`、`header` のどれも、その利用者の識別子が非通知であることを表します。非通知の指定は、この値でフォーカスに伝わります。会議を作る利用者と、自分からダイヤルインする利用者には OIR が (TS 24.605 4.6.5)、フォーカスが招待した利用者には TIR が (4.6.3) 適用されます。招待された利用者は 2xx で匿名を要求します。

  UE が自分で Privacy を付ける必要はありません。INVITE や 2xx がフォーカスに届く前に、その利用者のサービスがこの値を入れるからです。識別子を網が非通知にする利用者の INVITE には OIR のサービスが (TS 24.607 4.5.2.4)、応答する利用者の 2xx には TIR のサービスが (TS 24.608 4.5.2.9) 入れます。OIR の AS は `id` か `header` を入れます。識別子だけを非通知にするなら `id`、UE が自分では秘匿できない個人の情報もすべて秘匿するなら `header` で、どちらにするかは、その利用者の契約の設定で決まります (TS 24.607 4.5.2.4 item 1)。着信側の AS も `header` を同じ制限として扱い、代わりに `id` を入れます (4.5.2.9)。ですからフォーカスは、`header` が付いた相手の識別子も会議の状態に記載しません。OIR のモードが temporary で、既定が非通知の利用者は、`Privacy: none` を付ければ、その会議だけ識別子を通知できます。

  この参加者の `entity` は `sip:anonymous1@anonymous.invalid` になり、display-text は `Anonymous1` になります。次の参加者からは大きい番号になり、一度使った番号をフォーカスがもう一度使うことはありません。これは RFC 4575 5.6 の慣例に従った形式です。ホストは、RFC 2606 2 が予約したトップレベルドメイン `.invalid` にあり、DNS では解決できません。ユーザー部は、参加者の中で URI が重ならないようにするためのものです。この参加者もほかと同じく会議の状態の 1 人で、自分の `<endpoint>` と状態を持ちます。ほかの参加者には、その参加者がいることは分かりますが、誰であるかは分かりません。

  参加者が `user` で匿名を要求したときは、その参加者の要求で送る招待にも識別子を入れません。フォーカスは、招待する相手への INVITE に、REFER の Referred-By を入れません。この値に、その参加者の識別子が書かれているためです (TS 24.605 4.6.5)。識別子はフォーカスの外に出さず、どの NOTIFY にも入れません。フォーカスは、どの購読者がどの参加者に当たるかを、匿名の参加者についても管理しています。

  `internal/mmtel` の `TestPrivacyKeepsTheIdentityOutOfTheConferenceState` が、会議に参加する 3 通りの方法をすべて試します。`TestTheCreatorsIdentityRestrictionReachesTheConferenceState` は、UE が Privacy を付けない利用者で会議を作ります。OIR のモードが permanent で契約の設定が 2 通りの場合と、モードが temporary で既定が非通知の場合です。`Privacy: none` で識別子を通知する利用者でも会議を作ります。この場面の電話は匿名を要求しないので、キャプチャにはそれぞれの識別子が現れます。
- **会議は、作成者が退出すると終わります** (TS 24.147 5.3.2.7)。phone1 が通話を切ると、AS は phone2 と phone3 に BYE を送り、参加者ごとの MRFC とのダイアログにも BYE を送ります。
- **会議が終わると、すべての購読が終わります。** フォーカスは、残っている購読ごとに、Subscription-State が `terminated;reason=noresource` の最後の NOTIFY を送ります (TS 24.147 5.3.3.4、RFC 4575 3.3)。参加者によっては、会議のセッションのダイアログ内で購読しています。UE は、ダイアログの外の SUBSCRIBE に 403 が返ると、ダイアログの中で購読し直します (TS 24.147 5.3.1.2)。この参加者には、最後の NOTIFY がダイアログの中で届き、その NOTIFY に応答してから BYE が届きます。BYE で終わるのはセッションだけで、同じダイアログの購読は終わらないためです (RFC 5057 5.5)。このシナリオの電話は、ダイアログの外で購読します。ダイアログの中の購読は、`internal/mmtel` の `TestTheLastNOTIFYWithinADialogComesBeforeTheBYE` が試します。網が識別子を保証した参加者と、保証された識別子なしで参加した参加者の両方で試します。ただし、NOTIFY に応答が無かったためにフォーカスがすでに削除した購読には、最後の NOTIFY を送りません。
- **フォーカスは会議から退出した参加者の購読を、最後の NOTIFY で終わらせます** (TS 24.147 5.3.3.3)。Subscription-State は `terminated;reason=noresource` です。参加者が会議のセッションのダイアログ外で購読していても、ダイアログ内で購読していても同じです。ほかの購読者の購読は続き、会議の状態では、退出した参加者が `disconnected` になります。BYE でセッションが終わったダイアログに、この NOTIFY がどう届くかは、[ダイアログの中で購読したまま退出する](#ダイアログの中で購読したまま退出する)で説明します。

## フォーカスが相手を招待する方法

phone2 を会議に招待する INVITE (上の #8356) は、AS から phone2 へ直接送るわけではありません。フォーカスはこの INVITE を S-CSCF に送り、S-CSCF は利用者の発信と同じように送信先を決めます。

```text
focus    S-CSCF   HSS      I-CSCF   MMTel AS  P-CSCF   phone2
                                    services
 |        |        |        |        |         |        |  INVITE tel:+12025550102 with Replaces, Route: <sip:scscf...;lr;orig>,
 |        |        |        |        |         |        |  P-Asserted-Identity: <sip:conf-dqbrsch57wy3@conf...>
 |------->|        |        |        |         |        |
 |        |------->|        |        |         |        |  SAR UNREGISTERED_USER, sip:conf-dqbrsch57wy3@conf...
 |        |<-------|        |        |         |        |  SAA, the profile of the PSI user, with no iFCs
 |        |---------------->|        |         |        |  INVITE sip:+12025550102@ims...;user=phone, from ENUM
 |        |<----------------|        |         |        |  after the LIR: to the S-CSCF of phone2
 |        |------------------------->|         |        |  P-Served-User: phone2;sescase=term
 |        |<-------------------------|         |        |  the INVITE of the B2BUA
 |        |----------------------------------->|        |
 |        |        |        |        |         |------->|  INVITE, Contact: <sip:conf-dqbrsch57wy3@conf...>;isfocus
```

- **フォーカスは、会議の URI を発信者とする発信側の UA です** (TS 24.147 5.3.2.2.1、TS 24.229 5.7.3)。会議の URI は AS が提供する PSI です。フォーカスはこの URI を TS 24.147 5.3.2.5.4 の手順 2 のとおり P-Asserted-Identity に入れ、S-CSCF が担当する識別子もこの URI になります。AS は INVITE の最終的な送信先を自分では決めず、S-CSCF の URI に `orig` パラメータを付けて Route の先頭に入れます。この S-CSCF は、phone1 がファクトリの URI に送った INVITE を AS に届けた S-CSCF です。
- **`orig` があると、S-CSCF は発信側を担当します** (TS 24.229 5.4.3.1)。UE の Service-Route のユーザー部の `orig` と同じ目的のパラメータです。ここでの発信側の利用者は会議の URI で、登録されていません。S-CSCF は、登録していない利用者の代わりにアプリケーションサーバーが送る要求と同じく、`UNREGISTERED_USER` の SAR で HSS からプロファイルを受け取り (TS 24.229 5.4.3.2、NOTE 24)、`ORIGINATING_UNREGISTERED` の iFC を評価します。
- **HSS では、すべての会議の URI を 1 つの PSI ユーザーとして扱います** (TS 23.228 5.4.12.4)。ワイルドカードの PSI `sip:!.*!@conf.ims.mnc001.mcc001.3gppnetwork.org` と、私的サービス識別子 `conference@ims.mnc001.mcc001.3gppnetwork.org` です。PSI の 2 つの `!` のあいだは正規表現です。私的サービス識別子は、Cx の手順で PSI を扱うためだけに使います (TS 23.003 13.5 と 13.5A。`deploy/compose/hss.yaml` の `psi_users`)。SAA のプロファイルは会議の URI に `IdentityType` 2 (`WILDCARDED_PSI`) と、一致したワイルドカードの PSI を添えて示し (TS 29.228 B.2.1)、iFC を持ちません。S-CSCF はこのプロファイルを数分のあいだ保持するので、同じ会議へ次に招待するときには SAR を送りません。
- **そこから先、INVITE は phone1 の発信と同じ経路を通ります** (TS 23.228 5.4.12.5 c)。ENUM が番号を SIP URI に変え (TS 24.229 5.4.3.2 の手順 10)、S-CSCF は自分の URI を Record-Route に入れ、I-CSCF が phone2 を担当する S-CSCF を HSS に問い合わせます。返るのは同じ S-CSCF です。今度は着信側として phone2 を担当し、phone2 の着信側のサービスのために INVITE を MMTel AS に送ります。ほかの網の番号なら、S-CSCF は代わりに IBCF へ INVITE を送ります ([境界を越える会議](interconnect.md#境界を越える会議))。

## 会議に再び参加する

会議から退出した参加者は、会議が続いているあいだなら再び参加できます。UE は、フォーカスの Contact に入っていた会議の URI に INVITE を送ります (TS 24.147 5.3.1.4.1)。phone2 が電話を切り、そのあと会議の URI に発信したとします。

```text
phone2     P-CSCF   S-CSCF   MMTel AS              MRFC
                           services  focus
 | INVITE sip:conf-dqbrsch57wy3@conf...            |
 |-------->|------->|------->|        |            |  P-Served-User: phone2;sescase=orig
 |         |        |<-------|        |            |  the INVITE of the B2BUA, to the same URI
 |         |        |---------------->|            |  by DNS, without P-Served-User
 |         |        |        |        |----------->|  INVITE sip:conf=conf-dqbrsch57wy3@mrfc..., phone2's offer
 |         |        |        |        |<-----------|  200 OK, the answer of the MRFP
 |         |        |<----------------|            |  200 OK, Contact: <sip:conf-dqbrsch57wy3@conf...>;isfocus
 |         |        |------->|        |            |
 |<--------|<-------|<-------|        |            |  200 OK, the same Contact
```

- **INVITE は phone2 のほかの発信と同じ経路を通ります。** S-CSCF は phone2 の発信側のサービスのために、この INVITE を MMTel AS に送ります。B2BUA である AS は同じ URI に宛てた新しい INVITE を S-CSCF に返します。S-CSCF は上の SUBSCRIBE と同じく、DNS でフォーカスのアドレスを調べます。ほかの網からの INVITE は I-CSCF から入り、I-CSCF も DNS でフォーカスに送ります。フォーカスに INVITE を届けるのは iFC ではなく DNS なので、この INVITE には P-Served-User がありません。AS は P-Served-User の有無で、フォーカス宛ての INVITE と、phone2 のサービスのための INVITE を区別します。どちらも Request-URI は同じです。
- **フォーカスは、会議の作成者のときと同じ手順で phone2 を参加させます** (5.3.2.4.1)。phone2 のオファーを MRFC に送り、ミキシングに加える新しいターミネーションを要求します。MRFC が応答したら、MRFP のアンサーを入れ、Contact を `isfocus` 付きの会議の URI にして phone2 に応答します。phone2 のサービスを担当する AS は、招待された相手のときと同じく、その Contact を変更せずに中継し、自分の URI を Record-Route に入れます。phone2 が会議の URI に送る要求が、そのあとも AS を通るようにするためです (TS 24.229 5.7.5.1)。
- **NOTIFY** では、phone2 が再び `connected` になります。joining-method は、作成者と同じ `dialed-in` です。フォーカスが phone2 を招待したときは `dialed-out` でした。
- **網が識別子を保証した利用者なら、誰でも会議に参加できます。** Privacy に `id` か `user` を指定した利用者も参加できます。AS はこの利用者を匿名として扱い、保証された識別子が無くても参加を認めます (TS 24.229 5.7.1.4 a)。以前に参加していたかどうかは関係ありません。上限は参加者 6 人で、NOTIFY の maximum-user-count と同じです。7 人目には 403 (Forbidden) を返します。どの会議にも使われていない会議の URI 宛ての INVITE には、404 (Not Found) を返します (5.3.2.4.1 の手順 1)。会議の作成者が再び参加しようとしても同じです。作成者が退出した時点で会議は終わり、フォーカスはその URI を解放しているためです (5.3.2.7)。

スクリプトはこの場面を実行しません。`internal/mmtel/conference_network_test.go` の `TestRejoinWithTheConferenceURI` が、1 つのプロセスで動く IMS 全体でこの流れを確かめます。B が A の会議から退出し、会議の URI で再び参加し、ミキシングされた A の音声を受け取ります。

## ダイアログの中で購読したまま退出する

ダイアログの外の SUBSCRIBE に 403 が返った UE は、代わりに会議のセッションのダイアログ内で購読します (TS 24.147 5.3.1.2)。この場合、1 つのダイアログに用途 (dialog usage) が 2 つあります。INVITE が作ったセッションと、SUBSCRIBE が作った購読です (RFC 6665 4.5.2)。ダイアログは最後の用途が終わったときに終わり (RFC 5057 4)、BYE で終わるのはセッションだけです (5.5)。そのため、こうした参加者が電話を切っても、購読を終わらせる NOTIFY のやりとりが済むまで、ダイアログは残ります。上の phone2 と同じく自分から会議に参加した UE が、ダイアログの中で購読してから電話を切るとします。

```text
UE         P-CSCF   S-CSCF   MMTel AS
                           services  focus
 |-------->|------->|------->|        |  BYE
 |<--------|<-------|<-------|        |  200 OK from the B2BUA: the session ends, the dialog stays
 |         |        |<-------|        |  BYE on the other leg of the B2BUA
 |         |        |---------------->|
 |         |        |<----------------|  200 OK
 |         |        |------->|        |
 |         |        |<----------------|  NOTIFY Event: conference, Subscription-State: terminated;reason=noresource
 |         |        |------->|        |
 |<--------|<-------|<-------|        |  the same NOTIFY, on the leg of the B2BUA to the UE
 |-------->|------->|------->|        |  200 OK: the UE lets the dialog go
 |         |        |<-------|        |
 |         |        |---------------->|  200 OK: the B2BUA lets both legs go, and the focus the dialog
```

- **UE のサービスの AS が BYE に応答し**、もう一方の側のセッションを自分の BYE で終わらせます。B2BUA として中継する通話では、いつもこの動作です。ただし、この場合は両側のダイアログを残します。AS は、ダイアログの中の SUBSCRIBE を中継したので、購読が同じダイアログを共有していると判断できます。フォーカスは AS の BYE に 200 で応答し、そのあと同じダイアログで最後の NOTIFY を送ります (TS 24.147 5.3.3.3)。B2BUA はこの NOTIFY を UE に中継し、UE の 200 をフォーカスに返します。
- **両端とも、ダイアログを破棄するのは、BYE のときではなく購読が終わったときです。** フォーカスは、NOTIFY への応答が届いたらダイアログを破棄します。UE は、その NOTIFY に応答したらダイアログを破棄します。NOTIFY が届かなければ、B2BUA と同じく、購読の期限が切れてから 32 秒 (T1 の 64 倍) が過ぎたときに破棄します (RFC 5057 4.2)。
- **経路の上の B2BUA も同じです。** B2BUA は、ダイアログの中の SUBSCRIBE が作った購読が続くあいだ、両側のダイアログを保持します。破棄するのは、購読を終わらせる NOTIFY への応答が届いたとき、NOTIFY か購読の更新が失敗して購読が終わったとき、または購読の期限が切れてから 32 秒 (T1 の 64 倍) が過ぎたときです。この 32 秒のあいだに、期限が切れた購読を終わらせる NOTIFY を中継できます (RFC 6665 4.2.1.4)。利用者のサービスの MMTel AS はこうした B2BUA で、境界を越える会議の IBCF もそうです ([境界を越える会議](interconnect.md#境界を越える会議))。
- **BYE のあと、ダイアログは新しい用途を受け付けません。** 新しい購読を作ろうとする SUBSCRIBE には 603 (Decline) を返します。refer イベントの購読を作ることになる REFER にも 603 を返します。603 は、ダイアログとほかの用途に影響を与えずに、新しい用途だけを拒否する応答です (RFC 5057 5.6)。re-INVITE のようなセッションの要求には 481 を返します。セッションはもう終わっているためです。

このシナリオの電話はダイアログの外で購読するので、この流れはキャプチャに現れません。`internal/mmtel` の `TestAParticipantThatLeavesGetsTheLastNOTIFYWithinItsDialog` が、フォーカスでこの流れを試します。あとから参加した利用者と、会議の作成者の両方で試します。作成者の BYE では会議も終わります。B2BUA を通る流れは `internal/b2bua` の `TestASubscriptionWithinTheDialogsOutlivesTheBYE` が、2 つの網の IBCF を通る流れは `internal/ibcf` の `TestConferenceStateAcrossTheBorder` が、UE での流れは `internal/ue` の `TestTheUEKeepsItsDialogForTheLastNOTIFY` が試します。

## MRFC を運用から外す

運用者は、処理中のセッションを切断せずに、ノードを運用から外せます。ノードは新しい処理を受け付けず、処理中のセッションは最後まで処理し、すべて終わるのを待ちます。これをドレインと呼びます。

MRFC が処理中のダイアログを続けなければならないのは、ダイアログの状態が、INVITE を受けたインスタンスの中にあるからです。ダイアログの Contact にはそのインスタンスの名前が入り、MRFP のターミネーションの管理、タイマー、音声ガイダンスの終わりの通知を待つ処理も、そのインスタンスにあります。商用の網は MRFC を複数のインスタンスで動かし、AS の設定には 1 つの名前を書いて、新しい要求を DNS で各インスタンスに振り分けます。

MRFC のノードはそのための保守用の API をポート 8085 で提供しています。ポートは `deploy/compose/mrfc.yaml` の `maintenance` の節で設定します。この API はパスワードを求めないので、ポートはホストに公開していません。要求は MRFC のコンテナの中から送ります。管理上の状態 (administrative state) は TS 28.622 5.3.1 の値を取ります。ITU-T X.731 8.1.1.3 では、`UNLOCKED` は利用者へのサービスを許可し、`SHUTTINGDOWN` は既存の利用だけを許可し、`LOCKED` は利用者へのサービスを禁止します。この MRFC は、`UNLOCKED` でないあいだダイアログの外の INVITE だけを拒否し、`LOCKED` になったあとも、既存のダイアログの処理を続けます (手順 2 のあとの一覧)。

この節と次の節では、加入者 1 の UE を `ue` のサービスで動かします。ラボの `phone1`、`phone2`、`phone3` は加入者 1、2、3 を使うので、動かしているときは先に止めます。同じ加入者の UE が 2 台あると、互いの登録を上書きしてしまいます ([ラボの手順書](lab.md) の「UE シミュレータを操作する」)。

```sh
docker compose --profile phones rm -sf phone1 phone2 phone3
```

1. MRFC を shut down します。

   ```sh
   docker compose exec mrfc sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mrfc/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   応答の最後に MRFC の状態が付きます。ダイアログが 1 つも無ければ、すぐに `LOCKED` になります。

   ```json
   {"role":"mrfc","administrative_state":"LOCKED","operational_state":"ENABLED","users":0}
   ```

   `users` は、このインスタンスにあるダイアログの数です。受け付けたダイアログの外の INVITE のうち、まだ終わっていないものを 1 件ずつ数えます。音声ガイダンスは、再生が終わるか AS が止めるまで、会議の参加者は、会議に参加しているあいだ数に含めます。Request-URI が指すサービスや SDP を理由に拒否する INVITE も、応答を返すまでは数に含めます。Request-URI そのものを読めない INVITE は、数に含める前に 400 Bad Request で拒否します。音声ガイダンスを流しているあいだに shut down をすると `SHUTTINGDOWN` にとどまり、最後のダイアログが終わったときに `LOCKED` になります。ミキシングそのものは MRFP が実行するので、このノードが止まっても残ります。`operational_state` は、MRFC がサービスを提供できるかどうかを表します (TS 28.622 5.3.3)。ノードが動いているあいだは `ENABLED` です。MRFC と MRFP のあいだには、状態を監視できる常設の接続がありません。MRFP への操作は 1 つずつ別の要求で、MRFP が応答しなければ、その操作を必要とした INVITE を MRFC が拒否します。ノード全体は `docker compose exec mrfc wget -qO- http://127.0.0.1:8085/maintenance/v1/state` で見られます。

2. [通話を拒否する前の音声ガイダンス](#通話を拒否する前の音声ガイダンス)と同じように UE 1 の発信を規制して、UE 2 に発信します。

   ```sh
   docker compose run --rm ue xcap set baoc on
   docker compose run --rm ue call tel:+12025550102
   ```

   規制した発信なので `603 Decline` で終わりますが、その前に音声ガイダンスは流れません。

```text
 UE 1        P-CSCF      S-CSCF      MMTel AS      MRFC
 |  INVITE     |           |            |            |
 |------------>|---------->|----------->|            |  tel:+12025550102。OCB が規制する発信
 |             |           |            |----------->|  INVITE sip:annc@mrfc...;play=/provisioned/notice
 |             |           |            |  503 Retry-After: 30
 |             |           |            |<-----------|
 |  603        |  603      |  603       |            |  early media も Reason も無し
 |<------------|<----------|<-----------|            |
```

- **AS は RFC 4240 3 の Request-URI で MRFC に音声ガイダンスを要求します。** ここまでは、MRFC が運用中のときに通話を拒否する流れと同じです。
- **MRFC は 503 Service Unavailable に Retry-After: 30 を付けて返し**、MRFP には何も要求しません。ダイアログの外の要求は新しい処理を始める要求なので、`UNLOCKED` でないあいだ、MRFC は受け付けません。Retry-After は、クライアントがこのサーバーにほかの要求を送らずにいる秒数です (RFC 3261 21.5.4)。この値を定めた仕様はありません。30 秒はこのプロジェクトが選んだ値です。この応答には、要求されたサービスの P-Asserted-Identity が入っています。MRFC が最初の INVITE に返す応答には、必ずこのヘッダを入れます (TS 24.229 5.8.2.1.1.1)。
- **AS は、MRFC の名前について DNS が返した次のインスタンスへ INVITE を送ります** (RFC 3263 4.3)。AS が 503 を最終的な結果として扱うのは、試すインスタンスが残っていないときだけです。この網は MRFC を 1 台で動かしています。
- **AS は音声ガイダンスを流さずに、規制した発信を拒否します。** UE 1 には 603 がすぐ届きます。MRFP の early media を許可する信頼性のある 183 は送らず、音声ガイダンスを流してから拒否するときに AS が付ける `Reason` も 603 に付けません (TS 24.628 4.2.4)。規制のサービスそのものは変わりません。発信はどちらの場合も規制され、違いは音声ガイダンスが流れないことだけです。着信側の利用者が選ぶ呼び出し音も同じで、着信者を呼び出しているあいだ、発信者の UE が自分で呼び出し音を鳴らします。
- **会議を作る INVITE と、会議に参加する INVITE は拒否されます。** ミキシングする MRFP が使えなければ会議のメディアを用意できないので、フォーカスは参加を認めません。AS は MRFC が返した応答コードの 503 で拒否しますが、参加者に届くのは 500 Server Internal Error です。503 は、それを返したサーバーの状態を表す応答で、途中のプロキシの状態を表すものではありません。そのため、プロキシは 503 をそのまま中継せず、自分の 500 を返します (RFC 3261 16.7 の手順 6)。

`UNLOCKED` でないあいだ、MRFC は既存のダイアログの処理を続け、新しいダイアログを始める要求を拒否します。

引き続き処理するのは次の要求です。

- **既存のダイアログ内の要求**: 音声ガイダンスは最後まで流れ、参加者は会議に参加したままです。保留の re-INVITE と、ミキシングから外れたあとに復帰する参加者の re-INVITE (TS 24.229 5.8.4.1.1.1)、再生を止めるために AS が送る BYE (5.8.3.1.1) が当たります。MRFP が再生の終わりを通知したときは、MRFC 自身が BYE を送ります (5.8.3.2.1)。
- **ダイアログの外の OPTIONS**: これまでと同じように 200 を返します (RFC 3261 11.2)。ノードの能力を問い合わせる要求で、ノードは動作しているためです。

503 を返すのは **ダイアログの外の INVITE** です。RFC 4240 3 の音声ガイダンスの要求と、RFC 4240 5 の会議への参加の要求です。会議への参加は、同じ会議のほかの参加者がこのインスタンスにいても拒否します。ほかのインスタンスがその参加者を受け付けられれば、拒否しても参加の妨げになりません。この点が AS と違います。

会議への参加をどの MRFC のインスタンスでも受け付けられるのは、すべてのインスタンスが 1 つの `Store` を共有している場合だけです。会議をミキシングしている MRFP とコンテキストを `Store` に記録し、どのインスタンスにもすべての MRFP を設定してあるので、ほかのインスタンスが受け付けた参加者も同じ会議のミキシングに加わり、運用から外したインスタンスの参加者もそのまま残ります。`deploy/redundancy/redundancy.yaml` がこの構成で、各ノードの `store` の節が 1 つの Valkey サーバーを指します。会議の情報を自分のプロセスのメモリに置くインスタンスどうしでは、情報を共有できません。拒否された参加者を別のインスタンスが受け付けても、その会議のコンテキストが分からず、MRFP に別のコンテキストを作るので、会議が 2 つに分かれます。

この手順書の Compose のプロジェクトは MRFC を 1 台で動かし、会議の情報をそのインスタンスのメモリに置いています。そのため、運用から外しているあいだに、退出した参加者が再び参加しようとすると拒否され、会議はその参加者なしで続きます。会議のフォーカスは MMTel AS なので、MRFC を運用から外しても、そのまま動き続けます ([3 者会議](#3-者会議))。

MRFC は SUBSCRIBE を受け付けません。会議イベントパッケージを提供するのはフォーカスなので、MRFC に届いた SUBSCRIBE には、運用から外れているかどうかによらず 405 Method Not Allowed を返します。

3. 同じ要求に `UNLOCKED` を入れて MRFC を unlock し、UE 1 からもう一度発信します。

   ```sh
   docker compose exec mrfc sh -c '
   body="{\"administrative_state\":\"UNLOCKED\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mrfc/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   docker compose run --rm ue call tel:+12025550102
   docker compose run --rm ue xcap set baoc off
   ```

   UE 1 には、603 の前に音声ガイダンスが再び流れます。このあとのシナリオのために、最後のコマンドで発信の規制を解除します。

Wireshark では、`sip.Status-Code == 503 && ip.src == 172.28.0.85` で MRFC の 503 を、`sip.r-uri contains "annc@"` で音声ガイダンスを要求した INVITE を表示できます。PUT の要求はコンテナのループバックを通るので、キャプチャには現れません。

管理上の状態はノードのプロセスのメモリにあります。再起動したノードの状態は `UNLOCKED` です。`scripts/e2e-maintenance-sip.sh` はこの手順を実行し、キャプチャを確かめます。

## MRFP を運用から外す

MRFP は呼の音声を運ぶノードと同じメディア中継ノードです。運用から外す手順も同じで、`deploy/compose/mrfp.yaml` で設定するポート 8085 の保守用の API を使い、パスの役割の名前を `mrfp` にします。状態の意味と、中継ノードが引き続き処理する要求は、[メディア中継ノードを運用から外す](call.md#メディア中継ノードを運用から外す)にあります。`users` は、この MRFP にあるコンテキストの数です。再生中の音声ガイダンスと、ミキシング中の会議を、それぞれ 1 つずつ数えます。

呼の音声を中継するノードと違うのは、拒否の応答を受け取る相手です。MRFP に要求を送るのは MRFC で、音声ガイダンスの INVITE を受けたときと、会議の最初の参加者の INVITE を受けたときに、コンテキストの作成を要求します。

1. [MRFC を運用から外す](#mrfc-を運用から外す)と同じように UE 1 の発信を Ut で規制してから、MRFP を shut down して UE 2 に発信します。

   ```sh
   docker compose run --rm ue xcap set baoc on
   docker compose exec mrfp sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mrfp/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   docker compose run --rm ue call tel:+12025550102
   ```

   規制した発信なので `603 Decline` で終わり、その前に音声ガイダンスは流れません。MRFC 自身を運用から外したときと同じ結果です。

```text
 MMTel AS        MRFC             MRFP
 |   INVITE        |               |  sip:annc@mrfc...;play=/provisioned/notice
 |---------------->|               |
 |                 | GET /announcements/notice
 |                 |-------------->|
 |                 | 200 OK        |  MRFP にあり、1 回の再生の長さも返す
 |                 |<--------------|
 |                 | POST /contexts|  Add。発信側に向けたターミネーション
 |                 |-------------->|
 |                 | 503 Service Unavailable
 |                 |<--------------|  運用から外れているので、コンテキストを作らない
 |   503           |               |  設定の一覧にほかの MRFP が無い
 |<----------------|               |
```

- **MRFC は、その音声ガイダンスが MRFP にあるかを問い合わせます。** MRFP は、あると応答します。これはコンテキストを作る操作ではなく、MRFP の情報を読む Audit なので、ドレイン中の MRFP も通常どおり応答します。
- **MRFC はその音声ガイダンスを流すコンテキストの作成を要求します** (TS 29.333 5.17.2.2)。MRFP は 503 (Service Unavailable) を返し、エラーコードは `out_of_service` です。
- **MRFC は一覧の次の MRFP を試します。** Call-ID のハッシュ値で選んだ MRFP から始め、一覧の最後まで試すと先頭に戻ります。P-CSCF が中継ノードを試す順と同じです。TS 23.333 6.1.2 は新しい呼に使えなくなった MRFP に新しい接続を作らないよう求めています。この網の MRFP は 1 台なので、次に試す MRFP はありません。
- **MRFC は AS に 503 を返します。** 503 を返すのは、一覧の MRFP をすべて試したあとです。この応答に `Retry-After` は付きません。MRFC 自身は運用中で、`Retry-After` を付けると、その時間は MRFC に何も送らないよう AS に求めることになるためです (RFC 3261 21.5.4)。
- **AS は MRF を使わずに呼を処理します。** 規制した呼は、音声ガイダンスの early media を流さずに拒否し、603 に `Reason` を付けません。CAT も流れません。会議に参加しようとした利用者は拒否されます。ミキシングする MRFP が無ければ、会議のメディアを用意できないためです。

すでにドレイン中の MRFP がミキシングしている会議には、新しい参加者も参加できます。会議のコンテキストはその MRFP にしか無いので、MRFC は、既存のコンテキストへのターミネーションの追加をその MRFP に要求し、MRFP はそれを追加します。これでコンテキストが増えることはないため、この MRFP の最後の会議と最後の音声ガイダンスが終われば、ドレインも終わります。

2. 同じ要求に `UNLOCKED` を入れて MRFP を unlock し、UE 1 からもう一度発信します。

   ```sh
   docker compose exec mrfp sh -c '
   body="{\"administrative_state\":\"UNLOCKED\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mrfp/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   docker compose run --rm ue call tel:+12025550102
   docker compose run --rm ue xcap set baoc off
   ```

   UE 1 には、603 の前に音声ガイダンスが再び流れます。このあとのシナリオのために、最後のコマンドで発信の規制を解除します。

ラボの電話をまた使うときは、`docker compose --profile phones up -d phone1 phone2 phone3` で再び起動します。

Wireshark では、`http.response.code == 503 && ip.src == 172.28.0.86` でドレイン中の MRFP の拒否の応答が、`sip.Status-Code == 503 && ip.src == 172.28.0.85` で MRFC が AS に返す 503 が見られます。

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `sip.r-uri contains "annc@"` | 音声ガイダンスや呼び出し音を要求する INVITE。`contains "play=/provisioned/cat"` で CAT だけを選べます。 |
| `sip.r-uri contains "conf="` | MRFC の会議に参加者を加える INVITE。 |
| `sip.P-Early-Media` | early media を許可する応答と UPDATE。 |
| `sdp.media_attr == "content:g.3gpp.cat"` | CAT の SDP。 |
| `sip.Alert-Info contains "call-waiting"` | 割込の着信に返す 180。 |
| `sip.Refer-To contains "Replaces"` | 相手の会議への招待を要求する REFER。 |
| `sip.Replaces` | 既存の通話を置き換える、フォーカスの INVITE。 |
| `sip.Event contains "conference"` | 会議イベントパッケージの SUBSCRIBE と NOTIFY。 |
| `sip.Contact contains "isfocus"` | フォーカスの応答。 |
| `dns.qry.name contains "conf."` | 会議のフォーカスのアドレスを調べる DNS の問い合わせ。 |
| `rtp && ip.addr == 172.28.0.86` | MRFP の RTP。RTP のヒューリスティックを有効にして使います。 |
| `http && ip.addr == 172.28.0.86` | MRFP の制御の API。ターミネーションの POST、PUT、DELETE と、再生の終わりを通知する Notify です。 |

`scripts/e2e-mrf.sh` は、この表のフィルタをすべて、このシナリオのキャプチャに適用します。フレームが 1 つも見つからないフィルタがあれば、試験は失敗します。

## コードの場所

| ファイル | 内容 |
| --- | --- |
| `internal/mmtel/mrf.go`、`internal/mmtel/announcement.go` | AS と MRFC のダイアログと、通話を拒否する前の音声ガイダンス。 |
| `internal/mmtel/cat.go`、`internal/mmtel/catdata.go` | 着信側の AS の CAT と、HSS に保存する CAT のデータ。 |
| `internal/mmtel/waiting.go` | AS の CW。 |
| `internal/mmtel/conference.go`、`internal/mmtel/conferenceevent.go` | フォーカスと会議イベントパッケージ。 |
| `internal/scscf/session.go`、`internal/scscf/unregistered.go`、`internal/hss/psi.go` | 会議の URI を発信者とする要求の、S-CSCF での処理と、HSS の PSI ユーザー。 |
| `internal/mrfc`、`internal/netann` | MRFC と、RFC 4240 の Request-URI。 |
| `internal/mrfc/maintenance.go` | MRFC がノードの保守用の API に渡す状態と、運用から外されているあいだに拒否する要求。 |
| `internal/agw` | MRFP。ターミネーション、音声ガイダンス、ミキシングと、その制御の API。 |
| `internal/agw/maintenance.go` | メディア中継ノードがノードの保守用の API に渡す状態と、運用から外されているあいだに拒否する要求。 |
| `internal/ue/phone_conference.go`、`internal/ue/conference.go` | Swap、Merge と、会議の UE 側の処理。 |
| `internal/sip/call.go`、`internal/b2bua/subscription.go` | ダイアログを共有する購読のために BYE のあとも残るダイアログと、そのために両側のダイアログを保持する B2BUA。 |
| `internal/mmtel/mrf_network_test.go`、`internal/mmtel/conference_network_test.go`、`internal/mmtel/conference_border_test.go` | 同じ流れを、1 つのプロセスで動く IMS 全体で確かめる試験。最後のファイルは、ほかの網の相手との会議を確かめる。 |

## このプロジェクトで簡略化していること

どの項目にも、コードに `SIMPLIFIED:` のコメントがあります。`grep -rn "SIMPLIFIED:" internal cmd` ですべてを一覧できます。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| MRFC、TS 23.333 5.12 | MRFP が再生とミキシングに対応するのは G.711 PCMU だけで、トランスコードはしません。5.12.1 は MRFP にトランスコードと、少なくとも AMR への対応を求め、AMR-WB など TS 26.114 のほかのコーデックへの対応を任意としています。PCMU の無いオファーには、Warning 305 を付けた 488 を返します。 | 会議でミキシングするのはデコードした音声ですが、この実装には AMR のデコーダがありません。デコーダの追加には多くの実装が要りますが、追加しても、この手順書で追う信号はほとんど変わりません。UE シミュレータは PCMU をオファーに含めます。 |
| MRFC、RFC 4240 3、TS 24.229 10.3.2.2 | 用意してある音声だけを流し、Cr で URL から取得する機能はありません。 | WAV ファイルは MRFP の設定にあります。 |
| MRFC、TS 24.229 5.8.1 | Contact は GRUU ではなく、そのインスタンスの SIP URI です。 | GRUU は、ダイアログの外からでも、特定の 1 台に要求を届けられる URI です (RFC 5627 1)。この網には、MRFC とのダイアログの外から MRFC のインスタンスを指定して要求を送るノードがありません。 |
| MRFC、TS 24.229 5.8.2.1.1.1、RFC 4240 2 と 8 | 課金のデータを扱わず、sips: を必須にせず、AS を認証しません。 | このプロジェクトに課金の記録を作るノードは無く、キャプチャで中身が見えるように何も暗号化しないためです。 |
| MRFC、RFC 4240 3 | RFC が推奨する理由の文言は、ステータス行ではなく Warning に入れます。 | ステータス行には UA が標準の文言を書きます。 |
| MRFC、TS 23.333 6.1.2 と 6.1.3 | MRFC は使えない MRFP を記録せず、復旧したかどうかを Audit で確かめることもしません。6.1.2 は、復旧するまでその MRFP を使わないよう求めています。要求ごとに Call-ID か会議の ID から選んだ MRFP をまず試し、その MRFP が止まっていれば、Add が失敗してから次の MRFP に移ります。 | MRFP はメモリの情報だけで応答するので、余分にかかるのは、失敗した 1 回分の時間だけです。キャプチャには、拒否の応答と、次の MRFP への要求の両方が残ります。 |
| MRFC、TS 23.333 6.1.5.1 と TS 29.333 5.17.3.5 | MRFC のインスタンスが強制的に停止されたときや、ターミネーションを削除する前にプロセスが終わったときは、そのターミネーションが MRFP に残ります。続きは[突然停止した MRFC が MRFP に残すターミネーション](#突然停止した-mrfc-が-mrfp-に残すターミネーション)。 | ターミネーションを削除するのは、それを追加したダイアログの処理だけです。ダイアログが終わるときと、MRFC が作ったばかりの会議のコンテキストを破棄するときに削除します。MRFC は、ターミネーションの一覧をプロセスの外に保存しません。MRFC の Mp の操作にも、ノードが MRFP の制御に使う HTTP の API にも、再起動したことを通知する手段がありません。 |
| MRFC、ITU-T X.731 8.1.1.3 | `LOCKED` は利用者へのサービスを禁止しますが、`LOCKED` の MRFC も、`SHUTTINGDOWN` のときと同じように、既存のダイアログの処理を続け、どれも終わらせません。 | shut down では、最後のダイアログが終わってから `LOCKED` になるので、ダイアログを持ったまま `LOCKED` になるのは、音声ガイダンスを流しているあいだや、会議の参加者がいるあいだに lock したときだけです。要求を拒否しても、ダイアログは終わりません。MRFC が BYE を拒否すると、ダイアログが終わるのは AS の側だけで、そのターミネーションは MRFP に残ります (RFC 3261 15.1.1)。 |
| netann、RFC 4240 3 | locale、content-type、param1 から param9 は無視します。 | どの音声ガイダンスも 1 種類しかありません。 |
| MRFP、TS 23.333 5.10、RFC 3550 6 と 7.1 | ミキシングは PCMU だけに対応します。ジッタの吸収のためにバッファする量は、参加者ごとに、パケットの間隔から見込める量に加えて 40 ms までです。20 ms のフレームがそろえばすぐにミキシングし、遅れたパケットを待つための遅延は入れません。CSRC の一覧は書かず、RTCP も送りません。 | 1 つのブリッジにつないだ数台の UE の会議には、これで足ります。 |
| MRFP、RFC 3550 6 | 自分で作ったメディアの RTCP の送信者レポートを送りません。 | UE シミュレータには要りません。 |
| MRFP、TS 29.333 5.17.2.9 | 同じ名前で再作成した MRFP は、コンテキストのポートを復元しますが、再生は再開しません。流れていた音声ガイダンスやトーンは止まったままで、終わりの通知も MRFC に届きません。自分で生成するメディアの RTP の送信元 (SSRC) は再作成したときに変わり、ターミネーションが数えたパケットの数も 0 に戻ります。 | ターミネーションが音声ガイダンスのどこまで再生したかは、コンテキストと一緒に保存していません。その呼の次の音声ガイダンスは、MRFC が新しく開始します。会議の音声は、再作成したあともミキシングを続けます。 |
| AS、TS 24.182 4.5.5.3.7 | 着信者が 180 のあとに送るオファーの付いた UPDATE を、そのまま発信者に中継します。その時点で、発信者には呼び出し音が流れなくなります。 | UE シミュレータはそのときに UPDATE を送りません。 |
| AS、TS 24.182 4.5.5.3.7 b 2 と b 3 | プリコンディションの付いた着信者の 183 を、そのまま発信者に中継します。発信者のプリコンディションを確かめずに呼び出し音を始めます。 | 着信者が呼び出しを始めた時点で、両方のリソースはそろっています。 |
| AS、TS 24.147 5.3.2.3.1 の手順 2、TS 24.229 5.7.1.4 と 5.7.1.5 | AS が担当する利用者は誰でも会議を作れます。会議のポリシーも課金のアドレスもありません。 | 会議のポリシーのサーバーが無く、このプロジェクトのノードは課金の記録を作りません。 |
| AS、TS 24.147 5.3.2.4.1 の手順 2、TS 24.229 5.7.1.4 と 5.7.1.5 | フォーカスは INVITE の P-Asserted-Identity を利用者の識別子として受け取ります。会議の作成者について、S-CSCF から届いた識別子をそのまま使うのと同じで、それ以上は何も確かめません。続きは[参加する利用者についてフォーカスが確かめないこと](#参加する利用者についてフォーカスが確かめないこと)。 | 会議のポリシーが無く、AS は利用者の認証情報を持ちません。このプロジェクトの網では、フォーカスに届くどの要求にも、P-CSCF か信頼できる相手網が保証した識別子が入っています。 |
| AS、TS 24.229 5.7.3 NOTE 4 | AS は、会議の URI を担当する S-CSCF を、作成者の INVITE を送ってきた S-CSCF とみなし、Sh で HSS に問い合わせません。 | 設定に書く S-CSCF は 1 つで、網のすべての利用者と PSI を担当するためです。その S-CSCF を複数のインスタンスで動かすときも、すべてのインスタンスが 1 つの名前を共有し、状態を 1 つの保存先に置きます。 |
| AS、TS 24.147 5.3.2.6.2.2 | 参加者を退出させるようフォーカスに要求する REFER (method が BYE) は 403 で拒否します。 | IR.92 2.3.3 は求めていません。 |
| AS、RFC 4575 3.9 | 変化があるたびにすぐ通知し、通知を 5 秒に 1 回までに抑える処理をしません。 | IR.92 2.3.3 は 5 秒以内の通知を求めていて、小さな会議では状態の変化が少ないためです。 |
| AS、TS 24.147 5.3.3.2 の手順 2、RFC 4575 3.5 | 網が識別子を保証した購読者なら誰でも購読できます。 | 会議のポリシーがありません。 |
| HSS、TS 29.228 6.1.2.1 | HSS は PSI ユーザーの状態を管理しません。S-CSCF の名前も、登録の状態も、PSI Activation State も保存しません。そのため、どの S-CSCF の SAR にも応答します。PSI ユーザーは SIP URI の範囲で、iFC はありません。 | S-CSCF が PSI のプロファイルを要求するのは、その PSI を提供する AS が、PSI を発信者とする要求を送るときだけです。PSI への要求は DNS で AS に届くので、PSI をどの S-CSCF が担当するかを HSS に問い合わせるノードはありません。 |
| UE、RFC 3891 3、RFC 3892 | Referred-By に Authenticated Identity Body を付けません。 | REFER の送信者の識別子は、その利用者の網が保証しています。 |

### 突然停止した MRFC が MRFP に残すターミネーション

停止を指示されたノードは、BYE を送らずにダイアログを終了しますが、ターミネーションの削除の完了を待ちません。同じ名前で再起動したインスタンスも、再起動したことを ServiceChange で通知しません。残ったターミネーションはポートを開いたまま MRFP にあり、会議のコンテキストのミキシングの処理も動き続けます。コンテキストが空にならないので会議は Store に残り、あとから参加した人は、残ったターミネーションと一緒にミキシングされます。

### 参加する利用者についてフォーカスが確かめないこと

INVITE が信頼ドメインのノードから来たかどうかは確かめません (TS 24.229 5.7.1.4 b i、RFC 3325 8)。定員に空きのある会議には誰でも参加できます。P-Asserted-Identity が無く、Privacy に `id` も `user` も無い INVITE には、認証のチャレンジをせずに 403 を返します。

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

すべてのプロファイルのノードと UE を止め、イメージは残します。次の手順書をビルドし直さずに始められます。イメージも削除するときは、[システムを止める](capture.md#システムを止める)を見てください。
