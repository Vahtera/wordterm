package navigator

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/Vahtera/wordterm/internal/project"
)

// A (a1, A1 (x)), B (b1)
func tree() *project.Meta {
	return &project.Meta{Name: "P", Chapters: []project.Node{
		project.NewChapter("A", project.NewScene("a1"), project.NewChapter("A1", project.NewScene("x"))),
		project.NewChapter("B", project.NewScene("b1")),
	}}
}

func TestNestedKeyboardTree(t *testing.T) {
	m, n := tree(), New()
	if got := len(n.rows(m)); got != 7 { // P, A, a1, A1, x, B, b1
		t.Fatalf("rows = %d", got)
	}
	n.Down(m) // A
	n.Left(m) // collapse A
	if got := len(n.rows(m)); got != 4 {
		t.Fatalf("collapsed rows = %d", got)
	}
	n.Right(m) // expand
	n.Right(m) // first child
	if n.sel != (Item{Scene, "A", "a1"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Down(m) // sub-chapter A/A1
	if n.sel != (Item{Kind: Chapter, Chapter: "A/A1"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Right(m) // first child of the sub-chapter
	if n.sel != (Item{Scene, "A/A1", "x"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Left(m) // up to the sub-chapter
	n.Left(m) // collapse it
	n.Left(m) // collapsed: up to A
	if n.sel != (Item{Kind: Chapter, Chapter: "A"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Left(m) // collapse A
	n.Left(m) // up to the project row
	if n.sel.Kind != Root {
		t.Fatalf("sel = %+v", n.sel)
	}
}

func TestExpandAndRenameKeepState(t *testing.T) {
	n := New()
	n.Toggle("A")
	n.Toggle("A/A1")
	n.Expand("A/A1") // opens the chain above it too
	if n.collapsed["A"] || n.collapsed["A/A1"] {
		t.Fatalf("collapsed = %v", n.collapsed)
	}
	n.Toggle("A/A1")
	n.RenamePath("A", "Z")
	if !n.collapsed["Z/A1"] || n.collapsed["A/A1"] {
		t.Fatalf("collapsed = %v", n.collapsed)
	}
}

func TestSelectionSurvivesDeletion(t *testing.T) {
	m := &project.Meta{Name: "P", Chapters: []project.Node{project.NewChapter("A", project.NewScene("a1"), project.NewScene("a2"))}}
	n := New()
	n.Select(Item{Scene, "A", "a2"})
	n.Selected(m)
	m.Chapters[0].Kids = []project.Node{project.NewScene("a1")}
	if it := n.Selected(m); it != (Item{Scene, "A", "a1"}) {
		t.Fatalf("sel = %+v", it)
	}
}

func TestLinesAreFixedWidthAndLongNamesAreCut(t *testing.T) {
	m := tree()
	m.Chapters[0].Kids[1].Kids[0].Name = "AVeryLongSceneNameIndeed"
	m.Chapters[0].Kids[1].Kids[0].File = "AVeryLongSceneNameIndeed"
	lines := New().Lines(m, project.SceneRef{}, 14, 10)
	if len(lines) != 7 {
		t.Fatalf("lines = %d", len(lines))
	}
	cut := false
	for _, l := range lines {
		if w := lipgloss.Width(l); w != 14 {
			t.Fatalf("%q is %d wide", l, w)
		}
		cut = cut || strings.Contains(l, "…")
	}
	if !cut {
		t.Fatal("a name that does not fit should end in an ellipsis")
	}
}
