---
type: Attested Computation
runtime: bigquery
executor:
  resource: /references/run.md
  receipt: [job_id]
attester:
  resource: /references/check.py
computation: lib/both.sql
---

calc/lib/both.sql とルートの lib/both.sql の両方がある。ファイルのディレクトリ側を使う(§6 規則 3)。
