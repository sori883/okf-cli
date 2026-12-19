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
computation: /linked-dir/query.sql
---

linked-dir はバンドルの外のディレクトリを指すシンボリックリンク(テストの中で作る)。たどらないので missing。
