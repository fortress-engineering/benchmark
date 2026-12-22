# Regulatory returns and replacement filings

Service filing. A subsidiary assembles a numbered series of regulatory
returns from closed operating facts. Two exchange protocols are negotiated
per sender. Acknowledgements may be lost and an authority may reject a
whole batch or an individual correction. Preserve the complete transmitted
payload as a series of deterministic row strings. One call per command.

## Reporting perimeter

* enroll ID Ref Actor — new sender, charter.unit ID=Ref active, freeze unit,
  company and compliance officer Actor. Starts enabled, protocol 1, serial
  counter zero.
* suspend ID / restore ID — enabled / suspended. Suspension prevents new
  returns only.
* modernize ID — protocol 1 only. Protocol 2 for future returns, never
  reserialize earlier submissions.
* sender ID — row Unit:Company:Officer:Status:Protocol:LastSerial.
* open ID Ref Day Actor — new return for enabled sender Ref, Day positive
  reporting period <=365000, Actor preparer different from officer
  (separation). No nonvoid original for sender and period (duplicate).
  Freeze protocol. State draft, original reference absent.
* amend ID Ref Actor — new return referencing accepted return Ref,
  enabled sender, preparer different from officer (separation). Must be
  latest accepted version and no nonvoid child (duplicate). Inherit period
  and sender, take current protocol. State draft. Full replacement with new
  items. Prior return remains effective until replacement accepted.
* void ID — draft or rejected return, state void. No serial reuse.

## Verified schedules

* include ID Ref Kind Key — new item for draft Ref. Kind wages, imports,
  clearing or credit (invalid). Unique (Kind,Key) among included items
  of this return (duplicate). Read one source by ID Key.
  - wages reads payroll.summary. Run closed (waiting), company equals
    sender company and Week equals reporting period (mismatch). Record
    Gross, Withheld.
  - imports reads customs.declaration. Must be closed (waiting). Record
    Duty plus VAT, Penalty.
  - clearing reads control.register. Must be sealed (waiting), Period
    matches (mismatch). Record Gross, Corrections.
  - credit reads factor.exposure. PrincipalDue and FeeDue zero (waiting).
    Record ObservedPaid, WrittenOff.
  Values represent distinct schedules, never sum unlike quantities as
  revenue. Mark item included. Gross field called A, other field B. Both
  nonnegative at most 10^12 (invalid). Protocol 1 rejects either above
  999999999 or any credit schedule (upgrade).
* remove ID — included item on draft. State removed.
* item ID — row Return:Kind:Key:A:B:Status.
* totals ID — existing return. By included Kind, row Count:SumA:SumB.
* submit ID — draft. At least one included item (empty), at most 64
  (limit). Freeze envelope, allocate serial = sender counter plus one
  and update counter. Submitted.
* payload ID — existing return with serial (else conflict). Return
  ID-keyed row exactly as defined below.
* sign ID Ref Actor — submitted. Actor is officer (denied). Call
  charter.sign ID Ref Actor Site=sender unit Key=filing Kind=report
  Amount=included count. State signed.

## Exchange and acceptance

Construct header fields Protocol, Sender, Serial, Period, Parent (dash for
original) and Count, separated by commas. Append one segment per included
item in ascending (Kind,Key) bytewise order, each with leading semicolon.
Segment fields separated by commas are Kind, Key, A, B. For protocol 2
append also the item ID to each segment. No whitespace, padding or trailing
separator. This entire string travels only as internal SKU.

* send ID — signed. Call bureau.receive with ID, Ref=sender,
  Amount=serial, Version=protocol, SKU=payload. On success state pending.
* poll ID — pending. Call bureau.status ID, propagate errors. Row ID
  contains State:Reason. State pending gives waiting locally. Rejected
  enters rejected and freezes Reason. Accepted enters accepted. A previously
  accepted parent becomes superseded. Lowercase states.
* filing ID — row Sender:Period:Preparer:Parent:Status:Protocol:Serial:Reason.
  Absent serial zero, absent reason dash. Version 1 ends at Status.
* effective ID Day — sender and period. Return sender-keyed row
  EffectiveReturn:Serial:Protocol for the currently accepted version,
  missing if none.
* delta ID — accepted or superseded replacement only. Map each kind in
  either filing to signed differences of SumA:SumB vs immediate parent.
* chain ID — any existing return, map every nonvoid return of its sender
  and period to Parent:Serial:Status.

## External bureau

Shared deterministic counterparty bureau. Only filing may receive on
behalf of this service. Receipt separately committed before local pending.

* receive ID Ref Amount Version SKU — internal. Existing ID succeeds
  exactly on identical fields even after rejection, otherwise disputed.
  New receipt must use Version 1 or 2 (invalid). Unique serial Amount
  per sender Ref (duplicate). Store payload and enter pending.
* accept ID — pending. Enter accepted.
* refuse ID Kind — pending. Enter rejected with reason Kind.
* status ID — row Status:Reason.
* inspect ID — row Sender:Serial:Protocol:Payload.
