---
title: 境界でつながる 2 つの IMS 網
footer: ims-practice 10. 2 つの網
lang: ja
format: visual
---

```ims-model
nodes:
  # 網 A（ims0、172.28.0.0/24）
  - {id: mmtel-a, label: MMTel AS, role: 付加サービスと会議, at: [0, 0]}
  - {id: dns-a, label: DNS-A, role: ENUM を返す, at: [0.9, 0]}
  - {id: ue-a1, label: UE A1, role: 発信する端末, at: [0, 1]}
  - {id: scscf-a, label: S-CSCF-A, role: 発信を受け持つ, at: [0.9, 1]}
  - id: ibcf-a
    label: IBCF-A
    role: 網 A の境界
    at: [1.8, 1]
    parts:
      - {id: inner, label: 内側の UA, at: [0, 0]}
      - {id: outer, label: 外側の UA, at: [1, 0]}
  - {id: ipsmgw-a, label: IP-SM-GW-A, role: 網 A の SMS の AS, at: [0, 2]}
  - {id: agw-a, label: IMS-AGW, role: 網 A の中継ノード, at: [0.9, 2]}
  - {id: trgw-a, label: TrGW-A, role: 網 A のメディア, at: [1.8, 2]}
  - {id: sc-a, label: SC-A, role: 網 A の SC, at: [0.9, 3]}
  - {id: dea-a, label: DEA-A, role: 網 A の Diameter, at: [1.8, 3]}
  # 網のあいだ（nni0、172.28.2.0/24）にいて、どちらの網にも属さないホスト
  - {id: host99, label: 172.28.2.99, role: 取り決めの外, at: [2.25, 0]}
  # 網 B（ims1、172.28.1.0/24）
  - {id: icscf-b, label: I-CSCF-B, role: 網 B の入口, at: [3.6, 0]}
  - id: hss-b
    label: HSS-B
    role: 加入者のデータ
    at: [4.5, 0]
    parts:
      - {id: sender, label: 送り手と登録, at: [0, 0]}
  - {id: ibcf-b, label: IBCF-B, role: 網 B の境界, at: [2.7, 1]}
  - {id: scscf-b, label: S-CSCF-B, role: 着信を受け持つ, at: [3.6, 1]}
  - {id: ue-b1, label: UE B1, role: 着信する端末, at: [4.5, 1]}
  - {id: trgw-b, label: TrGW-B, role: 網 B のメディア, at: [2.7, 2]}
  - {id: ipsmgw-b, label: IP-SM-GW-B, role: 網 B の SMS の AS, at: [3.7, 2]}
  - {id: dea-b, label: DEA-B, role: 網 B の Diameter, at: [2.7, 3]}
groups:
  - {id: net-a, label: 網 A（ims0）, nodes: [mmtel-a, dns-a, ue-a1, scscf-a, ibcf-a, ipsmgw-a, agw-a, trgw-a, sc-a, dea-a]}
  - {id: net-b, label: 網 B（ims1）, nodes: [icscf-b, hss-b, ibcf-b, scscf-b, ue-b1, trgw-b, ipsmgw-b, dea-b]}
events:
  # 境界の 4 つの参照点
  - id: mx
    rel: Mx
    from: scscf-a
    to: ibcf-a
    proto: SIP
  - id: ici
    rel: Ici
    from: ibcf-a
    to: ibcf-b
    proto: SIP
  - id: izi
    rel: Izi
    from: trgw-a
    to: trgw-b
    proto: RTP
  - id: ix
    rel: Ix
    from: ibcf-a
    to: trgw-a
    proto: HTTP
  # 通話。網 A から出ていくまで（手順 1 から 4）
  - id: inv-ue-s
    msg: INVITE
    from: ue-a1
    to: scscf-a
    proto: SIP
    note: (P-CSCF 経由)
    fields:
      - Request-URI: "`tel:+12025550151`"
      - 通る AS: 発信側のフィルタ条件の MMTel AS
  - id: enum-q
    msg: NAPTR
    from: scscf-a
    to: dns-a
    proto: DNS
    note: (問い合わせ)
    fields:
      - 名前: "`1.5.1.0.5.5.5.2.0.2.1.e164.arpa`"
  - id: enum-a
    msg: NAPTR
    from: dns-a
    to: scscf-a
    proto: DNS
    note: (応答)
    fields:
      - サービス: "`E2U+sip`"
      - 書き換えの結果: 網 B のドメインの SIP URI に `user=phone`
  - id: scscf-exit
    do: 自網の IBCF へ送る
    at: scscf-a
    fields:
      - 宛先のドメイン: 網 A のものではない
      - Route の先頭: "`sip:ibcf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr`"
      - Record-Route: 今までどおり自分を入れる
  - id: inv-s-ia
    msg: INVITE
    from: scscf-a
    to: ibcf-a.inner
    proto: SIP
    fields:
      - Request-URI: 番号の SIP URI に `user=phone`
      - Call-ID: 網 A のダイアログのもの
      - Via: 網 A のノードのものが並ぶ
  - id: ibcfa-exit
    do: 出口として要求を作り直す
    at: ibcf-a
    fields:
      - Route: 先頭から自分の URI を外す
      - 相手網: Request-URI のホストから `network-b.yaml` を選ぶ
      - 消すヘッダ: P-Charging-Function-Addresses
      - 番号とコーデック: 取り決めの形に直し、相手網が受けないものを外す
      - Max-Forwards: 1 つ減らす
  - id: trgw-add
    msg: Add
    from: ibcf-a
    to: trgw-a
    proto: HTTP
    note: (Ix)
    fields:
      - ターミネーション: "`core` は自網、`access` は相手網を向く"
      - コンテキスト: 呼に 1 つ
  - id: trgw-mod-a
    msg: Modify
    from: ibcf-a
    to: trgw-a
    proto: HTTP
    note: (Ix)
    fields:
      - core が送る先: 172.28.0.50。網 A のメディア中継ノード
      - 網のあいだの SDP に書くアドレス: 172.28.2.11
  - id: inv-nni
    msg: INVITE
    from: ibcf-a.outer
    to: ibcf-b
    proto: SIP
    note: (網のあいだ)
    fields:
      - Via: IBCF-A の外側の名前 1 つだけ
      - Call-ID: IBCF-A が作ったもの。CSeq は 1
      - Contact: 自分の外側の名前 `ibcf.nni.mnc001.example.net`
  # 通話。網 B に入ってから（手順 5 から 7）
  - id: ibcfb-entry
    do: 入口として要求を作り直す
    at: ibcf-b
    fields:
      - 送信元の 172.28.2.10: 網 A の取り決めの `sources` にある
      - Route: 先頭から自分の URI を外す
      - 次の宛先: 設定した I-CSCF
      - メディア: TrGW-B に通し、網 B の SDP は 172.28.1.91 を指す
  - id: inv-ib-i
    msg: INVITE
    from: ibcf-b
    to: icscf-b
    proto: SIP
    fields:
      - Via: IBCF-B の内側の名前 1 つだけ
      - Call-ID: IBCF-B が作ったもの
  - id: icscfb-tel
    do: Request-URI を tel URI に直す
    at: icscf-b
    fields:
      - 届いた Request-URI: 番号の SIP URI に `user=phone`
      - 直したあと: "`tel:+12025550151`"
      - 理由: HSS は UE B1 を tel URI で知っている
  - id: lir
    msg: LIR
    from: icscf-b
    to: hss-b
    proto: Cx
    fields:
      - Public-Identity: "`tel:+12025550151`"
  - id: lia
    msg: LIA
    from: hss-b
    to: icscf-b
    proto: Cx
    fields:
      - Server-Name: UE B1 が登録している S-CSCF
  - id: inv-i-sb
    msg: INVITE
    from: icscf-b
    to: scscf-b
    proto: SIP
    fields:
      - Request-URI: "`tel:+12025550151`"
  - id: inv-sb-ue
    msg: INVITE
    from: scscf-b
    to: ue-b1
    proto: SIP
    note: (P-CSCF 経由)
    fields:
      - 経路: UE B1 の Path に沿って網 B の P-CSCF へ
      - SDP: "`c=` は TrGW-B の 172.28.1.91"
  # 通話。answer が戻る（手順 7）
  - id: r183-ue-sb
    msg: "183"
    from: ue-b1
    to: scscf-b
    proto: SIP
    note: (answer)
    fields:
      - SDP: UE B1 のアドレスとポート
  - id: r183-sb-i
    msg: "183"
    from: scscf-b
    to: icscf-b
    proto: SIP
    note: (Via に沿って)
  - id: r183-i-ib
    msg: "183"
    from: icscf-b
    to: ibcf-b
    proto: SIP
  - id: r183-ib-ia
    msg: "183"
    from: ibcf-b
    to: ibcf-a
    proto: SIP
    note: (網のあいだ)
    fields:
      - SDP: "`c=` は 172.28.2.21。TrGW-B の網のあいだ側"
  - id: r183-ia-s
    msg: "183"
    from: ibcf-a
    to: scscf-a
    proto: SIP
    fields:
      - SDP: "`c=` は 172.28.0.91。TrGW-A の網 A 側"
  - id: r183-s-ue
    msg: "183"
    from: scscf-a
    to: ue-a1
    proto: SIP
    note: (P-CSCF 経由)
    fields:
      - SDP: "`c=` は 172.28.0.50。網 A のメディア中継ノード"
  # メディア（手順 9）
  - id: trgwb-mod
    msg: Modify
    from: ibcf-b
    to: trgw-b
    proto: HTTP
    note: (Ix)
    fields:
      - core が送る先: 172.28.1.100。UE B1
      - 網のあいだの SDP に書くアドレス: 172.28.2.21
  - id: trgwa-mod-back
    msg: Modify
    from: ibcf-a
    to: trgw-a
    proto: HTTP
    note: (Ix)
    fields:
      - access が送る先: 172.28.2.21。TrGW-B
      - 網 A へ渡す SDP に書くアドレス: 172.28.0.91
  - id: rtp-ue-agw
    msg: RTP
    from: ue-a1
    to: agw-a
    proto: RTP
    note: (音声)
  - id: rtp-agw-trgw
    msg: RTP
    from: agw-a
    to: trgw-a
    proto: RTP
  - id: rtp-nni
    msg: RTP
    from: trgw-a
    to: trgw-b
    proto: RTP
    note: (Izi)
  - id: rtp-trgw-ue
    msg: RTP
    from: trgw-b
    to: ue-b1
    proto: RTP
  # IBCF の 2 つの側
  - id: ia-inner
    val: 網 A の値
    note: Call-ID、Via、Contact
    at: ibcf-a.inner
  - id: ia-dialog
    val: 別のダイアログ
    note: Call-ID、tag、CSeq
    at: ibcf-a.outer
  - id: ia-name
    val: 外側の名前
    note: Via、Contact
    at: ibcf-a.outer
  - id: ia-new-request
    flow: 新しい要求
    from: ibcf-a.inner
    to: ibcf-a.outer
    fields:
      - 移るもの: Request-URI の相手の番号
      - 側ごとに別のもの: Call-ID、tag、CSeq、Via、Contact
  - id: ibcfa-legs
    do: 受け止めて、新しい要求を送る
    at: ibcf-a
    fields:
      - 内側の UA: 自網のアドレスで待つ
      - 外側の UA: 網のあいだのアドレスで待つ
      - 側ごとに別のもの: Call-ID、tag、CSeq、Via、Contact
  - id: ibcfb-legs
    do: 受け止めて、新しい要求を送る
    at: ibcf-b
    fields:
      - 受け止める側: 網のあいだのダイアログ
      - 新しく送る側: 網 B のダイアログ
  # 取り決めが食い違うとき
  - id: ibcfb-codec
    do: 取り決めが認めないコーデックを外す
    at: ibcf-b
    fields:
      - 網 B の取り決めの codecs: AMR-WB だけ
      - UE A1 の offer: PCMU
      - 残る音声のコーデック: 無い
  - id: r488
    msg: "488"
    from: ibcf-b
    to: ibcf-a
    proto: SIP
    note: (Not Acceptable Here)
  - id: inv-nni-local
    msg: INVITE
    from: ibcf-a
    to: ibcf-b
    proto: SIP
    note: (国内形式の番号)
    fields:
      - Request-URI: "`phone-context=+1` の付いた国内形式の番号"
      - 網 A の取り決め: "`network-b-local-numbers.yaml` はそのまま通す"
  - id: ibcfb-number
    do: 国際形式でない番号を断る
    at: ibcf-b
    fields:
      - 網 B の取り決め: 国際形式の番号だけを認める
      - 返す応答: 404（Not Found）。局所的な方針による
  - id: r404
    msg: "404"
    from: ibcf-b
    to: ibcf-a
    proto: SIP
    note: (Not Found)
  # 相手網でない送信元からの要求
  - id: inv-99
    msg: INVITE
    from: host99
    to: ibcf-a
    proto: SIP
    note: (取り決めの外から)
  - id: msg-99
    msg: MESSAGE
    from: host99
    to: ibcf-a
    proto: SIP
    note: (取り決めの外から)
  - id: ibcfa-screen
    do: 入れてよいかを問い合わせる
    at: ibcf-a
    fields:
      - 問い合わせる側: SIP のスタックが `IBCF.Screen` を呼ぶ
      - 送信元のアドレス: どの相手網の `sources` にも無い
      - スタックの動き: トランザクションも応答も作らずに捨てる
  # 網をまたぐショートメッセージ。2 つの DEA を通る S6c と SGd
  - id: sms-ue-ip
    msg: MESSAGE
    from: ue-a1
    to: ipsmgw-a
    proto: SIP
    note: (CSCF 経由)
    fields:
      - Request-URI: "`tel:+12025550100`。SC の PSI"
      - 本文: TP-DA が `+12025550151` の SMS-SUBMIT
  - id: sms-ofr
    msg: OFR
    from: ipsmgw-a
    to: sc-a
    proto: Diameter
    note: (SGd)
  - id: sc-range
    do: 番号の網を引く
    at: sc-a
    fields:
      - 番号: "`+12025550151`"
      - 番号の先頭に一致する最も長い範囲: "`+1202555015`。MCC 001、MNC 02 で、SC の網ではない"
      - Destination-Realm: "`epc.mnc002.mcc001.3gppnetwork.org`（TS 23.003 19.2）"
      - Destination-Host: 入れない。SC はその HSS の名前を知らない
  - id: sms-srr-sc
    msg: SRR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (S6c)
  - id: dea-a-from
    do: 要求が来た相手を記録する
    at: dea-a
    fields:
      - 記録するもの: 要求の Hop-by-Hop Identifier と、要求が来た相手
  - id: dea-a-route
    do: realm で中継する
    at: dea-a
    fields:
      - その realm の経路: DEA-B。どのアプリケーションでも
      - 追加するもの: 要求が来た相手である SC の Route-Record
      - そのまま渡すもの: SC の Origin-Host と Session-Id
  - id: sms-srr-nni
    msg: SRR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (網のあいだ)
  - id: sms-srr-hss
    msg: SRR
    from: dea-b
    to: hss-b.sender
    proto: Diameter
    fields:
      - DEA-B の経路: "`epc.mnc002.mcc001.3gppnetwork.org` の S6c は HSS へ"
      - Route-Record: SC と DEA-A
  - id: hss-b-from
    val: DEA-B
    note: 要求が来た相手
    at: hss-b.sender
    fields:
      - 送り手: CER の Origin-Host で分かる
      - HSS から見た realm: 自網のドメインに加えて自分で処理するもの
  - id: hss-b-reg
    val: IP-SM-GW
    note: UE B1 に登録された
    at: hss-b.sender
    fields:
      - UE B1: IP-SM-GW が登録されている
      - 問い合わせが来た相手: DEA-B で、その IP-SM-GW ではない
  - id: sms-srr-fwd
    msg: SRR
    from: hss-b
    to: ipsmgw-b
    proto: Diameter
    note: (回したもの)
    fields:
      - HSS がすること: プロキシとして、登録された IP-SM-GW に問い合わせを回す
      - Destination-Host: "`ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`"
      - Route-Record: SC、DEA-A、DEA-B。来た相手ごとに 1 つ
  - id: sms-sra-ip
    msg: SRA
    from: ipsmgw-b
    to: hss-b.sender
    proto: Diameter
    fields:
      - IP-SM-GW-Name: サービングノードとしての自分の名前
      - User-Name: UE B1 の IMSI に代わる MT Correlation ID
  - id: sms-sra-hss
    msg: SRA
    from: hss-b
    to: dea-b
    proto: Diameter
    fields:
      - 送り先: HSS が問い合わせを受け取った相手の DEA-B
  - id: sms-sra-nni
    msg: SRA
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (網のあいだ)
    fields:
      - 送り先: DEA-B が要求を受け取った相手の DEA-A
  - id: dea-a-back
    do: 待っている要求に結び付ける
    at: dea-a
    fields:
      - 手がかり: DEA-A が DEA-B への接続で付けた Hop-by-Hop Identifier
      - 経路表: 引かない。応答は要求をたどって戻る
  - id: sms-sra-sc
    msg: SRA
    from: dea-a
    to: sc-a
    proto: Diameter
    fields:
      - Hop-by-Hop Identifier: SC-A が付けた要求の値に戻す
      - 送り先: 待っている要求が来た相手の SC-A
      - Result-Code と中身: 応答したノードが書いたまま
  - id: sms-tfr-sc
    msg: TFR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (SGd)
    fields:
      - Destination-Host: "`ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`。SRA が示したノード"
      - Destination-Realm: "`ims.mnc002.mcc001.3gppnetwork.org`"
      - User-Name: MT Correlation ID
  - id: sms-tfr-nni
    msg: TFR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (網のあいだ)
    fields:
      - SM-RP-UI: SMS-DELIVER。Wireshark がデコードする
  - id: dea-b-host
    do: Destination-Host に送る
    at: dea-b
    fields:
      - Destination-Host: "`ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`。DEA-B に接続している相手（RFC 6733 6.1.5）"
      - 経路表の送り先: Destination-Host の相手のあとに試す
  - id: sms-tfr-ip
    msg: TFR
    from: dea-b
    to: ipsmgw-b
    proto: Diameter
  - id: sms-deliver-ue
    msg: MESSAGE
    from: ipsmgw-b
    to: ue-b1
    proto: SIP
    note: (SMS-DELIVER、CSCF 経由)
    fields:
      - 利用者: MT Correlation ID で引く
      - RP-OA: 網 A の SC、`12025550100`
      - UE B1 のログ: 送信者は `+12025550101`
  - id: sms-dr
    msg: MESSAGE
    from: ue-b1
    to: ipsmgw-b
    proto: SIP
    note: (delivery report)
  - id: sms-tfa-ip
    msg: TFA
    from: ipsmgw-b
    to: dea-b
    proto: Diameter
    fields:
      - Result-Code: 2001。ショートメッセージは届いた
  - id: sms-tfa-nni
    msg: TFA
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (網のあいだ)
  - id: sms-tfa-sc
    msg: TFA
    from: dea-a
    to: sc-a
    proto: Diameter
  - id: sms-report-tfr
    msg: TFR
    from: sc-a
    to: ipsmgw-a
    proto: Diameter
    note: (status report)
  - id: sms-report-ue
    msg: MESSAGE
    from: ipsmgw-a
    to: ue-a1
    proto: SIP
    note: (status report、CSCF 経由)
    fields:
      - TP-ST: 0。SME がショートメッセージを受け取った
  # UE B1 が受けないショートメッセージ
  - id: abs-msg
    msg: MESSAGE
    from: ipsmgw-b
    to: ue-b1
    proto: SIP
    note: (SMS-DELIVER、CSCF 経由)
  - id: abs-480
    msg: "480"
    from: ue-b1
    to: ipsmgw-b
    proto: SIP
    note: (Temporarily Unavailable)
  - id: abs-tfa-ip
    msg: TFA
    from: ipsmgw-b
    to: dea-b
    proto: Diameter
    fields:
      - Experimental-Result-Code: DIAMETER_ERROR_ABSENT_USER（5550）
  - id: abs-tfa-nni
    msg: TFA
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (網のあいだ)
  - id: abs-tfa-sc
    msg: TFA
    from: dea-a
    to: sc-a
    proto: Diameter
  - id: abs-rdr-ip
    msg: RDR
    from: ipsmgw-b
    to: hss-b
    proto: Diameter
    fields:
      - SM-Delivery-Cause: ABSENT_USER
      - SC-Address: "`12025550100`。網 A の SC"
  - id: hss-b-keep
    do: SC のアドレスを残す
    at: hss-b
    fields:
      - UE B1 の message waiting data: "`12025550100`"
      - UNRI: 立てる
  - id: abs-rdr-sc
    msg: RDR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (SMS-GMSC の報告)
    fields:
      - Destination-Realm: "`epc.mnc002.mcc001.3gppnetwork.org`。SRR と同じ"
  - id: abs-rdr-nni
    msg: RDR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (網のあいだ)
  - id: abs-rdr-hss
    msg: RDR
    from: dea-b
    to: hss-b
    proto: Diameter
  - id: hss-b-ignore
    do: 応答するが、中身は使わない
    at: hss-b
    fields:
      - 使う報告: IP-SM-GW のもの（TS 23.204 6.5a の手順 19）
  - id: abs-register
    msg: REGISTER
    from: ue-b1
    to: ipsmgw-b
    proto: SIP
    note: (第三者、S-CSCF 経由)
  - id: abs-ready
    msg: Ready-For-SM
    from: ipsmgw-b
    to: hss-b
    proto: Diameter
  - id: abs-alr-hss
    msg: ALR
    from: hss-b
    to: dea-b
    proto: Diameter
    fields:
      - Destination-Host: "`sc.ims.mnc001.mcc001.3gppnetwork.org`。`service_centres` から"
      - Destination-Realm: "`ims.mnc001.mcc001.3gppnetwork.org`。網 B の realm ではない"
      - DEA-B に送る理由: SC の realm が網 B のものではない
  - id: abs-alr-nni
    msg: ALR
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (網のあいだ)
  - id: abs-alr-sc
    msg: ALR
    from: dea-a
    to: sc-a
    proto: Diameter
    note: (SC が開いた接続)
  - id: abs-tfr2-sc
    msg: TFR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (新しい SRR のあと)
  - id: abs-tfr2-nni
    msg: TFR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (網のあいだ)
  - id: abs-tfr2-ip
    msg: TFR
    from: dea-b
    to: ipsmgw-b
    proto: Diameter
  - id: abs-msg2
    msg: MESSAGE
    from: ipsmgw-b
    to: ue-b1
    proto: SIP
    note: (待っていたショートメッセージ)
  # 境界を越える会議
  - id: conf-inv-m-s
    msg: INVITE
    from: mmtel-a
    to: scscf-a
    proto: SIP
    note: (フォーカス)
    fields:
      - Request-URI: "`tel:+12025550151`"
      - Route: 自網の S-CSCF に `orig` を付ける
      - Contact: 会議の URI に `isfocus`
  - id: conf-inv-s-ia
    msg: INVITE
    from: scscf-a
    to: ibcf-a
    proto: SIP
    fields:
      - P-Asserted-Identity: S-CSCF が担当する PSI の会議の URI
  - id: conf-inv-nni
    msg: INVITE
    from: ibcf-a
    to: ibcf-b
    proto: SIP
    note: (網のあいだ)
    fields:
      - Contact: 届いたまま。`isfocus` が付いている
      - Record-Route: IBCF-A が自分の外側の名前を入れる
      - 網のあいだの Record-Route: これだけ
  - id: conf-inv-ib-i
    msg: INVITE
    from: ibcf-b
    to: icscf-b
    proto: SIP
    fields:
      - Contact: 届いたまま。`isfocus` が付いている
      - Record-Route: IBCF-B が自分の内側の名前を入れる
  - id: conf-sub
    msg: SUBSCRIBE
    from: scscf-b
    to: ibcf-b
    proto: SIP
    note: (ダイアログの外)
    fields:
      - Request-URI: 会議の URI
  - id: ibcfb-sub
    do: ダイアログの外の購読を断る
    at: ibcf-b
    fields:
      - 返す応答: 403（Forbidden）。局所的な方針による
      - 参加者: 会議のセッションのダイアログで購読し直す
  - id: conf-403
    msg: "403"
    from: ibcf-b
    to: scscf-b
    proto: SIP
    note: (Forbidden)
  # 1 つの通話の 4 つのダイアログ
  - id: dlg1-inv
    msg: INVITE
    from: ue-a1
    to: mmtel-a
    proto: SIP
    note: (ダイアログ 1、網 A)
    fields:
      - Call-ID: UE A1 が作ったもの
  - id: dlg2-inv
    msg: INVITE
    from: mmtel-a
    to: ibcf-a
    proto: SIP
    note: (ダイアログ 2、網 A)
    fields:
      - Call-ID: MMTel AS が作ったもの
  - id: dlg3-inv
    msg: INVITE
    from: ibcf-a
    to: ibcf-b
    proto: SIP
    note: (ダイアログ 3、網のあいだ)
    fields:
      - Call-ID: IBCF-A が作ったもの
  - id: dlg4-inv
    msg: INVITE
    from: ibcf-b
    to: ue-b1
    proto: SIP
    note: (ダイアログ 4、網 B)
    fields:
      - Call-ID: IBCF-B が作ったもの
```

---

# 境界でつながる 2 つの IMS 網

（IBCF と TrGW、事業者どうしの取り決め、網をまたぐ通話とショートメッセージ）

---

[layout: summary]

## このデッキで分かること

最初の問い。通話がほかの事業者の網へ出ていきます。相手の事業者には、こちらの網の何が見えるのでしょうか。見えるのは、利用者の番号とドメインと、境界にあるノードの外側の名前とアドレスだけです。網の中のノードのアドレスと名前は見えません。

- 境界に立つノード。SIP を受け持つ IBCF、メディアを受け持つ TrGW、ショートメッセージの Diameter を受け持つ DEA。
- 2 つの網をつなぐ参照点と、IBCF を自網につなぐ参照点。
- 境界が B2BUA である理由と、それによって隠れるもの。
- 事業者どうしの取り決めが決めることと、2 つの取り決めが食い違うと何が失敗するか。
- 通話、ショートメッセージ、どの相手網でもない送信元からの要求が、3 つのキャプチャのどこに写るか。

> 手順書 [IMS 網どうしを相互接続する](../../../docs/guide/ja/interconnect.md)（`docs/guide/ja/interconnect.md`）
> 仕様の版は手順書の冒頭にあります。TS 24.229 V20.1.0、TS 29.165 V20.0.0、TS 23.204 V19.1.0、TS 24.341 V19.0.0、TS 23.040 V20.0.0、TS 29.338 V19.3.0、TS 23.003 V20.1.0、GSMA IR.88 v28.0、TS 32.409 V19.0.0、TS 24.147 V19.0.0、RFC 3261、RFC 3312、RFC 3966、RFC 6733 などです。
> 本 [網間接続](../../../docs/book/ja/interconnect.md)、[携帯のアクセスと、別の事業者の網](../../../docs/book/ja/access-and-borders.md)

---

## 2 つの網

```ims-scene
id: networks
nodes: [mmtel-a, dns-a, ue-a1, scscf-a, ibcf-a, ipsmgw-a, agw-a, trgw-a, sc-a, dea-a, icscf-b, hss-b, ibcf-b, scscf-b, ue-b1, trgw-b, ipsmgw-b, dea-b]
lead: 2 つの網をつなぐのは境界のノードだけです。網の中のノードは、相手網のノードに直接は届きません。
steps:
  - id: net-a
    title: 網 A はほかのデッキで使ってきた網
    focus: [mmtel-a, dns-a, ue-a1, scscf-a, ibcf-a, ipsmgw-a, agw-a, trgw-a, sc-a, dea-a]
    whole: true
    checkpoint: true
    text: |
      ドメインは `ims.mnc001.mcc001.3gppnetwork.org`、UE A1 の番号は `+1-202-555-0101` です。
      このデッキに出てくるノードだけを描いています。P-CSCF と HSS もこれまでどおりいます。
  - id: net-b
    title: 網 B は相手の事業者の網
    focus: [icscf-b, hss-b, ibcf-b, scscf-b, ue-b1, trgw-b, ipsmgw-b, dea-b]
    whole: true
    checkpoint: true
    text: |
      同じイメージを別のドメイン、別の番号、別の加入者で動かします。
      シナリオに要る最小限のノードだけです。MMTel AS、EPC と PCRF、P-CSCF のメディア中継ノード、ラボはありません。
  - id: border
    title: 網のあいだにつながるのは境界のノードだけ
    focus: [ibcf-a, trgw-a, dea-a, ibcf-b, trgw-b, dea-b]
    zoom: [ibcf-a, trgw-a, dea-a, ibcf-b, trgw-b, dea-b]
    checkpoint: true
    text: |
      ブリッジ `nni0` にいるのは、両方の網の IBCF、TrGW、DEA です。
      IBCF は SIP を、TrGW はメディアを、DEA はショートメッセージの Diameter を運びます。
  - id: both
    title: どの信号も境界を通る
    focus: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      網 A のノードは網 B のノードのアドレスに届きません。通話もショートメッセージも境界を通ります。
      キャプチャはブリッジごとに 1 つです。
```

```text
      網 A（ims0）            網のあいだ（nni0）         網 B（ims1）
     172.28.0.0/24              172.28.2.0/24           172.28.1.0/24

  S-CSCF --- IBCF-A (.90) --- .10 -- Ici -- .20 --- IBCF-B (.90) --- I-CSCF
     agw --- TrGW-A (.91) --- .11 -- Izi -- .21 --- TrGW-B (.91) --- UE B1
      SC --- DEA-A  (.92) --- .12 - Diameter - .22 --- DEA-B  (.92) --- HSS
```

- 網 A は `compose.yaml` の網で、ほかのデッキで使ってきた網です。網 B は別の事業者が持つ 2 つ目の IMS で、同じイメージを別のドメイン、別の番号、別の加入者で動かします。
- 網のあいだのブリッジには IBCF、TrGW、DEA しかつながっていません。網 A の中のノードは、網 B の中のノードに直接は届きません。
- 網 B は、シナリオに要る最小限のノードだけです。MMTel AS、EPC と PCRF、P-CSCF のメディア中継ノード、ラボはありません。
- キャプチャはブリッジごとに 1 つです。網 A は `captures/`、網 B は `captures/b/`、網のあいだは `captures/nni/` にあります。

> 手順書 [「2 つの網」](../../../docs/guide/ja/interconnect.md#2-つの網)

---

## IBCF は B2BUA

```ims-scene
id: legs
nodes: [scscf-a, ibcf-a, ibcf-b]
lead: IBCF は側ごとに UA を 1 つ持ちます。届いた要求はそこで終わり、もう一方の側には IBCF 自身の新しい要求が出ていきます。
steps:
  - id: sides
    title: 2 つの側で待つ
    focus: [ibcf-a]
    zoom: [scscf-a, ibcf-a, ibcf-b]
    text: |
      内側の UA は自網のアドレス 172.28.0.90 で、外側の UA は網のあいだのアドレス 172.28.2.10 で待ちます。
      どちらも標準のポート 5060 です。
  - id: exit
    title: 内側に届いた要求は出口を通って出ていく
    open: ibcf-a
    show: [inv-s-ia, ia-inner]
    active: inv-s-ia
    checkpoint: true
    text: |
      網から出ていく要求なので、IBCF-A はこの要求の出口です（TS 24.229 5.10.2）。
      S-CSCF は `orig` の側の扱いを終えて、自網の IBCF へ送っています。
  - id: b2bua
    title: 届いた側で受け止め、もう一方の側で送り直す
    open: ibcf-a
    show: [ia-new-request, ia-dialog, ia-name]
    active: ia-new-request
    focus: [ibcf-a]
    text: |
      IBCF-A は届いた要求を網 A とのダイアログで受け止めます。
      網 B へ出ていくのは網 B とのダイアログで送る IBCF-A 自身の要求です。
  - id: entry
    title: 外側に届いた要求は入口を通って入ってくる
    show: [inv-nni]
    focus: [ibcf-b]
    checkpoint: true
    text: |
      網のあいだの要求は IBCF-B の外側に届きます。網に入ってくる要求なので、IBCF-B はその入口です（5.10.3）。
      網 A のノードの Via、Route、Record-Route、Contact は、この要求に 1 つも入っていません。
  - id: hidden
    title: 網のあいだの要求が持つもの
    open: ibcf-a
    only: [inv-s-ia, inv-nni, ia-inner, ia-dialog, ia-name]
    active: inv-nni
    detail: [inv-nni]
    checkpoint: true
    text: |
      一方の網の中でメッセージを運ぶための値は、相手網とのダイアログに入りません。
      B2BUA はこうして自網の構成を隠します。
```

- TS 29.165 は、IMS 網どうしのあいだのインタフェースを II-NNI と呼びます。そこに立つノードが IBCF で、側ごとに UA を 1 つ持ちます。内側の UA は自網のアドレスで、外側の UA は網のあいだのアドレスで待ちます。
- 内側に届いた要求は網から出ていくので、IBCF はその**出口**です（TS 24.229 5.10.2）。外側に届いた要求は網に入ってくるので、IBCF はその**入口**です（5.10.3）。
- IBCF は、届いた要求を送ってきた側とのダイアログで受け止め、もう一方の側とのダイアログで新しい要求を送ります（TS 24.229 5.10.5、TS 29.165 5.2.1）。ダイアログごとに Call-ID、tag、CSeq、Via、Contact が別々です。
- 一方の網の中でメッセージを運ぶための値は、相手網とのダイアログに入りません。B2BUA は、こうして自網の構成を隠します。
- TrGW は、ここでも役割 `agw` のメディア中継ノードです。ターミネーション `core` は自網を、`access` は相手網の TrGW を向きます。

> 手順書 [「IBCF と TrGW の仕事」](../../../docs/guide/ja/interconnect.md#ibcf-と-trgw-の仕事)

---

## 境界の 4 つの参照点

```ims-scene
id: refpoints
nodes: [scscf-a, ibcf-a, trgw-a, ibcf-b, trgw-b]
lead: 2 つは網と網のあいだにあり、2 つは 1 つの網の中にあります。II-NNI を作るのはあいだの 2 つです。
steps:
  - id: mx
    title: Mx は CSCF と自網の IBCF のあいだ
    show: [mx]
    text: |
      SIP を運びます。S-CSCF の設定 `ibcf` が指定し、出ていく要求の Route の先頭に載ります。
      1 つの網の中にある参照点です（TS 29.165 3.2）。
  - id: ici
    title: Ici は 2 つの網にある IBCF のあいだ
    show: [ici]
    checkpoint: true
    text: |
      網のあいだの SIP です。SDP 付きの INVITE は 1300 バイトを超えるので、TCP で送ります（RFC 3261 18.1.1）。
  - id: izi
    title: Izi は 2 つの網にある TrGW のあいだ
    show: [izi]
    checkpoint: true
    text: |
      境界を越える RTP が流れます。Ici と Izi の 2 つが II-NNI です（TS 29.165 5.1）。
  - id: ix
    title: Ix は IBCF と自網の TrGW のあいだ
    show: [ix]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a, ibcf-b, trgw-b]
    checkpoint: true
    text: |
      標準では H.248 です（TS 29.238）。ここでは、P-CSCF が中継ノードに使うのと同じ HTTP の制御 API です。
      これも 1 つの網の中にある参照点です。
```

| 参照点 | どこの間か | このプロジェクトでは |
| --- | --- | --- |
| Mx | CSCF と自網の IBCF | SIP。S-CSCF の設定 `ibcf` が指定し、Route の先頭に載ります。 |
| Ici | 2 つの網の IBCF | 網のあいだの SIP。SDP 付きの INVITE は 1300 バイトを超えるので TCP で送ります（RFC 3261 18.1.1）。 |
| Izi | 2 つの網の TrGW | 境界を越える RTP。 |
| Ix | IBCF と自網の TrGW | 標準では H.248（TS 29.238）。ここでは P-CSCF が中継ノードに使うのと同じ HTTP の制御 API です。 |

- Ici と Izi が II-NNI です（TS 29.165 5.1）。Mx と Ix は 1 つの網の中にあります（TS 29.165 3.2）。
- 網の地図のデッキが、この 4 つを地図の上に描いています。このデッキは、そこを流れるものを見ます。

> 手順書 [「IBCF と TrGW の仕事」](../../../docs/guide/ja/interconnect.md#ibcf-と-trgw-の仕事)

---

## 網 A から網 B への通話

```ims-scene
id: overview
view: ladder
nodes: [ue-a1, scscf-a, ibcf-a, ibcf-b, icscf-b, hss-b, scscf-b, ue-b1]
lead: 1 つの通話が、2 つの網と、そのあいだのリンクに分かれて進みます。境界では、要求がいったん終わって作り直されます。
steps:
  - id: out
    title: 網 A の中を進み、境界まで届く（1 から 3）
    show: [inv-ue-s, inv-s-ia]
    detail: []
    whole: true
    checkpoint: true
    text: |
      UE A1 はいつもの通話と同じように番号へ INVITE を送ります。P-CSCF と MMTel AS はこの図に出していません。
      S-CSCF は、番号が自網のものでないと分かると、自網の IBCF へ送ります。あいだの ENUM も図には出していません。
  - id: across
    title: 境界を越え、網 B の入口へ（4、5）
    show: [inv-nni, inv-ib-i]
    detail: []
    whole: true
    checkpoint: true
    text: |
      網のあいだの INVITE は IBCF-A 自身のもので、網 B へ入る INVITE は IBCF-B 自身のものです。
      各 IBCF は届いたダイアログを終え、自分のダイアログを始めます。この図に出していない MMTel AS のダイアログを入れると、通話全体で 4 つです。
  - id: find
    title: 網 B が着信者を探す（6）
    show: [lir, lia, inv-i-sb, inv-sb-ue]
    active: lir
    detail: []
    whole: true
    checkpoint: true
    text: |
      I-CSCF は番号を tel URI に直してから HSS に問い合わせ、UE B1 の S-CSCF を教わります。
      そこから先は網 B の中のいつもの着信です。
  - id: answer
    title: answer が UE A1 まで戻る（7）
    only: [r183-ue-sb, r183-sb-i, r183-i-ib, r183-ib-ia, r183-ia-s, r183-s-ue]
    active: r183-s-ue
    detail: []
    whole: true
    checkpoint: true
    text: |
      183 は Via に沿って戻るので、Record-Route を付けていない I-CSCF も通ります。
      各 IBCF は受け取った 183 をもう一方のダイアログで、自分の 183 として渡します。
  - id: rest
    title: PRACK、ACK、BYE はダイアログごとにある
    only: [inv-s-ia, inv-nni, inv-ib-i]
    active: inv-nni
    detail: []
    whole: true
    checkpoint: true
    text: |
      4 つのダイアログには、それぞれの PRACK、ACK、BYE があります（8）。図にない 4 つめは、UE A1 と MMTel AS のあいだです。
      RTP は UE A1、網 A のメディア中継ノード、TrGW-A、TrGW-B、UE B1 の順に流れます（9）。
```

```ladder
UE A1, S-CSCF, DNS-A, IBCF-A, IBCF-B, I-CSCF, UE B1
UE A1 -> S-CSCF: INVITE tel:+12025550151。P-CSCF と MMTel AS を通る // 1
S-CSCF <-> DNS-A: ENUM。網 B のドメインの SIP URI が返る // 2
S-CSCF -> IBCF-A: INVITE。Route の先頭に IBCF // 3
IBCF-A -> IBCF-B: 網のあいだの INVITE。IBCF-A 自身のダイアログ // 4
IBCF-B -> I-CSCF: INVITE。番号は SIP URI のまま // 5
I-CSCF -> UE B1: INVITE tel:+12025550151。S-CSCF と P-CSCF を通る // 6
UE A1 <-- S-CSCF <-- IBCF-A <-- IBCF-B <-- I-CSCF <-- UE B1: answer を載せた 183 // 7
```

- S-CSCF は、AS がもう残っていない段階で番号を ENUM で変換し（TS 24.229 5.4.3.2 step 10）、自網のドメインでない宛先を自網の IBCF へ送ります（step 11）。
- 網 B の HSS は UE B1 を tel URI で知っているので、I-CSCF は LIR の前に Request-URI を tel URI に置き換えます（TS 24.229 5.3.2.1 item 1 b）。
- PRACK、ACK、BYE はダイアログごとに別々です。RTP は UE A1 から網 A のメディア中継ノード、TrGW-A、TrGW-B を通って UE B1 に届きます。
- どちらの UE も相手網を知りません。UE A1 の相手は 172.28.0.50、UE B1 の相手は 172.28.1.91 です。

> 手順書 [「網 A から網 B への通話」](../../../docs/guide/ja/interconnect.md#網-a-から網-b-への通話)

---

## 網 A が相手網を見つけて送り出す（1〜4）

```ims-scene
id: exit
nodes: [dns-a, ue-a1, scscf-a, ibcf-a, trgw-a, ibcf-b]
lead: 番号が相手網のものだと分かるのは ENUM の応答からです。そこから先の宛先は自網の IBCF です。
steps:
  - id: invite
    title: UE A1 が番号に電話をかける
    show: [inv-ue-s]
    checkpoint: true
    text: |
      いつもの通話と同じ INVITE です。P-CSCF を通り、発信側のフィルタ条件で MMTel AS を通ってから S-CSCF に戻ります。
      ここまでは、番号が別の網のものだと誰も知りません。
  - id: enum
    title: ENUM で網 B のドメインが分かる
    hide: [inv-ue-s]
    show: [enum-q, enum-a]
    active: enum-a
    detail: [enum-q, enum-a]
    zoom: [dns-a, scscf-a, ibcf-a]
    checkpoint: true
    text: |
      呼び出す AS が残っていないので、S-CSCF は番号を ENUM で変換します。
      レコードに書いてあるのは番号で、加入者のプライベートユーザ識別子ではありません。
  - id: route
    title: S-CSCF が自網の IBCF を Route の先頭に入れる
    show: [scscf-exit]
    focus: [scscf-a]
    zoom: [dns-a, scscf-a, ibcf-a]
    text: |
      ドメインが自網のものでないので、相互接続の機能を持つ自網の IBCF を通します。
      設定 `ibcf` が無ければ、S-CSCF は網 B のドメインに自分で送ろうとして、どこにも届きません。
  - id: arrive
    title: 要求が IBCF-A の内側に届く
    hide: [enum-q, enum-a]
    show: [inv-s-ia]
    checkpoint: true
    text: S-CSCF は今までどおり Record-Route に自分を入れているので、ダイアログの中の要求も S-CSCF を通ります。
  - id: border
    title: IBCF-A が出口として要求を作り直す
    show: [ibcfa-exit]
    focus: [ibcf-a]
    zoom: [scscf-a, ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      届いた要求のコピーに、相手網との取り決めを当てます。
      何をコピーし、何を消し、どう書き換えるかは、この取り決めが決めます。
  - id: trgw
    title: 自網の TrGW にコンテキストを作る
    show: [trgw-add]
    detail: [trgw-add]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a]
    checkpoint: true
    text: |
      呼のメディアは、両方の網に面した 2 つのターミネーションを通ります。
      コンテキストは呼に 1 つで、最初の SDP を見たときに確保します。
  - id: trgw-sdp
    title: 側ごとにアドレスを書き分ける
    hide: [trgw-add]
    show: [trgw-mod-a]
    detail: [trgw-mod-a]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a]
    checkpoint: true
    text: |
      中継ノードは両方のターミネーションに同じアドレスを書くので、IBCF が側ごとに書き分けます。
      網のあいだへ出ていく SDP には、TrGW-A が網のあいだ側に持つアドレスが入ります。
  - id: send
    title: IBCF-A が自分の INVITE を網のあいだへ送る
    only: [inv-s-ia, inv-nni]
    detail: [inv-nni]
    checkpoint: true
    text: |
      Route には取り決めに書かれた相手網の入口 IBCF-B が入ります。
      Record-Route に自分は入れません。網 B からの要求は Contact で IBCF-A に届きます。
```

一方のダイアログから他方へ何をコピーするかは、相手網との取り決め（相互接続プロファイル）が決めます。

| 何をするか | 参照 |
| --- | --- |
| 信頼ドメインの外に出してはいけないヘッダを消す | TS 24.229 4.4 |
| メソッド、option tag、ヘッダを調べる | TS 24.229 5.10.6 |
| 番号を取り決めの形式に直す | TS 29.165 8.1 |
| 相手網が受けないコーデックを SDP から外す | TS 29.165 7.1 |
| メディアを TrGW に通し、そのアドレスを SDP に書く | TS 24.229 6.7.1.4.1 |

- 2 つの事業者には取り決めがあるので、互いに相手の信頼ドメインに入っています（`trusted: true`、TS 24.229 4.4.1）。P-Asserted-Identity は境界を越え、UE B1 には誰からの着信かが分かります（4.4.2）。
- P-Charging-Function-Addresses は越えません（5.10.2.2 step 9）。`trusted: false` にすると、UE B1 には発信者の番号が付かないまま着信します。

> 手順書 [2](../../../docs/guide/ja/interconnect.md#2-enum-で網-b-が分かる)、[3](../../../docs/guide/ja/interconnect.md#3-s-cscf-が-ibcf-a-に送る)、[4](../../../docs/guide/ja/interconnect.md#4-ibcf-a-が出口として働く)、[「信頼ドメイン」](../../../docs/guide/ja/interconnect.md#信頼ドメイン)

---

## 網 B に入って UE B1 に届くまで（5〜7）

```ims-scene
id: entry
nodes: [ibcf-a, ibcf-b, trgw-b, icscf-b, hss-b, scscf-b, ue-b1]
lead: 相手網から来た要求だと分かるのは送信元のアドレスからです。そこから先は網 B の中のいつもの着信です。
steps:
  - id: arrive
    title: 要求が IBCF-B の外側に届く
    show: [inv-nni]
    zoom: [ibcf-a, ibcf-b, icscf-b]
    checkpoint: true
    text: 送信元は IBCF-A が網のあいだに持つアドレスです。網 B の中からは、この要求が見えません。
  - id: border
    title: IBCF-B が入口として要求を作り直す
    show: [ibcfb-entry]
    focus: [ibcf-b]
    zoom: [ibcf-a, ibcf-b, icscf-b]
    checkpoint: true
    text: |
      送信元のアドレスで相手網が分かるので、網 A との取り決めを当てます。
      Route はもう残っていないので、次の宛先は設定した I-CSCF です。
  - id: icscf
    title: 要求が網 B の入口に入る
    show: [inv-ib-i]
    text: ここから先は網 B の中です。Via も Call-ID も、IBCF-B が作ったものだけです。
  - id: tel
    title: I-CSCF が Request-URI を tel URI に直す
    show: [icscfb-tel]
    focus: [icscf-b]
    zoom: [icscf-b, hss-b, scscf-b]
    checkpoint: true
    text: |
      相手網からの番号は `user=phone` の付いた SIP URI で届きます。
      HSS はこの形では利用者を知らないので、問い合わせる前に tel URI に直します。
  - id: lir
    title: HSS に着信者の所在を問い合わせる（LIR と LIA）
    show: [lir, lia]
    active: lia
    detail: [lia]
    zoom: [icscf-b, hss-b, scscf-b]
    text: 登録と通話のデッキと同じ Cx の問い合わせです。網 A からの通話でも変わりません。
  - id: deliver
    title: 網 B の中を UE B1 まで進む
    show: [inv-i-sb, inv-sb-ue]
    active: inv-sb-ue
    detail: [inv-sb-ue]
    checkpoint: true
    text: |
      S-CSCF は着信側として扱い、UE B1 の Path に沿って網 B の P-CSCF へ送ります。
      UE B1 に届く SDP が指すのは TrGW-B です。相手網のアドレスは入っていません。
  - id: answer
    title: UE B1 が answer を載せた 183 を返す
    show: [r183-ue-sb, r183-sb-i, r183-i-ib]
    active: r183-i-ib
    detail: [r183-ue-sb]
    checkpoint: true
    text: |
      信頼性のある 183 です。Via に沿って戻るので、I-CSCF も通ります。
      IBCF-B はこれを網のあいだのダイアログで、自分の 183 として渡します。
```

- IBCF-B は外側で要求を受け、送信元のアドレスが網 A の取り決めにあるので、網 A からの要求だと分かります。プロファイル `network-a.yaml` を当て、Route から自分の URI を外します（TS 24.229 5.10.3.2 の手順 1C）。
- Route が残っていないので、設定した I-CSCF へ、自分のダイアログで新しい INVITE を送ります（手順 4）。メディアも同じように TrGW-B に通すので、網 B に届く SDP は 172.28.1.91 を指します。
- 網 B の HSS は UE B1 を tel URI で知っていて、`user=phone` の付いた SIP URI では知りません。そこで I-CSCF は、LIR を送る前に Request-URI を `tel:+12025550151` に置き換えます（TS 24.229 5.3.2.1 の手順 1 の b）。
- 網 B の S-CSCF には tel URI が届き、あとはいつもの着信と同じように、網 B の P-CSCF を通って UE B1 に届きます。

> 手順書 [5](../../../docs/guide/ja/interconnect.md#5-ibcf-b-が入口として働く)、[6](../../../docs/guide/ja/interconnect.md#6-網-b-の-i-cscf-が着信者を探す)、[7](../../../docs/guide/ja/interconnect.md#7-応答が戻る)

---

## 1 つの通話の 4 つのダイアログ

```ims-scene
id: four-dialogs
view: ladder
nodes: [ue-a1, mmtel-a, ibcf-a, ibcf-b, ue-b1]
lead: 通話は 4 つのダイアログでできています。B2BUA の MMTel AS と 2 つの IBCF が、それぞれ 1 つを終えて次を始めます。
steps:
  - id: d1
    title: UE A1 と MMTel AS のダイアログ
    show: [dlg1-inv]
    checkpoint: true
    text: |
      P-CSCF と S-CSCF はプロキシなので、ダイアログを変えずに渡します。
      このダイアログは境界を越えません。
  - id: d2
    title: MMTel AS と IBCF-A のダイアログ
    show: [dlg2-inv]
    checkpoint: true
    text: |
      MMTel AS は B2BUA で、自分の Call-ID で新しい INVITE を送ります。
      S-CSCF は、ENUM で網 B のものと分かった番号を、自網の IBCF へ送ります。
  - id: d3
    title: 網のあいだのダイアログ
    show: [dlg3-inv]
    checkpoint: true
    text: 網のあいだのキャプチャにだけ写ります。Call-ID は IBCF-A が作ったものです。
  - id: d4
    title: IBCF-B と UE B1 のダイアログ
    show: [dlg4-inv]
    checkpoint: true
    text: |
      I-CSCF、S-CSCF、P-CSCF を通りますが、網 B の経路には AS が無いので、ダイアログは増えません。
      3 つのキャプチャが並べて見せるのは、ダイアログ 2、3、4 です。
  - id: all
    title: 4 つの Call-ID を見比べる
    active: ''
    detail: [dlg1-inv, dlg2-inv, dlg3-inv, dlg4-inv]
    whole: true
    checkpoint: true
    text: ダイアログごとに Call-ID が違います。キャプチャで通話を追うときは、ダイアログごとに Call-ID を取り直します。
```

- 網 A のキャプチャにはダイアログ 1 と 2 が、網のあいだのキャプチャにはダイアログ 3 が、網 B のキャプチャにはダイアログ 4 が写ります。
- 次のスライドは、境界のまわりの 3 つ（2、3、4）を、キャプチャごとに 1 つずつ比べます。ダイアログ 1 は境界を越えないので、その比較に入りません。
- PRACK、ACK、BYE は、ダイアログごとに別々です。

> 手順書 [「網 A から網 B への通話」](../../../docs/guide/ja/interconnect.md#網-a-から網-b-への通話)

---

## 境界まわりの 3 つのダイアログと 3 つの Call-ID

```ims-scene
id: dialogs
view: ladder
nodes: [scscf-a, ibcf-a, ibcf-b, icscf-b]
lead: 通話にある 4 つのダイアログのうち 3 つが境界のまわりにあり、キャプチャごとに 1 つずつ、別の Call-ID を持ちます。4 つめは UE A1 と MMTel AS のあいだです。
steps:
  - id: first
    title: 網 A のキャプチャの INVITE
    show: [inv-s-ia]
    detail: [inv-s-ia]
    checkpoint: true
    text: |
      S-CSCF から IBCF-A への INVITE で、通話の 2 つめのダイアログです。MMTel AS が作りました。Call-ID も Via も網 A のものです。
      この INVITE は IBCF-A で終わります。
  - id: legs-a
    title: IBCF-A が受け止めて送り直す
    show: [ibcfa-legs]
    focus: [ibcf-a]
    text: 2 つの UA のあいだでコピーするものを、相手網との取り決めが決めます。
  - id: nni
    title: 網のあいだのキャプチャにある INVITE
    show: [inv-nni]
    detail: [inv-nni]
    checkpoint: true
    text: |
      Via は IBCF-A の外側の名前 1 つだけで、Record-Route はありません。
      Max-Forwards は 1 つ減っています。2 つの網が要求を回し合っても、いつかは終わるようにするためです。
  - id: legs-b
    title: IBCF-B も同じことをする
    show: [ibcfb-legs]
    focus: [ibcf-b]
    text: 網のあいだのダイアログで受け止め、網 B とのダイアログで自分の要求を送ります。
  - id: third
    title: 網 B のキャプチャの INVITE
    show: [inv-ib-i]
    detail: [inv-ib-i]
    checkpoint: true
    text: Via も Call-ID も IBCF-B のものです。網 A の値は 1 つも入っていません。
  - id: compare
    title: 3 つの INVITE を並べる
    active: ''
    detail: []
    whole: true
    checkpoint: true
    text: |
      Via と Call-ID は、網 A では網 A のノードの、網のあいだでは IBCF-A の、網 B では IBCF-B のものです。
      追うときは、キャプチャごとに Call-ID を取り直します。
```

網のあいだの INVITE を短くしたものです。

```text
INVITE sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone SIP/2.0
Via: SIP/2.0/TCP ibcf.nni.mnc001.example.net:5060;branch=z9hG4bKW6NI6...;rport
Max-Forwards: 65
Route: <sip:ibcf.nni.mnc002.example.net:5060;lr>
From: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;tag=5MWO4Z6R4C
Call-ID: FMZQJ3BZL2YI4ILP6CEIPAUT5Z
Contact: <sip:ibcf.nni.mnc001.example.net:5060>
```

- **Via** は IBCF-A の 1 つだけです。網 A のノードの Via は IBCF-A に届いた INVITE に付いていて、その INVITE は IBCF-A で終わっています。
- **Record-Route** はありません。このダイアログの相手端は IBCF-A なので、網 B からの要求は Contact に届きます。
- **Call-ID** は IBCF-A のものです。IBCF-A に届いた INVITE とも、IBCF-B が送り出した INVITE とも違います。この 3 つは別の Call-ID を持ちます。網 A のキャプチャにある UE A1 から P-CSCF への INVITE には、4 つめの Call-ID があります。
- **Max-Forwards** は、IBCF-A がプロキシと同じく 1 つ減らしています（RFC 3261 16.6 step 3）。2 つの網が要求を回し合っても、いつかは終わるようにするためです。

> 手順書 [「キャプチャで見る境界まわりの 3 つのダイアログ」](../../../docs/guide/ja/interconnect.md#キャプチャで見る境界まわりの-3-つのダイアログ)

---

## メディアが 2 つの TrGW を通る（9）

```ims-scene
id: media
nodes: [ue-a1, scscf-a, ibcf-a, agw-a, trgw-a, ibcf-b, trgw-b, ue-b1]
lead: どちらの UE も自分の網のアドレスへメディアを送ります。相手網のアドレスはどちらの SDP にも入りません。
steps:
  - id: modify-b
    title: IBCF-B が TrGW-B に UE B1 のアドレスを教える
    show: [trgwb-mod]
    focus: [ibcf-b, trgw-b]
    zoom: [ibcf-b, trgw-b, ue-b1]
    checkpoint: true
    text: |
      UE B1 の answer は網 B の P-CSCF、S-CSCF、I-CSCF を通って IBCF-B に戻っています。この区間は図に出していません。
      網 B の SDP が指すのは UE B1 です。網 B には P-CSCF のメディア中継ノードがありません。
  - id: nni
    title: 網のあいだの 183 は TrGW-B のアドレスを運ぶ
    show: [r183-ib-ia]
    detail: [r183-ib-ia]
    zoom: [ibcf-a, ibcf-b, trgw-a, trgw-b]
    checkpoint: true
    text: 網のあいだに出ていく SDP には、TrGW-B が網のあいだ側に持つアドレスが入ります。
  - id: modify-a
    title: IBCF-A が TrGW-A に相手の TrGW を教える
    show: [trgwa-mod-back]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a, trgw-b]
    text: TrGW-A の access 側はこれから TrGW-B へ送ります。
  - id: to-a
    title: 網 A に戻る 183 は TrGW-A のアドレスを運ぶ
    show: [r183-ia-s, r183-s-ue]
    active: r183-s-ue
    detail: [r183-ia-s, r183-s-ue]
    checkpoint: true
    text: |
      網 A へ渡す SDP には TrGW-A の網 A 側のアドレスが入り、P-CSCF がさらに自網の中継ノードに書き換えます。
      UE A1 が受け取るアドレスは 172.28.0.50 です。
  - id: rtp
    title: RTP が 4 つの区間を通る
    only: [rtp-ue-agw, rtp-agw-trgw, rtp-nni, rtp-trgw-ue]
    active: rtp-nni
    whole: true
    checkpoint: true
    text: |
      UE A1 から UE B1 への向きです。逆の向きも同じ区間を戻ります。
      スクリプトは、UE A1 が送った PCMU のペイロードと UE B1 が受けたものが同じことを確かめます。
  - id: ends
    title: どちらの UE も相手網を知らない
    focus: [ue-a1, ue-b1]
    whole: true
    checkpoint: true
    text: |
      UE A1 の相手は 172.28.0.50、UE B1 の相手は 172.28.1.91 です。どちらも自分の網のアドレスです。
      境界を越える区間のアドレスは 2 つの TrGW のものだけです。
```

| 見るもの | 見どころ |
| --- | --- |
| 網 A のキャプチャの SDP | `c=` は 172.28.0.50 か 172.28.0.91。網 A の中のアドレスだけ。 |
| 網のあいだのキャプチャにある SDP | `c=` は 172.28.2.11 か 172.28.2.21。2 つの TrGW の、網のあいだ側。 |
| 網 B のキャプチャの SDP | `c=` は 172.28.1.91 か UE B1 のアドレス。 |
| 境界を越える RTP | TrGW どうしのあいだだけ。UE のアドレスは出てこない。 |

フィルタは `sdp.connection_info.address == 172.28.2.11` と `rtp && ip.addr == 172.28.2.0/24` です。

- IBCF は SDP ごとに、送った側に面したターミネーションへ、その側がこれからどこで受けるかを伝えます。そのあとで、もう一方の側に向けた TrGW のアドレスを SDP に書きます（TS 24.229 6.7.1.4.1）。
- この伝達が失敗すると、IBCF はその SDP を境界の向こうへ渡しません。越えると、向こう側が TrGW を通らずにそのアドレスへ直接 RTP を送ってしまい、相手網に自網のアドレスが分かるためです。手順書の「TrGW が SDP を受け取らないとき」にあります。

> 手順書 [7](../../../docs/guide/ja/interconnect.md#7-応答が戻る) と [9](../../../docs/guide/ja/interconnect.md#9-メディア)

---

## 2 つの取り決めが食い違うとき

```ims-scene
id: mismatch
nodes: [scscf-a, ibcf-a, ibcf-b]
lead: 失敗させているのは UE ではなく、取り決めに従った IBCF です。断ったノードは応答を運ぶ最初のパケットの送信元で分かります。
steps:
  - id: codec
    title: 網 B が AMR-WB しか受けない
    only: [inv-nni, ibcfb-codec]
    focus: [ibcf-b]
    zoom: [ibcf-a, ibcf-b]
    text: |
      相手網が受けるコーデックは取り決めの `codecs` にあります。
      IBCF-B はそこに無いコーデックを offer から外します。
  - id: c488
    title: IBCF-B が 488 を返す
    show: [r488]
    detail: [ibcfb-codec]
    zoom: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      音声のコーデックが 1 つも残らないので、このセッションは成り立ちません。
      コーデックの変換はしません。TrGW にコーデックが要り、このプロジェクトのノードは AMR を符号化も復号もしないためです。
  - id: number
    title: ローカル番号がそのまま越える
    only: [inv-nni-local, ibcfb-number]
    active: inv-nni-local
    detail: [inv-nni-local]
    focus: [ibcf-a, ibcf-b]
    zoom: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      網 A の取り決めが国内形式の番号をそのまま通すので、境界を越えた番号も国内形式のままです。
      網 B の取り決めは国際形式の番号だけを認めます。
  - id: n404
    title: IBCF-B が 404 を返す
    show: [r404]
    detail: [ibcfb-number]
    zoom: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      局所的な方針による拒否です（TS 24.229 5.10.1）。
      `network-b-global-numbers.yaml` にすると、IBCF-A が送る前に国際形式に直します。
```

| 食い違い | 起きること | 合わせた取り決め |
| --- | --- | --- |
| 網 B が AMR-WB しか受けない | IBCF-B が UE A1 の PCMU の offer から音声のコーデックを全部外し、488（Not Acceptable Here）を返します。 | PCMU を挙げた `network-a.yaml` |
| ローカル番号がそのまま越える | 網 B の取り決めはグローバル番号しか認めないので、IBCF-B がローカルポリシーで INVITE を 404（Not Found）で断ります。 | `network-b-global-numbers.yaml`。IBCF-A が出す前にグローバル番号にします |

- 失敗させているのは UE ではなく、取り決めに従った IBCF です。断った IBCF は、応答を運ぶ最初のパケットの送信元で分かります。取り決めに無いメソッドも、同じように 405（Method Not Allowed）で断られます（TS 29.165 Table 6.1）。IBCF は断った要求を先へ送らないので、488 と 404 になった INVITE は網 B の中に届きません。
- スクリプトは食い違いを 1 つずつ試し、そのあとで合う取り決めに替えます。キャプチャには、失敗した通話と通った通話が続けて残ります。

> 手順書 [「プロファイルが食い違うとき」](../../../docs/guide/ja/interconnect.md#プロファイルが食い違うとき)。TS 29.165 7.1、Table 6.1。TS 24.229 5.10.1。

---

## 相手網でない送信元からの要求

```ims-scene
id: screen
nodes: [host99, ibcf-a, scscf-a]
lead: 取り決めを結んでいない送り手には、境界は何も応答しません。そこに SIP のノードがあることさえ知らせません。
steps:
  - id: invite
    title: 網のあいだのホストが INVITE を送る
    show: [inv-99]
    zoom: [host99, ibcf-a]
    text: |
      172.28.2.99 は網のあいだにいて、IBCF-B でも TrGW でもありません。
      スクリプトはこのアドレスから IBCF-A に INVITE と MESSAGE を送ります。
  - id: screen
    title: スタックが IBCF に入れてよいかを問い合わせる
    show: [ibcfa-screen]
    focus: [ibcf-a]
    zoom: [host99, ibcf-a]
    checkpoint: true
    text: |
      手持ちのどのトランザクションにも属さない要求は、扱う前に毎回この問い合わせを通ります。
      IBCF が「いいえ」と返せば、スタックはその要求を捨てます。
  - id: message
    title: MESSAGE も同じように捨てる
    show: [msg-99]
    active: msg-99
    zoom: [host99, ibcf-a]
    text: |
      どのメソッドでも、再送でも同じです。捨てた要求のことは何も記録しません。
      100（Trying）も誤りの応答も返りません。
  - id: nothing
    title: 網 A には何も入らない
    focus: [scscf-a]
    checkpoint: true
    text: |
      網 A のキャプチャにこのホストのものは 1 つも残りません。
      網のあいだのキャプチャに残るのは、応答の無い 2 つの矢印だけです。
```

```text
172.28.2.99 のホスト        IBCF-A ║ 網 A
  |  INVITE                    |   ║
  |--------------------------->| x ║   （捨てる。172.28.2.99 から送る相手網は無い）
  |  MESSAGE                   |   ║
  |--------------------------->| x ║
  |                            |   ║
  |  （何も返ってこない）      |   ║   （網 A には何も入らない）
```

- IBCF-A が外側で受けるのは、網 B のプロファイルが挙げたアドレスからの要求だけです（`ibcf.yaml` の `sources`）。
- どちらの要求も、何も返さずに捨てます。100（Trying）もエラー応答も返しません。送信元には網のことが何も分かりません。そこで SIP のノードが待っていることさえ分かりません。
- SIP のスタックは、自分の持っているトランザクションに属さない要求を、扱う前に毎回 IBCF に問い合わせます（`IBCF.Screen`）。どのメソッドでも、再送でも同じです。
- 取り決めの中にいる相手網には応答を返します。取り決めに無いメソッドへの 405 がその例です。TS 24.229 5.10.1 は、IBCF がローカルポリシーで要求を 4xx で断ることを認めています。

> 手順書 [「相手網でない送信元からの要求」](../../../docs/guide/ja/interconnect.md#相手網でない送信元からの要求)

---

## 網をまたぐショートメッセージ

```ims-scene
id: sms
nodes: [ue-a1, ipsmgw-a, sc-a, dea-a, dea-b, hss-b, ipsmgw-b]
lead: SC は相手網の realm で、DEA を通して HSS に問い合わせます。HSS はそれを受信者の IP-SM-GW に回します。
steps:
  - id: path
    title: 問い合わせは 2 つの DEA を通って網 B の HSS へ
    focus: [sc-a, dea-a, dea-b, hss-b, ipsmgw-b]
    whole: true
    text: |
      ショートメッセージは SIP では境界を越えません。網 A の SC が S6c で網 B の HSS に届け先を問い合わせます。
      網から網へ Diameter が出入りするのは、2 つの DEA のあいだだけです。
  - id: submit
    title: UE A1 が自網の SC にショートメッセージを送る
    show: [sms-ue-ip, sms-ofr]
    active: sms-ofr
    detail: [sms-ue-ip]
    text: |
      SMS のデッキと同じ MESSAGE です。網 A の IP-SM-GW が SMS-SUBMIT を OFR で SC に渡します。
      SC は、このあとの手順と同じ問い合わせで番号を確かめてから、メッセージを受け取ります。
  - id: range
    title: SC が番号の範囲で網 B を見つける
    show: [sc-range]
    detail: [sc-range]
    checkpoint: true
    text: |
      SC が知っているのは番号の網の MCC と MNC で、その網にある HSS の名前ではありません。
      そこで、問い合わせにはその網の realm を入れ、Destination-Host は入れません（TS 29.338 5.3.1.1.2）。
  - id: srr
    title: DEA-A が要求の来た相手を記録する
    show: [sms-srr-sc, dea-a-from]
    active: dea-a-from
    checkpoint: true
    text: |
      SC は網 B のノードと接続していないので、SRR は自網の DEA-A へ行きます。
      DEA-A は応答が来るまで、応答を返す相手の SC-A と、要求の Hop-by-Hop Identifier を保持します。
  - id: dea-a
    title: DEA-A が realm の経路で DEA-B に送る
    show: [dea-a-route, sms-srr-nni]
    active: dea-a-route
    detail: [dea-a-route, dea-a-from]
    checkpoint: true
    text: |
      リレーが読むのは経路の AVP だけで、ほかは来たまま渡します（RFC 6733 6.1.9）。
      Destination-Realm の経路は DEA-B です。SRR は網のあいだを渡ります。
  - id: relay
    title: DEA-B が自網の HSS に送る
    open: hss-b
    show: [sms-srr-hss, hss-b-from]
    active: sms-srr-hss
    checkpoint: true
    text: |
      DEA-B の経路表では、この realm の S6c は HSS へ行きます。DEA-B も Route-Record を追加します。
      HSS-B は、送り手が DEA-B だと記録します。
  - id: hss
    title: HSS-B が送り手と、UE B1 の IP-SM-GW を比べる
    open: hss-b
    show: [hss-b-reg]
    text: UE B1 には、登録で IP-SM-GW-B が記録されています。問い合わせの送り手はこの IP-SM-GW ではありません。
  - id: forward
    title: 網 B の HSS が SRR を IP-SM-GW に回す
    show: [sms-srr-fwd]
    detail: [hss-b-reg, sms-srr-fwd]
    checkpoint: true
    text: |
      送り手が UE B1 の IP-SM-GW ではないので、HSS はプロキシとして働き、自分では応答しません。
      Route-Record には、問い合わせが通ったノードが並びます。
  - id: answer
    title: IP-SM-GW が MT Correlation ID で応答する
    hide: [sms-ue-ip, sms-ofr, sc-range, sms-srr-sc, dea-a-from, dea-a-route, sms-srr-nni, sms-srr-hss, sms-srr-fwd]
    show: [sms-sra-ip]
    detail: [sms-sra-ip]
    checkpoint: true
    text: |
      UE B1 の IMSI は網 B にとどまり、SC にはその代わりの MT Correlation ID が届きます（TS 23.040 3.2.7a）。
  - id: back
    title: SRA は要求を受け取った相手へ 1 区間ずつ戻る
    show: [sms-sra-hss, sms-sra-nni]
    active: sms-sra-nni
    detail: [sms-sra-hss, sms-sra-nni]
    whole: true
    text: |
      HSS-B は問い合わせを受け取った DEA-B に、DEA-B は要求を受け取った DEA-A に返します。
      行き先は応答の中の名前ではなく、それぞれが待っている要求で決まります。
  - id: match
    title: DEA-A が応答と待っている要求を結び付ける
    show: [dea-a-back]
    detail: [dea-a-back]
    text: 応答を結び付けるのは、DEA-A が DEA-B への接続で付けた Hop-by-Hop Identifier です。経路表は引きません。
  - id: back-sc
    title: DEA-A が要求の来た相手 SC-A に返す
    show: [sms-sra-sc]
    checkpoint: true
    text: |
      Hop-by-Hop Identifier を SC-A が付けた値に戻し、要求を受け取った相手の SC-A に返します（RFC 6733 6.2.2）。
      Result-Code と中身は、応答した IP-SM-GW が書いたままです。
  - id: whole
    title: 要求と応答が通った経路
    only: [sms-ue-ip, sms-ofr, sms-srr-sc, sms-srr-nni, sms-srr-hss, sms-srr-fwd, sms-sra-ip, sms-sra-hss, sms-sra-nni, sms-sra-sc]
    active: ''
    whole: true
    checkpoint: true
    text: |
      要求は realm の経路と登録で先へ進み、応答は各ノードが記録していた要求をたどって 1 区間ずつ戻りました。
      次のシーンの TFR は、SRA が示した IP-SM-GW を名前で指します。
```

```ladder
UE A1, IP-SM-GW-A, SC-A, DEA-A, DEA-B, HSS-B, IP-SM-GW-B
UE A1 -> IP-SM-GW-A: SMS-SUBMIT を載せた MESSAGE // 1
IP-SM-GW-A -> SC-A: OFR
SC-A -> DEA-A -> DEA-B -> HSS-B: epc.mnc002.mcc001.3gppnetwork.org への SRR // 2 から 4
HSS-B -> IP-SM-GW-B: 回した SRR // 5
SC-A <-- DEA-A <-- DEA-B <-- HSS-B <-- IP-SM-GW-B: SRA。MT Correlation ID // 6
```

- SC は、`number_ranges` のうち、番号の先頭に一致する最も長い範囲を選びます。`+1202555015` は網 B（MCC 001、MNC 02）なので、realm は `epc.mnc002.mcc001.3gppnetwork.org` です（TS 23.003 19.2）。
- DEA-A の経路表では、この realm は DEA-B へ向かいます。DEA-B の経路表では、この realm の S6c は HSS へ向かいます。HSS は自網のドメインに加えてこの realm も自分で処理します。
- HSS は問い合わせを UE B1 の IP-SM-GW に回し（TS 29.338 5.3.1.1.3）、IP-SM-GW は自分の名前と、IMSI の代わりの MT Correlation ID で応答します。
- 応答は Route-Record をたどりません。要求を送り出した各ノードが、待っている要求の Hop-by-Hop Identifier に戻して、その要求を受け取った相手に返します（RFC 6733 6.2.2）。

> 手順書 [「網をまたぐショートメッセージ」](../../../docs/guide/ja/interconnect.md#網をまたぐショートメッセージ)

---

## TFR は名前で IP-SM-GW に届く

```ims-scene
id: sms-b
nodes: [ue-a1, ipsmgw-a, sc-a, dea-a, dea-b, ipsmgw-b, ue-b1]
lead: TFR は SRA を返した IP-SM-GW を指し、その TFA は UE B1 の delivery report のあとに戻ります。そのため、status report はショートメッセージが届いたと伝えます。
steps:
  - id: tfr
    title: SC が自網の DEA に TFR を送る
    show: [sms-tfr-sc, sms-tfr-nni]
    active: sms-tfr-sc
    detail: [sms-tfr-sc, sms-tfr-nni]
    checkpoint: true
    text: |
      SC は網 B の IP-SM-GW と接続していないので、TFR は DEA-A に行き、DEA-A は網 B の realm を DEA-B に送ります。
      網のあいだでは、SM-RP-UI に TPDU が入っています。
  - id: host
    title: DEA-B が Destination-Host に送る
    show: [dea-b-host, sms-tfr-ip]
    active: dea-b-host
    detail: [dea-b-host]
    checkpoint: true
    text: |
      IP-SM-GW は DEA-B に接続しているので、Destination-Host そのものが最初の送り先です。
      IP-SM-GW は、MT Correlation ID で UE B1 を引きます。
  - id: deliver
    title: 網 B の IP-SM-GW が SMS-DELIVER を届ける
    show: [sms-deliver-ue, sms-dr]
    active: sms-deliver-ue
    detail: [sms-deliver-ue]
    checkpoint: true
    text: |
      自網のショートメッセージと同じです。RP-OA には網 A の SC が残ります。
      UE B1 は delivery report を IP-SM-GW に送ります。
  - id: tfa
    title: TFA が DEA を通って戻る
    show: [sms-tfa-ip, sms-tfa-nni, sms-tfa-sc]
    active: sms-tfa-ip
    detail: [sms-tfa-ip]
    whole: true
    text: |
      IP-SM-GW は、UE B1 がショートメッセージを受け取ったと知ってから TFR に応答します。
      TFA は SRA と同じく、各ノードが要求を受け取った相手に返されて、網 A の SC に届きます。
  - id: report
    title: 網 A の status report が TP-ST 0 になる
    show: [sms-report-tfr, sms-report-ue]
    active: sms-report-ue
    detail: [sms-report-ue]
    checkpoint: true
    text: |
      TP-ST 0 は、SME がショートメッセージを受け取ったという意味です（TS 23.040 9.2.3.15）。
      status report は、SMS のデッキと同じく、網 A の中で UE A1 に届きます。
```

```ladder
UE A1, IP-SM-GW-A, SC-A, DEA-A, DEA-B, IP-SM-GW-B, UE B1
SC-A -> DEA-A -> DEA-B -> IP-SM-GW-B: ipsmgw.ims.mnc002.mcc001.3gppnetwork.org への TFR // 7、8
IP-SM-GW-B -> UE B1: SMS-DELIVER を載せた MESSAGE
IP-SM-GW-B <- UE B1: delivery report を載せた MESSAGE
SC-A <-- DEA-A <-- DEA-B <-- IP-SM-GW-B: TFA。2001 // 9
IP-SM-GW-A <- SC-A: status report を載せた TFR
UE A1 <- IP-SM-GW-A: TP-ST 0 の status report を載せた MESSAGE
```

- TFR は、Destination-Host に SRA の IP-SM-GW を、Destination-Realm にその realm を、User-Name に MT Correlation ID を入れます（TS 29.338 6.3.1.2）。
- DEA-B は、Destination-Host が自分に接続している要求を、そのままその相手に送ります（RFC 6733 6.1.5）。
- 逆の向き、UE B1 から UE A1 へのショートメッセージも、網を入れ替えた同じ手順で届きます。網 B の SC は、DEA-B と DEA-A を通して、網 A の realm に SRR を送ります。

> 手順書 [「網をまたぐショートメッセージ」](../../../docs/guide/ja/interconnect.md#網をまたぐショートメッセージ)と [「逆の向き（網 B から網 A へ）」](../../../docs/guide/ja/interconnect.md#逆の向き網-b-から網-a-へ)

---

## UE B1 がショートメッセージを受けないとき

```ims-scene
id: sms-absent
nodes: [sc-a, dea-a, dea-b, hss-b, ipsmgw-b, ue-b1]
lead: 網 B の IP-SM-GW が不在を自網の HSS に報告し、その HSS の ALR が、SC の名前と realm で、DEA を通って網 A の SC に届きます。
steps:
  - id: refused
    title: UE B1 が 480 を返す
    show: [abs-msg, abs-480]
    active: abs-480
    checkpoint: true
    text: |
      SRR と TFR は、前のシーンと同じように届きました。UE B1 は登録していますが、ショートメッセージを受けません。
  - id: absent
    title: TFA が不在を伝えて戻る
    show: [abs-tfa-ip, abs-tfa-nni, abs-tfa-sc]
    active: abs-tfa-ip
    detail: [abs-tfa-ip]
    whole: true
    checkpoint: true
    text: |
      TFA は DEA を通って網 A の SC に戻ります。
      網 A の SC はショートメッセージを預かったままにします。
  - id: reported
    title: IP-SM-GW が不在を自網の HSS に報告する
    only: [abs-rdr-ip, hss-b-keep]
    active: hss-b-keep
    detail: [abs-rdr-ip, hss-b-keep]
    checkpoint: true
    text: |
      HSS は、UE B1 の message waiting data に網 A の SC のアドレスを残します（TS 23.204 6.5a の手順 17）。
  - id: ignored
    title: SC の報告も境界を越え、HSS はそれを使わない
    only: [abs-rdr-sc, abs-rdr-nni, abs-rdr-hss, hss-b-ignore]
    active: hss-b-ignore
    detail: [abs-rdr-sc, hss-b-ignore]
    whole: true
    checkpoint: true
    text: |
      SC は SMS-GMSC として、SRR と同じく網 B の realm に報告します。
      HSS はそれに応答し、IP-SM-GW の報告の中身を残します。
  - id: back
    title: UE B1 が登録し直す
    only: [abs-register, abs-ready]
    active: abs-ready
    text: |
      第三者 REGISTER で IP-SM-GW は UE B1 が戻ったことを知り、HSS に伝えます（TS 23.204 6.5b）。
  - id: alert
    title: HSS が DEA を通して網 A の SC に知らせる
    only: [abs-alr-hss, abs-alr-nni, abs-alr-sc]
    active: abs-alr-hss
    detail: [abs-alr-hss]
    whole: true
    checkpoint: true
    text: |
      `service_centres` が、その SC のアドレスに名前と realm を与えます。realm が網 B のものでないので、ALR は DEA-B に送られます（TS 29.338 5.3.1.2）。
  - id: again
    title: SC が届け直す
    only: [abs-tfr2-sc, abs-tfr2-nni, abs-tfr2-ip, abs-msg2]
    active: abs-msg2
    whole: true
    checkpoint: true
    text: |
      新しい SRR を HSS がまた回し、新しい TFR が届きます。今度は UE B1 がショートメッセージを受け取ります。
```

- 480 のあと、IP-SM-GW は TFR に DIAMETER_ERROR_ABSENT_USER で応答し、自網の HSS に報告します。HSS は UNRI を立て、アドレス `12025550100` を残します。
- 網 A の SC も同じ失敗を DEA を通して報告します。HSS はそれに応答しますが、中身は使いません（TS 23.204 6.5a の手順 19）。
- UE B1 が登録し直すと、HSS は DEA-B が開いた接続で DEA-B に ALR を送り、DEA-A は SC が開いた接続でそれを SC に届けます。

> 手順書 [「受信者がショートメッセージを受けないとき」](../../../docs/guide/ja/interconnect.md#受信者がショートメッセージを受けないとき)

---

## 境界を越える会議

```ims-scene
id: conference
nodes: [mmtel-a, scscf-a, ibcf-a, ibcf-b, icscf-b, scscf-b, ue-b1]
lead: 置き換えない Contact もあります。会議の URI は参加者にそのまま届かなければならないからです。
steps:
  - id: invite
    title: フォーカスが相手網の利用者を招く
    show: [conf-inv-m-s, conf-inv-s-ia]
    active: conf-inv-s-ia
    detail: [conf-inv-m-s]
    zoom: [mmtel-a, scscf-a, ibcf-a]
    checkpoint: true
    text: |
      フォーカスは、自分が受け持つ PSI である会議の URI の代わりに、`orig` を付けて自網の S-CSCF へ INVITE を送ります。
      ENUM で番号が網 B の SIP URI になるので、この INVITE は IBCF-A から出ていきます。
  - id: contact
    title: isfocus の付いた Contact は届いたまま渡る
    show: [conf-inv-nni]
    detail: [conf-inv-nni]
    checkpoint: true
    text: |
      TS 24.229 5.10.5 は GRUU の Contact と、その URI で相手に何ができるかを示す feature tag の付いた Contact を、届いたまま通すとしています。
      挙げている例が会議のフォーカスを示す `isfocus` です。
  - id: record-route
    title: Contact を通す IBCF は Record-Route に自分を入れる
    show: [conf-inv-ib-i]
    detail: [conf-inv-ib-i]
    focus: [ibcf-b, icscf-b]
    checkpoint: true
    text: |
      会議の URI に宛てた要求が、やはり自分に届くようにするためです。IBCF-B は網 B の中で自分の内側の名前を入れます。
      INVITE はこのあと、ほかの通話と同じように網 B の中を進んで UE B1 に届きます。
  - id: subscribe
    title: ダイアログの外の SUBSCRIBE は越えない
    only: [conf-sub, ibcfb-sub]
    focus: [ibcf-b]
    zoom: [ibcf-a, ibcf-b, scscf-b, ue-b1]
    text: |
      UE B1 は控えた会議の URI に SUBSCRIBE を送ります（TS 24.147 5.3.1.2）。
      IBCF-B はこれを境界の向こうへ渡しません。
  - id: forbidden
    title: IBCF-B が自分で 403 を返す
    show: [conf-403]
    detail: [ibcfb-sub]
    checkpoint: true
    text: |
      403 を受けた参加者は会議のセッションのダイアログで購読し直します。
      そちらは、取り決めが SUBSCRIBE と NOTIFY を認めていれば、呼のほかの要求と同じように越えます。
```

- 置き換えない Contact もあります。TS 24.229 5.10.5 は、GRUU の Contact と、その URI で相手に何ができるかを示す feature tag の付いた Contact を、届いたまま通すとしています。挙げている例は、会議のフォーカスを示す `isfocus` です。
- その Contact の URI は会議の URI です。参加者はこれを控えて購読し、会議に戻るときにも使います（TS 24.147 5.3.1.3.2）。そのため、参加者にはそのまま届く必要があります。
- IBCF は、この Contact をそのまま通すとき、Record-Route に自分の URI を入れます。会議の URI に宛てた要求が、やはり自分に届くようにするためです。網のあいだでは、これだけが Record-Route です。
- ダイアログの外の SUBSCRIBE は越えません。IBCF が 403 で応答し、参加者は会議のセッションのダイアログで購読し直します。TS 24.147 5.3.1.2 が、403 のあとにそうするとしています。
- このプロジェクトのフォーカスは、会議の状態の `<endpoint>` を `urn:uuid:` の URI で表します。そのため NOTIFY からは、網 A のアドレスもノードの名前も網 B に見えません。

> 手順書 [「境界を越える会議」](../../../docs/guide/ja/interconnect.md#境界を越える会議)。スクリプトのシナリオにはありません。`internal/ibcf` の試験が 1 つのプロセスで動かします。

---

# 参照

キャプチャの読み方、取り決めの項目、コード、簡略化したこと、動かし方

---

## 両方の網のノード

| | 網 A | 網 B |
| --- | --- | --- |
| ドメイン | `ims.mnc001.mcc001.3gppnetwork.org` | `ims.mnc002.mcc001.3gppnetwork.org` |
| 発信する UE | UE A1、172.28.0.100、`+1-202-555-0101` | UE B1、172.28.1.100、`+1-202-555-0151` |
| IBCF | 網の中は 172.28.0.90、網のあいだは 172.28.2.10 | 網の中は 172.28.1.90、網のあいだは 172.28.2.20 |
| TrGW | 網の中は 172.28.0.91、網のあいだは 172.28.2.11 | 網の中は 172.28.1.91、網のあいだは 172.28.2.21 |
| ショートメッセージの SC | `+12025550100`、172.28.0.71 | `+12025550150`、172.28.1.71 |
| DEA | 網の中は 172.28.0.92、網のあいだは 172.28.2.12 | 網の中は 172.28.1.92、網のあいだは 172.28.2.22 |

- `deploy/interconnect/compose.yaml` を `compose.yaml` に重ねると、網 B と網のあいだが追加されます。`compose.yaml` は変わりません。網 B のサービスの名前は `-b` で終わり、`scscf-b` は網 B の、`scscf` は網 A の S-CSCF です。
- ノードの設定ファイルは `deploy/interconnect/a` と `deploy/interconnect/b` にあります。どちらの網の番号も、北米番号計画が架空の番号に取ってある範囲のもので、鍵も試験用の値です。

> 手順書 [「2 つの網」](../../../docs/guide/ja/interconnect.md#2-つの網)

---

## 3 つのキャプチャに写るもの

| キャプチャ | 入っているもの |
| --- | --- |
| `captures/ims-*.pcap` | 網 A。ENUM、S-CSCF から IBCF-A への INVITE、IBCF-A が渡してくる網 B のメッセージ。SC と DEA-A のあいだの S6c と SGd。 |
| `captures/nni/ims-*.pcap` | 網のあいだ。2 つの IBCF、2 つの TrGW、2 つの DEA だけです。 |
| `captures/b/ims-*.pcap` | 網 B。IBCF-B から I-CSCF へ渡ったあとの INVITE と、TrGW-B の RTP。DEA-B が運んでくる網 A の SC の要求と、HSS が IP-SM-GW に回す SRR。 |

- キャプチャ用のコンテナはブリッジごとに 1 つです。同じ通話が、どのファイルにも別々の Call-ID で入っています。
- ほかのデッキのフィルタは、どのファイルでもそのまま使えます。`sip.Method == "INVITE" && count(sip.Via) == 1` は、網のあいだから IBCF の INVITE を選び出します。
- 網のあいだのキャプチャで開く **Statistics > Flow Graph** は、2 つの IBCF のあいだのシーケンス図になります。

> 手順書 [「各キャプチャに見えるもの」](../../../docs/guide/ja/interconnect.md#各キャプチャに見えるもの)

---

## 網の構成を隠す

| キャプチャ | 出てはいけないもの |
| --- | --- |
| 網 A | 172.28.1.0/24 のアドレスと、SIP と SDP に書かれた網 B のノードのホスト名。 |
| 網のあいだ | どちらの網の内側のアドレスも（Diameter の中も含めて）、SIP と SDP に書かれたそのノードのホスト名も、網 A の IMSI から作った識別子も、Record-Route も。 |
| 網 B | 172.28.0.0/24 のアドレス、SIP と SDP に書かれた網 A のノードのホスト名、網 A の IMSI から作った識別子。 |

- スクリプトは、アドレスを IP ヘッダとフレームの中身の両方で探し、ノードの名前を SIP と SDP の中で相手網のドメインの手前で探します。どれも見つかりません。
- DEA はどの名前も置き換えません。SC、HSS、IP-SM-GW の Diameter の名前は、Origin-Host、Route-Record、SRA に入って相手網に届きます。アドレスは届きません。網のあいだにつながるのは DEA だけだからです。
- 自網の名前のうち、相手網に出てよいものもあります。ドメインそのものです。From と P-Asserted-Identity の識別子に入っています。相手網は、折り返し電話をかけるために利用者の番号が要ります。
- 番号とドメインからは、中のノードのことも IMSI のことも分かりません。

> 手順書 [「各キャプチャに見えるもの」](../../../docs/guide/ja/interconnect.md#各キャプチャに見えるもの)

---

## 事業者どうしの取り決め

| 項目 | 決めること |
| --- | --- |
| `name`、`domain` | 相手網と、番号が SIP URI で出ていくときのホスト（TS 29.165 8.1）。 |
| `trusted` | 相手網が信頼ドメインに入るかどうか（TS 24.229 4.4）。 |
| `transports`、`methods` | 送るときのトランスポートと、取り決めで認めた任意のメソッド（MESSAGE など。TS 29.165 6.2、Table 6.1）。 |
| `option_tags` | option tag ごとに `pass`、`remove`、`reject`。`reject` なら、その拡張を要求する要求に 420 を返します。 |
| `headers` | 事業者が決めた、ヘッダを消す規則と書き換える規則（TS 24.229 5.10.6.2）。 |
| `number_format`、`local_numbers` | 番号の形式と、ローカル番号をグローバル番号にする方法（TS 29.165 8.1）。 |
| `codecs` | 相手網が受けるペイロード形式（TS 29.165 7.1）。 |

- `profiles/network-b.yaml` が網 A の網 B との取り決め、`network-a.yaml` が網 B の網 A との取り決めです。TS 29.165 Annex C は、こうした選択を 2 つの事業者が埋める option item として並べています。
- `IBCF_A_PROFILE` と `IBCF_B_PROFILE` で別のファイルを選べます。Compose はその IBCF を選び直したファイルで起動し直します。

> 手順書 [「プロファイル」](../../../docs/guide/ja/interconnect.md#プロファイル)

---

## IBCF が起動し直したとき

- 呼の 2 つのダイアログは、その INVITE を受けた台のプロセスの中にあります。そのプロセスが止まると呼も止まりますが、両側はそれを知りません。どちらも自分のダイアログを持ったままで、TrGW もコンテキストを持ったままです。
- TS 24.229 5.10.2.2 step 2 と 5.10.3.2 step 2 は、転送部を制御する IBCF が、自分でセッションを解放できるように、呼の Contact、CSeq、Record-Route を保存するとしています。
- 各台は、自分の呼の記録を自分の名前の下に置きます。起動し直した台は自分の記録だけを読み、TrGW のコンテキストを解放して、2 つのダイアログそれぞれに BYE を送ります。網全体の呼を探し回る台はありません。
- 設定に kind が `valkey` の `store` があるノードは、この記録をそのサーバーに置きます。コンテナを作り直しても、そこから読み出せます。
- この 2 つの網にある IBCF に `store` はありません。通話中に IBCF-A を作り直すと、その呼を終わらせるものがありません。通話の一方からの BYE には新しいプロセスが 481 を返し、TrGW-A はその呼のコンテキストを確保したままになります。

> 手順書 [「IBCF の台が起動し直したとき」](../../../docs/guide/ja/interconnect.md#ibcf-の台が起動し直したとき)

---

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `sip.Method == "INVITE" && count(sip.Via) == 1` | 網のあいだにある IBCF の INVITE。Via は自分の 1 つだけです。 |
| `sip.Route contains "ibcf"` | IBCF へ向かう要求と、IBCF から出た要求。 |
| `sip.r-uri contains "user=phone"` | 番号を SIP URI で書いた要求。 |
| `sip.r-uri == "tel:+12025550151"` | 網 B の I-CSCF が tel URI に直したあとの INVITE。 |
| `sdp.connection_info.address == 172.28.2.11` | 網のあいだにある TrGW-A のアドレスが入った SDP。 |
| `rtp && ip.addr == 172.28.2.0/24` | TrGW どうしの RTP。RTP のヒューリスティックを有効にして使います。 |
| `dns.qry.name contains "5.1.0.5.5.5.2.0.2.1.e164.arpa"` | 網 B の番号の ENUM。 |
| `sip.Status-Code in {404, 488}` | 食い違いのシナリオで断られたときの応答。 |
| `diameter && ip.addr == 172.28.2.0/24` | 網のあいだで、2 つの DEA のあいだの Diameter。 |

- 手順書にはこのほかに 9 つあります。復号したショートメッセージ、相手網の realm への SRR、ほかの 2 つのキャプチャで網 A の内側のものを探すフィルタなどです。後者は、1 つも見つからないのが正しい結果です。
- フィルタは、3 つのキャプチャのどれか 1 つに当てます。スクリプトは、キャプチャごとにシナリオの順でフレームを確かめ、あってはならないフレームも確かめます。

> 手順書 [「Wireshark の表示フィルタ」](../../../docs/guide/ja/interconnect.md#wireshark-の表示フィルタ)

---

## 簡略化していること

| 場所 | 主なもの |
| --- | --- |
| IBCF | ローミングなしの II-NNI だけ。REGISTER は越えず（405）、Path も `iotl` も無い。ダイアログの外の要求は INVITE と MESSAGE だけが越える。課金の情報も、IBCF 自身のセッションタイマーも無い。 |
| 境界 | トランスコードをしない。相手網が受けないコーデックは外すだけ。IPv4 だけで、TrGW を通るのは最初の音声ストリームだけ。 |
| Ix | IBCF は TrGW を、H.248 ではなくメディア中継ノードの HTTP の制御 API で動かす。 |
| 網をまたぐ SMS | DEA はトポロジーを秘匿しない。後ろにあるノードの Diameter の名前は相手網に届く。プロキシのエージェントの働きはせず、経路は設定だけで決める。番号の網は SC の番号の範囲だけで決め、番号ポータビリティは扱わない。 |

- どの項目にも、コードに `SIMPLIFIED:` で始まるコメントがあります。
- トランスコードをしないのはなぜか。TrGW にコーデックが要り、このプロジェクトのノードは AMR を符号化も復号もしないからです。

> 手順書 [「このプロジェクトで簡略化したこと」](../../../docs/guide/ja/interconnect.md#このプロジェクトで簡略化したこと)。項目ごとの条項と理由は手順書の表にあります。

---

## コードの場所

| 仕組み | 場所 | 判断する関数 |
| --- | --- | --- |
| プロファイルと、IBCF がメッセージごとに行うこと | `internal/interconnect` の `screen.go`、`trust.go`、`number.go`、`codec.go`、`leg.go`、`border.go` | `Border.ExitRequest`、`Border.EntryRequest`、`ScreenMethod`、`FilterCodecs`、`NormalizeNumber` |
| 呼にある 2 つのダイアログのあいだの中継 | `internal/b2bua` | |
| 役割 `ibcf`。2 つの UA、呼、ショートメッセージ、TrGW | `internal/ibcf` | `IBCF.prepare`、`IBCF.Screen`、`IBCF.ReleaseLeftovers` |
| 網から出ていく要求 | `internal/scscf/session.go` の `exitIBCF` | `exitIBCF` |
| SIP URI の番号が tel URI になるところ | `internal/icscf/session.go` の `telURIOf` | `telURIOf` |
| ショートメッセージの SC、DEA、HSS | `internal/smsc`、`internal/diameter`、`internal/hss` | `SMSC.routeTo`、`RoutingTable.Lookup` |
| 2 つの網、そのノード、取り決め | `deploy/interconnect/` | |

- `internal/ibcf` の試験は、2 つの網を 1 つのプロセスで動かします。境界の向こうでの分岐、境界を越える会議、起動し直して残した呼を終える台も含みます。

> 手順書 [「コードのある場所」](../../../docs/guide/ja/interconnect.md#コードのある場所)

---

## 自分で動かす場合

このデッキを読むのに、構成を動かす必要はありません。同じ通話とショートメッセージを自分のキャプチャで見たいときは、手順書に手順があります。

- [「動かす」](../../../docs/guide/ja/interconnect.md#動かす): 2 つの網を起動し、UE B1 に着信を待たせ、UE A1 から番号でかけます。UE シミュレータには網 B の設定をフラグで渡し、網 B の `ue sms` には網 B の SC の番号を渡す `-sc` も要ります。`ue ctl sms-availability off` で、不在の場面のために UE B1 がショートメッセージを受けないようにします。`scripts/e2e-interconnect.sh` は、このデッキのすべてを実行して 3 つのキャプチャで確かめます。
- [「プロファイルが食い違うとき」](../../../docs/guide/ja/interconnect.md#プロファイルが食い違うとき): 取り決めを替えて IBCF を起動し直すコマンドです。
- [「後片付け」](../../../docs/guide/ja/interconnect.md#後片付け): 両方の網と網のあいだのノードと UE を止めます。

---

## この先に読むもの

- どの手順書も、簡略化したことと、コードのある場所で終わります。

| 文書 | 場所 |
| --- | --- |
| プロジェクトの説明と動かし方 | [README.ja.md](../../../README.ja.md) |
| 本 | [docs/book/ja/](../../../docs/book/ja/README.md) |
| 用語集 | [docs/glossary.md](../../../docs/glossary.md) |
| 手順書 | [docs/guide/ja/](../../../docs/guide/ja/) |
