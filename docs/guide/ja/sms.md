# SMS の流れを追う

[English](../en/sms.md)

> 送信側の UE に最初の 202 が戻った時点では、相手の UE に SMS が届いたかはまだ分かりません。受付と配達は、それぞれ別の報告で追えます。報告の送り手と宛先は、[SMS の配達と報告](../../book/ja/sms.md)にあります。

この手順書では UE 1 から UE 2 へ IMS でショートメッセージ（SMS）を 1 通送り、キャプチャに記録されたメッセージを順に読んでいきます。次のことが分かります。

- 利用者がショートメッセージを受けられることを IP-SM-GW が知る仕組み。
- S-CSCF がショートメッセージを IP-SM-GW に渡す方法。
- メッセージがもう一方の UE に届くまでの流れ。
- 送った側と受けた側が、メッセージがどうなったかを知る方法。

最後に、MESSAGE のボディを 1 オクテットずつ読みます。

この手順書は次の版に沿っています。TS 24.341 V19.0.0 と TS 23.204 V19.1.0（SMS over IP）、TS 24.011 V20.0.0（中継層）、TS 23.040 V20.0.0（転送層）、TS 23.038 V20.0.0（文字の符号化）、TS 24.229 V20.1.0、TS 29.228 V20.0.0（フィルタ条件）、TS 29.328 V20.0.0 と TS 29.329 V19.1.0（Sh）、TS 29.338 V19.3.0（S6c）、TS 29.002 V19.1.0（MAP）と TS 29.272 V19.6.0（S6a）です。最後の 2 つは、このプロジェクトの Ready-For-SM が代わりを務めるものと、借りている AVP を定めています。以下の条項番号はこれらの版のものです。

## 始める前に

- [UE が IMS に登録する流れを追う](registration.md) と [音声通話の流れを追う](call.md) を読んでおくこと。ショートメッセージはそこで説明した登録、Path と Service-Route、I-CSCF が利用者の S-CSCF を見つける仕組みをそのまま使います。
- 略語の説明は [用語集](../../glossary.md) にあります。

## SMS over IP の位置づけ

ショートメッセージを端末へ運ぶ方法はいくつかあります。この手順書で扱う IMS では、SIP の MESSAGE のボディに入れて運びます（TS 24.341）。端末とコア網の間の信号である NAS で運ぶ方法もあり、SMS over SGs では MSC を、SMS in MME では MME 自身を、5GS では SMSF を通ります。端末とこれらの各ノードの間の手順は TS 24.011 にあります。この実装は、IMS で運ぶ方法だけを扱います。どの方法でも、中のショートメッセージは同じ 2 つの層でできています。TS 24.011 の中継層（RP）と、TS 23.040 の転送層（TP）です。SIP はそれを運ぶ部分を置き換えているだけです。

## 登場するノード

| ノード | アドレス | SMS での役割 |
| --- | --- | --- |
| UE 1 | 172.28.0.100 | 送信者。`+1-202-555-0101`。TS 24.341 では SM-over-IP sender と呼ぶ。 |
| UE 2 | 172.28.0.101 | 受信者。`+1-202-555-0102`。SM-over-IP receiver である。 |
| P-CSCF | 172.28.0.40 | 通話と同じように、UE とその S-CSCF の間で MESSAGE を中継する。 |
| S-CSCF | 172.28.0.30 | 両方の UE を担当する。初期フィルタ条件（iFC）に従って、登録とショートメッセージを IP-SM-GW へ送る。 |
| I-CSCF | 172.28.0.20 | IP-SM-GW が送る MESSAGE が入ってくるホーム網の入口。利用者がどこにいるかを HSS に問い合わせる（LIR）。 |
| IP-SM-GW | 172.28.0.70 | SMS over IP のアプリケーションサーバー（AS）（TS 24.341 5.3.3）。MESSAGE を SC 向けのショートメッセージに変え、逆の向きにも変える。担当する利用者についての SC の問い合わせには、HSS に代わって応答する。 |
| SC | 172.28.0.71 | サービスセンタ。ショートメッセージを受け取り、配達できるか有効期間が切れるまで預かり、配達する（TS 23.040 6.1）。IP-SM-GW は UE が送ったショートメッセージを SGd で SC に渡し、SC は UE 宛てのものを同じ経路で IP-SM-GW に渡す。 |
| HSS | 172.28.0.10 | iFC を持つ（Cx）。ほかの AS と同じく、IP-SM-GW の問い合わせには Sh で応答する。利用者がまたショートメッセージを受け取れるようになったという IP-SM-GW の知らせは、S6c で受ける。続きは[HSS が SC に応答すること](#hss-が-sc-に応答すること)。 |
| DNS | 172.28.0.2 | iFC に書いた AS の名前 `ipsmgw.ims.mnc001.mcc001.3gppnetwork.org` のアドレスを返す。 |

番号がほかに 2 つあります。SC のアドレス `+12025550100` は、各 UE がショートメッセージに自分の SC として書く番号で、UE シミュレータでは `-sc` で指定します。IP-SM-GW は `+12025550199` という番号を持ち、担当する利用者ごとにこの番号を HSS に登録します。番号はすべて、北米番号計画が架空の用途に取ってある 555-0100 から 555-0199 の範囲のものです。

### HSS が SC に応答すること

SC には S6c で応答します。どのサービスセンタがその利用者宛てのショートメッセージを抱えているか、そしてその利用者がまた受け取れるようになったことを伝えます。宛先をどのノードが担当しているかという問い合わせは、宛先に登録された IP-SM-GW に回し、IP-SM-GW が応答します。

### AS が要る理由と SC の役割

CSCF は SIP を中継するだけです。ショートメッセージには、SIP と SMS の網の両方と話せるノードが要ります。SMS の網では、SC が各メッセージを蓄積して転送します（TS 23.040）。このノードが IP-SM-GW です。UE が送ったショートメッセージは SMS-IWMSC を通して SC に渡し、UE 宛てのものは SMS-GMSC を通して受け取ります。その経路は MAP か Diameter です（TS 23.204 5.2.4）。ここでは Diameter で、TS 29.338 の SGd を使います。TS 23.040 4.1 は、SMS-SC、SMS-IWMSC、SMS-GMSC を 1 つのノードにまとめてよいとしており、`sc` のノードはこの 3 つを兼ねています。

IP-SM-GW は `internal/ipsmgw/servicecentre.go` の `ServiceCentre` インタフェースを通して SC を呼びます。このインタフェースの後ろにあるのは、この網では SGd のクライアントです。Diameter の相手にサービスセンタを書いていない IP-SM-GW では、代わりに `internal/sc` のスタブが入ります。スタブは何も預かりません。ショートメッセージをすぐに次へ渡し、そのとき配達できないものは捨てます。このプロジェクトの構成はどれもスタブを使いません。使うのは、IMS を 1 つのプロセスの中で動かす試験です。ほかの網の利用者へのショートメッセージは、この SC から、両方の網の Diameter Edge Agent を通って、その網の HSS と IP-SM-GW に届きます（[網をまたぐショートメッセージ](interconnect.md#網をまたぐショートメッセージ)）。

IP-SM-GW は Sh（TS 29.328、TS 29.329）で HSS とやり取りします。どの IP-SM-GW が利用者を担当するかを Profile-Update-Request（PUR）で書き込み、利用者の IMSI を User-Data-Request（UDR）で読みます。いつ書き込むかを知るために、IP-SM-GW は P-CSCF と同じように、利用者ごとに登録の状態を購読します。S6c では、HSS が回してくる受信者についての問い合わせに応答し、配達がどう終わったかをそのたびに HSS に報告し、利用者がまたショートメッセージを受け取れるようになったことを Ready-For-SM で HSS に伝えます。このコマンドはこのプロジェクトが独自に決めたものです。実際の網はこの知らせを MAP で運びますが、このプロジェクトは MAP を作っていません（[UE が受け取れないとき](#ue-が受け取れないとき預かる知らせる送り直す)）。

SC は S6c（TS 29.338 5）で HSS とやり取りします。宛先をどのノードが担当しているかを Send-Routing-Info-for-SM（SRR）で問い合わせます。HSS はこの問い合わせを宛先の IP-SM-GW に回します。配達できなかったときは Report-SM-Delivery-Status（RDR）で伝えます。HSS はこの報告に応答しますが、中身は無視します（TS 23.204 6.5 の手順 8）。配達がどう終わったかは IP-SM-GW が自分の RDR で報告し、SC のアドレスを利用者の message waiting data（MWD）に入れるのも、消すのも、その報告です。利用者がまたショートメッセージを受け取れるようになったことは、Alert-Service-Centre（ALR）で知らされます。SGd では、IP-SM-GW からショートメッセージを MO-Forward-Short-Message（OFR）で受け取り、UE 宛てのものを MT-Forward-Short-Message（TFR）で届けます。

## S-CSCF が IP-SM-GW を選ぶ仕組み

### フィルタ条件

S-CSCF は SMS について何も知りません。どの要求をどの AS へ送るかは、登録のときに SAA と一緒に届くユーザープロファイルで HSS が伝えます。この規則が初期フィルタ条件（iFC）です（TS 29.228 B.2.2、スキーマは Annex E）。iFC に名前を付けてまとめたものがサービスプロファイルで、加入はそのどれか 1 つを受け取ります。HSS のスタブでは、どの加入も `default` というプロファイルを受け取ります。中身は `deploy/compose/hss.yaml` にあり、そのうち SMS over IP に関わるのは次の 2 つの条件です。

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

プロファイルの名前は運用者が付けるものです。Cx が運ぶのはプロファイルの中の iFC だけなので、S-CSCF が名前を知ることはありません。

`feature` も運用者が付けるもので、その条件が何を有効にするかを表す言葉です。プロファイルの機能の一覧は、この言葉を重複なく集めたものです。HSS のノードが持つ保守用の API が、プロファイルの名前と並べてこの一覧を返すので、運用者はどのプロファイルが SMS over IP を有効にするかを、条件を 1 つずつ読まなくても分かります。Annex E にもこれに当たる要素は無いので、名前と同じく HSS の中だけに残ります。

どのプロファイルを渡すかは、加入のデータから決めます。加入が `service_profile` にプロファイルの名前を持っていれば、それを渡します。持っていなければ、`test_user` の印が付いている加入には `test_user_service_profile`、ほかの加入には `default_service_profile` が指すプロファイルを渡します。そのため、ある機能を 1 人だけに使わせるときは、その加入にプロファイルの名前を書きます。試験用の利用者だけに使わせるときは `test_user_service_profile` に、全員に使わせるときは `default_service_profile` に、その機能の iFC を持つプロファイルの名前を書きます。HSS は、要求が示す加入のデータから名前を読むだけなので、加入者が増えても、この処理にかかる手間は変わりません。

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
| `ConditionTypeCNF` | `true` | サービスポイントトリガー（SPT）を連言標準形で並べる。同じ `Group` の SPT は OR で結び、グループどうしは AND で結ぶ（TS 29.228 B.2.3）。 |
| `Method` の `SPT` | `REGISTER`、`MESSAGE` | SIP のメソッドを調べる。 |
| `SIPHeader` の `SPT` | `Content-Type` が `application/vnd.3gpp.sms` | ヘッダの名前と内容を正規表現で調べる。テキストのチャットなど、ほかのボディの MESSAGE は IP-SM-GW へ行かない。続きは[SIPHeader の SPT が名前と内容を照合する仕組み](#sipheader-の-spt-が名前と内容を照合する仕組み)。 |
| `SessionCase` の `SPT` | `0`（ORIGINATING_REGISTERED） | 登録済みの利用者が送る要求にだけ一致する。 |
| `ConditionNegated` | `false` | SPT ごとに否定にできる。このプロファイルの条件は、どちらも否定を使わない。 |
| `ApplicationServer` と `ServerName` | `sip:ipsmgw...:5060` | 要求を送る AS。S-CSCF はそのアドレスを DNS で引く。 |
| `DefaultHandling` | REGISTER は `0`（SESSION_CONTINUED）、MESSAGE は `1`（SESSION_TERMINATED） | AS が応答しないときの扱い。AS を飛ばして続ける（SESSION_CONTINUED）か、あきらめる（SESSION_TERMINATED）。どちらにするかは仕様が決めておらず、運用者が選ぶ。登録は IP-SM-GW が無くても成り立つが、利用者が送るショートメッセージを扱えるノードはほかに無い。 |
| `ServiceInfo` | 利用者の MSISDN（`12025550101` など） | S-CSCF が第三者 REGISTER で AS にそのまま渡す文字列。HSS のスタブは `{msisdn}` を各利用者の MSISDN に置き換える。 |

つまり 1 つ目の条件は「REGISTER はすべて MSISDN を付けて IP-SM-GW へ送る」、2 つ目は「登録済みの利用者が SMS のボディで送る MESSAGE は IP-SM-GW へ送る」という意味です。

利用者に宛てた MESSAGE（着信側の SessionCase）の条件はありません。IP-SM-GW は自分で利用者に MESSAGE を送るので、それに一致する条件があると、送った MESSAGE がすべて IP-SM-GW に戻ってしまいます（TS 23.218 5.2.3 NOTE 5）。ほかの IMS 網からこの網の利用者に届くショートメッセージは、MESSAGE ではなく SGd で IP-SM-GW に届きます（[網をまたぐショートメッセージ](interconnect.md#網をまたぐショートメッセージ)）。

#### SIPHeader の SPT が名前と内容を照合する仕組み

SIP のヘッダ名は大文字と小文字を区別しない（RFC 3261 7.3.1）ので、名前の照合でも区別せず、`content-type` も一致します。内容は書かれたとおりに照合します。メディアタイプにも大文字と小文字の区別はない（RFC 2045 5.1）ので、パターンでは各文字を両方の形で書きます。`;` のあとのパラメータも許します。

### 第三者 REGISTER

登録が成功すると、S-CSCF は、REGISTER に一致する条件を持つ各 AS へ自分で REGISTER を送ります（TS 24.229 5.4.1.7）。この第三者 REGISTER では、Request-URI が AS、From と Contact が S-CSCF、To が利用者です。Expires は UE が 200 OK で受け取った値で、登録の解除では 0 です。条件に ServiceInfo があるので、ボディは `application/3gpp-ims+xml` になり、`<service-info>` にその文字列が入ります（TS 24.229 5.4.1.7A）。

```xml
<?xml version="1.0" encoding="UTF-8"?>
<ims-3gpp version="1"><service-info>12025550101</service-info></ims-3gpp>
```

AS が応答しないか、408 や 5xx を返したときは、条件の DefaultHandling に従います。SESSION_CONTINUED なら登録はそのまま残り、SESSION_TERMINATED なら利用者の登録を解除します（TS 24.229 5.4.1.7）。

S-CSCF は前の REGISTER の第三者 REGISTER を待たずに、次の REGISTER へ応答します。そのため、古い要求への応答がまだ無いうちに、再登録の要求へ応答が返ることがあります。SESSION_TERMINATED で登録を解除するのは、失敗した要求が今残っている登録のものだったときだけです。S-CSCF はバインディングの contact id と、そのバインディングを作った REGISTER の Call-ID と CSeq で、どの登録のものかを見分けます。古い要求が失敗しても、再登録で更新された登録はそのまま残ります。

### オリジナルダイアログ識別子

MESSAGE が 2 つ目の条件に一致すると、S-CSCF はそれを Request-URI へは送りません。Route の先頭に、AS と、オリジナルダイアログ識別子（ODI）を付けた自分の URI の 2 つを入れます（TS 24.229 5.4.3.2 の手順 5 a、5.4.3.4）。

```text
Route: <sip:ipsmgw.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
Route: <sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr;odi=W46DU74CLAQFEFRO3XYECCE5TS>
```

プロキシとして動く AS はこの Route に沿って要求を送り返します。S-CSCF は ODI を見て、最初からではなく次の条件から評価を続けます（5.4.3.2 の手順 3）。IP-SM-GW はプロキシではなく、UA として MESSAGE を終端するので（TS 24.229 5.7.2）、要求は戻ってきません。それでも S-CSCF は、AS が何をするかを知らないので ODI を付けます。ODI はランダムな値で、続きの評価に要る状態は S-CSCF の `Store` に一定の時間だけ置きます。同じ Store を使うほかの S-CSCF のノードも、戻ってきた要求を引き継げます。

S-CSCF は P-Served-User（RFC 5502）も入れます。AS が担当する利用者を、session case と、その利用者が登録しているかどうかとあわせて示すヘッダです（TS 24.229 5.4.3.2 の手順 5 b）。

```text
P-Served-User: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;sescase=orig;regstate=reg
```

MMTel AS（[MMTel AS の付加サービス](mmtel.md)）のように発信者と着信者の両方を担当する AS は、このヘッダで場合を見分けます（5.7.1.3A）。利用者の着信側のサービスへ送る要求では `sescase=term` になります。S-CSCF は要求を宛先や UE へ送る前に P-Served-User を取り除き（5.4.3.2 の手順 14A、5.4.3.3 の手順 13A）。UE が入れた P-Served-User は S-CSCF に届きません。P-CSCF が信頼のドメインの境界で取り除くからです（TS 24.229 4.4.9）。

IP-SM-GW が Timer F（32 秒）のあいだに MESSAGE に応答しないか、408 や 5xx を返したときは、条件の DefaultHandling に従います（TS 24.229 5.4.3.2）。SESSION_TERMINATED なので、S-CSCF は優先度の低い条件へ進まずに MESSAGE をそこで終わらせ、UE は失敗の応答を受けます。プロキシは 503 をそのまま転送しないので、IP-SM-GW の 503 は 500 になって UE に届きます（RFC 3261 16.7 の手順 6）。SESSION_CONTINUED なら、S-CSCF は MESSAGE を Request-URI、つまり SC の tel URI へ送ることになります。この番号には ENUM のレコードが無いので、その番号への通話と同じように、S-CSCF は 404 を返します（TS 24.229 5.4.3.2 の手順 10）。そうなると、網が受け取れなかったショートメッセージが、SC が存在しないかのような応答で終わってしまいます。

## ショートメッセージを送る

この節と[UE が受け取れないとき（預かる、知らせる、送り直す）](#ue-が受け取れないとき預かる知らせる送り直す)の操作は、すべて `scripts/e2e-sms.sh` が行います。スクリプトは、この手順書で説明するメッセージがキャプチャにあるかを 1 つずつ確かめ、1 つでも無ければエラーで終わります。配達が失敗する状態は制御 API で作るので、スクリプトは `phones` プロファイルの `phone1` と `phone2` をその API で動かします。下の手順は、代わりに使い捨ての UE シミュレータでふつうの配達を行うものです。キャプチャは `captures/` に、そのフレームの一覧は `e2e-out/sms-ladder.txt` に残ります。以下の本文と番号はスクリプトと同じなので、スクリプトのキャプチャには、この手順書で説明するメッセージが入ります。違うのは UE のアドレスだけです。スクリプトのキャプチャでは、UE 1 は 172.28.0.110 の `phone1`、UE 2 は 172.28.0.111 の `phone2` です。ノードの表にある使い捨ての UE シミュレータの 172.28.0.100 と 172.28.0.101 ではありません。手で実行するときは次のようにします。

1. 登録の手順書と同じように、システムを起動して Diameter の接続を待ちます。

   ```sh
   docker compose up -d --build
   ```

2. 1 つ目の端末で UE 2 を登録し、登録したままにします。UE シミュレータはどのコマンドでも、登録しているあいだはショートメッセージを受けます。

   ```sh
   docker compose run --rm ue2 register \
     -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-2
   ```

3. 2 つ目の端末で、UE 1 からショートメッセージを送り、status report を頼みます。フラグは番号と本文より前に書きます。

   ```sh
   docker compose run --rm ue sms -status-report +12025550102 "Hello UE-B, this is UE-A."
   ```

   UE 1 は登録し、メッセージを送り、`"state":"accepted"` を付けた `"msg":"submit report"` をログに出します。続いて status report を待ち、`"status":0` を付けた `"msg":"status report"` を出して、登録を解除します。UE 2 は `"from":"+12025550101"` と `"text":"Hello UE-B, this is UE-A."` を付けた `"msg":"sms received"` をログに出します。

4. UE 2 を Ctrl+C で止めます。UE 2 は登録を解除します。

本文は GSM 7 ビットのアルファベットなら 160 文字まで、日本語のように UCS2 が要るなら 70 文字まで書けます。スクリプトは UCS2 のショートメッセージを逆の向きに、UE 2 から UE 1 へ送ります。1 つ目の端末で `docker compose run --rm ue register` を実行し、2 つ目の端末で `docker compose run --rm ue2 sms -impi ... -impu ... -password test-password-2 +12025550101 "こんにちは、UE-A さん"` を実行します。これより長い本文は何も送らずに断ります。

失敗の場合も試せます。どちらも、ほかの UE は要りません。

- **番号が無い**: `docker compose run --rm ue sms +12025550198 "Nobody has this number."`。この番号を持つ加入者はいません。submit report は RP-ERROR になり、`ue sms` は `the SC refused the short message: RP-Cause 1, TP-FCS 0xc3` で終わります。RP-Cause は中継層（RP）の失敗の理由で、TP-FCS（TP-Failure-Cause）は中の転送層（TP）の報告が運ぶ失敗の理由です（TS 23.040 9.2.3.22）。2 つの層は[ボディを読む](#ボディを読む)で説明します。
- **受信者が登録していない**: `docker compose run --rm ue sms +12025550103 "Are you there?"`。加入者 3 は存在しますが、登録しません。SC はメッセージを受け取るので submit report は RP-ACK になり、そのあと預かります。加入者 3 を受け持つ IP-SM-GW が無いので、HSS は SC のアドレスを message waiting data に残し、ショートメッセージは、登録があれば送られる知らせを待ちます。

同じことはラボでもできます。[ラボの手順書](lab.md) の「UE シミュレータを操作する」を見てください。UE のカードからショートメッセージを送れ、各 UE が送ったものと受けたものが、それぞれ新しいものから 50 通までが一覧に出ます。MESSAGE の詳細には、デコードしたショートメッセージが表示されます。

### 配達が失敗する状態に UE を置く

登録している利用者へのショートメッセージは、ふつう届きます。届かないのは、UE にメモリの空きが無い場合と、UE がショートメッセージをまったく受け取らない場合の 2 つです。`ue serve` は、どちらの状態も HTTP の制御 API で作れます。この API は、[通話の手順書](call.md#http-で-ue-を操作する) の「HTTP で UE を操作する」で紹介しています。

| 要求 | UE の動き |
| --- | --- |
| `PUT /sms-memory` に `{"full": true}` | 着信したショートメッセージを入れるメモリが無くなる。蓄えるはずのショートメッセージには、RP-Cause 22（メモリの容量を超えた）と、転送層で失敗の理由を示す TP-FCS `0xd3` を入れた RP-ERROR を返し、中身を残さない。status report は蓄えないので、そのまま届く。最初に断ったときから、UE は網へ知らせを送るべき状態になる。 |
| `PUT /sms-memory` に `{"full": false}` | メモリが戻る。送るべき知らせがあれば、すぐに送る。蓄えられなかったショートメッセージを運んできた IP-SM-GW へ、メモリに空きができたことを伝える中継層のメッセージ RP-SMMA を、MESSAGE で送る（TS 24.011 7.3.2）。IP-SM-GW のアドレスをまだ知らないときは、SC の PSI へ送る（TS 24.341 5.3.2.5）。続きは[メモリが戻ったことの知らせの行方](#メモリが戻ったことの知らせの行方)。 |
| `POST /sms-memory/notify` | 送るべきものの有無にかかわらず、知らせをもう 1 つ送る。RP-MR はそれ専用のものになる（TS 24.011 6.3.3.1.3）。携帯電話が、応答の返らなかった知らせを送り直すときの動きで、網がすでに応答した知らせも、もう一度送れる。RP-MR は中継層のメッセージの参照番号で、応答の RP-ACK と RP-ERROR が同じ値を持つ。 |
| `PUT /sms-availability` に `{"available": false}` | ショートメッセージを受け取らなくなる。ショートメッセージを運んできた MESSAGE には 480（Temporarily Unavailable、RFC 3261 21.4.18）で応答し、delivery report を送らない。ここでは MESSAGE が UE 2 まで届き、UE 2 自身が 480 を返す。480 は受信者が今は要求を受けられないことを表し、有効な転送先を持たないプロキシも返すので、480 だけでは UE に届いたとは言えない。続きは[受け取らない UE への配達を IP-SM-GW が SC に伝える](#受け取らない-ue-への配達を-ip-sm-gw-が-sc-に伝える)。 |

どの要求も、そのあとの状態を返します。たとえば `{"available": true, "memory_full": false, "memory_capacity_exceeded_notification": true}` です。最後の項目は、携帯電話が (U)SIM に持つ、メモリの容量を超えたことを知らせるためのフラグです（TS 23.040 10.3）。UE は、メモリ不足でショートメッセージを断ったときにこれを立て、知らせに応答が返ったときに下ろします。制御 API をポート 8091 に置いた UE なら、通話の手順書と同じ形で次のように送ります。

```sh
curl -X PUT -H 'Content-Type: application/json' localhost:8091/sms-memory -d '{"full": true}'
```

#### メモリが戻ったことの知らせの行方

IP-SM-GW はこの知らせを HSS へ渡します。HSS は利用者のメモリ不足の印を落とし、その利用者宛てのショートメッセージを抱えているサービスセンタに知らせます。UE に応答するのはそのあとです（TS 23.204 6.6、TS 23.040 3.2.6 の 2f）。その知らせへの RP-ACK で知らせは終わり、送るべきものは無くなります。

#### 受け取らない UE への配達を IP-SM-GW が SC に伝える

IP-SM-GW はこの配達を、不在の加入者（Absent Subscriber）として SC に伝えます（TS 24.341 5.3.3.4.2、TS 29.311 6.1.4.4.1）。上の、そもそも登録しない加入者 3 と同じ扱いになります。`{"available": true}` で、また受け取るようになります。

## キャプチャを開く

`captures/` の一番新しいファイルを Wireshark で開き、次の表示フィルタを使います。

```text
sip.CSeq.method in {"MESSAGE", "REGISTER"} || (sip && ip.addr == 172.28.0.70) || sip.CSeq.method in {"SUBSCRIBE", "NOTIFY"} || diameter.cmd.code in {302, 306, 307, 8388645, 8388646, 8388647, 8388648, 8388649, 16777214}
```

REGISTER（第三者 REGISTER を含む）、MESSAGE とその応答、reg イベントの SUBSCRIBE と NOTIFY、LIR、UDR、PUR とその応答、SGd と S6c の 5 つのコマンドとその応答、このプロジェクトの Ready-For-SM とその応答が表示されます。MESSAGE のボディは Wireshark が自分でデコードします。Info の列の最後に `(RP) RP-DATA (MS to Network)` のような RP のメッセージが表示され、パケットの詳細には`GSM A-I/F RP` の木と、その中の `GSM SMS TPDU` の木があります。SUBSCRIBE と NOTIFY をメソッドで選ぶのは、IP-SM-GW の SUBSCRIBE（R3）のうち、I-CSCF から S-CSCF への区間とその 200 OK が IP-SM-GW のアドレスを通らないためです。そのため、P-CSCF と UE による reg イベントの購読も表示されます。IP-SM-GW の SUBSCRIBE は、From が IP-SM-GW の URI であることで見分けられます。**Statistics > Flow Graph** で **Limit to display filter** を選ぶと、シーケンス図を描けます。

## IP-SM-GW が利用者の登録を知る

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

登録は登録の手順書のとおりで、違いは 1 つだけです。REGISTER の Contact に機能タグ `+g.3gpp.smsip` が付いています（TS 24.341 5.3.2.2、RFC 3840）。この登録先が IP でショートメッセージを受けられることを示すタグで、GSMA の IR.92 はすべての VoLTE 端末にこれを求めています。S-CSCF は登録先のパラメータを保存し、NOTIFY の reginfo に載せ（R4）、あとでショートメッセージの送り先を選ぶときにも使います（下の手順 9）。

### R2. S-CSCF が第三者 REGISTER を送る

200 OK を返した直後に、S-CSCF は前に説明した第三者 REGISTER を IP-SM-GW へ送ります（TS 24.229 5.4.1.7、5.4.1.7A）。`<service-info>` には利用者の MSISDN が入っています。IP-SM-GW は Contact に登録を並べた 200 OK を返します（TS 24.341 5.3.3.2、RFC 3261 10.3。TS 24.341 の表 B.3-2 の例も同じです）。MSISDN は R3 の購読と一緒に保存し、R5 の PUR で利用者を示すのに使います。200 OK は REGISTER が来た TCP の接続で返り、第三者 REGISTER は 1300 バイトより小さいので UDP で出ます。そのため、キャプチャでは第三者 REGISTER が 200 OK より先に見えることがあります。

IP-SM-GW のほかの応答と同じく、この 200 OK は要求の P-Charging-Vector を繰り返し、term-ioi を追加します（TS 24.229 5.7.2）。

### R3. IP-SM-GW が reg イベントを購読する（SUBSCRIBE）

UE が `+g.3gpp.smsip` を登録したかどうかは、第三者 REGISTER からは分かりません。そこで IP-SM-GW は利用者の reg イベントパッケージを購読します（TS 24.341 5.3.3.2、TS 24.229 5.7.1.1）。Event は `reg` です。Expires は 3761 で、登録の 3600 秒に、RFC 3680 4.4 が 2 つの既定値の間に置いた 161 秒を足した値です。P-Asserted-Identity には自分の URI を入れます。S-CSCF は、これが利用者の iFC の AS なので購読を受け付けます（TS 24.229 5.4.2.1.1）。IP-SM-GW は自分から要求を始める AS なので、SUBSCRIBE に新しい icid-value と orig-ioi を持つ P-Charging-Vector を付けます（TS 24.229 5.7.3）。

IP-SM-GW のほかの要求と同じく、SUBSCRIBE はホーム網の入口の I-CSCF へ送り、I-CSCF が LIR で S-CSCF を探します（下の手順 6 を参照）。購読の状態は IP-SM-GW の `Store` に置くので、NOTIFY は IP-SM-GW のどのノードが受けても処理できます。

### R4. S-CSCF が状態を知らせる（NOTIFY）

S-CSCF はすぐに、IP-SM-GW へ直接 NOTIFY を送ります。SUBSCRIBE への 200 OK は I-CSCF を通って戻るので、キャプチャでは NOTIFY がその前にも後にも来ることがあります。購読のダイアログを作るのは、200 OK ではなく NOTIFY です（RFC 6665 4.4.1）。reginfo には利用者の登録先が並び、登録先の機能タグは `<unknown-param>` の要素で示されます（TS 24.229 5.4.2.1.2）。

```xml
<registration aor="sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org" id="reg1" state="active">
  <contact id="LJDTDE6YNM" state="active" event="registered" expires="3600" ...>
    <uri>sip:ab6af11f-a43e-860e-9064-207615ae1f12@172.28.0.101:5060</uri>
    <unknown-param name="+g.3gpp.smsip"></unknown-param>
  </contact>
</registration>
```

IP-SM-GW は 200 OK を返し、`+g.3gpp.smsip` を持つ active の登録先が利用者にあるかを調べます（TS 24.341 5.3.3.2）。

### R5. IP-SM-GW が HSS に自分を登録する（UDR、UDA、PUR、PUA）

そのような登録先があるので、IP-SM-GW は、これからこの利用者のショートメッセージを自分が配達することを HSS に伝えます。

まず、Data-Reference に 32（IMSI、TS 29.328 7.6.24）を指定した UDR（コマンド 306）で利用者の IMSI を読み、購読と一緒に保存します。この IMSI は、IP-SM-GW の中で利用者を引く索引です。着信のとき、IP-SM-GW は SC の経路の問い合わせに応答して MT Correlation ID を払い出し、ID と IMSI の対応を保存先に置きます。続く TFR は受信者をその ID で示し、IP-SM-GW は ID を IMSI に戻して利用者を見つけます。TFR の User-Name が、IP-SM-GW の払い出した ID でなければ、その値を IMSI として読みます。IP-SM-GW は、IMSI を読み、利用者がショートメッセージを受け取れることと一緒に保存してから、登録を送ります。この IP-SM-GW をサービスセンタに教えるのは登録そのもので、HSS は登録を受けるとすぐに、待っているサービスセンタに知らせます。そのため、IP-SM-GW が登録の応答を受け取る前に、ショートメッセージが届くことがあります。登録が失敗したら、受け取れることを取り消し、次の NOTIFY でもう一度登録します。

続いて登録そのものです。TS 24.341 5.3.3.2 と TS 23.204 6.1 では MAP の更新（TS 29.002）で行いますが、このプロジェクトでは代わりに Sh の更新を使います（TS 29.328 6.1.2）。PUR（コマンド 307）は利用者を R2 の MSISDN で示し、Data-Reference に 24（SMSRegistrationInfo、TS 29.328 7.6.16）を使い、Sh-Data の `<IP-SM-GW-Number>` に IP-SM-GW の番号 `12025550199` を入れます。番号の下、スキーマが置く位置である 3 つの `<Extension>` の中には、この IP-SM-GW に S6c で届くことを示す `<IP-SM-GW-S6cSupportIndication>1</IP-SM-GW-S6cSupportIndication>` が入ります。これにより HSS は、番号だけでなく Diameter の名前も保存し、この利用者を受け持つノードとして SMS-GMSC に教えられるようになります（TS 29.328 6.1.2.1）。HSS は DIAMETER_SUCCESS（2001）の PUA で応答します。

IP-SM-GW が PUR を送るのは、そのような登録先があるかどうかが NOTIFY で変わったときだけです。`+g.3gpp.smsip` を付けずに登録した UE には PUR が送られないので、HSS にはその利用者の IP-SM-GW が登録されません。

### 再登録と登録の解除

再登録のたびに、第三者 REGISTER がまた届きます。IP-SM-GW はそのたびに、購読のダイアログの中で S-CSCF へ直接 SUBSCRIBE を送って購読を更新するので、更新のためのタイマーは要りません。状態が変わらない NOTIFY では PUR を送りません。再登録は、UE がそこにいることも示します。前にショートメッセージが届かなかったときは、これが意味を持ちます。[UE 2 が登録し直すだけのとき](#ue-2-が登録し直すだけのとき)を見てください。

S-CSCF が受け付けた SUBSCRIBE には、最初のものにも更新にも、Timer N のうちに NOTIFY が続かなければなりません。Timer N は 64*T1、つまり 32 秒です（RFC 6665 4.1.2.4）。NOTIFY は IP-SM-GW のどの台に届いてもよく、届いた台が保存先で待ちを解きます。SUBSCRIBE を送った台は、Timer N が切れたときに保存先を見ます。NOTIFY が来ていなければ、購読は失敗したことになります。更新のあとなら、購読は終わったことになります（RFC 6665 4.1.2.2）。IP-SM-GW はその購読を忘れます。その利用者のために HSS に自分を登録していたなら、`<IP-SM-GW-Number>` を空にした PUR で取り消します。次の第三者 REGISTER で、改めて購読します。

UE が登録を解除すると、S-CSCF は Subscription-State が `terminated;reason=noresource` の NOTIFY で購読を終わらせます（TS 24.229 5.4.2.1.2）。IP-SM-GW は 200 OK を返し、`<IP-SM-GW-Number>` を空にした PUR を送ります。利用者を示すのは、ここでも MSISDN です。これで HSS から IP-SM-GW の登録が消えます。S-CSCF は Expires が 0 でボディの無い第三者 REGISTER も送り、IP-SM-GW は 200 OK を返すだけです。スクリプトのキャプチャでは、NOTIFY がこの REGISTER より先に来ています。

## 送信と配達（Hello UE-B, this is UE-A.）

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
  |         |         |         |         |<------------------|         |  HSS が回した SRR
  |         |         |         |         |------------------>|         |  SRA。MT Correlation ID が入る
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
  |         |         |         |         |<------------------|         |  HSS が回した SRR
  |         |         |         |         |------------------>|         |  SRA。MT Correlation ID が入る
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
  |         |         |         |         |------------------>|         |  RDR。届いた配達 (12)
  |         |         |         |         |<------------------|         |  RDA
```

I-CSCF は Record-Route を付けず、MESSAGE はダイアログを作らないので、どの MESSAGE とその応答も 1 ホップずつ進みます。IP-SM-GW が送る MESSAGE は新しい要求で、それぞれが別の Call-ID を持ちます。ラボのシーケンス図は 1 つの Call-ID ずつ描きます。

シーケンス図は順に並べて描いていますが、同時に進むものもあります。IP-SM-GW は 202 を送るとすぐに SC へメッセージを渡すので、キャプチャでは手順 5 の OFR が 202 より先に来ることがあります。HSS が IP-SM-GW に回す SRR は、SC の SRR の Session-Id を持ったままです。そのため、その SRA と SC に返る SRA は同じ Session-Id を持ちます。どちらかは、アドレスで見分けます。SC がメッセージを受け取ると、submit report（手順 6）と配達（手順 8）は一緒に送られ、それぞれの LIR と応答は入り混じります。

UE 1 の `ue sms` は送る直前に登録するので、キャプチャには UE 1 についても前の節の流れがあります。その流れは手順 1 の MESSAGE を送るときにまだ続いていることがあります。

### 1. UE 1 がショートメッセージを送る

TS 24.341 5.3.1.2 の手順です。次の点を見てください。

- **Request-URI と To.** `tel:+12025550100` で、SC の公開サービス識別子（PSI）です。UE はショートメッセージを受信者に直接送らず、自分の SC へ送ります。無線で送る端末と同じです。
- **From.** UE 1 のパブリックユーザ識別子です。
- **Content-Type: application/vnd.3gpp.sms** と 47 オクテットのボディ。ボディは RP-DATA で、受信者の番号と本文を持つ SMS-SUBMIT が入っています。下の「ボディを読む」で分解します。
- **Route.** INVITE と同じで、P-CSCF と、UE 1 の Service-Route です。

UE 1 は Call-ID を記録しておきます。submit report がこの Call-ID を示すからです。

### 2. P-CSCF が転送する

ダイアログの外の MESSAGE は単独のトランザクションです（TS 24.229 5.2.6.3.7）。INVITE と同じように、P-CSCF は自分の Route を取り除き、P-Asserted-Identity を入れて（同じ条項の手順 4）、Service-Route に沿って MESSAGE を送ります。INVITE と違い、あとにダイアログが続かないので Record-Route は付けず、メディア中継ノードも使いません。

### 3. S-CSCF が IP-SM-GW に送る

一番上の Route に `orig` があるので、S-CSCF は送信者を担当します。UE 1 の tel URI を 2 つ目の P-Asserted-Identity として加えます（TS 24.229 5.4.3.2 の手順 9 a）。IP-SM-GW が送信者を SC に伝えるには、SIP URI ではなく番号が要るからです（TS 24.341 5.3.1.2 NOTE 2）。2 つ目の条件に一致するので（TS 24.229 5.4.3.2 の手順 5）、S-CSCF は前に示したとおり IP-SM-GW と ODI 付きの自分の URI を Route の先頭に入れ、UE 1 の SIP URI と `sescase=orig`、`regstate=reg` を書いた P-Served-User を加えて、MESSAGE を IP-SM-GW へ送ります。

### 4. IP-SM-GW が受け付ける（202）

IP-SM-GW は **202 Accepted** を返します（TS 24.341 5.3.3.4.1）。要求の P-Charging-Vector を繰り返し、term-ioi を追加します（TS 24.229 5.7.2）。MESSAGE を中継する UA は、まだ配達していないので 200 ではなく 202 を返します（RFC 3428 7）。SC がメッセージを受理したかどうかを UE 1 に伝えるのは、手順 6 の submit report です。受信側の UE 2 が delivery report を返すのは手順 11 です。

続いて IP-SM-GW は RP-DATA を確かめます。デコードできること、RP-DA が SC の番号であること、P-Asserted-Identity に tel URI があることです。どれかが満たされないと、submit report は RP-ERROR になります（「失敗するとき」を参照）。

### 5. IP-SM-GW が SC にショートメッセージを渡す（OFR、SRR、OFA）

IP-SM-GW は SMS-SUBMIT を **MO-Forward-Short-Message**（OFR、SGd のコマンド 8388645）で SC に送ります。TS 23.204 6.3 の手順 6 と TS 29.338 6.2.1 の手順です。見どころは次のとおりです。

- **SC-Address.** `12025550100` で、UE が RP-DA に書いた番号です。SMS-IWMSC はこの SC を知っているかを確かめます（TS 29.338 6.2.1.3）。
- **User-Identifier.** 送信者の MSISDN `12025550101` が入ります。これが SMS-DELIVER の TP-OA になります。
- **`SM-RP-UI`.** UE 1 が書いた SMS-SUBMIT が、そのままの並びで入ります。
- **Destination-Realm.** `ims.mnc001.mcc001.3gppnetwork.org` です。Destination-Host は入れません。SC のどのインスタンスが応答しても構わないからです（TS 29.338 6.3.1.1）。

SC はメッセージを受け取る前に、その番号を持つ利用者がいるかを HSS に問い合わせます。MSISDN `12025550102` を入れた **Send-Routing-Info-for-SM**（SRR、S6c のコマンド 8388647）で、TS 23.040 8.2.2 が SMS-IWMSC に認めている問い合わせです。HSS はこの SRR に自分では応答しません。UE 2 には手順 R5 で IP-SM-GW が登録されているので、HSS は Diameter のプロキシとして、SRR をその IP-SM-GW に回します（TS 29.338 5.3.1.1.3、TS 23.204 6.4 の手順 3a）。IP-SM-GW が HSS に代わって応答します。それぞれが何を書くかは手順 8 にあります。SC に返る SRA は、UE 2 を担当する IP-SM-GW を返し、User-Name には UE 2 の IMSI の代わりに MT Correlation ID を入れます。どの加入者も持たない番号には HSS 自身が DIAMETER_ERROR_USER_UNKNOWN を返し、送信者は status report を待たずにその場で知ります（「失敗するとき」を参照）。

SC はショートメッセージを受け取り、自分のタイムスタンプ（TP-SCTS）を付け、Result-Code 2001（DIAMETER_SUCCESS）と `SM-RP-UI` の SMS-SUBMIT-REPORT を入れた OFA を返します。ここから先、ショートメッセージは SC のものです。SC は配達できるか有効期間が切れるまで預かります（TS 23.040 6.1）。

OFR に時間内に応答が来なければ、IP-SM-GW は同じ OFR を送り直します。送り直した OFR は、SC のほかの台に届くことがあります。送り直した OFR は、最初のものと同じ Origin-Host と End-to-End Identifier を持ちます。送り直しと新しい要求は、この 2 つの値の組で見分けます（RFC 6733 3）。送り直した OFR はヘッダの T フラグも立っていますが、このフラグは、送り直しかもしれないことを示すだけです。最初の OFR が送り直しよりあとに届くこともあるので、SC はフラグの有無にかかわらず、すべての OFR を調べます（RFC 6733 Appendix C。重複の検出を全般に扱っています）。OFR を最初に受けた台は、その記録と、あとでその応答を、SC のすべての台が共有する保存先に 4 分のあいだ置きます。送り手は、End-to-End Identifier を少なくともその間はほかの要求に使わないためです。送り直した OFR を受けた台は、その記録を見つけて同じ OFA を返すので、SC が預かるショートメッセージは 1 つです。最初の台がまだ応答していなければ、その応答を待ちます。ただし、待つのは IP-SM-GW が応答を待つ時間までです。最初の台が応答する前に止まっていれば、送り直した OFR は SC congestion で断ります。SC がそのショートメッセージをもう預かっていることもあります（「このプロジェクトで簡略化していること」を参照）。

### 6. submit report が UE 1 へ戻る

SC がメッセージを受け取ったので、IP-SM-GW は submit report を入れた新しい MESSAGE を UE 1 へ送ります（TS 24.341 5.3.3.4.3）。

- **Request-URI.** UE 1 の SIP URI です。手順 1 の MESSAGE の 1 つ目の P-Asserted-Identity から取ります。
- **P-Asserted-Identity.** IP-SM-GW の SIP URI です。
- **Accept-Contact: \*;+g.3gpp.smsip;require;explicit** と **Request-Disposition: fork**。機能タグを持つ登録先だけが受け取れます（手順 9 を参照）。
- **In-Reply-To.** 手順 1 の Call-ID です。UE 1 はこれで、どのショートメッセージの報告かを知ります（TS 24.341 5.3.1.2）。
- **P-Charging-Vector.** 新しい icid-value と orig-ioi を持ちます。IP-SM-GW は発信側の UA として動く AS なので、自分の MESSAGE はどれもこの形で始めます（TS 24.229 5.7.3）。
- **ボディ.** RP-DATA と同じ RP-MR を持つ RP-ACK で、中に SC のタイムスタンプ（TP-SCTS）を持つ SMS-SUBMIT-REPORT が入っています。

IP-SM-GW は S-CSCF の Route を使いません。利用者に要求を送る AS は、その利用者の S-CSCF か利用者の網の入口を Route に入れるので（TS 24.229 5.7.3）、IP-SM-GW は自分が出す要求に `Route: <sip:ims.mnc001.mcc001.3gppnetwork.org;lr>` を付けてホーム網の入口へ送ります。ホームドメインの名前は DNS で I-CSCF に解決され、I-CSCF はこの Route を自分のものとして取り除きます（5.3.2.1）。I-CSCF は通話と同じように LIR で HSS に問い合わせ、UE 1 の S-CSCF へ MESSAGE を転送します。S-CSCF はこれを着信側の要求として扱い、UE 1 の Path に沿って送ります。

### 7. UE 1 が 200 を返す

UE 1 は In-Reply-To を自分のショートメッセージと照らし合わせ、**200** を返し（TS 24.341 5.3.1.2）、メッセージを受け付けられたものとして記録します。

submit report はそれ自体が 1 つの要求で、手順 1 の MESSAGE とも、その 202 とも結び付いていません（RFC 3428 2）。そのため、手順 4 の 202 より先に UE 1 に届くことがあります。UE 1 は送った時点から Call-ID を記録しているので、先に届いた submit report も同じように受け取ります。

RP-ACK は RP-DATA への応答で、これが届いた時点で UE の中継層は Wait for RP-ACK の状態を抜けています（TS 24.011 6.3.1）。そのあとで手順 1 の MESSAGE がどうなっても、結果は変わりません。202 が遅れて届いても、届かなくても、2xx 以外の最終応答が届いても、ショートメッセージは受け付けられたままです。

制御 API の `POST /sms` は、MESSAGE が終わった時点で、`GET /sms` が示すとおりのショートメッセージを返します。そのため、応答がすでに `"state": "accepted"` のことがあります。submit report のあとで MESSAGE が失敗したときも、その状態を 200 で返します。UE はその失敗を `"msg":"sms MESSAGE got no 2xx after its submit report"` としてログに出します。先に届いたのが RP-ERROR のときも同じように残り、`"state": "failed"` になります。`POST /sms` が失敗するのは、submit report が届く前に MESSAGE が失敗したときだけです。このときは、UE はそのショートメッセージの記録を残しません。

`internal/ue/sms_test.go` の `TestASubmitReportBeforeTheResponseToTheSubmission` と `TestPhoneAnswersWithTheSubmitReportThatCameFirst` が、これらの順序を試します。

### 8. SC がメッセージを転送し、IP-SM-GW が配達する（TFR と SMS-DELIVER）

SC は SMS-SUBMIT を SMS-DELIVER に作り変えます。送信者の番号を TP-OA に、メッセージを受け取った時刻を TP-SCTS に入れ、本文はそのままです。UE 1 が status report を頼んだので、TP-SRI を立てます。

次に、SC はもう一度 HSS に問い合わせます。これは SMS-GMSC としての SRR です（TS 23.040 8.1.1）。1 つ目はメッセージを受け取る SMS-IWMSC のもので、こちらは配達する SMS-GMSC のものです。そのあいだに利用者が移ったり、いなくなったりすることがあります。HSS は、手順 5 と同じく、この SRR を UE 2 の IP-SM-GW に回します。HSS が送る SRR では、次を見ます。

- **Origin-Host.** SC のままです。End-to-End Identifier も SC の SRR のものです。プロキシは自分の要求を作りません（RFC 6733 6.1.9）。
- **Route-Record.** SC です。HSS が SRR を受け取った相手です（RFC 6733 6.1.9、6.7.1）。ここに自分の名前を見つけた HSS はループと判断し、DIAMETER_LOOP_DETECTED を返します（RFC 6733 6.1.3）。
- **Destination-Host.** IP-SM-GW の Diameter の名前です。HSS は登録のときに保存しています（TS 29.338 5.3.1.1.3）。

HSS は、IP-SM-GW が HSS に開いた接続で IP-SM-GW に届けます。登録した IP-SM-GW がその HSS の台につながっていないか、DIAMETER_TOO_BUSY で応答したときは、つながっている同じ realm のほかの IP-SM-GW に回します。CER で Sh と S6c の両方を名乗った相手です。回す要求の宛先は HSS が決めるもので、IP-SM-GW の台は利用者を 1 つの保存先に置くので、どの台も応答できるためです。どれも応答できなければ、HSS は DIAMETER_UNABLE_TO_DELIVER を返します。IP-SM-GW が自分で送った SRR には HSS が応答し、回しません（TS 23.204 6.4 の NOTE 1）。

IP-SM-GW は手順 R5 で UE 2 を知っていて、UDA の IMSI も持っているので、HSS に問い合わせずにすぐ応答します（TS 24.341 5.3.3.3）。TS 23.204 6.4 の手順 3b と TS 29.338 5.2.1.4 は、IP-SM-GW が毎回自分の SRR で HSS に問い合わせるとしています。この IP-SM-GW は、IP-SM-GW 自身の手順である TS 24.341 5.3.3.3 に従い、利用者を知らない番号のときだけ問い合わせて、HSS の誤りは SC にそのまま返します。IMS のほかのドメインには届けないので、その問い合わせで返る MSC や SGSN は使いません。その SRA には次が入ります。

- **Serving-Node.** IP-SM-GW だけです。番号、Diameter の名前、realm です（TS 23.204 6.4 の手順 3c、TS 29.338 5.3.3.6）。
- **User-Name.** UE 2 の IMSI の代わりの MT Correlation ID です（TS 29.338 Table 5.2.1.1-2）。IMSI と同じ作りです（TS 23.040 3.2.7a）。IMSI の先頭 6 桁、つまり MCC と MNC（MNC が 2 桁なら MSIN の最初の 1 桁を続ける）で、ここでは `001010` です。そのあとに乱数の 9 桁の Sender ID が続きます。IP-SM-GW は、ID を IMSI と一緒に、台のあいだで共有する保存先に 5 分間置きます。同じ数字の ID が生きていれば書かないので、1 つの ID は生きているあいだ 1 人の利用者だけを指します。SC は UE 2 の IMSI を知りません。
- **MWD-Status** は入りません。HSS が UE 2 について何を持っているかを、IP-SM-GW は知らないためです。

HSS はこの応答を、SC の SRR の Hop-by-Hop Identifier に戻して SC に返します（RFC 6733 6.2.2）。SC は IP-SM-GW へ **MT-Forward-Short-Message**（TFR、SGd のコマンド 8388646）でショートメッセージを送ります。TS 29.338 6.2.2 の手順です。

- **Destination-Host.** SRA が返した IP-SM-GW の Diameter の名前です。TFR は必ず宛先のノードを書きます（TS 29.338 6.3.1.2）。
- **User-Name.** SRA の MT Correlation ID です。このような応答のあとで、SMS-GMSC は受信者をこれで表します（TS 23.204 6.4 の手順 4）。IP-SM-GW は、これを手順 R5 で読んだ IMSI に戻し、その IMSI で利用者を見つけます。生きている ID に当たらない User-Name は IMSI とみなします。HSS 自身が応答したあとの TFR は IMSI を運ぶためです（TS 29.338 Table 6.2.2.1/1）。
- **SC-Address.** `12025550100` で、UE へ送る RP-DATA の RP-OA になります。
- **`SM-RP-UI`.** SMS-DELIVER です。

IP-SM-GW は UE 2 を見つけ、ショートメッセージを MESSAGE に入れて送ります（TS 24.341 5.3.3.4.2）。

- **Request-URI.** `tel:+12025550102` で、IMSI に結び付いた tel URI です（TS 23.204 6.4 の手順 6）。
- **Accept-Contact: \*;+g.3gpp.smsip;require;explicit** と **Request-Disposition: no-fork**。
- **P-Asserted-Identity.** IP-SM-GW の SIP URI です。UE 2 は delivery report をここへ送ります。
- **ボディ.** 網から送る RP-DATA で、RP-OA に SC のアドレスがあり、中に SMS-DELIVER が入っています。

この MESSAGE も I-CSCF へ送られ、I-CSCF は LIR で UE 2 の S-CSCF を見つけます。

TFA が時間内に来なければ、SC は同じ TFR を送り直すことがあります。送り直した TFR は、IP-SM-GW のほかの台に届くことがあります。送り直した TFR は、最初のものと同じ Origin-Host と End-to-End Identifier を持ち、ヘッダの T フラグが立っています（RFC 6733 3）。TFR の配達を始めた台は、この 2 つの値にどの配達が当たるかを、IP-SM-GW のすべての台が共有する保存先に 4 分のあいだ置きます。送り直した TFR を受けた台は、UE 2 に自分の MESSAGE を送りません。最初の TFR の配達の結果を待って、同じ TFA を返します。UE 2 が受け取るショートメッセージは 1 つです。ただし、このプロジェクトの SC は、このような送り直しをしません。TFR に応答が来なければ、あとで新しい TFR で試し直します。新しい TFR は別の End-to-End Identifier を持つので、UE 2 がショートメッセージを受け取っていて TFA だけが失われたときは、UE 2 に 2 度届きます（「このプロジェクトで簡略化していること」を参照）。

### 9. S-CSCF が発信者の希望で登録先を選ぶ

今度は S-CSCF が UE 2 を担当します（TS 24.229 5.4.3.3）。UE 2 宛ての MESSAGE に一致する UE 2 の条件は無いので、AS を呼びません（5.4.3.3 の手順 4）。S-CSCF は要求の Accept-Contact を、UE 2 の登録先のパラメータと照らし合わせます（5.4.3.3 の手順 9、RFC 3841 7.2.4）。`require` は一致しない登録先を外し、`explicit` は登録先が `+g.3gpp.smsip` を自分で明示していることを求めます。UE 2 の登録先はこれを持っているので残ります。音声だけを登録した UE なら一致せず、S-CSCF は 480 を返します（`internal/ue/sms_ims_test.go` の `TestShortMessageToAUEWithoutSMSOverIP`）。`no-fork` は登録先を 1 つだけにすることを求めます（5.4.3.3 の手順 10 a、RFC 3841 9.1）。そのあとは通話と同じで、S-CSCF は P-Called-Party-ID を入れ、UE 2 の Path に沿って MESSAGE を送ります。

### 10. UE 2 が 200 を返す

UE 2 は **200** を返します（TS 24.341 5.3.2.3）。これは MESSAGE が届いたことを示すだけです。UE 2 がショートメッセージを受け取ったかどうかは、delivery report で伝えます。

### 11. UE 2 が delivery report を送る

UE 2 は新しい MESSAGE を送ります（TS 24.341 5.3.2.4）。

- **Request-URI と To.** IP-SM-GW です。手順 8 の P-Asserted-Identity から取ります。
- **In-Reply-To.** 手順 8 の Call-ID です。
- **ボディ.** RP-DATA の RP-MR を持つ、端末からの RP-ACK で、中に SMS-DELIVER-REPORT が入っています。メモリが一杯などの理由でメッセージを受け取れない UE は、代わりに RP-ERROR を送ります。

### 12. delivery report が UE 2 の条件で IP-SM-GW に届く

delivery report は、UE 2 が発信する要求で、SMS のボディを持つ MESSAGE です。そのため、UE 2 自身の 2 つ目の条件によって、手順 3 とまったく同じように ODI 付きで IP-SM-GW へ送られます。IP-SM-GW は 202 Accepted を返し（TS 24.341 5.3.3.4.1）、In-Reply-To の Call-ID で配達を見つけます。

手順 8 の TFR に応答が返るのは、ここです。Result-Code 2001 を入れた **TFA** が、ショートメッセージが届いたことを SC に伝えます（TS 23.204 6.4 NOTE 4）。SC はそのメッセージを待ち行列から外し、送信者が頼んでいれば status report を送ります。つまり TFR は配達が終わるまで、ここでは最長 66 秒のあいだ応答を待ちます（66 秒の内訳は 2 つあとの段落にあります）。SC が TFA をそれより長く待つのはこのためです。TS 23.204 6.5a の NOTE 1 は、SMS-GMSC のタイマーが短くて serving node に時間が足りないなら、そのタイマーを延ばすとしています。

TFA を返したあとで、IP-SM-GW は配達を HSS に報告します。UE 2 の MSISDN と TFR の SC-Address を入れ、`IP-SM-GW-SM-Delivery-Outcome` の `SM-Delivery-Cause` を SUCCESSFUL_TRANSFER にした **Report-SM-Delivery-Status**（RDR）です（TS 23.204 6.5 の手順 7、TS 29.338 5.2.3）。HSS は IP-SM-GW からの報告を受けます（TS 23.204 5.3.2）。UE 2 について持っているものを落とし、UE 2 を待っているほかのサービスセンタに知らせます（[メモリに空きができた知らせが失われたとき](#メモリに空きができた知らせが失われたとき)）。HSS が何を持っているかを IP-SM-GW は知らないので、届いた配達はそのたびに報告します。配達できなかったときは、IP-SM-GW と SC の両方が RDR を送ります。HSS は IP-SM-GW の報告の結果を message waiting data に反映し、SC の報告は受けても何も変えません（TS 23.204 6.5a の手順 17 と 19）。流れは[UE 2 がショートメッセージを受け取らない](#ue-2-がショートメッセージを受け取らない)にあります。

TS 23.204 6.5 の手順 3 は、delivery report がショートメッセージを送った IP-SM-GW に届くことを求めています。ここでは DNS がほかの IP-SM-GW のノードを返すこともあります。そこで、IP-SM-GW のどのノードも配達の状態を共有の `Store` 1 つに置き、delivery report を受けたノードが配達を終わらせます（`internal/ipsmgw/network_test.go` の `TestDeliveryReportThroughAnotherIPSMGW`）。delivery report を待つ 64 秒も、配達と一緒に置きます。どのノードも 1 秒ごとに、待ち時間の過ぎた配達を探し、見つけたものを「確認できなかった」として SC に伝えます。そのため、メッセージを送ったノードが止まっても、配達の結果が分からないままにはなりません。TFR を受けたノードは、この 64 秒に、配達を探す間隔の 1 秒と、1 回の探索で `Store` を読み書きする余裕の 1 秒を加えた 66 秒まで、配達の結果を待ちます（`internal/ipsmgw/sgd.go` の `outcomeWait`）。

## status report

UE 1 は SMS-SUBMIT の TP-SRR で status report を頼んだので、delivery report が届くと、SC は UE 1 に SMS-STATUS-REPORT を送ります。

```text
 UE 1     P-CSCF    S-CSCF    I-CSCF   IP-SM-GW   SC   HSS
  |         |         |         |          |    SRR (13)    |
  |         |         |         |          |    |---------->|
  |         |         |         |          |<---------------|  HSS が回した SRR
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

13. 手順 12 の TFA が届くとすぐに、SC は `+12025550101` 宛ての SMS-STATUS-REPORT をその番号の待ち行列に入れ、ふつうのショートメッセージと同じように配達します。送信者についての SRR を出し、HSS がそれを UE 1 を担当する IP-SM-GW に回し、その IP-SM-GW が UE 1 の MT Correlation ID で応答します。SC はその IP-SM-GW へ TFR を送ります。キャプチャでは、この SRR が手順 12 の 202 より先に来ることがあります。status report の TFA のあとで、IP-SM-GW は手順 12 のあとと同じくその配達を HSS に報告します。
14. IP-SM-GW は status report をショートメッセージと同じように送ります（TS 24.341 5.3.3.4.4）。宛先は UE 1 の tel URI で、Accept-Contact と `Request-Disposition: no-fork` を付け、中に SMS-STATUS-REPORT の入った RP-DATA を入れます。SMS-SUBMIT の TP-MR に加えて、受信者を TP-RA に、SC がメッセージを受け取った時刻を TP-SCTS に入れて繰り返します。TP-MR は 8 ビットで一周するので、UE 1 は 3 つが一致したメッセージにだけ報告を記録します。遅れて届いた古い報告が、同じ TP-MR の新しいメッセージの結果として表示されないようにするためです。TP-ST の 0x00 は、受信者がメッセージを受け取ったことを示します（TS 23.040 9.2.3.15）。
15. UE 1 は 200 を返し、手順 11 の UE 2 と同じように、delivery report で status report を受け取ったことを伝えます（TS 24.341 5.3.1.3）。

## UE が受け取れないとき（預かる、知らせる、送り直す）

登録している UE でも、いつもショートメッセージを受け取れるとは限りません。今は届かないと応答することもあれば、入れるメモリが無いと応答することもあります。そのとき SC はショートメッセージを捨てずに預かります。HSS は SC のアドレスを利用者の message waiting data（MWD）に書き、利用者がまた受け取れるようになると SC に知らせます。SC は預かっていたものを配達します（TS 23.040 3.2.6、TS 23.204 6.5a、6.5b、6.6）。

この SC の再送の間隔は 1 時間です（`deploy/compose/sc.yaml` の `retry_delays`）。そのため、下のどの場合も、ショートメッセージを届けるのは再送ではなく知らせのほうです。TS 23.040 3.2.7 の NOTE 5 は、この自発的な再送を運用者に任せています。ここでの再送は、HSS が送った知らせが SC に届かなかったときと、メモリに空きができた UE の知らせが HSS に届かなかったとき（[メモリに空きができた知らせが失われたとき](#メモリに空きができた知らせが失われたとき)）の備えです。UE が戻ったという知らせの代わりにはなりません。下の A4 の印を HSS が持っているあいだは、再送の SRA に DIAMETER_ERROR_ABSENT_USER が返るためです。

シーケンス図はどれも、S-CSCF と UE のあいだの P-CSCF と、I-CSCF が UE 2 の S-CSCF を見つける LIR を省いています。上の配達のシーケンス図にはどちらもあります。下の再登録のシーケンス図だけは、REGISTER が通る P-CSCF を入れ、I-CSCF を省いています。

### UE 2 がショートメッセージを受け取らない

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
  |         |         |<------------------|         |  HSS が回した SRR
  |         |         |------------------>|         |  SRA
  |         |         |         |<--------|         |  SRA
  |         |         |<--------|         |         |  TFR (A8)
  |         |<--------|         |         |         |  MESSAGE SMS-DELIVER
  |<--------|         |         |         |         |
  |------------------------------------------------>|
  |<------------------------------------------------|  200, then MESSAGE delivery report (A9)
  |------------------>|         |         |         |
  |         |         |-------->|         |         |  TFA 2001 (A9)
  |         |         |------------------>|         |  RDR。届いた配達 (A9)
  |         |         |<------------------|         |  RDA
```

- **A1 から A2.** 配達は上の手順 8 と同じで、MESSAGE は UE 2 まで届きます。受け取らない状態の UE 2 が **480（Temporarily Unavailable）** で応答します。delivery report は送りません。480 は受信者が今は要求を受けられないことを表す応答で、利用者を知っていても今は有効な転送先を持たないプロキシやリダイレクトサーバーも返します（RFC 3261 21.4.18）。上の手順 9 の S-CSCF も、`+g.3gpp.smsip` を登録していない UE には 480 を返します。この 480 を UE 2 が作ったことは、キャプチャで最初の 480 が UE 2 から P-CSCF への区間に現れることで分かります。
- **A3.** IP-SM-GW は、MESSAGE で配達できなかったとき、TS 29.311 6.1.4.4.1 に従って SC に結果を返します（TS 24.341 5.3.3.4.2）。TS 29.311 6.1.4.4.1 は 480 を、不在の加入者を表す MAP のユーザーエラーに対応づけます。TS 29.338 7.3.3 はそれを TFA の **DIAMETER_ERROR_ABSENT_USER（5550）** で運びます。IMS での配達が失敗したことを知っているのはこのノードだけなので、IP-SM-GW は自分の UE-Not-Reachable-for-IP（UNRI）も立てます（TS 23.040 2.1.1）。
- **A4.** TFA を返したあとで、IP-SM-GW は **Report-SM-Delivery-Status**（RDR、S6c のコマンド 8388649）で HSS に伝えます。`IP-SM-GW-SM-Delivery-Outcome` の `SM-Delivery-Cause` は ABSENT_USER です（TS 23.204 6.5a の手順 17、TS 29.338 5.2.3.3、5.3.3.19）。HSS は TFR の SC のアドレスを MWD に入れ、自分の UNRI を立てます（TS 23.040 3.2.6）。

  SC も SMS-GMSC として、同じ失敗を RDR で伝えます（TS 29.338 5.2.3.2、TS 23.040 3.2.8）。HSS はこれに 2001 で応答し、何も変えません。この報告の `IP-SM-GW-SM-Delivery-Outcome` が示すとおり IP-SM-GW を通った配達なので、HSS は SMS-GMSC の代わりに IP-SM-GW の報告を受けるからです（TS 23.204 6.5a の手順 19、5.3.2）。2 つの報告は、どちらが先に来ることもあります。

  IP-SM-GW は HSS が何を持っているかを知らないので、こうした失敗はそのたびに報告します。報告は 1 回だけ送ります。報告が失われると MWD に SC は入らず、ショートメッセージは SC の次の再送を待ちます。

  TFA と報告への応答のあいだに UE 2 が現れると、A6 の Ready-For-SM は、まだ SC を持たない HSS に届き、そのあとの報告が HSS の UNRI を立てます。そこで IP-SM-GW は、報告に応答が返ったときに自分の UNRI を見ます。印が無くなっていれば、UE_PRESENT の Ready-For-SM をもう一度 HSS に送り、HSS は SC に知らせます（TS 23.204 6.5b の手順 2）。

  UNRI が立っているあいだ、HSS は UE 2 の serving node を持ちません。SRR を回さず、自分で DIAMETER_ERROR_ABSENT_USER を返します。今問い合わせたサービスセンタを、また失敗する IP-SM-GW へ向かわせないためです（TS 29.338 5.2.1.3）。
- **A5.** `{"available": true}` でまた受け取るようになります。そのあと UE 2 が出した要求が IP-SM-GW に届けば、中身が何であれ、UE がそこにいることが分かります（TS 23.204 6.5b の手順 2）。ここでは UE 2 自身のショートメッセージを使います。その OFR はシーケンス図では省いています。再登録でも同じことが分かります。次の場合で示します。
- **A6.** IP-SM-GW は自分の UNRI を落とし、`Alert-Reason` が UE_PRESENT の **Ready-For-SM** を S6c で HSS に送ります。実際の網は、この知らせを MAP の READY_FOR_SM で送ります（TS 23.204 6.5b の手順 2d、TS 29.002 12.4.1）。S6c にも Sh にもこの知らせのコマンドは無く、このプロジェクトは MAP を話しません。そこで Ready-For-SM は、このプロジェクトが独自に決めたコマンドにしてあります。コマンドコードは、RFC 6733 11.2.1 が実験用に取ってある 16777214 です（[このプロジェクトで簡略化していること](#このプロジェクトで簡略化していること)）。

  Wireshark はこれを知らないコマンドとして表示し、辞書に無いという警告を付けます。中の AVP は標準のもので、Wireshark はそれをデコードします。`User-Identifier` は RDR と同じく UE 2 を MSISDN で示し、`IP-SM-GW-Number` は IP-SM-GW を示します。`Alert-Reason` は、MME が S6a で同じことを HSS に伝えるときの AVP です（TS 29.272 7.3.83）。

  HSS が動くのは、その番号が UE 2 の登録している IP-SM-GW の番号のときだけです。HSS は ALR を送り終えるのを待たずに Ready-For-SM に応答するので、キャプチャでは、その応答が ALR より先に来ることがあります。
- **A7.** HSS は UNRI を落とし、MWD にあるサービスセンタすべてに **Alert-Service-Centre**（ALR、S6c のコマンド 8388648）を送ります。送り先は、そのサービスセンタが開いた接続です（TS 29.338 5.2.2、TS 23.040 3.2.6 の 2c）。ALA が返ったアドレスは MWD から消えます。HSS は、サービスセンタの Diameter の名前を `deploy/compose/hss.yaml` の `service_centres` でアドレスから引き、Destination-Host に入れます（TS 29.338 5.3.1.2）。複数台で動かすサービスセンタは、`hosts` に台ごとの名前を並べます。HSS はその順に知らせを送り、成功の ALA を返した台で止めます。どの台も同じショートメッセージを預かっているので、どの台が配達してもかまいません。ほかの網のサービスセンタの項目には、その網の `realm` も書きます。その通知は、網の Diameter Edge Agent を通って届きます（[Diameter Edge Agent（DEA）](interconnect.md#diameter-edge-agentdea)）。
- **A8.** 知らせを受けた SC は、その番号の待ち行列を再送の間隔を待たずにすぐ配達に回します。UNRI が落ちた今、HSS は SRR をまた IP-SM-GW に回し、SC は預かっていたショートメッセージを、IP-SM-GW の応答の新しい MT Correlation ID で TFR に入れて送ります。SC は知らせに応答する前に配達を始めるので、SRR が ALA より先に来ることがあります。
- **A9.** 今度は UE 2 が受け取ります。delivery report が配達を終わらせ、TFA は 2001 になります。手順 11 と 12 と同じです。IP-SM-GW は配達を HSS に報告します。印はもう落ちているので、HSS で変わるものはありません。

### UE 2 が登録し直すだけのとき

戻ったことを示すために、UE が何かを送る必要はありません。上の A1 から A4 のあと、UE 2 の制御 API に `{"available": true}` を送り、続けて `POST /register` を送ると、UE 2 は登録し直し、ほかには何もしません。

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

- **C1.** UE 2 は、登録の期限が切れる前に登録し直します。UE は本来これを自分で行い、`POST /register` はそれをすぐに行わせます。登録先には、前と同じく `+g.3gpp.smsip` が付いています。
- **C2.** S-CSCF は、ほかの再登録と同じく、IP-SM-GW に第三者 REGISTER を送ります。IP-SM-GW が購読を更新する SUBSCRIBE と、S-CSCF の NOTIFY は、シーケンス図では省いています（[再登録と登録の解除](#再登録と登録の解除)）。どれも状態が変わらないので、PUR は送られません（TS 24.341 5.3.3.2）。
- **C3.** 登録は、UE がそこにいることを示します（TS 23.204 6.5b の手順 2a）。IP-SM-GW は、A3 で立てた UE 2 の UNRI をまだ持っているので、それを落として、A6 と同じ知らせを HSS に送ります。MAP の READY_FOR_SM の代わりにこのプロジェクトが決めたコマンド、Ready-For-SM です。
- **C4.** HSS は自分の UNRI を落とし、A7 と同じく SC に知らせます（TS 23.040 3.2.6 の 2c）。C3 の知らせが無ければ、UE 2 が登録し直すだけのあいだ、UNRI を落とすものはありません。SC の SRR には毎回 DIAMETER_ERROR_ABSENT_USER が返り、UE 2 宛ての新しいショートメッセージの SRR にも同じものが返ります。

送り直しは A8 と A9 と同じです。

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

- **B1 から B2.** UE 2 は MESSAGE に **200** で応答します。ショートメッセージはそこまで届いています。そのあと delivery report を送り、その **RP-ERROR の RP-Cause は 22**（memory capacity exceeded）、中の SMS-DELIVER-REPORT の TP-FCS は `0xD3` です（TS 24.011 Table 8.4 part 2、TS 23.040 9.2.3.22）。ショートメッセージの中身は残さず、網へ知らせを送るべき状態になります。
- **B3.** IP-SM-GW は TFA に **DIAMETER_ERROR_SM_DELIVERY_FAILURE（5555）** と、`SM-Enumerated-Delivery-Failure-Cause` の MEMORY_CAPACITY_EXCEEDED を入れて返します（TS 29.338 7.3.8、Table 6.2.2.1/2）。
- **B4.** IP-SM-GW は `SM-Delivery-Cause` に UE_MEMORY_CAPACITY_EXCEEDED を入れた RDR で伝えます（TS 23.204 6.5a の手順 17）。HSS は SC のアドレスを MWD に入れ、利用者のメモリ不足の印（MCEF）を立てます（TS 23.040 3.2.6 の 1e）。UNRI は立てません。UE には届いており、入れる場所が無いだけだからです。SC の RDR は、A4 と同じく何も変えません。
- **B5.** `{"full": false}` で、UE は送るべき知らせを送ります。IP-SM-GW 宛ての MESSAGE に入れた **RP-SMMA** です（TS 24.011 7.3.2、TS 24.341 5.3.2.5）。
- **B6 から B7.** IP-SM-GW はこの知らせを、A6 と同じく、このプロジェクト独自のコマンド Ready-For-SM で HSS に渡します。MAP なら alert reason が memoryAvailable の READY_FOR_SM にあたるもので、`Alert-Reason` は UE_MEMORY_AVAILABLE です（TS 23.204 6.6 の手順 3、TS 24.341 5.3.3.4.1）。HSS は MCEF と UNRI を落とし、MWD のサービスセンタに知らせます（TS 23.040 3.2.6 の 2f）。
- **B8.** IP-SM-GW は、B5 の MESSAGE には、知らせを HSS に渡す前にすぐ 202 で応答しています。UE からのどの MESSAGE にも同じように応答します。RP-ACK は別の MESSAGE で送ります。それを UE に送るのは、HSS が知らせを受け取ったあとです。そのため、知らせが届いていないのに届いたと UE に伝えることはありません。届かなかった知らせには、RP-ACK の代わりに RP-ERROR を返します。原因は、HSS の誤りごとに TS 23.040 11.2 が決める値です。HSS の知らない番号には RP-Cause 30（unknown subscriber）、Ready-For-SM を持たない HSS には 69（requested facility not implemented）、応答しなかった HSS と、知らせを受け取れなかった HSS には 38（network out of order）を返します。どの場合も、UE は知らせを送るべきものとして持ち続けます。

送り直しは A8 と A9 と同じです。HSS が IP-SM-GW に回す SRR、SC が預かっていたショートメッセージの TFR、それを終わらせる delivery report、そして IP-SM-GW の報告が続きます。

### メモリに空きができた知らせが失われたとき

RP-SMMA は途中で失われることがあります。すると UE 2 にはメモリの空きがあるのに、HSS では MCEF が立ったままになります。MCEF が立っているあいだは、UE 2 が登録しても SC には知らせが行きません（TS 23.040 3.2.6 の 2c）。ショートメッセージがもう一度送られるのは、SC の再送のときだけです。

```text
 S-CSCF    I-CSCF    IP-SM-GW  SC        HSS       UE 2
  :         :         :         :         :         :  B1 to B4: the memory is full, and the SC holds the short message
  :         :         :         :         :         :  UE 2 has memory again, and its RP-SMMA is lost
  |         |         |         |-------->|         |  SRR at the retry (D1)
  |         |         |<------------------|         |  HSS が回した SRR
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

- **D1.** `retry_delays` の間隔のあとに再送が来ます。メモリ不足では UNRI が立たないので、HSS は SRR を IP-SM-GW に回し、IP-SM-GW が自分のアドレスと MT Correlation ID で応答します。その応答に **MWD-Status** はありません。HSS はこの利用者の MCEF を立てていますが、SC はそれを知りません。
- **D2.** A8 と A9 と同じ配達です。今度は UE 2 がショートメッセージを受け取り、TFA は 2001 になります。
- **D3.** TFA のあとで、IP-SM-GW は配達を HSS に報告します。届いた配達はそのたびに報告します（TS 23.204 6.5 の手順 7）。`IP-SM-GW-SM-Delivery-Outcome` の `SM-Delivery-Cause` が SUCCESSFUL_TRANSFER の RDR です（TS 29.338 5.2.3.1、5.3.3.19）。HSS は MCEF を落とし、SC のアドレスを MWD から消し、MWD に残っているほかのサービスセンタに知らせます（TS 23.040 3.2.6 の 2g と 2h）。SMS-GMSC も、MWD-Status に印が見えればこのような配達を自分で報告します（TS 23.040 10.1 の operation 3）。このプロジェクトの SC もそうします。この網では、SRA は MWD-Status の無い IP-SM-GW の応答なので、報告するのは IP-SM-GW です。SC が報告しても、HSS はその中身を無視します。

D3 が無いと、MCEF は立ったままです。あとで UE 2 が一度届かなくなって戻っても、その登録では誰にも知らせが行かず、そのとき預かったショートメッセージは次の再送まで待つことになります。IP-SM-GW はこの報告を 1 回だけ送ります。RDA が返っても返らなくても、ショートメッセージは UE 2 に届いています。報告を受け取れなかった HSS は、UE 2 が次にメモリの空きを知らせるか、あとの配達の報告が来るまで、MCEF を立てたままにします。

`internal/ipsmgw/chain_test.go` の `TestARetryAfterAFullMemoryClearsTheFlag` が、再送の間隔を 1 秒にしてこの手順を動かします。この網では、再送は 1 時間後です。知らせで動いた送り直しでは、知らせの前に MCEF が落ちているので、A9 の報告で落とすものはありません。

## 失敗するとき

送信者に何を返すかは、IP-SM-GW と SC が決めます。それぞれの場合に起きることは次のとおりです。

| 場合 | 起きること | UE 1 が受け取るもの |
| --- | --- | --- |
| 番号を持つ加入者がいない（`+12025550198`） | 手順 5 の SRA が DIAMETER_ERROR_USER_UNKNOWN（5001）になり、OFA は DIAMETER_ERROR_SM_DELIVERY_FAILURE と理由 INVALID_SME-ADDRESS でショートメッセージを断る。 | RP-Cause 1（unassigned number）の RP-ERROR で、中の SMS-SUBMIT-REPORT の TP-FCS は 0xC3（invalid SME address）である submit report（TS 24.011 Table 8.4、TS 23.040 9.2.3.22）。配達は試みない。 |
| 受信者が登録していない（`+12025550103`） | 加入者 3 はいるので、SC はメッセージを受け取り、submit report は RP-ACK になる。この利用者には IP-SM-GW が登録されていないので、SC の SRR には毎回 DIAMETER_ERROR_ABSENT_USER（5550）が返り、HSS は SC のアドレスを MWD に残す（TS 29.338 5.2.1.3）。 | まだ何も返らない。SC がショートメッセージを預かり、加入者 3 が登録したときに HSS の知らせで配達する。UE 1 の `ue sms -status-report` は待つのをあきらめる。status report が来るのは、ショートメッセージが届いたとき、または 72 時間の有効期間が切れたときである。 |
| 受信者に届かない、またはメモリに空きが無い | 上の[UE が受け取れないとき（預かる、知らせる、送り直す）](#ue-が受け取れないとき預かる知らせる送り直す)のとおり。 | まだ何も返らず、知らせで動いた配達が終わったあとに status report が返る。 |
| 経路の問い合わせへの応答のあと、TFR の前に受信者が登録を解除した | TFR は、IP-SM-GW が知っている利用者に払い出した MT Correlation ID を名指している。そのため IP-SM-GW は DIAMETER_ERROR_USER_UNKNOWN ではなく DIAMETER_ERROR_ABSENT_USER で応答する（TS 29.338 6.2.2.2、TS 23.204 6.5b）。続きは[TFR の前に受信者が登録を解除したとき](#tfr-の前に受信者が登録を解除したとき)。 | まだ何も返らない。受信者がまた登録したときに、HSS の知らせで配達する。 |
| RP-DATA をデコードできない | IP-SM-GW は 202 を返してから断る。 | RP-Cause 96（invalid mandatory information）の RP-ERROR（TS 24.341 5.3.3.4.1、TS 24.011 9.3.4）。 |
| RP-DA がこの IP-SM-GW の SC の番号でない | IP-SM-GW は 202 を返してから、SC に渡さずに断る。SC の番号は電話番号の番号計画（E.164）で書く決まりなので（TS 23.040 9.1.2.5）、ほかの番号計画の RP-DA も断る。TS 24.011 には網が知らない SC を示す理由が無いので、この IP-SM-GW は転送を断ったことを示す理由を返す。 | 番号が違うときは RP-Cause 21（short message transfer rejected）の RP-ERROR、番号計画が違うときは RP-Cause 96（invalid mandatory information）の RP-ERROR（TS 24.341 5.3.3.4.1、TS 24.011 Table 8.4）。 |
| P-Asserted-Identity に tel URI が無い | IP-SM-GW は 202 を返してから、SC に渡さずに断る。SC に伝える送信者の E.164 番号が無く（TS 24.341 5.3.1.2 NOTE 2）、その利用者はショートメッセージに加入していないものとして扱う。 | RP-Cause 50（requested facility not subscribed）の RP-ERROR（TS 24.011 Table 8.4）。 |
| delivery report の `In-Reply-To` が、IP-SM-GW の送ったどのショートメッセージも指していない | IP-SM-GW が送っていないショートメッセージか、配達がすでに終わったショートメッセージへの報告なので、IP-SM-GW は受け付けない。 | UE 1 ではなく、報告を送った UE が 488 Not Acceptable Here を受け取る（TS 24.341 5.3.3.4.1）。 |

デコードできない RP-DATA は、`internal/ipsmgw/network_test.go` の `TestShortMessagesThatFail` が IMS 全体を通して確かめています。RP-DA と tel URI で断る場合は `internal/ipsmgw/ipsmgw_test.go` の `TestShortMessageRefused` が、488 は `internal/ipsmgw/deliver_test.go` の `TestDeliveryReportForNoDelivery` が IP-SM-GW だけを動かして確かめています。

### TFR の前に受信者が登録を解除したとき

TFA のあとで、ID と一緒に持っている経路の問い合わせの MSISDN で不在を HSS に報告し、HSS は SC のアドレスを MWD に残します（TS 23.204 6.5a の手順 17）。IP-SM-GW が ID を払い出したことのない IMSI を名指す TFR には、今までどおり DIAMETER_ERROR_USER_UNKNOWN で応答します。

## IP-SM-GW を運用から外す

運用者は、ノードが受け持っているものを切らずに、そのノードを運用から外せます。ノードは新しいものを受けず、始めたものは続け、それが無くなるのを待ちます。これをドレインと呼びます。

IP-SM-GW が 1 つの SIP トランザクションより長く持つものは、すべて保存先にあります。配達の報告を待っている配達と、報告をあきらめる時刻、それに利用者の登録状態への購読です。商用の網は、フィルタ条件がサーバーとして書く 1 つの名前の後ろに IP-SM-GW を何台も置き、DNS が新しい要求を振り分けます。保存先にあるものはどれも 1 台に結び付いていないので、配達の報告は DNS が導いた台に届き、NOTIFY も同じです。SUBSCRIBE の Contact はその 1 つの名前で、1 台を指していません。運用者が外した台に残るのは、その時点で手元にある仕事だけです。

この操作のために、IP-SM-GW のノードはポート 8085 で保守用の API を出します。`deploy/compose/ipsmgw.yaml` の `maintenance` の節が決める待ち受けです。この API はパスワードを求めないので、ポートをホストに公開していません。要求は IP-SM-GW のコンテナの中から送ります。管理上の状態（administrative state）の値は TS 28.622 5.3.1 のものです。ITU-T X.731 8.1.1.3 では、`UNLOCKED` は利用者への仕事を認め、`SHUTTINGDOWN` は今ある利用だけを認め、`LOCKED` は利用者への仕事を禁じます。この IP-SM-GW は、`UNLOCKED` でないあいだ新しいものを始める要求だけを拒否し、`LOCKED` になったあとも、始めたものを終わらせます（手順 2 のあとの一覧）。

1. IP-SM-GW を shut down します。

   ```sh
   docker compose exec ipsmgw sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/ipsmgw/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   応答の最後に IP-SM-GW の状態が入ります。手元に何もなければ、その場で `LOCKED` になります（X.731 7.1.3.3）。ここまでの手順が終わっていれば、手元には何もありません。

   ```json
   {"role":"ipsmgw","administrative_state":"LOCKED","operational_state":"ENABLED","users":0}
   ```

   `users` が 1 以上なら、応答は `SHUTTINGDOWN` になり、その仕事が終わった時点で `LOCKED` に移ります。どちらでも、ここから先は新しい仕事を受けません。

   `users` は、この台が手元に持っていて、まだ終わっていない仕事の数です。次のものを数えます。

   - 応答している途中の要求
   - 最終応答を待っている自分の SUBSCRIBE とその更新
   - 利用者からの MESSAGE のあとで、この台が届かなかった利用者が戻ったことを HSS に伝えているもの
   - SC から渡された配達のうちショートメッセージを運ぶ MESSAGE の最終応答を待っているもの
   - 報告を待つ時間が切れてこの台が終わらせることにした配達
   - SGd で届いたショートメッセージのうちまだ応答を返していないもの

   要求を数え始めるのは、受けると決めたあとです。

   配達の報告を待っている時間は数えません。配達とその時間は保存先にあるので、報告は届いた台が扱い、時間が切れればどの台でも配達を終わらせられます。この台を止めても何も失われません。

   SGd で届いたショートメッセージを除けば、数えるものはどれも SIP のトランザクション数回で終わるので、それを持っていない shut down はすぐに `LOCKED` に移ります。SGd で届いたショートメッセージは、その配達が終わるまで数え続けます。仕事が続けて来るときに、どちらも区切るのが、要求に書く `timeout_seconds` です。

   `operational_state` は IP-SM-GW が働けるかを示します（TS 28.622 5.3.3）。Sh の要求を受ける HSS があるあいだは `ENABLED` で、無ければ `DISABLED` です。HSS が無いと、利用者がショートメッセージを受け取ることを登録できないためです。サービスセンタの無い構成では、ノードの中の SC のスタブも、宛先の番号を持つ利用者を調べられません。

   サービスセンタそのものは、運用の状態に入りません。サービスセンタがどの台も応答しないあいだも、IP-SM-GW は `ENABLED` のままで、UE からのショートメッセージには RP-Cause 41（temporary failure）の RP-ERROR を返します。ノード全体の状態は `docker compose exec ipsmgw wget -qO- http://127.0.0.1:8085/maintenance/v1/state` で見られます。

2. UE 1 からショートメッセージを送ります。

   ```sh
   docker compose run --rm ue sms +12025550102 "Is anyone on duty?"
   ```

   UE 1 は登録し、`ue sms` は `MESSAGE answered 500 Server Internal Error` で終わります。

```text
 UE 1       P-CSCF    S-CSCF    IP-SM-GW
 |  REGISTER  |         |          |
 |----------->|-------->|          |  登録そのものは断られない
 |  200       |  200    |          |
 |<-----------|<--------|          |
 |            |         | REGISTER（第三者）
 |            |         |--------->|
 |            |         |  503 Retry-After: 30
 |            |         |<---------|
 |  MESSAGE   |         |          |
 |----------->|-------->|          |  tel:+12025550100（SC の PSI）
 |            |         |--------->|  SMS-SUBMIT を載せた RP-DATA
 |            |         |  503 Retry-After: 30
 |            |         |<---------|
 |  500       |  500    |          |  IP-SM-GW の 503 を、プロキシが 500 にして返す
 |<-----------|<--------|          |
```

- **IP-SM-GW は 503 Service Unavailable に Retry-After: 30 を付けて返します。** 第三者 REGISTER にも MESSAGE にもです。どちらもこの台では始まっていません。第三者 REGISTER が作る購読も、ショートメッセージが始める配達も保存先にあり、どの台からも見えるためです。Retry-After は、クライアントがこのサーバーにほかの要求を送らずにいる秒数です（RFC 3261 21.5.4）。値を決めた仕様はありません。30 秒はこのプロジェクトが選んだ値です。
- **S-CSCF は次の台へ送ります。** IP-SM-GW の名前について DNS が返した次の台です（RFC 3263 4.3）。送る先が残っていないときに初めて、503 が S-CSCF に返ります。この網は 1 台で動かしています。
- **登録はそのまま残ります。** 第三者 REGISTER を送るフィルタ条件は SESSION_CONTINUED なので、サーバーが失敗すると、S-CSCF は優先度の低い条件へ進みます（TS 24.229 5.4.1.7）。UE 1 は登録されていて、発信も着信もできます。できなくなるのは SMS です。どの IP-SM-GW も UE 1 の登録状態を購読していないので、ショートメッセージを受け取ることを HSS に伝えた台がありません。次の再登録の第三者 REGISTER が購読します。
- **ショートメッセージは 500 Server Internal Error で終わります。** MESSAGE の条件は SESSION_TERMINATED なので、S-CSCF は優先度の低い条件へ進まず、IP-SM-GW の応答を UE へ返します（TS 24.229 5.4.3.2）。プロキシは 503 を転送せずに 500 にするので（RFC 3261 16.7 の手順 6）、Retry-After は IP-SM-GW と S-CSCF のあいだで止まります。IP-SM-GW を飛ばして先へ進んでも、届く先はありません。Request-URI は UE が宛てた SC の PSI ですが（TS 24.341 5.3.1.2 の項目 a）、この網のサービスセンタは Diameter しか話さないので、その識別子に宛てた SIP の要求に応答するノードが無いためです。TS 24.341 5.3.1.2 は、この MESSAGE に失敗の応答が返ったときの UE の扱いを決めていません。別の MESSAGE で来る submit report を受け取ることだけを決めています。UE シミュレータは応答コードを表示して終わり、送り直しません。

`UNLOCKED` でないあいだ、IP-SM-GW は始まっているものを続け、新しく始まるものを断ります。

続けるものは次のとおりです。

- **配達の報告を運ぶ MESSAGE**: MESSAGE はどれもダイアログの外から届きますが、この MESSAGE は `In-Reply-To` でほかと見分けられます（TS 24.341 5.3.2.4 の項目 d）。この網がすでに配達したショートメッセージに対する RP-ACK か RP-ERROR で、始まっている配達の終わりです。503 を返すと、その配達はタイマーが切れるまで待ち、SC は、UE が受け取っていたショートメッセージについて失敗を受け取ることになります。`In-Reply-To` がこの網のどの配達も指していない報告も受け取り、[失敗するとき](#失敗するとき)の 488 Not Acceptable Here を返します。報告と新しいショートメッセージを見分けるのはこのヘッダで、ほかの台にもその配達は無いためです。
- **登録状態への購読の NOTIFY**: この網が送った SUBSCRIBE のダイアログの中にあり、その続きです。最初の NOTIFY がそのダイアログを完成させ、どの NOTIFY も、利用者がショートメッセージを受け取る登録先を今も持っているかを伝えます（上の R4）。503 を返すと、その内容は次の NOTIFY まで失われ、HSS には合わなくなった登録が残ります。
- **ノードの中にある SC のスタブが渡す配達**: サービスセンタを置かない構成のものです。スタブが頼むのは、その仕事を始めた台だけです。この台が UE から受け取ったショートメッセージの SMS-DELIVER と、この台が終えた配達の status report です。サービスセンタが SGd で持ち込むショートメッセージは断ります。そのサービスセンタは、ほかの台に頼めるためです。
- **報告を待つ時間が切れた配達**: 自分が送ったものも、ほかの台が送ったものもです。SC はどの配達の結果も待っています。報告が来なかった配達は、どこかの台が終わらせるまで結果を持ちません。

503 を返すものは次のとおりです。

- **第三者 REGISTER**: 登録、再登録、登録の解除のどれもです（上の R2）。登録と再登録を断ると、そのあとに作るはずだった登録状態の購読が無いままになります。その購読は、次の再登録の第三者 REGISTER が作ります。再登録を断ると、ショートメッセージを届けられなかった UE が戻ったという知らせ（上の C3）も、次の再登録まで出ません。登録の解除は、断っても失うものがありません。IP-SM-GW はこれに 200 OK を返すだけで、ほかに何もしないためです。購読は S-CSCF が自分の NOTIFY で終わらせます（上の[再登録と登録の解除](#再登録と登録の解除)）。この NOTIFY は、購読が保存先にあるのでどの台に届いても扱え、ダイアログの中にあるのでドレイン中の台も受け取ります。受け取った台が購読を消し、利用者がショートメッセージを受け取らなくなったことを HSS に伝えます。
- **UE が送ったショートメッセージと、UE にメモリが戻ったことを知らせるもの**: どちらもショートメッセージの転送を始めます。

IP-SM-GW が受けないメソッドは、運用から外しても 405 Method Not Allowed のままです。運用から外したからといってそのメソッドを扱えるようになるわけではなく、次の台も同じ応答を返すためです。

Diameter の側では、HSS が回してくる経路の問い合わせと、サービスセンタが SGd で持ち込むショートメッセージを DIAMETER_TOO_BUSY（3004）で断ります。これは、動いてはいるが、自分を名指しした要求に応えられないノードの応答です。RFC 6733 7.1.3 は、この応答を受けたノードに、ほかの相手へ送ってみさせます。プロトコルエラー（3xxx）の Result-Code はどれも、E ビットを立てた応答で返ります（7.2）。Wireshark では `diameter.flags.error == 1` と表示されます。

まだ何も始まっていないので、HSS は問い合わせを、つながっている同じ realm の IP-SM-GW のほかの台に回し、その台が自分のアドレスで応答します。問い合わせに応答したあとで運用者がその台を外したときは、TFR がそれでもその台に届きます。そのときは、サービスセンタが同じ TFR を IP-SM-GW のほかの台へ送ります。送る先は、同じ realm にあり、SGd でサービスセンタにつながっている台です。IP-SM-GW の台は利用者と MT Correlation ID を 1 つの保存先に置くので、どの台も MT Correlation ID から利用者を見つけます。

TFA が届かなかったためにサービスセンタが送り直した TFR のコピーは、新しい配達ではありません。その台が前に受けた TFR のコピーなら、運用から外れているあいだも、最初の TFR の結果で応答するか、その結果を待って応答します。DIAMETER_TOO_BUSY で断ると、サービスセンタは配達が始まっていないと受け取り、ほかの台が無ければ、同じショートメッセージをもう一度配達することになるためです。IP-SM-GW が受けないコマンドは、メソッドの 405 と同じく DIAMETER_COMMAND_UNSUPPORTED（3001）のままです。

```text
 SC          IP-SM-GW 1     IP-SM-GW 2     UE 2
  :             :              :              :  HSS が問い合わせを IP-SM-GW 1 に回し、IP-SM-GW 1 が応答した
  |  TFR        |              |              |  Destination-Host は問い合わせに応答した台
  |------------>|              |              |
  |  TFA 3004   |              |              |  DIAMETER_TOO_BUSY。まだ何も始まっていない
  |<------------|              |              |
  |  TFR        |              |              |  Destination-Host は同じ realm のほかの台
  |--------------------------->|              |
  |             |              |  MESSAGE     |  手順 8 と同じく CSCF を通る
  |             |              |------------->|
  |  TFA 2001   |              |              |  配達の報告が届いてから
  |<---------------------------|              |
```

- **切り替えるのはサービスセンタで、Diameter の経路ではありません。** TFR は Destination-Host で台を名指しします（TS 29.338 6.3.1.2）。宛先の決まった要求なので、Diameter のエージェントはほかのサーバーへ回せず、宛先が使えなければ DIAMETER_UNABLE_TO_DELIVER を返します（RFC 6733 5.5.4）。ほかの台を選べるのは送り手です。
- **サービスセンタが接続を持たない台**、つまり止まった台も、同じように飛ばします。その台へは TFR を送りません。
- **送ったのに応答が無かった TFR は、ほかの台へ送りません。** その台がもう配達しているかもしれず、UE に 2 回届くためです。サービスセンタはショートメッセージを預かり、次の再送で送ります。
- **HSS は、問い合わせをまず利用者を登録した台に回し続けます。** 利用者がショートメッセージを受け取れるかどうかが変わるまでです（TS 24.341 5.3.3.2）。運用から外した台は DIAMETER_TOO_BUSY で応答し、HSS はほかの台に回します（`internal/ipsmgw/chain_test.go` の `TestShortMessageForAShutDownIPSMGWGoesThroughAnother`）。

この網は IP-SM-GW を 1 台で動かしているので、HSS にもサービスセンタにもほかに試す台がありません。SRA は DIAMETER_TOO_BUSY になり、IP-SM-GW を運用から外しているあいだ、利用者へのショートメッセージは次の再送を待ちます。2 台で動かす様子は、`internal/ipsmgw/chain_test.go` の `TestShortMessageForAShutDownIPSMGWGoesThroughAnother` が確かめています。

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

管理上の状態はノードのプロセスにあります。起動し直したノードは `UNLOCKED` です。`scripts/e2e-maintenance-sms.sh` がこの手順を実行し、キャプチャを確かめます。

## サービスセンタを運用から外す

サービスセンタは、預かっているショートメッセージを宛先ごとに保存先に置き、宛先ごとに次に試す時刻も置きます。どの台もショートメッセージを受け取れ、どの台も配達できます。商用の網は 1 つの保存先の上でサービスセンタを何台も動かし、serving node はそのすべてと Diameter の接続を持ちます。台が自分のものとして持つのは、配達を試しているあいだだけです。そのあいだ、台は宛先のリースを持ち、台が止まればリースは期限で切れます。そのため、運用者が外した台が終えるのは、始めた配達の試行だけです。ほかの仕事はすべて、保存先を通して運用中の台へ移ります。

サービスセンタは、ショートメッセージを応答で断れません。IP-SM-GW の OFR はサービスセンタの realm だけを書き、Destination-Host を書きません（TS 29.338 6.3.1.1）。要求をほかのノードへ回させる応答の DIAMETER_TOO_BUSY は、1 つのサーバーを名指しした要求にしか使えません（RFC 6733 7.1.3）。TS 29.338 6.2.1.1 が応答に定める失敗の原因は、ショートメッセージそのものを断るものです。「Service Centre congestion」は UE に RP-Cause 42（congestion）として届き（TS 24.011 Table 8.4）、ショートメッセージはほかの台へ移りません。そこでサービスセンタは、HSS と同じく、Diameter の接続で運用から外れます（[HSS を運用から外す](registration.md#hss-を運用から外す)）。

サービスセンタのノードも、ポート 8085 で同じ保守用の API を出します。`deploy/compose/sc.yaml` の `maintenance` の節が決める待ち受けで、Prometheus が指標を集めるのと同じ待ち受けです。要求はサービスセンタのコンテナの中から送ります。

1. サービスセンタを shut down します。

   ```sh
   docker compose exec sc sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/sc/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   手元に何もなければ、その場で `LOCKED` になります（X.731 7.1.3.3）。ここまでの手順が終わっていれば、手元には何もありません。

   ```json
   {"role":"sc","administrative_state":"LOCKED","operational_state":"ENABLED","users":0}
   ```

   `users` は、サービスセンタが応答している途中の OFR と知らせ（応答を送り出すまで）と、リースを持っている宛先（配達の試行が終わるまで）の数です。試行には、経路の問い合わせ、TFR、失敗したときの HSS への報告が入ります。IP-SM-GW は、UE が配達の報告を送るか、報告を待つ時間が切れるまで TFR に応答しないので、1 回の試行が 1 分以上かかることもあります。預かっているショートメッセージは数えません。保存先にあり、どの台でも配達できるためです。`operational_state` は、サービスセンタの S6c の要求を受ける HSS があるあいだは `ENABLED` で、無ければ `DISABLED` です。HSS が無いと、ショートメッセージの宛先を確かめることも、宛先を受け持つノードを調べることもできないためです。運用中なのにノードが Diameter の接続を待ち受けていないときも `DISABLED` になります。

2. UE 1 からショートメッセージを送ります。

   ```sh
   docker compose run --rm ue sms +12025550102 "Is the Service Centre in?"
   ```

   UE 1 は登録し、`ue sms` は `the SC refused the short message: RP-Cause 41, TP-FCS 0x0` で終わります。

```text
 UE 1      CSCF      IP-SM-GW     SC
  |          |          |  DPR、Disconnect-Cause は REBOOTING
  |          |          |<---------|  手元に何もない shut down
  |          |          |  DPA     |
  |          |          |--------->|  接続が閉じる
  |          |          |  Tc ごとの新しい接続は断られる
  |          |          |----x     |
  |  MESSAGE |          |          |  SMS-SUBMIT を載せた RP-DATA
  |--------->|--------->|          |
  |  202     |  202     |          |
  |<---------|<---------|          |  サービスセンタへの接続が無いので OFR は出ない
  |  MESSAGE |          |          |  RP-Cause 41 の RP-ERROR
  |<---------|<---------|          |
```

- **サービスセンタは、serving node が開いた接続をそれぞれ閉じます。** `Disconnect-Cause` を `REBOOTING` にした Disconnect-Peer-Request（DPR）を送り、Disconnect-Peer-Answer（DPA）が返ると接続が閉じます（RFC 6733 5.4）。shut down のあと、ノードは Diameter の待ち受けのソケットを持ちません。IP-SM-GW は Tc（30 秒、RFC 6733 2.1）ごとに接続し直そうとし、トランスポートの段階で断られます。`REBOOTING` は、IP-SM-GW が戻ってきてよいことを示す原因です（5.4.3）。
- **IP-SM-GW は、接続を持っている次のサービスセンタの台へ OFR を送ります。** この網は 1 台なので送る先が残らず、IP-SM-GW は RP-Cause 41（temporary failure）の RP-ERROR を UE に返します（TS 24.011 Table 8.4）。サービスセンタに届かないときに、いつも返す原因です。これを受けた UE は、あとでショートメッセージを送り直してもかまいません。IP-SM-GW そのものは運用中なので、MESSAGE には 202 が返ります。
- **HSS との接続は残ります。** サービスセンタが自分で開いた接続で、HSS はこの接続でサービスセンタに知らせを送ります。運用から外れたサービスセンタに知らせが届くと、その利用者の宛先が保存先で今すぐ試す状態になり、運用中の台が配達します。

`SHUTTINGDOWN` のあいだ、サービスセンタは始めたものを続け、新しい試行は始めません。

- **持っている接続は残します。** その接続で OFR が届けば、いつもどおり受け取ります。ショートメッセージを保存先に預け、submit report を付けて応答し、配達は運用中の台に任せます。
- **始めた試行は最後まで続けます。** そのあとは、同じ宛先の次のショートメッセージも、ほかの宛先も、自分のものにしません。再送、有効期間の終わり、知らせで試す状態になった宛先は、保存先で待ちます。

手元に何もなくなると `LOCKED` になり、手順 2 のように接続を閉じます。lock をかけたときと、要求の `timeout_seconds` が切れたときは、すぐにそうします。そのとき応答を待っている TFR には応答が返りません。サービスセンタはこれを、時間が経てば直るかもしれない失敗と読み（TS 23.040 Table 1）、ショートメッセージを次の再送まで預かります。IP-SM-GW がもう配達していれば、受け手は同じショートメッセージを 2 回受け取ります。

止まってしまった台は、HSS への接続も持ちません。そのとき HSS は、`hosts` がその SC のアドレスに載せる次の台へ知らせを送り、その台が配達します（`internal/ipsmgw/chain_test.go` の `TestAnotherSCDeliversWhatItHoldsWhenTheHSSAlertsIt`）。HSS の代わりに Diameter のエージェントが次の台へ回すことはできません。知らせは Destination-Host で台を名指しし、エージェントは宛先の決まった要求をほかのサーバーへ回さないためです（RFC 6733 5.5.4）。

この網のサービスセンタは 1 台なので、運用から外れているあいだに預かったものは、戻すまで待ちます。

3. 同じ要求に `UNLOCKED` を入れて戻します。

   ```sh
   docker compose exec sc sh -c '
   body="{\"administrative_state\":\"UNLOCKED\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/sc/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   ノードは待ち受けを再開し、IP-SM-GW は 30 秒以内の次の試みで接続します。

4. IP-SM-GW がサービスセンタへの接続を開き直すまで待ちます。

   ```sh
   docker compose logs --no-color ipsmgw | grep '"peer":"sc.ims.mnc001.mcc001.3gppnetwork.org"' | grep '"to":"I-Open'
   ```

   lock を解く前より 1 行増えていれば、接続はまた `I-Open` になっています。その前に送ると、IP-SM-GW にはまだ送る先のサービスセンタが無く、手順 2 と同じく RP-Cause 41 が返ります。

5. ショートメッセージをもう一度送ります。

   ```sh
   docker compose run --rm ue sms +12025550102 "Is the Service Centre back?"
   ```

   submit report は RP-ACK になります。ここでは UE 2 を動かしていないので、配達そのものは[失敗するとき](#失敗するとき)のとおりに終わります。

Wireshark では `diameter.cmd.code == 282 && ip.src == 172.28.0.71` でサービスセンタの DPR が見られます。PUT の要求はコンテナのループバックを通るので、キャプチャには入りません。

管理上の状態はノードのプロセスにあります。起動し直したノードは `UNLOCKED` です。`scripts/e2e-maintenance-sms.sh` がこの手順を実行し、キャプチャを確かめます。

## ボディを読む

MESSAGE のボディはバイナリです。TS 24.341 では、UE はオクテットをそのまま送ります。次は手順 1 の MESSAGE のボディで、UE シミュレータが `internal/sms` で作ったものです。ラボでは、MESSAGE の詳細の「Body (hex)」に同じオクテットが表示されます。

```text
00 00 00 07 91 21 20 55 05 01 f0 23 21 00 0b 91 21 20 55 05 01 f2 00 00 19 c8 32 9b fd 06 55 8b 2d 21 0b
44 47 a7 e7 a0 f4 1c 54 2d b6 82 2e
```

### 中継層（RP）

TS 24.011 7.3.1.2 の Table 7.5 と、8.2 です。

| オクテット | フィールド | 値 |
| --- | --- | --- |
| `00` | RP-MTI（8.2.2）、下位 3 ビット | 0。端末から網への RP-DATA。1 は網からの RP-DATA、2 と 3 は RP-ACK、4 と 5 は RP-ERROR、6 は RP-SMMA。 |
| `00` | RP-MR（8.2.3） | 0。応答の RP-ACK や RP-ERROR は同じ値を持つ。 |
| `00` | RP-OA の長さ（8.2.5.1） | 0。端末からの RP-DATA では発信元のアドレスは空。 |
| `07` | RP-DA の長さ（8.2.5.2） | このあとに 7 **オクテット**続く。 |
| `91` | アドレスの種別 | 拡張ビット 1、番号の種別 001（国際番号）、番号計画 0001（E.164）。 |
| `21 20 55 05 01 f0` | RP-DA の数字 | 1 オクテットに 2 桁で、下位の半分が先。最後の余りは `f` で埋める。1 2 0 2 5 5 5 0 1 0 0 で、SC の `+12025550100`。 |
| `23` | RP-User-Data の長さ（8.2.5.3） | このあとに 35 オクテット続く。これが TPDU。 |

RP-ACK と RP-ERROR では RP-User-Data は省略できる要素なので、長さの前に要素の識別子 `41` も付きます。

### 転送層（TP）の SMS-SUBMIT

TS 23.040 9.2.2.2 と 9.2.3 です。

| オクテット | フィールド | 値 |
| --- | --- | --- |
| `21` | 1 オクテット目 | `0010 0001`。TP-MTI 01（ビット 1-0、SMS-SUBMIT、9.2.3.1）、TP-RD 0（ビット 2）、TP-VPF 00（ビット 4-3、有効期間なし、9.2.3.3）、TP-SRR 1（ビット 5、status report を頼む、9.2.3.5）、TP-UDHI 0（ビット 6、ヘッダなし）、TP-RP 0（ビット 7）。 |
| `00` | TP-MR（9.2.3.6） | 0。status report はこの値を繰り返す。 |
| `0b` | TP-DA の長さ（9.1.2.5） | 11 **桁**（半オクテットの数）。 |
| `91` | アドレスの種別 | 国際番号、E.164。 |
| `21 20 55 05 01 f2` | TP-DA の数字 | 受信者の `+12025550102`。 |
| `00` | TP-PID（9.2.3.9） | 0。普通のショートメッセージ。 |
| `00` | TP-DCS（9.2.3.10） | 0。GSM 7 ビットの既定のアルファベット（TS 23.038 4）。 |
| `19` | TP-UDL（9.2.3.16） | 25 **セプテット**。25 文字。 |
| `c8 32 9b fd 06 55 ... b6 82 2e` | TP-UD | 22 オクテットに詰めて並べた本文。 |

2 つのアドレスは同じ 11 桁の番号を同じ形で持っていますが、長さの値は違います。RP は長さのあとに続くオクテットの数を、アドレスの種別も含めて数え（7）、TP は桁の数を数えます（11）。ショートメッセージを手で組み立てるときに間違えやすいところです。

TP-MTI も向きによって意味が変わります。01 は端末からなら SMS-SUBMIT、網からなら SMS-SUBMIT-REPORT です。00 は網からなら SMS-DELIVER、端末からなら SMS-DELIVER-REPORT です。10 は SMS-STATUS-REPORT です（9.2.3.1）。どれなのかは TPDU を包む RP のメッセージで分かります。

### GSM 7 ビットの詰め方と UCS2

GSM 7 ビットの既定のアルファベットには、7 ビットの文字が 128 個あります（TS 23.038 6.2.1）。「Hello UE-B, this is UE-A.」の文字は ASCII と同じ値ですが、すべての文字がそうではありません。たとえば `@` は 0x00 です。セプテットは下位のビットから順にオクテットへ詰めます（TS 23.038 6.1.2.1.1）。

```text
H = 100 1000, e = 110 0101, l = 110 1100, ...
octet 1: lowest bit of 'e' (1), then 'H' (1001000)          = 1100 1000 = c8
octet 2: lowest 2 bits of 'l' (00), then rest of 'e' (110010) = 0011 0010 = 32
```

25 セプテットは 175 ビットなので、22 オクテットに収まります。160 文字が TP-UD の 140 オクテットに入るのはこのためです。

日本語のように、アルファベットに無い文字を含む本文は UCS2 で送ります。TP-DCS は 0x08 で、1 文字が上位のオクテットから並ぶ 2 オクテットになり、TP-UDL はオクテットの数を数えます（9.2.3.16）。スクリプトで UE 2 が送る `こんにちは、UE-A さん` は、TP-DCS が `08`、TP-UDL が `1a`（26 オクテット）、TP-UD が `30 53 30 93 30 6b 30 61 30 6f 30 01 00 55 00 45 00 2d 00 41 00 20 30 55 30 93` です。70 文字まで入ります。

### Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `gsm_a.rp.msg_type == 0x00` | UE からの RP-DATA。UE が送ったショートメッセージ。UE へのものは `0x01`、RP-ACK は `0x02` と `0x03`、RP-ERROR は `0x04` と `0x05`。 |
| `gsm_a.rp.cause` | RP-Cause を持つ RP-ERROR。 |
| `gsm_sms.tp-mti == 2` | SMS-STATUS-REPORT。`gsm_sms.tp-mti == 1` は、前に説明したとおり SMS-SUBMIT と SMS-SUBMIT-REPORT の両方に一致する。 |
| `gsm_sms.tp-da == "12025550102"` | その番号に宛てたショートメッセージ。`gsm_sms.tp-oa` は SMS-DELIVER の送信者、`gsm_sms.tp-ra` は status report の受信者。 |
| `gsm_sms.sms_text contains "Hello"` | 本文。GSM 7 ビットも UCS2 もデコードしたうえで調べる。 |
| `gsm_sms.tp-srr == 1` | status report を頼んだ SMS-SUBMIT。 |
| `gsm_sms.tp-fcs` | TP-Failure-Cause を持つ報告。 |
| `sip.In-Reply-To` | submit report と delivery report。 |
| `sip.Accept-Contact` | IP-SM-GW が送る MESSAGE。 |
| `diameter.applicationId == 16777313` | IP-SM-GW とサービスセンタのあいだの SGd。ショートメッセージそのものが通る。`16777312` はサービスセンタと HSS のあいだの S6c（TS 29.338 4.8）。IP-SM-GW から HSS への Ready-For-SM もここを通る。 |
| `diameter.cmd.code == 16777214` | IP-SM-GW が、利用者がまたショートメッセージを受け取れるようになったことを HSS に伝える Ready-For-SM と、その応答。このプロジェクト独自のコマンドなので、Wireshark は `Unknown` と表示し、`diameter.cmd.code.unknown` の警告を付ける。`diameter.Alert-Reason == 1` で、メモリに空きができたという知らせだけが見つかる。 |
| `diameter.cmd.code == 8388646` | サービスセンタが serving node へ転送するショートメッセージ（TFR）と、配達の結果を伝える応答（TFA）。`8388645` は UE が送ったショートメッセージの組（OFR、OFA）、`8388647` は経路の問い合わせ（SRR、SRA）、`8388649` は配達の報告（RDR、RDA）、`8388648` は知らせ（ALR、ALA）。 |
| `diameter.Route-Record` | HSS が IP-SM-GW に回した経路の問い合わせ。最初に送った SC が入る。 |
| `diameter.SM-Delivery-Cause == 2` | ショートメッセージが届いたという報告（SUCCESSFUL_TRANSFER）。`1` は受信者がいなかったこと（ABSENT_USER）、`0` はメモリが足りなかったこと（UE_MEMORY_CAPACITY_EXCEEDED）。 |
| `diameter.cmd.code == 8388649 && ip.src == 172.28.0.70` | IP-SM-GW が送る配達の報告。HSS はこれに従う。サービスセンタの報告（`ip.src == 172.28.0.71`）には、HSS は応答するが中身は無視する。 |

`scripts/e2e-sms.sh` は、この表のフィルタをすべて、このシナリオのキャプチャに当てます。フレームが 1 つも見つからないフィルタがあれば、試験は失敗します。

## コードの場所

| パッケージ、ファイル | 内容 |
| --- | --- |
| `internal/sms` | ボディ。`rp.go`（TS 24.011）、`tp.go`（TS 23.040）、`text.go`（TS 23.038）、`address.go`（2 種類のアドレスのフィールド）。 |
| `internal/ifc` | 初期フィルタ条件と、要求がそれに一致するかの判定（TS 29.228 Annex B、E、F）。 |
| `internal/cx/userdata.go`、`internal/hss/profile.go` | 条件を含むユーザープロファイルと、HSS のスタブが `{msisdn}` を埋めるところ。 |
| `internal/sh`、`internal/hss/sh.go` | Sh のメッセージと Sh-Data、IP-SM-GW が使うクライアント、HSS の側。 |
| `internal/scscf/services.go` | S-CSCF が条件を評価し、ODI を付け、DefaultHandling に従うところ。 |
| `internal/scscf/thirdparty.go` | 第三者 REGISTER。 |
| `internal/scscf/callerprefs.go` | Accept-Contact の照合（RFC 3841）。 |
| `internal/ipsmgw` | IP-SM-GW。ファイルごとの中身は次の行にある。 |
| `internal/ipsmgw/ipsmgw.go` | 第三者 REGISTER。 |
| `internal/ipsmgw/regevent.go` | reg イベントの購読、PUR、UE が戻ったときの Ready-For-SM。 |
| `internal/ipsmgw/message.go` | UE からの MESSAGE と、RP-SMMA を受けたときの Ready-For-SM。 |
| `internal/ipsmgw/deliver.go` | UE への MESSAGE。 |
| `internal/ipsmgw/servicecentre.go` | SC との境界。 |
| `internal/ipsmgw/routing.go` | HSS が回してくる経路の問い合わせへの応答と、MT Correlation ID。 |
| `internal/ipsmgw/sgd.go` | サービスセンタが SGd で持ち込むショートメッセージと、その配達がどう終わったかの HSS への報告。 |
| `internal/ipsmgw/store.go` | 配達の途中の状態。 |
| `internal/smsc` | サービスセンタ。`submit.go`（serving node から来たショートメッセージ）、`deliver.go`（経路の問い合わせ、配達、再送）、`alert.go`（HSS からの知らせ）、`store.go`（宛先ごとに預かっているショートメッセージ）、`maintenance.go`（ノードの保守用の API に伝えることと、運用から外れているあいだにすること）。 |
| `internal/sgd`、`internal/hss/s6c.go` | SGd と S6c のメッセージ、そのクライアント、HSS 側の S6c。HSS 側は経路の問い合わせを IP-SM-GW に回し、配達の報告は IP-SM-GW のものに従い、IP-SM-GW を通った配達についてのサービスセンタの報告には従わない。Ready-For-SM は `internal/sgd/readyforsm.go` にある。 |
| `internal/diameter/forward.go` | Diameter のプロキシとして要求を回すノードが、要求に行うこと。Route-Record、宛先、ループ、応答の Hop-by-Hop Identifier。 |
| `cmd/ims/sc.go` | `sc` の役割がサービスセンタを Diameter のノードにつなぐところと、運用から外れているあいだ、ノードの Diameter の待ち受けからサービスセンタを外すところ。 |
| `internal/ipsmgw/smsiwmsc.go` | IP-SM-GW が SGd でサービスセンタにショートメッセージを渡すところ。 |
| `internal/sc` | SC のスタブ。サービスセンタのノードを持たない IP-SM-GW が代わりに使う。 |
| `internal/ue/sms.go` | SM-over-IP sender と receiver としての UE。 |
| `internal/lab/sms.go` | ラボが詳細の表示のためにショートメッセージをデコードするところ。 |
| `internal/ipsmgw/network_test.go`、`internal/ue/sms_ims_test.go` | 流れの全体を 1 つのプロセスで動かす試験。上の失敗の場合も含む。 |
| `internal/ipsmgw/chain_test.go` | IP-SM-GW、サービスセンタ、HSS を 1 つのプロセスで、本物の Diameter の接続でつないで動かす試験。すぐに届く配達と、保留されて通知で届く配達。UE が戻ったことは、ショートメッセージ、再登録、メモリに空きができた知らせのそれぞれで示す。その知らせが失われたときに届ける再送。 |

## このプロジェクトで簡略化していること

各項目には、コードに `SIMPLIFIED:` のコメントがあります。`grep -rn "SIMPLIFIED:" internal cmd` ですべてを一覧できます。いくつかは登録と通話の手順書にも載っています。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| IP-SM-GW、TS 24.229 5.7.1.1 と 5.7.3 | 第三者 REGISTER の icid-value と orig-ioi も、IP-SM-GW が自分で送る要求への応答の term-ioi も保存しない。 | どれも IP-SM-GW が課金の記録に使うもので、このプロジェクトのノードは課金の記録を作らない。 |
| IP-SM-GW、RFC 6665 4.1.2.4 | Timer N は、SUBSCRIBE を送ったインスタンスの中で動く。そのインスタンスが Timer N の切れる前に止まると、NOTIFY の来なかった購読は、期限が切れるか、次の第三者 REGISTER が置き換えるか更新するまで残る。 | ほかのインスタンスがタイマーを引き継ぐには、保存先に締め切りの索引が要るため。S-CSCF は、受け付けた SUBSCRIBE のすべてに、すぐ NOTIFY を送る。 |
| IP-SM-GW、TS 24.341 5.3.3.2 | service-info に MSISDN が無いとき、PUR では利用者をパブリックユーザ識別子で示す。UE の REGISTER の IMSI は使わない。 | IMSI は message/sip のボディに入った UE の REGISTER から取るが、S-CSCF はそのボディを送らない。Sh はパブリックユーザ識別子も受け付ける（TS 29.328 Table 7.6.1）。 |
| IP-SM-GW、TS 24.341 5.3.3.4.1 | In-Reply-To の無い delivery report は捨てる。 | TS 24.341 5.3.2.4 は UE に In-Reply-To を付けさせている。RP-MR だけで配達を探すには、Store に 2 つ目のキーが要る。 |
| IP-SM-GW、TS 23.204 6.4 の手順 5 と 6.5a | ドメインを選ばない。IMS だけに配達し、失敗したら CS や PS のドメインを試さずにそのまま報告する。 | このプロジェクトには IP-SM-GW から呼べる MSC、SGSN、MME、SMSF が無く、次に試すドメインが無い。 |
| IP-SM-GW、TS 23.204 6.5a の手順 18 と 6.5b の手順 2 | 配達に失敗したあと、UE に転送の層でまた届くようになったときの 1 回限りの通知を、HSS に申し込まない。この通知は、MME、SGSN、AMF が HSS に伝えたことを HSS が送るもの。TS 29.328 には、AS が UE reachability for IP を申し込む手順がある（6.1.3、7.6.17）。 | このプロジェクトには、UE に転送の層で届くようになったことを HSS に伝えるノードが無く、通知は来ない。IMS で UE が戻ったことは、もともと持っている登録状態の購読と、利用者からの要求で分かる。 |
| IP-SM-GW、TS 29.338 Table 5.2.3.1-1 と TS 23.040 3.2.6 | 受信者がいなかったという HSS への報告に `Absent-User-Diagnostic-SM` を入れない。HSS は、UE がいなかった理由を持たない。 | IP-SM-GW が持つのは配達の結果で、UE が受け取らなかった理由ではない。その理由を読むノードもこのプロジェクトに無い。 |
| IP-SM-GW、TS 29.338 Table 6.2.2.1/2 | SGd で届いたショートメッセージへの応答に SMS-DELIVER-REPORT を入れない。 | IP-SM-GW が保存するのは配達の結果だけで、report そのものではない。report は応答を返す台とは別の台に届くことがあるためである。この要素は任意で、結果コードと失敗の理由が同じことを伝える。 |
| IP-SM-GW、ITU-T X.731 8.1.1.3 | `LOCKED` は利用者への仕事を禁じるが、`LOCKED` の IP-SM-GW も、`SHUTTINGDOWN` のときと同じように始めたものを続け、手元の仕事をどれも捨てない。 | shut down では、最後の仕事が終わってから `LOCKED` になるので、仕事を持ったまま `LOCKED` になるのは、ショートメッセージや配達を手元に持っているあいだに lock したときだけ。手元の仕事を捨てても、配達は網から消えない。配達とその報告を待つ時間は保存先にあるため。IP-SM-GW が配達の報告を拒否すると、その配達は待つ時間が切れるまで残り、SC は、UE が受け取っていたショートメッセージについて失敗を受け取る。 |
| IP-SM-GW、TS 29.338 Table 6.2.1.1/1 | IP-SM-GW が SGd でサービスセンタに渡すショートメッセージは、送り手を MSISDN だけで表す。登録のときに読んだ IMSI は入れない。 | サービスセンタとの境界は、送り手を E.164 の番号で運ぶ。SMS-DELIVER の発信元のアドレスに要るのがその番号だからである。この要求の IMSI を読むノードは、このプロジェクトには無い。 |
| SC、TS 23.204 6.3 と 6.4、TS 23.040 3.2.1 と 3.2.6 | SC のスタブは、SGd と S6c も MAP も話さず、IMS と CS や PS のドメインを選ばず、ショートメッセージを預かって送り直すこともしない。すぐに配達できないものは捨て、そのことを status report で伝える。message waiting data も持たず、有効期間も読まない。このスタブを使うのは、自分のサービスセンタを持たない IP-SM-GW である。 | IMS を 1 つのプロセスの中で動かす試験で、スタブがサービスセンタの代わりをする。この網の `sc` のノードは、ドメインの選択を除いてすべて行う。 |
| SC、TS 23.204 6.4 の手順 3 | スタブでは、経路の情報の問い合わせ（SRI for SM や S6c）の代わりに、番号を持つパブリックユーザ識別子を Sh で読む。 | スタブは利用者を IMS の利用者としてだけ知っている。`sc` のノードは問い合わせ自体を行う。 |
| SGd と S6c、TS 29.338 4.6 | この 2 つのインタフェースは、このプロジェクトのほかの Diameter 接続と同じく TCP で動かす。条項が求める SCTP は使わない。 | RFC 6733 2.1 は、基本プロトコルをどちらで運んでもよいとしている。TCP はこのプロジェクトのコンテナを動かすどの機械でも使えるが、SCTP はそうではない。 |
| SC、TS 29.338 5.3.3.5 | サービスセンタがショートメッセージを受け取る前に、その番号を持つ利用者がいるかを確かめる経路の問い合わせには、`SM-Delivery-Not-Intended` を入れない。そのため HSS は、配達のための問い合わせと同じように読む。 | この要素で動きを変えるノードはこのプロジェクトに無く、この確認は配達と同じ応答を求めている。 |
| SC、TS 29.338 5.2.3.2 | 受信者に届かなかった配達と、受信者のメモリに空きが無かった配達を、サービスセンタはすべて報告する。経路の問い合わせへの応答で、HSS がサービスセンタのアドレスとその失敗の印をもう持っていると分かったときも報告する。 | そうした報告は HSS で何も変えない。IP-SM-GW を通した失敗の印 UNRI を示すビットは、その応答に無い。 |
| SC、RFC 6733 3 と 5.5.4 | 応答の来なかった TFR を、T フラグを立て、同じ End-to-End Identifier のまま送り直すことはしない。そうした送り直しなら、IP-SM-GW は最初の配達の結果で応答する。次の試みは新しい TFR なので、IP-SM-GW がショートメッセージを配達していて応答だけが失われたときは、受信者に 2 度届く。 | 試みはどれも、そのときに受信者のキューを持っているサービスセンタの台が出す新しい要求である。送り直すには、要求とその識別子をキューと一緒に置かなければならない。 |
| SC、RFC 6733 3 | 最初に受けた台が応答を残さなかった OFR の送り直しは、SC congestion で断る。その台が止まったときや、保存先が応答を受け付けなかったときである。サービスセンタがそのショートメッセージをもう預かっていることもあり、UE が送り直すと 2 度配達される。 | 送り直しを受けた台がショートメッセージを安全に引き取るには、OFR の記録と受信者のキューを 1 回の操作で変えなければならない。保存先は 1 つの項目ずつしか変えられず、キューは配達したショートメッセージを残さない。そのため、配達済みのものと、キューに入らなかったものを見分けられない。 |
| SC、TS 23.040 8.1.1 | 1 つ目の serving node で失敗し、2 つ目で成功した配達では、1 つ目のノードでの不在を HSS に伝えない。HSS が受信者の印を持っていれば成功だけを報告し、持っていなければ何も報告しない。 | このプロジェクトの HSS が返す serving node は 1 つなので、その経路で配達するときに 2 つ目は無い。 |
| SC、TS 23.040 6.2 の 3 番目の項目、9.2.3.6、9.2.3.25 | サービスセンタは、TP-RD を立てて繰り返された SMS-SUBMIT を拒否せず、預かっているショートメッセージを、TP-PID が置き換えの種類（9.2.3.9）のあとのメッセージで置き換えもしない。SMS-SUBMIT は、どれもそれぞれ別のショートメッセージになる。そのため、RP-ACK が失われて UE が送り直すと、同じショートメッセージが 2 度届くことがある。 | このプロジェクトの UE は、TP-RD も置き換えの種類も使わない。 |
| SC、TS 23.040 3.2.7 | 知らせを受けたサービスセンタは、知らせが運ぶ MSISDN（利用者の MSISDN-Alert）で、待っているショートメッセージを探す。 | このプロジェクトの利用者はそれぞれ番号を 1 つしか持たないので、別の待ち行列を持つ 2 つ目の番号は無い。 |
| SMS、TS 23.040 9.1.2.5 | 送信者の名前のような英数字のアドレス（番号の種別 101）は断る。 | サービスセンタは E.164 の番号しか使わない。ほかの種別のアドレスを読むための番号計画を持たないためである。 |
| SMS、TS 23.040 9.2.2.4 | SMS-COMMAND は断る。 | サービスセンタが預かっているメッセージについて問い合わせるもので、このプロジェクトの UE は送らない。 |
| SMS、TS 23.040 9.2.3.12.2 と 9.2.3.12.3 | 「有効期間なし」と相対形式だけを読み書きし、絶対形式と拡張形式は断る。TS 23.040 9.2.3.3 はこれを認めている。 | このプロジェクトの UE は有効期間を求めないので、サービスセンタはどのショートメッセージも既定の 72 時間だけ預かる。 |
| SMS、TS 23.040 9.2.3.24.1 | 連結 SMS は扱わない。1 通に収まらない本文は断る。 | このプロジェクトはショートメッセージを 1 通ずつ送る。 |
| SMS、TS 23.040 9.2.3.24 と TS 23.042 | 各国語の文字表（TS 23.038 6.2.1.2）などの User-Data-Header と、圧縮した本文はデコードしない。 | このプロジェクトではどれも送らない。 |
| UE、TS 24.011 6.3.3.1 | UE は、メモリに空きができたことの知らせ（RP-SMMA）を 1 度だけ送る。RP-ACK を待つタイマー TR1M も、満了すると携帯電話が新しい RP-MR で知らせを送り直すタイマー TRAM も動かさない。そのため、応答が返らなかった知らせは、UE が送るべきものとして残る。続きは[UE が送るべき知らせを消すもの](#ue-が送るべき知らせを消すもの)。 | 次の知らせは、制御 API の `POST /sms-memory/notify` が送る。これはタイマーが送るはずだったものに当たる。 |
| UE、RFC 3428 7 | ショートメッセージだけを受け、text/plain を含むほかのボディの MESSAGE には 415（Unsupported Media Type）を返す。 | シミュレータは SMS over IP の UE で、インスタントメッセージのクライアントではない。 |
| UE、TS 23.040 9.2.3.12 と 9.2.3.24 | SMS-SUBMIT は有効期間を求めず、User-Data-Header の無い 1 通のショートメッセージだけを持つ。 | サービスセンタは既定の有効期間である 72 時間だけ預かる。 |
| UE、TS 24.011 9.3.2 | RP-MR が RP-DATA と違う報告は捨てる。端末なら送る cause 81 の RP-ERROR は送らない。 | IP では、それを送る接続が無い。 |
| UE、TS 23.040 9.2.3.14 | status report の TP-RA が国際形式のときだけ、送ったショートメッセージと照らし合わせる。ほかの形式の TP-RA は、別の受信者のものとして扱う。 | 端末は、国際番号に直すための国番号を知らない。この網の SC は TP-DA を受け取ったとおりに繰り返す。 |
| Sh、TS 29.328 6.1.3 と 6.1.4 | 通知の購読（SNR/SNA、PNR/PNA、コマンド 308 と 309）は無い。 | IP-SM-GW は自分を登録し、利用者を調べるだけである。MMTel AS は初期の要求ごとに Repository Data を読み、コピーを持たない。TS 29.364 8.1 はそのような AS に購読を勧めている。 |
| Sh、TS 29.328 7.1.3 | External-Identifier は無い。 | マシン型の通信に使うもので、このプロジェクトでは扱わない。 |
| Sh、TS 29.328 Annex D | Sh-Data には PublicIdentifiers（IMSPublicIdentity、MSISDN）と RepositoryData、Sh-IMS-Data の SCSCFName と SMSRegistrationInfo だけがある。 | 残りは、使う役割ができたときに加える。 |
| Sh、TS 29.328 7.6.16 | SMSRegistrationInfo に SCAddress と、SBI に対応しているかの表示が無い。 | HSS は IP-SM-GW にサービスセンタのアドレスを渡さず、IP-SM-GW は SC に Diameter だけで届く。 |
| HSS、TS 29.338 5.3.1.2 | ホーム網のサービスセンタへの通知は、サービスセンタがこの HSS のインスタンスに張った接続で返します。エージェントが Diameter 名で振り分ける形ではありません。サービスセンタがつながっていないインスタンスは通知を送りません。 | HSS は S-CSCF にも同じ方法で届きます。ホーム網の中では、HSS とそこへ接続するノードのあいだに Diameter のエージェントを置いていません。アドレスは message waiting data に残るので、次に利用者が戻ったとき、その要求に応答したインスタンスが通知します。 |
| IP-SM-GW と HSS、TS 23.040 3.2.6 の項目 2c と 2f、TS 23.204 6.5b の手順 2d と 6.6 の手順 3、TS 29.002 12.4.1 | UE にまたショートメッセージが届くようになったことと、メモリに空きができたことの 2 つの知らせは、S6c の Ready-For-SM で運びます。このプロジェクトが独自に決めたコマンドで、コマンドコードは実験用の 16777214 です。実際の網は、どちらの知らせも MAP の READY_FOR_SM で運びます。続きは[Ready-For-SM が利用者と理由を示す方法](#ready-for-sm-が利用者と理由を示す方法)。 | このプロジェクトは MAP を話しません。S6c にも Sh にも、どちらの知らせのコマンドもありません。実験用のコードにしたので、TS 29.338 のコマンドと取り違えられません（RFC 6733 11.2.1）。Wireshark は知らないコマンドとして印を付け、このコマンドを持たない HSS は DIAMETER_COMMAND_UNSUPPORTED で応答します。 |
| HSS、TS 23.040 3.2.6 の項目 1a と 1b | 利用者が不在だったとき、どのノードからの報告でも IP で届かないことを示すフラグを立てます。MSC からの報告と SGSN からの報告でフラグを分けません。 | HSS はそのような serving node を示さないので、失敗するのは IP-SM-GW を通る配送だけです。 |
| HSS、TS 29.338 5.2.1.3 | 配送先の問い合わせに応答するとき、着信ショートメッセージのテレサービスに加入しているかと、着信を禁止されていないかを確かめない。そのため DIAMETER_ERROR_SERVICE_NOT_SUBSCRIBED と DIAMETER_ERROR_SERVICE_BARRED を返さない。 | この HSS の加入者はどれもショートメッセージを受け取れ、事業者が決める発着信規制を持たない。 |
| HSS、TS 29.338 5.2.1.3 と Table 5.2.1.1-2 | 配送先の問い合わせで serving node が見つからないとき、CS と PS のドメインごとのフラグの代わりに、IP で届かないことを示すフラグ（UNRI）を立てる。そのあとで IP-SM-GW が問い合わせると、DIAMETER_ERROR_ABSENT_USER の応答に IMSI が入らない。CS と PS のフラグを UNRI と分けて持つ HSS なら、IMSI を入れる。 | HSS は CS と PS のドメインの serving node を示さず、届かない利用者を示すフラグを 1 つだけ持つ。 |
| HSS、TS 29.338 Table 5.2.1.1-2 | プライベートユーザ識別子が IMSI から作られていない加入、たとえばソフトフォンが番号で登録する加入では、IMSI を入れるべき応答、つまり成功の応答と IP-SM-GW への DIAMETER_ERROR_ABSENT_USER の応答に IMSI を入れない。Sh で IMSI を読んだときも、そのような加入には利用者のデータを返さない。 | HSS は IMSI を独立して持たず、TS 23.003 13.3 の IMSI をプライベートユーザ識別子から読む。 |
| HSS、TS 29.338 Table 5.2.1.1-2 と TS 23.040 10.1 の operation 7 | 経路の問い合わせへの応答で、利用者を待っているもの（`MWD-Status`）をサービスセンタに伝えるのは、serving node を返すときだけである。DIAMETER_ERROR_ABSENT_USER のときは伝えない。 | サービスセンタがこれを読むのは成功した配達のあとだけで、その配達は serving node を返した応答のあとに行われている。 |
| HSS、TS 29.329 7.1 | Supported-Features で機能を取り決めない。HSS は、省略できる機能にどれも対応しない AS と同じように扱うので、要求は Data-Reference を 1 つだけ指定し、Repository Data では Service-Indication か RepositoryData も 1 つだけにする。HSS にデータが無いときの応答には User-Data が無い。 | このプロジェクトの IP-SM-GW は、省略できる機能をどれも示さない。 |
| HSS、TS 29.328 6.2 | AS ごとの権限が無く、接続したピアならどれでも Sh を使える。 | Sh を使う AS は IP-SM-GW と MMTel AS だけである。どちらもこの網のノードとして HSS に直接つながり、自分の役割のデータだけを読み書きする。 |
| HSS、TS 29.328 6.1.1.1 と 6.1.2.1 の手順 2a | User-Name のプライベートユーザ識別子を読まず、確かめない。 | IP-SM-GW はそれを送らない。 |
| HSS、TS 29.328 7.6.9 | MSISDN は独立したデータではなく、パブリックユーザ識別子のうち最初の tel URI から取る。 | 設定に各番号を 1 回だけ書けば済み、tel URI を通して MSISDN で利用者を見つけられる。 |
| HSS、TS 29.328 7.6.2 | IMPLICIT_IDENTITIES と ALIAS_IDENTITIES は ALL_IDENTITIES と同じ集合を返し、利用者を MSISDN で指定したときも断らない。 | 試験用の加入はどれも、1 つのサービスプロファイルを持つ 1 つの暗黙の登録セットであるため。 |
| ユーザープロファイル、TS 29.228 Annex E | ServiceProfile は 1 つで、省略できる要素は BarringIndication、公開サービス識別子の `IdentityType` と `WildcardedPSI`、条件のほかに無く、スキーマの XML の名前空間も無い。 | 試験用の加入と PSI ユーザーには、それ以上は要らない。 |
| iFC、TS 29.228 Annex E と B.2.3 | SessionDescription の SPT は断り、ProfilePartIndicator、RegistrationType、IncludeRegisterRequest、IncludeRegisterResponse は読み飛ばす。REGISTER の SPT はすべての REGISTER に一致する。 | SMS と MMTel AS の iFC には、どれも要らない。RegistrationType は S-CSCF にとって省略できる。 |
| S-CSCF、TS 24.229 5.4.0 | S-CSCF は、最初の第三者 REGISTER を送ったアドレスを保存せず、要求のたびに AS を DNS で引く。 | AS の各役割は、すべてのノードで共有する Store に状態を置くので、どのノードでも次の要求を受けられる。 |
| S-CSCF、TS 24.229 5.4.1.7 item c | 第三者 REGISTER の To は、いつも既定のパブリックユーザ識別子にする。item i にはコピーするものが無く、item j、l、m はこのプロジェクトに無い機能のためのものである。 | どの識別子にするかは運用者が選べる。HSS のスタブは課金のアドレスを送らない。 |
| S-CSCF、RFC 3261 10.2 | 第三者 REGISTER ごとに新しい Call-ID を使う。 | 利用者と AS の組ごとに Call-ID を 1 つ保つと、Store の状態が増える。レジストラは新しい Call-ID を受け付ける（RFC 3261 10.3 の手順 7）。 |
| S-CSCF、TS 24.229 5.4.1.7 | 第三者 REGISTER の応答の term-ioi を保存しない。 | この IOI は S-CSCF が課金の記録に使うもので、このプロジェクトのノードは課金の記録を作らない。 |
| S-CSCF、TS 24.229 5.4.3.2 と 5.4.3.3 | AS からの 100（Trying）は、DefaultHandling を止める 1xx として数えない。 | プロキシは 100 を、それが来たホップで止める（RFC 3261 16.7 の手順 5）。 |
| S-CSCF、RFC 3841 7.2.4 と 9.1、TS 24.229 5.4.3.3 の手順 10 a | 宛先の候補は、プライベートユーザ識別子ごとに保つ 1 つの登録先だけなので、照合はそれを残すかどうかだけを決める。Qa と q 値は計算せず、Request-Disposition にも従わない。 | 登録先が 1 つなら、どの指示でも同じ登録先に届く。 |
| S-CSCF、RFC 3841 8 | 機能タグの否定の値（`!x`）と数値（`#>=4`）は、ただのトークンとして比べる。 | SMS over IP と TS 24.229 7.9 のタグは、どちらも使わない。 |

### UE が送るべき知らせを消すもの

送るべきものを消すのは RP-ACK だけです。携帯電話は RP-ERROR の原因が恒久的なものでも消しますが（TS 23.040 10.3）、UE は恒久的な原因と一時的な原因を見分けないので、どの RP-ERROR でも送るべきものが残ります。

### Ready-For-SM が利用者と理由を示す方法

Ready-For-SM は、MAP が IMSI で示す利用者を MSISDN で示します。知らせの理由は、MME が S6a で同じことを HSS に伝えるときの `Alert-Reason` で示し、IP-SM-GW は `IP-SM-GW-Number` で示します。

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

すべてのプロファイルのノードと UE を止め、イメージは残します。次の手順書をビルドし直さずに始められます。イメージも削除するときは、[システムを止める](capture.md#システムを止める)を見てください。
