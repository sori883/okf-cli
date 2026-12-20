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
computation: lib/link.sql
---

lib/link.sql はバンドルの外を指すシンボリックリンク(テストの中で作る)。たどらない(§3.2 規則 5)ので missing。
