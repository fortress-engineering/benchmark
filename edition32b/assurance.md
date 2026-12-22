# Product assurance and remediation · revision 1

Register assurance using contract.md. This authority manages incident
containment across production, sales, warehouse, device service and
merchant cash. All peer requests use current projections. One peer per
step. Propagate errors except offline or lost always give deferred. Days
1..365000, start at 1. Values integer base cents. Dash for absent keys,
zero for absent numbers. Q~ reservations, dispatches, cancellations and
payouts belong exclusively to assurance. Warehouse stock is pooled.
An exposure is a **candidate** match, never an assertion of genealogy
beyond the factory. Immutable captures preserve observation dates.

## Containment and recall scope

* advance Day — today < Day <=365000 else stale.
* incident ID Ref SKU Kind Actor — new incident about material lot
  Ref and finished SKU. Kind advisory, major or critical (invalid).
  Read plant trace Ref. Freeze every matching SKU job and sum its
  Stocked quantity. Require nonzero sum (unexposed). Record reporter
  and day. Status investigating. One incident per lot/SKU (duplicate
  before read). A later production release requires manual review
  outside this bounded incident.
* scope ID — incident map of matching Job ID to frozen
  Consumed:Status:Good:Stocked. Include nonstocked matches.
* authorize ID Actor Amount Day — investigating. Actor not reporter
  (forbidden), positive capped amount per compensable unit (<=100000)
  and deadline Day >= today (invalid). Advisory does not permit cash
  but records same cap. Mark active. Record coordinator.
* dismiss ID Actor — investigating, different from reporter (forbidden),
  mark dismissed. Preserve scope.
* case ID — row Lot:SKU:Severity:Reporter:Status:Opened:Coordinator:Deadline:Cap:Scope.
  Last field is frozen total Stocked. Version 1 ends at Opened.
* alert ID Ref Key — new outreach bulletin on active incident Ref.
  Key existing service bulletin, read via service bulletin Key. Require
  SKU matches (mismatch), active and covers through deadline (expired).
  One alert per incident and service site (duplicate). Freeze site.

## Remediation by population

Site holds and customer notifications draw from the same maximum number
of exposed units. Never increase this maximum because an intervention
succeeded. Advisory may use notifications but no warehouse destruction.

* hold ID Ref Site Units — new local intention on active incident Ref,
  major or critical only (excluded). Positive Units <=10000 (invalid)
  within unassigned scope (excess). Status requested. Irrevocable
  until disposition. Do not create overlapping external reservations.
* isolate ID — requested hold, warehouse reserve ID=Q~holdID Site,
  incident SKU and Units. Duplicate recovers. Mark held. Held retries ok.
* grade ID Actor Kind — held hold, Actor neither coordinator nor reporter
  (forbidden), Kind release or destroy, critical requires destroy
  (invalid). Seal irreversible decision. Status graded.
* dispose ID — graded hold, call warehouse cancel on release or dispatch
  on destroy for Q~holdID. Conflict recovers lost confirmation. Mark
  resolved. Resolved retries ok.
* custody ID — hold row Incident:Site:Units:Status:Decision:Inspector.
* notice ID Ref Key — new candidate against existing alert Ref on
  active incident. Device Key cannot appear twice on same incident
  (duplicate). Need 1 unassigned unit (excess). Read service device Key.
  Require active and order starts with S~ (excluded). Store device,
  owner, sale ID stripped of prefix, day and status proposed. An order
  from the primary shipped-order cut is ineligible.
* screen ID — proposed notice, read sales progress of recorded sale.
  Must be exported (waiting). Freeze offer ID and advance to screening.
* identify ID — screening notice. Read sales offer ID. If SKU matches
  mark notified and record today. Otherwise mark excluded and return
  scope unit. Always succeeds on valid peer row.
* acknowledge ID Actor — notified, recorded owner (forbidden), status
  acknowledged. No ownership transfer after the observation changes
  that contact mandate.
* verify ID Ref — acknowledged notice, read service case Ref. Matching
  device, recorded owner, bulletin ID and site (mismatch), closed
  (waiting). Record repair ticket and actual close day. Mark remedied.
  Cannot reuse same repair ticket within this incident.
* noticeview ID — row Alert:Device:Owner:Sale:Offer:Status:Notified:Ticket:Close.
* escalate ID Actor — notified or acknowledged, coordinator (forbidden),
  today strictly past deadline (early), once per notice (duplicate).
  Flag escalation without changing status. Compliance duty stands even
  if owner responds later. No presumption of consent.
* compliance ID — incident row Scope:Free:Held:Destroyed:Released:AtRisk:Resolved:Late:Escalated.
  Held includes requested, held and graded counts. AtRisk counts open
  notices, excluding excluded. Resolved counts remedied notices.
  Late counts remedied after deadline or still open after deadline.
  Escalated counts flags including on remedied notices.

## Customer relief and closure

* relief ID Ref Actor Amount — new grant on remedied notice Ref of
  active incident. Major or critical (excluded), one grant per notice
  (duplicate), coordinator only (forbidden). Positive Amount <= cap
  else invalid. Mark proposed.
* approve ID Actor — proposed grant. Actor not reporter, coordinator
  or notice owner (forbidden). Persist approved with approver.
* issue ID — approved grant. Call merchant payout ID=Q~grantID Amount
  and Actor=approver. Duplicate recovers. Mark issued. Issued or paid
  retries ok. Other writers can authorize, send and reconcile but
  cannot void or reverse reserved payouts.
* settle ID — issued. Query merchant payment Q~grantID. Require settled
  (waiting), payout of recorded amount and same originator (disputed).
  Record paid and settlement period. Paid retries ok.
* grant ID — row Notice:Amount:Status:Approver:Period.
* cost ID — incident row Proposed:Approved:Issued:Paid:Unprovided.
  First four = amounts by grant status, disjoint. Last = cap times
  number of remedied notices without grant for major or critical.
* audit ID Ref — new audit ID for any incident Ref. Freeze today,
  incident status, full compliance and cost views. No state change
  to incident. No retroactive change after closure.
* evidence ID — row Incident:Day:Status then compliance then cost
  fields separated by colons. Version 1 omits cost.
* close ID Actor — active incident. Independent reviewer neither
  reporter nor coordinator (forbidden). Require no held stock, open
  notices or unpaid grants (pending). Critical additionally requires
  fully assigned scope and no unprovided relief (incomplete). Freeze
  status closed. No relief for an advisory.

New notices and holds may be allocated through and after the deadline
while active. Date comparisons are by common business date even when
authority clocks differ. Reuse check at verify follows notice status and
precedes peer read (duplicate). This system certifies only the frozen
snapshot. Pooled placement makes it impossible to identify all actual
end users of a lot. Do not interpret an equal count as a perfect recall.
