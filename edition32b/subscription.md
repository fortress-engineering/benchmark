# Metered service contracts · version 1

An installed device may carry recurring telemetry service. Register
subscription. Independent calendar starts day 1. Same transport and
reply rules as contract.md. At most one peer call. Read full v2 peer
rows. Offline/lost deferred. Amounts base cents. Dates entered in
1..365000, amounts and units 1..1000000 unless stated. Explicit zeroes
and absent IDs dash. Revenue uses cumulative differences.

## Catalog and entitlement

* advance Day — today < Day <=365000 else stale.
* plan ID SKU Day Amount Units Tax — new active tariff for equipment
  SKU. Day cycle duration 2..90 days. Positive flat Amount, included
  units Units 0..100000, sales tax basis points Tax 0..10000.
* band ID Ref Units Amount — new graduated rate band of active tariff
  Ref. Upper cumulative excess threshold Units strictly above previous
  (starts 0), up to 10^7 inclusive. Unit amount 1..10000, at most 12
  bands per tariff (limit).
* seal ID — active tariff with at least one band (empty). Make immutable
  and available for subscription. Status sealed.
* withdraw ID — sealed tariff. Prevent new commitments, continue
  existing cycles and previously scheduled changes. Status retired.
* price ID Units — sealed or retired tariff, Units consumed 0..10^7.
  First included units free. Charge each marginal excess band on
  units within its interval. Above final threshold gives ceiling.
  ID row Flat:IncludedUsed:Excess:Variable:Tax:Total. Tax =
  floor((Flat+Variable) × basis points / 10000), total includes tax.
* apply ID Ref Key Actor — new application for device serial Ref and
  sealed tariff Key. Read service device Ref. Current owner Actor
  (forbidden), device active (inactive), no pending, active or paused
  subscription against device (duplicate). Record device order ID.
  Status pending. Order refs may include S~, as in sales.md.
* activate ID — pending subscription. Read merchant entitlement of order.
  SKU must match tariff (mismatch), Remaining > 0 (ineligible). Start
  first cycle today. This verifies separate facts at separate times.
  No inference of atomic ownership. Entitlement grants through cycle end.
* cancel ID Actor — pending only, recorded owner (forbidden). Cancelled.
* change ID Ref Actor — active, recorded owner (forbidden). New sealed
  tariff Ref, different from current and same SKU (mismatch). Schedule for
  next cycle only. Overwrite prior choice. No change to established cycle.
* stop ID Actor — active or paused, recorded owner (forbidden). Stop
  future renewals after this cycle. Repeated stop ok.
* contract ID — row Device:Order:Owner:Status:Plan:Next:Stop:Cycle:Start:End.
  Stop 0/1. Cycle starts at 1. Inclusive End = Start + duration - 1.
  Pending or cancelled has cycle and dates zero. After termination
  retain last cycle facts. Version 1 ends at Cycle.

## Metering and adjustment

* event ID Ref Day Units — new usage event ID, active contract Ref, Day in
  current cycle and not future (window). Units positive. Total units
  must fit tariff and <=10^7 (ceiling). Identical replay always ok,
  different reuse conflict even after billing. Corrections never edit
  this identity.
* adjust ID Ref Units Actor — new correction ID for event Ref. Same
  open cycle (conflict), Actor different from owner (forbidden). Signed
  nonzero Units within ±1000000. Event cannot become negative (invalid).
  Corrected cycle total fits as above (ceiling).
* reading ID — event row Contract:Cycle:Day:Original:Adjusted. Last
  field is corrected units.
* estimate ID — any activated contract. Current or last cycle price row
  as price above using corrected quantities.

## Billing and renewal

* bill ID Ref — new invoice ID for active contract Ref, today > End
  (early). Seal all period facts and pricing. Customer grace expires
  today + 7. Mark subscription paused unless Stop in which case ended.
  Invoice status open. Late billing does not create backdated service.
* renew ID — paused, Stop false. Most recent invoice settled by credit
  or payment (balance). Read service device. Require active device still
  owned by original subscriber (ineligible). Start today, apply pending
  tariff and clear Next, increment Cycle. All previous periods immutable.
* terminate ID — paused and Stop true. End, no renewal, balance remains.
* invoice ID — row Contract:Cycle:Start:End:Units:Total:Due:Paid:Credit:Balance:Status.
  Version 1 ends at Due. Balance is Total minus Paid minus Credit.
* deposit ID Actor Amount — new wallet deposit for owner Actor, amount
  1..2×10^11. One shared wallet across devices. Initially unapplied.
* pay ID Ref Key Amount — new allocation ID, open invoice Ref and
  existing deposit Key, owners agree (mismatch). Amount positive and
  <= Balance (invalid), deposit has sufficient credit (funds).
  Record and reduce balance. On zero mark settled. No auto-renewal.
* wallet Actor — row keyed by Actor with Deposited:Applied:Available:Owed:Overdue.
  Overdue sums positive balances with today > Due, including disputed.
* dispute ID Ref Actor Amount — new dispute on open invoice Ref, its
  owner (forbidden), today <= Due (late), no earlier dispute on this
  invoice (duplicate). Positive Amount <= balance else invalid.
  Suspend all payments, mark invoice disputed. Dispute pending.
* resolve ID Actor Amount — pending dispute, Actor different from
  owner (forbidden), 0<=Amount<=disputed (invalid). Apply credit to
  invoice, set settled if zero balance, else open. Dispute resolved.
  Pay, dispute and resolve amounts use extended invoice bound.
* decision ID — row Invoice:Owner:Requested:Status:Credit:Resolver.

## Recognition and reconciliation

* earned ID Day — any invoice and Day within 1..today (invalid).
  Row Flat:Variable:Tax:Credit:Net. Retrospective attribution using
  final invoice. Flat through Day = floor(flat × service days through
  Day / duration), clamped before start and after end. Variable is
  recomputed at marginal rates on corrected units through Day. Tax and
  current credit accrue entirely on End. Net = Flat + Variable - Credit.
  Tax is a separate liability. Do not sum daily rounded shares.
* export ID — settled invoice. Export realized net receipts (Total minus
  Credit) to merchant fund ID=U~invoiceID, Amount=realized. Duplicate
  confirms lost success. Skip call for full credit. Mark exported
  separately, no change to invoice status. Exported retries ok.
  Merchant accepts the full amount range on this protected route.
* sealbook ID Actor — new reconciliation ID for owner Actor.
  Freeze current day, number of billed cycles for that owner, sum of
  billed totals, applied credit, paid, paid but not yet exported,
  actually acknowledged exports and outstanding balance.
* report ID — immutable row Owner:Day:Cycles:Gross:Credit:Paid:PendingCash:Exported:Owed.
  Version 1 ends at Paid. Retain earlier reports after payment and
  movement of receipts. Cash held in unapplied deposits excluded.

Days above 365000 cannot be entered. To avoid creating an unbillable
cycle, activate and renew require calculated End < 365000 (horizon
after eligibility checks). Only subscription can fund U~ references.
Each receipt is an independently confirmed base settlement for this
distinct channel. No overlap with sales deposits. Reserve U~ in wire.
