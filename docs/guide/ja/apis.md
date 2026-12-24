# HTTP の API

[English](../en/apis.md)

このプロジェクトのノードは、SIP と Diameter のほかに HTTP でも通信します。その API の一部は、3GPP の仕様に従っています。これらは仕様の OpenAPI のファイルで定義されていて、実際の網でもノードのあいだで使われます。残りはこのプロジェクト独自のものです。製品ごとの独自のインタフェースに当たるもので、網の運用や、学習用のツールの操作に使います。このページでは、標準の API と、このプロジェクト独自の API を分けて一覧にします。

## 仕様に従う API

Ut は XCAP で、XML の API です。その下に並べたほかの API は、仕様の OpenAPI のファイルで定義されています。そのファイルはリポジトリに含めていません。3GPP のファイルサーバーにある仕様書のアーカイブに入っています。各パッケージの説明には、仕様の番号と版、OpenAPI のファイル名、そのファイルのどの操作を実装したかが書いてあります。JSON の型はファイルの属性の名前を使います。試験では、型ごとの属性の名前を、ファイルの同じ名前のスキーマから書き写した一覧と比べます。

| API | クライアントとサーバー | 仕様 | コード |
| --- | --- | --- | --- |
| Ut、付加サービスの XCAP | UE シミュレータが設定を読み書きし、MMTel AS が応答する | TS 24.623 (XCAP、RFC 4825) | [`internal/xcap`](../../../internal/xcap/doc.go) |
| Npcf_PolicyAuthorization、N5 の参照点 | 5GS で、P-CSCF が通話のメディアの認可を PCF に要求する。EPS の Rx に当たる | TS 29.514、`TS29514_Npcf_PolicyAuthorization.yaml` | パッケージ `n5` |
| Nhss_imsUEContextManagement、Nhss_imsUEAuthentication、Nhss_imsSubscriberDataManagement、N70 と N71 の参照点 | I-CSCF と S-CSCF が Cx の代わりに N70 で、AS が Sh の代わりに N71 で HSS に問い合わせる | TS 29.562、`TS29562_Nhss_imsUECM.yaml`、`TS29562_Nhss_imsUEAU.yaml`、`TS29562_Nhss_imsSDM.yaml` | パッケージ `nhss` |
| どの SBI にも共通の部分。HTTP/2、JSON、エラー応答 | パッケージ `n5` と `nhss` | TS 29.500 と、TS 29.571 の ProblemDetails (`TS29571_CommonData.yaml`) | パッケージ `sbi` |
| OSS 向けの障害監視。SubNetwork の AlarmList を、汎用のプロビジョニング操作 (ProvMnS) で読み、アラームを確認する。その通知の購読 (NtfSubscriptionControl) | `oam` の役割が提供し、OSS のスタブの `oss` が使う ([アラームを OSS に通知する](oss.md)) | TS 28.111 V20.0.0 と TS 28.532 V20.2.0 を、TS 32.158 V20.1.0 の REST の規則に従って提供する。`TS28111_FaultNrm.yaml` と `TS28111_FaultNotifications.yaml` の 19.3.0、`TS28532_ProvMnS.yaml` の 19.2.0、`TS28623_SubscriptionControlNrm.yaml` の 19.4.0 | パッケージ `mns` と [`internal/oam`](../../../internal/oam/doc.go) |

このうち Compose のプロジェクトで動くのは Ut と障害監視です。残りの 3 つは[どのノードでも動いていないコード](README.md#どのノードでも動いていないコード)なので、キャプチャには現れません。パッケージは `internal` の下にあります。

障害監視は、OSS 向けの OAM のインタフェース (Itf-N) です。OAM は、自分の API に加えて、`{MnSRoot}` の下でこのインタフェースを提供します。Compose のプロジェクトでは `{MnSRoot}` は `http://oam:8080/3GPPManagement` です。パスと操作は次のとおりです。

| メソッドとパス | 操作 (TS 28.532) | 応答 |
| --- | --- | --- |
| `GET {MnSRoot}/ProvMnS/v19/SubNetwork=ims/AlarmList=1`。クエリに `filter`、`dataNodeSelector`、`fields`、`scope` を付けられる | `getMOIAttributes` (12.1.1.1.3) | 200。アラームの記録が入った AlarmList |
| `PATCH {MnSRoot}/ProvMnS/v19/SubNetwork=ims/AlarmList=1`。`application/merge-patch+json` | `modifyMOIAttributes` (12.1.1.1.4)。確認と、確認の取り消し | 204 |
| `PUT {MnSRoot}/ProvMnS/v19/SubNetwork=ims/NtfSubscriptionControl={id}` | `createMOI` (12.1.1.1.2.1)。購読する | 201 と `Location`。購読を置き換えたときは 200 |
| `GET {MnSRoot}/ProvMnS/v19/SubNetwork=ims/NtfSubscriptionControl={id}` | `getMOIAttributes` | 200。購読 |
| `DELETE {MnSRoot}/ProvMnS/v19/SubNetwork=ims/NtfSubscriptionControl={id}` | `deleteMOI` (12.1.1.1.5)。購読を終了する | 204 |
| OAM から、購読の `notificationRecipientAddress` への `POST` | TS 28.111 が定める 6 つのアラーム通知のどれか | OSS が 204 を返す (TS 32.158 5.5.4) |

エラー応答のボディは TS 32.158 6.6 の形で、`type` と `reason` が入ります。パッケージ `mns` は、OpenAPI のファイルにある属性の名前で型を定義しています。`oss` のコマンドも、同じ型を使って OAM からのメッセージを検査します。

## このプロジェクト独自の API

3GPP は、要素管理システムとネットワーク要素のあいだのインタフェース (TS 32.600 4.2.1.3) や HSS のプロビジョニングのインタフェースのように、一部のインタフェースを製品の実装に任せています。ほかに、試験用の UE を制御する API やラボそのもののように、学習用の環境のために用意した API もあります。これらの API には、どれもコードと同じディレクトリに OpenAPI 3.1 のファイルがあります。パッケージの試験は、すべての要求と応答を、検査用のコードでファイルの定義と照合します。ハンドラーとファイルのあいだで、パス、フィールド、ステータスコードが違えば試験が失敗するので、ファイルの内容はコードの動作と一致しています。試験では、ファイルの定義に違反する要求も送ります。たとえば、必須のフィールドが無いボディや、上限を超える値の入ったボディです。保守用の API では、1 日を超えるドレインを要求するもの (86400 を超える `timeout_seconds`) が当たります。ハンドラーがそうした要求を 4xx で拒否せずに受け付けると、試験は失敗します。

| API | 提供する役割やポート | OpenAPI のファイル |
| --- | --- | --- |
| ノードの保守用の API。役割の状態、ドレイン、設定、ログのレベル、アラームの一覧、S-CSCF と P-CSCF の Trace Session | 各ノードの保守用のポート | [`internal/maintenance/openapi.yaml`](../../../internal/maintenance/openapi.yaml) |
| OAM の API。全ノードの操作、設定の履歴、加入、試験用の利用者、バックアップ、トレースのジョブ | `oam` の役割 | [`internal/oam/openapi.yaml`](../../../internal/oam/openapi.yaml) |
| HSS のプロビジョニング API | `hss` の役割のプロビジョニング用のポート | [`internal/hss/openapi.yaml`](../../../internal/hss/openapi.yaml) |
| TCE の API。保存しているファイルの Trace Reference の一覧と、FTP で届いた TS 32.423 のトレースのファイルの、Trace Reference ごとの一覧を返す。ファイルは、受け取ったままの形か、メッセージの SIP のテキストで返す。Trace Reference ごとに削除する操作もある | `tce` の役割 | [`internal/tce/openapi.yaml`](../../../internal/tce/openapi.yaml) |
| ラボの API。HEP のコピーから得たメッセージ、通話、登録と、そのうち TCE のトレースのファイルに記録されたメッセージの情報を返す。HSS、EPC スタブ、障害注入のエージェント、UE シミュレータへの要求を、ラボが中継するパスもある | `lab` の役割 | [`internal/lab/openapi.yaml`](../../../internal/lab/openapi.yaml) |
| UE シミュレータの制御 API | `ue serve` | [`internal/ue/openapi.yaml`](../../../internal/ue/openapi.yaml) |
| メディア中継ノードの制御 API。API の操作の 1 つずつが H.248 のコマンドに対応する | IMS-AGW、TrGW、MRFP | [`internal/agw/openapi.yaml`](../../../internal/agw/openapi.yaml) |

アクセス網のスタブと障害注入のエージェントにも独自の API があり、パッケージの説明に書いてあります。EPC スタブの API の要求には、TS 24.301 の NAS のメッセージに合わせた名前を付けています ([`internal/epc`](../../../internal/epc/http.go))。5GC のスタブの要求の名前は、TS 24.501 のメッセージに合わせています (パッケージ `fivegc`。どのノードでも動いていません)。障害注入のエージェントの API は [`internal/fault`](../../../internal/fault/http.go) にあります。

加入者の管理には、OSS 向けの標準のインタフェースがあります。ただ、その情報モデルには、加入者の長期鍵 (K)、OPc、SIP Digest のパスワードを入れる属性がありません。詳しい説明と、HSS のプロビジョニング API をこのプロジェクト独自のものにした理由は、[UE が IMS に登録する流れを追う](registration.md)にあります。

## 保守用の API で省いたこと

保守用の API が返すアラームの一覧は TS 28.111 に従い、次のものを省いています。それぞれに、パッケージ `maintenance` の `SIMPLIFIED:` のコメントがあります。

| 場所 | 省いたこと | 理由 |
| --- | --- | --- |
| アラームの一覧、TS 28.111 7.3.1.3 と 7.4.1 | セキュリティのアラームの種類。 | セキュリティのアラームには、サービスの利用者を示す属性があり、この網では加入者に当たります。この実装のアラームには加入者の情報を入れないので、一覧の大きさは加入者の数に比例しません。 |
| アラームの一覧、TS 28.111 7.3.1.2 | アラームの記録にある任意の属性のほとんど (backedUpStatus、trendIndication、相関の属性、誰がアラームを解除したかの属性など)。alarmChangedTime、specificProblem、additionalText と、`ackSystemId` を含む確認の属性と、必須の notificationId は実装しています。 | これらの値を設定できる役割がありません。この実装のアラームは、発生させたノード自身が解除し、アラームどうしの相関を調べる役割もありません。 |
| アラームの一覧、TS 28.111 7.3.2.2 と 6.13 | 一覧の operationalState、administrativeState、unreliableAlarmScope。 | ノードが応答しているあいだは一覧も必ず使えるので、operationalState は常に `ENABLED` になります。一覧にすべてのアラームを保持できなくなったことは、代わりに `dropped_records` で示します。 |
| アラームの一覧、TS 28.111 6.3 と 7.4.1 | `object_instance` は Distinguished Name に似た形式の文字列で、正式な Distinguished Name ではありません。クラスは TS 28.622 の汎用の ManagedElement と ManagedFunction で、ネットワークリソースモデルに無いクラスの Peer も使い、値をエスケープしません。 | ここのノードはネットワークリソースモデルの管理対象ではなく、すべての役割に TS 28.705 の IMS のクラスがあるわけでもないためです。 |

解除したアラームは、確認されるまで一覧に残ります (TS 28.111 6.14)。また、運用者か機械 (自動処理) による確認が済むまでは、記録を一覧から削除すべきではありません (6.7)。解除したアラームが 1 時間以内に確認されなければ、ノードが自動で確認します。ノードは `ack_user_id` を `retention`、`ack_system_id` を自分の名前にしてアラームを確認し、記録は、運用者が確認した解除済みのアラームと同じように一覧から削除されます。自動で確認しなければ、運用者が見ていない一覧に、復旧済みの障害の記録が上限までたまり続けます。TS 28.111 は、外部からの確認を受け付けない producer に、自分でアラームを確認することを求めています (5 章の `REQ-FM-MC-12`)。外部からの確認を受け付ける producer についての規定は無いので、この自動の確認は、このプロジェクトが定めた動作です。`ack_user_id` が `retention` になるので、運用者の確認と区別できます。
