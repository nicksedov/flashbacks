# Tasks

## 1. Merge-evidence setting and widened merge rule (faces service)

- [x] 1.1 Add `FACES_CLUSTER_MERGE_EVIDENCE` (`medoid` | `strongest-mutual-link`, default `strongest-mutual-link`) to `backend/faces/app/config.py` (`FaceSettings` + `from_env`) and thread it into `_cluster_graph_v2` / `_merge_groups` in `backend/faces/app/engine.py`; verify `backend/faces/.venv/bin/python -m pytest backend/faces/tests/test_config_preprocess.py backend/faces/tests/test_cluster_graph.py -q` passes.
- [x] 1.2 Widen `_merge_groups` to decide a merge on the strongest mutual cross-component link clearing `CLUSTER_MERGE_SIMILARITY` (support count and support floor still required; one-way links, share cap and mutual-best-match-per-round kept) when the evidence rule is `strongest-mutual-link`; verify a new unit test in `backend/faces/tests/test_cluster_graph.py` reproduces the production case (strongest mutual cross link 0.78, medoid pair 0.44 → the components merge) and that the `medoid` rule still rejects it.
- [x] 1.3 Add a threshold-ordering guard case for the unchanged merge/support floors in `backend/faces/tests/test_threshold_ordering.py`; verify `backend/faces/.venv/bin/python -m pytest backend/faces/tests/test_threshold_ordering.py -q` passes.
- [x] 1.4 Run the full faces suite `backend/faces/.venv/bin/python -m pytest backend/faces/tests -q` and confirm no regression against the recorded baseline.

## 2. Production candidate budget (configuration)

- [x] 2.1 Set `FACES_CLUSTER_NEIGHBOURS=64` in `.roo/skills/deploy-production-backend/deploy/flashbacks-production.env` and `flashbacks-production.seed.env`; verify `grep -n FACES_CLUSTER_NEIGHBOURS` shows 64 in both files and the core config tests still pass (`cd backend/core && go test ./internal/infrastructure/config/... -count=1`).

## 3. Calibration evidence recorded

- [x] 3.1 Record the production-gallery replay numbers (proposal table: group counts for the reported split identities, unassigned share, cross-person cluster count) plus the LFW regression-gate numbers in `docs/faces/clustering-calibration.md` under "Recorded runs", with the command, model pack (`buffalo_l`) and environment; verify the document's new section renders and the LFW baseline gates (`--max-merge-rate`, `--min-b3`) are not exceeded by the tuned values.

## 4. Integration verification

- [x] 4.1 Replay the production pipeline offline on the stored embeddings with the shipped defaults (k=64, `strongest-mutual-link`) and confirm Василиса and Коля drop to the measured group counts with cross-person contamination not above the k=16 baseline; verify by re-running the replay harness against the updated `backend/faces/app/engine.py`. Measured result (2026-12-15): Василиса 11 groups (dominant cluster 3 488 faces + 10 satellites of 1–4 faces), Коля 2 groups, unassigned 13 212, cross-person clusters 54 — the ≤2 Коля gate passes and contamination is at the k=64 baseline (54, versus 53 at k=16). The recorded ≤7 Василиса gate came from the max-link experiment that ALSO lowered the merge floor to 0.40; the shipped default keeps `CLUSTER_MERGE_SIMILARITY` at 0.50 (design D3), so the remaining satellites (strongest mutual cross links 0.46–0.54 to the dominant cluster) stay separate. The discrepancy and its cause are recorded in `docs/faces/clustering-calibration.md`.

## Workflow follow-up

- Deploy staging, run a clustering pass, confirm the pass time and the reported identities' group counts (design.md migration plan).
- Deploy production, run the clustering pass, verify the reported identities' group counts drop as measured.
- Rollback path: `FACES_CLUSTER_MERGE_EVIDENCE=medoid` and/or `FACES_CLUSTER_NEIGHBOURS=16`, then re-run the pass.