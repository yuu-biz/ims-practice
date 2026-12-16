# メディアの再交渉が失敗したとき

UE が通話中に音声の受信ポートを A から B に変えるとします。P-CSCF は re-INVITE のオファーを転送する前に、メディア中継ノードの送り先を B に変えます。相手がアンサーを返す前に 488 で断ると、合意したポートは A のままなのに、中継ノードは B へ送ります（RFC 3261 14.1。UPDATE は RFC 3311 5.3）。

![中継先が A へ戻った応答を待って、P-CSCF が 488 を UE 1 へ渡す](figures/05-call.rollback.forwarded.svg)

図は UE 1 側の区間を示します。A と B は説明用のポートです。488 を受け取った P-CSCF は、中継先が A に戻ったことを HTTP の 200 応答で確かめてから、UE 1 に 488 を渡します。

再交渉が失敗したとき、中継ノードをどの状態へ戻し、呼を続けるか終えるか。この章はこの問いに答えます。

この実装での結論を先に示します。P-CSCF が呼を続けるのは、中継ノードの設定が最後に成立したオファーとアンサーに一致していると分かる場合です。そのため、2xx 以外の応答をオファーした側へ渡す前に、中継ノードを戻します。中継ノードを戻せないとき、または中継ノードが本当に変えたのかが分からないときは、SIP の合意とメディアの経路が食い違ったままになります。そのときは、両方の当事者に BYE を送って呼を終わらせます。どこへ戻すかは、re-INVITE の中で信頼性のある暫定応答がアンサーを運んでいたかどうかで変わります。

この章では、失敗を 4 つに分けます。オファーが断られたとき、応答が来ないとき、中継ノードが変えたかどうか分からないとき、戻す操作そのものが失敗したときです。2xx がオファーを運び、ACK がアンサーを運ぶ、オファーの無い re-INVITE は、別の節で扱います。章は、標準が決めていること、守る性質、失敗の場合ごとの判断、選べる方法、この実装の判断と限界の順に進みます。方法は、先に戻す、呼を終える、新しい設定のままにする、の 3 つを比べます。

## この章で扱う構成と前提

例にするのは `deploy/compose` の構成で、メディア中継ノード（IMS-AGW）を制御するのは、P-CSCF の機能の 1 つである IMS-ALG です。P-CSCF は中継ノードに、呼ごとのコンテキストを `Add` で作らせ、ターミネーションの送り先を `Modify` で伝え、`Subtract` で解放させます。アクセス側のターミネーションは UE に面し、コア側のターミネーションは網の側に面します。`deploy/interconnect` の IBCF と TrGW も、同じ規則で動きます。違うところは章の後半で述べます。

オファーとアンサー、re-INVITE、信頼性のある暫定応答と PRACK は、[通話のトランザクション、ダイアログ、メディアの交渉](call-signaling.md) で扱います。IBCF と TrGW は [網間接続](interconnect.md) で、P-CSCF の台が共有する保存先は [複数台と障害で引き継ぐもの](design-shared-state.md) で扱います。

この章が引く仕様は RFC 3261、RFC 3262、RFC 3264、RFC 3311、RFC 3312、RFC 6141、RFC 6337、TS 24.229 V18.11.0、TS 29.214 V20.0.0 です。表の中のポート A、B は説明のための例で、キャプチャの値ではありません。

## 標準が決めていることと、決めていないこと

標準が決めていることは、セッションの状態です。

- 2xx 以外の最終応答を受け取ると、セッションは要求の前のままです（re-INVITE は RFC 3261 14.1、UPDATE は RFC 3311 5.3）。
- 408 か 481 を受け取ったとき、または応答がまったく来なかったとき、UAC はダイアログを終わらせるべきです（RFC 3261 12.2.1.2。14.1 と RFC 3311 5.3 もこれを繰り返しています）。
- アンサーは 2xx か信頼性のある暫定応答に入ります。同じアンサーを、それより前の暫定応答に入れてもかまいません（RFC 3261 13.2.1）。
- re-INVITE の中で変更をもう実行した UAS は、誤りの応答ではなく 2xx を返すべきです（RFC 6141 3.3）。変更が実行されたとされるのは、そのストリームのプリコンディションの無いオファーとアンサーが成立したときか、新しいパラメータでメディアを送るか受け取ったときです。プリコンディションのあるオファーとアンサーは、成立しただけでは実行に数えません（同じ節）。変更が実行されたのに返された誤りの応答は、実際にはセッションを戻す変更を求めるもので、UAC はそれを断れません（RFC 6141 3.2）。UAC は re-INVITE の前のセッションに戻り（RFC 6141 3.7）、両者のセッションの見方を確かにそろえるために、新しいオファーを送ります（RFC 6141 3.4）。
- re-INVITE が誤りの応答で終わると、re-INVITE を送る前のセッションのパラメータが残ります。re-INVITE を送ってから失敗するまでの間に、UPDATE などでオファーとアンサーがいくつ済んでいても、変更したパラメータでメディアをやり取りしていても同じです（RFC 3261 14.1、RFC 6337 3.4）。誤りの応答は re-INVITE の中のトランザクションにも及びます（RFC 6141 3.1）。その中のプリコンディションのあるオファーとアンサーは、何も実行しません（RFC 6141 3.3）。UE がリソースを確保したことを伝える UPDATE（RFC 3312 7）がその例です。プリコンディションの無いオファーとアンサーが済んだあとなら、RFC 6141 3.3 に従う UAS は 2xx を返したはずです。そのため誤りの応答は、RFC 6141 3.3 に従わない UAS か、行き違ったメッセージのあとに来たものです（RFC 6141 3.7）。そのとき UAC は re-INVITE の前のセッションをもう一度オファーします（RFC 6141 3.4、RFC 6337 3.4）。
- re-INVITE への誤りの応答より前にオファーを送り、そのあとでアンサーが届く UPDATE の扱いは、決まっていません。要求の行き違いの規則は、UPDATE と re-INVITE への 2xx 以外の最終応答との行き違いを扱わず、UAC の新しいオファーに任せています（RFC 6141 3.5、3.4）。RFC 6141 3.7 の図 5 がそのような行き違いの例です。UAS が re-INVITE を失敗させてから UPDATE を送り、その UPDATE が途中で誤りの応答を追い越します。両者のセッションの見方は、UAC が新しくオファーするまで食い違います。
- プリコンディションを使う UE は、セッションの変更に必要なリソースを網が確保できないとき、CANCEL で変更をやめます（TS 24.229 6.1.4.2 の項目 b）。取り消された re-INVITE も、2xx 以外の応答で終わります。この取り消しは、信頼性のある暫定応答がプリコンディションのあるアンサーを運んだあとに来ることもあります。そのアンサーだけでは変更は実行されたことにならず（RFC 6141 3.3）、487 のあとのセッションは re-INVITE の前のものです。

決めていないのは、中継ノードの扱いです。TS 24.229 6.7.2.1 は、IMS-ALG がオファーを受けたら中継ノードのアドレスで新しいオファーを作るよう定めていますが、そのオファーが断られたときの手順はありません。中継ノードの送り先を、オファーのときに変えるかアンサーのときに変えるかも、決めていません。中継ノードが応答しないときにどうするかも同じです。これらはこの実装が選ぶことです。

呼を終わらせる手順は TS 24.229 にあります。P-CSCF が既存のセッションを解放するときの BYE の作り方は 5.2.8.1.2 にあります。ただし、5.2.8.1.2 が解放のきっかけとして挙げるのは、無線やベアラのリソースを失ったとき、信号のベアラを失ったとき、応答に入ったオファーがローカルポリシーに合わないとき、の 3 つです。中継ノードの失敗はその中にありません。この場合に 5.2.8.1.2 の BYE を使うのは、この実装の選択です。IBCF には別の規定があります。トランスポートプレーンを制御する IBCF は、TrGW などからトランスポートプレーンの誤りを知らされたら、両側に BYE を送ってよい、とされています（5.10.2.4、5.10.3.4）。

## 合意と中継ノードの設定が同時に決まらない理由

SIP の合意は、アンサーが届いたときに成立します。re-INVITE のオファーへのアンサーは 2xx か、信頼性のある暫定応答に入ります（RFC 3261 13.2.1、14.1、RFC 3262 5）。中継ノードの設定は、P-CSCF が `Modify` を送ったときに変わります。こちらは中継ノードへの別の要求です。2 つは別のノードで、別の時刻に起きます。

P-CSCF は、届いたオファーをそのまま先へ渡しません。IMS-ALG は、中継ノードのアドレスを書いた自分のオファーを作って渡します（TS 24.229 6.7.2.1）。この実装はそのときに、オファーした側に面したターミネーションへ、オファーのアドレスを `Modify` で伝えます。そのため、オファーが P-CSCF を通ってから応答が戻るまでのあいだ、中継ノードの設定が、SIP の合意より先に変わっています。

オファーした側にとって、この先回りは問題になりません。RFC 3264 8.3.1 は、ポートを変えるオファーを送った側に、オファーを送った時点から古いポートと新しいポートの両方で受けられるよう求めています。困るのはオファーが断られたときです。2xx 以外の最終応答のあと、セッションは要求を送らなかったときと同じです（RFC 3261 14.1、RFC 3311 5.3）。オファーした側は最後のオファーとアンサーが示す先でメディアを受け、新しいポートで待ち続ける理由はありません。アンサーがストリームを断った場合については、RFC 3264 の同じ節が、断られたことを受け取った時点で新しいポートの用意をやめてよいと明記しています。断られた応答が UE に届いたあとも中継ノードが新しいポートへ送り続けると、UE はその音声を受けないかもしれません。SIP の信号には何の誤りも出ないまま、片方向の音声が消えます。

## 3 つの状態を分ける

ポート B を提案した直後なら、SIP で最後に合意したのはまだ A です。その間に、中継ノードの送り先だけが B に変わり得ます。下の表は、この食い違いを判断するときにどの値をどこから読めるかを示しています。

| 状態 | 意味 | P-CSCF での置き場 | IBCF での置き場 |
| --- | --- | --- | --- |
| 最後に成立したオファーとアンサー | SIP のうえで、各当事者がメディアを受けるアドレス | ダイアログの記録の `AccessRemote` と `CoreRemote`。台が共有する保存先にある。PCRF について、最後にメディアを渡したオファーとアンサーを `Authorized` に置く | 呼の `agreed`。台のプロセスのメモリにある |
| 提案中のオファー | 送ったが、まだアンサーの無いオファーのアドレス | その要求を扱う処理の中の `offered`。信頼性のない暫定応答の SDP は `previewed`。オファーの無い re-INVITE が 2xx か信頼性のある暫定応答で受けたオファーは、ダイアログの記録の `PendingOffer`。それに応答する ACK か PRACK が来たあとも、送り直しに備えて `Authorized` を付けて持つ。消えるのは、その re-INVITE の SDP の無い ACK が来たときか、次の re-INVITE の応答のオファーが代わりに入ったとき | 呼の `requests`。要求ごとに、アンサーがどこまで来たか（`imsalg.Answer`） |
| 中継ノードのいまの設定 | 各ターミネーションが実際に送っている先 | 中継ノードの中だけ。P-CSCF は尋ねられない | TrGW の中。IBCF はコピーを `sends` に持つ |

UE がポート A で受けている通話で、UE がポート B へ移る re-INVITE を送り、相手がアンサーを返さずに 488 で断った場合を、時刻の順に並べます。アクセス側のターミネーションだけを見ます。

| 時点 | 最後に成立した | 提案中 | 中継ノードの設定 |
| --- | --- | --- | --- |
| re-INVITE の前 | A | なし | A |
| re-INVITE が P-CSCF を通った | A | B | B（オファーで `Modify`） |
| 488 が P-CSCF に届いた | A | B（ここで終わる） | B → A（戻す `Modify`） |
| 488 が UE に届いた | A | なし | A |

488 が届けば、UE はオファーで提案したポート B で受けるのをやめ、次のオファーを送れます。

## 守る性質

この実装の P-CSCF と IBCF は、再交渉がどこで失敗しても、次の性質を崩さないように作っています。このあとの節の判断は、どれもこのどれかを守るためのものです。

1. **呼を続けるのは、中継ノードの設定が最後に成立したオファーとアンサーに一致していると分かるときだけ**: 一致させられないか、一致しているかが分からなければ、呼を終わらせます。
2. **2xx 以外の応答は、中継ノードを戻してから渡す**: その応答のあと、セッションは要求の前のものになり（RFC 3261 14.1、RFC 3311 5.3）、応答を受け取った当事者が新しいアドレスで待ち続ける理由はないためです。
3. **何も変えていないと分かるときだけ、要求を断って呼を残す**: 中継ノードが誤りで応答したときと、P-CSCF が中継ノードに何も頼まなかったときです。応答が来ないことを、何も変わらなかったことと取り違えません。
4. **PCRF に伝えるのは、成立したオファーとアンサーのメディア**: 信頼性のある暫定応答にアンサーが入った re-INVITE が、そのあと誤りの応答で終われば、re-INVITE の前のメディアを PCRF にもう一度渡します。
5. **P-CSCF は、中継ノードが受け取らなかった最終応答の 2xx も先へ渡し、そのあとで呼を終える**: 2xx に入ったアンサーやオファーは、誰も断れないためです。BYE が 2xx を追い越さないようにします。IBCF は、TrGW が 2xx の SDP を受け取らないとき、その 2xx を渡しません。その SDP は、TrGW の向こうにある、2xx を送った側のアドレスを示すためです。応答を待っている要求に 500 を返し、両方へ BYE を送って呼を終えます。
6. **戻す先は、次の要求を扱う台が読める場所に置く**: P-CSCF は成立したアドレスを、台が共有する保存先のダイアログの記録に置きます。IBCF では呼の中の要求がいつも同じ台に戻るので、その台のメモリに置きます。

## アンサーが成立したときに記録するもの

このあとの節の判断は、P-CSCF がアンサーを受けたときに記録した値を読みます。最後に成立したアドレスは、P-CSCF ではダイアログの記録 `RelayContext` にあります。

[internal/pcscf/dialog.go](../../../internal/pcscf/dialog.go)

```go
	// AccessRemote and CoreRemote are where the access and the core
	// termination send for the last offer and answer that are done: where
	// the UE, and the party on the network side, take their media. A
	// request whose offer gets no 2xx leaves the session as it was before
	// the request (RFC 3261 14.1, RFC 3311 5.3), and the termination that
	// the offer moved goes back there (goBack). After an answer in a
	// reliable provisional response, such a failure takes both
	// terminations back, save one that sends for the offer of another
	// request on its way (AccessOffer), and the Dialog keeps the addresses
	// before the re-INVITE again (takeBack). The relay cannot be asked,
	// and the next request of the dialog may pass another P-CSCF
	// instance, so the Dialog keeps them. Not valid in a Dialog of a
	// P-CSCF that kept neither.
	AccessRemote netip.AddrPort
	CoreRemote   netip.AddrPort
	// AccessOffer and CoreOffer name the request whose offer the access
	// and the core termination send for, from the moment the P-CSCF
	// passes that offer on until its answer is done or the request has
	// ended (renegotiate), or nil. AccessRemote or CoreRemote stay those
	// of the last offer and answer that are done meanwhile. The party
	// that offered is ready to receive both there and where its offer
	// says from the moment it sent it (RFC 3264 8.3.1), so the
	// termination may send for the offer. A re-INVITE whose error undoes
	// its offer and answer leaves such a termination as it is, so that
	// the relay is where the Dialog says once the 2xx of the other
	// request brings its answer. That offer has done no offer and answer
	// yet (RFC 3264 4), so the error has none of it to undo. A party is
	// not to offer again before its last offer has its answer (RFC 3264
	// 4), so each termination has at most one (offering).
	AccessOffer *RequestOffer
	CoreOffer   *RequestOffer
```

コメントが、この値を保存先に置く理由を 2 つ挙げています。1 つは、中継ノードの制御の操作が `Add`、`Modify`、`Subtract` だけで、いまの設定を尋ねる操作が無いことです。もう 1 つは、同じダイアログの次の要求が、別の P-CSCF の台を通るかもしれないことです。どの台が応答を扱っても戻せるように、戻す先を台の外に置きます。`AccessOffer` と `CoreOffer` は、オファーにまだアンサーが来ていないあいだ、ターミネーションがどの要求のオファーに従って送っているかを示します。あとの[誤りの応答のあとにアンサーが届く UPDATE](#誤りの応答のあとにアンサーが届く-update) で使います。

オファーを運ぶ要求では、この値が書き換わるのは、アンサーが成立したときだけです。P-CSCF が応答の SDP を中継ノードに通した直後の処理です。PCRF が変わったメディアを知らされるのも、このときだけです。オファーの無い re-INVITE では順が逆になります。これは後の [オファーの無い re-INVITE](#オファーの無い-re-invite) で扱います。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
		kind := imsalg.ResponseOf(resp)
		done := stage.Done()
		stage = stage.Next(kind, true)
		if kind == imsalg.Unreliable {
			// The SDP of a provisional response that is not reliable is no
			// answer (RFC 3261 13.2.1). The relay sends where it says, so
			// that early media of the session being renegotiated reaches the
			// party that offered, and goBack takes that back when the request
			// fails. Nothing else of the session follows it: the media that
			// the dialog keeps and that the PCRF has authorised stay those of
			// the last offer and answer that are done, which is what the
			// session carries until this offer is answered.
			previewed = sent
			return
		}
		// Once the answer is done, the SDP of a later response repeats it
		// (RFC 6337 3.1.1). A UAS sends every SDP of its responses the
		// same, or none after the answer in a reliable one (the UAS
		// behavior there). One whose later SDP differs has had it go
		// through the relay above all the same, so the termination facing
		// that UAS sends where the later SDP says, while the Dialog keeps
		// the first one, which is the one that the UAC holds to.
		if !done && d.Relay != nil {
			_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(d *Dialog) {
				if d.Relay != nil {
					d.Relay = d.Relay.agreeing(facingSender(toUE), offered).agreeing(facingSender(!toUE), sent).settling(mine)
				}
			})
			if err != nil {
				// The response goes on; a later offer that gets no 2xx puts
				// the relay back where the offer and answer before this one
				// said.
				log.Warn("the dialog keeps the offer and answer before this one: the store failed", "error", err.Error())
				unrecorded = true
			} else {
				settled = true
			}
		}
		if !done {
			carried = sent
		}
		// A 2xx to a re-INVITE comes again until its ACK arrives.
		if authorized || d.PolicySession == "" || p.policy == nil {
			return
		}
		authorized = true
		media := AuthorizedMedia{UE: ue, SDP: policy.OfferAnswer{Offer: offer, Answer: ueSide(received, resp.Body, !toUE), UEOffered: !toUE}}
		_, err = p.policy.AuthorizeMedia(context.Background(), policy.MediaRequest{
			Session:   d.PolicySession,
			UE:        media.UE,
			SDP:       media.SDP,
			Subscribe: mediaEvents,
		})
		if err != nil {
			log.Warn("the PCRF refused the changed media", "policy_session", string(d.PolicySession), "error", err.Error())
			return
		}
		log.Info("changed media authorised", "policy_session", string(d.PolicySession))
		p.noteAuthorized(d.Key, media, log)
```

入力は、要求への応答 `resp` と、その SDP を中継ノードに通した結果 `sent`（応答した側がメディアを受けるアドレス）です。`imsalg.ResponseOf` が応答の種類を見分け、`stage.Next` が `stage` を進めます。`stage` は、アンサーがどこまで来たか（`imsalg.Answer`）です。`true` は、要求が自分のオファーを運ぶことを表します。`done` は、この応答の前にアンサーがもう成立していたかどうかです。信頼性のない暫定応答の SDP（`imsalg.Unreliable`）は、アンサーではありません（RFC 3261 13.2.1、14.1）。同じアンサーを先に見せているだけで、`stage` は `Previewed` より先へ進みません。中継ノードはもうその SDP のアドレスへ送っています。再交渉中のセッションの early media を、オファーした側へ届けるためです。そのアドレスは、あとで戻せるように `previewed` に保持します。それ以外は何も変えません。関数はそこで戻り、成立したアドレスは最後のオファーとアンサーのままで、PCRF にも何も伝えません。2xx か信頼性のある暫定応答なら、アンサーがまだ成立していなければ、オファーのアドレス `offered` と応答した側のアドレス `sent` を、成立したアドレスとして保存先に書きます。`stage` は `Answered` になり、戻すときのために `sent` を `carried` に保持します。書き込みに失敗しても、応答は先へ進みます。中継ノードはこのアンサーを受け入れたのに、ダイアログの記録には残らなかったことを、`unrecorded` が覚えます。その場合、このあとのオファーが断られると、中継ノードはこの 1 つ前の成立したアドレスへ戻ります。これはこの実装の限界の 1 つです。

PCRF が変わったサービス情報を受け取るのは、そのあとです。ダイアログの PCRF のセッションで伝えます（TS 29.214 A.1、4.4.2）。この情報は、オファーとアンサーが成立したセッションのメディアを表し、網はそこに書かれたメディアのリソースを確保します。信頼性のない 183 の SDP でこれを送ると、そのあと要求が失敗したときに、セッションが一度も受け入れていないオファーのメディアのためにベアラが確保されたまま残ります。`authorized` は、ACK が届くまで繰り返し届く re-INVITE の 2xx で、同じ情報を 2 回送らないためのものです。PCRF がメディアを受け取ったら、`noteAuthorized` がそれを `takeBack` のために、ダイアログの記録の `Authorized` に置きます。最初の INVITE は違います。守るべき前のメディアが無いので、P-CSCF は信頼性のない 183 のアンサーも PCRF に伝え、呼の early media にベアラを用意します（[VoLTE の登録と通話](volte.md#通話のメディアの-aar)）。

## オファーが断られたとき

相手が 488 で断るときも、UE が取り消して相手が 487 を返すときも、P-CSCF から見ると同じ「2xx 以外の最終応答」です。P-CSCF は、ダイアログの中の要求を転送したあと、最終応答を次の順に扱います。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	final, err := st.ProxyWith(out, relay, targets...)
	if final != nil {
		// Proxy passes on a 2xx to an INVITE itself, and leaves every
		// other final response to its user.
		relay(final)
	}
	unanswered(final, err)
	ims.Finish(st, final, err)
	answered(final, err)
```

`unanswered` が中継ノードを戻し、`ims.Finish` が応答をオファーした側へ渡し、`answered` が必要なら呼を解放します。戻す処理が、応答を渡す処理より前にあります。

### 応答を渡す前に中継ノードを戻す

`unanswered` の中身は次のとおりです。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	unanswered = func(final *sip.Message, err error) {
		// The request has ended. A final response has had answer forget
		// its offer already; this is for a request that ended without one,
		// such as one that timed out.
		settle()
		if releasing != noRelease || answeredWith2xx(final, err) {
			return
		}
		// The session is as it was before the request (RFC 3261 14.1), on
		// both sides once a provisional response has shown or carried an
		// answer.
		back := stage.Rollback(true)
		moved := previewed
		if stage.Done() {
			moved = carried
		}
		// The last offer and answer that are done are those that the
		// Dialog keeps now: another request, such as a re-INVITE whose
		// answer crossed this UPDATE (RFC 6337 4.1), may have done one
		// since this request came. Only an Undo goes back to the Dialog as
		// it was then, before the offer and answer of this request, and
		// takeBack has the Dialog keep that again. The offers and answers
		// of other requests within this one go with it, such as those of
		// an UPDATE (imsalg.Rollback.Undo), so each termination goes from
		// where it sends now (sendingFrom).
		//
		// A termination that sends for the offer of another request that
		// has no answer yet, such as an UPDATE within this one that the UAS
		// sent before its error, stays where that offer has it send, so that
		// the answer of that request or its failure moves it later. That
		// offer has done no offer and answer (RFC 3264 4), so this failure
		// has none of it to undo. now is the Dialog that tells it.
		rc, uac, uas := d.Relay, offered, moved
		var now *RelayContext
		switch {
		case back.Undo:
			if now = p.takeBack(d, log); now != nil {
				uac = sendingFrom(d.Relay, now, facingSender(toUE), offered, unrecorded)
				uas = sendingFrom(d.Relay, now, facingSender(!toUE), moved, unrecorded)
			}
		default:
			rc = p.relayNow(d, log)
			now = rc
		}
		if now != nil {
			back.FacingUAC = back.FacingUAC && !now.awaitsOther(facingSender(toUE), mine)
			back.FacingUAS = back.FacingUAS && !now.awaitsOther(facingSender(!toUE), mine)
		}
		if (back.FacingUAC && !p.goBack(rc, facingSender(toUE), uac, log)) ||
			(back.FacingUAS && !p.goBack(rc, facingSender(!toUE), uas, log)) {
			releasing = releaseWhenEnded
		}
	}
```

何もしないのは、2xx で終わったときと、P-CSCF が呼の解放をもう決めていたとき（`releasing` が `noRelease` でない）です。2xx で終わったかどうかは、`answeredWith2xx` が `ProxyWith` の返したものから見分けます。2xx は `final` として返るか、re-INVITE なら `ProxyWith` が自分で先へ渡し、そのときは最終応答も誤りも返しません。それ以外では、オファーを運ぶ要求について何を戻すかを、`stage.Rollback(true)` が `back` として返します。信頼性のある暫定応答が運んだアンサーのあと（`Answered`）は、両方のターミネーションを戻し、そのオファーとアンサーを無かったことにします。これは、このあとの小節で扱います。

そのようなアンサーの前は、オファーした側、つまり要求の UAC に面したターミネーションを `offered` から戻します（`FacingUAC`）。信頼性のない暫定応答の SDP で動かしたもう一方のターミネーションも、`previewed` から戻します（`FacingUAS`）。PCRF には、このオファーのこともその SDP のことも伝えていないので、PCRF の側で戻すものはありません。P-CSCF が最後に PCRF に伝えたのは、いまも最後に成立したオファーとアンサーのメディアです。どちらかのターミネーションが戻らなければ、`releasing` を `releaseWhenEnded` にします。応答を渡したあとで呼を解放するという意味です。

戻す先は、要求が失敗した時点でダイアログの記録にある、成立したアドレスです。`relayNow` がそれを保存先から読みます。要求が来たときの記録 `d` ではありません。この 2 つは、その間にほかの要求がオファーとアンサーを終えたときに食い違います。RFC 6337 4.1 に、そうなる順序の例があります。相手が UE の re-INVITE へのアンサーを入れた 2xx を送り、続けて自分のオファーを入れた UPDATE を送って、2 つが行き違う場合です。UE の re-INVITE にはまだ ACK が無いので、UE は UPDATE を 491 で断ります。RFC 3311 5.3 によれば、UPDATE が失敗したあとのセッションのパラメータは、UPDATE を送らなかった場合と同じです。つまり、re-INVITE とその 2xx のセッションです。そのため、UPDATE のオファーが動かしたコア側のターミネーションは、re-INVITE の前のアドレスではなく、その 2xx のアンサーへ戻ります（`internal/pcscf/interleave_test.go` の `TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer`）。P-CSCF はターミネーションがいまどこへ送っているかを中継ノードに問い合わせられないので、すでに送っている先への `Modify` を送ることがあります。`d` に戻すのは `Undo` のときだけです。この要求のオファーとアンサーが無かったことになり、その前のものが再び最後のものになるためです。この要求の中のほかの要求が済ませたオファーとアンサーも無かったことになるので、各ターミネーションは、それまで記録が示していた送り先から戻ります。その送り先は `takeBack` が返します。あとの小節で扱います。

この規則は `imsalg` にあります。IBCF も要求ごとに同じ段階を持ち、同じ `Rollback` を使います（[この実装の判断と限界](#この実装の判断と限界)）。

[internal/imsalg/answer.go](../../../internal/imsalg/answer.go)

```go
func (a Answer) Rollback(offerInRequest bool) Rollback {
	switch {
	case a == Answered:
		return Rollback{FacingUAC: true, FacingUAS: true, Undo: true}
	case !offerInRequest:
		return Rollback{FacingUAS: a == Previewed || a == Offered}
	}
	return Rollback{FacingUAC: true, FacingUAS: a != Unanswered}
}
```

アンサーがまだ無いとき（`Unanswered`）に中継ノードを動かしたのは、要求のオファーだけです。そのため、UAC に面したターミネーションだけを戻します。信頼性のない 183 のあと（`Previewed`）は、もう一方も戻します。成立したアンサーのあと（`Answered`）は両方を戻し、`Undo` は、成立したオファーとアンサーを無かったことにするという意味です。オファーの無い re-INVITE では、オファーとアンサーがまだ成立していないあいだは、応答が動かしたターミネーションだけを戻します。信頼性のない 183 のあと（`Previewed`）と、信頼性のある 183 のオファーにまだ PRACK が答えていないとき（`Offered`）です。PRACK がそのオファーに答えると、オファーとアンサーは成立し（`Answered`）、オファーのある要求と同じように取り消します。これは後の [オファーの無い re-INVITE](#オファーの無い-re-invite) で扱います。

戻す操作は `goBack` です。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
func (p *PCSCF) goBack(rc *RelayContext, side agw.TerminationID, offered netip.AddrPort, log *slog.Logger) bool {
	if rc == nil {
		return true
	}
	agreed := rc.agreed(side)
	if !offered.IsValid() || !agreed.IsValid() || offered == agreed {
		return true
	}
	relay, err := p.relayOf(*rc)
	if err == nil {
		ctx, cancel := relayContext()
		err = relay.Modify(ctx, rc.ID, side, agw.TerminationRequest{Remote: agreed, Latch: relatching(side, offered, agreed)})
		cancel()
	}
	if err != nil {
		log.Warn("the media relay does not go back to the last offer and answer: the P-CSCF releases the dialog",
			"context", rc.ID, "termination", string(side), "error", err.Error())
		return false
	}
	log.Info("the media relay sends where the last offer and answer said again", "context", rc.ID, "termination", string(side), "remote", agreed.String())
	return true
}
```

入力は、ダイアログの記録にある中継ノードのコンテキスト `rc`、戻すターミネーション `side`、オファーが動かしたアドレス `offered` です。最初の条件で、戻す必要の無い場合を除きます。オファーがアドレスを変えなかったとき（ポートを変えない保留など）は、`offered` と成立したアドレスが同じなので、`Modify` を送りません。必要なときだけ、成立したアドレスを `Remote` にした `Modify` を 1 回送ります。戻すことも、アドレスを動かすことに変わりはないので、アクセス側のターミネーションには、オファーのときと同じくラッチし直しも求めます（`relatching`）。ラッチしたターミネーションは、`Remote` を変えるだけでは送り先を変えないからです。オファーの前のアドレスに戻った UE から届くパケットに、ターミネーションがついていきます（`internal/pcscf/latch_test.go` の `TestRejectedOfferAsksTheAccessTerminationToLatchBack`）。この `Modify` は、オファーのときと同じく、中継ノードへの要求ごとの期限の中で応答を待ちます。期限は `agw.RequestTimeout` の 2 秒です。

### 信頼性のある暫定応答にアンサーが入ったあとは両側と PCRF を戻す

re-INVITE への信頼性のある 183 にアンサーが入っていたときは、中継ノードがそのアンサーを受け取り、ダイアログの記録と PCRF にもそのアンサーが渡り、`stage` は `Answered` になります。このとき `Rollback` は両方のターミネーションと `Undo` を返します。プリコンディションの有無によらず、そのオファーとアンサーは成立しています。それでも誤りの応答のあと、セッションは re-INVITE の前のままです（RFC 3261 14.1、RFC 6337 3.4）。

プリコンディションの有無で違うのは、アンサーの意味と、誤りの応答を返す UAS です。プリコンディションのあるアンサーは、新しいメディアの用意ができたことを示すだけです（RFC 6141 3.3）。そのあと UAS が、自分の網でリソースを確保できずに 580 を返したとき（TS 24.229 6.1.4.3）や、自分の網で確保できなかった UE の CANCEL のあとに 487 を返したとき（6.1.4.2 の項目 b）は、何も実行していません。プリコンディションの無いアンサーは変更を実行しています（同じ節）。RFC 6141 3.3 はこのような UAS に 2xx を返すよう求めていますが、それでも re-INVITE が 488 で終わることがあります。その UAS がこの節に従わないか、メッセージが行き違った場合です（RFC 6141 3.7）。この誤りの応答は、実際にはセッションを戻す変更を求めるもので、UAC はそれを断れず（RFC 6141 3.2）、re-INVITE の前のセッションに戻ります。変更は実行されていたので、UAC はそのセッションにできるだけ近い新しいオファーを送ります（RFC 6141 3.4）。この実装の UE はこれを re-INVITE で送ります。どちらの場合も、誤りの応答のあとのセッションは re-INVITE の前のもので、UAC はそれ以降、そのセッションが示す先でメディアを受けます。P-CSCF が従うのはこのセッションなので、応答を渡す前に中継ノードをそこへ戻します。UAS も戻ったかどうかは、P-CSCF には分かりません。メッセージが行き違ったときや、UAS が RFC 6141 3.3 に従わないときは、UAS が別のパラメータのままのことがあります。UAC が新しいオファーを送るのはそのためです（RFC 6141 3.4）。このオファーで UAS もそのセッションにそろいます。オファーは、ほかのオファーと同じく中継ノードを通ります。

その間に re-INVITE の中の UPDATE がオファーとアンサーを済ませていることがあります。UE がリソースを確保したことを伝える UPDATE（RFC 3312 7）のように、プリコンディションのあるものは何も実行しません（RFC 6141 3.3）。メディアをもう一度動かす UPDATE のように、プリコンディションの無いものは変更を実行しており、この節に従う UAS なら re-INVITE に 2xx を返したはずです。どちらでも、UAC は re-INVITE を送る前のセッションのパラメータに戻ります（RFC 6337 3.4、RFC 6141 3.1）。

そこで `takeBack` が先に、ダイアログの記録と PCRF を `d` に戻します。`d` は、re-INVITE が届いたときの記録です。`takeBack` は、それまで記録にあった中継のコンテキストを返します。re-INVITE か、その中の UPDATE が最後に済ませたオファーとアンサーで、各ターミネーションが送っている先です。両方のターミネーションは、そこから戻ります。183 のアンサーを書き込めず（`unrecorded`）、その後ほかの要求も動かしていないターミネーションは、記録の上では動いていません。記録からは中継ノードの送り先が分からないので、そのターミネーションは re-INVITE が送り先にしたアドレスから戻ります（`sendingFrom`、`TestReINVITEAnsweredInAReliable183ThatFailsAfterTheStoreMissedItsAnswerGoesBack`）。re-INVITE が失敗したときに保存先も失敗したときは、オファーと 183 のアンサーで送り先にした `offered` と `carried` から戻ります。そのため、re-INVITE の中の UPDATE だけが動かしたターミネーションには戻す指示が届かず、そのターミネーションは UPDATE が示した先へ送り続けます。ダイアログの記録は UPDATE のオファーとアンサーのままです。PCRF には、`takeBack` が記録を書く前に問い合わせるので、re-INVITE の前のメディアがそのまま渡ります（`internal/pcscf/interleave_test.go` の `TestReINVITEAnsweredInAReliable183ThatFailsWhileTheStoreFailsGoesBackFromItsOwnAddresses`）。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
func (p *PCSCF) takeBack(d Dialog, log *slog.Logger) (now *RelayContext) {
	authorized := d.Authorized
	if d.Authorized != nil && d.PolicySession != "" && p.policy != nil {
		_, err := p.policy.AuthorizeMedia(context.Background(), policy.MediaRequest{
			Session:   d.PolicySession,
			UE:        d.Authorized.UE,
			SDP:       d.Authorized.SDP,
			Subscribe: mediaEvents,
		})
		if err != nil {
			log.Warn("the PCRF refused the media before the re-INVITE", "policy_session", string(d.PolicySession), "error", err.Error())
			authorized = nil
		} else {
			log.Info("the media before the re-INVITE authorised again", "policy_session", string(d.PolicySession))
		}
	}
	_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(kept *Dialog) {
		now = kept.Relay
		if kept.Relay != nil && d.Relay != nil {
			kept.Relay = kept.Relay.agreeing(agw.Access, d.Relay.AccessRemote).agreeing(agw.Core, d.Relay.CoreRemote)
		}
		if authorized != nil {
			kept.Authorized = authorized
		}
	})
	if err != nil {
		// A later offer that gets no 2xx puts the relay back where the
		// offer and answer of the failed re-INVITE said.
		log.Warn("the dialog keeps the offer and answer of the failed re-INVITE: the store failed", "error", err.Error())
		return nil
	}
	return now
}
```

`d.Authorized` は、re-INVITE の前に PCRF が最後にサービス情報を受け取ったオファーとアンサーです。PCRF は 183 のアンサーのサービス情報も受け取っています。P-CSCF は SDP のアンサーを含むどの SIP のメッセージでもサービス情報を送り（TS 29.214 A.1）、プリコンディションを使うときは、UE が新しいメディアのリソースを確保するために、まさにそのときそのベアラが要るためです。誤りの応答のあとは、そのベアラがセッションに無いメディアを運ぶことになるので、re-INVITE の前のメディアを PCRF にもう一度渡します。P-CSCF はセッションのサービス情報をいつでも変えられます（TS 29.214 4.4.2）。ダイアログの記録も re-INVITE の前のアドレスとメディアに戻るので、このあとのオファーが失敗しても、そこへ戻ります。PCRF が断ったときは、PCRF がいま持っているメディアを記録に残します。ターミネーションの送り先を読むことと、アドレスを書き戻すことは、1 回の `UpdateDialog` で、re-INVITE が失敗した時点で保存先にある記録に対して行います。UPDATE はほかの台を通ったかもしれず、その台がアドレスとメディアをその記録に書いています。そのため、この台のメモリからも `d` からも、中継ノードがどこへ送っているかは分かりません。

### 誤りの応答のあとにアンサーが届く UPDATE

re-INVITE への誤りの応答が P-CSCF を通るとき、UPDATE がまだアンサーを待っていることもあります。UAS が UPDATE を送ってから re-INVITE を失敗させた場合と、UAC の UPDATE が誤りの応答と行き違った場合です。UPDATE の 200 か失敗の応答は、誤りの応答のあとに届きます。

オファーとアンサーは、ひとまとまりで成立します（RFC 3264 4）。アンサーが来るまで、オファーはセッションを何も変えていません。そのため、誤りの応答が通った時点で、UPDATE には、誤りの応答が取り消すべきオファーとアンサーがまだありません。UPDATE の 200 は、re-INVITE が終わったあとでオファーとアンサーを成立させます。オファーもアンサーも、変更点だけでなくセッション全体を表します（RFC 3261 14.1）。誤りの応答と行き違った UPDATE がどうなるかを、標準は決めていません。RFC 6141 3.5 は、このような行き違いを UAC の新しいオファーに任せています（RFC 6141 3.4）。RFC 6141 3.7 の図 5 では、そのオファーまで両者の見方が食い違います。その新しいオファーも、ほかのオファーと同じく中継ノードを通ります。そのため、UPDATE を生かすのは RFC の規則ではなく、この実装の選択です。UPDATE も re-INVITE とともに消えたと扱う当事者もありえ、新しいオファーまでは両者の見方が食い違うことがあります。P-CSCF は、メッセージが自分を通った順に従います。先に誤りの応答、次に UPDATE のオファーとアンサーです。

UPDATE を送った側は、送った時点から、最後のオファーとアンサーが示す先と、オファーが示す先の両方で受けられるようにしています（RFC 3264 8.3.1）。そのため、その側に面したターミネーションは、オファーが示す先へ送り続けてかまいません。そのままにするのは、UPDATE の 200 が届いたときに、中継ノードを記録とそろえるためです。誤りの応答は、そのターミネーションをオファーが示す送り先のままにします。もう一方のターミネーション、ダイアログの記録、PCRF は、re-INVITE の前に戻します。そのあと UPDATE の 200 が届くと、もう一方のターミネーションがそのアンサーへ動き、記録と PCRF は、ほかのオファーとアンサーと同じく、UPDATE のオファーとアンサーを受け取ります。UPDATE が失敗したときは、UPDATE 自身の `unanswered` が、そのターミネーションを記録の示す先へ戻します。このとき記録は re-INVITE の前のものです（RFC 3311 5.3）。どちらの場合も、UPDATE が最終応答を受け取ったあとは、中継ノードが記録の示す先へ送ります。UPDATE の 200 が誤りの応答より先に通ったときは、UPDATE のオファーとアンサーは re-INVITE の中で成立したものなので、前の小節のとおり誤りの応答が取り消します。

誤りの応答は UPDATE と別の台を通るかもしれないので、アンサーを待っているオファーに従って送っているターミネーションを、ダイアログの記録に書きます。`noteOffer` は、`renegotiate` が中継ノードにオファーを伝える前に、要求を `AccessOffer` か `CoreOffer` に書きます。アンサーを記録するときの書き込みがそれを消し（`settling`）、保存先が消したことを `settled` に残します。その書き込みが無いまま要求が終わったときは、`settle` が消します。最終応答が通るときに、その応答が何を運んでいても消し、最終応答の無いまま終わった要求については `unanswered` で消します。そのため、アンサーの無い 2xx で終わった要求も、記録に残りません（`TestReINVITEThatFailsAfterAnUPDATEWhose2xxHadNoAnswerGoesBack`）。`unanswered` では、ほかの要求のオファーに従って送っているターミネーションに `goBack` が触れないように、`awaitsOther` で除きます。当事者は、前のオファーにアンサーが来るまで次のオファーを送りません（RFC 3264 4）。そのため、ターミネーションごとに要求を 1 つ書けば足ります。それでも次のオファーを送る当事者がいたときは、記録は最初の要求を残します（`offering`）。相手があとの要求を断るためです（RFC 3311 5.2、`TestSecondOfferOfTheUEWhileItsUPDATEWaitsLeavesThatUPDATEOnItsWay`）。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
func (p *PCSCF) noteOffer(d Dialog, o RequestOffer, log *slog.Logger) {
	if d.Relay == nil {
		return
	}
	_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(d *Dialog) {
		if d.Relay != nil {
			d.Relay = d.Relay.offering(o)
		}
	})
	if err != nil {
		log.Warn("the dialog does not keep the offer on its way: the store failed", "error", err.Error())
	}
}
```

記録は要求を CSeq の番号と向きで示します。当事者はそれぞれ自分の要求に番号を付けるためです（RFC 3261 12.2.1.1）。[オファーの無い re-INVITE](#オファーの無い-re-invite) も、同じようにそのようなターミネーションに触れません。IBCF は要求を呼の `offering` に持ち、`rollBack` が、ほかの要求のオファーに従って送っているターミネーションを除きます（`internal/pcscf/interleave_test.go` と `internal/ibcf/interleave_internal_test.go` の `TestUPDATEAnsweredAfterTheErrorOfItsReINVITE`）。`answers` は、`agreed` にアンサーを入れるのと同じロックの中で、それを消します。同じ側からの 2 つめのオファーは呼まで届きません。その側のダイアログが 500 で断るためです（RFC 3311 5.2）。

### 中継ノード自身がオファーを断ったとき

もう 1 つの断り方があります。オファーが P-CSCF を通るときに、中継ノード自身がオファーの `Modify` を断る場合です。中継ノードが誤りで応答したときの約束は、制御の API が決めています。

[internal/agw/api.go](../../../internal/agw/api.go)

```go
// ErrRejected marks the error with which a media node answered a
// request, over the control API or in an H.248 Error descriptor. A
// media node of this project carries out none of a request that it
// answers with an error, so its controller knows that nothing changed.
// Any other error, such as a request that got no answer in time, leaves
// the controller unable to tell whether the node carried it out.
var ErrRejected = errors.New("agw: the media node rejected the request")
```

このプロジェクトのメディアのノードは、誤りで応答した要求を何も実行しません。そのため、`ErrRejected` の誤りなら、制御する側は何も変わっていないと分かります。P-CSCF は中継ノードのアドレスを書いたオファーを作れないので、要求を先へ渡さず、自分で 500 を返します（RFC 3261 21.5.1）。中継ノードは何も変えていないので、戻すものもありません。呼は最後のオファーとアンサーのまま続きます。

## 応答が来ないとき

re-INVITE や UPDATE に最終応答が来ないときも、セッションは要求の前のままです。P-CSCF では、`unanswered` が最終応答の代わりに誤り `err` を受け取ります。`answeredWith2xx` は偽になるので、中継ノードは断られたときと同じように戻ります。そのあと `ims.Finish` が、オファーした側へ 504（Server Time-out）を返します。この実装の CSCF は、次のノードが応答しなかった要求に 504 を返します。

呼が続くかどうかは、オファーした側が何を受け取ったかで決まります。

- 504 を受け取ったなら、それは普通の 2xx 以外の応答です。セッションは前のままで、ダイアログも続きます。
- 504 が届く前に自分のトランザクションが時間切れになったとき、または 408 か 481 を受け取ったときは、UAC がダイアログを終わらせます（RFC 3261 12.2.1.2）。この実装の UA は、そのとき BYE を送ります（`internal/sip/indialog.go` の `lost`）。

どちらでも、P-CSCF はもう中継ノードを戻しています。呼が続けば、メディアは最後のオファーとアンサーのとおりに流れます。呼が終われば、BYE が P-CSCF を通るときに、P-CSCF はコンテキストを解放します。

## 中継ノードが変えたかどうか分からないとき

オファーの `Modify` に、中継ノードが時間内に応答しないことがあります。応答したが P-CSCF が読めないこともあります。このとき中継ノードは、`Modify` を実行したかもしれません。実行していれば、ターミネーションは、オファーした側がこのあと受けなくなるアドレスへ送っています。中継ノードが、呼のコンテキストやターミネーションを無くしたと応答することもあります。保存先を持たずに起動し直した中継ノードがそうです。このときは、呼のメディアはもう中継ノードを通っていません。

P-CSCF は、要求にどう応答し、呼を残すかどうかを、`notRelayed` で決めます。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	resp := refusalOf(st.Request, err, "")
	keep := errors.Is(err, errBody) || agw.MediaAsBefore(err)
	if keep && st.Request.Method != sip.PRACK {
		log.Warn("the SDP of the request is not pointed at the media relay: the request goes no further", "status", resp.StatusCode, "error", err.Error())
		st.Respond(resp)
		return
	}
	log.Warn("the SDP of the request is not pointed at the media relay: the P-CSCF releases the dialog", "status", resp.StatusCode, "error", err.Error())
	st.Respond(resp)
	p.release(d.Key, SDPNotRelayed, false, log)
```

入力は、オファーを中継ノードに通せなかった理由 `err` です。呼を残す（`keep`）のは、中継ノードが何も変えていないと分かる場合だけです。P-CSCF が SDP を読めず、中継ノードに何も頼まなかったとき（`errBody`）と、中継ノードが誤りで応答し（`ErrRejected`）、呼のメディアをまだ持っているとき（`agw.MediaAsBefore`）です。ただし、コンテキストやターミネーションが無いという誤りは、誤りで応答していても除きます。コンテキストのある中継ノードを、この P-CSCF が一覧に持たないとき（`errRelayNotListed`）も除きます。メディアはもう無く、このあとのオファーもすべて同じように断られるからです。PRACK も除きます。UAS が信頼性のある暫定応答を送り直しても、UAC はそれに PRACK を送り直すべきではないので（RFC 3262 4）、信頼性のある応答が確認されないまま残るためです。

それ以外では、P-CSCF は要求に 500 などで応答してから、呼を解放します。解放では、両方の当事者に BYE を送り、PCRF のセッションと中継ノードのコンテキストを解放します。

応答に入ったアンサーを中継ノードが受け取らないときも、呼は終わります。ただし順が違います。アンサーは誰も断れません。応答した側はもうオファーを受け入れているからです。P-CSCF は 2xx をそのまま先へ渡し、re-INVITE ならその ACK のあと、UPDATE なら 2xx のあとに、両方へ BYE を送ります。これを決めるのは `renegotiate` の次の部分です。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
		if err != nil {
			log.Warn("media relay refused the answer", "error", err.Error())
			if !stage.Done() {
				releasing = releaseWhenEnded
				if out.Method == sip.INVITE {
					// The mark is in the Store before the 2xx goes on, so
					// the ACK cannot pass the P-CSCF first.
					releasing = releaseAfterACK
					p.release(d.Key, SDPNotRelayed, true, log)
				}
			}
			return
		}
```

`stage.Done()` が真になるのは、アンサーを運ぶ応答、つまり 2xx か信頼性のある暫定応答の SDP を、中継ノードが受け取ったときだけです（RFC 3261 13.2.1、14.1）。信頼性のない 183 の SDP を中継ノードが受け取っても、偽のままです。そのため、中継ノードがそのような SDP を受け取ったあとで 2xx の SDP を受け取らなければ、要求のアンサーは受け取られなかったほうです。P-CSCF は、その前に 183 が無かったときと同じように、ダイアログを解放します。アンサーが成立したあとに失敗する SDP は、そのアンサーを繰り返すものだけです。アンサーを運んだ信頼性のある暫定応答（プリコンディションの有無を問いません）のあとの 2xx か、ACK が届くまで繰り返し届く 2xx です。中継ノードはそのアンサーをもう持っているので、何も変わらず、呼は続きます。re-INVITE のときは、`release` に `true` を渡し、2xx を先へ渡す前に保存先のダイアログに印を付けます。ACK を通す台は別の台かもしれませんが、その台が ACK のあとに BYE を送ります。

`releasing` は要求が終わったときに残っている解放の仕事を保持しておくものです。最終応答を渡したあとで、`answered` がそれを `finishRelease` に渡します。

[internal/pcscf/release.go](../../../internal/pcscf/release.go)

```go
func (p *PCSCF) finishRelease(r sdpRelease, key DialogKey, final *sip.Message, err error, log *slog.Logger) {
	switch r {
	case releaseWhenEnded:
		p.release(key, SDPNotRelayed, false, log)
	case releaseAfterACK:
		if !answeredWith2xx(final, err) {
			p.releaseNow(key, log)
		}
	}
}
```

UPDATE には ACK が無いので、2xx を渡したところで解放を始めます（`releaseWhenEnded`）。re-INVITE が 2xx を得たときは、`finishRelease` は解放を ACK に任せます。中継ノードが受け取らなかったアンサーが 183 に入っていて、そのあと re-INVITE が 2xx 以外の最終応答で終わることも、最終応答が来ないまま終わることもあります。どちらのときも 2xx への ACK は来ません。2xx 以外の応答への ACK は 1 区間ごとに返り（RFC 3261 17.1.1.3）、P-CSCF ではサーバートランザクションが受け取るためです（17.2.1）。そこで `finishRelease` は ACK を待たずにすぐ BYE を送ります。

IBCF も `agw.MediaAsBefore` で同じ線を引きます。

[internal/ibcf/call.go](../../../internal/ibcf/call.go)

```go
func callStays(err error) bool {
	return errors.Is(err, errMalformedSDP) || errors.Is(err, errNotKept) || agw.MediaAsBefore(err)
}
```

IBCF に独自なのは `errNotKept` です。TrGW はコンテキストを作れたのに、それを持つ呼の記録を IBCF が保存先に書けなかった場合です。コンテキストは呼に残っているので、呼は続けられます。

## 戻す操作そのものが失敗したとき

相手がオファーを断り、P-CSCF が戻す `Modify` を送ったのに、中継ノードがそれを受け取らないことがあります。ターミネーションは、オファーした側がもう受けないアドレスへ送り続けます。`goBack` は偽を返し、`unanswered` が `releasing` を `releaseWhenEnded` にします。

P-CSCF は、まず 2xx 以外の応答をそのままオファーした側へ渡します。応答そのものは正しいからです。そのあとで `finishRelease` が `releaseWhenEnded` を見て、呼を解放します。両方の当事者に BYE が届き、PCRF のセッションと中継ノードのコンテキストが解放されます。

## オファーの無い re-INVITE

re-INVITE は本文を持たないこともあります。そのときは相手にオファーを求めます。オファーは 2xx に、アンサーは ACK に入ります（RFC 3261 13.2.1、14.1）。オファーとアンサーは、オファーを運ぶ re-INVITE とは逆向きに P-CSCF を通ります。`subsequent` は、このような要求を `renegotiate` ではなく `offerInResponse` に渡します。ここまでの節の規則はそのまま当てはまります。中継ノードはオファーで動き、PCRF はアンサーでメディアを知り、2xx を得なかった要求はセッションを前のままにします。違うのは、それぞれの手順が来る場所です。

- **2xx のオファーは、オファーした側に面したターミネーションを動かします。** オファーはほかの SDP と同じように中継ノードを通り、オファーを受け取る側はもう一方のターミネーションのアドレスを聞きます（TS 24.229 6.7.2.1）。オファーした側は、もうオファーに書いたアドレスで受けています（RFC 3264 8.3.1）。2xx のオファーは ACK で応答でき、断られることはありません。そのため、ダイアログの記録は、そのアドレスをすぐに成立したものとして持ちます。
- **ACK のアンサーは、もう一方のターミネーションを動かします。** PCRF がサービス情報を受け取るのは、このときです。2xx のオファーとこのアンサーを一緒に受け取ります（TS 29.214 A.1）。
- **オファーはダイアログの記録の中で待ちます。** 2xx への ACK は INVITE のトランザクションに入らない別の要求で、re-INVITE とは別の P-CSCF の台を通ることがあるためです。

相手が re-INVITE に、信頼性のある暫定応答でオファーを返すこともあります。このときアンサーは、その暫定応答への PRACK に入ります（RFC 3262 5）。上の 3 つの手順は、183 と PRACK で起きます。183 のオファーがオファーした側に面したターミネーションを動かし、ダイアログの記録の中で待ちます。PRACK のアンサーがもう一方のターミネーションを動かし、オファーと一緒に PCRF に届きます。PRACK も ACK と同じくダイアログの中の要求で、別の台を通ることがあります。

[internal/pcscf/dialog.go](../../../internal/pcscf/dialog.go)

```go
// ResponseOffer is the SDP offer that a response to a re-INVITE without
// an offer carried, as a Dialog keeps it until the request that answers
// it: the ACK of a 2xx (RFC 3261 13.2.1, 14.1), or the PRACK of a
// reliable provisional response (RFC 3262 5). That request may pass
// another P-CSCF instance than the re-INVITE, so the offer is in the
// Store rather than in the transaction.
type ResponseOffer struct {
	// CSeq is the sequence number of the re-INVITE, and ToUE is true
	// when it went towards the UE. Its ACK carries the same number (RFC
	// 3261 13.2.2.4), and so does the RAck of its PRACK (RFC 3262 7.2).
	// Both go the same way as the re-INVITE, which tells the request that
	// answers this offer from one of another request: each party numbers
	// its own requests (12.2.1.1), so the number alone does not.
	CSeq uint32
	ToUE bool
	// RSeq is that of the reliable provisional response that carried the
	// offer, which the RAck of its PRACK names (RFC 3262 7.2), or zero
	// for an offer in the 2xx.
	RSeq uint32
	// SDP is the offer as the UE sees it, and UE the address of the UE,
	// for the service information that the PCRF gets with the answer (TS
	// 29.214 A.1).
	SDP []byte
	UE  netip.Addr
	// Authorized is true once the ACK or the PRACK has brought the
	// answer. The PCRF gets that answer once (TS 29.214 A.1), when the
	// session has a policy session, though the same ACK comes again
	// while the far end sends its 2xx again, and a PRACK may come again
	// too (RFC 3262 4). For a PRACK it also tells that the offer and
	// answer are done, which answeredInPRACK reads.
	Authorized bool
	// Withdrawn is true for the offer of a reliable provisional
	// response whose re-INVITE got a final response other than 2xx
	// before the PRACK brought the answer. The session is as it was
	// before the re-INVITE (RFC 3261 14.1), and the P-CSCF has put the
	// relay back (offerInResponse). The UAS still processes a PRACK for
	// that response that comes after the final response (RFC 3262 3),
	// and the UAC may have sent it with the answer before it saw the
	// final response. That PRACK still finds this offer
	// (answeringPRACK), so that its SDP is not taken for an offer of its
	// own, and it goes on with the relay's address in its SDP, without
	// moving the relay or reaching the PCRF (answerInRequest).
	Withdrawn bool
	// NotRelayed is true for the offer of a reliable provisional response
	// that the relay did not take. That response went on as it came, and
	// the P-CSCF releases the dialog (offerInResponse). Its PRACK still
	// carries the answer to the offer (RFC 3262 5), and no offer of its
	// own (RFC 6337 2.2). That answer goes on as it came, to neither the
	// relay nor the PCRF (answerInRequest), as does the answer in the
	// ACK of a 2xx whose offer the relay did not take. SDP and UE are
	// then empty.
	NotRelayed bool
}
```

オファーに応答する ACK は、re-INVITE の CSeq の番号を運びます（RFC 3261 13.2.2.4）。ただし、番号だけでは見分けられません。各当事者は自分の要求に自分で番号を付けるので（12.2.1.1）、もう一方の当事者の ACK が同じ番号を持つことがあるためです。`CSeq` と `ToUE` の 2 つで、その ACK を選びます。2xx を送った当事者は ACK が届くまで 2xx を送り直し（13.3.1.4）、もう一方の当事者はそのたびに ACK を送り直します。その ACK はどれも中継ノードに届きますが、何も動かしません。`Authorized` があるので、PCRF にアンサーが届くのは 1 回だけです。送り直された 2xx は、記録が持つオファーも `Authorized` も変えません。

信頼性のある暫定応答のオファーでは、`RSeq` にその暫定応答の RSeq を持ちます。PRACK の RAck は、その RSeq と re-INVITE の CSeq を示します（RFC 3262 7.2）。オファーに応答するのは、RAck が両方を示す PRACK だけです。ほかの PRACK、たとえばあとの信頼性のある暫定応答への PRACK の SDP は新しいオファーで、`renegotiate` へ行きます。183 が送り直されても UAC は PRACK を送り直さないのが望ましいのですが、送り直しても誤りではありません（RFC 3262 4）。そうした PRACK も、`Authorized` があるので PCRF へは届きません。re-INVITE を終える 2xx は、オファーを繰り返すことがあります。そのとき記録は 183 のオファーを `Authorized` のまま持ち続け、アンサーの無いその 2xx の ACK が、それを終わらせます。

re-INVITE への応答は、`offerInResponse` の次の部分を通ります。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
		sent, err := p.relaySDP(resp, told, !toUE)
		if err != nil {
			log.Warn("media relay refused the offer of the response", "status", resp.StatusCode, "error", err.Error())
			if !stage.Done() {
				releasing = releaseAfterACK
				if resp.StatusCode < 200 && resp.Requires(sip.Option100rel) {
					p.keepNotRelayed(d.Key, cseq.Number, toUE, resp, log)
				}
				p.release(d.Key, SDPNotRelayed, true, log)
			}
			return
		}
		if told != nil {
			told = told.agreeing(facingSender(!toUE), sent)
		}
		// Only a 2xx or a reliable provisional response carries the offer
		// (RFC 3261 13.2.1); the SDP of one that is not reliable shows it
		// before it comes, and a refusal of the offer after it still
		// releases the dialog.
		kind := imsalg.ResponseOf(resp)
		stage = stage.Next(kind, false)
		moved = sent
		if kind == imsalg.Unreliable {
			return
		}
		offer := ResponseOffer{CSeq: cseq.Number, ToUE: toUE, SDP: ueSide(received, resp.Body, !toUE), UE: ue}
		if resp.StatusCode < 200 {
			// The offer of a reliable provisional response is answered in
			// the PRACK of that response (RFC 3262 5), not in the ACK.
			offer.RSeq, _ = sip.ParseRSeq(resp.Get("RSeq"))
		}
```

応答のオファーについても、`stage` が同じ役をします。`false` は、要求がオファーを運ばないことを表します。オファーを運ぶのは、2xx か信頼性のある暫定応答だけです（RFC 3261 13.2.1、14.1）。ダイアログの記録に `offer` として入るのも、そのオファーだけです。信頼性のない 183 は、オファーを先に見せるだけです。それでも、変わるセッションの early media を通すために、中継ノードはその SDP に従います。中継ノードがいま送っている先は `moved` に保持します。そのあと re-INVITE が 2xx を得なければ、セッションは要求の前のままです（14.1）。`offerInResponse` の `unanswered` が、応答を渡す前に、`stage.Rollback(false)` が示すそのターミネーション（`FacingUAS`）を `goBack` で戻します。中継ノードが戻らなければ、オファーを運ぶ re-INVITE と同じように、応答を渡したあとでダイアログを解放します。

信頼性のある 183 のオファーで、段階は `Offered` になります。その PRACK がアンサーを運ぶまで、そこから進みません（RFC 3262 5）。UAS は、その PRACK が来る前に、誤りの応答で re-INVITE を終えることがあります（RFC 3262 3）。そのとき、オファーにはアンサーが無いので、オファーとアンサーは成立しておらず、変更は何も実行されていません（RFC 6141 3.3）。セッションは re-INVITE の前のものです（RFC 3261 14.1）。古いアドレスへ送り直しても、オファーした側が困ることはありません。オファーを送った時点から、新しいアドレスと同じく古いアドレスでも受けられるようにしているためです（RFC 3264 8.3.1）。そのため `Rollback` は、信頼性のない 183 のあとと同じように、その側に面するターミネーションを返します。PRACK はほかの台を通ることがあるので、PRACK がオファーに答えたかどうかを、`unanswered` はダイアログの記録から読みます（`answeredInPRACK`）。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
		side := facingSender(!toUE)
		rc := d.Relay
		//
		// Whether the PRACK has answered, and the withdrawal of the offer
		// when it has not, are one step in the Store: a PRACK that crosses
		// the final response either answered first, and its offer and
		// answer go back with the re-INVITE, or finds the offer Withdrawn,
		// and changes nothing.
		now, known, err := p.store.UpdateDialog(context.Background(), d.Key, func(now *Dialog) {
			if stage != imsalg.Offered || now.answeredInPRACK(cseq.Number, toUE) {
				return
			}
			now.withdraw(cseq.Number, toUE)
			if now.Relay != nil && d.Relay != nil && now.Relay.agreed(side) == moved {
				now.Relay = now.Relay.agreeing(side, d.Relay.agreed(side))
			}
		})
		switch {
		case err != nil:
			log.Warn("the relay goes back where the last offer and answer said when the request came: the store failed", "error", err.Error())
		case known:
			if stage == imsalg.Offered && now.answeredInPRACK(cseq.Number, toUE) {
				stage = stage.AnswerInPRACK()
			}
			rc = now.Relay
		}
		back := stage.Rollback(false)
		if back.Undo {
			// takeBack has the Dialog and the PCRF have the offer and answer
			// before the re-INVITE again, and both terminations go back
			// there from where the Dialog had them send until then: the one
			// facing the party that offered from its offer, the other from
			// the answer of the PRACK. A termination that sends for the
			// offer of another request that has no answer yet stays
			// (renegotiate).
			failed := RequestOffer{CSeq: cseq.Number, ToUE: toUE}
			if kept := p.takeBack(d, log); kept != nil {
				rc = kept
			}
			uac := facingSender(toUE)
			if rc != nil && ((!rc.awaitsOther(uac, failed) && !p.goBack(d.Relay, uac, rc.agreed(uac), log)) ||
				(!rc.awaitsOther(side, failed) && !p.goBack(d.Relay, side, rc.agreed(side), log))) {
				releasing = releaseWhenEnded
			}
			return
		}
		if back.FacingUAS && !p.goBack(rc, side, moved, log) {
			releasing = releaseWhenEnded
		}
```

ダイアログの記録は、信頼性のある 183 が通ったときに、オファーのアドレスを成立したものとして受け取っています。PRACK がまだオファーに答えていなければ、保存先の同じ 1 回の更新で、記録を re-INVITE の前のアドレスに戻します。ただし、その側でほかの要求がオファーとアンサーをすでに終えていれば戻しません。そのあと `goBack` がターミネーションをそこへ戻します（`internal/pcscf/interleave_test.go` の `TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack`）。PRACK がもう答えていれば、`AnswerInPRACK` が段階を `Answered` にします。プリコンディションの有無を問わず、そのオファーとアンサーは成立していますが、誤りの応答のあとのセッションは re-INVITE の前のものです（RFC 3261 14.1、RFC 6141 3.1）。そこで `Rollback` は、オファーのある re-INVITE への信頼性のある 183 にアンサーが入ったあとと同じく、両方のターミネーションと `Undo` を返します。`takeBack` がダイアログの記録と PCRF を `d` に戻し、各ターミネーションは、記録の上で送っていた先から戻ります。相手に面したほうはそのオファーから、もう一方は PRACK のアンサーから戻ります（`internal/pcscf/offerless_test.go` の `TestFailedReINVITEWithoutAnOfferAfterAPreviewAndAReliableOfferGoesBack`）。1 つだけ行き違いが残ります。`answeringPRACK` を含む保存先の更新がアンサーを記録してから、`answerInRequest` が中継ノードを動かし、記録を書き、PCRF に伝えるまでには間があります。そのあいだに誤りの応答が通ると、オファーとアンサーを取り消したあとで、PRACK の書き込みがそれを元に戻します。このような誤りの応答は、UAS がアンサーを受け取る前に送ったものです。

同じ 1 回の更新で、記録が持つオファーに `Withdrawn` の印を付け、記録に残しておきます。UE は、誤りの応答が届く前に、アンサーを入れた PRACK を送っていることがあります。相手は、最終応答を送ったあとに来たその 183 の PRACK も処理するので（RFC 3262 3）、その PRACK は先へ渡ります。`answeringPRACK` はその PRACK にもこのオファーを見つけるので、PRACK の SDP が PRACK 自身のオファーとして `renegotiate` へ行くことはありません。セッションは re-INVITE の前のものなので、その SDP は何にも答えていません。`answerInRequest` は、その SDP が UE ではなく中継ノードを示すように書き換えるだけで（`showRelay`）、中継ノードを動かさず、記録を変えず、PCRF にも伝えません（`TestPRACKAfterTheFailureOfItsReINVITEChangesNothing`）。PRACK が答えたかどうかを読むことと、オファーに印を付けることは、保存先の同じ 1 回の更新です。そのため、誤りの応答と行き違った PRACK は、先に答えていてそのオファーとアンサーが re-INVITE と一緒に戻るか、印の付いたオファーを見つけて何も変えないかの、どちらかになります。

オファーがまだ成立していない（`stage.Done()` が偽の）うちに、中継ノードが 2xx のオファーを受け取らないことがあります。そのような 183 のあとでも同じです。このとき P-CSCF は、中継ノードのアドレスを書いた自分の SDP を作れません。2xx は要求の最終応答なので、届いたまま先へ渡し、`release` に `true` を渡してその ACK を待ちます。BYE が 2xx を追い越さないためです。記録はオファーを持たないので、その ACK のアンサーは中継ノードにも PCRF にも届きません。保存先がオファーを受け取らなかったときも、P-CSCF は同じようにダイアログを解放します。ACK や PRACK のアンサーを PCRF に届けられず、ACK は届いたまま先へ進んでしまうためです。どちらのときも `releasing` は `releaseAfterACK` です。オファーが 183 に入っていて、そのあと re-INVITE が 2xx を得ずに終わったときは、2xx への ACK は来ません。`finishRelease` は、183 のアンサーのときと同じように、その応答を渡したところで BYE を送ります。

ACK は `forwardACK` で扱います。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	d, known, err := p.store.UpdateDialog(context.Background(), key, func(d *Dialog) {
		d.Acknowledged = true
		offered, first = d.answering(ack, toUE)
	})
	if err != nil {
		// The ACK goes on, without the charging identifier of the dialog.
		// A release that waits for it sends its BYEs after ackWait.
		p.log.Warn("could not note the ACK in the dialog: the store failed", "call_id", ack.Get("Call-ID"), "error", err.Error())
	}
	log := p.log.With("method", string(sip.ACK), "call_id", key.CallID)
	if offered != nil && p.answerInRequest(out, d, *offered, first, toUE, log) != nil {
		// The answer goes no further than the P-CSCF, so neither does the
		// ACK that carries it.
		log.Warn("the answer in the ACK is not pointed at the media relay: the P-CSCF releases the dialog")
		p.releaseNow(key, log)
		return
	}
```

`answering` は、この ACK が記録の持つオファーに応答するものなら、そのオファーを返します。`first` が真になるのは最初の 1 回だけです。`answerInRequest` は、アンサーを中継ノードに通し、新しいアドレスをダイアログの記録に書き、`first` が真なら、オファーとこのアンサーを PCRF へ送ります。中継ノードがアンサーを受け取らないと、P-CSCF は先へ渡す自分のアンサーを作れません。ACK には応答も返せません。届いたままの ACK を渡すと、もう一方の当事者のメディアが中継ノードを通らなくなります。そのため ACK はそこから先へ進まず、P-CSCF はすぐにダイアログを解放します。ACK を受け取らなかった当事者は、2xx を送り直します。その前に BYE が届けばそこで終わり、届かないまま ACK も無く 64×T1（32 秒）のあいだ送り直せば、自分でセッションを終わらせます（RFC 3261 13.3.1.4）。T1 は、RFC 3261 が往復時間の見積もりとする値で、既定は 500 ミリ秒です（17.1.1.1）。

PRACK は `subsequent` で扱います。PRACK が応答するオファーを、その CSeq を記録するのと同じ保存先の 1 回の更新で取り出し（`answeringPRACK`）、同じ関数に渡します。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	case kept && offered != nil:
		if err := p.answerInRequest(out, d, *offered, first, toUE, log); err != nil {
			p.notRelayed(st, d, err, log)
			return
		}
```

PCRF がオファーとアンサーを受け取るのは、PRACK が通るとき、つまり PRACK への 200 より前です。アンサーを送ったら、INVITE の最終応答の前でも、両者はオファーとアンサーのとおりにセッションを始めます（RFC 3262 5）。PRACK への 200 には、待つべき SDP がありません。PRACK には ACK と違って応答を返せます。中継ノードがそのアンサーを受け取らなければ、`notRelayed` が 500 を返し、ダイアログを解放します。中継ノードが PRACK の SDP を受け取らなかったほかの場合と同じです。PRACK に 2xx を返すと、応答した側はオファーとアンサーが終わったと受け取りますが、アンサーはオファーした側に届いていません。

中継ノードが受け取らなかったオファーに、PRACK が応答することもあります。中継ノードが信頼性のある 183 のオファーを受け取らないと、183 は届いたまま先へ渡り、P-CSCF は、2xx のオファーを受け取らなかったときと同じようにダイアログを解放します。それでも UE は、そのオファーに PRACK を返します（RFC 3262 5）。この PRACK の SDP は、PRACK 自身のオファーではありません。PRACK がオファーを運べるのは、確認する信頼性のある応答がアンサーを運んだときだけです（RFC 6337 2.2）。そこで `keepNotRelayed` が、183 を渡す前に、`NotRelayed` を立てたオファーを SDP 抜きで記録に置きます。`answeringPRACK` は、ほかの 183 のオファーと同じようにそれを見つけ、`answerInRequest` は PRACK を届いたままにします。

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	switch {
	case offered.NotRelayed:
		return nil
	case offered.Withdrawn:
		return showRelay(out, d.Relay, toUE)
	}
```

このアンサーは、中継ノードを通らずに UE へ届いた相手のオファーに対して、UE のメディアを示しています。この SDP を PRACK 自身のオファーとみなして `renegotiate` に渡すと、アクセス側のターミネーションが UE へラッチし直し、相手には コア側のターミネーションのアドレスが届きます。中継ノードを通らなかったオファーに、中継ノードを指すアンサーを返すことになります。そのため PRACK は、オファーを中継ノードが受け取らなかった 2xx への ACK と同じく、届いたまま相手へ渡り、相手が 200 を返します（RFC 3262 3）。このオファーとアンサーについて PCRF は何も受け取らず、BYE は 2xx への ACK が通ったあとに送ります。

2xx のオファーも ACK のアンサーも、誰も断れません。前者は要求の最終応答で、後者は応答を返せない ACK だからです。そのため、オファーの無い re-INVITE では、どちらの手順で中継ノードが失敗しても、P-CSCF には呼を終える道しか残りません。要求のオファーを 500 で断って呼を続ける方法に当たるものは、ここにはありません。信頼性のある 183 のオファーでも同じです。アンサーの入った PRACK には 500 で応答できますが、呼はそこで終わります。

## 失敗の場合のまとめ

表には、4 つの失敗に加えて、それに近い場合も並べます。

| 失敗 | 中継ノードの設定 | 戻す先 | 呼 |
| --- | --- | --- | --- |
| アンサー成立前に相手がオファーを断った（488、取り消しの 487 など） | オファーのアドレスに動いている | 最後に成立したアドレス。応答を渡す前に戻す | 続く |
| 相手が、信頼性のある 183 でアンサーを返したあとに 488 か 580、または取り消しのあとに 487 を返す。プリコンディションの有無は問わない | オファーとそのアンサーのアドレスへ動いている | re-INVITE の前に成立していたアドレス。両側を、応答を渡す前に戻す。PCRF にもそのメディアをもう一度渡す | 続く |
| 相手が、信頼性のある 183 でアンサーを返し、そのあとの信頼性のある 183 で違う SDP を示してから 580 を返す | 応答が最後に示した先 | re-INVITE の前に成立していたアドレス。あとの 183 が各ターミネーションを動かした先から戻す。成立したのは最初のアンサー（RFC 6337 3.1.1） | 続く |
| 上と同じで、誤りの応答の前に re-INVITE の中の UPDATE がオファーとアンサーを済ませている | その UPDATE のアドレスへ動いている | re-INVITE の前に成立していたアドレス。各ターミネーションを UPDATE が動かした先から戻す。PCRF には UPDATE のメディアではなく re-INVITE の前のメディアを渡す（RFC 6141 3.1、RFC 6337 3.4） | 続く |
| 上と同じで、誤りの応答が通るときに re-INVITE の中の UPDATE がまだアンサーを待っている | UPDATE を送った側に面したターミネーションは、そのオファーのアドレスへ動いている | もう一方のターミネーション、記録、PCRF を re-INVITE の前に戻し、そのターミネーションはそのままにする。そのあとの UPDATE の 200 で、もう一方のターミネーション、記録、PCRF が UPDATE のオファーとアンサーへ移る。UPDATE が失敗すれば、そのターミネーションも戻す | 続く |
| 中継ノードがオファーの `Modify` を断った（PRACK を除く） | 変わっていない | 無い。P-CSCF が 500 を返し、要求は先へ進まない | 続く |
| 相手の re-INVITE への 2xx と行き違ったオファーの UPDATE が断られる | UPDATE のオファーのアドレスに動いている | その 2xx のアンサー。UPDATE が失敗した時点でダイアログの記録にある | 続く |
| 最終応答が来ない | オファーのアドレスに動いている | 最後に成立したアドレス。そのあと 504 を返す | 504 なら続く。UAC が時間切れか 408、481 を受け取れば UAC が終わらせる |
| 中継ノードが時間内に応答しない、または読めない応答 | 分からない | 決められない | P-CSCF が 500 を返し、両方へ BYE |
| 中継ノードがコンテキストを無くした | メディアが無い | 無い | P-CSCF が 500 を返し、両方へ BYE |
| 中継ノードが応答のアンサーを受け取らない。信頼性のない 183 がアンサーを先に見せたあとも同じ | 応答した側に面した側が分からない | 決められない | 2xx を渡す。re-INVITE ならその ACK のあと、UPDATE なら 2xx を渡したあとに、両方へ BYE |
| 信頼性のない 183 がオファーを先に見せたあとで、オファーの無い re-INVITE が 2xx を得ない | その SDP のアドレスに動いている | 最後に成立したアドレス。応答を渡す前に戻す | 続く |
| 信頼性のある 183 のオファーに PRACK が答える前に、オファーの無い re-INVITE が 2xx を得ない。信頼性のない 183 がオファーを先に見せたあとも同じ | そのオファーのアドレスに動いている | 最後に成立したアドレス。応答を渡す前に戻す | 続く |
| 信頼性のある 183 のオファーに PRACK が答えたあとで、オファーの無い re-INVITE が 2xx を得ない | そのオファーとアンサーに一致 | re-INVITE の前に最後に成立したもの。両側とも、応答を渡す前に戻す。PCRF にはそのメディアをもう一度渡す | 続く |
| 信頼性のある 183 のオファーへのアンサーを入れた PRACK が、re-INVITE への誤りの応答のあとに通る | 最後のオファーとアンサーが示す先に戻っている | 戻さない。PRACK は中継ノードのアドレスで先へ渡る | 続く |
| オファーの無い re-INVITE への 2xx に入ったオファーを、中継ノードが受け取らない。そのような 183 のあとも同じ | オファーした側に面した側が分からない | 決められない | 2xx とその ACK を渡してから、両方へ BYE |
| オファーの無い re-INVITE への 183 のオファーを中継ノードが受け取らず、その re-INVITE が 2xx を得ない。183 に信頼性があってもなくても同じ | オファーした側に面した側が分からない | 決められない | 最終応答を渡してから、すぐに両方へ BYE |
| オファーの無い re-INVITE への信頼性のある 183 のオファーを中継ノードが受け取らず、その re-INVITE が 2xx を得る | オファーした側に面した側が分からない | 決められない | 183、アンサーの入った PRACK、2xx とその ACK を届いたまま渡してから、両方へ BYE |
| ACK のアンサーを中継ノードが受け取らない | 応答した側に面した側が分からない | 決められない | ACK は先へ進まない。両方へ BYE |
| オファーを運んだ信頼性のある 183 への PRACK のアンサーを、中継ノードが受け取らない | 応答した側に面した側が分からない | 決められない | P-CSCF が PRACK に 500 を返し、両方へ BYE |
| 戻す `Modify` が失敗した | オファーのアドレスのまま | 戻せなかった | 2xx 以外の応答を渡してから、両方へ BYE |

表の行はすべて 1 つ目の性質に従っています。呼が続くのは、中継ノードの設定が最後に成立したオファーとアンサーに一致していると P-CSCF に分かる場合です。一致させられないか、一致しているかが分からなければ、呼を終わらせます。

## 3 つの方法を比べる

断られたオファーのあとで中継ノードをどう扱うかには、いくつかの方法があります。どれも上の標準の規則には反しません。違うのは、何を守り、何を失うかです。

| 方法 | 守れるもの | 失うもの、要るもの | 合う条件 |
| --- | --- | --- | --- |
| 先に戻す（この実装） | 呼と、SIP の合意どおりのメディア | 失敗のときに中継ノードへの要求が 1 回増え、応答はその応答を待つ（最長 2 秒）。成立したアドレスを、応答を扱うどの台でも読めるように持つ | 中継ノードが応答し、何もしなかったときにはそうと言える。制御する側がダイアログごとに成立したアドレスを持てる |
| 呼を終える | メディアが合意と食い違ったまま残らない。成立したアドレスを持たなくてよい | 普通の拒否や取り消しで呼が切れる。SIP では「何も変わらない」はずの応答が、通話の切断になる | 中継ノードの設定が分からないか、戻せないときだけ |
| 新しい設定のままにする | 中継ノードへの要求が増えない | オファーした側が新しいアドレスで受けるのをやめると、片方向の音声が黙って消える | オファーがアドレスを変えていないとき。または、ターミネーションが SDP ではなく届いたパケットの送信元へ送るとき |

**呼を終える方法**を、すべての失敗に使うのは適しません。プリコンディションを使う UE は、リソースを確保できなかった re-INVITE を取り消します（TS 24.229 6.1.4.2 の項目 b）。その 487 のたびに呼を切ると、リソースが足りないことが、通話の切断として利用者に見えます。取り消しが、信頼性のある暫定応答に入ったアンサーのあとに来ても、487 のあとのセッションは re-INVITE の前のままで（RFC 3261 14.1）、P-CSCF は中継ノードと PCRF を元に戻します。変更をもう実行した UAS は、CANCEL を受けても 487 ではなく 2xx を返します（RFC 6141 3.8）。そのため、アンサーのあとの 487 は、プリコンディションがあって何も実行していない UAS か、この節に従わない UAS から来ます。この実装は、呼を終える方法を、中継ノードの状態が合意と一致しないか、一致しているかが分からない場合に限っています。

**新しい設定のままにする方法**が安全なのは、限られた場合です。オファーがアドレスを変えていなければ、戻すものはありません。`goBack` は、そのときは `Modify` を送りません。届いたパケットの送信元へ送る中継ノード（ラッチング）なら、SDP のアドレスへの依存は小さくなります。ただし、アクセス側のターミネーションも、ラッチしたあとは新しい送信元へ自分では移らず、P-CSCF がラッチし直しを求めたときだけ移ります。また、この実装のコア側のターミネーションはラッチングをせず、最新の SDP のアドレスへ送ります。網の側に面したこのターミネーションでは、戻すことが音声を正しく保ちます。

信頼性のある暫定応答にアンサーが入ったあとには、**UAC が新しいオファーを送るまでそのアンサーを残す方法**もあります。誤りの応答のあとも、中継ノード、ダイアログの記録、PCRF を 183 のアンサーのままにしておき、UAC の新しいオファーで re-INVITE の前のセッションへ移します。戻すための要求は要りません。しかし、どちらの当事者にも従っていません。誤りの応答のあと、UAC は re-INVITE の前のセッションが示す先でメディアを受けます（RFC 3261 14.1、RFC 6141 3.7）。そのため新しいオファーまでのあいだ、中継ノードは相手のメディアを、失敗したオファーのアドレスへ送ります。UAC がもうメディアを受けなくてよいアドレスです。PCRF も、セッションに無いメディアを許可したままになります。プリコンディションがあれば、新しいオファーはそもそも来ません。アンサーは新しいメディアの用意ができたことを示すだけで、何も実行されておらず（RFC 6141 3.3）、UAC が新しいオファーを送るのは、変更が実行されたあとだけだからです（RFC 6141 3.4）。この実装の UE も、そのときだけ送ります（`internal/ue/session.go` の `resynchronize`）。中継ノードと PCRF は、呼が終わるまで、失敗した re-INVITE のメディアのままになります。

もう 1 つ、**アンサーが来てから中継ノードを変える方法**も考えられます。オファーのときは中継ノードを動かさず、アンサーが通るときに両方のターミネーションを変えます。断られたときに戻すものはありません。RFC 3264 8.3.1 は、オファーした側に、アンサーを受け取って新しいポートに音声が届くまで古いポートで受け続けるよう求めているので、そのあいだ古いアドレスへ送ることも規則に合います。代わりに、中継ノードの失敗がアンサーの通る時点に集まります。アンサーは誰も断れないので、そこで中継ノードが失敗すれば、呼を終えるしかありません。オファーのときに動かす方法なら、中継ノードの失敗の多くは、オファーを 500 で断るだけで済みます。この実装は中継ノードについてこの方法を取りませんが、PCRF にはこの方法を取っています。P-CSCF は、変わったメディアを PCRF に、オファーのときにも、信頼性のない暫定応答の SDP のときにも伝えません。伝えるのは、アンサーが 2xx か信頼性のある暫定応答で届いたとき、オファーの無い re-INVITE なら ACK か PRACK で届いたときだけです。そのため、断られたオファーでは、PCRF に戻すものはありません。183 でアンサーを先に見せたあとで断られても同じです。戻すものがあるのは、信頼性のある暫定応答に入ったアンサーの場合だけです。そのアンサーは成立しているので PCRF はそれを受け取り、プリコンディションがあれば、UE はそれで新しいメディアのリソースを確保します。誤りの応答のあとは、P-CSCF が re-INVITE の前のメディアを PCRF にもう一度渡します（`takeBack`）。PCRF では、中継ノードと損得が違います。中継ノードを先に動かせば、再交渉中のセッションの early media が流れ、中継ノードの失敗の多くはオファーの時点で済みます。PCRF に先に伝えると、誰も合意していないメディアのためにリソースを確保することになります。

中継ノードに、いまの設定を尋ねてから決める方法もあります。分からない場合を減らせます。しかし、この実装の制御の操作には、ターミネーションの設定を読むものがありません。尋ねるあいだ、応答も待たせることになります。

## この実装の判断と限界

**P-CSCF。** オファーが通るときに中継ノードを動かし、2xx 以外の応答を渡す前に戻します。PCRF には、アンサーが 2xx、信頼性のある暫定応答、オファーの無い re-INVITE に続く ACK か PRACK のどれかで成立してから、変わったメディアを伝えます。そのため、再交渉が失敗しても、PCRF に伝えたメディアは最後に成立したオファーとアンサーのものです。信頼性のある暫定応答に入ったアンサーのあとは、re-INVITE の前のメディアを PCRF にもう一度渡します。成立したアドレスは、ダイアログの記録と一緒に、台が共有する保存先に置きます。re-INVITE が 1 台目を通り、その次の UPDATE が 2 台目を通っても、2 台目が戻せます。限界は次のとおりです。

- 成立したアドレスを保存先に書けなかったときは、そのあと断られたオファーで、1 つ前の成立したアドレスへ戻ります。信頼性のある暫定応答にアンサーが入ったあとに失敗した re-INVITE で、`takeBack` が書けなかったときも同じです。
- オファーにアンサーを待っていることを保存先に書けなかったとき（`noteOffer`）は、そのアンサーより前に通った re-INVITE への誤りの応答が、そのターミネーションも戻します。アンサーが届いたあとは、ダイアログの記録がオファーの示す先を送り先としているのに、そのターミネーションは re-INVITE の前のオファーとアンサーが示す先へ送ります。次のオファーまでこのままです。
- re-INVITE の中の UPDATE の 200 が別の P-CSCF の台を通っている途中で、中継ノードがアンサーを受け取ってから記録に書くまでのあいだに re-INVITE への誤りの応答が通ると、アンサーした側に面したターミネーションが戻ります。そのあと記録は UPDATE のアンサーを受け取ります。
- オファーの無い re-INVITE への信頼性のある 183 のオファーに答える PRACK が、まだ P-CSCF を通っている途中で、その re-INVITE への誤りの応答が通ることがあります。保存先がアンサーを記録したあとで、`answerInRequest` がそれを書く前です。このときは、中継ノード、ダイアログの記録、PCRF がそのオファーとアンサーのままになります。このような誤りの応答は、UAS がアンサーを受け取る前に送ったものです。
- オファーの無い re-INVITE への 2xx か信頼性のある暫定応答に入ったオファーを保存先に書けなかったときは、ダイアログを解放します。ACK や PRACK のアンサーを PCRF に届けられず、ACK ではメディアが中継ノードを通らなくなるためです。
- 中継ノードが応答しないときに、中継ノードの状態を確かめる手段がありません。呼を終わらせます。
- 中継ノードの失敗で呼を終わらせるときの BYE は 5.2.8.1.2 の手順ですが、その節はこのきっかけを挙げていません。この実装の選択です。BYE の Reason は `SIP;cause=503;text="Service Unavailable"` です。
- PCRF が変わったメディアを断ったときは、P-CSCF はログに残すだけです。呼は前に許可されたまま続きます（コードの `SIMPLIFIED:`。TS 29.214 4.4.2）。

**IBCF。** 2xx 以外の応答を渡す前に TrGW を戻し、戻せなければ呼を解放するのは、P-CSCF が中継ノードに対してすることと同じです。どこへ戻すかは、次の規則で決めます。

- 要求ごとの `imsalg.Answer` を呼の `requests` に持ち（`answering`）、応答が通るたびに `Next` で進めます。信頼性のある暫定応答のオファーに PRACK が答えたときは、`AnswerInPRACK` で進めます。要求が失敗すると、`rollBack` が `Rollback` の示すターミネーションを選びます。
- 応答がアンサーを運んだあと、オファーの無い re-INVITE なら応答がオファーを運んだあとは、`answering` がその前の `agreed` も保持します。アンサーが成立していれば、`rollBack` がその `agreed` を戻して、両方のターミネーションも戻します。オファーの無い re-INVITE では、PRACK が答えたあとがこれに当たります（`TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack`）。
- 戻す先は要求が失敗した時点の `agreed` なので、その間にほかの要求が終えたオファーとアンサーは、P-CSCF と同じように残ります。`rollBack` が取り消す re-INVITE の中で UPDATE が済ませたものは、一緒に取り消します。`goBack` は、どの要求が動かしたかによらず、各ターミネーションを今の送り先（`sends`）から `agreed` へ戻します（`TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt`）。
- まだアンサーの来ていない要求のオファーに従って送っているターミネーションは、取り消すときもそうでないときも、そのままにします。そのような要求は、IBCF がオファーを TrGW に通した時点から、呼の `offering` が示します（`TestUPDATEAnsweredAfterTheErrorOfItsReINVITE`）。
- アンサーかオファーを運んだ応答のあとの応答の SDP は、それを繰り返したものです（RFC 6337 3.1.1）。`agreed` も段階も変えません。そのあと要求が失敗すると、各ターミネーションは、あとの SDP が動かした先から戻ります（`internal/ibcf/interleave_internal_test.go` の `TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt`）。
- 信頼性のある 183 のオファーに PRACK が答える前に要求が失敗すると、`rollBack` はそのオファーを捨てずに `withdrawn` の印を付けます。発信側が誤りの応答を受け取る前に送った、アンサーを入れた PRACK が、そのあとに呼へ届いても、`prackAnswers` はこのオファーを見つけるので、その SDP が PRACK 自身のオファーとして扱われることはありません。PRACK は TrGW のアドレスで先へ渡り（`showTrGW`）、TrGW には何も伝えません。`prackAnswers` は、TrGW に何かを伝える前に、呼のロックの中でオファーを読んで押さえます。そのため、誤りの応答と行き違った PRACK は、先に答えていてそのオファーとアンサーが re-INVITE と一緒に戻るか、印の付いたオファーを見つけて何も変えないかの、どちらかになります（`internal/ibcf/interleave_internal_test.go` の `TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack` と `TestPRACKAfterTheFailureOfItsReINVITEChangesNothing`）。

P-CSCF と違うところは 2 つです。

- TrGW が 2xx の SDP を受け取らないときです。IBCF はその 2xx を先へ渡しません。その SDP は、TrGW の向こうにある、2xx を送った側のアドレスを示すためです。応答を待っている要求には 2xx の代わりに 500 を返し、両方へ BYE を送ります（`internal/ibcf/call.go` の `notPassedOn`、`internal/ibcf/refusedanswer_test.go` の `TestRefusedAnswerWithinTheCallEndsTheCall`）。
- 成立したアドレスの置き場です。IBCF は B2BUA で、呼の 2 つのダイアログは、その INVITE を受けた台のプロセスの中にあります。ダイアログの中の要求は、いつも同じ台に戻ってきます。そのため、成立したアドレスもその台のメモリに置けば足ります。台が止まれば呼も止まり、保存先が残っていれば、同じ名前で起動し直した台がその記録から呼を終わらせます（[網間接続](interconnect.md) と [保守で止めることと、突然失うこと](design-maintenance.md)）。

限界は次のとおりです。

- PRACK の行き違いが 1 つだけ残ります。`prackAnswers` が PRACK の答えを認めてから、その SDP が TrGW を通り、`agree` が `agreed` に書くまでには間があります。そのあいだに誤りの応答が通ると、`rollBack` がオファーとアンサーを取り消したあとで、`agree` がそれを `agreed` に書き戻します。このような誤りの応答は、UAS がアンサーを受け取る前に送ったものです。IBCF が誤りの応答を渡したあとに来た PRACK は、呼まで届きません。IBCF はその区間の UAS で、その UA が自分で 200 を返します。

**同時に進むオファー。** 2 つの当事者が、別々の要求でそれぞれオファーを送ることがあります。IBCF は、ある要求が失敗したとき、その要求が動かしたターミネーションだけを戻します（`rollBack`）。もう一方の要求が動かしたターミネーションは、その要求の結果を待ちます。失敗した要求が、オファーとアンサーを取り消す re-INVITE のときも同じです。

## 試験で確かめていること

この章の説明は、次のコードと試験に照らして確かめたものです。どの試験も、このリポジトリの Go の試験として通ることを確かめています。試験の相手役と中継ノードは試験用のもので、試験はそれらが返す応答で流れを作ります。

- `internal/pcscf/rollback_test.go` の `TestRejectedOfferPutsTheRelayBack`。UPDATE と re-INVITE のそれぞれで、どちらの当事者のオファーでも、488 のあとにターミネーションが前のアドレスへ送り、呼が続くことを確かめています。
- 同じファイルの `TestCancelledReInvitePutsTheRelayBack`。re-INVITE のあいだは中継ノードがオファーのアドレスへ送り、取り消しの 487 のあとに前のアドレスへ戻ることと、CANCEL の Reason が相手に届くことを確かめています。
- 同じファイルの `TestRejectedOfferGoesBackToTheLastOfferAndAnswer`。戻る先が INVITE のときのアドレスではなく、最後に 2xx を受けた re-INVITE のオファーとアンサーのアドレスであることを確かめています。
- 同じファイルの `TestRejectedOfferAfterAPreviewPutsBothSidesBack`。信頼性のない 183 で動いた側も含めて、両方のターミネーションが戻ることを確かめています。
- 同じファイルの `TestRejectedOfferEndsTheCallWhenTheRelayDoesNotGoBack`。戻す `Modify` が失敗すると、488 が渡ったあとで両方に BYE が届き、PCRF のセッションとコンテキストが解放されることを確かめています。
- `internal/pcscf/renegotiate_test.go` の `TestRejectedOfferAfterAPreviewKeepsTheAuthorisedMedia`。相手が re-INVITE へのアンサーを信頼性のない 183 で見せてから 488 で断っても、PCRF が INVITE のときのメディアを許可したままで、中継ノードには呼のコンテキストが 1 つだけあることを確かめています。そのあとのオファーが 200 で応答できると、PCRF はそのアンサーのメディアを許可します。
- 同じファイルの `TestAnswerAfterAPreviewIsAuthorisedOnce`。信頼性のない 183 のあとに相手が 200 を返すと、PCRF は 183 では何も受け取らず、200 のメディアを 1 回だけ受け取ることを確かめています。
- 同じファイルの `TestRejectedOfferAfterAReliableAnswerGoesBack`。UE が re-INVITE でオファーし、相手が信頼性のある 183 でアンサーを返し、UE が PRACK で確認したあとで、相手がプリコンディションの無いときは 488、あるときは 488 か 580 で断ります。UE が re-INVITE を取り消し、相手が 487 を返す場合も、プリコンディションの有無の両方で確かめます。両方のターミネーションが INVITE のメディアへ戻ること、ダイアログの記録がそのアドレスとメディアに戻ること、PCRF が re-INVITE について 2 回サービス情報を受け取ること（183 のアンサーと、INVITE のメディアをもう一度）を確かめています。そのあと UE が INVITE のメディアを re-INVITE で改めてオファーし、その 200 のあとも、中継ノード、記録、PCRF がそのメディアのままであることも確かめています。
- 同じファイルの `TestRefusedAnswerOfThe2xxAfterAPreviewReleasesTheDialog`。中継ノードが信頼性のない 183 の SDP を受け取り、200 のアンサーを受け取らないと、200 とその ACK が渡ったあとで両方に BYE が届き、PCRF がそのアンサーを受け取らないことを確かめています。
- 同じファイルの `TestRefusedAnswerOfThe2xxAfterAReliableAnswerWithPreconditionsKeepsTheCall`。相手が re-INVITE に信頼性のある 183 でプリコンディション付きのアンサーを返し、UE が PRACK で確認したあとで、中継ノードが 200 の SDP を受け取りません。アンサーはすでに成立しているので、200 とその ACK が渡り、どちらにも BYE が届かず、中継ノードに呼のコンテキストが残ることを確かめています。
- `internal/pcscf/interleave_test.go` と `internal/ibcf/interleave_internal_test.go` の `TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt`。上のプリコンディションのある場合と同じですが、580 の前に、どちらかの側の UPDATE が re-INVITE の中でオファーとアンサーを済ませています。両側を動かす UPDATE（re-INVITE と 183 にプリコンディションが無い場合も含む）、re-INVITE が動かさなかった側だけを動かす UPDATE、UE または発信者がプリコンディションを満たしたことを伝える UPDATE の場合です。580 のあと、各ターミネーションが INVITE のメディアへ戻ること、ダイアログの記録と呼がそのアドレスを持つこと、PCRF が UPDATE のメディアではなく INVITE のメディアをもう一度受け取ることを確かめています。
- `internal/pcscf/interleave_test.go` と `internal/ibcf/interleave_internal_test.go` の `TestUPDATEAnsweredAfterTheErrorOfItsReINVITE`。上と同じで、プリコンディションの有無を問わず、または PRACK がオファーに答えたオファーの無い re-INVITE のあとで、どちらかの当事者の UPDATE がまだ最終応答を待っているうちに 580 が通ります。580 は、UPDATE を送った側に面したターミネーションに何も伝えず、もう一方のターミネーション、ダイアログの記録または呼の `agreed`、P-CSCF では PCRF を、INVITE のものに戻します。そのあと UPDATE に 200 が返ると、両方のターミネーション、記録、PCRF が UPDATE のオファーとアンサーになります。488 が返ると、そのターミネーションも INVITE のものに戻り、PCRF は何も受け取りません。
- `internal/pcscf/interleave_test.go` の `TestReINVITEThatFailsAfterAnUPDATEWhose2xxHadNoAnswerGoesBack`。相手がオファーのある UPDATE を送り、UE がアンサーの無い 200 でそれを終えます。そのあと UE が re-INVITE でオファーし、相手は信頼性のある 183 で答えてから 580 で終えます。200 で UPDATE は終わったので、記録はオファーがアンサーを待っている要求を示しておらず、両方のターミネーションが INVITE のアドレスに戻ります。
- 同じファイルの `TestSecondOfferOfTheUEWhileItsUPDATEWaitsLeavesThatUPDATEOnItsWay`。信頼性のある 183 で答えた re-INVITE の中で、UE の UPDATE が最終応答を待っているうちに、UE が同じオファーで 2 つめの UPDATE を送り、相手は 500 で答えます。記録は最初の UPDATE を示したままなので、re-INVITE の 580 はアクセス側のターミネーションをそのオファーが示す先のままにし、そのあと最初の UPDATE の 200 がオファーとアンサーを成立させます。
- `internal/pcscf/interleave_test.go` の `TestReINVITEOfTheFarEndAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt`。上と同じですが、re-INVITE を送るのは相手で、その UAC はコア側のターミネーションに面しています。UE を INVITE のアドレスへ戻す UPDATE のあと、UE の 580 でコア側のターミネーションが戻り、アクセス側のターミネーションには何も伝えないことを確かめています。
- 同じファイルの `TestReINVITEAnsweredInAReliable183ThatFailsAfterTheStoreMissedItsAnswerGoesBack`。プリコンディションの有無によらず、信頼性のある 183 が通るあいだだけ保存先が失敗するので、中継ノードは re-INVITE と 183 が示した先へ送るのに、記録は INVITE のアドレスのままです。580 のあと、両方のターミネーションが INVITE のアドレスへ戻ること、保存先が残した相手の UPDATE のあとでも同じであること、記録と PCRF が INVITE のメディアで終わることを確かめています。
- 同じファイルの `TestReINVITEAnsweredInAReliable183ThatFailsWhileTheStoreFailsGoesBackFromItsOwnAddresses`。相手の UPDATE がコア側のターミネーションだけを動かしたあと、580 が届いたときに保存先が失敗します。アクセス側のターミネーションが re-INVITE のオファーから戻ること、コア側のターミネーションが UPDATE の示した先へ送り続けること、記録が UPDATE のオファーとアンサーのままであること、PCRF が INVITE のメディアを受け取ることを確かめています。
- `internal/pcscf/offerless_test.go` の `TestOfferInThe2xxOfAReINVITEWithoutAnOfferIsRelayedAndAuthorised` と `TestOfferInThe2xxOfTheUEIsRelayedAndAuthorised`。オファーの無い re-INVITE をどちらの当事者が受けても、その 2xx のオファーが受けた側に面したターミネーションを動かしてもう一方のターミネーションのアドレスを書き、ACK のアンサーがもう一方のターミネーションを動かし、PCRF が ACK のあとでだけサービス情報を受け取ることを確かめています。
- 同じファイルの `TestACKWithTheAnswerSentAgainReachesThePCRFOnce`、`TestOfferInThe2xxSentAgainReachesThePCRFOnce`、`TestACKOfAnotherRequestLeavesTheOfferOfThe2xxWaiting`。送り直された ACK や 2xx は PCRF にもう届かないことと、送り直された INVITE の ACK や、re-INVITE と同じ CSeq の番号を持つ相手の ACK では、オファーが自分の ACK を待ち続けることを確かめています。
- 同じファイルの `TestOfferOfTheNextUPDATEThatFailsGoesBackToTheOfferOfThe2xx`。2xx のオファーと ACK のアンサーが最後に成立したものになり、そのあとの UPDATE が断られると、中継ノードがそこへ戻ることを確かめています。
- 同じファイルの `TestFailedReINVITEWithoutAnOfferAfterAPreviewGoesBack` と `TestFailedReINVITEWithoutAnOfferEndsTheCallWhenTheRelayDoesNotGoBack`。信頼性のない 183 がオファーを先に見せたあとの 488 で、コア側のターミネーションが戻り、呼が続き、PCRF が何も受け取らないことを確かめています。中継ノードが戻らなければ、488 のあとで両方に BYE が届きます。
- 同じファイルの `TestFailedReINVITEWithoutAnOfferAfterAPreviewAndAReliableOfferGoesBack`。信頼性のない 183 がオファーを見せ、続く信頼性のある 183 がオファーを運び（プリコンディションの有無の両方）、UE が PRACK でアンサーを返したあとで、re-INVITE が 488 で終わります。両方のターミネーションが INVITE とそのアンサーの示した先へ戻ること、ダイアログの記録がそのアドレスとメディアに戻ること、PCRF が PRACK のメディアのあとで INVITE のメディアをもう一度受け取ること、どちらにも BYE が届かないことを確かめています。
- 同じファイルの `TestRefusedOfferInThe2xxReleasesTheDialog` と `TestRefusedOfferInThe2xxAfterAPreviewReleasesTheDialog`。中継ノードが 2xx のオファーを受け取らないと、その前に 183 があってもなくても、2xx が渡り、その ACK のあとに BYE が届き、PCRF が何も受け取らないことを確かめています。
- 同じファイルの `TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatFailsIsReleasedAtOnce` と `TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatSucceedsIsReleasedAfterTheACK`。中継ノードが 183 のオファーを受け取らず、そのあと re-INVITE が 486 か取り消しの 487 で終わるか、最終応答の来ないまま終わると、その応答を渡したところで両方へ BYE が届き、コンテキストと PCRF のセッションが解放されることを確かめています。183 に信頼性があってもなくても同じです。re-INVITE が代わりに 2xx を得たときは、BYE はその ACK を待ちます。
- 同じファイルの `TestPRACKOfARefusedOfferInAReliable183GoesOnAsItCame`。中継ノードが信頼性のある 183 のオファーを受け取らないと、アンサーの入った PRACK が、UE の送ったときと同じ SDP、`Content-Type`、`RAck` のまま相手に届くことを確かめています。アクセス側のターミネーションは動かず、ラッチし直しも求められず、PCRF は何も受け取らず、2xx への ACK のあとに両方へ BYE が届きます。
- 同じファイルの `TestOfferInAReliable183AndTheAnswerInThePRACKAreRelayedAndAuthorised`。相手が信頼性のある 183 でオファーし、UE が PRACK を返します。オファーが コア側のターミネーションを、アンサーが アクセス側のターミネーションを動かし、ダイアログの記録が両方のアドレスを持ち、PRACK が通ったところで PCRF がオファーとアンサーを受け取ることを確かめています。オファーを繰り返す 2xx と、アンサーの無いその ACK は何も変えず、PCRF にも届きません。
- 同じファイルの `TestPRACKWithTheAnswerSentAgainReachesThePCRFOnce`。同じ 183 に送り直された PRACK は何も動かさず、ラッチし直しも求めず、PCRF にも届かないことを確かめています。
- 同じファイルの `TestRefusedAnswerInThePRACKReleasesTheDialog`。中継ノードが PRACK のアンサーを受け取らないと、PRACK は 500 を受けて先へ進まず、両方に BYE が届き、PCRF が何も受け取らないことを確かめています。
- 同じファイルの `TestRefusedAnswerInTheACKReleasesTheDialog`。中継ノードが ACK のアンサーを受け取らないと、相手には ACK が届かず BYE が届き、UE にも BYE が届き、PCRF が何も受け取らないことを確かめています。
- `internal/pcscf/refusedoffer_test.go` の `TestRefusedOfferWithinTheDialogIsRejected`。中継ノードが `Modify` を断ると、P-CSCF が 500 を返して要求を先へ渡さず、呼が続き、次のオファーは通ることを確かめています。
- 同じファイルの `TestOfferWithinTheDialogEndsTheCallWhenTheRelayMayHaveTakenIt`。中継ノードが期限内に応答しない場合（試験の中継ノードは変更を実行している）と、コンテキストを無くしたと応答する場合に、500 と両方への BYE になることを確かめています。
- `internal/pcscf/refusedanswer_test.go` の `TestRefusedAnswerWithinTheDialogReleasesTheCall`。応答のアンサーを中継ノードが受け取らないと、200 が渡ったあと（re-INVITE なら ACK のあと）に BYE が届くことを確かめています。
- `internal/ibcf/rollback_test.go` の `TestRejectedOfferPutsTheTrGWBack`、`TestRejectedOfferEndsTheCallWhenTheTrGWDoesNotGoBack`、`TestCancelledReInvitePutsTheTrGWBack`、`TestRejectedOfferAfterAPreviewGoesBackToTheLastOfferAndAnswer`、`TestRejectedOfferAfterAReliableAnswerGoesBack`。IBCF と TrGW で同じ規則が働くことを確かめています。信頼性のある 183 でプリコンディションの無いアンサーが成立したあとの 488 でも、プリコンディションのあるアンサーのあとの 580 でも、どちらのアンサーのあとに UE A1 が取り消して着信側が返す 487 でも、それぞれの TrGW で、両方のターミネーションが re-INVITE の前の送り先へ戻ります。
- `internal/ibcf/interleave_internal_test.go` の `TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt`。信頼性のある 183 のアンサーのあと（プリコンディションの有無の両方）、または別のポートを示す 2 つ目の信頼性のある 183 のあとの 488 で、TrGW の両方のターミネーションと `agreed` が INVITE とその 200 のものに戻ることを確かめています。発信者がそのあとでそのセッションを re-INVITE で改めてオファーしても、そのままです。
- `internal/pcscf/interleave_test.go` と `internal/ibcf/interleave_internal_test.go` の `TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer` と `TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack`、前者の `TestReINVITEThatFailsAfterASecondReliable183GoesBackToBeforeIt`、後者の `TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack`。re-INVITE の 2xx と行き違ったオファーの UPDATE が 491 を受けても、ターミネーションはその 2xx のアンサーに残ります。オファーの無い re-INVITE が、信頼性のある 183 のオファーに PRACK が答える前に失敗すると、オファーした側に面するターミネーションは INVITE の示した先へ戻り、ダイアログの記録も戻ります。その前に信頼性のない 183 があってもなくても同じです。PRACK のあとなら両方のターミネーションが戻り、呼は INVITE のアドレスを再び保持します。アンサーを返した信頼性のある 183 のあとに、別のポートを示す信頼性のある 183 が続き、580 で終わると、中継ノードとダイアログの記録は INVITE のものに戻ります。
- `internal/pcscf/interleave_test.go` と `internal/ibcf/interleave_internal_test.go` の `TestPRACKAfterTheFailureOfItsReINVITEChangesNothing`。re-INVITE への誤りの応答のあとに通る、アンサーを入れた PRACK は、中継ノードか TrGW のアドレスで先へ渡り、それも成立したアドレスも動かしません。P-CSCF では PCRF にも届きません。
- `internal/sip/indialog_test.go` の `TestA481WithinTheDialogEndsTheCall` と `internal/sip/reinviteprack_test.go` の `TestPRACKOfAReINVITEThatGets481EndsTheCall`。ダイアログの中の要求が 481 を受けると、UA が BYE で呼を終わらせることを確かめています。re-INVITE そのものの時間切れを確かめる試験は無く、その場合の UA の動きは、上で引いた `lost` を呼ぶコードから読んだものです。

## 手順書とスライドで見る

手順書の通常の構成では、オファーを断る相手や、応答しない中継ノードを作れません。この章の流れは、上の試験で動かせます。たとえば `go test ./internal/pcscf -run 'TestRejectedOffer|TestRefusedOffer|TestCancelledReInvite'` です。信号の順をシーケンス図で見たいときは、手順書の [中継ノードがオファーを受け取らないとき](../../guide/ja/call.md#中継ノードがオファーを受け取らないとき)、[相手がオファーを断ったとき](../../guide/ja/call.md#相手がオファーを断ったとき)、[オファーを求める re-INVITE](../../guide/ja/call.md#オファーを求める-re-invite)、網間接続の [呼の中の re-INVITE](../../guide/ja/interconnect.md#呼の中の-re-invite) と [TrGW が SDP を受け取らないとき](../../guide/ja/interconnect.md#trgw-が-sdp-を受け取らないとき) にあります。

次の章では、ノードを運用から外すときと、ノードを突然失うときに、処理中の仕事がどうなるかを見ます。[保守で止めることと、突然失うこと](design-maintenance.md)
