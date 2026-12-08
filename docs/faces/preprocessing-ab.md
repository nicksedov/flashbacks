# Face preprocessing A/B — protocol and recorded results

This document holds the **pre-registered decision rule** for face-embedding
preprocessing variants and the results of every comparison run. The rule below
was written (change `evaluate-face-preprocessing`, task 1.3) **before the first
variant run** and is frozen for this change: recorded comparisons evaluate
exactly this rule and change nothing about it. Adoption of any winning variant
is a separate follow-up change; until then the shipped defaults stay
`FACES_PREPROCESS=none` and `FACES_QUALITY_GATE=off`.

Harness: [`backend/faces/tools/lfw_calibration.py`](../../backend/faces/tools/lfw_calibration.py:1)
(`calibrate`, `compare`) and [`backend/faces/tools/lfw_clustering.py`](../../backend/faces/tools/lfw_clustering.py:1)
(`score`, `sweep`), both with `--variant`. Variants: `none` (baseline,
byte-for-byte today's pipeline), `manual` (control: explicit
align+recognize, isolates the code path), `flip-tta` (H2: horizontal-mirror
test-time augmentation). The quality gate (H7) is a clustering-side setting
(`FACES_QUALITY_GATE=on`, floor `QUALITY_ANCHOR_FLOOR`), A/B-ed independently
of the embedding variant.

Baseline reference: `none` reproduces the recorded LFW numbers of
[`verification-calibration.md`](verification-calibration.md:1) — mean accuracy
0.9822 at the shipped threshold 0.25.

## Decision rule (frozen)

### Primary metric — per variant

| Candidate | Primary metric | Improvement test |
|---|---|---|
| `manual` | LFW mean Tier-1 accuracy at 0.25 vs `none` | exact McNemar (two-sided) on the 6,000 pair decisions + bootstrap 95% CI of the accuracy difference resampled **over identities** |
| `flip-tta` | LFW mean Tier-1 accuracy at 0.25 vs **`manual`** (not `none` — the path drift is controlled by D2) | same McNemar + identity-bootstrap comparison |
| quality gate | B-cubed F1 and identity-merge count vs gate-off, at the swept floor | descriptive (no embedding change); merges must stay 0 and B-cubed F1 must improve |

For embedding variants (`manual`, `flip-tta`) the **production size-band table**
(own-person best cosine per size band, the protocol of
[`verification-calibration.md`](verification-calibration.md:185)) is the small-face
primary evidence: a variant must not regress any band and is expected to improve
the < 32 px bands.

### Significance

- Exact McNemar (`scipy.stats.binomtest`, two-sided) on the discordant cells.
- 95% percentile CI of the accuracy difference from bootstrap resampling over
  **identities** (not pairs), `--runs` ≥ 2000, fixed `--seed` 17.
- **Holm–Bonferroni** across all candidates evaluated against the same
  baseline in one decision round: order raw p-values ascending, compare the
  k-th smallest to α/(m−k+1) with α = 0.05.

### Numeric guardrails (all must hold for a verdict of *adopt*)

1. Primary metric improves with Holm-corrected **p < 0.05** and the bootstrap
   95% CI of the accuracy difference excludes 0 in the improving direction.
2. **LFW mean accuracy does not regress** vs the same-harness baseline run
   (Δ ≥ 0).
3. **No production size band regresses > 1 pp** (own-person ≥ 0.25 share).
4. **Identity merges stay 0** in the clustering score (`graph-v1`/`graph-v2`
   as shipped): no cluster contains faces of two LFW identities (gallery: two
   users).
5. **Max cross-identity cosine stays ≤ 0.20** — the highest own-person-fail
   cosine must not rise above the cross-identity safety bound recorded in
   [`verification-calibration.md`](verification-calibration.md:185) (cross-identity max
   0.15 measured at baseline; the rule bound is 0.20).
6. **Latency grows ≤ +20%** per analyze call, measured on the production GPU
   (NVIDIA RTX A4000), median of ≥ 100 calls on the same image set.

### Verdict semantics

- **adopt** — every applicable guardrail above holds; the variant is proposed
  for enablement in a separate change (default flip + gallery re-embed).
- **reject** — any guardrail fails; the shipped default stays unchanged and the
  variant remains selectable only through explicit configuration.
- A rejected variant never changes the default configuration of any service.

## Recorded comparisons

<!-- One section per comparison run, appended by the harness runs of tasks
     10.1–10.4. Each record lists each guardrail with its measured value and a
     single verdict derived from the frozen thresholds above. -->

### 2026-12-08 — A/B run deferred (no A4000 host available)

No comparison was run for this change, so no verdict is recorded. The
measurement host available during implementation is CPU-only (20 cores,
ONNX Runtime falls back to CPU; `nvidia-smi` is absent), while the frozen
rule defines the latency guardrail on the production A4000. CPU numbers
cannot be evaluated against that guardrail without redefining the rule, so
the run is deferred to an A4000 host rather than recording non-comparable
figures.

| Step | Status |
|---|---|
| `calibrate` + `compare` `none` vs `manual` | not run — deferred to an A4000 host |
| `compare` `manual` vs `flip-tta` + listing score | not run — deferred to an A4000 host |
| quality-gate floor sweep (off/on, incl. `0.30`) | not run — deferred to an A4000 host |
| size-band own-person cosine table | not measured — no production gallery export is available on this host; gap recorded per the protocol |

The frozen rule above is unchanged. The shipped defaults remain
`FACES_PREPROCESS=none` and `FACES_QUALITY_GATE=off`; the variants are
selectable only through explicit configuration.
