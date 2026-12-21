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
