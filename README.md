# okf

okf は、[Open Knowledge Format (OKF) v0.3](.docs/okf-v0.3/SPEC.md) のバンドルを調べる、読む、書くためのコマンドです。バンドルは、知識を Markdown のファイルにまとめたディレクトリです。その中の、frontmatter に空でない `type` を持つ文書 1 つを概念と呼びます(`index.md` と `log.md` は除きます)。okf は、バンドルが仕様に適合しているかを判定し、概念の一覧を、信頼の度合い(ティア)と情報の鮮度を付けて出します。概念のファイルを書き換えるときは、変える必要のない部分をそのまま残します。ただし、`okf index` は目次を作り直すコマンドで、ルートの `index.md` は本文を、サブディレクトリの `index.md` は全体を置き換えます。手書きの内容があるときは、先に `okf index --check` で、変わるファイルを確かめてください。

## インストール

Go 1.27 以降があれば、`go install` で入ります。Go 1.21 以降なら、自動取得を止めていない限り(`GOTOOLCHAIN=local` など)、足りない版は Go が自動で取得します。

```sh
go install github.com/sori883/okf-cli/cmd/okf@latest
```

`okf` が見つからないと言われたら、入った場所を `PATH` に足します。場所は `go env GOBIN` で分かり、空なら `go env GOPATH` の先頭のディレクトリの下の `bin` です。

ビルド済みのバイナリは [GitHub Releases](https://github.com/sori883/okf-cli/releases) にあります。Linux、macOS、Windows のそれぞれに、amd64 用と arm64 用があります。アーカイブの名前は `okf_<版>_<OS>_<アーキテクチャ>.tar.gz` で、Windows だけ `.zip` です。ダウンロードしたファイルが壊れていないかは、同じページの `checksums.txt` で確かめます。

```sh
shasum -a 256 -c checksums.txt --ignore-missing
```

`okf version` は入れた版を出します(例: `okf v0.1.2`)。リリースのバイナリでも `go install` でも、同じ版を入れたなら表示は同じです。

### シェルの補完

`okf completion <shell>` は補完のスクリプトを標準出力に出します。シェルは `bash`、`zsh`、`fish`、`powershell` です。

```sh
# bash(~/.bashrc に書く)
eval "$(okf completion bash)"

# zsh(compinit の後に。~/.zshrc に書く)
source <(okf completion zsh)

# fish
okf completion fish > ~/.config/fish/completions/okf.fish

# PowerShell
okf completion powershell | Out-String | Invoke-Expression
```

## AI エージェントから使う

Claude Code のプラグインとして入れると、「文書を保存して」「あのメモを探して」「資料を読んで」「直して」といった依頼から、エージェントが `okf` で文書を扱えます。

```
/plugin marketplace add sori883/okf-cli
/plugin install okf@okf-cli
```

プラグインには `setup` と `knowledge` の 2 つのスキルが含まれます。入れた後に `/okf:setup` を 1 回打つと、`okf` コマンドが入ります(Go が必要です)。`setup` は利用者が打ったときだけ動き、ふだんは `knowledge` が文書の依頼で自動で動きます。プラグインの動作は Claude Code 2.1.318 で確かめています。

## 使ってみる

空のディレクトリからバンドルを作り、概念を 1 つ足して、適合を確かめます。下の出力は、コマンドを実際に流した結果です。

```console
$ okf init acme
index.md
$ cd acme
$ okf new metrics/revenue --type Metric --by human:alice --now 2026-09-01T00:00:00Z
metrics/revenue.md
$ okf set metrics/revenue title Revenue
metrics/revenue.md
$ okf set metrics/revenue description 'Recognized revenue for a fiscal year.'
metrics/revenue.md
$ okf index
index.md
metrics/index.md
$ okf check
conformant: 0 violations, 0 warnings
$ okf list
ID               TYPE    STATUS  TIER        FRESHNESS  ATTESTABLE
metrics/revenue  Metric  stable  unverified  fresh      no
$ okf index --check
$
```

書くコマンド(`init`、`new`、`set`、`revise`、`verify`、`deprecate`、`log`、`index`)は、変わったファイルのパスを 1 行に 1 つ出します。何も変わらなければ、テキストでは何も出さず、JSON では `{"changed": []}` を出します。この時点の `metrics/revenue.md` は次のとおりです。

```
---
type: "Metric"
generated: { by: "human:alice", at: "2026-09-01T00:00:00Z" }
title: "Revenue"
description: "Recognized revenue for a fiscal year."
---
```

`okf index` が書いた `metrics/index.md` は次のとおりです。

```
# Metric

* [Revenue](revenue.md) - Recognized revenue for a fiscal year.
```

## コマンド

| コマンド | 引数とフラグ | すること | 終了コード |
| :-- | :-- | :-- | :-- |
| `okf check [dir]` | `--strict` | バンドルの適合(仕様の §11.1)を判定し、違反と警告を出す | 0: 違反なし。1: 違反がある、または `--strict` で警告がある。2 |
| `okf list` | `--type T`、`--tag T`、`--status S`、`--tier T`、`--filter KEY=VALUE`、`--stale`、`--fresh`、`--current`、`--include-deprecated` | 概念を 1 行に 1 つ出す。`deprecated` の概念は既定で除く | 0、2 |
| `okf search <word>...` | `--limit N`、`okf list` の絞り込みのフラグ | ID、題名、説明、タグ、本文を検索し、関係の深い順に出す。`deprecated` の概念は既定で除く | 0、2 |
| `okf review` | `--within Nd`、`--type T`、`--tag T`、`--filter KEY=VALUE` | 見直しが要る概念(期限切れ、検証の後に変わった、検証されていないなど)を理由と一緒に出す | 0、2 |
| `okf show <id>` | `--computation` | 概念を 1 つ詳しく出す。`--computation` は Attested Computation の契約と computation を出す | 0、2 |
| `okf graph` | | バンドルグラフ(仕様の §6.4)の辺を出す | 0、2 |
| `okf init [dir]` | `--timezone ZONE` | ディレクトリをバンドルルートにする。`okf_version: "0.3"` を持つ `index.md` を作る。`index.md` が既にあり、`okf_version` がなければ足す。`--timezone` は、`log.md` の日付に使う IANA のタイムゾーンを `index.md` に記録する | 0、2 |
| `okf new <id>` | `--type T`(必須)、`--by ACTOR` | 概念のファイル `<id>.md` を作る。`--by` があれば `generated` を書く | 0、2 |
| `okf set <id> <key> <value>` | | 概念の frontmatter のトップレベルのキーに文字列を設定する。ほかの行は 1 バイトも変えない | 0、2 |
| `okf revise <id>` | `--by ACTOR`(必須) | 意味の変わる変更を記録する。`generated` を書き直す | 0、2 |
| `okf verify <id>` | `--by ACTOR`(必須) | 確認したことを記録する。`verified` を書く。前の記録は置き換える | 0、2 |
| `okf deprecate <id>` | `--superseded-by ID` | 概念を廃止する。`status` を `deprecated` にし、`--superseded-by` があれば置き換え先を書く | 0、2 |
| `okf log <message>` | `--kind WORD`、`--dir DIR` | `log.md` の今日の節に 1 行足す | 0、2 |
| `okf index` | `--check` | `index.md` を作り直す。`--check` は何も書かず、変わるファイルを出す | 0。1: `--check` で変わるファイルがある。2 |
| `okf version` | | 版を出す | 0、2 |
| `okf completion <shell>` | `bash`、`zsh`、`fish`、`powershell` | 補完のスクリプトを出す | 0、2 |

`list` の絞り込みのフラグは繰り返せます。`search` と `review` でも意味は同じです。同じフラグを繰り返すと OR、違うフラグどうしは AND です。`--tier` の値は `unverified`、`machine-confirmed`、`human-reviewed` のどれかです。`--status` は書かれた値と完全一致で比べ、`status` のない概念は `stable` です。`--filter owner=alice` は、frontmatter のトップレベルのキーを、書かれた値と完全一致で比べます。値がリストなら、どれか 1 つが一致すれば合います。`--stale` は `--now` の時点で fresh でない概念、`--fresh` は fresh な概念に絞ります。`deprecated` の概念は既定で除きます。出すには `--include-deprecated` を付けるか、`--status deprecated` で選びます。`--current` は現在の知識(仕様の §5.4)に絞ります。`deprecated` と、決まった値でない `status` の概念を除き、`superseded_by` をたどった置き換え先を行に加えます。絞り込みは置き換え先をたどる前に効くので、条件に合わない置き換え先も出ることがあります。`REPLACES` の列には、その行の概念が置き換えた、`deprecated` の概念の ID を出します。

`okf search` は BM25 で順位を付け、語を 1 つでも含む概念を上位 10 件まで出します。件数は `--limit` で変えられます。日本語は 2 文字ずつに区切って照合するので、`売上計上` は `売上` や `計上` を含む概念にも当たります。続けて `売上計上` と書いた概念が上に来ます。全角と半角、英字の大文字と小文字は区別しません。除いた `deprecated` の概念と、frontmatter がなくて検索できなかったファイルの数は、標準エラーに出します。

```console
$ okf search 売上計上
1  policies/revenue-recognition  売上計上の基準
   stable, fresh, human-reviewed
   検収日に売上計上する。
2  notes/keiri  経理の会議
   stable, fresh, unverified
   来月から計上日を変える。
2 of 2 matches
```

`okf review` は、`stale_after` を過ぎた、`stale_after` を読めない、検証の後に変わった、有効な検証がない、のどれかに当たる概念を、急ぐ順に出します。`--within 30d` を付けると、30 日以内に期限が来る概念も出します。`deprecated` の概念は出しません。見直すものがあっても終了コードは 0 です。

`okf new` は、同じ ID のファイルが既にあるとき、ID が予約ファイル名(`index`、`log`)のとき、ID が規則に合わないときに断ります。`okf set` は、ほかの部分を変えずに値だけを置き換えられないキーと、規則に合わない値を断ります。どちらも断ったときはファイルを変えず、終了コード 2 です。

### すべてのコマンドに共通のフラグ

| フラグ | 値 | 既定 |
| :-- | :-- | :-- |
| `--root DIR` | バンドルルート | 今のディレクトリから上へたどり、frontmatter のある `index.md` を持つ最も近いディレクトリ。なければ今のディレクトリ |
| `--format F` | `text`、`json`。`graph` だけは `dot`、`mermaid` も受ける。`completion` は `text` でも `json` でもスクリプトを出す | `text` |
| `--now T` | RFC 3339 の日時(`2026-09-01T00:00:00Z`)か日付(`2026-09-01`) | システムの時計 |

`check [dir]` と `init [dir]` の `dir` はルートそのもので、上へたどりません。`init` は `dir` も `--root` もなければ今のディレクトリをルートにし、このときも上へたどりません。`dir` と `--root` を両方渡すと終了コード 2 です。

### 終了コード

| コード | 場面 |
| :-- | :-- |
| 0 | 成功 |
| 1 | `check` の違反、`check --strict` の警告、`index --check` の差分 |
| 2 | 引数とフラグの誤り、存在しない ID、コマンドが受けない `--format`、ルートや I/O の失敗、書き込みの拒否 |

終了コードが 2 のとき、標準出力には何も出さず、標準エラーに `okf: <理由>` を出します。

```console
$ okf show nope
okf: nope: no such concept
$ okf list --format dot
okf: list does not support --format dot
```

## 出力の形式

`--format text` は人が読むための形式です。パスはバンドルルートからの相対パスで、区切りは `/` です。時刻は UTC の RFC 3339 です。

`--format json` は 1 回の実行で 1 つの JSON のオブジェクトを出します。フィールドの順と名前は決まっていて、スクリプトやエージェントから読めます。標準エラーの文は JSON にしません。

```console
$ okf list --format json
{
  "concepts": [
    {
      "id": "metrics/revenue",
      "path": "metrics/revenue.md",
      "type": "Metric",
      "title": "Revenue",
      "description": "Recognized revenue for a fiscal year.",
      "tags": [],
      "status": "stable",
      "status_known": true,
      "superseded_by": "",
      "tier": "unverified",
      "freshness": "fresh",
      "stale_after": null,
      "attestable": false,
      "replaces": []
    }
  ]
}
```

`okf graph` は `--format dot`(Graphviz)と `--format mermaid` で、図を描くためのコードを出します。各コマンドの出力の形は [設計の 3 章](.docs/design.md) にあります。

## `--now`

`--now` は、鮮度の判定、`okf new --by` と `okf revise` の `generated.at`、`okf verify` の `verified.at`、`okf log` の日付に使う現在時刻です。省くとシステムの時計を使います。同じバンドルと同じ `--now` なら、出力はいつ流しても同じです。

```console
$ okf set metrics/revenue stale_after 2026-12-31
metrics/revenue.md
$ okf list --stale --now 2026-09-01
ID  TYPE  STATUS  TIER  FRESHNESS  ATTESTABLE
$ okf list --stale --now 2027-01-01
ID               TYPE    STATUS  TIER        FRESHNESS  ATTESTABLE
metrics/revenue  Metric  stable  unverified  stale      no
```

`--now` の値は、そのコマンドが使わなくても検査します。`okf version --now soon` も終了コード 2 です。

## テスト

`go test ./...` ですべてのテストが流れます。テストは 2 種類です。

- 適合スイート(`okfconformance/`)は、仕様の要件を固定の入力と期待値で確かめます。層は A(バンドルの適合)、B(コンシューマの規則)、B2(現在の知識)、C(警告)、D(書き込み)の 5 つです。`internal/okf/conformance_test.go` のアダプタを通して流します。
- アプリのテストは、スイートが見ないこと(CLI の振る舞い、出力の形、失敗のしかた、[決定の一覧](.docs/decisions.md) で決めた挙動、書き込みの安全性と冪等性)を確かめます。コマンドのテストの多くは、Go のコードではなくデータで書きます。`internal/cli/testdata/cases/<command>/<case>/` に、引数、期待する標準出力と終了コード、実行後のファイルの構成を置きます。`cmd/okf/e2e_test.go` はビルドしたバイナリで `init` から `check` までを流します(`-short` ではスキップ)。

スイートの層ごとの結果は次で見られます。

```sh
go test ./internal/okf -run TestOKFConformance -v
```

テストは実装より先に書き、ステップごとに `tests-N` のタグを打ちます。いったん入ったテストは変えません。`*_test.go` と `testdata/` は足すことだけができ、変更、削除、改名はできません。`okfconformance/`、`.docs/okf-v0.3/`、`internal/refimpl/` は一切変えません。`scripts/check-frozen.sh <base-ref>` がこの規則を確かめます。変更を認めたテストは、このスクリプトの `EXCEPTIONS` に、変えた後の中身のハッシュと一緒に書いてあります。作業ツリーの未コミットの変更も見ます。CI は、プルリクエストごとに、マージ先のブランチを `<base-ref>` にしてこれを流します。

```sh
scripts/check-frozen.sh origin/main
```

CI は、ほかに `go vet`、`go test -race`、golangci-lint、govulncheck、`goreleaser check` を流します。

## 既知の制限

- frontmatter を読む `yaml.v3` は、一部の入力を YAML 1.1 の規則で読みます。`%YAML 1.2` の指示を断り、キーに付いた `!` のタグを無視し、Unicode の改行文字 NEL、LS、PS を改行として扱います。そうした frontmatter は違反と判定されることがあります。
- Markdown の入れ子が極端に深いファイル(数十 MB)は、goldmark の中でスタックを使い切ることがあります。ファイルの大きさと深さに上限はありません。
- URI 参照として正しいかは、文字の規則([決定 D35](.docs/decisions.md))で判定します。RFC 3986 の規則をすべて調べるわけではありません。
- `okf search` は、言い換え(`売上` と `収益`)、漢字とかなの違い(`見積` と `みつもり`)、英語の語形の変化(`report` と `reports`)をそろえません。
- executor と attester の実行と、v0.2 以前の形式を読むことには対応していません。

## 文書

- [`.docs/design.md`](.docs/design.md): 設計。データの形、エラーのモデル、CLI の仕様、テストの計画。
- [`.docs/decisions.md`](.docs/decisions.md): 仕様が決めていない場面での挙動の決定(D01 から)。
- [`.docs/okf-cli-plan.html`](.docs/okf-cli-plan.html): 何を作り、何を作らないかの計画。
- [`.docs/okf-v0.3/SPEC.md`](.docs/okf-v0.3/SPEC.md): OKF v0.3 の仕様。
- [`okfconformance/README.md`](okfconformance/README.md): 適合スイートの使い方と、層ごとの対象。

## ライセンス

[MIT](LICENSE) です。ただし、次のものは別のライセンスに従います。`.docs/okf-v0.3/` と、その仕様書の付録 A を写した `okfconformance/testdata/bundles/appendix-a/` の 4 つのファイルは [Apache License 2.0](.docs/okf-v0.3/LICENSE.md) です。`.claude/skills/` の Go のスキルは [samber/cc-skills-golang の MIT](.claude/skills/LICENSE.cc-skills-golang) です。`internal/okf/zoneinfo.zip` は Go に付属する IANA のタイムゾーンのデータの写しで、元のデータはパブリックドメインです。
