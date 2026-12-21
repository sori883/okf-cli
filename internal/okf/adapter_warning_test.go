package okf_test

import (
	"github.com/sori883/okf-cli/internal/okf"
	"github.com/sori883/okf-cli/okfconformance"
)

// Warnings は層 C(okfconformance.WarningReporter)。
func (adapter) Warnings(root string) ([]okfconformance.Warning, error) {
	b, err := okf.Read(root)
	if err != nil {
		return nil, err
	}
	var ws []okfconformance.Warning
	for _, d := range b.Diagnostics {
		if d.Code.Severity() == okf.Warning {
			// not-a-concept、missing-required-key、malformed-value はスイートの WarningKind と同じ文字列。
			// unknown-value はスイートにない種類で、スイートは余分な警告を許す。
			ws = append(ws, okfconformance.Warning{File: d.Path, Kind: okfconformance.WarningKind(d.Code), Detail: d.Message})
		}
	}
	return ws, nil
}
