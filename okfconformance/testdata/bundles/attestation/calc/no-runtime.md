---
type: Attested Computation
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

runtime がないので attested と表示しない(§10.2)。
