# Trace Collection Entity

[English](README.md)

このパッケージは TS 32.421 4.2 の TCE（Trace Collection Entity）で、`ims` コマンドの役割 `tce` として動きます（`deploy/compose/tce.yaml`）。利用者をトレースする網のノードは、その利用者の信号のメッセージを記録し、Trace Recording Session ごとに TS 32.423 のトレースのファイルを 1 つ TCE に送ります。ファイルは Annex A の XML で、名前は B.1 に従います（パッケージ `tracefile`）。TCE はファイルを検査して置き、トレースを読む側に返します。

- `PUT /tce/v1/files/{fileName}` でファイルを受けます。TCE はファイルを TS 32.423 A.2.2 のスキーマで検査し、名前の Trace Reference、Trace Recording Session Reference、送り手の種類が、ファイルの中身と同じかを確かめます。すでにある名前で同じバイト列が届いたら、送り直されたファイルとして 200 を返します。違うバイト列なら 409 を返し、その名前のファイルは置いたままにします。
- ファイルは Trace Reference ごとのディレクトリに分け、設定の `tce.data_dir` のディレクトリの中の `<Trace Reference>/<ファイルの名前>` に置きます。ファイルの全体を一時のファイルに書いてから、名前にリンクします。リンクはすでにあるファイルを置き換えません。2 つのインスタンスが同じ名前のファイルを同時に置くと、先に置いたほうが残ります。そのため、TCE の複数のインスタンスが 1 つのディレクトリを共有できます。
- `GET /tce/v1/trace-sessions/{traceReference}/files` は Trace Reference ごとのファイルの一覧を、`.../files/{fileName}` は受けたままのファイルを、`.../files/{fileName}/messages` はファイルのメッセージを SIP の文とともに JSON で返します。`DELETE /tce/v1/trace-sessions/{traceReference}` は Trace Reference のファイルをすべて消します。
- API は [`openapi.yaml`](openapi.yaml) に書き、試験がハンドラーをこれと突き合わせます。

TCE のノードも保守用の API を持ち、OAM のインベントリに載ります。TCE は呼も登録も運ばないので、ドレインで待つものがありません。shut down を送ると、すぐに `LOCKED` になります。`LOCKED` のあいだはファイルを受けずに 503 を返し、置いてあるファイルは返し続けます。

```sh
go test ./internal/tce
go doc ./internal/tce
```

## このパッケージで簡略化していること

どの行の場所にも、コードに `SIMPLIFIED:` のコメントがあります。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| パッケージ `tce`、TS 32.421 5.5 | ファイルでの報告が求める、FTP か secure FTP でトレースのファイルを受けること。ファイルは HTTP の `PUT` で届きます。 | secure FTP はファイルを暗号化するので、キャプチャでファイルが読めなくなります。FTP は、ファイルごとに両端が張る 2 つ目の接続でファイルを運びます。`PUT` は TCE の待ち受けへの 1 つの接続でファイルを運びます。この構成でノードとその管理の仕組みのあいだにあるほかのインタフェースと同じです。 |
| パッケージ `tce`、TS 32.422 4.12 | Trace failure notification のファイルを受けること。網のノードは、Trace Session か Trace Recording Session の開始か停止に失敗したときに、このファイルを TCE に送ります。 | この構成のノードはこのファイルを送りません。起動と停止の失敗は、保守用の API の答えで OAM に返ります。 |
| パッケージ `tce`、TS 32.600 4.2.1.1 | API の認証と認可。網の構成を変えられるのは権限を持つ運用者だけで、ファイルには網がトレースした利用者の信号が入っています。待ち受けに届くクライアントは誰でも、ファイルを置き、読み、Trace Session のファイルを消せます。 | 待ち受けは、ノードの保守用の API の待ち受けと同じく、ノードのネットワークにだけあり、ホストのアドレスにはありません。また、このプロジェクトのインタフェースは、キャプチャを読めるようにすべて平文で動きます。 |
