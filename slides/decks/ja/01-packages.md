---
title: このリポジトリのパッケージ構成
footer: ims-practice 1. パッケージ構成
lang: ja
format: visual
---

```ims-model
nodes:
  - {id: cmd-ims, label: cmd/ims, role: IMS のノード 1 台, at: [2.5, 0]}
  - {id: config, label: config, role: 設定を読んで確かめる, at: [1, 0]}
  - {id: pcscf, label: pcscf, role: P-CSCF の役割, at: [1, 1]}
  - {id: icscf, label: icscf, role: I-CSCF の役割, at: [2, 1]}
  - {id: scscf, label: scscf, role: S-CSCF の役割, at: [3, 1]}
  - {id: hss, label: hss, role: HSS の役割, at: [4, 1]}
  - {id: cx, label: cx, role: Cx のメッセージ, at: [3.5, 2]}
  - {id: sip, label: sip, role: SIP（RFC 3261）, at: [1.5, 3]}
  - {id: diameter, label: diameter, role: Diameter（RFC 6733）, at: [3.5, 3]}
  - {id: store, label: scscf.Store, role: 状態の読み書きの口, at: [3, 2]}
  - {id: memory, label: MemoryStore, role: プロセスの中, at: [2.5, 3]}
  - {id: shared, label: scscfstore, role: 共有の保存先の上, at: [3.5, 3]}
  - {id: valkey, label: Valkey, role: 共有の保存先, at: [4.5, 3]}
  - {id: relay, label: pcscf.Relay, role: 中継ノードの制御の口, at: [1, 2]}
  - {id: agw-client, label: agw.Client, role: HTTP の API, at: [0.5, 3]}
  - {id: mediactl, label: h248/mediactl, role: H.248（Iq）, at: [1.5, 3]}
  - {id: ipsmgw, label: ipsmgw, role: IP-SM-GW の役割, at: [3, 1]}
  - {id: centre, label: ServiceCentre, role: SC の口, at: [3, 2]}
  - {id: sc-stub, label: sc, role: プロセスの中のスタブ, at: [2.5, 3]}
  - {id: iwmsc, label: SMSIWMSC, role: SGd で sc のノードへ, at: [3.5, 3]}
  - {id: ue, label: ue, role: UE シミュレータ, at: [0, 1]}
events:
  # 1 つの実行ファイルが、どのノードにもなる
  - {id: reads-roles, rel: roles を読む, from: cmd-ims, to: config}
  - {id: starts-scscf, rel: 起動する, from: cmd-ims, to: scscf}
  - {id: starts-icscf, rel: 起動する, from: cmd-ims, to: icscf}
  # 層と import の向き
  - {id: pcscf-sip, rel: import, from: pcscf, to: sip}
  - {id: icscf-sip, rel: import, from: icscf, to: sip}
  - {id: scscf-sip, rel: import, from: scscf, to: sip}
  - {id: icscf-cx, rel: import, from: icscf, to: cx}
  - {id: scscf-cx, rel: import, from: scscf, to: cx}
  - {id: hss-cx, rel: import, from: hss, to: cx}
  - {id: cx-diameter, rel: import, from: cx, to: diameter}
  # 状態の置き場所
  - {id: uses-store, rel: 読み書きする, from: scscf, to: store}
  - {id: memory-is-store, rel: 実装する, from: memory, to: store}
  - {id: shared-is-store, rel: 実装する, from: shared, to: store}
  - {id: shared-valkey, rel: 保存する, from: shared, to: valkey}
  # 差し替えられる境界
  - {id: uses-relay, rel: 使う, from: pcscf, to: relay}
  - {id: client-is-relay, rel: 実装する, from: agw-client, to: relay}
  - {id: mediactl-is-relay, rel: 実装する, from: mediactl, to: relay}
  - {id: uses-centre, rel: 使う, from: ipsmgw, to: centre}
  - {id: stub-is-centre, rel: 実装する, from: sc-stub, to: centre}
  - {id: iwmsc-is-centre, rel: 実装する, from: iwmsc, to: centre}
  # 1 つの REGISTER
  - {id: reg-ue-p, msg: REGISTER, from: ue, to: pcscf, proto: SIP}
  - {id: reg-p-i, msg: REGISTER, from: pcscf, to: icscf, proto: SIP}
  - {id: uar, msg: UAR, from: icscf, to: hss, proto: Cx}
  - {id: uaa, msg: UAA, from: hss, to: icscf, proto: Cx}
  - {id: reg-i-s, msg: REGISTER, from: icscf, to: scscf, proto: SIP}
  - {id: mar, msg: MAR, from: scscf, to: hss, proto: Cx}
  - {id: maa, msg: MAA, from: hss, to: scscf, proto: Cx}
  # REGISTER を送るコード
  - id: code-ue
    do: newREGISTER
    at: ue
    fields:
      - ファイル: "`internal/ue/ue.go`"
      - 作るもの: 1 回目の REGISTER
  - id: code-pcscf
    do: register、pathURI
    at: pcscf
    fields:
      - ファイル: "`internal/pcscf/pcscf.go`"
      - 追加するもの: Path
      - I-CSCF を探す: "`Locate`（`internal/sipdns/locate.go`）"
  - id: code-icscf
    do: register
    at: icscf
    fields:
      - ファイル: "`internal/icscf/icscf.go`"
      - UAR の形: "`cx.UserAuthorizationRequest`（`internal/cx/messages.go`）"
  - id: code-hss
    do: userAuthorization
    at: hss
    fields:
      - ファイル: "`internal/hss/hss.go`"
      - 応答する要求: UAR
  - id: code-hss-mar
    do: multimediaAuth
    at: hss
    fields:
      - ファイル: "`internal/hss/hss.go`"
      - 応答する要求: MAR
      - SAR に応答する関数: "`serverAssignment`"
  - id: code-scscf
    do: challenge
    at: scscf
    fields:
      - ファイル: "`internal/scscf/scscf.go`"
      - 送るもの: MAR と 401
      - 2 回目の REGISTER: "`accept` が SAR と 200 OK を送る"
```

---

# このリポジトリのパッケージ構成

（どのノードとどの仕様が、コードのどこにあるか）

---

[layout: summary]

## このデッキで分かること

- 実行ファイルが 3 つだけで、その 1 つが IMS のどのノードにもなること。
- どのノードが、どのパッケージに書いてあるか。
- どの仕様が、どのパッケージに書いてあるか。
- コードをどこから読み始めればよいか。

パッケージの一覧、ノードのアドレス、コードを読む手がかりは、最後の参照の部にあります。

> 信号の流れは、登録や通話のデッキと本の章で読みます。このデッキは、そのときに開くファイルの場所を示します。
> 本 [IMS が受け持つ仕事](../../../docs/book/ja/overview.md)
> 全体の説明は [README.ja.md](../../../README.ja.md) に、略語は [用語集](../../../docs/glossary.md) にあります。

---

## 実行ファイルは 3 つ

```ims-scene
id: one-binary
nodes: [cmd-ims, config, pcscf, icscf, scscf, hss]
basis: code
lead: 何のノードになるかは、コードではなく設定ファイルの roles が決めます。
steps:
  - id: read
    title: cmd/ims は roles を読む
    show: [reads-roles]
    focus: [cmd-ims, config]
    text: パッケージ `config` が設定ファイルを読み、誤った設定は起動のときに断ります。
  - id: one
    title: roles が [scscf] なら S-CSCF になる
    show: [starts-scscf]
    active: starts-scscf
    checkpoint: true
    text: 同じイメージが、設定ファイルを替えるだけで別のノードになります。
  - id: two
    title: roles に 2 つ書けば、1 台が 2 つの役割を兼ねる
    show: [starts-icscf]
    focus: [cmd-ims, icscf, scscf]
    text: '`roles: [icscf, scscf]` なら、1 つのプロセスで I-CSCF と S-CSCF が動きます。コードは変えません。'
```


- `cmd/ims` は IMS のノード 1 台です。何のノードになるかは、設定ファイルの `roles` で決まります。1 つのイメージが、どのノードにもなります。
- `cmd/ue` は UE シミュレータです。`register`、`call`、`answer`、`serve`、`sms`、`xcap`、`ctl` のサブコマンドがあります。
- `cmd/oss` は OSS の代わりです。OAM のサーバーの警報を読み、確認します。IMS のノードではありません。

```yaml
# deploy/compose/scscf.yaml
node: scscf
roles: [scscf]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
```

- コアの役割は `hss`、`icscf`、`scscf`、`pcscf`、`agw`、`lab`、`ipsmgw`、`sc` です。VoLTE とサービスには `epc`、`mmtel`、`mrfc`、`mrfp` を使います。ほかの網との境界には `ibcf` を使います。ノードの運用と、わざと壊すことには `oam` と `fault` を使います。
- `roles` に 2 つ書くと、1 台が 2 つの役割を兼ねます。

> 役割の一覧は `internal/config/config.go` の `knownRoles` にあります。

---

## internal/ を層で見る

```ims-scene
id: layers
nodes: [pcscf, icscf, scscf, hss, cx, sip, diameter]
basis: code
lead: 矢印は import の向きです。役割は下の層を使い、下の層は上の層を知りません。
steps:
  - id: sip
    title: SIP の役割は sip を使う
    show: [pcscf-sip, icscf-sip, scscf-sip]
    active: ''
    focus: [sip]
    text: RFC 3261 はパッケージ `sip` に、TS 24.229 は役割のパッケージにあります。層は仕様の文書で分かれます。
  - id: cx
    title: Cx の役割は cx を通して diameter を使う
    only: [icscf-cx, scscf-cx, hss-cx, cx-diameter]
    active: ''
    focus: [cx, diameter]
    checkpoint: true
    text: '`cx` は Cx のメッセージを仕様の AVP の順に並べ、`diameter` は基本プロトコルを受け持ちます。'
  - id: down
    title: 矢印はどれも下の層を向く
    only: [pcscf-sip, icscf-sip, scscf-sip, icscf-cx, scscf-cx, hss-cx, cx-diameter]
    active: ''
    whole: true
    text: |
      `sip` が import する `internal/` のパッケージは、`sdp` と、`sdp` が使う `amr`、`evs`、`precondition` だけです。役割も IMS の決まりも知らない SIP です。
      `pcscf` が `sip` を使い、逆はありません。
```


| 層 | パッケージ |
| --- | --- |
| 役割。ノードの振る舞い。 | `pcscf` `icscf` `scscf` `hss` `ipsmgw` `sc` `smsc` `agw` `lab` `ue` `epc` `mmtel` `mrfc` `ibcf` `oam` |
| IMS の決まりとインタフェース | `ims` `ifc` `reginfo` `cx` `sh` `rx` `sgd` `policy` `simservs` `interconnect` `netann` `confinfo` `b2bua` |
| プロトコル | `sip` `sipdns` `diameter` `sdp` `rtp` `rtcp` `sms` `hep` `xcap` `h248` `ipsec` `accessapi` |
| 符号化と計算 | `g711` `amr` `evs` `wav` `mixer` `milenage` `aka` `precondition` |
| 起動、状態、運用 | `config` `hepagent` `metrics` `kvstore` `maintenance` `fault` `mns` `jex` |
| `cmd/` のどのコマンドも読み込まないもの | `fivegc` `n5` `nhss` `sbi` `nas` `rtptest` `openapitest` `yamledit` |

- 役割のパッケージが、下の層を組み合わせて使います。役割 `mrfp` はパッケージ `agw` で、音声ガイダンスと会議に `mixer` を使います。役割 `sc` はパッケージ `smsc` です。
- 層は仕様の文書で分かれます。RFC 3261 はパッケージ `sip`、TS 24.229 は役割のパッケージです。
- プロトコルの層は役割を知りません。`sip` は IMS のことを何も知らない SIP です。

---

## 状態は Store に置く

```ims-scene
id: state
nodes: [scscf, store, memory, shared, valkey]
basis: code
lead: 利用者の状態はノードの外に置けます。役割が読み書きするのは Store というインタフェースだけです。
steps:
  - id: uses
    title: S-CSCF は Store を通して登録を読み書きする
    show: [uses-store]
    active: ''
    focus: [scscf, store]
    text: 登録、認証の途中の状態、iFC の評価の続きを、Store に置きます。
  - id: memory
    title: Compose の構成では MemoryStore
    show: [memory-is-store]
    active: ''
    focus: [memory, store]
    checkpoint: true
    text: 状態はプロセスの中にあります。
  - id: shared
    checkpoint: true
    title: 冗長の構成では共有の保存先
    show: [shared-is-store, shared-valkey]
    active: ''
    focus: [shared, valkey]
    text: |
      `deploy/redundancy/` の構成では、`scscfstore` が同じ Store を Valkey の上に作ります。
      S-CSCF のコードは変わりません。
  - id: whole
    title: どちらの構成でも読み書きは Store を通る
    active: ''
    zoom: [scscf, store, memory, shared, valkey]
    text: Compose では MemoryStore、`deploy/redundancy/` では Valkey が状態を持ちます。S-CSCF が読み書きするのは、どちらでも Store というインタフェースです。
```


- 役割は、利用者の状態を `Store` というインタフェースを通して読み書きします。状態をノードの外に置けるようにするためです。
- Compose の構成で使う実装は `MemoryStore` で、プロセスの中に置きます。

| ファイル | 置いているもの |
| --- | --- |
| `internal/scscf/store.go` | 登録、認証の途中の状態、iFC の評価の続き |
| `internal/pcscf/pcscf.go` | UE ごとの IP の対応付け |
| `internal/hss/store.go` | 加入 |
| `internal/ipsmgw/store.go` | 配達の途中のショートメッセージ、購読 |
| `internal/smsc/store.go` | サービスセンタが預かるショートメッセージ。宛先ごと。 |

- `Store` の後ろに共有の保存先を置けば、役割を複数台で動かせます。
- S-CSCF が登録をただの map に入れないのはなぜでしょうか。2 台目の S-CSCF が同じ登録を見られなくなるからです。IMS が PBX と違うのはここです。

> 手順書 [SMS の流れを追う「12. delivery report が UE 2 の条件で IP-SM-GW に届く」](../../../docs/guide/ja/sms.md#12-delivery-report-が-ue-2-の条件で-ip-sm-gw-に届く)

---

## 差し替えられる境界

```ims-scene
id: boundaries
nodes: [pcscf, relay, agw-client, mediactl, ipsmgw, centre, sc-stub, iwmsc]
basis: code
lead: 差し替えられるのは、1 つの部品に 2 つのやり方がある所だけです。どちらも設定で選びます。
steps:
  - id: relay
    title: P-CSCF はメディア中継ノードを Relay で動かす
    show: [uses-relay, client-is-relay, mediactl-is-relay]
    active: ''
    focus: [pcscf, relay]
    text: 実装は 2 つです。中継ノードの HTTP の API で話す `agw.Client` と、Iq の H.248 で話す `h248/mediactl` です。
  - id: centre
    title: IP-SM-GW は SC を ServiceCentre で呼ぶ
    show: [uses-centre, stub-is-centre, iwmsc-is-centre]
    active: ''
    focus: [ipsmgw, centre]
    text: 実装は 2 つです。プロセスの中のスタブ `sc` と、SGd で `sc` のノードのサービスセンタにつなぐ `SMSIWMSC` です。
```


インタフェースにしてあるのは、スタブが本物のノードの代わりをしている所と、1 つの部品に 2 つのやり方がある所だけです。

| 境界 | コードでの形 | 差し替えられる相手 |
| --- | --- | --- |
| HSS | Cx、Sh、S6c。Diameter のメッセージそのもの。 | 本格的な HSS |
| メディア中継ノードの制御 | `pcscf` の `Relay` | Iq の H.248 による制御（`h248/mediactl`）。設定で選ぶ。 |
| SC | `ipsmgw` の `ServiceCentre` | スタブの代わりに、SGd（`sgd`）でつなぐ `sc` のノードのサービスセンタ。設定で選ぶ。 |
| 役割の組み合わせ | 設定の `roles` | 1 台に複数の役割 |

- これ以外の場所には、差し替えのための抽象化を置いていません。使う場所が 1 つしか無い抽象化は、読む層を増やすだけだからです。
- HSS のスタブは本物と同じ Cx、Sh、S6c を話します。キャプチャに見えるものが、本物の HSS が送るものと同じになります。

---

## REGISTER をコードで追う

```ims-scene
id: trace
view: ladder
nodes: [ue, pcscf, icscf, hss]
lead: キャプチャの 1 本の矢印ごとに、それを送るコードがあります。
steps:
  - id: ue
    title: UE が newREGISTER で REGISTER を組み立てる
    show: [code-ue, reg-ue-p]
    active: code-ue
    zoom: [ue, pcscf]
    text: "`internal/ue/ue.go` の `newREGISTER` です。"
  - id: pcscf
    title: P-CSCF が Path を付け、I-CSCF を DNS で探す
    show: [code-pcscf, reg-p-i]
    active: code-pcscf
    text: "`internal/pcscf/pcscf.go` の `register` が `pathURI` の Path を追加し、`internal/sipdns/locate.go` の `Locate` で I-CSCF を探します。"
  - id: icscf
    title: I-CSCF が UAR を送る
    show: [code-icscf, uar]
    active: code-icscf
    checkpoint: true
    text: "`internal/icscf/icscf.go` の `register` が UAR を送ると決めます。UAR の AVP を仕様の順に並べるのは `internal/cx/messages.go` です。"
  - id: hss
    title: HSS が UAR に応答する
    show: [code-hss, uaa]
    active: code-hss
    text: "`internal/hss/hss.go` の `userAuthorization` です。I-CSCF は、UAA にある能力で S-CSCF を選びます。"
```


| 順 | ノード | ファイル | そこにあるもの |
| --- | --- | --- | --- |
| 1 | UE | `internal/ue/ue.go` | REGISTER を組み立てるところ（`newREGISTER`） |
| 2 | P-CSCF | `internal/pcscf/pcscf.go`、`internal/sipdns/locate.go` | Path を付けるところ、I-CSCF を DNS で探すところ（`register`、`pathURI`、`Locate`） |
| 3 | I-CSCF | `internal/icscf/icscf.go` | UAR を送るところ（`register`） |
| 4 | S-CSCF | `internal/scscf/scscf.go` | MAR と SAR を送るところ、401 と 200 を返すところ（`challenge` が MAR と 401、`accept` が SAR と 200） |
| 5 | HSS | `internal/hss/hss.go` | UAR、MAR、SAR に応答するところ（`userAuthorization`、`multimediaAuth`、`serverAssignment`） |

- メッセージの形は `internal/cx/messages.go` にあります。
- どの関数の近くのコメントにも、その手順の条項番号があります。

> 登録のデッキで、同じ流れをキャプチャで読みます。手順書は [UE が IMS に登録する流れを追う](../../../docs/guide/ja/registration.md) です。

---

## S-CSCF が認証を求めるコード

```ims-scene
id: trace-scscf
view: ladder
nodes: [icscf, scscf, hss]
lead: 同じ REGISTER の続きです。S-CSCF の 1 つの関数が HSS への MAR と UE への 401 を送ります。
steps:
  - id: forward
    title: I-CSCF が S-CSCF に REGISTER を渡す
    show: [reg-i-s]
    zoom: [icscf, scscf]
    text: 選んだ S-CSCF に渡すのも I-CSCF の `register` です。
  - id: scscf
    title: S-CSCF が challenge で MAR を送る
    show: [code-scscf, mar]
    active: code-scscf
    checkpoint: true
    text: "`internal/scscf/scscf.go` の `challenge` が MAR を送り、MAA を受けて 401 を返します。"
  - id: hss
    title: HSS が multimediaAuth で応答する
    show: [code-hss-mar, maa]
    active: code-hss-mar
    text: |
      SAR と 200 OK は 2 回目の REGISTER のあとです。S-CSCF の `accept` が SAR と 200 OK を送り、HSS の `serverAssignment` が SAA を返します。
      どの関数の近くのコメントにも、その手順の条項番号があります。
```

- 401 の中身と、2 回目の REGISTER からあとの流れは、登録のデッキでキャプチャとともに読みます。

> 手順書 [UE が IMS に登録する流れを追う](../../../docs/guide/ja/registration.md)

---

# 参照

ディレクトリ、ノードとアドレス、パッケージの一覧、コードを読む手がかり、試験の動かし方

---

## リポジトリの一番上

| 場所 | 中身 |
| --- | --- |
| `cmd/` | 実行ファイルの入口。`ims`、`ue`、`oss` の 3 つ。 |
| `internal/` | 実装のすべて。このデッキの主題。 |
| `deploy/compose/` | ノードごとの設定ファイルと、DNS のゾーン。 |
| `compose.yaml` | ノードを 1 つの Docker のネットワークに並べる。 |
| `docs/` | 手順書（`docs/guide/`）と用語集。 |
| `scripts/` | シナリオごとの e2e の試験と、ライブのキャプチャ。 |
| `web/` | ラボ（`lab/`）と OAM のサーバー（`oam/`）の画面。 |
| `images/` | キャプチャ用のコンテナなど、補助のイメージ。 |

---

## Compose のノードと役割

| ノード | アドレス | 役割 | 設定 |
| --- | --- | --- | --- |
| `dns` | 172.28.0.2 | CoreDNS | `deploy/compose/dns/` |
| `hss` | 172.28.0.10 | `hss` | `hss.yaml` |
| `icscf` | 172.28.0.20 | `icscf` | `icscf.yaml` |
| `scscf` | 172.28.0.30 | `scscf` | `scscf.yaml` |
| `pcscf` | 172.28.0.40 | `pcscf` | `pcscf.yaml` |
| `agw` | 172.28.0.50 | `agw` | `agw.yaml` |
| `lab`、`oam`、`tce` | 172.28.0.60、65、67 | `lab`、`oam`、`tce` | `lab.yaml`、`oam.yaml`、`tce.yaml` |
| `ipsmgw`、`sc`、`mmtel` | 172.28.0.70、71、75 | `ipsmgw`、`sc`、`mmtel` | `ipsmgw.yaml`、`sc.yaml`、`mmtel.yaml` |
| `epc`、`mrfc`、`mrfp` | 172.28.0.80、85、86 | `epc`、`mrfc`、`mrfp` | `epc.yaml`、`mrfc.yaml`、`mrfp.yaml` |
| `ue`、`ue2`、`ue3` | 172.28.0.100、101、103 | `cmd/ue` | コマンドの引数 |

- 表に無いものは、ラボと VoLTE の UE（`phone1` から `phone3`、`volte10`、`volte12`）、`softphone`、`oss`、`capture` です。障害注入のエージェントは、`deploy/chaos/` に自分の Compose のファイルがあります。
- IBCF ともう 1 つの網は、別の Compose のプロジェクト `deploy/interconnect/compose.yaml` にあります。

> 手順書 [信号をキャプチャして Wireshark で開く「ノードを起動すると見えるもの」](../../../docs/guide/ja/capture.md#ノードを起動すると見えるもの)

---

## 役割のパッケージ（CSCF と HSS）

| パッケージ | ノード | 主な仕様 |
| --- | --- | --- |
| `pcscf` | P-CSCF。UE から見て最初の SIP の中継点。 | TS 24.229 |
| `icscf` | I-CSCF。ホーム網の入口。 | TS 24.229、TS 29.228 |
| `scscf` | S-CSCF。レジストラ。iFC の評価もここ。 | TS 24.229、TS 29.228 |
| `hss` | HSS のスタブ。Cx、Sh、S6c の要求に応答する。 | TS 29.228、TS 29.328、TS 29.338 |

- 1 つの役割の中は、手順ごとにファイルが分かれています。
  - `scscf.go` は登録、`session.go` は通話、`services.go` は iFC、`regevent.go` は reg イベントです。

> 手順書 [UE が IMS に登録する流れを追う「登場するノード」](../../../docs/guide/ja/registration.md#登場するノード)

---

## 役割のパッケージ（AS、メディア、UE、観測）

| パッケージ | ノード | 主な仕様 |
| --- | --- | --- |
| `ipsmgw` | IP-SM-GW。SMS over IP のアプリケーションサーバー。 | TS 24.341、TS 23.204 |
| `smsc` | SMS のサービスセンタ。役割 `sc`。ショートメッセージを預かり、送り直す。 | TS 23.040、TS 29.338 |
| `sc` | SC のスタブ。設定にサービスセンタが無い IP-SM-GW が使う。 | TS 23.204 |
| `mmtel` | MMTel AS。付加サービス。 | TS 24.173、TS 24.604 から 24.611、TS 24.623 |
| `agw` | メディア中継ノード。IMS-AGW の役割。 | RFC 3550。制御の API はこのプロジェクト独自 |
| `ue` | UE シミュレータ。 | TS 24.229、TS 24.341 |
| `lab` | HEP のコピーから登録と通話を組み立てる。 | このプロジェクト独自 |
| `oam` | OAM のサーバー。保守の API でノードを操作する。 | OSS に向けては TS 28.111 |

- スタブは、仕様のインタフェースだけを本物にして、中身を簡単にしたものです。HSS と `sc` がスタブです。
- ラボは IMS の一部ではありません。ノードが送るものを見せるだけです。

> 手順書 [ラボで IMS を見る「このプロジェクト独自の API」](../../../docs/guide/ja/lab.md#このプロジェクト独自の-api)

---

## プロトコルのパッケージ

| パッケージ | 中身 | 仕様 |
| --- | --- | --- |
| `sip` | メッセージ、トランスポート、トランザクション、ダイアログ、UA | RFC 3261 |
| `sipdns` | NAPTR、SRV、A で SIP のサーバーを探す | RFC 3263、RFC 6116 |
| `diameter` | 基本プロトコル、ピアの状態、辞書 | RFC 6733 |
| `cx`、`sh` | Cx と Sh のメッセージ | TS 29.228、29.229、29.328、29.329 |
| `sdp` | SDP と、オファーとアンサー | RFC 3264 |
| `rtp` | RTP のパケット | RFC 3550 |
| `sms` | RP 層、TP 層、文字の符号化 | TS 24.011、23.040、23.038 |
| `reginfo`、`ifc` | reg イベントの XML と、初期フィルタ条件 | RFC 3680、TS 29.228 |

- 識別子は仕様の用語のままです。たとえば `cx.ServerAssignmentRequest` です。`cx` と `sh` では、AVP が仕様の順に Go の構造体のフィールドになります。
- 1 つのメッセージでも、形と送る判断は別のパッケージです。UAR の AVP を仕様の順に並べるのは `cx`、UAR を送ると決めるのは `icscf` です。

---

## そのほかのパッケージ

| パッケージ | 中身 |
| --- | --- |
| `ims` | 複数の役割が共有する IMS の決まり。 |
| `config` | YAML の設定を、検証済みの値にする。誤った設定は起動のときに断る。 |
| `hep`、`hepagent` | 信号のコピーをラボへ送る（HEP3）。 |
| `g711`、`wav` | G.711 μ-law と WAV。UE シミュレータの音声。 |
| `epc`、`policy`、`rx`、`milenage`、`aka`、`amr`、`rtcp`、`precondition` | VoLTE の通話で使う部品。このデッキでは扱わない。 |
| `nas`、`fivegc`、`n5`、`nhss`、`sbi` など | どの役割も起動しない部品。使うのはそれぞれの試験だけ。 |

- どの役割も起動しない部品は、`cmd/` のどのコマンドからも import されていません。`go list -deps ./cmd/...` に出てこないことで確かめられます。

> 手順書 [信号をキャプチャして Wireshark で開く「ラボに送るコピー（HEP）」](../../../docs/guide/ja/capture.md#ラボに送るコピーhep)

---

## コードを読むときの手がかり

1. **パッケージのコメント。** 何のノードで、どの仕様に沿っているかが、最初に書いてあります。
2. **条項番号。** 手順に対応する箇所のコメントに、仕様の条項があります。コードの横に仕様を開いて読めます。
3. **`SIMPLIFIED:`。** 仕様を簡略化した箇所の印です。何を省いたかと、その理由が書いてあります。

```sh
grep -rn "SIMPLIFIED:" internal cmd
```

- `internal/scscf/scscf.go` では 3 つとも見つかります。パッケージのコメントは先頭に、条項番号と `SIMPLIFIED:` は関数のコメントにあります。
- `SIMPLIFIED:` の数はコードが変わるたびに変わるので、このデッキには書きません。上の `grep` が今の一覧を出します。

> 手順書 [UE が IMS に登録する流れを追う「このプロジェクトで簡略化していること」](../../../docs/guide/ja/registration.md#このプロジェクトで簡略化していること)

---

## 試験で全体を動かす

- `internal/ue` の試験は、IMS 全体を 1 つのプロセスの中で動かし、登録と通話を確かめます。
- `internal/ipsmgw` の試験は、同じ方法で SMS を確かめます。
- `scripts/e2e-*.sh` のスクリプトは、シナリオごとに Compose の構成を動かし、キャプチャに期待するメッセージがあるかを確かめます。
- 自分で動かすときは、リポジトリのルートで次のコマンドを実行します。読むだけなら要りません。

```sh
MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD:/src" -v ims-practice-gomod:/go/pkg/mod \
  -w /src golang:1.27.4-alpine go test ./...
```

---

## 参考資料

| 文書 | 場所 |
| --- | --- |
| このプロジェクトの説明と動かし方 | [README.ja.md](../../../README.ja.md) |
| 用語集 | [docs/glossary.md](../../../docs/glossary.md) |
| 手順書 | [docs/guide/ja/](../../../docs/guide/ja/) |
