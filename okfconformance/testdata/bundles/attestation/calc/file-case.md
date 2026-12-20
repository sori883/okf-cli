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
computation: lib/Q.sql
---

パスは大文字小文字を区別する(§6)。lib/q.sql はあるが lib/Q.sql はない。
