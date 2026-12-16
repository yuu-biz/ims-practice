# 網間接続

別の事業者の利用者に電話をかけると、信号と音声はどこで自網を出て、相手網には何が届くのでしょうか。2 つの事業者の IMS 網は境界のノードだけでつながり、網の中のノードは相手網のノードに直接は届きません。境界のノードは、届いた要求を相手網への自分の要求として作り直し、事業者どうしの取り決めを当て、自網の構成を隠します。この章は、境界が受け持つこの責務から入ります。そのあとで責務ごとに、どの条件がどのノードの判断を変え、どの状態が残り、どんな応答や要求になるかを、仕様の条項と、判断する関数と試験で追います。

例は、網 A の UE A1 から網 B の UE B1 への通話です。そのあとで、ショートメッセージ、会議、IBCF の台の再起動を見ます。通話の INVITE、PRACK、ACK と、MMTel AS が B2BUA として通話を受け持つことは、[通話のトランザクション、ダイアログ、メディアの交渉](call-signaling.md) と [iFC と MMTel AS の付加サービス](mmtel.md) で説明しています。

## 境界が受け持つ責務

網のあいだのリンクにつながるのは、次の図のとおり境界のノードだけです。

![網 A と網 B のノードの地図。網のあいだにつながるのは、両方の網の IBCF、TrGW、DEA だけ](figures/10-interconnect.networks.border.svg)

IBCF は SIP を、TrGW はメディアを受け持ちます。Diameter Edge Agent（DEA）は、一方の網の SC が相手網の HSS にショートメッセージの届け先を問い合わせ、相手網の IP-SM-GW にそれを渡すための Diameter を中継します。通話もショートメッセージも、必ず境界を通ります。境界を越える要求について、各ノードが受け持つ責務は次のとおりです。

| 責務 | 受け持つノード | 判断する関数 | 詳しく追う節 |
| --- | --- | --- | --- |
| 網を出る要求を自網の IBCF へ送る | S-CSCF | `exitIBCF` | [番号が相手網のものだと分かるまで](#番号が相手網のものだと分かるまで) |
| 届いた要求を受け止め、相手網への自分の要求として作り直す | IBCF | `IBCF.prepare` | [IBCF-A が出口として要求を作り直す](#ibcf-a-が出口として要求を作り直す)、[網 B に入って UE B1 に届くまで](#網-b-に入って-ue-b1-に届くまで) |
| 事業者どうしの取り決めを当て、合わない要求を応答で断る | IBCF | `Border.ExitRequest`、`Border.EntryRequest`、`ScreenMethod`、`NormalizeNumber`、`FilterCodecs` | [取り決めが決めること](#取り決めが決めること)、[取り決めが食い違うと IBCF が断る](#取り決めが食い違うと-ibcf-が断る) |
| 取り決めの外にいる送り手からの要求を、応答せずに捨てる | IBCF | `IBCF.Screen` | [取り決めの外の送り手には応答しない](#取り決めの外の送り手には応答しない) |
| 呼のメディアを自網の TrGW に通す | IBCF と TrGW | `throughTrGW` | [メディアは 2 つの TrGW を通る](#メディアは-2-つの-trgw-を通る) |
| 網のあいだの Diameter を中継する | DEA | `Relay.relay`、`RoutingTable.Lookup` | [網をまたぐショートメッセージ](#網をまたぐショートメッセージ) |

番号が相手網のものだと分かるのは、S-CSCF が番号を ENUM で引いたときです。応答が相手網のドメインの SIP URI なら、S-CSCF はその要求を自網の IBCF へ送ります。そこから先の 3 つの責務を、通話の例で先に見ておきます。

### 境界で要求を作り直す

この実装の IBCF は B2BUA です。届いた要求はそこでいったん終わり、相手網へは IBCF 自身の新しい要求が出ていきます。

![網のあいだの INVITE は IBCF-A の要求で、Via も Contact も IBCF-A の外側の名前だけ](figures/10-interconnect.legs.hidden.svg)

そのため、網のあいだの INVITE には、網 A の中にあるノードの Via、Route、Record-Route、Contact が 1 つも入りません。Call-ID も IBCF が作ったものです。網 A の MMTel AS と 2 つの IBCF がそれぞれ新しいダイアログを始めるので、1 つの通話には 4 つのダイアログがあります。要求をプロキシとして通す IBCF のやり方も TS 24.229 5.10.4 にあり、その違いは [相手網に見えるもの](#相手網に見えるもの) で見ます。

### 取り決めが通すものを決める

IBCF が何を通すかは、事業者どうしの取り決め（相互接続プロファイル）が決めます。相手が信頼ドメインに入るか、どの任意のメソッドを認めるか（MESSAGE など）、番号をどの形で送るか、どのコーデックを受けるかです。IBCF は、相手網が受けないコーデックを SDP から外します。この構成の IBCF はコーデックの変換をしないので、音声のコーデックが 1 つも残らなければ、その通話は 488 で断られます。

2 つの事業者の取り決めが食い違うと、IBCF が 405、488、404 などの応答で断ります。取り決めを結んでいない送り手には、IBCF は何も応答しません。

### 網の構成を隠す

IBCF は呼のメディアを自網の TrGW に通し、それぞれの網に渡す SDP に、その網での TrGW のアドレスを書きます。

![どちらの端末も自分の網のアドレスへ RTP を送り、境界を越えるのは 2 つの TrGW のあいだの RTP だけ](figures/10-interconnect.media.ends.svg)

要求を作り直し、メディアを TrGW に通すことで、相手網に見えるのは、利用者の番号とドメインと、境界にあるノードの外側の名前とアドレスだけになります。網の中にあるノードのアドレスとホスト名、IMSI から作った識別子は見えません。番号とドメインは、相手網が折り返し電話をかけるために要るものです。Diameter を中継する DEA はトポロジーを秘匿しないので、Diameter に入ったノードの名前は相手網に届きます。これは [網をまたぐショートメッセージ](#網をまたぐショートメッセージ) の最後で見ます。

## この章で扱う構成

例は、`compose.yaml` の網に、`deploy/interconnect/compose.yaml` で 2 つ目の網と網のあいだのリンクを重ねた構成です。網 A は、ほかの章で使ってきた網です。網 B は、別の事業者が運用する 2 つ目の IMS で、同じイメージを別のドメイン、別の番号、別の加入者で動かします。網 B には、シナリオに要る最小限のノードしかありません。MMTel AS、EPC と PCRF、P-CSCF のメディア中継ノードはありません。

| | 網 A | 網 B |
| --- | --- | --- |
| ドメイン | `ims.mnc001.mcc001.3gppnetwork.org` | `ims.mnc002.mcc001.3gppnetwork.org` |
| 端末 | UE A1、172.28.0.100、`+1-202-555-0101` | UE B1、172.28.1.100、`+1-202-555-0151` |
| IBCF | 網の中は 172.28.0.90、網のあいだは 172.28.2.10 | 網の中は 172.28.1.90、網のあいだは 172.28.2.20 |
| TrGW | 網の中は 172.28.0.91、網のあいだは 172.28.2.11 | 網の中は 172.28.1.91、網のあいだは 172.28.2.21 |
| ショートメッセージの SC | `+12025550100`、172.28.0.71 | `+12025550150`、172.28.1.71 |
| DEA | 網の中は 172.28.0.92、網のあいだは 172.28.2.12 | 網の中は 172.28.1.92、網のあいだは 172.28.2.22 |

網のあいだのブリッジ（172.28.2.0/24）には、2 つの IBCF、2 つの TrGW、2 つの DEA しかつながっていません。網 A の中のノードは、網 B の中のノードに直接は届きません。キャプチャはブリッジごとに 1 つずつ、網 A、網のあいだ、網 B の 3 つです。番号は、北米番号計画が架空の番号に取ってある範囲のものです。

この章が引く仕様の版は、手順書と同じく TS 24.229 V20.1.0、TS 29.165 V20.0.0、TS 23.204 V19.1.0、TS 23.040 V20.0.0、TS 29.338 V19.3.0、TS 23.003 V20.1.0、GSMA IR.88 v28.0、TS 24.147 V19.0.0、RFC 3261、RFC 6733 です。

## 境界のノードと 4 つの参照点

TS 29.165 は、IMS 網どうしのあいだのインタフェースを II-NNI と呼びます。

![S-CSCF-A と IBCF-A のあいだの Mx、2 つの IBCF のあいだの Ici、2 つの TrGW のあいだの Izi、IBCF-A と TrGW-A のあいだの Ix](figures/10-interconnect.refpoints.ix.svg)

| 参照点 | どこの間か | この構成では |
| --- | --- | --- |
| Mx | CSCF と自網の IBCF | SIP。S-CSCF の設定 `ibcf` が IBCF を指す |
| Ici | 2 つの網の IBCF | 網のあいだの SIP。SDP 付きの INVITE は 1300 バイトを超えるので TCP で送る（RFC 3261 18.1.1） |
| Izi | 2 つの網の TrGW | 境界を越える RTP |
| Ix | IBCF と自網の TrGW | 標準では H.248（TS 29.238）。この実装では、P-CSCF がメディア中継ノードに使うのと同じ HTTP の制御 API |

II-NNI を作るのは、Ici と Izi の 2 つです（TS 29.165 5.1）。Mx と Ix は、1 つの網の中にある参照点です（TS 29.165 3.2）。TrGW は、ここでもメディア中継ノード（役割 `agw`）で、ターミネーション `core` が自網を、`access` が相手網の TrGW を向きます。IBCF は H.248 のコマンドの名前で TrGW を動かします。Add が呼のコンテキストを確保し、Modify がターミネーションにその側の宛先を伝え、Subtract が解放します。

## 番号が相手網のものだと分かるまで

UE A1 は、いつもの通話と同じように `tel:+12025550151` へ INVITE を送ります。INVITE は P-CSCF と S-CSCF を通り、発信側の iFC で MMTel AS を通ってから S-CSCF に戻ります。ここまでは、番号が別の網のものだと誰も知りません。

![S-CSCF-A が DNS-A に 1.5.1.0.5.5.5.2.0.2.1.e164.arpa の NAPTR を問い合わせ、網 B のドメインの SIP URI を受け取る](figures/10-interconnect.exit.enum.svg)

呼び出す AS が残っていないので、S-CSCF は番号を ENUM で変換します（TS 24.229 5.4.3.2 の手順 10）。網 A の DNS には、網 B の番号を引くためのゾーンがあり、次の応答が返ります。

```text
NAPTR 10 100 "u" "E2U+sip" "!^.*$!sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone!" .
```

結果は、網 B のドメインの SIP URI に、国際形式の番号と `user=phone` を入れたものです。どの non-roaming の II-NNI でも使える形です（TS 29.165 8.1）。レコードに書いてあるのは番号で、加入者のプライベートユーザ識別子ではありません。S-CSCF のコードでは、ENUM と IBCF の判断が続けて並んでいます。

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	if number, ok := s.globalNumber(out.RequestURI); ok {
		uri, err := s.resolver.ENUM(context.Background(), number, s.cfg.ENUMSuffix)
		if err != nil {
			log.Info("ENUM has no SIP URI for the number", "number", number, "error", err.Error())
			s.respond(st, 404, nil)
			return
		}
		log.Info("translated the number with ENUM", "number", number, "uri", uri)
		out.RequestURI = uri
	}
	// Steps 11 and 12: a destination in another network needs the
	// interconnect functions, and the home network hides its topology,
	// so the request goes through the IBCF, on top of Route.
	if ibcf, ok := s.exitIBCF(out); ok {
		log.Info("the destination is in another network, leaving through the IBCF", "request_uri", out.RequestURI, "ibcf", ibcf.String())
		out.Prepend("Route", sip.NameAddr{URI: ibcf.String()}.String())
	}
```

`globalNumber` は、Request-URI が tel URI なら、その番号を返します。SIP URI なら、自網のドメインで `user=phone` を持ち、番号が国際形式で、GRUU（`gr` パラメータの付いた URI）でないときだけ番号を返します。GRUU は利用者の 1 台の端末に届く URI なので、ENUM の結果に置き換えると、その端末ではなくパブリックユーザ識別子に宛てた要求になってしまうためです（RFC 5627 3.1）。ENUM に応答が無ければ、S-CSCF は 404 を返します。標準ではそうした呼は BGCF から IMS の外へ出ますが、この構成には BGCF が無いためです。

続く `exitIBCF` が、相互接続の機能が要る宛先かを決めます（手順 11、12）。S-CSCF に IBCF の設定があり、AS が自分の Route を入れておらず、Request-URI のホストがアドレスでも自網のドメインでもないときに、IBCF の URI を返します。S-CSCF はそれを Route の先頭に入れ、今までどおり Record-Route に自分を入れます（手順 13）。設定 `ibcf` が無ければ、S-CSCF は網 B のドメインに自分で送ろうとし、網のあいだに届く経路が無いので、どこにも届きません。

## 取り決めが決めること

網 A の網 B との取り決めは、`deploy/interconnect/profiles/network-b.yaml` にあります。このプロジェクトでは、これを相互接続プロファイルと呼びます。

[deploy/interconnect/profiles/network-b.yaml](../../../deploy/interconnect/profiles/network-b.yaml)

```yaml
name: network-b
# A number that leaves as a tel URI goes out as a SIP URI of this
# domain with user=phone (TS 29.165 8.1).
domain: ims.mnc002.mcc001.3gppnetwork.org
# The two operators have an interconnect agreement, so network B is in
# the trust domain (TS 24.229 4.4.1): P-Asserted-Identity and the
# other header fields of 4.4 cross the border.
trusted: true
# UDP first, as the SIP of TS 24.229 4.2A; a message longer than 1300
# bytes goes over TCP all the same (RFC 3261 18.1.1).
transports: [udp, tcp]
# The methods of TS 29.165 Table 6.1 that need an agreement. MESSAGE
# carries the short messages between the networks (Table 6.1.3.1 item
# 29).
methods: [MESSAGE]
# 100rel is mandatory at the II-NNI (Table 6.1.3.1 item 18) and the
# precondition mechanism is optional (item 20). Both pass here.
option_tags:
  100rel: pass
  precondition: pass
# Numbers cross in SIP URIs with user=phone, the form that every
# non-roaming II-NNI supports (TS 29.165 8.1).
number_format: sip
# The speech codecs of both networks, with telephone-event for DTMF
# (TS 29.165 7.1 and NOTE 2). Any other payload format is taken out of
# the SDP.
codecs: [AMR-WB, AMR, PCMU, telephone-event]
```

TS 29.165 Annex C は、こうした選択を、2 つの事業者が埋める選択項目として並べています。`domain` は、番号を SIP URI にして送るときのホストです。`trusted` は、相手が信頼ドメインに入るかを決めます。`methods` は、TS 29.165 Table 6.1 で取り決めが要る任意のメソッドのうち、認めるものです。ショートメッセージを運ぶ MESSAGE はその 1 つです（Table 6.1.3.1 の項目 29）。`option_tags` は option tag ごとに通すか、外すか、断るかを、`number_format` は番号の形を、`codecs` は相手網が受けるペイロードの形式を決めます。網 B の側には、網 A との取り決め `network-a.yaml` があり、IBCF-B はそれを当てます。

取り決めは双方向の約束ですが、2 つのファイルは別々の事業者が持ちます。そのため、片方だけを変えると食い違いが起きます。それは後の節で見ます。

## IBCF-A が出口として要求を作り直す

IBCF には 2 つの側があります。この実装の IBCF は B2BUA で（TS 24.229 5.10.5、TS 29.165 5.2.1）、側ごとに UA を 1 つ持ちます。内側の UA は自網のアドレスで、外側の UA は網のあいだのアドレスで、どちらも 5060 番で待ちます。内側に届いた要求は網から出ていくので、IBCF はその出口です（TS 24.229 5.10.2）。外側に届いた要求は網に入ってくるので、IBCF はその入口です（5.10.3）。

![IBCF-A が届いた INVITE のコピーに網 B との取り決めを当て、P-Charging-Function-Addresses を消し、番号とコーデックを取り決めの形に直す](figures/10-interconnect.exit.border.svg)

IBCF-A は、届いた INVITE を網 A とのダイアログの UAS として受け止めます。Route の先頭から自分の URI を外し、Request-URI のホストから相手網を探して、その相手網との取り決めを選びます。そして要求のコピーに、取り決めを決まった順に当てます。

[internal/interconnect/border.go](../../../internal/interconnect/border.go)

```go
func (b Border) ExitRequest(req *sip.Message) error {
	if err := b.screenRequest(req); err != nil {
		return err
	}
	RemoveNotApplicable(req)
	ApplyTrustDomain(req, b.Peer, Exit)
	RemoveReceivedRealm(req)
	ApplyPrivacy(req, b.Peer)
	ApplyHeaderRules(req, b.Peer, Exit)
	if err := NormalizeNumbers(req, b.Peer, b.Peer.NumberFormat, b.Peer.Domain, b.HomeDomain); err != nil {
		return err
	}
	return b.filterRequestBody(req)
}

```

1. `screenRequest` が、メソッドと option tag を調べます（TS 24.229 5.10.6）。取り決めに無い任意のメソッドなら、ここで断ります。
2. `RemoveNotApplicable` が、II-NNI で使わないヘッダを消します。P-Charging-Function-Addresses もその 1 つで、どの相手にも越えません（5.10.2.2 の手順 9）。
3. `ApplyTrustDomain` が、信頼ドメインの外に出してはいけないヘッダを消します（TS 24.229 4.4）。2 つの事業者には取り決めがあるので、この構成では互いに信頼ドメインに入り（`trusted: true`、4.4.1）、P-Asserted-Identity は境界を越えます。
4. `RemoveReceivedRealm`、`ApplyPrivacy`、`ApplyHeaderRules` が、Via の received-realm のパラメータを外し、利用者が求めた秘匿と、事業者が決めたヘッダの規則（5.10.6.2）を当てます。この構成の規則は、網 A のソフトウェアの名前を出さないように User-Agent と Server を消します。
5. `NormalizeNumbers` が、番号を取り決めの形に直します（TS 29.165 8.1）。
6. `filterRequestBody` が、相手網が受けないコーデックを SDP から外します（TS 29.165 7.1）。音声のコーデックが 1 つも残らなければ 488 で断ります。

どこかで断れば、IBCF-A は自分の応答を返し、要求を先へ送りません。最後まで通れば、TrGW-A にコンテキストを作り、SDP の `c=` を、TrGW-A で網のあいだに面したアドレス 172.28.2.11 に書き換えます（TS 24.229 6.7.1.4.1）。そのうえで、網 B とのダイアログの UAC として、新しい INVITE を外側から送ります。

![網のあいだを通る INVITE の Via は IBCF-A の外側の名前 1 つだけで、Call-ID は IBCF-A が作ったもの、CSeq は 1、Contact は IBCF-A の外側の名前](figures/10-interconnect.exit.send.svg)

新しい INVITE の Call-ID と From の tag は IBCF-A が作ったもので、CSeq は 1 です。Via と Contact は IBCF-A の外側の名前 `ibcf.nni.mnc001.example.net` です。Route には、取り決めにある相手網の入口 IBCF-B が入ります（5.10.2.2 NOTE 3）。Record-Route に自分は入れません（手順 2B）。呼のあとの要求は、それぞれのダイアログの相手として IBCF に届くからです。Max-Forwards は、プロキシと同じく 1 つ減らします（RFC 3261 16.6 の手順 3）。2 つの網が要求を回し合っても、いつかは終わるようにするためです。

## 網 B に入って UE B1 に届くまで

網のあいだの INVITE は、IBCF-B の外側に届きます。IBCF-B は、送信元のアドレス 172.28.2.10 が、設定（`ibcf.yaml`）で網 A の送信元として挙げた `sources` にあるので、網 A からの要求だと分かります。取り決め `network-a.yaml` を入口の手順 `Border.EntryRequest` で当ててから、Route から自分の URI を外します（TS 24.229 5.10.3.2 の手順 1C）。入口の手順は出口と順が違います。最初の `CheckOrig` は、信頼ドメインの外の相手から、Route の先頭に `orig` を付けたダイアログの外の要求が届くと、403 で断ります。`RemoveReceivedRealm` と `ApplyPrivacy` は当てません。Route が残っていないので、設定した I-CSCF へ、自分のダイアログで新しい INVITE を送ります（手順 4）。メディアも同じように TrGW-B に通すので、網 B に届く SDP は、TrGW-B で網の中に面したアドレス 172.28.1.91 を指します。

![網 B の I-CSCF が user=phone の付いた SIP URI の Request-URI を tel:+12025550151 に直してから HSS に尋ねる](figures/10-interconnect.entry.tel.svg)

Request-URI は、国際形式の番号と `user=phone` を持つ SIP URI のままです。網 B の HSS は UE B1 を tel URI で知っていて、この SIP URI では知りません。そこで I-CSCF は、HSS に LIR を送る前に Request-URI を置き換えます（TS 24.229 5.3.2.1 の手順 1 の b）。

[internal/icscf/session.go](../../../internal/icscf/session.go)

```go
func telURIOf(uri string) (string, bool) {
	n, ok := ims.ParseTelephoneNumber(uri)
	// A Request-URI that is a tel URI already names the user as the HSS
	// knows the number, so only a SIP URI is replaced.
	if !ok || n.SIP == nil || !strings.HasPrefix(n.Number, "+") {
		return "", false
	}
	if _, gruu := n.SIP.Params.Get("gr"); gruu {
		return "", false
	}
	return "tel:" + n.Number + n.Params.String(), true
}
```

入力は届いた Request-URI です。番号を表す URI で、SIP URI で、番号が `+` で始まり、GRUU でないときだけ、番号とそのパラメータを持つ tel URI を返します。tel URI はすでに HSS が知っている形なので、置き換えません。網 B の S-CSCF には `tel:+12025550151` が届き、あとはいつもの着信と同じように、網 B の P-CSCF を通って UE B1 に届きます。

UE B1 はアンサーを付けた信頼性のある 183 を返します。183 は Via に沿って戻るので、Record-Route を付けていない I-CSCF も通ります。各 IBCF は、受け取った 183 を、もう一方のダイアログで、自分の 183 として渡します。PRACK、ACK、BYE も、ダイアログごとにあります。

## 4 つのダイアログと 3 つのキャプチャ

この通話のダイアログは 4 つです。B2BUA は、届いた側のダイアログを終え、もう一方の側で自分のダイアログを始めます。網 A の MMTel AS と 2 つの IBCF がそれぞれそうするので、ダイアログは 1 つずつ増えます。P-CSCF、S-CSCF、I-CSCF はプロキシで、ダイアログをそのまま渡します。網 B の経路には AS が無いので、網 B の中でダイアログは増えません。

![UE A1 と MMTel AS、MMTel AS と IBCF-A、IBCF-A と IBCF-B、IBCF-B と UE B1 の 4 つのダイアログの INVITE と、それぞれの Call-ID と、それが写るキャプチャ](figures/10-interconnect.four-dialogs.all.svg)

| ダイアログ | あいだのノード | 写るキャプチャ |
| --- | --- | --- |
| 1 | UE A1 と MMTel AS | 網 A |
| 2 | MMTel AS と IBCF-A | 網 A |
| 3 | IBCF-A と IBCF-B | 網のあいだ |
| 4 | IBCF-B と UE B1 | 網 B |

3 つのキャプチャを並べて比べるのは、境界のまわりにある 2、3、4 の 3 つです。網 A のキャプチャにある S-CSCF から IBCF-A への INVITE、網のあいだの INVITE、網 B のキャプチャにある IBCF-B から I-CSCF への INVITE で、3 つとも別の Call-ID を持ちます。ダイアログ 1 も網 A のキャプチャにありますが、境界を越えないので、この比較には入りません。「3 つのキャプチャに 3 つの Call-ID」は境界のまわりにある区間の数で、通話全体のダイアログの数ではありません。

![境界のまわりにある 3 つの INVITE。S-CSCF-A から IBCF-A へ、IBCF-A から IBCF-B へ、IBCF-B から I-CSCF-B へ送られ、それぞれ別のダイアログに属する](figures/10-interconnect.dialogs.compare.svg)

`internal/ibcf` の試験 `TestCallAcrossTheBorder` の網には MMTel AS が無いので、試験の通話のダイアログは 3 つです。試験の名前の説明にある「3 つのダイアログ」は、その網での数です。

## メディアは 2 つの TrGW を通る

IBCF は SDP ごとに、送った側に面したターミネーションに、その側がこれからどこで受けるかを Modify で伝えます。そのあとで、もう一方の側に向けた TrGW のアドレスを SDP に書きます（TS 24.229 6.7.1.4.1）。中継ノードは両方のターミネーションに同じアドレスを書くので、側ごとのアドレスを書き分けるのは IBCF です。

![RTP が UE A1、網 A のメディア中継ノード、TrGW-A、網のあいだ、TrGW-B、UE B1 の順に流れる](figures/10-interconnect.media.rtp.svg)

| キャプチャ | SDP の `c=` に書かれるアドレス |
| --- | --- |
| 網 A | 172.28.0.50（網 A のメディア中継ノード）か 172.28.0.91（TrGW-A で網の中に面した側） |
| 網のあいだ | 172.28.2.11 か 172.28.2.21（2 つの TrGW で網のあいだに面した側） |
| 網 B | 172.28.1.91（TrGW-B で網の中に面した側）か UE B1 のアドレス |

UE A1 の相手は 172.28.0.50、UE B1 の相手は 172.28.1.91 で、どちらも自分の網のアドレスです。境界を越える RTP は TrGW どうしのあいだにだけ流れ、UE のアドレスは出てきません。TrGW がある SDP を受け取らなかったときは、IBCF はその SDP を境界の向こうへ渡しません。渡すと、向こう側が TrGW を通らずにそのアドレスへ直接 RTP を送ろうとし、相手網に自網のアドレスが分かるためです。

## 相手網に見えるもの

一方の網の中でメッセージを運ぶための値は、相手網とのダイアログに入りません。網 A のノードの Via、Route、Record-Route、Contact と、網 A の Call-ID と tag は、網 B に届きません。B2BUA は、こうして自網の構成を隠します。TS 24.229 5.10.4 には、要求をプロキシとして通す IBCF のための別のやり方があります。そうした値を暗号化したトークンに封じるやり方です。B2BUA には封じるものがありません。

| キャプチャ | 出てこないもの |
| --- | --- |
| 網 A | 172.28.1.0/24 のアドレスと、網 B のノードのホスト名 |
| 網のあいだ | どちらかの網の中にあるアドレスとノードのホスト名、網 A の IMSI から作った識別子、Record-Route（会議のフォーカスの Contact を渡すときのものを除く） |
| 網 B | 172.28.0.0/24 のアドレス、網 A のノードのホスト名、網 A の IMSI から作った識別子 |

網間接続の e2e のスクリプト `scripts/e2e-interconnect.sh` は、2 つの網をつないだ構成で通話、ショートメッセージの送信、会議を順に実行し、その信号と結果を 3 つのキャプチャで確かめます。実行の手順は手順書の [動かす](../../guide/ja/interconnect.md#動かす) にあります。このスクリプトは、IP のヘッダとフレームの全体からこれらのアドレスを探し、相手網のドメインの手前にノードの名前が付いていないかも探します。1 つでも見つかれば、スクリプトは失敗します。

自網の名前のうち、相手網に見えてよいものもあります。ドメインそのものです。From と P-Asserted-Identity の `sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org` に入っています。相手網は折り返すために利用者の番号が要り、番号とドメインからは網の中のノードも IMSI も分かりません。Contact も、届いたまま越えるものがあります。GRUU と会議のフォーカスの Contact です。それは「境界を越える会議」の節で見ます。

## 取り決めが食い違うと IBCF が断る

失敗させるのは UE ではなく、取り決めに従った IBCF です。断った IBCF は応答を返し、要求を先へ送りません。

![網 B の取り決めが AMR-WB しか受けないので、IBCF-B が、UE A1 の出した PCMU のオファーから音声のコーデックをすべて外し、488 を返す](figures/10-interconnect.mismatch.c488.svg)

| 食い違い | 断る IBCF と応答 | 合わせた取り決め |
| --- | --- | --- |
| 網 B が AMR-WB しか受けない（`network-a-amr-wb-only.yaml`） | IBCF-B が 488（Not Acceptable Here）。UE A1 は PCMU をオファーする | PCMU を挙げた `network-a.yaml` |
| 網 A の取り決めが国内形式の番号をそのまま通す（`network-b-local-numbers.yaml`） | IBCF-B が 404（Not Found）。網 B は国際形式の番号しか認めない | `network-b-global-numbers.yaml`。IBCF-A が送る前に `+12025550151` に直す |

メソッドの検査は、取り決めの一覧に無いメソッドを 405（Method Not Allowed）で断ります。TS 29.165 Table 6.1 では、任意のメソッドに取り決めが要るためです。そうした要求を送るシナリオはありません。IBCF の試験が MESSAGE で確かめています。

[internal/interconnect/screen.go](../../../internal/interconnect/screen.go)

```go
func ScreenMethod(req *sip.Message, p Profile) error {
	allowed := p.allowedMethods()
	if slices.Contains(allowed, req.Method) {
		return nil
	}
	names := make([]string, len(allowed))
	for i, m := range allowed {
		names[i] = string(m)
	}
	return reject(405, ErrMethodNotAllowed, sip.HeaderField{Name: "Allow", Value: strings.Join(names, ", ")})
}
```

この実装は、TS 24.229 5.10.1 が認める局所的な方針として、IBCF が使えるメソッドを `Allow` に並べた 405 を返します。相手網は取り決めの内側にいるので、何がいけなかったかを応答で伝えるためです。

番号の検査は、`+` で始まらない番号を、取り決めの国内番号の規則で国際形式に直そうとします。

[internal/interconnect/number.go](../../../internal/interconnect/number.go)

```go
func NormalizeNumber(uri string, format NumberFormat, host string, p Profile) (string, error) {
	n, ok := ims.ParseTelephoneNumber(uri)
	if !ok {
		return uri, nil
	}
	number := ims.WithoutVisualSeparators(n.Number)
	if !strings.HasPrefix(number, "+") {
		context, _ := n.Params.Get("phone-context")
		i := slices.IndexFunc(p.LocalNumbers, func(l LocalNumberPlan) bool { return sameContext(l.PhoneContext, context) })
		switch {
		case i >= 0:
			number = p.LocalNumbers[i].GlobalPrefix + number
		case !p.AllowLocalNumbers:
			return "", fmt.Errorf("%w: %s", ErrLocalNumber, uri)
		}
	}
	if strings.HasPrefix(number, "+") {
		// A global number has no phone-context (RFC 3966 3).
		n.Params.Remove("phone-context")
	}
	if format == "" {
		format = NumberFormatTel
		if n.SIP != nil {
			format = NumberFormatSIP
		}
	}
	if format == NumberFormatTel {
		return "tel:" + number + n.Params.String(), nil
	}
	u := sip.URI{Scheme: "sip", Host: host, Params: sip.Params{{Name: "user", Value: "phone"}}}
	if n.SIP != nil {
		u = *n.SIP
	} else if host == "" {
		return "", fmt.Errorf("interconnect: no host for %s as a SIP URI", uri)
	}
	u.User = number + n.Params.String()
	return u.String(), nil
}
```

入力の URI が番号を表すとき、`phone-context` に合う規則があれば国際形式の頭を付けます。規則が無く、取り決めが国内形式の番号を認めていなければ `ErrLocalNumber` になり、呼び出し側の `NormalizeNumbers` が 404 にします（TS 24.229 5.10.1 の局所的な方針）。国際形式の番号からは `phone-context` を外します。そのうえで、番号を `format` の形で書き直します。`format` は、出口では取り決めの `number_format`、入口では自網で番号を書く形です。tel なら tel URI に、sip なら `user=phone` を付けた SIP URI にし、空なら入力の形のままにします。SIP URI のホストは、入力が SIP URI ならそのホスト、tel URI なら `host` です。網 A の `network-b-local-numbers.yaml` は国内形式をそのまま通すので、IBCF-A では断られません。網 B の取り決めは認めないので、IBCF-B がここで断ります。

コーデックの検査 `FilterCodecs` は、取り決めの `codecs` に無いペイロードの形式を、SDP の m= の行から外します。telephone-event は音声を運ばないので、それだけが残ったストリームも使えないものとして数えます。使っていたストリームに音声のコーデックが 1 つも残らなければ、IBCF は 488 で断ります。コーデックの変換はしません。変換には TrGW にコーデックが要り、このプロジェクトのノードは AMR を符号化も復号もしないためです。

## 取り決めの外の送り手には応答しない

網のあいだにいて、どちらの IBCF でも TrGW でもない 172.28.2.99 のホストが、IBCF-A に INVITE と MESSAGE を送ったとします。IBCF-A は、どちらにも何も応答せずに捨てます。

![172.28.2.99 からの INVITE と MESSAGE を IBCF-A の SIP のスタックが捨て、網 A には何も入らない](figures/10-interconnect.screen.nothing.svg)

IBCF-A の SIP のスタックは、手持ちのどのトランザクションにも属さない要求を受けると、何かをする前に、それを入れてよいかを IBCF に尋ねます。

[internal/ibcf/ibcf.go](../../../internal/ibcf/ibcf.go)

```go
func (b *IBCF) Screen(req *sip.Message, source sip.Destination) bool {
	if _, ok := b.peers.BySource(source.Addr.Addr()); ok {
		return true
	}
	b.log.Info("discarded a request from an address of no peer network", "method", string(req.Method),
		"source", source.String(), "call_id", req.Get("Call-ID"))
	b.metrics.discard(DiscardUnknownSource, req.Method)
	return false
}
```

送信元のアドレスが、設定でどれかの相手網の送信元として挙げた `sources` にあれば true です。無ければ、ログに書き、捨てた要求として数えて、false を返します。スタックは false の要求について、トランザクションを作らず、100（Trying）も誤りの応答も返さず、先へも渡しません。どのメソッドでも、再送でも同じです。捨てた要求のことは何も保持していないので、再送もそのたびに尋ねて捨てます。取り決めを結んでいない送り手には、そこに SIP のノードがあることさえ知らせないためです。網 A のキャプチャには、このホストのものは何も残りません。

取り決めの中にいる相手網には、応答で断ります。前の節の 405 がその例です。

## 網をまたぐショートメッセージ

相手網の利用者へのショートメッセージは、SIP では境界を越えません。送信者の網の SC が TS 23.204 6.4 の SMS-GMSC として働き、受信者の網の HSS に S6c で届け先を問い合わせ、その HSS が指す IP-SM-GW に SGd でショートメッセージを渡します。どちらも、2 つの網の Diameter Edge Agent（DEA）を通ります。DEA は、Diameter が網に出入りする唯一の地点です（GSMA IR.88 3.1.3.2）。経路について、2 つの疑問があります。SC は受信者の網をどう見つけ、どう名指すのか。アプリケーションを読まない DEA は、次の送り先をどう見つけるのか。

UE A1 は、ショートメッセージの章と同じく、自網の IP-SM-GW を通して OFR で自網の SC にショートメッセージを送ります。SC は次に、自網にいない `+12025550151` の HSS を探さなければなりません。

![SC-A が、+12025550151 は網 B（MCC 001、MNC 02）の範囲 +1202555015 にあると知り、Destination-Host の無い realm epc.mnc002.mcc001.3gppnetwork.org を作る](figures/10-interconnect.sms.range.svg)

TS 29.338 5.3.1.1.2 は、MSISDN から利用者の網の MCC と MNC しか得られない SMS-GMSC の手順を 1 つ決めています。それらから TS 23.003 19.2 の realm を作って Destination-Realm に入れ、Destination-Host は入れません。このプロジェクトの SC は、設定の `number_ranges` から MCC と MNC を得ます。番号の先頭の桁に最も長く一致する接頭辞の範囲を選びます。網 B の番号 `+1202555015x` は網 A の範囲 `+120255501` の内側にあり、長いほうの接頭辞が選ばれます。

[internal/smsc/networks.go](../../../internal/smsc/networks.go)

```go
	network, ok := o.NetworkOf(msisdn)
	switch {
	case !ok:
		return route{}, false
	// Two ways of writing one MNC, with two digits or with three, make
	// the same realm.
	case network.Realm() == o.Home.Realm():
		return home, true
	}
	// TS 29.338 5.3.1.1.2: the SMS-GMSC knows the MCC and the MNC of the
	// network of the user, and not the name of its HSS, so the request
	// carries the realm of TS 23.003 19.2 without a Destination-Host.
	return route{s6c: o.S6c, header: diameter.Header{DestinationRealm: network.Realm()}, throughDEA: o.SGd}, true
```

`routeTo` は、1 回の配達の試みで使う経路を決めます。どの範囲にも入らない番号には経路を返さず、SC はショートメッセージを断ります。自網の範囲なら、SRR は自網の HSS へ行きます。ほかの範囲なら、SRR は `epc.mnc002.mcc001.3gppnetwork.org` を付けて自網の DEA へ行きます。SC が serving node に直接送れない TFR も、その DEA を通ります（`throughDEA`）。`Realm` は MNC を 3 桁で書くので、`02` は `mnc002` になります。

![DEA-A が SC-A の SRR に SC-A の Route-Record を追加して realm で DEA-B に中継し、DEA-B が HSS-B に中継する](figures/10-interconnect.sms.relay.svg)

DEA はリレーのエージェントです（RFC 6733 2.8.1）。要求の経路の AVP を読み、アプリケーションの中身は読みません。Destination-Host が DEA に接続している相手なら、それが最初の送り先です（6.1.5）。そうでなければ、Destination-Realm と Application Id で経路表を引きます（6.1.6）。

[internal/diameter/relay.go](../../../internal/diameter/relay.go)

```go
func (t RoutingTable) Lookup(realm string, application uint32) (route Route, ok bool) {
	var everyApplication *Route
	for i := range t.Routes {
		r := &t.Routes[i]
		if !strings.EqualFold(r.Realm, realm) {
			continue
		}
		if len(r.Applications) == 0 {
			everyApplication = cmp.Or(everyApplication, r)
			continue
		}
		if slices.Contains(r.Applications, application) {
			return *r, true
		}
	}
	if everyApplication != nil {
		return *everyApplication, true
	}
	if len(t.Default) > 0 {
		return Route{Realm: realm, Peers: t.Default}, true
	}
	return Route{}, false
}
```

そのアプリケーションの realm の経路が先で、次に、すべてのアプリケーションに使う realm の経路、最後に既定の項目です。DEA-A には、`epc.mnc002.mcc001.3gppnetwork.org` について、すべてのアプリケーションに使う経路があり、DEA-B へ向かいます。DEA-B には、その realm の S6c の経路があり、網 B の HSS へ向かいます。どちらの DEA も、要求が来た相手の Route-Record を追加し、自分の接続の Hop-by-Hop Identifier に付け替えます。SC の Origin-Host と Session-Id は、SC が書いたまま先へ行きます（6.1.9、6.3）。網 B の HSS は、自網のドメインに加えて realm `epc.mnc002.mcc001.3gppnetwork.org` も自分で処理するので、この SRR は HSS に宛てたものです。

![HSS-B が、UE B1 に IP-SM-GW が登録されているのを見て、SC、DEA-A、DEA-B の Route-Record を付けた SRR をその IP-SM-GW に回す](figures/10-interconnect.sms.forward.svg)

TS 29.338 5.3.1.1.3 は、HSS が Diameter のプロキシとして、利用者に登録された IP-SM-GW に SRR を回すとしています。HSS が自分で応答するのは、その IP-SM-GW から来た問い合わせだけです（TS 23.204 6.4 の NOTE 1）。

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
	if !h.fromIPSMGW(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), u) {
		return h.forwardToIPSMGW(ctx, request, r.OriginHost, u, log)
	}
```

問い合わせを送ったのは、それが届いた相手で、CER の Origin-Host で分かります。ここでは IP-SM-GW ではなく DEA-B なので、HSS は問い合わせを回します。IP-SM-GW は登録で UE B1 を知っているので、serving node として自分の名前を、User-Name に IMSI の代わりの MT Correlation ID を入れて応答します（TS 23.204 6.4 の手順 3c）。TS 23.040 3.2.7a は、これで IMSI が送信者の網に渡らないと述べています。

応答は、要求が通った HSS、DEA-B、DEA-A を逆にたどって SC まで戻ります。戻りの経路を決めるのは Route-Record ではありません。要求を中継したノードは、次の相手へ送るときに付けた Hop-by-Hop Identifier で、その要求を待ち受けの記録に残しています。応答が届くと、そのノードは応答の Hop-by-Hop Identifier で記録を引き、要求を受け取ったときの Hop-by-Hop Identifier に戻して、要求を送ってきた相手に返します（RFC 6733 6.2.1、6.2.2）。Route-Record は、各ノードが要求を受け取った相手の名前を 1 ホップごとに追加したもので、ループを見つけるのに使います（6.1.3、6.1.9）。そのため、途中のノードが待ち受けの記録を失えば、応答に Route-Record があっても、そのノードから先へは戻れません。

![SC-A が TFR を DEA-A に送り、DEA-A が DEA-B に、DEA-B が、自分に接続していて Destination-Host が指す IP-SM-GW-B に送る](figures/10-interconnect.sms-b.host.svg)

TFR は、Destination-Host に応答の IP-SM-GW を、Destination-Realm にその realm を、User-Name に MT Correlation ID を入れます（TS 29.338 6.3.1.2）。SC はそのノードと接続していないので、TFR は DEA-A に行きます。DEA-A の経路表では、網 B の realm は DEA-B へ向かいます。網 B の IP-SM-GW は DEA-B に接続しているので、DEA-B は Destination-Host だけでそこに送ります。IP-SM-GW は MT Correlation ID で UE B1 を引き、RP-OA に網 A の SC を入れた SMS-DELIVER を届けます。

![IP-SM-GW-B の TFA が UE B1 の delivery report のあとで DEA を通って戻り、UE A1 への status report が TP-ST 0 になる](figures/10-interconnect.sms-b.report.svg)

IP-SM-GW は、UE B1 が delivery report を送ってから TFR に応答し、TFA は DEA を通って戻ります。これで網 A の SC はショートメッセージが届いたことを知り、UE A1 への status report は TP-ST 0（SME がショートメッセージを受け取った）になります（TS 23.040 9.2.3.15）。UE B1 から UE A1 への逆の向きも、網を入れ替えた同じ手順です。

### 受信者が受けないとき

UE B1 がショートメッセージに 480 を返すと、網 B の IP-SM-GW は TFR に DIAMETER_ERROR_ABSENT_USER を返します。IP-SM-GW は不在を RDR で自網の HSS にも報告し、HSS は UE B1 の message waiting data に網 A の SC のアドレスを残します（TS 23.204 6.5a の手順 17）。網 A の SC も SMS-GMSC として同じ失敗を、DEA を通して網 B の realm に報告します。HSS はその報告に応答しますが、中身は使いません（手順 19）。

![UE B1 が戻ると、HSS-B が SC-A の名前と realm を Destination-Host と Destination-Realm に入れた ALR を DEA-B に送り、DEA がそれを SC-A に届ける](figures/10-interconnect.sms-absent.alert.svg)

UE B1 が登録し直すと、網 B の HSS は、アドレスを残しておいた SC に知らせます（TS 23.204 6.5b）。TS 29.338 5.3.1.2 は、この ALR に SC の Destination-Host と Destination-Realm を入れるとしています。HSS はそれを `service_centres` から取ります。そこでは網 A の SC に、その名前と realm `ims.mnc001.mcc001.3gppnetwork.org` が書いてあります。この realm は網 B のものではないので、HSS は ALR を自網の DEA に送ります。DEA とは、網 B の realm にいる相手のうち、Relay の Application Id を示したもので、HSS は DEA が開いた接続で送ります。DEA-A は、SC が DEA-A に開いた接続で ALR を SC に届け、SC は届け直します。

DEA はトポロジーを秘匿しません。リレーは Origin-Host を変えてはならず（RFC 6733 6.3）、トポロジーを秘匿するエージェントがどの AVP を書き換えるかを決めた 3GPP の条項もありません。そのため、SC、HSS、IP-SM-GW の Diameter の名前は相手網に届きます。アドレスは届きません。網のあいだにつながるのは DEA だけだからです。SIP に入ったノードの名前は、これまでどおり IBCF が隠します。

## 境界を越える会議

IBCF は Contact をいつも替えるわけではありません。TS 24.229 5.10.5 は、GRUU の Contact と、その URI で相手が何をできるかを示す feature tag の付いた Contact を、届いたまま渡すよう求めています。例に挙がっているのが、会議のフォーカスを示す `isfocus` です。

![会議のフォーカスが UE B1 を招く INVITE の isfocus の付いた Contact が、届いたまま境界を越え、IBCF-B が Record-Route に自分の内側の名前を入れる](figures/10-interconnect.conference.record-route.svg)

網 A の MMTel AS がフォーカスとして網 B の利用者を招くとき、INVITE の Contact は会議の URI に `isfocus` を付けたものです。参加者は、この URI を控えて会議の状態を購読し（TS 24.147 5.3.1.3.2）、会議に戻るときにも使います。そのため、参加者にそのまま届かなければなりません。IBCF はこの Contact をそのまま渡すとき、Record-Route に自分の URI を入れます。会議の URI に宛てた要求が、やはり自分を通るようにするためです。網のあいだを通る INVITE の Record-Route は、これだけです。

参加者が最初に試すダイアログの外の SUBSCRIBE は、境界を越えません。IBCF-B が局所的な方針で 403 を返し、参加者は会議のセッションを運ぶダイアログの中で購読し直します。TS 24.147 5.3.1.2 が、403 のあとにそうするとしています。ダイアログの外の SUBSCRIBE は自分のダイアログを作るので、IBCF はそれも両側で持たなければなりません。この実装はその部分を作っていないので、越えさせません。

## IBCF の台が起動し直したとき

呼の 2 つのダイアログは、その INVITE を受けた IBCF の台が動かすプロセスの中にあります。そのプロセスが止まると呼も止まりますが、両側はそれを知りません。どちらも自分のダイアログを持ったままで、TrGW もコンテキストを持ったままです。TS 24.229 5.10.2.2 の手順 2 と 5.10.3.2 の手順 2 は、トランスポートプレーンを制御する IBCF が、自分でセッションを解放できるように、呼の Contact、CSeq、Record-Route を保持しておくとしています。

IBCF の各台は、こうした記録を自分の名前の下に、呼ごとに `Store` に置きます。同じ名前で起動し直した台は、UA を動かす前に自分の記録を読み、次の関数で終わらせます。

[internal/ibcf/recovery.go](../../../internal/ibcf/recovery.go)

```go
func (b *IBCF) ReleaseLeftovers(records []CallRecord) {
	var wg sync.WaitGroup
	for _, r := range records {
		log := b.log.With("call_record", r.ID, "peer", r.Peer, "direction", string(r.Direction))
		log.Info("ending a call that an earlier process of this instance left")
		if r.Media != nil {
			b.releaseMedia(*r.Media, log)
		}
		for _, d := range []struct {
			s      side
			dialog *sip.Dialog
		}{{b.inside(), r.Home}, {b.outside(), r.PeerSide}} {
			if d.dialog == nil {
				continue
			}
			wg.Add(1)
			go func(s side, dialog sip.Dialog) {
				defer wg.Done()
				b.byeInLeftover(s, dialog)
			}(d.s, *d.dialog)
		}
		if err := b.store.DeleteCall(context.Background(), r.Instance, r.ID); err != nil {
			// The record stays for the next process of the instance,
			// whose BYEs get 481 and whose release finds no context.
			log.Warn("cannot remove the record of the ended call", "error", err.Error())
		}
	}
	wg.Wait()
}
```

記録ごとに、TrGW のコンテキストを解放し、2 つのダイアログ（`r.Home` が自網の側、`r.PeerSide` が相手網の側）のそれぞれで BYE を送り、記録を消します。BYE の CSeq は、`byeInLeftover` が記録の値より 65536（`staleSeqGap`）大きくします。記録を書いたあとも、ダイアログが進んでいたかもしれないためです。相手は、最後に見た番号より大きい CSeq の要求を受け付けます（RFC 3261 12.2.2）。応答される前の呼の記録にはダイアログが無いので、コンテキストだけを解放します。その呼の INVITE は、新しいプロセスから最終応答を受けず、時間切れになります。各台は自分の記録だけを読むので、網全体の呼を探し回る台はありません。

記録が残るのは、記録を持つ `Store` が残るあいだだけです。設定に種類が `valkey` の `store` の節があるノードは、記録をその保存先に置くので、コンテナを作り直しても読み出せます。この構成の 2 つの IBCF には `store` の節が無く、記録はプロセスのメモリの中にあります。そのため通話中に IBCF-A を作り直すと、新しいプロセスは何も読まず、何も終わらせません。通話の一方の BYE には新しいプロセスが 481 を返し、TrGW-A はその呼のコンテキストを確保したままになります。

## 条件と結果のまとめ

根拠の列の「この実装の選択」は、標準が決めていないか、局所的な方針に任せていることを、この実装が決めたものです。「簡略化」は、下の「簡略化していること」の表に理由があります。

| 条件 | 判断するノードと関数 | 状態 | 結果 | 根拠 |
| --- | --- | --- | --- | --- |
| 国際形式の番号に、ENUM の応答が無い | S-CSCF（`globalNumber` のあとの ENUM） | 変わらない | 404 | 標準では BGCF から IMS の外へ出る。この構成には BGCF が無い |
| Request-URI のホストが相手網のドメインで、設定 `ibcf` があり、AS が自分の Route を入れていない | S-CSCF（`exitIBCF`） | Record-Route に S-CSCF が入る | Route の先頭に IBCF を入れて送る | TS 24.229 5.4.3.2 の手順 11、12、13 |
| 設定 `ibcf` が無い | S-CSCF | 変わらない | 網 B のドメインへ自分で送ろうとし、どこにも届かない | この構成の網のつなぎ方 |
| 取り決めに無い任意のメソッド | IBCF（`ScreenMethod`） | 要求を先へ送らない | `Allow` を付けた 405 | TS 29.165 Table 6.1。応答の形は TS 24.229 5.10.1 の局所的な方針で、この実装の選択 |
| `+` で始まらない番号に合う規則が無く、取り決めが国内形式を認めない | IBCF（`NormalizeNumber`） | 要求を先へ送らない | 404 | TS 24.229 5.10.1 の局所的な方針で、この実装の選択 |
| 使っていたストリームに音声のコーデックが 1 つも残らない | IBCF（`FilterCodecs`） | 要求を先へ送らない | 488 | TS 29.165 7.1。変換しないのは簡略化 |
| 出口で取り決めの検査をすべて通る | IBCF-A（`IBCF.prepare` が Route から自分を外し、相手網を選んで `Border.ExitRequest` を当てる。TrGW-A のコンテキストは `throughTrGW` が作る） | TrGW-A に呼のコンテキスト。網 A と網 B のそれぞれにダイアログ | `c=` を 172.28.2.11 にし、Route に IBCF-B を入れた新しい INVITE。Record-Route に自分を入れない | TS 24.229 5.10.2.2 の手順 2B と NOTE 3、6.7.1.4.1 |
| 送信元が相手網の `sources` にあり、自分の Route を外すと Route が残らない | IBCF-B（`IBCF.prepare` が `sources` で相手網を選び、`Border.EntryRequest` を当ててから Route を外す。TrGW-B のコンテキストは `throughTrGW` が作る） | TrGW-B に呼のコンテキスト。ダイアログ | 設定した I-CSCF へ新しい INVITE | TS 24.229 5.10.3.2 の手順 1C と 4 |
| 送信元がどの相手網の `sources` にも無い | IBCF の SIP のスタック（`IBCF.Screen`） | トランザクションを作らず、何も保持しない。捨てた要求として数える | 何も応答しない。再送も同じ | この実装の選択 |
| Request-URI が `user=phone` の SIP URI で、番号が `+` で始まり、GRUU でない | I-CSCF（`telURIOf`） | 変わらない | tel URI に置き換えてから LIR | TS 24.229 5.3.2.1 の手順 1 の b |
| TrGW がある SDP を受け取らなかった | IBCF | 変わらない | その SDP を境界の向こうへ渡さない | TS 24.229 6.7.1.4.1 |
| Contact が GRUU か、会議のフォーカスを示す `isfocus` のような feature tag を持つ | IBCF | Record-Route に IBCF が入る | Contact を届いたまま渡す | TS 24.229 5.10.5 |
| 会議の URI に宛てた、ダイアログの外の SUBSCRIBE | IBCF-B | 変わらない | 403。参加者はダイアログの中で購読し直す | 局所的な方針で、簡略化。購読し直すのは TS 24.147 5.3.1.2 |
| 受信者の番号が、ほかの網が持つ番号の範囲にある | SC（`routeTo`） | 変わらない | Destination-Host の無い realm の SRR を自網の DEA へ送る。TFR も DEA を通す | TS 29.338 5.3.1.1.2、TS 23.003 19.2 |
| 受信者の番号が、どの範囲にも入らない | SC（`routeTo`） | 変わらない | ショートメッセージを断る | 番号の範囲は簡略化 |
| DEA に要求が届く | DEA（`Relay.relay`、`RoutingTable.Lookup`） | 次の相手に付けた Hop-by-Hop Identifier で待ち受けの記録を残す。Route-Record を追加する | 接続している Destination-Host があればそこへ、無ければ経路表の順に送る | RFC 6733 6.1.5、6.1.6、6.1.9 |
| SRR が利用者の IP-SM-GW 以外から届く | HSS | 変わらない | その IP-SM-GW へ SRR を回す | TS 29.338 5.3.1.1.3、TS 23.204 6.4 の NOTE 1 |
| UE B1 がショートメッセージに 480 を返す | IP-SM-GW-B と HSS-B | UE B1 の message waiting data に網 A の SC のアドレス | TFR に DIAMETER_ERROR_ABSENT_USER。UE B1 が登録し直すと ALR | TS 23.204 6.5a の手順 17、6.5b、TS 29.338 5.3.1.2 |
| 同じ名前で起動し直した台が、`Store` から呼の記録を読める | IBCF（`ReleaseLeftovers`） | 記録を消す | TrGW のコンテキストを解放し、2 つのダイアログに BYE を送る | TS 24.229 5.10.2.2 の手順 2、5.10.3.2 の手順 2 |
| `store` の節が無く、記録がプロセスのメモリにだけある | IBCF | 新しいプロセスには記録が無い | 片側の BYE に 481。TrGW-A はコンテキストを確保したまま | この構成の設定 |

## 簡略化していること

この章に関わる主な簡略化です。どれも、コードに `SIMPLIFIED:` のコメントがあります。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| IBCF | ローミングなしの II-NNI だけ。REGISTER は越えない（405） | ローミングはこのプロジェクトの範囲の外 |
| IBCF | ダイアログの外の要求のうち、越えるのは INVITE と MESSAGE だけ。SUBSCRIBE には 403 を返す | ダイアログの外の SUBSCRIBE で作るダイアログを、両側で持つ部分を作っていない |
| IBCF | 課金のデータを扱わず、IBCF からセッションタイマーも求めない | このプロジェクトのノードは課金の記録を作らない |
| 境界 | コーデックの変換をしない | 変換には TrGW にコーデックが要り、ノードは AMR を符号化も復号もしない |
| 境界 | IPv4 だけで、TrGW に通すのは最初の音声のストリームだけ | 2 つの網は IPv4 だけで、UE は音声のストリームを 1 つだけオファーする |
| Ix | H.248 ではなく、メディア中継ノードの HTTP の制御 API で TrGW を動かす | P-CSCF が同じ API で動かす中継ノードを使う |
| DEA | トポロジーを秘匿しない。後ろにあるノードの Diameter の名前は相手網に届く | リレーは Origin-Host を変えてはならず、エージェントがトポロジーを秘匿する方法を決めた 3GPP の条項も無い |
| SC | 番号の網は SC の番号の範囲だけで決め、番号ポータビリティは扱わない | 2 つの網の番号は重ならず、移る番号も無い |
| IBCF | 二度と起動しない台の記録は、TrGW のコンテキストと一緒に `Store` に残る | 台は同じ名前で起動し直す |

## 試験で確かめていること

この章の説明は、次のコードと試験に照らして確かめたものです。どの試験も、このリポジトリの Go の試験として通ることを確かめています。

- `internal/scscf/session_test.go` の `TestOriginatingCallToAnotherNetworkLeavesThroughTheIBCF` と `TestHomeNetworkCallsStayInside`。ENUM が相手網のドメインを返した番号と、そのドメインの SIP URI が、Route の先頭の IBCF へ送られ、S-CSCF が Record-Route に残ること、自網の番号とノードへの呼は IBCF を通らないことを確かめています。
- `internal/icscf/icscf_test.go` の `TestCallToANumberInASIPURIGoesOnAsATelURI`。相手網が `user=phone` の SIP URI で送った番号を、I-CSCF が HSS に尋ねる前に tel URI に直し、S-CSCF に tel URI が届くことを確かめています。
- `internal/ibcf/network_test.go` の `TestCallAcrossTheBorder`。2 つの網を 1 つのプロセスで動かし、境界を越える通話のダイアログごとに Call-ID が違うこと、どちらの網にも相手網の中を指すものが届かないこと、各側の SDP が自網の TrGW を指すこと、BYE で両方の TrGW のコンテキストが解放されることを確かめています。この試験の網には MMTel AS が無いので、ダイアログは 3 つです。
- `internal/ibcf/network_test.go` の `TestTrustedPeerGetsTheAssertedIdentity`。信頼する相手には信頼ドメインのヘッダが越え、P-Charging-Function-Addresses はどの相手にも越えないことを確かめています。
- `internal/ibcf/network_test.go` の `TestMismatchedProfiles`。食い違った取り決めで、MESSAGE が 405、コーデックが 488、番号が 404 で断られ、合わせた取り決めで通ることを確かめています。
- `internal/ibcf/network_test.go` の `TestRequestFromNoPeerIsDiscarded`。取り決めの外にあるホストからの INVITE、その再送、CANCEL、ACK、MESSAGE に何も返らず、網 A に何も入らないことを確かめています。
- `internal/ibcf/network_test.go` の `TestMessageAcrossTheBorder`。取り決めが認めた MESSAGE が境界を越え、TrGW を使わないことを確かめています。
- `internal/ipsmgw/othernetwork_test.go` の `TestShortMessageFromAnotherNetworkThroughTheDEAs`。受信者の網の HSS と IP-SM-GW を、送信者の網の SC と 2 つの DEA でつなぎ、1 つのプロセスで動かします。SRR が TS 23.003 19.2 の realm と、送信者の網の SC と DEA の Route-Record を持って HSS に届くこと、HSS がそれを IP-SM-GW に回すこと、TFR が IMSI の代わりの MT Correlation ID で DEA を通って届くことを確かめています。480 のあとで不在の 2 つの報告が HSS に届き、ALR が DEA を通って SC に届き、2 回目の配達が TP-ST 0 の status report で終わることも確かめています。
- `cmd/ims/sc_interconnect_test.go` の `TestTheSCReachesAnotherNetworkThroughTheDEAs`。役割 sc の SC が、2 つの SRR を相手網の realm で Destination-Host を入れずに自網の DEA に送り、TFR を DEA を通して名前で IP-SM-GW に送ることを確かめています。
- `internal/diameter/relay_test.go` の `TestRoutingTableLookup` と `TestARelaySendsARequestToTheConnectedDestinationHost`、`internal/smsc/networks_test.go` の `TestRealm` と `TestNetworkOf`。DEA の経路の順、経路表より先に Destination-Host を見ること、MCC と MNC から作る realm、最も長い番号の範囲を確かめています。
- `internal/ibcf/focus_test.go` の `TestConferenceFocusAcrossTheBorder`。会議の URI に宛てた、ダイアログの外の SUBSCRIBE に網 B の IBCF が 403 を返すことを確かめています。
- `internal/ibcf/network_test.go` の `TestRestartedInstanceEndsTheCallsItLeft`。同じ名前で起動し直した台が、前のプロセスが残した呼の TrGW のコンテキストを解放し、2 つのダイアログに BYE を送ることを、プロセスの中の `Store` と、共有の保存先の上の `Store` の両方で確かめています。
- `internal/interconnect` の `TestScreenMethod`、`TestFilterCodecs`、`TestNormalizeNumber`。メソッド、コーデック、番号の検査を 1 つずつ確かめています。

図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。

## 手順書とスライドで見る

実際のキャプチャで同じ流れを見たいときは、手順書の [動かす](../../guide/ja/interconnect.md#動かす) と [各キャプチャに見えるもの](../../guide/ja/interconnect.md#各キャプチャに見えるもの) に手順があります。取り決めを替えて食い違いを起こす方法は [プロファイルが食い違うとき](../../guide/ja/interconnect.md#プロファイルが食い違うとき) にあります。スライドでは [網間接続のデッキ](../../../slides/decks/ja/10-interconnect.md) の「網 A から網 B への通話」から「境界を越える会議」までのシーンが、この章とほぼ同じ順に 1 区間ずつ進みます。受信者が受けないショートメッセージは、手順書の [受信者がショートメッセージを受けないとき](../../guide/ja/interconnect.md#受信者がショートメッセージを受けないとき) にあります。

次の章から上級に入ります。遅れて届いた解除が新しい登録を消さないことは、中級の [遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md) で、Call-ID と CSeq の比べ方として見ました。上級の最初の章では、それを踏まえて設計の判断を見ます。その比較が当てはまる範囲、認証応答を受け付ける期限と記録を残す期限の分け方、HSS と購読者に知らせる順、利用者ごとのロックです。[登録の順序と期限](design-registration-order.md)
