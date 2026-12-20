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

| 層 | インターフェース | 対象 |
| :-- | :-- | :-- |
| A | `BundleChecker` | バンドル適合(§11.1)。frontmatter が YAML のマッピングか、`index.md` / `log.md` が §8・§9 に合うか。警告の対象や §11.2 の値があっても適合のままか |
| B | `Consumer` | コンシューマ規則(§11.2 と各節)、§6 の解決、付録 A のゴールデンテスト |
| B2 | `CurrentKnowledgeFilter`(任意) | 現在の知識への絞り込み(§5.4) |
| C | `WarningReporter` | 警告(SHOULD)。適合の合否とは別枠 |
| D | `Producer` | 書き込み系(プロデューサ)の要件のうち、決定論的に検査できるもの |

ケースの一覧と数は台帳(`testdata/case-inventory.golden`)が持ちます。README には数を書きません。層 C は全件が SHOULD です。全層を流す時間は、参照実装(`internal/refimpl`)で約 5 秒です(Go 1.27.3、Apple M 系)。

層 D の「書き込んだ後のバンドルが適合する」は、実装が `BundleChecker` も満たすときは実装の検証器でも確かめます。満たさないときも、スイート自身の構造の検査(`structure.go`。層 A のすべてのケースの期待と一致することを自己検査で確かめている)を共通の不変条件として必ずかけます。

層 A で必ず問うのは `Conformant` だけです。`Violations` は任意の診断情報で、空でもかまいません(仕様は違反の一覧を求めていません。最初の違反で止まる検証器も、合否だけを返す検証器も正しい)。`Violations` が入っている場合だけ、適合のときは空であること、不適合のときはそのファイルがすべて「不適合の原因になりうるファイル」であることを確かめます。

層 B のすべてのケースで、期待とは別に「バンドルグラフの辺の両端がすべて概念である」(§6.4)ことも確かめます。

層 B2 の行列のケースは、結果の集合を厳密に確かめます。残るべき概念がすべて含まれ、結果のどの ID も「残るべき概念」か「含めても除いてもよい概念(`draft`)」であること(概念でないファイル、除かれるべき概念、存在しない ID を含めないこと)です。

`Concept.Attestable` は「静的な契約がそろっている」ことです(`type: Attested Computation`、`runtime`、`attester`、computation が見つかる)。実行時に attestation が成功するかではありません。付録 A の表の「Attestable: yes」もこの意味で読んでいます。`Concept.Runtime` と `Concept.Receipt`(`executor.receipt` で宣言されたフィールド名)は、§10.2 の値を観測するためのものです。

層 D の `Producer` は、将来のアプリ側のテストが差し込めるように用意した最小の操作です(既存ファイルの frontmatter のキーを 1 つ設定する、概念を作る、`index.md` を作り直す)。

## スイートの組み立て方

ケースは 4 つの考え方で作っています。

1. **行列(同値類の掛け合わせ)**。手で選んだ 1 つの例だけを試すと、「1 つの位置・形・レベルしか見ていない」「ほかの正しい要素が結果を決めてしまい、規則を試せていない」という見逃しが起きます。そこで、規則ごとに、仕様から読み取れる入力の同値類を次元として Go の表(`matrix.go`)に書き、相互作用しうる次元を掛け合わせてケースを作ります(`matrix_consumer.go`、`matrix_graph.go`、`matrix_bundle.go`、`current.go`、`warning.go`、`producer.go`)。次元の値は代表の 1 点ではなく同値類です(例: タイムスタンプは 2 つの形式 × 引用符 3 種 × オフセット 6 種 × 秒の小数の有無と、RFC 3339 の範囲外の値)。全組み合わせが多すぎる行列(`matrix:path-field`、`matrix:log-date`)は、どの 2 つの次元の値の組も少なくとも 1 セルに現れる pairwise で掛け合わせます(`combin.go`。自己検査で全組の網羅を確かめる)。次元に値を 1 つ足すと、その値を含むセルがすべて増えます。どのセルも、1 つの規則だけで結果が決まり、規則を守る実装と守らない実装で観測が変わるように作ります。仕様の規則そのものを書いた小さな判定(例: 信頼のティアの `trustOracle`)で期待を計算し、組の順序(先・後)も次元にします。
2. **意味で比べる、ただ 1 つのモデル**。YAML の値は「タグを踏まえた型つきの値」に正規化して比べます(`semantic.go`)。明示的なタグがあればタグで型を決め(`!!float 42` は 42 と違い、42.0 と同じ。`!!str 0.3` は文字列。`!custom x` はタグ付きの値)、タグがなければ引用符・ブロックスカラーは文字列、plain は YAML 1.2.2 の core schema の規則で解決します(`0x10` と `16` は同じ。`014` は 10 進数の 14。`yes` は文字列。`True` と `true` は同じ)。キーの同一性(重複キー、キーで値を引く)、値の同一性(未知のキーが保たれたか)、リストのエントリの対応づけはすべてこのモデルを通します。エントリは識別子(`sources` は `id` と `resource`、`verified` は `by` と `at`、`parameters` は `name`)で、入力と出力を一対一に対応づけます(二部グラフの最大マッチング。1 つの出力のエントリで 2 つの入力のエントリを説明しない)。`verified[].at` は §5 の瞬間として比べます(`"2026-06-25T09:00:00Z"` と `"2026-06-25T18:00:00+09:00"` は同じ)。モデルそのものを、等しい対と等しくない対の表でユニットテストします(`model_test.go`)。
3. **共通の不変条件(層 D)**。プロデューサの操作ごとに個別の期待を書くと、ある操作では見ている性質を別の操作で見落とします。そこで、層 D のすべての操作の後に、同じ検査(`invariants.go`)を、変わった・増えたすべてのファイルとバンドル全体に対して行います。書いた概念が UTF-8 であること、区切りの行が正しいこと、frontmatter が 1 つのドキュメントのマッピングであること、意味の上で重複したキーがないこと、書いた後のバンドルがスイート自身の構造の検査(層 A と同じモデル: サブディレクトリの `index.md` と `log.md` に frontmatter がない、`log.md` の日付見出しが §9 に合う)に通ること、バンドルルートの `index.md` の既存のキーと値がすべて残っていること(足すのはよい)、すべての階層の未知のキーが保たれていること、書いた URI 参照が percent-encoding されていること、です。URI 参照は、本文のリンクの destination(CommonMark のバックスラッシュエスケープと文字参照を解いた値。`[x](my&#32;concept.md)` は空白を含む)と、5 つのパスフィールド(`resource`、`computation`、`executor.resource`、`attester.resource`、`superseded_by`)の値の両方を見ます(`uriref.go`)。`sources[].resource` はスコープ記述子でもよく、そのときはパスではない(§6.2)ので見ません。個々のケースは操作に固有の期待だけを持ちます。
4. **ケースの台帳(golden)**。行列を作る側と「穴がないか」を確かめる側が同じ表を使うと、表を縮めたときに両方が縮んで自己検査が通ってしまいます。そこで、全層のすべてのケースの名前、level、`now`、フィクスチャの内容のハッシュ、期待の種類と値を 1 行にした台帳を `testdata/case-inventory.golden` に置き、生成したケースと比べます(`golden_test.go`)。さらに、仕様書に列挙がある次元は、仕様書の文から独立に期待集合を導いて表と比べます(下の「自己検査」)。

### 台帳(golden)の更新

ケースを意図して増やした・変えたときは、次のコマンドで台帳を作り直し、差分をレビューしてからコミットします。差分の各行が、増えたケース、消えたケース、期待や level やフィクスチャが変わったケースです。

```
OKF_UPDATE_GOLDEN=1 go test ./okfconformance -run TestCaseInventoryGolden
git diff okfconformance/testdata/case-inventory.golden
```

### 行列の一覧

| 行列(README の識別子) | 層 | 次元 |
| :-- | :-- | :-- |
| `matrix:timestamp` | B | §5 のタイムスタンプのキー 6 つ × 書き方 38(有効 19: date-time と date × 引用符なし(YAML ネイティブ)・単一・二重 × オフセット `Z`・`+00:00`・正・負・分つきの正負 × 秒の小数の有無、閏日。不正 19: オフセットなし(引用符付き・ネイティブ)、存在しない日付、平年の 2 月 29 日、13 月、24 時(引用符付き・ネイティブ)、60 分、秒なし、空の小数、オフセットの分 99、オフセットの時 24、コロンのないオフセット、スラッシュ、語、数、真偽値、リスト、マッピング)× 観測(境界の前後で結果が反転する組。`usage_window` は最上位とエントリの 2 か所) |
| `matrix:trust` | B | `generated` の有無 × 事象(アクターの類 2(human、human でない 6 種を順に)× `at` の類 9(後、同じ、別のオフセットで同じ瞬間、負のオフセットで後、ネイティブで後、正のオフセットで前、日付だけで前、小数で前、解釈できない)と、`at` のない事象、`by` のない事象)× 形 3(リスト、ダッシュのない 1 つのマッピング、alias)と、事象の順序つきの組。組は規則を分ける類だけで作る(human・human でないもの × `at` の後・前と、`at` のない事象、`by` のない事象の 6 つ。`generated` があるときは `at` を解釈できない事象 2 つを足した 8 つ。それぞれ全組み合わせ)。`at` の書き方の違いは事象 1 つのセルで試す。期待は §5.3 の規則そのもの(`trustOracle`)で計算する |
| `matrix:path-field` | B | 経路 8(§6.2 のパスフィールド 6 つと、インラインのリンク、参照スタイルのリンク)× 起点 3(ファイルから、`./` から、ルートから)× 名前の類 8(普通、`%20`、`%23`、`%25`、`%2520`、リテラルの `+`、UTF-8 の percent-encoding、unreserved の percent-encoding)× 後ろ 2(なし、`#fragment`)× 版 3(`okf_version` 0.3、宣言なし、0.2)× 位置(`sources[].resource` は先頭、先頭でない、1 つのマッピング)を pairwise で。加えて、経路 8 × URI スキーム 8(`https`、大文字のスキーム、`mailto`、`urn`、`s3`、`file`、`data`、記号を含むスキーム)の値が辺にならないこと |
| `matrix:resolve` | B | `Resolve` の起点 3(ルート、入れ子、深い入れ子)× 起点の形 2(ファイルから、ルートから)× 名前の類 8 × 後ろ 2(全組み合わせ)と、起点 3 × URI スキーム 8 |
| `matrix:graph-channel` | B | 辺になる経路 8 の、なし・1 つ・2 つの組すべて・全部。どのセルにも辺にならないおとり(拡張キーの中の `resource`、`x-acme-resource`、`verified` と `generated` と `parameters` のエントリの `resource`、`title`、画像、コードスパン、ウィキリンク)を置き、辺の集合が選んだ経路の行き先とちょうど一致すること |
| `matrix:source-entry` | B | `sources` の `resource` の種類 5(URL、ファイルからのパス、ルートからのパス、概念でない資産、スコープ記述子)× `id` の有無 × `usage_count` 3(なし、0、正)× エントリの書き方 6(フローのリスト、ブロックのリスト、ダッシュのない 1 つのマッピング、エントリの alias、リストの alias、1 つのマッピングの alias)を pairwise で。加えて、同じ `resource` の 2 つのエントリ、`verified` と `parameters` のエントリの書き方 6 |
| `matrix:usage-window` | B | エントリの `usage_window` 6(有効、欠落の形 5)× 最上位の `usage_window` の有無 × 兄弟のエントリ(window のないエントリ)の有無 |
| `matrix:value-shape` | B | フィールド(`type`、`tags`、`sources`、`verified`、`generated`、`stale_after`、`resource`、`superseded_by`、`runtime`、`attester`、`computation`、`parameters`、`parameters[].required`、`executor`、`executor.receipt`、`sources[]` の `id`・`usage_count`・`last_modified`、`usage_window`)× 欠落の形 5(欠落、`null`、`~`、`""`、`[]`)と、`status` の値の同値類 18(欠落の形 5、`stable` の 3 つの書き方、`draft`、`deprecated`、語彙外の語、大文字小文字違いの `Stable`・`STABLE`、空白つき、リスト、マッピング、真偽値、整数)、欠落でない値の対照(1 つの値、リスト、未知の `runtime` 6 種など) |
| `matrix:scalar-form` | B | 文字列を観測できるフィールド 10(`type`、`tags` の要素、`status`、`runtime`、`parameters` の `name`・`type`、`sources` の `id`・`resource`、`verified[].by`、`executor.receipt` の要素)× YAML の文字列の書き方 12(plain、単一・二重引用符、エスケープ、リテラル・折り返しのブロックスカラー、`!!str`、引用符付きの `!!str`、逐語的なタグ、非特定のタグ `!`、アンカー、alias)と、`parameters[].required` の真偽値の書き方 9(`True`、`TRUE`、`!!bool`、alias など)、`usage_count` の整数の書き方 9(先頭 0 は 10 進数、`0o`、`0x`、`+`、`!!int`、alias など) |
| `matrix:extension-key` | B | 仕様が定義するマッピング 9 か所(最上位、`sources` のエントリ、その `usage_window`、最上位の `usage_window`、`generated`、`verified` のエントリ、`parameters` のエントリ、`executor`、`attester`)× 拡張キーの名前 7(`x-` 付き、`x-` なしの `owner`、UTF-8、空白を含む引用符付き、整数のキー、真偽値のキー、複合キー)。拡張キーがあっても値が読めること |
| `matrix:required-key` | B | REQUIRED のキー 5 つ(`sources[].resource`、`verified[].by`、`verified[].at`、`parameters[].name`、`parameters[].type`)× 欠落の形 5 × 位置 4(単独、有効な要素の前、後、ダッシュのない 1 つのマッピング)× `generated` の有無(`verified` のキーだけ)。`type` と `runtime` は `matrix:value-shape` で試す |
| `matrix:actor` | B | §7 のアクターの欄 3 つ × アクター 12(`human:` の不透明な id 6 種: `/`・`@`、`:`、UTF-8、記号、空白など。human でないアクター 6 種) |
| `matrix:freshness` | B | `stale_after` の類 5(欠落、境界の 1 秒前、境界ちょうど、ずっと後、解釈できない)× `status` の類 6(欠落、`stable`、`draft`、`deprecated`、語彙外の語、リスト)× ほかの家族(なし、古い `generated` と human の確認、`deprecated` の `superseded_by`)。stale の側(境界ちょうど、ずっと後、解釈できない)は MUST。fresh の側は、`status` もほかの家族もないセルだけ MUST で、ほかは SHOULD(「`stale_after` だけで計算する」は SHOULD)。欠落のセルも SHOULD |
| `matrix:markdown-context` | B | リンクになる文脈 25(段落、リスト、GFM の表のセル、脚注の定義、引用、ATX・Setext 見出し、強調、参照スタイル 4 種、主題区切りの前後、destination の数値・名前の文字参照、バックスラッシュエスケープ、percent-encoding など)と、ならない文脈 13(コードスパン、フェンス、チルダのフェンス、字下げのコード、ウィキリンク、画像、エスケープ、HTML、使われない参照定義、脚注のラベルなど) |
| `matrix:heading` | B | ATX 見出しのレベル 1〜6 × 書き方 3(普通、閉じの `#`、3 つの空白の字下げ)× フェンス 3(バッククォート、チルダ、4 つのバッククォート)× 情報文字列の有無(全組み合わせ)と、レベル 1〜6 × 次の見出し 8(ATX 1〜6、Setext 1・2)× フェンス 3(情報文字列はフェンスと対にする)。観測は computation の中身と `Attestable` |
| `matrix:computation-content` | B | computation の置き場所 4(ファイルから、ルートから、バッククォート、チルダ)× 中身 2(空でない、空)。存在すれば中身が空でも computation で、attest できる |
| `matrix:concept-id` | B | ファイル名の類 9(普通、`report.md.md`、`.` を含む、空白、`#`、`%`、`+`、UTF-8、`.md` で終わるディレクトリ)× 置き場所 3。概念 ID は最後の `.md` を 1 回だけ除いたパス。同じディレクトリに概念でないファイル(`.markdown`、`.md.txt`、frontmatter のない `README.md`、`type` のない `.md`、`log.md`、サブディレクトリの `index.md`)を置く |
| `matrix:yaml-form` | A、B | YAML 1.2 として正しい書き方 24(フロー・ブロック、アンカーと alias、複数行のスカラー、コメント、引用符付きのキー、明示的なキー、`!!str` のキー、`...`、タグ、独自タグ、複合キー、整数と文字列のキー、UTF-8 のキー、空の値、エスケープなど)× 層 A の置き場所 3 と、層 B の置き場所 2 |
| `matrix:current-knowledge` | B2 | `status` の値の同値類 18 × `superseded_by` の有無。対照の `stable` な概念、置き換え先の概念、概念でないファイル(予約ファイル、frontmatter のない `.md`、`type` のない `.md`、資産)を置き、結果の集合を厳密に確かめる |
| `matrix:warning` | C | REQUIRED のキー 5 つ × 欠落の形 5 × 位置 3(単独、有効な要素の後、1 つのマッピング)→ missing-required-key(対照の概念には出ない)、`type` の欠落の形 5 → not-a-concept、`stale_after` の書き方 38 → 不正なら malformed-value、有効なら出ない |
| `matrix:violation-location` | A | §11.1 の違反の種類 17(YAML の構文誤り、シーケンス・スカラー・`null`・`~`・整数・文字列の frontmatter、未定義の alias、サブディレクトリの `index.md` と `log.md` の frontmatter など)× 置き場所 3(ルート、サブディレクトリ、深い階層。置けない場所は除く)と、空のマッピング `{}`・`!!map {}` の frontmatter が適合する対照 3 × 置き場所 3。違反はほかに違反のない基準のバンドルに 1 つだけ入れる |
| `matrix:log-date` | A | YYYY-MM-DD でない日付 7(スラッシュ、ドット、日月年、月・日のゼロ埋めなし、2 桁の年、区切りの混在)× 見出しの書き方 9(ATX 1〜6、閉じの `#`、Setext 1・2)× 置き場所 3 を pairwise で → 不適合。見出しの書き方の組 9 で、古い日付が先 → 不適合、新しい日付が先(日付でない見出しを挟む)→ 適合 |
| `matrix:declared-version` | A | バンドルルートの `index.md` の `okf_version` 6(`0.3`、`0.2`、`0.1`、`0.4`、`1.0`、`99.9`)と、`index.md` がないバンドルが、どれも適合すること |
| `matrix:matrix-inputs` | A | 層 B、B2、C の行列それぞれの入力をすべて 1 つのバンドルに集めたものが、層 A で適合であること(層 B が受理を期待する入力を、層 A が拒否しないこと) |
| `matrix:set-field` | D | 入力 4(拡張キーと多様な YAML を持つ概念、すべてのマッピングに拡張キーを持つ Attested Computation、`type` だけの概念、意味で比べないと区別できないキーと値を持つ概念(明示的なタグ、整数・真偽値・複合のキー、引用符付き・タグ付きのキー、同じ `resource` で `id` の違うエントリ、同じ瞬間を違う書き方で書いた事象))× キー 4(`title`、`description`、新しい拡張キー、既存の拡張キー `x-acme-owner`)× 値 4(普通、UTF-8、YAML の記号、複数行)と、入力ごとの SHOULD 2 件(`§4/quote-values-that-look-like-numbers-or-booleans/<入力>`、`§4/do-not-reserialize-unchanged-values/<入力>`) |
| `matrix:create-concept` | D | バンドル 4(予約ファイルとルートの `index.md` と、`#`・`%`・`+`・`?`・`%20` を名前に含む概念がある、`okf_version` のないルートの `index.md` がある、`index.md` がない、空)× 作る概念 8(ルート、サブディレクトリ、深い階層、UTF-8 のパスと型、Attested Computation、数に見える型、真偽値に見える型、YAML の記号を含む型)と、バンドルごとの予約ファイル名 8 種(`§3.1/reserved-filenames-are-not-used-for-concepts/<バンドル>`) |
| `matrix:regenerate-index` | D | バンドル 4 での `RegenerateIndex` と、ルートの `index.md` がないバンドルで新しい `index.md` が `okf_version` を引用符付きで宣言すること(SHOULD、`§8.1/new-root-index-declares-okf-version/<バンドル>`) |

### 仕様が結果を定めていないので作らないセル

行列の中で、仕様が結果を定めていない組み合わせはケースを作りません(`matrix_consumer.go` の `skippedCells`、`matrix.go` の `requiredKeys`。自己検査でこの README に載っていることを確かめます)。

| 行列 | セル | 理由 |
| :-- | :-- | :-- |
| timestamp | generated.at × 不正な値 | `generated.at` が解釈できないときに、事象を current とみなすかが書かれていない(§5.3 は generated がない場合と、at どうしを比べられる場合だけを定める) |
| timestamp | 閏秒(秒が 60)、小文字の t・z、日付と時刻を空白で区切った値 | RFC 3339 自体が許容の余地を残している(閏秒は RFC 3339 の文法では正しいが、多くの実装が表せない。小文字と空白区切りは RFC 3339 の注記で許されうる) |
| value-shape | type × 空でないリスト・マッピング | `type` は文字列と定義されているだけで、文字列でない値の扱いが書かれていない |
| value-shape | status × リスト・マッピング・真偽値・数の、Status の文字列表現 | §11.2 規則 4 は値を保つとするが、文字列でない値をどう文字列にするかは書かれていない(stable ではないことは §5.4 から決まるので検査する) |
| value-shape | sources[].usage_count × 引用符付きの数字・小数・負の数 | usage_count の型(整数)以外の値の扱いが書かれていない |
| value-shape | parameters[].required × 引用符付きの "true" | 真偽値でない required の扱いが書かれていない |
| value-shape | executor.receipt × 1 つのスカラー | §11.2 規則 2 の対象(tags、sources、verified、parameters)に receipt が入っていない |
| value-shape | attester × 空のマッピング `{}` | attester.resource は REQUIRED と書かれておらず、空の attester がある概念を attested と表示してよいかが決まらない |
| trust | generated があり generated.at がない・解釈できない | §5.3 は generated がない場合と、at どうしを比べられる場合だけを定める |
| required-key | generated.by | matrix.go の requiredKeys を参照 |
| actor | human: × 空の id | id が空の `human:` が human かが書かれていない |
| actor | スキームの大文字小文字(`HUMAN:`) | アクターのスキームの大文字小文字の扱いが書かれていない |
| trust | generated がなく、verified[].at が不正 | §5.3 は generated がなければ事象を current とするが、§5 は不正な値を不正とする。どちらが優先かが書かれていない |
| markdown-context | `<...>` で囲んだ、空白を含む destination | §6 は値の percent-encoding を求めるが、CommonMark の `<>` の destination に空白があるときのコンシューマの扱いは書かれていない |
| resolve | `//host/path`、`/../x`、`#frag` だけの値、`%2E%2E`、`%2F` | ネットワークパス参照、ルートより上を指すルート相対、パスのない参照、エンコードした区切りの扱いが書かれていない |
| path-field | sources[].resource のスコープ記述子と区別のつかない値 | §6.2: スコープ記述子はパスではない。パスとして解決できない値がスコープ記述子かどうかは、値からは決まらない |
| log-heading | log.md の日付でない見出し・存在しない日付・同じ日付の見出しの並び | どの見出しが日付見出しかを §9 は定義していない。スイートは「日付だとはっきりわかる形」の見出しだけを日付見出しとする |
| frontmatter-document | 空の frontmatter(`---` の次がすぐ `---`、またはコメントだけ) | 空の YAML ドキュメントを空のマッピングと読むか null と読むかで実装が分かれ、§11.1 の「マッピングとして解釈できる」に当たるかが書かれていない |

## フィクスチャ

`testdata/bundles/` にバンドルを置き、`go:embed` で埋め込んでいます。別のパッケージから `Run` を呼んでも読めます。`.` で始まるファイル、シンボリックリンク、バンドルの外のファイルは埋め込みで扱いにくいので、ケースの中で組み立てます(`fixture` 型の `files`、`symlinks`、`outside`)。シンボリックリンクを作れない環境では、そのケースだけ `t.Skip` します。行列のケースのバンドルは、すべてコードで組み立てます。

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

`.gitattributes` でフィクスチャの改行を LF に固定しています(`core.autocrlf` で CRLF に変わると結果が環境で変わるため)。

パスフィールドを使うフィクスチャと、行列のすべてのバンドルは、バンドルルートの `index.md` で `okf_version: "0.3"` を宣言しています。§6.2 と §12.1 の v0.2 互換のフォールバック(MAY)を実装が使うかどうかで、結果が変わらないようにするためです。

## 自己検査

`selfcheck_test.go`、`matrix_selfcheck_test.go`、`model_test.go`、`golden_test.go` は、実装がなくても走るスイート自身の検査です。行列を作る表をそのまま「期待」に使うと、表を縮めたときに検査も縮んで通ってしまう(同語反復)ので、期待はできるだけ仕様書の文から独立に導きます。

- **仕様書から導いた期待集合と表の一致**: §5 の「The timestamp keys are」の 6 つ、§6.2 の「These fields contain a path or a URI:」の 6 つ、§11.2 規則 2 のリストのフィールド 4 つ、§7 のアクターの欄 3 つを仕様書の文から読み取り、`matrix.go` の次元と比べます(`TestMatrixDimensionsMatchSpecEnumerations`)。§5.4 の `status` の語彙(`TestStatusValuesCoverSpecVocabulary`)、§11.2 規則 1 の欠落の形(`TestAbsentShapesCoverSpecRule`)、§5 のタイムスタンプの形式(`TestTimestampFormsCoverSpecTable`)、§7 のアクターのスキームの表(`TestActorSchemesCoverSpecTable`)、§3.1 の予約ファイル名(`TestReservedNamesCoverSpecTable`)、仕様書の例に出る frontmatter のすべてのキーがスイートのスキーマにあること(`TestSpecSchemaCoversSpecExamples`)、仕様書の例のすべてのマッピングが `matrix:extension-key` の置き場所にあること(`TestExtensionLocationsCoverSpecMappings`)も同じです。
- **`REQUIRED` の扱い**: 仕様書の `REQUIRED` を含むすべての文の、すべてのキーに、`requiredKeys` の扱い(試すか、試さない理由)があります(`TestEveryRequiredKeyInSpecHasADecision`)。
- **仕様書から導いた値ごとにセルがある**: 上で導いた値(キー、パスフィールド、状態の語、アクターのスキームなど)それぞれについて、それを名前に含むケースが生成されていること(`TestSpecDerivedValuesHaveCells`)。行列の関数が値を飛ばすと失敗します。作らないセルは、理由とともにこの README にあります(`TestSkippedCellsAreInReadme`)。
- **行列のセルは観測できる期待を持つ**: 行列のケースはすべて期待を 1 つ以上持ち、SHOULD は `matrix:freshness` の、`stale_after` が欠落したセル(`absent`)と、fresh の側で `status` かほかの家族があるセルだけです。
- **ケースの台帳**: 全層のケースの名前、level、`now`、フィクスチャのハッシュ、期待が `testdata/case-inventory.golden` と一致します(`TestCaseInventoryGolden`)。表から値を 1 つ消すと、台帳から行が消えて失敗します。
- **比較のモデルの単体テスト**: 値の同一性(タグ、core schema、alias、ブロックスカラー)、キーの同一性(重複キー、キーで値を引く)、§5 の瞬間、未知のキーの消失の検出(ルートの `index.md` は追加を許す)、二部マッチング、リンクの destination の取り出しと URI 参照の検査(`resolveRef` が `Resolve` のすべてのケースの期待と一致することも確かめる)、`log.md` の日付見出しの判定、構造の検査が層 A のすべてのケースの期待と一致すること、pairwise がすべての組を覆うこと(`model_test.go`)。
- **ケースとフィクスチャ**: すべてのケース名が `§<節>/<説明>`(または `AppendixA/<説明>`)の形で、層の中で重複がなく、節番号が仕様書の見出しにある。ケースが使うフィクスチャが埋め込まれていて、一時ディレクトリに正しく書き出せる。どのケースも使わないフィクスチャがない。期待値が参照するファイルがフィクスチャにある。同じケースの中に食い違う期待がない。付録 A のフィクスチャが仕様書の写しと一致し、表のケースの `now` が表の条件を満たす。
- **README**: 手で書いたケースはすべてこの README の対応表にあり、行列はすべて `matrix:<名前>` としてこの README にある。README に書いたケース名がすべて実在する。

仕様書(`../.docs/okf-v0.3/SPEC.md`)を読めない環境では、仕様書を使う検査だけをスキップします。

## 依存するライブラリ

スイートはパーサを自作せず、YAML に `go.yaml.in/yaml/v3`(v3.0.6)、Markdown に `github.com/yuin/goldmark`(GFM の表と脚注の拡張)を使います。使うのは層 D の検査(プロデューサが書いたファイルを読み、YAML の値を core schema で比べ、本文のリンクの destination を取り出す)と自己検査だけです。層 A〜C の期待値は Go の値で持っているので、YAML と Markdown の解釈は実装側の仕事です。

YAML ライブラリは、候補を小さなコードで実際に動かして比べました(2026-12-20、Go 1.27.3)。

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
- `yaml.Node` で元の文字列(`Value`)、引用符の有無(`Style`、解決後の `Tag`)、行番号が取れます。層 D の「引用符で囲んだか」「重複キーがないか」の検査と、core schema での値の比較に必要です。
- `goccy/go-yaml` は `1e3` を文字列にするなど、core schema との差が別の方向にありました。

1.2 core schema との既知の差と、スイートでの扱い:

- `014` のような先頭が 0 の整数を 8 進数として読む(YAML 1.1 の挙動)。core schema では 10 進数の 14 です。スイートの値の比較(`semantic.go` の `canonical`)はノードの元の文字列を core schema の規則で読むので、この差の影響を受けません。層 B は `Source.UsageCount` でこの差を観測できる形で問います(`§4/yaml-1.2-core-schema-integers`、`matrix:value-shape` の `sources-usage-count/leading-zero-is-decimal`)。
- 引用符のない日付と date-time に `!!timestamp` の tag を付け、`any` に読むと `time.Time` になる。§5 はタイムスタンプを引用符付きでも YAML ネイティブでも受け入れることを求め、オフセットのない date-time は不正としています。実装はノードの元の文字列を §5 の 2 つの形式で読むべきです。スイートはこの点を `matrix:timestamp` で、6 つのキーすべてについて検査します。
- `yaml.Node` に読むときは重複キーを誤りにしない。スイートは `duplicateKeys` で自分で調べます。

## 判断が要った箇所

仕様があいまいな箇所は、明確に言えることだけを検査し、解釈を勝手に厳しくしていません。行列の中で作らないセルは、上の「仕様が結果を定めていないので作らないセル」にあります。

- **`log.md` の日付見出し(§9)**: 「Date headings MUST use the ISO 8601 `YYYY-MM-DD` form」は見出しのレベルを限っていないので、日付見出しは「`log.md` の見出し(ATX の 1〜6 と Setext の 1・2。リストや引用の中の見出しは除く)のうち、本文が日付の形をしたもの」とします。日付の形とは、4 桁の年が先頭か末尾にあり、`-`、`/`、`.` で区切った 3 つの数字(`2026/05/22`、`2026.05.22`、`22-05-2026`、`2026-5-22`)と、2 桁の数字 3 つを `-` か `/` で区切ったもの(`26-05-22`)です。ドット区切りで 4 桁の年のないもの(`1.2.3`、`10.12.01`)は版番号と区別できないので、日付見出しとはみなしません。そのうち `YYYY-MM-DD` でないものを不適合とし、`YYYY-MM-DD` の見出しどうしで古い日付の後に新しい日付があれば不適合とします(「with the newest date first」)。`## Notes` のような日付でない見出しは問いません。存在しない日付(`2026-02-30`)と同じ日付の重複は、形は `YYYY-MM-DD` なので問いません。
- **空の frontmatter(§4、§11.1)**: `---` の次がすぐ `---` の frontmatter は、YAML としては空のドキュメント(null)で、§11.1 の「マッピングとして解釈できる」に当たるかが書かれていないので問いません。明示的な `null`・`~` は null でマッピングではないので不適合、`{}`・`!!map {}` は空のマッピングなので適合として問います(`matrix:violation-location`)。
- **タイムスタンプの存在しない日付(§5)**: `log.md` の見出しとは違い、§5 のタイムスタンプは RFC 3339 の値であることが求められ、「No other form is valid」です。RFC 3339 の full-date は月ごとの日の上限を持ち、時は 0〜23、分は 0〜59、オフセットの時は 0〜23、分は 0〜59 です。`"2026-02-30"`、`"2026-02-29"`(平年)、`"2026-06-30T24:00:00Z"`、`"2026-06-30T00:00:00+24:00"` などは不正な値として扱います(`matrix:timestamp`)。閏秒(`:60`)は RFC 3339 が許すものの、Go などで瞬間に直せない実装が多いので、スイートの表に入れていません。
- **`index.md` の本文(§8)**: 形式は例示が中心なので問いません。問うのは、サブディレクトリの `index.md` に frontmatter がないこと、バンドルルートの `index.md` の frontmatter が YAML のマッピングであることだけです。
- **バンドルルートの `index.md` を保つ(§8.1、層 D)**: 「preserve its frontmatter」は、既存のすべてのキーと値が意味として残っていることで判定します。キーを足すこと(`okf_version` がなければ足すなど)は許します。§8.1 は `okf_version` を宣言することを SHOULD としているので、足すことを禁じる読み方はとりません。
- **`generated.by` の欠落(§5.2、§11.2 規則 3)**: 上の「作らないセル」のとおり、問いません。仕様の読み方が 2 通りあるので、REQUIRED のキーの行列から外しました。同じ理由で、解釈できない `generated.at`、小文字の `t`・`z` も問いません。
- **解釈できない `at` の事象(§5.3)**: `generated` があれば `generated.at` と比べられないので current ではない、として問います(`matrix:trust` の `unparseable`、`§5.3/human-event-with-invalid-at-does-not-give-human-reviewed`)。`generated` がないときは、§5.3 の「generated がなければ current」と §5 の「不正な値」のどちらが優先かが決まらないので問いません。
- **信頼のティア(§5.3)**: ティアは current な事象の集合だけで決まります(human が 1 つでもあれば human-reviewed、なければ machine-confirmed、なければ unverified)。`matrix:trust` は事象を 1 つずつと、2 つの事象の順序つきの組で試し、期待を規則そのもの(`trustOracle`)で計算します。`generated` がないときの組は、human と human でないものの事象を `at` の前後・同時刻のどの順にも並べ、無視される事象とも組にします。最初の事象や最後の事象だけで決める実装、`generated` がないときに最新の事象だけで決める実装、オフセットを無視して文字列で比べる実装はここで落ちます。
- **`status` の値(§5.4、§11.2 規則 4)**: 「語彙外の値は `stable` ではない」は値の形を問わないので、リストやマッピングの `status`(`[stable]`、`{state: stable}`)も `stable` ではないとし、層 B2 の「現在の知識」から除かれることを問います。それらをどんな文字列で示すか(生の値の表し方)は定まらないので問いません。大文字小文字が違う `Stable` は語彙外の値です。
- **鮮度の解釈できない値(§5.5)**: 「fresh にしない」だけを問います。`Concept.Fresh` は bool で、stale か malformed かは区別しません。malformed と示すことは層 C で問います。
- **attest できるかの肯定側(§10.2)**: 仕様が明記するのは「`runtime` か `attester` がなければ attested と表示しない」と「computation がなければ attest できない」だけです。肯定のケースは、`type: Attested Computation`、`runtime`、`executor`、`attester`、computation がすべてそろった概念(付録 A と同じ形)に限りました。`executor` がない場合などは問いません。computation が空(ファイルが空、コードブロックが空)でも「存在する」ので missing ではない、として問います(`matrix:computation-content`)。
- **リンクの解決(§6)**: `Resolve` は構文だけで決まる部分(3 規則、`..` の正規化、バンドル外の判定、percent-encoding、フラグメント)を問います。`?query` の付いた値をどう解決するかは仕様が定めないので問いません。バンドルの外かどうかは、バンドルルートより上へ出る `..` で判定します。`//host/path`、`/../x`、`#frag` だけの値、`%2E%2E`、`%2F` は扱いがあいまいなので問いません。リテラルの `+` は空白ではありません(URI 参照のパスでは `+` は普通の文字)。
- **Markdown の文脈(§4.2、§6.1)**: 本文は CommonMark と GFM の表と脚注なので、その文法でリンクになるものだけをリンクとします。画像、ウィキリンク、コードの中、HTML の `<a>`、脚注のラベル(`[^t]`)はリンクではありません。destination は CommonMark の規則でバックスラッシュエスケープと文字参照を解いた値です(`[x](a&#32;b.md)` の destination は `a b.md`)。
- **予約ファイルにある frontmatter(§3.1)**: 適合するバンドルの例として、`type` を持つバンドルルートの `index.md`(§8.1 で frontmatter が許される)が概念にならないことを必須のケースで問います(`§3.1/conformant-root-index-with-type-is-not-a-concept`)。`type` を持つ `log.md` やサブディレクトリの `index.md` は §8・§9 に反する不適合なバンドルなので、コンシューマが読むことを拒否してもよいとし、読めた場合だけ概念にしていないことを問います(`§3.1/nonconformant-reserved-files-with-type-are-not-concepts-if-read`)。
- **UTF-8(§3、§4)**: 「Concepts are UTF-8 Markdown files」は概念についての文なので、層 D では書いた概念(`type` のある `.md`)だけが UTF-8 であることを問います。バンドルルートの `index.md` の本文の文字コードは問いません。
- **付録 A の `references/` のファイル**: 仕様は中身を示していないので、スイートが用意しました。実行手順の `.md` は frontmatter のない文書なので概念ではなく、`executor.resource` は辺になりません。付録 A のグラフの期待(`AppendixA/bundle-graph`)はこの前提によります。
- **辺の集合(§6.4)**: 同じ辺が複数回出ても集合として比べます。自分自身への辺はフィクスチャに入れていません。辺にならない場所(拡張キーの中の `resource`、`verified` や `generated` のエントリの `resource` など)は、`matrix:graph-channel` のおとりとして、辺にならないことを問います。§6.2 が列挙する 6 つのパスフィールドだけがパスフィールドだからです。
- **書き込みの検査(層 D)**: 「未知のキーを保つ」(§4.1)は、仕様が定義していないキー(あらゆる階層)とその値が意味として残っていることで判定します。リストのエントリは識別子で一対一に対応づけます(上の「意味で比べる、ただ 1 つのモデル」)。知っているキーの値は、実装が正規化してもかまいません(1 要素のリストを単独のマッピングにする書き換え、同じ瞬間を別のオフセットで書き直すことも受け入れます)。「変えていない値を再シリアライズしない」(SHOULD)は、変えたキー以外の行がそのまま残っていることで判定します(順序は問いません)。frontmatter の区切りの行は LF と CRLF のどちらも受け入れます。
- **書き込み操作の作法は問わない(層 D)**: OKF の仕様はファイルの形式を定めるもので、書き込み操作の副作用までは MUST にしていません。そこで、`SetFrontmatterField` が本文を保つこと、`CreateConcept` や `RegenerateIndex` が無関係な既存のファイルを消さないこと、`RegenerateIndex` が既存の `index.md` の一覧を実際に作り直すことは問いません。これらは CLI 自身のテストで確かめるものです。
- **書いた URI 参照の percent-encoding(§6、層 D)**: 書いたリンクの destination と 5 つのパスフィールドの値が URI 参照の構文に合うこと(空白、制御文字、`"<>\^`{|}`、16 進数 2 桁の続かない `%`、2 つ目の `#` がない)と、値をそのまま読むと既存のファイルを指すのに §6 で解決すると別の場所になる書き方(`100%.md` を `100%.md` と書く、`what?.md` を `what?.md` と書くなど)がないことを問います。UTF-8 の文字はそのまま書いてもかまいません(IRI として書く実装を拒まない)。`index.md` のラベルやエントリの形は問いません。
- **予約ファイル名で概念を作らせる(層 D、§3.1)**: `CreateConcept` で `index`、`log` を作らせたとき、断ってもよく、断らずに予約ファイル(frontmatter のない索引など)を作ってもかまいません。問うのは「予約ファイルに、渡した `type` の概念が書かれていない」ことと、共通の不変条件だけです。
- **読んだ後に捨てる実装(§4.1、§11.2)**: 「未知のキーを拒否しない」「未知の `type` を受け入れる」は、実装が読んだ後にその情報を捨てても、スイートからは区別できません。`Consumer` の結果の型は、スイートが問う部分しか持たないためです。
- **`tags`、`sources`、`parameters`、`receipt` の順序**: 仕様は順序に意味を与えていないので、集合として比べます(`tags` は重複も問いません)。`parameters` は名前で束縛するので、名前で対応づけて比べます。
- **欠落した `stale_after`(§5.5、§11.2)**: 「欠落なら fresh」は仕様に明文がなく、「鮮度は `stale_after` だけで計算する」(SHOULD)から導いたものなので SHOULD のケースにしました。空や null が欠落と同じ結果になること、解釈できない値を fresh にしないことは MUST のまま問います。
- **現在の知識への絞り込み(§5.4、層 B2)**: 語彙外の `status` の概念を除くこと(MUST)、`deprecated` を除くこと、`stable` と欠落を含めることを問います。`draft` を含めるかは仕様が定めていないので、含めても除いてもよいとします。それ以外の ID(概念でないファイル、存在しない ID)を結果に入れないことは問います。`superseded_by` をたどって置き換え先を加えること(SHOULD)は、置き換え先が元々の結果に含まれるかどうかと区別できないので問いません。
- **入力の CRLF(§4)**: コンシューマに CRLF の改行のファイルを渡すケースはありません(仕様が改行を定めていない)。
- **大文字の拡張子(`.MD`)と `Index.md`**: §3.2 の「`.md` で終わる」と §3.1 の予約ファイル名の、大文字小文字の扱いは明記されていません。§6 の「パスは大文字小文字を区別する」から推測はできますが、2 つの文からの推論になるので問いません。
- **脚注と `sources[].id` の対応(§5.1)**: 「脚注のラベルが結合キー」は、コンシューマが何を結果として返すかが規定されていないので問いません。

## 要件の対応表

「強さ」は仕様の要件の強さです。「(導出)」は、MUST の要件の帰結としてスイートが問うものです。

### §3 バンドルの構造

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §3 | 配布の形(git、tarball、サブディレクトリ) | MAY | テストしない(配布方法はスイートの範囲外) |
| §3.1 | コンシューマは `index.md`、`log.md` を、どんな frontmatter があっても概念として扱わない | MUST | `§3.1/reserved-files-are-not-concepts`、`§3.1/conformant-root-index-with-type-is-not-a-concept`、`§3.1/nonconformant-reserved-files-with-type-are-not-concepts-if-read`(`Read` のエラーも許す)、`§3.1/links-in-log-md-and-links-to-log-md-are-not-edges` |
| §3.1 | プロデューサは予約ファイル名を概念に使わない | MUST | `matrix:create-concept`(予約ファイル名 8 種を 3 つのバンドルで。対照として通常の概念 8 種。どちらも既存の予約ファイルを壊さないことを共通の不変条件で確かめる) |
| §3.2 規則 1 | `.md`、予約でない、空でない `type` を持つ frontmatter がある ⇒ 概念。概念 ID は `.md` を除いたパス | MUST(導出) | `§3.2/concept-ids-are-bundle-paths-without-md`、`matrix:concept-id` |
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
| §4 | 概念は UTF-8 の Markdown ファイル | 定義 | 層 D の共通の不変条件(`matrix:set-field`、`matrix:create-concept`、`matrix:regenerate-index` で書いたすべてのファイル) |
| §4 | ファイルはちょうど `---` の行で始まる | MUST | `§4/file-must-start-with-an-exact-delimiter-line`、層 D の共通の不変条件 |
| §4 | ブロックは次のちょうど `---` の行で終わる | MUST | `§4/block-ends-at-the-next-exact-delimiter-line` |
| §4 | frontmatter は YAML 1.2 core schema のマッピングとして解釈できる | MUST | `§4/frontmatter-with-yaml-syntax-error`、`§4/frontmatter-that-is-a-sequence`、`§4/frontmatter-that-is-a-scalar`、`§4/yaml-1.2-core-schema-on-off-yes-no-are-strings`、`§4/yaml-1.2-core-schema-integers`、`matrix:yaml-form`(正しい書き方がどの階層でも適合し、読めること)、`matrix:violation-location`(違反がどの階層にあっても不適合)、層 D の共通の不変条件(プロデューサの出力が 1 つのドキュメントのマッピングであること) |
| §4 | プロデューサは重複キーを書かない | MUST | 層 D の共通の不変条件(キーの同一性はタグを踏まえた値で判定する。`"description"` と `description`、`!!str x` と `x` は同じキー。`matrix:set-field` は既存のキー、引用符付き・タグ付きで書かれた既存のキー、新しいキーを設定する) |
| §4 | コンシューマは重複キーのある frontmatter を拒否してよい | MAY | テストしない(MAY。重複キーのあるバンドルの適合の合否も、拒否してよいことと矛盾しないよう問わない) |
| §4 | 数値や真偽値に見える値を引用符で囲む | SHOULD | `matrix:set-field` の `§4/quote-values-that-look-like-numbers-or-booleans/<入力>`(引用符の付いたスカラーで、値が渡した文字列のまま) |
| §4 | 独自の YAML タグを使わない | SHOULD | テストしない(`Producer` の操作は文字列の値を設定するだけで、タグを書く余地がほとんどない。入力にある独自タグの値は、意味として保たれていることを MUST の共通の不変条件で問う) |
| §4 | 既存ファイルを変えるとき、変えていない値を再シリアライズしない | SHOULD | `matrix:set-field` の `§4/do-not-reserialize-unchanged-values/<入力>` |
| §4 | 入力の CRLF の改行、BOM、閉じの `---` がない、空の frontmatter | — | テストしない(コンシューマ側の扱いが明記されていない。プロデューサの出力を読むスイートの補助は LF と CRLF の両方を受け入れる) |
| §4.1 | `type` が必須。コンシューマは未知の `type` を受け入れる | MUST | `§4.1/unknown-type-is-accepted`、`§11.2/empty-or-null-type-is-absent`、`matrix:value-shape`(`type` の欠落の形 5 種) |
| §4.1 | `type` だけの概念は完全に適合する | MUST(導出) | `§11.1/minimal-concept-with-only-type` |
| §4.1 | `tags` は短い文字列の YAML リスト | 定義 | `§4.1/tags-list` |
| §4.1 | `title` がなければファイル名から作ってよい | MAY | テストしない(MAY) |
| §4.1 | コンシューマはどの階層の未知のキーも拒否しない | MUST | `§4.1/unknown-keys-at-any-level-are-not-rejected`、`§4.1/extension-keys-inside-generated-and-verified-are-accepted`、`§11.1/unknown-type-keys-status-and-broken-links-stay-conformant`、`§11.2/unknown-keys-fixture-stays-conformant`、`matrix:extension-key`(定義された 9 つのマッピングで、拡張キーがあっても値が読める)(読んだ後に捨てる実装は区別できない) |
| §4.1 | 既存ファイルを変えるプロデューサは、知らないキーを保つ | MUST | 層 D の共通の不変条件(すべての階層の拡張キーを、意味として比べる。`matrix:set-field` の入力はすべてのマッピングに拡張キーを持つ) |
| §4.1 | 自分のキーは `x-<producer>-<name>` と名付ける | SHOULD | テストしない(検証不能。どのキーがそのプロデューサ自身のものかを外から判定できない) |
| §4.2 | 本文は CommonMark(GFM の表と脚注) | 定義 | `§4.2/link-syntax-in-code-is-not-a-link`、`matrix:markdown-context`(リンクになる文脈とならない文脈)、`matrix:heading` |
| §4.2 | ほかの拡張に頼らない。主張の出典は脚注で示し、本文に引用の一覧を書かない | SHOULD / 指針 | テストしない(検証不能。本文の書き方の指針) |

### §5 来歴、信頼、ライフサイクル

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §5 | タイムスタンプは RFC 3339 の date-time(オフセット付き)か full-date だけ。日付だけの値は UTC のその日の始まり | MUST(導出) | `§5/offsets-are-compared-as-instants`、`§5/date-only-generated-at-is-start-of-day-utc`、`§5/date-only-verified-at-is-start-of-day-utc`、`matrix:trust`、`§5/fractional-seconds-are-compared`、`§5.3/human-event-with-invalid-at-does-not-give-human-reviewed`、`§5.5/date-time-without-offset-is-not-fresh`、`§5.5/unparseable-stale-after-is-not-fresh`、`§5.1/last-modified-is-a-timestamp`、`matrix:timestamp`(6 つのキー × 有効な書き方 19、不正な値 19) |
| §5 | 引用符付きの文字列と YAML ネイティブのタイムスタンプを受け入れる。ネイティブの日付は UTC のその日の始まり | MUST | `§5/yaml-native-timestamps-are-accepted`、`§5/yaml-native-date-is-start-of-day-utc`、`§5/yaml-native-verified-at-before-generated-at-is-not-current`、`§5.5/yaml-native-date/fresh-just-before`、`§5.5/yaml-native-date/stale-at-boundary`、`§5.5/yaml-native-date-time/fresh-just-before`、`§5.5/yaml-native-date-time/stale-at-boundary`、`§5.5/yaml-native-date-time-without-offset-is-not-fresh`、`matrix:timestamp` |
| §5 | `generated.at`、`verified[].at` には date-time の形を使う | SHOULD | テストしない(`Producer` はこれらを書かない) |
| §5 | 空白で区切った date-time、小文字の `t` / `z` | — | テストしない(RFC 3339 自体が許容の余地を残している) |
| §5、§5.1 | `sources[].last_modified`、`usage_window` のタイムスタンプ | MUST(導出) | `§5.1/last-modified-is-a-timestamp`、`§5.1/entry-usage-window-applies-to-that-entry-only`、`AppendixA/parameters-and-sources` |
| §5.1 | `sources` のエントリは `resource` が必須 | MUST | `§11.2/sources-entry-without-resource-is-ignored`、`§11.2/sources-entry-without-resource-is-warned`、`matrix:required-key` |
| §5.1 | `resource` はスコープ記述子でもよい | 定義 | `§5.1/scope-descriptor-resource-is-accepted`、`§6.4/path-fields-that-resolve-to-concepts-are-edges` |
| §5.1 | 本文が出典を引くときは `id` を持つ。脚注のラベルが `sources[].id` | SHOULD / 指針 | テストしない(検証不能。脚注との対応をコンシューマが何として返すかが規定されていない) |
| §5.1 | `usage_window` はトップレベルに 1 回書き、各 `usage_count` に効く。エントリ自身の `usage_window` はそのエントリにだけ効く | 定義 | `§5.1/entry-usage-window-applies-to-that-entry-only`、`§4/yaml-1.2-core-schema-integers`、`AppendixA/parameters-and-sources` |
| §5.1 | 信頼性のシグナルの読み方。来歴を再帰的にたどってよい | SHOULD / MAY | テストしない(解釈と表示の指針で、決定論的な結果が規定されていない) |
| §5.2 | `generated.by` が必須 | MUST | テストしない(`generated` に §11.2 規則 3 を適用するか、適用したとき `generated` がないことになり事象が current になるのかがあいまい。「作らないセル」を参照) |
| §5.2 | `generated.at` は意味のある変更のときだけ更新する | 指針 | テストしない(検証不能) |
| §5.2 | `verified` の事象は `by` と `at` が必須。どちらかがない事象は無視する | MUST | `§5.2/event-without-at-is-ignored`、`§5.2/event-without-by-is-ignored`、`§11.2/verified-event-without-at-is-warned`、`matrix:required-key` |
| §5.2 | ダッシュのない 1 つのマッピングは要素 1 つのリスト | MUST | `§5.2/bare-mapping-verified-is-a-list-of-one` |
| §5.3 | current の定義(`at` >= `generated.at`、または `generated` がない)。ティアは current の事象だけから計算する | MUST | `§5.3/events-are-current-when-generated-is-absent`、`§5.3/event-equal-to-generated-at-is-current`、`§5.3/event-before-generated-at-is-not-current`、`matrix:trust`(事象 1 つずつと、順序つきの組)、`matrix:timestamp`(`generated.at` と `verified[].at` の境界) |
| §5.3 | 3 つのティア | MUST | `§5.3/no-events-gives-unverified`、`§5.3/current-human-event-gives-human-reviewed`、`§5.3/only-non-human-current-events-give-machine-confirmed`、`§5.3/any-current-human-event-gives-human-reviewed` |
| §5.3 | 古い事象を「最後の変更の前に確認済み」と示してよい | MAY | テストしない(MAY) |
| §5.3 | 信頼の frontmatter がない概念を拒否しない | MUST | `§11.2/missing-optional-families-are-not-rejected` |
| §5.4 | `status` がなければ `stable`。語彙外の値は `stable` ではない。生の値を示す | MUST / SHOULD | `§5.4/absent-status-is-stable`、`§11.2/empty-or-null-status-is-stable`、`§5.4/defined-status-values-are-kept`、`§5.4/unknown-status-is-kept-and-is-not-stable`、`matrix:value-shape`(`status` の値の同値類 18) |
| §5.4 | 現在の知識に絞るとき、語彙外の `status` の概念を除く | MUST | `§5.4/current-knowledge-excludes-unknown-status`、`matrix:current-knowledge`(リスト・マッピングの `status` を含む同値類 18 × `superseded_by` の有無)(層 B2) |
| §5.4 | `deprecated` は現在ではない。`stable`(欠落を含む)は現在 | 定義 | `§5.4/current-knowledge-excludes-deprecated`、`§5.4/current-knowledge-includes-stable-and-absent-status`(層 B2) |
| §5.4 | `superseded_by` はパス | MUST(解決) | `§5.4/superseded-by-relative-path-points-to-the-replacement`、`§5.4/superseded-by-root-path-points-to-the-replacement`、`§6.2/resource-superseded-by-and-sources-resolve-relative-paths`、`§6.2/resource-superseded-by-and-sources-resolve-root-paths` |
| §5.4 | 現在の知識に絞るときは `superseded_by` をたどり、置き換え先を示す | SHOULD | テストしない(置き換え先が元々結果に含まれるかと区別できない) |
| §5.4 | `superseded_by` は `status: deprecated` のときだけ意味を持つ | — | テストしない(deprecated でない概念の `superseded_by` を辺に含めるかがあいまい) |
| §5.4 | `draft` を「現在の知識」に含めるか | — | テストしない(仕様が定めていない) |
| §5.5 | `stale_after` がなければ fresh | SHOULD(§11.2 から導出) | `§5.5/absent-stale-after-is-fresh` |
| §5.5 | `now >= stale_after` で stale | MUST(導出) | `§5.5/stale-after-is-fresh-well-before`、`§5.5/stale-after-is-stale-after-boundary`、`§5.5/date-time/fresh-just-before`、`§5.5/date-time/stale-at-boundary`、`§5.5/date-time-with-offset/fresh-just-before`、`§5.5/date-time-with-offset/stale-at-boundary`、`§5.5/date-only/fresh-just-before`、`§5.5/date-only/stale-at-boundary`、`§5.5/fractional-seconds/fresh-just-before`、`§5.5/fractional-seconds/stale-at-boundary`、`matrix:timestamp`(`stale_after` の境界) |
| §5.5 | 空や null の `stale_after` は欠落と同じ | MUST | `§5.5/empty-or-null-stale-after-is-absent`(欠落した概念と同じ `Fresh` になること)、`matrix:value-shape` |
| §5.5 | 解釈できない `stale_after` を fresh にしない | MUST | `§5.5/unparseable-stale-after-is-not-fresh`、`§5.5/date-time-without-offset-is-not-fresh`、`§5.5/yaml-native-date-time-without-offset-is-not-fresh` |
| §5.5 | 解釈できない値を malformed と示す | SHOULD | `§5.5/malformed-stale-after-is-shown-as-malformed` |
| §5.5 | 日付がわからなければ `stale_after` を書かない | 指針 | テストしない(検証不能) |

### §6 リンクとパス

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §6 規則 1 | URI スキームを持つ値は絶対 URL | MUST(導出) | `matrix:resolve`(起点 × URI スキーム 8)、`matrix:path-field`(経路 × URI スキーム) |
| §6 規則 2、3 | `/` で始まる値はバンドルルートから、ほかはファイルのディレクトリから解決する。両方の形を解決する | MUST | `§6/resolve/dot-relative-path`、`§6/resolve/parent-relative-path`、`§6/resolve/dot-segments-are-normalized`、`§6/resolve/root-relative-path-from-the-root`、`§6/resolve/relative-path-from-the-root`、`§6/relative-link-resolves-from-the-file-directory`、`§6/root-relative-link-resolves-from-the-bundle-root` |
| §6 | バンドルルートの外に解決される値は external。ローカルから読まない | MUST | `§6/resolve/above-the-root-is-external`、`§6/resolve/above-the-root-from-the-root-is-external`、`§6/computation-file-outside-the-root-is-not-read`、`§6.1/links-to-non-concepts-urls-broken-and-external-targets-are-not-edges` |
| §6 | 値は URI 参照。空白などは percent-encoding する | MUST | コンシューマ側: `§6/percent-encoded-target-is-decoded`、`§6/percent-encoded-path-fields-are-decoded`、`matrix:path-field`。プロデューサ側: 層 D の共通の不変条件(書いたリンクの destination と 5 つのパスフィールドが URI 参照の構文に合い、`#`、`?`、`%`、空白を含むファイル名をそのまま指さない。`matrix:regenerate-index`、`matrix:create-concept` のバンドルは `100%.md`、`a%20b.md`、`c++.md`、`what?.md`、`#` を含む名前を持つ) |
| §6 | パスは大文字小文字を区別する | MUST(導出) | `§6/resolve/case-is-preserved`、`§6/paths-are-case-sensitive`、`§10.3/computation-file-path-is-case-sensitive` |
| §6 | 大文字小文字だけが違う 2 つのパスを作らない | SHOULD | テストしない(`Producer` に渡す ID は呼び出し側が決める) |
| §6.1 | `#fragment` を除いて解決した先が概念ならリンクは概念を指す | MUST(導出) | `§6.1/fragment-is-ignored-when-resolving` |
| §6.1 | 資産、ディレクトリ、概念でないファイルへのリンクは正しいが、概念を指さない | MUST(導出) | `§6.1/links-to-non-concepts-urls-broken-and-external-targets-are-not-edges` |
| §6.1 | `[text](target)` と参照スタイルだけがリンク。ウィキリンクと画像はリンクではない | MUST(導出) | `§6.1/reference-style-links-are-links`、`§6.1/wikilinks-are-not-links`、`§6.1/images-are-not-links`、`matrix:markdown-context` |
| §6.1 | 壊れたリンクを受け入れる | MUST | `§11.2/broken-links-are-not-rejected`、`§6.1/links-to-non-concepts-urls-broken-and-external-targets-are-not-edges` |
| §6.2 | パスフィールドは §6 で解決する。両方の形を解決する | MUST | `§6.4/path-fields-that-resolve-to-concepts-are-edges`、`§6.2/resource-superseded-by-and-sources-resolve-relative-paths`、`§6.2/resource-superseded-by-and-sources-resolve-root-paths`、`§6.2/computation-executor-and-attester-resolve-relative-paths`、`§6.2/computation-executor-and-attester-resolve-root-paths`、`§6.2/relative-path-prefers-the-file-directory-over-the-root`、`§10.3/computation-field-with-relative-path`、`§10.3/computation-field-with-root-path`、`matrix:path-field`(6 つのパスフィールドとリンク × 起点 × 名前の類 × 後ろ × 版 × 位置)、`matrix:resolve`、`matrix:graph-channel` |
| §6.2、§12.1 | `okf_version` 0.3 のバンドルでは、解決できない相対パスをバンドルルートから試さない | MUST(導出) | `§6.2/v0.3-relative-path-does-not-fall-back-to-the-root` |
| §6.2 | v0.2 以前のバンドルでは、解決できない相対パスをバンドルルートから試してよい | MAY | テストしない(MAY。パスフィールドを使うほかのフィクスチャは `okf_version: "0.3"` を宣言した) |
| §6.3 | `references/` の慣習 | 慣習 | テストしない(要件ではない) |
| §6.4 | 概念から概念へのリンクと、概念に解決されるパスフィールドが辺 | 定義 | `§6.4/only-concepts-have-outgoing-edges`、`§6.4/path-fields-that-resolve-to-concepts-are-edges`、`§6.4/whole-bundle-graph`、`§6.4/links-fixture-concept-set`、`AppendixA/bundle-graph`、層 B の全ケースでの辺の両端の検査 |

### §7〜§10

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §7 | 未知のスキームを受け入れ、非 human として扱う。`team:` は machine-confirmed | MUST | `§7/team-actor-is-not-human`、`§7/unknown-scheme-is-accepted-as-non-human`、`§7/producer-version-actor-is-not-human`、`§7/unknown-schemes-in-generated-by-and-sources-author-are-accepted`、`§7/human-lookalike-scheme-is-not-human`、`matrix:actor`(3 つの欄 × 不透明な id と human でないアクター) |
| §7 | 人が書いた・確認した内容には `human:` を使う | MUST | テストしない(検証不能) |
| §8 | サブディレクトリの `index.md` は frontmatter を持たない | MUST(導出) | `§8/subdirectory-index-with-frontmatter`、`matrix:violation-location`、層 D の共通の不変条件 |
| §8 | バンドルルートの `index.md` は frontmatter を持ってよい | MAY | `§8/root-index-with-bundle-metadata-and-extension-keys` |
| §8 | 本文はセクションと見出しとエントリ。エントリは概念の `description` を含める | 例示 / SHOULD | テストしない(形式は例示が中心。どのエントリを載せるかも規定されていない) |
| §8 | `index.md` を自動生成してよい。ない場合にコンシューマが作ってよい | MAY | テストしない(MAY) |
| §8.1 | バンドルルートの `index.md` の frontmatter は YAML のマッピング | MUST(導出) | `§8.1/root-index-with-invalid-yaml`、`§8.1/root-index-frontmatter-that-is-not-a-mapping`、`matrix:violation-location`、`matrix:declared-version` |
| §8.1 | `index.md` を作り直すプロデューサは、バンドルルートの frontmatter を保つ | MUST | `matrix:regenerate-index`(共通の不変条件で、既存のすべてのキーと値が意味として残っていることを確かめる。キーの追加は許す。`okf_version` のないルートの `index.md` のバンドルを含む) |
| §8.1 | 各バンドルに `okf_version` を持つバンドルルートの `index.md` を置く。`okf_version` は引用符付きの文字列 | SHOULD | `matrix:regenerate-index` の `§8.1/new-root-index-declares-okf-version/<バンドル>`(値が引用符付きの `"0.3"`) |
| §8.1 | `license` は SPDX 式かパス | 定義 | テストしない(SPDX 式の検証はスイートの範囲外) |
| §9 | `log.md` は frontmatter を持たない | MUST(導出) | `§9/root-log-with-frontmatter`、`§9/subdirectory-log-with-frontmatter`、`matrix:violation-location`、層 D の共通の不変条件 |
| §9 | 日付見出しは `YYYY-MM-DD` | MUST | `§9/log-with-iso-date-headings`、`§9/log-date-heading-with-slashes`、`§9/log-date-heading-in-day-month-year-order`、`§9/log-date-heading-without-zero-padding`、`matrix:log-date`(ATX のすべてのレベルと Setext)、層 D の共通の不変条件 |
| §9 | 新しい日付が先 | 形式の定義 | `§9/log-dates-not-newest-first`、`§9/subdirectory-log-dates-not-newest-first`(はっきり YYYY-MM-DD の見出しどうしの順だけを見る)、`matrix:log-date`、層 D の共通の不変条件 |
| §9 | 存在しない日付(`2026-02-30`)、同じ日付の見出しの重複 | — | テストしない(形は YYYY-MM-DD で、不適合とまでは言えない。重複は「日付でまとめる」の読み方があいまい) |
| §9 | リストや引用の中の見出し | — | テストしない(`log.md` のトップレベルの見出しだけを日付見出しとみなす) |
| §9 | 先頭の太字の語 | 慣習 | テストしない(要件ではない) |
| §10.1 | 計算は `type: Attested Computation` の独立した概念 | 定義 | `§10.1/a-non-computation-concept-is-not-attestable` |
| §10.2 | `runtime` か `attester` がなければ attested と表示しない | MUST | `§10.2/no-runtime-is-not-attestable`、`§10.2/no-attester-is-not-attestable`、`§10.2/computation-with-runtime-and-attester-is-attestable`(静的な契約がそろっていること。実行の成功ではない)、`matrix:value-shape`(`runtime`、`attester` の欠落の形) |
| §10.2 | `runtime` の値と、runtime に固有の `parameters` の型 | 定義 | `§10.2/unknown-runtime-and-runtime-specific-parameter-types-are-kept`、`matrix:value-shape`(`Concept.Runtime`) |
| §10.2 | `parameters` のエントリは `name` と `type` が必須。`required` の既定値は `false` | MUST | `§10.2/parameters-entries-without-name-or-type-are-ignored`、`§11.2/parameters-entry-without-type-is-warned`、`matrix:required-key` |
| §10.2 | `executor.receipt` で、receipt が持つフィールドを宣言する | 定義 | `matrix:value-shape`(`Concept.Receipt`。宣言したフィールド名の集合と、欠落の形)。receipt そのものの形は実行時のものなので問わない |
| §10.3 規則 1 | `computation` があれば、それが指すファイルが computation | MUST | `§10.3/computation-field-with-relative-path`、`§10.3/computation-field-with-root-path`、`§10.3/computation-field-wins-over-inline-block` |
| §10.3 規則 2 | なければ、任意のレベルの ATX 見出し `Computation` のセクションの最初のフェンスドコードブロック。セクションは同じか上のレベルの次の見出しで終わる | MUST | `§10.3/inline-computation-is-the-fenced-block-in-the-computation-section`、`§10.3/computation-heading-at-any-atx-level`、`§10.3/section-continues-under-a-lower-level-heading`、`§10.3/section-ends-at-a-heading-of-the-same-level`、`§10.3/section-ends-at-a-heading-of-a-higher-level`、`§10.3/code-before-the-section-is-not-used`、`§10.3/first-fenced-block-in-the-section-is-used`、`§10.3/indented-code-block-is-not-a-fenced-block`、`§10.3/tilde-fence-is-a-fenced-block`、`§10.3/atx-heading-with-closing-sequence`、`§10.3/other-heading-text-is-not-the-computation-section`、`matrix:heading`(レベル 1〜6 × 書き方 × フェンスの種類と、次の見出し(ATX 1〜6、Setext 1・2)の組)、`matrix:computation-content` |
| §10.3 規則 3 | コードブロックがない、ファイルがない ⇒ missing。attest できない | MUST | `§10.3/missing-computation-file-is-missing-without-fallback`、`§10.3/section-ends-at-a-heading-of-the-same-level`、`§10.3/indented-code-block-is-not-a-fenced-block` |
| §10.3 | Setext 見出しの `Computation`、見出しの大文字小文字、`computation` が URL の場合 | — | テストしない(仕様が明記していない。Setext の見出しは「次の見出し」としてセクションを終えることだけを `matrix:heading` で問う) |
| §10.3 | `Computation` セクションにはフェンスドコードブロックをちょうど 1 つ置く | SHOULD | テストしない(プロデューサの書き方。誰が警告するかが規定されていない) |
| §10.3 | エージェントは計算を書き換えない。attester は束縛し直して比べる | MUST | テストしない(実行時の要件で、バンドルの読み書きの範囲外) |
| §10.5 | 失敗した attestation を示す | SHOULD | テストしない(実行時の要件) |

### §11、§12、付録

| 節 | 要件の要約 | 強さ | テストケース / テストしない理由 |
| :-- | :-- | :-- | :-- |
| §11.1 | 各 `.md` の frontmatter が YAML のマッピング。予約ファイルが §8・§9 に合う。それ以外の理由で不適合にならない | MUST(定義) | `§11.1/minimal-concept-with-only-type`、`§11.1/appendix-a-bundle`、`§11.1/discovery-bundle-with-non-concepts`、`§11.1/non-concept-md-files-do-not-affect-conformance`、`§11.1/unknown-type-keys-status-and-broken-links-stay-conformant`、`§11.1/empty-bundle-without-index`、`§11.1/non-concept-md-with-invalid-frontmatter`、`§11.1/bundle-with-several-invalid-files`、`matrix:violation-location`、`matrix:yaml-form`、`matrix:matrix-inputs` |
| §11.2 規則 1 | null、空文字列、空リストは欠落と同じ | MUST | `matrix:value-shape`(フィールド × 欠落の形 5 種)、`matrix:required-key`、`§11.2/empty-or-null-type-is-absent`、`§11.2/null-empty-string-and-empty-list-tags-are-absent`、`§11.2/null-sources-is-absent`、`§11.2/null-empty-string-and-empty-list-verified-are-absent`、`§11.2/empty-or-null-status-is-stable`、`§11.2/empty-computation-field-is-absent`、`§5.5/empty-or-null-stale-after-is-absent` |
| §11.2 規則 2 | リストのフィールドは 1 つの値を要素 1 つのリストとして受け入れる。スカラーの `tags` をカンマで分けない | MUST | `§11.2/scalar-tags-is-one-tag-not-split-at-commas`、`§11.2/bare-mapping-sources-is-a-list-of-one`、`§5.2/bare-mapping-verified-is-a-list-of-one`、`§11.2/bare-mapping-parameters-is-a-list-of-one`、`matrix:value-shape`(4 つのリストのフィールドの 1 つの値)、`matrix:path-field`(`sources` の 1 つのマッピング) |
| §11.2 規則 3 | REQUIRED のキーがないエントリは無視し、警告する | MUST(無視)/ SHOULD(警告) | `§11.2/sources-entry-without-resource-is-ignored`、`§5.2/event-without-at-is-ignored`、`§10.2/parameters-entries-without-name-or-type-are-ignored`、`§11.2/verified-event-without-at-is-warned`、`§11.2/sources-entry-without-resource-is-warned`、`§11.2/parameters-entry-without-type-is-warned`、`matrix:required-key`(5 つのキー × 欠落の形 × 位置)、`matrix:warning`、`matrix:trust` |
| §11.2 規則 4 | 語彙外の値を保つ。警告してよい | MUST / MAY | `§5.4/unknown-status-is-kept-and-is-not-stable`(警告は MAY なのでテストしない) |
| §11.2 | どの場合もバンドルは適合のまま | MUST | `§11.1/unknown-type-keys-status-and-broken-links-stay-conformant`、`§11.2/warnings-do-not-make-the-bundle-non-conformant`、`§11.2/trust-fixture-stays-conformant`、`§11.2/lifecycle-fixture-stays-conformant`、`§11.2/values-fixture-stays-conformant`、`§11.2/attestation-fixture-stays-conformant`、`§11.2/unknown-keys-fixture-stays-conformant`、`§11.2/links-fixture-stays-conformant`、`matrix:matrix-inputs`(すべて層 A) |
| §11.2 | 拒否してはならない 5 項目(省略可能なフィールドの欠落、未知の `type`、未知の拡張キー、壊れたリンク、`index.md` の欠落) | MUST | `§11.2/missing-optional-families-are-not-rejected`、`§4.1/unknown-type-is-accepted`、`§4.1/unknown-keys-at-any-level-are-not-rejected`、`§11.2/broken-links-are-not-rejected`、`§11.2/missing-index-md-is-not-rejected` |
| §11.2 | 鮮度は `stale_after` だけで計算する | SHOULD | `§11.2/staleness-is-calculated-only-from-stale-after`(`generated.at` が古い概念も、`stale_after` のない概念と同じ `Fresh`)、`§5.5/absent-stale-after-is-fresh` |
| §12 | 知らない `okf_version` でも拒否せず、できるだけ読む | SHOULD | `§12/unknown-okf-version-is-not-refused`、`§12/unknown-okf-version-stays-conformant`(層 A) |
| §12.1 | v0.2 以前のバンドルのフォールバック(付録 B の v0.1 のフォールバックを含む) | MAY | テストしない(MAY) |
| §12、§13 | 版の付け方、変更点の一覧 | — | テストしない(仕様書自体の規則) |
| 付録 A | 付録のバンドルと期待結果の表(2026-06-15 以降 2026-12-31 より前に読む) | 例示(ゴールデン) | `AppendixA/concepts`、`AppendixA/bundle-graph`、`AppendixA/table-at-2026-06-15T00:00:00Z`、`AppendixA/table-at-2026-09-01T00:00:00Z`、`AppendixA/table-at-2026-12-30T23:59:59Z`、`AppendixA/before-the-table-period-profit-is-fresh`、`AppendixA/after-the-table-period-everything-is-stale`、`AppendixA/computations`、`AppendixA/parameters-and-sources` |
