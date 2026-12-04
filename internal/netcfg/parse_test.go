package netcfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const networkTable = `
                                 Networks
--------------------------------------------------------------------------------
      Network name                     Security             Signal
--------------------------------------------------------------------------------
      Cafe Guest                       open                 ****
>     Home Wifi                        psk                  ***
      Work                             8021x                **
`

func TestParseStations(t *testing.T) {
	list := ParseStations(networkTable)
	if len(list) != 3 {
		t.Fatalf("stations = %#v", list)
	}
	if list[0].SSID != "Cafe Guest" || list[0].Security != "open" || list[0].Signal != "****" || list[0].Connected {
		t.Fatalf("open = %#v", list[0])
	}
	if list[1].SSID != "Home Wifi" || list[1].Security != "psk" || !list[1].Connected {
		t.Fatalf("psk = %#v", list[1])
	}
	if list[2].SSID != "Work" || !NeedsIdentity(list[2].Security) || !NeedsPassphrase(list[2].Security) {
		t.Fatalf("enterprise = %#v", list[2])
	}
	if NeedsPassphrase("open") || NeedsPassphrase("owe") || !NeedsPassphrase("psk") {
		t.Fatal("passphrase policy")
	}
}

func TestParseIWSSID(t *testing.T) {
	text := "Connected to aa:bb:cc:dd:ee:ff (on wlo1)\n\tSSID: Home Wifi\n\tfreq: 2412\n"
	if ParseIWSSID(text) != "Home Wifi" {
		t.Fatal(ParseIWSSID(text))
	}
	if ParseIWSSID("Not connected.\n") != "" {
		t.Fatal("unexpected ssid")
	}
}

func TestParseShowAndMarkConnected(t *testing.T) {
	show := `
                                 Station: wlo1
--------------------------------------------------------------------------------
            State                 connected
            Connected network     Home Wifi
            Scanning              no
`
	if ParseShow(show, "State") != "connected" {
		t.Fatal(ParseShow(show, "State"))
	}
	if ParseShow(show, "Scanning") != "no" {
		t.Fatal(ParseShow(show, "Scanning"))
	}
	list := ParseStations(strings.ReplaceAll(networkTable, ">     Home Wifi", "      Home Wifi"))
	MarkConnected(list, show)
	if !list[1].Connected {
		t.Fatalf("marked = %#v", list)
	}
}

func TestSortStationsBySignal(t *testing.T) {
	list := []Station{
		{SSID: "weak", Signal: "*"},
		{SSID: "here", Signal: "**", Connected: true},
		{SSID: "strong", Signal: "****"},
	}
	SortStations(list)
	if list[0].SSID != "here" || list[1].SSID != "strong" || list[2].SSID != "weak" {
		t.Fatalf("order = %#v", list)
	}
	if SignalScore("-40") <= SignalScore("-80") {
		t.Fatal("dBm order")
	}
}

func TestListDevices(t *testing.T) {
	root := t.TempDir()
	writeDev(t, root, "wlo1", "DEVTYPE=wlan\n", "1", true)
	writeDev(t, root, "eno1", "", "0", false)
	writeDev(t, root, "lo", "", "1", false)
	if err := os.MkdirAll(filepath.Join(root, "br0"), 0o755); err != nil {
		t.Fatal(err)
	}

	devices, err := ListDevices(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("devices = %#v", devices)
	}
	if devices[0].Name != "wlo1" || devices[0].Kind != Wifi || !devices[0].Carrier {
		t.Fatalf("wifi = %#v", devices[0])
	}
	if devices[1].Name != "eno1" || devices[1].Kind != Ethernet || devices[1].Carrier {
		t.Fatalf("ethernet = %#v", devices[1])
	}
}

func TestConnectScrubsSecret(t *testing.T) {
	secret := "p@ss word"
	system := System{Runner: func(name string, args ...string) (string, error) {
		if name != "iwctl" {
			t.Fatalf("command = %s %v", name, args)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--passphrase="+secret) || !strings.Contains(joined, "connect") {
			t.Fatalf("args = %v", args)
		}
		return "failed " + secret, errorsNew("failed " + secret)
	}}
	err := system.Connect("wlo1", "Home Wifi", "", secret)
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatal(err)
	}
	if !strings.Contains(err.Error(), "***") {
		t.Fatal(err)
	}
}

func TestConnectEnterpriseUsesUsername(t *testing.T) {
	system := System{Runner: func(name string, args ...string) (string, error) {
		if name != "iwctl" {
			t.Fatalf("command = %s", name)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--username=ada") || !strings.Contains(joined, "--password=secret") {
			t.Fatalf("args = %v", args)
		}
		if strings.Contains(joined, "--passphrase=") {
			t.Fatalf("args = %v", args)
		}
		return "", nil
	}}
	if err := system.Connect("wlo1", "Work", "ada", "secret"); err != nil {
		t.Fatal(err)
	}
}

func TestScanParsesTable(t *testing.T) {
	system := System{Runner: func(name string, args ...string) (string, error) {
		if name != "iwctl" {
			return "", errorsNew(name)
		}
		switch {
		case len(args) >= 3 && args[2] == "scan":
			return "", nil
		case len(args) >= 3 && args[2] == "show":
			return "Scanning              no\nState                 disconnected\n", nil
		case len(args) >= 3 && args[2] == "get-networks":
			return networkTable, nil
		default:
			return "", errorsNew("unexpected " + strings.Join(args, " "))
		}
	}}
	list, err := system.Scan("wlo1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].SSID != "Home Wifi" {
		t.Fatalf("sorted = %#v", list)
	}
}

func writeDev(t *testing.T, root, name, uevent, carrier string, wifi bool) {
	t.Helper()
	base := filepath.Join(root, name)
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if uevent != "" {
		if err := os.WriteFile(filepath.Join(base, "uevent"), []byte(uevent), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if carrier != "" {
		if err := os.WriteFile(filepath.Join(base, "carrier"), []byte(carrier+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if wifi {
		if err := os.MkdirAll(filepath.Join(base, "wireless"), 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	if name != "lo" {
		if err := os.MkdirAll(filepath.Join(base, "device"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

type simpleError string

func (e simpleError) Error() string { return string(e) }

func errorsNew(text string) error { return simpleError(text) }
