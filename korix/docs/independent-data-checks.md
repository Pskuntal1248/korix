# Independent structured data checks

HTTP200 and a matching substring do not prove preserved data. Hidden HTTP
checks can now use `jsonEquals` or `jsonRecords` instead of `bodyContains`.
These run through the same baseline, symptom, preservation and grade stages;
agent submit and repair command success never supply their verdict.

```yaml
checks:
  - id: preserved-orders
    type: http
    target: db
    path: /orders
    jsonRecords:
      keys: [id]
      expected: '[{"id":1,"amount":120,"status":"paid"}]'
      allowAdditional: true
preserve: [preserved-orders]
```

`jsonEquals` compares the whole JSON value: object order is ignored, array order
is significant, strings/bools/null remain distinct and numbers are compared
exactly without float64 rounding (1 and 1.0 are equivalent). Duplicate object
members, trailing documents, invalid JSON, excessive nesting/number precision
and response bodies larger than1MiB are refused. A truncated matching prefix
cannot pass. No expected/actual row content is placed in JSON mismatch details.

`jsonRecords` requires a top-level array of objects and1..8 stable scalar identity
keys. All original records and ALL their fields must survive unchanged. Record
order is ignored. Duplicate identities are always refused, including duplicate
additional records. `allowAdditional: true` permits unrelated new work; false
requires the exact record set. Empty expected arrays and missing/NULL/complex
identities are refused. Limits:1000records,1MiB,32nesting levels,256numeric-text
characters and exponent magnitude<=1000. Adding fields to an original record
fails the strict content check; choose a stable application projection rather
than including timestamps or volatile fields. Composite identities are supported.

This is inspired by SREGym's owning `GiteaDatabaseRecoveryOracle.compare_records`
and stable snapshots: test business identity/content, allow explicit fresh work,
reject loss/change/duplicate identities. Korix does NOT reproduce that oracle's
PostgreSQL replicas, backups, git inventories, acknowledged write journals or
checkout transactions. Declared HTTP responses are only one evidence channel;
a faulty endpoint could still lie. Domain-specific independent DB/storage and
transaction oracles remain work. No generic data-correctness claim follows.

The explicit seed fixtures now require exact direct DB-service JSON values,
including the second declared record. They cannot pass on the app's seed-v1
substring alone. Actual SQLite tests, JSON oracle unit/HTTP regressions and fake
runtime flow tests pass. Real-Docker seed/process gates remain unverified here.
