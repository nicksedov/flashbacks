package handler

import (
	"testing"
	"time"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/testutil"
)

// TestCalendarActiveMonthsYears_GapMonthsAndFilter guards the active
// months/years aggregates: gap months are excluded, the date filter narrows
// the aggregates, and NULL date_taken rows are ignored.
func TestCalendarActiveMonthsYears_GapMonthsAndFilter(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	svc := &Server{db: db}

	seed := func(path string, dateTaken *time.Time) {
		img := testutil.SeedImageFile(t, db, path, "h-"+path, 10)
		meta := domain.ImageMetadata{ImageFileID: img.ID, DateTaken: dateTaken}
		if err := db.Create(&meta).Error; err != nil {
			t.Fatalf("create metadata for %s: %v", path, err)
		}
	}

	jan := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	mar := time.Date(2024, 3, 10, 10, 0, 0, 0, time.UTC)
	seed("/gallery/jan.jpg", &jan)
	seed("/gallery/mar.jpg", &mar)
	seed("/gallery/null.jpg", nil) // NULL date must be excluded

	// Unfiltered: months {1, 3}, years {2024}.
	months, years := svc.calendarActiveMonthsYears("", "")
	if len(months) != 2 || months[0] != 1 || months[1] != 3 {
		t.Errorf("expected months [1 3], got %v", months)
	}
	if len(years) != 1 || years[0] != 2024 {
		t.Errorf("expected years [2024], got %v", years)
	}

	// Filtered to March onward: only month {3} remains.
	months, years = svc.calendarActiveMonthsYears("2024-03-01", "")
	if len(months) != 1 || months[0] != 3 {
		t.Errorf("expected months [3] with filter, got %v", months)
	}
	if len(years) != 1 || years[0] != 2024 {
		t.Errorf("expected years [2024] with filter, got %v", years)
	}

	// Filtered to a range with no images: empty aggregates.
	months, years = svc.calendarActiveMonthsYears("2025-01-01", "2025-12-31")
	if len(months) != 0 {
		t.Errorf("expected empty months for empty range, got %v", months)
	}
	if len(years) != 0 {
		t.Errorf("expected empty years for empty range, got %v", years)
	}
}