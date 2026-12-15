# Proposal

## Why

Face-recognition quality on the production gallery is bounded by weak inputs, not by the shipped thresholds: LFW verification is saturated (0.9822 at 0.25, see [`docs/faces/verification-calibration.md`](../../docs/faces/verification-calibration.md:1)), while on the live gallery 15–21% of faces below 32 px fail to reach the recognition floor against their own person. Several preprocessing hypotheses (flip-time test augmentation of the aligned crop; quality gating of embeddings before clustering) plausibly improve this, but the repository has no way to A/B them: the LFW harness scores exactly one pipeline configuration, the embedding cache key does not include a preprocessing identity beyond a static string, and there is no paired statistical comparison. Without that harness every "improvement" is a guess that also silently invalidates the embedding cache.

## What Changes

- Add a preprocessing-variant selector to the faces engine (`FACES_PREPROCESS`, default `none` preserving today's numerics byte-for-byte) with two initial variants:
  - `flip-tta` (H2): embed the aligned crop and its horizontal mirror, average the two L2-normalized vectors — changes embeddings, so it is judged with LFW as guardrail and the production size bands as primary;
  - `quality-gate` (H7): compute a per-face quality score (Laplacian blur variance, yaw estimate from landmarks, detection confidence per size band) and expose it to clustering, where low-quality faces may join but never anchor or merge — changes assignment behavior only, no re-embedding.
- Make the embedding cache identity include the active variant (`PREPROCESSING_VERSION` becomes variant-derived), so a variant run can never reuse baseline vectors and vice versa.
- Extend the LFW harness ([`tools/lfw_calibration.py`](../../backend/faces/tools/lfw_calibration.py:1)) and the clustering harness ([`tools/lfw_clustering.py`](../../backend/faces/tools/lfw_clustering.py:1)) with a `--variant` flag, per-variant caches, and a paired-stats report: exact McNemar on the 6,000 pair decisions plus a bootstrap over identities (not pairs) for the 95% CI of the accuracy difference.
- Record an adoption decision rule (pre-registered before any run): a variant ships enabled only when its primary metric improves with Holm-corrected p < 0.05, LFW mean accuracy does not regress, no size band regresses > 1 pp, identity merges stay 0, the max cross-identity cosine stays ≤ 0.20, and latency grows ≤ 20%.
- Record the A/B protocol and results in a new `docs/faces/preprocessing-ab.md`.

## Capabilities

### New Capabilities

- `face-preprocessing-evaluation`: the offline harness contract — preprocessing variants are selectable, cache-isolated, scored through the production pipeline, and compared with paired statistics against a pre-registered decision rule.

### Modified Capabilities

- `face-recognition`: the faces service gains a preprocessing-variant selector whose default preserves current behavior byte-for-byte, reports the active variant and preprocessing version in `GET /faces/health` ([`docs/api-contracts/faces.yaml`](../../docs/api-contracts/faces.yaml:1)), and exposes a per-face quality score that clustering uses for anchoring/merge decisions. No variant ships enabled by default in this change; adoption is a separate follow-up gated on the A/B evidence.

## Non-goals

- No production rollout or default flip: this change builds the measurement and runs it; enabling a winning variant is a separate change.
- No changes to core (Go) — quality scores travel inside the existing clustering request contract.
- Hypotheses H1 (CLAHE), H3 (exposure TTA), H4 (learned super-resolution), H5 (denoise), H6 (detection tiling), H8 (wider alignment margin), H9 (EXIF upright), H10 (white balance) are out of scope for this change; the variant registry is designed so they can be added later.
- No new ML dependencies (no SR/GAN models); H2/H7 use only already-installed numpy/opencv/PIL.

## Impact

- `backend/faces/app/config.py` — variant registry + `FACES_PREPROCESS` env parsing.
- `backend/faces/app/engine.py` — variant hook in `_describe_faces`/`_embed_crops` (H2), quality-score computation (H7).
- `backend/faces/app/api.py` — `/faces/health` reports variant and preprocessing version; cluster request accepts optional per-face quality scores.
- `backend/faces/tools/lfw_calibration.py`, `tools/lfw_clustering.py` — `--variant` flag, variant-derived cache identity, paired-stats report.
- `backend/faces/tests/` — hermetic tests for variant numerics, cache isolation, quality score, McNemar/bootstrap helpers.
- `docs/api-contracts/faces.yaml` — health payload fields; `docs/faces/preprocessing-ab.md` — protocol + recorded results.
- No database migration, no webapp change, no i18n change.
