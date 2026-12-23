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
	feb2025 := time.Date(2025, 2, 20, 10, 0, 0, 0, time.UTC)
	seed("/gallery/jan.jpg", &jan)
	seed("/gallery/mar.jpg", &mar)
	seed("/gallery/feb2025.jpg", &feb2025)
	seed("/gallery/null.jpg", nil) // NULL date must be excluded

	// Unfiltered: months {1, 2, 3}, years {2024, 2025}.
	months, years := svc.calendarActiveMonthsYears("", "")
	if len(months) != 3 || months[0] != 1 || months[1] != 2 || months[2] != 3 {
		t.Errorf("expected months [1 2 3], got %v", months)
	}
	if len(years) != 2 || years[0] != 2024 || years[1] != 2025 {
		t.Errorf("expected years [2024 2025], got %v", years)
	}

	// Filtered to March 2024 onward: months {2, 3}, years {2024, 2025}.
	months, years = svc.calendarActiveMonthsYears("2024-03-01", "")
	if len(months) != 2 || months[0] != 2 || months[1] != 3 {
		t.Errorf("expected months [2 3] with filter, got %v", months)
	}
	if len(years) != 2 || years[0] != 2024 || years[1] != 2025 {
		t.Errorf("expected years [2024 2025] with filter, got %v", years)
	}

	// Filtered to March 2025 only: only the 2025-02 photo falls out; the
	// aggregate must not lose any year present in the filtered set.
	months, years = svc.calendarActiveMonthsYears("2025-03-01", "2025-03-31")
	if len(months) != 0 {
		t.Errorf("expected empty months for empty range, got %v", months)
	}
	if len(years) != 0 {
		t.Errorf("expected empty years for empty range, got %v", years)
	}
}
