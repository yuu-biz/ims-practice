# トレースのファイル

[English](README.md)

このパッケージは TS 32.423 のトレースのファイルを書いて読み、ファイルの名前を組み立てて読みます。利用者を Maximum の深さでトレースする網のノードは、その利用者の信号のメッセージを、送受信したときのままの形で記録します（TS 32.421 4.1）。そのメッセージを Trace Recording Session ごとに 1 つのファイルにまとめ、Trace Collection Entity に送ります。ファイルは TS 32.423 Annex A の XML で、名前は B.1 に従います。

- `Encode` は `File` をこの XML に書きます。同じ `File` からは、いつも同じバイト列ができます。`Encode` が書かないのは、`Decode` が同じ `File` に読み戻せないものです。年が 1 から 9999 の外にある時刻、時と分の UTC からの差が B.1 の範囲の外にある時刻、UTC で 1 から 9999 年の外にあるメッセージの時刻、XML に書けない文字を含む文字列がそれに当たります。メッセージの時刻は、A.1 の `changeTime` のとおり、始まりの時刻からのミリ秒までを書きます。
- `Decode` は XML を読んで `File` に戻し、ファイルの検査も兼ねます。A.2.2 のスキーマに反するファイルを受け付けず、どの要素がどの制約に反したかをエラーで示します。
- `Name` と `ParseName` はファイルの名前を組み立てて読みます。名前は 255 オクテットまでです。B.1 は長さを決めていませんが、ext4 や tmpfs のような Linux のファイルシステムは、それより長いファイルの名前を受けません。時刻の UTC からの差は、B.1 のとおり 00 から 23 の時と 00 から 59 の分です。`TraceReference` は TS 32.422 5.6 の Trace Reference を、名前の中の 16 進の 12 桁として書きます。桁の順は B.1 の例に合わせます。
- `Message.Raw` は SIP のメッセージを送受信したときのままの形で持ちます。`Message.Name` はそのメソッド、または状態コードと理由句を読みます。ファイルはこれをメッセージの名前として書きます。

試験と例は、ファイルを書いて読み直します。

```sh
go test ./internal/tracefile
go doc ./internal/tracefile
```

## このパッケージで簡略化していること

どの行の場所にも、コードに `SIMPLIFIED:` のコメントがあります。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| `Encode`、TS 32.441 5.1、TS 32.421 5.3.2 | ファイルの中で、トレースした利用者を示すこと。TS 32.441 5.1 は加入者のトレースでは記録のファイルに加入者を示すよう求め、TS 32.421 5.3.2 はトレースのデータを Trace Reference と Public User Identity で結び付けるとしています。ファイルに `ue` の要素はありません。 | TS 32.423 A.1 の `ue` の要素はこの識別子のためのものですが、A.2.2 のスキーマはその値を数にしていて、SIP の URI は入りません。ファイルを読む側は、Trace Reference から、利用者を指定した Trace Session の起動をたどって利用者を知ります。 |
| `Endpoint`、TS 32.423 A.1 | `initiator` と `target` に要素の LDN を書くこと。A.1 は、`initiator` の中身をメッセージを送った要素の LDN とし、`target` の中身を送り先の要素の LDN か IP アドレスとしています。ファイルはどちらも要素の IP アドレスとポートで示します。 | この構成の網のノードはどの Network Resource Model にも名前を持たず、LDN がありません。 |
| `Decode`、TS 32.423 A.1、A.2.2 | `Encode` が書かない形のファイルを読むこと。スキーマはそうした形も認めています。`Decode` は、`Encode` がいつも書く任意の部分の欠けたファイルを受け付けません。その部分は、`traceRecSession`、`fileSender` の `elementType`、`traceRecSession` の `stime`、各 `msg` の `initiator`、`target`、`rawMsg` です。次のものを含むファイルも受け付けません。2 つ以上の `traceRecSession`、別の `fileFormatVersion`、UTC からの時差の無い時刻、`vendorSpecific` が true の `msg`、SIP 2.0 でないプロトコルの `rawMsg`、任意の要素 `ue`、`pOPLMN`、`proxy`、`ie`、`ieGroup`、`meas`、任意の属性 `vendorName`、`elementDn`、`dnPrefix`、`NumOfTargets`。 | `Encode` はファイルをこの 1 つの形で書きます。そのため、`Decode` が受け付けたファイルの中身は、すべて返す `File` に入っています。 |
