# face-clustering-identity-recall Specification

## Purpose

Lets the graph-v2 labelling rejoin the satellites of one identity by reading the
strongest mutual cross-component evidence, and keeps the candidate budget wide
enough that this evidence reaches the decision, so one photographed person is
not split across dozens of people.

## Requirements

### Requirement: A merge is decided on the strongest mutual cross-component link

The merge stage SHALL join two components when the strongest link between them
is mutual and clears the calibrated merge floor, provided the required number of
mutual cross links also clears the calibrated support floor. The merge SHALL NOT
be restricted to links that touch the components' representatives.

<!-- focused-spec:id=face-clustering-identity-recall.strongest-mutual-link-merges -->
#### Scenario: A satellite joins its person on the strongest mutual link

- **WHEN** two components of one person have a mutual cross link at similarity 0.78 while their representatives' own pair scores 0.44, and at least the required number of mutual cross links clear the support floor
- **THEN** the merge stage joins the two components into one person

<!-- focused-spec:id=face-clustering-identity-recall.one-way-link-never-merges -->
#### Scenario: A one-way similarity bridge does not merge

- **WHEN** the only cross links between two components are one-way (one component never names the other back)
- **THEN** the components keep their own labels and no merge happens

<!-- focused-spec:id=face-clustering-identity-recall.support-count-required -->
#### Scenario: A single strong link without support stays separate

- **WHEN** two components share exactly one mutual cross link above the merge floor and the required support count is two
- **THEN** the components are not merged

<!-- focused-spec:id=face-clustering-identity-recall.ambiguous-merge-skipped -->
#### Scenario: An ambiguous merge target is skipped

- **WHEN** one component's strongest mutual links to two different components differ by less than the runner-up margin
- **THEN** that component joins neither and keeps its own label

### Requirement: The candidate budget exposes the merge evidence

The recognition job SHALL request, per unassigned face, enough nearest
neighbours that a person's satellites appear among its candidates, and the faces
service SHALL keep ownership of every similarity floor it applies to that graph.

<!-- focused-spec:id=face-clustering-identity-recall.budget-shows-satellites -->
#### Scenario: A wide budget reaches the satellites

- **WHEN** a gallery holds 2 325 faces of one person's dominant cluster and a 46-face satellite whose members are mutually linked to it above the support floor, and the job requests 64 neighbours per face instead of 16
- **THEN** the satellite's links reach the merge decision and the satellite joins the dominant person instead of staying a separate person

<!-- focused-spec:id=face-clustering-identity-recall.merge-evidence-revertible -->
#### Scenario: The merge evidence rule reverts without a code change

- **WHEN** the service is configured with the representative-link merge rule
- **THEN** the merge stage decides on links touching the two representatives only, and the labels match the pre-change behaviour for the same candidate graph

### Requirement: Tuned merge floors are calibrated and bounded

The merge floor, the support count and the support floor SHALL stay calibrated
constants owned by the faces service. A merge SHALL NOT grow a person past the
gallery-share cap.

<!-- focused-spec:id=face-clustering-identity-recall.share-cap-bounds-merge -->
#### Scenario: A merge never exceeds the gallery share cap

- **WHEN** joining two components would put a person above the maximum share of the gallery
- **THEN** the merge is refused and both components keep their own labels

<!-- focused-spec:id=face-clustering-identity-recall.floors-recorded -->
#### Scenario: The replay evidence is recorded

- **WHEN** the tuned merge values are chosen
- **THEN** `docs/faces/clustering-calibration.md` records the production-gallery replay (group counts for the reported split identities, unassigned share, cross-person cluster count) and the LFW numbers with the command and environment

<!-- focused-spec:id=face-clustering-identity-recall.threshold-ordering-kept -->
#### Scenario: Threshold ordering is preserved

- **WHEN** the merge and support floors are set
- **THEN** every raw-cosine clustering floor stays at or above the relaxed recognition floor and the ordering guard passes