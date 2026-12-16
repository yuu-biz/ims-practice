# 登録で決まる 3 つのこと

入門の [初回登録](first-registration.md) では、IMS-AKA で登録する VoLTE の端末を例に、登録が網の中に「この利用者はいまこの Contact にいて、この経路で到達でき、この期限まで有効である」という状態を作ることを説明しました。この章は同じ登録を `deploy/compose` の構成で追い、端末の場所、本人であること、このあとの要求の経路という 3 つが、どのノードで決まり、S-CSCF が返す 200 OK のどのヘッダで UE に戻るかを示します。

登録は、このほかに 2 つのことをします。一緒に登録された識別子を 200 OK の P-Associated-URI で端末に知らせます。そして、登録のあとに続く仕組みを始めます。P-CSCF と端末は登録の状態を購読し（reg イベント）、S-CSCF はアプリケーションサーバーにも利用者を登録します（第三者 REGISTER）。

この章は、中級で登録を扱う章の入口です。それぞれの仕組みを条件ごとに追う章は、各節の終わりと [詳しく読む章](#詳しく読む章) で案内します。識別子と Contact の意味は [網への接続と IMS への登録](connect-then-register.md) で、相互認証と、登録の前・途中・後に各装置が保持する状態は [初回登録](first-registration.md) で説明したので、ここでは繰り返しません。

## この章で扱う構成

例は `deploy/compose` の構成で、SIM カードの無いソフトフォン型の UE が SIP Digest で登録する場合です。入門の例とは違い、認証には USIM の鍵ではなくパスワードを使い、P-CSCF とのあいだにセキュリティアソシエーションを作りません。登録に関わるノードは次のとおりです。

| ノード | 登録で受け持つこと |
| --- | --- |
| UE | REGISTER を送り、認証のチャレンジに応答する。200 OK の経路を保存する |
| P-CSCF | UE から見て最初の中継点。ホーム網の入口を DNS で探し、REGISTER に Path を付ける |
| I-CSCF | ホーム網の入口。この利用者を担当する S-CSCF を HSS に尋ね、REGISTER をそこへ送る |
| S-CSCF | 登録を受け付けるノード（レジストラ）。利用者を認証し、登録先を保存する |
| HSS | 加入者のデータベース。認証の情報とユーザープロファイルを持ち、担当の S-CSCF を記録する |
| IP-SM-GW | SMS のアプリケーションサーバー。S-CSCF が第三者 REGISTER で利用者を登録する |

試験用の利用者は、プライベートユーザ識別子（IMPI） `001010000000001@ims.mnc001.mcc001.3gppnetwork.org` と、パブリックユーザ識別子（IMPU） `sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org` を持ちます。

VoLTE の端末は USIM の鍵を使う IMS-AKA で登録します。決まる 3 つのことは同じで、認証の方法と、P-CSCF とのあいだの保護が違います。この構成で IMS-AKA の登録を追う章は [VoLTE の章](volte.md) です。

## 登録の往復の全体

![UE から見ると REGISTER、401、REGISTER、200 OK の往復。網の中では I-CSCF が UAR を 2 回、S-CSCF が MAR と SAR を 1 回ずつ HSS に送る。図の下の表は、S-CSCF が返す 200 OK の主なヘッダで、Path、Service-Route、P-Associated-URI、Contact、Authentication-Info の行がある。Contact の行には `+g.3gpp.smsip` と expires=3600 がある](figures/04-registration.overview.settled.svg)

UE から見ると、やり取りは REGISTER、401、REGISTER、200 OK の 4 つです。2 つの REGISTER はどちらも P-CSCF と I-CSCF を通って S-CSCF に届き、401 と 200 OK は同じ経路を逆にたどります。網の中では HSS への問い合わせが 4 回あります。I-CSCF が担当の S-CSCF を尋ねる UAR が 2 回、S-CSCF が認証の情報を求める MAR と、登録を知らせる SAR が 1 回ずつです。

図の下の表は、S-CSCF が返す 200 OK の主なヘッダです。登録で決まったことは、この 200 OK の値として UE に戻ります。場所は Contact とその期限、経路は Path と Service-Route、一緒に登録された識別子は P-Associated-URI です。Authentication-Info の `rspauth` は、網の側も本物であることの証明です。図の 401 の `nonce=N1` は説明のための例の値です。記録にある実際の値は [REGISTER が 2 回送られる理由](registration-two-registers.md#往復の全体像) に載せました。

| 決まること | 伝えるもの | 決めるノード | 保存するノード |
| --- | --- | --- | --- |
| 端末の場所 | REGISTER の Contact | S-CSCF が受け付け、期限を決める | S-CSCF の登録先 |
| 本人であること | 2 回目の REGISTER の認証応答（`response`） | S-CSCF が HSS の H(A1) で確かめる | HSS が担当の S-CSCF を、S-CSCF が登録先を記録する |
| 後の要求の経路 | REGISTER の Path、200 OK の Service-Route | P-CSCF が Path を、S-CSCF が Service-Route を作る | Path は S-CSCF、Service-Route は UE（P-CSCF も記録する） |

## 端末の場所

REGISTER の Request-URI は、サーバーではなくホーム網のドメイン `ims.mnc001.mcc001.3gppnetwork.org` です。どのサーバーが受け付けるかは網が決めます。P-CSCF が DNS でホーム網の入口の I-CSCF を探し、I-CSCF が HSS に尋ねて S-CSCF を決めます。

この構成の UE の Contact は、ユーザー部に UUID の入った `sip:...@172.28.0.100:5060` です。S-CSCF は、この Contact を登録先（バインディング）として期限と一緒に保存します。UE は 600000 秒を求めますが、S-CSCF は設定の上限の 3600 秒まで短くし、200 OK の Contact の `expires` でその値を返します。UE は期限が切れる前に再登録します。この構成の 3600 秒の登録なら、期限の 600 秒前です（TS 24.229 5.1.1.4.1）。図の下にある 200 OK の表で、Contact の行にある `+g.3gpp.smsip` は、この登録先がショートメッセージを IMS で受けられることを示す機能タグです（TS 24.341 5.3.2.2）。この構成の UE は、これを Contact に付けて登録します。使われ方は [SMS の配達と報告](sms.md) で説明します。

## 本人であること

1 回目の REGISTER は「誰か」を伝え、2 回目の REGISTER は「本人であること」を示します。1 回目の Authorization にはプライベートユーザ識別子だけが入り、認証応答は空です。S-CSCF は HSS から認証の情報を受け取り、401 でチャレンジ（nonce）を返します。UE はパスワードと nonce から認証応答を計算し、2 回目の REGISTER に入れます。

HSS は S-CSCF にパスワードを渡しません。渡すのは、ユーザー名、realm、パスワードから計算したハッシュの H(A1) です。S-CSCF はこれだけで認証応答を確かめられます。200 OK の Authentication-Info の `rspauth` は、S-CSCF も H(A1) を知っていることの証明で、UE はこれで網の側も本物だと確かめます。入門の IMS-AKA では端末が 401 の AUTN で網を認証しましたが、SIP Digest では 200 OK の `rspauth` で網を認証します。

I-CSCF は 1 回の登録で HSS に 2 回尋ねます。1 回目の応答は DIAMETER_FIRST_REGISTRATION と、担当に必要な能力（Server-Capabilities）で、I-CSCF がそれに合う S-CSCF を選びます。2 回目の応答は DIAMETER_SUBSEQUENT_REGISTRATION と、HSS が MAR のときに記録した S-CSCF の名前（Server-Name）です。そのため 2 回目の REGISTER も同じ S-CSCF に届きます。

この往復のあいだに HSS と S-CSCF が何を記録するか、パスワードが誤っていると何が起きるか、SIP Digest と IMS-AKA で何が違うかは、[REGISTER が 2 回送られる理由](registration-two-registers.md) で見ます。

## このあとの要求の経路

登録は、このあとに出る新しい要求の経路を向きごとに 1 つずつ決めます。Path は UE あての要求の経路で、Service-Route は UE が出す要求の経路です（意味は [初回登録](first-registration.md) で説明しました）。次は、ソフトフォン型の UE 1（Compose の `ue`）に届いた 200 OK の行です。UE が送受信するメッセージと試験が照らし合わせている記録から引き、ここで読まない行を `…` で省きました。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 200 OK
…
CSeq: 2 REGISTER
Path: <sip:term@pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
Service-Route: <sip:orig@scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
P-Associated-URI: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>
P-Associated-URI: <tel:+12025550101>
```

UE 1 が登録のあとで送った INVITE には、次の 2 つの Route があります。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
INVITE tel:+12025550102 SIP/2.0
…
Route: <sip:pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
Route: <sip:orig@scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
```

200 OK の Path は、P-CSCF が REGISTER に入れた値を、S-CSCF が保存したうえで応答にコピーしたものです（RFC 3327 5.3、TS 24.229 5.4.1.2.2F）。Service-Route の値は、INVITE の 2 つ目の Route と同じです。UE は 200 OK の Service-Route を保存し（TS 24.229 5.1.1.2.1）、新しい要求の Route では、P-CSCF の URI のあとにその値を並べます（TS 24.229 5.1.2A.1.1、RFC 3608 6.1）。1 つ目の Route の P-CSCF のポートが 5060 番なのは、TLS を使わない SIP Digest では、登録に使った P-CSCF の、保護の無いサーバーポートを使うためです（5.1.2A.1.1）。2 つの経路の役目は次のとおりです。

| 経路 | 作るノード | 保存するノード | 使う要求 |
| --- | --- | --- | --- |
| Path | P-CSCF が REGISTER に入れる | S-CSCF が登録先と一緒に保存する | この UE あての INVITE。S-CSCF は Request-URI を Contact にし、Path を Route に入れて、UE が登録に使った P-CSCF を通して送る |
| Service-Route | S-CSCF が 200 OK に入れる | UE（P-CSCF も記録する） | UE の発信の INVITE や SUBSCRIBE。要求は I-CSCF を通らずに自分の S-CSCF に届く |

どちらも、いま送った REGISTER への応答が戻る経路（Via）とは別のものです。ユーザー部の `term` と `orig` は、要求の向きを受け手が見分けるための印です。誰がどの値を作り、どの条件のときにどの要求で使うかは、[Path と Service-Route の使い分け](registration-routes.md) で見ます。

## 一緒に登録される識別子

利用者は、パブリックユーザ識別子を 1 つだけ持つとは限りません。この構成の試験用の利用者は、SIP URI の `sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org` と、電話番号の `tel:+12025550101` の 2 つを持ちます。1 つを登録すると、組になっている識別子がすべて登録されます。

S-CSCF は SAR の応答（SAA）でユーザープロファイルを HSS から受け取ります。プロファイルには、この識別子の組と、要求にどのアプリケーションサーバーを加えるかを決める iFC が入っています。S-CSCF は 200 OK を組み立てるときに、識別子の組を P-Associated-URI に並べます。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
		for _, id := range reg.NonBarredIdentities() {
			r.Add("P-Associated-URI", "<"+id+">")
		}
```

`reg.NonBarredIdentities()` は、組の識別子のうち規制されていないものを、既定の識別子を先頭にして返します（TS 24.229 5.4.1.2.2F）。規制された識別子は入りません。UE は最初の P-Associated-URI を既定の識別子として扱い、購読などの要求に使います。[このあとの要求の経路](#このあとの要求の経路) に載せた 200 OK の 2 つの P-Associated-URI が、この組です。1 行目が既定の識別子の SIP URI で、2 行目が電話番号の tel URI です。P-Associated-URI は、登録した識別子に結び付いた URI を並べるヘッダです（RFC 7315 4.1.2）。

## 登録のあとに続くこと

200 OK で登録は決まりますが、網の仕事はそこで終わりません。

- **登録の状態の購読**: P-CSCF と UE は、`Event: reg` の SUBSCRIBE で登録の状態を購読します。S-CSCF は状態が変わるたびに NOTIFY で知らせます。UE が自分で解除しなかった登録の終わり、たとえば期限切れや網からの取り消しも、これで分かります。
- **第三者 REGISTER**: S-CSCF はプロファイルの iFC に従い、IP-SM-GW にも REGISTER を送ります。IP-SM-GW も登録の状態を購読し、この利用者の SMS を受け持つことを HSS に知らせます。UE はこれを待ちません。
- **更新と終わり方**: UE は期限の前に再登録します。登録の解除では、P-CSCF が IP の対応付けを持っているので、S-CSCF はチャレンジし直さず、401 は返りません。更新されない登録は期限で終わり、HSS から加入を削除すると、網が登録を取り消します。

これらは [登録の更新、解除、購読、網からの取り消し](registration-lifecycle.md) で見ます。また、網の中で遅れた古い解除の要求が新しい登録を消さない仕組みは、[遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md) で見ます。

## 詳しく読む章

| 問い | 章 |
| --- | --- |
| なぜ REGISTER を 2 回送るのか。担当の S-CSCF は誰が決めるのか | [REGISTER が 2 回送られる理由](registration-two-registers.md) |
| Path と Service-Route は、誰が何のために使うのか | [Path と Service-Route の使い分け](registration-routes.md) |
| 遅れて届いた解除が、新しい登録を消さないのはなぜか | [遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md) |
| 登録のあと、購読、第三者 REGISTER、解除、期限切れ、網からの取り消しで何が起きるか | [登録の更新、解除、購読、網からの取り消し](registration-lifecycle.md) |

## 試験で確かめていること

- `internal/scscf/scscf_test.go` の `TestRegistrationWithSIPDigest`。最初の REGISTER が 401 を受けること、認証応答を含む REGISTER への 200 OK に、Service-Route、P-Associated-URI、Path、`expires=3600` の Contact、正しい `rspauth` が入ることを確かめています。続けて、`ip-assoc-yes` の付いた解除がチャレンジし直されずに 200 OK を受け、HSS に届いた SAR が `REGISTRATION` と USER_DEREGISTRATION の 2 つであることも確かめています。
- `internal/ue/ue_test.go` の `TestRegisterRefreshAndDeregisterThroughTheWholeIMS`。P-CSCF から HSS までのすべてのノードを 1 つのプロセスの中で動かし、登録、再登録、解除が通ることを確かめています。
- `internal/ue/messages_test.go` の `TestSoftphoneRecord`。Compose と同じ識別子の 2 台のソフトフォンを IMS 全体で登録させて通話させ、UE が送受信したメッセージを、この章が引いた記録と比べています。実行ごとに変わる値は伏せて比べます。

どれも、このリポジトリの Go の試験として通ることを確かめています。図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。

## 手順書とスライドで見る

実際のキャプチャで同じ往復を見たいときは、手順書の [登録を実行する](../../guide/ja/registration.md#登録を実行する) と [キャプチャを開く](../../guide/ja/registration.md#キャプチャを開く) に手順があります。スライドでは [登録のデッキ](../../../slides/decks/ja/04-registration.md) の「全体の流れ」のシーンが、この章の図を段階に分けて見せます。

次の章では、登録で決まった経路を使って、電話をかける流れを見ます。[番号から相手の電話へ](call.md)
