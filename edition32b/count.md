# Inventory accuracy and cycle counting · version 1

Extend the existing warehouse and register a separate counting office
under count. Same wire, defaults, error order, numeric limits and
single peer rules as contract.md. Lost or offline always deferred.
All physical quantities 0..1000000 unless indicated. Day begins at 1.
Keep closed counts available. No locking an entire depot between steps.

## Warehouse compare-and-post

* adjust ID Site SKU Units Amount Tax Actor — only from count (wire).
  ID count sheet. Units is new saleable, Amount expected old saleable,
  Tax expected reserved, Actor reviewing supervisor. Retain all terms.
  Existing identical adjustment always ok, differing terms conflict.
  Otherwise validate physical quantities in range, site exists and
  open (frozen). Current saleable and reserved both match expected
  (stale). New quantity must cover reservations (shortage). Free site
  capacity sufficient for increase (capacity). Update saleable and
  occupied by delta, persist adjustment in same transaction. Zero
  delta valid. Do not change scrapped, purchased or quarantined units.
  This compares values. A change away and back is deliberately allowed.
* adjustment ID — warehouse read adjustment ID row
  Site:SKU:Before:Reserved:After:Actor. Separate namespace from
  reservations and purchases.

## Count planning and blind observations

* advance Day — today < Day <=365000 else stale.
* policy ID SKU Units Amount Day Tax — new rule. Units absolute piece
  tolerance 0..10000, Amount unit value 1..100000, Day inspection cycle
  1..365, Tax variation tolerance 0..10000 basis points.
* register ID Ref Site — new registered stock line for policy Ref at
  Site. One per (site, policy SKU) (duplicate). Due immediately. No
  peer read until opening a count. Lines retain original policy.
* due Site — map of due registered lines without open sheet at Site
  to SKU:DueDay:LateDays:Priority where Priority = (LateDays + 1)
  × unit value. Empty map if none.
* open ID Ref Actor — new sheet ID for registered line Ref with
  no open sheet (busy), Actor planner. Can open early. Read warehouse
  stock of line. Require open site (frozen). Freeze saleable and reserved,
  current day. Sheet counting. Closed statuses applied and abandoned.
* zone ID Ref Key — new bin line on counting sheet Ref before any
  reading (conflict). Key unique physical bin code on sheet (duplicate).
  At most 100 bins (limit). Initial status empty.
* observe ID Actor Units — empty bin, parent counting. Actor different
  from planner (forbidden), physical count Units 0..1000000. Store first
  quantity and counter. Status blind.
* check ID Actor Units — blind bin on counting sheet. Actor different
  from planner and first counter (forbidden). Store independent recount.
  Equal numbers settle as agreed, unequal contested. Both numeric inputs
  must be 0..1000000.
* resolve ID Actor Units — contested bin on counting sheet. Actor
  different from planner and both counters (forbidden). Independent
  final observation 0..1000000, may disagree with both. Status resolved.
* tally ID — bin row Sheet:Bin:Status:First:Second:Final:Recorder:Checker:Resolver.
  Absent quantities zero, absent actors dash. Agreed final = first.
* exposure ID — sheet row Bins:Unfinished:Contested:Resolved:Units.
  Unfinished = empty, blind or contested bins. Units sums final readings
  on agreed and resolved bins only. Preserve on abandonment.
* submit ID Actor — counting sheet by planner (forbidden). At least
  one bin (empty), none unfinished (pending), sum <=10^6 (invalid),
  sum covers frozen reservations (shortage). Freeze signed piece
  variance actual minus expected, extended variance × unit value.
  Within tolerance requires absolute piece difference <= policy Units
  AND absolute difference × 10000 <= expected × policy Tax. If within,
  status submitted. Otherwise exceptional.

## Review, contested changes and valuation

* investigate ID Actor Kind — exceptional, independent analyst (not
  planner or any recorder, checker or resolver, forbidden). Kind loss,
  surplus or mispick (invalid). Loss requires negative variance and
  surplus positive (mismatch). Mispick either. Store cause and analyst,
  mark submitted.
* approve ID Actor — submitted, independent supervisor (as analyst,
  also not analyst). Mark approved. Immutable terms thereafter.
* post ID — approved. Call warehouse adjust. On ok mark applied, record
  today, clear open line, next due today + interval. Applied retries ok.
  If peer returns stale, no posting exists under this identity. Mark
  obsolete and return ok (state holds evidence of stale refusal).
  All other errors propagate unchanged. Obsolete stays open.
* abandon ID Actor — counting, submitted, exceptional or obsolete
  sheet only, planner (forbidden). Mark abandoned, clear open line.
  Due date unchanged. Never abandon an approved intent on uncertain
  acknowledgment.
* sheet ID — row Line:Planner:Opened:Before:Reserved:Status:Actual:Delta:Value:Cause:Analyst:Supervisor:Posted.
  Actual, Delta, Value zero before submit. Absent actors and cause dash,
  missing day zero. Version 1 ends at Status.
* classify ID — registered line row Site:SKU:NextDue:Open:Applied:Exact:Short:Over.
  Open sheet ID or dash. Count applied sheets, exact matches and sum of
  absolute short and over pieces independently.
* seal ID Site — new audit ID freezing at Site the numbers of applied,
  obsolete and abandoned sheets (by current status), counts within
  tolerance among applied, total signed value, sum of absolute values,
  largest shortfall in cents as positive (zero if none) and current
  count of due available lines. Empty site permitted.
* report ID — sealed row Site:Day:Applied:Obsolete:Abandoned:Within:Net:Absolute:Largest:Due.
  Version 1 ends at Within.
