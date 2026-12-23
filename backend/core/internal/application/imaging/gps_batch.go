package imaging

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
)

// ProcessGPSResult represents the result of processing GPS for a single image path
type ProcessGPSResult struct {
	Success    bool
	Skipped    bool
	Failed     bool
	Error      error
	FailedFile string // path of the failed file (only set when Failed is true)
}

// ProcessGPSForPath processes GPS coordinates for a single image path.
// Returns the result of processing, including whether it succeeded, was skipped, or failed.
// The geolocationService should be provided to resolve location names.
func ProcessGPSForPath(
	ctx context.Context,
	path string,
	lat float64,
	lng float64,
	geoRef *uint,
	imageFileRepo repository.ImageFileRepository,
	metadataRepo repository.MetadataRepository,
	exifClient ExifClient,
	settingsLoader *helpers.SettingsLoader,
) ProcessGPSResult {
	// Check file extension
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".jpg" && ext != ".jpeg" {
		return ProcessGPSResult{
			Failed:     true,
			FailedFile: path,
			Error:      fmt.Errorf("not a JPEG file"),
		}
	}

	// Find the image file
	imageFile, err := imageFileRepo.FindByPath(path)
	if err != nil {
		return ProcessGPSResult{
			Failed:     true,
			FailedFile: path,
			Error:      err,
		}
	}

	// Get existing metadata
	existingMeta, _ := metadataRepo.FindByImageFileID(imageFile.ID)
	if existingMeta == nil {
		existingMeta = &domain.ImageMetadata{}
	}

	// Skip if already has geolocation
	if existingMeta != nil && existingMeta.GeolocationRef != nil {
		return ProcessGPSResult{
			Skipped: true,
		}
	}

	// Write GPS to EXIF
	osPath := filepath.FromSlash(path)
	if err := exifClient.WriteGPS(ctx, osPath, lat, lng, settingsLoader.AppSettings().ExifBackupDir, existingMeta); err != nil {
		return ProcessGPSResult{
			Failed:     true,
			FailedFile: path,
			Error:      err,
		}
	}

	// Enrich missing metadata
	enriched, _ := exifClient.EnrichMissingMetadata(ctx, osPath, existingMeta)

	// Update or create metadata
	if existingMeta.ID == 0 {
		newMeta := domain.ImageMetadata{
			ImageFileID:    imageFile.ID,
			GeolocationRef: geoRef,
			CameraModel:    existingMeta.CameraModel,
			LensModel:      existingMeta.LensModel,
			ISO:            existingMeta.ISO,
			Aperture:       existingMeta.Aperture,
			ShutterSpeed:   existingMeta.ShutterSpeed,
			FocalLength:    existingMeta.FocalLength,
			DateTaken:      existingMeta.DateTaken,
			Orientation:    existingMeta.Orientation,
			ColorSpace:     existingMeta.ColorSpace,
			Software:       existingMeta.Software,
		}
		if err := metadataRepo.Create(&newMeta); err != nil {
			return ProcessGPSResult{
				Failed:     true,
				FailedFile: path,
				Error:      err,
			}
		}
	} else {
		updates := map[string]interface{}{"geolocation_ref": geoRef}
		for k, v := range enriched {
			updates[k] = v
		}
		if err := metadataRepo.Update(imageFile.ID, updates); err != nil {
			return ProcessGPSResult{
				Failed:     true,
				FailedFile: path,
				Error:      err,
			}
		}
	}

	return ProcessGPSResult{
		Success: true,
	}
}
