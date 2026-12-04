package tui

import (
	"fmt"
	"strings"
	"time"

	"flavour/internal/netcfg"

	tea "github.com/charmbracelet/bubbletea"
)

type devicesMsg struct {
	devices []netcfg.Device
	err     error
}

type scanMsg struct {
	device   string
	stations []netcfg.Station
	err      error
}

type connectMsg struct {
	ssid    string
	address string
	devices []netcfg.Device
	err     error
}

type disconnectedMsg struct {
	device  string
	devices []netcfg.Device
	err     error
}

func (m Model) net() netcfg.Client {
	if m.Net != nil {
		return m.Net
	}
	return netcfg.System{}
}

func (m Model) openNetwork() (Model, tea.Cmd) {
	m.category = "system"
	m.screen = screenDevices
	m.cursor = 0
	m.busy = true
	m.status = "Looking for interfaces..."
	client := m.net()
	return m, func() tea.Msg {
		devices, err := client.Devices()
		return devicesMsg{devices: devices, err: err}
	}
}

func (m Model) reloadDevices() (Model, tea.Cmd) {
	m.busy = true
	m.status = "Refreshing interfaces..."
	client := m.net()
	return m, func() tea.Msg {
		devices, err := client.Devices()
		return devicesMsg{devices: devices, err: err}
	}
}

func (m Model) startScan(device string) (Model, tea.Cmd) {
	m.device = device
	m.busy = true
	m.status = "Scanning " + device + " for networks..."
	client := m.net()
	return m, func() tea.Msg {
		stations, err := client.Scan(device)
		return scanMsg{device: device, stations: stations, err: err}
	}
}

func (m Model) chooseStation() (Model, tea.Cmd) {
	if m.cursor < 0 || m.cursor >= len(m.stations) {
		return m, nil
	}
	station := m.stations[m.cursor]
	m.ssid = station.SSID
	m.security = station.Security
	m.secret = nil
	m.account = ""
	m.reveal = false
	if station.Connected {
		m.status = "Already connected to " + station.SSID + ". Press d to disconnect."
		return m, nil
	}
	if netcfg.NeedsIdentity(station.Security) {
		m.screen = screenIdentity
		m.status = ""
		return m, nil
	}
	if netcfg.NeedsPassphrase(station.Security) {
		m.screen = screenPassphrase
		m.status = ""
		return m, nil
	}
	return m.startConnect("", "")
}

func (m Model) onSecret(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.busy && msg.Type != tea.KeyCtrlC {
		return m, nil
	}
	switch msg.Type {
	case tea.KeyEnter:
		return m.submitSecret()
	case tea.KeyEsc:
		m.secret = nil
		m.account = ""
		m.reveal = false
		m.screen = screenStations
		m.status = ""
		return m, nil
	case tea.KeyBackspace:
		if len(m.secret) > 0 {
			m.secret = m.secret[:len(m.secret)-1]
		}
		return m, nil
	case tea.KeyCtrlT:
		m.reveal = !m.reveal
		return m, nil
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeySpace:
		m.secret = append(m.secret, ' ')
		return m, nil
	case tea.KeyRunes:
		m.secret = append(m.secret, msg.Runes...)
		return m, nil
	default:
		return m, nil
	}
}

func (m Model) submitSecret() (Model, tea.Cmd) {
	if m.screen == screenIdentity {
		if len(m.secret) == 0 {
			m.status = "Type the username."
			return m, nil
		}
		m.account = string(m.secret)
		m.secret = nil
		m.reveal = false
		m.screen = screenPassphrase
		m.status = ""
		return m, nil
	}
	if netcfg.NeedsPassphrase(m.security) && len(m.secret) == 0 {
		m.status = "Type the password."
		return m, nil
	}
	pass := string(m.secret)
	user := m.account
	m.secret = nil
	m.reveal = false
	return m.startConnect(user, pass)
}

func (m Model) startConnect(username, passphrase string) (Model, tea.Cmd) {
	m.busy = true
	m.status = "Connecting to " + m.ssid + "..."
	client := m.net()
	device := m.device
	ssid := m.ssid
	return m, func() tea.Msg {
		if err := client.Connect(device, ssid, username, passphrase); err != nil {
			return connectMsg{ssid: ssid, err: err}
		}
		address, devices := waitForAddress(client, device)
		return connectMsg{ssid: ssid, address: address, devices: devices}
	}
}

func waitForAddress(client netcfg.Client, device string) (string, []netcfg.Device) {
	deadline := time.Now().Add(5 * time.Second)
	var last []netcfg.Device
	for {
		devices, err := client.Devices()
		if err == nil {
			last = devices
			for _, deviceInfo := range devices {
				if deviceInfo.Name == device && deviceInfo.Address != "" {
					return deviceInfo.Address, devices
				}
			}
		}
		if !time.Now().Before(deadline) {
			return "", last
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (m Model) disconnect() (Model, tea.Cmd) {
	device := m.device
	switch m.screen {
	case screenLink:
		m.status = "Unplug the cable to disconnect ethernet."
		return m, nil
	case screenDevices:
		if m.cursor < 0 || m.cursor >= len(m.devices) {
			return m, nil
		}
		selected := m.devices[m.cursor]
		if selected.Kind != netcfg.Wifi {
			m.status = "Unplug the cable to disconnect ethernet."
			return m, nil
		}
		device = selected.Name
		if selected.SSID == "" && selected.Address == "" {
			m.status = selected.Name + " is not connected."
			return m, nil
		}
	case screenStations:
		connected := false
		for _, station := range m.stations {
			if station.Connected {
				connected = true
			}
		}
		if !connected {
			m.status = "Not connected."
			return m, nil
		}
	default:
		return m, nil
	}
	if device == "" {
		m.status = "Open a wi-fi interface first."
		return m, nil
	}
	m.busy = true
	m.status = "Disconnecting " + device + "..."
	client := m.net()
	return m, func() tea.Msg {
		err := client.Disconnect(device)
		devices, devicesErr := client.Devices()
		if err == nil {
			err = devicesErr
		}
		return disconnectedMsg{device: device, devices: devices, err: err}
	}
}

func (m Model) applyNetwork(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case devicesMsg:
		m.busy = false
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil, true
		}
		m.devices = msg.devices
		if m.screen == screenLink {
			for _, device := range m.devices {
				if device.Name == m.link.Name {
					m.link = device
				}
			}
		}
		if m.status == "Looking for interfaces..." || m.status == "Refreshing interfaces..." {
			m.status = ""
		}
		if m.screen == screenDevices && len(m.devices) == 0 {
			m.status = "No network interfaces found."
		}
		return m, nil, true
	case scanMsg:
		m.busy = false
		if msg.device != "" {
			m.device = msg.device
		}
		if msg.err != nil {
			m.status = explainWiFi(msg.err)
			return m, nil, true
		}
		m.stations = msg.stations
		netcfg.SortStations(m.stations)
		m.screen = screenStations
		m.cursor = 0
		if len(m.stations) == 0 {
			m.status = "No networks found. Press r to scan again."
			return m, nil, true
		}
		m.status = ""
		return m, nil, true
	case connectMsg:
		m.busy = false
		m.secret = nil
		m.screen = screenStations
		if msg.err != nil {
			m.status = explainWiFi(msg.err)
			return m, nil, true
		}
		if len(msg.devices) > 0 {
			m.devices = msg.devices
		}
		for i := range m.stations {
			m.stations[i].Connected = m.stations[i].SSID == msg.ssid
		}
		if msg.address != "" {
			m.status = fmt.Sprintf("Connected to %s. Address %s.", msg.ssid, msg.address)
		} else {
			m.status = fmt.Sprintf("Connected to %s. No address yet. Esc goes back to the interface list, where r refreshes it.", msg.ssid)
		}
		return m, nil, true
	case disconnectedMsg:
		m.busy = false
		if len(msg.devices) > 0 {
			m.devices = msg.devices
		}
		for i := range m.stations {
			m.stations[i].Connected = false
		}
		if msg.err != nil {
			m.status = explainWiFi(msg.err)
			return m, nil, true
		}
		m.status = "Disconnected " + msg.device + "."
		return m, nil, true
	default:
		return m, nil, false
	}
}

func (m Model) deviceRows() []row {
	rows := make([]row, 0, len(m.devices))
	for _, device := range m.devices {
		rows = append(rows, row{id: device.Name, title: deviceTitle(device)})
	}
	return rows
}

func (m Model) stationRows() []row {
	rows := make([]row, 0, len(m.stations))
	for _, station := range m.stations {
		rows = append(rows, row{id: station.SSID, title: stationTitle(station)})
	}
	return rows
}

func deviceTitle(device netcfg.Device) string {
	kind := "ethernet"
	state := "not connected"
	if device.Kind == netcfg.Wifi {
		kind = "wi-fi"
		switch {
		case device.SSID != "" && device.Address != "":
			state = device.Address + "  " + device.SSID
		case device.SSID != "":
			state = "connected to " + device.SSID
		case device.Address != "":
			state = device.Address
		}
	} else {
		switch {
		case !device.Carrier:
			state = "cable unplugged"
		case device.Address != "":
			state = device.Address
		default:
			state = "cable in, no address yet"
		}
	}
	return labelLine(device.Name+"  "+kind, state)
}

func stationTitle(station netcfg.Station) string {
	protect := "open"
	switch {
	case netcfg.NeedsIdentity(station.Security):
		protect = "username and password"
	case netcfg.NeedsPassphrase(station.Security):
		protect = "password"
	}
	state := protect
	if station.Signal != "" {
		state += "   " + station.Signal
	}
	if station.Connected {
		state = "connected, " + state
	}
	return labelLine(station.SSID, state)
}

func (m Model) secretView() string {
	if m.busy {
		return "Connecting to " + m.ssid + ".\nWaiting for the association and an address."
	}
	if m.screen == screenIdentity {
		return strings.Join([]string{
			"Username for " + m.ssid,
			"",
			"This network asks for an account as well as a password.",
			"",
			"Username: " + mask(m.secret, true) + "_",
		}, "\n")
	}
	return strings.Join([]string{
		"Password for " + m.ssid,
		"",
		"The password goes to iwd, which stores it so this machine can reconnect.",
		"It is not written to the flavour state file.",
		"",
		"Password: " + mask(m.secret, m.reveal) + "_",
	}, "\n")
}

func (m Model) linkView() string {
	device := m.link
	for _, candidate := range m.devices {
		if candidate.Name == device.Name {
			device = candidate
		}
	}
	cable := "unplugged"
	if device.Carrier {
		cable = "plugged in"
	}
	address := "none yet"
	if device.Address != "" {
		address = device.Address
	}
	return strings.Join([]string{
		device.Name,
		"",
		"Kind: ethernet",
		"Cable: " + cable,
		"Address: " + address,
		"",
		"This interface requests an address by itself when a cable is plugged in.",
	}, "\n")
}

func (m Model) networkHelp() string {
	switch m.screen {
	case screenDevices:
		return "Enter opens the highlighted interface. r refreshes. d disconnects wi-fi. Esc goes back. q quits."
	case screenStations:
		return "Enter connects. A protected network asks for the password next. r scans again. d disconnects. Esc goes back. q quits."
	case screenIdentity:
		return "Type the username. Enter continues to the password. Esc cancels. Ctrl+C quits."
	case screenPassphrase:
		if m.reveal {
			return "Enter connects. Esc cancels. Ctrl+T hides the password. Ctrl+C quits."
		}
		return "Enter connects. Esc cancels. Ctrl+T shows the password. Ctrl+C quits."
	case screenLink:
		return "r refreshes the address. Esc goes back. q quits."
	default:
		return ""
	}
}

func (m Model) networkIntro() string {
	switch m.screen {
	case screenDevices:
		return "Ethernet takes an address by itself when a cable is plugged in. Wi-Fi: press Enter, pick a network, type the password, and it connects. Network stays on."
	case screenStations:
		return "Pick a network on " + m.device + ". More stars means a stronger signal. A protected network asks for the password. An open network connects immediately."
	case screenLink, screenIdentity, screenPassphrase:
		return ""
	default:
		return ""
	}
}

func explainWiFi(err error) string {
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "not installed") {
		return msg + ". Wi-Fi setup needs iwd."
	}
	if strings.Contains(lower, "dbus") ||
		strings.Contains(lower, "not provided") ||
		strings.Contains(lower, "iwd") {
		return msg + ". Wi-Fi needs iwd running, and iwd needs D-Bus. Turn D-Bus on from the System list, then scan again."
	}
	return msg
}

func mask(secret []rune, reveal bool) string {
	if reveal {
		return string(secret)
	}
	return strings.Repeat("*", len(secret))
}

func labelLine(name, status string) string {
	if status == "" {
		return name
	}
	return fmt.Sprintf("%-24s %s", name, status)
}
