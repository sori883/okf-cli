package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/okfconformance"
)

// adapter はスイートの層のインターフェースを、中核の公開 API で満たす薄い変換(設計 1.4)。
// 層ごとのメソッドは adapter_<層>_test.go に置く。層を足すときはファイルを足すだけにする。
type adapter struct{}

func TestOKFConformance(t *testing.T) { okfconformance.Run(t, adapter{}) }
