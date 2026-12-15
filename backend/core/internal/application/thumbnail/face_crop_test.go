package thumbnail

import (
	"testing"
)

// TestComputeFaceCrop_SquareBox pins the basic case: a 100×100 box on a 1000×800
// image produces a 135×135 square centered on the face.
func TestComputeFaceCrop_SquareBox(t *testing.T) {
	// Face box: 100×100 at (200, 150) on a 1000×800 image
	boxX, boxY, boxW, boxH := float32(200), float32(150), float32(100), float32(100)
	imageWidth, imageHeight := 1000, 800

	crop := ComputeFaceCrop(boxX, boxY, boxW, boxH, imageWidth, imageHeight, FaceCropPadding)

	// Expected: side = ceil(100 * 1.35) = 135
	// Center = (250, 200)
	// Top-left = (250 - 67, 200 - 67) = (183, 133)
	if crop.Width != 135 || crop.Height != 135 {
		t.Fatalf("crop size = %dx%d, want 135x135", crop.Width, crop.Height)
	}
	if crop.X != 183 || crop.Y != 133 {
		t.Fatalf("crop position = (%d, %d), want (183, 133)", crop.X, crop.Y)
	}
}

// TestComputeFaceCrop_NonSquareBox verifies that a non-square box is padded to a
// square using the largest side.
func TestComputeFaceCrop_NonSquareBox(t *testing.T) {
	// Face box: 80×120 at (50, 50) on a 600×600 image
	boxX, boxY, boxW, boxH := float32(50), float32(50), float32(80), float32(120)
	imageWidth, imageHeight := 600, 600

	crop := ComputeFaceCrop(boxX, boxY, boxW, boxH, imageWidth, imageHeight, FaceCropPadding)

	// Expected: largest = 120, side = ceil(120 * 1.35) = 162
	// Center = (90, 110)
	// Top-left = (90 - 81, 110 - 81) = (9, 29)
	if crop.Width != 162 || crop.Height != 162 {
		t.Fatalf("crop size = %dx%d, want 162x162", crop.Width, crop.Height)
	}
	if crop.X != 9 || crop.Y != 29 {
		t.Fatalf("crop position = (%d, %d), want (9, 29)", crop.X, crop.Y)
	}
}

// TestComputeFaceCrop_EdgeOverhang verifies that a crop near an edge shifts
// inside the image bounds instead of truncating.
func TestComputeFaceCrop_EdgeOverhang(t *testing.T) {
	// Face box: 100×100 at (10, 10) on a 300×300 image
	// The square would be 135×135, which overhangs the left and top edges
	boxX, boxY, boxW, boxH := float32(10), float32(10), float32(100), float32(100)
	imageWidth, imageHeight := 300, 300

	crop := ComputeFaceCrop(boxX, boxY, boxW, boxH, imageWidth, imageHeight, FaceCropPadding)

	// Expected: side = 135
	// Center = (60, 60)
	// Ideal top-left = (60 - 67, 60 - 67) = (-7, -7), clamped to (0, 0)
	if crop.Width != 135 || crop.Height != 135 {
		t.Fatalf("crop size = %dx%d, want 135x135", crop.Width, crop.Height)
	}
	if crop.X != 0 || crop.Y != 0 {
		t.Fatalf("crop position = (%d, %d), want (0, 0) after clamping", crop.X, crop.Y)
	}
}

// TestComputeFaceCrop_TinyImage verifies that the crop shrinks when the image is
// smaller than the square.
func TestComputeFaceCrop_TinyImage(t *testing.T) {
	// Face box: 50×50 at (10, 10) on a 60×60 image
	// The square would be 68×68, but the image is only 60×60
	boxX, boxY, boxW, boxH := float32(10), float32(10), float32(50), float32(50)
	imageWidth, imageHeight := 60, 60

	crop := ComputeFaceCrop(boxX, boxY, boxW, boxH, imageWidth, imageHeight, FaceCropPadding)

	// Expected: side = ceil(50 * 1.35) = 68, but clamped to min(68, 60) = 60
	// Center = (35, 35)
	// Ideal top-left = (35 - 30, 35 - 30) = (5, 5)
	// But since the crop is 60×60 on a 60×60 image, it must be at (0, 0)
	if crop.Width != 60 || crop.Height != 60 {
		t.Fatalf("crop size = %dx%d, want 60x60 (shrunk to image size)", crop.Width, crop.Height)
	}
	if crop.X != 0 || crop.Y != 0 {
		t.Fatalf("crop position = (%d, %d), want (0, 0) when crop fills the image", crop.X, crop.Y)
	}
}

// TestComputeFaceCrop_ExtremePadding verifies the geometry holds for different
// padding ratios.
func TestComputeFaceCrop_ExtremePadding(t *testing.T) {
	boxX, boxY, boxW, boxH := float32(100), float32(100), float32(50), float32(50)
	imageWidth, imageHeight := 400, 400

	// Zero padding: side = ceil(50 * 1.0) = 50
	crop := ComputeFaceCrop(boxX, boxY, boxW, boxH, imageWidth, imageHeight, 0.0)
	if crop.Width != 50 || crop.Height != 50 {
		t.Fatalf("crop with 0 padding = %dx%d, want 50x50", crop.Width, crop.Height)
	}

	// 100% padding: side = ceil(50 * 2.0) = 100
	crop = ComputeFaceCrop(boxX, boxY, boxW, boxH, imageWidth, imageHeight, 1.0)
	if crop.Width != 100 || crop.Height != 100 {
		t.Fatalf("crop with 100%% padding = %dx%d, want 100x100", crop.Width, crop.Height)
	}
}
