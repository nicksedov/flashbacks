# face-recognition — Delta

## ADDED Requirements

### Requirement: The recognition job records the configuration fingerprint of its successful runs
The recognition job SHALL record in a persistent run-metadata store the
configuration fingerprint of the faces service that produced the last successful
analysis pass, together with the time of that success. The fingerprint identifies
the embedding-affecting faces-service configuration; identical configurations
SHALL produce the same fingerprint and any change of one such setting SHALL
produce a different fingerprint.

#### Scenario: A successful pass stores its fingerprint
- **WHEN** a recognition pass completes without error against a faces service
  whose health reports the fingerprint `fp-1`
- **THEN** the run-metadata store holds the fingerprint `fp-1` and the success
  timestamp
<!-- focused-spec:id=face-recognition.run-metadata-stores-fingerprint -->
- **EVIDENCE**: planned: core unit test — fake faces client whose health reports
  a fixed fingerprint; after a completed pass, the run-metadata row carries that
  fingerprint and a non-zero timestamp.

### Requirement: A faces-service configuration change invalidates and re-runs the gallery automatically
When the fingerprint reported by the faces service health differs from the
fingerprint of the last successful pass, the recognition job SHALL invalidate the
gallery automatically: every image SHALL be re-analysed, the generated people
rebuilt and the generated exemplar references cleared, while manual people and
manual face assignments are preserved. When the fingerprint matches, the job
SHALL NOT invalidate anything.

#### Scenario: A changed fingerprint triggers full invalidation
- **WHEN** the faces service health reports fingerprint `fp-2` while the run
  metadata holds `fp-1`
- **THEN** the next pass re-analyses every image and rebuilds the generated
  people instead of skipping the already-analysed photos
<!-- focused-spec:id=face-recognition.changed-fingerprint-invalidates -->
- **EVIDENCE**: planned: core unit test — seed images with stored faces and a
  generated person, stub the health fingerprint to a new value, run one pass,
  assert every image was re-analysed and the generated person was rebuilt.

#### Scenario: An unchanged fingerprint keeps incremental behaviour
- **WHEN** the faces service health reports the same fingerprint the run
  metadata holds
- **THEN** the pass analyses only the images the current analyser has not seen
  and does not discard stored people
<!-- focused-spec:id=face-recognition.same-fingerprint-is-incremental -->
- **EVIDENCE**: planned: core unit test — seed one already-analysed image and a
  generated person, stub the health fingerprint to the stored value, run one
  pass, assert the analysed-image count is zero and the person survives.

#### Scenario: A missing fingerprint never invalidates
- **WHEN** the faces service health reports no fingerprint (older service or
  unreachable)
- **THEN** the job keeps the stored fingerprint, invalidates nothing and runs
  with its normal behaviour
<!-- focused-spec:id=face-recognition.missing-fingerprint-never-invalidates -->
- **EVIDENCE**: planned: core unit test — stub a health payload without
  `configFingerprint`, run a pass, assert no invalidation occurred and the
  stored fingerprint is unchanged.

#### Scenario: A failed pass does not update the fingerprint
- **WHEN** a pass against a faces service reporting fingerprint `fp-2` fails
  before completing
- **THEN** the run metadata still holds `fp-1`, so the next pass invalidates
  again instead of treating `fp-2` as already applied
<!-- focused-spec:id=face-recognition.failed-pass-keeps-old-fingerprint -->
- **EVIDENCE**: planned: core unit test — stub a failing analysis, run a pass,
  assert the stored fingerprint remains the previous value.

### Requirement: The faces service reports its configuration fingerprint
The faces service SHALL expose, in `GET /faces/health`, a `configFingerprint`
string computed deterministically from its embedding-affecting configuration.
The fingerprint SHALL be stable across restarts for one configuration and SHALL
change when any embedding-affecting setting changes.

#### Scenario: Health reports the fingerprint
- **WHEN** `GET /faces/health` is called
- **THEN** the response contains a non-empty `configFingerprint` string
<!-- focused-spec:id=face-recognition.health-reports-fingerprint -->
- **EVIDENCE**: planned: faces pytest — health payload contains a non-empty
  `configFingerprint`.

#### Scenario: The fingerprint changes with the model pack
- **WHEN** the service is started with `FACES_MODEL_NAME` set to a different
  pack than the default
- **THEN** the reported `configFingerprint` differs from the default-configuration
  fingerprint
<!-- focused-spec:id=face-recognition.fingerprint-follows-model-pack -->
- **EVIDENCE**: planned: faces pytest — build settings with two different
  `FACES_MODEL_NAME` values, compute the fingerprint for each, assert they
  differ.