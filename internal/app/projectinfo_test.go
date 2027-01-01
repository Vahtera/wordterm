package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Vahtera/wordterm/internal/project"
	"github.com/Vahtera/wordterm/internal/settings"
	"github.com/Vahtera/wordterm/internal/storage"
)

// Project Info updates both fields, survives a save, and Esc changes nothing.
func TestProjectInfo(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, err := project.Create(t.TempDir(), "Book", "", "")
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
	m := New(sess, p, settings.Default(), "")
	t.Cleanup(func() { m.Session().Close() })
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = next.(Model)

	typed := tea.KeyPressMsg{Code: 'A', Text: "A"}
	m.projectInfo()
	m = send(m, typed, enter, esc)
	if m.proj.Meta.Author != "" {
		t.Fatalf("Esc must cancel, got %q", m.proj.Meta.Author)
	}
	m.projectInfo()
	m = send(m, typed, enter, typed, enter)
	m.save()
	got, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta.Author != "A" || got.Meta.AuthorInfo != "A" {
		t.Fatalf("got author %q, info %q (%s)", got.Meta.Author, got.Meta.AuthorInfo, m.msg)
	}
}
