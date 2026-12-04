// Package netcfg detects interfaces and connects wi-fi through iwd.
// Ethernet is left to dhcpcd, which requests DHCP on its own.
// iwd configures wi-fi, including its address.
package netcfg

import (
	"sort"
	"strconv"
	"strings"
)

// Kind is a physical interface class the TUI can show.
type Kind string

const (
	Wifi     Kind = "wifi"
	Ethernet Kind = "ethernet"
)

// Device is one physical network interface.
type Device struct {
	Name    string
	Kind    Kind
	Carrier bool
	Address string
	SSID    string
}

// Station is one network visible to a wi-fi interface.
type Station struct {
	SSID      string
	Security  string
	Signal    string
	Connected bool
}

// Client is the system surface the TUI drives. Tests supply a fake.
type Client interface {
	Devices() ([]Device, error)
	Scan(device string) ([]Station, error)
	Connect(device, ssid, username, passphrase string) error
	Disconnect(device string) error
}

// NeedsIdentity reports whether the network asks for a username.
func NeedsIdentity(security string) bool {
	return strings.EqualFold(strings.TrimSpace(security), "8021x")
}

// NeedsPassphrase reports whether the network asks for a password or passphrase.
func NeedsPassphrase(security string) bool {
	switch strings.ToLower(strings.TrimSpace(security)) {
	case "", "open", "none", "owe":
		return false
	default:
		return true
	}
}

// SortStations puts the connected network first, then the stronger signal.
func SortStations(list []Station) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Connected != list[j].Connected {
			return list[i].Connected
		}
		si, sj := SignalScore(list[i].Signal), SignalScore(list[j].Signal)
		if si != sj {
			return si > sj
		}
		return list[i].SSID < list[j].SSID
	})
}

// SignalScore ranks an iwctl signal cell. Bars count as stars. Numbers are dBm.
func SignalScore(signal string) int {
	signal = strings.TrimSpace(signal)
	if strings.Contains(signal, "*") {
		return strings.Count(signal, "*")
	}
	n, err := strconv.Atoi(signal)
	if err != nil {
		return 0
	}
	return n
}
