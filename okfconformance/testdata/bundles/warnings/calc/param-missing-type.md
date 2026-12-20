---
type: Attested Computation
runtime: bigquery
parameters:
  - { name: year }
attester:
  resource: /calc/check.py
---

# Computation

```sql
SELECT 1
```

type のない parameters エントリは無視し、警告するべき(§11.2 規則 3)。
