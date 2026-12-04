package netcfg

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// System talks to sysfs, ip, and iwctl.
type System struct {
	// Sysfs is the directory that contains interface entries. Empty means /sys/class/net.
	Sysfs string
	// Runner executes a command and returns combined output. Empty uses exec.
	Runner func(name string, args ...string) (string, error)
}

// Devices lists physical interfaces and fills in address and current SSID.
func (s System) Devices() ([]Device, error) {
	root := s.Sysfs
	if root == "" {
		root = "/sys/class/net"
	}
	devices, err := ListDevices(root)
	if err != nil {
		return nil, err
	}
	for i := range devices {
		devices[i].Address = s.ipv4(devices[i].Name)
		if devices[i].Kind != Wifi {
			continue
		}
		show, err := s.run("iwctl", "station", devices[i].Name, "show")
		if err == nil && !strings.EqualFold(ParseShow(show, "State"), "disconnected") {
			devices[i].SSID = ParseShow(show, "Connected network")
		}
		if devices[i].SSID == "" {
			link, linkErr := s.run("iw", "dev", devices[i].Name, "link")
			if linkErr == nil {
				devices[i].SSID = ParseIWSSID(link)
			}
		}
	}
	return devices, nil
}

// Scan asks iwd to scan and returns the networks it found.
func (s System) Scan(device string) ([]Station, error) {
	if _, err := s.run("iwctl", "station", device, "scan"); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(8 * time.Second)
	var show string
	for time.Now().Before(deadline) {
		var err error
		show, err = s.run("iwctl", "station", device, "show")
		if err == nil && !stillScanning(show) {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	out, err := s.run("iwctl", "station", device, "get-networks")
	if err != nil {
		return nil, err
	}
	list := ParseStations(out)
	MarkConnected(list, show)
	SortStations(list)
	return list, nil
}

// Connect joins a network. An empty username is a personal network (passphrase).
// A username is 802.1X. The secrets are arguments to iwctl, which is how iwd
// accepts them without a prompt, and they are not written to the flavour state.
func (s System) Connect(device, ssid, username, passphrase string) error {
	args := []string{"--dont-ask"}
	if username != "" {
		args = append(args, "--username="+username)
		if passphrase != "" {
			args = append(args, "--password="+passphrase)
		}
	} else if passphrase != "" {
		args = append(args, "--passphrase="+passphrase)
	}
	args = append(args, "station", device, "connect", ssid)
	_, err := s.run("iwctl", args...)
	return scrub(err, username, passphrase)
}

// Disconnect drops the current association on a wi-fi interface.
func (s System) Disconnect(device string) error {
	_, err := s.run("iwctl", "station", device, "disconnect")
	return err
}

// ListDevices reads physical interfaces from a sysfs class/net directory.
func ListDevices(sysfs string) ([]Device, error) {
	entries, err := os.ReadDir(sysfs)
	if err != nil {
		return nil, fmt.Errorf("cannot list network interfaces: %w", err)
	}
	var devices []Device
	for _, entry := range entries {
		name := entry.Name()
		if name == "lo" || strings.HasPrefix(name, ".") {
			continue
		}
		kind, ok := kindOf(filepath.Join(sysfs, name))
		if !ok {
			continue
		}
		devices = append(devices, Device{
			Name:    name,
			Kind:    kind,
			Carrier: readCarrier(filepath.Join(sysfs, name)),
		})
	}
	sort.Slice(devices, func(i, j int) bool {
		if devices[i].Kind != devices[j].Kind {
			return devices[i].Kind == Wifi
		}
		return devices[i].Name < devices[j].Name
	})
	return devices, nil
}

func kindOf(base string) (Kind, bool) {
	uevent, _ := os.ReadFile(filepath.Join(base, "uevent"))
	if strings.Contains(string(uevent), "DEVTYPE=wlan") {
		return Wifi, true
	}
	info, err := os.Stat(filepath.Join(base, "wireless"))
	if err == nil && info.IsDir() {
		return Wifi, true
	}
	if _, err := os.Stat(filepath.Join(base, "phy80211")); err == nil {
		return Wifi, true
	}
	if _, err := os.Stat(filepath.Join(base, "device")); err == nil {
		return Ethernet, true
	}
	return "", false
}

func readCarrier(base string) bool {
	data, err := os.ReadFile(filepath.Join(base, "carrier"))
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(data)) == "1"
}

func stillScanning(show string) bool {
	value := strings.ToLower(ParseShow(show, "Scanning"))
	return value == "yes" || value == "true"
}

func (s System) ipv4(name string) string {
	out, err := s.run("ip", "-4", "-o", "addr", "show", "dev", name)
	if err != nil {
		return ""
	}
	fields := strings.Fields(out)
	for i, field := range fields {
		if field == "inet" && i+1 < len(fields) {
			return strings.Split(fields[i+1], "/")[0]
		}
	}
	return ""
}

func (s System) run(name string, args ...string) (string, error) {
	if s.Runner != nil {
		return s.Runner(name, args...)
	}
	cmd := exec.Command(name, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	text := strings.TrimSpace(buf.String())
	if err != nil {
		var execErr *exec.Error
		if errors.As(err, &execErr) && errors.Is(execErr.Err, exec.ErrNotFound) {
			return "", fmt.Errorf("%s is not installed", name)
		}
		if text == "" {
			text = err.Error()
		}
		return text, errors.New(text)
	}
	return text, nil
}

func scrub(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		msg = strings.ReplaceAll(msg, secret, "***")
	}
	return errors.New(msg)
}
