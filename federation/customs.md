# Bonded imports and customs release

Service customs. Imported inventory remains in bond until a declaration
and its duty are cleared. Independent partial releases into existing open
warehouses. Today starts at 1. Use prefix B~ on warehouse.receive.
Store business classifications independently of tariff changes. Decisions
are irreversible unless an explicit amendment allows reversal.

## Importer register and classification

* advance Day — strictly later date (stale then invalid).
* importer ID Ref Actor — new importer account for charter unit Ref,
  read charter.unit and require active. Capture company. Actor is broker.
  Licensed.
* suspend ID / license ID — licensed / suspended importer. Suspension
  blocks new manifests and filing only.
* identity ID — importer row Unit:Company:Broker:Status.
* tariff ID SKU Kind Amount Tax Day — new schedule per SKU and origin
  country Kind, nonnegative duty basis points Amount and import VAT Tax
  each through 10000. Start Day valid date no earlier than today.
  Same (SKU,origin,start) duplicate.
* ban ID / lift ID — country ID added to or removed from initial empty
  list of prohibited origins. Redundant command conflict. No retrospective
  change to a filed entry.
* quote ID SKU Kind Amount — origin must be allowed (embargo), Amount
  positive customs value. Select latest matching effective tariff by
  today (missing). Duty rounded on value. VAT rounded on value plus duty.
  Row Schedule:Duty:VAT:TotalTax.

## Declaration and surety

* bond ID Ref Amount Day — new surety on licensed importer Ref, positive
  ceiling Amount, expiry Day today or later within range. Multiple allowed.
* coverage ID — bond row Importer:Limit:Expiry:Exposure.
* manifest ID Ref Site Kind Actor — new declaration of licensed importer
  Ref, Actor registered broker (denied). Freeze destination Site and country
  Kind. Initially draft.
* goods ID Ref SKU Units Amount — new item on draft Ref. Units 1..10000,
  total price Amount positive. State listed.
* remove ID — listed item of draft. Removed.
* file ID Key — draft, licensed importer, existing surety Key belonging
  to importer (mismatch), unexpired (expired). At least one listed item
  (empty). For each listed item in ascending bytewise ID order apply quote
  on total price as of today. Sum duty plus VAT within remaining bond
  (limit). Reserve entire tax. Freeze schedule and assessed values per
  item. Declaration filed, listed items bonded.
* withdraw ID — draft or filed. Release reservation if any, declaration
  withdrawn, nonremoved items cancelled. Keep any frozen amounts.
* declaration ID — row Importer:Site:Origin:Status:Bond:Duty:VAT:Paid:Penalty.
  Unfiled numbers zero.
* item ID — row Declaration:SKU:Units:Value:Status:Schedule:Duty:VAT:Released:Reserved.
  Version 1 ends at VAT.

## Inspection and payment

* inspect ID Actor Kind Amount — filed, Actor distinct from broker
  (separation), Kind clear or hold (invalid). Clear requires Amount 0,
  hold requires positive assessed penalty Amount (invalid). Save inspector.
  States examined or held respectively. Penalty outside surety.
* appeal ID Actor — held, broker (denied). State appealed.
* decide ID Actor Amount — appealed, Actor neither inspector nor broker
  (separation), revised penalty 0 through current (invalid). State examined.
* concede ID — held. State examined at unreduced penalty.
* remit ID Ref Key Amount Actor — new payment evidence for examined
  declaration Ref. Positive Amount no greater than outstanding tax plus
  penalty (invalid). No wire Key previously used as payment (duplicate).
  Read treasury.wire ID=Key. Require final (waiting), Principal equals
  Amount, maker equals Actor (mismatch). Record amount paid. Payment
  matching assumes an approved collection account outside the network.
* authorize ID Key Actor — examined, paid in full (balance). Actor
  neither inspector nor broker (separation). Call charter.sign ID,
  Ref=Key, Site=importer unit, Actor, Key=customs, Kind=inspect,
  Amount=number of bonded items.
  On success release bond exposure, declaration cleared, all bonded items free.
* payment ID — row Declaration:Wire:Amount:Actor.

## Partial release and uncertain receipt

* permit ID Ref Units — new release on free item Ref. Positive quantity
  at most unreserved unreleased units (shortage after range check).
  Reserve quantity and enter staged.
* retract ID — staged. Undo reservation and enter cancelled.
* consign ID — staged. Enter pending before any delivery.
* unload ID — pending. Call warehouse.receive ID=B~ID, Site=destination,
  SKU=item SKU, Units=reserved quantity. Also treat duplicate as success
  due to exclusive issuer and immutable intent. Move reserved units to
  released. State delivered. Fully released item becomes stocked.
* finish ID — cleared. Every nonremoved item stocked (incomplete).
  Declaration closed.
* delivery ID — row Item:Units:Status.
* summary ID — importer. All declarations except withdrawn, by destination
  site, row Duty:VAT:Penalty:Paid:Outstanding:ReleasedUnits.
