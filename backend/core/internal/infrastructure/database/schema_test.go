package database

import (
	"testing"

	"github.com/flashbacks/core/internal/domain"
)

// TestCoreMigrationsExcludeConversationTables guards the ownership boundary: the
// conversation tables are created and owned by the assistant service, so core
// must not migrate or drop them.
func TestCoreMigrationsExcludeConversationTables(t *testing.T) {
	for _, model := range migrationModels {
		switch model.(type) {
		case *domain.Conversation, *domain.ConversationMessage:
			t.Fatalf("core migration list must not contain %T", model)
		}
	}
}
