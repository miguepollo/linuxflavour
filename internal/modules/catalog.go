package modules

import (
	"encoding/json"
	"os"
	"time"
)

// CatalogApp is one measured package in the phase 4 catalogue.
type CatalogApp struct {
	Package   string `json:"package"`
	Version   string `json:"version"`
	RAMKiB    int    `json:"ram_kib"`
	RunsKiB   []int  `json:"runs_kib"`
	Command   string `json:"command"`
	Method    string `json:"method"`
	Date      string `json:"date"`
	Graphical bool   `json:"graphical"`
}

// CatalogFile is the measurement catalogue written for the TUI.
type CatalogFile struct {
	DebianVersion string       `json:"debian_version"`
	Date          string       `json:"date"`
	Metric        string       `json:"metric"`
	VM            CatalogVM    `json:"vm"`
	Apps          []CatalogApp `json:"apps"`
}

// CatalogVM is the reference machine the numbers were measured on.
type CatalogVM struct {
	Arch    string `json:"arch"`
	CPUs    int    `json:"cpus"`
	RAMMiB  int    `json:"ram_mib"`
	Display string `json:"display"`
}

// ApplyCatalogFile copies measured RAM onto matching modules and apps.
func ApplyCatalogFile(catalog map[string]Module, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc CatalogFile
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	ram := make(map[string]int, len(doc.Apps))
	for _, app := range doc.Apps {
		if app.Package == "" || app.RAMKiB <= 0 {
			continue
		}
		ram[app.Package] = app.RAMKiB
	}
	for id, module := range catalog {
		updated := false
		if len(module.Packages) > 0 {
			if kib, ok := ram[module.Packages[0]]; ok {
				module.RAMKiB = kib
				module.RAMEstimated = false
				updated = true
			}
		}
		for i := range module.Apps {
			if len(module.Apps[i].Packages) == 0 {
				continue
			}
			if kib, ok := ram[module.Apps[i].Packages[0]]; ok {
				module.Apps[i].RAMKiB = kib
				module.Apps[i].RAMEstimated = false
				updated = true
			}
		}
		if updated {
			catalog[id] = module
		}
	}
	return nil
}

// RecordMeasurement upserts one app measurement and writes the catalogue.
// A missing file is created. The stored RAM is this run.
func RecordMeasurement(path string, app CatalogApp) error {
	var doc CatalogFile
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &doc); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if doc.Metric == "" {
		doc.Metric = "process PSS at initial open"
	}
	if app.Date == "" {
		app.Date = time.Now().UTC().Format("2006-01-02")
	}
	replaced := false
	for i := range doc.Apps {
		if doc.Apps[i].Package != app.Package {
			continue
		}
		app.RunsKiB = append(doc.Apps[i].RunsKiB, app.RAMKiB)
		doc.Apps[i] = app
		replaced = true
		break
	}
	if !replaced {
		if app.RunsKiB == nil {
			app.RunsKiB = []int{app.RAMKiB}
		}
		doc.Apps = append(doc.Apps, app)
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0o644)
}

// LaunchCommand is how a graphical session starts the app.
// An empty command falls back to the first package name.
func LaunchCommand(module Module) string {
	if module.Command != "" {
		return module.Command
	}
	if len(module.Packages) > 0 {
		return module.Packages[0]
	}
	return ""
}
