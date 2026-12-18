package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIRenderFromStdin(t *testing.T) {
	t.Setenv("MAPSHOT_CONFIG_DIR", t.TempDir())
	t.Setenv("MAPSHOT_CACHE_DIR", t.TempDir())

	routeJSON := `{
  "version": "1",
  "id": "smoke",
  "name": "Smoke Route",
  "points": [
    {"lat": 30.0444, "lon": 31.2357, "time": "2026-12-18T08:00:00Z"},
    {"lat": 30.0490, "lon": 31.2400, "time": "2026-12-18T08:12:00Z"}
  ]
}`
	outPNG := filepath.Join(t.TempDir(), "out.png")
	var out, errBuf bytes.Buffer
	app := &App{Stdin: strings.NewReader(routeJSON), Stdout: &out, Stderr: &errBuf}
	code := app.Run([]string{"render", "--style", "dark", "--offline", "--width", "400", "--height", "300", "-o", outPNG, "--json"})
	if code != 0 {
		t.Fatalf("mapshot render failed (%d): %s", code, errBuf.String())
	}
	var report map[string]any
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v (%s)", err, out.String())
	}
	if _, err := os.Stat(outPNG); err != nil {
		t.Fatalf("expected output png at %s: %v", outPNG, err)
	}
}
