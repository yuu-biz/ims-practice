# 登録の順序と期限

同じ Contact と Call-ID で CSeq 5 の登録を受け付けたあと、CSeq 3 の解除が届きます。届いた順に処理すると、古い解除で新しい登録を消してしまいます。S-CSCF は保存した CSeq と比べてこの解除に 500 を返し、登録を残します。

初回の登録か更新か、あるいはチャレンジへの認証応答が期限に間に合ったかは、CSeq だけでは決まりません。S-CSCF が照合するのは REGISTER の Call-ID、CSeq、Contact、有効期間、認証応答の nonce と、その利用者について保存した登録と認証待ちの記録です。

この実装での結論を先に示します。

- 順序は、同じ Call-ID の中の CSeq だけで比べます。比べるのは、保存した Contact と同じ Contact の登録を変える要求と、Contact が `*` の解除だけです。別の Call-ID、別の Contact、トランザクションの層が受け止める再送は、この比較の外にあります。
- 期限は、記録が残っているかどうかではなく、記録に書いた時刻で決めます。認証応答を受け付ける期限（reg-await-auth）と、その記録を保存先に残す期限は、別の時刻です。期限を処理する仕組みが遅れても、要求を処理する側が時刻を自分で確かめるので、遅れた認証応答は受け付けられず、登録の期限が切れたあとの REGISTER は登録先を見つけません。
- 読む、比べる、HSS に知らせる、書く、を 1 人の利用者について 1 つの手順にするのは、利用者ごとのロックです。このロックは、持ち主がリースの時間の中で仕事を終えるかぎりで効きます。リースを過ぎて動き出した持ち主の書き込みを止める仕組み（フェンシング）はありません。

この章は、標準が決めていること、この実装が守る性質、要求を見分ける値と状態、順序の比較、2 つの期限、HSS と購読者に知らせる順、利用者ごとのロック、選べる方法、この実装の判断と限界の順に進みます。

前提は [REGISTER が 2 回送られる理由](registration-two-registers.md)、[遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md)、[登録の更新、解除、購読、網からの取り消し](registration-lifecycle.md) で、必要なところはこの章の中で言い直します。

## 標準が決めていること

設計の選択を比べる前に、標準が 1 つに決めていることを確かめます。ここは実装が選べるものではありません。

| 決まり | 出典 | 内容 |
| --- | --- | --- |
| 届いた順に、不可分に処理する | RFC 3261 10.3（手順の前の段落） | レジストラは、REGISTER を受け取った順に処理します。1 つの REGISTER は、全部を処理するか、まったく処理しないかのどちらかです。 |
| 同じ Call-ID では、CSeq が大きいときだけ変える | RFC 3261 10.3 の手順 7 | Contact ごとに、保存した登録先と Call-ID を比べます。違えば更新し、有効期間が 0 なら消します。同じなら、CSeq が保存した値より大きいときだけ更新するか消します。そうでなければ要求は失敗します。登録先は、それを変えた要求の Call-ID と CSeq を記録します。 |
| `*` ですべてを消すときも比べる | RFC 3261 10.3 の手順 6 | Contact が `*` の解除も、登録先ごとに Call-ID と CSeq を同じように比べます。 |
| 401 のあとで reg-await-auth を始める | TS 24.229 5.4.1.2.1 の手順 7 | 次の REGISTER を待つタイマーです。 |
| タイマーが動いているかで手順が分かれる | TS 24.229 5.4.1.2.2A | 動いていなければ、認証を新しく始めます。動いていれば、認証応答の Call-ID が最後のチャレンジを運んだ 401 の Call-ID と同じときだけ先へ進み、タイマーを止めて認証応答を確かめます。 |
| 待っているあいだに届いた最初の REGISTER | TS 24.229 5.4.1.2.3 | タイマーを止め、認証が無かったものとして新しいチャレンジを返します。 |
| 時間切れは認証の失敗 | TS 24.229 5.4.1.2.3 の NOTE 2 | すでに登録しているパブリックユーザ識別子は、登録したまま残します。 |
| MAR を受けた HSS が認証中の印を付ける | TS 29.228 6.3.1 | SIP Digest と IMS-AKA の認証では、HSS は MAR のプライベートユーザ識別子とパブリックユーザ識別子の組に、認証中の印（authentication pending flag）を付けます。登録済みの利用者で、S-CSCF の名前が保存したものと同じときは付けません。 |
| 時間切れを聞いた HSS | TS 29.228 6.1.2.1 | Server-Assignment-Type が AUTHENTICATION_TIMEOUT の SAR を受けた HSS は、登録の状態を変えません。S-CSCF の名前を消すのは、利用者が Not Registered のときだけです。認証中の印が付いていれば、それを外します。 |
| 要求に応えられない HSS | TS 29.228 6.1.2.1 | データベースの誤りなどで SAR に応えられない HSS は、DIAMETER_UNABLE_TO_COMPLY を返し、登録の状態を変えません。 |
| IMS-AKA の仮の保護も同じ時間で切れる | TS 24.229 3.1、5.2.2.2 | 401 のときに UE と P-CSCF が張る仮のセキュリティアソシエーションは、SIP の上での寿命が reg-await-auth と同じです。 |

標準が決めていないこともあります。タイマーをプロセスのタイマーで持つか、保存先に時刻として置くか。記録をいつまで残すか。複数の台が 1 つのレジストラとして働くとき、「不可分」をどう作るか。順序の古い要求にどの応答のコードを返すか。この章が比べるのは、この選べる部分です。最後のものは [遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md) で見たとおりで、この実装は 500 を返します。

標準に反する方法は、比べる選択肢に入れません。たとえば、Call-ID を見ずに CSeq だけで比べる方法です。標準の決まりから外れると何が起きるかは、比較の節で、その決まりが何を防いでいるかとして示します。

## 守る性質

この実装は、要求が遅れて届いても、期限の処理が遅れても、台が止まっても、次の性質を崩さないように作っています。以下の節は、どれもこの性質のどれかを守るための仕組みです。

1. **順序の古い要求は登録を変えない**: 同じ Call-ID と Contact の要求では、保存した CSeq より大きいものだけが登録を変えます。断った要求は、HSS にも記録にも何も残しません。
2. **受け付けるかどうかを、記録に書いた時刻で決める**: 記録が保存先に残っていることを、認証応答を受け付けてよいことや、登録先があることと取り違えません。
3. **終わったことを HSS に伝えてから記録を消す**: 時間切れと期限切れの SAR は、HSS が応答するまで送り直します。送り直しは、記録を保存先に残す期限（`KeepUntil`）で止まります。期限切れの NOTIFY は、どの購読者にも多くて 1 回しか届きません。
4. **認証の失敗で登録を消さない**: 時間切れや誤った認証応答のあとも、すでにある登録は自分の期限まで残ります。
5. **1 人の利用者の手順を 1 つずつ進め、ほかの利用者を待たせない**: 読む、比べる、HSS に知らせる、書く、をプライベートユーザ識別子ごとのロックの下で行います。

## この章で扱う構成

例は、`deploy/compose` の構成で、SIP Digest で登録するソフトフォン型の UE です。この構成の S-CSCF は 1 台で、状態を自分のプロセスに置きます。後半では、S-CSCF の状態を共有の保存先（Valkey）に置き（`deploy/redundancy` の構成）、さらに同じ保存先を複数の台が分け合う場合を考えます。Compose の構成が動かす S-CSCF は 1 台です。複数の台の動きは、Go の試験が 2 つの台を 1 つの保存先の上で動かして確かめています。この実装の S-CSCF は、プライベートユーザ識別子 1 つにつき Contact を 1 つだけ保存します。Contact のパラメータ reg-id（RFC 5626）は、1 つの端末が同時に持つ複数の登録の流れ（フロー）を区別するものです。reg-id を使わない登録では、同じプライベートユーザ識別子で登録してあった古い Contact を、S-CSCF が新しい Contact で置き換えます（TS 24.229 5.4.1.2.2A）。

時間の値は、断らないかぎりこの実装の既定値です。reg-await-auth は 4 分（TS 24.229 Table 7.8.1）、期限の来たものを探す見回りは 1 秒ごと、見つけた期限を 1 台だけが持つ時間（期限のリース）と、利用者ごとのロックのリースは、どちらも 15 秒です。試験はこれらを短くして動かします。

引く仕様の版は、TS 24.229 V18.11.0、TS 29.228 V18.0.0、RFC 3261 です。

## 要求を見分ける値と状態

S-CSCF が利用者ごとに持つ記録は 2 つです。どちらもプライベートユーザ識別子で引きます。登録の記録 `Registration` は、Contact、有効期限 `Expires`、保存先がこの記録を忘れる時刻 `KeepUntil`、その登録を最後に変えた REGISTER の `CallID` と `CSeq` を持ちます。認証の途中の記録 `Challenge` は、401 に入れた nonce、401 を受けた REGISTER の Call-ID、HSS の名前、それに 2 つの時刻を持ちます。

[internal/scscf/store.go](../../../internal/scscf/store.go)

```go
	// Expires is when reg-await-auth runs out (TS 24.229 5.4.1.2.1):
	// the authentication fails then if no REGISTER has answered the
	// challenge.
	Expires time.Time
	// KeepUntil is when the Store forgets the challenge: reg-await-auth
	// after Expires (putChallenge).
	KeepUntil time.Time
```

`Expires` は reg-await-auth が切れる時刻で、これを過ぎた認証応答は受け付けません。`KeepUntil` は、保存先がこの記録を忘れる時刻です。時刻が 2 つある理由は、あとの節で説明します。

届いた REGISTER は、この 2 つの記録と要求の値の組で、次のように分かれます。

| 場合 | 見分ける値と状態 | 変えてよいもの | この実装の結果 |
| --- | --- | --- | --- |
| 最初の登録 | 登録の記録が無い。認証応答を持たない REGISTER | 認証の記録を作る | MAR、401 |
| チャレンジへの認証応答 | 認証の記録があり、今が `Expires` より前で、nonce と Call-ID が記録と同じ | 認証の記録を消し、登録を作るか変える | SAR、200 OK |
| 登録の更新 | 登録の記録があり、Contact が同じ。Call-ID が同じなら CSeq が保存した値より大きい | 期限、Call-ID、CSeq | SIP Digest では 401 でチャレンジし直し、認証応答のあとで RE_REGISTRATION の SAR、200 OK |
| 別の Contact での登録 | 登録の記録があり、Contact が違う | 古い Contact を新しい Contact で置き換える | 認証のあとで SAR、200 OK |
| 登録の解除 | 有効期間が 0。Contact が保存したものと同じか `*`。Call-ID が同じなら CSeq が大きい | 登録を消す | USER_DEREGISTRATION の SAR、200 OK |
| 消すものの無い解除 | 登録の記録が無いか、Contact が違う | 何も変えない | 481 |
| 遅れて届いた要求 | Call-ID が同じで、Contact が同じか `*` の解除。CSeq が保存した値より大きくない | 何も変えない | 500 |
| トランザクションの中の再送 | 前の要求と同じトランザクションに属する | 何も変えない | トランザクションの層が前の応答を送り直す |
| 期限を過ぎた認証応答 | 認証の記録はあるが、今が `Expires` を過ぎている | 認証の記録を消す。登録は変えない | AUTHENTICATION_TIMEOUT の SAR を 1 回（認証応答は見ない）。SIP Digest では `stale=true` の新しい 401 |
| 待っているあいだの最初の REGISTER | 認証の記録があり、REGISTER は認証応答を持たない | 認証の記録を新しいもので置き換える | MAR、新しい 401 |
| 認証応答が来ないままの時間切れ | 期限の索引で、認証の記録の `Expires` が来た | HSS が SAR に応答したら、認証の記録を消す。登録は変えない | AUTHENTICATION_TIMEOUT の SAR。応答が無いか DIAMETER_UNABLE_TO_COMPLY なら、期限のリースを取り直した台が送り直す |
| 登録の期限切れ | 期限の索引で、登録の `Expires` が来た | HSS が SAR に応答してから登録を消す | NOTIFY と TIMEOUT_DEREGISTRATION の SAR。応答が無いときと DIAMETER_UNABLE_TO_COMPLY のときは、期限のリースを取り直した台が SAR を送り直す。NOTIFY は送り直さない |

この表から分かることが 3 つあります。

1 つ目に、最初の登録と更新を分けるのは、要求の値ではなく、登録の記録があるかどうかです。同じ形の REGISTER でも、記録があれば SAR は RE_REGISTRATION になり、無ければ `REGISTRATION` になります。

2 つ目に、チャレンジへの認証応答を、新しい要求と分けるのは、認証の記録と nonce です。認証応答は CSeq では比べません。同じチャレンジへの認証応答かどうかは、nonce と Call-ID で決まります（TS 24.229 5.4.1.2.2A）。CSeq を記録するのは、応答を受け付けて登録を書くときです。

3 つ目に、何も変えない場合が 4 つあり、そのどれも理由が違います。遅れて届いた要求は順序で、再送はトランザクションで、消すものの無い解除は Contact で、期限を過ぎた応答は時刻で止まります。どれか 1 つの仕組みで、ほかの場合をまとめて防ぐことはできません。

## Call-ID と CSeq の比較が当てはまる範囲

![保存した登録の Call-ID は A、CSeq は 5。遅れて届いた CSeq 3 の解除を比べ、500 を返し、Contact と期限と CSeq を残す](figures/04-registration.registration-order.refuse.svg)

図の REGISTER は、P-CSCF と I-CSCF を通って S-CSCF に届きます。順序を比べるのは S-CSCF だけで、図は手前の 2 つの処理を省いています。

比べる関数は `outOfOrder` で、呼ぶ場所は、認証を確かめたあとの `accept` と、解除の `deregister` です。`accept` が比べるのは、保存した Contact と同じ Contact の要求です。`deregister` は、それに加えて Contact が `*` の解除も比べます（RFC 3261 10.3 の手順 6）。比べるのは HSS への SAR と記録の書き換えより前なので、断った要求は何も残しません。ここまでは、遅れて届いた解除の章で見ました。この節では、比較が実際に効く要求と、当てはまらない要求を見ます。

**比較が実際に効く要求。** 認証を求め直さずに進む要求です。1 つは、P-CSCF が IP の対応付けを持つ解除（`integrity-protected="ip-assoc-yes"`）です。もう 1 つは、IMS-AKA の保護された再登録です。TS 24.229 5.4.1.2.2 の手順 1 は、このときチャレンジし直すかどうかを S-CSCF に任せていて、この実装はチャレンジし直さずに `accept` へ進みます。SIP Digest の更新は、TLS を使わないかぎり毎回 401 でチャレンジし直されます（TS 24.229 5.4.1.2.2A の手順 1）。そのため、遅れて届いた古い認証応答は、比べる前に止まります。その認証応答の nonce のチャレンジは、もう保存されていないからです。S-CSCF は `stale=true` の新しい 401 を返します。

**別の Call-ID。** 規則のうえで、Call-ID が違えば別の登録の手順です。UE が起動し直して、新しい Call-ID と CSeq 1 で登録し直す場合がこれに当たります。CSeq は比べず、認証のあとで登録を更新し、その Call-ID と CSeq を新しく比べる値として残します。

**別の Contact。** 規則のうえでも別の登録先です。reg-id を使わないこの構成では、新しい Contact は古い Contact を置き換えます（TS 24.229 5.4.1.2.2A の手順 6 の d）。比較はしませんが、遅れて届いた要求が古い Contact を戻すことはありません。止めるのは比較ではなく、ほかの確かめです。SIP Digest の要求は、いま待っているチャレンジに応答しなければ受け付けられません。IMS-AKA の保護された再登録は、保存した Contact と違えば 403 になります（`reregister`）。解除は、保存した Contact と違えば 481 になります。

**トランザクションの中の再送。** UDP で送られた同じ REGISTER のコピーは、S-CSCF の登録の処理に届く前に、SIP のトランザクションの層が受け止めます。応答を返すまではコピーを捨て、最後の応答を返したあとは、コピーが来るたびに同じ応答を送り直します（RFC 3261 17.2.2）。この状態は Timer J のあいだ続き、UDP では 64×T1 です。T1 はトランザクションの往復時間の見積もりで、既定は 500 ミリ秒です（RFC 3261 17.1.1.1）。この実装の S-CSCF も 500 ミリ秒を使うので、Timer J は 32 秒です。そのあとで届いたコピーは、新しいトランザクションとして登録の処理に届きます。SIP Digest の認証応答のコピーは、待っているチャレンジが無いので、上のとおり新しい 401 を受けます。解除のコピーは、消す登録が無いので 481 を受けます。比較まで進むのは、IMS-AKA の保護された再登録のコピーです。その CSeq は保存した値と等しいので、比較で断られます。等しい CSeq も古いとみなすのは、このためでもあります。

標準の比べ方は、実装が選べるものではありません。それでも、そこから外れると何が起きるかを見ると、決まりが何を防いでいるかが分かります。どの行も RFC 3261 10.3 の手順 7 に反します。

| 標準から外れた比べ方 | 起きること |
| --- | --- |
| Call-ID を見ずに CSeq だけを比べる | 起動し直して新しい Call-ID と CSeq 1 で登録し直す UE が、古い登録の期限まで断られ続ける。RFC 3261 10.3 は、Call-ID が違えば更新すると定めているので、標準に反する。 |
| 等しい CSeq を新しいとみなす | Timer J が切れたあとに届いた保護された再登録のコピーが、もう一度実行され、HSS に RE_REGISTRATION の SAR がもう 1 つ届く。 |
| 比べない | 遅れて届いた解除の章の場合になる。遅れた解除が新しい登録を消し、その UE に着信が届かなくなる。 |

## 受け付ける期限と、記録を残す期限

401 を返すとき、S-CSCF は `putChallenge` で認証の記録に 2 つの時刻を書きます。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
// putChallenge stores ch with its expiries, which puts reg-await-auth in
// the store (TS 24.229 5.4.1.2.1). The Store keeps the challenge for
// reg-await-auth again after that, so that the instance which handles
// the expiry still finds it: by then the expiry has ended the challenge,
// or the authentication has.
func (s *SCSCF) putChallenge(ch Challenge) error {
	ch.Expires = time.Now().Add(s.cfg.RegAwaitAuth)
	ch.KeepUntil = ch.Expires.Add(s.cfg.RegAwaitAuth)
	return s.store.PutChallenge(context.Background(), ch)
}
```

`Expires` は今から reg-await-auth の後、`KeepUntil` はそこからさらに reg-await-auth の後です。保存先は、記録を書くときに、期限の索引にも `Expires` の時刻で 1 つの項目を入れます。この項目はプライベートユーザ識別子と nonce で名前が付いています。Valkey に置く Store は、記録そのものに `KeepUntil` までの生存時間を付けます。プロセスの中の Store も、`KeepUntil` を過ぎた記録を返さず、読んだときに捨てます。

401 からの時間で並べると、次のようになります。

| 401 からの時間 | 起きること | 保存先の認証の記録 | 認証応答を含む REGISTER |
| --- | --- | --- | --- |
| 0 | 401 を返す。`putChallenge` が 2 つの時刻を書き、期限の索引に `Expires` の時刻を入れる | ある | 受け付ける |
| 4 分（`Expires`） | reg-await-auth が切れる | ある | 受け付けない |
| 4 分を少し過ぎたころ | どこかの台の見回りが期限のリースを取り、`regAwaitAuthExpired` が AUTHENTICATION_TIMEOUT の SAR を送り、HSS が応答したら記録を消す | HSS が応答したら無い。応答しなければある | チャレンジの無い REGISTER として扱う |
| そのあと、リースが切れるたび | HSS が応答しなかった期限のリースを、どこかの台が取り直し、同じ SAR を送り直す | HSS が応答するまである | チャレンジの無い REGISTER として扱う |
| 8 分（`KeepUntil`） | どの台も処理しなかった記録も、HSS が SAR に応答しなかった記録も、保存先から消える。SAR の送り直しも止まる | 無い | チャレンジの無い REGISTER として扱う |

見回りは 1 秒ごとなので、ふつうは `Expires` から 1 秒ほどで期限が処理されます。期限のリースを取った台が止まると、リースが切れる 15 秒後に、ほかの台がリースを取り直します。保存先が応答しないあいだは、どの台も処理を終えられず、リースの取り直しが続きます。HSS が時間切れの SAR に応答しないあいだも同じです。

**記録を `Expires` のあとも残す理由。** 期限を処理する台は、認証の記録から HSS の名前と S-CSCF の名前を読んで、正しい HSS に正しい名前で AUTHENTICATION_TIMEOUT の SAR を送ります。記録が `Expires` ちょうどに消えると、少しでも遅れた処理は何も見つけず、SAR を送りません。そうなると HSS は、認証が終わったことを知らないままです。登録していない利用者なら、S-CSCF の名前も残ります。`KeepUntil` は、遅れた処理に、もう 1 回分の reg-await-auth の時間を与えます。HSS が SAR に応答しないときに、送り直しを続ける時間の上限にもなります。

**記録があることと、応答を受け付けてよいことは別。** 保存先に記録が残っているのは、後始末のためです。もし REGISTER の処理が「記録があれば、チャレンジへの認証応答を待っている」と判断すると、応答を受け付ける期限は、見回りがいつ動くかで変わってしまいます。ふつうは 1 秒ほど延び、台が止まれば 15 秒延び、どの台も処理できなければ `KeepUntil` まで、つまり 4 分も延びます。見回りが動く時刻は、台の数、負荷、リースの時間、保存先の状態で決まり、SIP の手順とは関係ありません。標準は受け付ける期限をタイマーで決めています。IMS-AKA では、UE と P-CSCF の仮のセキュリティアソシエーションも、そのタイマーで切れています（TS 24.229 3.1、5.2.2.2）。そのため、REGISTER の処理は時刻を自分で確かめます。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// The Store keeps a challenge for reg-await-auth after its Expires, so
	// that the expiry is still handled when it comes up late. A challenge
	// past its Expires is no longer one that a REGISTER can answer: the
	// authentication has failed (TS 24.229 5.4.1.2.3), so it ends here,
	// as the expiry would have ended it, and the REGISTER is handled as
	// one with no challenge pending.
	if pending && !time.Now().Before(ch.Expires) {
		if err := s.endRegAwaitAuth(ctx, ch); err != nil {
			s.storeFailed(st, err, log)
			return
		}
		pending = false
	}
```

入力は、利用者のロックを取ったあとに読んだ認証の記録 `ch` です。`pending` は記録があったことを、`ch.Expires` は受け付ける期限を表します。今がその時刻を過ぎていれば、S-CSCF は `endRegAwaitAuth` で記録を消し、HSS に AUTHENTICATION_TIMEOUT を伝えます。期限の処理とは別の関数で、その違いはこのあとで見ます。そのうえで `pending` を偽にして、チャレンジを待っていない REGISTER として扱います。SIP Digest の REGISTER は認証応答を持っているので、S-CSCF はふつう新しい MAR を送り、新しい nonce と `stale=true` を入れた 401 を返します（TS 24.229 5.4.1.2.2A の手順 1）。IMS-AKA の保護された認証応答は、チャレンジを待っていない保護された REGISTER として扱われ、登録の無い利用者なら 500 を受けます。MAR を送らずに終わる場合は、「期限を過ぎた認証応答では SAR を 1 回だけ送る」の節で見ます。

## 認証の時間切れを HSS に伝える順

見回りがリースを取った認証の期限は、`regAwaitAuthExpired` が処理します。この関数も REGISTER の処理と同じロックを取り、記録を読み直します。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) regAwaitAuthExpired(ctx context.Context, privateID, nonce string) error {
	unlock, err := s.users.Lock(ctx, privateID)
	if err != nil {
		return fmt.Errorf("the lock of the user was not taken: %w", err)
	}
	defer unlock()
	ch, ok, err := s.store.Challenge(ctx, privateID)
	if err != nil {
		return err
	}
	if !ok || ch.Nonce != nonce {
		return nil
	}
	// TS 24.229 5.4.1.2.3 NOTE 2: authentication has failed; a user who
	// was registered stays registered.
	s.log.Info("reg-await-auth expired", "private_identity", privateID)
	if !s.tellAuthenticationTimeout(ctx, ch) {
		return errors.New("the HSS did not answer the SAR of AUTHENTICATION_TIMEOUT")
	}
	return s.store.DeleteChallenge(ctx, privateID)
}
```

`regAwaitAuthExpired` は、リースを取った期限の nonce と、いま保存されている記録の nonce が同じときだけ記録を終わらせます。REGISTER の処理が先に終わらせていれば、記録は無いので何もしません。UE が待っているあいだに最初の REGISTER を送り直していれば（TS 24.229 5.4.1.2.3）、記録は新しい nonce のものに置き換わっているので、それにも触りません。記録が残っていれば、先に AUTHENTICATION_TIMEOUT の SAR を送り、HSS が応答したときだけ記録を消します。HSS が応答しなければ、誤りを返します。誤りを返すと、その期限には処理を終えた印が付かないので、期限のリースが切れる 15 秒後に、どこかの台がまたリースを取ります。記録も残っているので、その台が同じ SAR を送り直します。

HSS が応答したとみなすかどうかは、`answered` が決めます。`tellAuthenticationTimeout` は、受けた SAA をこの関数に渡します。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func answered(saa cx.ServerAssignmentAnswer, err error) bool {
	return err == nil && saa.Result != diameter.Base(diameter.DiameterUnableToComply)
}
```

応答が来ないとき、S-CSCF には、SAR が HSS に届かなかったのか、HSS は SAR を受けたが応答だけが失われたのかが分かりません。DIAMETER_UNABLE_TO_COMPLY は、HSS が要求に応えられず、登録の状態を変えなかったことを表します（TS 29.228 6.1.2.1）。どちらの場合も、同じ SAR を送り直せば HSS に届く見込みがあるので、`answered` は偽を返します。それ以外の応答は、DIAMETER_SUCCESS でも DIAMETER_ERROR_USER_UNKNOWN でも、この利用者についての HSS の返事です。同じ SAR を送っても同じ返事が来るだけなので、`answered` は真を返し、記録は消されます。

**送ってから消す理由。** 送り直してよいのは、同じ SAR を 2 回受けた HSS が、1 回受けたときと同じ状態になるからです。AUTHENTICATION_TIMEOUT を受けた HSS は、登録の状態を変えず、利用者が Not Registered なら S-CSCF の名前を消し、認証中の印が付いていれば外します（TS 29.228 6.1.2.1）。2 回目の SAR が届くころには、消すものも外すものも残っていません。反対に、送り直さなければ、認証応答の来なかったチャレンジのことを HSS に伝えるものはほかにありません。登録していない利用者なら、HSS は S-CSCF の名前と認証中の印を持ったままになります。そこで、記録を残したまま SAR を送り、HSS が応答してから消します。消してから送ると、SAR が届かなかったとき、次に期限のリースを取った台は記録を見つけられず、送り直せません。

**送り直しが止まるとき。** 1 回のリースで送る SAR は 1 通なので、送り直しは期限のリースの 15 秒ごとに 1 回です。HSS が応答したときのほかに、送り直しは 2 つの場合に止まります。1 つは `KeepUntil` で、保存先が記録を忘れます。そのあとで期限のリースを取った台は記録を見つけず、何もせずにその期限を終えます。HSS が応答しないままでも、送る SAR の数には上限があり、期限の項目もいつまでも保存先に残ることはありません。もう 1 つは、利用者の REGISTER が記録を取り除いたときです。期限を過ぎた認証応答も、認証応答を持たない最初の REGISTER も、新しいチャレンジの記録を残すので、古い期限の nonce とは合いません。

`internal/scscf/scscf_test.go` の 3 つの試験が、送り直しを確かめています。どれも reg-await-auth を 1 秒、期限のリースを 100 ミリ秒にして動かします。

- `TestTheSAROfAnAuthenticationTimeoutIsSentAgain` は、SAR が HSS に届かない場合と、HSS が SAR を受けて応答だけが失われる場合のどちらでも、S-CSCF が AUTHENTICATION_TIMEOUT の SAR を 2 回送ることを確かめます。どちらの場合も、最後に期限に処理を終えた印が付きます。そのときには、HSS は利用者を Not Registered として持ち、S-CSCF の名前も認証中の印も持たず、S-CSCF の保存先からは記録が消えています。
- `TestTheSAROfAnAuthenticationTimeoutAfterARefusal` は、最初の SAR に DIAMETER_UNABLE_TO_COMPLY が返ると SAR がもう 1 回送られ、DIAMETER_ERROR_USER_UNKNOWN が返ると送られないことを確かめます。
- `TestTheSAROfAnAuthenticationTimeoutStopsWithTheChallenge` は、HSS が何も応答しないあいだ SAR が送り直され、保存先が記録を忘れたあとはそれ以上送られず、期限に処理を終えた印が付くことを確かめます。

`internal/scscf/storefailure_test.go` の `TestMemoryStoreForgetsAChallengePastItsKeepUntil` は、プロセスの中の Store が、`KeepUntil` を過ぎた記録を読んだときに捨てることを確かめます。

## 期限を過ぎた認証応答では SAR を 1 回だけ送る

REGISTER の処理が使う `endRegAwaitAuth` は、記録を先に消し、SAR を 1 回だけ送ります。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) endRegAwaitAuth(ctx context.Context, ch Challenge) error {
	s.log.Info("reg-await-auth expired", "private_identity", ch.PrivateIdentity)
	if err := s.store.DeleteChallenge(ctx, ch.PrivateIdentity); err != nil {
		return err
	}
	s.tellAuthenticationTimeout(ctx, ch)
	return nil
}
```

`tellAuthenticationTimeout` の結果は読みません。多くの場合、この REGISTER は、このあとで新しい MAR を送り、新しいチャレンジの 401 を返すからです。MAR を受けた HSS は S-CSCF の名前を保存し、「標準が決めていること」の表で見た場合を除いて、認証中の印を付けます（TS 29.228 6.3.1）。そのため、古いチャレンジの SAR が HSS に届いていてもいなくても、新しい MAR のあとの HSS の状態は同じです。そこから先の HSS の状態は、新しいチャレンジを終わらせる SAR が決めます。古い記録を送り直しのために残しても、新しいチャレンジの記録がすぐに同じ場所を上書きするので、送り直す機会はありません。

MAR を送らずに終わる REGISTER もあります。登録の無い利用者の解除（`expires=0`）は 481 を、有効期間が短すぎる REGISTER は 423 を受けます。IMS-AKA の保護された REGISTER は、登録が無ければ `reregister` で 500 を受けます。登録のある利用者の解除で、IP の対応付けか IMS-AKA の保護があるものと、IMS-AKA の保護された再登録は、新しいチャレンジを求めずに `deregister` か `accept` へ進みます。そこで断られなければ、USER_DEREGISTRATION か RE_REGISTRATION の SAR を送り、HSS の状態はその SAR で決まり直します。そのほかの場合、この REGISTER は HSS に何も送りません。古いチャレンジの SAR が HSS に届いていなければ、HSS は、古いチャレンジの MAR で記録したものを持ったままです。登録していない利用者なら、S-CSCF の名前と認証中の印です。記録はもう消したので、S-CSCF はその SAR を送り直しません。

`internal/scscf/challenge_deadline_test.go` の `TestRegistrationRejectsExpiredChallengeBeforeSweep` が、期限を過ぎた認証応答の場合を確かめています。試験は reg-await-auth を 200 ミリ秒にし、見回りを 1 時間に 1 回にします。これで、見回りが記録を終わらせることはありません。`Expires` を過ぎてから正しい認証応答を送ると、結果は 401 で、新しい nonce と `stale=true` が入り、登録は作られません。そのあとで古い nonce の期限の処理を呼んでも、新しいチャレンジはそのまま残ります。新しいチャレンジに応答すると 200 OK になり、HSS が受けた SAR は AUTHENTICATION_TIMEOUT と `REGISTRATION` の 2 つだけです。`TestIMSAKARejectsExpiredChallengeBeforeSweep` は、IMS-AKA の保護された認証応答も 200 にならないことを確かめます。`internal/kvstore/scscfstore` の `TestAChallengePastItsExpiresIsNotAnswered` は、Valkey に置く Store の実装でも同じ結果になることを確かめます。

## 登録の期限切れを HSS と購読者に伝える順

登録の期限を処理する `registrationExpired` も、SAR については `regAwaitAuthExpired` と同じ順です。購読者への NOTIFY と TIMEOUT_DEREGISTRATION の SAR を送り、HSS が応答したと `tellTimeoutDeregistration` が同じ `answered` で判断したときと、`KeepUntil` の前の最後の試み（`lastAttempt`、次の段落）でだけ、登録を消します。HSS は、知らされるまで利用者をこの S-CSCF に登録したままにし、ほかに HSS へ知らせるものはありません。2 回目の TIMEOUT_DEREGISTRATION の SAR を受けた HSS は、利用者がすでに Not Registered で S-CSCF の名前も無いことを見つけ、そのままにします（TS 29.228 6.1.2.1）。登録の期限では NOTIFY も送ります。期限切れの NOTIFY は、どの購読者にも多くて 1 回しか届きません。誰に知らせるかを登録から読まないからです。購読はそれぞれが別の記録で、`endRegistration` は、購読ごとに最後の NOTIFY を送る前に、その購読を保存先から消します。期限をもう一度処理すると、登録は残っていますが、知らせ終えた購読は残っていません。その代わり、送れなかった NOTIFY は失われます。消してから送るまでのあいだに台が止まったときや、NOTIFY を送れなかったときは、その購読者は期限切れを知らないままで、送り直しもありません。記録ごとの順は、外へ何を送るかで決まります。NOTIFY は購読者に 2 回届いてはいけないので、購読を消してから送ります。SAR は 2 回届いても結果が変わらないので、HSS が応答してから登録を消します。

登録にも `KeepUntil` があります。`accept` は、それを `Expires` から reg-await-auth の後にします。チャレンジの記録と同じ上限です。保存先は、その時刻までの生存時間を記録に付けます。登録の SAR は、HSS が応答するか、保存先の登録が期限の切れたその登録でなくなるまで、リースのたびに 1 回送られます。遅くとも `KeepUntil` で止まります。利用者の REGISTER が新しい登録を書いていれば、その登録の SAR が HSS に利用者の状態を伝えています。HSS が自分で利用者の登録を解除したあとなら、RTR が記録を消しています。送り直した SAR が、利用者をほかの S-CSCF から取り上げることもありません。そのあいだに利用者がほかの S-CSCF で登録していれば、HSS は利用者をそちらに置いたまま、DIAMETER_ERROR_IDENTITY_ALREADY_REGISTERED を返します（TS 29.228 8.1.2）。これも HSS の応答なので、登録は保存先から消え、SAR はもう送られません。HSS が最後まで応答しないときは、リースが `KeepUntil` かそれより後に切れる試みが、最後の試みです（`lastAttempt`）。次にリースを取れるのは、保存先が登録を忘れたあとだからです。最後の試みは、自分で登録を消し、HSS に知らせられなかったことをログに出して、その期限を終えます。HSS は、その利用者についての次の SAR まで、利用者をこの S-CSCF に登録したままにするかもしれません。こうして、HSS に届かないときも、SAR の数には上限があります。リースが 15 秒なら 16 回ほどです。期限の切れた登録が、いつまでも保存先に残ることもありません。

登録についても、ほかの試験が同じことを確かめています。

- `internal/scscf/scscf_test.go` の `TestTheSAROfATimeoutDeregistrationIsSentAgain` は、TIMEOUT_DEREGISTRATION の最初の SAR を、HSS へ届く前に失う場合と、HSS が受け取ったあとで失う場合を試します。どちらの場合も SAR は 2 回送られ、購読者には `expired` の NOTIFY が 1 つだけ届き、HSS では利用者が Not Registered で S-CSCF の名前も無くなり、登録は保存先から消えます。
- 同じファイルの `TestARegistrationWhoseExpiryTheHSSHasNotHeardIsNoBinding` は、HSS が何も応答しないあいだ SAR が送り直されること、そのあいだ期限の切れた登録は保存先に残るが `RegistrationOf` は登録先を見つけないこと、HSS が応答すると登録が保存先から消えることを確かめます。
- `internal/scscf/registration_deadline_test.go` の `TestAnExpiryHandledAgainLeavesANewRegistration` は、SAR に応答の来なかった期限を処理し、利用者を登録し直してから、同じ期限をもう一度処理します。2 回目の TIMEOUT_DEREGISTRATION の SAR は出ず、新しい登録は保存先にも HSS にも残ります。
- `internal/scscf/scscf_test.go` の `TestAnotherSCSCFTookTheUserOver` のうち `expiry whose first SAR got no answer` の場合は、2 つの SAR のあいだに利用者をほかの S-CSCF で登録させます。2 回目の SAR は DIAMETER_ERROR_IDENTITY_ALREADY_REGISTERED を受け、HSS は利用者をほかの S-CSCF に置いたままにし、3 回目の SAR は出ません。
- `internal/kvstore/scscfstore` の `TestAnExpiryWhoseClaimRunsOutWhileItIsHandled` は、リースが切れるまで HSS に SAR を止めさせます。そのため、ほかの台が期限のリースを取り直して SAR を送り直しますが、購読者に届く NOTIFY は 1 つだけです。

送り直しの上限は、次の試験が確かめます。

- `internal/scscf/scscf_test.go` の `TestTheSAROfATimeoutDeregistrationStopsAtTheKeepUntil` は、reg-await-auth を 1 秒にし、何も応答しない HSS を相手にします。`KeepUntil` は `Expires` の 1 秒後になり、SAR は何回か送られ、そのあとで登録が保存先から消え、SAR はもう送られず、期限に処理を終えた印が付きます。
- `internal/scscf/registration_deadline_test.go` の `TestTheLastAttemptOfAnExpiryRemovesTheRegistration` は、`KeepUntil` より前に切れるリースで処理させ、誤りが返って登録が残ることを確かめます。続けて `KeepUntil` に切れるリースで処理させ、SAR に応答が無くても登録が消えることを確かめます。
- `internal/kvstore/scscfstore` の `TestAnExpiryTheHSSNeverAnswersEndsAtItsKeepUntil` は、共有の保存先に置いた 2 台で同じことを確かめます。
- `internal/kvstore/storetest` の試験の `RegistrationUntilItsKeepUntil` は、どちらの Store も登録を `KeepUntil` まで持ち、そのあとは持たないことを確かめます。

## 期限の切れた登録は、残っていても登録先ではない

登録の期限も、チャレンジと同じ考え方で扱います。`Expires` を過ぎた登録も、見回りが終わらせるまでは保存先に残ります。期限を処理する台が、誰に知らせるかと、HSS が利用者をどの名前で持っているかを、その記録から読むためです。それでも、REGISTER を処理するときと、着信の宛先を探すときは、時刻で判断します。登録の手順は、1 つの関数を通して登録を読みます。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) registration(ctx context.Context, privateID string) (Registration, bool, error) {
	reg, ok, err := s.store.Registration(ctx, privateID)
	return reg, ok && !reg.expired(time.Now()), err
}
```

`register`、`accept`、`deregister` と、IMS-AKA の `reregister` は、この関数で利用者の登録を読みます。`Expires` を過ぎた記録も返します。このあとの Cx の要求が、記録にある Server-Name を使い続けるからです。ただし、その記録はもう登録先として数えません。そのため、期限が切れたあと、どの台もまだその期限を処理していないうちに REGISTER が来ると、S-CSCF は利用者に登録が無いものとして扱います。

- 登録の期間を求める REGISTER は、登録を最初からやり直します。Call-ID と CSeq を、期限の切れた登録先のものと比べません。SAR には RE_REGISTRATION ではなく `REGISTRATION` が入り、できた登録先の contact の id も新しいものになります。HSS は、利用者をまだ登録済みとして持っていてもいなくても、`REGISTRATION` の SAR を受け付けます。
- `expires=0` の REGISTER には、消す contact がありません。認証の前に 481 を返します（TS 24.229 5.4.1.4.1）。
- IMS-AKA の保護された REGISTER は、登録があるあいだは新しいチャレンジが要りませんが、ここでは 500 を受けます（TS 24.229 5.4.1.2.3A）。UE はそこで最初の登録をやり直します。

`internal/scscf/registration_deadline_test.go` の試験は、登録先を 1 秒にし、見回りを 1 時間に 1 回にして、`Expires` を過ぎた記録が残るようにします。`TestRegisterAfterTheBindingExpiredStartsAfresh` では、新しい Call-ID の REGISTER も、期限の切れた登録先と同じ Call-ID で CSeq が大きくない REGISTER も、200 OK を受けます。HSS が受ける SAR は `REGISTRATION` の 2 つで、contact の id は新しくなります。`TestDeregisterAfterTheBindingExpiredGets481` は 481 と、そのとき HSS に Cx の要求が出ないことを確かめます。`TestProtectedRegisterAfterTheBindingExpiredIsRefused` は 500 を確かめます。どちらでも、期限の切れた記録は見回りのために残ります。

着信の宛先を探すときも、時刻で判断します。

[internal/kvstore/scscfstore/scscfstore.go](../../../internal/kvstore/scscfstore/scscfstore.go)

```go
func (s *Store) RegistrationOf(ctx context.Context, publicID string) (scscf.Registration, bool, error) {
	k := ims.PublicIdentityKey(publicID)
	target, ok, err := s.indexTarget(ctx, s.c.Key("impu", k))
	if err != nil || !ok {
		return scscf.Registration{}, false, err
	}
	r, ok, err := s.Registration(ctx, target)
	if err != nil || !ok || !s.c.Now().Before(r.Expires) || !slices.Contains(publicKeys(r.PublicIdentities), k) {
		return scscf.Registration{}, false, err
	}
	return r, true, nil
}
```

パブリックユーザ識別子から登録を引く `RegistrationOf` は、保存先の時計で `Expires` を過ぎた登録を、無いものとして返します。`internal/scscf/session_test.go` の `TestTerminatingCallAfterTheExpiryDoesNotGoToTheContact` は、見回りを 1 時間に 1 回にして、期限を過ぎたがまだ残っている登録の利用者に着信を送ります。結果は 480 で、要求は期限の切れた Contact へ届きません。

登録状態の購読を更新したあとの NOTIFY も、同じように時刻を確かめます（`internal/scscf/regevent.go` の `currentRegInfo`）。`internal/scscf/regevent_test.go` の `TestRegEventRefreshReportsTheBindingAsItIsThen` は、見回りを 1 時間に 1 回にして、P-CSCF の購読を登録の `Expires` の前とあとで更新します。前の更新では、NOTIFY は contact を `active` とし、残りの秒数を伝えます。あとの更新では、期限はまだ処理されていませんが、NOTIFY は contact を `terminated` の `expired` とし、購読を終わらせます。

購読が更新されないまま自分の期限を迎えたときの最後の NOTIFY も、同じ関数で時刻を確かめます。同じファイルの `TestRegEventSubscriptionThatExpiresAfterTheBindingReportsTheExpiry` は、登録の `Expires` を過ぎ、見回りがまだその期限を処理していないときに、購読の期限を処理させます。最後の NOTIFY は、contact を `terminated` の `expired` と伝えます。

登録の期限を処理する `registrationExpired` は、ロックを取ったあとで登録を読み直し、時刻をもう一度確かめます。`registration` を通さず、保存先から直接読みます。期限の切れた記録が要るのは、この処理だからです。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	reg, ok, err := s.store.Registration(ctx, privateID)
	if err != nil {
		return err
	}
	// Under the lock, the registration may have ended or been refreshed
	// since its expiry came up.
	if !ok || time.Now().Before(reg.Expires) {
		return nil
	}
```

期限のリースを取ってからロックを取るまでのあいだに、UE が登録を更新しているかもしれません。そのときは `Expires` が先に延びているので、何もしません。`internal/kvstore/scscfstore` の `TestARegistrationRefreshedBeforeItsExpiryIsHandled` は、期限のリースを取った台がロックを待っているあいだに、登録を 1 時間先まで延ばします。ロックを渡すと、SAR も NOTIFY も出ず、登録は延びたまま残ります。延ばさなければ、同じ時間のうちに SAR が出ます。期限が切れたあとの REGISTER で作り直した登録も、`Expires` が先にあります。`internal/scscf/registration_deadline_test.go` の `TestTheExpiryOfAReplacedBindingLeavesTheNewRegistration` は、期限のリースを取ってから利用者を登録し直し、そのあとでリースを取った期限を処理します。新しい登録は残り、HSS に TIMEOUT_DEREGISTRATION の SAR は届きません。

つまり、認証応答を受け付けるか、REGISTER が登録先を見つけるか、宛先にするか、NOTIFY でどう伝えるかは、記録に書いた時刻を、使う側がそのたびに確かめて決めます。見回りが受け持つのは、終わったことを HSS と購読者に伝えることと、記録を片付けることです。見回りが遅れても、正しくない応答が正しくなることはありません。遅れるのは、伝えることと片付けることだけです。

## 再認証が時間切れになったときの登録

すでに登録している利用者の認証が、時間切れで終わる場合を 1 つ選び、前後の状態を正確に追います。`internal/scscf/challenge_deadline_test.go` の `TestExpiredChallengeKeepsTheRegistration` の場合です。

1. 利用者は Call-ID A で登録しています。
2. UE が新しい Call-ID B で、認証応答を持たない REGISTER を送ります。S-CSCF にとっては、すでに登録している利用者の REGISTER です。S-CSCF は MAR を送り、401 を返します。認証の記録は Call-ID B と新しい nonce を持ちます。
3. UE の応答が、`Expires` を過ぎてから届きます。見回りはまだこの期限を処理していません。

| | 3 の前 | 3 のあと |
| --- | --- | --- |
| 登録の記録 | Contact、期限、Call-ID A と CSeq | 変わらない。期限も同じ |
| 認証の記録 | Call-ID B と 2 の nonce | 2 の記録は消え、`stale=true` の 401 で送った新しい nonce の記録になる |
| HSS | 登録済み | AUTHENTICATION_TIMEOUT の SAR を受け、登録済みのまま |
| UE が受けるもの | 2 の 401 | `stale=true` の新しい 401 |

試験が確かめているのは、3 の認証応答が 401 を受けることと、登録が残り、その期限が 3 の前と同じことです。HSS の扱いは TS 29.228 6.1.2.1 のとおりで、この実装の HSS も、登録済みの利用者の AUTHENTICATION_TIMEOUT では状態を変えません。登録は、UE が新しいチャレンジに認証応答を返して更新するか、自分の期限が来るまで、そのまま使えます。

応答がまったく来ない場合も、登録への影響は同じです。見回りが `regAwaitAuthExpired` で AUTHENTICATION_TIMEOUT の SAR を送り、HSS が応答してから認証の記録を消し、登録には触りません。誤った認証応答の場合は違います。S-CSCF は 403 を返し、AUTHENTICATION_FAILURE の SAR を送ります（TS 24.229 5.4.1.2.3B）。それでも登録は、期限が来るまで残ります。`internal/scscf/scscf_test.go` の `TestFailedReauthenticationKeepsTheRegistrationExpiry` は、誤った認証応答に 403 が返り、HSS が受ける SAR が `REGISTRATION`、AUTHENTICATION_FAILURE、TIMEOUT_DEREGISTRATION の順になることを確かめます。最後のものは、登録が自分の期限で終わったときの SAR です。

登録していない利用者では、時間切れのあとに HSS が S-CSCF の名前を消します。`internal/scscf/instances_test.go` の `TestAnotherInstanceNamesTheAssignedSCSCF` の「reg-await-auth at the other instance」の場合は、401 を返した台が止まり、別の台が期限を処理します。そのあとで HSS は、その利用者の S-CSCF を持っていません。

## 読む、比べる、書くを 1 つの手順にする

RFC 3261 10.3 は、1 つの REGISTER を不可分に処理するよう求めています。S-CSCF の 1 つの REGISTER は、次の順に進みます。登録の記録と認証の記録を読む。期限と順序を確かめる。HSS に MAR か SAR を送り、応答を待つ。記録を書く。200 OK を返し、購読者に NOTIFY を送る。TS 24.229 5.4.1.2.2A の手順 5 も、HSS への SAR を終えてから登録の情報を保存する順にしています。読んでから書くまでのあいだに、同じ利用者の別の要求や期限の処理が割り込むと、比較は古い値を相手にしたことになります。

この実装は、REGISTER の処理の最初に、利用者ごとのロックを取ります。

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	ctx := context.Background()
	unlock, err := s.users.Lock(ctx, privateID)
	if err != nil {
		s.lockFailed(st, err, log)
		return
	}
	defer unlock()
```

ロックの名前はプライベートユーザ識別子です。登録の記録も認証の記録も、同じプライベートユーザ識別子で引きます。期限の処理（`regAwaitAuthExpired`、`registrationExpired`）、HSS からの RTR と PPR の処理、reg イベントの SUBSCRIBE と購読の期限の処理（`internal/scscf/regevent.go`）も、同じロックを取ります。

ロックの実体は、構成で変わります。状態をプロセスに置く S-CSCF は、プロセスの中のロック（`ims.UserLocks`）を使います。状態を共有の保存先に置く S-CSCF は、保存先の中のロック（`internal/kvstore/kvlock`）を使います。どちらも同じ `ims.UserLocker` のインタフェースなので、S-CSCF のコードは同じです。

![利用者 A の REGISTER が A のロックを持ち、A の SUBSCRIBE はそれを待つ。利用者 B の REGISTER は B のロックを持ち、A を待たない](figures/00-go.locks.b.svg)

図は、利用者ごとのロックの考え方を描いた模式図です。同じ利用者の 2 つ目の要求は 1 つ目が終わるのを待ち、別の利用者の要求は待ちません。保存先の中のロックでも形は同じで、待つ要求が別の台にあっても同じように待ちます。

保存先の中のロックは、保存先の 1 つの項目です。無いときにだけ書き、リースの長さの生存時間を付けます。

[internal/kvstore/kvlock/kvlock.go](../../../internal/kvstore/kvlock/kvlock.go)

```go
		started := time.Now()
		try, cancel := context.WithTimeout(ctx, l.timeout)
		version, err := l.kv.CompareAndSwap(try, key, "", value, l.lease)
		cancel()
		if err == nil {
			return version, nil
```

`CompareAndSwap` の版に空の文字列を渡すのは、「項目が無いときだけ書く」という意味です。書けた版が、ロックを持っている印です。ほかの台が持っていれば書けないので、少し待って試し直します。待つ時間の上限を 5 ミリ秒から倍にしていき（100 ミリ秒まで）、毎回、上限の半分から上限までのあいだで乱数を引き、その時間だけ待ちます。同じときにロックを待ち始めた複数の台が、同じ瞬間に試し直さないためです。放すときは、その版のときだけ消します。

[internal/kvstore/kvlock/kvlock.go](../../../internal/kvstore/kvlock/kvlock.go)

```go
func (l *Locker) release(key, version string) {
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()
	switch err := l.kv.CompareAndDelete(ctx, key, version); {
	case err == nil:
	case errors.Is(err, kvstore.ErrConflict):
		l.log.Warn("user lock released after its lease ran out; another instance may have handled the user meanwhile",
			"key", key, "lease", l.lease.String())
	default:
		l.log.Warn("user lock not released; it ends with its lease", "key", key, "lease", l.lease.String(),
			"error", err.Error())
	}
}
```

### このロックが保証すること

- 同じ利用者のロックを持つ台は、どの時点でも 1 つです。ただし、持ち主がリースの中で仕事を終えるかぎりです。`internal/kvstore/kvlock` の `TestMutualExclusion` は、4 つの台でそれぞれ 3 つずつ動く処理が、ロックの中で同じ数を 20 回ずつ足し、足し損ねが無いことを確かめます。
- 止まった持ち主は、ほかの台をリースの長さまでしか待たせません。リースのあとで動き出した持ち主が放しても、そのあいだに次の台が取ったロックは消えません。版が違うからです。`TestStoppedHolder` がこの 2 つを確かめます。
- ほかの利用者は待ちません。`TestOnlyOneInstanceHoldsTheLock` は、ある利用者のロックが持たれているあいだも、別の利用者のロックと、別の役割が取る同じ利用者のロックはすぐに取れることを確かめます。`internal/scscf` の `TestUsersDoNotWaitForEachOther` は、1 人の利用者の MAR への応答が止まっているあいだも、別の利用者の REGISTER に応答が返ることを確かめます。
- ロックを取れなければ、先へ進みません。S-CSCF は 500 を返します。ほかの台がその利用者を処理しているかもしれないからです。`TestRegisterWhenTheLockFails` が確かめます。

### このロックが保証しないこと

リースは延ばしません。持ち主は 15 秒の中で仕事を終える前提です。S-CSCF がロックの中でする仕事は、Diameter の応答を待つのが多くても 2 回（1 回は最大 5 秒）、保存先の操作が数回（1 回は最大 1 秒）、それに NOTIFY の送信です。2 回になるのは、期限を過ぎた応答に AUTHENTICATION_TIMEOUT の SAR を送り、続けて新しいチャレンジの MAR か、解除や再登録の SAR を送る場合です。NOTIFY は応答を待ちませんが、宛先を DNS で探し、TCP の接続を開く時間がかかり、それを区切るタイマーはありません。

そのうえ、フェンシングがありません。コードはこれを簡略化として書いています。

[internal/kvstore/kvlock/kvlock.go](../../../internal/kvstore/kvlock/kvlock.go)

```go
// SIMPLIFIED: the writes under the lock carry no fencing token:
// a holder that stops for longer than the lease and then goes on may
// overwrite what the next holder wrote. Fencing would make the version
// of the lock a condition of every write of the role's Store, which the
// Store of no role takes; the lease is longer than the longest work under the lock.
```

起こりうる順序を、説明のための例で書きます。台 X が利用者のロックを取り、CSeq 5 の再登録を比べて SAR を送ったあとで、台 X のプロセスが 15 秒より長く止まります。リースが切れます。応答を受けない UE は、新しい REGISTER で登録し直します。台 Y がロックを取り、それを受け付けて、より大きい CSeq の登録を書きます。動き出した台 X は、CSeq 5 の登録をその上に書きます。保存した CSeq は 5 に戻り、期限と Contact も CSeq 5 のときのものになります。次に比べる相手は、いちばん新しい要求の値ではなくなります。台 X は、放すときに自分の版でなければ消さないので、台 Y のロックは消しません。それでも、書いたものは戻せません。この順序を起こす試験はありません。コードとコメントから読み取れる限界です。

## 方法を比べる

ここまでの仕組みは、標準が決めていない部分での選択です。以下の方法はどれも標準の中のもので、守れる性質の範囲が方法ごとに違います。標準のタイマーと合わない方法は、比べる選択肢に入れません。保存先に記録が残っているあいだは認証応答を受け付ける、という方法がそれに当たります。受け付ける期限が見回りの動く時刻で変わり、TS 24.229 のタイマーとも、IMS-AKA で使う仮のセキュリティアソシエーションの寿命とも合わなくなるからです（「受け付ける期限と、記録を残す期限」の節）。

### 期限をどこに持つか

| 方法 | 受け付ける期限を決めるもの | 期限を持つ台が止まったとき | 合う条件 |
| --- | --- | --- | --- |
| プロセスのタイマーで持つ | そのプロセスのタイマー | タイマーは台と一緒に消える。記録を共有していても、ほかの台はその期限が来たことを知らない | 台が 1 つで、止まったときの登録し直しを受け入れる構成 |
| 保存先に時刻を書き、使う側がそのたびに確かめる（この実装） | 記録に書いた `Expires` | 期限のリースが切れたあとで、ほかの台がリースを取り直して処理する | どの台にも同じ利用者の要求が届きうる構成 |

この実装は、状態をプロセスに置く構成でも、時刻を記録に書いて見回りで処理します。プロセスの中の Store も、保存先の Store と同じように期限のリースを取って渡します。

### 知らせることと、記録を消すことの順

| 順 | 途中で台が止まったとき | 合う知らせ | この実装で使うもの |
| --- | --- | --- | --- |
| 送ってから消す | 記録が残るので、期限のリースを取り直した台が送り直す。相手には 2 回届くことがある | 2 回受けても同じ状態になる知らせ | 時間切れと期限切れの SAR |
| 消してから送る | 送れなかった知らせは失われる。2 回は届かない | 2 回届いてはいけない知らせ | 期限切れの NOTIFY。期限を過ぎた認証応答のときの SAR |

期限を過ぎた認証応答の SAR を消してから送るのは、2 回届いてはいけないからではありません。多くの場合、続く MAR が HSS の状態を決め直すので、送り直す必要が無いからです。MAR も SAR も続かない REGISTER では、届かなかった SAR は送り直されません。

### 読む、比べる、書くを 1 つの手順にする方法

利用者ごとのロックのほかにも、同じ性質を守る方法があります。

| 方法 | 1 つの手順にできるもの | 要るもの | 失うもの、残る限界 | 合う条件 |
| --- | --- | --- | --- | --- |
| 利用者ごとのロックを共有の保存先に置く（この実装） | 読む、比べる、SAR、書く、NOTIFY のすべて | 取るときと放すときに、保存先への往復が 1 回ずつ。待つ台の試し直し | フェンシングが無いので、リースを過ぎた持ち主の書き込みは止められない。保存先が止まると、どの利用者も処理できない | どの台にも同じ利用者の要求が届きうる構成。仕事の時間がリースに十分に収まる |
| 保存先の中で比べて書く（版を条件にした書き込み） | 記録の書き込みだけ | 版を返す読み出しと、版を条件にした書き込みを持つ Store | SAR は書く前に送るので（TS 24.229 5.4.1.2.2A の手順 5）、書き込みに負けた台も HSS に知らせたあとになる。NOTIFY の順序も守れない | 外へ知らせることが無いか、知らせることを何度しても同じ結果になる処理 |
| 利用者を 1 つの台に寄せる | プロセスの中のロックで、すべて | 利用者のどの要求も、その期限も、HSS からの要求も、同じ台に届く経路 | その台が止まると、状態が共有されていなければ利用者は登録し直す | 台が 1 つの構成。網が利用者ごとに台を決めていて、止まったときの登録し直しを受け入れる構成 |
| ロックに、版を条件にした書き込みを追加する（フェンシング） | ロックと同じ。加えて、リースを過ぎた持ち主の書き込みを断る | 役割の Store へ書き込むたびに、ロックの版を条件にすること | リースを過ぎた持ち主が送った SAR や NOTIFY は、遅れて出ていく | 持ち主が長く止まることを考えに入れる構成 |

プロセスの中のロックは、3 つ目の方法の特別な形です。Compose の構成のように台が 1 つなら、すべての要求がその台に届くので、それで足ります。この実装は、どの台にも要求が届きうる構成を前提にし、1 つ目を選んでいます。4 つ目は作っていません。どの役割の Store も、版を条件にした書き込みを受け付けないからです。

### ロックの範囲

| ロックの範囲 | 起きること |
| --- | --- |
| 役割全体で 1 つ | 正しさは保てるが、1 人の利用者に要る Cx の往復（最大 5 秒）が、すべての利用者を待たせる。利用者が増えるほど、待ちが伸びる。 |
| Call-ID ごと、Contact ごと | 認証の記録はプライベートユーザ識別子ごとに 1 つで、待っているあいだの最初の REGISTER は、別の Call-ID で届いても、それを置き換える。別の Contact の登録は、古い Contact を置き換える。期限の処理は Call-ID を持たない。どれも同じ利用者の記録を、別々のロックの下で読み書きすることになる。 |
| 書くときだけ取る | 読んで比べてから書くまでのあいだに、別の台が記録を変えられる。比べた値は、書くときにはもう古いかもしれない。RFC 3261 10.3 が求める不可分の処理にならない。 |

ロックの範囲は、1 つの手順が読み書きする記録の範囲と同じにします。この実装では、それがプライベートユーザ識別子です。

## この実装の判断と限界

- 順序の古い要求には 500 を返し、何も変えません。順序を比べるのは、同じ Call-ID で、保存した Contact と同じ Contact の要求と、Contact が `*` の解除だけです。
- 認証応答を受け付けるか、REGISTER が登録先を見つけるか、着信の宛先にするか、NOTIFY でどう伝えるかは、使う側が記録の時刻で確かめます。見回りは知らせることと片付けることだけを受け持ち、遅れても応答は変わりません。
- 時間切れと期限切れの SAR は、HSS が応答するまで、期限のリースのたびに送り直します。上限は記録の `KeepUntil` です。最後の試みでも HSS が応答しなければ、S-CSCF は自分で登録を消します。そのときは、HSS がこの S-CSCF で登録したままの利用者を持ち続けることがあります。
- 期限切れの NOTIFY は、購読を消してから送ります。2 回は届きませんが、送れなかった NOTIFY は送り直しません。
- 期限を過ぎた認証応答では、AUTHENTICATION_TIMEOUT の SAR を 1 回だけ送り、その結果を読みません。その REGISTER が MAR も SAR も送らずに終わり、SAR が HSS に届かなかったときは、登録していない利用者の S-CSCF の名前と認証中の印が HSS に残ります。
- 利用者ごとのロックは、リースを延ばさず、フェンシングもありません。リースより長く止まった持ち主の書き込みは止められません。ロックの中で送る NOTIFY を区切るタイマーもありません。
- 共有の保存先が止まるとロックを取れないので、どの利用者の REGISTER も 500 を受けます。
- Compose の構成が動かす S-CSCF は 1 台です。複数の台の動きは、Go の試験が 1 つの保存先の上で 2 つの台を動かして確かめた範囲です。

## 試験で確かめていること

この章の説明は、次のコードと試験に照らして確かめたものです。試験は、どれもこのリポジトリの Go の試験として通ることを確かめています。`internal/kvstore` の試験は、プロセスの中の保存先で動かしています。Valkey のサーバーでの実行は、環境変数 `KVSTORE_VALKEY_ADDR` があるときだけ行われ、この章を書くときには行っていません。

- `internal/scscf/scscf_test.go` の `TestRegisterOutOfOrderLeavesTheBindingAlone`。同じ Call-ID で CSeq が大きくない解除、更新、`*` の解除が 500 を受け、登録と期限が変わらず、HSS に SAR が届かないこと。別の Call-ID の更新と、それより大きい CSeq の解除が通ること。
- `internal/sip/stack_test.go` の `TestServerTransactionAbsorbsRetransmissions`。サーバーのトランザクションが再送を捨て、最後の応答を送り直すこと。
- `internal/scscf/challenge_deadline_test.go` の `TestRegistrationRejectsExpiredChallengeBeforeSweep`、`TestExpiredChallengeKeepsTheRegistration`、`TestIMSAKARejectsExpiredChallengeBeforeSweep`。期限を過ぎた認証応答を受け付けないこと、登録を残すこと、そのあとで古い期限を処理しても HSS に時間切れを 2 回は伝えないこと。
- `internal/kvstore/scscfstore` の `TestAChallengePastItsExpiresIsNotAnswered` と `TestARegistrationRefreshedBeforeItsExpiryIsHandled`。Valkey に置く Store の実装でも、期限を過ぎた認証応答を受け付けないこと。期限のリースを取った台が、更新された登録を終わらせないこと。
- `internal/scscf/session_test.go` の `TestTerminatingCallAfterTheExpiryDoesNotGoToTheContact`。期限を過ぎた登録の Contact に着信を送らないこと。
- `internal/scscf/regevent_test.go` の `TestRegEventRefreshReportsTheBindingAsItIsThen` と `TestRegEventSubscriptionThatExpiresAfterTheBindingReportsTheExpiry`。購読の更新のあとの NOTIFY が、期限の前は contact を `active` とし、期限のあとは `terminated` の `expired` として購読を終わらせること。登録の期限のあと、見回りの前に購読の期限が来たときも、最後の NOTIFY が contact を `terminated` の `expired` とすること。
- `internal/scscf/registration_deadline_test.go` の `TestRegisterAfterTheBindingExpiredStartsAfresh`、`TestDeregisterAfterTheBindingExpiredGets481`、`TestProtectedRegisterAfterTheBindingExpiredIsRefused`、`TestTheExpiryOfAReplacedBindingLeavesTheNewRegistration`。登録の期限が切れたあとの REGISTER が登録先を見つけず、新しい登録を作るか、481 か 500 を受けること。そのあとで処理する期限が、新しい登録を残すこと。
- `internal/scscf/scscf_test.go` の `TestRegAwaitAuthExpiry`、`TestTheSAROfAnAuthenticationTimeoutIsSentAgain`、`TestTheSAROfAnAuthenticationTimeoutAfterARefusal`、`TestTheSAROfAnAuthenticationTimeoutStopsWithTheChallenge`、`TestFailedReauthenticationKeepsTheRegistrationExpiry`、`TestUsersDoNotWaitForEachOther`。認証応答の来ないチャレンジに AUTHENTICATION_TIMEOUT の SAR が出ること。HSS が応答しないときと DIAMETER_UNABLE_TO_COMPLY を返したときは SAR を送り直し、ほかの応答のあとと、保存先が記録を忘れたあとは送らないこと。誤った認証応答のあとも登録が期限まで残ること。利用者どうしが待たないこと。
- `internal/scscf/scscf_test.go` の `TestTheSAROfATimeoutDeregistrationIsSentAgain`、`TestARegistrationWhoseExpiryTheHSSHasNotHeardIsNoBinding`、`TestAnotherSCSCFTookTheUserOver`、`internal/scscf/registration_deadline_test.go` の `TestAnExpiryHandledAgainLeavesANewRegistration`、`internal/kvstore/scscfstore` の `TestAnExpiryWhoseClaimRunsOutWhileItIsHandled`。HSS が応答するまで TIMEOUT_DEREGISTRATION の SAR を送り直すこと。そのあいだ期限の切れた登録は保存先に残るが、登録先ではないこと。購読者に NOTIFY が 1 つだけ届くこと。送り直した SAR が、新しい登録も、ほかの S-CSCF への割り当ても消さないこと。
- `internal/scscf/scscf_test.go` の `TestTheSAROfATimeoutDeregistrationStopsAtTheKeepUntil`、`internal/scscf/registration_deadline_test.go` の `TestTheLastAttemptOfAnExpiryRemovesTheRegistration`、`internal/kvstore/scscfstore` の `TestAnExpiryTheHSSNeverAnswersEndsAtItsKeepUntil`、`internal/kvstore/storetest` の `RegistrationUntilItsKeepUntil`。TIMEOUT_DEREGISTRATION の SAR の送り直しが登録の `KeepUntil` で止まり、登録が保存先から消え、期限に処理を終えた印が付くこと。
- `internal/scscf/instances_test.go` の `TestAnotherInstanceNamesTheAssignedSCSCF`。別の台が期限を処理したあと、HSS が S-CSCF の名前を持たないこと。
- `internal/scscf/storefailure_test.go` の `TestRegisterWhenTheLockFails` と `TestMemoryStoreForgetsAChallengePastItsKeepUntil`。ロックを取れない REGISTER が 500 を受けること。プロセスの中の Store が、`KeepUntil` を過ぎた記録を読んだときに捨てること。
- `internal/kvstore/kvlock/kvlock_test.go` の `TestOnlyOneInstanceHoldsTheLock`、`TestMutualExclusion`、`TestStoppedHolder`。

フェンシングが無いことの影響は、コードとそのコメントから読み取ったもので、試験で起こしたものではありません。期限を過ぎた認証応答のあとで MAR を送らずに終わる道も、`register`、`reregister`、`deregister` のコードから読み取ったものです。図のうち、登録の比較の図は説明のための例で、ロックの図はロックの考え方の模式図です。どちらもキャプチャではありません。

## 手順書とスライドで見る

認証のチャレンジと認証応答、reg-await-auth の扱いをキャプチャで見たいときは、手順書の [S-CSCF が UE に認証を求める](../../guide/ja/registration.md#6-s-cscf-が-ue-に認証を求める401) と [UE がチャレンジに認証応答を返す](../../guide/ja/registration.md#7-ue-がチャレンジに認証応答を返す) に手順があります。状態を共有の保存先に置く構成は、手順書の [利用者の状態をノードの外の保存先に置く](../../guide/ja/README.md#利用者の状態をノードの外の保存先に置く) で起動できます。試験は、たとえば `go test ./internal/scscf -run 'TestRegistrationRejectsExpiredChallengeBeforeSweep|TestExpiredChallengeKeepsTheRegistration'` で動かせます。

次の章では、状態を共有したときに、何を引き継げて、何を引き継げないかを見ます。[複数台と障害で引き継ぐもの](design-shared-state.md)
