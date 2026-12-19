---
type: Reference
sources:
  - id: shared-window
    resource: https://example.com/shared
    usage_count: 10
  - id: own-window
    resource: https://example.com/own
    usage_count: 20
    usage_window: { from: "2026-05-01", to: "2026-05-31T00:00:00Z" }
usage_window: { from: "2026-06-01T00:00:00Z", to: "2026-06-30T00:00:00Z" }
---

エントリ自身の usage_window は、そのエントリにだけ効く(§5.1)。
