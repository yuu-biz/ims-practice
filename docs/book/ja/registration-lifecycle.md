# 登録の更新、解除、購読、網からの取り消し

最初の登録で UE に返った 200 OK には、登録をいつまで使えるかが示されています。使い続ける UE は期限が来る前に再登録します。では、登録が消えたときは誰に分かるのでしょうか。

UE が解除したときも、更新が間に合わず期限が切れたときも、S-CSCF は購読者に NOTIFY を送り、HSS に SAR で知らせます。HSS 自身が登録を取り消した場合も購読者には NOTIFY が届きますが、この場合は HSS へ改めて SAR を送る必要がありません。

購読しているのは P-CSCF、UE、アプリケーションサーバーの IP-SM-GW です。NOTIFY は、登録先がどうなったかを `event` の値で伝えます。購読者はその値で次の動きを決めます。P-CSCF は IP の対応付けを終わらせ、UE は登録し直すかどうかを決め、IP-SM-GW は SMS を受け持つことを HSS に書くか取り消します。

この章は、200 OK のあとに起きることを 4 つの問いに分けて追います。

1. [登録の変化を誰がどうやって知るのか](#登録の変化を誰がどうやって知るのか): 購読と NOTIFY
2. [アプリケーションサーバーはどうやって登録を知るのか](#アプリケーションサーバーはどうやって登録を知るのか): 第三者 REGISTER
3. [再登録で何が変わり、何が変わらないのか](#再登録で何が変わり何が変わらないのか): 更新、認証応答の誤り、Contact の無い REGISTER
4. [登録はどう終わるのか](#登録はどう終わるのか): UE の解除、期限切れ、網からの取り消し

どの節も、条件ごとに、どの関数が何を判断し、どの状態が変わり、どんな結果（応答、送る要求、保存する値）になるかを、仕様の条項とこの実装の関数で追います。最後に、条件と結果のまとめの表と、ラボが登録をどう見せるかを置きます。

## この章で扱う構成

前の章と同じく、`deploy/compose` の構成で、SIP Digest で登録するソフトフォン型の UE を例にします。ノードは UE、P-CSCF、I-CSCF、S-CSCF、HSS に、SMS のアプリケーションサーバーの IP-SM-GW が加わります。この構成の S-CSCF は、登録の期限の上限を 3600 秒にしています。この章は、入門の [初回登録](first-registration.md) と、この構成の登録を追った [登録で決まる 3 つのこと](registration.md) を前提にします。

この章が引く仕様の版は、TS 24.229 V18.11.0、TS 29.228 V18.0.0、TS 29.229 V18.1.0 です。登録の状態の通知は、RFC 3680 の reg イベントパッケージと、RFC 6665 の SUBSCRIBE と NOTIFY の仕組みを使います。

## 登録の変化を誰がどうやって知るのか

UE が自分で解除しなかった登録の終わり、たとえば期限切れや網からの取り消しを、P-CSCF や UE はどうやって知るのでしょうか。答えは登録の状態の購読です。登録のあと、3 つのノードが S-CSCF に「この利用者の登録が変わったら知らせてほしい」と頼みます。`Event: reg` の SUBSCRIBE です。S-CSCF は購読を受け付けるとすぐに、登録の状態を NOTIFY で送り、そのあとも状態が変わるたびに NOTIFY を送ります。

### 3 つの購読者と SUBSCRIBE の経路

| 購読者 | 始めるとき | SUBSCRIBE の経路 | P-Asserted-Identity | Expires |
| --- | --- | --- | --- | --- |
| P-CSCF | プライベートユーザ識別子の最初の登録への 200 OK を UE に渡したあと（TS 24.229 5.2.3） | I-CSCF が LIR で S-CSCF を探して転送する | P-CSCF が Path に入れた URI `sip:term@pcscf...` | 3761 |
| UE | 最初の登録への 200 OK を受けたあと（TS 24.229 5.1.1.3） | P-CSCF と Service-Route。I-CSCF を通らない | P-CSCF が付ける利用者の識別子 | 600000 |
| IP-SM-GW | 第三者 REGISTER を受けたあと（TS 24.341 5.3.3.2） | I-CSCF が LIR で S-CSCF を探して転送する | IP-SM-GW の URI。iFC の ServerName と同じ | 3761 |

TS 24.229 5.2.3 は、P-CSCF の購読の Expires を、200 OK が示した登録の期間より長くするよう定めています。3761 秒は RFC 3680 4.4 が定める購読の既定期間で、登録の既定の 3600 秒より少し長くして、購読と登録の更新が重ならないようにした値です。この実装は、登録の期間に同じ差の 161 秒を足して、P-CSCF と IP-SM-GW の Expires にしています。

P-CSCF はホーム網の中にあるので、SUBSCRIBE をホーム網の入口の I-CSCF へ送ります。I-CSCF は、利用者がどの S-CSCF にいるかを LIR（Location-Info-Request、TS 29.228 6.1.4）で HSS に尋ね、その S-CSCF へ転送します。

![P-CSCF の SUBSCRIBE は I-CSCF を通って S-CSCF に届き、NOTIFY は I-CSCF を通らずに P-CSCF へ届く](figures/04-registration.pcscf-subscribe.notify.svg)

200 OK で購読のダイアログができると、そのあとの NOTIFY は、P-CSCF が SUBSCRIBE の Contact に書いたアドレスへ直接届きます。I-CSCF は経路に残らないので、NOTIFY を中継しません。P-CSCF はこの購読をプライベートユーザ識別子ごとに 1 回だけ作り、再登録では作り直しません。購読の更新は、ダイアログの中で S-CSCF へ直接送ります。購読が 1200 秒より長ければ期限の 600 秒前に、そうでなければ半分が過ぎたときに送ります（`ims.RefreshAfter`）。

UE の SUBSCRIBE は、UE が出すほかの要求と同じく、P-CSCF と Service-Route を Route に入れます。そのため I-CSCF を通らず、登録した S-CSCF に届きます。

![UE の SUBSCRIBE は P-CSCF から S-CSCF へ直接届き、NOTIFY は P-CSCF を通って UE に戻る](figures/04-registration.ue-subscribe.notify.svg)

P-CSCF は SUBSCRIBE に Record-Route を付け、NOTIFY にも自分の Record-Route を付けます（TS 24.229 5.2.6.4.5）。UE は購読の経路を NOTIFY から作るので（RFC 6665 4.4.1）、あとの購読の更新も P-CSCF を通ります。

### 購読を受け付ける条件

S-CSCF が誰の購読でも受け付けるわけではありません。届いた SUBSCRIBE は、次の順に確かめられます。

1. Accept があって `application/reginfo+xml` を含まなければ、NOTIFY で送れる形が無いので 406 で断ります（RFC 3680 4.5）。
2. Request-URI の識別子に登録が無ければ 480 で断ります。規制された識別子も、登録先を持たないので 480 です。
3. 購読者が認められなければ 403 で断ります（TS 24.229 5.4.2.1.1 の手順 1）。

購読者は P-Asserted-Identity で示され、3 の判断は次の関数がします。

[internal/scscf/regevent.go](../../../internal/scscf/regevent.go)

```go
func authorizedSubscriber(req *sip.Message, reg Registration) (string, bool) {
	asserted, err := sip.ParseNameAddr(req.Get("P-Asserted-Identity"))
	if err != nil {
		return "", false
	}
	for _, own := range reg.NonBarredIdentities() {
		if ims.SamePublicIdentity(own, asserted.URI) {
			return asserted.URI, true
		}
	}
	for _, p := range reg.Path {
		if path, err := sip.ParseNameAddr(p); err == nil && sameURI(path.URI, asserted.URI) {
			return asserted.URI, true
		}
	}
	for _, c := range reg.InitialFilterCriteria {
		if sameURI(c.ApplicationServer.ServerName, asserted.URI) {
			return asserted.URI, true
		}
	}
	return "", false
}
```

入力は、届いた SUBSCRIBE `req` と、その利用者の登録 `reg` です。受け付けるのは 3 つの場合です。P-Asserted-Identity が利用者自身の規制されていない識別子のとき（UE の購読）、登録の Path にある P-CSCF の URI のとき（P-CSCF の購読）、利用者の iFC が指すアプリケーションサーバーのとき（IP-SM-GW の購読）です。どれにも当たらなければ、S-CSCF は 403 で断ります。

別の P-CSCF の URI では受け付けないことに意味があります。登録の Path にあるのは、UE がその登録に使った P-CSCF だけだからです。

### NOTIFY が伝えること

NOTIFY のボディは `application/reginfo+xml` の文書です。一緒に登録された識別子ごとに `registration` があり、その中に登録先ごとの `contact` があります。S-CSCF は毎回、状態のすべてを送ります（TS 24.229 5.4.2.1.2）。次は、UE 1 が最初の登録のあとに受け取る NOTIFY のボディです。UE 1 は SIP URI と tel URI を一緒に登録したので、`registration` が 2 つあります。UE が送受信するメッセージと試験が照らし合わせている記録から引き、実行ごとに変わる値を `…` で省きました。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```xml
<reginfo xmlns="urn:ietf:params:xml:ns:reginfo" version="0" state="full">
  <registration aor="sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org" id="reg1" state="active">
    <contact id="…" state="active" event="registered" expires="3600" callid="…" cseq="2">
      <uri>sip:4218b61b-4e20-8e1c-872d-5b39fca1e64f@172.28.0.100:5060</uri>
      <unknown-param name="+g.3gpp.smsip"></unknown-param>
    </contact>
  </registration>
  <registration aor="tel:+12025550101" id="reg2" state="active">
    <contact id="…" state="active" event="registered" expires="3600" callid="…" cseq="2">
      <uri>sip:4218b61b-4e20-8e1c-872d-5b39fca1e64f@172.28.0.100:5060</uri>
      <unknown-param name="+g.3gpp.smsip"></unknown-param>
    </contact>
  </registration>
</reginfo>
```

購読者が読むのは、`registration` と `contact` の `state`（`active` か `terminated`）と、`contact` の `event` です。`event` は、その登録先を今の状態にしたできごとです。

| event | 起きたこと | 登録先の state | 購読者の次の動き |
| --- | --- | --- | --- |
| `registered` | 新しい登録先ができた | `active` | 登録を使い始める |
| `refreshed` | 同じ Contact の再登録 | `active` | 何も変えない |
| `unregistered` | UE が解除した。別の Contact に置き換わった古い登録先もこれになる | `terminated` | P-CSCF は IP の対応付けを終える |
| `expired` | 再登録されないまま期限が切れた | `terminated` | P-CSCF は IP の対応付けを終える。UE は登録が無くなったと知る |
| `rejected` | 網が取り消した。登録し直しても無駄 | `terminated` | UE は登録し直さず、ダイアログを解放する |
| `deactivated` | 網が取り消した。登録し直してほしい | `terminated` | UE は最初の登録をやり直す |

`registered` と `refreshed` を分けるのは、S-CSCF が登録を受け付ける `accept` の次の数行です。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// TS 24.229 5.4.2.1.2: a new binding gets a new contact id and the
	// event registered, and replaces the binding of an older contact; a
	// binding that stays is refreshed.
	var replaced *Registration
	if registered && sameURI(old.Contact, reg.Contact) {
		reg.ContactID, reg.ContactEvent = old.ContactID, reginfo.Refreshed
	} else {
		reg.ContactID, reg.ContactEvent = sip.NewTag(), reginfo.Registered
		if registered {
			replaced = &old
		}
	}
```

すでに登録があり、届いた Contact が保存した Contact と同じなら、同じ登録先の更新なので `refreshed` です。登録先の ID も前のものを引き継ぎます。それ以外は新しい登録先なので、新しい ID を作って `registered` にします。前の登録先が別の Contact だったときは、それを `replaced` に残し、次の NOTIFY に `terminated` の `unregistered` としてもう 1 度載せます。

### 最後の NOTIFY

登録が終わると、S-CSCF は購読ごとに最後の NOTIFY を送ります。

[internal/scscf/regevent.go](../../../internal/scscf/regevent.go)

```go
func (s *SCSCF) endRegistration(ctx context.Context, reg Registration, event reginfo.Event, log *slog.Logger) {
	doc := regInfo(reg, reginfo.Terminated, event, time.Now())
	subs, err := s.store.SubscriptionsOf(ctx, reg.PrivateIdentity)
	if err != nil {
		log.Warn("reg event NOTIFYs not sent: the store failed; the subscriptions end when they expire", "error", err.Error())
		return
	}
	for _, sub := range subs {
		sub.Terminate(sip.ReasonNoResource)
		s.notify(ctx, sub, doc, log)
	}
}
```

入力は、終わった登録 `reg` と、終わらせたできごと `event` です。`regInfo` は、識別子と登録先をすべて `terminated` にし、`contact` の `event` に終わった理由を入れた文書を作ります。続けて、利用者の購読をすべて読み、それぞれを理由 `noresource` で終わらせてから NOTIFY を送ります。Subscription-State は `terminated;reason=noresource` になり、購読のダイアログもここで終わります。購読者は、次に最初の登録をしたあとで購読し直します。

P-CSCF は、この NOTIFY で UE の IP の対応付けを終えるかどうかを、次の関数で決めます（TS 24.229 5.2.5.2）。

[internal/pcscf/regevent.go](../../../internal/pcscf/regevent.go)

```go
func removedByTheNetwork(r reginfo.Registration, c reginfo.Contact) bool {
	if r.State == reginfo.Terminated {
		return true
	}
	if c.State != reginfo.Terminated {
		return false
	}
	switch c.Event {
	case reginfo.Unregistered, reginfo.Rejected, reginfo.Deactivated:
		return true
	}
	return false
}
```

識別子の `registration` が `terminated` なら、終わりです。そうでなくても、`contact` が `terminated` で、その理由が `unregistered`、`rejected`、`deactivated` のどれかなら、その登録先は網の側で消えています。どちらの場合も、P-CSCF はその Contact の IP の対応付けを終え、UE から届く要求を受け付けなくなります。ただし、最後の NOTIFY がまだ UE に届くように、終えた対応付けをしばらく残し、そのあいだは UE 宛ての要求を通します。

## アプリケーションサーバーはどうやって登録を知るのか

SMS を受け持つ IP-SM-GW は、UE の REGISTER の経路にいません。それでも、利用者が IP で SMS を受けられるようになったことを知り、HSS に書かなければなりません。そのために S-CSCF が IP-SM-GW に自分で REGISTER を送ります。

### S-CSCF が第三者 REGISTER を送る条件

S-CSCF は、SAA で受け取ったプロファイルの iFC と UE の REGISTER を照らし合わせ、一致した iFC のアプリケーションサーバーごとに、自分で REGISTER を送ります。これを第三者 REGISTER と呼びます（TS 24.229 5.4.1.7）。この構成のプロファイルでは、1 つ目の iFC がすべての REGISTER に一致し、IP-SM-GW を指しています。

[internal/scscf/thirdparty.go](../../../internal/scscf/thirdparty.go)

```go
func (s *SCSCF) notifyApplicationServers(req *sip.Message, reg Registration, expires time.Duration, log *slog.Logger) {
	for _, c := range ifc.Ordered(reg.InitialFilterCriteria) {
		// TS 23.218 5.2.1 NOTE 2: a REGISTER is part of the originating
		// case.
		if !c.Matches(req, ifc.OriginatingRegistered) {
			continue
		}
		m := s.thirdPartyRegister(req, reg, c.ApplicationServer, expires)
		go s.sendThirdPartyRegister(m, reg, c.ApplicationServer, expires, log)
	}
}
```

入力は、UE の REGISTER `req`、受け付けた登録 `reg`、UE に返した期限 `expires` です。`ifc.Ordered` は iFC を優先度の順に並べ、`Matches` は REGISTER をその条件に照らします。REGISTER は発信側の要求として照らします。一致した iFC ごとに `thirdPartyRegister` が REGISTER を組み立て、別の goroutine で送ります。UE には 200 OK をもう返していて、UE はこの応答を待ちません。

S-CSCF がこの関数を呼ぶのは、登録を受け付けたとき、UE が解除したとき（Expires 0）、網が登録を取り消したときです。期限切れでは呼びません。TS 24.229 5.4.1.7 が第三者 REGISTER を送る場面に期限切れは入っておらず、アプリケーションサーバーは第三者 REGISTER の Expires で期限を知っているからです（TS 23.218 6.3）。

![S-CSCF が IP-SM-GW に第三者 REGISTER を送る。From と Contact は S-CSCF、To は利用者、ボディに利用者の電話番号（MSISDN）が入る](figures/04-registration.third-party.register.svg)

第三者 REGISTER の Request-URI は iFC の ServerName、From と Contact は S-CSCF、To は利用者の既定の識別子、Expires は UE に返したのと同じ 3600 です。ボディは `application/3gpp-ims+xml` で、iFC の ServiceInfo の MSISDN `12025550101` が入ります（TS 24.229 5.4.1.7A）。

IP-SM-GW が応答しないときは、iFC の DefaultHandling に従います。この構成では SESSION_CONTINUED なので、登録はそのまま残ります。SESSION_TERMINATED の iFC なら、S-CSCF は利用者の登録を解除し、UE に `rejected` の NOTIFY を送ります（TS 24.229 5.4.1.5）。

### IP-SM-GW が HSS に書く条件

IP-SM-GW は 200 OK を返し、[3 つの購読者と SUBSCRIBE の経路](#3-つの購読者と-subscribe-の経路) の表のとおり登録の状態を購読します。購読を続ける NOTIFY を受けるたびに、利用者が IP で SMS を受けられるかを次の関数で調べます。

[internal/ipsmgw/regevent.go](../../../internal/ipsmgw/regevent.go)

```go
func takesShortMessages(doc reginfo.Document, publicID string) bool {
	for _, r := range doc.Registrations {
		if r.State != reginfo.Active || !ims.SamePublicIdentity(r.AOR, publicID) {
			continue
		}
		for _, c := range r.Contacts {
			if c.State != reginfo.Active {
				continue
			}
			for _, p := range c.UnknownParams {
				if strings.EqualFold(p.Name, featureSMSOverIP) {
					return true
				}
			}
		}
	}
	return false
}
```

入力は NOTIFY の reginfo の文書 `doc` と、第三者 REGISTER の To の識別子 `publicID` です。その識別子の `registration` が `active` で、その中に `active` の `contact` があり、Contact のパラメータに `+g.3gpp.smsip` があれば、`true` です。この機能タグは、UE が SMS over IP を受けられることを示します（TS 24.341 5.3.2.2）。S-CSCF は、RFC 3261 で決まっていない Contact のパラメータを `unknown-param` として載せるので、関数はそこを探します。

![IP-SM-GW が PUR で、この利用者の SMS を受け持つことを HSS に書き、HSS が PUA を返す](figures/04-registration.third-party.pur.svg)

受けられるなら、IP-SM-GW は Sh の UDR で利用者の IMSI を読み、PUR（Profile-Update-Request、Sh のコマンド 307、TS 29.328 6.1.2）を HSS に送ります。Data-Reference は SMSRegistrationInfo（24）で、Sh-User-Data の `<IP-SM-GW-Number>` に IP-SM-GW の番号 `12025550199` が入ります。HSS は DIAMETER_SUCCESS（2001）の PUA を返します。これで、ほかの網から届く SMS の宛先として、HSS がこの IP-SM-GW を応答するようになります。UE が `+g.3gpp.smsip` を付けずに登録したときは、PUR を送りません。IP-SM-GW が PUR を送るのは、この関数の結果が前の NOTIFY から変わったときだけです。同じ状態の NOTIFY がもう 1 度届いても送らず、結果が false に変われば `<IP-SM-GW-Number>` を空にした PUR を送ります。最後の NOTIFY を受けたときも、`<IP-SM-GW-Number>` を空にした PUR で HSS から自分の登録を消します。SMS の配達そのものは [SMS の章](sms.md) で扱います。

## 再登録で何が変わり、何が変わらないのか

UE は、登録の期限が切れる前に再登録します。前の登録が 1200 秒より長ければ期限の 600 秒前、それ以下なら半分が過ぎたときです（TS 24.229 5.1.1.4.1）。この構成の 3600 秒の登録なら、3000 秒後です。再登録で変わるのは期限です。Contact が同じなら登録先はそのままで、購読も作り直しません。

### 認証応答が正しい再登録

再登録では、次のことが起きます。

- SIP Digest の再登録は、最初の登録と同じく 401 でチャレンジし直されます。S-CSCF は、登録を受け付けたときにチャレンジを消しているからです。IMS-AKA の UE が保護された経路で送る再登録は、チャレンジし直されずに 200 OK を受けます（[初回登録](first-registration.md)）。
- 応答が正しければ、S-CSCF は RE_REGISTRATION の SAR を送り、期限を延ばします。NOTIFY の `contact` は `refreshed` になります。Contact が前と違えば新しい登録先として `registered` になり、前の登録先は同じ NOTIFY に `unregistered` で載ります（[NOTIFY が伝えること](#notify-が伝えること)）。
- P-CSCF は購読を作り直しません。購読の更新は、登録とは別の時刻で行います。
- S-CSCF は IP-SM-GW にも第三者 REGISTER をもう 1 度送ります。IP-SM-GW はそれを受けて購読を更新します。状態が変わらないので、HSS には何も送りません。

再登録の REGISTER が網の中で順序を入れ替えて届いたときの扱いは、[遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md) にあります。

### 認証応答が誤っているとき

![最初の登録で認証応答が一致しないと、S-CSCF は 403 を返し、AUTHENTICATION_FAILURE の SAR を送り、HSS は記録した S-CSCF を消す](figures/04-registration.failures.forbidden.svg)

パスワードが誤っていると、2 回目の REGISTER までは正常な登録と同じに進み、S-CSCF の認証応答の検証で分かれます。S-CSCF は 403 を返し、AUTHENTICATION_FAILURE（9）の SAR を送ります（TS 24.229 5.4.1.2.3B）。最初の登録なら、HSS は記録していた担当の S-CSCF を消し（TS 29.228 6.1.2.1）、次の試行はまた DIAMETER_FIRST_REGISTRATION から始まります。401 と 403 の違いは [REGISTER が 2 回送られる理由](registration-two-registers.md) で見ました。

最初の登録の失敗では、まだ登録も購読も無いので、NOTIFY は出ません。再登録で認証応答を誤ったときは、S-CSCF は 403 を返しますが、登録はそのまま残ります。その登録は、UE が正しく再登録しなければ、期限で終わります。

### Contact の無い REGISTER

Contact の無い REGISTER は、登録を変えません。S-CSCF が利用者について何を持っているかを尋ねる要求です（RFC 3261 10.2.3、TS 24.229 5.1.1.4.1）。S-CSCF は、ほかの REGISTER と同じく 401 でチャレンジし、認証応答を確かめます。そのあと `accept` の最初で分かれます。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	if req.Get("Contact") == "" {
		s.answerQuery(st, old, registered, c, ch, log)
		return
	}
```

`answerQuery` は、保存した Contact と、その期限の残りを Contact の `expires` に入れた 200 OK を返します（RFC 3261 10.3 の手順 8）。登録が無い利用者には、Contact の無い 200 OK を返し、登録先を作りません。どちらの場合も、登録先の Contact も期限も変えず、NOTIFY も第三者 REGISTER も送りません。購読者に知らせる変化が無いからです。

この要求の Expires ヘッダは期間ではないので、S-CSCF は読みません。I-CSCF もこのヘッダを読まず、何が入っていても `REGISTRATION` の UAR で HSS に問い合わせます。P-CSCF も、この 200 OK を UE に渡し、IP の対応付けはそのままにします。

HSS への SAR も送りませんが、これはこの実装の選択です。TS 24.229 5.4.1.2.2 と 5.4.1.2.2A の手順 5 は、S-CSCF がチャレンジへの認証応答を確かめたあとに SAR を送るとし、Contact の無い REGISTER を除いていません。RFC 3261 10.3 の手順 6 が飛ばすのは、登録先の更新だけです。書かれたとおりに当てると、登録が無い利用者では SAR が `REGISTRATION` になり、S-CSCF が登録先を持たない利用者を、HSS が Registered として持つことになります。手順書は送らない SAR を[このプロジェクトで簡略化していること](../../guide/ja/registration.md#このプロジェクトで簡略化していること)に挙げています。SAR を送らないので、登録が無い利用者では、チャレンジの MAR が残したものを HSS が持ち続けます。S-CSCF の名前と、認証中の印です（TS 29.228 6.3.1）。この印を消すのは SAR だけです（TS 29.228 6.1.2.1）。そのため、あとで `*` と Expires 0 の REGISTER を送ったときの応答が、取得の前とあとで変わります。取得の前なら、HSS に担当の S-CSCF が無いので UAA が失敗し、I-CSCF が 403 を返します（TS 24.229 5.3.1.3）。取得のあとは、I-CSCF の UAA に記録した名前が入り（TS 29.228 6.1.1.1）、REGISTER は S-CSCF に届きます。S-CSCF には消す Contact が無いので、481 で応答します（TS 24.229 5.4.1.4.1）。TS 24.229 5.1.1.4.1 は、UE が最初の登録を終えたあとはいつでも登録先を取得できるとしていて、登録していない利用者の取得は扱っていません。この実装もその場合のための扱いを追加していません。

## 登録はどう終わるのか

登録を終わらせるのは、UE、S-CSCF、HSS のどれかです。UE は Expires 0 の REGISTER で解除し、S-CSCF は更新されない登録を期限で終わらせ、HSS は RTR で取り消します。どれで終わったかによって、401 が返るか、Cx で何を送るか、NOTIFY の `event`、UE の次の動きが変わります。

### UE が登録を解除する

UE は、Contact に `expires=0` を付けた REGISTER で登録を解除します（TS 24.229 5.1.1.6.1）。最初の登録と違い、401 は返りません。REGISTER は 1 回で済みます。

![解除の REGISTER は 401 を受けずに S-CSCF に届き、USER_DEREGISTRATION の SAR のあとで 200 OK が返り、最後の NOTIFY が P-CSCF を通って UE に届く](figures/04-registration.deregister.notify.svg)

401 が返らない理由は、P-CSCF が付ける 1 つのパラメータにあります。P-CSCF は REGISTER を転送する前に、その UE との IP の対応付けがあるかを調べ、Authorization の `integrity-protected` を書き直します（TS 24.229 5.2.2.3）。

[internal/pcscf/pcscf.go](../../../internal/pcscf/pcscf.go)

```go
	switch {
	case protected || asksSecAgree(req):
		var refusal *sip.Message
		if agreement, refusal = p.receiveSecAgree(st, out, privateID, creds, protected, log); refusal != nil {
			respond(refusal)
			return
		}
		integrity = agreement.integrity
	case associated:
		integrity = sip.IPAssociationYes
	case creds != nil && creds.Response != "":
		integrity = sip.IPAssociationPending
	}
```

IMS-AKA の保護が無い SIP Digest の UE では、最初の `case` には当たりません。この UE はすでに登録していて、P-CSCF は 200 OK のときに IP の対応付けを作っているので、`associated` が真になり、`ip-assoc-yes` が付きます。認証応答だけがあって対応付けがまだ無ければ、最初の登録の 2 回目と同じ `ip-assoc-pending` です。UE が自分で書いた値は使いません。

I-CSCF は、Expires が 0 の REGISTER なので、UAR の User-Authorization-Type を変えます。

[internal/icscf/icscf.go](../../../internal/icscf/icscf.go)

```go
	uat := cx.Registration
	if req.Get("Contact") != "" {
		seconds, _, err := sip.RequestedExpires(req)
		if err != nil {
			st.Respond(sip.NewResponse(req, 400, sip.NewTag()))
			return
		}
		// TS 29.228 6.1.1: DE_REGISTRATION when the REGISTER asks for an
		// interval of zero.
		if seconds == 0 {
			uat = cx.DeRegistration
		}
	}
```

TS 29.228 6.1.1 が UAR の種類を決めているのは、期間が 0 のときと 0 でないときだけです。読めない Expires や、Expires 0 を伴わない `*` のように、期間が読めない REGISTER の UAR の種類は決めていません。そのうち `*` と 0 以外の期間を一緒に書いた REGISTER は、レジストラが 400 で断ると RFC 3261 10.3 の手順 6 が定めています（`MUST`）。この実装は、期間が読めない REGISTER に、I-CSCF が HSS に問い合わせる前に 400 を返します。HSS に問い合わせずに I-CSCF で断るのは、この実装の選択です。I-CSCF は REGISTER が書いていない期間を HSS に伝えず、その REGISTER は利用者が登録していてもいなくても同じ応答を受けます。読めない Contact の `expires` パラメータは別の場合です。RFC 3261 10.2 は 3600 として扱うよう勧めている（`SHOULD`）ので、その REGISTER は 1 時間の登録として進みます。このときも Expires ヘッダよりパラメータが優先されるので（RFC 3261 10.3 の手順 7）、`Expires: 0` と一緒に `;expires="0"` を付けた Contact は、登録の解除ではなく 1 時間の登録になります。`expires` パラメータの値は数字だけを並べる形と決まっていて（RFC 3261 25.1 の `c-p-expires` と `delta-seconds`）、引用符で囲んだ `"0"` はその形に合わず、読めない値になるからです。

スキームのある Contact は、SIP URI として読めなくても期間は読めるので、I-CSCF を通ります。角括弧の中が IPv6 アドレスでないホストや、65535 を超えるポートを書いた Contact がそうです。2 つ目以降の Contact は I-CSCF が期間を読むときに使わないので、スキームが無くても I-CSCF を通ります。S-CSCF の `register` は、REGISTER の Contact が 1 つでも読めなければ、MAR も SAR も送らずに 400 を返します（RFC 3261 21.4.1）。`*` をほかの Contact と並べた REGISTER も同じです（RFC 3261 10.3 の手順 6）。S-CSCF が登録先にするのは最初の Contact だけですが、REGISTER は全体を処理するか、まったく処理しないかのどちらかと決まっているので（RFC 3261 10.3）、どこにあっても断ります。最初の登録、再登録、解除のどれでも 400 になり、登録していた利用者の登録先はそのまま残ります。ただし、HSS が担当の S-CSCF を持たない利用者の期間 0 の解除は S-CSCF に届かず、I-CSCF の DE_REGISTRATION の UAR が失敗して 403 になります。

Expires が 0 の解除は、DE_REGISTRATION（1）の UAR になります（TS 29.228 6.1.1）。HSS は担当の S-CSCF の名前を返し、I-CSCF はそこへ REGISTER を送ります。S-CSCF の `register` では、Expires が 0 の要求を、認証を求める前に次の分岐で扱います。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	if expires == 0 {
		// TS 24.229 5.4.1.4.1: nothing to deregister gets 481 before any
		// authentication, and an existing IP association needs no new
		// authentication.
		if !registered {
			s.respond(st, 481, nil)
			return
		}
		// With IMS AKA, a protected REGISTER needs no new authentication
		// either (5.4.1.2.2 step 2).
		if integrity == sip.IPAssociationYes || integrity == sip.IntegrityProtectedYes {
			s.deregister(st, privateID, wildcard, log)
			return
		}
	}
```

登録が無い利用者の解除には、認証の前に 481 を返します。期限の過ぎた登録も、S-CSCF がその期限をまだ処理していなくても、ここでは無いものとして数えます。登録があり、`integrity-protected` が `ip-assoc-yes` なら、チャレンジし直さずに `deregister` へ進みます（TS 24.229 5.4.1.4.1）。IP の対応付けは、この UE が P-CSCF を通って正しく登録したことを示しているからです。IMS-AKA の UE が保護された経路で送る解除（`integrity-protected` が `yes`）も、同じくチャレンジし直さずに進みます（TS 24.229 5.4.1.2.2 の手順 2）。どちらの印も無い解除の要求は、この分岐を抜け、普通の REGISTER と同じく 401 でチャレンジし直されます。待っているチャレンジへの正しい認証応答なら、その確認のあとで `deregister` へ進みます。

`deregister` は、Contact が `*` でなければ、保存した登録先と同じかを確かめ、違えば 481 を返します。`*` の解除は、どの登録先とも比べません。続けて順序が古くないかを確かめ（[遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md)）、HSS に Server-Assignment-Type が USER_DEREGISTRATION（5）の SAR を送ります。SAA が成功を返したあとの処理が次の数行です。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	if err := s.store.DeleteRegistration(ctx, privateID); err != nil {
		s.storeFailed(st, err, log)
		return
	}
	log.Info("deregistered")
	s.respond(st, 200, func(r *sip.Message) {
		r.Add("Contact", fmt.Sprintf("<%s>;expires=0", reg.Contact))
	})
	s.endRegistration(ctx, reg, reginfo.Unregistered, log)
	s.notifyApplicationServers(st.Request, reg, 0, log)
}
```

S-CSCF は登録を保存先から消し、`expires=0` の Contact を付けた 200 OK を返します。HSS が SAR に応答してから 200 OK を返すのは、TS 23.228 5.3.1 の手順の順です。続けて、`endRegistration` が `unregistered` の最後の NOTIFY を購読者に送り、`notifyApplicationServers` が Expires 0 の第三者 REGISTER を IP-SM-GW に送ります。IP-SM-GW は 200 OK を返し、最後の NOTIFY を受けると、`<IP-SM-GW-Number>` を空にした PUR で HSS から自分の登録を消します。

SAA の結果で、S-CSCF の動きは 3 つに分かれます。

- **成功**: 上の数行のとおり、登録を消して 200 OK を返します。
- **DIAMETER_ERROR_IDENTITY_ALREADY_REGISTERED**: HSS が利用者を別の S-CSCF で登録していて、そちらに残すという応答です（TS 29.228 8.1.2）。この S-CSCF の登録は自分で終わらせるものなので、成功のときと同じく登録を消し、200 OK を返します。
- **SAA が返らない、または HSS が SAR を断った**: S-CSCF は登録を残したまま 500 を返し、NOTIFY も第三者 REGISTER も送りません。SAR が HSS に届かなかったのか、SAA だけが失われたのかが分からないからです。UE がもう一度解除を送れば、SAR も送り直されます。

### 更新されない登録が期限で終わる

UE が期限までに再登録しないと、登録の期限が切れます。S-CSCF は、期限の来た登録を 1 秒ごとに探し、見つけた登録ごとに次の処理をします。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// Under the lock, the registration may have ended or been refreshed
	// since its expiry came up.
	if !ok || time.Now().Before(reg.Expires) {
		return nil
	}
	log.Info("registration expired")
	s.endRegistration(ctx, reg, reginfo.Expired, log)
	if !s.tellTimeoutDeregistration(ctx, reg) {
		if !lastAttempt(ctx, reg) {
			return errors.New("the HSS did not answer the SAR of TIMEOUT_DEREGISTRATION")
		}
		log.Warn("the HSS was never told of the expiry: the SAR of TIMEOUT_DEREGISTRATION is not sent again, and the HSS may keep the user registered here",
			"keep_until", reg.KeepUntil)
	}
	return s.store.DeleteRegistration(ctx, privateID)
```

この処理は、利用者のロックを取ったあとで登録を読み直します。期限が来たと分かったあとで、ほかの台が再登録か、期限が切れたあとの新しい登録を受け付けているかもしれないからです。期限がまだ先なら、何もしません。期限が過ぎていれば、`expired` の最後の NOTIFY を送り、HSS に TIMEOUT_DEREGISTRATION（4）の SAR を送り（TS 24.229 5.4.2.1.2、TS 29.228 6.1.2）、HSS が応答してから登録を保存先から消します。第三者 REGISTER は送りません（[S-CSCF が第三者 REGISTER を送る条件](#s-cscf-が第三者-register-を送る条件)）。

登録を探すのが 1 秒ごとなので、この 2 つのメッセージは期限そのものより 1 秒ほど遅れることがあります。そのあいだに届く要求は、次のように扱います。

- **利用者宛ての要求**: S-CSCF は期限の過ぎた登録先へは送りません。
- **REGISTER**: 登録先は見つかりません。S-CSCF はその REGISTER を最初の登録として扱うので、SAR には RE_REGISTRATION ではなく `REGISTRATION` が入り、新しい登録を知らせる NOTIFY の contact の id も新しくなります。そうして登録し直したあとで期限を処理すると、読み直した登録の期限は先にあるので、期限切れの NOTIFY も SAR も送られません。
- **IMS-AKA の保護された REGISTER**: 登録があるあいだは新しいチャレンジが要りませんが、ここでは 500 を受けます（TS 24.229 5.4.1.2.3A）。UE はそこで最初の登録をやり直します。
- **解除の REGISTER**: 登録が無いので 481 を受けます（[UE が登録を解除する](#ue-が登録を解除する)）。
- **登録状態の購読の更新**: 200 OK を返し、続く NOTIFY でその時点の状態を伝えます（RFC 6665 4.2.1.2）。期限はまだ処理されていませんが、contact はもう `terminated` で、`event` は再登録されなかった登録先の `expired` です（RFC 3680 4.7.1）。registration がすべて `terminated` なので、この NOTIFY は購読を `noresource` で終わらせます（TS 24.229 5.4.2.1.2）。あとから送る期限切れの NOTIFY は残っている購読にだけ届くので、どの購読者も期限切れの NOTIFY を 2 度は受けません。

購読そのものが更新されずに期限を迎えたときも、S-CSCF はその時点の状態で最後の NOTIFY を送ります（RFC 6665 4.2.1.4）。理由は `timeout` です。登録の期限がすでに過ぎていれば、contact は `terminated` の `expired` になります。

知らせることと消すことの順は、SAR に応答が来なかったときに効きます。そのとき S-CSCF には、SAR が HSS に届かなかったのか、SAA だけが失われたのかが分かりません。登録が終わったことを HSS に知らせるものも、ほかにありません。そのときは、`tellTimeoutDeregistration` が HSS は応答しなかったと返し、登録は保存先に残り、この処理は誤りを返します。S-CSCF は複数台で動き、どの台も 1 秒ごとに、期限の来たものを保存先から探します。同じ期限を 2 台が処理しないように、台は期限ごとに 15 秒の一時的な処理の権利（リース）を取ってから処理します（[複数台と障害で引き継ぐもの](design-shared-state.md#期限を別の台が処理する)）。誤りで終わった期限は、リースが切れる 15 秒ほどあとに、次にその期限のリースを取得した台がもう一度処理し、同じ SAR を送り直します。HSS は、この SAR を 1 回受け取っても 2 回受け取っても、利用者を Not Registered にします（TS 29.228 6.1.2.1）。残った登録は、`Expires` が過ぎているので、そのあいだも登録先ではありません。

送り直しは、次のどれかで止まります。

- **HSS が応答した**: 登録を保存先から消します。
- **利用者が登録し直した**: 新しい登録の SAR で HSS は利用者の状態を知っているので、期限をもう一度処理しても新しい登録は残り、TIMEOUT_DEREGISTRATION の SAR は送りません。
- **`KeepUntil` に達した**: 送り直しは、`Expires` から reg-await-auth の後の `KeepUntil` で終わります。保存先がその時刻に登録を削除するからです。その前の最後の試みが登録を消し、HSS に知らせられなかったことをログに出します。そのため、HSS に届かないときも、SAR の数には上限があります。

NOTIFY は多くて 1 回しか送りません。`endRegistration` は、購読ごとに最後の NOTIFY を送る前に、その購読を保存先から消します。期限をもう一度処理しても、知らせる購読は残っていません。その代わり、送れなかった NOTIFY や、購読を消してから NOTIFY を送るまでのあいだに止まった台の NOTIFY は送り直されず、その購読者は登録の終わりを NOTIFY では知りません。これはこの実装の簡略化です（TS 24.229 5.4.2.1.2）。`internal/scscf/scscf_test.go` の `TestTheSAROfATimeoutDeregistrationIsSentAgain` は、最初の SAR を、HSS へ届く前に失う場合と、HSS が受け取ったあとで失う場合を試します。どちらの場合も SAR は送り直され、購読者には `expired` の NOTIFY が 1 つだけ届き、HSS では利用者が Not Registered になり、登録は保存先から消えます。

NOTIFY を受けた P-CSCF は、解除のときと同じく UE の IP の対応付けを終えます。UE も、自分の購読への NOTIFY で、登録が無くなったことを知ります。

### 網が登録を取り消す

利用者の登録を終わらせるのは、UE だけではありません。運用者が HSS から加入を削除すると、HSS は利用者を登録している S-CSCF に RTR（Registration-Termination-Request、Cx のコマンド 304）を送ります（TS 29.228 6.1.3）。User-Name はプライベートユーザ識別子で、Deregistration-Reason の Reason-Code は PERMANENT_TERMINATION（0）です。

![HSS が RTR を送り、S-CSCF は登録を消して rejected の NOTIFY を P-CSCF と UE に送り、RTA を返す。IP-SM-GW への第三者 REGISTER は図に描いていない](figures/04-registration.failures.rejected.svg)

S-CSCF は、Reason-Code から、NOTIFY で UE に伝える `event` を決めます（TS 24.229 5.4.1.5）。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
var deregistrationEvents = map[cx.ReasonCode]reginfo.Event{
	// TS 29.228 6.1.3.1: no other S-CSCF can be assigned.
	cx.PermanentTermination: reginfo.Rejected,
	// TS 29.228 6.1.3.1: the user is asked to register again.
	cx.ServerChange: reginfo.Deactivated,
}
```

PERMANENT_TERMINATION は、ほかの S-CSCF も割り当てられないという意味です。登録し直しても無駄なので `rejected` にします。SERVER_CHANGE は、登録し直してほしいという意味なので `deactivated` にします。この表に無い Reason-Code の RTR には、DIAMETER_UNABLE_TO_COMPLY を返します。TS 29.228 6.1.3.1 には NEW_SERVER_ASSIGNED と REMOVE_S-CSCF もありますが、この実装はそれを扱わずに断ります。これは簡略化で、この構成の HSS が送るのは上の 2 つだけです。

S-CSCF は、利用者の待っている認証と登録を消し、最後の NOTIFY を送り、第三者 REGISTER で IP-SM-GW にも知らせます。そして DIAMETER_SUCCESS の RTA を返します。SAR は送りません。HSS がすでに登録を解除しているからです（TS 29.228 A.4.4.2）。S-CSCF が知らない利用者の RTR には、DIAMETER_ERROR_USER_UNKNOWN を返します（TS 29.229 6.2.2.1）。

TS 24.229 5.4.1.5 は、NOTIFY の前に S-CSCF がその Contact のセッションを解放することも求めています（5.4.5.1.2）。この S-CSCF は中継するダイアログの状態を持たないので、セッションを解放しません。これは簡略化で、通話を解放するのは NOTIFY を受けた UE です。

UE は `event` を見て、次の動きを決めます。`ue serve` では次の数行です。

[internal/ue/phone.go](../../../internal/ue/phone.go)

```go
		case state := <-r.lost:
			r.unregistered()
			p.ue.Unbind()
			// TS 24.229 5.1.1.7: with the event rejected the UE releases
			// the dialogs of the identities it lost and does not register
			// again. A call that rings is declined with 603 (Decline).
			if state.Event != reginfo.Deactivated {
				p.log.Info("deregistered by the network", "event", string(state.Event))
				if state.Event == reginfo.Rejected {
					p.releaseCalls()
				}
				continue
			}
			// TS 24.229 5.1.1.7: deactivated asks for a new initial
			// registration, after which the UE subscribes again.
			p.log.Info("registering again after a network-initiated deregistration")
			r.register(ctx)
```

`r.lost` は、登録を奪う NOTIFY を 1 つ届けます。`deactivated` でなければ、UE は登録し直しません。`rejected` なら、通話も解放します。成立している通話には BYE、自分がかけて呼び出し中の通話には CANCEL、自分が受けて呼び出し中の通話には 603 を送ります。`deactivated` なら、最初の登録をやり直し、そのあとで購読し直します（TS 24.229 5.1.1.7）。期限切れの `expired` でも、UE は自分から登録し直しません。

加入を削除された利用者が、もう一度 REGISTER を送ったとします。I-CSCF の UAR に HSS は DIAMETER_ERROR_USER_UNKNOWN を返し（TS 29.228 6.1.1.1）、I-CSCF はそれを 403 にして返します（TS 24.229 5.3.1.3）。

### 終わり方を比べる

| 終わり方 | 始めるノード | 401 | Cx | NOTIFY の event | 第三者 REGISTER | UE の次の動き |
| --- | --- | --- | --- | --- | --- | --- |
| UE が解除する | UE | 返らない（`ip-assoc-yes`） | DE_REGISTRATION の UAR、USER_DEREGISTRATION の SAR | `unregistered` | Expires 0 | 登録しない |
| 期限が切れる | S-CSCF | 無い | TIMEOUT_DEREGISTRATION の SAR | `expired` | 送らない | 自分からは登録し直さない |
| HSS が加入を削除する | HSS | 無い | RTR（PERMANENT_TERMINATION）と RTA。SAR は無い | `rejected` | Expires 0 | 登録し直さず、ダイアログを解放する |
| HSS が担当を変える | HSS | 無い | RTR（SERVER_CHANGE）と RTA | `deactivated` | Expires 0 | 最初の登録をやり直す |
| 第三者 REGISTER が失敗し、iFC が SESSION_TERMINATED | S-CSCF | 無い | ADMINISTRATIVE_DEREGISTRATION の SAR | `rejected` | Expires 0 | 登録し直さず、ダイアログを解放する |

この構成の iFC は SESSION_CONTINUED なので、最後の行の場合は起きません。この構成の HSS が SERVER_CHANGE の RTR を送るのは、登録中の利用者について、既定の識別子を運用者が変えたときです。識別子をすべて規制したときは、加入の削除と同じ PERMANENT_TERMINATION です。

## 条件と結果のまとめ

| 条件 | 判断するところ | 変わる状態 | 結果 | 根拠 |
| --- | --- | --- | --- | --- |
| reg イベントの SUBSCRIBE の Accept に `application/reginfo+xml` が無い | S-CSCF の `subscribe` | 無い | 406 | RFC 3680 4.5 |
| 購読する識別子に登録が無い、または規制されている | S-CSCF の `subscribe` | 無い | 480 | TS 24.229 5.4.2.1.1 |
| 購読者が利用者、Path の P-CSCF、iFC の AS のどれでもない | `authorizedSubscriber` | 無い | 403 | TS 24.229 5.4.2.1.1 の手順 1 |
| 購読を受け付けた | S-CSCF の `subscribe` | 購読を保存する | 200 OK と、状態のすべての NOTIFY | TS 24.229 5.4.2.1.2 |
| 登録が終わった | `endRegistration` | 購読を消す | `terminated;reason=noresource` の最後の NOTIFY | TS 24.229 5.4.2.1.2 |
| NOTIFY の registration か contact が網の側で終わった | `removedByTheNetwork` | P-CSCF の IP の対応付けを終える | UE からの要求を受け付けない。しばらく UE 宛ての要求は通す | TS 24.229 5.2.5.2 |
| REGISTER が iFC に一致する | `notifyApplicationServers` | 無い | AS への第三者 REGISTER | TS 24.229 5.4.1.7 |
| 第三者 REGISTER の失敗で、iFC が SESSION_TERMINATED | S-CSCF | 登録を消す | `rejected` の NOTIFY | TS 24.229 5.4.1.5 |
| NOTIFY の active の contact に `+g.3gpp.smsip` がある | `takesShortMessages` | HSS の SMSRegistrationInfo | PUR | TS 24.341 5.3.2.2、TS 29.328 6.1.2 |
| 同じ Contact の再登録 | `accept` | 期限を延ばす。contact の id は引き継ぐ | RE_REGISTRATION の SAR、`refreshed` の NOTIFY | TS 24.229 5.4.2.1.2 |
| 別の Contact の再登録 | `accept` | 新しい登録先に置き換える | 新しい id の `registered` と、古い登録先の `unregistered` | TS 24.229 5.4.2.1.2 |
| 認証応答が誤っている | S-CSCF の `register` | 最初の登録なら HSS が担当を消す。再登録なら登録は残る | 403、AUTHENTICATION_FAILURE の SAR | TS 24.229 5.4.1.2.3B、TS 29.228 6.1.2.1 |
| REGISTER に Contact が無い | I-CSCF の `register` から `accept`、`answerQuery` | 無い | Expires に何が入っていても `REGISTRATION` の UAR。保存した Contact と残りの期限の 200 OK。SAR、NOTIFY、第三者 REGISTER は無い | RFC 3261 10.2.3、10.3 |
| Contact のある REGISTER の期間が読めない。name-addr でない Contact、Expires 0 を伴わない `*`、`expires` パラメータが無く Expires が読めない | I-CSCF の `register` | 無い | 400。UAR は送らない | I-CSCF で断るのはこの実装の選択。TS 29.228 6.1.1 はこの場合の UAR の種類を決めていない。`*` と 0 以外の期間は RFC 3261 10.3 の手順 6 で 400（RFC 3261 21.4.1） |
| Contact のある REGISTER の Contact のどれかが読めない。sip か sips の URI として読めない、name-addr でない、`*` がほかの Contact と並ぶ | S-CSCF の `register` | 無い | 400。MAR と SAR は送らない | RFC 3261 10.3、10.3 の手順 6、21.4.1 |
| REGISTER の Contact の `expires` パラメータが読めない | `sip.RequestedExpires` | 3600 として登録先を作る | `REGISTRATION` の UAR と、`expires=3600` の 200 OK。S-CSCF の上限のほうが短ければその値 | RFC 3261 10.2（`SHOULD`） |
| 解除で、登録が無いか期限が過ぎた | S-CSCF の `register` | 無い | 481 | TS 24.229 5.4.1.4.1 |
| 解除で、`ip-assoc-yes` か、IMS-AKA の保護を示す `yes` がある | S-CSCF の `register` | 無い | チャレンジし直さずに `deregister` へ | TS 24.229 5.4.1.4.1、5.4.1.2.2 の手順 2 |
| 解除で、どちらの印も無く、待っているチャレンジへの認証応答でもない | S-CSCF の `register` | チャレンジを保存する | 401 | TS 24.229 5.4.1.4.1 |
| 解除の Contact が `*` でなく、登録先と違う | `deregister` | 無い | 481 | TS 24.229 5.4.1.4.1 |
| 解除の SAA が成功か、別の S-CSCF に登録済み | `deregister` | 登録を消す | `expires=0` の 200 OK、`unregistered` の NOTIFY、Expires 0 の第三者 REGISTER | TS 24.229 5.4.1.4.1、TS 29.228 8.1.2 |
| 解除の SAA が返らないか失敗 | `deregister` | 登録を残す | 500 | TS 29.228 6.1.2.1 |
| 期限が過ぎた | `registrationExpired` | HSS が応答したら登録を消す | `expired` の NOTIFY、TIMEOUT_DEREGISTRATION の SAR | TS 24.229 5.4.2.1.2、TS 29.228 6.1.2 |
| 期限の SAR に応答が無い | `registrationExpired`、`lastAttempt` | 登録を残す。`KeepUntil` より前の最後の試みで消す | 次にリースを取得したときに SAR を送り直す。NOTIFY は送り直さない | TS 29.228 6.1.2.1 |
| 期限の後、処理の前に REGISTER が来た | `registration` | 新しい登録を保存する | `REGISTRATION` の SAR、新しい id の contact | TS 24.229 5.4.1.2.2A |
| 期限の後、処理の前に保護された REGISTER が来た | `reregister` | 無い | 500 | TS 24.229 5.4.1.2.3A |
| RTR の Reason-Code が PERMANENT_TERMINATION か SERVER_CHANGE | `registrationTermination` | 認証の途中の記録と登録を消す | `rejected` か `deactivated` の NOTIFY、DIAMETER_SUCCESS の RTA。SAR は無い | TS 24.229 5.4.1.5、TS 29.228 6.1.3、A.4.4.2 |
| RTR の Reason-Code がそれ以外 | `registrationTermination` | 無い | DIAMETER_UNABLE_TO_COMPLY | この実装の簡略化（TS 29.228 6.1.3.1） |
| RTR の利用者を S-CSCF が知らない | `registrationTermination` | 無い | DIAMETER_ERROR_USER_UNKNOWN | TS 29.229 6.2.2.1 |
| UE が受けた event が `rejected` | `ue serve` | 登録が無くなる | 通話を解放し、登録し直さない | TS 24.229 5.1.1.7 |
| UE が受けた event が `deactivated` | `ue serve` | 登録が無くなる | 最初の登録をやり直し、購読し直す | TS 24.229 5.1.1.7 |

## ラボが見せる登録

ラボの **Registrations** パネルは、登録したパブリックユーザ識別子ごとに 1 行を出し、Contact、期限、S-CSCF を並べます。識別子を選ぶと、最後の REGISTER のシーケンス図を描きます。ラボはノードに状態を問い合わせません。各ノードが送受信したメッセージのコピー（HEP）だけから、この表を組み立てます。

- REGISTER への 200 OK からは、P-Associated-URI のそれぞれの識別子に行を作ります。S-CSCF は Service-Route から読みます。
- reg イベントの NOTIFY からは、識別子ごとの状態と期限を更新します。NOTIFY だけで知った識別子には REGISTER の Call-ID が無いので、シーケンス図を描けません。
- 第三者 REGISTER は、利用者の登録として数えません。次の関数で見分けます。

[internal/lab/registrations.go](../../../internal/lab/registrations.go)

```go
func isThirdPartyRegister(m *sip.Message) bool {
	from, to := m.Get("From"), m.Get("To")
	return from != "" && to != "" && addressURI(from) != addressURI(to)
}
```

UE は自分を登録するので、REGISTER の From と To は同じ識別子です。第三者 REGISTER では From が S-CSCF、To が利用者になります（TS 24.229 5.4.1.7）。From と To が違う REGISTER とその 200 OK は、行を増やすことも変えることもしません。そのメッセージは、自分の Call-ID でキャプチャに残ります。

シーケンス図には SIP と Cx が並び、DNS は出ません。Cx のメッセージには、どの SIP の要求のために送ったかを示すものが無いので、ラボは推定で結び付けます。同じノードが 2 秒以内に最後に受けた、同じ利用者の REGISTER に属するとみなします。HSS が始める RTR は、どの SIP の要求にも続かないので、図に描きません。

| ツール | 向いていること |
| --- | --- |
| Wireshark | すべてのパケット。DNS、TCP、AVP の中身まで |
| ラボ | 1 つの登録を、すぐにシーケンス図で見る。Cx との結び付きは推定 |

## 試験で確かめていること

この章の説明は、次の試験に照らして確かめたものです。どれも、このリポジトリの Go の試験として通ることを確かめています。

- `internal/scscf/regevent_test.go` の `TestRegEventFollowsTheRegistration`。P-CSCF の購読への NOTIFY が、登録で `registered`、再登録で `refreshed`、解除で `terminated` の `unregistered` になり、最後の Subscription-State が `terminated` の `noresource` であることを確かめています。
- 同じファイルの `TestRegEventSubscriptionsThatAreRefused`。登録の無い利用者の購読が 480、利用者でも Path の P-CSCF でもない購読者と、別の P-CSCF が 403、reginfo を受け付けない購読が 406 で断られ、利用者自身の購読は受け付けられることを確かめています。
- 同じファイルの `TestRegEventReportsAnExpiredContact`、`internal/scscf/scscf_test.go` の `TestRegistrationExpires`。期限が切れると `expired` の NOTIFY が届くこと、HSS に届く SAR が `REGISTRATION` と TIMEOUT_DEREGISTRATION であることを確かめています。
- `internal/scscf/regevent_test.go` の `TestRegEventRefreshReportsTheBindingAsItIsThen`。見回りを 1 時間に 1 回にして、購読の更新のあとの NOTIFY が、期限の前は contact を `active` とし、期限のあとは `terminated` の `expired` とし、Subscription-State を `terminated` と `noresource` にすることを確かめています。
- 同じファイルの `TestRegEventSubscriptionThatExpiresAfterTheBindingReportsTheExpiry`。登録の期限が過ぎたあとで購読が期限を迎えると、最後の NOTIFY が contact を `terminated` の `expired` とし、Subscription-State を `terminated` と `timeout` にすることを確かめています。
- `internal/ue/regevent_test.go` の `TestRegEventReportsTheExpiryThroughTheWholeIMS`。IMS 全体を 1 つのプロセスで動かし、期限切れの NOTIFY が UE と P-CSCF に届き、P-CSCF が IP の対応付けを終えることを確かめています。
- `internal/scscf/registration_deadline_test.go` の `TestRegisterAfterTheBindingExpiredStartsAfresh`、`TestDeregisterAfterTheBindingExpiredGets481`、`TestProtectedRegisterAfterTheBindingExpiredIsRefused`、`TestTheExpiryOfAReplacedBindingLeavesTheNewRegistration`。見回りを 1 時間に 1 回にして、期限が切れたあとの REGISTER が `REGISTRATION` の SAR と新しい id の contact で 200 OK を受けること、解除が 481 を受けること、IMS-AKA の保護された REGISTER が 500 を受けることを確かめています。新しい登録のあとで処理した期限は、その登録を残し、SAR を送りません。
- `internal/scscf/scscf_test.go` の `TestTheSAROfATimeoutDeregistrationIsSentAgain` と `TestARegistrationWhoseExpiryTheHSSHasNotHeardIsNoBinding`。期限の SAR が失われると送り直され、そのあいだ登録は保存先に残っても登録先にはならず、HSS が応答すると登録が消えて利用者が Not Registered になることを確かめています。
- `internal/scscf/registration_deadline_test.go` の `TestAnExpiryHandledAgainLeavesANewRegistration` と `TestTheLastAttemptOfAnExpiryRemovesTheRegistration`、`internal/scscf/scscf_test.go` の `TestTheSAROfATimeoutDeregistrationStopsAtTheKeepUntil`。送り直しの前に利用者が登録し直せば TIMEOUT_DEREGISTRATION の SAR は送らず新しい登録が残ること、HSS が応答しないままでも送り直しは `KeepUntil` で止まり、最後の試みが登録を消すことを確かめています。
- `internal/pcscf/regevent_test.go` の `TestPCSCFSubscribesToTheRegEventAndEndsTheAssociation`。P-CSCF の SUBSCRIBE のヘッダ、再登録で購読し直さないこと、最後の NOTIFY のあと対応付けをしばらく残して UE 宛ての要求を通し、UE からの要求は捨てることを確かめています。同じファイルの `TestRemovedByTheNetwork` は、上に引いた関数の場合分けの試験です。
- `internal/scscf/services_test.go` の `TestThirdPartyRegister`。第三者 REGISTER の To、Contact、Expires、ボディの MSISDN と、解除での Expires 0 の第三者 REGISTER を確かめています。
- `internal/ipsmgw/regevent_test.go` の `TestThirdPartyRegisterSubscribesToTheRegistrationState`。IP-SM-GW の SUBSCRIBE のヘッダ、最初の NOTIFY のあとの PUR、同じ状態の NOTIFY では PUR を送らないこと、最後の NOTIFY で登録を取り消す PUR を送ることを確かめています。同じファイルの `TestContactWithoutTheFeatureTag` は、`+g.3gpp.smsip` の無い登録先では PUR を送らないことの試験です。
- `internal/scscf/scscf_test.go` の `TestRegistrationWithSIPDigest`。`ip-assoc-yes` の解除がチャレンジし直されずに `expires=0` の 200 OK を受け、SAR が `REGISTRATION` と USER_DEREGISTRATION であることを確かめています。同じファイルの `TestDeregisteringAnUnregisteredUserGets481` と `TestDeregistrationWithoutAnSAA` は、登録の無い解除が 481 を、SAA の無い解除が 500 を受ける試験です。同じファイルの `TestAnotherSCSCFTookTheUserOver` は、HSS が別の S-CSCF で利用者を登録していると応答しても、解除と期限切れのどちらでもこの S-CSCF の登録が消え、解除した UE は 200 OK を受けることを確かめています。
- `internal/scscf/regevent_test.go` の `TestRegistrationTerminationByTheHSS` と `TestRegistrationTerminationReasons`。PERMANENT_TERMINATION の RTR で `rejected`、SERVER_CHANGE で `deactivated` の NOTIFY になること、RTA が DIAMETER_SUCCESS で SAR を送らないこと、扱わない Reason-Code に DIAMETER_UNABLE_TO_COMPLY を返すことを確かめています。登録が残っているあいだは、`ip-assoc-yes` の無い解除の要求が 401 を受けることも、この試験が確かめています。
- `internal/ue/regevent_test.go` の `TestRemovedSubscriptionIsDeregisteredThroughTheWholeIMS`。HSS から加入を削除すると、UE に `rejected` の NOTIFY が届き、そのあとの REGISTER が 403 になることを確かめています。
- `internal/scscf/scscf_test.go` の `TestFailedReauthenticationKeepsTheRegistrationExpiry`。再登録で認証応答を誤ると 403 になり、登録は期限まで残ることを確かめています。
- 同じファイルの `TestRegisterWithoutContactFetchesTheBinding`。Contact の無い REGISTER が認証されること、保存した Contact と期限を返して変えないこと、SAR を送らないこと、登録の無い利用者には Contact の無い 200 OK を返すことを確かめています。読めない Expires があっても同じです。`internal/ue/registercontact_test.go` の `TestAFetchDoesNotReadItsExpiresThroughTheWholeIMS` は IMS 全体を動かし、Contact の無い REGISTER が、Expires が 0 でも、読めなくても、無くても、利用者が登録していてもいなくても 200 を受け、登録の状態が変わらないことを確かめています。同じファイルの `TestAFetchByAUserWhoIsNotRegisteredLeavesTheSCSCFAtTheHSS` は、登録していない利用者が取得したあと、HSS が利用者を Not Registered のまま S-CSCF の名前を持ち続けること、そのあとの `*` と Expires 0 の REGISTER への応答が、取得の前の 403 から 481 に変わること、そのあとの登録がその S-CSCF に届くことを確かめています。
- `internal/icscf/expiry_test.go` の `TestARegisterWhoseIntervalDoesNotReadGets400WithoutAUAR` と `TestTheIntervalOfARegisterPicksTheUserAuthorizationType`。期間が読めない REGISTER が、登録している利用者でもしていない利用者でも 400 を受け、UAR を送らないことを確かめています。期間が 0 なら DE_REGISTRATION の UAR に、ほかの期間か期間が無いときは `REGISTRATION` の UAR になることも確かめています。読めない `expires` パラメータが 3600 になることと、`expires` パラメータがあれば読めない Expires より優先されることも確かめています。`internal/ue/registercontact_test.go` の `TestARegisterWhoseIntervalDoesNotReadGetsTheSame400WhetherRegisteredOrNot` は IMS 全体を動かし、この 400 で登録の状態が変わらないことを確かめています。同じファイルの `TestAMalformedExpiresParameterRegistersForAnHour` は読めない `expires` パラメータの REGISTER で、前に登録していてもいなくても利用者が登録され、200 OK が `expires=3600` を返すことを確かめています。
- `internal/scscf/scscf_test.go` の `TestRegisterWithAContactThatIsNoSIPURIGets400` と `TestRegisterWithALaterContactThatDoesNotReadGets400`。SIP URI として読めない Contact、name-addr でない 2 つ目以降の Contact、ほかの Contact と並ぶ `*` の REGISTER が、最初の登録、再登録、解除のどれでも 400 を受け、HSS に何も送らず、登録先を変えないことを確かめています。`internal/ue/registercontact_test.go` の `TestARegisterWhoseContactIsNoSIPURIChangesNoRegistration` は IMS 全体を動かし、この 400 のあとも、登録していない利用者は HSS で Not Registered のままで、登録していた利用者にはもとの登録先へ要求が届くことを確かめています。
- `internal/lab/registrations_test.go` の `TestRegistration` と `TestThirdPartyRegisterIsNoRegistrationOfTheUE`。ラボが 200 OK と NOTIFY から識別子ごとの行を作ることと、第三者 REGISTER が行を変えないことを確かめています。

期限切れで第三者 REGISTER を送らないことは、`registrationExpired` のコードで確かめたもので、それを直接確かめる試験はありません。NOTIFY のボディの例は手順書のキャプチャの値で、図はこの構成の動きを手順書から描いた模式図です。どちらもこの章のための例で、試験の値ではありません。

## 手順書とスライドで見る

キャプチャで見たいときは、手順書の [登録の状態を購読する](../../guide/ja/registration.md#登録の状態を購読する)、[アプリケーションサーバーにも登録する（第三者 REGISTER）](../../guide/ja/registration.md#アプリケーションサーバーにも登録する第三者-register)、[バインディングを取得する](../../guide/ja/registration.md#バインディングを取得する)、[登録の解除](../../guide/ja/registration.md#登録の解除)、[加入を削除する（HSS からの登録解除）](../../guide/ja/registration.md#加入を削除するhss-からの登録解除)、[パスワードが誤っているとき](../../guide/ja/registration.md#パスワードが誤っているとき) に、コマンドと表示フィルタがあります。ラボで見るときは、ラボの手順書にある [各パネルの内容](../../guide/ja/lab.md#各パネルの内容) と [網が登録を取り消す](../../guide/ja/lab.md#網が登録を取り消す) にあります。スライドでは [登録のデッキ](../../../slides/decks/ja/04-registration.md) の「P-CSCF が登録の状態を購読する」から「失敗の例」までのシーンが、この章の図を段階に分けて見せます。

次の章では、登録で決まった経路を使う通話で、要求と応答がどのノードを通り、どのノードが何を保持するかを見ます。[通話のトランザクション、ダイアログ、メディアの交渉](call-signaling.md)
