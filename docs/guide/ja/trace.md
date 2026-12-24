# 1 人の加入者の信号をトレースする

[English](../en/trace.md)

キャプチャと、ラボに届く HEP のコピーには、すべての利用者のメッセージがすべて入っています。苦情を受けたときなどに 1 人の加入者の呼を調べる運用者は、その加入者の信号だけを記録するよう網に指示します。3GPP はこれを加入者のトレースと呼びます。運用者が管理システムからトレースを起動すると、その加入者を担当する網のノードが加入者のメッセージを記録し、記録をファイルにして収集先に送ります。この網では、OAM が S-CSCF と P-CSCF でトレースを起動し、2 つのノードが記録して、ファイルを FTP で `tce` のノードに送ります。運用者は OAM を通してファイルを読みます。

この手順書は次の版に沿っています。TS 32.421 V19.4.0 (トレースの要件)、TS 32.422 V20.3.0 (トレースの制御と設定)、TS 32.423 V20.1.0 (トレースのデータとそのファイル)、TS 32.441 V19.0.0 (トレースの管理の要件)、TS 28.622 V20.4.0 (管理サービスのトレースジョブ)、TS 24.229 V20.1.0 と TS 24.323 V19.0.0 (この網では実装していない Service Level Tracing) です。トレースのジョブに入れる値の綴りは TS 28.623 V20.3.0 のアーカイブにある OpenAPI のファイル `TS28623_TraceControlNrm.yaml` の 19.5.0 のものです。以下の条項番号はこれらの版のものです。

## 始める前に

- [UE が IMS に登録する流れを追う](registration.md) と [音声通話の流れを追う](call.md) を読んでおいてください。この手順書の呼は音声通話の手順書と同じ呼で、[プロキシではなく B2BUA](mmtel.md#プロキシではなく-b2bua-1-つの通話に-3-つのダイアログ) にあるとおり、それぞれの利用者の MMTel AS を通ります。
- 略語の意味は [用語集](../../glossary.md) にあります。

網を起動し、[最初のコマンド](README.md#最初のコマンド) にあるとおり、各ノードと HSS のあいだに Diameter の接続が確立するまで待ちます。

```sh
docker compose up -d --build
```

## トレースでの各ノードの役割

TS 32.422 4.1.1.5 では、管理システムが S-CSCF と P-CSCF のトレースを直接起動できます。これを管理からの起動 (management based activation) と呼びます。要素管理システムがトレースのパラメータを網のノードに送り、ノードはそれを保存して、そのパラメータに従って記録します。

| 部分 | この網では | すること |
| --- | --- | --- |
| 要素管理システム (EM) | OAM (`oam` サービス) | 1 人の加入者をトレースするジョブを作成し、Trace Reference を割り当て、インベントリにあるすべての S-CSCF と P-CSCF に保守用の API で起動を送る。運用者のために、ジョブのファイルを TCE から読む。 |
| 網のノード (NE) | S-CSCF と P-CSCF | それぞれ Trace Session を管理し、トレースのインタフェースで加入者のメッセージを記録し、1 つの記録を 1 つのファイルにして送る。 |
| Trace Collection Entity (TCE) | `tce` サービス (172.28.0.67) | ファイルを FTP で受け取り、検査し、Trace Reference ごとに保存する。 |

どの段階でも、次の 4 つの用語を使います。

- **Trace Session** は起動によって網のノードで始まるトレースです。**Trace Reference** が Trace Session の識別子です。PLMN の MCC と MNC に、3 オクテットの Trace ID を続けたものです (TS 32.422 5.6)。この網の OAM には試験用の PLMN 001/01 を設定しているので、Trace Reference はどれも `00F110` で始まります。これは MCC と MNC を BCD で表した値で、ファイル名でも同じ表し方をします (TS 32.423 B.1)。
- **Trace Recording Session** は、Trace Session の中の 1 つの記録です。ここでは、加入者の 1 つの呼か、ほかの 1 つのトランザクションです。各ノードは、自分が作る記録に 2 オクテットの **Trace Recording Session Reference** を割り当てます (TS 32.422 5.7)。この値は Trace Session の中で一意です (TS 32.421 5.3.2)。
- **Trace Depth** は各メッセージをどこまで記録するかを決めます (TS 32.421 4.1、TS 32.422 5.3)。この網の Trace Depth は `Maximum` です。すべてのメッセージの全体を、送受信したままの形で記録します。
- **TCE** はファイルの送信先です。起動の要求には TCE の IP アドレスを入れます (TS 32.422 5.9)。OAM は、自分の設定にあるアドレスを使います。

## 起動から停止までの流れ

対象は加入者 1 の UE 1 です。UE 1 は UE 2 に発信し、通話を終えます。この呼は I-CSCF と MMTel AS も通りますが、図では省いています。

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
   |             |   T4 (5 秒) のあと        |             |
   |             |-FTP STOR ...-PCSCF.pcscf.00F1102CEE64.3->|  (6)
   |             |<------------------------226-------------|
   |             |             |-FTP STOR ...-SCSCF...---->|  (6)
   |             |             |<------------226-----------|
   |             |             |             |<------------|  GET /tce/v1/trace-sessions/00F1102CEE64/files (7)
   |             |             |             |------------>|  200
   |             |<----------------------------------------|  DELETE .../pcscf/trace-sessions/00F1102CEE64 (8)
   |             |             |<--------------------------|  DELETE .../scscf/trace-sessions/00F1102CEE64 (8)
```

1. 運用者が OAM でトレースのジョブを作ります。対象と Trace Depth を指定し、一部のインタフェースだけを記録するときはインタフェースも指定します。TS 28.622 4.3.30 で `TraceJob` の作成がトレースの起動に当たるのと同じく、ここでもジョブの作成がトレースの起動です。OAM は Trace Reference を割り当て、ジョブを自分の保存先に保存します。
2. OAM はインベントリで役割が `scscf` か `pcscf` のすべてのノードに、`PUT /maintenance/v1/functions/{role}/trace-sessions/{traceReference}` で起動を送ります。ノードは Trace Session を開始し、そのパラメータを保存します (TS 32.422 4.1.1.5)。このプロジェクトは同じ役割のどのインスタンスからも読めるように、パラメータを役割の保存先に保存します。
3. UE 1 の最初の INVITE で、P-CSCF と S-CSCF がそれぞれ記録を開始し、別々の Trace Recording Session Reference を割り当てます。TS 32.422 5.1 では、開始の条件に合う最初の SIP の要求で記録が始まります。どの要求を条件に合うとみなすかは、このプロジェクトが定めた規則です。対象の加入者を担当するノードとして処理する、ダイアログの外の要求が条件に合います。
4. 各ノードはその Call-ID のメッセージのうち、トレースのインタフェースで送受信したものをすべて、役割の保存先に保存していきます。
5. INVITE で始めた記録は、ノードが送るか受ける BYE への最初の最終応答で終わります。P-CSCF では S-CSCF から来る 200 (BYE)、S-CSCF では MMTel AS から来る 200 (BYE) です。ノードがその INVITE に 300 以上の最終応答を送ったとき、つまり呼が拒否されたときなどにも終わります。REGISTER などのほかの要求で始めた記録は、ノードがその要求に送る最終応答で終わります。どの記録も始めてから遅くとも 1 時間で終わります。少し遅れてノードを通るメッセージのために、記録はそのあと T4 (5 秒。RFC 3261 17.1.2.2) のあいだ、その Call-ID のメッセージの記録を続けます。P-CSCF が UE 1 に送る 200 (BYE) もその 1 つです。TS 32.422 5.1 は BYE などの要求への最終応答を送ること、タイマーの満了、管理システムが設定した終了イベントを、記録の終了の条件としています。上の規則はこのプロジェクトが定めたもので、ノードが受信する BYE への最終応答も終了の条件に含めます。ノードが自分で呼を解放するときは、最終応答を受信するだけで、送信しないからです。
6. そのあとで、その役割のインスタンスのどれか 1 つが、記録を TS 32.423 Annex A の XML のファイルに書き出し、B.1 に従ってファイル名を付け、FTP で (TS 32.421 5.5)、`STOR` の命令 (RFC 959 4.1.3) で TCE に送ります。TCE はファイルを受け取ると 226 を返します。送信のタイミングは製品の実装に任されています (TS 32.422 7.1.1)。この網のノードは、記録を終了させた応答から T4 が過ぎたときにファイルを送ります。
7. 運用者がジョブを開くと、OAM がそのジョブのファイルを TCE から読みます。
8. 運用者がジョブを停止します。OAM は同じノードの同じパスに `DELETE` を送り、ノードはそれ以降、そのトレースの記録を開始しません。

## 動かす

OAM の API はパスワードを求めないので、ホストには公開していません。そのため、要求は OAM のコンテナの中から送ります。BusyBox の `wget` は `GET` と `POST` のほかのメソッドを送れません。ジョブを削除する `DELETE` も送れないので、ここではボディのある `POST` も含めて、[OAM から網を運用する](registration.md#oam-から網を運用する) と同じく、要求の全文を作って `nc` に渡します。

1. トレースのジョブを作ります。1 つのジョブがトレースするのは 1 人の加入者で、1 つのパブリックユーザ識別子で指定します。この識別子は試験用の値でなければなりません。

   ```sh
   docker compose exec oam sh -c '
   body="{\"trace_target\":{\"trace_target_type\":\"PUBLIC_ID\",\"trace_target_value_list\":[\"sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org\"]},\"trace_depth\":\"Maximum\",\"triggering_events\":[\"SIPSESSION_STANDALONETRANSACTION\"],\"job_type\":\"TRACE_ONLY\",\"trace_reporting_format\":\"FILE_BASED\",\"operator\":\"learner\"}"
   printf "POST /oam/v1/trace-jobs HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8080'
   ```

   属性の名前は TS 28.622 の名前を小文字と `_` で書いたものです。`TraceJob` (4.3.30) の属性と、TS 28.622 がジョブの `traceConfig` (4.3.57) に入れている `trace_depth`、`list_of_interfaces`、`triggering_events` で、この要求のボディでは、この 3 つも最上位の階層に置きます。値の綴りは TS 28.623 の OpenAPI のファイルのものです。`SIPSESSION_STANDALONETRANSACTION` は、IMS のノードに定義された唯一の開始イベントを、そのファイルの綴りで書いたもので、TS 32.422 5.1 はこれを「SIP session or standalone transaction」と呼びます。`TRACE_ONLY` と `FILE_BASED` は、このジョブの種類がトレースで、記録をファイルで報告することを示します。`list_of_interfaces` を省くと、各役割は TS 32.422 5.5 がその役割に挙げるすべてのインタフェースを記録します。応答は 201 で、ボディは作成したジョブです。

   ```json
   {"trace_reference":"00F1102CEE64","state":"ACTIVE",
    "trace_target":{"trace_target_type":"PUBLIC_ID","trace_target_value_list":["sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org"]},
    "trace_depth":"Maximum","triggering_events":["SIPSESSION_STANDALONETRANSACTION"],
    "trace_collection_entity_ip_address":"172.28.0.67","job_type":"TRACE_ONLY","trace_reporting_format":"FILE_BASED",
    "operator":"learner","created_at":"2026-12-04T04:31:56.669143687Z",
    "nodes":[{"node":"scscf","role":"scscf","url":"http://scscf.ims.mnc001.mcc001.3gppnetwork.org:8085","activation":{"at":"2026-12-04T04:31:56.67326394Z"}},
             {"node":"pcscf","role":"pcscf","url":"http://pcscf.ims.mnc001.mcc001.3gppnetwork.org:8085","activation":{"at":"2026-12-04T04:31:56.67326394Z"}}]}
   ```

   OAM は Trace ID を乱数で選ぶので、実際の Trace Reference は、この例と違う値になります。`nodes` には、起動に対する各ノードの結果が入ります。失敗したノードには `error` が付き、`POST /oam/v1/trace-jobs/{traceReference}/resend` で、そのノードに起動を再送できます。同じ加入者の 2 つ目のジョブの作成は、すべてのノードが 1 つ目のジョブを停止するまで 409 で拒否されます。

2. 1 つの端末で、UE 2 を着信待ちにします。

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

4. 呼が終わって 10 秒ほどしたら、ジョブのファイルの一覧を取得します。Trace Reference は、作成したジョブの値に置き換えます。

   ```sh
   docker compose exec oam wget -qO - http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files
   ```

   応答には 13 のファイルが、開始の時刻の順に並びます。各要素には、ファイル名を構成する項目の値と、ファイルのサイズが入っています。

   ```json
   {"files":[{"file_name":"A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.0","start":"2026-12-04T04:32:06Z","sender_type":"PCSCF","sender_name":"pcscf","trace_reference":"00F1102CEE64","trace_recording_session_reference":"0","size":7934},
   ...
   ```

   各ファイルの内容は、[1 つの呼で TCE に保存されるファイル](#1-つの呼で-tce-に保存されるファイル) にあります。

5. P-CSCF が呼を記録したファイルのメッセージを読みます。ここでは Trace Recording Session Reference が 3 のファイルです。

   ```sh
   docker compose exec oam wget -qO - \
     http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files/A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.3/messages
   ```

   各メッセージには、インタフェース、メッセージ名、時刻、送信元と宛先、SIP のテキストが入っています。このファイルの 22 のメッセージを要約すると、次のとおりです。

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

   送信元と宛先は、ノードの IP アドレスとポートです。INVITE は 1300 バイトを超えるので、INVITE とその応答は TCP で送られています (RFC 3261 18.1.1)。ファイルを記録したノードは、自分のアドレスの横に、自分の種類の `PCSCF` を書きます。

6. TCE が受け取ったままのファイルは、同じパスから `/messages` を除いた URL で取得できます。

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

   `rawMsg` はメッセージの全体を 16 進で書いた値で、Trace Depth が Maximum のときに TS 32.423 A.1 が求める要素です。`function` はインタフェースです。手順 5 の応答は、この 16 進を SIP のテキストに戻したものです。

7. 次に、UE 2 から UE 3 に発信します。UE 1 が関わらない呼です。1 つの端末で次を実行します。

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

   手順 4 の一覧のファイルは 13 のままです。UE 2 の呼は、キャプチャとラボにはすべて現れますが、トレースには記録されません。

8. ジョブを停止します。

   ```sh
   docker compose exec oam sh -c '
   body="{\"operator\":\"learner\"}"
   printf "POST /oam/v1/trace-jobs/00F1102CEE64/deactivate HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8080'
   ```

   応答は 200 で、ジョブの状態は `DEACTIVATED` になり、各ノードには `activation` に加えて `deactivation` が入ります。これ以降、UE 1 が発信してもファイルは増えません。停止したあともファイルを読めるように、ジョブとファイルは残ります。ノードに直接問い合わせると、停止した Trace Session の状態を確かめられます。

   ```sh
   docker compose exec pcscf wget -qO - http://127.0.0.1:8085/maintenance/v1/functions/pcscf/trace-sessions/00F1102CEE64
   ```

9. すべてのノードで停止したジョブは、`DELETE /oam/v1/trace-jobs/{traceReference}` で、TCE のファイルと一緒に削除できます。応答は 204 です。

   ```sh
   docker compose exec oam sh -c 'printf "DELETE /oam/v1/trace-jobs/00F1102CEE64 HTTP/1.0\r\n\r\n" | nc -w 5 127.0.0.1 8080'
   ```

## OAM の画面で同じ手順を進める

OAM は、API と同じコンテナのポート 8080 で画面を提供しています。このポートはホストに公開していません。画面を見るときは、必要なあいだだけ、ラボと同じく手元のマシンのループバックアドレスにこのポートを公開します。次のコマンドは、ポートを公開する設定で OAM のコンテナを再作成します。OAM はジョブを自分のボリュームに保存しているので、ジョブは残ります。

```sh
docker compose -f compose.yaml -f - up -d --no-deps oam <<'EOF'
services:
  oam:
    ports:
      - "127.0.0.1:8081:8080"
EOF
```

<http://localhost:8081> を開き、**Subscriber trace** を開きます。

- **New trace job** でジョブを作ります。加入者のパブリックユーザ識別子を入力し、Trace Depth は `Maximum` のままにします。インタフェースを選ぶのは、一部のインタフェースだけを記録するときです。**Activate…** を押すと、要求を送る前に、ジョブの内容と送信先のノードが表示されます。
- **Trace jobs** には、ジョブの状態と、各ノードの応答の一覧が表示されます。**Files** でジョブのファイルを開き、**Deactivate…** でジョブを停止します。**Resend…** は、起動や停止に成功しなかったノードに要求を再送し、**Remove…** は、停止したジョブをファイルと一緒に削除します。
- ジョブのファイルの一覧には各ファイルの SenderType、SenderName、Trace Recording Session Reference、開始の時刻、サイズが並びます。**Messages** でファイルのメッセージの一覧を開き、**SIP text** で 1 つのメッセージを SIP のテキストで表示します。**Save XML** は TCE が受け取ったままのファイルを保存します。

見終えたら、ポートを公開しない設定で OAM のコンテナを再作成します。

```sh
docker compose up -d --no-deps oam
```

## 1 つの呼で TCE に保存されるファイル

手順 3 の `ue call` は UE 1 を登録し、その登録の状態を購読し、発信して、登録を解除します。トレースは、そのすべてを 13 のファイルに記録します。1 つのファイルが 1 つの Trace Recording Session です。INVITE で始まった記録には、その Call-ID の呼の全体が入り、ほかの要求で始まった記録には、その 1 つのトランザクションだけが入ります。そのため、同じ Call-ID でも、REGISTER とその最終応答はそれぞれ別のファイルになります。SIP Digest では REGISTER を 2 回送り、1 回目に 401、2 回目に 200 が返ります ([UE が IMS に登録する流れを追う](registration.md))。

| 送信元 | 最初の要求と CSeq | Call-ID を生成したノード | インタフェース | 中身 |
| --- | --- | --- | --- | --- |
| P-CSCF | REGISTER、1 | UE 1 | Gm、Mw | 最初の REGISTER とその 401 |
| P-CSCF | REGISTER、2 | UE 1 | Gm、Mw | 認証応答の付いた REGISTER とその 200 |
| P-CSCF | SUBSCRIBE、1 | UE 1 | Gm、Mw | UE 1 が自分の登録の状態を購読する |
| P-CSCF | INVITE、1 | UE 1 | Gm、Mw | INVITE から BYE の 200 OK までの通話 |
| P-CSCF | REGISTER、3 | UE 1 | Gm、Mw | 登録の解除 |
| S-CSCF | REGISTER、1 | UE 1 | Mw | 最初の REGISTER とその 401 |
| S-CSCF | REGISTER、2 | UE 1 | Mw | 2 回目の REGISTER とその 200 |
| S-CSCF | SUBSCRIBE、1 | UE 1 | Mw | P-CSCF が転送する UE 1 の購読 |
| S-CSCF | SUBSCRIBE、1 | P-CSCF | Mw | P-CSCF が UE 1 の登録の状態を購読する |
| S-CSCF | SUBSCRIBE、1 | IP-SM-GW | Mw | IP-SM-GW が UE 1 の登録の状態を購読する |
| S-CSCF | INVITE、1 | UE 1 | Mw | P-CSCF と S-CSCF のあいだの通話 |
| S-CSCF | INVITE、1 | MMTel AS | Mw | UE 1 の MMTel AS が自分の Call-ID を付けて送り返すレグの、S-CSCF と I-CSCF のあいだ |
| S-CSCF | REGISTER、3 | UE 1 | Mw | 登録の解除 |

- S-CSCF のファイルは P-CSCF より多くなります。P-CSCF と IP-SM-GW の SUBSCRIBE は I-CSCF を通って S-CSCF に届くので、P-CSCF を通りません。P-CSCF 自身が送る SUBSCRIBE も、P-CSCF が受信した要求ではないので、P-CSCF の記録は始まりません。通話のうち P-CSCF を通るのは、UE 1 のレグだけです。
- MMTel AS は B2BUA なので、1 つの通話でも、Call-ID はレグごとに違います。S-CSCF は UE 1 のレグと、UE 1 の AS が送り返すレグを記録します。どちらのレグでも、S-CSCF が担当する利用者は UE 1 だからです。UE 2 の AS が UE 2 に向けて作るレグは記録しません。このレグで S-CSCF が担当する利用者は UE 2 だからです。
- どのファイルにも S-CSCF と MMTel AS や IP-SM-GW のあいだのメッセージはありません。このあいだのインタフェースは ISC で、TS 32.422 5.5 が S-CSCF について挙げるインタフェースに ISC は無いためです。Diameter の Cx と Rx もこの一覧に無いので、記録しません。
- S-CSCF が記録するのは Mw だけです。S-CSCF のインタフェースの Mw、Mg、Mr、Mi (TS 32.422 5.5) のうち、この網にあるのは Mw だけです。この網には BGCF も MGCF も無く、MRFC には MMTel AS が直接 INVITE を送るためです。
- 購読の NOTIFY はどのファイルにも入りません。簡略化の表にあるとおり、SUBSCRIBE で始めた記録は、ノードがその SUBSCRIBE に送る最終応答で終わります。

## 標準の規定と、このプロジェクトの選択

| 項目 | 標準の規定 | このプロジェクトの選択 |
| --- | --- | --- |
| ファイルの転送方法 | ファイルによる報告では、トレースの記録を FTP か secure FTP で転送する (TS 32.421 5.5)。 | キャプチャで各ファイルを読めるように、ポート 21 の FTP を平文で使う。データコネクションは、ノードが `EPSV` (RFC 2428) を使って自分から開く。 |
| ファイル名の SenderType | NE の種類を、TS 32.622 の属性 `managedElementType` で示す (TS 32.423 B.1)。 | `SCSCF` と `PCSCF`。管理対象の機能 (managed function) の `SCSCFFunction` と `PCSCFFunction` の名前から `Function` を除いたもの。 |
| ファイル名の SenderName | 記録してファイルを送った NE の識別子 (TS 32.423 B.1)。 | ノードの設定の `node` の名前 (`scscf` と `pcscf`)。1 つの保存先を共有する同じ役割のインスタンスは、同じ記録に書き込むので、全体で 1 つの NE とみなす。ファイルはどのインスタンスが送ってもよい。 |
| ファイルの中の鍵 | TCE は運用者のセキュリティドメインの外にある可能性があるので、TS 33.401 6.2 と TS 33.501 6.2.2.1 の鍵、つまり EPS と 5GS の鍵の代わりに 0 を書く (TS 32.423 4.1)。 | 同じ規則を、S-CSCF が P-CSCF に送る 401 の IMS-AKA の鍵 `ck` と `ik` にも適用し、その値を同じ長さの 0 に置き換える。4.1 の理由が、この 2 つの鍵にも当てはまるため。 |
| Trace Depth | Maximum はメッセージの全体を、Minimum と Medium はデコードした一部の内容を記録する (TS 32.421 4.1)。TS 32.423 の 4 章は多くの種類の NE について記録する部分を挙げているが、S-CSCF と P-CSCF のものは無く、4.7 と 4.8 は Void。 | `Maximum` と、ここでは同じ記録になる `MaximumWithoutVendorSpecificExtension`。 |
| 記録を始める要求と、終える応答 | 開始イベントに合う最初の SIP の要求で始め、BYE などの要求への最終応答の送信、タイマーの満了、終了イベントで終える (TS 32.422 5.1)。続きは[標準が規定する記録の開始と終了](#標準が規定する記録の開始と終了)。 | このプロジェクトが定めた規則。対象の加入者を担当するノードとして処理する、ダイアログの外の要求で始める。続きは[このプロジェクトでの記録の開始と終了](#このプロジェクトでの記録の開始と終了)。 |
| SIP の `rawMsg` の中身 | メッセージを 16 進で書く (TS 32.423 A.1)。TS 32.423 には、SIP についてほかの規定が無い。 | `protocol="SIP"`、`version="2.0"`、送受信したままのバイト列。 |
| ファイルを送るタイミング | 製品の実装に任されている (TS 32.422 7.1.1)。 | 記録を終了させた応答から T4 が過ぎたとき。その役割のインスタンスのどれか 1 つが送る。 |
| TCE でのファイルの保存と提供の方法 | 製品の実装に任されている (TS 32.423 B.2)。 | Trace Reference ごとのディレクトリに保存する。ファイルの一覧、取得、削除は HTTP の API で提供し、運用者の操作に応じて OAM がこの API を使う。 |
| トレースのジョブを停止する方法 | MnS consumer が `TraceJob` を削除する (TS 28.622 4.3.30.1)。 | 停止してもジョブを削除せず、ファイルを読めるように `DEACTIVATED` の状態で残す。ジョブの削除は別の操作にする。 |
| ファイルに書くトレースの対象 | トレースの記録のファイルは加入者を特定する (TS 32.441 5.1)。TS 32.423 A.1 は `ue` の要素の種類に Public User Identity を挙げているが、A.2.2 のスキーマでは値の型が数値になっている。 | `ue` の要素を書かない。SIP URI は数値ではないため。Trace Reference と加入者の対応は、OAM のジョブから分かる。 |

### 標準が規定する記録の開始と終了

この網が使う管理からの起動では、TS 32.422 5.1 は、開始と終了のイベントを管理システムが Trace IRP を通して指定するとしています。一方、Trace IRP は、イベントの値について TS 32.422 を参照しています (TS 32.442 5.5.1)。どちらにも、SIP の要求が条件に合うかを判定する規則はありません。

Service Level Tracing には、そのような規則があります。From、To、ICSI、IARI、メソッド、時刻を指定する開始の条件 (TS 24.323 5.11 から 5.18) で、これを UE か S-CSCF に設定し、記録はダイアログを作る最初の要求から始まります (TS 24.229 4.8.1)。この網では Service Level Tracing を実装していません。

### このプロジェクトでの記録の開始と終了

ノードは、要求の次の識別子を、トレースの対象の識別子と比べます。REGISTER では To の識別子です。REGISTER 以外の要求では、P-CSCF は、UE からの要求については自分が P-Asserted-Identity に入れる識別子、UE への要求については P-Called-Party-ID を使い、S-CSCF は担当する利用者 (served user) の識別子を使います。

INVITE の記録は、ノードが送るか受ける BYE への最初の最終応答か、ノードがその INVITE に送る 300 以上の最終応答で終えます。ほかの要求の記録は、ノードがその要求に送る最終応答で終えます。どの記録も遅くとも 1 時間で終えます。

## トレースと HEP のコピーを並べる

この網のノードは、すべてのメッセージのコピーを HEP でラボに送ります ([ラボに送るコピー (HEP)](capture.md#ラボに送るコピー-hep))。トレースはこれに代わるものではありません。2 つは用途が違い、同じ呼を両方の方法で調べられます。

| | HEP のコピー | 加入者のトレース |
| --- | --- | --- |
| 記録するメッセージの選択 | ノードは選択しない。`hep` の節を設定したノードはすべてのメッセージを送り、ラボが Call-ID でまとめる。 | NE が選択する。OAM が指定した対象の呼とトランザクションだけを記録する。 |
| いつ届くか | 各メッセージを送受信したときに、すぐ届く。 | 記録が終わったとき。記録を終了させた応答から T4 が過ぎると、1 つのファイルで届く。 |
| 記録の範囲 | すべての SIP と Diameter のメッセージ。Cx、Rx、ISC も入る。 | TS 32.422 5.5 のインタフェースだけ。P-CSCF では Gm と Mw、S-CSCF では Mw、Mg、Mr、Mi が対象になる。この網には Mg、Mr、Mi を通るメッセージが無いので、実際に記録するのは P-CSCF の Gm と Mw、S-CSCF の Mw だけになる。Diameter は入らない。 |
| 形式 | UDP のポート 9060 に送る HEP3。 | TS 32.423 の XML。FTP で TCE に送る。 |
| 標準 | 3GPP の規格ではない。 | TS 32.421、TS 32.422、TS 32.423。 |
| 利用する画面 | ラボのシーケンス図と登録の一覧。 | OAM のジョブのファイルの画面。ラボも、ファイルに記録されたメッセージをシーケンス図に示すために使う。 |
| 鍵 | IMS-AKA の `ck` と `ik` がそのまま入る。 | `ck` と `ik` の値を 0 にする。 |
| 記録が失われる条件 | ノードの送信キューがあふれると、コピーを破棄する。 | 記録用のキューがあふれたとき、保存先への書き込みに失敗したとき、ノードがインタフェースを判定できなかったときは、メッセージが失われる。すべての送信の試行が失敗したときと、TCE が受け取りを拒否したときは、ファイルが失われる。トランザクション層が再送として吸収した要求は、記録しない。 |

1 つの呼を両方の方法で読むには、次のようにします。

1. ファイルのメッセージの Call-ID を取ります。手順 5 のメッセージからでも、キャプチャの UE 1 の INVITE からでもかまいません。
2. Wireshark で、`sip.Call-ID == "<Call-ID>"` でフィルタリングすると、ネットワーク上を流れたその Call-ID のメッセージが表示されます。`udp.dstport == 9060 && udp contains "<Call-ID>"` では、それらの HEP のコピーが表示されます。Wireshark には HEP を解析する機能が無いので、2 つ目のフィルタはコピーのバイト列の中に Call-ID を探します。
3. 比較します。キャプチャには S-CSCF と MMTel AS のあいだの INVITE がありますが、S-CSCF のファイルにはありません。AS が送り返すレグは Call-ID が違い、別のファイルに入っています。UE 2 から UE 3 への呼はキャプチャと HEP のコピーにはあり、どのファイルにもありません。

ラボでは、この比較をシーケンス図の上でできます。通話のシーケンス図の上にある **Trace files** にチェックを入れると、ファイルに記録されたメッセージには、インタフェースの名前のバッジが、ほかのメッセージには `no file` が付きます。読み方はこの通話を例にした [シーケンス図にトレースのファイルを重ねる](lab.md#シーケンス図にトレースのファイルを重ねる) にあります。

鍵の扱いも違います。[VoLTE の呼の流れ](volte.md) のような IMS-AKA の登録では、S-CSCF が P-CSCF に送る 401 の WWW-Authenticate のヘッダに `ck` と `ik` があります。HEP のコピーとキャプチャには値がそのまま入り、その 401 を記録したトレースのファイルでは、同じ長さの 0 に置き換わります。0 に置き換えるのは [`internal/trace/recorder/keys.go`](../../../internal/trace/recorder/keys.go) の関数 `ZeroKeys` で、メッセージのほかのバイトが変わらないことは [`internal/trace/recorder/recorder_test.go`](../../../internal/trace/recorder/recorder_test.go) の試験 `TestZeroKeys` が確かめます。

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `tcp.dstport == 8085 && tcp contains "/trace-sessions/"` | OAM が S-CSCF と P-CSCF に保守用の API で送る起動と停止。ポート 8085 を HTTP として解析しない Wireshark もあるので、バイト列を検索する。 |
| `ftp` | S-CSCF と P-CSCF から TCE のポート 21 への、FTP のコントロールコネクション。 |
| `ftp.request.command == "PASS"` | TCE のアカウントのパスワード。平文で流れる。 |
| `ftp.response.code == 229` | `EPSV` への応答。データコネクションのポート (30000 から 30009 のどれか) を示す。 |
| `ftp.request.command == "STOR"` | ノードが送る各ファイルの名前。 |
| `ftp.response.code == 226` | TCE がファイルを受け取った。 |
| `ftp-data` | データコネクション。各ファイルの XML を転送する。 |
| `ftp.response.code >= 400` | ログインかファイルを拒否する応答。何も見つからないのが正しい。 |
| `http.request.uri contains "/tce/v1/trace-sessions/"` | OAM が TCE からジョブのファイルを読む要求と、ラボがシーケンス図のためにファイルを読む要求。 |
| `udp.dstport == 9060 && udp contains "<Call-ID>"` | 1 つの Call-ID を持つメッセージの、HEP のコピー。 |

`scripts/e2e-trace.sh` は、この手順書の手順を自動で実行します。UE 1 の呼、UE 2 から UE 3 への呼、ジョブの停止、停止のあとの呼です。表の 13 のファイルとそのインタフェースとメッセージ、UE 2 の呼の Call-ID がどのファイルにも無いこと、2 つの呼のシーケンス図にラボが示すもの、キャプチャの起動、呼、ファイルの送信、停止を確かめます。そのキャプチャで、この表の各行にあるフィルタの結果を確かめ、表のフィルタそのものも適用します。フレームが 1 つも見つからないフィルタがあるときと、何も見つからないのが正しいと書いた行のフィルタでフレームが見つかったときは、試験が失敗します。キャプチャは `captures/` に、ファイルとそのメッセージ、ラボが示したもの、UE のログは `e2e-out/trace/` に残ります。

## コードの場所

- [`internal/oam/tracejob.go`](../../../internal/oam/tracejob.go): OAM のトレースのジョブと、OAM がノードに送る起動と停止。API は [`internal/oam/openapi.yaml`](../../../internal/oam/openapi.yaml) にあります。
- [`internal/trace`](../../../internal/trace): 役割ごとの Trace Session と、それを操作する保守用の API。
- [`internal/trace/recorder`](../../../internal/trace/recorder): 記録、その開始と終了、ファイル、FTP での送信。
- [`internal/pcscf/record.go`](../../../internal/pcscf/record.go) と [`internal/scscf/record.go`](../../../internal/scscf/record.go): 役割がどの利用者のために要求を処理するかの判定と、各メッセージのインタフェースの判定。
- [`internal/tracefile`](../../../internal/tracefile): TS 32.423 のファイル名、XML、検査。
- [`internal/tce`](../../../internal/tce) と [`internal/ftp`](../../../internal/ftp): TCE と、その FTP のサーバー。
- [`web/oam/src/trace-panel.ts`](../../../web/oam/src/trace-panel.ts): OAM の画面の Subscriber trace の部分。

トレースが使う設定は次のとおりです。

- S-CSCF の [`deploy/compose/scscf.yaml`](../../../deploy/compose/scscf.yaml) と、P-CSCF の [`deploy/compose/pcscf.yaml`](../../../deploy/compose/pcscf.yaml) の `trace` の節: ノードがファイルを TCE に送るときのアカウントで、`ftp_user` と `ftp_password` です。この節の無いノードも保守用の API で Trace Session を受け付けますが、何も記録しません。そのことを、起動するときに警告としてログに出力します。
- [`deploy/compose/oam.yaml`](../../../deploy/compose/oam.yaml) の `oam` の節の `plmn` と `tce`: Trace Reference の先頭に入れる MCC と MNC と、TCE の API の URL です。OAM はこの URL のホストのアドレスを、TCE のアドレスとして各ジョブに入れます。どちらかが無いと、OAM はトレースのジョブについてのどの要求にも 503 を返します。
- [`deploy/compose/tce.yaml`](../../../deploy/compose/tce.yaml) の `tce` の節: FTP のポート 21、データコネクションのポート、アカウント、API の HTTP のポート、ファイルを保存するディレクトリです。

## このプロジェクトで簡略化していること

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| レコーダー。TS 32.421 5.1 | クライアントが再送し、トランザクション層が吸収した要求の記録。TS 32.421 5.1 では、Trace Depth が Maximum のトレースは、対象の利用者に関わる信号のメッセージの全体をすべて記録する。 | 再送された要求は、トランザクション層より上の役割の処理に届かない。To にタグの無い要求を記録するには、どの利用者のための要求かを役割の処理が判定する必要がある。 |
| レコーダー。TS 32.421 5.1、TS 24.229 4.8.2 | SUBSCRIBE や REFER が作ったダイアログで、そのあとに続く要求 (NOTIFY など) の記録。TS 24.229 4.8.2 の Trace Depth が maximum のときは、ダイアログ内のすべての要求と応答を記録するとしている。そうした要求で始めた記録は、そのトランザクションだけを含む。 | そのダイアログがいつ終わるかを判定するには、レコーダーが購読の状態を管理する必要がある。 |
| レコーダー、暗黙の登録セット | 対象が属する暗黙の登録セットで、ほかの識別子についての要求で始まる記録。役割がそうした識別子について処理する要求では、記録を始めない。 | 役割はその要求で使う識別子をレコーダーに渡し、レコーダーはその識別子だけを検索する。検索のたびに、1 つの要求から決まるキーだけを使うようにするためである。 |
| レコーダー。TS 32.422 4.12、TS 32.421 5.3.1 | Trace failure notification のファイル。Trace Session か記録の開始や停止に失敗したことや、ファイルを失ったことを TCE に通知する。 | 起動と停止の失敗は、保守用の API の応答で OAM に返り、ジョブに表示される。開始できなかった記録と破棄したファイルは、ノードの指標とログに現れる。 |
| OAM。TS 28.622 4.3.30.4、TS 32.442 5.3.1.1 | トレースのジョブのファイルについての `notifyFileReady` と `notifyFilePreparationError`。 | TCE はファイルが届いたことを OAM に通知しない。OAM は、運用者がジョブを開くたびに、TCE から一覧を読む。 |
| トレースのファイル。TS 32.441 5.1、TS 32.421 5.3.2 | ファイルの中の、トレースの対象とする利用者の識別子。`ue` の要素は無い。 | TS 32.423 A.1 の `ue` の要素はこの識別子のためのものだが、A.2.2 のスキーマでは値の型が数値になっていて、SIP URI は数値ではない。Trace Reference と利用者の対応は、OAM のジョブから分かる。 |
| トレースのファイル。TS 32.423 A.1 | `initiator` と `target` の、ノードを指す識別名 (LDN)。どちらにもノードの IP アドレスとポートを書く。 | ここのノードには Network Resource Model の名前が無く、LDN も無い。 |
| FTP。RFC 959 5.1、3.2 | コマンドの `PORT`、`EPRT`、`RETR`。TCE はこれらに 502 を返す。 | ノードはいつも `EPSV` でデータコネクションを開く。ファイルを FTP で読み出すノードも無い。 |
| FTP。RFC 959 5.1、3.1.2.2 | レコードの構造、`STRU R`。TCE はこれに 504 を返す。 | トレースのファイルは 1 つのバイト列として扱う。 |
| TCE。TS 32.600 4.2.1.1 | TCE の HTTP の API の認証と認可と、その API と FTP の TLS。ファイルには、トレースする利用者の信号が入っている。 | API とポート 21 はノードのネットワークにだけ公開し、ホストには公開していない。この網のインタフェースは、キャプチャを読めるようにすべて平文で通信する。FTP のサーバーはアカウントを要求するが、FTP はパスワードも平文で送る。 |

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

ノードとすべてのプロファイルの UE を止め、イメージは残すので、次の手順書は新しくビルドせずに始められます。`-v` を付けると OAM と TCE のボリュームを削除するので、トレースのジョブとファイルも消えます。
