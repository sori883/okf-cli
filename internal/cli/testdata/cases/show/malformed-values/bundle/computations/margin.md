---
type: Attested Computation
title: Gross margin
runtime: python
attester:
  resource: /checks/margin.py
generated: { by: "human:alice", at: "2026-05-01T00:00:00Z" }
verified:
  - { by: "human:alice", at: "yesterday" }
  - { by: "process:nightly", at: "2026-05-02T00:00:00Z" }
stale_after: soon
sources:
  - id: ledger
    resource: https://example.com/ledger
    usage_count: "5k"
    last_modified: "2026-13-01"
---

# Computation

```python
print("margin")
```

Built on [revenue](revenue.md) and [orders](/tables/orders.md).
See also [an old note](../../notes.md) and [a draft](revenue.md?draft=1).
