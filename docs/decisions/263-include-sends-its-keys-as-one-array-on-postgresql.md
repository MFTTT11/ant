---
id: 263
title: "Include sends its keys as one array on PostgreSQL"
area: performance
status: active
tags: [Include, In, ANY, array, plainArray, postgres, parentKeys]
issues: [138, 530]
related: [107, 108]
changed_by: []
code: [relation_include.go, dialect/render.go, qb/qb.go]
tests: [dialect/rows_test.go, tests/features/loading/include_keys_test.go, tests/benchmarks/budget_test.go]
---

# 263. Include sends its keys as one array on PostgreSQL

**In short:** an Include reads its rows with `key = ANY($1)`, one bound array, where the keys are integers or text; a single key and any other type stay `IN (...)`.

## Decision

A hundred parents made a statement with a hundred placeholders and as many arguments, and one of another length for a hundred and one, so the server and the driver prepared each length anew. One array makes one statement.

Only keys that all convert to `int64`, or all to text, go this way. pgx writes a `[]int64` or a `[]string` as an array of the column's own type, a uuid or an enum it was never told of included; other element types depend on what is registered. An application's own `ant.In` is written as before, since its values are not known to be keys. A test that matches the SQL of an Include with sqlmock sees the new form.

The rows are matched to their parents through indexes into one slice, not a map of pointers, so a parent costs no allocation of its own.
