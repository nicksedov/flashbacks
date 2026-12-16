# Design

## Context

See proposal.md — Why. The current analysis pipeline in
`backend/faces/app/engine.py` runs `FaceAnalysis.get()` for the default
`FACES_PREPROCESS=none`, which detects and embeds in one call, then applies the
tiny-face exclusion (≤ 24 px) and computes the `quality` score (sharpness, pose,
detection confidence). Probes showed `quality` does not respond to occlusion
(0.91–0.95 on synthetic occlusion variants) and the detector confidence alone
cannot separate occluded from valid small/profile faces.

The codebase already has a detection-only session (`_det_analysis_for`, used by
the `manual`/`flip-tta` preprocessing variants) and a batched explicit-embedding
path (`_embed_aligned`). The recorded preprocessing A/B showed the `manual`
path is numerically identical to the default `none` path (0 pair changes), so a
detect → filter → embed split is safe for the pre-filter mode without changing
stored vectors.

### Open-weights model selection

Three publicly available open-weights candidates were evaluated for this task:

| Candidate | License | Size / I/O | Output | Assessment |
|---|---|---|---|---|
| **`mertakin/FaceOcc`** (selected) | MIT (upstream FaceOcc, Yin & Chen; derivative by Mert Akın) | 57 MB SafeTensors; U-Net/ResNet18; 256×256 RGB, ImageNet normalisation | single-channel visible-face logits → mask | Direct spatial visible-face signal; compact; documented inference contract and published COFW/Dice metrics. MIT weights with preserved NOTICE attribution (training data terms recorded, no datasets shipped). |
| `ototadana/occlusion-aware-face-segmentation` | CC0-1.0 | 251 MB `.pth`; DeepLabV3+ R101; 512×512 | 2-class segmentation | Direct occlusion map, but heavy runtime/export footprint (mmsegmentation stack, 512×512) and a CelebAMask-HQ-derived synthetic pipeline. |
| `Jacky622/face_occlusion` (export of `LamKser/face-occlusion-classification`) | MIT claimed by the mirror repo | 201 MB ONNX; ConvNeXt-Small; 224×224 | `[1,2]` occluded/clean logits | Ready ONNX, but binary score only (no coverage map) and the upstream GitHub repository has no explicit license file; dataset crawled from the internet with unclear provenance. |

FaceOcc is selected: it is the lightest model that still yields a per-pixel
visible-face mask, its weights are explicitly MIT-licensed with attribution,
and its 256×256 RGB / ImageNet-mean-std contract matches the normalisation the
faces service already uses. No model training is involved — the exported ONNX
artifact is the pinned open-weights checkpoint.

Inter-service boundary: core talks to the faces service over HTTP
(`POST /faces/analyze-batch` for the recognition job, `GET /faces/health` for
thresholds/fingerprint — `backend/core/internal/infrastructure/faces/client.go`).
No core code changes are required: the new response field is additive and old
clients ignore it.

## Goals / Non-Goals

**Goals:**

- Adopt the open-weights FaceOcc visible-face segmentation model, pinned as a
  reproducible ONNX artifact with recorded version, source revision, MIT
  license and checksum; no model training, no runtime downloads and no
  third-party datasets shipped.
- An off-by-default `FACES_OCCLUSION_MODE=off|score|filter` selector that leaves
  the existing pipeline untouched when `off`.
- In `filter` mode, score faces on the detection-only path before recognition and
  drop strongly occluded faces (coverage ≥ 0.50 of the canonical face oval,
  with calibrated size-band floors) so they never reach ArcFace or core.
- An offline, deterministic export (checkpoint → ONNX parity) and calibration
  harness that reports coverage error, high-coverage recall and clean-face
  false positives per face-size band, plus documentation of the model provenance
  and recorded calibration.
- Optional `occlusion` field on analyzed faces and health reporting of mode,
  model identity and thresholds; OpenAPI contract updated.

**Non-Goals:**

- Blur and low-confidence pre-filters (separate follow-up).
- Retroactive re-filtering of already stored faces or changing
  `facesScanVersion`; filtered faces are absent only for new analysis passes.
- Training or fine-tuning an occlusion model, or shipping training data;
  PyTorch/export dependencies stay outside the runtime image.
- Downloading model artifacts from a model hub at runtime or tracking a moving
  upstream revision.
- Changing embeddings, clustering thresholds, the quality score, core Go code,
  Wire DI graph, webapp, i18n or database schema.
- Persisting the occlusion score in core/DB.

## Decisions

### D1: Adopt FaceOcc visible-face segmentation, export it to ONNX offline

Use the open-weights FaceOcc model (`mertakin/FaceOcc`, MIT; U-Net with a
ResNet18 ImageNet-pretrained encoder; RGB 256×256 input, ImageNet mean/std;
single-channel logits; visible at probability ≥ 0.5). Occlusion probability per
pixel is `1 − sigmoid(logit)` — occluder and background are both non-visible —
and occlusion coverage is the mean occlusion probability inside the canonical
face oval. Strong occlusion = coverage ≥ 0.50.

Why FaceOcc over the alternatives: its visible-face mask gives a direct spatial
measurement, so coverage is computed from the mask instead of a scalar class
score and region breakdown (eyes/mouth) can be derived later without another
model; the checkpoint is compact (57 MB SafeTensors), the license is explicit
MIT with a NOTICE that documents the training-data terms, and the published
model card fixes the preprocessing contract (256×256, ImageNet normalisation)
and performance (COFW face IoU 0.94, Dice 0.97). The model runs on the same
`onnxruntime` provider list as the other face models and is batched in chunks
like `_embed_aligned`.

The artifact is produced offline by `backend/faces/tools/export_occlusion_onnx.py`
from the pinned SafeTensors checkpoint: fixed `[N, 3, 256, 256]` float32 input
with a dynamic batch dimension, opset 17, single logits output. The service
receives only the resulting ONNX file and never loads PyTorch.

### D2: Canonical oval as a fixed constant mask over the model canvas

The canonical oval is defined in normalized aligned-face coordinates (the same
ArcFace 5-point alignment template `norm_crop` targets, excluding hair and
background margins) and rasterized onto the 256×256 model output canvas: centre
`(0.5, 0.589)`, semi-axes `(0.286, 0.411)` of the canvas analysed, equivalent
to the 112×112 oval centre `(56, 66)` with semi-axes `(32, 46)` scaled by
`256/112`. It is implemented as a constant in `app/occlusion.py` and verified
visually against fixture crops in tests. Coverage is the mean occlusion
probability inside that mask, clipped to `[0, 1]`.

### D3: Open-weights artifact, provenance and offline export

- **Source**: the `mertakin/FaceOcc` Hugging Face repository at a pinned
  revision/commit (FaceOcc v1.0.0, MIT). Record in code and docs: model version
  (`faceocc_v1`), source repository and revision, license (MIT + upstream
  attribution), SafeTensors SHA-256 and exported ONNX SHA-256.
- **Export**: `backend/faces/tools/export_occlusion_onnx.py` loads
  `model.safetensors` into `segmentation_models_pytorch.Unet(encoder_name="resnet18", encoder_weights=None, in_channels=3, classes=1)`,
  exports to ONNX and verifies that ONNX logits match the PyTorch output on
  fixture crops within tolerance. Export-only dependencies (torch,
  `segmentation-models-pytorch`, `safetensors`, onnx) live in
  `backend/faces/requirements-export.txt` and are not added to
  `backend/faces/pyproject.toml` or the runtime image.
- **Packaging**: the exported `backend/faces/models/faceocc_v1.onnx` ships with
  the service (Dockerfile copy updated) together with the upstream `LICENSE`
  and `NOTICE.md` attribution. No gallery images, no training data and no
  third-party dataset files are shipped; the service performs no network
  downloads.
- **No training in the repo**: the model is adopted as-is; the procedural
  synthetic generator exists only as an evaluation fixture for calibration.

### D4: Two tool surfaces — offline export vs evaluation/calibration

- `backend/faces/tools/export_occlusion_onnx.py`: offline checkpoint → ONNX
  conversion, numerical parity check, SHA-256 reporting. Requires the
  export-only requirements.
- `backend/faces/tools/occlusion_synth.py`: deterministic, evaluation-only
  procedural occlusion generator over own-gallery aligned crops (solid/
  gradient/noise/texture/skin-toned/dark-bar occluders over eyes, mouth, lower
  face, half face and random regions; 5–90% oval coverage sweeps; exact
  ground-truth mask and coverage; seed-reproducible). Used by calibration,
  never for training.
- `backend/faces/tools/occlusion_calibration.py`: calibration/evaluation harness
  using the exported ONNX model and existing runtime deps; subcommands for the
  synthetic ladder, gallery scoring and a size-band report (coverage MAE,
  recall at coverage ≥ 0.50, clean-face FP rate per band, hard-negative
  accounting, top-scoring samples for manual review). Mirrors the
  `tools/lfw_calibration.py` CLI and records results in
  `docs/faces/occlusion-prefilter.md`.

### D5: Serving integration and artifact handling

- `backend/faces/app/occlusion.py`: canonical oval mask, deterministic
  preprocessing (256×256 RGB, ImageNet mean/std matching the FaceOcc model
  card), batched ONNX wrapper that converts logits to occlusion probability
  (`1 − sigmoid`), returns coverage per face in `[0, 1]`, model metadata
  (version, sha256, source, license) and checksum validation.
- Crop geometry: the occlusion crop is aligned at the model's 256×256 input
  with the existing ArcFace 5-point alignment (`norm_crop` with
  `image_size=256`), using the landmarks the detection path already computes,
  so the model receives full-resolution facial detail rather than an upscaled
  112×112 embedding crop. `score` and `filter` share this crop helper so their
  coverage values are identical for the same face.
- `backend/faces/app/config.py`: `FaceSettings.occlusion_mode` from
  `FACES_OCCLUSION_MODE` (`off|score|filter`, default `off`, parsed with
  `_env_choice`); calibrated constants `OCCLUSION_COVERAGE_FLOOR = 0.50` and
  `OCCLUSION_SMALL_FACE_FLOOR` (below `SMALL_FACE_WIDTH`); model artifact path
  (env override `FACES_OCCLUSION_MODEL_PATH`, default packaged path) with
  recorded `OCCLUSION_MODEL_VERSION`, `OCCLUSION_MODEL_SHA256`,
  `OCCLUSION_MODEL_SOURCE` and `OCCLUSION_MODEL_LICENSE`.
- Artifact: ONNX file under `backend/faces/models/` (copied into the image by
  the existing `backend/faces/Dockerfile`; update if it copies only `app/`).
  Checksum is verified when loading; startup validates artifact
  presence/checksum when mode is not `off`, so a misconfigured enablement fails
  fast instead of silently dropping faces or running unfiltered.
- `backend/faces/app/engine.py`: lazy per-device session (same provider
  selection/`provider_options` pattern as `_load_analysis`), only created when
  mode is not `off`.
  - `off`: current code path untouched; model never loaded.
  - `score`: run the existing analysis path, compute coverage on each aligned
    256×256 crop, attach `occlusion` to the description; drop nothing.
  - `filter`: detect via `_det_analysis_for`, apply tiny-face floor, align at
    256×256, compute coverage in a batch, drop faces meeting the size-band floor
    (small faces use `OCCLUSION_SMALL_FACE_FLOOR`, full-size faces use
    `OCCLUSION_COVERAGE_FLOOR`), then explicitly embed survivors with
    `_embed_aligned` (respecting `FACES_PREPROCESS` variants) and keep the
    existing small-face refinement. The legacy `embed` endpoint follows the
    same rule: a filtered face yields an empty embedding.
- `backend/faces/app/api.py`: `AnalyzedFace.occlusion: Optional[float] = None`
  (omitted when `None`), and `/faces/health` gains `occlusionMode`,
  `occlusionModel` (`version`, `sha256`) and `thresholds.occlusionCoverageFloor`
  / `thresholds.occlusionCoverageFloorSmall`. Update
  `docs/api-contracts/faces.yaml`.
- `config_fingerprint()` is intentionally unchanged: occlusion filtering never
  changes the embedding of a kept face; changing mode/thresholds does not
  invalidate the gallery. Enabling `filter` applies to new analyses; a full
  re-scan stays an explicit separate operation (same rollout rule as the
  tiny-face exclusion).

### D6: Calibration gates enablement

The calibration report records per size band (`< 96 px` and `>= 96 px`) the
clean-face FP rate, recall at coverage ≥ 0.50, coverage MAE, and the hard
negative outcomes, plus the model version/source/license/checksum. The selected
floors must come from that report and are recorded in
`docs/faces/occlusion-prefilter.md` before `filter` is enabled. The shipped
default remains `FACES_OCCLUSION_MODE=off`.

## Risks / Trade-offs

- **Domain mismatch between FaceOcc and our gallery** (occluders, crops, small
  faces, profiles) → evaluation-only synthetic ladder plus held-out own-gallery
  scoring, per-size-band calibration floors, clean-face FP gate; keep the
  filter default off and validate on the gallery before enabling.
- **False positives on accessories / profile / small faces** → explicit hard
  negatives in the calibration ladder, per-size-band calibration floors,
  clean-face FP gate.
- **License and provenance of the open-weights checkpoint** → weights are MIT
  with the upstream LICENSE/NOTICE attribution shipped; the training-data
  terms (FaceOcc dataset, third-party sources named in NOTICE) are recorded in
  the docs and no such data is distributed; the pinned source revision and
  checksums make the artifact reproducible.
- **Alignment detail** → scoring uses a 256×256 aligned crop from the original
  image rather than an upscaled 112×112 embedding crop; `score` and `filter`
  share one crop helper; parity with the checkpoint's preprocessing is covered
  by the export parity test.
- **Model latency / VRAM** → compact ResNet18 U-Net at 256×256 (~57 MB fp32);
  batch faces against `FACES_RECOGNITION_BATCH`; benchmark CPU/GPU; optional
  ONNX quantisation if needed (does not change the contract).
- **Switching the default `none` path to detect-only in `filter` mode** →
  recorded A/B shows `manual` numerics match `none`; mode `off` keeps the old
  path untouched; tests compare embeddings with mode off vs score/filter.
- **Artifact reproducibility** → pinned upstream revision, recorded
  SafeTensors and ONNX SHA-256, deterministic export script and parity check;
  export dependencies isolated outside runtime.
- **Failure mode** → missing/corrupt artifact fails fast at startup when mode is
  enabled; inference errors propagate as analysis errors rather than silently
  passing faces through.

## Migration Plan

1. Land the offline FaceOcc export tool and the evaluation-only synthetic
   generator, with the serving code defaulting `FACES_OCCLUSION_MODE=off` and
   the pinned ONNX artifact packaged; existing behavior and tests are unchanged.
2. Export and package `backend/faces/models/faceocc_v1.onnx`, record its
   version/source/license/checksums, and generate and review the occlusion
   ladder + gallery calibration report in `docs/faces/occlusion-prefilter.md`;
   select per-band floors.
3. Validate in staging with `FACES_OCCLUSION_MODE=score`, then `filter`; compare
   analyzed output and review borderline faces.
4. Enable `filter` in production by configuration; existing stored faces remain
   until an explicit re-scan (bump `facesScanVersion` in a separate change if a
   retroactive clean-up is wanted). Rollback is setting the mode back to `off`.

## Open Questions

- Whether to quantise the exported ONNX model to int8/fp16 for CPU deployments —
  a performance-only choice that can be made after benchmarking the unquantised
  artifact, without changing behavior or interfaces.
