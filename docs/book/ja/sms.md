# SMS の配達と報告

UE 1 は、ショートメッセージを UE 2 ではなく、サービスセンタ（SC）に宛てて送ります。S-CSCF は SMS を知りませんが、HSS から受け取った iFC に従って、その MESSAGE を IP-SM-GW に渡します。IP-SM-GW は中身を SGd で SC に渡し、SC がショートメッセージを預かります。SC は、受信者をどのノードが受け持っているかを S6c で HSS に尋ね、HSS が教えた IP-SM-GW に配達を頼みます。その IP-SM-GW が、UE 2 へ新しい MESSAGE を送ります。

この経路の途中で、「受け取った」という知らせは 3 種類あり、意味が違います。

- SIP の 202 と 200 は、MESSAGE の宛先のノード（IP-SM-GW か UE）がその MESSAGE を受け取ったことだけを伝えます。
- RP-ACK は、相手がショートメッセージを引き受けたことを伝えます。送信者への submit report の RP-ACK は SC が引き受けたこと、受信者からの delivery report の RP-ACK は UE 2 が受け取ったことです。
- status report は、SC が受信者に届けたことを、あとから送信者に伝えます。

UE 2 が受け取れないとき、SC はショートメッセージを捨てずに預かります。HSS は IP-SM-GW の報告を受けて、SC のアドレスを UE 2 の message waiting data（MWD）に書き、受け取れなかった理由を印（UNRI か MCEF）で保持します。UE 2 が戻ったことを IP-SM-GW が伝えると、HSS が SC に知らせ、SC が送り直します。知らせが来なければ SC の再送が、有効期間が過ぎればその期限が、預かりを終わらせます。

この章は、この経路を 3 つの問いに分けて追います。

1. [UE が送ったショートメッセージを、誰がどの条件で受け付けるのか](#ue-が送ったショートメッセージを誰がどの条件で受け付けるのか): iFC、IP-SM-GW の確認、SC の判断、submit report
2. [SC は受信者にどうやって届け、届かないときは何を保持するのか](#sc-は受信者にどうやって届け届かないときは何を保持するのか): IP-SM-GW の登録、経路の問い合わせ、TFR と delivery report、預かり、知らせ、再送
3. [届いたかどうかを、送信者はいつ何で知るのか](#届いたかどうかを送信者はいつ何で知るのか): status report と有効期間

3 つの問いに入る前に、[3 つの「受け取った」](#3-つの受け取った) の節で、1 通の SMS が 6 通の MESSAGE になる全体の形を見ます。どの節も、条件ごとに、どのノードのどの関数が何を判断し、どの状態が変わり、どんな結果（応答、送る要求、保存する値）になるかを、仕様の条項と、その動きを確かめる試験と一緒に追います。最後に、条件と結果のまとめの表と、標準が決めていることとこの実装が選んだことを分けた表を置きます。

## この章で扱う構成

例は `deploy/compose` の構成です。UE 1（`+1-202-555-0101`）が UE 2（`+1-202-555-0102`）へ「Hello UE-B, this is UE-A.」を送り、status report を頼みます。SC のアドレスは `+12025550100`、IP-SM-GW の番号は `+12025550199` です。どれも北米番号計画が架空の用途に取ってある範囲の番号です。

この章は、登録と通話の流れを知っていることを前提にします。REGISTER と Path と Service-Route は [REGISTER が 2 回送られる理由](registration-two-registers.md) と [Path と Service-Route の使い分け](registration-routes.md) で、I-CSCF が LIR で利用者の S-CSCF を探すことは [番号から相手の電話へ](call.md) で説明しています。

この章が引く仕様の版は、TS 24.341 V19.0.0 と TS 23.204 V19.1.0（SMS over IP）、TS 24.011 V20.0.0（中継層）、TS 23.040 V20.0.0（転送層）、TS 23.038 V20.0.0（文字の符号化）、TS 29.338 V19.3.0（SGd と S6c）、TS 29.328 V20.0.0（Sh）、TS 24.229 V20.1.0、TS 29.228 V20.0.0（iFC）です。

ショートメッセージを端末へ運ぶ方法は、IMS のほかに、NAS で運ぶ方法（MSC、MME、SMSF を通るもの）もあります。この実装は IMS で運ぶ方法だけを扱います。どの方法でも、中のショートメッセージは同じ 2 つの層でできています。

## IP-SM-GW と SC の分担

CSCF は SIP を中継するだけで、ショートメッセージの中身を読みません。SIP の言葉と SMS の網の言葉を、両方とも話すノードが要ります。それが IP-SM-GW で、SMS over IP のアプリケーションサーバー（AS）です（TS 24.341 5.3.3）。

| ノード | 受け持つこと | 話す相手 |
| --- | --- | --- |
| IP-SM-GW | UE の MESSAGE を SC 向けのショートメッセージに変え、SC から来たものを UE への MESSAGE に変える。利用者がショートメッセージを受けられるかを登録の状態で知り、自分がその利用者を受け持つことを HSS に書く。 | S-CSCF と I-CSCF（SIP）、SC（SGd）、HSS（Sh） |
| SC | ショートメッセージを受け取り、配達できるか有効期間が切れるまで預かり、配達する（TS 23.040 6.1）。受け取る SMS-IWMSC と、配達する SMS-GMSC を兼ねる（TS 23.040 4.1 は 1 つのノードにまとめてよいとしている）。 | IP-SM-GW（SGd）、HSS（S6c） |
| HSS | iFC を S-CSCF に渡す。IP-SM-GW の登録を受け、SC からの問い合わせに対し、受信者を担当する IP-SM-GW を返す。配達できなかった SC を、IP-SM-GW の報告を受けて MWD に保持し、利用者が戻ったら知らせる。 | S-CSCF（Cx）、IP-SM-GW（Sh と S6c）、SC（S6c） |

MESSAGE のボディは、中継層（RP、TS 24.011）と転送層（TP、TS 23.040）の 2 つの層でできています。RP は「網のノードからノードへ 1 回渡すこと」を、TP は「送信者から受信者までのショートメッセージ」を表します。

| 層 | メッセージ | 使う場面 |
| --- | --- | --- |
| RP | RP-DATA | ショートメッセージか status report を運ぶ |
| RP | RP-ACK、RP-ERROR | RP-DATA への応答。受け取ったか、断ったかと、その理由（RP-Cause） |
| RP | RP-SMMA | UE のメモリに空きができたことの知らせ |
| TP | SMS-SUBMIT、SMS-DELIVER | 送信者が SC へ出すもの、SC が受信者へ出すもの |
| TP | SMS-SUBMIT-REPORT、SMS-DELIVER-REPORT | RP-ACK か RP-ERROR に入る応答。断るときは理由（TP-FCS） |
| TP | SMS-STATUS-REPORT | 受信者に届いたかを送信者に伝える |

SIP はこの 2 つの層を運ぶ部分を置き換えているだけです。ボディの Content-Type は `application/vnd.3gpp.sms` です。

## 3 つの「受け取った」

IP-SM-GW と SC は、Diameter の SGd でショートメッセージを渡します。送信者のショートメッセージを SC に渡す要求が OFR で、その応答が OFA です。SC が受信者に届けるために渡す要求が TFR で、その応答が TFA です。

![UE 1 と UE 2 のあいだに MESSAGE が 6 通ある。202 と 200 は各 MESSAGE への応答で、OFA と submit report が SC の受け付け、delivery report と TFA が配達の結果、最後の status report が受信者に届いたことを伝える](figures/06-sms.overview.all.svg)

図は CSCF を省き、UE、IP-SM-GW、SC、HSS のあいだのやり取りだけを描いています。UE 1 が送った SMS は 1 通でも、図には MESSAGE が 6 通あります。それぞれが自分の Call-ID を持つので、最初の MESSAGE だけを追うと、UE 1 が後から受け取る配達結果を見落とします。

| 通 | 向き | ボディ | SIP の応答 |
| --- | --- | --- | --- |
| 1 | UE 1 から IP-SM-GW | RP-DATA と SMS-SUBMIT | 202 |
| 2 | IP-SM-GW から UE 1 | submit report。RP-ACK と SMS-SUBMIT-REPORT | 200 |
| 3 | IP-SM-GW から UE 2 | RP-DATA と SMS-DELIVER | 200 |
| 4 | UE 2 から IP-SM-GW | delivery report。RP-ACK と SMS-DELIVER-REPORT | 202 |
| 5 | IP-SM-GW から UE 1 | status report。RP-DATA と SMS-STATUS-REPORT | 200 |
| 6 | UE 1 から IP-SM-GW | delivery report。RP-ACK と SMS-DELIVER-REPORT | 202 |

IP-SM-GW が返す SIP の応答は 200 ではなく 202 です。MESSAGE を受け取ったが、中身はまだどこにも届けていない、という応答です（RFC 3428 7、TS 24.341 5.3.3.4.1）。IP-SM-GW は、MESSAGE の中身を読む前に 202 を返します。

[internal/ipsmgw/message.go](../../../internal/ipsmgw/message.go)

```go
	if callID := req.Get("In-Reply-To"); callID != "" {
		g.deliveryReport(st, callID, log)
		return
	}
	g.respond(st, 202, nil)

	// Steps b and c: the RPDU type, and the format of the SC address.
	rp, err := sms.ParseRP(req.Body)
	if err != nil {
		g.refuseUndecodable(req, sender, err, log)
		return
	}
	switch m := rp.(type) {
	case sms.RPDataMSToNetwork:
		g.submit(req, sender, m, log)
	case sms.RPSMMA:
		g.memoryAvailable(req, sender, m, log)
```

入力は、UE から届いた MESSAGE です。In-Reply-To があれば、それは IP-SM-GW が前に送った MESSAGE への delivery report なので、`deliveryReport` に任せます。無ければ、まず 202 を返し、そのあとで初めてボディを RP として読みます。読めなければ、`refuseUndecodable` が RP-ERROR を作り、別の MESSAGE で UE に返します。読めたら、RP-DATA は SC へ渡すショートメッセージとして `submit` に、RP-SMMA はメモリの知らせとして `memoryAvailable` に進みます。

つまり 202 は、ボディが正しいかどうかさえ表しません。ボディの壊れた RP-DATA も 202 を受け、そのあとの submit report が RP-Cause 96（invalid mandatory information）の RP-ERROR になります。`internal/ipsmgw/network_test.go` の `TestShortMessagesThatFail` が、S-CSCF と IP-SM-GW を 1 つのプロセスで動かして、この順を確かめています。

同じことが UE の側にも言えます。UE 2 が 3 通目に返す 200 は、MESSAGE が UE 2 に届いたことだけを示します（TS 24.341 5.3.2.3）。UE 2 がショートメッセージを受け取れたかは、4 通目の delivery report の RP-ACK か RP-ERROR が伝えます。

まとめると、送信者の UE 1 が知ることは次の 3 段階です。

| UE 1 が受け取るもの | 送るノード | 分かること | まだ分からないこと |
| --- | --- | --- | --- |
| 1 通目への 202 | IP-SM-GW | IP-SM-GW が MESSAGE を受け取った | SC が受け付けたか |
| 2 通目、submit report の RP-ACK | IP-SM-GW（SC の応答を運ぶ） | SC がショートメッセージを引き受けた | 受信者に届いたか |
| 5 通目、status report | SC（IP-SM-GW が運ぶ） | 受信者に届いた（TP-ST が 0x00） | ― |

UE 1 は、自分が送った MESSAGE の Call-ID を保持しておき、submit report の In-Reply-To と照らし合わせます（TS 24.341 5.3.1.2）。status report は、TP-MR、TP-RA、TP-SCTS で照らし合わせます。照らし合わせ方は [status report が送信者に届くまで](#status-report-が送信者に届くまで) で見ます。

## UE が送ったショートメッセージを、誰がどの条件で受け付けるのか

UE 1 の 1 通目の MESSAGE は、S-CSCF、IP-SM-GW、SC という 3 つのノードの判断を順に通ります。S-CSCF は iFC の条件で MESSAGE を IP-SM-GW に渡すかを決めます。IP-SM-GW は 202 を返したあとで RP-DATA を確かめ、SMS-SUBMIT を SC に渡します。SC は受信者の番号を HSS に確かめ、引き受けるか断るかを決めます。SC の判断は submit report として UE 1 に返ります。ここで決まるのは SC がショートメッセージを預かるかどうかで、受信者に届くかどうかはまだ決まりません。

### S-CSCF が IP-SM-GW を呼び込む iFC

S-CSCF は、どの要求をどの AS へ送るかを、登録のときに SAA の User-Data で受け取った iFC で決めます（TS 29.228 B.2.2）。この構成の iFC は `deploy/compose/hss.yaml` にあり、SMS over IP に関わるものは 2 つです。

| 優先度 | 一致する要求 | 送り先と DefaultHandling |
| --- | --- | --- |
| 0 | REGISTER のすべて | IP-SM-GW に第三者 REGISTER を送る。ServiceInfo に利用者の MSISDN。SESSION_CONTINUED |
| 1 | 登録済みの利用者が送る MESSAGE で、Content-Type が `application/vnd.3gpp.sms` のもの | IP-SM-GW。SESSION_TERMINATED |

1 通目の MESSAGE は、UE 1 が送るので優先度 1 に一致します。Request-URI は SC の `tel:+12025550100` ですが、S-CSCF はそこへは送らず、Route の先頭に IP-SM-GW を入れて送ります（TS 24.229 5.4.3.2）。4 通目と 6 通目の delivery report も、それぞれ UE 2 と UE 1 が送る SMS のボディの MESSAGE なので、送った UE 自身の優先度 1 に一致して IP-SM-GW に届きます。

優先度 1 の条件は次のとおりです。

[deploy/compose/hss.yaml](../../../deploy/compose/hss.yaml)

```yaml
      - priority: 1
        feature: sms
        trigger_point:
          condition_type_cnf: true
          spt:
            - {group: [0], method: MESSAGE}
            # The media type in any case (RFC 2045 5.1), with or without
            # parameters. Annex F of TS 29.228 matches the content with
            # case, and its regular expressions have no flag to fold it.
            - {group: [1], sip_header: {header: ^Content-Type$, content: '^[Aa][Pp][Pp][Ll][Ii][Cc][Aa][Tt][Ii][Oo][Nn]/[Vv][Nn][Dd]\.3[Gg][Pp][Pp]\.[Ss][Mm][Ss]([[:space:]]*;.*)?$'}}
            - {group: [2], session_case: ORIGINATING_REGISTERED}
        application_server: {server_name: sip:ipsmgw.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_TERMINATED}
```

3 つの SPT は別々の Group にあり、`condition_type_cnf: true` なので、3 つすべてが成り立つときだけ一致します。メソッドが MESSAGE であること、Content-Type が SMS over IP のメディアタイプであること、登録済みの利用者が送る要求のセッションケースであることです。テキストのチャットなど、ほかのボディの MESSAGE は IP-SM-GW へ行きません。

S-CSCF は、この組み合わせを次のように評価します。

[internal/ifc/ifc.go](../../../internal/ifc/ifc.go)

```go
func (t TriggerPoint) matches(req *sip.Message, sc SessionCase) bool {
	groups := map[int][]bool{}
	for _, spt := range t.SPT {
		result := spt.matches(req, sc) != spt.ConditionNegated
		for _, g := range spt.Group {
			groups[g] = append(groups[g], result)
		}
	}
	if t.ConditionTypeCNF {
		// Every group needs one SPT that holds.
		for _, results := range groups {
			if !slices.Contains(results, true) {
				return false
			}
		}
		return true
	}
	// One group needs all of its SPTs to hold.
	for _, results := range groups {
		if !slices.Contains(results, false) {
			return true
		}
	}
	return false
}
```

各 SPT の結果を `ConditionNegated` で反転してから（否定の SPT は、その条件が成り立たないときに成り立ちます）、Group ごとに集めます。連言標準形では、どの Group にも成り立つ SPT が 1 つは要ります。同じ Group の SPT は OR、Group どうしは AND になる、ということです（TS 29.228 B.2.3）。優先度 1 では各 Group に SPT が 1 つずつなので、3 つの AND です。

IP-SM-GW から UE へ向かう 2、3、5 通目は、IP-SM-GW が UA として新しく始める要求です。IP-SM-GW はこれをホーム網の入口の I-CSCF へ送り、I-CSCF が LIR で利用者の S-CSCF を探します（TS 24.229 5.7.3）。S-CSCF にとっては、利用者に宛てた着信側の MESSAGE です。利用者の条件に着信側のものは無いので、S-CSCF は AS を呼ばず、利用者の連絡先へ進みます（TS 24.229 5.4.3.3 の手順 4）。利用者に宛てた SMS のボディの MESSAGE に一致する条件があると、これらの MESSAGE は、送った IP-SM-GW にまた戻ってしまいます（TS 23.218 5.2.3 NOTE 5）。ほかの網から利用者に届くショートメッセージも、MESSAGE では来ません。その網の SC が SGd で IP-SM-GW に渡します。それは [網間接続](interconnect.md) の主題です。

![IP-SM-GW が UE 2 へ送る 3 通目の MESSAGE は、UE 2 のどの条件にも一致せず、S-CSCF から P-CSCF へ進む](figures/06-sms.ifc.deliver-on.svg)

DefaultHandling は、AS が応答しないときの扱いです。どちらにするかは仕様ではなく運用者が選びます。この構成では、登録の条件を SESSION_CONTINUED にしています。IP-SM-GW が応答しなくても登録は残ります。UE が送る MESSAGE の条件は SESSION_TERMINATED です。ショートメッセージを扱えるノードはほかに無いので、IP-SM-GW が応答しなければ、S-CSCF は MESSAGE をそこで終わらせ、UE は失敗の応答を受けます。SESSION_CONTINUED にすると、S-CSCF は MESSAGE を Request-URI の SC の番号へ送ろうとし、ENUM に無い番号として 404 を返すことになります。

`internal/ifc/ifc_test.go` の `TestSMSCriteria` が、Content-Type の書き方の違い（小文字のヘッダ名、パラメータ付き）を含めて、優先度 1 の条件に一致する要求と一致しない要求を確かめています。`internal/ue/sms_ims_test.go` の `TestShortMessageThroughTheWholeIMS` は、P-CSCF から S-CSCF までを 1 つのプロセスで動かし、IP-SM-GW を試験の相手役にして、UE-A の MESSAGE が UE-A の条件で、UE-B の delivery report が UE-B の条件で IP-SM-GW に届くことを確かめています。この試験の iFC は優先度 1 と同じ形の条件を試験の中で作ったものです。

### SC が引き受けるまで（submit report）

202 を返した IP-SM-GW は、RP-DATA を確かめます。RP-DA が自分の SC の番号であること、中の SMS-SUBMIT をデコードできること、P-Asserted-Identity に送信者の tel URI があることです。S-CSCF は、送信者を担当するときに tel URI を 2 つ目の P-Asserted-Identity として加えます（TS 24.229 5.4.3.2）。SC は送信者を電話番号で扱うので、IP-SM-GW はこの番号を SC に渡します（TS 24.341 5.3.1.2 NOTE 2）。

IP-SM-GW は SMS-SUBMIT を OFR（MO-Forward-Short-Message、SGd）で SC に渡します（TS 23.204 6.3、TS 29.338 6.2.1）。SC は受け取る前に、受信者の番号を持つ利用者がいるかを SRR（Send-Routing-Info-for-SM、S6c）で HSS に尋ねます。TS 23.040 8.2.2 は、SMS-IWMSC がこの問い合わせを任意で行えるとしています。そこでは、受信者の IMSI を HLR（2G と 3G の加入者のデータベース）から取り出し、SMS の網間の取り決め（interworking agreement）があるかを確かめます。HLR が誤りを返したときは、誤りを返します。この SC は、この問い合わせで、HSS が知らない番号を断ります。IP-SM-GW が登録されている UE 2 については、HSS は自分で応答せず、問い合わせをその IP-SM-GW に回し、IP-SM-GW が代わりに応答します。その仕組みは [SC が配達するまで](#sc-が配達するまでdelivery-report-と-tfa) で見ます。

![IP-SM-GW が OFR で SC に渡し、SC が SRR で受信者の番号を HSS に確かめる。HSS はそれを UE 2 の IP-SM-GW に回し、IP-SM-GW のアドレスと MT Correlation ID の入った SRA が返るので、SC は OFA で引き受ける](figures/06-sms.sc-accept.ofa.svg)

SC の判断は、HSS の応答で分かれます。HSS が番号を知らない（DIAMETER_ERROR_USER_UNKNOWN）なら、SC は OFA で断ります。受信者がショートメッセージの着信を規制されている（DIAMETER_ERROR_SERVICE_BARRED）ときと、HSS が答えないときも断ります（`internal/smsc/submit.go` の `checkRecipient`）。この構成の HSS は規制を返しません。ほかの応答なら、番号を持つ利用者がいるので、その利用者に今届くかどうかにかかわらず引き受けます。届くかどうかは配達で分かることだからです。引き受けた SC は、受け取った時刻 TP-SCTS を付けて預かり、OFA に SMS-SUBMIT-REPORT を入れて返します。ここから先、ショートメッセージは SC のものです。

IP-SM-GW は、この応答を submit report に写します。

[internal/ipsmgw/message.go](../../../internal/ipsmgw/message.go)

```go
	// Step e: the short message goes to the SC.
	report, err := g.sc.Submit(context.Background(), originator, submit)
	var answer sms.RPMessage
	var refusal *Refusal
	switch {
	case err == nil:
		log.Info("SC accepted the short message")
		answer, err = ackWith(rp.MessageReference, report)
	case errors.As(err, &refusal):
		log.Info("SC refused the short message", "reason", refusal.Error())
		answer, err = errorWith(rp.MessageReference, refusal)
	default:
		// The SC could not be asked. TS 24.011 Table 8.4 part 1: cause 41
		// is a failure that the sender may try again soon.
		log.Warn("SC did not answer", "error", err.Error())
		answer, err = sms.RPError{Direction: sms.NetworkToMS, MessageReference: rp.MessageReference, Cause: sms.RPCauseTemporaryFailure}, nil
	}
```

`g.sc.Submit` が OFR を送り、OFA を読みます。成功なら、SC の SMS-SUBMIT-REPORT を入れた RP-ACK を作ります。SC が断ったなら（`*Refusal`）、SC の決めた RP-Cause と、TP-FCS の入った SMS-SUBMIT-REPORT で RP-ERROR を作ります。SC に尋ねられなかったなら、送り直してよい失敗として RP-Cause 41（temporary failure）を返します（TS 24.011 Table 8.4）。どの場合も、このあとで `g.answer` が新しい MESSAGE を UE 1 へ送ります。それが submit report で、In-Reply-To に 1 通目の Call-ID が入ります（TS 24.341 5.3.3.4.3）。

| 宛先 | SC の判断 | UE 1 が受け取る submit report |
| --- | --- | --- |
| 登録している加入者 | 引き受ける | RP-ACK。中の SMS-SUBMIT-REPORT に TP-SCTS |
| 登録していない加入者（`+12025550103`） | 引き受ける。配達で届かないと分かり、預かる | RP-ACK |
| 番号を持つ加入者がいない（`+12025550198`） | 断る。SRA が DIAMETER_ERROR_USER_UNKNOWN（5001） | RP-ERROR。RP-Cause 1（unassigned number）、TP-FCS 0xC3（invalid SME address。SME はショートメッセージを送受信するもの） |

番号を間違えた送信者は、status report を待たずに submit report で失敗を知ります。`internal/smsc/smsc_test.go` の `TestRefusals` が、番号を持つ利用者がいない場合を含む、SC が断る場合ごとの応答と TP-FCS を確かめています。

[3 つの「受け取った」](#3-つの受け取った) の表は IP-SM-GW が送る順に並べていますが、MESSAGE はどれも 1 つずつ独立していて、ほかの MESSAGE やその応答とは結び付いていません（RFC 3428 2）。そのため、submit report が 202 より先に UE 1 に届くことがあります。UE 1 は送った時点から Call-ID を保持しているので、先に届いた submit report も同じように受け取ります。RP-ACK は RP-DATA への応答で、これが届いた時点で UE のリレー層は Wait for RP-ACK の状態を抜けています（TS 24.011 6.3.1）。あとから届く 202 は新しいことを何も伝えません。submit report のあとで 1 通目の MESSAGE が 2xx 以外の最終応答や応答なしで失敗しても、SC がショートメッセージを引き受けたことは取り消されません。そこで `internal/ue/sms.go` の `SendSMS` は、submit report の届いたショートメッセージを残し、submit report が届く前に失敗したものだけを消します。`internal/ue/sms_test.go` の `TestASubmitReportBeforeTheResponseToTheSubmission` が、2 種類の submit report のそれぞれを、応答の待ちの終わり方ごとに確かめます。

## SC は受信者にどうやって届け、届かないときは何を保持するのか

引き受けたショートメッセージを届けるには、SC は受信者を受け持つ IP-SM-GW を知る必要があります。IP-SM-GW は利用者の登録のときに自分を HSS に書きます。SC が配達の前に送る問い合わせは、HSS からその IP-SM-GW に回され、IP-SM-GW が応答します。SC はその IP-SM-GW に TFR を送り、IP-SM-GW が UE 2 へ MESSAGE を送ります。届いたかどうかは、その MESSAGE への SIP の応答か delivery report で決まり、TFA で SC に返ります。届かなければ SC はショートメッセージを預かります。HSS は IP-SM-GW の報告を受けて SC のアドレスと印を保持し、UE 2 が戻ると SC に知らせます。

### IP-SM-GW が利用者を受け持つまで

SC が配達先を HSS に尋ねたとき、HSS が IP-SM-GW を応答できるのは、IP-SM-GW が前もって自分を HSS に書いているからです。それは利用者の登録のときに起きます（TS 24.341 5.3.3.2）。

1. UE 2 は、REGISTER の Contact に機能タグ `+g.3gpp.smsip` を付けて登録します（TS 24.341 5.3.2.2）。この連絡先が IP でショートメッセージを受けられる、という印です（R1）。
2. 登録が済むと、S-CSCF は優先度 0 の条件に従って、IP-SM-GW へ第三者 REGISTER を送ります（TS 24.229 5.4.1.7）。ボディの `<service-info>` に利用者の MSISDN が入ります（R2）。
3. 第三者 REGISTER には UE の Contact が無いので、UE が機能タグを付けたかは分かりません。そこで IP-SM-GW は、利用者の reg イベントを購読します（TS 24.229 5.7.1.1）。S-CSCF の NOTIFY の reginfo に、連絡先ごとの機能タグが `<unknown-param>` として並びます（R3、R4）。
4. 機能タグを持つ active の連絡先があれば、IP-SM-GW は Sh の UDR で利用者の IMSI を読み、PUR で自分の番号を HSS に書きます（R5。TS 29.328 6.1.2、7.6.16）。

R1 から R5 は、手順書とスライドがこの手順に付けている名前です。

3 の判断は次の関数です。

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

入力は NOTIFY の reginfo と、購読している利用者のパブリックユーザ識別子です。active な登録の中で、active な連絡先に `+g.3gpp.smsip` があれば true です。IP-SM-GW は、この結果が前の NOTIFY から変わったときだけ HSS を更新します。true になれば番号を入れた PUR を、false になれば番号を空にした PUR を送ります。

![IP-SM-GW が PUR で HSS に自分の番号を書く。Data-Reference は 24 の SMSRegistrationInfo で、IP-SM-GW-Number に 12025550199 が入る](figures/06-sms.register.pur.svg)

UDR で読む IMSI は、あとで SC の経路の問い合わせに応答するときに、MT Correlation ID の裏で使うものです。SC から届く TFR も、この IMSI に戻って受信者を示します。IP-SM-GW は IMSI を購読の状態と一緒に保存してから PUR を送ります。PUR を受けた HSS が、すぐに待っている SC に知らせることがあり、その TFR が PUR の応答より先に届いても利用者を見つけられるようにするためです。

機能タグを付けずに登録した UE には PUR が送られません。HSS にはその利用者の IP-SM-GW が無いので、SC が尋ねても配達先が返らず、SC はショートメッセージを預かります。`internal/ipsmgw/regevent_test.go` の `TestContactWithoutTheFeatureTag` は、機能タグの無い NOTIFY では PUR が出ず、機能タグのある NOTIFY で PUR が出ることを確かめています。`internal/ipsmgw/network_test.go` の `TestRegistrationWithoutTheFeatureTag` は、同じことを S-CSCF と HSS を含めて確かめています。

### SC が配達するまで（delivery report と TFA）

SC は SMS-SUBMIT を SMS-DELIVER に作り変えます。受信者の番号 TP-DA の代わりに送信者の番号 TP-OA を入れ、TP-SCTS を付けます。本文はそのままです。送信者が status report を頼んだので、TP-SRI も立てます。

配達の前に、SC はもう一度 SRR を送ります。今度は配達する SMS-GMSC としての問い合わせです（TS 23.040 8.1.1）。受け付けたときから、利用者が移ったり、いなくなったりしていることがあるためです。HSS は次の関数で、利用者に配達先が登録されているかを決めます。

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
func servingNode(u Subscriber) *sgd.ServingNode {
	if u.IPSMGWNumber == "" || u.IPSMGW.OriginHost == "" || u.UNRI {
		return nil
	}
	return &sgd.ServingNode{
		IPSMGWNumber: u.IPSMGWNumber,
		IPSMGWName:   u.IPSMGW.OriginHost,
		IPSMGWRealm:  u.IPSMGW.OriginRealm,
	}
}
```

HSS が配達先（serving node）を返すのは、IP-SM-GW が PUR で番号を書き、その Diameter の名前を HSS が知っていて、しかも UNRI が立っていないときです。UNRI は、前の配達で利用者がいないと分かったときに立つ印で、あとの節で見ます。返さないとき、SRA は DIAMETER_ERROR_ABSENT_USER（5550）になり、SC は TFR を送りません（TS 29.338 5.2.1.3）。このとき HSS は、問い合わせてきた SC のアドレスを MWD に入れて UNRI を立てます。利用者に配達先が登録されたときに、その SC に知らせるためです。問い合わせが SRR-Flags で一度だけの配達を求めているときは、知らせても間に合わないので入れません（同じ 5.2.1.3）。CS と PS のドメインの HSS なら MNRF か MNRG を立てるところを、MSC も SGSN も MME も記録していないこの HSS は UNRI で代えています。SC は 5550 を一時的な失敗として扱い、ショートメッセージを預かります（`internal/smsc/deliver.go` の `routingFailure`）。登録していない加入者 3 に宛てたショートメッセージがこの場合で、加入者 3 が登録すると HSS がその SC に知らせます（[戻ったことの知らせと送り直し](#戻ったことの知らせと送り直し)）。

配達先があるとき、HSS は SMS-GMSC に自分では応答しません。TS 29.338 5.3.1.1.3 は、利用者に IP-SM-GW が登録されていれば、HSS が Diameter のプロキシとして問い合わせをその IP-SM-GW に回すとしています。TS 23.204 6.4 の手順 3a も同じです。IP-SM-GW から来た問い合わせは回しません（6.4 の NOTE 1）。`internal/hss/s6c_test.go` の `TestSendRoutingInfoOfTheIPSMGWIsNotForwarded` が、IP-SM-GW の問い合わせには HSS が自分で IMSI と配達先を返すことを確かめています。

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
func (h *HSS) routeToServingNode(ctx context.Context, request *diam.Message, r sgd.SendRoutingInfoForSMRequest, u Subscriber, log *slog.Logger) *diam.Message {
	node := servingNode(u)
	// Who sent the query is the peer it came from, by the Origin-Host of
	// its CER (RFC 6733 6.7.1), not the Origin-Host the query writes: an
	// SMS-GMSC that wrote the name of the IP-SM-GW there would get the
	// IMSI, which the MT Correlation ID keeps from it (TS 23.040 3.2.7a).
	// A query handed to the HSS on no connection of its node has no such
	// peer, and its Origin-Host stands in for it.
	if !h.fromIPSMGW(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), u) {
		return h.forwardToIPSMGW(ctx, request, r.OriginHost, u, log)
	}
```

`fromIPSMGW` は、問い合わせが来た相手が、登録した IP-SM-GW か、そのほかの台であれば、IP-SM-GW からの問い合わせとみなします。問い合わせに書かれた Origin-Host では決めません。ほかの台とは、同じ realm の相手のうち、CER で Sh と S6c の両方を名乗ったものです。HSS につながるノードのうち、両方を話すのは IP-SM-GW だけです。`forwardToIPSMGW` は、IP-SM-GW を Destination-Host に書き、問い合わせが来た相手の Route-Record を追加し、SMS-GMSC の Origin-Host と End-to-End Identifier はそのままにします。返す応答には、問い合わせの Hop-by-Hop Identifier を戻します（RFC 6733 6.1.9、6.2.2）。この HSS をすでに通った問い合わせはループなので、DIAMETER_LOOP_DETECTED を返します（6.1.3）。HSS は、IP-SM-GW が HSS に開いた接続で IP-SM-GW に届けます。登録した IP-SM-GW がこの HSS の台につながっていないか、DIAMETER_TOO_BUSY を返したときは、つながっている同じ realm のほかの IP-SM-GW に回します。回す問い合わせの宛先は HSS が決めるもので、IP-SM-GW の台は利用者の状態を共有しているからです。回した先がどれも DIAMETER_TOO_BUSY を返したときは、最後の DIAMETER_TOO_BUSY をそのまま SC に返します。HSS が DIAMETER_UNABLE_TO_DELIVER を返すのは、同じ realm の IP-SM-GW が 1 台もつながっていないときと、回した先が応答しなかったときです。問い合わせを渡した台が応答しないときは、ほかの台を試しません。`internal/hss/s6c_test.go` の `TestSendRoutingInfoIsForwardedToTheRegisteredIPSMGW`、`TestSendRoutingInfoGoesToAnotherInstanceOfTheIPSMGW`、`TestSendRoutingInfoLeavesAnIPSMGWThatIsTooBusy`、`TestSendRoutingInfoWithNoIPSMGWConnected`、`TestSendRoutingInfoThatLoops`、`TestSendRoutingInfoThatNamesTheIPSMGWFromAnotherPeerIsForwarded` が、それぞれを確かめています。

IP-SM-GW は HSS に代わって応答します。その前に HSS に尋ねるかは、標準の中で食い違っています。TS 23.204 6.4 の手順 3b と TS 29.338 5.2.1.4 は、IP-SM-GW がいつも自分の SRR を送るとします。IP-SM-GW 自身の手順である TS 24.341 5.3.3.3 は、番号に結び付いたパブリックユーザ識別子を知っていればすぐに応答し、知らないときだけ HSS に尋ねるとします。この IP-SM-GW は TS 24.341 5.3.3.3 に従います。登録のときに Sh で IMSI を読んでいて、ほかのドメインには届けないからです。自分の SRR を送っても、得るものはありません。MSC も SGSN も MME も記録していないこの HSS は、登録した利用者についてはこの IP-SM-GW 自身を serving node として応答するだけです（`internal/hss/s6c.go` の `routeToServingNode`）。

[internal/ipsmgw/routing.go](../../../internal/ipsmgw/routing.go)

```go
	sub, ok, err := g.store.RegSubscriptionOfMSISDN(ctx, r.MSISDN)
	switch {
	case err != nil:
		log.Warn("the user of the routing info query was not read: the store failed", "error", err.Error())
		return "", diameter.Base(diameter.DiameterUnableToComply)
	case ok && sub.IMSI != "":
		return sub.IMSI, diameter.Base(diameter.DiameterSuccess)
	}
```

知らない利用者については自分の問い合わせを送り、HSS の誤りはそのまま SC に返します。知っている利用者については、自分のアドレスと、User-Name に IMSI の代わりの MT Correlation ID を入れて SC に返します（TS 23.204 6.4 の手順 3c、TS 29.338 Table 5.2.1.1-2）。

[internal/ipsmgw/routing.go](../../../internal/ipsmgw/routing.go)

```go
func mtCorrelationID(imsi string) (string, error) {
	if len(imsi) < 6 || !sgd.ValidE164(imsi) {
		return "", fmt.Errorf("ipsmgw: %q is not an IMSI", imsi)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%09d", imsi[:6], n.Int64()), nil
}
```

TS 23.040 3.2.7a は、この ID を、受信者のホーム網の MCC と MNC の 6 桁（MNC が 2 桁なら MSIN の最初の 1 桁を続ける）と、9 桁の Sender ID で作るとしています。Sender ID は、生きているあいだ重ならず、順ではなく乱数で選んだ値であることを求めています。この IP-SM-GW は、暗号用の乱数で 9 桁を選びます。どちらでも、6 桁は IMSI の先頭の 6 桁です。IP-SM-GW は、ID を IMSI と一緒に台のあいだで共有する保存先に 5 分間置きます。同じ数字の ID が生きていれば書かないので、1 つの ID は生きているあいだ 1 人の利用者だけを指します。SC は受信者の IMSI を知りません。`internal/ipsmgw/routing_test.go` の `TestARoutingInfoQueryIsAnsweredWithAnMTCorrelationID` と `TestARoutingInfoQueryForAUserTheIPSMGWDoesNotKnow` が、2 つの場合を確かめています。

SRA は IP-SM-GW の名前と MT Correlation ID を返します。SC は TFR（MT-Forward-Short-Message、SGd）を、その IP-SM-GW を Destination-Host に書いて送ります。TFR は宛先のノードを必ず書く要求で（TS 29.338 6.3.1.2）、受信者は SRA が User-Name で返したもの、ここでは MT Correlation ID で示します（TS 23.204 6.4 の手順 4）。

![SC が配達のための SRR で HSS に尋ね、HSS がそれを IP-SM-GW に回し、IP-SM-GW が MT Correlation ID を払い出す。SC は SRA が返した IP-SM-GW へ、その ID で TFR を送る](figures/06-sms.sc-deliver.tfr.svg)

IP-SM-GW は、MT Correlation ID を保存先で IMSI に戻し（`internal/ipsmgw/routing.go` の `recipientOfUserName`）、登録のときに UDR で読んだ IMSI から UE 2 を見つけ、3 通目の MESSAGE を UE 2 の tel URI に宛てて送ります。この MESSAGE には `Accept-Contact: *;+g.3gpp.smsip;require;explicit` が付きます。UE 2 の S-CSCF は、これを UE 2 が登録した連絡先のパラメータと照らし合わせ（RFC 3841 7.2.4）、機能タグを登録していない UE なら送らずに 480 を返します。同じ MESSAGE には `Request-Disposition: no-fork` も付き、利用者の連絡先が複数あっても 1 つだけに送るよう求めます（TS 24.341 5.3.3.4.2、RFC 3841 9.1）。この S-CSCF はプライベートユーザ識別子ごとに連絡先を 1 つしか持たないので、この指示が無くても届く連絡先は同じです。`internal/ue/sms_ims_test.go` の `TestShortMessageToAUEWithoutSMSOverIP` が、MMTel だけを登録した UE への MESSAGE が 480 になり、UE が何も受け取らないことを確かめています。

UE 2 は 200 を返し、続けて 4 通目の delivery report を送ります。IP-SM-GW は In-Reply-To の Call-ID で配達を見つけ、202 を返します。TFR への応答 TFA は、このときに初めて SC に返ります。そのあとで IP-SM-GW は配達を HSS に報告します。報告は [受信者が受け取れないとき](#受信者が受け取れないとき) と [知らせが無いときの再送と、印の後始末](#知らせが無いときの再送と印の後始末) で見ます。

![IP-SM-GW が delivery report で配達を見つけて終わらせ、待たせていた TFR への応答の TFA（2001）を SC に返す](figures/06-sms.delivery-report.tfa.svg)

TFA が配達の結果を表すので、IP-SM-GW は TFR を、delivery report が来るまで応答せずに持っています。delivery report を待つのは 64 秒までです。この待ち時間は網の側が RP-ACK を待つ時間で、ここでは Timer F（32 秒）の 2 倍です。RP-DATA を運ぶ MESSAGE と、報告を運ぶ MESSAGE が、それぞれ Timer F まで掛かることがあるためです。TFR への応答は最長 66 秒かかります。64 秒に、1 秒ごとに回る見回りが配達を終えるまでの最長 1 秒と、その回で保存先を操作する 1 秒を足したものです（[internal/ipsmgw/sgd.go](../../../internal/ipsmgw/sgd.go) の `outcomeWait`）。待ち時間を過ぎた配達は、「確認できなかった」結果として SC に伝わります。IP-SM-GW のどの台が delivery report を受けても配達を終わらせられるように、配達の途中の状態は台のあいだで共有する保存先にあります（`internal/ipsmgw/network_test.go` の `TestDeliveryReportThroughAnotherIPSMGW`）。

配達の結果は、MESSAGE への SIP の応答か、delivery report の RP で決まります。MESSAGE が失敗の応答を受けたときの写し方は TS 29.311 6.1.4.4.1 にあり、IP-SM-GW はその表を持っています。

[internal/ipsmgw/servicecentre.go](../../../internal/ipsmgw/servicecentre.go)

```go
var failedMessageOutcomes = map[int]Outcome{
	401: IllegalSubscriber,
	404: UnidentifiedSubscriber,
	407: IllegalSubscriber,
	480: AbsentSubscriber,
	486: SubscriberBusy,
	600: SubscriberBusy,
	603: SubscriberBusy,
	604: UnidentifiedSubscriber,
}
```

この表に無い応答（408 や 500 など）は system failure になります。MESSAGE が 200 を受け、delivery report が来たときは、その RP で決まります。RP-ACK なら届いた、RP-Cause 22（memory capacity exceeded）の RP-ERROR ならメモリ不足、ほかの RP-ERROR なら端末の誤りです。

| 結果 | IP-SM-GW が返す TFA | SC が保持すること |
| --- | --- | --- |
| delivery report が RP-ACK | DIAMETER_SUCCESS（2001） | 届いた。待ち行列から外し、頼まれていれば status report を作る |
| MESSAGE が 480 | DIAMETER_ERROR_ABSENT_USER（5550） | 受信者がいない。預かり、HSS に報告する |
| delivery report が RP-Cause 22 の RP-ERROR | DIAMETER_ERROR_SM_DELIVERY_FAILURE（5555）と MEMORY_CAPACITY_EXCEEDED | メモリが無い。預かり、HSS に報告する |

`internal/ipsmgw/sgd_test.go` の `TestMTForwardShortMessageFailures` が、MESSAGE の応答と delivery report の組み合わせごとに、TFA の結果を確かめています。

### 受信者が受け取れないとき

登録している UE でも、いつもショートメッセージを受け取れるとは限りません。この実装の UE シミュレータでは、制御 API で 2 つの状態を作れます。ショートメッセージを受け取らない状態と、メモリに空きが無い状態です。どちらも SC はショートメッセージを捨てずに預かりますが、HSS に残る印が違います（TS 23.040 3.2.6）。このあとの図のラベルにある A1〜A9、B1〜B8、D1〜D3 は、手順書とスライドで使う手順の名前で、A は受け取らない場合、B はメモリに空きが無い場合、D はメモリの知らせが失われた場合です。

| 状態 | UE 2 の応答 | TFA | IP-SM-GW の RDR の `SM-Delivery-Cause` | HSS の印 |
| --- | --- | --- | --- | --- |
| 受け取らない | MESSAGE に 480（Temporarily Unavailable） | DIAMETER_ERROR_ABSENT_USER（5550） | ABSENT_USER | UNRI |
| メモリに空きが無い | MESSAGE に 200、続けて RP-Cause 22 の RP-ERROR | DIAMETER_ERROR_SM_DELIVERY_FAILURE（5555）と MEMORY_CAPACITY_EXCEEDED | UE_MEMORY_CAPACITY_EXCEEDED | MCEF |

480 は「相手には届いたが、その状態では要求を受けられない」という意味です。IP-SM-GW はこれを不在の加入者として SC に伝え（TS 24.341 5.3.3.4.2、TS 29.311 6.1.4.4.1、TS 29.338 7.3.3）、自分の UNRI（UE-Not-Reachable-for-IP）も立てます。メモリに空きが無いときに HSS が立てる MCEF は、MobileStationMemoryCapacityExceededFlag（端末のメモリがいっぱいで配達できなかったという印）です（TS 23.040 3.2.6）。IMS での配達が失敗したことを知っているのは IP-SM-GW だけなので、UE が戻ったときに知らせるのも IP-SM-GW です。

SC は、どちらの失敗も一時的なものとして扱い、ショートメッセージを預かったままにします。HSS に伝えるのは IP-SM-GW です。TFA を返したあとで、配達がどう終わったかを Report-SM-Delivery-Status（RDR、S6c）で報告します（TS 23.204 6.5a の手順 17、TS 29.338 5.2.3）。報告の `SM-Delivery-Cause` は、次の表で決まります。

[internal/ipsmgw/sgd.go](../../../internal/ipsmgw/sgd.go)

```go
var reportedCauses = map[Outcome]sgd.SMDeliveryCause{
	Delivered:              sgd.SMDeliveryCauseSuccessfulTransfer,
	AbsentSubscriber:       sgd.SMDeliveryCauseAbsentUser,
	UnidentifiedSubscriber: sgd.SMDeliveryCauseAbsentUser,
	MemoryCapacityExceeded: sgd.SMDeliveryCauseUEMemoryCapacityExceeded,
}
```

TS 29.338 の理由は、メモリ不足、不在、届いたことの 3 つです（5.3.3.19）。IMS が知らない利用者（404 か 604）も、不在として報告します。TS 23.040 は、不在の加入者となる理由の 1 つに unidentified subscriber を挙げ（3.3.2 の Table 1）、TS 29.338 5.2.3.3 は IP-SM-GW にそれも報告させるからです。話中、プロトコルの誤り、System Failure は報告しません。ショートメッセージは SC の再送だけを待ちます。IP-SM-GW は HSS に尋ねないので（前の節）、HSS が SC のアドレスをもう持っているかを知りません。そのため、こうした結果はそのたびに報告します。報告するのは次の関数です。

[internal/ipsmgw/sgd.go](../../../internal/ipsmgw/sgd.go)

```go
func (g *IPSMGW) afterDelivery(ctx context.Context, message *diam.Message, sub RegSubscription, scAddress string, outcome Outcome, log *slog.Logger) {
	cause, ok := reportedCauses[outcome]
	if !ok {
		return
	}
	if cause == sgd.SMDeliveryCauseAbsentUser {
		g.setNotReachable(ctx, sub, log)
	}
	g.afterAnswer(message, func() { g.reportDeliveryOf(context.Background(), sub, scAddress, cause, log) })
}
```

不在のときは、IP-SM-GW は TFA の前に自分の UNRI を立てます。報告は TFA を書き終えるまで待つので（`afterAnswer`）、キャプチャでは TFA のあとに RDR が来ます。

IP-SM-GW が経路の問い合わせに応答したあと、TFR が来る前に、UE 2 の登録が終わることもあります。TFR の MT Correlation ID は IP-SM-GW が知っている利用者に払い出したもので、保存先には問い合わせの MSISDN も一緒に置いてあります。そこで IP-SM-GW は、知っている IMSI の UE に届かないときの serving node と同じく DIAMETER_ERROR_ABSENT_USER で応答し（TS 29.338 6.2.2.2）、その MSISDN で不在を報告します。この報告が無ければ、SC の報告を無視する HSS は、知らせる SC を持ちません。IP-SM-GW が ID を払い出したことのない IMSI には、今までどおり DIAMETER_ERROR_USER_UNKNOWN を返します。`internal/ipsmgw/routing_test.go` の `TestAnMTCorrelationIDOfAUserWhoDeregisteredSince` が両方を確かめています。

TFA と報告への応答のあいだに、UE 2 が戻ってくることもあります。その要求は IP-SM-GW の UNRI を取って Ready-For-SM を送りますが、HSS の MWD にはまだ SC がありません。そのあとに着いた報告が、HSS の UNRI を立てます。そこで IP-SM-GW は、報告に応答が返ったら自分の UNRI を見ます（`internal/ipsmgw/sgd.go` の `reachableMeanwhile`）。印が無くなっていれば、UE_PRESENT の Ready-For-SM をもう一度 HSS に送り、HSS は UNRI を落として SC に知らせます（TS 23.204 6.5b の手順 2）。`internal/ipsmgw/sgd_test.go` の `TestTheUEComesBackWhileItsAbsenceIsReported` が、報告の途中で印を取り、この知らせが出ること、印が残っていれば何も出ないことを確かめています。

SC も、SMS-GMSC として同じ失敗を自分の RDR で報告します（TS 29.338 5.2.3.2）。IP-SM-GW を通る配達では、HSS は SMS-GMSC の代わりに IP-SM-GW から報告を受け、SMS-GMSC の報告の中身は無視します（TS 23.204 6.5 の手順 8、6.5a の手順 19、5.3.2）。そうした報告には IP-SM-GW-SM-Delivery-Outcome が入っています。それでも報告には応答します。知っている利用者なら成功、知らない利用者なら DIAMETER_ERROR_USER_UNKNOWN です（TS 29.338 5.2.3.4）。MME か SMSF だけを通った配達についての SMS-GMSC の報告は、代わりに報告する IP-SM-GW がいないので、HSS はその報告に従います。この構成では、そうした配達は起きません。どのノードの報告かは、報告に書かれた Origin-Host ではなく、報告を送ってきた相手で見分けます。この網のように IP-SM-GW が HSS に直接つながっているから見分けられるので、あいだに Diameter のエージェントがあれば、相手はエージェントになります。

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
	if r.SMDeliveryOutcome.IPSMGWSMDeliveryOutcome != nil &&
		!h.fromIPSMGWOfRealm(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), r.OriginRealm, u) {
		log.Info("delivery status report of an SMS-GMSC: the HSS ignores what it says, since the IP-SM-GW reports itself")
		return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterSuccess)}
	}
```

![不在の TFA のあと、IP-SM-GW の ABSENT_USER の RDR で HSS が SC を MWD に入れる。同じ失敗の SC の RDR は RDA を受け、何も変えない](figures/06-sms.absent.ignored.svg)

`fromIPSMGWOfRealm` は、利用者が登録している IP-SM-GW の報告と、この HSS につながっていて同じ realm にある、ほかの IP-SM-GW の報告を受けます。SMS over IP を持たずに登録した UE のように、IP-SM-GW との登録が外れた利用者について、IP-SM-GW が報告することがあるからです。HSS は、IP-SM-GW の報告を次の関数で記録します。

[internal/hss/store.go](../../../internal/hss/store.go)

```go
func (s *Subscriber) addMessageWaiting(scAddress string, cause DeliveryFailure) bool {
	switch cause {
	case MemoryCapacityExceeded:
		s.MCEF, s.UNRI = true, false
	default:
		s.UNRI = true
	}
	if slices.Contains(s.MessageWaitingData, scAddress) {
		return true
	}
	if len(s.MessageWaitingData) >= maxMessageWaitingData {
		return false
	}
	s.MessageWaitingData = append(s.MessageWaitingData, scAddress)
	return true
}
```

SC のアドレスを MWD に入れ、理由に応じて印を立てます。不在なら UNRI を立てます。メモリ不足なら MCEF を立て、UNRI は落とします。UE には届いており、入れる場所が無いだけだからです。MWD が一杯なら、SC のアドレスは入らず、SC は自分の再送だけに頼ります。

![IP-SM-GW が不在を報告したあと、HSS は UNRI と MWD の SC のアドレスを持ち、SRA に serving node を入れない](figures/06-sms.absent.hold.svg)

印の違いは、そのあとの SRR への応答に出ます。UNRI が立っているあいだ、前の節の `servingNode` は配達先を返しません。SC をまた失敗する IP-SM-GW へ向かわせないためです。MCEF のときは UNRI が落ちているので配達先があり、HSS は問い合わせを IP-SM-GW に回します。その応答に MWD-Status は無いので、SC は MCEF が立っていることを知りません。

`internal/hss/s6c_test.go` の `TestReportSMDeliveryStatusKeepsTheSCAddress` は、IP-SM-GW の不在の RDR で SC のアドレスと UNRI が、メモリ不足の RDR で MCEF が残り、UNRI が落ちることを確かめています。同じファイルの `TestReportSMDeliveryStatusOfTheSMSGMSCChangesNothing` は、SC の RDR が 2001 を受け、何も変えないことを確かめています。Origin-Host に IP-SM-GW の名前を書いた RDR も同じです。`TestReportSMDeliveryStatusOfTheSMSGMSCForAnotherNodeIsKept` は、MME か SMSF についての報告には今までどおり従うことを確かめています。`internal/ipsmgw/sgd_test.go` の `TestMTForwardShortMessageFailures` は、UE やその網の応答ごとに、TFA の結果、IP-SM-GW の UNRI、報告の理由を確かめています。`internal/smsc/smsc_test.go` の `TestDeliveryFailures` は、TFA の結果ごとに、SC がショートメッセージを預かって再送するか、捨てて status report を出すかを確かめています。`internal/hss/s6c_test.go` の `TestSendRoutingInfoLeavesOutANodeMarkedNotReachable` は、不在の報告のあとの SRR が 5550 になり、利用者が登録し直すと配達先が戻ることを確かめています。

### 戻ったことの知らせと送り直し

SC は、預かったショートメッセージを、HSS からの知らせ（Alert-Service-Centre、ALR、S6c）を受けてすぐ送り直します（TS 29.338 5.2.2、TS 23.040 3.2.6）。HSS が知らせるきっかけは、利用者が受け取れるようになったという IP-SM-GW からの知らせです。

UE が戻ったことは、UE 2 から何かが IP-SM-GW に届けば分かります。中身は何でもかまいません。UE 2 自身のショートメッセージでも、再登録の第三者 REGISTER でもよいです（TS 23.204 6.5b）。IP-SM-GW は、自分の UNRI が立っていればそれを落とし、HSS に知らせます。登録していなかった加入者 3 のように、IP-SM-GW がまだ HSS に自分を書いていなかった利用者では、登録のときの PUR そのものが知らせになり、HSS は待っている SC に知らせます（TS 23.040 3.2.6。`internal/hss/s6c_test.go` の `TestRegistrationAlertsTheServiceCentre`）。メモリの場合は、UE 2 が空きのできたことを RP-SMMA で知らせます（TS 24.011 7.3.2、TS 23.204 6.6）。

この知らせを、実際の網は MAP の READY_FOR_SM で運びます。S6c にも Sh にもこの知らせのコマンドが無く、このプロジェクトは MAP を話さないので、IP-SM-GW は S6c に独自のコマンド Ready-For-SM（コマンドコード 16777214、RFC 6733 が実験用に取ってある値）を送ります。理由は `Alert-Reason` で示し、UE_PRESENT か UE_MEMORY_AVAILABLE です。HSS は次の関数で、印を落とし、SC に知らせるかを決めます。

[internal/hss/store.go](../../../internal/hss/store.go)

```go
func (s *Subscriber) readyForShortMessages(reason sgd.AlertReason) bool {
	switch reason {
	case sgd.AlertReasonUEPresent:
		// Item 2c: the UE is reachable over IP again, so UNRI goes. While
		// MCEF is set the service centres wait for free memory instead.
		s.UNRI = false
		return len(s.MessageWaitingData) > 0 && !s.MCEF
	case sgd.AlertReasonUEMemoryAvailable:
		// Item 2f alerts the service centres when the UE has memory
		// again, and clears UNRI, since a UE that says so is reachable.
		// MCEF goes too: TS 23.040 3.2.8 Case 1 has the HLR clear it on
		// the MS Memory Capacity Available message, together with UNRI
		// for a UE reachable via the IP-SM-GW.
		s.MCEF, s.UNRI = false, false
		return len(s.MessageWaitingData) > 0
	}
	return false
}
```

UE_PRESENT は UNRI を落とします。ただし MCEF が立っているあいだは知らせません。UE がいても、メモリの空きを待っている SC には役に立たないからです。UE_MEMORY_AVAILABLE は MCEF と UNRI の両方を落とします。どちらの場合も、MWD に SC が残っていれば、HSS はその SC に ALR を送ります。`internal/hss/s6c_test.go` の `TestReadyForShortMessages` が、印と MWD の組み合わせごとに、この結果を確かめています。

![IP-SM-GW が Alert-Reason が UE_PRESENT の Ready-For-SM を HSS に送り、HSS が応答して ALR で SC に知らせる](figures/06-sms.alert.alert.svg)

知らせを受けた SC は、その番号の待ち行列を、再送の間隔を待たずに配達に回します。今度の SRR は IP-SM-GW に回り、配達は [SC が配達するまで](#sc-が配達するまでdelivery-report-と-tfa) と同じように進みます。

メモリの知らせには、もう 1 つの条件があります。IP-SM-GW は RP-SMMA を運んだ MESSAGE にすぐ 202 を返しますが、RP-SMMA への RP-ACK は、HSS が Ready-For-SM に成功で応答してから別の MESSAGE で送ります（`internal/ipsmgw/message.go` の `memoryAvailable`）。届いていない知らせを、届いたと UE に伝えないためです。HSS が応答しなかったときは RP-Cause 38（network out of order）の RP-ERROR を返し、UE は知らせを、まだ送るべきものとして持ち続けます（TS 23.040 11.2）。`internal/ipsmgw/ipsmgw_test.go` の `TestMemoryAvailableThatTheHSSRefuses` が、HSS の応答ごとに RP-ERROR の RP-Cause を確かめています。

![HSS が Ready-For-SM に応答したあとで、IP-SM-GW が RP-SMMA への RP-ACK を入れた MESSAGE を UE 2 へ送る](figures/06-sms.memory-back.ack.svg)

`internal/ipsmgw/chain_test.go` の 3 つの試験が、IP-SM-GW、SC、HSS を本物の Diameter の接続でつないで、この流れを確かめています。`TestAbsentUserIsAlertedThroughTheServiceCentre` は 480 のあとに UE 自身の MESSAGE で、`TestAbsentUserWhoRegistersAgainIsAlertedThroughTheServiceCentre` は再登録だけで、`TestMemoryFullIsAlertedThroughTheServiceCentre` は RP-SMMA で、HSS の MWD と印が空になり、預かったショートメッセージが UE に届くことを確かめています。

### 知らせが無いときの再送と、印の後始末

SC は、知らせとは別に、自分で再送もします。再送の間隔は運用者が決めることで（TS 23.040 3.2.7 NOTE 5）、この構成では `deploy/compose/sc.yaml` の `retry_delays` で 1 時間です。ショートメッセージを届けるのは、ふつうは知らせのほうです。再送は、知らせが届かなかったときの備えです。

再送が意味を持つのは、たとえば RP-SMMA が途中で失われたときです。UE 2 にはメモリの空きがあるのに、HSS では MCEF が立ったままになります。MCEF が立っているあいだは、UE 2 が登録し直しても知らせは出ません。再送の SRR を HSS は IP-SM-GW に回し、その応答に MWD-Status は無く、配達は成功します。HSS に伝えるのは、IP-SM-GW の報告です。

ショートメッセージを届けられた TFR のたびに、[受信者が受け取れないとき](#受信者が受け取れないとき)の `afterDelivery` が、TFA を返したあとで、IP-SM-GW-SM-Delivery-Outcome の `SM-Delivery-Cause` が SUCCESSFUL_TRANSFER の RDR を HSS に送ります（TS 23.204 6.5 の手順 7。HSS が IP-SM-GW から報告を受けることは 5.3.2）。HSS がこの利用者に印を立てているかを知らないので、届けられたたびに報告します。HSS は UNRI と MCEF を落とし、SC のアドレスを MWD から消します。MWD にほかの SC が残っていれば、それらの SC に ALR で知らせます（TS 23.040 3.2.6 の項目 2g と 2h、`internal/hss/store.go` の `shortMessageDelivered`）。この報告が無ければ、MCEF は立ったままになり、あとで UE 2 が届かなくなって戻っても、誰にも知らせが行きません。`internal/ipsmgw/chain_test.go` の `TestARetryAfterAFullMemoryClearsTheFlag` が、再送の間隔を 1 秒にして、この報告で MCEF と MWD が空になることを確かめています。

SC も、SRA の MWD-Status に印が見えたときは配達を報告します（TS 23.040 10.1 の operation 3。`internal/smsc/deliver.go` の `reportDelivered`）。この網では、配達先を返す SRA は HSS に尋ねない IP-SM-GW から来るので、SC がそのような MWD-Status を見ることはありません。SC が報告しても、配達に失敗したときの SC の報告と同じく、HSS はその中身を無視します。

![再送の配達のあとに IP-SM-GW が SUCCESSFUL_TRANSFER の RDR で配達を報告し、HSS が MCEF を落として SC のアドレスを MWD から消す](figures/06-sms.retry.clear.svg)

## 届いたかどうかを、送信者はいつ何で知るのか

送信者が SMS-SUBMIT の TP-SRR で status report を頼んでいれば、SC はショートメッセージの扱いが決まったときに SMS-STATUS-REPORT を作ります。受信者に届いたとき、送り直しても届かないと決めたとき、有効期間が過ぎたときです。status report はふつうのショートメッセージと同じ経路で送信者に届き、送信者はそれを自分が送ったショートメッセージと照らし合わせます。頼んでいなければ、送信者が知るのは submit report までです。

### status report が送信者に届くまで

TFA が 2001 で返ると、SC はショートメッセージを待ち行列から外します。送信者が SMS-SUBMIT の TP-SRR で頼んでいれば、SC は SMS-STATUS-REPORT を作り、送信者の番号の待ち行列に入れます。そのあとは、ふつうのショートメッセージと同じです。SC は送信者について SRR を送り、UE 1 を受け持つ IP-SM-GW へ TFR を送り、IP-SM-GW が 5 通目の MESSAGE で UE 1 に届けます（TS 24.341 5.3.3.4.4）。

![IP-SM-GW が status report を UE 1 の tel URI に宛てて送り、I-CSCF が LIR で UE 1 の S-CSCF を探して UE 1 に届ける。TP-ST は 0x00](figures/06-sms.status-report.send.svg)

status report には、SMS-SUBMIT の TP-MR、受信者の番号 TP-RA、SC が受け取った時刻 TP-SCTS が入ります。TP-ST の 0x00 は、受信者が受け取ったことを示します（TS 23.040 9.2.3.15）。UE 1 は、どのショートメッセージの報告かを次の関数で決めます。

[internal/ue/sms.go](../../../internal/ue/sms.go)

```go
func statusReportIsFor(s SentSMS, r sms.StatusReport) bool {
	if !s.StatusReportRequested || s.MessageReference != r.MessageReference {
		return false
	}
	if r.RecipientAddress.TypeOfNumber != sms.TONInternational || r.RecipientAddress.String() != s.To {
		return false
	}
	return s.ServiceCentreTimeStamp == nil || s.ServiceCentreTimeStamp.Equal(r.ServiceCentreTimeStamp)
}
```

TP-MR は 8 ビットで一周するので、TP-MR だけでは、遅れて届いた古い報告が新しいショートメッセージの結果に見えることがあります。そこで UE は TP-RA と、submit report で受け取っていれば TP-SCTS も比べます。3 つが合うショートメッセージが 1 つだけのときに、報告を記録します。UE 1 はそのあと、6 通目の delivery report で status report を受け取ったことを伝えます（TS 24.341 5.3.1.3）。

`internal/smsc/smsc_test.go` の `TestStatusReport` が、SC が status report に SMS-SUBMIT の TP-MR、TP-DA、受け取った時刻を入れることを確かめています。`internal/ipsmgw/network_test.go` の `TestShortMessageThroughTheIMS` は、登録から status report までの 6 通を、`deploy/compose` の iFC を使う S-CSCF を通して確かめています。

SC が送り直しても届かないと決めた失敗でも、送信者が頼んでいれば status report が届きます。SC はショートメッセージを待ち行列から消し、TP-ST が `Not obtainable`（0x43）の status report を作ります。0x43 は、送り直さない失敗を示す値です（TS 23.040 9.2.3.15）。`internal/smsc/smsc_test.go` の `TestDeliveryFailures` では、TFA が DIAMETER_ERROR_ILLEGAL_USER か DIAMETER_ERROR_ILLEGAL_EQUIPMENT のときがこれに当たり、この status report が送信者に向かいます。ほかの結果では、SC はショートメッセージを預かって送り直します。

### 有効期間が過ぎたとき

SC がショートメッセージに責任を持つのは、有効期間が切れるまでです（TS 23.040 6.1）。SMS-SUBMIT が TP-VP で有効期間を求めていなければ、SC は既定の 72 時間だけ預かります。この実装の UE は有効期間を求めないので、どのショートメッセージも 72 時間です。

SC は、待ち行列を配達に回すたびに、まず期限を見ます。

[internal/smsc/deliver.go](../../../internal/smsc/deliver.go)

```go
	for _, m := range queue {
		if now.Before(m.Expires) {
			live = append(live, m)
			continue
		}
		if err := c.store.Remove(ctx, l, m.ID); err != nil {
			log.Warn("cannot discard a message", "message_id", m.ID, "error", err.Error())
			return false
		}
		// TS 23.040 6.1: the SC is responsible for the message only
		// until its validity period ends.
		log.Info("short message discarded: its validity period ended", "message_id", m.ID, "expires", m.Expires)
		c.reportStatus(ctx, m, statusValidityPeriodExpired, now)
	}
```

期限の過ぎたショートメッセージは待ち行列から消し、送信者が頼んでいれば status report を作ります。そのときの TP-ST は `SM Validity Period Expired`（0x46）で、送り直さない失敗を示します（TS 23.040 9.2.3.15）。`internal/smsc/smsc_test.go` の `TestValidityPeriodExpires` は、有効期間を 5 分にしたショートメッセージが受信者に届かないまま、期限ちょうどに status report が出て、そのあとは何も送られないことを確かめています。

そのため、登録していない加入者 3 に宛てたショートメッセージの送信者は、submit report の RP-ACK のあと、しばらく何も受け取りません。status report が来るのは、加入者 3 が登録して配達されたときか、72 時間が過ぎたときです。

## 条件と結果のまとめ

| 条件 | 判断 | 状態 | 結果 |
| --- | --- | --- | --- |
| 登録済みの UE が、Content-Type が `application/vnd.3gpp.sms` の MESSAGE を送る | S-CSCF の `TriggerPoint.matches` が優先度 1 に一致 | なし | Route の先頭に IP-SM-GW を入れて送る |
| IP-SM-GW が UE に宛てて MESSAGE を送る | 着信側の MESSAGE に一致する条件が無い | なし | AS を呼ばず、利用者の連絡先へ進む |
| UE が送る MESSAGE に IP-SM-GW が応答しない | 優先度 1 の DefaultHandling（SESSION_TERMINATED） | なし | S-CSCF が MESSAGE を終え、UE は失敗の応答を受ける |
| In-Reply-To の無い MESSAGE が IP-SM-GW に届く | IP-SM-GW の `message` | なし | ボディを読む前に 202 |
| ボディを RP として読めない | `refuseUndecodable` | なし | 202 のあと、RP-Cause 96 の RP-ERROR を別の MESSAGE で返す |
| IP-SM-GW が SC に尋ねられない | IP-SM-GW の `submit` | なし | RP-Cause 41 の RP-ERROR の submit report |
| 受信者の番号を持つ利用者がいない | SC の `checkRecipient` が SRA の DIAMETER_ERROR_USER_UNKNOWN を読む | SC は預からない | OFA で断る。submit report は RP-Cause 1、TP-FCS 0xC3 の RP-ERROR |
| 受信者の番号を持つ利用者がいる | `checkRecipient` | SC が TP-SCTS を付けて待ち行列に入れる | OFA に SMS-SUBMIT-REPORT。submit report は RP-ACK |
| UE の active の連絡先に `+g.3gpp.smsip` がある | IP-SM-GW の `takesShortMessages` が真 | IP-SM-GW が IMSI を保存し、PUR で HSS に自分の番号を書く | 待っている SC があれば、HSS がその SC に知らせる |
| 連絡先に機能タグが無い | `takesShortMessages` が偽 | HSS にその利用者の IP-SM-GW が無い | SC の問い合わせに配達先が返らない |
| SMS-GMSC の SRR で、利用者に配達先がある | HSS の `servingNode` と `routeToServingNode` | なし | 問い合わせを IP-SM-GW に回す。IP-SM-GW が自分のアドレスと MT Correlation ID で応答する |
| 登録した IP-SM-GW がつながっていないか、DIAMETER_TOO_BUSY を返す | HSS の `forwardToIPSMGW` | なし | 同じ realm のほかの IP-SM-GW に回す。どれも DIAMETER_TOO_BUSY なら最後のその応答を返す。つながった台が無いか、回した先が応答しなければ DIAMETER_UNABLE_TO_DELIVER |
| SMS-GMSC の SRR で、利用者に配達先が無い（PUR が無いか、UNRI が立っている） | `servingNode` が配達先を返さない | HSS が SC のアドレスを MWD に入れ、UNRI を立てる | SRA は 5550。SC は TFR を送らずに預かる |
| UE 2 に宛てた MESSAGE が 480 を受ける | IP-SM-GW の `failedMessageOutcomes` | IP-SM-GW の UNRI。ABSENT_USER の RDR で HSS の MWD と UNRI | TFA は 5550。SC は預かる |
| delivery report が RP-Cause 22 の RP-ERROR | IP-SM-GW が delivery report の RP を読む | UE_MEMORY_CAPACITY_EXCEEDED の RDR で HSS の MWD と MCEF。UNRI は落とす | TFA は 5555 と MEMORY_CAPACITY_EXCEEDED。SC は預かる |
| delivery report が RP-ACK | 同上 | SUCCESSFUL_TRANSFER の RDR で、HSS が UNRI と MCEF を落とし、MWD から SC を消す。ほかの SC が残っていれば ALR で知らせる | TFA は 2001。SC は待ち行列から外す |
| IP-SM-GW を通る配達について、SMS-GMSC が RDR を送る | HSS の `fromIPSMGWOfRealm` が偽 | 変えない | RDA は成功 |
| IP-SM-GW が UE_PRESENT の Ready-For-SM を送る | HSS の `readyForShortMessages` | UNRI を落とす | MWD に SC があり、MCEF が無ければ ALR |
| IP-SM-GW が UE_MEMORY_AVAILABLE の Ready-For-SM を送る | 同上 | MCEF と UNRI を落とす | MWD に SC があれば ALR。IP-SM-GW は RP-SMMA に RP-ACK を返す |
| HSS が Ready-For-SM に応答しない | IP-SM-GW の `memoryAvailable` | UE は知らせを、まだ送るべきものとして持ち続ける | RP-Cause 38 の RP-ERROR |
| 知らせが来ない | SC の再送の間隔（`retry_delays`） | なし | 1 時間ごとに配達を試す |
| TFA が 2001 で、送信者が status report を頼んでいた | SC | 送信者の番号の待ち行列に status report を入れる | TP-ST 0x00 の status report |
| 送り直しても届かない失敗の TFA（DIAMETER_ERROR_ILLEGAL_USER など） | SC | ショートメッセージを捨てる | TP-ST 0x43 の status report |
| 有効期間が過ぎた | SC の配達のループ | 待ち行列から消す | TP-ST 0x46 の status report。そのあとは送らない |
| status report の TP-MR、TP-RA、TP-SCTS が送ったショートメッセージの 1 つに合う | UE の `statusReportIsFor` | 報告を記録する | delivery report を返す |

## 標準が決めていることと、この実装が選んだこと

| 項目 | 標準 | この実装 |
| --- | --- | --- |
| ショートメッセージを受け取るノードと配達するノード | SMS-IWMSC と SMS-GMSC を 1 つのノードにまとめてよい（TS 23.040 4.1） | 1 つの SC が兼ねる |
| SMS-IWMSC が受け付ける前の問い合わせ | 任意（TS 23.040 8.2.2） | SRR を送り、HSS が知らない番号を断る |
| AS が応答しないときの扱い | iFC の DefaultHandling で運用者が選ぶ | 登録の条件は SESSION_CONTINUED、MESSAGE の条件は SESSION_TERMINATED |
| IP-SM-GW が経路の問い合わせに応答する前に HSS に尋ねるか | TS 23.204 6.4 の手順 3b と TS 29.338 5.2.1.4 はいつも尋ねる。TS 24.341 5.3.3.3 は知らない利用者のときだけ尋ねる | TS 24.341 5.3.3.3 に従う |
| 配達先の無い利用者に立てる印 | CS と PS のドメインの HSS は MNRF か MNRG を立てる（TS 29.338 5.2.1.3） | UNRI で代える |
| UE が受け取れるようになったことの知らせ | 実際の網は MAP の READY_FOR_SM で運ぶ。S6c と Sh にはこの知らせのコマンドが無い | S6c に独自のコマンド Ready-For-SM（コマンドコード 16777214）を送る |
| delivery report を待つ時間 | 網の側が RP-ACK を待つ時間 | Timer F（32 秒）の 2 倍の 64 秒 |
| 再送の間隔 | 運用者が決める（TS 23.040 3.2.7 NOTE 5） | 1 時間（`deploy/compose/sc.yaml` の `retry_delays`） |
| 有効期間 | SMS-SUBMIT の TP-VP で求める | UE は求めない。SC の既定の 72 時間 |

この章の電話番号は、北米番号計画が架空の用途に取ってある範囲から選んだ説明のための例です。

## 再送と重複の扱い

ここまでの説明では、要求への応答が必ず返るものとしてきました。実際には、OFR や TFR の応答が失われ、送り手が送り直すことがあります。送り直した要求が別の台に届いたとき、同じショートメッセージを 2 度預からないこと、2 度届けないことを、何で見分け、どこまで保証するかは、[SMS の再送と重複](design-sms-duplicates.md) で扱います。

## ボディを読む（1 通目の MESSAGE）

1 通目の MESSAGE のボディは 47 オクテットです。手順書が示す、UE シミュレータが `internal/sms` で作った並びです。

```text
00 00 00 07 91 21 20 55 05 01 f0 23 21 00 0b 91 21 20 55 05 01 f2 00 00 19 c8 32 9b fd 06 55 8b 2d 21 0b
44 47 a7 e7 a0 f4 1c 54 2d b6 82 2e
```

最初の 12 オクテットが RP-DATA です（TS 24.011 7.3.1.2、8.2）。

| オクテット | フィールド | 意味 |
| --- | --- | --- |
| `00` | RP-MTI | 下位 3 ビットが 0。端末から網への RP-DATA |
| `00` | RP-MR | 0。応答となる RP-ACK や RP-ERROR は同じ値を持つ |
| `00` | RP-OA の長さ | 0。端末からの RP-DATA では発信元のアドレスは空 |
| `07` | RP-DA の長さ | このあとに 7 オクテット続く |
| `91` | アドレスの種別 | 国際番号で、番号計画は E.164 |
| `21 20 55 05 01 f0` | RP-DA の数字 | 1 オクテットに 2 桁で、下位の半分が先。余りは `f`。1 2 0 2 5 5 5 0 1 0 0 で、SC の `+12025550100` |
| `23` | RP-User-Data の長さ | このあとに 35 オクテット続く。これが TPDU |

残りの 35 オクテットが SMS-SUBMIT です（TS 23.040 9.2.2.2、9.2.3）。

| オクテット | フィールド | 意味 |
| --- | --- | --- |
| `21` | 1 オクテット目 | `0010 0001`。TP-MTI が 01 で SMS-SUBMIT、TP-VPF が 00 で有効期間なし、TP-SRR が 1 で status report を頼む |
| `00` | TP-MR | 0。status report はこの値を繰り返す |
| `0b` | TP-DA の長さ | 11 桁 |
| `91` | アドレスの種別 | 国際番号で E.164 |
| `21 20 55 05 01 f2` | TP-DA の数字 | 受信者の `+12025550102` |
| `00` | TP-PID | 0。ふつうのショートメッセージ |
| `00` | TP-DCS | 0。GSM 7 ビットの既定のアルファベット |
| `19` | TP-UDL | 25 セプテット。25 文字 |
| `c8 32 9b fd ... b6 82 2e` | TP-UD | 22 オクテットに詰めた本文 |

同じ 11 桁の番号でも、RP-DA の長さは 7、TP-DA の長さは 11 です。RP は長さのあとに続くオクテットの数を、アドレスの種別も含めて数え、TP は桁の数を数えるからです。TP-MTI の 01 は、端末からなら SMS-SUBMIT、網からなら SMS-SUBMIT-REPORT です。どちらなのかは、包んでいる RP のメッセージの向きで決まります。

本文の 7 ビットの文字（セプテット）は、下位のビットから順にオクテットへ詰めます（TS 23.038 6.1.2.1.1）。最初の 2 オクテットは次のようになります。

```text
H = 100 1000, e = 110 0101, l = 110 1100
octet 1: lowest bit of 'e' (1), then 'H' (1001000)            = 1100 1000 = c8
octet 2: lowest 2 bits of 'l' (00), then rest of 'e' (110010) = 0011 0010 = 32
```

25 セプテットは 175 ビットなので、22 オクテットに収まります。この並びは、本文からこの規則で計算した値と一致します。日本語のように既定のアルファベットに無い文字を含む本文は UCS2 で送り、TP-DCS は `08` になり、1 文字が 2 オクテットになり、TP-UDL はオクテットの数を数えます。手順書の例では、`こんにちは、UE-A さん` の TP-UDL は `1a`（26 オクテット）です。

## 試験で確かめていること

この章の動きは、次のコードと試験に照らして確かめたものです。どの試験も、このリポジトリの Go の試験として通ることを確かめています。

- `internal/ipsmgw/chain_test.go` の `TestShortMessageThroughTheServiceCentre`。UE の MESSAGE が SGd で SC に届き、SC が HSS に尋ねて IP-SM-GW に戻し、submit report が RP-ACK で、delivery report で配達が終わり、HSS に待っている SC が残らないことを確かめています。この試験の S-CSCF と UE は試験の相手役で、IP-SM-GW、SC、HSS は本物です。
- 同じファイルの `TestAbsentUserIsAlertedThroughTheServiceCentre`、`TestAbsentUserWhoRegistersAgainIsAlertedThroughTheServiceCentre`、`TestMemoryFullIsAlertedThroughTheServiceCentre`、`TestARetryAfterAFullMemoryClearsTheFlag`。預かり、印、知らせ、送り直し、再送のあとの IP-SM-GW の報告です。
- `internal/ipsmgw/network_test.go` の `TestShortMessageThroughTheIMS`、`TestShortMessagesThatFail`、`TestRegistrationWithoutTheFeatureTag`、`TestDeliveryReportThroughAnotherIPSMGW`。S-CSCF、IP-SM-GW、HSS を 1 つのプロセスで動かす試験です。SC の代わりに、試験が結果を受け取る相手役を置いています。そのため、この試験の SC の動きを、`sc` のノードの動きとしては読めません。
- `internal/ipsmgw/sgd_test.go` の `TestMTForwardShortMessage`、`TestMTForwardShortMessageFailures`、`TestTheUEComesBackWhileItsAbsenceIsReported`、`internal/ipsmgw/routing_test.go` の `TestARoutingInfoQueryIsAnsweredWithAnMTCorrelationID`、`TestARoutingInfoQueryForAUserTheIPSMGWDoesNotKnow`、`TestAnMTCorrelationIDOfAUserWhoDeregisteredSince`、`internal/ipsmgw/regevent_test.go` の `TestContactWithoutTheFeatureTag`、`internal/ipsmgw/ipsmgw_test.go` の `TestMemoryAvailableThatTheHSSRefuses`。
- `internal/smsc/smsc_test.go` の `TestRefusals`、`TestStatusReport`、`TestDeliveryFailures`、`TestValidityPeriodExpires`。SC の判断を、相手のノードを試験の相手役にして確かめています。
- `internal/hss/s6c_test.go` の `TestSendRoutingInfoIsForwardedToTheRegisteredIPSMGW`、`TestSendRoutingInfoOfTheIPSMGWIsNotForwarded`、`TestSendRoutingInfoGoesToAnotherInstanceOfTheIPSMGW`、`TestSendRoutingInfoLeavesAnIPSMGWThatIsTooBusy`、`TestSendRoutingInfoWithNoIPSMGWConnected`、`TestSendRoutingInfoThatLoops`、`TestSendRoutingInfoThatNamesTheIPSMGWFromAnotherPeerIsForwarded`、`TestReportSMDeliveryStatusKeepsTheSCAddress`、`TestReportSMDeliveryStatusOfTheSMSGMSCChangesNothing`、`TestReportSMDeliveryStatusOfTheSMSGMSCForAnotherNodeIsKept`、`TestSendRoutingInfoLeavesOutANodeMarkedNotReachable`、`TestReadyForShortMessages`、`TestRegistrationAlertsTheServiceCentre`。
- `internal/ifc/ifc_test.go` の `TestSMSCriteria`、`internal/ue/sms_ims_test.go` の `TestShortMessageThroughTheWholeIMS` と `TestShortMessageToAUEWithoutSMSOverIP`、`internal/ue/sms_test.go` の `TestASubmitReportBeforeTheResponseToTheSubmission`。

図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。ボディのオクテットは手順書のもので、本文と符号化の規則から計算した値と一致することを確かめています。

## 手順書とスライドで見る

実際のキャプチャで同じ流れを見たいときは、手順書の [ショートメッセージを送る](../../guide/ja/sms.md#ショートメッセージを送る) と [キャプチャを開く](../../guide/ja/sms.md#キャプチャを開く) に手順があります。受け取れない状態の作り方とそのシーケンス図は [UE が受け取れないとき（預かる、知らせる、送り直す）](../../guide/ja/sms.md#ue-が受け取れないとき預かる知らせる送り直す) に、ボディのすべてのフィールドと表示フィルタは [ボディを読む](../../guide/ja/sms.md#ボディを読む) にあります。ラボの UE のカードから送る方法は、ラボの手順書の [UE シミュレータを操作する](../../guide/ja/lab.md#ue-シミュレータを操作する) にあります。スライドでは [SMS のデッキ](../../../slides/decks/ja/06-sms.md) が、この章と同じ流れを 1 区間ずつ進みます。

次の中級の章では通話に戻り、MMTel AS が MRF に頼む音声を追います。[MRF の音声ガイダンス、呼び出し音、会議](mrf.md)
