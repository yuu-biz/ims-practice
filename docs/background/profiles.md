# 業界プロファイルと国内標準の調査

この文書は、GSMA のプロファイル（IR.92、NG.114）と国内標準（TTC）が定めることと、この実装との差を調べた記録です。実装は、UE と網の音声の振る舞いが IR.92 と NG.114 の必須の要件を満たすことを目指します。国ごとの標準には、接続先の網ごとの設定として合わせられるようにします。仕様の本文は写しません。要点を言い換えて書きます。節の番号は各文書の見出しの番号です。

## 調べた文書

| 文書 | 版 | 入手先 |
| --- | --- | --- |
| GSMA IR.92 IMS Profile for Voice and SMS | Version 24.0（2026-10-02） | https://www.gsma.com/newsroom/wp-content/uploads//IR.92-v24.0-2.pdf |
| GSMA NG.114 IMS Profile for Voice, Video and Messaging over 5GS | Version 11.0（2026-09-22） | https://www.gsma.com/newsroom/wp-content/uploads//NG.114-v11.0-2.pdf |
| TTC JJ-90.30 IMS 事業者網間の相互接続共通インタフェース | 第 13 版（2025-05-22） | ttc.or.jp。調べた日はサイトが縮小運営中で、Internet Archive に保存されたコピーで確かめた |

IR.92 の本文には、参照番号（`[n]`）と節の相互参照が、参照一覧や見出しとずれている箇所があります。ここでは仕様の名前と見出しの番号だけを書きます。

## 音声コーデック

| 文書 | 必須のコーデック | 節 |
| --- | --- | --- |
| IR.92 | AMR（全 8 モード）と AMR-WB（全 9 モード）。EVS は、超広帯域か全帯域の通話を提供する端末だけ。G.711 には触れていない。 | 3.2.1 |
| NG.114 | IR.92 と同じものに加えて、EVS がすべての端末に必須。最初の offer に入れる。 | 3.2.1、3.2.2.1 |
| JJ-90.30 | 網間の offer に G.711 μ-law を必ず入れる。移動網どうしの接続では AMR を必ず入れる。ほかは事業者間で取り決める。 | 4.3.5.1.4.1 |

IR.92 の RTP ペイロードの形式は RFC 4867 です。bandwidth-efficient と octet-aligned の両方に対応し、発信するときは bandwidth-efficient を求めます（3.2.5）。ptime は 20、maxptime は 240 です。最初の offer には mode-set を付けない AMR-WB と AMR を入れます（2.4.3.2）。

コーデックの実装は、Go だけで書かれたものが見つかりませんでした。候補は C の実装で、cgo が必要です。

| 候補 | 中身 | ライセンス |
| --- | --- | --- |
| opencore-amr 0.1.6 | AMR の符号化と復号、AMR-WB の復号 | Apache-2.0 |
| vo-amrwbenc 0.1.3 | AMR-WB の符号化 | Apache-2.0 |
| 3GPP の参照コード（TS 26.073、26.173、26.442、26.443） | AMR、AMR-WB、EVS | オープンソースのライセンスは付いていない。利用条件は確かめていない |

特許の扱いはライセンスとは別に確かめる必要があります。AMR と AMR-WB について公開されている資料で読み取れたことは、[codecs.md](../design/codecs.md) に書きました。EVS の実装の方法は、利用条件と特許の扱いを確かめてから決める未決の論点です。

AMR と AMR-WB は、符号化済みのフレームで送り、RTP のペイロードの処理は Go だけで書くと決めました（[docs/design/volte-access.md](../design/volte-access.md)）。製品は cgo を使いません。上の opencore-amr と vo-amrwbenc は、フレームを作るツールだけが使います。

## コーデック以外の必須の要件

IR.92 のうち、このプロジェクトに関わる必須の要件です。今の実装との差と、対応の状況を書きます。VoLTE の行の作り方は、[volte.md](volte.md) の 5 章にあります。

| 要件 | IR.92 の節 | 今の実装 | 対応の状況 |
| --- | --- | --- | --- |
| RTP プロファイルは AVP、RTP は UDP の上で対称にする | 3.2.2.1、3.2.3 | 対応している | 対応済み |
| RTCP を送り、対称にする。SDP に b=RS と b=RR を入れる。メディアのあいだは 5 秒に 1 回以上届くようにする | 3.2.4 | 対応している。b=RS:0 と b=RR:4000 を入れ、中継ノードも RTCP を通す | 対応済み |
| 帯域を b=AS で交渉する | 3.2.2.4 | 対応している。P-CSCF はこの値を Rx で PCRF に渡す | 対応済み |
| DTMF の telephone-event（TS 26.114 Annex G）。無い offer を拒否しない | 3.3 | 対応している | 対応済み |
| PRACK と 100rel | 2.2.4 | 対応している | 対応済み |
| SDP の無い INVITE を受け、最初の信頼性のある応答で offer を出す | 2.2.4 | UE は対応している。P-CSCF はその offer を中継ノードに通さず、Rx でも許可しない（SIMPLIFIED） | 対応済み |
| CANCEL と BYE に Reason ヘッダを付ける | 2.2.4 | 付けている（RELEASE_CAUSE） | 対応済み |
| セッションタイマー（RFC 4028）。Session-Expires は 1800 秒か付けない | 2.2.8 | 対応している（1800 秒） | 対応済み |
| P-Early-Media と 199 応答 | 2.2.5、2.2.7 | UE は対応している。早期メディアを許可するノードは、UE の側にはまだ無い | 対応済み。MRF の音声ガイダンスと CAT がこれを使う |
| プリコンディション（RFC 3312）。状態の更新は UPDATE | 2.4.1 | 対応している | 対応済み |
| 登録の Contact に機能タグ +g.3gpp.smsip を入れる | 2.2.1 | 入れている | 対応済み |
| 登録の Contact に mmtel の ICSI と +sip.instance を入れる | 2.2.1 | 登録の Contact には入れていない。INVITE とその応答の Contact には ICSI を入れている | 未対応 |
| REGISTER と INVITE とその応答の Contact に、audio の機能タグ（RFC 3840）を入れる | 2.2.1、2.2.4 | INVITE とその応答には入れている。REGISTER には入れていない | 未対応 |
| Contact の user part を一意にし、私的な情報を出さない。時刻をもとにした UUID を使える | 2.2.1 | UE が秘密の識別子から HMAC-SHA-256 で導くバージョン 8 の UUID（RFC 9562）を user part にしている。鍵は IMS-AKA では USIM の K、SIP Digest ではパスワードで、起動し直しても同じ値になる。再登録と登録の解除でも同じものを使う | 対応済み |
| すべての要求に User-Agent、すべての応答に Server を付ける。形は GSMA RCC.07 に IR.92 の拡張を加えたもの | 2.6 | 付けている。形は IR.92 の例に従い、RCC.07 は読んでいない（SIMPLIFIED） | 対応済み |
| OPTIONS の要求と 200 の Contact に mmtel の ICSI を入れる | 2.2.9 | OPTIONS に 200 で答え、その Contact に ICSI を入れる。UE から OPTIONS は送らない | 対応済み |
| 利用者が着信を断る操作（UDUB）への 486 | 2.2.4 | `ue serve` は、鳴っている着信を断るとき、応答コードの指定が無ければ 486 を返す。網からの登録解除で着信を断るときは利用者の操作ではないので、603 を返す | 対応済み |
| reg イベントの購読と、網からの登録解除への対応 | 2.2.1 | UE は reg イベントを購読し、NOTIFY の `event="rejected"` では登録し直さずに通話を解放し、`event="deactivated"` では登録し直す。網からの解除は、HSS が S-CSCF に RTR を送って始める。HSS は、加入の削除（プロビジョニングの API と、それを呼ぶ OAM）と、登録中の利用者の既定のパブリックユーザ識別子が変わる置き換えのときに送る。S-CSCF は RTA で答え、SAR は送らず、購読者に最後の NOTIFY を送る。Reason-Code は PERMANENT_TERMINATION を rejected に、SERVER_CHANGE を deactivated に対応させる。NEW_SERVER_ASSIGNED と REMOVE_S-CSCF は DIAMETER_UNABLE_TO_COMPLY で断る（SIMPLIFIED）。流れは[登録の手順書](../guide/ja/registration.md)にあり、`scripts/e2e-registration.sh` が RTR、NOTIFY、UE の動きを確かめる | 対応済み（簡略化あり）。NEW_SERVER_ASSIGNED と REMOVE_S-CSCF の解除は未対応 |
| 305 と 503 を受けたときの P-CSCF の選び直し | 2.2.1 | 対応していない | 冗長構成で扱う（[docs/design/state-redundancy.md](../design/state-redundancy.md)） |
| IMS-AKA、Sec-Agree、IPsec、ISIM | 2.2.2 | IMS-AKA と sec-agree（Security-Client、Security-Server、Security-Verify と保護ポート）に対応している。UE と P-CSCF のあいだの信号の守り方は 3 つの構成から選ぶ。既定は ESP をかけない平文の構成で、キャプチャで SIP をそのまま読める。上書きの構成 [deploy/esp/esp.yaml](../../deploy/esp/esp.yaml) を重ねると、完全性の保護（HMAC-SHA2-256-128）だけをかけ、暗号化を null にした ESP になる。その上に [deploy/esp/encryption.yaml](../../deploy/esp/encryption.yaml) を重ねると、AES-CBC で秘匿までかけた ESP になる。各構成の確認スクリプトとキャプチャの読み方は、下の[IMS-AKA の信号を守る構成](#ims-aka-の信号を守る構成)の表にある。TS 33.203 Annex H のほかのアルゴリズムの組み合わせは作っていない。ESP の SA は Linux カーネルの XFRM に `ip xfrm` で入れる。そのため、ESP をかける 2 つの構成では、P-CSCF と UE のコンテナに NET_ADMIN が要り、コンテナが使うカーネルに XFRM と ESP が要る。カーネルに無いと、P-CSCF は REGISTER に 500 を返し、平文には戻らない。保護クライアントポートは 1 つに固定し、認証を伴う再登録で変えない（SIMPLIFIED）。TLS の上の AKAv2 は使わない。ISIM は持たず、UE は USIM の IMSI から識別子を作る。手順は [VoLTE の手順書](../guide/ja/volte.md)、作りは [docs/design/volte-access.md](../design/volte-access.md) にある | IMS-AKA と sec-agree は対応済み。ESP は上書きの構成で対応済みで、完全性だけの構成（暗号化は null）と、AES-CBC で秘匿までかける構成がある。TS 33.203 Annex H のほかのアルゴリズムは未対応。ISIM は未対応 |
| SIP の信号は IMS の APN の QCI 5 の default bearer、音声は QCI 1 の dedicated bearer。P-CSCF は PCO で見つける | 4.4.1、4.4.2、4.5 | EPC スタブで対応している | 対応済み |
| PDN 接続や音声の GBR bearer を失ったら、網がセッションを終える | 2.4.2.1、2.4.2.3 | 対応している。P-CSCF が BYE で通話を終える | 対応済み |
| 着信側のリソースが無いときは、リソースを確保するまで 180 を返さない | 2.4.1 | 対応している | 対応済み |
| ptime は 20、maxptime は 240。1 つの RTP に 12 フレームまで受ける。重なったフレームを捨てる。CMR に従う | 3.2.5、3.2.1 | ptime と maxptime は入れている。CMR には従わない（SIMPLIFIED） | 対応済み（簡略化あり）。CMR に従うには符号化できる UE が要る |
| P-Access-Network-Info を付ける。TS 24.229 L.3.1.1 の要件で、IR.92 には記述が無い | なし | 付けている | 対応済み |
| SigComp を使わない | 2.2.6 | 使っていない | 対応済み |
| SMS over IP | 6 | 対応している | 対応済み |
| IPv4 と IPv6 の両方 | 5.1 | IPv4 だけ | 未対応 |
| MMTel の付加サービスと Ut/XCAP | 2.3 | 対応している | 対応済み。網の任意の MWI と ECT は作らない（[docs/design/mmtel-mrf.md](../design/mmtel-mrf.md)） |

NG.114 の規定の大半は IR.92 と同じ内容です。違いは、EVS が必須になることと、冗長なフレームの受信が必須になることです（3.2.3）。VoNR の構成は 5GC の側で扱います。

IR.92 2.3 の付加サービスの一覧は、付加サービスと MRF の設計に使いました。調査は [mmtel-mrf.md](mmtel-mrf.md) にあります。

### IMS-AKA の信号を守る構成

IR.92 2.2.2 は、完全性の保護への対応を UE と網の両方に必須とし、秘匿への対応を網では任意としています。TS 33.203（V20.0.0）の 5.1.3 は、UE に暗号化アルゴリズムを必ず提示させ、秘匿をかけるかどうかを P-CSCF に決めさせます。この実装は、その方針を P-CSCF の設定（`sec_agree.esp.confidentiality`）に置きます。ESP をかける 2 つの構成では、UE も保護クライアントポート（`-port-c`）を持ち、`ealg=aes-cbc` と `ealg=null` を必ず提示して、P-CSCF が選んだほうを使います。そのため、秘匿をかけるかどうかで UE の設定は変わりません。ESP をかけない UE は `ealg=null` だけを提示します。3 つの構成の違いは次のとおりです。

| 構成 | 重ねるファイル | ESP | P-CSCF の Security-Server | キャプチャで SIP を読む方法 | 確認 |
| --- | --- | --- | --- | --- | --- |
| 既定（平文） | なし | かけない。SA を取り決めて保護ポートを使うが、通信路の上では暗号化も完全性の保護もしない。保護しない IMS-AKA は標準に無く、この実装の簡略化である | `alg=hmac-sha2-256-128` と `ealg=null` | そのまま読める | `scripts/e2e-volte.sh` |
| ESP（完全性だけ） | [deploy/esp/esp.yaml](../../deploy/esp/esp.yaml) | 完全性は HMAC-SHA2-256-128、暗号化は null | 同じ（`ealg=null` だけ） | Wireshark の ESP SAs に、暗号化を `NULL` とする行を追加する。鍵は要らない | `scripts/e2e-esp.sh` |
| ESP（秘匿まで） | 上に加えて [deploy/esp/encryption.yaml](../../deploy/esp/encryption.yaml)。P-CSCF の設定は [deploy/esp/pcscf-encryption.yaml](../../deploy/esp/pcscf-encryption.yaml) に替わり、`confidentiality: true` と `wireshark_sa_file: /captures/esp_sa` が増える | 完全性は同じ。暗号化は AES-CBC（RFC 3602）。鍵は 128 ビットで、CK をそのまま使う（TS 33.203 Annex I） | `ealg=aes-cbc` を `q=0.2`、`ealg=null` を `q=0.1` で提示し、aes-cbc も提示した UE には AES-CBC を選ぶ | UE と P-CSCF のあいだで平文のまま読めるのは、最初の REGISTER とその 401 だけになる。P-CSCF が書き出す `captures/esp_sa` の行を Wireshark の ESP SAs に入れると読める | `scripts/e2e-esp-encryption.sh` |

P-CSCF の提示と選択は、`internal/pcscf/esp_test.go` の試験が確かめます。`TestESPConfidentialityPolicy` は 3 つ目の構成で AES-CBC を選ぶこと、`TestESPWithoutConfidentialityPolicy` は 2 つ目の構成で、UE が aes-cbc を提示しても null だけを提示して選ぶこと、`TestESPKeysForWireshark` は鍵のファイルの行を確かめます。手順は手順書の [ESP をかけた sec-agree](../guide/ja/volte.md#esp-をかけた-sec-agree) と [秘匿までかけた ESP](../guide/ja/volte.md#秘匿までかけた-esp) にあります。

作っていないものもあります。TS 33.203 Annex H の `ealg` には `aes-cbc` と `null` のほかに `aes-gcm` と `aes-gcm-us` があり、`alg` には `hmac-sha2-256-128` のほかに `hmac-sha-1-96`、`aes-gmac`、`aes-gmac-us`、`null` があります。この実装が組むのは `hmac-sha2-256-128` と `null`、`hmac-sha2-256-128` と `aes-cbc` の 2 つだけです。Annex H は `aes-cbc` を推奨しないとしていますが、それでも AES-CBC を選んだ理由は [docs/design/volte-access.md](../design/volte-access.md) の「秘匿までかける構成」にあります。

## 国内標準（TTC）

TTC の標準は事業者網どうしの接続（NNI）を決めたものです。端末と網のあいだ（UNI）は決めていません。網間接続では、接続先ごとの設定として扱います。国ごとの違いは、3GPP の共通の部分に従い、違いはあとから加えられるようにします。

| 番号 | 題名 | 版 |
| --- | --- | --- |
| JJ-90.30 | IMS 事業者網間の相互接続共通インタフェース | 第 13 版（2025-05-22） |
| JJ-90.31 | キャリア ENUM の相互接続共通インタフェース | 第 6 版（2025-05-22） |
| JJ-90.32 | SIP ドメイン解決のための DNS 相互接続共通インタフェース | 第 4 版（2021-05-20） |
| JJ-90.28 | 緊急通報呼に関する NNI 仕様 | 第 4.5 版（2025-05-22） |
| JJ-90.27 | 着信転送サービス（CDIV）に関する NNI 仕様 | 第 10.0 版（2025-05-22） |
| JJ-90.26 | IMS における SDP メディアネゴシエーション手順 | 第 1 版（2013-05-23） |

JJ-90.30 は TS 29.165 の II-NNI を国内向けに補います。IR.92 の端末の規定と違う点があります。

- セッションタイマーを全セッションに掛け、値は 180 秒から 300 秒のあいだで各社が決める（4.3.4.8）。IR.92 の端末の 1800 秒とは別の規定です。
- 発信者番号は P-Asserted-Identity で運び、tel URI の PAI は 1 つだけにする（4.3.4.1）。
- 100rel への対応は必須で、プリコンディションを使うかは事業者間で決める（4.3.4.2、4.3.4.3）。
- SIP は UDP の 5060 番を必須とする（4.1）。

## 確かめられなかったこと

- JJ-90.30 の 2026 年の改版の有無と、TTC の文書の利用条件。ttc.or.jp に届かなかったため。
- IR.92 Annex C.3 の設定の既定値。表を読み取れなかったため。
- 3GPP の参照コードの利用条件と、各コーデックの特許の扱い。
