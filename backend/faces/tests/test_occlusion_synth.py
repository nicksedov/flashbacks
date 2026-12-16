"""Synthetic occlusion generator tests (task 2.1).

The ladder must be seed-reproducible, sweep the 5-90% coverage range across the
occluder kinds and face regions, and carry exact ground-truth masks and coverage
that agree with the canonical oval.
"""

from __future__ import annotations

import numpy as np
import pytest

from app.occlusion import CANVAS_SIZE, CANONICAL_FACE_OVAL
from tools.occlusion_synth import (
    COVERAGE_LADDER,
    OCCLUDER_KINDS,
    REGIONS,
    generate_ladder,
    generate_sample,
    ground_truth_coverage,
)


def _base_crop(seed: int = 3) -> np.ndarray:
    rng = np.random.default_rng(seed)
    return rng.integers(0, 256, size=(CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)


def test_same_seed_reproduces_the_same_ladder() -> None:
    bases = [_base_crop(i) for i in range(2)]
    first = generate_ladder(bases, seed=42)
    second = generate_ladder(bases, seed=42)

    assert len(first) == len(second)
    for a, b in zip(first, second):
        assert np.array_equal(a.crop, b.crop)
        assert np.array_equal(a.mask, b.mask)
        assert a.coverage == pytest.approx(b.coverage)
        assert a.kind == b.kind
        assert a.region == b.region


def test_different_seeds_diverge() -> None:
    bases = [_base_crop(0)]
    first = generate_ladder(bases, seed=1)
    second = generate_ladder(bases, seed=2)

    assert not all(
        np.array_equal(a.crop, b.crop) for a, b in zip(first, second)
    )


def test_coverage_sweep_spans_the_ladder() -> None:
    bases = [_base_crop(i) for i in range(3)]
    samples = generate_ladder(bases, seed=7)

    coverages = np.array([s.coverage for s in samples])
    assert coverages.min() >= 0.0
    assert coverages.max() <= 1.0
    # The ladder targets span 5%-90%; the drawn coverage must reach both ends
    # of that range across the sample set.
    assert coverages.max() >= 0.85
    assert coverages.min() <= 0.10


def test_every_kind_and_region_appears() -> None:
    bases = [_base_crop(0)]
    samples = generate_ladder(bases, seed=5)

    assert {s.kind for s in samples} == set(OCCLUDER_KINDS)
    assert {s.region for s in samples} == set(REGIONS)


def test_mask_and_coverage_agree_with_the_canonical_oval() -> None:
    """The recorded coverage equals the exact ground truth of the mask."""
    bases = [_base_crop(1)]
    samples = generate_ladder(bases, seed=11)

    for sample in samples:
        assert sample.mask.shape == (CANVAS_SIZE, CANVAS_SIZE)
        assert sample.mask.dtype == np.bool_
        exact = ground_truth_coverage(sample.mask)
        assert sample.coverage == pytest.approx(exact, abs=1e-12)
        assert 0.0 <= sample.coverage <= 1.0


def test_occluder_is_actually_drawn_on_the_crop() -> None:
    """Where the mask is True, the crop differs from the base."""
    base = _base_crop(9)
    rng = np.random.default_rng(0)
    sample = generate_sample(base, rng, "solid", "eyes", 0.30)

    assert sample.mask.any()
    # The occluded pixels were overwritten (solid fill differs from the base).
    assert not np.array_equal(sample.crop[sample.mask], base[sample.mask])
    # Unoccluded pixels are untouched.
    assert np.array_equal(sample.crop[~sample.mask], base[~sample.mask])


def test_sample_carries_its_target() -> None:
    base = _base_crop(2)
    rng = np.random.default_rng(4)
    sample = generate_sample(base, rng, "dark_bar", "lower_face", 0.50)

    assert sample.target == 0.50
    assert sample.kind == "dark_bar"
    assert sample.region == "lower_face"