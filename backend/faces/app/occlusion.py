"""Adopted open-weights occlusion model: canonical oval, preprocessing, scoring.

Occluded faces — a hand, object, hair or another person covering a substantial
part of the face — still go through ArcFace recognition and are stored with
unreliable embeddings. This module measures how much of a face is occluded on
the aligned face canvas the recognizer feeds to the occlusion model.

The model is the open-weights **FaceOcc** visible-face segmentation checkpoint
(``mertakin/FaceOcc``, MIT; U-Net with a ResNet18 ImageNet-pretrained encoder).
It predicts a single-channel visible-face logit map: pixels predicted visible
are facial surface, pixels predicted non-visible are occluder or background.
Occlusion probability per pixel is ``1 - sigmoid(logit)`` and occlusion
coverage is the mean occlusion probability inside the canonical face oval.

* :data:`CANONICAL_FACE_OVAL` is a fixed boolean ellipse mask over the aligned
  canvas covering the facial area (design D2): the same ArcFace 5-point
  alignment template ``norm_crop`` targets, so it is deterministic and
  independent of image resolution/orientation.
* :func:`preprocess_batch` is the deterministic RGB normalisation the FaceOcc
  checkpoint contract requires (256x256, ImageNet mean/std), so a crop scored
  at runtime and during export produces identical tensors.
* :class:`OcclusionScorer` wraps the packaged ONNX artifact, validates its
  checksum at load time, scores aligned crops in batches, converts the visible
  logits to occlusion probability and returns the coverage — the mean
  occlusion probability inside the oval — in ``[0, 1]`` per face.
"""

from __future__ import annotations

import hashlib
import logging
import threading
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Optional, Sequence

import numpy as np

logger = logging.getLogger("faces.occlusion")

#: The aligned-canvas side the FaceOcc model consumes (design D1/D5). The
#: checkpoint's inference contract fixes 256x256 RGB input.
CANVAS_SIZE = 256

#: The aligned-canvas side the recognizer's embedding path uses (ArcFace
#: 112x112). The occlusion crop is aligned at :data:`CANVAS_SIZE` from the
#: original image, not upscaled from this embedding crop (design D5).
EMBEDDING_CROP_SIZE = 112

#: Canonical face-oval geometry over the aligned canvas (design D2).
#: Expressed in normalised aligned-face coordinates (the same ArcFace 5-point
#: alignment template ``norm_crop`` targets) and rasterised onto the model
#: canvas: the ellipse covers the facial area (eyes, nose, mouth, chin) and
#: excludes the hair and background margins. Centre and radii are fixed
#: constants, so the mask is deterministic and resolution-independent.
#: Normalised to the 112x112 embedding crop the oval centre is (56, 66) with
#: semi-axes (32, 46); scaled to the 256x256 model canvas these become
#: centre (128, 150.9) and semi-axes (73.1, 105.1).
OVAL_CENTER = (128.0, 150.9)
OVAL_AXES = (73.1, 105.1)

#: ImageNet mean/std the FaceOcc checkpoint applies before the forward pass
#: (model card ``config.json``), mapped to ``[0, 1]`` float input.
_NORM_MEAN = np.array([0.485, 0.456, 0.406], dtype=np.float32)
_NORM_STD = np.array([0.229, 0.224, 0.225], dtype=np.float32)


def _build_canonical_oval() -> np.ndarray:
    """The fixed boolean face-oval mask over the aligned canvas.

    Pixels inside the ellipse (centre :data:`OVAL_CENTER`, semi-axes
    :data:`OVAL_AXES`, inclusive edges) are ``True``. Built once at import
    from the fixed constants; no randomness, no I/O.
    """
    canvas = np.zeros((CANVAS_SIZE, CANVAS_SIZE), dtype=bool)
    ys, xs = np.mgrid[0:CANVAS_SIZE, 0:CANVAS_SIZE]
    cx, cy = OVAL_CENTER
    ax, ay = OVAL_AXES
    inside = ((xs - cx) / ax) ** 2 + ((ys - cy) / ay) ** 2 <= 1.0
    canvas[inside] = True
    return canvas


#: The fixed canonical face-oval mask (design D2). ``True`` marks the pixels
#: whose predicted occlusion probability counts toward coverage.
CANONICAL_FACE_OVAL: np.ndarray = _build_canonical_oval()


def oval_area() -> int:
    """Number of pixels inside the canonical face oval."""
    return int(CANONICAL_FACE_OVAL.sum())


def sigmoid(logits: np.ndarray) -> np.ndarray:
    """Numerically stable sigmoid of *logits* in ``[0, 1]``."""
    arr = np.asarray(logits, dtype=np.float32)
    out = np.empty_like(arr)
    pos = arr >= 0
    out[pos] = 1.0 / (1.0 + np.exp(-arr[pos]))
    exp_a = np.exp(arr[~pos])
    out[~pos] = exp_a / (1.0 + exp_a)
    return out


def occlusion_probability(visible_logits: np.ndarray) -> np.ndarray:
    """Occlusion probability per pixel from a visible-face logit map.

    FaceOcc predicts visible facial surface; an occluder (or background) is
    predicted non-visible. Occlusion probability is therefore
    ``1 - sigmoid(visible_logit)``.
    """
    return 1.0 - sigmoid(visible_logits)


def oval_coverage(mask: np.ndarray) -> float:
    """Share of the canonical oval covered by *mask*, in ``[0, 1]``.

    *mask* is a boolean (or 0/1 numeric) canvas-sized array; the coverage is
    the fraction of oval pixels it marks as occluded.
    """
    arr = np.asarray(mask)
    if arr.shape != CANONICAL_FACE_OVAL.shape:
        raise ValueError(
            f"mask shape {arr.shape} does not match the {CANVAS_SIZE}x{CANVAS_SIZE} canvas"
        )
    total = int(CANONICAL_FACE_OVAL.sum())
    if total == 0:
        raise ValueError("canonical face oval is empty")
    covered = int((CANONICAL_FACE_OVAL & arr.astype(bool)).sum())
    return covered / total


def preprocess_batch(crops: Sequence[np.ndarray]) -> np.ndarray:
    """Deterministic RGB normalisation of aligned crops (design D5).

    Each crop is converted to 8-bit RGB, resampled to the 256x256 canvas the
    FaceOcc checkpoint expects when needed, and mapped to ``[0, 1]`` with the
    ImageNet mean/std the checkpoint applies — the exact normalisation the
    export pipeline reproduces, so a crop scored at runtime and during export
    produces identical tensors. The result has shape ``(N, 3, 256, 256)`` and
    ``float32`` dtype.
    """
    processed: list[np.ndarray] = []
    for crop in crops:
        arr = np.asarray(crop)
        if arr.ndim == 2:
            arr = arr[:, :, None]
        if arr.ndim != 3 or arr.shape[2] not in (1, 3, 4):
            raise ValueError(f"unsupported crop shape {arr.shape}")
        rgb = arr[:, :, :3]
        if rgb.shape[2] == 1:
            rgb = np.repeat(rgb, 3, axis=2)
        if rgb.dtype != np.uint8:
            rgb = np.clip(rgb, 0, 255).astype(np.uint8)
        if rgb.shape[:2] != (CANVAS_SIZE, CANVAS_SIZE):
            import cv2

            rgb = cv2.resize(rgb, (CANVAS_SIZE, CANVAS_SIZE), interpolation=cv2.INTER_LINEAR)
        processed.append(rgb)

    stacked = np.stack(processed, axis=0).astype(np.float32) / 255.0
    normalised = (stacked - _NORM_MEAN) / _NORM_STD
    # NCHW: the ONNX model expects channel-first batches.
    return np.ascontiguousarray(normalised.transpose(0, 3, 1, 2))


class OcclusionModelError(RuntimeError):
    """The packaged occlusion artifact is missing, corrupt or mismatched."""


@dataclass(frozen=True)
class OcclusionModel:
    """Identity of the packaged occlusion artifact (design D5)."""

    #: Human-readable model revision, recorded in ``app/config.py``.
    version: str
    #: Expected SHA-256 of the artifact file, recorded in ``app/config.py``.
    sha256: str
    #: Upstream source repository and pinned revision (provenance, design D3).
    source: str = ""
    #: Software license of the adopted weights (MIT for FaceOcc).
    license: str = ""


def file_sha256(path: Path) -> str:
    """SHA-256 of the file at *path*, read in chunks."""
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def validate_artifact(path: Path, expected: Optional[OcclusionModel]) -> None:
    """Fail fast when *path* is missing or its checksum does not match.

    A misconfigured enablement must fail at startup instead of silently
    dropping faces or running unfiltered (design D5), so a missing file, a
    read failure or a checksum mismatch raises :class:`OcclusionModelError`.
    """
    if expected is None or not expected.sha256:
        raise OcclusionModelError("occlusion model artifact is not configured")
    if not path.is_file():
        raise OcclusionModelError(f"occlusion model artifact is missing: {path}")
    actual = file_sha256(path)
    if actual != expected.sha256:
        raise OcclusionModelError(
            f"occlusion model artifact checksum mismatch: expected {expected.sha256}, got {actual}"
        )


class OcclusionScorer:
    """Batched ONNX coverage scorer for the aligned 256x256 face crop.

    The session is created once per device from the packaged artifact and the
    checksum is validated before the first inference. :meth:`score_batch`
    returns one coverage value per input crop in ``[0, 1]``: the mean occlusion
    probability (``1 - sigmoid`` of the visible-face logits) inside the
    canonical face oval (design D1).
    """

    def __init__(
        self,
        model: OcclusionModel,
        model_path: Path,
        providers: Sequence[str],
        device_id: int = -1,
        session: Optional[Any] = None,
    ) -> None:
        self._model = model
        self._model_path = Path(model_path)
        self._providers = tuple(providers)
        self._device_id = device_id
        self._session = session
        self._lock = threading.Lock()

    @property
    def model(self) -> OcclusionModel:
        """The artifact identity (version and checksum) this scorer loads."""
        return self._model

    def ensure_loaded(self) -> Any:
        """Validate the artifact and return the ONNX session."""
        with self._lock:
            if self._session is not None:
                return self._session
            validate_artifact(self._model_path, self._model)
            self._session = self._load_session()
            return self._session

    def _load_session(self) -> Any:
        # Imported lazily so the service (and its tests) do not require
        # onnxruntime until a real inference runs.
        import onnxruntime as ort

        options = ort.SessionOptions()
        options.graph_optimization_level = ort.GraphOptimizationLevel.ORT_ENABLE_ALL
        provider_options: list[dict[str, Any]] = []
        for provider in self._providers:
            if provider == "CUDAExecutionProvider" and self._device_id >= 0:
                provider_options.append({"device_id": self._device_id})
            else:
                provider_options.append({})
        session = ort.InferenceSession(
            str(self._model_path),
            sess_options=options,
            providers=list(self._providers),
            provider_options=provider_options,
        )
        logger.info(
            "occlusion model loaded: %s (%s) on %s",
            self._model.version,
            self._model_path.name,
            self._providers[0] if self._providers else "cpu",
        )
        return session

    def score_batch(self, crops: Sequence[np.ndarray]) -> list[float]:
        """Coverage in ``[0, 1]`` for every aligned crop, in input order.

        Crops are preprocessed deterministically, run through the session in
        one batch, converted from visible-face logits to occlusion
        probability and reduced to the mean probability inside the canonical
        face oval.
        """
        if not crops:
            return []
        session = self.ensure_loaded()
        batch = preprocess_batch(crops)
        input_name = session.get_inputs()[0].name
        output = session.run(None, {input_name: batch})
        if not output:
            raise OcclusionModelError("occlusion model produced no output")
        logits = np.asarray(output[0], dtype=np.float32)
        if logits.ndim != 4 or logits.shape[0] != len(crops):
            raise OcclusionModelError(
                f"unexpected occlusion model output shape {logits.shape}"
            )
        # The model emits one visible-face logit map per face; reduce the
        # channel axis and convert to occlusion probability.
        maps = logits[:, 0] if logits.ndim == 4 and logits.shape[1] == 1 else logits
        if maps.ndim != 3:
            raise OcclusionModelError(
                f"unexpected visible-face logit shape {maps.shape}"
            )
        occlusion = occlusion_probability(maps)
        # Vectorized reduction: clip to [0, 1] and compute the mean occlusion
        # probability inside the canonical face oval for all faces at once.
        # This is numerically identical to the per-map computation but avoids
        # the Python loop overhead.
        clipped = np.clip(occlusion, 0.0, 1.0)
        scores = clipped[:, CANONICAL_FACE_OVAL].mean(axis=1)
        return [float(score) for score in scores]


def _coverage_from_map(probability_map: np.ndarray) -> float:
    """Mean occlusion probability inside the canonical oval of one map."""
    clipped = np.clip(np.asarray(probability_map, dtype=np.float32), 0.0, 1.0)
    if clipped.shape != CANONICAL_FACE_OVAL.shape:
        raise OcclusionModelError(
            f"probability map shape {clipped.shape} does not match the oval"
        )
    total = int(CANONICAL_FACE_OVAL.sum())
    if total == 0:
        raise OcclusionModelError("canonical face oval is empty")
    return float(clipped[CANONICAL_FACE_OVAL].sum() / total)
