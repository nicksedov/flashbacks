package imaging

import (
	"fmt"
	"testing"
	"time"

	"github.com/flashbacks/core/internal/domain"
	imgutil "github.com/flashbacks/core/internal/infrastructure/imaging"
	"github.com/flashbacks/core/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// --- IsPermanentError tests ---

func TestIsPermanentError_DetectsDecodeErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "DecodeError sentinel with JPEG SOS marker",
			err:      &imgutil.DecodeError{Path: "/photo.jpg", Err: fmt.Errorf("image: invalid JPEG format: missing SOS marker")},
			expected: true,
		},
		{
			name:     "DecodeError sentinel wrapped in fmt.Errorf",
			err:      fmt.Errorf("failed to prepare image: %w", &imgutil.DecodeError{Path: "/photo.jpg", Err: fmt.Errorf("image: invalid JPEG format: missing SOS marker")}),
			expected: true,
		},
		{
			name:     "invalid JPEG format fallback (non-sentinel path)",
			err:      fmt.Errorf("image: invalid JPEG format: unexpected marker"),
			expected: true,
		},
		{
			name:     "unknown image format fallback",
			err:      fmt.Errorf("image: unknown format"),
			expected: true,
		},
		{
			name:     "transient error should not be permanent",
			err:      fmt.Errorf("failed to execute AI action: LLM provider timeout"),
			expected: false,
		},
		{
			name:     "API error should not be permanent",
			err:      fmt.Errorf("Ollama recognize: 500 Internal Server Error"),
			expected: false,
		},
		{
			name:     "tag count error should not be permanent",
			err:      fmt.Errorf("tag count out of range: got 5, expected 20-120"),
			expected: false,
		},
		{
			name:     "wrap non-permanent in permanent-looking message",
			err:      fmt.Errorf("failed to execute AI action: API rate limited"),
			expected: false,
		},
		{
			name:     "PNG format error fallback",
			err:      fmt.Errorf("invalid PNG format: bad CRC"),
			expected: true,
		},
		{
			name:     "file not found is not permanent (file may reappear)",
			err:      fmt.Errorf("failed to open image: open /path/photo.jpg: no such file or directory"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := imgutil.IsPermanentError(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// --- ImageProcessingError DB tests ---

func TestImageProcessingError_SavesAndExcludesFromTagScan(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	// Seed an image file
	img := testutil.SeedImageFile(t, db, "/test/corrupt.jpg", "abc123", 1000)

	// Initially no processing error should exist
	var count int64
	db.Model(&domain.ImageProcessingError{}).Where("image_file_id = ?", img.ID).Count(&count)
	assert.Equal(t, int64(0), count)

	// Save a processing error
	err := db.Create(&domain.ImageProcessingError{
		ImageFileID: img.ID,
		Action:      "tags",
		Error:       "failed to decode image: invalid JPEG format: missing SOS marker",
	}).Error
	require.NoError(t, err)

	// Verify it was saved
	var rec domain.ImageProcessingError
	err = db.Where("image_file_id = ?", img.ID).First(&rec).Error
	require.NoError(t, err)
	assert.Equal(t, "tags", rec.Action)
	assert.Contains(t, rec.Error, "invalid JPEG format")
	assert.False(t, rec.CreatedAt.IsZero())

	// Verify the tag scan query excludes this file (LEFT JOIN WHERE NULL should return no rows)
	var imageFile domain.ImageFile
	err = db.Table("image_files").
		Select("image_files.*").
		Joins("LEFT JOIN image_tags ON image_files.id = image_tags.image_file_id").
		Joins("LEFT JOIN image_processing_errors ON image_processing_errors.image_file_id = image_files.id").
		Where("image_tags.id IS NULL AND image_processing_errors.id IS NULL AND image_files.id > ?", uint(0)).
		Order("image_files.id ASC").
		First(&imageFile).Error
	assert.Error(t, err, "should not find any untagged files since corrupt file has a processing error")

	// Verify the total count query also excludes it
	var total int64
	db.Table("image_files").
		Joins("LEFT JOIN image_tags ON image_files.id = image_tags.image_file_id").
		Joins("LEFT JOIN image_processing_errors ON image_processing_errors.image_file_id = image_files.id").
		Where("image_tags.id IS NULL AND image_processing_errors.id IS NULL").
		Count(&total)
	assert.Equal(t, int64(0), total, "corrupt file should not be counted as untagged")
}

func TestImageProcessingError_UniquePerImage(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	img := testutil.SeedImageFile(t, db, "/test/corrupt.jpg", "abc123", 1000)

	// Create first error
	err := db.Create(&domain.ImageProcessingError{
		ImageFileID: img.ID,
		Action:      "tags",
		Error:       "first error",
	}).Error
	require.NoError(t, err)

	// UPSERT: update the existing record
	rec := domain.ImageProcessingError{
		ImageFileID: img.ID,
		Action:      "tags",
		Error:       "updated error",
	}
	err = db.Where("image_file_id = ?", img.ID).
		Assign(rec).
		FirstOrCreate(&rec).Error
	require.NoError(t, err)

	// Should have only one record with updated error
	var count int64
	db.Model(&domain.ImageProcessingError{}).Where("image_file_id = ?", img.ID).Count(&count)
	assert.Equal(t, int64(1), count)

	var saved domain.ImageProcessingError
	db.Where("image_file_id = ?", img.ID).First(&saved)
	assert.Equal(t, "updated error", saved.Error)
}

func TestImageProcessingError_DeletedOnCascade(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	img := testutil.SeedImageFile(t, db, "/test/corrupt.jpg", "abc123", 1000)

	// Save processing error
	db.Create(&domain.ImageProcessingError{
		ImageFileID: img.ID,
		Action:      "tags",
		Error:       "corrupt file",
	})

	// Cascade delete the image file
	deleteImageFileCascade(db, img.ID)

	// Verify processing error was also deleted
	var count int64
	db.Model(&domain.ImageProcessingError{}).Where("image_file_id = ?", img.ID).Count(&count)
	assert.Equal(t, int64(0), count, "processing error should be cascade-deleted with image file")
}

// --- Weekday schedule tests (tag-scan-schedule capability) ---

// testWednesday is the local instant used by the weekday window tests:
// 2026-10-21 23:30, a Wednesday.
var testWednesday = time.Date(2026, time.October, 21, 23, 30, 0, 0, time.UTC)

// tagSchedule builds the tagging schedule under test.
func tagSchedule(days string, startH, startM, endH, endM int) domain.Schedule {
	return domain.Schedule{
		Kind:        string(domain.ScheduleTagScan),
		Enabled:     true,
		Days:        days,
		StartHour:   startH,
		StartMinute: startM,
		EndHour:     endH,
		EndMinute:   endM,
	}
}

// tag-scan-schedule.selected-day-opens-window
func TestTagScanWindowOpensOnSelectedWeekday(t *testing.T) {
	// Overnight window covering the late evening of the selected Wednesday.
	schedule := tagSchedule("3,5", 22, 0, 7, 0)

	assert.True(t, schedule.IsWindowOpenAt(testWednesday),
		"window should be open on a selected weekday")
	require.Equal(t, time.Wednesday, testWednesday.Weekday(), "fixture must be a Wednesday")
}

// tag-scan-schedule.unselected-day-closed
func TestTagScanWindowClosedOnUnselectedWeekday(t *testing.T) {
	// Thursday is not selected although the clock time is inside the window.
	schedule := tagSchedule("4", 22, 0, 7, 0)

	assert.False(t, schedule.IsWindowOpenAt(testWednesday),
		"window must stay closed on a weekday that is not selected")
}

// tag-scan-schedule.no-days-selected-disables
func TestTagScanWindowClosedWithoutSelectedDays(t *testing.T) {
	midday := time.Date(2026, time.October, 21, 12, 0, 0, 0, time.UTC)

	assert.False(t, tagSchedule("", 0, 0, 0, 0).IsWindowOpenAt(midday),
		"an empty weekday set must keep the window closed even for a 24-hour window")
	assert.False(t, tagSchedule("", 22, 0, 7, 0).IsWindowOpenAt(midday),
		"an empty weekday set must keep the overnight window closed")
}

// tag-scan-schedule.next-opening-skips-unselected-days
func TestTagScanNextOpenSkipsUnselectedWeekday(t *testing.T) {
	schedule := tagSchedule("5", 22, 0, 0, 0)

	next := schedule.NextWindowOpenAt(testWednesday)

	require.True(t, next.After(testWednesday), "next opening must be in the future")
	assert.Equal(t, time.Friday, next.Weekday(), "next opening must land on the selected weekday")
	assert.Equal(t, 23, next.Day(), "next opening must skip Thursday and land on Friday 2026-10-23")
	assert.Equal(t, 22, next.Hour())
	assert.Equal(t, 0, next.Minute())
}

// --- Status next-run tests (tag-scan-schedule capability) ---

// newStatusTestManager builds a tag scan manager pinned to schedule. When
// running is true the manager is only marked started — its scan loop goroutine
// never runs — so status tests control the running flag deterministically.
func newStatusTestManager(t *testing.T, db *gorm.DB, schedule domain.Schedule, running bool) *TagScanManager {
	t.Helper()
	tsm := NewTagScanManager(db, nil, 0)
	tsm.mu.Lock()
	tsm.schedule = schedule
	tsm.mu.Unlock()
	if running {
		require.True(t, tsm.TryStart())
		t.Cleanup(tsm.Stop)
	}
	return tsm
}

// tag-scan-schedule.status-next-run
func TestTagScanStatusNextRun(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	// Wednesday 2026-10-21 10:00 UTC — outside the 22:00-07:00 window.
	outsideWindow := time.Date(2026, time.October, 21, 10, 0, 0, 0, time.UTC)
	schedule := tagSchedule("1,2,3,4,5", 22, 0, 7, 0)
	tsm := newStatusTestManager(t, db, schedule, true)

	status := tsm.getStatusAt(outsideWindow)

	assert.False(t, status.WindowOpen, "fixture instant must be outside the window")
	require.NotNil(t, status.NextRunAt, "a running armed schedule must report the next opening")
	assert.Equal(t, schedule.NextWindowOpenAt(outsideWindow), *status.NextRunAt)
	assert.True(t, status.NextRunAt.After(outsideWindow), "next run must be in the future")
}

// tag-scan-schedule.status-next-run-omitted
func TestTagScanStatusNextRunOmitted(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	outsideWindow := time.Date(2026, time.October, 21, 10, 0, 0, 0, time.UTC)

	t.Run("disabled schedule", func(t *testing.T) {
		schedule := tagSchedule("1,2,3,4,5", 22, 0, 7, 0)
		schedule.Enabled = false
		tsm := newStatusTestManager(t, db, schedule, true)

		assert.Nil(t, tsm.getStatusAt(outsideWindow).NextRunAt,
			"a disabled schedule must not report a next run")
	})

	t.Run("no weekday selected", func(t *testing.T) {
		tsm := newStatusTestManager(t, db, tagSchedule("", 22, 0, 7, 0), true)

		assert.Nil(t, tsm.getStatusAt(outsideWindow).NextRunAt,
			"a schedule without weekdays must not report a next run")
	})

	t.Run("stopped loop", func(t *testing.T) {
		tsm := newStatusTestManager(t, db, tagSchedule("1,2,3,4,5", 22, 0, 7, 0), false)

		assert.Nil(t, tsm.getStatusAt(outsideWindow).NextRunAt,
			"a stopped loop must not report a next run")
	})
}
