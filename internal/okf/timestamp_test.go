package okf_test

import (
	"testing"
	"time"

	"github.com/sori883/okf-cli/internal/okf"
)

func TestParseTimestampAccepts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want time.Time
	}{
		{"date-time in UTC", "2026-06-30T14:00:00Z", time.Date(2026, 6, 30, 14, 0, 0, 0, time.UTC)},
		{"full-date is the start of the day in UTC", "2026-06-30", time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)},
		{"positive offset", "2026-06-30T14:00:00+09:00", time.Date(2026, 6, 30, 5, 0, 0, 0, time.UTC)},
		{"negative offset with minutes", "2026-06-30T14:00:00-05:30", time.Date(2026, 6, 30, 19, 30, 0, 0, time.UTC)},
		{"zero offset", "2026-06-30T14:00:00+00:00", time.Date(2026, 6, 30, 14, 0, 0, 0, time.UTC)},
		{"offset crosses the day", "2026-07-01T01:00:00+09:00", time.Date(2026, 6, 30, 16, 0, 0, 0, time.UTC)},
		{"one-digit fraction", "2026-06-30T14:00:00.5Z", time.Date(2026, 6, 30, 14, 0, 0, 500_000_000, time.UTC)},
		{"nine-digit fraction", "2026-06-30T14:00:00.123456789Z", time.Date(2026, 6, 30, 14, 0, 0, 123_456_789, time.UTC)},
		{"zero fraction", "2026-06-30T14:00:00.000Z", time.Date(2026, 6, 30, 14, 0, 0, 0, time.UTC)},
		{"leap day", "2028-02-29", time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"end of the year", "2026-12-31T23:59:59Z", time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := okf.ParseTimestamp(tt.in)
			if err != nil {
				t.Fatalf("ParseTimestamp(%q): %v", tt.in, err)
			}
			if !got.Equal(tt.want) {
				t.Fatalf("ParseTimestamp(%q) = %s, want %s", tt.in, got.Format(time.RFC3339Nano), tt.want.Format(time.RFC3339Nano))
			}
		})
	}
}

func TestParseTimestampRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
	}{
		// D22
		{"leap second", "2026-06-30T23:59:60Z"},
		{"leap second with an offset", "2026-12-31T23:59:60+00:00"},
		{"lowercase t", "2026-06-30t14:00:00Z"},
		{"lowercase z", "2026-06-30T14:00:00z"},
		{"lowercase t and z", "2026-06-30t14:00:00z"},
		{"space between date and time", "2026-06-30 14:00:00Z"},
		{"ten-digit fraction", "2026-06-30T14:00:00.1234567890Z"},
		{"ten-digit fraction of zeros", "2026-06-30T14:00:00.0000000000Z"},
		{"twelve-digit fraction", "2026-06-30T14:00:00.123456789012+09:00"},
		// Neither of the two forms.
		{"empty", ""},
		{"word", "soon"},
		{"no offset", "2026-06-30T14:00:00"},
		{"no seconds", "2026-06-30T14:00Z"},
		{"offset without a colon", "2026-06-30T14:00:00+0900"},
		{"empty fraction", "2026-06-30T14:00:00.Z"},
		{"one-digit month", "2026-6-30"},
		{"month 13", "2026-13-01"},
		{"day that does not exist", "2026-02-29"},
		{"hour 24", "2026-06-30T24:00:00Z"},
		{"offset hour 24", "2026-06-30T14:00:00+24:00"},
		{"year and month only", "2026-06"},
		{"leading space", " 2026-06-30"},
		{"trailing newline", "2026-06-30\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := okf.ParseTimestamp(tt.in)
			if err == nil {
				t.Fatalf("ParseTimestamp(%q) = %s, nil; want an error", tt.in, got.Format(time.RFC3339Nano))
			}
		})
	}
}
