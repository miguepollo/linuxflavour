package modules

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// File is a config file the module owns. Apply writes it and purge removes it.
type File struct {
	Path    string `toml:"path"`
	Content string `toml:"content"`
}

// App is one installable program inside a module.
type App struct {
	ID           string   `toml:"id"`
	Name         string   `toml:"name"`
	Description  string   `toml:"description"`
	Packages     []string `toml:"packages"`
	Prepare      []string `toml:"prepare"`
	DebURL       string   `toml:"deb_url"`
	Depends      []string `toml:"depends"`
	RAMKiB       int      `toml:"ram_kib"`
	RAMEstimated bool     `toml:"ram_estimated"`
	Command      string   `toml:"command"`
}

// Module is one entry in the declarative catalogue.
type Module struct {
	ID           string   `toml:"id"`
	Name         string   `toml:"name"`
	Description  string   `toml:"description"`
	Category     string   `toml:"category"`
	Packages     []string `toml:"packages"`
	Prepare      []string `toml:"prepare"`
	DebURL       string   `toml:"deb_url"`
	Units        []string `toml:"units"`
	SystemUsers  []string `toml:"system_users"`
	Depends      []string `toml:"depends"`
	Conflicts    []string `toml:"conflicts"`
	RAMKiB       int      `toml:"ram_kib"`
	RAMEstimated bool     `toml:"ram_estimated"`
	Command      string   `toml:"command"`
	Files        []File   `toml:"files"`
	Apps         []App    `toml:"apps"`
	Parent       string   `toml:"-"`
}

// LoadDir reads every *.toml module in dir, keyed by id.
func LoadDir(dir string) (map[string]Module, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.toml"))
	if err != nil {
		return nil, err
	}
	loaded := make(map[string]Module, len(paths))
	for _, path := range paths {
		module, err := LoadFile(path)
		if err != nil {
			return nil, err
		}
		if module.ID == "" {
			return nil, fmt.Errorf("%s: module id is empty", path)
		}
		if _, exists := loaded[module.ID]; exists {
			return nil, fmt.Errorf("duplicate module id %s", module.ID)
		}
		loaded[module.ID] = module
		for _, app := range module.Apps {
			if app.ID == "" {
				return nil, fmt.Errorf("%s: app id is empty", path)
			}
			if _, exists := loaded[app.ID]; exists {
				return nil, fmt.Errorf("duplicate id %s", app.ID)
			}
			loaded[app.ID] = Module{
				ID:           app.ID,
				Name:         app.Name,
				Description:  app.Description,
				Category:     module.Category,
				Packages:     app.Packages,
				Prepare:      app.Prepare,
				DebURL:       app.DebURL,
				Depends:      app.Depends,
				RAMKiB:       app.RAMKiB,
				RAMEstimated: app.RAMEstimated,
				Command:      app.Command,
				Parent:       module.ID,
			}
		}
	}
	return loaded, nil
}

// LoadFile reads one module description.
func LoadFile(path string) (Module, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Module{}, err
	}
	var module Module
	if err := toml.Unmarshal(data, &module); err != nil {
		return Module{}, fmt.Errorf("%s: %w", path, err)
	}
	return module, nil
}
