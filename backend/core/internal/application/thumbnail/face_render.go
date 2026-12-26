package thumbnail

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"

	"github.com/deepteams/webp"
	"github.com/disintegration/imaging"
)

// RenderFaceThumbnail renders a square face crop from the image file. It maps
// the box from the raw stored frame into the upright frame the EXIF orientation
// produces, crops the square region from the upright image, and resizes it to
// maxSize.
//
// The box is expressed in the raw stored frame because face detection reads the
// stored bytes without honouring EXIF; the image itself is rotated upright
// before cropping, so the box must be normalized through the same orientation.
func RenderFaceThumbnail(imagePath string, boxX, boxY, boxW, boxH float32, orientation, maxSize, quality int, format string) ([]byte, error) {
	// Open the image file
	file, err := os.Open(imagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}
	defer func() { _ = file.Close() }()

	// Decode the image
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	// Probe the raw frame before rotating: the stored box lives in these pixels.
	rawBounds := img.Bounds()
	rawWidth, rawHeight := rawBounds.Dx(), rawBounds.Dy()

	// Apply EXIF orientation to get the upright frame
	img = applyOrientation(img, orientation)

	// Map the stored box into the upright frame the browser renders.
	boxX, boxY, boxW, boxH = NormalizeBox(orientation, rawWidth, rawHeight, boxX, boxY, boxW, boxH)

	// Get the upright image dimensions
	bounds := img.Bounds()
	imageWidth, imageHeight := bounds.Dx(), bounds.Dy()

	// Compute the square crop geometry
	crop := ComputeFaceCrop(boxX, boxY, boxW, boxH, imageWidth, imageHeight, FaceCropPadding)

	// Extract the crop region
	cropped := imaging.Crop(img, image.Rect(crop.X, crop.Y, crop.X+crop.Width, crop.Y+crop.Height))

	// Resize to maxSize (square)
	resized := imaging.Resize(cropped, maxSize, maxSize, imaging.Lanczos)

	// Encode the result
	var buf bytes.Buffer
	switch format {
	case "webp":
		if err := webp.Encode(&buf, resized, &webp.Options{Quality: float32(quality)}); err != nil {
			buf.Reset()
			if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: quality}); err != nil {
				return nil, fmt.Errorf("failed to encode face thumbnail: %w", err)
			}
		}
	case "jpeg":
		if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: quality}); err != nil {
			return nil, fmt.Errorf("failed to encode face thumbnail: %w", err)
		}
	case "png":
		if err := png.Encode(&buf, resized); err != nil {
			return nil, fmt.Errorf("failed to encode face thumbnail: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported format: %s", format)
	}

	return buf.Bytes(), nil
}
