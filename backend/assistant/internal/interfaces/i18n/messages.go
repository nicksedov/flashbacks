// Package i18n holds the assistant service's user-facing messages.
package i18n

// MessageKey identifies a translatable message.
type MessageKey string

// Message keys used by the assistant chat API.
const (
	MsgChatInvalidRequest        MessageKey = "chat.invalid_request"
	MsgChatConversationNotFound  MessageKey = "chat.conversation_not_found"
	MsgChatInvalidConversationID MessageKey = "chat.invalid_conversation_id"
	MsgChatContentRequired       MessageKey = "chat.content_required"
	MsgChatLlmNoChatSupport      MessageKey = "chat.llm_no_chat_support"
	MsgChatConversationDeleted   MessageKey = "chat.conversation_deleted"
	MsgChatNotConfigured         MessageKey = "chat.not_configured"
	MsgInternalUnauthorized      MessageKey = "internal.unauthorized"
	MsgInternalMissingUser       MessageKey = "internal.missing_user"
)

// messages maps a language code to its translations. en and ru must stay in
// sync: every key exists in both maps (asserted by the package test).
var messages = map[string]map[MessageKey]string{
	"en": {
		MsgChatInvalidRequest:        "Invalid request body",
		MsgChatConversationNotFound:  "Conversation not found",
		MsgChatInvalidConversationID: "Invalid conversation ID",
		MsgChatContentRequired:       "Content is required",
		MsgChatLlmNoChatSupport:      "LLM provider does not support chat/function calling",
		MsgChatConversationDeleted:   "Conversation deleted",
		MsgChatNotConfigured:         "LLM chat provider is not configured",
		MsgInternalUnauthorized:      "Unauthorized",
		MsgInternalMissingUser:       "Missing user identity",
	},
	"ru": {
		MsgChatInvalidRequest:        "Неверное тело запроса",
		MsgChatConversationNotFound:  "Диалог не найден",
		MsgChatInvalidConversationID: "Неверный ID диалога",
		MsgChatContentRequired:       "Содержимое обязательно",
		MsgChatLlmNoChatSupport:      "LLM-провайдер не поддерживает чат/вызов функций",
		MsgChatConversationDeleted:   "Диалог удален",
		MsgChatNotConfigured:         "LLM-провайдер для чата не настроен",
		MsgInternalUnauthorized:      "Неавторизованный запрос",
		MsgInternalMissingUser:       "Не передан идентификатор пользователя",
	},
}

// GetMessage returns the translation of key in lang, falling back to English.
func GetMessage(key MessageKey, lang string) string {
	if langMessages, ok := messages[lang]; ok {
		if text, ok := langMessages[key]; ok {
			return text
		}
	}
	if text, ok := messages["en"][key]; ok {
		return text
	}
	return string(key)
}

// ErrorResponseResolved builds the standard error body for a translated message.
func ErrorResponseResolved(key MessageKey, lang string) map[string]string {
	return map[string]string{"error": GetMessage(key, lang)}
}

// ValidationErrorResolved builds the validation error body.
func ValidationErrorResolved(key MessageKey, lang string) map[string]string {
	return map[string]string{"error": GetMessage(key, lang), "type": "validation"}
}

// SuccessResponseResolved builds the standard success body.
func SuccessResponseResolved(key MessageKey, lang string, data any) map[string]any {
	resp := map[string]any{"message": GetMessage(key, lang)}
	if data != nil {
		resp["data"] = data
	}
	return resp
}
