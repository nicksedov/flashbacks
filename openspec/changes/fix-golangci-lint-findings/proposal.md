# Proposal

## Why

A baseline `golangci-lint` run (v2.16.0, default linter set: errcheck, govet,
ineffassign, staticcheck, unused) reported **111 findings across 7 Go
modules**: 85 errcheck, 21 staticcheck, 3 unused, 2 ineffassign. The
errcheck mass (unchecked `defer resp.Body.Close()`, `w.Write`,
`fmt.Fprintf` to buffers, `listener.Close()`) hides real failure modes and
violates the explicit-error-handling rule in `docs/agent/go-services.md` §1.
The golangci-lint gate added to `docs/agent/sdd-workflow.md` §6.1 makes a
clean lint a precondition for declaring work complete; this change clears
the existing baseline so every future change starts from green.

## What Changes

- `backend/core` (70 findings): fix 50 errcheck, 15 staticcheck, 3 unused,
  2 ineffassign.
- `backend/assistant` (15): fix 12 errcheck, 3 staticcheck.
- `backend/registry` (9): fix 8 errcheck, 1 staticcheck.
- `backend/exif` (7): fix 7 errcheck.
- `backend/ocr` (5): fix 5 errcheck.
- `tools/embeddings-builder` (4): fix 2 errcheck, 2 staticcheck.
- `backend/websearch` (1): fix 1 errcheck.
- `backend/shared` is already clean — no change.
- Every fix **preserves observable behavior**: intentionally ignored errors
  become explicit (`_ =` with a reason comment, or a log call where a failure
  is meaningful), dead code flagged by `unused` is deleted, and staticcheck
  findings get their mechanical rewrites. No new error path is introduced
  that a caller could observe, and no API, JSON tag, OpenAPI/MCP contract,
  i18n string, or DI graph entry changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. This is a pure refactor with no spec-level behavior change, so the
change declares `skip_specs: true` in its `.openspec.yaml` instead of
inventing a requirement to satisfy validation.

## Non-goals

- No behavior change of any kind; no new features, no bug-fix semantics
  beyond what the findings literally require.
- No API / MCP contract changes (therefore no `make generate-types`, no
  `webapp/src/types/api.ts` refresh, no webapp or faces changes).
- No `.golangci.yml` config file and no change to the default linter set.
- No refactoring beyond the findings: no renames, no restructuring, no new
  abstractions, no Makefile `lint-*` target changes.
- No new dependencies.

## Impact

- **Code**: 7 Go modules — `backend/{core,assistant,registry,exif,ocr,websearch}`
  and `tools/embeddings-builder`. No public surface changes.
- **Tests**: every touched module's suite must stay green — core
  `go test ./internal/application/... -count=1`, the rest
  `go test ./... -count=1` (ocr with `scripts/toolenv.sh` sourced under bash).
- **Verification**: `golangci-lint run ./...` exits 0 in every touched module
  (the §6.1 gate), plus the module test command and `go build ./...`.
- **Risk**: low; changes are mechanical and test-covered. The one
  behavior-adjacent class is ST1005 (error string capitalization in
  embeddings-builder), which changes an error message string only.