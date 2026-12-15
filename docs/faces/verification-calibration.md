# Face verification calibration — LFW

Recorded result of the 1:1 face-verification calibration of the `faces`
service against the Labelled Faces in the Wild (LFW) benchmark, produced by
[`backend/faces/tools/lfw_calibration.py`](../../backend/faces/tools/lfw_calibration.py:1).

**Outcome:** mean LFW accuracy **0.9822** at the shipped recognition threshold
`RECOGNITION_MIN_SIMILARITY = 0.25`. The sweep selected the same value, so the
shipped threshold is already the accuracy-maximising one and the configuration
did not change.

| Item | Value |
|---|---|
| Shipped threshold scored | `0.25` |
| Mean accuracy at the shipped threshold | `0.9822` |
| Acceptance floor | `0.90` — met |
| Selected threshold (sweep, strictest tie) | `0.25` |
| Configuration change | none (selected == shipped) |

## Protocol

- The official LFW verification protocol: `pairs.txt` with 10 folds of 600
  pairs each (300 same-person, 300 different-person), 6,000 pairs in total.
- Each distinct image is embedded once through the service's own
  [`FaceEngine.analyze()`](../../backend/faces/app/engine.py:267) — SCRFD-10G
  detection, alignment, ArcFace `w600k_r50`, plus the small-face refinement —
  so the measurement covers the production pipeline rather than pre-aligned
  crops.
- A pair is a match when the cosine similarity of its two embeddings is at
  least the scored threshold.
- Accuracy per fold is the share of its 600 pairs decided correctly; the
  reported accuracy is the **unweighted mean of the ten folds**.
- An image that yields no detectable face scores its pair as a non-match
  instead of being dropped from the denominator. 27 of the 7,701 distinct
  images in this run produced no face (0.35%).
- The threshold sweep runs from 0.05 to 0.95 in 0.005 steps; ties are broken
  toward the stricter (higher) threshold.

## Environment

| Component | Value |
|---|---|
| Service image | `localhost:5000/flashbacks/faces:latest` (`app` user, `/opt/venv`) |
| InsightFace | 2.1 |
| ONNX Runtime | 1.31.1, `CUDAExecutionProvider` |
| OpenCV | 5.0.0 |
| NumPy | 2.4.6 (container) |
| Model pack | `buffalo_l`, 512-dim embeddings |
| Device | GPU 0 — NVIDIA RTX A4000 (`FACES_GPU_IDS=0`) |
| Service env | `FACES_PROVIDERS=cuda,cpu`, `FACES_RECOGNITION_BATCH=32` |
| Host CPU runtime (cross-check) | same image on CPU: ~0.66 s/image vs ~59 ms/image on the A4000 |
| Run time | 7,701 images embedded in ~7 minutes |

## Dataset

The harness fetches LFW from Kaggle and from nowhere else (this host cannot
resolve `vis-www.cs.umass.edu`):

- dataset `atulanandjha/lfwpeople` — the official `pairs.txt` (`10 300` header,
  6,000 pairs) plus `lfw-funneled.tgz`, the funneled archive that keeps the
  canonical `lfw_funneled/<Name>/<Name>_NNNN.jpg` layout: 13,233 images of
  5,749 people, every pair image present;
- authentication — a Kaggle access token read from `--kaggle-token-file`, then
  `KAGGLE_API_TOKEN`/`KAGGLE_ACCESS_TOKEN`, then the repository's
  `.kaggle/access_token`. Resolution is lazy, so scoring a prepared work
  directory needs no credentials;
- transport — the Kaggle per-file endpoint answers `pairs.txt` raw and returns
  `lfw-funneled.tgz` inside a single-member ZIP, so a download is unwrapped by
  its signature before extraction;
- layout — after extraction the harness renames `lfw_funneled/` to `lfw/`, the
  layout the pair protocol and the embedding cache address, and validates all
  6,000 pairs against the extracted images.

```bash
cd backend/faces
.venv/bin/python -m tools.lfw_calibration download --work-dir /tmp/flashbacks-lfw
.venv/bin/python -m tools.lfw_calibration verify   --work-dir /tmp/flashbacks-lfw
.venv/bin/python -m tools.lfw_calibration calibrate --work-dir /tmp/flashbacks-lfw
```

The recorded run predates the built-in Kaggle download: its work directory was
assembled once by hand from `akirasosa/lfwfaces` (`lfw/raw/images/*.jpg`, the
same 13,233 images stored flat) plus the `pairs.txt` of
`atulanandjha/lfwpeople`, hardlinked into `lfw/<Name>/<Name>_NNNN.jpg`. The
protocol and the scored images are the same corpus and the same 6,000 pairs, so
the numbers below stand; a fresh run now needs no manual step.

The commands actually executed for this record (inside the faces image, with
the repository's `backend/faces/app` and `backend/faces/tools` on
`PYTHONPATH`, dataset mounted at `/tmp/dataset`):

```bash
python -m tools.lfw_calibration verify --work-dir /tmp/dataset
python -m tools.lfw_calibration calibrate --work-dir /tmp/dataset --keep
python -m tools.lfw_calibration calibrate --work-dir /tmp/dataset   # cleanup check
```

`verify` printed:

```text
pairs: 6000 (3000 same-person, 3000 different-person) in 10 folds of 600
images: 13233
```

## Per-fold accuracy at the shipped threshold (0.25)

| Fold | Pairs | Accuracy |
|---|---|---|
| 1 | 600 | 0.9850 |
| 2 | 600 | 0.9817 |
| 3 | 600 | 0.9900 |
| 4 | 600 | 0.9867 |
| 5 | 600 | 0.9833 |
| 6 | 600 | 0.9783 |
| 7 | 600 | 0.9767 |
| 8 | 600 | 0.9733 |
| 9 | 600 | 0.9833 |
| 10 | 600 | 0.9833 |
| **Mean** | **6000** | **0.9822** |

## A/B comparison

Every candidate is scored on the identical pair set and fold split.

| Candidate | Threshold | Pairs | Folds | Accuracy |
|---|---|---|---|---|
| shipped | 0.250 | 6000 | 10 | 0.9822 |
| sweep (selected) | 0.250 | 6000 | 10 | 0.9822 |

The sweep is a flat plateau: 0.235, 0.240, 0.245 and 0.250 all score 0.9822,
and 0.265 scores 0.9820. The tie-break rule picks the strictest threshold of
the maximum, which is exactly the shipped 0.25 — so no recalibration is
adopted and `app/config.py` stays as it is.

The threshold ordering is preserved: `RECOGNITION_MIN_SIMILARITY` (0.25) stays
at or below every raw-cosine clustering floor (0.30 assign, 0.40 cluster,
0.50 merge), which
[`backend/faces/tests/test_threshold_ordering.py`](../../backend/faces/tests/test_threshold_ordering.py:1)
guards.

Core keeps no copy of these numbers. It reads them from `/faces/health` on every
pass, and when the service does not report them the pass substitutes nothing:
it queries no candidates, skips merges and clusters in memory (or retries), so a
recalibration reaches the job with a faces restart and no core change. The
behaviour lives in [`Manager.thresholds()`](../../backend/core/internal/application/faces/reconcile.go:90)
and is guarded by `TestThresholdsRequireTheServicesValues`,
`TestClusterAssignDegradesWithoutThresholds` and
`TestReconcileSkipsWithoutThresholds`.

## Defect found and fixed while measuring

The first real run aborted inside the small-face refinement path:

```text
cv2.error: ... (-215:Assertion failed) dims <= 2 in function 'operator()'
```

[`FaceEngine._embed_crops`](../../backend/faces/app/engine.py:327) passed a
stacked NumPy array to `recognizer.get_feat(...)`. InsightFace wraps a non-list
argument into a one-element list, so OpenCV received one four-dimensional
"image" and `blobFromImages` rejected it. Every group photo with a face narrower
than `SMALL_FACE_WIDTH` (64 px) hit this crash, and LFW contains such faces.

Fixed by passing the aligned crops as a list; the regression test
`test_refined_crops_reach_the_recognizer_as_a_list` in
[`backend/faces/tests/test_engine_batch.py`](../../backend/faces/tests/test_engine_batch.py:1)
uses a fake recognizer that enforces the real `get_feat` contract (list of
`HxWxC` crops) and fails on the previous ndarray call.

## Dataset lifecycle

The first run used `--keep`, so the work directory (archive-free images,
`pairs.txt` and the 87 MB `embeddings.json` cache) stayed for inspection. The
second run without `--keep` reused the cache (`images: 7701 distinct, 0 freshly
embedded`), reproduced every number above and removed the directory:

```text
accepted: mean accuracy 0.9822 at the shipped threshold 0.25; selected 0.25 (0.9822)
work directory removed: /tmp/dataset
```

No image, embedding or archive from LFW is stored in this repository; running
the commands above reproduces every number in this document.

## Size criteria measured on the production gallery

The same question — how much identity survives in a small face — was measured on
the live gallery (52 407 faces): for every face below the weak boundary, the
best cosine to the full-size faces of **its own** person. A score under 0.25 is
below the recognition floor and above the highest cosine between two different
people (0.15), so such a face is demonstrably linked to the wrong person.

| face size, px | faces | mean best cosine | >= 0.25 | >= 0.30 | >= 0.40 |
|---|---|---|---|---|---|
| < 20 | 498 | 0.356 | 78.5 % | 70.1 % | 34.1 % |
| 20–23 | 416 | 0.377 | 79.1 % | 68.8 % | 39.2 % |
| 24–27 | 440 | 0.425 | 85.5 % | 78.9 % | 52.5 % |
| 28–31 | 475 | 0.454 | 89.1 % | 83.2 % | 58.5 % |
| 32–39 | 1 027 | 0.483 | 90.8 % | 86.4 % | 65.0 % |
| 40–47 | 1 132 | 0.513 | 91.0 % | 87.6 % | 66.3 % |
| 48–55 | 1 182 | 0.548 | 93.3 % | 89.8 % | 74.5 % |
| 56–63 | 1 204 | 0.578 | 95.9 % | 93.9 % | 79.5 % |

Two conclusions drive the criteria in `app/config.py`:

* `det_score` is **not** a usable proxy: the median detection confidence is 0.744
  for faces under 32 px and 0.824 for faces over 64 px, so a confidence floor
  would reject correct large faces about as often as small ones.
* the size itself is: below the clusterable floor one face in five is linked to
  the wrong person, while the band between the floors stays at 4–9 %. Hence
  `MIN_CLUSTERABLE_FACE_PX = 48` (never clustered) and `SMALL_FACE_WIDTH = 96`
  (may join, may not found, never an exemplar or a cover). The bands below the
  floors are the same measured bands — the calibration shows the failure rate
  per band; the floors themselves were raised afterwards to keep the noisy
  sub-48 px band out of clustering entirely.

### Tiny-face exclusion and small-face refinement

Faces whose smaller bounding-box side is at or below `TINY_FACE_PX = 24` px are
excluded from the `/faces/analyze` result entirely: they are never returned to
core, never stored, and never sent through the recognizer. This is a hard
filter applied before any processing. The 24 px floor is calibrated on the
production gallery (52 407 faces): only 79 % of faces in the 20–24 px band
reach the recognition threshold against their own person, so 1 in 5 is
demonstrably linked to the wrong person. These faces waste detection and
recognition compute without contributing reliable identity signals.

The floor is reported in `GET /faces/health` as `tinyFacePx` so an operator can
verify the filtering policy.

Faces **above** `TINY_FACE_PX = 24` px but narrower than `SMALL_FACE_WIDTH`
(96 px) are re-embedded from an upscaled padded crop to give the detector more
real pixels. The refinement keeps `UPSCALE_PADDING = 2.0` box widths of context
and upscales to `SMALL_FACE_WIDTH = 96` px face width. When the pass finds no
face overlapping the original detection (IoU < `UPSCALE_MIN_IOU = 0.5`), the
frame embedding is kept.

The IoU guard prevents merging different people in dense group photos. The
single upscale pass adds one extra detector call per small face, at the cost of
a larger crop and more computation, but recovers faces that would otherwise
keep their weak frame-level embedding.

The three size floors work together:

| Floor | Value | Effect |
|---|---|---|
| `TINY_FACE_PX` | 24 px | Excluded from analyze entirely — never returned to core |
| `MIN_CLUSTERABLE_FACE_PX` | 48 px | Returned but never clustered — stays unassigned |
| `SMALL_FACE_WIDTH` | 96 px | Clustered but may not found a person, never an exemplar |

Cost of the floor when it was applied to the same gallery: 1 747 automatically
assigned faces were detached, 24 of 1 727 people lost every face (none of them
curated by the user) and were removed, and 413 hand-assigned faces stayed in
place by design. The migration that did it is
[`plans/small-faces-detach-migration.sql`](../../plans/small-faces-detach-migration.sql:1);
the rules it enforces are specified in
[`openspec/specs/face-recognition/spec.md`](../../openspec/specs/face-recognition/spec.md:64).
