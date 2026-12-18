package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/standard-librarian/mapshot/internal/config"
	"github.com/standard-librarian/mapshot/internal/render"
	"github.com/standard-librarian/mapshot/internal/route"
	"github.com/standard-librarian/mapshot/internal/tiles"
)

var (
	Version = "0.1.0"
	Commit  = "none"
	Date    = "unknown"
)

// App holds I/O streams for testability.
type App struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// DefaultApp returns an App wired to OS stdio.
func DefaultApp() *App {
	return &App{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
}

// Run executes mapshot CLI commands and returns a process exit code.
func (a *App) Run(args []string) int {
	if len(args) == 0 {
		a.printUsage()
		return 0
	}
	switch args[0] {
	case "render":
		return a.runRender(args[1:])
	case "styles":
		return a.runStyles(args[1:])
	case "cache":
		return a.runCache(args[1:])
	case "version", "--version", "-v":
		return a.runVersion(args[1:])
	case "help", "--help", "-h":
		a.printUsage()
		return 0
	default:
		fmt.Fprintf(a.Stderr, "mapshot: unknown command %q\n\n", args[0])
		a.printUsage()
		return 2
	}
}

func (a *App) printUsage() {
	fmt.Fprint(a.Stdout, `mapshot - Composable map & GPS route renderer CLI

Usage:
  mapshot <command> [flags] [args]

Commands:
  render    Render a route.json (file or stdin) to PNG, SVG, GIF, or MP4
  styles    List available map tile styles (osm, dark, light, voyager, offline)
  cache     Inspect or clear the local map tile cache (info, clear)
  version   Show version information

Examples:
  geotrack export | mapshot render --style dark --avatar $(wardrobe export casual) -o walk.png
  mapshot render route.json --style osm --format svg -o walk.svg
  mapshot render route.json --format gif --frames 24 -o walk.gif
  mapshot render route.json --format mp4 -o walk.mp4
`)
}

func (a *App) runRender(args []string) int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(a.Stderr, "mapshot render: %v\n", err)
		return 1
	}

	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	styleName := fs.String("style", cfg.DefaultStyle, "Map style: osm, dark, light, voyager, offline")
	width := fs.Int("width", cfg.Width, "Canvas width in pixels")
	height := fs.Int("height", cfg.Height, "Canvas height in pixels")
	zoom := fs.Int("zoom", 0, "Force slippy-map zoom level (0 = auto-fit)")
	padding := fs.Int("padding", 96, "Route fit padding in pixels")
	colorHex := fs.String("color", "", "Route polyline hex color (default from style)")
	lineWidth := fs.Float64("line-width", 5.0, "Route polyline stroke width")
	title := fs.String("title", "", "Override title in stats HUD")
	showStats := fs.Bool("stats", true, "Show stats HUD overlay")
	noStats := fs.Bool("no-stats", false, "Hide stats HUD overlay")
	avatar := fs.String("avatar", "", "Avatar image path (PNG/JPEG) or wardrobe manifest JSON")
	avatarPos := fs.String("avatar-pos", "end", "Avatar badge placement: end, start, corner")
	avatarSize := fs.Int("avatar-size", 76, "Avatar badge diameter in pixels")
	format := fs.String("format", "", "Output format: png, svg, gif, mp4 (inferred from -o if omitted)")
	outPath := fs.String("out", "", "Output file path (omit or '-' for stdout)")
	outShort := fs.String("o", "", "Alias for --out")
	cacheDir := fs.String("cache-dir", cfg.CacheDir, "Local tile cache directory")
	offline := fs.Bool("offline", false, "Use only local cache / procedural grid (no HTTP fetches)")
	frames := fs.Int("frames", 24, "Animation frame count for gif/mp4")
	fps := fs.Int("fps", 10, "Frames per second for gif/mp4")
	asJSON := fs.Bool("json", false, "Emit JSON metadata when writing to a file (-o)")

	if err := parseFlagsAnyOrder(fs, args); err != nil {
		return 2
	}

	style, err := tiles.GetStyle(*styleName)
	if err != nil {
		fmt.Fprintf(a.Stderr, "mapshot render: %v\n", err)
		return 2
	}

	var reader io.Reader = a.Stdin
	var closeIn func() = func() {}
	pos := fs.Args()
	if len(pos) > 0 && pos[0] != "-" {
		fh, err := os.Open(pos[0])
		if err != nil {
			fmt.Fprintf(a.Stderr, "mapshot render: open %s: %v\n", pos[0], err)
			return 1
		}
		reader = fh
		closeIn = func() { _ = fh.Close() }
	}
	defer closeIn()

	rt, err := route.Parse(reader)
	if err != nil {
		fmt.Fprintf(a.Stderr, "mapshot render: %v\n", err)
		return 1
	}

	dest := *outPath
	if dest == "" {
		dest = *outShort
	}

	outFmt := strings.ToLower(strings.TrimSpace(*format))
	if outFmt == "" && dest != "" && dest != "-" {
		switch strings.ToLower(filepath.Ext(dest)) {
		case ".svg":
			outFmt = "svg"
		case ".gif":
			outFmt = "gif"
		case ".mp4":
			outFmt = "mp4"
		default:
			outFmt = "png"
		}
	}
	if outFmt == "" {
		outFmt = "png"
	}

	statsEnabled := *showStats && !*noStats
	routeColor := *colorHex
	if routeColor == "" {
		routeColor = style.AccentColor
	}

	opts := render.Options{
		Width:      *width,
		Height:     *height,
		Zoom:       *zoom,
		Padding:    *padding,
		Style:      style,
		RouteColor: routeColor,
		LineWidth:  *lineWidth,
		ShowStats:  statsEnabled,
		Title:      *title,
		AvatarPath: strings.TrimSpace(*avatar),
		AvatarPos:  *avatarPos,
		AvatarSize: *avatarSize,
		Frames:     *frames,
		FPS:        *fps,
	}

	ttl := time.Duration(cfg.CacheTTLHours) * time.Hour
	fetcher := tiles.NewFetcher(*cacheDir, ttl, cfg.UserAgent, *offline || style.Name == "offline")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// MP4 writes directly to a file path (ffmpeg requires seekable output for faststart)
	if outFmt == "mp4" {
		if dest == "" || dest == "-" {
			fmt.Fprintln(a.Stderr, "mapshot render: mp4 output requires -o <path.mp4>")
			return 2
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintf(a.Stderr, "mapshot render: %v\n", err)
			return 1
		}
		res, err := render.WriteMP4(ctx, dest, rt, fetcher, opts)
		if err != nil {
			fmt.Fprintf(a.Stderr, "mapshot render: %v\n", err)
			return 1
		}
		a.emitRenderReport(dest, outFmt, res, *asJSON)
		return 0
	}

	var w io.Writer = a.Stdout
	var closeOut func() = func() {}
	writingFile := dest != "" && dest != "-"
	if writingFile {
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintf(a.Stderr, "mapshot render: %v\n", err)
			return 1
		}
		fh, err := os.Create(dest)
		if err != nil {
			fmt.Fprintf(a.Stderr, "mapshot render: create %s: %v\n", dest, err)
			return 1
		}
		w = fh
		closeOut = func() { _ = fh.Close() }
	}
	defer closeOut()

	var res *render.RenderResult
	switch outFmt {
	case "png":
		res, err = render.WritePNG(ctx, w, rt, fetcher, opts)
	case "svg":
		res, err = render.WriteSVG(w, rt, opts)
	case "gif":
		res, err = render.WriteGIF(ctx, w, rt, fetcher, opts)
	default:
		fmt.Fprintf(a.Stderr, "mapshot render: unsupported format %q (expected png, svg, gif, mp4)\n", outFmt)
		return 2
	}
	if err != nil {
		fmt.Fprintf(a.Stderr, "mapshot render: %v\n", err)
		return 1
	}

	if writingFile {
		a.emitRenderReport(dest, outFmt, res, *asJSON)
	}
	return 0
}

func (a *App) emitRenderReport(dest, format string, res *render.RenderResult, asJSON bool) {
	if asJSON {
		payload := map[string]any{
			"output": dest,
			"format": format,
			"width":  res.Width,
			"height": res.Height,
			"zoom":   res.Zoom,
			"style":  res.Style,
			"points": res.Points,
			"tiles":  res.TileStats,
		}
		enc := json.NewEncoder(a.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		return
	}
	fmt.Fprintf(a.Stdout, "Rendered %s (%s %dx%d, style=%s, zoom=%d, points=%d)\n",
		dest, strings.ToUpper(format), res.Width, res.Height, res.Style, res.Zoom, res.Points)
}

func (a *App) runStyles(args []string) int {
	fs := flag.NewFlagSet("styles", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	asJSON := fs.Bool("json", false, "Output as JSON")
	if err := parseFlagsAnyOrder(fs, args); err != nil {
		return 2
	}
	styles := tiles.ListStyles()
	if *asJSON {
		enc := json.NewEncoder(a.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(styles)
		return 0
	}
	for _, s := range styles {
		fmt.Fprintf(a.Stdout, "%-10s %s\n", s.Name, s.Description)
	}
	return 0
}

func (a *App) runCache(args []string) int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(a.Stderr, "mapshot cache: %v\n", err)
		return 1
	}
	if len(args) == 0 {
		args = []string{"info"}
	}
	switch args[0] {
	case "info":
		fs := flag.NewFlagSet("cache info", flag.ContinueOnError)
		fs.SetOutput(a.Stderr)
		cacheDir := fs.String("cache-dir", cfg.CacheDir, "Tile cache directory")
		asJSON := fs.Bool("json", false, "Output as JSON")
		if err := parseFlagsAnyOrder(fs, args[1:]); err != nil {
			return 2
		}
		info, err := tiles.InspectCache(*cacheDir)
		if err != nil {
			fmt.Fprintf(a.Stderr, "mapshot cache info: %v\n", err)
			return 1
		}
		if *asJSON {
			enc := json.NewEncoder(a.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(info)
			return 0
		}
		fmt.Fprintf(a.Stdout, "Cache Dir: %s\nTiles:     %d\nSize:      %.2f MB (%d bytes)\n",
			info.Dir, info.TileCount, float64(info.TotalBytes)/(1024*1024), info.TotalBytes)
		return 0

	case "clear":
		fs := flag.NewFlagSet("cache clear", flag.ContinueOnError)
		fs.SetOutput(a.Stderr)
		cacheDir := fs.String("cache-dir", cfg.CacheDir, "Tile cache directory")
		if err := parseFlagsAnyOrder(fs, args[1:]); err != nil {
			return 2
		}
		if err := tiles.ClearCache(*cacheDir); err != nil {
			fmt.Fprintf(a.Stderr, "mapshot cache clear: %v\n", err)
			return 1
		}
		fmt.Fprintf(a.Stdout, "Cleared tile cache at %s\n", *cacheDir)
		return 0

	default:
		fmt.Fprintf(a.Stderr, "mapshot cache: unknown subcommand %q (expected info or clear)\n", args[0])
		return 2
	}
}

func (a *App) runVersion(args []string) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	asJSON := fs.Bool("json", false, "Output as JSON")
	_ = parseFlagsAnyOrder(fs, args)
	if *asJSON {
		enc := json.NewEncoder(a.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]string{
			"name":    "mapshot",
			"version": Version,
			"commit":  Commit,
			"date":    Date,
		})
		return 0
	}
	fmt.Fprintf(a.Stdout, "mapshot %s (commit %s, built %s)\n", Version, Commit, Date)
	return 0
}

func parseFlagsAnyOrder(fs *flag.FlagSet, args []string) error {
	boolFlags := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) {
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			boolFlags[f.Name] = true
		}
	})
	var flagsPart, posPart []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			posPart = append(posPart, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flagsPart = append(flagsPart, arg)
			if !strings.Contains(arg, "=") {
				name := strings.TrimLeft(arg, "-")
				if !boolFlags[name] && i+1 < len(args) {
					i++
					flagsPart = append(flagsPart, args[i])
				}
			}
		} else {
			posPart = append(posPart, arg)
		}
	}
	return fs.Parse(append(flagsPart, posPart...))
}
