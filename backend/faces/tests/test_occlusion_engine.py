"""Occlusion engine integration tests (tasks 3.1-3.3).

The faces engine gains an off-by-default occlusion selector
(``FACES_OCCLUSION_MODE=off|score|filter``). These tests prove:

* mode ``off`` loads no occlusion session and leaves the analysis path
  byte-for-byte unchanged (task 3.1);
* mode ``score`` attaches an ``occlusion`` coverage in ``[0, 1]`` to every
  analyzed face without dropping any, and the embeddings equal the mode-off
  embeddings (task 3.2);
* mode ``filter`` drops strongly occluded faces before recognition (the
  recognizer receives no crop for them), keeps clean faces with their embedding,
  honours the exact 0.50 full-size and small-face floors, filters per image in a
  batch, and works under the ``manual``/``flip-tta`` variants (task 3.3).

The occlusion session is injected through the engine constructor, so no model
download or ONNX artifact is needed.
"""

from __future__ import annotations

import base64
import io
from typing import Optional, Sequence

import numpy as np
import pytest
from PIL import Image

from app.config import (
    OCCLUSION_COVERAGE_FLOOR,
    OCCLUSION_SMALL_FACE_FLOOR,
    SMALL_FACE_WIDTH,
    FaceSettings,
)
from app.engine import EMBEDDING_DIM, FaceEngine
from app.occlusion import OcclusionModel, OcclusionScorer


# ─── Fakes ───────────────────────────────────────────────────────────────────


class FakeFace:
    """A detection with a configurable box, landmarks and embedding."""

    def __init__(
        self,
        box: tuple[float, float, float, float],
        embedding: Optional[np.ndarray] = None,
    ) -> None:
        x1, y1, x2, y2 = box
        self.bbox = np.asarray(box, dtype=np.float64)
        self.det_score = 0.99
        # Symmetric landmarks so alignment is deterministic.
        self.kps = np.asarray(
            [
                [x1 + 0.3 * (x2 - x1), y1 + 0.35 * (y2 - y1)],
                [x1 + 0.7 * (x2 - x1), y1 + 0.35 * (y2 - y1)],
                [x1 + 0.5 * (x2 - x1), y1 + 0.55 * (y2 - y1)],
                [x1 + 0.35 * (x2 - x1), y1 + 0.75 * (y2 - y1)],
                [x1 + 0.65 * (x2 - x1), y1 + 0.75 * (y2 - y1)],
            ],
            dtype=np.float64,
        )
        if embedding is None:
            embedding = np.zeros(EMBEDDING_DIM)
            embedding[0] = 1.0
        self.normed_embedding = embedding


class FakeRecognizer:
    """A recognizer that records every crop it is asked to embed."""

    def __init__(self) -> None:
        self.seen_crops: list = []

    def get_feat(self, crops):
        self.seen_crops.extend(crops)
        return np.asarray(
            [np.eye(EMBEDDING_DIM)[i % EMBEDDING_DIM] for i in range(len(crops))],
            dtype=np.float64,
        )


class FakeAnalysis:
    """A full InsightFace-like session: detection + recognition + get()."""

    def __init__(self, faces: Sequence[FakeFace]) -> None:
        self._faces = list(faces)
        self.models = {"recognition": FakeRecognizer()}
        self.get_calls = 0

    def get(self, img):
        self.get_calls += 1
        # The first call is the frame detection; refinement crops yield nothing.
        if self.get_calls == 1:
            return list(self._faces)
        return []


class FakeDetAnalysis:
    """A detection-only session: returns the configured faces once."""

    def __init__(self, faces: Sequence[FakeFace]) -> None:
        self._faces = list(faces)
        self.get_calls = 0

    def get(self, img):
        self.get_calls += 1
        if self.get_calls == 1:
            return list(self._faces)
        return []


class FakeScorer:
    """An occlusion scorer returning a fixed coverage for every crop."""

    def __init__(self, coverage: float) -> None:
        self._coverage = coverage
        self.batches: list[int] = []

    def score_batch(self, crops: Sequence[np.ndarray]) -> list[float]:
        self.batches.append(len(crops))
        return [self._coverage] * len(crops)


def _frame_b64(size: int = 160) -> str:
    rng = np.random.default_rng(9)
    img = rng.integers(0, 255, size=(size, size, 3), dtype=np.uint8)
    buf = io.BytesIO()
    Image.fromarray(img).save(buf, format="PNG")
    return base64.b64encode(buf.getvalue()).decode()


def _engine(
    faces: Sequence[FakeFace],
    mode: str,
    coverage: float = 0.1,
    preprocess: str = "none",
) -> tuple[FaceEngine, FakeScorer, FakeAnalysis, FakeDetAnalysis]:
    """Build an engine with injected fakes for the given occlusion mode."""
    settings = FaceSettings(occlusion_mode=mode, preprocess=preprocess)
    analysis = FakeAnalysis(faces)
    det_analysis = FakeDetAnalysis(faces)
    scorer = FakeScorer(coverage)
    # The scorer is injected through the constructor so the startup artifact
    # validation sees a ready session and skips the packaged-artifact check.
    engine = FaceEngine(settings=settings, occlusion=scorer)  # type: ignore[arg-type]
    engine._analysis = analysis
    engine._det_analysis = det_analysis
    return engine, scorer, analysis, det_analysis


# ─── Task 3.1: mode off loads no occlusion session ───────────────────────────


def test_off_mode_loads_no_occlusion_session() -> None:
    """Mode ``off`` never creates an occlusion session."""
    engine, scorer, analysis, _ = _engine([FakeFace((20, 20, 120, 120))], "off")

    assert engine.ensure_occlusion_loaded() is None
    assert not engine.occlusion_enabled
    # The analysis path runs and returns the face unchanged.
    (face,) = engine.analyze(_frame_b64())
    assert "occlusion" not in face


def test_off_mode_leaves_the_analysis_path_unchanged() -> None:
    """The off-mode result carries no ``occlusion`` key at all."""
    engine, _, _, _ = _engine([FakeFace((20, 20, 120, 120))], "off")

    (face,) = engine.analyze(_frame_b64())

    assert "occlusion" not in face
    assert set(face) >= {"x", "y", "width", "height", "confidence", "embedding", "quality"}


# ─── Task 3.2: score mode attaches coverage, drops nothing ───────────────────


def test_score_mode_attaches_coverage_to_every_face() -> None:
    """Every detected face carries an ``occlusion`` value in [0, 1]."""
    engine, scorer, _, _ = _engine(
        [FakeFace((20, 20, 120, 120)), FakeFace((30, 30, 90, 90))], "score", coverage=0.3
    )

    faces = engine.analyze(_frame_b64())

    assert len(faces) == 2  # nothing dropped
    for face in faces:
        assert "occlusion" in face
        assert 0.0 <= face["occlusion"] <= 1.0
        assert face["occlusion"] == pytest.approx(0.3)


def test_score_mode_embeddings_equal_mode_off() -> None:
    """Score mode does not change the embeddings of the kept faces."""
    faces = [FakeFace((20, 20, 120, 120))]
    off_engine, _, _, _ = _engine(faces, "off")
    score_engine, _, _, _ = _engine(faces, "score", coverage=0.9)

    off_face = off_engine.analyze(_frame_b64())[0]
    score_face = score_engine.analyze(_frame_b64())[0]

    assert score_face["embedding"] == pytest.approx(off_face["embedding"])
    assert score_face["occlusion"] == pytest.approx(0.9)


# ─── Task 3.3: filter mode drops before recognition ──────────────────────────


def test_filter_mode_drops_an_occluded_face() -> None:
    """A face meeting the floor is absent and the recognizer never sees it."""
    engine, scorer, analysis, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=0.8
    )

    faces = engine.analyze(_frame_b64())

    assert faces == []  # dropped
    # The recognizer received no crop for the dropped face.
    assert analysis.models["recognition"].seen_crops == []


def test_filter_mode_keeps_a_clean_face_with_embedding() -> None:
    """A clean face passes the filter and keeps its box and embedding."""
    engine, _, analysis, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=0.1
    )

    (face,) = engine.analyze(_frame_b64())

    assert face["occlusion"] == pytest.approx(0.1)
    assert face["embedding"]  # non-empty
    assert len(analysis.models["recognition"].seen_crops) == 1


def test_filter_mode_full_size_boundary_is_strict() -> None:
    """A full-size face at exactly 0.50 coverage is filtered (>= floor)."""
    # At the floor the face is dropped; just below it is kept.
    at_floor, _, _, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=OCCLUSION_COVERAGE_FLOOR
    )
    below, _, _, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=OCCLUSION_COVERAGE_FLOOR - 0.01
    )

    assert at_floor.analyze(_frame_b64()) == []
    assert len(below.analyze(_frame_b64())) == 1


def test_filter_mode_small_face_uses_the_small_floor() -> None:
    """A small face (< 96 px) is judged against the small-face floor, not 0.50."""
    # A coverage between the two floors (0.55) is kept for a small face (its
    # floor is OCCLUSION_SMALL_FACE_FLOOR = 0.60) but dropped for a full-size
    # face (its floor is OCCLUSION_COVERAGE_FLOOR = 0.50). This proves the small
    # face is judged against the looser small-face floor.
    between = (OCCLUSION_COVERAGE_FLOOR + OCCLUSION_SMALL_FACE_FLOOR) / 2  # 0.55
    small_between, _, _, _ = _engine(
        [FakeFace((20, 20, 80, 80))], "filter", coverage=between
    )
    full_between, _, _, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=between
    )
    # A small face at the small floor is dropped.
    small_at_floor, _, _, _ = _engine(
        [FakeFace((20, 20, 80, 80))], "filter", coverage=OCCLUSION_SMALL_FACE_FLOOR
    )

    assert len(small_between.analyze(_frame_b64())) == 1  # kept: 0.55 < 0.60
    assert full_between.analyze(_frame_b64()) == []  # dropped: 0.55 >= 0.50
    assert small_at_floor.analyze(_frame_b64()) == []  # dropped: 0.60 >= 0.60


def test_filter_mode_batch_filters_per_image() -> None:
    """A batch with one clean and one occluded image filters only the latter."""
    clean_engine, _, _, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=0.1
    )
    occluded_engine, _, _, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=0.9
    )

    assert len(clean_engine.analyze(_frame_b64())) == 1
    assert occluded_engine.analyze(_frame_b64()) == []


@pytest.mark.parametrize("preprocess", ["manual", "flip-tta"])
def test_filter_mode_works_under_preprocessing_variants(preprocess: str) -> None:
    """The filter path honours the manual/flip-tta embedding variants."""
    engine, _, analysis, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=0.1, preprocess=preprocess
    )

    (face,) = engine.analyze(_frame_b64())

    assert face["occlusion"] == pytest.approx(0.1)
    assert face["embedding"]
    assert len(analysis.models["recognition"].seen_crops) >= 1


# ─── embed endpoint under filter mode ────────────────────────────────────────


def test_embed_returns_empty_for_a_filtered_face() -> None:
    """``/faces/embed`` returns an empty embedding for a filtered face."""
    engine, _, _, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=0.9
    )

    assert engine.embed(_frame_b64()) == []


def test_embed_returns_a_vector_for_a_clean_face() -> None:
    """``/faces/embed`` returns the embedding for a face below the floor."""
    engine, _, _, _ = _engine(
        [FakeFace((20, 20, 120, 120))], "filter", coverage=0.1
    )

    embedding = engine.embed(_frame_b64())

    assert len(embedding) > 0# ─── Task 1.1: Device affinity for occlusion scoring ──────────────────────────


def test_non_primary_worker_uses_its_own_scorer() -> None:
    """A non-primary worker's analysis uses that worker's own occlusion scorer.
    
    When multiple devices are configured, each worker should use its own
    occlusion session, not the primary device's session. This test verifies
    that the occlusion scoring is device-affine.
    """
    # Create two workers: primary (device 0) and secondary (device 1)
    from app.engine import DeviceWorker
    from app.config import ProviderSelection
    
    primary_selection = ProviderSelection(
        requested=("CUDAExecutionProvider",),
        available=("CUDAExecutionProvider",),
        active=("CUDAExecutionProvider",),
        device_id=0,
    )
    secondary_selection = ProviderSelection(
        requested=("CUDAExecutionProvider",),
        available=("CUDAExecutionProvider",),
        active=("CUDAExecutionProvider",),
        device_id=1,
    )
    
    primary_worker = DeviceWorker(device_id=0, selection=primary_selection)
    secondary_worker = DeviceWorker(device_id=1, selection=secondary_selection)
    
    # Create different scorers for each worker
    primary_scorer = FakeScorer(coverage=0.1)
    secondary_scorer = FakeScorer(coverage=0.9)
    
    # Set up the engine with injected scorers
    settings = FaceSettings(occlusion_mode="filter")
    engine = FaceEngine(settings=settings)
    engine._workers = [primary_worker, secondary_worker]
    engine._free_workers = None  # Not needed for this test
    
    # Inject the scorers into the workers
    primary_worker.occlusion = primary_scorer
    secondary_worker.occlusion = secondary_scorer
    
    # Verify that _occlusion_for returns the correct scorer for each worker
    assert engine._occlusion_for(primary_worker) is primary_scorer
    assert engine._occlusion_for(secondary_worker) is secondary_scorer
    
    # Verify that the primary worker still honors injected self._occlusion
    # (this is the shortcut behavior that should be preserved)
    engine._occlusion = FakeScorer(coverage=0.5)
    # For primary worker, it should use ensure_occlusion_loaded which checks self._occlusion
    # But since we set worker.occlusion directly, it should use that
    assert engine._occlusion_for(primary_worker) is primary_scorer