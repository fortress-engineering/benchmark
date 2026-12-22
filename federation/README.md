# Group operations

Enterprise includes the complete [commercial network](../commerce/README.md)
and its retail dependency. A group of related businesses now shares
manufacturing, purchasing and financial services. Each subsidiary can
commit work while reports, payments or shipments are still in flight.
The [group contract](contract.md) extends the network protocol. Each row
below adds two separately committed authorities. Their contracts govern
behavior, independently of the arrangement of Go packages.

| Area | First authority | Second authority | Example interaction |
|---|---|---|---|
| Finance | [Mandates](charter.md) | [Treasury](treasury.md) | Reconcile an uncertain external transfer without repeating an approval |
| Reporting | [Revenue](recognition.md) | [Consolidation](consolidation.md) | Eliminate internal sales across books with different currencies |
| Border | [Customs](customs.md) | [Transit](transit.md) | Release goods against security, then track loss during transport |
| Workforce | [Roster](roster.md) | [Payroll](payroll.md) | Freeze contracts at publication and reconcile work across pay periods |
| Capital | [Financing](factor.md) | [Control](control.md) | Investigate competing claims on a single cash receipt |
| Records | [Filing](filing.md) | [Disclosure](disclosure.md) | Amend a return without rewriting the copy under a retention hold |
| Investment | [Projects](project.md) | [Fixed assets](assets.md) | Turn certified actual costs into depreciating components |
| Continuity | [Incidents](outage.md) | [Coverage](cover.md) | Account for overlapping outages, then arbitrate claims against a shared limit |
| Energy | [Metering](metering.md) | [Electricity](grid.md) | Preserve legacy readings while moving to bidirectional settlement |

## Boundaries and recovery

Each export contains one profile. Its handlers own group policy and the
contents of business snapshots. The [host](host) extends the shared wire
router with caller restrictions, a clearing switch and a filing bureau.
Use GROUP_CLEARING=journal in a fresh store for the alternate switch.
A crash after an external commitment can leave its receipt intact while
the caller remains unchanged. Retain the original identity for recovery.

Mandates, recognition and meters have distinct business schema upgrades.
Test old and new clients against a single profile during migration. Do
not copy opaque payloads between profiles. The failure model covers local
process termination. Power loss, compromised writers, distributed consensus
and real supplier availability are outside its scope.

## Offline verification

Use fresh private paths. CACHE holds the retail reference archives.

```powershell
python -B -m federation.build "$B/build" $CACHE
python -B -m federation.qualification "$B/build" "$B/equivalence"
python -B -m federation.qualification "$B/build" "$B/equivalence" linux
python -B -m federation.qualification "$B/build" "$B/equivalence" replay
python -B -m federation.recovery "$B/build" "$B/recovery"
python -B -m federation.mutations "$B/build" "$B/mutations"
python -B -m federation.study "$B/build" "$B/traces"
python -B -m campaigns.capacity enterprise "$B/build" "$B/controller"
```

For each service maintain its contract, independent implementations, two
separate Python models, [operation register](responsibilities.txt), state
views, successful histories and adverse inputs. The models derive results
without consulting Go code. The [scope checks](scale.py) add before and
after projections and rerun scenarios after removing one producer. Keep
the first affected consumer separate from subsequent effects. Report
premature requests and correlated mandate shocks separately.

## Replaying retained evidence

Run `python -B -m federation.evidence "$B"` to check a complete bundle
without launching any retained executable. For this layout use `final`
for the build, `accepted` for qualification including `accepted/linux`,
`restart-serialized` for recovery, `controls` for mutations and `tracking`
for the study. Only log appends are serialized during writer races.

Replay compares commands, responses, interruption points, overlapping
writers and fresh reader calls with the models. It checks final migration
envelopes, mutation decisions, Linux histories and instrumented visits.
Only the final mutant executable survives each series. Earlier binary
identities and pre-upgrade payload hashes are recorded claims. Preserve
the replay summary separately to detect later changes.
