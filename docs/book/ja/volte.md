# VoLTE の登録と通話

VoLTE の端末も、ソフトフォンと同じく REGISTER を 2 回送って登録し、INVITE で相手を呼びます。それでもキャプチャには、ソフトフォンでは見えないメッセージが加わります。登録の前の attach、401 の中の RAND と AUTN、保護ポートへ移る 2 回目の REGISTER、Rx の AAR と AAA、プリコンディションの UPDATE、網から届く BYE です。この章が答える問いは、携帯のアクセス網が加わると、どのノードのどの判断が、どの条件で変わるのか、です。

答えは 3 つに分かれます。

- **接続**: 端末は登録の前にアクセス網に attach し、P-CSCF のアドレスを ATTACH ACCEPT の PCO で受け取ります。端末は一覧の先頭のアドレスを最初の REGISTER の送り先にします。
- **認証と保護**: S-CSCF は REGISTER の `integrity-protected` を見て IMS-AKA を選び、1 回だけ使う認証ベクトルでチャレンジします。端末は AUTN で網を認証してから認証応答を返し、P-CSCF とセキュリティアソシエーションを取り決めます。MAC や SQN が合わないとき、保護の申し出が食い違うときは、別の応答になります。
- **品質**: P-CSCF は SDP のアンサーを見て、Rx で PCRF に音声のリソースを求めます。網は端末ごとに音声のベアラを作り、着信側は両方のリソースがそろうまで鳴りません。網がベアラを取り上げると、端末が切らなくても P-CSCF が通話を終えます。

この章は 3 つの順に、条件ごとに判断する関数、変わる状態、結果（応答、送る要求、保存する値）を、仕様の条項と試験で追います。最後に [条件と結果のまとめ](#条件と結果のまとめ) の表と、[標準が決めていることと、この実装が選んだこと](#標準が決めていることとこの実装が選んだこと) の表を置きます。

attach と P-CSCF の発見が登録の前に要る理由は入門の [網への接続と IMS への登録](connect-then-register.md) で、デフォルトベアラと専用ベアラは [端末から着信先までの経路](network-layers.md) で、IMS-AKA で網と端末が互いを認証する流れと各ノードが保持する状態は [初回登録](first-registration.md) で説明しました。SIP Digest の登録の形は [REGISTER が 2 回送られる理由](registration-two-registers.md) で、通話の INVITE、PRACK、ACK は [通話のトランザクション、ダイアログ、メディアの交渉](call-signaling.md) で説明しています。この章はそれらとの違いだけを扱います。

## この章で扱う構成

例は、`deploy/compose` の構成にプロファイル `volte` の 2 台の端末を追加した場合です。

| ノード | アドレス | この章での役割 |
| --- | --- | --- |
| volte10 | 172.28.0.120 | 発信側の端末。番号は `tel:+12025550110`。USIM に K と OPc（事業者の値 OP を K で変換した値）がある |
| volte12 | 172.28.0.121 | 着信側の端末。番号は `tel:+12025550112` |
| ue2 | 172.28.0.101 | attach しないソフトフォン。番号は `tel:+12025550102`。PCMU だけをオファーし、SIP Digest で登録する。EPC スタブを通らない端末との比べ合いに使う |
| EPC スタブと PCRF | 172.28.0.80 | アクセス網の代わり。端末には HTTP で、P-CSCF には Rx で応答する |
| P-CSCF | 172.28.0.40 | 5060 番と、IMS-AKA を使う端末のための保護サーバーポート 5064 番で待つ。Rx のクライアント |
| I-CSCF、S-CSCF、HSS | 172.28.0.20、30、10 | 登録の章と同じ。HSS が認証ベクトルを作る |
| MMTel AS、メディアの中継ノード | 172.28.0.75、50 | すべての通話が MMTel AS を通り、音声は中継ノードを通る |

K と OPc は MILENAGE の試験データの値です（TS 35.208 4.3.1、4.3.3）。EPC スタブは本物の EPC ではありません。メッセージの名前と項目は TS 24.301 の EMM と ESM のとおりですが、無線も NAS の符号化もなく、端末とは HTTP の上の JSON でやり取りします。PCRF と PDN GW は 1 つのノードの中で状態を共有し、あいだに Gx はありません。

この章が引く仕様の版は、手順書と同じく TS 24.229 V20.1.0、TS 29.214 V20.0.0、TS 24.301 V20.1.0、TS 33.203 V20.0.0、TS 33.102 V19.1.0、RFC 3310、RFC 3329、RFC 3312、RFC 4867、GSMA IR.92 v24.0 です。

## 端末は P-CSCF のアドレスをどこで知るのか

ソフトフォンは、P-CSCF のアドレスを設定で与えられます。VoLTE の端末は、それをアクセス網から受け取ります。TS 23.228 が挙げる発見の方法は [網への接続と IMS への登録](connect-then-register.md#電源を入れてから発信できるまで) に、スタブが返すメッセージの型は同じ章の [この実装における 3 と 4](connect-then-register.md#この実装における-3-と-4) にあります。ここでは、端末が送り先を決める条件を追います。

### attach で P-CSCF のアドレスを受け取る

![volte10 が EPC スタブのシステム情報を読み、イベントストリームを開き、ATTACH REQUEST を送り、ATTACH ACCEPT でデフォルトベアラ、PDN のアドレス、PCO の P-CSCF のアドレスを受け取る](figures/09-volte.attach.accept.svg)

端末は最初にセルの情報を読み、網が自分から送るものを受けるイベントストリームを開きます。開くのを attach より先にするのは、attach した直後に網が送るものを取りこぼさないためです。そのあと ATTACH REQUEST で IMS の APN（`ims`）への PDN 接続を求め、プロトコル設定オプション（PCO）で P-CSCF のアドレスを求めます。

ATTACH ACCEPT には 3 つのものが入っています。EPS ベアラ 5 はデフォルトベアラで、QCI は、IMS の信号に使う種類の 5 です（IR.92 4.4.1）。PDN のアドレスは加入者の静的なアドレスです。PCO の識別子 `000CH` のコンテナが、P-CSCF のアドレス 172.28.0.40 を運びます（TS 24.008 10.5.6.3）。PCO で P-CSCF を伝えるのは TS 24.229 L.2.2.1 の方法 II で、IR.92 4.5 が求める方法です。

端末がこのアドレスをどう使うかは、UE シミュレータのこの数行で決まります。

[cmd/ue/main.go](../../../cmd/ue/main.go)

```go
		// TS 24.229 L.2.2.1: the first P-CSCF of the PCO is the most
		// preferred. The PCO gives an address only, so the port is the
		// one of -pcscf, 5060 by default.
		//
		// SIMPLIFIED: TS 24.229 L.2.2.1. The PCO may give a list of
		// P-CSCF addresses, and the UE takes the first one and drops the
		// rest. Where TS 24.229 5.1.1.2.1 and 5.1.2A.1.6 have the UE
		// register through another P-CSCF of the list, it registers
		// through the same one again (ue.RegistrationBackoff). The EPC
		// stub of each deployment of this project gives one address.
		target = netip.AddrPortFrom(attached.PCSCFs[0], target.Port())
```

入力は ATTACH ACCEPT から取り出した P-CSCF のアドレスの一覧です。一覧の先頭がいちばん優先されるので（TS 24.229 L.2.2.1）、端末はそのアドレスを使います。PCO にはポートが無いので、送り先のポートは標準の 5060 番のままです。標準は、登録に失敗したときに一覧のほかの P-CSCF を使う場合を定めていますが、この実装は先頭だけを使い、残りを捨てます。どの構成でも、EPC スタブが渡すアドレスは 1 つだからです。

### PDN のアドレスが P-CSCF に届くアドレスと違うとき

続いて端末は、PDN のアドレスが、自分が P-CSCF に届くアドレスと同じかを確かめ、違えば起動を止めます（同じファイルの `the PDN address ... is not the address` の誤り）。スタブにはトンネルが無く、端末のパケットはコンテナのアドレスのまま P-CSCF に届くので、2 つが食い違うと PCRF が端末を見つけられなくなるためです。この確認は標準の手順ではなく、トンネルの無いこの構成の前提を守るためのものです。

## 端末と網はどう確かめ合い、何で信号を保護するのか

網と端末が IMS-AKA で互いを認証する順序、401 の時点と 2 回目の REGISTER の時点で比べる値、401 のあとに S-CSCF が保持するチャレンジは [初回登録](first-registration.md#網と端末の相互認証) で説明しました。ここでは、その流れを分ける条件を、判断する関数で追います。

### IMS-AKA の最初の REGISTER と 401

最初の REGISTER は、SIP Digest のときと同じく「誰か」を伝えるだけです。違いは 3 つあります。REGISTER に `Security-Client` と、`Require` と `Proxy-Require` の `sec-agree` が付くこと、P-CSCF がその申し出を保持して `integrity-protected="no"` を付けること、そして S-CSCF がその印を見て認証の方式を IMS-AKA に決めることです。

S-CSCF のコードでは、この分岐が次の数行です。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// 5.4.1.1 items 1 and 2.
	if integrity == sip.IntegrityProtectedNo || integrity == sip.IntegrityProtectedYes {
		s.registerAKA(st, privateID, publicID, current.ServerName, *creds, integrity == sip.IntegrityProtectedYes, min(expires, s.cfg.MaxExpires), ch, pending, log)
		return
	}
```

`integrity` は、P-CSCF が Authorization に書いた `integrity-protected` の値です。`no` なら IMS-AKA の最初の登録、`yes` なら保護された経路を通った REGISTER です（TS 24.229 5.4.1.1）。どちらでもなければ、この先の SIP Digest の処理に進みます。SIP Digest の登録では、S-CSCF は方式を `Unknown` にして HSS に選ばせていました。IMS-AKA では、`registerAKA` の先の `challengeAKA` が MAR で方式 `Digest-AKAv1-MD5` の項目を 1 つ求めます（TS 29.229 6.3.9）。この方式名は Digest AKA のどちらの版も指します。HSS が作るベクトルはどちらの版でも同じで、版で変わるのは、そのベクトルから Digest のパスワードを作る手順だけです。

![S-CSCF が MAR を送り、HSS が認証ベクトルを計算して、MAA で RAND と AUTN、XRES、CK、IK を返す](figures/09-volte.challenge.maa.svg)

図の MAA には RAND、AUTN、XRES、CK、IK が並びます。この 1 回の認証に使う値がここでそろい、加入者の秘密鍵 K 自体は HSS から送り出されません。SQN は、1 つずつ増やす部分（SEQ）と、USIM が受け入れた SEQ を覚えておく配列の位置を選ぶ部分（IND）をつないだものです（TS 33.102 C.1.1.1、C.1.2）。HSS は SQN_HE の SEQ を 1 つ進め、IND も次の位置に移し（C.1.1.2、C.3.4）、新しい RAND を選び、加入者の K と OPc から MILENAGE で残りの値を計算します（TS 33.102 6.3.2、TS 35.206）。

[internal/aka/aka.go](../../../internal/aka/aka.go)

```go
func NewAuthenticationVector(secret Secret, rand RAND, sqn SQN, amf AMF) AuthenticationVector {
	m := secret.milenage()
	mac := m.F1(rand, sqn.octets(), amf)
	res := m.F2(rand)
	return AuthenticationVector{
		RAND: rand,
		XRES: res[:],
		CK:   m.F3(rand),
		IK:   m.F4(rand),
		AUTN: newAUTN(conceal(sqn, m.F5(rand)), amf, mac),
	}
}
```

f1 から f5 が MILENAGE の関数です。f1 が網を認証するための MAC、f2 が端末の認証応答の期待値 XRES、f3 と f4 がアソシエーションの鍵 CK と IK、f5 が SQN を隠す鍵 AK を作ります。AUTN は SQN ⊕ AK（6 オクテット）、AMF（2 オクテットの認証管理フィールド。5GC の AMF とは別のもの）、MAC（8 オクテット）を並べたものです。同じ K と OPc を持つ USIM は、RAND と AUTN を受け取れば、同じ計算をやり直せます。

S-CSCF は RAND と AUTN を並べて base64 にし、401 の nonce にします（RFC 3310 3.2）。CK と IK は、`ik` と `ck` のパラメータに入れて P-CSCF に渡します（TS 24.229 5.4.1.2.1A）。チャレンジと一緒に保存するのは RAND、XRES、IK、CK です。RAND は再同期のときに HSS へ戻すため、残りの 3 つは認証応答を確かめるためです。401 には、示す algorithm ごとに WWW-Authenticate を 1 つ入れます。

[internal/scscf/aka.go](../../../internal/scscf/aka.go)

```go
	s.respond(st, 401, func(r *sip.Message) {
		for _, algorithm := range ch.Algorithms {
			challenge := sip.Challenge{Realm: ch.Realm, Nonce: ch.Nonce, Stale: stale, Algorithm: algorithm, QOP: []string{"auth"}}
			// 5.4.1.2.1A item 1 c: IK and CK for the P-CSCF (7.2A.1).
			challenge.SetKeys(hex.EncodeToString(av.IK[:]), hex.EncodeToString(av.CK[:]))
			r.Add("WWW-Authenticate", challenge.String())
		}
	})
```

`ch.Algorithms` は、同じ関数が `akaAlgorithms` で決めた一覧で、優先する順に並びます。Authorization に algorithm を書かない REGISTER には、先に `AKAv2-SHA-256`、次に後方互換のために残されている `AKAv1-MD5` の 2 つを示します（TS 33.203 6.1.1）。どちらかの algorithm を書いてきた REGISTER には、その 1 つだけを返します（TS 24.229 5.4.1.2.1A）。この構成の VoLTE の端末は最初の REGISTER に algorithm を書かないので、401 には WWW-Authenticate が 2 つ入ります。どちらも 1 つの認証ベクトルを指すので、nonce も `ik` と `ck` も同じです。

`ch.Nonce` は、同じ関数が `aka.Nonce(av.RAND, av.AUTN)` で作った値です。nonce を base64 で戻すと、MAA の SIP-Authenticate と同じ 32 オクテットになります。最初の 16 オクテットが RAND、残りが AUTN で、AUTN の 7 と 8 オクテット目が AMF です。この構成の加入者では AMF は `0000` です。

### P-CSCF が鍵を外して保護を申し出る

401 は I-CSCF を通って P-CSCF に戻ります。P-CSCF はそれを端末にそのまま渡しません。

![P-CSCF が 401 から ik と ck を外し、保護サーバーポート 5064 番を書いた Security-Server を追加する](figures/09-volte.challenge.strip.svg)

[internal/pcscf/secagree.go](../../../internal/pcscf/secagree.go)

```go
func (p *PCSCF) challenged(st *sip.ServerTransaction, final *sip.Message, a *secAgreement, log *slog.Logger) (*sip.Message, error) {
	var ik aka.IK
	var ck aka.CK
	found := false
	challenges := final.GetAll("WWW-Authenticate")
	final.Remove("WWW-Authenticate")
	for _, v := range challenges {
		if ch, err := sip.ParseChallenge(v); err == nil {
			if hexIK, hexCK, ok := ch.Keys(); ok {
				found = found || (decodeKey(ik[:], hexIK) && decodeKey(ck[:], hexCK))
				ch.RemoveKeys()
				v = ch.String()
			}
		}
		final.Add("WWW-Authenticate", v)
	}
	if !found {
		log.Warn("401 without ik and ck")
		return sip.NewResponse(st.Request, 500, sip.NewTag()), nil
	}
```

P-CSCF は 401 の WWW-Authenticate を 1 つずつ読み、`ik` と `ck` があれば取り出して、その 2 つを外した値に書き直します。鍵が端末まで運ばれることはありません。端末は同じ鍵を自分の K と RAND から計算できるので、送る必要がないためです。TS 24.229 5.2.2.2 の 2 は、`ck` と `ik` を外したときにだけ、P-CSCF が 401 を端末に送るよう定めています。そのため、鍵の無い 401 は端末に届きません。代わりに何を返すかは、この条項には書かれていません。この実装は、端末とアソシエーションを作れないので、500 を返します。

次は、記録の UE 1（volte10）に届いた 401 の WWW-Authenticate の 2 行です。UE が送受信するメッセージと試験が照らし合わせている記録から引き、ここで読まない行を `…` で省きました。nonce は実行のたびに変わり、ここにあるのは記録を採ったときの値です。

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 401 Unauthorized
…
WWW-Authenticate: Digest realm="scscf.ims.mnc001.mcc001.3gppnetwork.org", nonce="3EZGSdlMsNc+wB3ysIt6lJZWOsJoOQAAmLRjc4E/Vac=", algorithm=AKAv2-SHA-256, qop="auth"
WWW-Authenticate: Digest realm="scscf.ims.mnc001.mcc001.3gppnetwork.org", nonce="3EZGSdlMsNc+wB3ysIt6lJZWOsJoOQAAmLRjc4E/Vac=", algorithm=AKAv1-MD5, qop="auth"
```

2 行で違うのは `algorithm` だけで、`realm` と `nonce` は同じです。IMS-AKA の realm は S-CSCF の名前です（TS 24.229 5.4.1.2.1A）。先頭の行が、S-CSCF が優先する `AKAv2-SHA-256` です。端末がどちらを選ぶかは [端末が網を認証して認証応答を返す](#端末が網を認証して認証応答を返す) で説明します。どちらの行にも `ik` と `ck` はありません。端末に届くのは、P-CSCF が鍵を外したあとの 401 だからです。

この nonce を base64 で戻すと 32 オクテットになり、前の節で説明した並びのとおりに分かれます（RFC 3310 3.2）。

| 部分 | オクテット | 値（16 進数） |
| --- | --- | --- |
| RAND | 1〜16 | `dc464649d94cb0d73ec01df2b08b7a94` |
| AUTN の SQN ⊕ AK | 17〜22 | `96563ac26839` |
| AUTN の AMF | 23〜24 | `0000` |
| AUTN の MAC | 25〜32 | `98b46373813f55a7` |

試験の volte10 は、Compose の構成と同じ K と OPc（TS 35.208 4.3.1 のテストセット 1 の値）を持ちます。この鍵で RAND から f1 と f5 を計算し直すと、MAC は表の値と一致します。SQN ⊕ AK から戻した SQN は、SEQ が 1、IND が 1 です。HSS が、0 から始まる SQN_HE の SEQ と IND を 1 つずつ進めた値で、この加入者の最初の認証ベクトルであることを示します。

`challenged` の続きで、P-CSCF は自分の SPI（セキュリティアソシエーションを見分ける番号）と保護ポートを決め、`Security-Server` に書いて 401 に追加します。保護サーバーポートは 5064 番です。同時に、IK と CK を持つ一時的なアソシエーションを SA の表に置き、期限を認証応答を待つ時間に合わせます（TS 33.203 7.2）。端末に届く 401 は、行きの REGISTER と同じく 5060 番どうしの組です。

### 端末が網を認証して認証応答を返す

IMS-AKA では、端末は 401 を受けた時点で、応答する前に網を確かめます。この実装の SIP Digest の UE も 200 OK の `rspauth` で網を確かめますが、それは登録が成り立ったあとです。IMS-AKA では網の確認がチャレンジの中の AUTN で先に済み、その結果が認証応答の RES と、P-CSCF との保護の鍵 CK と IK になります。

![volte10 が 401 を受け取り、AUTN の MAC と自分の計算を比べ、SQN が新しいかを確かめて、RES、CK、IK を計算する](figures/09-volte.answer.verify.svg)

USIM の確認は、次の関数です（TS 33.102 6.3.3）。

[internal/aka/usim.go](../../../internal/aka/usim.go)

```go
func (u *USIM) Authenticate(rand RAND, autn AUTN) (Response, error) {
	m := u.secret.milenage()
	concealed, amf, mac := autn.parts()
	sqn := reveal(concealed, m.F5(rand))
	xmac := m.F1(rand, sqn.octets(), amf)
	if subtle.ConstantTimeCompare(mac[:], xmac[:]) != 1 {
		return Response{}, ErrMACFailure
	}
	if !u.fresh(sqn) {
		return Response{}, SynchronisationFailure{AUTS: newAUTS(m, rand, u.SQNMS())}
	}
	u.seqMS[sqn.IND()] = sqn.SEQ()
	res := m.F2(rand)
	return Response{RES: res[:], CK: m.F3(rand), IK: m.F4(rand)}, nil
}
```

入力は nonce から取り出した RAND と AUTN です。関数は、AK で隠された SQN を戻し、自分の K で MAC を計算し直して、AUTN の MAC と比べます。一致すれば、網が同じ K を知っていると分かります。一致しなければ `ErrMACFailure` で、端末は認証応答を作りません。次に SQN が新しいかを確かめ（TS 33.102 C.2）、古ければ `SynchronisationFailure` を返します。この失敗には AUTS が付き、端末はそれを次の REGISTER に入れます。2 つの失敗のあとに S-CSCF が何をするかは、[次の節](#チャレンジや保護の申し出を受け入れられないとき) で追います。両方の確認を通ったときだけ、USIM は自分の SQN を進め、RES、CK、IK を返します。

端末は、自分が対応する algorithm のうち 401 で最初に並んでいるもの、ここでは `AKAv2-SHA-256` を選び、Authorization に書きます（TS 24.229 5.1.1.5.1）。この版のパスワードは、RES、IK、CK を鍵にした HMAC から作ります（RFC 4169 2.1）。RFC 4169 2.1 は、この HMAC のハッシュを Digest の計算と同じものにすると決め、例に `AKAv2-MD5` を挙げています。`AKAv2-SHA-256` という名前と、S-CSCF がそれを最も優先して示すことは TS 33.203 6.1.1 が決めています。algorithm の値は AKA の版のあとに Digest のハッシュを書いたもので（RFC 3310 3.1）、SHA-256 の Digest は RFC 7616 3.3 が決めています。そのため、この版では HMAC も Digest も SHA-256 です。response は、端末が RES だけでなくセッションの鍵も持っていることを示します。`AKAv1-MD5` なら、パスワードは RES そのもので、Digest は MD5 です（RFC 3310 3.3）。標準では、端末は保護する要求を、自分の保護クライアントポートから P-CSCF の保護サーバーポートへ送ります（TS 33.203 7.1）。ESP をかけない既定の構成では、端末は保護クライアントポートを使わず、2 回目の REGISTER を、自分の保護サーバーポート 5062 番から、P-CSCF の保護サーバーポート 5064 番に送ります。これはこの実装の簡略化で、理由は [既定では ESP をかけない](#既定では-esp-をかけない) にあります。端末は Security-Client をもう一度入れ、受け取った Security-Server を `Security-Verify` にコピーします。途中の誰かが強い方式の申し出を消していないかを、P-CSCF が確かめられるようにするためです（RFC 3329）。

P-CSCF は、REGISTER が保護ポートに届いたこと、アソシエーションのプライベートユーザ識別子が同じこと、Security-Verify と Security-Client が自分の保持したものと同じことを確かめ、`integrity-protected="yes"` を付けて転送します（TS 24.229 5.2.2.2）。どれかが違えば 403 か 494 で断ります。

S-CSCF は、端末が書いた algorithm が 401 で示したものかを確かめてから、その algorithm の H(A1) を、保存していたチャレンジから作ります。H(A1) を選ぶ関数 `digestHA1`（`internal/scscf/store.go`）は、[REGISTER が 2 回送られる理由](registration-two-registers.md#sip-digest-と-ims-aka-の違い) の章で読みました。SIP Digest と比べて AKA で変わるのは、パスワードの作り方です。

パスワードの作り方は端末と同じで、RES の代わりに XRES を使います。`AKAv1-MD5` なら XRES だけを、`AKAv2-SHA-256` なら XRES、IK、CK を使います。401 で示していない algorithm の response は、`check`（`internal/scscf/scscf.go`）が H(A1) を作る前に誤りとします。`registerAKA` は、ほかの誤った認証応答と同じく、チャレンジを消し、AUTHENTICATION_FAILURE の SAR を送って、403 で断ります（TS 24.229 5.4.1.2.3A）。S-CSCF は、作った H(A1) で Digest を計算して端末の response と比べ、一致すれば SAR で HSS に登録を知らせます（TS 24.229 5.4.1.2.2）。

![200 OK が P-CSCF の 5064 番から端末の 5062 番へ戻り、アソシエーションが確立する](figures/09-volte.answer.ok.svg)

200 OK はアソシエーションを通って戻り、P-CSCF はそこで一時的なアソシエーションを確立したものに変えます。その寿命は、登録の寿命に 30 秒を足したものです（TS 24.229 5.2.2.2）。寿命は登録に合わせます。これ以降、端末はすべての要求を 5064 番に送り、5060 番に送る REGISTER は最初の 1 通だけになります。再登録と登録の解除は、このアソシエーションの上で、新しいチャレンジなしに行います（TS 24.229 5.1.1.4.2、5.1.1.6.2）。保護された経路で届いた再登録を認証し直すかどうかを、TS 24.229 5.4.1.2.2 の手順 1 は S-CSCF に任せています。この実装の S-CSCF（`reregister`）は、チャレンジし直しません。

### チャレンジや保護の申し出を受け入れられないとき

登録が 200 OK まで進むのは、USIM、P-CSCF、S-CSCF の確認がすべて通ったときだけです。通らない条件ごとに、結果が分かれます。

USIM が `ErrMACFailure` を返すと、端末は response も auts も無い REGISTER を、新しい Security-Client とともに送ります。`SynchronisationFailure` なら、auts を入れた REGISTER を送ります（TS 24.229 5.1.1.5.3、RFC 3310 3.4）。どちらも一時的なアソシエーションを使わない、保護されていない REGISTER で、Authorization にはチャレンジの nonce が入っています（`internal/ue/aka.go`）。S-CSCF は、保護されていない REGISTER を次のように分けます。

[internal/scscf/aka.go](../../../internal/scscf/aka.go)

```go
	if !protected {
		// 5.4.1.2.1, last paragraph: an unprotected REGISTER that names the
		// nonce of the pending challenge tells that the UE found the
		// challenge invalid. Any other one starts an initial registration,
		// even while a challenge is pending (5.4.1.2.3). The response of an
		// unprotected REGISTER does not count (5.4.1.2.1).
		if !pending || c.Nonce != ch.Nonce {
			s.challengeAKA(st, privateID, publicID, serverName, c.Algorithm, nil, false, log)
			return
		}
		if err := s.store.DeleteChallenge(ctx, privateID); err != nil {
			s.storeFailed(st, err, log)
			return
		}
		if auts, ok := c.AUTS(); ok {
			s.resynchronise(st, ch, c.Algorithm, auts, log)
			return
		}
		// TS 33.203 6.1.2.2: without auts, the UE could not authenticate
		// the network, from the MAC of the AUTN (TS 24.229 5.1.1.5.3).
		s.authenticationFailed(st, privateID, publicID, ch, "the UE found the challenge invalid", log)
		return
	}
```

`protected` は、P-CSCF が書いた `integrity-protected` が `yes` かどうかです。`pending` は、この利用者に IMS-AKA のチャレンジを保存しているかどうかです。保護されていない REGISTER が保存中のチャレンジの nonce を名指ししていなければ、新しい初回登録として新しいチャレンジを返します（TS 24.229 5.4.1.2.3）。名指ししていれば、端末がチャレンジを受け入れなかったという知らせです（5.4.1.2.1）。S-CSCF は保存していたチャレンジを消し、auts があれば `resynchronise` が、保存していた RAND と AUTS を MAR で HSS に渡します。HSS が SQN_HE を合わせ直したベクトルで、S-CSCF はチャレンジし直します（5.4.1.2.3A、TS 33.203 6.1.3）。auts が無ければ、端末は AUTN の MAC で網を認証できなかったことになります（TS 33.203 6.1.2.2）。`authenticationFailed` が AUTHENTICATION_FAILURE の SAR を HSS に送り、403 を返します。

保護されて届いた REGISTER では、同じ関数の続きが認証応答を確かめます。response か Call-ID が違えば 403 です（5.4.1.2.3A）。response は正しくても、nonce が保存中のチャレンジのものでないか、nonce count が期待値の `00000001` でなければ、`check` は `stale` を返します。S-CSCF は SIP Digest の手順（5.4.1.2.3B）にならって、新しい nonce と `stale=true` を入れた 401 でチャレンジし直します。IMS-AKA の手順（5.4.1.2.3A）は、この場合を決めていません。

P-CSCF は、REGISTER を S-CSCF へ転送する前に、`receiveSecAgree` で保護の申し出を確かめます。

| 条件 | P-CSCF の応答 | 根拠 |
| --- | --- | --- |
| Security-Client が無いか、使える仕組みが無い | 494 | TS 24.229 5.2.2.2 の 2 a、3 a、3 b |
| 端末と共通のアルゴリズムが無い | 494 | TS 33.203 7.3.2.1 |
| 保護ポートに届いたが、その端末のアソシエーションが無い | 403 | TS 33.203 7.1 のポートの項目 1 は、保護ポートでは保護されていないメッセージを受け取らないと決めている。403 で断るのはこの実装の選択 |
| ESP をかける構成で、アソシエーションにある端末の保護ポート（port-c または port-s）でないポートから届いた | 403 | TS 33.203 7.1 の規則 1、4 |
| アソシエーションのプライベートユーザ識別子が REGISTER と違う | 403 | TS 24.229 5.2.2.2 の 3 c |
| 一時的なアソシエーションの上で、Security-Verify か Security-Client が保持したものと違う | 494 | TS 24.229 5.2.2.2 の 3 a、TS 33.203 Annex H |

494 には、P-CSCF が対応する仕組みの一覧を Security-Server に入れます（RFC 3329 2.3.1）。どの場合も、REGISTER は S-CSCF に届きません。

### ISIM の無い端末の識別子

volte10 のカードには USIM があり、ISIM がありません。USIM には IMSI と鍵があっても、IMS の識別子はありません。そこで端末は IMSI から識別子を作ります（TS 24.229 5.1.1.1A、TS 23.003 13.2、13.3、13.4B）。

| 識別子 | 値 | 現れる場所 |
| --- | --- | --- |
| プライベートユーザ識別子 | `001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | Authorization の `username` と、Cx の User-Name |
| 一時的なパブリックユーザ識別子 | `sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | REGISTER の From と To、Cx の Public-Identity |
| 既定のパブリックユーザ識別子 | `sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org` | 200 OK の最初の P-Associated-URI と、そのあとの From と P-Asserted-Identity |

一時的なパブリックユーザ識別子には IMSI が入っているので、この網の HSS はそれを規制しています。S-CSCF は 200 OK の P-Associated-URI に、規制されていない識別子だけを、既定の識別子を先頭にして並べます（TS 24.229 5.4.1.2.2F）。端末はその先頭を既定の識別子として保持し、通話とショートメッセージの From に使います。そのため、REGISTER のほかの要求に IMSI は現れません。

### 既定では ESP をかけない

標準では、401 のあとのメッセージを IPsec の ESP で保護します。鍵は IK と CK から導きます（TS 33.203 7.1）。この構成は既定では、アソシエーションを取り決めて保存し、保護ポートも使いますが、ESP はかけません。キャプチャで登録した VoLTE の端末の SIP も読めるようにするためです。保護しない IMS-AKA は標準に無い、この実装の簡略化です。そのため、既定の構成では保護クライアントポート（`port-c`）を取り決めるだけで使わず、P-CSCF は保護サーバーポートに届いたことで保護されたものとみなします。

`deploy/esp` の構成では、UE と P-CSCF のあいだに ESP をかけます。完全性は取り決めたアルゴリズムで保護し、暗号化は null（`ealg=null`）にします。ESP の完全性の保護は TS 33.203 6.3 がどの場合にも求め、秘匿は P-CSCF の方針が求めるときだけかけるものなので（6.2）、これは実際の網にもありうる形です。暗号化が null なので、この構成でもキャプチャの SIP は読めます。読み方と、カーネルに入るアソシエーションの見え方は、手順書の [ESP をかけた sec-agree](../../guide/ja/volte.md#esp-をかけた-sec-agree) にあります。

その上に `deploy/esp/encryption.yaml` を重ねると、P-CSCF の方針が秘匿を求めるようになり、ESP は AES-CBC で暗号化もします。P-CSCF は `ealg=aes-cbc` を `ealg=null` より先に示し、aes-cbc も示した端末には AES-CBC を選びます（TS 33.203 7.2）。端末の設定は変わりません。ESP をかける端末は、自分が対応する暗号化アルゴリズムをはじめから示しているためです。キャプチャでは、端末と P-CSCF のあいだで読めるものが、最初の REGISTER とその 401 だけになります。鍵はキャプチャに入っていないので、P-CSCF がファイルに書き出す鍵を Wireshark に渡して復号します。手順は手順書の [秘匿までかけた ESP](../../guide/ja/volte.md#秘匿までかけた-esp) にあります。

## 網は音声の品質をどう確保し、失うとどうなるのか

ベアラはパケットコアが品質を制御する単位で、音声用の専用ベアラの設定を求めるのは IMS の側です。この分担は [端末から着信先までの経路](network-layers.md#ベアラは品質を区別する単位) で説明しました。ここでは、P-CSCF がいつ PCRF に求め、網がいつベアラを作り、着信側がいつ鳴り、網がいつ通話を終えるかを、条件ごとに追います。

### 信号の経路を見張る Rx のセッション

P-CSCF は、ポリシーと課金の制御のアプリケーション機能（AF）です。アクセス網が何を運ぶかは PCRF が決めます（TS 29.214 4 章）。登録が成功すると、P-CSCF は Rx で PCRF に AAR を送り、端末が信号のベアラを失ったら知らせるよう頼みます（TS 29.214 A.4）。Media-Component-Description は 1 つで、番号は 0、`Flow-Usage` は AF_SIGNALLING です。PCRF は `Framed-IP-Address` で端末の IP-CAN セッションを見つけて結び付けます。

![attach していないソフトフォン ue2 の登録のあとの AAR に、PCRF が IP-CAN_SESSION_NOT_AVAILABLE を返す](figures/09-volte.signalling-path.notfound.svg)

attach していないソフトフォンでも、P-CSCF は同じ AAR を送ります。PCRF にはそのアドレスの PDN 接続が無いので、5065（IP-CAN_SESSION_NOT_AVAILABLE）で応答します。P-CSCF はこの応答を失敗として扱わず、その端末をポリシー制御なしで扱います。登録は成功し、その端末の通話には AAR を送りません。ソフトフォンの登録のキャプチャに、いつもこの AAR と 5065 の組が出るのはこのためです。

### 通話のメディアの AAR

通話では、両側の P-CSCF が SDP のアンサーを見て AAR を送ります（TS 29.214 A.1）。着信側の P-CSCF は volte12 からの 183 で、発信側の P-CSCF は volte10 へ向かう同じ 183 で、アンサーを手にします。1 回の通話で、信号の経路とは別に、メディアの Rx のセッションが側ごとに 1 つずつできます。

[internal/pcscf/setup.go](../../../internal/pcscf/setup.go)

```go
func (s *setup) authorize(answer []byte) error {
	if s.p.policy == nil || bytes.Equal(answer, s.authorized) {
		return nil
	}
	// The P-CSCF subscribes to the signalling path after its 200 to the
	// REGISTER (watchSignallingPath), so the INVITE of a UE that calls at
	// once, and even the answer of a call to a UE that has just
	// registered, can come before the PCRF has answered. The answer comes
	// back through the callee, so the registration is read as it is now,
	// not as it was when the INVITE came.
	a, ok, err := s.p.store.Association(context.Background(), s.ue.Source)
	if err != nil {
		return storeError(err)
	}
	if !ok || (a.SignallingSession == "" && !a.signallingPathPending(time.Now())) {
		return nil
	}
	session, err := s.p.policy.AuthorizeMedia(context.Background(), policy.MediaRequest{
		Session:       s.session,
		UE:            s.ue.Source.Addr.Addr(),
		SDP:           policy.OfferAnswer{Offer: s.offered, Answer: answer, UEOffered: !s.toUE()},
		ApplicationID: s.communicationService(),
		Subscribe:     mediaEvents,
	})
	if errors.Is(err, policy.ErrIPCANSessionNotAvailable) && a.SignallingSession == "" {
		s.log.Info("the PCRF knows no IP-CAN session for the UE, the call goes on without policy control")
		return nil
	}
	if err != nil {
		s.log.Warn("the network has no resources for the media", "error", err.Error())
		return fmt.Errorf("%w: %w", errResources, err)
	}
	s.log.Info("media authorised", "policy_session", string(session))
	s.session, s.authorized = session, answer
	return nil
}
```

入力の `answer` は、端末から見た SDP のアンサーです。最初の条件で、すでに許可を受けたアンサーなら何もしません。同じアンサーは、信頼性の無い 183 のあとの 2xx や、2xx の再送にも入っているためです。次に、登録が信号の経路について何を知っているかを読みます。Rx のセッションがあれば、`AuthorizeMedia` が AAR を送ります。オファーとアンサーの両方と、端末のアドレスと、知らせてほしい事象（ベアラの喪失、解放、割り当ての失敗）を渡します。PCRF が断れば、`authorize` は `errResources` を返し、P-CSCF は通話をここで終わらせます。INVITE には 500 を返し（発信側では、メディアのベアラか QoS を失ったことを示す Reason を付けます。TS 24.229 5.2.7.2、7.2A.18.12.2）、先へは CANCEL を送ります。セッションが無く、その応答を待ってもいなければ、この実装はポリシー制御を省きます。`authorize` は 2 つ目の条件で戻ります。

その間にあるのが、信号の経路の AAR への応答をまだ待っている登録です。P-CSCF は REGISTER への 200 とこの AAR を送りましたが、AAA はまだ来ていません。P-CSCF は、その応答がいつまで来うるか（`SignallingPathPendingUntil`）を登録に記録します。P-CSCF がこの AAR の応答を待つのをやめる時刻です。真偽の印ではなく時刻なので、AAR を送った P-CSCF が AAA の前に止まったときのように応答が書かれないままでも、応答を待つ状態はひとりでに終わります。登録したばかりの端末には、この間にも通話が届き、端末は 183 でアンサーを返せます。P-CSCF には、その端末が EPC を通ったかどうかがまだ分からないので、メディアの AAR をそれでも送ります。PCRF は端末の IP-CAN セッションに結び付けるか、attach していない端末なら 5065（IP-CAN_SESSION_NOT_AVAILABLE）で応答します。5065 のときは、通話をポリシー制御なしで続けます。ここで AAR を送らなければ、着信側には音声のベアラができず、リソースがいつまでもそろわないので、呼び出しも始まりません。

セッションが無く、応答も待っていない登録は、端末が EPC を通っていないことの証拠にはなりません。登録のセッションが空になる経路は、いくつかあります。PCRF が 5065 を返したときは、PCRF がその端末の IP-CAN セッションを知らないことが分かります。ホストのソフトフォンのように EPC を通らない端末は、これに当たります。一方、PCRF が別のエラーで応答したとき、`SignallingPathPendingUntil` までに応答が来なかったとき、P-CSCF が結果を登録に書けなかったとき、端末が信号のベアラを失ってセッションが終わったときも、セッションは空になります（`internal/pcscf/policy.go` の `watchSignallingPath` と、`internal/pcscf/release.go` の `signallingPathLost`）。`authorize` はこれらを区別せず、どれでもポリシー制御を省きます。PCRF の障害や応答の遅れでも、通話はポリシー制御なしで進むということです。障害のときにどう振る舞うべきかは、この判断とは別の設計の問題です。

AAR の中身は SDP から作ります（TS 29.213 6.2）。着信側の AAR では、`Flow-Description` が `permit in 17 from 172.28.0.121 to 172.28.0.50 40004` で、メディアのもう一方の端はもう一方の端末ではなく中継ノードです。`Max-Requested-Bandwidth-UL` と `-DL` は b=AS から決めた 80000 と 41000（単位は bit/s）、`Flow-Status` は sendrecv から `ENABLED` です。保留すると、発信側の `Flow-Status` は `ENABLED-UPLINK`、着信側は `ENABLED-DOWNLINK` になります。`AF-Application-Identifier` を送るのは着信側の P-CSCF だけで、これは簡略化です。発信側は Feature-Caps から取るはずですが、それを書くノードがありません。

### AAA とベアラの順

PCRF は音声を QCI 1 で許可し、EPC スタブが専用ベアラを作ります。ここで順番が決まっています。

![着信側で AAR に AAA が返ってからスタブが着信側の端末の音声のベアラを作り、続いて発信側で AAR に AAA が返ってから発信側の端末のベアラを作る。P-CSCF は発信側の AAA を受けてから 183 を発信側に渡し、ベアラができるのは待たない](figures/09-volte.media.forward.svg)

[internal/epc/pcrf.go](../../../internal/epc/pcrf.go)

```go
	// TS 29.214 4.4.1: the AAA goes before, or in parallel with, the
	// provisioning of the PCC rules, which here is the bearer for the UE.
	e.node.AfterAnswer(request, func() { e.carryOut(context.Background(), fx) })
	return answer(diameter.Base(diameter.DiameterSuccess))
```

PCRF は AAA を先に返し、ベアラを作る処理 `carryOut` は応答を送ったあとに走らせます。TS 29.214 4.4.1 が、AAA は PCC ルールを当てる前か、それと並行して返すものとしているためです。P-CSCF の側では、`authorize` が AAA を待ってから戻り、そのあとで 183 を先へ送ります。P-CSCF が待つのは AAA だけで、ベアラができるのは待ちません。そのため、発信側の端末には、ベアラを作る知らせと 183 のどちらが先に届くこともあります。

ベアラはイベントストリームで端末に届きます。EPS ベアラ 6 が音声のベアラで、`linked_eps_bearer_identity` はデフォルトベアラの 5 です。トラフィックフローテンプレート（TFT）には、端末と中継ノードのあいだの RTP と RTCP の上りと下りで 4 つのパケットフィルタがあります。端末はこのベアラを受け取ると、自分の区間のリソースを確保したとみなします（TS 24.229 L.2.2.5.1B、IR.92 2.4.3.1）。

attach していない ue2 にかけた場合は、ue2 の側には、信号の経路に対する Rx のセッションが無いので、`authorize` の 2 つ目の条件で戻ります。通話の AAR は volte10 の側にだけあります。ue2 は PCMU しか知らないので、アンサーは `RTP/AVP 0 101` になり、VoLTE の端末は PCMU で話します。

### リソースがそろうまで鳴らさない

音声の経路ができる前に着信側が鳴ると、出ても何も聞こえません。プリコンディション（RFC 3312）は、両側が SDP で自分のリソースの状態を示し、着信側が必須のものがそろってから呼び出しを始める仕組みです。IR.92 2.4.1 はこの仕組みと、状態の更新に UPDATE を使うことを求めています。

| SDP | 送った側 | `curr` local | `curr` remote | `des` の強さ（local、remote） | `conf` |
| --- | --- | --- | --- | --- | --- |
| INVITE | volte10 | none | none | mandatory、optional | |
| 183 | volte12 | none | none | mandatory、mandatory | remote |
| UPDATE | volte10 | sendrecv | none | mandatory、mandatory | |
| UPDATE への 200 | volte12 | sendrecv | sendrecv | mandatory、mandatory | |

値は、その SDP を送った側から見たものです。端末は自分の区間だけを確保する segmented status type を使います（TS 24.229 6.1.2）。

表の値を、UE が送受信するメッセージと試験が照らし合わせている記録で追います。記録の UE 1 が volte10、UE 2 が volte12 です。ここで読まない行は `…` で省きました。まず、volte10 が送った INVITE です。

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
INVITE tel:+12025550112 SIP/2.0
…
Supported: 100rel, timer, 199, precondition, replaces
…
a=curr:qos local none
a=curr:qos remote none
a=des:qos mandatory local sendrecv
a=des:qos optional remote sendrecv
```

volte10 は、自分の区間（local）をまだ確保していないので `none` と書き、その区間を `mandatory` にします。volte12 の区間（remote）は `optional` です。volte12 は、このオファーへのアンサーを 183 に入れて返します。

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 183 Session Progress
…
Require: precondition
Content-Type: application/sdp
Require: 100rel
RSeq: 154347424
…
a=curr:qos local none
a=curr:qos remote none
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
a=conf:qos remote sendrecv
```

SDP の `local` と `remote` は、その SDP を書いた側から見た区間です（RFC 3312 4）。オファーとアンサーでは、同じ区間が逆の名前になります（RFC 3312 5.2）。そのため、volte12 の 183 の `remote` は volte10 の区間です。volte12 はその区間の強さを `optional` から `mandatory` に上げます。アンサーは強さを上げてよく、下げてはなりません（RFC 3312 5.2）。最後の `a=conf:qos remote sendrecv` は、volte10 の区間のリソースが送りと受けの両方でそろったら知らせるよう求める行です（RFC 3312 7）。着信側の端末は、発信側が自分の区間をそろっていないと示したオファーに答えるとき、この確認を求めます（TS 24.229 6.1.3）。volte10 の INVITE が `a=curr:qos local none` だったので、volte12 は `conf` を付けます。

volte10 は音声のベアラを受け取ると、自分の区間がそろったと判断します。183 の PRACK に 200 が返ってから、volte10 は UPDATE を送ります。

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
UPDATE sip:6935c182-21cf-85c6-ac40-ce069ac5613a@172.28.0.121:5062 SIP/2.0
…
CSeq: 3 UPDATE
…
Require: precondition
…
a=curr:qos local sendrecv
a=curr:qos remote none
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
```

volte12 が 183 で `remote` と書いた区間は、volte10 から見ると `local` です。そのため、volte12 が求めた知らせは、UPDATE の `a=curr:qos local sendrecv` の行になります。求められた状態に達した側は、新しいオファーで今の状態を伝えなければなりません（RFC 3312 7）。INVITE のオファーへのアンサーは信頼性のある 183 で届いているので、volte10 は、INVITE のトランザクションが終わる前でも、新しいオファーを UPDATE で送れます（RFC 3311 5.1）。`a=curr:qos remote none` は、volte12 が 183 で示した自分の区間の状態を、そのまま書いたものです。

![volte10 が専用ベアラを受け取って自分の区間の local を sendrecv にし、curr:qos local sendrecv の UPDATE を P-CSCF を通して volte12 へ送る](figures/09-volte.precondition.update.svg)

volte12 は、UPDATE への 200 OK にアンサーを入れて返します。

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 200 OK
…
CSeq: 3 UPDATE
…
Require: precondition
…
a=curr:qos local sendrecv
a=curr:qos remote sendrecv
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
```

このアンサーでも `local` と `remote` は入れ替わり、volte12 の `remote` は、UPDATE で `sendrecv` と知らされた volte10 の区間です。`local` は volte12 自身の区間で、記録の 200 では、こちらも `sendrecv` になっています。`a=des` の 2 つの行はどちらも `mandatory` なので、volte12 から見て必須の行がすべてそろい、volte12 は呼び出しを始められます（RFC 3312 6）。

`precondition` のオプションタグは、メッセージによって載るヘッダが違います。volte10 の INVITE は Supported だけに入れ、volte12 の 183、volte10 の UPDATE、volte12 の UPDATE への 200 は、`Require: precondition` を持ちます。RFC 3312 11 は、`mandatory` の強さを含むオファーを送る側に、Require に入れるよう求めています。volte10 の INVITE には `a=des:qos mandatory local sendrecv` があるので、RFC 3312 だけに従えば Require に入れることになります。一方、TS 24.229 5.1.3.1 は、IMS の端末が最初の INVITE でプリコンディションを Supported で示し、Require には入れないと決めています。着信側の端末は、INVITE の Supported か Require に `precondition` があってプリコンディションを使うとき、その INVITE への SDP の入った応答と、同じダイアログで受けた SDP の入った要求への応答に、`Require: precondition` を入れます（TS 24.229 5.1.4.1）。183 と UPDATE への 200 が、これに当たります。発信側の端末は、SDP の入った応答に `Require: precondition` があれば、同じダイアログで送る SDP の入った要求に入れます（TS 24.229 5.1.3.1）。UPDATE が、これに当たります。

ソフトフォンどうしの通話でも、UE はプリコンディションを使います。ただし、着信側の 183 には `conf` の行が無く、発信側は UPDATE を送りません。ソフトフォンの INVITE は、オファーの時点で `a=curr:qos local sendrecv` を持っていて、待つものが無いためです。次は、ソフトフォンの記録で UE 2 が送った 183 です。

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 183 Session Progress
…
a=curr:qos local sendrecv
a=curr:qos remote sendrecv
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
```

発信側が自分の区間をそろっていると示したので、着信側は確認を求めず、183 を送る時点で必須の行がすべてそろっています。着信側は 183 の PRACK を受けるとすぐ 180 を返します。

![UPDATE への 200 で両方の区間がそろい、着信側が必須のプリコンディションがすべて満たされたと判断して 180 を返す](figures/09-volte.precondition.alert.svg)

着信側が鳴らしてよいかは、プリコンディションの表のこの関数が決めます（RFC 3312 6 章）。

[internal/precondition/table.go](../../../internal/precondition/table.go)

```go
func (t *Table) Met() bool {
	for _, r := range t.rows {
		if r.Strength == Mandatory && !r.Current {
			return false
		}
	}
	return true
}
```

表の行は、区間（local と remote）と向き（send と recv）の組です。強さが mandatory で、まだリソースが無い（`Current` が false の）行が 1 つでもあれば、false です。着信側の端末はこれが true になるまで 180 を返さず、利用者を呼び出しません。そのため着信側から見ると、180 はいつも UPDATE への 200 のあとです。発信側では、180 が UPDATE への 200 より先に届くことがあります。P-CSCF が新しいアンサーの AAR のあいだ、その 200 を止めておくためです。

200 (INVITE) には SDP がありません。アンサーは信頼性のある 183 で届いているためです。

### AMR-WB で話す

VoLTE の端末のオファーは、AMR-WB を先に、次に AMR を、それぞれ RFC 4867 の 2 つのペイロード形式で並べます。次は、volte10 が INVITE に入れたオファーです。前の節と同じ記録から引きました。`m=` のポートは、実行するたびに変わります。

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
INVITE tel:+12025550112 SIP/2.0
…
m=audio 46524 RTP/AVP 96 97 98 99 0 100 101
b=AS:80
…
a=rtpmap:96 AMR-WB/16000/1
a=fmtp:96 mode-change-capability=2; max-red=0
a=rtpmap:97 AMR-WB/16000/1
a=fmtp:97 mode-change-capability=2; max-red=0; octet-align=1
a=rtpmap:98 AMR/8000/1
a=fmtp:98 mode-change-capability=2; max-red=0
a=rtpmap:99 AMR/8000/1
a=fmtp:99 mode-change-capability=2; max-red=0; octet-align=1
a=rtpmap:0 PCMU/8000
a=rtpmap:100 telephone-event/16000
a=fmtp:100 0-15
a=rtpmap:101 telephone-event/8000
a=fmtp:101 0-15
```

`m=` の番号は、優先する順に並びます（RFC 3264 5.1）。番号ごとに、`a=rtpmap` が符号化の名前とクロックレートを、`a=fmtp` がその形式のパラメータを示します（RFC 8866 6.6、6.15）。96 と 97 はどちらも AMR-WB で、違いは `octet-align=1` の有無だけです。`octet-align` の無い 96 は bandwidth-efficient で、97 は octet-aligned です（RFC 4867 8.2）。AMR の 98 と 99 も同じ組です。bandwidth-efficient を octet-aligned より先に置くのは、IR.92 3.2.5 が発信側にそれを優先させるためです。mode-set は付けないので、すべてのモードを使えます（IR.92 2.4.3.2）。PCMU（0）を残しているのは、PCMU しか知らないソフトフォンとも話せるようにするためです。telephone-event は、音声のコーデックのクロックレートごとに 1 つあります。16000 Hz の 100 と、8000 Hz の 101 です（TS 24.229 6.1.1）。

PCMU を残すので、b=AS は PCMU に合わせた 80 になります。TS 29.213 6.2 の Table 6.2.1 は、端末から網へ送る SDP の b=AS を下りの帯域に、網から端末へ送る SDP の b=AS を上りの帯域にします。この 80 は、発信側の AAR では下りの帯域に、着信側の AAR では上りの帯域になります。

volte12 は、183 に次のアンサーを入れて返します。

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 183 Session Progress
…
m=audio 36010 RTP/AVP 96 100
b=AS:41
…
a=rtpmap:96 AMR-WB/16000/1
a=fmtp:96 mode-change-capability=2; max-red=0
a=rtpmap:100 telephone-event/16000
a=fmtp:100 0-15
```

7 つの番号のうち、アンサーに残るのは 96 と 100 の 2 つです。

![volte10 のオファーの 7 つの番号のうち、volte12 のアンサーには、bandwidth-efficient の AMR-WB の 96 と、16000 Hz の telephone-event の 100 が同じ番号で残る](illustrations/volte-codec-answer.svg)

- 96: volte12 は、オファーの順に見て最初に使える音声のコーデックを選び、オファーと同じ番号で返します（RFC 3264 6.1）。着信側の端末は、メディアの行ごとに音声のコーデックを 1 つだけ選びます（TS 24.229 6.1.3）。
- 96 の `a=fmtp`: `octet-align` はオファーから変えずに返すので、アンサーの 96 も bandwidth-efficient です（RFC 4867 8.3.1）。b=AS も、AMR-WB に合わせた 41 になります。
- 100: TS 24.229 6.1.3 は、選んだコーデックに帯域内の DTMF のコーデックを加えることを認めています。この端末は、選んだ AMR-WB と同じ 16000 Hz の 100 を残します。8000 Hz の 101 は、8000 Hz の AMR と PCMU と一緒に外れます。

この UE は AMR を符号化も復号もしません。RFC 4867 5 章の格納形式で用意したフレームを、1 パケットに 20 ms のフレーム 1 つずつ送ります。そのため、受ける側が送る側に求める符号化のモード（CMR）に従えません。これも簡略化の 1 つです。RTCP は RTP の 1 つ上のポートで送り（RFC 3550 11、IR.92 3.2.4）、DTMF は telephone-event で送ります（RFC 4733）。

### 網がベアラを落とすと P-CSCF が通話を終える

ソフトフォンの通話は、端末の BYE でだけ終わりました。VoLTE では、網がリソースを失ったときに網の側から通話を終えます（TS 24.229 5.2.8.1.2、IR.92 2.4.2.3）。

![網が音声のベアラを落とし、PCRF が ASR で Rx のセッションを終え、P-CSCF が保存したダイアログから BYE を作って相手側と volte10 に送る](figures/09-volte.release.ue.svg)

スタブは、無線の切断と同じように、網が始める EPS ベアラコンテキストの非活性化を行います（TS 24.301 6.4.4.2）。音声のベアラがこのセッションのメディアをすべて運んでいたので、PCRF は失ったフローを RAR で知らせるのではなく、ASR で Rx のセッションごと終えます（TS 29.214 4.4.6.1、4.4.6.2）。`Abort-Cause` は BEARER_RELEASED です。P-CSCF は ASA を返し、STR でセッションを終え、自分で通話を解放します。端末の volte10 は、自分では BYE を送りません。

P-CSCF は、ダイアログが確定していれば、次の関数で 2 つの BYE を送ります。

[internal/pcscf/release.go](../../../internal/pcscf/release.go)

```go
func (p *PCSCF) sendBYEs(d Dialog, log *slog.Logger) {
	toRemote := p.sendBYE(releaseBYE(d, d.remote(), d.ue()), "the other party", log)
	toUE := p.sendBYE(releaseBYE(d, d.ue(), d.remote()), "the served UE", log)
	go func() {
		logAnswer(toRemote, "the other party", log)
		logAnswer(toUE, "the served UE", log)
		p.endDialog(d.Key, d, log)
	}()
}
```

BYE の材料は、P-CSCF が `Store` に保存したダイアログの Contact、タグ、CSeq、経路です。1 つ目は、サービスを受ける端末の名前で相手の側へ送ります。標準が求めるのはこの BYE です。2 つ目は、相手の名前でサービスを受ける端末へ送ります。これはこの実装が追加したもので、コードに `SIMPLIFIED:` の注記があります。音声のベアラだけを失った端末は信号の経路を持ったままなので、BYE が来なければ、網が終えた通話に残り続けるためです。どちらの BYE にも `Reason: SIP;cause=503;text="Service Unavailable"` が付きます。2 つの BYE に応答が来ると、P-CSCF はダイアログを消します。2xx への ACK がまだ P-CSCF を通っていなければ、BYE は ACK が通るまで、長くても 64×T1 のあいだ待ちます（RFC 3261 13.3.1.4、15）。着信者の名前で送る BYE が 2xx を追い越すと、まだダイアログの無い発信者が 481 を返して通話に残るためです。

通話に応答する前に音声のベアラを失ったときは、P-CSCF は INVITE をあきらめ、INVITE に 500 を返し、着信側への INVITE を CANCEL で取り消します。TS 24.229 5.2.8.1.1 は、メディアのリソースが無くなったときには、P-CSCF がどちらの側にいても、この 2 つを求めています。側によって分けるのは、信号のベアラを失ったときだけです。そのときは、発信者の P-CSCF が CANCEL を送り、着信者の P-CSCF が 500 を返します。この実装の P-CSCF は端末ごとのダイアログの索引を持たないので、信号のベアラを失った端末の通話を自分では探しません。PCRF が各通話の Rx のセッションも終えるので（TS 29.214 4.4.6.1）、その知らせで通話ごとに解放します。これも `SIMPLIFIED:` の注記がある簡略化です。普通の BYE で終わる通話では、両側の P-CSCF が STR で Rx のセッションを終え、`Termination-Cause` は DIAMETER_LOGOUT です（TS 29.214 4.4.4）。

標準は、リソースを失ったあと、そのメディアを取り除く SIP のメッセージを、事業者が決めた時間だけ待ってから解放するよう P-CSCF に求めています（TS 24.229 5.2.8.1.1、5.2.8.1.2 の 1）。この実装の通話は音声の流れが 1 つだけなので、P-CSCF はすぐに解放します。これも `SIMPLIFIED:` の注記がある簡略化です。

## 条件と結果のまとめ

| 条件 | 判断する関数 | 状態の変化 | 結果 | 根拠 |
| --- | --- | --- | --- | --- |
| ATTACH ACCEPT の PCO に P-CSCF のアドレスが並ぶ | UE シミュレータ（`cmd/ue/main.go`） | 先頭のアドレスを送り先にし、残りを捨てる | 最初の REGISTER を、そのアドレスの 5060 番へ送る | TS 24.229 L.2.2.1 |
| PDN のアドレスが、P-CSCF に届くアドレスと違う | 同上 | — | 起動を止める | この構成の前提 |
| REGISTER の `integrity-protected` が `no` か `yes` | S-CSCF の `register` | — | `registerAKA` に進む。初回なら MAR で `Digest-AKAv1-MD5` のベクトルを 1 つ求める | TS 24.229 5.4.1.1、TS 29.229 6.3.9 |
| Authorization に algorithm が無い | `akaAlgorithms` | RAND、XRES、IK、CK をチャレンジとして保存する | 401 に `AKAv2-SHA-256`、`AKAv1-MD5` の順に WWW-Authenticate を 2 つ入れる | TS 33.203 6.1.1 |
| Authorization に algorithm がある | 同上 | 同上 | その 1 つだけを返す | TS 24.229 5.4.1.2.1A |
| 401 に `ik` と `ck` がある | P-CSCF の `challenged` | 一時的なアソシエーションを SA の表に置く | 鍵を外し、Security-Server を追加して端末へ送る | TS 24.229 5.2.2.2、TS 33.203 7.2 |
| 401 に `ik` と `ck` が無い | 同上 | — | 端末に 500 を返す | この実装の選択 |
| AUTN の MAC が合わない | `USIM.Authenticate` | USIM の SQN は進まない | 端末は response も auts も無い REGISTER を送り、S-CSCF は AUTHENTICATION_FAILURE の SAR と 403 | TS 33.102 6.3.3、TS 24.229 5.1.1.5.3、TS 33.203 6.1.2.2 |
| SQN が古い | `USIM.Authenticate` と `resynchronise` | S-CSCF はチャレンジを消し、HSS が SQN_HE を合わせ直す | auts 付きの REGISTER。S-CSCF は RAND と AUTS を MAR で渡し、チャレンジし直す | TS 33.102 C.2、TS 24.229 5.4.1.2.3A、TS 33.203 6.1.3 |
| 保護の申し出が食い違う | P-CSCF の `receiveSecAgree` | — | 403 か 494。REGISTER は S-CSCF に届かない | TS 24.229 5.2.2.2、TS 33.203 7.1、7.3.2.1 |
| response か Call-ID が違う | `registerAKA` | チャレンジを消す | AUTHENTICATION_FAILURE の SAR と 403 | TS 24.229 5.4.1.2.3A |
| 401 で示していない algorithm の response | `check` と `registerAKA` | チャレンジを消す | AUTHENTICATION_FAILURE の SAR と 403 | TS 24.229 5.4.1.2.3A |
| response が期待値と一致する | `registerAKA` と `accept` | 登録を保存し、P-CSCF はアソシエーションを確立する（寿命は登録 + 30 秒） | SAR のあと 200 OK | TS 24.229 5.4.1.2.2、5.2.2.2 |
| 確立したアソシエーションの上の再登録 | `reregister` | 登録の期限を延ばす | チャレンジせずに 200 OK | TS 24.229 5.4.1.2.2 の手順 1 |
| 登録が成功した | P-CSCF の `watchSignallingPath` | 応答を待つ期限（`SignallingPathPendingUntil`）を記録する | AF_SIGNALLING の AAR | TS 29.214 A.4 |
| その AAR に PCRF が 5065 を返す | 同上 | 登録の Rx のセッションは空 | 登録は成功し、ポリシー制御なしで扱う | この実装の選択 |
| アンサーが届き、登録に Rx のセッションがあるか、応答を待っている | `setup.authorize` | 許可したアンサーとセッションを保持する | メディアの AAR。AAA のあとで 183 を先へ送る | TS 29.214 A.1、TS 29.213 6.2 |
| 応答を待っている登録の AAR に 5065 | 同上 | — | 通話をポリシー制御なしで続ける | この実装の選択 |
| 登録に Rx のセッションが無く、応答も待っていない | 同上 | — | AAR を送らない | この実装の選択 |
| PCRF がメディアの AAR を断る | 同上（`errResources`） | — | INVITE に 500、先へ CANCEL | TS 24.229 5.2.7.2、7.2A.18.12.2 |
| PCRF がメディアを許可する | PCRF（`internal/epc/pcrf.go`） | AAA のあとで `carryOut` がベアラを作る | AAA、そのあと QCI 1 の EPS ベアラ 6 | TS 29.214 4.4.1 |
| mandatory の行でリソースがまだ無い | `Table.Met` | — | 180 を返さない | RFC 3312 6 |
| mandatory の行がすべてそろう | 同上 | — | 180 を返して呼び出す | RFC 3312 6 |
| ダイアログの確定後に音声のベアラを失う | P-CSCF の `PolicyEvent` と `sendBYEs` | 2 つの BYE に応答が来たらダイアログを消す | ASA と STR、`Reason: SIP;cause=503` の BYE を両側へ | TS 29.214 4.4.6.1、4.4.6.2、TS 24.229 5.2.8.1.2 |
| 応答の前に音声のベアラを失う | P-CSCF の `PolicyEvent` | — | INVITE に 500、着信側へ CANCEL | TS 24.229 5.2.8.1.1 |
| 端末が信号のベアラを失う | P-CSCF の `signallingPathLost` | 登録の Rx のセッションを空にし、登録し直すまで端末あての要求を断る印を付ける | 端末あての要求に 500。通話ごとの扱いは、PCRF が各通話の Rx のセッションを終える知らせに任せる | TS 29.214 4.4.6.1、TS 24.229 5.2.6.4.3 の 1、この実装の簡略化 |
| 端末が BYE で通話を終える | P-CSCF | Rx のセッションを終える | DIAMETER_LOGOUT の STR | TS 29.214 4.4.4 |

## 標準が決めていることと、この実装が選んだこと

| 項目 | 標準 | この実装 |
| --- | --- | --- |
| P-CSCF の発見 | TS 24.229 L.2.2.1 は方法を挙げ、IR.92 4.5 は PCO で伝える方法 II を求める。一覧の先頭が優先される | PCO で受け取り、先頭だけを使う。登録に失敗しても同じ P-CSCF で登録し直す（簡略化） |
| 401 の algorithm | TS 33.203 6.1.1 は `AKAv2-SHA-256` を先に置く。algorithm を書いた REGISTER にはその 1 つ（TS 24.229 5.4.1.2.1A） | algorithm が無ければ 2 つ、あればその 1 つ |
| 鍵の無い 401 | TS 24.229 5.2.2.2 の 2 は、鍵を外したときだけ端末に送るとし、代わりの応答は決めていない | 500 |
| 保護された再登録 | TS 24.229 5.4.1.2.2 の手順 1 は、認証し直すかを S-CSCF に任せる | チャレンジし直さない |
| SIP の保護 | TS 33.203 7.1 は ESP で保護する。完全性はどの場合も（6.3）、秘匿は P-CSCF の方針が求めるとき（6.2） | 既定ではかけない（簡略化）。`deploy/esp` では暗号化を null に、`encryption.yaml` を重ねると AES-CBC |
| PCRF が端末の IP-CAN セッションを知らない（5065） | — | 登録も通話も、ポリシー制御なしで続ける |
| 信号の経路の AAR への応答を待つ登録への着信 | — | メディアの AAR を送る。PCRF の答えで扱いを決める |
| AAA とベアラの順 | TS 29.214 4.4.1 は、AAA を PCC ルールを当てる前か並行して返すとする | AAA を先に返し、そのあとでベアラを作る |
| 信号のベアラを失ったとき | TS 24.229 5.2.8.1.1、5.2.8.1.2 の 2 は、その端末のすべてのセッションを取り消すか解放する。応答の前なら、発信者の P-CSCF が CANCEL、着信者の P-CSCF が 500 | 端末ごとのダイアログの索引を持たず、PCRF が各通話の Rx のセッションを終える知らせに任せる（簡略化） |
| リソースを失ったときの解放 | TS 24.229 5.2.8.1.1、5.2.8.1.2 は、事業者が決めた時間だけ SIP のメッセージを待つ。BYE は相手の側へ | すぐに解放する。サービスを受ける端末にも BYE を送る（簡略化） |
| コーデックの並び | IR.92 3.2.5 は発信側に bandwidth-efficient を優先させる。mode-set を付けない（2.4.3.2） | そのとおり。ソフトフォンと話せるように最後に PCMU を残す |

## 簡略化していること

この章に関わる主な簡略化です。どれも、コードに `SIMPLIFIED:` のコメントがあります。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| EPC スタブ | NAS の符号化、S1-AP、無線、GTP-U、Gx、attach の認証が無い。ベアラは記録だけで、QoS を強制しない | 読むのは手順で、符号化ではないため。PCRF と PDN GW は 1 つのノードの中にいる |
| PCRF | 許可するのは音声だけで、QCI 1。PCRF が複数あるときに 1 台の UE の Diameter を同じ PCRF へ送る DRA を使わない | この網の通話は音声のストリームが 1 本だけ |
| P-CSCF と UE | 既定では ESP をかけない（`deploy/esp` の構成ではかける） | キャプチャを読めるようにするため |
| UE | PCO で受け取った P-CSCF の一覧の先頭だけを使う | どの構成でもスタブが渡すアドレスは 1 つ |
| P-CSCF | ベアラを失うとすぐに解放し、サービスを受ける端末にも BYE を送る | 通話ごとに音声の流れは 1 つ。BYE が無いと端末が通話に残る |
| UE と AMR | CMR と mode-set に従わない | UE は符号化できない |

## 試験で確かめていること

この章の説明は、次のコードと試験に照らして確かめたものです。どの試験も、このリポジトリの Go の試験として通ることを確かめています。判断する関数は、上のまとめの表の列に挙げたもので、中心になるのは `USIM.Authenticate`、`registerAKA`、`challenged`、`setup.authorize`、`Table.Met`、`sendBYEs` です。

- `internal/ue/volte_epc_test.go` の `TestVoLTECallOverTheEPCStub`。両方の端末が EPC スタブに attach し、P-CSCF が 183 のアンサーで両側のメディアの許可を PCRF に求め、スタブが端末ごとに音声のベアラを作り、発信側が UPDATE でリソースの確保を伝え、着信側が呼び出すことを確かめています。発信側の信号が INVITE、183、PRACK、UPDATE、180、200、ACK、BYE の順になることも確かめます。
- `internal/ue/volte_epc_test.go` の `TestNetworkEndsTheCallWhenItTakesTheBearer`。スタブが発信側の音声のベアラを解放すると、PCRF が P-CSCF に知らせ、P-CSCF が両側に BYE を送って通話を終えることを確かめています。
- `internal/ue/volte_epc_test.go` の `TestCallReachesAUEWhoseSubscriptionIsUnanswered`。着信側で、信号の経路の AAR への応答が P-CSCF に届く前に通話が届いても、P-CSCF が着信側のメディアの許可を求め、スタブが音声のベアラを作り、着信側が両方のリソースがそろってから呼び出して、通話が応答されることを確かめています。
- `internal/ue/aka_ims_test.go` の `TestIMSAKAThroughTheWholeIMS`。すべてのノードを通して、USIM が HSS より先に進んだ端末が 1 回の再同期のあとで登録し、保護サーバーポートを通して通話とショートメッセージを送ることを確かめています。
- `internal/scscf/aka_test.go` の `TestRegistrationWithIMSAKA`、`TestIMSAKAResynchronisation`、`TestIMSAKANetworkAuthenticationFailure`。S-CSCF が RAND と AUTN のチャレンジと P-CSCF 向けの IK と CK を出し、XRES で認証応答を確かめること、AUTS でチャレンジし直すこと、網を認証できなかった端末に 403 を返すことを確かめています。
- `internal/scscf/aka_test.go` の `TestIMSAKAOfferedAlgorithms` と `TestIMSAKAAcceptsTheAlgorithmTheUEChose`。algorithm を書かない REGISTER への 401 が `AKAv2-SHA-256`、`AKAv1-MD5` の順に、同じ nonce と `ik`、`ck` を持つチャレンジを 2 つ出すこと、algorithm を書いた REGISTER にはその 1 つだけを出すこと、端末が選んだどちらの版の認証応答も受け入れることを確かめています。
- `internal/ue/aka_ims_test.go` の `TestIMSAKAAnswersWithAKAv2`。最初の REGISTER に algorithm が無く、端末が `AKAv2-SHA-256` を選んで、SHA-256 の 64 桁の response を返すことを確かめています。
- `internal/pcscf/secagree_test.go` の `TestIMSAKASecurityAgreement`。Security-Client が P-CSCF にとどまり、401 から `ik` と `ck` が消えて Security-Server が追加され、保護されて届いた応答に `integrity-protected="yes"` が付くことを確かめています。
- `internal/aka/aka_test.go` の `TestUSIMAcceptsTheNetworksVector` と `TestResynchronisation`。USIM が網のベクトルを受け入れて同じ RES と鍵を出すこと、SQN が合わないときに AUTS で同期し直せることを確かめています。
- `internal/aka/digest_test.go` の `TestAKAv2DigestPasswordFromTestSet1`。AKAv2-SHA-256 のパスワードが、TS 35.208 の試験データにあるベクトルの RES、IK、CK から、RFC 4169 2.1 の作り方を SHA-256 に当てはめたとおりに作られることを確かめています。
- `internal/pcscf/esp_test.go` の `TestESPConfidentialityPolicy` と `TestESPKeysForWireshark`。秘匿を求める方針の P-CSCF が `ealg=aes-cbc` を `ealg=null` より先に示して AES-CBC を選ぶこと、設定したファイルに、アソシエーションごとの鍵を Wireshark が読む ESP SA の表の行として書くことを確かめています。
- `internal/pcscf/policy_test.go` の `TestUEWithoutIPCANSessionRegistersWithoutPolicyControl` と `TestTerminatingCallHasItsMediaAuthorised`。PCRF が知らない端末も登録でき、着信側の P-CSCF がアンサーで通話のメディアの許可を求めることを確かめています。
- `internal/pcscf/policy_test.go` の `TestCallToAUEWhoseSubscriptionIsPendingHasItsMediaAuthorised`。信号の経路の AAR への応答を待っている登録の端末が通話に応答すると、P-CSCF がメディアの許可を PCRF に求め、PCRF が IP-CAN セッションを見つけられなければ、通話がポリシー制御なしで続くことを確かめています。
- `internal/epc/epc_test.go` の `TestAttachGivesTheAddressAndTheP_CSCFs` と `TestTheMediaOfACallGetAVoiceBearer`。ATTACH ACCEPT が QCI 5 のデフォルトベアラ、静的なアドレス、P-CSCF のアドレスを渡すこと、通話の AAR で QCI 1 の音声のベアラができることを確かめています。
- `internal/precondition/precondition_test.go` の `TestVoLTEFlow`。上の表にある 4 つの SDP の、プリコンディションの行を確かめています。
- `internal/pcscf/release_test.go` の `TestReleasedBearerEndsTheCallWithBYEs`。PCRF がベアラの解放を知らせると、P-CSCF が保存したダイアログから `Reason: SIP;cause=503` の BYE を作ることを確かめています。

図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。

## 手順書とスライドで見る

実際のキャプチャで同じ流れを見たいときは、手順書の [動かしてみる](../../guide/ja/volte.md#動かしてみる) と [キャプチャを開く](../../guide/ja/volte.md#キャプチャを開く) に手順があります。認証ベクトルと response を手で計算し直す方法は [認証ベクトルを手で確かめる](../../guide/ja/volte.md#認証ベクトルを手で確かめる) に、網にベアラを落とさせる方法は [網がベアラを落とす](../../guide/ja/volte.md#網がベアラを落とす) にあります。スライドでは [VoLTE のデッキ](../../../slides/decks/ja/09-volte.md) の「attach と P-CSCF の発見」から「網がベアラを落とす」までのシーンが、この章と同じ順に 1 区間ずつ進みます。

この網が別の事業者の網とつながると何が加わるかは、[網間接続](interconnect.md) で見ます。
