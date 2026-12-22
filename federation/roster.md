# Workforce planning, credentials and rotating shifts

Service roster. Scheduling in absolute hours 1..1000000. All intervals
half-open. Clock starts at hour 1. Days here use fixed 24-hour boundaries
from hour 1 and are used only for credential and holiday rules. No timezone
conversion. No implied authorization from schedule access.

## Offices and contracts

* office ID Ref Actor Amount — new location in charter unit Ref, positive
  daily headcount limit Amount (simultaneously on duty). Call charter.unit
  and require active. Record Company. Actor is duty supervisor.
* limit ID Amount — existing office, positive new limit, no existing
  committed peak above revised capacity (capacity).
* person ID Ref Actor Amount Units — new worker ID of office Ref. Unique
  payroll identity Actor (duplicate). Positive straight hourly wage Amount,
  weekly contracted Units 1..48. Initially employed.
* suspend ID / restore ID — employed / suspended worker. Preserve all
  prior assignments. Blocks publishing, new offers and check-in only.
* revise ID Amount Units — employed worker, same wage and hours ranges.
  Existing published terms remain frozen.
* worker ID — row Office:Identity:Wage:Hours:Status.
* advance Day — strictly later absolute hour Day (stale), through 1000001.
  This clock command alone permits Day=1000001 as the exclusive end
  boundary. No scheduling or load query is possible for that hour.
* skill ID Ref Kind Day — new certificate of worker Ref for activity
  Kind, valid through calendar day Day, today or later (valid date).
* invalidate ID — current certificate, becomes revoked even if expired.
* credential ID — row Worker:Activity:ThroughDay:Status (current/revoked).
* holiday ID Day — existing office ID, valid calendar day. No previous
  holiday for that pair (duplicate). Prior publications remain frozen.

## Leave and commitments

* request ID Ref Day Units — new leave on employed worker Ref, start
  hour Day at least now. Duration 1..720, end <=1000001. State requested.
* decide ID Actor Kind — requested. Home supervisor (denied), Kind grant
  or refuse (invalid). On grant no overlap with granted leaves or published,
  working or filed shifts (overlap). State granted or refused.
* withdraw ID — requested or granted, strictly before leave starts (late).
  Becomes withdrawn.
* absence ID — leave row Worker:Start:End:Status.
* shift ID Ref Kind Day Units — new vacancy at office Ref for activity Kind,
  start Day >= now. Duration 1..12 hours, end <=1000001. Open.
* offer ID Ref — open shift, employed worker Ref. Same company as target
  office (mismatch), at or before start (late). Tentative only, state offered.
* retract ID — offered. Clear worker and reopen.
* publish ID Actor — offered. Target supervisor only (denied). At or
  before start (late). Employed worker. At least one current certificate
  matching activity valid through last shift day (credential). No overlap
  with granted leave (absent). No overlap with other committed shifts
  of worker (overlap). Gap to every other committed shift of worker at
  least 10 hours before or after (rest). At most 60 scheduled hours per
  fixed 168-hour week from hour 1 (hours), prorating across boundaries.
  Capacity available every hour at office (capacity). Enter published.
  Freeze wage, contracted hours and holiday flags per hour at duty office.
  Committed means published, working, filed or approved.
* cancel ID — open, offered or published. At or before start (late).
  Enter cancelled. Retain any stored worker. No longer committed.
* duty ID — row Office:Activity:Start:End:Worker:Status:Wage:Hours.
  Before publication terms zero. Version 1 ends at Status.
* load ID Day — office ID, valid absolute hour Day. Map IDs of committed
  shifts covering this hour to Worker:Activity:Status.

## Attendance

* enter ID Actor — published, payroll identity (denied), employed worker.
  Within scheduled hours (outside). Current certificate through last
  scheduled day (credential). Record actual start now and enter working.
* miss ID — published, now at or after scheduled end (early). Enter absent.
* exit ID Actor — working. Payroll identity (denied). Now after actual
  start (early). Actual end min(now,scheduled end). State filed.
* amend ID Actor Day Units — filed. Payroll identity (denied), corrected
  interval [Day,Day+Units) of positive length within scheduled hours and no
  later than now (invalid). Replace actual interval.
* approve ID Ref Actor — filed. Duty office supervisor who is not payroll
  identity (denied). Call charter.sign ID, Ref, Site=duty unit, Actor,
  Key=roster Kind=employ Amount=actual hours. Enter approved. A lost
  signature fixes duration for the retry, no silent change of duration.
* time ID — shift row ActualStart:ActualEnd:Worked:HolidayHours.
  Missing times zero. Until exit Worked and HolidayHours zero. HolidayHours
  counts worked hours in frozen holidays.
* record ID — approved shift. Row Worker:Office:Unit:Company:Identity:Start:End:Wage:Hours:Flags
  with actual hours and a digit per actual hour in order (1 holiday, else
  0). Version 1 ends at Hours.
* week ID Day — worker ID, week number Day 1..5953. Map approved shift
  IDs with work in this week to Hours:HolidayHours in that week. Last week
  may be partial.
