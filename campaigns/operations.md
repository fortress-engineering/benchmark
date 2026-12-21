# Operator procedure · edition 1

**Authorization boundary.** This series authorizes only included ChatGPT subscription capacity. No API keys, overage credits, purchases, model substitution, Fortress treatment or public release. The existing API tariff serves only as a counterfactual estimate. See the [isolation protocol](../execution/README.md).

## Research contract

The primary endpoint for every profile × assignment is the probability of satisfying all independent requirements within the fixed budget. The second endpoint is total valid development spending divided by accepted objectives. Report both together for each pair of profiles on the same task. Estimate signed differences, including outcomes contrary to expectations. The secondary questions concern onboarding accuracy per fixed question set, effort to preserve behavior through change, joint diagnosis and repair, and whether correct solutions converge before correction. Publish every prespecified cell. No composite winner, post-hoc task selection, significance claims or human productivity multiplier.

The [SWE-bench evaluation harness](https://www.swebench.com/SWE-bench/guides/evaluation/) motivates independent execution against frozen source. [Contamination and grading concerns](https://openai.com/index/why-we-no-longer-evaluate-swe-bench-verified/) motivate concealed assignments, controlled mutations, alternate implementations and disclosure of exposure risk. The profiles and general grading methods are public. Memorization, shared model training, non-independent provider sessions and a single authoring lineage may affect findings. Observations are conditional on this finite implementation and task population.

Use a custodian for access and registration, a run operator, and reviewers independent of the implementation under review. Disclose affiliations, conflicts, exposure and deviations. Blind reviewers to costs, run order and competing results during source review. Mask treatment where possible and record recognizable conventions. Resolve disagreements by retaining both records and an evidence-based adjudication. Ambiguous requirements or oracle errors trigger incident review across all affected arms. Preserve the original record and preregister any replacement population. Keep exploratory work separate.

## Before any run

1. Check the approved Git revision and a clean working tree, package locks, provider policy for confidential prompts and source, licensing, quotas, service tier, effective model identity, tariff, billing controls and absence of other consumers. Use Python 3.13, PowerShell 7, Go 1.25.0 and a dedicated Docker Linux engine with cgroup v2. Preload the digest-pinned images in execution/worker.py and verification/test_service.py. Never mount operator storage into a worker. See [execution](../execution/README.md) for residual risks.
2. Restore the [concealed edition](../suite/README.md) to a restricted .private directory. Use an operator-only NTFS archive outside the checkout for campaigns and a separate retention-locked backup. Verify ACLs, restore access and pin the research commit, private commitments, definition, registration, seed, plan, receipts, seal and subsequent notices in an independent register. Save environment manifests and dependency images. The default .private/store is for local staging. Always pass the same explicit archive path throughout a study.
3. Run the following offline in a trusted checkout with the signed-off controls. Stop on any failure. Replace the example archive location with the provisioned directory. Preview materializes inputs and reports counts without scheduling actual calls.

        $env:GOTOOLCHAIN='go1.25.0'
        $env:VERIFY_PRIVATE_EDITION='1'
        python -m unittest discover -v -s verification
        python .private/controls.py development modification diagnostics
        $db='D:\ResearchVault\orders-1'
        $mirror='C:\ResearchVault\orders-1'
        python -m campaigns.operator --archive $db preview calibration
        python -m campaigns.operator --archive $db preview competitor

4. Retain task and code exposure declarations, counterexamples and a dated protocol review. Freeze the six neutral slots and later the 16 competitor cells × five repetitions in randomized complete blocks. An independent reviewer checks the protected manifest against the public commitment and verifies the selected preview and registration definition match. The operator must never redraw a seed to favor an ordering. The series edition and dataset layout are common. Scenario bytes belong to their task, keys and injected source to their profile-task intersection. The full pack commitment lives in registration and is rechecked before dispatch. A pack change requires new registration even for a selectively reused population.

## Authorized operation only

Use the supported Codex login for the registered ChatGPT plan. Verify the two local destinations are physically separate, operator-restricted and excluded from public version control. Keep stdout private. Assign PLAN and SEAL below to the actual returned identifiers. Review exit status and JSON after every command. Use one controller per archive.

    python -m campaigns.operator --archive $db --mirror $mirror register calibration
    python -m campaigns.operator --archive $db status PLAN
    python -m campaigns.operator --archive $db --mirror $mirror dispatch PLAN --authorize PLAN --max-runs 1
    python -m campaigns.operator --archive $db --mirror $mirror dispatch PLAN --authorize PLAN --max-runs 5
    python -m publication.research $db SEAL --verify

Inspect first-call identity, complete cache and output accounting, limits and usable action format before continuing. Check Low on two neutral projects with comprehension, development and diagnostics. Require six valid executions, at least five complete successes, at least one success per category and a review of instructions, convention adherence and failures. Record the review as a UTF-8 JSON file under restricted custody.

    {"seal":"SEAL","reviewer":"reviewer identifier","decision":"qualified","reason":"document the evidence and limitations"}

If Low fails for systematic reasoning limitations, document that finding with decision systematic_limitation and the failed Low seal. On a documented systematic limitation register calibration --effort medium --review LOW.json and run the fresh neutral variants. Apply the same pass rule. Stop if Medium fails. Resolve infrastructure errors separately. Never adjust effort in response to competitor scores. Use the successful effort and review for the entire series.

    python -m campaigns.operator --archive $db --mirror $mirror register competitor --effort low --review REVIEW.json
    python -m publication.analysis $db PLAN --baseline
    python -m campaigns.operator --archive $db status PLAN
    python -m campaigns.operator --archive $db --mirror $mirror dispatch PLAN --authorize PLAN --max-runs 5

Use the new competitor plan in all three follow-up commands. The baseline command inventories the clean sources once before agent work. Record the evidence digest. Repeat bounded dispatches until sealed under the approved cumulative ledger. The maximum slot count resets per invocation. Stop on review, budget pressure, credential failures, leakage, drift, missing evidence or an unexpected measurement. A valid failed solution consumes its slot. After documented review of a recoverable invalid attempt, supply --replace RECEIPT with exactly one additional run under the same included capacity. One replacement maximum. An exhausted invalid slot leaves the population incomplete. Isolation and task incidents stop the series. A start without a receipt blocks resumption. Preserve partial data, provider charges and incident evidence, retire that interrupted plan and obtain review of a new plan before proceeding. Never delete a pin, silently rerun a slot or infer zero spending from missing telemetry.

## Review and preservation

    python -m publication.research $db SEAL --verify
    python -m publication.analysis $db SEAL > .private/analysis.json
    python -m publication.analysis $db SEAL --review CODING.json
    python -m publication.research $db SEAL --export PRIVATE_OUT

Use UTF-8 redirection. Copy only the template object from analysis.json into CODING.json. Follow the [coding procedure](../evaluation/README.md). The analysis command stores the full private product by digest. Retrieve using Archive.read(digest) and check the original seal independently. Missing inventories indicate unsupported or unparsable sources. Retain the source and report the exclusion. Never distribute raw analysis, keys or transcripts through the website. Verify a restored archive, perform independent checks of at least one success and one failure when available per task, and check all exclusions and corrections before any external claim. Record negative outcomes and qualified limitations with the same visibility as favorable ones. See [custody and reuse](README.md) for the website schema, withdrawals and comparisons.

For future releases check every cell against a fully specified target first. Keep continuity evidence current through the last comparison. Register only expired intersections via --profiles and --tasks (Cartesian product, separate registrations for irregular sets). Withhold comparative claims across incompatible series. Prefer deterministic structural checks before funding agent work. When a permitted future Fortress treatment diverges despite certification, link each variant and cost to the corresponding rule, classify the cause, and state the predicted benefit, tradeoffs and disconfirming result before amending. Retain the old treatment. Re-evaluate the original case and separately unseal an unseen reserve under a new registration, with identical controls for both versions. Report adverse effects and retire used holdouts. If uncertainty matters, preregister another balanced block with a fixed maximum and report both waves separately.

## Subscription resources and timing

Use 900, 1800, 3600 and 1800 seconds respectively for comprehension, development, modification and diagnostics. These maxima apply equally to future comparable treatments. No agent sees an earlier response from a different session. A deadline without a submission is a valid timeout. A timely complete submission stands when further work hits the deadline. Record worker cleanup and deadline overruns explicitly. Judge only after closing the model session. The total initial ceilings are 2.5 hours for six neutral slots and 45 hours across 80 competitor slots. Medium, if qualified for reconsideration, adds 2.5 hours.

Use at most four concurrent sessions per randomized batch on the qualified 24-core host with 32 logical CPUs and 31 GiB Docker memory. Each session can have at most one 2-CPU, 2 GiB worker. Finish in-flight slots before pausing for review. Keep at least 5% included capacity in reserve before each turn. Stop when billing status or isolation cannot be established. Never automatically retry a completed attempt.

Registration and dispatch require a second local volume with a distinct disk number. Mirror all objects and pins synchronously before the primary write. Use a separate restricted restoration for verification. Retain independent root identities and protect evidence from deletion. Local replication covers disk failure only. The same operator can still alter both disks.

In subscription reports, monetary fields based on settings.json are hypothetical API-equivalent and allocation estimates in nanodollars. No marginal subscription price is attributed. The frozen [tariff reference](https://developers.openai.com/api/docs/models/gpt-6.3-astra) assumes the ordinary context tier. Withhold estimates outside its applicable range or on incomplete usage. Distinguish shared account utilization from the measured token ledger. Publish nothing without separate review.
