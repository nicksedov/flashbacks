# Proposal

## Why

Faces in the 20–23 px size band (measured on 52 407 production gallery faces) have a recognition failure rate of 21% — only 79% bind to their own person above the `RECOGNITION_MIN_SIMILARITY = 0.25` threshold. These faces waste detection and recognition compute without contributing reliable identity signals: their embeddings drift far enough that 1 in 5 is demonstrably linked to the wrong person.

The production gallery already enforces a 32 px clustering floor (`MIN_CLUSTERABLE_FACE_PX`), but faces between 23 and 32 px still go through the full detect-embed pipeline and are stored as detections. The user wants faces ≤23 px to be excluded entirely from the `/faces/analyze` result so core never sees them — they should not occupy storage, appear in face lists, or participate in any downstream matching.

## What Changes

- The faces service SHALL exclude detections whose smaller bounding-box side is ≤23 px from the `/faces/analyze` and `/faces/analyze-batch` responses. These faces SHALL NOT be returned to core at all — they are filtered before the response is built, not merely marked.
- A new configuration constant `TINY_FACE_PX = 23` SHALL be added to `backend/faces/app/config.py` and documented alongside the existing size floors.
- The `/faces/health` endpoint SHALL report the new floor as `tinyFacePx` so core can verify the service's filtering policy.
- Existing tests SHALL be updated to cover the new filtering behavior; the fallback upscale pass added in the previous change continues to serve faces >23 px.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `face-analysis`: The `/faces/analyze` and `/faces/analyze-batch` response contract changes — detections ≤23 px are excluded rather than returned. The `face-analysis` capability owns the batch and single-image analysis endpoints, so the filtering requirement belongs here.

## Impact

- **faces service** (`backend/faces/app/engine.py`, `backend/faces/app/config.py`): filtering logic in `_describe_faces` and `_describe_faces_variant`; new constant.
- **faces API contract** (`docs/api-contracts/faces.yaml`): response description updated to note that tiny faces are omitted.
- **core service** (`backend/core/internal/application/faces/`): no code change expected — core already ignores faces below its own floors; the service-side filter simply prevents them from arriving.
- **tests** (`backend/faces/tests/`): new test cases for the 23 px boundary; existing small-face tests updated.
- **documentation** (`docs/faces/verification-calibration.md`): the size-criteria section updated to describe the new hard exclusion.