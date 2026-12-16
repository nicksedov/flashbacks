"""Occlusion API tests (task 3.4).

``/faces/analyze`` and ``/faces/analyze-batch`` carry an optional ``occlusion``
coverage field on every analyzed face, and ``/faces/health`` reports the active
occlusion mode, the model identity and the calibrated coverage floors. These
tests cover the off/score/filter response shapes and the health payload.
"""

from __future__ import annotations

from typing import Any, Optional

import pytest
from fastapi.testclient import TestClient

from app.config import (
    OCCLUSION_COVERAGE_FLOOR,
    OCCLUSION_MODEL_SHA256,
    OCCLUSION_MODEL_VERSION,
    OCCLUSION_SMALL_FACE_FLOOR,
    FaceSettings,
    resolve_providers,
)
from app.engine import EMBEDDING_DIM
from app.main import create_app


class OcclusionEngine:
    """An engine whose analyze responses carry a configurable occlusion value."""

    def __init__(
        self,
        mode: str,
        occlusion: Optional[float] = None,
        model_info: Optional[dict[str, Any]] = None,
    ) -> None:
        self._selection = resolve_providers(("cpu",), ("CPUExecutionProvider",))
        self._mode = mode
        self._occlusion = occlusion
        self._model_info = model_info

    def provider_selection(self):
        return self._selection

    def device_info(self):
        return [{"deviceId": self._selection.device_id, "provider": "cpu"}]

    def occlusion_info(self):
        return self._model_info

    def analyze(self, image_b64: str) -> list[dict]:
        face: dict[str, Any] = {
            "x": 10.0,
            "y": 12.0,
            "width": 30.0,
            "height": 32.0,
            "confidence": 0.99,
            "embedding": [0.01] * EMBEDDING_DIM,
            "quality": 0.8,
        }
        if self._occlusion is not None:
            face["occlusion"] = self._occlusion
        return [face]


def _client(mode: str, occlusion: Optional[float], model_info: Optional[dict] = None) -> TestClient:
    engine = OcclusionEngine(mode, occlusion=occlusion, model_info=model_info)
    settings = FaceSettings(occlusion_mode=mode)
    return TestClient(create_app(engine=engine, settings=settings))


# ─── Analyze response shapes ─────────────────────────────────────────────────


def test_off_mode_response_carries_no_occlusion_score() -> None:
    """In off mode the analyzed face reports no ``occlusion`` score.

    The field is optional and serialises as ``null`` when the mode is ``off``
    (no coverage was computed), which clients read as "no occlusion score".
    """
    client = _client("off", occlusion=None)

    body = client.post("/faces/analyze", json={"image": "x"}).json()

    assert body["faces"][0]["occlusion"] is None


def test_score_mode_response_carries_occlusion() -> None:
    """In score mode every face carries an ``occlusion`` value in [0, 1]."""
    client = _client("score", occlusion=0.3)

    body = client.post("/faces/analyze", json={"image": "x"}).json()

    assert body["faces"][0]["occlusion"] == pytest.approx(0.3)


def test_filter_mode_response_carries_occlusion_for_kept_faces() -> None:
    """A kept face in filter mode carries its coverage."""
    client = _client("filter", occlusion=0.1)

    body = client.post("/faces/analyze", json={"image": "x"}).json()

    assert body["faces"][0]["occlusion"] == pytest.approx(0.1)


def test_batch_response_carries_occlusion_per_entry() -> None:
    """Each batch entry's face carries the occlusion field."""
    client = _client("score", occlusion=0.4)

    body = client.post("/faces/analyze-batch", json={"images": ["a", "b"]}).json()

    assert len(body["results"]) == 2
    for entry in body["results"]:
        assert entry["faces"][0]["occlusion"] == pytest.approx(0.4)


# ─── Health payload ──────────────────────────────────────────────────────────


def test_health_reports_the_occlusion_mode() -> None:
    client = _client("score", occlusion=0.3)

    body = client.get("/faces/health").json()

    assert body["occlusionMode"] == "score"


def test_health_reports_the_coverage_floors() -> None:
    client = _client("off", occlusion=None)

    thresholds = client.get("/faces/health").json()["thresholds"]

    assert thresholds["occlusionCoverageFloor"] == OCCLUSION_COVERAGE_FLOOR
    assert thresholds["occlusionCoverageFloorSmall"] == OCCLUSION_SMALL_FACE_FLOOR


def test_health_reports_the_model_identity_when_configured() -> None:
    model_info = {"version": OCCLUSION_MODEL_VERSION, "sha256": OCCLUSION_MODEL_SHA256}
    client = _client("filter", occlusion=0.1, model_info=model_info)

    body = client.get("/faces/health").json()

    assert body["occlusionModel"] == model_info


def test_health_omits_the_model_identity_when_off() -> None:
    client = _client("off", occlusion=None, model_info=None)

    body = client.get("/faces/health").json()

    assert "occlusionModel" not in body
    assert body["occlusionMode"] == "off"


# ─── Batch endpoint under filter mode (throughput change, task 4.2) ───────────


class BatchFilterApiEngine:
    """A minimal engine that answers ``analyze_batch_filter`` with fixed faces."""

    def __init__(self, coverage: float = 0.1) -> None:
        self._selection = resolve_providers(("cpu",), ("CPUExecutionProvider",))
        self._coverage = coverage
        self.filter_calls: list[int] = []

    def provider_selection(self):
        return self._selection

    def device_info(self):
        return [{"deviceId": self._selection.device_id, "provider": "cpu"}]

    def occlusion_info(self):
        return None

    class _Worker:
        pass

    def _device(self):
        import contextlib

        @contextlib.contextmanager
        def _context():
            yield self._Worker()

        return _context()

    def analyze(self, image_b64: str) -> list[dict]:
        raise AssertionError("the per-image path must not run in filter mode")

    def analyze_batch_filter(self, images, worker) -> list[list[dict]]:
        self.filter_calls.append(len(images))
        return [
            [
                {
                    "x": 10.0,
                    "y": 12.0,
                    "width": 30.0,
                    "height": 32.0,
                    "confidence": 0.99,
                    "embedding": [0.01] * EMBEDDING_DIM,
                    "quality": 0.8,
                    "occlusion": self._coverage,
                }
            ]
            for _ in images
        ]


def test_filter_batch_response_shape_is_unchanged() -> None:
    """The batch response carries one entry per image with the same face shape."""
    engine = BatchFilterApiEngine(coverage=0.2)
    client = TestClient(create_app(engine=engine, settings=FaceSettings(occlusion_mode="filter")))

    body = client.post("/faces/analyze-batch", json={"images": ["a", "b", "c"]}).json()

    assert engine.filter_calls == [3]  # the cross-image path ran once
    assert len(body["results"]) == 3
    for entry in body["results"]:
        assert entry["error"] is None
        (face,) = entry["faces"]
        assert face["occlusion"] == pytest.approx(0.2)
        assert len(face["embedding"]) == EMBEDDING_DIM


def test_filter_batch_keeps_per_entry_error_isolation() -> None:
    """An engine-level decode failure inside the batch path stays per-entry.

    ``analyze_batch_filter`` contains a decode failure in its own entry (the
    engine returns an empty description list for it), so the endpoint reports
    the other entries normally.
    """

    class PartialFailureEngine(BatchFilterApiEngine):
        def analyze_batch_filter(self, images, worker):
            results = super().analyze_batch_filter(images, worker)
            results[1] = []  # the engine's decode-failure isolation for this entry
            return results

    engine = PartialFailureEngine(coverage=0.1)
    client = TestClient(create_app(engine=engine, settings=FaceSettings(occlusion_mode="filter")))

    body = client.post("/faces/analyze-batch", json={"images": ["a", "broken", "c"]}).json()

    assert len(body["results"]) == 3
    assert len(body["results"][0]["faces"]) == 1
    assert body["results"][1]["faces"] == []
    assert len(body["results"][2]["faces"]) == 1


def test_off_mode_batch_keeps_the_per_image_loop() -> None:
    """With the mode off the endpoint uses the per-image loop, not the batch path."""
    engine = BatchFilterApiEngine(coverage=0.1)
    # The off-mode fake answers ``analyze`` (the per-image path) instead.
    engine.analyze = lambda image_b64: [  # type: ignore[method-assign]
        {
            "x": 10.0,
            "y": 12.0,
            "width": 30.0,
            "height": 32.0,
            "confidence": 0.99,
            "embedding": [0.01] * EMBEDDING_DIM,
        }
    ]
    client = TestClient(create_app(engine=engine, settings=FaceSettings(occlusion_mode="off")))

    body = client.post("/faces/analyze-batch", json={"images": ["a", "b"]}).json()

    assert engine.filter_calls == []  # the cross-image path never ran
    assert len(body["results"]) == 2
    assert len(body["results"][0]["faces"]) == 1
    assert len(body["results"][1]["faces"]) == 1