# Intercompany treasury

Service treasury. One local authority for prefunded pockets in different
companies. Independent clearing house switchboard. Settlement cannot be
undone by restoring an old local snapshot. Money amounts here are group
cents. Day starts at 1. Authorization and clearing use frozen payloads.

## Custody and net exposure

* pocket ID Ref Kind — new pocket. Read charter.unit ID=Ref. Unit must be
  active (conflict). Capture unit, its company and settlement channel Kind.
  Pocket open with cash, reserved, incoming and blocked all zero.
* deposit ID Ref Amount — new deposit ID, open pocket Ref, positive
  Amount. Add cash. No reversal. Deposit and wire IDs are separate.
* suspend ID / reopen ID — open / suspended pocket. Existing commitments
  continue. Blocks new deposits and new reservation only.
* position ID — pocket row
  Unit:Company:Channel:Status:Cash:Reserved:Incoming:Blocked:Available.
  Available is cash less reserved and blocked.
* corridor ID Ref Key Amount Tax — new facility between existing source
  pocket Ref and destination pocket Key. Different companies (domestic),
  same channel (mismatch), no existing facility for ordered pair (duplicate),
  positive unsettled principal ceiling Amount and toll Tax 0..10000.
  Active, exposure and cumulative paid toll zero.
* amend ID Amount Tax — existing facility. Same ranges. Cannot undercut
  exposure (exposure). No repricing.
* stop ID / start ID — active / stopped facility.
* route ID — facility row Source:Target:Limit:Rate:Status:Exposure:Tolls.
* advance Day — strictly later than today (stale), valid date.

## Dual control and execution

* draft ID Ref Amount Day Actor — new wire ID on active facility Ref,
  positive principal Amount, Day a date today or later, Actor preparer.
  Freeze toll (principal times facility rate divided by 10000, rounded).
  State draft.
* reserve ID Key Actor — draft, unexpired (expired), active facility,
  both pockets open, Actor different from preparer (separation), principal
  plus toll within available source funds (funds), principal within unused
  facility limit (limit). Reserve total on source, add principal to target
  incoming and facility exposure. Freeze mandate Key and approver Actor.
  State held. No peer.
* approve ID — held. Call charter.sign with ID, Ref=mandate,
  Site=source unit, Actor=approver, Key=treasury, Kind=release,
  Amount=principal. On success ready. Expiry no longer matters.
* cancel ID — draft, held or ready. Unwind reservation if made. State
  cancelled. No undo of external signature, even after lost reply.
* submit ID — ready. State pending. No cancellation from this point.
* transmit ID — pending. Call switchboard.commit ID Ref=source pocket
  Key=target pocket Kind=channel Amount=principal Tax=toll. Success
  gives state sent, keep reservation. On rejected, unwind reservation and
  enter rejected, returning ok. Transport failure gives deferred.
* locate ID — pending. Same payload to switchboard.find. Handle as transmit
  (including rejected). Absent commitment gives unmatched, no change.
* settle ID — sent. Release reservation, reduce source cash by total,
  increase target cash by principal and add the same principal to blocked.
  Increase facility tolls by toll. State posted.
* accept ID Key Actor — posted, Actor distinct from preparer and approver
  (separation). Call charter.sign ID=a/ID (literal prefix a/ plus wire ID)
  with Ref=Key, Site=target unit, Actor, Key=treasury, Kind=receive,
  Amount=principal. On success remove block, enter final. Receipt after
  lost reply binds the first choice of actor and mandate.
* dispute ID Actor — posted, Actor distinct from preparer and approver
  (separation). State contested. Until resolution funds remain blocked.
* uphold ID — contested. State posted.
* recall ID — contested. Durable decision to compensate, state recalling.
* compensate ID — recalling. Call switchboard.reverse same payload as
  transmit. On success subtract principal from target cash and blocked,
  restore source cash by principal only. Toll remains spent. State reversed.
* wire ID — wire row Facility:Principal:Toll:Expiry:Maker:Mandate:Approver:Status.
* balance — all pockets grouped by company, row Cash:Reserved:Incoming:Blocked.
* reconcile ID — existing wire. Call switchboard.record ID. If missing
  and state pending or earlier including cancelled, ok row absent. Other
  missing gives mismatch. Otherwise compare entire payload (mismatch)
  and status. Allowed peer states committed for pending, sent, posted,
  final, contested, recalling, reversed for recalling or reversed,
  rejected for pending or rejected. Others mismatch. Return peer state
  as row. Read only.

## Switchboard protocol

An external test peer. Only treasury may commit, find or reverse. Compare
ID, source Ref, target Key, channel Kind, Amount and Tax. First commit
records committed, or permanently rejected if channel is embargoed at
contact. Identical commit or find returns ok on committed, rejected on
rejected and conflict on reversed. Absent find gives unmatched. Reverse
requires existing entry (missing), committed or already reversed (otherwise
conflict). It records reversed once. Any payload discrepancy for an existing
key gives disputed before state checks. Bridge can be replaced between
deployments. No code in the caller may depend on physical representation.

* embargo ID / lift ID — add/remove channel ID from initially empty
  embargo list. Redundant command conflict.
* record ID — row Source:Target:Channel:Principal:Toll:Status.
* statement — same rows for all commitments including rejections.
