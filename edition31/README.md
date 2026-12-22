# Edition 3.1 · architectural scale

This is an offline research population. It extends the [dispatch application](../edition3/contract.md) under a [common contract](contract.md). Earlier editions retain their original definitions and identities. No assignment, observation, result or release authority travels with a public export.

## Design

One serial merchant journal supports four cumulative product scopes. The tier names are design targets. Reading a tier name as a validated repository size, throughput class or organizational scale would overstate the design.

| Scope | Added responsibilities | Examples of dependence |
| --- | --- | --- |
| Small | Service eligibility, allocation, approval, replacement, withdrawal | Shipping permits a warranty. A retail return prevents a subsequent exchange. |
| Moderate | Customer exposure, quotations, currency, tax, deposits, reconciliation, collection and close | Changing the settlement rate affects realized exchange differences. Unmatching must restore the previous residuals. |
| Large | Depot capacity, dated stock, reservations, transfers, recalls, reverse logistics and forecasting | A reservation reduces available units. Expiry can interrupt dispatch. A return can fail for lack of room. |
| Enterprise candidate | Scoped authority, contracted supply, assembly, genealogy, remittance, retry and audit | Delegation revocation affects leases. A quarantined component can prevent output. Reconciliation and certification govern export. |

The external journal host, upstream data and qualification tools stay outside authored production measurements. Each treatment is inspected after export and formatting. [Exports](exports.py) apply handwritten overlays to that profile's own previous code and reject ambiguous anchors. Shared code comprises boundary value declarations, common directory handling inherited from Edition 3 and public contract tests. The vocabulary of the wire records can influence internal representation. No shared order policy engine, generated policy code, per-operation file quota or topology target is used.

Conventional Go keeps direct store methods. Hexagonal keeps policy behind command and persistence ports. Clean splits orchestration, entities and adapters. Domain-driven uses commerce to coordinate domain-owned state. Read the [fidelity protocol](../edition3/fidelity.md) with the current [owner and import rules](scale.py). Check borrowed state, mutable references, conversion work, oversized coordinators, thin files, shared vocabulary, duplicated policies and unequal burdens. A reachable method alone does not justify a separate file. Record alternatives and disagreements. Treat package direction and substitutability as complementary checks.

## Commercial grounding

These are independently specified synthetic rules. The commercial systems serve as sources of failure modes and responsibilities. Their implementations are outside the experiment. Continue to use the [earlier source inventory](../edition3/sources.md) for the inherited domains.

* [ERPNext credit controls](https://docs.frappe.io/erpnext/credit-limit) and [payment reconciliation](https://docs.frappe.io/erpnext/payment-reconciliation) motivate customer limits, partial allocations and unapplied receipts. [Closed periods](https://docs.frappe.io/erpnext/payment-reconciliation-problems), [multiple currencies](https://docs.frappe.io/erpnext/multi-currency-problems) and [accounting entries](https://docs.frappe.io/erpnext/accounting-entries) motivate close barriers and balanced postings. A [rounding issue report](https://github.com/frappe/erpnext/issues/51159) informs residual tests. These tests use the contract's own integer arithmetic.
* [Odoo expiration and removal rules](https://www.odoo.com/documentation/19.0/applications/inventory_and_mrp/inventory/product_management/product_tracking/expiration_dates.html) and an [expired inventory report](https://github.com/frappe/erpnext/issues/19029) motivate expiry at dispatch and deterministic batch selection. [ERPNext material consumption](https://docs.frappe.io/erpnext/material_consumption) motivates work in progress and batch provenance. Issue reports guide test design and do not establish a current upstream defect.
* [Stripe delivery guidance](https://docs.stripe.com/webhooks) motivates handling repeated deliveries and delayed acknowledgements. The simulated export uses explicit lease attempts and a manually advanced clock. There is no operating third-party integration.

## Reproduce public qualification

Follow the [Edition 3 prerequisites](../edition3/README.md) including pinned vendor ZIPs, local container images, database and native Go toolchain. Use a clean Git archive on Windows and new absolute paths outside the tree. CACHE contains the two verified archives. OUT is disposable trusted reference output. ARCHIVE is a fresh restricted shelf. None may be a subject directory. Only the rehearsal uses scripted controller input. No command requires a model.

    python -B -m unittest discover -s edition31 -v
    python -B -m edition31.qualification CACHE OUT
    python -B -m edition31.mutations OUT
    python -B -m edition31.propagation CACHE OUT
    python -B -m edition3.rehearse OUT ARCHIVE

For one treatment run `python -B -m edition31.exports CACHE large clean NEW_DIRECTORY`. Run previous regression suites separately. Never run trusted host checks on a submission. Keep support logs, per-file reviewer ledgers, reserved histories, control scripts and answer keys in private custody. [Assessment protocol](assessment.md) defines evidence requirements and interpretation.
