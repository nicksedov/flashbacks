# Design

## Context

See proposal.md — Why. The pipeline today: core POSTs stored bytes;
`FaceEngine.analyze()` (`backend/faces/app/engine.py`) decodes them, runs one
`FaceAnalysis.get(img)` (SCRFD detect → 5-point align → ArcFace, all internal to
InsightFace), and refines faces below `SMALL_FACE_WIDTH` through
`_upscaled_match()` + batched `recognizer.get_feat(crops)`. The calibration
harness `tools/lfw_calibration.py` embeds each benchmark image once through
`analyze()` and caches vectors under a static `PREPROCESSING_VERSION`;
`tools/lfw_clustering.py` reuses that cache and labels a candidate graph with
`FaceEngine.cluster_graph()`, whose `qualities` parameter is already declared and
ignored ("reserved for quality-aware rules"). `graph-v1`/`graph-v2` are selected
by `FACES_CLUSTER_ALGO` at service start — the pattern this design copies for
preprocessing variants.

## Goals / Non-Goals

- Goals: a byte-for-byte-preserving variant mechanism; cache isolation per
  variant; a paired statistical comparison of any two variants on the existing
  LFW tiers; a deterministic per-face quality score; an opt-in quality gate in
  clustering; a written decision rule.
- Non-goals: shipping a variant as default; core-side changes; new heavy ML
  dependencies; A/B of the deferred hypotheses (H1, H3–H6, H8–H10).

## Decisions

### D1. Variant registry in `config.py`, selected by `FACES_PREPROCESS`

`PREPROCESS_VARIANTS = ("none", "manual", "flip-tta")` with a frozen dataclass
extension on `FaceSettings` (`preprocess: str`), parsed through the existing
`_env_choice` (unknown value → `none` + warning). `PREPROCESSING_VERSION`
becomes a function `preprocessing_version(variant) -> str` returning
`"analyze-largest-face-v1"` for `none` (today's cache key is preserved so the
recorded baseline cache stays valid) and `"manual-align-v2"` /
`"flip-tta-v2"` otherwise.

Alternative considered: a boolean `FACES_FLIP_TTA` per hypothesis — rejected:
the proposal needs per-hypothesis variants and one shared cache identity.

### D2. `manual` is a control variant that isolates the code path

`none` keeps calling `FaceAnalysis.get()` exactly as today — every byte of its
numerics is untouched. Any other variant switches `prepare()` to
`allowed_modules=["detection"]` and aligns + embeds every face explicitly
(`face_align.norm_crop` + batched `get_feat`), mirroring what InsightFace does
internally. `flip-tta` then appends `cv2.flip(crop, 1)` per face to the batch
and stores the L2-normalized mean of the two vectors. Without `manual`, a
flip-tta vs baseline delta would mix the hypothesis with a code-path difference;
`manual` scores the path alone. (The small-face refinement path already uses
this route, which is why its numerics already differ slightly — accepted for
variant runs, never for `none`.)

### D3. Quality score is computed always, gated separately

`engine._face_quality(aligned_crop, kps, det_score, width)` returns `[0, 1]`:

- **sharpness** — variance of the Laplacian of the gray aligned crop, squashed by
  a fixed reference scale (`1/(1 + v0/v)` with `v0` tuned once against a
  synthetic blur ladder and recorded in the A/B doc);
- **pose** — yaw estimated from the nose tip's horizontal offset between the eye
  centres, normalised by the inter-ocular distance, squashed at 45°; roll from
  the eye line;
- **detector** — `det_score` as-is (the calibration showed `det_score` is not a
  usable rejector, so it carries the smallest weight).

Composite: weighted geometric mean (0.5 sharpness, 0.35 pose, 0.15 detector).
Weights are constants in `config.py`, validated by the deterministic unit tests
(sharp > blurred, invariant under horizontal flip). The score rides the existing
`_box_description()` dict as `"quality"`; `POST /faces/analyze` responses gain
the field (additive; OpenAPI `docs/api-contracts/faces.yaml` updated). It is
never mixed into the embedding.

Alternative considered: a separate `POST /faces/quality` endpoint — rejected:
every consumer that needs the score already has the crop path in hand.

### D4. Quality gate reuses the reserved `qualities` parameter, disabled by default

`cluster_graph()` gains `quality_gate: bool` (service-level env
`FACES_QUALITY_GATE=off|on`). With it on, one floor `QUALITY_ANCHOR_FLOOR = 0.30`
(initial value, to be re-fitted in the A/B run and recorded) turns the
`may_found` role into `may_found AND quality >= floor`: below-floor faces may
join a founded person but cannot found, anchor a leftover, or support a merge —
the exact three rules the spec states. With it off (shipped default), `qualities`
is ignored and labels are unchanged. The harness always scores both settings, so
the gate is A/B-able without touching the engine variant.

### D5. Harness: `--variant` on both tools + a `compare` subcommand

`lfw_calibration` and `lfw_clustering` take `--variant` (default `none`), build
the engine from the matching `FaceSettings`, and key the `EmbeddingCache` with
`preprocessing_version(variant)`; the cache file becomes
`embeddings-<variant>.json` in the work directory. A new subcommand:

```
python -m tools.lfw_calibration compare --work-dir D --baseline none --candidate flip-tta [--runs 2000] [--seed 17]
```

loads both variants' per-pair similarities from their caches, scores at the
shipped 0.25, and prints: the 2×2 McNemar contingency table, the exact
two-sided p-value (`scipy.stats.binomtest` on the discordant cells — scipy is
already a transitive dependency of scikit-learn), and the 95 % percentile CI of
the accuracy difference from `--runs` bootstrap resamples **over identities**
(the identity of a pair is its left image's identity; same-person pairs bind two
images of that identity), deterministic under `--seed`. `run --variant` keeps
the existing fold report; `compare` is the only statistical layer.

### D6. Decision rule recorded before the first run

`docs/faces/preprocessing-ab.md` is created in the first implementation task,
before any variant run, with the numeric rule from the proposal (primary metric
per variant: LFW mean accuracy + McNemar for `flip-tta`; production size-band
Δ for embedding variants; B-cubed F1 and identity merges for the gate;
guardrails: no LFW regression, no band regression > 1 pp, identity merges = 0,
max cross-identity cosine ≤ 0.20, latency ≤ +20 %; Holm–Bonferroni across
candidates). The recorded tables are appended by the same harness runs; the rule
text itself is frozen for this change.

## Risks / Trade-offs

- [Manual path numerics drift from InsightFace's internal path] → the `manual`
  control variant measures the drift; a `flip-tta` adoption requires its McNemar
  delta against `manual`, not `none`, to remain significant.
- [`flip-tta` doubles recognition passes (~+59 ms → ~+118 ms per face on the
  A4000)] → measured and reported per D6; adoption blocked if latency > +20 %.
  The harness measures latency on whatever provider the host resolves to and
  labels every number with it (`calibrate --latency-calls N --latency-json
  PATH`), so a CPU-only host records a provider-labelled relative latency
  (candidate vs baseline, same host); the absolute A4000 verdict stays deferred
  to a GPU host. The gate (H7) costs no embedding time at all.
- [The quality floor 0.30 is a guess] → the gate ships disabled; the A/B run
  sweeps the floor and records the fit before any follow-up adoption; with the
  gate off, nothing changes in production.
- [Two cache directories per work dir consume disk (~2×87 MB)] → accepted; the
  work directory is temporary and removed on success as today.
- [LFW is saturated, so McNemar discordants are few] → by design: LFW is the
  guardrail; the primary small-face evidence is the production size-band script,
  reusing `lfw_calibration`'s embedding path against a curated gallery export.

## Migration Plan

1. Deploy the service image; default `FACES_PREPROCESS=none`,
   `FACES_QUALITY_GATE=off` → behavior identical to today (verified by the
   default-variant harness scenario).
2. Run the harness offline (variants + compare), record in
   `docs/faces/preprocessing-ab.md`.
3. Adoption (if any variant wins) is a separate change that flips the default
   and ships the gallery re-embed migration (~51 min @ 52 k faces); rollback is
   reverting the env/config default — old vectors remain valid because the
   baseline variant's cache key is unchanged.

## Open Questions

- The Laplacian reference scale `v0` and the composite weights are fixed to
  initial constants here and re-fitted during the A/B run; the fitted numbers
  land in the A/B document, not in the spec.
- Which curated export of the production gallery serves as the size-band
  benchmark (user-curated people, ≥ 20 faces each) is chosen at run time in the
  A/B document; the harness only requires `<identity>/<image>.jpg`.
