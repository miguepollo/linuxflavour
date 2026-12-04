package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"flavour/internal/modules"
	"flavour/internal/netcfg"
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

type fakeNet struct {
	devices      []netcfg.Device
	stations     []netcfg.Station
	ssid         string
	username     string
	passphrase   string
	disconnected bool
}

func (f *fakeNet) Devices() ([]netcfg.Device, error) { return f.devices, nil }

func (f *fakeNet) Scan(string) ([]netcfg.Station, error) { return f.stations, nil }

func (f *fakeNet) Connect(device, ssid, username, passphrase string) error {
	f.ssid = ssid
	f.username = username
	f.passphrase = passphrase
	for i := range f.devices {
		if f.devices[i].Name == device {
			f.devices[i].SSID = ssid
			f.devices[i].Address = "192.0.2.10"
		}
	}
	return nil
}

type failNet struct{}

func (failNet) Devices() ([]netcfg.Device, error) {
	return []netcfg.Device{{Name: "wlo1", Kind: netcfg.Wifi}}, nil
}
func (failNet) Scan(string) ([]netcfg.Station, error) {
	return nil, errString("The name net.connman.iwd was not provided")
}
func (failNet) Connect(string, string, string, string) error { return nil }
func (failNet) Disconnect(string) error                      { return nil }

type errString string

func (e errString) Error() string { return string(e) }

func (f *fakeNet) Disconnect(string) error {
	f.disconnected = true
	for i := range f.devices {
		f.devices[i].SSID = ""
		f.devices[i].Address = ""
	}
	return nil
}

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
	if !strings.Contains(updated.View(), "Status: installed outside flavour") {
		t.Fatal(updated.View())
	}
	if _, err := RunScript(updated, "uninstall\n"); err != nil {
		t.Fatal(err)
	}
	if len(host.purged) != 1 || host.purged[0] != "links" {
		t.Fatalf("purged = %#v", host.purged)
	}
}

func TestTryAppStoresRAM(t *testing.T) {
	catalog, err := modules.LoadDir("../../modules")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "catalog.json")
	host := &fakeHost{}
	state := &modules.State{}
	model := New(catalog, state, "", host, func(string) bool { return true })
	model.CatalogPath = path
	model.Measure = func(string) (int, error) { return 4096, nil }
	updated, err := RunScript(model, "open links\ntry\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "4.0 MiB") {
		t.Fatal(updated.View())
	}
	if updated.Catalog["browsers"].Apps == nil {
		t.Fatal("missing browsers")
	}
	var linksRAM int
	for _, app := range updated.Catalog["browsers"].Apps {
		if app.ID == "links" {
			linksRAM = app.RAMKiB
		}
	}
	if linksRAM != 4096 {
		t.Fatalf("links ram = %d", linksRAM)
	}
	loaded := map[string]modules.Module{"links": {ID: "links", Packages: []string{"links"}}}
	if err := modules.ApplyCatalogFile(loaded, path); err != nil {
		t.Fatal(err)
	}
	if loaded["links"].RAMKiB != 4096 {
		t.Fatalf("saved ram = %d", loaded["links"].RAMKiB)
	}
}

func TestTryRequiresAGraphicalSession(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	model, _ := testModel(t)
	model.Installed = func(string) bool { return true }
	updated, err := RunScript(model, "open links\ntry\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "graphical session") {
		t.Fatal(updated.View())
	}
}

func TestCategoryScreenExplainsItself(t *testing.T) {
	model, _ := testModel(t)
	view := model.View()
	if !strings.Contains(view, "Enter opens the highlighted row") {
		t.Fatal(view)
	}
	if !strings.Contains(view, "System") || !strings.Contains(view, "services and network") {
		t.Fatal(view)
	}
	if strings.Contains(view, "i installs") {
		t.Fatal(view)
	}
}

func TestModuleListShowsWhetherItIsOn(t *testing.T) {
	model, _ := testModel(t)
	updated, err := RunScript(model, "enter\n")
	if err != nil {
		t.Fatal(err)
	}
	view := updated.View()
	if !strings.Contains(view, "Network") || !strings.Contains(view, "connect") {
		t.Fatal(view)
	}
	if !strings.Contains(view, "ALSA") || !strings.Contains(view, "off") {
		t.Fatal(view)
	}
	if !strings.Contains(view, "Detect interfaces") {
		t.Fatal(view)
	}
}

func TestWifiConnectAsksForPassword(t *testing.T) {
	model, host := testModel(t)
	net := &fakeNet{
		devices: []netcfg.Device{
			{Name: "wlo1", Kind: netcfg.Wifi},
			{Name: "eno1", Kind: netcfg.Ethernet, Carrier: true, Address: "192.0.2.20"},
		},
		stations: []netcfg.Station{
			{SSID: "Home Wifi", Security: "psk", Signal: "***"},
			{SSID: "Cafe", Security: "open", Signal: "****"},
		},
	}
	model.Net = net
	updated, err := RunScript(model, "open network\nenter\ndown\nenter\npass secret\n")
	if err != nil {
		t.Fatal(err)
	}
	if net.ssid != "Home Wifi" || net.passphrase != "secret" || net.username != "" {
		t.Fatalf("connect = %#v", net)
	}
	view := updated.View()
	if !strings.Contains(view, "Connected to Home Wifi. Address 192.0.2.10.") {
		t.Fatal(view)
	}
	if strings.Contains(view, "secret") {
		t.Fatal(view)
	}
	if len(host.installed) != 0 || len(host.purged) != 0 {
		t.Fatal("wifi connect installed packages")
	}
}

func TestOpenNetworkConnectsWithoutPassword(t *testing.T) {
	model, _ := testModel(t)
	net := &fakeNet{
		devices:  []netcfg.Device{{Name: "wlo1", Kind: netcfg.Wifi}},
		stations: []netcfg.Station{{SSID: "Cafe", Security: "open", Signal: "***"}},
	}
	model.Net = net
	updated, err := RunScript(model, "open network\nenter\nenter\n")
	if err != nil {
		t.Fatal(err)
	}
	if net.ssid != "Cafe" || net.passphrase != "" {
		t.Fatalf("connect = %#v", net)
	}
	if !strings.Contains(updated.View(), "Connected to Cafe") {
		t.Fatal(updated.View())
	}
}

func TestEnterpriseNetworkAsksForUsername(t *testing.T) {
	model, _ := testModel(t)
	net := &fakeNet{
		devices:  []netcfg.Device{{Name: "wlo1", Kind: netcfg.Wifi}},
		stations: []netcfg.Station{{SSID: "Work", Security: "8021x"}},
	}
	model.Net = net
	updated, err := RunScript(model, "open network\nenter\nenter\nuser ada\npass secret\n")
	if err != nil {
		t.Fatal(err)
	}
	if net.username != "ada" || net.passphrase != "secret" || net.ssid != "Work" {
		t.Fatalf("connect = %#v", net)
	}
	if strings.Contains(updated.View(), "secret") || strings.Contains(updated.View(), "ada") {
		t.Fatal(updated.View())
	}
}

func TestPasswordCancelDoesNotConnect(t *testing.T) {
	model, _ := testModel(t)
	net := &fakeNet{
		devices:  []netcfg.Device{{Name: "wlo1", Kind: netcfg.Wifi}},
		stations: []netcfg.Station{{SSID: "Home Wifi", Security: "psk"}},
	}
	model.Net = net
	updated, err := RunScript(model, "open network\nenter\nenter\nback\n")
	if err != nil {
		t.Fatal(err)
	}
	if net.ssid != "" {
		t.Fatalf("connected = %#v", net)
	}
	if !strings.Contains(updated.View(), "Home Wifi") || strings.Contains(updated.View(), "Password:") {
		t.Fatal(updated.View())
	}
}

func TestEmptyPasswordStaysOnThePrompt(t *testing.T) {
	model, _ := testModel(t)
	net := &fakeNet{
		devices:  []netcfg.Device{{Name: "wlo1", Kind: netcfg.Wifi}},
		stations: []netcfg.Station{{SSID: "Home Wifi", Security: "psk"}},
	}
	model.Net = net
	updated, err := RunScript(model, "open network\nenter\nenter\npass\n")
	if err != nil {
		t.Fatal(err)
	}
	if net.ssid != "" {
		t.Fatal("connected with an empty password")
	}
	view := updated.View()
	if !strings.Contains(view, "Type the password.") || !strings.Contains(view, "Password:") {
		t.Fatal(view)
	}
	if strings.Contains(view, "secret") {
		t.Fatal(view)
	}
}

func TestEthernetShowsAddress(t *testing.T) {
	model, _ := testModel(t)
	model.Net = &fakeNet{
		devices: []netcfg.Device{
			{Name: "wlo1", Kind: netcfg.Wifi},
			{Name: "eno1", Kind: netcfg.Ethernet, Carrier: true, Address: "192.0.2.20"},
		},
	}
	updated, err := RunScript(model, "open network\ndown\nenter\n")
	if err != nil {
		t.Fatal(err)
	}
	view := updated.View()
	if !strings.Contains(view, "eno1") || !strings.Contains(view, "192.0.2.20") || !strings.Contains(view, "plugged in") {
		t.Fatal(view)
	}
}

func TestDisconnectWifi(t *testing.T) {
	model, _ := testModel(t)
	net := &fakeNet{
		devices:  []netcfg.Device{{Name: "wlo1", Kind: netcfg.Wifi, SSID: "Home Wifi", Address: "192.0.2.10"}},
		stations: []netcfg.Station{{SSID: "Home Wifi", Security: "psk", Connected: true}},
	}
	model.Net = net
	updated, err := RunScript(model, "open network\nenter\nd\n")
	if err != nil {
		t.Fatal(err)
	}
	if !net.disconnected {
		t.Fatal("did not disconnect")
	}
	if !strings.Contains(updated.View(), "Disconnected wlo1") {
		t.Fatal(updated.View())
	}
}

func TestWiFiErrorMentionsDBus(t *testing.T) {
	model, _ := testModel(t)
	model.Net = failNet{}
	updated, err := RunScript(model, "open network\nenter\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "Turn D-Bus on") {
		t.Fatal(updated.View())
	}
}

func TestNavigationReachesAnApp(t *testing.T) {
	model, _ := testModel(t)
	updated, err := RunScript(model, "down\nenter\nenter\nenter\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "Chromium") {
		t.Fatal(updated.View())
	}
}

func TestDesktopsAreOrderedByMemory(t *testing.T) {
	model, _ := testModel(t)
	view := model.View()
	if !strings.Contains(view, "Desktops") || !strings.Contains(view, "graphical sessions") {
		t.Fatal(view)
	}
	apps := modules.SortedApps(model.Catalog["desktops"].Apps)
	want := []string{
		"dwm", "twm", "jwm", "bspwm", "i3", "openbox", "fluxbox", "icewm",
		"awesome", "sway", "labwc", "lxqt", "lxde", "wayfire", "xfce",
		"enlightenment", "mate", "budgie", "cinnamon", "plasma", "gnome",
	}
	if len(apps) != len(want) {
		t.Fatalf("desktops = %d", len(apps))
	}
	previous := 0
	for i, app := range apps {
		if app.ID != want[i] {
			t.Fatalf("position %d = %s, want %s", i, app.ID, want[i])
		}
		if app.RAMKiB <= previous {
			t.Fatalf("%s ram %d is not above %d", app.ID, app.RAMKiB, previous)
		}
		previous = app.RAMKiB
	}
	for _, id := range []string{"lxqt", "lxde", "xfce"} {
		if model.Catalog[id].RAMEstimated {
			t.Fatalf("%s should keep the reference-VM sample", id)
		}
	}
	if !model.Catalog["dwm"].RAMEstimated || !model.Catalog["gnome"].RAMEstimated {
		t.Fatal("typical figures should be marked")
	}
	for _, banned := range []string{"gdm3", "sddm", "lightdm", "gnome-core"} {
		if containsPackage(model.Catalog["gnome"].Packages, banned) || containsPackage(model.Catalog["plasma"].Packages, banned) {
			t.Fatalf("%s is in a desktop package list", banned)
		}
	}
	updated, err := RunScript(model, "open dwm\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "about 72 MiB") {
		t.Fatal(updated.View())
	}
	updated, err = RunScript(model, "open lxqt\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated.View(), "Memory: 118.8 MiB") || strings.Contains(updated.View(), "about 118") {
		t.Fatal(updated.View())
	}
	if !strings.Contains(updated.View(), "Depends: X11") {
		t.Fatal(updated.View())
	}
}

func TestDesktopInstallPullsItsStack(t *testing.T) {
	model, host := testModel(t)
	updated, err := RunScript(model, "open lxqt\ninstall\n")
	if err != nil {
		t.Fatal(err)
	}
	if !updated.State.Has("lxqt") || !updated.State.Has("x11") || !updated.State.Has("logind") || !updated.State.Has("dbus") {
		t.Fatalf("state = %#v", updated.State.Modules)
	}
	installed := strings.Join(host.installed, " ")
	for _, pkg := range []string{"dbus", "dbus-user-session", "xserver-xorg-core", "xterm", "lxqt-core"} {
		if !strings.Contains(installed, pkg) {
			t.Fatalf("missing %s in %s", pkg, installed)
		}
	}
	model, host = testModel(t)
	updated, err = RunScript(model, "open sway\ninstall\n")
	if err != nil {
		t.Fatal(err)
	}
	if !updated.State.Has("sway") || !updated.State.Has("foot") || updated.State.Has("x11") {
		t.Fatalf("state = %#v", updated.State.Modules)
	}
	installed = strings.Join(host.installed, " ")
	if !strings.Contains(installed, "sway") || !strings.Contains(installed, "foot") || strings.Contains(installed, "xserver-xorg-core") {
		t.Fatal(installed)
	}
}

func TestCatalogueHasMoreApps(t *testing.T) {
	model, _ := testModel(t)
	counts := map[string]int{
		"browsers":      11,
		"communication": 12,
		"multimedia":    11,
		"text":          15,
		"desktops":      21,
	}
	for id, want := range counts {
		if got := len(model.Catalog[id].Apps); got != want {
			t.Fatalf("%s apps = %d, want %d", id, got, want)
		}
	}
	discord := model.Catalog["discord"]
	if discord.DebURL == "" || discord.Packages[0] != "discord" || !containsPackage(discord.Prepare, "apparmor") {
		t.Fatalf("discord = %+v", discord)
	}
}

func containsPackage(packages []string, want string) bool {
	for _, pkg := range packages {
		if pkg == want {
			return true
		}
	}
	return false
}
