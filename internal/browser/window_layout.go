package browser

import "math"

// WindowRect defines a screen rectangle in pixel coordinates.
type WindowRect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// ComputeTileRects divides workArea into a crisp grid for count windows.
// For 1 window: full work area; 2 windows: 2x1 side-by-side; 3-4 windows: 2x2;
// 5-6 windows: 3x2; etc. The last row stretches horizontally to eliminate empty gap.
func ComputeTileRects(workArea WindowRect, count int) []WindowRect {
	if count <= 0 || workArea.Width <= 0 || workArea.Height <= 0 {
		return nil
	}
	if count == 1 {
		return []WindowRect{workArea}
	}

	cols := int(math.Ceil(math.Sqrt(float64(count))))
	rows := (count + cols - 1) / cols
	rowHeight := workArea.Height / rows

	rects := make([]WindowRect, 0, count)
	for i := 0; i < count; i++ {
		r := i / cols
		c := i % cols

		rowCols := cols
		if r == rows-1 {
			rem := count - r*cols
			if rem > 0 && rem < cols {
				rowCols = rem
			}
		}

		colWidth := workArea.Width / rowCols
		x := workArea.X + c*colWidth
		y := workArea.Y + r*rowHeight

		w := colWidth
		if c == rowCols-1 {
			w = (workArea.X + workArea.Width) - x
		}
		h := rowHeight
		if r == rows-1 {
			h = (workArea.Y + workArea.Height) - y
		}

		rects = append(rects, WindowRect{
			X:      x,
			Y:      y,
			Width:  w,
			Height: h,
		})
	}
	return rects
}
