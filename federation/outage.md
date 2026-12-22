# Operational continuity and field restoration

Service outage. Group facilities depend on each other for uninterrupted
operations. Multiple causes may affect a location simultaneously. Clock
in whole hours, now 1. All intervals half open.

## Exposure register

* advance Day — strictly later hour (stale), maximum 1000000. Before
  moving, add elapsed hours once to cumulative downtime of every affected
  facility. The same facility hit twice still loses just one hour per hour.
* commission ID Ref Actor Amount Kind — new facility ID from assets.register
  ID=Ref. Asset unique (duplicate). Amount positive value lost per hour,
  Kind power or data (invalid). Require asset active. Record unit and
  custodian Actor. State operating.
* suspend ID / reopen ID — operating / suspended facility. Require no
  direct open incident (busy), no incoming or outgoing dependency (linked).
  Suspension does not accrue downtime.
* facility ID — row Asset:Unit:Custodian:Rate:Kind:Status:Downtime.
* depend ID Ref — operating consumer ID, operating supplier Ref. No
  duplicate link (duplicate), no cycle including self (cycle). Reject
  if either is currently affected (busy).
* isolate ID Ref — existing consumer and supplier, existing directed
  dependency (missing). Remove even during an outage. No historical rewrite.
* impact — map every affected operating facility to the comma-joined
  sorted distinct IDs of open incidents affecting it. An open incident
  (any status except closed) hits its origin and all transitive consumers.
* critical ID — operating supplier. Map all transitive consumers,
  excluding ID, to minimum number of links from ID.
* ledger — row key loss, Now:ActiveLocations:AffectedLocations:Loss,
  where ActiveLocations counts operating facilities. Loss sums historical
  downtime times hourly rate, including suspended facilities.

## Incident command

* report ID Ref Kind Actor — new incident at operating facility Ref.
  Kind outage or fire (invalid). No open incident directly on it (busy).
  State reported. Record reporter Actor and opening hour.
* triage ID Actor Units — reported. Origin custodian only (denied).
  Response target Units 1..720 hours from opening. Enter assessed.
* dispatch ID Ref Key — assessed. Ref worker ID with certificate Key.
  Read roster.credential ID=Key. Worker match and activity equals origin
  kind (mismatch), current, valid through current calendar day (expired),
  using day 1 for hours 1..24. No other assigned, repairing or checking
  incident with that worker (busy). Set worker. Enter assigned.
* recall ID Actor — assigned or repairing. Custodian only (denied).
  Clear worker and reenter assessed.
* begin ID Ref — assigned. Ref assigned worker (denied). Enter repairing.
* restore ID Ref Amount — repairing. Same worker (denied). Amount
  incremental cost 0..1000000, running total <=1000000. Enter checking.
* verify ID Actor Kind — checking. Actor distinct from reporter and
  custodian (separation). Kind retry or pass (invalid). Retry reenters
  repairing. Pass closes at current hour and releases worker.
* event ID — row Facility:Reporter:Opened:Status:TargetHours:Worker:Cost:Closed.
  TargetHours zero before triage. Closed zero until closed.
* finding ID — closed incident. Row Asset:Unit:Opened:Closed:Excess:Cost:Loss.
  Excess max(0, duration minus target). Loss duration times origin rate
  (gross direct exposure, excludes dependents). Version 1 ends at Cost.
* overdue — open triaged incidents currently exceeding target, map ID to
  positive excess hours.
