# Edition 3 · four scales of order management

This is the offline research apparatus. Begin with the [commercial contract](contract.md), [sources](sources.md), [profile review](fidelity.md) and [study and acceptance inventory](study.md). Earlier series, their raw outcomes and their eligibility rules remain separate. This repository contains no live authorization, assignment key or public results.

## Reproduce the public checks

Use a clean Git export, Python 3.13 with its standard library, 64-bit Go 1.25.0 on Windows, CGO disabled, PowerShell 7, local PostgreSQL test prerequisites from [service verification](../verification/test_service.py), Docker Linux containers and the pinned images from [worker](../execution/worker.py). Preload dependencies before qualification. Do not grant the subject Git, the host, other worktrees or the network.

Stage the two upstream ZIP releases in a private cache. [exports.py](exports.py) is the authority for repository names, commits, SHA-256, selected locales, release counts and checks. For each entry use https://codeload.github.com/commerceguys/REPO/zip/COMMIT with its exact repository and commit. Save as address.zip or intl.zip by key. A repacked archive with the same tree still requires a new provenance check. Preserve included license files and applicable upstream data attribution. Recheck licensing before redistribution. No adapted upstream application logic is used.

Run these commands at the root, using an empty output path outside the checkout. CACHE, OUT and ARCHIVE below stand for independent absolute paths. Use a separate empty Go build cache to test a cold bootstrap. Never give these paths to a subject. Use synthetic, nonproduction input only.

    python -B -m unittest discover -s edition3 -v
    python -B -m edition3.qualification CACHE OUT
    python -B -m edition3.review CACHE OUT
    python -B -m edition3.rehearse OUT ARCHIVE
    python -B -m unittest discover -s edition2 -v
    python -B -m unittest discover -s verification -v

The older restricted regression needs its original private checkout and VERIFY_PRIVATE_EDITION=1. Follow [Edition 2](../edition2/README.md) for its separate custody verification. No remote model is required. For one reference run `python -B -m edition3.exports CACHE enterprise hexagonal NEW_DIRECTORY`. The resulting tree is the treatment. Never score the size or layout of the layer sources in this repository.

## Responsibilities

- The existing independent Go implementations define small. Apply uniquely matched source edits and additional files in tier order. A shared layer defines external value records, lookup data, public contract tests and the same developer guide. Each treatment owns business decisions, state, integration and dispatch. The normalized export contains a single module. The host service remains a common, separately tested dependency outside the editing surface.
- [oracle.py](oracle.py) interprets obligations independently of Go. [population.py](population.py) registers positive paths, old histories, fault-provoking cases, seeded sequences and table probes. [qualification.py](qualification.py) compares every reply and full state, checks pinned native targets and verifies recovery against durable storage. [review.py](review.py) checks responsibility, package direction, actual statement hits, resource origin and obligation traceability. Keep generated evidence outside the checkout.
- [campaign.py](campaign.py) defines subject views, release checks, blocked chains, fork context and post-session judgments. [rehearse.py](rehearse.py) uses a script with no provider. [measure.py](measure.py) binds the existing measurement definitions to offline and prospective evidence. [evidence.py](evidence.py) validates private control replays, seals the registration and reproduces it on a disposable restore.
- Published instruments and private evidence have different access policies. Do not commit generated trees, answers, control patches, reserved scenarios, receipts, logs or scores. A future approved release can use the [Edition 2 reporting contract](../edition2/report.py) only after independent claim review and a new, series-specific release manifest. A website has no scoring or custody authority.
