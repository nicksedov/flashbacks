"""Operational-contract checks for backend microservices.

These tests assert the tracked artifacts that keep a backend microservice
deployable and runnable: the SDD workflow instructions, the host-native dev
tooling and the service image. They are the executable evidence for the
`service-deployment` capability.

The gitignored `.roo/` deploy skills are deliberately not asserted here: they
are operator-local assets, verified by their own commands during apply.
"""

from __future__ import annotations

import re
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = "docs/agent/sdd-workflow.md"


def _read(relative: str) -> str:
    return (REPO_ROOT / relative).read_text(encoding="utf-8")


def test_workflow_has_deploy_step() -> None:
    workflow = _read(WORKFLOW)

    assert re.search(r"^###\s+6\.4\b.*deploy", workflow, re.MULTILINE | re.IGNORECASE), (
        "docs/agent/sdd-workflow.md must contain a §6.4 deployment-artifacts step"
    )
    assert "deploy-staging-backend" in workflow, "the step must name the staging deploy skill"
    assert "deploy-production-backend" in workflow, "the step must name the production deploy skill"
    assert "scripts/dev.sh" in workflow, "the step must name the local dev tooling"
    assert "Dockerfile" in workflow, "the step must name the service image definition"


def test_workflow_dod_has_deploy_criterion() -> None:
    workflow = _read(WORKFLOW)

    assert "## 10. Definition of done" in workflow
    dod = workflow.split("## 10. Definition of done", 1)[1].split("## 11.", 1)[0]
    criterion = [line for line in dod.splitlines() if "- [ ]" in line and "deployment" in line.lower()]

    assert criterion, "definition of done must contain a deployment-assets criterion"


def test_dev_stack_manages_faces() -> None:
    dev = _read("scripts/dev.sh")

    services_line = next((line for line in dev.splitlines() if line.startswith("ALL_SERVICES=")), "")
    assert "faces" in services_line, "ALL_SERVICES must include faces"
    assert "/faces/health" in dev, "dev.sh must know the faces health path"
    assert re.search(r"^\s*faces\)", dev, re.MULTILINE), "dev.sh must have a faces case branch"
    assert "FACES_SERVICE_URL" in dev, "dev.sh must default the faces peer URL"

    example = _read(".env.example")
    assert "FACES_SERVICE_URL" in example, ".env.example must document FACES_SERVICE_URL"
    assert "FACES_PORT" in example, ".env.example must document FACES_PORT"


def test_make_has_faces_targets() -> None:
    makefile = _read("Makefile")

    for target in ("build-faces", "run-faces", "dev-faces", "test-faces", "setup-faces"):
        assert re.search(rf"^{re.escape(target)}:", makefile, re.MULTILINE), (
            f"Makefile must define the {target} target"
        )


def test_faces_image_healthcheck_and_user() -> None:
    dockerfile = _read("backend/faces/Dockerfile")

    assert "HEALTHCHECK" in dockerfile, "the faces image must declare a HEALTHCHECK"
    assert "/faces/health" in dockerfile, "the healthcheck must probe /faces/health"
    assert re.search(r"^USER\s+(?!root\b)\S+", dockerfile, re.MULTILINE), (
        "the faces image must run as a non-root user"
    )
    assert re.search(r"\b(useradd|adduser)\b", dockerfile), "the image must create the runtime user"


def _deploy_section() -> str:
    """Return the §6.4 new-microservice section of the SDD workflow."""
    workflow = _read(WORKFLOW)
    return workflow.split("### 6.4", 1)[1].split("## 7.", 1)[0]


def test_workflow_states_registry_contract() -> None:
    section = _deploy_section()

    for token in (
        "REGISTRY_URL",
        "REGISTRY_TOKEN",
        "SERVICE_NAME",
        "SERVICE_ID",
        "SERVICE_HOST",
        "SERVICE_VERSION",
    ):
        assert token in section, f"§6.4 must name the registry bootstrap variable {token}"
    assert "NewResolver" in section, "§6.4 must require discovery-based consumer wiring"
    assert "depends_on" in section and "service_healthy" in section, (
        "§6.4 must require the consumer to wait for the peer to register"
    )
    assert "bootstrap" in section.lower(), "§6.4 must describe the bootstrap fallback"
    assert "heartbeat" in section.lower() or "lease" in section.lower(), (
        "§6.4 must require a kept-alive registration lease"
    )


def test_workflow_lists_every_new_service_surface() -> None:
    section = _deploy_section()

    for surface in (
        "x-registry-client",
        "depends_on: condition: service_healthy",
        "NewResolver",
        "go mod download",
        "flashbacks-staging.seed.env",
        "flashbacks-production.seed.env",
        "test-all",
        "lint-all",
        "docs/architecture.md",
        "openspec/config.yaml",
        "AGENTS.md",
    ):
        assert surface in section, f"the §6.4 checklist must name {surface}"


def test_dev_stack_manages_assistant() -> None:
    dev = _read("scripts/dev.sh")

    services_line = next((line for line in dev.splitlines() if line.startswith("ALL_SERVICES=")), "")
    assert "assistant" in services_line, "ALL_SERVICES must include assistant"
    assert re.search(r"^\s*assistant\)", dev, re.MULTILINE), "dev.sh must have an assistant case branch"
    assert "ASSISTANT_SERVICE_URL" in dev, "dev.sh must default the assistant peer URL"

    example = _read(".env.example")
    assert "ASSISTANT_SERVICE_URL" in example, ".env.example must document ASSISTANT_SERVICE_URL"
    assert "ASSISTANT_PORT" in example, ".env.example must document ASSISTANT_PORT"


def test_make_has_assistant_targets() -> None:
    makefile = _read("Makefile")

    for target in ("build-assistant", "test-assistant", "lint-assistant", "run-assistant", "dev-assistant"):
        assert re.search(rf"^{re.escape(target)}:", makefile, re.MULTILINE), (
            f"Makefile must define the {target} target"
        )

    build_recipe = makefile.split("\nbuild:", 1)[1].split("\n\n", 1)[0]
    assert "assistant" in build_recipe, "the aggregate build target must include the assistant"

    test_go_recipe = makefile.split("\ntest-go:", 1)[1].split("\n\n", 1)[0]
    assert "test-assistant" in test_go_recipe, "test-go must run the assistant tests"

    lint_all_recipe = makefile.split("\nlint-all:", 1)[1].split("\n\n", 1)[0]
    assert "lint-assistant" in lint_all_recipe, "lint-all must lint the assistant"


def test_assistant_image_healthcheck_and_user() -> None:
    dockerfile = _read("backend/Dockerfile")

    assert "AS assistant" in dockerfile, "backend/Dockerfile must declare an assistant runtime stage"
    stage = dockerfile.split("AS assistant", 1)[1].split("\nFROM ", 1)[0]

    assert "HEALTHCHECK" in stage, "the assistant image must declare a HEALTHCHECK"
    assert "/health" in stage, "the healthcheck must probe /health"
    assert re.search(r"^USER\s+(?!root\b)\S+", stage, re.MULTILINE), (
        "the assistant image must run as a non-root user"
    )
    assert re.search(r"\b(useradd|adduser)\b", stage), "the image must create the runtime user"
