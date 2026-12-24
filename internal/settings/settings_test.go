package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	s := Default()
	seen := map[string]string{}
	for id, k := range s.Keys {
		if o, dup := seen[k]; dup {
			t.Fatalf("%s and %s share %q", id, o, k)
		}
		seen[k] = id
	}
	if s.Autosave || !s.WordWrap {
		t.Fatal("autosave must default to off and word wrap to on")
	}
}

func TestSetKeyRules(t *testing.T) {
	s := Default()
	for _, c := range []struct{ id, key string }{{"save", "ctrl+h"}, {"save", "esc"}, {"save", "a"}, {"add_scene", "up"}, {"save", "ctrl+c"}, {"quit", "ctrl+v"}, {"help", "shift+left"}} {
		if s.SetKey(c.id, c.key) == nil {
			t.Errorf("SetKey(%s,%s) should fail", c.id, c.key)
		}
	}
	if err := s.SetKey("save", "ctrl+k"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetKey("switch_pane", "tab"); err != nil {
		t.Fatalf("Tab is free for switching panes: %v", err)
	}
	if err := s.SetKey("add_scene", "="); err != nil {
		t.Fatalf("printable key for a navigator-only action should be allowed: %v", err)
	}
}

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"XDG_CONFIG_HOME", "APPDATA", "HOME"} {
		t.Setenv(k, dir)
	}
	s := Default()
	s.Autosave, s.NavigatorWidth = true, 20
	s.DefaultSavePath, s.AuthorName = "/tmp/books", "A. Writer"
	s.Theme = "ocean"
	if err := s.SetKey("save", "ctrl+w"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got, note := Load()
	if note != "" || !got.Autosave || got.NavigatorWidth != 20 || got.Keys["save"] != "ctrl+w" || got.Keys["help"] != "ctrl+h" ||
		got.DefaultSavePath != "/tmp/books" || got.AuthorName != "A. Writer" || got.Theme != "ocean" {
		t.Fatalf("note=%q got=%+v", note, got)
	}
}

func TestDefaultKeys(t *testing.T) {
	want := map[string]string{"save": "ctrl+s", "quit": "ctrl+q", "add_scene": "ctrl++", "add_chapter": "ctrl+shift++",
		"delete": "ctrl+-", "help": "ctrl+h", "move_up": "ctrl+up", "move_down": "ctrl+down", "rename": "ctrl+r",
		"screenwriter": "ctrl+0", "indent": "ctrl+right", "outdent": "ctrl+left", "switch_pane": "tab"}
	got := Default().Keys
	for id, k := range want {
		if got[id] != k {
			t.Errorf("%s = %q, want %q", id, got[id], k)
		}
	}
	if _, ok := got["reload"]; ok || len(got) != len(want) {
		t.Errorf("unexpected actions: %v", got)
	}
}

// A config written by an older version keeps its stored bindings. The loader
// cannot distinguish an old default from a deliberate custom choice. The legacy
// "add" action becomes "add_scene", and removed actions are dropped.
func TestOldConfigIsMigrated(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"XDG_CONFIG_HOME", "APPDATA", "HOME"} {
		t.Setenv(k, dir)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	old := "[keys]\nhelp = \"f1\"\nsave = \"ctrl+k\"\nadd = \"ctrl+n\"\ndelete = \"-\"\nreload = \"f9\"\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	got, note := Load()
	if note != "" || got.Keys["help"] != "f1" || got.Keys["save"] != "ctrl+k" ||
		got.Keys["add_scene"] != "ctrl+n" || got.Keys["delete"] != "-" {
		t.Fatalf("note=%q keys=%v", note, got.Keys)
	}
}

func TestUserKeybindingsArePreserved(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"XDG_CONFIG_HOME", "APPDATA", "HOME"} {
		t.Setenv(k, dir)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	config := `[keys]
add_chapter = "ctrl+mul"
add_scene = "ctrl+plus"
delete = "ctrl+minus"
help = "f1"
indent = "ctrl+right"
move_down = "ctrl+down"
move_up = "ctrl+up"
outdent = "ctrl+left"
quit = "ctrl+q"
rename = "f2"
save = "ctrl+s"
screenwriter = "f11"
switch_pane = "tab"
`
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	got, note := Load()
	if note != "" {
		t.Fatalf("unexpected load note: %s", note)
	}
	want := map[string]string{
		"add_chapter": "ctrl+mul", "add_scene": "ctrl+plus", "delete": "ctrl+minus",
		"help": "f1", "indent": "ctrl+right", "move_down": "ctrl+down",
		"move_up": "ctrl+up", "outdent": "ctrl+left", "quit": "ctrl+q",
		"rename": "f2", "save": "ctrl+s", "screenwriter": "f11", "switch_pane": "tab",
	}
	for id, key := range want {
		if got.Keys[id] != key {
			t.Errorf("%s = %q, want %q", id, got.Keys[id], key)
		}
	}
}
