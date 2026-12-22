---
id: 264
title: "Tracked rows get entries when something asks for one"
area: performance
status: active
tags: [tracker, Entry, Snapshot, batch, wake, Clean, PostponeMin, memory, Include, LoadRelated]
issues: [532, 138]
related: [107, 108, 121]
changed_by: []
code: [internal/track/pending.go, internal/track/track.go, internal/meta/meta.go, track_unit.go]
tests: [internal/track/pending_test.go, tests/property/tracker_test.go, tests/benchmarks/budget_test.go]
---

# 264. Tracked rows get entries when something asks for one

**In short:** a tracked load of eight rows or more keeps a packed copy of them, and the tracker makes entries from it only when an operation needs one; a save with nothing changed needs none.

## Decision

A tracked read took twice the memory of an untracked one (#532). Most of that was not the snapshots but the entries and their places in the tracker's maps, for rows that are mostly never written.

A load that can only add entries is kept as a batch: a packed copy of its rows, a pointer to each, and the count each entry would have had. `wake` makes the entries of every batch, in order, from the copies and never from the rows, which the application may have changed since. Every method of the tracker that reads its entries calls it first, so nothing but the time depends on it. `SaveChanges` and `HasChanges` first ask `Clean`, which compares the batches with the rows in place, and stop there if nothing changed.

A load is tracked at once, as before, if the tracker holds or may hold a row of its model, if it returned a row twice, if a key is NULL or of several columns, or if a callback wants each entry. An Include is kept as a batch only beside the batch of its parents, and not with nested includes.

**Packed copies.** A `time.Time` takes 24 bytes and a column's rows share a zone, so a copy holds nanoseconds in 8 and the zone once. A time outside 1678 to 2262, one with a monotonic reading, or a second zone in the column sends the load the old way.

The rows of a query are held by a pointer each, 8 bytes a row, and not as runs of rows that follow each other: two allocations can be neighbours, and an address worked out from the first keeps only the first alive.

Rejected: hashes in place of snapshots, as `Original` would have nothing to return and a collision would lose an edit; and waking one row at a time, as which instance is the first of its row depends on the order of all of them.
