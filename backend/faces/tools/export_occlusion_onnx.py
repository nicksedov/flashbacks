"""Offline export of the adopted FaceOcc occlusion model to ONNX (design D3/D4).

Converts the pinned ``mertakin/FaceOcc`` SafeTensors checkpoint (MIT; U-Net with
a ResNet18 ImageNet-pretrained encoder, 256x256 RGB input, ImageNet mean/std,
single-channel visible-face logits) into a fixed-256x256-input, dynamic-batch
ONNX artifact that the faces service loads at runtime.

The export is an **offline** developer/operator task: it needs PyTorch,
``segmentation_models_pytorch`` and ``safetensors`` (see
``backend/faces/requirements-export.txt``), none of which enter the serving
runtime. After export the tool verifies that the ONNX artifact reproduces the
PyTorch model's visible-face logits on fixture crops within tolerance, and
reports the SafeTensors and ONNX SHA-256 so the operator can record the model
provenance in ``app/config.py`` and ``docs/faces/occlusion-prefilter.md``.

Usage
-----

.. code-block:: text

    python -m tools.export_occlusion_onnx \
        --checkpoint /path/to/model.safetensors \
        --output models/faceocc_v1.onnx \
        [--opset 17] [--tolerance 1e-4]
"""

from __future__ import annotations

import argparse
import hashlib
import sys
from pathlib import Path
from typing import Optional

import numpy as np

from app.occlusion import CANVAS_SIZE, file_sha256, preprocess_batch


def _build_model():
    """The FaceOcc U-Net exactly as the checkpoint's model card documents it.

    ``encoder_weights=None`` is intentional: the released checkpoint already
    contains every trained encoder and decoder parameter, so the ImageNet
    weights are not downloaded separately.
    """
    import segmentation_models_pytorch as smp

    return smp.Unet(
        encoder_name="resnet18",
        encoder_weights=None,
        in_channels=3,
        classes=1,
    )


def _load_checkpoint(model, checkpoint_path: Path) -> None:
    """Load the SafeTensors state dict into *model* with strict matching."""
    from safetensors.torch import load_file

    state_dict = load_file(str(checkpoint_path))
    model.load_state_dict(state_dict, strict=True)
    model.eval()


def _fixture_batch(count: int = 2, seed: int = 0) -> np.ndarray:
    """A deterministic batch of preprocessed 256x256 crops for the parity check."""
    rng = np.random.default_rng(seed)
    crops = [
        rng.integers(0, 256, size=(CANVAS_SIZE, CANVAS_SIZE, 3), dtype=np.uint8)
        for _ in range(count)
    ]
    return preprocess_batch(crops)


def export(
    checkpoint_path: Path,
    output_path: Path,
    opset: int = 17,
    tolerance: float = 1e-4,
) -> dict[str, str]:
    """Export the checkpoint to ONNX and verify numerical parity.

    Returns the recorded provenance: ``checkpointSha256`` and ``onnxSha256``.
    Raises ``RuntimeError`` when the ONNX output diverges from the PyTorch model
    beyond *tolerance*, so a broken export never reaches the service.
    """
    import torch

    model = _build_model()
    _load_checkpoint(model, checkpoint_path)

    output_path.parent.mkdir(parents=True, exist_ok=True)
    dummy = torch.from_numpy(_fixture_batch(1))
    torch.onnx.export(
        model,
        dummy,
        str(output_path),
        input_names=["input"],
        output_names=["visible_logits"],
        dynamic_axes={"input": {0: "batch"}, "visible_logits": {0: "batch"}},
        opset_version=opset,
    )

    # Parity check: the ONNX artifact must reproduce the PyTorch logits.
    import onnxruntime as ort

    session = ort.InferenceSession(str(output_path), providers=["CPUExecutionProvider"])
    batch = _fixture_batch(2)
    with torch.no_grad():
        expected = model(torch.from_numpy(batch)).numpy()
    actual = session.run(None, {"input": batch})[0]
    max_abs = float(np.abs(np.asarray(expected) - np.asarray(actual)).max())
    if max_abs > tolerance:
        raise RuntimeError(
            f"ONNX export diverges from the PyTorch model (max abs diff {max_abs:.2e} "
            f"> tolerance {tolerance:.2e})"
        )

    return {
        "checkpointSha256": file_sha256(checkpoint_path),
        "onnxSha256": file_sha256(output_path),
    }


def main(argv: Optional[list[str]] = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--checkpoint", required=True, type=Path, help="FaceOcc model.safetensors path")
    parser.add_argument("--output", required=True, type=Path, help="Output ONNX path")
    parser.add_argument("--opset", type=int, default=17, help="ONNX opset version")
    parser.add_argument("--tolerance", type=float, default=1e-4, help="Max abs parity difference")
    args = parser.parse_args(argv)

    if not args.checkpoint.is_file():
        print(f"checkpoint not found: {args.checkpoint}", file=sys.stderr)
        return 2

    provenance = export(args.checkpoint, args.output, opset=args.opset, tolerance=args.tolerance)
    print(f"exported {args.output}")
    print(f"checkpointSha256: {provenance['checkpointSha256']}")
    print(f"onnxSha256:       {provenance['onnxSha256']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
