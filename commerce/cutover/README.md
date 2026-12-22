# Frozen retail shipment handoff

Run `python -B -m commerce.bridge BUILDROOT NEW_OUT [arms...]` from benchmark
on Windows with an offline Go 1.25.0 SDK. Each arm needs its complete
`commerce.build` output including build.json, orders.exe and network.exe.
The shared command is an offline export adapter and qualification instrument.
Exclude it from the treatments and their production measurements.

## Additional contract for the composition probe

Use one private directory per retired store, one selected sale, one destination
merchant, and a trusted offline exporter. Stop the legacy writer permanently
before certification. The exporter issues one certificate and pins its SHA-256
outside that directory. It attests that the journal is complete, the build
receipt is genuine, and Tax is the included amount in cents. The retailer has no retail
sales tax field. Neither catalog price nor service invoice tax supplies this
value. The adapter verifies the bound and seal. It cannot audit the upstream
tax determination.

In that directory run `cutover.exe BUILDROOT/ARM CERTIFICATE SHA256 CUT` with
an empty last argument for normal operation. The qualification script writes
example certificates and drives the fault cuts before, prepared and after.
The JSON certificate binds the absolute Home, Arm, Build (SHA-256 of build.json),
ID, Customer, SKU, Units, Total, Tax and Journal (1–10000 successful legacy
JSON commands, at most 4096 bytes each when compacted). Inputs are well typed.
The exact executable pair is verified against the receipt before replay.
The fresh memory-only legacy process exits before any merchant contact.
The selected final order must be shipped, match the certificate and have
no warranty except void records. No legacy inventory is imported.

A synced, create-once custody.json claims that directory for the certificate,
recording the replay digest and actual order command. Only this adapter may
write until applied.sha256 is published. On interruption rerun the same cut.
An uncertain merchant commit is resolved through its own duplicate response
and the full original entitlement projection. A later retry verifies original
terms without replenishing spent units. Aftercare starts only after completion
and uses the profile's own merchant, warehouse and bank protocols.

The boundary assumes trusted local files, a stable build and one authorized
cut. It covers process termination and competing adapter attempts in one
directory. There is no distributed revocation, protection against a malicious
issuer or filesystem administrator, rollback detection across restored
directories, online legacy journal migration or power-loss guarantee.
