package imaging

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
	"github.com/flashbacks/core/internal/testutil"
	"github.com/flashbacks/core/internal/testutil/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingResolver counts geolocation resolutions to assert single-name-
// resolution behavior.
type countingResolver struct {
	calls atomic.Int64
	mu    sync.Mutex
	entry *domain.GeolocationCache
	err   error
}

func (r *countingResolver) ResolveGeolocation(lat, lng float64) (*domain.GeolocationCache, error) {
	r.calls.Add(1)
	r.mu.Lock()
	entry, err := r.entry, r.err
	r.mu.Unlock()
	return entry, err
}

func newTestGeoEntry() *domain.GeolocationCache {
	return &domain.GeolocationCache{
		GPSLatitude:  55.7558,
		GPSLongitude: 37.6173,
		NameLocal:    "Москва",
		NameEng:      "Moscow",
	}
}

func setupGPSJobService(t *testing.T) (*GpsBatchJobService, *mocks.MockExifClient, *countingResolver, func()) {
	t.Helper()
	db, cleanup := testutil.NewTestDB(t)
	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)
	mockExif := mocks.NewMockExifClient()
	resolver := &countingResolver{entry: newTestGeoEntry()}
	svc := NewGpsBatchJobService(imageFileRepo, metadataRepo, mockExif, settingsLoader, resolver)
	return svc, mockExif, resolver, cleanup
}

func TestGPSJobService_CountersAndSingleNameResolution(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)
	mockExif := mocks.NewMockExifClient()
	resolver := &countingResolver{entry: newTestGeoEntry()}
	svc := NewGpsBatchJobService(imageFileRepo, metadataRepo, mockExif, settingsLoader, resolver)

	// Three indexed images without GPS (success), one missing (failed),
	// one already having GPS (skipped).
	var paths []string
	for i := 0; i < 3; i++ {
		img := &domain.ImageFile{Path: "/test/ok" + string(rune('0'+i)) + ".jpg"}
		require.NoError(t, db.Create(img).Error)
		paths = append(paths, img.Path)
	}
	paths = append(paths, "/test/missing.jpg")
	skipped := &domain.ImageFile{Path: "/test/skipped.jpg"}
	require.NoError(t, db.Create(skipped).Error)
	geoID := uint(1)
	require.NoError(t, db.Create(&domain.ImageMetadata{ImageFileID: skipped.ID, GeolocationRef: &geoID}).Error)
	paths = append(paths, skipped.Path)

	id, total, err := svc.StartJob(paths, 55.7558, 37.6173)
	require.NoError(t, err)
	assert.Equal(t, len(paths), total)

	result := svc.Wait(context.Background(), id)
	assert.Equal(t, GpsJobStatusCompleted, result.Status)
	assert.Equal(t, 3, result.Success)
	assert.Equal(t, 1, result.Failed)
	assert.Equal(t, 1, result.Skipped)
	assert.Equal(t, len(paths), result.Total)

	status, ok := svc.GetStatus(id)
	require.True(t, ok)
	assert.Equal(t, GpsJobStatusCompleted, status.Status)
	assert.Equal(t, 3, status.Success)
	assert.Equal(t, 1, status.Failed)
	assert.Equal(t, 1, status.Skipped)
	assert.Equal(t, "Москва", status.NameLocal)
	assert.Equal(t, "Moscow", status.NameEng)

	// Names resolve exactly once for the whole job (single resolution).
	assert.Equal(t, int64(1), resolver.calls.Load(), "expected exactly one name resolution")
}

func TestGPSJobService_EmptyPathsRejected(t *testing.T) {
	svc, _, _, cleanup := setupGPSJobService(t)
	defer cleanup()

	_, _, err := svc.StartJob(nil, 55.7558, 37.6173)
	require.Error(t, err)
}

func TestGPSJobService_PathCapEnforced(t *testing.T) {
	svc, _, _, cleanup := setupGPSJobService(t)
	defer cleanup()

	paths := make([]string, MaxGpsBatchJobPaths+1)
	for i := range paths {
		paths[i] = "/test/x.jpg"
	}
	_, _, err := svc.StartJob(paths, 55.7558, 37.6173)
	require.Error(t, err)
}

func TestGPSJobService_CancelStopsProgress(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)
	mockExif := mocks.NewMockExifClient()
	resolver := &countingResolver{entry: newTestGeoEntry()}
	svc := NewGpsBatchJobService(imageFileRepo, metadataRepo, mockExif, settingsLoader, resolver)

	var paths []string
	for i := 0; i < 50; i++ {
		img := &domain.ImageFile{Path: "/test/cancel/img" + fmt.Sprintf("%02d", i) + ".jpg"}
		require.NoError(t, db.Create(img).Error)
		paths = append(paths, img.Path)
	}

	id, total, err := svc.StartJob(paths, 55.7558, 37.6173)
	require.NoError(t, err)
	assert.Equal(t, 50, total)

	// Cancel as soon as some progress is visible.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		svc.Cancel(id)
		status, ok := svc.GetStatus(id)
		require.True(t, ok)
		if status.Status == GpsJobStatusCancelled {
			break
		}
		if status.Processed >= 1 {
			svc.Cancel(id)
		}
		time.Sleep(10 * time.Millisecond)
	}

	result := svc.Wait(context.Background(), id)
	assert.Equal(t, GpsJobStatusCancelled, result.Status)

	status, ok := svc.GetStatus(id)
	require.True(t, ok)
	assert.Equal(t, GpsJobStatusCancelled, status.Status)
	assert.Less(t, status.Processed, 50, "cancelled job must not process all paths")

	// Processed count must not grow after cancellation.
	after := status.Processed
	time.Sleep(100 * time.Millisecond)
	status2, ok := svc.GetStatus(id)
	require.True(t, ok)
	assert.Equal(t, after, status2.Processed)
}

func TestGPSJobService_ConcurrentIndependentJobs(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)
	mockExif := mocks.NewMockExifClient()
	resolver := &countingResolver{entry: newTestGeoEntry()}
	svc := NewGpsBatchJobService(imageFileRepo, metadataRepo, mockExif, settingsLoader, resolver)

	// Two independent image sets (five paths each), no GPS yet.
	var paths1, paths2 []string
	for i := 0; i < 5; i++ {
		img := &domain.ImageFile{Path: "/test/concA" + string(rune('0'+i)) + ".jpg"}
		require.NoError(t, db.Create(img).Error)
		paths1 = append(paths1, img.Path)
	}
	for i := 0; i < 5; i++ {
		img := &domain.ImageFile{Path: "/test/concB" + string(rune('0'+i)) + ".jpg"}
		require.NoError(t, db.Create(img).Error)
		paths2 = append(paths2, img.Path)
	}

	// Submit both jobs before either finishes: they run concurrently and each
	// reports its own independent counters.
	id1, _, err := svc.StartJob(paths1, 55.7558, 37.6173)
	require.NoError(t, err)
	id2, _, err := svc.StartJob(paths2, 55.7558, 37.6173)
	require.NoError(t, err)
	assert.NotEqual(t, id1, id2, "each submission is a new independent job")

	r1 := svc.Wait(context.Background(), id1)
	r2 := svc.Wait(context.Background(), id2)
	assert.Equal(t, GpsJobStatusCompleted, r1.Status)
	assert.Equal(t, GpsJobStatusCompleted, r2.Status)
	assert.Equal(t, 5, r1.Total)
	assert.Equal(t, 5, r2.Total)
	assert.Equal(t, 5, r1.Success)
	assert.Equal(t, 5, r2.Success)
	assert.Equal(t, 0, r1.Failed)
	assert.Equal(t, 0, r2.Failed)

	s1, ok1 := svc.GetStatus(id1)
	s2, ok2 := svc.GetStatus(id2)
	require.True(t, ok1)
	require.True(t, ok2)
	assert.Equal(t, 5, s1.Success)
	assert.Equal(t, 5, s2.Success)
	assert.Equal(t, s1.NameLocal, s2.NameLocal)
	assert.Equal(t, s1.NameEng, s2.NameEng)
}

func TestGPSJobService_UnknownJobNotFound(t *testing.T) {
	svc, _, _, cleanup := setupGPSJobService(t)
	defer cleanup()

	_, ok := svc.GetStatus("does-not-exist")
	assert.False(t, ok)

	// Cancelling an unknown job is a no-op.
	svc.Cancel("does-not-exist")
}
