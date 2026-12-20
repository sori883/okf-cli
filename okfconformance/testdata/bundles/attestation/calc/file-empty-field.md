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
computation: ""
---

# Computation

```sql
SELECT 13
```

空文字列の computation は欠落と同じ(§11.2 規則 1)。本文のコードブロックを使う。
