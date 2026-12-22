# Factory, traceability and product costing · specification 1

Manufacturing is a separately durable authority registered as plant.
Same transaction, wire, error precedence, peer fault, domain and reply
rules as contract.md. First day 1. Days 1..365000. Unit costs in cents,
quantities in indivisible pieces. M~ IDs protected by wire for warehouse
reserve, cancel, dispatch and receive. Call through a single warehouse
operation per step. Duplicate reserve/receive or conflict on dispatch
recovers a prior committed effect for the same immutable intent.
Supply, sales and aftercare also use this stock.

## Engineering change control

* advance Day — today < Day <= 365000 else stale.
* recipe ID SKU Units Actor — new production specification for SKU.
  Standard labor minutes per finished piece Units in 1..600. Status draft.
* ingredient ID Ref SKU Units Amount Tax — new input standard line of
  draft recipe Ref. Component SKU different from output and unique on
  recipe (mismatch). Units per finished piece 1..100, Amount standard
  price 1..100000, Tax shrinkage allowance in basis points 0..5000.
  At most 16 components per recipe (limit).
* approve ID Actor — draft recipe, approver different from author
  (forbidden), at least one component (empty). Activates revision,
  automatically supersedes previous active recipe for SKU. Keep earlier
  orders unchanged. Components refer to physical stock only.
* standard ID Units — read active or superseded recipe for proposed
  output Units 1..1000. Map keyed by ingredient ID. Values
  SKU:Required:Cost. Required = ceil(Units × input Units ×
  (10000+shrinkage) / 10000), Cost = Required × price.
* revision ID — recipe ID row SKU:Minutes:Author:Approver:Status.
  Absent actor dash. Status draft, active or superseded.

## Planning and material control

* shift ID Site Actor Day Units Amount — new capacity roster. Day not
  past, available minutes Units and rate per minute Amount positive.
  One team Actor per day (duplicate).
* plan ID Ref Key Units Day Actor — new job against active recipe Ref,
  existing shift Key, shift not past (late), planned yield Units 1..1000,
  due Day >= shift day (invalid). Reserve standard minutes × yield on
  shift (capacity). Freeze material requirements and standard costs per
  ingredient, plus reserved minutes × rate. Status planned.
* scrapplan ID Actor — planned job without any material slips, same
  planner (forbidden). Set cancelled, release roster capacity.
* load ID — shift row Site:Team:Day:Minutes:Free:Rate.
* sheet ID — job row Recipe:Shift:Target:Due:Planner:Status:ActualMinutes:Yield:FinishDay.
  Absent numbers zero. Version 1 ends at Status.
* need ID — job requirement map ingredient ID to SKU:Required:Drawn:Used.
  Drawn includes all created slips, Used only consumed.
* slip ID Ref Key Units Amount Actor — new material commitment of
  planned job Ref, ingredient Key in job requirement map (missing),
  positive quantity Units and actual unit price Amount 1..100000
  (invalid), within undrawn quantity (excess). Actor is input lot code,
  which can recur in multiple jobs. Record status issued.
* secure ID — issued slip, call warehouse reserve ID=M~slipID with
  job Site, component SKU, slip Units. On success mark held. Held
  and consumed retries ok. Propagate other errors except offline/lost
  always deferred.
* consume ID — held slip, today >= shift day (early), call warehouse
  dispatch ID=M~slipID. Mark consumed. Consumed retries ok.
* input ID — slip row Job:Ingredient:Units:UnitPrice:Lot:Status.
* start ID Actor — planned job, shift team (forbidden), on/after shift
  date (early), all requirements exactly consumed (materials).
  Set running. After issue the job is committed, including during an
  inventory shortage. Replenish and resume instead of cancelling.

## Process, quality and cost

* pause ID Actor Kind — running job, shift team (forbidden), Kind tool,
  safety or power (invalid). Record interruption, mark stopped.
* resume ID Actor — stopped job, different from team (forbidden).
  Resume running. Count days lost as today minus pause date per stop.
* disruption ID — job row ToolStops:SafetyStops:PowerStops:LostDays.
  Include open stop through today.
* finish ID Actor Units Amount — running job, shift team (forbidden),
  actual good yield Units in 0..target, actual labor minutes Amount
  positive. Record completion day and output, status testing if any
  yield else waste. Overtime has no impact on planned roster availability.
* sample ID Ref Actor Units Tax — new quality test ID against testing
  job Ref. Inspector different from planner and team (forbidden),
  0 <= defects Tax <= Units and Units positive (invalid), within
  untested yield (excess). Each unit sampled once. No destructive tests.
* verdict ID Actor — testing job. Actor cannot be planner, team or any
  sample inspector (forbidden). Require at least ceil(yield/4) tested
  (sample). Total defects over 2% of tested gives status waste. Otherwise
  set status released, good units = yield minus defects. Failing units
  are never stocked. Record signer. Verdict immutable.
* quality ID — job row Tested:Defects:Signer:Good:Stocked, dash or
  zero before verdict. Stocked equals Good after storage acknowledgment.
* store ID — released job, call warehouse receive ID=M~jobID with job
  Site, output SKU and good units. On success mark stocked. Stocked
  retries ok. Goods are independently available after peer commit.
* trace ID — input lot ID. All consumed slips with this lot grouped by
  job ID. Values OutputSKU:InputQuantity:Status:Good:Stocked. Empty
  map on no match. Attribution ends at placement into pooled stock.
* sources ID — job ID, map of consumed slips keyed by slip ID with
  Lot:SKU:Units, empty if none.

* variance ID — job from finish onwards. Row
  Standard:MaterialDelta:LaborDelta:Actual:UnitCost:Remainder:Loss:LateDays.
  Standard = frozen total. MaterialDelta = sum of consumed actual
  extended prices minus standard material. LaborDelta = (actual minutes
  minus reserved) × roster rate. Actual = Standard plus both deltas.
  UnitCost and Remainder divide Actual by Good, both zero without Good.
  Waste Loss = Actual, else zero. LateDays is positive excess of finish
  day over due, zero if on time.
* post ID Ref Actor — new journal record for waste or stocked job Ref,
  one per job (duplicate), different from planner, team and verdict
  signer (forbidden). Capture actual cost as debit to loss or inventory
  respectively and credits to materials and labor at actuals. Booking
  day today. No change to warehouse. No changes to prior bookings.
* entry ID — journal row Job:Day:Actor:Inventory:Loss:Materials:Labor.
* books ID Site — new sealed factory statement ID. Across jobs at Site
  sum all posted debits, credits and actuals of finished unposted jobs.
  Empty sites allowed.
* report ID — statement row Site:Day:Inventory:Loss:Materials:Labor:Unposted.
  Version 1 ends at Labor. Unposted includes testing, released, waste
  and stocked costs until booked.

Conserve material, roster commitments, tested counts and booked values.
Only 64-bit arithmetic needed. No scheduler, tax filings, expiry,
or withdrawal of goods after placement. No actual payment on posting.
