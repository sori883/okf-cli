package refimpl_test

import (
	"os"
	"testing"

	"github.com/sori883/okf-cli/internal/refimpl"
	"github.com/sori883/okf-cli/okfconformance"
)

// TestConformance は参照実装でスイートの全ケースを流す。
// 環境変数 OKF_SKIP_SHOULD=1 のときは SkipShould() を付ける(台帳の別設計の一部で使う)。
func TestConformance(t *testing.T) {
	var opts []okfconformance.Option
	if os.Getenv("OKF_SKIP_SHOULD") == "1" {
		opts = append(opts, okfconformance.SkipShould())
	}
	okfconformance.Run(t, refimpl.New(), opts...)
}
