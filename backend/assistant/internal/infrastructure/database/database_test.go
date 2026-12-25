package database

import (
	"testing"

	"assistant/internal/domain"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openMemoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sqlite handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func TestMigrateCreatesConversationTables(t *testing.T) {
	db := openMemoryDB(t)

	if err := Migrate(db); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	for _, table := range []string{"conversations", "conversation_messages"} {
		if !db.Migrator().HasTable(table) {
			t.Errorf("expected table %s to exist", table)
		}
	}

	conv := domain.Conversation{UserID: 1, ImagePath: "/photos/a.jpg", Title: "t", Language: "en"}
	if err := db.Create(&conv).Error; err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	msg := domain.ConversationMessage{ConversationID: conv.ID, Role: "user", Content: "hello"}
	if err := db.Create(&msg).Error; err != nil {
		t.Fatalf("insert message: %v", err)
	}

	var loaded domain.ConversationMessage
	if err := db.First(&loaded, msg.ID).Error; err != nil {
		t.Fatalf("read message: %v", err)
	}
	if loaded.ConversationID != conv.ID || loaded.Content != "hello" {
		t.Errorf("unexpected stored message: %+v", loaded)
	}
}

func TestReadyReportsDatabaseState(t *testing.T) {
	db := openMemoryDB(t)
	if err := Ready(db); err != nil {
		t.Errorf("expected ready on an open sqlite handle, got %v", err)
	}
	if err := Ready(nil); err == nil {
		t.Error("expected an error when no database is configured")
	}
}
