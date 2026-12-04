package netcfg

import (
	"regexp"
	"strings"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// ParseStations reads the table printed by `iwctl station DEV get-networks`.
func ParseStations(text string) []Station {
	text = ansi.ReplaceAllString(text, "")
	lines := strings.Split(text, "\n")
	nameAt, secAt, sigAt := -1, -1, -1
	var out []Station
	for _, line := range lines {
		if nameAt < 0 {
			lower := strings.ToLower(line)
			n := strings.Index(lower, "network name")
			s := strings.Index(lower, "security")
			g := strings.Index(lower, "signal")
			if n >= 0 && s > n && g > s {
				nameAt, secAt, sigAt = n, s, g
			}
			continue
		}
		if strings.Trim(line, " \t-") == "" {
			continue
		}
		if len(line) <= nameAt {
			continue
		}
		prefix := line[:nameAt]
		nameEnd := secAt
		if nameEnd > len(line) {
			nameEnd = len(line)
		}
		name := strings.TrimSpace(line[nameAt:nameEnd])
		if name == "" || strings.EqualFold(name, "network name") {
			continue
		}
		security := ""
		if len(line) > secAt {
			end := sigAt
			if end > len(line) {
				end = len(line)
			}
			if secAt < end {
				security = strings.TrimSpace(line[secAt:end])
			}
		}
		signal := ""
		if sigAt < len(line) {
			signal = strings.TrimSpace(line[sigAt:])
		}
		out = append(out, Station{
			SSID:      name,
			Security:  security,
			Signal:    signal,
			Connected: strings.Contains(prefix, ">"),
		})
	}
	return out
}

// ParseShow reads one property from `iwctl station DEV show`.
func ParseShow(text, property string) string {
	text = ansi.ReplaceAllString(text, "")
	want := strings.ToLower(property)
	for _, line := range strings.Split(text, "\n") {
		lower := strings.ToLower(line)
		idx := strings.Index(lower, want)
		if idx < 0 {
			continue
		}
		rest := strings.TrimSpace(line[idx+len(property):])
		if rest == "" {
			continue
		}
		return rest
	}
	return ""
}

// ParseIWSSID reads the SSID from `iw dev IFACE link`.
func ParseIWSSID(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "SSID:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "SSID:"))
		}
	}
	return ""
}

// MarkConnected sets Connected on the station whose name matches the show output.
func MarkConnected(list []Station, show string) {
	current := ParseShow(show, "Connected network")
	if current == "" || strings.EqualFold(ParseShow(show, "State"), "disconnected") {
		return
	}
	for i := range list {
		if list[i].SSID == current {
			list[i].Connected = true
		}
	}
}
