# Occlusion pre-filter — calibration protocol and recorded results

This document holds the **model provenance, pre-registered calibration protocol
and decision gates** for the adopted open-weights occlusion model
(`face-occlusion` capability) and the results of every calibration run. The
gates below were written (change `face-occlusion-prefilter`, task 2.4) **before
the first calibration run** and are frozen for this change: recorded runs
evaluate exactly this protocol and change nothing about it. The shipped default
stays `FACES_OCCLUSION_MODE=off` until the gates below are met and the floors
are recorded in the Results section.

## Model provenance (frozen)

- **Model**: FaceOcc — a U-Net with a ResNet18 ImageNet-pretrained encoder that
  predicts a single-channel visible-face logit map (visible facial surface = 1,
  occluder/background = 0).
- **Source**: [`mertakin/FaceOcc`](https://huggingface.co/mertakin/FaceOcc)
  (FaceOcc v1.0.0), pinned revision recorded in `app/config.py`
  (`OCCLUSION_MODEL_SOURCE`).
- **License**: MIT (upstream FaceOcc, Yin & Chen; derivative modernisation by
  Mert Akın). The upstream `LICENSE` and `NOTICE.md` attribution ship with the
  service image. The training-data terms named in `NOTICE.md` (FaceOcc dataset,
  CelebAMask-HQ, 3DDFA_V2) are recorded here; **no third-party dataset or gallery
  image is distributed** — only the MIT-licensed weights.
- **Inference contract**: RGB 256×256 input, ImageNet mean/std normalisation,
  single-channel visible-face logits. Occlusion probability per pixel is
  `1 − sigmoid(logit)`; occlusion coverage is the mean occlusion probability
  inside the canonical face oval.
- **Artifact**: an ONNX export (`models/faceocc_v1.onnx`) produced offline by
  [`backend/faces/tools/export_occlusion_onnx.py`](../../backend/faces/tools/export_occlusion_onnx.py:1)
  from the pinned SafeTensors checkpoint, with the SafeTensors and ONNX SHA-256
  recorded in `app/config.py`. The export is verified numerically against the
  checkpoint before packaging. PyTorch/export dependencies stay out of the
  serving runtime.
  - SafeTensors SHA-256: `5d6d27a9cb221692425840a80eb4efc07e6245670b233e2eb618e83fd9b7caf6`
  - ONNX SHA-256 (`faceocc_v1.onnx`): `46e8af58a7e544d95e276f08bb696f5b6387a44fd9b2abdd88d9f1b7cec9fbba`
  - Attribution files shipped with the image: `models/FaceOcc-LICENSE`,
    `models/FaceOcc-NOTICE.md`.
- **No model training**: the model is adopted as-is; the procedural synthetic
  generator is **evaluation-only** (calibration ladder), never a training set.

Harness: [`backend/faces/tools/occlusion_calibration.py`](../../backend/faces/tools/occlusion_calibration.py:1)
(`synthetic`, `gallery`, `report`). Model contract:
[`backend/faces/app/occlusion.py`](../../backend/faces/app/occlusion.py:1).
Synthetic ladder (evaluation-only):
[`backend/faces/tools/occlusion_synth.py`](../../backend/faces/tools/occlusion_synth.py:1).

## Coverage definition (frozen)

- **Occlusion coverage** is the share of the **canonical face oval** — a fixed
  boolean ellipse over the 256×256 aligned canvas (`app/occlusion.py`,
  centre `(128, 150.9)`, semi-axes `(73.1, 105.1)`) — that the model predicts
  **not visible** (`1 − sigmoid(visible logit)`). Coverage is in `[0, 1]`.
- A face is **strongly occluded** when its coverage is **at least 0.50** of the
  canonical oval. This is the strong-occlusion threshold the filter floors are
  judged against.
- The adopted model is the pinned FaceOcc checkpoint exported to ONNX; only the
  ONNX artifact (with a recorded version, source, license and SHA-256) ships.

## Decision gates (frozen)

The calibration report (`tools/occlusion_calibration.py gallery`) records, **per
size band** — `small` (`< 96 px`, the weak-face boundary) and `full`
(`>= 96 px`) — on held-out own-gallery identities/photos:

| Gate | Metric | Target (must hold to enable `filter`) |
|---|---|---|
| G1 | Coverage MAE (synthetic ladder) | ≤ 0.15 |
| G2 | High-coverage recall at coverage ≥ 0.50 (full band) | ≥ 0.85 |
| G3 | High-coverage recall at coverage ≥ 0.50 (small band) | ≥ 0.70 |
| G4 | Clean-face false-positive rate (full band, `>= 96 px`) | ≤ 0.05 |
| G5 | Clean-face false-positive rate (small band, `< 96 px`) | ≤ 0.10 |
| G6 | Hard-negative FP contribution | reported; hard negatives (glasses, beards, hats, profiles, shadows, blur) are included in G4/G5 and the selected floors are judged against that rate |

### Hard-negative rules (frozen)

- Clean hard negatives — glasses, beards/moustaches, hats, headscarves,
  profiles, shadows, B&W/sepia, blur/low-res — are **never** dropped by the
  filter when they carry no occluder; they are part of the clean-face FP rate
  (G4/G5) and must stay below the band floors.
- Same-photo faces are never split across the evaluation sets; identities are
  held out whole.
- The selected per-band floors (`OCCLUSION_COVERAGE_FLOOR`,
  `OCCLUSION_SMALL_FACE_FLOOR`) must come from the recorded report below and
  are recorded here **before** `filter` is enabled.

## Recorded results

*(empty — populated by the first calibration run; see task 4.2)*

| Run | Date | Model version | SHA-256 | Band | Coverage MAE | Recall ≥ 0.50 | Clean-face FP | Hard-neg FP | Selected floor |
|---|---|---|---|---|---|---|---|---|---|
| — | — | — | — | — | — | — | — | — | — |

## Inference latency (recorded separately, task 4.3)

*(empty — populated by the latency benchmark on the target host)*

### Stage timings (`FACES_PROFILE_STAGES=on`)

The cross-image batch path logs per-request stage totals (decode, detect, crop
prep, occlusion, postprocess, recognition, refinement) at INFO when
`FACES_PROFILE_STAGES=on`. Record the production run here once the instrumented
build has run on the host; the measurements decide the follow-up model-level
optimizations (FP16/TensorRT export, smaller canvas).

| Run | Date | Host | Images | Faces | decode | detect | crop prep | occlusion | postprocess | recognition | refinement |
|---|---|---|---|---|---|---|---|---|---|---|---|
| — | — | — | — | — | — | — | — | — | — | — | — |
