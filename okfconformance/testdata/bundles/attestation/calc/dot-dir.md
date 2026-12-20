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
computation: /.hidden/query.sql
---

computation が . で始まるディレクトリの中を指す。バンドルの一部ではない(§3.2 規則 4)ので missing。
