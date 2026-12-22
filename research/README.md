# Offline assurance

[Study exports](report.md) and [historical restoration](preservation.md) have separate entry points. Run only against an authenticated, quiescent, access-controlled copy of a bundle. The full replay uses Windows amd64, Python 3.13, Go 1.25.0 and the two [retail archives](../retail/README.md). It builds source and executes restored local programs. Never point this command at unreviewed submissions.

```powershell
python -B -m research.evidence $bundle $cache $history "$bundle/assurance.json"
```

The last argument is a new private record or an existing canonical record that must match. Compare its hash against a separately held pin. The replay verifies content relationships. Independent custody authenticates the underlying records and reviewer identities. Each frozen content address in the capacity archive can be read once per pass. Changes during verification invalidate the pass.

## Bundle layout

Use these exact names to replay this acquisition. They describe physical locations within a restricted bundle. Participant exports contain none of the following evidence.

| Inputs | Checks |
|---|---|
| Separate historical input folder | Original Small and upper retail specification and JSONL histories with their historical labels. Recompute group, edge, transition and intervention denominators with [scope](../commerce/scale.py). |
| `retail.json`, `restored/retail.json` | Compare independently repeated retail qualification reports and authenticate the exact source manifests, including documented corrections. |
| `large`, `final` and their copies below `restored` | Independent builds, module tests, both platform products and source inventories. Reproject the complete group installations from the checkout. |
| `build1`, `equal1`, `laws1`, `linux1`, `limits1`, `limits2`, `rc1`, `rc2` | Verify early network reuse against unchanged network bytes and product hashes. Compare both limits runs, model responses, properties and restart observations. |
| `routes2`, `recomputed.json`, `change1`, `transfer2`, `composed` | Route census, independent change controls, and the transfer matrix against both final build sets. |
| `accepted`, `priority`, `restart-serialized`, `tracking` | Match both Enterprise models and both Windows peers. Replay Linux, adverse guards, process races, old-format migrations and execution routes. Here accepted identifies the final observation set only. |
| `mut_final`, `core1`, `controls`, `reconstructed` | Rebuild transient variant binaries from reviewed edits and compare hashes. Recreate prior envelopes and match payloads. Rebuilding establishes identity, while the original traces establish behavior. |
| `scale.json`, `comparison.json`, `commerce-verification.json`, `federation-verification.json` | Recompute the two independent evidence summaries and scope margins. |
| `reviews`, `channel` | Require per-file coverage at both review passes, match offline tool receipts to source, command sequence, worker measurements and one common image. |

Use a fresh bundle for new acquisitions. Keep earlier incidents and corrections under separate identities. Do not generalize from this finite set of histories to other deployment environments or use these offline controls as live trial outcomes.
