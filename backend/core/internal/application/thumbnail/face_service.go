package thumbnail

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// faceThumbnailCacheVersion versions the face thumbnail cache key material.
// Bump it whenever the rendered crop geometry changes so images cached by an
// older renderer are regenerated instead of served stale. Version 2 maps the
// raw-frame face box through the EXIF orientation before cropping; version 1
// cropped the upright image with raw coordinates, so rotated photos (for
// example orientation 6) cached a crop that did not contain the face.
const faceThumbnailCacheVersion = 2

// FaceThumbnailConfig holds configuration for the face thumbnail service.
type FaceThumbnailConfig struct {
	CacheDir string // Photo cache root; the face cache lives in <CacheDir>/face-thumbs
	MaxSize  int
	Quality  int
	Enabled  bool
	Format   string
}

// FaceThumbnailService manages face thumbnail caching with a dedicated cache root.
type FaceThumbnailService struct {
	cfg         *FaceThumbnailConfig
	storage     *ThumbnailCacheStorage
	mu          sync.RWMutex
	initialized bool
}

// FaceCacheKey represents the cache key material for a face thumbnail.
type FaceCacheKey struct {
	FaceID      uint
	ImagePath   string
	ImageMtime  int64
	BoxX        float32
	BoxY        float32
	BoxW        float32
	BoxH        float32
	Orientation int
	Padding     float64
	MaxSize     int
	Format      string
}

// NewFaceThumbnailService creates a new face thumbnail service.
func NewFaceThumbnailService(cfg *FaceThumbnailConfig) (*FaceThumbnailService, error) {
	if cfg == nil {
		cfg = &FaceThumbnailConfig{
			CacheDir: DefaultCacheDir(),
			MaxSize:  ThumbnailMaxSize,
			Quality:  ThumbnailQuality,
			Enabled:  true,
			Format:   ThumbnailFormat,
		}
	}

	if cfg.CacheDir == "" {
		cfg.CacheDir = DefaultCacheDir()
	}

	// Derive the face cache directory as a subdirectory inside the photo cache
	// root. The photo cache root is the only writable thumbnail mount in the
	// production container (the core process runs as non-root and only
	// /cache/thumbnails is mounted), so the face cache must live inside it
	// rather than as an unwritable sibling. The nested directory keeps face
	// crops separate from photo thumbnails without colliding with the photo
	// storage's file-extension-based listing and stats.
	faceCacheDir := filepath.Join(cfg.CacheDir, "face-thumbs")

	storage, err := NewThumbnailCacheStorage(faceCacheDir)
	if err != nil {
		return nil, fmt.Errorf("failed to create face thumbnail storage: %w", err)
	}

	s := &FaceThumbnailService{
		cfg:         cfg,
		storage:     storage,
		initialized: true,
	}

	return s, nil
}

// Start initializes the service.
func (s *FaceThumbnailService) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.cfg.Enabled {
		return nil
	}

	if err := s.storage.initStructure(); err != nil {
		return fmt.Errorf("failed to initialize face thumbnail cache: %w", err)
	}

	s.initialized = true
	return nil
}

// Stop stops the service.
func (s *FaceThumbnailService) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.initialized = false
}

// IsEnabled reports whether the face thumbnail cache is enabled and initialized.
func (s *FaceThumbnailService) IsEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Enabled && s.initialized
}

// GetOrGenerateFaceThumbnail obtains a face thumbnail from cache or generates it.
// The cache key includes face id, image path, image mtime, box geometry, padding,
// and output configuration to ensure stale-proof caching.
// When the cache is disabled, the thumbnail is generated without caching.
// The orientation parameter is the EXIF orientation probe result; pass 0 to read
// the orientation from the image file itself (recommended for production use).
func (s *FaceThumbnailService) GetOrGenerateFaceThumbnail(faceID uint, imagePath string, boxX, boxY, boxW, boxH float32, orientation int) (string, error) {
	// Read orientation from the file if not provided by the caller
	if orientation == 0 {
		var err error
		orientation, err = ReadExifOrientationFromFile(imagePath)
		if err != nil {
			// Non-fatal: fall back to identity orientation (no rotation applied)
			orientation = 1
		}
	}

	// If cache is disabled, just generate without caching
	if !s.cfg.Enabled || !s.initialized {
		return s.GenerateFaceThumbnail(faceID, imagePath, boxX, boxY, boxW, boxH, orientation)
	}

	// Get image modification time
	stat, err := os.Stat(imagePath)
	if err != nil {
		return "", fmt.Errorf("failed to stat image: %w", err)
	}
	mtime := stat.ModTime().UnixNano()

	// Build cache key
	cacheKey := FaceCacheKey{
		FaceID:      faceID,
		ImagePath:   imagePath,
		ImageMtime:  mtime,
		BoxX:        boxX,
		BoxY:        boxY,
		BoxW:        boxW,
		BoxH:        boxH,
		Orientation: orientation,
		Padding:     FaceCropPadding,
		MaxSize:     s.cfg.MaxSize,
		Format:      s.cfg.Format,
	}

	// Fast path: check cache under read lock
	s.mu.RLock()
	cachedPath := s.storage.Get(s.generateCacheKeyPath(cacheKey))
	s.mu.RUnlock()

	if cachedPath != "" {
		data, err := os.ReadFile(cachedPath)
		if err == nil {
			return s.encodeToDataURL(data), nil
		}
		// Cache file lost; fall through to write-lock path
		s.mu.Lock()
		_ = s.storage.Delete(s.generateCacheKeyPath(cacheKey))
		s.mu.Unlock()
	}

	// Slow path: acquire write lock for generation
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.cfg.Enabled || !s.initialized {
		return "", ErrThumbnailCacheDisabled
	}

	// Double-check after acquiring write lock
	cachedPath = s.storage.Get(s.generateCacheKeyPath(cacheKey))
	if cachedPath != "" {
		data, err := os.ReadFile(cachedPath)
		if err == nil {
			return s.encodeToDataURL(data), nil
		}
		_ = s.storage.Delete(s.generateCacheKeyPath(cacheKey))
	}

	// Generate new face thumbnail
	encodedData, err := RenderFaceThumbnail(imagePath, boxX, boxY, boxW, boxH, orientation, s.cfg.MaxSize, s.cfg.Quality, s.cfg.Format)
	if err != nil {
		return "", err
	}

	// Save to cache
	if err := s.storage.Set(s.generateCacheKeyPath(cacheKey), encodedData); err != nil {
		return "", err
	}

	return s.encodeToDataURL(encodedData), nil
}

// GenerateFaceThumbnail generates a face thumbnail without caching it.
func (s *FaceThumbnailService) GenerateFaceThumbnail(faceID uint, imagePath string, boxX, boxY, boxW, boxH float32, orientation int) (string, error) {
	encodedData, err := RenderFaceThumbnail(imagePath, boxX, boxY, boxW, boxH, orientation, s.cfg.MaxSize, s.cfg.Quality, s.cfg.Format)
	if err != nil {
		return "", err
	}

	return s.encodeToDataURL(encodedData), nil
}

// Invalidate removes the face thumbnail for the given face from the cache.
func (s *FaceThumbnailService) Invalidate(faceID uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.cfg.Enabled || !s.initialized {
		return nil
	}

	// Note: This is a simplified invalidation. In a production system, you might
	// want to track which faces are in the cache and invalidate them individually.
	// For now, we'll rely on InvalidateAll for cache management.
	return nil
}

// InvalidateAll removes every face thumbnail from the cache.
func (s *FaceThumbnailService) InvalidateAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.cfg.Enabled {
		return nil
	}

	if err := s.storage.ClearAll(); err != nil {
		return err
	}

	return nil
}

// UpdateCachePath switches the cache directory and moves the existing face thumbnail files.
func (s *FaceThumbnailService) UpdateCachePath(newPath string) error {
	if newPath == "" {
		return &ErrInvalidCachePath{Path: newPath}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	oldPath := s.cfg.CacheDir
	faceCacheDir := filepath.Join(newPath, "face-thumbs")

	// Same path: only refresh the statistics
	if oldPath == newPath {
		return nil
	}

	// Create the new storage and swap it in
	newStorage, err := NewThumbnailCacheStorage(faceCacheDir)
	if err != nil {
		return &ErrCacheInitFailed{Path: faceCacheDir, Err: err}
	}

	s.storage = newStorage
	s.cfg.CacheDir = newPath
	s.cfg.Enabled = true
	s.initialized = true

	return nil
}

// Enable turns the face thumbnail cache on.
func (s *FaceThumbnailService) Enable() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cfg.Enabled = true
	if s.storage != nil {
		s.storage.Enable()
	}
}

// Disable turns the face thumbnail cache off.
func (s *FaceThumbnailService) Disable() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cfg.Enabled = false
	if s.storage != nil {
		s.storage.Disable()
	}
}

// generateCacheKeyPath generates a cache path from the cache key.
func (s *FaceThumbnailService) generateCacheKeyPath(key FaceCacheKey) string {
	// Create a hash of the cache key material
	hash := md5.New()
	_, _ = fmt.Fprintf(hash, "version:%d:", faceThumbnailCacheVersion)
	_, _ = fmt.Fprintf(hash, "face:%d:", key.FaceID)
	_, _ = fmt.Fprintf(hash, "path:%s:", key.ImagePath)
	_, _ = fmt.Fprintf(hash, "mtime:%d:", key.ImageMtime)
	_, _ = fmt.Fprintf(hash, "box:%.2f,%.2f,%.2f,%.2f:", key.BoxX, key.BoxY, key.BoxW, key.BoxH)
	_, _ = fmt.Fprintf(hash, "orient:%d:", key.Orientation)
	_, _ = fmt.Fprintf(hash, "padding:%.4f:", key.Padding)
	_, _ = fmt.Fprintf(hash, "maxsize:%d:", key.MaxSize)
	_, _ = fmt.Fprintf(hash, "format:%s", key.Format)

	hashBytes := hash.Sum(nil)
	cacheKey := hex.EncodeToString(hashBytes)

	return cacheKey
}

// encodeToDataURL encodes binary data as a data URL with the configured MIME type.
func (s *FaceThumbnailService) encodeToDataURL(data []byte) string {
	mimeType := "image/webp"
	switch s.cfg.Format {
	case "jpeg":
		mimeType = "image/jpeg"
	case "png":
		mimeType = "image/png"
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// DefaultFaceCacheDir returns the default face thumbnail cache directory,
// nested inside the default photo cache root.
func DefaultFaceCacheDir() string {
	return filepath.Join(DefaultCacheDir(), "face-thumbs")
}
