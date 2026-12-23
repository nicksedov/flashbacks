package imaging

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
)

// MaxGpsBatchJobPaths is the maximum number of image paths accepted by a single
// batch GPS job (design D1 size cap).
const MaxGpsBatchJobPaths = 5000

// gpsJobTTL bounds how long a finished (or cancelled) GPS batch job stays
// queryable. Running jobs are never evicted. In-memory state is intentionally
// lost on process restart (design D1).
const gpsJobTTL = 30 * time.Minute

// GPS job status values.
const (
	GpsJobStatusRunning   = "running"
	GpsJobStatusCompleted = "completed"
	GpsJobStatusCancelled = "cancelled"
)

// GPSJobStatusSnapshot is a point-in-time view of a batch GPS job. It reports
// aggregated counters only — deliberately no list of failed files, to keep
// responses bounded for large path lists.
type GPSJobStatusSnapshot struct {
	Status    string `json:"status"`
	Total     int    `json:"total"`
	Processed int    `json:"processed"`
	Success   int    `json:"success"`
	Failed    int    `json:"failed"`
	Skipped   int    `json:"skipped"`
	NameLocal string `json:"nameLocal"`
	NameEng   string `json:"nameEng"`
	Error     string `json:"error,omitempty"`
}

// GPSJobResult is the outcome of a started job, returned once the job reaches
// a terminal state (completed or cancelled).
type GPSJobResult struct {
	JobID   string
	Status  string
	Total   int
	Success int
	Failed  int
	Skipped int
}

// gpsJob is the in-memory state of one batch GPS job.
type gpsJob struct {
	id        string
	total     int
	processed atomic.Int64
	success   atomic.Int64
	failed    atomic.Int64
	skipped   atomic.Int64
	nameLocal string
	nameEng   string
	errMsg    string
	status    atomic.Value // string: running -> completed | cancelled
	done      chan struct{}
	// finishOnce guards the running -> terminal transition (complete vs cancel).
	finishOnce sync.Once

	cancelMu   sync.Mutex
	cancelled  bool
	touchMu    sync.Mutex
	finishedAt time.Time
}

func (j *gpsJob) markRunning(nameLocal, nameEng string) {
	j.nameLocal = nameLocal
	j.nameEng = nameEng
	j.status.Store(GpsJobStatusRunning)
}

// isCancelled reports whether cancellation was requested.
func (j *gpsJob) isCancelled() bool {
	j.cancelMu.Lock()
	defer j.cancelMu.Unlock()
	return j.cancelled
}

// snapshot returns a consistent point-in-time view of the job.
func (j *gpsJob) snapshot() GPSJobStatusSnapshot {
	return GPSJobStatusSnapshot{
		Status:    j.status.Load().(string),
		Total:     j.total,
		Processed: int(j.processed.Load()),
		Success:   int(j.success.Load()),
		Failed:    int(j.failed.Load()),
		Skipped:   int(j.skipped.Load()),
		NameLocal: j.nameLocal,
		NameEng:   j.nameEng,
		Error:     j.errMsg,
	}
}

// GPSJobResolver resolves coordinates to location names for a batch GPS job.
// The job resolves the names exactly once at start; a nil resolver leaves the
// job names empty.
type GPSJobResolver interface {
	ResolveGeolocation(lat, lng float64) (*domain.GeolocationCache, error)
}

// GpsBatchJobService runs batch GPS update jobs in the background, tracking
// per-job progress and counters. Jobs are stored in memory with a TTL and are
// lost on process restart; each submission is an independent job with a unique
// id (no deduplication).
type GpsBatchJobService struct {
	imageFileRepo  repository.ImageFileRepository
	metadataRepo   repository.MetadataRepository
	exifClient     ExifClient
	settingsLoader *helpers.SettingsLoader
	geoResolver    GPSJobResolver

	mu    sync.RWMutex
	jobs  map[string]*gpsJob
	seq   uint64
	ttl   time.Duration
	stops []context.CancelFunc // cancel funcs of running jobs, for graceful shutdown
}

// NewGpsBatchJobService creates the batch GPS job service. geoResolver may be
// nil, in which case jobs run without resolving location names.
func NewGpsBatchJobService(
	imageFileRepo repository.ImageFileRepository,
	metadataRepo repository.MetadataRepository,
	exifClient ExifClient,
	settingsLoader *helpers.SettingsLoader,
	geoResolver GPSJobResolver,
) *GpsBatchJobService {
	return &GpsBatchJobService{
		imageFileRepo:  imageFileRepo,
		metadataRepo:   metadataRepo,
		exifClient:     exifClient,
		settingsLoader: settingsLoader,
		geoResolver:    geoResolver,
		jobs:           make(map[string]*gpsJob),
		ttl:            gpsJobTTL,
	}
}

// StartJob validates the input, registers a new job and runs it in the
// background. The job id and the total path count are returned immediately.
// Each call creates a new independent job.
func (s *GpsBatchJobService) StartJob(paths []string, lat, lng float64) (string, int, error) {
	if len(paths) == 0 {
		return "", 0, errors.New("empty path list")
	}
	if len(paths) > MaxGpsBatchJobPaths {
		return "", 0, fmt.Errorf("path list exceeds %d entries", MaxGpsBatchJobPaths)
	}

	s.evictExpired()

	s.mu.Lock()
	s.seq++
	id := fmt.Sprintf("gps-job-%d", s.seq)
	job := &gpsJob{
		id:     id,
		total:  len(paths),
		status: newStatusValue(GpsJobStatusRunning),
		done:   make(chan struct{}),
	}
	s.jobs[id] = job
	s.mu.Unlock()

	job.markRunning("", "")

	ctx, cancel := context.WithCancel(context.Background())
	jobCancel := cancel
	s.mu.Lock()
	s.stops = append(s.stops, jobCancel)
	s.mu.Unlock()

	// Resolve location names once for the whole job (single resolution).
	var geoRef *uint
	if s.geoResolver != nil {
		if entry, err := s.geoResolver.ResolveGeolocation(lat, lng); err == nil {
			job.markRunning(entry.NameLocal, entry.NameEng)
			geoRef = &entry.ID
		}
	}

	go s.run(ctx, job, jobCancel, paths, lat, lng, geoRef)
	return id, len(paths), nil
}

// GetStatus returns a snapshot of the job, or false when the job id is unknown
// (never submitted, evicted after TTL, or lost on restart).
func (s *GpsBatchJobService) GetStatus(id string) (GPSJobStatusSnapshot, bool) {
	s.mu.RLock()
	job, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return GPSJobStatusSnapshot{}, false
	}
	return job.snapshot(), true
}

// Cancel requests cancellation of a running job. The job stops processing
// further paths and reports the cancelled status with the counters reached so
// far. Cancelling a finished or unknown job is a no-op.
func (s *GpsBatchJobService) Cancel(id string) {
	s.mu.RLock()
	job, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return
	}
	job.cancelMu.Lock()
	job.cancelled = true
	job.cancelMu.Unlock()
}

// Wait blocks until the given job reaches a terminal state or ctx is done.
// Intended for tests and graceful shutdown.
func (s *GpsBatchJobService) Wait(ctx context.Context, id string) GPSJobResult {
	s.mu.RLock()
	job, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return GPSJobResult{JobID: id, Status: GpsJobStatusCompleted}
	}
	select {
	case <-job.done:
	case <-ctx.Done():
		return GPSJobResult{JobID: id, Status: job.snapshot().Status}
	}
	snap := job.snapshot()
	return GPSJobResult{
		JobID:   id,
		Status:  snap.Status,
		Total:   snap.Total,
		Success: snap.Success,
		Failed:  snap.Failed,
		Skipped: snap.Skipped,
	}
}

// StopAll cancels every running job; used for graceful shutdown.
func (s *GpsBatchJobService) StopAll() {
	s.mu.Lock()
	stops := s.stops
	s.stops = nil
	s.mu.Unlock()
	for _, cancel := range stops {
		cancel()
	}
}

// run processes the path list, updating counters and stopping on cancellation.
// geoRef was resolved once at job start (single name resolution).
func (s *GpsBatchJobService) run(ctx context.Context, job *gpsJob, jobCancel context.CancelFunc, paths []string, lat, lng float64, geoRef *uint) {
	defer jobCancel()
	defer close(job.done)

	for _, p := range paths {
		if job.isCancelled() || ctx.Err() != nil {
			s.finish(job, GpsJobStatusCancelled, "")
			return
		}
		result := ProcessGPSForPath(ctx, p, lat, lng, geoRef, s.imageFileRepo, s.metadataRepo, s.exifClient, s.settingsLoader)
		switch {
		case result.Success:
			job.success.Add(1)
		case result.Skipped:
			job.skipped.Add(1)
		default:
			job.failed.Add(1)
		}
		job.processed.Add(1)
	}

	s.finish(job, GpsJobStatusCompleted, "")
}

// finish marks the job terminal exactly once and records the finish time.
func (s *GpsBatchJobService) finish(job *gpsJob, status, errMsg string) {
	job.finishOnce.Do(func() {
		job.errMsg = errMsg
		job.status.Store(status)
		job.touchMu.Lock()
		job.finishedAt = time.Now()
		job.touchMu.Unlock()
	})
}

// evictExpired removes finished jobs older than the TTL.
func (s *GpsBatchJobService) evictExpired() {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, job := range s.jobs {
		job.touchMu.Lock()
		finished := !job.finishedAt.IsZero() && now.Sub(job.finishedAt) > s.ttl
		job.touchMu.Unlock()
		if finished {
			delete(s.jobs, id)
		}
	}
}

// newStatusValue returns an atomic.Value pre-seeded with a string (atomic.Value
// rejects type changes, so it must always hold the same type).
func newStatusValue(s string) atomic.Value {
	var v atomic.Value
	v.Store(s)
	return v
}
