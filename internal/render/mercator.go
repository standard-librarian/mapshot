package render

import (
	"math"

	"github.com/standard-librarian/mapshot/internal/route"
	"github.com/standard-librarian/mapshot/internal/tiles"
)

// Viewport defines the Web Mercator projection window for a canvas.
type Viewport struct {
	Width    int
	Height   int
	Zoom     int
	CenterX  float64 // world pixel X at Zoom
	CenterY  float64 // world pixel Y at Zoom
	OriginX  float64 // top-left world pixel X
	OriginY  float64 // top-left world pixel Y
}

// LatLonToWorldPixel converts WGS84 lat/lon to global Web Mercator pixel coordinates at zoom z.
func LatLonToWorldPixel(lat, lon float64, z int) (float64, float64) {
	if lat > 85.05112878 {
		lat = 85.05112878
	}
	if lat < -85.05112878 {
		lat = -85.05112878
	}
	scale := float64(tiles.TileSize) * math.Exp2(float64(z))
	x := (lon + 180.0) / 360.0 * scale
	sinLat := math.Sin(lat * math.Pi / 180.0)
	y := (0.5 - math.Log((1+sinLat)/(1-sinLat))/(4*math.Pi)) * scale
	return x, y
}

// FitViewport computes the best zoom level and center to fit bounds inside width x height with padding.
func FitViewport(b *route.Bounds, width, height, padX, padY, forcedZoom int) Viewport {
	if b == nil {
		b = &route.Bounds{MinLat: 0, MaxLat: 0, MinLon: 0, MaxLon: 0}
	}
	usableW := float64(width - 2*padX)
	usableH := float64(height - 2*padY)
	if usableW < 64 {
		usableW = float64(width) * 0.6
	}
	if usableH < 64 {
		usableH = float64(height) * 0.6
	}

	zoom := forcedZoom
	if zoom <= 0 {
		zoom = 16
		for z := 18; z >= 1; z-- {
			x1, y1 := LatLonToWorldPixel(b.MaxLat, b.MinLon, z)
			x2, y2 := LatLonToWorldPixel(b.MinLat, b.MaxLon, z)
			spanX := math.Abs(x2 - x1)
			spanY := math.Abs(y2 - y1)
			if spanX <= usableW && spanY <= usableH {
				zoom = z
				break
			}
		}
		if zoom > 17 {
			zoom = 17
		}
	}

	xMin, yMin := LatLonToWorldPixel(b.MaxLat, b.MinLon, zoom)
	xMax, yMax := LatLonToWorldPixel(b.MinLat, b.MaxLon, zoom)
	cx := (xMin + xMax) / 2.0
	cy := (yMin + yMax) / 2.0

	return Viewport{
		Width:   width,
		Height:  height,
		Zoom:    zoom,
		CenterX: cx,
		CenterY: cy,
		OriginX: cx - float64(width)/2.0,
		OriginY: cy - float64(height)/2.0,
	}
}

// Project converts lat/lon to canvas pixel coordinates (px, py).
func (v Viewport) Project(lat, lon float64) (float64, float64) {
	wx, wy := LatLonToWorldPixel(lat, lon, v.Zoom)
	return wx - v.OriginX, wy - v.OriginY
}

// VisibleTiles returns all slippy-map tile coordinates covering the viewport.
func (v Viewport) VisibleTiles() []tiles.Coord {
	minTX := int(math.Floor(v.OriginX / float64(tiles.TileSize)))
	maxTX := int(math.Floor((v.OriginX + float64(v.Width)) / float64(tiles.TileSize)))
	minTY := int(math.Floor(v.OriginY / float64(tiles.TileSize)))
	maxTY := int(math.Floor((v.OriginY + float64(v.Height)) / float64(tiles.TileSize)))

	var coords []tiles.Coord
	for ty := minTY; ty <= maxTY; ty++ {
		for tx := minTX; tx <= maxTX; tx++ {
			coords = append(coords, tiles.Coord{Z: v.Zoom, X: tx, Y: ty})
		}
	}
	return coords
}
