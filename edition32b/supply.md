# Replenishment and supplier settlement · contract 1

Extend contract.md with a separately committed purchasing office called
supply. Connect with wire.Register("supply",handler) before wire.Run.
Handler signature as merchant. Internals are your choice. Existing command
shapes and defaults, nil Rows on writes/errors, ID namespaces, missing,
duplicate and conflict errors and projection conventions remain. Amount
and Tax amounts in supply reports and invoices can reach 10^12.
The same upper input bound applies to vendor commitment limits. Cumulative
inputs must keep sums in signed 64-bit. Inbound lots and payment instructions
use prefixed IDs (P: + ID) reserved for supply. This prefix cannot be issued
by another writer. Outside readers can query those IDs. Outside writers may
authorize, settle and issue statements for those payouts. No void or reversal
of supply payouts. Appointment ID, consignments and invoice IDs are unique
in their own namespaces. Day starts at 1. Use error order as written.

## Partners, terms and exposure

* supplier ID Amount Day Kind — new vendor. Positive open commitment
  limit Amount, Day in 1..120 (payment days), Kind domestic or import
  else invalid. Initial status active.
* suspend ID / reinstate ID — existing active / suspended supplier only.
  Stop new exposure. Fulfill existing obligations and honor historical terms.
* revise ID Amount Day — supplier, positive amount, days 1..120 else
  invalid. Limit below current exposure gives exposure. Changes apply to
  future awards, no retroactive repricing.
* partner ID — ID row Kind:Status:Limit:Days:Exposure:Arrears.
  Exposure sums unreleased purchase gross including accepted and invoiced
  amounts. Release as a unit on termination or full payment. Arrears sum
  unpaid invoice amounts with Due < today.
* advance Day — strictly forward, at most 365000 else stale.
* terms ID Ref SKU Amount Units Tax Day — new framework agreement,
  existing active supplier Ref (suspended), price Amount 1..100000,
  positive lot multiple Units, Tax basis points 0..5000 and expiry Day
  >= today (invalid). Immutable terms.
* rescind ID — existing active framework only. Does not invalidate awards.
* agreement ID — ID row Supplier:SKU:Price:Lot:Rate:Expiry:Status with
  active or rescinded. Expiration alone is a date test.

## Planning and competitive award

* plan ID Site SKU Units Amount — new replenishment plan with safety
  stock Units >=0 and target Amount greater than safety (invalid).
  One plan per Site and SKU (duplicate). No live stock observation yet.
* survey ID — existing plan, call warehouse stock Site SKU. Pass through
  peer error except offline/lost gives deferred throughout. From the
  stock reply compute free = saleable - reserved. If frozen give frozen.
  If free <= safety, recommend min(target - free, free site capacity),
  otherwise zero. Save free quantity, recommendation and observed day.
* forecast ID — ID row Site:SKU:Safety:Target:Free:Recommended:Observed.
  All last three fields zero before survey. Forecast is advisory.
* solicit ID Ref Units Day Actor — new tender on plan Ref, observed
  today (stale), positive Units <= recommended, Day > today (invalid).
  Reserve the recommendation by subtracting Units. Status bidding.
* bid ID Ref Key Amount Day — new quote on bidding tender Ref,
  agreement Key exists and matches planned SKU (mismatch), active and
  unexpired (expired), vendor active (suspended), today <= tender deadline
  (late), tender quantity a multiple of lot, Amount in 1..agreement price
  and Day strictly after deadline (invalid). Only one bid per vendor per
  tender (duplicate). Day is promised arrival. Bid gross = quantity ×
  Amount + tax. Apply half-up rounding of basis-point tax ONCE on net.
* rank ID — existing bidding tender. Eligible quotes from active vendors
  under active unexpired terms, no arrears and enough remaining exposure.
  Sort by gross then arrival then ASCII quote ID. Return one ID row with
  best BidID:Vendor:Gross:Tax:Arrival. No eligible quote gives empty.
* award ID Ref Actor — new purchase ID for bidding tender Ref. Must be
  after deadline (early), Actor different from solicitor (forbidden).
  Select as rank. Freeze supplier, days, price, gross, tax and arrival.
  Mark tender awarded and purchase ordered. Increase vendor exposure.
* withdraw ID Actor — bidding tender by its original actor (forbidden).
  Mark withdrawn. Invalidate plan observation and recommendation (all
  last three fields zero) to force new stock check before reorder.
* tender ID — ID row Plan:Units:Deadline:Actor:Status:WinningQuote.
  Use dash when no award.
* terminate ID Actor — existing ordered purchase with no scheduled
  receipts. Only the awarder (forbidden). Status terminated and release
  exposure. A tender cannot be reused.
* purchase ID — ID row Vendor:Quote:Units:Gross:Tax:Arrival:Status:Planned:Received:Invoiced:Paid.
  Planned, Received, Invoiced and Paid here are unit counts. Planned
  includes completed consignments. Paid counts only posted settlements.

## Inbound custody

* slot ID Site Day Units — new appointment, day >= today and capacity
  Units >0 else invalid. One appointment per site and day (duplicate).
* book ID Ref Key Units — new consignment for ordered purchase Ref,
  existing slot Key at plan site (mismatch), slot not past (late),
  positive Units (invalid), within unscheduled units (shortage) and
  remaining appointment capacity (capacity). Commit allocation in
  booking order. Allocate net at bid unit price. Allocate tax as
  difference of cumulative floors of award tax × scheduled units /
  total units. Status scheduled. No purchase cancellation thereafter.
* arrive ID Actor — scheduled consignment, today >= slot date (early).
  Actor different from purchase awarder (forbidden). Status received,
  retain actual day and receiving clerk. After promised day record
  number of late days. No saleable stock before independent acceptance.
* accept ID Actor — received consignment. Actor different from receiving
  clerk (forbidden). Persist status cleared and checker before release.
* putaway ID — cleared consignment only (stocked retries ok). Call warehouse
  receive ID=P:consignmentID Site SKU Units. Duplicate here confirms
  recovery of that exact immutable instruction because only supply can
  issue the reserved key. On ok or duplicate mark stocked and increase
  purchase Received units. All stocked makes purchase status delivered.
* inbound ID — ID row Purchase:Appointment:Units:Gross:Tax:Status:Arrived:Late:Clerk:Checker.
  Absent days zero and absent actors dash.
* window ID — appointment ID row Site:Day:Capacity:Remaining.
* quality ID — existing vendor ID row StockedUnits:LateUnits:LateUnitDays:OutstandingUnits.
  Only stocked consignments count in first three values. LateUnitDays sums
  late days times quantity. Outstanding = all non-terminated award units
  less stocked.

## Three-way matching and payment

* invoice ID Ref Amount Tax Actor — new bill against stocked consignment
  Ref, no earlier invoice on it (duplicate). Amount positive and Tax
  between 0 and Amount (invalid). Record submitted gross and tax. Due =
  today plus payment days frozen at award. Mark pending if both match
  allocated terms, else disputed. Increase purchase Invoiced units.
* resolve ID Amount Tax Actor — disputed invoice, not original submitter
  (forbidden), exact allocated gross and tax required (mismatch). Preserve
  originals and resolver, set pending. Never pay the disputed values.
* approve ID Actor — pending invoice, different from submitter, resolver,
  receiving clerk and purchase awarder (forbidden). Persist approver and
  status approved. Immutable instruction before payout.
* remit ID — approved, or sent/paid retries ok. Call merchant payout
  ID=P:invoiceID Amount=allocated gross Actor=invoice approver. As for
  putaway, duplicate under exclusive ID ownership confirms the same
  instruction. On success set sent. Funds and deferred errors propagate.
* clear ID — sent invoice (paid retries ok). Call merchant payment
  ID=P:invoiceID with full view. If not settled give waiting. Check
  payout kind, gross and originator (disputed). Mark paid and record day.
  Increase purchase Paid units. All paid makes status complete and
  releases entire award exposure. No premature release on a partial payment.
* bill ID — ID row Consignment:SubmittedGross:SubmittedTax:Due:Status:Submitter:Resolver:Approver:PaidDay.
  Absent day 0, actors dash.
* aging ID — existing vendor row Current:Days1to30:Days31to60:Older:Disputed.
  Sum allocated gross by unpaid invoice age (today minus due, current if
  <=0), including disputes. Last field sums disputed allocated gross only.

Limit per payment and putaway uses the root bounds except that a peer
payout amount from supply may exceed one million. Floor calculations must
avoid overflowing intermediates, e.g. split award tax into quotient and
remainder first. All outcomes include only these defined observables.
