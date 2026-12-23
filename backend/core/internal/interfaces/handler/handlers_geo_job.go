package handler

import (
	"net/http"

	"github.com/flashbacks/core/internal/application/imaging"
	"github.com/flashbacks/core/internal/interfaces/dto"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
	"github.com/flashbacks/core/internal/interfaces/i18n"

	"github.com/gin-gonic/gin"
)

// handleCreateGpsBatchJob submits a server-side batch GPS update job.
// POST /api/image-metadata/gps/batch-job
func (s *Server) handleCreateGpsBatchJob(c *gin.Context) {
	if s.gpsBatchJobs == nil {
		s.respondError(c, http.StatusServiceUnavailable, i18n.MsgBatchGpsJobNotFound)
		return
	}

	var req dto.BatchGpsJobRequest
	if !helpers.BindJSON(c, &req) {
		return
	}

	if req.Lat < -90 || req.Lat > 90 || req.Lng < -180 || req.Lng > 180 {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgGpsInvalidCoordinates)
		return
	}

	if len(req.Paths) == 0 {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgBatchGpsNoPaths)
		return
	}

	if len(req.Paths) > imaging.MaxGpsBatchJobPaths {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgBatchGpsJobTooMany)
		return
	}

	jobID, total, err := s.gpsBatchJobs.StartJob(req.Paths, req.Lat, req.Lng)
	if err != nil {
		// Validation errors from the service (empty list / cap exceeded).
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgBatchGpsNoPaths)
		return
	}

	s.respondJSON(c, http.StatusAccepted, dto.BatchGpsJobAcceptedResponse{
		JobID: jobID,
		Total: total,
	})
}

// handleGetGpsBatchJobStatus returns the progress and counters of a batch GPS job.
// GET /api/image-metadata/gps/batch-job/:id
func (s *Server) handleGetGpsBatchJobStatus(c *gin.Context) {
	if s.gpsBatchJobs == nil {
		s.respondError(c, http.StatusNotFound, i18n.MsgBatchGpsJobNotFound)
		return
	}

	id := c.Param("id")
	status, ok := s.gpsBatchJobs.GetStatus(id)
	if !ok {
		s.respondError(c, http.StatusNotFound, i18n.MsgBatchGpsJobNotFound)
		return
	}

	s.respondJSON(c, http.StatusOK, dto.BatchGpsJobStatusResponse{
		Status:    status.Status,
		Total:     status.Total,
		Processed: status.Processed,
		Success:   status.Success,
		Failed:    status.Failed,
		Skipped:   status.Skipped,
		NameLocal: status.NameLocal,
		NameEng:   status.NameEng,
		Error:     status.Error,
	})
}

// handleCancelGpsBatchJob cancels a running batch GPS job.
// DELETE /api/image-metadata/gps/batch-job/:id
func (s *Server) handleCancelGpsBatchJob(c *gin.Context) {
	if s.gpsBatchJobs == nil {
		s.respondError(c, http.StatusNotFound, i18n.MsgBatchGpsJobNotFound)
		return
	}

	id := c.Param("id")
	if _, ok := s.gpsBatchJobs.GetStatus(id); !ok {
		s.respondError(c, http.StatusNotFound, i18n.MsgBatchGpsJobNotFound)
		return
	}

	s.gpsBatchJobs.Cancel(id)
	s.respondSuccess(c, http.StatusOK, i18n.MsgBatchGpsJobCancelled)
}
