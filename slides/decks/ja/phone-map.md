---
title: 電話の地図
footer: ims-practice 電話の地図
lang: ja
format: visual
---

```ims-model
nodes:
  # 信号と音声の経路（電話の網の一般の形）
  - {id: caller, label: UE 1, role: 発信側の端末, at: [0, 6]}
  - {id: control, label: IMS, role: 呼の制御, at: [1, 4]}
  - {id: callee, label: UE 2, role: 着信側の端末, at: [2, 6]}
  # 端末から相手までの 3 つの層
  - {id: ue, label: UE 1, role: 発信側の端末, at: [0, 1]}
  - {id: enb, label: eNodeB, role: 基地局, at: [1, 1]}
  - {id: sgw, label: S-GW, role: パケットの転送, at: [2, 1]}
  - {id: mme, label: MME, role: 接続の制御, at: [2, 0]}
  - {id: pgw, label: PDN GW, role: パケットコアの出口, at: [3, 1]}
  - {id: pcscf, label: P-CSCF, role: IMS の入口, at: [3, 2]}
  - {id: scscf, label: S-CSCF, role: 利用者の担当, at: [4, 2]}
  - {id: peer, label: IMS, role: 着信側の網, at: [4, 1]}
  - {id: peer-ue, label: UE 2, role: 着信側の端末, at: [4, 0]}
groups:
  - {id: radio, label: 無線アクセス（この実装に無い）, nodes: [enb]}
  - {id: core, label: パケットコア（この実装ではスタブ）, nodes: [mme, sgw, pgw]}
  - {id: ims, label: IMS（この実装が動かす）, nodes: [pcscf, scscf]}
  - {id: far, label: 着信側, nodes: [peer, peer-ue]}
events:
  # 信号と音声の経路
  - id: call-invite-1
    msg: INVITE
    from: caller
    to: control
    proto: SIP
    note: (この番号と通話したい)
    fields:
      - 宛先: 相手の電話番号
      - 音声の宛先: UE 1 が音声を受けるアドレス
  - id: call-find
    do: 着信者を特定する
    at: control
    fields:
      - 調べるもの: 宛先の電話番号
      - 分かること: その番号を持つ端末の今の宛先
  - id: call-invite-2
    msg: INVITE
    from: control
    to: callee
    proto: SIP
    note: (この番号と通話したい)
  - id: call-180-1
    msg: "180"
    from: callee
    to: control
    proto: SIP
    note: (呼び出し中)
  - id: call-180-2
    msg: "180"
    from: control
    to: caller
    proto: SIP
    note: (呼び出し中)
    fields:
      - 意味: 着信側の端末が鳴っている
      - 音声: まだ流れていない
  - id: call-200-1
    msg: 200 OK
    from: callee
    to: control
    proto: SIP
    note: (応答した)
  - id: call-200-2
    msg: 200 OK
    from: control
    to: caller
    proto: SIP
    note: (応答した)
    fields:
      - 意味: 着信者が応答した
      - 音声の宛先: UE 2 が音声を受けるアドレス
  - id: call-voice-1
    msg: RTP
    from: caller
    to: callee
    proto: RTP
    note: (音声)
    fields:
      - 送り先: 200 OK が運んだ UE 2 のアドレス
      - 通る装置: 呼の制御を通らない
  - id: call-voice-2
    msg: RTP
    from: callee
    to: caller
    proto: RTP
    note: (音声)
    fields:
      - 送り先: INVITE が運んだ UE 1 のアドレス
  # 3 つの層の上の信号
  - id: sig-ue-enb
    msg: INVITE
    from: ue
    to: enb
    proto: SIP
    note: (無線)
  - id: sig-enb-sgw
    msg: INVITE
    from: enb
    to: sgw
    proto: SIP
    note: (デフォルトベアラ)
  - id: sig-sgw-pgw
    msg: INVITE
    from: sgw
    to: pgw
    proto: SIP
    note: (デフォルトベアラ)
    fields:
      - 運ぶもの: IMS 用の接続のデフォルトベアラ
      - パケットコアから見ると: ほかと同じ利用者のパケット
      - MME: 通らない。MME は接続そのものを制御する
  - id: sig-pgw-pcscf
    msg: INVITE
    from: pgw
    to: pcscf
    proto: SIP
    fields:
      - 宛先: P-CSCF のアドレス。端末が接続のときに受け取った
      - P-CSCF: 端末から見た IMS の最初の接続点
  - id: sig-pcscf-scscf
    msg: INVITE
    from: pcscf
    to: scscf
    proto: SIP
  - id: sig-scscf-peer
    msg: INVITE
    from: scscf
    to: peer
    proto: SIP
    fields:
      - S-CSCF: 利用者を担当し、呼の信号を制御する
      - 次の行き先: 着信者のいる網の IMS
  - id: sig-peer-ue
    msg: INVITE
    from: peer
    to: peer-ue
    proto: SIP
  - id: pgw-dedicated
    do: 専用ベアラを設定する
    at: pgw
    fields:
      - きっかけ: P-CSCF が通話の信号から読み取った音声の流れ。ポリシー制御の装置（PCRF）を通して伝わる
      - 扱い: 音声のパケットを優先して転送する
      - デフォルトベアラ: 残る。信号はそちらで運ぶ
  # 3 つの層の上の音声
  - id: rtp-ue-enb
    msg: RTP
    from: ue
    to: enb
    proto: RTP
    note: (無線)
  - id: rtp-enb-sgw
    msg: RTP
    from: enb
    to: sgw
    proto: RTP
    note: (専用ベアラ)
  - id: rtp-sgw-pgw
    msg: RTP
    from: sgw
    to: pgw
    proto: RTP
    note: (専用ベアラ)
    fields:
      - 運ぶもの: 通話のために設定した専用ベアラ
      - 経路: 信号と同じ基地局、S-GW、PDN GW
  - id: pgw-forward
    do: 宛先で転送する
    at: pgw
    fields:
      - 信号: 宛先は P-CSCF
      - 音声: 宛先は信号で決まった相手の側のアドレス
  - id: rtp-pgw-peer
    msg: RTP
    from: pgw
    to: peer-ue
    proto: RTP
    fields:
      - 宛先: 信号で決まった相手の側のアドレス
      - 通る装置: CSCF を通らない
```

---

# 電話の地図

信号と音声の経路、端末から相手までの 3 つの層

---

[layout: summary]

## このデッキで分かること

- 番号を押してから音声が届くまでに、信号と音声がそれぞれどこを通るか。信号が音声の宛先を運ぶこと。
- 端末から相手までの無線アクセス、パケットコア、IMS の 3 つの層と、それぞれの受け持ち。
- 信号と音声がどこまで同じ経路を通り、どこで分かれるか。デフォルトベアラと専用ベアラの違い。
- この実装が動かす範囲。

> 本 [電話をかけると網の中で何が起きるのか](../../../docs/book/ja/phone-call.md)、[端末から着信先までの経路](../../../docs/book/ja/network-layers.md)
> この実装が動かすノードと参照点は、2. 網の地図のデッキにあります。略語は [用語集](../../../docs/glossary.md) にあります。

---

## 番号を押すと相手の電話が鳴り、音声が届くまで

```ims-scene
id: signal-voice
nodes: [caller, control, callee]
basis: illustration
lead: 信号は呼の制御を経由し、音声は端末のあいだを別の経路で流れます。音声の宛先を運ぶのは信号です。
steps:
  - id: question
    title: 番号を押すと網の中で何が起きるのか
    whole: true
    focus: [caller, control, callee]
    checkpoint: true
    text: |
      発信する UE 1、着信する UE 2、そのあいだで呼を制御する網の装置を置きます。UE は 3GPP の標準で端末を指す用語です。
      呼とは、発信から切断までの、1 回の通話を表す単位です。
  - id: invite
    title: 発信側の INVITE が呼の制御に届く
    zoom: [caller, control, callee]
    show: [call-invite-1]
    text: |
      INVITE は「この番号と通話したい」と伝える信号です。
      UE 1 が音声を受けるアドレスもここに入っています。
  - id: find
    title: 呼の制御が着信者を特定する
    zoom: [caller, control, callee]
    show: [call-find]
    focus: [control]
    text: 電話番号は相手の居場所を表しません。網は登録のときに記録した宛先を調べます。
  - id: deliver
    title: INVITE が着信側の端末に届く
    zoom: [caller, control, callee]
    show: [call-invite-2]
    checkpoint: true
    text: ここまで動いたのは信号だけです。音声の経路はまだありません。
  - id: ringing
    title: 180 が同じ経路を戻る
    zoom: [caller, control, callee]
    hide: [call-find]
    show: [call-180-1, call-180-2]
    active: call-180-2
    text: |
      180 は INVITE への応答で、着信側の端末が鳴っていることを伝えます。
      応答は要求が来た経路を逆にたどります。
  - id: answer
    title: 200 OK が UE 2 の音声の宛先を運ぶ
    zoom: [caller, control, callee]
    hide: [call-180-1, call-180-2]
    show: [call-200-1, call-200-2]
    active: call-200-2
    checkpoint: true
    text: |
      着信者が応答すると 200 OK が戻ります。
      これで両方の端末が、相手が音声を受けるアドレスを知りました。
  - id: voice
    title: 音声は端末のあいだを流れ、呼の制御を通らない
    show: [call-voice-1, call-voice-2]
    active: call-voice-1
    focus: [caller, callee]
    whole: true
    checkpoint: true
    text: |
      音声は両方向に同時に流れ続けます。送り先は信号で知ったアドレスです。
      音声のパケットがいくつか欠けても、信号の上では呼が続きます。
```

この図は考え方を説明するための例で、ノードの名前は、この実装が動かすノードのものではありません。

| | 信号 | 音声 |
| --- | --- | --- |
| 量と発生する時期 | 呼の開始と終了のときに、短いメッセージがいくつか | 通話中、両方向に 1 秒あたり数十個の小さなデータ |
| 重視すること | 確実に、順序どおりに届くこと | 遅延なく届くこと。一部が欠けても先へ進む |
| 処理する相手 | 網の中の呼を制御する装置 | 通話している 2 台の端末。網は転送するだけ |

- 実際の SIP で呼を確立するときは、200 OK のあとに発信側が ACK を返し、通話の終わりには BYE を送ります。この図は信号と音声の経路の違いを見せるために、その 2 つを省いています。
- IMS は信号を SIP で、音声を RTP で運びます（TS 23.228 V18.12.0 4.0）。

> 本 [電話をかけると網の中で何が起きるのか](../../../docs/book/ja/phone-call.md)、[通話の確立から終了まで](../../../docs/book/ja/first-call.md)

---

## 信号と音声はどこを通り、どこで分かれるのか

```ims-scene
id: layers
nodes: [ue, enb, sgw, mme, pgw, pcscf, scscf, peer, peer-ue]
basis: standard
lead: 信号も音声もパケットコアの中では利用者のパケットで、品質の違うベアラに載ります。2 つは PDN GW を出たところで分かれ、音声は CSCF を通りません。
steps:
  - id: layers
    title: 端末から相手まで 3 つの層を通る
    whole: true
    focus: [ue, enb, sgw, mme, pgw, pcscf, scscf, peer, peer-ue]
    checkpoint: true
    text: |
      無線アクセス、パケットコア、IMS の 3 つの層があり、その先に着信側の網と端末があります。
      パケットコアのうち MME は接続を制御し、S-GW と PDN GW は利用者のパケットを転送します。
  - id: default
    title: 信号はデフォルトベアラでパケットコアを通る
    show: [sig-ue-enb, sig-enb-sgw, sig-sgw-pgw]
    active: sig-sgw-pgw
    zoom: [enb, sgw, pgw]
    text: |
      ベアラはパケットコアが品質を制御する単位です（TS 23.401 V18.8.0 4.7.2.1）。
      デフォルトベアラは端末が網に接続したときに設定され、IMS の信号はこのベアラで運ばれます。
  - id: pcscf
    title: 信号は P-CSCF から IMS に入る
    show: [sig-pgw-pcscf]
    checkpoint: true
    text: |
      PDN GW は端末から見たパケットコアの出口です。
      P-CSCF は端末から見た IMS の最初の接続点です（TS 23.228 V18.12.0 4.6.1）。
  - id: ims
    title: 信号は S-CSCF を経て着信側の端末へ進む
    show: [sig-pcscf-scscf, sig-scscf-peer, sig-peer-ue]
    active: sig-scscf-peer
    checkpoint: true
    text: |
      S-CSCF は利用者を担当し、呼の信号を制御します（TS 23.228 V18.12.0 4.6.3）。
      その先は着信者のいる網の IMS で、そこから着信側の端末に届きます。
  - id: dedicated
    title: 通話が始まると音声用の専用ベアラができる
    show: [pgw-dedicated]
    focus: [pgw]
    zoom: [sgw, pgw, pcscf]
    text: |
      専用ベアラを求めるのは IMS です。P-CSCF が通話の信号から必要な音声の流れを読み取り、ポリシー制御の装置に伝えます。
      IMS は何を運ぶかを把握し、パケットコアはどのように運ぶかを受け持ちます。
  - id: voice
    title: 音声も PDN GW までは同じ経路を通る
    show: [rtp-ue-enb, rtp-enb-sgw, rtp-sgw-pgw]
    active: rtp-sgw-pgw
    zoom: [enb, sgw, pgw]
    checkpoint: true
    text: |
      音声のパケットは専用ベアラで優先して転送されます。遅延、ジッタ、パケット損失を網の側で小さくするためです。
      通る基地局、S-GW、PDN GW は信号と同じです。
  - id: split
    title: PDN GW を出たところで信号と音声が分かれる
    show: [pgw-forward]
    focus: [pgw]
    zoom: [pgw, pcscf, peer, peer-ue]
    text: PDN GW は宛先の IP アドレスでパケットを転送します。信号の宛先は P-CSCF で、音声の宛先は信号で決まった相手の側のアドレスです。
  - id: voice-out
    title: 音声は CSCF を通らずに着信側の端末へ進む
    show: [rtp-pgw-peer]
    focus: [pgw, peer-ue]
    zoom: [pgw, pcscf, scscf, peer, peer-ue]
    checkpoint: true
    text: |
      CSCF は信号を制御する装置で、音声のパケットは転送しません。
      網によっては音声を中継する装置を途中に置きますが、その場合も音声は CSCF を通りません。
  - id: range
    title: この実装が動かすのは IMS の部分
    whole: true
    active: ''
    detail: []
    checkpoint: true
    text: |
      帯の名前のとおり、この実装にある IMS のノードは実際に SIP と Diameter をやり取りします。
      パケットコアは 1 つのスタブがベアラを状態として保持するだけで、無線アクセスはありません。
```

この図は仕様の構成を描いた模式図です。4G（LTE）の装置の名前で描いています。着信側の網のパケットコアと無線アクセスは省いています。

| 層 | 4G（LTE）の装置 | 5G の装置 | 役割 |
| --- | --- | --- | --- |
| 無線アクセス | eNodeB | gNB | 無線で端末とパケットを送受信する |
| パケットコア | MME、S-GW、PDN GW | AMF、SMF、UPF | 端末を網に接続して IP アドレスを割り当て、品質を区別してパケットを転送する |
| IMS | P-CSCF、I-CSCF、S-CSCF、HSS | 同じ | 利用者を認証し、着信者を特定し、呼を制御する |

- 発信側の信号は登録で受け取った Service-Route に従って P-CSCF から自分の S-CSCF へ進むので、I-CSCF を通りません。I-CSCF と HSS は着信者のいる網で担当の S-CSCF を探すときに使われます。
- この実装のパケットコアは MME、S-GW、PDN GW、PCRF の役割を 1 つにまとめた EPC のスタブです。端末は HTTP の API で接続し、IP アドレスと P-CSCF のアドレスを受け取ります。パケット自体はベアラを通らず、Docker のネットワークを直接流れます。

> 本 [端末から着信先までの経路](../../../docs/book/ja/network-layers.md)、[網への接続と IMS への登録](../../../docs/book/ja/connect-then-register.md)
> 手順書 [VoLTE の呼の流れ](../../../docs/guide/ja/volte.md)
