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
computation: lib/q.sql
---

computation フィールドが相対パスでファイルを指す(§10.3 規則 1)。本文にコードブロックはない。
