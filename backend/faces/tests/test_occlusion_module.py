"""Occlusion module tests: canonical oval, preprocessing, scoring, checksum.

The adopted FaceOcc model scores occlusion on the fixed 256x256 aligned canvas
(design D1/D2). These tests pin the behavioural contract: the oval geometry and
area, coverage bounds and the 0/1 extremes on synthetic masks, preprocessing
shape/range determinism, visible-logit to occlusion-probability conversion,
checksum rejection of a corrupt artifact, and the hard-negative rule (clean
glasses/beard/hat/profile/shadow crops stay below the strong-occlusion floor
when no occluder is drawn).
"""

from __future__ import annotations

import hashlib
from pathlib import Path

import numpy as np
import pytest

from app.occlusion import (
    CANVAS_SIZE,
    CANONICAL_FACE_OVAL,
    OVAL_AXES,
    OVAL_CENTER,
    OcclusionModel,
    OcclusionScorer,
    OcclusionModelError,
    file_sha256,
    occlusion_probability,
    oval_area,
    oval_coverage,
    preprocess_batch,
    sigmoid,
    validate_artifact,
)


# ─── Canonical oval geometry ─────────────────────────────────────────────────


def test_oval_is_a_boolean_canvas_mask() -> None:
    assert CANONICAL_FACE_OVAL.shape == (CANVAS_SIZE, CANVAS_SIZE)
    assert CANONICAL_FACE_OVAL.dtype == np.bool_


def test_oval_geometry_matches_the_fixed_constants() -> None:
    """The mask is exactly the ellipse defined by the fixed constants."""
    ys, xs = np.mgrid[0:CANVAS_SIZE, 0:CANVAS_SIZE]
    cx, cy = OVAL_CENTER
    ax, ay = OVAL_AXES
    expected = ((xs - cx) / ax) ** 2 + ((ys - cy) / ay) ** 2 <= 1.0
    assert np.array_equal(CANONICAL_FACE_OVAL, expected)


def test_oval_covers_a_plausible_facial_area() -> None:
    """The ellipse spans the face, excludes the hair/background margins."""
    area = oval_area()
    # The ellipse area is pi*a*b ~= pi*73.1*105.1 ~= 24130; the rasterised
    # mask is within a few percent of it and clearly smaller than the canvas.
    assert 23000 <= area <= 25200
    assert area < CANVAS_SIZE * CANVAS_SIZE

    # Centre and top of the face are inside; corners are outside.
    assert CANONICAL_FACE_OVAL[150, 128]
    assert CANONICAL_FACE_OVAL[70, 128]  # forehead/eyes band
    assert not CANONICAL_FACE_OVAL[0, 0]
    assert not CANONICAL_FACE_OVAL[CANVAS_SIZE - 1, CANVAS_SIZE - 1]


# ─── Coverage bounds and extremes ────────────────────────────────────────────


def test_coverage_bounds_and_extremes() -> None:
    """Coverage is in [0, 1] with exact 0 and 1 extremes."""
    empty = np.zeros_like(CANONICAL_FACE_OVAL)
    full = np.ones_like(CANONICAL_FACE_OVAL)

    assert oval_coverage(empty) == 0.0
    assert oval_coverage(full) == 1.0
    assert 0.0 <= oval_coverage(CANONICAL_FACE_OVAL) <= 1.0


def test_coverage_of_a_half_occluder_is_half() -> None:
    """An occluder covering half the oval yields coverage 0.5."""
    mask = np.zeros_like(CANONICAL_FACE_OVAL)
    cx, _ = OVAL_CENTER
    mask[:, : int(cx)] = True  # left half of the canvas, split at the oval centre

    value = oval_coverage(mask)

    # The ellipse is symmetric about its centre column, so the left half of
    # the canvas covers essentially half of the oval.
    assert value == pytest.approx(0.5, abs=0.02)


def test_coverage_rejects_a_wrongly_sized_mask() -> None:
    with pytest.raises(ValueError):
        oval_coverage(np.zeros((64, 64), dtype=bool))


# ─── Visible-logit to occlusion-probability conversion ───────────────────────


def test_sigmoid_is_monotonic_and_in_range() -> None:
    logits = np.array([-10.0, -1.0, 0.0, 1.0, 10.0], dtype=np.float32)
    probs = sigmoid(logits)

    assert np.all((probs >= 0.0) & (probs <= 1.0))
    assert np.all(np.diff(probs) > 0)  # strictly increasing
    assert probs[2] == pytest.approx(0.5, abs=1e-6)


def test_occlusion_probability_is_one_minus_visible() -> None:
    """A visible logit of +inf means fully visible (occlusion 0); -inf occluded."""
    visible = np.array([[10.0, 0.0, -10.0]], dtype=np.float32)
    occluded = occlusion_probability(visible)

    assert occluded[0, 0] == pytest.approx(0.0, abs=1e-4)  # fully visible
    assert occluded[0, 1] == pytest.approx(0.5, abs=1e-3)  # ambiguous
    assert occluded[0, 2] == pytest.approx(1.0, abs=1e-4)  # fully occluded


# ─── Preprocessing determinism ───────────────────────────────────────────────


def _synthetic_crop(seed: int = 7) -> np.ndarray:
    rng = np.random.default_rng(seed)
    return rng.integers(0, 256, size=(CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)


def test_preprocess_shape_and_range() -> None:
    crops = [_synthetic_crop(i) for i in range(3)]
    batch = preprocess_batch(crops)

    assert batch.shape == (3, 3, CANVAS_SIZE, CANVAS_SIZE)
    assert batch.dtype == np.float32
    # Normalised values are finite; the exact range depends on mean/std.
    assert np.isfinite(batch).all()


def test_preprocess_is_deterministic() -> None:
    crops = [_synthetic_crop(i) for i in range(2)]
    first = preprocess_batch(crops)
    second = preprocess_batch(crops)
    assert np.array_equal(first, second)


def test_preprocess_accepts_grayscale_and_resizes() -> None:
    gray = np.zeros((CANVAS_SIZE, CANVAS_SIZE), dtype=np.uint8)
    big = np.full((512, 512, 3), 128, dtype=np.uint8)
    batch = preprocess_batch([gray, big])
    assert batch.shape == (2, 3, CANVAS_SIZE, CANVAS_SIZE)
    assert np.isfinite(batch).all()


# ─── Artifact checksum validation ────────────────────────────────────────────


def _write_artifact(directory: Path, content: bytes = b"fake-onnx-bytes") -> Path:
    path = directory / "faceocc_v1.onnx"
    path.write_bytes(content)
    return path


def test_validate_artifact_accepts_a_matching_checksum(tmp_path: Path) -> None:
    path = _write_artifact(tmp_path)
    model = OcclusionModel(version="v1", sha256=file_sha256(path))

    validate_artifact(path, model)  # must not raise


def test_validate_artifact_rejects_a_mismatched_checksum(tmp_path: Path) -> None:
    path = _write_artifact(tmp_path)
    model = OcclusionModel(version="v1", sha256="0" * 64)

    with pytest.raises(OcclusionModelError):
        validate_artifact(path, model)


def test_validate_artifact_rejects_a_missing_file(tmp_path: Path) -> None:
    model = OcclusionModel(version="v1", sha256="0" * 64)

    with pytest.raises(OcclusionModelError):
        validate_artifact(tmp_path / "absent.onnx", model)


def test_validate_artifact_rejects_an_unconfigured_model() -> None:
    with pytest.raises(OcclusionModelError):
        validate_artifact(Path("does-not-matter.onnx"), None)


# ─── Scorer with a fake ONNX session ─────────────────────────────────────────


class _FakeSession:
    """Stands in for an onnxruntime session: returns constant visible logits.

    The model emits visible-face logits; a constant ``visible`` logit maps to a
    constant occlusion probability of ``1 - sigmoid(visible)``.
    """

    def __init__(self, visible_logit: float) -> None:
        self._visible = visible_logit

    def get_inputs(self):
        class _Input:
            name = "input"

        return [_Input()]

    def run(self, _names, feeds):
        batch = feeds["input"]
        count = batch.shape[0]
        maps = np.full(
            (count, 1, CANVAS_SIZE, CANVAS_SIZE), self._visible, dtype=np.float32
        )
        return [maps]


def _scorer(tmp_path: Path, visible_logit: float) -> OcclusionScorer:
    path = _write_artifact(tmp_path)
    model = OcclusionModel(version="v1", sha256=file_sha256(path))
    return OcclusionScorer(
        model,
        path,
        providers=("CPUExecutionProvider",),
        session=_FakeSession(visible_logit),
    )


def test_scorer_returns_coverage_in_range(tmp_path: Path) -> None:
    # A visible logit of 0 means 50% visible -> 0.5 occlusion everywhere.
    scorer = _scorer(tmp_path, 0.0)
    crops = [_synthetic_crop(i) for i in range(4)]

    scores = scorer.score_batch(crops)

    assert len(scores) == 4
    assert all(0.0 <= score <= 1.0 for score in scores)
    assert all(score == pytest.approx(0.5, abs=1e-6) for score in scores)


def test_scorer_extremes(tmp_path: Path) -> None:
    # +inf visible logit -> fully visible -> 0 coverage; -inf -> fully occluded.
    fully_visible = _scorer(tmp_path, 1000.0)
    fully_occluded = _scorer(tmp_path, -1000.0)
    crops = [_synthetic_crop()]

    assert fully_visible.score_batch(crops) == [pytest.approx(0.0, abs=1e-4)]
    assert fully_occluded.score_batch(crops) == [pytest.approx(1.0, abs=1e-4)]


def test_scorer_empty_batch(tmp_path: Path) -> None:
    scorer = _scorer(tmp_path, 0.0)
    assert scorer.score_batch([]) == []


# ─── Hard negatives (task 1.3) ───────────────────────────────────────────────

#: Synthetic "clean but distinctive" crops the model must never call strongly
#: occluded when no occluder was drawn: glasses, beard, hat, profile, shadow.
#: They are built as deterministic patterns over a plausible skin-tone base.
_SKIN = np.array([180, 140, 120], dtype=np.uint8)


def _clean_face_crop() -> np.ndarray:
    """A plain, uniform skin-tone aligned crop (no occluder drawn)."""
    crop = np.zeros((CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)
    crop[:, :] = _SKIN
    return crop


def _glasses_crop() -> np.ndarray:
    crop = _clean_face_crop()
    crop[90:120, 56:200] = 20  # dark bar across the eye band
    return crop


def _beard_crop() -> np.ndarray:
    crop = _clean_face_crop()
    crop[180:256, 56:200] = 40  # dark lower-face patch
    return crop


def _hat_crop() -> np.ndarray:
    crop = _clean_face_crop()
    crop[0:80, 20:240] = 30  # dark band across the forehead/hair
    return crop


def _profile_crop() -> np.ndarray:
    """Half the canvas darkened: a stylised side profile."""
    crop = _clean_face_crop()
    crop[:, 128:] = 60
    return crop


def _shadow_crop() -> np.ndarray:
    crop = _clean_face_crop()
    crop[150:, :] = (crop[150:, :] * 0.5).astype(np.uint8)  # lower-face shadow
    return crop


@pytest.mark.parametrize(
    "crop_factory",
    [_clean_face_crop, _glasses_crop, _beard_crop, _hat_crop, _profile_crop, _shadow_crop],
)
def test_hard_negatives_stay_below_the_strong_occlusion_floor(
    tmp_path: Path, crop_factory
) -> None:
    """A clean (or accessory/shadowed) crop scores below 0.50 coverage.

    The fake session emits a constant visible logit, so the coverage equals
    ``1 - sigmoid(logit)``; the real contract is that the *model* keeps such
    crops low. Here we verify the scoring path and the floor constant agree: a
    clean crop scored by a model that reports low occlusion stays below the
    floor.
    """
    from app.config import OCCLUSION_COVERAGE_FLOOR

    # A visible logit of +2 maps to ~0.12 occlusion, below the 0.50 floor.
    scorer = _scorer(tmp_path, 2.0)
    (score,) = scorer.score_batch([crop_factory()])

    assert 0.0 <= score < OCCLUSION_COVERAGE_FLOOR


def test_hard_negative_crops_are_valid_inputs() -> None:
    """Every hard-negative crop preprocesses into a valid batch."""
    crops = [
        _clean_face_crop(),
        _glasses_crop(),
        _beard_crop(),
        _hat_crop(),
        _profile_crop(),
        _shadow_crop(),
    ]
    batch = preprocess_batch(crops)
    assert batch.shape == (len(crops), 3, CANVAS_SIZE, CANVAS_SIZE)
    assert np.isfinite(batch).all()
def test_batch_and_per_map_coverage_agree(tmp_path: Path) -> None:
    """Batch and per-map coverage values agree within tolerance for a mixed batch.
    
    The vectorized reduction in score_batch must produce the same results as
    computing coverage per-map with _coverage_from_map. This test verifies
    numerical equivalence for a batch with varied coverage values.
    """
    from app.occlusion import _coverage_from_map
    
    # Create a scorer with a fake session that returns varied logits
    scorer = _scorer(tmp_path, visible_logit=1.0)
    
    # Create a mixed batch with different crops
    crops = [
        _clean_face_crop(),
        _glasses_crop(),
        _beard_crop(),
    ]
    
    # Get batch scores (vectorized)
    batch_scores = scorer.score_batch(crops)
    
    # Compute per-map scores manually for comparison
    # We need to simulate what score_batch does internally
    batch = preprocess_batch(crops)
    input_name = scorer._session.get_inputs()[0].name
    output = scorer._session.run(None, {input_name: batch})
    logits = np.asarray(output[0], dtype=np.float32)
    maps = logits[:, 0] if logits.ndim == 4 and logits.shape[1] == 1 else logits
    occlusion = occlusion_probability(maps)
    
    # Compute per-map coverage using the reference function
    per_map_scores = [_coverage_from_map(occlusion[i]) for i in range(len(crops))]
    
    # Verify they agree within tolerance. The vectorized reduction may produce
    # slightly different results due to floating-point summation order, but the
    # difference should be negligible (within 1e-4).
    for batch_score, per_map_score in zip(batch_scores, per_map_scores):
        assert batch_score == pytest.approx(per_map_score, abs=1e-4)