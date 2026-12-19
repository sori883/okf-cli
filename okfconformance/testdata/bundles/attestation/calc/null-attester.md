---
type: Attested Computation
runtime: bigquery
parameters:
  - { name: year, type: integer, required: true }
executor:
  resource: /references/run.md
  receipt: [job_id, executed_sql, result]
attester: null
---

# Computation

```sql
SELECT 1
```

attester が null。欠落と同じ。
