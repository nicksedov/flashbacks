"""HTTP API surface for the faces service."""

from __future__ import annotations

from typing import Any, Optional

from fastapi import APIRouter, HTTPException, Request
from pydantic import BaseModel, Field

from app.config import (
    CLUSTER_ALGO,
    CLUSTER_ASSIGN_SIMILARITY,
    CLUSTER_CANDIDATES_PER_PHOTO,
    CLUSTER_CORE_NEIGHBOURS,
    CLUSTER_CORE_SIMILARITY,
    MERGE_EVIDENCE_DEFAULT,
    CLUSTER_MERGE_SIMILARITY,
    CLUSTER_MERGE_SUPPORT,
    CLUSTER_MERGE_SUPPORT_SIMILARITY,
    CLUSTER_MIN_PHOTOS,
    CLUSTER_MIN_SIMILARITY,
    MIN_CLUSTERABLE_FACE_PX,
    TINY_FACE_PX,
    OCCLUSION_COVERAGE_FLOOR,
    OCCLUSION_DEFAULT,
    OCCLUSION_SMALL_FACE_FLOOR,
    PREPROCESS_DEFAULT,
    QUALITY_GATE_DEFAULT,
    RECOGNITION_MARGIN,
    RECOGNITION_MIN_SIMILARITY,
    SMALL_FACE_WIDTH,
    config_fingerprint,
    preprocessing_version,
)

router = APIRouter()


class FaceBox(BaseModel):
    x: float
    y: float
    width: float
    height: float
    confidence: float = 0.0


class DetectRequest(BaseModel):
    image: str = Field(description="Base64-encoded image bytes.")


class DetectResponse(BaseModel):
    boxes: list[FaceBox]


class AnalyzedFace(BaseModel):
    x: float
    y: float
    width: float
    height: float
    confidence: float = 0.0
    embedding: list[float]
    #: Composite quality score in [0, 1] (design D3). Optional so a caller that
    #: predates the field keeps validating.
    quality: Optional[float] = None
    #: Occlusion coverage in [0, 1]: the share of the canonical face oval
    #: covered by an occluder (design D5). Present only when the occlusion mode
    #: is ``score`` or ``filter``; omitted (``None``) when the mode is ``off``
    #: or the field was not computed, so a caller that predates it keeps
    #: validating.
    occlusion: Optional[float] = None


class AnalyzeRequest(BaseModel):
    image: str = Field(description="Base64-encoded image bytes.")


class AnalyzeResponse(BaseModel):
    faces: list[AnalyzedFace]


class BatchEntry(BaseModel):
    """The outcome of analysing one image of a batch."""

    faces: list[AnalyzedFace] = Field(default_factory=list)
    #: Set when this image failed; the other entries of the batch still carry faces.
    error: Optional[str] = None


class AnalyzeBatchRequest(BaseModel):
    images: list[str] = Field(
        min_length=1,
        description="Base64-encoded image bytes, one entry per image.",
    )


class AnalyzeBatchResponse(BaseModel):
    results: list[BatchEntry]


class EmbedRequest(BaseModel):
    image: str = Field(description="Base64-encoded image bytes.")
    box: Optional[FaceBox] = None


class EmbedResponse(BaseModel):
    embedding: list[float]


class ClusterRequest(BaseModel):
    embeddings: list[list[float]]
    # Two is the calibrated floor: a person photographed twice must still form a
    # cluster. Requiring more faces labels whole small galleries as noise.
    minClusterSize: int = 2
    # One flag per embedding: true when the face is the sole face of its photo.
    # Such a portrait may anchor a person for a face matched from a group shot.
    soloFaces: Optional[list[bool]] = None
    # Optional face facts, aligned with ``embeddings``. Absent arrays keep the
    # behaviour an older core expects: every face counts as full size.
    photoIds: Optional[list[int]] = None
    # Smaller side of each face box (``min(width, height)``). A face below
    # ``MIN_CLUSTERABLE_FACE_PX`` never receives a label.
    widths: Optional[list[float]] = None
    qualities: Optional[list[float]] = None


class ClusterResponse(BaseModel):
    labels: list[int]


class FaceLink(BaseModel):
    """One candidate-similarity edge between two detected faces."""

    faceId: int
    candidateId: int
    similarity: float


class ClusterGraphRequest(BaseModel):
    """Faces to label plus the candidate links the vector store answered."""

    faceIds: list[int]
    soloFaces: Optional[list[bool]] = None
    edges: list[FaceLink] = Field(default_factory=list)
    # Aligned with ``faceIds``. ``photoIds`` lets the service enforce photo
    # diversity; when absent it falls back to one unique photo per face, so an
    # older core keeps today's behaviour. ``widths`` carries the smaller side of
    # every box and decides the face's role: below ``MIN_CLUSTERABLE_FACE_PX`` it
    # is never labelled, below ``SMALL_FACE_WIDTH`` it cannot be a core point.
    # ``qualities`` carries the analysis quality score; it only changes labels
    # when the service runs with ``FACES_QUALITY_GATE=on`` (design D4).
    photoIds: Optional[list[int]] = None
    widths: Optional[list[float]] = None
    qualities: Optional[list[float]] = None


class ClusterGraphResponse(BaseModel):
    labels: list[int]


def _engine(request: Request):
    return request.app.state.engine


def _settings(request: Request):
    return request.app.state.settings


def _analyze_entry(engine: Any, image_b64: str) -> BatchEntry:
    """Analyse one image of a batch, isolating only image-level failures.

    One unreadable photo must not abort the scan batch, so a decode failure
    (``ValueError`` from ``decode_image``) becomes this entry's ``error``.
    Engine/infrastructure failures (model download, provider or session errors)
    are not image-level: letting them propagate to a 500 keeps the whole batch
    retryable instead of marking every image permanently unanalysable.
    """
    try:
        return BatchEntry(faces=[AnalyzedFace(**face) for face in engine.analyze(image_b64)])
    except ValueError as exc:
        return BatchEntry(error=str(exc))


def _batch_entry(descriptions: list[dict[str, Any]]) -> BatchEntry:
    """One pre-computed description list becomes its batch entry."""
    return BatchEntry(faces=[AnalyzedFace(**face) for face in descriptions])


@router.get("/faces/health")
def health(request: Request) -> dict[str, Any]:
    """Report liveness, the active execution provider and the thresholds.

    Provider resolution intersects configuration with what the installed
    runtime offers, so an operator can confirm a GPU deployment from here
    without triggering a model load.
    """
    engine = _engine(request)
    selection = engine.provider_selection() if hasattr(engine, "provider_selection") else None
    settings = _settings(request)
    preprocess = getattr(settings, "preprocess", PREPROCESS_DEFAULT)
    occlusion_mode = getattr(settings, "occlusion_mode", OCCLUSION_DEFAULT)
    payload: dict[str, Any] = {
        "status": "ok",
        # The active embedding-preprocessing variant and its cache identity, so
        # an operator can confirm which pipeline produced the stored vectors.
        "preprocess": preprocess,
        "preprocessingVersion": preprocessing_version(preprocess),
        "qualityGate": getattr(settings, "quality_gate", QUALITY_GATE_DEFAULT),
        # The active occlusion mode, so an operator can confirm the occlusion
        # configuration (design D5).
        "occlusionMode": occlusion_mode,
        # Deterministic fingerprint of the embedding-affecting configuration:
        # the recognition job compares it across passes and invalidates the
        # gallery automatically when it changes.
        "configFingerprint": config_fingerprint(settings),
        # The faces service owns every calibrated similarity threshold, so the
        # caller reads them from here instead of configuring its own copies.
        "thresholds": {
            "clusterMinSimilarity": CLUSTER_MIN_SIMILARITY,
            "recognitionMinSimilarity": RECOGNITION_MIN_SIMILARITY,
            "recognitionMargin": RECOGNITION_MARGIN,
            # Size floors: the caller uses them to skip clustering faces that
            # can never be assigned and to detach the ones already attached.
            "minClusterableFacePx": getattr(
                _settings(request), "min_clusterable_face_px", MIN_CLUSTERABLE_FACE_PX
            ),
            "tinyFacePx": TINY_FACE_PX,
            "weakFacePx": SMALL_FACE_WIDTH,
            # Occlusion coverage floors per face-size band: the full-size floor
            # and the calibrated small-face floor (design D5/D6).
            "occlusionCoverageFloor": OCCLUSION_COVERAGE_FLOOR,
            "occlusionCoverageFloorSmall": OCCLUSION_SMALL_FACE_FLOOR,
            "clusterAlgo": getattr(_settings(request), "cluster_algo", CLUSTER_ALGO),
            "clusterMergeEvidence": getattr(
                _settings(request), "cluster_merge_evidence", MERGE_EVIDENCE_DEFAULT
            ),
            "clusterCoreSimilarity": CLUSTER_CORE_SIMILARITY,
            "clusterCoreNeighbours": CLUSTER_CORE_NEIGHBOURS,
            "clusterAssignSimilarity": CLUSTER_ASSIGN_SIMILARITY,
            "clusterMergeSimilarity": CLUSTER_MERGE_SIMILARITY,
            "clusterMergeSupport": CLUSTER_MERGE_SUPPORT,
            "clusterMergeSupportSimilarity": CLUSTER_MERGE_SUPPORT_SIMILARITY,
            "clusterCandidatesPerPhoto": CLUSTER_CANDIDATES_PER_PHOTO,
            "clusterMinPhotos": CLUSTER_MIN_PHOTOS,
        },
    }
    if selection is not None:
        payload["activeProvider"] = selection.active_provider
        payload["requestedProviders"] = selection.requested_providers
    occlusion_info = engine.occlusion_info() if hasattr(engine, "occlusion_info") else None
    if occlusion_info is not None:
        payload["occlusionModel"] = occlusion_info
    devices = engine.device_info() if hasattr(engine, "device_info") else []
    if devices:
        payload["devices"] = devices
    return payload


@router.post("/faces/analyze", response_model=AnalyzeResponse)
def analyze(req: AnalyzeRequest, request: Request) -> AnalyzeResponse:
    """Detect and embed every face of an image in a single model pass."""
    try:
        faces = _engine(request).analyze(req.image)
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    except Exception as exc:  # noqa: BLE001 - surface a uniform server error
        raise HTTPException(status_code=500, detail=f"analysis failed: {exc}") from exc
    return AnalyzeResponse(faces=[AnalyzedFace(**face) for face in faces])


@router.post("/faces/analyze-batch", response_model=AnalyzeBatchResponse)
def analyze_batch(req: AnalyzeBatchRequest, request: Request) -> AnalyzeBatchResponse:
    """Detect and embed every face of several images in one request.

    The response carries exactly one entry per submitted image, in request
    order, so the caller never needs an id map. Requests larger than
    ``FACES_MAX_BATCH`` are rejected with ``422`` before any model work.
    A decode failure of one image stays contained to its entry; a model or
    engine failure fails the whole request so the caller retries the batch.

    With ``FACES_OCCLUSION_MODE=filter`` every face of the batch is scored in
    one occlusion pass (engine ``analyze_batch_filter``, design D3); the
    response shape and the per-entry error isolation are unchanged.
    """
    settings = _settings(request)
    if len(req.images) > settings.max_batch:
        raise HTTPException(
            status_code=422,
            detail=(
                f"batch of {len(req.images)} images exceeds the "
                f"FACES_MAX_BATCH limit of {settings.max_batch}"
            ),
        )

    engine = _engine(request)
    occlusion_mode = getattr(settings, "occlusion_mode", OCCLUSION_DEFAULT)
    with request.app.state.batch_semaphore:
        try:
            if occlusion_mode == "filter" and hasattr(engine, "analyze_batch_filter"):
                # The batch holds its device slot via ``batch_semaphore``; the
                # whole request runs on one device worker so the occlusion
                # pass covers every face of the batch in one submission.
                with engine._device() as worker:
                    descriptions = engine.analyze_batch_filter(req.images, worker)
                results = [_batch_entry(descriptions[index]) for index in range(len(req.images))]
            else:
                results = [_analyze_entry(engine, image_b64) for image_b64 in req.images]
        except Exception as exc:  # noqa: BLE001 - engine failure aborts the batch
            raise HTTPException(status_code=500, detail=f"analysis failed: {exc}") from exc
    return AnalyzeBatchResponse(results=results)


@router.post("/faces/detect", response_model=DetectResponse)
def detect(req: DetectRequest, request: Request) -> DetectResponse:
    try:
        boxes = _engine(request).detect(req.image)
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    except Exception as exc:  # noqa: BLE001 - surface a uniform server error
        raise HTTPException(status_code=500, detail=f"detection failed: {exc}") from exc
    return DetectResponse(boxes=[FaceBox(**box) for box in boxes])


@router.post("/faces/embed", response_model=EmbedResponse)
def embed(req: EmbedRequest, request: Request) -> EmbedResponse:
    box = req.box.model_dump() if req.box is not None else None
    try:
        embedding = _engine(request).embed(req.image, box)
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    except Exception as exc:  # noqa: BLE001 - surface a uniform server error
        raise HTTPException(status_code=500, detail=f"embedding failed: {exc}") from exc
    return EmbedResponse(embedding=embedding)


@router.post("/faces/cluster", response_model=ClusterResponse)
def cluster(req: ClusterRequest, request: Request) -> ClusterResponse:
    try:
        labels = _engine(request).cluster(
            req.embeddings,
            req.minClusterSize,
            req.soloFaces,
            req.photoIds,
            req.widths,
            getattr(
                _settings(request), "min_clusterable_face_px", MIN_CLUSTERABLE_FACE_PX
            ),
        )
    except Exception as exc:  # noqa: BLE001 - surface a uniform server error
        raise HTTPException(status_code=500, detail=f"clustering failed: {exc}") from exc
    return ClusterResponse(labels=labels)


@router.post("/faces/cluster-graph", response_model=ClusterGraphResponse)
def cluster_graph(req: ClusterGraphRequest, request: Request) -> ClusterGraphResponse:
    """Group faces from candidate links, one label per submitted face id.

    The caller queries the vector store for each face's neighbours inside the
    clustering radius; this service keeps ownership of the similarity
    thresholds and turns the graph into person labels.
    """
    edges = [(edge.faceId, edge.candidateId, edge.similarity) for edge in req.edges]
    settings = _settings(request)
    algorithm = getattr(settings, "cluster_algo", CLUSTER_ALGO)
    quality_gate = getattr(settings, "quality_gate", QUALITY_GATE_DEFAULT) == "on"
    merge_evidence = getattr(settings, "cluster_merge_evidence", MERGE_EVIDENCE_DEFAULT)
    try:
        labels = _engine(request).cluster_graph(
            req.faceIds,
            edges,
            req.soloFaces,
            photo_ids=req.photoIds,
            widths=req.widths,
            qualities=req.qualities,
            quality_gate=quality_gate,
            min_clusterable_px=getattr(
                settings, "min_clusterable_face_px", MIN_CLUSTERABLE_FACE_PX
            ),
            algorithm=algorithm,
            merge_evidence=merge_evidence,
        )
    except Exception as exc:  # noqa: BLE001 - surface a uniform server error
        raise HTTPException(status_code=500, detail=f"clustering failed: {exc}") from exc
    return ClusterGraphResponse(labels=labels)
