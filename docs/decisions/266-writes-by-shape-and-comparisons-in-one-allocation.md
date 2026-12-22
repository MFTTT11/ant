---
id: 266
title: "Writes of one row keep their SQL, and a comparison is one allocation"
area: performance
status: active
tags: [shape-cache, writeShape, SaveChanges, qb.CompareValue, qb.CompareOf, track.Entry]
issues: [138]
related: [107, 108, 265]
changed_by: []
code: [query_plan.go, track_unit.go, qb/qb.go, dialect/render.go, internal/track/track.go]
tests: [query_plan_internal_test.go, tests/benchmarks/allocs_test.go, tests/benchmarks/budget_test.go]
---

# 266. Writes of one row keep their SQL, and a comparison is one allocation

**In short:** the UPDATE or DELETE a save sends for one row is kept by shape, as decision 108 keeps reads and inserts, and `ant.Eq` and the others hold their value next to their node.

## Decision

**Writes by shape.** The SQL of a save's write of one row depends on whether it is a DELETE, the columns it sets, in order, on what it checks (the tokens, or the version of an untracked copy), on which of those it compares with NULL, and on whether the database moves the version on. That is `writeShape`. An UPDATE of more than eight columns, or a model with a filter that reads the context or binds a value, is rendered each time. A batch (decision 265) is always rendered, since its SQL depends on how many rows it has.

**Comparisons.** `qb.CompareValue` puts a comparison and its bound value in one allocation and returns a `*qb.Compare`. A `*qb.Compare` means what a `qb.Compare` does wherever a condition is taken, and `qb.CompareOf` reads either, as `qb.ParamOf` does for values. Code outside ant that looks inside conditions with `c.(qb.Compare)` should call it instead.

**A smaller entry.** A tracked entry holds its key without its model, which it has already.

Not done: the relation records of an entry behind one pointer. It would save 8 more bytes for each entry and cost an allocation for each parent of an Include, and since decision 264 most rows never get an entry.
