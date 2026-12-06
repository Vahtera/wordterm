package project

import (
	"encoding/json"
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
