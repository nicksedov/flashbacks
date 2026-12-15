"""Calibration invariants between verification and clustering thresholds.

The recognition floor and the clustering floors are all raw cosine similarities
over the same ArcFace embeddings, so their order matters: a clustering floor
below the recognition floor would let a pair count as the same person for
verification and not for clustering. The LFW calibration may raise
``RECOGNITION_MIN_SIMILARITY`` only up to the lowest clustering floor.

``CLUSTER_CORE_SIMILARITY`` is deliberately absent: ``graph-v2`` compares
hub-corrected (CSLS) scores, where a pair sitting at its neighbourhood mean
scores 0, so that constant lives on a different scale and cannot be ordered
against a raw cosine.
"""

from __future__ import annotations

from app.config import (
    CLUSTER_ASSIGN_SIMILARITY,
    CLUSTER_MERGE_SIMILARITY,
    CLUSTER_MERGE_SUPPORT_SIMILARITY,
    CLUSTER_MIN_SIMILARITY,
    RECOGNITION_MIN_SIMILARITY,
)

#: Raw-cosine clustering floors, aligned with ``cluster-graph`` behaviour.
CLUSTERING_FLOORS: dict[str, float] = {
    "CLUSTER_MIN_SIMILARITY": CLUSTER_MIN_SIMILARITY,
    "CLUSTER_ASSIGN_SIMILARITY": CLUSTER_ASSIGN_SIMILARITY,
    "CLUSTER_MERGE_SIMILARITY": CLUSTER_MERGE_SIMILARITY,
    "CLUSTER_MERGE_SUPPORT_SIMILARITY": CLUSTER_MERGE_SUPPORT_SIMILARITY,
}


def test_no_clustering_floor_sits_below_the_recognition_threshold() -> None:
    for name, floor in CLUSTERING_FLOORS.items():
        assert floor >= RECOGNITION_MIN_SIMILARITY, (
            f"{name} ({floor}) is below RECOGNITION_MIN_SIMILARITY "
            f"({RECOGNITION_MIN_SIMILARITY})"
        )


def test_merge_floors_are_unchanged_by_the_merge_evidence_setting() -> None:
    """The widened merge evidence re-reads the same floors, so the ordering
    guard must keep holding for the merge stage specifically.

    ``FACES_CLUSTER_MERGE_EVIDENCE`` changes *which* link is the evidence, not
    the values it is compared against: the merge floor (0.50) and the support
    floor (0.40) are the same calibrated constants under both rules, so both
    stay at or above the relaxed recognition floor and above the support floor
    they rely on.
    """
    assert CLUSTER_MERGE_SIMILARITY >= CLUSTER_MERGE_SUPPORT_SIMILARITY, (
        f"CLUSTER_MERGE_SIMILARITY ({CLUSTER_MERGE_SIMILARITY}) is below "
        f"CLUSTER_MERGE_SUPPORT_SIMILARITY ({CLUSTER_MERGE_SUPPORT_SIMILARITY})"
    )
    assert CLUSTER_MERGE_SIMILARITY >= RECOGNITION_MIN_SIMILARITY, (
        f"CLUSTER_MERGE_SIMILARITY ({CLUSTER_MERGE_SIMILARITY}) is below "
        f"RECOGNITION_MIN_SIMILARITY ({RECOGNITION_MIN_SIMILARITY})"
    )
    assert CLUSTER_MERGE_SUPPORT_SIMILARITY >= RECOGNITION_MIN_SIMILARITY, (
        f"CLUSTER_MERGE_SUPPORT_SIMILARITY ({CLUSTER_MERGE_SUPPORT_SIMILARITY}) "
        f"is below RECOGNITION_MIN_SIMILARITY ({RECOGNITION_MIN_SIMILARITY})"
    )
