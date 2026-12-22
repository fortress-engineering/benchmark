# Order desk · conventional Go

The command-line program owns JSON framing. Business operations live in the internal shop package. Store holds the live data for one serial session. Use direct package calls and small functions grouped by business operation. Keep validation and each complete state update together. The calling process serializes commands. A rejection must leave every observable collection unchanged.

Use integer cents and ordinary maps. Reuse the existing pricing rule when changing a reservation. Clearing a reservation must extinguish outstanding timers. A successful shipping transition is responsible for any corresponding announcement. Preserve observable event order, including ties on a business day.

## Development

Use a 64-bit Go toolchain. Run `go test ./...`, `go vet ./...` and `go build .` from the module root. Format Go sources with gofmt. The isolated controller exposes equivalent test, vet, build and format checks. Standard library only. Keep the JSON-lines interface stable and emit a complete response per command. Add focused regression tests and update guidance for changed behavior.

## Managed dispatch

After payment, route an ID using Country and Region with the Locale for the country label and optional subdivision Book. The pinned tables directory supplies exact keys. Pack positive Units under a fresh Parcel reference or unpack a matching one. The first outstanding parcel locks the route. Managed dispatch requires a fully packed order and rejects active holds. A historical order with no route needs no packing. Closed manifests remain available for reconciliation. Use go test ./... for contract samples.

## Service desk

A routed shipment (including a subsequent return) qualifies for goodwill points. Submit claim with ID, Case, Actor, positive Points, Locale and Currency. Awards share an order cap equal to the frozen sale total. A distinct service Actor can approve or deny a Case for seven days inclusive. Later decisions need the supervisor Role. Only the claimant may redeem once. Denial releases allowance. Points never post to sales revenue.

## Market governance

Use budget to set a treasury ceiling for Country in Points. Reservations across the region must fit, including previous and redeemed awards. In a governed market, approval goes to audited. A separate payments Actor must countersign before redemption. Claimants can interpret an open Case with the requested Locale and Language. After a return a quality Actor can inspect an ID recording damaged Units. A different supplier Actor can recover these in installments. Recovery does not restock goods a second time.

## Replenishment and accounts payable

Open a purchase with PO, SKU, Supplier, Units and Price as buyer. A separate manager can authorize it or void before any delivery. A receiving Actor records each Lot against an authorized PO. A different quality Actor grades the lot with accepted Units. Only accepted quantity enters the sales stock ledger. After every unit is graded, payables can invoice with a distinct Bill and matching Amount. A treasury Actor then settles. Actor is mandatory for all these commands. Keep the buyer and approver outside settlement.

## Service network

The following service commands use Op at top level, all arguments under Work (wire type trade.Input). ID references an existing retail order when stated. Key is a business identifier. Ref, From, To, Customer, SKU, Currency, Actor and Role are strings. Amount, Rate, Units, Day, Limit and Version are integers. Active denotes a Boolean. Default to zero values. Identifiers compare by exact bytes. Inputs are well-typed, integer fields bounded to ±1,000,000,000. Unless stated otherwise reject missing identifiers where checked or invalid scalar ranges with invalid. Unknown required keys give missing. Duplicate creation gives duplicate. Wrong state gives conflict. Unauthorized actor or role gives forbidden. Unsatisfied balance, quantity or capacity gives capacity. Apply checks from left to right. Reject atomically. Successful commands return ok. Record the exact wire fields defined in the shared Go data declarations. Omit empty top-level extension maps and slices and zero scalar projections. Record fields are always present. A map entry with value 0 remains unless deletion is explicit. The clock is the existing store Day. Amounts are integer minor units. Use checked business bounds before multiplication. These are simulated trade rules.

## Return authorization

Keep a warranty exchange log for shipped retail orders. It records service replacements outside the ordinary sales and stock ledgers. It never restocks or reverses revenue. All four commands use Work.Key.

- warrant requires a shipped ID (missing if order absent, conflict otherwise), then nonempty Key and Actor (invalid), unused Key, Day strictly after today through 365000, Units positive and at most the order quantity less all its non-void authorizations (capacity). Create Warranties[Key] with Order equal ID, Clerk equal Actor, Units, Until equal Day, Status open.
- validate requires existing warranty, open status and original order still shipped, then today at most Until (expired), then nonempty Actor different from Clerk (forbidden). Record Agent equal Actor and set Status approved.
- replace requires existing approved warranty and original still shipped, then Units exactly authorized (mismatch). Mark replaced. No deadline after approval.
- withdraw requires an existing open or approved warranty. Set void, freeing the allocation, including after expiry or retail return.

## Aftermarket billing and collection

These service charges are additional obligations tied to shipments. They are independent of original sale revenue. A buyer uses one settlement currency. Rate for FX means base cents per 100 foreign cents. Round every stated conversion half up. Charges and receipts post to an auxiliary signed journal, without new retail events. For each posting append one Entry with Action equal Op, Key equal Key, Day today, and the specified signed deltas. Unmentioned fields are zero. Require Debtors + Bank + Holding + Income + Tax + FX + Loss = 0 per posting. Posting commands first reject closed if today is less than ClosedThrough. All other checks follow in listed order.

- terms requires active Customer (inactive), Currency USD/EUR/GBP, Limit 1..1000000000, Day 1..90, Rate 0..2500 basis points. If existing, require unchanged Currency (conflict) and Limit at least total Open in that customer's Invoices (capacity). Set Terms[Customer] credit Limit, Days, TaxRate, Currency retaining Frozen.
- suspend requires existing Terms, then changed Active (conflict). Set Frozen to Active. Existing invoices can still be collected.
- rate requires Currency EUR or GBP, Rate 1..1000. Set Rates[Currency]. USD always uses 100.
- offer requires existing Terms then existing retail ID shipped to Customer (conflict for wrong status or customer), nonempty Key, unused Key, Amount 1..1000000 and Day in today..365000. A discount Rate in 0..5000 basis points applies first. Freeze Net = Amount minus half-up discount, Tax = rounded Net times terms TaxRate / 10000, and prevailing currency Rate (missing if unset). Save Offers[Key] with Customer, Order, Net, Tax, Until equal Day, Rate and Status quoted.
- revoke requires existing quoted offer. Set revoked.
- bill (posting) requires existing quoted offer Key, today at most Until (expired), customer active with terms unfrozen (inactive), original still shipped, no invoice of this customer with Open positive and Due strictly before today (overdue), and combined Open including new Net + Tax within current Limit (capacity). Set offer billed. Set Invoices[Key] with Customer, Open equal Net + Tax, Due today plus current terms Days. Journal Debtors +converted gross, Tax -converted tax and Income the balancing remainder.
- deposit (posting) requires existing Terms, nonempty Key, unused receipt key, Amount 1..10000000, prevailing customer Rate (missing if unset). Receipts[Key] stores Customer, Free equal Amount, Rate and Amount. Post Bank +converted amount and Holding its negative.
- match (posting) requires nonempty Key, unused allocation key, existing invoice Ref and receipt From, same customer (mismatch), invoice not Disputed (conflict), Amount positive within both Open and Free (capacity). Reduce both by Amount. Allocations[Key] stores Invoice, Receipt, Amount, Debt and Cash. Debt is the drop in converted Open at the offer rate, Cash the drop in converted Free at receipt rate. Post Debtors -Debt, Holding +Cash, FX balancing.
- unmatch (posting) requires existing allocation Key, not Reversed and invoice not Written (conflict), reversal must be latest unreversed allocation affecting either invoice OR receipt in journal match order (sequence). Mark Reversed, restore both balances and negate all three original deltas.
- dispute requires existing invoice Key then positive Open and changed Disputed (conflict). Set Disputed to Active.
- chase requires existing invoice Key with positive Open and no dispute, today strictly past Due (early), and no previous reminder for this invoice today (duplicate). Set Last today and increment Notices.
- forgive (posting) requires existing invoice Key, positive Open, no dispute, at least two reminders (conflict), then manager Role and nonempty Actor. Set Written true and Open zero. Post Debtors negative converted remaining balance at offer rate, Loss the opposite.
- statement requires nonempty Key, unused statement key, existing receipt Ref not assigned to any statement (conflict), Amount exactly its rounded base value (mismatch). Set Statements[Key] to Ref.
- closebooks requires Day in ClosedThrough+1..today+1 (invalid). All receipts must have statements (unmatched) and no invoice may be Disputed (conflict). Set ClosedThrough to Day. No retroactive edits or implicit rescaling.

## Regional spares, transfers and reverse logistics

Use a dedicated service-spares inventory for the existing warranties. Retail stock is unaffected. Start with empty depots. Bin stock is physical OnHand, including Held. Free means OnHand minus Held. A bin is usable when not Blocked and today strictly before Expires. Capacity at a depot counts physical units plus outstanding inbound transfer units. Pausing a depot blocks intake and new reservations there. Completion of existing movements is still allowed. Stock cost is in base cents.

- depot requires nonempty Key, Limit 1..1000000, unique depot. Create Depots[Key] with Limit.
- pause requires existing depot Key, changed Active (conflict). Set Paused to Active.
- inbound requires existing unpaused depot To, listed SKU (missing), nonempty Key and Ref (supplier batch), unused bin Key, Units and Amount (unit Cost) 1..1000000, Day strictly after today through 365000, capacity at To. Create Bins[Key] with Site To, SKU, Batch Ref, OnHand Units, Cost Amount and Expires Day.
- isolate requires existing bin Key, changed Active (conflict). Set Blocked to Active. Held quantities stay assigned.
- count requires existing bin Key, no Held (conflict), Units in 0..1000000, nonempty Actor (forbidden), available site capacity for an increase. Replace OnHand. Append Counts entry with Bin Key, Before and After quantities, Actor, Day today. Corrections on a paused site are allowed.
- move requires nonempty unused transfer Key (invalid then duplicate), existing bin Ref, usable bin (blocked), existing depot To, different from source and unpaused (conflict), Units positive within Free (capacity), destination capacity. Decrease OnHand at source. Store Moves[Key] with Bin Ref, To, Units and Status transit. Reserve destination space.
- arrive requires existing transit move Key, nonempty unused bin Ref (invalid then duplicate). Create Bins[Ref] with copied source SKU, Batch, Cost, Expires, Blocked, site To, OnHand equal moved units, Held zero. Set move arrived and Child Ref. Even expired arrivals may be received.
- divert requires existing transit move Key. Require room at original depot (capacity). Restore quantity to source, set move reversed and release destination capacity.
- pick requires nonempty unused pick Key (invalid then duplicate), existing approved warranty Ref, order still shipped and no other held or sent pick for that warranty (conflict), existing unpaused depot From, then enough usable Free for the full warranty quantity (capacity). Allocate across matching order SKU bins at From in increasing Expires then UTF-8 bin key. Increase Held. Store Picks[Key] with Warranty Ref, Site From, Status held, ordered Lines of Bin, Units and Cost (unit cost).
- releasepick requires existing held pick Key. Decrease all its Held quantities and mark released.
- dispatch requires existing held pick Key, warranty already replaced and retail order still shipped (conflict), all assigned bins usable (blocked). Subtract Units from OnHand and Held for each line, mark sent. Save pick Value as total cost and SentDay today.
- rma requires nonempty unused RMA Key (invalid then duplicate), existing sent pick Ref, no other RMA on it (duplicate), today at most SentDay+30 (expired). Store RMAs[Key] with Pick Ref and Status authorized.
- receiveback requires existing authorized RMA Key. Require capacity at the original pick site to restore all units. Restore the original OnHand quantities to their bins, set each Blocked true and mark RMA received.
- dispose requires existing received RMA Key. For Active false (scrap), require each original bin still has Free at least its returned line (capacity), remove those units, leave Blocked untouched, mark RMA scrapped. For Active true (release), all original bins must be unexpired (expired), unblock them and mark RMA released.
- recall requires nonempty unused recall Key (invalid then duplicate), nonempty Ref identifying an existing batch (missing even if empty). Block every bin belonging to the batch. Record Recalls[Key] with Batch Ref, sorted Picks containing at least one line of the batch among sent picks (empty list [] if none), Units equal total current physical quantity in the batch across depots, including Held but excluding transit. This is a point-in-time investigation.
- policy requires existing site From, listed SKU, nonempty Key, 0 <= Units (floor) < Limit (target) <= site limit, no other policy key for this site and SKU (duplicate). Reuse of Key must retain site and SKU (conflict). Save Policies[Key] with Site, SKU, Floor, Target.
- forecast requires existing policy Key, Day window 1..365. Sum all Units from sent picks at that site matching SKU with SentDay > today-Day, even if returned. Available = usable Free there plus all inbound transit for that SKU. Need = max(0, Target - Available) if Available below Floor, else 0. Store Forecasts[Key] with Day today, Demand, Available, Need, Version previous version plus one (first 1). This is a snapshot, recomputed only here.

## Delegated operations, sourcing, fabrication and financial export

The following commands are additive. Operational Roles on old commands remain unchanged. For the following guarded commands first require an active grant for Actor at the indicated site and named job (forbidden). When the site depends on a target object, look up that object first (missing). When a guarded operation lists both status and job, check target existence, then grant, then status, then individual identity restrictions. For direct-site plan, batch and audit, a missing site has no active grant (forbidden). For every new Key or Ref that must be nonempty and unique, return invalid for empty then duplicate for reused. A grant is active if not Revoked, today <= Until and all its ancestors are active. A revocation never rewrites old actions. No implicit clock mutations.

### Authority and purchasing

- grant requires Role admin and nonempty Actor, existing depot From, nonempty Key and To (assignee), Ref one of planner, buyer, auditor, foreman, cashier, broker, Day today..365000, unused Key, and assignee different from Actor (forbidden). Create Grants[Key] with Site From, Holder To, Job Ref, Until Day and empty Parent.
- delegate requires existing grant Ref, active and held by nonempty Actor (forbidden), nonempty Key and To, unused Key, Day today..parent Until, no occurrence of To among holders up to root (conflict). Copy grant with new Holder, Until and Parent Ref.
- rescind requires existing grant Key not already Revoked (conflict), then nonempty Actor who is admin Role or holder of its immediate parent (forbidden). Set Revoked.
- vendor requires Role admin and nonempty Actor, nonempty Key, Limit 1..1000000000, Day 1..365. Require Limit >= sum of Units times Price on approved or ordered contracts for that vendor (capacity). Set Vendors[Key] Limit and Lead, retaining Frozen.
- blacklist requires Role admin and nonempty Actor, existing vendor Key, changed Active (conflict). Set its Frozen. Existing ordered deliveries can still complete.
- source requires existing forecast Ref, planner at its policy site, existing non-frozen vendor From (conflict), nonempty unused contract Key, Version equal forecast Version (stale), remaining Need positive after subtracting all non-cancelled contracts for that policy and version (capacity), Amount unit price 1..1000000. Create Contracts[Key] for the entire remaining quantity. Store Policy Ref, Version, Vendor From, Units, Price, Buyer Actor, Due today + Lead and Status draft.
- award requires existing draft contract Key, buyer at policy site, Actor distinct from Buyer (forbidden), vendor not Frozen (conflict), current forecast Version still equal (stale), enough available vendor Limit for the full contract value (capacity). Store Officer Actor and set approved.
- tender requires existing approved contract Key, buyer at site, Actor equal Officer (forbidden), vendor not Frozen (conflict), nonempty Ref (external order ID) unused across all contracts (duplicate). Set ordered and External Ref.
- abandon requires existing draft or approved contract Key, planner at site, Actor equal Buyer (forbidden). Set cancelled.
- unload requires existing ordered contract Key, auditor at site, Actor distinct from Buyer and Officer (forbidden), nonempty unused bin Ref, Day strictly after today through 365000, unpaused site (conflict) with capacity for entire quantity. Receive all into Bins[Ref] with Batch equal external order ID, site and SKU per policy, cost per Price, expiry Day, held zero. Set contract Bin Ref, Status received and Late true if today > Due, else false.
- reconcile requires existing received contract Key, cashier at site, Amount equal Units times Price (mismatch), nonempty From unused as Remittance for the same vendor (invalid then duplicate). Record Remittance From and set settled.

### Assembly and traceability

- component requires Role engineer and nonempty Actor. Require listed finished SKU and listed component Ref (missing), Units 1..100, nonempty unique Key, unique directed SKU to Ref pair (duplicate), and acyclic bill of materials after insertion (cycle). Store Parts[Key] with SKU, Material Ref and Units.
- removecomponent requires Role engineer and nonempty Actor, existing Part Key. Delete it. Existing work retains its allocation.
- plan requires planner at From, unpaused site (conflict), nonempty unique job Key, listed SKU, Units 1..10000, Day today..365000, and at least one direct part (incomplete). Reserve each direct material in ascending material SKU order for Units times required quantity, using the same usable FEFO policy as pick. Do not recursively manufacture. On insufficient stock return capacity without any holds. Create Jobs[Key] with Site From, SKU, Planner Actor, ordered Lines, Units, Due Day and Status scheduled.
- startjob requires existing scheduled job Key, foreman at site, Actor distinct from Planner (forbidden), today >= Due (early), all lines usable (blocked). Record Operator Actor and set running.
- abortjob requires existing scheduled or running job Key, planner at site. Restore held availability on all its lines, set aborted.
- complete requires existing running job Key, foreman at site, Actor equal Operator (forbidden), nonempty unused output bin Ref, all inputs usable (blocked), Amount overhead 0..1000000, Day > today and <= earliest input expiry (invalid). Consume reserved inputs from OnHand and Held, summing actual cost plus overhead. Set Value to total, Output Ref, Status finished. Create output bin at job site with finished SKU, Batch job Key, quantity job Units, expiry Day, unit Cost total divided by Units rounded UP. Reject before mutations if unit Cost > 1000000 (capacity). Direct input quantity guarantees sufficient room.
- tracebatch requires existing bin Ref and nonempty unused trace Key. Follow all descendant bins recursively via arrived moves and finished jobs consuming any ancestor. Include Ref. Store Traces[Key] with Origin Ref, sorted unique Bins, sorted unique sent Picks containing any descendant (empty [] if none). Set Blocked on all reached bins. No recursion through unrelated bins with the same batch name.

### Treasury interface

- batch requires cashier at From, nonempty unique batch Key. Create Batches[Key] with Site From, Clerk Actor, Status open, Refs empty array.
- attach requires existing open batch Key, cashier at its site, same Actor as Clerk (forbidden), existing statement Ref not used in any batch (duplicate). Append statement Ref in command order and increase Value by rounded base receipt amount.
- detach requires existing open batch Key, cashier at site, same Actor as Clerk (forbidden), Ref in Refs (missing). Remove that entry, preserving order and subtract its base amount.
- certify requires existing open batch Key, auditor at site, different Actor from Clerk (forbidden), at least one entry (incomplete), Amount equal Value (mismatch). Record Auditor Actor, set sealed.
- enqueue requires existing sealed batch Ref, broker at site, nonempty unused message Key. Mark batch queued and create Messages[Key] with Batch Ref, Status ready, Due today.
- lease requires existing ready message Key, broker at batch site, today >= Due (early). Set Owner Actor, Until today + 2, increment Attempts and set leased.
- ack and nack require existing leased message Key, broker at site, Actor equal Owner (forbidden), Version equal Attempts (stale), today < Until (expired). Clear Owner and Until. On ack require nonempty Ref unused as remote acknowledgement across all messages (invalid then duplicate), set Remote Ref, message delivered, batch exported. On nack if Attempts divisible by 3 mark dead, otherwise ready. In either failure set Due to today + Attempts.
- reap requires existing leased message Key, broker at site, today >= Until (early). Apply nack effects irrespective of owner and version.
- replay requires existing dead message Key, auditor at site, Actor different from original batch Clerk (forbidden). Set ready, Due today, retain Attempts.
- audit requires auditor at From then nonempty unique snapshot Key. For this site store Snapshots[Key] with Site, Day today, Stock (sum OnHand times Cost including blocked), Committed (approved or ordered contract value), WIP (running job reserved cost), Exported (sum exported batch Value), Pending (count messages for site other than delivered), and Debt (global journal Debtors sum, replicated for the cross-site report). Keep previous snapshots unchanged.
