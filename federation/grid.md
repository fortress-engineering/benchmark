# Electricity procurement and supplier settlement

Service grid. Independently governed uniform price auctions for external
purchases. Same slot numbering as metering. Prices in cents per energy
unit. All ties use case-sensitive ASCII ordering.

## Competitive allocation

* invite ID Site Day Units Amount Actor — new purchasing round under
  active charter.unit ID=Site. First validate start Day a slot, requested
  volume Units 1..1000000, maximum price Amount positive. Capture buyer
  Actor. State bidding.
* bid ID Ref Actor Units Amount — new offer on bidding round Ref.
  Supplier Actor distinct from buyer (separation), no other standing
  bid by this supplier on this round (duplicate). Units and Amount
  positive, price Amount at most round maximum (ceiling). State standing.
* withdraw ID Actor — standing bid, supplier only (denied). Enter withdrawn.
* void ID Actor — bidding round. Buyer only (denied). Round cancelled,
  standing offers rejected.
* clear ID Actor — bidding round. Actor distinct from buyer and all
  standing suppliers (separation). Standing volume covers request (short).
  Fill cheapest price levels first, highest winning price sets uniform
  price. Oversubscribed level allocated pro rata by bid volume, floors
  then remaining units by descending fractional remainder then ascending
  bid ID. Nonzero winners awarded, other standing bids rejected. Enter
  allocated. Save auctioneer Actor.
* award ID — row Round:Supplier:Volume:Price:Status:Won.
* round ID — row Unit:First:Buyer:Volume:Ceiling:Status:Auctioneer:Price.
* confirm ID Actor Ref — allocated. Actor distinct from buyer and
  auctioneer (separation). Call charter.sign ID Actor Ref Site=unit
  Key=grid Kind=procure Amount=requested volume (quantity mandate).
  Enter committed.
* book ID — existing round, map bid IDs except withdrawn to
  Supplier:Volume:Price:Won.

## Balancing

* allocate ID Ref Key — new consumption line under committed round Ref.
  Metering period Key unused on any nonremoved line (duplicate).
  Read metering.consumption ID=Key. Same unit and start slot (mismatch).
  Same last slot as other attached lines (mismatch). At most one attached
  line per facility on this round (duplicate). Freeze totals. Enter attached.
* remove ID — attached line on committed round. Enter removed.
* line ID — row Round:Period:Facility:Last:Import:Export:Estimates:Status.
* reconcile ID Actor Amount Tax — committed round, auctioneer only
  (denied), balancing buy price Amount from uniform price through 1000000,
  sell price Tax from zero through uniform price (invalid). At least one
  attached line (empty). Net demand sums signed net imports. Charge =
  requested volume times uniform price, plus any shortfall purchased at
  balancing buy, less surplus sold at balancing sell. Allow negative
  charges. Freeze totals. Attached lines enter settled. Round provisional
  if any estimates, otherwise balanced.
* countersign ID Actor — provisional. Actor neither auctioneer nor buyer
  (separation). Enter balanced.
* balance ID — provisional, balanced or closed. Row
  Demand:Contracted:Buy:Sell:Charge:EstimatedSlots.
  Buy and Sell are balancing quantities, not prices.

## Remittance control

* invoice ID Ref Actor Amount — new remittance against awarded bid
  Ref of balanced round. Supplier only (denied). Amount equal to award
  quantity times uniform price (mismatch). One nonvoid remittance per
  bid (duplicate). State pending. For invoice only extend input Amount to 10^12.
* reject ID Actor — pending. Buyer only (denied). Enter void.
* approve ID Actor — pending. Independent of supplier, buyer and
  auctioneer (separation). Enter approved.
* settle ID Ref — approved or partial. Wire Ref unused on this authority
  (duplicate). Read treasury.wire ID=Ref. Require final (waiting), principal
  within unpaid balance (excess). Apply toward balance. Enter paid if
  satisfied else partial.
* payable ID — row Bid:Amount:Status:Paid.
* evidence ID — remittance map wire IDs to principal.
* close ID — balanced, paid remittance on every awarded bid (incomplete).
  Enter closed.
* report ID — closed. Map each winning supplier to AwardedVolume:Payment.
  Balancing trades settle externally and are excluded.
