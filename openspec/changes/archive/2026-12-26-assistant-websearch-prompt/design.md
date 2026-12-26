# Design

## Context

See proposal.md — Why. `buildSystemPrompt` in
`backend/assistant/internal/application/agent/agent.go` composes the agent's
system prompt per conversation: a static identity and guidelines block, the
dynamic tool list rendered from `ToolProvider.ToolDefinitions()`, then the
language line and the optional conversation-image line. The tool list already
includes `web_search` (the websearch MCP peer is one of the assistant's tool
peers), so only the static guidance text is missing the web-search wording.

## Goals / Non-Goals

**Goals:**

- The system prompt directs `web_search` use and prescribes web result
  presentation, distinct from the library image results.
- Each scenario is bound to an executable test in the assistant module.

**Non-Goals:**

- No code branch on tool availability: the guideline wording keeps the
  "if `web_search` is available" condition.
- No change to `buildToolList`, the MCP tool provider, the websearch service or
  the conversation summarization prompts.
- No current-date injection; no per-tool dynamic guidance.

## Decisions

1. **Guide in the static guidelines block of `buildSystemPrompt`.** That block
   is where the prompt explains how to use the dynamic tool list, so the web
   wording lives there. Alternative: derive guidance per listed tool —
   rejected: dynamic prompt text and more code for the same outcome.
2. **Conditional wording, not a code branch.** The guideline says "If
   `web_search` is available, never claim you cannot search the web"; the tool
   list already omits `web_search` when the websearch peer is unreachable, so
   the condition matches reality without checking `ToolDefinitions()` in the
   prompt builder.
3. **One test per scenario.** `TestAgent_SystemPromptDirectsWebSearch` and
   `TestAgent_SystemPromptPrescribesWebResultPresentation` replace the previous
   combined prompt test, so each scenario has its own executable evidence
   through the existing `goassistant` runner.
4. **Evidence in scope `current` of `.focused-spec/evidence.yaml`**, next to the
   other `ai-assistant-service.*` bindings, with the `focused-spec` ID markers on
   the delta scenarios.

## Risks / Trade-offs

- Prompt wording is heuristic; a model may still decline a web search → the
  guideline states the capability explicitly and the tool description stays
  model-visible.
- The added lines grow the system prompt slightly (tokens per request) → three
  short lines only.
- The "if `web_search` is available" wording must stay truthful when the
  websearch peer is down → the tool list omits the tool in that case.
