package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Vahtera/wordterm/internal/project"
	"github.com/Vahtera/wordterm/internal/settings"
	"github.com/Vahtera/wordterm/internal/storage"
)

func send(m Model, keys ...tea.KeyPressMsg) Model {
	for _, k := range keys {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	return m
}

var (
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
)

// Drive the real menus: File > Import > Markdown, then File > Export > ePub,
// then File > Import > ePub.
func TestImportExportThroughMenus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, out := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(src, "notes.md"), []byte("# Ideas\n## One\n### a\nhello there [1]\n"), 0o644)
	dir, err := project.Create(t.TempDir(), "Start", "", "")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(sess.Root)
	if err != nil {
		t.Fatal(err)
	}
	cfg := settings.Default()
	cfg.DefaultSavePath = out
	m := New(sess, p, cfg, "")
	m.importDir = src
	t.Cleanup(func() { m.Session().Close() })
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = next.(Model)

	// File: New, Open, Save, Save As, Project Info, Import, Export
	importMenu := []tea.KeyPressMsg{esc, down, down, down, down, down, enter}
	m = send(m, importMenu...)
	m = send(m, down, enter) // Markdown
	if m.browse == nil {
		t.Fatalf("no browser: %q", m.msg)
	}
	m = send(m, down, enter)                           // skip "..", choose notes.md
	m = send(m, tea.KeyPressMsg{Code: 'y', Text: "y"}) // strip references
	if m.prompt == nil || !strings.Contains(m.prompt.label, "1 scenes, 2 words") {
		t.Fatalf("name prompt: %+v %q", m.prompt, m.msg)
	}
	m = send(m, enter)
	if m.proj.Meta.Name != "Ideas" || !strings.Contains(m.msg, "Imported") {
		t.Fatalf("not opened: %q %q", m.proj.Meta.Name, m.msg)
	}

	m.exportEPUB()
	m = send(m, enter)
	if _, err := os.Stat(filepath.Join(out, "Ideas.epub")); err != nil {
		t.Fatalf("export: %v %q", err, m.msg)
	}

	m.importDir = out
	m = send(m, importMenu...)
	m = send(m, down, down, enter) // ePub
	for i, e := range m.browse.entries {
		if e.name == "Ideas.epub" {
			m.browse.idx = i
		}
	}
	m = send(m, enter)
	m = send(m, enter) // the name is taken: asked again
	if m.prompt == nil || !strings.Contains(m.prompt.label, "already exists") {
		t.Fatalf("expected a second question, got %+v %q", m.prompt, m.msg)
	}
	m = send(m, tea.KeyPressMsg{Code: '2', Text: "2"}, enter)
	if m.proj.Meta.Name != "Ideas2" {
		t.Fatalf("got %q %q", m.proj.Meta.Name, m.msg)
	}
}
