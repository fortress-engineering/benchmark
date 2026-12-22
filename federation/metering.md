# Utility telemetry and settlement windows

Service metering. Group power consumption in fixed quarter-hour slots
1..1000000. A settlement day contains 96 slots from slot 1. Operations
may arrive out of order. Slots and days are explicit. No wall clock.

## Device registry

* install ID Ref Actor Amount — new meter on facility Ref, not yet
  metered (duplicate). Positive per-slot physical limit Amount. Read
  outage.facility ID=Ref. Require operating, capture unit and operator
  Actor. Initially online in generation 1. Closed through slot zero.
* isolate ID / reconnect ID — online / isolated. Isolation stops automatic
  import. Existing windows can still be reviewed and closed.
* instrument ID — row Facility:Unit:Operator:Status:Limit:Generation:Through.
* upgrade ID Actor — isolated generation 1. Operator only (denied).
  Convert all existing interval records for this meter from scalar
  consumption to separate imported and exported energy with exported
  zero. Persist generation 2. Do not restate settlement totals. Continue
  supporting new legacy packets under the upgraded storage layout.
* packet ID Ref Day Amount Tax Version — new reading ID for online meter
  Ref, slot Day. Slot valid and after closed through (sealed when valid
  but closed), slot not occupied (duplicate). Version 0 or 1 means legacy,
  Version 2 directional, any other invalid. Directional requires generation
  2 (upgrade). Each flow Amount (import), Tax (export) 0..limit, legacy
  requires Tax zero. Both flows may be positive. If net magnitude exceeds
  80% of limit enter suspect, else valid. Preserve ID even if replaced.
* reading ID — row Meter:Slot:Net:Status:Import:Export. Version 1 ends
  at Status. Net is signed import minus export.
* adjust ID Ref Amount Tax Actor — new replacement of suspect, estimated
  or valid reading Ref. Operator only (denied), slot not closed (sealed),
  not covered by an active window (frozen). Flow validation and state as
  in packet using meter generation. Old enters replaced.
* validate ID Actor — suspect. Independent of operator (separation).
  Enter valid.
* trace ID — any reading. Map every reading in same slot and meter by ID
  to PreviousID:Status, original has no previous ID.

## Period integrity

* window ID Ref Day Units — new settlement on meter Ref. Starts slot Day,
  duration Units 1..96, wholly inside a single settlement day and slot
  range. Day must be next slot after closed through (gap).
  At most one open or proposed window per meter (pending). Start open.
  While open or proposed, corrections inside it require cancellation.
  Missing slots may still arrive while open.
* gaps ID — open window, map slot numbers for all absent or suspect
  readings to missing or suspect respectively.
* estimate ID Ref Day Amount Actor — new reading in open window Ref.
  Day slot inside window (outside). Unoccupied (duplicate). Operator only
  (denied). Import Amount 0..limit. Export zero. State estimated. No more
  than one quarter of slots in window estimated (quota, count only active
  estimated readings there). An estimate survives cancellation.
* cancel ID — open or proposed, enter cancelled. No change to through.
* propose ID Actor — open. Operator only (denied). Every slot present
  and valid or estimated (incomplete). Estimates at most one quarter of
  slots (quota). Enter proposed. Freeze directional totals, number of
  estimates and peak positive net import (zero if no positive net).
* seal ID Actor — proposed. Independent of operator (separation).
  Enter closed, advance through to last slot.
* period ID — row Meter:First:Last:Status:Estimates:Peak. Counts zero
  until proposed, preserved after cancellation if previously proposed.
* consumption ID — closed period. Row Unit:Facility:First:Last:Import:Export:Peak:Estimates.
  Version 1 returns Unit:Facility:First:Last:Net.
* series ID — closed period. Map slot number to Import:Export:Status.
  Frozen legacy data remains readable after upgrade.
