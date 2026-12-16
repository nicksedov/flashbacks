"""Batch analysis endpoint tests.

``POST /faces/analyze-batch`` returns exactly one entry per submitted image, in
request order, and contains a per-image failure to that entry so one unreadable
photo cannot stop a scan batch.
"""

from __future__ import annotations

import base64
import io

import pytest
from conftest import FakeEngine
from fastapi.testclient import TestClient
from PIL import Image

from app.config import FaceSettings, resolve_providers
from app.engine import EMBEDDING_DIM, FaceEngine
from app.main import create_app


def _image(color: tuple[int, int, int]) -> str:
    img = Image.new("RGB", (64, 64), color=color)
    buf = io.BytesIO()
    img.save(buf, format="JPEG")
    return base64.b64encode(buf.getvalue()).decode()


FACE = {
    "x": 10.0,
    "y": 12.0,
    "width": 30.0,
    "height": 32.0,
    "confidence": 0.99,
    "embedding": [0.01] * EMBEDDING_DIM,
}


class BatchEngine:
    """Fake engine returning a configurable number of faces per image."""

    def __init__(self, faces_per_image: dict[str, int] | None = None) -> None:
        self.faces_per_image = faces_per_image or {}
        self._selection = resolve_providers(("cpu",), ("CPUExecutionProvider",))

    @property
    def settings(self) -> FaceSettings:
        return FaceSettings()

    def provider_selection(self):
        return self._selection

    def analyze(self, image_b64: str) -> list[dict]:
        # Prove the payload decodes as a real image, like the real engine does.
        FaceEngine.decode_image(image_b64)
        return [dict(FACE) for _ in range(self.faces_per_image.get(image_b64, 1))]


def _client(engine, max_batch: int = 8) -> TestClient:
    return TestClient(
        create_app(engine=engine, settings=FaceSettings(max_batch=max_batch))
    )


def test_batch_returns_entry_per_image() -> None:
    first, second, third = _image((10, 0, 0)), _image((0, 10, 0)), _image((0, 0, 10))
    engine = BatchEngine({second: 2})

    response = _client(engine).post(
        "/faces/analyze-batch", json={"images": [first, second, third]}
    )

    assert response.status_code == 200
    results = response.json()["results"]
    assert len(results) == 3
    # Positional alignment: the second entry is the second image.
    assert len(results[0]["faces"]) == 1
    assert len(results[1]["faces"]) == 2
    assert len(results[2]["faces"]) == 1


def test_undecodable_image_isolated() -> None:
    first, broken, third = (
        _image((10, 0, 0)),
        "not-an-image",
        _image((0, 0, 10)),
    )

    response = _client(BatchEngine()).post(
        "/faces/analyze-batch", json={"images": [first, broken, third]}
    )

    assert response.status_code == 200
    results = response.json()["results"]
    assert len(results) == 3
    assert results[0]["error"] is None and len(results[0]["faces"]) == 1
    assert results[1]["faces"] == []
    assert "invalid image payload" in results[1]["error"]
    assert results[2]["error"] is None and len(results[2]["faces"]) == 1


class FailingEngine(BatchEngine):
    """Fake engine whose model/engine layer is unavailable."""

    def analyze(self, image_b64: str) -> list[dict]:
        raise RuntimeError(
            "Failed downloading url https://github.com/deepinsight/insightface/"
            "releases/download/model-zoo/antelopev2.zip"
        )


def test_engine_failure_aborts_the_batch() -> None:
    """Model/session failures are request-level, not per-image.

    The caller must receive a failed request so it retries the batch, instead
    of one error entry per image that marks every photo permanently scanned.
    """
    images = [_image((10, 0, 0)), _image((0, 10, 0))]

    response = _client(FailingEngine()).post(
        "/faces/analyze-batch", json={"images": images}
    )

    assert response.status_code == 500
    assert "Failed downloading url" in response.json()["detail"]


def test_batch_over_the_cap_is_rejected() -> None:
    images = [_image((10, 0, 0)) for _ in range(3)]

    response = _client(BatchEngine(), max_batch=2).post(
        "/faces/analyze-batch", json={"images": images}
    )

    assert response.status_code == 422
    assert "FACES_MAX_BATCH" in response.json()["detail"]


def test_single_image_endpoint_still_works() -> None:
    """``/faces/analyze`` stays the single-image call next to the batch one."""
    response = TestClient(create_app(engine=FakeEngine())).post(
        "/faces/analyze", json={"image": _image((1, 1, 1))}
    )

    assert response.status_code == 200
    assert len(response.json()["faces"]) == 1
# ─── Cross-image filter batching (throughput change, task 4.1) ────────────────


# ─── Cross-image filter batching (throughput change, task 4.1) ────────────────


class CountingScorer:
    """Wraps the occlusion-engine fake scorer and counts ``score_batch`` calls."""

    def __init__(self, coverage: float) -> None:
        from test_occlusion_engine import FakeScorer

        self._scorer = FakeScorer(coverage)
        self.batches: list[int] = []

    def score_batch(self, crops):
        self.batches.append(len(crops))
        return self._scorer.score_batch(crops)


def _batch_filter_engine(coverage: float) -> FaceEngine:
    """A real engine with the occlusion-engine fakes injected on its worker.

    ``FakeDetAnalysis`` returns its configured faces only on the first ``get``
    call, so the test engine re-arms the detector before every image decode:
    the cross-image batch path detects once per image (design D3), and the
    per-image reference path does the same, so both see one face per image.
    """
    import test_occlusion_engine as occlusion_fakes

    engine = FaceEngine(settings=FaceSettings(occlusion_mode="filter"))
    engine._ensure_workers()
    worker = engine._workers[0]

    def _detecting_analysis() -> occlusion_fakes.FakeDetAnalysis:
        analysis = occlusion_fakes.FakeDetAnalysis(
            [occlusion_fakes.FakeFace((20, 20, 120, 120))]
        )
        original_get = analysis.get

        def get(img):
            # Re-arm so every call yields the face, like a real detector does.
            analysis.get_calls = 0
            return original_get(img)

        analysis.get = get  # type: ignore[method-assign]
        return analysis

    face = occlusion_fakes.FakeFace((20, 20, 120, 120))
    engine._analysis = occlusion_fakes.FakeAnalysis([face])
    engine._det_analysis = _detecting_analysis()
    scorer = CountingScorer(coverage)
    # Inject on the worker so ``_occlusion_for(worker)`` picks it up for every
    # device path (the engine-level ``_occlusion`` only serves the primary
    # worker's ``ensure_occlusion_loaded`` shortcut).
    worker.occlusion = scorer
    engine.worker = worker
    return engine


def test_filter_batch_scores_all_faces_in_one_occlusion_pass() -> None:
    """A filter-mode batch produces exactly one ``score_batch`` call for all faces."""
    engine = _batch_filter_engine(0.1)
    images = [_image((10, 0, 0)), _image((0, 10, 0)), _image((0, 0, 10))]

    results = engine.analyze_batch_filter(images, engine.worker)

    assert len(results) == 3
    # One submission for the whole request (not one per image), covering the
    # single face detected in each of the three images.
    scorer = engine.worker.occlusion
    assert isinstance(scorer, CountingScorer)
    assert scorer.batches == [3]
    for entry in results:
        assert len(entry) == 1
        assert entry[0]["occlusion"] == pytest.approx(0.1)
        assert entry[0]["embedding"]


def test_filter_batch_matches_the_per_image_path() -> None:
    """Kept/dropped faces and embeddings are identical to the per-image path."""
    images = [_image((10, 0, 0)), _image((0, 10, 0)), _image((0, 0, 10))]

    batched = _batch_filter_engine(0.1)
    batch_results = batched.analyze_batch_filter(images, batched.worker)

    engine = _batch_filter_engine(0.1)
    per_image = [engine.analyze(image) for image in images]

    assert len(batch_results) == len(per_image)
    for batched_entry, single_entry in zip(batch_results, per_image):
        assert len(batched_entry) == len(single_entry)
        for face, reference in zip(batched_entry, single_entry):
            assert face["x"] == pytest.approx(reference["x"])
            assert face["y"] == pytest.approx(reference["y"])
            assert face["width"] == pytest.approx(reference["width"])
            assert face["height"] == pytest.approx(reference["height"])
            assert face["occlusion"] == pytest.approx(reference["occlusion"])
            assert face["embedding"] == pytest.approx(reference["embedding"])


def test_filter_batch_drops_only_the_occluded_face() -> None:
    """A face above the floor is dropped from its entry; the rest are kept."""
    engine = _batch_filter_engine(0.9)

    results = engine.analyze_batch_filter(
        [_image((10, 0, 0)), _image((0, 10, 0))], engine.worker
    )

    assert results == [[], []]
    # The recognizer never saw the dropped faces.
    assert engine._analysis.models["recognition"].seen_crops == []


def test_filter_batch_keeps_decode_errors_contained() -> None:
    """One undecodable image leaves its entry empty; the others are analyzed."""
    engine = _batch_filter_engine(0.1)

    results = engine.analyze_batch_filter(
        [_image((10, 0, 0)), "not-an-image"], engine.worker
    )

    assert len(results) == 2
    assert len(results[0]) == 1
    assert results[1] == []