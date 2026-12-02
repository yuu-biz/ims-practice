---
title: VoLTE の呼の流れ
footer: ims-practice 9. VoLTE
lang: ja
format: visual
---

```ims-model
nodes:
  - id: volte10
    label: volte10
    role: 発信側の端末
    at: [0, 0]
    parts:
      - {id: table, label: QoS の状態, at: [0, 0]}
  - id: epc
    label: EPC + PCRF
    role: アクセス網のスタブ
    at: [1, 2]
    parts:
      - {id: rule, label: PCRF の許可, at: [0, 0]}
      - {id: bearer, label: volte12 の bearer, at: [1, 0]}
  - id: volte12
    label: volte12
    role: 着信側の端末
    at: [0, 2]
    parts:
      - {id: table, label: QoS の状態, at: [0, 0]}
      - {id: alert, label: 呼び出し, at: [1, 0]}
  - id: pcscf
    label: P-CSCF
    role: 最初の中継点
    at: [1, 1]
    parts:
      - {id: sdp, label: SDP の帯域, at: [0, 0]}
      - {id: aar, label: AAR の帯域, at: [1, 0]}
  - {id: ue2, label: ue2, role: ソフトフォン, at: [2, 2]}
  - {id: icscf, label: I-CSCF, role: ホーム網の入口, at: [2, 0]}
  - id: hss
    label: HSS
    role: 認証ベクトル
    at: [3, 0]
    parts:
      - {id: secret, label: 加入者 10 の鍵と SQN, at: [0, 0]}
      - {id: vector, label: 認証ベクトル, at: [1, 0]}
  - id: scscf
    label: S-CSCF
    role: 認証と登録
    at: [3, 1]
    parts:
      - {id: nonce, label: 401 のチャレンジ, at: [0, 0]}
      - {id: store, label: 認証待ちの記録, at: [1, 0]}
  - {id: mmtel, label: MMTel AS, role: 通話の AS, at: [4, 1]}
events:
  # attach と P-CSCF の発見
  - id: at-si
    msg: GET /system-information
    from: volte10
    to: epc
    proto: HTTP
    fields:
      - セル: MCC 001、MNC 01、TAC 1、ECI 257
  - id: at-stream
    msg: GET /ues/<IMSI>/events
    from: volte10
    to: epc
    proto: HTTP
    fields:
      - パス: "`/ues/001010000000010/events`"
      - 届くもの: 網が自分から送るメッセージ
  - id: at-req
    msg: ATTACH REQUEST
    from: volte10
    to: epc
    proto: HTTP
    note: (POST .../attach-request)
    fields:
      - ESM のコンテナ: PDN CONNECTIVITY REQUEST
      - access_point_name: "`ims`"
      - PCO: P-CSCF のアドレスを求める
  - id: at-accept
    msg: ATTACH ACCEPT
    from: epc
    to: volte10
    proto: HTTP
    note: (200)
    fields:
      - eps_bearer_identity: 5。信号のための default bearer
      - eps_qos: QCI 5。IMS の信号の種類
      - pdn_address: 172.28.0.120。加入者の静的なアドレス
      - PCO: 識別子 000CH のコンテナに 172.28.0.40
  - id: at-complete
    msg: ATTACH COMPLETE
    from: volte10
    to: epc
    proto: HTTP
    fields:
      - ESM のコンテナ: ACTIVATE DEFAULT EPS BEARER CONTEXT ACCEPT
  - id: ue-pcscf
    do: P-CSCF のアドレスを決める
    at: volte10
    fields:
      - 確かめること: PDN のアドレスが、P-CSCF に届く自分のアドレスと同じか
      - 使うもの: 一覧の先頭のアドレスと、ポート 5060
  # IMS-AKA の 1 回目（手順 1 から 6）
  - id: reg1-ue-p
    msg: REGISTER
    from: volte10
    to: pcscf
    proto: SIP
    note: (1 回目)
    fields:
      - 送り先: UE の 5060 番から P-CSCF の 5060 番へ
      - Security-Client: 自分のアソシエーションの申し出
      - Require: "`sec-agree`。Proxy-Require にも入る"
      - Authorization: "algorithm は入れない。nonce と response は空"
  - id: pcscf-keep
    do: Security-Client を預かる
    at: pcscf
    fields:
      - 選ぶ方式: sec-agree があるので IMS-AKA
      - 外して保存するもの: Security-Client
      - Authorization に足すもの: '`integrity-protected="no"`'
  - id: reg1-p-i
    msg: REGISTER
    from: pcscf
    to: icscf
    proto: SIP
    note: (1 回目)
  - id: reg1-i-s
    msg: REGISTER
    from: icscf
    to: scscf
    proto: SIP
    note: (1 回目)
  - id: mar
    msg: MAR
    from: scscf
    to: hss
    proto: Cx
    fields:
      - 見たもの: '`integrity-protected="no"`。IMS-AKA の最初の登録'
      - SIP-Auth-Data-Item: "方式 `Digest-AKAv1-MD5` の項目を 1 つ"
  - id: hss-key
    val: K・OPc
    note: USIM と同じ鍵
    at: hss.secret
    slot: key
    fields:
      - 書いてある場所: "加入者 10 の `aka:`。AMF と SQN_HE もここにある"
  - id: hss-sqn
    val: SEQ
    note: SQN_HE。前のベクトルの番号
    at: hss.secret
    slot: sqn
  - id: hss-sqn-next
    val: SEQ+1
    note: SQN_HE。IND も 1 つ進める
    at: hss.secret
    slot: sqn
    fields:
      - 進めるもの: SQN_HE の SEQ と IND（TS 33.102 C.3.4）
      - 置き場所: HSS の Store。比べて置き換えるので、HSS が何台でも同じ値は 2 回使わない
  - id: hss-milenage
    flow: MILENAGE
    from: hss.secret
    to: hss.vector
    fields:
      - 選ぶもの: 新しい RAND（16 オクテットの乱数）
      - 計算するもの: K と OPc から f1〜f5 で MAC、XRES、CK、IK、AK
      - AUTN: SQN を AK で隠したもの、AMF、MAC-A
  - id: hss-question
    val: RAND・AUTN
    note: 端末へのチャレンジ
    at: hss.vector
    slot: question
  - id: hss-answer
    val: XRES・CK・IK
    note: 認証応答の期待値と鍵
    at: hss.vector
    slot: answer
  - id: maa
    msg: MAA
    from: hss.vector
    to: scscf
    proto: Cx
    fields:
      - SIP-Authenticate: RAND と AUTN を並べた 32 オクテット
      - SIP-Authorization: XRES
      - Confidentiality-Key: CK
      - Integrity-Key: IK
  - id: scscf-kept
    val: XRES・IK・CK
    note: RAND と一緒に取っておく
    at: scscf.store
    fields:
      - 取っておくもの: RAND、XRES、IK、CK。認証待ちの記録に入れる
      - 使うとき: 2 回目の REGISTER の response を検証するとき
  - id: scscf-nonce
    val: RAND‖AUTN
    note: base64 にして nonce に
    at: scscf.nonce
    fields:
      - nonce: RAND と AUTN を並べた 32 オクテットを base64 にしたもの
      - P-CSCF 向けのもの: "`ik` と `ck` のパラメータ"
  - id: r401-s-i
    msg: "401"
    from: scscf.nonce
    to: icscf
    proto: SIP
    fields:
      - WWW-Authenticate: "algorithm ごとに 1 つ。`AKAv2-SHA-256` が先、`AKAv1-MD5` が後。どちらにも nonce、`ik`、`ck`"
  - id: r401-i-p
    msg: "401"
    from: icscf
    to: pcscf
    proto: SIP
  - id: pcscf-sa
    do: 鍵を外し、自分の申し出を足す
    at: pcscf
    fields:
      - 外すもの: "`ik` と `ck`。鍵は UE まで運ばれない"
      - 足すもの: Security-Server。保護サーバーポートは 5064 番
  - id: r401-p-ue
    msg: "401"
    from: pcscf
    to: volte10
    proto: SIP
    fields:
      - 届く先: UE の 5060 番
  # IMS-AKA の 2 回目（手順 7 から 12）
  - id: ue-verify
    do: 網を認証する
    at: volte10
    fields:
      - 比べるもの: AUTN の MAC と、USIM が計算した MAC
      - もう 1 つの確認: SQN が新しいこと
      - 計算するもの: RES、CK、IK
  - id: reg2-ue-p
    msg: REGISTER
    from: volte10
    to: pcscf
    proto: SIP
    note: (2 回目)
    fields:
      - 送り先: UE の 5062 番から P-CSCF の 5064 番へ
      - Security-Verify: P-CSCF の Security-Server を写したもの
      - Authorization: "`algorithm=AKAv2-SHA-256`。RES と IK と CK から作るパスワードの response"
  - id: pcscf-verify
    do: 取り決めを確かめる
    at: pcscf
    fields:
      - 届いた先: 保護サーバーポート 5064 番
      - Security-Verify: 自分が送った Security-Server と同じ
      - Authorization に足すもの: '`integrity-protected="yes"`'
  - id: reg2-p-i
    msg: REGISTER
    from: pcscf
    to: icscf
    proto: SIP
    note: (2 回目)
  - id: reg2-i-s
    msg: REGISTER
    from: icscf
    to: scscf
    proto: SIP
    note: (2 回目)
  - id: scscf-verify
    do: RES を検証する
    at: scscf
    fields:
      - 計算: UE が書いた algorithm の Digest。パスワードは XRES と IK と CK から作る
      - 一致したとき: SAR で登録を HSS に知らせる
  - id: sar
    msg: SAR
    from: scscf
    to: hss
    proto: Cx
  - id: saa
    msg: SAA
    from: hss
    to: scscf
    proto: Cx
  - id: ok-s-i
    msg: 200 OK
    from: scscf
    to: icscf
    proto: SIP
  - id: ok-i-p
    msg: 200 OK
    from: icscf
    to: pcscf
    proto: SIP
  - id: ok-p-ue
    msg: 200 OK
    from: pcscf
    to: volte10
    proto: SIP
    fields:
      - 送り先: P-CSCF の 5064 番から UE の 5062 番へ
      - このあと: UE はすべての要求を 5064 番に送る
      - P-Associated-URI: 規制されていない識別子。先頭が既定
  # Rx の信号の経路
  - id: aar-sig
    msg: AAR
    from: pcscf
    to: epc
    proto: Rx
    note: (信号の経路)
    fields:
      - Flow-Usage: AF_SIGNALLING
      - Media-Component-Number: 0。Flow-Number も 0
      - Specific-Action: 2 と 4。bearer の喪失と解放
      - Framed-IP-Address: 172.28.0.120
  - id: aaa-sig
    msg: AAA
    from: epc
    to: pcscf
    proto: Rx
    note: (信号の経路)
    fields:
      - Result-Code: DIAMETER_SUCCESS (2001)
      - PCRF がしたこと: このアドレスの IP-CAN セッションと結び付けた
  - id: reg-ue2
    msg: REGISTER
    from: ue2
    to: pcscf
    proto: SIP
    note: (ソフトフォン)
    fields:
      - 認証: SIP Digest とパスワード
      - アクセス網: attach していない
  - id: aar-ue2
    msg: AAR
    from: pcscf
    to: epc
    proto: Rx
    note: (ue2 の信号の経路)
    fields:
      - Framed-IP-Address: 172.28.0.101
  - id: aaa-ue2
    msg: AAA
    from: epc
    to: pcscf
    proto: Rx
    note: (ue2 の信号の経路)
    fields:
      - Experimental-Result-Code: IP-CAN_SESSION_NOT_AVAILABLE (5065)
  - id: pcscf-nopolicy
    do: ポリシー制御なしで扱う
    at: pcscf
    fields:
      - この UE については: 通話の AAR も送らない
  # 通話のメディアと dedicated bearer
  - id: inv-10-p
    msg: INVITE
    from: volte10
    to: pcscf
    proto: SIP
    fields:
      - Request-URI: "`tel:+12025550112`"
      - Supported: "`100rel, timer, 199, precondition`。Require には入れない"
      - SDP: offer。AMR-WB が先で、PCMU は最後
      - "curr:qos local": "`none`。まだ資源を確保していない"
      - "des:qos": "local は `mandatory`、remote は `optional`"
  - id: inv-p-12
    msg: INVITE
    from: pcscf
    to: volte12
    proto: SIP
    note: (両側の S-CSCF と MMTel AS を通ったあと)
  - id: r183-12-p
    msg: "183"
    from: volte12
    to: pcscf.sdp
    proto: SIP
    fields:
      - Require: "`100rel`、`precondition`"
      - SDP: "answer。`m=audio 60734 RTP/AVP 96 100` と `b=AS:41`"
      - "conf:qos": "`remote sendrecv`。発信側の資源がそろったら知らせてほしい"
      - "des:qos": 発信側の区間も mandatory に上げる
  - id: pc-offer-as
    val: b=AS:80
    note: offer。volte10 が受ける帯域
    at: pcscf.sdp
    slot: offer
  - id: pc-answer-as
    val: b=AS:41
    note: answer。volte12 が受ける帯域
    at: pcscf.sdp
    slot: answer
    fields:
      - offer の b=AS: 80。PCMU に合わせた値
      - answer の b=AS: 41。volte12 が選んだ AMR-WB
      - フローの両端: 上りは answer の c= から、offer の c= と m= のポートへ。offer が指すのは中継ノード
  - id: pc-map
    flow: TS 29.213
    from: pcscf.sdp
    to: pcscf.aar
    fields:
      - 上りの帯域: 下りの SDP（相手が送った offer）の b=AS から。相手が受けられる量
      - 下りの帯域: 上りの SDP（volte12 が送った answer）の b=AS から
      - 単位: kbit/s の b=AS を 1000 倍して bit/s にする
  - id: pc-ul
    val: UL 80000
    note: Max-Requested-Bandwidth-UL
    at: pcscf.aar
    slot: ul
  - id: pc-dl
    val: DL 41000
    note: Max-Requested-Bandwidth-DL
    at: pcscf.aar
    slot: dl
  - id: aar-12
    msg: AAR
    from: pcscf.aar
    to: epc.rule
    proto: Rx
    note: (着信側のメディア)
    fields:
      - AF-Application-Identifier: "`urn:urn-7:3gpp-service.ims.icsi.mmtel`"
      - Media-Sub-Component: フロー 1 と 2。RTP と RTCP
      - Flow-Description: "`permit in 17 from 172.28.0.121 to 172.28.0.50 40004`"
      - Rx-Request-Type: INITIAL_REQUEST
  - id: ep-qci
    val: QCI 1
    note: 帯域を保証する会話音声
    at: epc.rule
    slot: qci
    fields:
      - 許可するもの: 音声だけ。種類は QCI 1
      - 速度: P-CSCF が求めた帯域から。単位は kbit/s
  - id: ep-rate
    val: 80 / 41
    note: 上り / 下り kbit/s
    at: epc.rule
    slot: rate
  - id: ep-default
    val: "5"
    note: default。QCI 5、信号
    at: epc.bearer
    slot: default
  - id: aaa-12
    msg: AAA
    from: epc.rule
    to: pcscf
    proto: Rx
    note: (着信側のメディア)
    fields:
      - Result-Code: DIAMETER_SUCCESS (2001)
  - id: ep-make
    flow: dedicated bearer
    from: epc.rule
    to: epc.bearer
    fields:
      - 作るもの: 同じ PDN 接続に、音声のための bearer をもう 1 本
      - default bearer: 5 のまま残る
  - id: ep-dedicated
    val: "6"
    note: dedicated。QCI 1、linked 5
    at: epc.bearer
    slot: dedicated
  - id: bearer-12
    msg: ACTIVATE DEDICATED EPS BEARER CONTEXT REQUEST
    from: epc.bearer
    to: volte12
    proto: HTTP
    fields:
      - eps_bearer_identity: 6。linked は default bearer の 5
      - eps_qos: QCI 1。上り 80、下り 41 kbit/s
      - tft: UE と中継ノードの間の RTP と RTCP、上下で 4 つ
  - id: ue12-reserved
    do: 資源を確保したとみなす
    at: volte12
    fields:
      - 応答: "`activate-dedicated-eps-bearer-context-accept`"
      - プリコンディション: 自分の区間を sendrecv にする
  - id: aar-10
    msg: AAR
    from: pcscf
    to: epc
    proto: Rx
    note: (発信側のメディア)
    fields:
      - きっかけ: volte10 へ向かう 183。同じ answer を持っている
      - Framed-IP-Address: 172.28.0.120
  - id: aaa-10
    msg: AAA
    from: epc
    to: pcscf
    proto: Rx
    note: (発信側のメディア)
    fields:
      - Result-Code: DIAMETER_SUCCESS (2001)
  - id: bearer-10
    msg: ACTIVATE DEDICATED EPS BEARER CONTEXT REQUEST
    from: epc
    to: volte10
    proto: HTTP
    fields:
      - tft: 相手のアドレスは中継ノードの 172.28.0.50
  - id: r183-p-10
    msg: "183"
    from: pcscf
    to: volte10
    proto: SIP
    fields:
      - 送るとき: 発信側の AAR に AAA が返ってから
  # プリコンディション
  - id: prack
    msg: PRACK
    from: volte10
    to: pcscf
    proto: SIP
    fields:
      - RAck: 183 の RSeq と、INVITE の CSeq
  - id: prack-ok
    msg: 200 (PRACK)
    from: pcscf
    to: volte10
    proto: SIP
  - id: update-10-p
    msg: UPDATE
    from: volte10
    to: pcscf
    proto: SIP
    fields:
      - "curr:qos local": "`sendrecv`。dedicated bearer を受け取ったから"
      - 送るとき: PRACK に 200 が返ってから
  - id: update-p-12
    msg: UPDATE
    from: pcscf
    to: volte12
    proto: SIP
  - id: update-ok-12
    msg: 200 (UPDATE)
    from: volte12
    to: pcscf
    proto: SIP
    fields:
      - "curr:qos local": "`sendrecv`"
      - "curr:qos remote": "`sendrecv`。両方の区間がそろった"
  - id: update-ok-10
    msg: 200 (UPDATE)
    from: pcscf
    to: volte10.table
    proto: SIP
    fields:
      - "curr:qos local": "`sendrecv`。volte12 から見た値"
      - "curr:qos remote": "`sendrecv`"
  - id: q10-remote-sr
    val: sendrecv
    note: remote
    at: volte10.table
    slot: remote
    fields:
      - 読み替え: 相手の local は自分の remote
      - 発信側の表: 両方の区間が current になる
  - id: q12-local-none
    val: none
    note: local
    at: volte12.table
    slot: local
  - id: q12-remote-none
    val: none
    note: remote
    at: volte12.table
    slot: remote
  - id: q12-alert-wait
    val: 待機
    at: volte12.alert
    slot: state
  - id: q10-local-sr
    val: sendrecv
    note: local
    at: volte10.table
    slot: local
  - id: q10-remote-none
    val: none
    note: remote
    at: volte10.table
    slot: remote
  - id: q12-local-sr
    val: sendrecv
    note: local
    at: volte12.table
    slot: local
  - id: q12-remote-sr
    val: sendrecv
    note: remote
    at: volte12.table
    slot: remote
  - id: q12-alert-met
    val: 条件成立
    at: volte12.alert
    slot: state
  - id: q12-alert-180
    val: 鳴動中
    at: volte12.alert
    slot: state
  - id: pre-met
    flow: 照合
    from: volte12.table
    to: volte12.alert
    fields:
      - 表の行: 区間（local と remote）と向き（send と recv）の組
      - 鳴らす条件: mandatory の行がすべて current
  - id: r180-12-p
    msg: "180"
    from: volte12
    to: pcscf
    proto: SIP
    fields:
      - ここで初めて: 資源がそろったので呼び出しを始める
  - id: r180-p-10
    msg: "180"
    from: pcscf
    to: volte10
    proto: SIP
    fields:
      - 発信側で見ると: UPDATE への 200 より先に届くことがある
  - id: ok-inv-12
    msg: 200 (INVITE)
    from: volte12
    to: pcscf
    proto: SIP
    fields:
      - SDP: 無い。answer は 183 で届いている
  - id: ok-inv-10
    msg: 200 (INVITE)
    from: pcscf
    to: volte10
    proto: SIP
  - id: ack
    msg: ACK
    from: volte10
    to: pcscf
    proto: SIP
  # 網が bearer を落とす
  - id: epc-deact
    do: 音声の bearer を非活性化する
    at: epc
    fields:
      - 始めるもの: 網が始める EPS bearer コンテキストの非活性化
      - きっかけ: bearer への DELETE。ラボのボタンか `curl`
  - id: deact-10
    msg: DEACTIVATE EPS BEARER CONTEXT REQUEST
    from: epc
    to: volte10
    proto: HTTP
    note: (イベントストリーム)
  - id: asr
    msg: ASR
    from: epc
    to: pcscf
    proto: Rx
    fields:
      - Abort-Cause: BEARER_RELEASED (0)
      - RAR でない理由: 音声の bearer がこのセッションのメディアをすべて運んでいた
  - id: asa
    msg: ASA
    from: pcscf
    to: epc
    proto: Rx
    fields:
      - Result-Code: DIAMETER_SUCCESS (2001)
  - id: str
    msg: STR
    from: pcscf
    to: epc
    proto: Rx
    note: (続いて STA)
    fields:
      - 終えるもの: この通話の Rx のセッション
  - id: pcscf-bye
    do: 保存したダイアログから BYE を作る
    at: pcscf
    fields:
      - 材料: Contact、タグ、CSeq、経路
      - 送る先: 相手の側と、サービスを受ける UE
  - id: bye-core
    msg: BYE
    from: pcscf
    to: scscf
    proto: SIP
    note: (volte10 の名前で)
    fields:
      - Reason: '`SIP;cause=503;text="Service Unavailable"`'
  - id: bye-10
    msg: BYE
    from: pcscf
    to: volte10
    proto: SIP
    fields:
      - Reason: "`SIP;cause=503`"
      - このプロジェクトが足したもの: 信号の経路が残る UE にも知らせる
  - id: bye-12
    msg: BYE
    from: pcscf
    to: volte12
    proto: SIP
    note: (S-CSCF と MMTel AS を通ったあと)
  - id: deact-12
    msg: DEACTIVATE EPS BEARER CONTEXT REQUEST
    from: epc
    to: volte12
    proto: HTTP
    note: (イベントストリーム)
    fields:
      - その前に: volte12 の側の P-CSCF が STR でセッションを終える
  # ISIM の無い端末の識別子
  - id: id-derive
    do: IMSI から識別子を作る
    at: volte10
    fields:
      - カード: USIM だけで、ISIM が無い。USIM には IMSI と鍵がある
      - プライベートユーザ識別子: "`001010000000010@ims.mnc001.mcc001.3gppnetwork.org`"
      - 一時的なパブリックユーザ識別子: "`sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org`"
  - id: id-reg
    msg: REGISTER
    from: volte10
    to: pcscf
    proto: SIP
    fields:
      - From と To: 一時的なパブリックユーザ識別子
      - Authorization の username: プライベートユーザ識別子
  - id: id-saa
    msg: SAA
    from: hss
    to: scscf
    proto: Cx
    fields:
      - 一時的な識別子: "`<BarringIndication>` が付く。規制されている"
      - 規制されない識別子: "`sip:+12025550110@…` と `tel:+12025550110`。同じ暗黙の登録セット"
  - id: id-scscf
    do: P-Associated-URI を並べる
    at: scscf
    fields:
      - 並べるもの: 規制されていない識別子だけ
      - 先頭: 既定のパブリックユーザ識別子。プロファイルの規制されていない最初のもの
  - id: id-ok
    msg: 200 OK
    from: pcscf
    to: volte10
    proto: SIP
    note: (REGISTER への応答)
    fields:
      - P-Associated-URI: "`<sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>`"
      - P-Associated-URI: "`<tel:+12025550110>`"
  - id: id-ue
    do: 最初の URI を既定にする
    at: volte10
    fields:
      - 既定のパブリックユーザ識別子: P-Associated-URI の最初の URI
      - 登録した識別子: 一覧に無いので、規制されたものとして扱う
  - id: id-inv
    msg: INVITE
    from: volte10
    to: pcscf
    proto: SIP
    fields:
      - From: "`<sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>`"
      - P-Preferred-Identity: 付けない
  - id: id-pcscf
    do: 網が保証する識別子を入れる
    at: pcscf
    fields:
      - P-Preferred-Identity が無いとき: 既定の識別子を P-Asserted-Identity に入れる
  - id: id-inv-p-s
    msg: INVITE
    from: pcscf
    to: scscf
    proto: SIP
    fields:
      - P-Asserted-Identity: "`<sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>`"
```

---

# VoLTE の呼の流れ

（アクセス網、IMS-AKA、Rx でのポリシー制御、VoLTE の通話）

---

[layout: summary]

## このデッキで分かること

最初の問い。携帯電話から発信すると、相手の電話が鳴る前に、網は何を用意しているでしょうか。用意しているのは、両側の端末の音声の bearer です。着信側は、両方の資源がそろってから鳴ります。

- VoLTE の端末が、SIP Digest で登録するソフトフォンとどこで違うか。
- UE が EPC に attach し、P-CSCF のアドレスを受け取るしくみ。
- IMS-AKA で、UE と網が互いを認証するしくみ。
- ISIM の無い端末が IMSI から作る識別子と、そのうち網が規制するもの。
- P-CSCF が Rx で PCRF に音声の資源を求め、網が bearer を作るしくみ。
- 資源がそろうまで着信側を鳴らさない、プリコンディションのしくみ。
- 網が bearer を失ったときに、P-CSCF が通話を終わらせるしくみ。

> 手順書 [VoLTE の呼の流れ](../../../docs/guide/ja/volte.md)（`docs/guide/ja/volte.md`）
> 仕様の版は手順書の冒頭にあります。TS 24.229 V20.1.0、TS 29.214 V20.0.0、TS 24.301 V20.1.0、TS 33.203、TS 33.102、TS 35.206、TS 35.208、RFC 3310、RFC 3329、RFC 3312、RFC 4867、GSMA IR.92 v24.0 などです。
> 本 [VoLTE の登録と通話](../../../docs/book/ja/volte.md)、[携帯のアクセスと、別の事業者の網](../../../docs/book/ja/access-and-borders.md)

---

## ソフトフォンの通話から変わること

| | ソフトフォン（SIP Digest、PCMU） | VoLTE の端末 |
| --- | --- | --- |
| アクセス網 | 無い。P-CSCF は設定で与える | EPC に attach する。P-CSCF は網が教える |
| 認証 | SIP Digest とパスワード | IMS-AKA と sec-agree。パスワードは無い |
| 資源 | 考えない | P-CSCF が Rx で PCRF に求める |
| 呼び出し | 183 のあとすぐ | 両側の bearer がそろってから |
| 音声 | PCMU の RTP | AMR-WB、RTCP、telephone-event |
| 切断 | UE の BYE だけ | 網が bearer を失うと P-CSCF が切る |
| 識別子 | 設定で与え、登録したものを使う | IMSI から作る。登録したものは規制される |

- すべて左の列のままだと何が困るでしょうか。音声の通り道ができる前に着信側が鳴り、出ても何も聞こえません。
- ソフトフォンはそのまま動きます。EPC スタブを通らない UE は PCRF が知らないので、P-CSCF はポリシー制御なしで扱います。

> 手順書 [「VoLTE の端末とソフトフォンの違い」](../../../docs/guide/ja/volte.md#volte-の端末とソフトフォンの違い)。IR.92 4.4、2.4.1、2.4.2.3、3.2.1。TS 33.203 6.1.1、7。TS 29.214 4.4.1。TS 24.229 5.2.8.1.2。RFC 3312。

---

## 登場するノード

```ims-scene
id: nodes
nodes: [volte10, epc, volte12, pcscf, ue2, icscf, hss, scscf, mmtel]
lead: VoLTE の端末が増やすのは左の 3 つです。アクセス網と、そこにつながる 2 台の端末です。
steps:
  - id: volte10
    title: volte10（172.28.0.120）
    focus: [volte10]
    text: |
      発信側です。番号は `tel:+12025550110` で、加入者 10 の USIM に K と OPc があります。
  - id: volte12
    title: volte12（172.28.0.121）
    focus: [volte12]
    text: 着信側です。番号は `tel:+12025550112` で、呼び出し時間のあとに自分で応答します。
  - id: epc
    title: EPC スタブと PCRF（172.28.0.80）
    focus: [epc]
    checkpoint: true
    text: |
      役割 `epc` の 1 つのノードです。端末には HTTP の 8080 番で、P-CSCF には Rx の 3868 番で応答します。
      本物の網では PDN GW と PCRF が別のノードで、あいだに Gx があります。
  - id: pcscf
    title: P-CSCF（172.28.0.40）
    focus: [pcscf]
    text: |
      SIP の 5060 番と、IMS-AKA の端末のための保護サーバーポート 5064 番で待ちます。
      PCRF に対する Rx のクライアントでもあります。
  - id: core
    title: I-CSCF、S-CSCF、HSS（172.28.0.20、30、10）
    focus: [icscf, scscf, hss]
    checkpoint: true
    text: |
      S-CSCF が IMS-AKA で認証を求め、HSS が認証ベクトルを作ります。
      REGISTER は 1 回目も 2 回目も I-CSCF を通ります。
  - id: others
    title: ue2 と MMTel AS（172.28.0.101、75）
    focus: [ue2, mmtel]
    text: |
      ue2 は attach しないソフトフォンで、PCMU だけを offer します。
      MMTel AS は付加サービスのデッキと同じで、VoLTE の通話もすべてここを通ります。
  - id: added
    title: VoLTE が加える 3 つのノード
    focus: [volte10, epc, volte12]
    checkpoint: true
    text: |
      2 台の VoLTE の端末と、アクセス網の代わりの EPC スタブです。
      P-CSCF から先のノードは、ソフトフォンの登録と通話のときと同じです。
```

| ノード | アドレス | VoLTE の通話での役割 |
| --- | --- | --- |
| volte10 | 172.28.0.120 | 発信側。`tel:+12025550110`。加入者 10。 |
| volte12 | 172.28.0.121 | 着信側。`tel:+12025550112`。加入者 12。 |
| ue2、SIPp | 172.28.0.101、102 | PCMU だけのソフトフォンと、IMS-AKA の試験相手。 |
| EPC スタブと PCRF | 172.28.0.80 | 役割 `epc`。UE の API は HTTP の 8080、Rx は 3868。 |
| P-CSCF | 172.28.0.40 | 5060 番と保護サーバーポート 5064 番。Rx のクライアント。 |
| S-CSCF、HSS | 172.28.0.30、10 | IMS-AKA の challenge と、認証ベクトル。 |
| MMTel AS、中継ノード | 172.28.0.75、50 | 付加サービスのデッキと同じ。中継は RTCP も通す。 |

- volte10 と volte12 は `compose.yaml` のプロファイル `volte` のサービスです。鍵は `deploy/compose/hss.yaml` に、加入者ごとのコンテナのアドレスは `deploy/compose/epc.yaml` にあります。
- ラボ（172.28.0.60）は volte10 と volte12 を動かし、シーケンス図に Rx を出し、網の手順を始める EPC スタブのパスをホストへ中継します。

> 手順書 [「登場するノード」](../../../docs/guide/ja/volte.md#登場するノード)

---

## attach と P-CSCF の発見

```ims-scene
id: attach
view: ladder
nodes: [volte10, epc, pcscf]
lead: 端末は P-CSCF のアドレスをアクセス網から受け取ります。設定には書いてありません。
steps:
  - id: cell
    title: セルの情報を読む
    show: [at-si]
    text: |
      報知する無線が無いので、スタブはシステム情報を HTTP のリソースにしています。
      端末はこの値を P-Access-Network-Info に書きます。
  - id: stream
    title: attach の前にイベントストリームを開く
    show: [at-stream]
    checkpoint: true
    text: |
      網が自分から送るものは開いたままのこの応答に少しずつ届きます。
      attach より先に開くので、attach した直後に網が送るものも受け取れます。
  - id: request
    title: ATTACH REQUEST で IMS の APN につなぐ
    show: [at-req]
    text: EMM の ATTACH REQUEST が、ESM の PDN CONNECTIVITY REQUEST を運びます。PCO で P-CSCF のアドレスを求めます。
  - id: accept
    title: ATTACH ACCEPT がアドレスと bearer を渡す
    show: [at-accept]
    checkpoint: true
    text: |
      default bearer は QCI 5 で、IMS の信号のためのものです。
      P-CSCF のアドレスは PCO の識別子 000CH のコンテナに入っています。
  - id: complete
    title: ATTACH COMPLETE で attach が終わる
    show: [at-complete]
    text: PDN 接続ができました。トンネルは無く、端末のパケットはそのまま相手に届きます。
  - id: decide
    title: 端末が P-CSCF を決める
    show: [ue-pcscf]
    text: |
      一覧の先頭のアドレスだけを使います。PCO にポートは無いので、標準の 5060 番に送ります。
  - id: register
    title: 最初の REGISTER がそのアドレスへ
    show: [reg1-ue-p]
    detail: []
    checkpoint: true
    text: ここから登録が始まります。中身は次のシーンで 1 区間ずつ読みます。
```

```ladder
volte10, EPC スタブ
volte10 -> EPC スタブ: GET /system-information // セル。MCC 001、MNC 01、TAC 1
volte10 -> EPC スタブ: GET /ues/001010000000010/events // イベントストリームは開いたまま
volte10 -> EPC スタブ: POST /ues/001010000000010/attach-request // ATTACH REQUEST、APN ims
volte10 <-- EPC スタブ: 200、ATTACH ACCEPT と ACTIVATE DEFAULT EPS BEARER CONTEXT REQUEST
volte10 -> EPC スタブ: POST /ues/001010000000010/attach-complete
```

| ATTACH ACCEPT の中 | 見どころ |
| --- | --- |
| `eps_bearer_identity` 5、`qci` 5 | IMS の信号のための default bearer。 |
| `pdn_address` | 加入者の静的なアドレス 172.28.0.120。 |
| PCO の `000CH` のコンテナ | P-CSCF のアドレス 172.28.0.40。ポートは 5060。 |

> 手順書 [「attach」](../../../docs/guide/ja/volte.md#attach)。IR.92 4.4.1、4.5。TS 23.203 6.1.7。TS 24.008 10.5.6.3。TS 24.229 L.2.2.1、7.2A.4.3、L.3.1.1。

---

## IMS-AKA の最初の REGISTER と 401（1〜6）

```ims-scene
id: challenge
nodes: [volte10, pcscf, icscf, scscf, hss]
lead: HSS が渡すのはパスワードではなく、1 回だけ使う認証ベクトルです。
steps:
  - id: send
    title: 保護されていない REGISTER
    only: [reg1-ue-p]
    checkpoint: true
    text: |
      端末が 5060 番に送る REGISTER は、この 1 通だけです。
      Authorization の nonce と response は空で、誰を認証するかだけを伝えます。
  - id: keep
    title: P-CSCF が Security-Client を預かる
    show: [pcscf-keep]
    zoom: [volte10, pcscf]
    checkpoint: true
    text: |
      sec-agree の Security-Client を見て、IMS-AKA を選びます。
      外して保存し、まだ何にも保護されていないことを `integrity-protected` で伝えます。
  - id: forward
    title: I-CSCF を通って S-CSCF へ
    show: [reg1-p-i, reg1-i-s]
    active: reg1-i-s
    checkpoint: true
    text: |
      I-CSCF は UAR と UAA で担当の S-CSCF を問い合わせます。登録のデッキと同じなので、図では省いています。
  - id: mar
    title: S-CSCF が認証ベクトルを求める（MAR）
    only: [reg1-i-s, mar]
    zoom: [icscf, hss, scscf]
    checkpoint: true
    text: |
      方式を `Unknown` のままにせず、IMS-AKA を名指しします。
      そう決められるのは、P-CSCF が付けた `integrity-protected="no"` を見たからです。
  - id: keys
    title: HSS が持つのは鍵と SQN だけ
    open: hss
    show: [hss-key, hss-sqn]
    active: hss-key
    checkpoint: true
    text: |
      K と OPc は端末の USIM にも同じ値があります。共有する秘密はこれだけです。
      SQN_HE は前のベクトルに使った番号です。
  - id: sqn
    title: HSS が SQN_HE を 1 つ進める
    open: hss
    show: [hss-sqn-next]
    checkpoint: true
    text: |
      端末は、前に受けたものより新しい SQN だけを受け入れます。古いチャレンジを使い回されないようにするためです。
      進めた値は HSS の Store に置くので、HSS が何台あっても同じ番号を 2 回使いません。
  - id: vector
    title: HSS が鍵から認証ベクトルを計算する
    open: hss
    show: [hss-milenage, hss-question, hss-answer]
    active: hss-milenage
    checkpoint: true
    text: |
      新しい RAND を選び、K と OPc から MILENAGE の関数で残りの値を作ります。
      RAND と AUTN は端末へのチャレンジで、XRES は認証応答の期待値、CK と IK はアソシエーションの鍵です。
  - id: maa
    title: 認証ベクトルが MAA で S-CSCF へ
    open: hss
    show: [maa]
    checkpoint: true
    text: MAA はベクトルを作った部分から出て、S-CSCF に届きます。認証応答を検証するのは、HSS ではなく S-CSCF です。
  - id: store
    title: S-CSCF が XRES と鍵を保存する
    open: scscf
    show: [scscf-kept]
    text: |
      MAA が届けたもののうち、XRES、IK、CK は、2 回目の REGISTER を検証するまで認証待ちの記録に置きます。
      このうち、端末に送るものは 1 つもありません。
  - id: nonce
    title: RAND と AUTN が nonce になる
    open: scscf
    show: [scscf-nonce]
    checkpoint: true
    text: |
      端末に送るのは RAND と AUTN だけです。そのまま並べて base64 にし、nonce にします。鍵は P-CSCF 向けの別のパラメータに入れます。
      WWW-Authenticate は示す algorithm ごとに 1 つで、先が AKAv2-SHA-256、後が後方互換のための AKAv1-MD5 です。
  - id: challenge-401
    title: 401 がチャレンジを運び出す
    open: scscf
    only: [scscf-kept, scscf-nonce, r401-s-i]
    text: 401 は失敗ではなく、決まった手順の一部です。nonce を作った部分から、I-CSCF に向けて出ていきます。
  - id: back
    title: 401 が P-CSCF まで戻る
    show: [r401-i-p]
    text: 各ノードは自分の Via を取り除きます。nonce と鍵のパラメータはそのまま P-CSCF に届きます。
  - id: strip
    title: P-CSCF が鍵を外し、自分の申し出を足す
    show: [pcscf-sa]
    checkpoint: true
    text: |
      `ik` と `ck` はここで消えます。端末は同じ鍵を自分の K と RAND から計算できるので、送る必要がありません。
  - id: ue
    title: 401 が端末に届く
    show: [r401-p-ue]
    text: 行きも帰りも 5060 番です。保護ポートを使うのはこのあとの REGISTER からです。
```

| # | 区間 | 見どころ |
| --- | --- | --- |
| 698 | UE:5060 → P-CSCF:5060 | `Security-Client`、`Require: sec-agree`。空の nonce と response。 |
| 709 | P-CSCF → I-CSCF | Security-Client を外して保存。`integrity-protected="no"`。 |
| 724 | S-CSCF → HSS（MAR） | 方式 `Digest-AKAv1-MD5` の項目を 1 つ求める。この方式名は AKA のどちらの版でも同じ。 |
| 726 | HSS → S-CSCF（MAA） | RAND と AUTN、XRES、CK、IK。 |
| 727 | S-CSCF → I-CSCF（401） | WWW-Authenticate が 2 つ。`AKAv2-SHA-256` が先。nonce は RAND と AUTN の base64。`ik` と `ck`。 |
| 737 | P-CSCF → UE（401） | `ik` と `ck` を外し、`Security-Server` を足す。 |

> 手順書 [「シーケンス図」](../../../docs/guide/ja/volte.md#シーケンス図) の 1 から 6。TS 24.229 5.1.1.2.2、5.2.2.1、5.2.2.2、5.4.1.1、5.4.1.2.1A。RFC 3329 2.3.1。TS 33.203 Annex H、7.2。TS 29.229 6.3.9。TS 33.102 6.3.2。TS 29.228 6.3。RFC 3310 3.2。

---

## IMS-AKA で網を認証して認証応答を返す（7〜12）

```ims-scene
id: answer
nodes: [volte10, epc, pcscf, icscf, scscf, hss]
lead: 端末も網を認証します。SIP Digest には無かった向きの認証です。
steps:
  - id: verify
    title: 端末が AUTN を確かめる
    only: [r401-p-ue, ue-verify]
    active: ue-verify
    zoom: [volte10, pcscf]
    checkpoint: true
    text: |
      MAC が合えば、網が同じ K を知っていると分かります。
      SQN が新しいことも確かめ、そのうえで RES、CK、IK を計算します。
  - id: respond
    title: アソシエーションを通る 2 回目の REGISTER
    show: [reg2-ue-p]
    zoom: [volte10, pcscf]
    checkpoint: true
    text: |
      送り先が保護サーバーポートに変わります。response は RES をパスワードにした Digest です。
      Security-Verify は途中の誰かが強い申し出を消していないかを確かめるためのものです。
  - id: check
    title: P-CSCF が取り決めを確かめる
    show: [pcscf-verify]
    zoom: [volte10, pcscf]
    checkpoint: true
    text: 届いたポートと Security-Verify が合っていたので、保護されたものとして扱います。
  - id: forward
    title: また I-CSCF を通って S-CSCF へ
    show: [reg2-p-i, reg2-i-s]
    active: reg2-i-s
    checkpoint: true
    text: 2 回目の UAR と UAA も登録のデッキと同じです。図では省いています。
  - id: res
    title: S-CSCF が RES を確かめる
    only: [reg2-i-s, scscf-verify]
    zoom: [icscf, hss, scscf]
    checkpoint: true
    text: 取っておいた XRES、IK、CK から、UE が書いた algorithm のパスワードを作り、同じ Digest を計算して届いた response と比べます。
  - id: sar
    title: HSS に登録を知らせる（SAR と SAA）
    show: [sar, saa]
    active: sar
    zoom: [icscf, hss, scscf]
    checkpoint: true
    text: ここから先は登録のデッキと同じです。SAA のプロファイルに、一緒に登録される識別子と iFC が入っています。
  - id: ok
    title: 200 OK が端末まで戻る
    only: [ok-s-i, ok-i-p, ok-p-ue]
    active: ok-p-ue
    whole: true
    checkpoint: true
    text: |
      200 OK は保護ポートの組を通って戻り、アソシエーションはこれで確立します。
      このあと端末はすべての要求を 5064 番に送ります。
  - id: aar
    title: P-CSCF が信号の経路を見張る
    show: [aar-sig]
    detail: []
    text: |
      登録できた端末について、信号の bearer を失ったら知らせるよう PCRF に頼みます。
      中身は後半の Rx の節で読みます。
  - id: aaa
    title: PCRF が IP-CAN セッションと結び付ける
    show: [aaa-sig]
    detail: []
    text: 200 OK とこの AAR はどちらが先に P-CSCF を出ることもあります。
```

| # | 区間 | 見どころ |
| --- | --- | --- |
| 740 | UE | AUTN の MAC と SQN を確かめ、RES、CK、IK を計算する。 |
| 740 | UE:5062 → P-CSCF:5064 | `Security-Verify` に Security-Server を写す。RES で計算した response。 |
| 749 | P-CSCF → I-CSCF | 取り決めを確かめ、`integrity-protected="yes"`。 |
| 760、764 | S-CSCF、SAR | UE が書いた algorithm の Digest を計算して比べる。一致したので登録する。 |
| 783 | P-CSCF:5064 → UE:5062 | 200 OK。アソシエーションが確立する。 |
| 786 | P-CSCF → PCRF | AAR。信号の経路（Rx の節）。 |

> 手順書 [「シーケンス図」](../../../docs/guide/ja/volte.md#シーケンス図) の 7 から 12。TS 33.102 6.3.3、C.2。TS 33.203 7.1。RFC 3329。RFC 3310 3.3。TS 24.229 5.4.1.2.2、5.2.2.2。TS 29.214 A.4。

---

## ISIM の無い端末の識別子

```ims-scene
id: identity
nodes: [volte10, pcscf, icscf, scscf, hss]
lead: 端末は IMSI から登録のための識別子を作り、通話には網が返した別の識別子を使います。
steps:
  - id: derive
    title: 端末が IMSI から識別子を作る
    only: [id-derive]
    focus: [volte10]
    checkpoint: true
    text: |
      カードには USIM だけがあり、ISIM がありません。USIM にあるのは IMSI と鍵で、IMS の識別子はありません。
      そこで IMSI 001010000000010 から、プライベートユーザ識別子と一時的なパブリックユーザ識別子を作ります。
  - id: register
    title: 一時的な識別子で登録する
    show: [id-reg]
    text: |
      登録の手順はここまでの 2 つのシーンのとおりです。From と To には、IMSI を含む一時的な識別子を書きます。
      この識別子が現れるのは REGISTER と Cx だけです。
  - id: barred
    title: HSS は一時的な識別子を規制している
    only: [id-saa]
    zoom: [icscf, hss, scscf]
    checkpoint: true
    text: |
      IMSI を含むので、この識別子は網の外に出しません。HSS の加入では `barred_identities` に挙げてあります。
      同じ暗黙の登録セットにある番号の識別子は、規制されていません。
  - id: associated
    title: S-CSCF が規制されていない識別子だけを並べる
    show: [id-scscf]
    focus: [scscf]
    zoom: [icscf, hss, scscf]
    text: プロファイルの識別子のうち、規制されていない最初のものが既定のパブリックユーザ識別子です。それを先頭にして P-Associated-URI に並べます。
  - id: ok
    title: 200 OK が使える識別子を伝える
    only: [id-ok]
    checkpoint: true
    text: 200 OK は I-CSCF と P-CSCF を通って端末に戻ります。図は最後の区間だけを描いています。
  - id: default
    title: 端末が最初の URI を既定の識別子にする
    show: [id-ue]
    focus: [volte10]
    text: |
      最初の URI が既定のパブリックユーザ識別子です。登録した識別子は一覧に無いので、規制されたものとして扱います。
      端末の画面にも、登録を終えるまでは識別子を何も表示しません。
  - id: invite
    title: 通話の From は既定の識別子
    only: [id-inv]
    checkpoint: true
    text: INVITE と MESSAGE の From に既定の識別子を書きます。P-Preferred-Identity は送りません。
  - id: assert
    title: P-CSCF が網の保証する識別子を入れる
    show: [id-pcscf, id-inv-p-s]
    active: id-inv-p-s
    detail: [id-pcscf, id-inv-p-s]
    checkpoint: true
    text: |
      P-Preferred-Identity が無いので、既定の識別子を P-Asserted-Identity に入れて S-CSCF へ送ります。
      規制された識別子からの要求には 403、その識別子あての要求には 404 が返ります。
```

| 識別子 | 値 | 現れる場所 |
| --- | --- | --- |
| プライベートユーザ識別子（private user identity） | `001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | Authorization の `username` と、Cx の User-Name。 |
| 一時的なパブリックユーザ識別子（temporary public user identity） | `sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | REGISTER の From と To、Cx の Public-Identity。ほかには現れない。 |
| 既定のパブリックユーザ識別子（default public user identity） | `sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org` | 200 OK の最初の P-Associated-URI。そのあとの From と P-Asserted-Identity。 |
| 番号の tel URI | `tel:+12025550110` | 2 つ目の P-Associated-URI。 |

```text
REGISTER  volte10 -> P-CSCF  To: <sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org>
200 OK    P-CSCF -> volte10  P-Associated-URI: <sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>
                             P-Associated-URI: <tel:+12025550110>
INVITE    volte10 -> P-CSCF  From: <sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>;tag=...
INVITE    P-CSCF -> S-CSCF   P-Asserted-Identity: <sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org>
```

- `sip && !(sip.CSeq.method == "REGISTER") && frame contains "sip:001010000000010@ims"` に合うパケットはありません。Contact にも IMSI は入らず、ユーザー部は UUID です。ソフトフォンには SIM がありません。識別子は IMC に入っているのと同じように設定で与えられ、登録したものをそのまま使います。

> 手順書 [「ISIM の無い端末の識別子」](../../../docs/guide/ja/volte.md#isim-の無い端末の識別子)。TS 24.229 5.1.1.1A、5.4.1.2.2F、5.1.1.2.1、5.2.6.3.1、5.4.3.2、5.4.3.3、5.1.1.1B.1。TS 23.003 13.2、13.3、13.4B。TS 23.228 E.3.1。TS 29.228 B.2.1。

---

# Rx でのポリシー制御と VoLTE の通話

P-CSCF はポリシーと課金の制御の AF（application function）です。アクセス網が何を運ぶかは PCRF が決めます（TS 29.214 4）。

---

## 信号の経路の AAR（#786）

```ims-scene
id: signalling-path
nodes: [volte10, epc, pcscf, ue2]
lead: 登録した端末ごとに、Rx のセッションが 1 つできます。attach していない端末にはできません。
steps:
  - id: aar
    title: 登録の直後の AAR
    only: [aar-sig]
    checkpoint: true
    text: |
      Media-Component-Description は 1 つで、番号はどちらも 0 です。
      メディアではなく信号の流れだと、`Flow-Usage` が言っています。
  - id: aaa
    title: PCRF がアドレスで端末を見つける
    show: [aaa-sig]
    checkpoint: true
    text: Framed-IP-Address で IP-CAN セッションと結び付け、bearer を失ったら知らせると応答します。
  - id: softphone
    title: attach していないソフトフォンが登録する
    only: [reg-ue2]
    text: ue2 は EPC スタブを通りません。登録そのものは登録のデッキと同じように成功します。
  - id: notfound
    title: PCRF は IP-CAN セッションを見つけられない
    show: [aar-ue2, aaa-ue2]
    active: aaa-ue2
    detail: [aar-ue2, aaa-ue2]
    checkpoint: true
    text: 同じ AAR を送っても、このアドレスの PDN 接続がありません。
  - id: nopolicy
    title: P-CSCF はその端末をポリシー制御なしで扱う
    show: [pcscf-nopolicy]
    text: |
      そのため、ソフトフォンの登録のたびに、この組がキャプチャに出ます。
      登録や通話のデッキのキャプチャにもあります。
```

| AVP | 値 |
| --- | --- |
| Media-Component-Number、Flow-Number | 0、0 |
| `Flow-Usage` | AF_SIGNALLING |
| `Specific-Action` | 2 は INDICATION_OF_LOSS_OF_BEARER、4 は INDICATION_OF_RELEASE_OF_BEARER |
| `Framed-IP-Address` | 172.28.0.120。これで IP-CAN セッションを見つける |

- 登録の直後の AAR です。attach していない UE（ue2、pjsua）には、PCRF が 5065（IP-CAN_SESSION_NOT_AVAILABLE）で応答し、P-CSCF はその UE をポリシー制御なしで扱います。登録や通話のデッキのキャプチャでも、ソフトフォンが登録するたびにこの組があります。
- Rx のセッションは、それぞれ別の Diameter のセッションです。信号の経路には登録した UE ごとに 1 つ、メディアには通話と側ごとに 1 つです。

フィルタは `diameter.Flow-Usage == 2` と `diameter.Experimental-Result-Code == 5065` です。

> 手順書 [「信号の経路」](../../../docs/guide/ja/volte.md#信号の経路)。TS 29.214 4.4.5、A.4。

---

## 通話のメディアの AAR

```ims-scene
id: media
view: ladder
nodes: [volte10, volte12, pcscf, epc]
lead: 音声の通り道は、SDP の answer を見た P-CSCF が頼んで作られます。
steps:
  - id: answer
    title: 183 が answer を運ぶ
    only: [inv-p-12, r183-12-p]
    active: r183-12-p
    detail: [r183-12-p]
    checkpoint: true
    text: |
      INVITE は通話のデッキと同じ経路で届きます。図は両側の S-CSCF と MMTel AS を省いています。
      183 の answer で、どのコーデックをどのポートで使うかが決まります。
  - id: sdp
    title: P-CSCF が offer と answer の帯域を読む
    open: pcscf
    show: [pc-offer-as, pc-answer-as]
    active: pc-answer-as
    text: |
      offer には volte10 が、answer には volte12 が、自分の受けられる帯域を b=AS で書いています。
      フローの両端のアドレスとポートも、同じ 2 つの SDP から読みます。
  - id: derive
    title: 上りの帯域は相手が受けられる量から決まる
    open: pcscf
    show: [pc-map, pc-ul, pc-dl]
    active: pc-map
    checkpoint: true
    text: |
      volte12 が送る上りは、volte10 が受けられる 80 kbit/s までです。下りはその逆です。
      AAR には bit/s に直して入れます。
  - id: aar
    title: 着信側の P-CSCF が資源を求める（AAR）
    open: pcscf
    show: [aar-12]
    checkpoint: true
    text: |
      帯域を組み立てた部分から AAR が出ます。RTP と RTCP のフローはそれぞれの両端のアドレスで書きます。
      offer と answer の m= の行は `Codec-Data` にそのまま入ります。
  - id: grant
    title: PCRF が音声を許可する
    open: epc
    show: [ep-default, ep-qci, ep-rate]
    active: ep-qci
    text: |
      許可するのは音声だけで、種類は QCI 1 です。速度は P-CSCF が求めた帯域から決まります。
      volte12 には、信号のための default bearer 5 がすでにあります。
  - id: aaa
    title: AAA は bearer より先に返る
    show: [aaa-12]
    checkpoint: true
    text: 規則を入れる前か、入れるのと並行して応答します（TS 29.214 4.4.1）。
  - id: make
    title: スタブが dedicated bearer を作る
    open: epc
    show: [ep-make, ep-dedicated]
    active: ep-make
    text: |
      default bearer 5 は残り、音声の bearer 6 がもう 1 本増えます。どちらも同じ PDN 接続に属します。
      TFT の 4 つのフィルタは端末と中継ノードのあいだの RTP と RTCP の上りと下りです。
  - id: bearer
    title: bearer がイベントストリームで端末に届く
    open: epc
    show: [bearer-12]
    checkpoint: true
    text: |
      bearer を作った部分から、ACTIVATE DEDICATED EPS BEARER CONTEXT REQUEST が出ます。
      スタブは AAA を返してから bearer を作るので、P-CSCF が 183 を先へ送るのと前後します。
  - id: reserved
    title: 端末が資源を確保したとみなす
    show: [ue12-reserved]
    text: 着信側はここでプリコンディションの自分の区間を満たします。呼び出しはまだ始めません。
  - id: caller
    title: 同じ answer が発信側でも AAR になる
    show: [aar-10, aaa-10]
    active: aar-10
    detail: [aar-10]
    checkpoint: true
    text: |
      183 は同じ P-CSCF をもう一度、こんどは発信側として通ります。
      1 回の通話で、メディアの Rx のセッションが 2 つできます。信号の経路のセッションとは別です。
  - id: caller-bearer
    title: 発信側にも音声の bearer ができる
    show: [bearer-10]
    checkpoint: true
    text: |
      フィルタの相手のアドレスはもう一方の端末ではなく中継ノードです。volte10 はこれで資源を確保したとみなし、UPDATE で伝えます。
      この bearer と次の 183 は、どちらが先に端末に届くこともあります。
  - id: forward
    title: AAA が返ると 183 が発信側に届く
    show: [r183-p-10]
    whole: true
    text: |
      P-CSCF は AAR の応答が返るまで 183 を渡しません。待つのは AAA だけで、bearer ができるのは待ちません。
      許可されなければ、通話をここで終わらせます。
```

両側の P-CSCF は、SDP の answer がそろうと AAR を送ります。着信側は volte12 からの 183、発信側は volte10 に向かう 183 がきっかけです。

| AVP | 着信側の AAR（#1036）の値 |
| --- | --- |
| `AF-Application-Identifier` | `urn:urn-7:3gpp-service.ims.icsi.mmtel` |
| `Media-Sub-Component` | フロー 1 と 2。RTP と RTCP の `Flow-Description` |
| `Max-Requested-Bandwidth-UL`、`-DL` | 80000 と 41000。b=AS から。単位は bit/s |
| `Flow-Status` | `ENABLED`（2）。sendrecv から |
| `Codec-Data` | offer と answer の m= の行と属性 |
| `Specific-Action` | 2、4、9。bearer の喪失、解放、割り当ての失敗 |
| `Rx-Request-Type` | INITIAL_REQUEST。以後の offer と answer は UPDATE_REQUEST |

> 手順書 [「通話のメディア」](../../../docs/guide/ja/volte.md#通話のメディア)。TS 29.214 A.1。TS 29.213 6.2 Table 6.2.1、6.3。

---

## プリコンディション（資源がそろうまで鳴らさない）

```ims-scene
id: precondition
view: ladder
nodes: [volte10, pcscf, volte12]
lead: 着信側が鳴り始めるのは、両方の区間の資源がそろってからです。
steps:
  - id: invite
    title: INVITE が offer を運ぶ
    only: [inv-10-p, inv-p-12]
    active: inv-10-p
    detail: [inv-10-p]
    checkpoint: true
    text: |
      `curr:qos local` が `none` です。発信側はまだ音声の bearer を持っていません。
      このしくみは Supported で申し出るだけで、Require には入れません。
  - id: answer
    title: 183 が answer を返し、知らせを求める
    open: volte12
    show: [q12-local-none, q12-remote-none, q12-alert-wait, r183-12-p]
    checkpoint: true
    text: |
      着信側は発信側の区間も mandatory に上げ、資源がそろったら知らせてほしいと求めます。
      自分の資源はまだ `none` です。
  - id: resources
    title: AAA が返ると 183 が先へ進む
    show: [r183-p-10]
    text: |
      このあいだに、前のシーンの 2 つの AAR が入ります。P-CSCF が待つのは AAA だけで、bearer ができるのは待ちません。
      発信側の資源がそろったことは、このあとの UPDATE で伝えます。
  - id: prack
    title: PRACK で 183 の受信を確認する
    show: [prack, prack-ok]
    active: prack-ok
    detail: [prack]
    text: 183 は信頼性のある暫定応答なので、確認が要ります。UPDATE はこの 200 を待ちます。
  - id: update
    title: UPDATE が自分の区間を伝える
    open: volte10
    show: [q10-local-sr, q10-remote-none, update-10-p, update-p-12]
    trace: [q10-local-sr]
    active: update-10-p
    detail: [update-10-p]
    checkpoint: true
    text: |
      発信側は dedicated bearer を受け取ったので、`curr:qos local` が `sendrecv` になります。
      状態の更新に使うのは UPDATE です。
  - id: both
    title: 着信側が 200 で両区間の状態を伝える
    open: volte12
    show: [q12-local-sr, q12-remote-sr, update-ok-12]
    trace: [q12-local-sr, q12-remote-sr]
    detail: [update-ok-12]
    focus: [volte12]
    checkpoint: true
    text: 着信側から見た local と remote が、どちらも `sendrecv` になりました。
  - id: ready
    title: 着信側が必須の行を照合する
    open: volte12
    show: [pre-met, q12-alert-met]
    active: pre-met
    trace: [q12-local-sr, q12-remote-sr]
    focus: [volte12]
    text: 着信側から見て local は自分、remote は発信側です。必須の向きが両方の区間でそろうと、呼び出せます。
  - id: alert
    title: ここで初めて呼び出しが始まる
    open: volte12
    show: [q12-alert-180, r180-12-p]
    active: r180-12-p
    trace: [q12-alert-180]
    detail: [pre-met, r180-12-p]
    checkpoint: true
    text: 必須の行がすべて current になったので、着信側は 180 を返します。
  - id: caller
    title: 発信側では 2 つの応答が行き違う
    open: volte10
    show: [r180-p-10, update-ok-10, q10-remote-sr]
    active: r180-p-10
    detail: [r180-p-10, update-ok-10]
    checkpoint: true
    text: |
      P-CSCF は新しい answer の AAR のあいだ 200 を止めるので、180 が先に届くことがあります。着信側から見ると、180 はいつも UPDATE への 200 のあとです。
      200 が届くと、発信側の表でも remote が sendrecv になります。
  - id: answered
    title: 応答と ACK で通話が確定する
    show: [ok-inv-12, ok-inv-10, ack]
    active: ack
    detail: [ok-inv-12]
    whole: true
    text: 200 (INVITE) に SDP はありません。answer は信頼性のある 183 で届いています。
```

```ladder
volte10, P-CSCF, PCRF, volte12
volte10 -> P-CSCF: INVITE // curr:qos local none
P-CSCF -> volte12: INVITE。各 S-CSCF と AS を通る
P-CSCF <-- volte12: 183 // conf:qos remote sendrecv
P-CSCF <-> PCRF: 両側の AAR と AAA // bearer を 1 つずつ
volte10 <-- P-CSCF: 183。続いて PRACK とその 200
volte10 -> P-CSCF -> volte12: UPDATE // curr:qos local sendrecv
volte10 <-- P-CSCF <-- volte12: 200 (UPDATE) // 両方の区間が sendrecv
volte10 <-- P-CSCF <-- volte12: 180 // ここで初めて
volte10 <-- P-CSCF <-- volte12: 200 (INVITE)。続いて ACK
```

- INVITE は `Supported: 100rel, timer, 199, precondition` です。Require には入れません。183 は `Require: 100rel, precondition` です。UPDATE は、PRACK に 200 が返ってから送ります。
- 発信側では、UPDATE への 200 より先に 180 が来ることがあります。P-CSCF が新しい answer の AAR のために、その 200 を止めておくからです。フィルタは `sip.Require contains "precondition"`、プリコンディションの行をすべて探すなら `sdp.media_attr contains "qos"` です。

> 手順書 [「プリコンディション」](../../../docs/guide/ja/volte.md#プリコンディション)。RFC 3312。IR.92 2.4.1。TS 24.229 5.1.3.1。シーケンス図の全体とフレームの番号は手順書にあります。

---

## 網が bearer を落とす

```ims-scene
id: release
view: ladder
nodes: [volte10, volte12, pcscf, scscf, epc]
lead: 端末が切らなくても、資源を取り上げた網が通話を終わらせます。
steps:
  - id: deactivate
    title: 網が音声の bearer を落とす
    only: [epc-deact]
    checkpoint: true
    text: |
      無線が切れたときと同じ、網が始める非活性化です。
      きっかけはラボのボタンか、スタブの bearer のリソースへの `curl` の DELETE です。図は網の中だけを描いています。
  - id: tell
    title: 端末に非活性化を知らせる
    show: [deact-10]
    text: イベントストリームに届きます。volte10 は自分では BYE を送りません。
  - id: asr
    title: PCRF が Rx のセッションを中止する（ASR）
    show: [asr, asa]
    active: asr
    detail: [asr]
    checkpoint: true
    text: |
      失ったフローを RAR で知らせるのではなく、セッションごと終わらせます。
      P-CSCF は ASA で応答します。
  - id: str
    title: P-CSCF も STR でセッションを終える
    show: [str]
    text: 普通の BYE で終わる通話でも、両側の P-CSCF が STR を送ります。Termination-Cause は別の値です。
  - id: build
    title: 保存したダイアログから BYE を作る
    show: [pcscf-bye]
    checkpoint: true
    text: 端末が送るはずだった BYE を P-CSCF が代わりに組み立てます。
  - id: remote
    title: 相手の側へ、サービスを受ける端末の名前で
    show: [bye-core]
    checkpoint: true
    text: Reason で理由が分かります。`cause=503` は、サービスが使えなくなったことを表します。
  - id: ue
    title: サービスを受ける端末にも BYE
    show: [bye-10]
    checkpoint: true
    text: |
      この BYE は、このプロジェクトが足したものです。
      音声の bearer だけを失った端末は信号の経路を持ったままなので、知らせないと通話に残り続けます。
  - id: far
    title: BYE が着信側に届く
    show: [bye-12]
    text: 相手側へは S-CSCF と MMTel AS を通ってから届きます。Reason は同じです。
  - id: release12
    title: 着信側の bearer も解放される
    show: [deact-12]
    whole: true
    text: volte12 の通話が終わると、その側の Rx のセッションも終わり、スタブが bearer を解放します。
```

```ladder
volte10, P-CSCF, S-CSCF, volte12, EPC と PCRF, ラボ
EPC と PCRF <- ラボ: DELETE .../bearers/6
volte10 <- EPC と PCRF: DEACTIVATE EPS BEARER CONTEXT REQUEST（イベントストリーム）
P-CSCF <- EPC と PCRF: ASR、Abort-Cause BEARER_RELEASED（0） // 続いて ASA
P-CSCF -> EPC と PCRF: STR // 続いて STA
P-CSCF -> S-CSCF: volte10 の名前の BYE // cause=503
volte10 <- P-CSCF: BYE // cause=503
P-CSCF -> volte12: BYE。S-CSCF と MMTel AS を通ったあと
volte12 <- EPC と PCRF: DEACTIVATE EPS BEARER CONTEXT REQUEST
```

> 手順書 [「網が bearer を落とす」](../../../docs/guide/ja/volte.md#網が-bearer-を落とす)。TS 29.214 4.4.6.1、4.4.6.2。TS 24.229 5.2.8.1.2。IR.92 2.4.2.3。

---

# 参照

キャプチャの読み方、コード、簡略化したこと、動かし方

---

## EPC スタブが残すものと省くもの

```text
 UE ==(HTTP + JSON: ATTACH REQUEST, ...)==> EPC stub: PDN GW and PCRF (epc role)
 |                                           ^
 |                                           |  Rx (Diameter)
 +------------ SIP ------------> P-CSCF -----+
```

- メッセージの名前と項目は TS 24.301（8.2、8.3）の ESM と EMM のとおりです。URL では小文字です。例は `POST /ues/001010000000010/attach-request` です。
- 網から送るものは、UE のイベントストリーム `GET /ues/<IMSI>/events` に Server-Sent Events で届きます。
- アドレスは加入者ごとに静的です（TS 23.401 5.3.1.1）。トンネルは無く、パケットはそのまま届きます。
- 無線、S1、NAS の符号化とセキュリティ、Gx はありません。PCRF と PDN GW は、`epc` の役割の中で状態を共有します。bearer は記録だけで、QoS の制御もパケットのフィルタもしません。
- 本物の Diameter は Rx だけです。学習者が Wireshark で読むのは IMS の側なので、そこを残しました。NAS のメッセージの名前を使うので、無線も NAS のデコーダも無しに attach を読めます。

> 手順書 [「スタブが省くこと」](../../../docs/guide/ja/volte.md#スタブが省くこと)

---

## attach のほかの見どころ

- キャプチャでは、`http && ip.addr == 172.28.0.80` で EPC スタブとのやり取りが見つかります。メッセージは HTTP のボディの JSON です。
- PCO で P-CSCF を伝えるのは TS 24.229 L.2.2.1 の方法 II で、IR.92 4.5 が求める方法です。一覧の最初のアドレスが優先です。
- ポートは標準の 5060 です。Wireshark が Decode As なしで SIP をデコードできるようにするためです。
- UE は、PDN のアドレスが P-CSCF に届くアドレスと同じかを確かめ、違えば止まります。
- UE はセルを P-Access-Network-Info に書きます。`3GPP-E-UTRAN-FDD;utran-cell-id-3gpp=0010100010000101` には、MCC 001、MNC 01、16 進 4 桁の TAC、7 桁の ECI が並んでいます。

---

## UE とアクセス網の境界をコードで見る

[internal/ue/access.go](../../../internal/ue/access.go)

```go
type AccessNetwork interface {
	// Attach connects the UE to the IMS APN and returns what the network
	// gave it (TS 24.229 L.2.2.1).
	Attach(ctx context.Context) (Attachment, error)
	// Events delivers what the network tells the UE after the attach. It
	// is closed once the UE has detached or the network has detached it.
	Events() <-chan AccessEvent
	// Detach disconnects the UE from the network.
	Detach(ctx context.Context) error
}
```

- 実装は 1 つで、EPC スタブへの HTTP のクライアントです（`access_epc.go`）。
- イベントは bearer の活性化、解放、網からの detach の 3 つです。
- UE はこの 3 つのメソッドを通してしかアクセス網を見ません。だから UE のほかの部分を変えずに、同じインタフェースの後ろに NAS の実装を置けます。
- P-CSCF の側の境界は `PolicyControl`（`internal/policy`）です。その後ろには、Rx の代わりに 5GC の N5 を置けます。5GC のスタブと N5 の部品（`internal/fivegc`、`internal/n5`）はありますが、どのノードも動かしません。5GC でも、SIP の信号は 5QI 5 の QoS フローを、音声は 5QI 1 を使います。EPS の QCI 5 と QCI 1 と同じ考え方です。

---

## IMS-AKA の鍵

| 持つもの | 持っている値 | 書いてある場所 |
| --- | --- | --- |
| volte10 の USIM | K、OPc、SQN_MS | `ue` の `-k`、`-opc`、`-sqn`（`compose.yaml`） |
| HSS | 同じ加入者の K、OPc、AMF、SQN_HE | `deploy/compose/hss.yaml` の加入者 10 の `aka:` |

- K と OPc は MILENAGE の試験データ 1 の値です（TS 35.208 4.3.1）。
- OPc は事業者の OP と K から作ります（TS 35.206 4.1）。SIPp のように OP を渡すときは `-op` を使います。
- 共有するのはこれだけです。ほかの値は、網と UE がそれぞれ、この鍵とランダムな challenge から計算します。SIP Digest で登録する加入者と違い、パスワードはどこにもありません。
- volte12 は試験データ 3（4.3.3）の K と OPc を持ちます。SIPp 3.7 は K と OP を文字列のバイトとして読むので、SIPp 用の加入者 11 の鍵は印字できる文字です。手順書の「SIPp」の節にあります。

> 手順書 [「鍵」](../../../docs/guide/ja/volte.md#鍵)

---

## IMS-AKA の前半と後半で見えること

- 保護されていない 5060 番に UE が送る REGISTER は、最初の 1 回だけです。200 OK のあと、UE はすべての要求を P-CSCF の保護ポート 5064 に送り、P-CSCF は UE の 5062 に送ります。
- P-CSCF は 401 から `ik` と `ck` を取り除くので、鍵は UE まで届きません。UE は自分の K と RAND から同じ鍵を計算します。
- AUTN の MAC が合えば、網が K を知っていることが分かります。網の側も認証されるわけで、SIP Digest には無かった向きです。UE は SQN が新しいことも確かめます。
- Security-Verify で、P-CSCF は、途中の誰かが強い方式の申し出を消していないかを確かめます。200 OK と #786 の AAR は、どちらが先に P-CSCF を出ることもあります。
- 再登録と登録の解除は、アソシエーションの上で、新しい challenge なしに行います（TS 24.229 5.1.1.4.2、5.1.1.6.2）。
- フィルタ。`sip.Security-Client || sip.Security-Server || sip.Security-Verify`、`sip.WWW-Authenticate contains "AKAv2-SHA-256" || sip.WWW-Authenticate contains "AKAv1-MD5"`（`contains "ck="` にすると、S-CSCF からの 401 だけが残ります）、保護ポートは `udp.port == 5064 || tcp.port == 5064` です。

---

## 認証ベクトルをコードで見る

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

- f1 から f5 は MILENAGE の関数です（TS 35.206）。AUTN は SQN ⊕ AK（6 オクテット）、AMF（2 オクテット）、MAC-A（8 オクテット）です。
- 401 の nonce を base64 で戻すと、MAA の SIP-Authenticate と同じ 32 オクテットになります。最初の 16 オクテットが RAND、残りが AUTN で、AUTN の 7 と 8 オクテット目が AMF の 0000 です。
- キャプチャの RAND はランダムなので、出力は TS 35.208 の値になりません。試験データは計算そのものを確かめるものです。試験 `TestAuthenticationVectorFromTestSet1` が 4.3.1 の組を、`TestConformanceTestSets` が 4.3 の 20 組をすべて確かめます。

> 手順書 [「認証ベクトルを手で確かめる」](../../../docs/guide/ja/volte.md#認証ベクトルを手で確かめる)。TS 33.102 6.3.2。TS 35.208 4.3.1。

---

## ESP を使わない sec-agree

- 標準では、401 のあとのメッセージをすべて IPsec の ESP で保護します（TS 33.203 7.1）。
- このプロジェクトは既定では、アソシエーションを取り決めて保存し、保護ポートも使いますが、ESP はかけません。キャプチャを読めるようにするためです。保護しない IMS-AKA は標準に無い、独自の簡略化です。IPsec を使わない形は、TLS の上の AKAv2-SHA-256 だけです（TS 24.229 4.2B.1）。
- `deploy/esp` の構成では ESP をかけ、完全性を保護します。暗号化は null なので中身は読めます（[「ESP をかけた sec-agree」](../../../docs/guide/ja/volte.md#esp-をかけた-sec-agree)）。`deploy/esp/encryption.yaml` を重ねると AES-CBC で暗号化し、P-CSCF が書き出す鍵で読みます（[「秘匿までかけた ESP」](../../../docs/guide/ja/volte.md#秘匿までかけた-esp)）。

| 既定の構成で本物の網と違う点 | 理由 |
| --- | --- |
| 保護クライアントポート（`port-c`）を使わない（ESP をかける構成では使う） | どちらも保護サーバーポートから送る |
| TCP の要求は Via の sent-by で UE を見分ける | INVITE と、1300 バイトを超える REGISTER は TCP になる（RFC 3261 18.1.1） |

- 既定の構成では、鍵を読み込まなくても SIP を Wireshark で読め、コンテナに NET_ADMIN も要りません。アソシエーションは IK と CK と一緒に P-CSCF の SA の表に入ります。
- 電話機は AKAv2-SHA-256 で認証応答を返します。この版のパスワードは RES と IK と CK を結び付けた値です（RFC 4169 2.1）。S-CSCF を確かめる独立した相手の SIPp は、最初の REGISTER で AKAv1-MD5 を指定するので、challenge もその 1 つになります。SIPp は RES と Digest を別の人が書いたコードで計算します。

> 手順書 [「ESP を使わない sec-agree」](../../../docs/guide/ja/volte.md#esp-を使わない-sec-agree)

---

## 通話のメディアの AAR を読む

- 通話の AAR は、キャプチャでは `diameter.Codec-Data` で見つかります。Media-Component-Description の番号 1 が最初の m= の行です。
- Flow-Description の 1 つは `permit in 17 from 172.28.0.121 to 172.28.0.50 40004` です。メディアの相手は、もう一方の UE ではなく中継ノードです。
- AF-Application-Identifier を送るのは着信側の P-CSCF だけです。発信側は Feature-Caps から取るはずですが、それを書くノードがありません。簡略化の一覧に入っています。
- Service-Info-Status は FINAL_SERVICE_INFORMATION です。情報が offer だけでなく answer に基づいているからです。
- 保留すると、発信側の Flow-Status は `ENABLED-UPLINK`（0）、着信側は `ENABLED-DOWNLINK`（1）になります。

---

## 音声を運ぶ dedicated bearer

PCRF が音声を許可すると、スタブがイベントストリームで送ります。

```text
event: ACTIVATE DEDICATED EPS BEARER CONTEXT REQUEST
data: {"eps_bearer_identity":6,"linked_eps_bearer_identity":5,
       "eps_qos":{"qci":1,"maximum_bit_rate_for_uplink":80, ... },
       "tft":{"tft_operation_code":"create new TFT","packet_filters":[ ... ]}}
```

- QCI 1 は、帯域を保証する会話音声の種類です。速度は kbit/s で、P-CSCF が求めた帯域から決まります。
- TFT のフィルタは 4 つです。UE と中継ノードの間の RTP と RTCP の上りと下りです。
- UE は `activate-dedicated-eps-bearer-context-accept` で応答し、通話の資源とみなします。通話が終わると DEACTIVATE EPS BEARER CONTEXT REQUEST が来ます。
- default bearer は 5、音声の bearer は 6 です。どちらも同じ PDN 接続に属するので、`linked_eps_bearer_identity` は 5 です。中継ノードが無ければ、フィルタの相手のアドレスはもう一方の UE になります。
- フィルタは `frame contains "EPS BEARER CONTEXT"` です。イベントは 1 つの HTTP の応答の中で少しずつ届きます。

> 手順書 [「bearer」](../../../docs/guide/ja/volte.md#bearer)。TS 24.229 L.2.2.5.1。TS 29.213 6.3。IR.92 4.4.2、2.4.3.1。

---

## プリコンディションの行を読む

| 段階 | 送った側 | `curr` local | `curr` remote | `des` の強さ（local、remote） | `conf` |
| --- | --- | --- | --- | --- | --- |
| INVITE | volte10 | none | none | mandatory、optional | |
| 183 | volte12 | none | none | mandatory、mandatory | remote |
| UPDATE | volte10 | sendrecv | none | mandatory、mandatory | |
| 200 (UPDATE) | volte12 | sendrecv | sendrecv | mandatory、mandatory | |

- 値は SDP を送った側から見たものです。発信側は segmented status type です（TS 24.229 6.1.2）。
- 着信側は 183 で発信側の区間を mandatory に上げ、`conf:qos remote sendrecv` で知らせを求めます（RFC 3312 7）。183 の local と remote は volte12 から見たもので、volte12 の remote は volte10 の区間です。
- UE は dedicated bearer を受け取ると、資源を確保したとみなします（TS 24.229 L.2.2.5.1B、IR.92 2.4.3.1）。UPDATE がそれを伝えます。ue2 のように EPC スタブを使わない UE は、最初から確保済みです。向きはどの行も sendrecv です。

> 手順書 [「プリコンディション」](../../../docs/guide/ja/volte.md#プリコンディション) の表。RFC 3312 6。

---

## 呼び出しの条件をコードで見る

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

- 表の行は、区間（local と remote）と向き（send と recv）の組です。
- 着信側の UE は、この関数が true になるまで呼び出しを始めません。関数のすぐ上のコメントが RFC 3312 6 を指しています。
- 同じファイルの `NeedsOffer` は、UE 自身の資源が変わったときに新しい offer（UPDATE）が要るかを決めます。発信側の UPDATE はここから出ます。表を使うのは `internal/ue/session.go` です。

> 手順書 [「コードの場所」](../../../docs/guide/ja/volte.md#コードの場所)。RFC 3312 5、6。

---

## コーデックの offer と answer

```text
m=audio 53946 RTP/AVP 96 97 98 99 0 100 101
b=AS:80
b=RS:0
b=RR:4000
a=rtpmap:96 AMR-WB/16000/1
a=fmtp:96 mode-change-capability=2; max-red=0
a=rtpmap:97 AMR-WB/16000/1
a=fmtp:97 mode-change-capability=2; max-red=0; octet-align=1
```

- 96 と 98 は bandwidth-efficient、97 と 99 は octet-aligned です。発信側は前者を優先します（IR.92 3.2.5）。mode-set は付けません（IR.92 2.4.3.2）。
- PCMU を最後に残します。PCMU しか知らないソフトフォンとも話せるようにするためです。b=AS:80 は PCMU に合わせた値で、上りの帯域もこの値になります。
- volte12 は `m=audio 60734 RTP/AVP 96 100` と `b=AS:41` の answer を返します。PCMU しか知らない ue2 は `RTP/AVP 0 101` を返し、VoLTE の UE は PCMU で話します。ue2 は attach していないので、通話の AAR は volte10 の側にだけあります。
- b=RS:0 と b=RR:4000 は、送信者と受信者の RTCP の帯域で、単位は bit/s です（RFC 3556 2）。UE はこれから報告の間隔を計算します（RFC 3550 6.3.1）。5 秒より短くはなりません。

> 手順書 [「offer と answer」](../../../docs/guide/ja/volte.md#offer-と-answer)。offer の全体は手順書にあります。AMR が 98 と 99、PCMU が 0、telephone-event が 100 と 101 で、telephone-event は音声のコーデックごとのクロックレートです（TS 26.114 Annex G）。ptime は 20、maxptime は 240 です。RFC 4867。

---

## AMR のフレーム、RTCP、DTMF

```text
Adaptive Multi-Rate
    [Payload decoded as: RFC 3267 bandwidth-efficient mode (1)]
    1111 .... = CMR: No mode request (15)
    .... 0... = F bit: Last frame in this payload
    .... .100  0... .... = FT bits: AMR-WB 23.85 kbit/s (8) / Frame OK
    .1.. .... = Q bit: Ok
```

- 1 つのパケットに 20 ms のフレームが 1 つです。CMR、目次（F、FT、Q）、音声のビットの順です（RFC 4867 4.3）。
- UE は AMR を符号化も復号もしません。RFC 4867 5 の格納形式のフレームを送ります。送ったものと受けたものは、ビット単位で比べられます。Wireshark は、見た SDP に従って AMR-WB のフレームをデコードします。
- DTMF の 1 桁はパケットの連なりで、最後の 3 つに終わりのビットが立ちます。
- RTCP は RTP の 1 つ上のポートです（RFC 3550 11、IR.92 3.2.4）。DTMF は telephone-event です（RFC 4733）。フィルタは `amr`、`rtcp`、`rtpevent` です。

> 手順書 [「フレーム」](../../../docs/guide/ja/volte.md#フレーム) と [「RTCP と DTMF」](../../../docs/guide/ja/volte.md#rtcp-と-dtmf)

---

## セッションタイマー、Reason、早期メディア、保留

| 項目 | キャプチャで見るもの |
| --- | --- |
| セッションタイマー | INVITE の `Session-Expires: 1800`。200 の `refresher=uac`。発信側が 900 秒ごとに UPDATE。 |
| UE の Reason | BYE の `RELEASE_CAUSE;cause=1;text="User ends call"`。 |
| 早期メディア | INVITE の `P-Early-Media: supported`。許可するノードは無い。 |
| 保留と再開 | `a=sendonly` の re-INVITE と `a=recvonly` の 200。両方の Rx が更新される。 |

フィルタは `sip.Session-Expires` と `sip.Reason` です。

- メディアの bearer を失って終わった通話では、UE の Reason の cause は 3 です。P-CSCF の BYE は `Reason: SIP;cause=503` です。早期メディアを許可するノードが無いので、発信側は 180 のあと自分で呼び出し音を鳴らします。
- 保留の re-INVITE は、そのまま MMTel AS を通ります。保留と DTMF のある通話は、e2e のスクリプトがラボから動かすものです。

> 手順書 [「セッションタイマー、Reason、早期メディア」](../../../docs/guide/ja/volte.md#セッションタイマーreason早期メディア) と [「保留、再開、DTMF」](../../../docs/guide/ja/volte.md#保留再開dtmf)。IR.92 2.2.8、2.2.4、2.2.7。RFC 4028 9。TS 24.229 7.2A.18.11。RFC 5009。TS 24.610 4.5.2.1。

---

## bearer が落ちたときの見え方

- 音声の bearer がメディアをすべて運んでいたので、PCRF は RAR ではなく ASR で Rx のセッションを終えます。volte10 は自分では BYE を送りません。
- P-CSCF は `Store` に置いたダイアログの情報から BYE を作ります。相手の側への BYE は、サービスを受ける利用者の名前で送ります。
- サービスを受ける UE への BYE は、このプロジェクトが足したものです。音声の bearer だけを失った UE は信号の経路を持ったままなので、BYE が無いと、網が終えた通話に残り続けます（`internal/pcscf/release.go` のコメント）。
- 普通の BYE で終わる通話では、両側の P-CSCF が STR で Rx のセッションを終えます。Termination-Cause は DIAMETER_LOGOUT です（TS 29.214 4.4.4）。
- フィルタは `diameter.Abort-Cause` です。Rx の全体は `diameter.cmd.code in {265, 258, 274, 275}` で、AAR と AAA、RAR と RAA、ASR と ASA、STR と STA です。この実行では RAR と RAA は出ません。

---

## IR.92 が求めること

| IR.92 | 内容 | このプロジェクト |
| --- | --- | --- |
| 4.4.1、4.4.2、4.5 | 信号は QCI 5、音声は QCI 1。P-CSCF は PCO で | EPC スタブ |
| 2.4.1 | プリコンディション。状態の更新は UPDATE | 対応 |
| 2.4.2.1、2.4.2.3 | bearer を失ったら網がセッションを終える | P-CSCF の BYE |
| 3.2.1、3.2.5、2.4.3.2 | AMR と AMR-WB。2 つのペイロード形式 | 符号化済みのフレーム |
| 3.2.4、2.2.4、2.2.8 | RTCP、Reason、セッションタイマー | 対応 |

- 作っていないもの。登録の Contact の mmtel の ICSI、+sip.instance、audio のタグ。CMR に従うこと。既定の構成の IPsec の ESP。IPv6。理由は次のスライドにあります。

---

## 作っていないもの

- REGISTER の Contact には ICSI も +sip.instance も audio のタグもありません。INVITE とその応答の Contact には ICSI と audio があります。
- CMR に従うには、符号化できる UE が要ります。この UE は、前もって符号化したフレームを送ります。
- 既定の構成では、キャプチャを読めるようにするために ESP をかけません。`deploy/esp` の構成では、暗号化を null にした ESP をかけます。`deploy/esp/encryption.yaml` を重ねると、AES-CBC で暗号化もします。
- どのノードも IPv4 で、1 つの Docker のネットワークにいます。
- 国の標準（日本では TTC）は網どうしの接続を扱うので、1 つの網の中の通話の形は変えません。セッションタイマーの長さのような違いは、接続する相手の網ごとのプロファイルに置きます。[網間接続の手順書](../../../docs/guide/ja/interconnect.md) で扱います。

> 手順書 [「VoLTE の端末とソフトフォンの違い」](../../../docs/guide/ja/volte.md#volte-の端末とソフトフォンの違い) と [「このプロジェクトで簡略化していること」](../../../docs/guide/ja/volte.md#このプロジェクトで簡略化していること)

---

## 簡略化していること

| 場所 | 主なもの |
| --- | --- |
| EPC スタブ | NAS の符号化、S1-AP、無線、GTP-U、Gx、attach の認証が無い。bearer は記録だけ。 |
| PCRF | 許可するのは音声だけで、QCI 1。DRA を使わない。 |
| P-CSCF、UE、S-CSCF | 既定では ESP をかけない（`deploy/esp` の構成ではかける）。 |
| P-CSCF | bearer を失うとすぐに解放する（通話ごとに音声の流れは 1 つだから）。BYE なしで終わったダイアログは `Store` に残る（UE ごとのダイアログの索引を持たず、複数の P-CSCF が同じ利用者を受け持てるようにするため）。 |
| UE と AMR | CMR と mode-set に従わない。PDN 接続を失うと止まる。 |

- どの項目にも、コードに `SIMPLIFIED:` で始まるコメントがあります。

> 手順書 [「このプロジェクトで簡略化していること」](../../../docs/guide/ja/volte.md#このプロジェクトで簡略化していること)。項目ごとの仕様の条項と理由は手順書の表にあります。

---

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `sip.Security-Client \|\| sip.Security-Server \|\| sip.Security-Verify` | sec-agree |
| `diameter.3GPP-SIP-Authentication-Scheme == "Digest-AKAv1-MD5"` | IMS-AKA の MAR、MAA |
| `diameter.cmd.code in {265, 258, 274, 275}` | Rx。AAR と AAA、RAR と RAA、ASR と ASA、STR と STA |
| `diameter.Flow-Usage == 2`、`diameter.Codec-Data` | 信号の経路と通話の AAR |
| `http && ip.addr == 172.28.0.80` | EPC スタブの API |
| `sip.Require contains "precondition"` | プリコンディションの 183 |
| `amr`、`rtcp`、`rtpevent` | AMR、RTCP、DTMF |

- 手順書は、これらのフィルタを tshark 4.2 で e2e のスクリプトのキャプチャに当てて確かめています。

> 手順書 [「Wireshark の表示フィルタ」](../../../docs/guide/ja/volte.md#wireshark-の表示フィルタ)。表の全体は手順書にあります。

---

## コードの場所

```ims-scene
id: code
nodes: [volte10, epc, volte12, pcscf, scscf, hss]
lead: このデッキの判断は、ノードごとに別の関数にあります。
steps:
  - id: epc
    title: アクセス網のスタブと PCRF
    focus: [epc]
    text: "`internal/epc` の `http.go`、`api.go`、`network.go`、`pcrf.go`。AAA を返してから bearer を作るのは `aaRequest`"
  - id: access
    title: 端末から見たアクセス網
    focus: [volte10, volte12]
    text: "`internal/ue/access.go`、`access_epc.go`。attach は `EPCAccess.Attach`"
  - id: vector
    title: MILENAGE と認証ベクトル
    focus: [hss]
    checkpoint: true
    text: "`internal/milenage`、`internal/aka`。ベクトルは `NewAuthenticationVector`、USIM の確認は `USIM.Authenticate`"
  - id: aka
    title: IMS-AKA のチャレンジと sec-agree
    focus: [scscf, pcscf, volte10]
    text: "`internal/scscf/aka.go`、`internal/pcscf/secagree.go`、`internal/ue/aka.go`。鍵を外すのは P-CSCF の `challenged`"
  - id: policy
    title: ポリシー制御と Rx
    focus: [pcscf, epc]
    checkpoint: true
    text: "`internal/policy`、`internal/rx`、`internal/pcscf/policy.go`。通話の AAR は `setup.authorize`"
  - id: release
    title: 網による解放
    focus: [pcscf]
    text: "`internal/pcscf/release.go`、`dialog.go`。2 つの BYE は `sendBYEs`"
  - id: media
    title: プリコンディション、AMR、RTCP
    focus: [volte10, volte12]
    text: "`internal/precondition`、`internal/amr`、`internal/rtcp`。鳴らしてよいかは `Table.Met`"
```

| 仕組み | 場所 | 判断する関数 |
| --- | --- | --- |
| EPC スタブと PCRF | `internal/epc` の `http.go`、`api.go`、`network.go`、`pcrf.go` | `EPC.aaRequest` |
| UE のアクセス網 | `internal/ue/access.go`、`access_epc.go` | `EPCAccess.Attach` |
| MILENAGE と認証ベクトル | `internal/milenage`、`internal/aka` | `NewAuthenticationVector`、`USIM.Authenticate` |
| IMS-AKA の challenge と sec-agree | `internal/scscf/aka.go`、`internal/pcscf/secagree.go`、`internal/ue/aka.go` | `SCSCF.challengeAKA`、`PCSCF.challenged` |
| ポリシー制御と Rx | `internal/policy`、`internal/rx`、`internal/pcscf/policy.go` | `setup.authorize` |
| 網による解放 | `internal/pcscf/release.go`、`dialog.go` | `PCSCF.PolicyEvent`、`PCSCF.sendBYEs` |
| プリコンディション、AMR、RTCP | `internal/precondition`、`internal/amr`、`internal/rtcp` | `Table.Met` |

- `internal/ue/volte_epc_test.go` と `volte_aka_test.go` は、VoLTE の通話を IMS 全体を通して 1 つのプロセスで動かします。
- `internal/policy` の `PolicyControl` の 3 つのメソッドは、それぞれ Rx のメッセージに対応します。`SubscribeSignallingPath` が信号の経路の AAR、`AuthorizeMedia` が通話のメディアの AAR、`Release` が STR です。

> 手順書 [「コードの場所」](../../../docs/guide/ja/volte.md#コードの場所)

---

## 自分で動かす場合

このデッキを読むのに、構成を動かす必要はありません。同じ信号を自分のキャプチャで見たいときは、手順書に手順があります。手順書とこのデッキのフレームの番号は、VoLTE の通話の e2e のスクリプトを 1 回動かしたときのものです。

- [「動かしてみる」](../../../docs/guide/ja/volte.md#動かしてみる)。スクリプトが、SIPp の登録、VoLTE の通話と ue2 への通話、ラボからの DTMF と保留、網による bearer の解放を行い、キャプチャのメッセージを 1 つずつ確かめます。
- [「キャプチャを開く」](../../../docs/guide/ja/volte.md#キャプチャを開く)。このデッキの全体を残す表示フィルタと、Wireshark で AMR-WB のフレームを読む設定があります。
- [「ラボで」](../../../docs/guide/ja/volte.md#ラボで) と [「コマンドラインで」](../../../docs/guide/ja/volte.md#コマンドラインで)。volte10 と volte12 を起動して発信し、`curl` で音声の bearer を解放する方法と、VoLTE の UE のフラグの表です。
- [「後片付け」](../../../docs/guide/ja/volte.md#後片付け)。手順書の一覧は [docs/guide/](../../../docs/guide/) にあります。
