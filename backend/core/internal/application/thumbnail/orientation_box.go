package thumbnail

// NormalizeBox maps a box stored in the raw frame into the upright frame the
// browser renders for the same file. It follows the standard EXIF Orientation
// mapping: 3 rotates 180°, 6 rotates 90° clockwise, 8 rotates 270° clockwise,
// and 2/4/5/7 mirror; the width and height swap for 5-8, where the stored image
// is sideways.
//
// The identity frame and an unknown orientation return the box unchanged, so a
// caller can always normalize without checking the probe result first.
func NormalizeBox(orientation, rawWidth, rawHeight int, x, y, width, height float32) (float32, float32, float32, float32) {
	if orientation < 2 || orientation > 8 || rawWidth <= 0 || rawHeight <= 0 {
		return x, y, width, height
	}

	rawW, rawH := float32(rawWidth), float32(rawHeight)

	// Every EXIF orientation is an axis-aligned rotation or mirror, so mapping two
	// opposite corners and re-ordering them is enough for the whole box.
	mapPoint := func(px, py float32) (float32, float32) {
		switch orientation {
		case 2: // mirror horizontally
			return rawW - px, py
		case 3: // rotate 180°
			return rawW - px, rawH - py
		case 4: // mirror vertically
			return px, rawH - py
		case 5: // transpose
			return py, px
		case 6: // rotate 90° clockwise
			return rawH - py, px
		case 7: // transverse
			return rawH - py, rawW - px
		default: // 8: rotate 270° clockwise
			return py, rawW - px
		}
	}

	left, top := mapPoint(x, y)
	right, bottom := mapPoint(x+width, y+height)
	return min(left, right), min(top, bottom), absDiff(right, left), absDiff(bottom, top)
}

// absDiff returns the absolute difference of two box edges.
func absDiff(first, second float32) float32 {
	if first < second {
		return second - first
	}
	return first - second
}
