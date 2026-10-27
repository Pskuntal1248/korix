# Explicit fresh-data adapter

`app.data.seed` admits one declarative SQLite fixture in a graph-owned writable
volume. It is not SQL migration support, a production database connector or an
automatic importer. The same admission and runtime apply to agent runs,
no-agent runs and comparison cases. Unsupported adapters fail before effects.

```yaml
app:
  data:
    seed:
      adapter: sqlite-declarative-v1
      service: db
      volume: records
      database: /data/records.sqlite
      fixture: test/multiservice/seed.json
```

The fixture is JSON `korix/sqlite-fixture-v1alpha1` with named tables, named
INTEGER/REAL/TEXT columns, optional single-column primary key and typed rows.
No SQL or scripts are accepted. Limits: 1MiB, 8 tables, 32 columns per table,
1,000 total rows, 8KiB per cell. NULL primary keys are refused because SQLite
would generate a new identity. Fixture SHA256 is recorded and rechecked between
admission and execution. Private row values are not copied into seed evidence.

Before ANY service starts, the controller verifies the volume's managed/run
labels and no attached containers, then runs a fixed Python SQLite helper
without a network, host bind, caller script or caller SQL. It has a read-only
root filesystem, dropped capabilities, no-new-privileges, CPU/memory/PID limits
and only that run's writable volume. All graph volumes use volume-nocopy.
The helper needs root inside its container to create the new volume file;
this is not a hostile-code sandbox certification. The fixed helper image is
currently `python:3.12-alpine`, a mutable tag, NOT a pinned identity.

The helper refuses any existing volume contents, creates its DB exclusively,
inserts using parameters in a transaction, checks counts and integrity, closes
and separately reopens read-only to compare every cell. Failure prevents app
startup and leaves the attempt unscored. Interrupted/failed state is never
silently deleted and retried. The normal run-scoped teardown removes resources;
a repeat must create an independent run/volume, not reset production state.
`data-seed.json` durably records hash/count/status/readback, not row data.

Seed-time readback does not prove preservation after a fault or repair.
Independent hidden app/data checks and preservation assertions still do that
within their declared scope. No complete reproducibility claim follows from a
fixture hash alone: source/image/agent pinning remains incomplete and comparison
`comparable` remains false. The graph adapter still needs HTTP readiness on each
service, including this synthetic SQLite-over-HTTP fixture. PostgreSQL/MySQL,
external volumes, shared seed volumes and arbitrary migration commands are not
yet supported.

Automated evidence: actual Python/SQLite tests seed two fresh directories,
read values, mutate one and refuse same-path reseed; nonempty state is retained;
strict schema, forged plan and containment checks; fake-Docker tests verify
seed-before-service ordering, nocopy/resource restrictions, wrong labels,
attached volume, inspect failure, helper failure and invalid readback refusal.
These are not real-Docker or generic own-app end-to-end proofs.
