package render

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/standard-librarian/mapshot/internal/route"
	"github.com/standard-librarian/mapshot/internal/tiles"
)

// WriteGIF renders a progressive route animation as an animated GIF using pure Go.
func WriteGIF(ctx context.Context, w io.Writer, rt *route.Route, fetcher *tiles.Fetcher, opts Options) (*RenderResult, error) {
	frames, vp, err := renderAnimationFrames(ctx, rt, fetcher, opts)
	if err != nil {
		return nil, err
	}

	fps := opts.FPS
	if fps <= 0 {
		fps = 10
	}
	delay := int(math.Round(100.0 / float64(fps)))
	if delay < 2 {
		delay = 2
	}

	outGIF := &gif.GIF{
		Image: make([]*image.Paletted, len(frames)),
		Delay: make([]int, len(frames)),
	}
	for i, f := range frames {
		pal := image.NewPaletted(f.Bounds(), palette.Plan9)
		draw.FloydSteinberg.Draw(pal, pal.Bounds(), f, image.Point{})
		outGIF.Image[i] = pal
		outGIF.Delay[i] = delay
		if i == len(frames)-1 {
			outGIF.Delay[i] = delay * 8 // Pause briefly on final completed route
		}
	}

	if err := gif.EncodeAll(w, outGIF); err != nil {
		return nil, fmt.Errorf("encode gif: %w", err)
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

// WriteMP4 renders an animated MP4 video via ffmpeg (must be installed on PATH).
func WriteMP4(ctx context.Context, outPath string, rt *route.Route, fetcher *tiles.Fetcher, opts Options) (*RenderResult, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("mp4 rendering requires ffmpeg on PATH (try --format gif for pure-Go animation): %w", err)
	}

	// Ensure even dimensions for H.264 yuv420p
	if opts.Width%2 != 0 {
		opts.Width++
	}
	if opts.Height%2 != 0 {
		opts.Height++
	}

	frames, vp, err := renderAnimationFrames(ctx, rt, fetcher, opts)
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "mapshot-mp4-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	// Duplicate final frame a few times for a nice ending hold
	totalFrames := append(frames, frames[len(frames)-1], frames[len(frames)-1], frames[len(frames)-1], frames[len(frames)-1])
	for i, f := range totalFrames {
		fp := filepath.Join(tmpDir, fmt.Sprintf("frame_%04d.png", i))
		fh, err := os.Create(fp)
		if err != nil {
			return nil, err
		}
		encErr := png.Encode(fh, f)
		_ = fh.Close()
		if encErr != nil {
			return nil, encErr
		}
	}

	fps := opts.FPS
	if fps <= 0 {
		fps = 12
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-y",
		"-framerate", strconv.Itoa(fps),
		"-i", filepath.Join(tmpDir, "frame_%04d.png"),
		"-c:v", "libx264",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		outPath,
	)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg failed: %w (%s)", err, stderr.String())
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

func renderAnimationFrames(ctx context.Context, rt *route.Route, fetcher *tiles.Fetcher, opts Options) ([]*image.RGBA, Viewport, error) {
	if len(rt.Points) == 0 {
		return nil, Viewport{}, fmt.Errorf("cannot animate empty route")
	}
	if opts.Width <= 0 {
		opts.Width = 800
	}
	if opts.Height <= 0 {
		opts.Height = 600
	}
	if opts.Padding <= 0 {
		opts.Padding = 72
	}
	if opts.LineWidth <= 0 {
		opts.LineWidth = 5.0
	}
	if opts.AvatarSize <= 0 {
		opts.AvatarSize = 64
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

	numFrames := opts.Frames
	if numFrames <= 0 {
		numFrames = 24
	}
	if numFrames > len(rt.Points) && len(rt.Points) > 1 {
		numFrames = len(rt.Points)
	}
	if numFrames < 2 {
		numFrames = 2
	}

	frames := make([]*image.RGBA, 0, numFrames)
	for i := 0; i < numFrames; i++ {
		progress := float64(i+1) / float64(numFrames)
		upto := int(math.Ceil(progress * float64(len(rt.Points))))
		if upto < 1 {
			upto = 1
		}
		if upto > len(rt.Points) {
			upto = len(rt.Points)
		}
		frame := image.NewRGBA(base.Bounds())
		draw.Draw(frame, frame.Bounds(), base, image.Point{}, draw.Src)
		drawRouteOverlay(frame, vp, rt, opts, avatarImg, upto)
		frames = append(frames, frame)
	}
	return frames, vp, nil
}
