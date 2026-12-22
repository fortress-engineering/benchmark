# Commercial network

Large combines the Moderate retail module with an independently writable network.
The two Go modules have separate process lifetimes. The [handoff](cutover/README.md)
retires the old writer and carries one attested order into the new authority.
It assumes an honest exporter and an exclusive cut. There is no online bidirectional replication.

The customer is a commercial distributor that also repairs, assembles and rents
goods. Each row below describes a separately committed authority. The
[common contract](contract.md) specifies quantities, results, defaults and
the order in which rules are applied. Read the individual specifications for
reserved identities, wider value ranges, effective dates and versioned rows.
[The responsibility register](responsibilities.txt) assigns service and operation
to one primary policy group. Keep the effect on other groups as separate evidence.

| Authority | What can change or fail independently |
|---|---|
| [Merchant](contract.md) | Allocate frozen net and tax, authorize returns, book parcels, reserve funds, clear and reverse transfers, reconcile statements, close and amend periods |
| [Warehouse](contract.md) | Share capacity across SKUs, control quarantine and disposition, refuse moves against reserved units, freeze sites and post counted differences |
| [Purchasing](supply.md) | Choose suppliers under commitments, compete bids, book receipts, reconcile invoices and release exposure after settlement |
| [Sales](sales.md) | Control credit and offers, commit discounts, allocate and deliver orders, manage invoices, collections and eligibility for return |
| [Repairs](service.md) | Enroll devices, apply coverage and recall decisions, allocate parts, schedule work and recover costs |
| [Production](plant.md) | Revise recipes, plan, consume inventory, inspect, publish finished goods and retain cost history |
| [Ledger](ledger.md) | Verify journals against external facts, enforce approvals and budgets, trace corrective postings and close periods |
| [Fleet](fleet.md) | Book routes and equipment, monitor cold cargo, control terminal capacity, allocate costs and adjudicate claims |
| [Subscription](subscription.md) | Activate metered services, rate usage, handle disputes and post receipts to the merchant |
| [Assurance](assurance.md) | Trace exposed populations, contain affected stock, issue notices and authorize relief |
| [Rental](rental.md) | Control asset custody, competing reservations, maintenance, hire income, deposits and depreciation |
| [Scheduler](scheduler.md) | Honor dependencies, compete for leases, fence late workers, deliver idempotent actions, retain failure and redrive history |
| [Counting office](count.md) | Plan stock counts, reconcile independent observations, investigate differences, post only against the observed balances |

Bank and carrier are external deterministic peers. Each has persistent,
independently observable effects. The bank can use either a journal or a
register in a fresh store. Provider replacement here means a second physical
representation implementing the same contract. Switching an active bank store
between formats is outside scope.

## Architecture and isolation

The projection copies one Go profile to network, adds wire and materializes
the corresponding Moderate orders module. Only the transport, store envelope,
caller routes, peer simulations and controlled failure injection belong to
wire. All other application rules and the contents of each service snapshot
are profile owned. No Go treatment imports the others. The inherited order
modules keep their original shared inputs. The cutover utility, independent
Python models, example histories, fault controls, scripts and other profiles
stay outside the projection.

* Conventional Go uses direct package functions, records and procedural
  orchestration. Larger responsibilities may have their own packages.
* Hexagonal Architecture exposes use through ports, translates the outside
  protocol and routes external requests through adapters. Inspect how much
  of each model its ports expose.
* Clean Architecture separates policy from use cases and translates through
  outer adapters. Check import direction and where actual decisions occur.
* Domain-Driven Design uses context-specific models and aggregate decisions
  with application coordination. Check invariant ownership and context
  translations even where the Go representation exposes fields.

The profiles overlap legitimately. Require an independently defensible
implementation of each profile, not exclusive design patterns. Review
specific responsibilities and every production path twice. Preserve hash,
role, justification, coupling concerns, disagreements and adjudication.
A file with no observed function entry needs explicit static justification.
Separate static evidence from behavioral witnesses. Never infer an advantage
from a package count.

## Input and recovery

Use a fresh writable local directory per history, shared only by contenders
in that history. Feed network one JSON object per line with Service alongside
command fields. Expect Code and Rows per response. Use 64-bit machines. The
harness may add Fault (offline or lost), Cut (contact, peer, before, prepared
or after) or Format (1 for old storage). Version controls the response alone.
For example, feed these three lines to network.exe.

```jsonl
{"Service":"warehouse","Op":"site","ID":"A","Units":8}
{"Service":"warehouse","Op":"receive","Site":"A","SKU":"part","ID":"lot","Units":3}
{"Service":"warehouse","Op":"stock","Site":"A","SKU":"part"}
```

The final Rows map should contain part with value 3:0:0:0:5:open. The
transport checks the logical caller. A command holds the stable service
lock through its own commit. Nested calls take locks in one direction.
Each callee commits independently. A lost acknowledgement can leave an
external effect with no corresponding caller commit. Keep the intent,
reconcile or retry by identity, then check stock, revenue, cash and peer
history. There is no distributed atomic rollback.

Format 1 checks the opaque payload. Format 2 binds payload, service and
generation. A successful modern command upgrades old storage. A staged
write is flushed before replacement. Qualification covers local process
interruption. Power failure, compromised writers, network file systems,
arbitrary peer corruption and interchange of profile-private state are
outside scope. A digest checks integrity relative to a trusted pin.

## Offline evidence

Run `python -B -m commerce.evidence VALIDATED NEW_RESULT` from the repository
root with a private evidence directory and an unused output path. Replay checks
both Large builds, the Moderate orders source and executable, the route census,
all 33 handoff probes per profile, and both limits runs. Earlier network
observations apply only when the network source and both platform binaries
match the final build. The shared capacity and per-file review checks in
`research.evidence` are separate requirements for qualification.
