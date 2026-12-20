---
type: Attested Computation
runtime: dbt
parameters:
  - { name: year, type: integer, required: true }
  - { name: segment, type: string }
  - { name: no_type }
  - { type: string }
  - { name: flag, type: boolean, required: false, x-acme-hint: optional }
attester:
  resource: /references/check.py
---

# Computation

```sql
SELECT 1
```

name と type は REQUIRED。どちらかがないエントリは無視する(§11.2 規則 3)。required の既定値は false。
