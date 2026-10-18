package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"flavour/internal/modules"

	tea "github.com/charmbracelet/bubbletea"
)

type screen int

const (
	screenCategories screen = iota
	screenModules
	screenApps
	screenDetail
)

type row struct {
	id     string
	title  string
	locked bool
}

// Model is the flavour catalogue browser.
type Model struct {
	Catalog   map[string]modules.Module
	State     *modules.State
	StatePath string
	Host      modules.Host
	Installed func(string) bool
	Disk      func([]string) (int, bool)

	screen   screen
	category string
	moduleID string
	itemID   string
	cursor   int
	status   string
}

type doneMsg struct {
	install bool
	name    string
	err     error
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
	switch msg := msg.(type) {
	case tea.KeyMsg:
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
		return m.openRow(), nil
	case "i":
		return m.act(true)
	case "u":
		return m.act(false)
	default:
		return m, nil
	}
}

func (m Model) openRow() Model {
	rows := m.rows()
	if m.cursor < 0 || m.cursor >= len(rows) {
		return m
	}
	selected := rows[m.cursor]
	switch m.screen {
	case screenCategories:
		m.category = selected.id
		m.screen = screenModules
		m.cursor = 0
		m.status = ""
	case screenModules:
		if selected.locked {
			m.itemID = selected.id
			m.screen = screenDetail
			m.status = ""
			return m
		}
		module := m.Catalog[selected.id]
		if len(module.Apps) > 0 {
			m.moduleID = selected.id
			m.screen = screenApps
			m.cursor = 0
			m.status = ""
			return m
		}
		m.itemID = selected.id
		m.screen = screenDetail
		m.status = ""
	case screenApps:
		m.itemID = selected.id
		m.screen = screenDetail
		m.status = ""
	}
	return m
}

// Open jumps straight to an item. Group modules open their app list.
func (m Model) Open(id string) Model {
	if id == "network" {
		m.itemID = id
		m.screen = screenDetail
		m.status = ""
		return m
	}
	module, ok := m.Catalog[id]
	if !ok {
		m.status = "Unknown item " + id
		return m
	}
	if len(module.Apps) > 0 && len(module.Packages) == 0 {
		m.moduleID = id
		m.category = module.Category
		m.screen = screenApps
		m.cursor = 0
		m.status = ""
		return m
	}
	m.itemID = id
	m.screen = screenDetail
	m.status = ""
	return m
}

func (m Model) back() Model {
	switch m.screen {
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
	if m.screen != screenDetail {
		m.status = "Open an item first"
		return m, nil
	}
	if m.itemID == "network" {
		m.status = "Network is part of the base and stays on."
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

func (m Model) View() string {
	var b strings.Builder
	if m.screen == screenDetail {
		b.WriteString(m.detail())
	} else {
		b.WriteString(m.heading())
		b.WriteString("\n\n")
		for i, item := range m.rows() {
			marker := "  "
			if i == m.cursor {
				marker = "> "
			}
			fmt.Fprintf(&b, "%s%s\n", marker, item.title)
		}
	}
	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(m.status)
		b.WriteString("\n")
	}
	b.WriteString("\nup/down move   enter open   i install   u uninstall   esc back   q quit\n")
	return b.String()
}

func (m Model) heading() string {
	switch m.screen {
	case screenCategories:
		return "Categories"
	case screenModules:
		return m.category
	case screenApps:
		if module, ok := m.Catalog[m.moduleID]; ok {
			return module.Name
		}
		return "Apps"
	default:
		return ""
	}
}

func (m Model) detail() string {
	if m.itemID == "network" {
		return strings.Join([]string{
			"Network",
			"",
			"Wired and wireless network using systemd-networkd and iwd.",
			"",
			"RAM: part of the base",
			"Disk: part of the base",
			"Depends: none",
			"Origin: base",
			"",
			"Network is part of the base and stays on.",
		}, "\n")
	}
	module, ok := m.Catalog[m.itemID]
	if !ok {
		return "Unknown item " + m.itemID
	}
	depends := "none"
	if len(module.Depends) > 0 {
		depends = strings.Join(module.Depends, ", ")
	}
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
		"RAM: " + formatRAM(module.RAMKiB),
		"Disk: " + disk,
		"Depends: " + depends,
		"Origin: " + originOf(m.State, m.itemID, module.Packages, m.Installed),
	}
	return strings.Join(lines, "\n")
}

func (m Model) rows() []row {
	switch m.screen {
	case screenCategories:
		return categoryRows(m.Catalog)
	case screenModules:
		return moduleRows(m.Catalog, m.category)
	case screenApps:
		module := m.Catalog[m.moduleID]
		apps := modules.SortedApps(module.Apps)
		rows := make([]row, 0, len(apps))
		for _, app := range apps {
			rows = append(rows, row{id: app.ID, title: app.Name})
		}
		return rows
	default:
		return nil
	}
}

func categoryRows(catalog map[string]modules.Module) []row {
	seen := map[string]bool{}
	var names []string
	for _, module := range catalog {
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
		rows = append(rows, row{id: name, title: displayCategory(name)})
	}
	return rows
}

func moduleRows(catalog map[string]modules.Module, category string) []row {
	var rows []row
	if category == "system" {
		rows = append(rows, row{id: "network", title: "Network (always on)", locked: true})
	}
	var modulesInCategory []modules.Module
	for _, module := range catalog {
		if module.Parent == "" && module.Category == category {
			modulesInCategory = append(modulesInCategory, module)
		}
	}
	sort.Slice(modulesInCategory, func(i, j int) bool {
		return modulesInCategory[i].Name < modulesInCategory[j].Name
	})
	for _, module := range modulesInCategory {
		rows = append(rows, row{id: module.ID, title: module.Name})
	}
	return rows
}

func displayCategory(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func originOf(state *modules.State, id string, packages []string, installed func(string) bool) string {
	if state != nil && state.Has(id) {
		return "flavour"
	}
	for _, pkg := range packages {
		if installed != nil && installed(pkg) {
			return "external"
		}
	}
	return "not installed"
}

func formatRAM(kib int) string {
	if kib <= 0 {
		return "unmeasured"
	}
	return fmt.Sprintf("%.1f MiB", float64(kib)/1024)
}

// RunScript drives the TUI without a terminal. Commands are one per line:
// up, down, enter, back, install, uninstall, quit, pause, open <id>.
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
			m = m.Open(strings.TrimSpace(strings.TrimPrefix(line, "open ")))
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
		}
		next, cmd := m.Update(keyMsg(key))
		updated, ok := next.(Model)
		if !ok {
			return m, fmt.Errorf("unexpected model type")
		}
		m = updated
		drained, err := drain(m, cmd)
		if err != nil {
			return drained, err
		}
		m = drained
	}
	return m, nil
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
