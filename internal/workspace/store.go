package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Config is the persisted workspace file format.
type Config struct {
	Workspaces map[string][]string `json:"workspaces"`
}

// Entry is a named saved workspace.
type Entry struct {
	Name string
	Dirs []string
}

// Path returns owl's workspace config file path.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "owl", "workspaces.json"), nil
}

// Load reads the workspace config. A missing file is an empty config.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}

	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{Workspaces: map[string][]string{}}, nil
	}
	if err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.Workspaces == nil {
		cfg.Workspaces = map[string][]string{}
	}
	return cfg, nil
}

// Save writes the complete workspace config.
func Save(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	if cfg.Workspaces == nil {
		cfg.Workspaces = map[string][]string{}
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// NormalizeDirs expands ~, makes paths absolute, cleans them, and dedupes while
// preserving first-seen order.
func NormalizeDirs(dirs []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		normalized, err := normalizeDir(dir)
		if err != nil {
			return nil, err
		}
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		out = append(out, normalized)
	}
	return out, nil
}

func normalizeDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", errors.New("empty workspace path")
	}
	if strings.HasPrefix(dir, "~/") || dir == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if dir == "~" {
			dir = home
		} else {
			dir = filepath.Join(home, strings.TrimPrefix(dir, "~/"))
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// ValidateDirs checks that all workspace paths exist and are directories.
func ValidateDirs(dirs []string) error {
	for _, dir := range dirs {
		st, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		if !st.IsDir() {
			return fmt.Errorf("%s: not a directory", dir)
		}
	}
	return nil
}

// List returns saved workspaces sorted by name.
func List(cfg Config) []Entry {
	names := make([]string, 0, len(cfg.Workspaces))
	for name := range cfg.Workspaces {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]Entry, 0, len(names))
	for _, name := range names {
		out = append(out, Entry{Name: name, Dirs: cfg.Workspaces[name]})
	}
	return out
}
