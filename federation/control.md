# Cash control and exception resolution

Service control. Independently reconcile final intercompany cash instructions
and downstream operational receipts. A treasury wire confirms settlement into
a distribution account. Posting that proof to multiple operational books is
possible and must be detected by reconciliation. Disallow double-counting
even across organizations. One reconciliation period open at a time, starts
period 1. Reconciler and approver must be different.

## Statement and evidence collection

* import ID Actor — new statement record for treasury wire ID, no period
  closing (pending). Call treasury.wire ID. Require final (waiting).
  Store principal, corridor, maker, reconciler Actor, current period.
  State unmatched. Once registered a wire cannot enter another period.
* evidence ID Ref Kind Key Actor — new evidence for unmatched, matched,
  flagged or investigating statement Ref. Actor must be reconciler
  (denied). Kind one of payroll, duty, advance, recourse (invalid).
  Pair (Kind,Key) unused across all evidence including rejected items
  (duplicate). Fetch original use from the specified authority.
  - payroll.payment ID=Key, state paid (waiting), take Wire, Amount.
  - duty reads customs.payment ID=Key, take Wire, Amount.
  - advance reads factor.loan ID=Key, require Wire present (waiting),
    take Wire, Principal.
  - recourse reads factor.recovery ID=Key, require Wire present (mismatch),
    take Wire, Cash.
  Require wire equals Ref (mismatch). Keep imported amount even if wrong.
  Evidence accepted. Except when investigating, evaluate all accepted
  evidence after every import. Exactly one item and exact principal means
  matched. Any other nonempty set means flagged. Empty means unmatched.
* statement ID — row Period:Facility:Principal:Maker:Reconciler:Status:AcceptedCount:Applied:Variance.
  Applied = sum accepted amounts. Variance = Applied minus Principal.
* proof ID — row Statement:Kind:Key:Amount:Status:Reviewer.

## Exception assignment

* open ID Ref Actor Day — new investigation on flagged or unmatched
  statement Ref. Actor investigator distinct from maker and reconciler
  (separation). Day 1..30 for response measured from current day 1
  or later. State open, deadline today plus Day. Mark statement investigating.
* advance Day — strictly later (stale), valid date.
* escalate ID Actor — open investigation. Today strictly past deadline
  (early). Actor distinct from maker, reconciler and incumbent (separation).
  Replace investigator and enter escalated. Keep original deadline.
* reject ID Ref Actor — open or escalated investigation ID, assigned
  investigator (denied). Accepted evidence Ref belongs to this case's
  statement (mismatch after state). Record reviewer, mark rejected.
  Evidence remains in the operational source. This excludes it from cash
  allocation and creates a separate remediation obligation.
* resolve ID Actor — open or escalated, assigned investigator (denied),
  exactly one accepted use matching principal (variance). State resolved,
  statement matched.
* case ID — row Statement:Investigator:Deadline:Status.
* action ID Actor Ref — rejected evidence. Actor independent of reviewer
  and reconciler (separation). Ref new correction ticket, recorded once
  in register. Evidence referred. Original posting is never rewritten.
* ticket ID — correction ticket row Evidence:Actor:Period.
* approve ID Actor — matched statement. Actor not maker, reconciler or
  any current or former investigator on any case for this statement
  (separation). No unreferred
  rejected evidence on it (remedy). Seal as verified.

## Period attestation

* propose ID Actor — new close request, no closing period (pending),
  current period has statements (empty) and all verified (incomplete).
  Store preparer Actor, period, immutable counts of statements and
  correction tickets, total principal. State proposed. Freeze intake.
* abandon ID Actor — proposed. Preparer (denied). Enter abandoned, reopen.
* seal ID Actor Ref Site — proposed. Actor distinct from preparer and
  every statement reconciler in this period (separation).
  Call charter.sign ID Actor Ref Site Key=control Kind=audit
  Amount=statement count. On success sealed. Increment period, open intake.
  An uncertain signature is never reused on another request.
* register ID — close row Period:Preparer:Statements:Corrections:Gross:Status.
* period — row key current with Period:Today:PendingCloseID.
* queue — all active investigations by ID, rows Statement:Deadline:LateDays
  with LateDays=max(0,today minus deadline).
* history ID — sealed close only. Map evidence IDs for that period to
  Wire:Kind:Amount:Status. Includes referred entries.
