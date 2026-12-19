---
type: Attested Computation
runtime: bigquery
parameters:
  - { name: year, type: integer, required: true }
executor:
  resource: /references/run.md
  receipt: [job_id, executed_sql, result]
---

# Computation

```sql
SELECT 1
```

attester がないので attested と表示しない(§10.2)。
