package okf_test

import (
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

// FuzzParseTimestamp は、ParseTimestamp が受け入れた値を UTC の RFC 3339 で書き直して読み直すと、
// 同じ瞬間になることを確かめる(設計 5.3)。書き直せない瞬間(UTC で 0000 年より前、9999 年より後)の
// 値は、受け入れてはいけない。
func FuzzParseTimestamp(f *testing.F) {
	seeds := []string{
		"2026-09-01T00:00:00Z",
		"2026-09-01",
		"2026-09-01T09:00:00+09:00",
		"2026-09-01T00:00:00-05:30",
		"2026-09-01T00:00:00.5Z",
		"2026-09-01T00:00:00.123456789+01:00",
		"2026-09-01T00:00:00.000Z",
		"2028-02-29",
		"0000-01-01T00:00:00Z",
		"9999-12-31T23:59:59Z",
		"0000-01-01T00:00:00+01:00", // UTC では 0000 年より前
		"9999-12-31T23:00:00-01:00", // UTC では 9999 年より後
		"2026-06-30T23:59:60Z",
		"2026-06-30t14:00:00z",
		"2026-13-01",
		"soon",
		"",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		got, err := okf.ParseTimestamp(s)
		if err != nil {
			return
		}
		out := got.UTC().Format(time.RFC3339Nano)
		back, err := okf.ParseTimestamp(out)
		if err != nil {
			t.Fatalf("ParseTimestamp(%q) = %s, but the UTC form %q is rejected: %v", s, out, out, err)
		}
		if !back.Equal(got) {
			t.Fatalf("ParseTimestamp(%q) = %s, but the UTC form reads back as %s", s, out, back.UTC().Format(time.RFC3339Nano))
		}
	})
}
