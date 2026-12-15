package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FaceEmbeddingModel identifies the ArcFace model that produced an embedding.
const FaceEmbeddingModel = "arcface_w600k_r50"

// FaceRun stores the metadata of the last successful face recognition pass. Its
// single row records the configuration fingerprint of the faces service that
// produced the stored embeddings, so the job can detect a configuration change
// (model pack, preprocessing variant, size floors, quality gate) and invalidate
// the gallery automatically instead of mixing vectors of two configurations.
//
// The row is addressed by a fixed ID (FaceRunRowID); core never keeps a history
// of passes — only "the last successful one" is meaningful.
type FaceRun struct {
	ID uint `gorm:"primaryKey"`
	// ConfigFingerprint is the faces-service config fingerprint of the pass
	// that last succeeded. Empty before the first successful pass.
	ConfigFingerprint string `gorm:"size:64;not null;default:''"`
	// SucceededAt is when that pass completed. Zero before the first success.
	SucceededAt time.Time `json:"succeededAt"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// FaceRunRowID is the fixed primary key of the single FaceRun row.
const FaceRunRowID = 1

// TableName overrides the default GORM table name.
func (FaceRun) TableName() string { return "face_runs" }

// Face clustering strategies selected by FACES_CLUSTER_MODE.
const (
	// FacesClusterModeAuto asks the vector store for candidates when it can
	// answer nearest-neighbour queries, and clusters in memory otherwise.
	FacesClusterModeAuto = "auto"
	// FacesClusterModeStore always asks the vector store for candidates.
	FacesClusterModeStore = "store"
	// FacesClusterModeMemory keeps the in-memory all-pairs call (rollback lever).
	FacesClusterModeMemory = "memory"
)

// Person represents a cluster of faces that identify one (unnamed) person.
type Person struct {
	ID uint `gorm:"primaryKey" json:"id"`
	// Name is empty until the user renames the person; the UI falls back to a
	// localized "Person N" label.
	Name string `gorm:"default:''" json:"name"`
	// NameKey is the unique identity of Name: trimmed, internal whitespace
	// collapsed and case-folded (see PersonNameKey). It is never exposed to
	// clients and is empty for an unnamed person, so unnamed people never
	// collide. The catalog sets it through SetName on every name write and the
	// database carries a partial unique index on it (idx_people_name_key_unique,
	// created by the startup migration); no extra GORM index tag here, or the
	// column would be indexed twice.
	NameKey string `gorm:"default:''" json:"-"`
	// Manual marks a person the user created, merged or renamed. The
	// recognition job leaves manual people alone: it neither reconciles them
	// into another person nor deletes them on a full re-cluster.
	Manual bool `gorm:"not null;default:false" json:"manual"`
	// CoverFaceID points at the face used as this person's cover thumbnail.
	CoverFaceID *uint `json:"coverFaceId,omitempty"`
	// ClusterVersion marks the clustering generation that produced this
	// person. A mismatch triggers the reconcile step, which merges people that
	// one identity ended up spread over.
	ClusterVersion string    `gorm:"default:''" json:"clusterVersion"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// TableName overrides the default GORM table name.
func (Person) TableName() string { return "people" }

// PersonNameKey returns the comparison key of a person's name: the display name
// trimmed, every internal whitespace run collapsed to one space and the letters
// case-folded, so "Иван", "иван" and " Иван " all name the same person. An empty
// name yields an empty key, which marks the person as unnamed and is exempt from
// the uniqueness rule.
func PersonNameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// NormalizePersonName returns the display form and the comparison key of name.
// The display form is what people.name stores, the key is what people.name_key
// stores and what uniqueness is decided on.
func NormalizePersonName(name string) (display, key string) {
	display = strings.Join(strings.Fields(name), " ")
	return display, strings.ToLower(display)
}

// SetName stores a display name together with its comparison key, so the two
// columns can never disagree.
func (p *Person) SetName(name string) {
	display, key := NormalizePersonName(name)
	p.Name = display
	p.NameKey = key
}

// Face is a detected face on an image. A face references exactly one person
// once the background job has clustered it (PersonID == 0 means unassigned).
type Face struct {
	ID          uint `gorm:"primaryKey" json:"id"`
	ImageFileID uint `gorm:"not null;index" json:"imageFileId"`
	PersonID    uint `gorm:"not null;index;default:0" json:"personId"`
	// ManualAssignment marks a face whose person the user chose: assigned to a
	// person, detached, or carried through a merge/disband. The recognition job
	// never reassigns such a face and never clusters it again.
	ManualAssignment bool      `gorm:"not null;default:false;index" json:"manualAssignment"`
	X                float32   `json:"x"`
	Y                float32   `json:"y"`
	Width            float32   `json:"width"`
	Height           float32   `json:"height"`
	Confidence       float32   `json:"confidence"`
	// Quality is the composite quality score in [0, 1] reported by the faces
	// service at analysis time (sharpness, pose, detection confidence). Zero
	// when the service did not report one; the recognition pass then falls
	// back to Confidence.
	Quality     float32   `json:"quality"`
	EmbeddingID uint      `gorm:"default:0" json:"embeddingId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// TableName overrides the default GORM table name.
func (Face) TableName() string { return "faces" }

// PersonReference is one exemplar embedding of a person.
//
// A person keeps up to five exemplars (different ages, beards, lighting) so a
// later clustering pass can recognise the identity without re-clustering the
// whole gallery: compares against a set of modes instead of one blurry
// centroid. The medoid of the set is the reference used for merge decisions.
type PersonReference struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	PersonID  uint      `gorm:"not null;index;uniqueIndex:idx_person_references_person_face" json:"personId"`
	FaceID    uint      `gorm:"not null;uniqueIndex:idx_person_references_person_face" json:"faceId"`
	Dimension int       `gorm:"not null" json:"dimension"`
	Embedding string    `gorm:"type:halfvec(512);not null" json:"-"`
	Quality   float32   `gorm:"default:0" json:"quality"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TableName overrides the default GORM table name.
func (PersonReference) TableName() string { return "person_references" }

// ParseEmbedding parses a pgvector literal ("[0.1,0.2]") into a float32 vector.
func ParseEmbedding(value string) ([]float32, error) {
	trimmed := strings.TrimSpace(value)
	trimmed = strings.TrimPrefix(trimmed, "[")
	trimmed = strings.TrimSuffix(trimmed, "]")
	if trimmed == "" {
		return nil, nil
	}
	parts := strings.Split(trimmed, ",")
	vector := make([]float32, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.ParseFloat(strings.TrimSpace(part), 32)
		if err != nil {
			return nil, fmt.Errorf("parse embedding component %q: %w", part, err)
		}
		vector = append(vector, float32(number))
	}
	return vector, nil
}

// FormatEmbedding renders a float32 vector as a pgvector literal.
func FormatEmbedding(vector []float32) string {
	parts := make([]string, len(vector))
	for index, value := range vector {
		parts[index] = strconv.FormatFloat(float64(value), 'f', -1, 32)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// FaceEmbedding stores the pgvector halfvec embedding of a detected face.
//
// The column is declared with its dimension on purpose: pgvector's HNSW index
// rejects an unconstrained “halfvec“ column ("column does not have
// dimensions"), and the kNN candidate query depends on that index.
type FaceEmbedding struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	FaceID    uint      `gorm:"not null;index" json:"faceId"`
	Dimension int       `gorm:"not null" json:"dimension"`
	Embedding string    `gorm:"type:halfvec(512);not null" json:"-"`
	Model     string    `gorm:"default:''" json:"model"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TableName overrides the default GORM table name.
func (FaceEmbedding) TableName() string { return "face_embeddings" }
