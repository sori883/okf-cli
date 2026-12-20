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

# Computation

```sql
SELECT 8
```

```sql
SELECT 9
```

セクションの最初のフェンスドコードブロックを使う。
