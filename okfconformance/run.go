package okfconformance

import (
	"testing"
	"time"
)

// Level は要件の強さ。サブテストの名前には入れず、README の対応表に書く。
type Level string

// 要件の強さ。
const (
	Must   Level = "MUST"
	Should Level = "SHOULD"
)

// Option は Run の動きを変える。
type Option func(*config)

type config struct {
	skipShould bool
}

// SkipShould は SHOULD のケースをすべてスキップする。層 B と層 D の SHOULD のケースと、
// すべて SHOULD である層 C(警告)が対象。MUST だけの合否を得たいときに使う。
func SkipShould() Option {
	return func(c *config) { c.skipShould = true }
}

// 層のサブテストの名前。
const (
	layerBundle   = "A-bundle-conformance"
	layerConsumer = "B-consumer-rules"
	layerCurrent  = "B2-current-knowledge"
	layerWarning  = "C-warnings"
	layerProducer = "D-producer"
)

// Run は impl が実装している層のケースをすべて流す。
//
// impl は BundleChecker、Consumer、CurrentKnowledgeFilter、WarningReporter、Producer のうち
// 1 つ以上を実装した値。実装していない層は t.Skip する。
// どれも実装していなければテストを失敗させる。
func Run(t *testing.T, impl any, opts ...Option) {
	t.Helper()
	cfg := newConfig(opts)

	bc, okA := impl.(BundleChecker)
	cs, okB := impl.(Consumer)
	cf, okB2 := impl.(CurrentKnowledgeFilter)
	wr, okC := impl.(WarningReporter)
	pr, okD := impl.(Producer)
	if !okA && !okB && !okB2 && !okC && !okD {
		t.Fatalf("%T は BundleChecker / Consumer / CurrentKnowledgeFilter / WarningReporter / Producer のどれも実装していない", impl)
	}

	t.Run(layerBundle, func(t *testing.T) {
		if !okA {
			t.Skip("BundleChecker を実装していないので層 A をスキップ")
		}
		runBundle(t, bc)
	})
	t.Run(layerConsumer, func(t *testing.T) {
		if !okB {
			t.Skip("Consumer を実装していないので層 B をスキップ")
		}
		runConsumer(t, cs, cfg)
	})
	t.Run(layerCurrent, func(t *testing.T) {
		if !okB2 {
			t.Skip("CurrentKnowledgeFilter を実装していないので層 B2 をスキップ")
		}
		runCurrent(t, cf)
	})
	t.Run(layerWarning, func(t *testing.T) {
		if !okC {
			t.Skip("WarningReporter を実装していないので層 C をスキップ")
		}
		if cfg.skipShould {
			t.Skip("SkipShould が指定されているので、すべて SHOULD の層 C をスキップ")
		}
		runWarning(t, wr)
	})
	t.Run(layerProducer, func(t *testing.T) {
		if !okD {
			t.Skip("Producer を実装していないので層 D をスキップ")
		}
		var checker BundleChecker
		if okA {
			checker = bc
		}
		runProducer(t, pr, checker, cfg)
	})
}

// RunBundle は層 A だけを流す。
func RunBundle(t *testing.T, impl BundleChecker) {
	t.Helper()
	runBundle(t, impl)
}

// RunConsumer は層 B だけを流す。
func RunConsumer(t *testing.T, impl Consumer, opts ...Option) {
	t.Helper()
	runConsumer(t, impl, newConfig(opts))
}

// RunCurrentKnowledge は層 B2 だけを流す。
func RunCurrentKnowledge(t *testing.T, impl CurrentKnowledgeFilter) {
	t.Helper()
	runCurrent(t, impl)
}

// RunWarnings は層 C だけを流す。
func RunWarnings(t *testing.T, impl WarningReporter) {
	t.Helper()
	runWarning(t, impl)
}

// RunProducer は層 D だけを流す。checker が nil でなければ、
// 書き込んだ後のバンドルが適合することも検査する。
func RunProducer(t *testing.T, impl Producer, checker BundleChecker, opts ...Option) {
	t.Helper()
	runProducer(t, impl, checker, newConfig(opts))
}

func newConfig(opts []Option) config {
	var c config
	for _, o := range opts {
		o(&c)
	}
	return c
}

// skipIfShould は SHOULD のケースを、SkipShould が指定されていればスキップする。
func (c config) skipIfShould(t *testing.T, level Level) {
	t.Helper()
	if level == Should && c.skipShould {
		t.Skip("SkipShould が指定されているので SHOULD のケースをスキップ")
	}
}

// mustTime は RFC 3339 の文字列を time.Time にする。ケースの表の now を書くのに使う。
func mustTime(s string) time.Time {
	tm, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return tm
}
