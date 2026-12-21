package okf

import (
	"fmt"
	"time"
)

// ParseTimestamp は §5 の 2 つの形(RFC 3339 の date-time と full-date)だけを受け入れる。
// CLI の --now と okf set の stale_after の検査もこれを使う。
func ParseTimestamp(s string) (time.Time, error) {
	t, ok := parseTimestamp(s)
	if !ok {
		return time.Time{}, fmt.Errorf("%q is not an RFC 3339 date or date-time", s)
	}

	return t, nil
}

// parseTimestamp は文法を 1 文字ずつ確かめる。time.Parse は RFC 3339 が許さない値
// (オフセットの +24:00、10 桁以上の秒の小数の切り捨てなど)を受け入れるので使わない。
func parseTimestamp(s string) (time.Time, bool) {
	// full-date = YYYY-MM-DD
	if len(s) < len("2006-01-02") || s[4] != '-' || s[7] != '-' {
		return time.Time{}, false
	}

	year, ok1 := digits(s[0:4])
	month, ok2 := digits(s[5:7])
	day, ok3 := digits(s[8:10])

	if !ok1 || !ok2 || !ok3 || month < 1 || month > 12 || day < 1 {
		return time.Time{}, false
	}

	if day > time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return time.Time{}, false
	}

	rest := s[len("2006-01-02"):]
	if rest == "" {
		return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC), true
	}

	// "T" HH ":" MM ":" SS。D22: 小文字の t、空白の区切り、閏秒(60)は断る。
	if len(rest) < len("T15:04:05") || rest[0] != 'T' || rest[3] != ':' || rest[6] != ':' {
		return time.Time{}, false
	}

	hour, ok1 := digits(rest[1:3])
	minute, ok2 := digits(rest[4:6])
	sec, ok3 := digits(rest[7:9])

	if !ok1 || !ok2 || !ok3 || hour > 23 || minute > 59 || sec > 59 {
		return time.Time{}, false
	}

	rest = rest[len("T15:04:05"):]

	nsec := 0
	if rest != "" && rest[0] == '.' {
		n := 1
		for n < len(rest) && '0' <= rest[n] && rest[n] <= '9' {
			n++
		}
		// D22: time.Time は 9 桁より細かい小数を黙って切り捨てるので、10 桁以上は断る。
		if n == 1 || n > 10 {
			return time.Time{}, false
		}

		frac, _ := digits(rest[1:n])
		for range 10 - n {
			frac *= 10
		}

		nsec = frac
		rest = rest[n:]
	}

	offset, ok := parseOffset(rest)
	if !ok {
		return time.Time{}, false
	}

	t := time.Date(year, time.Month(month), day, hour, minute, sec, nsec, time.UTC).Add(-offset)
	// オフセットを引いて UTC の 0000〜9999 年を出た瞬間は、RFC 3339 の UTC の形で書き直せない。
	if y := t.Year(); y < 0 || y > 9999 {
		return time.Time{}, false
	}

	return t, true
}

// parseOffset は time-offset("Z" か ±HH:MM)を読む。D22: 小文字の z は断る。
func parseOffset(s string) (time.Duration, bool) {
	if s == "Z" {
		return 0, true
	}

	if len(s) != len("+09:00") || (s[0] != '+' && s[0] != '-') || s[3] != ':' {
		return 0, false
	}

	h, ok1 := digits(s[1:3])
	m, ok2 := digits(s[4:6])

	if !ok1 || !ok2 || h > 23 || m > 59 {
		return 0, false
	}

	d := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
	if s[0] == '-' {
		d = -d
	}

	return d, true
}

// digits は ASCII の数字だけからなる s を整数にする。
func digits(s string) (int, bool) {
	n := 0
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}

		n = n*10 + int(c-'0')
	}

	return n, true
}
