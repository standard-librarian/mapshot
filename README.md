# mapshot

A standalone, zero-CGO, Unix-composable Go CLI that renders GPS routes (`route.json` or GeoJSON) onto styled map tiles with local disk caching, optional avatar overlays, frosted stats HUDs, and PNG / SVG / animated GIF / MP4 output.

## Features

- **Unix-composable**: reads `route.json` from `stdin` or a file, writes to `-o <path>` or `stdout`, and supports `--json` reporting.
- **Multiple map styles**: `osm` (OpenStreetMap), `dark` (CartoDB Dark Matter), `light` (CartoDB Positron), `voyager` (CartoDB Voyager), and `offline` (procedural cartographic grid).
- **Local tile caching**: tiles are cached in `~/.cache/mapshot/tiles/` with configurable TTL (`mapshot cache info|clear`). Automatic offline fallback ensures rendering never fails without network.
- **Avatar & stats overlays**: pass `--avatar <image.png|manifest.json>` (works seamlessly with `$(wardrobe export <preset>)`) and toggle the frosted stats HUD (`--stats` / `--no-stats`).
- **Multi-format output**: high-res `png`, standalone vector `svg` (with embedded base64 avatar), pure-Go animated `gif`, and optional `mp4` (when `ffmpeg` is on `PATH`).

## Installation

### From Source
```bash
go install github.com/standard-librarian/mapshot/cmd/mapshot@latest
```

### Homebrew (via GoReleaser tap)
```bash
brew install standard-librarian/tap/mapshot
```

### Local Build
```bash
make install # installs to ~/.local/bin/mapshot
```

## Quick Start

```bash
# Pipe directly from geotrack + wardrobe
geotrack export | mapshot render --style dark --avatar $(wardrobe export casual) -o walk.png

# Render standalone vector SVG
mapshot render route.json --style light --format svg -o walk.svg

# Render animated GIF (pure Go, no external tools needed)
geotrack export | mapshot render --style dark --format gif --frames 24 -o walk.gif

# Render MP4 video (requires ffmpeg)
geotrack export | mapshot render --style osm --format mp4 -o walk.mp4

# Manage local tile cache
mapshot cache info --json
mapshot cache clear
```

## Configuration

`mapshot` reads optional defaults from `~/.config/mapshot/config.json` (override with `MAPSHOT_CONFIG_DIR`) and caches tiles in `~/.cache/mapshot/tiles/` (override with `MAPSHOT_CACHE_DIR`).

## License

MIT
