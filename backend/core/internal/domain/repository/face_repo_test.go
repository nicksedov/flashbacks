package repository

import (
	"testing"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/testutil"
)

// TestFaceRepositoryListUnassigned guards the unassigned-faces listing: only
// faces with person_id 0 are returned, ordered by ID, and pagination slices that
// order without skipping or repeating a face.
func TestFaceRepositoryListUnassigned(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	image := testutil.SeedImageFile(t, db, "/library/a.jpg", "hash-a", 10)
	person := domain.Person{Name: "Anna"}
	if err := db.Create(&person).Error; err != nil {
		t.Fatalf("create person: %v", err)
	}

	faces := []domain.Face{
		{ImageFileID: image.ID},
		{ImageFileID: image.ID, PersonID: person.ID},
		{ImageFileID: image.ID},
		{ImageFileID: image.ID, PersonID: person.ID},
		{ImageFileID: image.ID},
	}
	for index := range faces {
		if err := db.Create(&faces[index]).Error; err != nil {
			t.Fatalf("create face %d: %v", index, err)
		}
	}

	repo := NewFaceRepository(db)

	count, err := repo.CountUnassigned()
	if err != nil {
		t.Fatalf("count unassigned: %v", err)
	}
	if count != 3 {
		t.Errorf("unassigned count = %d, want 3", count)
	}

	firstPage, err := repo.ListUnassigned(0, 2)
	if err != nil {
		t.Fatalf("list first page: %v", err)
	}
	if len(firstPage) != 2 {
		t.Fatalf("first page length = %d, want 2", len(firstPage))
	}
	if firstPage[0].ID != faces[0].ID || firstPage[1].ID != faces[2].ID {
		t.Errorf("first page ids = %d,%d, want %d,%d",
			firstPage[0].ID, firstPage[1].ID, faces[0].ID, faces[2].ID)
	}
	for _, face := range firstPage {
		if face.PersonID != 0 {
			t.Errorf("face %d personId = %d, want 0", face.ID, face.PersonID)
		}
	}

	secondPage, err := repo.ListUnassigned(2, 2)
	if err != nil {
		t.Fatalf("list second page: %v", err)
	}
	if len(secondPage) != 1 || secondPage[0].ID != faces[4].ID {
		t.Fatalf("second page = %+v, want only face %d", secondPage, faces[4].ID)
	}

	// A person's face is never reported as unassigned.
	for _, face := range append(firstPage, secondPage...) {
		if face.PersonID != 0 {
			t.Errorf("assigned face %d leaked into the unassigned listing", face.ID)
		}
	}
}

// TestFaceRepositoryListUnassignedEmpty guards the empty state: no unassigned
// face yields an empty page rather than an error.
func TestFaceRepositoryListUnassignedEmpty(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	repo := NewFaceRepository(db)
	faces, err := repo.ListUnassigned(0, 10)
	if err != nil {
		t.Fatalf("list unassigned: %v", err)
	}
	if len(faces) != 0 {
		t.Errorf("unassigned faces = %d, want 0", len(faces))
	}
	count, err := repo.CountUnassigned()
	if err != nil {
		t.Fatalf("count unassigned: %v", err)
	}
	if count != 0 {
		t.Errorf("unassigned count = %d, want 0", count)
	}
}

// TestFaceRepositoryCountDistinctImageFilesByPersonIDs guards the distinct
// photo count across a set of people: shared photos count once, a person
// without photos contributes nothing, and empty id lists yield 0.
func TestFaceRepositoryCountDistinctImageFilesByPersonIDs(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	anna := domain.Person{Name: "Anna"}
	boris := domain.Person{Name: "Boris"}
	carla := domain.Person{Name: "Carla"}
	for _, person := range []*domain.Person{&anna, &boris, &carla} {
		if err := db.Create(person).Error; err != nil {
			t.Fatalf("create person: %v", err)
		}
	}

	// shared.jpg has faces of both Anna and Boris; annaOnly.jpg and
	// borisOnly.jpg are single-person; carla has no photos. (Local variable
	// names must not collide with the count variables used below.)
	shared := testutil.SeedImageFile(t, db, "/library/shared.jpg", "hash-shared", 10)
	annaImg := testutil.SeedImageFile(t, db, "/library/anna.jpg", "hash-anna", 20)
	borisImg := testutil.SeedImageFile(t, db, "/library/boris.jpg", "hash-boris", 30)

	faces := []domain.Face{
		{ImageFileID: shared.ID, PersonID: anna.ID},
		{ImageFileID: shared.ID, PersonID: boris.ID},
		{ImageFileID: annaImg.ID, PersonID: anna.ID},
		{ImageFileID: borisImg.ID, PersonID: boris.ID},
	}
	for index := range faces {
		if err := db.Create(&faces[index]).Error; err != nil {
			t.Fatalf("create face %d: %v", index, err)
		}
	}

	repo := NewFaceRepository(db)

	// Overlapping photo sets: 3 distinct images (shared + 2 single).
	count, err := repo.CountDistinctImageFilesByPersonIDs([]uint{anna.ID, boris.ID})
	if err != nil {
		t.Fatalf("count distinct: %v", err)
	}
	if count != 3 {
		t.Errorf("distinct count for anna+boris = %d, want 3", count)
	}

	// A person without photos contributes nothing: count them together with
	// someone who has photos — the union is unchanged.
	withCarla, err := repo.CountDistinctImageFilesByPersonIDs([]uint{carla.ID, anna.ID})
	if err != nil {
		t.Fatalf("count distinct (carla+anna): %v", err)
	}
	annaOnly, annaErr := repo.CountDistinctImageFilesByPersonIDs([]uint{anna.ID})
	if annaErr != nil {
		t.Fatalf("count distinct (anna): %v", annaErr)
	}
	if withCarla != annaOnly {
		t.Errorf("distinct count with photo-less carla = %d, anna alone = %d, want equal", withCarla, annaOnly)
	}

	// Empty id list yields 0 without querying.
	count, err = repo.CountDistinctImageFilesByPersonIDs(nil)
	if err != nil {
		t.Fatalf("count distinct (nil): %v", err)
	}
	if count != 0 {
		t.Errorf("distinct count for nil ids = %d, want 0", count)
	}

	// Single person matches the existing per-person count.
	single, err := repo.CountDistinctImageFilesByPersonIDs([]uint{boris.ID})
	if err != nil {
		t.Fatalf("count distinct (boris): %v", err)
	}
	perPerson, err := repo.CountImageFilesByPersonID(boris.ID)
	if err != nil {
		t.Fatalf("count per person: %v", err)
	}
	if single != perPerson {
		t.Errorf("single-person distinct count %d != per-person count %d", single, perPerson)
	}
}

// TestFaceRepositoryCountDistinctImageFilesByPersonIDs_LargeSet verifies the
// count is exact well beyond the 200-photo client-side cap the old
// per-person fan-out used.
func TestFaceRepositoryCountDistinctImageFilesByPersonIDs_LargeSet(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	people := make([]domain.Person, 3)
	for index := range people {
		people[index] = domain.Person{Name: "Person" + string(rune('A'+index))}
	}
	if err := db.Create(&people).Error; err != nil {
		t.Fatalf("create people: %v", err)
	}

	// 250 distinct images, each with a face assigned to a distinct person
	// (cycling), so the union across the three people is exactly 250.
	for index := 0; index < 250; index++ {
		img := testutil.SeedImageFile(t, db, "/library/large/"+string(rune('a'+index%26))+string(rune('0'+index/26))+".jpg", "hash", 10)
		face := domain.Face{ImageFileID: img.ID, PersonID: people[index%3].ID}
		if err := db.Create(&face).Error; err != nil {
			t.Fatalf("create face %d: %v", index, err)
		}
	}

	repo := NewFaceRepository(db)
	ids := []uint{people[0].ID, people[1].ID, people[2].ID}
	count, err := repo.CountDistinctImageFilesByPersonIDs(ids)
	if err != nil {
		t.Fatalf("count distinct: %v", err)
	}
	if count != 250 {
		t.Errorf("distinct count = %d, want 250", count)
	}
}
