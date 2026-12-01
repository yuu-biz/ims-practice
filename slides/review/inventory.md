# デッキごとの構図と Book 図

基準は `work` の `49b6b8c7`。着手時の作業ツリーに差分はありませんでした。直近の修正により、登録は全体図に戻り、SMS の再送結果は一段階にまとまっています。通話の図は S-CSCF が自分に送る PRACK を描いています。開いた段階の末尾の行を PPTX に残す処理と、アドレス移動・読み物表示で再生を止める処理も基準に含めました。

## 代表場面で直したこと

- **生成と保存。** `challenge/nonce` で MAA 由来の H(A1) と生成した N1 を示し、`challenge/store` では前段の MAA の線を外して S-CSCF の内部を拡大します。保存元と保存先の N1 に同じ太枠を付け、PutChallenge の矢印を残しました。401 の送出を次のチェックポイントにしたので、認証待ちの記録が送信後も残ることを静止画でも追えます。
- **検証。** `accept/read` で認証待ちの記録を読み、既存の `accept/compare` で応答を照合します。`SCSCF.check` は、保存した H(A1) と **届いた** 認証情報から計算した response が一致した後で、受信した nonce と保存値、最初の nc を確かめます。N1 は例示値です。[実装](../../internal/scscf/scscf.go)・[Book](../../docs/book/ja/registration-two-registers.md)
- **経路の比較。** 元の `routes/path` で、P-CSCF に入る矢印の送り手が画面外にありました。全区間を収めた試作では、表示しない I-CSCF の列の余白が残りました。3 ノードの左右順を保って空の列を詰め、どちらの方向でも UE、P-CSCF、S-CSCF を同じ位置に置きました。保存と利用は `route-path-store`、`route-sr-store` と 4 本の既存の INVITE イベントを使います。[同じ表示幅での試作比較](routes-layout-study.png)・[Book](../../docs/book/ja/registration-routes.md)
- **中継先の復旧。** 基準版では Book の章に静止図だけがありました。通話デッキの `rollback` は新しいアンサーが成立する前に 488 を受け、復旧が成功する例です。`restored` と `forwarded` は別の停止点です。[実装](../../internal/pcscf/session.go)・[Book](../../docs/book/ja/design-media-rollback.md)

## 経路の最終確認

Chromium で最終版の `routes/path` と `routes/service-route` を直接開きました。Editorial、Graphite、Forest の日英両方を 1920×1080、1280×720、640×360、390×844 で確認しました。48 通りすべてで UE、P-CSCF、S-CSCF の名前が図の幅に収まり、両ホップのフィールドが表示されました。フィールド欄の縦のあふれとページの横スクロールはありませんでした。

## 原稿と図の対応

全ページの見出し、日英共通の ID、構図の判断は [ページ別の棚卸し](pages.md) にあります。

シーン数と段階数は片言語の原稿、Book 図数は日本語本文からの参照を数えています。日英で同じ ID を使います。「保持」のデッキにも生成器のテーマ・描画・操作の変更が適用されます。

| デッキ | シーン | 段階 | Book 図の参照 | 構図の判断 |
| --- | ---: | ---: | ---: | --- |
| [00-go](../decks/ja/00-go.md) | 11 | 47 | 5 | 保持。select は待つ主体、locks は所有者を図に残します。コードと表のページはそのまま読めます。 |
| [01-packages](../decks/ja/01-packages.md) | 6 | 19 | 3 | 保持。依存関係は地図、実行順を追う trace と trace-scscf はライフラインで示します。 |
| [02-network](../decks/ja/02-network.md) | 6 | 31 | 3 | 保持。全体のノード紹介から、SIP と Diameter の区間を順に拡大します。プロトコルの異なる線種を残します。 |
| [03-captures](../decks/ja/03-captures.md) | 8 | 34 | 8 | 保持。copies は送受信側それぞれのコピー、transactions はホップごとの要求と応答を区別します。 |
| [04-registration](../decks/ja/04-registration.md) | 14 | 85 | 21 | 構図と段階を調整。challenge の N1、accept の計算と nonce 照合、routes の保存先と両方向を変更しました。 |
| [05-call](../decks/ja/05-call.md) | 18 | 99 | 15 | rollback を追加。元の通話の地図とシーケンスは保持し、未確定の再交渉だけを独立した状態比較にしました。 |
| [06-sms](../decks/ja/06-sms.md) | 20 | 115 | 13 | layers の TP、RP、SIP で、一つ前の層の値と、新しくそれを包んだ値を対応づけました。再送の手順は保持します。 |
| [07-mmtel](../decks/ja/07-mmtel.md) | 17 | 81 | 18 | 保持。サービスごとの iFC と分岐、呼転送タイマーの比較をそれぞれの構図で示します。 |
| [08-mrf](../decks/ja/08-mrf.md) | 9 | 59 | 12 | mix で B、C、phone1 が受け取る B + C を同時に強調しました。残る参加者の出力も同じ図で読めます。 |
| [09-volte](../decks/ja/09-volte.md) | 10 | 88 | 12 | precondition で発信側の local と着信側の local / remote を区別し、Met の判定と 180 を別の段階で示します。 |
| [10-interconnect](../decks/ja/10-interconnect.md) | 15 | 88 | 20 | 保持。2 網の境界は全体図、両側の SIP ダイアログとメディアの違いは個別の区間で示します。 |

## Book の各図に対応する段階

章の各項目は `scene/step` です。図は `figures/<deck>.<scene>.<step>.svg` に生成します。同じデッキを開き、この ID をアドレスの `#` の後ろに付けると対応する停止状態が開きます。

### 00-go

- [design-registration-order](../../docs/book/ja/design-registration-order.md) — `locks/b`
- [go-reading](../../docs/book/ja/go-reading.md) — `interfaces/relay`, `goroutines/owner`, `locks/b`, `terms/fields`

### 01-packages

- [design-shared-state](../../docs/book/ja/design-shared-state.md) — `state/shared`
- [overview](../../docs/book/ja/overview.md) — `one-binary/two`, `state/shared`

### 02-network

- [overview](../../docs/book/ja/overview.md) — `jobs/core`, `sip-points/border`, `diameter-points/rx`

### 03-captures

- [observing](../../docs/book/ja/observing.md) — `copies/received`, `one-arrow/join`, `infer/link`, `transactions/hops`, `transactions/answer`, `transactions/ack`, `dialogs/icid`, `one-file/file`

### 04-registration

- [design-registration-order](../../docs/book/ja/design-registration-order.md) — `registration-order/refuse`
- [overview](../../docs/book/ja/overview.md) — `overview/done`
- [registration-lifecycle](../../docs/book/ja/registration-lifecycle.md) — `pcscf-subscribe/notify`, `ue-subscribe/notify`, `third-party/register`, `third-party/pur`, `deregister/notify`, `failures/rejected`, `failures/forbidden`
- [registration-routes](../../docs/book/ja/registration-routes.md) — `routes/register`, `routes/path`, `routes/service-route`
- [registration-stale-deregistration](../../docs/book/ja/registration-stale-deregistration.md) — `registration-order/refuse`, `registration-order/accepted`
- [registration-two-registers](../../docs/book/ja/registration-two-registers.md) — `overview/done`, `select/choose`, `challenge/assign`, `challenge/store`, `second-register/compare`, `accept/registered`
- [registration](../../docs/book/ja/registration.md) — `overview/settled`

### 05-call

- [call-signaling](../../docs/book/ja/call-signaling.md) — `shape/prack-next`, `answer/ue1-sdp`, `unregistered/refuse`, `unknown-number/r404`, `shape-bye/bye-last`
- [call](../../docs/book/ja/call.md) — `overview/term`, `orig-scscf/uri`, `entry/lia`, `term/path`, `shape-confirm/confirm-last`, `media/deliver`, `shape-bye/bye-last`
- [design-media-rollback](../../docs/book/ja/design-media-rollback.md) — `rollback/forwarded`
- [overview](../../docs/book/ja/overview.md) — `overview/term`, `media/deliver`

### 06-sms

- [design-sms-duplicates](../../docs/book/ja/design-sms-duplicates.md) — `overview/deliver`
- [sms](../../docs/book/ja/sms.md) — `overview/status`, `ifc/deliver-on`, `register/pur`, `sc-accept/ofa`, `sc-deliver/tfr`, `delivery-report/tfa`, `status-report/send`, `absent/ignored`, `absent/hold`, `alert/alert`, `memory-back/ack`, `retry/clear`

### 07-mmtel

- [design-as-unavailable](../../docs/book/ja/design-as-unavailable.md) — `ifc/send`, `odi/odi`
- [mmtel](../../docs/book/ja/mmtel.md) — `ifc/default`, `sescase/term`, `odi/odi`, `document/nocopy`, `ut-change/reread`, `normal/tip`, `oir/strip`, `cfu/ocb`, `cfnl/sar`, `cfnr/timer`, `cfnr-divert/early`, `barring/bar`, `cw-hold/cw`
- [services](../../docs/book/ja/services.md) — `where/mrf`, `ifc/send`, `odi/whole`

### 08-mrf

- [mrf](../../docs/book/ja/mrf.md) — `roles/mrfp`, `early/offer`, `early/early`, `announce/ack`, `announce/bye`, `cat/ask`, `cat/tone`, `cat/answer`, `psi/srv`, `mix/sum`, `rejoin/tell`
- [services](../../docs/book/ja/services.md) — `roles/media`

### 09-volte

- [access-and-borders](../../docs/book/ja/access-and-borders.md) — `nodes/added`, `answer/respond`, `media/forward`
- [volte](../../docs/book/ja/volte.md) — `attach/accept`, `challenge/maa`, `challenge/strip`, `answer/verify`, `answer/ok`, `signalling-path/notfound`, `media/forward`, `precondition/alert`, `release/ue`

### 10-interconnect

- [access-and-borders](../../docs/book/ja/access-and-borders.md) — `networks/border`, `legs/hidden`, `media/ends`
- [interconnect](../../docs/book/ja/interconnect.md) — `refpoints/ix`, `exit/enum`, `exit/border`, `exit/send`, `entry/tel`, `media/rtp`, `four-dialogs/all`, `dialogs/compare`, `mismatch/c488`, `screen/nothing`, `sms/range`, `sms/relay`, `sms/forward`, `sms-b/host`, `sms-b/report`, `sms-absent/alert`, `conference/record-route`
