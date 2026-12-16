# Tasks

## 1. Device affinity for occlusion scoring

- [x] 1.1 Route `_analyze_filter`, `_attach_occlusion` and `_embed_filter` through `_occlusion_for(worker)` instead of `ensure_occlusion_loaded()` so each device worker scores with its own pinned session; verify with a new test in `backend/faces/tests/test_occlusion_engine.py` that a non-primary worker's analysis uses that worker's scorer (injected per-worker fake) and that the primary shortcut still honors an injected `self._occlusion`, and that `cd backend/faces && .venv/bin/python -m pytest tests/test_occlusion_engine.py -q` passes.

## 2. Fair GPU scheduling

- [x] 2.1 Fill the free worker queue round-robin across devices (interleave device tokens instead of per-worker blocks) so concurrent requests land on different devices; verify with a new test in `backend/faces/tests/test_multi_gpu.py` that with two devices and `max_concurrency=2` the first two acquired tokens belong to different devices, and that a single-device deployment still yields one token per acquisition; run `cd backend/faces && .venv/bin/python -m pytest tests/test_multi_gpu.py tests/test_engine_providers.py -q`.

## 3. Vectorized occlusion postprocessing

- [x] 3.1 Replace the per-face loop in `OcclusionScorer.score_batch` with one vectorized reduction (`clipped[:, CANONICAL_FACE_OVAL].mean(axis=1)`), keeping `_coverage_from_map` as the single-map reference; verify with a test in `backend/faces/tests/test_occlusion_module.py` that batch and per-map coverage values agree within tolerance for a mixed batch, and run `cd backend/faces && .venv/bin/python -m pytest tests/test_occlusion_module.py -q`.

## 4. Cross-image batching in analyze-batch

- [x] 4.1 Add an engine method `analyze_batch_filter(images, worker)` implementing the three-phase flow (detect all images → one `score_batch` for all faces → embed survivors with the existing chunking), keeping decode errors contained per entry; verify with a new test in `backend/faces/tests/test_analyze_batch.py` that a filter-mode batch of images with faces produces exactly one occlusion `score_batch` call for all faces across images and that kept/dropped faces and embeddings match the per-image path, and run `cd backend/faces && .venv/bin/python -m pytest tests/test_analyze_batch.py tests/test_occlusion_engine.py -q`.
- [x] 4.2 Wire `/faces/analyze-batch` in `backend/faces/app/api.py` to call `analyze_batch_filter` when `occlusion_mode == "filter"` and keep the per-image loop for `off`/`score`; verify with a test in `backend/faces/tests/test_occlusion_api.py` that the batch response shape and per-entry error isolation are unchanged, and run `cd backend/faces && .venv/bin/python -m pytest tests/test_occlusion_api.py tests/test_analyze_batch.py -q`.

## 5. Bounded crop-prep prefetch

- [x] 5.1 Add a bounded (default 2 workers) prefetch pool inside the cross-image batch path that prepares occlusion/aligned crops for the next image while the current one is on the GPU; verify with a test in `backend/faces/tests/test_engine_batch.py` that results are identical with the pool enabled and disabled, and run `cd backend/faces && .venv/bin/python -m pytest tests/test_engine_batch.py tests/test_analyze_batch.py -q`.

## 6. Stage-timing instrumentation

- [x] 6.1 Add `FACES_PROFILE_STAGES` (default `off`, excluded from the embedding fingerprint) and `time.perf_counter()` stage totals (decode, detect, crop prep, occlusion, postprocess, recognition, refinement) logged per request in the cross-image batch path; verify with a test in `backend/faces/tests/test_config_preprocess.py` (or a new config test) that the flag parses and does not change `config_fingerprint`, and run `cd backend/faces && .venv/bin/python -m pytest tests/test_config_preprocess.py tests/test_config_occlusion.py -q`.

## 7. Full suite and documentation

- [x] 7.1 Run the full faces suite `cd backend/faces && .venv/bin/python -m pytest tests/ -q` with `FACES_OCCLUSION_MODE=off` and with `filter`, confirm zero failures; update `backend/faces/README.md` (scheduling/batching behavior and the `FACES_PROFILE_STAGES` knob) and `docs/agent/go-services.md` faces knob list, and record the production stage-timing measurement in `docs/faces/occlusion-prefilter.md` once the instrumented build runs on the host.

## Workflow follow-up

- Sync the delta spec into `openspec/specs/face-analysis/` and archive the change per `docs/agent/sdd-workflow.md` once implementation and checks are complete.
- Follow-up (separate change): model-level speedups (FP16/TensorRT export, smaller canvas) decided from the recorded stage timings.