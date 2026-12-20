package okfconformance

import (
	"testing"
	"time"
)

// consumerCase は層 B のケース 1 件。
type consumerCase struct {
	id     string // "§<節>/<名前>" または "AppendixA/<名前>"
	level  Level
	fx     fixture
	now    time.Time // ゼロなら defaultNow
	expect []expectation
	// matrix は行列から作ったケースなら行列の名前(matrix_consumer.go)。手で書いたケースは ""。
	matrix string
	// readErrorAllowed は、Read がエラーを返してもよいケース(不適合なバンドルを渡すケース)。
	// エラーなら期待を確かめずに合格にする。読めた場合だけ期待を確かめる。
	readErrorAllowed bool
}

// resolveCase は §6 の解決規則のケース 1 件(Consumer.Resolve を使う)。
type resolveCase struct {
	id   string
	from string
	ref  string
	want Resolution
	// matrix は行列から作ったケースなら行列の名前。
	matrix string
}

// defaultNow は now を問わないケースで使う固定の現在時刻。
// 付録 A の表の条件(2026-06-15 以降、2026-12-31 より前)も満たす。
var defaultNow = mustTime("2026-09-01T00:00:00Z")

// 組み立て済みのフィクスチャ。
var (
	conceptOnly = "---\ntype: Reference\n---\n"

	linksFixture = fixture{
		dir:     "links",
		outside: map[string]string{"outside.md": conceptOnly},
	}
	attestationFixture = fixture{
		dir:     "attestation",
		outside: map[string]string{"outside.sql": "SELECT 'outside'\n"},
		files: map[string]string{
			".hidden/query.sql":   "SELECT 'dot-dir'\n",
			"calc/lib/.query.sql": "SELECT 'dot-file'\n",
		},
	}
	attestationSymlinkFixture = fixture{
		dir:      "attestation",
		outside:  map[string]string{"outside.sql": "SELECT 'outside'\n", "outside-dir/query.sql": "SELECT 'outside-dir'\n"},
		symlinks: map[string]string{"calc/lib/link.sql": "../../../outside.sql", "linked-dir": "../outside-dir"},
	}
)

// 付録 A の概念 ID。
const (
	aIncome  = "metrics/income-statement"
	aRevenue = "computations/revenue"
	aProfit  = "computations/profit"
)

// appendixTable は付録 A の期待結果の表を、指定の now で確かめる期待の並び。
// fresh は 3 つの概念の鮮度(表の行の順)。
func appendixTable(incomeFresh, revenueFresh, profitFresh bool) []expectation {
	return []expectation{
		tierIs{aIncome, HumanReviewed},
		tierIs{aRevenue, HumanReviewed},
		tierIs{aProfit, MachineConfirmed},
		freshIs{aIncome, incomeFresh},
		freshIs{aRevenue, revenueFresh},
		freshIs{aProfit, profitFresh},
		attestableIs{aIncome, false},
		attestableIs{aRevenue, true},
		attestableIs{aProfit, true},
	}
}

// freshAround は stale_after がちょうど boundary の概念について、
// 境界の直前は fresh、境界ちょうどは stale であることを確かめる 2 件のケースを作る。
func freshAround(idPrefix, concept, before, boundary string) []consumerCase {
	return []consumerCase{
		{id: idPrefix + "/fresh-just-before", level: Must, fx: fixture{dir: "lifecycle"}, now: mustTime(before),
			expect: []expectation{freshIs{concept, true}}},
		{id: idPrefix + "/stale-at-boundary", level: Must, fx: fixture{dir: "lifecycle"}, now: mustTime(boundary),
			expect: []expectation{freshIs{concept, false}}},
	}
}

var discoveryConcepts = conceptSet{
	"concept", "sub/nested", "sub/deeper/leaf", "unknown-type", "body-hr", "indented-delim",
}

// consumerCases は層 B のケースの表。
var consumerCases = concat(
	matrixCases(),
	// §3.1、§3.2 概念の判定
	[]consumerCase{
		{id: "§3.2/concept-ids-are-bundle-paths-without-md", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{discoveryConcepts}},
		{id: "§3.1/reserved-files-are-not-concepts", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{notConcepts{"index", "log", "sub/index", "sub/log"}}},
		{id: "§3.1/conformant-root-index-with-type-is-not-a-concept", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{notConcepts{"index"}}},
		{id: "§3.1/nonconformant-reserved-files-with-type-are-not-concepts-if-read", level: Must, fx: fixture{dir: "reserved-with-type"},
			readErrorAllowed: true,
			expect:           []expectation{conceptSet{"concept"}}},
		{id: "§3.2/md-without-frontmatter-is-not-a-concept", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{notConcepts{"README"}}},
		{id: "§3.2/md-without-type-is-not-a-concept", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{notConcepts{"notype"}}},
		{id: "§11.2/empty-or-null-type-is-absent", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{notConcepts{"emptytype", "nulltype"}}},
		{id: "§3.2/non-md-files-are-assets", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{notConcepts{"asset", "asset.txt", "concept.markdown"}}},
		{id: "§3.2/dot-files-and-dot-directories-are-not-part-of-the-bundle", level: Must, fx: fixture{
			files: map[string]string{
				"visible.md":        conceptOnly,
				".hidden.md":        conceptOnly,
				".drafts/draft.md":  conceptOnly,
				"sub/.wip/wip.md":   conceptOnly,
				"sub/.github/ci.md": conceptOnly,
			},
		}, expect: []expectation{conceptSet{"visible"}}},
		{id: "§3.2/symlinks-out-of-the-root-are-not-followed", level: Must, fx: fixture{
			files:    map[string]string{"real.md": conceptOnly},
			outside:  map[string]string{"outside/secret.md": conceptOnly, "outside-dir/z.md": conceptOnly},
			symlinks: map[string]string{"linked.md": "../outside/secret.md", "linked-dir": "../outside-dir"},
		}, expect: []expectation{conceptSet{"real"}}},
		{id: "§3.2/files-above-the-root-are-not-read", level: Must, fx: fixture{
			files:   map[string]string{"real.md": conceptOnly},
			outside: map[string]string{"stray.md": conceptOnly, "other/also.md": conceptOnly},
		}, expect: []expectation{conceptSet{"real"}}},
	},

	// §4、§4.1 frontmatter
	[]consumerCase{
		{id: "§4/file-must-start-with-an-exact-delimiter-line", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{notConcepts{"leading-blank", "trailing-space"}}},
		{id: "§4/block-ends-at-the-next-exact-delimiter-line", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{typeIs{"indented-delim", "Reference"}, typeIs{"body-hr", "Reference"}}},
		{id: "§4/yaml-1.2-core-schema-on-off-yes-no-are-strings", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{tagsAre{"tags-core-schema", []string{"on", "off", "yes", "no"}}}},
		{id: "§4.1/unknown-type-is-accepted", level: Must, fx: fixture{dir: "discovery"},
			expect: []expectation{typeIs{"unknown-type", "Some Novel Type"}}},
		{id: "§4.1/unknown-keys-at-any-level-are-not-rejected", level: Must, fx: fixture{dir: "unknown-keys"},
			expect: []expectation{
				conceptSet{"revenue"},
				typeIs{"revenue", "Attested Computation"},
				tagsAre{"revenue", []string{"finance"}},
				tierIs{"revenue", HumanReviewed},
				freshIs{"revenue", true},
				attestableIs{"revenue", true},
				paramsAre{"revenue", []Parameter{{Name: "year", Type: "integer", Required: true}}},
				sourcesAre{"revenue", []Source{{ID: "rev-policy", Resource: "https://wiki.acme/finance/revenue-recognition"}}},
			}},
	},

	// §11.2 欠落・空・単一値・語彙外、拒否してはならない項目
	[]consumerCase{
		{id: "§4.1/tags-list", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{tagsAre{"tags-list", []string{"finance", "revenue"}}}},
		{id: "§11.2/scalar-tags-is-one-tag-not-split-at-commas", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{
				tagsAre{"tags-scalar", []string{"finance, revenue"}},
				tagsAre{"tags-quoted-scalar", []string{"finance"}},
			}},
		{id: "§11.2/null-empty-string-and-empty-list-tags-are-absent", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{
				tagsAre{"tags-null", nil},
				tagsAre{"tags-empty-string", nil},
				tagsAre{"tags-empty-list", nil},
			}},
		{id: "§11.2/bare-mapping-sources-is-a-list-of-one", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{sourcesAre{"sources-bare-mapping", []Source{{ID: "only", Resource: "https://example.com/only"}}}}},
		{id: "§11.2/sources-entry-without-resource-is-ignored", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{sourcesAre{"sources-missing-resource", []Source{
				{ID: "ok", Resource: "https://example.com/ok"},
				{Resource: "https://example.com/no-id"},
			}}}},
		{id: "§11.2/null-sources-is-absent", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{sourcesAre{"sources-null", nil}}},
		{id: "§5.1/scope-descriptor-resource-is-accepted", level: Must, fx: fixture{dir: "values"},
			expect: []expectation{sourcesAre{"sources-scope", []Source{{ID: "scope", Resource: "all queries in BigQuery project X", UsageCount: i64(5000)}}}}},
		{id: "§11.2/missing-optional-families-are-not-rejected", level: Must, fx: fixture{dir: "minimal"},
			expect: []expectation{
				conceptSet{"concept"},
				tierIs{"concept", Unverified},
				statusIs{"concept", "stable"},
				attestableIs{"concept", false},
				tagsAre{"concept", nil},
				sourcesAre{"concept", nil},
			}},
		{id: "§11.2/missing-index-md-is-not-rejected", level: Must, fx: fixture{dir: "minimal"},
			expect: []expectation{conceptSet{"concept"}}},
		{id: "§11.2/broken-links-are-not-rejected", level: Must, fx: fixture{
			files: map[string]string{"concept.md": conceptOnly + "\n[not written yet](missing/concept.md)\n"},
		}, expect: []expectation{conceptSet{"concept"}, edgesAre{}}},
		{id: "§12/unknown-okf-version-is-not-refused", level: Should, fx: fixture{dir: "future-version"},
			expect: []expectation{conceptSet{"concept"}, statusIs{"concept", "stable"}}},
	},

	// §5.2、§5.3、§7 信頼ティア
	[]consumerCase{
		{id: "§5.3/no-events-gives-unverified", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"no-trust", Unverified}, tierIs{"generated-only", Unverified}}},
		{id: "§5.3/events-are-current-when-generated-is-absent", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"human-no-generated", HumanReviewed}}},
		{id: "§5.3/current-human-event-gives-human-reviewed", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"human-after", HumanReviewed}}},
		{id: "§5.3/event-equal-to-generated-at-is-current", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"human-equal", HumanReviewed}}},
		{id: "§5.3/event-before-generated-at-is-not-current", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"human-before", Unverified}}},
		{id: "§5.3/only-non-human-current-events-give-machine-confirmed", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"human-before-process-after", MachineConfirmed}}},
		{id: "§5.3/any-current-human-event-gives-human-reviewed", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{
				tierIs{"process-before-human-after", HumanReviewed},
				tierIs{"human-current-process-later", HumanReviewed},
			}},
		{id: "§7/team-actor-is-not-human", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"team", MachineConfirmed}}},
		{id: "§7/unknown-scheme-is-accepted-as-non-human", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"unknown-scheme", MachineConfirmed}}},
		{id: "§7/producer-version-actor-is-not-human", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"agent-actor", MachineConfirmed}}},
		{id: "§5.2/event-without-at-is-ignored", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"missing-at", Unverified}, tierIs{"missing-at-plus-process", MachineConfirmed}}},
		{id: "§5.2/event-without-by-is-ignored", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"missing-by", Unverified}}},
		{id: "§5.2/bare-mapping-verified-is-a-list-of-one", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"bare-mapping", HumanReviewed}}},
		{id: "§11.2/null-empty-string-and-empty-list-verified-are-absent", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{
				tierIs{"empty-list", Unverified},
				tierIs{"null-verified", Unverified},
				tierIs{"empty-string-verified", Unverified},
			}},
		{id: "§4.1/extension-keys-inside-generated-and-verified-are-accepted", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"extension-keys-in-event", HumanReviewed}}},
		{id: "§5/offsets-are-compared-as-instants", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"offset-equal", HumanReviewed}, tierIs{"offset-before", Unverified}}},
		{id: "§5/date-only-generated-at-is-start-of-day-utc", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"date-only-equal", HumanReviewed}, tierIs{"date-only-before", Unverified}}},
		{id: "§5/yaml-native-timestamps-are-accepted", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"native-timestamps", HumanReviewed}}},
		{id: "§5/yaml-native-date-is-start-of-day-utc", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"native-date", Unverified}}},
		{id: "§5/fractional-seconds-are-compared", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"fractional-seconds", Unverified}}},
	},

	// §5.4 status と superseded_by
	[]consumerCase{
		{id: "§5.4/absent-status-is-stable", level: Must, fx: fixture{dir: "lifecycle"},
			expect: []expectation{statusIs{"status-absent", "stable"}}},
		{id: "§11.2/empty-or-null-status-is-stable", level: Must, fx: fixture{dir: "lifecycle"},
			expect: []expectation{statusIs{"status-empty", "stable"}, statusIs{"status-null", "stable"}}},
		{id: "§5.4/defined-status-values-are-kept", level: Must, fx: fixture{dir: "lifecycle"},
			expect: []expectation{statusIs{"status-draft", "draft"}, statusIs{"status-deprecated", "deprecated"}}},
		{id: "§5.4/unknown-status-is-kept-and-is-not-stable", level: Must, fx: fixture{dir: "lifecycle"},
			expect: []expectation{statusIs{"status-unknown", "experimental"}}},
		{id: "§5.4/superseded-by-relative-path-points-to-the-replacement", level: Must, fx: fixture{dir: "lifecycle"},
			expect: []expectation{edgesFrom{"old/deprecated-relative", []string{"metrics/gross-margin"}}}},
		{id: "§5.4/superseded-by-root-path-points-to-the-replacement", level: Must, fx: fixture{dir: "lifecycle"},
			expect: []expectation{edgesFrom{"old/deprecated-absolute", []string{"metrics/net-margin"}}}},
	},

	// §5.5 鮮度
	[]consumerCase{
		{id: "§5.5/absent-stale-after-is-fresh", level: Should, fx: fixture{dir: "lifecycle"}, now: mustTime("2099-01-01T00:00:00Z"),
			expect: []expectation{freshIs{"fresh-absent", true}}},
		{id: "§11.2/staleness-is-calculated-only-from-stale-after", level: Should, fx: fixture{dir: "lifecycle"}, now: mustTime("2099-01-01T00:00:00Z"),
			expect: []expectation{sameFresh{"fresh-absent", []string{"fresh-old-generated"}}}},
		{id: "§5.5/stale-after-is-fresh-well-before", level: Must, fx: fixture{dir: "lifecycle"},
			expect: []expectation{freshIs{"stale-datetime", true}}},
		{id: "§5.5/stale-after-is-stale-after-boundary", level: Must, fx: fixture{dir: "lifecycle"}, now: mustTime("2026-09-23T00:00:01Z"),
			expect: []expectation{freshIs{"stale-datetime", false}}},
	},
	freshAround("§5.5/date-time", "stale-datetime", "2026-09-22T23:59:59Z", "2026-09-23T00:00:00Z"),
	freshAround("§5.5/date-time-with-offset", "stale-offset", "2026-06-29T23:59:59Z", "2026-06-30T00:00:00Z"),
	freshAround("§5.5/date-only", "stale-date-only", "2026-06-29T23:59:59Z", "2026-06-30T00:00:00Z"),
	freshAround("§5.5/yaml-native-date", "stale-native-date", "2026-06-29T23:59:59Z", "2026-06-30T00:00:00Z"),
	freshAround("§5.5/yaml-native-date-time", "stale-native-datetime", "2026-06-29T23:59:59Z", "2026-06-30T00:00:00Z"),
	freshAround("§5.5/fractional-seconds", "stale-fractional", "2026-06-30T00:00:00Z", "2026-06-30T00:00:00.5Z"),
	[]consumerCase{
		{id: "§5.5/date-time-without-offset-is-not-fresh", level: Must, fx: fixture{dir: "lifecycle"}, now: mustTime("2026-01-01T00:00:00Z"),
			expect: []expectation{freshIs{"stale-no-offset", false}}},
		{id: "§5.5/yaml-native-date-time-without-offset-is-not-fresh", level: Must, fx: fixture{dir: "lifecycle"}, now: mustTime("2026-01-01T00:00:00Z"),
			expect: []expectation{freshIs{"stale-native-no-offset", false}}},
		{id: "§5.5/unparseable-stale-after-is-not-fresh", level: Must, fx: fixture{dir: "lifecycle"}, now: mustTime("2026-01-01T00:00:00Z"),
			expect: []expectation{
				freshIs{"stale-garbage", false},
				freshIs{"stale-number", false},
				freshIs{"stale-invalid-date", false},
			}},
		{id: "§5.5/empty-or-null-stale-after-is-absent", level: Must, fx: fixture{dir: "lifecycle"}, now: mustTime("2099-01-01T00:00:00Z"),
			expect: []expectation{sameFresh{"fresh-absent", []string{"stale-empty", "stale-null", "stale-blank", "stale-empty-list"}}}},
	},

	// §6、§6.1、§6.4 リンクとバンドルグラフ
	[]consumerCase{
		{id: "§6/relative-link-resolves-from-the-file-directory", level: Must, fx: linksFixture,
			expect: []expectation{
				hasEdge{"a/source", "a/target"},
				hasEdge{"a/source", "a/target2"},
				hasEdge{"a/source", "b/other"},
			}},
		{id: "§6/root-relative-link-resolves-from-the-bundle-root", level: Must, fx: linksFixture,
			expect: []expectation{hasEdge{"a/source", "b/abs"}}},
		{id: "§6.1/fragment-is-ignored-when-resolving", level: Must, fx: linksFixture,
			expect: []expectation{hasEdge{"a/source", "a/frag"}}},
		{id: "§6.1/reference-style-links-are-links", level: Must, fx: linksFixture,
			expect: []expectation{hasEdge{"a/source", "b/ref"}}},
		{id: "§6/percent-encoded-target-is-decoded", level: Must, fx: linksFixture,
			expect: []expectation{hasEdge{"a/source", "a/my concept"}}},
		{id: "§6/paths-are-case-sensitive", level: Must, fx: linksFixture,
			expect: []expectation{noEdge{"a/source", "a/case-target"}, noEdge{"a/source", "a/Case-Target"}}},
		{id: "§6.1/wikilinks-are-not-links", level: Must, fx: linksFixture,
			expect: []expectation{noEdge{"a/source", "a/wiki"}}},
		{id: "§4.2/link-syntax-in-code-is-not-a-link", level: Must, fx: linksFixture,
			expect: []expectation{noEdge{"a/source", "a/code-span"}, noEdge{"a/source", "a/fenced"}}},
		{id: "§6.1/links-to-non-concepts-urls-broken-and-external-targets-are-not-edges", level: Must, fx: linksFixture,
			expect: []expectation{edgesFrom{"a/source", []string{
				"a/target", "a/target2", "b/other", "b/abs", "a/frag", "b/ref", "a/my concept", "a/metric#old",
			}}}},
		{id: "§6.4/only-concepts-have-outgoing-edges", level: Must, fx: linksFixture,
			expect: []expectation{
				edgesFrom{"index", nil},
				edgesFrom{"README", nil},
				edgesFrom{"notes", nil},
				edgesFrom{"b/index", nil},
				edgesFrom{"log", nil},
			}},
		{id: "§6.4/path-fields-that-resolve-to-concepts-are-edges", level: Must, fx: linksFixture,
			expect: []expectation{
				edgesFrom{"c/fields", []string{"b/res", "b/src"}},
				edgesFrom{"c/calc", []string{"b/exec", "b/attest"}},
				edgesFrom{"c/calc2", []string{"b/comp"}},
			}},
		{id: "§6.4/whole-bundle-graph", level: Must, fx: linksFixture,
			expect: []expectation{edgesAre{
				{"a/source", "a/target"}, {"a/source", "a/target2"}, {"a/source", "b/other"},
				{"a/source", "b/abs"}, {"a/source", "a/frag"}, {"a/source", "b/ref"},
				{"a/source", "a/my concept"}, {"a/source", "a/metric#old"},
				{"c/fields", "b/res"}, {"c/fields", "b/src"},
				{"c/calc", "b/exec"}, {"c/calc", "b/attest"},
				{"c/calc2", "b/comp"},
			}}},
	},

	// §10 attested computation
	[]consumerCase{
		{id: "§10.2/computation-with-runtime-and-attester-is-attestable", level: Must, fx: attestationFixture,
			expect: []expectation{attestableIs{"calc/ok-inline", true}, attestableIs{"calc/ok-file", true}, attestableIs{"calc/ok-file-abs", true}}},
		{id: "§10.2/no-runtime-is-not-attestable", level: Must, fx: attestationFixture,
			expect: []expectation{attestableIs{"calc/no-runtime", false}, attestableIs{"calc/empty-runtime", false}}},
		{id: "§10.2/no-attester-is-not-attestable", level: Must, fx: attestationFixture,
			expect: []expectation{attestableIs{"calc/no-attester", false}, attestableIs{"calc/null-attester", false}}},
		{id: "§10.1/a-non-computation-concept-is-not-attestable", level: Must, fx: attestationFixture,
			expect: []expectation{attestableIs{"calc/not-a-computation", false}}},
		{id: "§10.3/inline-computation-is-the-fenced-block-in-the-computation-section", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/ok-inline", &Computation{
				Code: "SELECT SUM(amount) AS revenue\nFROM finance.recognized_revenue\nWHERE fiscal_year = @year",
			}}}},
		{id: "§10.3/computation-field-with-relative-path", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/ok-file", &Computation{Path: "calc/lib/q.sql", Code: "SELECT 2 AS from_file"}}}},
		{id: "§10.3/computation-field-with-root-path", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/ok-file-abs", &Computation{Path: "shared/q.sql", Code: "SELECT 3 AS from_root"}}}},
		{id: "§10.3/computation-heading-at-any-atx-level", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/section-h2", &Computation{Code: "SELECT 4"}}}},
		{id: "§10.3/section-continues-under-a-lower-level-heading", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/section-nested", &Computation{Code: "SELECT 5"}}}},
		{id: "§10.3/section-ends-at-a-heading-of-the-same-level", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/section-ended-same", nil}, attestableIs{"calc/section-ended-same", false}}},
		{id: "§10.3/section-ends-at-a-heading-of-a-higher-level", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/section-ended-higher", nil}, attestableIs{"calc/section-ended-higher", false}}},
		{id: "§10.3/code-before-the-section-is-not-used", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/code-before-section", &Computation{Code: "SELECT 7"}}}},
		{id: "§10.3/first-fenced-block-in-the-section-is-used", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/two-blocks", &Computation{Code: "SELECT 8"}}}},
		{id: "§10.3/indented-code-block-is-not-a-fenced-block", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/indented-code", nil}, attestableIs{"calc/indented-code", false}}},
		{id: "§10.3/tilde-fence-is-a-fenced-block", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/tilde-fence", &Computation{Code: "SELECT 11"}}}},
		{id: "§10.3/atx-heading-with-closing-sequence", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/closing-hashes", &Computation{Code: "SELECT 12"}}}},
		{id: "§10.3/other-heading-text-is-not-the-computation-section", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/other-heading", nil}, attestableIs{"calc/other-heading", false}}},
		{id: "§10.3/missing-computation-file-is-missing-without-fallback", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/file-missing", nil}, attestableIs{"calc/file-missing", false}}},
		{id: "§10.3/computation-file-path-is-case-sensitive", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/file-case", nil}, attestableIs{"calc/file-case", false}}},
		{id: "§11.2/empty-computation-field-is-absent", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/file-empty-field", &Computation{Code: "SELECT 13"}}, attestableIs{"calc/file-empty-field", true}}},
		{id: "§6/computation-file-outside-the-root-is-not-read", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/file-outside", nil}, attestableIs{"calc/file-outside", false}}},
		{id: "§3.2/computation-symlink-out-of-the-root-is-not-read", level: Must, fx: attestationSymlinkFixture,
			expect: []expectation{computationIs{"calc/file-symlink", nil}, attestableIs{"calc/file-symlink", false}}},
		{id: "§10.2/parameters-entries-without-name-or-type-are-ignored", level: Must, fx: attestationFixture,
			expect: []expectation{paramsAre{"calc/params", []Parameter{
				{Name: "year", Type: "integer", Required: true},
				{Name: "segment", Type: "string", Required: false},
				{Name: "flag", Type: "boolean", Required: false},
			}}}},
		{id: "§11.2/bare-mapping-parameters-is-a-list-of-one", level: Must, fx: attestationFixture,
			expect: []expectation{paramsAre{"calc/param-single", []Parameter{{Name: "year", Type: "integer", Required: true}}}}},
	},

	// レビューを受けて足したケース: 追加のフィクスチャと表駆動の欠落値
	[]consumerCase{
		{id: "§6.4/links-fixture-concept-set", level: Must, fx: linksFixture,
			expect: []expectation{conceptSet{
				"a/case-target", "a/code-span", "a/fenced", "a/frag", "a/image-target", "a/metric#old", "a/my concept",
				"a/source", "a/target", "a/target2", "a/wiki",
				"b/abs", "b/attest", "b/comp", "b/exec", "b/other", "b/ref", "b/res", "b/src",
				"c/calc", "c/calc2", "c/fields",
			}}},
		{id: "§6.1/images-are-not-links", level: Must, fx: linksFixture,
			expect: []expectation{noEdge{"a/source", "a/image-target"}}},
		{id: "§3.1/links-in-log-md-and-links-to-log-md-are-not-edges", level: Must, fx: linksFixture,
			expect: []expectation{edgesFrom{"log", nil}, noEdge{"a/source", "log"}}},
	},
	[]consumerCase{
		// §5、§5.3 verified[].at の形式
		{id: "§5/date-only-verified-at-is-start-of-day-utc", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"verified-date-only-quoted", HumanReviewed}, tierIs{"verified-date-only-native", HumanReviewed}}},
		{id: "§5/yaml-native-verified-at-before-generated-at-is-not-current", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"verified-native-date-before", Unverified}, tierIs{"verified-native-datetime-before", Unverified}}},
		{id: "§5.3/human-event-with-invalid-at-does-not-give-human-reviewed", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"invalid-human-at-plus-process", MachineConfirmed}}},
		// §7 アクター
		{id: "§7/unknown-schemes-in-generated-by-and-sources-author-are-accepted", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{
				tierIs{"unknown-schemes-elsewhere", HumanReviewed},
				sourcesAre{"unknown-schemes-elsewhere", []Source{{ID: "guild", Resource: "https://example.com/guild"}}},
			}},
		{id: "§7/human-lookalike-scheme-is-not-human", level: Must, fx: fixture{dir: "trust"},
			expect: []expectation{tierIs{"human-prefix-lookalike", MachineConfirmed}}},
		// §10 attested computation
		{id: "§10.3/computation-field-wins-over-inline-block", level: Must, fx: attestationFixture,
			expect: []expectation{computationIs{"calc/file-and-inline", &Computation{Path: "calc/lib/q.sql", Code: "SELECT 2 AS from_file"}}}},
		{id: "§3.2/computation-in-dot-paths-is-not-read", level: Must, fx: attestationFixture,
			expect: []expectation{
				computationIs{"calc/dot-dir", nil}, attestableIs{"calc/dot-dir", false},
				computationIs{"calc/dot-file", nil}, attestableIs{"calc/dot-file", false},
			}},
		{id: "§3.2/computation-through-a-symlinked-directory-out-of-the-root-is-not-read", level: Must, fx: attestationSymlinkFixture,
			expect: []expectation{computationIs{"calc/symlink-dir", nil}, attestableIs{"calc/symlink-dir", false}}},
		{id: "§10.2/unknown-runtime-and-runtime-specific-parameter-types-are-kept", level: Must, fx: attestationFixture,
			expect: []expectation{
				attestableIs{"calc/unknown-runtime", true},
				paramsAre{"calc/unknown-runtime", []Parameter{
					{Name: "since", Type: "STRUCT<ts TIMESTAMP>", Required: true},
					{Name: "shard", Type: "shard_id"},
				}},
			}},
		// §6.2、§12.1 v0.3 のバンドルでの相対パス
		{id: "§6.2/v0.3-relative-path-does-not-fall-back-to-the-root", level: Must, fx: fixture{dir: "path-resolution"},
			expect: []expectation{
				computationIs{"calc/root-only", nil}, attestableIs{"calc/root-only", false},
				noEdge{"refs/fields", "root-only-target"},
			}},
		{id: "§6.2/relative-path-prefers-the-file-directory-over-the-root", level: Must, fx: fixture{dir: "path-resolution"},
			expect: []expectation{
				computationIs{"calc/both", &Computation{Path: "calc/lib/both.sql", Code: "SELECT 'file-dir'"}},
				edgesFrom{"refs/fields", []string{"refs/both-target"}},
			}},
		// §6、§6.2 各パスフィールドの両方の形
		{id: "§6.2/resource-superseded-by-and-sources-resolve-relative-paths", level: Must, fx: fixture{dir: "path-fields"},
			expect: []expectation{edgesFrom{"src/top-rel", []string{"t/resource-rel", "t/superseded-rel", "t/source-rel"}}}},
		{id: "§6.2/resource-superseded-by-and-sources-resolve-root-paths", level: Must, fx: fixture{dir: "path-fields"},
			expect: []expectation{edgesFrom{"src/top-abs", []string{"t/resource-abs", "t/superseded-abs", "t/source-abs"}}}},
		{id: "§6.2/computation-executor-and-attester-resolve-relative-paths", level: Must, fx: fixture{dir: "path-fields"},
			expect: []expectation{edgesFrom{"src/ac-rel", []string{"t/computation-rel", "t/executor-rel", "t/attester-rel"}}}},
		{id: "§6.2/computation-executor-and-attester-resolve-root-paths", level: Must, fx: fixture{dir: "path-fields"},
			expect: []expectation{edgesFrom{"src/ac-abs", []string{"t/computation-abs", "t/executor-abs", "t/attester-abs"}}}},
		{id: "§6/percent-encoded-path-fields-are-decoded", level: Must, fx: fixture{dir: "path-fields"},
			expect: []expectation{edgesFrom{"src/encoded", []string{"t/with space", "t/hash#name"}}}},
		// §5.1 来歴
		{id: "§4/yaml-1.2-core-schema-integers", level: Must, fx: fixture{dir: "provenance"},
			expect: []expectation{sourcesAre{"counts", []Source{
				{ID: "decimal", Resource: "https://example.com/decimal", UsageCount: i64(5000), UsageWindow: juneWindow},
				{ID: "leading-zero", Resource: "https://example.com/leading-zero", UsageCount: i64(14), UsageWindow: juneWindow},
				{ID: "octal", Resource: "https://example.com/octal", UsageCount: i64(12), UsageWindow: juneWindow},
				{ID: "hex", Resource: "https://example.com/hex", UsageCount: i64(31), UsageWindow: juneWindow},
			}}}},
		{id: "§5.1/last-modified-is-a-timestamp", level: Must, fx: fixture{dir: "provenance"},
			expect: []expectation{sourcesAre{"last-modified", []Source{
				{ID: "offset", Resource: "https://example.com/offset", LastModified: mustTime("2026-05-30T00:00:00Z")},
				{ID: "date-only", Resource: "https://example.com/date-only", LastModified: mustTime("2026-05-30T00:00:00Z")},
				{ID: "native-date", Resource: "https://example.com/native-date", LastModified: mustTime("2026-05-30T00:00:00Z")},
				{ID: "native-date-time", Resource: "https://example.com/native-date-time", LastModified: mustTime("2026-05-30T00:00:00Z")},
			}}}},
		{id: "§5.1/entry-usage-window-applies-to-that-entry-only", level: Must, fx: fixture{dir: "provenance"},
			expect: []expectation{
				sourcesAre{"window-override", []Source{
					{ID: "shared-window", Resource: "https://example.com/shared", UsageCount: i64(10), UsageWindow: juneWindow},
					{ID: "own-window", Resource: "https://example.com/own", UsageCount: i64(20),
						UsageWindow: &Window{From: mustTime("2026-05-01T00:00:00Z"), To: mustTime("2026-05-31T00:00:00Z")}},
				}},
				sourcesAre{"no-window", []Source{{ID: "count-only", Resource: "https://example.com/count-only", UsageCount: i64(7)}}},
			}},
	},

	// 付録 A のゴールデンテスト
	[]consumerCase{
		{id: "AppendixA/concepts", level: Must, fx: fixture{dir: "appendix-a"},
			expect: []expectation{
				conceptSet{aIncome, aRevenue, aProfit},
				typeIs{aIncome, "Metric"},
				typeIs{aRevenue, "Attested Computation"},
				typeIs{aProfit, "Attested Computation"},
				tagsAre{aIncome, []string{"finance", "income-statement"}},
				statusIs{aRevenue, "stable"},
			}},
		{id: "AppendixA/bundle-graph", level: Must, fx: fixture{dir: "appendix-a"},
			expect: []expectation{edgesAre{{aIncome, aRevenue}, {aIncome, aProfit}}}},
		{id: "AppendixA/table-at-2026-06-15T00:00:00Z", level: Must, fx: fixture{dir: "appendix-a"}, now: mustTime("2026-06-15T00:00:00Z"),
			expect: appendixTable(true, true, false)},
		{id: "AppendixA/table-at-2026-09-01T00:00:00Z", level: Must, fx: fixture{dir: "appendix-a"}, now: mustTime("2026-09-01T00:00:00Z"),
			expect: appendixTable(true, true, false)},
		{id: "AppendixA/table-at-2026-12-30T23:59:59Z", level: Must, fx: fixture{dir: "appendix-a"}, now: mustTime("2026-12-30T23:59:59Z"),
			expect: appendixTable(true, true, false)},
		{id: "AppendixA/before-the-table-period-profit-is-fresh", level: Must, fx: fixture{dir: "appendix-a"}, now: mustTime("2026-06-14T23:59:59Z"),
			expect: appendixTable(true, true, true)},
		{id: "AppendixA/after-the-table-period-everything-is-stale", level: Must, fx: fixture{dir: "appendix-a"}, now: mustTime("2026-12-31T00:00:00Z"),
			expect: appendixTable(false, false, false)},
		{id: "AppendixA/computations", level: Must, fx: fixture{dir: "appendix-a"},
			expect: []expectation{
				computationIs{aRevenue, &Computation{Code: "SELECT SUM(amount) AS revenue\nFROM finance.recognized_revenue\nWHERE fiscal_year = @year"}},
				computationIs{aProfit, &Computation{Code: "SELECT gross_profit\nFROM {{ ref('fct_income_statement') }}\nWHERE fiscal_year = {{ var('year') }}\n  AND segment = {{ var('segment') }}"}},
			}},
		{id: "AppendixA/parameters-and-sources", level: Must, fx: fixture{dir: "appendix-a"},
			expect: []expectation{
				paramsAre{aRevenue, []Parameter{{Name: "year", Type: "integer", Required: true}}},
				paramsAre{aProfit, []Parameter{
					{Name: "year", Type: "integer", Required: true},
					{Name: "segment", Type: "string", Required: true},
				}},
				sourcesAre{aIncome, []Source{{ID: "fpa-handbook", Resource: "https://wiki.acme/finance/fpa-handbook"}}},
				sourcesAre{aRevenue, []Source{
					{ID: "rev-policy", Resource: "https://wiki.acme/finance/revenue-recognition",
						LastModified: mustTime("2026-04-02T00:00:00Z")},
					{ID: "exec-rev-dash", Resource: "https://bi.acme.example/dashboards/exec-revenue",
						LastModified: mustTime("2026-06-18T00:00:00Z"), UsageCount: i64(5000), UsageWindow: juneWindow},
				}},
				sourcesAre{aProfit, []Source{{ID: "cost-alloc", Resource: "https://wiki.acme/finance/cost-allocation"}}},
			}},
	},
)

// resolveCases は §6 の解決規則のケースの表。
var resolveCases = append(resolveMatrixCases(), handResolveCases...)

// handResolveCases は手で書いた §6 の解決のケース。
var handResolveCases = []resolveCase{
	{id: "§6/resolve/https-url", from: "a/b.md", ref: "https://example.com/x.md", want: Resolution{Kind: ResolvedURL}},
	{id: "§6/resolve/uppercase-scheme-is-a-url", from: "a/b.md", ref: "HTTPS://example.com/x.md", want: Resolution{Kind: ResolvedURL}},
	{id: "§6/resolve/mailto-is-a-url", from: "a/b.md", ref: "mailto:owner@example.com", want: Resolution{Kind: ResolvedURL}},
	{id: "§6/resolve/bare-relative-path", from: "a/b.md", ref: "other.md", want: Resolution{Kind: ResolvedInBundle, Path: "a/other.md"}},
	{id: "§6/resolve/dot-relative-path", from: "a/b.md", ref: "./other.md", want: Resolution{Kind: ResolvedInBundle, Path: "a/other.md"}},
	{id: "§6/resolve/parent-relative-path", from: "a/b.md", ref: "../c.md", want: Resolution{Kind: ResolvedInBundle, Path: "c.md"}},
	{id: "§6/resolve/dot-segments-are-normalized", from: "a/b.md", ref: "sub/x/../y.md", want: Resolution{Kind: ResolvedInBundle, Path: "a/sub/y.md"}},
	{id: "§6/resolve/root-relative-path", from: "a/b.md", ref: "/tables/orders.md", want: Resolution{Kind: ResolvedInBundle, Path: "tables/orders.md"}},
	{id: "§6/resolve/root-relative-path-from-the-root", from: "b.md", ref: "/tables/orders.md", want: Resolution{Kind: ResolvedInBundle, Path: "tables/orders.md"}},
	{id: "§6/resolve/relative-path-from-the-root", from: "b.md", ref: "tables/orders.md", want: Resolution{Kind: ResolvedInBundle, Path: "tables/orders.md"}},
	{id: "§6/resolve/above-the-root-is-external", from: "a/b.md", ref: "../../x.md", want: Resolution{Kind: ResolvedExternal}},
	{id: "§6/resolve/above-the-root-from-the-root-is-external", from: "b.md", ref: "../x.md", want: Resolution{Kind: ResolvedExternal}},
	{id: "§6/resolve/percent-encoded-space", from: "a/b.md", ref: "my%20concept.md", want: Resolution{Kind: ResolvedInBundle, Path: "a/my concept.md"}},
	{id: "§6/resolve/percent-encoded-utf8", from: "a/b.md", ref: "%E6%A6%82%E5%BF%B5.md", want: Resolution{Kind: ResolvedInBundle, Path: "a/概念.md"}},
	{id: "§6/resolve/fragment-is-removed", from: "a/b.md", ref: "orders.md#schema", want: Resolution{Kind: ResolvedInBundle, Path: "a/orders.md"}},
	{id: "§6/resolve/fragment-is-removed-from-root-relative-path", from: "a/b.md", ref: "/orders.md#schema", want: Resolution{Kind: ResolvedInBundle, Path: "orders.md"}},
	{id: "§6/resolve/percent-encoded-hash-is-part-of-the-name", from: "a/b.md", ref: "metric%23old.md#notes", want: Resolution{Kind: ResolvedInBundle, Path: "a/metric#old.md"}},
	{id: "§6/resolve/case-is-preserved", from: "a/b.md", ref: "Orders.md", want: Resolution{Kind: ResolvedInBundle, Path: "a/Orders.md"}},
}

func runConsumer(t *testing.T, impl Consumer, cfg config) {
	for _, tc := range consumerCases {
		t.Run(tc.id, func(t *testing.T) {
			cfg.skipIfShould(t, tc.level)
			root := tc.fx.materialize(t)
			now := tc.now
			if now.IsZero() {
				now = defaultNow
			}
			snap, err := impl.Read(root, now)
			if err != nil && tc.readErrorAllowed {
				t.Logf("不適合なバンドルを Read が拒否した(許される): %v", err)
				return
			}
			if err != nil {
				t.Fatalf("Read がエラーを返した(このバンドルを拒否してはならない): %v", err)
			}
			if snap == nil {
				t.Fatal("Read が nil の Snapshot を返した")
			}
			for _, e := range tc.expect {
				e.check(t, snap)
			}
			checkEdgeEndpoints(t, snap)
		})
	}
	for _, tc := range resolveCases {
		t.Run(tc.id, func(t *testing.T) {
			got := impl.Resolve(tc.from, tc.ref)
			if got.Kind != tc.want.Kind {
				t.Fatalf("Resolve(%q, %q).Kind = %q、期待は %q", tc.from, tc.ref, got.Kind, tc.want.Kind)
			}
			if tc.want.Kind == ResolvedInBundle && got.Path != tc.want.Path {
				t.Errorf("Resolve(%q, %q).Path = %q、期待は %q", tc.from, tc.ref, got.Path, tc.want.Path)
			}
		})
	}
}

// i64 は *int64 を作る。
func i64(n int64) *int64 { return &n }

// juneWindow は来歴のフィクスチャで使うトップレベルの usage_window。
var juneWindow = &Window{From: mustTime("2026-06-01T00:00:00Z"), To: mustTime("2026-06-30T00:00:00Z")}

func concat[T any](parts ...[]T) []T {
	var out []T
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
