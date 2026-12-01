# 最初の登録

前の章で、網につながったあと、端末が P-CSCF に REGISTER を送って IMS に登録することを見ました。最初の REGISTER への答えは、成功の 200 OK ではなく、401 Unauthorized です。失敗のように見えるこの応答は、網が端末に出す問いです。端末が答えを入れた 2 回目の REGISTER を送り、網がそれを確かめると、200 OK が返ります。この章では、その往復のあいだに、誰が誰を確かめ、どの装置が何を記録するのかを見ます。

## この章で扱う場合

扱うのは、VoLTE の端末が電源を入れて初めて IMS に登録し、1 回で成功する場合です。

- パケットコアへの接続と P-CSCF の発見は済んでいます（[つながることと登録すること](connect-then-register.md)）。
- 加入者の情報と、認証に使う長期の鍵は、端末の SIM の中の USIM（または IMS 用の ISIM）とホームの網の HSS に、あらかじめ用意されています。登録で加入者が新しく作られるわけではありません。
- 認証の方式は、携帯電話の IMS の標準の方式 IMS-AKA です。
- 端末と網の鍵の順番の数（あとで説明する SQN）はずれていません。

この場合、やり取りは REGISTER、401、REGISTER、200 OK の 4 つで、網の問いは 1 回です。鍵の順番の数がずれていれば、もう 1 往復の問い直しが入ります。期限の前の更新では、問いを省くこともあります。2 回の REGISTER は、すべての登録に当てはまる決まった数ではありません。

## 登録が作るもの

登録は、網の中に次の状態を作ります。

> この公開の識別子の利用者は、いまこの端末（Contact）にいて、当面この経路で届けられる。この状態は、決めた期限まで有効である。

登録のあとで着信があれば、網はこの状態を引いて合図を端末へ届けます。発信するときは、端末がこの登録で受け取った経路を使います。登録は、相手と通話を張る手続きでも、声のパケットを流し始める手続きでもありません。

## 4 つのメッセージの流れ

![上半分は登録のシーケンス図。UE の REGISTER が P-CSCF と I-CSCF を通って S-CSCF に届き、S-CSCF が HSS から認証ベクトルを受け取って 401 を返す。UE が AUTN で網を確かめ、答えを入れた REGISTER を送り、S-CSCF が答えを確かめて HSS に登録を知らせ、200 OK を返す。下半分は、UE、P-CSCF、S-CSCF、HSS のそれぞれが、登録の前、401 のあと、200 OK のあとに持っているものを並べた表](illustrations/registration-states.svg)

図の上半分の順に追います。登録の流れの全体は TS 23.228（V18.12.0）の 5.2.2.3 に、認証の部分は TS 33.203（V18.1.0）の 6.1.1 にあります。

1. **最初の REGISTER。** 端末は、登録したい公開の識別子、認証に使う秘密の識別子、自分の Contact、望む期限を入れて、P-CSCF に送ります。まだ問いを受けていないので、答えはありません。P-CSCF は、REGISTER のあて先のホームの網のドメインから、その網の入口の I-CSCF を探して転送します。そのとき、あとで自分を通して端末へ要求を届けてもらうための、自分の URI（Path）を加えます。
2. **担当の S-CSCF を決める。** I-CSCF は、この利用者を担当する S-CSCF を HSS に尋ねます。最初の登録では、まだ担当がいません。HSS は担当に必要な能力を返し、I-CSCF がそれを持つ S-CSCF を選んで REGISTER を送ります。
3. **問いの材料を受け取る。** S-CSCF は、HSS に認証ベクトルを求めます。HSS は、長期の鍵から、1 回だけ使う 5 つの値を作って返します。乱数 RAND、網が本物であることの証明 AUTN、期待する答え XRES、2 つの鍵 CK と IK です（TS 33.203 6.1.1）。長期の鍵そのものは、HSS の外に出ません。このとき HSS は、この利用者の担当がこの S-CSCF で、登録が途中であることを記録します。
4. **401 で問う。** S-CSCF は、RAND と AUTN を問い（nonce）に入れた 401 を返します。同じ 401 に CK と IK も入れますが、それは P-CSCF のためのものです。P-CSCF は鍵を取り出して手元に置き、鍵を除いた 401 を端末に送ります。
5. **端末が網を確かめる。** 端末の USIM は、AUTN の中の MAC を自分の長期の鍵で計算し直し、AUTN の中の順番の数（SQN）が範囲に入っているかを確かめます。どちらも合えば、この問いを出したのは同じ鍵を持つ本物の網です。USIM は、RAND と鍵から答え RES と鍵 CK、IK を計算します（TS 33.203 6.1.1）。端末は CK と IK から、P-CSCF とのあいだで SIP を保護する約束（セキュリティアソシエーション）を用意します。
6. **答えを入れた REGISTER。** 端末は、RES から作った応答（`response`）を入れた 2 回目の REGISTER を、用意した保護の上で送ります。2 回目も I-CSCF を通り、I-CSCF は HSS にもう一度尋ねます。今度は 3 で記録した担当があるので、HSS はその S-CSCF の名前を返し、REGISTER は同じ S-CSCF に届きます。
7. **網が端末を確かめる。** S-CSCF は、XRES から期待する応答を計算し、届いた応答と比べます。合えば、この端末は同じ鍵を持つ本物の加入者です。S-CSCF は HSS に登録を知らせ、利用者のプロファイル（組になる公開の識別子と、加えるサービスの条件）を受け取ります。そして、Contact、Path、期限を登録として保存します。
8. **200 OK。** S-CSCF は、登録した Contact と期限、Path、端末が発信に使う経路（Service-Route。あとの節で説明します）、組になる公開の識別子を入れた 200 OK を返します。端末はこれを受けて、期限と経路を保存します。

## 網と端末が互いを確かめる

IMS-AKA では、確かめる向きが 2 つあり、それぞれ別の時点で起きます。

| 向き | いつ | 何で確かめるか |
| --- | --- | --- |
| 端末が網を確かめる | 401 を受けたとき（5） | AUTN の MAC と SQN。同じ長期の鍵を持つ網でなければ作れない |
| 網が端末を確かめる | 2 回目の REGISTER を受けたとき（7） | RES から作った応答と、XRES から作った期待する応答 |

TS 33.203 の 6.1.0 は、IMS-AKA が ISIM とホームの網のあいだの相互の認証を果たすと書いています。どちらの向きでも、長期の鍵は送りません。送るのは、その鍵を知っていなければ作れない値です。

2 回目の REGISTER の `response` は、RES そのものではありません。RES をもとに、SIP の認証で使う Digest という計算（パスワードと問いからハッシュを作る計算）の形で作った値です。この実装の UE の、応答のもとになる値を選ぶ関数は次のとおりです。

[internal/ue/aka.go](../../../internal/ue/aka.go)

```go
// akaPassword is the Digest password of the AKA version that algorithm
// names: RES for AKAv1-MD5 (RFC 3310 3.3), and RES with IK and CK for
// AKAv2-SHA-256 (RFC 4169 2.1).
func akaPassword(algorithm string, res aka.Response) string {
	if strings.EqualFold(algorithm, sip.AlgorithmAKAv2SHA256) {
		return aka.AKAv2DigestPassword(res.RES, res.IK, res.CK)
	}
	return aka.DigestPassword(res.RES)
}
```

401 は、AKAv2-SHA-256 と AKAv1-MD5 の 2 つの計算の方式を、この順に示します（TS 33.203 6.1.1 は前者を先に置くよう求めています）。AKAv2-SHA-256 を選んだ端末は、RES に IK と CK を合わせた値を、応答の計算のもとにします。網の S-CSCF は、XRES と自分の IK、CK で同じ計算をして比べます。応答は 1 つの問いに 1 回しか使えないので、盗み見た応答で別の登録はできません。

この実装には、SIM を持たないソフトフォン型の UE もあり、IMS-AKA ではなく SIP Digest のパスワードで登録します。SIP Digest でも、この実装の網は 200 OK の Authentication-Info に `rspauth` という値を入れ、UE はそれで網がパスワードの情報を知っていることを確かめます。違いは確かめる材料と時点です。IMS-AKA は、網の確認が 401 の時点で起き、P-CSCF との保護の鍵も同時にできます。SIP Digest の登録で網と UE が何を記録するかは、[REGISTER が 2 回送られる理由](registration-two-registers.md) で見ます。

## 401 のあと、S-CSCF が持っている記録

401 を返してから答えが届くまで、S-CSCF は問いと、答えを確かめる材料を記録しておきます。この実装の S-CSCF が 401 を返す前に作る記録が、次の部分です。

[internal/scscf/aka.go](../../../internal/scscf/aka.go)

```go
	av := maa.AuthenticationVector
	ch := Challenge{
		PrivateIdentity: privateID,
		PublicIdentity:  publicID,
		CallID:          st.Request.Get("Call-ID"),
		// 5.4.1.2.1A item 1 a: a globally unique name of the S-CSCF.
		Realm:      s.cfg.Host,
		Nonce:      aka.Nonce(av.RAND, av.AUTN),
		Algorithms: akaAlgorithms(named),
		// The RAND of the newest 401 replaces any stored before
		// (5.4.1.2.1A).
		RAND:       av.RAND,
		XRES:       av.XRES,
		IK:         av.IK,
		CK:         av.CK,
		HSSHost:    originHost(answer),
		ServerName: serverName,
	}
```

`maa` は HSS の答えで、`av` がその中の認証ベクトルです。問い（`Nonce`）は RAND と AUTN から作り、期待する答えの材料の `XRES`、`IK`、`CK` を一緒に記録します。`CallID` は、答えが同じ登録の続きであることを確かめるために記録します。`HSSHost` と `ServerName` は、7 で HSS に登録を知らせるときに、問いを出したときと同じ HSS に同じ名前で知らせるためのものです。

2 回目の REGISTER を確かめるとき、S-CSCF は応答だけでなく、この記録と届いた要求が食い違わないかも見ます。Call-ID が違えば 403 で断り、問いが古ければ新しい問いを出し直します。nonce が同じであることだけでは、本人とは認めません。

## 前、途中、あと

図の下半分は、4 つの装置が持つものを 3 つの時点で比べたものです。

| 装置 | 登録の前 | 401 のあと | 200 OK のあと |
| --- | --- | --- | --- |
| UE | IP アドレスと P-CSCF のアドレス。USIM の長期の鍵 | 網を確かめた結果、RES と CK、IK、P-CSCF との仮の保護 | 登録の期限、Service-Route、組になる公開の識別子。確立した保護 |
| P-CSCF | なし | S-CSCF から受け取った CK と IK、仮の保護 | この端末の IP アドレスと公開の識別子の対応、Service-Route、確立した保護 |
| S-CSCF | なし | 問い、XRES、CK、IK、Call-ID。まだ着信の宛先は無い | Contact、Path、期限、利用者のプロファイル |
| HSS | 加入者の情報と長期の鍵 | 担当の S-CSCF（登録は途中） | 担当の S-CSCF（登録済み） |

3 つのことに気を付けてください。

- HSS が担当の S-CSCF を記録するのは、401 の前です。HSS に S-CSCF の名前があることは、登録が済んだことを意味しません。
- 401 のあとの S-CSCF には、まだ着信の宛先がありません。この時点で着信が来ても、端末には届けません。
- 長く持つ状態は、HSS、S-CSCF、P-CSCF、UE がそれぞれ別のものを持ちます。I-CSCF は、利用者ごとの状態を長く持ちません。2 回目の REGISTER が同じ S-CSCF に届くのは、I-CSCF が記録しているからではなく、HSS が記録しているからです。

## Path と Service-Route は、あとの要求の道

200 OK で決まる 2 つの経路は、登録のあとに出る新しい要求のためのものです。

- **Path** は、網からこの端末への道です。着信の INVITE が来ると、S-CSCF は保存した Path に沿って、端末が登録に使った P-CSCF を通して届けます。
- **Service-Route** は、この端末から自分の S-CSCF への道です。端末は発信するとき、P-CSCF のあとにこの経路を並べ、I-CSCF を通らずに自分の S-CSCF へ要求を送ります。

どちらも、いま送った REGISTER への応答が戻る道とは別のものです。応答は、要求が来た道を逆にたどって戻ります。2 つの経路を誰が作り、どの要求で、どの条件で使うかは、中級の [Path と Service-Route の使い分け](registration-routes.md) で詳しく見ます。

## 登録には期限がある

登録は、ずっと残るものではありません。網が受け付けた期限が来れば、登録は消え、その端末への着信は届かなくなります。端末は期限の前に REGISTER を送り直して、登録を延ばします。この実装の S-CSCF は、期限の上限を 3600 秒にしています。これはこの構成の設定の値で、網ごとに違います。

期限の前の更新は、すでにある保護の上で送ります。TS 24.229（V18.11.0）の 5.4.1.2.2 の手順 1 は、保護の上で届いた REGISTER をもう一度認証するかを S-CSCF に任せ、保護の無い REGISTER は必ず認証するよう求めています。この実装の S-CSCF は、保護の上で届いた更新に、問いを出し直さずに 200 OK を返します。

## この実装で、何を確かめたか

上の 1 から 8 の流れは、Go の試験で確かめています。`internal/ue/aka_ims_test.go` の `TestIMSAKAAnswersWithAKAv2` は、UE と IMS の全体を 1 つのプロセスの中で動かし、最初の REGISTER が 401 を受けること、401 が AKAv2-SHA-256、AKAv1-MD5 の順に方式を示すこと、UE が AKAv2-SHA-256 を選んだ 2 回目の REGISTER で登録できることを確かめます。`internal/scscf/aka_test.go` の `TestRegistrationWithIMSAKA` は、S-CSCF の側から、401、認証のあとの 200 OK、保護の上の更新、解除を確かめます。

この構成は、キャプチャで中身を読めるように、既定では端末と P-CSCF のあいだを実際には暗号化しません。保護の約束と鍵は状態として持ちますが、パケットに IPsec の ESP をかけて実際に保護するのは、そのための上書きの構成だけです（手順書の [VoLTE の呼の流れを追う](../../guide/ja/volte.md)）。既定の構成のキャプチャは、保護のかかった VoLTE の通信の実測ではありません。

登録が済んだ端末は、電話をかけ、受けられます。次の章では、登録で準備した経路の上で、1 本の通話がどう始まり、どう終わるかを見ます。[1 本の通話](first-call.md)
