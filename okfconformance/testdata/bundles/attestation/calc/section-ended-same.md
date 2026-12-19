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

説明だけでコードはない。

## Notes

```sql
SELECT 6
```

同じレベルの見出しでセクションは終わる。このコードブロックは computation ではない。
