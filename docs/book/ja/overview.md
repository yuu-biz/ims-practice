# IMS が受け持つ仕事

この章は、このあとの章を読むときに引く、この構成の地図です。どのノードが何を受け持ち、何を保持するか、登録と通話でどのノードを通るか、ノードがどの参照点とプロトコルでつながるか、役割をどう選ぶか、コードがどこにあるかをまとめます。

電話の 4 つの機能と、信号と音声の経路が異なることは [電話をかけると網の中で何が起きるのか](phone-call.md) で、無線アクセス、パケットコア、IMS の分担と IMS の主要な装置は [端末から着信先までの経路](network-layers.md) で説明しました。登録と通話の流れそのものは [初回登録](first-registration.md) と [通話の確立から終了まで](first-call.md) にあります。この章では、その流れに、この構成のノード、参照点、プロトコル、設定を重ねて整理します。

## この章で扱う構成

例は `deploy/compose` の構成です。役割ごとに 1 台のノードが、1 つの Docker のネットワークに並びます。UE は SIM カードの無いソフトフォン型で、SIP Digest で登録し、G.711 で通話します。加入者 1 の UE（UE 1、`tel:+1-202-555-0101`）が登録し、加入者 2 の UE（UE 2、`tel:+1-202-555-0102`）に電話をかけます。UE 2 も同じように登録しています。

条項番号は、登録と通話の手順書と同じ TS 24.229 V18.11.0 のものです。MRF（音声ガイダンスや会議の音声を網の中で作るノード）の役目を定める TS 23.228 4.7 は、MRF の手順書と同じ V20.1.0 のものです。

## ノードと、それぞれの仕事

![この構成のノードを升目に並べた地図。IMS のノードに加えて、IMS の外にある UE、EPC スタブ、SC も並ぶ。P-CSCF、I-CSCF、S-CSCF、HSS を濃く描き、UE、EPC スタブ、メディア中継ノード、アプリケーションサーバー、SC、MRF をまわりに薄く描く](figures/02-network.jobs.core.svg)

図は、この構成の IMS のノードと、IMS とやり取りする周りのノード（UE、EPC スタブ、SMS の網の SC）を、役目ごとに並べたものです。濃く描いた 4 つが、登録と、この網の中で行う通話のどれにもかかわるノードです。

| ノード | 仕事 | 保持するもの |
| --- | --- | --- |
| P-CSCF | 端末から見て最初の SIP の中継点。端末の要求はどれもここから入り、端末への要求もここから出る | 担当する UE ごとの IP の対応付けと Service-Route、登録の完了後（最初の登録の 200 OK のあと）に始める、その UE の登録の状態への購読（TS 24.229 5.2.3） |
| I-CSCF | ホーム網の入口。この利用者を担当する S-CSCF を HSS に尋ね、そこへ要求を送る | 利用者の状態は持たない |
| S-CSCF | 認証し、登録を保持する。iFC（初期フィルタ条件）を評価して、要求をアプリケーションサーバーに通す | 登録（Contact、Path、有効期限、ユーザープロファイル） |
| HSS | 加入者のデータを持つ | 識別子、認証の鍵、iFC、サービスの設定、担当の S-CSCF |
| アプリケーションサーバー | 通話を変える。MMTel AS は転送や規制を、IP-SM-GW はショートメッセージを受け持つ | MMTel AS は呼を、IP-SM-GW は配達の途中のショートメッセージを持つ |
| MRF（MRFC と MRFP） | 網が自分で音声を作る。音声ガイダンスと呼び出し音を流し、会議の音声を混ぜる | MRFC は会議ごとに使う MRFP のコンテキストを、MRFP は音声を流し混ぜるコンテキストを持つ |
| メディア中継ノード（IMS-AGW） | 通話の RTP を中継する。P-CSCF が制御する | 通話ごとのコンテキスト |
| EPC スタブ | VoLTE の UE にアドレスと P-CSCF を渡し、通話ごとにメディアを許可する。PCRF を含む | 接続した UE とベアラ|

このほかに、ショートメッセージを預かって配達する SC（SMS のサービスセンタ）、ほかの事業者の網との境界で SIP を中継する IBCF と、音声の RTP を中継する TrGW、ノードを探す DNS があります。SC は IMS ではなく SMS の網のノードで、IP-SM-GW が Diameter でつながります。2 つの網をつなぐ構成では、網のあいだの Diameter を中継する DEA も境界に加わります（[網間接続](interconnect.md)）。

CSCF は登録とセッションの信号を制御し、音声のパケットは運びません。通話の中身を変えるのはアプリケーションサーバーで、自分でメディアを作るのは MRF です（TS 23.228 4.7）。

ラボ、OAM（運用と保守）のサーバー、キャプチャ用のコンテナも同じネットワークにいますが、IMS の一部ではありません。どの通話も、これらの応答を待ちません。ラボとキャプチャは [信号を観測する](observing.md) で扱います。

## 1 回の登録で決まること

![UE から見ると REGISTER、401、REGISTER、200 OK の往復。網の中では I-CSCF が HSS に 2 回 UAR を送り、S-CSCF が MAR と SAR を 1 回ずつ送る](figures/04-registration.overview.done.svg)

UE が知っている網のアドレスは、P-CSCF のものだけです。ソフトフォンは設定で持ち、VoLTE の UE は接続のときにアクセス網から受け取ります。この構成では、REGISTER は次のノードを通ります。登録が済むと、UE と、網の中の P-CSCF、S-CSCF、HSS が、それぞれ別のものを保持します。I-CSCF は利用者ごとの状態を長く持ちません。

| ノード | 登録で行うこと | 登録のあとに保持するもの |
| --- | --- | --- |
| UE | REGISTER を P-CSCF に送る。401 のチャレンジを受けて、認証応答を入れた 2 回目の REGISTER を送る | 登録の有効期限と、自分の要求の経路（Service-Route） |
| P-CSCF | REGISTER の宛先のドメインから、DNS でホーム網の I-CSCF を探して送る | UE ごとの IP の対応付けと Service-Route、200 OK のあとに始めた、その UE の登録の状態への購読 |
| I-CSCF | 担当の S-CSCF を HSS に UAR で尋ねる。最初の登録ではまだ担当がおらず、HSS が返す必要な能力を持つ S-CSCF を選ぶ。2 回目の REGISTER でももう一度尋ね、同じ S-CSCF に送る | 利用者ごとの状態を長く持たない |
| S-CSCF | 認証に使う情報を HSS に MAR で求め、401 でチャレンジを返す。認証応答を確かめ、SAR で HSS に登録を知らせてユーザープロファイルを受け取る。登録先を保存して 200 OK を返す | UE の登録先（Contact）、UE に届く要求の経路（Path）、有効期限、ユーザープロファイル |
| HSS | UAR、MAR、SAR に応答する | 担当の S-CSCF |

表には、保持するもののうち主なものだけを挙げました。この構成のヘッダと値は [登録で決まる 3 つのこと](registration.md) で追います。なぜ REGISTER が 2 回なのかは [REGISTER が 2 回送られる理由](registration-two-registers.md) で、2 つの経路の使い分けは [Path と Service-Route の使い分け](registration-routes.md) で説明します。

## 1 回の通話の信号が通るノード

![INVITE は UE 1 から P-CSCF を通って S-CSCF に届き、MMTel AS に寄ってから I-CSCF で着信者の S-CSCF を尋ね、もう一度 MMTel AS に寄って、P-CSCF から UE 2 に届く](figures/05-call.overview.path.svg)

UE 1 が知っているのは、相手の番号 `tel:+1-202-555-0102` だけです。INVITE は次の区間を通って UE 2 に届きます。

| 区間 | 通るノード | 行き先を決めるもの |
| --- | --- | --- |
| 発信側 | UE 1、P-CSCF、UE 1 の S-CSCF、MMTel AS | UE 1 は、登録で受け取った Service-Route から Route を組み、P-CSCF の次に S-CSCF を並べる（TS 24.229 5.1.2A.1.1）。P-CSCF は、残りの Route が登録のときの Service-Route と同じかを照合して S-CSCF へ送り（5.2.6.3.3）、I-CSCF は通らない。S-CSCF は UE 1 の iFC に従って MMTel AS に通す |
| 網の入口 | S-CSCF、DNS、I-CSCF、HSS | S-CSCF が DNS の ENUM で番号を SIP URI に変えて I-CSCF に送る。I-CSCF は HSS に LIR で着信者の S-CSCF を尋ねる |
| 着信側 | 着信者の S-CSCF、MMTel AS、UE 2 の P-CSCF、UE 2 | S-CSCF は UE 2 の iFC に従ってもう一度 MMTel AS に通し、登録で保存した Path に沿って P-CSCF に送る |

この構成では、UE 1 と UE 2 の S-CSCF は同じノードで、そのノードが発信側と着信側の 2 つの立場で動きます。I-CSCF に尋ねる手順は、2 人が別の S-CSCF にいても同じです。

MMTel AS は、受け取った INVITE に自分で応答し、自分の Call-ID を付けた新しい INVITE を送ります（TS 24.229 5.7.5）。そのため、2 人が話す 1 つの通話が、3 つのダイアログになります。UE 1 と発信側の AS、2 つの AS のあいだ、着信側の AS と UE 2 です。UE 2 は、まずセッションの情報（SDP）を入れた 183（Session Progress）を返し、呼び出しを始めると 180（Ringing）を、利用者が応答すると 200 OK を返します。どの応答も、それぞれのダイアログを逆にたどって UE 1 に戻ります。通話を切る BYE も、ダイアログごとに進みます。詳しい手順は [番号から相手の電話へ](call.md) にあります。

## 音声が通るノード

![RTP は UE 1 からメディア中継ノードに届き、中継ノードの中で 2 つのコンテキストをアクセス 1、コア 1、コア 2、アクセス 2 の順に通って UE 2 に届く。CSCF は通らない](figures/05-call.media.deliver.svg)

RTP の行き先は、INVITE と応答の SDP が決めます。この構成では、P-CSCF が SDP のアドレスをメディア中継ノード（IMS-AGW）のものに書き換えます。そのため RTP は、UE とメディア中継ノードのあいだだけを流れ、CSCF もアプリケーションサーバーも通りません。発信側と着信側の P-CSCF がそれぞれコンテキストを作るので（この構成では、同じ P-CSCF が 2 つの立場で 1 つずつ作ります）、RTP は中継ノードの中で 2 つのコンテキストを通ります。コンテキストには、RTP の出入り口になるターミネーションが 2 つずつあります。UE に向くアクセス側と、網の残りに向くコア側です。図の「アクセス 1、コア 1、コア 2、アクセス 2」は、RTP がコンテキスト 1 のアクセス側から入り、2 つのコンテキストのコア側どうしを渡って、コンテキスト 2 のアクセス側から UE 2 へ出る順です。

P-CSCF は、中継ノードを HTTP の API（参照点 Iq）で操作します。この API はこのプロジェクト独自のもので、標準の H.248 に切り替える構成もあります。VoLTE の通話では、P-CSCF がさらに Diameter の Rx で PCRF にメディアの許可を求め、アクセス網が音声のためのベアラを用意します。それは [携帯のアクセスと、別の事業者の網](access-and-borders.md) で扱います。

## 参照点とプロトコル

2 台の電話をつなぐだけなら、SIP のプロキシが 1 台あればできます。IMS はその仕事を分け、ノードのあいだのインタフェースに名前（参照点）を付けました（TS 23.228）。名前の付いたインタフェースでは、作る会社の違うノードどうしも、事業者の違う網どうしもつながれます。仕事ごとにノードが分かれているので、仕事ごとに必要なだけ台数を増やせます。キャプチャを見れば、どのノードが何をしたかも分かります。キャプチャでどの参照点かを見分ける手がかりは、プロトコルとアドレスです。

![網の中で SIP を運ぶ参照点の地図。UE と P-CSCF の Gm、CSCF どうしの Mw、S-CSCF とアプリケーションサーバーの ISC、MMTel AS と MRFC の Mr'](figures/02-network.sip-points.services.svg)

![網の外へ向かう SIP の参照点の地図。S-CSCF と IBCF の Mx、2 つの網の IBCF の Ici](figures/02-network.sip-points.border.svg)

![Diameter を運ぶ参照点の地図。CSCF と HSS の Cx、アプリケーションサーバーと HSS の Sh、IP-SM-GW と SC の SGd、SC と HSS、IP-SM-GW と HSS の S6c、P-CSCF と PCRF の Rx](figures/02-network.diameter-points.rx.svg)

| プロトコル | この構成のポート | 参照点と運ぶもの |
| --- | --- | --- |
| SIP | 5060 | Gm（UE と P-CSCF）、Mw（CSCF どうし）、ISC（S-CSCF とアプリケーションサーバー）、Mr'（AS と MRFC）、Mx と Ici（網の境界）。登録、通話、ショートメッセージ、購読 |
| Diameter | 3868 | Cx（CSCF と HSS）、Sh（AS と HSS）、SGd（IP-SM-GW と SC）、S6c（SC と HSS、IP-SM-GW と HSS）、Rx（P-CSCF と PCRF）。加入者のデータ、認証の情報、担当のノード、メディアの許可 |
| DNS | 53 | SIP のサーバーを探す NAPTR、SRV、A（RFC 3263）と、番号を SIP URI に変える ENUM（RFC 6116） |
| RTP と RTCP | SDP が決める | 音声（RTP）と、その受信の状況の報告（RTCP）。UE とメディア中継ノード、MRFP のあいだ。境界では TrGW どうしの Izi |
| HTTP | Ut は 80、Mp と Iq は 8080 | Ut（UE と MMTel AS。XCAP で付加サービスの設定を読み書きする。TS 24.623）、Mp（MRFC と MRFP）、Iq（P-CSCF とメディア中継ノード） |

SIP と Diameter は、ふるまいが違います。SIP は要求を先へ運びます。REGISTER も INVITE も、中継点を渡って先へ進み、応答が同じ経路を戻ります。Diameter は要求を送り、その応答を待ちます。Cx の UAR は I-CSCF から HSS への 1 往復で、HSS がそれを先へ送ることはありません。キャプチャで SIP の 1 つのメッセージが何度も見えるのは、中継点ごとに 1 回ずつ写るからです。

Mp と Iq は、標準では H.248 です（TS 29.333、TS 29.334）。この構成は、命令 1 つに操作 1 つの簡単な HTTP の API を使います。Diameter の接続は、Cx と Sh では SCTP（TCP と同じく、再送してデータを確実に届けるトランスポートのプロトコル）のところを TCP で運んでいます。どちらも、手順書の「簡略化したこと」に理由があります。

## 役割は設定で選ぶ

IMS のノードは、どれも同じ実行ファイル `cmd/ims` です。何のノードになるかは、ノードの設定ファイルの `roles` が決めます。S-CSCF の設定ファイルは、最初のコメントのあとが次のように始まります。

[deploy/compose/scscf.yaml](../../../deploy/compose/scscf.yaml)

```yaml
node: scscf
roles: [scscf]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
```

設定を読むパッケージ `config` は、既知の役割の一覧を持ち、一覧に無い役割を書いた設定を起動のときに断ります。

[internal/config/config.go](../../../internal/config/config.go)

```go
var knownRoles = []Role{RoleHSS, RoleICSCF, RoleSCSCF, RolePCSCF, RoleAGW, RoleLab, RoleOAM, RoleIPSMGW, RoleSC, RoleEPC, RoleMMTel, RoleMRFP, RoleMRFC, RoleIBCF, RoleFault, RoleDEA, RoleTCE}

// Config is a node's validated configuration. Each role's section is
// set exactly when the node has that role.
type Config struct {
```

検証を通った設定には、ノードが持つ役割の節だけがあります。`cmd/ims/main.go` の `run` は、`if c := cfg.SCSCF; c != nil` のように役割の節があるかを見て、その役割の部品を作り、SIP や Diameter の口を開きます。役割のコードは、自分がどのノードで動いているかに依存しません。

![cmd/ims が roles を読み、I-CSCF と S-CSCF の 2 つの役割を 1 つのプロセスで起動する](figures/01-packages.one-binary.two.svg)

`roles` に 2 つ以上を書くと、1 つのノードがいくつかの役割を兼ねます。コードは変わりません。設定の試験は、P-CSCF、I-CSCF、S-CSCF、HSS の 4 つを兼ねる設定を使います。

[internal/config/config_test.go](../../../internal/config/config_test.go)

```yaml
node: ims
roles: [pcscf, icscf, scscf, hss]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
pcscf:
  sip: {listen: 0.0.0.0:5060, host: pcscf.ims.mnc001.mcc001.3gppnetwork.org}
  visited_network_id: ims.mnc001.mcc001.3gppnetwork.org
icscf:
  sip: {listen: 0.0.0.0:5061, host: icscf.ims.mnc001.mcc001.3gppnetwork.org}
  scscfs:
    - name: sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5062
scscf:
  sip: {listen: 0.0.0.0:5062, host: scscf.ims.mnc001.mcc001.3gppnetwork.org}
```

兼ねるときも、SIP の役割はそれぞれ自分のポートで待ちます。I-CSCF が S-CSCF に要求を送るときは、同じホストの 5062 番に送ります。2 つの役割が同じポートを指す設定は、`config` が断ります。DEA（役割 `dea`）は網のあいだで Diameter のすべてのアプリケーションを中継するので、Diameter を話すほかの役割（HSS、I-CSCF、S-CSCF、P-CSCF、IP-SM-GW、SC、MMTel AS、EPC）を兼ねられません。そうした役割と `dea` を並べた設定も、`config` が断ります。

### 台数を増やすときに意味すること

役割を設定で選べることは、同じ役割を何台にもできることでもあります。商用の網は役割ごとに多くのノードを動かしますが、この構成は信号を追うのに足りる 1 台ずつです。台数を増やせるのは、次の作りによります。I-CSCF は状態を持たず、どの I-CSCF に REGISTER が届いても、HSS が保持する担当の S-CSCF に送ります。利用者の状態を持つ役割は、それを `Store` というインタフェースの後ろに置きます。Compose の構成ではプロセスの中のメモリに、冗長の構成（`deploy/redundancy/`）では共有の保存先（Valkey）に置き、役割のコードは同じです。HSS に Diameter でつなぐノードは HSS の台をいくつでも設定に書け、どの台も全加入者を扱います。1 人の利用者の処理にはその利用者だけのロックをかけ、役割全体を止めるロックや全加入者を 1 件ずつ調べる処理はありません。ただし、状態を共有の保存先に置いても、それだけで障害のあいだも呼が続くわけではありません。何をどの台が引き継げるかは、[複数台と障害で引き継ぐもの](design-shared-state.md) で扱います。

## コードの場所

コードを読みたいときの入口は、役割の名前のパッケージです。すべてのパッケージの一覧を読む必要はありません。

| 何を読みたいか | どこにあるか |
| --- | --- |
| ノード 1 台の組み立て | `cmd/ims/main.go` の `run` |
| P-CSCF、I-CSCF、S-CSCF、HSS | `internal/pcscf`、`internal/icscf`、`internal/scscf`、`internal/hss` |
| アプリケーションサーバー、SC、MRF | `internal/mmtel`、`internal/ipsmgw`、`internal/smsc`（役割 `sc`）、`internal/mrfc`。MRFP はメディア中継ノードと同じ `internal/agw` |
| SIP、Diameter、Cx のメッセージ | `internal/sip`（RFC 3261）、`internal/diameter`（RFC 6733）、`internal/cx`（TS 29.228、TS 29.229） |
| UE シミュレータ | `cmd/ue` と `internal/ue` |
| 各ノードの設定 | `deploy/compose/` のノードごとのファイルと、DNS のゾーン |

役割のパッケージの中は、手順ごとにファイルが分かれています。たとえば `internal/scscf` では、`scscf.go` が登録、`session.go` が通話、`services.go` が iFC です。パッケージの全体の一覧は [パッケージ構成のデッキ](../../../slides/decks/ja/01-packages.md) にあります。

## この構成に無いもの

| 無いもの | 何のためのものか |
| --- | --- |
| 電話網への出口 | ENUM のレコードが無い番号にはつながりません。大きな網なら、電話網への出口を選ぶ BGCF へ出すところを、S-CSCF が 404 を返します |
| Gx | ベアラ側のゲートウェイと PCRF が EPC スタブの中で状態を共有するので、その間に見るものがありません |
| Mr | S-CSCF が自分で MRFC に頼む経路です。ここではメディアの依頼はすべて AS から Mr' で出ます |
| GBA | AKA から Ut 用の鍵を作る仕組みです。UE は、AS が Sh で読むパスワードを使います |

どの手順書にも「簡略化したこと」の表があり、その流れで何を省いたかと理由が書いてあります。

## 試験で確かめていること

- `internal/ue/ue_test.go` の `TestRegisterRefreshAndDeregisterThroughTheWholeIMS`。P-CSCF、I-CSCF、S-CSCF、HSS を 1 つのプロセスの中で動かし、登録、再登録、解除が通ることを確かめています。
- `internal/ue/call_test.go` の `TestCallThroughTheWholeIMS`。同じ網で 2 台の UE が登録し、一方がもう一方に電話をかけ、相手が応答して、発信側が送った 25 個の RTP のパケットがそのまま着信側に届くことを確かめています。この試験の網には MMTel AS もメディア中継ノードも無いので、MMTel AS を通る経路と中継ノードを通る音声は、この試験の範囲の外です。それは図のもとにした手順書の流れです。
- `internal/config/config_test.go` の `TestParseCombinedRoles`。4 つの役割を兼ねる設定から、4 つの役割の節ができることと、2 つの役割が同じポートで待つ設定を断ることを確かめています。同じファイルの `TestParseRejects` は、未知の役割（`mgcf`）を書いた設定を断ることを確かめています。`internal/config/dea_test.go` の `TestParseDEARejects` は、`dea` と `hss` を兼ねる設定を断ることを確かめています。

図は、この構成の動きを手順書から描いた模式図で、キャプチャそのものではありません。

## 手順書とスライドで見る

同じ登録と通話を自分のキャプチャで見たいときは、手順書の [最初のコマンド](../../guide/ja/README.md#最初のコマンド) で構成を起動し、[UE が IMS に登録する流れを追う](../../guide/ja/registration.md) と [音声通話の流れを追う](../../guide/ja/call.md) に進みます。サービスごとのアドレスは [Compose のプロジェクトが起動するもの](../../guide/ja/README.md#compose-のプロジェクトが起動するもの) にあります。スライドでは [網の地図のデッキ](../../../slides/decks/ja/02-network.md) が参照点を 1 本ずつ、[パッケージ構成のデッキ](../../../slides/decks/ja/01-packages.md) がコードの場所を見せます。

次の章では、この地図の上を流れる信号を、キャプチャとラボでどう見るかを扱います。[信号を観測する](observing.md)
