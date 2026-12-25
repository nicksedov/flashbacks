# service-deployment Specification

## Purpose

Defines the operational contract for backend microservices: every service is
buildable, wired into local development, and kept in sync by the SDD workflow
whenever a new microservice is introduced, including the deploy-skill assets
that the workflow enumerates.

## Requirements

### Requirement: The SDD workflow mandates deployment-asset updates for new microservices

The SDD workflow SHALL require that any change introducing a backend microservice update the staging deploy skill, the production deploy skill, the local dev tooling and the shared service documentation, and SHALL enumerate the concrete files to update.

<!-- focused-spec:id=service-deployment.workflow-deploy-step -->
#### Scenario: Workflow contains the deploy-assets step

- **WHEN** an agent reads the SDD workflow document
- **THEN** it finds a dedicated new-microservice deployment-assets step that names the staging and production deploy skill files to update

<!-- focused-spec:id=service-deployment.workflow-definition-of-done -->
#### Scenario: Workflow definition of done includes deployment assets

- **WHEN** an agent checks the SDD workflow definition of done
- **THEN** it contains a criterion that deployment assets were updated for every new or changed microservice

### Requirement: Local development tooling starts every backend microservice

The host-native local dev tooling SHALL manage every backend microservice, so the dev scripts start it with the correct port and health path and the shared environment example documents its peer URL.

<!-- focused-spec:id=service-deployment.local-dev-manages-faces -->
#### Scenario: Dev stack manages the faces service

- **WHEN** a developer starts the host-native dev stack
- **THEN** the faces service is one of the managed services with its port and health path, and the shared environment example defines its peer URL

<!-- focused-spec:id=service-deployment.make-targets-for-faces -->
#### Scenario: Make targets exist for the faces service

- **WHEN** a developer builds, tests or starts the faces service through the Makefile
- **THEN** dedicated make targets for building, testing, running and setting up faces exist

### Requirement: The faces image reports real readiness

The faces container image SHALL run as a non-root user and expose a health probe over its HTTP service, so an orchestrator can gate dependent services on it.

<!-- focused-spec:id=service-deployment.faces-image-healthcheck -->
#### Scenario: Faces image healthcheck and non-root runtime

- **WHEN** the faces image definition is inspected
- **THEN** it declares a healthcheck that probes `/faces/health` and runs the application as a non-root user

### Requirement: The new-microservice checklist mandates registry registration and discovery resolution

The SDD workflow SHALL require a newly introduced backend microservice to
register itself in the service registry and SHALL require every consumer to
resolve it through discovery with a bootstrap fallback, never through a static
peer URL. The checklist SHALL list every surface a new service has to touch.

<!-- focused-spec:id=service-deployment.workflow-registry-step -->
#### Scenario: The workflow step states the registry contract

- **WHEN** an agent reads the SDD workflow new-microservice deployment step
- **THEN** it finds the registry bootstrap requirement (registry endpoint and token, service name, instance id, advertised host, version, self-healing lease registration) and the consumer discovery requirement (registry lookup with a bootstrap fallback)

<!-- focused-spec:id=service-deployment.workflow-surface-list-complete -->
#### Scenario: The checklist names every surface of a new service

- **WHEN** an agent follows the new-microservice checklist
- **THEN** it names the compose registry-client bootstrap block, the consumer `depends_on: service_healthy`, the consumer discovery resolver, the builder manifest copy and dependency download, both the staging and production env seeds, the aggregate `Makefile` build/test/lint targets, `docs/architecture.md`, `openspec/config.yaml` and `AGENTS.md`

### Requirement: A newly added backend service is discoverable by its consumers

A backend service introduced by a change SHALL register itself in the registry
with a time-to-live lease and SHALL be resolvable by every consumer through
discovery, so no consumer depends on a static peer address and the service can
move without redeploying its consumers.

<!-- focused-spec:id=service-deployment.new-service-registers -->
#### Scenario: The new service appears in discovery after startup

- **WHEN** the newly added backend service starts with the registry bootstrap variables
- **THEN** discovery for that service name returns its advertised address

<!-- focused-spec:id=service-deployment.consumer-resolves-new-service -->
#### Scenario: A consumer resolves the new service from the registry

- **WHEN** a consumer resolves the newly added service while the registry reports an instance
- **THEN** the consumer uses the registry-registered address instead of its static bootstrap address

### Requirement: The assistant service is wired for local development and images

The new backend service SHALL be a first-class member of the local development
tooling and the service image definition: the dev script manages it with its port
and health path, the Makefile has build/run/test targets for it, the shared
environment example documents its peer URL, and the image declares a healthcheck
and runs as a non-root user.

<!-- focused-spec:id=service-deployment.local-dev-manages-assistant -->
#### Scenario: Dev stack manages the assistant service

- **WHEN** a developer starts the host-native dev stack
- **THEN** the assistant is one of the managed services with its port and health path, and the shared environment example defines its peer URL

<!-- focused-spec:id=service-deployment.make-targets-for-assistant -->
#### Scenario: Make targets exist for the assistant service

- **WHEN** a developer builds or tests the assistant service through the Makefile
- **THEN** dedicated `build-assistant` and `test-assistant` targets exist and are part of the aggregate build and test targets

<!-- focused-spec:id=service-deployment.assistant-image-healthcheck -->
#### Scenario: Assistant image healthcheck and non-root runtime

- **WHEN** the assistant image definition is inspected
- **THEN** it declares a healthcheck that probes the service health endpoint, and the runtime stage switches to a non-root user
