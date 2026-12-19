---
type: Attested Computation
runtime: bigquery
executor:
  resource: /references/run.md
  receipt: [job_id]
attester:
  resource: /references/check.py
computation: lib/root-only.sql
---

lib/root-only.sql はバンドルルートにしかない。okf_version 0.3 のバンドルでは、相対パスはファイルのディレクトリ(calc/)から解決する(§6.2)。v0.2 のフォールバックは使えないので missing。
