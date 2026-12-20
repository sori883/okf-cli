package okf

import "time"

// ParseTimestamp は §5 の 2 つの形(RFC 3339 の date-time と full-date)だけを受け入れる。
// CLI の --now と okf set の stale_after の検査もこれを使う。
func ParseTimestamp(s string) (time.Time, error) {
	return time.Time{}, nil // not implemented
}
