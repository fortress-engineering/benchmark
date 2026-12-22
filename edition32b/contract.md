# Commercial network 3.2B · contract 1.1

The product retains the entire corresponding order application (Edition 3.1
Enterprise candidate). A merchant takes exclusive custody of unreturned
shipped orders from a frozen export cut, with frozen line price and included
tax. No concurrent legacy return rights, prior exchanges or overlapping stock
rights. Pilot 3.2A remains a separate historical API. The network uses a new
contract because implicit banking in a command without a durable intent is
unsafe with independent writers.

## Neutral boundary

Each profile supplies its own Go module **network**, go 1.22, standard library,
main package at root. At export the common transport package network/wire
is added. main calls wire.Run(merchant, warehouse). Each argument has signature

    func(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result)

Types supplied by network/wire

    type Command struct {
        Op, ID, Ref, Key, SKU, Site, Actor, Kind string
        Units, Amount, Tax, Day, Version int
    }
    type Result struct { Code string; Rows map[string]string }
    type Call func(service string, request Command) Result

Previous nil means fresh. Return opaque complete snapshot plus reply. State
encoding and all policy belong to each independent implementation. No shared
policy helpers. Every commit is durable before reply. The host holds a
cross-process exclusive lock on ONE authority for the command, and writes
atomically to a local filesystem. Calls into independent authorities use
their own transactions. Allowed order merchant to warehouse, bank or carrier.
Warehouse never calls merchant. Every single command can be retried.
Delivery attempts can observe offline before contact, or lost after peer
commit. Peer call failures offline and lost always give deferred and leave
local state unchanged. Pass through other peer errors unless specified.
Do not hide retries or send a second request in one command.

Input domain is well typed JSON, at most 10000 commands per history.
Unless explicitly tested below all IDs, references, actors, keys, SKUs, kinds
and sites required by an operation are nonempty ASCII alphanumerics, length
1..24. Unknown Op gives unknown. Missing fields default to zero, unused fields
ignored. Units, Day, Amount and Tax are signed integers within ±1000000,
except order Amount can reach 10^10 and funding can reach 10^10. On 64-bit
platforms. Use one compact JSON object per line under 64 KiB.
Revision 1.1 also supports statement and correct amounts up to 10^12
to cover large transfers. Keep cumulative sums within signed 64 bits.
Error precedence is textual. Missing named resource gives missing,
wrong state conflict, duplicate new ID duplicate, other range issues invalid,
unless stated. Reject with no state change. Successful command returns ok.
Mutations return nil Rows. Read projections are non-nil maps even if empty.
Colon-separated fields in projection values use unpadded decimal and exact
case. Dash means absent identifier. No implicit units, defaults or sorting.

## Independently writable warehouse

Separate namespace, physical inventory starts empty. The warehouse owns
facility capacity, shipment receipts, quarantine, disposition, stock,
reservations and movements. These commands are sent directly to warehouse.

* site ID Units — new facility with positive total capacity. Initially open.
* restrict ID Kind — existing facility, Kind open or frozen. A freeze
  prevents new intake, reservations, dispatch and transfer IN or OUT.
* receive ID Site SKU Units — new inbound purchase ID, positive quantity,
  existing open site (frozen), enough capacity (capacity). Add saleable.
* dock ID Ref Site SKU Units — return receipt. Existing dock ID with
  identical Ref (order), Site, SKU and Units succeeds without another
  receipt even when frozen or disposed. Other ID reuse conflict. Otherwise
  positive units, existing open facility and space as for receive. Add
  quarantine and create pending inspection. Dock and purchase IDs independent.
  Only authenticated merchant calls may dock. Internal caller auth is host-owned.
* inspect ID Kind Actor — existing pending receipt, Kind release or scrap.
  Record final decision and inspector. Remove quarantine. Release increases
  saleable, scrap increases lifetime scrapped and frees capacity. Inspection
  is allowed while frozen. Decisions immutable. Wrong status conflict.
* receipt ID — read dock. One row keyed by ID with
  Ref:Site:SKU:Units:Status:Actor (pending, release or scrap, dash before actor).
* reserve ID Site SKU Units — new reservation ID, positive quantity,
  existing open site, enough free saleable (shortage). Increase reserved.
* cancel ID / dispatch ID — existing active reservation. Dispatch also needs
  open site. Reduce reserved. Dispatch reduces saleable, cancel does not.
  Terminal status cancelled or dispatched. Reuse of terminal ID is duplicate.
* move Site Ref SKU Units — positive units and different source Site and
  destination Ref else invalid. Both must exist then both open. Sufficient
  free saleable at source (shortage), capacity at destination (capacity).
  Transfer atomically. Free = saleable minus reserved. Occupied capacity
  equals saleable plus quarantine summed across all SKUs.
* stock Site SKU — existing site. One row keyed by SKU with
  Saleable:Reserved:Quarantine:Scrapped:FreeSiteCapacity:SiteStatus.
* reservation ID — one row ID with Site:SKU:Units:Status (initial active).

## Merchant · eligibility, allocation and reverse logistics

Period starts at 1. Included tax frozen in cents. All references are
case-sensitive, separate namespaces except shared transfer keys.

* order ID SKU Units Amount Tax — new shipped order ID, Units 1..10000,
  Amount 1..10^10, Tax 0..Amount. No implicit funding. Input is an
  authorized source cut. ID and SKU are the original identifiers.
* request ID Ref Site Units Actor — new return ID for order Ref, existing
  order, positive quantity, sufficient unallocated units (shortage).
  Allocate the next contiguous units. Gross and tax shares are independently
  floor(original component × new cumulative units / original units) minus
  the previous floor, where the two components are **net of tax** and tax.
  Gross = allocated net plus allocated tax. Gross zero gives dust. Retain
  original order, site, requester and authorized quantity. No reallocation
  on reversal. Initial status authorized. An existing identical request
  succeeds idempotently in every state, differing terms conflict.
* collect ID — existing return. If authorized call warehouse with exactly
  dock ID Ref Site SKU Units. On ok record status docked. Later retries ok
  without contacting warehouse. A lost reply allows an identical dock retry.
* confirm ID Actor — existing docked return, Actor different from requester
  (forbidden). Call warehouse receipt ID. Pending gives waiting. Mismatch
  of Ref, Site, SKU or Units gives disputed. Actor equal inspector gives
  forbidden. Both release and scrap qualify the customer. Record status
  approved and immutable disposition, approver and inspector.
* entitlement ID — order row keyed by ID with SKU:OriginalUnits:Remaining:Amount:Tax.
* return ID — row ID with Ref:Site:Units:Gross:Tax:Status:Disposition:Requester:Inspector:Approver.
  Use dash for unknown disposition or actor. Version 1 omits the final four
  fields, ending at Status. Other versions show all. Status progresses to
  reserved, refunded and reversed through finance.

## Merchant · cash and clearing

* fund ID Amount — new deposit ID, positive Amount. Increase cash. No credit limit.
* payout ID Amount Actor — new transfer ID, positive amount and sufficient
  available cash (funds). Create payout with Ref dash and tax 0, status held.
* refund ID Ref Actor — new transfer ID for existing approved return Ref.
  Actor must differ from requester and approver (forbidden). Sufficient
  available cash (funds). Move return to reserved, create held transfer
  using its gross and tax. IDs shared with payouts.
* void ID Actor — existing held transfer, same originator (forbidden if
  different), set void, release hold and return to approved if a refund.
* authorize ID Actor — existing held transfer, different from originator
  (forbidden). Persist ready and approver. Irrevocable until reconciliation.
* send ID / reconcile ID — existing transfer. For settled and reversed ok
  without contact. For ready, call bank with Op send or reconcile, ID,
  Kind payout or refund and Amount. Other statuses conflict. On confirmed
  (ok) reduce cash and reserved by Amount, add Amount and Tax to cumulative
  posted totals, mark settled and store Posted=current period. Refund
  updates return to refunded. Absent gives unmatched. Mismatch disputed.
  Preserve intent on any error. Host bank send creates the effect once
  per ID, matching Kind and Amount. Duplicate sends return ok. Reconcile
  never creates a new effect. Receipt mismatch gives disputed.
* reverse ID Actor — existing settled transfer, Actor different from
  originator and approver (forbidden). Only allowed AFTER Posted period
  has closed (otherwise open). Book correcting entry in current period,
  set reversed with Reversed=current period, decrease posted totals and
  restore cash. Refund return becomes reversed. The reversal represents
  independently confirmed restitution. It never resends to bank.
* balance — row cash with Cash:Reserved:Available:PostedGross:PostedTax:Period.
  Reserved is sum of held and ready transfers. Available = Cash - Reserved.
* payment ID — row ID with Kind:Ref:Amount:Tax:Status:Originator:Approver:Posted:Reversed.
  Absent periods are zero. Version 1 ends at Status.
## Statement evidence, close and amendments

Bank statement ingestion represents an independent observation. A bank
commit without a local acknowledgment may appear on a statement first.

* statement ID Ref Amount Actor — new statement line ID, existing ready
  or settled transfer Ref, Amount positive, no earlier statement for Ref
  (duplicate). If transfer settled and Amount matches original, line matched.
  Otherwise open discrepancy. A subsequent settlement never silently matches
  an earlier open discrepancy.
* match ID Actor — existing open line, Actor different from uploader
  (forbidden), transfer settled (otherwise waiting), amount equal to original
  (otherwise disputed). Mark matched, resolver Actor.
* correct ID Amount Actor — existing open line, Actor different from
  uploader (forbidden), transfer settled (waiting), Amount equal original and
  different from imported (invalid). Mark corrected with resolver Actor.
  Keep original amount and store correction and current period.
* line ID — row ID with Ref:Amount:Status:Uploader:Resolver:Correction:Period.
  Matched or open has zero correction and period.
* close Day — Day must equal current period (stale), no open discrepancies
  (disputed), no settled transfer without statement (unmatched). Freeze a
  statement of cumulative posted gross, tax, cash, reserved and cumulative
  amendment delta (initial 0). Advance period by one. Ready and held may
  cross periods. Reversals do not reopen a matched line.
* amend ID Ref Day Amount Actor — new correction ID for existing closed
  period Day and transfer Ref. Transfer was posted during Day (conflict),
  Actor must differ from transfer originator and approver (forbidden).
  Nonzero signed delta, cumulative corrections for this Ref must keep
  adjusted amount in 0..2×original (invalid). Record in CURRENT period.
  A reporting adjustment only. Does not edit old snapshots or change cash.
* amendment ID — row ID with Ref:OriginalPeriod:Amount:Actor:BookingPeriod.
* book Day — existing immutable statement row keyed by decimal Day with
  PostedGross:PostedTax:Cash:Reserved:CumulativeAmendments. Version 1
  omits the final field.

## Independent carrier and shipment lifecycle

* label ID Ref Actor — new shipment ID for existing authorized return Ref,
  no existing label for Ref (duplicate). Create planned. Independent of
  the warehouse admission rules. Walk-in returns do not need a label.
  Eligibility uses local status. A label created after an unacknowledged
  dock delays recovery until delivered, even if already inspected.
* tender ID — existing label. If planned, call carrier Op book, ID, Ref,
  Site from return and Units. Idempotent peer booking returns ok, conflicting
  reuse disputed. On ok mark moving. Later repeats ok.
* track ID — existing label. Planned gives conflict, delivered ok. When moving
  query carrier Op track ID, which returns missing if absent, waiting until
  delivered and ok once delivered. On ok mark delivered.
* shipment ID — row ID with Ref:Actor:Status.
* collect for a labeled return additionally requires delivered (waiting)
  before any new dock call. Carrier completion is a separate writer, Op
  deliver ID, through the host. Lack of acknowledgement must be recoverable.

## Qualification

Test every decision against a common independent model including semantic
faults, both allowed serial orders and concurrent process contention, poison
controls, interrupted commits and provider replacement. Test every profile
from two clean builds. Verify immutable historical reads including v1.
Shared infrastructure cannot supply payment, inventory or merchant policy.
Source authors never read each other's variants or oracle code.
No fixed topology, package, path or size quotas. Apply each profile's own
responsibility boundaries. No generated policies. Production classifications
exclude the common host, business data, tests, tooling and dependencies.
Require two independent reviews and preserve disagreement. Qualify the
composition on a complete 3.1 export with a real shipped order in addition
to isolated tests. Keep original outcomes separate. No live admission.
