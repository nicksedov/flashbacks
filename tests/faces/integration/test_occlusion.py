"""Occlusion detection tests over the ``tests/dataset/faces/occluded`` photos.

The suite drives a live ``faces`` service over HTTP. Occlusion coverage is
only computed when the service runs with ``FACES_OCCLUSION_MODE=score`` (or
``filter``); with the shipped default ``off`` the whole module skips, because
the ``occlusion`` field is then legitimately absent. Start the service with:

    FACES_OCCLUSION_MODE=score make run-faces
"""

from __future__ import annotations

import pytest

from support import (
    OCCLUDED_DETECTED_PHOTOS,
    OCCLUDED_PHOTOS,
    describe_boxes,
)

#: The service must compute a coverage value for every analyzed face in this
#: mode; ``filter`` additionally drops strongly occluded faces before they
#: reach the response, so the module only runs against ``score``.
REQUIRED_OCCLUSION_MODE = "score"

#: Occlusion coverage of a clean portrait. The FaceOcc model is calibrated on
#: real photos; a clean face must stay clearly below the strong-occlusion
#: floor (0.50 for full-size faces, see ``app.config.OCCLUSION_COVERAGE_FLOOR``).
CLEAN_PORTRAIT_MAX_COVERAGE = 0.45


def _require_occlusion_scoring(service) -> None:
    """Skip the module when the service does not compute occlusion coverage."""
    health = service.health()
    mode = health.get("occlusionMode")
    if mode != REQUIRED_OCCLUSION_MODE:
        pytest.skip(
            f"faces service occlusion mode is {mode!r}, not {REQUIRED_OCCLUSION_MODE!r}: "
            "start it with FACES_OCCLUSION_MODE=score (or filter) to run these tests"
        )


@pytest.mark.parametrize("photo", OCCLUDED_PHOTOS)
def test_occluded_photo_is_analyzed_with_coverage(service, photo) -> None:
    """Every occluded photo either yields no face (detector miss) or a scored face.

    Heavy occlusion can push the face below the detector's confidence floor —
    that is a legitimate outcome, not a failure. What must hold is that any
    face the service *does* analyze carries a coverage value in [0, 1].
    """
    _require_occlusion_scoring(service)
    faces = service.analyze_file(photo)

    for face in faces:
        coverage = face.get("occlusion")
        assert coverage is not None, (
            f"{photo}: analyzed face carries no occlusion value although the "
            f"service runs in {REQUIRED_OCCLUSION_MODE!r} mode"
        )
        assert 0.0 <= float(coverage) <= 1.0, (
            f"{photo}: occlusion coverage {coverage} outside [0, 1]"
        )


@pytest.mark.parametrize("photo", OCCLUDED_DETECTED_PHOTOS)
def test_detected_occluded_photo_scores_above_a_clean_portrait(service, photo) -> None:
    """The occluded face scores above the clean-portrait ceiling.

    This is the behavioural core of the prefilter: a visible occluder must
    push the coverage up relative to an unobstructed face, otherwise the
    ``filter`` mode could never separate occluded from clean faces.
    """
    _require_occlusion_scoring(service)
    faces = service.analyze_file(photo)
    assert faces, f"{photo}: no face analyzed"

    occluded_coverage = max(float(face["occlusion"]) for face in faces if face.get("occlusion") is not None)

    clean_faces = service.analyze_file("faces/politicians/obama_front.jpg")
    clean_coverages = [
        float(face["occlusion"]) for face in clean_faces if face.get("occlusion") is not None
    ]
    assert clean_coverages, "faces/politicians/obama_front.jpg: no occlusion score on the clean portrait"
    clean_coverage = max(clean_coverages)

    assert clean_coverage <= CLEAN_PORTRAIT_MAX_COVERAGE, (
        f"faces/politicians/obama_front.jpg: clean coverage {clean_coverage:.3f} > "
        f"{CLEAN_PORTRAIT_MAX_COVERAGE}; the model no longer separates clean faces"
    )
    assert occluded_coverage > clean_coverage, (
        f"{photo}: occluded coverage {occluded_coverage:.3f} does not exceed the "
        f"clean portrait coverage {clean_coverage:.3f} — the occlusion signal is gone; "
        f"detections: {describe_boxes(faces)}"
    )


def test_health_reports_the_occlusion_configuration(service) -> None:
    """``/faces/health`` exposes the active occlusion mode and the coverage floors."""
    _require_occlusion_scoring(service)
    health = service.health()
    thresholds = health.get("thresholds", {})

    assert health.get("occlusionMode") == REQUIRED_OCCLUSION_MODE, (
        f"health occlusionMode missing or wrong: {health.get('occlusionMode')!r}"
    )
    assert "occlusionCoverageFloor" in thresholds, (
        f"health thresholds missing occlusionCoverageFloor: {thresholds}"
    )
    assert "occlusionCoverageFloorSmall" in thresholds, (
        f"health thresholds missing occlusionCoverageFloorSmall: {thresholds}"
    )
