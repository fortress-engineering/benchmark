# Edition 1 · concealed task protocol

The public authority for the two private files is [commitment.json](commitment.json). Each digest covers the complete canonical object including its random 256-bit nonce. The edition contains reviewed task text, profile-specific answer keys, exact mutations, scenario inputs, independent expected output streams, replacement fixtures and acceptance rules. Reserve is a separate, unused population for a subsequent validation of amendments. Materialization passes only the active edition to the controller. A public checkout alone cannot inspect concealed inputs.

## Custody and reproduction

The operator copy lives in the ignored .private directory. On the preparation host a second access-restricted sibling directory named benchmark-private-edition-1 contains the two JSON files and the authoring and qualification scripts. They belong to the same disk failure domain. Keep a separately retained private copy before collecting irreplaceable evidence. Never add these files to the public tree while tasks are active. Preserve the exact existing bytes because newly generated salts change both identities.

To restore a clean trusted checkout, first create an operator-only .private directory, confirm it is Git-ignored and copy those four files from the verified archive. Check the expected edition and reserve digests against the public revision before reading the data. The local qualification tests check those digests. The authoring script is historical evidence. Recreating the active pack from current sources would invalidate registration. Release a new edition if content changes. After retirement and redistribution review, disclose original files and verify the commitments.

## Population and acceptance

Each of four profile exports is composed of LF-normalized UTF-8 Go sources, module metadata and local guidance. Reject unknown files, links, incorrect bindings and ambiguous patch sites. Never expose a parent checkout. Non-diagnostic tasks start at the same clean snapshot. Diagnostics contains exactly one profile-specific behavioral fault. The pristine snapshot is the correction control. Deliberately different internal expressions must reproduce the same business defect.

* Comprehension uses 14 objectively keyed facts spanning physical ownership, policy, dependencies, state, coverage and consequences. JSON keys are graded individually, using exact typed values, independent of member order. Answers require canonical relative filenames or test names where asked. Missing and duplicate keys receive no credit for the malformed response. The fifteenth criterion protects the unchanged tree. Record partial accuracy independently from complete success.
* Development adds 19 concealed sessions to 289 shared sessions. It evaluates new behavior, rejection atomicity, later interactions, unchanged behavior, a shared trading fixture, verification and scope.
* Modification adds 48 concealed sessions and a separate 48-session substitution probe. The prompt explicitly defines the replaceable interface. A controller-created variant substitutes a different policy implementation and checks observable workflows against the alternate oracle. No shared criteria require a methodology's own internal decomposition.
* Diagnostics adds nine targeted sessions to the shared suite. Four independently keyed explanation fields cover location, cause, triggering condition and ordered causal effects. Report repair and diagnosis separately even though both are necessary for acceptance.
* Intrinsic analysis operates directly on the same clean exports, without any provider or scored development attempt. See the [measurement protocol](../evaluation/README.md).

One scenario is one fresh process. Compare every returned JSON value to the frozen expectation for that command, rejecting incomplete, duplicate-key or surplus results. The external evaluator compiles once per population in an offline sandbox. Only input streams enter that worker. The agent receives no hidden feedback. The archive holds the full execution evidence and failing scenario indices. Use the sealed pack to reconstruct which observations failed. Preserve failed outcomes and record the complete command and worker identities.

For each writing task require pre-existing tests and module metadata unchanged, no extra dependency workspace or sums, passing named native tests, and a new test file with an additional passing test. These are observable safeguards. Assess whether a test genuinely exercises its stated behavior separately. They do not establish absence of unrelated edits. Review scope and method adherence using the complete source differences and profile guidance. Preserve original judgments, reviewer disagreements and unresolved cases. All preregistered mandatory criteria must pass. Other engineering characteristics remain separately reported.

## Qualification without agents

Run from the root in PowerShell. Only use the operator-only mode on reviewed materials, since it builds the trusted reference controls on the host.

    $env:VERIFY_PRIVATE_EDITION='1'
    python -m unittest -v verification.test_suite
    python .private/controls.py development modification diagnostics

The first command group checks answer structure, process framing, incorrect commitments, each comprehension key and the clean versus defective reference pairs. The second checks independently authored positive solutions for the three writing assignments, including modification under an alternate policy. These controls do not invoke models, issue scored receipts or collect competitor performance. Holdouts must not be used to select a solution. Keep them segregated even during evaluator development.
