package route

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"time"
)

// Point represents a route coordinate.
type Point struct {
	Lat  float64   `json:"lat"`
	Lon  float64   `json:"lon"`
	Ele  *float64  `json:"ele,omitempty"`
	Time time.Time `json:"time,omitempty"`
}

// Bounds is the geographic bounding box of the route.
type Bounds struct {
	MinLat float64 `json:"min_lat"`
	MaxLat float64 `json:"max_lat"`
	MinLon float64 `json:"min_lon"`
	MaxLon float64 `json:"max_lon"`
}

// Stats holds summary route metrics for HUD overlays.
type Stats struct {
	PointCount     int       `json:"point_count"`
	DistanceM      float64   `json:"distance_m"`
	DistanceKM     float64   `json:"distance_km"`
	DurationS      float64   `json:"duration_s"`
	MovingTimeS    float64   `json:"moving_time_s"`
	AvgSpeedKMH    float64   `json:"avg_speed_kmh"`
	MaxSpeedKMH    float64   `json:"max_speed_kmh"`
	PaceMinPerKM   float64   `json:"pace_min_per_km"`
	ElevationGainM float64   `json:"elevation_gain_m"`
	ElevationLossM float64   `json:"elevation_loss_m"`
	StartedAt      time.Time `json:"started_at,omitempty"`
	EndedAt        time.Time `json:"ended_at,omitempty"`
}

// Route matches geotrack's route.json schema.
type Route struct {
	Version string  `json:"version"`
	ID      string  `json:"id,omitempty"`
	Name    string  `json:"name,omitempty"`
	Source  string  `json:"source,omitempty"`
	Points  []Point `json:"points"`
	Stats   Stats   `json:"stats"`
	Bounds  *Bounds `json:"bounds,omitempty"`
}

// Parse reads route.json (or a GeoJSON LineString/FeatureCollection fallback) from r.
func Parse(r io.Reader) (*Route, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read route: %w", err)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty route input")
	}

	var rt Route
	if err := json.Unmarshal(trimmed, &rt); err == nil && len(rt.Points) > 0 {
		rt.EnsureDerived()
		return &rt, nil
	}

	// Fallback: accept GeoJSON FeatureCollection / Feature / LineString directly.
	if gj, ok := tryParseGeoJSON(trimmed); ok && len(gj.Points) > 0 {
		gj.EnsureDerived()
		return gj, nil
	}

	return nil, errors.New("input contains no route points (expected route.json or GeoJSON)")
}

// EnsureDerived populates Bounds and basic Stats if absent.
func (r *Route) EnsureDerived() {
	if len(r.Points) == 0 {
		return
	}
	if r.Bounds == nil {
		b := &Bounds{
			MinLat: r.Points[0].Lat,
			MaxLat: r.Points[0].Lat,
			MinLon: r.Points[0].Lon,
			MaxLon: r.Points[0].Lon,
		}
		for _, p := range r.Points[1:] {
			if p.Lat < b.MinLat {
				b.MinLat = p.Lat
			}
			if p.Lat > b.MaxLat {
				b.MaxLat = p.Lat
			}
			if p.Lon < b.MinLon {
				b.MinLon = p.Lon
			}
			if p.Lon > b.MaxLon {
				b.MaxLon = p.Lon
			}
		}
		r.Bounds = b
	}
	if r.Stats.PointCount == 0 {
		r.Stats.PointCount = len(r.Points)
	}
	if r.Stats.DistanceM == 0 && len(r.Points) > 1 {
		var dist float64
		for i := 1; i < len(r.Points); i++ {
			dist += haversineM(r.Points[i-1].Lat, r.Points[i-1].Lon, r.Points[i].Lat, r.Points[i].Lon)
		}
		r.Stats.DistanceM = math.Round(dist*100) / 100
		r.Stats.DistanceKM = math.Round((dist/1000.0)*1000) / 1000
	}
	if r.Stats.DurationS == 0 && !r.Points[0].Time.IsZero() && !r.Points[len(r.Points)-1].Time.IsZero() {
		dt := r.Points[len(r.Points)-1].Time.Sub(r.Points[0].Time).Seconds()
		if dt > 0 {
			r.Stats.DurationS = dt
			if r.Stats.AvgSpeedKMH == 0 && r.Stats.DistanceM > 0 {
				r.Stats.AvgSpeedKMH = math.Round(((r.Stats.DistanceM/dt)*3.6)*100) / 100
			}
		}
	}
}

func haversineM(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371000.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLon := (lon2 - lon1) * math.Pi / 180.0
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180.0)*math.Cos(lat2*math.Pi/180.0)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * R * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func tryParseGeoJSON(data []byte) (*Route, bool) {
	var raw struct {
		Type     string `json:"type"`
		Features []struct {
			Properties map[string]any `json:"properties"`
			Geometry   struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
		Geometry *struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
		Coordinates json.RawMessage `json:"coordinates"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, false
	}
	out := &Route{Version: "1", Source: "geojson"}
	appendLine := func(rawCoords json.RawMessage) {
		var coords [][]float64
		if err := json.Unmarshal(rawCoords, &coords); err == nil {
			for _, c := range coords {
				if len(c) >= 2 {
					out.Points = append(out.Points, Point{Lat: c[1], Lon: c[0]})
				}
			}
		}
	}
	switch raw.Type {
	case "FeatureCollection":
		for _, f := range raw.Features {
			if out.Name == "" {
				if n, ok := f.Properties["name"].(string); ok {
					out.Name = n
				}
			}
			if f.Geometry.Type == "LineString" {
				appendLine(f.Geometry.Coordinates)
			}
		}
	case "Feature":
		if raw.Geometry != nil && raw.Geometry.Type == "LineString" {
			appendLine(raw.Geometry.Coordinates)
		}
	case "LineString":
		appendLine(raw.Coordinates)
	default:
		return nil, false
	}
	return out, len(out.Points) > 0
}
