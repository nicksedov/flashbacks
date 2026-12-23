# face-occlusion Specification

## Purpose

Defines how the faces service measures how much of a face is occluded using the
adopted open-weights FaceOcc visible-face segmentation model, how that model
artifact is sourced and pinned, and how the measurement is calibrated before it
can filter faces.

## Requirements

### Requirement: Occlusion coverage is measured on the canonical face oval

The faces service SHALL score every occlusion-enabled analyzed face by the
share of the canonical face oval that the adopted visible-face segmentation
model predicts as not visible (occluder or background) on the aligned face crop
rendered at the model's 256×256 input canvas. Occlusion coverage SHALL be in
`[0, 1]`. A face SHALL be strongly occluded when its coverage is at least 0.50
of the canonical oval.

<!-- focused-spec:id=face-occlusion.clean-face-coverage -->
#### Scenario: A clean face covers none of the oval

- **WHEN** a face with no occluder is scored
- **THEN** its occlusion coverage is below the 0.50 strong-occlusion floor and within `[0, 1]`

<!-- focused-spec:id=face-occlusion.half-oval-strongly-occluded -->
#### Scenario: An occluder covering half the oval is strongly occluded

- **WHEN** an occluder covers at least half of a face's canonical oval
- **THEN** its occlusion coverage is at least 0.50

### Requirement: The occlusion model is an adopted open-weights artifact with recorded provenance

The faces service SHALL use a pinned ONNX export of the open-weights FaceOcc
visible-face segmentation model (`mertakin/FaceOcc`, MIT) and SHALL NOT train a
model or download model files at runtime. The model version, source repository
and revision, license and ONNX checksum SHALL be recorded in the service
configuration and calibration documentation.

<!-- focused-spec:id=face-occlusion.open-weights-artifact -->
#### Scenario: The packaged model is the pinned open-weights export

- **WHEN** the occlusion model artifact is prepared for the service
- **THEN** it is an ONNX export of the recorded FaceOcc checkpoint with its version, source revision, MIT license and checksum recorded, and no model training is involved

<!-- focused-spec:id=face-occlusion.packaged-offline-model -->
#### Scenario: The packaged model loads without network access

- **WHEN** occlusion scoring is enabled on an offline host
- **THEN** the model loads from the recorded artifact, its version and checksum match the recorded values, and no network access is attempted

### Requirement: The exported artifact ships with attribution and no training dependencies

Only the MIT-licensed ONNX model artifact SHALL ship, together with its
license/NOTICE attribution, and SHALL carry no third-party dataset or gallery
image. The offline export from the pinned SafeTensors checkpoint SHALL be
reproducible and numerically verified against the checkpoint before packaging,
and PyTorch export dependencies SHALL NOT enter the serving runtime.

<!-- focused-spec:id=face-occlusion.export-parity -->
#### Scenario: The export tool reproduces the checkpoint output

- **WHEN** the offline export tool converts the pinned FaceOcc checkpoint to ONNX
- **THEN** the ONNX artifact accepts dynamic-batch 256×256 RGB input and reproduces the checkpoint's visible-face probabilities within tolerance

<!-- focused-spec:id=face-occlusion.artifact-ships-with-attribution -->
#### Scenario: The service image ships only the pinned artifact and attribution

- **WHEN** the service image is built with the occlusion model
- **THEN** it contains the pinned ONNX artifact and its license/NOTICE attribution, no dataset files, and no PyTorch dependency

### Requirement: The synthetic occlusion ladder covers coverage and occluder kinds

The offline calibration harness SHALL generate a deterministic,
evaluation-only synthetic occlusion ladder over own-gallery aligned face crops
covering 5% to 90% of the canonical oval with solid, textured, skin-toned and
dark-bar occluders over the eyes, mouth, lower face, half face and random
regions, each sample carrying its ground-truth mask and coverage. The ladder
SHALL NOT be used to train the model.

<!-- focused-spec:id=face-occlusion.synthetic-ladder-coverage -->
#### Scenario: The ladder sweeps coverage and regions with ground truth

- **WHEN** the synthetic occlusion ladder is generated
- **THEN** it yields crops spanning 5% to 90% oval coverage across the occluder kinds and face regions, each with its ground-truth mask and coverage

<!-- focused-spec:id=face-occlusion.synthetic-ladder-deterministic -->
#### Scenario: The same seed reproduces the same ladder

- **WHEN** the ladder is generated twice with the same seed and base faces
- **THEN** both runs produce identical crops, masks and coverage values

### Requirement: Calibration measures accuracy and false positives per face-size band

The offline calibration harness SHALL evaluate the adopted occlusion model on an
own-gallery evaluation set of identities/photos and on the synthetic ladder,
reporting coverage error, recall at coverage ≥ 0.50 and clean-face
false-positive rate separately for faces below and at or above the weak-face
boundary (96 px). Selected per-band filter floors SHALL be backed by that
recorded report.

<!-- focused-spec:id=face-occlusion.calibration-size-bands -->
#### Scenario: Calibration reports separate small-face and full-face metrics

- **WHEN** the calibration harness runs on its evaluation set
- **THEN** it reports coverage error, high-coverage recall and clean-face false-positive rate for small faces and full-size faces separately

<!-- focused-spec:id=face-occlusion.calibration-hard-negatives -->
#### Scenario: Clean hard negatives are included in the false-positive rate

- **WHEN** the evaluated clean faces include glasses, beards, hats, profiles, shadows or blur
- **THEN** the clean-face false-positive report includes them and the selected floors are judged against that rate

<!-- focused-spec:id=face-occlusion.calibration-recorded-floors -->
#### Scenario: Recorded filter floors come from the calibration report

- **WHEN** occlusion filter thresholds are configured for enablement
- **THEN** the recorded calibration document states the selected small-face and full-face floors with their measured clean-face false-positive rate and high-coverage recall, together with the model version, source, license and checksum