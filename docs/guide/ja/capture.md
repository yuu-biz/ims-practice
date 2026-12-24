# 信号をキャプチャして Wireshark で開く

[English](../en/capture.md)

> ブリッジ上の SIP と、ノードがラボに送る HEP の中に、同じ INVITE が現れます。HEP のほうは、ノードがラボに送るコピーです。

このプロジェクトのノードはすべて 1 つの Docker のネットワークで通信します。キャプチャ用のコンテナがこのネットワークの通信をすべて記録するので、ノード間のやり取りの全体が 1 つのファイルに入ります。

## 始める前に

- Docker と Docker Compose が動いていること。
- Wireshark がインストールされていること。

## システムを起動する

リポジトリのルートで次のコマンドを実行します。

```sh
docker compose up -d --build
```

キャプチャ用のコンテナが最初に起動し、ノードはそのあとで起動します。そのため、ノードが最初に送るメッセージもキャプチャに入ります。

## キャプチャのファイルを開く

キャプチャ用のコンテナは起動するたびに `captures/` に新しいファイルを作ります。ファイル名は UTC の起動時刻で、たとえば `captures/ims-20261119T042120Z.pcap` です。

1. Wireshark の **File > Open** で、最新のファイルを開きます。
2. 表示フィルタの入力欄に `diameter` と入力し、Enter キーを押します。
3. メッセージをシーケンス図で見るには、**Statistics > Flow Graph** を選びます。

キャプチャの途中でもファイルを開けます。新しいパケットを見るには、ファイルを開き直すか、**View > Reload** を選びます。

## 通信をライブで見る

パケットをリアルタイムで見るには、キャプチャを Wireshark にストリーミングします。

- Git Bash では `scripts/capture-live.sh` を実行します。`wireshark` が `PATH` に無いときは、先に `WIRESHARK` に実行ファイルのフルパスを設定します。
- PowerShell 7.4 以降では `scripts/capture-live.ps1` を実行します。`-Wireshark <パス>` を指定しなければ、`C:\Program Files\Wireshark\Wireshark.exe` を使います。

## ノードの起動時に見えるメッセージ

各ノードのアドレスは次のとおりです。「サービス」の列は `compose.yaml` での名前です。プロファイルのあるノードは `docker compose up` では起動しません。`--profile <名前>` でプロファイルごと起動するか、UE は `docker compose run --rm <サービス>` で実行します。

| ノード | サービス | アドレス | プロファイル |
| --- | --- | --- | --- |
| DNS | `dns` | 172.28.0.2 | |
| HSS | `hss` | 172.28.0.10 | |
| I-CSCF | `icscf` | 172.28.0.20 | |
| S-CSCF | `scscf` | 172.28.0.30 | |
| P-CSCF | `pcscf` | 172.28.0.40 | |
| メディア中継ノード (IMS-AGW) | `agw` | 172.28.0.50 | |
| ラボ | `lab` | 172.28.0.60 | |
| OAM のサーバー | `oam` | 172.28.0.65 | |
| OSS のスタブ | `oss` | 172.28.0.66 | `oss` |
| TCE (Trace Collection Entity) | `tce` | 172.28.0.67 | |
| IP-SM-GW | `ipsmgw` | 172.28.0.70 | |
| SMS のサービスセンタ | `sc` | 172.28.0.71 | |
| MMTel AS | `mmtel` | 172.28.0.75 | |
| EPC スタブ (PCRF スタブを含む) | `epc` | 172.28.0.80 | |
| MRFC | `mrfc` | 172.28.0.85 | |
| MRFP | `mrfp` | 172.28.0.86 | |
| UE シミュレータ (加入者 1) | `ue` | 172.28.0.100 | `ue` |
| UE シミュレータ (加入者 2) | `ue2` | 172.28.0.101 | `ue` |
| pjsua と SIPp | `softphone` | 172.28.0.102 | `ue` |
| UE シミュレータ (加入者 3) | `ue3` | 172.28.0.103 | `ue` |
| ラボが操作する UE シミュレータ (加入者 1) | `phone1` | 172.28.0.110 | `phones` |
| ラボが操作する UE シミュレータ (加入者 2) | `phone2` | 172.28.0.111 | `phones` |
| ラボが操作する UE シミュレータ (加入者 3) | `phone3` | 172.28.0.112 | `phones` |
| VoLTE の UE (加入者 10) | `volte10` | 172.28.0.120 | `volte` |
| VoLTE の UE (加入者 12) | `volte12` | 172.28.0.121 | `volte` |

`capture` サービスにはアドレスがありません。ホストのネットワークをそのまま使い、ブリッジ `ims0` のパケットを記録します。

次の 6 つのノードが、「サーバー」の列のノードの TCP ポートに、Diameter の接続を合わせて 7 本確立します。IP-SM-GW は HSS と SC に 1 本ずつ接続します。

| クライアント | サーバー | アプリケーション | ポート |
| --- | --- | --- | --- |
| `icscf` | `hss` | Cx | 3868 |
| `scscf` | `hss` | Cx | 3868 |
| `ipsmgw` | `hss` | Sh、S6c | 3868 |
| `ipsmgw` | `sc` | SGd | 3868 |
| `sc` | `hss` | S6c | 3868 |
| `mmtel` | `hss` | Sh | 3868 |
| `pcscf` | `epc` | Rx | 3868 |

PCRF スタブは `epc` ノードの中にあります。P-CSCF の Rx の接続先は、HSS ではなくこの PCRF スタブです。フィルタ `diameter` で、次のメッセージが見えます。

| メッセージ | 送信元 | 意味 |
| --- | --- | --- |
| Capabilities-Exchange Request (CER) | I-CSCF、S-CSCF、IP-SM-GW、SC、MMTel AS、P-CSCF | 接続を開始した側が、自分の識別子 (Origin-Host など) と、対応するアプリケーションを通知する。I-CSCF と S-CSCF は Cx、IP-SM-GW は Sh と S6c と SGd、SC は S6c と SGd、MMTel AS は Sh、P-CSCF は Rx。 |
| Capabilities-Exchange Answer (CEA) | HSS、SC、EPC スタブ | 接続を受けた側が Result-Code 2001 (DIAMETER_SUCCESS) で応答し、対応するアプリケーションを示す。HSS は Cx と、AS が使う Sh と、ショートメッセージの SC と IP-SM-GW が使う S6c (TS 29.338) を示す。SC は IP-SM-GW に応答し、S6c と SGd を示す。PCRF スタブは Rx を示す。 |
| Device-Watchdog Request と Answer (DWR、DWA) | どちらの側からも | 約 30 秒間なにも受け取らなかった側が、ピアが動作しているかを確かめる。30 秒は監視タイマーの既定値で (RFC 3539 3.4.1 [1])、タイマーごとに最大 2 秒早まったり遅れたりする。 |
| Disconnect-Peer Request と Answer (DPR、DPA) | 停止するノード | 接続を閉じる前に、切断することをピアに通知する。 |

S-CSCF の停止時には S-CSCF が Disconnect-Cause `REBOOTING` を付けた DPR を送り、HSS が DPA で応答します。再起動後、最初に見えるのは新しい接続の CER と CEA です。

このやり取りを記録するには、キャプチャ中に S-CSCF を停止します。

```sh
docker compose stop scscf
```

続いて `docker compose start scscf` で S-CSCF を再び起動します。

これらのメッセージは RFC 6733 (Diameter の基本プロトコル) で規定されています。ウォッチドッグは RFC 3539 に従っています。

Diameter の接続では、仕様の次の部分を省いています。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| Diameter、TS 29.229 5.4 と TS 29.329 5 | 規定では Cx と Sh のトランスポートは SCTP だが、どの接続も TCP を使う。Rx も TCP を使うが、TS 29.214 5.2 は Rx のトランスポートを基本プロトコルの規定に任せているので、Rx については省略に当たらない。 | RFC 6733 2.1 では、基本プロトコルのトランスポートに TCP と SCTP のどちらも使える。また、SCTP と違って、TCP は、このプロジェクトのコンテナを動かすどのマシンでも使えるため。 |
| Diameter、RFC 6733 5.4.3 | Disconnect-Cause が `BUSY` か `DO_NOT_WANT_TO_TALK_TO_YOU` の DPR を受けたノードは、ピアが再び接続を受け付けられるようになっても、自分が再起動するまでそのピアに再接続しない。 | この条項は、再接続しないことを推奨しているが、いつから再接続してよいかを規定していないため。このプロジェクトのノードが送るのは `REBOOTING` だけなので、この動作になるのは、ピアが別の実装のときだけである。 |

## SMS over IP の表示フィルタ

SMS は SIP の MESSAGE のボディに入れて運びます。ボディのメディアタイプは `application/vnd.3gpp.sms` です。Wireshark はこのボディを設定なしでデコードします。RP 層 (TS 24.011) は `GSM A-I/F RP` のディセクタが、その中の TPDU (TS 23.040) とテキストは `GSM SMS` のディセクタが表示します。

| フィルタ | 表示されるもの |
| --- | --- |
| `sip.Content-Type == "application/vnd.3gpp.sms"` | SMS か配信報告などの報告を運ぶ MESSAGE のすべて。 |
| `gsm_a.rp.msg_type == 0x00` | UE からの RP-DATA、つまり UE が送る SMS。`0x01` は UE への RP-DATA、`0x02` と `0x03` は UE からと UE への RP-ACK、`0x04` と `0x05` は RP-ERROR。 |
| `gsm_sms.tp-mti == 1` | UE からの SMS-SUBMIT と、UE への SMS-SUBMIT-REPORT。`0` は SMS-DELIVER と SMS-DELIVER-REPORT、`2` は SMS-STATUS-REPORT。同じ値になる 2 つは、送信の向きで区別する。 |
| `gsm_sms.sms_text contains "Hello"` | そのテキストを含む SMS。GSM 7 ビットのアルファベットでも UCS2 でも使える。 |
| `gsm_sms.tp-da == "12025550102"` | その番号宛ての SMS。 |
| `sip.In-Reply-To` | submit report と delivery report。どちらも、その報告の元になった MESSAGE を示す。 |
| `diameter.cmd.code == 306 \|\| diameter.cmd.code == 307` | Sh のメッセージ (アプリケーション 16777217)。UDR と UDA、PUR と PUA。 |

`scripts/e2e-sms.sh` は、この表のフィルタをすべて、SMS のシナリオのキャプチャに適用します。フレームが 1 つも見つからないフィルタがあれば、試験は失敗します。送った SMS のフレームの一覧は `e2e-out/sms-ladder.txt` に書き出します。

## ESP の中の SIP を読む

VoLTE の UE と P-CSCF のあいだの信号は、IPsec の ESP で保護できます。[VoLTE の呼の流れ](volte.md#esp-をかけた-sec-agree)の構成で ESP を有効にします。ペイロードは暗号化されていないので、SIP は平文のまま入っていますが、Wireshark に ESP のペイロードをデコードさせる設定が 1 つ必要です。設定するまで、これらのパケットは `ESP (SPI=0x...)` としか表示されず、`sip` の表示フィルタにも一致しません。

**Edit > Preferences > Protocols > ESP** で **Attempt to detect/decode NULL encrypted ESP payloads** にチェックを入れます。Wireshark はアルゴリズムが使う完全性チェック値の長さ (12、16、24、32 オクテット) を順に試してペイロードの終わりを判定し、中のメッセージをデコードします。VoLTE の手順書には、別の方法もあります。長さを Wireshark に判定させる代わりに、完全性のアルゴリズムを **ESP SAs** の行で指定し、保護ポートを TCP の SIP としてデコードさせるオプションを使う方法です。

同じ構成で、信号を暗号化することもできます。[秘匿までかけた ESP](volte.md#秘匿までかけた-esp)で有効にします。暗号化すると、上のどちらの方法でも SIP は表示されません。完全性チェック値の長さが合っていても、ペイロードが暗号文だからです。その構成の P-CSCF は、鍵をキャプチャと同じディレクトリのファイルに書き出します。鍵を Wireshark に設定する方法は、その節にあります。

## ラボに送るコピー (HEP)

ノードは送受信した SIP と Diameter のメッセージのコピーを、UDP のポート 9060 で受信するラボにも送れます。コピーの形式は HEP (Homer Encapsulation Protocol) のバージョン 3 です。ノードの設定に `hep: {collector: lab:9060}` のような `hep` の項目があると、ノードはコピーを送ります。UE シミュレータは `-hep lab:9060` を指定すると送ります。どちらも無ければ、何も送りません。

ラボは呼の信号の経路上に無いので、ラボがまだ起動していないなどの理由で `collector` の名前を解決できなくても、ノードは起動します。ノードは警告をログに出し、そのあいだのコピーは破棄します。コピーを送れないあいだは、最短でも 5 秒の間隔を空けて、名前解決を再試行します。そのため、あとから起動したラボにもコピーが届きます。

- コピーもポート 9060 宛ての UDP パケットとしてキャプチャのファイルに入ります。Wireshark には HEP をデコードする機能が標準では無いため、デコードするには [sipcapture/hep-wireshark](https://github.com/sipcapture/hep-wireshark) の Lua プラグインを入れます。SIP と Diameter のメッセージ自体は、プラグインが無くてもデコードされます。コピーを表示から外すには、フィルタ `not udp.port == 9060` を使います。
- SIP のコピーには、ネットワークを流れたとおりのメッセージが入ります。
- Diameter のコピーには、メッセージを JSON に変換したものが入り、プロトコルの種類は 0x38 の `DIAMETER (JSON)` です。HEP3 rev. 37 には、Diameter のメッセージをバイナリのまま運ぶためのプロトコルの種類が定義されていないためです。

HEP の符号化では仕様の次の部分を省いています。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| HEP3 rev. 37 の Generic chunk types | IPv6 のアドレス (チャンク 0x0005 と 0x0006)。 | このプロジェクトのノードはすべて IPv4 のアドレスを使うため。 |
| HEP のリポジトリの docs/HEP3-extended-packet-length.md | 65535 オクテットを超えるパケット用の 32 ビットの長さ。 | このプロジェクトの SIP と Diameter のメッセージは、この大きさよりはるかに小さいため。 |

## TCE に送るトレースのファイル (FTP)

OAM のトレースのジョブが動いているあいだ、S-CSCF と P-CSCF はトレース対象の加入者の記録を 1 件ずつファイルにして、172.28.0.67 の TCE に平文の FTP で送ります。FTP のコマンドは、ポート 21 へのコントロールコネクションで送ります。ファイルは、TCE が指定する 30000 から 30009 のどれかのポートへの、データコネクションで送ります。Wireshark はどちらも設定なしで解析し、`ftp || ftp-data` のフィルタで表示できます。トレースの起動からファイルの送信までの流れは [1 人の加入者の信号をトレースする](trace.md) で追います。

## システムを止める

- すべてのプロファイルのノードと UE を止め、イメージは残すときは `docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans` を実行します。ほかの手順書も最後に同じコマンドを実行するので、次の手順書をビルドし直さずに始められます。
- 手順書をすべて終えたら、ビルドで作ったイメージも削除します。

  ```sh
  docker compose --profile ue --profile phones --profile volte --profile oss down --rmi all -v --remove-orphans
  ```

キャプチャのファイルは削除するまで `captures/` に残ります。
