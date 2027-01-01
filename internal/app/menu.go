package app

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Vahtera/wordterm/internal/settings"
	"github.com/Vahtera/wordterm/internal/ui"
)

var invert = lipgloss.NewStyle().Reverse(true)

func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

// keyName is the name used for key bindings; shifted "+" is normalised.
func keyName(msg tea.KeyPressMsg) string {
	k := msg.String()
	switch k {
	case "ctrl+shift+=": // US layouts: Ctrl and the + key (Shift+=)
		return "ctrl++"
	case "ctrl+_": // terminals without enhanced key reporting send Ctrl+_ for Ctrl+-
		return "ctrl+-"
	case "shift+=":
		return "+"
	}
	if t := msg.Key().Text; t == "+" || t == "-" {
		return t
	}
	return k
}

type menuState struct {
	tab, item int
	subOpen   bool
	subItem   int
}

type menuItem struct {
	label    string
	sep      bool
	run      func(m *Model) tea.Cmd
	children []menuItem
}

type menuTab struct {
	name  string
	items []menuItem
}

func (m Model) menus() []menuTab {
	do := func(f func(m *Model)) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd { f(m); return nil }
	}
	return []menuTab{
		{"File", []menuItem{
			{label: "New Project...", run: (*Model).newProject},
			{label: "Open Project...", run: (*Model).openProject},
			{label: "Save", run: do(func(m *Model) { m.askSave() })},
			{label: "Save As...", run: (*Model).saveAs},
			{label: "Project Info...", run: (*Model).projectInfo},
			{sep: true},
			{label: "Import", children: []menuItem{
				{label: "Scrivener...", run: (*Model).importScrivener},
				{label: "Markdown...", run: (*Model).importMarkdown},
				{label: "ePub...", run: (*Model).importEPUB},
			}},
			{label: "Export", children: []menuItem{
				{label: "Markdown...", run: (*Model).exportMarkdown},
				{label: "ePub...", run: (*Model).exportEPUB},
				{sep: true},
				{label: "Chapter to Markdown...", run: (*Model).exportChapterMarkdown},
				{label: "Chapter to ePub...", run: (*Model).exportChapterEPUB},
			}},
			{sep: true},
			{label: "Quit", run: (*Model).requestQuit},
		}},
		{"Settings", []menuItem{
			{label: "Navigator Size", run: do(func(m *Model) { m.adjust = adjNav })},
			{label: "Write Size", run: do(func(m *Model) { m.adjust = adjWrite })},
			{label: "Screenwriter Mode (" + m.cfg.Keys["screenwriter"] + ")", run: do(func(m *Model) { m.toggleScreenwriter() })},
			{label: "Rebind Keys", run: do(func(m *Model) { m.rebind = &rebindState{} })},
			{label: "Word Wrap: " + onOff(m.cfg.WordWrap), run: do(func(m *Model) { m.toggleWrap() })},
			{label: "Autosave: " + onOff(m.cfg.Autosave), run: do(func(m *Model) { m.toggleAutosave() })},
			{label: "Change Theme...", run: do(func(m *Model) { m.openThemeChooser() })},
			{label: "Default Save Path...", run: (*Model).askSavePath},
			{label: "Author Name...", run: (*Model).askAuthor},
		}},
		{"Help", []menuItem{
			{label: "About...", run: do(func(m *Model) { m.overlay = ovAbout })},
			{label: "Keys", run: do(func(m *Model) { m.overlay = ovHelp })},
		}},
	}
}

func (m *Model) menuKey(k string) tea.Cmd {
	tabs, mn := m.menus(), m.menu
	items := tabs[mn.tab].items

	// Helper function to step through menu items, skipping separators.
	step := func(list []menuItem, cur, d int) int {
		for i := 0; i < len(list); i++ {
			cur = (cur + d + len(list)) % len(list)
			if !list[cur].sep {
				return cur
			}
		}
		return cur
	}

	// 1. Handle submenu navigation keys.
	if mn.subOpen {
		kids := items[mn.item].children
		switch k {
		case "esc", "left":
			mn.subOpen = false
		case "up":
			mn.subItem = step(kids, mn.subItem, -1)
		case "down":
			mn.subItem = step(kids, mn.subItem, 1)
		case "enter":
			it := kids[mn.subItem]
			m.menu = nil
			if it.run != nil {
				return it.run(m)
			}
		}
		return nil
	}

	// 2. Handle menu navigation keys.
	switch k {
	case "esc":
		m.menu = nil
	case "left":
		mn.tab, mn.item = (mn.tab+len(tabs)-1)%len(tabs), 0
	case "right":
		if len(items[mn.item].children) > 0 {
			mn.subOpen, mn.subItem = true, 0
		} else {
			mn.tab, mn.item = (mn.tab+1)%len(tabs), 0
		}
	case "up":
		mn.item = step(items, mn.item, -1)
	case "down":
		mn.item = step(items, mn.item, 1)
	case "enter":
		it := items[mn.item]
		if len(it.children) > 0 {
			mn.subOpen, mn.subItem = true, 0
			break
		}
		m.menu = nil
		if it.run != nil {
			return it.run(m)
		}
	}
	return nil
}

func itemLabel(it menuItem) string {
	if len(it.children) > 0 {
		return it.label + " ▶"
	}
	return it.label
}

func (m Model) menuBox() string {
	tabs, mn := m.menus(), m.menu
	w, hw := 0, 0
	for _, t := range tabs {
		hw += len(t.name) + 2
	}
	w = hw
	for _, it := range tabs[mn.tab].items {
		w = max(w, len([]rune(itemLabel(it)))+2)
	}
	var head strings.Builder
	for i, t := range tabs {
		s := " " + t.name + " "
		if i == mn.tab {
			s = invert.Render(s)
		}
		head.WriteString(s)
	}
	head.WriteString(strings.Repeat(" ", w-hw))
	lines := []string{head.String()}
	for i, it := range tabs[mn.tab].items {
		if it.sep {
			lines = append(lines, strings.Repeat("─", w))
			continue
		}
		row := ui.Pad(" "+itemLabel(it), w)
		if i == mn.item {
			row = invert.Render(row)
		}
		lines = append(lines, row)
	}
	return m.theme.Box(strings.Join(lines, "\n"))
}

func (m Model) subMenuBox() string {
	mn := m.menu
	kids := m.menus()[mn.tab].items[mn.item].children
	w := 0
	for _, it := range kids {
		w = max(w, len([]rune(itemLabel(it)))+2)
	}
	var lines []string
	for i, it := range kids {
		if it.sep {
			lines = append(lines, strings.Repeat("─", w))
			continue
		}
		row := ui.Pad(" "+itemLabel(it), w)
		if i == mn.subItem {
			row = invert.Render(row)
		}
		lines = append(lines, row)
	}
	return m.theme.Box(strings.Join(lines, "\n"))
}

func (m *Model) saveSettings() {
	if err := m.cfg.Save(); err != nil {
		m.msg = "Cannot save settings: " + err.Error()
	}
}

func (m *Model) toggleWrap() {
	m.cfg.WordWrap = !m.cfg.WordWrap
	m.saveSettings()
	m.syncSize()
}

func (m *Model) toggleAutosave() {
	m.cfg.Autosave = !m.cfg.Autosave
	m.lastAuto = time.Now()
	m.saveSettings()
	if m.msg == "" {
		if m.cfg.Autosave {
			m.msg = fmt.Sprintf("Autosave ON (every %d s)", m.cfg.AutosaveInterval)
		} else {
			m.msg = "Autosave OFF"
		}
	}
}

// dispatch runs the action bound to key k, otherwise passes the key to the focused pane.
func (m *Model) dispatch(msg tea.KeyPressMsg, k string) tea.Cmd {
	if id := m.cfg.ActionFor(k); id != "" && (m.focus == FocusNavigator || !settings.NavOnly(id)) {
		return m.doAction(id)
	}
	if m.focus == FocusNavigator {
		m.navKey(msg)
	} else if m.hasScene() {
		return m.editorKey(msg)
	}
	return nil
}

func (m *Model) doAction(id string) tea.Cmd {
	switch id {
	case "help":
		m.overlay = ovHelp
	case "screenwriter":
		m.toggleScreenwriter()
	case "switch_pane":
		if m.screenwriter {
			break // the Navigator is hidden
		}
		if m.focus == FocusNavigator {
			m.focus = FocusEditor
		} else {
			m.focus = FocusNavigator
		}
	case "save":
		m.askSave()
	case "quit":
		return m.requestQuit()
	case "rename":
		m.renameItem()
	case "move_up":
		m.moveItem(-1)
	case "move_down":
		m.moveItem(1)
	case "add_scene":
		m.addScene()
	case "add_chapter":
		m.addChapter()
	case "indent":
		m.indentItem(false)
	case "outdent":
		m.indentItem(true)
	case "delete":
		m.deleteItem()
	}
	return nil
}
