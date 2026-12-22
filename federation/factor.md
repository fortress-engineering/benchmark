# Receivables financing

Service factor. Group working capital against a portfolio of invoices.
Lending denominated in group cents. Subject to independent collection,
time-dependent charges and recourse. Clock starts day 1.

## Eligibility and advance limits

* advance Day — strictly later (stale), valid date.
* line ID Site Actor Amount Units Tax — new facility, positive credit
  limit Amount, advance margin Units in 1..9000 basis points, daily fee Tax
  in 0..100 basis points. Read charter.unit ID=Site, active. Save company
  and underwriter Actor. Status available.
* freeze ID / thaw ID — available / frozen. No new application or approval
  while frozen. Existing obligations remain binding.
* revise ID Amount Units Tax — available facility, same ranges. No limit
  below committed amount (limit). Existing terms unchanged.
* cap ID Ref Key Amount — new sublimit ID for debtor Key under available
  facility Ref. Unique debtor in facility (duplicate), positive Amount.
* adjust ID Amount — sublimit. Positive Amount no lower than amount
  committed on this sublimit (exposure).
* facility ID — row Unit:Company:Underwriter:Limit:Margin:Fee:Status:Committed.
* debtor ID — sublimit row Facility:Buyer:Cap:Committed.
  Committed amount means approved advances without proof of funding plus
  outstanding funded principal. Exclude declined, withdrawn, released and
  written-off debt. Exposure includes delinquent and disputed accounts.

* application ID Ref Key Actor — new application on sublimit Ref, available
  facility. Invoice Key not subject to another application except withdrawn
  or declined (duplicate). Actor requester distinct from underwriter
  (separation). Read sales.receivable ID=Key. Buyer matches (mismatch),
  invoice open and outstanding Base minus PaidBase positive (settled),
  due date after today (late), outstanding base <=1000000 (invalid).
  Freeze invoice, issuance Base, PaidBase, due date, facility margin and
  fee. Maximum = floor(outstanding base times margin / 10000).
  Require positive maximum (small). Status proposed.
* decline ID Actor — proposed, underwriter (denied). Becomes declined.
* withdraw ID Actor — proposed or approved, requester (denied). Withdrawn,
  release commitment. No reuse of a signature for a new application.
* approve ID Actor Ref Amount — proposed. Underwriter (denied), available
  facility, today before due (late), positive Amount <= maximum (invalid),
  total committed plus Amount within facility limit (limit) and sublimit
  (exposure). Call charter.sign ID Actor Ref Site=facility unit Key=factor
  Kind=release Amount. On success approved, freeze principal and reserve.
* fund ID Ref — approved. Wire Ref not used by any facility (duplicate).
  Read treasury.wire ID=Ref. Status final (waiting), principal equals
  approved amount (mismatch). Record funding day and wire, state live.
* loan ID — row Sublimit:Invoice:Requester:Base:InitialPaid:Due:Margin:Rate:Maximum:Status:Principal:Wire:Start.
  Before approval or funding absent values zero or dash. Version 1 ends
  at Status.

## Collection and priority

Cash is applied first to accrued fee, then principal, then surplus.
Round the daily fee on outstanding principal half up once per day.
Charge for days since last application (initially funding day), excluding
the current day, without compounding. Include unpaid fees outstanding.
A review blocked by an interruption never charges twice.

* collect ID Ref — new recovery entry for live or overdue loan Ref.
  Read sales.receivable for original invoice. Require same Base and buyer
  (mismatch). PaidBase must exceed last observed PaidBase (unchanged).
  Apply difference as cash. Update last observed PaidBase. Enter repaid
  if principal and accrued fee both zero. Collections are observed only
  through this command.
* recourse ID Ref Key — new recovery on overdue loan Ref. Wire Key unused
  for funding or recovery (duplicate). Read treasury.wire ID=Key. Require
  final (waiting). Apply full principal as cash with same priority as
  collect. Save Key. Recovery IDs share a namespace with collections.
* recovery ID — row Loan:Day:Wire:Cash:Fee:Principal:Surplus.
* exposure ID — funded loan. Row PrincipalDue:FeeDue:ObservedPaid:Surplus:WrittenOff.
  Include computed fees through yesterday, no accrual on repaid, released
  or written off accounts. Surplus is cumulative, never reduce it.
* age ID — live. Today strictly past due (early). State overdue.
* contest ID Actor — overdue. Requester only (denied), enter disputed.
  Fees continue.
* uphold ID Actor — disputed, facility underwriter (denied). Back to overdue.
* writeoff ID Actor — disputed, independent of requester and underwriter
  (separation), today strictly past due plus 30 (early). Record outstanding
  principal and fee as a single loss. State writtenoff, both dues zero.
* release ID — repaid only. State released.
* portfolio ID — facility. Map all funded loans including terminal states
  to Buyer:Status:PrincipalDue:FeeDue:WrittenOff.
