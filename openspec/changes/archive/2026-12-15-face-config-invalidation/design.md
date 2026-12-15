# Design: face-config-invalidation

## Context

See proposal.md — Why. Today the recognition job skips already-analysed photos
via the `faces_scan_version` gate (`backend/core/internal/application/faces/manager.go`),
so a faces-service configuration change never reaches a fully-analysed gallery
without the manual `FACES_RECLUSTER_ALL` repair flag. The faces service owns all
calibrated settings and already exposes them through `GET /faces/health`
(`thresholds`, `preprocess`, `qualityGate`); core reads health and never keeps
copies (docs/agent/go-services.md §Face size criteria).

## Goals / Non-Goals

**Goals**
- One deterministic fingerprint over every embedding-affecting faces setting.
- Automatic gallery invalidation + re-analysis when the fingerprint changes.
- Fingerprint recorded only after a successful pass.
- Fail-safe: no fingerprint (old/unreachable service) → no invalidation.

**Non-Goals**
- No per-image fingerprinting (the gallery is invalidated as a whole; a partial
  re-embed would mix vector spaces anyway).
- No change to the clustering algorithm itself or to `FACES_RECLUSTER_ALL`
  semantics (it stays the manual repair lever).
- No webapp/UI changes.

## Decisions

### D1 — Fingerprint lives in the faces service, not core
The faces service already owns every setting that affects embeddings
(`MODEL_NAME_DEFAULT`, `PREPROCESS_*`, `TINY_FACE_PX`, `MIN_CLUSTERABLE_FACE_PX`,
`SMALL_FACE_WIDTH`, quality gate) and computes them from env at start. Core
would need a duplicate list to hash the same values — exactly the duplication
the health contract exists to avoid. So: faces computes
`configFingerprint = sha256(canonical JSON of the sorted setting pairs)` in
`app/config.py` (pure function of `FaceSettings`), exposed in health. Core never
interprets it, only compares strings.

Alternative considered: core hashes its own env copies — rejected (drift risk,
violates "faces owns every threshold").

### D2 — Which settings enter the fingerprint
Only embedding-affecting settings: `model_name`, `preprocess`,
`min_clusterable_face_px`, `quality_gate`, and the module constants that change
embeddings or roles (`TINY_FACE_PX`, `SMALL_FACE_WIDTH`, and the
`UPSCALE_*`/`QUALITY_*` constants are code constants — they change with code,
not env, so they are covered by the code review/release, not the fingerprint).
Batching/concurrency/provider knobs (`FACES_MAX_BATCH`, `FACES_GPU_IDS`,
`FACES_PROVIDERS`, …) do NOT change vectors and are excluded, so scaling a GPU
deployment never forces a full re-embed.

### D3 — Run metadata: single-row `face_runs` table
New domain model `FaceRun` (table `face_runs`): single row (fixed ID 1) with
`config_fingerprint`, `succeeded_at`, `updated_at`. GORM AutoMigrate registers
it in `database.go` and `testutil/testdb.go`. Single row chosen over a history
table: core only needs "the last successful pass", and the table is tiny.

Alternative considered: store the fingerprint in the existing app_settings
KV — rejected (that store is user-facing settings; mixing operational state
there complicates cleanup and semantics).

### D4 — Invalidation reuses the existing reset machinery
On fingerprint mismatch, the pass does what `reclusterAll` already does, plus
the scan-version reset:
1. `UPDATE image_files SET faces_scan_version = ''` — every image is
   re-analysed on this pass (the existing cursor gate then picks them up).
2. `resetGeneratedPeople()` — discard generated people (manual kept).
3. Delete generated `person_references` (exemplars of discarded people).
4. `detachTooSmallFaces()` + normal pass end (cluster, reconcile, covers).
After the pass finishes without error, upsert `face_runs` with the live
fingerprint. A pass that is stopped mid-way (`stopCh`) does NOT record the
fingerprint — it did not succeed.

The invalidation is applied at pass start (same place `reclusterAll` is
handled), so the existing one-pass machinery carries the work; no new loop.

### D5 — Missing fingerprint = no-op
If health returns no `configFingerprint` (older faces image) or the health call
fails, core keeps the stored fingerprint and behaves exactly as today. The
first successful pass after deploying this change records the fingerprint
without invalidating (no stored row yet → treat as "matching", record only).

## Risks / Trade-offs

- [Full re-embed is expensive on a 52k-face gallery] → It only happens when a
  setting that genuinely invalidates vectors changed; the operator controls it
  through env. Batching knobs excluded (D2) keep routine ops changes free.
- [Health call adds a dependency at pass start] → The job already talks to the
  faces service constantly; a failed health call degrades to today's behaviour
  (D5), never blocks or wipes.
- [Fingerprint computed from env at start] → A setting change requires the
  faces service restart to take effect anyway (settings are frozen at start),
  so start-time computation is consistent with the existing lifecycle.
- [Concurrent passes] → The manager is single-flight (`TryStart`), so the
  read-compare-record sequence cannot interleave.

## Migration Plan

1. Deploy faces first (additive `configFingerprint` in health).
2. Deploy core: first pass records the fingerprint, nothing invalidated.
3. Rollback: revert core — the `face_runs` row is simply ignored; revert faces —
   core sees no fingerprint and behaves as today (D5).

## Open Questions

None.