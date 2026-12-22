# Inter-depot freight · version 1

Fleet owns independently committed inter-site transportation, freight
liability and proof of delivery. Register fleet. Same wire, faults,
error conventions, input and defaults as contract.md. Business day starts
at 1. All days supplied 1..365000. All physical and money inputs 1..10^6
unless stated. W~ IDs are protected from external reserve, dispatch,
cancel and receive by wire. One peer call per transaction. Lost/offline
always deferred. Retain failed delivery, do not silently restore goods
to source. Warehouses and factory remain writable between fleet operations.

## Network and dispatch capacity

* advance Day — today < Day <=365000 else stale.
* terminal ID Kind Units — new depot code (also warehouse site).
  Kind dry or cold. Units maximum pieces unloaded per day at this site.
  Cold sites also handle dry loads. No automatic warehouse creation.
* lane ID Site Ref Day Amount Tax — new directed route from terminal
  Site to terminal Ref. Distinct endpoints, Day transit days 1..60,
  Amount toll per trip, Tax distance 1..10000 km. Parallel routes allowed.
* embargo ID / reopen ID — existing lane open / blocked. Block departure
  and new planning. Existing departures unaffected.
* path Site Ref Kind — between distinct existing terminals, Kind dry
  or cold (invalid). Find open route with least total transit days using
  only terminals supporting Kind including endpoints. Ties by lowest
  total toll then lexicographically smallest sequence of lane IDs comparing
  individual IDs (shorter first on prefix). Missing path gives unreachable.
  One row keyed by Site. Value Days:Toll:Distance:Route, Route joined
  with commas. Planning selects individual lanes, no automatic relay.
* vehicle ID Kind Units Amount — new truck, Kind dry or cold,
  positive payload capacity Units in kg and positive per-km cost Amount.
* ground ID / restore ID — existing ready / grounded vehicle.
  Grounding blocks future plans and departures. Does not recall trips.

* license ID Kind Day Units — new driver. Kind local (maximum 300 km)
  or long (no distance limit), inclusive expiry Day >= today, rolling
  seven-day distance allowance Units. Units applies to nominal km for
  departures on any seven consecutive calendar days, inclusive.
* run ID Ref Key Actor Day — new journey on lane Ref (open else blocked),
  vehicle Key (ready else grounded), driver Actor, Day >= today (late),
  planned arrival = Day + lane days <=365000 (invalid). Driver licensed
  for distance and through planned arrival (license). Neither truck nor
  driver may have overlapping planned date intervals including both ends
  (busy). Driver distance fits **every** rolling seven-day window including
  the new departure (hours). Status planned. Cancelled trips excluded from
  all planning constraints. Travel delays never move planned commitments.
* withdraw ID — planned journey with no noncancelled cargo (busy).
  Mark cancelled and restore planning availability.
* schedule ID — driver row Kind:Expiry:Allowance:Peak:Next, Peak is
  highest rolling planned km including completed trips, Next earliest
  departure day with status planned on or after today, zero if none.

## Custody of cargo

* freight ID Ref SKU Kind Units Amount Tax Day — new cargo record for
  planned journey Ref. Kind dry or cold. For cold require both terminals
  and vehicle cold (temperature). Units 1..10000, Amount kg per piece
  1..1000, Tax declared value per piece 1..100000. Day promised delivery
  >= planned arrival (invalid). Units must fit destination daily unload limit and total booked weight must fit truck
  (capacity). Status booked. Arrival terminal capacity checked on unload.
* cancel ID — booked cargo only. Mark cancelled. No stock right.
* commit ID — booked cargo. Mark committed and make irrevocable before
  first external reservation. Committed retries ok.
* reserve ID — committed cargo, warehouse reserve ID=W~cargoID Site
  origin SKU Units. Duplicate recovers. On success mark held. Held
  retries ok. Replenish and retry on shortage.
* load ID — held cargo, warehouse dispatch ID=W~cargoID. Conflict
  recovers. On success mark loaded. Loaded retries ok.

* depart ID Actor — planned trip, assigned driver (forbidden), today
  >= departure (early), lane open (blocked), vehicle ready (grounded),
  neither truck nor driver currently moving on another trip (busy),
  at least one noncancelled cargo (empty) and each loaded (waiting).
  Mark moving. Record departure. Dates and licensing represent booked
  time slots under contract. Late departure remains authorized on the
  original license. Do not add an actual-distance limit.
* reading ID Ref Day Amount — new logger observation on moving trip
  Ref, actual departure <= Day <= today, Amount -500..800 in tenths
  Celsius. Any excursion outside 20..80 taints all cold cargo. Multiple
  readings on a day allowed. Record all, never clear an excursion.
* arrive ID Actor — moving journey, Actor not driver (forbidden),
  today >= actual departure + transit days (early). For any cold cargo,
  need at least one reading per day from actual departure through today
  inclusive (gap). Mark arrived, remember receiver and today. Release
  moving lock. Set all loaded cargo to awaiting.
* trip ID — row Lane:Truck:Driver:Planned:Due:Status:Weight:Departed:Arrived:Receiver.
  Version 1 ends at Status. Absent numbers zero and absent IDs dash.
* climate ID — journey row Readings:DaysSampled:Excursions:Min:Max.
  Extremes zero if no samples.
* unload ID Actor Units — awaiting cargo, Actor distinct from receiver
  and driver (forbidden), damaged count Units in 0..quantity (invalid),
  destination terminal capacity remaining today >= original cargo quantity
  (capacity). Consume capacity even for damaged pieces. Freeze discharge
  day today and checker. If cold with any excursion, mark quarantined.
  Else mark inspected if any undamaged, lost otherwise.
* handling ID Day — terminal row Capacity:Unloaded:Remaining for given
  day (any day, may be empty).
* test ID Actor Kind — quarantined cargo. Actor distinct from checker,
  receiver and driver (forbidden), Kind salvage or destroy (invalid).
  Destroy rejects all, salvage retains undamaged. Set inspected if any
  accepted, lost otherwise. Record final decision.

* receive ID — inspected cargo, call warehouse receive ID=W~cargoID
  Site destination SKU Units accepted. Duplicate recovers. Mark stocked.
  Stocked retries ok. Frozen or full warehouse can reopen or sell stock.
* cargo ID — row Trip:SKU:Units:Weight:Status:Damaged:Accepted:Discharge:Checker:Decision.
  Accepted zero until final inspection. Absent decision dash.
* finish ID — arrived journey with every cargo cancelled, lost or
  stocked (waiting). Set complete. Freeze total transport cost at
  toll plus distance × truck rate. Allocate cost across noncancelled
  cargo by weight, differences of cumulative floors in ascending cargo
  ID order. Product cost × cumulative weight fits 64 bits.

## Loss, insurance and delivery economics

* cost ID — cargo of completed journey, cancelled conflict.
  Row Freight:LostValue:LateDays:DelayPenalty:Exposure. LostValue is
  price × rejected quantity. LateDays is positive excess of discharge
  over promised day. DelayPenalty = floor(accepted declared value ×
  min(20,LateDays) / 100). Exposure = LostValue plus DelayPenalty.
* claim ID Ref Actor Amount — new claim for noncancelled cargo Ref
  of completed journey, one per cargo (duplicate). Actor neither driver
  nor receiver (forbidden). Deductible Amount 0..1000000 (invalid).
  Exposure must exceed deductible (excluded). Today <= discharge + 30
  (late). Record claim for excess, status filed.
* settle ID Actor Amount — filed claim, Actor different from filer
  (forbidden), Amount 0..claimed (invalid, override root maximum).
  Record insurer and recovery, mark settled.
* economics ID — completed journey row Freight:Exposure:Filed:Recovered:NetCost.
  Filed includes all claims including settled. NetCost = Freight +
  Exposure minus Recovered.
* seal ID Ref — new historical statement ID for destination terminal
  Ref. Sum economics over complete inbound journeys only.
* statement ID — immutable row Terminal:Day:Count:Freight:Exposure:Filed:Recovered:NetCost.
  Version 1 ends at Exposure.
