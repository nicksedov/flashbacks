"""Preprocessing-variant engine tests (design D2).

``none`` must keep calling ``FaceAnalysis.get()`` exactly as today. The other
variants detect through a detection-only session and embed every aligned crop
explicitly (``manual``), optionally averaging in the horizontal mirror of the
crop (``flip-tta``). The fakes below make the numerics reproducible without
model weights: the fake recognizer maps a crop to a deterministic vector, so
"manual matches the per-face get_feat of the same crop" is a real assertion
about the code path, not about learned weights.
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
FULL_BOX = (40.0, 40.0, 200.0, 200.0)
# A horizontally symmetric 5-point landmark set: eyes and mouth are mirrored
# about the face centre, so yaw and roll are exactly zero.
KPS = np.array(
    [[80.0, 100.0], [160.0, 100.0], [120.0, 140.0], [90.0, 170.0], [150.0, 170.0]],
    dtype=np.float32,
)
UNIT = np.zeros(EMBEDDING_DIM)
UNIT[0] = 1.0


def _frame() -> np.ndarray:
    """A deterministic, horizontally *asymmetric* frame with a face-like blob."""
    rng = np.random.default_rng(7)
    img = rng.integers(0, 255, size=(FRAME_WIDTH, FRAME_WIDTH, 3), dtype=np.uint8)
    # A dark vertical bar left of centre makes the crop content flip-sensitive.
    img[:, 60:110] = 10
    return img


def _frame_b64() -> str:
    buf = io.BytesIO()
    Image.fromarray(_frame()).save(buf, format="PNG")
    return base64.b64encode(buf.getvalue()).decode()


def fake_feature(crop: np.ndarray) -> np.ndarray:
    """Deterministic flip-sensitive embedding of an aligned crop."""
    gray = np.asarray(crop, dtype=float).mean(axis=2)
    height, width = gray.shape
    weights = np.abs(gray - gray.mean()).sum(axis=0)
    xs = np.arange(width, dtype=float)
    centre_of_mass = (
        float((weights * xs).sum() / weights.sum()) if weights.sum() > 0 else width / 2.0
    )
    vector = np.zeros(EMBEDDING_DIM)
    vector[0] = gray.mean() / 255.0
    vector[1] = centre_of_mass / max(width - 1, 1)
    norm = float(np.linalg.norm(vector))
    return vector / norm if norm else vector


class RecordingRecognition:
    """Records every crop list and embeds crops with ``fake_feature``."""

    def __init__(self) -> None:
        self.calls: list[list[np.ndarray]] = []

    def get_feat(self, crops) -> np.ndarray:
        if not isinstance(crops, (list, tuple)):
            raise TypeError("get_feat expects a list of aligned crops")
        self.calls.append(list(crops))
        return np.stack([fake_feature(crop) for crop in crops])


class FullFakeAnalysis:
    """The InsightFace-internal session: its ``get`` must not run in variants."""

    def __init__(self) -> None:
        self.models = {"recognition": RecordingRecognition()}
        self.get_calls = 0

    def get(self, img):  # pragma: no cover - must never be called by variants
        self.get_calls += 1
        raise AssertionError("variant path must not call FaceAnalysis.get")


class DetectionOnlyAnalysis:
    """Returns landmarked detections without embeddings, like allowed_modules."""

    def __init__(self) -> None:
        self.get_calls = 0

    def get(self, img):
        self.get_calls += 1
        return [_DetFace()]


class _DetFace:
    def __init__(self) -> None:
        self.bbox = np.asarray(FULL_BOX, dtype=np.float32)
        self.det_score = 0.9
        self.kps = KPS
        # No normed_embedding: detection-only module set.


class LegacyFakeAnalysis:
    """Today's fake for the ``none`` path: detection + InsightFace embedding."""

    def __init__(self) -> None:
        self.models = {"recognition": RecordingRecognition()}
        self.get_calls = 0

    def get(self, img):
        self.get_calls += 1
        face = _DetFace()
        face.normed_embedding = UNIT
        return [face]


class RecordingDetAnalysis(DetectionOnlyAnalysis):
    """Detection-only fake that records calls for the no-touch assertion."""

    def __init__(self) -> None:
        super().__init__()
        self.touched = False

    def get(self, img):
        self.touched = True
        return super().get(img)


def _engine(preprocess: str, analysis, det_analysis) -> FaceEngine:
    engine = FaceEngine(settings=FaceSettings(preprocess=preprocess))
    engine._analysis = analysis
    engine._det_analysis = det_analysis
    return engine


def test_none_path_calls_get_exactly_as_today() -> None:
    analysis = LegacyFakeAnalysis()
    engine = _engine("none", analysis, RecordingDetAnalysis())

    faces = engine.analyze(_frame_b64())

    assert analysis.get_calls == 1
    assert len(faces) == 1
    # The embedding is InsightFace's own vector, byte for byte.
    assert faces[0]["embedding"] == pytest.approx(UNIT.tolist())
    assert 0.0 <= faces[0]["quality"] <= 1.0


def test_none_path_never_loads_the_detection_only_session() -> None:
    det = RecordingDetAnalysis()
    engine = _engine("none", LegacyFakeAnalysis(), det)

    engine.analyze(_frame_b64())

    assert not det.touched


def test_manual_embeddings_match_per_face_get_feat_of_the_same_crops() -> None:
    from insightface.utils import face_align

    analysis = FullFakeAnalysis()
    det = DetectionOnlyAnalysis()
    engine = _engine("manual", analysis, det)

    faces = engine.analyze(_frame_b64())

    assert det.get_calls == 1
    assert analysis.get_calls == 0  # the InsightFace-internal path is not used
    recognizer = analysis.models["recognition"]
    assert [len(c) for c in recognizer.calls] == [1]

    img = FaceEngine.decode_image(_frame_b64())
    expected_crop = np.asarray(face_align.norm_crop(img, landmark=KPS.astype(float)))
    assert recognizer.calls[0][0].shape == expected_crop.shape
    assert np.array_equal(recognizer.calls[0][0], expected_crop)
    assert faces[0]["embedding"] == pytest.approx(fake_feature(expected_crop).tolist())


def test_flip_tta_embedding_is_the_normalized_mean_of_the_two_vectors() -> None:
    from insightface.utils import face_align

    analysis = FullFakeAnalysis()
    engine = _engine("flip-tta", analysis, DetectionOnlyAnalysis())

    faces = engine.analyze(_frame_b64())

    recognizer = analysis.models["recognition"]
    # The crop passes twice (original + mirror).
    assert [len(c) for c in recognizer.calls] == [2]
    img = FaceEngine.decode_image(_frame_b64())
    crop = np.asarray(face_align.norm_crop(img, landmark=KPS.astype(float)))

    single = fake_feature(crop)
    mirrored = fake_feature(np.ascontiguousarray(crop[:, ::-1]))
    averaged = single + mirrored
    averaged = averaged / np.linalg.norm(averaged)
    assert faces[0]["embedding"] == pytest.approx(averaged.tolist(), abs=1e-9)


def test_flip_tta_of_a_symmetric_crop_equals_the_single_crop_embedding() -> None:
    # A horizontally symmetric fake crop: the mirror is the same image, so the
    # averaged vector equals the single-crop vector exactly.
    half = np.random.default_rng(3).integers(
        0, 255, size=(112, 56, 3), dtype=np.uint8
    )
    crop = np.ascontiguousarray(np.concatenate([half, half[:, ::-1]], axis=1))
    recognizer = RecordingRecognition()
    engine = FaceEngine(settings=FaceSettings(preprocess="flip-tta"))

    (embedding,) = engine._embed_aligned(recognizer, [crop], flip=True)

    assert [len(c) for c in recognizer.calls] == [2]
    assert embedding == pytest.approx(fake_feature(crop).tolist(), abs=1e-9)
    assert float(np.linalg.norm(embedding)) == pytest.approx(1.0, abs=1e-9)


def test_all_variant_embeddings_are_unit_norm() -> None:
    for variant in ("none", "manual", "flip-tta"):
        det = DetectionOnlyAnalysis()
        analysis = (
            LegacyFakeAnalysis() if variant == "none" else FullFakeAnalysis()
        )
        engine = _engine(variant, analysis, det)

        faces = engine.analyze(_frame_b64())

        for face in faces:
            norm = float(np.linalg.norm(face["embedding"]))
            assert norm == pytest.approx(1.0, abs=1e-9), variant
            assert 0.0 <= face["quality"] <= 1.0
