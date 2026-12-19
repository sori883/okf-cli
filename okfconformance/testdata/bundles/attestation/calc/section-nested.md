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

## Computation

説明。

### Details

```sql
SELECT 5
```

下位の見出しではセクションは終わらない。
