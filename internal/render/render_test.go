package render

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/standard-librarian/mapshot/internal/route"
	"github.com/standard-librarian/mapshot/internal/tiles"
)

func sampleRoute() *route.Route {
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	rt := &route.Route{
		Version: "1",
		ID:      "cairo-walk",
		Name:    "Cairo Morning Walk",
		Points: []route.Point{
			{Lat: 30.0444, Lon: 31.2357, Time: base},
			{Lat: 30.0460, Lon: 31.2370, Time: base.Add(4 * time.Minute)},
			{Lat: 30.0480, Lon: 31.2390, Time: base.Add(9 * time.Minute)},
			{Lat: 30.0505, Lon: 31.2412, Time: base.Add(15 * time.Minute)},
		},
	}
	rt.EnsureDerived()
	return rt
}

func writeDummyAvatar(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "avatar.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{56, 189, 248, 255})
		}
	}
	fh, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(fh, img)
	_ = fh.Close()

	manifestPath := filepath.Join(dir, "manifest.json")
	_ = os.WriteFile(manifestPath, []byte(`{"preset":"casual","image_path":"`+imgPath+`"}`), 0o644)
	return imgPath, manifestPath
}

func TestRenderPNGSVGAndGIFWithAvatarManifest(t *testing.T) {
	rt := sampleRoute()
	_, manifestPath := writeDummyAvatar(t)

	style, err := tiles.GetStyle("offline")
	if err != nil {
		t.Fatal(err)
	}
	fetcher := tiles.NewFetcher(t.TempDir(), time.Hour, "test", true)
	opts := DefaultOptions(style)
	opts.Width = 640
	opts.Height = 480
	opts.AvatarPath = manifestPath
	opts.Frames = 4

	// 1. PNG
	var pngBuf bytes.Buffer
	res, err := WritePNG(context.Background(), &pngBuf, rt, fetcher, opts)
	if err != nil {
		t.Fatalf("WritePNG failed: %v", err)
	}
	decoded, err := png.Decode(&pngBuf)
	if err != nil {
		t.Fatalf("invalid PNG output: %v", err)
	}
	if decoded.Bounds().Dx() != 640 || decoded.Bounds().Dy() != 480 || res.Points != 4 {
		t.Fatalf("unexpected PNG dimensions or result: bounds=%v res=%+v", decoded.Bounds(), res)
	}

	// 2. SVG
	var svgBuf bytes.Buffer
	if _, err := WriteSVG(&svgBuf, rt, opts); err != nil {
		t.Fatalf("WriteSVG failed: %v", err)
	}
	svgStr := svgBuf.String()
	if !strings.Contains(svgStr, "<svg") || !strings.Contains(svgStr, "data:image/png;base64,") {
		t.Fatalf("SVG missing expected elements")
	}

	// 3. GIF
	var gifBuf bytes.Buffer
	if _, err := WriteGIF(context.Background(), &gifBuf, rt, fetcher, opts); err != nil {
		t.Fatalf("WriteGIF failed: %v", err)
	}
	g, err := gif.DecodeAll(&gifBuf)
	if err != nil || len(g.Image) != 4 {
		t.Fatalf("invalid GIF output: err=%v frames=%d", err, len(g.Image))
	}
}
