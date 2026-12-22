# Equipment rental and capital assets · version 1

Register rental. One peer call per command. Same input, precedence and
fault rules as contract.md. Company-owned serialized inventory is
withdrawn from pooled warehouse stock. Days and integer base cents.
Calendar starts at 1. Day inputs 1..365000. Amounts and counts positive
through 10^6 unless specified. Dashes and zeroes for absent IDs and
numbers. L~ warehouse reservations, cancellation and dispatch private
to rental. L~ merchant fund IDs likewise private.

## Asset register and depreciation

* advance Day — today < Day <=365000 else stale.
* class ID SKU Units Amount Day Tax — new asset class. Useful life Units
  1..36500 days, acquisition cost Amount, mandatory inspection interval
  Day 1..3650, salvage Tax 0..Amount-1.
* acquire ID Ref Site Actor — new serial in class Ref. Record site,
  custodian Actor and today. Status requested. No capital until activated.
* reserve ID — requested. Warehouse reserve ID=L~serial, SKU from class,
  Site, Units=1. Duplicate recovers. Mark held. Held retries ok.
* commission ID — held. Warehouse dispatch ID=L~serial, conflict
  recovers. On acknowledgment start depreciation today at class
  value and record initial inspection today. Status available.
  Available retries ok.
* value ID Day — commissioned asset, commissioned day <= Day <= today
  (invalid). One row Cost:Accumulated:Book:Disposal:Gain. Depreciation
  through Day = floor((cost-salvage) × elapsed / life), elapsed days
  after commission, capped at life and at disposal day. No suspension
  during maintenance. Book is cost less accumulated even after disposal.
  Disposal and Gain are zero until disposal. Gain = proceeds less book.
* retire ID Actor Amount — available or damaged, Actor different
  from custodian (forbidden), no reserved future or past bookings
  (busy), proceeds Amount >=0 (invalid). Record today. Status disposed.
* asset ID — serial row Class:Site:Custodian:Status:Commission:LastInspection:Meter:DisposalDay.
  Meter is lifetime usage from completed physical returns, including
  those awaiting assessment. Version 1 ends at Commission.
* snapshot ID Site — new immutable capital rollup for site. Sum only
  commissioned, undisposed assets for cost and accumulated. Include
  all historical disposal gains at site. Empty sites allowed.
* capital ID — saved row Site:Day:InService:Cost:Accumulated:Book:TotalGain.

## Contracts and forward reservations

* rate ID Ref Amount Units Tax — new tariff for class Ref, daily rate
  Amount 1..100000, included metered units per day Units 0..10000, excess
  unit price Tax 1..10000. Multiple tariffs.
* renter ID Ref Amount Day — new renter backed by sales buyer Ref.
  Unique buyer (duplicate). Damage deposit ceiling Amount positive up
  to 10^10, insurance valid through Day >= today. Read sales account Ref.
  Require active and PastDue zero (credit). Freeze primary buyer.
* insure ID Day — existing renter, strictly later than previous expiry
  (invalid). Preserve old reservations.
* deposit ID Ref Amount — new positive base deposit for renter Ref,
  <=10^10. Increase escrow, cannot exceed ceiling (limit).
* withdraw ID Ref Amount — new withdrawal ID (shared deposit namespace)
  for renter Ref, positive Amount <=10^10. Up to free escrow (funds).
* wallet ID — renter row Buyer:Insurance:Ceiling:Escrow:Held:Available:Owed.
  Held is sum of secured deposits on reserved, out and returned bookings.
  Owed is sum outstanding on assessed invoices. No implicit netting.

* find Ref Site Day Units — tariff Ref. Requested start Day >= today,
  duration Units 1..365, inclusive end <=365000 else invalid.
  Candidate assets available at Site, matching class, inspection valid
  through planned end (last inspection + interval >= end), no overlapping
  reservation or current rental. Least meter then earliest commission
  then ASCII asset ID. Return tariff-keyed Asset:Meter:End:Security, or
  empty error. Security = duration × daily rate.
* book ID Ref Key Actor Day Units — new booking on asset Ref and tariff
  Key, renter Actor. Check all three exist. Dates as find. Asset
  available (conflict), correct class (mismatch), inspection valid
  through end (inspection). No overlap with reserved bookings (busy).
  Insurance through end (insurance), no outstanding liability (debt),
  enough free escrow (funds). Record secured deposit and status reserved.
  No automatic reassignment or expiration on conflicts.
* extend ID Units — reserved or out. Additional positive days,
  total duration <=365 and end <=365000 (invalid). Same checks from
  inspection through funds, excluding own reservation, require only
  incremental escrow. Late extensions after current planned end give
  late before any other check after status.
* cancel ID Actor — reserved. Renter only (forbidden), release entire
  hold. Status cancelled. Permit cancellation after missed pickup.
* pickup ID Actor — reserved, renter (forbidden). Today in reserved
  inclusive interval (window). Asset available (busy), inspection valid
  through end (inspection), no outstanding liability (debt). Read
  sales account of renter's buyer. Require active without past due
  (credit). Mark asset and booking out. Freeze starting meter.
* booking ID — row Asset:Tariff:Renter:Start:End:Security:Status:Picked:Returned.
  Security is historical amount. Return dates zero before return.
* calendar ID — existing asset. Map of reserved or out bookings keyed
  by booking ID to Start:End:Status, including past reservations.

## Return custody and inspection

* return ID Units Actor — out booking. Custodian only (forbidden),
  new cumulative meter Units from starting meter through starting
  meter + 10^6 inclusive (invalid). Persist return today, update
  meter immediately. Asset awaiting. Booking returned.
* assess ID Actor Kind Amount — returned booking, inspector different
  from custodian and renter (forbidden). Kind clear with Amount=0,
  or damage with Amount positive through acquisition cost (invalid).
  Set asset available or damaged respectively. Update inspection date
  on clear only. Freeze bill. Apply security to bill immediately by
  reducing escrow by min(security,total), release any excess. Mark
  booking assessed, even with unpaid balance.
* invoice ID — assessed booking. Row Hire:Late:Usage:Damage:Total:Applied:Paid:Owed.
  Hire for full reserved duration regardless of pickup and return.
  Late charge twice daily rate per day past end. Usage charged at tariff
  excess unit price for positive excess over daily allowance times
  reserved duration. Total = sum of first four. Applied is escrow,
  Paid excludes escrow. Version 1 ends at Applied.
* pay ID Ref Amount Actor — new payment on assessed booking Ref,
  by renter (forbidden), 0 < Amount <= remaining balance, through
  2×10^11. Overpayment invalid.
* settle ID — assessed booking, no outstanding balance (balance).
  Call merchant fund ID=L~bookingID for full invoice Total including
  applied escrow. Duplicate recovers. Remember transferred.
  Transferred retries ok. Only this step transfers any rental proceeds.
* lien ID — renter. Map of assessed bookings with outstanding balances
  keyed by booking ID to Owed:DaysSinceReturn. Retain debt after disposal.

## Preventive and corrective maintenance

* inspect ID Actor Kind — available asset. Inspector different from
  custodian (forbidden). Kind clear or fail (invalid). On clear reset
  last inspection to today. On fail mark damaged. Keep reservations.
* work ID Ref SKU Units Amount Actor — new job on damaged asset Ref.
  SKU spare part, positive Units required, Amount quoted labor 1..10^6,
  Actor technician different from custodian (forbidden before numeric
  checks). Set asset repairing. Job planned.
* secure ID — planned job, warehouse reserve ID=L~P~jobID Site from
  asset SKU and Units from job. Duplicate recovers. Mark held, held
  retries ok.
* install ID Actor — held job, assigned technician (forbidden). Warehouse
  dispatch ID=L~P~jobID. Conflict recovers. Mark fitted. Fitted retries ok.
* certify ID Actor Kind — fitted job. Independent inspector neither
  custodian nor technician (forbidden). Kind pass or fail (invalid).
  Finish job as certified or failed. Pass restores asset available and
  resets last inspection date. Fail leaves damaged. Either incurs full labor.
* maintenance ID — job row Asset:SKU:Units:Amount:Technician:Status:Inspector.
* performance ID — commissioned asset including disposed. Row
  Billed:Collected:Transferred:ServiceCost:Depreciation:Net.
  Billed sums assessed totals. Collected includes applied escrow
  and payments, Transferred counts acknowledged amounts. ServiceCost
  sums completed labor only. Net = Billed minus ServiceCost minus
  depreciation today. No claim of profit net of consumables.
