package main

// 移植自 src-tauri/src/window.rs：popup 放在游標右下，超出螢幕就夾回，
// 下方放不下就翻到游標上方，避免遮住剛選取的文字。全部是實體像素。

const (
	cursorOffset = 14 // logical px
	screenMargin = 8  // logical px
)

type rect struct{ X, Y, W, H int }

func clamp(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// placePopup 回傳 popup 左上角。work 為游標所在螢幕的工作區（實體像素）。
func placePopup(cx, cy, w, h int, work rect, scale float64) (int, int) {
	offset := int(cursorOffset * scale)
	margin := int(screenMargin * scale)
	minX, minY := work.X+margin, work.Y+margin
	maxX := work.X + work.W - w - margin
	maxY := work.Y + work.H - h - margin

	x := clamp(cx+offset, minX, maxX)
	y := clamp(cy+offset, minY, maxY)
	if cy+offset > maxY {
		y = clamp(cy-offset-h, minY, maxY)
	}
	return x, y
}
