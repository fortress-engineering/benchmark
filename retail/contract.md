# Retail command contract

Small and Moderate both support order handling, fulfillment and warranty exchanges. Moderate additionally supports the market, procurement, finance, inventory, manufacturing and settlement commands below. The JSON stream exposes one store per process.

## Orders

Each scenario begins with an empty catalog, customer register, order register and event ledger. A session accepts serial commands. Input and result are JSON objects, one pair per line in the conformance transport. Each result contains Code and State. State contains Products keyed by SKU with Price and Stock, Customers keyed by name with Boolean active flags, Orders keyed by ID with Customer, SKU, Units, Total and Status, History as an ordered array of ID, Action and Amount records, and Revenue. Empty maps and arrays stay present. The public protocol exercises observables, without mandating how to store them.

Use case-sensitive string identifiers, integer cents and counts, 64-bit execution, and Boolean flags. Missing fields assume the empty string, zero or false. The core domain uses well-typed commands up to 4096 bytes, at most 100,000 commands per session. Unknown Op returns unknown_operation. All rejected commands leave the entire state unchanged. Successful commands return ok. Check errors in listed order.

| Op | Rules |
|---|---|
| report | No mutation. |
| account | Empty Customer is invalid. Set Active. Deactivation only blocks new orders. |
| list | Empty SKU or Price outside 1..1,000,000 is invalid. Set unit price, retaining available stock and outstanding order amounts. |
| restock | Missing SKU gives unknown_product. Units must be positive and lifetime receipts per SKU after this command must not exceed 1,000,000, otherwise invalid. Reserve room for all possible releases including shipped returns. |
| place | Empty ID or Units outside 1..10,000 is invalid. Existing ID gives duplicate, including closed orders. Unknown or disabled customer gives inactive. Unknown product gives unknown_product. Insufficient available stock gives shortage. Reserve units immediately. Freeze line total at current price times units, with 10% off at 10 or more units, rounded half up to cents. |
| pay, ship, cancel, return | Missing order gives unknown_order. Unlisted transitions give conflict. Declined on an otherwise eligible payment gives declined. |

| Before | Action | After | Revenue movement | Stock movement |
|---|---|---|---|---|
| absent | place | reserved | 0 | −Units |
| reserved | pay | paid | +Total | 0 |
| paid | ship | shipped | 0 | 0 |
| reserved | cancel | cancelled | 0 | +Units |
| paid | cancel | cancelled | −Total | +Units |
| shipped | return | returned | −Total | +Units |

Every successful transition appends exactly one event with ID, Action equal to Op and signed revenue movement in Amount. No other action appends events. Revenue is the sum of paid and shipped order totals. Available stock is cumulative receipts less units on reserved, paid and shipped orders. Terminal orders remain visible. The receipts ceiling bounds each synthetic session and ensures returns can always be accepted.

## Fulfillment

Additional optional State fields are omitted when empty or zero. Day starts at 0. Deadlines maps order ID to a future day. Holds maps order ID to true. Subscriptions maps customer to true. Notices maps order ID to an object with Customer, Attempts and Status. The latter two maps implement a deterministic shipment notification outbox. New command fields are Day (integer) and Failed (Boolean). The simulation uses no machine clock or external network. The maximum representable business day is 365000.

| Op | Ordered checks and effects |
|---|---|
| amend | Unknown order gives unknown_order. Only reserved orders may change, otherwise conflict. Units outside 1..10000 gives invalid. Check available units including this order's current reservation, otherwise shortage. Replace quantity at current catalog price using the placement discount. Keep customer, deadline and SKU even for inactive customers. Append an amend event for zero cents. |
| schedule | Unknown order gives unknown_order. Any state except reserved gives conflict. Day must be strictly later than the current day and at most 365000, otherwise invalid. Replace the deadline. Successful payment or cancellation removes it. |
| advance | Day must strictly increase and be at most 365000, otherwise invalid. Expire all deadlines through the requested day in ascending order of deadline then UTF-8 order ID bytes. Each expired reservation becomes cancelled, returns its full amended quantity and records one expire event for zero cents. No external expire command exists. Remove those deadlines. |
| hold, release | Unknown order gives unknown_order. Only paid orders are eligible. Repeating hold or releasing an absent hold gives conflict, as does attempting either action in another state. Shipping a held order gives held. Cancellation remains possible and clears the hold. |
| subscribe | Customer must have an account, otherwise unknown_customer. Active true enables shipment announcements. False disables future announcements. Existing notices are unaffected. |
| deliver | Unknown notice gives unknown_notice. Only pending notices may be attempted, otherwise conflict. Increment Attempts. Failed false marks delivered. Failed true leaves pending until the third failure marks dead. A simulated failed delivery is an accepted, recorded attempt with code ok. |
| retry | Unknown notice gives unknown_notice. Only dead notices qualify, otherwise conflict. Reset to pending with zero attempts. |

Shipping for a subscribed customer creates one pending notice with zero attempts as part of the same transition. Return never removes it. Holds, scheduling, subscription and notice administration record no monetary history.

## Service commands

The service commands below use Op at top level, all arguments under Work (wire type trade.Input). ID references an existing retail order when stated. Key is a business identifier. Ref, From, To, Customer, SKU, Currency, Actor and Role are strings. Amount, Rate, Units, Day, Limit and Version are integers. Active denotes a Boolean. Default to zero values. Identifiers compare by exact bytes. Inputs are well-typed, integer fields bounded to ±1,000,000,000. Unless stated otherwise reject missing identifiers where checked or invalid scalar ranges with invalid. Unknown required keys give missing. Duplicate creation gives duplicate. Wrong state gives conflict. Unauthorized actor or role gives forbidden. Unsatisfied balance, quantity or capacity gives capacity. Apply checks from left to right. Reject atomically. Successful commands return ok. Record the exact wire fields defined in the shared Go data declarations. Omit empty top-level extension maps and slices and zero scalar projections. Record fields are always present. A map entry with value 0 remains unless deletion is explicit. The clock is the existing store Day. Amounts are integer minor units. Use checked business bounds before multiplication. These are simulated trade rules.

### Warranty exchanges at both scales

Keep a warranty exchange log for shipped retail orders. It records service replacements outside the ordinary sales and stock ledgers. It never restocks or reverses revenue. All four commands use Work.Key.

- warrant requires a shipped ID (missing if order absent, conflict otherwise), then nonempty Key and Actor (invalid), unused Key, Day strictly after today through 365000, Units positive and at most the order quantity less all its non-void authorizations (capacity). Create Warranties[Key] with Order equal ID, Clerk equal Actor, Units, Until equal Day, Status open.
- validate requires existing warranty, open status and original order still shipped, then today at most Until (expired), then nonempty Actor different from Clerk (forbidden). Record Agent equal Actor and set Status approved.
- replace requires existing approved warranty and original still shipped, then Units exactly authorized (mismatch). Mark replaced. No deadline after approval.
- withdraw requires an existing open or approved warranty. Set void, freeing the allocation, including after expiry or retail return.

### Billing and collection in Moderate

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

### Spares, transfers and reverse logistics in Moderate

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

### Delegation, sourcing, fabrication and financial export in Moderate

For the following guarded commands first require an active grant for Actor at the indicated site and named job (forbidden). When the site depends on a target object, look up that object first (missing). When a guarded operation lists both status and job, check target existence, then grant, then status, then individual identity restrictions. For direct-site plan, batch and audit, a missing site has no active grant (forbidden). For every new Key or Ref that must be nonempty and unique, return invalid for empty then duplicate for reused. A grant is active if not Revoked, today <= Until and all its ancestors are active. A revocation never rewrites old actions. No implicit clock mutations.

#### Authority and purchasing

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

#### Assembly and traceability

- component requires Role engineer and nonempty Actor. Require listed finished SKU and listed component Ref (missing), Units 1..100, nonempty unique Key, unique directed SKU to Ref pair (duplicate), and acyclic bill of materials after insertion (cycle). Store Parts[Key] with SKU, Material Ref and Units.
- removecomponent requires Role engineer and nonempty Actor, existing Part Key. Delete it. Existing work retains its allocation.
- plan requires planner at From, unpaused site (conflict), nonempty unique job Key, listed SKU, Units 1..10000, Day today..365000, and at least one direct part (incomplete). Reserve each direct material in ascending material SKU order for Units times required quantity, using the same usable FEFO policy as pick. Do not recursively manufacture. On insufficient stock return capacity without any holds. Create Jobs[Key] with Site From, SKU, Planner Actor, ordered Lines, Units, Due Day and Status scheduled.
- startjob requires existing scheduled job Key, foreman at site, Actor distinct from Planner (forbidden), today >= Due (early), all lines usable (blocked). Record Operator Actor and set running.
- abortjob requires existing scheduled or running job Key, planner at site. Restore held availability on all its lines, set aborted.
- complete requires existing running job Key, foreman at site, Actor equal Operator (forbidden), nonempty unused output bin Ref, all inputs usable (blocked), Amount overhead 0..1000000, Day > today and <= earliest input expiry (invalid). Consume reserved inputs from OnHand and Held, summing actual cost plus overhead. Set Value to total, Output Ref, Status finished. Create output bin at job site with finished SKU, Batch job Key, quantity job Units, expiry Day, unit Cost total divided by Units rounded UP. Reject before mutations if unit Cost > 1000000 (capacity). Direct input quantity guarantees sufficient room.
- tracebatch requires existing bin Ref and nonempty unused trace Key. Follow all descendant bins recursively via arrived moves and finished jobs consuming any ancestor. Include Ref. Store Traces[Key] with Origin Ref, sorted unique Bins, sorted unique sent Picks containing any descendant (empty [] if none). Set Blocked on all reached bins. No recursion through unrelated bins with the same batch name.

#### Treasury interface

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

## Moderate market operations

Use top-level fields. Actor and Role represent a simulated operator and desk. Operators never authenticate against a real service.

### Regional fulfillment

A paid purchase can ship as before or enter managed delivery. A managed order must have exactly its ordered units in active parcels to ship. Apply this check after status and hold checks. Otherwise return incomplete. Keep all manifests for audit, including cancelled and returned orders. Terminal quantities have no operational reservation. The first parcel fixes the route until all parcels are removed.

- route, pack and unpack require an existing ID (unknown_order), then status paid (conflict). Holds affect dispatch only.
- route requires zero packed units (conflict). Resolve the Country in the Locale country directory, and Region in the subdivision Book (default Country). The file's country_code must match Country. Use exact logical keys, with no path traversal, case folding or locale fallback. Missing label or key gives destination. Replace Routes[ID] with Country, Region, localized Label and Area (subdivision name, else region key).
- pack and unpack require a route (unrouted), then a nonempty globally unique active Parcel key (empty gives invalid). For pack, an occupied key gives duplicate. Require Units positive and at most the order's unallocated units (capacity). Save Parcels[Parcel] with ID and Units. Unpack removes only this order's matching parcel or returns unknown_parcel.

### After-sales service

A delivered shipment may need service even after a merchandise return. A goodwill award is distinct from a refund. Denial releases reserved value. Settled awards permanently count against the sales line. Currency is a display denomination for the service desk. The numerical unit remains one internal point per cent of the original sale, with no exchange or payment implied.

- claim requires an existing order (unknown_order), shipped or returned (conflict), a route (unrouted), nonempty Case and Actor and positive Points (invalid), unused Case (duplicate), then a translated Currency name for Locale (denomination). Require total points on that order excluding denied claims, including this one, at most order Total (capacity). Create Claims[Case] with ID, Actor, Points, localized Currency name, Due equal to current day plus seven, Status open.
- deny, approve or redeem require an existing Case (unknown_case). Deny or approve from open, redeem from approved, otherwise conflict. Deny or approve requires a nonempty Actor different from the claimant and Role service through Due inclusive or supervisor later. Only the original Actor may redeem. Failure gives forbidden. Set Status denied, approved or redeemed respectively. Return never silently deletes a service record.

### Regional governance

Independent regional budgets and payments control operate alongside ungoverned service. Approvals consume reserved capacity only once and remain attributable across teams. Returned goods enter an inspection and disposition workflow before any claim to supplier recovery.

- budget sets Budgets[Country] to Points. Require Role treasury and nonempty Actor (forbidden), listed English country and Points in 1..1,000,000,000 (invalid), and no reduction below all non-denied claim value for that market (capacity). New claims also check that remaining balance after the order cap (budget). When approving in a governed market, record Reviewer and move to audited instead of approved. Denial stays final. Previously approved cases remain valid.
- countersign requires an existing Case (unknown_case) in audited (conflict). A nonempty payments Actor distinct from both claimant and Reviewer (forbidden) authorizes redemption by moving to approved. Preserve Reviewer.
- interpret records Languages[Case] as the localized Language name in Locale. Require existing Case (unknown_case), open status (conflict), requester Actor (forbidden), then a supported nonempty name (language).
- inspect requires a returned order (unknown_order then conflict), nonempty quality Actor (forbidden), no previous inspection (duplicate), Units in 0..order quantity (invalid). Save Inspections[ID] with Inspector, Damaged and zero Recovered. This classifies the returned consignment without making a second stock adjustment.
- recover requires that inspection (unknown_inspection), a nonempty supplier Actor other than Inspector (forbidden), and positive Units at most Damaged minus Recovered (capacity). Increase Recovered in the same record. Partial recovery is permitted.

### Procurement, receiving and matching

A nonempty Actor is checked first (forbidden). Except on purchase, require an existing PO (unknown_purchase), then the listed Role (forbidden). The projected Purchases and Lots maps omit no fields within a record. Absent strings and amounts start empty and zero.

- purchase requires buyer, listed SKU (unknown_product), nonempty Supplier and PO, Units and Price each in 1..1,000,000 (invalid), unused PO (duplicate). Store SKU, Supplier, Buyer equal to Actor, Units and Price. Status draft.
- authorize or void requires manager distinct from Buyer (forbidden). Accept drafts only, plus void of approved purchases with no receipts (conflict). Record Approver and Status approved or void.
- receive requires receiving, approved status (conflict), nonempty Lot and positive Units within remaining quantity (invalid), then unused lot key (duplicate). Record PO, Receiver and Units. Increase Received. Quarantine the entire lot.
- grade requires quality, Lot belonging to PO (unknown_lot), a different Actor from Receiver (forbidden), ungraded lot (conflict) and Units from zero to the lot size inclusive (invalid). These are the accepted units. Enforce the original lifetime stock ceiling (capacity). Atomically credit stock, store Inspector and Accepted on the lot, update purchase Accepted and Rejected and set Status graded once the full purchase is classified. Zero acceptance credits nothing.
- invoice requires payables and graded status (conflict), nonempty Bill and Amount equal to Accepted times frozen Price (mismatch). Bill must be unique per supplier (duplicate). Store Bill and Invoiced equal to Amount, Status invoiced.
- settle requires treasury distinct from Buyer and Approver (forbidden), then invoiced status (conflict). Set Status settled. Never change sales revenue on these operations.
