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
computation: lib/missing.sql
---

# Computation

```sql
SELECT 1
```

computation があればそのファイルが computation(§10.3 規則 1)。ファイルがないので missing(規則 3)。本文のコードブロックに戻らない。
