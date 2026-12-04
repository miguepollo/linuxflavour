package modules

import (
	"os"
	"path/filepath"
	"testing"
)

type fakeHost struct {
	installed []string
	purged    []string
	enabled   []string
	masked    []string
	files     map[string]string
	users     map[string]bool
}

func newFakeHost() *fakeHost {
	return &fakeHost{files: map[string]string{}, users: map[string]bool{"sshd": true}}
}

func (h *fakeHost) Install(packages []string) error {
	h.installed = append(h.installed, packages...)
	return nil
}

func (h *fakeHost) Purge(packages []string) error {
	h.purged = append(h.purged, packages...)
	return nil
}

func (h *fakeHost) Autoremove() error { return nil }

func (h *fakeHost) Unmask(string) error { return nil }

func (h *fakeHost) EnableNow(unit string) error {
	h.enabled = append(h.enabled, unit)
	return nil
}

func (h *fakeHost) DisableNow(string) error { return nil }

func (h *fakeHost) Mask(unit string) error {
	h.masked = append(h.masked, unit)
	return nil
}

func (h *fakeHost) WriteFile(path, content string) error {
	h.files[path] = content
	return nil
}

func (h *fakeHost) RemoveFile(path string) error {
	delete(h.files, path)
	return nil
}

func (h *fakeHost) RemoveUser(name string) error {
	delete(h.users, name)
	return nil
}

func TestDebURLMustBeHTTPS(t *testing.T) {
	if err := validateDebURL("https://discord.com/api/download?platform=linux&format=deb"); err != nil {
		t.Fatal(err)
	}
	if err := validateDebURL("http://discord.com/discord.deb"); err == nil {
		t.Fatal("http url accepted")
	}
}

func TestApplyDebRecordsPackageNames(t *testing.T) {
	catalog := map[string]Module{
		"discord": {
			ID:       "discord",
			Packages: []string{"discord"},
			Prepare:  []string{"apparmor"},
			DebURL:   "https://discord.com/api/download?platform=linux&format=deb",
		},
	}
	host := newFakeHost()
	state := State{}
	if err := Apply(host, catalog, &state, "discord"); err != nil {
		t.Fatal(err)
	}
	if len(host.installed) != 2 || host.installed[0] != "discord" || host.installed[1] != "apparmor" {
		t.Fatalf("installed = %#v", host.installed)
	}
	if err := Purge(host, catalog, &state, "discord"); err != nil {
		t.Fatal(err)
	}
	if len(host.purged) != 2 || host.purged[0] != "discord" || host.purged[1] != "apparmor" {
		t.Fatalf("purged = %#v", host.purged)
	}
}

func TestApplyAndPurge(t *testing.T) {
	catalog := map[string]Module{
		"dbus": {ID: "dbus", Packages: []string{"dbus"}, Units: []string{"dbus.service"}},
		"audio": {
			ID:       "audio",
			Packages: []string{"alsa-utils"},
			Units:    []string{"alsa-state.service"},
			Depends:  []string{"dbus"},
			Files:    []File{{Path: "/etc/flavour-audio.conf", Content: "on\n"}},
		},
	}
	host := newFakeHost()
	state := State{}
	if err := Apply(host, catalog, &state, "audio"); err != nil {
		t.Fatal(err)
	}
	if !state.Has("dbus") || !state.Has("audio") {
		t.Fatalf("state = %#v", state.Modules)
	}
	if len(host.installed) != 2 || host.installed[0] != "dbus" || host.installed[1] != "alsa-utils" {
		t.Fatalf("installed = %#v", host.installed)
	}
	if host.files["/etc/flavour-audio.conf"] != "on\n" {
		t.Fatalf("file = %q", host.files["/etc/flavour-audio.conf"])
	}
	if err := Purge(host, catalog, &state, "dbus"); err == nil {
		t.Fatal("purge of a dependency should fail")
	}
	if err := Purge(host, catalog, &state, "audio"); err != nil {
		t.Fatal(err)
	}
	if state.Has("audio") || !state.Has("dbus") {
		t.Fatalf("state after purge = %#v", state.Modules)
	}
	if _, ok := host.files["/etc/flavour-audio.conf"]; ok {
		t.Fatal("config file was not removed")
	}
}

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.toml")
	state := State{}
	state.Add("ssh")
	if err := SaveState(path, state); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Has("ssh") {
		t.Fatal("ssh was not saved")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
