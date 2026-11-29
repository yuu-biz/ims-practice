# 開発の進め方

Issue、ブランチ、コミット、PR のルールです。人間の開発者と AI エージェントの両方が従います。

## 開発の記録

開発者とエージェントが読む文書です。学習者向けの README、手順書、用語集、コードからは、これらを指しません。

- [AGENTS.md](AGENTS.md)。AI エージェントと開発者が守るルール。
- [要件定義](docs/requirements.md)。目的、作るもの、作らないもの、未決事項。
- [ロードマップ](docs/roadmap.md)。できていることと、これから作るもの、それぞれの完了条件。
- [設計の記録](docs/design/README.md)。主題ごとに、何を選び、なぜそうしたか。
- [調査の記録](docs/background/)。GSMA のプロファイルと国内標準の調査（[profiles.md](docs/background/profiles.md)）と、主題ごとの調査（[SMS](docs/background/sms.md)、[VoLTE](docs/background/volte.md)、[MMTel と MRF](docs/background/mmtel-mrf.md)、[網間接続](docs/background/interconnect.md)、[冗長構成](docs/background/redundancy.md) など）。
- [確かめられなかった条項](docs/unverified-clauses.md)。条項番号を確かめられなかった記述の一覧。

## Issue とブランチと PR

`main` は常に起動と試験が通る状態に保ちます。

- 作業は Issue から始めます。1 つの Issue を 1 つの PR で閉じます。
- Issue の「今の作り」には動かして確かめたことを書きます。コードを読んだだけで分かったことには「推定」と書きます。動かさずに書いた前提が誤っていると、直す段になって Issue そのものを閉じることになるためです。
- `main` へ直接 push しないでください。変更はすべて PR で入れます。
- CI が通るまで、PR をマージしません。PR を出す前に、ビルドと試験を手元で実行します。
- マージの条件は CI の `all-passed` のチェックです。`ci` のワークフローのすべてのジョブの結果をまとめ、失敗か取り消しが 1 つでもあれば落ちます。
- `ci` のワークフローは変わったファイルの種類に合わせて、要るジョブだけを流します。流さなかったジョブは成功したものとして数えます。どのファイルでどのジョブを流すかは `scripts/ci_changes.py` が決め、`changes` のジョブがこれを実行します。規則に当てはまらないファイルが 1 つでもあれば、すべてのジョブを流します。規則ごとの例は `scripts/ci_changes_test.py` にあります。
  - コード（`cmd/`、`internal/`、`go.mod`、`compose.yaml`、`Dockerfile`、`scripts/`、`.github/` など、下に挙げるもの以外のファイル）が変わったときは、すべてのジョブを流します。共有の SIP と SDP のパッケージや、シナリオのスクリプトも同じです。
  - Go の試験（`_test.go` のファイルと、`testdata/` の下のファイル）だけが変わったときは、そのパッケージの `go vet` と `-race` 付きの試験を `go` のジョブで流し、イメージを作るジョブは流しません。`_test.go` のファイルは、そのパッケージの試験にしか組み込まれないためです。`go` のジョブには Valkey があるので、Valkey を読む試験もそのまま動きます。パッケージが埋め込むかもしれない `testdata/` と、試験だけが import するパッケージ（`internal/kvstore/storetest` など）は、コードとして扱います。
  - `web/lab/` だけが変わったときは、`web-lab` のジョブと、その画面を読む `e2e-lab` を流します。`web/oam/` では `web-oam` と `e2e-oam` です。Go の試験は `web/` を読みません。
  - `deploy/cloud/` が変わったときは `cloud` のジョブを、`deploy/k8s/` が変わったときは `kustomize` のジョブを流し、どちらでも `go` のジョブがすべてのパッケージを試験します。`deploy/k8s` の試験がこの 2 つを読み、ほかの試験も `deploy/` の下のファイルをパスで読むためです。Compose のシナリオは、どちらも読みません。
  - 文書（`.md`、`docs/`、ライセンスのファイル）と `slides/` が変わったときは、スライドの試験（`slide-tests` のジョブ）を流します。スライドの生成器のパッケージはリポジトリのほかのパッケージを import せず、ほかから import されてもいません。スライドの試験は Markdown で書いたスライドと、スライドがリンクする手順書、用語集、README も読みます。Book（`docs/book/`）の本文、図、学習単位の記録も、同じ試験が確かめます。図はデッキのシーンから描き、本文はコードを引くためです。そのため、Book かデッキが名前を挙げるファイル（学習単位の記録が挙げる試験や、本文が引くコード）が変わったときも、スライドの試験を流します。`go` のジョブがすべてのパッケージを試験するときは、スライドの試験もその中で流れます。
  - `docs/guide/` の `capture.md` と `README.md`（`en` と `ja`）が変わったときは、それを Compose の定義と突き合わせる試験（`compose-docs` のジョブ）も流します。
  - 表示フィルタの表を e2e のスクリプトが読む手順書（`docs/guide/en/` の `capture.md`、`interconnect.md`、`mmtel.md`、`mrf.md`、`oss.md`、`sms.md`、`volte.md`）が変わったときは、そのスクリプトを流す e2e のジョブも流します。読むのは英語版だけで、日本語版のフィルタが同じであることは `docs` のジョブが確かめます。どのジョブが手順書の変更で動くかは、`scripts/guide_filters.py --check` が確かめます。
  - 文書の検査（`docs` のジョブ）は、どの変更でも流します。
- `kind` と `slides` のワークフローは、関わるファイルが変わったときだけ動きます。`kind` は、Kubernetes の定義と、イメージの材料（`cmd/`、`internal/`、`web/`、`go.mod`、`go.sum`、`Dockerfile` など）が変わったときに動きます。コードを変えると Kubernetes の上の動きも変わるためです。`_test.go` と Markdown のファイルは、バイナリにもイメージにも入らないので除きます。マージの条件には入っていませんが、動いたときは通してからマージします。
- ワークフローが使う action とツールは、中身が変わらないように指します。
  - GitHub の action（`actions/` で始まるもの）は、メジャー版のタグ（`actions/checkout@v7` など）で指します。runner と同じく GitHub が出しているもので、タグを SHA に替えても、信頼する相手は変わらないためです。メジャー版のタグなら、修正も自動で入ります。
  - ほかの action は、コミットの SHA の全体で指し、`# v1.2.3` のように版をコメントで添えます。タグは付け替えられるので、同じタグでも、あとから別のコードが動くことがあるためです。
  - ダウンロードするツールは、版と sha256 をワークフローに書きます。sha256 は、その版の公式のチェックサムのファイルから取り、どこから取ったかをコメントに書きます。実行のたびにバイナリと同じサーバーからチェックサムを取ってくると、サーバーが別のバイナリを配ったときに、それに合うチェックサムも配れてしまうためです。
- Issue、PR、コミットメッセージは公開されます。開発の記録と同じく、番号で引く書き方、決めた日付、人や作業の分担を指す言葉を書きません（[AGENTS.md](AGENTS.md) の「開発の記録と、学習者が読むものを分ける」）。
- ブランチ名は `<type>/<内容>` にします。`<type>` にはコミットメッセージと同じ種類を使います。例は `feat/cx-mar` や `docs/registration-guide` です。
- 1 つの PR にはロードマップの 1 項目程度のまとまりを入れます。大きくなるときは、順番に積み重ねる複数の PR に分けます。
- PR のマージには「Rebase and merge」を使います。Squash すると、下に書くコミットの単位が 1 つにまとまって失われるためです。
- PR のタイトルはコミットメッセージと同じ形式で、英語で書きます。説明は [PR テンプレート](.github/pull_request_template.md) の見出しに沿って日本語で書きます。

## コミットの単位

1 つのコミットには、検証できる変更を 1 つだけ入れます。

- どのコミットでも、ビルドと試験が通る状態にします。`git bisect` で問題のコミットを探せるようにするためです。
- 目安は仕様の手順 1 つ、またはメッセージ 1 種類への対応です。たとえば「Cx の MAR を送り MAA を処理する」で 1 コミットにします。
- 試験は対象のコードと同じコミットに入れます。バグ修正では、修正と、そのバグを再現する試験を同じコミットに入れます。
- 振る舞いを変える変更と、振る舞いを変えない変更（名前の変更、ファイルの移動、整形）は、別のコミットにします。
- 依存関係の追加と更新は単独のコミットにします。
- 信号の流れを変えたときは、手順書とシーケンス図の更新を同じコミットに入れます。
- 自動生成したファイルは生成元の変更と同じコミットに入れ、生成に使ったコマンドを本文に書きます。

## コミットメッセージ

[Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) の形式を使い、英語で書きます。

```text
<type>(<scope>): <subject>

<body>

Refs: <spec number and clause>
```

`<type>` は次のどれかです。

| type | 使う場面 |
| --- | --- |
| `feat` | 機能の追加 |
| `fix` | バグの修正 |
| `refactor` | 振る舞いを変えないコードの変更 |
| `test` | 試験だけの追加と変更 |
| `docs` | ドキュメントだけの変更 |
| `build` | ビルド、依存関係、コンテナイメージの変更 |
| `ci` | CI の変更 |
| `chore` | 上のどれにも当たらない雑務 |

`<scope>` は変更する部分の名前です。`pcscf`、`icscf`、`scscf`、`hss`、`epc`、`ue`、`media`、`lab`、`sip`、`diameter`、`config`、`ims`（`cmd/ims`）、`capture`、`deploy`、`cloud`、`fault`、`chaos`、`ibcf`、`slides`、`docs` などを使います。コードの構成が決まったら、この一覧を更新します。

- 件名は命令形で、何をしたかを 1 行で書きます。末尾にピリオドを付けません。
- 本文にはなぜその変更をしたかを書きます。件名の繰り返しは書きません。
- 仕様の手順を実装したときは、`Refs:` 行に仕様番号と条項を書きます。複数あるときは `Refs:` 行を複数書きます。
- AI エージェントが作ったコミットには `Co-Authored-By:` の行を残します。会話へのリンクは書きません。公開の履歴に、非公開の会話の場所を残さないためです。
- PR では、CI の `docs` のジョブが `scripts/check_commit_messages.py` で、その PR が足すコミットのメッセージを調べます。件名が上の形式でないもの、件名の末尾にピリオドがあるもの、`Claude-Session:` の行か会話の URL を含むものが 1 つでもあれば落ちます。調べる URL の形は、このスクリプトの `PATTERNS` にあります。`main` にすでにあるコミットは調べません。`git revert` が付ける `Revert "..."` の件名も落ちるので、種類を付けた件名に書き直します。PR を出す前に `python3 scripts/check_commit_messages.py origin/main` で確かめられます。

例:

```text
feat(scscf): send SAR to the HSS on initial registration

After authentication succeeds, the S-CSCF tells the HSS that it now
serves the user. The answer carries the user profile, including the
iFCs.

Refs: TS 24.229 <clause for S-CSCF registration>
Refs: TS 29.228 <clause for SAR>
```

例の `<...>` には実際に確認した条項番号を書きます。

## 言語

文書とメッセージの言語は、対象ごとに分けます。一覧は [AGENTS.md](AGENTS.md) の「言語」にあります。学習者向けの文書（手順書、用語集、README）は英語と日本語の両方で用意します。コードのコメント、コミットメッセージ、PR のタイトルは英語です。Issue と PR の説明、プロジェクトの管理文書は日本語です。

コードのコメントを英語にしたのは、英語版と日本語版の両方の学習者が同じコードを読むためです。コメントを 2 言語で書くと、片方だけが古くなります。

## 試験用のデータ

IMSI、MSISDN、鍵（K、OPc）は試験用の値だけを使います。詳しくは [AGENTS.md](AGENTS.md) を参照してください。
