package main

import "testing"

func TestPlacePopup(t *testing.T) {
	work := rect{0, 0, 1920, 1040}
	cases := []struct {
		name   string
		cx, cy int
		wantX  int
		wantY  int
	}{
		{"middle", 500, 300, 514, 314},
		{"right edge clamps", 1900, 300, 1920 - 420 - 8, 314},
		{"bottom flips above cursor", 500, 1000, 514, 1000 - 14 - 300},
		{"top-left clamps to margin", -50, -50, 8, 8},
	}
	for _, c := range cases {
		x, y := placePopup(c.cx, c.cy, 420, 300, work, 1)
		if x != c.wantX || y != c.wantY {
			t.Errorf("%s: got (%d,%d) want (%d,%d)", c.name, x, y, c.wantX, c.wantY)
		}
	}
}

func TestPlacePopupSecondMonitorHiDPI(t *testing.T) {
	// 第二螢幕在右側，150% 縮放
	work := rect{1920, 0, 2560, 1400}
	x, y := placePopup(2000, 100, 630, 450, work, 1.5)
	if x != 2021 || y != 121 {
		t.Fatalf("got (%d,%d)", x, y)
	}
}
