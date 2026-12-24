package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateName(t *testing.T) {
	bad := []string{"", " a", "a ", ".", "..", "a/b", `a\b`, "a:b", "con", "NUL.txt", "x.", "a*b"}
	for _, n := range bad {
		if ValidateName(n) == nil {
			t.Errorf("%q should be invalid", n)
		}
	}
	for _, n := range []string{"Chapter 1", "Kappale ääkköset", "章 1", "a.b"} {
		if err := ValidateName(n); err != nil {
			t.Errorf("%q should be valid: %v", n, err)
		}
	}
}

func TestCreateLoadResolve(t *testing.T) {
	parent := t.TempDir()
	dir, err := Create(parent, "Novel", "Me", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ref, ok := p.Meta.Resolve(); !ok || ref.Scene != "Scene1" {
		t.Fatalf("resolve = %v %v", ref, ok)
	}
	p.Meta.LastOpened = &SceneRef{"Gone", "Gone"}
	if ref, ok := p.Meta.Resolve(); !ok || ref.Chapter != "Chapter1" {
		t.Fatal("fallback to first scene failed")
	}
	if _, err := Create(parent, "Novel", "Me", ""); err == nil {
		t.Fatal("Create must refuse to overwrite an existing project")
	}
}

func TestCountWords(t *testing.T) {
	if n := CountWords("héllo wörld  日本\t語\n x"); n != 5 {
		t.Fatalf("got %d, want 5", n)
	}
}

func TestJSONLayouts(t *testing.T) {
	// the version 1 layout older builds wrote still loads
	legacy := `{"format_version":1,"name":"N","author":"","author_info":"","chapters":[{"name":"C","scenes":["a",{"name":"b","file":"b_2"}]}]}`
	var m Meta
	if err := json.Unmarshal([]byte(legacy), &m); err != nil {
		t.Fatal(err)
	}
	k := m.Chapters[0].Kids
	if len(k) != 2 || k[0].IsChapter || k[0].Name != "a" || k[0].File != "a" || k[1].Name != "b" || k[1].File != "b_2" {
		t.Fatalf("legacy chapter: %+v", k)
	}
	// without nesting it is written in the old layout, so older builds can still read it
	out, _ := json.Marshal(m)
	if !strings.Contains(string(out), `"format_version":1`) || !strings.Contains(string(out), `"scenes"`) || strings.Contains(string(out), `"children"`) {
		t.Fatalf("flat project: %s", out)
	}
	// nesting switches to version 2
	m.Chapters[0].Kids = append(m.Chapters[0].Kids, NewChapter("Sub", NewScene("x")))
	out, _ = json.Marshal(m)
	if !strings.Contains(string(out), `"format_version":2`) || !strings.Contains(string(out), `"children"`) {
		t.Fatalf("nested project: %s", out)
	}
	var back Meta
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if k := back.Chapters[0].Kids; len(k) != 3 || !k[2].IsChapter || len(k[2].Kids) != 1 {
		t.Fatalf("round trip: %+v", k)
	}
	back.Version = FormatVersion + 1
	if back.Validate() == nil {
		t.Fatal("a newer format version must be refused")
	}
}

func TestVersion3ChapterDirectoryNames(t *testing.T) {
	root := t.TempDir()
	// The logical/display names contain characters forbidden in folder names.
	if err := os.MkdirAll(filepath.Join(root, "Why Because reasons", "Sub part 2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Why Because reasons", "Intro.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Why Because reasons", "Sub part 2", "Deep.txt"), []byte("world"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta := `{
	  "format_version": 3,
	  "name": "Novel",
	  "author": "A",
	  "author_info": "",
	  "chapters": [
	    {"name": "Why? Because: reasons", "dir": "Why Because reasons", "children": [
	      "Intro",
	      {"name": "Sub: part 2?", "dir": "Sub part 2", "children": ["Deep"]}
	    ]}
	  ]
	}`
	if err := os.WriteFile(filepath.Join(root, "Novel.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := p.SceneFilePath(SceneRef{"Why? Because: reasons", "Intro"}), filepath.Join(root, "Why Because reasons", "Intro.txt"); got != want {
		t.Fatalf("scene path = %q, want %q", got, want)
	}
	if got, err := p.ReadScene(SceneRef{"Why? Because: reasons/Sub: part 2?", "Deep"}); err != nil || got != "world" {
		t.Fatalf("read nested scene = %q, %v", got, err)
	}

	// Saving preserves the v3 folder overrides and does not rewrite scene files.
	if err := p.WriteMeta(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "Novel.json"))
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip Meta
	if err := json.Unmarshal(data, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Version != 3 || roundTrip.Chapters[0].Dir != "Why Because reasons" ||
		roundTrip.Chapters[0].Kids[1].Dir != "Sub part 2" {
		t.Fatalf("v3 round trip lost folder overrides: %+v", roundTrip.Chapters)
	}
}

func TestCreateRenameAndMoveChaptersWithUnsafeDisplayNames(t *testing.T) {
	p, root := newProject(t)

	// A new chapter can display '?' while using a portable folder name.
	chapter, err := p.AddChapter("", -1, "Intermission II  — ???")
	must(t, err)
	wantFolder := filepath.Join(root, "Intermission II —")
	mustExist(t, wantFolder)
	if p.Meta.Chapters[1].Name != "Intermission II  — ???" || p.Meta.Chapters[1].Dir != "Intermission II —" {
		t.Fatalf("unexpected chapter node: %+v", p.Meta.Chapters[1])
	}
	if err := p.WriteMeta(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p.MetaPath)
	must(t, err)
	if !strings.Contains(string(data), `"format_version": 3`) || !strings.Contains(string(data), `"dir": "Intermission II —"`) {
		t.Fatalf("v3 metadata not written: %s", data)
	}
	if _, err := p.AddScene(chapter, -1, "Scene"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Rename(SceneRef{Chapter: chapter}, `"sudo apt update"`); err != nil {
		t.Fatal(err)
	}
	if got := p.Meta.Chapters[1].Dir; got != "sudo apt update" {
		t.Fatalf("renamed folder override = %q", got)
	}
	mustExist(t, root, "sudo apt update")
	reload(t, root)

	// Moving a chapter preserves its display name while resolving a safe folder
	// name under the new parent.
	parent, err := p.AddChapter("", -1, "Parent")
	must(t, err)
	moved, err := p.move(SceneRef{Chapter: `"sudo apt update"`}, parent, 0)
	must(t, err)
	if moved.Chapter != parent+`/`+`"sudo apt update"` {
		t.Fatalf("moved chapter ref = %q", moved.Chapter)
	}
	mustExist(t, root, "Parent", "sudo apt update", "Scene.txt")
	reload(t, root)
}
