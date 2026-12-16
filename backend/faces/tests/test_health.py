"""Health endpoint tests.

``/faces/health`` is how an operator confirms which execution provider is live
(CPU or CUDA) and reads the calibrated clustering thresholds the caller must
not re-implement.
"""

from __future__ import annotations

from conftest import FakeEngine
from fastapi.testclient import TestClient

from app.config import (
    CLUSTER_ALGO,
    FaceSettings,
    CLUSTER_ASSIGN_SIMILARITY,
    CLUSTER_CANDIDATES_PER_PHOTO,
    CLUSTER_CORE_NEIGHBOURS,
    CLUSTER_CORE_SIMILARITY,
    CLUSTER_MERGE_SIMILARITY,
    CLUSTER_MERGE_SUPPORT,
    CLUSTER_MERGE_SUPPORT_SIMILARITY,
    CLUSTER_MIN_PHOTOS,
    CLUSTER_MIN_SIMILARITY,
    MERGE_EVIDENCE_DEFAULT,
    MIN_CLUSTERABLE_FACE_PX,
    TINY_FACE_PX,
    OCCLUSION_COVERAGE_FLOOR,
    OCCLUSION_DEFAULT,
    OCCLUSION_SMALL_FACE_FLOOR,
    RECOGNITION_MARGIN,
    RECOGNITION_MIN_SIMILARITY,
    SMALL_FACE_WIDTH,
    config_fingerprint,
)
from app.main import create_app


def test_health_returns_ok(client) -> None:
    body = client.get("/faces/health").json()

    assert body["status"] == "ok"
    assert body["thresholds"] == {
        "clusterMinSimilarity": CLUSTER_MIN_SIMILARITY,
        "recognitionMinSimilarity": RECOGNITION_MIN_SIMILARITY,
        "recognitionMargin": RECOGNITION_MARGIN,
        # The size floors travel with the similarity floors: core needs them to
        # skip clustering a face that can never be assigned and to detach the
        # ones already attached.
        "minClusterableFacePx": MIN_CLUSTERABLE_FACE_PX,
        "tinyFacePx": TINY_FACE_PX,
        "weakFacePx": SMALL_FACE_WIDTH,
        # The occlusion coverage floors per face-size band (design D5/D6).
        "occlusionCoverageFloor": OCCLUSION_COVERAGE_FLOOR,
        "occlusionCoverageFloorSmall": OCCLUSION_SMALL_FACE_FLOOR,
        "clusterAlgo": CLUSTER_ALGO,
        "clusterCoreSimilarity": CLUSTER_CORE_SIMILARITY,
        "clusterCoreNeighbours": CLUSTER_CORE_NEIGHBOURS,
        "clusterAssignSimilarity": CLUSTER_ASSIGN_SIMILARITY,
        "clusterMergeSimilarity": CLUSTER_MERGE_SIMILARITY,
        "clusterMergeSupport": CLUSTER_MERGE_SUPPORT,
        "clusterMergeSupportSimilarity": CLUSTER_MERGE_SUPPORT_SIMILARITY,
        "clusterCandidatesPerPhoto": CLUSTER_CANDIDATES_PER_PHOTO,
        "clusterMinPhotos": CLUSTER_MIN_PHOTOS,
        "clusterMergeEvidence": MERGE_EVIDENCE_DEFAULT,
    }


def test_health_reports_provider() -> None:
    engine = FakeEngine(
        providers=("cuda", "cpu"),
        available=("CUDAExecutionProvider", "CPUExecutionProvider"),
    )
    client = TestClient(create_app(engine=engine))

    body = client.get("/faces/health").json()

    assert body["status"] == "ok"
    assert body["activeProvider"] == "cuda"
    assert body["requestedProviders"] == ["cuda", "cpu"]
    assert body["devices"] == [{"deviceId": 0, "provider": "cuda"}]


def test_health_reports_the_cpu_default(client) -> None:
    body = client.get("/faces/health").json()

    assert body["activeProvider"] == "cpu"
    assert body["requestedProviders"] == ["cpu"]


def test_health_reports_the_default_preprocessing_variant(client) -> None:
    body = client.get("/faces/health").json()

    assert body["preprocess"] == "none"
    assert body["preprocessingVersion"] == "analyze-largest-face-v1"
    assert body["qualityGate"] == "off"


def test_health_reports_a_configured_variant() -> None:
    from app.config import FaceSettings

    client = TestClient(
        create_app(
            engine=FakeEngine(),
            settings=FaceSettings(preprocess="flip-tta", quality_gate="on"),
        )
    )

    body = client.get("/faces/health").json()

    assert body["preprocess"] == "flip-tta"
    assert body["preprocessingVersion"] == "flip-tta-v2"
    assert body["qualityGate"] == "on"


def test_health_reports_the_config_fingerprint(client) -> None:
    body = client.get("/faces/health").json()

    assert body["configFingerprint"] == config_fingerprint(FaceSettings.from_env({}))


def test_health_fingerprint_follows_the_model_pack() -> None:
    client = TestClient(
        create_app(engine=FakeEngine(), settings=FaceSettings(model_name="antelopev2"))
    )

    body = client.get("/faces/health").json()

    assert body["configFingerprint"] != config_fingerprint(FaceSettings.from_env({}))
