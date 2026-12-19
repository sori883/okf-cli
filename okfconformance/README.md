# okfconformance: OKF v0.3 適合テストスイート

Open Knowledge Format (OKF) v0.3 の仕様(`.docs/okf-v0.3/SPEC.md`)を、固定の入力と期待値で決定論的に検査する Go のテストスイートです。将来の CLI(とその中核ライブラリ)が OKF v0.3 を満たしていることを担保するために使います。CLI 自体の動作テストは別に書きます。

スイートが検査するのは、仕様に明文で書かれていて、機械的に判定できる要件だけです。仕様が緩い箇所や、検証しようがない要件はテストせず、下の対応表に理由を書いています。

## 使い方

実装側で、持っている層のインターフェースを満たすアダプタを書き、テストから `Run` を呼びます。

```go
package mycli_test

import (
	"testing"

	"github.com/sori883/okf-cli/okfconformance"
)

func TestOKFConformance(t *testing.T) {
	okfconformance.Run(t, newAdapter())
}
```

`Run(t, impl, opts...)` の `impl` は、下の 5 つのインターフェースのうち 1 つ以上を満たす値です。満たしていない層は `t.Skip` します。どれも満たしていなければテストを失敗させます。層を 1 つだけ流す `RunBundle`、`RunConsumer`、`RunCurrentKnowledge`、`RunWarnings`、`RunProducer` もあります。

オプションは `SkipShould()` だけです。SHOULD のケースをすべてスキップします。層 B と層 D の SHOULD のケースと、すべて SHOULD である層 C が対象です。MUST だけの合否を得たいときに使います。

サブテストの名前は `<層>/<仕様の節>/<説明>` です。どの要件が落ちたかが名前でわかります。

```
go test -run 'TestOKFConformance/B-consumer-rules/§5.3' ./...
```

### アダプタの書き方の約束

- バンドルは OS 上のディレクトリのパス(`root`)で渡します。スイートはフィクスチャを `t.TempDir()` の下の `bundle/` に書き出してから渡します。バンドルの外のファイル(親ディレクトリ)やシンボリックリンクを置くケースがあるので、実装はバンドルルートより上を読んではいけません。
- パスはすべて「バンドルルートからの相対パス、区切りは `/`、先頭の `/` なし、percent-encoding を解いた形」です。例: `metrics/income-statement.md`。
- 概念 ID は、そのパスから `.md` を除いたものです(§2)。例: `metrics/income-statement`。
- 現在時刻は `Consumer.Read(root, now)` の `now` で渡します。実装は `time.Now()` を使ってはいけません。
- `error` は I/O の失敗のように、判定そのものができない場合だけに使います。スイートが `Read` に渡すバンドルは、1 件を除いて「拒否してはならない」ものなので、`Read` がエラーを返すとケースは失敗します。例外は `§3.1/nonconformant-reserved-files-with-type-are-not-concepts-if-read` で、§8・§9 に反する予約ファイルを含む不適合なバンドルを渡します。このケースだけは、`Read` がエラーを返しても合格にし、読めた場合だけ期待を確かめます。
- 結果の型(`Snapshot`、`Concept` など)は、スイートが問う部分だけを持ちます。実装の内部設計は縛りません。各フィールドの意味は `api.go` のコメントにあります。

## 層

| 層 | インターフェース | 対象 | ケース数 |
| :-- | :-- | :-- | --: |
| A | `BundleChecker` | バンドル適合(§11.1)。frontmatter が YAML のマッピングか、`index.md` / `log.md` が §8・§9 に合うか。警告の対象や §11.2 の値があっても適合のままか | 35 |
| B | `Consumer` | コンシューマ規則(§11.2 と各節)と付録 A のゴールデンテスト | 166 |
| B2 | `CurrentKnowledgeFilter`(任意) | 現在の知識への絞り込み(§5.4) | 3 |
| C | `WarningReporter` | 警告(SHOULD)。適合の合否とは別枠 | 7 |
| D | `Producer` | 書き込み系(プロデューサ)の要件のうち、決定論的に検査できるもの | 14 |

層 D の「書き込んだ後のバンドルが適合する」は、実装が `BundleChecker` も満たすときだけ検査します。

層 A の不適合のケースは、`Conformant` が false であることを主に問います。`Violations` は空でなく、そのファイルがすべて「不適合の原因になりうるファイル」に含まれることだけを確かめます。違反をすべて列挙することは求めません(最初の違反で止まる検証器も正しい)。

層 B のすべてのケースで、期待とは別に「バンドルグラフの辺の両端がすべて概念である」(§6.4)ことも確かめます。

`Concept.Attestable` は「静的な契約がそろっている」ことです(`type: Attested Computation`、`runtime`、`attester`、computation が見つかる)。実行時に attestation が成功するかではありません。付録 A の表の「Attestable: yes」もこの意味で読んでいます。

層 D の `Producer` は、将来のアプリ側のテストが差し込めるように用意した最小の操作です(既存ファイルの frontmatter のキーを 1 つ設定する、概念を作る、`index.md` を作り直す)。

## フィクスチャ

`testdata/bundles/` にバンドルを置き、`go:embed` で埋め込んでいます。別のパッケージから `Run` を呼んでも読めます。`.` で始まるファイル、シンボリックリンク、バンドルの外のファイルは埋め込みで扱いにくいので、ケースの中で組み立てます(`fixture` 型の `files`、`symlinks`、`outside`)。シンボリックリンクを作れない環境では、そのケースだけ `t.Skip` します。

| ディレクトリ | 内容 |
| :-- | :-- |
| `appendix-a/` | 付録 A のバンドル。4 つのファイルは仕様書の写し(自己検査で仕様書と一致を確かめる)。仕様が中身を示していない `references/` の下のファイルは、スイートが最小の内容で用意した(実行手順の `.md` は frontmatter なし、attester は資産) |
| `minimal/` | `type` だけの概念 1 つ |
| `discovery/` | 概念の判定(§3.1、§3.2、§4 の区切り) |
| `reserved-with-type/` | `type` を持つ予約ファイル |
| `links/` | リンクとパスフィールドとバンドルグラフ(§6) |
| `trust/` | 信頼ティアとタイムスタンプ(§5、§5.2、§5.3、§7) |
| `lifecycle/` | `status`、`superseded_by`、`stale_after`(§5.4、§5.5) |
| `attestation/` | attested computation(§10) |
| `values/` | §11.2 の欠落・空・単一値と YAML 1.2 core schema |
| `unknown-keys/` | あらゆる階層の未知のキー(§4.1) |
| `future-version/` | 未知の `okf_version`(§12) |
| `path-resolution/` | v0.3 のバンドルでの相対パスの解決(ルートへのフォールバックをしない、ファイルのディレクトリを優先する) |
| `path-fields/` | 6 つのパスフィールドを相対パスとルートからのパスの両方で書いた概念と、percent-encoding したパスフィールド |
| `provenance/` | `sources` の `usage_count`(core schema の整数)、`last_modified`、`usage_window`(§5.1) |
| `warnings/` | 層 C と、層 A の「警告があっても適合のまま」 |
| `conformance/ok-*`、`conformance/ng-*` | 層 A の適合・不適合のバンドル(`log.md` の日付の形と並び順を含む) |

§11.2 規則 1 の欠落値のフィクスチャ(`absent.go` の `absentValuesFixture`)は、フィールドと値(null、空文字列、空リスト)の組み合わせをコードで組み立てます。

`.gitattributes` でフィクスチャの改行を LF に固定しています(`core.autocrlf` で CRLF に変わると結果が環境で変わるため)。

パスフィールドを使うフィクスチャは、バンドルルートの `index.md` で `okf_version: "0.3"` を宣言しています。§6.2 と §12.1 の v0.2 互換のフォールバック(MAY)を実装が使うかどうかで、結果が変わらないようにするためです。

## 自己検査

`selfcheck_test.go` は、実装がなくても走るスイート自身の検査です。

- すべてのケース名が `§<節>/<説明>`(または `AppendixA/<説明>`)の形で、層の中で重複がない。
- ケース名の節番号が仕様書の見出しにある。
- ケースが使うフィクスチャが埋め込まれていて、一時ディレクトリに正しく書き出せる。どのケースも使わないフィクスチャがない。
- 期待値が参照するファイル(概念 ID、違反ファイル、警告のファイル)がフィクスチャにある。同じケースの中に食い違う期待がない。
- 付録 A のフィクスチャが仕様書の付録 A の写しと一致する。表のケースの `now` が表の条件(2026-06-15 以降、2026-12-31 より前)を満たす。
- すべてのケース名がこの README の対応表にある。
- 層 D の検査に使う補助(frontmatter の分割(LF と CRLF)、YAML のマッピングの判定(2 つ目のドキュメントを含む)、重複キーの検出、表記を無視した値の比較、未知のキーの探索)の単体テスト。

仕様書(`../.docs/okf-v0.3/SPEC.md`)を読めない環境では、仕様書を使う検査だけをスキップします。

## YAML ライブラリ

スイートは YAML パーサを自作せず、`go.yaml.in/yaml/v3`(v3.0.6)を使います。使うのは層 D の検査(プロデューサが書いた frontmatter を読む)と自己検査だけです。層 A〜C の期待値は Go の値で持っているので、YAML の解釈は実装側の仕事です。

候補を小さなコードで実際に動かして比べました(2026-12-20、Go 1.27.3)。

| 入力 | `go.yaml.in/yaml/v3` v3.0.6 | `gopkg.in/yaml.v3` v3.0.1 | `github.com/goccy/go-yaml` v1.19.2 | YAML 1.2 core schema |
| :-- | :-- | :-- | :-- | :-- |
| `[on, off, yes, no, y, n]` | 文字列 | 文字列 | 文字列 | 文字列 |
| `[true, True, TRUE]` | bool | bool | bool | bool |
| `014` | 12(8 進数) | 12 | 12 | 14(10 進数) |
| `0o14`、`0x1F` | 12、31 | 12、31 | 12、31 | 12、31 |
| `1e3` | 1000(float) | 1000 | 文字列 `"1e3"` | float |
| `2026-06-30`(引用符なし) | `time.Time`(ノードの tag は `!!timestamp`) | `time.Time` | 文字列 | 文字列(core schema にタイムスタンプはない) |
| `2026-06-30T14:00:00`(オフセットなし) | 文字列 | 文字列 | 文字列 | 文字列 |
| `a: 1` と `a: 2`(重複キー) | `any` に読むと誤り。`yaml.Node` に読むと誤りにならない | 同左 | 誤り | 不正 |
| `!custom foo` | 読める(タグは `!custom`) | 同左 | 読める | タグ付きの値 |

選んだ理由:

- `gopkg.in/yaml.v3` はアーカイブされていて更新がありません。`go.yaml.in/yaml/v3` は YAML の組織が引き継いだ後継で、API が同じです。
- `yaml.Node` で元の文字列(`Value`)、引用符の有無(`Style`、解決後の `Tag`)、行番号が取れます。層 D の「引用符で囲んだか」「重複キーがないか」の検査に必要です。
- `goccy/go-yaml` は `1e3` を文字列にするなど、core schema との差が別の方向にありました。

1.2 core schema との既知の差と、スイートでの扱い:

- `014` のような先頭が 0 の整数を 8 進数として読む(YAML 1.1 の挙動)。core schema では 10 進数の 14 です。スイートは `Source.UsageCount` で、この差を観測できる形で問います(`§4/yaml-1.2-core-schema-integers`)。ライブラリの型変換に頼る実装は落ちるので、実装はノードの元の文字列を core schema の規則で読む必要があります。
- 引用符のない日付と date-time に `!!timestamp` の tag を付け、`any` に読むと `time.Time` になる。§5 はタイムスタンプを引用符付きでも YAML ネイティブでも受け入れることを求め、オフセットのない date-time は不正としています。ライブラリの型変換に頼ると、引用符のない `2026-06-30T14:00:00` を誤って受け入れたり、受け入れなかったりがライブラリで変わります。実装はノードの元の文字列を §5 の 2 つの形式で読むべきです。スイートはこの点を層 B で検査します(`§5.5/yaml-native-date-time-without-offset-is-not-fresh` など)。
- `yaml.Node` に読むときは重複キーを誤りにしない。スイートは `duplicateKeys` で自分で調べます。

## 判断が要った箇所

仕様があいまいな箇所は、明確に言えることだけを検査し、解釈を勝手に厳しくしていません。

- **`log.md` の日付見出し(§9)**: どの見出しが「日付見出し」かを仕様は定義していません。スイートは「日付だとはっきりわかるが YYYY-MM-DD ではない見出し」(`## 2026/05/22`、`## 15-05-2026`、ゼロ埋めのない `## 2026-5-15`)を不適合とします。また、はっきり YYYY-MM-DD の見出しが新しい順に並んでいない(古い日付の後に新しい日付がある)場合も不適合とします(「with the newest date first」)。`## Notes` のような日付でない見出しは問いません。存在しない日付(`2026-02-30`、`2026-13-45`)は、形は YYYY-MM-DD なので不適合とまでは言えず、問いません。同じ日付の見出しが 2 つある場合も、「日付でまとめる」に反するとも、新しい順に反しないとも読めるので問いません。
- **`index.md` の本文(§8)**: 形式は例示が中心なので問いません。問うのは、サブディレクトリの `index.md` に frontmatter がないこと、バンドルルートの `index.md` の frontmatter が YAML のマッピングであることだけです。
- **鮮度の解釈できない値(§5.5)**: 「fresh にしない」だけを問います。`Concept.Fresh` は bool で、stale か malformed かは区別しません。malformed と示すことは層 C で問います。
- **attest できるかの肯定側(§10.2)**: 仕様が明記するのは「`runtime` か `attester` がなければ attested と表示しない」と「computation がなければ attest できない」だけです。肯定のケースは、`type: Attested Computation`、`runtime`、`executor`、`attester`、computation がすべてそろった概念(付録 A と同じ形)に限りました。`executor` がない場合などは問いません。`type` が Attested Computation でない概念が attest できないことは、付録 A の表(`no (not a computation)`)に基づいて問います。
- **リンクの解決(§6)**: `Resolve` は構文だけで決まる部分(3 規則、`..` の正規化、バンドル外の判定、percent-encoding、フラグメント)を問います。バンドルの外かどうかは、バンドルルートより上へ出る `..` で判定します。`//host/path`、`/../x`、`#frag` だけの値、`%2E%2E` は扱いがあいまいなので問いません。
- **コードの中のリンク記法**: §4.2 で本文は CommonMark なので、コードスパンとフェンスドコードブロックの中の `[x](y.md)` はリンクではないとして問います。
- **予約ファイルにある frontmatter(§3.1)**: 適合するバンドルの例として、`type` を持つバンドルルートの `index.md`(§8.1 で frontmatter が許される)が概念にならないことを必須のケースで問います(`§3.1/conformant-root-index-with-type-is-not-a-concept`)。`type` を持つ `log.md` やサブディレクトリの `index.md` は §8・§9 に反する不適合なバンドルなので、コンシューマが読むことを拒否してもよいとし、読めた場合だけ概念にしていないことを問います(`§3.1/nonconformant-reserved-files-with-type-are-not-concepts-if-read`)。
- **付録 A の `references/` のファイル**: 仕様は中身を示していないので、スイートが用意しました。実行手順の `.md` は frontmatter のない文書なので概念ではなく、`executor.resource` は辺になりません。付録 A のグラフの期待(`AppendixA/bundle-graph`)はこの前提によります。
- **辺の集合(§6.4)**: 同じ辺が複数回出ても集合として比べます。自分自身への辺はフィクスチャに入れていません。
- **書き込みの検査(層 D)**: 「未知のキーを保つ」(§4.1)は、仕様が定義していないキー(あらゆる階層)とその値が残っていることだけで判定します。知っているキーの値は、実装が正規化してもかまいません(1 要素のリストを単独のマッピングにする書き換えも受け入れます)。値は表記(引用符の種類、フロー形式とブロック形式、マッピングのキーの順)を無視して比べます。「変えていない値を再シリアライズしない」(SHOULD)は、変えたキー以外の行がそのまま残っていることで判定します(順序は問いません)。frontmatter の区切りの行は LF と CRLF のどちらも受け入れます。
- **予約ファイル名で概念を作らせる(層 D、§3.1)**: `CreateConcept` で `index`、`log` を作らせたとき、断ってもよく、断らずに予約ファイル(frontmatter のない索引など)を作ってもかまいません。問うのは「予約ファイルに、渡した `type` の概念が書かれていない」ことだけです。別のケースで、既存の予約ファイル(バンドルルートの `index.md` の frontmatter、ほかの予約ファイルに frontmatter がないこと)を壊さないことを問います。
- **読んだ後に捨てる実装(§4.1、§11.2)**: 「未知のキーを拒否しない」「未知の `type` を受け入れる」は、実装が読んだ後にその情報を捨てても、スイートからは区別できません。`Consumer` の結果の型は、スイートが問う部分しか持たないためです。
- **`tags` と `sources` の順序**: 仕様は順序に意味を与えていないので、集合として比べます。`parameters` は付録 A のように順に並べた定義なので、順序も比べます。
- **欠落した `stale_after`(§5.5、§11.2)**: 「欠落なら fresh」は仕様に明文がなく、「鮮度は `stale_after` だけで計算する」(SHOULD)から導いたものなので SHOULD のケースにしました。空や null が欠落と同じ結果になること、解釈できない値を fresh にしないことは MUST のまま問います。
- **現在の知識への絞り込み(§5.4、層 B2)**: 未知の `status` の概念を除くこと(MUST)、`deprecated` を除くこと、`stable` と欠落を含めることを問います。`draft` を含めるかは仕様が定めていないので問いません。`superseded_by` をたどって置き換え先を加えること(SHOULD)は、置き換え先が元々の結果に含まれるかどうかと区別できないので問いません。
- **大文字の拡張子(`.MD`)と `Index.md`**: §3.2 の「`.md` で終わる」と §3.1 の予約ファイル名の、大文字小文字の扱いは明記されていません。§6 の「パスは大文字小文字を区別する」から推測はできますが、2 つの文からの推論になるので問いません。
- **`index.md` の本文のセクション(§8)**: 本文の形式は例示が中心なので問いません。
- **脚注と `sources[].id` の対応(§5.1)**: 「脚注のラベルが結合キー」は、コンシューマが何を結果として返すかが規定されていないので問いません。

## 要件の対応表

「強さ」は仕様の要件の強さです。「(導出)」は、MUST の要件の帰結としてスイートが問うものです。

### §3 バンドルの構造

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §3 | 配布の形(git、tarball、サブディレクトリ) | MAY | テストしない(配布方法はスイートの範囲外) |
| §3.1 | コンシューマは `index.md`、`log.md` を、どんな frontmatter があっても概念として扱わない | MUST | `§3.1/reserved-files-are-not-concepts`、`§3.1/conformant-root-index-with-type-is-not-a-concept`、`§3.1/nonconformant-reserved-files-with-type-are-not-concepts-if-read`(`Read` のエラーも許す)、`§3.1/links-in-log-md-and-links-to-log-md-are-not-edges` |
| §3.1 | プロデューサは予約ファイル名を概念に使わない | MUST | `§3.1/reserved-filenames-are-not-used-for-concepts`、`§3.1/creating-a-concept-does-not-break-existing-reserved-files`(対照として `§3.1/a-regular-concept-is-created`) |
| §3.2 規則 1 | `.md`、予約でない、空でない `type` を持つ frontmatter がある ⇒ 概念。概念 ID は `.md` を除いたパス | MUST(導出) | `§3.2/concept-ids-are-bundle-paths-without-md` |
| §3.2 規則 2 | frontmatter がない、`type` がない `.md` は概念ではない。適合に影響しない | MUST(導出) | `§3.2/md-without-frontmatter-is-not-a-concept`、`§3.2/md-without-type-is-not-a-concept`、`§11.1/non-concept-md-files-do-not-affect-conformance` |
| §3.2 規則 2 | 検証器はそれを警告する | SHOULD | `§3.2/md-without-frontmatter-is-warned`、`§3.2/md-without-type-is-warned`、`§3.2/concepts-are-not-warned-as-non-concepts` |
| §3.2 規則 3 | `.md` で終わらないファイルは資産で、概念ではない | MUST(導出) | `§3.2/non-md-files-are-assets` |
| §3.2 規則 4 | `.` で始まるファイルとディレクトリはバンドルの一部ではない | MUST(導出) | `§3.2/dot-files-and-dot-directories-are-not-part-of-the-bundle`、`§3.2/dot-files-are-not-part-of-the-bundle`、`§3.2/computation-in-dot-paths-is-not-read` |
| §3.2 規則 5 | バンドルルートの下のファイルだけを読む。外へ出るシンボリックリンクをたどらない | MUST(導出) | `§3.2/symlinks-out-of-the-root-are-not-followed`(層 A と層 B に同名あり)、`§3.2/files-above-the-root-are-not-read`(層 A と層 B に同名あり)、`§3.2/computation-symlink-out-of-the-root-is-not-read`、`§3.2/computation-through-a-symlinked-directory-out-of-the-root-is-not-read` |
| §3.2 規則 5 | バンドルの中を指すシンボリックリンクの扱い | — | テストしない(仕様は外へ出るリンクについてだけ述べている) |
| §3.1、§3.2 | 拡張子が大文字の `.MD`、`Index.md` のような予約ファイル名の大文字小文字違い | — | テストしない(大文字小文字の扱いが明記されていない。§6 から推測はできるが 2 つの文からの推論になる) |

### §4 概念の文書

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §4 | 概念は UTF-8 の Markdown ファイル | 定義 | `§4/written-files-are-utf-8`(プロデューサが書いたファイル) |
| §4 | ファイルはちょうど `---` の行で始まる | MUST | `§4/file-must-start-with-an-exact-delimiter-line`、`§4/modified-file-has-valid-frontmatter-delimiters` |
| §4 | ブロックは次のちょうど `---` の行で終わる | MUST | `§4/block-ends-at-the-next-exact-delimiter-line` |
| §4 | frontmatter は YAML 1.2 core schema のマッピングとして解釈できる | MUST | `§4/frontmatter-with-yaml-syntax-error`、`§4/frontmatter-that-is-a-sequence`、`§4/frontmatter-that-is-a-scalar`、`§4/yaml-1.2-core-schema-on-off-yes-no-are-strings`、`§4/yaml-1.2-core-schema-integers`、`§4/modified-file-has-valid-frontmatter-delimiters`(プロデューサの出力が 1 つのドキュメントのマッピングであること) |
| §4 | プロデューサは重複キーを書かない | MUST | `§4/modifying-an-existing-key-does-not-write-a-duplicate-key`、`§3.1/a-regular-concept-is-created` |
| §4 | コンシューマは重複キーのある frontmatter を拒否してよい | MAY | テストしない(MAY。重複キーのあるバンドルの適合の合否も、拒否してよいことと矛盾しないよう問わない) |
| §4 | 数値や真偽値に見える値を引用符で囲む | SHOULD | `§4/quote-values-that-look-like-numbers-or-booleans`(引用符の付いたスカラーで、値が渡した文字列のまま) |
| §4 | 独自の YAML タグを使わない | SHOULD | テストしない(`Producer` の操作は文字列の値を設定するだけで、タグを書く余地がほとんどない) |
| §4 | 既存ファイルを変えるとき、変えていない値を再シリアライズしない | SHOULD | `§4/do-not-reserialize-unchanged-values` |
| §4 | 入力の CRLF の改行、BOM、閉じの `---` がない、空の frontmatter | — | テストしない(コンシューマ側の扱いが明記されていない。プロデューサの出力を読むスイートの補助は LF と CRLF の両方を受け入れる) |
| §4.1 | `type` が必須。コンシューマは未知の `type` を受け入れる | MUST | `§4.1/unknown-type-is-accepted`、`§11.2/empty-or-null-type-is-absent` |
| §4.1 | `type` だけの概念は完全に適合する | MUST(導出) | `§11.1/minimal-concept-with-only-type` |
| §4.1 | `tags` は短い文字列の YAML リスト | 定義 | `§4.1/tags-list` |
| §4.1 | `title` がなければファイル名から作ってよい | MAY | テストしない(MAY) |
| §4.1 | コンシューマはどの階層の未知のキーも拒否しない | MUST | `§4.1/unknown-keys-at-any-level-are-not-rejected`、`§4.1/extension-keys-inside-generated-and-verified-are-accepted`、`§11.1/unknown-type-keys-status-and-broken-links-stay-conformant`、`§11.2/unknown-keys-fixture-stays-conformant`(読んだ後に捨てる実装は区別できない) |
| §4.1 | 既存ファイルを変えるプロデューサは、知らないキーを保つ | MUST | `§4.1/modifying-an-existing-file-keeps-unknown-keys` |
| §4.1 | 自分のキーは `x-<producer>-<name>` と名付ける | SHOULD | テストしない(検証不能。どのキーがそのプロデューサ自身のものかを外から判定できない) |
| §4.2 | 本文は CommonMark(GFM の表と脚注) | 定義 | `§4.2/link-syntax-in-code-is-not-a-link`(リンクの判定に CommonMark を使うことの帰結) |
| §4.2 | ほかの拡張に頼らない。主張の出典は脚注で示し、本文に引用の一覧を書かない | SHOULD / 指針 | テストしない(検証不能。本文の書き方の指針) |

### §5 来歴、信頼、ライフサイクル

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §5 | タイムスタンプは RFC 3339 の date-time(オフセット付き)か full-date だけ。日付だけの値は UTC のその日の始まり | MUST(導出) | `§5/offsets-are-compared-as-instants`、`§5/date-only-generated-at-is-start-of-day-utc`、`§5/date-only-verified-at-is-start-of-day-utc`、`§5/fractional-seconds-are-compared`、`§5.3/human-event-with-invalid-at-does-not-give-human-reviewed`、`§5.5/date-time-without-offset-is-not-fresh`、`§5.5/unparseable-stale-after-is-not-fresh`、`§5.1/last-modified-is-a-timestamp` |
| §5 | 引用符付きの文字列と YAML ネイティブのタイムスタンプを受け入れる。ネイティブの日付は UTC のその日の始まり | MUST | `§5/yaml-native-timestamps-are-accepted`、`§5/yaml-native-date-is-start-of-day-utc`、`§5/yaml-native-verified-at-before-generated-at-is-not-current`、`§5.5/yaml-native-date/fresh-just-before`、`§5.5/yaml-native-date/stale-at-boundary`、`§5.5/yaml-native-date-time/fresh-just-before`、`§5.5/yaml-native-date-time/stale-at-boundary`、`§5.5/yaml-native-date-time-without-offset-is-not-fresh` |
| §5 | `generated.at`、`verified[].at` には date-time の形を使う | SHOULD | テストしない(`Producer` はこれらを書かない) |
| §5 | 空白で区切った date-time、小文字の `t` / `z` | — | テストしない(RFC 3339 自体が許容の余地を残している) |
| §5、§5.1 | `sources[].last_modified`、`usage_window` のタイムスタンプ | MUST(導出) | `§5.1/last-modified-is-a-timestamp`、`§5.1/entry-usage-window-applies-to-that-entry-only`、`AppendixA/parameters-and-sources` |
| §5.1 | `sources` のエントリは `resource` が必須 | MUST | `§11.2/sources-entry-without-resource-is-ignored`、`§11.2/sources-entry-without-resource-is-warned` |
| §5.1 | `resource` はスコープ記述子でもよい | 定義 | `§5.1/scope-descriptor-resource-is-accepted`、`§6.4/path-fields-that-resolve-to-concepts-are-edges` |
| §5.1 | 本文が出典を引くときは `id` を持つ。脚注のラベルが `sources[].id` | SHOULD / 指針 | テストしない(検証不能。脚注との対応をコンシューマが何として返すかが規定されていない) |
| §5.1 | `usage_window` はトップレベルに 1 回書き、各 `usage_count` に効く。エントリ自身の `usage_window` はそのエントリにだけ効く | 定義 | `§5.1/entry-usage-window-applies-to-that-entry-only`、`§4/yaml-1.2-core-schema-integers`、`AppendixA/parameters-and-sources` |
| §5.1 | 信頼性のシグナルの読み方。来歴を再帰的にたどってよい | SHOULD / MAY | テストしない(解釈と表示の指針で、決定論的な結果が規定されていない) |
| §5.2 | `generated.by` が必須 | MUST | テストしない(`generated` に §11.2 規則 3 を適用するか、適用したとき `generated` がないことになり事象が current になるのかがあいまい) |
| §5.2 | `generated.at` は意味のある変更のときだけ更新する | 指針 | テストしない(検証不能) |
| §5.2 | `verified` の事象は `by` と `at` が必須。どちらかがない事象は無視する | MUST | `§5.2/event-without-at-is-ignored`、`§5.2/event-without-by-is-ignored`、`§11.2/verified-event-without-at-is-warned` |
| §5.2 | ダッシュのない 1 つのマッピングは要素 1 つのリスト | MUST | `§5.2/bare-mapping-verified-is-a-list-of-one` |
| §5.3 | current の定義(`at` >= `generated.at`、または `generated` がない)。ティアは current の事象だけから計算する | MUST | `§5.3/events-are-current-when-generated-is-absent`、`§5.3/event-equal-to-generated-at-is-current`、`§5.3/event-before-generated-at-is-not-current` |
| §5.3 | 3 つのティア | MUST | `§5.3/no-events-gives-unverified`、`§5.3/current-human-event-gives-human-reviewed`、`§5.3/only-non-human-current-events-give-machine-confirmed`、`§5.3/any-current-human-event-gives-human-reviewed` |
| §5.3 | 古い事象を「最後の変更の前に確認済み」と示してよい | MAY | テストしない(MAY) |
| §5.3 | 信頼の frontmatter がない概念を拒否しない | MUST | `§11.2/missing-optional-families-are-not-rejected` |
| §5.4 | `status` がなければ `stable`。語彙外の値は `stable` ではない。生の値を示す | MUST / SHOULD | `§5.4/absent-status-is-stable`、`§11.2/empty-or-null-status-is-stable`、`§5.4/defined-status-values-are-kept`、`§5.4/unknown-status-is-kept-and-is-not-stable` |
| §5.4 | 現在の知識に絞るとき、語彙外の `status` の概念を除く | MUST | `§5.4/current-knowledge-excludes-unknown-status`(層 B2) |
| §5.4 | `deprecated` は現在ではない。`stable`(欠落を含む)は現在 | 定義 | `§5.4/current-knowledge-excludes-deprecated`、`§5.4/current-knowledge-includes-stable-and-absent-status`(層 B2) |
| §5.4 | `superseded_by` はパス | MUST(解決) | `§5.4/superseded-by-relative-path-points-to-the-replacement`、`§5.4/superseded-by-root-path-points-to-the-replacement`、`§6.2/resource-superseded-by-and-sources-resolve-relative-paths`、`§6.2/resource-superseded-by-and-sources-resolve-root-paths` |
| §5.4 | 現在の知識に絞るときは `superseded_by` をたどり、置き換え先を示す | SHOULD | テストしない(置き換え先が元々結果に含まれるかと区別できない) |
| §5.4 | `superseded_by` は `status: deprecated` のときだけ意味を持つ | — | テストしない(deprecated でない概念の `superseded_by` を辺に含めるかがあいまい) |
| §5.4 | `draft` を「現在の知識」に含めるか | — | テストしない(仕様が定めていない) |
| §5.5 | `stale_after` がなければ fresh | SHOULD(§11.2 から導出) | `§5.5/absent-stale-after-is-fresh` |
| §5.5 | `now >= stale_after` で stale | MUST(導出) | `§5.5/stale-after-is-fresh-well-before`、`§5.5/stale-after-is-stale-after-boundary`、`§5.5/date-time/fresh-just-before`、`§5.5/date-time/stale-at-boundary`、`§5.5/date-time-with-offset/fresh-just-before`、`§5.5/date-time-with-offset/stale-at-boundary`、`§5.5/date-only/fresh-just-before`、`§5.5/date-only/stale-at-boundary`、`§5.5/fractional-seconds/fresh-just-before`、`§5.5/fractional-seconds/stale-at-boundary` |
| §5.5 | 空や null の `stale_after` は欠落と同じ | MUST | `§5.5/empty-or-null-stale-after-is-absent`(欠落した概念と同じ `Fresh` になること) |
| §5.5 | 解釈できない `stale_after` を fresh にしない | MUST | `§5.5/unparseable-stale-after-is-not-fresh`、`§5.5/date-time-without-offset-is-not-fresh`、`§5.5/yaml-native-date-time-without-offset-is-not-fresh` |
| §5.5 | 解釈できない値を malformed と示す | SHOULD | `§5.5/malformed-stale-after-is-shown-as-malformed` |
| §5.5 | 日付がわからなければ `stale_after` を書かない | 指針 | テストしない(検証不能) |

### §6 リンクとパス

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §6 規則 1 | URI スキームを持つ値は絶対 URL | MUST(導出) | `§6/resolve/https-url`、`§6/resolve/uppercase-scheme-is-a-url`、`§6/resolve/mailto-is-a-url` |
| §6 規則 2、3 | `/` で始まる値はバンドルルートから、ほかはファイルのディレクトリから解決する。両方の形を解決する | MUST | `§6/resolve/bare-relative-path`、`§6/resolve/dot-relative-path`、`§6/resolve/parent-relative-path`、`§6/resolve/dot-segments-are-normalized`、`§6/resolve/root-relative-path`、`§6/resolve/root-relative-path-from-the-root`、`§6/resolve/relative-path-from-the-root`、`§6/relative-link-resolves-from-the-file-directory`、`§6/root-relative-link-resolves-from-the-bundle-root` |
| §6 | バンドルルートの外に解決される値は external。ローカルから読まない | MUST | `§6/resolve/above-the-root-is-external`、`§6/resolve/above-the-root-from-the-root-is-external`、`§6/computation-file-outside-the-root-is-not-read`、`§6.1/links-to-non-concepts-urls-broken-and-external-targets-are-not-edges` |
| §6 | 値は URI 参照。空白などは percent-encoding する | MUST | コンシューマ側: `§6/resolve/percent-encoded-space`、`§6/resolve/percent-encoded-utf8`、`§6/resolve/percent-encoded-hash-is-part-of-the-name`、`§6/percent-encoded-target-is-decoded`、`§6/percent-encoded-path-fields-are-decoded`。プロデューサ側: `§6/regenerated-index-percent-encodes-link-targets`(`RegenerateIndex` が空白や `#` を含む名前へのリンクを書く場合) |
| §6 | パスは大文字小文字を区別する | MUST(導出) | `§6/resolve/case-is-preserved`、`§6/paths-are-case-sensitive`、`§10.3/computation-file-path-is-case-sensitive` |
| §6 | 大文字小文字だけが違う 2 つのパスを作らない | SHOULD | テストしない(`Producer` に渡す ID は呼び出し側が決める) |
| §6.1 | `#fragment` を除いて解決した先が概念ならリンクは概念を指す | MUST(導出) | `§6/resolve/fragment-is-removed`、`§6/resolve/fragment-is-removed-from-root-relative-path`、`§6.1/fragment-is-ignored-when-resolving` |
| §6.1 | 資産、ディレクトリ、概念でないファイルへのリンクは正しいが、概念を指さない | MUST(導出) | `§6.1/links-to-non-concepts-urls-broken-and-external-targets-are-not-edges` |
| §6.1 | `[text](target)` と参照スタイルだけがリンク。ウィキリンクと画像はリンクではない | MUST(導出) | `§6.1/reference-style-links-are-links`、`§6.1/wikilinks-are-not-links`、`§6.1/images-are-not-links` |
| §6.1 | 壊れたリンクを受け入れる | MUST | `§11.2/broken-links-are-not-rejected`、`§6.1/links-to-non-concepts-urls-broken-and-external-targets-are-not-edges` |
| §6.2 | パスフィールドは §6 で解決する。両方の形を解決する | MUST | `§6.4/path-fields-that-resolve-to-concepts-are-edges`、`§6.2/resource-superseded-by-and-sources-resolve-relative-paths`、`§6.2/resource-superseded-by-and-sources-resolve-root-paths`、`§6.2/computation-executor-and-attester-resolve-relative-paths`、`§6.2/computation-executor-and-attester-resolve-root-paths`、`§6.2/relative-path-prefers-the-file-directory-over-the-root`、`§10.3/computation-field-with-relative-path`、`§10.3/computation-field-with-root-path` |
| §6.2、§12.1 | `okf_version` 0.3 のバンドルでは、解決できない相対パスをバンドルルートから試さない | MUST(導出) | `§6.2/v0.3-relative-path-does-not-fall-back-to-the-root` |
| §6.2 | v0.2 以前のバンドルでは、解決できない相対パスをバンドルルートから試してよい | MAY | テストしない(MAY。パスフィールドを使うほかのフィクスチャは `okf_version: "0.3"` を宣言した) |
| §6.3 | `references/` の慣習 | 慣習 | テストしない(要件ではない) |
| §6.4 | 概念から概念へのリンクと、概念に解決されるパスフィールドが辺 | 定義 | `§6.4/only-concepts-have-outgoing-edges`、`§6.4/path-fields-that-resolve-to-concepts-are-edges`、`§6.4/whole-bundle-graph`、`§6.4/links-fixture-concept-set`、`AppendixA/bundle-graph`、層 B の全ケースでの辺の両端の検査 |

### §7〜§10

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §7 | 未知のスキームを受け入れ、非 human として扱う。`team:` は machine-confirmed | MUST | `§7/team-actor-is-not-human`、`§7/unknown-scheme-is-accepted-as-non-human`、`§7/producer-version-actor-is-not-human`、`§7/unknown-schemes-in-generated-by-and-sources-author-are-accepted`、`§7/human-lookalike-scheme-is-not-human` |
| §7 | 人が書いた・確認した内容には `human:` を使う | MUST | テストしない(検証不能) |
| §8 | サブディレクトリの `index.md` は frontmatter を持たない | MUST(導出) | `§8/subdirectory-index-with-frontmatter`、`§8/regenerated-subdirectory-indexes-have-no-frontmatter` |
| §8 | バンドルルートの `index.md` は frontmatter を持ってよい | MAY | `§8/root-index-with-bundle-metadata-and-extension-keys` |
| §8 | 本文はセクションと見出しとエントリ。エントリは概念の `description` を含める | 例示 / SHOULD | テストしない(形式は例示が中心。どのエントリを載せるかも規定されていない) |
| §8 | `index.md` を自動生成してよい。ない場合にコンシューマが作ってよい | MAY | テストしない(MAY) |
| §8.1 | バンドルルートの `index.md` の frontmatter は YAML のマッピング | MUST(導出) | `§8.1/root-index-with-invalid-yaml`、`§8.1/root-index-frontmatter-that-is-not-a-mapping` |
| §8.1 | `index.md` を作り直すプロデューサは、バンドルルートの frontmatter を保つ | MUST | `§8.1/regenerating-index-keeps-the-root-frontmatter`、`§8.1/regenerated-bundle-stays-conformant` |
| §8.1 | 各バンドルに `okf_version` を持つバンドルルートの `index.md` を置く。`okf_version` は引用符付きの文字列 | SHOULD | `§8.1/new-root-index-declares-okf-version`(値が引用符付きの `"0.3"`) |
| §8.1 | `license` は SPDX 式かパス | 定義 | テストしない(SPDX 式の検証はスイートの範囲外) |
| §9 | `log.md` は frontmatter を持たない | MUST(導出) | `§9/root-log-with-frontmatter`、`§9/subdirectory-log-with-frontmatter` |
| §9 | 日付見出しは `YYYY-MM-DD` | MUST | `§9/log-with-iso-date-headings`、`§9/log-date-heading-with-slashes`、`§9/log-date-heading-in-day-month-year-order`、`§9/log-date-heading-without-zero-padding` |
| §9 | 新しい日付が先 | 形式の定義 | `§9/log-dates-not-newest-first`、`§9/subdirectory-log-dates-not-newest-first`(はっきり YYYY-MM-DD の見出しどうしの順だけを見る) |
| §9 | 存在しない日付(`2026-02-30`)、同じ日付の見出しの重複 | — | テストしない(形は YYYY-MM-DD で、不適合とまでは言えない。重複は「日付でまとめる」の読み方があいまい) |
| §9 | 先頭の太字の語 | 慣習 | テストしない(要件ではない) |
| §10.1 | 計算は `type: Attested Computation` の独立した概念 | 定義 | `§10.1/a-non-computation-concept-is-not-attestable` |
| §10.2 | `runtime` か `attester` がなければ attested と表示しない | MUST | `§10.2/no-runtime-is-not-attestable`、`§10.2/no-attester-is-not-attestable`、`§10.2/computation-with-runtime-and-attester-is-attestable`(静的な契約がそろっていること。実行の成功ではない)、`§11.2/null-empty-string-and-empty-list-are-absent/runtime`、`§11.2/null-empty-string-and-empty-list-are-absent/attester` |
| §10.2 | `runtime` の値と、runtime に固有の `parameters` の型 | 定義 | `§10.2/unknown-runtime-and-runtime-specific-parameter-types-are-kept` |
| §10.2 | `parameters` のエントリは `name` と `type` が必須。`required` の既定値は `false` | MUST | `§10.2/parameters-entries-without-name-or-type-are-ignored`、`§11.2/parameters-entry-without-type-is-warned` |
| §10.2 | `executor.receipt` の形 | 定義 | テストしない(実行時のもので、バンドルは receipt を持たない) |
| §10.3 規則 1 | `computation` があれば、それが指すファイルが computation | MUST | `§10.3/computation-field-with-relative-path`、`§10.3/computation-field-with-root-path`、`§10.3/computation-field-wins-over-inline-block` |
| §10.3 規則 2 | なければ、任意のレベルの ATX 見出し `Computation` のセクションの最初のフェンスドコードブロック。セクションは同じか上のレベルの次の見出しで終わる | MUST | `§10.3/inline-computation-is-the-fenced-block-in-the-computation-section`、`§10.3/computation-heading-at-any-atx-level`、`§10.3/section-continues-under-a-lower-level-heading`、`§10.3/section-ends-at-a-heading-of-the-same-level`、`§10.3/section-ends-at-a-heading-of-a-higher-level`、`§10.3/code-before-the-section-is-not-used`、`§10.3/first-fenced-block-in-the-section-is-used`、`§10.3/indented-code-block-is-not-a-fenced-block`、`§10.3/tilde-fence-is-a-fenced-block`、`§10.3/atx-heading-with-closing-sequence`、`§10.3/other-heading-text-is-not-the-computation-section` |
| §10.3 規則 3 | コードブロックがない、ファイルがない ⇒ missing。attest できない | MUST | `§10.3/missing-computation-file-is-missing-without-fallback`、`§10.3/section-ends-at-a-heading-of-the-same-level`、`§10.3/indented-code-block-is-not-a-fenced-block` |
| §10.3 | Setext 見出しの `Computation`、見出しの大文字小文字、`computation` が URL の場合 | — | テストしない(仕様が明記していない) |
| §10.3 | `Computation` セクションにはフェンスドコードブロックをちょうど 1 つ置く | SHOULD | テストしない(プロデューサの書き方。誰が警告するかが規定されていない) |
| §10.3 | エージェントは計算を書き換えない。attester は束縛し直して比べる | MUST | テストしない(実行時の要件で、バンドルの読み書きの範囲外) |
| §10.5 | 失敗した attestation を示す | SHOULD | テストしない(実行時の要件) |

### §11、§12、付録

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §11.1 | 各 `.md` の frontmatter が YAML のマッピング。予約ファイルが §8・§9 に合う。それ以外の理由で不適合にならない | MUST(定義) | `§11.1/minimal-concept-with-only-type`、`§11.1/appendix-a-bundle`、`§11.1/discovery-bundle-with-non-concepts`、`§11.1/non-concept-md-files-do-not-affect-conformance`、`§11.1/unknown-type-keys-status-and-broken-links-stay-conformant`、`§11.1/empty-bundle-without-index`、`§11.1/non-concept-md-with-invalid-frontmatter`、`§11.1/bundle-with-several-invalid-files` |
| §11.2 規則 1 | null、空文字列、空リストは欠落と同じ | MUST | `§11.2/null-empty-string-and-empty-list-are-absent/type`、`§11.2/null-empty-string-and-empty-list-are-absent/status`、`§11.2/null-empty-string-and-empty-list-are-absent/sources`、`§11.2/null-empty-string-and-empty-list-are-absent/parameters`、`§11.2/null-empty-string-and-empty-list-are-absent/generated`、`§11.2/null-empty-string-and-empty-list-are-absent/runtime`、`§11.2/null-empty-string-and-empty-list-are-absent/attester`、`§11.2/null-empty-string-and-empty-list-are-absent/computation`、`§11.2/empty-or-null-type-is-absent`、`§11.2/null-empty-string-and-empty-list-tags-are-absent`、`§11.2/null-sources-is-absent`、`§11.2/null-empty-string-and-empty-list-verified-are-absent`、`§11.2/empty-or-null-status-is-stable`、`§11.2/empty-computation-field-is-absent`、`§5.5/empty-or-null-stale-after-is-absent` |
| §11.2 規則 2 | リストのフィールドは 1 つの値を要素 1 つのリストとして受け入れる。スカラーの `tags` をカンマで分けない | MUST | `§11.2/scalar-tags-is-one-tag-not-split-at-commas`、`§11.2/bare-mapping-sources-is-a-list-of-one`、`§5.2/bare-mapping-verified-is-a-list-of-one`、`§11.2/bare-mapping-parameters-is-a-list-of-one` |
| §11.2 規則 3 | REQUIRED のキーがないエントリは無視し、警告する | MUST(無視)/ SHOULD(警告) | `§11.2/sources-entry-without-resource-is-ignored`、`§5.2/event-without-at-is-ignored`、`§10.2/parameters-entries-without-name-or-type-are-ignored`、`§11.2/verified-event-without-at-is-warned`、`§11.2/sources-entry-without-resource-is-warned`、`§11.2/parameters-entry-without-type-is-warned` |
| §11.2 規則 4 | 語彙外の値を保つ。警告してよい | MUST / MAY | `§5.4/unknown-status-is-kept-and-is-not-stable`(警告は MAY なのでテストしない) |
| §11.2 | どの場合もバンドルは適合のまま | MUST | `§11.1/unknown-type-keys-status-and-broken-links-stay-conformant`、`§11.2/warnings-do-not-make-the-bundle-non-conformant`、`§11.2/trust-fixture-stays-conformant`、`§11.2/lifecycle-fixture-stays-conformant`、`§11.2/values-fixture-stays-conformant`、`§11.2/attestation-fixture-stays-conformant`、`§11.2/unknown-keys-fixture-stays-conformant`、`§11.2/links-fixture-stays-conformant`、`§11.2/absent-and-empty-values-stay-conformant`(すべて層 A) |
| §11.2 | 拒否してはならない 5 項目(省略可能なフィールドの欠落、未知の `type`、未知の拡張キー、壊れたリンク、`index.md` の欠落) | MUST | `§11.2/missing-optional-families-are-not-rejected`、`§4.1/unknown-type-is-accepted`、`§4.1/unknown-keys-at-any-level-are-not-rejected`、`§11.2/broken-links-are-not-rejected`、`§11.2/missing-index-md-is-not-rejected` |
| §11.2 | 鮮度は `stale_after` だけで計算する | SHOULD | `§11.2/staleness-is-calculated-only-from-stale-after`(`generated.at` が古い概念も、`stale_after` のない概念と同じ `Fresh`)、`§5.5/absent-stale-after-is-fresh` |
| §12 | 知らない `okf_version` でも拒否せず、できるだけ読む | SHOULD | `§12/unknown-okf-version-is-not-refused`、`§12/unknown-okf-version-stays-conformant`(層 A) |
| §12.1 | v0.2 以前のバンドルのフォールバック(付録 B の v0.1 のフォールバックを含む) | MAY | テストしない(MAY) |
| §12、§13 | 版の付け方、変更点の一覧 | — | テストしない(仕様書自体の規則) |
| 付録 A | 付録のバンドルと期待結果の表(2026-06-15 以降 2026-12-31 より前に読む) | 例示(ゴールデン) | `AppendixA/concepts`、`AppendixA/bundle-graph`、`AppendixA/table-at-2026-06-15T00:00:00Z`、`AppendixA/table-at-2026-09-01T00:00:00Z`、`AppendixA/table-at-2026-12-30T23:59:59Z`、`AppendixA/before-the-table-period-profit-is-fresh`、`AppendixA/after-the-table-period-everything-is-stale`、`AppendixA/computations`、`AppendixA/parameters-and-sources` |
