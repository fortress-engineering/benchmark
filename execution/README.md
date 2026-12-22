# Execution boundary

## Turn identity

Visible deltas and completions must name the active thread and turn and
one unambiguous message ID. A partial stream must agree with the completed
text. Usage and turn completion must refer to that same request. Unexpected
or ambiguous activity raises a provider incident. Receipts retain the
validated identifiers, action digest and usage totals. If the client emits
no delta the first-visible time is unknown. This protocol requires offline
qualification and independent continuity review before use with any client.

## Worker and subscription

The [trial session](../trials/README.md) controls a disposable workspace.
Only the snapshot, approved input stream and a fixed native command cross
into a fresh worker. An inactive container holds the anonymous source
volume. The controller streams regular files there, attaches it read-only
to a disposable worker and removes both containers and the volume at the
end. Capture, setup and teardown are part of elapsed command cost. Worker
CPU excludes the operator's volume transfer.
[Sandbox checks](sandbox.py) verify the actual mount and container constraints
before the command runs. Keep the image pinned by digest. An absent image or
insufficient capacity is an infrastructure condition. Never run a submitted
command directly on the operator host or mount private storage in the worker.

[Subscription access](subscription.py) binds a qualified Codex client and
rejects other authentication, supplementary credits, ambiguous billing state
and exhausted reserve. Before opening the subject thread and again before each model request,
require explicit permission for ordinary included usage. Disable reserve
fallback in the capacity query. Check the returned Codex bucket against
the main snapshot. Reject missing permission, conflicting quota data and
unknown or exhausted capacity. Bind each outgoing request to its own
read. Rate notifications may interrupt a session but cannot replace a
direct permission check. Other subscription consumers may be active.
Retain the five percent reserve and stop if any applicable quota window
reaches 95 percent or the provider reports a limit. Exclude separately
billed inference, extra credits, reserve fallback and model substitution.
A quota change does not establish how much a participant consumed.

Preserve earlier frozen controller identities and repeat registration and
independent review after any instrument change. The controller provides the editing actions. Participant access to
outside files, other agents, tools and previous sessions stays disabled.

Separate subject elapsed time, observed provider waits and worker occupancy.
Wait duration includes opaque provider and transport activity. It cannot
measure reasoning effort. Report reasoning token counters only where
available. Input includes cached tokens and output includes reasoning.
Do not add either subset again. Preserve interrupted streams and incomplete
counters with explicit missingness.

Developer tests of the provider protocol are offline. An operator must
independently authenticate dated signoffs, custody, the current subscription
state and the exact authorized subject release before any live call.

## Preparing the toolchain

Use the pinned Go base in [worker.py](worker.py). An optional local image
can supply a freshly unpacked Go standard library cache for every command.
Build without a project context, network access, external packages or private
files. On PowerShell run

```powershell
Get-Content -Raw execution/Dockerfile | docker build --network=none --pull=false --quiet -
```

Check the base layers and unchanged configuration, the added layer containing
only a read-only regular `standard.tar`, and cache provenance. Have the
reviewer record the actual image digest. Set `BENCHMARK_TOOLCHAIN` to that
full immutable image ID before importing the trial modules or preparing
the registration. A tag is refused. A different image or a change between
primed and unprimed commands requires requalification. Do not reuse writable
state or subject-specific compilations across commands. Run the positive
and adverse controls with the actual image and complete exported trees.
Use `TRIALS_DOCKER=1` to include the disposable worker integration test.
