---
type: Reference
sources:
  - id: decimal
    resource: https://example.com/decimal
    usage_count: 5000
  - id: leading-zero
    resource: https://example.com/leading-zero
    usage_count: 014
  - id: octal
    resource: https://example.com/octal
    usage_count: 0o14
  - id: hex
    resource: https://example.com/hex
    usage_count: 0x1F
usage_window: { from: "2026-06-01T00:00:00Z", to: "2026-06-30T00:00:00Z" }
---

YAML 1.2 core schema の整数(§4)。014 は 10 進数の 14(YAML 1.1 では 8 進数の 12)。0o14 は 12、0x1F は 31。
トップレベルの usage_window はすべてのエントリの usage_count に効く(§5.1)。
