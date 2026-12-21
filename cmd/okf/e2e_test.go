package main_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// ビルドしたバイナリで init、new、set、index、check を順に流す(設計 5.3 ステップ 4)。
// 最後の check が適合で、index --check が 0 であること。-short ではスキップする。
// 期待の出力とファイルは設計 3.9〜3.12 の例から導いた。
func TestEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("no go command: %v", err)
	}
	name := "okf"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	build := exec.CommandContext(t.Context(), goBin, "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	work := t.TempDir()
	acme := filepath.Join(work, "acme")
	okf := func(dir string, wantCode int, wantStdout string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Dir = dir
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			exitErr, ok := errors.AsType[*exec.ExitError](err)
			if !ok {
				t.Fatalf("okf %q: %v", args, err)
			}
			code = exitErr.ExitCode()
		}
		if code != wantCode || stdout.String() != wantStdout || stderr.Len() != 0 {
			t.Fatalf("okf %q = %d, stdout %q, stderr %q; want %d, stdout %q, no stderr",
				args, code, stdout.String(), stderr.String(), wantCode, wantStdout)
		}
	}

	okf(work, 0, "index.md\n", "init", "acme")
	okf(acme, 0, "metrics/margin.md\n", "new", "metrics/margin", "--type", "Metric", "--by", "human:alice", "--now", "2026-09-01T00:00:00Z")
	okf(acme, 0, "metrics/margin.md\n", "set", "metrics/margin", "title", "Gross margin")
	okf(acme, 0, "", "set", "metrics/margin", "title", "Gross margin")
	okf(filepath.Join(acme, "metrics"), 0, "metrics/margin.md\n", "set", "metrics/margin", "description", "Gross margin over revenue.")
	okf(acme, 1, "index.md\nmetrics/index.md\n", "index", "--check")
	okf(acme, 0, "index.md\nmetrics/index.md\n", "index")
	okf(acme, 0, "", "index", "--check")
	okf(acme, 0, "", "init")
	okf(acme, 0, "conformant: 0 violations, 0 warnings\n", "check")
	okf(work, 0, "conformant: 0 violations, 0 warnings\n", "check", "acme")

	for rel, want := range map[string]string{
		"index.md":         "---\nokf_version: \"0.3\"\n---\n\n# Directories\n\n* [metrics](metrics/)\n",
		"metrics/index.md": "# Metric\n\n* [Gross margin](margin.md) - Gross margin over revenue.\n",
		"metrics/margin.md": "---\ntype: \"Metric\"\n" +
			"generated: { by: \"human:alice\", at: \"2026-09-01T00:00:00Z\" }\n" +
			"title: \"Gross margin\"\n" +
			"description: \"Gross margin over revenue.\"\n---\n",
	} {
		got, err := os.ReadFile(filepath.Join(acme, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s =\n%q\nwant\n%q", rel, got, want)
		}
	}
	// 一時ファイルは残らない(D55)。
	for dir, want := range map[string][]string{
		acme:                           {"index.md", "metrics"},
		filepath.Join(acme, "metrics"): {"index.md", "margin.md"},
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		if !slices.Equal(names, want) {
			t.Errorf("%s holds %q, want %q", dir, names, want)
		}
	}
}
