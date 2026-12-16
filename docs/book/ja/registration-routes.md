# Path と Service-Route の使い分け

登録のあと、この UE あての INVITE が S-CSCF に届いたとします。S-CSCF は、UE と直接やり取りしたことがありません。REGISTER は P-CSCF と I-CSCF を経て届いたからです。それでも S-CSCF は、UE が登録に使った P-CSCF を通して、INVITE を UE へ届けます。反対に、UE が発信すると、INVITE は I-CSCF に寄らずに、UE を担当する S-CSCF へまっすぐ届きます。

どちらも、登録の 200 OK までに、向きごとに 1 つずつ経路が残されたからです。網から UE への経路が Path、UE から網への経路が Service-Route です。ただし、経路が残っているだけでは、要求は正しく届きません。届いた要求がどちら向きのものかを各ノードが見分け、登録がいまも有効かを確かめ、UE が入れた経路が登録のものと同じかを照らし合わせて、初めて経路が使われます。この章は、その条件ごとに、判断、状態、結果がどう変わるかを、TS 24.229（V18.11.0）の条項とこの実装の関数で追います。

この章は、入門の [初回登録](first-registration.md) と [通話の確立から終了まで](first-call.md) を前提にします。例は `deploy/compose` の構成で、UE、P-CSCF、S-CSCF のあいだの区間を見ます。認証の方式には依存しないので、SIP Digest で登録するソフトフォンでも、IMS-AKA で登録する VoLTE の UE でも同じです。

## 登録が残す 2 つの経路

![S-CSCF は REGISTER の Path を登録先と一緒に保存し、UE は 200 OK の Service-Route を保存し、P-CSCF も同じ Service-Route を記録する](figures/04-registration.routes.register.svg)

2 つの経路は、別のノードが作り、別のノードが保存します。

- **Path**: P-CSCF は、REGISTER を I-CSCF へ転送する前に、自分の URI を Path に入れます（TS 24.229 5.2.2.1）。この構成の値は、SIP Digest で登録した UE では `sip:term@pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr` です。IMS-AKA で登録した UE では、REGISTER が保護されたポートで届くので、P-CSCF は保護されたサーバーポートの URI（`...:5064;lr`）を入れます。着信の要求も、そのポートに届くようにするためです。末尾の `;lr` は、この URI のノードが loose routing に従うという印です（RFC 3261 19.1.1）。loose routing では、Request-URI は最終的な宛先のまま残り、Route の URI は途中で通る経由地だけを表します（RFC 3261 6）。S-CSCF は、登録を受け付けるときに、Path の並びを Contact と期限と一緒に保存します。RFC 3327 5.3 は、レジストラが Path の並びを、その Contact の登録に結び付けて保存するよう定めています。
- **Service-Route**: S-CSCF は、200 OK に自分の URI を Service-Route として入れます（TS 24.229 5.4.1.2.2F）。UE はそれを保存し、P-CSCF も同じ 200 OK から記録します。

S-CSCF が 200 OK を組み立てる部分の最初が、この 2 つです。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) bindingResponse(reg Registration, expires time.Duration, c sip.Credentials, ch Challenge) func(*sip.Message) {
	return func(r *sip.Message) {
		for _, p := range reg.Path {
			r.Add("Path", p)
		}
		r.Add("Service-Route", fmt.Sprintf("<sip:orig@%s:%d;lr>", s.cfg.Host, s.cfg.Port))
```

`reg` は保存した登録です。Path は REGISTER で受け取った値をそのまま返し、Service-Route は S-CSCF が自分のホスト名とポートから作ります。2 つの URI のユーザー部 `term` と `orig` は、あとで要求の向きを見分けるための印です。次の節で使います。

| | Path | Service-Route |
| --- | --- | --- |
| 値を作るノード | P-CSCF が REGISTER に入れる | S-CSCF が 200 OK に入れる |
| 保存するノード | S-CSCF（登録の一部として） | UE。P-CSCF も記録する |
| 使う要求 | 登録した UE あての新しい要求 | UE が出す新しい要求 |
| 向きの印 | ユーザー部の `term` | ユーザー部の `orig` |

## 向きは一番上の Route で決まる

P-CSCF と S-CSCF は、どちらも UE から来る要求と UE へ向かう要求の両方を受けます。どちらとして扱うかで、このあとの手順がまるで違います。2 つのノードは、要求の一番上の Route が、自分が登録のときに配った URI のどれかを見て決めます。

TS 24.229 の 5.2.6.2 は、P-CSCF に、登録のときに Path に加えた着信用の情報を要求が使っていれば着信側、使っていなければ発信側として扱うよう求めます。情報の形は、受けたポート、一番上の Route のユーザー部やパラメータのどれでもよいとしています。この実装は、ユーザー部 `term` を使います。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	out := req.Clone()
	top, popped := sip.PopOwnRoute(out, p.ownURIs()...)
	// The Path URI that the P-CSCF put in the REGISTER marks requests to
	// the UE (5.2.6.2).
	l := originating
	if popped && top.User == "term" {
		l = terminating
	}
```

`PopOwnRoute` は、一番上の Route が P-CSCF 自身の URI なら取り除いて返します。それが `term` なら着信側（`terminating`）、そうでなければ発信側（`originating`）です。UE が発信の INVITE の先頭に置く P-CSCF の URI にはユーザー部が無いので、発信側になります。

S-CSCF も同じ考え方で、TS 24.229 の 5.4.3.1 に従います。Service-Route に入れた発信用の情報を使う要求は発信側、使わない要求は着信側です。S-CSCF には、アプリケーションサーバーが利用者の代わりに出す要求を示す `orig` のパラメータと、アプリケーションサーバーから戻ってきた要求という、もう 2 つの場合があります。

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	top, popped := sip.PopOwnRoute(out, s.ownURI())
	log := s.log.With("method", string(out.Method), "call_id", out.Get("Call-ID"))
	odi, returned := top.Params.Get(odiParam)
	if !ims.IsInDialog(st.Request) {
		s.chargeRequest(out)
	}
	switch {
	case ims.IsInDialog(st.Request):
		// A request within a dialog follows the route set the dialog
		// already has (RFC 3261 16.12).
		s.forward(st, out, nil, log)
	case popped && returned:
		s.fromApplicationServer(st, out, odi, log)
	case popped && top.User == "orig":
		s.startedSession(st, ims.OriginatingSession)
		s.originating(st, out, false, log)
	case popped && onBehalf(top):
		s.startedSession(st, ims.OriginatingSession)
		s.originating(st, out, true, log)
	default:
		s.startedSession(st, ims.TerminatingSession)
		s.terminating(st, out, log)
	}
```

`top` と `popped` は P-CSCF と同じく `PopOwnRoute` の結果で、`returned` は、取り除いた Route に `odi` のパラメータがあったかどうかです。ダイアログの外の要求に P-Charging-Vector があれば、向きを決める前に `chargeRequest` がその IOI を書き換えます。P-Charging-Vector は、各ノードの課金の記録を突き合わせるための値を運ぶヘッダです。その orig-ioi は、要求を送った事業者の網を示す識別子です（TS 24.229 4.5.4）。S-CSCF は、この要求を AS か着信者の側へ送り出す網のノードになります。そのため、届いた IOI を取り除き、orig-ioi にこの網のホームドメインを入れます。`switch` は上から順に条件を見ます。ダイアログの中の要求（To にタグがある要求）だけは、一番上の Route を見る前に分けます（`ims.IsInDialog`）。その経路は、登録ではなくダイアログで決まっているからです。

| 届いた要求 | S-CSCF の判断 |
| --- | --- |
| ダイアログの中の要求 | 向きを決めず、ダイアログの経路に従って転送する |
| 一番上の Route が自分の URI で、アプリケーションサーバーから戻った印（`odi`）がある | 途中だったサービスの続き |
| 一番上の Route が自分の URI で、ユーザー部が `orig`（Service-Route） | 登録した UE の発信 |
| 一番上の Route が自分の URI で、パラメータ `orig` がある | アプリケーションサーバーが利用者の代わりに出す発信 |
| どれでもない | 着信。保存した登録へ届ける |

Path と Service-Route は、行き先を示すだけでなく、届いた要求の向きを受け手に教える役目も持っているのです。

## 着信の要求は、保存した Path に沿って届く

着信と判断した S-CSCF は、サービスを加えたあと、保存した登録から最終的な宛先と途中の経由地を決めます。TS 24.229 の 5.4.3.3 の手順です。ここで結果を分ける条件は 3 つあります。

1. **要求がすでに Route を持っているか**: アプリケーションサーバーが経路を決めて返してきた要求は、その Route に従います。
2. **登録があるか**: 登録が無い、または期限が過ぎていれば、届ける宛先がありません。
3. **発信者の条件に Contact が合うか**: 発信者が Accept-Contact で端末の能力を求め、登録した Contact がそれを満たさなければ、届ける宛先がありません（TS 24.229 5.4.3.3 の手順 9、RFC 3841 7.2.4）。

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	reg, ok, err := s.store.RegistrationOf(context.Background(), d.ServedUser)
	if err != nil {
		s.storeFailed(st, err, log)
		return
	}
	if !ok {
		// Step 10: no contact to route to. The user may have gone while
		// an application server held the request.
		log.Info("callee has no registration", "callee", d.ServedUser)
		s.respond(st, 480, nil)
		return
	}
```

`d.ServedUser` は着信者のパブリックユーザ識別子です。`RegistrationOf` が、その識別子の登録を保存先から引きます。見つからなければ 480 を返します。登録があっても、Contact が Accept-Contact の条件を満たさなければ、同じく 480 を返します。保存先そのものを読めないとき（`err`）は、「登録が無い」と取り違えないように、別の応答（500）にします。期限を過ぎた登録は、片付けの処理が来る前でも、ここで「無い」として扱われます。

条件を満たすと、S-CSCF は Request-URI と Route を書き換えます。

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	out.RequestURI = reg.Contact
	for i := len(reg.Path) - 1; i >= 0; i-- {
		out.Prepend("Route", reg.Path[i])
	}
```

`reg.Contact` は UE が登録した宛先で、最終的な宛先になります。`reg.Path` は途中の経由地で、保存した順のまま Route の先頭に入ります。後ろから `Prepend` するのは、並びを崩さないためです。RFC 3327 5.4 も、ホームのプロキシが Request-URI を登録した Contact に書き換え、保存した Path を Route にすると定めています。

![着信の INVITE は、S-CSCF から、保存した Path の P-CSCF を通って UE に届く](figures/04-registration.routes.path.svg)

次の表の Request-URI は、試験 `TestTerminatingCallFollowsThePath` が登録する試験用の Contact です。`deploy/compose` の構成で UE 2 に着信するときは、UE 2 が登録した Contact が Request-URI になります。[登録で決まる 3 つのこと](registration.md) で見たとおり、この構成の UE の Contact はユーザー部に UUID が入り、UE 2 では `sip:...@172.28.0.101:5060` です。

| ヘッダ | 値 | 役目 |
| --- | --- | --- |
| Request-URI | `sip:001010000000001@192.0.2.10:5060` | 登録した Contact。最終的な宛先 |
| Route | `<sip:term@pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>` | 保存した Path。途中の経由地 |

INVITE は Route の P-CSCF に届き、P-CSCF は一番上の Route の `term` で着信側と判断します。P-CSCF にも、ここで結果を分ける条件があります。着信の要求の Request-URI は、UE が登録した Contact のはずです。P-CSCF は、まずそれを読めるかを確かめます。SIP の URI として読めないか、スキームの無い文字列なら、この実装は 400 を返します（RFC 3261 16.3 の手順 1 は、そのような要求を転送できないとしていますが、応答のコードは決めていません）。SIP、SIPS、tel のどれでもないスキームなら 416 を返します（RFC 3261 16.3 の手順 2）。どちらのときも、要求を UE へ送りません。UE が Contact に登録するのは SIP の URI だけなので（TS 24.229 5.1.1.2.1 の c）、tel の URI には当たる記録がありません。Request-URI の Contact に当たる登録の記録が無いときは、この実装は 480 を返します。記録があっても、UE への信号用のベアラが失われたとポリシー制御の装置（PCRF）から通知されていれば、500 を返します（TS 24.229 5.2.6.4.3 の手順 1）。記録があれば、要求を UE が REGISTER を送ってきたアドレスへ送ります。UE が NAT の後ろにいれば、Contact のアドレスには届かないからです。UE が登録に使った P-CSCF を必ず通るので、P-CSCF はその UE との IP の対応や、声の中継の制御を続けられます。

## 発信の要求は、Service-Route に沿って届く

反対向きでは、UE が経路を作ります。UE は、発信の INVITE の Route を次の関数で決めます。

[internal/ue/call.go](../../../internal/ue/call.go)

```go
// routeSet is the preloaded Route of a request from the UE: the P-CSCF,
// then the Service-Route of the registration (TS 24.229 5.1.2A.1.1).
func (u *UE) routeSet(reg Registration) []string {
	return append([]string{"<" + u.pcscfURI() + ";lr>"}, reg.ServiceRoute...)
}
```

`reg.ServiceRoute` は 200 OK で受け取った値です。P-CSCF の URI を先頭に置き、Service-Route を受け取った順に並べます。TS 24.229 の 5.1.2A.1.1 が、新しいダイアログや単独のトランザクションの要求に、UE がこの順で Route を作るよう定めています。RFC 3608 6.1 も、UE が Service-Route を、あとで送る最初の要求の Route に使うことを述べています。

![発信の INVITE は、UE から P-CSCF を通り、I-CSCF を通らずに発信者の S-CSCF に届く](figures/04-registration.routes.service-route.svg)

ここで条件になるのは、UE が入れた経路が、登録で決まったものと同じかです。UE が古い経路や違う経路を入れても、要求は登録した S-CSCF に届かなければなりません。P-CSCF は、自分の Route を取り除いた残りを、記録した Service-Route と比べます。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
		// Step 1 has already removed the P-CSCF's own Route. Step 2 ii:
		// the rest must be the Service-Route of the registration; option
		// b puts it there when the UE did not preload it right.
		if !equalRoutes(out.GetAll("Route"), a.ServiceRoute) {
			log.Info("replaced the preloaded Route with the Service-Route", "route", out.GetAll("Route"))
			out.Remove("Route")
			for _, r := range a.ServiceRoute {
				out.Add("Route", r)
			}
		}
```

`a` は、この UE の登録のときに P-CSCF が記録した内容です。残りの Route が Service-Route と違えば、P-CSCF は Route を消して Service-Route に入れ直します。TS 24.229 5.2.6.3.3 の手順 2 の ii は、違うときに 400 で断る方法と入れ直す方法の両方を挙げており、この実装は入れ直す方法を選んでいます。どちらでも、UE が登録した S-CSCF のほかに、UE の発信が届くことはありません。

| ヘッダ | 値 | 役目 |
| --- | --- | --- |
| Request-URI | `tel:+1-202-555-0102` | 相手の番号。UE は相手がどこにいるかを知らない |
| Route | `<sip:pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>`、`<sip:orig@scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>` | P-CSCF と、保存した Service-Route |

S-CSCF は一番上の Route の `orig` で発信側と判断します。この区間で I-CSCF を通らないのは、I-CSCF が「担当の S-CSCF を HSS に尋ねる」ためのノードで、発信者の担当はすでに Service-Route で分かっているからです。相手の網の入口では、相手の I-CSCF が相手の担当を尋ねます。

## 条件と結果のまとめ

| ノード | 条件 | 結果 | 根拠 |
| --- | --- | --- | --- |
| P-CSCF | 一番上の Route が自分の `term` | 着信側の手順 | TS 24.229 5.2.6.2 |
| P-CSCF | 発信で、残りの Route が Service-Route と違う | Service-Route に入れ直す | TS 24.229 5.2.6.3.3 |
| P-CSCF | 着信で、Request-URI を SIP の URI として読めない | 400 | この実装の選択（RFC 3261 16.3 の手順 1 はコードを決めていない） |
| P-CSCF | 着信で、Request-URI のスキームが SIP、SIPS、tel のどれでもない | 416 | RFC 3261 16.3 の手順 2 |
| P-CSCF | 着信で、信号用のベアラが失われている | 500 | TS 24.229 5.2.6.4.3 |
| P-CSCF | 着信で、Contact に当たる記録が無い | 480 | この実装の選択 |
| S-CSCF | 一番上の Route が自分の `orig` | 発信側の手順 | TS 24.229 5.4.3.1 |
| S-CSCF | 着信で、登録が無いか期限が過ぎた | 480 | TS 24.229 5.4.3.3 |
| S-CSCF | 着信で、Accept-Contact を満たす Contact が無い | 480 | TS 24.229 5.4.3.3、RFC 3841 7.2.4 |
| S-CSCF | 着信で、登録がある | Request-URI を Contact に、Route を Path にする | TS 24.229 5.4.3.3、RFC 3327 5.4 |

## 標準の求めと、この実装の値

TS 24.229 の 5.4.1.2.2F の c) A) は、Service-Route の S-CSCF の URI に、その経路を通って届く要求が、登録した UE の Contact（複数の登録の仕組みを使うなら、その登録の流れと Contact）から送られ、発信として扱うものだという印を入れるよう求めています。印の形は、URI のパラメータ、ユーザー部の文字列、ポートのどれでもよいとしています。

この実装の印は、ユーザー部の `orig` で、どの登録にも同じ値を返します。そのため S-CSCF は、URI からは「発信である」ことだけを知り、どの登録の Contact から来たかは区別しません。発信者が誰かは、TS 24.229 の 5.4.3.2 の手順 1 で決めます。手順 1 は、P-Served-User があればそれを、無ければ P-Asserted-Identity を使います。UE の発信では P-Served-User が無いので、P-CSCF が入れた P-Asserted-Identity から決めます。Service-Route の値を、すべての網でこの形になる標準の例として読まないでください。

## Via と Record-Route は別の役目

この章の 2 つの経路は、どちらも「このあとに出す新しい要求」の経路です。ほかの 2 つのヘッダと混ぜないようにします。

- **Via** は、いま送っている要求への応答が戻る経路です。各ノードが要求を転送するときに自分の Via を追加し、応答が戻るときに取り除きます。REGISTER の 200 OK が UE に戻るのは Via によるもので、Path や Service-Route によるものではありません。
- **Record-Route** は、ダイアログを作る要求に、ノードが「このダイアログの中の要求も自分を通して」と書くものです。ダイアログの中の要求（ACK、BYE など）の経路になり、呼ごとに決まります。S-CSCF が着信の INVITE に自分を Record-Route で入れるのも、この目的です。

| 経路 | 決まるとき | 使う要求 |
| --- | --- | --- |
| Via | 要求を転送するたび | その要求への応答 |
| Path | 登録 | 登録した UE あての新しい要求 |
| Service-Route | 登録 | UE が出す新しい要求 |
| Record-Route | ダイアログを作る要求 | そのダイアログの中の要求 |

## 試験で確かめていること

`internal/scscf/session_test.go` の `TestTerminatingCallFollowsThePath` は、登録した S-CSCF に着信の INVITE を送り、試験の相手役の P-CSCF に届いた INVITE の Request-URI が Contact、Route が Path であることを確かめます。相手役の P-CSCF は 486 を返すので、通話が最後までつながる例ではなく、確かめているのは経路です。同じファイルの `TestTerminatingCallAfterTheExpiryDoesNotGoToTheContact` は、期限の過ぎた登録には、片付けの前でも INVITE を送らず 480 を返すことを確かめます。`internal/pcscf/session_test.go` の `TestOriginatingCallGoesThroughTheRelay` は、UE が P-CSCF だけを Route に入れた INVITE を送ると、S-CSCF に届く INVITE の Route が Service-Route に入れ直されていることを確かめます。`internal/pcscf/brackets_test.go` の `TestARequestWhoseNextHopDoesNotReadGets400` と `TestARequestURIOfAnotherSchemeGets416AtThePCSCF` は、網から UE へ向かう MESSAGE の Request-URI が読めなければ 400、SIP、SIPS、tel のどれでもないスキームなら 416 を P-CSCF が返し、UE へ何も送らないことを確かめます。表の値は、これらの試験と `deploy/compose` の設定の値です。

実際の INVITE で Route を見たいときは、手順書の [音声通話の流れを追う](../../guide/ja/call.md) の「1. UE 1 が INVITE を送る」と「6. 着信側の S-CSCF が Path に沿って INVITE を送る」に、見るヘッダが書いてあります。

登録の次の章では、保存した登録を、網の中で遅れて届いた古い要求からどう守るかを見ます。[遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md)
