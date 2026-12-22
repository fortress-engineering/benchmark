# Risk transfer, aggregate limits and disputed claims

Service cover. Days are whole calendar days, today 1. Amounts in group
cents. Policy periods inclusive. Runs independently of the field clock.

## Underwriting

* advance Day — strictly later (stale), valid date.
* quote ID Site Amount Tax Units Actor — new unit policy. Positive
  aggregate limit Amount. Coinsurance Tax 1..10000 basis points paid
  by insurer. Per-event deductible Units 0..Amount-1. Read charter.unit
  ID=Site, active. Record underwriter Actor. State quoted.
* bind ID Actor Ref Day — quoted, independent of underwriter (separation).
  End day Day valid and at least today. Call charter.sign ID Actor Ref
  Site=unit Key=cover Kind=procure Amount=limit. State bound from today
  through Day.
* lapse ID — bound, today after end (early). Enter expired. Late claims
  remain possible.
* policy ID — row Unit:Underwriter:Limit:Share:Deductible:Status:Start:End.
* exposure ID — row Reserved:Paid:Available. Available = limit less
  reserved and paid. All states.

## Loss and assessment

* notify ID Ref Key Actor — new claim ID against policy Ref (bound or
  expired). Incident Key not used by any prior claim (duplicate).
  Claimant Actor distinct from underwriter (separation). Read
  outage.finding ID=Key. Same unit (mismatch). Day containing opening
  hour within policy dates (uncovered). Day containing closing hour
  <= today (early) and no earlier than today minus 30 (late).
  Hours 1..24 are day 1. Store findings, state notified.
* adjust ID Actor Amount — notified or reopened. Adjuster Actor distinct
  from claimant and underwriter (separation). Amount allowed direct loss
  in 0..min(1000000,Loss). Base = max(0, allowed plus repair cost minus
  deductible). Reserve minimum of available and insurer share of base,
  half up. Store assessment, record adjuster and enter assessed.
* respond ID Actor Kind — assessed. Claimant only (denied). Kind agree
  or object (invalid). Agree enters agreed. Object enters disputed and
  retains reservation.
* arbitrate ID Actor Kind — disputed. Actor distinct from underwriter,
  claimant and current adjuster (separation). Kind uphold, revise or deny
  (invalid). Uphold enters agreed. Revise releases reserve and enters
  reopened. Deny releases reserve and enters denied. Preserve assessments.
* withdraw ID Actor — notified, assessed or reopened. Claimant only
  (denied). Release reserve, enter withdrawn.
* claim ID — row Policy:Event:Claimant:Status:Adjuster:Reserved:Paid:Revisions.
  Revisions counts assessments. Adjuster remains last even on release.
* history ID — existing claim, map 1-based assessment numbers to
  Adjuster:Allowed:CalculatedShare:Reserved. CalculatedShare before cap.
* loss ID — existing claim, row Asset:Opened:Closed:Cost:Loss.

## Controlled remittance

* authorize ID Actor Ref — agreed. Actor distinct from adjuster, claimant
  and underwriter (separation). Positive reserve (empty). Call charter.sign
  ID=p/ID (literal p/ prefix) Ref Actor Site=policy unit Key=cover
  Kind=receive Amount=reserve. Enter authorized.
* clear ID — agreed with zero reserve, close as settled.
* apply ID Ref — authorized or partial. Ref unused wire (duplicate).
  Read treasury.wire ID=Ref. Require final (waiting), principal within
  outstanding reserve (excess). Reduce reserve, increase paid and enter
  partial if balance remains else settled.
* payments ID — existing claim. Map applied wire IDs to principal.
* close ID — expired policy. Today strictly after end plus 30 (early).
  Every claim settled, denied or withdrawn (pending). Enter closed.
* statement ID — closed policy. Row Claims:Denied:Paid:Unused:Loss.
  Loss sums Cost plus Loss of all notified events, including denials.
