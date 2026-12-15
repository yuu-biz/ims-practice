# アプリケーションサーバーが加えるサービス

着信転送を設定した電話にかけると、別の電話が鳴ります。着信を規制した相手にかけると、音声ガイダンスが流れたあとで通話が断られます。番号を非通知にして発信すると、相手には匿名の発信者が表示されます。利用者に見えるのは結果だけですが、その結果を決めるのは INVITE の経路上にいる CSCF ではありません。CSCF は、どの利用者がどの番号へ転送する設定にしたかを持っていないからです。決めるのは、S-CSCF が呼び出すアプリケーションサーバー（AS）です。発信の規制や番号の非通知、ショートメッセージの処理、通話を断る前の音声ガイダンスも、それぞれの AS が受け持ちます。

この章では、利用者に見えるサービスが、この構成のどのノードで加わり、どの信号に現れるかを追います。前半で、転送、規制、非通知、音声ガイダンス、ショートメッセージを、それを加えるノードと信号に対応させます。後半で、S-CSCF が INVITE を AS に渡し、AS が送り返した INVITE で通話が続くことを、Route と P-Served-User のヘッダで追います。S-CSCF は、ユーザープロファイルにある初期フィルタ条件（iFC）と要求を照らし合わせ、一致した条件の AS に要求を渡します。そのとき Route の先頭に AS を、その次に自分を置き、自分の URI にオリジナルダイアログ識別子（ODI）を付けます。AS が要求を送り返すと、要求は ODI を持って S-CSCF に戻り、S-CSCF は一致した条件の次から照らし合わせを続けます。

iFC の条件を評価する関数、AS がサービスを動かす順、転送のタイマーや設定の更新の判断は、中級の [iFC と MMTel AS の付加サービス](mmtel.md) で、仕様の条項と関数に結び付けて説明します。

## この章で扱う構成

例は `deploy/compose` の構成です。通話の確立と終了の流れは入門の [通話の確立から終了まで](first-call.md) で、この構成で INVITE が通るノードと、立場を決めるヘッダは [番号から相手の電話へ](call.md) で見ました。S-CSCF が登録のときにユーザープロファイルを受け取ることは [登録で決まる 3 つのこと](registration.md) を前提にします。UE 1（`tel:+12025550101`）が UE 2（`tel:+12025550102`）にかけ、UE 2 の着信の転送先を UE 3（`tel:+12025550103`）とします。この章に出てくるサービスのノードは次の 3 つです。

| ノード | Compose の役割 | 受け持つもの |
| --- | --- | --- |
| MMTel AS | `mmtel` | 電話の付加サービス。識別子の通知と非通知、着信転送、規制、割込通話と保留。Ut での設定。会議のフォーカス。 |
| IP-SM-GW | `ipsmgw` | SIP の MESSAGE で運ぶショートメッセージと、SMS の網のサービスセンタ（SC）とのあいだの橋渡し。 |
| MRF | `mrfc` と `mrfp` | 網が自分で流す音声。音声ガイダンス、呼び出し音、会議の混ぜ合わせ。MMTel AS が頼む。 |

MRF は iFC で呼ばれるサーバーではありません。MMTel AS が自分の判断で MRF に頼みます。この章では、AS が使うリソースとしてまとめて扱います。

## 利用者に見えるサービスと、それを加えるノード

利用者に見える結果ごとに、それを加えるノードと、信号に現れるものを並べます。

| 利用者に見えること | 加えるノード | 信号に現れるもの |
| --- | --- | --- |
| UE 2 にかけたのに、転送先の UE 3 が鳴る（着信転送） | UE 2 のための MMTel AS | 発信者への 181 Call Is Being Forwarded。転送の INVITE の Request-URI の `cause=302` |
| 着信を規制した UE 2 にかけると、音声ガイダンスのあとで断られる（着信の規制） | UE 2 のための MMTel AS と MRF | 音声ガイダンスの SDP と `P-Early-Media: sendonly` を付けた 183。そのあと 603 Decline |
| 発信を規制した UE 1 が発信すると、音声ガイダンスのあとで断られる（発信の規制） | UE 1 のための MMTel AS と MRF | 183 のあと 603。AS は自分の INVITE を先へ送らない |
| 非通知で発信すると、相手には匿名の発信者が表示される | UE 1 のための MMTel AS と、UE 2 の S-CSCF | `Privacy: id` と匿名の From。UE 2 に届く INVITE には P-Asserted-Identity が無い |
| 応答した相手の番号が、発信者に表示される | UE 2 の P-CSCF | UE 2 の 200 OK の P-Asserted-Identity |
| 呼び出しのあいだ、着信者が選んだ呼び出し音が流れる | UE 2 のための MMTel AS と MRF | AS から MRFC への INVITE |
| ショートメッセージを送る、受け取る | IP-SM-GW | SIP の MESSAGE |

どの結果も利用者ごとの設定で決まります。転送するか、規制するか、非通知にするかは、利用者が Ut で設定し、その設定は HSS にあります。AS は通話ごとに設定を読み、その設定に従って INVITE を変えるか、断るか、別の宛先へ送ります。CSCF は設定を読まず、iFC に従って要求を AS に渡すだけです。1 本の通話の中で、発信の規制と非通知は発信者のための AS が、着信転送と着信の規制は着信者のための AS が加えます。どちらの AS として動くかを AS に伝えるのが、後半で見る P-Served-User です。

### MMTel AS の付加サービス

IMS の電話は MMTel のサービスです（TS 24.173）。MMTel AS は、電話網が通話のほかに提供してきた付加サービスを受け持ちます。VoLTE の網がどれを提供するかは GSMA IR.92 2.3 にあります。

| サービス | 何をするか | どちらの側で動くか |
| --- | --- | --- |
| OIP、OIR | 発信者の識別子を見せる、隠す | 隠すのは発信側、見せるのは着信側 |
| TIP、TIR | 応答した相手の識別子を見せる、隠す | 見せるのは発信側、隠すのは着信側 |
| CDIV（CFU、CFB、CFNR、CFNRc、CFNL） | 着信を別の番号へ転送する | 着信側 |
| CB（BAOC、BOIC、BAIC、ACR など） | 発信や着信を規制する | 発信の規制は発信側、着信の規制は着信側 |
| HOLD、CW | 保留、割込通話 | 保留の re-INVITE は渡すだけ。割込通話は UE が行い、AS は発信者への知らせ方を決める |

AS は通話ごとに、served user（P-Served-User の利用者）の設定を Sh で HSS から読みます。設定は XCAP の simservs の XML 文書で、利用者は Ut でこの文書の規則を変えてサービスを有効にします。AS は設定のコピーを持たないので、AS のどのインスタンスでも、どの通話でも受けられます。サービスごとの判断と、設定の文書の更新は [iFC と MMTel AS の付加サービス](mmtel.md) の章で追います。

### MMTel AS が使う MRF

付加サービスの中には、音声が要るものがあります。規制した通話を断る前の音声ガイダンス、着信者が選んだ呼び出し音（CAT）、3 人の会議です。AS は音声を作りません。IMS の中で自分からメディアを作るのは MRF です（TS 23.228 4.7）。

![MMTel AS は Mr' で MRFC に頼み、MRFC は Mp で MRFP を動かし、MRFP の RTP は IMS-AGW を通って UE に届く](figures/08-mrf.roles.media.svg)

MRF は 2 つに分かれます。MRFC は SIP を話し、AS からの INVITE を受けて、要るメディアのリソースを決めます。MRFP は RTP を扱い、音声を流したり、会議の参加者の音声を混ぜたりします。何を流すかは AS が Request-URI で指定します。

| AS が送る Request-URI の例 | 頼むこと |
| --- | --- |
| `sip:annc@mrfc...;play=/provisioned/notice` | 音声ガイダンス `notice` を 1 回流す |
| `sip:annc@mrfc...;play=/provisioned/cat1;repeat=forever` | AS がやめるまで呼び出し音 `cat1` を流し続ける |
| `sip:conf=conf-...@mrfc...` | 会議の混ぜ合わせに加わる |

流すと決めるのは AS で、流すのは MRFP です。この分け方で、どの通話にいつ音声を流すかの判断は、利用者の設定を読む AS の中にまとまります。詳しくは [MRF の音声ガイダンス、呼び出し音、会議](mrf.md) の章にあります。

### IP-SM-GW の役目

ショートメッセージは、SIP の MESSAGE の本文に入って運ばれます。しかし、ショートメッセージを預かって配達するのは、もともと SMS の網のサービスセンタです。IP-SM-GW は、その 2 つの網のあいだに立つ AS です。

- 利用者が登録すると、S-CSCF は優先度 0 の条件で、IP-SM-GW に第三者 REGISTER を送ります。IP-SM-GW はこれで、利用者が IMS でショートメッセージを受け取れることを知ります。
- 利用者が送った MESSAGE は、優先度 1 の発信側の条件で IP-SM-GW に届きます。IP-SM-GW は MESSAGE を受け取って終わらせ、中のショートメッセージをサービスセンタに渡します。
- 利用者宛のショートメッセージは、サービスセンタから IP-SM-GW に届き、IP-SM-GW が自分で MESSAGE を作って利用者に送ります。

この本では IP-SM-GW の役目だけを挙げます。報告、預かり、送り直しは [SMS の配達と報告](sms.md) の章で扱います。

## AS とつながる参照点

![S-CSCF は ISC で MMTel AS に要求を渡し、AS は Sh で HSS から設定を読み、UE は Ut で設定を変え、AS は Mr' で MRFC に音声を頼む](figures/07-mmtel.where.mrf.svg)

AS はどの UE とも直接 SIP を話しません。UE の要求は Gm で P-CSCF に、Mw で S-CSCF に届き、S-CSCF が ISC で AS に渡します。ISC は S-CSCF と AS を結ぶ SIP の参照点です。

AS が判断に使う利用者の設定は、AS の中ではなく HSS にあります。AS は通話ごとに Sh で HSS から読みます。利用者が設定を変えるときは、UE が Ut で AS に HTTP の要求を送ります。MMTel AS は、Ut の要求を XCAP のサーバーとして受け、同じ設定を Sh で HSS に書きます。音声が要るときは、AS が Mr' で MRFC に頼みます。

| 参照点 | どこの間か | プロトコル | 運ぶもの |
| --- | --- | --- | --- |
| ISC | S-CSCF と AS | SIP | iFC に一致した要求 |
| Cx | S-CSCF と HSS | Diameter | 登録のときに受け取る、iFC を含むプロファイル |
| Sh | AS と HSS | Diameter | 利用者ごとのサービスの設定 |
| Ut | UE と AS | HTTP（XCAP） | 利用者が変える設定 |
| Mr' | AS と MRFC | SIP | 音声ガイダンス、呼び出し音、会議の頼み |

## S-CSCF が要求を AS に渡す

### iFC は登録のときに届く

S-CSCF は登録を受け付けるとき、SAR で HSS からユーザープロファイルを受け取ります（[REGISTER が 2 回送られる理由](registration-two-registers.md)）。プロファイルには iFC が並んでいます。iFC の 1 つ 1 つが、どの要求を、どのサーバーへ送るかを表します（TS 29.228 Annex E）。この構成の HSS は、どの加入者にも次の 6 つの条件を与えています。

| 優先度 | 一致する要求 | 送り先 |
| --- | --- | --- |
| 0 | REGISTER | IP-SM-GW |
| 1 | 利用者が送るショートメッセージの MESSAGE | IP-SM-GW |
| 10 | 登録した利用者がかける INVITE | MMTel AS |
| 11 | 登録した利用者への INVITE | MMTel AS |
| 12 | 登録していない利用者への INVITE | MMTel AS |
| 13 | 利用者への通話を AS が転送した INVITE | MMTel AS |

INVITE の 4 つの条件は、要求が利用者の何であるか（session case）で分かれています。そのため、1 本の通話の INVITE は、発信者の S-CSCF では優先度 10 の条件で発信者のための AS に、着信者の S-CSCF では優先度 11 の条件で着信者のための AS に届きます。AS が応答しないときに通話を終えるか続けるかも、条件ごとに決まっています。条件の書き方と評価する関数、AS が応答しないときの扱いは、[iFC と MMTel AS の付加サービス](mmtel.md#1-つの条件が一致するとき) の章で追います。

### 一致した条件の AS に送る

S-CSCF は条件を優先度の小さい順に並べ、上から照らし合わせます。UE 1 が UE 2 に電話をかけると、INVITE は発信側の S-CSCF で優先度 10 の条件に一致します。

![S-CSCF が UE 1 の INVITE を iFC と照らし合わせ、P-Served-User と ODI 付きの Route と Record-Route を追加して MMTel AS に送る](figures/07-mmtel.ifc.send.svg)

S-CSCF が AS に送る INVITE には、AS を呼ぶためのヘッダが 2 つ加わります。1 つは Route です。先頭に AS、その次に ODI を付けた S-CSCF 自身の URI が入ります。

```text
Route: <sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>,<sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr;odi=...>
```

INVITE はまず AS に届き、AS が送り返すと S-CSCF に戻ってきます。ODI の値はランダムな文字列で、S-CSCF はその値に、どこまで照らし合わせたかを結び付けて保存します（TS 24.229 5.4.3.4）。

もう 1 つは P-Served-User です。この要求が誰のための、どの場合のものかを AS に伝えます。1 つの MMTel AS が通話の両端を受け持つので、AS はこれを見て、発信側のサービスを動かすか着信側のサービスを動かすかを決めます。

```text
P-Served-User: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;sescase=orig;regstate=reg
```

ほかに、S-CSCF は自分の URI を入れた Record-Route も加えます。INVITE のようにダイアログを作る要求のときです。信頼ドメインの中の AS に送る要求を Record-Route するかを、TS 24.229 は事業者の方針に任せていて（5.4.3.2 の手順 13、5.4.3.3 の手順 13）、この S-CSCF はいつも加えます。そのため、このあとダイアログの中で送る要求も S-CSCF を通ります。Record-Route でダイアログの経路がどう決まるかは、[通話のトランザクション、ダイアログ、メディアの交渉](call-signaling.md#record-route-を付けるノードと通話のあいだ保持するもの) の章で見ます。

Route と P-Served-User を作るコードと、AS が受け取った P-Served-User をどう読むかは、[iFC と MMTel AS の付加サービス](mmtel.md#as-は-p-served-user-で側を知る) の章にあります。

## AS が要求を送り返すと、S-CSCF は次の条件から続ける

AS が何をするかは、AS ごとに違います。S-CSCF は AS の中身を知らないので、どの AS にも同じように ODI を付けて送ります。

- **MMTel AS は送り返します**: AS は受けた INVITE に UA として応答し、自分の Call-ID を付けた新しい INVITE を、残りの Route に沿って送ります。新しい INVITE は ODI を持って S-CSCF に戻ります。このような AS を routeing B2BUA と呼びます（TS 24.229 5.7.5）。
- **IP-SM-GW は送り返しません**: MESSAGE を UA として受け取って終わらせ（TS 24.229 5.7.2）、ショートメッセージをサービスセンタへ渡します。

戻ってきた要求を受けた S-CSCF は、ODI から保存した状態を読み、一致した条件の次から照らし合わせを続けます。同じ AS に同じ要求をもう一度送ることはありません。どの条件も残っていなければ、要求は宛先へ進みます。発信側なら番号を引いて着信者の網へ、着信側なら着信者の UE へです。

この仕組みで、1 つの通話は MMTel AS を 2 回通ります。1 回目は UE 1 の S-CSCF が発信側の条件で、2 回目は UE 2 の S-CSCF が着信側の条件で送ります。

![UE 1 の INVITE は S-CSCF から UE 1 のための MMTel AS へ行って戻り、I-CSCF を通って UE 2 の S-CSCF に届き、UE 2 のための MMTel AS へ行って戻ってから UE 2 に届く](figures/07-mmtel.odi.whole.svg)

手順書のキャプチャで、サービスをすべて止めた通常の通話のうち、AS に関わるフレームを順に並べると次のようになります（フレームの番号は省きました）。

```text
UE 1   -> P-CSCF  C1 INVITE tel:+12025550102
S-CSCF -> MMTel   C1 INVITE  P-Served-User: <UE 1>;sescase=orig;regstate=reg, Route: mmtel, scscf;odi
MMTel  -> HSS        UDR  Data-Reference 0 (RepositoryData), Service-Indication MMTEL-Services, UE 1
HSS    -> MMTel      UDA 2001 with UE 1's MMTelServices
MMTel  -> S-CSCF  C2 INVITE  same icid-value, Route: scscf;odi
I-CSCF -> HSS        LIR  sip:+12025550102@...
S-CSCF -> MMTel   C2 INVITE  P-Served-User: <UE 2>;sescase=term;regstate=reg
MMTel  -> S-CSCF  C3 INVITE  same icid-value
P-CSCF -> UE 2    C3 INVITE
```

AS は INVITE を受けるたびに、UDR で served user の設定を読みます。既定の設定では何も変えずに、新しい INVITE を送り返します。AS が送り返した INVITE の Route には、ODI を付けた S-CSCF だけが残っています。

AS が新しい INVITE を作るたびに、ダイアログが分かれます。UE 1 から UE 1 の AS までが 1 つ目、UE 1 の AS から UE 2 の AS までが 2 つ目、UE 2 の AS から UE 2 までが 3 つ目のダイアログです。上のフレームの C1、C2、C3 がこの 3 つです。それぞれが自分の Call-ID、タグ、CSeq を持ちます。キャプチャで 1 つの Call-ID だけを追うと、通話の 3 分の 1 しか見えません。網の中では、3 つのダイアログとも同じ P-Charging-Vector の icid-value を持つので、それで 1 つの通話にまとめられます。

図では MMTel AS を 2 か所に描いていますが、この構成では同じ 1 台です。上は UE 1 のサービスを、下は UE 2 のサービスを動かすときの姿です。

転送では、UE 2 のための AS が INVITE を UE 2 ではなく UE 3 へ送り返します。S-CSCF はそれを転送だと気づき、優先度 13 の条件で INVITE をもう一度 AS に送ります。そのため転送した通話では、ダイアログがさらに増えます。どの条件で何が変わるかは [iFC と MMTel AS の付加サービス](mmtel.md) の章で追います。

## 標準が決めていることと、この実装が選んだこと

| 項目 | 標準 | この実装 |
| --- | --- | --- |
| iFC を照らし合わせる順と、AS への送り方 | TS 24.229 5.4.3.2（発信側）と 5.4.3.3（着信側）。優先度の順に照らし、Route に AS と ODI 付きの S-CSCF を入れる | そのとおり |
| P-Served-User の `sescase` と `regstate` | 付けるかどうかは事業者が決める | S-CSCF がいつも付ける |
| AS に送る要求の Record-Route | 信頼ドメインの中の AS なら、付けるかどうかは事業者が決める（TS 24.229 5.4.3.2 と 5.4.3.3 の手順 13） | ダイアログを作る要求に、S-CSCF がいつも付ける |
| AS の動き方 | AS は UA、プロキシ、B2BUA のどれとしても動ける（TS 24.229 5.7） | MMTel AS はどのサービスでも B2BUA。IP-SM-GW は UA |
| AS が読む設定 | TS 29.364 8.1 は、HSS から設定を読んだ AS に、その変更の通知の購読を勧める。購読の手順は Sh-Subs-Notif で、Diameter では SNR と SNA（TS 29.328 6.1.3） | 購読せず、通話ごとに読む。購読を省いた簡略化 |
| 割り当て | 事業者が iFC を決める | どの加入者の INVITE も MMTel AS を通る |

## 試験で確かめていること

- `internal/scscf/services_test.go` の `TestPServedUser`。S-CSCF が AS に送る要求に、served user、session case、登録の状態を P-Served-User で付け、宛先や UE へ出る要求には付けないことを確かめています。
- 同じファイルの `TestRequestBackFromAProxyAS`。AS が ODI を付けた要求を送り返すと、S-CSCF が次の条件から続け、条件が残っていなければ宛先へ送ることを確かめています。`TestTerminatingApplicationServer` は着信側で同じことを確かめます。
- `internal/mmtel/network_test.go` の `TestPlainCallThroughTheAS`。既定の設定の文書では、通話が両側で MMTel AS を通り、AS が無いときと同じように音声までつながることを確かめています。
- `internal/mmtel/charging_network_test.go` の `TestOneICIDThroughTheIMS`。3 つのダイアログのどのノードにも同じ icid-value が届き、UE には P-Charging-Vector が届かないことを確かめています。

著者はこれらの試験を実行し、通ることを確かめました。表の値は `deploy/compose/hss.yaml` の設定と、手順書に載っている値です。フレームの並びは手順書のキャプチャのものです。図はこの構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。条項番号は、手順書と同じ TS 24.229 V20.1.0 のものです。

## 手順書とスライドで見る

実際の INVITE で P-Served-User と ODI を見たいときは、手順書 [MMTel AS の付加サービス](../../guide/ja/mmtel.md#as-を通る通常の通話) の「AS を通る通常の通話」に、キャプチャのフレームの並びがあります。IP-SM-GW への第三者 REGISTER は手順書 [SMS の流れを追う](../../guide/ja/sms.md) にあります。スライドでは [付加サービスのデッキ](../../../slides/decks/ja/07-mmtel.md) の「付加サービスはどこで動くか」と「ODI と 3 つのダイアログ」のシーンが、この章の図を段階に分けて見せます。

iFC の条件と、MMTel AS の各サービスがどの判断で動くかは、中級の章 [iFC と MMTel AS の付加サービス](mmtel.md) で詳しく追います。

次の章では、携帯電話が IMS を使うときに登録と通話の手前と下で変わるものと、別の事業者の網との境界を見ます。[携帯のアクセスと、別の事業者の網](access-and-borders.md)
