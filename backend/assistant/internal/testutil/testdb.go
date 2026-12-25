// Package testutil provides test fixtures for the assistant service.
package testutil

import (
	"testing"

	"assistant/internal/domain"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// NewTestDB creates a new SQLite in-memory database with the assistant models
// migrated. Returns the database connection and a cleanup function.
func NewTestDB(t *testing.T) (*gorm.DB, func()) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("failed to connect to test database: %v", err)
	}

	// In-memory SQLite databases are scoped to a single connection: pin the
	// pool so every query sees the same schema and data.
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("failed to access test database handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	if err := db.AutoMigrate(&domain.Conversation{}, &domain.ConversationMessage{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}

	return db, func() {
		_ = sqlDB.Close()
	}
}
