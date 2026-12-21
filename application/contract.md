# Order service · core behavior v1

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

## Fulfillment extension v1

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

Shipping for a subscribed customer creates one pending notice with zero attempts as part of the same transition. Return never removes it. Holds, scheduling, subscription and notice administration record no monetary history. The shared HTTP adapter journals all requests including rejections. All listed error codes preserve the entire state. The original contract remains byte-compatible on streams using only its commands.
