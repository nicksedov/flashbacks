# Proposal

## Why

The production face clustering splits faces of one identity across several
people. Measured on the live gallery (52 407 faces, 1 318 people, `graph-v2`,
`FACES_CLUSTER_NEIGHBOURS=16`): one girl (Василиса, person ids 12866, 12792,
12793, 12804, 12796, 12805, 12817, 12818, 12847, 12848, 12834) is labelled as
75 people even though her faces share one dominant cluster, and one man (Коля,
person ids 13127, 14082, 14083, 14085, 14087, 14096–14099, 14045, 13010) as 11.
The existing requirement "people holding one identity are reconciled into a
single person" (`face-recognition.people-reconciled`) is not met.

Offline replay of the exact production pipeline (`FaceEngine.cluster_graph`,
`graph-v2`) on the stored embeddings isolates two structural causes, neither a
calibration error:

1. **The candidate budget truncates the evidence.** At 16 neighbours per face
   in a 52k gallery, the medoid of Василиса's 2 325-face dominant cluster spends
   its candidate slots on near-duplicate/burst faces of one sub-identity, so it
   never names her satellites. The merge stage only inspects links touching the
   two medoids, so it cannot fire — the satellites stay separate people.
2. **The medoid gate is too narrow even when the evidence exists.** For the
   largest satellite (46 faces, mean raw cosine 0.585 to the main cluster)
   there are 252 candidate links and 21 mutual links at or above the 0.40
   support floor, yet the merge rejects the join because the medoid *pair*
   itself scores 0.44, below the 0.50 medoid floor.

Measured replay (same embeddings, same `graph-v2` code path, monkeypatched
merge evidence for the variant rows):

| Config | Василиса groups | Коля groups | unassigned | cross-person clusters |
|---|---|---|---|---|
| production: k=16, medoid merge 0.50/support 2 | 75 | 11 | 17 262 | 53 |
| k=32, medoid merge 0.50/support 2 | 16 | 4 | 13 424 | 58 |
| k=64, medoid merge 0.50/support 2 | 11 | 2 | 13 212 | 54 |
| k=64, max-link merge 0.40/support 2 | 7 | 2 | 13 070 | 49 |
| k=128, max-link merge 0.40/support 2 | 6 | 1 | 12 530 | 45 |

Raising the candidate budget is the dominant lever (75→11 with no code change);
relaxing the merge to use the strongest mutual cross-link evidence refines it
further (11→7) and *reduces* cross-person contamination (53→49).

## What Changes

- Raise the production candidate budget: `FACES_CLUSTER_NEIGHBOURS` from 16 to
  64 in `.roo/skills/deploy-production-backend/deploy/flashbacks-production.env`
  and `flashbacks-production.seed.env`. This is the dominant measured lever
  (Василиса 75→11 groups, Коля 11→2, unassigned 17 262→13 212) and needs no
  code change — the faces service already receives the neighbour list core
  builds from this setting.
- Widen the merge evidence in the faces service's `graph-v2` labelling: the
  merge stage SHALL key on the **strongest mutual cross-component link**
  clearing `CLUSTER_MERGE_SIMILARITY`, with the existing `CLUSTER_MERGE_SUPPORT`
  count and `CLUSTER_MERGE_SUPPORT_SIMILARITY` floor still required, instead of
  only on links that touch the two medoids. Measured at k=64 this refines
  Василиса 11→7 groups and reduces cross-person contamination (53→49 clusters).
  Component formation (`CLUSTER_MIN_SIMILARITY`), the one-way-link rejection,
  the gallery-share cap and the runner-up margin are unchanged.
- Expose the merge-evidence choice as a faces-service setting so the widened
  rule can be reverted to the medoid gate without a code change, and keep every
  similarity floor owned by the service (reported through `/faces/health`);
  no OpenAPI/MCP contract field changes and no change to the
  `/faces/cluster-graph` request/response shapes.
- Record the tuned-parameter decision in `docs/faces/clustering-calibration.md`
  per its "Rules for changing a shipped floor": the production-gallery replay
  numbers (the table above) and the LFW regression gate are recorded with the
  command, model pack and environment before the change ships.
- Re-run the production clustering pass after rollout so `people`/`faces`
  reflect the new labels (the recognition job reconciles existing people).

## Capabilities

### New Capabilities

- `face-clustering-identity-recall`: the graph-v2 labelling SHALL rejoin the
  satellites of one identity through the strongest mutual cross-component
  evidence — a bounded mutual-link count above the calibrated support floor,
  the runner-up margin respected, never a one-way link — and the candidate
  budget SHALL be large enough that a person's representative face can name
  those satellites. Covers the observed production failure (one identity split
  across dozens of people) and the regression gates that keep different people
  separate.

### Modified Capabilities

- `face-recognition`: the requirement "people holding one identity are
  reconciled into a single person" is strengthened from "a clustering pass
  completes" to "the clustering decision itself rejoins the satellites", with
  the measured production evidence recorded.

## Impact

- `backend/faces/app/engine.py` (`_merge_groups` evidence selection in the
  `graph-v2` path), `backend/faces/app/config.py` (merge-evidence variant
  setting), `backend/faces/app/api.py` (threshold/variant reporting in
  `/faces/health` only if the variant is exposed).
- `backend/faces/tests/` — new tests for the widened merge evidence and the
  threshold ordering guard (`test_threshold_ordering.py`), plus the
  production-gallery replay numbers recorded in
  `docs/faces/clustering-calibration.md`.
- `.roo/skills/deploy-production-backend/deploy/flashbacks-production.env` and
  `flashbacks-production.seed.env` — `FACES_CLUSTER_NEIGHBOURS=64`.
- No core Go changes: the merge decision stays inside the faces service, which
  already owns every similarity floor; the `/faces/cluster-graph` request and
  response shapes are unchanged. The candidate budget is already a core setting
  (`FACES_CLUSTER_NEIGHBOURS`), so raising it is configuration only.
- Performance: k=64 doubles the candidate payload versus k=32 (measured replay
  edge counts 1.53M → 2.91M, cluster pass ~18 s on CPU for the whole 52k
  gallery). The production `FACES_CLUSTER_TIMEOUT=10m` and the existing
  `neighbourBatch` paging absorb this; the HNSW index answers the wider kNN
  without a full scan.
- Deployment: production runs `FACES_CLUSTER_ALGO=graph-v2`; after the tuned
  values land, a production re-cluster pass must run to rewrite
  `people`/`faces` assignments.

## Non-goals

- No change to embedding computation, the model pack, preprocessing or the
  quality gate (those affect vectors and would force a full re-embedding).
- No change to `graph-v1`, DBSCAN clustering, person-reference assignment
  (`assignKnownPeople`) or the manual-catalog guarantees.
- No new OpenAPI/MCP fields; the merge-evidence variant is internal to the
  labelling decision the faces service already returns.
- No change to the size floors (`MIN_CLUSTERABLE_FACE_PX`, `SMALL_FACE_WIDTH`,
  `TINY_FACE_PX`) or the gallery-scale share cap.
- No re-architecture of the neighbour query: the candidate budget stays a
  per-seed kNN limit answered by the existing HNSW index.