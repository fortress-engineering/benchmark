# Contract sales and distribution 1

Extend the network with a separately durable sales office using
wire.Register("sales", handler). Same wire, transport, status codes,
error precedence and defaults as contract.md. Default day 1. Currency
is always integer minor units. All customer sales including tax are
in quote currency. Credit limits and receipts use base currency.
A settlement rate is base minor units per 10000 foreign units. For all
nonnegative ratios use half up at each indicated step. Sale prices
<= 100000, quantities <= 10000, rate 1..50000, percentages 0..10000
basis points. Limits and customer statements may reach 10^12. Outside
these numeric bounds give invalid at the corresponding range check.
ASCII identifiers in public inputs. Prefix S~ is exclusive to sales
for warehouse reservations, carrier bookings and merchant order imports.
Other writers cannot create, cancel or dispatch these reservations, book
these parcels, or create these orders. They may read them, deliver the
parcels and request aftercare on completed sales. Sales never trusts
independently supplied totals. One transactional peer call per step,
deferred on offline/lost, propagate errors unless otherwise stated.

## Buyer control and pricing

* customer ID Amount Kind Day — new customer with positive base credit
  limit Amount, currency Kind and payment terms Day (1..90) else invalid.
  Status active. No implied rate.
* block ID / release ID — existing buyer active / blocked respectively.
  Blocking prevents new commitments, preserves fulfillment rights.
* limit ID Amount — buyer, positive revised limit else invalid, cannot
  fall below current exposure (exposure).
* clock Day — strictly advance through day 365000 else stale.
* rate ID Kind Amount — new rate ID for currency Kind, valid rate else
  invalid. Becomes current immediately. Prior prices do not change.
* account ID — ID row Currency:Limit:Terms:Status:Exposure:PastDue:RealizedFX.
  Exposure is unsettled base principal of confirmed sales including
  fulfilled sales less cancellations and applied principal. PastDue is
  unpaid invoiced base principal past due (today > due date). RealizedFX
  is base cash applied less principal relieved. Neither credit notes
  nor merchant refunds change this trade-credit register.
* tariff ID SKU Kind Amount Units Day — new tariff key. Currency Kind,
  positive price and minimum quantity, expiry >= today else invalid.
  Active initially. Multiple matching tariffs permitted.
* retire ID — active tariff only. No repricing of frozen offers.
* deal ID Ref SKU Amount Units Day — new customer agreement on active
  buyer Ref (blocked), SKU, positive negotiated unit price, positive
  lifetime quota Units and expiry >= today else invalid.
* quota ID — deal row Buyer:SKU:Price:Units:Available:Expiry. Finalize
  usage at sale confirmation, restore on cancellation only.
* promotion ID SKU Kind Amount Tax Day — new discount pool SKU, currency
  Kind, positive lifetime discount allowance Amount, rate Tax strictly
  between 0 and 10000, expiry >= today else invalid. Can combine with deal.
* pool ID — row SKU:Currency:Allowance:Rate:Remaining:Expiry.

## Binding offers and receivables

* quote ID Ref SKU Site Units Tax Day [Key] — new offer, existing active
  buyer Ref (blocked), positive quantity, valid tax rate including endpoints,
  expiration >= today (invalid), current currency rate (unpriced).
  Select cheapest active tariff in currency and SKU with minimum <= Units
  and expiry >= requested expiry. Tie by ASCII ID. No match unpriced.
  Substitute a deal only if it is cheaper, belongs to buyer and SKU,
  covers quantity with remaining quota and lasts through offer. Same tie
  rule. Key, when present and nonempty, identifies a promotion. Require
  existing, matching SKU/currency and coverage through offer (mismatch).
  Freeze unit price × units as list; discount is rounded rate × list,
  capped by remaining promotion allowance. Tax is rounded on list minus
  discount. Freeze gross and gross converted to base at current rate.
  Require both positive (dust). Quotation does not reserve any resources.
* offer ID — ID row Buyer:SKU:Site:Units:Tariff:Deal:Promo:List:Discount:Tax:Gross:RateID:Base:Expiry:Status.
  Missing identifiers dash. Status open until won or withdrawn. Version
  1 ends at Gross.
* abandon ID — existing open offer. Mark withdrawn.
* sale ID Ref Actor — new sale from open offer Ref. Require today <=
  expiry (expired), active buyer (blocked), no PastDue (overdue), sufficient
  unused deal units (quota), promotional allowance (budget), then available
  base credit (credit). Freeze commitment even if tariff retired since
  quote. Mark offer won and sale committed. Preserve Actor as origin.
* allocate ID — committed sale. Call warehouse reserve ID=S~saleID
  with Site, SKU and Units from offer. Duplicate confirms a lost reply
  under exclusive issuance. Mark reserved. Reserved retries ok.
* recall ID Actor — reserved only. Actor different from sale origin
  (forbidden). Mark recalling before cancel. This precludes a dispatch race.
* cancel ID — recalling sale, cancelled retries ok. Call warehouse cancel
  ID=S~saleID. Conflict confirms already cancelled under exclusive custody.
  Mark cancelled and release exposure, quota and discount.
* pick ID Actor — reserved sale, Actor different from origin (forbidden).
  Mark picking, record picker. No further cancellation.
* ship ID — picking sale, shipped retries ok. Call warehouse dispatch
  ID=S~saleID. Conflict confirms prior dispatch, frozen propagates.
  Mark shipped and freeze shipping day.
* route ID — shipped sale, moving retries ok. Call carrier book with
  ID=S~saleID, Ref=buyerID, Site and Units. Success marks moving.
* prove ID — moving sale, delivered retries ok. Query carrier track
  ID=S~saleID. On delivery mark delivered and record today.
* export ID — delivered sale, exported retries ok. Call merchant order
  ID=S~saleID with SKU, Units, Amount=Gross and Tax from offer.
  Duplicate confirms committed import. Mark exported. Normal workflows
  wait for acknowledgement before initiating aftercare. This is a
  caller sequencing rule. The merchant may act as soon as its own
  import commits, including during a lost acknowledgement. An export
  retry must preserve any intervening use of the entitlement.
* progress ID — sale row Offer:Actor:Status:Picker:ShippedDay:DeliveredDay:Invoice.
  Absent IDs dash, days zero. Exported persists even after billing.
* bill ID Ref Actor — new invoice on exported sale Ref, not previously
  invoiced (duplicate), Actor different from origin and picker (forbidden).
  Due today plus buyer terms. No second exposure on invoicing.
* receivable ID — invoice row Sale:Buyer:Gross:Base:Due:PaidForeign:PaidBase:CashBase:Status.
  Status open until all gross applied then paid. PaidBase denotes principal.
* deposit ID Ref Amount Actor — new base cash receipt for buyer Ref,
  positive Amount else invalid, tied to cashier Actor. Buyer may be blocked.
* receipt ID — row Buyer:Cashier:Amount:Unapplied.
* apply ID Ref Key Units Actor — new application of payment. Invoice Ref
  exists and open, receipt Key exists and same buyer (mismatch), Actor
  different from cashier (forbidden), Units is positive **foreign cents**
  <= remaining gross else invalid (override quantity bound to 10^9).
  Cash = Units converted at CURRENT rate. Principal is increase of rounded
  cumulative fraction of original invoice Base applied, numerator is
  cumulative PaidForeign, denominator Gross. Round half up. Both cash and
  principal positive (dust). Receipt has enough cash (funds). Consume it,
  update realized FX, reduce exposure and retain Actor and rate ID.
* allocation ID — payment application row Invoice:Receipt:Foreign:Principal:Cash:RateID:Actor.
* age ID — customer ID row NotDue:Days1to30:Days31to60:Older in base
  principal. Uninvoiced commitments excluded.
* chase ID Ref Day Actor — new collection case for overdue open invoice
  Ref (notdue if not open and overdue), Day > today else invalid, no
  existing unresolved case for that invoice (duplicate). Freeze overdue
  principal as promise amount, even if prior rounding reduced it to
  zero while some foreign cents remain unpaid. Initial status promised.
* review ID — promised case. If invoice now paid mark resolved. Else if
  today > promise day mark broken and block buyer. Otherwise early.
* collection ID — case row Invoice:PromiseDay:PromisedPrincipal:Actor:Status.
  A broken case remains historical and no longer counts as unresolved.
* statement ID Ref — new sealed buyer statement. Store current Day,
  Exposure, PastDue, RealizedFX and unapplied base cash at issuance.
* history ID — sealed statement row Buyer:Day:Exposure:PastDue:RealizedFX:Unapplied.
  No subsequent mutation changes this record.

Read requests and rejections have no effects. No shared business libraries.
Use source-level tests for risky monetary and external recovery decisions.
The warehouse, merchant and carrier are independently committed. Changes
to their authorization must stay in the common trusted wire host.
