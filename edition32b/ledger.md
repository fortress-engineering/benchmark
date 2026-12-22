# Corporate accounting · version 1

Accounting is an authority registered as ledger, governed by contract.md.
One peer call at most. No direct edits to source systems. Calendar is
a sequence of periods beginning at 1. All amounts are integer base cents.
All signed amounts use debit positive. Unless noted, values called
positive are 1..10^12, signed line amounts are nonzero, absolute value
at most 10^12. No floating point. All replies use exact case and unpadded
numbers. Dash for missing references, zero for missing dates. Unspecified
classes give invalid. Read records have ID key unless otherwise stated.
Every check is ordered as written, including root errors.

## Chart, dimensions and control

* group ID Kind [Ref] — new rollup account. Kind asset, expense, equity,
  debt or income. Optional existing parent group Ref with same Kind
  (mismatch). Root level 1. At most 6 levels of groups (limit).
* account ID Ref — new active posting account in existing group Ref.
  Group and posting IDs share a namespace. Groups cannot take entries.
  A group in place of posting account or vice versa gives mismatch.
* freeze ID / restore ID — active / frozen posting account only. Freezing
  blocks new posting including reversal, preserves draft and reports.
* center ID Actor — new business unit with responsible manager Actor.
* grant ID Ref Kind Day — new mandate for Actor designated in Ref.
  Kind prepare, approve or audit. Valid through period Day inclusive,
  Day >= current else invalid. Multiple mandates allowed.
* revoke ID — active mandate, end immediately. Previously recorded work
  stands. Repeated revocation conflict. Expired mandates can be revoked.
* budget ID Day Amount Actor — existing center, current period (stale),
  manager (forbidden), positive expense limit, must cover current booked
  net expense (exposure). Replace previous limit. No carry forward.
  Default zero even after period close.
* allowance ID — existing center row Period:Manager:Limit:Spent:Available.
  Available = limit minus current net expense. Negative spend increases
  availability. No commitment at draft stage.

## Entry and allocation

* journal ID Ref Actor Day — new draft in existing center Ref.
  Current period Day (stale), valid prepare mandate (forbidden).
  Store preparer and period. All lines in same center.
* line ID Ref Key Amount — new line ID on draft journal Ref. Posting
  account Key (frozen allowed in drafts), valid signed Amount. At most
  32 lines (limit). A draft may have multiple lines on one account.
* redact ID — existing line, owning draft, still active. Mark removed.
  Keep identifier reserved and count towards line limit.
* weights ID Ref Key Units — new cost distribution weight for template
  Ref (created implicitly), posting account Key, no prior weight there
  for template (duplicate), Units 1..10000. Maximum 16 accounts per
  template (limit). Existing distributions unchanged.
* distribute ID Ref Key Amount — new distribution ID, draft journal Ref,
  existing template Key with at least two accounts (invalid), signed
  Amount. Divide absolute amount by relative weights, floor, then award
  stray pennies by descending fractional remainder, ties by ascending
  account ID. Reapply sign. Any zero share gives dust. Add all shares as
  active lines (same 32 limit, atomic). IDs D~distributionID~accountID,
  readable and redactable by that ID. Retain original distribution map.
  Line ID field in redact and detail can include those delimiters.
* split ID — distribution map of account ID to signed share string.
* detail ID — line row Journal:Account:Amount:Status (active, removed).
* preview ID — existing journal. Map account ID to signed total string
  for all active lines, including net zero when account is represented.
* void ID Actor — draft or submitted journal, by preparer (forbidden).
  Mark void, unlock close. No source binding remains.
* submit ID Actor — draft, preparer with current prepare grant
  (forbidden). Active lines must sum to zero (unbalanced), at least
  two nonzero account totals (empty). Mark submitted, seal lines.

## Independent recognition

An optional source binds a submitted entry to one external fact.
This is a control over value. The reviewer still owns account
classification. Reuse forbidden after posting even after a correction.
A void journal frees its binding.

* attach ID Ref Kind — submitted ordinary journal ID without prior source.
  Kind build, sale, service, payout or refund (invalid). Original
  Kind and peer fact Ref must not be bound to another nonvoid entry
  (duplicate). Payout and refund share a source namespace. A payout
  Ref may be P: followed by a supply bill ID. Read full current peer
  projection by Ref. Pass through all peer errors except lost or
  offline always deferred. Required projection as follows.
  - build reads plant entry. Sum Materials and Labor.
  - sale reads sales receivable. Take Base at issuance.
  - service reads service invoice. Take Total at consent.
  - payout or refund reads merchant payment. Require matching Kind
    (mismatch), Status settled or reversed (waiting), take Amount.
    Book original recognition. Reversal remains a separate obligation.
  Total positive account balances in preview must equal this amount
  (mismatch). Store source kind, reference and recognized value.
* source ID — journal row Kind:Reference:Value, -:-:0 if absent.
* approve ID Actor — submitted journal. Current approve mandate,
  approver different from preparer and center manager (forbidden).
  Every account on an active line must be active (frozen). Projected
  center expense within budget (budget). Book all lines once, status
  posted. Record approver. Independent of later grant changes.
* status ID — journal row Center:Period:Preparer:Status:Approver:Reason:Original.
  Reason ordinary, correction or reversal. Original referenced journal
  only for latter two. Version 1 ends at Approver.

## Trial, closing and amendments

* trial ID — existing posting or group account. Row
  Kind:Opening:Debit:Credit:Closing. Signed net before current,
  gross active line debits and absolute credits posted in period,
  then cumulative signed closing. Include all descendants.
* close Day Actor — current (stale), valid audit grant (forbidden),
  no draft or submitted journals (pending), Actor neither preparer
  nor approver for any current posted journal (forbidden). Close
  irreversibly. Snapshot trial for all accounts and groups then
  existing. Historical centers, postings and account balances
  never change. Advance period. No income sweep.
* historical ID Day — existing closed period then existing account
  or group in that snapshot. Same as trial. Version 1 ends at Credit.
* income Day — existing closed period row keyed by decimal period,
  Revenue:Expenses:Profit:ClosingActor:JournalCount. Net income class
  credits less debits, net expense class debits less credits, difference,
  closing actor and posted journal count for that period only.
* correction ID Ref Actor — new journal against posted ordinary
  journal Ref in closed period (open if current). Require prepare
  mandate, Actor different from original approver (forbidden).
  Start a new draft in same center, current period. Independent
  adjustment, no inherited lines. No limit on subsequent corrections.
* reverse ID Ref Actor — as correction, but original must not yet have
  any nonvoid reversal (duplicate before checking Actor). Automatically
  create submitted journal in current period, exact negation of each
  active line of original, in lexicographic order by original line ID.
  New lines named V~reversalID~index starting at 1, readable by detail.
  Require normal review before posting. Does not void corrections.
* chain ID — ordinary journal. Map all its posted corrections and
  reversals by journal ID to Reason:Period:Approver, empty if none.

Where a P: reference appears in source, represent its prefix as P~.
No additional source entry needed on adjustments. Inactive mandates
never alter earlier grants of approval. All quantities stay within
signed 64-bit range for permitted histories.
