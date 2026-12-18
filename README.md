<p align="center">
  <img src="assets/hero.jpg" alt="mapshot — Composable Map & GPS Route Renderer" width="100%" />
</p>

<h1 align="center">mapshot</h1>

<p align="center">
  <strong>Zero-CGO, Unix-composable Go CLI that renders GPS routes onto styled map tiles with local caching, avatar overlays, frosted stats HUDs, and PNG / SVG / animated GIF / MP4 output.</strong>
</p>

<p align="center">
  <a href="https://github.com/standard-librarian/mapshot/actions/workflows/ci.yml"><img src="https://github.com/standard-librarian/mapshot/actions/workflows/ci.yml/badge.svg" alt="CI Status" /></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.24+" /></a>
  <a href="https://pkg.go.dev/github.com/standard-librarian/mapshot"><img src="https://pkg.go.dev/badge/github.com/standard-librarian/mapshot.svg" alt="Go Reference" /></a>
  <a href="https://github.com/standard-librarian/mapshot/releases"><img src="https://img.shields.io/github/v/release/standard-librarian/mapshot?include_prereleases&color=38BDF8" alt="Release" /></a>
  <img src="https://img.shields.io/badge/CGO-0%20(Static%20Binary)-10B981" alt="Zero CGO" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-F97316.svg" alt="MIT License" /></a>
</p>

<p align="center">
  Part of the composable geo CLI suite:
  <a href="https://github.com/standard-librarian/geotrack">geotrack</a> •
  <strong>mapshot</strong> •
  <a href="https://github.com/standard-librarian/wardrobe">wardrobe</a>
</p>

---

## Visual Showcase

Every image below was rendered directly by `mapshot` using a real GPS loop exported from [`geotrack`](https://github.com/standard-librarian/geotrack) and avatar sprites exported from [`wardrobe`](https://github.com/standard-librarian/wardrobe).

<table>
  <tr>
    <td width="50%">
      <img src="assets/demo-osm.jpg" alt="OpenStreetMap route render with casual avatar and frosted stats HUD" width="100%" />
      <p align="center"><strong>OpenStreetMap (<code>--style osm</code>)</strong><br/>Live map tiles + circular avatar badge + frosted HUD</p>
    </td>
    <td width="50%">
      <img src="assets/demo-offline.png" alt="Offline procedural dark cartographic grid render" width="100%" />
      <p align="center"><strong>Offline Grid (<code>--style offline</code>)</strong><br/>Zero-network procedural dark cartography fallback</p>
    </td>
  </tr>
</table>

### Pure-Go Animated Route Replay (`--format gif`)

No headless browser, no ImageMagick, no external dependencies — animated GIF route replays are encoded directly in pure Go:

<p align="center">
  <img src="assets/demo-animated.gif" alt="Pure-Go animated GIF route replay rendered by mapshot" width="75%" />
</p>

## Rendering Pipeline

<p align="center">
  <img src="assets/pipeline.svg" alt="mapshot composable rendering pipeline" width="100%" />
</p>

## Features

- **Unix-composable** — Reads `route.json` or GeoJSON from `stdin` or a file, writes image bytes to `-o <path>` or `stdout`, and emits structured metadata via `--json`.
- **Multiple map styles** — Built-in `osm` (OpenStreetMap), `dark` (CartoDB Dark Matter), `light` (CartoDB Positron), `voyager` (CartoDB Voyager), and `offline` (procedural dark cartographic grid).
- **Local disk tile cache + offline fallback** — Caches Slippy Map tiles in `~/.cache/mapshot/tiles/` with configurable TTL (`mapshot cache info|clear`). Gracefully falls back to procedural grid tiles when offline.
- **Avatar & frosted stats HUD overlays** — Pass `--avatar <image.png|manifest.json>` (designed to compose directly with `$(wardrobe export <preset>)`) with configurable placement (`end`, `start`, `corner`) and toggleable HUD (`--stats` / `--no-stats`).
- **Four output formats** — High-res raster `png`, standalone vector `svg` (with embedded base64 avatar), pure-Go animated `gif`, and H.264 `mp4` (when `ffmpeg` is available on `PATH`).
- **Pure Go, zero CGO** — Compiles to a single fast static binary across macOS, Linux, and Windows.

## Installation

### Homebrew

```bash
brew install standard-librarian/tap/mapshot
```

### Go Install

```bash
go install github.com/standard-librarian/mapshot/cmd/mapshot@latest
```

### Prebuilt Binaries (GoReleaser)

Download prebuilt archives for macOS, Linux, and Windows (`amd64` / `arm64`) from [GitHub Releases](https://github.com/standard-librarian/mapshot/releases).

### Build from Source

```bash
git clone https://github.com/standard-librarian/mapshot.git
cd mapshot
make install   # installs static binary to ~/.local/bin/mapshot
```

## Quick Start

```bash
# 1. Compose geotrack + wardrobe + mapshot in a single Unix pipeline
geotrack export | mapshot render --style osm --avatar $(wardrobe export casual) -o walk.png

# 2. Render offline without any network requests
mapshot render route.json --style offline --width 1200 --height 720 -o offline.png

# 3. Render standalone vector SVG (great for docs & crisp scaling)
mapshot render route.json --style light --format svg -o walk.svg

# 4. Render a pure-Go animated GIF route replay
geotrack export | mapshot render --style osm --format gif --frames 24 --fps 10 -o replay.gif

# 5. Render an H.264 MP4 video (requires ffmpeg on PATH)
geotrack export | mapshot render --style osm --format mp4 --frames 48 --fps 24 -o replay.mp4

# 6. Inspect available styles or manage the tile cache
mapshot styles
mapshot cache info --json
mapshot cache clear
```

## CLI Reference

### Commands

| Command | Description |
| :--- | :--- |
| `mapshot render [route.json]` | Render a `route.json` or GeoJSON (file or `stdin`) to PNG, SVG, GIF, or MP4 |
| `mapshot styles` | List built-in map tile styles (`--json` supported) |
| `mapshot cache info` | Show tile cache directory, tile count, and disk usage (`--json` supported) |
| `mapshot cache clear` | Purge all cached map tiles from disk |
| `mapshot version` | Show version, commit, and build date (`--json` supported) |

### `render` Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--style` | `dark` | Map style: `osm`, `dark`, `light`, `voyager`, `offline` |
| `--width`, `--height` | `1200`, `800` | Output canvas dimensions in pixels |
| `--zoom` | `0` | Force Slippy Map zoom level (`0` = automatic route fit) |
| `--padding` | `96` | Route auto-fit padding in pixels |
| `--color` | *(from style)* | Route polyline hex color (e.g. `#38BDF8`, `#F97316`) |
| `--line-width` | `5.0` | Route polyline stroke width |
| `--title` | *(from route)* | Override title displayed in the stats HUD |
| `--stats` / `--no-stats` | `true` | Show or hide the frosted stats HUD overlay |
| `--avatar` | — | Avatar image (`PNG`/`JPEG`) or `wardrobe` manifest JSON path |
| `--avatar-pos` | `end` | Avatar badge placement: `end`, `start`, `corner` |
| `--avatar-size` | `76` | Circular avatar badge diameter in pixels |
| `--format` | *(inferred)* | Output format: `png`, `svg`, `gif`, `mp4` (inferred from `-o` extension) |
| `-o`, `--out` | stdout | Output file path (`-` or omitted writes binary to stdout) |
| `--frames`, `--fps` | `24`, `10` | Frame count and framerate for `gif` / `mp4` animations |
| `--cache-dir` | `~/.cache/mapshot/tiles` | Local tile cache directory |
| `--offline` | `false` | Use only local cache / procedural grid (no HTTP requests) |
| `--json` | `false` | Emit JSON render report to stdout when writing to `-o` |

## Configuration

`mapshot` reads optional defaults from `~/.config/mapshot/config.json`:

```json
{
  "default_style": "osm",
  "width": 1200,
  "height": 800,
  "cache_ttl_hours": 720,
  "route_color": "#2563EB"
}
```

| Environment Variable | Purpose |
| :--- | :--- |
| `MAPSHOT_CONFIG_DIR` | Override config directory (default `~/.config/mapshot`) |
| `MAPSHOT_CACHE_DIR` | Override tile cache directory (default `~/.cache/mapshot/tiles`) |
| `XDG_CONFIG_HOME` / `XDG_CACHE_HOME` | Standard XDG base directories |

## Development

```bash
make test   # go test -v -race ./...
make vet    # go vet ./...
make build  # CGO_ENABLED=0 static build to bin/mapshot
```

## License

MIT — see [LICENSE](LICENSE).
