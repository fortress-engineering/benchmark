# benchmark
Reproducible benchmarks, comparative research, and historical performance evaluations of Fortress and alternative software engineering methodologies.

## Preparation status

Development began at a952793. No scored campaigns are authorized. Only synthetic verification is permitted during preparation. Keep concealed assignments, keys, transcripts and patches outside this public Git history.

Run `python -m unittest discover -v -s verification` from the root with Python 3.13, Go 1.25.0 and Linux Docker. Preload the pinned Go and PostgreSQL images identified in execution/worker.py and verification/test_service.py. These checks exercise a serial JSON-lines order workflow and a synthetic mutation, plus a disposable worker with a read-only source mount. See [the service guide](application/service/README.md) for the PostgreSQL integration test. The qualification worker is limited to trusted synthetic inputs.

## Readiness checkpoint

All four Go profiles pass 289 synthetic sessions (3,436 commands each) against the independent ledger, including a trading day with scheduled expiry, order amendments, shipping holds and notification retries. Matched native tests and dependency checks live in the profiles and verification/test_profiles.py. See research/profiles.md for scope. The missing-refund control and Linux isolation smoke passed. All four profiles pass shared HTTP/PostgreSQL restart, migration, simultaneous reservation, write rollback and replay divergence controls. Next prepare representative datasets, strengthen application complexity and native tests, and verify fidelity of each profile before freezing inputs.

The [versioned measurement protocol](evaluation/README.md) covers source inventory, architecture, outcomes, accounting and statistics. The [archive and reporting procedure](campaigns/README.md) covers freezing, receipt validation, corrections, selective requalification and offline website exports. Twenty synthetic checks cover these two areas. The [isolated controller](execution/README.md) passed a scripted edit, build, first failure, correction, independent evaluation and evidence rehearsal. Next finalize private task packs and ground truth, review profile fidelity, integrate task-specific evaluators with plan construction and scheduling, and complete the operator procedure and independent readiness audit. Keep model calibration deferred. Fortress remains excluded until engineering-ready 1.0 RC.
