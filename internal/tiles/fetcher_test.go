package tiles

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetcherDiskCaching(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		img := image.NewRGBA(image.Rect(0, 0, 256, 256))
		img.Set(10, 10, color.RGBA{10, 20, 30, 255})
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(buf.Bytes())
	}))
	defer ts.Close()

	style := Style{
		Name:        "teststyle",
		URLTemplate: ts.URL + "/{z}/{x}/{y}.png",
		BgColor:     color.RGBA{10, 10, 10, 255},
	}

	cacheDir := t.TempDir()
	fetcher := NewFetcher(cacheDir, time.Hour, "mapshot-test", false)
	coord := Coord{Z: 14, X: 9600, Y: 6750}

	// First fetch hits server
	img1 := fetcher.GetTile(context.Background(), style, coord)
	if img1 == nil || hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP fetch, got hits=%d", hits.Load())
	}

	// Second fetch reads from disk cache
	img2 := fetcher.GetTile(context.Background(), style, coord)
	if img2 == nil || hits.Load() != 1 {
		t.Fatalf("expected cached read (hits still 1), got hits=%d", hits.Load())
	}

	st := fetcher.Stats()
	if st.Fetched != 1 || st.Cached != 1 {
		t.Fatalf("unexpected stats: %+v", st)
	}

	info, err := InspectCache(cacheDir)
	if err != nil || info.TileCount != 1 {
		t.Fatalf("expected 1 cached tile, got %+v (err=%v)", info, err)
	}
}
