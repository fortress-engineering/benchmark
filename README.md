# Fortress Engineering benchmark

This repository studies how software engineers understand and change commercial
applications. The comparison uses four [Go profiles](research/profiles.md).
The research question is whether a design helps people or coding agents deliver
correct changes consistently and at what cost. Claims about people require
human evidence. An agent trial alone cannot establish a human productivity gain.

## Where to start

| Question | Source of authority |
|---|---|
| What must the software do? | [Retail orders](retail/README.md), [commercial network](commerce/README.md), [group operations](federation/README.md) |
| How are treatments distinguished? | [Responsibilities and review](research/profiles.md) |
| What is compared? | [Population and release policy](campaigns/README.md) |
| How does one participant work? | [Trial protocol](trials/README.md) and [worker boundary](execution/README.md) |
| What do observations mean? | [Measurement registry and calculations](measurements/README.md) |
| How is offline evidence checked? | [Assurance replay](research/README.md) and [private reporting](research/report.md) |
| How is the past retained? | [Source and evidence restoration](research/preservation.md) |

The repository owns the methodology. A separate website can consume reviewed
exports. Research results, prompts, answer keys, subject interactions, release
signatures, unpublished studies and raw evidence belong in restricted storage.
The tracked tree must contain none of those materials. No authority to launch
a study or publish results follows from cloning the code.

## Development environment

Use Python 3.13, Go 1.25.0 and Git. The standard library suffices for the core
Python and Go tools. Native isolation uses the pinned Linux container image in
[execution/worker.py](execution/worker.py). Acquire the two pinned retail data
archives as described in the retail guide. Use a fresh directory for every
export or evidence collection. Prefer a short path on Windows. All commands
below run at repository root and use offline tests.

```powershell
python -B -m unittest discover -s retail -t .
python -B -m unittest discover -s commerce -t .
python -B -m unittest discover -s federation -t .
python -B -m unittest discover -s measurements -t .
python -B -m unittest discover -s campaigns -t .
python -B -m unittest discover -s trials -t .
python -B -m unittest discover -s research -t .
```

These checks never start a model. Full qualification includes independent
reference judgments, operating-system replay, interruption, replacement,
mutations, capacity, restoration and independent review. Passing unit tests
alone cannot admit a participant.

## Extending the study

Start with a behavior and a reason it matters. State an independent observable
outcome, a failure witness and the confounders. Version the spec and reference
cases before changing a treatment. Assign each profile to a separate author.
Use the existing command transport when its assumptions fit. Require independent
review of ownership and integration, including every new source file. Preserve
the old contract and raw receipts whenever the new one changes comparability.
Freeze a new population whenever a subject could observe a material change.

Fortress Engineering itself remains outside the participant set. Its future
admission requires a ready release candidate and an independently reviewed
protocol change. No implementation here depends on Fortress tooling.
