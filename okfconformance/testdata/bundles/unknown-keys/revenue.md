---
type: Attested Computation
title: Revenue with extension keys
x-acme-owner: finance-fpa
x-acme-meta:
  cost-center: 1234
  nested: { deep: [1, 2, 3] }
undefined_plain_key: すべてのレベルで未知のキーを受け入れる
tags: [finance]
runtime: bigquery
parameters:
  - { name: year, type: integer, required: true, x-acme-ui: dropdown }
executor:
  resource: /references/run.md
  receipt: [job_id, executed_sql, result]
  x-acme-timeout: 30s
attester:
  resource: /references/check.py
  x-acme-version: "2"
generated: { by: reference_agent/gemini-2.5-pro, at: "2026-06-20T14:00:00Z", x-acme-run-id: abc }
verified:
  - { by: "human:ahormati", at: "2026-06-25T09:00:00Z", x-acme-ticket: FIN-1 }
stale_after: "2026-12-31T00:00:00Z"
sources:
  - id: rev-policy
    resource: https://wiki.acme/finance/revenue-recognition
    x-acme-confidence: high
usage_window: { from: "2026-06-01T00:00:00Z", to: "2026-06-30T00:00:00Z", x-acme-tz: UTC }
---

# Computation

```sql
SELECT 1
```
