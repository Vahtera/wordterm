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
	if got := len(n.rows(m)); got != 3 { // chapters start closed: P, A, B
		t.Fatalf("rows = %d", got)
	}
	n.Down(m)                            // A
	n.Right(m)                           // open A
	if got := len(n.rows(m)); got != 5 { // P, A, a1, A1, B
		t.Fatalf("rows = %d", got)
	}
	n.Right(m) // first child
	if n.sel != (Item{Scene, "A", "a1"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Down(m) // sub-chapter A/A1 (closed)
	if n.sel != (Item{Kind: Chapter, Chapter: "A/A1"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Right(m) // open it
	n.Right(m) // first child of the sub-chapter
	if n.sel != (Item{Scene, "A/A1", "x"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Left(m) // up to the sub-chapter
	n.Left(m) // close it
	n.Left(m) // closed: up to A
	if n.sel != (Item{Kind: Chapter, Chapter: "A"}) {
		t.Fatalf("sel = %+v", n.sel)
	}
	n.Left(m) // close A
	n.Left(m) // up to the project row
	if n.sel.Kind != Root {
		t.Fatalf("sel = %+v", n.sel)
	}
}

func TestExpandAndRenameKeepState(t *testing.T) {
	n := New()
	n.Expand("A/A1") // opens the chain above it too
	if !n.expanded["A"] || !n.expanded["A/A1"] {
		t.Fatalf("expanded = %v", n.expanded)
	}
	n.Toggle("A/A1") // closed again
	if n.expanded["A/A1"] {
		t.Fatalf("expanded = %v", n.expanded)
	}
	n.Toggle("A/A1")
	n.RenamePath("A", "Z")
	if !n.expanded["Z"] || !n.expanded["Z/A1"] || n.expanded["A"] || n.expanded["A/A1"] {
		t.Fatalf("expanded = %v", n.expanded)
	}
}

func TestSelectionSurvivesDeletion(t *testing.T) {
	m := &project.Meta{Name: "P", Chapters: []project.Node{project.NewChapter("A", project.NewScene("a1"), project.NewScene("a2"))}}
	n := New()
	n.Expand("A")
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
	n := New()
	n.Expand("A/A1")
	lines := n.Lines(m, project.SceneRef{}, 14, 10)
	// P, A (expanded), a1, A1 (expanded), very-long-scene, B (collapsed) = 6 lines
	if len(lines) != 6 {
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
