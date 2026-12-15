# Design

## Context

The faces service detects every face in an image and embeds all of them in one
pass (`FaceEngine.analyze` / `_describe_faces`). Faces below 64 px already get a
small-face refinement (upscaled crop, two-pass since the previous change), and
core enforces a 32 px clustering floor (`MIN_CLUSTERABLE_FACE_PX`). However,
faces ≤23 px still go through the full detect-embed pipeline and are returned to
core, where they are stored as detections with unreliable embeddings.

Measured on 52 407 production faces: only 79% of faces in the 20–23 px band
reach the recognition threshold against their own person (see
`docs/faces/verification-calibration.md`, size-criteria table). The user wants
these faces excluded entirely from the analysis result.

## Goals / Non-Goals

**Goals:**
- Exclude detections with smaller box side ≤23 px from `/faces/analyze` and
  `/faces/analyze-batch` responses before the response is built.
- Report the new floor in `/faces/health` as `tinyFacePx`.
- Keep the existing size floors (32 px clustering, 64 px weak) unchanged.

**Non-Goals:**
- Changing the clustering floor (32 px) or weak-face floor (64 px).
- Changing the fallback upscale pass added in the previous change.
- Modifying core's storage or matching logic — core simply never sees these
  faces anymore.
- Re-embedding or re-clustering existing gallery faces (the filter applies to
  new analysis passes only).

## Decisions

### D1: Filter at the engine level, not the API level

The filtering happens in `FaceEngine._describe_faces` and
`_describe_faces_variant`, right where detections are turned into descriptions.
This is the single point through which both `/faces/analyze` and
`/faces/analyze-batch` flow, so one change covers both endpoints.

**Alternative considered:** filter in the API handler (`app/api.py`). Rejected
because the batch endpoint calls the engine per image, and the engine already
owns the size-aware logic (small-face refinement, quality gate). Filtering in
the engine keeps the policy in one place.

### D2: Hard exclusion, not empty embedding

Faces ≤23 px are removed from the result list entirely, not returned with an
empty embedding. The user explicitly asked that these faces "not be sent to
recognition at all" — returning them with a placeholder would still occupy
storage in core and appear in face lists.

**Alternative considered:** return with `embedding: []`. Rejected because core
would still store the detection row, and the product would show tiny faces in
the People view.

### D3: Constant `TINY_FACE_PX = 23`, not configurable

The floor is a measured calibration constant (79% recognition failure at 20–23
px), not a tunable knob. It lives alongside `MIN_CLUSTERABLE_FACE_PX` and
`SMALL_FACE_WIDTH` in `config.py`. No environment variable is added — the
existing pattern for size floors is hardcoded constants reported via health.

### D4: Health reports `tinyFacePx`

Following the existing pattern (`minClusterableFacePx`, `weakFacePx`), the
thresholds object in `/faces/health` gains `tinyFacePx: 23`. Core does not
need to read it (it never sees these faces), but an operator can verify the
filtering policy from the health endpoint.

## Risks / Trade-offs

- **[Risk] Faces between 24 and 31 px still go through the full pipeline.**
  These faces are above the new 23 px floor but below the 32 px clustering
  floor. They are stored as detections but never clustered. This is unchanged
  behavior — the 23 px floor only removes the worst band.
- **[Risk] Existing gallery faces ≤23 px are not retroactively removed.** The
  filter applies to new analysis passes. Old detections stay in the database
  until a full re-scan or migration. This is acceptable because core already
  ignores them for clustering.
- **[Trade-off] One extra detector call is saved per tiny face.** The fallback
  upscale pass (previous change) no longer runs for faces ≤23 px, so the
  performance impact is neutral to slightly positive.