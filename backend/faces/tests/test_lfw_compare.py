"""Hermetic tests for the paired variant comparison (design D5).

The synthetic score vectors make the statistics checkable by hand: an
identical pipeline must be insignificant with a zero-width confidence
interval, and a shifted candidate must be significant with a CI above zero,
deterministically under a fixed seed.
"""

from __future__ import annotations

from pathlib import Path

import numpy as np

from test_lfw_calibration import (
    ALICE_PORTRAIT,
    ALICE_PROFILE,
    BOB_PORTRAIT,
    FakeEngine,
    FakeOpener,
    fake_dataset,
    pairs_text,
)
from tools.lfw_calibration import (
    compare_variants,
    main,
    mcnemar_exact,
    parse_pairs,
)


def _pairs():
    return parse_pairs(pairs_text())


def _alice(cosine: float) -> np.ndarray:
    """Alice's images on the (e0, e1) plane at the given cosine to each other."""
    sine = float(np.sqrt(max(0.0, 1.0 - cosine * cosine)))
    return np.asarray([cosine, sine, 0.0])


def _bob() -> np.ndarray:
    """Bob orthogonal to every Alice vector, so different pairs score 0.0."""
    return np.asarray([0.0, 0.0, 1.0])


def _embeddings(alice_profile_similarity: float) -> dict[str, np.ndarray]:
    return {
        ALICE_PORTRAIT: _alice(1.0),
        ALICE_PROFILE: _alice(alice_profile_similarity),
        BOB_PORTRAIT: _bob(),
    }


def test_identical_pipelines_are_insignificant_with_a_zero_ci() -> None:
    pairs = _pairs()
    embeddings = _embeddings(alice_profile_similarity=0.9)

    result = compare_variants(pairs, embeddings, embeddings, threshold=0.25)

    assert result.p_value == 1.0
    assert result.baseline_only == 0 and result.candidate_only == 0
    assert result.both_correct == result.pairs
    assert (result.ci_low, result.ci_high) == (0.0, 0.0)


def test_shifted_candidate_is_significant_with_a_ci_above_zero() -> None:
    pairs = _pairs()
    baseline = _embeddings(alice_profile_similarity=0.2)  # same pairs below 0.25
    candidate = _embeddings(alice_profile_similarity=0.9)

    result = compare_variants(pairs, baseline, candidate, threshold=0.25)

    assert result.candidate_only > 0
    assert result.baseline_only == 0
    assert result.p_value < 0.05
    assert result.ci_low > 0.0
    assert result.candidate_accuracy > result.baseline_accuracy


def test_results_are_deterministic_under_a_fixed_seed() -> None:
    from tools.lfw_calibration import Pair

    # Five identities with different per-identity accuracy differences, so the
    # identity-resampled percentile really depends on the seed.
    pairs = [
        Pair(1, True, "lfw/A/A_0001.jpg", "lfw/A/A_0002.jpg"),
        Pair(1, True, "lfw/B/B_0001.jpg", "lfw/B/B_0002.jpg"),
        Pair(1, True, "lfw/C/C_0001.jpg", "lfw/C/C_0002.jpg"),
        Pair(1, True, "lfw/C/C_0003.jpg", "lfw/C/C_0004.jpg"),
        Pair(1, False, "lfw/D/D_0001.jpg", "lfw/E/E_0001.jpg"),
        Pair(1, False, "lfw/D/D_0002.jpg", "lfw/E/E_0002.jpg"),
        Pair(1, True, "lfw/E/E_0003.jpg", "lfw/E/E_0004.jpg"),
    ]
    baseline = {
        "lfw/A/A_0001.jpg": np.asarray([1.0, 0.0, 0.0]),
        "lfw/A/A_0002.jpg": _alice(0.9),
        "lfw/B/B_0001.jpg": np.asarray([1.0, 0.0, 0.0]),
        "lfw/B/B_0002.jpg": _alice(0.2),
        "lfw/C/C_0001.jpg": np.asarray([1.0, 0.0, 0.0]),
        "lfw/C/C_0002.jpg": _alice(0.2),
        "lfw/C/C_0003.jpg": np.asarray([1.0, 0.0, 0.0]),
        "lfw/C/C_0004.jpg": _alice(0.2),
        "lfw/D/D_0001.jpg": np.asarray([1.0, 0.0, 0.0]),
        "lfw/D/D_0002.jpg": np.asarray([1.0, 0.0, 0.0]),
        "lfw/E/E_0001.jpg": _alice(0.9),
        "lfw/E/E_0002.jpg": _alice(0.9),
        "lfw/E/E_0003.jpg": np.asarray([1.0, 0.0, 0.0]),
        "lfw/E/E_0004.jpg": _alice(0.2),
    }
    candidate = dict(baseline)
    for key in ("lfw/B/B_0002.jpg", "lfw/C/C_0002.jpg", "lfw/C/C_0004.jpg"):
        candidate[key] = _alice(0.9)
    candidate["lfw/E/E_0001.jpg"] = np.asarray([0.0, 1.0, 0.0])
    candidate["lfw/E/E_0002.jpg"] = np.asarray([0.0, 1.0, 0.0])

    first = compare_variants(
        pairs, baseline, candidate, threshold=0.25, runs=50, seed=7
    )
    second = compare_variants(
        pairs, baseline, candidate, threshold=0.25, runs=50, seed=7
    )

    assert first.as_dict() == second.as_dict()


def test_mcnemar_without_discordants_is_not_significant() -> None:
    assert mcnemar_exact(0, 0) == 1.0
    assert mcnemar_exact(4, 4) == 1.0


def test_compare_cli_reports_the_paired_statistics(tmp_path: Path) -> None:
    images = fake_dataset(tmp_path)
    baseline_vectors = {
        images[ALICE_PORTRAIT]: _alice(1.0).tolist(),
        images[ALICE_PROFILE]: _alice(1.0).tolist(),
        images[BOB_PORTRAIT]: _bob().tolist(),
    }
    candidate_vectors = {
        images[ALICE_PORTRAIT]: _alice(1.0).tolist(),
        images[ALICE_PROFILE]: _alice(1.0).tolist(),
        images[BOB_PORTRAIT]: _bob().tolist(),
    }
    engines = iter([baseline_vectors, candidate_vectors])
    factories: list[FakeEngine] = []

    def factory() -> FakeEngine:
        engine = FakeEngine(next(engines))
        factories.append(engine)
        return engine

    assert (
        main(
            ["calibrate", "--work-dir", str(tmp_path), "--keep", "--quiet"],
            opener=FakeOpener({}),
            engine_factory=factory,
        )
        == 0
    )
    assert (
        main(
            [
                "calibrate",
                "--work-dir",
                str(tmp_path),
                "--keep",
                "--quiet",
                "--variant",
                "manual",
            ],
            opener=FakeOpener({}),
            engine_factory=factory,
        )
        == 0
    )

    code = main(
        [
            "compare",
            "--work-dir",
            str(tmp_path),
            "--baseline",
            "none",
            "--candidate",
            "manual",
        ],
        opener=FakeOpener({}),
        engine_factory=factory,
        environ={},
    )

    assert code == 0
    assert len(factories) == 2


def test_compare_rejects_zero_bootstrap_runs(tmp_path: Path, capsys) -> None:
    code = main(
        [
            "compare",
            "--work-dir",
            str(tmp_path),
            "--candidate",
            "manual",
            "--runs",
            "0",
        ],
        opener=FakeOpener({}),
        engine_factory=lambda: FakeEngine({}),
        environ={},
    )

    assert code == 1
    assert "--runs must be at least 1" in capsys.readouterr().err


def test_preprocessing_ab_document_freezes_the_rule() -> None:
    """The A/B document states the pre-registered rule before any run."""
    document = (
        Path(__file__).resolve().parents[3] / "docs" / "faces" / "preprocessing-ab.md"
    )
    text = document.read_text(encoding="utf-8")

    assert "## Decision rule (frozen)" in text
    assert "## Recorded comparisons" in text
    assert "Holm" in text
    assert "p < 0.05" in text
    assert "1 pp" in text
    assert "0.20" in text
    assert "20%" in text
    assert "adopt" in text and "reject" in text
