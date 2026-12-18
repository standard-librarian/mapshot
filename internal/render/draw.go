package render

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ParseHexColor parses "#RRGGBB" or "#RRGGBBAA" (with or without leading #).
func ParseHexColor(hex string, fallback color.RGBA) color.RGBA {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 && len(s) != 8 {
		return fallback
	}
	r, err1 := strconv.ParseUint(s[0:2], 16, 8)
	g, err2 := strconv.ParseUint(s[2:4], 16, 8)
	b, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return fallback
	}
	a := uint64(255)
	if len(s) == 8 {
		if av, err := strconv.ParseUint(s[6:8], 16, 8); err == nil {
			a = av
		}
	}
	return color.RGBA{uint8(r), uint8(g), uint8(b), uint8(a)}
}

// blendPixel alpha-composites src over dst at (x, y) with coverage alpha [0,1].
func blendPixel(img *image.RGBA, x, y int, c color.RGBA, coverage float64) {
	if coverage <= 0 {
		return
	}
	if coverage > 1 {
		coverage = 1
	}
	if !image.Pt(x, y).In(img.Bounds()) {
		return
	}
	sa := (float64(c.A) / 255.0) * coverage
	if sa <= 0 {
		return
	}
	idx := img.PixOffset(x, y)
	dr := float64(img.Pix[idx+0])
	dg := float64(img.Pix[idx+1])
	db := float64(img.Pix[idx+2])
	da := float64(img.Pix[idx+3]) / 255.0

	outA := sa + da*(1-sa)
	if outA <= 0 {
		return
	}
	outR := (float64(c.R)*sa + dr*da*(1-sa)) / outA
	outG := (float64(c.G)*sa + dg*da*(1-sa)) / outA
	outB := (float64(c.B)*sa + db*da*(1-sa)) / outA

	img.Pix[idx+0] = clampU8(outR)
	img.Pix[idx+1] = clampU8(outG)
	img.Pix[idx+2] = clampU8(outB)
	img.Pix[idx+3] = clampU8(outA * 255.0)
}

func clampU8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// drawCapsule draws an anti-aliased line segment with rounded endcaps using SDF.
func drawCapsule(img *image.RGBA, x1, y1, x2, y2, radius float64, c color.RGBA) {
	pad := int(math.Ceil(radius + 2))
	minX := int(math.Floor(math.Min(x1, x2))) - pad
	maxX := int(math.Ceil(math.Max(x1, x2))) + pad
	minY := int(math.Floor(math.Min(y1, y2))) - pad
	maxY := int(math.Ceil(math.Max(y1, y2))) + pad

	b := img.Bounds()
	if minX < b.Min.X {
		minX = b.Min.X
	}
	if minY < b.Min.Y {
		minY = b.Min.Y
	}
	if maxX > b.Max.X-1 {
		maxX = b.Max.X - 1
	}
	if maxY > b.Max.Y-1 {
		maxY = b.Max.Y - 1
	}

	dx := x2 - x1
	dy := y2 - y1
	lenSq := dx*dx + dy*dy

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			var dist float64
			if lenSq == 0 {
				dist = math.Hypot(px-x1, py-y1)
			} else {
				t := ((px-x1)*dx + (py-y1)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				projX := x1 + t*dx
				projY := y1 + t*dy
				dist = math.Hypot(px-projX, py-projY)
			}
			cov := radius + 0.5 - dist
			if cov > 0 {
				blendPixel(img, x, y, c, cov)
			}
		}
	}
}

// drawCircle draws a filled anti-aliased circle.
func drawCircle(img *image.RGBA, cx, cy, radius float64, c color.RGBA) {
	pad := int(math.Ceil(radius + 2))
	minX := int(math.Floor(cx)) - pad
	maxX := int(math.Ceil(cx)) + pad
	minY := int(math.Floor(cy)) - pad
	maxY := int(math.Ceil(cy)) + pad

	b := img.Bounds()
	if minX < b.Min.X {
		minX = b.Min.X
	}
	if minY < b.Min.Y {
		minY = b.Min.Y
	}
	if maxX > b.Max.X-1 {
		maxX = b.Max.X - 1
	}
	if maxY > b.Max.Y-1 {
		maxY = b.Max.Y - 1
	}

	for y := minY; y <= maxY; y++ {
		dy := float64(y) + 0.5 - cy
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			dist := math.Hypot(dx, dy)
			cov := radius + 0.5 - dist
			if cov > 0 {
				blendPixel(img, x, y, c, cov)
			}
		}
	}
}

// drawRoundedRect draws an anti-aliased filled rounded rectangle with optional border.
func drawRoundedRect(img *image.RGBA, x, y, w, h, r float64, fill color.RGBA, border *color.RGBA) {
	minX := int(math.Floor(x)) - 1
	maxX := int(math.Ceil(x+w)) + 1
	minY := int(math.Floor(y)) - 1
	maxY := int(math.Ceil(y+h)) + 1

	b := img.Bounds()
	if minX < b.Min.X {
		minX = b.Min.X
	}
	if minY < b.Min.Y {
		minY = b.Min.Y
	}
	if maxX > b.Max.X-1 {
		maxX = b.Max.X - 1
	}
	if maxY > b.Max.Y-1 {
		maxY = b.Max.Y - 1
	}

	cx := x + w/2.0
	cy := y + h/2.0
	hx := w/2.0 - r
	hy := h/2.0 - r

	for py := minY; py <= maxY; py++ {
		dy := math.Abs(float64(py)+0.5-cy) - hy
		for px := minX; px <= maxX; px++ {
			dx := math.Abs(float64(px)+0.5-cx) - hx
			qx := math.Max(dx, 0)
			qy := math.Max(dy, 0)
			sdf := math.Hypot(qx, qy) + math.Min(math.Max(dx, dy), 0) - r

			cov := 0.5 - sdf
			if cov > 0 {
				blendPixel(img, px, py, fill, cov)
			}
			if border != nil {
				bcov := 1.0 - math.Abs(sdf+0.5)
				if bcov > 0 {
					blendPixel(img, px, py, *border, bcov)
				}
			}
		}
	}
}

// ResolveAvatarPath accepts either an image file path (PNG/JPEG) or a wardrobe JSON manifest
// and returns the resolved image file path.
func ResolveAvatarPath(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".json" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read avatar manifest %s: %w", path, err)
		}
		var manifest struct {
			ImagePath string `json:"image_path"`
			Image     string `json:"image"`
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			return "", fmt.Errorf("parse avatar manifest %s: %w", path, err)
		}
		resolved := manifest.ImagePath
		if resolved == "" {
			resolved = manifest.Image
		}
		if resolved == "" {
			return "", fmt.Errorf("avatar manifest %s has no image_path", path)
		}
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(filepath.Dir(path), resolved)
		}
		return resolved, nil
	}
	return path, nil
}

// LoadAvatar decodes an avatar image (from PNG/JPEG or wardrobe JSON manifest).
func LoadAvatar(path string) (image.Image, string, error) {
	resolved, err := ResolveAvatarPath(path)
	if err != nil || resolved == "" {
		return nil, "", err
	}
	fh, err := os.Open(resolved)
	if err != nil {
		return nil, resolved, fmt.Errorf("open avatar %s: %w", resolved, err)
	}
	defer fh.Close()
	img, _, err := image.Decode(fh)
	if err != nil {
		return nil, resolved, fmt.Errorf("decode avatar %s: %w", resolved, err)
	}
	return img, resolved, nil
}

// drawAvatarBadge composites avatar inside a circular badge with drop shadow and ring at (cx, cy).
func drawAvatarBadge(dst *image.RGBA, avatar image.Image, cx, cy float64, diameter int, ringColor color.RGBA) {
	if avatar == nil || diameter <= 4 {
		return
	}
	r := float64(diameter) / 2.0
	// Soft drop shadow
	drawCircle(dst, cx, cy+3, r+5, color.RGBA{0, 0, 0, 90})
	// Outer ring
	drawCircle(dst, cx, cy, r+3.5, ringColor)
	// Crisp inner white backing
	drawCircle(dst, cx, cy, r+0.5, color.RGBA{255, 255, 255, 255})

	// Center-crop avatar into square and bilinear sample into circular mask
	sb := avatar.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	side := sw
	if sh < side {
		side = sh
	}
	srcOffX := float64(sb.Min.X) + float64(sw-side)/2.0
	srcOffY := float64(sb.Min.Y) + float64(sh-side)/2.0

	minX := int(math.Floor(cx - r - 1))
	maxX := int(math.Ceil(cx + r + 1))
	minY := int(math.Floor(cy - r - 1))
	maxY := int(math.Ceil(cy + r + 1))

	for py := minY; py <= maxY; py++ {
		dy := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) + 0.5 - cx
			dist := math.Hypot(dx, dy)
			cov := r + 0.5 - dist
			if cov <= 0 {
				continue
			}
			u := (dx + r) / (2 * r)
			v := (dy + r) / (2 * r)
			sx := srcOffX + u*float64(side-1)
			sy := srcOffY + v*float64(side-1)
			col := sampleBilinear(avatar, sx, sy)
			blendPixel(dst, px, py, col, cov)
		}
	}
}

func sampleBilinear(src image.Image, fx, fy float64) color.RGBA {
	b := src.Bounds()
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := x0 + 1
	y1 := y0 + 1
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	clamp := func(v, lo, hi int) int {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	x0 = clamp(x0, b.Min.X, b.Max.X-1)
	x1 = clamp(x1, b.Min.X, b.Max.X-1)
	y0 = clamp(y0, b.Min.Y, b.Max.Y-1)
	y1 = clamp(y1, b.Min.Y, b.Max.Y-1)

	get := func(x, y int) (float64, float64, float64, float64) {
		r, g, bl, a := src.At(x, y).RGBA()
		return float64(r >> 8), float64(g >> 8), float64(bl >> 8), float64(a >> 8)
	}
	r00, g00, b00, a00 := get(x0, y0)
	r10, g10, b10, a10 := get(x1, y0)
	r01, g01, b01, a01 := get(x0, y1)
	r11, g11, b11, a11 := get(x1, y1)

	lerp := func(v00, v10, v01, v11 float64) float64 {
		top := v00*(1-tx) + v10*tx
		bot := v01*(1-tx) + v11*tx
		return top*(1-ty) + bot*ty
	}
	return color.RGBA{
		R: clampU8(lerp(r00, r10, r01, r11)),
		G: clampU8(lerp(g00, g10, g01, g11)),
		B: clampU8(lerp(b00, b10, b01, b11)),
		A: clampU8(lerp(a00, a10, a01, a11)),
	}
}

// Built-in crisp 5x7 uppercase + digit + symbol bitmap font so mapshot has zero external font dependencies.
var glyph5x7 = map[rune][7]uint8{
	' ': {0, 0, 0, 0, 0, 0, 0},
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	'3': {0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	',': {0x00, 0x00, 0x00, 0x00, 0x04, 0x04, 0x08},
	':': {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00},
	'-': {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'+': {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	'/': {0x01, 0x01, 0x02, 0x04, 0x08, 0x10, 0x10},
	'(': {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')': {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	'|': {0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'&': {0x0C, 0x12, 0x14, 0x08, 0x15, 0x12, 0x0D},
	'_': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1F},
	'@': {0x0E, 0x11, 0x17, 0x15, 0x17, 0x10, 0x0E},
}

func drawText(img *image.RGBA, x, y int, text string, scale int, c color.RGBA) {
	if scale < 1 {
		scale = 1
	}
	upper := strings.ToUpper(text)
	cursorX := x
	for _, ch := range upper {
		rows, ok := glyph5x7[ch]
		if !ok {
			rows = glyph5x7[' ']
		}
		for row := 0; row < 7; row++ {
			bits := rows[row]
			for col := 0; col < 5; col++ {
				if (bits & (1 << (4 - col))) != 0 {
					for sy := 0; sy < scale; sy++ {
						for sx := 0; sx < scale; sx++ {
							blendPixel(img, cursorX+col*scale+sx, y+row*scale+sy, c, 1.0)
						}
					}
				}
			}
		}
		cursorX += 6 * scale
	}
}

func measureTextWidth(text string, scale int) int {
	if len(text) == 0 {
		return 0
	}
	return len([]rune(text))*6*scale - scale
}
