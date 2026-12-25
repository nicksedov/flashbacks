package llm

import "fmt"

// NewChatClient creates a chat-completion client for the given provider type.
func NewChatClient(provider, baseURL, apiKey, model string) (ChatClient, error) {
	switch provider {
	case ProviderOllama:
		return NewOllamaChatClient(baseURL, "", model), nil
	case ProviderOllamaCloud:
		if apiKey == "" {
			return nil, fmt.Errorf("API key is required for Ollama Cloud provider")
		}
		return NewOllamaChatClient(baseURL, apiKey, model), nil
	case ProviderOpenAI:
		if apiKey == "" {
			return nil, fmt.Errorf("API key is required for OpenAI provider")
		}
		return NewOpenAICompatibleChatClient(baseURL, apiKey, model), nil
	case ProviderDeepSeek:
		if apiKey == "" {
			return nil, fmt.Errorf("API key is required for DeepSeek provider")
		}
		return NewDeepSeekChatClient(baseURL, apiKey, model), nil
	case ProviderAlibaba:
		if apiKey == "" {
			return nil, fmt.Errorf("API key is required for Alibaba Cloud provider")
		}
		return NewAlibabaChatClient(baseURL, apiKey, model), nil
	default:
		return nil, fmt.Errorf("unsupported LLM provider: %s", provider)
	}
}
