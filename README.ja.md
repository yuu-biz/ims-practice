# ims-practice

[English](README.md)

ims-practice は 3GPP の IMS（IP Multimedia Subsystem）を学習用に実装するプロジェクトです。手元のマシンで起動して、電話や SMS の最初の SIP メッセージから最後のメッセージまでを、Wireshark とラボで追えるようにします。ラボは、IMS を試しながらその動きを観察するための Web の画面です。

[図とコードを読む](docs/book/ja/README.md) · [信号の流れをスライドで見る](slides/README.ja.md) · [手元で起動する](docs/guide/ja/README.md#最初のコマンド)

## 学べること

コアネットワークを初めて学ぶ技術者のための教材です。次の 3 つを並べて見られるようにします。

- 端末の登録、通話、SMS のときに、どのノードがどのメッセージをどの順番で送るか。
- それぞれのメッセージが 3GPP 仕様のどこで規定されているか。
- 仕様の記述をコードでどう実装しているか。

動かさずに読むだけで学ぶには、[本](docs/book/ja/README.md)から始めます。入門は電話をかける体験から始まり、携帯網の知識を前提にしません。そのあと同じ流れをこの実装で追い、中級、上級へ進みます。図と短いコードで説明します。

## 現在の状態

UE シミュレータは SIP Digest で登録し、電話番号で別の UE に発信できます。呼は P-CSCF、S-CSCF、I-CSCF、ENUM、メディア中継ノードを通ります。SIP、Diameter、DNS、RTP のパケットは、すべてキャプチャで見られます。http://localhost:8080 のラボは、HEP の写しから呼と登録ごとのシーケンス図を描きます。HSS の加入者の一覧の表示と、UE シミュレータ `phone1`、`phone2`、`phone3` の操作もできます。UE どうしで SMS over IP のショートメッセージを送り合えます。MMTel AS は、識別子の通知、着信転送、規制などの付加サービスを提供し、UE はそれを Ut で設定します。VoLTE の UE は EPC のスタブに attach し、IMS-AKA で登録し、プリコンディションを使って AMR-WB で通話します。P-CSCF は通話ごとのメディアを Rx で PCRF に許可させます。

## 構成

```text
 UE シミュレータまたはソフトフォン
      │ SIP            │ RTP
      ▼                ▼
   P-CSCF ──────────► メディア中継（IMS-AGW の役割）
      │    制御
      ▼
   I-CSCF ──► S-CSCF ──► アプリケーションサーバー（IP-SM-GW、MMTel AS）
      │          │             │    │
      │          │         SGd │    ▼
      │          │             │  MRF（MRFC、MRFP）
      │          │             ▼
      │          │     SMS のサービスセンタ
      │          │             │ S6c
      └── Cx ────┴──► HSS スタブ ◄┘
```

- CSCF のすべての役割を 1 つのコンテナイメージで動かします。設定で役割を選ぶので、1 つのノードは P-CSCF、I-CSCF、S-CSCF のどれにもなれ、複数の役割を兼ねることもできます。
- HSS とアクセス網（EPC と PCRF）はスタブです。IMS からは Diameter の Cx、Sh、Rx などの本物のインタフェースに見えるので、IMS を変えずに本格的な実装と入れ替えられます。
- S-CSCF は iFC に従ってアプリケーションサーバーを呼び出します。SMS には IP-SM-GW を、着信転送や規制などの付加サービスには MMTel AS を呼び出します。IP-SM-GW は、SMS の Diameter のインタフェース（SGd と S6c）で、配達できるまでショートメッセージを預かるサービスセンタに各メッセージを渡します。
- ほかの IMS 網との境界では、IBCF と TrGW がトポロジーを隠し、メディアを中継します。
- 既定の設定では信号を暗号化しません。Wireshark が追加の設定なしで、すべてのメッセージをデコードできます。

## 必要な環境

- Docker と Docker Compose。基準にする環境は Windows の Docker Desktop です。
- Windows では Git Bash。手順書のコマンドと `scripts/` のスクリプトは POSIX のシェルで動くように書いてあります。Git Bash は `/captures/ue2-heard.wav` のように `/` で始まる引数を、自分のインストール先の下のパス（`C:/Program Files/Git/captures/ue2-heard.wav`）に書き換えます。書き換えたパスはコンテナの中に無いので、コンテナはそのファイルを開けません。手順書に沿って試す前に、端末ごとに一度、この書き換えを止めてください。

  ```sh
  export MSYS_NO_PATHCONV=1
  ```

  `scripts/` の e2e のスクリプトは自分でこの設定をします。
- Wireshark。キャプチャを読むのに使います。
- ホストの空いているポート。`docker compose up` は、P-CSCF の 5060/udp、ラボの 8080/tcp、メディア中継の 40000-40039/udp を、ホストのループバックアドレス 127.0.0.1 に公開します。
- 空いているアドレスの範囲。コンテナは 172.28.0.0/24 を使い、網間接続の手順書の 2 つの網は 172.28.1.0/24 と 172.28.2.0/24 を使います。これらの範囲が LAN、VPN、ほかの Docker のネットワークと重ならないようにしてください。
- 最初のビルドでのインターネットへの接続。ビルドは Alpine、Go、Node.js のベースイメージを Docker Hub から、ラボのパッケージを npm のレジストリから、Go のモジュールを Go のモジュールプロキシ（`proxy.golang.org`）から、SIPp、pjsua、tcpdump、tshark を Alpine のパッケージのミラーから取ってきます。

## 始め方

リポジトリのルートで次のコマンドを実行します。1 つ目のあと、I-CSCF と S-CSCF が HSS への Diameter の接続を開くまで待ちます。長くて 1 分ほどです。そのあと、2 つ目で UE を登録します。

```sh
docker compose up -d --build
docker compose run --rm ue register -deregister-after 5s
```

続きは[手順書](docs/guide/ja/README.md)にあります。最初のページに、読む順、片付けの方法、Compose のプロジェクトが起動するものをまとめています。

## ドキュメント

- [本](docs/book/ja/README.md)。読むだけで仕組みと設計の判断が分かるように書いた本文。電話の体験から最初の登録と通話までの入門、この実装で流れを追う部、中級、上級の読む順。
- [スライド](slides/README.ja.md)。本と同じ問いを、図と段階で見せる。
- [手順書](docs/guide/ja/README.md)。読む順、最初のコマンド、片付け、プロファイル、UE ごとの加入者。
- [用語集](docs/glossary.md)。IMS で使う略語の英語と日本語の説明。
- [開発の進め方](CONTRIBUTING.md)。コミットのルールと、開発の記録の一覧。

## ライセンス

コード、設定、スクリプトのライセンスは [Apache License 2.0](LICENSE) です。手順書、用語集、スライドのライセンスは [CC BY 4.0](LICENSE-docs) です。ほかの人が作った部品とデータのファイルは [NOTICE](NOTICE) にまとめました。

この 2 つのライセンスが許すのは、このリポジトリの著作物の利用です。ほかの人の特許の許諾は含みません。たとえば、3GPP の仕様の標準必須特許や、AMR、AMR-WB、EVS のコーデックの特許です。このコードをもとに製品を作るときは、要る特許の許諾を確かめてください。

このプロジェクトを使うことを、だれかに知らせる義務はありません。製品や商用のサービスで使ったときは、Issue で知らせてもらえるとうれしいです。
