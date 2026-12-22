// icongen 產生應用程式與系統匣圖示：兩個相疊的 C，也就是 Ctrl+C+C。
//
//	go run ./build/icongen
//
// 圖示固定用灰階，不隨主題色變動：檔案總管與釘選捷徑用的是包在執行檔裡的圖示，
// 執行時無法更換，跟著變色只會不一致。
//
// 各尺寸分別繪製而非縮放：小尺寸筆畫較粗。前面的 C 外圍留一圈間隙，像描邊一樣和後面的 C 分開。
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
)

var (
	slate   = rgb(0x4B5350)
	silver  = rgb(0xAEB7B4)
	white   = rgb(0xFFFFFF)
	ink     = rgb(0x16201D)
	gray    = rgb(0x84918C)
	samples = 8 // 每個像素每邊的取樣數
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

// 以下幾何都在 64×64 的座標中：開口向右、圓頭筆畫的圓弧
const (
	radius     = 17.0
	capY       = 14.5 // 筆畫端點離中線的距離
	backX      = 26.126
	frontX     = 45.126
	centerY    = 32.0
	gapStroke  = 19.0
	tileRadius = 0.23 // 底板圓角佔邊長的比例
	tileGlyph  = 0.78 // 底板上圖形佔邊長的比例
)

// inC 回報點是否落在圓心 (cx, centerY)、筆畫寬 stroke 的 C 上。
func inC(x, y, cx, stroke float64) bool {
	dx, dy := x-cx, y-centerY
	capX := math.Sqrt(radius*radius - capY*capY)
	d := math.Abs(math.Hypot(dx, dy) - radius)
	if dx > 0 && math.Abs(dy)*capX < dx*capY { // 開口處改量到端點的距離
		d = math.Hypot(dx-capX, math.Abs(dy)-capY)
	}
	return d <= stroke/2
}

func inTile(x, y float64) bool { // x、y 為 0–1
	qx := math.Abs(x-.5) - (.5 - tileRadius)
	qy := math.Abs(y-.5) - (.5 - tileRadius)
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) <= tileRadius
}

// draw 繪製一個尺寸；tile 為 nil 時背景透明（系統匣）。
func draw(size int, tile *color.NRGBA, back, front color.NRGBA) *image.NRGBA {
	stroke := 9.0
	if size <= 32 {
		stroke = 10
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	at := func(x, y float64) *color.NRGBA {
		gx, gy := x*64, y*64
		if tile != nil {
			gx, gy = ((x-.5)/tileGlyph+.5)*64, ((y-.5)/tileGlyph+.5)*64
		}
		switch {
		case inC(gx, gy, frontX, stroke):
			return &front
		case inC(gx, gy, backX, stroke) && !inC(gx, gy, frontX, gapStroke):
			return &back
		case tile != nil && inTile(x, y):
			return tile
		}
		return nil
	}
	for py := range size {
		for px := range size {
			var r, g, b, n int
			for i := range samples * samples {
				x := (float64(px) + (float64(i%samples)+.5)/float64(samples)) / float64(size)
				y := (float64(py) + (float64(i/samples)+.5)/float64(samples)) / float64(size)
				if c := at(x, y); c != nil {
					r, g, b, n = r+int(c.R), g+int(c.G), b+int(c.B), n+1
				}
			}
			if n > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r / n), uint8(g / n), uint8(b / n),
					uint8(n * 255 / (samples * samples))})
			}
		}
	}
	return img
}

// bmp 是 ICO 內的 32 位元 DIB：由下而上的 BGRA，後接全 0 的遮罩。
func bmp(img *image.NRGBA) []byte {
	s := img.Rect.Dx()
	var b bytes.Buffer
	for _, v := range []any{uint32(40), int32(s), int32(s * 2), uint16(1), uint16(32), [6]uint32{}} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	for y := s - 1; y >= 0; y-- {
		for x := range s {
			c := img.NRGBAAt(x, y)
			b.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	b.Write(make([]byte, (s+31)/32*4*s))
	return b.Bytes()
}

func writeICO(path string, sizes []int, tile *color.NRGBA, back, front color.NRGBA) {
	var dir, data bytes.Buffer
	binary.Write(&dir, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	for _, s := range sizes {
		img := draw(s, tile, back, front)
		frame := bmp(img)
		if s >= 256 { // 大尺寸用 PNG，檔案才不會過大
			var b bytes.Buffer
			if err := png.Encode(&b, img); err != nil {
				log.Fatal(err)
			}
			frame = b.Bytes()
		}
		dir.Write([]byte{byte(s), byte(s), 0, 0}) // 256 記為 0
		binary.Write(&dir, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&dir, binary.LittleEndian,
			[2]uint32{uint32(len(frame)), uint32(6 + 16*len(sizes) + data.Len())})
		data.Write(frame)
	}
	if err := os.WriteFile(path, append(dir.Bytes(), data.Bytes()...), 0o644); err != nil {
		log.Fatal(err)
	}
}

func main() {
	app := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	tray := []int{16, 20, 24, 28, 32, 40, 48}
	writeICO("build/windows/icon.ico", app, &slate, silver, white)
	writeICO("build/tray-light.ico", tray, nil, gray, ink) // 淺色工作列
	writeICO("build/tray-dark.ico", tray, nil, gray, white)
}
