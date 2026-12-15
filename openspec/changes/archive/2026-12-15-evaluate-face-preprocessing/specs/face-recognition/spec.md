# Spec Delta

## ADDED Requirements

### Requirement: The preprocessing variant is selectable and reported

The faces service SHALL select its face-embedding preprocessing variant from
configuration, and the default SHALL be the variant whose embeddings are
identical to the pipeline without any preprocessing. `GET /faces/health` SHALL
report the active variant and a preprocessing version string that changes
whenever the set of variants changes.

<!-- focused-spec:id=face-recognition.preprocess-default-pipeline -->
#### Scenario: The default variant preserves today's embeddings

- **WHEN** the service runs with no preprocessing configured and analyzes a face
- **THEN** the embedding equals the embedding of the pipeline without preprocessing and health reports the default variant

<!-- focused-spec:id=face-recognition.preprocess-configured-variant -->
#### Scenario: A configured variant is selected and reported

- **WHEN** the service starts with a registered variant configured
- **THEN** analysis runs that variant and `GET /faces/health` reports its name and the preprocessing version

<!-- focused-spec:id=face-recognition.preprocess-unknown-falls-back -->
#### Scenario: An unknown variant name falls back to the default

- **WHEN** the service starts with a variant name that is not registered
- **THEN** the service starts with the default variant and health reports the default

### Requirement: Every detected face carries a quality score

Every face returned by analysis SHALL carry a quality score in `[0, 1]` derived
from the sharpness of the aligned crop, the pose estimated from its landmarks,
and its detection confidence. The score SHALL be deterministic for one input and
SHALL NOT change the embedding of the face.

<!-- focused-spec:id=face-recognition.quality-score-reported -->
#### Scenario: Analysis reports a score for each face

- **WHEN** an image with detected faces is analyzed
- **THEN** every returned face includes a quality score between 0 and 1

<!-- focused-spec:id=face-recognition.quality-score-orders-sharpness -->
#### Scenario: A sharper face of the same person scores higher

- **WHEN** two images show the same face at the same size, one sharp and one blurred
- **THEN** the sharp face's quality score is higher than the blurred face's

<!-- focused-spec:id=face-recognition.quality-score-embedding-unchanged -->
#### Scenario: Scoring does not perturb the embedding

- **WHEN** a face is analyzed with quality scoring enabled
- **THEN** its embedding equals the embedding of the default pipeline

### Requirement: Quality gating of clustering is configured, not assumed

The candidate-graph clustering request (`POST /faces/cluster-graph`) SHALL
accept an optional per-face quality score. When quality gating is disabled —
the shipped default — labels SHALL NOT depend on the score. When gating is
enabled, a face whose score is below the configured floor MAY join a person
founded by a qualifying face but SHALL NOT found a person, SHALL NOT anchor a
leftover, and SHALL NOT support a merge.

<!-- focused-spec:id=face-recognition.quality-gate-off-labels-unchanged -->
#### Scenario: With gating off the scores change nothing

- **WHEN** a clustering request carries quality scores and gating is disabled
- **THEN** the returned labels equal the labels of the same request without scores

<!-- focused-spec:id=face-recognition.quality-gate-blocks-founding -->
#### Scenario: A low-quality face cannot found a person

- **WHEN** gating is enabled and a candidate group consists only of faces below the quality floor
- **THEN** no person is formed from that group while a group holding at least one qualifying face still forms

<!-- focused-spec:id=face-recognition.quality-gate-joins-existing -->
#### Scenario: A low-quality face joins a qualifying person

- **WHEN** gating is enabled and a below-floor face links to a person founded by a qualifying face
- **THEN** that face joins the person
