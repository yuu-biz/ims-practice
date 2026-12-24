# SMS の流れを追う

[English](../en/sms.md)

> 送信側の UE に最初の 202 が戻った時点では、相手の UE に SMS が届いたかはまだ分かりません。SC が受け付けたことは submit report で、相手に配達したことは status report で分かります。

この手順書では UE 1 から UE 2 へ IMS でショートメッセージ (SMS) を 1 通送り、キャプチャに記録されたメッセージを順に読んでいきます。次のことが分かります。

- 利用者がショートメッセージを受けられることが IP-SM-GW に伝わる仕組み。
- S-CSCF がショートメッセージを IP-SM-GW に渡す方法。
- メッセージがもう一方の UE に届くまでの流れ。
- 送信側と受信側が、送信と配達の結果を知る方法。

最後に、MESSAGE のボディを 1 オクテットずつ読みます。

この手順書は次の版に沿っています。TS 24.341 V19.0.0 と TS 23.204 V19.1.0 (SMS over IP)、TS 24.011 V20.0.0 (中継層)、TS 23.040 V20.0.0 (転送層)、TS 23.038 V20.0.0 (文字の符号化)、TS 24.229 V20.1.0、TS 29.228 V20.0.0 (フィルタ条件)、TS 29.328 V20.0.0 と TS 29.329 V19.1.0 (Sh)、TS 29.338 V19.3.0 (S6c)、TS 29.002 V19.1.0 (MAP) と TS 29.272 V19.6.0 (S6a) です。最後の 2 つのうち、TS 29.002 は、このプロジェクトの Ready-For-SM が代わりをする MAP のオペレーションを、TS 29.272 は、Ready-For-SM に流用している AVP を定めています。以下の条項番号はこれらの版のものです。

## 始める前に

- [UE が IMS に登録する流れを追う](registration.md) と [音声通話の流れを追う](call.md) を読んでおくこと。ショートメッセージはそこで説明した登録、Path と Service-Route、I-CSCF が利用者の S-CSCF を見つける仕組みを前提にしています。
- 略語の説明は [用語集](../../glossary.md) にあります。

## SMS over IP の位置づけ

ショートメッセージを端末へ運ぶ方法はいくつかあります。この手順書で扱う IMS では、SIP の MESSAGE のボディに入れて運びます (TS 24.341)。端末とコア網の間の信号である NAS で運ぶ方法もあり、SMS over SGs では MSC を、SMS in MME では MME 自身を、5GS では SMSF を通ります。端末とこれらの各ノードの間の手順は TS 24.011 にあります。この実装は、IMS で運ぶ方法だけを扱います。どの方法でも、中のショートメッセージは同じ 2 つの層でできています。TS 24.011 の中継層 (RP) と、TS 23.040 の転送層 (TP) です。IMS では、この 2 つの層を運ぶ下位のプロトコルが SIP に置き換わります。

## 登場するノード

| ノード | アドレス | SMS での役割 |
| --- | --- | --- |
| UE 1 | 172.28.0.100 | 送信者。`+1-202-555-0101`。TS 24.341 では SM-over-IP sender と呼ぶ。 |
| UE 2 | 172.28.0.101 | 受信者。`+1-202-555-0102`。SM-over-IP receiver である。 |
| P-CSCF | 172.28.0.40 | 通話と同じように、UE とその S-CSCF の間で MESSAGE を中継する。 |
| S-CSCF | 172.28.0.30 | 両方の UE を担当する。初期フィルタ条件 (iFC) に従って、登録とショートメッセージを IP-SM-GW へ送る。 |
| I-CSCF | 172.28.0.20 | IP-SM-GW が送る MESSAGE を受け取る、ホーム網の入口。利用者を担当する S-CSCF を HSS に問い合わせる (LIR)。 |
| IP-SM-GW | 172.28.0.70 | SMS over IP のアプリケーションサーバー (AS) (TS 24.341 5.3.3)。MESSAGE からショートメッセージを取り出して SC に渡し、SC から受け取ったショートメッセージを MESSAGE に入れて UE に送る。担当する利用者についての SC の問い合わせには、HSS に代わって応答する。 |
| SC | 172.28.0.71 | サービスセンタ。ショートメッセージを受け取り、蓄積して配達する。配達できないときは、有効期間が切れるまで保持する (TS 23.040 6.1)。IP-SM-GW は UE が送ったショートメッセージを SGd で SC に渡し、SC は UE 宛てのショートメッセージを同じ経路で IP-SM-GW に渡す。 |
| HSS | 172.28.0.10 | iFC を持つ (Cx)。ほかの AS と同じく、IP-SM-GW の問い合わせには Sh で応答する。利用者がショートメッセージを再び受け取れるようになったという IP-SM-GW の通知は、S6c で受ける。続きは[HSS が SC に応答すること](#hss-が-sc-に応答すること)。 |
| DNS | 172.28.0.2 | iFC に書いた AS の名前 `ipsmgw.ims.mnc001.mcc001.3gppnetwork.org` のアドレスを返す。 |

番号がほかに 2 つあります。SC のアドレス `+12025550100` は、各 UE がショートメッセージに自分の SC として書く番号で、UE シミュレータでは `-sc` で指定します。IP-SM-GW は `+12025550199` という番号を持ち、担当する利用者ごとにこの番号を HSS に登録します。番号はすべて、北米番号計画が架空の用途に取ってある 555-0100 から 555-0199 の範囲のものです。

### HSS が SC に応答すること

SC には S6c で応答します。HSS は、利用者宛てのショートメッセージを保持しているサービスセンタを記録し、その利用者が再び受け取れるようになると、そのサービスセンタに通知します。宛先をどのノードが担当しているかという問い合わせは、宛先の利用者について登録された IP-SM-GW に転送し、IP-SM-GW が応答します。

### AS が必要な理由と SC の役割

CSCF は SIP を中継するだけです。ショートメッセージを運ぶには、SIP と SMS の網のプロトコルの両方に対応したノードが必要です。SMS の網では、SC が各メッセージを蓄積して転送します (TS 23.040)。このノードが IP-SM-GW です。UE が送ったショートメッセージは SMS-IWMSC を通して SC に渡し、UE 宛てのショートメッセージは SMS-GMSC を通して受け取ります。その区間のプロトコルは MAP か Diameter です (TS 23.204 5.2.4)。ここでは Diameter で、TS 29.338 の SGd を使います。TS 23.040 4.1 は、SMS-SC、SMS-IWMSC、SMS-GMSC を 1 つのノードにまとめてよいとしており、`sc` のノードはこの 3 つを兼ねています。

IP-SM-GW は `internal/ipsmgw/servicecentre.go` の `ServiceCentre` インタフェースを通して SC を呼びます。この網での実装は SGd のクライアントです。Diameter のピアにサービスセンタを書いていない IP-SM-GW では、代わりに `internal/sc` のスタブが入ります。スタブはショートメッセージを保持しません。すぐに配達を試み、配達できなければ破棄します。このプロジェクトの構成はどれもスタブを使いません。使うのは、IMS を 1 つのプロセスの中で動かす試験です。ほかの網の利用者へのショートメッセージは、この SC から、両方の網の Diameter Edge Agent を通って、その網の HSS と IP-SM-GW に届きます ([網をまたぐショートメッセージ](interconnect.md#網をまたぐショートメッセージ))。

IP-SM-GW は Sh (TS 29.328、TS 29.329) で HSS とやり取りします。どの IP-SM-GW が利用者を担当するかを Profile-Update-Request (PUR) で書き込み、利用者の IMSI を User-Data-Request (UDR) で読みます。いつ書き込むかを判断するために、IP-SM-GW は P-CSCF と同じように、利用者ごとに登録の状態を購読します。S6c では、HSS が転送してくる受信者についての問い合わせに応答し、配達のたびに結果を HSS に報告し、利用者がショートメッセージを再び受け取れるようになったことを Ready-For-SM で HSS に伝えます。このコマンドはこのプロジェクトが独自に決めたものです。実際の網はこの通知を MAP で運びますが、このプロジェクトは MAP を実装していません ([UE が受け取れないとき](#ue-が受け取れないとき-保持通知再送))。

SC は S6c (TS 29.338 5) で HSS とやり取りします。宛先をどのノードが担当しているかを Send-Routing-Info-for-SM (SRR) で問い合わせます。HSS はこの問い合わせを宛先の IP-SM-GW に転送します。配達できなかったときは Report-SM-Delivery-Status (RDR) で伝えます。HSS はこの報告に応答しますが、中身は無視します (TS 23.204 6.5 の手順 8)。配達の結果は IP-SM-GW が自分の RDR で報告し、HSS はその報告に従って、SC のアドレスを利用者の message waiting data (MWD) に追加したり、削除したりします。利用者が再びショートメッセージを受け取れるようになったことは、Alert-Service-Centre (ALR) で SC に通知されます。SGd では、IP-SM-GW からショートメッセージを MO-Forward-Short-Message (OFR) で受け取り、UE 宛てのショートメッセージを MT-Forward-Short-Message (TFR) で届けます。

## S-CSCF が IP-SM-GW を選ぶ仕組み

### フィルタ条件

S-CSCF には、SMS に固有の処理がありません。どの要求をどの AS へ送るかは、登録のときに SAA と一緒に届くユーザープロファイルで HSS が伝えます。この規則が初期フィルタ条件 (iFC) です (TS 29.228 B.2.2、スキーマは Annex E)。iFC に名前を付けてまとめたものがサービスプロファイルで、加入ごとに、そのどれか 1 つを適用します。HSS のスタブでは、どの加入にも `default` というプロファイルを適用します。中身は `deploy/compose/hss.yaml` にあり、そのうち SMS over IP に関わるのは次の 2 つの条件です。

```yaml
default_service_profile: default
service_profiles:
  default:
    - priority: 0
      feature: sms
      trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: REGISTER}]}
      application_server: {server_name: sip:ipsmgw.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_CONTINUED, service_info: "{msisdn}"}
    - priority: 1
      feature: sms
      trigger_point:
        condition_type_cnf: true
        spt:
          - {group: [0], method: MESSAGE}
          - {group: [1], sip_header: {header: ^Content-Type$, content: '^[Aa][Pp][Pp][Ll][Ii][Cc][Aa][Tt][Ii][Oo][Nn]/[Vv][Nn][Dd]\.3[Gg][Pp][Pp]\.[Ss][Mm][Ss]([[:space:]]*;.*)?$'}}
          - {group: [2], session_case: ORIGINATING_REGISTERED}
      application_server: {server_name: sip:ipsmgw.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_TERMINATED}
```

プロファイルの名前は運用者が付けるものです。Cx で送るのはプロファイルの中の iFC だけで、名前は S-CSCF に送りません。

`feature` も運用者が付けるもので、その条件で有効になる機能の名前です。プロファイルの機能の一覧は、この名前を重複なく集めたものです。HSS のノードの保守用の API が、プロファイルの名前と一緒にこの一覧を返すので、運用者はどのプロファイルが SMS over IP を有効にするかを、条件を 1 つずつ読まなくても分かります。Annex E にもこれに対応する要素は無いので、プロファイルの名前と同じく HSS の中だけで使います。

どのプロファイルを S-CSCF に渡すかは、加入のデータから決めます。加入の `service_profile` にプロファイルの名前があれば、そのプロファイルを渡します。無ければ、`test_user` のフラグがある加入には `test_user_service_profile`、ほかの加入には `default_service_profile` で指定したプロファイルを渡します。そのため、ある機能を 1 人だけに使わせるときは、その加入にプロファイルの名前を書きます。試験用の利用者だけに使わせるときは `test_user_service_profile` に、全員に使わせるときは `default_service_profile` に、その機能の iFC を持つプロファイルの名前を書きます。HSS は、要求が示す加入のデータから名前を読むだけなので、加入者が増えても、この処理の量は変わりません。

SAA では、これが User-Data の AVP に TS 29.228 Annex E のスキーマの XML で入ります。2 つ目の条件は次のとおりです。

```xml
<InitialFilterCriteria>
  <Priority>1</Priority>
  <TriggerPoint>
    <ConditionTypeCNF>true</ConditionTypeCNF>
    <SPT><ConditionNegated>false</ConditionNegated><Group>0</Group><Method>MESSAGE</Method></SPT>
    <SPT><ConditionNegated>false</ConditionNegated><Group>1</Group>
      <SIPHeader><Header>^Content-Type$</Header><Content>^[Aa][Pp][Pp][Ll][Ii][Cc][Aa][Tt][Ii][Oo][Nn]/[Vv][Nn][Dd]\.3[Gg][Pp][Pp]\.[Ss][Mm][Ss]([[:space:]]*;.*)?$</Content></SIPHeader></SPT>
    <SPT><ConditionNegated>false</ConditionNegated><Group>2</Group><SessionCase>0</SessionCase></SPT>
  </TriggerPoint>
  <ApplicationServer>
    <ServerName>sip:ipsmgw.ims.mnc001.mcc001.3gppnetwork.org:5060</ServerName>
    <DefaultHandling>1</DefaultHandling>
  </ApplicationServer>
</InitialFilterCriteria>
```

要素ごとの意味は次のとおりです。

| 要素 | ここでの値 | 意味 |
| --- | --- | --- |
| `Priority` | 0 と 1 | S-CSCF は値の小さい条件から順に調べる。 |
| `TriggerPoint` | | 条件の本体。トリガーポイントの無い条件は、すべての要求に一致する。 |
| `ConditionTypeCNF` | `true` | サービスポイントトリガー (SPT) を連言標準形で並べる。同じ `Group` の SPT は OR で結び、グループどうしは AND で結ぶ (TS 29.228 B.2.3)。 |
| `Method` の `SPT` | `REGISTER`、`MESSAGE` | SIP のメソッドを調べる。 |
| `SIPHeader` の `SPT` | `Content-Type` が `application/vnd.3gpp.sms` | ヘッダの名前と内容を正規表現で調べる。テキストのチャットなど、ほかのボディの MESSAGE は IP-SM-GW へ行かない。続きは[SIPHeader の SPT が名前と内容を照合する仕組み](#sipheader-の-spt-が名前と内容を照合する仕組み)。 |
| `SessionCase` の `SPT` | `0` (ORIGINATING_REGISTERED) | 登録済みの利用者が送る要求にだけ一致する。 |
| `ConditionNegated` | `false` | `true` にすると、その SPT の条件を否定する。このプロファイルの条件は、どちらも否定を使わない。 |
| `ApplicationServer` と `ServerName` | `sip:ipsmgw...:5060` | 要求を送る AS。S-CSCF はそのアドレスを DNS で引く。 |
| `DefaultHandling` | REGISTER は `0` (SESSION_CONTINUED)、MESSAGE は `1` (SESSION_TERMINATED) | AS が応答しないときの扱い。その AS を使わずに処理を続ける (SESSION_CONTINUED) か、処理を終わらせる (SESSION_TERMINATED)。どちらにするかは仕様で決まっておらず、運用者が選ぶ。登録は IP-SM-GW が応答しなくても完了できるが、利用者が送るショートメッセージを処理できるノードはほかに無いので、値を分けている。 |
| `ServiceInfo` | 利用者の MSISDN (`12025550101` など) | S-CSCF が第三者 REGISTER で AS にそのまま渡す文字列。HSS のスタブは `{msisdn}` を各利用者の MSISDN に置き換える。 |

つまり 1 つ目の条件は「REGISTER はすべて MSISDN を付けて IP-SM-GW へ送る」、2 つ目は「登録済みの利用者が SMS のボディで送る MESSAGE は IP-SM-GW へ送る」という意味です。

利用者に宛てた MESSAGE (着信側の SessionCase) の条件はありません。IP-SM-GW は自分で利用者に MESSAGE を送るので、それに一致する条件があると、送った MESSAGE がすべて IP-SM-GW に戻ってしまいます (TS 23.218 5.2.3 NOTE 5)。ほかの IMS 網からこの網の利用者に届くショートメッセージは、MESSAGE ではなく SGd で IP-SM-GW に届きます ([網をまたぐショートメッセージ](interconnect.md#網をまたぐショートメッセージ))。

#### SIPHeader の SPT が名前と内容を照合する仕組み

SIP のヘッダ名は大文字と小文字を区別しない (RFC 3261 7.3.1) ので、名前の照合でも区別せず、`content-type` も一致します。内容は書かれたとおりに照合します。メディアタイプにも大文字と小文字の区別はない (RFC 2045 5.1) ので、パターンでは各文字を両方の形で書きます。`;` のあとにパラメータがあっても一致します。

### 第三者 REGISTER

登録が成功すると、S-CSCF は、REGISTER に一致した条件の AS それぞれに、S-CSCF 自身を送信元とする REGISTER を送ります (TS 24.229 5.4.1.7)。この第三者 REGISTER では、Request-URI が AS、From と Contact が S-CSCF、To が利用者です。Expires は UE が 200 OK で受け取った値で、登録の解除では 0 です。条件に ServiceInfo があるので、ボディは `application/3gpp-ims+xml` になり、`<service-info>` にその文字列が入ります (TS 24.229 5.4.1.7A)。

```xml
<?xml version="1.0" encoding="UTF-8"?>
<ims-3gpp version="1"><service-info>12025550101</service-info></ims-3gpp>
```

AS が応答しないか、408 や 5xx を返したときは、条件の DefaultHandling に従います。SESSION_CONTINUED なら登録は維持され、SESSION_TERMINATED なら利用者の登録を解除します (TS 24.229 5.4.1.7)。

S-CSCF は、前の REGISTER に対する第三者 REGISTER の応答を待たずに、次の REGISTER へ応答します。そのため、古い要求への応答がまだ無いうちに、再登録の要求へ応答が返ることがあります。SESSION_TERMINATED で登録を解除するのは、失敗した第三者 REGISTER が、現在有効な登録に対するものだったときだけです。S-CSCF はバインディングの contact id と、そのバインディングを作った REGISTER の Call-ID と CSeq で、どの登録に対するものかを区別します。古い要求が失敗しても、再登録で更新された登録は有効なままです。

### オリジナルダイアログ識別子

MESSAGE が 2 つ目の条件に一致すると、S-CSCF はそれを Request-URI へは送りません。Route の先頭に、AS と、オリジナルダイアログ識別子 (ODI) を付けた自分の URI の 2 つを入れます (TS 24.229 5.4.3.2 の手順 5 a、5.4.3.4)。

```text
Route: <sip:ipsmgw.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
Route: <sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr;odi=W46DU74CLAQFEFRO3XYECCE5TS>
```

プロキシとして動く AS はこの Route に沿って要求を送り返します。S-CSCF は ODI を見て、最初からではなく次の条件から評価を続けます (5.4.3.2 の手順 3)。IP-SM-GW はプロキシではなく、UA として MESSAGE を終端するので (TS 24.229 5.7.2)、要求は戻ってきません。それでも S-CSCF が ODI を付けるのは、AS がプロキシとして動くか UA として動くかを、S-CSCF からは判別できないためです。ODI はランダムな値で、続きの評価に要る状態は S-CSCF の `Store` に一定の時間だけ保存します。同じ Store を使うほかの S-CSCF のノードも、戻ってきた要求の処理を引き継げます。

S-CSCF は P-Served-User (RFC 5502) も入れます。AS が担当する利用者を、session case と、その利用者が登録しているかどうかとあわせて示すヘッダです (TS 24.229 5.4.3.2 の手順 5 b)。

```text
P-Served-User: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;sescase=orig;regstate=reg
```

MMTel AS ([MMTel AS の付加サービス](mmtel.md)) のように発信者と着信者の両方を担当する AS は、このヘッダでどちらの利用者を担当するかを区別します (5.7.1.3A)。利用者の着信側のサービスへ送る要求では `sescase=term` になります。S-CSCF は要求を宛先や UE へ送る前に P-Served-User を取り除きます (5.4.3.2 の手順 14A、5.4.3.3 の手順 13A)。UE が入れた P-Served-User は S-CSCF に届きません。P-CSCF が信頼ドメイン (trust domain) の境界で取り除くためです (TS 24.229 4.4.9)。

IP-SM-GW が Timer F (32 秒) のあいだに MESSAGE に応答しないか、408 や 5xx を返したときは、条件の DefaultHandling に従います (TS 24.229 5.4.3.2)。SESSION_TERMINATED なので、S-CSCF は優先度の低い条件の評価に進まずに MESSAGE の処理を終わらせ、UE に失敗の応答を返します。プロキシは 503 をそのまま転送しないので、IP-SM-GW の 503 は 500 になって UE に届きます (RFC 3261 16.7 の手順 6)。SESSION_CONTINUED なら、S-CSCF は MESSAGE を Request-URI、つまり SC の tel URI へ送ることになります。この番号には ENUM のレコードが無いので、その番号への通話と同じように、S-CSCF は 404 を返します (TS 24.229 5.4.3.2 の手順 10)。そうなると、UE には、IP-SM-GW の障害ではなく、SC の番号が存在しないことを示す応答が返ってしまいます。

## ショートメッセージを送る

この節と[UE が受け取れないとき (保持、通知、再送)](#ue-が受け取れないとき-保持通知再送)の操作は、すべて `scripts/e2e-sms.sh` が行います。スクリプトは、この手順書で説明するメッセージがキャプチャにあるかを 1 つずつ確かめ、1 つでも無ければエラーで終わります。配達が失敗する状態は制御 API で作るので、スクリプトは `phones` プロファイルの `phone1` と `phone2` をその API で動かします。下の手順では、代わりに、コマンドごとに起動する UE シミュレータで通常の配達を確かめます。キャプチャは `captures/` に、そのフレームの一覧は `e2e-out/sms-ladder.txt` に残ります。以下の本文と番号はスクリプトと同じなので、スクリプトのキャプチャには、この手順書で説明するメッセージが入ります。違うのは UE のアドレスだけです。スクリプトのキャプチャでは、UE 1 は 172.28.0.110 の `phone1`、UE 2 は 172.28.0.111 の `phone2` です。ノードの表にある、コマンドごとに起動する UE シミュレータの 172.28.0.100 と 172.28.0.101 ではありません。手で実行するときは次のようにします。

1. 登録の手順書と同じように、システムを起動して Diameter の接続を待ちます。

   ```sh
   docker compose up -d --build
   ```

2. 1 つ目の端末で UE 2 を登録し、登録したままにします。UE シミュレータはどのコマンドでも、登録しているあいだはショートメッセージを受信できます。

   ```sh
   docker compose run --rm ue2 register \
     -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-2
   ```

3. 2 つ目の端末で、UE 1 からショートメッセージを送り、status report を要求します。フラグは番号と本文より前に書きます。

   ```sh
   docker compose run --rm ue sms -status-report +12025550102 "Hello UE-B, this is UE-A."
   ```

   UE 1 は登録し、メッセージを送り、`"state":"accepted"` を付けた `"msg":"submit report"` をログに出します。続いて status report を待ち、`"status":0` を付けた `"msg":"status report"` を出して、登録を解除します。UE 2 は `"from":"+12025550101"` と `"text":"Hello UE-B, this is UE-A."` を付けた `"msg":"sms received"` をログに出します。

4. UE 2 を Ctrl+C で止めます。UE 2 は登録を解除します。

本文は GSM 7 ビットのアルファベットなら 160 文字まで、日本語のように UCS2 が要るなら 70 文字まで書けます。スクリプトは UCS2 のショートメッセージを逆の向きに、UE 2 から UE 1 へ送ります。1 つ目の端末で `docker compose run --rm ue register` を実行し、2 つ目の端末で `docker compose run --rm ue2 sms -impi ... -impu ... -password test-password-2 +12025550101 "こんにちは、UE-A さん"` を実行します。これより長い本文はエラーになり、何も送信しません。

失敗の場合も試せます。どちらも、ほかの UE は要りません。

- **番号が無い**: `docker compose run --rm ue sms +12025550198 "Nobody has this number."`。この番号を持つ加入者はいません。submit report は RP-ERROR になり、`ue sms` は `the SC refused the short message: RP-Cause 1, TP-FCS 0xc3` で終わります。RP-Cause は中継層 (RP) の失敗の理由で、TP-FCS (TP-Failure-Cause) は中の転送層 (TP) の報告が運ぶ失敗の理由です (TS 23.040 9.2.3.22)。2 つの層は[ボディを読む](#ボディを読む)で説明します。
- **受信者が登録していない**: `docker compose run --rm ue sms +12025550103 "Are you there?"`。加入者 3 は存在しますが、登録しません。SC はメッセージを受け付けるので submit report は RP-ACK になり、そのあと SC がメッセージを保持します。加入者 3 について登録された IP-SM-GW が無いので、HSS は SC のアドレスを message waiting data に記録します。加入者 3 が登録すると、HSS の通知を受けて SC が配達します。

同じことはラボでもできます。[ラボの手順書](lab.md) の「UE シミュレータを操作する」を見てください。UE のカードからショートメッセージを送れ、各 UE が送信したショートメッセージと受信したショートメッセージが、それぞれ新しい順に 50 通まで一覧に表示されます。MESSAGE の詳細には、デコードしたショートメッセージが表示されます。

### 配達が失敗する状態に UE を置く

登録している利用者へのショートメッセージは、通常は配達されます。ここでは、UE にメモリの空きが無いために配達が失敗する場合と、UE がショートメッセージを一時的に受け付けないために失敗する場合を扱います。`ue serve` は、どちらの状態も HTTP の制御 API で作れます。この API は、[通話の手順書](call.md#http-で-ue-を操作する) の「HTTP で UE を操作する」で紹介しています。

| 要求 | UE の動き |
| --- | --- |
| `PUT /sms-memory` に `{"full": true}` | 着信したショートメッセージを保存するメモリの空きが無い状態になる。保存が必要なショートメッセージには、RP-Cause 22 (メモリの容量を超えた) と、転送層で失敗の理由を示す TP-FCS `0xd3` を入れた RP-ERROR を返し、内容を保存しない。status report は保存しないので、通常どおり受け付ける。最初に拒否したときから、UE は、メモリに空きができたら網へ通知する必要がある状態になる。 |
| `PUT /sms-memory` に `{"full": false}` | メモリに空きができた状態になる。未完了の通知 (RP-ACK をまだ受け取っていない通知) があれば、すぐに送る。保存できなかったショートメッセージを送ってきた IP-SM-GW へ、メモリに空きができたことを伝える中継層のメッセージ RP-SMMA を、MESSAGE で送る (TS 24.011 7.3.2)。IP-SM-GW のアドレスをまだ受け取っていないときは、SC の PSI へ送る (TS 24.341 5.3.2.5)。続きは[メモリに空きができたことの通知を HSS へ渡す](#メモリに空きができたことの通知を-hss-へ渡す)。 |
| `POST /sms-memory/notify` | 未完了の通知の有無にかかわらず、通知をもう 1 つ送る。RP-MR には新しい値を使う (TS 24.011 6.3.3.1.3)。応答の返らなかった通知を携帯電話が再送するときの動作にあたり、網がすでに応答した通知も、もう一度送れる。RP-MR は中継層のメッセージの参照番号で、応答の RP-ACK と RP-ERROR が同じ値を持つ。 |
| `PUT /sms-availability` に `{"available": false}` | ショートメッセージを受け付けない状態になる。ショートメッセージの入った MESSAGE には 480 (Temporarily Unavailable、RFC 3261 21.4.18) で応答し、delivery report を送らない。ここでは MESSAGE が UE 2 まで届き、UE 2 自身が 480 を返す。480 は受信者が今は要求を受けられないことを表し、有効な転送先が無いプロキシも返すので、480 だけでは UE に届いたとは言えない。続きは[UE が受け付けなかったことを IP-SM-GW が SC に伝える](#ue-が受け付けなかったことを-ip-sm-gw-が-sc-に伝える)。 |

どの要求も、そのあとの状態を返します。たとえば `{"available": true, "memory_full": false, "memory_capacity_exceeded_notification": true}` です。最後の項目は、携帯電話が (U)SIM に保存する、メモリの容量を超えたことを示すフラグです (TS 23.040 10.3)。UE は、メモリ不足でショートメッセージを拒否したときにこのフラグを立て、通知に RP-ACK が返ったときにクリアします。制御 API をポート 8091 に置いた UE なら、通話の手順書と同じ形で次のように送ります。

```sh
curl -X PUT -H 'Content-Type: application/json' localhost:8091/sms-memory -d '{"full": true}'
```

#### メモリに空きができたことの通知を HSS へ渡す

IP-SM-GW はこの通知を HSS へ渡します。HSS は利用者のメモリ不足のフラグをクリアし、その利用者宛てのショートメッセージを保持しているサービスセンタに通知します。IP-SM-GW が UE に RP-ACK を返すのはそのあとです (TS 23.204 6.6、TS 23.040 3.2.6 の 2f)。UE が RP-ACK を受け取ると通知は完了し、未完了の通知は無くなります。

#### UE が受け付けなかったことを IP-SM-GW が SC に伝える

IP-SM-GW はこの配達を、不在の加入者 (Absent Subscriber) として SC に伝えます (TS 24.341 5.3.3.4.2、TS 29.311 6.1.4.4.1)。登録していない加入者 3 への配達と同じ扱いになります。`{"available": true}` を送ると、UE はショートメッセージを再び受け付けます。

## キャプチャを開く

`captures/` の一番新しいファイルを Wireshark で開き、次の表示フィルタを使います。

```text
sip.CSeq.method in {"MESSAGE", "REGISTER"} || (sip && ip.addr == 172.28.0.70) || sip.CSeq.method in {"SUBSCRIBE", "NOTIFY"} || diameter.cmd.code in {302, 306, 307, 8388645, 8388646, 8388647, 8388648, 8388649, 16777214}
```

REGISTER (第三者 REGISTER を含む)、MESSAGE とその応答、reg イベントの SUBSCRIBE と NOTIFY、LIR、UDR、PUR とその応答、SGd と S6c の 5 つのコマンドとその応答、このプロジェクトの Ready-For-SM とその応答が表示されます。MESSAGE のボディは Wireshark がデコードします。Info の列の最後に `(RP) RP-DATA (MS to Network)` のような RP のメッセージが表示され、パケットの詳細には`GSM A-I/F RP` の木と、その中の `GSM SMS TPDU` の木があります。SUBSCRIBE と NOTIFY をメソッドで選ぶのは、IP-SM-GW の SUBSCRIBE (R3) のうち、I-CSCF から S-CSCF への区間とその 200 OK が IP-SM-GW のアドレスを送信元にも宛先にも含まないためです。そのため、P-CSCF と UE による reg イベントの購読も表示されます。IP-SM-GW の SUBSCRIBE は、From が IP-SM-GW の URI であることで区別できます。**Statistics > Flow Graph** で **Limit to display filter** を選ぶと、シーケンス図を描けます。

## IP-SM-GW に利用者の登録を伝える

この流れは [登録の手順書](registration.md) の手順 15 から 18 で詳しく説明しています。ここでは、ショートメッセージにとっての意味を説明します。

```text
 UE 2      P-CSCF     I-CSCF     S-CSCF    IP-SM-GW     HSS
  |          |          |          |          |          |
  |  REGISTER, 401, REGISTER,      |          |          |
  |  200 OK (R1)                   |          |          |
  |<==============================>|          |          |
  |          |          |          | REGISTER (R2)       |
  |          |          |          |--------->|          |
  |          |          |          |  200 OK  |          |
  |          |          |          |<---------|          |
  |          |          |  SUBSCRIBE (R3)     |          |
  |          |          |<--------------------|          |
  |          |          |  LIR, LIA           |          |
  |          |          |<------------------------------>|
  |          |          |--------->|          |          |
  |          |          |  200 OK  |          |          |
  |          |          |<---------|          |          |
  |          |          |-------------------->|          |
  |          |          |          | NOTIFY (R4)         |
  |          |          |          |--------->|          |
  |          |          |          |  200 OK  |          |
  |          |          |          |<---------|          |
  |          |          |          |          | UDR (R5) |
  |          |          |          |          |--------->|
  |          |          |          |          |  UDA     |
  |          |          |          |          |<---------|
  |          |          |          |          | PUR (R5) |
  |          |          |          |          |--------->|
  |          |          |          |          |  PUA     |
  |          |          |          |          |<---------|
```

### R1. UE が SMS over IP の機能タグを付けて登録する

登録は登録の手順書のとおりで、違いは 1 つだけです。REGISTER の Contact に機能タグ `+g.3gpp.smsip` が付いています (TS 24.341 5.3.2.2、RFC 3840)。この登録先が SMS over IP でショートメッセージを受信できることを示すタグで、GSMA の IR.92 はすべての VoLTE 端末にこのタグを付けることを義務付けています。S-CSCF は登録先のパラメータを保存し、NOTIFY の reginfo に載せ (R4)、あとでショートメッセージの送り先を選ぶときにも使います (下の手順 9)。

### R2. S-CSCF が第三者 REGISTER を送る

200 OK を返した直後に、S-CSCF は前に説明した第三者 REGISTER を IP-SM-GW へ送ります (TS 24.229 5.4.1.7、5.4.1.7A)。`<service-info>` には利用者の MSISDN が入っています。IP-SM-GW は現在の登録を Contact に入れた 200 OK を返します (TS 24.341 5.3.3.2、RFC 3261 10.3。TS 24.341 の表 B.3-2 の例も同じです)。MSISDN は R3 の購読と一緒に保存し、R5 の PUR で利用者を示すのに使います。200 OK は REGISTER が来た TCP の接続で返り、第三者 REGISTER は 1300 バイトより小さいので UDP で出ます。そのため、キャプチャでは第三者 REGISTER が 200 OK より先に見えることがあります。

IP-SM-GW のほかの応答と同じく、この 200 OK は要求の P-Charging-Vector の値をそのまま入れ、term-ioi を追加します (TS 24.229 5.7.2)。

### R3. IP-SM-GW が reg イベントを購読する (SUBSCRIBE)

UE が `+g.3gpp.smsip` を登録したかどうかは、第三者 REGISTER からは分かりません。そこで IP-SM-GW は利用者の reg イベントパッケージを購読します (TS 24.341 5.3.3.2、TS 24.229 5.7.1.1)。Event は `reg` です。Expires は 3761 で、登録の 3600 秒に、RFC 3680 4.4 が 2 つの既定値の間に置いた 161 秒を足した値です。P-Asserted-Identity には自分の URI を入れます。S-CSCF は、購読してきた AS が利用者の iFC に含まれているので、購読を受け付けます (TS 24.229 5.4.2.1.1)。IP-SM-GW は要求の起点になる AS なので、SUBSCRIBE に新しい icid-value と orig-ioi を入れた P-Charging-Vector を付けます (TS 24.229 5.7.3)。

IP-SM-GW のほかの要求と同じく、SUBSCRIBE はホーム網の入口の I-CSCF へ送り、I-CSCF が LIR で S-CSCF を探します (下の手順 6 を参照)。購読の状態は IP-SM-GW の `Store` に保存するので、NOTIFY は IP-SM-GW のどのノードが受信しても処理できます。

### R4. S-CSCF が登録の状態を通知する (NOTIFY)

S-CSCF はすぐに、IP-SM-GW へ直接 NOTIFY を送ります。SUBSCRIBE への 200 OK は I-CSCF を通って戻るので、キャプチャでは NOTIFY がその前にも後にも来ることがあります。購読のダイアログを作るのは、200 OK ではなく NOTIFY です (RFC 6665 4.4.1)。reginfo には利用者の登録先が並び、登録先の機能タグは `<unknown-param>` の要素で示されます (TS 24.229 5.4.2.1.2)。

```xml
<registration aor="sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org" id="reg1" state="active">
  <contact id="LJDTDE6YNM" state="active" event="registered" expires="3600" ...>
    <uri>sip:ab6af11f-a43e-860e-9064-207615ae1f12@172.28.0.101:5060</uri>
    <unknown-param name="+g.3gpp.smsip"></unknown-param>
  </contact>
</registration>
```

IP-SM-GW は 200 OK を返し、`+g.3gpp.smsip` を持つ active の登録先が利用者にあるかを調べます (TS 24.341 5.3.3.2)。

### R5. IP-SM-GW が HSS に自分を登録する (UDR、UDA、PUR、PUA)

そのような登録先があるので、IP-SM-GW は、この利用者へのショートメッセージは自分が配達することを HSS に登録します。

まず、Data-Reference に 32 (IMSI、TS 29.328 7.6.24) を指定した UDR (コマンド 306) で利用者の IMSI を読み、購読と一緒に保存します。IP-SM-GW は、この IMSI をキーにして利用者を検索します。着信のとき、IP-SM-GW は SC の経路の問い合わせに応答して MT Correlation ID を払い出し、ID と IMSI の対応を保存先に書き込みます。続く TFR は受信者をその ID で示すので、IP-SM-GW は ID から IMSI を求めて利用者を見つけます。TFR の User-Name が、IP-SM-GW の払い出した ID でなければ、その値を IMSI として扱います。IP-SM-GW は、IMSI を読み、利用者がショートメッセージを受け取れるという状態と一緒に保存してから、HSS に登録の PUR を送ります。HSS は、この登録があって初めてこの IP-SM-GW をサービスセンタに回答でき、登録を受けるとすぐに、配達を待っているサービスセンタに通知します。そのため、IP-SM-GW が登録の応答を受け取る前に、ショートメッセージが届くことがあります。登録が失敗したら、受け取れるという状態を取り消し、次の NOTIFY でもう一度登録します。

続いて PUR で登録します。TS 24.341 5.3.3.2 と TS 23.204 6.1 では MAP の更新 (TS 29.002) で行いますが、このプロジェクトでは代わりに Sh の更新を使います (TS 29.328 6.1.2)。PUR (コマンド 307) は利用者を R2 の MSISDN で示し、Data-Reference に 24 (SMSRegistrationInfo、TS 29.328 7.6.16) を使い、Sh-Data の `<IP-SM-GW-Number>` に IP-SM-GW の番号 `12025550199` を入れます。番号のあとには、スキーマの定める位置 (3 重の `<Extension>` の中) に、この IP-SM-GW が S6c に対応していることを示す `<IP-SM-GW-S6cSupportIndication>1</IP-SM-GW-S6cSupportIndication>` を入れます。これにより HSS は、番号だけでなく Diameter の名前も保存し、この利用者を担当するノードとして SMS-GMSC に回答できます (TS 29.328 6.1.2.1)。HSS は DIAMETER_SUCCESS (2001) の PUA で応答します。

IP-SM-GW が PUR を送るのは、そのような登録先があるかどうかが NOTIFY で変わったときだけです。`+g.3gpp.smsip` を付けずに登録した UE には PUR が送られないので、HSS にはその利用者の IP-SM-GW が登録されません。

### 再登録と登録の解除

再登録のたびに、第三者 REGISTER がまた届きます。IP-SM-GW はそのたびに、購読のダイアログの中で S-CSCF へ直接 SUBSCRIBE を送って購読を更新するので、更新のためのタイマーは必要ありません。状態が変わらない NOTIFY では PUR を送りません。再登録は、UE に到達できることも示します。前に UE に到達できず、ショートメッセージの配達が失敗していたときは、IP-SM-GW はこれをきっかけに HSS へ通知します。[UE 2 が再登録だけをするとき](#ue-2-が再登録だけをするとき)を見てください。

S-CSCF が受け付けた SUBSCRIBE には、最初の SUBSCRIBE でも更新の SUBSCRIBE でも、Timer N が切れる前に NOTIFY が続かなければなりません。Timer N は 64*T1、つまり 32 秒です (RFC 6665 4.1.2.4)。NOTIFY は IP-SM-GW のどのインスタンスに届いてもよく、届いたインスタンスが、NOTIFY を受信したことを保存先に書き込みます。SUBSCRIBE を送ったインスタンスは、Timer N が切れたときに保存先を見ます。NOTIFY が来ていなければ、購読は失敗したことになります。更新のあとなら、購読は終了したものとして扱います (RFC 6665 4.1.2.2)。IP-SM-GW はその購読の状態を削除します。その利用者のために HSS に自分を登録していたなら、`<IP-SM-GW-Number>` を空にした PUR で取り消します。次の第三者 REGISTER で、改めて購読します。

UE が登録を解除すると、S-CSCF は Subscription-State が `terminated;reason=noresource` の NOTIFY で購読を終わらせます (TS 24.229 5.4.2.1.2)。IP-SM-GW は 200 OK を返し、`<IP-SM-GW-Number>` を空にした PUR を送ります。利用者を示すのは、ここでも MSISDN です。これで HSS から IP-SM-GW の登録が消えます。S-CSCF は Expires が 0 でボディの無い第三者 REGISTER も送り、IP-SM-GW はこれに 200 OK を返すだけで、ほかの処理はしません。スクリプトのキャプチャでは、NOTIFY がこの REGISTER より先に来ています。

## 送信と配達 (Hello UE-B, this is UE-A.)

```text
 UE 1      P-CSCF    S-CSCF    I-CSCF    IP-SM-GW  SC        HSS       UE 2
  |-------->|         |         |         |         |         |         |  MESSAGE (1)
  |         |-------->|         |         |         |         |         |  (2)
  |         |         |------------------>|         |         |         |  (3)
  |         |         |<------------------|         |         |         |  202 (4)
  |         |<--------|         |         |         |         |         |
  |<--------|         |         |         |         |         |         |
  |         |         |         |         |-------->|         |         |  OFR (5)
  |         |         |         |         |         |-------->|         |  SRR (5)
  |         |         |         |         |<------------------|         |  HSS が転送した SRR
  |         |         |         |         |------------------>|         |  SRA。MT Correlation ID を含む
  |         |         |         |         |         |<--------|         |  SRA
  |         |         |         |         |<--------|         |         |  OFA
  |         |         |         |<--------|         |         |         |  MESSAGE submit report (6)
  |         |         |         |---------------------------->|         |  LIR
  |         |         |         |<----------------------------|         |  LIA
  |         |         |<--------|         |         |         |         |
  |         |<--------|         |         |         |         |         |
  |<--------|         |         |         |         |         |         |
  |-------->|         |         |         |         |         |         |  200 (7)
  |         |-------->|         |         |         |         |         |
  |         |         |-------->|         |         |         |         |
  |         |         |         |-------->|         |         |         |
  |         |         |         |         |         |-------->|         |  SRR (8)
  |         |         |         |         |<------------------|         |  HSS が転送した SRR
  |         |         |         |         |------------------>|         |  SRA。MT Correlation ID を含む
  |         |         |         |         |         |<--------|         |  SRA
  |         |         |         |         |<--------|         |         |  TFR (8)
  |         |         |         |<--------|         |         |         |  MESSAGE SMS-DELIVER (8)
  |         |         |         |---------------------------->|         |  LIR
  |         |         |         |<----------------------------|         |  LIA
  |         |         |<--------|         |         |         |         |  (9)
  |         |<--------|         |         |         |         |         |
  |         |---------------------------------------------------------->|
  |         |<----------------------------------------------------------|  200 (10)
  |         |-------->|         |         |         |         |         |
  |         |         |-------->|         |         |         |         |
  |         |         |         |-------->|         |         |         |
  |         |<----------------------------------------------------------|  MESSAGE delivery report (11)
  |         |-------->|         |         |         |         |         |  (12)
  |         |         |------------------>|         |         |         |
  |         |         |<------------------|         |         |         |  202
  |         |         |         |         |-------->|         |         |  TFA (12)
  |         |<--------|         |         |         |         |         |
  |         |---------------------------------------------------------->|
  |         |         |         |         |------------------>|         |  RDR。配達の成功 (12)
  |         |         |         |         |<------------------|         |  RDA
```

I-CSCF は Record-Route を付けず、MESSAGE はダイアログを作らないので、どの MESSAGE も 1 ホップずつ中継され、応答は同じ経路を戻ります。IP-SM-GW が送る MESSAGE は新しい要求で、それぞれが別の Call-ID を持ちます。ラボのシーケンス図は 1 つの Call-ID ずつ描きます。

シーケンス図は順に並べて描いていますが、並行して進む信号もあります。IP-SM-GW は 202 を送るとすぐに SC へメッセージを渡すので、キャプチャでは手順 5 の OFR が 202 より先に来ることがあります。HSS が IP-SM-GW に転送する SRR の Session-Id は、SC の SRR と同じです。そのため、その SRA と SC に返る SRA は同じ Session-Id を持ちます。どちらの SRA かは、アドレスで区別します。SC がメッセージを受け付けると、submit report (手順 6) と配達 (手順 8) は並行して送られ、それぞれの LIR と応答は前後して現れます。

UE 1 の `ue sms` は送る直前に登録するので、キャプチャには UE 1 についても前の節の流れが記録されます。その流れは手順 1 の MESSAGE を送るときにまだ続いていることがあります。

### 1. UE 1 がショートメッセージを送る

TS 24.341 5.3.1.2 の手順です。次の点を見てください。

- **Request-URI と To.** `tel:+12025550100` で、SC の公開サービス識別子 (PSI) です。UE はショートメッセージを受信者に直接送らず、自分の SC へ送ります。NAS でショートメッセージを送る端末と同じです。
- **From.** UE 1 のパブリックユーザ識別子です。
- **Content-Type: application/vnd.3gpp.sms** と 47 オクテットのボディ。ボディは RP-DATA で、受信者の番号と本文を持つ SMS-SUBMIT が入っています。下の「ボディを読む」で分解します。
- **Route.** INVITE と同じで、P-CSCF と、UE 1 の Service-Route です。

UE 1 は Call-ID を記録しておきます。submit report の In-Reply-To にこの Call-ID が入るためです。

### 2. P-CSCF が転送する

ダイアログの外の MESSAGE は単独のトランザクションです (TS 24.229 5.2.6.3.7)。INVITE と同じように、P-CSCF は自分の Route を取り除き、P-Asserted-Identity を入れて (同じ条項の手順 4)、Service-Route に沿って MESSAGE を送ります。INVITE と違い、あとにダイアログが続かないので Record-Route は付けず、メディア中継ノードも使いません。

### 3. S-CSCF が IP-SM-GW に送る

一番上の Route に `orig` があるので、S-CSCF は発信側の処理をします。UE 1 の tel URI を 2 つ目の P-Asserted-Identity として加えます (TS 24.229 5.4.3.2 の手順 9 a)。IP-SM-GW が送信者を SC に伝えるには、SIP URI ではなく番号が必要なためです (TS 24.341 5.3.1.2 NOTE 2)。2 つ目の条件に一致するので (TS 24.229 5.4.3.2 の手順 5)、S-CSCF は前に示したとおり IP-SM-GW と ODI 付きの自分の URI を Route の先頭に入れ、UE 1 の SIP URI と `sescase=orig`、`regstate=reg` を書いた P-Served-User を加えて、MESSAGE を IP-SM-GW へ送ります。

### 4. IP-SM-GW が受け付ける (202)

IP-SM-GW は **202 Accepted** を返します (TS 24.341 5.3.3.4.1)。要求の P-Charging-Vector の値をそのまま入れ、term-ioi を追加します (TS 24.229 5.7.2)。MESSAGE を中継する UA は、まだ配達していないので 200 ではなく 202 を返します (RFC 3428 7)。SC がメッセージを受け付けたかどうかは、手順 6 の submit report で UE 1 に伝わります。受信側の UE 2 が delivery report を返すのは手順 11 です。

続いて IP-SM-GW は RP-DATA を検証します。デコードできること、RP-DA が SC の番号であること、P-Asserted-Identity に tel URI があることです。どれかが満たされないと、submit report は RP-ERROR になります (「失敗するとき」を参照)。

### 5. IP-SM-GW が SC にショートメッセージを渡す (OFR、SRR、OFA)

IP-SM-GW は SMS-SUBMIT を **MO-Forward-Short-Message** (OFR、SGd のコマンド 8388645) で SC に送ります。TS 23.204 6.3 の手順 6 と TS 29.338 6.2.1 の手順です。見どころは次のとおりです。

- **SC-Address.** `12025550100` で、UE が RP-DA に書いた番号です。SMS-IWMSC は、この番号の SC を知っているかを確かめます (TS 29.338 6.2.1.3)。
- **User-Identifier.** 送信者の MSISDN `12025550101` が入ります。これが SMS-DELIVER の TP-OA になります。
- **`SM-RP-UI`.** UE 1 が書いた SMS-SUBMIT が、変更されずに入ります。
- **Destination-Realm.** `ims.mnc001.mcc001.3gppnetwork.org` です。Destination-Host は入れません。SC のどのインスタンスが応答しても構わないからです (TS 29.338 6.3.1.1)。

SC はメッセージを受け付ける前に、その番号を持つ利用者がいるかを HSS に問い合わせます。MSISDN `12025550102` を入れた **Send-Routing-Info-for-SM** (SRR、S6c のコマンド 8388647) で、TS 23.040 8.2.2 が SMS-IWMSC に認めている問い合わせです。HSS はこの SRR に自分では応答しません。UE 2 には手順 R5 で IP-SM-GW が登録されているので、HSS は Diameter のプロキシとして、SRR をその IP-SM-GW に転送します (TS 29.338 5.3.1.1.3、TS 23.204 6.4 の手順 3a)。IP-SM-GW が HSS に代わって応答します。それぞれのメッセージの AVP は手順 8 で説明します。SC に返る SRA では、Serving-Node が UE 2 を担当する IP-SM-GW を示し、User-Name には UE 2 の IMSI の代わりに MT Correlation ID が入ります。どの加入者にも割り当てていない番号には HSS 自身が DIAMETER_ERROR_USER_UNKNOWN を返すので、送信者は status report を待たずに、submit report で失敗したことが分かります (「失敗するとき」を参照)。

SC はショートメッセージを受け付け、自分のタイムスタンプ (TP-SCTS) を付け、Result-Code 2001 (DIAMETER_SUCCESS) と `SM-RP-UI` の SMS-SUBMIT-REPORT を入れた OFA を返します。ここから先は、SC がショートメッセージの配達に責任を持ちます。SC は、配達できるか有効期間が切れるまで、ショートメッセージを保持します (TS 23.040 6.1)。

OFR に時間内に応答が来なければ、IP-SM-GW は同じ OFR を再送します。再送した OFR は、SC のほかのインスタンスに届くことがあります。再送した OFR の Origin-Host と End-to-End Identifier は、最初の OFR と同じです。再送と新しい要求は、この 2 つの値の組で区別します (RFC 6733 3)。再送した OFR ではヘッダの T フラグも立っていますが、このフラグは、再送の可能性があることを示すだけです。最初の OFR が再送よりあとに届くこともあるので、SC はフラグの有無にかかわらず、すべての OFR を調べます (RFC 6733 Appendix C。重複検出の一般的な説明です)。OFR を最初に受けたインスタンスは、受けたことの記録と、あとでその応答を、SC のすべてのインスタンスが共有する保存先に 4 分間保存します。4 分にしているのは、送信元が End-to-End Identifier を少なくともその間はほかの要求に使わないためです。再送された OFR を受けたインスタンスは、その記録を見つけて同じ OFA を返すので、SC が保持するショートメッセージは 1 つだけです。最初のインスタンスがまだ応答していなければ、その応答を待ちます。ただし、待つのは IP-SM-GW が応答を待つ時間までです。最初のインスタンスが応答する前に止まっていれば、再送された OFR は SC congestion で拒否します。このとき、SC がそのショートメッセージをすでに保持していることもあります (「このプロジェクトで簡略化していること」を参照)。

### 6. submit report が UE 1 へ戻る

SC がメッセージを受け付けたので、IP-SM-GW は submit report を入れた新しい MESSAGE を UE 1 へ送ります (TS 24.341 5.3.3.4.3)。

- **Request-URI.** UE 1 の SIP URI です。手順 1 の MESSAGE の 1 つ目の P-Asserted-Identity から取ります。
- **P-Asserted-Identity.** IP-SM-GW の SIP URI です。
- **Accept-Contact: \*;+g.3gpp.smsip;require;explicit** と **Request-Disposition: fork**。機能タグを登録した登録先だけが受け取れます (手順 9 を参照)。
- **In-Reply-To.** 手順 1 の Call-ID です。UE 1 はこの値で、どのショートメッセージに対する報告かを判断します (TS 24.341 5.3.1.2)。
- **P-Charging-Vector.** 新しい icid-value と orig-ioi が入ります。IP-SM-GW は発信側の UA として動く AS なので、自分が起点になる MESSAGE には毎回これを入れます (TS 24.229 5.7.3)。
- **ボディ.** RP-DATA と同じ RP-MR を持つ RP-ACK で、中に SC のタイムスタンプ (TP-SCTS) を持つ SMS-SUBMIT-REPORT が入っています。

IP-SM-GW は S-CSCF の Route を使いません。利用者に要求を送る AS は、その利用者の S-CSCF か利用者の網の入口を Route に入れるので (TS 24.229 5.7.3)、IP-SM-GW は自分が送る要求に `Route: <sip:ims.mnc001.mcc001.3gppnetwork.org;lr>` を付けてホーム網の入口へ送ります。ホームドメインの名前は DNS で I-CSCF に解決され、I-CSCF はこの Route を自分のものとして取り除きます (5.3.2.1)。I-CSCF は通話と同じように LIR で HSS に問い合わせ、UE 1 の S-CSCF へ MESSAGE を転送します。S-CSCF はこれを着信側の要求として扱い、UE 1 の Path に沿って送ります。

### 7. UE 1 が 200 を返す

UE 1 は、In-Reply-To の値と一致する Call-ID で送ったショートメッセージを探し、**200** を返し (TS 24.341 5.3.1.2)、そのショートメッセージを SC が受け付けたものとして記録します。

submit report は独立した要求で、手順 1 の MESSAGE とその 202 のトランザクションには含まれません (RFC 3428 2)。そのため、手順 4 の 202 より先に UE 1 に届くことがあります。UE 1 は送った時点から Call-ID を記録しているので、先に届いた submit report も同じように処理できます。

RP-ACK は RP-DATA への応答で、これが届いた時点で UE の中継層は Wait for RP-ACK の状態を抜けています (TS 24.011 6.3.1)。そのあとで手順 1 の MESSAGE がどうなっても、結果は変わりません。202 が遅れて届いても、届かなくても、2xx 以外の最終応答が届いても、ショートメッセージは受け付けられたものとして扱います。

制御 API の `POST /sms` は、MESSAGE のトランザクションが終わった時点で、`GET /sms` が示すとおりのショートメッセージを返します。そのため、応答がすでに `"state": "accepted"` のことがあります。submit report のあとで MESSAGE が失敗したときも、その状態を 200 で返します。UE はその失敗を `"msg":"sms MESSAGE got no 2xx after its submit report"` としてログに出します。先に届いたのが RP-ERROR のときも、同じようにその結果を維持し、`"state": "failed"` になります。`POST /sms` が失敗するのは、submit report が届く前に MESSAGE が失敗したときだけです。このとき、UE はそのショートメッセージの記録を残しません。

`internal/ue/sms_test.go` の `TestASubmitReportBeforeTheResponseToTheSubmission` と `TestPhoneAnswersWithTheSubmitReportThatCameFirst` が、これらの順序で届く場合を確かめています。

### 8. SC がメッセージを転送し、IP-SM-GW が配達する (TFR と SMS-DELIVER)

SC は SMS-SUBMIT から SMS-DELIVER を作ります。送信者の番号を TP-OA に、メッセージを受け付けた時刻を TP-SCTS に入れ、本文は変えません。UE 1 が status report を要求したので、TP-SRI を立てます。

次に、SC はもう一度 HSS に問い合わせます。これは SMS-GMSC としての SRR です (TS 23.040 8.1.1)。1 つ目の SRR は SMS-IWMSC がメッセージを受け付けるときのもので、2 つ目は SMS-GMSC が配達するときのものです。2 つの SRR のあいだに、利用者を担当するノードが変わったり、利用者に到達できなくなったりすることがあるため、もう一度問い合わせます。HSS は、手順 5 と同じく、この SRR を UE 2 の IP-SM-GW に転送します。HSS が転送する SRR では、次の点を見てください。

- **Origin-Host.** SC の名前のまま変わりません。End-to-End Identifier も SC の SRR と同じです。プロキシは受け取った要求を転送し、新しい要求は作りません (RFC 6733 6.1.9)。
- **Route-Record.** SC の名前です。HSS は、SRR を送ってきたピアの名前をここに入れます (RFC 6733 6.1.9、6.7.1)。ここに自分の名前を見つけた HSS はループと判断し、DIAMETER_LOOP_DETECTED を返します (RFC 6733 6.1.3)。
- **Destination-Host.** IP-SM-GW の Diameter の名前です。HSS は登録のときに保存しています (TS 29.338 5.3.1.1.3)。

HSS は、IP-SM-GW が HSS に対して開いた接続で SRR を送ります。登録した IP-SM-GW がその HSS のインスタンスに接続していないか、DIAMETER_TOO_BUSY で応答したときは、接続している同じ realm のほかの IP-SM-GW に転送します。転送先になるのは、CER で Sh と S6c の両方に対応すると示したピアです。別のインスタンスに転送してよいのは、転送する要求の宛先は HSS が決めるもので、IP-SM-GW のインスタンスは利用者の状態を 1 つの保存先で共有していて、どのインスタンスでも応答できるためです。どれも応答できなければ、HSS は DIAMETER_UNABLE_TO_DELIVER を返します。IP-SM-GW が送った SRR には HSS 自身が応答し、転送しません (TS 23.204 6.4 の NOTE 1)。

IP-SM-GW は手順 R5 で UE 2 の状態と、UDA で受け取った IMSI を保存しているので、HSS に問い合わせずにすぐ応答します (TS 24.341 5.3.3.3)。TS 23.204 6.4 の手順 3b と TS 29.338 5.2.1.4 は、IP-SM-GW が毎回自分の SRR で HSS に問い合わせるとしています。この IP-SM-GW は、IP-SM-GW 自身の手順である TS 24.341 5.3.3.3 に従い、利用者の状態を保存していない番号のときだけ問い合わせて、HSS のエラーは SC にそのまま返します。IMS 以外のドメインには配達しないので、その問い合わせで返る MSC や SGSN は使いません。その SRA には次が入ります。

- **Serving-Node.** IP-SM-GW だけが入ります。内容は、番号、Diameter の名前、realm です (TS 23.204 6.4 の手順 3c、TS 29.338 5.3.3.6)。
- **User-Name.** UE 2 の IMSI の代わりの MT Correlation ID です (TS 29.338 Table 5.2.1.1-2)。IMSI と同じ構造です (TS 23.040 3.2.7a)。IMSI の先頭 6 桁、つまり MCC と MNC (MNC が 2 桁なら MSIN の最初の 1 桁を続ける) で、ここでは `001010` です。そのあとに乱数の 9 桁の Sender ID が続きます。IP-SM-GW は、ID を IMSI と一緒に、インスタンスが共有する保存先に 5 分間保存します。同じ値の ID が有効なあいだは新しく払い出さないので、有効な ID が指す利用者は常に 1 人です。SC に UE 2 の IMSI は渡りません。
- **MWD-Status** は入りません。UE 2 の MWD は HSS にあり、IP-SM-GW には無いためです。

HSS はこの応答を、Hop-by-Hop Identifier を SC の SRR の値に戻して SC に返します (RFC 6733 6.2.2)。SC は IP-SM-GW へ **MT-Forward-Short-Message** (TFR、SGd のコマンド 8388646) でショートメッセージを送ります。TS 29.338 6.2.2 の手順です。

- **Destination-Host.** SRA が返した IP-SM-GW の Diameter の名前です。TFR では Destination-Host が必須です (TS 29.338 6.3.1.2)。
- **User-Name.** SRA の MT Correlation ID です。このような応答のあとで、SMS-GMSC は受信者をこの ID で示します (TS 23.204 6.4 の手順 4)。IP-SM-GW は、この ID から、手順 R5 で読んだ IMSI を求め、その IMSI で利用者を見つけます。User-Name が有効な ID と一致しなければ、IMSI とみなします。SRR に HSS 自身が応答したときの TFR には IMSI が入るためです (TS 29.338 Table 6.2.2.1/1)。
- **SC-Address.** `12025550100` で、UE へ送る RP-DATA の RP-OA になります。
- **`SM-RP-UI`.** SMS-DELIVER です。

IP-SM-GW は UE 2 を見つけ、ショートメッセージを MESSAGE に入れて送ります (TS 24.341 5.3.3.4.2)。

- **Request-URI.** `tel:+12025550102` で、IMSI に対応する tel URI です (TS 23.204 6.4 の手順 6)。
- **Accept-Contact: \*;+g.3gpp.smsip;require;explicit** と **Request-Disposition: no-fork**。
- **P-Asserted-Identity.** IP-SM-GW の SIP URI です。UE 2 は delivery report をこの URI へ送ります。
- **ボディ.** 網から送る RP-DATA で、RP-OA に SC のアドレスがあり、中に SMS-DELIVER が入っています。

この MESSAGE も I-CSCF へ送られ、I-CSCF は LIR で UE 2 の S-CSCF を見つけます。

TFA が時間内に来ないとき、SC が同じ TFR を再送する場合があります。再送した TFR は、IP-SM-GW のほかのインスタンスに届くことがあります。再送した TFR の Origin-Host と End-to-End Identifier は最初の TFR と同じで、ヘッダの T フラグが立っています (RFC 6733 3)。TFR の配達を始めたインスタンスは、この 2 つの値と配達の対応を、IP-SM-GW のすべてのインスタンスが共有する保存先に 4 分間保存します。再送された TFR を受けたインスタンスは、UE 2 に新しい MESSAGE を送らず、最初の TFR の配達の結果を待って、同じ TFA を返します。そのため、UE 2 が受け取るショートメッセージは 1 つだけです。ただし、このプロジェクトの SC は、このような再送をしません。TFR に応答が来なければ、あとで新しい TFR を送ります。新しい TFR の End-to-End Identifier は別の値なので、UE 2 がショートメッセージを受け取っていて TFA だけが失われたときは、UE 2 に同じショートメッセージが 2 度届きます (「このプロジェクトで簡略化していること」を参照)。

### 9. S-CSCF が Accept-Contact で登録先を選ぶ

ここでは、S-CSCF が UE 2 の着信側の処理をします (TS 24.229 5.4.3.3)。UE 2 宛ての MESSAGE に一致する UE 2 の条件は無いので、AS を呼びません (5.4.3.3 の手順 4)。S-CSCF は要求の Accept-Contact を、UE 2 の登録先のパラメータと照らし合わせます (5.4.3.3 の手順 9、RFC 3841 7.2.4)。`require` は一致しない登録先を候補から除くことを、`explicit` は登録先が `+g.3gpp.smsip` を明示していることを条件にします。UE 2 の登録先にはこのタグがあるので、候補に残ります。音声だけを登録した UE なら一致せず、S-CSCF は 480 を返します (`internal/ue/sms_ims_test.go` の `TestShortMessageToAUEWithoutSMSOverIP`)。`no-fork` は、登録先のうち 1 つだけに送ることを求めます (5.4.3.3 の手順 10 a、RFC 3841 9.1)。そのあとは通話と同じで、S-CSCF は P-Called-Party-ID を入れ、UE 2 の Path に沿って MESSAGE を送ります。

### 10. UE 2 が 200 を返す

UE 2 は **200** を返します (TS 24.341 5.3.2.3)。これは MESSAGE が届いたことを示すだけです。UE 2 がショートメッセージを受け取ったかどうかは、delivery report で伝えます。

### 11. UE 2 が delivery report を送る

UE 2 は新しい MESSAGE を送ります (TS 24.341 5.3.2.4)。

- **Request-URI と To.** IP-SM-GW です。手順 8 の P-Asserted-Identity から取ります。
- **In-Reply-To.** 手順 8 の Call-ID です。
- **ボディ.** RP-DATA の RP-MR を持つ、端末からの RP-ACK で、中に SMS-DELIVER-REPORT が入っています。メモリの空きが無いなどの理由でメッセージを受け付けられない UE は、代わりに RP-ERROR を送ります。

### 12. delivery report が UE 2 の iFC に従って IP-SM-GW に届く

delivery report は、UE 2 が発信する要求で、SMS のボディを持つ MESSAGE です。そのため、UE 2 自身の 2 つ目の条件によって、手順 3 とまったく同じように ODI 付きで IP-SM-GW へ送られます。IP-SM-GW は 202 Accepted を返し (TS 24.341 5.3.3.4.1)、In-Reply-To の Call-ID で配達を見つけます。

IP-SM-GW は、ここで手順 8 の TFR に応答します。Result-Code 2001 を入れた **TFA** が、ショートメッセージが届いたことを SC に伝えます (TS 23.204 6.4 NOTE 4)。SC はそのメッセージをキューから削除し、送信者が要求していれば status report を送ります。つまり、TFR への応答は配達が終わるまで返らず、ここでは最長で 66 秒かかります (66 秒の内訳は 2 つあとの段落にあります)。そのため、SC が TFA を待つ時間は 66 秒より長くしてあります。TS 23.204 6.5a の NOTE 1 は、SMS-GMSC のタイマーが serving node の処理に必要な時間より短いなら、そのタイマーを延ばすとしています。

TFA を返したあとで、IP-SM-GW は配達を HSS に報告します。UE 2 の MSISDN と TFR の SC-Address を入れ、`IP-SM-GW-SM-Delivery-Outcome` の `SM-Delivery-Cause` を SUCCESSFUL_TRANSFER にした **Report-SM-Delivery-Status** (RDR) です (TS 23.204 6.5 の手順 7、TS 29.338 5.2.3)。HSS は IP-SM-GW からの報告を受けます (TS 23.204 5.3.2)。UE 2 に到達できないことやメモリ不足を示すフラグをクリアし、この SC のアドレスを message waiting data から削除し、UE 2 への配達を待っているほかのサービスセンタに通知します ([メモリに空きができた通知が失われたとき](#メモリに空きができた通知が失われたとき))。HSS にどのフラグが立っているかは IP-SM-GW には分からないので、配達に成功するたびに報告します。配達できなかったときは、IP-SM-GW と SC の両方が RDR を送ります。HSS は IP-SM-GW の報告の結果を message waiting data に反映し、SC の報告には応答するだけで、何も変更しません (TS 23.204 6.5a の手順 17 と 19)。流れは[UE 2 がショートメッセージを受け付けない](#ue-2-がショートメッセージを受け付けない)にあります。

TS 23.204 6.5 の手順 3 は、delivery report がショートメッセージを送った IP-SM-GW に届くことを求めています。ここでは DNS がほかの IP-SM-GW のノードのアドレスを返すこともあります。そこで、IP-SM-GW のノードは配達の状態を 1 つの共有の `Store` に保存し、delivery report を受けたノードが配達を終わらせます (`internal/ipsmgw/network_test.go` の `TestDeliveryReportThroughAnotherIPSMGW`)。delivery report を待つ 64 秒の期限も、配達の状態と一緒に保存します。どのノードも 1 秒ごとに期限の過ぎた配達を探し、見つけた配達を「確認できなかった」として SC に伝えます。そのため、メッセージを送ったノードが止まっても、配達の結果が決まらないままにはなりません。TFR を受けたノードは、この 64 秒に、配達を探す間隔の 1 秒と、1 回の探索で `Store` を読み書きする余裕の 1 秒を加えた 66 秒まで、配達の結果を待ちます (`internal/ipsmgw/sgd.go` の `outcomeWait`)。

## status report

UE 1 は SMS-SUBMIT の TP-SRR で status report を要求したので、delivery report が届くと、SC は UE 1 に SMS-STATUS-REPORT を送ります。

```text
 UE 1     P-CSCF    S-CSCF    I-CSCF   IP-SM-GW   SC   HSS
  |         |         |         |          |    SRR (13)    |
  |         |         |         |          |    |---------->|
  |         |         |         |          |<---------------|  HSS が転送した SRR
  |         |         |         |          |--------------->|  SRA
  |         |         |         |          |    |  SRA      |
  |         |         |         |          |    |<----------|
  |         |         |         |          |<---| TFR (13)  |
  |         |         |         | MESSAGE status report (14)
  |         |         |         |<---------|           |
  |         |         |         |  LIR, LIA            |
  |         |         |         |<-------------------->|
  |         |         |<--------|          |           |
  |<--------|<--------|         |          |           |
  |  200    |         |         |          |           |
  |-------->|-------->|-------->|--------->|           |
  | MESSAGE delivery report (15)|          |           |
  |-------->|-------->|------------------->|           |
  |  202    |  202    |  202    |          |           |
  |<--------|<--------|<-------------------|           |
```

13. 手順 12 の TFA が届くとすぐに、SC は `+12025550101` 宛ての SMS-STATUS-REPORT をその番号のキューに入れ、通常のショートメッセージと同じように配達します。送信者についての SRR を送り、HSS がそれを UE 1 を担当する IP-SM-GW に転送し、その IP-SM-GW が UE 1 の MT Correlation ID で応答します。SC はその IP-SM-GW へ TFR を送ります。キャプチャでは、この SRR が手順 12 の 202 より先に来ることがあります。status report の TFA のあとで、IP-SM-GW は手順 12 のあとと同じくその配達を HSS に報告します。
14. IP-SM-GW は status report をショートメッセージと同じように送ります (TS 24.341 5.3.3.4.4)。宛先は UE 1 の tel URI で、Accept-Contact と `Request-Disposition: no-fork` を付け、中に SMS-STATUS-REPORT の入った RP-DATA を入れます。SMS-STATUS-REPORT には、SMS-SUBMIT と同じ TP-MR に加えて、受信者を TP-RA に、SC がメッセージを受け付けた時刻を TP-SCTS に入れます。TP-MR は 8 ビットで、256 通ごとに同じ値に戻るので、UE 1 は 3 つの値がすべて一致したメッセージにだけ報告を記録します。遅れて届いた古い報告が、同じ TP-MR の新しいメッセージの結果として表示されないようにするためです。TP-ST の 0x00 は、受信者がメッセージを受け取ったことを示します (TS 23.040 9.2.3.15)。
15. UE 1 は 200 を返し、手順 11 の UE 2 と同じように、delivery report で status report を受け取ったことを伝えます (TS 24.341 5.3.1.3)。

## UE が受け取れないとき (保持、通知、再送)

登録している UE でも、いつもショートメッセージを受け取れるとは限りません。一時的に受け付けられないと応答することもあれば、保存するメモリの空きが無いと応答することもあります。そのとき SC はショートメッセージを破棄せずに保持します。HSS は SC のアドレスを利用者の message waiting data (MWD) に記録し、利用者が再び受け取れるようになると SC に通知します。通知を受けた SC は、保持していたショートメッセージを配達します (TS 23.040 3.2.6、TS 23.204 6.5a、6.5b、6.6)。

この SC の再送の間隔は 1 時間です (`deploy/compose/sc.yaml` の `retry_delays`)。そのため、下の A、B、C の場合は、間隔による再送ではなく、HSS の通知をきっかけに配達します。TS 23.040 3.2.7 の NOTE 5 は、この自発的な再送をするかどうかを運用者に任せています。ここでの再送は、HSS が送った通知が SC に届かなかったときと、メモリに空きができた UE の通知が HSS に届かなかったとき ([メモリに空きができた通知が失われたとき](#メモリに空きができた通知が失われたとき)) に備えたものです。UE に再び到達できるようになったという通知の代わりにはなりません。下の A4 で立てたフラグが HSS に残っているあいだは、再送の SRA に DIAMETER_ERROR_ABSENT_USER が返るためです。

シーケンス図はどれも、S-CSCF と UE のあいだの P-CSCF と、I-CSCF が UE 2 の S-CSCF を見つける LIR を省いています。上の配達のシーケンス図にはどちらもあります。下の再登録のシーケンス図だけは、REGISTER が通る P-CSCF を入れ、I-CSCF を省いています。

### UE 2 がショートメッセージを受け付けない

UE 2 の制御 API に `PUT /sms-availability` で `{"available": false}` を送ると、この状態になります。そこへ UE 1 がショートメッセージを送ります。

```text
 S-CSCF    I-CSCF    IP-SM-GW  SC        HSS       UE 2
  |         |         |<--------|         |         |  TFR (A1)
  |         |<--------|         |         |         |  MESSAGE SMS-DELIVER
  |<--------|         |         |         |         |
  |------------------------------------------------>|
  |<------------------------------------------------|  480 (A2)
  |-------->|         |         |         |         |
  |         |-------->|         |         |         |
  |         |         |-------->|         |         |  TFA absent user (A3)
  |         |         |------------------>|         |  RDR ABSENT_USER (A4)
  |         |         |<------------------|         |  RDA
  |         |         |         |-------->|         |  RDR of the SC, ignored (A4)
  |         |         |         |<--------|         |  RDA
  :         :         :         :         :         :  UE 2 takes short messages again
  |<------------------------------------------------|  MESSAGE (A5)
  |------------------>|         |         |         |
  |<------------------|         |         |         |  202
  |         |         |------------------>|         |  Ready-For-SM UE_PRESENT, this project's own (A6)
  |         |         |<------------------|         |  Ready-For-SM answer
  |         |         |         |<--------|         |  ALR (A7)
  |         |         |         |-------->|         |  ALA
  |         |         |         |-------->|         |  SRR (A8)
  |         |         |<------------------|         |  HSS が転送した SRR
  |         |         |------------------>|         |  SRA
  |         |         |         |<--------|         |  SRA
  |         |         |<--------|         |         |  TFR (A8)
  |         |<--------|         |         |         |  MESSAGE SMS-DELIVER
  |<--------|         |         |         |         |
  |------------------------------------------------>|
  |<------------------------------------------------|  200, then MESSAGE delivery report (A9)
  |------------------>|         |         |         |
  |         |         |-------->|         |         |  TFA 2001 (A9)
  |         |         |------------------>|         |  RDR。配達の成功 (A9)
  |         |         |<------------------|         |  RDA
```

- **A1 から A2.** 配達は上の手順 8 と同じで、MESSAGE は UE 2 まで届きます。受け付けない状態の UE 2 が **480 (Temporarily Unavailable)** で応答します。delivery report は送りません。480 は受信者が今は要求を受けられないことを表す応答で、利用者は存在するものの、今は有効な転送先が無いプロキシやリダイレクトサーバーも返します (RFC 3261 21.4.18)。上の手順 9 の S-CSCF も、`+g.3gpp.smsip` を登録していない UE には 480 を返します。この 480 を UE 2 が作ったことは、キャプチャで最初の 480 が UE 2 から P-CSCF への区間に現れることで分かります。
- **A3.** IP-SM-GW は、MESSAGE で配達できなかったとき、TS 29.311 6.1.4.4.1 に従って SC に結果を返します (TS 24.341 5.3.3.4.2)。TS 29.311 6.1.4.4.1 は 480 を、不在の加入者を表す MAP のユーザーエラーに対応づけます。TS 29.338 7.3.3 はそれを TFA の **DIAMETER_ERROR_ABSENT_USER (5550)** で運びます。IMS での配達の失敗が分かるのはこのノードだけなので、IP-SM-GW は自分の UE-Not-Reachable-for-IP (UNRI) フラグも立てます (TS 23.040 2.1.1)。
- **A4.** TFA を返したあとで、IP-SM-GW は **Report-SM-Delivery-Status** (RDR、S6c のコマンド 8388649) で HSS に伝えます。`IP-SM-GW-SM-Delivery-Outcome` の `SM-Delivery-Cause` は ABSENT_USER です (TS 23.204 6.5a の手順 17、TS 29.338 5.2.3.3、5.3.3.19)。HSS は TFR に入っていた SC のアドレスを MWD に入れ、自分の UNRI を立てます (TS 23.040 3.2.6)。

  SC も SMS-GMSC として、同じ失敗を RDR で伝えます (TS 29.338 5.2.3.2、TS 23.040 3.2.8)。HSS はこれに 2001 で応答し、何も変更しません。この報告の `IP-SM-GW-SM-Delivery-Outcome` が示すとおり IP-SM-GW を通った配達なので、HSS は SMS-GMSC の報告ではなく IP-SM-GW の報告に従うためです (TS 23.204 6.5a の手順 19、5.3.2)。2 つの報告は、どちらが先に来ることもあります。

  HSS に何が記録されているかは IP-SM-GW には分からないので、こうした失敗はそのたびに報告します。報告は 1 回だけ送ります。報告が失われると MWD に SC は入らず、ショートメッセージは SC の次の再送を待ちます。

  TFA を送ってから報告への応答が返るまでのあいだに、UE 2 に再び到達できるようになることがあります。このとき A6 の Ready-For-SM は、MWD にまだ SC が記録されていない HSS に届き、そのあとの報告で HSS の UNRI が立ちます。そこで IP-SM-GW は、報告に応答が返ったときに自分の UNRI を確かめます。UNRI がすでにクリアされていれば、UE_PRESENT の Ready-For-SM をもう一度 HSS に送り、HSS は SC に通知します (TS 23.204 6.5b の手順 2)。

  UNRI が立っているあいだ、HSS には UE 2 の有効な serving node がありません。SRR を転送せず、HSS 自身が DIAMETER_ERROR_ABSENT_USER を返します。問い合わせたサービスセンタが、配達に失敗すると分かっている IP-SM-GW へ TFR を送らないようにするためです (TS 29.338 5.2.1.3)。
- **A5.** `{"available": true}` で、UE 2 はショートメッセージを再び受け付けます。そのあと UE 2 が送った要求が IP-SM-GW に届けば、要求の種類にかかわらず、UE に到達できることが分かります (TS 23.204 6.5b の手順 2)。ここでは UE 2 自身のショートメッセージを使います。その OFR はシーケンス図では省いています。再登録でも同じことが分かります。次の場合で示します。
- **A6.** IP-SM-GW は自分の UNRI をクリアし、`Alert-Reason` が UE_PRESENT の **Ready-For-SM** を S6c で HSS に送ります。実際の網は、この通知を MAP の READY_FOR_SM で送ります (TS 23.204 6.5b の手順 2d、TS 29.002 12.4.1)。S6c にも Sh にもこの通知のコマンドは無く、このプロジェクトは MAP を実装していません。そこで Ready-For-SM は、このプロジェクトが独自に決めたコマンドにしてあります。コマンドコードは、RFC 6733 11.2.1 が実験用に割り当てている 16777214 です ([このプロジェクトで簡略化していること](#このプロジェクトで簡略化していること))。

  Wireshark はこれを知らないコマンドとして表示し、辞書に無いという警告を付けます。中の AVP は標準のもので、Wireshark はそれをデコードします。`User-Identifier` は RDR と同じく UE 2 を MSISDN で示し、`IP-SM-GW-Number` は IP-SM-GW を示します。`Alert-Reason` は、MME が S6a で同じことを HSS に伝えるときの AVP です (TS 29.272 7.3.83)。

  HSS がこの通知を処理するのは、`IP-SM-GW-Number` が、UE 2 について登録されている IP-SM-GW の番号と一致するときだけです。HSS は ALR を送り終えるのを待たずに Ready-For-SM に応答するので、キャプチャでは、その応答が ALR より先に来ることがあります。
- **A7.** HSS は UNRI をクリアし、MWD にあるサービスセンタすべてに **Alert-Service-Centre** (ALR、S6c のコマンド 8388648) を送ります。送り先は、そのサービスセンタが開いた接続です (TS 29.338 5.2.2、TS 23.040 3.2.6 の 2c)。ALA が返ったサービスセンタのアドレスは MWD から削除します。HSS は、サービスセンタの Diameter の名前を `deploy/compose/hss.yaml` の `service_centres` でアドレスから引き、Destination-Host に入れます (TS 29.338 5.3.1.2)。複数台で動かすサービスセンタは、`hosts` にインスタンスごとの名前を並べます。HSS はその順に通知を送り、成功の ALA が返ったら、残りには送りません。どのインスタンスも同じ保存先のショートメッセージを扱うので、どのインスタンスが配達してもかまいません。ほかの網のサービスセンタの項目には、その網の `realm` も書きます。その通知は、網の Diameter Edge Agent を通って届きます ([Diameter Edge Agent (DEA)](interconnect.md#diameter-edge-agent-dea))。
- **A8.** 通知を受けた SC は、再送の間隔を待たずに、その番号のキューの配達をすぐに始めます。UNRI がクリアされたので、HSS は SRR を再び IP-SM-GW に転送し、SC は保持していたショートメッセージを、IP-SM-GW の応答の新しい MT Correlation ID で TFR に入れて送ります。SC は通知に応答する前に配達を始めるので、SRR が ALA より先に来ることがあります。
- **A9.** 今度は UE 2 が受け付けます。手順 11 と 12 と同じように、delivery report で配達が完了し、TFA は 2001 になります。IP-SM-GW は配達を HSS に報告します。フラグはすでにクリアされているので、HSS の状態は変わりません。

### UE 2 が再登録だけをするとき

再び到達できるようになったことを伝えるために、UE がショートメッセージなどを送る必要はありません。上の A1 から A4 のあと、UE 2 の制御 API に `{"available": true}` を送り、続けて `POST /register` を送ると、UE 2 は再登録だけをします。

```text
 UE 2      P-CSCF    S-CSCF    IP-SM-GW  SC        HSS
  :         :         :         :         :         :  A1 to A4: the 480, and the SC holds the short message
  |<=================>|         |         |         |  REGISTER ... 200 OK (C1)
  |         |         |-------->|         |         |  third-party REGISTER (C2)
  |         |         |<--------|         |         |  200 OK
  |         |         |         |------------------>|  Ready-For-SM UE_PRESENT, this project's own (C3)
  |         |         |         |<------------------|  Ready-For-SM answer
  |         |         |         |         |<--------|  ALR (C4)
  |         |         |         |         |-------->|  ALA
  :         :         :         :         :         :  the resend of A8 and A9 follows
```

- **C1.** UE 2 は、登録の期限が切れる前に再登録します。UE は本来、タイマーに従って自動で再登録します。`POST /register` は、これをすぐに実行させる操作です。登録先には、前と同じく `+g.3gpp.smsip` が付いています。
- **C2.** S-CSCF は、ほかの再登録と同じく、IP-SM-GW に第三者 REGISTER を送ります。IP-SM-GW が購読を更新する SUBSCRIBE と、S-CSCF の NOTIFY は、シーケンス図では省いています ([再登録と登録の解除](#再登録と登録の解除))。どれも状態が変わらないので、PUR は送られません (TS 24.341 5.3.3.2)。
- **C3.** 登録は、UE に到達できることを示します (TS 23.204 6.5b の手順 2a)。IP-SM-GW は、A3 で立てた UE 2 の UNRI がまだ立っているので、これをクリアして、A6 と同じ通知を HSS に送ります。使うのは、MAP の READY_FOR_SM の代わりにこのプロジェクトが決めた Ready-For-SM です。
- **C4.** HSS は自分の UNRI をクリアし、A7 と同じく SC に通知します (TS 23.040 3.2.6 の 2c)。C3 の通知が無いと、UE 2 が再登録を続けるだけでは、HSS の UNRI はクリアされません。その場合、SC の SRR には毎回 DIAMETER_ERROR_ABSENT_USER が返り、UE 2 宛ての新しいショートメッセージの SRR にも同じエラーが返ります。

そのあとの配達は A8 と A9 と同じです。

### UE 2 のメモリに空きが無い

`PUT /sms-memory` で `{"full": true}` を送るとこの状態になります。そこへ UE 1 がショートメッセージを送ります。

```text
 S-CSCF    I-CSCF    IP-SM-GW  SC        HSS       UE 2
  |         |         |<--------|         |         |  TFR (B1)
  |         |<--------|         |         |         |  MESSAGE SMS-DELIVER
  |<--------|         |         |         |         |
  |------------------------------------------------>|
  |<------------------------------------------------|  200, then MESSAGE delivery report: RP-ERROR 22 (B2)
  |------------------>|         |         |         |
  |<------------------|         |         |         |  202
  |         |         |-------->|         |         |  TFA memory capacity exceeded (B3)
  |         |         |------------------>|         |  RDR UE_MEMORY_CAPACITY_EXCEEDED (B4)
  |         |         |<------------------|         |  RDA
  |         |         |         |-------->|         |  RDR of the SC, ignored (B4)
  |         |         |         |<--------|         |  RDA
  :         :         :         :         :         :  UE 2 has memory again
  |<------------------------------------------------|  MESSAGE RP-SMMA (B5)
  |------------------>|         |         |         |
  |<------------------|         |         |         |  202
  |         |         |------------------>|         |  Ready-For-SM UE_MEMORY_AVAILABLE, this project's own (B6)
  |         |         |<------------------|         |  Ready-For-SM answer
  |         |         |         |<--------|         |  ALR (B7)
  |         |         |         |-------->|         |  ALA
  |         |<--------|         |         |         |  MESSAGE RP-ACK (B8)
  |<--------|         |         |         |         |
  |------------------------------------------------>|
  :         :         :         :         :         :  the resend of A8 and A9 follows
```

- **B1 から B2.** UE 2 は MESSAGE に **200** で応答します。ショートメッセージは UE 2 に届いています。そのあと delivery report を送り、その **RP-ERROR の RP-Cause は 22** (memory capacity exceeded)、中の SMS-DELIVER-REPORT の TP-FCS は `0xD3` です (TS 24.011 Table 8.4 part 2、TS 23.040 9.2.3.22)。UE 2 はショートメッセージの内容を保存せず、メモリに空きができたら網へ通知する必要がある状態になります。
- **B3.** IP-SM-GW は TFA に **DIAMETER_ERROR_SM_DELIVERY_FAILURE (5555)** と、`SM-Enumerated-Delivery-Failure-Cause` の MEMORY_CAPACITY_EXCEEDED を入れて返します (TS 29.338 7.3.8、Table 6.2.2.1/2)。
- **B4.** IP-SM-GW は `SM-Delivery-Cause` に UE_MEMORY_CAPACITY_EXCEEDED を入れた RDR で伝えます (TS 23.204 6.5a の手順 17)。HSS は SC のアドレスを MWD に入れ、利用者のメモリ不足を示すフラグ (MCEF) を立てます (TS 23.040 3.2.6 の 1e)。UNRI は立てません。UE には到達できていて、メモリの空きが無いだけだからです。SC の RDR では、A4 と同じく HSS の状態は変わりません。
- **B5.** `{"full": false}` で、UE は未完了の通知を送ります。IP-SM-GW 宛ての MESSAGE に入れた **RP-SMMA** です (TS 24.011 7.3.2、TS 24.341 5.3.2.5)。
- **B6 から B7.** IP-SM-GW はこの通知を、A6 と同じく、このプロジェクト独自のコマンド Ready-For-SM で HSS に渡します。MAP なら alert reason が memoryAvailable の READY_FOR_SM にあたるもので、`Alert-Reason` は UE_MEMORY_AVAILABLE です (TS 23.204 6.6 の手順 3、TS 24.341 5.3.3.4.1)。HSS は MCEF と UNRI をクリアし、MWD のサービスセンタに通知します (TS 23.040 3.2.6 の 2f)。
- **B8.** IP-SM-GW は、B5 の MESSAGE には、通知を HSS に渡す前にすぐ 202 で応答しています。UE からのどの MESSAGE にも同じように応答します。RP-ACK は別の MESSAGE で送ります。RP-ACK を UE に送るのは、HSS が通知を受け付けたあとです。そのため、通知が HSS に届いていないのに、届いたと UE に伝えることはありません。HSS が通知を受け付けなかったときは、RP-ACK の代わりに RP-ERROR を返します。原因は、HSS のエラーごとに TS 23.040 11.2 が決める値です。番号が HSS に無いときは RP-Cause 30 (unknown subscriber)、HSS が Ready-For-SM に対応していないときは 69 (requested facility not implemented)、HSS が応答しないときと通知を処理できないときは 38 (network out of order) を返します。どの場合も、UE は通知を未完了のまま保持します。

そのあとの配達は A8 と A9 と同じです。HSS が IP-SM-GW に転送する SRR、SC が保持していたショートメッセージの TFR、配達を完了させる delivery report、IP-SM-GW の報告が続きます。

### メモリに空きができた通知が失われたとき

RP-SMMA は途中で失われることがあります。すると UE 2 にはメモリの空きがあるのに、HSS では MCEF が立ったままになります。MCEF が立っているあいだは、UE 2 が登録しても、HSS は SC に通知しません (TS 23.040 3.2.6 の 2c)。ショートメッセージがもう一度送られるのは、SC が再送の間隔で配達を試みるときだけです。

```text
 S-CSCF    I-CSCF    IP-SM-GW  SC        HSS       UE 2
  :         :         :         :         :         :  B1 to B4: the memory is full, and the SC holds the short message
  :         :         :         :         :         :  UE 2 has memory again, and its RP-SMMA is lost
  |         |         |         |-------->|         |  SRR at the retry (D1)
  |         |         |<------------------|         |  HSS が転送した SRR
  |         |         |------------------>|         |  SRA。MWD-Status は無い
  |         |         |         |<--------|         |  SRA
  |         |         |<--------|         |         |  TFR (D2)
  |         |<--------|         |         |         |  MESSAGE SMS-DELIVER
  |<--------|         |         |         |         |
  |------------------------------------------------>|
  |<------------------------------------------------|  200, then MESSAGE delivery report (D2)
  |------------------>|         |         |         |
  |         |         |-------->|         |         |  TFA 2001 (D2)
  |         |         |------------------>|         |  RDR SUCCESSFUL_TRANSFER (D3)
  |         |         |<------------------|         |  RDA
```

- **D1.** `retry_delays` の間隔が過ぎると、SC が配達をもう一度試みます。メモリ不足では UNRI が立たないので、HSS は SRR を IP-SM-GW に転送し、IP-SM-GW が自分のアドレスと MT Correlation ID で応答します。その応答に **MWD-Status** はありません。HSS ではこの利用者の MCEF が立っていますが、SC には伝わりません。
- **D2.** A8 と A9 と同じ配達です。今度は UE 2 がショートメッセージを受け付け、TFA は 2001 になります。
- **D3.** TFA のあとで、IP-SM-GW は配達を HSS に報告します。配達に成功するたびに報告します (TS 23.204 6.5 の手順 7)。`IP-SM-GW-SM-Delivery-Outcome` の `SM-Delivery-Cause` が SUCCESSFUL_TRANSFER の RDR です (TS 29.338 5.2.3.1、5.3.3.19)。HSS は MCEF をクリアし、SC のアドレスを MWD から削除し、MWD に残っているほかのサービスセンタに通知します (TS 23.040 3.2.6 の 2g と 2h)。SMS-GMSC も、MWD-Status にフラグがあれば、このような配達を報告します (TS 23.040 10.1 の operation 3)。このプロジェクトの SC も同じように報告します。この網では、SRA は MWD-Status の無い IP-SM-GW の応答なので、報告するのは IP-SM-GW です。SC が報告しても、HSS はその中身を無視します。

D3 が無いと、MCEF は立ったままです。あとで UE 2 に一度到達できなくなり、そのあと登録しても、その登録ではどのサービスセンタにも通知が送られず、そのあいだに保持したショートメッセージは次の再送まで待つことになります。IP-SM-GW はこの報告を 1 回だけ送ります。RDA が返っても返らなくても、ショートメッセージは UE 2 に届いています。報告が HSS に届かなければ、UE 2 が次にメモリの空きを通知するか、あとの配達の報告が届くまで、MCEF は立ったままです。

`internal/ipsmgw/chain_test.go` の `TestARetryAfterAFullMemoryClearsTheFlag` が、再送の間隔を 1 秒にしてこの手順を動かします。この網では、再送は 1 時間後です。通知をきっかけにした配達では、HSS が通知を送る前に MCEF をクリアしているので、A9 の報告で HSS の状態は変わりません。

## 失敗するとき

送信者に何を返すかは、IP-SM-GW と SC が決めます。それぞれの場合に起きることは次のとおりです。

| 場合 | 起きること | UE 1 が受け取るもの |
| --- | --- | --- |
| 番号がどの加入者にも割り当てられていない (`+12025550198`) | 手順 5 の SRA が DIAMETER_ERROR_USER_UNKNOWN (5001) になり、OFA は DIAMETER_ERROR_SM_DELIVERY_FAILURE と理由 INVALID_SME-ADDRESS でショートメッセージを拒否する。 | RP-Cause 1 (unassigned number) の RP-ERROR で、中の SMS-SUBMIT-REPORT の TP-FCS は 0xC3 (invalid SME address) である submit report (TS 24.011 Table 8.4、TS 23.040 9.2.3.22)。配達は試みない。 |
| 受信者が登録していない (`+12025550103`) | 加入者 3 は存在するので、SC はメッセージを受け付け、submit report は RP-ACK になる。この利用者には IP-SM-GW が登録されていないので、SC の SRR には毎回 DIAMETER_ERROR_ABSENT_USER (5550) が返り、HSS は SC のアドレスを MWD に記録する (TS 29.338 5.2.1.3)。 | まだ何も返らない。SC がショートメッセージを保持し、加入者 3 が登録したときに HSS の通知を受けて配達する。UE 1 の `ue sms -status-report` は、待ち時間が過ぎると終了する。status report が来るのは、ショートメッセージが届いたとき、または 72 時間の有効期間が切れたときである。 |
| 受信者に届かない、またはメモリに空きが無い | 上の[UE が受け取れないとき (保持、通知、再送)](#ue-が受け取れないとき-保持通知再送)のとおり。 | まだ何も返らず、HSS の通知を受けた配達が終わったあとに status report が返る。 |
| 経路の問い合わせへの応答のあと、TFR の前に受信者が登録を解除した | TFR には、IP-SM-GW が利用者に払い出した MT Correlation ID が入っている。利用者は IP-SM-GW に登録されていたので IP-SM-GW は DIAMETER_ERROR_USER_UNKNOWN ではなく DIAMETER_ERROR_ABSENT_USER で応答する (TS 29.338 6.2.2.2、TS 23.204 6.5b)。続きは[TFR の前に受信者が登録を解除したとき](#tfr-の前に受信者が登録を解除したとき)。 | まだ何も返らない。受信者が再び登録したときに、HSS の通知を受けて配達する。 |
| RP-DATA をデコードできない | IP-SM-GW は 202 を返してから拒否する。 | RP-Cause 96 (invalid mandatory information) の RP-ERROR (TS 24.341 5.3.3.4.1、TS 24.011 9.3.4)。 |
| RP-DA がこの IP-SM-GW の SC の番号でない | IP-SM-GW は 202 を返してから、SC に渡さずに拒否する。SC の番号には E.164 の番号計画を使うと定められているので (TS 23.040 9.1.2.5)、ほかの番号計画の RP-DA も拒否する。TS 24.011 には、網が知らない SC であることを示す理由が無いので、この IP-SM-GW は転送を拒否したことを示す理由を返す。 | 番号が違うときは RP-Cause 21 (short message transfer rejected) の RP-ERROR、番号計画が違うときは RP-Cause 96 (invalid mandatory information) の RP-ERROR (TS 24.341 5.3.3.4.1、TS 24.011 Table 8.4)。 |
| P-Asserted-Identity に tel URI が無い | IP-SM-GW は 202 を返してから、SC に渡さずに拒否する。SC に伝える送信者の E.164 番号が無く (TS 24.341 5.3.1.2 NOTE 2)、その利用者はショートメッセージに加入していないものとして扱う。 | RP-Cause 50 (requested facility not subscribed) の RP-ERROR (TS 24.011 Table 8.4)。 |
| delivery report の `In-Reply-To` が、IP-SM-GW が送ったどの MESSAGE の Call-ID とも一致しない | IP-SM-GW が送っていないショートメッセージか、配達がすでに終わったショートメッセージへの報告とみなし、IP-SM-GW は拒否する。 | UE 1 ではなく、報告を送った UE が 488 Not Acceptable Here を受け取る (TS 24.341 5.3.3.4.1)。 |

デコードできない RP-DATA は、`internal/ipsmgw/network_test.go` の `TestShortMessagesThatFail` が IMS 全体を通して確かめています。RP-DA と tel URI の条件で拒否する場合は `internal/ipsmgw/ipsmgw_test.go` の `TestShortMessageRefused` が、488 は `internal/ipsmgw/deliver_test.go` の `TestDeliveryReportForNoDelivery` が IP-SM-GW だけを動かして確かめています。

### TFR の前に受信者が登録を解除したとき

IP-SM-GW は、TFA を返したあとで、利用者が不在であることを HSS に報告します。利用者は、経路の問い合わせのときに ID と一緒に保存した MSISDN で示します。HSS は SC のアドレスを MWD に記録します (TS 23.204 6.5a の手順 17)。IP-SM-GW が ID を払い出したことのない IMSI を指定した TFR には、DIAMETER_ERROR_USER_UNKNOWN で応答します。

## IP-SM-GW を運用から外す

運用者は、ノードが処理中のショートメッセージや配達を中断せずに、そのノードを運用から外せます。ノードは新しい処理を受け付けず、処理中のものは続け、それがすべて終わるのを待ちます。これをドレインと呼びます。

IP-SM-GW が 1 つの SIP トランザクションより長く保持する状態は、すべて保存先にあります。delivery report を待っている配達、その待ち時間の期限、利用者の登録状態への購読です。商用の網では、フィルタ条件にサーバーとして書いた 1 つの名前に複数の IP-SM-GW を割り当て、DNS で新しい要求を振り分けます。保存先の状態は特定のインスタンスに依存しないので、delivery report と NOTIFY は、DNS で選ばれたどのインスタンスでも処理できます。SUBSCRIBE の Contact もこの共通の名前で、特定のインスタンスを指していません。運用から外したインスタンスに残るのは、その時点で処理中のものだけです。

この操作のために、IP-SM-GW のノードはポート 8085 で保守用の API を提供します。ポートは `deploy/compose/ipsmgw.yaml` の `maintenance` の節で設定します。この API はパスワードによる認証をしないので、ポートをホストに公開していません。要求は IP-SM-GW のコンテナの中から送ります。管理上の状態 (administrative state) の値は TS 28.622 5.3.1 のものです。ITU-T X.731 8.1.1.3 では、`UNLOCKED` は利用者へのサービスの提供を許可し、`SHUTTINGDOWN` は既存の利用だけを許可し、`LOCKED` は利用者へのサービスの提供を禁止します。この IP-SM-GW は、`UNLOCKED` でないあいだ、新しい処理を始める要求だけを拒否し、`LOCKED` になったあとも、処理中のものは最後まで続けます (手順 2 のあとの一覧)。

1. IP-SM-GW を shut down します。

   ```sh
   docker compose exec ipsmgw sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/ipsmgw/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   応答の最後に IP-SM-GW の状態が入ります。処理中のものが無ければ、すぐに `LOCKED` になります (X.731 7.1.3.3)。ここまでの手順が終わっていれば、処理中のものはありません。

   ```json
   {"role":"ipsmgw","administrative_state":"LOCKED","operational_state":"ENABLED","users":0}
   ```

   `users` が 1 以上なら、応答は `SHUTTINGDOWN` になり、その処理が終わった時点で `LOCKED` に移ります。どちらでも、ここから先は新しい処理を受け付けません。

   `users` は、このインスタンスで処理中のものの数です。次のものを数えます。

   - 応答している途中の要求
   - 最終応答を待っている自分の SUBSCRIBE とその更新
   - 到達できなかった利用者から MESSAGE が届いたので、再び到達できることを HSS に通知している処理
   - SC から渡された配達のうちショートメッセージを運ぶ MESSAGE の最終応答を待っているもの
   - delivery report を待つ時間が過ぎ、このインスタンスが終了の処理をしている配達
   - SGd で届いたショートメッセージのうちまだ応答を返していないもの

   要求は、受け付けると決めた時点から数えます。

   delivery report を待っているだけの配達は数えません。配達の状態と期限は保存先にあるので、delivery report は届いたインスタンスが処理し、期限が過ぎればどのインスタンスでも終了の処理ができます。このインスタンスを止めても、失われるものはありません。

   SGd で届いたショートメッセージを除けば、数える処理はどれも SIP のトランザクション数回で終わるので、shut down すると短い時間で `LOCKED` に移ります。SGd で届いたショートメッセージは、その配達が終わるまで数え続けます。どちらの場合も、`LOCKED` に移るまでの時間の上限は、要求に入れる `timeout_seconds` で指定できます。

   `operational_state` は IP-SM-GW が動作できる状態かどうかを示します (TS 28.622 5.3.3)。Sh の要求を送れる HSS があるあいだは `ENABLED` で、無ければ `DISABLED` です。HSS が無いと、利用者へのショートメッセージを自分が配達することを登録できないためです。サービスセンタの無い構成では、ノードの中の SC のスタブも、宛先の番号に対応する利用者を調べられません。

   サービスセンタに接続できるかどうかは、`operational_state` に反映しません。サービスセンタのどのインスタンスも応答しないあいだも、IP-SM-GW は `ENABLED` のままで、UE からのショートメッセージには RP-Cause 41 (temporary failure) の RP-ERROR を返します。ノード全体の状態は `docker compose exec ipsmgw wget -qO- http://127.0.0.1:8085/maintenance/v1/state` で見られます。

2. UE 1 からショートメッセージを送ります。

   ```sh
   docker compose run --rm ue sms +12025550102 "Is anyone on duty?"
   ```

   UE 1 は登録し、`ue sms` は `MESSAGE answered 500 Server Internal Error` で終わります。

```text
 UE 1       P-CSCF    S-CSCF    IP-SM-GW
 |  REGISTER  |         |          |
 |----------->|-------->|          |  登録そのものは拒否されない
 |  200       |  200    |          |
 |<-----------|<--------|          |
 |            |         | REGISTER (第三者)
 |            |         |--------->|
 |            |         |  503 Retry-After: 30
 |            |         |<---------|
 |  MESSAGE   |         |          |
 |----------->|-------->|          |  tel:+12025550100 (SC の PSI)
 |            |         |--------->|  SMS-SUBMIT を含む RP-DATA
 |            |         |  503 Retry-After: 30
 |            |         |<---------|
 |  500       |  500    |          |  IP-SM-GW の 503 を、プロキシが 500 にして返す
 |<-----------|<--------|          |
```

- **IP-SM-GW は 503 Service Unavailable に Retry-After: 30 を付けて返します。** 第三者 REGISTER と MESSAGE の両方に返します。どちらもこのインスタンスではまだ処理を始めていないので、ほかのインスタンスが処理できます。第三者 REGISTER で作る購読も、ショートメッセージで始まる配達も保存先にあり、どのインスタンスからも参照できるためです。Retry-After は、クライアントがこのサーバーにほかの要求を送るのを控える秒数です (RFC 3261 21.5.4)。値は仕様で決まっていません。30 秒はこのプロジェクトが選んだ値です。
- **S-CSCF は次のインスタンスへ送ります。** IP-SM-GW の名前について DNS が返した、次のアドレスです (RFC 3263 4.3)。送信先が残っていないときに初めて、S-CSCF は 503 を最終的な結果として扱います。この網は 1 台で動かしています。
- **登録はそのまま残ります。** 第三者 REGISTER を送るフィルタ条件は SESSION_CONTINUED なので、AS が失敗の応答を返すと、S-CSCF は優先度の低い条件の評価に進みます (TS 24.229 5.4.1.7)。UE 1 は登録されていて、発信も着信もできます。使えなくなるのは SMS です。どの IP-SM-GW も UE 1 の登録状態を購読していないので、UE 1 へのショートメッセージを配達するノードが HSS に登録されません。次の再登録の第三者 REGISTER を受けた IP-SM-GW が購読します。
- **ショートメッセージは 500 Server Internal Error で終わります。** MESSAGE の条件は SESSION_TERMINATED なので、S-CSCF は優先度の低い条件の評価に進まず、IP-SM-GW の応答を UE へ返します (TS 24.229 5.4.3.2)。プロキシは 503 を転送せずに 500 にするので (RFC 3261 16.7 の手順 6)、Retry-After は UE には届きません。IP-SM-GW を使わずに処理を続けたとしても、MESSAGE の送信先はありません。Request-URI は UE が指定した SC の PSI ですが (TS 24.341 5.3.1.2 の項目 a)、この網のサービスセンタは SIP に対応していないので、その PSI 宛ての SIP の要求に応答するノードが無いためです。TS 24.341 5.3.1.2 は、この MESSAGE に失敗の応答が返ったときの UE の扱いを決めていません。別の MESSAGE で来る submit report を受け取ることだけを決めています。UE シミュレータは応答コードを表示して終わり、再送しません。

`UNLOCKED` でないあいだ、IP-SM-GW は処理中のものを続け、新しい処理を始める要求を拒否します。

続ける処理は次のとおりです。

- **delivery report の MESSAGE**: MESSAGE はどれもダイアログの外から届きますが、この MESSAGE は `In-Reply-To` でほかの MESSAGE と区別できます (TS 24.341 5.3.2.4 の項目 d)。IP-SM-GW がすでに UE へ送ったショートメッセージに対する RP-ACK か RP-ERROR で、処理中の配達を完了させるものです。503 を返すと、その配達はタイマーが切れるまで待ち、UE がショートメッセージを受け取っていても、SC には失敗が伝わります。`In-Reply-To` がどの配達とも一致しない報告も受け付け、[失敗するとき](#失敗するとき)の 488 Not Acceptable Here を返します。このヘッダがあれば新しいショートメッセージではないと判断でき、ほかのインスタンスが処理しても結果は同じだからです。
- **登録状態への購読の NOTIFY**: IP-SM-GW が送った SUBSCRIBE のダイアログの中で届きます。最初の NOTIFY でそのダイアログが確立し、どの NOTIFY にも、ショートメッセージを受信できる登録先が利用者にあるかどうかの情報が入っています (上の R4)。503 を返すと、その情報は次の NOTIFY まで届かず、HSS には実際の状態と違う登録が残ります。
- **ノードの中にある SC のスタブが渡す配達**: サービスセンタを置かない構成での処理です。スタブが配達を要求するのは、同じノードの IP-SM-GW だけです。対象は、このインスタンスが UE から受け取ったショートメッセージの SMS-DELIVER と、このインスタンスが完了した配達の status report です。サービスセンタが SGd で送ってくるショートメッセージは拒否します。サービスセンタは、ほかのインスタンスに送れるためです。
- **delivery report を待つ時間が過ぎた配達**: 自分が送った配達も、ほかのインスタンスが送った配達も対象です。SC は配達ごとに結果を待っています。delivery report が来なかった配達の結果は、どれかのインスタンスが終了の処理をするまで決まりません。

503 を返す要求は次のとおりです。

- **第三者 REGISTER**: 登録、再登録、登録の解除のどれでも返します (上の R2)。登録と再登録の第三者 REGISTER を拒否すると、登録状態の購読が作られません。その購読は、次の再登録の第三者 REGISTER を受けたときに作ります。再登録のときに拒否すると、配達に失敗していた UE に再び到達できるようになったという通知 (上の C3) も、次の再登録まで送られません。登録の解除は、拒否しても影響がありません。IP-SM-GW はこれに 200 OK を返すだけで、ほかの処理をしないためです。購読は S-CSCF が NOTIFY で終わらせます (上の[再登録と登録の解除](#再登録と登録の解除))。この NOTIFY は、購読が保存先にあるのでどのインスタンスでも処理でき、ダイアログの中の要求なのでドレイン中のインスタンスも受け付けます。受け付けたインスタンスは購読を削除し、HSS にある IP-SM-GW の登録を取り消します。
- **UE が送ったショートメッセージと、メモリに空きができたことの通知 (RP-SMMA)**: どちらも、新しい処理を始める要求です。

IP-SM-GW が対応していないメソッドには、運用から外しているあいだも 405 Method Not Allowed を返します。ほかのインスタンスに送っても同じ応答が返るので、503 で再試行させる意味が無いためです。

Diameter の側では、HSS が転送してくる経路の問い合わせと、サービスセンタが SGd で送ってくるショートメッセージを DIAMETER_TOO_BUSY (3004) で拒否します。これは、宛先に指定されたノードが、動作しているものの要求を処理できないときに返す応答です。RFC 6733 7.1.3 は、この応答を受けたノードに、ほかのピアへ送ることを推奨しています。プロトコルエラー (3xxx) の Result-Code はどれも、E ビットを立てた応答で返ります (7.2)。Wireshark では `diameter.flags.error == 1` と表示されます。

配達はまだ始まっていないので、HSS は問い合わせを、接続している同じ realm の IP-SM-GW のほかのインスタンスに転送し、そのインスタンスが自分のアドレスで応答します。問い合わせに応答したインスタンスを、そのあとで運用者が運用から外したときは、TFR はそのインスタンスに届きます。そのときは、サービスセンタが同じ内容の TFR を IP-SM-GW のほかのインスタンスへ送ります。送信先は、同じ realm にあり、SGd でサービスセンタに接続しているインスタンスです。IP-SM-GW のインスタンスは利用者と MT Correlation ID を 1 つの保存先で共有しているので、どのインスタンスも MT Correlation ID から利用者を見つけられます。

TFA が届かなかったためにサービスセンタが再送した TFR は、新しい配達ではありません。すでに受けた TFR の再送なら、運用から外れているあいだも、最初の TFR の結果で応答するか、その結果を待って応答します。DIAMETER_TOO_BUSY で拒否すると、サービスセンタは配達が始まっていないと判断し、ほかのインスタンスが無ければ、同じショートメッセージをもう一度配達することになるためです。IP-SM-GW が対応していないコマンドには、対応していないメソッドの 405 と同じく、運用から外しているあいだも DIAMETER_COMMAND_UNSUPPORTED (3001) を返します。

```text
 SC          IP-SM-GW 1     IP-SM-GW 2     UE 2
  :             :              :              :  HSS が問い合わせを IP-SM-GW 1 に転送し、IP-SM-GW 1 が応答した
  |  TFR        |              |              |  Destination-Host は問い合わせに応答したインスタンス
  |------------>|              |              |
  |  TFA 3004   |              |              |  DIAMETER_TOO_BUSY。配達はまだ始まっていない
  |<------------|              |              |
  |  TFR        |              |              |  Destination-Host は同じ realm のほかのインスタンス
  |--------------------------->|              |
  |             |              |  MESSAGE     |  手順 8 と同じく CSCF を通る
  |             |              |------------->|
  |  TFA 2001   |              |              |  delivery report が届いてから
  |<---------------------------|              |
```

- **切り替えるのはサービスセンタで、Diameter の経路ではありません。** TFR は Destination-Host でインスタンスを指定します (TS 29.338 6.3.1.2)。宛先のノードが決まっている要求なので、Diameter のエージェントはほかのサーバーへ転送できず、宛先が使えなければ DIAMETER_UNABLE_TO_DELIVER を返します (RFC 6733 5.5.4)。ほかのインスタンスを選べるのは、要求の送信元だけです。
- **サービスセンタとの接続が無いインスタンス**、つまり止まっているインスタンスも、同じように候補から除きます。そのインスタンスへは TFR を送りません。
- **応答が無かった TFR は、ほかのインスタンスへ送りません。** 最初のインスタンスがすでに配達していると、UE に 2 回届くためです。サービスセンタはショートメッセージを保持し、次の再送で送ります。
- **HSS は、問い合わせをまず、利用者について登録したインスタンスに転送します。** これは、利用者がショートメッセージを受信できるかどうかが変わって登録が更新されるまで続きます (TS 24.341 5.3.3.2)。運用から外したインスタンスは DIAMETER_TOO_BUSY で応答し、HSS はほかのインスタンスに転送します (`internal/ipsmgw/chain_test.go` の `TestShortMessageForAShutDownIPSMGWGoesThroughAnother`)。

この網は IP-SM-GW を 1 台で動かしているので、HSS にもサービスセンタにも、ほかに試すインスタンスがありません。SRA は DIAMETER_TOO_BUSY になり、IP-SM-GW を運用から外しているあいだ、利用者へのショートメッセージは次の再送を待ちます。2 台で動かす場合の動作は、`internal/ipsmgw/chain_test.go` の `TestShortMessageForAShutDownIPSMGWGoesThroughAnother` が確かめています。

3. 同じ要求に `UNLOCKED` を入れて戻し、ショートメッセージをもう一度送ります。

   ```sh
   docker compose exec ipsmgw sh -c '
   body="{\"administrative_state\":\"UNLOCKED\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/ipsmgw/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   docker compose run --rm ue sms +12025550102 "Back on duty?"
   ```

   IP-SM-GW は 202 を返し、submit report が戻ります。ここでは UE 2 を動かしていないので、配達そのものは[失敗するとき](#失敗するとき)のとおりに終わります。

Wireshark では `sip.Status-Code == 503 && ip.src == 172.28.0.70` で IP-SM-GW の 503 が見られます。PUT の要求はコンテナのループバックを通るので、キャプチャには入りません。

管理上の状態はノードのプロセスにあります。再起動したノードは `UNLOCKED` です。`scripts/e2e-maintenance-sms.sh` がこの手順を実行し、キャプチャを確かめます。

## サービスセンタを運用から外す

サービスセンタは、保持しているショートメッセージと、次に配達を試みる時刻を、宛先ごとに保存先に書き込みます。どのインスタンスもショートメッセージを受け付けられ、どのインスタンスも配達できます。商用の網では、複数のサービスセンタが 1 つの保存先を共有し、serving node はそのすべてと Diameter の接続を開きます。1 つのインスタンスが宛先を占有するのは、配達を試みているあいだだけです。そのあいだ、インスタンスは宛先のリースを取得していて、インスタンスが止まればリースは期限切れになります。そのため、運用から外したインスタンスが最後まで処理するのは、すでに始めた配達の試行だけです。ほかの処理は、保存先を通して運用中のインスタンスが引き継ぎます。

サービスセンタは、応答を使ってショートメッセージをほかのインスタンスへ送らせることができません。IP-SM-GW の OFR にはサービスセンタの realm だけが入り、Destination-Host は入りません (TS 29.338 6.3.1.1)。ほかのノードへの送信を促す応答の DIAMETER_TOO_BUSY は、特定のサーバーを指定した要求にしか使えません (RFC 6733 7.1.3)。TS 29.338 6.2.1.1 が応答に定める失敗の原因は、ショートメッセージそのものを拒否するものです。「Service Centre congestion」は UE に RP-Cause 42 (congestion) として届き (TS 24.011 Table 8.4)、ショートメッセージはほかのインスタンスへ送られません。そこでサービスセンタは、HSS と同じく、Diameter の接続を閉じて運用から外れます ([HSS を運用から外す](registration.md#hss-を運用から外す))。

サービスセンタのノードも、ポート 8085 で同じ保守用の API を提供します。ポートは `deploy/compose/sc.yaml` の `maintenance` の節で設定し、Prometheus が指標を収集するポートと同じです。要求はサービスセンタのコンテナの中から送ります。

1. サービスセンタを shut down します。

   ```sh
   docker compose exec sc sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/sc/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   処理中のものが無ければ、すぐに `LOCKED` になります (X.731 7.1.3.3)。ここまでの手順が終わっていれば、処理中のものはありません。

   ```json
   {"role":"sc","administrative_state":"LOCKED","operational_state":"ENABLED","users":0}
   ```

   `users` は、サービスセンタが応答している途中の OFR と ALR (応答を送信するまで) と、リースを取得している宛先 (配達の試行が終わるまで) の数です。試行には、経路の問い合わせ、TFR、失敗したときの HSS への報告が入ります。IP-SM-GW は、UE から delivery report が届くか、delivery report を待つ時間が過ぎるまで TFR に応答しないので、1 回の試行が 1 分以上かかることもあります。保持しているだけのショートメッセージは数えません。保存先にあり、どのインスタンスでも配達できるためです。`operational_state` は、サービスセンタが S6c の要求を送れる HSS があるあいだは `ENABLED` で、無ければ `DISABLED` です。HSS が無いと、ショートメッセージの宛先を確かめることも、宛先を担当するノードを調べることもできないためです。運用中なのに、ノードが Diameter の接続を受け付けていないときも `DISABLED` になります。

2. UE 1 からショートメッセージを送ります。

   ```sh
   docker compose run --rm ue sms +12025550102 "Is the Service Centre in?"
   ```

   UE 1 は登録し、`ue sms` は `the SC refused the short message: RP-Cause 41, TP-FCS 0x0` で終わります。

```text
 UE 1      CSCF      IP-SM-GW     SC
  |          |          |  DPR、Disconnect-Cause は REBOOTING
  |          |          |<---------|  処理中のものが無い shut down
  |          |          |  DPA     |
  |          |          |--------->|  接続が閉じる
  |          |          |  Tc ごとの新しい接続は拒否される
  |          |          |----x     |
  |  MESSAGE |          |          |  SMS-SUBMIT を含む RP-DATA
  |--------->|--------->|          |
  |  202     |  202     |          |
  |<---------|<---------|          |  サービスセンタへの接続が無いので OFR は送らない
  |  MESSAGE |          |          |  RP-Cause 41 の RP-ERROR
  |<---------|<---------|          |
```

- **サービスセンタは、serving node が開いた接続をそれぞれ閉じます。** `Disconnect-Cause` を `REBOOTING` にした Disconnect-Peer-Request (DPR) を送り、Disconnect-Peer-Answer (DPA) が返ると接続が閉じます (RFC 6733 5.4)。shut down のあと、ノードは Diameter のポートを閉じています。IP-SM-GW は Tc (30 秒、RFC 6733 2.1) ごとに再接続を試みますが、TCP の接続が拒否されます。`REBOOTING` は、IP-SM-GW が再接続を試みてよいことを示す原因です (5.4.3)。
- **IP-SM-GW は、接続しているほかのサービスセンタのインスタンスへ OFR を送ります。** この網は 1 台なので送信先が無く、IP-SM-GW は RP-Cause 41 (temporary failure) の RP-ERROR を UE に返します (TS 24.011 Table 8.4)。サービスセンタに接続できないときに返す原因です。これを受けた UE は、あとでショートメッセージを送り直せます。IP-SM-GW は運用中なので、MESSAGE には 202 が返ります。
- **HSS との接続は残ります。** サービスセンタが自分で開いた接続で、HSS はこの接続でサービスセンタに ALR を送ります。運用から外れたサービスセンタに ALR が届くと、そのサービスセンタは、その利用者宛ての配達をすぐに試みるよう保存先に書き込み、運用中のインスタンスが配達します。

`SHUTTINGDOWN` のあいだ、サービスセンタは処理中のものを続け、新しい配達の試行は始めません。

- **既存の接続は維持します。** その接続で OFR が届けば、通常どおり受け付けます。ショートメッセージを保存先に書き込み、submit report を付けて応答します。配達は運用中のインスタンスが担当します。
- **始めた試行は最後まで続けます。** そのあとは、同じ宛先の次のショートメッセージも、ほかの宛先のショートメッセージも、このインスタンスは配達しません。再送の時刻になった宛先、有効期間が切れた宛先、ALR を受けた宛先は、運用中のインスタンスが処理するまで保存先に残ります。

処理中のものがすべて終わると `LOCKED` になり、手順 2 のように接続を閉じます。lock したときと、要求の `timeout_seconds` が過ぎたときは、すぐに接続を閉じます。そのとき応答を待っている TFR には応答が返りません。サービスセンタはこれを一時的な失敗とみなし (TS 23.040 Table 1)、ショートメッセージを次の再送まで保持します。IP-SM-GW がすでに配達していれば、受信者は同じショートメッセージを 2 回受け取ります。

停止したインスタンスには、HSS との接続もありません。そのとき HSS は、`hosts` でその SC のアドレスに設定した次のインスタンスへ ALR を送り、そのインスタンスが配達します (`internal/ipsmgw/chain_test.go` の `TestAnotherSCDeliversWhatItHoldsWhenTheHSSAlertsIt`)。HSS の代わりに Diameter のエージェントが次のインスタンスへ転送することはできません。ALR は Destination-Host でインスタンスを指定し、エージェントは宛先のノードが決まっている要求をほかのサーバーへ転送しないためです (RFC 6733 5.5.4)。

この網のサービスセンタは 1 台なので、運用から外れているあいだに受け付けたショートメッセージは、運用に戻すまで配達されません。

3. 同じ要求に `UNLOCKED` を入れて戻します。

   ```sh
   docker compose exec sc sh -c '
   body="{\"administrative_state\":\"UNLOCKED\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/sc/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   ノードは Diameter のポートを開き、IP-SM-GW は 30 秒以内の次の試行で接続します。

4. IP-SM-GW がサービスセンタに再接続するまで待ちます。

   ```sh
   docker compose logs --no-color ipsmgw | grep '"peer":"sc.ims.mnc001.mcc001.3gppnetwork.org"' | grep '"to":"I-Open'
   ```

   unlock する前より 1 行増えていれば、接続はまた `I-Open` になっています。その前に送ると、IP-SM-GW にはまだ接続しているサービスセンタが無く、手順 2 と同じく RP-Cause 41 が返ります。

5. ショートメッセージをもう一度送ります。

   ```sh
   docker compose run --rm ue sms +12025550102 "Is the Service Centre back?"
   ```

   submit report は RP-ACK になります。ここでは UE 2 を動かしていないので、配達そのものは[失敗するとき](#失敗するとき)のとおりに終わります。

Wireshark では `diameter.cmd.code == 282 && ip.src == 172.28.0.71` でサービスセンタの DPR が見られます。PUT の要求はコンテナのループバックを通るので、キャプチャには入りません。

管理上の状態はノードのプロセスにあります。再起動したノードは `UNLOCKED` です。`scripts/e2e-maintenance-sms.sh` がこの手順を実行し、キャプチャを確かめます。

## ボディを読む

MESSAGE のボディはバイナリです。TS 24.341 では、UE はオクテットをそのまま送ります。次は手順 1 の MESSAGE のボディで、UE シミュレータが `internal/sms` で作ったものです。ラボでは、MESSAGE の詳細の「Body (hex)」に同じオクテットが表示されます。

```text
00 00 00 07 91 21 20 55 05 01 f0 23 21 00 0b 91 21 20 55 05 01 f2 00 00 19 c8 32 9b fd 06 55 8b 2d 21 0b
44 47 a7 e7 a0 f4 1c 54 2d b6 82 2e
```

### 中継層 (RP)

TS 24.011 7.3.1.2 の Table 7.5 と、8.2 です。

| オクテット | フィールド | 値 |
| --- | --- | --- |
| `00` | RP-MTI (8.2.2)、下位 3 ビット | 0。端末から網への RP-DATA。1 は網からの RP-DATA、2 と 3 は RP-ACK、4 と 5 は RP-ERROR、6 は RP-SMMA。 |
| `00` | RP-MR (8.2.3) | 0。応答の RP-ACK や RP-ERROR にも同じ値が入る。 |
| `00` | RP-OA の長さ (8.2.5.1) | 0。端末からの RP-DATA では発信元のアドレスは空。 |
| `07` | RP-DA の長さ (8.2.5.2) | このあとに 7 **オクテット**続く。 |
| `91` | アドレスの種別 | 拡張ビット 1、番号の種別 001 (国際番号)、番号計画 0001 (E.164)。 |
| `21 20 55 05 01 f0` | RP-DA の数字 | 1 オクテットに 2 桁ずつ、下位の 4 ビットに先の桁を入れる。桁数が奇数なら、最後の上位 4 ビットを `f` で埋める。1 2 0 2 5 5 5 0 1 0 0 で、SC の `+12025550100`。 |
| `23` | RP-User-Data の長さ (8.2.5.3) | このあとに 35 オクテット続く。これが TPDU。 |

RP-ACK と RP-ERROR では RP-User-Data は省略できる要素なので、長さの前に要素の識別子 `41` も付きます。

### 転送層 (TP) の SMS-SUBMIT

TS 23.040 9.2.2.2 と 9.2.3 です。

| オクテット | フィールド | 値 |
| --- | --- | --- |
| `21` | 1 オクテット目 | `0010 0001`。TP-MTI 01 (ビット 1-0、SMS-SUBMIT、9.2.3.1)、TP-RD 0 (ビット 2)、TP-VPF 00 (ビット 4-3、有効期間なし、9.2.3.3)、TP-SRR 1 (ビット 5、status report を要求、9.2.3.5)、TP-UDHI 0 (ビット 6、ヘッダなし)、TP-RP 0 (ビット 7)。 |
| `00` | TP-MR (9.2.3.6) | 0。status report にも同じ値が入る。 |
| `0b` | TP-DA の長さ (9.1.2.5) | 11 **桁** (半オクテットの数)。 |
| `91` | アドレスの種別 | 国際番号、E.164。 |
| `21 20 55 05 01 f2` | TP-DA の数字 | 受信者の `+12025550102`。 |
| `00` | TP-PID (9.2.3.9) | 0。普通のショートメッセージ。 |
| `00` | TP-DCS (9.2.3.10) | 0。GSM 7 ビットの既定のアルファベット (TS 23.038 4)。 |
| `19` | TP-UDL (9.2.3.16) | 25 **セプテット**。25 文字。 |
| `c8 32 9b fd 06 55 ... b6 82 2e` | TP-UD | 7 ビットの文字を詰めて 22 オクテットにした本文。 |

2 つのアドレスは、どちらも 11 桁の番号を同じ形式で符号化していますが、長さの値は違います。RP は長さのあとに続くオクテットの数を、アドレスの種別も含めて数え (7)、TP は桁の数を数えます (11)。ショートメッセージを手で組み立てるときに間違えやすいところです。

TP-MTI も向きによって意味が変わります。01 は端末からなら SMS-SUBMIT、網からなら SMS-SUBMIT-REPORT です。00 は網からなら SMS-DELIVER、端末からなら SMS-DELIVER-REPORT です。10 は SMS-STATUS-REPORT です (9.2.3.1)。どれなのかは TPDU を包む RP のメッセージで分かります。

### GSM 7 ビットの詰め方と UCS2

GSM 7 ビットの既定のアルファベットには、7 ビットの文字が 128 個あります (TS 23.038 6.2.1)。「Hello UE-B, this is UE-A.」の文字は ASCII と同じ値ですが、すべての文字がそうではありません。たとえば `@` は 0x00 です。セプテットは下位のビットから順にオクテットへ詰めます (TS 23.038 6.1.2.1.1)。

```text
H = 100 1000, e = 110 0101, l = 110 1100, ...
octet 1: lowest bit of 'e' (1), then 'H' (1001000)          = 1100 1000 = c8
octet 2: lowest 2 bits of 'l' (00), then rest of 'e' (110010) = 0011 0010 = 32
```

25 セプテットは 175 ビットなので、22 オクテットに収まります。160 文字が TP-UD の 140 オクテットに入るのはこのためです。

日本語のように、アルファベットに無い文字を含む本文は UCS2 で送ります。TP-DCS は 0x08 で、1 文字が上位のオクテットから並ぶ 2 オクテットになり、TP-UDL はオクテットの数を数えます (9.2.3.16)。スクリプトで UE 2 が送る `こんにちは、UE-A さん` は、TP-DCS が `08`、TP-UDL が `1a` (26 オクテット)、TP-UD が `30 53 30 93 30 6b 30 61 30 6f 30 01 00 55 00 45 00 2d 00 41 00 20 30 55 30 93` です。70 文字まで入ります。

### Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `gsm_a.rp.msg_type == 0x00` | UE からの RP-DATA。UE が送ったショートメッセージ。UE へのものは `0x01`、RP-ACK は `0x02` と `0x03`、RP-ERROR は `0x04` と `0x05`。 |
| `gsm_a.rp.cause` | RP-Cause を持つ RP-ERROR。 |
| `gsm_sms.tp-mti == 2` | SMS-STATUS-REPORT。`gsm_sms.tp-mti == 1` は、前に説明したとおり SMS-SUBMIT と SMS-SUBMIT-REPORT の両方に一致する。 |
| `gsm_sms.tp-da == "12025550102"` | その番号に宛てたショートメッセージ。`gsm_sms.tp-oa` は SMS-DELIVER の送信者、`gsm_sms.tp-ra` は status report の受信者。 |
| `gsm_sms.sms_text contains "Hello"` | 本文。GSM 7 ビットも UCS2 もデコードしたうえで調べる。 |
| `gsm_sms.tp-srr == 1` | status report を要求した SMS-SUBMIT。 |
| `gsm_sms.tp-fcs` | TP-Failure-Cause を持つ報告。 |
| `sip.In-Reply-To` | submit report と delivery report。 |
| `sip.Accept-Contact` | IP-SM-GW が送る MESSAGE。 |
| `diameter.applicationId == 16777313` | IP-SM-GW とサービスセンタのあいだの SGd。ショートメッセージを運ぶ。`16777312` はサービスセンタと HSS のあいだの S6c (TS 29.338 4.8)。IP-SM-GW から HSS への Ready-For-SM も S6c のアプリケーション ID を使う。 |
| `diameter.cmd.code == 16777214` | IP-SM-GW が、利用者がショートメッセージを再び受け取れるようになったことを HSS に伝える Ready-For-SM と、その応答。このプロジェクト独自のコマンドなので、Wireshark は `Unknown` と表示し、`diameter.cmd.code.unknown` の警告を付ける。`diameter.Alert-Reason == 1` で、メモリに空きができたという通知だけが見つかる。 |
| `diameter.cmd.code == 8388646` | サービスセンタが serving node へ転送するショートメッセージ (TFR) と、配達の結果を伝える応答 (TFA)。`8388645` は UE が送ったショートメッセージの組 (OFR、OFA)、`8388647` は経路の問い合わせ (SRR、SRA)、`8388649` は配達の報告 (RDR、RDA)、`8388648` は利用者が再び受け取れるようになったことの通知 (ALR、ALA)。 |
| `diameter.Route-Record` | HSS が IP-SM-GW に転送した経路の問い合わせ。最初に送信した SC の名前が入る。 |
| `diameter.SM-Delivery-Cause == 2` | ショートメッセージが届いたという報告 (SUCCESSFUL_TRANSFER)。`1` は受信者が不在だったこと (ABSENT_USER)、`0` はメモリが足りなかったこと (UE_MEMORY_CAPACITY_EXCEEDED)。 |
| `diameter.cmd.code == 8388649 && ip.src == 172.28.0.70` | IP-SM-GW が送る配達の報告。HSS はこれに従う。サービスセンタの報告 (`ip.src == 172.28.0.71`) には、HSS は応答するが中身は無視する。 |

`scripts/e2e-sms.sh` は、この表のフィルタをすべて、このシナリオのキャプチャに適用します。フレームが 1 つも見つからないフィルタがあれば、試験は失敗します。

## コードの場所

| パッケージ、ファイル | 内容 |
| --- | --- |
| `internal/sms` | ボディ。`rp.go` (TS 24.011)、`tp.go` (TS 23.040)、`text.go` (TS 23.038)、`address.go` (2 種類のアドレスのフィールド)。 |
| `internal/ifc` | 初期フィルタ条件と、要求がそれに一致するかの判定 (TS 29.228 Annex B、E、F)。 |
| `internal/cx/userdata.go`、`internal/hss/profile.go` | 条件を含むユーザープロファイルと、HSS のスタブが `{msisdn}` を埋めるところ。 |
| `internal/sh`、`internal/hss/sh.go` | Sh のメッセージと Sh-Data、IP-SM-GW が使うクライアント、HSS の側。 |
| `internal/scscf/services.go` | S-CSCF が条件を評価し、ODI を付け、DefaultHandling に従うところ。 |
| `internal/scscf/thirdparty.go` | 第三者 REGISTER。 |
| `internal/scscf/callerprefs.go` | Accept-Contact の照合 (RFC 3841)。 |
| `internal/ipsmgw` | IP-SM-GW。ファイルごとの中身は次の行にある。 |
| `internal/ipsmgw/ipsmgw.go` | 第三者 REGISTER。 |
| `internal/ipsmgw/regevent.go` | reg イベントの購読、PUR、UE に再び到達できるようになったときの Ready-For-SM。 |
| `internal/ipsmgw/message.go` | UE からの MESSAGE と、RP-SMMA を受けたときの Ready-For-SM。 |
| `internal/ipsmgw/deliver.go` | UE への MESSAGE。 |
| `internal/ipsmgw/servicecentre.go` | SC との境界。 |
| `internal/ipsmgw/routing.go` | HSS が転送してくる経路の問い合わせへの応答と、MT Correlation ID。 |
| `internal/ipsmgw/sgd.go` | サービスセンタが SGd で送ってくるショートメッセージの処理と、その配達の結果の HSS への報告。 |
| `internal/ipsmgw/store.go` | 配達の途中の状態。 |
| `internal/smsc` | サービスセンタ。`submit.go` (serving node から来たショートメッセージ)、`deliver.go` (経路の問い合わせ、配達、再送)、`alert.go` (HSS からの ALR)、`store.go` (宛先ごとに保持しているショートメッセージ)、`maintenance.go` (ノードの保守用の API に返す状態と、運用から外れているあいだの処理)。 |
| `internal/sgd`、`internal/hss/s6c.go` | SGd と S6c のメッセージ、そのクライアント、HSS 側の S6c。HSS 側は経路の問い合わせを IP-SM-GW に転送し、配達の報告は IP-SM-GW のものに従い、IP-SM-GW を通った配達についてのサービスセンタの報告には従わない。Ready-For-SM は `internal/sgd/readyforsm.go` にある。 |
| `internal/diameter/forward.go` | Diameter のプロキシとして要求を転送するノードが、要求に加える処理。Route-Record、宛先、ループ、応答の Hop-by-Hop Identifier。 |
| `cmd/ims/sc.go` | `sc` の役割がサービスセンタを Diameter のノードにつなぐところと、運用から外れているあいだ、ノードの Diameter のポートを閉じるところ。 |
| `internal/ipsmgw/smsiwmsc.go` | IP-SM-GW が SGd でサービスセンタにショートメッセージを渡すところ。 |
| `internal/sc` | SC のスタブ。サービスセンタのノードを設定していない IP-SM-GW が代わりに使う。 |
| `internal/ue/sms.go` | SM-over-IP sender と receiver としての UE。 |
| `internal/lab/sms.go` | ラボが詳細の表示のためにショートメッセージをデコードするところ。 |
| `internal/ipsmgw/network_test.go`、`internal/ue/sms_ims_test.go` | 流れの全体を 1 つのプロセスで動かす試験。上の失敗の場合も含む。 |
| `internal/ipsmgw/chain_test.go` | IP-SM-GW、サービスセンタ、HSS を 1 つのプロセスで、実際の Diameter の接続でつないで動かす試験。すぐに成功する配達、保持したあと HSS の通知を受けて成功する配達、メモリに空きができた通知が失われたときの再送を確かめる。UE に再び到達できるようになったことは、ショートメッセージ、再登録、メモリに空きができた通知のそれぞれで伝える。 |

## このプロジェクトで簡略化していること

各項目には、コードに `SIMPLIFIED:` のコメントがあります。`grep -rn "SIMPLIFIED:" internal cmd` ですべてを一覧できます。いくつかは登録と通話の手順書にも載っています。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| IP-SM-GW、TS 24.229 5.7.1.1 と 5.7.3 | 第三者 REGISTER の icid-value と orig-ioi も、IP-SM-GW が自分で送る要求への応答の term-ioi も保存しない。 | どれも IP-SM-GW が課金の記録に使う値で、このプロジェクトのノードは課金の記録を作らない。 |
| IP-SM-GW、RFC 6665 4.1.2.4 | Timer N は、SUBSCRIBE を送ったインスタンスの中で動く。そのインスタンスが Timer N の切れる前に止まると、NOTIFY の来なかった購読は、期限が切れるか、次の第三者 REGISTER が置き換えるか更新するまで残る。 | ほかのインスタンスがタイマーを引き継ぐには、期限で検索できる索引が保存先に必要なため。S-CSCF は、受け付けた SUBSCRIBE のすべてに、すぐ NOTIFY を送る。 |
| IP-SM-GW、TS 24.341 5.3.3.2 | service-info に MSISDN が無いとき、PUR では利用者をパブリックユーザ識別子で示す。UE の REGISTER の IMSI は使わない。 | IMSI は message/sip のボディに入った UE の REGISTER から取るが、S-CSCF はそのボディを送らない。Sh はパブリックユーザ識別子も受け付ける (TS 29.328 Table 7.6.1)。 |
| IP-SM-GW、TS 24.341 5.3.3.4.1 | In-Reply-To の無い delivery report は破棄する。 | TS 24.341 5.3.2.4 は UE に In-Reply-To を付けさせている。RP-MR だけで配達を探すには、Store に 2 つ目のキーが必要になる。 |
| IP-SM-GW、TS 23.204 6.4 の手順 5 と 6.5a | ドメインを選ばない。IMS だけに配達し、失敗したら CS や PS のドメインを試さずにそのまま報告する。 | このプロジェクトには IP-SM-GW から呼べる MSC、SGSN、MME、SMSF が無く、次に試すドメインが無い。 |
| IP-SM-GW、TS 23.204 6.5a の手順 18 と 6.5b の手順 2 | 配達に失敗したあと、UE にトランスポート層 (IP) で再び到達できるようになったときの 1 回限りの通知を、HSS に要求しない。この通知は、MME、SGSN、AMF が HSS に伝えたことを HSS が送るもの。TS 29.328 には、AS が UE reachability for IP の通知を要求する手順がある (6.1.3、7.6.17)。 | このプロジェクトには、UE にトランスポート層で到達できるようになったことを HSS に伝えるノードが無いので、通知は送られない。IMS で UE に再び到達できるようになったことは、登録状態の購読と、利用者からの要求で分かる。 |
| IP-SM-GW、TS 29.338 Table 5.2.3.1-1 と TS 23.040 3.2.6 | 受信者が不在だったという HSS への報告に `Absent-User-Diagnostic-SM` を入れない。そのため HSS には、UE が不在だった理由が記録されない。 | IP-SM-GW に分かるのは配達の結果だけで、UE が不在だった理由は分からない。その理由を使うノードもこのプロジェクトに無い。 |
| IP-SM-GW、TS 29.338 Table 6.2.2.1/2 | SGd で届いたショートメッセージへの応答に SMS-DELIVER-REPORT を入れない。 | IP-SM-GW が保存するのは配達の結果だけで、report そのものではない。report が、TFR に応答するインスタンスとは別のインスタンスに届くことがあるためである。この要素は任意で、結果コードと失敗の理由が同じことを伝える。 |
| IP-SM-GW、ITU-T X.731 8.1.1.3 | `LOCKED` は利用者へのサービスの提供を禁止するが、`LOCKED` の IP-SM-GW も、`SHUTTINGDOWN` のときと同じように処理中のものを続け、破棄しない。 | shut down では、最後の処理が終わってから `LOCKED` になるので、処理中のものがあるまま `LOCKED` になるのは、ショートメッセージや配達を処理しているあいだに lock したときだけ。処理中のものを破棄しても、配達は網から無くならない。配達とその報告を待つ時間は保存先にあるため。IP-SM-GW が配達の報告を拒否すると、その配達は待つ時間が過ぎるまで残り、UE がショートメッセージを受け取っていても、SC には失敗が伝わる。 |
| IP-SM-GW、TS 29.338 Table 6.2.1.1/1 | IP-SM-GW が SGd でサービスセンタに渡すショートメッセージは、送信者を MSISDN だけで示す。登録のときに読んだ IMSI は入れない。 | サービスセンタとの境界は、送信者を E.164 の番号で渡す。SMS-DELIVER の発信元のアドレスに必要なのがその番号だからである。この要求の IMSI を読むノードは、このプロジェクトには無い。 |
| SC、TS 23.204 6.3 と 6.4、TS 23.040 3.2.1 と 3.2.6 | SC のスタブは、SGd と S6c にも MAP にも対応せず、IMS と CS や PS のドメインを選ばず、ショートメッセージを蓄積して再送することもしない。すぐに配達できないショートメッセージは破棄し、そのことを status report で伝える。message waiting data も使わず、有効期間も読まない。このスタブを使うのは、サービスセンタを設定していない IP-SM-GW である。 | IMS を 1 つのプロセスの中で動かす試験で、スタブがサービスセンタの代わりをする。この網の `sc` のノードは、SGd と S6c での配達、蓄積と再送、有効期間の処理をする。ドメインの選択はしない。 |
| SC、TS 23.204 6.4 の手順 3 | スタブでは、経路の情報の問い合わせ (SRI for SM や S6c) の代わりに、番号に対応するパブリックユーザ識別子を Sh で読む。 | スタブが扱う利用者は IMS の利用者だけである。`sc` のノードは問い合わせ自体を行う。 |
| SGd と S6c、TS 29.338 4.6 | この 2 つのインタフェースは、このプロジェクトのほかの Diameter 接続と同じく TCP で動かす。条項が求める SCTP は使わない。 | RFC 6733 2.1 は、基本プロトコルをどちらで運んでもよいとしている。TCP はこのプロジェクトのコンテナを動かすどのマシンでも使えるが、SCTP はそうではない。 |
| SC、TS 29.338 5.3.3.5 | サービスセンタがショートメッセージを受け付ける前に、その番号を持つ利用者がいるかを確かめる経路の問い合わせには、`SM-Delivery-Not-Intended` を入れない。そのため HSS は、配達のための問い合わせと同じように処理する。 | この要素で動きを変えるノードはこのプロジェクトに無く、この確認は配達と同じ応答を求めている。 |
| SC、TS 29.338 5.2.3.2 | 受信者に届かなかった配達と、受信者のメモリに空きが無かった配達を、サービスセンタはすべて報告する。経路の問い合わせへの応答で、サービスセンタのアドレスとその失敗のフラグが HSS にすでに記録されていると分かったときも報告する。 | そうした報告で HSS の状態は変わらない。IP-SM-GW を通した配達の失敗を示すフラグ (UNRI) に対応するビットは、その応答に無い。 |
| SC、RFC 6733 3 と 5.5.4 | 応答の来なかった TFR を、T フラグを立て、同じ End-to-End Identifier のまま再送することはしない。そうした再送なら、IP-SM-GW は最初の配達の結果で応答する。次の試行は新しい TFR なので、IP-SM-GW がショートメッセージを配達していて応答だけが失われたときは、受信者に 2 度届く。 | 配達の試行は毎回、そのときに受信者のキューのリースを取得したインスタンスが、新しい要求で行う。再送するには、要求とその識別子もキューと一緒に保存しなければならない。 |
| SC、RFC 6733 3 | 最初に受けたインスタンスが応答を保存できなかった OFR が再送されると、SC congestion で拒否する。そのインスタンスが止まったときや、保存先への書き込みに失敗したときである。サービスセンタがそのショートメッセージをすでに保持していることもあり、そのとき UE が再送すると 2 度配達される。 | 再送を受けたインスタンスがショートメッセージの処理を安全に引き継ぐには、OFR の記録と受信者のキューを 1 回の操作で更新しなければならない。保存先は 1 回に 1 つの項目しか更新できず、配達したショートメッセージはキューに残らない。そのため、配達済みのショートメッセージと、キューに入らなかったショートメッセージを区別できない。 |
| SC、TS 23.040 8.1.1 | 1 つ目の serving node で失敗し、2 つ目で成功した配達では、1 つ目のノードでの不在を HSS に伝えない。HSS で受信者のフラグが立っていれば成功だけを報告し、立っていなければ何も報告しない。 | このプロジェクトの HSS が返す serving node は 1 つなので、2 つ目の serving node で配達することは無い。 |
| SC、TS 23.040 6.2 の 3 番目の項目、9.2.3.6、9.2.3.25 | サービスセンタは、TP-RD を立てて繰り返された SMS-SUBMIT を拒否せず、TP-PID が置き換えの種類 (9.2.3.9) のメッセージがあとから来ても、保持しているショートメッセージを置き換えない。SMS-SUBMIT は、どれもそれぞれ別のショートメッセージになる。そのため、RP-ACK が失われて UE が再送すると、同じショートメッセージが 2 度届くことがある。 | このプロジェクトの UE は、TP-RD も置き換えの種類も使わない。 |
| SC、TS 23.040 3.2.7 | ALR を受けたサービスセンタは、ALR に入っている MSISDN (利用者の MSISDN-Alert) で、待っているショートメッセージを探す。 | このプロジェクトの利用者はどれも番号が 1 つだけなので、キューが別になる 2 つ目の番号は無い。 |
| SMS、TS 23.040 9.1.2.5 | 送信者の名前のような英数字のアドレス (番号の種別 101) は拒否する。 | サービスセンタは E.164 の番号しか使わない。ほかの種別のアドレスを解釈するための番号計画が無いためである。 |
| SMS、TS 23.040 9.2.2.4 | SMS-COMMAND は拒否する。 | サービスセンタが保持しているメッセージについて問い合わせるもので、このプロジェクトの UE は送らない。 |
| SMS、TS 23.040 9.2.3.12.2 と 9.2.3.12.3 | 「有効期間なし」と相対形式だけを読み書きし、絶対形式と拡張形式は拒否する。TS 23.040 9.2.3.3 はこれを認めている。 | このプロジェクトの UE は有効期間を指定しないので、サービスセンタはどのショートメッセージも、既定の 72 時間を上限として保持する。 |
| SMS、TS 23.040 9.2.3.24.1 | 連結 SMS は扱わない。1 通に収まらない本文は拒否する。 | このプロジェクトはショートメッセージを 1 通ずつ送る。 |
| SMS、TS 23.040 9.2.3.24 と TS 23.042 | 各国語の文字表 (TS 23.038 6.2.1.2) などの User-Data-Header と、圧縮した本文はデコードしない。 | このプロジェクトではどれも送らない。 |
| UE、TS 24.011 6.3.3.1 | UE は、メモリに空きができたことの通知 (RP-SMMA) を 1 度だけ送る。RP-ACK を待つタイマー TR1M も、満了すると携帯電話が新しい RP-MR で通知を再送するタイマー TRAM も起動しない。そのため、応答が返らなかった通知は、UE に未完了のまま残る。続きは[UE が未完了の通知を消す条件](#ue-が未完了の通知を消す条件)。 | 次の通知は、制御 API の `POST /sms-memory/notify` で送る。これが、タイマーの満了による再送の代わりになる。 |
| UE、RFC 3428 7 | ショートメッセージだけを受け付け、text/plain を含むほかのボディの MESSAGE には 415 (Unsupported Media Type) を返す。 | シミュレータは SMS over IP の UE で、インスタントメッセージのクライアントではない。 |
| UE、TS 23.040 9.2.3.12 と 9.2.3.24 | SMS-SUBMIT では有効期間を指定せず、User-Data-Header の無い 1 通のショートメッセージだけを送る。 | サービスセンタは既定の有効期間である 72 時間を上限として保持する。 |
| UE、TS 24.011 9.3.2 | RP-MR が RP-DATA と違う報告は破棄する。端末なら送る cause 81 の RP-ERROR は送らない。 | IP で運ぶ場合は、それを送る接続が無い。 |
| UE、TS 23.040 9.2.3.14 | status report の TP-RA が国際形式のときだけ、送ったショートメッセージと照らし合わせる。ほかの形式の TP-RA は、別の受信者のものとして扱う。 | UE には、国際番号に直すための国番号が設定されていない。この網の SC は、受け取った TP-DA をそのまま TP-RA に入れる。 |
| Sh、TS 29.328 6.1.3 と 6.1.4 | 通知の購読 (SNR/SNA、PNR/PNA、コマンド 308 と 309) は無い。 | IP-SM-GW が Sh を使うのは、自分を登録するときと利用者を調べるときだけである。MMTel AS は初期の要求ごとに Repository Data を読み、コピーを保持しない。TS 29.364 8.1 はそのような AS に購読を推奨している。 |
| Sh、TS 29.328 7.1.3 | External-Identifier は無い。 | マシン型の通信に使うもので、このプロジェクトでは扱わない。 |
| Sh、TS 29.328 Annex D | Sh-Data には PublicIdentifiers (IMSPublicIdentity、MSISDN) と RepositoryData、Sh-IMS-Data の SCSCFName と SMSRegistrationInfo だけがある。 | 残りは、使う役割ができたときに加える。 |
| Sh、TS 29.328 7.6.16 | SMSRegistrationInfo に SCAddress と、SBI に対応しているかの表示が無い。 | HSS は IP-SM-GW にサービスセンタのアドレスを渡さず、IP-SM-GW は SC に Diameter だけで届く。 |
| HSS、TS 29.338 5.3.1.2 | ホーム網のサービスセンタへの通知は、サービスセンタがこの HSS のインスタンスに対して開いた接続で送る。Diameter のエージェントが名前でルーティングする構成ではない。サービスセンタが接続していないインスタンスは通知を送らない。 | HSS から S-CSCF への要求も同じ方法で送る。ホーム網の中では、HSS とそこへ接続するノードのあいだに Diameter のエージェントを置いていない。アドレスは message waiting data に残るので、利用者に再び到達できるようになったとき、その通知を受けたインスタンスが ALR を送る。 |
| IP-SM-GW と HSS、TS 23.040 3.2.6 の項目 2c と 2f、TS 23.204 6.5b の手順 2d と 6.6 の手順 3、TS 29.002 12.4.1 | UE に再び到達できるようになったことと、メモリに空きができたことの 2 つの通知は、S6c の Ready-For-SM で運ぶ。このプロジェクトが独自に決めたコマンドで、コマンドコードは実験用の 16777214 である。実際の網は、どちらの通知も MAP の READY_FOR_SM で運ぶ。続きは[Ready-For-SM が利用者と理由を示す方法](#ready-for-sm-が利用者と理由を示す方法)。 | このプロジェクトは MAP を実装していない。S6c にも Sh にも、どちらの通知のコマンドも無い。実験用のコードなので、TS 29.338 のコマンドと混同されない (RFC 6733 11.2.1)。Wireshark は知らないコマンドとして警告を表示し、このコマンドに対応していない HSS は DIAMETER_COMMAND_UNSUPPORTED で応答する。 |
| HSS、TS 23.040 3.2.6 の項目 1a と 1b | 利用者が不在だったとき、どのノードからの報告でも IP で到達できないことを示すフラグ (UNRI) を立てる。MSC からの報告と SGSN からの報告でフラグを分けない。 | HSS はそのような serving node を示さないので、失敗するのは IP-SM-GW を通る配達だけである。 |
| HSS、TS 29.338 5.2.1.3 | 経路の問い合わせに応答するとき、着信ショートメッセージのテレサービスに加入しているかと、着信を禁止されていないかを確かめない。そのため DIAMETER_ERROR_SERVICE_NOT_SUBSCRIBED と DIAMETER_ERROR_SERVICE_BARRED を返さない。 | この HSS の加入者はどれもショートメッセージを受け取れ、事業者が決める発着信規制を持たない。 |
| HSS、TS 29.338 5.2.1.3 と Table 5.2.1.1-2 | 経路の問い合わせで serving node が見つからないとき、CS と PS のドメインごとのフラグの代わりに、IP で到達できないことを示すフラグ (UNRI) を立てる。そのあとで IP-SM-GW が問い合わせると、DIAMETER_ERROR_ABSENT_USER の応答に IMSI が入らない。CS と PS のフラグを UNRI と分けて持つ HSS なら、IMSI を入れる。 | HSS は CS と PS のドメインの serving node を示さず、利用者に到達できないことを示すフラグは 1 つだけである。 |
| HSS、TS 29.338 Table 5.2.1.1-2 | プライベートユーザ識別子が IMSI から作られていない加入、たとえばソフトフォンが番号で登録する加入では、IMSI を入れるべき応答、つまり成功の応答と IP-SM-GW への DIAMETER_ERROR_ABSENT_USER の応答に IMSI を入れない。Sh で IMSI を読んだときも、そのような加入には利用者のデータを返さない。 | HSS は IMSI を独立して持たず、TS 23.003 13.3 の IMSI をプライベートユーザ識別子から読む。 |
| HSS、TS 29.338 Table 5.2.1.1-2 と TS 23.040 10.1 の operation 7 | 経路の問い合わせへの応答で、利用者の message waiting data の状態 (`MWD-Status`) をサービスセンタに伝えるのは、serving node を返すときだけである。DIAMETER_ERROR_ABSENT_USER のときは伝えない。 | サービスセンタがこれを読むのは成功した配達のあとだけで、その配達は serving node を返した応答のあとに行われている。 |
| HSS、TS 29.329 7.1 | Supported-Features で機能をネゴシエーションしない。HSS は、省略できる機能にどれも対応しない AS と同じように扱うので、要求は Data-Reference を 1 つだけ指定し、Repository Data では Service-Indication か RepositoryData も 1 つだけにする。HSS にデータが無いときの応答には User-Data が無い。 | このプロジェクトの IP-SM-GW は、省略できる機能をどれも示さない。 |
| HSS、TS 29.328 6.2 | AS ごとの権限が無く、接続したピアならどれでも Sh を使える。 | Sh を使う AS は IP-SM-GW と MMTel AS だけである。どちらもこの網のノードとして HSS に直接つながり、自分の役割のデータだけを読み書きする。 |
| HSS、TS 29.328 6.1.1.1 と 6.1.2.1 の手順 2a | User-Name のプライベートユーザ識別子を読まず、検証もしない。 | IP-SM-GW はそれを送らない。 |
| HSS、TS 29.328 7.6.9 | MSISDN は独立したデータではなく、パブリックユーザ識別子のうち最初の tel URI から取る。 | 設定に各番号を 1 回だけ書けば済み、tel URI を通して MSISDN で利用者を見つけられる。 |
| HSS、TS 29.328 7.6.2 | IMPLICIT_IDENTITIES と ALIAS_IDENTITIES は ALL_IDENTITIES と同じ集合を返し、利用者を MSISDN で指定したときも拒否しない。 | 試験用の加入はどれも、1 つのサービスプロファイルを持つ 1 つの暗黙の登録セットであるため。 |
| ユーザープロファイル、TS 29.228 Annex E | ServiceProfile は 1 つで、省略できる要素は BarringIndication、公開サービス識別子の `IdentityType` と `WildcardedPSI`、条件のほかに無く、スキーマの XML の名前空間も無い。 | 試験用の加入と PSI ユーザーには、それ以上は要らない。 |
| iFC、TS 29.228 Annex E と B.2.3 | SessionDescription の SPT は拒否し、ProfilePartIndicator、RegistrationType、IncludeRegisterRequest、IncludeRegisterResponse は読み飛ばす。REGISTER の SPT はすべての REGISTER に一致する。 | SMS と MMTel AS の iFC では、どれも使わない。RegistrationType は S-CSCF にとって省略できる。 |
| S-CSCF、TS 24.229 5.4.0 | S-CSCF は、最初の第三者 REGISTER を送ったアドレスを保存せず、要求のたびに AS を DNS で引く。 | AS の各役割は、すべてのノードで共有する Store に状態を置くので、どのノードでも次の要求を受けられる。 |
| S-CSCF、TS 24.229 5.4.1.7 item c | 第三者 REGISTER の To は、いつも既定のパブリックユーザ識別子にする。item i でコピーする値は無く、item j、l、m は、このプロジェクトに無い機能についての規定である。 | どの識別子にするかは運用者が選べる。HSS のスタブは課金のアドレスを送らない。 |
| S-CSCF、RFC 3261 10.2 | 第三者 REGISTER ごとに新しい Call-ID を使う。 | 利用者と AS の組ごとに Call-ID を 1 つ保つと、Store の状態が増える。レジストラは新しい Call-ID を受け付ける (RFC 3261 10.3 の手順 7)。 |
| S-CSCF、TS 24.229 5.4.1.7 | 第三者 REGISTER の応答の term-ioi を保存しない。 | この IOI は S-CSCF が課金の記録に使う値で、このプロジェクトのノードは課金の記録を作らない。 |
| S-CSCF、TS 24.229 5.4.3.2 と 5.4.3.3 | AS からの 100 (Trying) は、DefaultHandling を止める 1xx として数えない。 | プロキシは 100 を、それが来たホップで止める (RFC 3261 16.7 の手順 5)。 |
| S-CSCF、RFC 3841 7.2.4 と 9.1、TS 24.229 5.4.3.3 の手順 10 a | 宛先の候補は、プライベートユーザ識別子ごとに保つ 1 つの登録先だけなので、照合で決まるのは、その登録先に送るかどうかだけである。Qa と q 値は計算せず、Request-Disposition にも従わない。 | 登録先が 1 つなら、どの指示でも同じ登録先に届く。 |
| S-CSCF、RFC 3841 8 | 機能タグの否定の値 (`!x`) と数値 (`#>=4`) は、通常のトークンとして比較する。 | SMS over IP と TS 24.229 7.9 のタグは、どちらも使わない。 |

### UE が未完了の通知を消す条件

UE が未完了の通知を消すのは、RP-ACK を受けたときだけです。仕様では、RP-ERROR の原因が恒久的なときも携帯電話は通知を消しますが (TS 23.040 10.3)、この UE は恒久的な原因と一時的な原因を区別しないので、どの RP-ERROR でも未完了の通知が残ります。

### Ready-For-SM が利用者と理由を示す方法

利用者は、MAP では IMSI で示しますが、Ready-For-SM では MSISDN で示します。通知の理由は、MME が S6a で同じことを HSS に伝えるときの `Alert-Reason` で示し、IP-SM-GW は `IP-SM-GW-Number` で示します。

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

すべてのプロファイルのノードと UE を止め、イメージは残します。次の手順書をビルドし直さずに始められます。イメージも削除するときは、[システムを止める](capture.md#システムを止める)を見てください。
