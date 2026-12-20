package okfconformance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// このファイルは、ケースの台帳(golden)の自己検査。
//
// 行列は次元の表から作るので、表から値を 1 つ消すと、ケースを作る側と「穴がないか」を確かめる側が
// 同時に縮み、自己検査が通ってしまう。それを防ぐため、全層のすべてのケースについて、
// 名前、level、now、フィクスチャの内容のハッシュ、期待の種類と値を 1 行にした台帳を
// testdata/case-inventory.golden に置き、生成した台帳と 1 行ずつ比べる。
// ケースの消失、期待の消失や変化、level の変化、フィクスチャの変化は、すべて差分として失敗する。
//
// ケースを意図して変えたときは、次のコマンドで台帳を作り直し、差分をレビューしてからコミットする。
//
//	OKF_UPDATE_GOLDEN=1 go test ./okfconformance -run TestCaseInventoryGolden

const goldenPath = "testdata/case-inventory.golden"

func fixtureDigest(fx fixture) string {
	h := sha256.New()
	write := func(kind string, m map[string]string) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(h, "%s\x00%s\x00%s\x00", kind, k, m[k])
		}
	}
	fmt.Fprintf(h, "dir\x00%s\x00", fx.dir)
	write("file", fx.files)
	write("outside", fx.outside)
	write("symlink", fx.symlinks)
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// caseInventory は全層のケースの台帳の行。
func caseInventory() []string {
	var lines []string
	esc := strings.NewReplacer("\\", `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	add := func(parts ...string) {
		for i, p := range parts {
			parts[i] = esc.Replace(p)
		}
		lines = append(lines, strings.Join(parts, "\t"))
	}
	for _, c := range bundleCases {
		add(layerBundle, c.id, "must", "fx="+fixtureDigest(c.fx), fmt.Sprintf("conformant=%v", c.want), fmt.Sprintf("may-bad=%q", sortedSet(c.mayBad)))
	}
	for _, c := range consumerCases {
		now := c.now
		if now.IsZero() {
			now = defaultNow
		}
		exp := make([]string, len(c.expect))
		for i, e := range c.expect {
			exp[i] = e.describe()
		}
		add(append([]string{layerConsumer, c.id, string(c.level), "now=" + now.UTC().Format(time.RFC3339Nano), "fx=" + fixtureDigest(c.fx),
			fmt.Sprintf("read-error-allowed=%v", c.readErrorAllowed)}, exp...)...)
	}
	for _, c := range resolveCases {
		add(layerConsumer, c.id, "must", fmt.Sprintf("from=%q", c.from), fmt.Sprintf("ref=%q", c.ref), fmt.Sprintf("want=%s:%q", c.want.Kind, c.want.Path))
	}
	for _, c := range currentCases {
		add(layerCurrent, c.id, "must", "fx="+fixtureDigest(c.fx), fmt.Sprintf("included=%q", sortedSet(c.included)),
			fmt.Sprintf("excluded=%q", sortedSet(c.excluded)), fmt.Sprintf("may-include=%q", sortedSet(c.mayInclude)), fmt.Sprintf("strict=%v", c.strict))
	}
	for _, c := range warningCases {
		w := func(ws []Warning) []string {
			out := make([]string, len(ws))
			for i, x := range ws {
				out[i] = warningKey(x)
			}
			return sortedSet(out)
		}
		add(layerWarning, c.id, "should", "fx="+fixtureDigest(c.fx), fmt.Sprintf("want=%q", w(c.want)), fmt.Sprintf("not-want=%q", w(c.notWant)))
	}
	for _, c := range producerCases {
		add(layerProducer, c.id, string(c.level), "matrix="+c.matrix)
	}
	return lines
}

func TestCaseInventoryGolden(t *testing.T) {
	got := caseInventory()
	text := strings.Join(got, "\n") + "\n"
	if os.Getenv("OKF_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(goldenPath, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s を %d 行で書き直した", goldenPath, len(got))
		return
	}
	data, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("台帳 %s を読めない(OKF_UPDATE_GOLDEN=1 で作る): %v", goldenPath, err)
	}
	want := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if slices.Equal(got, want) {
		return
	}
	gotSet := map[string]bool{}
	for _, l := range got {
		gotSet[l] = true
	}
	wantSet := map[string]bool{}
	for _, l := range want {
		wantSet[l] = true
	}
	shown := 0
	for _, l := range want {
		if !gotSet[l] && shown < 40 {
			t.Errorf("台帳にあるが、生成したケースにない(消えたか変わった):\n  %s", l)
			shown++
		}
	}
	for _, l := range got {
		if !wantSet[l] && shown < 80 {
			t.Errorf("生成したケースにあるが、台帳にない(増えたか変わった):\n  %s", l)
			shown++
		}
	}
	if shown == 0 {
		t.Errorf("台帳と生成したケースの並びが違う")
	}
	t.Logf("意図した変更なら OKF_UPDATE_GOLDEN=1 go test ./okfconformance -run TestCaseInventoryGolden で作り直す(生成 %d 行、台帳 %d 行)", len(got), len(want))
}
