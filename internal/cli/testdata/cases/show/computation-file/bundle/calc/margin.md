---
type: Attested Computation
runtime: postgres
parameters:
  - { name: from, type: date, required: true }
  - { name: region, type: string }
computation: sql/margin.sql
executor:
  resource: /run/postgres.md
  receipt: [query_id, executed_sql]
attester:
  resource: /checks/margin.py
---

# Margin

Gross margin by region.
