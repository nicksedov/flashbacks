# Design

## Context

See proposal.md — Why. Current state: 111 findings across 7 Go modules with
golangci-lint v2.16.0's default linter set (no `.golangci.yml` exists):
errcheck 85, staticcheck 21, unused 3, ineffassign 2; `backend/shared` is
clean. Constraints that shape the approach:

- Every fix must preserve observable behavior (the proposal scopes this as a
  pure refactor); each module's test suite must stay green.
- `backend/ocr` only compiles under `bash` with `scripts/toolenv.sh` sourced
  (Tesseract CGO); `/bin/sh` fails with typecheck errors, not real findings.
- The gate itself is already specified in `docs/agent/sdd-workflow.md` §6.1:
  fix findings, suppress only with a reasoned `//nolint:<linter>` comment,
  re-run until clean.

## Goals / Non-Goals

**Goals:**

- Zero `golangci-lint run ./...` findings (exit 0) in every touched module.
- Module test suites and `go build ./...` stay green after each module.
- Minimal, in-place diffs — no restructuring beyond what a finding requires.

**Non-Goals:**

- No linter configuration: no `.golangci.yml`, no changes to the default
  linter set, no blanket `//nolint` blocks.
- No Wire DI graph changes (therefore no `wire_gen.go` regeneration), no
  clean-architecture layer moves — fixes stay in the layer where the finding
  lives.
- No inter-service communication changes (core → exif/ocr/faces/assistant
  REST and MCP call paths are untouched); no OpenAPI/MCP contract, JSON tag,
  i18n, or webapp changes.
- No Makefile/CI changes.

## Decisions

1. **errcheck — explicit discard, not error propagation.** Unchecked errors
   become `_ = f()` (with `defer func() { _ = ... }()` where a deferred call
   is involved), plus a short reason comment where the discard is deliberate
   (e.g. `defer resp.Body.Close()` on an already-consumed body,
   `fmt.Fprintf` to an `http.ResponseWriter` where a client-disconnect error
   is unactionable). Rationale: propagating these errors would add new
   observable error paths and balloon the diff past lint scope; logging every
   ignored error would change log output and risk noise. **Exception:** if an
   unchecked error reveals a genuine correctness bug (a failure that invalidates
   the result being returned), fix it minimally and call it out in the apply
   report.
2. **Test-code findings get the same treatment** — `_ =` on cleanups and
   writes inside tests; no new assertions, test semantics unchanged.
3. **staticcheck — apply the suggested mechanical rewrites only:** `S1016`
   type conversion instead of struct literal (assistant LLM clients), `QF1012`
   `fmt.Fprintf` instead of `WriteString(fmt.Sprintf(...))`, `QF1002`/`QF1003`
   tagged switches, `ST1005` lowercased error string (embeddings-builder).
   No semantic restructuring.
4. **unused / ineffassign — delete the flagged dead code / redundant
   assignments in place.** The linter already accounts for test references;
   verify at deletion time anyway.
5. **Module order, smallest first:** websearch (1) → exif (7) →
   embeddings-builder (4) → ocr (5) → registry (9) → assistant (15) →
   core (70). Each module is gated on its own before the next:
   `golangci-lint run ./...` clean + module test command + `go build ./...`
   (ocr additionally `go vet ./...`; core runs `go vet ./...` and
   `go test ./internal/application/... -count=1` per `go-services.md` §3).
6. **Keep the default linter set** so the cleared baseline matches exactly
   what §6.1 documents; a shared config file is a separate decision.

## Risks / Trade-offs

- **Behavior drift** from mechanical rewrites (e.g. dropping an assignment a
  later reader expects). Mitigation: per-module test suites, minimal diffs,
  and the apply report records every judgment-call finding.
- **ST1005** changes one error message string in the embeddings-builder CLI
  (cosmetic; no contract, no API consumer).
- **`unused` deletions** remove code a future feature might have wanted; it
  stays in git history.
- **ocr toolchain**: lint/test commands must run under bash with
  `scripts/toolenv.sh` sourced; the task list encodes this explicitly.