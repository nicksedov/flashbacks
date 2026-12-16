# Design

## Context

The faces service (`backend/faces`) runs the occlusion prefilter (`FACES_OCCLUSION_MODE=filter`) on every batch analysis request. Production has two CUDA GPUs (`FACES_GPU_IDS=0,1`), and core sends `FACES_BATCH_CONCURRENCY=2` concurrent requests of `FACES_BATCH_SIZE=16` images each. See [proposal.md](proposal.md) for the full motivation.

Current bottlenecks (from code inspection and a CPU-side benchmark of the packaged artifact):

1. **Device affinity bug**: `_occlusion_for(worker)` ([`engine.py`](../../../backend/faces/app/engine.py:383)) builds a per-device scorer but is never called. Every occlusion path calls `ensure_occlusion_loaded()`, which always returns the primary device's session. All occlusion inference runs on GPU 0's session even when the analysis runs on worker 1.
2. **Unfair device queue**: `_ensure_workers()` fills the free queue per worker sequentially (`[w0, w0, w1, w1]` with `FACES_MAX_CONCURRENCY=2`). Both concurrent core requests pop GPU 0 tokens; GPU 1 idles.
3. **Per-image serialization**: `analyze_batch` ([`api.py`](../../../backend/faces/app/api.py:288)) runs `engine.analyze()` once per image. Each image holds a device slot for the whole detect → occlude → embed chain. The occlusion model is invoked once per image with a tiny batch (often 1–3 faces), while `FACES_RECOGNITION_BATCH` only helps within one photo.
4. **CPU work on the critical path**: crop alignment, `preprocess_batch` (Python per-crop loop), and the per-face Python loop in `_coverage_from_map` all run while the GPU waits.
5. **Unmeasured GPU cost**: the calibration latency task ([`tasks.md`](../../../openspec/changes/face-occlusion-prefilter/tasks.md:29)) is still open; stage timings on the GPU host are unknown.

Constraints:

- The observable filter semantics must not change: the same faces are dropped, the same embeddings are returned. The occlusion model artifact, checksum validation, and coverage math are frozen by the `face-occlusion` capability.
- No new runtime dependencies; no ONNX re-export in this change.
- The faces service reads its configuration from the process environment; the seed job does not push faces settings into the registry.

## Goals / Non-Goals

**Goals:**

- Use every configured GPU for occlusion inference (device affinity + fair scheduling).
- Reduce GPU submission count in batch requests (cross-image occlusion batching).
- Overlap CPU crop preparation with GPU inference where it is safe to do so.
- Vectorize the coverage postprocessing to remove the per-face Python loop.
- Add stage-timing instrumentation so future optimization (FP16, TensorRT, smaller canvas) is decided on measurements.

**Non-Goals:**

- Changing the occlusion model, its input contract, or the coverage floors.
- Re-exporting the ONNX artifact (FP16/TensorRT) — follow-up after profiling.
- Changing core Go code, the OpenAPI contract, or the webapp.
- Multi-process serving (one uvicorn worker per GPU) — heavier refactor, deferred.

## Decisions

### D1: Device-affine occlusion via `_occlusion_for(worker)`

Route every occlusion path through `_occlusion_for(worker)` instead of `ensure_occlusion_loaded()`:

- `_analyze_filter(img, worker)` → `scorer = self._occlusion_for(worker)`
- `_attach_occlusion(img, worker, descriptions)` → same
- `_embed_filter(img, worker, box)` → same

`_load_occlusion` already builds a scorer with `worker.selection` providers and `worker.selection.device_id`, so each device gets its own ONNX session pinned to its card. The primary-device shortcut in `_occlusion_for` (delegating to `ensure_occlusion_loaded`) is kept so tests that inject `self._occlusion` keep working.

*Alternative considered*: one shared session with `device_id` passed per call — rejected; ONNX Runtime sessions bind the device at creation, and per-device sessions are what the detection/recognition path already does.

### D2: Round-robin device tokens

Fill the free queue interleaved: for each concurrency slot, put one token per device in order, cycling devices. With `FACES_GPU_IDS=0,1` and `FACES_MAX_CONCURRENCY=2` the queue becomes `[w0, w1, w0, w1]` instead of `[w0, w0, w1, w1]`. A single-device deployment is unchanged.

*Alternative considered*: per-device sub-queues with a scheduler — more complex, and the queue-based pool already matches how core dispatches concurrent requests. Round-robin ordering is the minimal fix.

### D3: Cross-image batching inside `analyze_batch`

Restructure the batch endpoint for `filter` mode into three phases per request:

1. **Detect** each image (decode + detection-only session), collecting `(image_index, face)` pairs; decode errors stay contained per entry.
2. **Score** all collected faces in ONE `score_batch()` call on the request's device worker.
3. **Embed** the survivors: group crops by image, run the existing `_embed_aligned` chunking, and attach embeddings per entry.

The per-image loop is kept for `off`/`score` modes (no behavior change there). The restructure lives in the engine as a new `analyze_batch_filter(images, worker)` method; `api.py` calls it when `occlusion_mode == "filter"`, keeping the response contract identical.

*Why one device worker per request*: the batch already holds one device slot via `batch_semaphore`; splitting a request across devices would change the semaphore accounting and is out of scope. Cross-image batching still helps because the faces of 16 images go through the occlusion model in one submission instead of up to 16.

*Alternative considered*: full pipelining across requests — deferred; the request-level batching is the dominant win and keeps failure isolation simple.

### D4: Bounded prefetch for crop preparation

While the GPU runs the occlusion/recognition forward pass for image i, a small worker pool prepares crops for image i+1 (alignment + resize to the model canvas). The pool is bounded (default 2 workers) and only used inside the cross-image batch path, so memory stays bounded and single-image behavior is unchanged. If the measurement spike shows CPU prep is not the bottleneck, this decision can be dropped without touching the specs.

### D5: Vectorized coverage postprocessing

Replace the per-face loop in `OcclusionScorer.score_batch` with one vectorized reduction:

```python
clipped = np.clip(occlusion, 0.0, 1.0)          # (N, 256, 256)
scores = clipped[:, CANONICAL_FACE_OVAL].mean(axis=1)
```

`CANONICAL_FACE_OVAL` is a fixed boolean mask, so the advanced-indexing selection is one numpy operation. The result is numerically identical to the per-map mean (same mask, same sum/total). `_coverage_from_map` stays as the single-map reference used by tests.

*Alternative considered*: appending sigmoid+mean nodes to the ONNX graph — faster (no map readback) but requires a new artifact checksum and calibration re-run; that is the FP16/TensorRT follow-up, not this change.

### D6: Stage-timing instrumentation (measurement spike)

Add lightweight `time.perf_counter()` instrumentation behind a `FACES_PROFILE_STAGES=on` env flag (default off) around the phases in the cross-image batch path: decode, detect, crop prep, occlusion run, postprocess, recognition, refinement. Log per-request stage totals at INFO. This closes the open calibration-latency task for the GPU host and gives the data to decide the follow-up model-level optimizations. No output changes; the flag is excluded from the embedding fingerprint (throughput-only knob, like the batching knobs).

## Risks / Trade-offs

- [Cross-image batching changes the occlusion batch size, and ONNX Runtime GPU kernels are not perfectly linear in batch size] → The filter decision is per-face and threshold-based; batch size does not change a face's coverage value beyond float noise. A parity test asserts batch-vs-individual results match within tolerance.
- [Round-robin tokens can hand a request a busy device when one card is slower] → Tokens are released when the request finishes; the queue blocks rather than duplicating work, which is the same trade-off the current pool makes.
- [Prefetch threads add GIL contention] → The pool is bounded and only active inside the batch path; if profiling shows no win, D4 is dropped.
- [Vectorized reduction changes float summation order vs the per-map loop] → Values stay within the existing test tolerances; the spec scenario pins equality of the coverage computation.
- [Instrumentation overhead] → `perf_counter` calls are nanosecond-scale; the flag defaults off so production pays nothing unless enabled.

## Migration Plan

1. Land the changes behind no new required configuration; behavior is identical with one GPU or with `FACES_OCCLUSION_MODE=off`.
2. Deploy the faces image; run a batch pass with `FACES_PROFILE_STAGES=on` on the production host and record stage timings (closes the open latency task in the occlusion change).
3. Rollback is a redeploy of the previous faces image; no data, config, or contract migration is involved.

## Open Questions

- Whether the production host's FaceOcc inference is fully on CUDA or partially falls back to CPU (ORT node-assignment profile) — answered by the D6 instrumentation on the host; does not change this change's approach.
- Whether FP16/TensorRT or a smaller canvas gives the next speedup — decided by the D6 measurements, out of scope here.