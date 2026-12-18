package render

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"time"

	"github.com/standard-librarian/mapshot/internal/route"
	"github.com/standard-librarian/mapshot/internal/tiles"
)

// Options configures map rendering across PNG, SVG, GIF, and MP4 outputs.
type Options struct {
	Width      int
	Height     int
	Zoom       int
	Padding    int
	Style      tiles.Style
	RouteColor string
	LineWidth  float64
	ShowStats  bool
	Title      string
	AvatarPath string
	AvatarPos  string // "end" (default), "start", "corner"
	AvatarSize int
	Frames     int // For GIF/MP4 animation
	FPS        int // For GIF/MP4 animation
}

// DefaultOptions returns sensible defaults.
func DefaultOptions(style tiles.Style) Options {
	return Options{
		Width:      1200,
		Height:     800,
		Zoom:       0,
		Padding:    96,
		Style:      style,
		RouteColor: style.AccentColor,
		LineWidth:  5.0,
		ShowStats:  true,
		AvatarPos:  "end",
		AvatarSize: 76,
		Frames:     30,
		FPS:        12,
	}
}

// RenderResult captures metadata about a completed render.
type RenderResult struct {
	Zoom      int              `json:"zoom"`
	Width     int              `json:"width"`
	Height    int              `json:"height"`
	Style     string           `json:"style"`
	Points    int              `json:"points"`
	TileStats tiles.FetchStats `json:"tiles"`
}

// RenderCanvas composes the full map frame (basemap + route + markers + avatar + HUD) into an RGBA image.
func RenderCanvas(ctx context.Context, rt *route.Route, fetcher *tiles.Fetcher, opts Options) (*image.RGBA, Viewport, error) {
	if len(rt.Points) == 0 {
		return nil, Viewport{}, fmt.Errorf("cannot render empty route")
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

	var avatarImg image.Image
	if opts.AvatarPath != "" {
		var err error
		avatarImg, _, err = LoadAvatar(opts.AvatarPath)
		if err != nil {
			return nil, Viewport{}, err
		}
	}

	bottomPad := opts.Padding
	if opts.ShowStats {
		bottomPad += 44
	}
	vp := FitViewport(rt.Bounds, opts.Width, opts.Height, opts.Padding, bottomPad, opts.Zoom)
	base := composeBaseMap(ctx, vp, fetcher, opts.Style)

	frame := image.NewRGBA(base.Bounds())
	draw.Draw(frame, frame.Bounds(), base, image.Point{}, draw.Src)

	drawRouteOverlay(frame, vp, rt, opts, avatarImg, len(rt.Points))
	return frame, vp, nil
}

// WritePNG renders the route and encodes PNG bytes to w.
func WritePNG(ctx context.Context, w io.Writer, rt *route.Route, fetcher *tiles.Fetcher, opts Options) (*RenderResult, error) {
	img, vp, err := RenderCanvas(ctx, rt, fetcher, opts)
	if err != nil {
		return nil, err
	}
	if err := png.Encode(w, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return &RenderResult{
		Zoom:      vp.Zoom,
		Width:     vp.Width,
		Height:    vp.Height,
		Style:     opts.Style.Name,
		Points:    len(rt.Points),
		TileStats: fetcher.Stats(),
	}, nil
}

func composeBaseMap(ctx context.Context, vp Viewport, fetcher *tiles.Fetcher, style tiles.Style) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, vp.Width, vp.Height))
	bg := style.BgColor
	if bg.A == 0 {
		bg = color.RGBA{18, 24, 34, 255}
	}
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	coords := vp.VisibleTiles()
	tileImgs := fetcher.FetchBatch(ctx, style, coords)

	for _, c := range coords {
		tImg, ok := tileImgs[c]
		if !ok || tImg == nil {
			continue
		}
		dstX := int(math.Round(float64(c.X*tiles.TileSize) - vp.OriginX))
		dstY := int(math.Round(float64(c.Y*tiles.TileSize) - vp.OriginY))
		dstRect := image.Rect(dstX, dstY, dstX+tiles.TileSize, dstY+tiles.TileSize)
		draw.Draw(canvas, dstRect, tImg, tImg.Bounds().Min, draw.Over)
	}
	return canvas
}

func drawRouteOverlay(canvas *image.RGBA, vp Viewport, rt *route.Route, opts Options, avatarImg image.Image, uptoCount int) {
	if uptoCount > len(rt.Points) {
		uptoCount = len(rt.Points)
	}
	if uptoCount < 1 {
		return
	}

	accentHex := opts.RouteColor
	if accentHex == "" {
		accentHex = opts.Style.AccentColor
	}
	routeCol := ParseHexColor(accentHex, color.RGBA{56, 189, 248, 255})

	// Project points
	pts := make([][2]float64, uptoCount)
	for i := 0; i < uptoCount; i++ {
		px, py := vp.Project(rt.Points[i].Lat, rt.Points[i].Lon)
		pts[i] = [2]float64{px, py}
	}

	// 1. Soft outer glow / halo for readability on light & dark basemaps
	haloCol := color.RGBA{0, 0, 0, 80}
	if opts.Style.DarkTheme {
		haloCol = color.RGBA{routeCol.R, routeCol.G, routeCol.B, 70}
	}
	rHalf := opts.LineWidth / 2.0
	for i := 1; i < len(pts); i++ {
		drawCapsule(canvas, pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], rHalf+3.0, haloCol)
	}

	// 2. Crisp core polyline
	for i := 1; i < len(pts); i++ {
		drawCapsule(canvas, pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], rHalf, routeCol)
	}

	// 3. Start marker (green with white halo)
	start := pts[0]
	drawCircle(canvas, start[0], start[1], 9.5, color.RGBA{0, 0, 0, 90})
	drawCircle(canvas, start[0], start[1], 8.0, color.RGBA{255, 255, 255, 255})
	drawCircle(canvas, start[0], start[1], 5.5, color.RGBA{34, 197, 94, 255})

	// 4. End marker (coral/red with white halo)
	end := pts[len(pts)-1]
	drawCircle(canvas, end[0], end[1], 9.5, color.RGBA{0, 0, 0, 90})
	drawCircle(canvas, end[0], end[1], 8.0, color.RGBA{255, 255, 255, 255})
	drawCircle(canvas, end[0], end[1], 5.5, color.RGBA{244, 63, 94, 255})

	// 5. Optional avatar badge
	if avatarImg != nil {
		ax, ay := end[0], end[1]-float64(opts.AvatarSize)/2.0-14
		switch opts.AvatarPos {
		case "start":
			ax, ay = start[0], start[1]-float64(opts.AvatarSize)/2.0-14
		case "corner":
			ax = float64(vp.Width) - float64(opts.AvatarSize)/2.0 - 28
			ay = float64(opts.AvatarSize)/2.0 + 28
		}
		// Keep avatar inside viewport bounds
		halfA := float64(opts.AvatarSize)/2.0 + 10
		if ax < halfA {
			ax = halfA
		}
		if ax > float64(vp.Width)-halfA {
			ax = float64(vp.Width) - halfA
		}
		if ay < halfA {
			ay = halfA
		}
		if ay > float64(vp.Height)-halfA-96 {
			ay = float64(vp.Height) - halfA - 96
		}
		drawAvatarBadge(canvas, avatarImg, ax, ay, opts.AvatarSize, routeCol)
	}

	// 6. Stats HUD card
	if opts.ShowStats {
		drawStatsHUD(canvas, rt, opts, routeCol)
	}

	// 7. Attribution badge (bottom-right)
	attr := opts.Style.Attribution
	if attr != "" {
		tw := measureTextWidth(attr, 1)
		bx := float64(vp.Width - tw - 22)
		by := float64(vp.Height - 26)
		bg := color.RGBA{15, 23, 42, 190}
		fg := color.RGBA{203, 213, 225, 255}
		if !opts.Style.DarkTheme {
			bg = color.RGBA{255, 255, 255, 210}
			fg = color.RGBA{51, 65, 85, 255}
		}
		drawRoundedRect(canvas, bx, by, float64(tw+14), 18, 5, bg, nil)
		drawText(canvas, int(bx)+7, int(by)+5, attr, 1, fg)
	}
}

func drawStatsHUD(canvas *image.RGBA, rt *route.Route, opts Options, accent color.RGBA) {
	title := opts.Title
	if title == "" {
		title = rt.Name
	}
	if title == "" {
		title = rt.ID
	}
	if title == "" {
		title = "ROUTE"
	}

	metrics := []string{
		fmt.Sprintf("%.2f KM", rt.Stats.DistanceKM),
	}
	if rt.Stats.DurationS > 0 {
		metrics = append(metrics, formatDurationShort(rt.Stats.DurationS))
	}
	if rt.Stats.AvgSpeedKMH > 0 {
		metrics = append(metrics, fmt.Sprintf("%.1f KM/H", rt.Stats.AvgSpeedKMH))
	}
	if rt.Stats.ElevationGainM > 0 {
		metrics = append(metrics, fmt.Sprintf("+%.0fM", rt.Stats.ElevationGainM))
	}
	metricLine := ""
	for i, m := range metrics {
		if i > 0 {
			metricLine += "  |  "
		}
		metricLine += m
	}

	titleScale := 2
	metricScale := 2
	wTitle := measureTextWidth(title, titleScale)
	wMetric := measureTextWidth(metricLine, metricScale)
	cardW := math.Max(float64(wTitle), float64(wMetric)) + 44
	if cardW < 280 {
		cardW = 280
	}
	maxW := float64(canvas.Bounds().Dx() - 48)
	if cardW > maxW {
		cardW = maxW
	}
	cardH := 78.0
	cardX := 24.0
	cardY := float64(canvas.Bounds().Dy()) - cardH - 22.0

	bg := color.RGBA{15, 23, 42, 224}
	border := color.RGBA{51, 65, 85, 220}
	titleCol := color.RGBA{248, 250, 252, 255}
	subCol := color.RGBA{148, 163, 184, 255}
	if !opts.Style.DarkTheme {
		bg = color.RGBA{255, 255, 255, 232}
		border = color.RGBA{203, 213, 225, 230}
		titleCol = color.RGBA{15, 23, 42, 255}
		subCol = color.RGBA{71, 85, 105, 255}
	}

	drawRoundedRect(canvas, cardX, cardY, cardW, cardH, 12, bg, &border)
	// Accent pill bar on left edge of HUD card
	drawRoundedRect(canvas, cardX+10, cardY+14, 5, cardH-28, 2.5, accent, nil)

	drawText(canvas, int(cardX)+24, int(cardY)+16, title, titleScale, titleCol)
	drawText(canvas, int(cardX)+24, int(cardY)+44, metricLine, metricScale, subCol)
}

func formatDurationShort(seconds float64) string {
	d := time.Duration(seconds * float64(time.Second)).Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%dH %02dM", h, m)
	}
	return fmt.Sprintf("%dM %02dS", m, s)
}
