# 通話のトランザクション、ダイアログ、メディアの交渉

I-CSCF を通って 183 が戻ってきたのに、その 183 を確認する PRACK は I-CSCF を通りません。183 は最初の INVITE に対する応答で、PRACK はダイアログの中の新しい要求だからです。この章は、1 回の通話の要求と応答について、次の 3 つに答えます。

- どの要求と応答がどのノードを通り、どのノードが通話のあいだ何を保持するか。
- 信頼性のある 183、PRACK、SDP のオファーとアンサーで、メディアはどう決まり、P-CSCF は SDP のどこを書き換えるか。
- 通話が失敗するときと終わるときに、どのノードが応答を決め、何を解放するか。

答えを先にまとめます。要求とそれに対する応答が 1 つのトランザクションで、応答は Via に沿って要求が来た経路を戻ります。PRACK は、2 つの UA の間にできたダイアログの中で送る新しい要求です。途中のプロキシのうち、この先も経路に残るのは最初の INVITE に Record-Route を付けたものです。通話が成立したときの ACK も、切断するときの BYE も、その経路を使います。

この実装の通話には、ダイアログが 3 つあります。MMTel AS が受けた INVITE に自分で応答し、自分の Call-ID で新しい INVITE を送る B2BUA だからです。P-CSCF と S-CSCF はプロキシで、Record-Route を付けてダイアログの経路に残ります。I-CSCF は Record-Route を付けないので、最初の INVITE とその応答だけを運びます。

メディアは、INVITE のオファーと、信頼性のある 183 のアンサーで決まります。183 は PRACK で確かめられ、この UE は 200 OK に SDP を入れません。P-CSCF は、オファーとアンサーが通るたびに SDP のアドレスを中継ノードのものに書き換えます。通話は、200 OK の前なら CANCEL で、200 OK のあとなら BYE で終えます。通話が失敗するときは、その応答を作ったノードと、決めた条件が場合ごとに違います。どの場合も、P-CSCF は INVITE の失敗か BYE の終わりを見て、中継ノードのコンテキストを解放します。

この章は [番号から相手の電話へ](call.md) を前提にします。そこで見た経路とノードの役目を、ここでは仕様の条件と、それを決める関数と試験に結び付けます。

## この章で扱う構成と区間

[番号から相手の電話へ](call.md#この章で扱う構成) と同じく、`deploy/compose` の構成で、UE 1 が UE 2 に番号で発信する場合を例にします。1 台の P-CSCF と 1 台の S-CSCF が両方の UE を担当し、MMTel AS が発信者の側と着信者の側で 1 回ずつ加わります。

3 つのダイアログは次のとおりです。

| ダイアログ | 両端の UA | Call-ID を作ったもの |
| --- | --- | --- |
| 1 | UE 1 と、発信者の側の MMTel AS | UE 1 |
| 2 | 発信者の側の MMTel AS と、着信者の側の MMTel AS | 発信者の側の MMTel AS |
| 3 | 着信者の側の MMTel AS と UE 2 | 着信者の側の MMTel AS |

キャプチャのある区間に見えるのは、通話の全体ではなく、その区間を通るダイアログだけです。

| キャプチャの区間 | 見えるダイアログ |
| --- | --- |
| UE 1 と P-CSCF | 1 |
| P-CSCF と S-CSCF | 1 と 3 |
| S-CSCF と MMTel AS | 1、2、3 |
| S-CSCF と I-CSCF | 2 の INVITE とその応答だけ（取り消すときは CANCEL も） |
| P-CSCF と UE 2 | 3 |

たとえば UE 1 のそばのキャプチャには Call-ID が 1 つしかありません。それでも通話にはダイアログが 3 つあり、残りの 2 つは S-CSCF と MMTel AS のあいだに見えます。この章の「ダイアログが 3 つ」は、AS を含めた通話全体でのダイアログの数です。ダイアログの数は、この構成で AS が両側に加わることから決まるもので、どの網でも 3 つになるわけではありません。

この章が引く仕様の版は、TS 24.229 V18.11.0、TS 29.228 V18.0.0、TS 23.003 V20.1.0、GSMA IR.92 v24.0 と、RFC 3261、RFC 3262、RFC 3264、RFC 3312、RFC 3326、RFC 6141 です。

## 応答は Via を、ダイアログの中の要求はルートセットをたどる

RFC 3261 17 によれば、トランザクションは 1 つの要求と、その応答（暫定応答と最終応答）のまとまりです。INVITE の場合、2xx 以外の最終応答への ACK もトランザクションに入ります。2xx への ACK は入りません。この ACK は UAC が自分で送る、別の要求です。

トランザクションは区間ごとにあります。プロキシは要求を受けるとサーバーのトランザクションを作り、先へ送るときにクライアントのトランザクションを作ります。応答は、要求に積まれた Via を 1 つずつ外しながら、同じノードを逆にたどります。

ダイアログは 2 つの UA を結ぶ関係です。Call-ID と、両端のタグで識別します（RFC 3261 12）。UAC の側のダイアログは、INVITE への応答のうち、To にタグのある 101〜199 の応答か 2xx の応答から作られます（RFC 3261 12.1）。486 や 404 のような失敗の応答は、To にタグがあってもダイアログを作りません。

[internal/sip/dialog.go](../../../internal/sip/dialog.go)

```go
	routes, err := recordRouteURIs(resp)
	if err != nil {
		return Dialog{}, err
	}
	// The response lists the proxies from the UAS to the UAC; the UAC's
	// route set starts with the proxy nearest to it.
	slices.Reverse(routes)
	return Dialog{
		ID:           DialogID{CallID: invite.Get("Call-ID"), LocalTag: tagOf(invite.Get("From")), RemoteTag: tagOf(resp.Get("To"))},
		State:        state,
		LocalSeq:     cseq.Number,
		LocalURI:     from.URI,
		RemoteURI:    to.URI,
		RemoteTarget: target,
		RouteSet:     routes,
	}, nil
}
```

`NewUACDialog` の最後の部分です。入力は、UAC が送った INVITE と、届いた応答 `resp` です。ダイアログの ID は、INVITE の Call-ID、From のタグ（自分）、応答の To のタグ（相手）から作ります。ルートセットは応答の Record-Route です。応答の Record-Route は、UAS（要求に応答する側）に近いプロキシから順に並んでいるので、逆順にして、自分に近いプロキシを先頭にします（RFC 3261 12.1.2）。`RemoteTarget` は相手の Contact です。このあと、ダイアログの中の要求は、Request-URI を相手の Contact にし、Route をこのルートセットにして送ります（RFC 3261 12.2.1.1）。

つまり、ダイアログの中の要求が通るのは、Record-Route を付けたノードだけです。I-CSCF は Record-Route を付けないので、ルートセットに入りません。次の図は、183 とその PRACK を並べたものです。

![183 は INVITE の経路を逆にたどって I-CSCF を通るが、PRACK はダイアログごとに相手で終わり、どれも I-CSCF を通らない](figures/05-call.shape.prack-next.svg)

上の 10 段が 183 です。183 は INVITE への応答なので、INVITE が通ったノードを逆にたどり、I-CSCF も通ります。下の 16 段が PRACK とその 200 で、I-CSCF の線には何も届きません。PRACK は UE 1 から発信者の側の AS までで終わり、AS が次のダイアログで自分の PRACK を送ります。ダイアログが違うメッセージのあいだの順序は決まっていないので、図の段の順は一例です。

## Record-Route を付けるノードと、通話のあいだ保持するもの

ノードは、要求を転送するだけのものと、ダイアログの端になるものに分かれます。

| ノード | 役目 | Record-Route | 通話のあいだ保持するもの |
| --- | --- | --- | --- |
| UE 1、UE 2 | UA | 付けない（ダイアログの端） | 自分のダイアログ（ID、ルートセット、相手の Contact、CSeq） |
| P-CSCF | プロキシ | 付ける | 通過ごとのダイアログの記録。中継ノードのコンテキストと、BYE を送れるだけの値 |
| S-CSCF | プロキシ | 付ける | AS に送った INVITE ごとに記録した、オリジナルダイアログ識別子（ODI） |
| MMTel AS | B2BUA | 付けない（ダイアログの端） | 受けた側と送った側の 2 つのダイアログと、その対応 |
| I-CSCF | プロキシ | 付けない | 何も保持しない。INVITE のトランザクションが終われば残らない |

P-CSCF は UA ではありませんが、通過ごとにダイアログの記録 `Dialog` を保存します。TS 24.229 は、P-CSCF が必要ならセッションを解放できるように、INVITE と応答の Contact、CSeq、Record-Route、ダイアログの ID を保存することを求めています。P-CSCF は、この記録に中継ノードのコンテキストの ID も保存します。どの P-CSCF のインスタンスでも次の要求を扱えるように、記録は保存先（Store）に置きます。

S-CSCF はダイアログの状態を保持しません。保存するのは、AS に送った INVITE ごとの `OriginalDialog` で、AS から INVITE が戻ったときに、どの利用者のどの iFC の次から続けるかを知るためのものです（TS 24.229 5.4.3.4）。この記録は 4 分で消えます。S-CSCF は AS に送るときに、Route と Record-Route を次のように組み立てます。

[internal/scscf/services.go](../../../internal/scscf/services.go)

```go
	own := s.ownURI()
	own.Params.Set(odiParam, d.ID)
	toAS.Prepend("Route", sip.NameAddr{URI: own.String()}.String())
	toAS.Prepend("Route", sip.NameAddr{URI: server.String()}.String())
	// 5.4.3.2 step 5 b and 5.4.3.3 step 4 c: whom the server serves, and
	// in which session case, so that one server can tell its originating
	// services from its terminating ones (5.7.1.3A). Those steps leave
	// sescase and regstate to operator policy; this S-CSCF always adds
	// them.
	// There is one value, never two (RFC 8498 5).
	toAS.Set("P-Served-User", d.pServedUser().String())
	// Step 13 leaves it to the operator whether a request to an
	// application server in the trust domain is record-routed. This
	// S-CSCF stays on the path of every dialog it creates.
	if ims.CreatesDialog(toAS.Method) {
		sip.AddRecordRoute(toAS, s.ownURI())
	}
```

`d.ID` は、この INVITE のために作ったオリジナルダイアログ識別子です。S-CSCF は自分の URI にそれを `odi` として付け、AS の URI の下に置きます。そのため AS の新しい INVITE は、`odi` の付いた S-CSCF に戻ります。AS に送る INVITE を Record-Route するかは運用者が決めてよく、この S-CSCF はいつも Record-Route を付けます。そのため、ダイアログ 1、2、3 のどれの要求も S-CSCF を通ります。

MMTel AS は、TS 24.229 5.7.5 の routeing B2BUA です。受けた INVITE（受けた側）に UAS として応答し、新しい INVITE（送った側）を UAC として送ります。2 つの側は別々のダイアログで、AS は一方で受けた応答や要求を、もう一方のダイアログにコピーします。PRACK、ACK、BYE がダイアログごとに AS で終わり、AS が次のダイアログで送り直すのは、このためです。

## アンサーを運ぶ 183 は PRACK で確かめる

暫定応答（1xx）は、ふつうは届いたかを確かめません。UE 2 の 183 にはアンサーの SDP が入るので、失われると UE 1 がメディアを決められません。そこで RFC 3262 は、信頼性のある暫定応答を定めています。この手順で使うヘッダは、Supported、Require、RSeq、RAck の 4 つです。次の 3 つの抜き出しは、記録の UE 1 が送った INVITE、UE 2 が送った 183、UE 1 が送った PRACK から、それぞれ引きました。まず、UE 1 は INVITE の Supported に `100rel` を入れます。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
INVITE tel:+12025550102 SIP/2.0
…
CSeq: 1 INVITE
…
Supported: 100rel, timer, 199, precondition, replaces
```

Supported の `100rel` は、UE 1 が信頼性のある暫定応答を受けられることを示します。UE 1 は Require には `100rel` を入れないので、暫定応答を信頼性のあるものにするかどうかは、UE 2 が決めます（RFC 3262 3）。UE 2 は 183 を信頼性のある暫定応答にします。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 183 Session Progress
…
CSeq: 1 INVITE
…
Require: precondition
Content-Type: application/sdp
Require: 100rel
RSeq: 1960728177
```

同じ `100rel` でも、載るヘッダで意味が変わります。INVITE の Supported では UE 1 が受けられることを、183 の Require ではこの応答に PRACK での確認が要ることを示します。信頼性のある暫定応答は、Require に `100rel` を入れ、RSeq を付けなければなりません（RFC 3262 3）。RSeq はその応答の番号です。UAS はトランザクションで最初の値を 1 から 2^31−1 のあいだから選び、次の信頼性のある暫定応答では 1 つ増やします（RFC 3262 3、7.1）。RFC 3262 3 は最初の値を範囲の中から一様に選ぶよう勧めているので、RSeq の値は実行するたびに変わります。`Require: precondition` はプリコンディションのヘッダで、[VoLTE の章](volte.md#リソースがそろうまで鳴らさない)で読みます。

UE 1 は PRACK の RAck で、受け取った 183 を指します。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
PRACK sip:ab6af11f-a43e-860e-9064-207615ae1f12@172.28.0.101:5060 SIP/2.0
…
CSeq: 2 PRACK
…
RAck: 1960728177 1 INVITE
```

RAck には値が 3 つあります。1 つ目の 1960728177 は 183 の RSeq で、2 つ目の 1 と 3 つ目の INVITE は 183 の CSeq（`1 INVITE`）の番号とメソッドです（RFC 3262 7.2）。PRACK 自身の CSeq は `2 PRACK` で、RAck の 2 つ目の値とは別のものです。UE 2 は、183 と同じダイアログで、RAck の 3 つの値が 183 の RSeq と CSeq に合う PRACK を受けると、その 183 を送り直すのをやめます（RFC 3262 3）。RSeq だけでは足りないのは、RSeq の番号が INVITE ごとに別々に振られるためです。

この記録を採る試験の網には MMTel AS が無いので、UE 1 が受けた 183 は UE 2 が送った 183 で、RSeq と RAck が同じ値になっています。この章の構成では、AS がダイアログごとに 183 を作り直し、RSeq をそのダイアログの自分の番号にします。RSeq と RAck は、各ダイアログの UA が自分で書くヘッダだからです。そのため、UE 1 の RAck が指すのは、ダイアログ 1 で AS が送った 183 の RSeq です。

PRACK が届くまで、UE 2 は 183 を送り直します。

[internal/sip/uas.go](../../../internal/sip/uas.go)

```go
	// RFC 3262 3: the interval doubles without the T2 cap of a 2xx,
	// since a PRACK is not sent again for each retransmission. 64*T1
	// passes before the interval could reach it.
	t := c.stack.cfg.Timers
	err = c.retransmit(c.st, resp, 64*t.T1, pracked, nil, ErrNoPRACK)
	if errors.Is(err, ErrNoPRACK) {
		// RFC 3262 3: the UAS SHOULD reject the INVITE with a 5xx.
		c.mu.Lock()
		if c.final == nil {
			c.sendFailure(500, "no PRACK", ErrNoPRACK, nil)
		}
		c.mu.Unlock()
	}
```

`retransmit` は、`pracked` が閉じる（PRACK が届く）まで、間隔を倍にしながら 183 を送り直します。64×T1 が過ぎても PRACK が来なければ、UE 2 は INVITE を 500 で断ります。RFC 3262 3 は、このとき UAS が 5xx で断るよう勧めています。

PRACK はダイアログの中の要求なので、トランザクションの経路ではなくルートセットに沿います。前の図のとおり、PRACK は UE 1 から P-CSCF と S-CSCF を通って、ダイアログ 1 の相手である発信者の側の AS で終わります。AS はすぐに 200 を返し、ダイアログ 2 で自分の PRACK を送ります。3 つのダイアログに、PRACK と 200 が 1 組ずつあります。ダイアログ 3 の PRACK が届くと、UE 2 は 183 を送り直すのをやめます。

180 Ringing も信頼性のある暫定応答なので、180 にも PRACK が返ります。同じ INVITE への 2 つ目の信頼性のある暫定応答なので、記録の 180 の RSeq は、183 より 1 つ大きい 1960728178 です。この構成の UE はどちらもリソースを持っているので、UE 2 は 183 の PRACK が届くとすぐ 180 を送り、利用者を呼び出します。リソースがまだ無い着信側は、リソースがそろうまで 180 を送りません（RFC 3312 6、IR.92 2.4.1）。

記録の暫定応答は 183 と 180 だけで、100 Trying はありません。INVITE を受けたノードは、200 ms のうちにほかの応答を返さなかったときにだけ、自分で 100 Trying を返します（RFC 3261 17.2.1）。プロキシは受け取った 100 Trying を先へ転送しません（RFC 3261 16.7 の手順 5）。100 Trying は隣り合う 2 つのノードのあいだだけで送られ、送られるかどうかは実行の速さで変わります。記録と比べる試験は 100 Trying を除いて比べるので、速い実行と遅い実行が同じ記録で合格します。

## オファーは INVITE で、アンサーは信頼性のある 183 で送る

2 台の UE は、RFC 3264 のオファーとアンサーでメディアを決めます。UE 1 が INVITE にオファーを入れ、UE 2 が 183 にアンサーを入れます（RFC 3264 5.1、6.1）。次は、UE 1 が送った INVITE のオファーです。UE が送受信するメッセージと試験が照らし合わせている記録から引き、ここで読まない行を `…` で省きました。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
INVITE tel:+12025550102 SIP/2.0
…
Content-Type: application/sdp
…
c=IN IP4 172.28.0.100
…
m=audio 46382 RTP/AVP 0 101
…
a=rtpmap:0 PCMU/8000
a=rtpmap:101 telephone-event/8000
…
a=sendrecv
```

UE 2 は、このオファーへのアンサーを 183 に入れて返します。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 183 Session Progress
…
Content-Type: application/sdp
…
c=IN IP4 172.28.0.101
…
m=audio 42158 RTP/AVP 0 101
…
a=rtpmap:0 PCMU/8000
a=rtpmap:101 telephone-event/8000
…
a=sendrecv
```

2 つの SDP で読む行は 3 つです。

- `c=` と `m=` のポート: その SDP を送った側が音声を受け取るアドレスとポートです（RFC 8866 5.7、5.14）。オファーの値は UE 1 が受け取る場所で、アンサーの値は UE 2 が受け取る場所です。アンサーには、オファーの値ではなく UE 2 の場所を書きます（RFC 3264 5.1、6.1）。UE は通話のたびに空いているポートを受け取るので、ポートの値は実行するたびに変わります。
- `m=` の `0 101` と `a=rtpmap`: `m=` の末尾は RTP のペイロード番号の並びで、`a=rtpmap` が番号ごとに符号化の名前とクロックレートを示します（RFC 8866 5.14、6.6）。0 は PCMU、101 は押したボタンの番号を運ぶ telephone-event です（RFC 4733）。TS 24.229 6.1.1 は、帯域内の DTMF に対応する端末に、音声のコーデックのクロックレートごとに telephone-event の番号を加えることを求めています。アンサーの番号は、オファーの中から UE 2 が選んだもので、オファーと同じ番号です（RFC 3264 6.1）。音声のコーデックは PCMU の 1 つで、telephone-event が加わります。TS 24.229 6.1.3 は、着信側の端末がメディアの行ごとにコーデックを 1 つだけ選び、帯域内の DTMF のコーデックを加えてよいとしています。
- `a=sendrecv`: 送りも受けもする向きです（RFC 8866 6.7.2）。オファーが `sendrecv` なら、アンサーは `sendrecv`、`sendonly`、`recvonly`、`inactive` のどれでも選べます（RFC 3264 6.1）。UE 2 は `sendrecv` を返します。

UE 1 はアンサーから、どのコーデックで、どのアドレスに音声を送るかを知ります。ただし、ここに載せたのは UE が送ったときの行です。SDP が P-CSCF を通るたびに、P-CSCF が `c=` と `m=` のポートを中継ノードのものに書き換えるので、相手の UE に届く値はこれと違います。どう書き換えるかは次の節で見ます。

信頼性のある 183 に入れた SDP がアンサーです。RFC 3262 5 は、UAS がアンサーを信頼性のある暫定応答に入れることを認めています。アンサーはそこで決まるので、この UE は 200 OK に SDP を入れません。200 OK に SDP を入れないのは標準が求めることではなく、この UE の動きです。UE は次のように決めます。

[internal/ue/call.go](../../../internal/ue/call.go)

```go
	// RFC 3262 5: the SDP of a reliable 183 counts; the 200 repeats it
	// only when the 183 went unreliably, or when there was none.
	body := sip.Body{}
	if !reliable {
		body = sdpBody
	}
	ack, err := ic.Accept(body, s.responseHeaders...)
```

`reliable` は、INVITE が `100rel` に対応しているかです。対応していれば、183 は信頼性のある暫定応答として届いているので、200 のボディは空になります。対応していなければ、183 は届いた保証がないので、200 にもう一度 SDP を入れます。UE 1 は最初に受け取ったアンサーを使い、あとから来たものは無視します（RFC 3261 13.2.1）。

## P-CSCF は SDP が通るたびにアドレスを中継ノードのものに書き換える

P-CSCF は、オファーとアンサーの両方を書き換えます。SDP が P-CSCF を通るたびに、次の部分が働きます。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	shown := rc.Core
	if toUE {
		shown = rc.Access
	}
	relay, err := p.relayOf(*rc)
	if err != nil {
		return netip.AddrPort{}, err
	}
	ctx, cancel := relayContext()
	defer cancel()
	side := facingSender(toUE)
	change := agw.TerminationRequest{Remote: sender, Latch: relatching(side, rc.agreed(side), sender)}
	if err := relay.Modify(ctx, rc.ID, side, change); err != nil {
		return netip.AddrPort{}, err
	}
	if err := description.SetAudio(shown); err != nil {
		return netip.AddrPort{}, err
	}
	m.Body = description.Bytes()
	return sender, nil
}
```

`relaySDP` の後半です。入力は SDP の入ったメッセージ `m`、その通過のコンテキスト `rc`、メッセージが UE に向かうか `toUE` の 3 つです。`sender` は、関数の前半で `m` の SDP から取り出した送り手のアドレスです。P-CSCF は、まず送り手に面したターミネーションに、送り手がどこで受けるかを `Modify` で伝えます。そのあとで SDP のアドレスを、メッセージが向かう側に面したターミネーションのものに書き換えます。UE に向かうならアクセス側、網に向かうならコア側です（TS 24.229 6.7.2.1）。

`Modify` には、ラッチングの指示も入ることがあります。アクセス側のターミネーションは、最初に届いたパケットの送信元にラッチして、そこへ送ります。ラッチしたあとは、`Remote` に新しいアドレスを書いても送り先は変わりません。そこで、UE が SDP でメディアのアドレスを変えたとき（`rc.agreed(side)` と `sender` が違うとき）だけ、`relatching` が `NAPTRelatch` を返し、新しい送信元にラッチし直すよう求めます。同じアドレスをもう一度伝える応答や、コア側のターミネーションには、指示を入れません。コア側はラッチングをせず、SDP のアドレスへ送るからです。この動きは `internal/pcscf/latch_test.go` の `TestOfferThatMovesTheUEAsksTheAccessTerminationToLatchAgain` と `TestOfferThatLeavesTheUEWhereItIsAsksForNoRelatch` が確かめています。

| メッセージ | P-CSCF の通過 | 中継ノードに伝える送り先 | SDP に書くアドレス |
| --- | --- | --- | --- |
| INVITE のオファー | 発信者の側（コンテキスト 1） | アクセス側に UE 1 のアドレス | コンテキスト 1 のコア側 |
| INVITE のオファー | 着信者の側（コンテキスト 2） | コア側にコンテキスト 1 のコア側 | コンテキスト 2 のアクセス側 |
| 183 のアンサー | 着信者の側（コンテキスト 2） | アクセス側に UE 2 のアドレス | コンテキスト 2 のコア側 |
| 183 のアンサー | 発信者の側（コンテキスト 1） | コア側にコンテキスト 2 のコア側 | コンテキスト 1 のアクセス側 |

![UE 1 に届く 183 の SDP は、P-CSCF が 2 回書き換えて、コンテキスト 1 のアクセス側のターミネーションを指している](figures/05-call.answer.ue1-sdp.svg)

UE 1 が受け取る SDP のアドレスは、UE 2 のものではなく、メディア中継ノードにあるコンテキスト 1 のアクセス側のものです。どちらの UE も中継ノードとだけ音声をやり取りします。`Modify` が失敗すると、P-CSCF は先へ渡す SDP を作れません。そのときに呼をどう扱うかは [メディアの再交渉が失敗したとき](design-media-rollback.md) で見ます。

## 200 OK と ACK で通話が確定する

UE 2 の利用者が応答すると、UE 2 は INVITE に 200 OK を返し、UE 1 が ACK を送ります。これで通話が始まります。

![UE 2 の 200 OK は INVITE の経路を逆にたどって UE 1 に戻り、ACK はダイアログごとに、I-CSCF を通らずに進む](figures/05-call.shape-confirm.confirm-last.svg)

図は 200 OK と ACK だけを描いています。183、PRACK、180 も同じ形で進みます。200 OK は INVITE への応答なので、INVITE が通ったノードを逆にたどり、I-CSCF も通ります。2xx への ACK は INVITE のトランザクションに入らない別の要求で、Record-Route から作ったルートセットに沿うので、I-CSCF を通りません。MMTel AS は 200 OK を受けると、自分のダイアログで ACK を返し、次のダイアログに 200 OK を送ります。ダイアログが違うメッセージのあいだの順序は決まっていないので、図の段の順は一例です。

## 200 OK の前に終えるなら CANCEL、後なら BYE

通話を途中で終える要求は、200 OK の前と後で違います。

| | CANCEL | BYE |
| --- | --- | --- |
| 使うとき | INVITE に最終応答が来る前 | 200 OK でダイアログが確定したあと |
| 何を終えるか | 進んでいる INVITE のトランザクション | ダイアログ |
| 進む経路 | INVITE と同じ区間を 1 区間ずつ。I-CSCF も通る | ルートセットに沿う。I-CSCF を通らない |
| 誰が応答するか | 各区間で、受けたノードが 200 を返す | ダイアログの相手が 200 を返す |
| INVITE の結果 | 487 Request Terminated | すでに 200 OK で終わっている |

CANCEL は、取り消す INVITE と同じ Call-ID、From、To、CSeq の番号と、一番上の Via を持つ、別のトランザクションです（RFC 3261 9.1）。応答の前に UE 1 の利用者が切ると、UE 1 は CANCEL を送ります。P-CSCF、S-CSCF、I-CSCF は、受けた CANCEL にすぐ 200 を返し、自分が先へ送った INVITE のトランザクションに CANCEL を送ります（RFC 3261 16.10）。CANCEL は、INVITE と同じ宛先、ポート、トランスポートへ送らなければなりません（RFC 3261 9.1）。そのため CANCEL は I-CSCF も通ります。

MMTel AS では、受けた側のダイアログが CANCEL で終わると、送った側の INVITE も取り消します。

[internal/b2bua/call.go](../../../internal/b2bua/call.go)

```go
	go func() {
		select {
		case <-c.in.Done():
			if !c.answered.Load() {
				out.Cancel(c.reasons(c.in.EndedBy(), ToCallee)...)
			}
		case <-out.Done():
		}
	}()
```

`c.in` は受けた側、`out` は送った側です。受けた側が終わり、まだ着信者が応答していなければ（`answered` が偽なら）、送った側に CANCEL を送ります。CANCEL の Reason は、受けた側を終えた要求のものをそのままコピーします（RFC 3326 2）。CANCEL を受けた UA は、INVITE を 487 で終えます（RFC 3261 9.2）。こうして、UE 1 の INVITE も、AS の 2 つの INVITE も、UE 2 への INVITE も、それぞれ 487 で終わります。

反対に、鳴っているあいだに着信者の側で切ると、この実装の UE は 603 Decline で INVITE を断ります。

200 OK のあとで切るときは BYE です。BYE はダイアログの中の要求なので、ルートセットに沿って進み、ダイアログの相手が 200 を返します（RFC 3261 15.1.1、15.1.2）。この実装の UE は、BYE に `Reason: RELEASE_CAUSE;cause=1;text="User ends call"` を入れます（TS 24.229 5.1.5）。

鳴っても誰も出ない通話を終えるのは、ふつうは待ちきれなくなった発信者の CANCEL です。プロキシにも打ち切るタイマーがあります。プロキシは INVITE を送るときに Timer C を始め、100 以外の暫定応答（101〜199）が来るたびに延ばし、切れると INVITE を取り消します（RFC 3261 16.6 の手順 11、16.7 の手順 2、16.8）。この実装の Timer C は 3 分 30 秒です。鳴り続ける UE は 1 分ごとに 180 を送り、プロキシが INVITE を打ち切らないようにします（RFC 3261 13.3.1.1）。応答の無い着信を転送するサービスは、MMTel AS が受け持ちます（[iFC と MMTel AS の付加サービス](mmtel.md)）。

## 失敗の応答を決めるノード

通話が失敗するとき、どのノードがどの条件で応答を作るかは、場合ごとに違います。

| 場合 | 決める関数 | 見る条件 | 応答 | 確かめる試験 |
| --- | --- | --- | --- | --- |
| 話し中 | UE 2 の `Answer` | UE 2 が話し中として断る | 486 Busy Here | `TestBusyCallee` |
| 応答の前に発信者が切る | 各ノードの CANCEL の処理 | INVITE に最終応答が無い | 487 Request Terminated | `TestCallerGivesUpOnACalleeThatDoesNotAnswer` |
| ENUM のレコードが無い番号 | S-CSCF の `routeOriginating` | `ENUM` が SIP URI を返さない | 404 Not Found | `TestOriginatingCallToANumberWithoutENUMGets404` |
| HSS が知らない着信者 | I-CSCF の `session` | LIA が成功でない | 404 Not Found | `TestCallToAnUnknownCalleeGets404` |
| 未登録で、未登録のサービスも無い | I-CSCF の `session` | LIA が DIAMETER_ERROR_IDENTITY_NOT_REGISTERED | 480 Temporarily Unavailable | `TestCallToAnUnregisteredCalleeGets480` |
| 未登録で、未登録のサービスがある | S-CSCF の `routeUnregistered` | どの AS も呼を引き受けない | 480 Temporarily Unavailable | `TestUnregisteredCalleeServices` |

Request-URI や Contact が読めないときや、CSCF が宛先を決めないスキームの Request-URI が来たときにも、通話は失敗します。これらの場合は [読めない URI と、ほかのスキームの URI](#読めない-uri-とほかのスキームの-uri) で扱います。

ENUM の場合は、[番号を SIP URI に変える（ENUM）](call.md#番号を-sip-uri-に変えるenum) に引いた `routeOriginating` の部分が、`ENUM` がエラーを返したときに 404 を返します。HSS が知らない着信者と、未登録の着信者は、I-CSCF の次の部分が分けます。

[internal/icscf/session.go](../../../internal/icscf/session.go)

```go
	lia, err := cx.ParseLocationInfoAnswer(answer)
	switch {
	case err != nil:
		st.Respond(sip.NewResponse(req, 500, sip.NewTag()))
		return
	case lia.Result == diameter.Experimental(cx.DiameterErrorIdentityNotRegistered):
		// 5.3.2.1: a known user who is not registered and has no services
		// for that state.
		log.Info("callee is not registered", "callee", callee)
		st.Respond(sip.NewResponse(req, 480, sip.NewTag()))
		return
	case !lia.Result.Success():
		// 5.3.2.1 and 5.3.2.2: the user does not exist, or the query
		// failed.
		log.Info("HSS does not know the callee", "callee", callee, "result", lia.Result.String())
		st.Respond(sip.NewResponse(req, 404, sip.NewTag()))
		return
	}
	// Step 2 of "upon successful user location query".
```

入力は HSS の LIA です。HSS は、着信者が登録していれば、DIAMETER_SUCCESS と Server-Name を返します。登録していない着信者には、その利用者に未登録の状態のサービスがあるかで応答を分けます。サービスとは、session case が TERMINATING_UNREGISTERED の iFC です。無ければ DIAMETER_ERROR_IDENTITY_NOT_REGISTERED で、I-CSCF は 480 を返します。HSS が利用者を知らなければ DIAMETER_ERROR_USER_UNKNOWN で、I-CSCF は 404 を返します（TS 24.229 5.3.2.1）。LIA を読めなければ、I-CSCF は 500 を返します。

未登録の状態のサービスがある着信者には、HSS は DIAMETER_UNREGISTERED_SERVICE（2003）と、S-CSCF に必要な能力で応答します（TS 29.228 6.1.4.1）。この場合は `switch` を抜け、I-CSCF は初回の登録と同じように能力で S-CSCF を選びます。`deploy/compose` の試験用の加入者には、どれもこのサービスがあります。TERMINATING_UNREGISTERED のときに MMTel AS を呼ぶ iFC です。登録していない `tel:+12025550103` に発信すると、次のように進みます。

![未登録の着信者への INVITE では、LIA が能力を返し、I-CSCF が選んだ S-CSCF が SAR でプロファイルを受け取り、MMTel AS がそのまま送り返した INVITE に 480 を返す](figures/05-call.unregistered.refuse.svg)

選ばれた S-CSCF は、Server-Assignment-Type が UNREGISTERED_USER の SAR でユーザープロファイルを受け取り、未登録の状態の iFC で MMTel AS に送ります（TS 24.229 5.4.3.3）。着信転送を設定していないので、AS は INVITE をそのまま送り返します。送る先の登録が無いので、S-CSCF の `routeUnregistered` が 480 を返します。

応答を作ったノードは、その応答を運ぶ最初のパケットの送信元で分かります。このとき注意が要るのは MMTel AS です。AS は受けた応答を、自分の受けた側のダイアログにコピーして送り直します。そのため、キャプチャで AS から出た 480 を見つけても、作ったのは AS とは限りません。上の例で最初に 480 を送ったのは、S-CSCF から AS へのパケットです。ENUM の 404 も、S-CSCF が AS の新しい INVITE に応答したものです。

![ENUM のレコードが無い番号では、S-CSCF が AS の新しい INVITE に 404 を返す](figures/05-call.unknown-number.r404.svg)

## P-CSCF は INVITE の失敗か BYE の終わりでコンテキストを解放する

P-CSCF が中継ノードに作らせたコンテキストは、通話の終わり方によらず解放しなければなりません。P-CSCF は 2 つの場面でコンテキストを解放します。

1 つ目は、INVITE が成功しなかったときです。

[internal/pcscf/setup.go](../../../internal/pcscf/setup.go)

```go
func (s *setup) forward(st *sip.ServerTransaction, out *sip.Message, targets []sip.Destination, stack *ims.StackRef) {
	final, err := s.p.proxyInvite(st, out, targets, stack, s)
	s.settle()
	if final != nil {
		s.p.ueResponse(s.leg, s.invite, final)
	}
	ims.Finish(st, final, err)
	// Freeing may wait for the relay and the PCRF, so the response goes
	// on first.
	if err != nil || s.givenUp || (final != nil && final.StatusCode >= 300) {
		s.end()
	}
}
```

`proxyInvite` は INVITE を先へ送り、最終応答 `final` が来るまで待ちます。`ims.Finish` で最終応答を送り手に返してから、最終応答が 300 以上か、送れなかったか、P-CSCF が自分で INVITE をあきらめたときに、`end` でこの通過のコンテキストとポリシーのセッションを解放します。486、480、404、487 は、どれもここで解放されます。応答を先に送るのは、解放が中継ノードと PCRF の応答を待つことがあるからです。

2 つ目は、BYE でダイアログが終わったときです。P-CSCF は BYE への応答を見て、ダイアログが本当に終わったかを決めます。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
func byeEndsDialog(final *sip.Message, err error) bool {
	if err != nil || final == nil {
		return true
	}
	code := final.StatusCode
	return code < 300 || code == 481 || code == 408
}
```

RFC 3261 15.1.1 によれば、BYE を送った UAC は、2xx だけでなく、481 か 408 を受けたときと、応答が無かったときにも、ダイアログを終えたものとします。その場合、もう別の BYE は来ないので、P-CSCF はコンテキストを解放します。それ以外の応答、たとえば順序の狂った BYE への 500（RFC 3261 12.2.2）では、ダイアログは残ります。通話の音声が続くので、P-CSCF はコンテキストを残し、あとで来る正しい BYE を待ちます。BYE が断られることもあるので、P-CSCF は応答を待ってから削除します。

![BYE はダイアログごとに相手が 200 を返しながら UE 2 まで届き、P-CSCF は 200 が通るたびに、その通過で作ったコンテキストを中継ノードから削除する](figures/05-call.shape-bye.bye-last.svg)

MMTel AS も、自分の 2 つのダイアログを終えます。UE 1 の BYE に 200 を返し、ダイアログ 2 に自分の BYE を送ります。着信者の側の AS も同じようにダイアログ 3 に BYE を送ります。BYE はこうしてダイアログごとに UE 2 まで届き、最後の 200 は UE 2 から返ります。ダイアログが違うので、UE 1 への 200 と UE 2 への BYE は、どちらが先に来ることもあります。S-CSCF と I-CSCF には、通話のために解放するものがありません。S-CSCF が持つ元のダイアログの記録は、期限で消えます。

## 条件と結果のまとめ

失敗の応答の場合分けは、[失敗の応答を決めるノード](#失敗の応答を決めるノード) と [読めない URI と、ほかのスキームの URI](#読めない-uri-とほかのスキームの-uri) の表にあります。ここでは、それ以外の条件をまとめます。

| 条件 | 判断する関数 | 状態の変化 | 結果 | 根拠 |
| --- | --- | --- | --- | --- |
| INVITE への応答（183、180、200 OK） | SIP のスタックのトランザクション | 各区間で Via を 1 つ外す | INVITE が通ったノードを逆にたどる。I-CSCF も通る | RFC 3261 17 |
| ダイアログの中の要求（PRACK、2xx への ACK、BYE） | `NewUACDialog` | UAC が応答の Record-Route を逆にしてルートセットに保存する | Record-Route を付けた P-CSCF と S-CSCF だけを通り、ダイアログの相手で終わる | RFC 3261 12.1.2、12.2.1.1 |
| early dialog に信頼性のある暫定応答か 2xx が来る | SIP スタックの `receiveProvisional` と `confirmByUAC` | 応答に Contact があれば、UAC はその URI で相手の Contact（ダイアログの `RemoteTarget`）を置き換える | その応答への PRACK と、そのあとの要求は、新しい URI を Request-URI にする（[early dialog の相手の Contact](#early-dialog-の相手の-contact)） | RFC 6141 4.7、4.9、RFC 3262 4、RFC 3261 12.2.1.1、13.2.2.4 |
| S-CSCF が AS に INVITE を送る | S-CSCF の `invoke` | `OriginalDialog` を保存する（4 分で消える） | Route に AS と `odi` 付きの自分を置き、Record-Route と P-Served-User を入れる | TS 24.229 5.4.3.2 の手順 5、5.4.3.4 |
| INVITE の Supported に `100rel` がある | SIP のスタックの `progress` | PRACK が届くまで 183 を送り直す | 183 に `Require: 100rel` と RSeq。UE 1 は RAck の付いた PRACK を返す | RFC 3262 3、4 |
| 64×T1 のあいだ PRACK が来ない | SIP のスタックの `progress` | 送り直しをやめる | INVITE を 500 で断る | RFC 3262 3 |
| アンサーを信頼性のある 183 で送った | UE 2 の `Answer` | アンサーは 183 で決まる | 200 OK に SDP を入れない | RFC 3262 5 |
| INVITE が `100rel` に対応していない | UE 2 の `Answer` | 183 が届いた保証が無い | 200 OK にもう一度 SDP を入れる | RFC 3262 5、RFC 3261 13.2.1 |
| SDP が P-CSCF を通る | P-CSCF の `relaySDP` | 送り手に面したターミネーションの送り先を `Modify` で変える | SDP のアドレスを、UE へ向かうならアクセス側、網へ向かうならコア側にする | TS 24.229 6.7.2.1 |
| UE が SDP でメディアのアドレスを変えた | P-CSCF の `relatching` | アクセス側に `NAPTRelatch` を伝える | 新しい送信元にラッチし直す | この実装の動き |
| 200 OK の前に発信者が切る | 各ノードの CANCEL の処理、AS の `Attempt` | 進んでいる INVITE のトランザクションを取り消す | 各区間で 200。どの INVITE も 487 で終わる | RFC 3261 9.1、9.2、16.10、RFC 3326 2 |
| 鳴っているあいだに着信者の側で切る | UE 2 | — | 603 Decline | この実装の動き |
| 200 OK のあとで切る | UE | ダイアログを終える | Reason の付いた BYE。ダイアログの相手が 200 を返す | RFC 3261 15.1.1、15.1.2、TS 24.229 5.1.5 |
| 誰も出ないまま鳴り続ける | プロキシの Timer C | 100 以外の暫定応答（101〜199）ごとに Timer C を延ばす | 切れると INVITE を取り消す。UE は 1 分ごとに 180 を送る | RFC 3261 16.6 の手順 11、16.7 の手順 2、16.8、13.3.1.1 |
| INVITE の最終応答が 300 以上か、送れないか、P-CSCF があきらめた | P-CSCF の `setup.forward` | コンテキストとポリシーのセッションを解放する | 最終応答を先に返してから解放する | この実装の動き |
| BYE への応答が 2xx、481、408 か、応答が無い | P-CSCF の `byeEndsDialog` | コンテキストを解放する | ダイアログは終わる | RFC 3261 15.1.1 |
| BYE への応答がそれ以外（500 など） | P-CSCF の `byeEndsDialog` | コンテキストを残す | ダイアログは残り、正しい BYE を待つ | RFC 3261 12.2.2 |

### early dialog の相手の Contact

early dialog に信頼性のある暫定応答か 2xx が来たとき、応答に Contact があれば、UAC はその URI で相手の Contact（ダイアログの `RemoteTarget`）を置き換えます。信頼性の無い暫定応答は何も置き換えません。RFC 6141 4.7 はこの決まりを、相手の Contact を更新する要求（target refresh request）への応答について定め、4.9 がそれを初期 INVITE の early dialog にも当てます。暫定応答のうち 4.9 がはっきり書いているのは、信頼性の無いものだけです。

その応答への PRACK と、そのあとの要求は、新しい URI を Request-URI にします。これをそのまま書いた条項は無く、2 つの条項から導かれます。PRACK は、その応答が属するダイアログの中の要求であり（RFC 3262 4）、ダイアログの中の要求は相手の Contact を Request-URI にします（RFC 3261 12.2.1.1）。Contact の無い 2xx は、相手の Contact を early dialog のときのままにしてダイアログを確定させ、ACK もそこへ送ります。

## 標準が任せていることと、この実装の選択

標準が選択を運用者や実装に任せている箇所で、この実装が選んだものを分けて挙げます。

| 項目 | 標準 | この実装 |
| --- | --- | --- |
| AS に送る INVITE の Record-Route | TS 24.229 は、信頼ドメインの中の AS への要求を Record-Route するかを運用者に任せる | S-CSCF はいつも付ける。そのため、ダイアログ 1、2、3 の要求はどれも S-CSCF を通る |
| P-Served-User の sescase と regstate | TS 24.229 5.4.3.2 の手順 5 b と 5.4.3.3 の手順 4 c は、運用者の方針に任せる | S-CSCF はいつも付ける |
| 信頼性のある 183 のあとの 200 OK | RFC 3262 5 は、アンサーを信頼性のある暫定応答に入れることを認める | UE は 200 OK に SDP を入れない |
| PRACK が来ないとき | RFC 3262 3 は、UAS が 5xx で断るよう勧める | UE は 500 で断る |
| 鳴り続ける UE | RFC 3261 13.3.1.1 は、応答に時間のかかる UAS に、プロキシが INVITE を打ち切らないよう 1 分ごとに暫定応答を送ることを求める | UE は 1 分ごとに 180 を送る |
| プロキシの Timer C | RFC 3261 16.6 の手順 11 は、Timer C を 3 分より長くすることを求める | 3 分 30 秒 |
| Request-URI を読めない要求への応答 | RFC 3261 16.3 の 1 は、そうした要求をプロキシがエラーの応答で断るとし、応答コードは決めていない | その Request-URI で宛先を決める CSCF が 400 Bad Request を返す（[Request-URI を読めない要求への応答](#request-uri-を読めない要求への応答)） |
| S-CSCF がスキームを確かめる時点 | RFC 3261 16.3 は、プロキシが要求を転送する前にスキームを確かめる（2）とする。TS 24.229 5.4.3.2 は、S-CSCF が送り出す Request-URI を手順 10 で扱うのを、どの AS も要求を受け取らなかったときだけとし（手順 5 と NOTE 11）、スキームの確認は挙げていない | 発信側の S-CSCF は、iFC を当てたあとに `forward` でスキームを確かめる。S-CSCF が宛先を決めないスキームの要求を、AS が受け取れるようにするため。要求をそのまま送り返した AS は 416 を受け取り、それを発信者へ返す |
| Contact が SIP URI として読めない 2xx | RFC 3261 12.1.2 と RFC 6141 4.7、4.9 により、2xx の Contact の URI が相手の Contact になる。UAC が読めない Contact をどう扱うかは、RFC に書かれていない | UAC は ACK に続けてすぐに BYE を送り、通話を `sip.ErrUnreadableTarget` で終える（[Contact が SIP URI として読めない 2xx](#contact-が-sip-uri-として読めない-2xx)） |
| Contact の tel URI | RFC 3261 8.1.1.8、12.1.1、12.1.2 は、送り手に Contact へ SIP URI か SIPS URI を入れるよう求め、受け手にはスキームを確かめる決まりを置いていない | UA は tel URI を相手の Contact にする（[Contact の tel URI](#contact-の-tel-uri)） |

このほかに、P-CSCF がダイアログの記録を保存先に置くこと、S-CSCF の `OriginalDialog` が 4 分で消えること、鳴っているあいだに着信者の側で切ると 603 Decline になることも、この実装の選択です。図は、この構成の動きを手順書から描いた模式図で、段の順は一例です。

## 読めない URI と、ほかのスキームの URI

この節では 4 つの場合を扱います。読めない Request-URI（400）、CSCF が宛先を決めないスキームの Request-URI（416）、Contact が SIP URI として読めない 2xx、Contact の tel URI です。ふつうの通話と [失敗の応答を決めるノード](#失敗の応答を決めるノード) の失敗は、この節を読まなくても分かります。初めて読むときは飛ばしてかまいません。

| 場合 | 決める関数 | 見る条件 | 応答 | 確かめる試験 |
| --- | --- | --- | --- | --- |
| SIP URI として読めない Request-URI | I-CSCF の `session`、S-CSCF の `terminating` と `forward`、P-CSCF の `initial` と `subsequent` | Request-URI が `sip.MalformedRequestURI` に当たる（読めない SIP URI か、スキームの無い文字列）か、要求の送り手が書いた先頭の Route か Request-URI が読めず、`sip.NextHop` が `sip.ErrMalformedNextHop` を返す | 400 Bad Request | `TestARequestURIWithAHostInBracketsThatIsNoIPv6AddressGets400`、`TestARequestWhoseNextHopDoesNotReadGets400`、`TestARequestURIWithNoSchemeGets400` |
| CSCF が宛先を決めないスキームの Request-URI | I-CSCF の `session`、S-CSCF の `terminating` と `forward`、P-CSCF の `initial` と `subsequent` | Request-URI が `ims.UnsupportedScheme` に当たる。URI として読めるが、SIP URI でも SIPS URI でも tel URI でもない。`forward` と `subsequent`、それに UE からの要求での `initial` がこの応答を返すのは、Route が残っておらず、Request-URI で宛先を決めるときだけ | 416 Unsupported URI Scheme | `TestARequestURIOfAnotherSchemeGets416`、`TestACallToAnotherSchemeThroughTheAS`、`TestARequestURIOfAnotherSchemeGets416AtThePCSCF` |
| Contact が SIP URI として読めない 2xx | SIP スタックの UAC の `receive2xx` と `abandonUnreadable`、B2BUA の `Answer` | 2xx が `sip.MalformedSIPURI` に当たる相手の Contact をダイアログに与える | 発信者の UA は ACK と BYE を送り、その通話は `sip.ErrUnreadableTarget` で終わる。MMTel AS のような B2BUA は 2xx の代わりに 500 Server Internal Error を発信者に返す | `TestA2xxWhoseContactDoesNotReadIsAcknowledgedAndThenEndedWithABYE`、`TestA2xxWhoseContactDoesNotReadThroughTheWholeIMS`、`TestA2xxWhoseContactDoesNotReadReleasesTheCall` |

ほかのスキームの Request-URI への 416 も、[失敗の応答を決めるノード](#失敗の応答を決めるノード) の 480 や 404 と同じように AS を通ります。この S-CSCF は iFC を当てたあとでスキームを確かめるので、UE 1 の `mailto:` への INVITE は MMTel AS に届きます。この順序はこの実装の選択で、理由は[標準が任せていることと、この実装の選択](#標準が任せていることとこの実装の選択)の表にあります。この 416 は S-CSCF が AS の新しい INVITE に応答したもので、プロキシは理解しないスキームに 416 を返すべき（`SHOULD`）と RFC 3261 16.3 の 2 がしている応答です。CSCF が宛先を決めるのは SIP URI、SIPS URI、tel URI だけです。パブリックユーザ識別子は SIP URI か tel URI です（TS 23.003 13.4）。

### Request-URI を読めない要求への応答

RFC 3261 16.3 の 1 は、転送に使う部分の構文が誤っている要求を、プロキシがエラーの応答で断るとし、応答コードは決めていません。スキームの無い文字列は Request-URI ではありません（25.1）。

この実装では、その Request-URI で宛先を決める CSCF が 400 Bad Request（RFC 3261 21.4.1）を返します。読めても利用者を指さない Request-URI は 404 Not Found（21.4.5）のままです。CSCF が宛先を決めないスキームの Request-URI には、16.3 の 2 が返すべき（`SHOULD`）とする 416 を返します。

### Contact が SIP URI として読めない 2xx

RFC 3261 12.1.2 は、UAC が 2xx の Contact の URI を相手の Contact（ダイアログの `RemoteTarget`）にするとしています。early dialog を確定させる 2xx では、RFC 6141 4.7 と 4.9 により、その Contact が相手の Contact を更新します。RFC 3261 12.2.1.1 は、ダイアログの中で送る要求の Request-URI をその URI にするとしています。ルートセットの先頭の URI に `lr` があれば、要求はその先頭の Route に送るので（8.1.2）、送るために Request-URI を読むことはありません。13.2.2.4 は、UAC が 2xx のそれぞれに ACK を送り、そのダイアログを続けないときは ACK のあとで BYE を送るとしています。UAC が読めない Contact をどう扱うかは、RFC に書かれていません。

この実装では、UAC は ACK を送り、続けてすぐに BYE を送ります。どちらの Request-URI も Contact に書かれていたままの URI にします。通話は `sip.ErrUnreadableTarget` で終わります。2xx が再送されると ACK をもう一度送り、2 度目の BYE は送りません。

ルートセットが空なら、送り先がその URI しか無いので、どちらも送れませんが、通話はやはり終わります。ACK を受けない着信者は 2xx を送り直し、64×T1 のあとで BYE を送ってセッションを終えます（13.3.1.4）。

先頭の URI に `lr` のあるルートセットがあれば、2 つの要求は Route の値に沿ってプロキシを通り、Route が残っていない最後のプロキシまで進みます。そのプロキシは読めない Request-URI では宛先を決められません（16.3 の 1）。この構成の最後のプロキシは着信者の P-CSCF で、その URI は P-CSCF が受け持つどの UE の Contact でもないので、IP の対応付けが無い要求と同じく、応答を返さずに捨てます。Request-URI で宛先を決めるプロキシなら、[Request-URI を読めない要求への応答](#request-uri-を読めない要求への応答) のとおり 400 を返します。どちらでも着信者には ACK が届かず、着信者の BYE には発信者が 481 を返します。

確立したダイアログで UA が送った re-INVITE や UPDATE への 2xx も、同じに扱います。12.2.1.2 は、Contact があれば（if present）、その 2xx の Contact の URI で相手の Contact を置き換えるとしています。この実装は SIP URI として読めない Contact も「ある」と読み、UA はその URI を取ってダイアログを終えます。name-addr として読めない Contact には URI が無いので、相手の Contact はそのまま残ります。

early dialog を確定させる 2xx も同じように読みます。Contact が無いか、URI を含まない Contact なら、ダイアログは early dialog の相手の Contact を保ち、通話は続きます。確定させる early dialog が無ければ、そうした 2xx はダイアログを作りません。

信頼性のある暫定応答の Contact が読めないときも、その URI が early dialog の相手の Contact になります（RFC 6141 4.7 と 4.9）。先頭の URI に `lr` のあるルートセットがあれば、その暫定応答への PRACK は Request-URI をその URI にして先頭の Route へ送られます。ルートセットが空なら PRACK は送れず、UA は送れなかったことをログに書くだけで何も送りません。PRACK を受けない着信者は暫定応答を送り直し、PRACK の無いまま 64×T1 が過ぎると、INVITE を 5xx で断ります（`SHOULD`、RFC 3262 3）。この時点では UA は通話を終えません。ダイアログを確定させる 2xx が相手の Contact をもう一度決め、その結果が読めない URI のときだけ通話が終わります。

### Contact の tel URI

RFC 3261 8.1.1.8、12.1.1、12.1.2 は、ダイアログを作る要求や応答の送り手に、Contact へ SIP URI か SIPS URI を入れるよう求めています。受け手にはスキームを確かめる決まりが無く、Contact の URI を相手の Contact にするとだけあります。

この実装では、UA は tel URI を相手の Contact にします。UAS は INVITE から、UAC は 2xx から取ります。ルートセットがあれば、その後にダイアログの中で送る要求は Request-URI を tel URI にして先頭の Route へ送られ、Route が残っていないプロキシが、その要求をどうするかを決めます。たとえば S-CSCF はダイアログの中の要求で Request-URI が tel URI のものに 404 Not Found を返します。ルートセットが無ければ、tel URI には送り先のホストが無いので、2xx への ACK もその後の要求も送れず、BYE は手元で通話を終えるだけになります。

## 試験で確かめていること

この章の説明は、次のコードと試験に照らして確かめたものです。どの試験も、このリポジトリの Go の試験として通ることを確かめています。図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。

### ふつうの通話とよくある失敗

- `internal/sip/dialog_test.go` の `TestUACDialogFromAProvisionalResponse`。To にタグのある 183 から UAC の early dialog が作られ、その ID が Call-ID と両端のタグに、ルートセットが応答の Record-Route を逆にしたものになることを確かめています。
- `internal/sip/prack_test.go` の `TestUASRetransmitsAReliableProvisionalUntilThePRACK`。`100rel` に対応した INVITE への 183 に `Require: 100rel` と RSeq が付き、PRACK が来るまで T1、2×T1 の間隔で同じ 183 が送り直されること、別の RSeq への PRACK が 481 になることを確かめています。同じファイルの `TestUASRejectsTheINVITEWithoutAPRACK` は、64×T1 のあいだ PRACK が来なければ INVITE が 500 で終わることを確かめています。
- `internal/ue/call_test.go` の `TestAnswerInTheReliable183`。着信者が信頼性のある 183 でアンサーを送り、SDP の無い 200 で応答しても、発信者が音声を送れることを確かめています。
- `internal/pcscf/session_test.go` の `TestOriginatingCallGoesThroughTheRelay`。P-CSCF が網へ出るオファーをコア側に、UE に届くアンサーをアクセス側に向けること、486 で INVITE が終わると中継ノードのコンテキストが無くなることを確かめています。同じファイルの `TestBYEThatIsRejectedKeepsTheMedia` は、500 で断られた BYE ではコンテキストが残ることを、`TestBYEAnswered481EndsTheMedia` は、481 が返った BYE ではコンテキストが無くなることを確かめています。
- `internal/pcscf/latch_test.go` の `TestOfferThatMovesTheUEAsksTheAccessTerminationToLatchAgain` と `TestOfferThatLeavesTheUEWhereItIsAsksForNoRelatch`。UE がメディアのアドレスを変えたオファーだけが、アクセス側のターミネーションにラッチし直しを求めることを確かめています。
- `internal/mmtel/relay_test.go` の `TestCallThroughTheAS`。MMTel AS が送り返す INVITE が自分の Call-ID を持ち、Route が `odi` の付いた S-CSCF になることと、発信者に 183、180、200 が届くことを確かめています。同じファイルの `TestCancelThroughTheAS` は、発信者が CANCEL すると、発信者には 487 が届き、着信者の INVITE も、発信者と同じ Reason の CANCEL で終わることを確かめています。
- `internal/ue/call_test.go` の `TestBusyCallee`、`TestCallToAnUnregisteredCallee`、`TestCallerGivesUpOnACalleeThatDoesNotAnswer`。IMS の全体を 1 つのプロセスで動かし、それぞれ 486、480、CANCEL のあとの 487 で通話が終わることを確かめています。この試験の網には MMTel AS が無く、未登録の着信者に未登録のサービスも無いので、480 を返すのは I-CSCF です。
- `internal/icscf/icscf_test.go` の `TestCallToAnUnregisteredCalleeGets480` と `TestCallToAnUnknownCalleeGets404`。LIA が未登録を示すと 480、利用者がいないと 404 になることを確かめています。
- `internal/scscf/unregistered_test.go` の `TestUnregisteredCalleeServices`。TERMINATING_UNREGISTERED の iFC の AS が INVITE をそのまま送り返すと、S-CSCF が 480 を返すことを確かめています。`internal/scscf/session_test.go` の `TestOriginatingCallToANumberWithoutENUMGets404` は、ENUM のレコードが無い番号が 404 になることを確かめています。

### early dialog の相手の Contact とルートセット

- `internal/sip/earlytarget_test.go` の `TestAReliableProvisionalResponseRefreshesTheTargetOfTheEarlyDialog`。Record-Route の付いた信頼性のある 180 が early dialog を作ったあと、信頼性のある 183 への PRACK が先頭の Route へ送られ、その Request-URI が、183 の Contact の URI になること、183 に Contact が無ければ 180 の Contact の URI になること、読めない URI なら書かれていたままの URI になることと、そのあとで Contact を読める 200 が来れば通話が続くことを確かめています。同じファイルの `TestAnUnreliableProvisionalResponseLeavesTheTargetOfTheEarlyDialog` は、別の Contact を持つ 2 つ目の信頼性の無い 180 が相手の Contact を変えないことを、`TestA2xxWithoutAContactKeepsTheTargetOfTheEarlyDialog` は、Contact の無い 200 や、name-addr として読めない Contact の 200 が、180 の early dialog を確定させ、ACK と BYE が 180 の Contact へ送られることを確かめています。`TestARepeatedOrOutOfOrderReliableProvisionalResponseRefreshesNothing` は、再送された信頼性のある 180 と、順番の飛んだ 183 には PRACK を送らず、相手の Contact も変えないことを、`TestAReliableProvisionalResponseRefreshesOnlyItsOwnEarlyDialog` は、分岐した INVITE が作った 2 つの early dialog のうち、183 の来た方だけが相手の Contact を変えることを、`TestAPRACKToATargetThatDoesNotReadWithoutARouteSetDoesNotGoOut` は、ルートセットが無いとき、Contact を読めない 183 への PRACK は送られず、通話は続いて、Contact を読める 200 への ACK まで進むことを確かめています。
- `internal/sip/dialog_test.go` の `TestA2xxRecomputesTheRouteSetAndTheTarget` と `TestA2xxWhoseRecordRouteDoesNotReadLeavesTheEarlyDialog`。early dialog を確定させる 2xx が、2xx の Record-Route を逆にしたものをルートセットにし、次の要求がそれを Route に入れることと、2xx の Contact の URI を相手の Contact にすることと、Record-Route を解析できない 2xx では early dialog がそのまま残ることを確かめています。`internal/sip/earlytarget_test.go` の `TestA2xxWhoseRecordRouteDoesNotReadEndsTheCall` は、そうした 2xx には ACK を送らず、通話が終わることを確かめています。

### 読めない URI と、ほかのスキーム

- `internal/ue/brackets_test.go` の `TestARequestURIWithAHostInBracketsThatIsNoIPv6AddressGets400`。IMS 全体を 1 つのプロセスで動かし、角括弧の中のホストが IPv6 アドレスでない Request-URI の INVITE と MESSAGE が、発信側の S-CSCF、I-CSCF、着信側の S-CSCF のどこで断られても 400 になり、着信者に届かないことと、利用者を指さない Request-URI が 404 になることを確かめています。`internal/pcscf/brackets_test.go` の `TestARequestWhoseNextHopDoesNotReadGets400` は、P-CSCF でも同じ 400 になることを、UE からの要求、ダイアログの中の要求、UE への要求について確かめています。
- `internal/ue/requesturischeme_test.go` の `TestARequestURIOfAnotherSchemeGets416` と `TestARequestURIWithNoSchemeGets400`。IMS 全体を 1 つのプロセスで動かし、`mailto:`、`im:`、`pres:`、`http:` の Request-URI の INVITE と MESSAGE が 416 に、スキームの無い文字列のものが 400 になることを、発信側の S-CSCF、I-CSCF、着信側の S-CSCF のそれぞれで確かめています。どれも着信者には届きません。ダイアログの中の BYE を S-CSCF に送っても同じ応答になることを確かめています。`internal/mmtel/requesturischeme_network_test.go` の `TestACallToAnotherSchemeThroughTheAS` は、`deploy/compose/hss.yaml` の iFC で、UE 1 の `mailto:` への INVITE が MMTel AS に届き、416 が UE 1 に返ることを確かめています。
- `internal/sip/contact2xx_test.go` の `TestA2xxWhoseContactDoesNotReadIsAcknowledgedAndThenEndedWithABYE`。ルートセットがあるとき、Contact を読めない 2xx への ACK と、そのあとの BYE が、Request-URI をその Contact の URI にして先頭の Route へ送られること、通話が `sip.ErrUnreadableTarget` で終わること、再送された 2xx には ACK をもう一度送り、2 度目の BYE は送らないことを確かめています。同じファイルの `TestA2xxWhoseContactDoesNotReadWithoutARouteSetSendsNothing` は、ルートセットが無ければ何も送らずに通話が終わることを、`TestA2xxToATargetRefreshWhoseContactDoesNotReadEndsTheCall` は、re-INVITE と UPDATE への 2xx でも最初の試験と同じになることを、`TestA2xxWhoseContactReadsKeepsTheCall` と `TestA2xxWithoutAContactCreatesNoDialog` は、読める Contact では通話が続くことと、early dialog が無いときに Contact の無い 2xx には ACK を送らないことを、`TestThe2xxSetsTheTargetOfTheEarlyDialog` は、先に来た 180 の Contact ではなく 2xx の Contact で決まることを確かめています。
- `internal/sip/telcontact_test.go` の `TestA2xxWithATelContact` と `TestAnInviteWithATelContact`。UAC と UAS のそれぞれで、Contact の tel URI が相手の Contact になることを確かめています。ルートセットがあれば、その後の要求（UAC の ACK と、どちらの側の BYE も）は Request-URI を tel URI にして先頭の Route へ送られ、無ければ何も送られず、BYE は手元で通話を終えます。`internal/ue/requesturischeme_test.go` の `TestARequestURIWithNoSchemeGets400` は、Request-URI が tel URI で Route の無い、ダイアログの中の BYE に、S-CSCF が 404 を返すことを確かめています。
- `internal/ue/contact2xx_test.go` の `TestA2xxWhoseContactDoesNotReadThroughTheWholeIMS`。IMS 全体を 1 つのプロセスで動かします。発信者の通話は `sip.ErrUnreadableTarget` で失敗し、ACK も BYE も着信者に届きません。着信者は 64×T1 のあとで BYE を送って通話を終え、発信者はその BYE に 481 を返します。その時点でも、発信者の BYE には応答が来ていません。`internal/b2bua/contact_test.go` の `TestA2xxWhoseContactDoesNotReadReleasesTheCall` は、そうした 2xx のとき、B2BUA の発信者が 500 を受け、着信者の通話も終わることを確かめています。

## 手順書とスライドで見る

実際のキャプチャで同じ通話を見たいときは、手順書の [発信する](../../guide/ja/call.md#発信する) に、話し中、未登録、存在しない番号の試し方があります。各手順の見るヘッダは [8. UE 2 がオファーにアンサーを返す（信頼性のある 183）](../../guide/ja/call.md#8-ue-2-がオファーにアンサーを返す信頼性のある-183) から [13. UE 1 が切断する（BYE）](../../guide/ja/call.md#13-ue-1-が切断するbye) までにあります。応答の前に切る CANCEL は、[HTTP で UE を操作する](../../guide/ja/call.md#http-で-ue-を操作する) の手順で、鳴っているあいだに切ると見られます。スライドでは [通話のデッキ](../../../slides/decks/ja/05-call.md) の「183 と PRACK の全体の形」から「失敗の例（存在しない番号）」までのシーンが、この章の図を段階に分けて見せます。

次の章では、この章の B2BUA である MMTel AS が通話の利用者ごとに動かす付加サービスと、その結果を決める条件を見ます。[iFC と MMTel AS の付加サービス](mmtel.md)
