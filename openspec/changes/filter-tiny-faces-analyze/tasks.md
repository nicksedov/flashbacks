# Tasks

## 1. Configuration

- [x] 1.1 Add `TINY_FACE_PX = 23` constant to `backend/faces/app/config.py` with a docstring explaining the calibration basis (79% recognition failure at 20–23 px on 52k production faces). Verify by importing the constant in a Python shell.

## 2. Engine filtering

- [x] 2.1 In `backend/faces/app/engine.py`, filter out detections whose smaller bounding-box side is ≤ `TINY_FACE_PX` in both `_describe_faces` and `_describe_faces_variant` before building descriptions. Verify: a stub analysis returning a 20 px face produces an empty result from `analyze`.
- [x] 2.2 Add `tinyFacePx` to the `/faces/health` thresholds response in `backend/faces/app/api.py`. Verify: the health endpoint response contains `thresholds.tinyFacePx == 23`.

## 3. Tests

- [x] 3.1 Add unit tests in `backend/faces/tests/test_small_faces.py` covering: (a) a 20 px face is excluded from analyze, (b) a 23 px face is excluded, (c) a 24 px face is present. Run `cd backend/faces && .venv/bin/python -m pytest tests/ -xvs` and verify all pass.
- [x] 3.2 Update existing tests in `backend/faces/tests/test_embed.py` and `test_engine_batch.py` if any use face boxes ≤23 px that would now be filtered. Run the full test suite and verify 0 failures.

## 4. Documentation

- [x] 4.1 Update `docs/faces/verification-calibration.md` size-criteria section to describe the new 23 px hard exclusion and its relationship to the existing 32 px clustering floor and 64 px weak-face floor.

## Workflow follow-up

- Validate the change with `openspec validate --change filter-tiny-faces-analyze`.
- Run focused-spec evidence for the new scenarios after implementation.
- Archive the change after review.