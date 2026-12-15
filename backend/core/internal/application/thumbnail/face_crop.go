package thumbnail

import (
	"math"
)

// FaceCropPadding is the padding ratio applied to the largest side of the face
// bounding box when computing the square crop.
const FaceCropPadding = 0.35

// CropGeometry represents a square crop rectangle (x, y, width, height) where
// width == height.
type CropGeometry struct {
	X, Y, Width, Height int
}

// ComputeFaceCrop computes the square crop rectangle for a face bounding box
// with the given padding ratio. The box is expressed in the upright frame after
// orientation mapping.
//
// The algorithm:
//   - largest = max(w, h)
//   - side = ceil(largest * (1 + padding))
//   - center (cx, cy) = (x + w/2, y + h/2)
//   - side = min(side, imageWidth, imageHeight)
//   - left = clamp(round(cx - side/2), 0, imageWidth - side)
//   - top = clamp(round(cy - side/2), 0, imageHeight - side)
func ComputeFaceCrop(boxX, boxY, boxW, boxH float32, imageWidth, imageHeight int, padding float64) CropGeometry {
	largest := math.Max(float64(boxW), float64(boxH))
	side := int(math.Ceil(largest * (1 + padding)))

	// Center of the face box
	cx := float64(boxX) + float64(boxW)/2
	cy := float64(boxY) + float64(boxH)/2

	// Shrink if the image is smaller than the square
	side = min(side, imageWidth)
	side = min(side, imageHeight)

	// Compute top-left corner and clamp to image bounds
	left := clampInt(int(math.Round(cx-float64(side)/2)), 0, imageWidth-side)
	top := clampInt(int(math.Round(cy-float64(side)/2)), 0, imageHeight-side)

	return CropGeometry{
		X:      left,
		Y:      top,
		Width:  side,
		Height: side,
	}
}

// clampInt clamps a value between minVal and maxVal.
func clampInt(value, minVal, maxVal int) int {
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}
