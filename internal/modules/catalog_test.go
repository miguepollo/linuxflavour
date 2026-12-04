package modules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplyCatalogFileUpdatesApps(t *testing.T) {
	catalog := map[string]Module{
		"browsers": {
			ID:   "browsers",
			Apps: []App{{ID: "links", Name: "Links", Packages: []string{"links"}}},
		},
		"links": {ID: "links", Packages: []string{"links"}, Parent: "browsers"},
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "catalog.json")
	body := []byte(`{"apps":[{"package":"links","ram_kib":2048}]}`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyCatalogFile(catalog, path); err != nil {
		t.Fatal(err)
	}
	if catalog["links"].RAMKiB != 2048 {
		t.Fatalf("flat entry = %d", catalog["links"].RAMKiB)
	}
	if catalog["browsers"].Apps[0].RAMKiB != 2048 {
		t.Fatalf("app entry = %d", catalog["browsers"].Apps[0].RAMKiB)
	}
}

func TestRecordMeasurementKeepsEarlierApps(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(path, []byte(`{"apps":[{"package":"vim","ram_kib":1000}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := RecordMeasurement(path, CatalogApp{Package: "links", RAMKiB: 4000, Command: "links"})
	if err != nil {
		t.Fatal(err)
	}
	catalog := map[string]Module{
		"links": {ID: "links", Packages: []string{"links"}},
		"vim":   {ID: "vim", Packages: []string{"vim"}},
	}
	if err := ApplyCatalogFile(catalog, path); err != nil {
		t.Fatal(err)
	}
	if catalog["links"].RAMKiB != 4000 || catalog["vim"].RAMKiB != 1000 {
		t.Fatalf("links=%d vim=%d", catalog["links"].RAMKiB, catalog["vim"].RAMKiB)
	}
}

func TestApplyCatalogClearsEstimate(t *testing.T) {
	catalog := map[string]Module{
		"dwm": {ID: "dwm", Packages: []string{"dwm"}, RAMKiB: 73728, RAMEstimated: true},
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "catalog.json")
	body := []byte(`{"apps":[{"package":"dwm","ram_kib":81920}]}`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyCatalogFile(catalog, path); err != nil {
		t.Fatal(err)
	}
	if catalog["dwm"].RAMKiB != 81920 || catalog["dwm"].RAMEstimated {
		t.Fatalf("dwm = %+v", catalog["dwm"])
	}
}

func TestLaunchCommandFallsBackToPackage(t *testing.T) {
	if got := LaunchCommand(Module{Command: "falkon about:blank"}); got != "falkon about:blank" {
		t.Fatal(got)
	}
	if got := LaunchCommand(Module{Packages: []string{"links"}}); got != "links" {
		t.Fatal(got)
	}
}
