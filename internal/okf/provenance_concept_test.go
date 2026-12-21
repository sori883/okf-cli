package okf_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// VerifyConcept と ReviseConcept。ファイルを書き換えた後に Read で読み直し、信頼のティア(§5.3)が
// 期待どおりに変わることを確かめる。断る場合と書けない場合は、木が変わらないことを確かめる。

// provenanceBundle は来歴を書き換えるバンドル。revenue は 9 月 1 日に alice が書いた。
var provenanceBundle = map[string]string{
	"index.md":           "---\nokf_version: \"0.3\"\n---\n",
	"metrics/revenue.md": "---\ntype: \"Metric\"\n" + generatedLine + "\ntitle: \"Revenue\"\n---\n\n# Definition\n",
	"metrics/plain.md":   "---\ntype: Metric\n---\n",
	"metrics/flow.md":    "---\n{type: Metric, title: Flow}\n---\n",
	"README.md":          "# Readme\n",
}

func day(d, h int) time.Time { return time.Date(2026, 9, d, h, 0, 0, 0, time.UTC) }

// tierOf は root を読み直して、概念 id のティアと、current な事象と current でない事象の数を返す。
func tierOf(t *testing.T, root, id string) (tier okf.TrustTier, current, history int) {
	t.Helper()
	c := mustConcept(t, readRoot(t, root), id)
	for _, v := range c.Verified {
		if v.Current {
			current++
		} else {
			history++
		}
	}
	return c.Tier, current, history
}

func assertTrust(t *testing.T, root, id string, wantTier okf.TrustTier, wantCurrent, wantHistory int) {
	t.Helper()
	tier, current, history := tierOf(t, root, id)
	if tier != wantTier || current != wantCurrent || history != wantHistory {
		t.Errorf("%s: tier %s with %d current and %d earlier events; want %s with %d and %d",
			id, tier, current, history, wantTier, wantCurrent, wantHistory)
	}
}

func mustVerify(t *testing.T, root, id string, by okf.Actor, at time.Time) {
	t.Helper()
	changed, err := okf.VerifyConcept(root, id, by, at)
	if err != nil || !changed {
		t.Fatalf("VerifyConcept(%q, %q, %s) = %t, %v; want true", id, by, at.Format(time.RFC3339), changed, err)
	}
}

func mustRevise(t *testing.T, root, id string, by okf.Actor, at time.Time) {
	t.Helper()
	changed, err := okf.ReviseConcept(root, id, by, at)
	if err != nil || !changed {
		t.Fatalf("ReviseConcept(%q, %q, %s) = %t, %v; want true", id, by, at.Format(time.RFC3339), changed, err)
	}
}

// 設計の流れ: 人が確かめると human-reviewed。内容を変えると前の検証は current でなくなって unverified。
// もう一度確かめると、前の事象を置き換えて human-reviewed に戻る(§5.3、D64、D67)。
func TestVerifyAndReviseMoveTheTier(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, provenanceBundle)
	const id = "metrics/revenue"
	assertTrust(t, root, id, okf.Unverified, 0, 0)

	mustVerify(t, root, id, "human:bob", day(2, 9))
	assertTrust(t, root, id, okf.HumanReviewed, 1, 0)

	// D67: revise は verified を消さない。残った事象は current でない。
	mustRevise(t, root, id, "human:alice", day(10, 0))
	assertTrust(t, root, id, okf.Unverified, 0, 1)

	mustVerify(t, root, id, "human:bob", day(11, 9))
	assertTrust(t, root, id, okf.HumanReviewed, 1, 0)

	want := "---\ntype: \"Metric\"\ngenerated: { by: \"human:alice\", at: \"2026-09-10T00:00:00Z\" }\ntitle: \"Revenue\"\n" +
		"verified: { by: \"human:bob\", at: \"2026-09-11T09:00:00Z\" }\n---\n\n# Definition\n"
	if got := snapshotTree(t, root)["metrics/revenue.md"]; got != want {
		t.Errorf("metrics/revenue.md =\n%q\nwant\n%q", got, want)
	}
}

// verified は常に 1 つの事象(D64)。最後に流した verify のアクターでティアが決まる。人が確かめた後に
// 人でないアクターが流すと、人の事象は置き換えられ、ティアは machine-confirmed に下がる。
func TestVerifyTierFollowsTheLastActor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, provenanceBundle)
	const id = "metrics/revenue"

	mustVerify(t, root, id, "process:finance-nightly", day(2, 2))
	assertTrust(t, root, id, okf.MachineConfirmed, 1, 0)

	mustVerify(t, root, id, "reference_agent/gemini-2.5-pro", day(2, 3))
	assertTrust(t, root, id, okf.MachineConfirmed, 1, 0)

	mustVerify(t, root, id, "human:bob", day(2, 9))
	assertTrust(t, root, id, okf.HumanReviewed, 1, 0)

	mustVerify(t, root, id, "process:finance-nightly", day(3, 2))
	assertTrust(t, root, id, okf.MachineConfirmed, 1, 0)
}

// generated のない概念では、どの事象も current(§5.3)。revise で generated を足すと、前の事象は current でなくなる。
func TestVerifyWithoutGenerated(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, provenanceBundle)
	const id = "metrics/plain"

	mustVerify(t, root, id, "human:bob", day(2, 9))
	assertTrust(t, root, id, okf.HumanReviewed, 1, 0)

	mustRevise(t, root, id, "agent/1", day(3, 0))
	assertTrust(t, root, id, okf.Unverified, 0, 1)
	c := mustConcept(t, readRoot(t, root), id)
	if c.Generated == nil || c.Generated.By != "agent/1" || !c.Generated.At.Valid || !c.Generated.At.Time.Equal(day(3, 0)) {
		t.Errorf("generated = %+v; want agent/1 at 2026-09-03T00:00:00Z", c.Generated)
	}
}

// revise と同じ時刻の検証は current(§5.3 は「equal to or later」)。
func TestVerifyAtTheTimeOfTheRevision(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, provenanceBundle)
	const id = "metrics/revenue"

	mustRevise(t, root, id, "agent/1", day(5, 0))
	mustVerify(t, root, id, "human:bob", day(5, 0))
	assertTrust(t, root, id, okf.HumanReviewed, 1, 0)
}

// 何も変わらなければ changed は false で、木も変わらない。
func TestProvenanceUnchanged(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, provenanceBundle)
	const id = "metrics/revenue"
	mustVerify(t, root, id, "human:bob", day(2, 9))
	before := snapshotTree(t, root)

	if changed, err := okf.VerifyConcept(root, id, "human:bob", day(2, 9)); err != nil || changed {
		t.Errorf("VerifyConcept a second time = %t, %v; want false", changed, err)
	}
	if changed, err := okf.ReviseConcept(root, id, "human:alice", day(1, 0)); err != nil || changed {
		t.Errorf("ReviseConcept with the same by and at = %t, %v; want false", changed, err)
	}
	assertTree(t, root, before)
}

// 断る場合は、番兵の error を返し、木を変えない。ID は Read が見つけた概念の ID と完全一致で探す。
func TestProvenanceConceptRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id string
		at       time.Time
		want     error
	}{
		{"unknown id", "metrics/nope", day(2, 9), okf.ErrNoConcept},
		{"id with the md suffix", "metrics/revenue.md", day(2, 9), okf.ErrNoConcept},
		{"not a concept", "README", day(2, 9), okf.ErrNoConcept},
		{"reserved file", "index", day(2, 9), okf.ErrNoConcept},
		{"flow mapping frontmatter", "metrics/flow", day(2, 9), okf.ErrNotEditable},
		{"before generated.at", "metrics/revenue", time.Date(2026, 8, 31, 23, 59, 59, 0, time.UTC), okf.ErrBeforeGenerated},
	}
	calls := map[string]func(root, id string, by okf.Actor, at time.Time) (bool, error){
		"VerifyConcept": okf.VerifyConcept,
		"ReviseConcept": okf.ReviseConcept,
	}
	for fn, call := range calls {
		for _, tt := range tests {
			t.Run(fn+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				writeTree(t, root, provenanceBundle)
				before := snapshotTree(t, root)

				changed, err := call(root, tt.id, "human:bob", tt.at)
				if !errors.Is(err, tt.want) || changed {
					t.Errorf("%s(%q) = %t, %v; want false and %v", fn, tt.id, changed, err, tt.want)
				}
				assertTree(t, root, before)
			})
		}
	}
}

// ルートがなければ fs.ErrNotExist(Read と同じ)。
func TestProvenanceConceptWithoutRoot(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "nope")
	if changed, err := okf.VerifyConcept(root, "metrics/revenue", "human:bob", day(2, 9)); !errors.Is(err, fs.ErrNotExist) || changed {
		t.Errorf("VerifyConcept = %t, %v; want false and fs.ErrNotExist", changed, err)
	}
	if changed, err := okf.ReviseConcept(root, "metrics/revenue", "human:bob", day(2, 9)); !errors.Is(err, fs.ErrNotExist) || changed {
		t.Errorf("ReviseConcept = %t, %v; want false and fs.ErrNotExist", changed, err)
	}
}

// 書き込みが失敗したら、元のファイルのバイト列が残り、一時ファイルが残らない(D55)。
func TestProvenanceWriteFailure(t *testing.T) {
	t.Parallel()
	skipUnlessPermissionsApply(t)
	calls := map[string]func(root, id string, by okf.Actor, at time.Time) (bool, error){
		"VerifyConcept": okf.VerifyConcept,
		"ReviseConcept": okf.ReviseConcept,
	}
	for fn, call := range calls {
		t.Run(fn, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, provenanceBundle)
			before := snapshotTree(t, root)
			makeReadOnly(t, root, "metrics")

			changed, err := call(root, "metrics/revenue", "human:bob", day(2, 9))
			if !errors.Is(err, fs.ErrPermission) || changed {
				t.Errorf("%s = %t, %v; want false and an error wrapping fs.ErrPermission", fn, changed, err)
			}
			assertTree(t, root, before)
		})
	}
}
