package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	recognition "github.com/flashbacks/core/internal/application/faces"
	catalogpeople "github.com/flashbacks/core/internal/application/people"
	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/interfaces/dto"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
	"github.com/flashbacks/core/internal/interfaces/i18n"
	"github.com/flashbacks/core/internal/testutil"
	"github.com/flashbacks/core/internal/testutil/mocks"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newFacesTestServer builds a Server wired for the people/faces handlers.
func newFacesTestServer(t *testing.T) (*Server, *gorm.DB, func()) {
	t.Helper()
	db, cleanup := testutil.NewTestDB(t)
	i18nSvc, err := i18n.NewService()
	require.NoError(t, err)

	personRepo := repository.NewPersonRepository(db)
	faceRepo := repository.NewFaceRepository(db)
	imageRepo := repository.NewImageFileRepository(db)
	referenceRepo := repository.NewPersonReferenceRepository(db)

	svc := &Server{
		db:             db,
		i18n:           i18nSvc,
		personRepo:     personRepo,
		faceRepo:       faceRepo,
		imageFileRepo:  imageRepo,
		peopleCatalog:  catalogpeople.NewCatalog(db, personRepo, faceRepo, referenceRepo, imageRepo),
		settingsLoader: helpers.NewSettingsLoader(db),
		scheduleRepo:   repository.NewScheduleRepository(db),
	}
	return svc, db, cleanup
}

func serveHandlerWithParam(h gin.HandlerFunc, method, target string, paramName, paramValue string, body any) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			panic("failed to encode request body: " + err.Error())
		}
	}
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = req
	if paramName != "" {
		ctx.Params = gin.Params{{Key: paramName, Value: paramValue}}
	}
	h(ctx)
	return w
}

// TestHandleGetPeople_ListsWithCoverAndCount guards the people listing endpoint.
func TestHandleGetPeople_ListsWithCoverAndCount(t *testing.T) {
	svc, db, cleanup := newFacesTestServer(t)
	defer cleanup()

	person := domain.Person{CoverFaceID: nil}
	require.NoError(t, svc.personRepo.Create(&person))
	img1 := testutil.SeedImageFile(t, db, "/gallery/p1.jpg", "h1", 10)
	img2 := testutil.SeedImageFile(t, db, "/gallery/p2.jpg", "h2", 20)
	face1 := domain.Face{ImageFileID: img1.ID, X: 1, Y: 2, Width: 3, Height: 4, Confidence: 0.9}
	face2 := domain.Face{ImageFileID: img2.ID, X: 5, Y: 6, Width: 7, Height: 8, Confidence: 0.8}
	require.NoError(t, svc.faceRepo.Create(&face1))
	require.NoError(t, svc.faceRepo.Create(&face2))
	require.NoError(t, svc.faceRepo.SetPersonID(face1.ID, person.ID))
	require.NoError(t, svc.faceRepo.SetPersonID(face2.ID, person.ID))
	require.NoError(t, svc.personRepo.Save(&domain.Person{ID: person.ID, CoverFaceID: &face1.ID}))

	w := serveHandler(svc.handleGetPeople, http.MethodGet, "/api/people", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var resp dto.PeopleResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.People, 1)
	require.Equal(t, 2, resp.People[0].PhotoCount)
	require.NotEmpty(t, resp.People[0].CoverThumbnail)
}

// TestHandleGetPeoplePhotoCount guards the distinct photo-count endpoint:
// overlapping people count shared photos once, unknown ids are rejected, and
// an over-long id list is rejected.
func TestHandleGetPeoplePhotoCount(t *testing.T) {
	svc, db, cleanup := newFacesTestServer(t)
	defer cleanup()

	anna := domain.Person{Name: "Anna"}
	boris := domain.Person{Name: "Boris"}
	require.NoError(t, svc.personRepo.Create(&anna))
	require.NoError(t, svc.personRepo.Create(&boris))

	shared := testutil.SeedImageFile(t, db, "/gallery/shared.jpg", "h-shared", 10)
	annaOnly := testutil.SeedImageFile(t, db, "/gallery/anna.jpg", "h-anna", 20)
	require.NoError(t, svc.faceRepo.Create(&domain.Face{ImageFileID: shared.ID, PersonID: anna.ID}))
	require.NoError(t, svc.faceRepo.Create(&domain.Face{ImageFileID: shared.ID, PersonID: boris.ID}))
	require.NoError(t, svc.faceRepo.Create(&domain.Face{ImageFileID: annaOnly.ID, PersonID: anna.ID}))

	// Overlapping people: 2 distinct photos (shared + anna-only).
	w := serveHandler(svc.handleGetPeoplePhotoCount, http.MethodGet, "/api/people/photo-count?ids="+strconv.FormatUint(uint64(anna.ID), 10)+","+strconv.FormatUint(uint64(boris.ID), 10), nil)
	require.Equal(t, http.StatusOK, w.Code)
	var resp dto.PeoplePhotoCountResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, 2, resp.Count)

	// Unknown id is a validation error.
	w = serveHandler(svc.handleGetPeoplePhotoCount, http.MethodGet, "/api/people/photo-count?ids=999999", nil)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// Non-numeric id is a validation error.
	w = serveHandler(svc.handleGetPeoplePhotoCount, http.MethodGet, "/api/people/photo-count?ids=abc", nil)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// Duplicate ids are a validation error.
	dup := strconv.FormatUint(uint64(anna.ID), 10)
	w = serveHandler(svc.handleGetPeoplePhotoCount, http.MethodGet, "/api/people/photo-count?ids="+dup+","+dup, nil)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// Empty ids parameter is a validation error.
	w = serveHandler(svc.handleGetPeoplePhotoCount, http.MethodGet, "/api/people/photo-count", nil)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// Over-long id list is a validation error.
	many := make([]string, MaxPeoplePhotoCountIDs+1)
	for i := range many {
		many[i] = strconv.FormatUint(uint64(anna.ID), 10)
	}
	w = serveHandler(svc.handleGetPeoplePhotoCount, http.MethodGet, "/api/people/photo-count?ids="+strings.Join(many, ","), nil)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestHandleGetPersonSuggestions_ListsNamedOnly guards GET
// /api/people/suggestions: the rename dialog gets the named people only, and a
// named person without photos is left out just like in the full listing.
func TestHandleGetPersonSuggestions_ListsNamedOnly(t *testing.T) {
	svc, db, cleanup := newFacesTestServer(t)
	defer cleanup()

	named := domain.Person{Name: "Anna"}
	unnamed := domain.Person{}
	photoless := domain.Person{Name: "Борис"}
	for _, person := range []*domain.Person{&named, &unnamed, &photoless} {
		require.NoError(t, svc.personRepo.Create(person))
	}

	img := testutil.SeedImageFile(t, db, "/gallery/p1.jpg", "h1", 10)
	for index, person := range []*domain.Person{&named, &unnamed} {
		face := domain.Face{ImageFileID: img.ID, X: float32(index), Y: 1, Width: 3, Height: 4, Confidence: 0.9}
		require.NoError(t, svc.faceRepo.Create(&face))
		require.NoError(t, svc.faceRepo.SetPersonID(face.ID, person.ID))
	}

	w := serveHandler(svc.handleGetPersonSuggestions, http.MethodGet, "/api/people/suggestions", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var resp dto.PeopleResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.People, 1)
	require.Equal(t, "Anna", resp.People[0].Name)
	require.Equal(t, 1, resp.People[0].PhotoCount)
}

// TestHandleGetPersonPhotos_Paginated guards the person photos endpoint.
func TestHandleGetPersonPhotos_Paginated(t *testing.T) {
	svc, db, cleanup := newFacesTestServer(t)
	defer cleanup()

	person := domain.Person{}
	require.NoError(t, svc.personRepo.Create(&person))
	for i := 0; i < 3; i++ {
		img := testutil.SeedImageFile(t, db, "/gallery/p"+string(rune('a'+i))+".jpg", "hash"+string(rune('0'+i)), int64(i))
		face := domain.Face{ImageFileID: img.ID, X: 0, Y: 0, Width: 1, Height: 1, Confidence: 0.9}
		require.NoError(t, svc.faceRepo.Create(&face))
		require.NoError(t, svc.faceRepo.SetPersonID(face.ID, person.ID))
	}

	w := serveHandlerWithParam(svc.handleGetPersonPhotos, http.MethodGet, "/api/people/1/photos?page=1&pageSize=2", "id", "1", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var resp dto.PersonPhotosResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, 3, resp.TotalImages)
	require.Len(t, resp.Images, 2)
	require.True(t, resp.HasNextPage)
}

// TestHandleFacesSettingsPersisted guards that face recognition settings are
// persisted through the LLM settings update path.
func TestHandleFacesSettingsPersisted(t *testing.T) {
	svc, _, cleanup := newFacesTestServer(t)
	defer cleanup()

	enabled := true
	days := "1,3"
	startHour := 22
	endHour := 7
	w := serveHandler(svc.handleUpdateLlmSettings, http.MethodPut, "/api/llm/settings", dto.UpdateLlmSettingsRequest{
		FaceRecognitionEnabled:   &enabled,
		FaceRecognitionDays:      &days,
		FaceRecognitionStartHour: &startHour,
		FaceRecognitionEndHour:   &endHour,
	})
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	schedule := svc.settingsLoader.Schedule(domain.ScheduleFaceRecognition)
	require.True(t, schedule.Enabled)
	require.Equal(t, "1,3", schedule.Days)
	require.Equal(t, 22, schedule.StartHour)
	require.Equal(t, 7, schedule.EndHour)
}

// newImageFacesServer builds the faces test server with gallery access, so the
// per-image faces handler can verify the requested path.
func newImageFacesServer(t *testing.T) (*Server, *gorm.DB, func()) {
	t.Helper()
	svc, db, cleanup := newFacesTestServer(t)
	svc.galleryAccess = helpers.NewGalleryAccess(db)
	testutil.SeedGalleryFolder(t, db, "/gallery")
	return svc, db, cleanup
}

// TestHandleGetImageFaces_ListsDetectedFaces guards that the endpoint answers one
// entry per detected face on the requested image.
func TestHandleGetImageFaces_ListsDetectedFaces(t *testing.T) {
	svc, db, cleanup := newImageFacesServer(t)
	defer cleanup()

	img := testutil.SeedImageFile(t, db, "/gallery/group.jpg", "h1", 10)
	first := domain.Face{ImageFileID: img.ID, X: 1, Y: 2, Width: 3, Height: 4, Confidence: 0.9}
	second := domain.Face{ImageFileID: img.ID, X: 5, Y: 6, Width: 7, Height: 8, Confidence: 0.8}
	require.NoError(t, svc.faceRepo.Create(&first))
	require.NoError(t, svc.faceRepo.Create(&second))

	w := serveHandler(svc.handleGetImageFaces, http.MethodGet, "/api/image-faces?path=/gallery/group.jpg", nil)
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	var resp dto.ImageFacesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Faces, 2)
	require.Equal(t, first.ID, resp.Faces[0].ID)
	require.Equal(t, second.ID, resp.Faces[1].ID)
}

// TestHandleGetImageFaces_ReportsPersonName guards that a clustered face reports
// the person it belongs to, name included.
func TestHandleGetImageFaces_ReportsPersonName(t *testing.T) {
	svc, db, cleanup := newImageFacesServer(t)
	defer cleanup()

	person := domain.Person{Name: "Anna"}
	require.NoError(t, svc.personRepo.Create(&person))
	img := testutil.SeedImageFile(t, db, "/gallery/anna.jpg", "h2", 20)
	face := domain.Face{ImageFileID: img.ID, X: 1, Y: 1, Width: 2, Height: 2, Confidence: 0.95}
	require.NoError(t, svc.faceRepo.Create(&face))
	require.NoError(t, svc.faceRepo.SetPersonID(face.ID, person.ID))

	w := serveHandler(svc.handleGetImageFaces, http.MethodGet, "/api/image-faces?path=/gallery/anna.jpg", nil)
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	var resp dto.ImageFacesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Faces, 1)
	require.Equal(t, person.ID, resp.Faces[0].PersonID)
	require.Equal(t, "Anna", resp.Faces[0].PersonName)
}

// TestHandleGetImageFaces_UnassignedFaceHasNoPerson guards the noise case: a face
// no person claims reports person id 0, which the client draws unnumbered.
func TestHandleGetImageFaces_UnassignedFaceHasNoPerson(t *testing.T) {
	svc, db, cleanup := newImageFacesServer(t)
	defer cleanup()

	img := testutil.SeedImageFile(t, db, "/gallery/crowd.jpg", "h3", 30)
	face := domain.Face{ImageFileID: img.ID, X: 1, Y: 1, Width: 2, Height: 2, Confidence: 0.7}
	require.NoError(t, svc.faceRepo.Create(&face))

	w := serveHandler(svc.handleGetImageFaces, http.MethodGet, "/api/image-faces?path=/gallery/crowd.jpg", nil)
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	var resp dto.ImageFacesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Faces, 1)
	require.Zero(t, resp.Faces[0].PersonID)
	require.Empty(t, resp.Faces[0].PersonName)
}

// TestHandleGetImageFaces_NormalizesExifOrientation guards the overlay frame: a
// face stored in the raw pixels of a rotated photo is reported in the upright
// frame the browser renders, so its box lands on the face instead of beside it.
func TestHandleGetImageFaces_NormalizesExifOrientation(t *testing.T) {
	svc, db, cleanup := newFacesTestServer(t)
	defer cleanup()

	dir := t.TempDir()
	path := filepath.Join(dir, "portrait.jpg")
	// Stored as 400x200 landscape pixels with EXIF orientation 6: the browser
	// shows the photo as a 200x400 portrait.
	testutil.WriteJPEGWithOrientation(t, path, 400, 200, 6)

	svc.galleryAccess = helpers.NewGalleryAccess(db)
	testutil.SeedGalleryFolder(t, db, dir)

	img := testutil.SeedImageFile(t, db, path, "h6", 60)
	// A face in the upper-left area of the stored pixels.
	face := domain.Face{ImageFileID: img.ID, X: 40, Y: 20, Width: 100, Height: 50, Confidence: 0.9}
	require.NoError(t, svc.faceRepo.Create(&face))

	request := "/api/image-faces?path=" + url.QueryEscape(path)
	w := serveHandler(svc.handleGetImageFaces, http.MethodGet, request, nil)
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	var resp dto.ImageFacesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Faces, 1)
	// A 90° clockwise rotation moves the box to the middle-right of the upright
	// frame and swaps its sides.
	require.InDelta(t, 130, resp.Faces[0].X, 0.01)
	require.InDelta(t, 40, resp.Faces[0].Y, 0.01)
	require.InDelta(t, 50, resp.Faces[0].Width, 0.01)
	require.InDelta(t, 100, resp.Faces[0].Height, 0.01)
}

// TestHandleGetImageFaces_EmptyWithoutFaces guards that an image the analyser
// found no faces on answers an empty list rather than an error.
func TestHandleGetImageFaces_EmptyWithoutFaces(t *testing.T) {
	svc, db, cleanup := newImageFacesServer(t)
	defer cleanup()

	testutil.SeedImageFile(t, db, "/gallery/landscape.jpg", "h4", 40)

	w := serveHandler(svc.handleGetImageFaces, http.MethodGet, "/api/image-faces?path=/gallery/landscape.jpg", nil)
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	var resp dto.ImageFacesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Empty(t, resp.Faces)
}

// TestHandleFacesStart_JobStarted guards that launching face recognition
// reports the job as running.
func TestHandleFacesStart_JobStarted(t *testing.T) {
	svc, db, cleanup := newFacesTestServer(t)
	defer cleanup()

	manager := recognition.NewManager(db, &mocks.MockFacesClient{})
	svc.faceRecognition = manager
	defer manager.Stop()

	w := serveHandler(svc.handleStartFaces, http.MethodPost, "/api/faces/start", nil)
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	w = serveHandler(svc.handleGetFacesStatus, http.MethodGet, "/api/faces/status", nil)
	require.Equal(t, http.StatusOK, w.Code)

	var status dto.FaceStatusResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &status))
	require.True(t, status.Running)
	// The default schedule is armed (weekdays selected), so a running job maps
	// the next window opening through to the response.
	require.NotNil(t, status.NextRunAt, "a running job on an armed schedule must report nextRunAt")
}

// countingPersonRepo counts FindByID calls so a test can assert the
// request-scoped name cache resolves a person once, not once per face.
type countingPersonRepo struct {
	repository.PersonRepository
	calls map[uint]int
}

func (r *countingPersonRepo) FindByID(id uint) (*domain.Person, error) {
	r.calls[id]++
	return r.PersonRepository.FindByID(id)
}

// TestPersonName_ResolvedOncePerRequest guards the request-scoped person name
// cache: a group photo repeats the same people across several faces, and each
// name must cost one lookup per request.
func TestPersonName_ResolvedOncePerRequest(t *testing.T) {
	svc, _, cleanup := newFacesTestServer(t)
	defer cleanup()

	person := domain.Person{Name: "Anna"}
	require.NoError(t, svc.personRepo.Create(&person))

	counter := &countingPersonRepo{PersonRepository: svc.personRepo, calls: map[uint]int{}}
	svc.personRepo = counter

	names := make(map[uint]string)
	for i := 0; i < 3; i++ {
		require.Equal(t, "Anna", svc.personName(names, person.ID))
	}
	require.Equal(t, 1, counter.calls[person.ID], "the name must be resolved once per request")

	// An unnamed face costs nothing.
	require.Equal(t, "", svc.personName(names, 0))
	require.Len(t, counter.calls, 1)
}

// TestPersonName_FreshRequestSeesRename guards that the name cache is scoped to
// one request: a rename is visible to the next request because it starts with
// an empty map.
func TestPersonName_FreshRequestSeesRename(t *testing.T) {
	svc, _, cleanup := newFacesTestServer(t)
	defer cleanup()

	person := domain.Person{Name: "Anna"}
	require.NoError(t, svc.personRepo.Create(&person))

	counter := &countingPersonRepo{PersonRepository: svc.personRepo, calls: map[uint]int{}}
	svc.personRepo = counter

	require.Equal(t, "Anna", svc.personName(make(map[uint]string), person.ID))

	require.NoError(t, svc.personRepo.Save(&domain.Person{ID: person.ID, Name: "Anna Petrova"}))
	require.Equal(t, "Anna Petrova", svc.personName(make(map[uint]string), person.ID))
	require.Equal(t, 2, counter.calls[person.ID], "each request must resolve the current name")
}
