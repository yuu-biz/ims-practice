# アラームを OSS に通知する

[English](../en/oss.md)

この網のノードは、それぞれ自分のアラームの一覧を管理し、OAM がそれらを収集します ([HSS についてのアラームを読む](registration.md#hss-についてのアラームを読む))。運用者の網管理システムである OSS は、ノードを 1 台ずつ読むことはしません。網全体のアラームを OAM から読み、OAM に確認 (acknowledge) を送り、新しいアラームが発生するたびに通知を受けます。この手順書では、そのインタフェースを追います。ここでの OSS は、`oss` サービスで動く、OSS の機能の一部だけを実装したスタブです。OSS と OAM のあいだはすべて平文の HTTP なので、要求、応答、通知のどれもキャプチャで読めます。

この手順書は次の版に沿っています。TS 28.111 V20.0.0 (障害監視、fault supervision)、TS 28.532 V20.2.0 (汎用のプロビジョニング操作)、TS 28.622 V20.4.0 (購読)、TS 32.158 V20.1.0 (管理サービスの REST の規則)、TS 32.161 V19.0.0 (Jex)、TS 32.101 V19.0.0 と TS 32.102 V19.0.0 (管理アーキテクチャ) です。パスと属性の名前は、これらの仕様書のアーカイブにある OpenAPI のファイルのものです。`TS28111_FaultNrm.yaml` と `TS28111_FaultNotifications.yaml` の 19.3.0、`TS28532_ProvMnS.yaml` の 19.2.0、`TS28623_SubscriptionControlNrm.yaml` の 19.4.0、`TS28623_ComDefs.yaml` の 19.6.0 です。以下の条項番号はこれらの版のものです。

## 始める前に

- [UE が IMS に登録する流れを追う](registration.md) を、[HSS を運用から外す](registration.md#hss-を運用から外す) まで読んでおいてください。この手順書では、同じアラーム「Diameter peer down」を同じ方法で発生させます。
- 略語の意味は [用語集](../../glossary.md) にあります。

網は `oss` のプロファイルを付けて起動します。172.28.0.66 に OSS のスタブが追加されます。

```sh
docker compose --profile oss up -d --build
```

[最初のコマンド](README.md#最初のコマンド) にあるとおり、各ノードと HSS のあいだに Diameter の接続が確立するまで待ちます。

## 要素管理システムと網管理システム

TS 32.101 5.1.1 は、網の管理のインタフェースを、接続する対象によって分類しています。種類 1 はネットワーク要素 (NE) と、それを管理する要素管理システム (EM) のあいだ、種類 2 は要素管理システムと網管理システム (NM) のあいだです。種類 2 を Itf-N と呼び、3GPP が主に標準化しているのは、この種類 2 です。情報モデルをプロトコルから独立して定義し、1 つのモデルを複数のプロトコルで扱えるようにしています (TS 32.102 7.3.2)。

| 層 | この網では | その下のインタフェース |
| --- | --- | --- |
| NM | OSS。ここでは `oss` サービス | Itf-N、種類 2。この手順書で扱う 3GPP の管理サービス |
| EM | OAM。`oam` サービス | 種類 1。各ノードの保守用の API で、このプロジェクト独自のもの (TS 32.600 4.2.1.3 は、この部分を製品の実装に任せている) |
| NE | CSCF、HSS、アプリケーションサーバー、メディア中継ノード | |

管理サービス (MnS) の新しい枠組み (TS 28.533) では、OAM が障害監視の MnS producer、OSS がその MnS consumer です。障害監視に専用のパスはありません。アラームの一覧は網のリソースモデル (NRM) の 1 つのクラスで、OSS は、すべての管理対象オブジェクトに共通の、汎用の読み書きの操作で一覧を扱います。この操作は、TS 28.532 のプロビジョニングの MnS (ProvMnS) が規定しています (TS 28.111 6.2、6.6)。

## アラームの一覧とその URI

OAM は 1 つの SubNetwork `ims` を管理し、その下に `AlarmList` を 1 つだけ提供します。中身は、すべてのノードのアラームの記録です。TS 28.111 6.11 が挙げる例も同じ構成で、管理対象のノードの 1 つとの接続が失われることがある、サブネットワークの管理システムを扱っています。一覧は常に存在し、OSS は作成も削除もできません (TS 28.111 7.3.2.1)。id は `1` です。

URI は `http://oam:8080/3GPPManagement/ProvMnS/v19/SubNetwork=ims/AlarmList=1` で、3 つの部分からなります (TS 32.158 4.4.2)。

| 部分 | ここでは | 何か |
| --- | --- | --- |
| `{MnSRoot}` | `http://oam:8080/3GPPManagement` | OAM のホスト名とポートに、管理サービスのルートのパスを続けたもの。`deploy/compose/oam.yaml` の `mns_root` で設定し、SubNetwork の名前は `subnetwork` で設定します。この 2 つの設定が無ければ、OAM はこのインタフェースを提供しません。 |
| サービスと `{MnSVersion}` | `/ProvMnS/v19` | `v19` は、`v` と `TS28532_ProvMnS.yaml` の版 19.2.0 の最初の数です (TS 32.158 4.6.2)。 |
| オブジェクト | `/SubNetwork=ims/AlarmList=1` | 一覧の識別名 (DN) `SubNetwork=ims,AlarmList=1` をパスの形で書いたもの。 |

OAM は、これを自分の API と同じポートで提供します。このポートはホストに公開していないので、以下のコマンドはどれも網のコンテナの中で実行します。OSS のスタブのコンテナもその 1 つです。`oss alarms`、`oss ack`、`oss subscribe`、`oss unsubscribe` は、この構成の既定の値で OSS の要求を送り、応答の名前が OpenAPI の定義と一致するかを厳密に検査します。

一覧を読みます。

```sh
docker compose exec oss oss alarms
```

```json
{
  "id": "1",
  "objectClass": "AlarmList",
  "objectInstance": "SubNetwork=ims,AlarmList=1",
  "attributes": {
    "operationalState": "ENABLED",
    "numOfAlarmRecords": 0,
    "lastModification": "2026-11-24T10:12:40Z",
    "alarmRecords": {}
  }
}
```

HSS が接続を受け付ける前に起動したノードには、最初の接続に失敗したときのアラームの記録が、解除済みの状態で残っていることがあります。下の[アラームを発生させて追う](#アラームを発生させて追う)では、まずその記録を確認済みにします。

アラームの記録のキーは、OAM のインベントリでのノードの名前と、ノードが割り当てた id を、ピリオドでつないだものです。たとえば `scscf.9f3c2a7b1d4e6058` です。OAM は、対応表を保持しなくても、このキーから、確認の要求をどのノードに転送するかを判断できます。記録の `objectInstance` も、ノードの設定にある自分の名前にかかわらず、`SubNetwork=ims,ManagedElement=` とこの名前で始まります。同じ役割の 2 つのノードが設定ファイルを共有すると、設定にあるノードの名前は同じになりますが、インベントリの名前は別々だからです。

## 通知を購読する

OSS は、SubNetwork の下に `NtfSubscriptionControl` を作成して購読し (TS 28.622 4.3.22.1)、それを削除して購読を終了します。作成には `createMOI` の操作を使い、`PUT` で送ります (TS 28.532 12.1.1.1.2.1)。

```sh
docker compose exec oss oss subscribe
```

```http
PUT /3GPPManagement/ProvMnS/v19/SubNetwork=ims/NtfSubscriptionControl=1 HTTP/1.1
Host: oam:8080
Content-Type: application/json

{"id":"1","objectClass":"NtfSubscriptionControl","attributes":{"notificationRecipientAddress":"http://oss:8080/notifications"}}
```

OAM は `201 Created` で応答します。`Location` に購読の URI が、ボディに購読の内容が入り、`oss subscribe` がそのボディを出力します。

```json
{
  "id": "1",
  "objectClass": "NtfSubscriptionControl",
  "objectInstance": "SubNetwork=ims,NtfSubscriptionControl=1",
  "attributes": {
    "notificationRecipientAddress": "http://oss:8080/notifications"
  }
}
```

| 属性 | ここでは | 意味 |
| --- | --- | --- |
| `notificationRecipientAddress` | `http://oss:8080/notifications` | 通知の送信先。`oss` サービスで動く `oss serve` が、このアドレスで通知を受けます。 |
| `notificationTypes` | 無し。無ければ下の 6 つすべてを送る | 送る通知の種類。`oss subscribe -types notifyNewAlarm,notifyClearedAlarm,notifyAlarmListRebuilt` で一部を選べます。`notifyAlarmListRebuilt` は外さないでください。OSS に届かなかった変化があることを伝える通知は、これだけです ([通知の種類と送信の条件](#通知の種類と送信の条件))。 |
| `notificationFilter` | 無し | 送る通知の条件を書く Jex の条件式 (conditions expression) (TS 32.161 7.6)。たとえば `(contains(href,"ManagedElement=scscf") and perceivedSeverity="CRITICAL") or notificationType="notifyAlarmListRebuilt"` です。`oss subscribe -filter` で指定します。続きは[フィルタの最後の条件の役割](#フィルタの最後の条件の役割)。 |
| `scope` | 無し | どのオブジェクトの通知を送るか。無ければ SubNetwork 全体です。 |

OAM が受け付けるのは、この 4 つの属性だけです。heartbeat の通知を要求する `HeartbeatControl` を含む購読は、403 と `MODIFICATION_NOT_ALLOWED`、`OBJECT_CREATION_NOT_ALLOWED` で拒否されます (TS 32.158 6.6.5.4)。OSS が `HeartbeatControl` を作ることに対応するかどうかは producer が選べ (TS 28.622 4.3.21.1)、OAM は対応しないからです。`VsDataContainer` を含む購読と、`scope` で `dataNodeSelector` を使う購読は、500 と `SERVER_LIMITATION` で拒否されます。OAM は、要求の意味を解釈できますが、その機能を実装していないからです (TS 32.158 6.6.4)。

OpenAPI のファイルのスキーマに合わないボディは、400 と `NEW_OBJECT_REPRESENTATION_INVALID` で拒否されます (6.6.4、6.6.5.4)。JSON として読めないボディ、ファイルに無い名前 (`lastSequenceNo` など) や、大文字と小文字だけが違う名前 (`heartbeatControl` など) を含むボディが当たります。スキーマが許さない場所に `null` を書いたボディも同じです。`null` を許すのは `id` と `vsData` だけです。`HeartbeatControl`、`VsDataContainer`、`dataNodeSelector` の形がスキーマに合わないボディ (`id` の無い `HeartbeatControl` など) も、400 になります。

1 つのボディに 400 に当たる問題とほかの問題があれば、OSS が修正できる 400 のほうを返します。`MODIFICATION_NOT_ALLOWED` と `SERVER_LIMITATION` は、形式が正しく、意味も解釈できる要求に対して使う型だからです (6.6.4)。`HeartbeatControl` と、OAM が実装していない機能の両方を含むボディには、より根本の理由である 403 を返します (6.6.5.1)。

同じ id でもう一度 `PUT` すると、OAM は購読を置き換え、応答は `200 OK` になります。購読は、要求を受けたインスタンスではなく、OAM のすべてのインスタンスで共有して保持するので、どのインスタンスがノードを監視していても通知は届きます。購読の内容を読むには `getMOIAttributes` の操作を使い、同じ URI に `GET` を送ります。

```sh
docker compose exec oss wget -qO- http://oam:8080/3GPPManagement/ProvMnS/v19/SubNetwork=ims/NtfSubscriptionControl=1
```

### フィルタの最後の条件の役割

最後の条件は、一覧全体についての `notifyAlarmListRebuilt` を、フィルタで除外しないためのものです。この通知の `href` は SubNetwork を指し、`perceivedSeverity` は入りません。

## 通知の種類と送信の条件

OAM は各ノードを監視し、アラームの一覧の変化を、ノードの保守用の API に問い合わせます。変化が無ければ、ノードは最長 5 秒待ってから応答します。OAM は変化を 1 つずつ通知にして、条件に合うすべての購読に送り、OSS は `204 No Content` で応答します (TS 32.158 5.5.4)。ほかの応答は、OSS が通知を受け取らなかったものとして扱います。`200 OK` でも同じです。TS 32.158 5.5.4 と通知の OpenAPI のファイルが成功とするのは 204 だけだからです。転送 (redirect) の応答も同じで、OAM は転送に従いません。301 や 302 に従うクライアントは、`POST` の代わりに `GET` を送ることがあり、その `GET` には通知の内容が入らないからです (RFC 9110 15.4.2、15.4.3)。307 と 308 では、`POST` のまま別の宛先に送り直すことになります (15.4.8、15.4.9)。それでも従わないのは、購読に書かれていない宛先に通知を送ることになるからです。OAM は、OSS が購読するときに指定した宛先にだけ通知を送ります (TS 32.158 5.5.2、5.5.4)。宛先を変えた OSS は、新しい宛先を書いた `PUT` で購読を置き換えます。

| 通知 (TS 28.111) | 送信の条件 |
| --- | --- |
| `notifyNewAlarm` (8.2) | 一覧に記録が追加された。ノードで、一覧に無かったアラームが発生した。 |
| `notifyChangedAlarmGeneral` (8.4) | 記録の重大度が `CLEARED` 以外の値に変わったか、追加のテキスト (`additionalText`) が変わった。解除済みの記録が一覧に残っているあいだに同じアラームが再び発生すると、その記録が変わるので、新しいアラームではなくこの通知になる (6.12、6.14)。 |
| `notifyClearedAlarm` (8.3) | 記録の重大度が `CLEARED` になった。アラームを発生させたノードが、原因の状態が解消したと判断した。 |
| `notifyAckStateChanged` (8.8) | 記録が確認された。または、確認が取り消された。 |
| `notifyPotentialFaultyAlarmList` (8.10) | ノードが OAM に応答しなくなり、一覧のうち、そのノードの部分が正しくない可能性がある。 |
| `notifyAlarmListRebuilt` (8.5) | その部分が再び信頼できる状態になったが、通知されなかった変化がある可能性がある。OSS は一覧を読み直す必要がある。 |

記録が一覧から削除されたことを伝える通知はありません。OSS は、ある記録について解除と確認の 2 つの通知を受けたら、その記録が削除されたと判断します。2 つの通知の順序は問いません (TS 28.111 6.12)。

どの通知にも、共通のヘッダの属性が入ります (TS 28.532 11.0.2)。

| 属性 | 例 | 何か |
| --- | --- | --- |
| `href` | `http://oam:8080/SubNetwork=ims/ManagedElement=scscf/ManagedFunction=scscf/Peer=hss.ims.mnc001.mcc001.3gppnetwork.org` | 通知の対象のオブジェクトを canonical URI で書いたもの。OAM のホストのあとに、DN をパスの形で続けます (TS 32.158 4.2.4)。 |
| `notificationId` | `4711093825561044` | 変化したあとの記録の `notificationId` と同じ値。OSS は通知と記録を対応付けられ、同じ通知が 2 回届いたのか、2 つの変化なのかを区別できます。 |
| `notificationType` | `notifyNewAlarm` | 6 つのどれか。 |
| `eventTime` | `2026-11-24T10:15:02Z` | ノードで変化が起きた時刻。 |
| `systemDN` | `SubNetwork=ims` | OAM が管理する範囲の最上位のオブジェクトの DN。 |

`oss serve` は、通知を 1 つずつ OpenAPI の定義と照合し、受け付けた通知を保存します。保存した通知は、次のコマンドで読み出せます。

```sh
docker compose exec oss wget -qO- http://127.0.0.1:8080/received
docker compose exec oss wget -qO- 'http://127.0.0.1:8080/received?notification_type=notifyNewAlarm'
```

拒否した通知のボディは、理由とともに `/refused` で読み出せます。

## アラームを発生させて追う

1. 起動のときから残っている、HSS についての解除済みの記録を確認済みにしておきます。次の手順のアラームが、新しいアラームとして届くようにするためです。記録は `filter` で選んで読みます。`filter` は、TS 28.111 A.1.4 の形で記録を選ぶ Jex の条件式です。

   ```sh
   docker compose exec oss oss alarms -filter \
     '/AlarmList[id="1"]/attributes/alarmRecords/*[perceivedSeverity="CLEARED"]'
   ```

   見つかった記録は、手順 4 と同じく、`oss ack` に id を付けて確認済みにします。1 つの要求で扱えるのは 1 台のノードの記録だけです。記録が無ければ、この操作は必要ありません。

2. [HSS を運用から外す](registration.md#hss-を運用から外す) と同じ要求で、HSS を shut down します。

   ```sh
   docker compose exec hss sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/hss/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   30 秒ほどあと、DPR から Tc が過ぎると、HSS に接続する 5 つのノードが再接続を試みて拒否され、それぞれのノードでアラームが発生します。1 秒もしないうちに、OSS には各ノードの `notifyNewAlarm` が届きます。

   ```json
   {"href":"http://oam:8080/SubNetwork=ims/ManagedElement=scscf/ManagedFunction=scscf/Peer=hss.ims.mnc001.mcc001.3gppnetwork.org",
    "notificationId":4711093825561044,"notificationType":"notifyNewAlarm","eventTime":"2026-11-24T10:15:02Z","systemDN":"SubNetwork=ims",
    "alarmId":"scscf.9f3c2a7b1d4e6058","alarmType":"COMMUNICATIONS_ALARM","probableCause":"COMMUNICATIONS_SUBSYSTEM_FAILURE",
    "specificProblem":"Diameter peer down","perceivedSeverity":"MAJOR","additionalText":"no transport connection to the peer"}
   ```

   このアラームのあとの通知も、同じ `alarmId` を持ちます。通知の中では、この id でアラームを識別します (TS 28.111 6.12)。`notifyNewAlarm` には、この id と、アラームを特定する 4 つの属性の両方が入ります (6.14)。`href` が示すオブジェクト、`alarmType`、`probableCause`、`specificProblem` です。

3. HSS についてのアラームを読みます。

   ```sh
   docker compose exec oss oss alarms -filter \
     '/AlarmList[id="1"]/attributes/alarmRecords/*[specificProblem="Diameter peer down" and perceivedSeverity="MAJOR"]'
   ```

   `filter` は、パーセントエンコードして `GET` のクエリに入れます (`GET /3GPPManagement/ProvMnS/v19/SubNetwork=ims/AlarmList=1?filter=%2FAlarmList%5Bid%3D%221%22%5D...`)。応答には 5 つの記録が、それぞれ `alarmId` をキーにして入ります。

   ```json
   "scscf.9f3c2a7b1d4e6058": {
     "objectInstance": "SubNetwork=ims,ManagedElement=scscf,ManagedFunction=scscf,Peer=hss.ims.mnc001.mcc001.3gppnetwork.org",
     "notificationId": 4711093825561044,
     "alarmRaisedTime": "2026-11-24T10:15:02Z",
     "alarmType": "COMMUNICATIONS_ALARM",
     "probableCause": "COMMUNICATIONS_SUBSYSTEM_FAILURE",
     "specificProblem": "Diameter peer down",
     "perceivedSeverity": "MAJOR",
     "additionalText": "no transport connection to the peer",
     "ackState": "UNACKNOWLEDGED"
   }
   ```

   `numOfAlarmRecords` は、`filter` を適用する前の、一覧にあるすべての記録の数です。`filter` に合う記録が無くてもエラーではなく、記録の無い一覧が返ります。

4. 通知にあった id で、S-CSCF のアラームを確認済みにします。

   ```sh
   docker compose exec oss oss ack scscf.9f3c2a7b1d4e6058
   ```

   確認は `modifyMOIAttributes` の操作で、JSON Merge Patch (RFC 7396、TS 28.532 12.1.1.1.4) で送ります。TS 28.111 A.1.4 が挙げる 3 つの形の 1 つです。patch に書くのは、OSS が変更できる 3 つの属性だけです (TS 28.111 7.3.1.2)。`ackState`、確認した運用者を示す `ackUserId`、確認の操作をしたシステムを示す `ackSystemId` です。

   ```http
   PATCH /3GPPManagement/ProvMnS/v19/SubNetwork=ims/AlarmList=1 HTTP/1.1
   Host: oam:8080
   Content-Type: application/merge-patch+json

   {"id":"1","attributes":{"alarmRecords":{"scscf.9f3c2a7b1d4e6058":{"ackState":"ACKNOWLEDGED","ackUserId":"noc-operator","ackSystemId":"oss-1"}}}}
   ```

   OAM は確認の要求を S-CSCF に転送し、S-CSCF が記録を変更すると、`204 No Content` で応答します。記録の変化はほかの変化と同じなので、OSS には `notifyAckStateChanged` も届き、`ackState`、`ackUserId`、`ackSystemId` が入っています。応答と通知は別々の接続で送るので、届く順序は決まっていません。アラームは `MAJOR` のままです。確認が示すのは、運用者が対応していることで、障害が復旧したことではありません。

   `oss ack -unacknowledge` で確認を取り消せます。2 台のノードの記録を並べた patch は、どのノードにも問い合わせずに、500 と `SERVER_LIMITATION` で拒否されます。一覧に無い id は 400 と `IE_NOT_FOUND` です。エラー応答のボディには、TS 32.158 6.6 の `type` と `reason` が入ります。

   確認の状態を変えるときは、変更した運用者の名前が必須です。`ackUserId` の無い patch は、400 と `NEW_ATTRIBUTE_VALUE_INVALID` で拒否されます。TS 28.111 6.7 は、OSS が `ackUserId` を省くことも許し、8.8.2 は、記録に `ackUserId` があるときに `notifyAckStateChanged` へ入れるとしています。それでもこのプロジェクトが名前を必須にするのは、`TS28111_FaultNrm.yaml` の `NotifyAckStateChanged` のスキーマが `ackUserId` を必須にしているからです。すべての変更に名前が付いていれば、OSS に届く `notifyAckStateChanged` は、必ずこのスキーマに適合します。OAM の画面は OAM 独自の API で確認し、同じように運用者の名前を必須にしています。OAM はその確認を、運用者の名前を `ackUserId` に、OAM 自身の名前を `ackSystemId` に入れてノードに転送します。OAM の名前は設定ファイルの `node` の値で、ここでは `oam` です。OSS には同じ `notifyAckStateChanged` が届きます。

5. 同じ要求に `UNLOCKED` を入れて、HSS を unlock します。各ノードは、遅くとも Tc 後の次の試行で再接続し、CEA を受信するとアラームを解除します。OSS には各ノードの `notifyClearedAlarm` が届きます。S-CSCF の記録は、解除されて確認も済んだので、一覧から削除されます (TS 28.111 6.14)。OSS は、2 つの通知からそのことを判断します。ほかの 4 つは、運用者が確認するまで、`CLEARED` かつ `UNACKNOWLEDGED` のまま残ります。

6. 購読を終了します。

   ```sh
   docker compose exec oss oss unsubscribe
   ```

   これは `deleteMOI` で、`DELETE /3GPPManagement/ProvMnS/v19/SubNetwork=ims/NtfSubscriptionControl=1` を送り、`204 No Content` が返ります (TS 28.532 12.1.1.1.5)。これ以降、OAM はその宛先に通知を送りません。ここで解除済みの 4 つの記録を確認済みにしても、`notifyAckStateChanged` は届きません。

```text
OSS                                OAM                       S-CSCF                  HSS
 |  PUT NtfSubscriptionControl=1    |                           |                     |
 |--------------------------------->|                           |                     |
 |  201 Created                     |                           |                     |
 |<---------------------------------|                           |                     |
 |                                  |  GET alarm-events, waits  |                     |
 |                                  |-------------------------->|                     |
 |                                  |                           |  DPR, DPA           |
 |                                  |                           |<------------------->|
 |                                  |                           |  SYN, refused (Tc)  |
 |                                  |                           |-------------------->|
 |                                  |  200, the alarm was added |                     |
 |                                  |<--------------------------|                     |
 |  POST notifyNewAlarm             |                           |                     |
 |<---------------------------------|                           |                     |
 |  204                             |                           |                     |
 |--------------------------------->|                           |                     |
 |  GET AlarmList=1?filter=         |                           |                     |
 |--------------------------------->|                           |                     |
 |                                  |  GET alarms, every node   |                     |
 |                                  |-------------------------->|                     |
 |                                  |  200                      |                     |
 |                                  |<--------------------------|                     |
 |  200 AlarmList                   |                           |                     |
 |<---------------------------------|                           |                     |
 |  PATCH AlarmList=1               |                           |                     |
 |--------------------------------->|                           |                     |
 |                                  |  PATCH alarms             |                     |
 |                                  |-------------------------->|                     |
 |                                  |  200                      |                     |
 |                                  |<--------------------------|                     |
 |  204                             |                           |                     |
 |<---------------------------------|                           |                     |
 |  POST notifyAckStateChanged      |                           |                     |
 |<---------------------------------|                           |                     |
 |  204                             |                           |                     |
 |--------------------------------->|                           |                     |
 |                                  |                           |  CER, CEA (unlock)  |
 |                                  |                           |<------------------->|
 |  POST notifyClearedAlarm         |                           |                     |
 |<---------------------------------|                           |                     |
 |  204                             |                           |                     |
 |--------------------------------->|                           |                     |
 |  DELETE NtfSubscriptionControl=1 |                           |                     |
 |--------------------------------->|                           |                     |
 |  204                             |                           |                     |
 |<---------------------------------|                           |                     |
```

図の後半で、確認を表す `notifyAckStateChanged` と復旧を表す `notifyClearedAlarm` が別々に届きます。運用者が確認したあとも障害は続いていて、HSS との接続が復旧したときに S-CSCF がアラームを解除します。

- シーケンス図には S-CSCF だけを描きました。I-CSCF、IP-SM-GW、MMTel AS、サービスセンタも同じように動作し、それぞれのアラームについて通知が送られます。
- OAM と S-CSCF のあいだは、ポート 8085 の保守用の API です。Wireshark は、このポートを既定では HTTP としてデコードしません。OSS と OAM はどちらもポート 8080 を使うので、HTTP と JSON のボディまでデコードされます。`http && ip.addr == 172.28.0.66` でやり取りの全体が、`json.member_with_value == "notificationType:notifyNewAlarm"` で新しいアラームの通知が表示されます。
- 一覧の `GET` には、インベントリのすべてのノードに一覧を問い合わせてから応答します。確認の要求は、キーが示す 1 台のノードにだけ転送します。

## ノードが応答しないとき: unreliableAlarmScope

OAM は、ノードのアラームのコピーを保持しません。ノードが応答しなければ、OAM にはそのノードのアラームの状態が分からないので、一覧のその部分は信頼できないと示します (TS 28.111 6.11)。MRFP のコンテナを一時停止して、プロセスを終わらせずに応答しないようにします。前の節の手順 6 で購読を終了したので、先にもう一度購読します。購読が無いと通知は届きません。

```sh
docker compose exec oss oss subscribe
docker compose pause mrfp
```

MRFP の変化を問い合わせる OAM の要求は、10 秒ほどのうちにタイムアウトし、OSS に `notifyPotentialFaultyAlarmList` が届きます。

```json
{"href":"http://oam:8080/SubNetwork=ims/ManagedElement=mrfp","notificationId":2113906541120775,
 "notificationType":"notifyPotentialFaultyAlarmList","eventTime":"2026-11-24T10:20:31Z","systemDN":"SubNetwork=ims",
 "reason":"serviceprovider-NE communication error"}
```

`href` は、正しくない可能性がある部分の最上位のオブジェクトです。ここではノード 1 台の全体を指します。ノードと通信できないあいだは、一覧も同じことを示します。

```sh
docker compose exec oss oss alarms
```

```json
"attributes": {
  "operationalState": "ENABLED",
  "numOfAlarmRecords": 0,
  "unreliableAlarmScope": "SubNetwork=ims,ManagedElement=mrfp",
  "alarmRecords": {}
}
```

応答には MRFP の記録がまったく入りません。記録が無いという意味ではなく、OAM が状態を取得できなかったという意味です。MRFP の一時停止を解除します。

```sh
docker compose unpause mrfp
```

MRFP が次に応答すると、OSS に同じ `href` の `notifyAlarmListRebuilt` が届きます。`reason` は `System-NE communication error`、`alarmListAlignmentRequirement` は `ALIGNMENT_REQUIRED` で、一覧の `unreliableAlarmScope` は無くなります。`ALIGNMENT_REQUIRED` は、その部分に、通知していない変化があることを示します (TS 28.111 8.5.2)。OSS は、その部分を `objectInstance` で選ぶ `filter` を付けて読み直します。書き方は前の節と同じ形です。

```sh
docker compose exec oss oss alarms -filter \
  '/AlarmList[id="1"]/attributes/alarmRecords/*[contains(objectInstance,"ManagedElement=mrfp")]'
```

OAM が `ALIGNMENT_REQUIRED` の `notifyAlarmListRebuilt` を送るのは、ほかに 3 つの場合です。どれも、通知していない変化があるためです。

| 場合 | `href` | `reason` |
| --- | --- | --- |
| ノードが再起動し、アラームの一覧が新しく作られた | そのノード | `System restarts` |
| OAM が読む前に、ノードの変化の記録がジャーナルから削除された。または、一覧が上限に達して記録が破棄された | そのノード | `indeterminate` |
| 通知がこの OSS に届かなかった。接続できない、5 秒のうちに応答が無い、204 以外が返った | SubNetwork 全体、`http://oam:8080/SubNetwork=ims`。その購読にだけ送る | `indeterminate` |

OAM は通知を再送しません。通知が届かなかったあと、その OSS に送るのは、この `notifyAlarmListRebuilt` だけです。OAM は、アラームが変化したかどうかに関わらず、OSS が受け取るまで 30 秒ごとにこの通知の送信を試みます。OSS が受け取ったら、ほかの通知の送信を再開し、OSS は一覧を読み直します。ただし、この通知を送っているあいだにアラームが変わったときは、OSS がその変化の前に一覧を読んだ可能性があるので、次の送信の時刻にもう一度送ります。OSS が応答しないとき、OAM が待つのは 1 回の 5 秒だけです。通知ごとに待つことはなく、ほかの OSS への通知も遅れません。

`notificationTypes` か `notificationFilter` で `notifyAlarmListRebuilt` が対象から外れている購読には、この通知を送りません。通知が届かなかったあと、その購読には、次の送信の時刻まで、最長で 30 秒、何も送りません。その時刻になると、OAM は、通知が届かなかったという記録を消し、通知の送信を再開します。このことを OSS には伝えません。OSS には、届かなかった通知があることを知る手段が無いので、一覧を読み直す必要があることも分かりません。

2 台以上のノードが応答しないとき、`unreliableAlarmScope` は SubNetwork 全体の `SubNetwork=ims` になります。そのあいだも、通知はノードごとに 2 つずつ届きます。

## OAM を複数のインスタンスで動かすとき

この手順書のデプロイでは、OAM は 1 つです。`oam` の役割は、設定に 1 つの Valkey サーバーを指す `store` の節があれば、複数のインスタンスを同時に動かせます。購読は Valkey に保存し、ノードの監視はインスタンスのあいだで分担します。1 つのノードを監視するのは、どの時点でも 1 つのインスタンスです。監視の担当は 15 秒のリースで管理し、担当のインスタンスが 5 秒ごとに更新します。各インスタンスは、5 秒ごとに、動作中であることを示す情報 (presence) を同じ保存先に書きます。

あるインスタンスと 1 台のノードのあいだの通信だけが切れ、ほかのインスタンスはそのノードと通信できることがあります。そのノードを監視しているインスタンスは、要求への応答が最初に無かった時点で、前の節と同じく `notifyPotentialFaultyAlarmList` を送ります。3 回続けて応答が無ければ、そのインスタンスは、そのノードと通信できないことを presence に書き、同じことを書いていないインスタンスがほかにあれば、監視の担当のリースを解放します。別のインスタンスがリースを取得し、最後に通知したイベントより後のイベントをノードに問い合わせて、応答を受けます。担当を引き継いだインスタンスが `System-NE communication error` の `notifyAlarmListRebuilt` を送り、一覧の `unreliableAlarmScope` は無くなります。ノードそのものは止まっていません。OSS は、一覧のその部分を読み直します。担当を解放したインスタンスは、約 5 秒ごとに、監視と同じ要求をノードに送り、応答があれば、通信できないことを presence に書くのをやめます。

```text
OSS                        oam-1                       oam-2                      Valkey              S-CSCF
 |                           |  GET alarm-events: the link is broken                 |                   |
 |                           |-------------------------------------------------------------------------x |
 |  POST notifyPotentialFaultyAlarmList                  |                           |                   |
 |<--------------------------|                           |                           |                   |
 |  204                      |                           |                           |                   |
 |-------------------------->|                           |                           |                   |
 |                           |  GET alarm-events, twice more                         |                   |
 |                           |-------------------------------------------------------------------------x |
 |                           |  presence: cannot reach scscf                         |                   |
 |                           |------------------------------------------------------>|                   |
 |                           |  release the lease of scscf                           |                   |
 |                           |------------------------------------------------------>|                   |
 |                           |                           |  take the lease of scscf  |                   |
 |                           |                           |-------------------------->|                   |
 |                           |                           |  GET alarm-events, waits  |                   |
 |                           |                           |---------------------------------------------->|
 |                           |                           |  200                      |                   |
 |                           |                           |<----------------------------------------------|
 |  POST notifyAlarmListRebuilt                          |                           |                   |
 |<------------------------------------------------------|                           |                   |
 |  204                      |                           |                           |                   |
 |------------------------------------------------------>|                           |                   |
 |                           |  GET alarm-events, again every 5 s or so              |                   |
 |                           |-------------------------------------------------------------------------x |
 |                           |                           |  GET alarm-events, waits  |                   |
 |                           |                           |---------------------------------------------->|
```

- どのインスタンスもノードと通信できないとき (ノードそのものが止まっているときなど) は、すべてのインスタンスが通信できないと書き、監視の担当は変わりません。担当がインスタンスのあいだで次々に移ることはありません。OSS に届くのは、`notifyPotentialFaultyAlarmList` が 1 つと、ノードが復旧したときの `notifyAlarmListRebuilt` が 1 つです。
- OSS に届くのは前の節の 2 つの通知で、下の表のフィルタで見つかります。イベントを問い合わせる要求は、ポート 8085 の保守用の API です。Wireshark は、このポートを既定では HTTP としてデコードしません。
- この手順書のデプロイは OAM を 1 つだけ動かすので、このやり取りは起きません。OAM のインスタンスが共有する保存先の試験 `TestAnInstanceThatCannotReachANodeHandsItsWatchOver` と `TestTheWatchOfANodeThatNoInstanceReachesStays` が、1 つの保存先で 2 つの OAM のサーバーを動かし、このやり取りを確かめます。`KVSTORE_VALKEY_ADDR` が Valkey のサーバーを指していれば、Valkey でも確かめます。

## Wireshark の表示フィルタ

| フィルタ | 見つかるもの |
| --- | --- |
| `http && ip.addr == 172.28.0.66` | OSS と OAM のあいだのやり取りのすべて。 |
| `http.request.method == "PUT" && http.request.uri contains "NtfSubscriptionControl="` | 購読。応答に `Location` が入る。 |
| `http.request.method == "DELETE" && http.request.uri contains "NtfSubscriptionControl="` | 購読の終わり。 |
| `http.request.uri contains "AlarmList=1?filter="` | filter を付けた一覧の読み出し。 |
| `json.key == "unreliableAlarmScope"` | 一覧に信頼できない部分があることを示す応答。 |
| `http.request.method == "PATCH" && http.content_type == "application/merge-patch+json"` | JSON Merge Patch で送る確認。 |
| `http.request.uri == "/notifications"` | OAM が OSS に送る通知。 |
| `json.member_with_value == "notificationType:notifyNewAlarm"` | 新しいアラーム。 |
| `json.member_with_value == "notificationType:notifyAckStateChanged"` | 確認の通知。 |
| `json.member_with_value == "notificationType:notifyClearedAlarm"` | 解除されたアラーム。 |
| `json.member_with_value == "notificationType:notifyPotentialFaultyAlarmList"` | 応答しなくなったノード。 |
| `json.member_with_value == "notificationType:notifyAlarmListRebuilt"` | 一覧のうち、読み直しが必要な部分の通知。 |

`scripts/e2e-fm.sh` は、この手順書の手順を実行し、やり取りを 1 つずつキャプチャで確かめ、この表のフィルタをすべてそのキャプチャに適用します。フレームが 1 つも見つからないフィルタがあれば、試験は失敗します。キャプチャは `captures/` に、やり取りのフレームは `e2e-out/fm-ladder.txt` に残ります。

## このプロジェクトで簡略化していること

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| OAM。TS 28.111 6.11、6.12 | OAM が OSS に提供するアラームの一覧の `unreliableAlarmScope` は、応答しないノードが 1 台ならそのノードを、2 台以上なら `SubNetwork` 全体を示す。応答しないノードを列挙することはない。 | アラームの一覧の OpenAPI のファイルは、この属性の型を 1 つの DN と定義している。TS 28.111 7.4.1 では複数の値を持てるが、一覧全体も、6.11 がこの属性で示すことを認めている範囲の 1 つであるため。 |
| OAM。TS 32.158 6.1.2、6.2.2 | そのアラームの一覧の読み出しは、`attributes` と、`BASE_ONLY` 以外の scope を受け付けない。`fields` で選べるのはアラームの記録だけ。それ以外には 500 と `QUERY_PARAMS_TOO_COMPLEX` を返す。 | アラームの一覧の下にはオブジェクトが無いので、どの scope を指定しても、対象は一覧そのものだけになる。また、OSS が一覧から読むのはアラームの記録であるため。 |
| OAM。TS 32.158 6.3.1 | 2 台以上のノードにまたがって、アラームの記録を確認する patch は、500 と `SERVER_LIMITATION` で拒否する。ボディ全体を検査したあと、どのノードにも問い合わせずに拒否するので、どの一覧も変わらない。 | patch は、全体を適用するか、まったく適用しないかのどちらかでなければならない。複数のノードにまたがる patch でこれを守るには、ノードのあいだの 2 相コミットが要る。OSS は、代わりにノードごとに patch を送れるため。 |
| OAM。TS 28.111 A.1.4 | アラームを確認する patch の 3 つの形のうち、JSON Merge Patch だけを受け付ける。JSON Patch と 3GPP の 2 つの形には 415 を返す。 | 3GPP の形の media type の綴りが、TS 28.532 と TS 32.158 で違う。また、確認には Merge Patch で足りるため。 |
| OAM。TS 28.622 4.3.22.1 | `notificationTypes` の無い OSS の購読に送るのは、アラームの 6 つの通知だけ。OAM は TS 28.532 の構成の通知を送らないので、購読の作成も削除も通知しない。購読の範囲は `SubNetwork` 全体。 | 障害監視に必要なのはアラームの通知だけで、一部のノードのアラームだけが欲しい OSS は `notificationFilter` で選べるため。 |
| OAM。TS 28.111 7.3.2.1、8.5 | ノードのアラームの一覧が上限に達して記録を破棄したことを、そのノードを `href` に入れた `notifyAlarmListRebuilt` (`ALIGNMENT_REQUIRED`、`indeterminate`) で OSS に通知する。実際に一覧を作り直したわけではない。 | TS 28.111 は、上限に達した一覧が記録を破棄することを許しているが、破棄を伝える通知を定義していない。この通知は、アラームの変化の一部が通知されなかったことを表すので、OSS はその部分の一覧を読み直し、ノードにもう無い記録を削除できるため。 |
| OAM。TS 28.111 8.5.1、8.5.2 | 通知を受け取らなかった宛先には、一覧全体を対象にした `notifyAlarmListRebuilt` (`ALIGNMENT_REQUIRED`、`indeterminate`) を受け取るまで、何も送らない。この通知はその購読だけに送る。受け取らなかった通知は再送しない。 | TS 28.111 は、一覧を作り直したときに、この通知をすべての購読者に送る。受け取らなかった通知を再送するには、TS 28.532 の信頼性のある配信の仕組みが要る。代わりに OSS が一覧を読み直す。また、応答しない OSS が、ほかの OSS への通知やノードの監視を妨げないようにするため。 |
| OAM。TS 28.622 4.3.30.4、TS 32.442 5.3.1.1 | トレースのジョブのファイルについて、OAM は `notifyFileReady` も `notifyFilePreparationError` も送らず、OSS はこれらを購読できない。運用者は OAM の API でジョブのファイルを読み、OAM は要求のたびに TCE から一覧を読む。 | TCE はファイルが届いたことを OAM に通知しない。また、OAM はトレースのジョブを運用者向けの API で提供し、OSS には提供しないため。 |

## 後片付け

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

ノードと OSS のスタブを止め、イメージは残すので、次の手順書は新しくビルドせずに始められます。`-v` を付けると OAM のボリュームも削除するので、そこに保存した購読も消えます。
