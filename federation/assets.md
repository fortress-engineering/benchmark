# Fixed assets and component accounting

Service assets. Track capital components of certified projects. Calendar
month 1 initially, valid months 1..1200. Reassessments apply prospectively.
No financial assumptions beyond the rules below.

## Commissioning and useful lives

* acquire ID Ref Actor — new asset from project Ref not yet acquired
  (duplicate). Read project.certificate ID=Ref. Actor distinct from manager
  (separation). Actual cost positive (empty). Store company, unit, total
  cost and controller Actor. State building.
* component ID Ref Amount Tax Units — new component of building asset
  Ref. Positive cost Amount, residual Tax 0..Amount-1, useful life Units
  1..600 months. Total allocated at most cost (excess). State staged.
* remove ID — staged. State removed. Release allocation.
* activate ID Actor Key — building asset. Full allocation (incomplete).
  Actor distinct from controller (separation). Call charter.sign ID
  Ref=Key Actor Site=unit Key=assets Kind=procure Amount=total cost.
  State active, commission current month. Staged components enter service.
* register ID — asset row Project:Company:Unit:Cost:Controller:Status:Commission.
* part ID — component row Asset:Cost:Residual:Life:Status:Book:Elapsed:Accumulated:Impaired.
  Book zero before service. Elapsed full months of depreciation charged.
  Life is current scheduled total months from commissioning. Accumulated
  depreciation distinct from impairment. After disposal retain final book
  before disposition. Version 1 ends at Elapsed.

## Period posting

* charge ID — component in service, no posted charge this month, no
  pending assessment (pending). Scheduled depreciation is difference of
  cumulative floors of (base book minus current residual) times months
  elapsed within current segment divided by segment length. First segment
  starts at commissioning, base book equals cost. Post current charge,
  reduce book, increase elapsed. Enter mature on final charge.
* detail ID Day — existing component, valid month Day (invalid), then existing posted entry for Day.
  Row Opening:Charge:Closing. A reversal removes this projection.
* undo ID Actor — service or mature, posted charge in current month
  (missing), controller only (denied). Reverse this charge completely,
  reenter service, same segment. Reposting allowed.
* close ID — new month seal ID. No pending assessments (pending), all
  service components have charge this month (incomplete). Require current
  month below 1200 (limit). Freeze report, advance month. Report includes
  active and disposed assets, excludes building. Gross sum component cost
  still in service or mature. Expense total charges this month including
  final charges. Loss total impairments booked in month. Carrying sum
  remaining books excluding disposed. Gain sum signed disposition gains
  in month.
* statement ID — seal row Month:Gross:Expense:Loss:Carrying:Gain.
* current — row key month, current month.

## Reassessment and disposal

* assess ID Ref Actor Amount Units — new reassessment on service component
  Ref. No current charge (posted), no pending assessment (pending).
  Controller only (denied). New carrying value Amount from residual through
  current book inclusive, remaining months Units 1..600 with total elapsed
  plus Units <=600 (invalid). State proposed.
* decide ID Actor Kind — proposed. Actor distinct from controller
  (separation). Kind approve or reject (invalid). Reject enters rejected.
  On approval record impairment of book minus new value in current month,
  reduce book and begin fresh segment for remaining months with new value.
  State approved. No restatement of sealed months.
* assessment ID — row Component:Month:NewValue:Remaining:Status:Loss.
  Loss zero before approval.
* dispose ID Actor Amount — service or mature, no current charge
  (posted), no pending assessment (pending). Actor distinct from controller
  (separation). Nonnegative proceeds Amount <=1000000. State disposed,
  record gain proceeds less book. Last nonremoved component disposed
  retires asset.
* sale ID — disposed component row Month:Actor:Proceeds:Gain.
* schedule ID — service or mature component. Map future uncharged month
  numbers through month 1200 or maturity (whichever first), including
  current if unposted, to projected charge decimal strings assuming no
  further changes.
