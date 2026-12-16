"""Deterministic synthetic occlusion generator (evaluation-only, design D4).

Procedural occluders — solid, textured, skin-toned and dark-bar fills over the
eyes, mouth, lower face, half face and random regions — are drawn on own-gallery
aligned face crops. Every sample carries its exact ground-truth mask and
coverage (the share of the canonical face oval the occluder covers), and the
generation is seed-reproducible: the same seed and base faces produce identical
crops, masks and coverage values.

This generator is **evaluation-only**: it produces the calibration ladder the
adopted open-weights model is scored against. It is never used to train a model
(design D3/D4 — no model training). It only needs numpy, which the service
already ships.

The canvas geometry is expressed as fractions of :data:`app.occlusion.CANVAS_SIZE`
so the ladder stays correct on any aligned canvas size.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Sequence

import numpy as np

from app.occlusion import CANVAS_SIZE, CANONICAL_FACE_OVAL, OVAL_AXES, OVAL_CENTER

#: Oval coverage targets the ladder sweeps (design D3: 5-90%).
COVERAGE_LADDER = (0.05, 0.10, 0.15, 0.20, 0.30, 0.40, 0.50, 0.60, 0.70, 0.80, 0.90)

#: Occluder kinds (design D3): solid colour, noise/texture fill, skin tone
#: sampled from the face, and a dark bar.
OCCLUDER_KINDS = ("solid", "textured", "skin", "dark_bar")

#: Face regions an occluder is placed over (design D3).
REGIONS = ("eyes", "mouth", "lower_face", "half_face", "random")

#: Skin-tone palette sampled from the face for the ``skin`` kind.
_SKIN_TONES = ((180, 140, 120), (200, 160, 130), (160, 120, 100), (140, 100, 80))

#: Region boxes as fractions of the canvas (x1, y1, x2, y2), derived from the
#: canonical oval geometry so they scale with the canvas size. Eyes sit in the
#: upper third of the oval, mouth/lower face in the lower half.
_EYES_FRAC = (0.21, 0.34, 0.79, 0.52)
_MOUTH_FRAC = (0.29, 0.66, 0.71, 0.86)
_LOWER_FACE_FRAC = (0.18, 0.59, 0.82, 0.98)
_HALF_FRAC = 0.5
_RANDOM_SPAN_FRAC = (0.30, 0.60)


def _frac_box(frac: tuple[float, float, float, float]) -> tuple[int, int, int, int]:
    """An integer canvas box (x1, y1, x2, y2) from fractional coordinates."""
    x1 = int(round(frac[0] * CANVAS_SIZE))
    y1 = int(round(frac[1] * CANVAS_SIZE))
    x2 = int(round(frac[2] * CANVAS_SIZE))
    y2 = int(round(frac[3] * CANVAS_SIZE))
    return (x1, y1, x2, y2)


def _oval_pixel_count() -> int:
    return int(CANONICAL_FACE_OVAL.sum())


def _region_box(region: str, rng: np.random.Generator) -> tuple[int, int, int, int]:
    """A bounding box over the canvas for *region* (x1, y1, x2, y2)."""
    if region == "eyes":
        return _frac_box(_EYES_FRAC)
    if region == "mouth":
        return _frac_box(_MOUTH_FRAC)
    if region == "lower_face":
        return _frac_box(_LOWER_FACE_FRAC)
    if region == "half_face":
        # Left or right half, chosen deterministically by the rng.
        if rng.random() < 0.5:
            return (0, 0, int(CANVAS_SIZE * _HALF_FRAC), CANVAS_SIZE)
        return (int(CANVAS_SIZE * _HALF_FRAC), 0, CANVAS_SIZE, CANVAS_SIZE)
    # random region: a 30-60% patch at a random position.
    lo, hi = _RANDOM_SPAN_FRAC
    span = int(rng.integers(int(lo * CANVAS_SIZE), int(hi * CANVAS_SIZE)))
    x1 = int(rng.integers(0, CANVAS_SIZE - span))
    y1 = int(rng.integers(0, CANVAS_SIZE - span))
    return (x1, y1, x1 + span, y1 + span)


def _fill_occluder(
    kind: str,
    shape: tuple[int, int],
    rng: np.random.Generator,
    base_crop: np.ndarray,
) -> np.ndarray:
    """The RGB fill of an occluder of *shape* for *kind*."""
    height, width = shape
    if kind == "solid":
        colour = tuple(int(v) for v in rng.integers(0, 256, size=3))
        return np.full((height, width, 3), colour, dtype=np.uint8)
    if kind == "textured":
        return rng.integers(0, 256, size=(height, width, 3), dtype=np.uint8)
    if kind == "skin":
        tone = _SKIN_TONES[int(rng.integers(0, len(_SKIN_TONES)))]
        return np.full((height, width, 3), tone, dtype=np.uint8)
    # dark_bar
    return np.full((height, width, 3), 20, dtype=np.uint8)


def _scale_mask_to_coverage(
    mask: np.ndarray,
    target: float,
) -> np.ndarray:
    """Erode a drawn mask until its oval coverage is at most *target*.

    The mask is peeled from its outermost rows/columns one pixel at a time
    (alternating axis), which keeps the drawn shape, stays deterministic and
    lands close to the target instead of overshooting down by half. The
    returned mask is a subset of the input, so the caller draws the fill only
    where it is True and the crop and mask stay in exact agreement.
    """
    current = float((CANONICAL_FACE_OVAL & mask).sum()) / _oval_pixel_count()
    if current <= target:
        return mask
    result = mask.copy()
    # Peel outermost rows then columns, alternating, until the target is met.
    # Each peel removes one pixel line, so the coverage decreases in fine steps.
    while current > target:
        ys, xs = np.where(result)
        if len(ys) == 0:
            break
        y_min, y_max = int(ys.min()), int(ys.max())
        x_min, x_max = int(xs.min()), int(xs.max())
        # Peel the longer axis first to keep the shape roughly square.
        if (y_max - y_min) >= (x_max - x_min):
            if (y_max - y_min) <= 1:
                break
            result[y_min, :] = False
            result[y_max, :] = False
        else:
            if (x_max - x_min) <= 1:
                break
            result[:, x_min] = False
            result[:, x_max] = False
        current = float((CANONICAL_FACE_OVAL & result).sum()) / _oval_pixel_count()
    return result


def generate_sample(
    base_crop: np.ndarray,
    rng: np.random.Generator,
    kind: str,
    region: str,
    target: float,
) -> "OcclusionSample":
    """Draw one procedural occluder on *base_crop* toward *target* coverage.

    The occluder box is grown until it covers the target, then the mask is
    eroded to at most the target, and the fill is drawn **only where the mask
    is True** — so every masked pixel carries the occluder colour and every
    unmasked pixel stays untouched, and the mask marks exactly the drawn
    region. The fill is generated once over the full canvas for determinism.
    """
    crop = np.array(base_crop, dtype=np.uint8, copy=True)
    mask = np.zeros((CANVAS_SIZE, CANVAS_SIZE), dtype=bool)

    box = _region_box(region, rng)
    x1, y1, x2, y2 = box
    fill = _fill_occluder(kind, (CANVAS_SIZE, CANVAS_SIZE), rng, crop)

    # Grow the box outward (4 px per side) until it covers the target.
    current = float((CANONICAL_FACE_OVAL & _box_mask(x1, y1, x2, y2)).sum()) / _oval_pixel_count()
    while current < target and (x1 > 0 or y1 > 0 or x2 < CANVAS_SIZE or y2 < CANVAS_SIZE):
        ny1 = max(0, y1 - 4)
        nx1 = max(0, x1 - 4)
        ny2 = min(CANVAS_SIZE, y2 + 4)
        nx2 = min(CANVAS_SIZE, x2 + 4)
        if (ny1, nx1, ny2, nx2) == (y1, x1, y2, x2):
            break
        x1, y1, x2, y2 = nx1, ny1, nx2, ny2
        current = float((CANONICAL_FACE_OVAL & _box_mask(x1, y1, x2, y2)).sum()) / _oval_pixel_count()

    # Erode the box mask to at most the target, then draw only there.
    mask = _scale_mask_to_coverage(_box_mask(x1, y1, x2, y2), target)
    crop[mask] = fill[mask]
    coverage = float((CANONICAL_FACE_OVAL & mask).sum()) / _oval_pixel_count()
    return OcclusionSample(
        crop=crop,
        mask=mask,
        coverage=coverage,
        kind=kind,
        region=region,
        target=target,
    )


def _box_mask(x1: int, y1: int, x2: int, y2: int) -> np.ndarray:
    """Boolean canvas mask of the axis-aligned box (x1, y1, x2, y2)."""
    mask = np.zeros((CANVAS_SIZE, CANVAS_SIZE), dtype=bool)
    mask[y1:y2, x1:x2] = True
    return mask


@dataclass(frozen=True)
class OcclusionSample:
    """One synthetic occlusion sample with its exact ground truth."""

    #: The occluded canvas-sized x3 crop (uint8 RGB).
    crop: np.ndarray
    #: Boolean mask over the canvas: ``True`` where the occluder was drawn.
    mask: np.ndarray
    #: Ground-truth coverage: the share of the canonical oval the mask covers.
    coverage: float
    #: The occluder kind that produced this sample.
    kind: str
    #: The face region the occluder was placed over.
    region: str
    #: The requested coverage target of the ladder step.
    target: float


def generate_ladder(
    base_crops: Sequence[np.ndarray],
    seed: int = 0,
    coverage_targets: Sequence[float] = COVERAGE_LADDER,
    kinds: Sequence[str] = OCCLUDER_KINDS,
    regions: Sequence[str] = REGIONS,
) -> list[OcclusionSample]:
    """The deterministic synthetic occlusion ladder (design D3).

    For every base crop, every coverage target, every occluder kind and every
    region one sample is drawn. The same *seed* and *base_crops* always produce
    identical crops, masks and coverage values.
    """
    rng = np.random.default_rng(seed)
    samples: list[OcclusionSample] = []
    for crop in base_crops:
        for target in coverage_targets:
            for kind in kinds:
                for region in regions:
                    samples.append(generate_sample(crop, rng, kind, region, target))
    return samples


def ground_truth_coverage(mask: np.ndarray) -> float:
    """Coverage of *mask* against the canonical oval (exact, no model)."""
    return float((CANONICAL_FACE_OVAL & mask.astype(bool)).sum()) / _oval_pixel_count()
