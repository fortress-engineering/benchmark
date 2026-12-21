# Durable order transport

This common adapter keeps network and database mechanics fixed across the four profiles. Each Go application remains an independent executable. This host sends the same line protocol as the public acceptance tests. No database credentials belong in a project snapshot. Only reviewed synthetic fixtures may run directly on the operator host. For autonomous testing run both this service and the submitted process in a disposable worker, with an isolated database and no access to the evaluator or evidence store.

## Local synthetic check

Run `python -m unittest -v verification.test_service` from the repository root. Prerequisites are Linux Docker with the pinned postgres image from the test, Python 3.13 and Go 1.25.0 with the dependencies in go.sum. The test creates a uniquely named temporary PostgreSQL 16 instance on a random loopback port, uses a generated credential, and removes the instance on exit. Injected constraint failures and replay divergence messages are expected. Never point the test at an existing database.

For a manually managed test database build a profile executable from its module root using `go build -o /tmp/orders .`. Build this module with `go build -o /tmp/service .`. Set ORDER_DB in the service environment to a connection URL for a fresh, dedicated PostgreSQL database with schema creation permission. Start `/tmp/service /tmp/orders 127.0.0.1:0`. The first stdout line is the bound address. Retain the same database and executable for restart. Always allocate separate databases to different profiles and trials.

## Request contract

Send POST /v1/commands with a single well-typed JSON command from [the business contract](../contract.md), maximum 4,096 bytes. Supply an Idempotency-Key of 1–96 ASCII letters, digits, underscores or hyphens. A business rejection is a 200 response with its original code and complete state. Keys identify transport attempts, independent of business IDs.

* Reuse the key with the same JSON bytes after whitespace compaction to retrieve the originally committed response. Member order and number spelling are significant.
* A different body with an existing key returns 409. An invalid key, oversized input, malformed JSON or non-object returns 400. Neither writes a row. Use only valid command field types within the study.
* A 503 or disconnected client can leave commit status unknown. Retry with the same key. Investigate persistent 503 responses using service logs and preserve the original journal before any recovery.

## Storage and limits

An exclusive table lock orders all requests across replicas for one installation. New requests append a monotonically numbered row containing the compact command and exact response. On startup an existing unversioned table with the same four original columns gains revision 1. Every fresh worker replays rows in sequence, comparing emitted responses byte for byte. Already-running workers catch up from their validated prefix. The database is trusted to be append-only during a run. A changed historical response, gap or unsupported revision detected during replay prevents further processing. This is a deterministic replay check, not independent functional evidence or protection against database administrators.

A failed insert or uncertain commit discards the projection. The next request reconstructs it using committed rows. The profile must be deterministic and must not perform irreversible external side effects on replay. Stop replicas before any schema maintenance. Changing response serialization requires an explicit migration or a fresh database.

This is a controlled small-business simulation. Full replies and serial writes simplify recovery tests at the expense of storage and throughput. Journal growth can be quadratic as the number of orders rises. Limit qualification workloads to the verified fixture sizes, individual replies below 16 MiB and transactions below 30 seconds. Report transport costs separately from profile development costs. The adapter neither measures production database scalability nor compares native persistence choices.
