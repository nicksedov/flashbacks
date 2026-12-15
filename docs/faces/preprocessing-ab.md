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
6. **Latency grows ≤ +20%** per analyze call, measured on the host that runs the
   harness (median of ≥ 100 calls on the same image set). The measurement is
   provider-labelled: `lfw_calibration calibrate --latency-calls N
   --latency-json PATH` reports the median/mean/p95 latency together with the
   execution provider the host resolved to (`cpu` or `cuda`), so a CPU-only
   measurement is recorded with its label and never mistaken for a GPU one. On
   a CPU-only host the guardrail is evaluated as a **relative** comparison
   (candidate vs baseline on the same host and provider).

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

### 2026-12-15 — A/B run executed on CPU (tasks 10.1–10.3)

Full LFW protocol run on the CPU-only host (20 cores, `CPUExecutionProvider`,
no `nvidia-smi`). Dataset: 13,233 images, 6,000 pairs in 10 folds; the
clustering subset is the 1,680 identities with ≥ 2 photos (9,164 faces). All
three variants embedded through the production engine on this host; the
baseline `none` run reproduces the recorded reference exactly (mean accuracy
0.9822 at threshold 0.25), confirming host determinism.

#### Task 10.1 — `none` vs `manual` (control variant)

| Metric | Value |
|---|---|
| LFW mean accuracy (`none` / `manual`, threshold 0.25) | 0.9822 / 0.9822 |
| Contingency (both correct / only none / only manual / both wrong) | 5893 / 0 / 0 / 107 |
| McNemar exact p | 1.000000 |
| Accuracy difference 95% CI (identity-resampled, 2000 runs, seed 17) | [+0.0000, +0.0000] |
| Latency, median of 100 analyze calls (`none` / `manual`, provider `cpu`) | 424.9 ms / 159.3 ms |

The `manual` control variant makes **zero** pair-decision changes against the
`none` baseline: the explicit detect→align→recognize path reproduces the
InsightFace-internal path on this host's CPU numerics. The drift guardrail is
trivially satisfied (Δ = 0).

Latency note: on CPU the `manual` path is **faster** than the `none`
`FaceAnalysis.get()` path (−62 %), the opposite of the GPU-host expectation in
the design's risk note. This is a CPU-runtime effect (the internal path
carries per-face overhead the explicit batched path avoids) and is recorded as
observed; it does not change any verdict, because guardrail 6 is evaluated as
the relative comparison on this host.

**Verdict for `manual`: reject** — the primary metric does not improve
(Δ accuracy = 0, McNemar p = 1.0, CI contains 0), so guardrail 1 fails. The
variant served its purpose as a control (zero path drift) and stays available
only through explicit configuration.

#### Task 10.2 — `manual` vs `flip-tta` (H2 hypothesis)

| Metric | Value |
|---|---|
| LFW mean accuracy (`manual` / `flip-tta`, threshold 0.25) | 0.9822 / 0.9820 |
| Contingency (both correct / only manual / only flip-tta / both wrong) | 5892 / 1 / 0 / 107 |
| McNemar exact p | 1.000000 |
| Accuracy difference 95% CI (identity-resampled, 2000 runs, seed 17) | [−0.0005, +0.0000] |
| Latency, median of 100 analyze calls (`manual` / `flip-tta`, provider `cpu`) | 159.3 ms / 235.8 ms (+48 %) |
| Clustering B-cubed F1 (`manual` / `flip-tta`, graph-v1, floor 0.40) | 0.9751 / 0.9750 |
| Clustering identity merges (`manual` / `flip-tta`) | 86 / 89 |
| Clustering unassigned share (`manual` / `flip-tta`) | 0.0166 / 0.0157 |

`flip-tta` shows **no improvement** over the `manual` control: one pair moves
the wrong way, McNemar p = 1.0, and the CI of the accuracy difference is
entirely ≤ 0. The doubled recognition passes cost +48 % latency on this host,
exceeding the +20 % guardrail; the direction matches the design's expectation
that TTA roughly doubles the recognition cost.

**Verdict for `flip-tta`: reject** — guardrail 1 fails (no accuracy
improvement; CI does not exclude 0 in the improving direction) and the
latency guardrail fails on the only host where it can be measured. The
shipped default stays `FACES_PREPROCESS=none`.

#### Task 10.3 — quality-gate floor sweep (H7 hypothesis)

Gate A/B on the `none` variant's embeddings and per-face quality scores
(9,164 faces; quality distribution: p1 = 0.46, median = 0.745, max = 0.937 —
LFW faces are sharp and frontal, so few fall below the swept floors).

| Floor | Gate | B-cubed F1 | Identity merges | Unassigned | Merge rate |
|---|---|---|---|---|---|
| — | off | 0.9751 | 86 | 0.0166 | 0.0330 |
| 0.25 | on | 0.9751 | 86 | 0.0166 | 0.0330 |
| 0.30 | on | 0.9751 | 86 | 0.0166 | 0.0330 |
| 0.35 | on | 0.9751 | 86 | 0.0166 | 0.0330 |
| 0.40 | on | 0.9751 | 86 | 0.0166 | 0.0330 |
| 0.45 | on | 0.9751 | 86 | 0.0166 | 0.0330 |

Faces below the floor: 36 (0.25), 39 (0.30), 44 (0.35), 50 (0.40), 79 (0.45).
Across every swept floor the gate-on labels are **byte-identical** to
gate-off: the few below-floor faces never found, anchor or merge a person on
LFW in the first place, so the gate changes nothing here. The guardrail
"identity merges stay 0" cannot be met on LFW at any configuration (genuine
lookalikes produce 86–89 merges even gate-off); the harness documents this as
directional evidence, and the gate's protective behaviour is covered by the
unit tests (`tests/test_cluster_graph.py`, `tests/test_clustering_quality.py`)
rather than by LFW.

**Verdict for the quality gate: reject** — guardrail 4 (identity merges = 0)
fails on LFW for every configuration, and the gate provides no measurable
benefit on this benchmark (B-cubed F1 unchanged at every floor). The gate
stays shipped-off (`FACES_QUALITY_GATE=off`); the initial floor 0.30 is
retained as the configured default pending gallery evidence.

#### Cross-cutting guardrails

| Guardrail | Measured value | Holds? |
|---|---|---|
| 1. Primary metric improves, Holm-corrected p < 0.05, CI excludes 0 | `manual`: Δ = 0, p = 1.0; `flip-tta`: Δ ≤ 0, p = 1.0 | no (both) |
| 2. LFW mean accuracy does not regress | `manual` 0.9822 (= baseline); `flip-tta` 0.9820 (−0.0002) | yes for `manual`, marginal for `flip-tta` |
| 3. No production size band regresses > 1 pp | not measured — no gallery export on this host (recorded gap) | unknown |
| 4. Identity merges stay 0 | 86 (gate-off and every gate-on floor) | no |
| 5. Max cross-identity cosine ≤ 0.20 | best cross-identity similarity 0.9754 (p99 0.78) — LFW contains genuine lookalike identities, so the raw cross-identity max is not the gallery's 0.15 bound | no on LFW (benchmark limitation, recorded) |
| 6. Latency grows ≤ +20 % | `manual` −62 % vs `none` on CPU; `flip-tta` +48 % vs `manual` on CPU (relative comparison, same host) | no for `flip-tta`; yes for `manual` |

#### Overall verdict

Both embedding variants and the quality gate are **rejected** by the frozen
rule: none improves its primary metric on the only benchmark available on this
host, and `flip-tta` additionally pays a large latency cost. The shipped
defaults remain `FACES_PREPROCESS=none` and `FACES_QUALITY_GATE=off`. The
variants stay selectable through explicit configuration only, and any adoption
requires a separate change backed by production-gallery evidence (the size-band
table), which this host cannot provide.
