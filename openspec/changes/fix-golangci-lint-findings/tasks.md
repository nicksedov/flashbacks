# Tasks

## 1. websearch (1 finding: errcheck)

- [x] 1.1 Fix the errcheck finding(s) in `backend/websearch` per design
      decision 1 (explicit discard with reason comment). Verify:
      `cd backend/websearch && golangci-lint run ./...` exits 0,
      `go test ./... -count=1` green, `go build ./...` clean.

## 2. exif (7 findings: errcheck)

- [x] 2.1 Fix the 7 errcheck findings in `backend/exif` per design decision
      1. Verify: `cd backend/exif && golangci-lint run ./...` exits 0,
      `go test ./... -count=1` green, `go build ./...` clean.

## 3. embeddings-builder (4 findings: 2 errcheck + 2 staticcheck incl. ST1005)

- [x] 3.1 Fix the 4 findings in `tools/embeddings-builder` per design
      decisions 1 and 3 (lowercase the ST1005 error string). Verify:
      `cd tools/embeddings-builder && golangci-lint run ./...` exits 0,
      `go test ./... -count=1` green, `go build ./...` clean.

## 4. ocr (5 findings: errcheck; bash + toolenv required)

- [x] 4.1 Fix the 5 errcheck findings (`internal/handler/classify.go`,
      `internal/service/classifier.go`) per design decision 1. Verify under
      bash (toolenv must be sourced; `/bin/sh` fails):
      `bash -c '. ./scripts/toolenv.sh && cd backend/ocr && golangci-lint run ./...'`
      exits 0, then `go vet ./...`, `go test -race -cover ./...` green,
      `go build -o ocr ./cmd/server` clean.

## 5. registry (9 findings: 8 errcheck + 1 staticcheck)

- [x] 5.1 Fix the 9 findings in `backend/registry` per design decisions 1
      and 3. Verify: `cd backend/registry && golangci-lint run ./...`
      exits 0, `go test ./... -count=1` green, `go build ./...` clean.

## 6. assistant (15 findings: 12 errcheck + 3 staticcheck incl. S1016, QF1012)

- [x] 6.1 Fix the 15 findings in `backend/assistant` per design decisions 1
      and 3 (S1016 conversions, QF1012 Fprintf rewrite). Verify:
      `cd backend/assistant && golangci-lint run ./...` exits 0,
      `go test ./... -count=1` green, `go build ./...` clean.

## 7. core (70 findings: 50 errcheck + 15 staticcheck + 3 unused + 2 ineffassign)

- [x] 7.1 Fix the 50 errcheck findings in `backend/core` per design
      decision 1 (flag any genuine correctness bug found en route in the
      apply report).
- [x] 7.2 Fix the 15 staticcheck findings per design decision 3.
- [x] 7.3 Delete the 3 `unused` dead-code findings and remove the 2
      `ineffassign` redundant assignments per design decision 4.
- [x] 7.4 Verify: `cd backend/core && golangci-lint run ./...` exits 0,
      `go vet ./...` clean, `go test ./internal/application/... -count=1`
      green, `go build ./...` clean.

## 8. Final sweep

- [x] 8.1 Run `golangci-lint run ./...` in all 8 Go modules (including
      `backend/shared`, which must stay clean) — every module exits 0;
      record per-module results in the apply summary.
- [x] 8.2 `openspec validate` passes for this change; commit the lint fixes
      on `feature/golangci-lint-fixes`.