"""Runtime settings and ONNX Runtime execution-provider selection.

The provider decision is made in one place so the model session, the
``ctx_id`` InsightFace receives and the value ``/faces/health`` reports can
never disagree:

* ``FACES_PROVIDERS`` is an ordered, comma-separated list accepting shorthand
  (``cpu``, ``cuda``) and full ONNX Runtime names.
* The requested list is intersected with the providers the installed runtime
  actually offers; requesting CUDA on a CPU-only host degrades to CPU with a
  warning instead of failing the request.
* ``ctx_id`` is derived from the resolved list: a CUDA provider first means the
  GPU identified by ``FACES_GPU_ID`` (default ``0``), anything else means
  ``-1`` (CPU).
"""

from __future__ import annotations

import hashlib
import json
import logging
import os
from dataclasses import dataclass
from pathlib import Path
from typing import Mapping, Optional, Sequence

logger = logging.getLogger("faces.config")

#: ArcFace (w600k_r50) produces 512-dimensional embeddings.
EMBEDDING_DIM = 512

#: Minimum cosine similarity for two faces to be treated as the same person.
#: Online photos of one person score well above it, two different people well
#: below it; ``cluster`` turns it into a DBSCAN cosine-distance radius.
CLUSTER_MIN_SIMILARITY = 0.4

#: A face narrower than this many pixels embeds poorly: the recognizer aligns it
#: onto a 112x112 canvas from very few real pixels, so its vector drifts away
#: from the same person's portrait. Such a face is re-embedded from an upscaled
#: padded crop.
#:
#: It is also the boundary between a ``weak`` face and a ``full`` one: a face
#: below it may join a person but may never found one, and never becomes an
#: exemplar or a cover.
SMALL_FACE_WIDTH = 96

#: A face whose smaller side is at or below this many pixels is excluded from
#: the analysis result entirely: it is never returned to core, never stored, and
#: never sent through the recognizer. Measured on the production gallery (52k
#: faces): only 79% of faces in the 20-24 px band reach the recognition
#: threshold against their own person, so 1 in 5 is demonstrably linked to the
#: wrong person. These faces waste detection and recognition compute without
#: contributing reliable identity signals.
#:
#: The size of a face is its box's smaller side (``LEAST(width, height)``):
#: bounding boxes are reported in the stored, un-rotated frame, so on a photo
#: with EXIF orientation 5-8 the box width is the face's upright height.
TINY_FACE_PX = 24

#: A face whose smaller side is below this many pixels never takes part in
#: clustering: alignment onto the 112x112 recognizer canvas interpolates so few
#: real pixels that the vector is mostly resampling artefact.
#:
#: The size of a face is its box's smaller side (``LEAST(width, height)``):
#: bounding boxes are reported in the stored, un-rotated frame, so on a photo
#: with EXIF orientation 5-8 the box width is the face's upright height.
MIN_CLUSTERABLE_FACE_PX = 48

#: Padded crop (a multiple of the face box) used when re-embedding a small
#: face. Two box widths of context keeps the detector from clipping the chin
#: and forehead the recognizer aligns on. The upscaled crop targets
#: ``SMALL_FACE_WIDTH`` px face width — the same boundary that makes the face
#: "small" in the first place, so refinement always lands just above it.
UPSCALE_PADDING = 2.0

#: How much the face detected in the upscaled crop must overlap the expected
#: position of the original detection. A dense group photo puts other faces
#: inside the padded crop, and without this guard the neighbouring face's
#: embedding was used, merging different people into one.
UPSCALE_MIN_IOU = 0.5

#: Minimum cosine similarity for linking a leftover face to an existing group.
#: Below ``CLUSTER_MIN_SIMILARITY`` because a small face never reaches it, above
#: the highest cosine measured between two different people in the calibration
#: set (0.15).
RECOGNITION_MIN_SIMILARITY = 0.25

#: How much the best match must beat the runner-up before a leftover face is
#: linked: an ambiguous match stays unassigned instead of guessing.
RECOGNITION_MARGIN = 0.05

#: Largest share of the gallery one person may hold before the group is treated
#: as chained. Single-linkage follows a chain of lookalikes and merges the whole
#: library into one person as soon as a few faces bridge two identities, so a
#: group above this share is re-split at a stricter similarity floor.
#:
#: Measured on a 39,024-face production gallery: the strict pass chains
#: everything into one group of 32,442, while a 10% cap re-splits it at
#: similarity 0.70 into groups whose largest holds 3,167 faces and leaves 61.5%
#: of the faces in a person. A tighter cap only buys smaller groups at the price
#: of a much stricter floor and far more unassigned faces.
CLUSTER_MAX_SHARE = 0.10

#: Floor of the share above: a small gallery must not split a legitimate person,
#: so the cap never drops below this many faces.
CLUSTER_MAX_FACES_MIN = 250

#: Similarity step used when a chained group is re-split, and the floor at which
#: the split stops. At this similarity two faces are the same person by any
#: reasonable calibration, so a group that survives it is kept as one person.
CLUSTER_SPLIT_STEP = 0.05
CLUSTER_SPLIT_MAX_SIMILARITY = 0.9

#: Labelling algorithm revision. ``graph-v1`` keeps today's single-linkage
#: behaviour and is the default until the calibrated ``graph-v2`` variant is
#: enabled with ``FACES_CLUSTER_ALGO=graph-v2``.
CLUSTER_ALGO = "graph-v1"
CLUSTER_ALGOS = ("graph-v1", "graph-v2")

#: InsightFace model pack loaded by the engine, selected with ``FACES_MODEL_NAME``.
#: ``buffalo_l`` ships the w600k_r50 (ResNet50) recognizer and is the calibrated
#: default used in production; ``buffalo_l+glint360k`` swaps in the larger
#: Glint360K-trained recognizer, ``buffalo_xl`` the ResNet200 one. Any pack name
#: InsightFace accepts is valid — the value is passed through to
#: ``FaceAnalysis(name=...)``. Switching packs changes every embedding vector:
#: existing stored vectors were produced by a different model and must be
#: recomputed before clustering.
MODEL_NAME_DEFAULT = "buffalo_l"

#: Embedding-preprocessing variants, selected with ``FACES_PREPROCESS``.
#: ``none`` is byte-for-byte today's pipeline; ``manual`` is the control
#: variant that reproduces InsightFace's internal align+recognize path
#: explicitly; ``flip-tta`` additionally averages the embedding of the
#: horizontally mirrored aligned crop (H2). Variants other than ``none``
#: produce different vectors, which is why the cache identity
#: (``preprocessing_version``) is variant-derived.
PREPROCESS_VARIANTS = ("none", "manual", "flip-tta")
PREPROCESS_DEFAULT = "none"

#: Preprocessing-identity strings for the embedding cache. ``none`` keeps the
#: recorded baseline key so cached vectors stay valid; every other variant
#: gets its own version so a variant run can never reuse another's vectors.
PREPROCESSING_VERSIONS = {
    "none": "analyze-largest-face-v1",
    "manual": "manual-align-v2",
    "flip-tta": "flip-tta-v2",
}

#: Quality-gating of clustering, selected with ``FACES_QUALITY_GATE``. With
#: ``off`` (the shipped default) quality scores never change labels.
QUALITY_GATE_VARIANTS = ("off", "on")
QUALITY_GATE_DEFAULT = "off"

#: Reference scale of the Laplacian-variance sharpness term: the raw variance
#: of a sharp aligned crop is squashed to ``v / (v0 + v)``, so a crop at the
#: reference scale scores 0.5. Initial value, re-fitted against a synthetic
#: blur ladder during the preprocessing A/B (recorded in
#: docs/faces/preprocessing-ab.md).
QUALITY_SHARPNESS_REFERENCE = 100.0

#: Pose squash scales in degrees: a yaw/roll of this size scores 0.5 for its
#: term. The yaw is estimated from the nose offset between the eye centres,
#: normalised by the inter-ocular distance (design D3).
QUALITY_YAW_SQUASH_DEG = 45.0
QUALITY_ROLL_SQUASH_DEG = 45.0

#: Composite weights of the quality score (weighted geometric mean, design
#: D3). ``det_score`` carries the smallest weight: the gallery calibration
#: showed it is not a usable rejector (verification-calibration.md).
QUALITY_WEIGHT_SHARPNESS = 0.5
QUALITY_WEIGHT_POSE = 0.35
QUALITY_WEIGHT_DETECTOR = 0.15

#: ``FACES_QUALITY_GATE=on``: a face whose quality score is below this floor
#: may join a person founded by a qualifying face but can never found one,
#: anchor a leftover or support a merge. Initial value, re-fitted by the
#: preprocessing A/B floor sweep.
QUALITY_ANCHOR_FLOOR = 0.30

#: ``graph-v2``: floor of the hub-corrected (CSLS) similarity between two
#: *mutual* candidates for the edge to join a component. The scale differs from
#: a raw cosine: a pair at its own neighbourhood mean scores 0, so the floor sits
#: on that mean rather than near the raw 0.40 floor.
CLUSTER_CORE_SIMILARITY = 0.0

#: ``graph-v2``: mutual neighbours at ``CLUSTER_CORE_SIMILARITY`` a face needs
#: before it may form (or join) a component. A face below it cannot bridge two
#: identities; it is assigned to a component later or stays unassigned.
CLUSTER_CORE_NEIGHBOURS = 3

#: ``graph-v2``: similarity floor for assigning a non-core face to an already
#: formed component, and the floor core uses to match a face against an existing
#: person's reference set. The runner-up margin (``RECOGNITION_MARGIN``) applies
#: on top, so an ambiguous match stays unassigned.
CLUSTER_ASSIGN_SIMILARITY = 0.30

#: Merge-evidence rule of the ``graph-v2`` merge stage, selected with
#: ``FACES_CLUSTER_MERGE_EVIDENCE``. ``strongest-mutual-link`` (the shipped
#: default) decides a merge on the strongest *mutual* cross-component link
#: clearing ``CLUSTER_MERGE_SIMILARITY``, so a satellite whose medoid pair is
#: weak still joins its person; ``medoid`` restores the pre-change behaviour
#: where only links touching the two components' medoids count. Setting the
#: value back to ``medoid`` reverts the widened rule without a code change.
MERGE_EVIDENCE_VARIANTS = ("medoid", "strongest-mutual-link")
MERGE_EVIDENCE_DEFAULT = "strongest-mutual-link"

#: ``graph-v2``: similarity the strongest merge evidence of two components must
#: clear before the merge stage joins them — the medoid similarity under the
#: ``medoid`` rule, the strongest mutual cross link under the
#: ``strongest-mutual-link`` rule.
CLUSTER_MERGE_SIMILARITY = 0.50

#: ``graph-v2``: number of mutual, photo-distinct cross-component pairs that must
#: clear ``CLUSTER_MERGE_SUPPORT_SIMILARITY`` before two components merge.
CLUSTER_MERGE_SUPPORT = 2

#: ``graph-v2``: similarity floor of one supporting cross-component pair.
CLUSTER_MERGE_SUPPORT_SIMILARITY = CLUSTER_MIN_SIMILARITY

#: ``graph-v2``: candidate faces kept per source photo in one neighbour list, so
#: a burst sequence cannot fill the candidate budget.
CLUSTER_CANDIDATES_PER_PHOTO = 2

#: ``graph-v2``: distinct photos a person must span. A cluster made of one
#: photo's burst is not a person.
CLUSTER_MIN_PHOTOS = 2

#: Occlusion coverage selector, ``FACES_OCCLUSION_MODE``. ``off`` (the shipped
#: default) never loads the occlusion model and leaves the analysis path
#: untouched; ``score`` computes an optional ``occlusion`` coverage value for
#: every analyzed face without dropping any face; ``filter`` scores faces on the
#: detection-only path before recognition and omits faces whose coverage meets
#: the size-band floor, so they never reach the recognizer or core.
OCCLUSION_MODES = ("off", "score", "filter")
OCCLUSION_DEFAULT = "off"

#: Stage-timing instrumentation selector, ``FACES_PROFILE_STAGES``. ``off`` (the
#: shipped default) pays nothing; ``on`` logs per-request stage totals (decode,
#: detect, crop prep, occlusion, postprocess, recognition, refinement) at INFO
#: in the cross-image batch path. A throughput-only knob: it changes no vectors,
#: so it is excluded from ``config_fingerprint`` (like the batching knobs).
PROFILE_STAGES_VARIANTS = ("off", "on")
PROFILE_STAGES_DEFAULT = "off"

#: Share of the canonical face oval covered by an occluder at which a face is
#: *strongly occluded* (design D1/D2). ``filter`` mode drops full-size faces at
#: or above this floor unless a stricter calibrated floor is configured.
OCCLUSION_COVERAGE_FLOOR = 0.50

#: Calibrated coverage floor for small faces (below ``SMALL_FACE_WIDTH``): a
#: small aligned crop carries fewer real pixels, so the occlusion estimate is
#: noisier and the floor is looser than the full-size one. Re-fitted from the
#: gallery calibration report (``tools/occlusion_calibration.py gallery``,
#: recorded in docs/faces/occlusion-prefilter.md) before ``filter`` is enabled.
OCCLUSION_SMALL_FACE_FLOOR = 0.60

#: Packaged occlusion model artifact: the pinned ONNX export of the adopted
#: open-weights FaceOcc visible-face segmentation checkpoint shipped with the
#: service (design D3/D5). ``FACES_OCCLUSION_MODEL_PATH`` overrides the
#: location; the version, source, license and checksum are recorded here so a
#: misconfigured enablement fails fast at startup instead of silently dropping
#: faces.
OCCLUSION_MODEL_VERSION = "faceocc_v1"
OCCLUSION_MODEL_SHA256 = "46e8af58a7e544d95e276f08bb696f5b6387a44fd9b2abdd88d9f1b7cec9fbba"
#: Upstream source repository and pinned revision of the adopted weights
#: (FaceOcc v1.0.0, SafeTensors SHA-256 5d6d27a9cb221692425840a80eb4efc07e6245670b233e2eb618e83fd9b7caf6).
OCCLUSION_MODEL_SOURCE = "https://huggingface.co/mertakin/FaceOcc (FaceOcc v1.0.0)"
#: Software license of the adopted weights (MIT, with upstream attribution).
OCCLUSION_MODEL_LICENSE = "MIT"

#: Default location of the packaged artifact, relative to the service package.
_OCCLUSION_MODEL_DIR = Path(__file__).resolve().parent.parent / "models"


def occlusion_model_path(environ: Optional[Mapping[str, str]] = None) -> Path:
    """Return the configured occlusion artifact path (env override or default)."""
    source: Mapping[str, str] = os.environ if environ is None else environ
    override = source.get("FACES_OCCLUSION_MODEL_PATH", "").strip()
    if override:
        return Path(override)
    return _OCCLUSION_MODEL_DIR / f"{OCCLUSION_MODEL_VERSION}.onnx"


#: The always-available provider every host runs on.
CPU_PROVIDER = "CPUExecutionProvider"

#: Shorthand -> canonical ONNX Runtime provider name.
PROVIDER_SHORTHANDS: dict[str, str] = {
    "cpu": CPU_PROVIDER,
    "cuda": "CUDAExecutionProvider",
    "tensorrt": "TensorrtExecutionProvider",
    "openvino": "OpenVINOExecutionProvider",
    "directml": "DmlExecutionProvider",
    "coreml": "CoreMLExecutionProvider",
}

#: Canonical provider name -> shorthand used in health and log lines.
SHORTHAND_BY_PROVIDER: dict[str, str] = {
    provider: shorthand for shorthand, provider in PROVIDER_SHORTHANDS.items()
}

#: Providers that execute on a CUDA device and therefore need a ``ctx_id``.
CUDA_PROVIDERS = frozenset({"CUDAExecutionProvider", "TensorrtExecutionProvider"})


def expand_provider(name: str) -> str:
    """Return the canonical provider name for a shorthand or full name."""
    trimmed = name.strip()
    return PROVIDER_SHORTHANDS.get(trimmed.lower(), trimmed)


def provider_shorthand(name: str) -> str:
    """Return the short, human-readable form of a canonical provider name."""
    return SHORTHAND_BY_PROVIDER.get(name, name)


@dataclass(frozen=True)
class FaceSettings:
    """Configuration read from the environment at service start."""

    #: Requested providers as canonical ONNX Runtime names, in priority order.
    providers: tuple[str, ...] = (CPU_PROVIDER,)
    #: CUDA devices the engine keeps a model session on, in preference order.
    #: ``FACES_GPU_IDS=0,1`` spreads one session over both cards.
    gpu_ids: tuple[int, ...] = (0,)
    #: Maximum number of images one ``/faces/analyze-batch`` request may carry.
    max_batch: int = 16
    #: Number of aligned face crops sent through the recognizer per forward pass.
    recognition_batch: int = 32
    #: Faces smaller than this many pixels (smaller box side) are never
    #: clustered: they stay detections and are never assigned to a person.
    min_clusterable_face_px: int = MIN_CLUSTERABLE_FACE_PX
    #: Concurrent analyses allowed per device (each device holds its own session).
    max_concurrency: int = 1
    #: Labelling algorithm revision: ``graph-v1`` or ``graph-v2``.
    cluster_algo: str = CLUSTER_ALGO
    #: ``graph-v2`` merge-evidence rule: ``medoid`` or
    #: ``strongest-mutual-link`` (the shipped default).
    cluster_merge_evidence: str = MERGE_EVIDENCE_DEFAULT
    #: Embedding-preprocessing variant: one of ``PREPROCESS_VARIANTS``.
    preprocess: str = PREPROCESS_DEFAULT
    #: Occlusion coverage selector: ``off``, ``score`` or ``filter``.
    #: ``off`` (the shipped default) never loads the occlusion model.
    occlusion_mode: str = OCCLUSION_DEFAULT
    #: Stage-timing instrumentation: ``off`` or ``on`` (throughput-only knob,
    #: excluded from the embedding fingerprint).
    profile_stages: str = PROFILE_STAGES_DEFAULT
    #: Quality gating of clustering: ``off`` (labels never depend on quality
    #: scores) or ``on`` (below-floor faces cannot found, anchor or merge).
    quality_gate: str = QUALITY_GATE_DEFAULT
    #: InsightFace model pack the engine loads (passed to ``FaceAnalysis``).
    model_name: str = MODEL_NAME_DEFAULT

    @classmethod
    def from_env(cls, environ: Optional[Mapping[str, str]] = None) -> "FaceSettings":
        """Build settings from *environ* (defaults to ``os.environ``)."""
        source: Mapping[str, str] = os.environ if environ is None else environ
        providers = tuple(
            expand_provider(name)
            for name in source.get("FACES_PROVIDERS", "cpu").split(",")
            if name.strip()
        )
        gpu_ids = _env_int_list(source, "FACES_GPU_IDS")
        if not gpu_ids:
            gpu_ids = (_env_int(source, "FACES_GPU_ID", 0),)
        return cls(
            providers=providers or (CPU_PROVIDER,),
            gpu_ids=gpu_ids,
            max_batch=_env_int(source, "FACES_MAX_BATCH", 16, minimum=1),
            recognition_batch=_env_int(source, "FACES_RECOGNITION_BATCH", 32, minimum=1),
            min_clusterable_face_px=_env_int(
                source,
                "FACES_MIN_CLUSTERABLE_FACE_PX",
                MIN_CLUSTERABLE_FACE_PX,
                minimum=0,
            ),
            max_concurrency=_env_int(source, "FACES_MAX_CONCURRENCY", 1, minimum=1),
            cluster_algo=_env_choice(
                source, "FACES_CLUSTER_ALGO", CLUSTER_ALGO, CLUSTER_ALGOS
            ),
            cluster_merge_evidence=_env_choice(
                source,
                "FACES_CLUSTER_MERGE_EVIDENCE",
                MERGE_EVIDENCE_DEFAULT,
                MERGE_EVIDENCE_VARIANTS,
            ),
            preprocess=_env_choice(
                source, "FACES_PREPROCESS", PREPROCESS_DEFAULT, PREPROCESS_VARIANTS
            ),
            occlusion_mode=_env_choice(
                source, "FACES_OCCLUSION_MODE", OCCLUSION_DEFAULT, OCCLUSION_MODES
            ),
            profile_stages=_env_choice(
                source,
                "FACES_PROFILE_STAGES",
                PROFILE_STAGES_DEFAULT,
                PROFILE_STAGES_VARIANTS,
            ),
            quality_gate=_env_choice(
                source,
                "FACES_QUALITY_GATE",
                QUALITY_GATE_DEFAULT,
                QUALITY_GATE_VARIANTS,
            ),
            model_name=source.get("FACES_MODEL_NAME", "").strip() or MODEL_NAME_DEFAULT,
        )


def config_fingerprint(settings: "FaceSettings") -> str:
    """Return the deterministic fingerprint of the embedding-affecting settings.

    The fingerprint covers every setting that changes the vectors the service
    produces (model pack, preprocessing variant, the clustering size floors and
    the quality gate). Two services configured identically produce the same
    fingerprint; changing any one of these settings changes it. Batching,
    concurrency and provider knobs are deliberately excluded: they change
    throughput, never vectors, so scaling a deployment must not force a full
    re-embedding of the gallery.
    """
    payload = {
        "model_name": settings.model_name,
        "preprocess": settings.preprocess,
        "min_clusterable_face_px": settings.min_clusterable_face_px,
        "quality_gate": settings.quality_gate,
    }
    canonical = json.dumps(payload, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


def preprocessing_version(variant: str) -> str:
    """Return the embedding-cache identity of preprocessing *variant*.

    ``none`` keeps the version recorded by the baseline runs so existing
    caches stay valid; every other variant gets a distinct string, so a run
    of one variant can never reuse vectors produced by another.
    """
    return PREPROCESSING_VERSIONS.get(variant, PREPROCESSING_VERSIONS[PREPROCESS_DEFAULT])


def _env_int_list(environ: Mapping[str, str], name: str) -> tuple[int, ...]:
    """Parse a comma-separated int list, ignoring blank or invalid entries."""
    raw = environ.get(name, "").strip()
    if not raw:
        return ()
    values: list[int] = []
    for part in raw.split(","):
        part = part.strip()
        if not part:
            continue
        try:
            values.append(int(part))
        except ValueError:
            logger.warning("invalid %s entry %r; ignoring", name, part)
    return tuple(values)


def _env_choice(
    environ: Mapping[str, str], name: str, default: str, choices: Sequence[str]
) -> str:
    """Return the configured choice, falling back to *default* when invalid."""
    raw = environ.get(name, "").strip()
    if not raw:
        return default
    if raw not in choices:
        logger.warning("invalid %s=%r; using %s", name, raw, default)
        return default
    return raw


def _env_int(
    environ: Mapping[str, str], name: str, default: int, minimum: Optional[int] = None
) -> int:
    raw = environ.get(name, "").strip()
    if not raw:
        return default
    try:
        value = int(raw)
    except ValueError:
        logger.warning("invalid %s=%r; using %d", name, raw, default)
        return default
    if minimum is not None and value < minimum:
        logger.warning("%s=%d below minimum %d; using %d", name, value, minimum, minimum)
        return minimum
    return value


@dataclass(frozen=True)
class ProviderSelection:
    """The outcome of intersecting the request with the runtime's offers."""

    #: Canonical names requested by configuration, in priority order.
    requested: tuple[str, ...]
    #: Providers the installed runtime reports as available.
    available: tuple[str, ...]
    #: Providers actually handed to InsightFace/onnxruntime, in priority order.
    active: tuple[str, ...]
    #: ``ctx_id`` for InsightFace: the GPU device id, or ``-1`` for CPU.
    device_id: int

    @property
    def active_provider(self) -> str:
        """Short name of the provider that will run inference."""
        return provider_shorthand(self.active[0])

    @property
    def requested_providers(self) -> list[str]:
        """Short names of the configured providers, in priority order."""
        return [provider_shorthand(name) for name in self.requested]


def resolve_providers(
    requested: Sequence[str],
    available: Sequence[str],
    gpu_id: int = 0,
) -> ProviderSelection:
    """Intersect *requested* providers with *available*, preserving order.

    An empty intersection falls back to the CPU provider with a warning, so a
    GPU request on a CPU-only host degrades instead of failing. ``ctx_id`` is
    derived from the resolved list rather than configured separately.
    """
    expanded = tuple(expand_provider(name) for name in requested if name.strip())
    requested_names = expanded or (CPU_PROVIDER,)
    available_names = tuple(available)

    resolved: list[str] = []
    for provider in requested_names:
        if provider in available_names and provider not in resolved:
            resolved.append(provider)

    if not resolved:
        logger.warning(
            "requested execution providers %s are unavailable (runtime offers %s); "
            "falling back to %s",
            list(requested_names),
            list(available_names),
            CPU_PROVIDER,
        )
        resolved = [CPU_PROVIDER]
    elif resolved[0] != requested_names[0]:
        logger.warning(
            "requested execution provider %s is unavailable (runtime offers %s); using %s",
            requested_names[0],
            list(available_names),
            resolved[0],
        )

    device_id = gpu_id if resolved[0] in CUDA_PROVIDERS else -1
    return ProviderSelection(
        requested=requested_names,
        available=available_names,
        active=tuple(resolved),
        device_id=device_id,
    )


def available_providers() -> tuple[str, ...]:
    """Return the providers the installed ONNX Runtime reports.

    Discovery is best-effort: a runtime that fails to import or to answer must
    not take the service down, so the CPU provider is assumed.
    """
    try:
        import onnxruntime

        return tuple(onnxruntime.get_available_providers())
    except Exception as exc:  # noqa: BLE001 - discovery must never fail the service
        logger.warning(
            "onnxruntime provider discovery failed (%s); assuming %s", exc, CPU_PROVIDER
        )
        return (CPU_PROVIDER,)
