# Proposal

## Why

Occluded faces — a hand, object, hair or another person covering a substantial
part of the face — still go through ArcFace recognition and are stored as
detections with unreliable embeddings. They waste recognition compute and
pollute the gallery with faces that cannot carry a reliable identity signal.
The current `quality` score is a weighted mix of sharpness, pose and detection
confidence and does not measure occlusion (synthetic occlusion probes left the
score at 0.91–0.95, sometimes higher than a clean face), and the detector
confidence alone cannot separate occluded from valid small or profile faces.

A suitable open-weights model already exists: **FaceOcc**
(`mertakin/FaceOcc`, MIT-licensed weights, U-Net with a ResNet18 encoder,
256×256 RGB input, ~57 MB checkpoint) predicts a visible-face mask and treats
occluders and background alike as non-visible. Packaged as a pinned ONNX export
with its version, source revision, license and checksum recorded, it provides
an explicit visible-area measure that can be calibrated on the gallery before
any face is filtered — no model training is involved.

## What Changes

- Adopt the open-weights **FaceOcc** (MIT) visible-face segmentation model as
  the occlusion model, exported offline to ONNX and pinned by version, source
  and SHA-256. The model consumes the aligned face crop at 256×256 RGB and
  predicts a visible-face probability map; occlusion coverage is the share of
  the canonical face oval that is **not** predicted visible.
- Define **strongly occluded** as coverage ≥ 0.50 of the canonical face oval;
  the effective coverage floor applied by the service is calibrated per
  face-size band on the gallery before the filter is enabled.
- Add an offline export and calibration tool that:
  - converts the pinned FaceOcc SafeTensors checkpoint to a fixed-256×256-input,
    dynamic-batch ONNX artifact and verifies numerical parity with the
    published checkpoint; export-only Python dependencies (PyTorch,
    `segmentation_models_pytorch`, `safetensors`) stay outside the runtime
    service image;
  - generates a deterministic, **evaluation-only** synthetic occlusion ladder
    over own-gallery aligned crops (procedural occluders, licensing-safe;
    clean hard negatives: glasses, beards, hats, profiles, shadows, blur);
  - evaluates coverage error, high-coverage recall and clean-face false-positive
    rate per face-size band, and produces a gallery calibration report with the
    model's recorded provenance.
- Extend the faces service with an occlusion selector
  `FACES_OCCLUSION_MODE=off|score|filter` (default `off`, never loads the
  model):
  - `score` computes and returns an optional `occlusion` coverage value for
    every analyzed face without dropping any face;
  - `filter` scores faces on the detection-only path before recognition and
    omits faces whose calibrated size-band coverage floor is met, so rejected
    faces never reach the recognizer and are never returned to core.
- `GET /faces/health` reports the occlusion mode, the model version and
  checksum, and the calibrated coverage thresholds; `POST /faces/analyze` and
  `POST /faces/analyze-batch` return the optional `occlusion` field on analyzed
  faces. The affected OpenAPI contract is `docs/api-contracts/faces.yaml`.
- Document the model source/license/provenance, inference contract, offline
  export protocol and recorded calibration in `docs/faces/occlusion-prefilter.md`.

## Capabilities

### New Capabilities

- `face-occlusion`: the adopted open-weights FaceOcc visible-face segmentation
  model contract — MIT provenance and pinned ONNX artifact, canonical aligned-
  face oval coverage, offline export parity, evaluation-only synthetic ladder
  and size-band calibration evidence.

### Modified Capabilities

- `face-analysis`: the analysis endpoints gain the off-by-default occlusion
  scoring and pre-filter behavior, the optional `occlusion` field on analyzed
  faces, and `/faces/health` reports occlusion mode, model identity and
  calibrated thresholds.

## Non-goals

- Blur and low-confidence pre-filters — separate follow-up; this change is
  scoped to occlusion only.
- Retroactive removal of already stored occluded faces; the filter applies to
  new analysis passes (existing `facesScanVersion` re-scan rules stay
  unchanged).
- Training or fine-tuning an occlusion model, building a training dataset, or
  shipping any training data or third-party dataset images; only the
  MIT-licensed model weights are packaged.
- Downloading model artifacts or auto-updating from a model hub at runtime.
- Changing embeddings, clustering thresholds, the quality score or core Go
  code; filtered faces simply never arrive at core.
- Persisting the occlusion score in core/DB; `score` mode exposes it on the
  faces API for calibration.
- Running PyTorch/export tooling inside the faces service container; the ONNX
  export runs as an offline developer/operator task.

## Impact

- `backend/faces/app/occlusion.py`: FaceOcc visible-face ONNX scorer with the
  checkpoint's 256×256 preprocessing contract, visible-probability
  post-processing, canonical oval coverage, artifact metadata and checksum
  validation.
- `backend/faces/app/config.py`: occlusion mode, model path/version/source/
  license/checksum, calibrated coverage floors.
- `backend/faces/app/engine.py`: lazy ONNX scorer session (per device),
  detection-only pre-recognition filter path, score attachment.
- `backend/faces/app/api.py`: optional `occlusion` field on analyzed faces and
  the health payload.
- `backend/faces/tools/`: offline ONNX export tool, evaluation-only synthetic
  occlusion generator and calibration harness; `backend/faces/requirements-export.txt`
  holds the offline export dependencies.
- `backend/faces/models/faceocc_v1.onnx` plus the FaceOcc MIT license/NOTICE
  attribution.
- `backend/faces/tests/`, `backend/faces/README.md`, `docs/api-contracts/faces.yaml`,
  `docs/faces/occlusion-prefilter.md`.
- No webapp, core, i18n or database changes; no new dependency in the serving
  runtime beyond the already-present `onnxruntime`/`cv2`/`numpy`.
