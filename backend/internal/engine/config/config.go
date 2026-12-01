// Package config reads a workspace's .hangar/config.json, with the uncommitted config.local.json on top.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

const (
	File      = ".hangar/config.json"
	LocalFile = ".hangar/config.local.json"
)

type Config struct {
	Setup    []string
	Run      []string
	Teardown []string
	// Cwd is where the commands run, relative to the worktree.
	Cwd string
	// Presets are saved commands to start in a terminal, such as agents that don't speak ACP.
	Presets map[string]string
}

type file struct {
	Setup    *list             `json:"setup"`
	Run      *list             `json:"run"`
	Teardown *list             `json:"teardown"`
	Cwd      *string           `json:"cwd"`
	Presets  map[string]string `json:"presets"`
}

// list is either an array of commands, which replaces the list below it, or {"before": [], "after": []}, which extends it.
type list struct {
	items, before, after []string
	extend               bool
}

func (l *list) UnmarshalJSON(b []byte) error {
	if json.Unmarshal(b, &l.items) == nil {
		return nil
	}
	var ext struct{ Before, After []string }
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ext); err != nil {
		return errors.New(`want an array of commands or {"before": [...], "after": [...]}`)
	}
	l.before, l.after, l.extend = ext.Before, ext.After, true

	return nil
}

func (l *list) apply(below []string) []string {
	switch {
	case l == nil:
		return below
	case l.extend:
		return slices.Concat(l.before, below, l.after)
	default:
		return l.items
	}
}

// Load reads the config files from the worktree in dir. Missing files are empty.
func Load(dir string) (Config, error) {
	base, err := readOptional(filepath.Join(dir, File))
	if err != nil {
		return Config{}, err
	}
	local, err := readOptional(filepath.Join(dir, LocalFile))
	if err != nil {
		return Config{}, err
	}

	return Parse(base, local)
}

func readOptional(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	return b, err
}

// Parse merges local on top of base; either may be empty.
func Parse(base, local []byte) (Config, error) {
	var c Config
	for _, layer := range []struct {
		name string
		data []byte
	}{{File, base}, {LocalFile, local}} {
		if len(bytes.TrimSpace(layer.data)) == 0 {
			continue
		}
		var f file
		if err := json.Unmarshal(layer.data, &f); err != nil {
			return Config{}, fmt.Errorf("%s: %w", layer.name, err)
		}
		c.Setup, c.Run, c.Teardown = f.Setup.apply(c.Setup), f.Run.apply(c.Run), f.Teardown.apply(c.Teardown)
		if f.Cwd != nil {
			c.Cwd = *f.Cwd
		}
		if c.Presets == nil && f.Presets != nil {
			c.Presets = map[string]string{}
		}
		maps.Copy(c.Presets, f.Presets)
	}
	if c.Cwd != "" && !filepath.IsLocal(c.Cwd) {
		return Config{}, fmt.Errorf("cwd %q must be a relative path inside the worktree", c.Cwd)
	}

	return c, nil
}
