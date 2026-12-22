# Corporate directory and mandate exchange

Service charter. Acts as group-wide provider of delegated signature rights.
The registry starts at day 1 in generation 1. Amounts in group cents.
No role bypass. Frozen corporate units cannot issue or exercise authority.
Previously recorded signatures stand. Each successful internal signature
is an irreversible audit entry even if the requesting process dies.
An internal signature documents authorization at signature time.

## Organization

* company ID Actor Kind — new legal entity with unique local ID, owner
  Actor and reporting currency Kind. Initially active.
* branch ID Ref Actor Amount — new unit ID of active company Ref.
  Supervisor Actor distinct from owner (separation), positive per-signature
  ceiling Amount. Active.
* freeze ID / thaw ID — active / frozen company respectively.
* halt ID / resume ID — active / halted unit respectively.
* appoint ID Actor — active unit, active parent, replacement supervisor
  distinct from owner and incumbent (separation). Prior mandates remain.
* cap ID Amount — active unit, positive new ceiling. May fall below grants.
* firm ID — company row Owner:Currency:Status.
* unit ID — unit row Company:Supervisor:Ceiling:Status.
* advance Day — new date strictly later than current else stale, within range
  else invalid. Date changes apply to all operations immediately.

## Term-bound rights

* grant ID Ref Actor Key Kind Amount Day — new mandate under active unit
  Ref and active parent. Key must be current supervisor (denied). Actor
  distinct from Key and owner (separation). Kind one of release, receive,
  inspect, procure, report, employ, ship, refund, audit (invalid).
  Positive lifetime budget Amount, expiry Day a date on or after today.
  Multiple mandates allowed. Active, unlimited signature count, spent zero.
* sponsor ID Ref Actor Key Amount Day Units — generation 2 only (upgrade
  before any other check). New submandate (same namespace) on active root
  mandate Ref (nested gives conflict), not expired (expired), active unit
  and company. Key must be root holder (denied). Actor distinct from Key,
  owner and current supervisor (separation). Amount positive, expiry Day
  today through parent expiry, Units 1..1000 permitted signatures. Inherits
  unit and role. No reservation. Child spending consumes both budgets.
* revoke ID Actor — active mandate (expiration immaterial), current unit
  supervisor or owner only (denied). Becomes revoked. Revoking parent
  disables descendants without changing their recorded status.
* permit ID — mandate row Unit:Holder:Role:Budget:Expiry:Status:Spent.
* terms ID — generation 2 only (upgrade), mandate row
  Parent:MaxCount:Count:Remaining. Unlimited MaxCount 0. Remaining is
  local budget less spent, regardless of ancestor or status.
* upgrade — generation 1 only. Persistently migrate to generation 2,
  adding parent, count limit and used count to every mandate. Reconstruct
  count from historical receipts. Legacy grants written after migration
  use the new representation. Legacy reads remain stable.
* generation — row key schema, value Generation:Today.

## Signatures

* sign ID Ref Site Actor Key Kind Amount — internal only. Key names the
  consuming service. ID is its local unique signing request. Signature
  identity is (Key, ID). If already signed return ok on exact same six
  fields even when access has since changed, otherwise disputed. Existing
  mandate Ref, unit equals Site, holder Actor and role Kind (any mismatch
  denied). Check active mandate then active parent mandate if present,
  then not expired (expired), active unit, active company. Current owner
  or supervisor cannot sign (separation). Positive Amount. Within unit
  ceiling (ceiling), within remaining count if limited (quota), within
  remaining own and parent budgets (budget). Spend and count against
  both, record once.
* receipt ID Key — signature row keyed ID for consuming service Key,
  Mandate:Unit:Holder:Role:Amount:SignedDay. No receipt gives missing.
* audit ID — all signatures charged to mandate ID including descendants.
  Map keyed Consumer/Request, value DirectMandate:Amount:SignedDay.
* usage ID — unit row number of distinct direct signing actors, total
  amount signed, count of signatures, separated by colons. No double
  counting child signatures.
