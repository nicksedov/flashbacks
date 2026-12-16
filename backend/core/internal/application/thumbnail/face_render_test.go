package thumbnail

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/flashbacks/core/internal/testutil"
)

// TestRenderFaceThumbnail_WithOrientation6 verifies that a face thumbnail
// rendered from an image with EXIF Orientation 6 (90° clockwise rotation) maps
// the face box correctly to the upright frame.
func TestRenderFaceThumbnail_WithOrientation6(t *testing.T) {
	dir := t.TempDir()

	// Create a 400×200 landscape image with orientation 6 (portrait upright)
	// The stored image is 400 wide × 200 tall, but after 90° rotation it becomes
	// 200 wide × 400 tall in the upright frame.
	imagePath := filepath.Join(dir, "test_orient6.jpg")
	testutil.WriteJPEGWithOrientation(t, imagePath, 400, 200, 6)

	// Face box in the raw frame (400×200): a 50×50 box at (100, 50)
	// After orientation 6 mapping, this becomes a 50×50 box at (150, 100) in the
	// upright frame (200×400).
	boxX, boxY, boxW, boxH := float32(100), float32(50), float32(50), float32(50)

	// Render the face thumbnail
	data, err := RenderFaceThumbnail(imagePath, boxX, boxY, boxW, boxH, 6, 128, 80, "jpeg")
	if err != nil {
		t.Fatalf("RenderFaceThumbnail failed: %v", err)
	}

	// Verify the output is a valid JPEG
	if len(data) == 0 {
		t.Fatal("RenderFaceThumbnail returned empty data")
	}

	// Decode the result to verify it's a valid image
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("failed to decode rendered thumbnail: %v", err)
	}

	// The result should be 128×128 (maxSize)
	bounds := img.Bounds()
	if bounds.Dx() != 128 || bounds.Dy() != 128 {
		t.Fatalf("rendered thumbnail size = %dx%d, want 128x128", bounds.Dx(), bounds.Dy())
	}
}

// TestRenderFaceThumbnail_WithoutOrientation verifies that a face thumbnail
// rendered from an image without EXIF orientation works correctly.
func TestRenderFaceThumbnail_WithoutOrientation(t *testing.T) {
	dir := t.TempDir()

	// Create a 300×300 square image without orientation tag
	imagePath := filepath.Join(dir, "test_plain.jpg")
	testutil.WriteJPEGWithOrientation(t, imagePath, 300, 300, 0)

	// Face box: 100×100 at (100, 100)
	boxX, boxY, boxW, boxH := float32(100), float32(100), float32(100), float32(100)

	// Render the face thumbnail
	data, err := RenderFaceThumbnail(imagePath, boxX, boxY, boxW, boxH, 1, 128, 80, "jpeg")
	if err != nil {
		t.Fatalf("RenderFaceThumbnail failed: %v", err)
	}

	// Verify the output is a valid JPEG
	if len(data) == 0 {
		t.Fatal("RenderFaceThumbnail returned empty data")
	}

	// Decode the result to verify it's a valid image
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("failed to decode rendered thumbnail: %v", err)
	}

	// The result should be 128×128 (maxSize)
	bounds := img.Bounds()
	if bounds.Dx() != 128 || bounds.Dy() != 128 {
		t.Fatalf("rendered thumbnail size = %dx%d, want 128x128", bounds.Dx(), bounds.Dy())
	}
}

// TestRenderFaceThumbnail_EdgeCase verifies that rendering works when the face
// is near an edge and the crop must shift inward.
func TestRenderFaceThumbnail_EdgeCase(t *testing.T) {
	dir := t.TempDir()

	// Create a 200×200 image
	imagePath := filepath.Join(dir, "test_edge.jpg")
	testutil.WriteJPEGWithOrientation(t, imagePath, 200, 200, 0)

	// Face box: 80×80 at (10, 10) - near the top-left corner
	// The square crop would be 108×108, which overhangs the edge
	boxX, boxY, boxW, boxH := float32(10), float32(10), float32(80), float32(80)

	// Render the face thumbnail
	data, err := RenderFaceThumbnail(imagePath, boxX, boxY, boxW, boxH, 1, 128, 80, "jpeg")
	if err != nil {
		t.Fatalf("RenderFaceThumbnail failed: %v", err)
	}

	// Verify the output is valid
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("failed to decode rendered thumbnail: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 128 || bounds.Dy() != 128 {
		t.Fatalf("rendered thumbnail size = %dx%d, want 128x128", bounds.Dx(), bounds.Dy())
	}
}

// TestRenderFaceThumbnail_MissingFile verifies that rendering fails gracefully
// when the image file does not exist.
func TestRenderFaceThumbnail_MissingFile(t *testing.T) {
	_, err := RenderFaceThumbnail("/nonexistent/path.jpg", 0, 0, 100, 100, 1, 128, 80, "jpeg")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

// TestRenderFaceThumbnail_InvalidFormat verifies that rendering fails for
// unsupported output formats.
func TestRenderFaceThumbnail_InvalidFormat(t *testing.T) {
	dir := t.TempDir()

	imagePath := filepath.Join(dir, "test_format.jpg")
	testutil.WriteJPEGWithOrientation(t, imagePath, 200, 200, 0)

	_, err := RenderFaceThumbnail(imagePath, 50, 50, 50, 50, 1, 128, 80, "tiff")
	if err == nil {
		t.Fatal("expected error for unsupported format, got nil")
	}
}

// TestRenderFaceThumbnail_TinyImage verifies that rendering works when the image
// is smaller than the computed crop square.
func TestRenderFaceThumbnail_TinyImage(t *testing.T) {
	dir := t.TempDir()

	// Create a 50×50 image (smaller than the 135×135 crop for a 100×100 face)
	imagePath := filepath.Join(dir, "test_tiny.jpg")
	testutil.WriteJPEGWithOrientation(t, imagePath, 50, 50, 0)

	// Face box: 40×40 at (5, 5)
	boxX, boxY, boxW, boxH := float32(5), float32(5), float32(40), float32(40)

	// Render the face thumbnail
	data, err := RenderFaceThumbnail(imagePath, boxX, boxY, boxW, boxH, 1, 128, 80, "jpeg")
	if err != nil {
		t.Fatalf("RenderFaceThumbnail failed: %v", err)
	}

	// Verify the output is valid
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("failed to decode rendered thumbnail: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 128 || bounds.Dy() != 128 {
		t.Fatalf("rendered thumbnail size = %dx%d, want 128x128", bounds.Dx(), bounds.Dy())
	}
}

// TestRenderFaceThumbnail_AllFormats verifies that all supported output formats
// work correctly.
func TestRenderFaceThumbnail_AllFormats(t *testing.T) {
	dir := t.TempDir()

	imagePath := filepath.Join(dir, "test_formats.jpg")
	testutil.WriteJPEGWithOrientation(t, imagePath, 200, 200, 0)

	formats := []string{"jpeg", "png", "webp"}
	for _, format := range formats {
		t.Run(format, func(t *testing.T) {
			data, err := RenderFaceThumbnail(imagePath, 50, 50, 50, 50, 1, 128, 80, format)
			if err != nil {
				t.Fatalf("RenderFaceThumbnail with format %s failed: %v", format, err)
			}

			if len(data) == 0 {
				t.Fatalf("RenderFaceThumbnail returned empty data for format %s", format)
			}

			// Verify it's a valid image
			_, _, err = image.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("failed to decode rendered thumbnail for format %s: %v", format, err)
			}
		})
	}
}

// TestRenderFaceThumbnail_IntegrationWithFaces verifies that the rendering
// integrates correctly with the faces package's orientation mapping.
func TestRenderFaceThumbnail_IntegrationWithFaces(t *testing.T) {
	dir := t.TempDir()

	// Create a 400×200 image with orientation 6
	imagePath := filepath.Join(dir, "test_integration.jpg")
	testutil.WriteJPEGWithOrientation(t, imagePath, 400, 200, 6)

	// Raw frame box: 100×50 at (40, 20)
	// This matches the test case in faces/framing_test.go for orientation 6
	boxX, boxY, boxW, boxH := float32(40), float32(20), float32(100), float32(50)

	// Render using the mapped coordinates (orientation 6)
	data, err := RenderFaceThumbnail(imagePath, boxX, boxY, boxW, boxH, 6, 128, 80, "jpeg")
	if err != nil {
		t.Fatalf("RenderFaceThumbnail failed: %v", err)
	}

	// Verify the output is valid
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("failed to decode rendered thumbnail: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 128 || bounds.Dy() != 128 {
		t.Fatalf("rendered thumbnail size = %dx%d, want 128x128", bounds.Dx(), bounds.Dy())
	}
}

// writeFaceMarkerJPEG writes a white JPEG of raw size w×h carrying the given
// EXIF orientation and a red rectangle covering the raw-frame face box. The
// colour makes the cropped region observable: a correctly mapped crop shows
// red at its centre, while a crop taken at the un-normalized raw coordinates
// lands on the white background for every transformed orientation.
func writeFaceMarkerJPEG(t *testing.T, path string, w, h, orientation int, marker image.Rectangle) {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 245, G: 245, B: 245, A: 255}}, image.Point{}, draw.Src)
	draw.Draw(img, marker, &image.Uniform{C: color.RGBA{R: 220, G: 20, B: 20, A: 255}}, image.Point{}, draw.Src)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	data := buf.Bytes()

	if orientation >= 1 && orientation <= 8 {
		app1 := buildExifApp1(orientation)
		inserted := make([]byte, 0, len(data)+len(app1))
		inserted = append(inserted, data[:2]...)
		inserted = append(inserted, app1...)
		inserted = append(inserted, data[2:]...)
		data = inserted
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write jpeg: %v", err)
	}
}

// TestRenderFaceThumbnail_MapsFaceBoxAcrossOrientations pins every EXIF
// orientation: the stored face box is expressed in the raw frame, so the crop
// must follow the same orientation mapping the image itself is rotated with.
// An off-centre, non-square box keeps every orientation's upright position
// distinct from the un-normalized raw position.
func TestRenderFaceThumbnail_MapsFaceBoxAcrossOrientations(t *testing.T) {
	const (
		rawWidth  = 400
		rawHeight = 200
	)
	// Raw-frame face box (100×50 at 40,20) and the painted marker around it.
	boxX, boxY, boxW, boxH := float32(40), float32(20), float32(100), float32(50)
	marker := image.Rect(30, 10, 150, 80)

	for orientation := 1; orientation <= 8; orientation++ {
		orientation := orientation
		t.Run(fmt.Sprintf("orientation %d", orientation), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, fmt.Sprintf("face_o%d.jpg", orientation))
			writeFaceMarkerJPEG(t, path, rawWidth, rawHeight, orientation, marker)

			data, err := RenderFaceThumbnail(path, boxX, boxY, boxW, boxH, orientation, 128, 90, "jpeg")
			if err != nil {
				t.Fatalf("RenderFaceThumbnail failed: %v", err)
			}

			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("failed to decode rendered thumbnail: %v", err)
			}

			bounds := img.Bounds()
			center := img.At(bounds.Min.X+bounds.Dx()/2, bounds.Min.Y+bounds.Dy()/2)
			r, g, b, _ := center.RGBA()
			r8, g8, b8 := r>>8, g>>8, b>>8
			if r8 < 150 || g8 > 110 || b8 > 110 {
				t.Fatalf("orientation %d: thumbnail centre = rgb(%d,%d,%d), want the red face marker", orientation, r8, g8, b8)
			}
		})
	}
}
