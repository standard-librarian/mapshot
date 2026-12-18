package render

import (
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/standard-librarian/mapshot/internal/route"
	"github.com/standard-librarian/mapshot/internal/tiles"
)

// WriteSVG renders a standalone vector SVG map card with optional embedded avatar and stats HUD.
func WriteSVG(w io.Writer, rt *route.Route, opts Options) (*RenderResult, error) {
	if len(rt.Points) == 0 {
		return nil, fmt.Errorf("cannot render empty route")
	}
	if opts.Width <= 0 {
		opts.Width = 1200
	}
	if opts.Height <= 0 {
		opts.Height = 800
	}
	if opts.Padding <= 0 {
		opts.Padding = 96
	}
	if opts.LineWidth <= 0 {
		opts.LineWidth = 5.0
	}
	if opts.AvatarSize <= 0 {
		opts.AvatarSize = 76
	}

	bottomPad := opts.Padding
	if opts.ShowStats {
		bottomPad += 44
	}
	vp := FitViewport(rt.Bounds, opts.Width, opts.Height, opts.Padding, bottomPad, opts.Zoom)

	accent := opts.RouteColor
	if accent == "" {
		accent = opts.Style.AccentColor
	}
	if accent == "" {
		accent = "#38BDF8"
	}

	bgHex := fmt.Sprintf("#%02x%02x%02x", opts.Style.BgColor.R, opts.Style.BgColor.G, opts.Style.BgColor.B)
	gridHex := fmt.Sprintf("#%02x%02x%02x", opts.Style.GridColor.R, opts.Style.GridColor.G, opts.Style.GridColor.B)
	cardBg := "#0f172ae0"
	cardBorder := "#334155"
	textPrimary := "#f8fafc"
	textSecondary := "#94a3b8"
	if !opts.Style.DarkTheme {
		cardBg = "#ffffffea"
		cardBorder = "#cbd5e1"
		textPrimary = "#0f172a"
		textSecondary = "#475569"
	}

	var ptsBuilder strings.Builder
	var startX, startY, endX, endY float64
	for i, p := range rt.Points {
		x, y := vp.Project(p.Lat, p.Lon)
		if i == 0 {
			startX, startY = x, y
			fmt.Fprintf(&ptsBuilder, "M %.2f %.2f", x, y)
		} else {
			fmt.Fprintf(&ptsBuilder, " L %.2f %.2f", x, y)
		}
		endX, endY = x, y
	}

	// Optional embedded avatar data URI
	avatarSVG := ""
	if opts.AvatarPath != "" {
		resolved, err := ResolveAvatarPath(opts.AvatarPath)
		if err != nil {
			return nil, err
		}
		rawAvatar, err := os.ReadFile(resolved)
		if err != nil {
			return nil, fmt.Errorf("read avatar %s: %w", resolved, err)
		}
		mime := "image/png"
		if ext := strings.ToLower(filepath.Ext(resolved)); ext == ".jpg" || ext == ".jpeg" {
			mime = "image/jpeg"
		}
		dataURI := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(rawAvatar)
		r := float64(opts.AvatarSize) / 2.0
		ax, ay := endX, endY-r-14
		switch opts.AvatarPos {
		case "start":
			ax, ay = startX, startY-r-14
		case "corner":
			ax = float64(vp.Width) - r - 28
			ay = r + 28
		}
		avatarSVG = fmt.Sprintf(`
  <defs>
    <clipPath id="avatar-clip">
      <circle cx="%.1f" cy="%.1f" r="%.1f"/>
    </clipPath>
  </defs>
  <circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s"/>
  <circle cx="%.1f" cy="%.1f" r="%.1f" fill="#ffffff"/>
  <image href="%s" x="%.1f" y="%.1f" width="%d" height="%d" clip-path="url(#avatar-clip)" preserveAspectRatio="xMidYMid slice"/>`,
			ax, ay, r,
			ax, ay, r+3.5, accent,
			ax, ay, r+0.5,
			dataURI, ax-r, ay-r, opts.AvatarSize, opts.AvatarSize,
		)
	}

	statsSVG := ""
	if opts.ShowStats {
		title := opts.Title
		if title == "" {
			title = rt.Name
		}
		if title == "" {
			title = rt.ID
		}
		if title == "" {
			title = "Route"
		}
		parts := []string{fmt.Sprintf("%.2f km", rt.Stats.DistanceKM)}
		if rt.Stats.DurationS > 0 {
			parts = append(parts, formatDurationShort(rt.Stats.DurationS))
		}
		if rt.Stats.AvgSpeedKMH > 0 {
			parts = append(parts, fmt.Sprintf("%.1f km/h", rt.Stats.AvgSpeedKMH))
		}
		if rt.Stats.ElevationGainM > 0 {
			parts = append(parts, fmt.Sprintf("+%.0fm", rt.Stats.ElevationGainM))
		}
		cardY := vp.Height - 98
		statsSVG = fmt.Sprintf(`
  <g font-family="ui-sans-serif, system-ui, -apple-system, sans-serif">
    <rect x="24" y="%d" width="420" height="74" rx="12" fill="%s" stroke="%s" stroke-width="1"/>
    <rect x="34" y="%d" width="5" height="46" rx="2.5" fill="%s"/>
    <text x="50" y="%d" fill="%s" font-size="18" font-weight="700">%s</text>
    <text x="50" y="%d" fill="%s" font-size="14" font-weight="500">%s</text>
  </g>`,
			cardY, cardBg, cardBorder,
			cardY+14, accent,
			cardY+32, textPrimary, html.EscapeString(title),
			cardY+56, textSecondary, html.EscapeString(strings.Join(parts, "  •  ")),
		)
	}

	svg := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">
  <defs>
    <pattern id="grid" width="64" height="64" patternUnits="userSpaceOnUse">
      <path d="M 64 0 L 0 0 0 64" fill="none" stroke="%s" stroke-width="1" opacity="0.45"/>
    </pattern>
  </defs>
  <rect width="100%%" height="100%%" fill="%s"/>
  <rect width="100%%" height="100%%" fill="url(#grid)"/>
  <path d="%s" fill="none" stroke="%s" stroke-width="%.1f" stroke-linecap="round" stroke-linejoin="round" opacity="0.28"/>
  <path d="%s" fill="none" stroke="%s" stroke-width="%.1f" stroke-linecap="round" stroke-linejoin="round"/>
  <circle cx="%.2f" cy="%.2f" r="8" fill="#ffffff"/>
  <circle cx="%.2f" cy="%.2f" r="5.5" fill="#22c55e"/>
  <circle cx="%.2f" cy="%.2f" r="8" fill="#ffffff"/>
  <circle cx="%.2f" cy="%.2f" r="5.5" fill="#f43f5e"/>%s%s
</svg>
`,
		vp.Width, vp.Height, vp.Width, vp.Height,
		gridHex, bgHex,
		ptsBuilder.String(), accent, opts.LineWidth+6,
		ptsBuilder.String(), accent, opts.LineWidth,
		startX, startY, startX, startY,
		endX, endY, endX, endY,
		avatarSVG, statsSVG,
	)

	if _, err := io.WriteString(w, svg); err != nil {
		return nil, err
	}
	return &RenderResult{
		Zoom:      vp.Zoom,
		Width:     vp.Width,
		Height:    vp.Height,
		Style:     opts.Style.Name,
		Points:    len(rt.Points),
		TileStats: tiles.FetchStats{},
	}, nil
}
