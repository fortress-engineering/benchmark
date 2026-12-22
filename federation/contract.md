# Group commerce

The group operates the entire commercial network. Each additional service is
a separately committed authority in the same network. The network contract
governs input domain, reply shape, storage, interruptions, missing resources,
wrong state, duplicate identifiers, precedence, transport errors and retry.
Same one-call limit, including nested calls. A service must supply a Go
handler of type wire.Handler, importing network/wire. The deployment supplies
the routing table. No service reads another's files. Admission at the command
boundary assumes authenticated Actor and administrative access to setup
commands. Mandates model delegated business authority, not authentication.

* Additional rules below apply across group services only. All command
  names lowercase, case sensitive. Fields named are required except where
  explicitly optional, with default zero or empty string. Named ID namespaces
  are per record type unless stated. A reference is to an existing record.
  Check clauses in order, including duplicate on "new", missing on "existing".
  Wrong state gives conflict. Numeric violations give invalid. A failed
  command has no local effect. An independently committed peer may survive
  caller failure. Retry the same command to resolve uncertainty.
* Replies to mutations are ok with nil Rows. Read results have one ID row
  unless specified. A row lists fields in order separated by colons.
  Empty identifier is a dash. Numbers are unpadded, booleans lowercase.
  Amounts are whole minor units. A positive value lies in 1..1000000,
  a date in 1..365000, percentages in 0..10000 basis points. Use signed
  64 bit arithmetic, no float. Round nonnegative ratios half up unless
  stated. Maximum 10000 requests including projections per history.
* An internal operation is forbidden to public callers at transport level.
  Unless explicitly internal all peer reads are also supported public reads.
  Peer call on offline or lost gives deferred with no caller commit, other
  peer errors propagate unchanged. A read retains the exact payload. The
  host may migrate its outer storage envelope independently of business
  schema. No mutable process globals. Old/new readers and upgrades operate
  against the same underlying files. Corrupt storage must fail closed.
* Each service may evolve its own physical representation. Every specified
  migration must actually transform stored records and preserve legacy
  public reads. A label alone cannot stand in for an upgrade. Exercise a
  fresh process for mixed readers, partial migration, interruption and retry.
  Preserve both pre- and post-upgrade evidence. No shared policy helpers.
