"""Variant-registry settings: defaults, env parsing, cache-identity mapping.

Covers the preprocessing-variant selector added for the preprocessing A/B
(``FACES_PREPROCESS`` / ``FACES_QUALITY_GATE``) and the variant-derived
embedding-cache identity ``preprocessing_version``.
"""

from __future__ import annotations

import logging

from app.config import (
    MERGE_EVIDENCE_DEFAULT,
    MERGE_EVIDENCE_VARIANTS,
    MODEL_NAME_DEFAULT,
    PREPROCESS_DEFAULT,
    PREPROCESS_VARIANTS,
    QUALITY_GATE_DEFAULT,
    QUALITY_GATE_VARIANTS,
    FaceSettings,
    config_fingerprint,
    preprocessing_version,
)


def test_default_variant_is_none() -> None:
    settings = FaceSettings.from_env({})

    assert settings.preprocess == PREPROCESS_DEFAULT == "none"
    assert settings.quality_gate == QUALITY_GATE_DEFAULT == "off"


def test_configured_variant_is_selected() -> None:
    settings = FaceSettings.from_env({"FACES_PREPROCESS": "flip-tta"})

    assert settings.preprocess == "flip-tta"


def test_unknown_variant_falls_back_with_warning(caplog) -> None:
    with caplog.at_level(logging.WARNING, logger="faces.config"):
        settings = FaceSettings.from_env({"FACES_PREPROCESS": "super-resolution"})

    assert settings.preprocess == "none"
    assert any("FACES_PREPROCESS" in record.message for record in caplog.records)


def test_quality_gate_is_configurable() -> None:
    settings = FaceSettings.from_env({"FACES_QUALITY_GATE": "on"})

    assert settings.quality_gate == "on"


def test_unknown_quality_gate_falls_back_with_warning(caplog) -> None:
    with caplog.at_level(logging.WARNING, logger="faces.config"):
        settings = FaceSettings.from_env({"FACES_QUALITY_GATE": "maybe"})

    assert settings.quality_gate == "off"
    assert any("FACES_QUALITY_GATE" in record.message for record in caplog.records)


def test_merge_evidence_defaults_to_strongest_mutual_link() -> None:
    """The widened merge rule ships as the default (design D3)."""
    settings = FaceSettings.from_env({})

    assert (
        settings.cluster_merge_evidence
        == MERGE_EVIDENCE_DEFAULT
        == "strongest-mutual-link"
    )


def test_merge_evidence_is_configurable() -> None:
    """``medoid`` restores the pre-change gate without a code change."""
    settings = FaceSettings.from_env({"FACES_CLUSTER_MERGE_EVIDENCE": "medoid"})

    assert settings.cluster_merge_evidence == "medoid"
    assert set(MERGE_EVIDENCE_VARIANTS) == {"medoid", "strongest-mutual-link"}


def test_unknown_merge_evidence_falls_back_with_warning(caplog) -> None:
    with caplog.at_level(logging.WARNING, logger="faces.config"):
        settings = FaceSettings.from_env({"FACES_CLUSTER_MERGE_EVIDENCE": "maybe"})

    assert settings.cluster_merge_evidence == MERGE_EVIDENCE_DEFAULT
    assert any("FACES_CLUSTER_MERGE_EVIDENCE" in record.message for record in caplog.records)


def test_preprocessing_version_per_variant_is_distinct() -> None:
    versions = {preprocessing_version(v) for v in PREPROCESS_VARIANTS}

    assert len(versions) == len(PREPROCESS_VARIANTS)


def test_none_variant_keeps_the_recorded_baseline_version() -> None:
    # The recorded baseline cache (verification-calibration.md) is keyed by
    # this exact string; changing it would invalidate 87 MB of vectors.
    assert preprocessing_version("none") == "analyze-largest-face-v1"


def test_variant_versions_follow_the_design_mapping() -> None:
    assert preprocessing_version("manual") == "manual-align-v2"
    assert preprocessing_version("flip-tta") == "flip-tta-v2"


def test_quality_gate_variants_are_registered() -> None:
    assert QUALITY_GATE_VARIANTS == ("off", "on")


def test_default_model_name_is_buffalo_l() -> None:
    settings = FaceSettings.from_env({})

    assert settings.model_name == MODEL_NAME_DEFAULT == "buffalo_l"


def test_configured_model_name_is_selected() -> None:
    settings = FaceSettings.from_env({"FACES_MODEL_NAME": "buffalo_xl"})

    assert settings.model_name == "buffalo_xl"


def test_blank_model_name_falls_back_to_the_default() -> None:
    settings = FaceSettings.from_env({"FACES_MODEL_NAME": "  "})

    assert settings.model_name == "buffalo_l"


def test_fingerprint_is_stable_for_identical_settings() -> None:
    first = config_fingerprint(FaceSettings.from_env({}))
    second = config_fingerprint(FaceSettings.from_env({}))

    assert first == second
    assert len(first) == 64


def test_fingerprint_changes_with_every_embedding_affecting_setting() -> None:
    base = config_fingerprint(FaceSettings.from_env({}))

    variants = [
        {"FACES_MODEL_NAME": "antelopev2"},
        {"FACES_PREPROCESS": "flip-tta"},
        {"FACES_MIN_CLUSTERABLE_FACE_PX": "64"},
        {"FACES_QUALITY_GATE": "on"},
    ]
    for env in variants:
        assert config_fingerprint(FaceSettings.from_env(env)) != base


def test_fingerprint_ignores_throughput_knobs() -> None:
    base = config_fingerprint(FaceSettings.from_env({}))
    scaled = FaceSettings.from_env(
        {"FACES_MAX_BATCH": "4", "FACES_RECOGNITION_BATCH": "8", "FACES_PROVIDERS": "cpu"}
    )

    assert config_fingerprint(scaled) == base
# ─── Stage-timing instrumentation (throughput change, task 6.1) ──────────────


def test_profile_stages_defaults_to_off() -> None:
    settings = FaceSettings.from_env({})

    assert settings.profile_stages == "off"


def test_profile_stages_is_configurable() -> None:
    settings = FaceSettings.from_env({"FACES_PROFILE_STAGES": "on"})

    assert settings.profile_stages == "on"


def test_unknown_profile_stages_falls_back_with_warning(caplog) -> None:
    with caplog.at_level(logging.WARNING, logger="faces.config"):
        settings = FaceSettings.from_env({"FACES_PROFILE_STAGES": "yes-please"})

    assert settings.profile_stages == "off"
    assert any("FACES_PROFILE_STAGES" in record.message for record in caplog.records)


def test_profile_stages_does_not_change_the_fingerprint() -> None:
    """The flag is a throughput-only knob: it must not invalidate the gallery."""
    base = config_fingerprint(FaceSettings.from_env({}))
    profiled = config_fingerprint(FaceSettings.from_env({"FACES_PROFILE_STAGES": "on"}))

    assert profiled == base