# Proposal

## Why

The occlusion prefilter (`FACES_OCCLUSION_MODE=filter`) is currently the bottleneck during batch recognition passes. Two production GPUs are configured (`FACES_GPU_IDS=0,1`), but the faces service funnels all occlusion inference through the primary device's session and processes images sequentially within each batch request. The GPU idles while CPU-side crop preparation, preprocessing, and postprocessing run on the critical path. This change fixes device affinity, enables fair GPU scheduling, and batches occlusion scoring across images to reduce per-image GPU serialization.

## What Changes

- **Device affinity for occlusion scoring**: The `_occlusion_for(worker)` method exists but is never called; all paths (`_analyze_filter`, `_attach_occlusion`, `_embed_filter`) call `ensure_occlusion_loaded()` which always returns the primary device's scorer. Fix: use `_occlusion_for(worker)` so each device uses its own occlusion session.
- **Fair GPU scheduling**: The free worker queue is filled per-device sequentially (`[w0, w0, w1, w1]`), causing both concurrent requests from core to pop GPU 0 tokens while GPU 1 sits idle. Fix: enqueue tokens round-robin (`[w0, w1, w0, w1]`) so concurrent requests land on different devices.
- **Cross-image batching**: `/faces/analyze-batch` currently runs `engine.analyze()` once per image, holding a device slot for the entire detect → occlude → embed chain. Fix: run detection per image, collect all faces, then make ONE occlusion `score_batch()` call for all faces in the request, then embed survivors in one recognition pass.
- **Overlap CPU prep with GPU**: Add a bounded prefetch queue so crop preparation for image i+1 runs while the GPU processes image i.
- **Vectorize postprocessing**: Replace the per-face Python loop in `_coverage_from_map` with a vectorized numpy reduction over the canonical oval mask.
- **Profiling spike**: Before committing to model-level changes (FP16, TensorRT, smaller canvas), add stage-timing instrumentation to measure where time actually goes on the GPU host.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `face-analysis`: The batch analysis endpoint gains cross-image occlusion batching and device-affinity fixes. The observable behavior (which faces are dropped, which embeddings are returned) is unchanged; only throughput and device utilization improve.

## Non-goals

- Changing the occlusion model, thresholds, or filter semantics.
- Re-exporting the ONNX artifact (FP16/TensorRT) — that is a follow-up after profiling.
- Changing core Go code or the OpenAPI contract.
- Retroactive re-scanning of already-filtered faces.
- Adding new dependencies.

## Impact

- `backend/faces/app/engine.py`: device-affinity fix in occlusion paths, round-robin worker queue, cross-image batching in `analyze_batch`, prefetch overlap.
- `backend/faces/app/occlusion.py`: vectorized postprocessing.
- `backend/faces/tests/`: updated/added tests for batching and scheduling behavior.
- No API contract change, no webapp change, no core change.