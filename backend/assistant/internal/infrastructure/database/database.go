// Package database opens the assistant's connection to the shared database and
// owns the conversation schema.
package database

import (
	"fmt"

	"assistant/internal/domain"
	"assistant/internal/infrastructure/config"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// dsn builds the PostgreSQL connection string from the configuration.
func dsn(cfg *config.Config) string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName)
}

// Open connects to PostgreSQL and migrates the assistant-owned tables.
func Open(cfg *config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn(cfg)), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := Migrate(db); err != nil {
		return nil, fmt.Errorf("migrate assistant schema: %w", err)
	}
	return db, nil
}

// Migrate creates and updates the assistant-owned tables. The conversation
// tables keep the schema core created, so existing rows stay valid and the
// migration is a no-op on an already-present schema.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(&domain.Conversation{}, &domain.ConversationMessage{})
}

// Ready reports whether the database answers a ping, for the health endpoint.
func Ready(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database is not configured")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("database handle: %w", err)
	}
	return sqlDB.Ping()
}
