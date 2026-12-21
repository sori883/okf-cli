package okf_test

import (
	"errors"
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// ParseActor は §7 の 2 つの形(<producer>/<version> と <scheme>:<id>)だけを受ける(設計 1.2、2.2)。
// 区切りより前は空でなく空白を含まない。後ろは空でない。制御文字と、前後の空白は断る。
func TestParseActor(t *testing.T) {
	t.Parallel()
	valid := []string{
		"reference_agent/gemini-2.5-pro",
		"human:ahormati",
		"team:finance-fpa",
		"process:finance-nightly",
		"x-acme:bot one", // 不透明な id は空白を含んでよい
		"human:a/b",      // 最初の区切りが : なので <scheme>:<id>
		"agent/1.0:beta", // 最初の区切りが / なので <producer>/<version>
		"human:アリス",
	}
	for _, s := range valid {
		a, err := okf.ParseActor(s)
		if err != nil || string(a) != s {
			t.Errorf("ParseActor(%q) = %q, %v; want %q, nil", s, a, err, s)
		}
	}

	invalid := []string{
		"",
		"ahormati",
		"human:",
		":ahormati",
		"agent/",
		"/1.0",
		"my scheme:x",
		" human:a",
		"human:a ",
		"human:a\nb",
		"human:a\tb",
	}
	for _, s := range invalid {
		if _, err := okf.ParseActor(s); !errors.Is(err, okf.ErrInvalidValue) {
			t.Errorf("ParseActor(%q) error = %v, want ErrInvalidValue", s, err)
		}
	}
}
