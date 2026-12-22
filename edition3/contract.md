# Dispatch network · contract 3.0

A merchant runs one serial order journal per independent store. Keep the [order and fulfillment rules](../application/contract.md), including the order of error checks. Preserve the [durable HTTP envelope](../application/service/README.md). The common host provides serializable replay, exclusive idempotency keys and atomic recording. Each profile must implement its own application policy. Agent snapshots exclude the host, comparison trees, private controls and history. A new tier inherits earlier operations. Preserve supported old transcripts, including exact replies for streams that do not address newly assigned operations or newly covered destinations. Pin each store to its directory release. Revalidate the entire prior journal before changing a binary. Divergence requires migration, never reinterpretation.

Identifiers are case sensitive, money uses integer cents and the command domain remains bounded as in v1. Roles and Actor identify the upstream authenticated desk and operator in this simulation. No personal data. Serial commands only. Error codes are ordered below. Every rejection preserves the prior observable state. New state maps are omitted when empty. There is no additional revenue or stock movement from the extension operations.

## Regional fulfillment · moderate

A paid purchase can ship as before or enter managed delivery. A managed order must have exactly its ordered units in active parcels to ship. Apply this check after status and hold checks. Otherwise return incomplete. Keep all manifests for audit, including cancelled and returned orders. Terminal quantities have no operational reservation. The first parcel fixes the route until all parcels are removed.

- route, pack and unpack require an existing ID (unknown_order), then status paid (conflict). Holds affect dispatch only.
- route requires zero packed units (conflict). Resolve the Country in the Locale country directory, and Region in the subdivision Book (default Country). The file's country_code must match Country. Use exact logical keys, with no path traversal, case folding or locale fallback. Missing label or key gives destination. Replace Routes[ID] with Country, Region, localized Label and Area (subdivision name, else region key).
- pack and unpack require a route (unrouted), then a nonempty globally unique active Parcel key (empty gives invalid). For pack, an occupied key gives duplicate. Require Units positive and at most the order's unallocated units (capacity). Save Parcels[Parcel] with ID and Units. Unpack removes only this order's matching parcel or returns unknown_parcel.

## Multimarket after-sales · large

A delivered shipment may need service even after a merchandise return. A goodwill award is distinct from a refund. Denial releases reserved value. Settled awards permanently count against the sales line. Currency is a display denomination for the service desk. The numerical unit remains one internal point per cent of the original sale, with no exchange or payment implied.

- claim requires an existing order (unknown_order), shipped or returned (conflict), a route (unrouted), nonempty Case and Actor and positive Points (invalid), unused Case (duplicate), then a translated Currency name for Locale (denomination). Require total points on that order excluding denied claims, including this one, at most order Total (capacity). Create Claims[Case] with ID, Actor, Points, localized Currency name, Due equal to current day plus seven, Status open.
- deny, approve or redeem require an existing Case (unknown_case). Deny or approve from open, redeem from approved, otherwise conflict. Deny or approve requires a nonempty Actor different from the claimant and Role service through Due inclusive or supervisor later. Only the original Actor may redeem. Failure gives forbidden. Set Status denied, approved or redeemed respectively. Return never silently deletes a service record.

## Enterprise network

Independent regional budgets and payments control operate alongside legacy ungoverned service. Approvals consume reserved capacity only once and remain attributable across teams. Returned goods enter an inspection and disposition workflow before any claim to supplier recovery.

- budget sets Budgets[Country] to Points. Require Role treasury and nonempty Actor (forbidden), listed English country and Points in 1..1,000,000,000 (invalid), and no reduction below all non-denied claim value for that market (capacity). New claims also check that remaining balance after the order cap (budget). When approving in a governed market, record Reviewer and move to audited instead of approved. Denial stays final. Previously approved cases remain valid.
- countersign requires an existing Case (unknown_case) in audited (conflict). A nonempty payments Actor distinct from both claimant and Reviewer (forbidden) authorizes redemption by moving to approved. Preserve Reviewer.
- interpret records Languages[Case] as the localized Language name in Locale. Require existing Case (unknown_case), open status (conflict), requester Actor (forbidden), then a supported nonempty name (language).
- inspect requires a returned order (unknown_order then conflict), nonempty quality Actor (forbidden), no previous inspection (duplicate), Units in 0..order quantity (invalid). Save Inspections[ID] with Inspector, Damaged and zero Recovered. This classifies the returned consignment without making a second stock adjustment.
- recover requires that inspection (unknown_inspection), a nonempty supplier Actor other than Inspector (forbidden), and positive Units at most Damaged minus Recovered (capacity). Increase Recovered in the same record. Partial recovery is permitted.

### Procurement, receiving and matching

A nonempty Actor is checked first (forbidden). Except on purchase, require an existing PO (unknown_purchase), then the listed Role (forbidden). The projected Purchases and Lots maps omit no fields within a record. Absent strings and amounts start empty and zero.

- purchase requires buyer, listed SKU (unknown_product), nonempty Supplier and PO, Units and Price each in 1..1,000,000 (invalid), unused PO (duplicate). Store SKU, Supplier, Buyer equal to Actor, Units and Price. Status draft.
- authorize or void requires manager distinct from Buyer (forbidden). Accept drafts only, plus void of approved purchases with no receipts (conflict). Record Approver and Status approved or void.
- receive requires receiving, approved status (conflict), nonempty Lot and positive Units within remaining quantity (invalid), then unused lot key (duplicate). Record PO, Receiver and Units. Increase Received. Quarantine the entire lot.
- grade requires quality, Lot belonging to PO (unknown_lot), a different Actor from Receiver (forbidden), ungraded lot (conflict) and Units from zero to the lot size inclusive (invalid). These are the accepted units. Enforce the original lifetime stock ceiling (capacity). Atomically credit stock, store Inspector and Accepted on the lot, update purchase Accepted and Rejected and set Status graded once the full purchase is classified. Zero acceptance credits nothing.
- invoice requires payables and graded status (conflict), nonempty Bill and Amount equal to Accepted times frozen Price (mismatch). Bill must be unique per supplier (duplicate). Store Bill and Invoiced equal to Amount, Status invoiced.
- settle requires treasury distinct from Buyer and Approver (forbidden), then invoiced status (conflict). Set Status settled. Never change sales revenue on these operations.

## Limits and comparisons

Use only requests of at most 4096 bytes, nonnegative bounded time and up to 100,000 commands with responses below the host limit. Data files are complete upstream tables used at runtime. Their bytes and path counts must be reported separately from authored logic. The tiers measure growth within one application family. A combined code and data inventory cannot establish performance on a thousand handwritten Go modules.
