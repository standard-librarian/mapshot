package tiles

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const TileSize = 256

// Coord identifies a Web Mercator slippy-map tile.
type Coord struct {
	Z int
	X int
	Y int
}

// FetchStats tracks cache hits, network fetches, and offline fallbacks.
type FetchStats struct {
	Cached   int64 `json:"tiles_cached"`
	Fetched  int64 `json:"tiles_fetched"`
	Fallback int64 `json:"tiles_fallback"`
}

// Fetcher loads map tiles using a local disk cache and concurrent HTTP fetches.
type Fetcher struct {
	CacheDir  string
	TTL       time.Duration
	UserAgent string
	Offline   bool
	Client    *http.Client

	cachedCount   atomic.Int64
	fetchedCount  atomic.Int64
	fallbackCount atomic.Int64
}

// NewFetcher builds a Fetcher with sensible HTTP timeouts.
func NewFetcher(cacheDir string, ttl time.Duration, userAgent string, offline bool) *Fetcher {
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	if userAgent == "" {
		userAgent = "mapshot/0.1"
	}
	return &Fetcher{
		CacheDir:  cacheDir,
		TTL:       ttl,
		UserAgent: userAgent,
		Offline:   offline,
		Client: &http.Client{
			Timeout: 8 * time.Second,
		},
	}
}

// Stats returns fetch/cache counters for this fetcher instance.
func (f *Fetcher) Stats() FetchStats {
	return FetchStats{
		Cached:   f.cachedCount.Load(),
		Fetched:  f.fetchedCount.Load(),
		Fallback: f.fallbackCount.Load(),
	}
}

// FetchBatch retrieves all requested tiles concurrently with up to 4 workers.
func (f *Fetcher) FetchBatch(ctx context.Context, style Style, coords []Coord) map[Coord]image.Image {
	results := make(map[Coord]image.Image, len(coords))
	var mu sync.Mutex

	jobs := make(chan Coord, len(coords))
	for _, c := range coords {
		jobs <- c
	}
	close(jobs)

	workers := 4
	if len(coords) < workers {
		workers = len(coords)
	}
	if workers < 1 {
		return results
	}

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for c := range jobs {
				img := f.GetTile(ctx, style, c)
				mu.Lock()
				results[c] = img
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return results
}

// GetTile returns a 256x256 tile from disk cache, network, or styled offline fallback.
func (f *Fetcher) GetTile(ctx context.Context, style Style, c Coord) image.Image {
	n := 1 << c.Z
	wrappedX := ((c.X % n) + n) % n
	if c.Y < 0 || c.Y >= n {
		f.fallbackCount.Add(1)
		return fallbackTile(style)
	}

	if style.URLTemplate == "" || f.Offline {
		if img, ok := f.readCache(style.Name, c.Z, wrappedX, c.Y); ok {
			f.cachedCount.Add(1)
			return img
		}
		f.fallbackCount.Add(1)
		return fallbackTile(style)
	}

	if img, ok := f.readCache(style.Name, c.Z, wrappedX, c.Y); ok {
		f.cachedCount.Add(1)
		return img
	}

	url := strings.NewReplacer(
		"{z}", strconv.Itoa(c.Z),
		"{x}", strconv.Itoa(wrappedX),
		"{y}", strconv.Itoa(c.Y),
	).Replace(style.URLTemplate)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		f.fallbackCount.Add(1)
		return fallbackTile(style)
	}
	req.Header.Set("User-Agent", f.UserAgent)

	resp, err := f.Client.Do(req)
	if err != nil {
		f.fallbackCount.Add(1)
		return fallbackTile(style)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		f.fallbackCount.Add(1)
		return fallbackTile(style)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		f.fallbackCount.Add(1)
		return fallbackTile(style)
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		f.fallbackCount.Add(1)
		return fallbackTile(style)
	}

	_ = f.writeCache(style.Name, c.Z, wrappedX, c.Y, raw)
	f.fetchedCount.Add(1)
	return img
}

func (f *Fetcher) tilePath(styleName string, z, x, y int) string {
	return filepath.Join(f.CacheDir, styleName, strconv.Itoa(z), strconv.Itoa(x), fmt.Sprintf("%d.png", y))
}

func (f *Fetcher) readCache(styleName string, z, x, y int) (image.Image, bool) {
	if f.CacheDir == "" {
		return nil, false
	}
	p := f.tilePath(styleName, z, x, y)
	info, err := os.Stat(p)
	if err != nil {
		return nil, false
	}
	if !f.Offline && f.TTL > 0 && time.Since(info.ModTime()) > f.TTL {
		return nil, false
	}
	fh, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer fh.Close()
	img, err := png.Decode(fh)
	if err != nil {
		return nil, false
	}
	return img, true
}

func (f *Fetcher) writeCache(styleName string, z, x, y int, raw []byte) error {
	if f.CacheDir == "" {
		return nil
	}
	p := f.tilePath(styleName, z, x, y)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// CacheInfo inspects the local tile cache directory.
type CacheInfo struct {
	Dir        string `json:"cache_dir"`
	TileCount  int    `json:"tile_count"`
	TotalBytes int64  `json:"total_bytes"`
}

// InspectCache scans cacheDir for cached tile count and total size.
func InspectCache(cacheDir string) (*CacheInfo, error) {
	info := &CacheInfo{Dir: cacheDir}
	if _, err := os.Stat(cacheDir); os.IsNotExist(err) {
		return info, nil
	}
	err := filepath.WalkDir(cacheDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".png") {
			if fi, err := d.Info(); err == nil {
				info.TileCount++
				info.TotalBytes += fi.Size()
			}
		}
		return nil
	})
	return info, err
}

// ClearCache deletes all cached tiles inside cacheDir.
func ClearCache(cacheDir string) error {
	if cacheDir == "" {
		return nil
	}
	return os.RemoveAll(cacheDir)
}

func fallbackTile(style Style) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, TileSize, TileSize))
	bg := style.BgColor
	if bg.A == 0 {
		bg = color.RGBA{18, 24, 34, 255}
	}
	grid := style.GridColor
	if grid.A == 0 {
		grid = color.RGBA{34, 46, 64, 255}
	}
	sub := style.SubGrid
	if sub.A == 0 {
		sub = color.RGBA{24, 33, 46, 255}
	}
	for y := 0; y < TileSize; y++ {
		for x := 0; x < TileSize; x++ {
			c := bg
			if x%64 == 0 || y%64 == 0 {
				c = sub
			}
			if x == 0 || y == 0 {
				c = grid
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}
