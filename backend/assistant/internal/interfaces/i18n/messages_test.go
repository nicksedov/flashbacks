package i18n

import "testing"

func TestLocalesStayInSync(t *testing.T) {
	en, ru := messages["en"], messages["ru"]
	if len(en) == 0 || len(ru) == 0 {
		t.Fatal("en and ru locales must both be populated")
	}
	for key := range en {
		if ru[key] == "" {
			t.Errorf("message %q is missing in ru", key)
		}
	}
	for key := range ru {
		if en[key] == "" {
			t.Errorf("message %q is missing in en", key)
		}
	}
}

func TestGetMessageFallsBackToEnglish(t *testing.T) {
	if got := GetMessage(MsgChatConversationNotFound, "ru"); got != "Диалог не найден" {
		t.Errorf("unexpected ru message %q", got)
	}
	if got := GetMessage(MsgChatConversationNotFound, "de"); got != "Conversation not found" {
		t.Errorf("expected en fallback, got %q", got)
	}
}
