# Order desk · ports and adapters

The application core defines the Commands input and Store output ports. Compose adapters in the process entry point. Keep application policies in core and transport or storage mechanics in adapters. Extend a port only when an interaction requires it. Never import adapters from the core.

The memory adapter provides a live view borrowed for one serial operation. Use store methods for writes. Check every precondition before issuing any changes. The outer service journals a command as one unit. Keep pricing, scheduling and notice decisions independent from encoding. Preserve deterministic event order across replays.

## Development

Use a 64-bit Go toolchain. Run `go test ./...`, `go vet ./...` and `go build .` from the module root. Format Go sources with gofmt. The isolated controller exposes equivalent test, vet, build and format checks. Standard library only. Keep the JSON-lines interface stable and emit a complete response per command. Add focused regression tests and update guidance for changed behavior.

## Service network

The following service commands use Op at top level, all arguments under Work (wire type trade.Input). ID references an existing retail order when stated. Key is a business identifier. Ref, From, To, Customer, SKU, Currency, Actor and Role are strings. Amount, Rate, Units, Day, Limit and Version are integers. Active denotes a Boolean. Default to zero values. Identifiers compare by exact bytes. Inputs are well-typed, integer fields bounded to ±1,000,000,000. Unless stated otherwise reject missing identifiers where checked or invalid scalar ranges with invalid. Unknown required keys give missing. Duplicate creation gives duplicate. Wrong state gives conflict. Unauthorized actor or role gives forbidden. Unsatisfied balance, quantity or capacity gives capacity. Apply checks from left to right. Reject atomically. Successful commands return ok. Record the exact wire fields defined in the shared Go data declarations. Omit empty top-level extension maps and slices and zero scalar projections. Record fields are always present. A map entry with value 0 remains unless deletion is explicit. The clock is the existing store Day. Amounts are integer minor units. Use checked business bounds before multiplication. These are simulated trade rules.

## Return authorization

Keep a warranty exchange log for shipped retail orders. It records service replacements outside the ordinary sales and stock ledgers. It never restocks or reverses revenue. All four commands use Work.Key.

- warrant requires a shipped ID (missing if order absent, conflict otherwise), then nonempty Key and Actor (invalid), unused Key, Day strictly after today through 365000, Units positive and at most the order quantity less all its non-void authorizations (capacity). Create Warranties[Key] with Order equal ID, Clerk equal Actor, Units, Until equal Day, Status open.
- validate requires existing warranty, open status and original order still shipped, then today at most Until (expired), then nonempty Actor different from Clerk (forbidden). Record Agent equal Actor and set Status approved.
- replace requires existing approved warranty and original still shipped, then Units exactly authorized (mismatch). Mark replaced. No deadline after approval.
- withdraw requires an existing open or approved warranty. Set void, freeing the allocation, including after expiry or retail return.
