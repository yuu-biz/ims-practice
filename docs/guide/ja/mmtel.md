# MMTel AS の付加サービス

[English](../en/mmtel.md)

> 無条件転送を設定した加入者に発信すると、発信者が指定した相手ではなく、転送先の電話が鳴ります。転送の設定を読むのは、着信側の MMTel AS です。

この手順書では、マルチメディア電話 (MMTel) の付加サービスを、IMS がどう実現しているかを追います。次のことが分かります。

- S-CSCF がすべての通話を MMTel AS に渡す仕組み
- AS が B2BUA として通話をどう扱うか
- 利用者が Ut の XCAP でサービスを設定する方法
- サービスごとの通話の流れ: 識別子の通知と非通知、着信転送 (CFU、CFB、CFNR、CFNL)、規制を、キャプチャで 1 つずつ読みます。

MMTel AS は業界では TAS (Telephony Application Server) や T-AS とも呼ばれます。この手順書では仕様の呼び名である MMTel AS を使います。

この手順書は次の版に沿っています。TS 24.229 V20.1.0、TS 24.604 V19.0.0 (CDIV)、TS 24.607 V19.1.0 (OIP、OIR)、TS 24.608 V19.0.0 (TIP、TIR)、TS 24.611 V19.0.0 (規制)、TS 24.615 V19.0.0 (CW)、TS 24.623 V19.0.0 (Ut)、TS 29.364 V19.1.0 (サービスのデータ)、TS 29.328 V20.0.0 (Sh)、TS 29.228 (フィルタ条件)、GSMA IR.92 v24.0 です。以下の条項番号はこれらの版のものです。

## 始める前に

- [音声通話の流れを追う](call.md) と [SMS の流れを追う](sms.md) を読んでおくこと。この手順書はそこで説明した通話の INVITE、PRACK、ACK と、IP-SM-GW のところで説明した初期フィルタ条件 (iFC)、オリジナルダイアログ識別子 (ODI)、P-Served-User の説明を前提にします。
- 略語の説明は [用語集](../../glossary.md) にあります。

## MMTel と、AS が必要な理由

IMS の電話は MMTel のサービスです (TS 24.173)。その付加サービスは、電話網が基本の通話に加えて、以前から提供してきたサービスです。発信者の識別子の通知と非通知 (OIP、OIR)、応答した相手の識別子の通知と非通知 (TIP、TIR)、着信転送 (CDIV)、発信と着信の規制 (CB)、保留 (HOLD)、通話中に 2 本目の着信を受ける割込通話 (CW) があります。VoLTE の網がどれを提供しなければならないかは、GSMA IR.92 2.3 にあります。

CSCF の役割は、信号のルーティングです。付加サービスには、利用者の設定を読み、それに従って通話の処理を変えるノードが必要です。そのため、どのサービスも、アプリケーションサーバー (AS) である MMTel AS の手順として規定されています。S-CSCF は iFC に従って、利用者の INVITE をすべて MMTel AS に送り、AS は通話ごとに利用者の設定を Sh で HSS から読みます (TS 29.364)。AS は設定のコピーを保持しないので、どのインスタンスでも、すべての利用者の通話を処理できます。利用者は UE と AS の間の HTTP のインタフェースである Ut で、XCAP を使って設定を変えます (TS 24.623)。役割 `mmtel` はその両方を動かします。SIP のポート 5060 で AS を、HTTP のポート 80 で XCAP サーバーを動かします。

IR.92 が網の対応を任意としている MWI と ECT (2.3.5、2.3.11) は実装していません。

## 登場するノード

| ノード | アドレス | MMTel での役割 |
| --- | --- | --- |
| UE 1 | 172.28.0.100 | 発信者。`tel:+12025550101`。 |
| UE 2 | 172.28.0.101 | サービスを設定する利用者 (served user)。`tel:+12025550102`。 |
| UE 3 | 172.28.0.103 | UE 2 が着信を転送する先。`tel:+12025550103`。 |
| P-CSCF | 172.28.0.40 | 発信者と応答者の識別子を、網が保証した値として P-Asserted-Identity に入れる。非通知の応答者の識別子は、UE に送る前に削除する (TIR)。 |
| S-CSCF | 172.28.0.30 | 3 人の利用者をすべて担当する。iFC に従って、すべての INVITE を MMTel AS に送る。着信側では、非通知の発信者の識別子を、UE に送る前に削除する (OIR)。 |
| I-CSCF | 172.28.0.20 | 着信者を担当する S-CSCF を、HSS に問い合わせる (LIR)。着信者が登録していないときも問い合わせる。 |
| MMTel AS | 172.28.0.75 | 役割 `mmtel`。SIP は `mmtel.ims.mnc001.mcc001.3gppnetwork.org`、Ut は `xcap.ims.mnc001.mcc001.3gppnetwork.org`。 |
| HSS | 172.28.0.10 | iFC を持つ (Cx)。利用者ごとの `MMTelServices` の文書と Ut のパスワードを、Sh の repository data として持つ。 |

## S-CSCF が MMTel AS を選ぶ仕組み

### 4 つのフィルタ条件

`deploy/compose/hss.yaml` は、どの加入者にも、SMS の 3 つの条件のほかに、MMTel AS の 4 つの条件を設定しています。

```yaml
- priority: 10
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: ORIGINATING_REGISTERED}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_TERMINATED}
- priority: 11
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: TERMINATING_REGISTERED}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_CONTINUED}
- priority: 12
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: TERMINATING_UNREGISTERED}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_CONTINUED}
- priority: 13
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: ORIGINATING_CDIV}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_TERMINATED}
```

`feature` は Annex E の要素ではありません。これらの条件が有効にする機能の名前で、運用者のための設定項目です。HSS のノードの保守用の API が、プロファイルの名前と一緒に返します ([SMS の手順書](sms.md))。

要素ごとの意味は次のとおりです (TS 29.228 Annex E。SMS と共通の要素は [SMS の手順書](sms.md) で説明しています)。

| 要素 | ここでの値 | 意味 |
| --- | --- | --- |
| `Priority` | 10 から 13 | SMS の条件 (0 と 1) のあとに評価する。どの条件も 1 つの session case にしか一致しないので、4 つが競合することはない。 |
| `ConditionTypeCNF` | `true` | グループ 0 とグループ 1 の AND (TS 29.228 B.2.3)。 |
| `SPT` の `Method` | `INVITE` | 通話だけを対象にする。この条件で AS が実行する利用者のサービス (識別子の通知と非通知、着信転送、規制) は、INVITE にだけ適用する。CDIV の iFC の例も Method を INVITE にしている (TS 24.604 Annex B)。 |
| `SPT` の `SessionCase` | `0`、`1`、`2`、`4` | ORIGINATING_REGISTERED は利用者からの発信。TERMINATING_REGISTERED は登録している利用者への着信。TERMINATING_UNREGISTERED は登録していない利用者への着信で、CFNL に必要になる。ORIGINATING_CDIV は、利用者への着信を AS が転送した通話。転送先への発信の規制など、利用者の発信側のサービスを適用する (TS 24.229 5.4.3.3 の手順 3)。 |
| `ServerName` | `sip:mmtel...:5060` | AS。DNS で名前解決する。 |
| `DefaultHandling` | 発信側は `1` (SESSION_TERMINATED)、着信側は `0` (SESSION_CONTINUED) | 規制は確実に適用する必要があるので、AS が応答しなければ、S-CSCF は利用者の発信を終了する。利用者への着信は、AS なしで処理を続ける (TS 24.229 5.4.3.2 の手順 5、5.4.3.3 の手順 4)。 |

着信側の条件に TERMINATING_UNREGISTERED があるので、HSS はどの試験用の加入者も、未登録の状態のサービスを持つ利用者として扱います。登録していない利用者の LIR は、DIAMETER_ERROR_IDENTITY_NOT_REGISTERED ではなく、S-CSCF に求める能力 (capabilities) を付けた DIAMETER_UNREGISTERED_SERVICE (2003) になります (TS 29.228 6.1.4.1 の手順 3)。S-CSCF は UNREGISTERED_USER の SAR で利用者のプロファイルを取り、これらの条件を評価します (TS 29.228 6.1.2.1)。着信転送を設定していなければ、AS は INVITE の内容を変えずに S-CSCF へ送り返し、S-CSCF が 480 を返します。

### P-Served-User と session case

1 つの AS が発信側と着信側の両方のサービスを担当するので、AS は INVITE ごとに、どの利用者のサービスを、どの session case で実行するのかを判定する必要があります。S-CSCF はそれを P-Served-User で伝えます (RFC 5502、RFC 8498。TS 24.229 5.4.3.2 の手順 5 b、5.4.3.3 の手順 4 c)。

```text
P-Served-User: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;sescase=orig;regstate=reg
P-Served-User: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;sescase=term;regstate=reg
P-Served-User: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;sescase=term;regstate=unreg
P-Served-User: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;orig-cdiv;regstate=reg
```

AS はこれで served user を決め (TS 24.229 5.7.1.3A)、その session case のサービスを、次の順に実行します (`internal/mmtel/sessioncase.go`)。

- **orig**: 発信の規制 (OCB)、OIR の順に実行します。応答には TIP を適用します。
- **term**: 着信の規制 (ICB) と匿名の着信の拒否 (ACR)、CFU と CFNL、OIP と TIR の順に実行し、そのあとで利用者へ INVITE を送ります。その結果が話し中なら CFB を、無応答なら CFNR を、利用者に届かなければ CFNRc を実行します。
- **orig-cdiv**: 転送元の利用者の OCB を実行します。

P-Served-User の無い INVITE は S-CSCF から来たものではないので、AS は 403 で拒否します。S-CSCF は、要求が網の外に出る前に P-Served-User を削除します (5.4.3.2 の手順 14A、5.4.3.3 の手順 13A)。

### オリジナルダイアログ識別子

IP-SM-GW のときと同じように、S-CSCF は Route の先頭に AS を、その次に ODI を付けた自分の URI を入れます (TS 24.229 5.4.3.2 の手順 5 a)。

```text
Route: <sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>,<sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr;odi=...>
```

IP-SM-GW のときと違い、MMTel AS は要求を S-CSCF に送り返します。AS は自分の Route を削除し、残りの Route に沿って新しい INVITE を送るので、INVITE は ODI を持って S-CSCF に届きます (TS 24.229 5.7.5.2.1 の手順 1、4)。S-CSCF は ODI を見て、一致した条件の次の優先度の条件から評価を続けます。転送のあとのように Request-URI が変わっていれば、代わりに転送元の利用者の ORIGINATING_CDIV の条件を評価します (5.4.3.3 の手順 3)。

## プロキシではなく B2BUA (1 つの通話に 3 つのダイアログ)

MMTel AS は routeing B2BUA として動きます (TS 24.229 5.7.5)。S-CSCF から届いた INVITE を UA として終端し、受けた INVITE をもとに、自分の Call-ID を付けた新しい INVITE を送ります。サービスが変更しないヘッダとボディはそのままコピーし、P-Charging-Vector の icid-value も残します。P-Charging-Vector から削除するのは orig-ioi だけです (5.7.5.1)。TS 24.604 4.5.2.6.0 は、To を変えずに転送する AS ならプロキシとして動いてもよいとしています。この AS はどのサービスでも B2BUA として動きます。転送先を呼び出しているあいだも、発信者とのダイアログを維持するためです。

発信側と着信側のそれぞれで AS を通るので、UE 1 から UE 2 への通話は 3 つのダイアログになります。Call-ID、タグ、CSeq は、ダイアログごとに別です。

```text
 UE 1 ── P-CSCF ── S-CSCF ── MMTel AS ── S-CSCF ── I-CSCF ── S-CSCF ── MMTel AS ── S-CSCF ── P-CSCF ── UE 2
 |<--------- dialog C1 ---------->|<------------ dialog C2 ------------>|<--------- dialog C3 ---------->|
            (UE 1's services: sescase=orig)                (UE 2's services: sescase=term)
```

キャプチャには次のように表れます。

- **1 つの通話に Call-ID が 3 つ。** 1 つの Call-ID でフィルタリングすると、1 つのダイアログだけが見えます。網の中では、3 つとも同じ icid-value を持っています (P-CSCF は、UE に送るメッセージから、この値を運ぶヘッダを削除します)。ラボは、この値が同じ 3 つのダイアログを 1 つの通話として表示します ([ラボの手順書](lab.md) の「シーケンス図の組み立て方」)。転送した通話ではさらに 3 つ増えます。転送先への AS の INVITE、転送のあとに S-CSCF が AS へ送る orig-cdiv の INVITE、転送先の利用者の AS の INVITE です。
- **LIR はダイアログ C2 のもの。** S-CSCF が I-CSCF に送る INVITE は、AS が送った C2 の INVITE だからです。
- **ダイアログの中の要求は、ダイアログごとに、届いた順に進む。** UE 1 の PRACK と ACK は UE 1 の AS が終端し、AS が C2 で新しい PRACK と ACK を送ります。UE 2 に PRACK を送るのは UE 2 の AS です。AS が送る PRACK には、UE 1 の PRACK のヘッダのうち、どちらかのレグだけのものではないヘッダ (P-Charging-Vector など) が入ります。UE 1 が PRACK に新しいオファーを入れたときは、そのオファーも AS の PRACK に入れて送ります (RFC 3262 5)。

  AS は、ボディの無い PRACK には UA と同じようにすぐ 200 を返します。そのうえで、それぞれの側の要求を、受け取った順に、前の要求に応答が来てから 1 つずつ送ります。UE と同じく、PRACK に 200 が来てから UPDATE を送るのはこのためです。待たずに送ると、TCP で送る大きな UPDATE が UDP で送る PRACK より先に着信側に届き、着信側が CSeq の小さい PRACK を拒否することがあります (RFC 3261 12.2.2)。PRACK に入れたアンサーと、UPDATE に入れたオファーが行き違うこともあります (RFC 3264)。

  順序は発信側と着信側で別々に管理するので、着信側の要求が発信側の要求を待つことはありません。AS は自分の側で受けた 2xx にすぐ ACK を返すので、200 が UE 1 に届くより先に、ACK が UE 2 に届くことがあります。BYE は、届いたダイアログの上で AS が応答し、AS は同じ Reason を付けた新しい BYE を次のダイアログに送ります (RFC 3326 2)。
- **信頼性のある暫定応答として中継するのは、信頼性のある形で届いた応答だけ。** AS が着信側の暫定応答を、発信側にも信頼性のある暫定応答 (100rel) として送るのは、その応答が信頼性のある形で届き、かつ発信側の INVITE が 100rel を提示しているときです。100rel なしで届いた応答は、発信側にも 100rel なしで送ります。そうした応答のセッション記述はアンサーではなく、100rel を付けて送ると、UE 1 がそれをアンサーとして処理し、2xx に入った正式なアンサーを無視するためです (RFC 3261 13.2.1、RFC 3262 3)。100rel を提示しなかった発信側は 2xx だけからアンサーを読むので、着信側がアンサーを信頼性のある 183 に入れ、200 には入れなかったときは、AS はその発信側に送る 200 に 183 のアンサーを入れます。
- **SDP を持つ re-INVITE と UPDATE は、もう一方のレグに中継し**、その応答を送信元に返します。HOLD の re-INVITE も同じです (TS 24.610)。セッションタイマーを更新するボディの無い UPDATE は AS が終端します。タイマーはダイアログごとにあるためです。

**re-INVITE への応答は、最終応答だけでなく暫定応答も中継します。** 着信者はオファーへのアンサーを信頼性のある 183 に入れて返し、新しいセッションのリソースが確保されるのを待ってから、セッションを変更することがあります (RFC 3312、TS 24.229 6.1.4.2 の項目 b)。このとき、AS は、183 と、それを確認する PRACK と、リソースの確保を通知する UPDATE を、どれも中継します。どれも、レグごとに別のダイアログのメッセージとして送ります。

```text
 UE 1        UE 1 の AS       UE 2
 |  re-INVITE: offer, Require: precondition
 |------------->|               |
 |              |  re-INVITE    |
 |              |-------------->|
 |              |  183: answer, Require: 100rel, RSeq
 |              |<--------------|
 |  183: RSeq   |               |
 |<-------------|               |
 |  PRACK: RAck |               |
 |------------->|               |
 |  200         |               |
 |<-------------|  PRACK: RAck  |
 |              |-------------->|
 |              |  200          |
 |              |<--------------|
 |  UPDATE: リソースを確保した
 |------------->|  UPDATE       |
 |              |-------------->|
 |              |  200: answer  |
 |              |<--------------|
 |  200: answer |               |
 |<-------------|               |
 |              |  200: re-INVITE への応答
 |              |<--------------|
 |  200         |               |
 |<-------------|               |
 |  ACK         |  ACK          |
 |------------->|-------------->|
```

### レグごとの 183 と PRACK

183 はレグごとに別のメッセージで、RSeq もダイアログごとに別の値です。AS は、自分が送った 183 への PRACK を UE 1 から受け取ってから、もう一方のレグの 183 に PRACK を送ります。こうして、AS は受信の確認をレグからレグへ中継します (RFC 3262 4)。AS が暫定応答を、信頼性のある暫定応答として中継するのは、その応答が信頼性のある形で届き、かつ re-INVITE が 100rel を提示しているときです。100rel なしで届いた応答は、100rel なしで中継します。そうした応答のセッション記述はアンサーではなく、100rel を付けて送ると、UE 1 がそれをアンサーとして処理し、あとから届く正式なアンサーを無視するためです (RFC 3261 13.2.1、RFC 3262 3)。

### 100rel を提示しなかった側への SDP

アンサーは 183 に入ったので、re-INVITE への 200 は SDP を持ちません (RFC 3262 5)。100rel を提示しなかった側は 2xx のセッション記述だけを読むので、AS はその側に送る 200 に、信頼性のある 183 のアンサーを入れます。AS は同じレグで re-INVITE のあとに届いた要求を、もう一方のレグが信頼性のある暫定応答を返し、AS がそれを信頼性のある暫定応答として中継した時点で、送れるようにします。その PRACK と UPDATE が re-INVITE の最終応答を待たないようにするためです。

### PRACK の時間切れ

UE 1 が信頼性のある 183 を 64\*T1 (32 秒) のあいだに PRACK で確認しないと、AS は re-INVITE に 500 を返します。RFC 3262 3 が UAS にそう求めています。このとき、もう一方のレグの 183 にも PRACK は送られません。RFC 3262 3 は UAS に、PRACK を受ける前にエラー応答を送ることを認めているので、AS は、もう一方のレグから届いたエラー応答を、PRACK を待たずに中継します。

### CANCEL と re-INVITE の最終応答

re-INVITE への CANCEL も、もう一方のレグに中継します。AS はその CANCEL に 200 を返し、受け取った CANCEL の Reason を付けた自分の CANCEL で、もう一方のレグの re-INVITE を取り消します (RFC 3261 9.1、9.2、RFC 3326 2)。セッションの変更がすでに済んでいるかどうかは相手にしか分からないので、AS は、もう一方のレグから届いた最終応答を re-INVITE の送信元に返します。相手は、変更していなければ 487 (Request Terminated) を返し、変更を済ませていれば CANCEL のあとでも 2xx を返します (RFC 6141 3.3、3.8)。

### 試験で確かめる応答

このプロジェクトの UE は re-INVITE に最終応答だけを返し、取り消すこともないので、スクリプトのキャプチャにはこれらの流れは現れません。`internal/b2bua` の試験が、これらの流れを 1 つのプロセスの中で確かめます (`TestReliable183ToAReINVITECrossesBothLegs`、`TestAnUnreliable183ToAReINVITEIsCopiedUnreliably`、`TestAReINVITEWithout100relKeepsTheAnswerForThe2xx`、`TestTheCancelOfARelayedReInviteReachesTheFarLeg`、`TestACancelledRelayedReInviteThatTheFarLegAnswersWith2xx`、`TestACancelledRelayedReInviteBeforeAnyAnswerGetsTheFarLegsFinalResponse`)。CANCEL のシーケンス図は[網間接続の手順書](interconnect.md)にあります。

### フォークした呼の early media

AS が送る INVITE は、その先のプロキシでフォーク (分岐) することがあります。着信者の複数の UE が、それぞれ別の early dialog で応答する場合です (RFC 3261 13.2.2.4)。AS は、発信者から見れば 1 つの UAS です。UAS は、1 つの要求へのすべての応答に、同じ To のタグを付けます (8.2.6.2)。そのため、着信側の early dialog がいくつあっても、発信者と AS の early dialog は 1 つです。発信者は、そのダイアログで最初に届いたセッション記述をアンサーとし、あとのものは無視します (13.2.1)。

そこで AS は、最初にセッション記述が届いたダイアログの応答はそのまま中継し、ほかのダイアログの応答は、セッション記述を削除して中継します。ほかのダイアログの 200 も、SDP を削除してから発信者に送ります。ただし、信頼性のある暫定応答がアンサーを運んでいなければ、2xx がアンサーを運ばなければなりません (13.2.1)。そのときの 200 には、最初のダイアログのアンサーをもう一度入れます。

ここまでは、最初のダイアログが続いているあいだの処理です。199 (RFC 6228) か転送でそのダイアログが終わったあとは、発信者のオファーへのアンサーとして次に届いたセッション記述を、そのまま発信者に中継します。プリコンディションを使う UAS は、発信者がリソースを確保したと分かってから利用者を呼び出すので、発信者がそのアンサーを受け取る必要があるためです (RFC 3312)。

### 応答したブランチへのメディアの切り替え

AS は、ダイアログごとに最後のセッション記述を保存しておきます。保存するのは、応答と UPDATE に入っていたセッション記述と、発信者の UPDATE と PRACK への応答に入っていたセッション記述です。200 が届くと、AS は、そのダイアログのセッション記述を使って、発信者のメディアの宛先を応答した UE に切り替えます。CAT があれば、トーンを止める UPDATE で切り替えます ([MRF の手順書](mrf.md))。

CAT が無ければ、発信者が 200 に ACK を返したあとで、AS は応答したダイアログのセッションを発信者にオファーします。発信者が Allow に UPDATE を入れていれば UPDATE で (RFC 3311)、入れていなければ re-INVITE で送ります (RFC 3261 14.1)。このオファーの `o=` 行は、発信者が最後に受け取ったセッション記述と同じで、版の番号 (version) だけを 1 上げます (RFC 3264 8)。このオファーが発信者のオファーと行き違うと、発信者は 491 (Request Pending) で拒否します。そのとき AS は、RFC 3261 14.1 が定める時間だけ待ってから、新しい要求でもう一度オファーします。

オファーの無い INVITE のあとでは、応答したダイアログの 200 が、その UAS のオファーを運ぶことがあります。そのときは、AS のオファーへの発信者のアンサーを、ACK に入れてその UAS に送ります (13.2.2.4)。`internal/mmtel` の試験が、この場合を確かめます (`TestForkBeyondTheAS`、`TestSessionOfTheBranchThatAnswered`、`TestSessionOfTheBranchThatAnsweredAfterGlare`、`TestOfferOfTheBranchThatAnswered`、`TestToneOfAForkedCall`)。このプロジェクトのノードは、どれも INVITE をフォークしません。

## Ut (XCAP でサービスを設定する)

### 文書

利用者ごとに、XCAP の simservs のアプリケーション使用法 (application usage) に従う XML 文書が 1 つあります (TS 24.623、RFC 4825)。XCAP サーバーは文書を保持しません。要求ごとに、利用者の `MMTelServices` の文書を、Service-Indication が `MMTEL-Services` の repository data として Sh で HSS から読みます (TS 29.364 7.2)。XCAP で読み書きできるのは、利用者が設定できる部分だけです。変更したときは、PUR で HSS に書き戻します (TS 29.328 6.1.2.1)。repository data には Sequence Number があり、HSS は更新のたびにその値を検査します。XCAP サーバーはこれを文書のエンティティタグ (ETag) として使います (RFC 4825 7.11)。

文書の URI は次のとおりです。

```text
http://xcap.ims.mnc001.mcc001.3gppnetwork.org/simservs.ngn.etsi.org/users/sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org/simservs.xml
```

`http://xcap.<ホームドメイン>` は、設定が無いときに UE が作る XCAP Root URI です (TS 23.003 13.9.1.2)。`users/` の次の部分は XUI (XCAP User Identifier) で、利用者のパブリックユーザ識別子です。`hss.yaml` が用意する文書には、IR.92 が求めるサービスがすべて入っています。CDIV と CB の規則は、`<rule-deactivated/>` を付けて無効にし、転送先を空にしてあります。UE は規則を追加するのではなく、既存の規則を変更してサービスを有効にします (GSMA IR.92 2.3.2 Note 3)。

### CFU を有効にする変更

`ue xcap set cfu on tel:+12025550103` は次の要求を送ります。

1. 資格情報を付けずに、文書の全体を **GET** します。AS はすぐに、`WWW-Authenticate: Digest` の 2 つのチャレンジを付けた **401** を返します。1 つ目は SHA-256、2 つ目は MD5 です (RFC 7616 3.3、TS 24.623 5.2.3.2.1)。この時点では UDR を送りません。サーバーは、ほかの処理より先に要求を認証します (TS 24.623 5.3.2.2)。チャレンジの realm はホームドメインで、どの利用者でも同じです。そのため、XUI の利用者が実在してもしなくても 401 の内容は同じになり、401 から利用者の有無は分かりません。
2. 1 つ目のチャレンジに対する `Authorization: Digest` を付けて、もう一度 **GET** します。AS はここで初めて、利用者の Ut のパスワードを、Service-Indication が `Ut-Digest-Credential` の repository data として Sh で読みます。そのパスワードで認証応答を確かめ、文書を読み、文書と `ETag: "0"` を付けた **200** を返します。UDR は 2 つです。AS が検証できない資格情報には、パスワードが違うときと同じ 401 を返します。XUI に当たる利用者がいないとき、利用者に Ut のパスワードが無いとき、ユーザー名が XUI の利用者のものでないときです。この 401 のチャレンジには、XUI の利用者に設定された Ut のパスワードの realm とアルゴリズムを入れます。HSS は、どのパスワードについても、ホームドメインを realm にして両方のアルゴリズムの H(A1) を作るので、2 つのチャレンジは同じになります。運用者が、ほかの realm の H(A1) や MD5 だけの H(A1) としてパスワードを設定したときは、2 つ目のチャレンジの realm やアルゴリズムがその設定に合わせて変わり、UE はそれにもう一度認証応答を返します (RFC 7616 3.3)。
3. 規則を 1 つだけ **PUT** します。URI の `~~` のあとがノードセレクタで、`If-Match: "0"` を付けます (RFC 4825 6、7.11。GSMA IR.92 2.3.2)。

   ```text
   PUT /simservs.ngn.etsi.org/users/sip:+12025550102@.../simservs.xml/~~/simservs/communication-diversion/cp:ruleset/cp:rule%5B@id=%22cfu%22%5D?xmlns(cp=urn:ietf:params:xml:ns:common-policy)
   Content-Type: application/xcap-el+xml
   If-Match: "0"

   <cp:rule xmlns="http://uri.etsi.org/ngn/params/xml/simservs/xcap" xmlns:cp="urn:ietf:params:xml:ns:common-policy" id="cfu"><cp:conditions/><cp:actions><forward-to><target>tel:+12025550103</target></forward-to></cp:actions></cp:rule>
   ```

   規則から `<rule-deactivated/>` が消え、転送先が入っています。AS は資格情報と文書をもう一度読み、規則を置き換え、変更後の文書を検証してから **PUR** で書き込みます。PUR の Sh-User-Data には `<SequenceNumber>1</SequenceNumber>` が入ります (TS 29.328 7.6.1、6.1.2.1)。**PUA** が返ると、AS は `ETag: "1"` を付けた **200** を返します。
4. 文書の全体を **GET** します。`ue xcap` はこれを設定として表示します。

GET と PUT の間に別の要求が文書を変更していれば、HSS は PUR を拒否し、AS は 412 を返します。UE は文書を読み直してやり直します。`ue xcap noreply 5` も同じように `NoReplyTimer` の要素を置き換えます。CFNR で転送するまでに着信者を呼び出す秒数で、5 から 180 までの値です (TS 24.604 4.9.1.1A)。

## 動かしてみる

`scripts/e2e-mmtel.sh` は以下の操作をすべて実行し、この手順書で説明するメッセージがキャプチャにあることを 1 つずつ確かめます。足りないメッセージがあればエラーで終わります。キャプチャは `captures/` に、通話、Ut、Sh のフレームの一覧は `e2e-out/mmtel-ladder.txt` に、UE のログは `e2e-out/` に残ります。通話にかかる時間は 90 秒ほどです。

サービスを 1 つだけ手動で試すには、システムを起動して UE 2 のサービスを設定します。`ue xcap` を使うのに、登録は必要ありません。

```sh
docker compose up -d --build
docker compose run --rm ue2 xcap \
  -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
  -password test-password-2 set cfu on tel:+12025550103
```

次に UE 3 を着信待ちにします。このコマンドは通話が終わるまで戻りません。

```sh
docker compose run --rm ue3 answer \
  -impi 001010000000003@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org \
  -password test-password-3
```

別の端末で、UE 1 から UE 2 に発信します。

```sh
docker compose run --rm ue call tel:+12025550102
```

UE 1 は `"msg":"call progress","status":181` を、続いて `"msg":"call answered"` をログに出します。UE 3 は着信をログに出します。サービスを無効にするときは、設定のときと同じ `-impi`、`-impu`、`-password` を付けて `set cfu off` を実行します。これらを付けないと、`ue xcap` は既定の UE 1 の設定を変えます。

```sh
docker compose run --rm ue2 xcap \
  -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
  -password test-password-2 set cfu off
```

ほかのコマンドは `ue xcap get`、`set SERVICE on|off [TARGET]` (`cfu`、`cfb`、`cfnr`、`cfnrc`、`cfnl`、`baic`、`bic-roam`、`acr`、`baoc`、`boic`、`boic-exhc`)、`oir restricted|not-restricted`、`noreply SECONDS` です。サービス `ue2` のアドレスは固定なので、`ue2` のほかのコンテナが動いているあいだは `ue2 xcap` を実行できません。

ラボの UE のカードからも同じことができます。[ラボの手順書](lab.md) の「UE シミュレータを操作する」を見てください。シーケンス図は通話のすべてのダイアログを MMTel AS の列も含めて 1 つの図に描きます。

## キャプチャを開く

`captures/` の最新のファイルを Wireshark で開き、次の表示フィルタを使います。

```text
(sip && !(sip.CSeq.method in {"REGISTER", "SUBSCRIBE", "NOTIFY", "MESSAGE"})) || (http && ip.addr == 172.28.0.75) || diameter.cmd.code in {301, 302, 306, 307}
```

通話、Ut、AS の Sh の読み出しと更新、LIR と SAR が見えます。**Telephony > VoIP Calls** は、ダイアログを 1 つずつ別の通話として並べます。

## AS を通る通常の通話

スクリプトの最初の通話です。着信転送と規制はすべて無効で、識別子も非通知にしません。フレームの番号は、スクリプトを 1 回実行したときの値です。

```text
#468  UE 1   -> P-CSCF  C1 INVITE tel:+12025550102
#589  S-CSCF -> MMTel   C1 INVITE  P-Served-User: <UE 1>;sescase=orig;regstate=reg, Route: mmtel, scscf;odi
#596  MMTel  -> HSS        UDR  Data-Reference 0 (RepositoryData), Service-Indication MMTEL-Services, UE 1
#612  HSS    -> MMTel      UDA 2001 with UE 1's MMTelServices
#618  MMTel  -> S-CSCF  C2 INVITE  same icid-value, Route: scscf;odi
#632  I-CSCF -> HSS        LIR  sip:+12025550102@...
#645  S-CSCF -> MMTel   C2 INVITE  P-Served-User: <UE 2>;sescase=term;regstate=reg
#658  MMTel  -> S-CSCF  C3 INVITE  same icid-value
#670  P-CSCF -> UE 2    C3 INVITE
      ... 183, PRACK, 180, PRACK dialog by dialog ...
#886  P-CSCF -> S-CSCF  C3 200 OK  P-Asserted-Identity: <sip:+12025550102@...>
#941  P-CSCF -> UE 1    C1 200 OK  P-Asserted-Identity: <sip:+12025550102@...>
#1164 UE 1   -> P-CSCF  C1 BYE
#1239 P-CSCF -> UE 2    C3 BYE
```

1. **UE 1 の S-CSCF が INVITE を AS に送ります** (TS 24.229 5.4.3.2 の手順 5)。P-Served-User と ODI を付けます。
2. **AS が UE 1 のサービスを UDR で読みます** (TS 29.364 7.2.0、TS 29.328 6.1.1)。既定の文書では、着信転送と規制の規則が無効で、識別子も非通知にしないので、AS は通話の内容を変えません。
3. **AS が新しい INVITE を送ります。これがダイアログ C2 です** (TS 24.229 5.7.5.2.1)。残りの Route、P-Asserted-Identity、サービスが変更しないヘッダをコピーします。
4. **S-CSCF は ODI から通話の処理を続けます。** ENUM を引き、INVITE を I-CSCF に送ります。I-CSCF は LIR で HSS に問い合わせます。
5. **UE 2 の S-CSCF が、今度は `sescase=term` で INVITE をもう一度 AS に送り** (5.4.3.3 の手順 4)、AS がダイアログ C3 を送り返します。そのあとは [通話の手順書](call.md) のとおりに進みます。
6. **200 には応答した相手の識別子が入っています。** UE 2 の P-CSCF は UE 2 の応答の P-Asserted-Identity に INVITE の P-Called-Party-ID を入れ (TS 24.229 5.2.6.4.4 の手順 1)、UE 1 がそれを受け取ります。これが TIP で、どの利用者も既定で持っています (TS 24.608 4.5.2.4)。

## OIR (発信者の識別子を非通知にする)

UE 1 は OIR の既定を非通知にしてから (`ue xcap oir restricted`。`simservs/originating-identity-presentation-restriction/default-behaviour` を PUT します) 発信します。hss.yaml の OIR のモードは temporary です。既定は利用者が選び、UE は `Privacy: none` を付ければ、その通話だけ識別子を通知できます (TS 24.607 4.5.2.4)。

- **UE 1 の AS** は `Privacy: id` を追加し、From を `"Anonymous" <sip:anonymous@anonymous.invalid>` にします (TS 24.607 4.5.2.4、RFC 3323 4.1.1.3)。P-Asserted-Identity は残します。網の中では、網が保証した識別子をそのまま使います。
- **UE 2 の AS** は OIP を実行します (TS 24.607 4.5.2.9)。UE 2 は OIP のサービスを契約しているので、AS は `id` を残します。発信者が非通知を選んだことを UE 2 に伝えるためです。
- **UE 2 の S-CSCF** は P-Asserted-Identity を削除します。UE は信頼ドメインの外にあり、Privacy に `id` があるからです (TS 24.229 5.4.3.3 の手順 12、4.4.2。RFC 3325)。

UE 2 に届く INVITE は、From が匿名で、`Privacy: id` が付き、UE 1 を特定できる情報は入っていません。TIR は、応答者の識別子について同じ処理をします。UE 2 の AS が UE 2 の応答の Privacy に `id` を入れ (TS 24.608 4.5.2.9)、UE 1 の P-CSCF が応答を UE 1 に送る前に P-Asserted-Identity を削除します (RFC 3325 7)。

## CFU (すべての着信を転送する)

UE 2 は上の手順のとおり、Ut で CFU の転送先を UE 3 に設定し、登録したままにしておきます。UE 1 が UE 2 に発信します。

```text
UE 1  P-CSCF S-CSCF  MMTel AS(UE 1)  I-CSCF  MMTel AS(UE 2)        UE 3
 |INVITE|     |           |            |          |                 |
 |----->|---->|---------->| C1         |          |                 |
 |      |     |<----------| C2         |          |                 |
 |      |     |------------------------>  LIR     |                 |
 |      |     |<------------------------|         |                 |
 |      |     |----------------------------------->| term: CFU      |
 |      |     |<-----------------------------------| 181 on C2      |
 |<-----|<----|<----------| 181 on C1  |          |                 |
 |      |     |<-----------------------------------| INVITE C4, cause=302, History-Info
 |      |     |----------------------------------->| orig-cdiv (C4) |
 |      |     |<-----------------------------------| INVITE C5      |
 |      |     |  ... I-CSCF, UE 3's S-CSCF, UE 3's AS (C6) ...      |
 |      |     |------------------------------------------------------->| INVITE with History-Info
 |<-----|<----|<---------------------------------------------------------| 200 OK
```

- **UE 2 の AS は、INVITE が届いた時点で転送します** (TS 24.604 4.5.2.6.3 item 1、4.6.7)。UE 2 には INVITE を送りません。
- **発信者には 181 Call Is Being Forwarded で通知します** (TS 24.604 4.5.2.6.4)。P-Asserted-Identity に UE 2 を、History-Info に転送の履歴を入れます。転送先のエントリには `Privacy=history` が付きます。UE 3 が自分の識別子の通知を認めているかどうかが、AS には分からないためです。
- **転送の INVITE がダイアログ C4 です** (TS 24.604 4.5.2.6.2)。
  - Request-URI は転送先を `user=phone` の SIP URI にしたもので、転送の理由 (RFC 4458) が付きます。`sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org;user=phone;cause=302` です。
  - History-Info には 2 つのエントリがあります。index 1 の UE 2 と、index 1.1 で `mp=1` が付いた UE 3 です。`mp=1` は、1.1 が 1 から宛先を変えたものであることを示します (RFC 7044 10.3)。

    ```text
    History-Info: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;index=1
    History-Info: <sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org;user=phone;cause=302>;index=1.1;mp=1
    ```

  - 理由の値は CFU が 302、CFB が 486、CFNR が 408、CFNL が 404、CFNRc が 503 です (TS 24.604 Annex C)。CFNRc は、利用者に届かないときの転送です。TS 24.604 4.5.2.6.6 は、100 以外の暫定応答の無いまま 408、500、503 のどれかが返ったときに、届かないとみなすことを AS に推奨しています。この AS は、応答がまったく返らないときも同じに扱います (`internal/mmtel/diversion.go` の `divertOn`)。
- **S-CSCF は ODI の付いた要求の Request-URI が変わったことを検出し**、転送の発信側として、UE 2 の発信側のサービスを起動します。INVITE は `orig-cdiv` を付けてもう一度 AS に届きます (TS 24.229 5.4.3.3 の手順 3、RFC 8498)。UE 2 の発信の規制は、ここで UE 3 への通話に適用されます (TS 24.611 4.6.7)。そのあと S-CSCF は番号を ENUM で UE 3 の SIP URI に変え (5.4.3.2 の手順 10)、通話はほかの通話と同じように、UE 3 の AS を通って UE 3 に届きます。

AS は 1 つの通話の転送を、hss.yaml の事業者の設定どおり 5 回までにします。回数は History-Info のうち、理由 (cause) の付いたエントリの数で数えます。それを超えると、`Warning: 399 ... "Too many diversions appeared"` を付けた 480 (CFB のときは 486) を返します (TS 24.604 4.5.2.6.1)。

## CFB (着信者が話し中)

UE 2 はダイアログ C3 の INVITE に **486 Busy Here** を返します。UE 2 の AS はそれに ACK を返し、UE 1 に 181 を送って、`cause=486` で転送します。History-Info の UE 2 のエントリには、応答の Reason が `Reason=SIP%3Bcause%3D486...` として付きます (TS 24.604 4.5.2.6.2.2 b、4.5.2.6.3)。

UE は、同時に扱える通話数の上限に達しているときのほか、呼び出し中の着信を利用者が拒否したときにも 486 を返します。利用者が拒否する操作は User Determined User Busy (UDUB) に当たります (IR.92 2.2.4)。CFB はどちらの場合も呼を転送します (TS 22.030 6.4.2.3、TS 24.604 4.9.1.3)。603 (Decline) のように 486 以外の応答で拒否した呼は、CFB の転送の対象になりません。

## CFNR (着信者が応答しない)

UE 2 は CFNR を UE 3 に設定し、無応答のタイマーを 5 秒にしてから、応答せずに呼び出し中のままにします。次のシーケンス図は、スクリプトを 1 回実行したときのものです。ダイアログには、現れた順に C1 から C6 の番号を付けています。

```text
#7660  34.861 UE 1   -> P-CSCF C1 INVITE tel:+12025550102
#7775  34.876 S-CSCF -> MMTel  C1 INVITE   P-Served-User: <UE 1>;sescase=orig;regstate=reg
#7779  34.876 MMTel  -> HSS       UDR      (UE 1's MMTEL-Services)
#7803  34.880 MMTel  -> S-CSCF C2 INVITE   tel:+12025550102
#7817  34.884 I-CSCF -> HSS       LIR      (UE 2)
#7830  34.887 S-CSCF -> MMTel  C2 INVITE   P-Served-User: <UE 2>;sescase=term;regstate=reg
#7834  34.887 MMTel  -> HSS       UDR      (UE 2's MMTEL-Services)
#7843  34.891 MMTel  -> S-CSCF C3 INVITE   sip:+12025550102@...
#7855  34.894 P-CSCF -> UE 2   C3 INVITE
#7858  34.896 UE 2   -> P-CSCF C3 183      then PRACK and 200 dialog by dialog
#7953  34.919 UE 2   -> P-CSCF C3 180      UE 2 rings
#7964  34.922 S-CSCF -> MMTel  C3 180      P-Asserted-Identity: <UE 2>; the no reply timer starts
#7990  34.926 P-CSCF -> UE 1   C1 180      then PRACK and 200 dialog by dialog
#8082  39.924 MMTel  -> S-CSCF C3 CANCEL   Reason: SIP;cause=408;text="Request Timeout"
#8094  39.925 P-CSCF -> UE 2   C3 CANCEL   Reason: SIP;cause=408;text="Request Timeout"
#8101  39.926 UE 2   -> P-CSCF C3 487
#8125  39.928 MMTel  -> S-CSCF C2 199      Reason: SIP;cause=408
#8127  39.928 MMTel  -> S-CSCF C2 181      History-Info: <UE 2>;index=1, <...+12025550103...;cause=408?Privacy=history>;index=1.1;mp=1
#8164  39.932 P-CSCF -> UE 1   C1 181
#8256  39.941 MMTel  -> S-CSCF C4 INVITE   sip:+12025550103@...;user=phone;cause=408, History-Info
#8294  39.946 S-CSCF -> MMTel  C4 INVITE   P-Served-User: <UE 2>;orig-cdiv;regstate=reg
#8314  39.950 MMTel  -> S-CSCF C5 INVITE
#8326  39.958 S-CSCF -> I-CSCF C5 INVITE   sip:+12025550103@... (after ENUM)
#8343  39.961 S-CSCF -> MMTel  C5 INVITE   P-Served-User: <UE 3>;sescase=term;regstate=reg
#8356  39.964 MMTel  -> S-CSCF C6 INVITE
#8369  39.968 P-CSCF -> UE 3   C6 INVITE   History-Info
       ... UE 3's 183, 180 and 200 back to UE 1 on C1 ...
```

- **最初の 180 で無応答のタイマーが始まります** (TS 24.604 4.5.2.6.3 item 2)。フォークのほかの分岐から来た 180 では、タイマーを再開始しません。UE 2 は利用者を呼び出すときに 180 を送ります。183 のあとで、プリコンディションを使うときはそれが満たされてからです (RFC 3261 21.1.2。[通話の手順書](call.md) の手順 9)。タイマーの長さは UE 2 の `NoReplyTimer` で、その要素が無ければ、hss.yaml にある事業者の既定値の 20 秒です (4.8.1)。
- **タイマーが切れると、AS は UE 2 への INVITE を、`Reason: SIP;cause=408` を付けた CANCEL で取り消します** (4.5.2.6.3 item 2)。この回では 180 の 5.0 秒あとでした。途中の CSCF はどれも、自分の CANCEL にこの Reason をコピーするので (RFC 3326 2)、UE 2 にも理由が伝わります。
- **199 Early Dialog Terminated** が、ダイアログ C2 の上で UE 2 の early dialog を終わらせます (RFC 6228)。UE 1 の AS は UE 1 との early dialog を 1 つだけ維持し、199 を UE 1 には送りません。そのため UE 1 には、181 と UE 3 の応答が同じ early dialog の上で届きます。
- 181 から先は CFU と同じように `cause=408` で転送します。

UE 2 が Q.850 の cause 19 (利用者が応答しない) の Reason を付けた 480 を返したときも、AS は無応答のタイマーが満了したときと同じように扱います (4.5.2.6.6)。

## CFNL (着信者が登録していない)

UE 2 は CFNL を UE 3 に設定し、登録していません。AS に届くまでの流れは、未登録の状態のサービスがある着信者への通話と同じです。

1. I-CSCF の UE 2 の **LIR** は S-CSCF に求める能力を付けた **DIAMETER_UNREGISTERED_SERVICE (2003)** になり、I-CSCF が S-CSCF を選びます (TS 29.228 6.1.4.1 の手順 3、6.7)。
2. その S-CSCF は **UNREGISTERED_USER** の **SAR** で UE 2 のプロファイルを取り (TS 29.228 6.1.2.1)、TERMINATING_UNREGISTERED の条件を評価します (TS 24.229 5.4.3.3)。
3. INVITE は `P-Served-User: <UE 2>;sescase=term;regstate=unreg` を付けて AS に届きます。AS の CFNL の規則には `<not-registered/>` の条件があるので、AS はすぐに `cause=404` で転送します (TS 24.604 4.5.2.6.2、4.6.7)。

CFNL が無ければ、AS は INVITE の内容を変えずに S-CSCF へ送り返し、S-CSCF が 480 を返します。[音声通話の流れを追う](call.md) で、登録していない加入者 3 に発信したときに 480 が返るのは、このためです。

## 規制

- **着信の規制 (BAIC)**: UE 2 が `baic on` にします。UE 2 の AS はほかのどのサービスよりも先に着信の規制の規則を評価し (TS 24.611 4.5.2.6.1、4.6.7)、INVITE に **603 Decline** を返します。UE 2 には INVITE を送りません。`<anonymous/>` の条件を持つ規則 (ACR) なら、代わりに **433 Anonymity Disallowed** を返します (RFC 5079)。
- **発信の規制 (BAOC)**: UE 1 が `baoc on` にします。UE 1 の AS は、ほかのサービスより先に発信の規制を評価し (TS 24.611 4.5.2.4.1)、**603** を返します。AS は着信者に向けた INVITE を送りません。緊急通報は規制の対象にしません。

どちらの 603 の前にも、発信者には音声ガイダンスが流れます。`deploy/compose/mmtel.yaml` に、MRFC (`mrfc:`) と音声ガイダンス (`announcement: notice`) を書いてあるためです。AS は、流す音声を Request-URI で指定した INVITE を SDP なしで MRFC に送ります (RFC 4240 3)。そのうえで、MRFP を指す SDP と `P-Early-Media: sendonly` を付けた 183 を、信頼性のある暫定応答として発信者に返します (TS 24.628 4.2.4、Annex G)。発信者が PRACK で 183 の受信を確認すると、AS は MRFC に ACK を送り、MRFP が音声ガイダンスを流し始めます。音声ガイダンスが終わると MRFC が BYE を送り、AS は `Reason: SIP;cause=603` を付けた 603 を返します。着信の規制では、キャプチャは次のようになります。

```text
#11978 51.547 UE 1   -> P-CSCF C1 INVITE tel:+12025550102
#12124 51.580 S-CSCF -> MMTel  C2 INVITE   P-Served-User: <UE 2>;sescase=term
#12140 51.584 MMTel  -> MRFC   M  INVITE   sip:annc@mrfc...;play=/provisioned/notice, no SDP
#12161 51.588 MRFC   -> MMTel  M  200 OK   SDP offer: the MRFP 172.28.0.86, PCMU, sendonly
#12164 51.589 MMTel  -> S-CSCF C2 183      SDP answer from the MRFP, P-Early-Media: sendonly
#12187 51.591 P-CSCF -> UE 1   C1 183      then PRACK and 200 dialog by dialog
#12232 51.603 MMTel  -> MRFC   M  ACK      SDP answer: the caller's media, recvonly
#12248 51.626 MRFP   -> agw       RTP      PCMU, the announcement, on to UE 1
#12378 52.709 MRFC   -> MMTel  M  BYE      the announcement has ended
#12383 52.710 MMTel  -> S-CSCF C2 603      Reason: SIP;cause=603;text="Decline"
#12427 52.714 P-CSCF -> UE 1   C1 603      Reason: SIP;cause=603;text="Decline"
```

INVITE が信頼性のある暫定応答を受け付けない発信者や、プリコンディションを必須にした発信者には、音声ガイダンスを流さずにすぐ 603 を返します。MRFC と MRFP の動作は、[MRF の手順書](mrf.md)で詳しく説明します。

BOIC と BOIC-exHC は着信者の番号の国番号をホーム網の国番号と比べます。ホーム網の国番号は `deploy/compose/mmtel.yaml` の `1` です (TS 24.611 4.9.1.4)。

## CW と HOLD

IR.92 は、割込通話を網ではなく UE で実現するよう求めています (2.3.4)。着信者の UE は `Alert-Info: <urn:alert:service:call-waiting>` を付けた 180 で、割込の着信であることを通知します (TS 24.615 4.5.5.3.2、RFC 7462)。着信者の AS は Alert-Info を変更せずに中継します。ただし、hss.yaml のように、割込通話であることを発信者に通知しない事業者の設定があれば、Alert-Info を削除します (TS 24.615 4.5.5.2.3)。

`ue serve` は通話中にも 2 本目の着信を受けます。UE はこの Alert-Info を付けて呼び出すだけで、自分からは応答しません。UE の API に `POST /answer` を送ると、UE は 1 本目を保留にしてから、2 本目の着信に応答します (TS 24.615 4.5.5.3.3)。3 本目の着信には 486 を返します。

CW は `scripts/e2e-mrf.sh` がキャプチャで確かめていて、その流れは [MRF の手順書](mrf.md) で追っています。1 つのプロセスの中では、`internal/mmtel/waiting_test.go` の `TestCommunicationWaiting` と、`internal/ue/phone_test.go` の `TestServeTwoCalls` が確かめています。

HOLD は `a=sendonly` を持つ re-INVITE で、AS はこの SDP を変更せずに、もう一方のレグに中継します (TS 24.610 4.5.2.1)。1 つのプロセスで動かす試験 `TestHoldThroughTheIMS` で確かめています。

## MMTel AS を運用から外す

運用者は、処理中の通話を切断せずに、ノードを運用から外せます。ノードは新しい処理を受け付けず、処理中の通話は最後まで処理し、すべて終わるのを待ちます。これをドレインと呼びます。

AS が処理中の通話を続けなければならないのは、通話の状態が、INVITE を受けたインスタンスの中にあるからです。両方のレグの Contact にそのインスタンスの名前が入るので、ダイアログの中の要求は同じインスタンスに届きます。会議の URI も、DNS でフォーカスのインスタンスに解決されます。商用の網は AS を複数のインスタンスで動かし、iFC には 1 つのサーバー名を書いて、新しい通話を DNS で各インスタンスに振り分けます。

AS のノードは、そのための保守用の API をポート 8085 で提供しています。`deploy/compose/mmtel.yaml` の `maintenance` の節で設定するポートで、Prometheus が収集する指標も同じポートで提供します。この API はパスワードを求めないので、ポートはホストに公開していません。要求は AS のコンテナの中から送ります。管理上の状態 (administrative state) は TS 28.622 5.3.1 の値を取ります。ITU-T X.731 8.1.1.3 では、`UNLOCKED` は利用者へのサービスを許可し、`SHUTTINGDOWN` は既存の利用だけを許可し、`LOCKED` は利用者へのサービスを禁止します。この AS は、`UNLOCKED` でないあいだ新しい通話などを始める要求だけを拒否し、`LOCKED` になったあとも、処理中の通話を続けます (手順 2 のあとの一覧)。

1. AS を shut down します。

   ```sh
   docker compose exec mmtel sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mmtel/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   応答の最後に AS の状態が表示されます。処理中の通話が無かったので、すぐに `LOCKED` になっています。

   ```json
   {"role":"mmtel","administrative_state":"LOCKED","operational_state":"ENABLED","users":0}
   ```

   `users` は AS が受け付けて、まだ終わっていない処理の数です。ダイアログの外の INVITE を 1 件ずつ、処理中の Ut の要求も 1 件ずつ数えます。利用者どうしの通話は、AS が中継する 2 つのレグを合わせて 1 件と数えます。

   会議はそれを作った利用者の通話として数えます。会議はその利用者が退出したときに終わるので、通話の長さは会議の長さと同じです (TS 24.147 5.3.2.7 の 3 番目の項目)。このインスタンスの会議に参加する INVITE は、それぞれ別に 1 件と数え、その参加者が会議に参加しているあいだ数に含めます。フォーカス宛てにダイヤルインする INVITE を数え、同じインスタンスがその利用者の発信側のサービスも担当するときは、そちらの通話も数えます。フォーカスが招待した参加者は数えません。招待の INVITE は、招待を要求した参加者がダイアログ内で送った REFER の処理として送るためです。

   Ut の要求は、XCAP サーバーが処理しているあいだだけ数に含めます。HSS の文書を読むか書くあいだだけの短い時間です。

   通話があるあいだに shut down を送ると、AS は `SHUTTINGDOWN` になり、最後の通話が終わると `LOCKED` になります。

   `operational_state` は AS がサービスを提供できるかどうかを示します (TS 28.622 5.3.3)。Sh の要求を受け付ける HSS のインスタンスが 1 つも無いあいだは `DISABLED` です。AS は最初の INVITE ごとに、担当する利用者のサービスの設定を読み、設定が読めなければ、どの通話も処理できないためです。`docker compose exec mmtel wget -qO- http://127.0.0.1:8085/maintenance/v1/state` で、ノード全体の状態を見られます。

2. UE 1 から UE 2 に発信します。

   ```sh
   docker compose run --rm ue call tel:+12025550102
   ```

   通話は `500 Server Internal Error` で終わります。

```text
 UE 1         P-CSCF         S-CSCF         MMTel AS
 |  INVITE      |              |               |
 |------------->|  INVITE      |               |
 |              |------------->|  INVITE       |
 |              |              |-------------->|  P-Served-User: <UE 1>;sescase=orig
 |              |              |  503 Retry-After: 30
 |              |  500         |<--------------|
 |  500         |<-------------|               |
 |<-------------|              |               |
```

- INVITE は [AS を通る通常の通話](#as-を通る通常の通話) と同じように AS に届きます。S-CSCF が UE 1 の発信側の iFC を優先度の順に評価し、`P-Served-User` と、Route に入れたオリジナルダイアログ識別子を付けて、INVITE を AS に送ります。
- AS は **503 Service Unavailable** と **Retry-After: 30** を返し、INVITE をどこにも送りません。ダイアログの外の要求は新しい処理を始める要求なので、`UNLOCKED` でない AS は受け付けません。Retry-After は、その時間だけこのサーバーにほかの要求を送らないよう、クライアントに求めるヘッダです (RFC 3261 21.5.4)。値を定めた仕様はありません。30 秒はこのプロジェクトが選んだ値です。
- AS は HSS に何も問い合わせません。拒否するかどうかを Sh の読み出しより先に判定するので、拒否した通話については UDR を送りません。
- S-CSCF はこの 503 をアプリケーションサーバーの失敗として扱い、サーバー名について DNS が返した次のインスタンスへ INVITE を送ります (RFC 3263 4.3)。この網の AS は 1 台だけなので、次のインスタンスはありません。複数台のときの動作は、TS 24.229 5.4.3.2 の NOTE 25A にあります。S-CSCF は利用者の新しいセッションを別の AS に割り当て、503 を返した AS は処理中のセッションを続けます。
- 次のインスタンスが無いとき、S-CSCF はその INVITE を送った iFC の **既定の処理** (default handling) に従います (TS 24.229 5.4.3.2、5.4.3.3)。`hss.yaml` は発信側の iFC に **SESSION_TERMINATED** を書いているので、通話はここで終わります。規制は必ず適用しなければならず、AS を通さずに処理を続けると、利用者が規制した相手にも通話がつながってしまうためです。S-CSCF は **500 Server Internal Error** を自分で返し、優先度の低い iFC は評価しません。プロキシは 503 をそのまま返さないためです (RFC 3261 16.7 の手順 6)。
- 利用者への着信の iFC は **SESSION_CONTINUED** です。着信側の iFC だけで AS に届いた通話は、この AS のサービスを受けないまま着信者へ進みます。S-CSCF はその次の iFC から評価を続け、どれも残っていなければ着信者の Contact へ INVITE を送ります。この通話では発信側の iFC の処理で通話が終わるので、着信側の iFC は評価しません。
- P-CSCF は 500 を UE 1 に返します。

`UNLOCKED` でないあいだ、AS は処理中の通話を続け、新しい処理を始める要求を拒否します。

引き続き処理するのは次の要求です。

- **既存のダイアログ内の要求**: 処理中の通話と、その転送、保留、AS がフォーカスである会議は、終わるまで続きます。AS が管理している購読のダイアログ内の SUBSCRIBE も含むので、購読者は既存の購読を更新したり終了したりできます (RFC 6665 4.1.2.3)。
- **このインスタンスにある会議を宛先にした要求**: ダイヤルインして参加する利用者と、退出したあとに再び参加する利用者の INVITE (TS 24.147 5.3.2.4.1)、同じ URI を宛先にして、その利用者が発信側で受けるサービスのために AS に届く INVITE、そして会議への購読を始める SUBSCRIBE です。その会議はこのインスタンスだけで動いています。会議の URI は DNS でこのインスタンスに解決され、会議のダイアログもほかのインスタンスには無いので、これらの要求を拒否すると、その利用者は続いている会議に参加できなくなります。
- **AS が転送した呼の INVITE**: S-CSCF は、転送した利用者が発信側で受けるサービスのために、P-Served-User に `orig-cdiv` を付けてこの INVITE をもう一度 AS に送ります (TS 24.229 5.4.3.3 の手順 3)。呼は shut down の前に始まっています。また、この session case の iFC は、AS が失敗するとセッションを終わらせます。そのため、503 を返すと、処理中の呼を終わらせることになります。
- **ダイアログの外の OPTIONS**: いつもと同じように 200 を返します (RFC 3261 11.2)。ノードの能力を問い合わせる要求で、ノードは動作しているためです。
- **XCAP サーバーがすでに処理を始めた Ut の要求**

503 を返すのは次の要求です。

- **新しい通話の INVITE**: 上のシーケンス図のように、担当する利用者の iFC に従って AS に届く INVITE です。
- **会議のファクトリ URI 宛ての INVITE**: このインスタンスに会議を作る要求です (TS 24.147 5.3.2.3.1)。
- **このインスタンスに無い会議の URI 宛ての INVITE と、購読を始める SUBSCRIBE**: このインスタンスにとっては、ほかのセッションと同じく新しい要求です。会議が終わると、AS はその URI を解放します (5.3.2.7)。
- **新しい Ut の要求**: XCAP サーバーは AS と同じノードの別のポートで動き、AS の管理上の状態に従うので、AS を運用から外すと Ut のサービスも止まります。`docker compose run --rm ue xcap get` は、設定ではなく HTTP の 503 を、Retry-After を付けて受け取ります。HTTP の 503 は、計画された保守などのために、サーバーが一時的に要求を処理できないことを表し、Retry-After は、クライアントが待つ時間の目安を示します (RFC 9110 15.6.4、10.2.3)。利用者の設定は失われません。設定の文書は HSS にあり、どのインスタンスもそれを読み書きするので、ほかのインスタンスに同じ要求を送れば、同じ文書を操作できます。shut down で AS が `LOCKED` になったときには、処理中の Ut の要求は残っていません。そのため、運用者がそのインスタンスを停止しても、Ut の要求が途中で切れることはありません。

3. 同じ要求に `UNLOCKED` を入れて、AS を unlock します。

   ```sh
   docker compose exec mmtel sh -c '
   body="{\"administrative_state\":\"UNLOCKED\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mmtel/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   次の通話は前と同じように、発信側でも着信側でも AS を通ります。

Wireshark では、`sip.Status-Code == 503 && ip.src == 172.28.0.75` で AS の 503 が、`sip.Status-Code == 500` でそのあとの 500 が見られます。PUT の要求はコンテナのループバックを通るので、キャプチャには現れません。

管理上の状態はノードのプロセスのメモリにあります。再起動したノードの状態は `UNLOCKED` です。`scripts/e2e-maintenance-sip.sh` はこの手順を実行し、キャプチャを確かめます。

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `sip.P-Served-User` | S-CSCF が AS に送る INVITE。`sip.P-Served-User contains "orig-cdiv"` は転送のあとの INVITE、`contains "regstate=unreg"` は登録していない利用者のための INVITE。 |
| `sip.Route contains "odi="` | S-CSCF のオリジナルダイアログ識別子を付けた、AS への要求。 |
| `sip.P-Charging-Vector` | 網の中にとどまる課金の情報。P-CSCF は UE に送るメッセージから P-Charging-Vector を削除します。`contains "icid-value=<1 つの通話の値>"` を追加すると、その通話のすべてのダイアログが見つかります。 |
| `sip.History-Info` | 転送した INVITE と、転送を通知する 181 と 200。 |
| `sip.r-uri contains "cause="` | RFC 4458 の理由を付けた、転送した INVITE。 |
| `sip.Status-Code == 181` | 転送の通知。 |
| `sip.Status-Code == 199` | 終わった early dialog。 |
| `sip.Privacy` | 識別子の非通知を求める要求と応答。 |
| `sip.from.addr == "sip:anonymous@anonymous.invalid"` | 匿名の発信者。 |
| `sip.Method == "CANCEL" && sip.Reason` | CFNR のものなど、Reason を付けた CANCEL。 |
| `http && ip.addr == 172.28.0.75` | Ut。`http.www_authenticate` はチャレンジ、`http.request.method == "PUT"` は変更、`http.response.line matches "^etag:"` は版を見つける。 |
| `diameter.cmd.code in {306, 307} && ip.addr == 172.28.0.75` | MMTel AS の UDR と PUR。`diameter.Service-Indication == "MMTEL-Services"` はサービスのデータの読み出し、`== "Ut-Digest-Credential"` は Ut のパスワードの読み出しを見つける。 |
| `diameter.Experimental-Result-Code == 2003` | 未登録の状態のサービスを持つ利用者の LIA。 |

`scripts/e2e-mmtel.sh` は、この表のフィルタをすべて、このシナリオのキャプチャに適用します。フレームが 1 つも見つからないフィルタがあれば、試験は失敗します。

## コードの場所

| パッケージ、ファイル | 内容 |
| --- | --- |
| `internal/mmtel/mmtel.go`、`call.go` | routeing B2BUA としての AS。AS の UA、呼ごとの手順、着信側への INVITE、AS 自身が返す応答。 |
| `internal/mmtel/hooks.go`、`fields.go` | 2 つのレグのあいだで中継するメッセージに AS が入れる値。もう一方の側に渡すヘッダ、課金ベクタ、通話の記録。 |
| `internal/b2bua` | 呼の 2 つのダイアログの間の中継。応答と PRACK、2xx とその ACK、届いた順に渡すダイアログ内の要求、フォークしたときの early dialog、呼の終わり。中継する内容は AS が決める (`Hooks`)。 |
| `internal/mmtel/sessioncase.go` | session case ごとのサービスの順番。 |
| `internal/mmtel/identity.go` | OIP、OIR、TIP、TIR。 |
| `internal/mmtel/diversion.go` | CDIV。CFU、CFB、CFNR、CFNRc、CFNL、History-Info、181、無応答のタイマー。 |
| `internal/mmtel/barring.go` | OCB、ICB、ACR。 |
| `internal/mmtel/waiting.go` | CW。 |
| `internal/mmtel/services.go`、`store.go` | 通話ごとの Sh の読み出しと、Store に置く通話の記録。 |
| `internal/mmtel/maintenance.go` | AS がノードの保守用の API に渡す状態と、運用から外されているあいだに拒否する要求。 |
| `internal/simservs` | simservs と MMTelServices の文書、その規則 (RFC 4745)、XCAP のノードセレクタ、規則の評価。 |
| `internal/xcap` | Ut の XCAP サーバー、HTTP Digest、UE のクライアント。 |
| `internal/ue/xcap.go`、`cmd/ue/xcap.go` | `ue xcap` と UE の付加サービス。 |
| `internal/scscf/services.go` | P-Served-User、ODI、ORIGINATING_CDIV の条件。 |
| `internal/scscf/session.go` | 登録していない着信者のサービスと、S-CSCF が着信者の UE に送る前に削除する識別子。 |
| `internal/pcscf/identity.go` | P-CSCF が着信者の応答で示す識別子と、発信者の UE に送る前に削除する識別子。 |
| `internal/hss`、`deploy/compose/hss.yaml` | repository data としてのサービスのデータと Ut のパスワード、4 つの条件。 |
| `internal/mmtel/network_test.go` | IMS 全体を 1 つのプロセスで動かして、すべてのサービスを確かめる試験。 |

## このプロジェクトで簡略化していること

各項目には、コードに `SIMPLIFIED:` のコメントがあります。`grep -rn "SIMPLIFIED:" internal cmd` ですべてを一覧できます。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| AS、TS 24.604 4.5.2.6.2.3 | History-Info の最後のエントリに理由 (cause-param) があれば、served user と比べずに served user のエントリとみなす。 | この網では、転送した要求が転送先の利用者の AS に届くのはその場合だけ。比べるには、どの識別子が同じ利用者の別名 (alias) かを示す一覧が要る。 |
| AS、TS 24.604 4.5.2.6.4 | 181 で音声ガイダンス (TS 24.628) を流さない。 | AS は 181 のあとすぐに呼を転送先へ進める。先に音声ガイダンスを流すには、発信者のメディアの宛先を MRFP に変え、そのあと転送先に変える必要がある。その early dialog は、転送のときに 199 で終わることがある。 |
| AS、TS 29.364 8.1 | AS はサービスのデータの変更を購読せず、通話ごとに読み直す。 | 通話ごとに読めば、Sh-Subs-Notif も通知も要らない。 |
| AS、TS 24.611 4.9.1.4 NOTE 3 | served user はホーム網にいるものとみなすので、BIC-Roam の条件は成り立たない。 | ローミング中かどうかは利用者の登録から分かるが、AS にはその情報が届かない。 |
| AS、RFC 3262 5 | オファーの無い INVITE が AS の先でフォークしたとき、発信者は最初の early dialog のオファーにアンサーする。AS は、ほかの early dialog のオファーを、発信者との early dialog の UPDATE で発信者にオファーしない。続きは[ほかの early dialog のオファーの扱い](#ほかの-early-dialog-のオファーの扱い)。 | そのとき、最初のオファーへの発信者のアンサーが、まだ届いていないことがある。また、UPDATE を受け付けない発信者は、200 より前にほかのオファーを受け取れない。このプロジェクトのノードは、どれも INVITE をフォークしない。 |
| AS、RFC 3261 12.2.2 | 同じ名前で再作成した AS のインスタンスは、前のプロセスの呼を引き継がない。そうした呼のダイアログ内の要求には、UE が切ったときの BYE も含めて、481 (Call/Transaction Does Not Exist) が返る。続きは[停止した AS が Store に残す記録](#停止した-as-が-store-に残す記録)。 | 呼を引き継ぐには、UA が自分で作っていないダイアログを引き継ぎ、前のプロセスが送ったどの CSeq よりも大きい値で要求を送り、2 つのレグの間の中継を復元する必要があるため。Store の呼の記録は、Replaces が指すダイアログのもう一方のレグを探すためだけに使う。 |
| AS、ITU-T X.731 8.1.1.3 | `LOCKED` は利用者へのサービスを禁止するが、`LOCKED` の AS も、`SHUTTINGDOWN` のときと同じように処理を続け、処理中の通話と会議を終わらせない。 | shut down では、最後の処理が終わってから `LOCKED` になるので、通話を持ったまま `LOCKED` になるのは、通話があるあいだに lock したときだけ。要求を拒否しても、通話は終わらない。AS が BYE を拒否すると、通話が終わるのは BYE を送った利用者の側だけで、もう一方のレグは残る (RFC 3261 15.1.1)。 |
| XCAP、RFC 4825 8 | xcap-caps の文書は認証なしで読める。 | Sh は資格情報をパブリックユーザ識別子で探すが、それが分かるのは利用者のディレクトリの文書だけ。この文書には利用者の情報が無い。 |
| XCAP、RFC 7616 3.4 と 5.5 | 使用済みの nonce count を検出しないので、nonce の有効期間のあいだは、同じ要求のリプレイも受け付ける。 | nonce count を記録するには、すべてのインスタンスが共有する Store が要る。PUT と DELETE にはいつも If-Match が付くので、文書が変わったあとのリプレイは 412 になる。 |
| XCAP、TS 24.623 5.2.2 と 5.2.3.1、GSMA IR.92 2.2.2 | GBA (TS 33.222、TS 24.109) と認証プロキシを実装しない。 | GBA には BSF と Zh が要り、ここで学ぶには大きすぎる。IR.92 も推奨しているだけ。 |
| XCAP、TS 24.623 5.2.3.2.1 | 自分の正しいパスワードでほかの利用者の文書を要求した利用者には、認可の拒否を表す 403 (5.2.3.2.1 b) ではなく 401 を返す。 | Sh は Ut の資格情報を XUI のパブリックユーザ識別子でしか引けないので、サーバーが認証できるのは文書の持ち主だけになる。どちらの応答でも要求は拒否される。 |
| XCAP、TS 24.623 5.2.1.2 と 5.2.3.3 | 文書の変更を購読しない (xcap-diff、RFC 5875)。 | 代わりに、UE は変更のたびに文書を読み直す。 |
| XCAP、TS 24.623 5.3.1.3 と 5.3.2.5 | POST によるパスワードの確認と変更、サービスのパスワード管理に対応しない。パスワード管理の下にあるサービスは変えられない。 | IR.92 2.3.9 は網が 5.3.2.5 を省くことを認めている。利用者の認証は Digest でできている。 |
| XCAP、TS 24.623 5.2.3.1 と RFC 4825 8 | Ut は TLS を使わない平文の HTTP にする。 | SIP や Diameter と同じく、既定では信号を暗号化しない方針のため。キャプチャで中身を読めるようにしている。 |
| simservs、TS 24.604 4.9.1.3、TS 24.611 4.9.1.4 | 条件 cp:sphere、cp:validity、ss:presence-status、ocp:external-list、ocp:other-identity を受け付けない。 | IR.92 2.3.8 と 2.3.9 は求めていない。プレゼンスのサーバーもリストのサーバーも無い。 |
| simservs、TS 24.623 5.2.3.4 と 6.2 e | サービスの能力の部分 (*-serv-cap の要素) を文書に入れない。 | 変更は、サーバーが受け付けるサービスと条件に照らして確かめる。 |
| simservs、TS 24.611 4.9.1.4 | 番号の国は国番号で決めるので、国番号 1 の北米番号計画 (NANP) の国々は 1 つの国になる。国番号の無い番号は利用者の国とみなす。 | 国ごとの番号計画は対象外。 |
| simservs、TS 24.611 4.9.1.4 | BOIC-exHC のホーム網は、ホーム網の国とみなす。 | 網ごとの番号の範囲を持たない。 |
| simservs、RFC 3261 19.1.4、RFC 3966 4 | 番号は区切りの記号とパラメータを除いて比べ、SIP URI はスキーム、ユーザー、ホストで比べる。 | IMS の網が保証する識別子なら、これで足りる。 |
| simservs、RFC 4745 7.1.3 | ドメインは、パーセントエンコードを戻さず、`ToASCII` もせずに比べる。 | IMS のドメインは ASCII。 |
| simservs、TS 29.364 7.2.1 | OIP、OIR、TIP、TIR、CDIV、CW、HOLD、CB だけを扱い、文書にあるほかのサービスの要素は、残すが解釈しない。 | IR.92 2.3 が網に求めるサービスは、これで全部。 |
| UE、GSMA IR.92 2.6 | Ut の User-Agent は、GSMA PRD RCC.07 の規則のとおりには作らず、製品トークンだけにする。 | このプロジェクトのノードは、どれも User-Agent によって動きを変えない。 |
| UE、GSMA IR.92 2.3.2 | `ue xcap` は、最後の登録で既定となる識別子ではなく、コマンドラインの `-impu` を XUI にする。`ue serve` は既定の識別子を使う。 | `ue xcap` は登録を必要としない。ソフトフォンではどちらも同じ。VoLTE の UE は一時的な識別子で登録するので、付加サービスは `ue serve` で設定する。 |
| S-CSCF、TS 24.229 5.4.3.3 の手順 12 | History-Info の項目に非通知 (RFC 7044 10.1.2) を適用しない。 | 転送した通話では、転送元の利用者のエントリを、AS が書いたとおりに中継する。 |
| I-CSCF、TS 24.229 5.3.2.1、5.3.2.1A、5.3.2.2 | 利用者の代わりに要求を送る AS のための「orig」の処理と、選んだ S-CSCF が応答しないときに別の S-CSCF を選ぶ処理を実装しない。 | 代わりに要求を送る AS は会議のフォーカスだけで、フォーカスは要求を S-CSCF に直接送る。選び直せる別の S-CSCF も無い。 |
| HSS、TS 29.228 6.1.4.1 の手順 2、2a、3 | HSS は PSI ユーザーを担当する S-CSCF の名前を保持しないので、PSI についての LIR には DIAMETER_ERROR_USER_UNKNOWN を返す。IMS restoration を扱わず、Originating-Request の AVP を読まない。 | PSI への要求は DNS で AS に届き、このプロジェクトの I-CSCF は発信側の要求をルーティングしない。 |

### ほかの early dialog のオファーの扱い

ほかの early dialog のオファーは、信頼性のある暫定応答に入って AS に届きます。AS はそのオファーにアンサーを返さず、その応答に PRACK も送りません。その応答を送った UAS は、5xx で自分の early dialog を終えます (RFC 3262 3)。

### 停止した AS が Store に残す記録

停止を指示されたノードは、BYE を送らずに呼を終え、そのあとで呼の記録を削除しますが、削除の完了を待ちません。インスタンスが強制的に停止されたときや、削除より先にプロセスが終わったときは、呼の記録が有効期限の無いまま Store に残ります。

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

すべてのプロファイルのノードと UE を止め、イメージは残します。次の手順書をビルドし直さずに始められます。イメージも削除するときは、[システムを止める](capture.md#システムを止める)を見てください。
