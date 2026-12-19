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
computation: ../../outside.sql
---

computation がバンドルの外を指す。外のファイルは読まない(§6)ので missing。
