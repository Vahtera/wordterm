package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newProject(t *testing.T) (*Project, string) {
	t.Helper()
	dir, err := Create(t.TempDir(), "N", "a", "")
	must(t, err)
	p, err := Load(dir)
	must(t, err)
	return p, dir
}

func mustExist(t *testing.T, dir string, parts ...string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(append([]string{dir}, parts...)...)); err != nil {
		t.Fatal(err)
	}
}

// reload loads the project again: the metadata on disk must match the filesystem.
func reload(t *testing.T, dir string) *Project {
	t.Helper()
	q, err := Load(dir)
	must(t, err)
	return q
}

func TestFlatOperations(t *testing.T) {
	p, dir := newProject(t)
	_, err := p.AddScene("Chapter1", -1, "Scene2")
	must(t, err)
	_, err = p.AddChapter("", -1, "Chapter2")
	must(t, err)
	if _, err := p.AddScene("Chapter1", -1, "scene2"); err == nil {
		t.Fatal("case-insensitive duplicate accepted")
	}
	ref, err := p.Step(SceneRef{"Chapter1", "Scene2"}, 1) // last scene down -> first of the next chapter
	must(t, err)
	if ref != (SceneRef{"Chapter2", "Scene2"}) {
		t.Fatalf("got %+v", ref)
	}
	mustExist(t, dir, "Chapter2", "Scene2.txt")
	ref, err = p.Step(ref, -1) // first scene up -> last of the previous chapter
	must(t, err)
	if ref != (SceneRef{"Chapter1", "Scene2"}) {
		t.Fatalf("got %+v", ref)
	}
	if _, err := p.Step(SceneRef{"Chapter1", "Scene1"}, -1); !errors.Is(err, ErrNoMove) {
		t.Fatalf("nothing above the first scene of the first chapter: %v", err)
	}
	ref, err = p.Step(ref, 1)
	must(t, err)
	if _, err := p.Rename(SceneRef{Chapter: "Chapter2"}, "Part2"); err != nil {
		t.Fatal(err)
	}
	ref, err = p.Rename(SceneRef{"Part2", ref.Scene}, "Opening")
	must(t, err)
	mustExist(t, dir, "Part2", "Opening.txt")
	if p.Delete(SceneRef{Chapter: "Part2"}) == nil {
		t.Fatal("non-empty chapter was deleted")
	}
	must(t, p.Delete(ref))
	must(t, p.Delete(SceneRef{Chapter: "Part2"}))
	q := reload(t, dir)
	if len(q.Meta.Chapters) != 1 || len(q.Meta.Chapters[0].Kids) != 1 {
		t.Fatalf("unexpected structure: %+v", q.Meta.Chapters)
	}
}

func TestMoveWithNameClash(t *testing.T) {
	p, dir := newProject(t)
	_, err := p.AddChapter("", -1, "Chapter2")
	must(t, err)
	_, err = p.AddScene("Chapter2", -1, "Scene1")
	must(t, err)
	ref, err := p.Step(SceneRef{"Chapter1", "Scene1"}, 1) // Chapter2 already has a Scene1
	must(t, err)
	if ref != (SceneRef{"Chapter2", "Scene1_2"}) {
		t.Fatalf("got %+v", ref)
	}
	mustExist(t, dir, "Chapter2", "Scene1_2.txt")
	k := reload(t, dir).Meta.Kids("Chapter2")
	if len(k) != 2 || k[0].Name != "Scene1" || k[0].File != "Scene1_2" || k[1].File != "Scene1" {
		t.Fatalf("got %+v", k)
	}
}

func TestNestedChapters(t *testing.T) {
	p, dir := newProject(t)
	sub, err := p.AddChapter("Chapter1", -1, "Chapter1.1")
	must(t, err)
	if sub != "Chapter1/Chapter1.1" {
		t.Fatalf("path = %q", sub)
	}
	ref, err := p.AddScene(sub, -1, "SceneA")
	must(t, err)
	if ref != (SceneRef{"Chapter1/Chapter1.1", "SceneA"}) {
		t.Fatalf("ref = %+v", ref)
	}
	mustExist(t, dir, "Chapter1", "Chapter1.1", "SceneA.txt")
	_, err = p.AddChapter("", -1, "Chapter2")
	must(t, err)
	_, err = p.AddScene("Chapter2", -1, "SceneB")
	must(t, err)

	data, _ := os.ReadFile(p.MetaPath)
	if !strings.Contains(string(data), `"format_version": 2`) || !strings.Contains(string(data), `"children"`) {
		t.Fatalf("nested projects are written as version 2:\n%s", data)
	}
	q := reload(t, dir)
	if got := q.Meta.Kids("Chapter1/Chapter1.1"); len(got) != 1 || got[0].Name != "SceneA" {
		t.Fatalf("got %+v", got)
	}

	// Renaming a chapter moves everything below it; the saved last-opened scene follows.
	nr, err := p.Rename(SceneRef{Chapter: "Chapter1"}, "Part1")
	must(t, err)
	if nr.Chapter != "Part1" || p.Meta.LastOpened == nil || p.Meta.LastOpened.Chapter != "Part1" {
		t.Fatalf("nr=%+v last=%+v", nr, p.Meta.LastOpened)
	}
	mustExist(t, dir, "Part1", "Chapter1.1", "SceneA.txt")
	reload(t, dir)

	got, err := p.Indent(SceneRef{Chapter: "Chapter2"}) // becomes the last child of Part1
	must(t, err)
	if got.Chapter != "Part1/Chapter2" {
		t.Fatalf("got %+v", got)
	}
	mustExist(t, dir, "Part1", "Chapter2", "SceneB.txt")
	got, err = p.Outdent(got) // back to the top level, right after Part1
	must(t, err)
	if got.Chapter != "Chapter2" || p.Meta.Chapters[1].Name != "Chapter2" {
		t.Fatalf("got %+v, top level: %+v", got, p.Meta.Chapters)
	}
	if _, err := p.Outdent(SceneRef{Chapter: "Chapter2"}); !errors.Is(err, ErrNoMove) {
		t.Fatalf("a top-level chapter cannot be outdented: %v", err)
	}
	if _, err := p.Outdent(SceneRef{"Chapter2", "SceneB"}); !errors.Is(err, ErrNoMove) {
		t.Fatalf("a scene cannot leave its top-level chapter: %v", err)
	}
	got, err = p.Outdent(SceneRef{"Part1/Chapter1.1", "SceneA"}) // out of the sub-chapter, into Part1
	must(t, err)
	if got != (SceneRef{"Part1", "SceneA"}) {
		t.Fatalf("got %+v", got)
	}
	mustExist(t, dir, "Part1", "SceneA.txt")
	got, err = p.Indent(got) // the chapter just before it is Chapter1.1
	must(t, err)
	if got != (SceneRef{"Part1/Chapter1.1", "SceneA"}) {
		t.Fatalf("got %+v", got)
	}
	// Chapters and scenes mix: a chapter can step past a scene.
	if _, err := p.Step(SceneRef{Chapter: "Part1/Chapter1.1"}, -1); err != nil {
		t.Fatal(err)
	}
	if k := p.Meta.Kids("Part1"); !k[0].IsChapter || k[1].IsChapter {
		t.Fatalf("order after step: %+v", k)
	}

	// Delete: a chapter must be empty, bottom up.
	if p.Delete(SceneRef{Chapter: "Part1"}) == nil {
		t.Fatal("deleted a chapter that has contents")
	}
	must(t, p.Delete(SceneRef{"Part1/Chapter1.1", "SceneA"}))
	must(t, p.Delete(SceneRef{Chapter: "Part1/Chapter1.1"}))
	reload(t, dir)
}

func TestDepthLimitAndLoops(t *testing.T) {
	p, _ := newProject(t)
	path := "Chapter1"
	for i := 2; i <= MaxDepth; i++ {
		var err error
		path, err = p.AddChapter(path, -1, fmt.Sprintf("L%d", i))
		must(t, err)
	}
	if _, err := p.AddChapter(path, -1, "TooDeep"); err == nil {
		t.Fatal("nesting beyond MaxDepth was accepted")
	}
	if _, err := p.move(SceneRef{Chapter: "Chapter1"}, path, 0); err == nil {
		t.Fatal("a chapter was moved into its own subtree")
	}
}

func TestCountsWithNesting(t *testing.T) {
	p, dir := newProject(t)
	sub, _ := p.AddChapter("Chapter1", -1, "Sub")
	a, _ := p.AddScene(sub, -1, "SceneA")
	_, _ = p.AddChapter("", -1, "Chapter2")
	b, _ := p.AddScene("Chapter2", -1, "SceneB")
	write := func(r SceneRef, text string) { must(t, os.WriteFile(SceneFile(dir, r), []byte(text), 0o644)) }
	write(SceneRef{"Chapter1", "Scene1"}, "one two")
	write(a, "three four five")
	write(b, "six")
	if s, c, total, err := p.Counts(a); err != nil || s != 3 || c != 3 || total != 6 {
		t.Fatalf("sub-chapter scene: %d %d %d %v", s, c, total, err)
	}
	if s, c, total, err := p.Counts(SceneRef{"Chapter1", "Scene1"}); err != nil || s != 2 || c != 5 || total != 6 {
		t.Fatalf("chapter counts include sub-chapters: %d %d %d %v", s, c, total, err)
	}
}
