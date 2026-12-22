# Distribution controls and chain of custody

Service transit. Day 1. Restricted stock may leave the group's warehouse
only under a consignment dossier, current destination clearance and named
carrier. Inventory fungible by Site and SKU. Custody tracks dispatch rights
against a customs allocation independently of physical stock availability.
No double use of rights. Prefix T~ reserved for transit in warehouse.

## Distribution rights

* advance Day — strictly later date (stale then invalid).
* register ID Ref SKU Site Units — new inbound batch. Existing customs
  delivery Ref not already registered (duplicate). Positive units. Read
  customs.delivery ID=Ref. Require delivered (waiting), quantity equals
  Units (mismatch). Capture item and proposed site and SKU. State provisional.
* validate ID — provisional batch. Read customs.item for captured item.
  SKU matches and quantity released at least batch units (mismatch).
  Save declaration. State checked.
* admit ID — checked batch. Read customs.declaration. Site matches
  (mismatch). Freeze importer and origin, state available.
* void ID — provisional or checked batch. Enter void, permit registration
  of its delivery under a new ID (void batches ignored in duplicate check).
* batch ID — row Delivery:Item:SKU:Site:Units:Status:Declaration:Importer:Origin:Held:Sent.
* license ID Kind SKU Day Units — new distribution right for destination
  Kind and SKU, expiry Day valid date today or later and Units positive.
  Active. Multiple rights allowed.
* revoke ID — active right. No new permissions or loading. Existing loaded
  shipments proceed.
* authority ID — right row Destination:SKU:Expiry:Quota:Status:Held:Sent.

## Logistics and independent stock movements

* carrier ID Actor Amount — new carrier with dispatcher Actor, positive
  vehicle capacity per shipment Amount. In service (ready).
* ground ID / restore ID — ready / grounded. Stops new assignments only.
* book ID Ref Key Units Actor — new shipment ID for available batch Ref,
  active right Key. Same SKU (mismatch), origin distinct from destination
  (domestic), unexpired (expired). Positive quantity. Sufficient uncommitted
  batch rights (shortage), uncommitted quota (quota). Record sender Actor.
  Reserve quantity as held in batch and license. State planned.
* assign ID Ref Day — planned shipment. Ready carrier Ref, dispatcher
  distinct from sender (separation), sufficient capacity (capacity),
  no other assigned, securing, loaded, cancelling, dispatching or enroute
  shipment for same carrier and day (busy), today <= Day <= right expiry
  (invalid). State assigned, freeze carrier and day.
* unassign ID — assigned, revert to planned, clear carrier and day.
* approve ID Ref Site Actor — assigned. Today equals scheduled date
  (stale), active right, Actor distinct from sender and dispatcher
  (separation). Call charter.sign ID Ref=mandate Ref Site Actor Key=transit
  Kind=ship Amount=shipment units. On success securing. Freeze authorization
  for this shipment quantity even if the date or license later changes.
  Caller supplies unit, mandate controls validity. Signature binds shipment
  and quantity, not day or carrier. Reassignment after lost acknowledgment
  requires the same signer and all local checks.
* reserve ID — securing. Call warehouse.reserve ID=T~ID Site SKU Units
  from batch and shipment. Duplicate means success. State loaded.
* cancel ID — planned or assigned. Enter cancelled, release both holds.
* recall ID — loaded. State cancelling.
* release ID — cancelling. Call warehouse.cancel ID=T~ID. Conflict means
  prior success under exclusive rights. Release both holds, state cancelled.
* depart ID — loaded. Enter dispatching.

* dispatch ID — dispatching. Call warehouse.dispatch ID=T~ID. Conflict
  means prior success. Move quantities from held to sent in batch and
  right, state enroute.
* shipment ID — row Batch:License:Units:Sender:Carrier:Day:Status:Arrived:Received.
  Absent numerics zero. Version 1 ends at Status.

## Proof and loss

* receive ID Actor Units — enroute. Actor distinct from sender and
  dispatcher (separation), accepted quantity 0 through shipped units
  (invalid). Record receiver, accepted and actual arrival today. If full
  enter delivered else short.
* survey ID Actor Amount — short. Actor distinct from receiver and
  dispatcher (separation). Positive unit price. Freeze loss price, state
  surveyed.
* recover ID Units — surveyed. Positive units at most missing (invalid).
  Add to received. Full recovery delivered, else remain surveyed.
* settle ID Amount — surveyed. Amount between zero and remaining
  loss inclusive (invalid). State settled. No implicit cash movement.
* loss ID — shipment row Receiver:Missing:Price:Exposure:Settlement.
  Missing zero before arrival. Exposure is missing times price, zero
  before survey, gross of settlement.
* arrivals ID — carrier. Map arrived shipments for this carrier by
  shipment ID to ArrivalDay:Delay:Received:Missing. Delay is arrival
  minus scheduled day.
