# 携帯のアクセスと、別の事業者の網

携帯電話が IMS を使うときも、登録と通話の形は変わりません。REGISTER を 2 回送って登録し、INVITE で相手を呼びます。変わるのは、その手前と下にあるものです。端末はまず携帯のアクセス網につながり、そこで P-CSCF のアドレスを受け取ります。パスワードの代わりに SIM の鍵で網と互いを確かめ、P-CSCF とのあいだに保護された経路を取り決めます。通話の音声には、網が音声専用のベアラ（bearer）を用意し、それがそろうまで相手の電話は鳴りません。

通話の相手が別の事業者の利用者なら、信号と音声は 2 つの網の境界を通ります。境界の IBCF と TrGW は、事業者どうしの取り決めに従って、通してよいものを絞り、自網の中の構成を隠します。

この章は、携帯のアクセスが加えるものを、この構成のノードと信号で全体として見ます。接続と登録の順序、IMS-AKA の相互認証、ベアラの考え方は、入門の [網への接続と IMS への登録](connect-then-register.md)、[初回登録](first-registration.md)、[端末から着信先までの経路](network-layers.md) で説明しました。どの条件がどの判断を変えるかと、判断するコードは [VoLTE の登録と通話](volte.md) で追います。別の事業者の網が加えるものは、最後の節で全体の形だけを示し、境界の責務と判断は [網間接続](interconnect.md) で追います。

## 携帯のアクセスが加えるもの

ここまでの章の端末は、SIM カードの無いソフトフォンでした。P-CSCF のアドレスは設定で与えられ、SIP Digest とパスワードで認証し、音声には G.711（PCMU）を使います。VoLTE の端末（GSMA IR.92）は、次の点で違います。

| | ソフトフォン（SIP Digest、PCMU） | VoLTE の端末 |
| --- | --- | --- |
| アクセス網 | 無い。P-CSCF は設定で与える | EPC に attach する。P-CSCF は網が教える |
| 認証 | SIP Digest とパスワード | IMS-AKA と、P-CSCF とのセキュリティの合意。パスワードは無い |
| 資源 | 考えない | P-CSCF が Rx で PCRF に求める |
| 呼び出し | 183 のあとすぐ | 両側の bearer がそろってから |
| 音声 | PCMU の RTP | AMR-WB、RTCP、telephone-event |
| 切断 | 端末の BYE だけ | 網が bearer を失うと P-CSCF が切る |
| 識別子 | 設定で与え、登録したものを使う | IMSI から作る。登録に使ったものは網が規制する |

すべて左の列のままだと、音声のベアラができる前に着信側が鳴り、出ても何も聞こえないことがあります。右の列の多くは、それを防ぐためのものです。

![VoLTE の構成のノードの地図。VoLTE が加えるのは 2 台の VoLTE の端末と EPC スタブと PCRF で、P-CSCF から先はこれまでと同じ I-CSCF、S-CSCF、HSS、MMTel AS が並ぶ](figures/09-volte.nodes.added.svg)

この構成でアクセス網の代わりをするのは、EPC スタブ（役割 `epc`）です。本物の網では PDN GW と PCRF は別のノードで、そのあいだに Gx がありますが、スタブは 1 つのノードの中で両方を受け持ちます。無線も NAS の符号化もありません。メッセージの名前と項目は仕様のとおりで、端末とは HTTP の上の JSON でやり取りします。ソフトフォンはこれまでどおり動きます。スタブを通らない端末は PCRF が知らないので、P-CSCF はその端末をポリシー制御なしで扱います。

### attach で P-CSCF のアドレスを受け取る

VoLTE の端末は、登録の前にアクセス網に attach します。網は、端末の IP アドレスと、SIP を運ぶ default bearer と、P-CSCF のアドレスを渡します。P-CSCF のアドレスは、attach の応答のプロトコル設定オプション（PCO）に入っています。端末はそのアドレスの標準のポート 5060 番に、最初の REGISTER を送ります。スタブが返すメッセージの型は [この実装における 3 と 4](connect-then-register.md#この実装における-3-と-4) にあります。

### パスワードの代わりに USIM の鍵で確かめ合う

登録は、ソフトフォンと同じく REGISTER を 2 回送る形です。違いはチャレンジと認証応答の中身です。網の HSS は、USIM と同じ鍵から、1 回だけ使う認証ベクトルを計算します。端末は、認証応答を返す前に、チャレンジの中の値で網が同じ鍵を知っていることを確かめます。ソフトフォンの SIP Digest でも、この実装の UE は 200 OK の `rspauth` で網を確かめますが、IMS-AKA では網の確認がチャレンジの時点で済み、同じ計算から P-CSCF との保護の鍵もできます。この方式を IMS-AKA と呼びます。どちらの方向の認証がいつ起き、何を比べるかは、[網と端末の相互認証](first-registration.md#網と端末の相互認証) で説明しました。

### P-CSCF とのあいだのセキュリティアソシエーション

1 回目の REGISTER と 401 のあいだで、端末と P-CSCF はセキュリティアソシエーションを取り決めます（sec-agree）。2 回目の REGISTER からは、端末と P-CSCF の保護ポートどうしを使います。

![2 回目の REGISTER が、端末の保護サーバーポート 5062 番から P-CSCF の保護サーバーポート 5064 番へ送られる](figures/09-volte.answer.respond.svg)

標準では、この経路を IPsec の ESP で保護します。この構成は既定では、アソシエーションを取り決めて保護ポートを使うところまでを行い、ESP はかけません。キャプチャで VoLTE の端末の SIP も読めるようにするためです。別の構成（`deploy/esp`）では、暗号化を null にした ESP をかけ、完全性を保護したまま中身を読めるようにします。その上に `deploy/esp/encryption.yaml` を重ねると、P-CSCF の方針で AES-CBC の暗号化もかかり、キャプチャを読むには P-CSCF が書き出す鍵が要ります。

### 音声の bearer と Rx

通話では、P-CSCF が SDP の answer から、どのアドレスのあいだにどれだけの帯域が要るかを組み立て、Rx で PCRF に求めます。P-CSCF は、ポリシーと課金の制御のアプリケーション機能（AF）で、アクセス網が何を運ぶかは PCRF が決めます。PCRF が許可すると、アクセス網は端末ごとに音声の dedicated bearer を作ります。IMS が何を運ぶかを把握し、パケットコアがどう運ぶかを担う分担は、[ベアラは品質を区別する単位](network-layers.md#ベアラは品質を区別する単位) で説明しました。

![着信側と発信側の P-CSCF の AAR に PCRF が応答し、スタブが端末ごとに音声の bearer を作る](figures/09-volte.media.forward.svg)

着信側の端末は、両方の端末の bearer がそろうまで呼び出しを始めません。このしくみをプリコンディションと呼びます。発信側は、自分の bearer ができたことを UPDATE で伝えます。

### 網の側から通話が終わることもある

ソフトフォンの通話は、端末の BYE でだけ終わりました。VoLTE では、無線が切れたときのように網が音声の bearer を失うと、PCRF が P-CSCF に知らせ、P-CSCF が網の側から BYE を送って通話を終えます。

## 別の事業者の網が加えるもの

通話の相手が別の事業者の利用者だとします。2 つの網は、それぞれの境界のノードだけでつながります。

![網 A と網 B のノードの地図。網のあいだにつながるのは、両方の網の IBCF、TrGW、DEA だけ](figures/10-interconnect.networks.border.svg)

IBCF は SIP を、TrGW はメディアを、Diameter Edge Agent（DEA）は網のあいだのショートメッセージの Diameter を受け持ちます。番号が相手網のものだと分かると、S-CSCF は要求を自網の IBCF へ送ります。IBCF は届いた要求を相手網への自分の要求として作り直し、事業者どうしの取り決めを当て、メディアを自網の TrGW に通します。その結果、相手網に見えるのは、利用者の番号とドメインと、境界のノードの外側の名前とアドレスだけです。取り決めが食い違えば IBCF が応答で断り、取り決めを結んでいない送り手には何も応答しません。境界のノードのそれぞれの責務と、どの条件で何を断るかは、[網間接続](interconnect.md#境界が受け持つ責務) が境界の責務から順に追います。

## 5GC の部品について

このリポジトリには、5GC のアクセス網のスタブ（`internal/fivegc`）と、P-CSCF が 5GC の PCF と N5 で話すための部品（`internal/n5`）もあります。これらは部品で、どのノードも動かしません。この本が扱う携帯のアクセスは EPC で、5GC の上の通話（VoNR）は扱いません。

P-CSCF は、ポリシー制御を `PolicyControl` という境界の後ろに置いています。端末も、アクセス網を `AccessNetwork` という境界の後ろに置いています。Rx と EPC スタブは、その後ろにある実装の 1 つです。5GC でも、SIP の信号は 5QI 5 の QoS フローを、音声は 5QI 1 の QoS フローを使います。EPS の QCI 5 と QCI 1 と同じ考え方です。

## 試験で確かめていること

この章の説明は、次の試験に照らして確かめたものです。どの試験も、このリポジトリの Go の試験として通ることを確かめています。

- `internal/ue/volte_epc_test.go` の `TestVoLTECallOverTheEPCStub`。2 台の端末が EPC スタブに attach し、P-CSCF が両側のメディアの許可を PCRF に求め、スタブが端末ごとに音声の bearer を作り、着信側が両方の資源がそろってから呼び出すことを確かめています。
- `internal/ue/volte_epc_test.go` の `TestNetworkEndsTheCallWhenItTakesTheBearer`。網が音声の bearer を解放すると、P-CSCF が両側に BYE を送って通話を終えることを確かめています。
- `internal/ue/aka_ims_test.go` の `TestIMSAKAThroughTheWholeIMS`。IMS-AKA で登録した端末が、保護サーバーポートを通して通話とショートメッセージを送ることを確かめています。
- `internal/ibcf/network_test.go` の `TestCallAcrossTheBorder`。境界を越える通話で、どちらの網にも相手網の中を指すものが届かず、各側の SDP が自網の TrGW を指すことを確かめています。
- `internal/ibcf/network_test.go` の `TestMismatchedProfiles` と `TestRequestFromNoPeerIsDiscarded`。食い違った取り決めで IBCF が 405、488、404 で断ること、取り決めの外の送り手には何も返さないことを確かめています。

図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。

## 手順書とスライドで見る

VoLTE の端末の登録と通話は、手順書の [VoLTE の呼の流れ](../../guide/ja/volte.md#動かしてみる) で、2 つの網のあいだの通話とショートメッセージは [IMS 網どうしを相互接続する](../../guide/ja/interconnect.md#動かす) で動かせます。スライドでは、[VoLTE のデッキ](../../../slides/decks/ja/09-volte.md) と [網間接続のデッキ](../../../slides/decks/ja/10-interconnect.md) が、同じ流れを 1 段階ずつ見せます。
