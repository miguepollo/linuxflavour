package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"flavour/internal/measure"
	"flavour/internal/modules"
	"flavour/internal/netcfg"

	tea "github.com/charmbracelet/bubbletea"
)

type screen int

const (
	screenCategories screen = iota
	screenModules
	screenApps
	screenDetail
	screenDevices
	screenStations
	screenIdentity
	screenPassphrase
	screenLink
)

type row struct {
	id    string
	title string
}

// Model is the flavour catalogue browser.
type Model struct {
	Catalog   map[string]modules.Module
	State     *modules.State
	StatePath string
	Host      modules.Host
	Installed func(string) bool
	Disk      func([]string) (int, bool)
	// Measure launches an app and returns its RAM in KiB. Nil uses the real sampler.
	Measure     func(command string) (int, error)
	CatalogPath string
	// Net detects interfaces and connects wi-fi. Nil uses iwd and sysfs.
	Net netcfg.Client

	screen   screen
	category string
	moduleID string
	itemID   string
	cursor   int
	status   string

	devices  []netcfg.Device
	stations []netcfg.Station
	link     netcfg.Device
	device   string
	ssid     string
	security string
	account  string
	secret   []rune
	reveal   bool
	busy     bool
}

type doneMsg struct {
	install bool
	name    string
	err     error
}

type measuredMsg struct {
	id   string
	name string
	kib  int
	err  error
}

// New builds a TUI model. installed reports whether a Debian package is present.
func New(catalog map[string]modules.Module, state *modules.State, statePath string, host modules.Host, installed func(string) bool) Model {
	if installed == nil {
		installed = func(string) bool { return false }
	}
	return Model{
		Catalog:   catalog,
		State:     state,
		StatePath: statePath,
		Host:      host,
		Installed: installed,
		Disk:      QueryDisk,
	}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if updated, cmd, ok := m.applyNetwork(msg); ok {
		return updated, cmd
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.busy && msg.String() != "ctrl+c" && msg.String() != "q" {
			return m, nil
		}
		if m.screen == screenIdentity || m.screen == screenPassphrase {
			return m.onSecret(msg)
		}
		return m.onKey(msg.String())
	case doneMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
		} else if msg.install {
			m.status = "Installed " + msg.name
		} else {
			m.status = "Uninstalled " + msg.name
		}
		return m, nil
	case measuredMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		m.setRAM(msg.id, msg.kib)
		m.status = fmt.Sprintf("%s uses %s. Catalogue updated.", msg.name, formatRAM(msg.kib))
		return m, nil
	default:
		return m, nil
	}
}

func (m Model) onKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc", "backspace":
		m = m.back()
		return m, nil
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
		return m, nil
	case "down", "j":
		if m.cursor+1 < len(m.rows()) {
			m.cursor++
		}
		return m, nil
	case "enter":
		return m.openRow()
	case "i":
		return m.act(true)
	case "u":
		return m.act(false)
	case "t":
		return m.tryApp()
	case "r":
		switch m.screen {
		case screenDevices, screenLink:
			return m.reloadDevices()
		case screenStations:
			if m.device == "" {
				return m, nil
			}
			return m.startScan(m.device)
		default:
			return m, nil
		}
	case "d":
		return m.disconnect()
	default:
		return m, nil
	}
}

func (m Model) openRow() (Model, tea.Cmd) {
	rows := m.rows()
	if m.cursor < 0 || m.cursor >= len(rows) {
		return m, nil
	}
	selected := rows[m.cursor]
	switch m.screen {
	case screenCategories:
		m.category = selected.id
		m.screen = screenModules
		m.cursor = 0
		m.status = ""
	case screenModules:
		if selected.id == "network" {
			return m.openNetwork()
		}
		module := m.Catalog[selected.id]
		if len(module.Apps) > 0 {
			m.moduleID = selected.id
			m.screen = screenApps
			m.cursor = 0
			m.status = ""
			return m, nil
		}
		m.itemID = selected.id
		m.screen = screenDetail
		m.status = ""
	case screenApps:
		m.itemID = selected.id
		m.screen = screenDetail
		m.status = ""
	case screenDevices:
		if m.cursor < 0 || m.cursor >= len(m.devices) {
			return m, nil
		}
		selectedDevice := m.devices[m.cursor]
		if selectedDevice.Kind == netcfg.Wifi {
			return m.startScan(selectedDevice.Name)
		}
		m.link = selectedDevice
		m.screen = screenLink
		m.status = ""
	case screenStations:
		return m.chooseStation()
	}
	return m, nil
}

// Open jumps straight to an item. Group modules open their app list.
func (m Model) Open(id string) (Model, tea.Cmd) {
	if id == "network" {
		return m.openNetwork()
	}
	module, ok := m.Catalog[id]
	if !ok {
		m.status = "Unknown item " + id
		return m, nil
	}
	m.category = module.Category
	if len(module.Apps) > 0 && len(module.Packages) == 0 {
		m.moduleID = id
		m.screen = screenApps
		m.cursor = 0
		m.status = ""
		return m, nil
	}
	m.itemID = id
	if module.Parent != "" {
		m.moduleID = module.Parent
	}
	m.screen = screenDetail
	m.status = ""
	return m, nil
}

func (m Model) back() Model {
	switch m.screen {
	case screenIdentity, screenPassphrase:
		m.secret = nil
		m.account = ""
		m.reveal = false
		m.screen = screenStations
	case screenStations:
		m.screen = screenDevices
		m.cursor = 0
	case screenLink:
		m.screen = screenDevices
		m.cursor = 0
	case screenDevices:
		m.screen = screenModules
		m.category = "system"
		m.cursor = 0
	case screenDetail:
		if module, ok := m.Catalog[m.itemID]; ok && module.Parent != "" {
			m.moduleID = module.Parent
			m.screen = screenApps
		} else {
			m.screen = screenModules
		}
		m.cursor = 0
	case screenApps:
		m.screen = screenModules
		m.cursor = 0
	case screenModules:
		m.screen = screenCategories
		m.cursor = 0
	}
	m.status = ""
	return m
}

func (m Model) act(install bool) (tea.Model, tea.Cmd) {
	if m.screen == screenDevices || m.screen == screenStations || m.screen == screenLink || m.screen == screenIdentity || m.screen == screenPassphrase {
		m.status = "Network stays on. Choose an interface to connect."
		return m, nil
	}
	if m.screen != screenDetail {
		m.status = "Open an item first. Enter opens the highlighted row."
		return m, nil
	}
	module, ok := m.Catalog[m.itemID]
	if !ok {
		m.status = "Unknown item " + m.itemID
		return m, nil
	}
	name := module.Name
	id := m.itemID
	return m, func() tea.Msg {
		var err error
		if install {
			err = modules.Apply(m.Host, m.Catalog, m.State, id)
		} else {
			err = modules.Purge(m.Host, m.Catalog, m.State, id)
		}
		if err == nil && m.StatePath != "" {
			err = modules.SaveState(m.StatePath, *m.State)
		}
		return doneMsg{install: install, name: name, err: err}
	}
}

func (m Model) tryApp() (tea.Model, tea.Cmd) {
	if m.screen == screenDevices || m.screen == screenStations || m.screen == screenLink || m.screen == screenIdentity || m.screen == screenPassphrase {
		m.status = "Network stays on. Choose an interface to connect."
		return m, nil
	}
	if m.screen != screenDetail {
		m.status = "Open an app first"
		return m, nil
	}
	module, ok := m.Catalog[m.itemID]
	if !ok {
		m.status = "Unknown item " + m.itemID
		return m, nil
	}
	if module.Parent == "" && len(module.Apps) > 0 {
		m.status = "Open an app, not the group"
		return m, nil
	}
	command := modules.LaunchCommand(module)
	if command == "" {
		m.status = "This item has no launch command."
		return m, nil
	}
	for _, pkg := range module.Packages {
		if m.Installed != nil && !m.Installed(pkg) {
			m.status = "Install the app first, then press t to measure it."
			return m, nil
		}
	}
	if m.Measure == nil && !measure.GraphicalSession() {
		m.status = "Try an app from a graphical session."
		return m, nil
	}
	sample := m.Measure
	if sample == nil {
		sample = func(command string) (int, error) {
			return measure.Try(command, 12*time.Second)
		}
	}
	id := m.itemID
	name := module.Name
	pkg := ""
	if len(module.Packages) > 0 {
		pkg = module.Packages[0]
	}
	path := m.CatalogPath
	m.status = "Measuring " + name + "..."
	return m, func() tea.Msg {
		kib, err := sample(command)
		if err != nil {
			return measuredMsg{id: id, name: name, err: err}
		}
		if path != "" && pkg != "" {
			err = modules.RecordMeasurement(path, modules.CatalogApp{
				Package:   pkg,
				RAMKiB:    kib,
				Command:   command,
				Method:    "process PSS at initial open",
				Graphical: true,
			})
		}
		return measuredMsg{id: id, name: name, kib: kib, err: err}
	}
}

func (m Model) setRAM(id string, kib int) {
	module, ok := m.Catalog[id]
	if !ok {
		return
	}
	module.RAMKiB = kib
	module.RAMEstimated = false
	m.Catalog[id] = module
	if module.Parent == "" {
		return
	}
	parent, ok := m.Catalog[module.Parent]
	if !ok {
		return
	}
	for i := range parent.Apps {
		if parent.Apps[i].ID == id {
			parent.Apps[i].RAMKiB = kib
			parent.Apps[i].RAMEstimated = false
		}
	}
	m.Catalog[module.Parent] = parent
}

func (m Model) View() string {
	var b strings.Builder
	b.WriteString(m.title())
	if intro := m.intro(); intro != "" {
		b.WriteString("\n\n")
		b.WriteString(intro)
	}
	b.WriteString("\n\n")
	switch m.screen {
	case screenDetail:
		b.WriteString(m.detail())
	case screenIdentity, screenPassphrase:
		b.WriteString(m.secretView())
	case screenLink:
		b.WriteString(m.linkView())
	default:
		b.WriteString(m.listView())
	}
	if m.status != "" {
		b.WriteString("\n\n")
		b.WriteString(m.status)
	}
	b.WriteString("\n\n")
	b.WriteString(m.help())
	b.WriteString("\n")
	return b.String()
}

func (m Model) listView() string {
	rows := m.rows()
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	cursor := m.cursor
	if cursor < 0 || cursor >= len(rows) {
		cursor = 0
	}
	for i, item := range rows {
		marker := "  "
		if i == cursor {
			marker = "> "
		}
		fmt.Fprintf(&b, "%s%s\n", marker, item.title)
	}
	if hint := m.cursorHint(rows[cursor].id); hint != "" {
		b.WriteString("\n")
		b.WriteString(hint)
	}
	return b.String()
}

func (m Model) title() string {
	parts := []string{"Flavour"}
	if m.screen != screenCategories && m.category != "" {
		parts = append(parts, m.categoryTitle(m.category))
	}
	switch m.screen {
	case screenApps:
		if module, ok := m.Catalog[m.moduleID]; ok && module.Name != "" && module.Name != m.categoryTitle(m.category) {
			parts = append(parts, module.Name)
		}
	case screenDevices, screenStations, screenIdentity, screenPassphrase, screenLink:
		parts = append(parts, "Network")
	}
	return strings.Join(parts, "  >  ")
}

func (m Model) intro() string {
	switch m.screen {
	case screenCategories:
		return "Choose a category. System is where you connect to a network and turn services on. Apps are grouped by what they do, lightest memory first."
	case screenModules:
		if m.category == "system" {
			return "Turn a service on, or set up the network. Services stay off until you install them."
		}
		return m.categoryBlurb(m.category)
	case screenApps:
		if module, ok := m.Catalog[m.moduleID]; ok && module.Description != "" {
			return module.Description + " Lightest memory comes first."
		}
		return "Lightest memory comes first."
	default:
		return m.networkIntro()
	}
}

func (m Model) help() string {
	switch m.screen {
	case screenCategories:
		return "Arrow keys move. Enter opens the highlighted row. q quits."
	case screenModules, screenApps:
		return "Arrow keys move. Enter opens the highlighted row. Esc goes back. q quits."
	case screenDetail:
		return m.detailHelp()
	default:
		return m.networkHelp()
	}
}

func (m Model) detailHelp() string {
	return "Esc goes back. q quits."
}

func (m Model) detail() string {
	module, ok := m.Catalog[m.itemID]
	if !ok {
		return "Unknown item " + m.itemID
	}
	depends := m.dependsLine(module)
	disk := "unknown"
	if m.Disk != nil {
		if kib, known := m.Disk(module.Packages); known {
			disk = fmt.Sprintf("%d KiB", kib)
		}
	}
	lines := []string{
		module.Name,
		"",
		module.Description,
		"",
		"Status: " + m.itemState(module),
		"Memory: " + formatMemory(module.RAMKiB, module.RAMEstimated),
		"Disk: " + disk,
		"Depends: " + depends,
		"",
		m.actionPrompt(module),
	}
	return strings.Join(lines, "\n")
}

func (m Model) actionPrompt(module modules.Module) string {
	state := m.itemState(module)
	installed := state == "on" || state == "installed" || state == "installed outside flavour"
	if !installed {
		if canMeasure(module) {
			return "Press i to install it. Once it is installed, t measures its memory."
		}
		if len(module.Units) > 0 {
			return "Press i to install it and turn it on."
		}
		return "Press i to install it."
	}
	if canMeasure(module) {
		return "Press t to measure its memory. Press u to remove it."
	}
	if len(module.Units) > 0 {
		return "Press u to turn it off and remove it."
	}
	return "Press u to remove it."
}

func (m Model) rows() []row {
	switch m.screen {
	case screenCategories:
		return m.categoryRows()
	case screenModules:
		return m.moduleList()
	case screenApps:
		return m.appRows()
	case screenDevices:
		return m.deviceRows()
	case screenStations:
		return m.stationRows()
	default:
		return nil
	}
}

func (m Model) categoryRows() []row {
	seen := map[string]bool{}
	var names []string
	for _, module := range m.Catalog {
		if module.Parent != "" || module.Category == "" || seen[module.Category] {
			continue
		}
		seen[module.Category] = true
		names = append(names, module.Category)
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i] == "system" {
			return true
		}
		if names[j] == "system" {
			return false
		}
		return names[i] < names[j]
	})
	rows := make([]row, 0, len(names))
	for _, name := range names {
		rows = append(rows, row{id: name, title: labelLine(m.categoryTitle(name), m.categoryTag(name))})
	}
	return rows
}

func (m Model) moduleList() []row {
	var rows []row
	if m.category == "system" {
		rows = append(rows, row{id: "network", title: labelLine("Network", "connect")})
	}
	var modulesInCategory []modules.Module
	for _, module := range m.Catalog {
		if module.Parent == "" && module.Category == m.category {
			modulesInCategory = append(modulesInCategory, module)
		}
	}
	sort.Slice(modulesInCategory, func(i, j int) bool {
		return modulesInCategory[i].Name < modulesInCategory[j].Name
	})
	for _, module := range modulesInCategory {
		rows = append(rows, row{id: module.ID, title: labelLine(module.Name, m.itemState(module))})
	}
	return rows
}

func (m Model) appRows() []row {
	module := m.Catalog[m.moduleID]
	apps := modules.SortedApps(module.Apps)
	rows := make([]row, 0, len(apps))
	for _, app := range apps {
		var bits []string
		if app.RAMKiB > 0 {
			bits = append(bits, formatMemory(app.RAMKiB, app.RAMEstimated))
		}
		if child, ok := m.Catalog[app.ID]; ok {
			switch m.itemState(child) {
			case "installed", "installed outside flavour":
				bits = append(bits, m.itemState(child))
			}
		}
		rows = append(rows, row{id: app.ID, title: labelLine(app.Name, strings.Join(bits, ", "))})
	}
	return rows
}

func (m Model) cursorHint(id string) string {
	switch m.screen {
	case screenCategories:
		return m.categoryBlurb(id)
	case screenModules:
		if id == "network" {
			return "Detect interfaces, choose a wi-fi network, and enter its password."
		}
		if module, ok := m.Catalog[id]; ok {
			return module.Description
		}
	case screenApps:
		if module, ok := m.Catalog[id]; ok {
			return module.Description
		}
	case screenDevices:
		return "Enter a wi-fi interface to scan nearby networks. Enter an ethernet interface to see its address."
	case screenStations:
		if m.cursor < 0 || m.cursor >= len(m.stations) {
			return ""
		}
		station := m.stations[m.cursor]
		if station.Connected {
			return "Already connected. Press d to disconnect."
		}
		if netcfg.NeedsIdentity(station.Security) {
			return "Asks for a username and a password, then connects."
		}
		if netcfg.NeedsPassphrase(station.Security) {
			return "Asks for a password, then connects."
		}
		return "Open network. Enter connects without a password."
	}
	return ""
}

func (m Model) categoryTitle(name string) string {
	if name == "system" {
		return "System"
	}
	for _, module := range m.Catalog {
		if module.Parent == "" && module.Category == name && len(module.Apps) > 0 && module.Name != "" {
			return module.Name
		}
	}
	return displayCategory(name)
}

func (m Model) categoryTag(name string) string {
	switch name {
	case "system":
		return "services and network"
	case "browsers":
		return "web browsers"
	case "communication":
		return "mail and messaging"
	case "multimedia":
		return "audio and video"
	case "text":
		return "editors and files"
	case "desktops":
		return "graphical sessions"
	default:
		return ""
	}
}

func (m Model) dependsLine(module modules.Module) string {
	if len(module.Depends) == 0 {
		return "none"
	}
	names := make([]string, 0, len(module.Depends))
	for _, id := range module.Depends {
		if other, ok := m.Catalog[id]; ok && other.Name != "" {
			names = append(names, other.Name)
			continue
		}
		names = append(names, id)
	}
	return strings.Join(names, ", ")
}

func (m Model) categoryBlurb(name string) string {
	if name == "system" {
		return "Connect to a network, or turn a service on. Services stay off until you install them."
	}
	for _, module := range m.Catalog {
		if module.Parent == "" && module.Category == name && len(module.Apps) > 0 && module.Description != "" {
			return module.Description
		}
	}
	return ""
}

func (m Model) itemState(module modules.Module) string {
	if m.State != nil && m.State.Has(module.ID) {
		if len(module.Units) > 0 {
			return "on"
		}
		return "installed"
	}
	for _, pkg := range module.Packages {
		if m.Installed != nil && m.Installed(pkg) {
			return "installed outside flavour"
		}
	}
	if len(module.Units) > 0 {
		return "off"
	}
	if len(module.Apps) > 0 && len(module.Packages) == 0 {
		return fmt.Sprintf("%d apps", len(module.Apps))
	}
	return "not installed"
}

func canMeasure(module modules.Module) bool {
	if module.Parent == "" && len(module.Apps) > 0 {
		return false
	}
	return module.Command != "" || module.Parent != ""
}

func displayCategory(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func formatRAM(kib int) string {
	return formatMemory(kib, false)
}

func formatMemory(kib int, estimated bool) string {
	if kib <= 0 {
		return "unmeasured"
	}
	if estimated {
		return fmt.Sprintf("about %.0f MiB", float64(kib)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(kib)/1024)
}

// RunScript drives the TUI without a terminal. Commands are one per line:
// up, down, enter, back, install, uninstall, try, quit, pause, open <id>,
// user <name>, pass <secret>.
func RunScript(m Model, script string) (Model, error) {
	for _, line := range strings.Split(script, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line == "pause" {
			time.Sleep(3 * time.Second)
			continue
		}
		if strings.HasPrefix(line, "open ") {
			next, cmd := m.Open(strings.TrimSpace(strings.TrimPrefix(line, "open ")))
			updated, err := apply(next, cmd)
			if err != nil {
				return updated, err
			}
			m = updated
			continue
		}
		if line == "user" || strings.HasPrefix(line, "user ") || line == "pass" || strings.HasPrefix(line, "pass ") {
			secret := ""
			switch {
			case strings.HasPrefix(line, "user "):
				secret = strings.TrimPrefix(line, "user ")
			case strings.HasPrefix(line, "pass "):
				secret = strings.TrimPrefix(line, "pass ")
			}
			m.secret = []rune(secret)
			next, cmd := m.Update(keyMsg("enter"))
			updated, err := apply(next, cmd)
			if err != nil {
				return updated, err
			}
			m = updated
			continue
		}
		key := line
		switch line {
		case "back":
			key = "esc"
		case "install":
			key = "i"
		case "uninstall":
			key = "u"
		case "try":
			key = "t"
		}
		next, cmd := m.Update(keyMsg(key))
		updated, err := apply(next, cmd)
		if err != nil {
			return updated, err
		}
		m = updated
	}
	return m, nil
}

func apply(next tea.Model, cmd tea.Cmd) (Model, error) {
	updated, ok := next.(Model)
	if !ok {
		return Model{}, fmt.Errorf("unexpected model type")
	}
	return drain(updated, cmd)
}

func keyMsg(key string) tea.Msg {
	switch key {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
}

func drain(m Model, cmd tea.Cmd) (Model, error) {
	for cmd != nil {
		msg := cmd()
		if msg == nil {
			break
		}
		if _, quit := msg.(tea.QuitMsg); quit {
			return m, nil
		}
		next, nextCmd := m.Update(msg)
		updated, ok := next.(Model)
		if !ok {
			return m, fmt.Errorf("unexpected model type")
		}
		m = updated
		cmd = nextCmd
	}
	return m, nil
}
