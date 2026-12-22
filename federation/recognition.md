# Contract revenues

Service recognition. Local day 1, closed through day 0, schema 1.
Recognize performance independently of receivable collection.

## Client books and source custody

* book ID Ref Actor — new book for charter unit Ref. Read charter.unit
  requiring active (conflict), capture Company. Actor is book controller.
  Initially open.
* lock ID / unlock ID — open / locked book. Existing plans remain.
* owner ID — book row Unit:Company:Controller:Status.
* advance Day — strictly later than today (stale), valid date.
* acquire ID Ref Key Kind Actor — new agreement in open book Ref. Kind
  trade, term or transfer (invalid). Pair (Kind,Key) not previously acquired
  except by void agreements (duplicate). Maker Actor distinct from book
  controller (separation). Observe corresponding upstream ID Key once.
  - trade reads sales.receivable and takes Base.
  - term reads subscription.invoice and takes Total.
  - transfer reads treasury.wire, requires final (waiting), takes Principal.
    This feed records internal performance for later elimination.
  Valuation positive (invalid). State draft. Freeze source and original
  consideration. Settlement changes never reprice an agreement.
* cancel ID Actor — draft only, maker (denied), agreement void, all
  planned lines void. Source released.
* origin ID — agreement row Book:Kind:Key:Maker:Original:Status.

## Performance commitments

* split ID Ref Amount Day Units Kind — new line on draft agreement Ref.
  Positive stand-alone price Amount. Day strictly after closed day through
  365000, duration Units 1..365 and inclusive end <=365000. Kind straight
  or point (invalid). Maximum 32 non-removed lines per agreement (limit).
  State planned.
* remove ID — planned line on draft agreement. Becomes removed.
* submit ID — draft. At least one planned line (empty). Allocate original
  price pro rata to stand-alone prices using floors, distribute remaining
  cents one per line by descending remainder then ascending bytewise ID.
  No zero allocation (small). Freeze allocations, agreement submitted,
  planned lines awaiting.
* authorize ID Key Actor — submitted, no open cut (pending). Actor must
  equal controller (denied). No awaiting line starts on or before closed
  day (closed). Call charter.sign ID, Ref=Key Site=book unit Actor
  Key=recognition Kind=report Amount=original. Agreement active,
  awaiting lines live.
* return ID — submitted. Call charter.receipt ID Key=recognition.
  If present give signed. Missing permits return to draft, awaiting
  lines planned, clear allocations.
* deliver ID Day — live line, no open cut (pending), point only (mismatch),
  promised start through end inclusive, no later than today and strictly
  after closed, else invalid. Becomes delivered.
* line ID — line row Agreement:Price:Start:End:Kind:Status:Allocation:Delivery.
  Delivery 0 if absent. Allocation 0 before submission. Version=1 ends at
  Allocation. Removal and voiding keep price facts.

## Reporting cuts and migration

* cut ID Day — new reporting cut, no open cut (pending), closed < Day <=
  today (invalid). No submitted agreements (pending). Create state open.
  Freeze the included set of active agreements.
* calculate ID Ref Key — new entry for existing open cut Ref, Key identifies
  existing live or delivered line in an included agreement (wrong state
  conflict). At most one per (cut,line), duplicate. Compute cumulative
  target at cut day. Straight is floor of allocation times elapsed days
  through cut inclusive (clamped 0..duration) divided by duration. Point
  is full allocation iff delivered by cut, otherwise zero. Post signed
  delta from prior sealed cumulative value, including zero or negative.
  Entry provisional.
* seal ID — open cut, all included live and delivered lines calculated
  (incomplete). Cut sealed, advance closed through its day. Entries final.
* abandon ID — open cut, becomes abandoned, entries discarded.
* period ID — cut row Day:Status:NumberIncludedAgreements:NumberEntries.
* movement ID — entry row Cut:Line:Delta:Target:Status.
* position ID — agreement row CurrentConsideration:SealedRevenue:Deferred.
  Current initially Original. Deferred is difference, may be negative.
  Totals include only final entries.
* migrate — schema 1 only. Persist schema 2 by replacing original-only price
  records with current price and agreement revision (initially 1), preserving
  original separately. Prior projections work throughout. New contracts use
  migrated layout. Open cut permitted.
* calendar — key schema, row Schema:Today:Closed:OpenCut.

## Retrospective credits

These commands require schema 2 (upgrade before all checks).
* propose ID Ref Actor Amount — new revision proposal on active agreement
  Ref. Actor distinct from controller (separation). Amount positive
  strictly below current (invalid). Capture current revision number. State
  proposed. Concurrent proposals allowed.
* reject ID Actor — proposed. Book controller (denied). State rejected.
* apply ID Actor — proposed. No open cut (pending), book controller
  (denied), captured revision still current (stale), rerun original
  allocation on live and delivered lines using proposed consideration,
  no zero allocation (small). Store new allocations, update current
  consideration, increment revision once. Proposal applied. No rewrite of
  historical entries. Differences apply in the next calculated cut.
* offer ID — proposal row Agreement:Actor:Amount:Revision:Status.
* revision ID — agreement row Revision:Current:Original.
* roll ID — sealed cut only. Map entry IDs to Book:Agreement:Line:Delta
  for this cut. Never include a future adjustment.
