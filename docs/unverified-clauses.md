# 確かめられなかった条項

条項番号を確かめられなかった記述の一覧です。手順書、コードのコメント、設定ファイル、設計の記録、調査の記録には、確かめた条項番号だけを書きます。条項を確かめられなかった記述は、そこでは仕様の番号だけを残し、この表に記録します。確かめたら、元の場所に条項番号を書き、この表から行を消します。


| 場所 | 記述 | 仕様 | 確かめること |
| --- | --- | --- | --- |
| `deploy/announcements/announcements.go` のパッケージのコメント | notice は特殊情報音（SIT）の上がっていく 3 つの音で、網の音声ガイダンスの前に流す。 | ITU-T E.180 | SIT の周波数と長さを定める条項の番号。 |
| `internal/ipsmgw/smsiwmsc.go` の `submitFailureCauses` と `refusalCause` | OFA の結果コードと SM-Enumerated-Delivery-Failure-Cause を、UE へ返す RP-ERROR の RP-Cause に対応づける表。 | TS 29.338 6.2.1.1、TS 24.011 Table 8.4 part 1 | この 2 つの対応を定める条項。MAP ではエラーの対応が決まっているはずなので、その箇所も探す。 |
| `docs/design/sms-interconnect.md` の「確かめること」、`docs/background/sms.md` の「失敗したときと、受信者が戻ったとき」 | TS 23.204 6.5a step 18 の、IP-SM-GW が HSS に申し込む 1 回限りの通知は、TS 29.328 の Sh-Subs-Notif で UE reachability for IP を One-Time-Notification 付きで申し込む手順にあたる。 | TS 23.204 6.5a、TS 29.328 6.1.3、7.6.17 | step 18 をこの手順で運ぶと書いた条項。TS 29.328 の CP-100033（IP-SM-GW UE reachability handling over Sh）の本文や、TS 23.204 のほかの版も見る。 |
| `internal/epc/api.go` の `SystemInformation` | UE はセルから網、トラッキングエリア、セルの識別子を知る。 | TS 36.331 の SystemInformationBlockType1 | SystemInformationBlockType1 を定める条項の番号。 |
| `internal/fivegc/api.go` の `SystemInformation` | UE は NR のセルから網、トラッキングエリア、セルの識別子を知る。 | TS 38.331 の SIB1 | SIB1 を定める条項の番号。 |
| `deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` の `transports` | SIP は UDP の 5060 番が必須。長いメッセージを TCP で送るかどうかは書かれていない。 | TTC JJ-90.30 第 13 版 4.1 | 4.1 の本文と、TCP の扱いを定める箇所。 |
| `deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` の `methods` | MESSAGE が網のあいだを通るか。 | TTC JJ-90.30 第 13 版 | MESSAGE の扱いを定める条項。 |
| `deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` の `option_tags` | 100rel は必須。プリコンディションは事業者のあいだで決める。 | TTC JJ-90.30 第 13 版 4.3.4.2、4.3.4.3 | 2 つの条項の本文。 |
| `deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` の `number_format` | 発信者番号は P-Asserted-Identity で運び、tel URI の PAI は 1 つだけにする。Request-URI の番号の形。 | TTC JJ-90.30 第 13 版 4.3.4.1 | 4.3.4.1 の本文と、Request-URI の番号の形を定める条項。 |
| `deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` の `codecs` | 網のあいだの offer に G.711 μ-law を必ず入れ、移動網どうしでは AMR も入れる。 | TTC JJ-90.30 第 13 版 4.3.5.1.4.1 | 4.3.5.1.4.1 の本文。 |
| `deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` の冒頭と `docs/guide/{en,ja}/interconnect.md` の TS 29.165、GSMA IR.95、TTC の節 | すべてのセッションに 180 秒から 300 秒のセッションタイマーを掛ける。 | TTC JJ-90.30 第 13 版 4.3.4.8 | 4.3.4.8 の本文。www.ttc.or.jp が 503 を返したので、これまでの値は docs/background/profiles.md の Internet Archive のコピーの記録による。 |
| `docs/guide/{en,ja}/interconnect.md` の TS 29.165、GSMA IR.95、TTC の節 | GSMA IR.95 が TS 29.165 をどう絞っているか。 | GSMA IR.95 | 本文を読む。www.gsma.com が 403 を返した。 |
| `docs/design/state-redundancy.md` の「名前と DNS」の DNS の問い合わせ | `internal/sipdns` は、1 秒で答えの無い問い合わせを送り直し、3 回まで試す。 | 特定していない | 送り直しの回数の根拠にする条項。 |
| `docs/background/mmtel-mrf.md` の「Ut/XCAP の最小の形」 | GAA を使わない網で Ut に TLS が要る場面。TS 24.623 は、GAA を使わない網で ETSI TS 183 038 が TLS を求める箇所に TS 33.310 Annex E の TLS の型を求めている。 | TS 24.623 5.2.3.1、ETSI TS 183 038、TS 33.310 Annex E | どの手順が TLS を求めるか。ETSI TS 183 038 の該当の条項の番号。 |
| `docs/background/k8s.md` の「各ノードが書くアドレスと設定」 | PCO に P-CSCF のアドレスを入れる。 | TS 24.229、TS 24.008 | PCO で P-CSCF のアドレスを渡す条項の番号と本文。 |
| `docs/background/oam.md` の「役割ごとの指標の案」 | 登録の試行、成功、失敗の 3 つの測定に「2 out of 3 approach」を当てている。3 つのうち 2 つがあれば残りが分かる、という意味だと読める。 | TS 32.409 4.1.1.1、4.1.1.2、4.1.1.3.1 | 「2 out of 3 approach」の定義の箇所。 |
| `docs/background/redundancy.md` の 6 章「P-CSCF の reg イベントの購読」 | P-CSCF は、UE の再登録の 200 のたびに reg イベントの購読を更新する形にでき、更新のタイマーを持たなくてよい。 | TS 24.229 5.2.3 | 5.2.3 の本文が、この更新の仕方を許すか。 |
| `docs/background/5gc.md` の 1 章「仕様が求めること」 | IMS の DNN の名前は、NG.113 の「IMS well-known APN/DNN」が定める。値は `ims`。 | GSMA NG.113 | NG.113 の該当する節の番号と、値が `ims` であること。 |
| `docs/background/5gc.md` の 3 章の表（UAA の S-CSCF の能力） | S-CSCF の能力は ImsSDM_Get で `GET /{imsUeId}/ims-data/location-data/scscf-capabilities` を呼んで得る。 | TS 29.562 | この操作を定める節の番号。 |
| `docs/background/5gc.md` の 3 章の表（LIR と LIA） | LIR に当たる操作は ImsUECM_Authorize で、S-CSCF の能力は ImsSDM_Get で得る。`GET /{imsUeId}/ims-data/location-data/server-name` もある。 | TS 29.562 | 着信のときに何を送るかを定める節の番号。 |
| `docs/background/5gc.md` の 3 章の表（SAA の User-Data） | プロファイルは ImsSDM_Get で `GET /{imsUeId}/ims-data/profile-data` を呼んで得る。 | TS 29.562 | この操作を定める節の番号。 |
| `docs/background/5gc.md` の 3 章の表（PPR と PPA） | プロファイルの変更の通知は ImsSDM_Notification で、S-CSCF が申し込みで渡した URI への POST で届く。 | TS 29.562 | 申し込みと通知を定める節の番号。 |
| `docs/background/5gc.md` の 3 章の表（Sh の UDR と PUR） | リポジトリのデータの取得は `GET /{imsUeId}/repository-data/{serviceIndication}`、更新は同じリソースへの PUT。 | TS 29.562 | これらの操作を定める節の番号。 |
| `docs/background/5gc.md` の 7 章「`internal/sdp` の EVS の扱い」 | answer の `br` と `bw` を、offer と自分の構成の共通部分にすると、NG.114 の answer の選び方の表と一致する。 | GSMA NG.114 3.2.2.3 の Table 10 | 表の組み合わせと、この操作が一致するか。 |
| `docs/background/5gc.md` の 7 章「このプロジェクトの EVS の方針」 | 端末が最初の answer に `evs-mode-switch=1` を書いてよいかについて、NG.114 が何か決めているか。 | GSMA NG.114 の EVS の SDP の節 | 該当する条項の番号と本文。 |
| `docs/background/cloud.md` の 1 章「開けるのは 2 つだけ」 | NAT 越しの IPsec には UDP のカプセル化が要り、その手順が TS 33.203 と TS 24.229 にある。 | TS 33.203、TS 24.229 | UDP のカプセル化を定める条項の番号。 |
| `docs/background/cloud.md` の 3 章「キープアライブと、NAT とロードバランサーの寿命」 | TS 24.229 に、UE と P-CSCF が NAT を越えるための付録がある。 | TS 24.229 の NAT 越えの付録 | 付録の番号と、UE と P-CSCF の手順。 |
| `docs/background/cloud.md` の 5 章「インターネットから引く名前」 | 3GPP は、PCO や DHCP で P-CSCF を見つける方法を定めている。 | TS 24.229 の P-CSCF の見つけ方 | 該当する条項の番号。 |
| `cmd/ims/main.go` の `startMediaController` の `SIMPLIFIED:` と、`internal/h248/README.md`、`README.ja.md` の同じ行 | 止まるノードは、サービスを外れることを ServiceChange で相手に伝えない。実網のコントローラとゲートウェイは、Graceful か Forced の ServiceChange で伝える。 | H.248.1 (05/2002) | 止まる側が ServiceChange を送ることを定める条項の番号と、そのとき使う Method。`internal/h248/servicechange.go` は Graceful と Forced を持っているが、どの条項がこの場面を定めるかは読んでいない。 |
| `cmd/ue/xcap.go` の `userAgent` と `internal/ue/headers.go` の `UserAgent` の `SIMPLIFIED:`、`docs/guide/{en,ja}/mmtel.md` と `docs/guide/{en,ja}/volte.md` の同じ行 | IR.92 2.6 は、User-Agent の値を GSMA PRD RCC.07 の規則で作るよう求めている。 | GSMA RCC.07 | User-Agent の形を定める RCC.07 の条項の番号と本文。これまでは C.4.1 と書いていたが、本文は読んでいない。www.gsma.com が 403 を返した。 |
| `internal/scscf/scscf.go` の `answerQuery` | Contact の無い REGISTER（バインディングの取得）に、S-CSCF は SAR も NOTIFY も第三者 REGISTER も送らず、200 に今の Contact を入れて返す。登録していない利用者には Contact の無い 200 を返す。 | TS 24.229 5.4.1.2.2、TS 29.228 | 5.4.1.2.2 は Contact の無い REGISTER の手順を書いていない。TS 24.229 5.1.1.4.1 は、UE の取得を「再登録と同じ手順から Contact を除いたもの」と書くので、S-CSCF が再登録として SAR を送る定めが TS 29.228 にあるかを調べる。 |
| `internal/ue/media.go` の `SetStream` | telephone-event が合意から外れたら、送信待ちの数字を捨て、送信途中のイベントを残りのレポートを送らずに終える。イベントは合意した形式でだけ送る。 | RFC 4733 | イベントを合意した形式でだけ送ることを定める条項と、送信途中のイベントを打ち切るときの扱い。 |
| `internal/pcscf/session.go` の `forwardACK` と `answerInRequest`、`docs/guide/{en,ja}/call.md` の「オファーを求める re-INVITE」の節 | ACK には応答を返せない。 | RFC 3261 | ACK に応答を返さないことを定める条項の番号。17 の冒頭は、2xx への ACK が INVITE のトランザクションに入らないことだけを書いている。これまでは 17 と書いていたが、本文にその定めは見つからなかった。 |
| `docs/design/subscriber-trace.md` の「XML のスキーマ」、`docs/background/oam.md` の「確かめられなかったこと」 | TS 32.423 の `traceData.xsd` の `restriction base=" hexBinary"` の先頭の空白を、XML Schema の処理系が取り除くべきか。libxml2 2.9.14 は取り除かずに読み込みに失敗し、JDK 21 の検査器は読み込める。 | W3C XML Schema Part 2（QName の whiteSpace）、TS 32.423 V20.1.0 A.2.2 | QName の whiteSpace が collapse に固定されていることを定める節。`www.w3.org` がプロキシに断られた（403）。 |
| `docs/design/subscriber-trace.md` の「標準が中身を決めていないこと」 | TS 32.423 の 4.7 と 4.8（S-CSCF と P-CSCF の記録の中身）が Void になった経緯。 | TS 32.423 V20.1.0 Annex I | Void にした CR の番号と理由。Annex I の CR 0044（Correcting the Identification of IMS Subscriber Tracing）などの本文を読む。 |
| `docs/design/subscriber-trace.md` の「記録の深さ」、`docs/background/oam.md` の「トレース」 | TS 32.422 5.3 の 9 つの深さの値と、TS 28.623 の 6 つの値（`VENDORMINIMUM` など）がどう対応するか。この実装は 5.3 の名前を使う。 | TS 32.422 V20.3.0 5.3、TS 28.623 V20.3.0 | 両者を対応づける条項。 |
| `docs/design/subscriber-trace.md` の「読んだ仕様」 | TS 32.441、TS 32.442、TS 32.446 は V19.0.0 より新しい版が書庫に無く、TS 32.443 は V9.1.0 で止まっている。 | TS 32.441、TS 32.442、TS 32.443、TS 32.446 | 3GPP の仕様の状態の一覧で、取り下げや凍結の印があるか。書庫の一覧しか見ていない。 |
| `docs/design/subscriber-trace.md` の「XML のスキーマ」と「製品の向きに関わる決定」 | ETSI の著作権の表示の例外（規格の実装と適合に要る抜き出しを、製品やその文書に組み込んでよい）が、公開のリポジトリにスキーマを置いて配ることまで含むか。 | ETSI TS 132 423 V19.6.0 の Copyright Notification | 確かめるには、3GPP の著作権の申請書で ETSI の法務に尋ねることになる。このプロジェクトは尋ねず、例外に頼らずに、スキーマをリポジトリに入れない。 |
| `docs/design/subscriber-trace.md` の「Service Level Tracing を作らない理由」、`docs/background/oam.md` の「トレース」と「確かめられなかったこと」 | TS 32.422 4.1.2.9.2 が書く、S-CSCF から I-CSCF、I-CSCF から P-CSCF への 200 OK でのトレースの引数の受け渡しを、SIP のどのヘッダで運ぶか。 | TS 32.422 V20.3.0 4.1.2.9.2、TS 24.229 V20.1.0 | TS 24.229 の本文の文字の検索では見つからなかった。運ぶ手段が定められているか。 |
| `internal/trace/recorder/recorder.go` の `Recorder.sessionsOf`、`docs/design/subscriber-trace.md` の「記録の始めと終わり」 | 管理からの起動で対象にした Public User Identity のトレースを、その識別子の暗黙の登録の集合のほかの識別子に広げない。役割がその要求に使う識別子だけを対象と比べる（`SIMPLIFIED:`）。簡略化の元になる条項を書いていない。 | TS 32.421 V19.4.0、TS 32.422 V20.3.0、TS 28.622 V20.4.0 4.4.1 | 対象の型 `PUBLIC_ID` のトレースが、暗黙の登録の集合のほかの識別子を含むかを定める条項があるか。TS 32.421 と TS 32.422 の本文には "implicit" の語で探しても、該当する記述が無かった。 |
| `docs/design/subscriber-trace.md` の「記録の始めと終わり」と「指示と記録の置き場所」 | 管理からの起動で、S-CSCF と P-CSCF が記録を始める時点と、Trace Recording Session Reference を割り当てること。管理からの起動での記録の開始と終了を網の部分ごとに書く TS 32.422 4.2.2 と 4.2.4 に IMS の節が無く（4.2.2.4 と 4.2.4.4 は Void）、TS 32.422 5.1 の IMS の行と、TS 32.421 5.3.2 の一般の要件に頼っている。 | TS 32.422 V20.3.0 4.2.1、4.2.2、4.2.4、5.1、TS 32.421 V19.4.0 5.3.2 | IMS の NE について、記録の開始と Trace Recording Session Reference の割り当てを定める条項があるか。 |
