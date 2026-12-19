---
type: Attested Computation
runtime: bigquery
computation: lib/q.sql
executor:
  resource: /b/exec.md
  receipt: [job_id, executed_sql, result]
attester:
  resource: ../b/attest.md
---

executor.resource と attester.resource が概念を指す。computation は資産を指す。
