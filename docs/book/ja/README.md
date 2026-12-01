# IMS の仕組みを実装から読む

[English](../en/README.md)

スマートフォンで番号を押すと相手が鳴り、声が届きます。この本は、そのあいだに携帯電話の網の中で起きていることを、電話のための仕組み IMS を中心に説明します。題材は、3GPP の IMS を学習用に実装したこのリポジトリです。読むだけで分かるように書いていて、構成を動かしたり、問いに答えたりする必要はありません。

初めて読む人は、[この本の読み方](preface.md) から入門を順に読んでください。電話をかける体験から始め、最初の登録と 1 本の通話まで、前の章の言葉だけで読み進められます。

## 入門（電話の体験から最初の通話まで）

1. [この本の読み方](preface.md)
2. [電話をかけると何が起きるのか](phone-call.md)
3. [声はネットワークの中で何になるのか](voice-as-data.md)
4. [回線交換とパケット交換](circuits-and-packets.md)
5. [端末から相手までの道](network-layers.md)
6. [標準は誰が決めるのか](standards.md)
7. [つながることと登録すること](connect-then-register.md)
8. [最初の登録](first-registration.md)
9. [1 本の通話](first-call.md)

## この実装で流れを追う

入門で見た登録と通話を、このリポジトリの構成のノード、ヘッダ、キャプチャ、コードで追い直します。

- [IMS が受け持つ仕事](overview.md)
- [信号を観測する](observing.md)
- [登録で決まる 3 つのこと](registration.md)
- [番号から相手の電話へ](call.md)
- [アプリケーションサーバーが加えるサービス](services.md)
- [携帯のアクセスと、別の事業者の網](access-and-borders.md)

## 中級（仕様の条件と実装の対応）

条件が変わると、どの判断、状態、メッセージが変わるかを、仕様の条項と、判断するコードと、それを確かめる試験で追います。各章は、前提にする章を最初に挙げます。

- 登録
  - [REGISTER が 2 回送られる理由](registration-two-registers.md)
  - [Path と Service-Route の使い分け](registration-routes.md)
  - [遅れて届いた登録の解除が、新しい登録を消さない理由](registration-stale-deregistration.md)
  - [登録の更新、解除、購読、網からの取り消し](registration-lifecycle.md)
- [通話のトランザクション、ダイアログ、メディアの交渉](call-signaling.md)
- [iFC と MMTel AS の付加サービス](mmtel.md)
- [SMS の配達と報告](sms.md)
- [MRF の音声ガイダンス、呼び出し音、会議](mrf.md)
- [VoLTE の登録と通話](volte.md)
- [網間接続](interconnect.md)

## 上級（仕様を踏まえた設計の判断）

標準が決めていることと、実装や運用が選ぶことを分け、選べる方法を比べて、この実装の判断と限界を説明します。各章は、前提にする中級の章を挙げます。

- [登録の順序と期限](design-registration-order.md)
- [複数台と障害で引き継ぐもの](design-shared-state.md)
- [アプリケーションサーバーが使えないとき](design-as-unavailable.md)
- [SMS の再送と重複](design-sms-duplicates.md)
- [メディアの再交渉が失敗したとき](design-media-rollback.md)
- [保守で止めることと、突然失うこと](design-maintenance.md)

## 付録

- [コードを読むための Go](go-reading.md)
- [自分で動かす](reproduce.md)

## スライドと手順書

同じ問いを図と段階で見せるスライドが [slides/](../../../slides/README.ja.md) にあります。構成を動かす手順と、キャプチャで見るヘッダの一覧は、手順書 [docs/guide/ja/](../../guide/ja/README.md) にあります。
