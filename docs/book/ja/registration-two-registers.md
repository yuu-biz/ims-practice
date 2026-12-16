# REGISTER が 2 回送られる理由

[初回登録](first-registration.md) では、IMS-AKA の初回登録が REGISTER、401、REGISTER、200 OK の 4 つのメッセージで完了することを説明しました。この章では同じ往復を、この構成のソフトフォン型の UE が使う SIP Digest 認証で追い、2 つの REGISTER の違い、担当の S-CSCF を決める仕組み、401 を返す前後に各ノードが記録する情報を、仕様の条項と関数で確かめます。

SIP Digest 認証で初回登録するとき、UE は自分の識別子を Authorization ヘッダに入れます。S-CSCF が発行する nonce はまだ届いていないので、認証応答（`response`）は空です。nonce が 401 で届くと、UE は認証応答を計算し、CSeq を 1 つ進めた REGISTER に入れます。2 つの REGISTER のあいだに、HSS には担当の S-CSCF が記録されます。S-CSCF が登録情報を保存するのは、認証応答を検証し、HSS からプロファイルを受け取ったあとです。

## この章で扱う構成

例は `deploy/compose` の構成で、SIM カードの無いソフトフォン型の UE が SIP Digest 認証で登録する場合です。ノードは UE、P-CSCF、I-CSCF、S-CSCF、HSS の 5 つです。P-CSCF が I-CSCF を DNS で探す処理はこの章では省きます。I-CSCF が S-CSCF を選ぶ図には DNS も描かれていますが、この章の往復では DNS への矢印はありません。VoLTE の端末が IMS-AKA で登録する場合も往復の形は同じで、401 のチャレンジの内容と、P-CSCF とのあいだのセキュリティアソシエーションが異なります。それは [VoLTE の登録と通話](volte.md) で扱います。

この章が引用する仕様の版は TS 24.229 V18.11.0、TS 29.228 V18.0.0、TS 29.229 V18.1.0 です。 図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。

## 往復の全体像

![UE から見ると REGISTER、401、REGISTER、200 OK の往復。網の中では I-CSCF が HSS に 2 回 UAR を送り、S-CSCF が MAR と SAR を 1 回ずつ送る](figures/04-registration.overview.done.svg)

UE から見ると、やり取りは REGISTER、401、REGISTER、200 OK の 4 つです。網の中では HSS への問い合わせが 4 回あります。I-CSCF が送る UAR が 2 回、S-CSCF が送る MAR と SAR が 1 回ずつです。2 つの REGISTER はどちらも P-CSCF と I-CSCF を経由して S-CSCF に届き、401 と 200 OK は同じ経路を逆にたどって UE に戻ります。

2 つの REGISTER の違いは、Authorization、Call-ID、CSeq の 3 つのヘッダに現れます。次は、ソフトフォン型の UE 1（Compose の `ue`）が送った 1 回目の REGISTER、UE 1 に届いた 401、UE 1 が送った 2 回目の REGISTER の行です。UE が送受信するメッセージと試験が照らし合わせている記録から引き、ここで読まない行と、行の中で読まない所を `…` で省きました。nonce、`response`、`cnonce`、Call-ID は実行のたびに変わり、ここにあるのは記録を採ったときの値です。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0
…
Call-ID: 67GBTOJJC7SWDSN7IBLTZPGEYP
CSeq: 1 REGISTER
…
Authorization: Digest username="001010000000001@ims.mnc001.mcc001.3gppnetwork.org", … nonce="", … response=""
```

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 401 Unauthorized
…
WWW-Authenticate: Digest realm="ims.mnc001.mcc001.3gppnetwork.org", nonce="D5QPMNLETTJYWJRK3NNCEHSEG4", algorithm=MD5, qop="auth"
```

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0
…
Call-ID: 67GBTOJJC7SWDSN7IBLTZPGEYP
CSeq: 2 REGISTER
…
Authorization: Digest username="001010000000001@ims.mnc001.mcc001.3gppnetwork.org", … nonce="D5QPMNLETTJYWJRK3NNCEHSEG4", … response="0cef25cbd0467775d747b768d3cbe0e5", algorithm=MD5, cnonce="WT7LVQLX62YSZL5B", qop=auth, nc=00000001
```

1 回目の Authorization は、`nonce` と `response` を空にしています（TS 24.229 5.1.1.2.3）。401 の `nonce` の値 `D5QPMNLETTJYWJRK3NNCEHSEG4` は S-CSCF が作ったもので（RFC 7616 3.3）、2 回目の Authorization の `nonce` に同じ値が入っています。UE は 401 の nonce を保存し、その nonce で作った認証応答を、401 と同じ Call-ID の REGISTER に入れます（TS 24.229 5.1.1.5.4）。3 つのヘッダの違いをまとめると、次の表になります。

| ヘッダ | 1 回目 | 2 回目 |
| --- | --- | --- |
| Authorization | `username` にプライベートユーザ識別子。`nonce` と `response` は空 | 401 で受け取った `nonce` と、それに対する `response`。`cnonce`、`nc=00000001`、`qop=auth` も入る |
| Call-ID | UE が選んだ値 | 1 回目と同じ |
| CSeq | 1 | 1 つ増えて 2 |

2 回目の Authorization にある 3 つのパラメータは、RFC 7616 3.4 が定めるものです。`cnonce` は UE が選ぶ乱数で、S-CSCF の nonce と一緒に `response` の計算に入ります。`response` はパスワードそのものではなく、パスワード、nonce、`cnonce`、`nc`、`qop` などから計算したハッシュです（RFC 7616 3.4.1）。`nc`（nonce count）は、UE がその nonce を使って送った要求の数を 16 進数で数えた値です。401 で受け取った nonce を初めて使うので `00000001` になります。`qop`（quality of protection）は保護の方式で、`auth` は認証だけで、本文の完全性は守らないことを表します。

1 回目の Authorization ヘッダは空ではありません。認証に使うプライベートユーザ識別子を、チャレンジを受け取る前に網へ伝えています。S-CSCF はこの識別子で HSS に認証情報を要求します。

## 担当の S-CSCF を選ぶのは I-CSCF

1 回目の REGISTER を受け取った I-CSCF は、この利用者を担当する S-CSCF を知りません。そこで HSS に UAR（User-Authorization-Request）を送ります（TS 29.228 6.1.1）。

まだどの S-CSCF も割り当てられていないので、HSS は DIAMETER_FIRST_REGISTRATION（2001）で応答します。この応答に S-CSCF の名前は含まれず、担当する S-CSCF に必要な能力（Server-Capabilities）が含まれます。S-CSCF を選ぶのは I-CSCF です（TS 29.228 6.7）。

![I-CSCF が UAA の Server-Capabilities を受け取り、設定にある S-CSCF の中から必須の能力を持つものを選ぶ](figures/04-registration.select.choose.svg)

I-CSCF のコードでは、この分岐が次の数行です。

[internal/icscf/icscf.go](../../../internal/icscf/icscf.go)

```go
	server := uaa.ServerName
	if server == "" {
		server = i.choose(uaa.ServerCapabilities)
		if server == "" {
			// 5.3.1.3: no S-CSCF has the mandatory capabilities.
			log.Warn("no S-CSCF has the capabilities", "capabilities", uaa.ServerCapabilities)
			st.Respond(sip.NewResponse(req, 600, sip.NewTag()))
			return
		}
	}
	log.Info("selected S-CSCF", "server_name", server, "result", uaa.Result.String())
```

入力は HSS の応答 `uaa` です。Server-Name があればそれを使い、無ければ `choose` が、設定の S-CSCF の一覧から、必須の能力をすべて持ち任意の能力を最も多く持つものを選びます。どの S-CSCF も必須の能力を持たなければ、I-CSCF は 600 を返します。1 回目の REGISTER では Server-Name が無いので、`choose` の側を通ります。

I-CSCF は選んだ S-CSCF を保持しません。I-CSCF には登録の状態が残らず、選んだ結果は REGISTER の転送先として使われるだけです。それでも 2 回目の REGISTER が同じ S-CSCF に届くのは、次の節のとおり HSS が担当を記録するからです。

## 401 を返す前に HSS と S-CSCF が記録する情報

REGISTER を受け取った S-CSCF は、HSS に MAR（Multimedia-Auth-Request）を送ります（TS 24.229 5.4.1.2.1、TS 29.228 6.3）。REGISTER に `integrity-protected` パラメータが無いので、S-CSCF は認証方式を `Unknown` にして HSS に選ばせます。HSS は SIP Digest 認証を選び、MAA（Multimedia-Auth-Answer）で応答します。

ここで 2 つのノードがそれぞれ別の情報を記録します。

![HSS が MAR を受け取り、この S-CSCF を利用者の担当として記録し、認証中の印を付ける](figures/04-registration.challenge.assign.svg)

- **HSS** は、MAR を送ってきた S-CSCF をこの利用者の担当として記録し、認証中の印を付けます。登録が完了したわけではありません。
- **S-CSCF** は、自分で生成した nonce と HSS から受け取った H(A1) を、チャレンジとして認証待ちの記録に保存します。認証を求めた REGISTER の Call-ID と、401 で提示するアルゴリズムも一緒に保存します。そして、認証応答を待つタイマー reg-await-auth（TS 24.229 Table 7.8.1 で 4 分）を開始します。

MAA に含まれるのはパスワードそのものではなく H(A1) です。H(A1) は、ユーザー名、realm、パスワードから計算したハッシュ値です（RFC 7616 3.4.2）。S-CSCF はこれだけで UE の認証応答を検証できます。ただし H(A1) を知っていれば同じ realm で正しい認証応答を作成できるので、パスワードではないとはいえ認証用の秘密情報として扱います。

![S-CSCF は自分で生成した nonce を認証待ちの記録に保存する。図の N1 はこの nonce を表す例示値](figures/04-registration.challenge.store.svg)

S-CSCF は 401 Unauthorized を返します。TS 24.229 5.4.1.2.1B は、S-CSCF が使える Digest のアルゴリズムごとに WWW-Authenticate を 1 つずつ入れ、最も優先するアルゴリズムを先に並べるよう求めています。それぞれに realm、nonce、algorithm、qop が入ります。Digest の規定は RFC 7616 と RFC 8760 によるもので（5.4.1.2.2A）、MD5 は以前の版との互換のためだけに残っています。この S-CSCF が提示するのは MD5 だけです。HSS のスタブが MD5 の H(A1) しか渡さないためで、これは簡略化です。そのため、[往復の全体像](#往復の全体像) に載せた 401 の行のとおり、WWW-Authenticate は 1 つで、realm、nonce、`algorithm=MD5`、`qop="auth"` が入ります。図の `N1` は説明のための例の値で、記録の 401 では `D5QPMNLETTJYWJRK3NNCEHSEG4` にあたります。401 という応答コードが常に正常な処理を表すわけではありませんが、初回の REGISTER に対する 401 は、登録を受け付ける前に認証応答を求めるための、手順どおりの応答です。

## 2 回目の REGISTER が同じ S-CSCF に届く理由

UE はパスワードと nonce から認証応答を計算し、2 回目の REGISTER を送ります。P-CSCF は Authorization ヘッダに `integrity-protected="ip-assoc-pending"` を付けます（TS 24.229 5.2.2.3）。この要求がチャレンジへの認証応答であり、IP の対応付けはまだ無いことを S-CSCF に伝えるためです。

I-CSCF は 1 回目の REGISTER を保持していないので、もう一度 UAR を送ります。今度は HSS の応答が異なります。

![2 回目の UAR に対して、HSS は DIAMETER_SUBSEQUENT_REGISTRATION と Server-Name を返す。下の表は、1 回目の UAA（DIAMETER_FIRST_REGISTRATION と Server-Capabilities）と 2 回目の UAA を並べたもの](figures/04-registration.second-register.compare.svg)

応答が変わるのは、HSS の記録が変わったからです。HSS のコードでは、UAR への応答の最後が次のようになっています。

[internal/hss/hss.go](../../../internal/hss/hss.go)

```go
	case u.ServerName != "":
		// Not registered, but an S-CSCF was stored by a MAR whose
		// authentication is still pending: send the user there again.
		return cx.UserAuthorizationAnswer{Result: diameter.Experimental(cx.DiameterSubsequentRegistration), ServerName: u.ServerName}
	}
	caps := h.config.ServerCapabilities
	return cx.UserAuthorizationAnswer{Result: diameter.Experimental(cx.DiameterFirstRegistration), ServerCapabilities: &caps}
```

利用者はまだ登録されていませんが、MAR のときに記録した S-CSCF の名前 `u.ServerName` があります。そのため HSS は DIAMETER_SUBSEQUENT_REGISTRATION（2002）と Server-Name で応答します（TS 29.228 6.1.1.1）。1 回目の応答は、名前が無かったので最後の行の DIAMETER_FIRST_REGISTRATION と Server-Capabilities でした。

I-CSCF は前の節の分岐で Server-Name のある側を通り、`choose` を呼ばずにその S-CSCF へ転送します。2 回目の REGISTER が同じ S-CSCF に届くのは HSS が担当を記録しているからで、I-CSCF が前の選択を保持しているからではありません。別の I-CSCF が 2 回目を受け取っても、同じ S-CSCF に届きます。

## 認証応答を検証してから登録する

2 回目の REGISTER を受け取った S-CSCF は、保存していたチャレンジと照合します。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) check(req *sip.Message, c sip.Credentials, ch Challenge) verdict {
	if req.Get("Call-ID") != ch.CallID || c.Realm != ch.Realm || c.CNonce == "" || c.NC == "" {
		return wrong
	}
	// Step 3: the algorithm is one that the 401 offered.
	if !ch.offers(c.Algorithm) {
		return wrong
	}
	want, err := sip.DigestResponse(ch.digestHA1(c.Algorithm), sip.REGISTER, c)
	if err != nil || subtle.ConstantTimeCompare([]byte(want), []byte(c.Response)) != 1 {
		return wrong
	}
	// A fresh nonce is answered with the first nonce count.
	if c.Nonce != ch.Nonce || c.NC != "00000001" {
		return stale
	}
	return valid
}
```

入力は、届いた REGISTER `req`、その Authorization ヘッダの値 `c`、保存していたチャレンジ `ch` です。関数は 4 つの条件を順に確かめます。

1. Call-ID が認証を求めた REGISTER と同じか、realm が S-CSCF の提示したものか、認証応答に `cnonce` と `nc` があるか。どれかが欠ければ、チャレンジへの認証応答になっていません（TS 24.229 5.4.1.2.2A）。
2. UE が Authorization ヘッダに書いたアルゴリズムが、401 で提示したものか。ここでは MD5 です。アルゴリズムを書かない認証応答も MD5 とみなします。RFC 7616 は、`algorithm` が無いときは MD5 とみなすと定めています（3.3）。提示していないアルゴリズムの認証応答は、H(A1) を求める前に、この条件で `wrong` になります。
3. そのアルゴリズムの H(A1) から計算した期待値が、UE の `response` と一致するか。一致しなければパスワードが異なります。SIP Digest 認証では、`ch.digestHA1` が返すのは HSS から受け取った H(A1) そのものです。同じ関数は、IMS-AKA では認証ベクトルから H(A1) を計算します（[VoLTE の登録と通話](volte.md)）。
4. 認証応答が、いま認証待ちの nonce への最初の認証応答か。`nc` が `00000001` なら、UE がその nonce を初めて使ったことになります。パスワードは正しいのに nonce が古い場合は、誤りではなく `stale` として扱い、新しい nonce でチャレンジし直します（TS 24.229 5.4.1.2.3B）。

`valid` なら、S-CSCF はチャレンジを削除し、Server-Assignment-Type が `REGISTRATION`（1）の SAR（Server-Assignment-Request）を HSS に送ります。HSS は利用者がこの S-CSCF に登録されたと記録し、SAA の User-Data でユーザープロファイルを返します。プロファイルには、一緒に登録されるパブリックユーザ識別子と iFC が含まれます。S-CSCF はそのあとで登録情報を保存し、200 OK を返します。200 OK を受け取った P-CSCF は、Service-Route と P-Associated-URI の識別子を保存し（TS 24.229 5.2.2.1）、UE の送信元の IP アドレスとポートを識別子に結び付ける IP の対応付けを作ります（5.2.2.3）。

![S-CSCF が認証応答を検証し、SAR と SAA のあとで登録情報を保存する。P-CSCF は 200 OK を受けて経路と IP の対応付けを保存し、200 OK が UE に戻る](figures/04-registration.accept.registered.svg)

この流れの中で、3 つのノードが持つ情報は同時には変わりません。

| 時点 | HSS が記録している情報 | S-CSCF が保存している情報 | UE が知っていること |
| --- | --- | --- | --- |
| 1 回目の UAR と UAA | 加入者が存在すること。必要な能力 | まだ何も無い | REGISTER を送った |
| MAR、MAA、401 | この S-CSCF が担当。認証中 | チャレンジ（nonce、H(A1)、Call-ID、アルゴリズム）と、認証応答の期限 | 401 で nonce を受け取った |
| 認証応答が正しく、SAR と SAA が完了した | この S-CSCF に登録済み。プロファイル | 登録情報（Contact、Path、有効期限、識別子、iFC、Call-ID と CSeq） | まだ応答を待っている |
| 200 OK が UE に届いた | 同じ | 同じ | 登録が完了した。rspauth で S-CSCF も H(A1) を知っていることを確かめ、Service-Route と有効期限を受け取る |

HSS の「登録済み」の記録、S-CSCF による登録情報の保存、UE による 200 OK の受信は、それぞれ別の時点に起きます。途中でノードが停止すると、この差が残ります。その扱いは [複数台と障害で引き継ぐもの](design-shared-state.md) で説明します。

200 OK の Authentication-Info ヘッダにある `rspauth` は、S-CSCF も H(A1) を知っていることを示します（RFC 7616 3.5）。UE はこれを検証して、網の側も正規であることを確かめます。

## 401 と 403 の違い

パスワードが誤っている場合も、2 回目の REGISTER までは同じように進みます。結果が分かれるのは S-CSCF の `check` で、期待値と一致しないので `wrong` になります。TS 24.229 5.4.1.2.3B は、このとき 403 で拒否することと、新しいチャレンジの 401 を送り直すことの、どちらも認めています。この実装は 403 を選びます。S-CSCF は 403 Forbidden を返し、Server-Assignment-Type が AUTHENTICATION_FAILURE（9）の SAR を HSS に送ります。初回登録なら HSS は記録していた担当の S-CSCF を削除するので、次の試行はまた最初の UAR から始まります。

401 は認証応答を求める応答で、403 は認証応答が誤っていることを示す応答です。チャレンジを受けた REGISTER と異なる Call-ID で認証応答を送った場合も、`check` の最初の条件に当たり 403 になります。

## SIP Digest と IMS-AKA の違い

往復の形と `check` の手順は、IMS-AKA でも同じです。違うのは、S-CSCF が HSS から受け取る値と、UE が網を確かめる時点です。

| | SIP Digest | IMS-AKA |
| --- | --- | --- |
| MAA で HSS が渡す値 | H(A1) | 認証ベクトル（RAND、AUTN、XRES、CK、IK） |
| 401 の nonce | S-CSCF が作る乱数 | RAND と AUTN を並べて base64 にしたもの（RFC 3310 3.2） |
| UE が網を確かめる時点 | 200 OK の `rspauth` を受け取ったとき | 401 の AUTN を検証したとき |
| 認証応答のパスワード | 利用者のパスワード | RES（AKAv1-MD5、RFC 3310 3.3）、または RES、IK、CK から作った値（AKAv2-SHA-256） |
| 401 で提示するアルゴリズム | MD5 | AKAv2-SHA-256、AKAv1-MD5 の順 |
| 登録のあとに残るもの | 登録情報 | 登録情報と、CK と IK から作った P-CSCF とのセキュリティアソシエーション |

RES、IK、CK からパスワードを作る方法は RFC 4169 2.1 が定めています。RFC 4169 が名前を挙げる例は `AKAv2-MD5` だけで、`AKAv2-SHA-256` というアルゴリズムの名前は TS 24.229 が使います（5.4.1.2.1A）。

S-CSCF の側では、この違いが期待値の H(A1) を選ぶ 1 つの関数に収まっています。

[internal/scscf/store.go](../../../internal/scscf/store.go)

```go
func (c Challenge) digestHA1(algorithm string) string {
	switch {
	case !c.offers(algorithm):
		return ""
	case strings.EqualFold(algorithm, sip.AlgorithmAKAv1MD5):
		return sip.HA1(algorithm, c.PrivateIdentity, c.Realm, aka.DigestPassword(c.XRES))
	case strings.EqualFold(algorithm, sip.AlgorithmAKAv2SHA256):
		return sip.HA1(algorithm, c.PrivateIdentity, c.Realm, aka.AKAv2DigestPassword(c.XRES, c.IK, c.CK))
	}
	return c.HA1
}
```

SIP Digest 認証なら MAA の H(A1) をそのまま返し、IMS-AKA なら、UE が選んだアルゴリズムに合わせて XRES（と IK、CK）からパスワードを作り、H(A1) を計算します。提示していないアルゴリズムの認証応答は、`check` が `digestHA1` を呼ぶ前に、2 つ目の条件（`offers`）で `wrong` になります。`digestHA1` も、401 で提示していないアルゴリズムには空を返します。IMS-AKA の 401 と、P-CSCF とのセキュリティアソシエーションは [VoLTE の登録と通話](volte.md) で説明します。

## REGISTER が 2 回にならない場合

この章で説明したのは正常な初回登録です。次の場合は REGISTER の回数が変わります。

- **nonce が古い場合**: パスワードは正しいのに nonce が古ければ、S-CSCF は `stale=true` を付けた新しい 401 でチャレンジし直します。REGISTER は 3 回以上になります。
- **認証応答が期限に遅れた場合**: reg-await-auth が切れると認証は失敗です（TS 24.229 5.4.1.2.3）。S-CSCF は Server-Assignment-Type が AUTHENTICATION_TIMEOUT の SAR を HSS に送ります。SAR の送り方とチャレンジを削除する時点は、期限の処理と遅れた REGISTER のどちらが先に動くかで異なります。
  - 期限の処理が先の場合: S-CSCF は SAR を送り、HSS が応答してからチャレンジを削除します。応答が無ければチャレンジを残し、しばらくあとで同じ SAR を送り直します。
  - 遅れた REGISTER が先の場合: S-CSCF は先にチャレンジを削除してから SAR を 1 回だけ送り、HSS が応答しなくても送り直しません。この REGISTER は、認証待ちの記録が無い REGISTER として扱います。認証応答を含む REGISTER なので、S-CSCF は新しい nonce と `stale=true` を付けた 401 でチャレンジし直します（5.4.1.2.2A の手順 1）。新しいチャレンジの MAR で、HSS には認証中の印がまた付きます。
- **登録の解除**: P-CSCF が IP の対応付けを持っていれば、解除の REGISTER には `ip-assoc-yes` が付き、S-CSCF はチャレンジせずに処理します。1 回で完了します。
- **再登録**: S-CSCF は登録を受け付けたときにチャレンジを削除しています。そのため SIP Digest 認証の再登録も新しい 401 でチャレンジされ、REGISTER はまた 2 回になります。前の nonce で認証応答を送ってきた REGISTER への 401 には `stale=true` が付きます（TS 24.229 5.4.1.2.2A）。

## 試験で確かめていること

- `internal/scscf/scscf_test.go` の `TestRegistrationWithSIPDigest` は、最初の REGISTER が 401 を受け、認証応答を含む REGISTER が 200 OK を受けることを確かめます。
- `internal/icscf/icscf_test.go` の `TestFirstRegistrationChoosesAnSCSCFByCapability` は、Server-Name の無い UAA を受けた I-CSCF が能力で S-CSCF を選ぶことを確かめます。
- `internal/scscf/scscf_test.go` の `TestWrongPasswordIsForbidden` と `TestAnswerOnAnotherCallIDIsForbidden` は、誤ったパスワードで 403 と AUTHENTICATION_FAILURE の SAR になること、別の Call-ID の認証応答が 403 になることを確かめます。
- `internal/scscf/challenge_deadline_test.go` の `TestRegistrationRejectsExpiredChallengeBeforeSweep` は、reg-await-auth を過ぎた認証応答が新しい nonce と `stale=true` の 401 になり、HSS に AUTHENTICATION_TIMEOUT の SAR が届くことを確かめます。
- `internal/ue/ue_test.go` の `TestRegisterRefreshAndDeregisterThroughTheWholeIMS` は、P-CSCF から HSS までのすべてのノードを 1 つのプロセスの中で動かし、登録、再登録、解除が完了することを確かめます。

実際のキャプチャで同じ往復を見る手順は、手順書の [登録を実行する](../../guide/ja/registration.md#登録を実行する) と [キャプチャを開く](../../guide/ja/registration.md#キャプチャを開く) にあります。スライドでは [登録のデッキ](../../../slides/decks/ja/04-registration.md) の「全体の流れ」から「SAR と 200 OK」までのシーンが、この章と同じ順に 1 区間ずつ進みます。

次の章では、この 200 OK が運ぶ 2 つの経路、Path と Service-Route を説明します。[Path と Service-Route の使い分け](registration-routes.md)
