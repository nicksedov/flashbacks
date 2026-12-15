# Tasks: face-config-invalidation

## 1. Faces service — config fingerprint

- [x] 1.1 Add a pure `config_fingerprint(settings)` function in `app/config.py` hashing the embedding-affecting settings (model_name, preprocess, min_clusterable_face_px, quality_gate); verify with a new pytest: same settings → same digest, different model_name/preprocess/floors → different digest.
- [x] 1.2 Expose `configFingerprint` in `GET /faces/health`; verify with the existing health test extended with a non-empty fingerprint assertion (`.venv/bin/python -m pytest tests/`).

## 2. Core — run metadata store

- [x] 2.1 Add the `FaceRun` domain model (single row: config fingerprint, succeeded_at, updated_at) and register it in AutoMigrate (`database.go`, `testutil/testdb.go`); verify with `go build ./...` and a domain schema test mirroring the existing migration-contract tests.
- [x] 2.2 Add `configFingerprint` to the faces client `Health` struct; verify with `go vet ./...` and the client contract test if present.

## 3. Core — invalidation and recording in the pass lifecycle

- [x] 3.1 At pass start, read the stored fingerprint, compare it with the live health fingerprint, and on mismatch apply the invalidation (reset `faces_scan_version`, `resetGeneratedPeople`, delete generated person_references); verify with a manager unit test: seeded gallery + changed fingerprint → all images re-analysed, generated people rebuilt.
- [x] 3.2 Keep incremental behaviour when the fingerprint matches or is missing; verify with manager unit tests for both cases (no invalidation, stored fingerprint untouched).
- [x] 3.3 Record the live fingerprint only after a pass completes without error; verify with a manager unit test: successful pass stores the fingerprint, failed/stopped pass keeps the previous one.
- [x] 3.4 Run the full core suite: `cd backend/core && go test ./internal/application/... -count=1` and `go vet ./...`.

## 4. Contracts and docs

- [x] 4.1 Update `docs/api-contracts/faces.yaml` with the `configFingerprint` health field; verify the contract file parses and matches the served payload shape.
- [x] 4.2 Update `backend/faces/README.md` (env/health docs) and `backend/core/README.md` (recognition job behaviour) where the fingerprint/invalidation is relevant.

## Workflow follow-up

- Run `openspec validate face-config-invalidation`.
- Execute the focused-spec evidence for every scenario bound in the delta spec.
- Sync the delta into `openspec/specs/face-recognition/spec.md` and archive the change.