# Retail applications

Each directory under `small/` and `moderate/` is one complete implementation of [the retail command contract](contract.md). Both scales use the Go module `orders`, with one serial JSON stream per process. Every export contains exactly one architecture and its own developer guide and tests. Make changes directly in the selected source tree.

| Arm | Small production Go files | Moderate production Go files | Policy boundary |
| --- | ---: | ---: | --- |
| conventional_go | 6 | 42 | Direct calls to store and operation functions |
| hexagonal | 10 | 45 | Application ports with separate memory and stream adapters |
| clean | 10 | 53 | Entities and use cases inside gateway and presenter boundaries |
| domain_driven | 10 | 59 | Domain aggregates coordinated by a commerce desk |

Small covers the catalog, orders, fulfillment, notices and warranties. Moderate adds regional dispatch, governed service claims, supplier receipts, credit, invoicing, treasury, warehousing, assembly and reporting. The count includes authored data adapters. It excludes tests, documentation, Go module metadata, operational tables, licenses and controller code. Neither scale simulates concurrent writers or supplies a durable database in the exported executable.

## Run one application

Use Python 3.11+ from the repository root and install Go 1.25.0 for the local 64-bit platform in advance. A clean Small export works with an empty cache. Moderate needs the two pinned ZIPs in the cache to populate the Go embed directories.

```sh
python -B -m retail.exports export .private/three small clean .private/small-clean
python -B -m retail.exports export .private/three moderate hexagonal .private/moderate-ports
cd .private/moderate-ports
go test ./...
go run .
```

Send one object per line, for example `{"Op":"report"}`. End the stream at EOF. Destination directories must be new. The controller calls `retail.exports.export(cache, scale, arm, dest)` and uses `goenv()` for the offline Go environment.

## Operating data

Prefer the preserved `address.zip` and `intl.zip` from the private cache. To explicitly fetch missing archives with network access, run `python -B -m retail.exports acquire .private/three`. The downloader and exporter both verify SHA-256 against the exact [commit and archive pins](exports.py) for Commerce Guys [Addressing](https://github.com/commerceguys/addressing) and [Intl](https://github.com/commerceguys/intl). A repacked ZIP fails verification. Restore the original bytes in that case. Acquisition never replaces an existing file.

Moderate includes 1,265 upstream country, subdivision, currency and language JSON tables plus both original MIT license files under `internal/tables/`. Preserve upstream attribution and review redistribution terms before any release. Export and verification are offline.

## Verification

```sh
python -B -m unittest retail.test_retail
python -B -m retail.qualify .private/three .private/retail/replay .private/retail/report.json
```

The fast suite needs only Python. Full verification reads an existing private directory containing `small.jsonl`, `moderate.jsonl`, `small-cuts.json` and `moderate-cuts.json`. Each history line contains an array of commands and an array of expected replies as a pair. The intervention files map names to records with commands and replies. Copy these four files from the retained private evidence when restoring. Keep them out of agent exports and Git. Choose a fresh output filename.

[Baseline identities](baseline.json) bind the historical file inventories, native test names, session counts, complete ordered histories and intervention records. The inventory is the canonical SHA-256 of the map from relative paths to SHA-256 of file bytes. Verification checks the current Clean warranty and presenter corrections against the explicit [before and after hashes](boundary.json), then reconstructs the original inventory using the old hashes and recorded README hash. Each presenter now receives a detached response. The exchange entity owns warranty records. All unlisted source files, tests, module metadata and data must still match byte for byte. Current export identities are recorded separately. Historical outcomes never transfer on this basis alone.

The independent Python oracle composes a [sales ledger](ledger.py), [market and procurement model](market.py) and [transactional service model](oracle.py). It projects obligations from receipts and orders, validates rejection atomicity, and checks monetary, inventory and delivery invariants. Verification recomputes every expected reply before exercising Go. Each application runs its native test roster, vet and a trimmed build. An external test driver runs the full session corpus in a temporary copy and is removed before the final source check. Intervention probes use fresh executable processes and compare every JSON reply.

| Scale | Sessions per arm | Commands per arm | Process probes per arm | Native tests per arm |
| --- | ---: | ---: | ---: | ---: |
| Small | 301 | 3,723 | 4 | 5 |
| Moderate | 1,682 | 18,076 | 25 | 13 |

These are deterministic regression populations. Successful replay establishes compatibility on the tested inputs. Live work, assignment sensitivity, durable transport and eligibility for comparative research require separate evidence.
