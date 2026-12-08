"""Deterministic quality-score tests (design D3).

The score is computed for every analyzed face from the aligned crop
(Laplacian-variance sharpness), its landmarks (yaw/roll pose) and the
detection confidence. These fake-crop tests pin the behavioural contract:
sharp scores above blurred, the score is invariant under a horizontal flip,
it stays in ``[0, 1]``, and adding it never changes the embedding.
"""

from __future__ import annotations

import base64
import io

import numpy as np
import pytest
from PIL import Image

from app.config import EMBEDDING_DIM, FaceSettings
from app.engine import FaceEngine

#: Symmetric landmarks: yaw and roll are exactly zero, so pose is neutral and
#: the sharpness term alone orders the comparisons below.
KPS = np.array(
    [[40.0, 56.0], [72.0, 56.0], [56.0, 72.0], [46.0, 88.0], [66.0, 88.0]],
    dtype=np.float64,
)
UNIT = np.zeros(EMBEDDING_DIM)
UNIT[0] = 1.0


def _noisy_crop(seed: int = 11) -> np.ndarray:
    """A high-frequency 112x112 crop: strong Laplacian variance."""
    rng = np.random.default_rng(seed)
    return rng.integers(0, 255, size=(112, 112, 3), dtype=np.uint8)


def _blurred(crop: np.ndarray) -> np.ndarray:
    import cv2

    return cv2.GaussianBlur(crop, (21, 21), 0)


def test_sharp_scores_above_blurred() -> None:
    sharp = _noisy_crop()
    blurred = _blurred(sharp)

    high = FaceEngine._face_quality(sharp, KPS, 0.9, 112.0)
    low = FaceEngine._face_quality(blurred, KPS, 0.9, 112.0)

    assert high > low


def test_score_is_flip_invariant() -> None:
    crop = _noisy_crop(seed=5)
    mirrored = np.ascontiguousarray(crop[:, ::-1])

    forward = FaceEngine._face_quality(crop, KPS, 0.9, 112.0)
    flipped = FaceEngine._face_quality(mirrored, KPS, 0.9, 112.0)

    assert forward == pytest.approx(flipped, abs=1e-9)


def test_score_stays_in_range() -> None:
    assert 0.0 <= FaceEngine._face_quality(_noisy_crop(), KPS, 0.9, 112.0) <= 1.0
    assert 0.0 <= FaceEngine._face_quality(np.zeros((112, 112, 3)), KPS, 0.0, 112.0) <= 1.0
    assert 0.0 <= FaceEngine._face_quality(_noisy_crop(), None, 1.0, 112.0) <= 1.0


def test_pose_penalises_an_off_centre_nose() -> None:
    crop = _noisy_crop()
    centred = FaceEngine._face_quality(crop, KPS, 0.9, 112.0)
    turned = KPS.copy()
    turned[2, 0] += 24.0  # nose tip shifted toward the right eye
    off_pose = FaceEngine._face_quality(crop, turned, 0.9, 112.0)

    assert off_pose < centred


def test_degenerate_inputs_score_zero() -> None:
    assert FaceEngine._face_quality(np.zeros((0, 0, 3)), KPS, 0.9, 40.0) == 0.0
    assert FaceEngine._face_quality(_noisy_crop(), KPS, 0.9, 0.0) == 0.0


class FakeFace:
    def __init__(self) -> None:
        self.bbox = np.asarray([20.0, 20.0, 120.0, 120.0], dtype=np.float32)
        self.det_score = 0.99
        self.kps = np.asarray(
            [[50.0, 60.0], [90.0, 60.0], [70.0, 80.0], [55.0, 100.0], [85.0, 100.0]],
            dtype=np.float32,
        )
        self.normed_embedding = UNIT


class FakeAnalysis:
    def __init__(self) -> None:
        self.models: dict = {}

    def get(self, img):
        return [FakeFace()]


def _frame_b64() -> str:
    rng = np.random.default_rng(9)
    img = rng.integers(0, 255, size=(160, 160, 3), dtype=np.uint8)
    buf = io.BytesIO()
    Image.fromarray(img).save(buf, format="PNG")
    return base64.b64encode(buf.getvalue()).decode()


def test_quality_rides_the_description_without_touching_the_embedding() -> None:
    engine = FaceEngine(settings=FaceSettings())
    engine._analysis = FakeAnalysis()  # no model download; the code path is real

    (face,) = engine.analyze(_frame_b64())

    assert face["embedding"] == pytest.approx(UNIT.tolist())
    assert 0.0 <= face["quality"] <= 1.0
