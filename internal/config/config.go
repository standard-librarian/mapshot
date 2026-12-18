package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config holds mapshot user defaults in ~/.config/mapshot/config.json.
type Config struct {
	DefaultStyle string `json:"default_style"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	CacheDir     string `json:"cache_dir"`
	CacheTTLHours int   `json:"cache_ttl_hours"`
	RouteColor   string `json:"route_color"`
	UserAgent    string `json:"user_agent"`
}

// ConfigDir returns ~/.config/mapshot (respecting MAPSHOT_CONFIG_DIR / XDG_CONFIG_HOME).
func ConfigDir() (string, error) {
	if custom := os.Getenv("MAPSHOT_CONFIG_DIR"); custom != "" {
		return custom, nil
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "mapshot"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".config", "mapshot"), nil
}

// DefaultCacheDir returns ~/.cache/mapshot/tiles (respecting MAPSHOT_CACHE_DIR / XDG_CACHE_HOME).
func DefaultCacheDir() (string, error) {
	if custom := os.Getenv("MAPSHOT_CACHE_DIR"); custom != "" {
		return custom, nil
	}
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "mapshot", "tiles"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".cache", "mapshot", "tiles"), nil
}

// Load loads config.json or returns defaults if not present.
func Load() (*Config, error) {
	cfgDir, err := ConfigDir()
	if err != nil {
		return nil, err
	}
	cacheDir, err := DefaultCacheDir()
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		DefaultStyle:  "dark",
		Width:         1200,
		Height:        800,
		CacheDir:      cacheDir,
		CacheTTLHours: 24 * 30,
		RouteColor:    "#38BDF8",
		UserAgent:     "mapshot/0.1 (+https://github.com/standard-librarian/mapshot)",
	}

	path := filepath.Join(cfgDir, "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = cacheDir
	}
	if cfg.Width <= 0 {
		cfg.Width = 1200
	}
	if cfg.Height <= 0 {
		cfg.Height = 800
	}
	if cfg.DefaultStyle == "" {
		cfg.DefaultStyle = "dark"
	}
	if cfg.RouteColor == "" {
		cfg.RouteColor = "#38BDF8"
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "mapshot/0.1 (+https://github.com/standard-librarian/mapshot)"
	}
	return cfg, nil
}
