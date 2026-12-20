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

## Computation ##

```sql
SELECT 12
```

閉じの # のある ATX 見出し。見出しの文字列は Computation。
