package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// DefaultProxyPort is the host port the shared proxy listens on.
const DefaultProxyPort = 80

// Global is the user-level config, shared by every project.
type Global struct {
	Proxy struct {
		Port int `yaml:"port"`
	} `yaml:"proxy"`
}

// GlobalPath is the user-level config file; a variable so tests can move it.
var GlobalPath = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "devstack", "config.yaml"), nil
}

// LoadGlobal reads the user-level config. A missing file gives the defaults.
func LoadGlobal() (Global, error) {
	var g Global
	g.Proxy.Port = DefaultProxyPort
	path, err := GlobalPath()
	if err != nil {
		return g, err
	}
	fh, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return g, nil
	}
	if err != nil {
		return g, fmt.Errorf("cannot read %s: %w", path, err)
	}
	defer fh.Close()
	dec := yaml.NewDecoder(fh)
	dec.KnownFields(true)
	if err := dec.Decode(&g); err != nil && !errors.Is(err, io.EOF) {
		return g, fmt.Errorf("invalid %s: %w", path, err)
	}
	if p := g.Proxy.Port; p < 1 || p > 65535 {
		return g, fmt.Errorf("invalid %s: proxy port %d is out of range 1-65535", path, p)
	}
	return g, nil
}
