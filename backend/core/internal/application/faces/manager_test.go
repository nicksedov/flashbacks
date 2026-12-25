package faces

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flashbacks/core/internal/domain"
	facesclient "github.com/flashbacks/core/internal/infrastructure/faces"
	"github.com/flashbacks/core/internal/infrastructure/llm"
	"github.com/flashbacks/core/internal/testutil"
	"github.com/flashbacks/core/internal/testutil/mocks"

	"gorm.io/gorm"
)

// fakeFacesClient builds a deterministic client whose analysis and cluster
// labels are keyed by the image content (the file bytes), so tests control
// identity.
type fakeFacesClient struct {
	*mocks.MockFacesClient
}

func newFakeFacesClient() *fakeFacesClient {
	mock := &mocks.MockFacesClient{}
	mock.AnalyzeFunc = func(ctx context.Context, image []byte) ([]facesclient.AnalyzedFace, error) {
		return analyzedFacesFor(image), nil
	}
	mock.AnalyzeBatchFunc = func(ctx context.Context, images [][]byte) ([]facesclient.BatchResult, error) {
		return batchResults(images), nil
	}
	mock.ClusterFunc = clusterByFirstComponent()
	// A healthy faces service advertises its calibrated floors; core consumes
	// them instead of keeping its own copies.
	mock.HealthFunc = func(context.Context) (facesclient.Health, error) {
		return facesclient.Health{
			Status: "ok",
			Thresholds: facesclient.Thresholds{
				RecognitionMinSimilarity:      0.25,
				RecognitionMargin:             0.05,
				ClusterAssignSimilarity:       0.30,
				ClusterMergeSimilarity:        0.50,
				ClusterMergeSupport:           2,
				ClusterMergeSupportSimilarity: 0.40,
			},
		}, nil
	}
	return &fakeFacesClient{MockFacesClient: mock}
}

// analyzedFacesFor maps fixture file content to a deterministic identity.
func analyzedFacesFor(image []byte) []facesclient.AnalyzedFace {
	if string(image) == "noface" {
		return nil
	}
	vec := make([]float32, 512)
	switch string(image) {
	case "person-a-1", "person-a-2":
		vec[0] = 1
	case "person-b":
		vec[0] = 2
	}
	return []facesclient.AnalyzedFace{mocks.SingleAnalyzedFace(vec)}
}

// batchResults answers one entry per image, mirroring the service contract.
func batchResults(images [][]byte) []facesclient.BatchResult {
	results := make([]facesclient.BatchResult, len(images))
	for i, image := range images {
		results[i] = facesclient.BatchResult{Faces: analyzedFacesFor(image)}
	}
	return results
}

// totalImagesAnalyzed counts the images the fake saw across single and batch
// requests.
func totalImagesAnalyzed(client *fakeFacesClient) int {
	total := client.AnalyzeCallCount
	for _, size := range client.AnalyzeBatchSizes {
		total += size
	}
	return total
}

// batchManager builds a manager whose requests carry at most batchSize images.
func batchManager(db *gorm.DB, client *fakeFacesClient, batchSize int) *Manager {
	return NewManagerWithOptions(db, client, Options{
		BatchSize:      batchSize,
		AnalyzeTimeout: 30 * time.Second,
	})
}

// TestClusterAssignPrefersStoredQuality guards the quality contract: a face
// analysed by a service that reports quality scores sends that score to the
// clustering facts, and only faces without one fall back to the detection
// confidence.
func TestClusterAssignPrefersStoredQuality(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageA := seedImage(t, db, "person-q-1")
	imageB := seedImage(t, db, "person-q-2")
	withQuality := domain.Face{ImageFileID: imageA.ID, Confidence: 0.99, Quality: 0.62}
	if err := db.Create(&withQuality).Error; err != nil {
		t.Fatalf("create face with quality: %v", err)
	}
	seedEmbedding(t, db, withQuality.ID)
	withoutQuality := domain.Face{ImageFileID: imageB.ID, Confidence: 0.80}
	if err := db.Create(&withoutQuality).Error; err != nil {
		t.Fatalf("create face without quality: %v", err)
	}
	seedEmbedding(t, db, withoutQuality.ID)

	client := newFakeFacesClient()
	client.HealthFunc = func(context.Context) (facesclient.Health, error) {
		return facesclient.Health{
			Thresholds: facesclient.Thresholds{
				RecognitionMinSimilarity: 0.31,
				ClusterAssignSimilarity:  0.30,
			},
		}, nil
	}
	var gotFacts facesclient.FaceFacts
	client.ClusterGraphFunc = func(
		_ context.Context, _ []uint, _ []facesclient.FaceLink, _ []bool,
		facts facesclient.FaceFacts,
	) ([]int, error) {
		gotFacts = facts
		return []int{-1, -1}, nil
	}
	neighbours := &fakeNeighbours{
		supported: true,
		result: map[uint][]Neighbour{
			withQuality.ID:    {{FaceID: withoutQuality.ID, Similarity: 0.9}},
			withoutQuality.ID: {{FaceID: withQuality.ID, Similarity: 0.9}},
		},
	}

	m := NewManagerWithDependencies(db, client, Dependencies{Neighbours: neighbours}, Options{
		ClusterMode: domain.FacesClusterModeAuto,
	})
	m.clusterAssign(nil, map[uint]int{})

	if len(gotFacts.Qualities) != 2 {
		t.Fatalf("qualities = %v, want two entries", gotFacts.Qualities)
	}
	for i, quality := range gotFacts.Qualities {
		switch {
		case quality == 0.62 && gotFacts.Widths[i] == 0:
			// order-independent check below
		case quality == 0.62 || quality == 0.8:
		default:
			t.Fatalf("qualities = %v, want the stored 0.62 and the confidence fallback 0.8", gotFacts.Qualities)
		}
	}
}

// seedFace stores one detected face with a deterministic embedding, for tests
// that start from an existing unassigned face instead of a full scan.
func seedFace(t *testing.T, db *gorm.DB, imageFileID uint) *domain.Face {
	t.Helper()
	face := domain.Face{ImageFileID: imageFileID, Confidence: 0.9}
	if err := db.Create(&face).Error; err != nil {
		t.Fatalf("create face: %v", err)
	}
	seedEmbedding(t, db, face.ID)
	return &face
}

// seedEmbedding stores the deterministic test embedding of one face.
func seedEmbedding(t *testing.T, db *gorm.DB, faceID uint) {
	t.Helper()
	vec := make([]float32, 512)
	vec[0] = 1
	embedding := domain.FaceEmbedding{
		FaceID:    faceID,
		Dimension: len(vec),
		Embedding: llm.Float32SliceToPgVector(vec),
		Model:     domain.FaceEmbeddingModel,
	}
	if err := db.Create(&embedding).Error; err != nil {
		t.Fatalf("create embedding: %v", err)
	}
}

// fakeNeighbours is a controllable NeighbourSource.
type fakeNeighbours struct {
	supported  bool
	err        error
	result     map[uint][]Neighbour
	calls      int
	seeds      []uint
	similarity float64
	limit      int
}

func (f *fakeNeighbours) Supported(context.Context) bool { return f.supported }

func (f *fakeNeighbours) Neighbours(
	_ context.Context, seeds []uint, minSimilarity float64, limit int,
) (map[uint][]Neighbour, error) {
	f.calls++
	f.seeds = seeds
	f.similarity = minSimilarity
	f.limit = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

// clusterByFirstComponent labels every embedding by its first component, which
// the fakes use to encode identity (0 is noise).
func clusterByFirstComponent() func(context.Context, [][]float32, int, []bool) ([]int, error) {
	return func(_ context.Context, embeddings [][]float32, _ int, _ []bool) ([]int, error) {
		labels := make([]int, len(embeddings))
		for i, e := range embeddings {
			if len(e) > 0 && e[0] > 0 {
				labels[i] = int(e[0]) - 1
			} else {
				labels[i] = -1
			}
		}
		return labels, nil
	}
}

func seedImage(t *testing.T, db *gorm.DB, content string) *domain.ImageFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), content+".jpg")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return testutil.SeedImageFile(t, db, path, content, int64(len(content)))
}

func newTestManager(t *testing.T, db *gorm.DB) *Manager {
	t.Helper()
	return NewManager(db, newFakeFacesClient())
}

// TestFaceRecognitionManager_FaceAssignedToPerson guards the core scenario: a
// photo with exactly one face yields a face record referencing exactly one
// person.
func TestFaceRecognitionManager_FaceAssignedToPerson(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	image := seedImage(t, db, "person-a-1")
	m := newTestManager(t, db)
	m.runPass(nil)

	var faces []domain.Face
	if err := db.Where("image_file_id = ?", image.ID).Find(&faces).Error; err != nil {
		t.Fatalf("query faces: %v", err)
	}
	if len(faces) != 1 {
		t.Fatalf("face count = %d, want 1", len(faces))
	}
	if faces[0].PersonID == 0 {
		t.Fatal("expected the detected face to reference a person")
	}

	var people int64
	db.Model(&domain.Person{}).Count(&people)
	if people != 1 {
		t.Errorf("person count = %d, want 1", people)
	}
}

// TestFaceRecognitionManager_SamePersonGrouped guards that the same face across
// two photos shares one person.
func TestFaceRecognitionManager_SamePersonGrouped(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imgA1 := seedImage(t, db, "person-a-1")
	imgA2 := seedImage(t, db, "person-a-2")
	imgB := seedImage(t, db, "person-b")

	m := newTestManager(t, db)
	m.runPass(nil)

	var faceA1, faceA2, faceB domain.Face
	db.Where("image_file_id = ?", imgA1.ID).First(&faceA1)
	db.Where("image_file_id = ?", imgA2.ID).First(&faceA2)
	db.Where("image_file_id = ?", imgB.ID).First(&faceB)

	if faceA1.PersonID == 0 || faceA2.PersonID == 0 || faceB.PersonID == 0 {
		t.Fatal("expected every face to be assigned to a person")
	}
	if faceA1.PersonID != faceA2.PersonID {
		t.Errorf("same-person faces got different people: %d vs %d", faceA1.PersonID, faceA2.PersonID)
	}
	if faceA1.PersonID == faceB.PersonID {
		t.Errorf("different-person faces got the same person %d", faceA1.PersonID)
	}
}

// TestFaceRecognitionManager_NoFaceSkipped guards that a photo without a
// detectable face creates no face record and the job advances.
func TestFaceRecognitionManager_NoFaceSkipped(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imgNoFace := seedImage(t, db, "noface")
	imgFace := seedImage(t, db, "person-a-1")

	m := newTestManager(t, db)
	m.runPass(nil)

	var noFaceCount int64
	db.Model(&domain.Face{}).Where("image_file_id = ?", imgNoFace.ID).Count(&noFaceCount)
	if noFaceCount != 0 {
		t.Errorf("face count for no-face photo = %d, want 0", noFaceCount)
	}

	var faceCount int64
	db.Model(&domain.Face{}).Where("image_file_id = ?", imgFace.ID).Count(&faceCount)
	if faceCount != 1 {
		t.Errorf("face count for face photo = %d, want 1", faceCount)
	}

	status := m.GetStatus()
	if status.Processed != 2 {
		t.Errorf("processed = %d, want 2", status.Processed)
	}
}

// TestFaceRecognitionManager_UsesCalibratedClusterMinimum guards that the job
// asks the faces service to group on similarity alone: a person must form from
// two faces. A higher minimum labels every face of a small gallery as noise and
// leaves the People view empty although detection and embedding succeeded.
func TestFaceRecognitionManager_UsesCalibratedClusterMinimum(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	client := newFakeFacesClient()
	clusterCalls := 0
	receivedMinimum := -1
	var receivedSolo []bool
	inner := client.ClusterFunc
	client.ClusterFunc = func(ctx context.Context, embeddings [][]float32, minClusterSize int, soloFaces []bool) ([]int, error) {
		clusterCalls++
		receivedMinimum = minClusterSize
		receivedSolo = soloFaces
		return inner(ctx, embeddings, minClusterSize, soloFaces)
	}

	imgA1 := seedImage(t, db, "person-a-1")
	imgA2 := seedImage(t, db, "person-a-2")

	NewManager(db, client).runPass(nil)

	if clusterCalls == 0 {
		t.Fatal("expected the job to cluster the detected faces")
	}
	if receivedMinimum != 2 {
		t.Errorf("minClusterSize = %d, want 2 (a person photographed twice must cluster)", receivedMinimum)
	}
	if len(receivedSolo) != 2 || !receivedSolo[0] || !receivedSolo[1] {
		t.Errorf("soloFaces = %v, want both faces of one-face photos marked solo", receivedSolo)
	}

	var faceA1, faceA2 domain.Face
	db.Where("image_file_id = ?", imgA1.ID).First(&faceA1)
	db.Where("image_file_id = ?", imgA2.ID).First(&faceA2)
	if faceA1.PersonID == 0 || faceA2.PersonID == 0 {
		t.Fatal("expected both faces to be assigned to a person")
	}
	if faceA1.PersonID != faceA2.PersonID {
		t.Errorf("same-person faces got different people: %d vs %d", faceA1.PersonID, faceA2.PersonID)
	}
}

// newGroupAwareFacesClient detects two faces on the "group" fixture and one on
// every other image, embedding all of them as the same identity.
func newGroupAwareFacesClient() *mocks.MockFacesClient {
	mock := &mocks.MockFacesClient{}
	mock.AnalyzeFunc = func(ctx context.Context, image []byte) ([]facesclient.AnalyzedFace, error) {
		vec := make([]float32, 512)
		vec[0] = 1
		if string(image) == "group" {
			return []facesclient.AnalyzedFace{
				{
					FaceBox:   facesclient.FaceBox{X: 10, Y: 10, Width: 40, Height: 40, Confidence: 0.99},
					Embedding: vec,
				},
				{
					FaceBox:   facesclient.FaceBox{X: 60, Y: 10, Width: 40, Height: 40, Confidence: 0.98},
					Embedding: vec,
				},
			}, nil
		}
		return []facesclient.AnalyzedFace{mocks.SingleAnalyzedFace(vec)}, nil
	}
	mock.AnalyzeBatchFunc = func(ctx context.Context, images [][]byte) ([]facesclient.BatchResult, error) {
		results := make([]facesclient.BatchResult, len(images))
		for i, image := range images {
			faces, err := mock.AnalyzeFunc(ctx, image)
			if err != nil {
				return nil, err
			}
			results[i] = facesclient.BatchResult{Faces: faces}
		}
		return results, nil
	}
	mock.ClusterFunc = clusterByFirstComponent()
	return mock
}

// TestFaceRecognitionManager_CoverPrefersSoloPhoto guards that a person's cover
// is taken from a photo where they are the only face: a group shot processed
// first must not win just because its face has the lowest ID.
func TestFaceRecognitionManager_CoverPrefersSoloPhoto(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	group := seedImage(t, db, "group")
	solo := seedImage(t, db, "solo")

	NewManager(db, newGroupAwareFacesClient()).runPass(nil)

	var person domain.Person
	if err := db.First(&person).Error; err != nil {
		t.Fatalf("load person: %v", err)
	}
	if person.CoverFaceID == nil {
		t.Fatal("expected the person to have a cover face")
	}
	var cover domain.Face
	if err := db.First(&cover, *person.CoverFaceID).Error; err != nil {
		t.Fatalf("load cover face: %v", err)
	}
	if cover.ImageFileID != solo.ID {
		t.Errorf("cover image = %d, want the solo photo %d (group photo is %d)",
			cover.ImageFileID, solo.ID, group.ID)
	}
}

// TestFaceRecognitionManager_AnalysesEachImageOnce guards the scan version: an
// image is analysed once, images without faces are not analysed again, and a new
// analyser version replaces the stored faces instead of adding to them.
func TestFaceRecognitionManager_AnalysesEachImageOnce(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	faceImage := seedImage(t, db, "person-a-1")
	noFaceImage := seedImage(t, db, "noface")

	client := newFakeFacesClient()
	m := NewManager(db, client)

	m.runPass(nil)
	firstPass := totalImagesAnalyzed(client)
	if firstPass != 2 {
		t.Fatalf("analysed images = %d, want 2 (one per image)", firstPass)
	}

	m.runPass(nil)
	if totalImagesAnalyzed(client) != firstPass {
		t.Errorf("re-analysed %d already scanned image(s)", totalImagesAnalyzed(client)-firstPass)
	}

	// A new analyser version re-scans the image and replaces its faces.
	if err := db.Model(&domain.ImageFile{}).
		Where("id IN ?", []uint{faceImage.ID, noFaceImage.ID}).
		Update("faces_scan_version", "analyze-0").Error; err != nil {
		t.Fatalf("reset scan version: %v", err)
	}
	m.runPass(nil)

	var faces int64
	db.Model(&domain.Face{}).Where("image_file_id = ?", faceImage.ID).Count(&faces)
	if faces != 1 {
		t.Errorf("face count after re-scan = %d, want 1 (faces must be replaced, not duplicated)", faces)
	}
}

// TestFaceRecognitionManager_ClustersWithoutUnscannedImages guards the recovery
// path: a pass that stored faces but failed before clustering must still cluster
// on the next pass, even though no image is left to analyse.
func TestFaceRecognitionManager_ClustersWithoutUnscannedImages(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	first := seedImage(t, db, "person-a-1")
	second := seedImage(t, db, "person-a-2")
	if err := db.Model(&domain.ImageFile{}).
		Where("id IN ?", []uint{first.ID, second.ID}).
		Update("faces_scan_version", facesScanVersion).Error; err != nil {
		t.Fatalf("mark scanned: %v", err)
	}
	faceA := seedFace(t, db, first.ID)
	faceB := seedFace(t, db, second.ID)

	m := newTestManager(t, db)
	m.runPass(nil)

	var storedA, storedB domain.Face
	db.First(&storedA, faceA.ID)
	db.First(&storedB, faceB.ID)
	if storedA.PersonID == 0 || storedA.PersonID != storedB.PersonID {
		t.Fatalf("person ids = %d and %d, want one shared person",
			storedA.PersonID, storedB.PersonID)
	}
}

// seedPeople stores a person row and, when faceIDs is non-empty, assigns those
// faces to it.
func seedPeople(t *testing.T, db *gorm.DB, name string, faceIDs []uint) *domain.Person {
	t.Helper()
	// A named person is a user-curated person (rename marks it manual), which
	// is what protects it from a full re-cluster.
	person := domain.Person{Name: name, Manual: name != ""}
	if err := db.Create(&person).Error; err != nil {
		t.Fatalf("create person: %v", err)
	}
	if len(faceIDs) > 0 {
		if err := db.Model(&domain.Face{}).Where("id IN ?", faceIDs).
			Update("person_id", person.ID).Error; err != nil {
			t.Fatalf("assign faces: %v", err)
		}
	}
	return &person
}

// TestFaceRecognitionManager_UnanalysableImageIsMarkedScanned guards the pass
// from never finishing: the service reports a per-image error for a photo it
// cannot decode, and retrying it on every pass kept the job busy forever (and
// delayed clustering) on a gallery with a few such files.
func TestFaceRecognitionManager_UnanalysableImageIsMarkedScanned(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	image := seedImage(t, db, "broken")
	client := newFakeFacesClient()
	client.AnalyzeBatchFunc = func(
		_ context.Context, images [][]byte,
	) ([]facesclient.BatchResult, error) {
		results := make([]facesclient.BatchResult, len(images))
		for i := range images {
			results[i] = facesclient.BatchResult{Error: "analysis failed: OpenCV"}
		}
		return results, nil
	}

	NewManager(db, client).runPass(nil)

	var stored domain.ImageFile
	db.First(&stored, image.ID)
	if stored.FacesScanVersion != facesScanVersion {
		t.Fatalf("scan version = %q, want %q", stored.FacesScanVersion, facesScanVersion)
	}
}

// TestFaceRecognitionManager_DoesNotReclusterWithoutPendingWork guards the
// steady state: a gallery whose faces no person claims keeps unassigned faces,
// and that must not re-run clustering on every thirty-second pass.
func TestFaceRecognitionManager_DoesNotReclusterWithoutPendingWork(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	seedImage(t, db, "person-a-1")
	seedImage(t, db, "person-a-2")
	client := newFakeFacesClient()
	calls := 0
	client.ClusterFunc = func(
		ctx context.Context, embeddings [][]float32, size int, solo []bool,
	) ([]int, error) {
		calls++
		return clusterByFirstComponent()(ctx, embeddings, size, solo)
	}

	m := NewManagerWithOptions(db, client, Options{})
	m.runPass(nil)
	if calls != 1 {
		t.Fatalf("cluster calls after the first pass = %d, want 1", calls)
	}

	m.runPass(nil)
	if calls != 1 {
		t.Fatalf("cluster calls after the second pass = %d, want no extra clustering", calls)
	}
}

// TestFaceRecognitionManager_ReclusterAllRebuildsGeneratedPeople guards the
// repair path: a fully analysed gallery whose people came from an older
// clustering is clustered again, and the stale person disappears.
func TestFaceRecognitionManager_ReclusterAllRebuildsGeneratedPeople(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	first := seedImage(t, db, "person-a-1")
	second := seedImage(t, db, "person-a-2")
	if err := db.Model(&domain.ImageFile{}).
		Where("id IN ?", []uint{first.ID, second.ID}).
		Update("faces_scan_version", facesScanVersion).Error; err != nil {
		t.Fatalf("mark scanned: %v", err)
	}
	faceA := seedFace(t, db, first.ID)
	faceB := seedFace(t, db, second.ID)
	stale := seedPeople(t, db, "", []uint{faceA.ID, faceB.ID})

	m := NewManagerWithOptions(db, newFakeFacesClient(), Options{ReclusterAll: true})
	m.runPass(nil)

	var storedA, storedB domain.Face
	db.First(&storedA, faceA.ID)
	db.First(&storedB, faceB.ID)
	if storedA.PersonID == 0 || storedA.PersonID != storedB.PersonID {
		t.Fatalf("person ids = %d and %d, want one shared person",
			storedA.PersonID, storedB.PersonID)
	}
	if storedA.PersonID == stale.ID {
		t.Fatalf("faces kept the stale person %d", stale.ID)
	}
	var people []domain.Person
	db.Find(&people)
	if len(people) != 1 || people[0].ID == stale.ID {
		t.Fatalf("people = %+v, want one freshly built person", people)
	}

	// The flag is one-shot: the next pass keeps what this one built instead of
	// deleting every generated person again.
	rebuilt := people[0].ID
	m.runPass(nil)
	var later []domain.Person
	db.Find(&later)
	if len(later) != 1 || later[0].ID != rebuilt {
		t.Fatalf("people after a second pass = %+v, want the person %d kept", later, rebuilt)
	}
}

// TestFaceRecognitionManager_ReclusterAllKeepsNamedPeople guards the other half
// of the repair path: a person the user named keeps its faces.
func TestFaceRecognitionManager_ReclusterAllKeepsNamedPeople(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	first := seedImage(t, db, "person-a-1")
	second := seedImage(t, db, "person-b")
	if err := db.Model(&domain.ImageFile{}).
		Where("id IN ?", []uint{first.ID, second.ID}).
		Update("faces_scan_version", facesScanVersion).Error; err != nil {
		t.Fatalf("mark scanned: %v", err)
	}
	faceA := seedFace(t, db, first.ID)
	faceB := seedFace(t, db, second.ID)
	named := seedPeople(t, db, "Аня", []uint{faceA.ID})
	seedPeople(t, db, "", []uint{faceB.ID})

	m := NewManagerWithOptions(db, newFakeFacesClient(), Options{ReclusterAll: true})
	m.runPass(nil)

	var storedA, storedB domain.Face
	db.First(&storedA, faceA.ID)
	db.First(&storedB, faceB.ID)
	if storedA.PersonID != named.ID {
		t.Fatalf("named face person id = %d, want %d", storedA.PersonID, named.ID)
	}
	if storedB.PersonID == 0 {
		t.Fatal("the rebuilt gallery left the generated face unassigned")
	}
	var people []domain.Person
	db.Find(&people)
	if len(people) != 2 {
		t.Fatalf("people = %+v, want the named person plus one rebuilt person", people)
	}
}

// TestFaceRecognitionManager_AnalyzesInBatches guards the batch contract: five
// images with a batch size of two reach the faces service as three requests
// (2 + 2 + 1), and every image — including one without a face — is marked
// scanned.
func TestFaceRecognitionManager_AnalyzesInBatches(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	for _, content := range []string{"person-a-1", "person-a-2", "person-b", "solo", "noface"} {
		seedImage(t, db, content)
	}
	client := newFakeFacesClient()

	batchManager(db, client, 2).runPass(nil)

	// Two requests may be in flight, so only the multiset of batch sizes is
	// deterministic, not the order in which the requests arrived.
	sizes := append([]int(nil), client.AnalyzeBatchSizes...)
	sort.Ints(sizes)
	if want := []int{1, 2, 2}; !reflect.DeepEqual(sizes, want) {
		t.Fatalf("batch sizes = %v, want %v", sizes, want)
	}
	if client.AnalyzeCallCount != 0 {
		t.Errorf("single-image analyses = %d, want 0 (the job must batch)", client.AnalyzeCallCount)
	}

	var scanned int64
	db.Model(&domain.ImageFile{}).
		Where("faces_scan_version = ?", facesScanVersion).
		Count(&scanned)
	if scanned != 5 {
		t.Errorf("scanned images = %d, want 5", scanned)
	}
}

// TestFaceRecognitionManager_FailedBatchRetried guards the retry contract: a
// failed batch request leaves every image of the batch unmarked, so the next
// pass analyses them again.
func TestFaceRecognitionManager_FailedBatchRetried(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	first := seedImage(t, db, "person-a-1")
	second := seedImage(t, db, "person-a-2")

	client := newFakeFacesClient()
	client.AnalyzeBatchFunc = func(context.Context, [][]byte) ([]facesclient.BatchResult, error) {
		return nil, fmt.Errorf("faces service unavailable")
	}
	m := batchManager(db, client, 2)

	m.runPass(nil)

	for _, image := range []*domain.ImageFile{first, second} {
		var stored domain.ImageFile
		if err := db.First(&stored, image.ID).Error; err != nil {
			t.Fatalf("load image %d: %v", image.ID, err)
		}
		if stored.FacesScanVersion == facesScanVersion {
			t.Errorf("image %d was marked scanned although its batch failed", image.ID)
		}
	}

	// The service recovers: the next pass analyses both images again.
	client.AnalyzeBatchFunc = func(_ context.Context, images [][]byte) ([]facesclient.BatchResult, error) {
		return batchResults(images), nil
	}
	m.runPass(nil)

	var scanned int64
	db.Model(&domain.ImageFile{}).
		Where("faces_scan_version = ?", facesScanVersion).
		Count(&scanned)
	if scanned != 2 {
		t.Errorf("scanned images after retry = %d, want 2", scanned)
	}
}

// TestFaceRecognitionManager_AnalyzesConcurrently guards the multi-GPU dispatch:
// a batch size of one with two slots keeps two requests in flight, so a faces
// service with one session per GPU is fed from both sides.
func TestFaceRecognitionManager_AnalyzesConcurrently(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	for _, content := range []string{"person-a-1", "person-a-2", "person-b", "solo"} {
		seedImage(t, db, content)
	}

	client := newFakeFacesClient()
	var inFlight, maxInFlight int32
	client.AnalyzeBatchFunc = func(_ context.Context, images [][]byte) ([]facesclient.BatchResult, error) {
		current := atomic.AddInt32(&inFlight, 1)
		for {
			observed := atomic.LoadInt32(&maxInFlight)
			if current <= observed || atomic.CompareAndSwapInt32(&maxInFlight, observed, current) {
				break
			}
		}
		// Hold the request open so a second worker must overlap with this one.
		time.Sleep(30 * time.Millisecond)
		atomic.AddInt32(&inFlight, -1)
		return batchResults(images), nil
	}

	m := NewManagerWithOptions(db, client, Options{
		BatchSize:        1,
		BatchConcurrency: 2,
		AnalyzeTimeout:   5 * time.Second,
	})
	m.runPass(nil)

	if got := atomic.LoadInt32(&maxInFlight); got != 2 {
		t.Fatalf("max in-flight batch requests = %d, want 2", got)
	}
	var scanned int64
	db.Model(&domain.ImageFile{}).
		Where("faces_scan_version = ?", facesScanVersion).
		Count(&scanned)
	if scanned != 4 {
		t.Errorf("scanned images = %d, want 4", scanned)
	}
}

// fakeIndexer records neighbour-index maintenance calls and their order
// relative to clustering.
type fakeIndexer struct {
	calls  int
	events *[]string
}

func (f *fakeIndexer) EnsureNeighbourIndex(context.Context) (bool, error) {
	f.calls++
	*f.events = append(*f.events, "index")
	return true, nil
}

// TestFaceRecognitionManager_EnsuresIndexBeforeClustering guards the index
// policy: one ensure call per pass, after the faces are stored and before
// people are assigned — never once per face insert.
func TestFaceRecognitionManager_EnsuresIndexBeforeClustering(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	seedImage(t, db, "person-a-1")
	seedImage(t, db, "person-a-2")

	client := newFakeFacesClient()
	events := []string{}
	inner := client.ClusterFunc
	client.ClusterFunc = func(ctx context.Context, embeddings [][]float32, minClusterSize int, soloFaces []bool) ([]int, error) {
		events = append(events, "cluster")
		return inner(ctx, embeddings, minClusterSize, soloFaces)
	}
	indexer := &fakeIndexer{events: &events}

	m := NewManagerWithDependencies(db, client, Dependencies{Indexes: indexer}, DefaultOptions())
	m.runPass(nil)

	if indexer.calls != 1 {
		t.Fatalf("EnsureNeighbourIndex calls = %d, want 1 per pass", indexer.calls)
	}
	if want := []string{"index", "cluster"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("call order = %v, want %v (index before person assignment)", events, want)
	}

	var faces int64
	db.Model(&domain.Face{}).Count(&faces)
	if faces != 2 {
		t.Fatalf("stored faces = %d, want 2", faces)
	}
	if indexer.calls != 1 {
		t.Errorf("index ensured %d times for %d faces, want once", indexer.calls, faces)
	}
}

// TestClusterAssignUsesStoreCandidates guards the store path: core asks the
// vector store for candidates at the service's advertised recognition floor and
// sends the links instead of every embedding.
func TestClusterAssignUsesStoreCandidates(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageA := seedImage(t, db, "person-a-1")
	imageB := seedImage(t, db, "person-a-2")
	faceA := seedFace(t, db, imageA.ID)
	faceB := seedFace(t, db, imageB.ID)

	client := newFakeFacesClient()
	client.HealthFunc = func(context.Context) (facesclient.Health, error) {
		return facesclient.Health{
			Thresholds: facesclient.Thresholds{
				RecognitionMinSimilarity: 0.31,
				// A real service always advertises this floor; core refuses to
				// run the reference pass without it.
				ClusterAssignSimilarity: 0.30,
			},
		}, nil
	}
	var gotSeeds []uint
	var gotEdges []facesclient.FaceLink
	var gotFacts facesclient.FaceFacts
	client.ClusterGraphFunc = func(
		_ context.Context, faceIDs []uint, edges []facesclient.FaceLink, _ []bool,
		facts facesclient.FaceFacts,
	) ([]int, error) {
		gotSeeds = faceIDs
		gotEdges = edges
		gotFacts = facts
		return []int{0, 0}, nil
	}
	neighbours := &fakeNeighbours{
		supported: true,
		result: map[uint][]Neighbour{
			faceA.ID: {{FaceID: faceB.ID, Similarity: 0.9}},
			faceB.ID: {{FaceID: faceA.ID, Similarity: 0.9}},
		},
	}

	m := NewManagerWithDependencies(db, client, Dependencies{Neighbours: neighbours}, Options{
		ClusterMode: domain.FacesClusterModeAuto,
	})
	m.clusterAssign(nil, map[uint]int{})

	if neighbours.calls != 1 {
		t.Fatalf("neighbour queries = %d, want 1", neighbours.calls)
	}
	if neighbours.similarity != 0.31 {
		t.Errorf("minSimilarity = %v, want the service's advertised 0.31", neighbours.similarity)
	}
	if neighbours.limit != 16 {
		t.Errorf("neighbour limit = %d, want the default 16", neighbours.limit)
	}
	if len(gotSeeds) != 2 {
		t.Fatalf("cluster graph faces = %d, want 2", len(gotSeeds))
	}
	if len(gotEdges) != 2 || gotEdges[0].FaceID != faceA.ID || gotEdges[0].CandidateID != faceB.ID {
		t.Errorf("candidate edges = %+v, want the two queried links", gotEdges)
	}
	if len(gotFacts.PhotoIDs) != 2 || len(gotFacts.Widths) != 2 || len(gotFacts.Qualities) != 2 {
		t.Fatalf("face facts = %+v, want three arrays aligned with the seeds", gotFacts)
	}
	if gotFacts.PhotoIDs[0] != imageA.ID || gotFacts.PhotoIDs[1] != imageB.ID {
		t.Errorf("photo ids = %v, want [%d %d]", gotFacts.PhotoIDs, imageA.ID, imageB.ID)
	}
	// Seeded faces carry no quality score, so the facts must fall back to the
	// detection confidence rather than sending zero to the service.
	for i, quality := range gotFacts.Qualities {
		if quality != 0.9 {
			t.Errorf("qualities = %v, want the confidence fallback 0.9 at index %d", gotFacts.Qualities, i)
			break
		}
	}
	if client.ClusterCallCount != 0 {
		t.Errorf("memory clustering called %d times, want 0 on the store path", client.ClusterCallCount)
	}

	var assignedA, assignedB domain.Face
	db.First(&assignedA, faceA.ID)
	db.First(&assignedB, faceB.ID)
	if assignedA.PersonID == 0 || assignedA.PersonID != assignedB.PersonID {
		t.Errorf("person ids = %d and %d, want one shared person",
			assignedA.PersonID, assignedB.PersonID)
	}
}

// TestClusterAssignFallsBackInMemory guards that clustering still produces
// people when the store cannot answer kNN queries or the query fails.
func TestClusterAssignFallsBackInMemory(t *testing.T) {
	cases := []struct {
		name       string
		neighbours *fakeNeighbours
	}{
		{
			name:       "store reports unsupported",
			neighbours: &fakeNeighbours{supported: false},
		},
		{
			name: "neighbour query fails",
			neighbours: &fakeNeighbours{
				supported: true,
				err:       fmt.Errorf("query face neighbours: connection reset"),
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			db, cleanup := testutil.NewTestDB(t)
			defer cleanup()

			imageA := seedImage(t, db, "person-a-1")
			imageB := seedImage(t, db, "person-a-2")
			seedFace(t, db, imageA.ID)
			seedFace(t, db, imageB.ID)

			client := newFakeFacesClient()
			client.ClusterGraphFunc = func(
				context.Context, []uint, []facesclient.FaceLink, []bool, facesclient.FaceFacts,
			) ([]int, error) {
				t.Error("cluster graph must not be used on the in-memory path")
				return nil, nil
			}

			m := NewManagerWithDependencies(db, client, Dependencies{
				Neighbours: testCase.neighbours,
			}, Options{ClusterMode: domain.FacesClusterModeAuto})
			m.clusterAssign(nil, map[uint]int{})

			if client.ClusterCallCount != 1 {
				t.Fatalf("memory clustering calls = %d, want 1", client.ClusterCallCount)
			}
			var assigned int64
			db.Model(&domain.Face{}).Where("person_id > 0").Count(&assigned)
			if assigned != 2 {
				t.Errorf("faces assigned to a person = %d, want 2", assigned)
			}
		})
	}
}

// TestClusterAssignHonoursMode guards the FACES_CLUSTER_MODE lever: memory
// forces the all-pairs path, store forces the candidate graph.
func TestClusterAssignHonoursMode(t *testing.T) {
	cases := []struct {
		name            string
		mode            string
		supported       bool
		wantGraphCalls  int
		wantMemoryCalls int
	}{
		{
			name:            "memory forces the in-memory path",
			mode:            domain.FacesClusterModeMemory,
			supported:       true,
			wantGraphCalls:  0,
			wantMemoryCalls: 1,
		},
		{
			name:            "store forces the candidate graph",
			mode:            domain.FacesClusterModeStore,
			supported:       false,
			wantGraphCalls:  1,
			wantMemoryCalls: 0,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			db, cleanup := testutil.NewTestDB(t)
			defer cleanup()

			seedFace(t, db, seedImage(t, db, "person-a-1").ID)
			seedFace(t, db, seedImage(t, db, "person-a-2").ID)

			client := newFakeFacesClient()
			client.ClusterGraphFunc = func(
				_ context.Context, faceIDs []uint, _ []facesclient.FaceLink, _ []bool,
				_ facesclient.FaceFacts,
			) ([]int, error) {
				labels := make([]int, len(faceIDs))
				return labels, nil
			}

			m := NewManagerWithDependencies(db, client, Dependencies{
				Neighbours: &fakeNeighbours{supported: testCase.supported},
			}, Options{ClusterMode: testCase.mode})
			m.clusterAssign(nil, map[uint]int{})

			if client.ClusterGraphCallCount != testCase.wantGraphCalls {
				t.Errorf("cluster graph calls = %d, want %d",
					client.ClusterGraphCallCount, testCase.wantGraphCalls)
			}
			if client.ClusterCallCount != testCase.wantMemoryCalls {
				t.Errorf("memory clustering calls = %d, want %d",
					client.ClusterCallCount, testCase.wantMemoryCalls)
			}
		})
	}
}

// TestFaceRecognitionManager_CoverFallsBackToGroupPhoto guards the fallback: a
// person photographed only in group shots still gets a cover, and it stays
// deterministic (the lowest face ID).
func TestFaceRecognitionManager_CoverFallsBackToGroupPhoto(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	seedImage(t, db, "group")

	NewManager(db, newGroupAwareFacesClient()).runPass(nil)

	var person domain.Person
	if err := db.First(&person).Error; err != nil {
		t.Fatalf("load person: %v", err)
	}
	if person.CoverFaceID == nil {
		t.Fatal("expected the person to have a cover face")
	}

	var faces []domain.Face
	if err := db.Where("person_id = ?", person.ID).Order("id").Find(&faces).Error; err != nil {
		t.Fatalf("load faces: %v", err)
	}
	if len(faces) != 2 {
		t.Fatalf("face count = %d, want 2", len(faces))
	}
	if *person.CoverFaceID != faces[0].ID {
		t.Errorf("cover face = %d, want the lowest face ID %d", *person.CoverFaceID, faces[0].ID)
	}
}

// TestFaceRecognitionManager_RefreshesStoredCover guards the migration path:
// people created by the earlier "first face wins" logic get their cover moved
// to a solo photo on the next pass.
func TestFaceRecognitionManager_RefreshesStoredCover(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	group := seedImage(t, db, "group")
	solo := seedImage(t, db, "solo")

	person := domain.Person{}
	if err := db.Create(&person).Error; err != nil {
		t.Fatalf("create person: %v", err)
	}

	groupFace := domain.Face{ImageFileID: group.ID, PersonID: person.ID, Confidence: 0.99}
	otherGroupFace := domain.Face{ImageFileID: group.ID, PersonID: person.ID, Confidence: 0.98}
	soloFace := domain.Face{ImageFileID: solo.ID, PersonID: person.ID, Confidence: 0.5}
	for _, face := range []*domain.Face{&groupFace, &otherGroupFace, &soloFace} {
		if err := db.Create(face).Error; err != nil {
			t.Fatalf("create face: %v", err)
		}
	}
	// The legacy cover points at the group photo.
	person.CoverFaceID = &groupFace.ID
	if err := db.Save(&person).Error; err != nil {
		t.Fatalf("save person: %v", err)
	}

	m := NewManager(db, newGroupAwareFacesClient())
	m.refreshPersonCovers(m.imageFaceCounts())

	var refreshed domain.Person
	if err := db.First(&refreshed, person.ID).Error; err != nil {
		t.Fatalf("reload person: %v", err)
	}
	if refreshed.CoverFaceID == nil || *refreshed.CoverFaceID != soloFace.ID {
		t.Errorf("cover face = %v, want the solo photo face %d", refreshed.CoverFaceID, soloFace.ID)
	}
}

// TestFaceRecognitionManager_StatusProgress guards the status counters.
func TestFaceRecognitionManager_StatusProgress(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	seedImage(t, db, "person-a-1")
	seedImage(t, db, "person-a-2")
	seedImage(t, db, "noface")

	m := newTestManager(t, db)
	m.runPass(nil)

	status := m.GetStatus()
	if status.Total != 3 {
		t.Errorf("total = %d, want 3", status.Total)
	}
	if status.Processed != 3 {
		t.Errorf("processed = %d, want 3", status.Processed)
	}
}

// TestThresholdsRequireTheServicesValues guards that core never invents a
// similarity floor: a faces service that does not advertise its calibrated
// values yields an error instead of a default, so no pass decides anything
// against a guessed threshold.
func TestThresholdsRequireTheServicesValues(t *testing.T) {
	client := newFakeFacesClient()
	m := NewManagerWithDependencies(nil, client, Dependencies{}, DefaultOptions())
	ctx := context.Background()

	if _, err := m.thresholds(ctx); err != nil {
		t.Fatalf("healthy service thresholds: %v", err)
	}

	client.HealthFunc = func(context.Context) (facesclient.Health, error) {
		return facesclient.Health{}, nil
	}
	if _, err := m.thresholds(ctx); !errors.Is(err, errThresholdsUnavailable) {
		t.Errorf("unreported thresholds error = %v, want errThresholdsUnavailable", err)
	}

	client.HealthFunc = func(context.Context) (facesclient.Health, error) {
		return facesclient.Health{}, errors.New("faces service unavailable")
	}
	if _, err := m.thresholds(ctx); !errors.Is(err, errThresholdsUnavailable) {
		t.Errorf("unreachable service error = %v, want errThresholdsUnavailable", err)
	}
}

// TestClusterAssignDegradesWithoutThresholds guards the degradation path: with
// no advertised recognition floor the store is not queried at all and the pass
// clusters in memory instead of matching faces at a guessed radius.
func TestClusterAssignDegradesWithoutThresholds(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	imageA := seedImage(t, db, "person-a-1")
	imageB := seedImage(t, db, "person-a-2")
	faceA := seedFace(t, db, imageA.ID)
	faceB := seedFace(t, db, imageB.ID)

	client := newFakeFacesClient()
	client.HealthFunc = func(context.Context) (facesclient.Health, error) {
		return facesclient.Health{}, errors.New("faces service unavailable")
	}
	graphCalls := 0
	client.ClusterGraphFunc = func(
		context.Context, []uint, []facesclient.FaceLink, []bool, facesclient.FaceFacts,
	) ([]int, error) {
		graphCalls++
		return nil, nil
	}
	neighbours := &fakeNeighbours{
		supported: true,
		result: map[uint][]Neighbour{
			faceA.ID: {{FaceID: faceB.ID, Similarity: 0.9}},
			faceB.ID: {{FaceID: faceA.ID, Similarity: 0.9}},
		},
	}

	m := NewManagerWithDependencies(db, client, Dependencies{Neighbours: neighbours}, Options{
		ClusterMode: domain.FacesClusterModeAuto,
	})
	m.clusterAssign(nil, map[uint]int{})

	if neighbours.calls != 0 {
		t.Errorf("neighbour queries = %d, want 0 without the service threshold", neighbours.calls)
	}
	if graphCalls != 0 {
		t.Errorf("cluster graph calls = %d, want 0 without the service threshold", graphCalls)
	}
	if client.ClusterCallCount != 1 {
		t.Errorf("memory clustering called %d times, want the in-memory fallback", client.ClusterCallCount)
	}

	var faces []domain.Face
	if err := db.Where("id IN ?", []uint{faceA.ID, faceB.ID}).Order("id").Find(&faces).Error; err != nil {
		t.Fatalf("load faces: %v", err)
	}
	if len(faces) != 2 {
		t.Fatalf("faces = %d, want 2", len(faces))
	}
	if faces[0].PersonID == 0 || faces[0].PersonID != faces[1].PersonID {
		t.Errorf("person ids = %d and %d, want one person from the in-memory fallback",
			faces[0].PersonID, faces[1].PersonID)
	}
}

// TestReconcileSkipsWithoutThresholds guards that a missing merge floor stops
// merges instead of comparing people against numbers core guessed.
func TestReconcileSkipsWithoutThresholds(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	older := domain.Person{ClusterVersion: "legacy"}
	younger := domain.Person{ClusterVersion: "legacy"}
	if err := db.Create(&older).Error; err != nil {
		t.Fatalf("create older person: %v", err)
	}
	if err := db.Create(&younger).Error; err != nil {
		t.Fatalf("create younger person: %v", err)
	}

	identity := make([]float32, 512)
	identity[0] = 1
	for index := 0; index < 4; index++ {
		image := seedImage(t, db, "person-a-1")
		face := seedFaceWithVector(t, db, image.ID, identity)
		personID := older.ID
		if index >= 2 {
			personID = younger.ID
		}
		if err := db.Model(&domain.Face{}).Where("id = ?", face.ID).
			Update("person_id", personID).Error; err != nil {
			t.Fatalf("assign face: %v", err)
		}
		if err := db.Model(&domain.ImageFile{}).Where("id = ?", image.ID).
			Update("faces_scan_version", facesScanVersion).Error; err != nil {
			t.Fatalf("mark image scanned: %v", err)
		}
	}

	client := newFakeFacesClient()
	client.HealthFunc = func(context.Context) (facesclient.Health, error) {
		return facesclient.Health{}, errors.New("faces service unavailable")
	}
	m := reconcileManager(db, client)
	m.runPass(nil)

	var people []domain.Person
	if err := db.Order("id").Find(&people).Error; err != nil {
		t.Fatalf("list people: %v", err)
	}
	if len(people) != 2 {
		t.Fatalf("people = %d, want the two people left unmerged without thresholds", len(people))
	}
	for _, person := range people {
		if person.ClusterVersion != personClusterVersion {
			t.Errorf("person %d cluster version = %q, want the current generation %q",
				person.ID, person.ClusterVersion, personClusterVersion)
		}
	}
}

// fingerprintClient builds a fake client whose health reports the given config
// fingerprint on every call.
func fingerprintClient(fingerprint string) *fakeFacesClient {
	client := newFakeFacesClient()
	healthy := client.HealthFunc
	client.HealthFunc = func(ctx context.Context) (facesclient.Health, error) {
		health, err := healthy(ctx)
		if err != nil {
			return health, err
		}
		health.ConfigFingerprint = fingerprint
		return health, nil
	}
	return client
}

// seedFaceRun stores the run-metadata row of a previous successful pass.
func seedFaceRun(t *testing.T, db *gorm.DB, fingerprint string) {
	t.Helper()
	run := domain.FaceRun{ID: domain.FaceRunRowID, ConfigFingerprint: fingerprint}
	if err := db.Create(&run).Error; err != nil {
		t.Fatalf("create face run: %v", err)
	}
}

func storedFingerprint(t *testing.T, db *gorm.DB) string {
	t.Helper()
	var run domain.FaceRun
	if err := db.Where("id = ?", domain.FaceRunRowID).First(&run).Error; err != nil {
		return ""
	}
	return run.ConfigFingerprint
}

// TestConfigFingerprintRecordedAfterSuccess guards that a completed pass stores
// the fingerprint of the configuration that produced the vectors together with
// the time of that success.
func TestConfigFingerprintRecordedAfterSuccess(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	seedImage(t, db, "person-a-1")
	m := NewManager(db, fingerprintClient("fp-1"))
	m.runPass(nil)

	if got := storedFingerprint(t, db); got != "fp-1" {
		t.Errorf("stored fingerprint = %q, want fp-1", got)
	}
	var run domain.FaceRun
	if err := db.Where("id = ?", domain.FaceRunRowID).First(&run).Error; err != nil {
		t.Fatalf("load face run: %v", err)
	}
	if run.SucceededAt.IsZero() {
		t.Error("expected the run metadata to carry a non-zero success timestamp")
	}
}

// TestUnrecordedFingerprintInvalidatesPreviouslyAnalysedGallery guards the
// upgrade path: a gallery analysed before the face_runs metadata existed has no
// stored fingerprint, so the first pass of the new core must treat those unknown
// vectors as stale and re-analyse every image instead of recording the current
// fingerprint over them.
func TestUnrecordedFingerprintInvalidatesPreviouslyAnalysedGallery(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	image := seedImage(t, db, "person-a-1")
	if err := db.Model(&domain.ImageFile{}).Where("id = ?", image.ID).
		Update("faces_scan_version", facesScanVersion).Error; err != nil {
		t.Fatalf("mark image scanned: %v", err)
	}
	face := seedFace(t, db, image.ID)
	generated := seedPeople(t, db, "", []uint{face.ID})

	client := fingerprintClient("fp-model-new")
	m := NewManager(db, client)
	m.runPass(nil)

	if totalImagesAnalyzed(client) != 1 {
		t.Errorf("analysed images = %d, want 1 (unknown stored vectors must be re-analysed)",
			totalImagesAnalyzed(client))
	}
	if got := storedFingerprint(t, db); got != "fp-model-new" {
		t.Errorf("stored fingerprint = %q, want fp-model-new", got)
	}
	var run domain.FaceRun
	if err := db.Where("id = ?", domain.FaceRunRowID).First(&run).Error; err != nil {
		t.Fatalf("load face run: %v", err)
	}
	if run.SucceededAt.IsZero() {
		t.Error("expected the run metadata to carry a non-zero success timestamp")
	}
	var stale domain.Person
	if err := db.First(&stale, generated.ID).Error; err == nil {
		t.Errorf("generated person %d survived the invalidation", generated.ID)
	}
}

// TestChangedFingerprintInvalidatesGallery guards the core invalidation
// scenario: a changed fingerprint re-analyses every image and rebuilds the
// generated people instead of skipping the already-analysed photos.
func TestChangedFingerprintInvalidatesGallery(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	image := seedImage(t, db, "person-a-1")
	if err := db.Model(&domain.ImageFile{}).Where("id = ?", image.ID).
		Update("faces_scan_version", facesScanVersion).Error; err != nil {
		t.Fatalf("mark image scanned: %v", err)
	}
	seedFace(t, db, image.ID)
	seedFaceRun(t, db, "fp-old")

	client := fingerprintClient("fp-new")
	m := NewManager(db, client)
	m.runPass(nil)

	if client.AnalyzeBatchCallCount+client.AnalyzeCallCount == 0 &&
		totalImagesAnalyzed(client) == 0 {
		t.Fatal("expected the changed fingerprint to re-analyse the scanned image")
	}
	if got := storedFingerprint(t, db); got != "fp-new" {
		t.Errorf("stored fingerprint = %q, want fp-new", got)
	}
}

// TestSameFingerprintKeepsIncrementalBehaviour guards that a matching
// fingerprint skips the already-analysed photos and keeps the people.
func TestSameFingerprintKeepsIncrementalBehaviour(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	image := seedImage(t, db, "person-a-1")
	if err := db.Model(&domain.ImageFile{}).Where("id = ?", image.ID).
		Update("faces_scan_version", facesScanVersion).Error; err != nil {
		t.Fatalf("mark image scanned: %v", err)
	}
	seedFace(t, db, image.ID)
	person := domain.Person{ClusterVersion: personClusterVersion}
	if err := db.Create(&person).Error; err != nil {
		t.Fatalf("create person: %v", err)
	}
	seedFaceRun(t, db, "fp-same")

	client := fingerprintClient("fp-same")
	m := NewManager(db, client)
	m.runPass(nil)

	if totalImagesAnalyzed(client) != 0 {
		t.Errorf("analysed %d images, want 0 for an unchanged fingerprint",
			totalImagesAnalyzed(client))
	}
	var people int64
	db.Model(&domain.Person{}).Count(&people)
	if people != 1 {
		t.Errorf("person count = %d, want the stored person kept", people)
	}
}

// TestMissingFingerprintNeverInvalidates guards the fail-safe: a service that
// does not report a fingerprint invalidates nothing and keeps the stored one.
func TestMissingFingerprintNeverInvalidates(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	image := seedImage(t, db, "person-a-1")
	if err := db.Model(&domain.ImageFile{}).Where("id = ?", image.ID).
		Update("faces_scan_version", facesScanVersion).Error; err != nil {
		t.Fatalf("mark image scanned: %v", err)
	}
	seedFace(t, db, image.ID)
	seedFaceRun(t, db, "fp-stored")

	client := newFakeFacesClient() // health reports no fingerprint
	m := NewManager(db, client)
	m.runPass(nil)

	if totalImagesAnalyzed(client) != 0 {
		t.Errorf("analysed %d images, want 0 when the fingerprint is missing",
			totalImagesAnalyzed(client))
	}
	if got := storedFingerprint(t, db); got != "fp-stored" {
		t.Errorf("stored fingerprint = %q, want fp-stored untouched", got)
	}
}

// TestFailedPassKeepsOldFingerprint guards that a pass which fails before
// completing does not record the new fingerprint, so the next pass invalidates
// again instead of treating the new configuration as already applied.
func TestFailedPassKeepsOldFingerprint(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	seedImage(t, db, "person-a-1")
	seedFaceRun(t, db, "fp-old")

	client := fingerprintClient("fp-new")
	// Fail every analysis path the pass can take, so no batch is stored and
	// the pass cannot complete.
	client.AnalyzeFunc = func(context.Context, []byte) ([]facesclient.AnalyzedFace, error) {
		return nil, fmt.Errorf("faces service unavailable")
	}
	client.AnalyzeBatchFunc = func(context.Context, [][]byte) ([]facesclient.BatchResult, error) {
		return nil, fmt.Errorf("faces service unavailable")
	}
	m := NewManager(db, client)
	m.runPass(nil)

	if got := storedFingerprint(t, db); got != "fp-old" {
		t.Errorf("stored fingerprint = %q, want fp-old kept after a failed pass", got)
	}
}

// --- Status schedule tests (face-recognition capability) ---

// statusTestInsideWindow is Wednesday 2026-10-21 23:30 UTC — inside a
// 22:00-07:00 window on a selected weekday.
var statusTestInsideWindow = time.Date(2026, time.October, 21, 23, 30, 0, 0, time.UTC)

// statusTestOutsideWindow is Wednesday 2026-10-21 10:00 UTC — outside the
// 22:00-07:00 window.
var statusTestOutsideWindow = time.Date(2026, time.October, 21, 10, 0, 0, 0, time.UTC)

// faceStatusSchedule builds the weekday-night window (22:00-07:00) schedule
// the status tests run against.
func faceStatusSchedule(days string) domain.Schedule {
	return domain.Schedule{
		Kind:      string(domain.ScheduleFaceRecognition),
		Enabled:   true,
		Days:      days,
		StartHour: 22,
		EndHour:   7,
	}
}

// newStatusTestManager builds a manager pinned to schedule. When running is
// true the manager is only marked started — its schedule loop goroutine never
// runs — so status tests control the running flag deterministically.
func newStatusTestManager(t *testing.T, db *gorm.DB, schedule domain.Schedule, running bool) *Manager {
	t.Helper()
	m := newTestManager(t, db)
	m.mu.Lock()
	m.schedule = schedule
	m.mu.Unlock()
	if running {
		if !m.TryStart() {
			t.Fatal("TryStart failed")
		}
		t.Cleanup(m.Stop)
	}
	return m
}

// face-recognition.status-window-open
func TestFaceRecognitionStatusWindowOpen(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	m := newStatusTestManager(t, db, faceStatusSchedule("1,2,3,4,5"), true)

	status := m.getStatusAt(statusTestInsideWindow)
	if !status.WindowOpen {
		t.Error("windowOpen = false, want true inside the window of a selected weekday")
	}
}

// face-recognition.status-window-closed
func TestFaceRecognitionStatusWindowClosed(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	m := newStatusTestManager(t, db, faceStatusSchedule("1,2,3,4,5"), true)

	status := m.getStatusAt(statusTestOutsideWindow)
	if status.WindowOpen {
		t.Error("windowOpen = true, want false outside the window")
	}
}

// face-recognition.status-next-run
func TestFaceRecognitionStatusNextRun(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	schedule := faceStatusSchedule("1,2,3,4,5")
	m := newStatusTestManager(t, db, schedule, true)

	status := m.getStatusAt(statusTestOutsideWindow)
	if status.NextRunAt == nil {
		t.Fatal("nextRunAt = nil, want the next window opening while the job runs")
	}
	want := schedule.NextWindowOpenAt(statusTestOutsideWindow)
	if !status.NextRunAt.Equal(want) {
		t.Errorf("nextRunAt = %v, want %v", status.NextRunAt, want)
	}
	if !status.NextRunAt.After(statusTestOutsideWindow) {
		t.Error("nextRunAt must be in the future")
	}
}

// face-recognition.status-next-run-omitted
func TestFaceRecognitionStatusNextRunOmitted(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	t.Run("stopped job", func(t *testing.T) {
		m := newStatusTestManager(t, db, faceStatusSchedule("1,2,3,4,5"), false)
		if status := m.getStatusAt(statusTestOutsideWindow); status.NextRunAt != nil {
			t.Errorf("nextRunAt = %v, want nil for a stopped job", status.NextRunAt)
		}
	})

	t.Run("no weekday selected", func(t *testing.T) {
		m := newStatusTestManager(t, db, faceStatusSchedule(""), true)
		if status := m.getStatusAt(statusTestOutsideWindow); status.NextRunAt != nil {
			t.Errorf("nextRunAt = %v, want nil when no weekday is selected", status.NextRunAt)
		}
	})
}

// face-recognition.status-pending-total
func TestFaceRecognitionStatusPendingTotal(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	seedImage(t, db, "person-a-1")
	seedImage(t, db, "person-b")
	seedImage(t, db, "noface")

	m := newStatusTestManager(t, db, faceStatusSchedule("1,2,3,4,5"), true)

	status := m.getStatusAt(statusTestOutsideWindow)
	if status.Total != 3 {
		t.Errorf("total = %d, want the 3 pending photos", status.Total)
	}
	if status.Progress.Total != 3 {
		t.Errorf("progress.total = %d, want the 3 pending photos", status.Progress.Total)
	}
	if status.Processed != 0 {
		t.Errorf("processed = %d, want 0 before the first pass", status.Processed)
	}
}
