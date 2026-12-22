# Repair depot and entitlement network · contract 1

Field repairs are a separate authority registered as service on network/wire.
See contract.md for wire and error conventions. New connection by
wire.Register("service",handler) before Run. No access to merchant internals.
Each operation has one local transaction and at most one peer interaction.
Prefix R~ reserved for component reservations, dispatch and carrier bookings.
No external reservation creation, dispatch, cancellation or carrier booking
for these IDs. Delivery and read access remain available.
Every date is a positive business day, starting today=1. Use units or
amounts in 1..1000000, dates <=365000, IDs as in root spec. The order ID
in Ref may also be S~ followed by the original sale ID. Quantities and
integer-cent projections use the same conventions as contract.md. Use
missing, duplicate and conflict unless a different error is specified.
Unless specified otherwise an invalid term gives invalid. Earlier
successful external effects must survive local rejection.

## Policies, coverage and installed base

* advance Day — strictly later day, otherwise stale. Above 365000 invalid.
* policy ID SKU Amount Units Day Tax — new immutable service policy on
  SKU. Positive per-device aggregate benefit limit Amount and maximum
  number of claims Units, term in 1..3650 days, and 0<=Tax<Amount fixed
  deductible per repair (zero allowed). Active initially.
* retire ID — existing active policy. Prevent new enrollments only.
* enroll ID Ref Key Actor — new device serial ID against shipped order
  Ref and active policy Key. Query merchant entitlement ID=Ref. Propagate
  missing, offline/lost deferred. Require SKU match (mismatch). Count
  every serial ever enrolled for Ref. Require strictly fewer than current
  merchant Remaining (shortage). Freeze owner Actor, activation today,
  inclusive expiry today+term. Active. No change to the merchant.
* transfer ID Ref Actor — existing active device by current owner
  (forbidden), different new owner Ref (invalid), no open repair (busy).
  Preserve age and history. Expired device may transfer.
* retiredevice ID Actor — active device by owner (forbidden), no open
  repair (busy). Retire permanently. No restoration of order slots.
* device ID — ID row Order:Policy:Owner:Start:Expiry:Status:Claims:RemainingBenefit:OpenTicket.
  Use retired status. Claims include completed repairs only, open ticket
  dash when absent. Benefit deducted at completion only.
* recall ID SKU Site Day — new manufacturer bulletin for SKU routed to
  service site Site, inclusive end Day >= today. Active initially.
* lift ID — existing active recall. Preserve historic exceptions.
* bulletin ID — row SKU:Site:End:Status:AppliedCount. Status active or
  lifted. Count completed repairs incorporating this recall.

## Repair intake, eligibility and consent

* ticket ID Ref Site Actor [Key] — new ID on active device Ref. Owner
  Actor (forbidden) and no open repair (busy). Optional recall Key must
  exist, be active through today (expired), match policy SKU and site
  (mismatch) and not already applied to device (duplicate). Query current
  merchant entitlement. If Remaining is now below count ever enrolled
  for same order give review (external returns took priority). A regular
  ticket is covered if today <= expiry and claims below maximum. Recall
  tickets always covered. Other requests are self-funded. Freeze facts.
  New ticket status open. Open means any status except cancelled or closed.
* diagnose ID Kind Actor Amount — open ticket, Actor not owner (forbidden),
  Kind wear, damage or failure, positive labor quote. Damage voids normal
  coverage for this repair. Recall overrides. Status estimated. Record technician.
* part ID Ref SKU Units Amount — new component line ID for estimated
  ticket Ref. Positive units <=10000 and unit price <=100000. Freeze
  extended price Units×Amount. At most 20 lines (limit). Status quoted.
* remove ID — existing quoted part of estimated ticket. Mark withdrawn,
  excluding it from all totals. The twenty-line limit includes withdrawn.
* estimate ID — ticket, any status except open and cancelled. Labor
  plus nonwithdrawn parts. Recall benefit equals all charges. Regular
  covered benefit is min(device remaining benefit at consent, positive
  excess over deductible). Zero if uncovered. Freeze amounts at consent.
  ID row Total:Benefit:CustomerDue. Later repairs must not change it.
* consent ID Amount Actor — estimated ticket, owner only (forbidden),
  Amount must exactly equal CustomerDue (mismatch). Amount may be zero
  or as large as 3×10^10. Mark accepted. No later component changes.
* cancel ID Actor — open or estimated ticket, owner only (forbidden).
  Mark cancelled and release open-ticket lock. No benefit consumption.
* case ID — ID row Device:Owner:Site:Opened:Recall:Covered:Status:Technician:Visit:ClosedDay.
  Dash when absent, 1 or 0 coverage and 0 for absent day.
  Version 1 ends at Status.

## Capacity, scheduling and component custody

* bench ID Site Day Units Actor — new appointment shift assigned to a
  technician Actor at Site, Day >= today, positive capacity Units in
  labor slots. One shift per technician on a date (duplicate).
* schedule ID Ref — accepted ticket at existing shift Ref, same site
  (mismatch), shift technician different from owner (forbidden), day >=
  today (late), remaining slot (capacity). Consume one. Status scheduled.
* reschedule ID Ref — scheduled ticket, new eligible distinct shift by
  same rules (same shift invalid). Free old slot only on success.
* capacity ID — shift row Site:Day:Technician:Capacity:Remaining. Completed
  work never frees a shift.
* reserve ID — quoted part on scheduled ticket. Warehouse reserve
  ID=R~partID, SKU, Site from ticket and Units. Duplicate recovers lost
  success. Mark held. Held retries ok. Propagate all other peer errors
  except offline/lost deferred throughout.
* install ID Actor — held part, shift technician only (forbidden), today
  >= shift day (early). Warehouse dispatch ID=R~partID, conflict confirms
  previously committed dispatch. Mark installed. Installed retries ok.
* component ID — part row Ticket:SKU:Units:Price:Status.
* complete ID Actor — scheduled ticket, shift technician (forbidden),
  today >= shift day (early). All parts withdrawn or installed (parts).
  Mark repaired. Increase claim count and spend Regular benefit at
  completion. All non-recall completions count even if self-funded. A recall instead increments bulletin count and marks
  applied without consuming claim or benefit.

## Repair collections, delivery and manufacturer recourse

* payment ID Ref Amount Actor — new customer receipt ID for repaired
  ticket Ref. Actor different from owner and assigned shift technician
  (forbidden). Amount positive and at most outstanding customer balance,
  else invalid. Cap 3×10^10 per receipt. No charge for recall.
* release ID — repaired ticket with no balance (balance). Call carrier
  book ID=R~ticketID Ref=device Site=ticket site Units=1. Mark outbound.
  Outbound or closed retries ok.
* close ID — outbound ticket, carrier track ID=R~ticketID. On ok mark
  closed, record today, release device lock. Closed retries ok.
* invoice ID — ticket from consent onwards. Row
  Total:Benefit:Paid:Balance:ManufacturerApproved:WriteOff. Last two
  zero until settlement of a claim.
* file ID Ref Actor — new manufacturer claim ID on closed ticket Ref.
  Nonzero benefit (excluded), no prior filing on this ticket (duplicate),
  today <= closed day + 30 (late). Actor different from technician who
  diagnosed and technician assigned to shift (forbidden). Status filed.
* assess ID Actor Amount — filed claim, Actor different from filer
  (forbidden), 0<=Amount<=benefit else invalid. Amount up to 3×10^10.
  If full mark settled else challenged. Record amount and assessor.
* appeal ID Actor — challenged claim, original filer only (forbidden),
  one appeal round. Mark appealed.
* decide ID Actor Amount — appealed claim, neither filer nor assessor
  (forbidden), Amount between initial and benefit inclusive (invalid).
  Replace approved amount, settle. No change to consumed device benefit.
* accept ID Actor — challenged claim, filer only (forbidden). Settle
  at assessed value. Write off shortfall on settlement.
* claim ID — ID row Ticket:Benefit:Approved:Status:Filer:Assessor.
  Approved zero and Assessor dash before assessment.
* snapshot ID Site — new immutable service report ID. Aggregate tickets
  at Site from consent onwards. Row (read with report ID)
  Day:Count:Charges:Benefit:Paid:Outstanding:Unsettled:Recovered:WrittenOff.
  Unsettled is benefits without settled claim, including unfiled amounts.
  Recovered is approved on settled claims. Zeroes on empty, even new Site.
* report ID — frozen row as above. Version 1 ends at Outstanding.

Shift and part changes are local service operations. For reschedule,
a ticket with held or installed parts gives conflict. In case view Technician
is the diagnostician. Component Price is the unit price. No mutations
after retirement except reading historical facts. One calendar per
authority. The enrollment and ticket checks certify entitlement as
of the peer read only. Later external returns never revoke a consent.
No assertion of distributed serializability or recovery of discarded
snapshots. Only one appeal round, subsequent appeal after settlement
gives conflict under the filed status rules.
