package domain

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"
)

// TestEmbeddingSetupHashImageFileIDDeclaresUniqueConstraint guards the
// migration contract with the embeddings-builder-owned embedding_setup_hashes
// table.
//
// In PostgreSQL image_file_id carries a single-column UNIQUE constraint
// (embedding_setup_hashes_image_file_id_key), which the GORM PostgreSQL
// migrator reports as a unique column. When the field is not declared with the
// `unique` tag, AutoMigrate emits
//
//	ALTER TABLE embedding_setup_hashes DROP CONSTRAINT uni_embedding_setup_hashes_image_file_id
//
// for a constraint that does not exist and core aborts on startup with
// SQLSTATE 42704. Note that `uniqueIndex` does not set Field.Unique and
// therefore does not avoid the drop.
func TestEmbeddingSetupHashImageFileIDDeclaresUniqueConstraint(t *testing.T) {
	parsed, err := schema.Parse(&EmbeddingSetupHash{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)
	require.Equal(t, "embedding_setup_hashes", parsed.Table)

	field := parsed.LookUpField("ImageFileID")
	require.NotNil(t, field)
	assert.Equal(t, "image_file_id", field.DBName)

	assert.True(t, field.Unique,
		"ImageFileID must stay declared as gorm:\"unique\"; otherwise AutoMigrate tries to drop the "+
			"non-existent constraint uni_embedding_setup_hashes_image_file_id and core cannot start")
	assert.True(t, field.NotNull)
}
