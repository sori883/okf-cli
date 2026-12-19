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

# Intro

```sql
SELECT 'intro'
```

# Computation

```sql
SELECT 7
```

Computation セクションより前のコードブロックは使わない。
