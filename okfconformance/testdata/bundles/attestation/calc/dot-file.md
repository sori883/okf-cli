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
computation: lib/.query.sql
---

computation が . で始まるファイルを指す。バンドルの一部ではないので missing。
