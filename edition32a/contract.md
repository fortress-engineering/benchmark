# Settlement pilot 3.2A · contract 1

This offline, single merchant pilot begins at the shipped-order export of the
matching 3.1 profile. Treat this as an immutable source cut with exclusive
rights to settle returns from that cut. No concurrent legacy returns or stock
changes. A credit creates quarantined units, never saleable inventory.
The external bank commits independently. All records use integers, positive
money in cents and case-sensitive ASCII identifiers. Logical time is the
posting period, initially 1. No machine clock or network.

## Boundary

Use an independent Go 1.22 module named pilot per arm, main in module root.
A neutral wire package (pilot/wire) is supplied at export. Provide main
calling wire.Run(handler) with handler of type
func(previous []byte, c wire.Command, bank wire.Bank) ([]byte, wire.View).
Previous nil means empty. Return your opaque complete durable state bytes
and public view. Host replaces state atomically on return and restores bytes
on process restart. Rejected requests may not change logical state.
Do not persist bank truth in place of querying the bank. Internal representation
and decomposition are free. Standard library only. Shared package declarations

    type Command struct { Op, ID, Key string; Units, Total, Version int }
    type Bank func(verb, key string, amount int) string
    type View struct {
        Code string
        Period, Net int
        Remaining map[string]int
        Closed map[int]int
        Credits map[string]Credit
    }
    type Credit struct { ID, Status string; Units, Amount, Posted, Reversed int }

Host handles JSON lines, file storage, serialization, failpoints and concurrency
before calling the handler. Always return complete maps including empty.
Host sends only one command at a time, up to 1000 per history. Use an
external adapter at your own boundary for the supplied bank callback.
All Version values except 1 give full view. Version 1 projects only Code,
Period, Net, Remaining (nil Closed and Credits), same decisions and effects.
A history of Version 1 commands can continue in version 2 and vice versa.

## Ordered checks and effects

Always return current state with Code ok unless otherwise specified. Reject
unknown Op with unknown. Empty initial Net is zero. Net is cumulative settled
amount less reversals. Closed maps completed periods to cumulative Net then.
Remaining is quantity per imported order less all granted credits including
pending and reversed ones. A reversal corrects money only.

* import — ID from a shipped order, Units 1..10000, Total 1..10000000000.
  Empty ID or out of range gives invalid. Existing ID gives duplicate.
  Register original quantity and frozen total.
* grant — nonempty Key and ID and Units 1..10000 or invalid. Existing credit
  with same Key, ID and Units returns ok without effect even after reversal.
  Other Key reuse gives conflict. Absent order gives missing, excess Units
  gives shortage. Amount equals floor(Total * new cumulative granted units /
  original units) minus the corresponding previous floor. Zero gives dust
  and consumes nothing. Store pending credit with ID, Units, Amount, Posted
  and Reversed initially 0. No bank call. No deletion.
* send, reconcile, reverse — absent credit Key gives missing. Ignore ID,
  Units and Total. For send and reconcile only pending credits contact bank,
  others return ok unchanged. Call exactly once with verb equal to Op, Key
  and Amount. Bank replies confirmed (set Status settled, Posted to current
  period, add Amount to Net), absent (return unmatched), offline or lost
  (return deferred for either), mismatch (return disputed). Only confirmed
  changes merchant state. Bank send commits once per key and amount even
  on lost reply. Reconcile is read-only. No retry within a command.
  Reverse requires settled or conflict. Set Status reversed, Reversed to
  current period and deduct Amount from Net. Preserve original posting.
* close — record cumulative Net at current period, advance by one. Pending
  items carry over. No modification of earlier records.
* report — no effect.

Unspecified command fields are ignored. Each process is 64-bit. Commands
are well typed. A bank commit may be followed by process death before local
commit. Durable pending credit must allow safe reconciliation or retry.
Two competing grants against one order may serialize in either order.
No prescribed storage, path, decomposition, error types or helper algorithms.

## Qualification freeze

Require the two independent expected histories, matched historical order,
integrity of complete and legacy projections, retry, sequential commit cuts,
lost reply, competing requests, late adjustments, alternate bank and fresh
rebuild checks to agree. Include partial, zero, maximum, rejected and reordered
cases. Kill every critical semantic fault. Require >=90% of at least ten
noncritical faults per family per arm and no valid control rejected. Two
reviewers per production file. Keep reviewer findings, changes and unresolved
risks. No performance winner required.

Sensitivity must recover known contrasts in necessary policy discovery,
direct vs transitive dependency traversal, coordination participants, causal
downstream effects and maintenance work including a delayed successor. Pair
each with equivalent behavior or a no-effect control. Use actual source
locations, counterfactual runs and tested edits. Path counts alone and
invented time estimates are insufficient. If a contrast cannot be observed,
withhold the relevant claim. Stop before full Large or live runs.

Use separate fresh authors for each profile, keep oracle and challenge
material away from them, no donor reuse. Log elapsed and build expenditure,
tool/version identifiers, corrections and unavailable accounting separately.
Allocation is one implementation window per arm and equal correction access.
No test case is a scored assignment.
