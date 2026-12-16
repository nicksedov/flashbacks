"""Occlusion configuration tests (task 1.2).

``FACES_OCCLUSION_MODE`` selects the occlusion behaviour and defaults to ``off``
(the shipped default never loads the model). The calibrated coverage floors and
the model artifact identity are constants the service reads from here; this
suite pins the parsing contract (default, every mode, invalid fallback with a
warning) and the constant bounds.
"""

from __future__ import annotations

import logging

import pytest

from app.config import (
    OCCLUSION_COVERAGE_FLOOR,
    OCCLUSION_DEFAULT,
    OCCLUSION_MODES,
    OCCLUSION_MODEL_LICENSE,
    OCCLUSION_MODEL_SHA256,
    OCCLUSION_MODEL_SOURCE,
    OCCLUSION_MODEL_VERSION,
    OCCLUSION_SMALL_FACE_FLOOR,
    FaceSettings,
    occlusion_model_path,
)


def test_default_mode_is_off() -> None:
    settings = FaceSettings.from_env({})

    assert settings.occlusion_mode == "off"
    assert OCCLUSION_DEFAULT == "off"


@pytest.mark.parametrize("mode", OCCLUSION_MODES)
def test_every_mode_is_accepted(mode: str) -> None:
    settings = FaceSettings.from_env({"FACES_OCCLUSION_MODE": mode})

    assert settings.occlusion_mode == mode


def test_invalid_mode_falls_back_with_a_warning(caplog: pytest.LogCaptureFixture) -> None:
    with caplog.at_level(logging.WARNING, logger="faces.config"):
        settings = FaceSettings.from_env({"FACES_OCCLUSION_MODE": "nope"})

    assert settings.occlusion_mode == "off"
    assert "FACES_OCCLUSION_MODE" in caplog.text


def test_modes_tuple_contains_exactly_the_three_selectors() -> None:
    assert OCCLUSION_MODES == ("off", "score", "filter")


def test_coverage_floors_are_in_range() -> None:
    assert 0.0 < OCCLUSION_COVERAGE_FLOOR <= 1.0
    assert 0.0 < OCCLUSION_SMALL_FACE_FLOOR <= 1.0


def test_small_face_floor_is_at_least_the_full_size_floor() -> None:
    """A small crop is noisier, so its floor is never stricter."""
    assert OCCLUSION_SMALL_FACE_FLOOR >= OCCLUSION_COVERAGE_FLOOR


def test_model_constants_are_recorded() -> None:
    assert OCCLUSION_MODEL_VERSION == "faceocc_v1"
    assert len(OCCLUSION_MODEL_SHA256) == 64
    int(OCCLUSION_MODEL_SHA256, 16)  # must be a valid hex digest
    assert "mertakin/FaceOcc" in OCCLUSION_MODEL_SOURCE
    assert OCCLUSION_MODEL_LICENSE == "MIT"


def test_model_path_defaults_to_the_packaged_directory() -> None:
    path = occlusion_model_path({})

    assert path.name == f"{OCCLUSION_MODEL_VERSION}.onnx"
    assert path.parent.name == "models"


def test_model_path_accepts_an_env_override() -> None:
    path = occlusion_model_path({"FACES_OCCLUSION_MODEL_PATH": "/tmp/custom.onnx"})

    assert str(path) == "/tmp/custom.onnx"


def test_occlusion_mode_is_not_part_of_the_embedding_fingerprint() -> None:
    """Occlusion filtering never changes a kept face's embedding.

    Design D5: ``config_fingerprint`` is intentionally unchanged — enabling
    ``filter`` must not invalidate the gallery.
    """
    from app.config import config_fingerprint

    off = FaceSettings.from_env({"FACES_OCCLUSION_MODE": "off"})
    filtered = FaceSettings.from_env({"FACES_OCCLUSION_MODE": "filter"})

    assert config_fingerprint(off) == config_fingerprint(filtered)