# face-preprocessing-evaluation Specification

## Purpose

TBD — describe what the offline preprocessing A/B calibration harness measures and why it exists.

## Requirements

### Requirement: The calibration harness scores a selectable preprocessing variant

The offline calibration harnesses SHALL accept a preprocessing-variant selector
and SHALL score every candidate through the production pipeline (detection,
alignment, embedding, clustering) rather than a reimplementation, so that a
measured number describes what the service would do if the variant shipped. The
selector default SHALL name the variant whose embeddings are identical to the
current pipeline.

<!-- focused-spec:id=face-preprocessing-evaluation.variant-selector-scored -->
#### Scenario: A named variant is scored through the production engine

- **WHEN** the harness is run with an explicit preprocessing variant
- **THEN** every image of the benchmark is embedded by the service's own engine with that variant applied, and the report names the scored variant

<!-- focused-spec:id=face-preprocessing-evaluation.default-variant-baseline -->
#### Scenario: The default variant reproduces the recorded baseline

- **WHEN** the harness is run without a variant selector on a benchmark whose baseline accuracy is recorded
- **THEN** the reported mean accuracy equals the recorded baseline within the run-to-run determinism of the engine

### Requirement: The embedding cache is isolated per preprocessing variant

The embedding cache identity SHALL include the preprocessing variant, so no run
can reuse vectors produced by a different variant, and a second run of the same
variant on the same work directory SHALL embed nothing.

<!-- focused-spec:id=face-preprocessing-evaluation.cache-variant-keyed -->
#### Scenario: Switching variants invalidates cached vectors

- **WHEN** a work directory holds embeddings cached under one variant and the harness is run with a different variant
- **THEN** no cached vector is reused and every benchmark image is embedded again under the new variant

<!-- focused-spec:id=face-preprocessing-evaluation.cache-replay-identical -->
#### Scenario: Replaying a variant reuses its cache

- **WHEN** the harness is run twice with the same variant on the same work directory
- **THEN** the second run embeds zero images and reports the same scores as the first

### Requirement: Variants are compared with paired statistics

When the harness compares two variants on the same benchmark, it SHALL report a
paired comparison on the per-pair decisions — an exact McNemar test — together
with a bootstrap 95% confidence interval for the accuracy difference resampled
over identities, not over pairs, because pairs share images and identities.

<!-- focused-spec:id=face-preprocessing-evaluation.mcnemar-paired -->
#### Scenario: A comparison run prints the McNemar contingency counts and p-value

- **WHEN** the harness compares a candidate variant against the baseline on the benchmark pair set
- **THEN** the report shows the four discordant/concordant contingency counts, the exact McNemar p-value, and the 95% confidence interval of the accuracy difference computed by resampling identities

<!-- focused-spec:id=face-preprocessing-evaluation.bootstrap-over-identities -->
#### Scenario: Identical pipelines yield no significant difference

- **WHEN** a variant that changes nothing is compared with the baseline
- **THEN** the McNemar p-value indicates no significant difference and the confidence interval of the accuracy difference contains zero

### Requirement: The adoption decision rule is recorded before any run

The A/B protocol — primary metric per variant, guardrail metrics, significance
correction, and the numeric acceptance thresholds — SHALL be written to the
preprocessing A/B document before the first comparison run, and every recorded
comparison SHALL state its verdict (adopt / reject) as an evaluation of exactly
that rule.

<!-- focused-spec:id=face-preprocessing-evaluation.rule-recorded-first -->
#### Scenario: A recorded comparison cites the decision rule

- **WHEN** a comparison of a candidate variant against the baseline is recorded in the A/B document
- **THEN** the record lists each guardrail with its measured value and a single verdict derived from the pre-registered thresholds

<!-- focused-spec:id=face-preprocessing-evaluation.reject-keeps-default -->
#### Scenario: A rejected variant does not change the shipped default

- **WHEN** a recorded comparison returns the verdict reject
- **THEN** the service default configuration is unchanged and the variant remains selectable only through explicit configuration