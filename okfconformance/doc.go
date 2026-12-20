// Package okfconformance は Open Knowledge Format (OKF) v0.3 の適合テストスイート。
//
// 仕様は .docs/okf-v0.3/SPEC.md。スイートは仕様に明文で書かれていて、
// 機械的に判定できる要件だけを、固定の入力と期待値で決定論的に検査する。
//
// 実装は層ごとのインターフェース(BundleChecker、Consumer、CurrentKnowledgeFilter、WarningReporter、Producer)
// のうち持っているものを満たすアダプタを書き、テストから Run を呼ぶ:
//
//	func TestOKFConformance(t *testing.T) {
//		okfconformance.Run(t, myadapter.New())
//	}
//
// 実装していない層は t.Skip される。使い方と要件の対応表は README.md にある。
package okfconformance
