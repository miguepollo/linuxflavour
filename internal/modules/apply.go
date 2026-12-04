package modules

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"
)

// Host is the system surface apply and purge need.
type Host interface {
	Install(packages []string) error
	Purge(packages []string) error
	Autoremove() error
	Unmask(unit string) error
	EnableNow(unit string) error
	DisableNow(unit string) error
	Mask(unit string) error
	WriteFile(path, content string) error
	RemoveFile(path string) error
	RemoveUser(name string) error
}

// Apply installs id and its dependencies and records them as enabled.
func Apply(host Host, catalog map[string]Module, state *State, id string) error {
	if id == "network" {
		return fmt.Errorf("network is part of the base and cannot be disabled")
	}
	if module, ok := catalog[id]; ok && len(module.Apps) > 0 && len(module.Packages) == 0 {
		return fmt.Errorf("%s is a group of apps; install an app instead", id)
	}
	if err := Conflict(catalog, state.EnabledIDs(), id); err != nil {
		return err
	}
	ordered, err := Order(catalog, []string{id})
	if err != nil {
		return err
	}
	for _, module := range ordered {
		if state.Has(module.ID) {
			continue
		}
		if err := activate(host, module); err != nil {
			return err
		}
		state.Add(module.ID)
	}
	return nil
}

func activate(host Host, module Module) error {
	if err := installPackages(host, module); err != nil {
		return fmt.Errorf("install %s: %w", module.ID, err)
	}
	// Unmask every unit before starting any of them. dbus.socket refuses to
	// listen while dbus.service is still masked.
	for _, unit := range module.Units {
		if err := host.Unmask(unit); err != nil {
			return fmt.Errorf("unmask %s: %w", unit, err)
		}
	}
	for _, unit := range module.Units {
		if err := host.EnableNow(unit); err != nil {
			return fmt.Errorf("enable %s: %w", unit, err)
		}
	}
	for _, file := range module.Files {
		if err := host.WriteFile(file.Path, file.Content); err != nil {
			return fmt.Errorf("write %s: %w", file.Path, err)
		}
	}
	return nil
}

// Purge removes id. It refuses when another enabled module depends on it.
func Purge(host Host, catalog map[string]Module, state *State, id string) error {
	if id == "network" {
		return fmt.Errorf("network is part of the base and cannot be disabled")
	}
	module, ok := catalog[id]
	if !ok {
		return fmt.Errorf("unknown module %s", id)
	}
	if len(module.Apps) > 0 && len(module.Packages) == 0 {
		return fmt.Errorf("%s is a group of apps; uninstall an app instead", id)
	}
	for _, enabled := range state.EnabledIDs() {
		if enabled == id {
			continue
		}
		other, known := catalog[enabled]
		if !known {
			continue
		}
		for _, dep := range other.Depends {
			if dep == id {
				return fmt.Errorf("cannot purge %s: %s depends on it", id, enabled)
			}
		}
	}
	for _, unit := range module.Units {
		if err := host.DisableNow(unit); err != nil {
			return fmt.Errorf("disable %s: %w", unit, err)
		}
	}
	for _, file := range module.Files {
		if err := host.RemoveFile(file.Path); err != nil {
			return fmt.Errorf("remove %s: %w", file.Path, err)
		}
	}
	if packages := module.ownedPackages(); len(packages) > 0 {
		if err := host.Purge(packages); err != nil {
			return fmt.Errorf("purge %s: %w", module.ID, err)
		}
		if err := host.Autoremove(); err != nil {
			return fmt.Errorf("autoremove after %s: %w", module.ID, err)
		}
	}
	for _, unit := range module.Units {
		if err := host.Mask(unit); err != nil {
			return fmt.Errorf("mask %s: %w", unit, err)
		}
	}
	for _, name := range module.SystemUsers {
		if err := host.RemoveUser(name); err != nil {
			return fmt.Errorf("remove user %s: %w", name, err)
		}
	}
	state.Remove(id)
	return nil
}

// ExecHost runs apt and systemctl on the local machine.
type ExecHost struct{}

func (ExecHost) Install(packages []string) error {
	args := append([]string{"install", "-y", "-o", "APT::Install-Recommends=false"}, packages...)
	return apt(args...)
}

// InstallDeb downloads an https .deb and installs it. prepare is installed
// from Debian first, for packages the .deb's maintainer script expects.
func (ExecHost) InstallDeb(rawURL string, prepare []string) error {
	if err := validateDebURL(rawURL); err != nil {
		return err
	}
	if len(prepare) > 0 {
		if err := (ExecHost{}).Install(prepare); err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp("", "flavour-deb-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "package.deb")
	if err := downloadDeb(rawURL, path); err != nil {
		return err
	}
	return apt("install", "-y", "-o", "APT::Install-Recommends=false", path)
}

func installPackages(host Host, module Module) error {
	if module.DebURL != "" {
		if installer, ok := host.(interface {
			InstallDeb(url string, prepare []string) error
		}); ok {
			return installer.InstallDeb(module.DebURL, module.Prepare)
		}
		return host.Install(module.ownedPackages())
	}
	if len(module.Packages) == 0 {
		return nil
	}
	return host.Install(module.Packages)
}

func (module Module) ownedPackages() []string {
	owned := append([]string{}, module.Packages...)
	return append(owned, module.Prepare...)
}

func validateDebURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return fmt.Errorf("deb url must be https")
	}
	return nil
}

func downloadDeb(rawURL, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "flavour")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", rawURL, resp.Status)
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	const maxDebBytes = 200 << 20
	n, err := io.Copy(file, io.LimitReader(resp.Body, maxDebBytes+1))
	if err != nil {
		return err
	}
	if n > maxDebBytes {
		return fmt.Errorf("deb is larger than %d bytes", maxDebBytes)
	}
	return nil
}

func (ExecHost) Purge(packages []string) error {
	args := append([]string{"purge", "-y"}, packages...)
	return apt(args...)
}

func (ExecHost) Autoremove() error {
	return apt("autoremove", "--purge", "-y")
}

func (ExecHost) Unmask(unit string) error {
	// The base image masks optional services with a symlink to /dev/null.
	// Remove that symlink directly, then reload, so a later start can see
	// the packaged unit.
	path := filepath.Join("/etc/systemd/system", unit)
	if target, err := os.Readlink(path); err == nil && target == "/dev/null" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := systemctl("unmask", unit); err != nil {
		return err
	}
	return systemctl("daemon-reload")
}

func (ExecHost) EnableNow(unit string) error {
	// Socket-activated units such as dbus.socket have no [Install] section.
	// systemctl enable fails for those; starting them is the useful step.
	out, err := combined("systemctl", "enable", unit)
	if err != nil && !staticUnit(out) {
		return fmt.Errorf("enable %s: %w", unit, err)
	}
	return startUnit(unit)
}

func (ExecHost) DisableNow(unit string) error {
	out, err := combined("systemctl", "disable", unit)
	if err != nil && !staticUnit(out) {
		return fmt.Errorf("disable %s: %w", unit, err)
	}
	return stopUnit(unit)
}

func (ExecHost) Mask(unit string) error {
	return systemctl("mask", unit)
}

func (ExecHost) WriteFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func (ExecHost) RemoveFile(path string) error {
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (ExecHost) RemoveUser(name string) error {
	if _, err := user.Lookup(name); err != nil {
		return nil
	}
	return exec.Command("userdel", name).Run()
}

func apt(args ...string) error {
	cmd := exec.Command("apt-get", args...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func systemctl(args ...string) error {
	_, err := combined("systemctl", args...)
	return err
}

func startUnit(unit string) error {
	out, err := combined("systemctl", "start", unit)
	if err != nil && !staticUnit(out) {
		return fmt.Errorf("start %s: %w", unit, err)
	}
	return nil
}

func stopUnit(unit string) error {
	out, err := combined("systemctl", "stop", unit)
	if err != nil && !strings.Contains(out, "not loaded") && !staticUnit(out) {
		return fmt.Errorf("stop %s: %w", unit, err)
	}
	return nil
}

func combined(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if len(out) > 0 {
		os.Stdout.Write(out)
	}
	return string(out), err
}

func staticUnit(output string) bool {
	return strings.Contains(output, "no installation config") || strings.Contains(output, "static unit")
}
