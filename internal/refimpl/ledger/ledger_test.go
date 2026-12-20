//go:build ledger

// Package ledger は適合テストスイートそのものを検査する台帳。
// 参照実装(internal/refimpl)に差分を当てて使う。
//
// 2 種類の台帳がある。
//
//   - mutants/: 参照実装に仕様違反を 1 つ入れる差分。スイートが落ちなければ「見逃し」。
//   - alternates/: 参照実装を、仕様上は正しい別の設計に変える差分。スイートが落ちれば「過剰制約」。
//
// 差分は refimpl ディレクトリからの相対パスで書いた unified diff。先頭の `# key: value` の行は
// メタデータで、patch はそれを読み飛ばす。
//
//	# id: M23
//	# section: §5.3
//	# expect: kill | pass | excluded
//	# skip-should: true      (省略可。OKF_SKIP_SHOULD=1 で流す)
//	# desc: ...
//
// 各差分は、refimpl のソースを一時ディレクトリに写して patch を当て、go の -overlay で
// 差し替えて `go test ./internal/refimpl/` を流す。作業ツリーは変更しない。
//
//	go test -tags ledger -timeout 60m -count=1 ./internal/refimpl/ledger/
//	go test -tags ledger -count=1 -run 'TestLedger/M23' ./internal/refimpl/ledger/
package ledger

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

type entry struct {
	id, section, expect, desc, source string
	skipShould                        bool
	path                              string
}

func readEntries(t *testing.T, dir string) []entry {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.diff"))
	if err != nil {
		t.Fatal(err)
	}
	var out []entry
	for _, f := range files {
		abs, err := filepath.Abs(f)
		if err != nil {
			t.Fatal(err)
		}
		e := entry{path: abs}
		fh, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "# ") {
				break
			}
			k, v, _ := strings.Cut(strings.TrimPrefix(line, "# "), ":")
			v = strings.TrimSpace(v)
			switch k {
			case "id":
				e.id = v
			case "section":
				e.section = v
			case "expect":
				e.expect = v
			case "desc":
				e.desc = v
			case "source":
				e.source = v
			case "skip-should":
				e.skipShould = v == "true"
			}
		}
		fh.Close()
		if e.id == "" || e.expect == "" {
			t.Fatalf("%s: id と expect のヘッダが要る", f)
		}
		out = append(out, e)
	}
	return out
}

var failLine = regexp.MustCompile(`--- FAIL: TestConformance/([^ ]+)`)

type result struct {
	e      entry
	status string // killed / survived / passed / failed / broken / excluded-*
	fails  []string
	detail string
}

var (
	mu      sync.Mutex
	results []result
)

func record(r result) {
	mu.Lock()
	defer mu.Unlock()
	results = append(results, r)
}

// run は差分を当てた refimpl でスイートを流し、終了コード 0 なら passed=true を返す。
func run(t *testing.T, refimplDir, modRoot string, e entry) (passed bool, fails []string, out string, broken string) {
	tmp := t.TempDir()
	srcs, _ := filepath.Glob(filepath.Join(refimplDir, "*.go"))
	replace := map[string]string{}
	for _, s := range srcs {
		data, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(tmp, filepath.Base(s))
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
		replace[s] = dst
	}
	patch := exec.Command("patch", "-p0", "-s", "-N", "-d", tmp, "-i", e.path)
	if b, err := patch.CombinedOutput(); err != nil {
		return false, nil, "", fmt.Sprintf("patch が当たらない: %v\n%s", err, b)
	}
	ov, _ := json.Marshal(map[string]any{"Replace": replace})
	ovPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(ovPath, ov, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-overlay="+ovPath, "./internal/refimpl/")
	cmd.Dir = modRoot
	cmd.Env = append(os.Environ(), "OKF_SKIP_SHOULD=0")
	if e.skipShould {
		cmd.Env = append(cmd.Env, "OKF_SKIP_SHOULD=1")
	}
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	out = buf.String()
	if strings.Contains(out, "[build failed]") || strings.Contains(out, "[setup failed]") {
		return false, nil, out, "ビルドできない"
	}
	for _, m := range failLine.FindAllStringSubmatch(out, -1) {
		if strings.Count(m[1], "/") >= 2 { // 層/ケースの末端だけ
			fails = append(fails, m[1])
		}
	}
	if err != nil && len(fails) == 0 {
		return false, nil, out, "テスト以外の理由で失敗"
	}
	return err == nil, fails, out, ""
}

func TestLedger(t *testing.T) {
	refimplDir, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	modRoot, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	entries := append(readEntries(t, "mutants"), readEntries(t, "alternates")...)
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.id] {
			t.Fatalf("id %s が重複している", e.id)
		}
		seen[e.id] = true
	}
	t.Cleanup(func() { summarize(t) })
	for _, e := range entries {
		t.Run(e.id, func(t *testing.T) {
			t.Parallel()
			passed, fails, out, broken := run(t, refimplDir, modRoot, e)
			r := result{e: e, fails: fails}
			switch {
			case broken != "":
				r.status = "broken"
				r.detail = broken
				t.Errorf("%s (%s): %s\n%s", e.id, e.desc, broken, tail(out))
			case e.expect == "kill" && passed:
				r.status = "survived"
				t.Errorf("見逃し: %s %s (%s)", e.id, e.section, e.desc)
			case e.expect == "kill":
				r.status = "killed"
			case e.expect == "pass" && !passed:
				r.status = "over-constrained"
				t.Errorf("過剰制約: %s (%s) で落ちたケース: %q", e.id, e.desc, fails)
			case e.expect == "pass":
				r.status = "passed"
			case e.expect == "excluded":
				r.status = "excluded(" + map[bool]string{true: "survived", false: "killed"}[passed] + ")"
			default:
				t.Errorf("%s: expect %q が不明", e.id, e.expect)
			}
			record(r)
		})
	}
}

func tail(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) > 30 {
		lines = lines[len(lines)-30:]
	}
	return strings.Join(lines, "\n")
}

func summarize(t *testing.T) {
	mu.Lock()
	defer mu.Unlock()
	sort.Slice(results, func(i, j int) bool { return results[i].e.id < results[j].e.id })
	count := map[string]int{}
	var b strings.Builder
	for _, r := range results {
		count[r.status]++
		first := ""
		if len(r.fails) > 0 {
			first = fmt.Sprintf("%d 件(例: %s)", len(r.fails), r.fails[0])
		}
		fmt.Fprintf(&b, "%-5s %-8s %-18s %-45s %s\n", r.e.id, r.e.source, r.status, r.e.desc, first)
	}
	keys := make([]string, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s: %d\n", k, count[k])
	}
	if p := os.Getenv("LEDGER_REPORT"); p != "" {
		_ = os.WriteFile(p, []byte(b.String()), 0o644)
	}
	t.Log("\n" + b.String())
}
