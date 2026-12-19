---
type: Attested Computation
runtime: bigquery
parameters:
  - { name: year, type: integer, required: true }
executor:
  resource: /references/run.md
  receipt: [job_id, executed_sql, result]
attester:
  resource: /references/check.py
---

# Overview

説明。

## Computation

```sql
SELECT 4
```

どのレベルの ATX 見出しでもよい(§10.3 規則 2)。
