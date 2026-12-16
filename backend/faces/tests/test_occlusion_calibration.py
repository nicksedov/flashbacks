"""Occlusion calibration harness tests (task 2.3).

The harness reports coverage MAE, high-coverage recall and the clean-face
false-positive rate separately for the ``< 96 px`` and ``>= 96 px`` size bands,
accounts for hard negatives, and emits deterministic report output. These tests
inject a fake ONNX session that emits a predictable probability map, so every
metric is verifiable without a trained model or a real ONNX artifact.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import numpy as np
import pytest

from app.config import SMALL_FACE_WIDTH
from app.occlusion import CANVAS_SIZE, file_sha256
from tools.occlusion_calibration import (
    STRONG_OCCLUSION_FLOOR,
    WEAK_FACE_PX,
    _band_of,
    _band_metrics,
    _make_scorer,
    run_gallery,
    run_synthetic,
)


# ─── A deterministic fake ONNX session ───────────────────────────────────────


class _FakeSession:
    """Stands in for an onnxruntime session: returns a constant map per face.

    The model emits visible-face logits; this fake emits the constant visible
    logit that maps to a constant occlusion probability *occlusion* via
    ``1 - sigmoid(logit)``. The output is ``(N, 1, 256, 256)``, exactly the
    shape and semantics the scorer expects, so the calibration metrics are
    computed over a known, deterministic prediction.
    """

    def __init__(self, occlusion: float) -> None:
        # Invert 1 - sigmoid(logit) = occlusion -> logit = -log(occlusion/(1-occlusion)).
        p = min(max(occlusion, 1e-6), 1.0 - 1e-6)
        self._logit = float(-np.log(p / (1.0 - p)))

    def get_inputs(self):
        class _Input:
            name = "input"

        return [_Input()]

    def run(self, _names, feeds):
        batch = feeds["input"]
        count = batch.shape[0]
        maps = np.full((count, 1, CANVAS_SIZE, CANVAS_SIZE), self._logit, dtype=np.float32)
        return [maps]


def _fake_artifact(tmp_path: Path) -> Path:
    """A placeholder artifact file; the fake session means its bytes are unused."""
    path = tmp_path / "m.onnx"
    path.write_bytes(b"fake")
    return path


# ─── Size band helper ────────────────────────────────────────────────────────


def test_band_boundary_is_the_weak_face_px() -> None:
    assert _band_of(WEAK_FACE_PX - 1) == "small"
    assert _band_of(WEAK_FACE_PX) == "full"
    assert _band_of(WEAK_FACE_PX + 100) == "full"


def test_band_metrics_reports_both_bands_separately(tmp_path: Path) -> None:
    """Coverage MAE, recall and clean FP are computed per band."""
    model_path = _fake_artifact(tmp_path)
    scorer = _make_scorer(model_path, session=_FakeSession(0.3))

    # A clean face (truth 0.0) and a strongly occluded one (truth 0.8), both
    # full-size, scored by a model that always reports 0.3.
    crop_clean = np.zeros((CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)
    crop_occluded = np.full((CANVAS_SIZE, CANVAS_SIZE, 3), 200, dtype=np.uint8)
    samples = [
        (crop_clean, 0.0, float(WEAK_FACE_PX + 32), False),
        (crop_occluded, 0.8, float(WEAK_FACE_PX + 32), False),
    ]

    metrics = _band_metrics("full", samples, scorer)

    assert metrics.band == "full"
    assert metrics.sample_count == 2
    # MAE: |0.3-0.0| and |0.3-0.8| -> 0.4
    assert metrics.coverage_mae == pytest.approx(0.4, abs=1e-6)
    # The occluded face (truth >= 0.5) is scored 0.3 < 0.5 -> not recalled.
    assert metrics.high_coverage_recall == pytest.approx(0.0)
    # The clean face is scored 0.3 < 0.5 -> not a false positive.
    assert metrics.clean_face_fp_rate == pytest.approx(0.0)


def test_clean_face_above_floor_counts_as_false_positive(tmp_path: Path) -> None:
    """A clean face the model scores at/above the floor is an FP."""
    model_path = _fake_artifact(tmp_path)
    scorer = _make_scorer(model_path, session=_FakeSession(0.6))
    crop = np.zeros((CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)
    samples = [(crop, 0.0, float(WEAK_FACE_PX + 32), False)]

    metrics = _band_metrics("full", samples, scorer)

    assert metrics.clean_face_fp_rate == pytest.approx(1.0)


def test_hard_negatives_are_accounted(tmp_path: Path) -> None:
    """Hard negatives are counted and their FP contribution is visible."""
    model_path = _fake_artifact(tmp_path)
    scorer = _make_scorer(model_path, session=_FakeSession(0.7))
    crop = np.zeros((CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)
    samples = [
        (crop, 0.0, float(WEAK_FACE_PX + 32), True),  # hard negative, FP
        (crop, 0.0, float(WEAK_FACE_PX + 32), False),  # clean, FP
    ]

    metrics = _band_metrics("full", samples, scorer)

    assert metrics.hard_negative_count == 1
    assert metrics.hard_negative_fp_count == 1
    # Both faces are clean-ish and above the floor -> FP rate 1.0.
    assert metrics.clean_face_fp_rate == pytest.approx(1.0)


# ─── Synthetic ladder subcommand ─────────────────────────────────────────────


def test_synthetic_report_has_both_bands_and_deterministic_output(tmp_path: Path) -> None:
    model_path = _fake_artifact(tmp_path)
    session = _FakeSession(0.2)

    first = run_synthetic(model_path, seed=5, base_crops=2, session=session)
    second = run_synthetic(model_path, seed=5, base_crops=2, session=session)

    assert first == second  # deterministic report output
    assert set(first["bands"]) == {"small", "full"}
    for band in ("small", "full"):
        entry = first["bands"][band]
        assert set(entry) == {
            "band",
            "sampleCount",
            "coverageMae",
            "highCoverageRecall",
            "cleanFaceFpRate",
            "hardNegativeCount",
            "hardNegativeFpCount",
        }
        assert 0.0 <= entry["cleanFaceFpRate"] <= 1.0
        assert 0.0 <= entry["highCoverageRecall"] <= 1.0


# ─── Gallery manifest subcommand ─────────────────────────────────────────────


def _make_crop(path: Path, value: int) -> Path:
    from PIL import Image

    Image.fromarray(
        np.full((CANVAS_SIZE, CANVAS_SIZE, 3), value, dtype=np.uint8)
    ).save(path)
    return path


def test_gallery_report_smoke_run(tmp_path: Path) -> None:
    """A gallery manifest is scored and reported per band."""
    model_path = _fake_artifact(tmp_path)
    session = _FakeSession(0.25)
    crops = tmp_path / "crops"
    crops.mkdir()
    rows = []
    # One small clean face, one full-size strongly occluded face.
    small = _make_crop(crops / "small.png", 120)
    full = _make_crop(crops / "full.png", 90)
    rows.append({"path": str(small), "coverage": 0.0, "sizePx": 60.0})
    rows.append({"path": str(full), "coverage": 0.7, "sizePx": 140.0})
    manifest = tmp_path / "manifest.json"
    manifest.write_text(json.dumps(rows))

    report = run_gallery(model_path, manifest, session=session)

    assert report["kind"] == "gallery"
    assert report["bands"]["small"]["sampleCount"] == 1
    assert report["bands"]["full"]["sampleCount"] == 1
    # The model reports 0.25 everywhere: the 0.7-truth full face is missed.
    assert report["bands"]["full"]["highCoverageRecall"] == pytest.approx(0.0)


def test_gallery_manifest_hard_negative_included(tmp_path: Path) -> None:
    """A hard negative in the manifest is counted in the band."""
    model_path = _fake_artifact(tmp_path)
    session = _FakeSession(0.1)
    crops = tmp_path / "crops"
    crops.mkdir()
    hard = _make_crop(crops / "hard.png", 100)
    manifest = tmp_path / "manifest.json"
    manifest.write_text(
        json.dumps([{"path": str(hard), "coverage": 0.0, "sizePx": 120.0, "hardNegative": True}])
    )

    report = run_gallery(model_path, manifest, session=session)

    assert report["bands"]["full"]["hardNegativeCount"] == 1
    assert report["bands"]["full"]["hardNegativeFpCount"] == 0