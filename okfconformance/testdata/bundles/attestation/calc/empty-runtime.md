---
type: Attested Computation
runtime: ""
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
SELECT 1
```

runtime が空文字列。欠落と同じ(§11.2 規則 1)。
