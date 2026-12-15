# Tasks

## 1. Change bookkeeping

- [x] 1.1 Create the feature branch (`git switch -c evaluate-face-preprocessing`) before the first code edit and verify `git branch --show-current` reports it.
- [x] 1.2 Run `node_modules/.bin/focused-spec instructions --protocol 1 --topic workflow --json` from the repository root and confirm the response reports `protocolVersion: 1` and package `focused-spec` before any evidence binding.
- [x] 1.3 Create [`docs/faces/preprocessing-ab.md`](../../docs/faces/preprocessing-ab.md:1) containing the frozen decision rule from design.md D6 (primary metric per variant, guardrails, Holm–Bonferroni, numeric thresholds) and an empty "Recorded comparisons" section — before any variant run.

## 2. Variant registry (config)

- [x] 2.1 In [`backend/faces/app/config.py`](../../backend/faces/app/config.py:1) add `PREPROCESS_VARIANTS = ("none", "manual", "flip-tta")`, a `preprocess` field on `FaceSettings` parsed through `_env_choice` from `FACES_PREPROCESS` (default `none`), `QUALITY_GATE_VARIANTS = ("off", "on")` with a `quality_gate` field from `FACES_QUALITY_GATE` (default `off`), and `preprocessing_version(variant)` returning `analyze-largest-face-v1` for `none` and `manual-align-v2` / `flip-tta-v2` otherwise; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_config_preprocess.py` on new tests covering default, unknown-fallback-with-warning, and version-per-variant distinctness.

## 3. Engine variants (H2 + control)

- [x] 3.1 In [`backend/faces/app/engine.py`](../../backend/faces/app/engine.py:324) extract a manual path: for variants other than `none`, load analysis with `allowed_modules=["detection"]` and embed every detected face via `face_align.norm_crop` + batched `recognizer.get_feat` (reusing the existing chunking); keep `none` on the untouched `FaceAnalysis.get()` path; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_engine_variants.py` on a new fake-analysis test asserting `manual` embeddings match the per-face `get_feat` of the same crops and `none` calls `get()` exactly as today.
- [x] 3.2 Implement `flip-tta`: for every aligned crop append `cv2.flip(crop, 1)` to the recognition batch, store the L2-normalized mean of the two vectors as the face embedding; verify with the same test file that the flip-tta embedding of a horizontally symmetric fake crop equals the single-crop embedding and that all returned embeddings remain unit norm.
- [x] 3.3 Run the existing engine suites unchanged: `cd backend/faces && .venv/bin/python -m pytest tests/test_analyze.py tests/test_analyze_batch.py tests/test_embed.py tests/test_engine_batch.py tests/test_small_faces.py` and confirm the default variant is byte-for-byte unaffected.

## 4. Quality score (H7 input)

- [x] 4.1 In [`backend/faces/app/engine.py`](../../backend/faces/app/engine.py:371) add `_face_quality(aligned_crop, kps, det_score, width) -> float` per design D3 (Laplacian-variance sharpness with reference constant `QUALITY_SHARPNESS_REFERENCE`, yaw/roll pose squash from landmarks, `det_score` weight) with the composite weights as constants in `app/config.py`, and attach `"quality"` to every `_box_description()` result without touching `"embedding"`; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_face_quality.py` on deterministic fake-crop tests: sharp > blurred, flip-invariance, range [0,1], embedding unchanged.

## 5. Quality gate in clustering

- [x] 5.1 In `FaceEngine.cluster_graph` (both `graph-v1` and the `graph-v2` role setup) consume the reserved `qualities` parameter: when `quality_gate` is on, `may_found[position]` additionally requires `qualities[position] >= QUALITY_ANCHOR_FLOOR` (new constant in `app/config.py`, initial `0.30`); when off, `qualities` is ignored; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_cluster_graph.py` adding: gate-off labels equal the no-scores labels; a below-floor-only group forms nothing; a below-floor face joins a founded person; a below-floor face cannot support a merge.
- [x] 5.2 In [`backend/faces/app/api.py`](../../backend/faces/app/api.py:1) accept optional per-face `qualities` on the cluster request, pass the service-level gate setting through, and add `preprocess` and `preprocessingVersion` to the `/faces/health` payload; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_health.py tests/test_cluster_api_contract.py`.

## 6. Contract

- [x] 6.1 Update [`docs/api-contracts/faces.yaml`](../../docs/api-contracts/faces.yaml:1): `quality` on analyzed faces, optional `qualities` on the cluster request, `preprocess`/`preprocessingVersion` on health; verify the contract tests pass: `cd backend/faces && .venv/bin/python -m pytest tests/` .

## 7. Harness: variants + cache isolation

- [x] 7.1 In [`backend/faces/tools/lfw_calibration.py`](../../backend/faces/tools/lfw_calibration.py:1) add `--variant` (default `none`) to `verify`/`calibrate`, build the engine from `FaceSettings(preprocess=variant)`, and key the `EmbeddingCache` by `preprocessing_version(variant)` with per-variant cache files; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_lfw_calibration.py` on injected-fake-engine tests: switching variants re-embeds everything, replaying one variant embeds nothing.
- [x] 7.2 Add the same `--variant` support to [`backend/faces/tools/lfw_clustering.py`](../../backend/faces/tools/lfw_clustering.py:1), including the optional quality-gate flag for `score`/`sweep`; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_lfw_clustering.py`.

## 8. Harness: paired statistics

- [x] 8.1 Add a `compare` subcommand to `tools/lfw_calibration.py` per design D5: per-pair similarities of two variants from their caches, the 2×2 contingency table, exact McNemar (`scipy.stats.binomtest`, two-sided), and the bootstrap identity-resampled 95% CI of the accuracy difference with `--runs`/`--seed`; verify with `cd backend/faces && .venv/bin/python -m pytest tests/test_lfw_compare.py` on synthetic score vectors: identical pipelines give p = 1 and a CI containing zero, a shifted candidate gives p < 0.05, and results are deterministic under a fixed seed.

## 9. Evidence binding (focused-spec)

- [x] 9.1 Propose and add the registry shard `.focused-spec/evidence/faces.yaml` entries binding every `face-recognition.*` and `face-preprocessing-evaluation.*` id from the delta spec to its exact pytest selector (`pytest::backend/faces/tests/<file>.py::<test name>`), one AND-contract per id.
- [x] 9.2 Run `node_modules/.bin/focused-spec validate --scope current --strict` and `node_modules/.bin/focused-spec run --scope current` from the repository root and confirm every bound scenario passes.
- [x] 9.3 For each new/changed evidence reference, run the mutation probe per the focused-spec workflow (controlled product regression → the bound test fails on its behavioral assertion → restore → PASS).

## 10. Run the A/B (records, no rollout)

> The A/B runs on the implementation host, which is CPU-only (ONNX Runtime
> resolves `CPUExecutionProvider`; `nvidia-smi` is absent). The harness measures
> latency on whatever provider the host resolves to and reports it next to the
> numbers (`lfw_calibration calibrate --latency-calls N --latency-json PATH`),
> so the CPU latency is recorded with its provider label and the GPU-host
> latency guardrail is evaluated against the CPU measurement as a relative
> comparison only. The missing gallery export is recorded in
> [`docs/faces/preprocessing-ab.md`](../../docs/faces/preprocessing-ab.md:70).

- [x] 10.1 On the LFW work directory, run `calibrate --variant none --keep --latency-calls 100 --latency-json latency-none.json` and `calibrate --variant manual --keep --latency-calls 100 --latency-json latency-manual.json` (CPU provider), then `compare --baseline none --candidate manual`, and record the drift numbers, the CPU latency medians and the provider label in `docs/faces/preprocessing-ab.md`.
- [x] 10.2 Run `compare --baseline manual --candidate flip-tta` plus the `lfw_clustering score` of both variants, record Tier-1 accuracy, McNemar p, CI, the CPU-measured per-call latency (median of ≥ 100 analyze calls, labelled with the `cpu` provider) and the rule verdict.
- [x] 10.3 Run `lfw_clustering score` with the quality gate off/on across a floor sweep (including `0.30`) and record B-cubed, identity merges, unassigned share, the max cross-identity cosine, and the rule verdict in `docs/faces/preprocessing-ab.md`.
- [x] 10.4 If a production gallery export is available, measure the size-band own-person cosine table (the protocol of [`verification-calibration.md`](../../docs/faces/verification-calibration.md:185)) per variant and record it; otherwise record the gap explicitly in the A/B document.
- [x] 10.5 Final full suite: `cd backend/faces && .venv/bin/python -m pytest tests/` and `node_modules/.bin/focused-spec run --scope current`; confirm green with the shipped defaults unchanged.

## 11. Archive (after apply)

- Sync delta specs to `openspec/specs/` (new `face-preprocessing-evaluation`, modified `face-recognition`) and archive the change per `docs/agent/sdd-workflow.md`; adoption of any winning variant is a separate follow-up change.
