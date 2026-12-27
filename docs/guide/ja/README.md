# 手順書

[English](../en/README.md)

> 初めて読むときは、[登録のシーケンス図](registration.md#シーケンス)で UE に返る 401 と 200 OK を比べると、最初の REGISTER から登録が成立するまでの流れを追えます。各手順書には実行例とその結果を載せています。

この手順書では、手元のマシンで IMS を動かし、IMS のメッセージをキャプチャで手順ごとに追います。最初にこのページを読んでください。手順書を読む順、最初に実行するコマンド、片付けの方法、Docker Compose のプロジェクトが起動するものをまとめています。

## 読む順

1. [信号をキャプチャして Wireshark で開く](capture.md): システムを起動してキャプチャを開き、Diameter の接続が確立する様子を見ます。
2. [UE が IMS に登録する流れを追う](registration.md): P-CSCF、I-CSCF、S-CSCF を通る REGISTER と、SIP Digest、Cx。加入のプロビジョニング、登録中の利用者へ新しいサービスプロファイルを送る手順、試験用の利用者だけを収容する設定も扱います。
3. [音声通話の流れを追う](call.md): 電話番号で別の UE に発信する INVITE と、ENUM、メディア中継
4. [SMS の流れを追う](sms.md): IP-SM-GW を通る SMS over IP と、その報告 (submit report、delivery report)
5. [MMTel AS の付加サービス](mmtel.md): 発信者番号などの識別子の通知、着信転送、規制と、Ut での設定。MMTel AS は業界では TAS (Telephony Application Server) や T-AS とも呼ばれます。
6. [MRF による音声ガイダンス、呼び出し音、会議](mrf.md): 規制した通話を拒否する前の音声ガイダンス、CAT、割込通話、3 者会議
7. [VoLTE の呼の流れ](volte.md): EPC スタブ、IMS-AKA、Rx でのポリシー制御と、プリコンディションを使った AMR-WB の通話
8. [IMS 網どうしを相互接続する](interconnect.md): 境界の IBCF と TrGW、トポロジーの秘匿、相互接続プロファイル、Diameter Edge Agent を通して網のあいだで送るショートメッセージ
9. [ラボで IMS を見る](lab.md): HEP のコピーから描くシーケンス図、加入者の一覧、ブラウザから操作する UE シミュレータ、アクセス網のベアラ、障害の注入
10. [アラームを OSS に通知する](oss.md): 運用者の網管理システム向けの OAM のインタフェース。3GPP の規定に従った、網全体のアラームの一覧、アラームの確認、アラームごとの通知を扱います。
11. [1 人の加入者の信号をトレースする](trace.md): OAM が S-CSCF と P-CSCF で起動する加入者のトレース。2 つのノードは、その加入者の呼だけを TS 32.423 のファイルに記録し、FTP で TCE に送ります。HEP のコピーとの違いも扱います。

略語は[用語集](../../glossary.md)で説明しています。

### 最初の手順書の UE はアクセス網を使わない

2 から 6 の手順書の UE は、固定のアクセスやパソコンで使うようなソフトフォンです。SIM カードも無線アクセスも使いません。Docker のネットワークで P-CSCF に直接接続し、SIP Digest で登録し、G.711 で通話します。そのため最初の手順書では、EPC、IMS-AKA、音声ベアラの確立待ちを除いて、IMS の動作だけを追えます。

携帯電話では、登録や通話の前と途中に、ほかの手順も必要です。携帯電話は、EPC にアタッチして IP アドレスと P-CSCF のアドレスを受け取り、USIM の鍵で IMS-AKA の登録をし、着信側の UE を呼び出す前に、音声ベアラが確立するのを待ちます。[VoLTE の呼の流れ](volte.md)は、最初の手順書の流れに、これらの手順を追加して説明します。

## 最初のコマンド

リポジトリのルートで実行します。最初のビルドには数分かかります。

```sh
docker compose up -d --build
docker compose run --rm ue register -deregister-after 5s
```

1 つ目のコマンドで、ノードとキャプチャが起動します。2 つ目を実行する前に、I-CSCF と S-CSCF が HSS との Diameter の接続を確立するまで待ちます。HSS が接続を受け付ける前に起動したノードは、30 秒後 (Tc、RFC 6733 2.1) に再接続を試みるので、最長で 1 分ほどかかります。接続が確立すると、`docker compose logs scscf | grep I-Open` が 1 行を表示します。2 つ目のコマンドは、加入者 1 を登録し、5 秒後に登録を解除します。そのあと、`captures/` の最新のファイルを Wireshark で開きます。開き方は[信号をキャプチャして Wireshark で開く](capture.md)にあります。

## 片付け

どの手順書でも、最後に、起動したコンテナをすべて止めます。

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

このコマンドはイメージを残すので、次の手順書をビルドし直さずに始められます。手順書をすべて終えたら、イメージも削除します。

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down --rmi all -v --remove-orphans
```

キャプチャのファイルは、削除するまで `captures/` に残ります。

下の[冗長構成](#利用者の状態をノードの外の保存先に置く)や [H.248](#メディア中継ノードを-h248-で制御する) のように、`COMPOSE_FILE` でオーバーライド用のファイルを重ねて起動したときは、変数を設定したまま片付けます。`docker compose` は、起動したときと同じファイルを読んで、止めるコンテナと削除するボリュームを決めるためです。片付けたら、変数の設定を解除します。

```sh
unset COMPOSE_FILE COMPOSE_PATH_SEPARATOR
```

変数が残っていると、同じシェルで次の手順書の `docker compose` を実行したときも、同じオーバーライド用のファイルを読みます。

## Compose のプロジェクトが起動するもの

`docker compose up` は次のサービスを起動します。IMS のノードはすべて同じイメージで動き、`deploy/compose/` にある各ノードの設定ファイルが役割を決めます。

| サービス | アドレス | 何か |
| --- | --- | --- |
| `dns` | 172.28.0.2 | ホーム網のドメインの DNS。NAPTR、SRV、A のレコードと ENUM。 |
| `hss` | 172.28.0.10 | HSS のスタブ。CSCF とは Cx、アプリケーションサーバーとは Sh、SMS のサービスセンタと IP-SM-GW とは S6c で通信します。 |
| `icscf` | 172.28.0.20 | I-CSCF。 |
| `scscf` | 172.28.0.30 | S-CSCF。 |
| `pcscf` | 172.28.0.40 | P-CSCF。 |
| `agw` | 172.28.0.50 | IMS-AGW の役割のメディア中継ノード。P-CSCF が制御します。 |
| `lab` | 172.28.0.60 | http://localhost:8080 のラボと、HEP の収集先。 |
| `oam` | 172.28.0.65 | OAM のサーバー。ノードを保守用の API で、加入者を HSS のプロビジョニング API で操作します。 |
| `tce` | 172.28.0.67 | TCE (Trace Collection Entity)。TS 32.423 のトレースのファイルを FTP で受信し、Trace Reference ごとに保存します。 |
| `ipsmgw` | 172.28.0.70 | IP-SM-GW。SMS over IP のアプリケーションサーバーです。 |
| `sc` | 172.28.0.71 | SMS のサービスセンタ。ショートメッセージを保存し、配達します。 |
| `mmtel` | 172.28.0.75 | MMTel AS。付加サービスのアプリケーションサーバーです。 |
| `epc` | 172.28.0.80 | PCRF を含む EPC のスタブ。VoLTE の UE が使います。 |
| `mrfc` | 172.28.0.85 | MRFC。MRF の制御を担当します。 |
| `mrfp` | 172.28.0.86 | MRFP。メディアの再生とミキシングを担当します。 |
| `capture` | ホストのネットワーク | tcpdump。キャプチャのファイルを `captures/` に書きます。 |

### プロファイル

UE のサービスにはプロファイルを指定してあるので、`docker compose up` では起動しません。

| プロファイル | サービス | 動かし方 |
| --- | --- | --- |
| `ue` | `ue`、`ue2`、`ue3`、`softphone` | `docker compose run --rm ue register` のように、1 回のコマンドごとに動かします。`softphone` には、このプロジェクトとは別に開発された、ソフトフォンの pjsua と、SIP の試験ツールの SIPp が入っています。 |
| `phones` | `phone1`、`phone2`、`phone3` | 常に動いたままで、ラボから操作します。`docker compose --profile phones up -d` で起動します。 |
| `volte` | `volte10`、`volte12` | VoLTE の UE です。`phones` と同じく起動したままになります。`docker compose --profile volte up -d` で起動します。 |
| `oss` | `oss` | OSS のスタブです。OAM からアラームの通知を受け、OSS の要求を送ります。`docker compose --profile oss up -d` で起動します。 |

`ue` と `phones` は同じ加入者を使うので、一度にどちらか一方だけを動かします。

### 加入者、UE、サービスの対応

この網の試験用の加入者は `deploy/compose/hss.yaml` に、網間接続の手順書で使う網 B の加入者は `deploy/interconnect/b/hss.yaml` にあります。手順書では、加入者 1 の UE を UE 1 と呼ぶように、使っている加入者の番号で UE を呼びます。コマンドやラボのカードの説明で必要なときは、サービスの名前をそのまま書きます。2 つの網を扱うときは、網の文字を先に付けます。UE A1 は網 A の UE 1 で、UE B1 は網 B の 1 人目の加入者の UE です。網 B のサービスの名前は `scscf-b` のように `-b` で終わり、UE の名前の数字は加入者の番号です。

| 加入者 | IMPI (private identity) | 番号 | サービス | 手順書での呼び名 |
| --- | --- | --- | --- | --- |
| 1 | `001010000000001@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0101 | `ue`、`phone1` | UE 1、網間接続の手順書では UE A1 |
| 2 | `001010000000002@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0102 | `ue2`、`phone2` | UE 2、網間接続の手順書では UE A2 |
| 3 | `001010000000003@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0103 | `ue3`、`phone3` | UE 3 |
| 4 | `+12025550104@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0104 | `softphone` (pjsua) | pjsua |
| 10 | `001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0110 | `volte10` | `volte10` |
| 11 | `001010000000011@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0111 | `softphone` (SIPp) | SIPp |
| 12 | `001010000000012@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0112 | `volte12` | `volte12` |
| 網 B の 1 | `001020000000001@ims.mnc002.mcc001.3gppnetwork.org` | +1-202-555-0151 | `ue-b1` | UE B1 |
| 網 B の 2 | `001020000000002@ims.mnc002.mcc001.3gppnetwork.org` | +1-202-555-0152 | `ue-b2` | UE B2 |

### どのノードでも動いていないコード

`internal` の下のパッケージには、リポジトリにはあっても、上のどのノードでも使っていないものがあります。`cmd` のどのバイナリにも組み込まれていないので、キャプチャには現れません。それぞれのパッケージの説明にも、そう書いてあります。

| パッケージ | 何か |
| --- | --- |
| `fivegc`、`n5`、`nhss`、`sbi` | 5GS 側の実装です。5GC のスタブ、PCF の N5 のポリシー API、HSS のサービスベースのインタフェース、それらの API の共通部分が入っています。 |
| `nas` | IMS を通らない SMS です。UE と MME (5GS では AMF) のあいだでショートメッセージを運ぶ NAS のメッセージです。 |
| `h248/h248test`、`kvstore/storetest`、`openapitest`、`rtptest` | 試験だけが使うヘルパーです。 |
| `yamledit` | 設定ファイルのテキストを、コメントを残したまま直接書き換えます。`deploy/compose` のコピーを `deploy/k8s` と `deploy/interconnect` に書き出すジェネレーターが使います。 |

### HTTP の API

ノードは、SIP と Diameter のほかに HTTP でも通信します。各ノードの保守用の API、OAM の API と OSS 向けの OAM のインタフェース、HSS のプロビジョニング API、TCE の API、ラボ、UE シミュレータ、メディア中継ノードの API です。どれが 3GPP の仕様に従い、どれがこのプロジェクト独自のものかを、それぞれの OpenAPI のファイルとともに [HTTP の API](apis.md) にまとめています。

## ほかの構成で動かす

| ディレクトリ | 内容 |
| --- | --- |
| [deploy/chaos](../../../deploy/chaos/README.ja.md) | 意図的に障害を発生させます。ノードの停止や一時停止、パケットの損失、ネットワークの分断を扱います。 |
| [deploy/observability](../../../deploy/observability/README.ja.md) | Compose のプロジェクトと一緒に Prometheus と Grafana を動かします。 |
| [deploy/k8s](../../../deploy/k8s/README.ja.md) | 同じ IMS を、kind で作った手元の Kubernetes のクラスタで動かします。 |
| [deploy/cloud](../../../deploy/cloud/README.ja.md) | クラウドのリソースの定義です。適用すると料金がかかります。 |

### 利用者の状態をノードの外の保存先に置く

`deploy/redundancy/redundancy.yaml` は、プロジェクトに Valkey のサーバーを追加し、利用者の状態を管理するノードの設定に、その保存先を指定する `store` の節を追加します。対象は HSS、S-CSCF、P-CSCF、IP-SM-GW、SMS のサービスセンタ、MMTel AS、MRFC と、2 つのメディア中継ノード (IMS-AGW と MRFP) です。`compose.yaml` にこのファイルを重ねて起動します。

```sh
export COMPOSE_FILE=compose.yaml:deploy/redundancy/redundancy.yaml COMPOSE_PATH_SEPARATOR=:
docker compose up -d --build
```

手順書のコマンドは、どれもこの構成でそのまま使えます。この変数が無いシェルでは、`docker compose` のたびに `-f compose.yaml -f deploy/redundancy/redundancy.yaml` を付けます。ノードのアドレスも、`store` の節を除く設定も、やり取りするメッセージも変わらないので、キャプチャは手順書のとおりに読めます。変わるのは、各ノードが状態を保存する場所です。

UE を登録する前に、[最初のコマンド](#最初のコマンド)と同じく、I-CSCF と S-CSCF が HSS との Diameter の接続を確立するまで待ちます。`docker compose logs icscf | grep I-Open` と `docker compose logs scscf | grep I-Open` が、それぞれ 1 行を表示すれば、接続は確立しています。そのあとで、登録したままの UE をバックグラウンドで動かします。

```sh
docker compose run -d --name registered-ue ue register
```

`-deregister-after` を付けない `ue register` は、停止するまで登録を維持します。登録が完了する前に保存先を読むと、登録のキーがまだ無いことがあるので、UE のログに登録の完了が出力されるまで待ちます。`docker logs registered-ue | grep '"msg":"registered"'` が 1 行を表示すれば、登録は完了しています。そのあとで、保存先のキーを読みます。

```sh
docker compose exec valkey valkey-cli --scan --pattern 'ims:*'
```

キーを見ているあいだも、登録は残っています。キーは、この構成のプレフィックス、書き込んだ役割、項目の種類、項目を検索するための名前を、この順に `:` でつないだものです。その中に、次の 3 つがあります。どれも、加入者 1 のプライベートユーザ識別子で検索するキーです。

```text
ims:hss:subscriber:001010000000001@ims.mnc001.mcc001.3gppnetwork.org
ims:scscf:registration:001010000000001@ims.mnc001.mcc001.3gppnetwork.org
ims:pcscf:reg-subscription:001010000000001@ims.mnc001.mcc001.3gppnetwork.org
```

名前の中に SIP の URI や Call-ID のように `:` が入るときは、`%3A` と書きます。キーの区切りと区別するためです。項目は、値とバージョンをフィールドに持つハッシュとして保存され、値は JSON です。

```sh
docker compose exec valkey valkey-cli hget \
  ims:scscf:registration:001010000000001@ims.mnc001.mcc001.3gppnetwork.org value
```

これは、保存先を設定しなければ、S-CSCF が自分のメモリに保持する登録の情報です。UE の Contact、登録の期限、HSS が Cx で送った利用者のプロファイルが入っています。`docker stop registered-ue` を実行すると UE は登録を解除し、次に `--scan` を実行したときには、登録のキーが無くなっています。HSS の加入者のキーはそのまま残ります。

同じ名前とアドレスで作り直したノードは、保存先の状態から処理を続けます。既定の構成との違いは [P-CSCF を作り直したあとの着信](registration.md#p-cscf-を作り直したあとの着信)で説明します。終わったら、変数を設定したまま、手順書と同じように片付けます。

```sh
docker rm registered-ue
docker compose --profile ue down -v --remove-orphans
unset COMPOSE_FILE COMPOSE_PATH_SEPARATOR
```

`-v` を付けると、ノードと一緒に保存先のボリュームも削除されます。次に起動したときの保存先は空です。保存先のボリュームは `deploy/redundancy/redundancy.yaml` で定義しているので、変数の設定は片付けたあとで解除します。

### メディア中継ノードを H.248 で制御する

メディア中継ノードは、呼を扱うノードが外から制御するメディアゲートウェイです。既定の構成では、P-CSCF が、このプロジェクト独自の HTTP の制御 API を使って制御します。`deploy/h248/h248.yaml` を使うと、制御のプロトコルを H.248 (ITU-T H.248.1) に切り替えられます。H.248 はメディアゲートウェイの制御の標準のプロトコルで、3GPP は、この参照点 Iq での使い方をプロファイルとして規定しています (TS 29.334)。制御の手順は同じなので、変わるのは 2 つのノード間の制御のメッセージだけで、通話のほかの部分は変わりません。このファイルを `compose.yaml` の上に重ねて起動します。

```sh
export COMPOSE_FILE=compose.yaml:deploy/h248/h248.yaml COMPOSE_PATH_SEPARATOR=:
docker compose up -d --build
```

手順書のコマンドは、どれもこの構成でそのまま使えます。変数を設定していないシェルでは、`docker compose` のたびに `-f compose.yaml -f deploy/h248/h248.yaml` を付けます。

変わる節は 2 つです。P-CSCF は、`media_relays` の代わりに `h248` を読みます。

```yaml
pcscf:
  h248:
    listen: 0.0.0.0:2944
```

この設定には中継ノードを書きません。中継ノードの側から P-CSCF に登録し、P-CSCF は、コンテキストの ID から、そのコンテキストがある中継ノードを判断します。そのため、このファイルを変えずに中継ノードを増やしたり減らしたりできます。ただし、中継ノードが登録する P-CSCF は 1 台だけで、その中継ノードのコンテキストを変更したり解放したりできるのも、その P-CSCF だけです。そのため、この方法でメディアを制御する P-CSCF は 1 台で動かします。上の構成の `store` を一緒に設定すると、P-CSCF は設定のエラーとして拒否します。コンテキストを解放できない P-CSCF に呼の信号が届くのを防ぐためです。メディア中継ノードは、HTTP の API のアドレスである `control` の代わりに `h248` を読み、HTTP の API は提供しなくなります。

```yaml
agw:
  h248:
    listen: 0.0.0.0:2944
    host: agw.ims.mnc001.mcc001.3gppnetwork.org
    controller: pcscf.ims.mnc001.mcc001.3gppnetwork.org:2944
```

ポート 2944 は、H.248 をテキストで符号化するときの標準のポートです。メッセージは暗号化しないので、Wireshark はこれを `megaco` としてデコードします。まず[音声通話の流れを追う](call.md#発信する)の手順で 1 回通話してから、次のコマンドで H.248 の制御を見ます。

```sh
docker compose exec capture sh -c 'tshark -r "$(ls -t /captures/ims-*.pcap | head -n 1)" -Y megaco'
```

出力には、2 つのノード間の制御の、最初から最後までのメッセージが表示されます。

- 中継ノードからの `ServiceChange=ROOT`。起動したことと、コンテキストが 1 つも無いことを P-CSCF に通知するメッセージです。P-CSCF は応答で登録を受け付けます。`ROOT` は、ゲートウェイ全体を表すターミネーションです。
- P-CSCF からの `Modify=ROOT`。P-CSCF からのメッセージが一定の時間届かなかったら報告するように、中継ノードに要求します。
- P-CSCF からの `ROOT` への `AuditValue`。10 秒ごとに、問い合わせる項目を指定せずに送ります。ほかに送るメッセージが無いときに、互いの動作を確認するためのメッセージです。
- 通話ごとの `Add=ip/1/access/$` と `Add=ip/1/core/$`。1 つのトランザクションに 2 つ入っています。P-CSCF は、アクセス側とコア側のターミネーションが入ったコンテキストの作成を要求します。`$` は、識別子、アドレス、ポートを中継ノードが選ぶことを表します。中継ノードは選んだ値を応答で返し、P-CSCF はそのアドレスとポートを、転送する SDP に書きます。HTTP の API のときと同じです。
- `Modify=ip/1/access/…` と `Modify=ip/1/core/…`。それぞれのターミネーションに、相手がメディアを受信するアドレスとポートを設定します。値は相手の SDP から取り出します。
- 通話が終わるときの `Subtract=*`。コンテキストの 2 つのターミネーションを一度に解放します。

HTTP の API での同じ通話は[音声通話](call.md)にあります。2 つのキャプチャを比べると、同じ通話の制御を、H.248 の `Add`、`Modify`、`Subtract` と、HTTP の API の要求とで見比べられます。

終わったら、変数を設定したまま片付け、そのあとで変数の設定を解除します。

```sh
docker compose --profile ue down -v --remove-orphans
unset COMPOSE_FILE COMPOSE_PATH_SEPARATOR
```

## 構成全体に共通する方針

どの手順書でも、次のことは変わりません。

- **既定では信号を暗号化しません。** 鍵や追加の設定が無くても、Wireshark はキャプチャの SIP、Diameter、DNS のメッセージをすべてデコードします。
- **ノードは標準のポート番号を使います。** SIP は 5060、Diameter は 3868、DNS は 53 です。そのため Wireshark は、ポートから正しいディセクタを選びます。
- **役割は設定で決まります。** IMS のすべての役割を 1 つのイメージで動かします。P-CSCF、I-CSCF、S-CSCF、アプリケーションサーバーなどのどれになるかは、ノードの設定ファイルが決めます。1 つのノードが複数の役割を兼ねることもできます。
- **1 つの役割を複数台で動かせます。** 商用網は役割ごとに多くのノードを動かします。この実装の役割も、複数台で動かせるように作っています。Compose のプロジェクトでは、メッセージを追うのに十分な、役割ごとに 1 台の構成にしています。

  Cx か Sh で HSS に接続するノードの設定では、`peers` に HSS のインスタンスを複数書けます。インスタンスごとに別の `origin_host` と、`kind: hss` を指定します。`kind` は、同じノードの P-CSCF が Rx で接続する `kind: pcrf` のピアと区別するための設定です。どのインスタンスもすべての加入者を扱うので、ノードは、接続が確立しているインスタンスのうち、設定で先に書いたものへ要求を送ります。そのインスタンスが応答しないとき、接続が閉じたとき、DIAMETER_TOO_BUSY を返したときは、次のインスタンスへ同じ要求を再送します。再送する要求では、Diameter のヘッダの T ビットを 1 にします。受け取ったインスタンスは、T ビットから、最初のインスタンスがまだ処理している要求の重複かもしれないと判断できます (RFC 6733 5.5.4)。

  S-CSCF は、利用者を担当する HSS のインスタンスが分かると、その登録についての要求の Destination-Host に、そのインスタンスの名前を入れます (TS 29.229 5.5)。Destination-Host を指定した要求はそのインスタンスにだけ届き、ほかのインスタンスは代わりに応答できません。そのため、開始した登録の処理は、最初に応答したインスタンスで続きます。そのインスタンスが停止すると、利用者は登録をやり直す必要があります。やり直した登録の処理は、そのとき応答したインスタンスで始まります。
- **利用者の状態の保存先は設定で決まります。** 利用者の状態を管理する役割は、`Store` のインタフェースを通して状態を保存します。役割ごとに保存する状態は次のとおりです。

  | 役割 | `Store` に保存する状態 |
  | --- | --- |
  | S-CSCF | 登録の状態。 |
  | P-CSCF | UE ごとの IP アソシエーションと、その UE の登録の状態への購読。 |
  | HSS | 加入者のデータと、保守用の API で変更する設定。 |
  | IP-SM-GW | 配達中のショートメッセージ。 |
  | SMS のサービスセンタ | 配達待ちのショートメッセージ (宛先ごと)。 |
  | MMTel AS | 呼と、フォーカスとして管理する会議。会議には参加者と購読も含む。 |
  | IBCF | 呼。 |
  | MRFC | 会議ごとの、ミキシングをする MRFP とコンテキスト。 |
  | メディア中継ノード | RTP のポートを開いているコンテキスト。 |

  設定ファイルの `store` の節で種類に `valkey` を指定したノードは、その節に書いた Valkey のサーバーに状態を保存します。同じ名前で再作成したノードは、前のノードが保存した状態をそこから読み込みます。この手順書で使う Compose のプロジェクトのように `store` の節が無ければ、ノードは状態を自分のプロセスのメモリに保存し、プロセスが終わると状態は失われます。

  S-CSCF、HSS、IP-SM-GW は、利用者ごとのロックも保存先に置きます。そのため、1 人の利用者の登録や加入者のデータを同時に処理するノードは、役割ごとに 1 台だけになります。ほかのノードは、その間もほかの利用者を扱えます。

  登録や、その登録への購読の有効期限のように、期限が来たときに処理が必要な時刻も、状態と一緒に保存します。各ノードは 1 秒ごとに期限の過ぎた項目を探し、見つけた項目を自分で処理します。そのため、停止したノードの代わりに起動したノードが、停止したノードの管理していた期限を処理できます。
