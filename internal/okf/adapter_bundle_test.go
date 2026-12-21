package okf_test

import (
	"github.com/sori883/okf-cli/internal/okf"
	"github.com/sori883/okf-cli/okfconformance"
)

// CheckBundle は層 A(okfconformance.BundleChecker)。
func (adapter) CheckBundle(root string) (okfconformance.BundleReport, error) {
	b, err := okf.Read(root)
	if err != nil {
		return okfconformance.BundleReport{}, err
	}
	rep := okfconformance.BundleReport{Conformant: b.Conformant()}
	for _, d := range b.Diagnostics {
		if d.Code.Severity() == okf.Violation {
			rep.Violations = append(rep.Violations, okfconformance.Violation{File: d.Path, Reason: d.Message})
		}
	}
	return rep, nil
}
