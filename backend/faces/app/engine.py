"""ML engine wrapping InsightFace detection/embedding and HDBSCAN clustering."""

from __future__ import annotations

import base64
import io
import logging
import math
import queue
import threading
from contextlib import contextmanager
from dataclasses import dataclass, replace
from typing import Any, Iterator, Optional, Sequence

import numpy as np
from PIL import Image

from app.config import (
    CLUSTER_ALGO,
    PROFILE_STAGES_DEFAULT,
    CLUSTER_ASSIGN_SIMILARITY,
    CLUSTER_CANDIDATES_PER_PHOTO,
    CLUSTER_CORE_NEIGHBOURS,
    CLUSTER_CORE_SIMILARITY,
    CLUSTER_MAX_FACES_MIN,
    CLUSTER_MAX_SHARE,
    MERGE_EVIDENCE_DEFAULT,
    CLUSTER_MERGE_SIMILARITY,
    CLUSTER_MERGE_SUPPORT,
    CLUSTER_MERGE_SUPPORT_SIMILARITY,
    CLUSTER_MIN_PHOTOS,
    CLUSTER_MIN_SIMILARITY,
    CLUSTER_SPLIT_MAX_SIMILARITY,
    CLUSTER_SPLIT_STEP,
    CUDA_PROVIDERS,
    EMBEDDING_DIM,
    MIN_CLUSTERABLE_FACE_PX,
    TINY_FACE_PX,
    OCCLUSION_COVERAGE_FLOOR,
    OCCLUSION_MODEL_LICENSE,
    OCCLUSION_MODEL_SHA256,
    OCCLUSION_MODEL_SOURCE,
    OCCLUSION_MODEL_VERSION,
    OCCLUSION_SMALL_FACE_FLOOR,
    QUALITY_ANCHOR_FLOOR,
    QUALITY_ROLL_SQUASH_DEG,
    QUALITY_SHARPNESS_REFERENCE,
    QUALITY_WEIGHT_DETECTOR,
    QUALITY_WEIGHT_POSE,
    QUALITY_WEIGHT_SHARPNESS,
    QUALITY_YAW_SQUASH_DEG,
    MODEL_NAME_DEFAULT,
    RECOGNITION_MARGIN,
    RECOGNITION_MIN_SIMILARITY,
    MODEL_NAME_DEFAULT,
    SMALL_FACE_WIDTH,
    UPSCALE_MIN_IOU,
    UPSCALE_PADDING,
    FaceSettings,
    ProviderSelection,
    available_providers,
    expand_provider,
    occlusion_model_path,
    resolve_providers,
)
from app.occlusion import OcclusionModel, OcclusionScorer

logger = logging.getLogger("faces.engine")

#: Workers of the bounded crop-prep prefetch pool inside the cross-image batch
#: path (design D4): while the GPU runs the occlusion/recognition passes, the
#: pool decodes and prepares the next image's pixels. Bounded so memory stays
#: bounded; the pool is only active inside the batch path, and with one worker
#: the results are identical to the sequential path.
_PREFETCH_WORKERS = 2


def _box_bounds(box: dict[str, float]) -> tuple[float, float, float, float]:
    """Convert an ``{x, y, width, height}`` box to ``(x1, y1, x2, y2)``."""
    x1 = float(box.get("x", 0.0))
    y1 = float(box.get("y", 0.0))
    return x1, y1, x1 + float(box.get("width", 0.0)), y1 + float(box.get("height", 0.0))


def _bbox_area(bbox: Any) -> float:
    """Area of an insightface ``bbox`` (``[x1, y1, x2, y2]``)."""
    x1, y1, x2, y2 = (float(v) for v in bbox)
    return max(0.0, x2 - x1) * max(0.0, y2 - y1)


def _iou(a: tuple[float, float, float, float], b: tuple[float, float, float, float]) -> float:
    """Intersection-over-union of two ``(x1, y1, x2, y2)`` rectangles."""
    ix1, iy1 = max(a[0], b[0]), max(a[1], b[1])
    ix2, iy2 = min(a[2], b[2]), min(a[3], b[3])
    if ix2 <= ix1 or iy2 <= iy1:
        return 0.0
    intersection = (ix2 - ix1) * (iy2 - iy1)
    union = (a[2] - a[0]) * (a[3] - a[1]) + (b[2] - b[0]) * (b[3] - b[1]) - intersection
    if union <= 0.0:
        return 0.0
    return intersection / union


def _l2_normalize(features: np.ndarray) -> np.ndarray:
    """Normalise each row to unit length, as ``get()`` does for one face."""
    norms = np.linalg.norm(features, axis=1, keepdims=True)
    norms[norms == 0] = 1.0
    return features / norms


def _face_sizes(count: int, widths: Optional[Sequence[float]]) -> list[float]:
    """The size of every face; ``inf`` when the caller sent no sizes.

    ``widths`` carries the smaller side of each box (core sends
    ``min(width, height)``), which is orientation-invariant: boxes are reported
    in the stored, un-rotated frame, so a rotated photo's box width is the
    face's upright height.
    """
    if widths is None or len(widths) != count:
        return [float("inf")] * count
    return [float(value) for value in widths]


def _face_roles(
    sizes: Sequence[float], min_px: float
) -> tuple[list[bool], list[bool]]:
    """Return the ``clusterable`` and ``may_found`` flags of every face.

    A face below ``min_px`` is not clusterable at all: it stays a detection and
    is never labelled. A face below ``SMALL_FACE_WIDTH`` is *weak*: clusterable,
    but it may only join an existing person — it cannot found one, cannot be a
    core point and cannot anchor a leftover.
    """
    clusterable = [size >= min_px for size in sizes]
    may_found = [size >= SMALL_FACE_WIDTH for size in sizes]
    return clusterable, may_found


def _drop_unfounded_labels(
    labels: Sequence[int], clusterable: Sequence[bool], may_found: Sequence[bool]
) -> list[int]:
    """Unlabel every cluster that holds no full-size face.

    A person has to be founded by a full-size face: a group made only of weak
    faces is the group-photo neighbour effect the size rule exists to stop. The
    density passes and the single-linkage pass both chain such faces happily, so
    the check is applied to whatever labelling came out of them.
    """
    founded = {
        label
        for label, allowed in zip(labels, may_found)
        if label != -1 and allowed
    }
    return [
        label if label == -1 or (label in founded and clusterable[index]) else -1
        for index, label in enumerate(labels)
    ]


@dataclass
class DeviceWorker:
    """One model session pinned to a device (or the CPU fallback)."""

    device_id: int
    selection: ProviderSelection
    analysis: Any = None
    #: Detection-only session for the preprocessing variants (D2); lazy, so a
    #: ``none`` deployment never loads it.
    det_analysis: Any = None
    #: Occlusion coverage scorer (design D5); lazy, and only created when the
    #: occlusion mode is not ``off``.
    occlusion: Optional[OcclusionScorer] = None


class FaceEngine:
    """Loads and runs the face recognition models.

    One InsightFace session is kept per configured CUDA device
    (``FACES_GPU_IDS``), so a request submitted while one card is busy runs on
    the free one. Model loading stays lazy and the endpoints stay stateless.
    """

    def __init__(
        self,
        name: str = MODEL_NAME_DEFAULT,
        providers: Optional[Sequence[str]] = None,
        settings: Optional[FaceSettings] = None,
        available: Optional[Sequence[str]] = None,
        analysis: Optional[Any] = None,
        det_analysis: Optional[Any] = None,
        occlusion: Optional[OcclusionScorer] = None,
    ) -> None:
        self._name = name
        self._settings = settings or FaceSettings.from_env()
        if providers is not None:
            expanded = tuple(expand_provider(provider) for provider in providers)
            self._settings = replace(self._settings, providers=expanded or self._settings.providers)
        # ``available`` lets tests describe a host's runtime without monkeypatching
        # onnxruntime; production resolves it lazily on first use.
        self._available: Optional[tuple[str, ...]] = (
            tuple(available) if available is not None else None
        )
        # ``analysis`` injects a ready fake session (tests); the primary device
        # uses it instead of loading real weights.
        self._analysis: Any = analysis
        # ``det_analysis`` injects the fake detection-only session used by the
        # preprocessing variants (design D2).
        self._det_analysis: Any = det_analysis
        # ``occlusion`` injects a ready occlusion scorer (tests); the primary
        # device uses it instead of loading the packaged artifact (design D5).
        self._occlusion: Optional[OcclusionScorer] = occlusion
        self._workers: Optional[list[DeviceWorker]] = None
        self._free_workers: Optional[queue.Queue[DeviceWorker]] = None
        self._workers_lock = threading.Lock()
        # A misconfigured enablement must fail fast at startup instead of
        # silently dropping faces or running unfiltered (design D5).
        self._validate_occlusion_artifact()

    @property
    def settings(self) -> FaceSettings:
        """The effective service settings (provider list, batch knobs)."""
        return self._settings

    @property
    def device_count(self) -> int:
        """Number of devices the pool can use in parallel."""
        return len(self._ensure_workers())

    def device_slots(self) -> int:
        """Total concurrent analysis slots (devices x per-device concurrency)."""
        return self.device_count * max(1, self._settings.max_concurrency)

    def device_info(self) -> list[dict[str, Any]]:
        """Describe every session in the pool for ``/faces/health``."""
        return [
            {
                "deviceId": worker.device_id,
                "provider": worker.selection.active_provider,
            }
            for worker in self._ensure_workers()
        ]

    def _ensure_workers(self) -> list[DeviceWorker]:
        """Build the device pool once; provider resolution happens here."""
        with self._workers_lock:
            if self._workers is not None:
                return self._workers

            offered = self._available if self._available is not None else available_providers()
            selection = resolve_providers(self._settings.providers, offered, 0)
            if selection.device_id >= 0:
                gpu_ids = self._settings.gpu_ids or (selection.device_id,)
                workers = [
                    DeviceWorker(device_id, replace(selection, device_id=device_id))
                    for device_id in gpu_ids
                ]
            else:
                # CPU fallback: one worker is all a CPU host can use.
                workers = [DeviceWorker(-1, selection)]

            free: queue.Queue[DeviceWorker] = queue.Queue()
            # Fill the queue round-robin across devices so concurrent requests
            # land on different devices instead of all queuing on the first device.
            # With FACES_GPU_IDS=0,1 and FACES_MAX_CONCURRENCY=2, the queue becomes
            # [w0, w1, w0, w1] instead of [w0, w0, w1, w1].
            concurrency = max(1, self._settings.max_concurrency)
            for slot in range(concurrency):
                for worker in workers:
                    free.put(worker)

            self._workers = workers
            self._free_workers = free
            logger.info(
                "execution providers: requested=%s available=%s devices=%s",
                list(selection.requested),
                list(selection.available),
                [(worker.device_id, worker.selection.active_provider) for worker in workers],
            )
            return workers

    def provider_selection(self) -> ProviderSelection:
        """Selection of the first device, kept for the health payload."""
        return self._ensure_workers()[0].selection

    @contextmanager
    def _device(self) -> Iterator[DeviceWorker]:
        """Borrow a free session; waits when every device is busy."""
        self._ensure_workers()
        assert self._free_workers is not None
        worker = self._free_workers.get()
        try:
            yield worker
        finally:
            self._free_workers.put(worker)

    def _analysis_for(self, worker: DeviceWorker) -> Any:
        if worker is self._ensure_workers()[0]:
            return self.ensure_loaded()
        if worker.analysis is None:
            worker.analysis = self._load_analysis(worker.selection)
        return worker.analysis

    def ensure_loaded(self) -> Any:
        """Load (or return) the session of the first device."""
        primary = self._ensure_workers()[0]
        if primary.analysis is None:
            primary.analysis = (
                self._analysis
                if self._analysis is not None
                else self._load_analysis(primary.selection)
            )
        return primary.analysis

    def _det_analysis_for(self, worker: DeviceWorker) -> Any:
        """The detection-only session of *worker*, loaded on first use."""
        if worker is self._ensure_workers()[0]:
            return self.ensure_det_loaded()
        if worker.det_analysis is None:
            worker.det_analysis = self._load_analysis(
                worker.selection, allowed_modules=["detection"]
            )
        return worker.det_analysis

    def ensure_det_loaded(self) -> Any:
        """Load (or return) the detection-only session of the first device.

        The preprocessing variants (design D2) detect through this session and
        embed explicitly; a ``none`` deployment never loads it.
        """
        primary = self._ensure_workers()[0]
        if primary.det_analysis is None:
            primary.det_analysis = (
                self._det_analysis
                if self._det_analysis is not None
                else self._load_analysis(
                    primary.selection, allowed_modules=["detection"]
                )
            )
        return primary.det_analysis

    # ─── Occlusion coverage session (design D5) ──────────────────────────────

    @property
    def occlusion_enabled(self) -> bool:
        """Whether the occlusion mode loads a coverage session."""
        return self._settings.occlusion_mode != "off"

    def _validate_occlusion_artifact(self) -> None:
        """Fail fast when an enabled occlusion mode has no valid artifact.

        A misconfigured enablement must fail at startup instead of silently
        dropping faces or running unfiltered (design D5). With the mode ``off``
        the artifact is never required.
        """
        if not self.occlusion_enabled:
            return
        if self._occlusion is not None:
            return
        from app.occlusion import OcclusionModelError, validate_artifact

        model = OcclusionModel(
            version=OCCLUSION_MODEL_VERSION,
            sha256=OCCLUSION_MODEL_SHA256,
            source=OCCLUSION_MODEL_SOURCE,
            license=OCCLUSION_MODEL_LICENSE,
        )
        try:
            validate_artifact(occlusion_model_path(), model)
        except OcclusionModelError as exc:
            raise RuntimeError(
                f"FACES_OCCLUSION_MODE={self._settings.occlusion_mode} but the "
                f"occlusion artifact is not usable: {exc}"
            ) from exc

    def _load_occlusion(self, worker: DeviceWorker) -> OcclusionScorer:
        """The occlusion scorer of *worker*, loaded on first use.

        Only created when the mode is not ``off``; it uses the same provider
        selection and per-device options as the other face models (design D5).
        """
        from app.occlusion import OcclusionModel, OcclusionScorer

        model = OcclusionModel(
            version=OCCLUSION_MODEL_VERSION,
            sha256=OCCLUSION_MODEL_SHA256,
            source=OCCLUSION_MODEL_SOURCE,
            license=OCCLUSION_MODEL_LICENSE,
        )
        return OcclusionScorer(
            model,
            occlusion_model_path(),
            providers=list(worker.selection.active),
            device_id=worker.selection.device_id,
        )

    def _occlusion_for(self, worker: DeviceWorker) -> Optional[OcclusionScorer]:
        """The occlusion scorer of *worker*, or ``None`` when the mode is off."""
        if not self.occlusion_enabled:
            return None
        if worker is self._ensure_workers()[0]:
            return self.ensure_occlusion_loaded()
        if worker.occlusion is None:
            worker.occlusion = self._load_occlusion(worker)
        return worker.occlusion

    def ensure_occlusion_loaded(self) -> Optional[OcclusionScorer]:
        """Load (or return) the occlusion scorer of the first device.

        Returns ``None`` when the mode is ``off`` so the caller never loads the
        model in the shipped default (design D5).
        """
        if not self.occlusion_enabled:
            return None
        primary = self._ensure_workers()[0]
        if primary.occlusion is None:
            primary.occlusion = (
                self._occlusion if self._occlusion is not None else self._load_occlusion(primary)
            )
        return primary.occlusion

    def occlusion_info(self) -> Optional[dict[str, Any]]:
        """The occlusion model identity for ``/faces/health``, or ``None``.

        Reports the configured mode and the artifact version/checksum so an
        operator can confirm the occlusion configuration without loading the
        model (design D5).
        """
        if not self.occlusion_enabled:
            return None
        return {
            "version": OCCLUSION_MODEL_VERSION,
            "sha256": OCCLUSION_MODEL_SHA256,
            "source": OCCLUSION_MODEL_SOURCE,
            "license": OCCLUSION_MODEL_LICENSE,
        }

    def _load_analysis(
        self, selection: ProviderSelection, allowed_modules: Optional[list[str]] = None
    ) -> Any:
        # Imported lazily so the service (and its tests) do not require the
        # heavy ML dependencies until a real inference runs.
        from insightface.app import FaceAnalysis

        providers = list(selection.active)
        kwargs: dict[str, Any] = {"name": self._name, "providers": providers}
        if allowed_modules is not None:
            kwargs["allowed_modules"] = list(allowed_modules)
        if selection.device_id >= 0:
            # InsightFace's ``prepare(ctx_id=...)`` only switches CPU vs CUDA;
            # the card itself is chosen by ONNX Runtime's provider options, so
            # the device id must be passed when the sessions are created.
            kwargs["provider_options"] = [
                {"device_id": selection.device_id} if provider in CUDA_PROVIDERS else {}
                for provider in providers
            ]
        app = FaceAnalysis(**kwargs)
        # ``ctx_id >= 0`` keeps InsightFace on the CUDA path; -1 uses CPU sessions.
        app.prepare(ctx_id=selection.device_id, det_size=(640, 640))
        logger.info(
            "face models loaded: %s on %s (device %d, modules=%s)",
            self._name,
            selection.active_provider,
            selection.device_id,
            allowed_modules or "all",
        )
        return app

    @staticmethod
    def decode_image(image_b64: str) -> np.ndarray:
        """Decode the stored bytes exactly as they are.

        No EXIF orientation is applied on purpose: boxes are reported in the raw
        stored pixel frame, and core maps them into the upright frame when it
        serves them (core/internal/application/faces/framing.go). Transposing the
        pixels here would rotate every stored box twice.
        """
        try:
            raw = base64.b64decode(image_b64)
            return np.asarray(Image.open(io.BytesIO(raw)).convert("RGB"))
        except Exception as exc:  # noqa: BLE001 - surface a uniform error
            raise ValueError(f"invalid image payload: {exc}") from exc

    def detect(self, image_b64: str) -> list[dict[str, float]]:
        img = self.decode_image(image_b64)
        with self._device() as worker:
            faces = self._analysis_for(worker).get(img)
        boxes: list[dict[str, float]] = []
        for face in faces:
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            boxes.append(
                {
                    "x": x1,
                    "y": y1,
                    "width": x2 - x1,
                    "height": y2 - y1,
                    "confidence": float(face.det_score),
                }
            )
        return boxes

    def analyze(self, image_b64: str) -> list[dict[str, Any]]:
        """Detect every face of an image and embed all of them in one pass.

        Detecting once and embedding every detection from that single pass is
        what keeps group photos complete: re-running detection per face costs a
        full model pass each and a 27-face photo exceeded the caller's request
        budget, so most faces were never stored.

        Small faces are refined from upscaled crops; their recognition forward
        passes are collected and sent through the recognizer in chunks of
        ``FACES_RECOGNITION_BATCH`` so one GPU submission covers many faces.

        The default variant (``none``) keeps this InsightFace-internal path
        byte-for-byte. The preprocessing variants (design D2) detect through a
        detection-only session and embed every aligned crop explicitly; see
        :meth:`_describe_faces_variant`.
        """
        img = self.decode_image(image_b64)
        with self._device() as worker:
            mode = self._settings.occlusion_mode
            if mode == "filter":
                return self._analyze_filter(img, worker)
            analysis = self._analysis_for(worker)
            if self._settings.preprocess == "none":
                descriptions = self._describe_faces(img, analysis.get(img), analysis)
            else:
                det_analysis = self._det_analysis_for(worker)
                descriptions = self._describe_faces_variant(
                    img,
                    det_analysis.get(img),
                    analysis,
                    det_analysis,
                    self._settings.preprocess,
                )
            if mode == "score":
                self._attach_occlusion(img, analysis, descriptions, worker)
            return descriptions

    def analyze_batch_filter(
        self, images: list[str], worker: "DeviceWorker"
    ) -> list[list[dict[str, Any]]]:
        """Cross-image batching for ``filter`` mode (design D3).

        Detects every face of every image on the worker's detection-only
        session, scores **all** collected faces in ONE occlusion ``score_batch``
        call, and embeds the survivors through the existing chunked embedding
        path. A decode failure stays contained to its entry: that entry carries
        no faces and the remaining entries are still analyzed.

        The per-image filter path (:meth:`_analyze_filter`) is bypassed only for
        the tiny-face floor, occlusion scoring and the embedding pass: the
        small-face refinement, the preprocessing variant and the quality score
        follow the same code as ``analyze`` so the observable results match.

        Args:
            images: base64-encoded image bytes, one entry per image.
            worker: the device worker the caller already holds a token for; the
                whole request runs on this worker's sessions (design D3).

        Returns:
            One description list per image, in input order.
        """
        if not images:
            return []

        scorer = self._occlusion_for(worker)
        if scorer is None:
            # Mode resolved to off between the check and here: fall back to the
            # unfiltered per-image path rather than dropping everything.
            return [self._analyze_batch_entry(image_b64, worker) for image_b64 in images]

        det_analysis = self._det_analysis_for(worker)
        analysis = self._analysis_for(worker)
        variant = self._settings.preprocess

        # Stage-timing instrumentation (design D6): ``time.perf_counter()`` is
        # nanosecond-scale and the flag defaults off, so production pays nothing
        # unless ``FACES_PROFILE_STAGES=on`` is set.
        import time

        profile = getattr(self._settings, "profile_stages", PROFILE_STAGES_DEFAULT) == "on"
        stages: dict[str, float] = {
            "decode": 0.0,
            "detect": 0.0,
            "crop_prep": 0.0,
            "occlusion": 0.0,
            "postprocess": 0.0,
            "recognition": 0.0,
            "refinement": 0.0,
        }

        # Bounded crop-prep prefetch (design D4): while the GPU runs the
        # occlusion/recognition passes, a small pool decodes and prepares the
        # next image's pixels. The pool is bounded so memory stays bounded and
        # is only active inside this batch path; with one pool size of one the
        # results are identical to the sequential path.
        from concurrent.futures import ThreadPoolExecutor

        # Phase 1: detect every image; decode errors stay contained per entry.
        results: list[list[dict[str, Any]]] = [[] for _ in images]
        detected: list[list[Any]] = []  # aligned with ``images``; None on failure
        images_by_position: dict[int, np.ndarray] = {}

        def _detect(position: int, image_b64: str) -> tuple[int, list[Any], Optional[np.ndarray]]:
            started = time.perf_counter()
            try:
                img = self.decode_image(image_b64)
            except ValueError:
                if profile:
                    stages["decode"] += time.perf_counter() - started
                return position, [], None
            if profile:
                stages["decode"] += time.perf_counter() - started
            detect_started = time.perf_counter()
            faces = det_analysis.get(img)
            if profile:
                stages["detect"] += time.perf_counter() - detect_started
            kept = [
                face
                for face in faces
                if min(
                    float(face.bbox[2]) - float(face.bbox[0]),
                    float(face.bbox[3]) - float(face.bbox[1]),
                )
                > TINY_FACE_PX
            ]
            return position, kept, img

        with ThreadPoolExecutor(max_workers=_PREFETCH_WORKERS) as pool:
            for position, kept, img in pool.map(
                lambda args: _detect(*args), enumerate(images)
            ):
                detected.append(kept)
                if img is not None:
                    images_by_position[position] = img

        # Phase 2: score every collected face in ONE occlusion pass.
        face_slots: list[tuple[int, Any]] = [
            (position, face)
            for position, faces in enumerate(detected)
            for face in (faces or [])
        ]
        if not face_slots:
            return results
        crop_started = time.perf_counter()
        occ_crops = [
            self._occlusion_crop(images_by_position[position], face)
            for position, face in face_slots
        ]
        if profile:
            stages["crop_prep"] += time.perf_counter() - crop_started
        occlusion_started = time.perf_counter()
        coverages = scorer.score_batch(occ_crops)
        if profile:
            stages["occlusion"] += time.perf_counter() - occlusion_started

        # Phase 3: embed the survivors per image with the existing chunking,
        # then refine small faces exactly as ``_analyze_filter`` does.
        postprocess_started = time.perf_counter()
        survivors: dict[int, list[tuple[Any, float]]] = {}
        for (position, face), coverage in zip(face_slots, coverages):
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            size = min(x2 - x1, y2 - y1)
            if coverage < self._occlusion_floor(size):
                survivors.setdefault(position, []).append((face, coverage))
        if profile:
            stages["postprocess"] += time.perf_counter() - postprocess_started

        for position, kept in survivors.items():
            img = images_by_position[position]
            faces = [face for face, _ in kept]
            crops = [self._aligned_crop(img, face) for face in faces]
            descriptions = [
                self._box_description(face, crop) for face, crop in zip(faces, crops)
            ]
            recognizer = analysis.models["recognition"]
            recognition_started = time.perf_counter()
            features = self._embed_aligned(recognizer, crops, flip=variant == "flip-tta")
            if profile:
                stages["recognition"] += time.perf_counter() - recognition_started
            for description, embedding, (_, coverage) in zip(
                descriptions, features, kept
            ):
                description["embedding"] = embedding
                description["occlusion"] = coverage

            # Small-face refinement on the variant's own embedding path.
            refinement_started = time.perf_counter()
            refinements: list[tuple[int, np.ndarray, Any]] = []
            for index, face in enumerate(faces):
                x1, y1, x2, y2 = (float(v) for v in face.bbox)
                if x2 - x1 >= SMALL_FACE_WIDTH:
                    continue
                match = self._upscaled_match(img, (x1, y1, x2, y2), det_analysis)
                if match is None:
                    continue
                crop, candidate = match
                refinements.append((index, crop, candidate))
            if refinements:
                self._embed_crops(analysis, refinements, descriptions, flip=variant == "flip-tta")
            if profile:
                stages["refinement"] += time.perf_counter() - refinement_started
            results[position] = descriptions

        if profile:
            logger.info(
                "batch stage timings (images=%d, faces=%d, device=%d): %s",
                len(images),
                len(face_slots),
                worker.device_id,
                {stage: round(seconds, 4) for stage, seconds in stages.items()},
            )
        return results

    def _analyze_batch_entry(self, image_b64: str, worker: "DeviceWorker") -> list[dict[str, Any]]:
        """Analyze one image of a batch on *worker* without borrowing another token.

        Used when the occlusion mode resolved to ``off`` between the endpoint's
        check and the worker handoff, so the request still answers through the
        regular per-image path.
        """
        img = self.decode_image(image_b64)
        mode = self._settings.occlusion_mode
        if mode == "filter":
            return self._analyze_filter(img, worker)
        analysis = self._analysis_for(worker)
        if self._settings.preprocess == "none":
            descriptions = self._describe_faces(img, analysis.get(img), analysis)
        else:
            det_analysis = self._det_analysis_for(worker)
            descriptions = self._describe_faces_variant(
                img,
                det_analysis.get(img),
                analysis,
                det_analysis,
                self._settings.preprocess,
            )
        if mode == "score":
            self._attach_occlusion(img, analysis, descriptions, worker)
        return descriptions

    def _attach_occlusion(
        self, img: np.ndarray, analysis: Any, descriptions: list[dict[str, Any]], worker: "DeviceWorker"
    ) -> None:
        """Attach the ``occlusion`` coverage to every description, in place.
        
        ``score`` mode drops nothing: each description gains its coverage in
        ``[0, 1]`` computed from the face's 256x256 aligned crop (design D5).
        The crops are re-derived from the stored boxes because the descriptions
        no longer carry the detection objects; the alignment is deterministic,
        so the coverage matches the crop the recognizer saw.
        """
        scorer = self._occlusion_for(worker)
        if scorer is None or not descriptions:
            return
        crops = [
            self._occlusion_crop_from_box(img, description) for description in descriptions
        ]
        coverages = scorer.score_batch(crops)
        for description, coverage in zip(descriptions, coverages):
            description["occlusion"] = coverage

    @staticmethod
    def _occlusion_crop_from_box(img: np.ndarray, description: dict[str, Any]) -> np.ndarray:
        """The 256x256 aligned crop of a description, reconstructed from its box.

        Descriptions carry no landmarks, so the crop is a plain box crop at the
        stored position resampled to the FaceOcc model canvas; the occlusion
        model is robust to this because it scores the canonical oval, which the
        box crop preserves (design D5).
        """
        from app.occlusion import CANVAS_SIZE

        x1 = int(round(float(description["x"])))
        y1 = int(round(float(description["y"])))
        x2 = int(round(float(description["x"]) + float(description["width"])))
        y2 = int(round(float(description["y"]) + float(description["height"])))
        x1, y1 = max(0, x1), max(0, y1)
        x2, y2 = min(img.shape[1], x2), min(img.shape[0], y2)
        if x2 <= x1 or y2 <= y1:
            return np.zeros(
                (CANVAS_SIZE, CANVAS_SIZE, img.shape[2] if img.ndim == 3 else 1), dtype=img.dtype
            )
        import cv2

        crop = img[y1:y2, x1:x2]
        return cv2.resize(crop, (CANVAS_SIZE, CANVAS_SIZE), interpolation=cv2.INTER_LINEAR)

    @staticmethod
    def _occlusion_crop(img: np.ndarray, face: Any) -> np.ndarray:
        """The 256x256 aligned crop of a detection for occlusion scoring.

        Uses the detection's landmarks through the same ArcFace alignment the
        recognizer uses, at the FaceOcc model canvas size (design D5), so the
        occlusion model sees full-resolution facial detail rather than an
        upscaled 112x112 embedding crop. Falls back to a plain box crop when the
        detection carries no landmarks.
        """
        from app.occlusion import CANVAS_SIZE

        kps = getattr(face, "kps", None)
        if kps is not None:
            from insightface.utils import face_align

            return np.asarray(
                face_align.norm_crop(img, landmark=np.asarray(kps, dtype=float), image_size=CANVAS_SIZE)
            )
        x1, y1, x2, y2 = (int(round(float(v))) for v in face.bbox)
        x1, y1 = max(0, x1), max(0, y1)
        x2, y2 = min(img.shape[1], x2), min(img.shape[0], y2)
        if x2 <= x1 or y2 <= y1:
            return np.zeros(
                (CANVAS_SIZE, CANVAS_SIZE, img.shape[2] if img.ndim == 3 else 1), dtype=img.dtype
            )
        import cv2

        crop = img[y1:y2, x1:x2]
        return cv2.resize(crop, (CANVAS_SIZE, CANVAS_SIZE), interpolation=cv2.INTER_LINEAR)

    def _analyze_filter(self, img: np.ndarray, worker: "DeviceWorker") -> list[dict[str, Any]]:
        """``filter`` mode: score on the detection-only path, drop before recognition.
        
        Detections go through the detection-only session, the tiny-face floor is
        applied, every aligned crop is scored in a batch, and faces whose
        coverage meets their size-band floor are dropped **before** the
        recognizer sees them. Survivors are embedded explicitly with
        :meth:`_embed_aligned`, keeping the small-face refinement and the
        preprocessing-variant semantics (design D5).
        """
        scorer = self._occlusion_for(worker)
        if scorer is None:
            # Mode resolved to off between the check and here: fall back to the
            # unfiltered path rather than dropping everything.
            analysis = self._analysis_for(worker)
            return self._describe_faces(img, analysis.get(img), analysis)

        det_analysis = self._det_analysis_for(worker)
        analysis = self._analysis_for(worker)
        faces = det_analysis.get(img)
        kept_faces = [
            face
            for face in faces
            if min(
                float(face.bbox[2]) - float(face.bbox[0]),
                float(face.bbox[3]) - float(face.bbox[1]),
            )
            > TINY_FACE_PX
        ]
        if not kept_faces:
            return []

        # Occlusion is scored on the 256x256 aligned crop (design D5); the
        # recognizer keeps its 112x112 embedding crops, so the two paths stay
        # independent and the stored vectors are unchanged by the filter.
        occ_crops = [self._occlusion_crop(img, face) for face in kept_faces]
        coverages = scorer.score_batch(occ_crops)
        sizes = [
            min(float(face.bbox[2]) - float(face.bbox[0]), float(face.bbox[3]) - float(face.bbox[1]))
            for face in kept_faces
        ]
        survivors = [
            index
            for index, (coverage, size) in enumerate(zip(coverages, sizes))
            if coverage < self._occlusion_floor(size)
        ]
        if not survivors:
            return []

        crops = [self._aligned_crop(img, kept_faces[index]) for index in survivors]
        descriptions = [
            self._box_description(kept_faces[index], crops[position])
            for position, index in enumerate(survivors)
        ]
        survivor_crops = crops
        survivor_coverages = [coverages[index] for index in survivors]
        recognizer = analysis.models["recognition"]
        variant = self._settings.preprocess
        features = self._embed_aligned(
            recognizer, survivor_crops, flip=variant == "flip-tta"
        )
        for description, embedding, coverage in zip(
            descriptions, features, survivor_coverages
        ):
            description["embedding"] = embedding
            description["occlusion"] = coverage

        # Small-face refinement on the variant's own embedding path, exactly as
        # the preprocessing variants do (design D2/D5).
        refinements: list[tuple[int, np.ndarray, Any]] = []
        for position, index in enumerate(survivors):
            face = kept_faces[index]
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            if x2 - x1 >= SMALL_FACE_WIDTH:
                continue
            match = self._upscaled_match(img, (x1, y1, x2, y2), det_analysis)
            if match is None:
                continue
            crop, candidate = match
            refinements.append((position, crop, candidate))
        if refinements:
            self._embed_crops(
                analysis, refinements, descriptions, flip=variant == "flip-tta"
            )
        return descriptions

    @staticmethod
    def _occlusion_floor(size_px: float) -> float:
        """The coverage floor for a face of *size_px* (smaller box side)."""
        if size_px < SMALL_FACE_WIDTH:
            return OCCLUSION_SMALL_FACE_FLOOR
        return OCCLUSION_COVERAGE_FLOOR

    def _describe_faces(
        self, img: np.ndarray, faces: list[Any], analysis: Any
    ) -> list[dict[str, Any]]:
        """Return box, confidence and (refined) embedding for every detection.

        Detections whose smaller bounding-box side is at or below
        ``TINY_FACE_PX`` are excluded entirely: they carry no reliable identity
        signal (measured 79% recognition failure at 20-23 px on the production
        gallery) and are never returned to core.
        """
        # Filter out tiny faces before any processing.
        kept_faces = []
        for face in faces:
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            width, height = x2 - x1, y2 - y1
            if min(width, height) > TINY_FACE_PX:
                kept_faces.append(face)

        if not kept_faces:
            return []

        descriptions = [
            self._box_description(face, self._aligned_crop(img, face)) for face in kept_faces
        ]

        # Collect the refined small-face crops first: the recognizer can then be
        # called once per chunk instead of once per face.
        refinements: list[tuple[int, np.ndarray, Any]] = []
        for index, face in enumerate(kept_faces):
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            if x2 - x1 >= SMALL_FACE_WIDTH:
                continue
            match = self._upscaled_match(img, (x1, y1, x2, y2), analysis)
            if match is None:
                continue
            crop, candidate = match
            if self._settings.recognition_batch <= 1:
                # Batch size one keeps today's exact numerics: the detection on
                # the upscaled crop already produced the refined embedding.
                descriptions[index]["embedding"] = np.asarray(
                    candidate.normed_embedding, dtype=float
                ).tolist()
            else:
                refinements.append((index, crop, candidate))

        if refinements:
            self._embed_crops(analysis, refinements, descriptions)
        return descriptions

    def _describe_faces_variant(
        self,
        img: np.ndarray,
        faces: list[Any],
        analysis: Any,
        det_analysis: Any,
        variant: str,
    ) -> list[dict[str, Any]]:
        """Describe detections for the non-default preprocessing variants (D2).

        The detections came from the detection-only session and carry no
        embedding: every aligned crop goes through the recognizer explicitly,
        mirroring what InsightFace does internally, so the variant's numerics
        are measurable code rather than library internals. ``flip-tta``
        additionally embeds the horizontal mirror of each crop and keeps the
        L2-normalized mean of the two vectors (H2).

        Detections whose smaller bounding-box side is at or below
        ``TINY_FACE_PX`` are excluded entirely (see :meth:`_describe_faces`).
        """
        # Filter out tiny faces before any processing.
        kept_faces = []
        for face in faces:
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            width, height = x2 - x1, y2 - y1
            if min(width, height) > TINY_FACE_PX:
                kept_faces.append(face)

        if not kept_faces:
            return []

        recognizer = analysis.models["recognition"]
        descriptions: list[dict[str, Any]] = []
        crops: list[np.ndarray] = []
        for face in kept_faces:
            aligned = self._aligned_crop(img, face)
            descriptions.append(self._box_description(face, aligned))
            crops.append(aligned)

        features = self._embed_aligned(recognizer, crops, flip=variant == "flip-tta")
        for description, embedding in zip(descriptions, features):
            description["embedding"] = embedding

        # Small faces are refined on the variant's own embedding path: the
        # upscaled crop is detected (detection-only session) and re-embedded
        # (with the variant's flip rule), never through InsightFace's ``get``.
        refinements: list[tuple[int, np.ndarray, Any]] = []
        for index, face in enumerate(kept_faces):
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            if x2 - x1 >= SMALL_FACE_WIDTH:
                continue
            match = self._upscaled_match(img, (x1, y1, x2, y2), det_analysis)
            if match is None:
                continue
            crop, candidate = match
            refinements.append((index, crop, candidate))
        if refinements:
            self._embed_crops(
                analysis, refinements, descriptions, flip=variant == "flip-tta"
            )
        return descriptions

    @staticmethod
    def _aligned_crop(img: np.ndarray, face: Any) -> np.ndarray:
        """The 112 px aligned crop of a detection, or a plain box crop without landmarks."""
        kps = getattr(face, "kps", None)
        if kps is not None:
            from insightface.utils import face_align

            return np.asarray(face_align.norm_crop(img, landmark=np.asarray(kps, dtype=float)))
        x1, y1, x2, y2 = (int(round(float(v))) for v in face.bbox)
        x1, y1 = max(0, x1), max(0, y1)
        x2, y2 = min(img.shape[1], x2), min(img.shape[0], y2)
        if x2 <= x1 or y2 <= y1:
            shape = (112, 112, img.shape[2]) if img.ndim == 3 else (112, 112)
            return np.zeros(shape, dtype=img.dtype)
        return np.asarray(img[y1:y2, x1:x2])

    @staticmethod
    def _face_quality(
        aligned_crop: np.ndarray,
        kps: Any,
        det_score: float,
        width: float,
    ) -> float:
        """Composite quality score in ``[0, 1]`` for one face (design D3).

        * **sharpness** — variance of the Laplacian of the gray aligned crop,
          squashed by ``QUALITY_SHARPNESS_REFERENCE``;
        * **pose** — yaw estimated from the nose tip's offset along the eye
          line (normalized by the inter-ocular distance) and roll from the eye
          line, each squashed at its reference angle;
        * **detector** — ``det_score`` as-is: the gallery calibration showed it
          is not a usable rejector, so it carries the smallest weight.

        The score is deterministic for one input and flips-invariant (every
        term uses an absolute quantity). ``width`` (the smaller side of the
        box) only guards against degenerate detections: sharpness is measured
        on the fixed 112 px alignment canvas.
        """
        import cv2

        crop = np.asarray(aligned_crop)
        if crop.size == 0 or width <= 0.0:
            return 0.0
        # Channel mean instead of cv2.cvtColor: dtype-agnostic (cvtColor has no
        # 64F path) and identical for the 8-bit RGB crops the pipeline produces.
        gray = crop.mean(axis=2) if crop.ndim == 3 else crop
        variance = float(cv2.Laplacian(gray.astype(np.float64), cv2.CV_64F).var())
        sharpness = variance / (QUALITY_SHARPNESS_REFERENCE + variance) if variance > 0.0 else 0.0

        pose = 1.0
        if kps is not None:
            points = np.asarray(kps, dtype=float)
            if points.ndim == 2 and points.shape[0] >= 3:
                left, right, nose = points[0], points[1], points[2]
                dx, dy = float(right[0] - left[0]), float(right[1] - left[1])
                iod = math.hypot(dx, dy)
                if iod > 1e-6:
                    roll = math.degrees(math.atan2(dy, dx))
                    while roll < -90.0:
                        roll += 180.0
                    while roll > 90.0:
                        roll -= 180.0
                    eye_x, eye_y = dx / iod, dy / iod
                    along = (
                        (float(nose[0]) - (float(left[0]) + float(right[0])) / 2.0) * eye_x
                        + (float(nose[1]) - (float(left[1]) + float(right[1])) / 2.0) * eye_y
                    ) / iod
                    yaw = math.degrees(math.atan(along))
                    roll_term = 1.0 / (1.0 + (roll / QUALITY_ROLL_SQUASH_DEG) ** 2)
                    yaw_term = 1.0 / (1.0 + (yaw / QUALITY_YAW_SQUASH_DEG) ** 2)
                    pose = 0.5 * (yaw_term + roll_term)

        detector = min(max(float(det_score), 0.0), 1.0)
        if detector <= 0.0 or sharpness <= 0.0:
            return 0.0
        quality = (
            sharpness**QUALITY_WEIGHT_SHARPNESS
            * pose**QUALITY_WEIGHT_POSE
            * detector**QUALITY_WEIGHT_DETECTOR
        )
        return float(min(max(quality, 0.0), 1.0))

    @staticmethod
    def _box_description(face: Any, aligned_crop: np.ndarray) -> dict[str, Any]:
        """The box, confidence, quality and frame embedding of one detection.

        ``embedding`` is empty for detection-only faces (the preprocessing
        variants fill it from the explicit recognizer pass); in the default
        ``none`` path it is InsightFace's own vector, untouched.
        """
        x1, y1, x2, y2 = (float(v) for v in face.bbox)
        embedding = getattr(face, "normed_embedding", None)
        return {
            "x": x1,
            "y": y1,
            "width": x2 - x1,
            "height": y2 - y1,
            "confidence": float(face.det_score),
            "embedding": [] if embedding is None else np.asarray(embedding, dtype=float).tolist(),
            "quality": FaceEngine._face_quality(
                aligned_crop,
                getattr(face, "kps", None),
                float(face.det_score),
                min(x2 - x1, y2 - y1),
            ),
        }

    def _embed_aligned(
        self, recognizer: Any, crops: list[np.ndarray], flip: bool = False
    ) -> list[list[float]]:
        """Embed aligned crops in chunks, one recognizer pass per chunk.

        With *flip* every crop is accompanied by its horizontal mirror and the
        stored vector is the L2-normalized mean of the pair (H2).
        """
        batch = max(1, self._settings.recognition_batch)
        embeddings: list[list[float]] = []
        for start in range(0, len(crops), batch):
            chunk = crops[start : start + batch]
            if flip:
                import cv2

                passed: list[np.ndarray] = []
                for crop in chunk:
                    passed.append(crop)
                    passed.append(np.ascontiguousarray(cv2.flip(crop, 1)))
            else:
                # ``get_feat`` wraps a non-list argument into a one-element list, so
                # a stacked ndarray reaches OpenCV as a single four-dimensional
                # image and ``blobFromImages`` rejects it. Pass the crops as a list.
                passed = list(chunk)
            features = _l2_normalize(np.asarray(recognizer.get_feat(passed), dtype=float))
            if flip:
                features = features.reshape(len(chunk), 2, -1).mean(axis=1)
            for row in features:
                norm = float(np.linalg.norm(row))
                embeddings.append(
                    [float(v) for v in row] if norm == 0.0 else [float(v) / norm for v in row]
                )
        return embeddings

    def _embed_crops(
        self,
        analysis: Any,
        refinements: list[tuple[int, np.ndarray, Any]],
        descriptions: list[dict[str, Any]],
        flip: bool = False,
    ) -> None:
        """Embed refined crops in chunks, one recognizer pass per chunk."""
        from insightface.utils import face_align

        recognizer = analysis.models["recognition"]
        crops = [
            np.asarray(face_align.norm_crop(crop, candidate.kps))
            for _, crop, candidate in refinements
        ]
        features = self._embed_aligned(recognizer, crops, flip=flip)
        for (index, _, _), embedding in zip(refinements, features):
            descriptions[index]["embedding"] = embedding

    def _upscaled_match(
        self, img: np.ndarray, box: tuple[float, float, float, float], analysis: Any
    ) -> Optional[tuple[np.ndarray, Any]]:
        """Find the face of an upscaled padded crop that refines one small face.

        The crop keeps ``UPSCALE_PADDING`` box widths of context — a tight crop
        starves the detector — and is upscaled so the face is about
        ``SMALL_FACE_WIDTH`` pixels wide before detection runs on it. The
        detection in that crop must overlap the expected position
        (``UPSCALE_MIN_IOU``) or the frame embedding is kept. Returns the crop
        and the matched detection, or ``None`` when the crop yields no face.
        """
        x1, y1, x2, y2 = box
        width, height = x2 - x1, y2 - y1
        center_x, center_y = (x1 + x2) / 2, (y1 + y2) / 2
        half = max(width, height) * UPSCALE_PADDING / 2
        left = int(max(0, center_x - half))
        top = int(max(0, center_y - half))
        right = int(min(img.shape[1], center_x + half))
        bottom = int(min(img.shape[0], center_y + half))
        if right <= left or bottom <= top:
            return None

        crop = Image.fromarray(img[top:bottom, left:right])
        scale = SMALL_FACE_WIDTH / max(1.0, width)
        crop = crop.resize(
            (max(1, int(crop.width * scale)), max(1, int(crop.height * scale))),
            Image.LANCZOS,
        )
        upscaled = np.asarray(crop)
        faces = analysis.get(upscaled)
        if not faces:
            return None

        expected = (
            (x1 - left) * scale,
            (y1 - top) * scale,
            (x2 - left) * scale,
            (y2 - top) * scale,
        )
        best, best_iou = self._best_overlapping_face(faces, expected)
        if best is None or best_iou < UPSCALE_MIN_IOU:
            return None
        return upscaled, best

    @staticmethod
    def _best_overlapping_face(
        faces: list[Any], expected: tuple[float, float, float, float]
    ) -> tuple[Optional[Any], float]:
        """Return the detected face with the highest IoU against *expected*."""
        best: Optional[Any] = None
        best_iou = 0.0
        for candidate in faces:
            cx1, cy1, cx2, cy2 = (float(v) for v in candidate.bbox)
            iou = _iou((cx1, cy1, cx2, cy2), expected)
            if iou > best_iou:
                best, best_iou = candidate, iou
        return best, best_iou

    def embed(self, image_b64: str, box: Optional[dict[str, float]] = None) -> list[float]:
        """Return the ArcFace embedding of one face in the image.

        Detection always runs over the whole image: SCRFD needs the context
        around a face and finds nothing in a tight crop of a detection box, so
        ``box`` *selects* one of the detected faces (the one overlapping it the
        most) instead of being used as the crop region. Without a box the
        largest detected face is embedded. Small faces are embedded from an
        upscaled crop, exactly like ``analyze`` does.
        """
        img = self.decode_image(image_b64)
        with self._device() as worker:
            if self._settings.occlusion_mode == "filter":
                return self._embed_filter(img, worker, box)
            analysis = self._analysis_for(worker)
            if self._settings.preprocess == "none":
                faces = analysis.get(img)
                if not faces:
                    return []
                face = (
                    self._select_face(faces, box)
                    if box is not None
                    else self._largest_face(faces)
                )
                if face is None:
                    return []
                return self._describe_faces(img, [face], analysis)[0]["embedding"]
            det_analysis = self._det_analysis_for(worker)
            faces = det_analysis.get(img)
            if not faces:
                return []
            face = (
                self._select_face(faces, box)
                if box is not None
                else self._largest_face(faces)
            )
            if face is None:
                return []
            return self._describe_faces_variant(
                img, [face], analysis, det_analysis, self._settings.preprocess
            )[0]["embedding"]

    def _embed_filter(
        self, img: np.ndarray, worker: "DeviceWorker", box: Optional[dict[str, float]]
    ) -> list[float]:
        """``embed`` under ``filter`` mode: an empty embedding for a filtered face.
        
        The selected face is scored on the detection-only path; when its
        coverage meets its size-band floor it is filtered, so the endpoint
        returns an empty embedding instead of a vector for a face the analyzer
        would have dropped (design D5).
        """
        scorer = self._occlusion_for(worker)
        det_analysis = self._det_analysis_for(worker)
        faces = det_analysis.get(img)
        if not faces:
            return []
        face = (
            self._select_face(faces, box) if box is not None else self._largest_face(faces)
        )
        if face is None:
            return []
        if scorer is not None:
            crop = self._aligned_crop(img, face)
            (coverage,) = scorer.score_batch([crop])
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            size = min(x2 - x1, y2 - y1)
            if coverage >= self._occlusion_floor(size):
                return []
        analysis = self._analysis_for(worker)
        return self._describe_faces_variant(
            img, [face], analysis, det_analysis, self._settings.preprocess
        )[0]["embedding"]

    @classmethod
    def _select_face(cls, faces: list[Any], box: dict[str, float]) -> Optional[Any]:
        """Return the detected face overlapping *box* the most (``None`` if none does)."""
        target = _box_bounds(box)
        best: Optional[Any] = None
        best_iou = 0.0
        for face in faces:
            x1, y1, x2, y2 = (float(v) for v in face.bbox)
            iou = _iou((x1, y1, x2, y2), target)
            if iou > best_iou:
                best, best_iou = face, iou
        return best

    @staticmethod
    def _largest_face(faces: list[Any]) -> Optional[Any]:
        """Return the face with the biggest bounding box (the portrait subject)."""
        if not faces:
            return None
        return max(faces, key=lambda face: _bbox_area(face.bbox))

    @staticmethod
    def cluster(
        embeddings: list[list[float]],
        min_cluster_size: int = 2,
        solo_faces: Optional[list[bool]] = None,
        photo_ids: Optional[Sequence[int]] = None,
        widths: Optional[Sequence[float]] = None,
        min_clusterable_px: Optional[float] = None,
    ) -> list[int]:
        """Group embeddings into people with a cosine-distance threshold.

        DBSCAN runs over cosine distance: two faces closer than
        ``1 - CLUSTER_MIN_SIMILARITY`` are the same person, and a person needs
        at least ``min_cluster_size`` faces to form a cluster. The default of
        two keeps a person whose photos are few (a small gallery or a family
        archive) clusterable; a larger minimum turns every face into noise.
        Embeddings that belong to no cluster keep the label ``-1`` (noise), so
        a face seen only once does not become a person of its own.

        Faces left over by the strict pass are then recognised: a small face in
        a group photo stays below ``CLUSTER_MIN_SIMILARITY`` even for the same
        person, so leftover faces that agree with an existing group above
        ``RECOGNITION_MIN_SIMILARITY`` (and beat the runner-up by
        ``RECOGNITION_MARGIN``) are linked instead of dropped.
        ``solo_faces`` marks the embeddings that are the sole face of their
        photo; only such a portrait may anchor a new person together with the
        leftover faces matching it.

        A density hierarchy (HDBSCAN) was rejected here: on a small, well
        separated gallery it labels every face as noise, and on a tiny gallery
        it can merge unrelated people — an absolute similarity threshold is what
        ArcFace embeddings are calibrated for.
        """
        from sklearn.cluster import DBSCAN

        if not embeddings:
            return []
        min_px = (
            float(MIN_CLUSTERABLE_FACE_PX)
            if min_clusterable_px is None
            else float(min_clusterable_px)
        )
        clusterable, may_found = _face_roles(
            _face_sizes(len(embeddings), widths), min_px
        )
        arr = np.asarray(embeddings, dtype=float)
        norms = np.linalg.norm(arr, axis=1, keepdims=True)
        norms[norms == 0] = 1.0
        normalized = arr / norms
        clusterer = DBSCAN(
            eps=1.0 - CLUSTER_MIN_SIMILARITY,
            min_samples=max(1, int(min_cluster_size)),
            metric="cosine",
        )
        labels = [int(label) for label in clusterer.fit_predict(normalized)]
        labels = FaceEngine._resplit_by_density(
            normalized, labels, max(2, int(min_cluster_size))
        )
        labels = _drop_unfounded_labels(labels, clusterable, may_found)
        labels = FaceEngine._recognise_leftovers(
            normalized,
            labels,
            max(2, int(min_cluster_size)),
            solo_faces or [],
            may_found,
        )
        # A face below the floor is not clusterable: whatever the passes decided
        # about it, it stays unassigned.
        labels = _drop_unfounded_labels(labels, clusterable, may_found)
        if photo_ids is not None and len(photo_ids) == len(labels):
            labels = FaceEngine._drop_photo_poor_labels(
                labels, [int(value) for value in photo_ids], CLUSTER_MIN_PHOTOS
            )
        return labels

    @staticmethod
    def _drop_photo_poor_labels(
        labels: Sequence[int], photo_of: Sequence[int], minimum: int
    ) -> list[int]:
        """Unassign clusters that span fewer than *minimum* distinct photos."""
        if minimum <= 1:
            return list(labels)
        grouped: dict[int, set[int]] = {}
        for position, label in enumerate(labels):
            if label >= 0:
                grouped.setdefault(label, set()).add(photo_of[position])
        poor = {label for label, photos in grouped.items() if len(photos) < minimum}
        return [-1 if label in poor else label for label in labels]

    @staticmethod
    def cluster_graph(
        face_ids: Sequence[int],
        edges: Sequence[tuple[int, int, float]],
        solo_faces: Optional[Sequence[bool]] = None,
        min_cluster_size: int = 2,
        *,
        photo_ids: Optional[Sequence[int]] = None,
        widths: Optional[Sequence[float]] = None,
        qualities: Optional[Sequence[float]] = None,
        min_clusterable_px: Optional[float] = None,
        quality_gate: bool = False,
        quality_floor: Optional[float] = None,
        algorithm: Optional[str] = None,
        core_similarity: Optional[float] = None,
        core_neighbours: Optional[int] = None,
        assign_similarity: Optional[float] = None,
        merge_similarity: Optional[float] = None,
        merge_support: Optional[int] = None,
        support_similarity: Optional[float] = None,
        margin: Optional[float] = None,
        min_photos: Optional[int] = None,
        candidates_per_photo: Optional[int] = None,
        merge_evidence: Optional[str] = None,
    ) -> list[int]:
        """Group faces from candidate links into people, one label per face.

        Core queries the vector store for each unassigned face's neighbours
        inside the clustering radius and posts those links instead of every
        embedding. Every threshold stays here: the strict floor
        (``CLUSTER_MIN_SIMILARITY``), the relaxed recognition floor
        (``RECOGNITION_MIN_SIMILARITY``), the runner-up margin
        (``RECOGNITION_MARGIN``) and the person size cap
        (``CLUSTER_MAX_SHARE``). Faces that belong to no person keep ``-1``.

        A group holding an implausible share of the gallery cannot be one
        person, so it is re-split at a stricter similarity floor, and that
        re-split only follows links both faces named each other. A one-way link
        is what a lookalike bridge looks like, and following those chains is how
        a library collapses into a single person.

        ``algorithm`` selects the revision: ``graph-v1`` keeps that behaviour,
        ``graph-v2`` switches to density-aware labelling (see
        :meth:`_cluster_graph_v2`). ``photo_ids``/``widths``/``qualities`` are
        aligned with ``face_ids``; ``widths`` carries the smaller side of every
        box and decides the face's role (a missing array means "every face is
        full size", which keeps an older core working), and a missing
        ``photo_ids`` defaults to one unique photo per face so an older core
        keeps today's behaviour.

        With ``quality_gate`` on (service setting ``FACES_QUALITY_GATE=on``),
        ``qualities`` additionally raises the founding bar: a face may found a
        person, anchor a leftover or support a merge only with a score at or
        above ``QUALITY_ANCHOR_FLOOR`` — it may still *join* a person founded
        by a qualifying face. With the gate off (the shipped default)
        ``qualities`` is ignored and labels are exactly as without scores.
        """
        count = len(face_ids)
        if count == 0:
            return []
        min_px = (
            float(MIN_CLUSTERABLE_FACE_PX)
            if min_clusterable_px is None
            else float(min_clusterable_px)
        )
        clusterable, may_found = _face_roles(
            _face_sizes(count, widths), min_px
        )
        if quality_gate:
            if qualities is None or len(qualities) != count:
                # A gate that cannot see a score for every face would silently
                # change the labels of whichever faces happen to be covered:
                # warn and compute the gate-free labels instead.
                logger.warning(
                    "quality gate is on but qualities are %s (%s vs %d faces); "
                    "labels are computed without the gate",
                    "missing" if qualities is None else "misaligned",
                    "absent" if qualities is None else len(qualities),
                    count,
                )
            else:
                # Below-floor faces keep joining rights (clusterable) but lose
                # the founding right: graph-v1 founding/anchoring and graph-v2
                # core selection (and thereby merge support) all read may_found.
                floor = (
                    QUALITY_ANCHOR_FLOOR if quality_floor is None else float(quality_floor)
                )
                may_found = [
                    allowed and float(quality) >= floor
                    for allowed, quality in zip(may_found, qualities)
                ]
        if (algorithm or CLUSTER_ALGO) == "graph-v2":
            return FaceEngine._cluster_graph_v2(
                face_ids,
                edges,
                min_cluster_size,
                photo_ids=photo_ids,
                core_similarity=core_similarity,
                core_neighbours=core_neighbours,
                assign_similarity=assign_similarity,
                merge_similarity=merge_similarity,
                merge_support=merge_support,
                support_similarity=support_similarity,
                margin=margin,
                min_photos=min_photos,
                candidates_per_photo=candidates_per_photo,
                merge_evidence=merge_evidence,
                clusterable=clusterable,
                may_found=may_found,
            )

        index: dict[int, int] = {}
        for position, face_id in enumerate(face_ids):
            index.setdefault(int(face_id), position)

        links: dict[tuple[int, int], float] = {}
        directed: set[tuple[int, int]] = set()
        neighbour_scores: dict[int, dict[int, float]] = {}
        for face_id, candidate_id, similarity in edges:
            left, right = index.get(int(face_id)), index.get(int(candidate_id))
            if left is None or right is None or left == right:
                continue
            # A face below the size floor is not clusterable: its links are
            # dropped, so it can neither join a person nor bridge two people.
            if not clusterable[left] or not clusterable[right]:
                continue
            value = float(similarity)
            directed.add((left, right))
            scores = neighbour_scores.setdefault(left, {})
            scores[right] = max(scores.get(right, 0.0), value)
            key = (min(left, right), max(left, right))
            links[key] = max(links.get(key, 0.0), value)

        minimum = max(2, int(min_cluster_size))
        components = FaceEngine._graph_groups(
            count, links, directed, CLUSTER_MIN_SIMILARITY
        )
        components = FaceEngine._split_chained_groups(count, links, directed, components)
        # A group made only of weak faces has no full-size founder: dropping it
        # here keeps a pair of small crops from becoming a person.
        components = [
            members
            for members in components
            if any(may_found[member] for member in members)
        ]

        labels = [-1] * count
        groups: dict[int, list[int]] = {}
        next_label = 0
        for members in components:
            if len(members) < minimum:
                continue
            for member in members:
                labels[member] = next_label
            groups[next_label] = members
            next_label += 1

        def is_solo(position: int) -> bool:
            return 0 <= position < len(solo_faces or []) and bool(solo_faces[position])

        # Only portraits may recognise a leftover: a face cropped from a group
        # shot is similar to the people standing next to it.
        portrait_labels: dict[int, int] = {}
        for label, members in groups.items():
            for member in members:
                if is_solo(member):
                    portrait_labels[member] = label

        def decisive(scores: dict[int, float]) -> Optional[int]:
            """Best group the face names, when it beats the runner-up."""
            best_label: Optional[int] = None
            best_score = runner_up = -1.0
            for label, score in sorted(scores.items()):
                if score > best_score:
                    best_score, runner_up, best_label = score, best_score, label
                elif score > runner_up:
                    runner_up = score
            if (
                best_label is not None
                and best_score >= RECOGNITION_MIN_SIMILARITY
                and best_score - runner_up >= RECOGNITION_MARGIN
            ):
                return best_label
            return None

        def group_scores(position: int) -> dict[int, float]:
            """Best similarity from *position*'s own candidates to each group.

            Only the face's candidate list is examined, so a large gallery does
            not compare every leftover against every group's portraits.
            """
            best: dict[int, float] = {}
            for other, value in neighbour_scores.get(position, {}).items():
                label = portrait_labels.get(other)
                if label is None:
                    continue
                if value > best.get(label, -1.0):
                    best[label] = value
            return best

        leftovers = [position for position, label in enumerate(labels) if label == -1]
        for position in leftovers:
            if not clusterable[position]:
                continue
            label = decisive(group_scores(position))
            if label is not None:
                labels[position] = label

        # Only a full-size portrait may anchor a new person: a weak face is not
        # trustworthy enough to found an identity, and a face below the size
        # floor may not be assigned at all.
        anchors = [
            position
            for position in leftovers
            if is_solo(position) and may_found[position] and labels[position] == -1
        ]
        if not anchors:
            return labels

        # A portrait anchors a new person together with the leftovers that match
        # it unambiguously; leftovers never become targets themselves, or a
        # lookalike chain would merge strangers.
        anchor_set = set(anchors)
        anchored_members: dict[int, list[int]] = {anchor: [anchor] for anchor in anchors}
        for position in leftovers:
            if labels[position] != -1 or position in anchored_members:
                continue
            if not clusterable[position]:
                continue
            best_anchor: Optional[int] = None
            best_score = runner_up = -1.0
            for other, value in neighbour_scores.get(position, {}).items():
                if other not in anchor_set:
                    continue
                if value > best_score:
                    best_score, runner_up, best_anchor = value, best_score, other
                elif value > runner_up:
                    runner_up = value
            if (
                best_anchor is not None
                and best_score >= RECOGNITION_MIN_SIMILARITY
                and best_score - runner_up >= RECOGNITION_MARGIN
            ):
                anchored_members[best_anchor].append(position)

        for members in anchored_members.values():
            if len(members) < minimum:
                continue
            for member in members:
                labels[member] = next_label
            next_label += 1
        return labels

    @staticmethod
    def _graph_groups(
        count: int,
        links: dict[tuple[int, int], float],
        directed: set[tuple[int, int]],
        floor: float,
        members: Optional[Sequence[int]] = None,
        mutual_only: bool = False,
    ) -> list[list[int]]:
        """Connected components of the links at or above *floor*.

        With *mutual_only* a link counts only when both faces named each other,
        which is how a chained group is broken up: the one-way bridges that join
        two identities are dropped.
        """
        nodes = list(range(count)) if members is None else list(members)
        parent = {node: node for node in nodes}

        def find(node: int) -> int:
            while parent[node] != node:
                parent[node] = parent[parent[node]]
                node = parent[node]
            return node

        for (left, right), value in links.items():
            if value < floor:
                continue
            if mutual_only and (right, left) not in directed:
                continue
            if left not in parent or right not in parent:
                continue
            root_left, root_right = find(left), find(right)
            if root_left != root_right:
                parent[root_right] = root_left

        grouped: dict[int, list[int]] = {}
        for node in nodes:
            grouped.setdefault(find(node), []).append(node)
        return sorted(grouped.values(), key=lambda group: group[0])

    @staticmethod
    def _split_chained_groups(
        count: int,
        links: dict[tuple[int, int], float],
        directed: set[tuple[int, int]],
        groups: Sequence[Sequence[int]],
    ) -> list[list[int]]:
        """Re-split groups that hold an implausible share of the gallery.

        Single-linkage has no notion of a person being "too large": one chain of
        lookalikes joins every identity in the library. A group above the cap is
        therefore re-clustered on its own at a stricter similarity floor until
        the pieces are plausible people.
        """
        cap = max(CLUSTER_MAX_FACES_MIN, int(count * CLUSTER_MAX_SHARE))
        resolved: list[list[int]] = []
        for members in groups:
            if len(members) <= cap:
                resolved.append(list(members))
                continue
            floor = CLUSTER_MIN_SIMILARITY
            pieces = [list(members)]
            while floor < CLUSTER_SPLIT_MAX_SIMILARITY:
                floor = min(CLUSTER_SPLIT_MAX_SIMILARITY, floor + CLUSTER_SPLIT_STEP)
                pieces = FaceEngine._graph_groups(
                    count, links, directed, floor, members, mutual_only=True
                )
                if all(len(piece) <= cap for piece in pieces):
                    break
            for piece in pieces:
                if len(piece) > cap:
                    logger.warning(
                        "Face group of %d still exceeds the cap of %d at similarity %.2f",
                        len(piece),
                        cap,
                        floor,
                    )
            resolved.extend(pieces)
        return resolved

    @staticmethod
    def hub_correction(
        neighbour_scores: dict[int, dict[int, float]],
        links: dict[tuple[int, int], float],
    ) -> dict[tuple[int, int], float]:
        """Hub-corrected (CSLS) score of every candidate link.

        ``score(i, j) = 2·s(i,j) − r̄(i) − r̄(j)``, where ``r̄(i)`` is the mean
        similarity from *i* to the candidates the caller sent. A face that is
        moderately close to everything has a high mean and therefore a low
        corrected score, so it can no longer bridge two identities even though
        its raw similarity clears the floor.
        """
        means: dict[int, float] = {}
        for node, scores in neighbour_scores.items():
            values = list(scores.values())
            means[node] = sum(values) / len(values) if values else 0.0
        return {
            (left, right): 2.0 * value - means.get(left, 0.0) - means.get(right, 0.0)
            for (left, right), value in links.items()
        }

    @staticmethod
    def _cluster_graph_v2(
        face_ids: Sequence[int],
        edges: Sequence[tuple[int, int, float]],
        min_cluster_size: int,
        *,
        photo_ids: Optional[Sequence[int]] = None,
        core_similarity: Optional[float] = None,
        core_neighbours: Optional[int] = None,
        assign_similarity: Optional[float] = None,
        merge_similarity: Optional[float] = None,
        merge_support: Optional[int] = None,
        support_similarity: Optional[float] = None,
        margin: Optional[float] = None,
        min_photos: Optional[int] = None,
        candidates_per_photo: Optional[int] = None,
        merge_evidence: Optional[str] = None,
        clusterable: Optional[Sequence[bool]] = None,
        may_found: Optional[Sequence[bool]] = None,
    ) -> list[int]:
        """Density-aware labelling of the candidate graph.

        Differs from ``graph-v1`` in four ways:

        * only mutual links count, and links are scored hub-corrected (CSLS), so
          a lookalike bridge is not an edge;
        * a face is a core point only with ``core_neighbours`` mutual neighbours
          at ``core_similarity``; components are built from core points, so a
          non-core face can never join two identities;
        * a candidate list keeps at most ``candidates_per_photo`` faces per
          source photo, and a person must span ``min_photos`` distinct photos,
          so a burst sequence cannot dominate a person;
        * after the cap-driven split, neighbouring components merge when their
          medoid similarity and their mutual cross-component support agree,
          which rejoins a person the cap cut apart.

        ``clusterable`` excludes the faces below the service's size floor and
        ``may_found`` marks the full-size faces that may be core points: a weak
        face can join a component by the assignment vote but never forms one.
        """
        count = len(face_ids)
        clusterable = list(clusterable) if clusterable is not None else [True] * count
        may_found = list(may_found) if may_found is not None else [True] * count
        index: dict[int, int] = {}
        for position, face_id in enumerate(face_ids):
            index.setdefault(int(face_id), position)

        if photo_ids is not None and len(photo_ids) == count:
            photo_of = [int(value) for value in photo_ids]
        else:
            # An older core sends no photos; one unique photo per face keeps
            # today's behaviour (nothing is collapsed by the diversity rules).
            photo_of = list(range(count))

        neighbour_scores: dict[int, dict[int, float]] = {}
        for face_id, candidate_id, similarity in edges:
            left, right = index.get(int(face_id)), index.get(int(candidate_id))
            if left is None or right is None or left == right:
                continue
            # A face below the size floor is not clusterable: its links are
            # dropped, so it can neither join a component nor bridge two.
            if not clusterable[left] or not clusterable[right]:
                continue
            value = float(similarity)
            scores = neighbour_scores.setdefault(left, {})
            scores[right] = max(scores.get(right, 0.0), value)

        per_photo = (
            CLUSTER_CANDIDATES_PER_PHOTO
            if candidates_per_photo is None
            else candidates_per_photo
        )
        neighbour_scores = FaceEngine._limit_candidates(
            neighbour_scores, photo_of, per_photo
        )
        directed = {
            (source, candidate)
            for source, scores in neighbour_scores.items()
            for candidate in scores
        }

        links: dict[tuple[int, int], float] = {}
        for source, scores in neighbour_scores.items():
            for candidate, value in scores.items():
                key = (min(source, candidate), max(source, candidate))
                links[key] = max(links.get(key, 0.0), value)

        core_floor = (
            CLUSTER_CORE_SIMILARITY if core_similarity is None else core_similarity
        )
        core_degree = (
            CLUSTER_CORE_NEIGHBOURS if core_neighbours is None else core_neighbours
        )
        assign_floor = (
            CLUSTER_ASSIGN_SIMILARITY if assign_similarity is None else assign_similarity
        )
        merge_floor = (
            CLUSTER_MERGE_SIMILARITY if merge_similarity is None else merge_similarity
        )
        evidence_rule = (
            MERGE_EVIDENCE_DEFAULT if merge_evidence is None else merge_evidence
        )
        support_needed = CLUSTER_MERGE_SUPPORT if merge_support is None else merge_support
        support_floor = (
            CLUSTER_MERGE_SUPPORT_SIMILARITY
            if support_similarity is None
            else support_similarity
        )
        margin_floor = RECOGNITION_MARGIN if margin is None else margin
        photos_needed = CLUSTER_MIN_PHOTOS if min_photos is None else min_photos

        corrected = FaceEngine.hub_correction(neighbour_scores, links)
        mutual = {
            key
            for key, value in corrected.items()
            if value >= core_floor
            and (key[0], key[1]) in directed
            and (key[1], key[0]) in directed
        }

        degrees: dict[int, int] = {}
        for left, right in mutual:
            degrees[left] = degrees.get(left, 0) + 1
            degrees[right] = degrees.get(right, 0) + 1
        # A small request cannot supply ``core_degree`` neighbours: a two-face
        # gallery names exactly one mutual candidate, and the person must still
        # form. The requirement therefore collapses to what the request holds.
        # A weak face is deliberately not a core point: it may be assigned to a
        # component afterwards, but it can never found or extend one.
        core = {
            node
            for node, degree in degrees.items()
            if may_found[node]
            and degree >= min(core_degree, len(neighbour_scores.get(node, {})))
        }

        minimum = max(2, int(min_cluster_size))
        groups = [
            members
            for members in FaceEngine._core_components(mutual, core)
            if len(members) >= minimum
        ]
        groups = FaceEngine._split_chained_groups(count, links, directed, groups)
        groups = [members for members in groups if len(members) >= minimum]
        groups = FaceEngine._drop_photo_poor(groups, photo_of, photos_needed)
        groups = FaceEngine._merge_groups(
            groups,
            links,
            directed,
            photo_of,
            merge_floor,
            support_needed,
            support_floor,
            evidence=evidence_rule,
        )

        labels = [-1] * count
        for label, members in enumerate(groups):
            for member in members:
                labels[member] = label

        # Non-core faces never bridge components; they join one by their own
        # candidate vote, bounded by the assignment floor and the margin.
        for node in range(count):
            if labels[node] != -1:
                continue
            if not clusterable[node]:
                continue
            scores: dict[int, float] = {}
            for other, value in neighbour_scores.get(node, {}).items():
                label = labels[other]
                if label < 0:
                    continue
                if value > scores.get(label, -1.0):
                    scores[label] = value
            chosen = FaceEngine._decisive_label(scores, assign_floor, margin_floor)
            if chosen is not None:
                labels[node] = chosen
        return labels

    @staticmethod
    def _limit_candidates(
        neighbour_scores: dict[int, dict[int, float]],
        photo_of: Sequence[int],
        cap: Optional[int],
    ) -> dict[int, dict[int, float]]:
        """Keep at most *cap* candidates per source photo in every list."""
        if cap is None or cap <= 0:
            return neighbour_scores
        limited: dict[int, dict[int, float]] = {}
        for source, scores in neighbour_scores.items():
            kept: dict[int, float] = {}
            counts: dict[int, int] = {}
            for candidate, value in sorted(
                scores.items(), key=lambda item: (-item[1], item[0])
            ):
                photo = photo_of[candidate]
                if counts.get(photo, 0) >= cap:
                    continue
                counts[photo] = counts.get(photo, 0) + 1
                kept[candidate] = value
            limited[source] = kept
        return limited

    @staticmethod
    def _core_components(
        mutual: set[tuple[int, int]], core: set[int]
    ) -> list[list[int]]:
        """Components of the mutual graph restricted to core points."""
        parent = {node: node for node in core}

        def find(node: int) -> int:
            while parent[node] != node:
                parent[node] = parent[parent[node]]
                node = parent[node]
            return node

        for left, right in mutual:
            if left not in parent or right not in parent:
                continue
            root_left, root_right = find(left), find(right)
            if root_left != root_right:
                parent[root_right] = root_left

        grouped: dict[int, list[int]] = {}
        for node in sorted(core):
            grouped.setdefault(find(node), []).append(node)
        return sorted(grouped.values(), key=lambda members: members[0])

    @staticmethod
    def _drop_photo_poor(
        groups: Sequence[Sequence[int]], photo_of: Sequence[int], minimum: int
    ) -> list[list[int]]:
        """Drop components that span fewer than *minimum* distinct photos."""
        if minimum <= 1:
            return [list(members) for members in groups]
        return [
            list(members)
            for members in groups
            if len({photo_of[member] for member in members}) >= minimum
        ]

    @staticmethod
    def _merge_groups(
        groups: Sequence[Sequence[int]],
        links: dict[tuple[int, int], float],
        directed: set[tuple[int, int]],
        photo_of: Sequence[int],
        merge_floor: float,
        support_needed: int,
        support_floor: float,
        *,
        evidence: str = MERGE_EVIDENCE_DEFAULT,
    ) -> list[list[int]]:
        """Agglomeratively merge components that the evidence says are one person.

        A group pair merges when its merge evidence clears ``merge_floor`` *and*
        at least ``support_needed`` mutual cross-group links clear
        ``support_floor``. The evidence is one of:

        * ``strongest-mutual-link`` (default): the strongest link between the
          two groups that both groups named each other. A satellite whose
          medoid pair is weak still joins its person, because the medoid is one
          face and cannot name every sub-session of an identity.
        * ``medoid``: the strongest link touching either group's medoid — the
          pre-change behaviour, kept as the one-line revert.

        Only mutual evidence merges: a one-way link is dropped, so a lookalike
        bridge cannot chain unrelated groups into one person. Only mutual best
        matches merge, one partner per group per round.

        Each round is O(links): member weights (medoids), cross-group support
        and merge-evidence scores are all derived in a single pass over the
        candidate links. The previous version recomputed medoids per candidate
        pair, which was quadratic and hung on a 39k-face gallery.
        """
        groups_by_id = {index: list(members) for index, members in enumerate(groups)}
        if len(groups_by_id) < 2:
            return list(groups_by_id.values())

        while len(groups_by_id) > 1:
            group_of: dict[int, int] = {}
            for group_id, members in groups_by_id.items():
                for member in members:
                    group_of[member] = group_id

            weights: dict[int, dict[int, float]] = {
                group_id: {} for group_id in groups_by_id
            }
            pair_support: dict[tuple[int, int], int] = {}
            for (left, right), similarity in links.items():
                left_group, right_group = group_of.get(left), group_of.get(right)
                if left_group is None or right_group is None:
                    continue
                if left_group == right_group:
                    weights[left_group][left] = (
                        weights[left_group].get(left, 0.0) + similarity
                    )
                    weights[left_group][right] = (
                        weights[left_group].get(right, 0.0) + similarity
                    )
                    continue
                key = (
                    (left_group, right_group)
                    if left_group < right_group
                    else (right_group, left_group)
                )
                if (
                    similarity >= support_floor
                    and (left, right) in directed
                    and (right, left) in directed
                ):
                    pair_support[key] = pair_support.get(key, 0) + 1

            medoids = {
                group_id: (
                    max(weights[group_id], key=weights[group_id].get)
                    if weights[group_id]
                    else members[0]
                )
                for group_id, members in groups_by_id.items()
            }

            # Merge evidence per group pair: under ``medoid`` the strongest
            # link from either medoid to the other group (a direct medoid pair
            # is not always in the truncated candidate lists); under
            # ``strongest-mutual-link`` the strongest link both groups named
            # each other — the "these are one person" evidence, which does not
            # require the evidence to touch the medoids.
            medoid_score: dict[tuple[int, int], float] = {}
            mutual_score: dict[tuple[int, int], float] = {}
            for (left, right), similarity in links.items():
                left_group, right_group = group_of.get(left), group_of.get(right)
                if left_group is None or right_group is None:
                    continue
                if left_group == right_group:
                    continue
                key = (
                    (left_group, right_group)
                    if left_group < right_group
                    else (right_group, left_group)
                )
                if evidence == "medoid":
                    if (
                        medoids[left_group] in (left, right)
                        or medoids[right_group] in (left, right)
                    ):
                        if similarity > medoid_score.get(key, 0.0):
                            medoid_score[key] = similarity
                elif (left, right) in directed and (right, left) in directed:
                    if similarity > mutual_score.get(key, 0.0):
                        mutual_score[key] = similarity
            if evidence != "medoid":
                medoid_score = mutual_score

            # The gallery-share cap stays a diagnostic and a fallback split; it
            # also bounds the merge stage, so no chain of lookalikes can grow a
            # person past a plausible share of the gallery.
            max_group = max(
                CLUSTER_MAX_FACES_MIN, int(len(photo_of) * CLUSTER_MAX_SHARE)
            )

            best: dict[int, tuple[float, int]] = {}
            for key, score in medoid_score.items():
                if score < merge_floor:
                    continue
                if pair_support.get(key, 0) < support_needed:
                    continue
                left_group, right_group = key
                if (
                    len(groups_by_id[left_group]) + len(groups_by_id[right_group])
                    > max_group
                ):
                    continue
                if score > best.get(left_group, (0.0, -1))[0]:
                    best[left_group] = (score, right_group)
                if score > best.get(right_group, (0.0, -1))[0]:
                    best[right_group] = (score, left_group)

            handled: set[int] = set()
            merged_any = False
            for group_id in sorted(best):
                if group_id in handled:
                    continue
                partner = best[group_id][1]
                if partner in handled or best.get(partner, (0.0, -1))[1] != group_id:
                    continue
                handled.add(group_id)
                handled.add(partner)
                groups_by_id[group_id].extend(groups_by_id.pop(partner))
                merged_any = True

            if not merged_any:
                break

        return list(groups_by_id.values())

    @staticmethod
    def _decisive_label(
        scores: dict[int, float], floor: float, margin: float
    ) -> Optional[int]:
        """Best label whose score clears *floor* and beats the runner-up."""
        best_label: Optional[int] = None
        best_score = runner_up = -1.0
        for label, score in sorted(scores.items()):
            if score > best_score:
                best_score, runner_up, best_label = score, best_score, label
            elif score > runner_up:
                runner_up = score
        if (
            best_label is not None
            and best_score >= floor
            and best_score - runner_up >= margin
        ):
            return best_label
        return None

    @staticmethod
    def _resplit_by_density(
        normalized: np.ndarray, labels: list[int], minimum: int
    ) -> list[int]:
        """Apply the same size cap to the in-memory density pass.

        DBSCAN over the cosine matrix chains exactly like single-linkage over
        candidate links, so an oversized group is re-clustered on its own at a
        stricter radius.
        """
        from sklearn.cluster import DBSCAN

        count = len(labels)
        if count == 0:
            return labels
        cap = max(CLUSTER_MAX_FACES_MIN, int(count * CLUSTER_MAX_SHARE))

        grouped: dict[int, list[int]] = {}
        for position, label in enumerate(labels):
            if label >= 0:
                grouped.setdefault(label, []).append(position)

        resolved = list(labels)
        next_label = max(labels) + 1
        for positions in grouped.values():
            if len(positions) <= cap:
                continue
            floor = CLUSTER_MIN_SIMILARITY
            pieces = [-1] * len(positions)
            while floor < CLUSTER_SPLIT_MAX_SIMILARITY:
                floor = min(CLUSTER_SPLIT_MAX_SIMILARITY, floor + CLUSTER_SPLIT_STEP)
                pieces = [
                    int(piece)
                    for piece in DBSCAN(
                        eps=1.0 - floor, min_samples=minimum, metric="cosine"
                    ).fit_predict(normalized[positions])
                ]
                sizes: dict[int, int] = {}
                for piece in pieces:
                    if piece >= 0:
                        sizes[piece] = sizes.get(piece, 0) + 1
                if all(size <= cap for size in sizes.values()):
                    break
            for position, piece in zip(positions, pieces):
                resolved[position] = -1 if piece < 0 else next_label + piece
            next_label += len({piece for piece in pieces if piece >= 0}) + 1
        return resolved

    @staticmethod
    def _recognise_leftovers(
        normalized: np.ndarray,
        labels: list[int],
        min_cluster_size: int,
        solo_faces: list[bool],
        may_anchor: Optional[Sequence[bool]] = None,
    ) -> list[int]:
        """Link faces the strict pass left as noise to the group they belong to.

        Every leftover face is judged on its own — never through a chain of other
        leftovers, which would merge a whole group photo into one person:

        1. it joins a group the strict pass already formed when its best match
           against that group's *portraits* clears ``RECOGNITION_MIN_SIMILARITY``
           and beats the runner-up group by ``RECOGNITION_MARGIN``;
        2. otherwise a portrait (the sole face of its photo) anchors a new person
           and the leftovers matching *that portrait* unambiguously join it.

        A face without a portrait never creates a person, and a portrait nobody
        matches keeps ``-1``, so no one-photo person appears.
        """

        def is_anchor(index: int) -> bool:
            """A solo photo *and* a full-size face may found a person.

            A weak face is similar to the people standing next to it in a group
            shot, so letting it anchor a person is what spawned false people.
            """
            if not (0 <= index < len(solo_faces) and bool(solo_faces[index])):
                return False
            if may_anchor is None:
                return True
            return 0 <= index < len(may_anchor) and bool(may_anchor[index])

        leftovers = [index for index, label in enumerate(labels) if label == -1]
        if not leftovers:
            return labels

        def best_match(index: int, targets: dict[int, list[int]]) -> tuple[Optional[int], float, float]:
            """Best target label, its score, and the runner-up score."""
            best_label: Optional[int] = None
            best_score = runner_up = -1.0
            for label, members in targets.items():
                score = max(float(normalized[index] @ normalized[member]) for member in members)
                if score > best_score:
                    best_score, runner_up, best_label = score, best_score, label
                elif score > runner_up:
                    runner_up = score
            return best_label, best_score, runner_up

        def decisive(index: int, targets: dict[int, list[int]]) -> Optional[int]:
            label, score, runner_up = best_match(index, targets)
            if (
                label is not None
                and score >= RECOGNITION_MIN_SIMILARITY
                and score - runner_up >= RECOGNITION_MARGIN
            ):
                return label
            return None

        # Only portraits are trustworthy recognition anchors: a face cropped from
        # a group shot is similar to the other people standing next to it, so
        # matching against such members pulled whole group photos into one person.
        groups: dict[int, list[int]] = {}
        for index, label in enumerate(labels):
            if label != -1 and is_anchor(index):
                groups.setdefault(label, []).append(index)

        resolved = list(labels)
        for index in leftovers:
            label = decisive(index, groups)
            if label is not None:
                resolved[index] = label

        anchors = [index for index in leftovers if is_anchor(index) and resolved[index] == -1]
        if not anchors:
            return resolved

        # Compare against the portraits only: the members collected here must not
        # become targets themselves, or a lookalike chain would merge strangers.
        anchor_targets = {anchor: [anchor] for anchor in anchors}
        anchored_members = {anchor: [anchor] for anchor in anchors}
        for index in leftovers:
            if resolved[index] != -1 or index in anchored_members:
                continue
            anchor = decisive(index, anchor_targets)
            if anchor is not None:
                anchored_members[anchor].append(index)

        next_label = max(labels) + 1
        for members in anchored_members.values():
            if len(members) < min_cluster_size:
                continue
            for member in members:
                resolved[member] = next_label
            next_label += 1
        return resolved
