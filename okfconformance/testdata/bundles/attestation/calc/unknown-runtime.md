---
type: Attested Computation
runtime: spark-sql-v9
parameters:
  - { name: since, type: "STRUCT<ts TIMESTAMP>", required: true }
  - { name: shard, type: shard_id }
executor:
  resource: /references/run.md
  receipt: [run_id, plan]
attester:
  resource: /references/check.py
---

# Computation

```sql
SELECT 14
```

未知の runtime と、runtime に固有の parameters の型も、そのまま受け入れる(§10.2)。
