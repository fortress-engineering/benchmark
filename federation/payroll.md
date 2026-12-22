# Payroll and remittance

Service payroll. Settle weekly claims from independently approved attendance.
Week numbers 1..5953 from roster. All amounts in group cents. No implied
currency conversion. Model one withholding jurisdiction per payroll run.

## Elections and intake

* enroll ID Ref Tax Amount — new payroll profile ID equal to payroll
  identity. Read roster.worker ID=Ref, identity matches (mismatch).
  Tax 0..10000 withholding basis points, Amount nonnegative weekly allowance
  up to 1000000. Store worker. Initially active.
* change ID Tax Amount — active profile, same ranges. Existing calculated
  slips unchanged.
* block ID / unblock ID — active / blocked profile. Blocks calculation only.
* profile ID — row Worker:Rate:Allowance:Status.
* run ID Ref Day Actor — new payroll run ID for Company Ref and valid week
  Day, Actor preparer. Any other nonvoid run for pair (duplicate).
  State collecting.
* import ID Ref Key — new contribution ID in collecting run Ref. No other
  nonremoved contribution of shift Key to same run (duplicate). Call
  roster.record ID=Key. Matching company (mismatch), at least one hour in
  run week (outside), enrolled identity and same worker (mismatch after
  missing profile). Capture only intersecting hours, preserving wage,
  contracted hours and corresponding holiday flags. State included.
* drop ID — included contribution in collecting run. State removed.
* source ID — row Run:Shift:Identity:Start:End:Wage:Hours:Flags:Status.
* verify ID Ref — collecting run ID, existing profile Ref. Call roster.week
  ID=worker Day=week. Compare per-shift hours and holiday hours against all
  included contributions of identity Ref in this run. Return ID-keyed row
  Match:Absent:Unexpected:Different (counts, not booleans). Roster week
  covers all duty offices. Every worker belongs to one company.

## Weekly calculation and corrections

* calculate ID — collecting run. At least one included contribution
  (empty), every contributing profile active (blocked). Calculate one slip
  per contributing identity. Order hours chronologically. Each worked hour
  earns frozen Wage plus half that wage for overtime plus another full
  wage on holidays. Overtime applies if the ordinal of this hour in the
  worker's run exceeds this hour's frozen contracted Hours. Round up half
  cents per overtime hour. Withhold on positive excess of gross above
  allowance, rounding half up. Freeze totals. Run calculated.
* reopen ID — calculated only. Discard calculations and return to
  collecting. Contributions unchanged.
* void ID — collecting or calculated. Run void. Preserve frozen slips
  when present. No payment on void slips.
* slip ID Ref — existing run ID and its calculated slip for payroll
  identity Ref (missing if absent). Ref-keyed row
  Hours:OvertimeHours:HolidayHours:Gross:Withheld:Net:Paid:Outstanding.
  Version 1 ends at Net.
* submit ID — calculated. Freeze for approval. State submitted.
* authorize ID Site Ref Actor — submitted. Actor distinct from preparer
  (separation). Site is authorizing unit. Call charter.sign ID Ref Site
  Actor Key=payroll Kind=release Amount=slip count. State authorized.
* release ID Ref Key Amount — new remittance ID on authorized run Ref.
  Key identifies slip. Positive Amount within its outstanding excluding
  other pending reservations (balance after range). Reserve amount,
  state pending. Partial remittances allowed.
* cancel ID — pending remittance. Release reservation and enter cancelled.

* confirm ID Ref — pending remittance. Wire Ref not already used by
  any remittance (duplicate). Read treasury.wire ID=Ref. Require final
  (waiting), principal matches amount (mismatch). Enter paid and apply
  reservation. Treasury is a clearing account for distribution, not direct
  evidence of payment to an employee.
* payment ID — row Run:Identity:Amount:Status:Wire.
* close ID — authorized, no unpaid net amounts (balance). State closed.
* summary ID — run row Company:Week:Preparer:Status:Slips:Gross:Withheld:Paid.
  Before calculation totals zero.
* liability ID — company ID. Map authorized and closed run IDs to
  Week:NetOutstanding:Reserved:Withheld, including zero balances.
