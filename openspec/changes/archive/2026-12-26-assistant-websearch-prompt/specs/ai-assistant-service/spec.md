# ai-assistant-service — Delta

## ADDED Requirements

### Requirement: The assistant's system prompt directs web search use

The assistant SHALL include a guideline in its system prompt that routes current or external information questions to `web_search` and forbids claiming that it cannot search the web whenever the tool provider lists `web_search`; questions about the user's photo collection keep using the library tools.

<!-- focused-spec:id=ai-assistant-service.system-prompt-web-search-routing -->
#### Scenario: The system prompt directs the model to search the web

- **WHEN** the assistant builds its system prompt while the tool provider lists `web_search`
- **THEN** the prompt tells the model to use `web_search` for current or external information and never to claim it cannot search the web

### Requirement: The assistant's system prompt prescribes web result presentation

The assistant SHALL instruct the model in its system prompt to present each web search result with its title, URL and snippet and to cite the URLs it used, alongside the library-results guideline that lists images with their paths and key metadata.

<!-- focused-spec:id=ai-assistant-service.system-prompt-web-result-presentation -->
#### Scenario: The system prompt prescribes how web results are presented

- **WHEN** the assistant builds its system prompt
- **THEN** the prompt instructs the model to present web search results as title, URL and snippet with the cited URLs
