# Proposal: face-config-invalidation

## Why

Stored face embeddings are only valid for the faces-service configuration that
produced them. Changing any embedding-affecting setting (`FACES_MODEL_NAME`,
`FACES_PREPROCESS`, size floors, quality gate) silently invalidates every vector
in the database: the recognition job keeps its already-analysed photos (the
`faces_scan_version` gate), so the gallery stays mixed between old and new
vectors until an operator notices and runs the manual one-off re-embedding.
The invalidation must be automatic and driven by recorded metadata of the last
successful recognition pass.

## What Changes

- The faces service derives a deterministic **config fingerprint** (SHA-256 over
  every embedding-affecting setting: model pack, preprocessing variant, size
  floors, quality gate) and exposes it in `GET /faces/health` as `configFingerprint`.
- Core records the fingerprint of the faces configuration that produced the last
  **successful** recognition pass in a new single-row `face_runs` metadata table.
- At the start of every pass, core compares the live fingerprint with the stored
  one; on mismatch it invalidates the gallery automatically: all images are
  re-analysed (faces_scan_version reset), generated people are rebuilt and
  generated exemplar references are cleared, while manual people and manual
  face assignments are preserved. After the pass completes successfully, the
  new fingerprint is recorded.
- A fingerprint that core cannot obtain (faces service unreachable or older than
  this change) never invalidates anything: the stored fingerprint is kept and
  the pass runs with normal behaviour.

## Capabilities

- **New Capabilities**: none — this extends existing behaviour.
- **Modified Capabilities**:
  - `face-recognition` — the recognition job records the configuration
    fingerprint of its successful runs and invalidates/re-analyses the gallery
    automatically when the faces service configuration changes.

## Impact

- `backend/faces/app/config.py`, `backend/faces/app/api.py` — fingerprint
  derivation and health reporting.
- `backend/core/internal/domain/faces.go` (or a new domain file) — `FaceRun`
  model; `backend/core/internal/infrastructure/database/database.go` and
  `internal/testutil/testdb.go` — AutoMigrate registration.
- `backend/core/internal/infrastructure/faces/client.go` — `configFingerprint`
  in the health payload.
- `backend/core/internal/application/faces/manager.go` — fingerprint comparison,
  invalidation and recording in the pass lifecycle.
- `docs/api-contracts/faces.yaml` — health payload contract.
- No breaking change: `configFingerprint` is additive in the health payload;
  the first deploy after this change records the fingerprint without
  invalidating the gallery (no stored fingerprint yet means "record only").