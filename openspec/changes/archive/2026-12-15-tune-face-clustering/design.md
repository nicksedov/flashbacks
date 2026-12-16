# Design

## Context

See proposal.md — Why for the measured production failure and the replay
evidence. The current state that shapes the approach:

- The faces service (`backend/faces`) owns every similarity floor as module
  constants in `app/config.py`; core reads them from `/faces/health` and applies
  none of its own.
- The candidate graph is built by core (`internal/application/faces/manager.go`
  `candidateMap`) from `FACES_CLUSTER_NEIGHBOURS` (default and production
  value 16) nearest neighbours per face, queried through the HNSW index in
  `internal/infrastructure/database/face_neighbours.go`. Core posts the links to
  `/faces/cluster-graph`; the service decides labels.
- The `graph-v2` labelling (`app/engine.py` `_cluster_graph_v2`) builds
  components from mutual CSLS-corrected links, re-splits groups over the
  gallery-share cap, then merges with `_merge_groups`: a pair merges when the
  **medoid** similarity clears `CLUSTER_MERGE_SIMILARITY` (0.50) and at least
  `CLUSTER_MERGE_SUPPORT` (2) mutual cross links clear
  `CLUSTER_MERGE_SUPPORT_SIMILARITY` (0.40). The medoid score is the strongest
  link touching either group's medoid — which is why a person's satellites are
  never named when the medoid pair itself is weak.
- The replay evidence (proposal table) shows k=16 truncates the evidence and
  the medoid gate is too narrow; k=64 plus a strongest-mutual-link merge
  rejoins the reported identities.

## Goals / Non-Goals

**Goals:**

- Rejoin the satellites of one identity on the production gallery (the two
  reported people) with the smallest, most revertible change.
- Keep the faces service the single owner of every similarity floor; keep the
  `/faces/cluster-graph` request/response contract and the OpenAPI/MCP contracts
  unchanged.
- Keep a one-line revert for the widened merge evidence.
- Record the calibration evidence per `docs/faces/clustering-calibration.md`
  rules (production replay + LFW gate) before shipping.

**Non-Goals:**

- No change to embeddings, model pack, preprocessing, quality gate, size floors,
  `graph-v1`, DBSCAN, person-reference assignment or the manual-catalog rules.
- No new persisted state, no schema migration, no re-embedding.
- No change to how core pages the kNN query (`neighbourBatch`) or the HNSW
  index configuration.

## Decisions

### D1 — Raise the candidate budget to 64 (configuration, dominant lever)

`FACES_CLUSTER_NEIGHBOURS` 16 → 64 in both production env files. The dominant
measured effect on the reported failure (Василиса 75→11, Коля 11→2 with the
existing code). Chosen over 128 because 128 doubles the payload again
(5.4M edges, ~327 MB JSON) for a marginal refinement (11→6) that the merge
change already covers; 64 keeps the cluster pass at ~18 s CPU for 52k faces and
the payload at ~174 MB, well inside the 10-minute pass budget.

Alternatives considered:
- Keep 16 and only widen the merge rule: insufficient — the evidence the
  satellites need is not in the candidate lists at all (measured: the dominant
  cluster's medoid names 0 satellite faces at k=16).
- Raise the gallery-share cap or split floors instead: does not address the
  truncation or the medoid gate.

### D2 — Widen the merge evidence to the strongest mutual cross-component link

In `_merge_groups`, a candidate merge is decided by the **strongest mutual
cross-component link** clearing `CLUSTER_MERGE_SIMILARITY` (with the existing
support count and support floor still required), instead of only links touching
the two medoids. Rationale: the medoid is one face; a person photographed
mostly in one sub-session has a medoid that cannot name the satellites, while
the strongest mutual link between the two components is exactly the
"these are one person" evidence the merge stage is meant to weigh. The
one-way-link rejection, mutual-only support counting, the gallery-share cap and
the mutual-best-match-one-partner-per-round discipline are all kept, so a
lookalike bridge still cannot chain components.

Measured at k=64: Василиса 11→7 groups, Коля unchanged at 2, cross-person
clusters 54→49 (contamination goes **down**, not up).

Alternatives considered:
- Add a separate post-merge recall stage: rejected — it duplicates the merge
  stage's evidence bookkeeping and adds a second labelling pass to maintain;
  widening the existing evidence selection achieves the same rejoin with a
  smaller diff and one code path.
- Keep the medoid gate as the only rule and only raise k: leaves 4 of Василиса's
  groups and the medoid-pair weakness (0.44 < 0.50) in place.

### D3 — Make the merge-evidence rule a revertible setting, defaults unchanged

Add a faces-service setting (`FACES_CLUSTER_MERGE_EVIDENCE`, values
`medoid` | `strongest-mutual-link`, default `strongest-mutual-link`) wired
through `FaceSettings.from_env` and used by `_cluster_graph_v2` /
`_merge_groups`. The shipped default is the new rule; setting the value back to
`medoid` restores today's behaviour without a code change. The new floors
(`CLUSTER_MERGE_SIMILARITY` stays 0.50, support count 2, support floor 0.40)
are unchanged constants, so the threshold ordering
`RECOGNITION_MIN_SIMILARITY <= every raw-cosine floor` is preserved and the
ordering guard keeps passing.

Alternatives considered:
- Hard-code the widened rule: rejected — no one-line rollback if the widened
  evidence merges two lookalikes on a future gallery.

### D4 — Keep core untouched; the budget is already a core setting

No Go changes: `FACES_CLUSTER_NEIGHBOURS` already flows from config
(`internal/infrastructure/config/config.go`) into the manager and the kNN
query, and the faces service already receives the neighbour list. The
`/faces/cluster-graph` request/response shapes and the `/faces/health`
threshold payload are unchanged (the merge-evidence setting is a service
internal; it is not a similarity floor core applies). No Wire DI change, so no
`wire_gen.go` regeneration.

### D5 — Calibration evidence recorded before shipping

Per `docs/faces/clustering-calibration.md` "Rules for changing a shipped
floor": the production-gallery replay numbers (proposal table) and the LFW
regression gate (merge rate, identity merges, B-cubed F1 via
`tools.lfw_clustering score/sweep`) are recorded in the document with the
command, model pack (`buffalo_l`) and environment, and the change must not
regress the recorded LFW baseline.

## Risks / Trade-offs

- [Widened merge evidence glues two lookalikes on a future gallery] → the
  one-way-link rejection, mutual-only support, support count and floor, the
  gallery-share cap and the mutual-best-match-per-round discipline are all
  kept; the setting reverts to the medoid gate in one line; LFW merge count is
  a recorded gate.
- [k=64 doubles the candidate payload and pass time] → measured ~18 s CPU for
  52k faces at k=64 versus ~14 s at k=32, far inside the 10-minute
  `FACES_CLUSTER_TIMEOUT`; the HNSW index answers the wider kNN without a full
  scan; staging is redeployed first to confirm the pass time on the GPU host.
- [More faces assigned means fewer unassigned, which could surface previously
  hidden wrong assignments] → unassigned drops 17 262→13 212 but cross-person
  contamination drops 53→49, so the net is fewer wrong links; the production
  re-cluster pass is reviewed against the reported identities before rollout.
- [The reported identities are children/adults with high intra-person variance;
  a stricter gallery could regress] → the change is configuration-revertible and
  the replay numbers are recorded; a future gallery re-runs the same replay
  tooling before any further floor change.

## Migration Plan

1. Land the faces-service change (merge evidence + setting) and the production
   env change (`FACES_CLUSTER_NEIGHBOURS=64`) on the feature branch.
2. Deploy staging, run a clustering pass, confirm the pass time and the
   reported identities' group counts on the staging gallery.
3. Deploy production, run the clustering pass (`FACES_RECLUSTER_ALL=false`
   incremental is sufficient — the reconciliation merges existing people), and
   verify Василиса/Коля group counts drop as measured.
4. Rollback: set `FACES_CLUSTER_MERGE_EVIDENCE=medoid` and/or
   `FACES_CLUSTER_NEIGHBOURS=16` in the production env and re-run the pass;
   labels return to the previous behaviour with no code revert.

## Open Questions

None that change the specs or the task breakdown. The exact production
`FACES_CLUSTER_MERGE_EVIDENCE` default and the final `FACES_CLUSTER_NEIGHBOURS`
value are confirmed by the staging pass in the migration plan.