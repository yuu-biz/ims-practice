# 1 人の加入者の信号をトレースする

[English](../en/trace.md)

キャプチャと、ラボに届く HEP のコピーには、すべての利用者のメッセージがすべて入っています。苦情を受けたときなどに 1 人の加入者の呼を調べる運用者は、その加入者の信号だけを網に求めます。3GPP はこれを加入者のトレースと呼びます。運用者が管理の仕組みからトレースを起動すると、その加入者を受け持つ網のノードが加入者のメッセージを記録し、記録したものをファイルにして収集先に送ります。この網では、OAM が S-CSCF と P-CSCF でトレースを起動し、2 つのノードが記録して、ファイルを FTP で `tce` のノードに送ります。運用者は OAM を通してファイルを読みます。

この手順書は次の版に従います。TS 32.421 V19.4.0（トレースの要件）、TS 32.422 V20.3.0（トレースの制御と設定）、TS 32.423 V20.1.0（トレースのデータとそのファイル）、TS 32.441 V19.0.0（トレースの管理の要件）、TS 28.622 V20.4.0（管理のサービスが扱うトレースのジョブ）、TS 24.229 V20.1.0 と TS 24.323 V19.0.0（この網が作っていない Service Level Tracing）です。トレースのジョブに入れる値の綴りは TS 28.623 V20.3.0 の書庫にある OpenAPI のファイル `TS28623_TraceControlNrm.yaml` の 19.5.0 のものです。以下の条項番号はこれらの版のものです。

## 始める前に

- [UE が IMS に登録する流れを追う](registration.md) と [音声通話の流れを追う](call.md) を読んでおいてください。この手順書の呼は音声通話の手順書と同じ呼で、[プロキシではなく B2BUA](mmtel.md#プロキシではなく-b2bua1-つの通話に-3-つのダイアログ) にあるとおり、それぞれの利用者の MMTel AS を通ります。
- 略語の意味は [用語集](../../glossary.md) にあります。

網を起動し、[最初のコマンド](README.md#最初のコマンド) にあるとおり、各ノードが HSS への Diameter の接続を開くまで待ちます。

```sh
docker compose up -d --build
```

## トレースで誰が何をするか

TS 32.422 4.1.1.5 では、管理の仕組みが S-CSCF と P-CSCF のトレースを直接起動できます。これを管理からの起動（management based activation）と呼びます。要素管理システムがトレースの引数を網のノードに送り、ノードはそれを保存して、その引数に従って記録します。

| 部分 | この網では | すること |
| --- | --- | --- |
| 要素管理システム（EM） | OAM（`oam` サービス） | 1 人の加入者をトレースするジョブを作り、その Trace Reference を決め、インベントリにあるすべての S-CSCF と P-CSCF に保守用の API で起動を送る。運用者のために、ジョブのファイルを TCE から読む。 |
| 網のノード（NE） | S-CSCF と P-CSCF | それぞれ Trace Session を持ち、トレースのインタフェースで加入者のメッセージを記録し、1 つの記録を 1 つのファイルにして送る。 |
| Trace Collection Entity（TCE） | `tce` サービス（172.28.0.67） | ファイルを FTP で受け取り、検査し、Trace Reference ごとに置く。 |

どの段階にも次の 4 つの名前が出てきます。

- **Trace Session** は起動によって網のノードで始まるトレースです。**Trace Reference** がこれを指します。PLMN の MCC と MNC に、3 オクテットの Trace ID を続けたものです（TS 32.422 5.6）。この網の OAM は試験用の PLMN 001/01 にあるので、Trace Reference はどれも `00F110` で始まります。これは MCC と MNC を、ファイルの名前と同じく BCD で書いたものです（TS 32.423 B.1）。
- **Trace Recording Session** は、Trace Session の中の 1 つの記録です。ここでは、加入者の 1 つの呼か、ほかの 1 つのトランザクションです。各ノードは自分の記録に 2 オクテットの **Trace Recording Session Reference** を付けます（TS 32.422 5.7）。この値は Trace Session の中で一意です（TS 32.421 5.3.2）。
- **Trace Depth** は各メッセージをどこまで記録するかを決めます（TS 32.421 4.1、TS 32.422 5.3）。この網は `Maximum` で記録します。すべてのメッセージを、送受信したままの形で丸ごと記録する深さです。
- **TCE** はファイルの送り先です。起動はその IP アドレスで TCE を指します（TS 32.422 5.9）。このアドレスは OAM が自分の設定から入れます。

## 起動から停止までの流れ

対象は加入者 1 の UE 1 です。UE 1 は UE 2 に発信し、通話を終えます。図では、呼が同じく通る I-CSCF と MMTel AS を省いています。

```text
 UE 1         P-CSCF        S-CSCF         TCE           OAM
   |             |             |             |             |  POST /oam/v1/trace-jobs (1)
   |             |<----------------------------------------|  PUT .../pcscf/trace-sessions/00F1102CEE64 (2)
   |             |---------------------------------------->|  201
   |             |             |<--------------------------|  PUT .../scscf/trace-sessions/00F1102CEE64 (2)
   |             |             |-------------------------->|  201
   |-INVITE----->|             |             |             |  (3) P-CSCF が記録を始める
   |             |-INVITE----->|             |             |  (3) S-CSCF が記録を始める
   |<============|=============|             |             |  183、PRACK、180、200、ACK を記録する (4)
   |-BYE-------->|-BYE-------->|             |             |  S-CSCF は BYE を MMTel AS に送る
   |             |             |             |             |  (5) MMTel AS の 200 (BYE) で S-CSCF の記録が終わる
   |             |<-200 (BYE)--|             |             |  (5) この 200 で P-CSCF の記録が終わる
   |<-200 (BYE)--|             |             |             |  T4 のうちなので記録に入る
   |             |   T4（5 秒）のあと        |             |
   |             |-FTP STOR ...-PCSCF.pcscf.00F1102CEE64.3->|  (6)
   |             |<------------------------226-------------|
   |             |             |-FTP STOR ...-SCSCF...---->|  (6)
   |             |             |<------------226-----------|
   |             |             |             |<------------|  GET /tce/v1/trace-sessions/00F1102CEE64/files (7)
   |             |             |             |------------>|  200
   |             |<----------------------------------------|  DELETE .../pcscf/trace-sessions/00F1102CEE64 (8)
   |             |             |<--------------------------|  DELETE .../scscf/trace-sessions/00F1102CEE64 (8)
```

1. 運用者が OAM でトレースのジョブを作ります。対象と深さを指定し、一部のインタフェースだけを記録するときはインタフェースも指定します。TS 28.622 4.3.30 で `TraceJob` を作ることが起動であるのと同じく、ジョブを作ることが起動です。OAM は Trace Reference を決め、ジョブを自分の保存先に置きます。
2. OAM はインベントリで役割に `scscf` か `pcscf` を持つすべてのノードに、`PUT /maintenance/v1/functions/{role}/trace-sessions/{traceReference}` で起動を送ります。ノードは Trace Session を始め、その引数を保存します（TS 32.422 4.1.1.5）。このプロジェクトは役割のどの台からも読めるように、引数を役割の保存先に置きます。
3. UE 1 の最初の INVITE で、P-CSCF と S-CSCF がそれぞれ記録を始め、それぞれ自分の Trace Recording Session Reference を付けます。TS 32.422 5.1 では、開始の条件に合う最初の SIP の要求で記録が始まります。どの要求が条件に合うかは、このプロジェクトの決まりです。ダイアログの外の要求で、対象のために扱うものが条件に合います。
4. 各ノードはその Call-ID のメッセージのうち、トレースのインタフェースで送受信したものをすべて、役割の保存先にためます。
5. INVITE で始めた記録は、ノードが送るか受ける BYE への最初の最終応答で終わります。P-CSCF では S-CSCF から来る 200 (BYE)、S-CSCF では MMTel AS から戻る 200 (BYE) です。ノードがその INVITE に 300 以上の最終応答を送ったとき、つまり呼が断られたときにも終わります。REGISTER などのほかの要求で始めた記録は、ノードがその要求に送る最終応答で終わります。どの記録も始めてから遅くとも 1 時間で終わります。少し遅れてノードを通るメッセージのために、記録はそのあと T4（5 秒。RFC 3261 17.1.2.2）のあいだ、その Call-ID のメッセージを受け続けます。P-CSCF が UE 1 に送る 200 (BYE) もその 1 つです。TS 32.422 5.1 は BYE などの要求への最終応答を送ること、タイマーが切れること、管理の仕組みが設定した終了の出来事で記録を終えるとしています。上の決まりはこのプロジェクトのもので、ノードが受ける BYE への最終応答も数えます。ノードが自分で呼を解放するときは、最終応答を受けるだけだからです。
6. そのあとで、役割のどれかの台が記録を TS 32.423 Annex A の XML のファイルに書き、B.1 に従って名前を付け、FTP で（TS 32.421 5.5）、`STOR` の命令（RFC 959 4.1.3）で TCE に送ります。TCE はファイルを受け取ると 226 を返します。いつ送るかは製品に任されています（TS 32.422 7.1.1）。ここでは、ノードは記録が終わったら、記録を終えた応答の T4 あとにファイルを送ります。
7. 運用者がジョブを開くと、OAM がそのファイルを TCE から読みます。
8. 運用者がジョブを止めます。OAM は同じノードに同じ経路の `DELETE` を送り、ノードはそれ以降、そのトレースの記録を始めません。

## 動かす

OAM の API はパスワードを求めないので、ホストのどのアドレスにも出していません。そのため、要求は OAM のコンテナの中から送ります。BusyBox の `wget` は `GET` と `POST` のほかのメソッドを送れません。ジョブを止める `DELETE` がそれに当たるので、ここでは本文のある `POST` も含めて、[OAM から網を運用する](registration.md#oam-から網を運用する) と同じく、要求を書き出して `nc` に渡します。

1. トレースのジョブを作ります。1 つのジョブがトレースするのは 1 人の加入者で、1 つの Public User Identity で指定します。この識別子は試験用の値でなければなりません。

   ```sh
   docker compose exec oam sh -c '
   body="{\"trace_target\":{\"trace_target_type\":\"PUBLIC_ID\",\"trace_target_value_list\":[\"sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org\"]},\"trace_depth\":\"Maximum\",\"triggering_events\":[\"SIPSESSION_STANDALONETRANSACTION\"],\"job_type\":\"TRACE_ONLY\",\"trace_reporting_format\":\"FILE_BASED\",\"operator\":\"learner\"}"
   printf "POST /oam/v1/trace-jobs HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8080'
   ```

   属性の名前は TS 28.622 の名前を小文字と `_` で書いたものです。`TraceJob`（4.3.30）の属性と、TS 28.622 がジョブの `traceConfig`（4.3.57）に入れている `trace_depth`、`list_of_interfaces`、`triggering_events` で、この本文ではこの 3 つも一番上の階層に置きます。値の綴りは TS 28.623 の OpenAPI のファイルのものです。`SIPSESSION_STANDALONETRANSACTION` は、IMS の網のノードにある唯一の開始の出来事を、そのファイルで綴ったもので、TS 32.422 5.1 はこれを「SIP session or standalone transaction」と呼びます。`TRACE_ONLY` と `FILE_BASED` は、このジョブがトレースで、その記録がファイルで届くことを示します。`list_of_interfaces` を省くと、各役割は TS 32.422 5.5 がその役割に挙げるすべてのインタフェースを記録します。応答は 201 とジョブです。

   ```json
   {"trace_reference":"00F1102CEE64","state":"ACTIVE",
    "trace_target":{"trace_target_type":"PUBLIC_ID","trace_target_value_list":["sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org"]},
    "trace_depth":"Maximum","triggering_events":["SIPSESSION_STANDALONETRANSACTION"],
    "trace_collection_entity_ip_address":"172.28.0.67","job_type":"TRACE_ONLY","trace_reporting_format":"FILE_BASED",
    "operator":"learner","created_at":"2026-12-04T04:31:56.669143687Z",
    "nodes":[{"node":"scscf","role":"scscf","url":"http://scscf.ims.mnc001.mcc001.3gppnetwork.org:8085","activation":{"at":"2026-12-04T04:31:56.67326394Z"}},
             {"node":"pcscf","role":"pcscf","url":"http://pcscf.ims.mnc001.mcc001.3gppnetwork.org:8085","activation":{"at":"2026-12-04T04:31:56.67326394Z"}}]}
   ```

   OAM は Trace ID を乱数で選ぶので、手元の Trace Reference はこれと違います。`nodes` には、起動に各ノードが何を答えたかが入ります。失敗したノードにはそこに `error` があり、`POST /oam/v1/trace-jobs/{traceReference}/resend` でそのノードに起動を送り直せます。同じ加入者の 2 つ目のジョブは、すべてのノードが 1 つ目を止めるまで 409 で断られます。

2. 1 つの端末で、UE 2 に着信を待たせます。

   ```sh
   docker compose run --rm ue2 answer \
     -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-2
   ```

3. 別の端末で、UE 1 から UE 2 に発信します。UE 1 は登録し、発信し、3 秒のトーンのあとで切断して、登録を解除します。

   ```sh
   docker compose run --rm ue call -tone 3s tel:+12025550102
   ```

4. 呼が終わって 10 秒ほどしたら、ジョブのファイルを一覧します。Trace Reference は手元のジョブのものにします。

   ```sh
   docker compose exec oam wget -qO - http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files
   ```

   応答には 13 のファイルが早いものから並びます。各項目は名前の欄と大きさを持ちます。

   ```json
   {"files":[{"file_name":"A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.0","start":"2026-12-04T04:32:06Z","sender_type":"PCSCF","sender_name":"pcscf","trace_reference":"00F1102CEE64","trace_recording_session_reference":"0","size":7934},
   ...
   ```

   どのファイルに何が入っているかは、[1 つの呼が TCE に残すもの](#1-つの呼が-tce-に残すもの) にあります。

5. P-CSCF が呼を記録したファイルのメッセージを読みます。ここでは Trace Recording Session Reference が 3 のファイルです。

   ```sh
   docker compose exec oam wget -qO - \
     http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files/A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.3/messages
   ```

   各メッセージは通ったインタフェース、名前、時刻、両端、SIP の文を持ちます。このファイルの 22 のメッセージを短く書くと、次のとおりです。

   ```text
   Gm  INVITE                172.28.0.100:48772 -> 172.28.0.40:5060 (PCSCF)
   Mw  INVITE                172.28.0.40:40420 (PCSCF) -> 172.28.0.30:5060
   Mw  183 Session Progress  172.28.0.30:5060 -> 172.28.0.40:40420 (PCSCF)
   Gm  183 Session Progress  172.28.0.40:5060 (PCSCF) -> 172.28.0.100:48772
   Gm  PRACK                 172.28.0.100:5060 -> 172.28.0.40:5060 (PCSCF)
   Mw  PRACK                 172.28.0.40:5060 (PCSCF) -> 172.28.0.30:5060
   ...
   Gm  BYE                   172.28.0.100:5060 -> 172.28.0.40:5060 (PCSCF)
   Mw  BYE                   172.28.0.40:5060 (PCSCF) -> 172.28.0.30:5060
   Mw  200 OK                172.28.0.30:5060 -> 172.28.0.40:5060 (PCSCF)
   Gm  200 OK                172.28.0.40:5060 (PCSCF) -> 172.28.0.100:5060
   ```

   両端はそれぞれのノードの IP アドレスとポートです。INVITE は 1300 バイトを超えるので、INVITE とその応答は TCP で運ばれました（RFC 3261 18.1.1）。ノードは自分の側に、自分の種類の `PCSCF` を書きます。

6. TCE が受け取ったままのファイルは、同じ経路から `/messages` を除いたものです。

   ```sh
   docker compose exec -T oam wget -qO - \
     http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files/A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.3 >trace.xml
   ```

   ```xml
   <traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">
     <fileHeader fileFormatVersion="32.423 V20.1">
       <fileSender elementType="PCSCF"></fileSender>
       <traceCollec beginTime="2026-12-04T04:32:06.350148394Z"></traceCollec>
     </fileHeader>
     <traceRecSession traceRecSessionRef="0003" stime="2026-12-04T04:32:06.350148394Z">
       <msg function="Gm" name="INVITE" changeTime="0.000" vendorSpecific="false">
         <initiator>172.28.0.100:48772</initiator>
         <target type="PCSCF">172.28.0.40:5060</target>
         <rawMsg protocol="SIP" version="2.0">494E564954452074656C3A2B...</rawMsg>
   ```

   `rawMsg` は 16 進で書いたメッセージで、深さ Maximum で TS 32.423 A.1 が求めるものです。`function` はインタフェースです。手順 5 のメッセージの応答は、この 16 進を SIP の文に戻したものです。

7. 次に、UE 2 から UE 3 に発信させます。UE 1 の関わらない呼です。1 つの端末で次を実行します。

   ```sh
   docker compose run --rm ue3 answer \
     -impi 001010000000003@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-3
   ```

   別の端末で次を実行します。

   ```sh
   docker compose run --rm ue2 call \
     -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-2 -tone 3s tel:+12025550103
   ```

   手順 4 の一覧のファイルは 13 のままです。UE 2 の呼はキャプチャとラボにはすべて写りますが、トレースには何も残りません。

8. ジョブを止めます。

   ```sh
   docker compose exec oam sh -c '
   body="{\"operator\":\"learner\"}"
   printf "POST /oam/v1/trace-jobs/00F1102CEE64/deactivate HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8080'
   ```

   応答は 200 とジョブで、ジョブの状態は `DEACTIVATED`、各ノードには `activation` の横に `deactivation` が入ります。これ以降、UE 1 が発信してもファイルは増えません。ファイルを読み続けられるように、ジョブはファイルと一緒に残ります。ノードに直接尋ねると、止めた Trace Session は停止と出ます。

   ```sh
   docker compose exec pcscf wget -qO - http://127.0.0.1:8085/maintenance/v1/functions/pcscf/trace-sessions/00F1102CEE64
   ```

9. すべてのノードが止めたジョブは、`DELETE /oam/v1/trace-jobs/{traceReference}` で、TCE のファイルと一緒に消せます。応答は 204 です。

   ```sh
   docker compose exec oam sh -c 'printf "DELETE /oam/v1/trace-jobs/00F1102CEE64 HTTP/1.0\r\n\r\n" | nc -w 5 127.0.0.1 8080'
   ```

## OAM の画面で同じ手順を進める

OAM は API と同じ待ち受け、つまりコンテナの 8080 番で画面を出しています。このポートはホストのどのアドレスにも出していません。画面を見るときは、見るあいだだけ、ラボと同じく手元のマシンのループバックアドレスにこのポートを出します。次のコマンドはポートを出した OAM のコンテナを作り直します。OAM はジョブを自分のボリュームに置いているので、ジョブは残ります。

```sh
docker compose -f compose.yaml -f - up -d --no-deps oam <<'EOF'
services:
  oam:
    ports:
      - "127.0.0.1:8081:8080"
EOF
```

<http://localhost:8081> を開き、**Subscriber trace** に進みます。

- **New trace job** でジョブを作ります。加入者の Public User Identity を入力し、深さは `Maximum` のままにします。インタフェースを選ぶのは、一部のインタフェースだけを記録するときです。**Activate…** は何かを送る前に、ジョブとその送り先のノードを見せます。
- **Trace jobs** はジョブの状態と、各ノードが何を答えたかを一覧します。**Files** はジョブのファイルを開き、**Deactivate…** はジョブを止めます。**Resend…** は起動か停止に成功しなかったノードにそれを送り直し、**Remove…** は止めたジョブをファイルと一緒に消します。
- ジョブのファイルの一覧には各ファイルの送り手の種類、送り手の名前、Trace Recording Session Reference、開始の時刻、大きさが並びます。**Messages** でファイルのメッセージを一覧し、**SIP text** で 1 つのメッセージを SIP の文で見ます。**Save XML** は TCE が受け取ったままのファイルを保存します。

見終えたら、ポートを出さない OAM のコンテナに作り直します。

```sh
docker compose up -d --no-deps oam
```

## 1 つの呼が TCE に残すもの

手順 3 の `ue call` は UE 1 を登録し、その登録の状態を購読し、発信して、登録を解除します。トレースはそのすべてを 13 のファイルに残します。1 つのファイルが 1 つの Trace Recording Session です。INVITE で始めた記録はその Call-ID の呼の全体を持ち、ほかの要求で始めた記録はその 1 つのトランザクションだけを持ちます。そのため、同じ Call-ID でも、REGISTER とその最終応答はそれぞれ別のファイルになります。SIP Digest では REGISTER を 2 回送り、1 回目に 401、2 回目に 200 が返ります（[UE が IMS に登録する流れを追う](registration.md)）。

| 送り手 | 最初の要求と CSeq | Call-ID を選んだもの | インタフェース | 中身 |
| --- | --- | --- | --- | --- |
| P-CSCF | REGISTER、1 | UE 1 | Gm、Mw | 最初の REGISTER とその 401 |
| P-CSCF | REGISTER、2 | UE 1 | Gm、Mw | チャレンジへの答えを持つ REGISTER とその 200 |
| P-CSCF | SUBSCRIBE、1 | UE 1 | Gm、Mw | UE 1 が自分の登録の状態を購読する |
| P-CSCF | INVITE、1 | UE 1 | Gm、Mw | INVITE から BYE の 200 OK までの通話 |
| P-CSCF | REGISTER、3 | UE 1 | Gm、Mw | 登録の解除 |
| S-CSCF | REGISTER、1 | UE 1 | Mw | 最初の REGISTER とその 401 |
| S-CSCF | REGISTER、2 | UE 1 | Mw | 2 回目の REGISTER とその 200 |
| S-CSCF | SUBSCRIBE、1 | UE 1 | Mw | P-CSCF が転送する UE 1 の購読 |
| S-CSCF | SUBSCRIBE、1 | P-CSCF | Mw | P-CSCF が UE 1 の登録の状態を購読する |
| S-CSCF | SUBSCRIBE、1 | IP-SM-GW | Mw | IP-SM-GW が UE 1 の登録の状態を購読する |
| S-CSCF | INVITE、1 | UE 1 | Mw | P-CSCF と S-CSCF のあいだの通話 |
| S-CSCF | INVITE、1 | MMTel AS | Mw | UE 1 の MMTel AS が自分の Call-ID を付けて戻すレグの、S-CSCF と I-CSCF のあいだ |
| S-CSCF | REGISTER、3 | UE 1 | Mw | 登録の解除 |

- S-CSCF のファイルは P-CSCF より多くなります。P-CSCF と IP-SM-GW の SUBSCRIBE は I-CSCF を通って S-CSCF に届くので、P-CSCF はそれを見ません。P-CSCF 自身の SUBSCRIBE は、P-CSCF が受けた要求ではありません。P-CSCF が見るのは、通話のうち UE 1 のレグだけです。
- MMTel AS は B2BUA なので、1 つの通話はレグごとに Call-ID を持ちます。S-CSCF は UE 1 のレグと、UE 1 の AS が戻すレグを記録します。どちらでも UE 1 のために扱っているからです。UE 2 の AS が UE 2 に向けて作るレグは記録しません。そこでは UE 2 のために扱っているからです。
- どのファイルにも S-CSCF と MMTel AS や IP-SM-GW のあいだのメッセージはありません。それは ISC で、TS 32.422 5.5 は S-CSCF に ISC を挙げていません。Diameter の Cx と Rx もこの一覧にありません。
- S-CSCF が記録するのは Mw だけです。S-CSCF のインタフェースの Mw、Mg、Mr、Mi（TS 32.422 5.5）のうち、この網にあるのは Mw だけです。この網には BGCF も MGCF も無く、MRFC は MMTel AS が直接呼ぶためです。
- 購読の NOTIFY はどのファイルにも入りません。簡略化の表にあるとおり、SUBSCRIBE で始めた記録は、ノードがその SUBSCRIBE に送る最終応答で終わります。

## 標準が決めていることと、このプロジェクトが選んだこと

| 主題 | 標準が決めていること | このプロジェクトがすること |
| --- | --- | --- |
| ファイルの運び方 | ファイルでの報告では、トレースの記録を FTP か secure FTP で運ぶ（TS 32.421 5.5）。 | 21 番の FTP を平文で使い、キャプチャで各ファイルを読めるようにする。データの接続は、ノードが `EPSV`（RFC 2428）で自分から開く。 |
| ファイルの名前の SenderType | NE の種類を、TS 32.622 の属性 `managedElementType` で示す（TS 32.423 B.1）。 | `SCSCF` と `PCSCF`。管理する機能 `SCSCFFunction` と `PCSCFFunction` の名前から `Function` を除いたもの。 |
| ファイルの名前の SenderName | 記録してファイルを送った NE の識別子（TS 32.423 B.1）。 | ノードの設定の `node` の名前（`scscf` と `pcscf`）。1 つの保存先を共有する役割の台は同じ記録に書き込むので、まとめて 1 つの NE であり、どの台がファイルを送ってもよい。 |
| ファイルの中の鍵 | TCE は運用者の安全な領域の外にあるかもしれないので、TS 33.401 6.2 と TS 33.501 6.2.2.1 の鍵、つまり EPS と 5GS の鍵の代わりに 0 を書く（TS 32.423 4.1）。 | 同じ決まりを、S-CSCF が P-CSCF に送る 401 の IMS-AKA の鍵 `ck` と `ik` にも当て、その値を同じ長さの 0 にする。4.1 の理由はこの 2 つにも当てはまる。 |
| 深さ | Maximum はメッセージを丸ごと、Minimum と Medium はその一部を復号して記録する（TS 32.421 4.1）。TS 32.423 の 4 章は多くの種類の NE について記録する部分を挙げているが、S-CSCF と P-CSCF のものは無く、4.7 と 4.8 は Void。 | `Maximum` と、ここでは同じ記録になる `MaximumWithoutVendorSpecificExtension`。 |
| どの要求で記録を始め、どの応答で終えるか | 開始の出来事に合う最初の SIP の要求で始め、BYE などの要求への最終応答を送ること、タイマーが切れること、終了の出来事で終える（TS 32.422 5.1）。続きは[標準が決める記録の始まりと終わり](#標準が決める記録の始まりと終わり)。 | このプロジェクトの決まり。対象のために扱う、ダイアログの外の要求で始める。続きは[このプロジェクトでの記録の始まりと終わり](#このプロジェクトでの記録の始まりと終わり)。 |
| SIP の `rawMsg` の中身 | メッセージを 16 進で書く（TS 32.423 A.1）。TS 32.423 は SIP についてほかに何も書いていない。 | `protocol="SIP"`、`version="2.0"`、送受信したままのバイト列。 |
| ファイルを送る時 | 製品に任されている（TS 32.422 7.1.1）。 | 記録を終えた応答の T4 あと。役割のどれかの台が送る。 |
| TCE がファイルを置き、出す方法 | 製品に任されている（TS 32.423 B.2）。 | Trace Reference ごとのディレクトリと、ファイルを一覧し、出し、消す HTTP の API。運用者のために、OAM がこれを読む。 |
| トレースのジョブを止める方法 | MnS consumer が `TraceJob` を消す（TS 28.622 4.3.30.1）。 | 停止してもジョブを消さず、ファイルを読めるように `DEACTIVATED` の状態で残す。ジョブを消すのは別の操作。 |
| ファイルに書くトレースの対象 | トレースの記録のファイルは加入者を示す（TS 32.441 5.1）。TS 32.423 A.1 は `ue` の要素の種類に Public User Identity を挙げているが、A.2.2 のスキーマはその値を数にしている。 | `ue` の要素を書かない。SIP URI は数ではないため。Trace Reference と加入者は OAM のジョブが結び付ける。 |

### 標準が決める記録の始まりと終わり

この網が使う管理の仕組みからの起動では、TS 32.422 5.1 はこれらの出来事を Trace IRP を通して管理の仕組みに任せ、Trace IRP はその値を TS 32.422 に任せています（TS 32.442 5.5.1）。どちらにも SIP の要求を照合する決まりはありません。

Service Level Tracing にはそのような決まりがあります。From、To、ICSI、IARI、メソッド、時刻の開始の条件（TS 24.323 5.11 から 5.18）で、UE か S-CSCF に設定し、記録はダイアログを作る最初の要求から始まります（TS 24.229 4.8.1）。この網は Service Level Tracing を作っていません。

### このプロジェクトでの記録の始まりと終わり

比べる識別子は、REGISTER では To、P-CSCF ではほかに、UE からの要求に表明する識別子か、UE への要求の P-Called-Party-ID、S-CSCF ではほかに、受け持つ利用者です。

INVITE の記録は、ノードが送るか受ける BYE への最初の最終応答か、ノードがその INVITE に送る 300 以上の最終応答で終えます。ほかの要求の記録は、ノードがその要求に送る最終応答で終えます。どの記録も遅くとも 1 時間で終えます。

## トレースと HEP の写しを並べる

この網のノードはすべてのメッセージについて、HEP のコピーをラボに送ります（[ラボに送るコピー（HEP）](capture.md#ラボに送るコピーhep)）。トレースはこれに代わるものではありません。2 つは別の問いに答えるもので、同じ呼を両方の方法で読めます。

| | HEP のコピー | 加入者のトレース |
| --- | --- | --- |
| 誰が選ぶか | ノードは選ばない。`hep` の節を持つノードはすべてのメッセージを送り、ラボが Call-ID でまとめる。 | NE が選ぶ。OAM が指定した対象の呼とトランザクションを記録する。 |
| いつ届くか | 各メッセージを送受信したときに、すぐ届く。 | 記録が終わったとき。記録を終えた応答の T4 あとに、1 つのファイルで届く。 |
| 何が入るか | すべての SIP と Diameter のメッセージ。Cx、Rx、ISC も入る。 | TS 32.422 5.5 のインタフェースだけ。それは P-CSCF の Gm と Mw、S-CSCF の Mw、Mg、Mr、Mi で、この網では P-CSCF の Gm と Mw、S-CSCF の Mw だけになる。この網には Mg、Mr、Mi を通るメッセージが無い。Diameter は入らない。 |
| 形式 | UDP の 9060 番に送る HEP3。 | TS 32.423 の XML。FTP で TCE に送る。 |
| 標準 | 3GPP の外のもの。 | TS 32.421、TS 32.422、TS 32.423。 |
| 誰が読むか | ラボのシーケンス図と登録の一覧。 | OAM のジョブのファイル。ラボもファイルにあるコピーをシーケンス図に示すために読む。 |
| 鍵 | IMS-AKA の `ck` と `ik` がそのまま入る。 | `ck` と `ik` の値を 0 にする。 |
| 失うとき | 送り手の列があふれると、コピーを捨てる。 | 記録する部品の列があふれたとき、保存先が失敗したとき、ノードがインタフェースを決められなかったときはメッセージを、送る試みがすべて失敗したときと TCE が断ったときはファイルを失う。トランザクションの層が送り直しとして受け止めた要求は、記録しない。 |

1 つの呼を両方の方法で読むには、次のようにします。

1. ファイルのメッセージの Call-ID を取ります。手順 5 のメッセージからでも、キャプチャの UE 1 の INVITE からでもかまいません。
2. Wireshark で、`sip.Call-ID == "<Call-ID>"` を当てると、ネットワーク上を運ばれたその Call-ID のメッセージが見えます。`udp.dstport == 9060 && udp contains "<Call-ID>"` を当てると、それらの HEP のコピーが見えます。Wireshark には HEP を解析する機能が無いので、2 つ目のフィルタはコピーのバイト列の中に Call-ID を探します。
3. 見比べます。キャプチャには S-CSCF と MMTel AS のあいだの INVITE がありますが、S-CSCF のファイルにはありません。AS が戻すレグは Call-ID が違い、別のファイルに入っています。UE 2 から UE 3 への呼はキャプチャと HEP のコピーにはあり、どのファイルにもありません。

ラボはこの見比べをシーケンス図の上で行います。通話のシーケンス図の上にある **Trace files** にチェックを入れると、ファイルにあるコピーにはインタフェースを書いたバッジが、ほかのコピーには `no file` が付きます。読み方はこの通話を例にした [シーケンス図にトレースのファイルを重ねる](lab.md#シーケンス図にトレースのファイルを重ねる) にあります。

鍵にも違いが表れます。[VoLTE の呼の流れ](volte.md) のような IMS-AKA の登録では、S-CSCF が P-CSCF に送る 401 の WWW-Authenticate のヘッダに `ck` と `ik` があります。HEP のコピーとキャプチャには値がそのまま入り、その 401 を記録したトレースのファイルでは、同じ数の 0 に置き換わります。0 に置き換えるのは [`internal/trace/recorder/keys.go`](../../../internal/trace/recorder/keys.go) の関数 `ZeroKeys` で、メッセージのほかのバイトが元のままであることは [`internal/trace/recorder/recorder_test.go`](../../../internal/trace/recorder/recorder_test.go) の試験 `TestZeroKeys` が確かめます。

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `tcp.dstport == 8085 && tcp contains "/trace-sessions/"` | OAM が S-CSCF と P-CSCF に保守用の API で送る起動と停止。8085 番を HTTP として解析しない Wireshark もあるので、バイト列を読む。 |
| `ftp` | S-CSCF と P-CSCF から TCE の 21 番への FTP の制御の接続。 |
| `ftp.request.command == "PASS"` | TCE のアカウントのパスワード。平文で流れる。 |
| `ftp.response.code == 229` | `EPSV` への応答。30000 番から 30009 番のうち、データの接続のポートを示す。 |
| `ftp.request.command == "STOR"` | ノードが送る各ファイルの名前。 |
| `ftp.response.code == 226` | TCE がファイルを受け取った。 |
| `ftp-data` | データの接続。各ファイルの XML を運ぶ。 |
| `ftp.response.code >= 400` | ログインかファイルを断る応答。何も見つからないのが正しい。 |
| `http.request.uri contains "/tce/v1/trace-sessions/"` | OAM が TCE からジョブのファイルを読む要求と、ラボがシーケンス図のためにファイルを読む要求。 |
| `udp.dstport == 9060 && udp contains "<Call-ID>"` | 1 つの Call-ID を持つメッセージの、HEP のコピー。 |

`scripts/e2e-trace.sh` は、この手順書の手順を自分で実行します。UE 1 の呼、UE 2 から UE 3 への呼、ジョブの停止、停止のあとの呼です。表の 13 のファイルとそのインタフェースとメッセージ、UE 2 の呼の Call-ID がどのファイルにも無いこと、2 つの呼のシーケンス図にラボが示すもの、キャプチャの起動、呼、ファイルの送り、停止を確かめます。そのキャプチャで、この表の各行にあるフィルタが見つけるものを確かめ、表のフィルタそのものも当てます。フレームが 1 つも見つからないフィルタと、何も見つからないのが正しいと書いた行でフレームが見つかったフィルタは、試験を失敗させます。キャプチャは `captures/` に、ファイルとそのメッセージ、ラボが示したもの、UE のログは `e2e-out/trace/` に残ります。

## コードの場所

- [`internal/oam/tracejob.go`](../../../internal/oam/tracejob.go): OAM のトレースのジョブと、OAM がノードに送る起動と停止。API は [`internal/oam/openapi.yaml`](../../../internal/oam/openapi.yaml) にあります。
- [`internal/trace`](../../../internal/trace): 役割の Trace Session と、それに届く保守用の API。
- [`internal/trace/recorder`](../../../internal/trace/recorder): 記録、その始めと終わり、ファイル、FTP での送り。
- [`internal/pcscf/record.go`](../../../internal/pcscf/record.go) と [`internal/scscf/record.go`](../../../internal/scscf/record.go): 役割が要求を誰のために扱うかと、各メッセージがどのインタフェースを通ったか。
- [`internal/tracefile`](../../../internal/tracefile): TS 32.423 のファイルの名前、XML、検査。
- [`internal/tce`](../../../internal/tce) と [`internal/ftp`](../../../internal/ftp): TCE と、その FTP のサーバー。
- [`web/oam/src/trace-panel.ts`](../../../web/oam/src/trace-panel.ts): OAM の画面の Subscriber trace の部分。

トレースが使う設定は次のとおりです。

- S-CSCF の [`deploy/compose/scscf.yaml`](../../../deploy/compose/scscf.yaml) と、P-CSCF の [`deploy/compose/pcscf.yaml`](../../../deploy/compose/pcscf.yaml) の `trace` の節: ノードがファイルを TCE に送るときのアカウントで、`ftp_user` と `ftp_password` です。この節の無いノードも保守用の API で Trace Session を受け付けますが、何も記録せず、起動するときに警告でそう知らせます。
- [`deploy/compose/oam.yaml`](../../../deploy/compose/oam.yaml) の `oam` の節の `plmn` と `tce`: どの Trace Reference も始まる MCC と MNC と、TCE の API の URL です。OAM はこの URL のホストのアドレスを、TCE のアドレスとして各ジョブに入れます。どちらかが無いと、OAM はトレースのジョブについてのどの要求にも 503 を返します。
- [`deploy/compose/tce.yaml`](../../../deploy/compose/tce.yaml) の `tce` の節: 21 番の FTP の待ち受け、データの接続のポート、アカウント、API の HTTP の待ち受け、ファイルを置くディレクトリです。

## このプロジェクトで簡略化していること

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| 記録する部品。TS 32.421 5.1 | クライアントが送り直し、トランザクションの層が受け止めた要求の記録。深さ Maximum のトレースは、対象の利用者に関わる信号のメッセージをすべて丸ごと取り出すとしている。 | そうしたコピーは役割に届かない。To に tag の無い要求が記録に入るのは役割を通してだけで、誰のための要求かを決められるのは役割だけである。 |
| 記録する部品。TS 32.421 5.1、TS 24.229 4.8.2 | SUBSCRIBE や REFER が作ったダイアログで、あとに続く要求（NOTIFY など）の記録。TS 24.229 4.8.2 の maximum は、ダイアログ内のすべての要求と応答を記録するとしている。そうした要求で始めた記録は、そのトランザクションだけを持つ。 | そのダイアログがいつ終わるかを決めるには、記録する部品が購読の状態を持たなければならない。 |
| 記録する部品、暗黙の登録の集合 | 対象が属する暗黙の登録の集合で、ほかの識別子のために始める記録。役割がそうした識別子のために扱う要求は、記録を始めない。 | 役割はその要求に使う識別子を名指しし、記録する部品はそれだけを引く。どの読み出しも、1 つの要求のキーになるようにするためである。 |
| 記録する部品。TS 32.422 4.12、TS 32.421 5.3.1 | Trace failure notification のファイル。Trace Session か記録の開始や停止に失敗したことや、ファイルを失ったことを TCE に知らせる。 | 起動と停止の失敗は保守用の API の答えで OAM に返り、ジョブに出る。始まらなかった記録と捨てたファイルは、ノードの指標とログに出る。 |
| OAM。TS 28.622 4.3.30.4、TS 32.442 5.3.1.1 | トレースのジョブのファイルについての `notifyFileReady` と `notifyFilePreparationError`。 | TCE はファイルが届いたことを OAM に知らせない。OAM は、運用者がジョブを開くたびに、TCE から一覧を読む。 |
| トレースのファイル。TS 32.441 5.1、TS 32.421 5.3.2 | ファイルの中の、トレースの対象とする利用者の識別子。`ue` の要素は無い。 | TS 32.423 A.1 の `ue` の要素はこの識別子のためのものだが、A.2.2 のスキーマはその値を数にしていて、SIP URI は数ではない。Trace Reference と利用者は OAM のジョブが結び付ける。 |
| トレースのファイル。TS 32.423 A.1 | `initiator` と `target` の、ノードを指す識別名（LDN）。どちらにもノードの IP アドレスとポートを書く。 | ここのノードには Network Resource Model の名前が無く、LDN も無い。 |
| FTP。RFC 959 5.1、3.2 | コマンドの `PORT`、`EPRT`、`RETR`。TCE はこれらに 502 を返す。 | ノードはいつも `EPSV` でデータの接続を開き、ファイルを FTP で読み戻すものは無い。 |
| FTP。RFC 959 5.1、3.1.2.2 | レコードの構造、`STRU R`。TCE はこれに 504 を返す。 | トレースのファイルは 1 つのバイト列である。 |
| TCE。TS 32.600 4.2.1.1 | TCE の HTTP の API の認証と認可と、その API と FTP の TLS。ファイルには、トレースする利用者の信号が入っている。 | API と 21 番はノードのネットワークにだけあり、ホストのどのアドレスにも無い。ここのインタフェースは、キャプチャを読めるようにすべて平文で動く。FTP のサーバーはアカウントを求めるが、そのパスワードは FTP が平文で送る。 |

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

ノードとすべてのプロファイルの UE を止め、イメージは残すので、次の手順書は新しくビルドせずに始められます。`-v` で OAM と TCE のボリュームが消え、トレースのジョブとトレースのファイルも消えます。
