# Tasks

## 1. Prompt guidance

- [x] 1.1 Update `buildSystemPrompt` in
      `backend/assistant/internal/application/agent/agent.go` so the identity line
      mentions web lookups and the guidelines carry the web-search routing rule,
      the conditional "never claim you cannot search the web" rule and the split
      library/web result-presentation rules; verify
      `cd backend/assistant && go test ./... -count=1` passes.
- [x] 1.2 Split the prompt test into
      `TestAgent_SystemPromptDirectsWebSearch` and
      `TestAgent_SystemPromptPrescribesWebResultPresentation` in
      `backend/assistant/internal/application/agent/agent_test.go` and bind them
      to the two scenarios in `.focused-spec/evidence.yaml`; verify
      `npx --no-install focused-spec validate --scope current --strict` and
      `focused-spec run --scenario ai-assistant-service.system-prompt-web-search-routing`
      and
      `--scenario ai-assistant-service.system-prompt-web-result-presentation`
      pass, and that the mutation check fails when the prompt wording is
      reverted and passes after restore.
- [ ] 1.3 Verify the assistant module checks:
      `cd backend/assistant && go vet ./... && go build ./...` and
      `golangci-lint run ./...`.

## Workflow follow-up

- Sync the delta into `openspec/specs/ai-assistant-service/spec.md` and verify
  `openspec validate --specs`.
- Archive the change into `openspec/changes/archive/`.
