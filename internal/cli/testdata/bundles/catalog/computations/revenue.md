---
type: Attested Computation
tags: [finance, revenue]
runtime: bigquery
attester:
  resource: /checks/revenue.py
stale_after: "next quarter"
---

# Computation

```sql
SELECT SUM(amount) FROM finance.revenue
```
