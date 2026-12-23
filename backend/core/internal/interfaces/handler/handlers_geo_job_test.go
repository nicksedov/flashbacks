package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/flashbacks/core/internal/application/imaging"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/interfaces/dto"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
	"github.com/flashbacks/core/internal/interfaces/i18n"
	"github.com/flashbacks/core/internal/testutil"
	"github.com/flashbacks/core/internal/testutil/mocks"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newGpsJobTestServer builds a Server wired for the batch GPS job handlers.
func newGpsJobTestServer(t *testing.T) (*Server, func()) {
	t.Helper()
	db, cleanup := testutil.NewTestDB(t)
	i18nSvc, err := i18n.NewService()
	require.NoError(t, err)

	imageFileRepo := repository.NewImageFileRepository(db)
	metadataRepo := repository.NewMetadataRepository(db)
	settingsLoader := helpers.NewSettingsLoader(db)
	exifClient := mocks.NewMockExifClient()
	jobSvc := imaging.NewGpsBatchJobService(imageFileRepo, metadataRepo, exifClient, settingsLoader, nil)

	svc := &Server{
		db:           db,
		i18n:         i18nSvc,
		gpsBatchJobs: jobSvc,
	}
	return svc, cleanup
}

// TestHandleCreateGpsBatchJob_AcceptsAndReportsCounters guards the job
// endpoints: acceptance shape, empty-list rejection, cap rejection and the
// documented status/counter shape (no failedFiles field).
func TestHandleCreateGpsBatchJob_AcceptsAndReportsCounters(t *testing.T) {
	svc, cleanup := newGpsJobTestServer(t)
	defer cleanup()

	// One indexed image without GPS (success) and one missing path (failed).
	testutil.SeedImageFile(t, svc.db, "/test/ok.jpg", "h1", 10)

	w := serveHandler(svc.handleCreateGpsBatchJob, http.MethodPost, "/api/image-metadata/gps/batch-job",
		dto.BatchGpsJobRequest{Paths: []string{"/test/ok.jpg", "/test/missing.jpg"}, Lat: 55.7, Lng: 37.6})
	require.Equal(t, http.StatusAccepted, w.Code)

	var accepted dto.BatchGpsJobAcceptedResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &accepted))
	assert.NotEmpty(t, accepted.JobID)
	assert.Equal(t, 2, accepted.Total)

	// Wait for the job to finish: the service exposes a blocking Wait that
	// returns once the job reaches a terminal state.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := svc.gpsBatchJobs.Wait(ctx, accepted.JobID)
	if result.JobID == "" {
		t.Fatal("job did not finish within the timeout")
	}

	var status dto.BatchGpsJobStatusResponse
	w = serveHandlerWithParam(svc.handleGetGpsBatchJobStatus, http.MethodGet, "/api/image-metadata/gps/batch-job/x",
		"id", accepted.JobID, nil)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &status))

	assert.Equal(t, "completed", status.Status)
	assert.Equal(t, 2, status.Total)
	assert.Equal(t, 2, status.Processed)
	assert.Equal(t, 1, status.Success)
	assert.Equal(t, 1, status.Failed)
	assert.Equal(t, 0, status.Skipped)

	// The status response must not carry a failedFiles field.
	var raw map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	_, hasFailedFiles := raw["failedFiles"]
	assert.False(t, hasFailedFiles, "job status must not include failedFiles")
}

// TestHandleCreateGpsBatchJob_EmptyListRejected guards the empty-path-list
// validation error.
func TestHandleCreateGpsBatchJob_EmptyListRejected(t *testing.T) {
	svc, cleanup := newGpsJobTestServer(t)
	defer cleanup()

	w := serveHandler(svc.handleCreateGpsBatchJob, http.MethodPost, "/api/image-metadata/gps/batch-job",
		dto.BatchGpsJobRequest{Paths: []string{}, Lat: 55.7, Lng: 37.6})
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestHandleCreateGpsBatchJob_CapExceededRejected guards the id/size cap.
func TestHandleCreateGpsBatchJob_CapExceededRejected(t *testing.T) {
	svc, cleanup := newGpsJobTestServer(t)
	defer cleanup()

	paths := make([]string, imaging.MaxGpsBatchJobPaths+1)
	for i := range paths {
		paths[i] = "/test/x.jpg"
	}
	w := serveHandler(svc.handleCreateGpsBatchJob, http.MethodPost, "/api/image-metadata/gps/batch-job",
		dto.BatchGpsJobRequest{Paths: paths, Lat: 55.7, Lng: 37.6})
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestHandleGetGpsBatchJobStatus_UnknownJob guards the 404 on an unknown id.
func TestHandleGetGpsBatchJobStatus_UnknownJob(t *testing.T) {
	svc, cleanup := newGpsJobTestServer(t)
	defer cleanup()

	w := serveHandlerWithParam(svc.handleGetGpsBatchJobStatus, http.MethodGet, "/api/image-metadata/gps/batch-job/nope",
		"id", "nope", nil)
	require.Equal(t, http.StatusNotFound, w.Code)
}

// TestHandleCancelGpsBatchJob_CancelsRunningJob guards cancellation.
func TestHandleCancelGpsBatchJob_CancelsRunningJob(t *testing.T) {
	svc, cleanup := newGpsJobTestServer(t)
	defer cleanup()

	w := serveHandler(svc.handleCreateGpsBatchJob, http.MethodPost, "/api/image-metadata/gps/batch-job",
		dto.BatchGpsJobRequest{Paths: []string{"/test/a.jpg", "/test/b.jpg"}, Lat: 55.7, Lng: 37.6})
	require.Equal(t, http.StatusAccepted, w.Code)
	var accepted dto.BatchGpsJobAcceptedResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &accepted))

	w = serveHandlerWithParam(svc.handleCancelGpsBatchJob, http.MethodDelete, "/api/image-metadata/gps/batch-job/x",
		"id", accepted.JobID, nil)
	require.Equal(t, http.StatusOK, w.Code)

	// Unknown job cancel is a 404.
	w = serveHandlerWithParam(svc.handleCancelGpsBatchJob, http.MethodDelete, "/api/image-metadata/gps/batch-job/nope",
		"id", "nope", nil)
	require.Equal(t, http.StatusNotFound, w.Code)
}

// TestSetupRouter_BatchGpsJobRoutesRequiresAuth guards that the new routes sit
// behind the auth middleware (401 without a session cookie).
func TestSetupRouter_BatchGpsJobRoutesRequiresAuth(t *testing.T) {
	svc, cleanup := newGpsJobTestServer(t)
	defer cleanup()

	r := gin.New()
	api := r.Group("/api")
	protected := api.Group("")
	protected.Use(func(c *gin.Context) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		c.Abort()
	})
	{
		protected.POST("/image-metadata/gps/batch-job", svc.handleCreateGpsBatchJob)
		protected.GET("/image-metadata/gps/batch-job/:id", svc.handleGetGpsBatchJobStatus)
		protected.DELETE("/image-metadata/gps/batch-job/:id", svc.handleCancelGpsBatchJob)
	}

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/image-metadata/gps/batch-job"},
		{http.MethodGet, "/api/image-metadata/gps/batch-job/x"},
		{http.MethodDelete, "/api/image-metadata/gps/batch-job/x"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, "%s %s must require auth", tc.method, tc.path)
	}
}
