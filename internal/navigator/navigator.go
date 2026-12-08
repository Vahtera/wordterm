// Package navigator holds the tree selection/expansion state and renders the tree.
package navigator

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Vahtera/wordterm/internal/project"
	"github.com/Vahtera/wordterm/internal/ui"
)

type Kind int

const (
	Root Kind = iota
	Chapter
	Scene
)

// Item identifies a tree row. Chapter is the chapter's path ("Part 1/Chapter 2")
// and, for a scene, the path of the chapter holding it; Scene is the scene's File
// key. Selection is kept by identity, so it survives edits.
type Item struct {
	Kind            Kind
	Chapter, Scene string
}

type row struct {
	item   Item
	depth  int    // 0 = the project row, 1 = top-level chapters, ...
	prefix string // tree lines in front of the name
	name   string
}

type Navigator struct {
	expanded map[string]bool // chapters that are open; every other chapter is closed
	sel       Item
	idx, top  int
}

var selStyle = lipgloss.NewStyle().Reverse(true) // inverted colours, works on any theme

func New() *Navigator { return &Navigator{expanded: map[string]bool{}} }

// rows lists the visible rows, depth first. Every nesting level adds two columns.
func (n *Navigator) rows(m *project.Meta) []row {
	rows := []row{{item: Item{Kind: Root}, name: m.Name}}
	var walk func(kids []project.Node, path, guide string, depth int)
	walk = func(kids []project.Node, path, guide string, depth int) {
		for i, k := range kids {
			branch, next := "├─ ", guide+"│ "
			if i == len(kids)-1 {
				branch, next = "└─ ", guide+"  "
			}
			if !k.IsChapter {
				rows = append(rows, row{item: Item{Scene, path, k.File}, depth: depth, prefix: guide + branch, name: k.Name})
				continue
			}
			p := project.JoinPath(path, k.Name)
			rows = append(rows, row{item: Item{Kind: Chapter, Chapter: p}, depth: depth, prefix: guide + branch, name: k.Name})
			if n.expanded[p] {
				walk(k.Kids, p, next, depth+1)
			}
		}
	}
	walk(m.Chapters, "", "", 1)
	return rows
}

// fix re-resolves the selection after the tree changed and returns the visible rows.
func (n *Navigator) fix(m *project.Meta) []row {
	rows := n.rows(m)
	i := -1
	for j, r := range rows {
		if r.item == n.sel {
			i = j
		}
	}
	if i < 0 {
		i = min(n.idx, len(rows)-1)
		n.sel = rows[i].item
	}
	n.idx = i
	return rows
}

func (n *Navigator) Selected(m *project.Meta) Item { n.fix(m); return n.sel }
func (n *Navigator) Select(it Item)                { n.sel = it }
func (n *Navigator) Toggle(chapter string) {
	if n.expanded[chapter] {
		delete(n.expanded, chapter)
	} else {
		n.expanded[chapter] = true
	}
}

// Expand opens the chapter at path and all chapters above it, so it is visible.
func (n *Navigator) Expand(path string) {
	for p := path; p != ""; p = project.ParentPath(p) {
		n.expanded[p] = true
	}
}

// RenamePath keeps expansion and selection state when the chapter at old was
// renamed or moved to nw (everything below it follows).
func (n *Navigator) RenamePath(old, nw string) {
	for p := range n.expanded {
		if r := project.Rebase(p, old, nw); r != p {
			delete(n.expanded, p)
			n.expanded[r] = true
		}
	}
	n.sel.Chapter = project.Rebase(n.sel.Chapter, old, nw)
}

func (n *Navigator) Up(m *project.Meta) {
	rows := n.fix(m)
	if n.idx > 0 {
		n.idx--
		n.sel = rows[n.idx].item
	}
}

func (n *Navigator) Down(m *project.Meta) {
	rows := n.fix(m)
	if n.idx < len(rows)-1 {
		n.idx++
		n.sel = rows[n.idx].item
	}
}

// Left collapses a chapter, or moves to the parent.
func (n *Navigator) Left(m *project.Meta) {
	n.fix(m)
	switch n.sel.Kind {
	case Scene:
		n.sel = Item{Kind: Chapter, Chapter: n.sel.Chapter}
	case Chapter:
		switch {
		case n.expanded[n.sel.Chapter]:
			delete(n.expanded, n.sel.Chapter)
		case project.ParentPath(n.sel.Chapter) == "":
			n.sel = Item{Kind: Root}
		default:
			n.sel = Item{Kind: Chapter, Chapter: project.ParentPath(n.sel.Chapter)}
		}
	}
}

// Right expands a chapter, or moves to the first child.
func (n *Navigator) Right(m *project.Meta) {
	rows := n.fix(m)
	if n.idx+1 >= len(rows) {
		return
	}
	next := rows[n.idx+1]
	switch n.sel.Kind {
	case Root:
		n.sel = next.item
	case Chapter:
		if !n.expanded[n.sel.Chapter] {
			n.expanded[n.sel.Chapter] = true
		} else if next.depth > rows[n.idx].depth {
			n.sel = next.item
		}
	}
}

func (n *Navigator) label(r row, open project.SceneRef) string {
	switch r.item.Kind {
	case Root:
		return r.name
	case Chapter:
		mark := "▸ "
		if n.expanded[r.item.Chapter] {
			mark = "▾ "
		}
		return r.prefix + mark + r.name
	}
	s := r.prefix + r.name
	if open == (project.SceneRef{Chapter: r.item.Chapter, Scene: r.item.Scene}) {
		s += " ◂"
	}
	return s
}

// Lines renders h rows of width w; the selected row is drawn inverted.
// Names that do not fit are cut with "…".
func (n *Navigator) Lines(m *project.Meta, open project.SceneRef, w, h int) []string {
	rows := n.fix(m)
	if n.idx < n.top {
		n.top = n.idx
	}
	if n.idx >= n.top+h {
		n.top = n.idx - h + 1
	}
	n.top = max(n.top, 0)
	var out []string
	for i := n.top; i < len(rows) && i < n.top+h; i++ {
		line := ansi.Truncate(" "+n.label(rows[i], open), w, "…")
		line = ui.Pad(line, w)
		if i == n.idx {
			line = selStyle.Render(line)
		}
		out = append(out, line)
	}
	return out
}
