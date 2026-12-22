# Consolidation

Service consolidation. A parent receives versioned revenue movements from
several books. Eliminate internal income against separately confirmed
purchases. Do not allow downstream corrections to rewrite a release.

## Group perimeter

* group ID Actor Kind — new group. Actor reporting officer, Kind currency.
* member ID Ref Key Amount — new member ID of existing group Ref. No prior
  membership of book Key in this group (duplicate). Amount ownership basis
  points in 1..10000. Read recognition.owner ID=Key. Capture book unit and
  company. Initially active. Multiple books per company allowed.
* exclude ID / reinstate ID — active / excluded member. Changes apply to
  new packs only.
* stake ID Amount — member, ownership basis points in 1..10000.
* affiliation ID — member row Group:Book:Unit:Company:Share:Status.
* open ID Ref Key Actor — new reporting pack for group Ref, cut Key.
  No other nonvoid pack for the pair group and cut (duplicate). Actor
  preparer distinct from officer (separation). Freeze active member book
  identities and their shares. Require at least one (empty). State collecting.
* rate ID Ref Amount — collecting pack ID, included member Ref (missing).
  Amount positive group minor units per 10000 source cents, max 50000.
  Set or replace.
* perimeter ID — pack. Map member IDs to Book:Company:Share:Rate. Zero
  if unset.
* gather ID — collecting pack. Every
  included member rated (rate). Call recognition.roll ID=cut. For each
  entry in a covered book record member, agreement, line and signed delta.
  Convert signed delta to group amount at member rate, then multiply
  by frozen share /10000. Round absolute values half up at each step,
  restore original sign. Reject absolute delta over 1000000 (invalid).
  State gathered even if no covered entries.
* imports ID — pack. Map entry IDs to
  Member:Agreement:Line:Delta:Converted:Owned.

## Intercompany matching

* classify ID Ref — gathered pack ID, imported entry Ref not classified
  (duplicate). Read recognition.origin ID=entry agreement. State external
  unless kind is transfer, in which case internal. Record upstream Key.
* match ID Ref Key Amount Actor — gathered pack ID, imported entry Ref
  classified internal (wrong state conflict), member Key included (missing),
  different company (domestic), Actor distinct from pack preparer and group
  officer (separation). Extend the Amount input range to ±5000000 for this operation.
  Amount exactly entry Converted including sign
  (mismatch). State matched. This records confirmation of the purchase side.
* contest ID Ref — gathered pack ID, imported entry Ref matched.
  State disputed, keep counterparty and signer for review.
* resolve ID Ref Actor — gathered pack ID, imported entry Ref disputed.
  Actor group officer (denied). Restore matched.
* pair ID Ref — pack and imported entry. Ref-keyed row
  Status:Source:Counterparty:Signer. Initial status pending.
* submit ID — gathered pack, all entries external or matched (incomplete).
  State submitted. Freeze totals by company, including members with no
  entry. For each company Exposure=sum Converted, Attributable=sum Owned,
  Eliminated=sum Owned on matched entries, Reported=Attributable-Eliminated.
* report ID — submitted, signed or released pack. Map company IDs to
  Exposure:Attributable:Eliminated:Reported.
* void ID — collecting or gathered. State void.

## Attestation and rolling release

* certify ID Ref Actor — submitted pack ID. Actor must be group officer
  (denied). Call charter.sign with ID=pack, Ref=mandate Ref, Site=unit of
  first included member by bytewise ascending member ID, Actor,
  Key=consolidation Kind=audit Amount=max(1,number of included entries).
  State signed.
* release ID Day — signed pack. Valid release date Day strictly greater
  than prior releases for the same group (stale after date check). State
  released. Assign next consecutive group release number starting at 1.
* pack ID — pack row Group:Cut:Preparer:Status:ReleasedDay:Number. Dates
  and numbers zero before release. Version=1 ends at Status.
* archive ID — group. Map release number strings to Pack:Cut:ReleasedDay.
* variance ID Ref — released pack ID and earlier released pack Ref
  from same group (wrong group mismatch, not earlier stale). Map union of
  company IDs to signed change in Reported (missing company treated as zero).
