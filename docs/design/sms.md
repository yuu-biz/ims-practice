# SMS

この記録は SMS over IP をどの役割で運ぶかの設計です。調査の記録は [sms.md](../background/sms.md) にあります。

## 選んだこと

- SMS は `ims` コマンドの役割 `ipsmgw`（IP-SM-GW）と `sc`（SC）で運びます。
- IP-SM-GW は Go のインタフェースを通して SC を呼びます。この境界の後ろの実装を差し替えられます。網では SGd の Diameter のクライアント、サービスセンタのノードを置かない構成ではプロセスの中のスタブです。
- S-CSCF が iFC で IP-SM-GW を呼び出します。

| 主題 | 作り |
| --- | --- |
| IP-SM-GW の置き場所 | `ims` コマンドの役割 `ipsmgw` にします。AS の URI は DNS で引くので、複数台で動かせます。 |
| SC | `ims` コマンドの役割 `sc` にします。`internal/smsc` を動かし、S6c で HSS と、SGd で IP-SM-GW とやり取りします。TS 23.040 4.1 が SMS-SC、SMS-IWMSC、SMS-GMSC を 1 つのノードにまとめてよいとするので、この役割はその 3 つを兼ねます。プロセスの中のスタブ（`internal/sc`）は、どの構成も使わず、IMS を 1 つのプロセスで動かす試験だけが使います。網間接続の構成（`deploy/interconnect`）では、各網の SC が番号の範囲で相手網を見つけ、DEA を通して相手網の HSS と IP-SM-GW に S6c と SGd で届けます（[網をまたぐ SMS](sms-interconnect.md)）。 |
| SC との境界 | IP-SM-GW は Go のインタフェースを通して SC を呼びます。この境界の後ろに、SGd の Diameter のクライアント（`internal/ipsmgw/smsiwmsc.go`）か、プロセスの中のスタブ（`internal/sc`）を置きます。どちらにするかは、Diameter の相手に種別 `sc` があるかどうかで決めます。設定の項目を増やさず、相手が無ければスタブという形にしました。 |
| MT の送り先 | IP-SM-GW は MESSAGE を網の入口の I-CSCF へ送ります。I-CSCF が LIR で S-CSCF を探すので、通話の着信と同じ流れになります。 |
| 受信者の決め方 | SC は TP-DA の番号について HSS に SRR を送ります。スタブは代わりに Sh の UDR で IMPU を引き、SRI-for-SM の代わりであることを `SIMPLIFIED:` に書きます。 |
| iFC の範囲 | Priority、CNF と DNF、ConditionNegated、SPT の Method、SIPHeader、SessionCase、RequestURI、DefaultHandling、ServiceInfo、第三者 REGISTER に対応します。SessionCase は、未登録の利用者の場合を含めて扱います。SessionDescription と RegistrationType は作らず、`SIMPLIFIED:` に書きます。 |
| ODI の状態 | ODI はランダムな ID にし、続きの評価に要る状態を S-CSCF の `Store` に期限付きで置きます。 |
| IP-SM-GW の状態 | 配達の途中の状態を `Store` の後ろに置きます。どの台が delivery report を受けても処理できます。外部の保存先は [state-redundancy.md](state-redundancy.md) にあります。 |
| 着信側の iFC | 着信側（SessionCase が 1）の MESSAGE を拾う iFC は入れません。IP-SM-GW が出した MESSAGE が IP-SM-GW に戻るためです（TS 23.218 5.2.3 NOTE 5）。ほかの網からの短メッセージは、SGd で IP-SM-GW に届きます（[網をまたぐ SMS](sms-interconnect.md)）。 |
| HSS への登録 | IP-SM-GW は第三者 REGISTER を受けると、Sh の PUR で HSS に自分のアドレスを登録します。MAP は使いません。 |
| また受け取れるという知らせ | IP-SM-GW は、UE にまた届くようになったこととメモリに空きができたことを、S6c の Ready-For-SM で HSS に知らせます。MAP-READY-FOR-SM の代わりにこのプロジェクトが決めたコマンドで、作りは「IP-SM-GW から HSS への Ready-For-SM」にあります。 |
| HSS の S6c | HSS は SMS の中心の機能（SMS-GMSC と SMS-IWMSC）と S6c で話します。利用者に IP-SM-GW が登録されていれば SRR をその IP-SM-GW に回し、いなければ自分で答えます。IP-SM-GW の RDR で message waiting data を書き換え、利用者が受け取れるようになったら ALR で知らせます。SMS-GMSC の RDR には答えますが、中身は無視します。自網の realm（`epc.` の realm を含む）の要求だけを処理し、ほかの網の SC には、設定の `service_centres` の名前と realm で、DEA が開いた接続を通して ALR を送ります。 |
| 文字の符号化 | GSM 7 ビットの既定アルファベットと UCS2 に対応します。連結 SMS（UDH）は作らず、`SIMPLIFIED:` に書きます。 |
| 有効期間 | SMS-SUBMIT の TP-VPF は「なし」と相対形式を読み書きします（TS 23.040 9.2.3.3、9.2.3.12.1）。SC は、相対形式の TP-VP があればその期間、無ければ既定の 72 時間（`internal/smsc` の `defaultValidityPeriod`）だけショートメッセージを預かります。絶対形式と拡張形式は断り、`SIMPLIFIED:` に書きます。 |

## SC の役割の作り

SC を独立した役割にするにあたって決めたことです。

| 主題 | 作り | 根拠 |
| --- | --- | --- |
| 接続を開く側 | SC が待ち受け、IP-SM-GW が開きます。serving node は、UE が出したショートメッセージを持ち込む側でもあるためです。SC は TFR を、その IP-SM-GW が開いた接続で返します。 | TS 29.338 6.3.1.1 と 6.3.1.2。 |
| OFR の宛先 | Destination-Realm だけを入れ、Destination-Host は入れません。SC が複数台あるとき、どの台が答えてもよいためです。 | TS 29.338 6.3.1.1 が、SC のアドレスから SMS-IWMSC の名前を引けない serving node に realm だけを入れさせます。 |
| OFA から UE への原因 | 結果コードと SM-Enumerated-Delivery-Failure-Cause を、同じことを表す TS 24.011 Table 8.4 part 1 の RP-Cause に対応づけます。TP-FCS は OFA の SMS-SUBMIT-REPORT にあるので、そのまま UE へ渡します。この対応を決める条項は見つかっていません（[unverified-clauses.md](../unverified-clauses.md)）。 | TS 29.338 6.2.1.1、6.2.1.3。TS 24.011 Table 8.4 part 1。 |
| TFA を待つ時間 | IP-SM-GW が TFA を返すまでの時間（`ipsmgw.DefaultOutcomeWait`、66 秒）より長くします。待つ時間の定数を IP-SM-GW の側に置き、SC の役割がそれを読みます。2 つの値がずれないようにするためです。 | TS 23.204 6.5a NOTE 1 が、足りなければ SMS-GMSC のタイマーを延ばすとします。 |
| 再送の間隔 | 設定の `sc.retry_delays` で決めます。Compose の構成では 1 時間にしました。預かったショートメッセージを動かすのが HSS の知らせであることを、手順書とキャプチャで見せるためです。再送は、HSS が送った知らせが SC に届かなかったときの備えです。HSS の UNRI が立っているあいだは、再送の SRR にも DIAMETER_ERROR_ABSENT_USER が返ります。そのため、UE が戻ったという IP-SM-GW の知らせの代わりにはなりません。 | TS 23.040 3.2.7 NOTE 5 が、この自発的な再送を運用者に任せます。TS 29.338 5.2.1.3 が、到達しないと印の付いたノードを SRA から外させます。 |
| 状態の置き場所 | 預かったショートメッセージと配達の途中を `Store` の後ろに置きます（`internal/kvstore/smscstore`）。どの台でも受け取れ、どの台でも配達できます。止まった台が持っていた宛先は、その期限が切れたあとに別の台が引き取ります。 | － |
| 配達の始め方 | 期限の来た宛先を探す回（`ProcessDue`）は、宛先ごとに配達を始め、その終わりを待たずに戻ります。IP-SM-GW への TFR は、UE の delivery report が来るか、その待ち時間が切れるまで答えが返らず、1 回で 1 分を超えることがあります。回が配達の終わりを待つと、そのあいだ、この台は再送の時刻が来た宛先も、有効期間が切れた宛先も、リースの切れた宛先も、ほかの台が通知を受けた宛先も引き取れません。1 台が同時に配達する宛先の数には上限（`Config.Deliveries`、既定は 100）を設けます。OFR と ALR が始める配達も、同じ上限に数えます。上限を超えた宛先は、期限が来たまま保存先に残り、ほかの台か、配達が 1 つ終わったあとのこの台が引き取ります。台が止まるときは、始めた配達がリースを返すまで待ちます。 | TS 23.040 6.2 が、1 つの MS への SMS-DELIVER を同時に 1 つに限ります。宛先ごとのリースがこれを守るので、配達を並べても変わりません。 |
| 配達の成功の報告 | IP-SM-GW が、TFR を配り終えるたびに、SM-Delivery-Cause が SUCCESSFUL_TRANSFER の RDR を HSS に送ります。結果は IP-SM-GW-SM-Delivery-Outcome に入れます。HSS はそれで印を落とし、SC のアドレスを MWD から消し、残っているサービスセンタに知らせます。UE が送ったメモリの空きの知らせ（RP-SMMA）が失われると、MCEF は立ったままになり、あとで UE が届かなくなって戻っても、登録では知らせが出ません。再送で届いたときのこの報告が、MCEF を落とします。SC への SRA は、HSS に尋ねない IP-SM-GW の答えなので MWD-Status が入らず、SC は印を知りません。IP-SM-GW も HSS の印を知らないので、毎回送ります。SC は、MWD-Status に MNRF、MCEF、MNRG のどれかが見えたときに成功を報告する作りをそのまま持ちますが、この網ではその MWD-Status が届きません。 | TS 23.204 6.5 の手順 7 が、IP-SM-GW に配達の報告を送らせます。5.3.2 が、HSS が SMS-GMSC の代わりに IP-SM-GW から報告を受けるとします。TS 23.040 3.2.6 の 2g と 2h が、MCEF が立っているときの成功の報告で HSS がすることを定めます。TS 23.040 10.1 の operation 3 が、SMS-GMSC の報告の条件です。 |
| 配達の失敗の報告 | IP-SM-GW が、TFA を書き終えたあとで、失敗も RDR で HSS に報告します。不在（480 と、SMS over IP の連絡先が無いこと）は ABSENT_USER、メモリ不足は UE_MEMORY_CAPACITY_EXCEEDED です。IMS が知らない利用者（404、604）も ABSENT_USER で報告し、自分の UNRI を立てます。SM-Delivery-Cause にはこの 3 つの値しかなく、TS 23.040 は unidentified subscriber を不在の理由の 1 つにしているためです。経路の問い合わせに答えたあと TFR の前に利用者の登録が終わったときは、MT Correlation ID が知っていた利用者を指すので、DIAMETER_ERROR_USER_UNKNOWN ではなく DIAMETER_ERROR_ABSENT_USER で答え、ID と一緒に保存先に置いた問い合わせの MSISDN で不在を報告します（TS 29.338 6.2.2.2）。購読が残っていないので、自分の UNRI は立てません。次の登録の PUR が HSS への知らせになるためです。報告は 1 回だけ送ります。HSS に届かなければ MWD に SC は入らず、ショートメッセージは SC の再送を待ちます。不在を報告して答えを受けたら、IP-SM-GW は自分の UNRI を読み直します。TFA から答えまでのあいだに UE が戻ると、その要求が印を取って Ready-For-SM を送りますが、HSS の MWD にはまだ SC が無く、あとから着いた報告が HSS の UNRI を立てるためです。印が無くなっていれば、UE_PRESENT の Ready-For-SM をもう一度送ります。読むだけの `NotReachable` を保存先に追加したのはこのためです。重なって送っても、SC への知らせが 1 回増えるだけです。話中、プロトコルの誤り、System Failure は報告しません。HSS の印を知らないので、成功と同じく毎回送ります。SC も SMS-GMSC として今までどおり失敗を報告しますが、HSS は中身を無視します（「HSS の S6c の作り」の「SMS-GMSC の RDR」）。`Absent-User-Diagnostic-SM` は入れず、HSS は UNRR を持ちません。`SIMPLIFIED:` に書いています。 | TS 23.204 6.5a の手順 17 と 19、5.3.2。TS 29.338 5.2.3.3 が、IP-SM-GW に報告する条件を定めます。5.3.3.19 が SM-Delivery-Cause の値です。TS 23.040 3.3.2 の Table 1 が、unidentified subscriber を absent subscriber の理由に挙げます。TS 29.338 Table 5.2.3.1-1 が、Absent User Diagnostic を「あれば」入れるとします。 |
| 送り直された OFR | 見分けません。IP-SM-GW は、SC の台が時間内に答えないと、T フラグを立てた同じ OFR をほかの台へ送ります。最初の台が遅れて受け取っていれば、2 つの台がどちらもショートメッセージを預かり、受信者には 2 通届きます。見分けるには、受けた要求の Origin-Host と End-to-End Identifier を全台が共有する保存先に置き、最初の要求が送り直しより遅れて着いたときにも見つけなければなりません。IP-SM-GW が TFR の送り直しを見分けないのと同じ扱いにし、`SIMPLIFIED:` に書きます。 | RFC 6733 3 の End-to-End Identifier と Appendix C。Appendix C は、T フラグで重複を探すサーバーに、最初の要求があとから着いた場合も見つけさせます。 |
| 保守用の API | 置きます。保守用の待ち受けは `/metrics` と保守用の API を出し、OAM の一覧にも SC のノードを載せます。運用から外すときは、HSS と同じく Diameter の待ち受けを閉じ、serving node の接続に DPR を送ります。OFR は Destination-Host を持たないので DIAMETER_TOO_BUSY では断れず、OFA の失敗の原因はショートメッセージそのものを断るためです。詳しくは [state-redundancy.md](state-redundancy.md) の「SC のドレインで何を返すか」にあります。 | TS 29.338 V19.3.0 6.2.1.1、6.3.1.1。RFC 6733 5.4、7.1.3。 |

## HSS の S6c の作り

標準の経路では、SC は配送のたびに HSS へ SRR を送り、届かなかったときは RDR を送ります。HSS は、宛先が受け取れるようになったら ALR で SC に知らせます。この 3 つを HSS に入れるにあたって決めたことです。

| 主題 | 作り | 根拠 |
| --- | --- | --- |
| serving node の返し方 | 利用者に IP-SM-GW が登録されていれば、HSS は Diameter のプロキシとして SRR をその IP-SM-GW に回し、IP-SM-GW が自分のアドレスと MT Correlation ID で答えます。Route-Record に問い合わせが来た相手を追加し、End-to-End Identifier はそのまま、答えでは Hop-by-Hop Identifier を戻します。自分の名前が Route-Record にあれば DIAMETER_LOOP_DETECTED で答えます。IP-SM-GW から来た SRR は回さず、自分で答えます。登録した台がこの HSS の台につながっていないか DIAMETER_TOO_BUSY で答えたときは、つながっている同じ realm の、CER で Sh と S6c の両方を示した台に回します。IP-SM-GW の状態は台のあいだで共有しているので、どの台も答えられます。どれも受けなければ DIAMETER_UNABLE_TO_DELIVER で答えます。UNRI が立っているか、IP-SM-GW が登録されていなければ、自分で DIAMETER_ERROR_ABSENT_USER を返します。 | TS 29.338 5.3.1.1.3 が回させます（shall）。TS 23.204 6.4 の手順 3a と NOTE 1、5.3.2。RFC 6733 6.1.3、6.1.9、6.2.2、7.1.3。IP-SM-GW が HSS に尋ねずに答えることは、[網をまたぐ SMS](sms-interconnect.md) の「HSS が SRR を IP-SM-GW に回す」にあります。 |
| IP-SM-GW の Diameter 名の入手 | PUR の Origin-Host と Origin-Realm から覚えます。Sh-Data の中には Diameter 名の要素がありません。覚えるのは、IP-SM-GW が S6c に対応していると示したときだけです。 | TS 29.328 6.1.2.1 step 4b。Annex D の tSMSRegistrationInfo は IP-SM-GW-Number、SCAddress、SBI と S6c の対応の表示だけを持ちます。 |
| ALR の宛先 | 設定の `hss.service_centres` で、Service Centre のアドレス（E.164）ごとに `hosts`（台ごとの Diameter 名の一覧）と `realm` を持ちます。DNS は使いません。このリポジトリのノードの解決は設定で統一されているためです。`hosts` のそれぞれは、SC の台が CER の Origin-Host に入れる名前と同じでなければなりません。HSS はその名前で接続を探すためです。同じアドレスを 2 回書いた設定と、`hosts` が空か空の名前を含む設定は、読み込みのときに断ります。台が複数あるときの送り方は「名指しした台が使えないとき」にあります。 | TS 29.338 5.3.1.2 は、HSS が message waiting data に SMS-SC の名前とドメイン名を持つなら、Destination-Host と Destination-Realm を入れるとします。 |
| message waiting data の置き場所 | 加入者のレコードの中に、SC のアドレスの一覧と UNRI、MCEF を置きます。全加入者を走査する処理は入れません。 | TS 23.040 3.2.6 が MWD、UNRI、MCEF を定めます。 |
| 知らせる引き金 | 4 つあります。IP-SM-GW が PUR で登録したとき、UE がまた届くようになった知らせ、メモリに空きができた知らせ、短メッセージが届いたという報告です。登録のときは UNRI を落とし、MWD が空でなく MCEF も落ちていれば ALR を送ります。MCEF が立っている間は送りません。あとの 2 つは「Sh の PUR の拡張」にあります。 | TS 23.040 3.2.6 の 2c。TS 23.204 6.5b step 2。 |
| SRA の MWD-Status | HSS が自分で答える成功の SRA に入れ、SRR を送った SC のアドレスが MWD にあるかどうかと、MCEF が立っているかどうかを示します。どちらでもないときは入れません。MWD-Status の無い SRA は、SC から見て「アドレスは MWD に無く、印も立っていない」と同じだからです。示す印は MCEF だけです。この HSS は MNRF と MNRG の代わりに UNRI を持ち、UNRI が立っている間は serving node を返さないので、成功の SRA が UNRI と重なることはありません。Table 5.3.3.8/1 にも UNRI のビットはありません。 HSS が自分で成功を答えるのは、IP-SM-GW から来た SRR だけです。SMS-GMSC に返る SRA は IP-SM-GW の答えで、MWD-Status は入りません。 | TS 29.338 Table 5.2.1.1-2 が、MWD Status を必要なときに送るとします。5.3.3.8 がビットを定めます。 |
| UNRI の扱い | 立っている間、HSS は SRA に serving node を入れません。IP-SM-GW が登録されたままでも入れません。5.2.1.3 が、到達しないと印の付いたノードを外すと定めているためです。登録のとき、届くようになった知らせとメモリの知らせ、短メッセージが届いたときに落とします。 | TS 29.338 5.2.1.3。TS 23.040 3.2.6 が UNRI を、MWD に不在を理由とする項目がある間 TRUE と定めます。 |
| 不在の SRA の User-Name | HSS が自分で DIAMETER_ERROR_ABSENT_USER を返すとき、問い合わせが IP-SM-GW から来たもので、届いた時点で UNRI が立っていなければ、User-Name に IMSI を入れます。この IMSI は、利用者が CS と PS では不在でも、IMS で届かないとは記録されていないことを IP-SM-GW に伝えます。CS と PS のドメインを扱う HSS は、この不在で MNRF か MNRG を立て、UNRI は IP-SM-GW の報告でしか変えません。この HSS は MNRF と MNRG の代わりに UNRI を立てるので、IMSI を入れるかどうかを、その問い合わせ自身が立てた UNRI では決めません。そのため、Single-Attempt-Delivery が付いていてもいなくても、答えは同じです。それより前の問い合わせが UNRI を立てていると IMSI は入らず、MNRF と MNRG を UNRI と分けて持つ HSS とは違う答えになります。この違いは、`internal/hss/s6c.go` の `SIMPLIFIED:` と、SMS の手順書の簡略化の表に書きました。IP-SM-GW から来たかどうかは、RDR と同じく、送ってきた相手（CER の Origin-Host）で見分けます。IP-SM-GW とみなすのは、利用者が登録している IP-SM-GW と、この HSS の台につながっている同じ realm の、CER で Sh と S6c の両方を示した台です。HSS が SRR を回したあとで UE が登録を外すと、IP-SM-GW は IMSI を持たないまま、登録が外れた利用者について HSS に尋ねるためです。SMS-GMSC への不在の答えには IMSI を入れません。 | TS 29.338 Table 5.2.1.1-2 が、UNRI が立っていないとき、HSS から IP-SM-GW への Absent User の答えに IMSI を求めます。TS 29.002 V19.1.0 17.7.7 の AbsentSubscriberSM-Param のコメントが、その IMSI を、CS と PS では不在だが IMS では不在でないことを示すものとしています。TS 29.338 5.2.1.3 が、不在のときに MWD と MNRF/MNRG を更新させます。 |
| SMS-GMSC の RDR | IP-SM-GW-SM-Delivery-Outcome のある報告、つまり IP-SM-GW を通った配達の報告なら、利用者を知っていれば成功で答え、MWD も印も変えません。MME か SMSF だけを通った配達の報告には、代わりに報告する IP-SM-GW がいないので、今までどおり従います。知らない利用者には DIAMETER_ERROR_USER_UNKNOWN で答えます。どちらの報告かは、RDR の Origin-Host ではなく、RDR を送ってきた相手（CER の Origin-Host）で見分けます。IP-SM-GW の報告とみなすのは、利用者が登録している IP-SM-GW と、この HSS の台につながっている同じ realm の、CER で Sh と S6c の両方を示した台です。SMS over IP の連絡先が無くなって IP-SM-GW が登録を外した利用者にも、IP-SM-GW は TFR に答えて報告するためです。送ってきた相手で見分けられるのは、IP-SM-GW が HSS に直接つながっているからです。あいだに Diameter のエージェントがあれば、相手はエージェントになります。この網では、IP-SM-GW と HSS は同じ網にあり、あいだに DEA を置きません。 | TS 23.204 6.5 の手順 8、6.5a の手順 19 が、HSS に中身を無視させます。5.3.2 が、HSS が SMS-GMSC の代わりに IP-SM-GW から報告を受けるとします。TS 29.338 5.2.3.4 が、答えの結果を定めます。RFC 6733 6.7.1。 |
| MCEF の落とし方 | メモリに空きができた知らせ（2f）と、短メッセージが届いたという報告（SM-Delivery-Cause が SUCCESSFUL_TRANSFER の RDR）で落とします。届いた以上、UE にメモリがあり到達もするためです。報告のときは、残っている SC に ALR を送ります。MCEF が立っていなかったときも送ります。UE が届く状態にあると分かったので、IP-SM-GW が届くようになったと知らせたとき（2c）と同じ扱いにするためです。3.2.6 には IP-SM-GW 経由の配送が成功したときの項目が無いので、MSC 経由（2g）と SGSN 経由（2h）に従います。 | TS 23.040 3.2.6 の 2f、2g と 2h。TS 29.338 5.2.3.1 が、成功の報告もこの手順で送ると定めます。 |
| 知らせたあと | ALA が返った SC のアドレスを MWD から消します。返らなかったものは残し、次に利用者が戻ったときにもう一度知らせます。設定に Diameter 名が無い SC のアドレスは、通知が決して届かないので消します。 | TS 23.040 3.2.6 の 2c。TS 29.338 5.2.2.2 は、繰り返しの回数と間隔を運用者に任せ、通知が続けて失敗するならアドレスを消すとします。 |
| ALR を送る経路 | SC は HSS に Diameter の接続を張る側なので、その接続を使って送り返します。HSS が S-CSCF へ RTR を送るのと同じ仕組みです。 | － |
| 競合の防ぎ方 | MWD を変えるときは加入者のロックを取り、ロックの下で読み直してから書きます。SRR で serving node が無いと分かったときも、ロックの下でもう一度判断します。 | － |

## IP-SM-GW から HSS への Ready-For-SM

UE にまたショートメッセージが届くようになったことと、UE のメモリに空きができたことは、IP-SM-GW から HSS へ知らせます。標準でこの 2 つを運ぶのは、J インタフェースの MAP-READY-FOR-SM だけです。S6c にも Sh にも、Diameter でこれを運ぶ手順はありません。調べた条項は、[調査の記録](../background/sms.md)の「UE がまた受け取れることを、IP-SM-GW が HSS に知らせる経路」にあります。

このプロジェクトは MAP を作りません。そこで、S6c にこのプロジェクト独自のコマンド Ready-For-SM を 1 つ追加し、MAP-READY-FOR-SM の代わりにします。**このコマンドは 3GPP の仕様には無く、このプロジェクトが決めたものです。** コードの `SIMPLIFIED:` と、手順書の「このプロジェクトが省いていること」の表にも、そう書いてあります。

これまでは、SMSRegistrationInfo の Sh-Update に、このプロジェクトの名前空間の要素を追加して運んでいました。標準の HSS はこの PUR を、TS 29.328 6.1.2.1 step 4b の登録として扱います。標準のメッセージの意味を変える作りなので、やめました。

| 主題 | 作り | 根拠 |
| --- | --- | --- |
| 置くインタフェース | S6c です。IP-SM-GW と HLR/HSS のあいだには、Sh と、J か S6c のどちらかを置きます。MAP-READY-FOR-SM は J の手順なので、J の代わりの Diameter の S6c に置きます。HSS の側でも、S6c は MWD と ALR を扱う場所です。 | TS 23.204 V19.1.0 5.2.3。TS 29.002 V19.1.0 12.4.1。 |
| コマンドコード | RFC 6733 が実験用に取ってある 16777214 にします。Application-Id は S6c の 16777312 のままです。IANA が割り当てる範囲の値を使わないので、TS 29.338 のコマンドと取り違えられることはありません。Wireshark はこのコマンドを知らないコマンドとして表示し、警告を付けます。このコマンドを持たない HSS は DIAMETER_COMMAND_UNSUPPORTED で答えます。どちらの場合も、標準のメッセージの意味は変わりません。RFC 6733 に沿う形はありません。1.3.4 は、既存のアプリケーションにコマンドを追加するなら新しいアプリケーションを作れと求め、2.4 は、アプリケーションに IANA の割り当てた Application-Id を求めます。実験用の Application-Id の範囲はありません。どちらかの MUST に反するので、取り違えの害が小さい方を選びました。実験用のコマンドコードは、RFC 6733 がそのために取ってあるので、実在のコマンドと重なりません。割り当てを受けていない Application-Id は、IANA がいつかほかのアプリケーションに割り当てる値と重なるおそれがあり、そうなれば Wireshark も相手のノードも、ほかのアプリケーションのメッセージとして読みます。IP-SM-GW が CER で S6c を示すのは、このコマンドと、HSS が回す SRR に答えるため、知らない利用者についての自分の SRR と、配達の成功の RDR のためです。 | RFC 6733 1.3.4、2.4、11.2.1、7.1.3。Wireshark 4.6.9 の `packet-diameter.c`（`diameter.cmd.code.unknown`）。 |
| 名前 | Ready-For-SM-Request と Ready-For-SM-Answer です。MAP のサービスの名前にならいました。3 文字の略称は付けません。RFR のような略称は 3GPP のコマンドの略称に見えるためです。ログとメトリクスの command のラベルでは `Ready-For-SM-Request` と書き、メトリクスは TS 29.338 のコマンドとも other とも分けて数えます。Lab は `Ready-For-SM Request` と表示し、参照の最初の項目で、このプロジェクト独自のコマンドで MAP-READY-FOR-SM の代わりであることを示します。 | TS 29.002 12.4。`internal/diameter/measurements.go`、`internal/lab/refs.go`。 |
| 利用者の示し方 | User-Identifier に MSISDN を入れます。RDR と同じです。MAP は IMSI で示しますが、この HSS は MWD を MSISDN の利用者に持ち、RDR も MSISDN で届くためです。MSISDN の無い要求は、読み取りの段階で断ります。IP-SM-GW は、reg イベントの購読にある MSISDN（第三者 REGISTER の service-info の番号）を使います。購読に無ければ、利用者からの要求の P-Asserted-Identity にある tel URI の番号を使い、それも無ければ Sh の UDR で HSS から MSISDN を読みます。service-info を持たない iFC の利用者でも、知らせが届くようにするためです。 | TS 29.338 5.3.2.7。TS 29.002 12.4.3。TS 24.341 5.3.3.4.1 の手順 d。TS 29.328 7.6.9。 |
| 理由の示し方 | TS 29.272 7.3.83 の Alert-Reason（UE_PRESENT と UE_MEMORY_AVAILABLE）を使います。MME と SGSN が S6a と S6d の NOR で同じ知らせを運ぶ AVP で、HSS はその NOR を MAP の Ready for SM と同じに扱います。新しい AVP は作りません。MAP の Additional Alert Reason Indicator（IMS からの知らせの印）と Maximum UE Availability Time は省きます。前者は、このコマンドを送るのが IP-SM-GW だけなので要りません。後者を要する UE はこのプロジェクトにありません。 | TS 29.272 V19.6.0 5.2.5.1.3、7.3.83。TS 29.002 7.6.8.8、7.6.8.10A。 |
| IP-SM-GW の示し方 | IP-SM-GW-Number に IP-SM-GW の番号を入れます。HSS が動くのは、それが利用者の登録している IP-SM-GW の番号のときだけです。Origin-Host とは比べません。IP-SM-GW の台はそれぞれ自分の Diameter 名を持ち、知らせを送る台が、利用者を登録した台とは限らないためです。番号はどの台も同じです。 | TS 29.336 6.4.14。「名指しした台が使えないとき」。 |
| 登録の更新との区別 | Ready-For-SM は知らせだけで、IP-SM-GW の番号も Diameter の名前も書き換えません。番号が登録と違えば 2001 で答え、何もしません（そのことはログに残します）。 | TS 23.204 6.5b step 2d は、UE が IMS に登録していなければ IP-SM-GW 自身が知らせを捨てるとします。HSS でも確かめるのは、知らせと応答のあいだに登録が外れることがあるためです。何も変えずに成功を返すのは、TS 23.040 3.2.6 の 2i にならいます。 |
| IMS への登録 | 登録で届くようになったときは、これまでどおり、SMSRegistrationInfo の Sh-Update そのものが知らせです。HSS はこれで UNRI を落とし、SC に知らせます。Ready-For-SM を送るのは、登録したままの UE がまた届くようになったときと、メモリに空きができたときです。 | TS 23.204 6.5b step 2a。TS 23.040 3.2.6 の 2c。TS 29.328 6.1.2.1 step 4b。 |
| 結果コード | 知らせを受け取れば DIAMETER_SUCCESS です。番号に当たる利用者がいなければ DIAMETER_ERROR_USER_UNKNOWN、読めない要求（Alert-Reason が 2 つの値のどちらでもないものを含む）は DIAMETER_UNABLE_TO_COMPLY で答えます。 | TS 29.338 5.2.3.4。TS 29.002 12.4.3 の Unknown Subscriber。 |
| UE への答え | RP-SMMA には、HSS が答えてから RP-ACK を返します。断るときの RP-Cause は、ReadyForSM の return error ごとに TS 23.040 11.2 が決める値にします。Ready-For-SM の結果は、それぞれ次の return error にあたるものとして扱います。DIAMETER_ERROR_USER_UNKNOWN は UnknownSubscriber なので 30（Unknown Subscriber）、DIAMETER_COMMAND_UNSUPPORTED は、HSS がこのコマンドを持たないということなので FacilityNotSupported とみて 69（Requested facility not implemented）です。ほかの結果は System Failure とみて 38（Network out of order）です。HSS が答えなかったときと、番号を知る前に Store か Sh の読み出しが失敗したときは、下位の層の失敗とみて 38 です。番号の無い利用者には 30 を返します。TS 24.011 E4 が、番号の割り当てられていない加入者を示す原因としているためです。どの RP-ERROR のあとも、UE は知らせを送るべきものとして持ち続けます。 | TS 23.040 V20.0.0 11.2。TS 24.011 V20.0.0 Table 8.4（part 3）と E4。 |
| 重複した知らせ | 加入者のロックの下で印を読み直し、その理由の印を落とします。MWD に SC が残っていれば、印がすでに落ちていても ALR を送ります（UE_PRESENT は MCEF が落ちているときだけです）。SC が ALR を断ったときや、ALR が届かなかったときは、その SC のアドレスが MWD に残ります。そのため、次の知らせで送り直せなければなりません。重複した知らせや同時に届いた知らせは、SC に ALR を重ねて送ることがあります。ALR は SC に配達を試させるだけなので、重なっても害はありません。MWD が空なら、何もせずに応答だけ返します。 | TS 23.040 3.2.6 の 2c、2f、2i。 |
| 印の落とし方 | UE_PRESENT は UNRI を落とし、MWD が空でなく MCEF も落ちていれば ALR を送ります（2c）。UE_MEMORY_AVAILABLE は MCEF と UNRI を落とし、MWD が空でなければ ALR を送ります。2f は UNRI を落とすとだけ書き、MCEF には触れていません。MCEF を落とすのは 3.2.8 の Case 1 に従うためです。HLR が MS Memory Capacity Available の知らせを受けたら、SC に知らせ、MCEF を落とし、IP-SM-GW 経由で届く UE なら UNRI も落とすとしています。 | TS 23.040 V20.0.0 3.2.6 の 2c と 2f、3.2.8 の Case 1。 |

検討して採らなかった案です。

| 案 | 採らなかった理由 |
| --- | --- |
| Sh-Update に独自の要素を追加する（これまでの作り） | 標準の HSS は、この PUR を登録として扱います。標準のメッセージの意味を変えることになります。 |
| Sh のほかの Data-Reference や RepositoryData で運ぶ | Data-Reference の値は 3GPP が決めるものです。RepositoryData は、HSS が中身を読まずに預かるデータです。どちらも、標準のメッセージに別の意味を持たせることになります。 |
| S6c の RDR で運ぶ | RDR は配達の結果を報告する手順です。SM-Delivery-Cause の SUCCESSFUL_TRANSFER を「また届く」の意味で送れば、やはり標準のメッセージの意味を変えます。 |
| IP-SM-GW から S6a の NOR を送る | NOR は MME と SGSN の手順です。IP-SM-GW が MME のふりをすることになり、実際の網が使わない経路で信号を運ぶことになります。 |
| 新しい Diameter のアプリケーションを作る | RFC 6733 1.3.4 に従えばこの形です。ただし 2.4 は、アプリケーションに IANA の割り当てた Application-Id を求め、実験用の範囲はありません。割り当てを受けていない値は、ほかのアプリケーションに割り当てられた値と重なるおそれがあります。 |
| UE_PRESENT のたびに SMSRegistrationInfo の Sh-Update を送り直す | 登録を表す標準のメッセージなので、HSS は 2c のとおりに UNRI を落とします。しかし TS 24.341 5.3.3.2 は、受け取れるかどうかが変わったときだけ IP-SM-GW に HSS を更新させます。状態が変わらないのに登録を送り直すのは、実際の IP-SM-GW がしない動きです。メモリの空きの知らせにも使えません。 |
| MAP を作る | MAP には TCAP、SCCP、M3UA、SCTP が要ります。要件は SMS を Diameter（SGd と S6c）で運ぶことにしており、CS 網との接続は対象外です。 |
| 知らせを省く | IP-SM-GW は RP-SMMA に、HSS に知らせないまま RP-ACK を返すことになり、実際の網と違う動きになります。メモリの空きで SC に知らせる流れも、学習者が見られなくなります。 |

## IP-SM-GW の SGd の作り

標準の経路では、SC は SRA で得たノードに TFR を送り、ノードは配達が終わってから TFA を返します。この受け側を IP-SM-GW に入れるにあたって決めたことです。TS 23.204 5.2.4 は、IP-SM-GW がこの経路で SMS-GMSC から見て serving node に見えるとしています。

| 主題 | 作り | 根拠 |
| --- | --- | --- |
| 宛先の見つけ方 | 登録のときに Sh の UDR（Data-Reference 32）で IMSI を読み、reg イベントの購読に入れます。IMSI から購読を引く索引を Store に置きます。TFR の User-Name は、IP-SM-GW が SRR の答えで払い出した MT Correlation ID なので、Store で IMSI に戻してから索引を引きます。生きている ID に当たらなければ、User-Name を IMSI とみなします。全加入者を走査する処理は入れません。 | TS 29.328 7.6.24。TS 29.338 Table 6.2.2.1/1 が SM RP DA を User-Name の IMSI とします。 |
| 読む順 | IMSI を読み、IMSI と「短いメッセージを受け取る」ことを購読の記録に書いてから、PUR を送ります。HSS は PUR を受けると SC に通知するので、IP-SM-GW が PUR の答えを受け取る前に TFR が来ることがあります。そのときも、利用者を見つけて配達できるようにするためです。PUR が失敗したら、受け取ることを書き戻し、次の NOTIFY でもう一度 HSS に伝えます。 | TS 29.328 6.1.2.1 step 4b。 |
| IMSI を索引にする理由 | 索引を購読に向けると、IMSI から MSISDN とパブリックユーザ識別子、受け取れるかどうかまで 1 回で引けます。登録が解けると購読と一緒に消えるので、落とし忘れもありません。 | － |
| 配達の宛先 | IMSI に結び付いた tel URI を Request-URI にします。MSISDN が無ければパブリックユーザ識別子を使います。 | TS 23.204 6.4 step 6。 |
| 登録のない IMSI | DIAMETER_ERROR_USER_UNKNOWN で答えます。IP-SM-GW が MT Correlation ID を払い出すのは知っている利用者だけなので、知らない IMSI は解けた登録か、期限の切れた ID を意味します。 | TS 29.338 6.2.2.2 が、IMSI を知らない serving node にこれを返させます。 |
| 受け取れない利用者 | 登録はあるが `+g.3gpp.smsip` の連絡先が無いときは、MESSAGE を送らずに DIAMETER_ERROR_ABSENT_USER で答え、自分の UNRI を立てます。 | TS 23.204 6.5b。 |
| TFA を待たせる場所 | 配達の結果を Store に置き、TFR を持つ台が取りに行きます。鍵は、TFR の Session-Id に、その要求ごとの tag を追加したものです。同じ session で TFR が送り直されても、それぞれが自分の配達の結果を待ち、前の結果を取りません。delivery report がどの台に届くかは分からないので、結果を出す台と TFA を返す台は別になります。結果を読めなかったときは、期限まで読み直します。 | RFC 6733 8.8 が Session-Id を 1 つの session の名前とします。TS 23.204 6.5 step 3 は同じ台に届くことを求めますが、DNS はそれを約束しません。送り直された TFR を重複として見分けないことは、`SIMPLIFIED:` に書いています（RFC 6733 3 の End-to-End Identifier と Appendix C）。 |
| 待ち方 | Store を一定の間隔で見に行きます。結果を取れるのは 1 台だけなので、TFA は 1 回です。 | － |
| 待つ時間 | TR1N に、期限切れを拾う掃除の間隔と 1 秒を足した長さです。報告が来なかった配達を終わらせるのは掃除の回なので、その回が来るまでを見込みます。SMS-GMSC のタイマーに合わせて短くはしません。 | TS 24.011 6.2.2.2。TS 23.204 6.5a NOTE 1 が、足りなければ SMS-GMSC のタイマーを延ばすとします。 |
| System Failure の結果コード | TS 29.338 に当たるものが無いので、基本プロトコルの DIAMETER_UNABLE_TO_COMPLY を使います。要求を読めなかったときと、結果が分からないままになったときも同じです。 | TS 29.338 7.3.1 が、この文書の結果コードの横で基本プロトコルの permanent failure も使うとします。RFC 6733 7.1.5。 |
| 運用から外した台 | 新しい TFR を DIAMETER_TOO_BUSY で断ります。配達はまだ何も始まっていないので、ほかの台が丸ごと引き取れます。前に受けた TFR のコピーは断らず、最初の TFR の結果で答えます。断ると、SC が配達済みのショートメッセージをもう一度配達しうるためです。SC は同じ realm のほかの台へ TFR を送ります（「名指しした台が使えないとき」）。 | RFC 6733 7.1.3 が、この答えを受けたノードに、ほかの相手へ送ってみさせます（SHOULD）。 |
| UNRI の置き場所 | IP-SM-GW 自身の Store に、パブリックユーザ識別子ごとに置きます。reg イベントの購読の中には入れません。印を取るのを、どの台でも 1 回の操作で済ませ、1 台だけが取れるようにするためです。期限は、印を立てたときの、利用者の reg イベントの購読の期限と同じにします。印を立てる前に読んだ購読が、そのあいだに再登録で更新されていたら、更新後の購読の期限まで延ばします。保存先は期限の無い項目を持たないので、期限は要ります。購読があるあいだは、再登録が購読を更新するときに印を見つけて HSS に知らせます。購読が切れたあとは、利用者が登録し直すと新しい購読ができ、最初の NOTIFY で送る PUR そのものが HSS への知らせになります。そのため、印が購読より長く残っても役に立ちません。72 時間のような決まった長さにはしません。登録の期限がそれより長いと、再登録が来る前に印が消え、HSS の UNRI が残り続けるためです。HSS の UNRI には期限を付けません。 | TS 23.040 2.1.1 が UNRI を IP-SM-GW と HSS の両方に置くものと定めます。TS 23.040 3.2.6 は、UNRI を出来事（1e、2c、2f）で落とすとし、時間で消すとは定めません。TS 29.338 5.2.1.3 も、HSS が印の付いたノードを外すとだけ定めます。TS 29.338 5.2.2.2 が扱うのは、通知が続けて失敗した SC のアドレスです。知らせを送り直すかを運用者に任せ、そのアドレスは MWD から消すものとしています。UNRI のことではありません。 |
| UNRI を落とす引き金 | 登録（PUR）のときは落とすだけで、知らせは送りません。PUR 自体が 2c の知らせだからです。利用者からの SIP 要求と、再登録の第三者 REGISTER のときは、落として UE_PRESENT の Ready-For-SM を送ります。再登録のあとの NOTIFY は状態が変わらないので、PUR を送りません。第三者 REGISTER で知らせなければ、再登録を続けるだけの UE について、HSS が UNRI を持ち続けます。印を取れるのは 1 台だけなので、知らせも 1 回です。利用者が登録していないか、SMS over IP を受ける連絡先が無ければ、知らせを捨てます。印は、知らせを送れると分かってから取ります。利用者の番号が見つからないとき（Sh で読めなかったときを含みます）は、印を取らずに残し、次の要求か再登録でもう一度試します。知らせを HSS が受け取らなかったときも印を戻し、同じように試し直します。 | TS 23.040 3.2.6 の 2c。TS 23.204 6.5b step 2、2a と 2d。TS 24.341 5.3.3.2 は、利用可否が変わったときだけ HSS を更新させます。 |
| メモリの知らせ | RP-SMMA を受けたら UE_MEMORY_AVAILABLE の Ready-For-SM を HSS に送り、HSS が答えてから UE に RP-ACK を返します。断られたときの RP-Cause は「IP-SM-GW から HSS への Ready-For-SM」にあります。 | TS 24.341 5.3.3.4.1 の手順 d と e。TS 23.204 6.6。TS 24.011 Table 8.4 part 3。 |
| 1 回限りの通知を申し込まないこと | 配達の失敗を HSS に報告したあと、UE に転送の層でまた届くようになったときの 1 回限りの通知を申し込みません。TS 29.328 では、AS が Sh-Subs-Notif で UE reachability for IP を One-Time-Notification 付きで申し込み、HSS は MME や SGSN、AMF から UE の活動を知らされたときに通知します。このプロジェクトには HSS にそれを伝えるノードが無く、通知は来ないので省きます。UE が IMS で戻ったことは、もともと持っている reg イベントの購読と、利用者からの要求で分かります。失敗の報告そのものは送ります（「配達の失敗の報告」）。 | TS 23.204 6.5a の手順 18、6.5b の手順 2。TS 29.328 6.1.3 の Table 6.1.3.1、7.6.17。手順 18 をこの手順で運ぶと書いた条項は見つけていません（[sms-interconnect.md](sms-interconnect.md) の「確かめること」）。`SIMPLIFIED:` にも書いています。 |
| ドメイン選択 | IMS だけに配達します。ほかのドメインのノードがこのプロジェクトに無いためです。 | TS 23.204 6.4 step 5 と 6.5a。`SIMPLIFIED:` にも書いています。 |

TFA の結果コードは次のとおりです。左の列は配達の結果で、SIP の応答コードから TS 29.311 Table 6.1.4.4.1.1 で対応づけた MAP の user error か、UE の RP-ERROR の原因です。右の列は、同じことを表す TS 29.338 7.3 の結果コードです。

| 配達の結果 | TFA |
| --- | --- |
| 届いた（RP-ACK） | DIAMETER_SUCCESS（2001） |
| Absent Subscriber SM（480） | DIAMETER_ERROR_ABSENT_USER（5550）。自分の UNRI も立てます |
| Unidentified subscriber（404、604） | DIAMETER_ERROR_USER_UNKNOWN（5001） |
| Subscriber busy for MT SMS（486、600、603） | DIAMETER_ERROR_USER_BUSY_FOR_MT_SMS（5551） |
| Illegal Subscriber（401、407） | DIAMETER_ERROR_ILLEGAL_USER（5553） |
| メモリ不足（RP-Cause 22） | DIAMETER_ERROR_SM_DELIVERY_FAILURE（5555）と SM-Delivery-Failure-Cause の MEMORY_CAPACITY_EXCEEDED |
| そのほかの RP-ERROR | DIAMETER_ERROR_SM_DELIVERY_FAILURE（5555）と EQUIPMENT_PROTOCOL_ERROR |
| System Failure（そのほかの応答コード、応答が無い、報告が来ない） | DIAMETER_UNABLE_TO_COMPLY（5012） |

## 名指しした台が使えないとき

IP-SM-GW と SC は、どちらも複数台で動かせます。台ごとに Diameter の名前を持ち、同じ役割の台は状態を 1 つの保存先に置きます。Diameter の Origin-Host に台の名前を使うのは、[state-redundancy.md](state-redundancy.md) の「名前と DNS」で決めたとおりです。一方で、S6c と SGd の要求のうち、TFR と ALR は相手の台を Diameter の名前で名指しします。名指しした台が止まっているときに、どこがほかの台へ切り替えるかを決めました。

### TFR

| 主題 | 作り | 根拠 |
| --- | --- | --- |
| 切り替える場所 | SC が切り替えます。Diameter の経路（エージェント）には任せません。TFR は Destination-Host で宛先が決まった要求で、エージェントは、そうした要求をほかのサーバーへ回せないためです。宛先が使えなければ、エージェントは DIAMETER_UNABLE_TO_DELIVER を返します。ほかの台を選べるのは、要求を出した SC だけです。 | TS 29.338 V19.3.0 6.3.1.2 が、TFR の Destination-Host を必須にします。RFC 6733 6.1 と 6.5 が、Destination-Host のある要求を特定のサーバーに宛てたものとします。5.5.4 が、宛先の決まった要求は、宛先が使えないときにほかのサーバーへ回せず、DIAMETER_UNABLE_TO_DELIVER になるとします。 |
| 切り替える場合 | HSS が SRA で名指しした IP-SM-GW が DIAMETER_TOO_BUSY を返したときと、SC がその台への接続を持たず、TFR を送れなかったときです。どちらも配達はまだ始まっていません。TFR を送ったのに答えが無いときは切り替えません。その台がもう配達しているかもしれず、ほかの台へ送ると UE に 2 回届くためです。ショートメッセージは預かったまま、次の再送を待ちます。MME への TFR も切り替えません。TFR がその MME の番号（MME-Number-for-MT-SMS）を運ぶためです。 | RFC 6733 7.1.3 が、DIAMETER_TOO_BUSY を受けたノードに、ほかの相手へ送ってみさせます（SHOULD）。TS 29.338 V19.3.0 6.2.2.3 は、SMS-GMSC が SRA で Diameter 名を得たノードを選んで TFR を送るとし、そのノードが使えないときのことは決めていません。TS 23.007 V19.2.0 にも、IP-SM-GW の障害のときの手順はありません。 |
| ほかの台の見つけ方 | SC の Diameter の待ち受けにつながっている相手のうち、CER の Origin-Realm が名指しの台と同じで、SGd の Application-Id を示したものです。名前の順に 1 台ずつ試し、配達を始めた台が出たところで止めます。これは、その realm で SGd を示して SC につながるのが IP-SM-GW の台だけ、という前提に立っています。このプロジェクトの網はどれもそうです。同じ realm の MME や、ほかの SC も SGd を示すと、それも候補に入り、TFR を断るか失敗させます。IP-SM-GW の台は利用者の状態と、払い出した MT Correlation ID と IMSI の対応を 1 つの保存先に置くので、どの台も TFR の User-Name から受け手を見つけます。設定に IP-SM-GW の一覧は持たせません。SC が TFR を送れるのは、IP-SM-GW が開いた接続だけだからです。 | RFC 6733 6.1.6 が、要求を realm と Application Id で経路づけます。 |
| HSS が覚えている台 | 変えません。HSS は、利用者を登録した台の名前を、利用者がショートメッセージを受け取れるかどうかが変わるまで答え続けます。そのため SC は、着信のたびにまずその台へ送ります。接続の無い台は送る前に分かるので、キャプチャにはほかの台への TFR だけが写ります。 | TS 24.341 5.3.3.2 が、受け取れるかどうかが変わったときだけ HSS を更新させます。 |

### ALR

| 主題 | 作り | 根拠 |
| --- | --- | --- |
| 切り替える場所 | HSS が切り替えます。ALR も Destination-Host で SC の台を名指しするので、TFR と同じく、エージェントはほかの台へ回せません。 | TS 29.338 V19.3.0 5.3.1.2 が、HSS が MWD に SMS-SC の名前とドメイン名を持つなら、ALR に Destination-Host と Destination-Realm を入れるとします。RFC 6733 5.5.4。 |
| 送り方 | 設定の `hosts` の順に送り、ALA が成功を返した台で止めます。接続の無い台は送る前に分かるので、すぐ次の台へ移ります。答えが無い台と、失敗を返した台のあとも、次の台へ送ります。SC の台は預かったショートメッセージを 1 つの保存先に置きます。ALR を受けた台は、その利用者の宛先を保存先で今すぐ試す状態にしてから配達を始めます。宛先を試せるのはリースを取った 1 台だけなので、知らせが 2 台に届いても、同じショートメッセージを 2 台が送ることはありません。どの台も受けなかったときは、これまでどおり SC のアドレスを MWD に残し、次に利用者が戻ったときに送り直します。 | TS 29.338 V19.3.0 5.2.2.2 が、知らせが失敗したときに送り直すかどうか、何回、どの間隔で送るかを運用者に任せます。 |
| 台の名前の入手 | 設定に書きます。HSS が MWD に持つのは SC のアドレスだけで、どの台がショートメッセージを預かったかは持ちません。そのアドレスの知らせを、つながっている台へ届けるには、同じアドレスを受け持つ台を設定で知る必要があります。 | TS 29.338 V19.3.0 5.3.1.2 は、HSS が SC の名前をどう得るかを書いていません。 |

IP-SM-GW の台に 1 つの Diameter 名を共有させ、ロードバランサの後ろに置く案は採りません。Origin-Host に台の名前を使うという決めごとに反し、ロードバランサという別のノードも要るためです。SC の台についても同じです。

## 残っている限界

HSS の S6c には、今の構成で残る限界があります。手順書の「このプロジェクトが省いていること」にも、学習者向けに同じことを書いてあります。

- **ALR は、その HSS のインスタンスにつながっている SC の台にしか届きません。** HSS が S-CSCF へ RTR を送るのと同じで、Destination-Host をエージェントが振り分ける形ではないためです。HSS は `hosts` の台を順に試しますが、どの台もこのインスタンスにつながっていなければ、知らせは届きません。届かなかったアドレスは MWD に残るので、次に利用者が戻ったときに、その要求に答えたインスタンスが通知します。
- **同じアドレスへの RDR と ALA が重なると、報告が通知に負けることがあります。** RDR がアドレスを入れたあとに、先に始まっていた通知の後始末がそれを消す順序です。SC は自分の再送を持っているので、短メッセージは失われません。
- **PUR を書いたあとノードが落ちると、その通知は送られません。** 通知は PUR の応答を待たせないために、別のゴルーチンで送ります。MWD は残るので、次の登録で通知します。

## SC を境界の後ろに置く理由

SC のスタブを、差し替えられる境界に含めました。インタフェースが 1 つ増えるだけで、あとで SGd に替える方法を残せるためです。

## 採らなかった案

ODI の状態をトークンに埋め込む案は採りません。署名の鍵を全台で配る仕組みが要り、学習者がキャプチャで見る値も長くなるためです。
