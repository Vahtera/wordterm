// Package app holds top-level application state and the Bubble Tea model.
package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Vahtera/wordterm/internal/editor"
	"github.com/Vahtera/wordterm/internal/navigator"
	"github.com/Vahtera/wordterm/internal/project"
	"github.com/Vahtera/wordterm/internal/settings"
	"github.com/Vahtera/wordterm/internal/storage"
	"github.com/Vahtera/wordterm/internal/themes"
	"github.com/Vahtera/wordterm/internal/ui"
)

type Focus int

const (
	FocusNavigator Focus = iota
	FocusEditor
)

type flushMsg struct{}

func tick() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return flushMsg{} })
}

// Model reads and writes project data only in the working copy (sess.Root).
type Model struct {
	width, height int
	focus         Focus

	sess *storage.Session
	proj *project.Project
	cur  project.SceneRef
	ed   *editor.Editor
	// word counts of the working copy on disk: scene, chapter, project
	ws, wc, wp int
	msg        string
	quitArmed  bool
	discard    bool // user chose to discard unsaved changes on quit

	nav    *navigator.Navigator
	prompt *prompt

	cfg      settings.Settings
	lastAuto time.Time
	menu     *menuState
	overlay  overlayKind
	adjust   adjustKind
	rebind   *rebindState

	welcome bool // built-in read-only help project (no project was given)

	theme        ui.Theme // colors; the zero value = terminal colors
	themeSel     *themeState
	helpTop      int          // first visible line of the help overlay
	clip         string       // Wordterm's own clipboard (Ctrl+C / Ctrl+X / Ctrl+V)
	browse       *browseState // File > Open Project... and File > Import browser
	importDir    string       // folder the last import came from
	report       []string     // notes shown after an import
	screenwriter bool
	prevFocus    Focus
	autoPaused   bool // autosave stopped because the original changed outside Wordterm
}

type overlayKind int

const (
	ovNone overlayKind = iota
	ovHelp
	ovAbout
	ovReport
)

type adjustKind int

const (
	adjNone adjustKind = iota
	adjNav
	adjWrite
)

// prompt is a one-line question shown in the status bar: either free text
// (text=true, done gets the entered text) or a single key from keys.
type prompt struct {
	label    string
	text     bool
	optional bool // text prompt that accepts an empty answer
	keys     string
	input    []rune
	done     func(m *Model, answer string) tea.Cmd
}

// Discarded reports whether the user chose to discard unsaved changes when quitting.
func (m Model) Discarded() bool { return m.discard }

// Session returns the current working-copy session (it changes on New Project).
func (m Model) Session() *storage.Session { return m.sess }

func New(sess *storage.Session, proj *project.Project, cfg settings.Settings, note string) Model {
	m := Model{sess: sess, proj: proj, ed: editor.New(""), nav: navigator.New(), cfg: cfg, msg: note, lastAuto: time.Now()}
	var tnote string
	m.theme, tnote = themes.Resolve(cfg)
	if m.msg == "" {
		m.msg = tnote
	}
	m.openLast()
	return m
}

func (m *Model) hasScene() bool { return m.cur != (project.SceneRef{}) }

// openLast opens the last opened scene, falling back to the first scene.
func (m *Model) openLast() {
	ref, ok := m.proj.Meta.Resolve()
	if !ok {
		m.cur, m.ed = project.SceneRef{}, editor.New("")
		m.refreshCounts()
		return
	}
	m.openScene(ref)
}

// openScene records the scene as last opened (in memory only; it reaches
// disk on Save, so merely browsing never makes the project "changed").
func (m *Model) openScene(ref project.SceneRef) {
	if m.flush() != nil { // never drop edits of the scene we are leaving
		return
	}
	txt, err := m.proj.ReadScene(ref)
	if err != nil {
		m.msg = "Error: " + err.Error()
		return
	}
	m.cur, m.ed = ref, editor.New(txt)
	if m.welcome {
		m.ed = editor.New(m.helpText())
	}
	r := ref
	m.proj.Meta.LastOpened = &r
	m.nav.Expand(ref.Chapter)
	m.nav.Select(navigator.Item{Kind: navigator.Scene, Chapter: ref.Chapter, Scene: ref.Scene})
	m.syncSize()
	m.refreshCounts()
}

// tooSmall: Screenwriter Mode needs far less room than the two-pane layout.
func (m Model) tooSmall() bool {
	if m.screenwriter {
		return m.width < ui.MinEditorWidth || m.height < 3
	}
	return !m.layout().OK
}

// swWidth is the writing column in Screenwriter Mode: the same column as in the
// normal layout (Write Size, never wider than the editor), limited to the terminal.
func (m Model) swWidth() int {
	w := m.width
	if l := m.layout(); l.OK {
		w = m.writeW(l)
	}
	return max(min(w, m.width), 1)
}

func (m *Model) syncSize() {
	if m.screenwriter {
		m.ed.SetWrap(m.cfg.WordWrap)
		m.ed.SetSize(m.swWidth(), max(m.height, 1))
		return
	}
	if l := m.layout(); l.OK {
		m.ed.SetWrap(m.cfg.WordWrap)
		m.ed.SetSize(m.writeW(l), l.PaneH-1) // 1 header row
	}
}

func (m *Model) refreshCounts() {
	var err error
	m.ws, m.wc, m.wp, err = m.proj.Counts(m.cur)
	if err != nil {
		m.msg = "Error: " + err.Error()
	}
}

// flush writes the open scene from the editor into the working copy.
func (m *Model) flush() error {
	if !m.hasScene() || !m.ed.Dirty() {
		return nil
	}
	err := storage.WriteFileAtomic(m.proj.SceneFilePath(m.cur), []byte(m.ed.Text()), 0o644)
	if err != nil {
		m.msg = "Cannot write working copy: " + err.Error()
		return err
	}
	m.ed.ClearDirty()
	m.refreshCounts()
	return nil
}

func (m *Model) save() { m.saveWith(true) }

// saveWith saves the working copy to the original. If the original changed
// outside Wordterm it asks before overwriting (interactive) or, for autosave,
// pauses autosave instead of interrupting the writer with a question.
func (m *Model) saveWith(interactive bool) {
	if m.flush() != nil {
		return
	}
	if err := m.proj.WriteMeta(); err != nil { // working copy
		m.msg = "Save failed: " + err.Error()
		return
	}
	err := m.sess.Save() // working copy -> original
	switch {
	case errors.Is(err, storage.ErrOriginalChanged):
		if !interactive {
			m.autoPaused = true
			m.msg = "Autosave paused: the project changed outside Wordterm (save manually)"
			return
		}
		m.ask("The project changed outside Wordterm (or was recovered). Overwrite it? (y/n)", "yn",
			func(m *Model, a string) tea.Cmd {
				if a == "y" {
					if err := m.sess.ForceSave(); err != nil {
						return m.fail(err)
					}
					m.autoPaused = false
					m.msg = "Saved"
				}
				return nil
			})
	case err != nil:
		m.msg = "Save failed (working copy kept): " + err.Error()
	default:
		m.autoPaused = false
		m.msg = "Saved"
	}
}

func (m *Model) ask(label, keys string, done func(*Model, string) tea.Cmd) {
	m.prompt = &prompt{label: label, keys: keys, done: done}
}

func (m *Model) askText(label, initial string, done func(*Model, string) tea.Cmd) {
	m.prompt = &prompt{label: label, text: true, input: []rune(initial), done: done}
}

// requestQuit quits at once when nothing is unsaved, otherwise asks.
func (m *Model) requestQuit() tea.Cmd {
	m.prompt, m.menu, m.overlay, m.adjust, m.rebind, m.browse = nil, nil, ovNone, adjNone, nil, nil
	if m.flush() != nil && !m.quitArmed {
		m.quitArmed = true
		m.msg = "Cannot write working copy; quit again to exit anyway"
		return nil
	}
	if has, err := m.sess.HasChanges(); err != nil || !has {
		return tea.Quit
	}
	m.ask("Unsaved changes: [S]ave, [D]iscard, [C]ancel", "sdc", func(m *Model, a string) tea.Cmd {
		switch a {
		case "s":
			if m.save(); m.msg == "Saved" {
				return tea.Quit
			}
		case "d":
			m.discard = true
			return tea.Quit
		}
		return nil
	})
	return nil
}

func (m *Model) promptKey(msg tea.KeyPressMsg) tea.Cmd {
	p, k := m.prompt, msg.String()
	if k == "esc" {
		m.prompt = nil
		return nil
	}
	if !p.text {
		if a := strings.ToLower(k); len(a) == 1 && strings.Contains(p.keys, a) {
			m.prompt = nil
			return p.done(m, a)
		}
		return nil
	}
	switch k {
	case "enter":
		text := strings.TrimSpace(string(p.input))
		m.prompt = nil
		if text == "" && !p.optional {
			return nil
		}
		return p.done(m, text)
	case "backspace":
		if len(p.input) > 0 {
			p.input = p.input[:len(p.input)-1]
		}
	default:
		if t := msg.Key().Text; t != "" && (k == t || t == " ") {
			p.input = append(p.input, []rune(t)...)
		}
	}
	return nil
}

func (m Model) Init() tea.Cmd { return tick() }

func (m Model) layout() ui.Layout { return ui.Compute(m.width, m.height, m.cfg.NavigatorWidth) }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.syncSize()
	case flushMsg:
		m.flush()
		m.autosave()
		return m, tick()
	case tea.PasteMsg:
		if m.focus == FocusEditor && m.hasScene() {
			if m.welcome {
				m.offerNewProject()
			} else {
				m.ed.Insert(fmt.Sprint(msg))
			}
		}
	case tea.KeyPressMsg:
		if m.tooSmall() {
			m.flush()
			return m, tea.Quit // any key quits from the too-small screen
		}
		m.msg = ""
		k := keyName(msg)
		switch {
		case m.rebind != nil:
			m.rebindKey(k)
		case m.themeSel != nil:
			m.themeKey(k)
		case m.browse != nil:
			return m, m.browseKey(k)
		case m.overlay != ovNone:
			switch k {
			case "esc", "q":
				m.overlay, m.helpTop = ovNone, 0
			case "up":
				m.helpTop = max(m.helpTop-1, 0)
			case "down":
				m.helpTop = min(m.helpTop+1, max(m.overlayLen()-m.helpVisible(), 0))
			}
		case m.adjust != adjNone:
			m.adjustKey(k)
		case m.menu != nil:
			return m, m.menuKey(k)
		case m.prompt != nil:
			return m, m.promptKey(msg)
		case k == "esc": // fixed: always opens the main menu
			m.menu = &menuState{}
		default:
			return m, m.dispatch(msg, k)
		}
	}
	return m, nil
}

func (m *Model) editorKey(msg tea.KeyPressMsg) tea.Cmd {
	ed, k := m.ed, msg.String()
	if m.welcome && isEditKey(msg, k) {
		m.offerNewProject()
		return nil
	}
	switch k {
	case "left":
		ed.Left()
	case "right":
		ed.Right()
	case "up":
		ed.Up()
	case "down":
		ed.Down()
	case "home":
		ed.Home()
	case "end":
		ed.End()
	case "pgup":
		ed.PageUp()
	case "pgdown":
		ed.PageDown()
	case "shift+left":
		ed.SelectLeft()
	case "shift+right":
		ed.SelectRight()
	case "shift+up":
		ed.SelectUp()
	case "shift+down":
		ed.SelectDown()
	case "shift+home":
		ed.SelectHome()
	case "shift+end":
		ed.SelectEnd()
	case "shift+pgup":
		ed.SelectPageUp()
	case "shift+pgdown":
		ed.SelectPageDown()
	case "ctrl+left":
		ed.WordLeft()
	case "ctrl+right":
		ed.WordRight()
	case "ctrl+shift+left":
		ed.SelectWordLeft()
	case "ctrl+shift+right":
		ed.SelectWordRight()
	case "ctrl+a":
		ed.SelectAll()
	case "ctrl+c":
		if t := ed.Copy(); t != "" {
			m.clip, m.msg = t, "Copied"
			return clipboardCmd(t)
		}
		m.msg = "Nothing selected"
	case "ctrl+x":
		if t := ed.Cut(); t != "" {
			m.clip, m.msg = t, "Cut"
			return clipboardCmd(t)
		}
		m.msg = "Nothing selected"
	case "ctrl+v":
		if m.clip == "" {
			m.msg = "Nothing to paste here (use your terminal's paste key for text from other programs)"
			return nil
		}
		ed.Insert(m.clip)
	case "enter":
		ed.Insert("\n")
	case "backspace":
		ed.Backspace()
	case "delete":
		ed.Delete()
	case "ctrl+z":
		ed.Undo()
	case "ctrl+y":
		ed.Redo()
	default:
		// Printable input: Text is set and matches the key string (alt/ctrl combos don't).
		if t := msg.Key().Text; t != "" && (k == t || t == " ") {
			ed.Insert(t)
		}
	}
	return nil
}

func (m *Model) navKey(msg tea.KeyPressMsg) {
	k, meta := msg.String(), &m.proj.Meta
	switch {
	case k == "up":
		m.nav.Up(meta)
	case k == "down":
		m.nav.Down(meta)
	case k == "left":
		m.nav.Left(meta)
	case k == "right":
		m.nav.Right(meta)
	case k == "enter":
		it := m.nav.Selected(meta)
		switch it.Kind {
		case navigator.Scene:
			if ref := (project.SceneRef{Chapter: it.Chapter, Scene: it.Scene}); ref != m.cur {
				m.openScene(ref)
			}
		case navigator.Chapter:
			m.nav.Toggle(it.Chapter)
		}
	}
}

func (m *Model) fail(err error) tea.Cmd {
	m.msg = "Error: " + err.Error()
	return nil
}

// afterMove keeps the open scene and the navigator pointing at an item that was
// renamed or moved (old and nw name the same item; a chapter when Scene is empty).
func (m *Model) afterMove(old, nw project.SceneRef) {
	if old.Scene == "" { // a chapter: everything inside it follows
		m.cur.Chapter = project.Rebase(m.cur.Chapter, old.Chapter, nw.Chapter)
		m.nav.RenamePath(old.Chapter, nw.Chapter)
		m.nav.Expand(project.ParentPath(nw.Chapter))
		m.nav.Select(navigator.Item{Kind: navigator.Chapter, Chapter: nw.Chapter})
	} else {
		if m.cur == old {
			m.cur = nw
		}
		m.nav.Expand(nw.Chapter)
		m.nav.Select(navigator.Item{Kind: navigator.Scene, Chapter: nw.Chapter, Scene: nw.Scene})
	}
	m.refreshCounts()
}

// addScene adds a scene inside the selected chapter (at its end), or right after the selected scene.
func (m *Model) addScene() {
	if m.readOnly() {
		return
	}
	meta := &m.proj.Meta
	it := m.nav.Selected(meta)
	if it.Kind == navigator.Root {
		m.msg = "Select a chapter first (a scene must be inside a chapter)"
		return
	}
	ch, at := it.Chapter, -1
	if it.Kind == navigator.Scene {
		_, idx := meta.IndexOf(project.SceneRef{Chapter: it.Chapter, Scene: it.Scene})
		at = idx + 1
	}
	m.askText("New scene name:", "", func(m *Model, name string) tea.Cmd {
		ref, err := m.proj.AddScene(ch, at, name)
		if err != nil {
			return m.fail(err)
		}
		m.nav.Expand(ch)
		m.nav.Select(navigator.Item{Kind: navigator.Scene, Chapter: ch, Scene: ref.Scene})
		if !m.hasScene() {
			m.openScene(ref)
		}
		m.refreshCounts()
		return nil
	})
}

// addChapter adds a chapter beside the selected item: a new top-level chapter on
// the project row, otherwise right after the selected chapter or scene in the same
// parent. Use indent to nest it.
func (m *Model) addChapter() {
	if m.readOnly() {
		return
	}
	meta := &m.proj.Meta
	it := m.nav.Selected(meta)
	parent, at := "", -1
	switch it.Kind {
	case navigator.Chapter:
		var idx int
		parent, idx = meta.IndexOf(project.SceneRef{Chapter: it.Chapter})
		at = idx + 1
	case navigator.Scene:
		_, idx := meta.IndexOf(project.SceneRef{Chapter: it.Chapter, Scene: it.Scene})
		parent, at = it.Chapter, idx+1
	}
	m.askText("New chapter name:", "", func(m *Model, name string) tea.Cmd {
		path, err := m.proj.AddChapter(parent, at, name)
		if err != nil {
			return m.fail(err)
		}
		m.nav.Expand(parent)
		m.nav.Select(navigator.Item{Kind: navigator.Chapter, Chapter: path})
		return nil
	})
}

func (m *Model) deleteItem() {
	if m.readOnly() {
		return
	}
	meta := &m.proj.Meta
	it := m.nav.Selected(meta)
	ref := project.SceneRef{Chapter: it.Chapter, Scene: it.Scene}
	switch it.Kind {
	case navigator.Root:
		m.msg = "The project cannot be deleted"
	case navigator.Chapter:
		if len(meta.Kids(it.Chapter)) > 0 {
			m.msg = "Chapter is not empty: delete its contents first"
			return
		}
		m.ask(fmt.Sprintf("Delete chapter '%s'? (y/n)", project.BaseName(it.Chapter)), "yn", func(m *Model, a string) tea.Cmd {
			if a == "y" {
				if err := m.proj.Delete(ref); err != nil {
					return m.fail(err)
				}
				m.refreshCounts()
			}
			return nil
		})
	case navigator.Scene:
		m.ask(fmt.Sprintf("Delete scene '%s'? (y/n)", meta.SceneName(it.Chapter, it.Scene)), "yn", func(m *Model, a string) tea.Cmd {
			if a != "y" {
				return nil
			}
			if err := m.proj.Delete(ref); err != nil {
				return m.fail(err)
			}
			if m.cur == ref {
				m.cur = project.SceneRef{}
				m.ed = editor.New("")
				m.openLast()
			}
			m.refreshCounts()
			return nil
		})
	}
}

func (m *Model) renameItem() {
	if m.readOnly() {
		return
	}
	meta := &m.proj.Meta
	it := m.nav.Selected(meta)
	ref := project.SceneRef{Chapter: it.Chapter, Scene: it.Scene}
	switch it.Kind {
	case navigator.Root:
		m.askText("Project name:", meta.Name, func(m *Model, name string) tea.Cmd {
			if err := m.proj.RenameProject(name); err != nil {
				return m.fail(err)
			}
			return nil
		})
	case navigator.Chapter:
		m.askText("Rename chapter:", project.BaseName(it.Chapter), func(m *Model, name string) tea.Cmd {
			return m.renameTo(ref, name)
		})
	case navigator.Scene:
		m.askText("Rename scene:", meta.SceneName(it.Chapter, it.Scene), func(m *Model, name string) tea.Cmd {
			return m.renameTo(ref, name)
		})
	}
}

func (m *Model) renameTo(ref project.SceneRef, name string) tea.Cmd {
	if m.flush() != nil {
		return nil
	}
	nw, err := m.proj.Rename(ref, name)
	if err != nil {
		return m.fail(err)
	}
	m.afterMove(ref, nw)
	return nil
}

// relocate applies a move operation to the selected item and follows it.
func (m *Model) relocate(op func(*project.Project, project.SceneRef) (project.SceneRef, error)) {
	if m.readOnly() {
		return
	}
	it := m.nav.Selected(&m.proj.Meta)
	if it.Kind == navigator.Root || m.flush() != nil { // files move: save the open scene first
		return
	}
	ref := project.SceneRef{Chapter: it.Chapter, Scene: it.Scene}
	nw, err := op(m.proj, ref)
	switch {
	case errors.Is(err, project.ErrNoMove):
		m.msg = "Cannot move further"
	case err != nil:
		m.fail(err)
	default:
		m.afterMove(ref, nw)
	}
}

// moveItem implements move up (d = -1) and move down (d = +1).
func (m *Model) moveItem(d int) {
	m.relocate(func(p *project.Project, ref project.SceneRef) (project.SceneRef, error) { return p.Step(ref, d) })
}

// indentItem nests the selected item into the chapter above it; with out set it
// moves the item out of its chapter instead.
func (m *Model) indentItem(out bool) {
	m.relocate(func(p *project.Project, ref project.SceneRef) (project.SceneRef, error) {
		if out {
			return p.Outdent(ref)
		}
		return p.Indent(ref)
	})
}

// promptText is the status-bar text of the open prompt.
func (m Model) promptText() string {
	if m.prompt.text {
		return m.prompt.label + " " + string(m.prompt.input) + "█  (Enter accept, Esc cancel)"
	}
	return m.prompt.label
}

// screenwriterView draws only the writing column: the cursor row is vertically
// centred, the column horizontally centred, and nothing else is shown except a
// one-line notice (prompt or message) on the bottom row when there is one.
func (m Model) screenwriterView() string {
	cw := m.swWidth()
	margin := strings.Repeat(" ", max((m.width-cw)/2, 0))
	var rows []string
	if m.hasScene() {
		rows = m.ed.Centered(true)
	}
	lines := make([]string, m.height)
	for i := range lines {
		row := ""
		if i < len(rows) {
			row = rows[i]
		}
		lines[i] = m.theme.EditorPaint(ui.Pad(margin+ui.Pad(row, cw), m.width))
	}
	notice := ""
	switch {
	case m.adjust != adjNone:
		notice = m.adjustHint(m.layout())
	case m.prompt != nil:
		notice = m.promptText()
	case m.msg != "" && m.msg != "Autosaved":
		notice = m.msg
	}
	if notice != "" {
		lines[m.height-1] = m.theme.OverlayPaint(invert.Render(ui.Pad(" "+notice, m.width)))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) toggleScreenwriter() {
	m.screenwriter = !m.screenwriter
	if m.screenwriter {
		m.prevFocus, m.focus = m.focus, FocusEditor
	} else {
		m.focus = m.prevFocus
	}
	m.syncSize()
}

// applyOverlays draws the menu and dialogs on top of the screen.
func (m Model) applyOverlays(s string) string {
	center := func(box string) string {
		x, y := max((m.width-lipgloss.Width(box))/2, 0), max((m.height-lipgloss.Height(box))/2, 0)
		return ui.Overlay(s, box, x, y)
	}
	switch {
	case m.themeSel != nil:
		return center(m.themeBox())
	case m.browse != nil:
		return center(m.browseBox())
	case m.rebind != nil:
		return center(m.rebindBox())
	case m.overlay == ovHelp:
		return center(m.helpBox())
	case m.overlay == ovAbout:
		return center(m.aboutBox())
	case m.overlay == ovReport:
		return center(m.reportBox())
	case m.menu != nil:
		mainBox := m.menuBox()
		s = ui.Overlay(s, mainBox, 0, 0)
		if m.menu.subOpen {
			subX := lipgloss.Width(mainBox)
			subY := 1 + m.menu.item // header row + selected item
			s = ui.Overlay(s, m.subMenuBox(), subX, subY)
		}
		return s
	}
	return s
}

func (m Model) View() tea.View {
	var s string
	switch l := m.layout(); {
	case m.width == 0:
		s = ""
	case m.tooSmall():
		s = ui.TooSmall(m.width, m.height)
	case m.screenwriter:
		s = m.applyOverlays(m.screenwriterView())
	default:
		var rows []string
		live := 0
		if m.hasScene() {
			for _, r := range m.ed.Lines(m.focus == FocusEditor) {
				rows = append(rows, " "+r)
			}
			live = m.ed.WordCount()
		}
		nav := ui.PaneContent{Header: "Navigator", Focused: m.focus == FocusNavigator,
			Lines: m.nav.Lines(&m.proj.Meta, m.cur, l.NavW, l.PaneH-1)}
		title, header := "Wordterm", "Editor"
		if m.welcome {
			title, header = "Wordterm - help (read-only)", "Editor (read-only)"
		}
		edit := ui.PaneContent{Header: header, Lines: rows, Focused: m.focus == FocusEditor}
		status := fmt.Sprintf("Words: Scene: %d | Chapter: %d | Project: %d | Autosave: %s",
			live, m.wc-m.ws+live, m.wp-m.ws+live, onOff(m.cfg.Autosave))
		switch {
		case m.adjust != adjNone:
			status = m.adjustHint(l)
		case m.prompt != nil:
			status = m.promptText()
		case m.msg != "":
			status += " | " + m.msg
		}
		s = m.applyOverlays(ui.Frame(l, m.theme, title, nav, edit, status))
	}
	v := tea.NewView(s)
	v.AltScreen = true
	return v
}
