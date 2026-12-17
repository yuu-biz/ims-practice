---
title: 音声通話の流れ
footer: ims-practice 5. 通話
lang: ja
format: visual
---

```ims-model
nodes:
  - {id: ue1, label: UE 1, role: 発信者, at: [0, 0]}
  - id: agw
    label: IMS-AGW
    role: メディア中継ノード
    at: [0, 1]
    parts:
      - {id: a1, label: アクセス側 1, at: [0, 0]}
      - {id: c1, label: コア側 1, at: [1, 0]}
      - {id: a2, label: アクセス側 2, at: [0, 1]}
      - {id: c2, label: コア側 2, at: [1, 1]}
  - {id: ue2, label: UE 2, role: 着信者, at: [0, 2]}
  - id: pcscf
    label: P-CSCF
    role: 両方の UE を担当
    at: [1, 1]
    parts:
      - {id: route, label: 向きを見分ける, at: [0, 0]}
      - {id: sdp, label: ヘッダと SDP, at: [1, 0]}
  - {id: icscf, label: I-CSCF, role: ホーム網の入口, at: [2, 0]}
  - {id: hss, label: HSS, role: 加入者のデータ, at: [4, 0]}
  - id: scscf
    label: S-CSCF
    role: 発信側と着信側を兼ねる
    at: [3, 1]
    parts:
      - {id: enum, label: ENUM で番号を変える, at: [0, 0]}
      - {id: route, label: 次の送り先を決める, at: [1, 0]}
  - {id: mmtel, label: MMTel AS, role: 付加サービス, at: [4, 1]}
  - {id: dns, label: DNS, role: ENUM のレコード, at: [3, 2]}
events:
  # 登録から引き継ぐもの
  - id: reg-sr
    do: Service-Route を持つ
    at: ue1
    fields:
      - 登録で決まったもの: Service-Route
      - 通話で使う場面: UE の要求を、自分の S-CSCF へ届ける。
  - id: reg-ip
    do: UE の IP の対応付けを持つ
    at: pcscf
    fields:
      - 登録で決まったもの: IP の対応付け
      - 通話で使う場面: 要求が、登録した UE から来たことを確かめる。
  - id: reg-path
    do: UE の Path を持つ
    at: scscf
    fields:
      - 登録で決まったもの: Path
      - 通話で使う場面: UE への要求を、その UE の P-CSCF へ届ける。
  # 発信側（手順 1 から 3）
  - id: inv-ue1-p
    msg: INVITE
    note: (1)
    from: ue1
    to: pcscf.route
    proto: SIP
    fields:
      - Request-URI: "`tel:+1-202-555-0102` 番号だけで、居場所は知らない"
      - Route: "P-CSCF と、登録で受け取った Service-Route（`sip:orig@scscf...`）"
      - Supported: "`100rel`、`timer`、`199`、`precondition`"
      - SDP のオファー: UE 1 のアドレスとポート。PCMU と telephone-event
  - id: p-sdp-ue1
    val: 172.28.0.100
    note: SDP の c=（UE 1）
    at: pcscf.sdp
    slot: c
  - id: p-orig
    val: 発信側
    note: 一番上の Route を読む
    at: pcscf.route
    fields:
      - 一番上の Route: "Path のユーザー部 `term` が無い"
      - 残りの Route: Service-Route と一致するかを確かめる
  - id: ctx1-post
    msg: POST /contexts
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 1)
    fields:
      - ターミネーション: アクセス側（UE 1 へ）とコア側（網へ）。送り先はまだ無い
  - id: ctx1-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 1)
    fields:
      - 返るもの: コンテキストの ID と、2 つのターミネーションのアドレス
  - id: set1-put
    msg: PUT .../terminations/access
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 1)
    fields:
      - 送り先: UE 1 の SDP のアドレス
  - id: set1-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 1)
  - id: p-sdp-core
    val: 172.28.0.50
    note: SDP の c=（コア側 1）
    at: pcscf.sdp
    slot: c
    fields:
      - P-Asserted-Identity: UE 1 の既定のパブリックユーザ識別子
      - Record-Route: P-CSCF。あとの要求がここを通る
      - "SDP の c= と m=": コンテキスト 1 のコア側のターミネーション
  - id: inv-p-s
    msg: INVITE
    note: (2)
    from: pcscf.sdp
    to: scscf
    proto: SIP
    fields:
      - Route: "Service-Route の `sip:orig@scscf...`"
      - P-Asserted-Identity: UE 1 の既定のパブリックユーザ識別子
      - "SDP の c= と m=": 中継ノードの 172.28.0.50
  - id: s-orig
    do: 発信者を担当すると判断する
    at: scscf
    fields:
      - 一番上の Route: "`orig` がある"
      - 担当する利用者: P-Asserted-Identity の利用者。登録済みかを確かめる
  - id: s-assert
    do: 識別子とサービスを書く
    at: scscf
    fields:
      - P-Asserted-Identity: 2 つ目として、UE 1 の tel URI が加わる
      - P-Asserted-Service: MMTel の ICSI。P-Preferred-Service は消える
  - id: inv-s-as1
    msg: INVITE
    from: scscf
    to: mmtel
    proto: SIP
    note: (3、発信側)
    fields:
      - Route: "先頭に AS、次に `odi` 付きの S-CSCF"
      - P-Served-User: "`sescase=orig`"
  - id: udr1
    msg: UDR
    from: mmtel
    to: hss
    proto: Sh
    note: (UE 1)
    fields:
      - Data-Reference: RepositoryData (0)
      - Service-Indication: MMTEL-Services
  - id: uda1
    msg: UDA
    from: hss
    to: mmtel
    proto: Sh
    note: (UE 1)
    fields:
      - Result-Code: DIAMETER_SUCCESS (2001)
      - 中身: UE 1 の MMTelServices。既定の設定では何も変えない
  - id: inv-as-s1
    msg: INVITE
    from: mmtel
    to: scscf
    proto: SIP
    note: (3、発信側)
    fields:
      - Call-ID: AS が新しく作ったもの
      - Route: "`odi` 付きの S-CSCF"
  - id: enum-q
    msg: NAPTR
    from: scscf
    to: dns
    proto: DNS
    note: (ENUM)
    fields:
      - 問い合わせる名前: "`2.0.1.0.5.5.5.2.0.2.1.e164.arpa` 番号を逆順にしたもの"
  - id: enum-a
    msg: NAPTR
    from: dns
    to: scscf
    proto: DNS
    note: (ENUM の応答)
    fields:
      - サービス: "`E2U+sip`"
      - 正規表現: "`sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org` を作る"
  - id: s-uri
    do: Request-URI を SIP URI にする
    at: scscf
    fields:
      - 前: "`tel:+1-202-555-0102`"
      - 後: "`sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org`"
  # 網の入口（手順 4 と 5）
  - id: loc-q
    msg: NAPTR, SRV
    from: scscf
    to: dns
    proto: DNS
    note: (I-CSCF を探す)
    fields:
      - 問い合わせるドメイン: "`ims.mnc001.mcc001.3gppnetwork.org`"
  - id: loc-a
    msg: NAPTR, SRV
    from: dns
    to: scscf
    proto: DNS
    note: (応答)
    fields:
      - 見つかるもの: 登録のときと同じく、ホーム網の入口の I-CSCF
  - id: inv-s-i
    msg: INVITE
    note: (4)
    from: scscf
    to: icscf
    proto: SIP
    fields:
      - Request-URI: "`sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org`"
      - Via: "`SIP/2.0/TCP` INVITE が 1300 バイトを超えた"
  - id: lir
    msg: LIR
    note: (5)
    from: icscf
    to: hss
    proto: Cx
    fields:
      - Public-Identity: "`sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org`"
  - id: lia
    msg: LIA
    note: (5)
    from: hss
    to: icscf
    proto: Cx
    fields:
      - Result-Code: DIAMETER_SUCCESS (2001)
      - Server-Name: UE 2 が登録している S-CSCF
  - id: inv-i-s
    msg: INVITE
    note: (5)
    from: icscf
    to: scscf
    proto: SIP
    fields:
      - Route: 先頭に、LIA の Server-Name の S-CSCF
      - Record-Route: I-CSCF は付けない
  # 着信側（手順 6 と 7）
  - id: s-term
    do: 着信者を担当すると判断する
    at: scscf
    fields:
      - 一番上の Route: "`orig` が無い"
      - 見つけるもの: UE 2 の登録
      - P-Asserted-Service: そのまま残す
  - id: inv-s-as2
    msg: INVITE
    from: scscf
    to: mmtel
    proto: SIP
    note: (6、着信側)
    fields:
      - P-Served-User: "`sescase=term`"
  - id: udr2
    msg: UDR
    from: mmtel
    to: hss
    proto: Sh
    note: (UE 2)
    fields:
      - Data-Reference: RepositoryData (0)
      - Service-Indication: MMTEL-Services
  - id: uda2
    msg: UDA
    from: hss
    to: mmtel
    proto: Sh
    note: (UE 2)
    fields:
      - Result-Code: DIAMETER_SUCCESS (2001)
      - 中身: UE 2 の MMTelServices
  - id: inv-as-s2
    msg: INVITE
    from: mmtel
    to: scscf
    proto: SIP
    note: (6、着信側)
    fields:
      - Call-ID: AS が新しく作ったもの
  - id: s-path
    do: UE 2 への経路を決める
    at: scscf
    fields:
      - Record-Route: S-CSCF
      - P-Called-Party-ID: 発信された宛先
      - Request-URI: UE 2 が登録した Contact
      - Route: UE 2 の REGISTER にあった Path
  - id: inv-s-p
    msg: INVITE
    note: (6)
    from: scscf
    to: pcscf
    proto: SIP
    fields:
      - Request-URI: UE 2 が登録した Contact
      - Route: "UE 2 の Path（`sip:term@pcscf...`）"
  - id: p-term
    do: 着信側だと判断する
    at: pcscf
    fields:
      - 一番上の Route: "自分の Path の URI。ユーザー部が `term`"
  - id: ctx2-post
    msg: POST /contexts
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 2)
    fields:
      - ターミネーション: アクセス側（UE 2 へ）とコア側（網へ）。送り先はまだ無い
  - id: ctx2-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 2)
    fields:
      - 返るもの: コンテキストの ID と、2 つのターミネーションのアドレス
  - id: set2-put
    msg: PUT .../terminations/core
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 2)
    fields:
      - 送り先: オファーのアドレス。コンテキスト 1 のコア側
  - id: set2-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 2)
  - id: inv-p-ue2
    msg: INVITE
    note: (7)
    from: pcscf
    to: ue2
    proto: SIP
    fields:
      - 送り先: UE 2 の REGISTER が来たアドレス。Contact ではない
      - "SDP の c= と m=": コンテキスト 2 のアクセス側のターミネーション
  # 183（手順 8）
  - id: r183-ue2-p
    msg: "183"
    from: ue2
    to: pcscf
    proto: SIP
    note: (ダイアログ 3)
    fields:
      - SDP のアンサー: PCMU と、UE 2 のアドレスとポート
      - Require: "`100rel` と `precondition`"
      - RSeq: 信頼性のある暫定応答の番号
      - プリコンディション: "両端ともリソースがある。`a=conf` は無い"
      - To のタグ、Contact、Record-Route: early dialog ができる
  - id: mod2-put
    msg: PUT .../terminations/access
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 2)
    fields:
      - 送り先: UE 2 のアンサーのアドレス
  - id: mod2-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 2)
  - id: r183-p-s3
    msg: "183"
    from: pcscf
    to: scscf
    proto: SIP
    note: (ダイアログ 3)
    fields:
      - "SDP の c= と m=": コンテキスト 2 のコア側のターミネーション
  - id: r183-s-as3
    msg: "183"
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 3)
  - id: r183-as-s2
    msg: "183"
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 2)
  - id: r183-s-i
    msg: "183"
    from: scscf
    to: icscf
    proto: SIP
    note: (ダイアログ 2)
  - id: r183-i-s
    msg: "183"
    from: icscf
    to: scscf
    proto: SIP
    note: (ダイアログ 2)
  - id: r183-s-as2
    msg: "183"
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 2)
  - id: r183-as-s1
    msg: "183"
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 1)
  - id: r183-s-p1
    msg: "183"
    from: scscf
    to: pcscf
    proto: SIP
    note: (ダイアログ 1)
  - id: mod1-put
    msg: PUT .../terminations/core
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 1)
    fields:
      - 送り先: アンサーのアドレス。コンテキスト 2 のコア側
  - id: mod1-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 1)
  - id: r183-p-ue1
    msg: "183"
    from: pcscf
    to: ue1
    proto: SIP
    note: (ダイアログ 1)
    fields:
      - "SDP の c= と m=": コンテキスト 1 のアクセス側のターミネーション
      - 書き換え: P-CSCF が 2 回書き換えている
  # PRACK（手順 9）
  - id: prack-ue1-p
    msg: PRACK
    from: ue1
    to: pcscf
    proto: SIP
    note: (ダイアログ 1)
    fields:
      - RAck: 183 の RSeq と、INVITE の CSeq
      - Route: Record-Route から作ったルートセット
  - id: prack-p-s1
    msg: PRACK
    from: pcscf
    to: scscf
    proto: SIP
    note: (ダイアログ 1)
  - id: prack-s-as1
    msg: PRACK
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 1)
  - id: pok-as-s1
    msg: 200 OK
    from: mmtel
    to: scscf
    proto: SIP
    note: (PRACK)
  - id: pok-s-p1
    msg: 200 OK
    from: scscf
    to: pcscf
    proto: SIP
    note: (PRACK)
  - id: pok-p-ue1
    msg: 200 OK
    from: pcscf
    to: ue1
    proto: SIP
    note: (PRACK)
  - id: prack-as-s2
    msg: PRACK
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 2)
  - id: prack-s-as2
    msg: PRACK
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 2)
  - id: pok-as-s2
    msg: 200 OK
    from: mmtel
    to: scscf
    proto: SIP
    note: (PRACK)
  - id: pok-s-as2
    msg: 200 OK
    from: scscf
    to: mmtel
    proto: SIP
    note: (PRACK)
  - id: prack-as-s3
    msg: PRACK
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 3)
  - id: prack-s-p3
    msg: PRACK
    from: scscf
    to: pcscf
    proto: SIP
    note: (ダイアログ 3)
  - id: prack-p-ue2
    msg: PRACK
    from: pcscf
    to: ue2
    proto: SIP
    note: (ダイアログ 3)
  - id: pok-ue2-p
    msg: 200 OK
    from: ue2
    to: pcscf
    proto: SIP
    note: (PRACK)
  - id: pok-p-s3
    msg: 200 OK
    from: pcscf
    to: scscf
    proto: SIP
    note: (PRACK)
  - id: pok-s-as3
    msg: 200 OK
    from: scscf
    to: mmtel
    proto: SIP
    note: (PRACK)
  # 180、200 OK、ACK（手順 10 と 11）
  - id: ue2-ring
    do: 利用者を呼び出す
    at: ue2
    fields:
      - 条件: 必須のプリコンディションがすべて満たされた
      - この構成: どちらの UE もリソースがあるので、183 の PRACK が届いたらすぐ
  - id: r180-ue2-p
    msg: "180"
    from: ue2
    to: pcscf
    proto: SIP
    fields:
      - Require: "`100rel` 信頼性のある暫定応答。これにも PRACK が返る"
  - id: ok-ue2-p
    msg: 200 OK
    from: ue2
    to: pcscf
    proto: SIP
    note: (INVITE)
    fields:
      - SDP: 無い。アンサーは信頼性のある 183 で届いている
      - 送り直し: ACK が届くまで、間隔を広げながら送り直す
  - id: ok-p-s3
    msg: 200 OK
    from: pcscf
    to: scscf
    proto: SIP
    note: (INVITE)
  - id: ok-s-as3
    msg: 200 OK
    from: scscf
    to: mmtel
    proto: SIP
    note: (INVITE)
  - id: ack-as-s3
    msg: ACK
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 3)
  - id: ack-s-p3
    msg: ACK
    from: scscf
    to: pcscf
    proto: SIP
    note: (ダイアログ 3)
  - id: ack-p-ue2
    msg: ACK
    from: pcscf
    to: ue2
    proto: SIP
    note: (ダイアログ 3)
  - id: ok-as-s2
    msg: 200 OK
    from: mmtel
    to: scscf
    proto: SIP
    note: (INVITE)
  - id: ok-s-i
    msg: 200 OK
    from: scscf
    to: icscf
    proto: SIP
    note: (INVITE)
  - id: ok-i-s
    msg: 200 OK
    from: icscf
    to: scscf
    proto: SIP
    note: (INVITE)
  - id: ok-s-as2
    msg: 200 OK
    from: scscf
    to: mmtel
    proto: SIP
    note: (INVITE)
  - id: ack-as-s2
    msg: ACK
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 2)
  - id: ack-s-as2
    msg: ACK
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 2)
  - id: ok-as-s1
    msg: 200 OK
    from: mmtel
    to: scscf
    proto: SIP
    note: (INVITE)
  - id: ok-s-p1
    msg: 200 OK
    from: scscf
    to: pcscf
    proto: SIP
    note: (INVITE)
  - id: ok-p-ue1
    msg: 200 OK
    from: pcscf
    to: ue1
    proto: SIP
    note: (INVITE)
    fields:
      - 意味: ダイアログが確定する
  - id: ack-ue1-p
    msg: ACK
    from: ue1
    to: pcscf
    proto: SIP
    note: (ダイアログ 1)
    fields:
      - 経路: ルートセットに沿って進む
      - トランザクション: INVITE のトランザクションの一部ではない
  - id: ack-p-s1
    msg: ACK
    from: pcscf
    to: scscf
    proto: SIP
    note: (ダイアログ 1)
  - id: ack-s-as1
    msg: ACK
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 1)
  # 音声（手順 12）
  - id: rtp-ue1-agw
    msg: RTP
    from: ue1
    to: agw
    proto: RTP
    fields:
      - 間隔と大きさ: 20 ms ごと。G.711 μ-law が 160 バイト
      - 宛先: コンテキスト 1 のアクセス側
      - ポート: 受信と同じポートから送る。対称 RTP
  - id: relay-a1-c1
    flow: RTP
    from: agw.a1
    to: agw.c1
  - id: relay-c1-c2
    flow: RTP
    from: agw.c1
    to: agw.c2
    fields:
      - 経路: "アクセス 1、コア 1、コア 2、アクセス 2"
      - コア側 1 の送り先: アンサーの SDP で知ったコア側 2 のアドレス
  - id: relay-c2-a2
    flow: RTP
    from: agw.c2
    to: agw.a2
  - id: agw-relay
    do: 2 つのコンテキストを通す
    at: agw
    fields:
      - 経路: "アクセス 1、コア 1、コア 2、アクセス 2"
      - コンテキスト 1: 発信側を通る P-CSCF が作った
      - コンテキスト 2: 着信側を通る P-CSCF が作った
  - id: rtp-agw-ue2
    msg: RTP
    from: agw
    to: ue2
    proto: RTP
    fields:
      - 送信元: コンテキスト 2 のアクセス側
  - id: rtp-ue2-agw
    msg: RTP
    from: ue2
    to: agw
    proto: RTP
  - id: dst-a1
    val: UE 1
    note: 送り先
    at: agw.a1
    slot: dst
  - id: dst-c1
    val: コア側 2
    note: 送り先（SDP）
    at: agw.c1
    slot: dst
  - id: dst-c2
    val: コア側 1
    note: 送り先（SDP）
    at: agw.c2
    slot: dst
    fields:
      - 網の側: 最新の SDP のアドレスへ送る。ラッチングしない
  - id: dst-a2
    val: UE 2
    note: 送り先（SDP）
    at: agw.a2
    slot: dst
    fields:
      - 決めたもの: P-CSCF の PUT。UE 2 の SDP のアドレス
  - id: latch-a2-first
    val: 最初の送信元
    note: UE 2 への送り先（ラッチング）
    at: agw.a2
    slot: dst
    fields:
      - UE 側: 最初に受け取ったパケットの送信元へ送る
      - 網の側: 最新の SDP のアドレスへ送る
  - id: rtp-agw-ue1
    msg: RTP
    from: agw
    to: ue1
    proto: RTP
  - id: rtcp-ue1-agw
    msg: RTCP
    from: ue1
    to: agw
    proto: RTCP
    fields:
      - ポート: RTP の 1 つ上のポート
      - 間隔: 5 秒に 1 回以上
      - 中身: 送信の報告（何も送っていない間は受信の報告）と、CNAME の入った SDES
  # 切断（手順 13）
  - id: bye-ue1-p
    msg: BYE
    from: ue1
    to: pcscf
    proto: SIP
    note: (ダイアログ 1)
    fields:
      - Reason: '`RELEASE_CAUSE;cause=1;text="User ends call"`'
      - 経路: ルートセットに沿って進む
  - id: bye-p-s1
    msg: BYE
    from: pcscf
    to: scscf
    proto: SIP
    note: (ダイアログ 1)
  - id: bye-s-as1
    msg: BYE
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 1)
  - id: bok-as-s1
    msg: 200 OK
    from: mmtel
    to: scscf
    proto: SIP
    note: (BYE)
  - id: bok-s-p1
    msg: 200 OK
    from: scscf
    to: pcscf
    proto: SIP
    note: (BYE)
  - id: bok-p-ue1
    msg: 200 OK
    from: pcscf
    to: ue1
    proto: SIP
    note: (BYE)
  - id: del1
    msg: "DELETE /contexts/{id}"
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 1)
  - id: del1-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 1)
  - id: bye-as-s2
    msg: BYE
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 2)
  - id: bye-s-as2
    msg: BYE
    from: scscf
    to: mmtel
    proto: SIP
    note: (ダイアログ 2)
  - id: bok-as-s2
    msg: 200 OK
    from: mmtel
    to: scscf
    proto: SIP
    note: (BYE)
  - id: bok-s-as2
    msg: 200 OK
    from: scscf
    to: mmtel
    proto: SIP
    note: (BYE)
  - id: bye-as-s3
    msg: BYE
    from: mmtel
    to: scscf
    proto: SIP
    note: (ダイアログ 3)
  - id: bye-s-p3
    msg: BYE
    from: scscf
    to: pcscf
    proto: SIP
    note: (ダイアログ 3)
  - id: bye-p-ue2
    msg: BYE
    from: pcscf
    to: ue2
    proto: SIP
    note: (ダイアログ 3)
  - id: bok-ue2-p
    msg: 200 OK
    from: ue2
    to: pcscf
    proto: SIP
    note: (BYE)
  - id: bok-p-s3
    msg: 200 OK
    from: pcscf
    to: scscf
    proto: SIP
    note: (BYE)
  - id: bok-s-as3
    msg: 200 OK
    from: scscf
    to: mmtel
    proto: SIP
    note: (BYE)
  - id: del2
    msg: "DELETE /contexts/{id}"
    from: pcscf
    to: agw
    proto: HTTP
    note: (コンテキスト 2)
  - id: del2-ok
    msg: 200 OK
    from: agw
    to: pcscf
    proto: HTTP
    note: (コンテキスト 2)
  # 失敗
  - id: r486-ue2-p
    msg: "486"
    from: ue2
    to: pcscf
    proto: SIP
    fields:
      - 送信元: UE 2。この応答を作ったノード
  - id: lir-u
    msg: LIR
    from: icscf
    to: hss
    proto: Cx
    note: (未登録)
    fields:
      - Public-Identity: "`sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org`"
  - id: lia-u
    msg: LIA
    from: hss
    to: icscf
    proto: Cx
    note: (未登録)
    fields:
      - Experimental-Result: DIAMETER_UNREGISTERED_SERVICE (2003)
      - Server-Capabilities: S-CSCF を選ぶための能力
  - id: inv-i-s-u
    msg: INVITE
    from: icscf
    to: scscf
    proto: SIP
    note: (未登録)
    fields:
      - 送り先: 初回の登録と同じように I-CSCF が選んだ S-CSCF
  - id: sar-u
    msg: SAR
    from: scscf
    to: hss
    proto: Cx
    note: (未登録)
    fields:
      - Server-Assignment-Type: UNREGISTERED_USER (3)
  - id: saa-u
    msg: SAA
    from: hss
    to: scscf
    proto: Cx
    note: (未登録)
    fields:
      - User-Data: "プロファイル。TERMINATING_UNREGISTERED で MMTel AS を呼ぶ iFC"
  - id: inv-s-as-u
    msg: INVITE
    from: scscf
    to: mmtel
    proto: SIP
    note: (未登録)
  - id: inv-as-s-u
    msg: INVITE
    from: mmtel
    to: scscf
    proto: SIP
    note: (未登録)
    fields:
      - 中身: 着信転送が無いので、そのまま送り返す
  - id: s-480
    do: 送る先の登録が無い
    at: scscf
    fields:
      - 結果: どのサービスも通話を受けなかったので 480
  - id: r480-s-as
    msg: "480"
    from: scscf
    to: mmtel
    proto: SIP
    fields:
      - 送信元: S-CSCF。AS はこれを自分のダイアログにコピーする
  - id: enum-q-x
    msg: NAPTR
    from: scscf
    to: dns
    proto: DNS
    note: (ENUM)
    fields:
      - 問い合わせる名前: "`8.9.1.0.5.5.5.2.0.2.1.e164.arpa`"
  - id: enum-a-x
    msg: NAPTR
    from: dns
    to: scscf.enum
    proto: DNS
    note: (ENUM の応答)
    fields:
      - 応答: レコードが無い
  - id: sc-number
    val: "+12025550198"
    note: Request-URI の tel URI
    at: scscf.enum
  - id: sc-norecord
    val: レコードなし
    note: ENUM の応答
    at: scscf.enum
  - id: sc-nouri
    flow: SIP URI なし
    from: scscf.enum
    to: scscf.route
    fields:
      - Request-URI: tel URI のまま
  - id: sc-nobgcf
    val: BGCF なし
    note: 電話網への出口
    at: scscf.route
    fields:
      - 結果: BGCF が無いので、S-CSCF が 404 で応答する
  - id: r404-s-as
    msg: "404"
    from: scscf.route
    to: mmtel
    proto: SIP
    fields:
      - 送信元: S-CSCF。AS の新しい INVITE への応答
  - id: rb-agreed
    do: Aへ中継中
    at: agw
    fields:
      - 合意済みのポート: "A"
      - 新しい提案: "—"
      - 中継先: "A"
  - id: rb-offer
    msg: "re-INVITE"
    from: ue1
    to: pcscf
    proto: SIP
    note: Bを提案
    fields:
      - 合意済みのポート: "A"
      - 新しい提案: "B"
      - 中継先: "A"
  - id: rb-modify-b
    msg: "PUT"
    from: pcscf
    to: agw
    proto: HTTP
    note: 送り先をBへ
  - id: rb-set-b
    msg: "200 OK"
    from: agw
    to: pcscf
    proto: HTTP
    note: 送り先はB
    fields:
      - 合意済みのポート: "A"
      - 新しい提案: "B"
      - 中継先: "B"
  - id: rb-rejected
    do: アンサーの前に488
    at: pcscf
    fields:
      - 合意済みのポート: "A"
      - 新しい提案: "Bを拒否"
      - 中継先: "B"
  - id: rb-modify-a
    msg: "PUT"
    from: pcscf
    to: agw
    proto: HTTP
    note: 送り先をAへ
  - id: rb-set-a
    msg: "200 OK"
    from: agw
    to: pcscf
    proto: HTTP
    note: 送り先はA
    fields:
      - 合意済みのポート: "A"
      - 新しい提案: "Bを拒否"
      - 中継先: "B → A"
  - id: rb-forward
    msg: "488"
    from: pcscf
    to: ue1
    proto: SIP
    fields:
      - 合意済みのポート: "A"
      - 新しい提案: "—"
      - 中継先: "A"
```

---

# 音声通話の流れ

（中継ノードを通る通話と、その途中のプリコンディションと MMTel AS）

---

[layout: summary]

## このデッキで分かること

最初の問い。UE 1 は UE 2 の IP アドレスを知っているでしょうか。知りません。知っているのは電話番号だけです。

- 電話番号が SIP のアドレスに変わる仕組み。
- 各 CSCF が、次の CSCF を見つける方法。
- 2 台の UE が、メディアを合意する方法。
- 音声が、メディア中継ノードを通って流れる様子。

> 手順書 [音声通話の流れを追う](../../../docs/guide/ja/call.md)（`docs/guide/ja/call.md`）
> 仕様の版は Release 18 です。TS 24.229 V18.11.0、TS 29.228 V18.0.0 と、各手順で挙げる RFC。
> トランザクション、ダイアログ、SDP、PRACK、プリコンディションは [用語集](../../../docs/glossary.md) にあります。
> 本 [番号から相手の電話へ](../../../docs/book/ja/call.md)、[通話のトランザクション、ダイアログ、メディアの交渉](../../../docs/book/ja/call-signaling.md)

---

## 登場するノード

```ims-scene
id: nodes
lead: 1 台のノードが発信側と着信側の 2 つの立場で動きます。これがこのデッキのキャプチャを読む鍵です。
steps:
  - id: all
    title: 通話に関わる 9 つのノード
    whole: true
    focus: [ue1, agw, ue2, pcscf, icscf, hss, scscf, mmtel, dns]
    text: |
      信号は UE から P-CSCF、S-CSCF、MMTel AS、I-CSCF を通り、HSS と DNS は問い合わせに応答します。
      音声だけは左の列の UE と IMS-AGW のあいだを流れます。
  - id: ues
    title: UE 1（172.28.0.100）と UE 2（172.28.0.101）
    only: [reg-sr]
    active: reg-sr
    focus: [ue1, ue2]
    text: |
      UE 1 は発信者で `+1-202-555-0101`、UE 2 は着信者で `+1-202-555-0102` です。
      UE 1 は UE 2 のアドレスを知りません。知っているのは番号と、登録で受け取った Service-Route です。
  - id: pcscf
    title: P-CSCF（172.28.0.40）
    only: [reg-ip]
    focus: [pcscf]
    text: |
      両方の UE を担当し、1 回の通話で 2 回通ります。1 回目は発信側、2 回目は着信側です。
      登録で作った IP の対応付けで、要求が登録した UE から来たことを確かめます。
  - id: scscf
    title: S-CSCF（172.28.0.30）
    only: [reg-path]
    focus: [scscf]
    checkpoint: true
    text: |
      これも両方の UE を担当するので、発信側と着信側の S-CSCF を兼ねます。
      UE への要求は登録で保存した Path に沿って、その UE の P-CSCF へ送ります。
  - id: icscf
    title: I-CSCF（172.28.0.20）と HSS（172.28.0.10）
    only: []
    focus: [icscf, hss]
    text: I-CSCF は着信者のホーム網の入口です。着信者の所在を HSS に問い合わせます。
  - id: mmtel
    title: MMTel AS（172.28.0.75）
    focus: [mmtel]
    text: |
      発信者と着信者の INVITE を、それぞれ受けて送り返します。
      ここでは何も変えません。AS が何をするかは付加サービスのデッキで見ます。
  - id: dns
    title: DNS（172.28.0.2）
    focus: [dns]
    checkpoint: true
    text: 番号を SIP URI に変える ENUM のレコードを持ちます。
  - id: agw
    title: IMS-AGW（172.28.0.50）
    focus: [agw]
    text: |
      メディア中継ノードです。RTP を中継し、P-CSCF が制御します。
      UE どうしは直接やり取りしません。
```

| ノード | アドレス | 通話での役割 |
| --- | --- | --- |
| UE 1 | 172.28.0.100 | 発信者。`+1-202-555-0101`。 |
| UE 2 | 172.28.0.101 | 着信者。`+1-202-555-0102`。 |
| P-CSCF | 172.28.0.40 | 両方の UE を担当する。1 回の通話で 2 回通る。 |
| S-CSCF | 172.28.0.30 | 発信側と着信側の S-CSCF を兼ねる。 |
| I-CSCF | 172.28.0.20 | 着信者のホーム網の入口。HSS に所在を問い合わせる。 |
| DNS | 172.28.0.2 | 番号を SIP URI に変える ENUM のレコードを持つ。 |
| メディア中継ノード | 172.28.0.50 | RTP を中継する。P-CSCF が制御する。 |
| MMTel AS | 172.28.0.75 | 発信者と着信者の INVITE を、それぞれ受けて送り返す。 |

- 1 台のノードが、発信側と着信側の 2 つの立場で動きます。これがこのデッキのキャプチャを読む鍵です。実際の網では、2 つの側は別のノードで、別の網にあることも多いです。
- HSS（172.28.0.10）は、I-CSCF からの所在の問い合わせに Cx で、MMTel AS からのサービス設定の問い合わせに Sh で応答します。
- 通話は登録で決まった Service-Route、Path、IP の対応付けを使います。通話の前に、2 台の UE が登録のデッキのとおりに登録します。キャプチャの最初にその REGISTER があります。

> 手順書 [「登場するノード」](../../../docs/guide/ja/call.md#登場するノード)、[登録の「10. S-CSCF が登録を受け付ける（200 OK）」](../../../docs/guide/ja/registration.md#10-s-cscf-が登録を受け付ける200-ok)

---

## 全体の流れ

```ims-scene
id: overview
view: ladder
nodes: [ue1, pcscf, scscf, mmtel, icscf, hss, ue2]
lead: INVITE は S-CSCF を 2 回通り、そのたびに MMTel AS へ寄ります。
steps:
  - id: orig
    title: 発信側の区間で、INVITE が S-CSCF と AS を通る（1〜3）
    whole: true
    show: [inv-ue1-p, inv-p-s, inv-s-as1, inv-as-s1]
    active: inv-s-as1
    detail: []
    text: |
      UE 1 は P-CSCF に、P-CSCF は Service-Route の S-CSCF に INVITE を送ります。
      S-CSCF は iFC に従って AS に送り、AS は自分の Call-ID で新しい INVITE を送り返します。
  - id: entry
    title: 網の入口で、着信者の所在を問い合わせる（4、5）
    whole: true
    show: [inv-s-i, lir, lia, inv-i-s]
    active: lir
    detail: []
    checkpoint: true
    text: |
      S-CSCF は番号を SIP URI に変え、I-CSCF に送ります。
      I-CSCF は HSS に着信者の S-CSCF を問い合わせ、INVITE は同じ S-CSCF に戻ります。
  - id: term
    title: 着信側の区間で、AS を通って UE 2 に届く（6、7）
    whole: true
    checkpoint: true
    show: [inv-s-as2, inv-as-s2, inv-s-p, inv-p-ue2]
    active: inv-p-ue2
    detail: []
    text: |
      着信者を担当する立場で同じ AS に寄り、Path に沿って UE 2 に届きます。
      AS の新しい INVITE で、ダイアログが 3 つできます。UE 1 と発信側の AS、2 つの AS のあいだ、着信側の AS と UE 2 です。
  - id: path
    title: INVITE が UE 1 から UE 2 に届くまでの道筋（1〜7）
    whole: true
    checkpoint: true
    active: ''
    detail: []
    text: |
      INVITE は S-CSCF を 2 回通り、そのたびに AS に寄り、網の入口で I-CSCF を通って、UE 2 に届きます。
      矢印の番号は、手順書のシーケンス図の番号です。
```

- `orig` は発信側の立場（originating）、`term` は着信側の立場（terminating）です。
- AS はルーティングの B2BUA です（TS 24.229 5.7.5）。AS の新しい INVITE は自分の Call-ID を持つので、1 つの通話にダイアログが 3 つできます。AS がこれを作る仕組みは付加サービスのデッキで読みます。

通話は次の区間に分かれます。見出しの括弧の番号は手順書のシーケンス図の番号 1 から 13 と同じです。

| 区間 | 手順 | 起きること |
| --- | --- | --- |
| 発信側 | 1 から 3 | 発信者を確かめ、AS を通し、番号を SIP URI に変える。 |
| 網の入口 | 4 と 5 | 着信者を担当する S-CSCF を、HSS に問い合わせる。 |
| 着信側 | 6 と 7 | AS を通し、Path に沿って着信者の UE に届ける。 |
| 応答 | 8 から 11 | 183、PRACK、180、PRACK、200 OK、ACK。 |
| 音声と切断 | 12 と 13 | RTP が中継ノードを通る。BYE で終わる。 |

---

## INVITE と発信側の P-CSCF（1、2）

```ims-scene
id: orig-pcscf
nodes: [ue1, agw, ue2, pcscf, scscf]
lead: P-CSCF を出た INVITE には、UE 1 ではなく中継ノードのアドレスが書いてあります。
steps:
  - id: send
    title: UE 1 が番号に INVITE を送る
    checkpoint: true
    only: [inv-ue1-p]
    text: |
      Request-URI は番号だけです。UE 1 は UE 2 がどこにいるかを知りません。
      Route は 2 つで、P-CSCF と、登録で受け取った Service-Route です。
  - id: orig
    title: P-CSCF が発信側だと判断する
    open: pcscf
    show: [p-sdp-ue1, p-orig]
    active: p-orig
    text: |
      一番上の Route に、自分の Path にある `term` が無いので、発信側の通過です。
      届いた SDP の `c=` はまだ UE 1 のアドレスです。
  - id: context
    title: 中継ノードにコンテキストを作らせる
    active: ctx1-post
    zoom: [ue1, agw, ue2, pcscf]
    checkpoint: true
    show: [ctx1-post, ctx1-ok]
    detail: [ctx1-post, ctx1-ok]
    text: |
      SIP ではない小さな HTTP の API で、UE 1 に向いたアクセス側と網に向いたコア側のターミネーションを求めます。
      中継ノードは 2 つのアドレスを返し、P-CSCF はこのコンテキストを自分の側のものとして持ちます。
  - id: set
    title: アクセス側の送り先を教える
    zoom: [ue1, agw, ue2, pcscf]
    show: [set1-put, set1-ok]
    hide: [ctx1-post, ctx1-ok]
    active: set1-put
    detail: [set1-put]
    text: コンテキストを作る POST には送り先が入りません。UE 1 の SDP のアドレスは、そのあとの PUT で教えます。
  - id: rewrite
    title: SDP の c= が中継ノードのコア側に変わる
    hide: [set1-put, set1-ok]
    open: pcscf
    checkpoint: true
    show: [p-sdp-core]
    active: p-sdp-core
    text: |
      SDP はコア側のターミネーションを指します。この先の網に UE 1 は見えません。
      P-CSCF は P-Asserted-Identity と Record-Route も追加します。網が信じるのは From ではなく P-Asserted-Identity です。
  - id: forward
    title: INVITE が S-CSCF に届く
    show: [inv-p-s]
    text: Record-Route に P-CSCF が入ったので、この通話のあとの要求も P-CSCF を通ります。
```

| 見るもの | 見どころ |
| --- | --- |
| Request-URI | `tel:+1-202-555-0102`。UE は番号をダイヤルするだけ。 |
| Route | 2 つ。P-CSCF と、登録で受け取った Service-Route。 |
| Supported | `100rel`、`timer`、`199`、`precondition`。 |
| Session-Expires | 1800。UE 1 が UPDATE でセッションを更新する。 |
| SDP のオファー | UE 1 のアドレスとポート。PCMU と telephone-event。 |
| オファーの `a=curr` と `a=des` | プリコンディション。UE 1 のリソースはもうある。 |
| P-CSCF が追加するヘッダ | P-Asserted-Identity と Record-Route。 |
| P-CSCF を出たあとの SDP | `c=` と `m=` が中継ノードを指す。 |

- 網が信じるのは From ではなく P-Asserted-Identity です。UE が From に何を書いても関係ありません。
- UE 1 にはリソースを確保するアクセス網が無いので、オファーはリソースがもうあると伝えます。`-epc` を付けて起動した UE は VoLTE の UE で、PCMU より先に AMR-WB と AMR を提示します。その通話と、電話が鳴る前にリソースを確保する流れは、VoLTE のデッキで追います。
- P-CSCF と中継ノードのやり取りは、このプロジェクト独自の小さな HTTP API です。キャプチャにも出てきます。この用途の標準のプロトコルは H.248 です。

> 手順書 [1](../../../docs/guide/ja/call.md#1-ue-1-が-invite-を送る) と [2](../../../docs/guide/ja/call.md#2-p-cscf-が発信者の-s-cscf-に送る)。TS 24.229 5.1.3.1、5.1.2A.1.1、6.1.2、5.2.6.2、5.2.6.3.3。RFC 3262 4。RFC 3312。RFC 3264 5.1。

---

## S-CSCF が番号を SIP URI に変える（3）

```ims-scene
id: orig-scscf
lead: S-CSCF は先に MMTel AS を通し、そのあとで番号を DNS の ENUM で SIP URI に変えます。
steps:
  - id: arrive
    title: S-CSCF が発信者を担当すると判断する
    only: [inv-p-s, s-orig]
    focus: [scscf]
    text: Route の先頭に `orig` があるので、S-CSCF は発信者を担当する側として動きます。
  - id: assert
    title: 識別子とサービスを書く
    checkpoint: true
    show: [s-assert]
    focus: [scscf]
    text: UE 1 の tel URI を 2 つ目の P-Asserted-Identity に加え、MMTel の ICSI を P-Asserted-Service に入れます。
  - id: to-as
    title: iFC に従って MMTel AS へ送る
    checkpoint: true
    show: [inv-s-as1]
    zoom: [icscf, hss, scscf, mmtel]
    text: Route の先頭に AS を、次に `odi` を付けた自分を置きます。AS はこの Route で INVITE を送り返します。
  - id: sh
    title: AS が発信者のサービスを読む（UDR と UDA）
    checkpoint: true
    show: [udr1, uda1]
    active: udr1
    detail: [udr1, uda1]
    zoom: [icscf, hss, scscf, mmtel]
    text: AS は利用者のサービスの設定を Sh で HSS から読みます。既定の設定では、通話は何も変わりません。
  - id: back
    title: AS が新しい INVITE を送り返す
    checkpoint: true
    show: [inv-as-s1]
    zoom: [icscf, hss, scscf, mmtel]
    text: S-CSCF はその中に自分の `odi` を見つけ、次の iFC へ進みます。
  - id: enum
    title: S-CSCF が ENUM を引き、NAPTR が SIP URI を作る
    checkpoint: true
    only: [inv-as-s1, enum-q, enum-a]
    active: enum-a
    zoom: [scscf, dns, mmtel]
    detail: [enum-q, enum-a]
    text: |
      番号の数字を逆に並べ、1 桁ずつラベルにした名前の NAPTR を引きます。
      応答のサービスは `E2U+sip` で、正規表現が番号から SIP URI を作ります。
  - id: uri
    title: Request-URI が SIP URI になる
    show: [s-uri]
    focus: [scscf]
    zoom: [scscf, dns, mmtel]
    text: |
      UE 1 の INVITE の Request-URI が、ここで 1 回目に変わります。
      レコードの無い番号なら、S-CSCF は 404 で応答します。
  - id: whole
    title: 発信側の区間が終わる
    whole: true
    only: [inv-ue1-p, inv-p-s, inv-s-as1, inv-as-s1, enum-q, enum-a]
    active: ''
    detail: []
    text: INVITE は P-CSCF、S-CSCF、AS を通り、DNS で宛先が SIP URI になりました。次は着信者のホーム網の入口です。
```

| 見るもの | 見どころ |
| --- | --- |
| P-Asserted-Identity | 2 つ目として、UE 1 の tel URI が加わる。 |
| P-Asserted-Service | MMTel の ICSI。P-Preferred-Service は消える。 |
| AS に送る INVITE | Route の先頭に AS、次に `odi` 付きの S-CSCF。`sescase=orig`。 |
| DNS の問い合わせ | `2.0.1.0.5.5.5.2.0.2.1.e164.arpa` の NAPTR。番号を逆順にしたもの。 |
| NAPTR の応答 | サービスは `E2U+sip`。正規表現が SIP URI を作る。 |
| S-CSCF を出たあとの Request-URI | `sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org`。 |

フィルタは `dns.qry.type == 35` です。レコードは `deploy/compose/dns/e164.arpa.zone` にあります。

- ENUM のドメインは、番号の数字を逆に並べ、1 桁ずつラベルにしたものです。`+12025550102` なら、`2.0.1.0.5.5.5.2.0.2.1` に `e164.arpa` を続けます。
- AS は発信者のサービスを Sh で HSS から読みます。既定の設定では何も変えず、新しい INVITE を送り返します。S-CSCF はその中に自分の `odi` を見つけて次の iFC へ進み、そのあとで番号を SIP URI に変えます。
- AS の UDR と UDA は `diameter.cmd.code == 306` で見られます。Sh での読み出しは付加サービスのデッキで詳しく読みます。

> 手順書 [3](../../../docs/guide/ja/call.md#3-s-cscf-が番号を-sip-uri-に変える)。TS 24.229 5.4.3.1、5.4.3.2、5.7.5。RFC 6050。RFC 6116。

---

## I-CSCF と LIR（4、5）

```ims-scene
id: entry
lead: I-CSCF は着信者の S-CSCF を HSS に問い合わせ、INVITE は同じ S-CSCF に戻ってきます。
steps:
  - id: lookup
    title: S-CSCF が DNS でホーム網の入口を見つける
    checkpoint: true
    only: [loc-q, loc-a]
    active: loc-a
    zoom: [icscf, scscf, dns]
    text: |
      登録のときの P-CSCF と同じく、Request-URI のドメインを NAPTR と SRV で引きます。
      応答はそのドメインの入口にある I-CSCF のアドレスです。
  - id: forward
    title: INVITE が TCP で I-CSCF に届く
    checkpoint: true
    only: [inv-s-i]
    zoom: [icscf, scscf, dns]
    text: INVITE はノードを通るたびに大きくなり、1300 バイトを超えました。S-CSCF から先の Via は `SIP/2.0/TCP` です。
  - id: lia
    title: I-CSCF が所在を問い合わせ、HSS が S-CSCF の名前を返す（LIR と LIA）
    checkpoint: true
    show: [lir, lia]
    zoom: [icscf, hss, scscf]
    detail: [lir, lia]
    text: |
      Cx のコマンド 302 です。問い合わせる内容は登録の UAR と同じで、どの S-CSCF がその利用者を担当しているかです。
      UE 2 は登録しているので、HSS は UE 2 が登録した S-CSCF の Server-Name を返します。
  - id: back
    title: INVITE が同じ S-CSCF に戻る
    show: [inv-i-s]
    zoom: [icscf, hss, scscf]
    text: |
      I-CSCF は Record-Route を付けません。
      そのため、あとの PRACK、ACK、BYE は I-CSCF を通りません。
```

| 見るもの | 見どころ |
| --- | --- |
| S-CSCF の DNS の問い合わせ | 登録のときと同じ NAPTR と SRV。I-CSCF が見つかる。 |
| S-CSCF から先の Via | `SIP/2.0/TCP`。INVITE が 1300 バイトを超えた。 |
| LIR | 着信者のパブリックユーザ識別子が入る。 |
| LIA | DIAMETER_SUCCESS と、UE 2 が登録している S-CSCF の Server-Name。 |
| I-CSCF が転送する INVITE | Route の先頭にその S-CSCF。Record-Route は付かない。 |

フィルタは `diameter.cmd.code == 302` です。

- I-CSCF は Record-Route を付けないので、あとの PRACK、ACK、BYE は I-CSCF を通りません。
- LIR で問い合わせる内容は登録の UAR と同じです。どの S-CSCF がその利用者を担当しているか、です。

> 手順書 [4](../../../docs/guide/ja/call.md#4-s-cscf-が着信者のホーム網を見つける) と [5](../../../docs/guide/ja/call.md#5-i-cscf-が着信者の所在を-hss-に問い合わせるlir-と-lia)。TS 24.229 5.3.2.1。TS 29.228 6.1.4。RFC 3261 18.1.1。

---

## 着信側の S-CSCF と P-CSCF（6、7）

```ims-scene
id: term
lead: 着信側の S-CSCF は Path に沿って送り、P-CSCF は 2 つ目のコンテキストを作って UE 2 に届けます。
steps:
  - id: arrive
    title: S-CSCF が着信者を担当すると判断する
    only: [inv-i-s, s-term]
    focus: [scscf]
    text: 届いた Route に `orig` が無いので、今度は着信者を担当する側として動きます。
  - id: to-as
    title: 着信側の iFC で MMTel AS へ送る
    checkpoint: true
    show: [inv-s-as2]
    zoom: [icscf, hss, scscf, mmtel]
    text: 同じ AS に、今度は `sescase=term` で送ります。
  - id: sh
    title: AS が着信者のサービスを読む
    checkpoint: true
    show: [udr2, uda2]
    active: udr2
    detail: [udr2, uda2]
    zoom: [icscf, hss, scscf, mmtel]
    text: 今度読むのは UE 2 のサービスです。ここでも何も変わりません。
  - id: back
    title: AS が新しい INVITE を送り返す
    checkpoint: true
    show: [inv-as-s2]
    zoom: [icscf, hss, scscf, mmtel]
    text: この INVITE が着信側の AS と UE 2 のダイアログを始めます。
  - id: path
    title: S-CSCF が UE 2 への経路を決める
    only: [inv-as-s2, s-path]
    focus: [scscf]
    text: |
      Request-URI を UE 2 の Contact にし、UE 2 の REGISTER にあった Path を Route に入れます。
      Request-URI が変わるのは、ここで 2 回目です。
  - id: to-pcscf
    title: INVITE が Path の P-CSCF に届く
    checkpoint: true
    show: [inv-s-p]
    text: Path は、UE 2 が登録に使った P-CSCF を指しています。
  - id: p-term
    title: P-CSCF が着信側だと判断する
    checkpoint: true
    only: [inv-s-p, p-term]
    focus: [pcscf]
    text: Route の先頭が自分の Path の URI で、ユーザー部が `term` なので、今回の通過は着信側です。
  - id: context
    title: 2 つ目のコンテキストを作る
    checkpoint: true
    show: [ctx2-post, ctx2-ok]
    active: ctx2-post
    detail: [ctx2-post, ctx2-ok]
    zoom: [ue1, agw, ue2, pcscf]
    text: P-CSCF はどちらの通過でも、自分の側だけを扱います。
  - id: set
    title: コア側の送り先を教える
    show: [set2-put, set2-ok]
    active: set2-put
    detail: [set2-put]
    zoom: [ue1, agw, ue2, pcscf]
    text: 送り先はオファーに書いてあるアドレスで、コンテキスト 1 のコア側です。これも PUT で教えます。
  - id: deliver
    title: INVITE が UE 2 に届く
    show: [inv-p-ue2]
    zoom: [ue1, agw, ue2, pcscf]
    text: 送り先は Contact ではなく、UE 2 の REGISTER が来たアドレスです。NAT の後ろの UE に届くのは、そのアドレスだけだからです。
  - id: whole
    title: INVITE の経路の全体
    whole: true
    only: [inv-ue1-p, inv-p-s, inv-s-as1, inv-as-s1, inv-s-i, lir, lia, inv-i-s, inv-s-as2, inv-as-s2, inv-s-p, inv-p-ue2]
    active: ''
    detail: []
    text: INVITE は S-CSCF を 2 回通り、そのたびに AS に寄り、着信者の網の入口で I-CSCF を通って、UE 2 に届きました。
```

| 見るもの | 見どころ |
| --- | --- |
| S-CSCF に届いた Route | `orig` が無い。今度は着信者を担当する側として動く。 |
| AS に送る INVITE | `sescase=term`。AS が新しい INVITE を送り返す。 |
| P-Called-Party-ID | 発信された宛先。 |
| S-CSCF を出たあとの Request-URI | UE 2 が登録した Contact。 |
| S-CSCF を出たあとの Route | UE 2 の REGISTER にあった Path。 |
| P-CSCF を出たあとの SDP | 2 つ目のコンテキストの、アクセス側のターミネーションを指す。 |
| INVITE の送り先 | UE 2 の REGISTER が来たアドレス。 |

- INVITE は S-CSCF から I-CSCF へ出て、同じ S-CSCF に戻ってきます。
- P-CSCF が着信側だと分かるのは、Route の先頭が自分の Path の URI で、ユーザー部が `term` だからです。
- 送り先は Contact ではなく、REGISTER が来たアドレスです。NAT の後ろの UE に届くのは、そのアドレスだけだからです。

> 手順書 [6](../../../docs/guide/ja/call.md#6-着信側の-s-cscf-が-path-に沿って-invite-を送る) と [7](../../../docs/guide/ja/call.md#7-p-cscf-が-invite-を-ue-2-に届ける)。TS 24.229 5.4.3.3、5.2.6.4.3。

---

## 183 と PRACK の全体の形（8、9）

```ims-scene
id: shape
view: ladder
nodes: [ue1, pcscf, scscf, mmtel, icscf, ue2]
lead: 183 は INVITE の経路を逆にたどって I-CSCF を通り、PRACK はルートセットに沿うので I-CSCF を通りません。
steps:
  - id: answer
    title: 183 が INVITE の経路を逆にたどる（8）
    whole: true
    only: [r183-ue2-p, r183-p-s3, r183-s-as3, r183-as-s2, r183-s-i, r183-i-s, r183-s-as2, r183-as-s1, r183-s-p1, r183-p-ue1]
    active: r183-ue2-p
    detail: []
    checkpoint: true
    text: |
      応答は INVITE の Via をたどるので、Record-Route を付けない I-CSCF も通ります。
      2 つの MMTel AS は、受けた 183 をそれぞれ次のダイアログにコピーします。
  - id: prack
    title: UE 1 の PRACK が発信側の AS で終わる（9）
    whole: true
    show: [prack-ue1-p, prack-p-s1, prack-s-as1, pok-as-s1, pok-s-p1, pok-p-ue1]
    active: prack-ue1-p
    detail: []
    checkpoint: true
    text: |
      PRACK はダイアログの中の要求で、ルートセットに沿って進みます。
      ダイアログ 1 の相手は発信側の AS で、AS がすぐ 200 で応答します。
  - id: prack-next
    title: AS が次のダイアログで自分の PRACK を送る（9）
    whole: true
    show: [prack-as-s2, prack-s-as2, pok-as-s2, pok-s-as2, prack-as-s3, prack-s-p3, prack-p-ue2, pok-ue2-p, pok-p-s3, pok-s-as3]
    active: prack-p-ue2
    detail: []
    checkpoint: true
    text: |
      どの PRACK も I-CSCF の線に届きません。I-CSCF は Record-Route を付けず、ルートセットにいないからです。
      ダイアログ 3 の PRACK が届くと、UE 2 は 183 を送り直すのをやめます。
```

- 183 は INVITE への応答で、INVITE のトランザクションの経路、つまり Via を戻ります。だから Record-Route を付けない I-CSCF も通ります。
- PRACK はダイアログの中の要求で、Record-Route から作ったルートセットに沿います。I-CSCF はルートセットにいないので、PRACK を受けません。
- 別のダイアログのメッセージは別々に進むので、そのあいだの順序は決まっていません。図の段の順は一例です。

> 本 [通話のトランザクション、ダイアログ、メディアの交渉](../../../docs/book/ja/call-signaling.md)

---

## UE 2 が信頼性のある 183 で応答する（8）

```ims-scene
id: answer
lead: 183 は INVITE と同じノードを逆にたどり、P-CSCF は 2 回の通過でそれぞれ SDP を書き換えます。
steps:
  - id: answer
    title: UE 2 が 183 で応答する
    only: [r183-ue2-p]
    checkpoint: true
    text: |
      SDP のアンサーと、`Require: 100rel` が付いた信頼性のある暫定応答です。
      UE 2 は PRACK が届くまで 183 を送り直します。
  - id: relay
    title: 着信側の P-CSCF がアンサーを中継ノードに伝える
    show: [mod2-put, mod2-ok]
    active: mod2-put
    zoom: [ue1, agw, ue2, pcscf, icscf]
    text: アンサーを返した側に向いたターミネーション、ここではアクセス側に、UE 2 がどこで受けるかを伝えます。
  - id: up
    title: 183 が S-CSCF に届く
    show: [r183-p-s3]
    active: r183-p-s3
    checkpoint: true
    text: P-CSCF は SDP を、コンテキスト 2 のコア側を指すように書き換えます。
  - id: retrace
    title: 183 が INVITE の経路を逆にたどる
    whole: true
    show: [r183-s-as3, r183-as-s2, r183-s-i, r183-i-s, r183-s-as2, r183-as-s1]
    active: r183-s-i
    detail: []
    text: |
      2 つの AS が 183 をそれぞれ次のダイアログにコピーします。応答は INVITE の Via をたどるので、I-CSCF も通ります。
      S-CSCF はこの 183 を 3 回中継します。
  - id: to-pcscf
    title: 183 が発信側の P-CSCF に届く
    only: [r183-as-s1, r183-s-p1]
    active: r183-s-p1
    detail: []
    text: 発信側の AS がコピーした 183 を、S-CSCF は Via をたどって発信側の P-CSCF に返します。
  - id: relay1
    title: 発信側の P-CSCF もアンサーを伝える
    show: [mod1-put, mod1-ok]
    active: mod1-put
    zoom: [ue1, agw, ue2, pcscf, icscf]
    checkpoint: true
    text: 今度は網の側から来たアンサーなので、コア側のターミネーションに送り先を伝えます。
  - id: ue1-sdp
    title: 183 が UE 1 に届く
    show: [r183-p-ue1]
    hide: [mod1-put, mod1-ok, r183-s-p1, r183-as-s1]
    zoom: [ue1, agw, ue2, pcscf, icscf]
    detail: [r183-p-ue1]
    text: |
      UE 1 の 183 の SDP は、UE 2 ではなく、コンテキスト 1 のアクセス側のターミネーションを指しています。
      どちらの UE も中継ノードとだけやり取りします。
```

| 見るもの | 見どころ |
| --- | --- |
| 183 の SDP | アンサー。PCMU と、UE 2 のアドレスとポート。 |
| 183 の Require と RSeq | `100rel` と `precondition`。信頼性のある暫定応答。 |
| 183 のプリコンディション | 両端ともリソースがある。`a=conf` は無い。 |
| 183 の To のタグ、Contact、Record-Route | early dialog ができる。 |
| UE 1 に届いた 183 の SDP | P-CSCF が 2 回書き換えている。中継ノードを指す。 |

- 183 は INVITE の Via をたどって戻るので、Record-Route を付けない I-CSCF も通ります。I-CSCF を通らないのは、このあとダイアログの中で送る要求です。
- P-CSCF は、SDP を書き換える前に、アンサーを返した側に向いたターミネーションの送り先を `Modify`（HTTP の PUT）で中継ノードに伝えます。

> 手順書 [8](../../../docs/guide/ja/call.md#8-ue-2-がオファーにアンサーを返す信頼性のある-183)。RFC 3264 6.1。RFC 3262 3。TS 24.229 5.1.4.1。

---

## UE 1 が PRACK で 183 を確認する（9）

```ims-scene
id: prack
lead: PRACK はダイアログの中の要求です。3 つのダイアログに、PRACK と 200 が 1 組ずつあります。
steps:
  - id: dialog1
    title: UE 1 の PRACK が発信側の AS で終わる
    only: [prack-ue1-p, prack-p-s1, prack-s-as1, pok-as-s1, pok-s-p1, pok-p-ue1]
    active: prack-ue1-p
    whole: true
    checkpoint: true
    text: |
      PRACK はルートセットに沿って、P-CSCF と S-CSCF を通ります。
      ダイアログ 1 の相手の AS がすぐに 200 で応答します。
  - id: dialog2
    title: AS が次のダイアログで自分の PRACK を送り、200 が返る
    checkpoint: true
    only: [prack-as-s2, prack-s-as2, pok-as-s2, pok-s-as2]
    zoom: [icscf, hss, scscf, mmtel]
    active: prack-s-as2
    detail: []
    text: |
      ダイアログ 2 の PRACK は、発信側の AS から S-CSCF を通って着信側の AS に届き、200 が同じ経路を戻ります。
      どちらも I-CSCF は通りません。
  - id: dialog3
    title: PRACK が UE 2 に届き、UE 2 が 200 で応答する
    only: [prack-as-s3, prack-s-p3, prack-p-ue2, pok-ue2-p, pok-p-s3, pok-s-as3]
    active: prack-p-ue2
    detail: []
    whole: true
    text: |
      着信側の AS がダイアログ 3 で PRACK を送ります。
      PRACK が届いたので、UE 2 は 183 を送り直すのをやめ、200 で応答します。
```

| 見るもの | 見どころ |
| --- | --- |
| PRACK の RAck | 183 の RSeq と、INVITE の CSeq。 |
| PRACK の経路 | 発信者の AS で終わり、AS が次のダイアログに送る。 |

- PRACK はダイアログの中の要求なので、そのダイアログの相手で終わります。AS は受け取った PRACK にすぐ 200 で応答し、次のダイアログに自分の PRACK を送ります。3 つのダイアログに、PRACK と 200 が 1 組ずつあります。Record-Route を付けない I-CSCF は、どれも通りません。
- 2 つのダイアログのメッセージは別々の経路を進むので、キャプチャでの順序は決まっていません。

> 手順書 [9](../../../docs/guide/ja/call.md#9-ue-1-が-183-を確認するprack)。RFC 3262 3、4。RFC 3261 12.2.1.1。

---

## 200 OK と ACK の全体の形（10、11）

```ims-scene
id: shape-confirm
view: ladder
nodes: [ue1, pcscf, scscf, mmtel, icscf, ue2]
lead: 200 OK は INVITE の経路を逆にたどり、ACK はダイアログごとにルートセットに沿って進みます。
steps:
  - id: confirm
    title: UE 2 の 200 OK に着信側の AS が ACK を返す（10、11）
    whole: true
    only: [ok-ue2-p, ok-p-s3, ok-s-as3, ack-as-s3, ack-s-p3, ack-p-ue2]
    active: ok-ue2-p
    detail: []
    checkpoint: true
    text: |
      その前の 180 とその PRACK は、183 と同じ経路を通るので、図から省いています。
      着信側の AS は UE 2 の 200 にすぐ ACK を返します。
  - id: confirm-next
    title: ダイアログ 2 の 200 OK が I-CSCF を通る（10、11）
    whole: true
    show: [ok-as-s2, ok-s-i, ok-i-s, ok-s-as2, ack-as-s2, ack-s-as2]
    active: ok-s-i
    detail: []
    checkpoint: true
    text: |
      200 OK は INVITE の経路を逆にたどるので I-CSCF を通り、ACK はルートセットに沿うので通りません。
  - id: confirm-last
    title: 200 OK が UE 1 に届き、UE 1 が ACK を送る（10、11）
    whole: true
    show: [ok-as-s1, ok-s-p1, ok-p-ue1, ack-ue1-p, ack-p-s1, ack-s-as1]
    active: ok-p-ue1
    detail: []
    checkpoint: true
    text: |
      これでダイアログ 1 が確定します。UE 2 への ACK が UE 1 への 200 より先に来ることがあります。
```

- 着信側の AS は UE 2 の 200 にすぐ ACK を返すので、UE 2 への ACK が UE 1 への 200 より先に来ることがあります。ダイアログが違うメッセージの順序は決まっていません。図の段の順は一例です。
- 180 とその PRACK は 183 と同じ経路を通るので、この図からは省いています。

- 最後にダイアログ 1 が確定します。200 OK が UE 1 に届き、UE 1 が ACK を送ったときです。

---

## 180、200 OK、ACK（10、11）

```ims-scene
id: confirm
lead: UE 2 が応答すると、200 OK がダイアログごとに戻り、それぞれの相手が ACK を返します。
steps:
  - id: ring
    title: UE 2 が鳴らし、180 を送る
    checkpoint: true
    only: [ue2-ring, r180-ue2-p]
    active: r180-ue2-p
    detail: [ue2-ring, r180-ue2-p]
    text: |
      180 も 183 と同じノードを通って UE 1 に届き、PRACK が返ります。
      リソースがまだ無い着信側は、リソースがそろうまで 180 を送りません。
  - id: answer
    title: UE 2 が応答して 200 OK を返す
    checkpoint: true
    only: [ok-ue2-p]
    active: ok-ue2-p
    text: 200 OK に SDP はありません。アンサーは信頼性のある 183 で届いています。
  - id: to-as
    title: 200 OK が着信側の AS に届き、AS がすぐ ACK を返す
    checkpoint: true
    show: [ok-p-s3, ok-s-as3, ack-as-s3, ack-s-p3, ack-p-ue2]
    active: ack-p-ue2
    detail: []
    whole: true
    text: |
      200 OK は 183 と同じ経路で着信側の AS に届き、AS は自分のダイアログですぐ ACK を返します。
      だから UE 2 への ACK が UE 1 への 200 より先に来ることがあります。
  - id: dialog2
    title: ダイアログ 2 の 200 OK が I-CSCF を通って発信側の AS に届く
    only: [ok-as-s2, ok-s-i, ok-i-s, ok-s-as2]
    zoom: [icscf, hss, scscf, mmtel]
    active: ok-s-i
    detail: []
    text: 200 OK は Via をたどるので、183 と同じく I-CSCF を通り、S-CSCF に戻って発信側の AS に届きます。
  - id: dialog2-ack
    title: 発信側の AS が ACK を送る
    only: [ack-as-s2, ack-s-as2]
    zoom: [icscf, hss, scscf, mmtel]
    active: ack-s-as2
    detail: []
    checkpoint: true
    text: ACK はルートセットに沿うので、I-CSCF を通りません。
  - id: dialog1
    title: 200 OK が UE 1 に届き、UE 1 が ACK を送る
    only: [ok-as-s1, ok-s-p1, ok-p-ue1, ack-ue1-p, ack-p-s1, ack-s-as1]
    active: ack-ue1-p
    whole: true
    text: |
      これでダイアログ 1 が確定します。
      ACK はルートセットに沿って、ダイアログ 1 の相手の AS に届きます。
```

| 見るもの | 見どころ |
| --- | --- |
| 180 Ringing | プリコンディションがそろってから送る。これにも PRACK が返る。 |
| INVITE への 200 OK | ダイアログが確定する。 |
| 200 OK の SDP | 無い。アンサーは信頼性のある 183 で届いている。 |
| ACK | ルートセットに沿って進む。INVITE のトランザクションの一部ではない。 |

- UE 2 は ACK が届くまで、間隔を広げながら 200 OK を送り直します。
- リソースがまだ無い着信側は、リソースがそろうまで 180 を送りません。この構成の UE はどちらもリソースがあるので、183 の PRACK が届くとすぐに 180 を送ります。
- AS は UE 2 の 200 に、自分のダイアログですぐ ACK を返します。だから UE 2 への ACK が、UE 1 への 200 より先に来ることがあります。

> 手順書 [10](../../../docs/guide/ja/call.md#10-ue-2-が鳴らしてから応答する180-と-200-ok) と [11](../../../docs/guide/ja/call.md#11-ue-1-が確認するack)。RFC 3312 6。TS 24.229 5.1.4.1。IR.92 2.4.1。RFC 3261 13.3.1.4、13.2.1、13.2.2.4。RFC 3262 5。

---

## 音声が中継ノードを通る（12）

```ims-scene
id: media
nodes: [ue1, agw, ue2, pcscf]
lead: RTP は UE と中継ノードの間だけを流れ、中継ノードの中で 2 つのコンテキストを通ります。
steps:
  - id: send
    title: UE 1 が RTP を中継ノードに送る
    checkpoint: true
    only: [rtp-ue1-agw]
    zoom: [ue1, agw, ue2, pcscf]
    text: 宛先は、UE 1 が 183 で受け取ったアドレスです。コンテキスト 1 のアクセス側のターミネーションです。
  - id: inside
    title: 中継ノードの中で 2 つのコンテキストを通る
    hide: [rtp-ue1-agw]
    open: agw
    show: [relay-a1-c1, relay-c1-c2, relay-c2-a2]
    active: relay-c1-c2
    text: |
      1 つの通話に、中継ノードのコンテキストが 2 つあります。発信側と着信側を通る P-CSCF が、1 つずつ作りました。
      2 つの網の IMS-AGW を通るのと同じように、RTP は中継ノードを 2 回通ります。
  - id: targets
    title: それぞれのターミネーションの送り先
    open: agw
    show: [dst-a1, dst-c1, dst-c2, dst-a2]
    active: dst-c1
    detail: [dst-c2, dst-a2]
    text: UE 側の送り先は P-CSCF の PUT で、網の側の送り先は SDP で決まりました。コア側どうしが互いを送り先にしているので、RTP は 2 つのコンテキストを続けて通ります。
  - id: deliver
    title: RTP が UE 2 に届く
    checkpoint: true
    show: [rtp-ue1-agw, agw-relay, rtp-agw-ue2]
    active: rtp-agw-ue2
    detail: [agw-relay, rtp-agw-ue2]
    zoom: [ue1, agw, ue2, pcscf]
    text: UE どうしは直接やり取りしません。2 台の UE が別々の P-CSCF の後ろにいても、通話は同じに見えます。

  - id: first-packet
    title: UE 2 から最初のパケットが届く
    show: [rtp-ue2-agw]
    active: rtp-ue2-agw
    detail: []
    zoom: [ue1, agw, ue2, pcscf]
    text: UE 2 も話し始めます。このパケットの送信元が UE 2 側の送り先を決めます。
  - id: latch
    title: UE 側の送り先が最初の送信元に変わる（ラッチング）
    open: agw
    only: [dst-a1, dst-c1, dst-c2, latch-a2-first]
    active: latch-a2-first
    text: |
      UE 側では最初に受け取ったパケットの送信元を送り先にします。網の側は SDP のアドレスのままです。
      ホストのソフトフォンのように NAT の後ろの UE は、SDP に書けないアドレスから送ってきます。
  - id: back
    title: UE 2 の音声が UE 1 に届く
    show: [rtp-agw-ue1]
    zoom: [ue1, agw, ue2, pcscf]
    text: 網の側ではラッチングをせず、最新の SDP のアドレスへ送ります。
  - id: rtcp
    title: RTCP も中継ノードを通る
    only: [rtcp-ue1-agw]
    zoom: [ue1, agw, ue2, pcscf]
    text: RTCP は RTP の 1 つ上のポートを使います。通話の終わりには RTCP の BYE を送ります。
```

```text
UE 1 -> relay access (context 1) -> relay core (context 1)
     -> relay core (context 2) -> relay access (context 2) -> UE 2
```

| 見るもの | 見どころ |
| --- | --- |
| RTP の間隔と大きさ | 20 ms ごと。G.711 μ-law が 160 バイト。 |
| RTP の送信元と宛先 | UE と中継ノードの間だけ。UE どうしは直接やり取りしない。 |
| 送信と受信のポート | 同じポート。対称 RTP。 |
| RTCP | RTP の 1 つ上のポート。5 秒に 1 回以上。 |

- 発信側と着信側を通る P-CSCF は、どちらの通過でも自分の側のコンテキストだけを扱います。だから RTP は 2 つの網の IMS-AGW を通るのと同じように中継ノードを 2 回通り、キャプチャでも 2 つの側を見分けられます。2 台の UE が別々の P-CSCF の後ろにいても、通話は同じに見えます。
- ラッチングは NAT の後ろにある UE のためです。ホストのソフトフォンは、SDP には書けないアドレスから送ってきます。実際の網の P-CSCF と IMS-AGW も同じことをします。
- RTCP の複合パケットには、送信の報告（UE が何も送っていない間は受信の報告）と、CNAME の入った SDES があります。RTCP の BYE で流れが終わります。

フィルタは `rtp || rtcp` です。**Play Streams** で音声を聞きます。

> 手順書 [12](../../../docs/guide/ja/call.md#12-音声が中継ノードを通って流れる)。RFC 3550 5.1、6。RFC 3551 4.5.14。RFC 4961。IR.92 3.2.4。

---

## BYE の全体の形（13）

```ims-scene
id: shape-bye
view: ladder
nodes: [ue1, agw, pcscf, scscf, mmtel, ue2]
lead: BYE もダイアログの中の要求で、ダイアログごとに相手が 200 で応答します。P-CSCF は 200 が通るときにコンテキストを削除します。
steps:
  - id: bye
    title: UE 1 の BYE に発信側の AS が応答する（13）
    whole: true
    only: [bye-ue1-p, bye-p-s1, bye-s-as1, bok-as-s1, bok-s-p1, bok-p-ue1, del1, del1-ok]
    active: bye-ue1-p
    detail: []
    checkpoint: true
    text: |
      BYE はルートセットに沿って、ダイアログ 1 の相手の AS まで進みます。
      P-CSCF は、200 を UE 1 に送ってから、コンテキスト 1 を削除します。
  - id: bye-next
    title: AS が次のダイアログで自分の BYE を送る（13）
    whole: true
    show: [bye-as-s2, bye-s-as2, bok-as-s2, bok-s-as2]
    active: bye-as-s2
    detail: []
    checkpoint: true
    text: ダイアログ 2 の BYE は、2 つの AS のあいだを S-CSCF を通って進みます。
  - id: bye-last
    title: BYE が UE 2 に届き、最後の 200 が返る（13）
    whole: true
    show: [bye-as-s3, bye-s-p3, bye-p-ue2, bok-ue2-p, bok-p-s3, bok-s-as3, del2, del2-ok]
    active: bye-p-ue2
    detail: []
    checkpoint: true
    text: |
      最後の 200 は UE 2 から返ります。
      P-CSCF は、着信側の通過で作ったコンテキスト 2 も、200 が通るときに削除します。
```

- AS は UE 1 の BYE に自分のダイアログで応答してから、次のダイアログに自分の BYE を送ります。だから UE 1 への 200 と UE 2 への BYE は、どちらが先に来ることもあります。

---

## 通話を切る（13）

```ims-scene
id: bye
lead: BYE もダイアログごとに進み、P-CSCF は 200 が通るときに自分の側のコンテキストを削除します。
steps:
  - id: bye1
    title: UE 1 が BYE を送り、発信側の AS が 200 で応答する
    checkpoint: true
    only: [bye-ue1-p, bye-p-s1, bye-s-as1, bok-as-s1, bok-s-p1, bok-p-ue1]
    active: bye-ue1-p
    whole: true
    text: |
      BYE はダイアログの中の要求で、ルートセットに沿って発信側の AS まで進みます。
      AS は UE 1 の BYE に、自分のダイアログで応答します。
  - id: delete1
    title: P-CSCF がコンテキスト 1 を削除する
    checkpoint: true
    show: [del1, del1-ok]
    active: del1
    zoom: [ue1, agw, ue2, pcscf]
    text: |
      P-CSCF は 200 が通るときに削除します。BYE が断られることもあるので、応答を待ちます。
      この削除は SIP のメッセージには出ません。中継ノードの API を呼びます。
  - id: dialog2
    title: AS が次のダイアログに自分の BYE を送り、200 が返る
    only: [bye-as-s2, bye-s-as2, bok-as-s2, bok-s-as2]
    zoom: [icscf, hss, scscf, mmtel]
    active: bye-s-as2
    detail: []
    text: |
      ダイアログ 2 の BYE は、発信側の AS から S-CSCF を通って着信側の AS に届き、200 が同じ経路を戻ります。
      UE 1 への 200 と UE 2 への BYE は、どちらが先に来ることもあります。
  - id: dialog3
    title: BYE が UE 2 に届き、UE 2 が最後の 200 を返す
    checkpoint: true
    only: [bye-as-s3, bye-s-p3, bye-p-ue2, bok-ue2-p, bok-p-s3, bok-s-as3]
    active: bye-p-ue2
    detail: []
    whole: true
    text: 着信側の AS がダイアログ 3 で BYE を送り、最後の 200 は UE 2 から返ります。
  - id: delete2
    title: P-CSCF がコンテキスト 2 を削除する
    show: [del2, del2-ok]
    hide: [bye-as-s3, bye-s-p3, bye-p-ue2, bok-ue2-p]
    active: del2
    zoom: [ue1, agw, ue2, pcscf]
    text: 着信側の通過で作ったコンテキストも、200 が通るときに削除します。
```

| 見るもの | 見どころ |
| --- | --- |
| BYE | ダイアログの中の要求。ルートセットに沿って進む。 |
| BYE の Reason | `RELEASE_CAUSE;cause=1`。通話を終えた理由。 |
| BYE への 200 | ダイアログごとに相手が返す。最後は UE 2。 |
| P-CSCF の動き | 200 が通るときに、中継のコンテキストを削除する。 |

- P-CSCF が応答を待つのは、BYE が断られることもあるからです。
- コンテキストの削除は、SIP のメッセージには出ません。P-CSCF は中継ノードの API を呼びます。このプロジェクト独自の小さな HTTP API で、H.248 のような大きなプロトコルより中継ノードを読みやすくするためのものです。
- AS は UE 1 の BYE に自分のダイアログで応答し、次のダイアログに自分の BYE を送ります。だから UE 1 への 200 と UE 2 への BYE は、どちらが先に来ることもあります。

> 手順書 [13](../../../docs/guide/ja/call.md#13-ue-1-が切断するbye)。TS 24.229 5.1.5。IR.92 2.2.4。RFC 3261 15.1.1、15.1.2、12.2.2。

---

## 失敗の例

```ims-scene
id: failures
lead: 応答を作ったノードは、その応答を運ぶ最初のパケットの送信元で分かります。
steps:
  - id: busy
    title: 話し中なら UE 2 が 486 で断る
    checkpoint: true
    only: [r486-ue2-p]
    text: UE 2 を `-reject 486` 付きで起動すると、通話は 486 Busy Here で終わります。
  - id: unregistered
    title: 未登録なら LIA が 2003 を返す
    checkpoint: true
    only: [lir-u, lia-u]
    active: lia-u
    detail: [lir-u, lia-u]
    zoom: [icscf, hss, scscf, mmtel]
    text: 登録していない `tel:+12025550103` に発信します。未登録の利用者にも、MMTel AS を呼ぶ iFC があります。
  - id: select
    title: I-CSCF が S-CSCF を選ぶ
    checkpoint: true
    show: [inv-i-s-u]
    zoom: [icscf, hss, scscf, mmtel]
    text: 名前の代わりに能力が返ったので、I-CSCF は初回の登録と同じように S-CSCF を選びます。
  - id: profile
    title: S-CSCF がプロファイルを取る（SAR と SAA）
    only: [sar-u, saa-u]
    active: sar-u
    detail: [sar-u, saa-u]
    zoom: [icscf, hss, scscf, mmtel]
    text: 未登録の利用者のプロファイルを UNREGISTERED_USER の SAR で HSS から受け取ります。
  - id: as
    title: AS が INVITE をそのまま送り返す
    checkpoint: true
    only: [inv-s-as-u, inv-as-s-u]
    active: inv-as-s-u
    zoom: [icscf, hss, scscf, mmtel]
    text: 着信転送を設定していないので、AS は通話を受けません。
  - id: no-contact
    title: S-CSCF に送る先の登録が無い
    only: [s-480]
    focus: [scscf]
    zoom: [icscf, hss, scscf, mmtel]
    text: 着信者は登録していないので、S-CSCF は AS が送り返した INVITE を届けられません。どのサービスも通話を受けませんでした。
  - id: r480
    title: S-CSCF が 480 を返す
    checkpoint: true
    show: [r480-s-as]
    zoom: [icscf, hss, scscf, mmtel]
    text: 最初のパケットは S-CSCF から AS へ出ます。AS は受け取った応答を自分のダイアログにコピーするので、AS より先を探します。
```

| 場合 | この例の作り方 | 終わり方 | 返すノード |
| --- | --- | --- | --- |
| 話中 | UE 2 を `-reject 486` 付きで起動する。 | 486 Busy Here | UE 2 |
| 未登録 | `tel:+12025550103` に発信する。 | 480 Temporarily Unavailable | S-CSCF |
| 存在しない番号 | `tel:+12025550198` に発信する。 | 404 Not Found | S-CSCF |

- 未登録の利用者にも、MMTel AS を呼ぶ iFC があります。LIA は DIAMETER_UNREGISTERED_SERVICE（2003）になります。I-CSCF が選んだ S-CSCF は、AS が INVITE を送り返したところで 480 を返します。
- 存在しない番号には ENUM のレコードがありません。このプロジェクトには BGCF が無いので、S-CSCF が 404 で応答します。
- 応答を作ったノードは、その応答を運ぶ最初のパケットの送信元で分かります。AS は受け取った応答を自分のダイアログにコピーするので、AS より先を探します。
- 応答の前に発信者が切ると、UE 1 は CANCEL を送ります。CANCEL は INVITE と同じノードを 1 区間ずつ進み、各区間の INVITE は 487 Request Terminated で終わります。鳴っている間に着信側の利用者が切ると、UE 2 は 603 Decline で断ります。

> 手順書 [「発信する」](../../../docs/guide/ja/call.md#発信する)、[3](../../../docs/guide/ja/call.md#3-s-cscf-が番号を-sip-uri-に変える)、[5](../../../docs/guide/ja/call.md#5-i-cscf-が着信者の所在を-hss-に問い合わせるlir-と-lia)。TS 29.228 6.1.4.1。TS 24.229 5.4.3.3。

---

## 未登録の着信者への INVITE の全体の形

```ims-scene
id: unregistered
view: ladder
nodes: [icscf, hss, scscf, mmtel]
lead: 未登録の着信者にも MMTel AS を呼ぶ iFC があるので、INVITE は AS を通ってから、S-CSCF が 480 で終えます。
steps:
  - id: lookup
    title: LIA が能力を返し、I-CSCF が S-CSCF を選ぶ
    only: [lir-u, lia-u, inv-i-s-u, sar-u, saa-u]
    active: lia-u
    detail: [lia-u, saa-u]
    checkpoint: true
    text: |
      LIA は DIAMETER_UNREGISTERED_SERVICE（2003）です。I-CSCF は初回の登録と同じように S-CSCF を選びます。
      S-CSCF は UNREGISTERED_USER の SAR で、未登録の利用者のプロファイルを受け取ります。
  - id: refuse
    title: AS が送り返し、S-CSCF が 480 を返す
    show: [inv-s-as-u, inv-as-s-u, s-480, r480-s-as]
    active: r480-s-as
    detail: [s-480, r480-s-as]
    checkpoint: true
    text: |
      着信転送が無いので、AS は INVITE をそのまま送り返します。送る先の登録が無いので、S-CSCF が 480 を返します。
      480 を運ぶ最初のパケットは S-CSCF から AS へ出ます。AS はそれを自分のダイアログにコピーします。
```

- 同じ未登録の着信者でも、未登録の状態のサービス（session case が TERMINATING_UNREGISTERED の iFC）が無ければ、LIA は DIAMETER_ERROR_IDENTITY_NOT_REGISTERED になり、I-CSCF が 480 を返します。
- `deploy/compose` の試験用の加入者には、どれも未登録のときに MMTel AS を呼ぶ iFC があるので、この構成ではこのシーンの流れになります。

> 手順書 [5](../../../docs/guide/ja/call.md#5-i-cscf-が着信者の所在を-hss-に問い合わせるlir-と-lia)。TS 29.228 6.1.4.1。TS 24.229 5.4.3.3。

---

## 失敗の例（存在しない番号）

```ims-scene
id: unknown-number
lead: 番号の ENUM のレコードが無ければ、S-CSCF が 404 で応答します。
steps:
  - id: unknown
    title: 存在しない番号には ENUM のレコードが無い
    checkpoint: true
    only: [enum-q-x, enum-a-x]
    active: enum-a-x
    detail: [enum-q-x, enum-a-x]
    zoom: [scscf, dns, mmtel]
    text: '`tel:+12025550198` に発信します。この番号には ENUM のレコードがありません。'
  - id: no-uri
    title: S-CSCF は SIP URI に変えられない
    open: scscf
    only: [enum-a-x, sc-number, sc-norecord]
    active: sc-norecord
    focus: [scscf]
    text: ENUM の応答にレコードが無いので、Request-URI は tel URI のままです。
  - id: no-bgcf
    title: 電話網への出口も無い
    open: scscf
    show: [sc-nouri, sc-nobgcf]
    active: sc-nobgcf
    focus: [scscf]
    text: このプロジェクトには BGCF が無いので、電話網へ送ることもできません。
  - id: r404
    checkpoint: true
    title: S-CSCF が 404 で応答する
    show: [r404-s-as]
    text: 404 は AS の新しい INVITE への応答です。ここでも最初のパケットの送信元が S-CSCF です。
```

- 存在しない番号には ENUM のレコードがありません。このプロジェクトには BGCF が無いので、S-CSCF が 404 で応答します。

> 手順書 [3](../../../docs/guide/ja/call.md#3-s-cscf-が番号を-sip-uri-に変える)。TS 24.229 5.4.3.2。

---

## UE 1へ488が届く前に中継先を戻す

```ims-scene
id: rollback
view: ladder
nodes: [ue1, pcscf, agw]
basis: illustration
lead: re-INVITEのアンサーが成立する前に相手が488を返す。ここでは中継先を復旧できたので、P-CSCFはそのあとで488を渡す。
steps:
  - id: agreed
    title: 合意と中継先がAでそろう
    show: [rb-agreed]
    active: rb-agreed
    checkpoint: true
    text: 通話中のUE 1の受信ポートを、例としてA、Bと呼ぶ。
  - id: proposal
    title: UE 1が新しい受信ポートを提案する
    show: [rb-offer]
    text: Bはオファーの値で、合意も中継先もまだAのまま。
  - id: advance
    title: P-CSCFが送り先の変更を求める
    show: [rb-modify-b]
    text: この構成ではaccess側のターミネーションへのHTTP PUTがModifyに当たる。
  - id: offered
    title: 合意に先んじて中継先がBへ移る
    show: [rb-set-b]
    active: rb-set-b
    checkpoint: true
    text: UE 1がBを提案する。この実装のP-CSCFは、オファーを先へ送る前に中継先をBへ変える。
  - id: rejected
    title: アンサーの成立前に488がP-CSCFへ届く
    show: [rb-rejected]
    active: rb-rejected
    checkpoint: true
    text: 相手がBを断る。SIPの合意はAのままでも、access側のターミネーションはまだBへ送っている。
  - id: restore
    title: P-CSCFが元のポートへの復旧を求める
    show: [rb-modify-a]
    text: P-CSCFはダイアログの記録から合意済みのAを取り出し、Modifyで中継ノードへ指定する。
  - id: restored
    title: 中継ノードがAへの復旧を返す
    show: [rb-set-a]
    active: rb-set-a
    checkpoint: true
    text: HTTPの200応答で、access側のターミネーションの送り先がAへ戻ったことが分かる。
  - id: forwarded
    title: 復旧してからUE 1へ488を渡す
    show: [rb-forward]
    active: rb-forward
    checkpoint: true
    text: UE 1はBでの受信を終えられる。届く音声はすでにAへ戻っている。
```

図はP-CSCFのaccess側を追い、相手までの区間を省いている。信頼性のある暫定応答でアンサーが成立したあとでも、誤りの応答で両側のターミネーションを戻す。復旧に失敗すれば呼を解放する場合もある。Bookではプリコンディション、408、481、時間切れも扱う。

> Book: [メディアの再交渉が失敗したとき](../../../docs/book/ja/design-media-rollback.md). RFC 3261 14.1, RFC 6141 3.1.

---

[page-id: 20]

# 参照

コードの場所と、自分で動かす手順をまとめます。

---

[page-id: 21]

## コードの場所

| 手順 | 開くファイル | 判断する関数 |
| --- | --- | --- |
| 1、8 から 13。UE の発信、応答、音声 | `internal/ue/call.go`、`internal/ue/media.go` | `routeSet` が Route を、`Answer` が応答を決める |
| 2、7。P-CSCF の 2 回の通過と SDP の書き換え | `internal/pcscf/session.go` | `session` が `term` で向きを決め、`relaySDP` が SDP を書き換える |
| 3、6。S-CSCF の発信側と着信側 | `internal/scscf/session.go` | `session` が `orig` で立場を決め、`routeOriginating` が ENUM を、`routeTerminating` が Path を使う |
| 3、6。MMTel AS（routeing B2BUA） | `internal/mmtel/call.go` | `serve` が INVITE を受けて送り返す |
| 8 から 10。プリコンディション | `internal/precondition` | `a=curr` と `a=des` の表を持つ |
| 3。ENUM | `internal/sipdns/enum.go` | `ENUM` が NAPTR から SIP URI を作る |
| 5。LIR | `internal/icscf/session.go` | `session` が LIA で送り先を決める |
| 12。中継とラッチング | `internal/agw/relay.go` | `Add` がコンテキストを作る |
| ダイアログとルートセット | `internal/sip/dialog.go` | `NewUACDialog` がルートセットを作る |

> 本 [番号から相手の電話へ](../../../docs/book/ja/call.md) と [通話のトランザクション、ダイアログ、メディアの交渉](../../../docs/book/ja/call-signaling.md) が、これらの関数を抜き出して説明します。手順書 [「このプロジェクトで簡略化していること」](../../../docs/guide/ja/call.md#このプロジェクトで簡略化していること)

---

[page-id: 22]

## 自分で動かす場合

このデッキを読むのに、構成を動かす必要はありません。自分で動かしたい人のために、手順書の節を挙げます。

- 発信する手順と、話中、未登録、存在しない番号の試し方は [「発信する」](../../../docs/guide/ja/call.md#発信する) にあります。`captures/ue2-heard.wav` に、UE 2 が聞いた音声が残ります。
- キャプチャの表示フィルタ（`sip || diameter.cmd.code == 302 || dns.qry.type == 35 || rtp || rtcp`）と、Wireshark の VoIP Calls の使い方は [「キャプチャを開く」](../../../docs/guide/ja/call.md#キャプチャを開く) に、番号 1 から 13 のシーケンス図の全体は [「シーケンス」](../../../docs/guide/ja/call.md#シーケンス) にあります。
- ラボの電話から発信する手順は [ラボで IMS を見る「UE シミュレータを操作する」](../../../docs/guide/ja/lab.md#ue-シミュレータを操作する) に、UE を HTTP で操作する手順は [通話の「HTTP で UE を操作する」](../../../docs/guide/ja/call.md#http-で-ue-を操作する) にあります。
- 止めるときは [「後片付け」](../../../docs/guide/ja/call.md#後片付け) のコマンドを使います。
