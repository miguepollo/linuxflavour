package tui

import (
	"strings"
	"testing"

	"flavour/internal/modules"
)

type fakeHost struct {
	installed []string
	purged    []string
}

func (h *fakeHost) Install(packages []string) error {
	h.installed = append(h.installed, packages...)
	return nil
}
func (h *fakeHost) Purge(packages []string) error {
	h.purged = append(h.purged, packages...)
	return nil
}
func (h *fakeHost) Autoremove() error              { return nil }
func (h *fakeHost) Unmask(string) error            { return nil }
func (h *fakeHost) EnableNow(string) error         { return nil }
func (h *fakeHost) DisableNow(string) error        { return nil }
func (h *fakeHost) Mask(string) error              { return nil }
func (h *fakeHost) WriteFile(string, string) error { return nil }
func (h *fakeHost) RemoveFile(string) error        { return nil }
func (h *fakeHost) RemoveUser(string) error        { return nil }

func testModel(t *testing.T) (Model, *fakeHost) {
	t.Helper()
	catalog, err := modules.LoadDir("../../modules")
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{}
	state := &modules.State{}
	return New(catalog, state, "", host, nil), host
}

func TestAppsSortedByRAM(t *testing.T) {
	apps := modules.SortedApps([]modules.App{
		{ID: "heavy", Name: "Heavy", RAMKiB: 50000},
		{ID: "unknown", Name: "Unknown", RAMKiB: 0},
		{ID: "light", Name: "Light", RAMKiB: 1000},
	})
	if apps[0].ID != "light" || apps[1].ID != "heavy" || apps[2].ID != "unknown" {
		t.Fatalf("order = %#v", apps)
	}
}

func TestInstallServiceAndApp(t *testing.T) {
	model, host := testModel(t)
	updated, err := RunScript(model, "open audio\ninstall\nopen links\ninstall\n")
	if err != nil {
		t.Fatal(err)
	}
	if !updated.State.Has("audio") || !updated.State.Has("links") {
		t.Fatalf("state = %#v", updated.State.Modules)
	}
	if len(host.installed) != 2 || host.installed[0] != "alsa-utils" || host.installed[1] != "links" {
		t.Fatalf("installed = %#v", host.installed)
	}
	updated, err = RunScript(updated, "uninstall\nopen audio\nuninstall\n")
	if err != nil {
		t.Fatal(err)
	}
	if updated.State.Has("links") || updated.State.Has("audio") {
		t.Fatalf("state after uninstall = %#v", updated.State.Modules)
	}
}

func TestNetworkStaysOn(t *testing.T) {
	model, host := testModel(t)
	updated, err := RunScript(model, "open network\ninstall\nuninstall\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "stays on") {
		t.Fatal(updated.View())
	}
	if len(host.installed) != 0 || len(host.purged) != 0 {
		t.Fatal("network changed the system")
	}
}

func TestExternalPackageIsRecognized(t *testing.T) {
	catalog, err := modules.LoadDir("../../modules")
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{}
	state := &modules.State{}
	model := New(catalog, state, "", host, func(pkg string) bool { return pkg == "links" })
	updated, err := RunScript(model, "open links\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "Origin: external") {
		t.Fatal(updated.View())
	}
	if _, err := RunScript(updated, "uninstall\n"); err != nil {
		t.Fatal(err)
	}
	if len(host.purged) != 1 || host.purged[0] != "links" {
		t.Fatalf("purged = %#v", host.purged)
	}
}

func TestNavigationReachesAnApp(t *testing.T) {
	model, _ := testModel(t)
	updated, err := RunScript(model, "down\nenter\nenter\nenter\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "Links") {
		t.Fatal(updated.View())
	}
}
