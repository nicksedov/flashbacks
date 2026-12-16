"""Batched recognition forward-pass tests.

Small faces are refined from upscaled crops. Their aligned crops are collected
and sent through the recognizer in chunks of ``FACES_RECOGNITION_BATCH`` so one
submission covers many faces; a batch size of one keeps the per-image path and
therefore its exact numerics.
"""

from __future__ import annotations

import base64
import io

import numpy as np
import pytest
from PIL import Image

from app.config import EMBEDDING_DIM, FaceSettings
from app.engine import FaceEngine

FRAME_WIDTH = 320
#: The refined detection sits at the expected (scaled) position of every
#: ``SMALL_BOXES`` entry in the upscaled crop — the IoU guard must accept it.
#: Every 120x60 px box yields a 120x120 px crop at scale 96/60 = 1.6, so the
#: expected box is always (48, 48, 144, 144) inside the crop.
REFINED_BOX = (48.0, 48.0, 144.0, 144.0)
#: Landmarks inside the refined face's box in the upscaled crop, so
#: ``face_align.norm_crop`` succeeds on the batched refinement path.
KPS = np.array(
    [[48.0, 48.0], [144.0, 48.0], [96.0, 96.0], [66.0, 126.0], [126.0, 126.0]],
    dtype=np.float32,
)
UNIT = np.zeros(EMBEDDING_DIM)
UNIT[0] = 1.0

#: Boxes narrower than SMALL_FACE_WIDTH (96 px) but wider than TINY_FACE_PX
#: (24 px) on a 320 px frame. These exercise the batched small-face refinement
#: path without being excluded by the tiny-face filter.
SMALL_BOXES = [(40, 40, 100, 100), (140, 40, 200, 100), (240, 40, 300, 100)]
# (boxes kept as-is; their expected refined positions are uniform)


def _frame_b64(width: int = FRAME_WIDTH) -> str:
    img = Image.new("RGB", (width, width), color=(90, 60, 40))
    buf = io.BytesIO()
    img.save(buf, format="JPEG")
    return base64.b64encode(buf.getvalue()).decode()


class FakeFace:
    def __init__(
        self, bbox: tuple[float, float, float, float], kps: np.ndarray | None = KPS
    ) -> None:
        self.bbox = np.asarray(bbox, dtype=np.float32)
        self.det_score = 0.99
        self.kps = kps
        self.normed_embedding = UNIT


class FakeRecognition:
    """Records how many crops each recognizer call received."""

    def __init__(self) -> None:
        self.calls: list[int] = []

    def get_feat(self, crops) -> np.ndarray:
        self.calls.append(len(crops))
        return np.stack([UNIT.copy() for _ in range(len(crops))])


class InsightFaceRecognition(FakeRecognition):
    """Mimics the real ``insightface`` ``ArcFaceONNX.get_feat`` contract.

    The installed recognizer wraps any non-list argument into a one-element
    list, so a stacked ndarray reaches OpenCV as a single four-dimensional
    image and ``cv2.dnn.blobFromImages`` rejects it. This fake fails the same
    way, which keeps the engine's call shape honest.
    """

    def get_feat(self, crops) -> np.ndarray:
        if not isinstance(crops, (list, tuple)):
            raise TypeError(
                "get_feat expects a list of aligned crops, "
                f"got a single {type(crops).__name__}"
            )
        for crop in crops:
            assert getattr(crop, "ndim", None) == 3, "each crop must be HxWxC"
        return super().get_feat(crops)


class FakeAnalysis:
    """Detects the configured boxes on the frame and one face per crop."""

    def __init__(self, frame_boxes, crop_faces: bool = True) -> None:
        self.frame_boxes = frame_boxes
        self.crop_faces = crop_faces
        self.models = {"recognition": FakeRecognition()}

    def get(self, img):
        if img.shape[1] == FRAME_WIDTH:
            return [FakeFace(box) for box in self.frame_boxes]
        # Every SMALL_BOXES entry upscales to the same expected position, so
        # the refinement face is uniform across crops.
        return [FakeFace(REFINED_BOX, kps=KPS)] if self.crop_faces else []


def _engine(analysis: FakeAnalysis, recognition_batch: int) -> FaceEngine:
    engine = FaceEngine(settings=FaceSettings(recognition_batch=recognition_batch))
    # Inject the fake session so no model is downloaded; the batching code under
    # test is the real one.
    engine._analysis = analysis
    return engine


def _cosine(a: list[float], b: list[float]) -> float:
    va, vb = np.asarray(a, dtype=float), np.asarray(b, dtype=float)
    return float(va @ vb / (np.linalg.norm(va) * np.linalg.norm(vb)))


def test_aligned_crops_are_chunked_by_the_configured_batch() -> None:
    analysis = FakeAnalysis(SMALL_BOXES)
    engine = _engine(analysis, recognition_batch=2)

    faces = engine.analyze(_frame_b64())

    assert len(faces) == 3
    # Three crops with a chunk size of two means two recognizer passes.
    assert analysis.models["recognition"].calls == [2, 1]
    for face in faces:
        assert face["embedding"] == pytest.approx(UNIT.tolist())


def test_refined_crops_reach_the_recognizer_as_a_list() -> None:
    analysis = FakeAnalysis(SMALL_BOXES)
    analysis.models["recognition"] = InsightFaceRecognition()
    engine = _engine(analysis, recognition_batch=32)

    faces = engine.analyze(_frame_b64())

    assert len(faces) == 3
    assert analysis.models["recognition"].calls == [3]


def test_batch_size_one_matches_the_batched_embeddings() -> None:
    single_analysis = FakeAnalysis(SMALL_BOXES)
    batched_analysis = FakeAnalysis(SMALL_BOXES)

    single = _engine(single_analysis, recognition_batch=1).analyze(_frame_b64())
    batched = _engine(batched_analysis, recognition_batch=32).analyze(_frame_b64())

    assert single_analysis.models["recognition"].calls == []
    assert batched_analysis.models["recognition"].calls == [3]
    for left, right in zip(single, batched):
        assert _cosine(left["embedding"], right["embedding"]) >= 0.99


def test_large_faces_keep_their_frame_embedding() -> None:
    analysis = FakeAnalysis([(0, 0, 100, 100)])
    engine = _engine(analysis, recognition_batch=32)

    faces = engine.analyze(_frame_b64())

    assert analysis.models["recognition"].calls == []
    assert faces[0]["embedding"] == pytest.approx(UNIT.tolist())


def test_a_crop_without_a_face_falls_back_to_the_frame_embedding() -> None:
    analysis = FakeAnalysis(SMALL_BOXES, crop_faces=False)
    engine = _engine(analysis, recognition_batch=32)

    faces = engine.analyze(_frame_b64())

    assert analysis.models["recognition"].calls == []
    assert faces[0]["embedding"] == pytest.approx(UNIT.tolist())
# ─── Bounded crop-prep prefetch (throughput change, task 5.1) ─────────────────


class _PrefetchScorer:
    """An occlusion scorer returning a fixed low coverage for every crop."""

    def __init__(self, coverage: float = 0.1) -> None:
        self._coverage = coverage

    def score_batch(self, crops) -> list[float]:
        return [self._coverage] * len(crops)


def _prefetch_engine(boxes, recognition_batch: int) -> FaceEngine:
    """A filter-mode engine with the prefetch-path fakes injected."""
    import test_occlusion_engine as occlusion_fakes

    engine = FaceEngine(
        settings=FaceSettings(occlusion_mode="filter", recognition_batch=recognition_batch)
    )
    engine._ensure_workers()
    worker = engine._workers[0]
    faces = [occlusion_fakes.FakeFace(box) for box in boxes]
    engine._analysis = FakeAnalysis([(int(b[0]), int(b[1]), int(b[2]), int(b[3])) for b in boxes])
    engine._det_analysis = occlusion_fakes.FakeDetAnalysis(faces)
    worker.occlusion = _PrefetchScorer()
    engine.worker = worker
    return engine


def test_prefetch_pool_results_match_the_sequential_path() -> None:
    """Results are identical with the prefetch pool enabled and disabled.

    The bounded pool prepares the next image's crops while the GPU runs the
    current one; the observable results (kept faces, boxes, embeddings) must
    not depend on the pool size, so the pool-enabled run is compared against
    the sequential per-image filter path.
    """
    import app.engine as engine_module

    boxes = [(20, 20, 120, 120), (140, 40, 220, 120)]
    images = [_frame_b64(), _frame_b64(), _frame_b64()]

    pooled = _prefetch_engine(boxes, recognition_batch=2)
    with_pool = pooled.analyze_batch_filter(images, pooled.worker)

    # Sequential reference: same engine shape, pool size forced to one.
    sequential = _prefetch_engine(boxes, recognition_batch=2)
    original = engine_module._PREFETCH_WORKERS
    engine_module._PREFETCH_WORKERS = 1
    try:
        without_pool = sequential.analyze_batch_filter(images, sequential.worker)
    finally:
        engine_module._PREFETCH_WORKERS = original

    assert len(with_pool) == len(without_pool) == 3
    for pooled_entry, sequential_entry in zip(with_pool, without_pool):
        assert len(pooled_entry) == len(sequential_entry)
        for face, reference in zip(pooled_entry, sequential_entry):
            assert face["x"] == pytest.approx(reference["x"])
            assert face["y"] == pytest.approx(reference["y"])
            assert face["width"] == pytest.approx(reference["width"])
            assert face["height"] == pytest.approx(reference["height"])
            assert face["embedding"] == pytest.approx(reference["embedding"])
            assert face["occlusion"] == pytest.approx(reference["occlusion"])