package imaging

import (
	"context"
	"testing"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
	"github.com/flashbacks/core/internal/testutil"
	"github.com/flashbacks/core/internal/testutil/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcessGPSForPath_NonJPEGFails(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)

	result := ProcessGPSForPath(
		context.Background(),
		"/test/image.png",
		40.7128,
		-74.0060,
		nil,
		imageFileRepo,
		metadataRepo,
		mocks.NewMockExifClient(),
		settingsLoader,
	)

	assert.False(t, result.Success, "expected not success")
	assert.False(t, result.Skipped, "expected not skipped")
	assert.True(t, result.Failed, "expected failed")
	assert.Error(t, result.Error, "expected error")
}

func TestProcessGPSForPath_NonExistentFileFails(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)

	result := ProcessGPSForPath(
		context.Background(),
		"/test/nonexistent.jpg",
		40.7128,
		-74.0060,
		nil,
		imageFileRepo,
		metadataRepo,
		mocks.NewMockExifClient(),
		settingsLoader,
	)

	assert.False(t, result.Success, "expected not success")
	assert.False(t, result.Skipped, "expected not skipped")
	assert.True(t, result.Failed, "expected failed")
	assert.Error(t, result.Error, "expected error")
}

func TestProcessGPSForPath_ExistingGeolocationSkipped(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)

	// Create a test image file
	imageFile := &domain.ImageFile{
		Path: "/test/image.jpg",
	}
	require.NoError(t, db.Create(imageFile).Error)

	// Create existing metadata with geolocation
	geoID := uint(1)
	existingMeta := &domain.ImageMetadata{
		ImageFileID:    imageFile.ID,
		GeolocationRef: &geoID,
	}
	require.NoError(t, db.Create(existingMeta).Error)

	result := ProcessGPSForPath(
		context.Background(),
		"/test/image.jpg",
		40.7128,
		-74.0060,
		&geoID,
		imageFileRepo,
		metadataRepo,
		mocks.NewMockExifClient(),
		settingsLoader,
	)

	assert.False(t, result.Success, "expected not success")
	assert.True(t, result.Skipped, "expected skipped")
	assert.False(t, result.Failed, "expected not failed")
}

func TestProcessGPSForPath_SuccessfulGPSWriteCreatesMetadata(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)

	// Create a test image file
	imageFile := &domain.ImageFile{
		Path: "/test/image.jpg",
	}
	require.NoError(t, db.Create(imageFile).Error)

	geoID := uint(1)
	result := ProcessGPSForPath(
		context.Background(),
		"/test/image.jpg",
		40.7128,
		-74.0060,
		&geoID,
		imageFileRepo,
		metadataRepo,
		mocks.NewMockExifClient(),
		settingsLoader,
	)

	assert.True(t, result.Success, "expected success")
	assert.False(t, result.Skipped, "expected not skipped")
	assert.False(t, result.Failed, "expected not failed")
}

func TestProcessGPSForPath_EXIFWriteFailureFails(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)

	// Create a test image file
	imageFile := &domain.ImageFile{
		Path: "/test/image.jpg",
	}
	require.NoError(t, db.Create(imageFile).Error)

	geoID := uint(1)
	mockExif := &mocks.MockExifClient{
		WriteErr: assert.AnError,
	}

	result := ProcessGPSForPath(
		context.Background(),
		"/test/image.jpg",
		40.7128,
		-74.0060,
		&geoID,
		imageFileRepo,
		metadataRepo,
		mockExif,
		settingsLoader,
	)

	assert.False(t, result.Success, "expected not success")
	assert.False(t, result.Skipped, "expected not skipped")
	assert.True(t, result.Failed, "expected failed")
	assert.Error(t, result.Error, "expected error")
}
