package editor

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestInsertAndText(t *testing.T) {
	e := New("")
	e.Insert("héllo")
	e.Insert("\nwörld")
	if e.Text() != "héllo\nwörld" || e.cur != (pos{1, 5}) {
		t.Fatalf("text=%q cur=%v", e.Text(), e.cur)
	}
}

func TestBackspaceJoinsLines(t *testing.T) {
	e := New("ab\ncd")
	e.cur = pos{1, 0}
	e.Backspace()
	if e.Text() != "abcd" || e.cur != (pos{0, 2}) {
		t.Fatalf("text=%q cur=%v", e.Text(), e.cur)
	}
	e.Undo()
	if e.Text() != "ab\ncd" || e.cur != (pos{1, 0}) {
		t.Fatalf("after undo text=%q cur=%v", e.Text(), e.cur)
	}
}

func TestUndoRedo(t *testing.T) {
	e := New("")
	e.Insert("hello world")
	e.Backspace()
	e.Undo()
	if e.Text() != "hello world" {
		t.Fatalf("got %q", e.Text())
	}
	e.Undo()
	if e.Text() != "" {
		t.Fatalf("got %q", e.Text())
	}
	e.Redo()
	if e.Text() != "hello world" {
		t.Fatalf("got %q", e.Text())
	}
}

func TestTypingUndoesByWord(t *testing.T) {
	e := New("")
	for _, r := range "ab cd" {
		e.Insert(string(r))
	}
	e.Undo()
	if e.Text() != "ab " {
		t.Fatalf("got %q", e.Text())
	}
}

func TestWrap(t *testing.T) {
	got := wrapLine(clusters("hello world foo"), 8)
	if !reflect.DeepEqual(got, []int{0, 6, 12}) {
		t.Fatalf("got %v", got)
	}
	if got := wrapLine(clusters("日日日"), 4); !reflect.DeepEqual(got, []int{0, 2}) {
		t.Fatalf("wide chars: got %v", got)
	}
}

func TestClusters(t *testing.T) {
	if n := len(clusters("e\u0301x")); n != 2 {
		t.Fatalf("got %d clusters, want 2", n)
	}
}

func TestVerticalMoveOverWrap(t *testing.T) {
	e := New("hello world foo")
	e.SetSize(8, 5)
	e.moveVert(1)
	if e.cur.c != 6 {
		t.Fatalf("got %d", e.cur.c)
	}
	e.moveVert(1)
	if e.cur.c != 12 {
		t.Fatalf("got %d", e.cur.c)
	}
	e.moveVert(-1)
	if e.cur.c != 6 {
		t.Fatalf("got %d", e.cur.c)
	}
}

func TestCentered(t *testing.T) {
	e := New("a\nb\nc")
	e.SetSize(10, 5)
	e.cur = pos{1, 0}
	got := e.Centered(false)
	want := []string{"", "a", "b", "c", ""}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func selectRight(e *Editor, n int) {
	for i := 0; i < n; i++ {
		e.SelectRight()
	}
}

func TestShiftSelection(t *testing.T) {
	e := New("hello\nworld")
	e.SetSize(20, 5)
	selectRight(e, 2)
	if got := e.Copy(); got != "he" {
		t.Fatalf("got %q", got)
	}
	e.SelectDown() // extends from (0,0) to (1,2)
	if got := e.Copy(); got != "hello\nwo" {
		t.Fatalf("got %q", got)
	}
	e.SelectLeft()
	e.SelectLeft()
	e.SelectLeft() // back to (0,... ) shrinking; no panic, anchor stays
	if e.Copy() == "" {
		t.Fatal("selection should still exist")
	}
}

func TestCollapseWithArrows(t *testing.T) {
	e := New("hello")
	selectRight(e, 2)
	e.Left() // jumps to the start of the selection
	if e.cur != (pos{0, 0}) || e.HasSelection() {
		t.Fatalf("cur=%v sel=%v", e.cur, e.HasSelection())
	}
	selectRight(e, 2)
	e.Right() // jumps to its end
	if e.cur != (pos{0, 2}) || e.HasSelection() {
		t.Fatalf("cur=%v sel=%v", e.cur, e.HasSelection())
	}
}

func TestTypeOverSelectionAndUndo(t *testing.T) {
	e := New("hello world")
	e.cur = pos{0, 6}
	selectRight(e, 5)
	e.Insert("there")
	if e.Text() != "hello there" || e.HasSelection() {
		t.Fatalf("text=%q", e.Text())
	}
	e.Undo()
	if e.Text() != "hello world" {
		t.Fatalf("after undo: %q", e.Text())
	}
	e.Redo()
	if e.Text() != "hello there" {
		t.Fatalf("after redo: %q", e.Text())
	}
}

func TestCutDeleteAndBackspace(t *testing.T) {
	e := New("hello world")
	e.cur = pos{0, 3}
	selectRight(e, 5)
	if got := e.Cut(); got != "lo wo" || e.Text() != "helrld" {
		t.Fatalf("cut %q, text %q", got, e.Text())
	}
	e.Undo()
	if e.Text() != "hello world" {
		t.Fatalf("after undo: %q", e.Text())
	}
	e.cur = pos{0, 3}
	selectRight(e, 5)
	e.Backspace() // deletes just the selection
	if e.Text() != "helrld" {
		t.Fatalf("backspace: %q", e.Text())
	}
	e.cur = pos{0, 2}
	e.SelectRight()
	e.Delete()
	if e.Text() != "herld" {
		t.Fatalf("delete: %q", e.Text())
	}
}

func TestPasteMultiLineOverSelection(t *testing.T) {
	e := New("one two")
	e.cur = pos{0, 4}
	selectRight(e, 3)
	e.Insert("a\nb")
	if e.Text() != "one a\nb" || e.cur != (pos{1, 1}) {
		t.Fatalf("text=%q cur=%v", e.Text(), e.cur)
	}
}

func TestWordMovement(t *testing.T) {
	e := New("foo bar  baz")
	for _, want := range []int{3, 7, 12} {
		e.WordRight()
		if e.cur.c != want {
			t.Fatalf("WordRight: cur=%d, want %d", e.cur.c, want)
		}
	}
	for _, want := range []int{9, 4, 0} {
		e.WordLeft()
		if e.cur.c != want {
			t.Fatalf("WordLeft: cur=%d, want %d", e.cur.c, want)
		}
	}
	e.SelectWordRight()
	if got := e.Copy(); got != "foo" {
		t.Fatalf("got %q", got)
	}
	e2 := New("end\nnext") // a line break counts as a space
	e2.cur = pos{0, 3}
	e2.WordRight()
	if e2.cur != (pos{1, 4}) {
		t.Fatalf("cur=%v", e2.cur)
	}
}

func TestSelectAllAndRendering(t *testing.T) {
	e := New("ab\ncd")
	e.SetSize(10, 5)
	e.SelectAll()
	if e.Copy() != "ab\ncd" {
		t.Fatalf("got %q", e.Copy())
	}
	lines := e.Lines(true)
	// the selected line break and the cursor each occupy one extra cell
	if len(lines) != 2 || ansi.Strip(lines[0]) != "ab " || ansi.Strip(lines[1]) != "cd " {
		t.Fatalf("rows: %q", lines)
	}
	e.Undo() // nothing to undo; must not crash or keep a stale selection
	e.Insert("x")
	if e.HasSelection() || e.Text() != "x" {
		t.Fatalf("typing replaces a select-all: %q", e.Text())
	}
}
