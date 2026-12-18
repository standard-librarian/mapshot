package tiles

import (
	"fmt"
	"image/color"
	"sort"
	"strings"
)

// Style defines a map tile source and theme palette.
type Style struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	URLTemplate string     `json:"url_template"`
	Attribution string     `json:"attribution"`
	DarkTheme   bool       `json:"dark_theme"`
	BgColor     color.RGBA `json:"-"`
	GridColor   color.RGBA `json:"-"`
	SubGrid     color.RGBA `json:"-"`
	AccentColor string     `json:"accent_color"`
}

var builtinStyles = map[string]Style{
	"osm": {
		Name:        "osm",
		Description: "OpenStreetMap Standard cartography",
		URLTemplate: "https://tile.openstreetmap.org/{z}/{x}/{y}.png",
		Attribution: "OSM contributors",
		DarkTheme:   false,
		BgColor:     color.RGBA{235, 238, 240, 255},
		GridColor:   color.RGBA{208, 216, 222, 255},
		SubGrid:     color.RGBA{222, 228, 232, 255},
		AccentColor: "#2563EB",
	},
	"dark": {
		Name:        "dark",
		Description: "CartoDB Dark Matter minimalist dark map",
		URLTemplate: "https://a.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}.png",
		Attribution: "OSM & CARTO",
		DarkTheme:   true,
		BgColor:     color.RGBA{18, 24, 34, 255},
		GridColor:   color.RGBA{34, 46, 64, 255},
		SubGrid:     color.RGBA{24, 33, 46, 255},
		AccentColor: "#38BDF8",
	},
	"light": {
		Name:        "light",
		Description: "CartoDB Positron clean light map",
		URLTemplate: "https://a.basemaps.cartocdn.com/light_all/{z}/{x}/{y}.png",
		Attribution: "OSM & CARTO",
		DarkTheme:   false,
		BgColor:     color.RGBA{244, 246, 248, 255},
		GridColor:   color.RGBA{218, 224, 230, 255},
		SubGrid:     color.RGBA{232, 236, 240, 255},
		AccentColor: "#0EA5E9",
	},
	"voyager": {
		Name:        "voyager",
		Description: "CartoDB Voyager balanced color map",
		URLTemplate: "https://a.basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png",
		Attribution: "OSM & CARTO",
		DarkTheme:   false,
		BgColor:     color.RGBA{242, 239, 233, 255},
		GridColor:   color.RGBA{216, 212, 204, 255},
		SubGrid:     color.RGBA{230, 226, 218, 255},
		AccentColor: "#F97316",
	},
	"offline": {
		Name:        "offline",
		Description: "Offline procedural dark cartographic grid (no network)",
		URLTemplate: "",
		Attribution: "mapshot offline grid",
		DarkTheme:   true,
		BgColor:     color.RGBA{16, 22, 32, 255},
		GridColor:   color.RGBA{38, 52, 72, 255},
		SubGrid:     color.RGBA{24, 34, 48, 255},
		AccentColor: "#22D3EE",
	},
}

// GetStyle looks up a map style by name.
func GetStyle(name string) (Style, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		key = "dark"
	}
	s, ok := builtinStyles[key]
	if !ok {
		return Style{}, fmt.Errorf("unknown style %q (available: osm, dark, light, voyager, offline)", name)
	}
	return s, nil
}

// ListStyles returns all available built-in map styles sorted by name.
func ListStyles() []Style {
	out := make([]Style, 0, len(builtinStyles))
	for _, s := range builtinStyles {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}
