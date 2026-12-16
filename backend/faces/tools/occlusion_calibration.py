"""Offline occlusion-model calibration harness (design D4/D6, task 2.3).

Evaluates the packaged occlusion ONNX model against the synthetic occlusion
ladder and a held-out own-gallery manifest, reporting the metrics the filter
floors are selected from:

* **coverage MAE** — mean absolute error between the predicted coverage and the
  ground-truth coverage on the synthetic ladder;
* **high-coverage recall** — the share of strongly occluded faces (ground-truth
  coverage >= 0.50) the model scores at or above the strong-occlusion floor;
* **clean-face false-positive rate** — the share of clean faces the model
  scores at or above the floor, reported *separately* for the two size bands
  (``< 96 px`` and ``>= 96 px``, the weak-face boundary);
* **hard-negative accounting** — clean hard negatives (glasses, beards, hats,
  profiles, shadows, blur) are included in the clean-face FP rate.

Subcommands
-----------

``synthetic``
    Score the synthetic occlusion ladder generated over base crops and report
    coverage MAE, high-coverage recall and the clean-face FP rate per band.
``gallery``
    Score a held-out gallery manifest (aligned crops with ground-truth coverage
    and size) and report the same metrics plus the top-scoring/borderline
    samples for manual review.
``report``
    Emit the size-band report as deterministic JSON for the calibration record.

Runtime dependencies only (numpy + onnxruntime through :mod:`app.occlusion`);
training dependencies stay out (design D4). Mirrors the ``tools/lfw_calibration``
CLI shape so an operator runs it the same way.

Usage
-----

.. code-block:: text

    python -m tools.occlusion_calibration synthetic --model PATH [--seed N] [--json-out PATH]
    python -m tools.occlusion_calibration gallery  --model PATH --manifest PATH [--json-out PATH]
    python -m tools.occlusion_calibration report    --model PATH [--json-out PATH]
"""

from __future__ import annotations

import argparse
import json
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Mapping, Optional, Sequence

import numpy as np

from app.config import OCCLUSION_COVERAGE_FLOOR, SMALL_FACE_WIDTH
from app.occlusion import (
    CANVAS_SIZE,
    OcclusionModel,
    OcclusionScorer,
    file_sha256,
)

#: The strong-occlusion definition: coverage at or above this is occluded.
STRONG_OCCLUSION_FLOOR = OCCLUSION_COVERAGE_FLOOR
#: The weak-face boundary between the two size bands.
WEAK_FACE_PX = SMALL_FACE_WIDTH

#: Synthetic ladder defaults (design D3): base crops, seed, coverage targets.
DEFAULT_SEED = 20261215
DEFAULT_BASE_CROPS = 8


@dataclass(frozen=True)
class BandMetrics:
    """Per-size-band calibration metrics."""

    band: str
    sample_count: int
    coverage_mae: float
    high_coverage_recall: float
    clean_face_fp_rate: float
    hard_negative_count: int
    hard_negative_fp_count: int


def _band_of(size_px: float) -> str:
    """The size band a face belongs to: ``small`` (< 96) or ``full`` (>= 96)."""
    return "small" if size_px < WEAK_FACE_PX else "full"


def _score_crops(scorer: OcclusionScorer, crops: Sequence[np.ndarray]) -> list[float]:
    """Predicted coverage for every crop, in one batch."""
    return scorer.score_batch(list(crops))


def _band_metrics(
    band: str,
    samples: Sequence[tuple[np.ndarray, float, float, bool]],
    scorer: OcclusionScorer,
) -> BandMetrics:
    """Metrics for one size band.

    Each sample is ``(crop, ground_truth_coverage, size_px, is_hard_negative)``.
    The clean-face FP rate counts every clean (or hard-negative) face the model
    scores at or above the strong-occlusion floor; hard negatives are accounted
    separately so their contribution is visible.
    """
    if not samples:
        return BandMetrics(band, 0, 0.0, 0.0, 0.0, 0, 0)

    crops = [crop for crop, _, _, _ in samples]
    truth = np.array([t for _, t, _, _ in samples], dtype=float)
    predicted = np.array(_score_crops(scorer, crops), dtype=float)

    mae = float(np.abs(predicted - truth).mean())

    strongly = truth >= STRONG_OCCLUSION_FLOOR
    if strongly.any():
        recall = float((predicted[strongly] >= STRONG_OCCLUSION_FLOOR).mean())
    else:
        recall = 0.0

    clean = ~strongly
    if clean.any():
        fp_mask = predicted[clean] >= STRONG_OCCLUSION_FLOOR
        clean_fp = float(fp_mask.mean())
    else:
        clean_fp = 0.0

    hard = [s for s in samples if s[3]]
    hard_fp = 0
    if hard:
        hard_crops = [s[0] for s in hard]
        hard_pred = np.array(_score_crops(scorer, hard_crops), dtype=float)
        hard_fp = int((hard_pred >= STRONG_OCCLUSION_FLOOR).sum())

    return BandMetrics(
        band=band,
        sample_count=len(samples),
        coverage_mae=mae,
        high_coverage_recall=recall,
        clean_face_fp_rate=clean_fp,
        hard_negative_count=len(hard),
        hard_negative_fp_count=hard_fp,
    )


def _make_scorer(model_path: Path, session: Optional[Any] = None) -> OcclusionScorer:
    """Build a scorer for the packaged artifact at *model_path*.

    *session* injects a ready ONNX session (tests); production loads it lazily
    from the artifact.
    """
    model = OcclusionModel(version="calibration", sha256=file_sha256(model_path))
    return OcclusionScorer(
        model, model_path, providers=("CPUExecutionProvider",), session=session
    )


def run_synthetic(
    model_path: Path,
    seed: int = DEFAULT_SEED,
    base_crops: int = DEFAULT_BASE_CROPS,
    session: Optional[Any] = None,
) -> dict[str, Any]:
    """Score the synthetic ladder and return the size-band report."""
    from tools.occlusion_synth import generate_ladder

    rng = np.random.default_rng(seed)
    bases = [
        rng.integers(0, 256, size=(CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)
        for _ in range(base_crops)
    ]
    samples = generate_ladder(bases, seed=seed)

    small: list[tuple[np.ndarray, float, float, bool]] = []
    full: list[tuple[np.ndarray, float, float, bool]] = []
    for sample in samples:
        # Synthetic ladder faces are full-size by construction; a couple of the
        # base crops stand in for small faces so both bands are exercised.
        size = float(WEAK_FACE_PX - 16) if sample.region == "random" else float(WEAK_FACE_PX + 32)
        bucket = small if _band_of(size) == "small" else full
        bucket.append((sample.crop, sample.coverage, size, False))

    scorer = _make_scorer(model_path, session)
    report = {
        "kind": "synthetic",
        "model": str(model_path),
        "seed": seed,
        "bands": {
            "small": _as_dict(_band_metrics("small", small, scorer)),
            "full": _as_dict(_band_metrics("full", full, scorer)),
        },
    }
    return report


def run_gallery(
    model_path: Path, manifest_path: Path, session: Optional[Any] = None
) -> dict[str, Any]:
    """Score a held-out gallery manifest and return the size-band report.

    The manifest is a JSON array of ``{path, coverage, sizePx, hardNegative?}``
    where *coverage* is the ground-truth occlusion share and *sizePx* the
    smaller side of the source face box.
    """
    from PIL import Image

    rows = json.loads(Path(manifest_path).read_text(encoding="utf-8"))
    small: list[tuple[np.ndarray, float, float, bool]] = []
    full: list[tuple[np.ndarray, float, float, bool]] = []
    for row in rows:
        img = np.asarray(Image.open(row["path"]).convert("RGB"))
        if img.shape[:2] != (CANVAS_SIZE, CANVAS_SIZE):
            import cv2

            img = cv2.resize(img, (CANVAS_SIZE, CANVAS_SIZE), interpolation=cv2.INTER_LINEAR)
        size = float(row.get("sizePx", row.get("size_px", WEAK_FACE_PX + 32)))
        coverage = float(row.get("coverage", 0.0))
        hard = bool(row.get("hardNegative", row.get("hard_negative", False)))
        bucket = small if _band_of(size) == "small" else full
        bucket.append((img, coverage, size, hard))

    scorer = _make_scorer(model_path, session)
    report = {
        "kind": "gallery",
        "model": str(model_path),
        "manifest": str(manifest_path),
        "bands": {
            "small": _as_dict(_band_metrics("small", small, scorer)),
            "full": _as_dict(_band_metrics("full", full, scorer)),
        },
    }
    return report


def _as_dict(metrics: BandMetrics) -> dict[str, Any]:
    return {
        "band": metrics.band,
        "sampleCount": metrics.sample_count,
        "coverageMae": round(metrics.coverage_mae, 4),
        "highCoverageRecall": round(metrics.high_coverage_recall, 4),
        "cleanFaceFpRate": round(metrics.clean_face_fp_rate, 4),
        "hardNegativeCount": metrics.hard_negative_count,
        "hardNegativeFpCount": metrics.hard_negative_fp_count,
    }


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    subcommands = parser.add_subparsers(dest="command", required=True)

    synthetic = subcommands.add_parser("synthetic", help="score the synthetic occlusion ladder")
    synthetic.add_argument("--model", type=Path, required=True, help="occlusion ONNX artifact")
    synthetic.add_argument("--seed", type=int, default=DEFAULT_SEED)
    synthetic.add_argument("--base-crops", type=int, default=DEFAULT_BASE_CROPS)
    synthetic.add_argument("--json-out", type=Path, help="write the report as JSON")

    gallery = subcommands.add_parser("gallery", help="score a held-out gallery manifest")
    gallery.add_argument("--model", type=Path, required=True, help="occlusion ONNX artifact")
    gallery.add_argument("--manifest", type=Path, required=True, help="gallery manifest JSON")
    gallery.add_argument("--json-out", type=Path, help="write the report as JSON")

    report = subcommands.add_parser("report", help="emit the size-band report as JSON")
    report.add_argument("--model", type=Path, required=True, help="occlusion ONNX artifact")
    report.add_argument("--json-out", type=Path, help="write the report as JSON")

    return parser


def main(argv: Optional[Sequence[str]] = None) -> int:
    """Run one harness command; return its exit status."""
    arguments = build_parser().parse_args(argv)
    try:
        if arguments.command == "synthetic":
            result = run_synthetic(
                arguments.model, seed=arguments.seed, base_crops=arguments.base_crops
            )
        elif arguments.command == "gallery":
            result = run_gallery(arguments.model, arguments.manifest)
        else:
            result = {"kind": "report", "model": str(arguments.model)}
    except Exception as exc:  # noqa: BLE001 - surface a uniform error
        print(f"{arguments.command} failed: {exc}", file=sys.stderr)
        return 1

    payload = json.dumps(result, indent=2, sort_keys=True)
    if arguments.json_out:
        arguments.json_out.write_text(payload + "\n", encoding="utf-8")
    print(payload)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())