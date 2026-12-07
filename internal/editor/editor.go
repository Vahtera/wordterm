// Package editor is a plain-text buffer with word wrap, grapheme-aware
// cursor movement and undo/redo. The text lives in memory; the app writes
// it to the working copy (never on every keystroke).
package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/rivo/uniseg"
)

const maxUndo = 2000

type pos struct{ r, c int } // row, column (in grapheme clusters)

// edit replaces [at,delEnd) (text del) by ins, which ends at insEnd.
type edit struct {
	at, delEnd, insEnd, before pos
	del, ins                   string
}

type line struct {
	cl     []string // one entry per grapheme cluster
	starts []int    // wrap cache: first cluster of each visual row
	w      int      // width the cache was computed for
	wrap   bool     // wrap mode the cache was computed for
}

type Editor struct {
	lines       []*line
	cur         pos
	wantX       int
	w, h, top   int
	wrap        bool // word wrap on; off = horizontal scrolling
	left        int  // first visible display column when wrap is off
	undo, redo  []edit
	dirty       bool
	anchor      pos  // the fixed end of the selection (the cursor is the other end)
	sel         bool // a selection may be active; see selection()
}

var (
	cursorStyle   = lipgloss.NewStyle().Reverse(true)
	selectedStyle = lipgloss.NewStyle().Reverse(true)
	// While text is selected the cursor is drawn underlined, so it stays visible
	// next to (or inside) the reversed selection.
	cursorSelStyle   = lipgloss.NewStyle().Underline(true)
	cursorInSelStyle = lipgloss.NewStyle().Reverse(true).Underline(true)
)

func clusters(s string) []string {
	var out []string
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		out = append(out, g.Str())
	}
	return out
}

func width(c string) int {
	if c == "\t" {
		return 4
	}
	return uniseg.StringWidth(c)
}

// New creates an editor holding text (CRLF is normalised to LF).
func New(text string) *Editor {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	e := &Editor{w: 80, h: 24, wrap: true}
	for _, p := range strings.Split(text, "\n") {
		e.lines = append(e.lines, &line{cl: clusters(p)})
	}
	return e
}

func (e *Editor) Text() string { return e.textOf(pos{}, e.end()) }

func (e *Editor) end() pos {
	r := len(e.lines) - 1
	return pos{r, len(e.lines[r].cl)}
}

func (e *Editor) Dirty() bool      { return e.dirty }
func (e *Editor) ClearDirty()      { e.dirty = false }
func (e *Editor) WordCount() int   { return len(strings.Fields(e.Text())) }
func (e *Editor) SetSize(w, h int) { e.w, e.h = max(w, 1), max(h, 1); e.fixScroll() }

// SetWrap switches word wrap on or off (off scrolls long lines horizontally).
func (e *Editor) SetWrap(on bool) { e.wrap, e.left = on, 0; e.fixScroll() }

// wrapLine returns the first cluster index of every visual row when the
// line is word-wrapped at w columns. Spaces may hang past the edge.
func wrapLine(cl []string, w int) []int {
	starts := []int{0}
	x, lastSpace := 0, -1
	for i, c := range cl {
		cw := width(c)
		if c != " " && x+cw > w && i > starts[len(starts)-1] {
			brk := i
			if lastSpace > starts[len(starts)-1] {
				brk = lastSpace
			}
			starts = append(starts, brk)
			x = 0
			for _, p := range cl[brk:i] {
				x += width(p)
			}
			lastSpace = -1
		}
		x += cw
		if c == " " {
			lastSpace = i + 1
		}
	}
	return starts
}

func (e *Editor) segs(r int) []int {
	l := e.lines[r]
	if l.starts == nil || l.w != e.w || l.wrap != e.wrap {
		if e.wrap {
			l.starts = wrapLine(l.cl, e.w)
		} else {
			l.starts = []int{0}
		}
		l.w, l.wrap = e.w, e.wrap
	}
	return l.starts
}

func (e *Editor) segEnd(r, s int) int {
	if st := e.segs(r); s+1 < len(st) {
		return st[s+1]
	}
	return len(e.lines[r].cl)
}

func (e *Editor) segOf(r, c int) int {
	s := 0
	for i, st := range e.segs(r) {
		if st <= c {
			s = i
		}
	}
	return s
}

func (e *Editor) xOf(r, c int) int {
	x := 0
	for _, p := range e.lines[r].cl[e.segs(r)[e.segOf(r, c)]:c] {
		x += width(p)
	}
	return x
}

// colAt returns the column in visual row (r,s) closest to display column x.
func (e *Editor) colAt(r, s, x int) int {
	cl, st := e.lines[r].cl, e.segs(r)
	start, end := st[s], e.segEnd(r, s)
	acc, col, found := 0, end, false
	for i := start; i < end; i++ {
		if w := width(cl[i]); acc+w > x {
			col, found = i, true
			break
		} else {
			acc += w
		}
	}
	if !found && s+1 < len(st) && end > start {
		col = end - 1 // never land on the next row's first cluster
	}
	return col
}

func (e *Editor) vrow() int {
	n := 0
	for r := 0; r < e.cur.r; r++ {
		n += len(e.segs(r))
	}
	return n + e.segOf(e.cur.r, e.cur.c)
}

func (e *Editor) fixScroll() {
	v := e.vrow()
	if v < e.top {
		e.top = v
	}
	if v >= e.top+e.h {
		e.top = v - e.h + 1
	}
	e.top = max(e.top, 0)
	if e.wrap {
		e.left = 0
		return
	}
	if cx := e.xOf(e.cur.r, e.cur.c); cx < e.left {
		e.left = cx
	} else if cx+1 > e.left+e.w {
		e.left = cx + 1 - e.w
	}
}

func (e *Editor) settle() {
	e.wantX = e.xOf(e.cur.r, e.cur.c)
	e.fixScroll()
}

// Lines returns the visible rows (at most h). The cursor is drawn inverted when focused.
func (e *Editor) Lines(focused bool) []string {
	var out []string
	v := 0
	for r := 0; r < len(e.lines) && len(out) < e.h; r++ {
		st := e.segs(r)
		if v+len(st) <= e.top {
			v += len(st)
			continue
		}
		for s := range st {
			if v >= e.top && len(out) < e.h {
				out = append(out, e.renderRow(r, s, focused))
			}
			v++
		}
	}
	return out
}

// Centered returns exactly h rows with the cursor's row in the middle (rows
// outside the document are empty), for Screenwriter Mode.
func (e *Editor) Centered(focused bool) []string {
	first := e.vrow() - e.h/2 // visual row shown at the top; may be negative
	out := make([]string, e.h)
	v := 0
	for r := 0; r < len(e.lines) && v < first+e.h; r++ {
		st := e.segs(r)
		if v+len(st) <= first {
			v += len(st)
			continue
		}
		for s := range st {
			if i := v - first; i >= 0 && i < e.h {
				out[i] = e.renderRow(r, s, focused)
			}
			v++
		}
	}
	return out
}

// cell draws one cluster, with the cursor and the selection highlight.
func (e *Editor) cell(r, i int, c string, focused bool, a, b pos, sel bool) string {
	if c == "\t" {
		c = "    "
	}
	p := pos{r, i}
	inSel := sel && !less(p, a) && less(p, b)
	switch isCur := focused && e.cur == p; {
	case isCur && sel && inSel:
		return cursorInSelStyle.Render(c)
	case isCur && sel:
		return cursorSelStyle.Render(c)
	case isCur:
		return cursorStyle.Render(c)
	case inSel:
		return selectedStyle.Render(c)
	}
	return c
}

func (e *Editor) renderRow(r, s int, focused bool) string {
	cl := e.lines[r].cl
	start, end := e.segs(r)[s], e.segEnd(r, s)
	a, b, sel := e.selection()
	// the cell after the last character stands for the cursor or a selected line break
	endCell := func() bool {
		p := pos{r, end}
		return (focused && e.cur == p) || (sel && !less(p, a) && less(p, b))
	}
	var sb strings.Builder
	if !e.wrap {
		x, clipped := 0, false
		for i := start; i < end && !clipped; i++ {
			c, cw := cl[i], width(cl[i])
			switch {
			case x < e.left:
			case x-e.left+cw > e.w:
				clipped = true
			default:
				sb.WriteString(e.cell(r, i, c, focused, a, b, sel))
			}
			x += cw
		}
		if !clipped && x-e.left < e.w && endCell() {
			sb.WriteString(e.cell(r, end, " ", focused, a, b, sel))
		}
		return sb.String()
	}
	for i := start; i < end; i++ {
		sb.WriteString(e.cell(r, i, cl[i], focused, a, b, sel))
	}
	if s == len(e.segs(r))-1 && endCell() {
		sb.WriteString(e.cell(r, end, " ", focused, a, b, sel))
	}
	return sb.String()
}

// ---- cursor movement ----

func (e *Editor) back() {
	switch {
	case e.cur.c > 0:
		e.cur.c--
	case e.cur.r > 0:
		e.cur.r--
		e.cur.c = len(e.lines[e.cur.r].cl)
	}
}

func (e *Editor) fwd() {
	switch {
	case e.cur.c < len(e.lines[e.cur.r].cl):
		e.cur.c++
	case e.cur.r < len(e.lines)-1:
		e.cur.r++
		e.cur.c = 0
	}
}

func (e *Editor) stepLeft()  { e.back(); e.settle() }
func (e *Editor) stepRight() { e.fwd(); e.settle() }

// collapse ends a selection by putting the cursor at its start or end.
// It reports whether there was a selection.
func (e *Editor) collapse(toStart bool) bool {
	a, b, ok := e.selection()
	e.sel = false
	if !ok {
		return false
	}
	e.cur = b
	if toStart {
		e.cur = a
	}
	e.settle()
	return true
}

func (e *Editor) Left() {
	if !e.collapse(true) {
		e.stepLeft()
	}
}

func (e *Editor) Right() {
	if !e.collapse(false) {
		e.stepRight()
	}
}

func (e *Editor) moveVert(d int) {
	r, s := e.cur.r, e.segOf(e.cur.r, e.cur.c)
	if d < 0 {
		switch {
		case s > 0:
			s--
		case r > 0:
			r--
			s = len(e.segs(r)) - 1
		default:
			e.cur.c = 0
			e.fixScroll()
			return
		}
	} else {
		switch {
		case s+1 < len(e.segs(r)):
			s++
		case r+1 < len(e.lines):
			r, s = r+1, 0
		default:
			e.cur.c = len(e.lines[r].cl)
			e.fixScroll()
			return
		}
	}
	e.cur = pos{r, e.colAt(r, s, e.wantX)}
	e.fixScroll()
}

func (e *Editor) Up()       { e.sel = false; e.moveVert(-1) }
func (e *Editor) Down()     { e.sel = false; e.moveVert(1) }
func (e *Editor) PageUp()   { e.sel = false; e.page(-1) }
func (e *Editor) PageDown() { e.sel = false; e.page(1) }

func (e *Editor) page(d int) {
	for i := 0; i < e.h; i++ {
		e.moveVert(d)
	}
}

func (e *Editor) Home() { e.sel = false; e.home() }
func (e *Editor) End()  { e.sel = false; e.lineEnd() }

func (e *Editor) home() {
	e.cur.c = e.segs(e.cur.r)[e.segOf(e.cur.r, e.cur.c)]
	e.settle()
}

func (e *Editor) lineEnd() {
	s := e.segOf(e.cur.r, e.cur.c)
	end := e.segEnd(e.cur.r, s)
	if s+1 < len(e.segs(e.cur.r)) {
		end--
	}
	e.cur.c = end
	e.settle()
}

// ---- editing ----

func sanitize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 32 && r != 127) {
			return r
		}
		return -1
	}, s)
}

// Insert inserts text (typed or pasted) at the cursor.
func (e *Editor) Insert(s string) {
	s = sanitize(s)
	if s == "" {
		return
	}
	if a, b, ok := e.selection(); ok { // typing or pasting over a selection replaces it
		e.do(edit{at: a, del: e.textOf(a, b), delEnd: b, ins: s, before: e.cur})
		return
	}
	e.do(edit{at: e.cur, ins: s, before: e.cur})
}

func (e *Editor) Backspace() {
	if e.deleteSelection() {
		return
	}
	from := e.cur
	switch {
	case e.cur.c > 0:
		from.c--
	case e.cur.r > 0:
		from = pos{e.cur.r - 1, len(e.lines[e.cur.r-1].cl)}
	default:
		return
	}
	e.do(edit{at: from, del: e.textOf(from, e.cur), delEnd: e.cur, before: e.cur})
}

func (e *Editor) Delete() {
	if e.deleteSelection() {
		return
	}
	to := e.cur
	switch {
	case e.cur.c < len(e.lines[e.cur.r].cl):
		to.c++
	case e.cur.r < len(e.lines)-1:
		to = pos{e.cur.r + 1, 0}
	default:
		return
	}
	e.do(edit{at: e.cur, del: e.textOf(e.cur, to), delEnd: to, before: e.cur})
}

func (e *Editor) do(ed edit) {
	e.run(&ed)
	e.redo = nil
	if n := len(e.undo); n > 0 {
		last := &e.undo[n-1]
		typing := last.del == "" && ed.del == "" && last.insEnd == ed.at &&
			!strings.Contains(last.ins+ed.ins, "\n") && !strings.HasSuffix(last.ins, " ")
		backspacing := last.ins == "" && ed.ins == "" && ed.delEnd == last.at &&
			!strings.Contains(last.del+ed.del, "\n")
		switch {
		case typing:
			last.ins += ed.ins
			last.insEnd = ed.insEnd
			return
		case backspacing:
			last.del = ed.del + last.del
			last.at = ed.at
			return
		}
	}
	e.undo = append(e.undo, ed)
	if len(e.undo) > maxUndo {
		e.undo = e.undo[1:]
	}
}

// run applies ed forwards and leaves the cursor after it.
func (e *Editor) run(ed *edit) {
	if ed.del != "" {
		e.removeRange(ed.at, ed.delEnd)
	}
	ed.insEnd = ed.at
	if ed.ins != "" {
		ed.insEnd = e.insertAt(ed.at, ed.ins)
	}
	e.cur, e.dirty, e.sel = ed.insEnd, true, false
	e.settle()
}

func (e *Editor) Undo() {
	n := len(e.undo)
	if n == 0 {
		return
	}
	ed := e.undo[n-1]
	e.undo = e.undo[:n-1]
	if ed.insEnd != ed.at {
		e.removeRange(ed.at, ed.insEnd)
	}
	if ed.del != "" {
		e.insertAt(ed.at, ed.del)
	}
	e.redo = append(e.redo, ed)
	e.cur, e.dirty, e.sel = ed.before, true, false
	e.settle()
}

func (e *Editor) Redo() {
	n := len(e.redo)
	if n == 0 {
		return
	}
	ed := e.redo[n-1]
	e.redo = e.redo[:n-1]
	e.run(&ed)
	e.undo = append(e.undo, ed)
}

func (e *Editor) textOf(a, b pos) string {
	var sb strings.Builder
	for r := a.r; r <= b.r; r++ {
		cl := e.lines[r].cl
		from, to := 0, len(cl)
		if r == a.r {
			from = a.c
		}
		if r == b.r {
			to = b.c
		}
		sb.WriteString(strings.Join(cl[from:to], ""))
		if r < b.r {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func (e *Editor) removeRange(a, b pos) {
	la, lb := e.lines[a.r], e.lines[b.r]
	nc := make([]string, 0, a.c+len(lb.cl)-b.c)
	nc = append(nc, la.cl[:a.c]...)
	nc = append(nc, lb.cl[b.c:]...)
	la.cl, la.starts = nc, nil
	if b.r > a.r {
		e.lines = append(e.lines[:a.r+1], e.lines[b.r+1:]...)
	}
}

func (e *Editor) insertAt(at pos, s string) pos {
	parts := strings.Split(s, "\n")
	l := e.lines[at.r]
	tail := append([]string(nil), l.cl[at.c:]...)
	first := append(append([]string(nil), l.cl[:at.c]...), clusters(parts[0])...)
	l.starts = nil
	if len(parts) == 1 {
		end := pos{at.r, len(first)}
		l.cl = append(first, tail...)
		return end
	}
	l.cl = first
	var nl []*line
	for _, p := range parts[1 : len(parts)-1] {
		nl = append(nl, &line{cl: clusters(p)})
	}
	lastCl := clusters(parts[len(parts)-1])
	end := pos{at.r + len(parts) - 1, len(lastCl)}
	nl = append(nl, &line{cl: append(lastCl, tail...)})
	e.lines = append(e.lines[:at.r+1], append(nl, e.lines[at.r+1:]...)...)
	return end
}

// ---- selection, word movement and the clipboard ----

func less(a, b pos) bool { return a.r < b.r || (a.r == b.r && a.c < b.c) }

// selection returns the selected range in document order; ok is false when
// nothing is selected.
func (e *Editor) selection() (a, b pos, ok bool) {
	if !e.sel || e.anchor == e.cur {
		return pos{}, pos{}, false
	}
	a, b = e.anchor, e.cur
	if less(b, a) {
		a, b = b, a
	}
	return a, b, true
}

func (e *Editor) HasSelection() bool { _, _, ok := e.selection(); return ok }

// extend runs a cursor movement while keeping (or starting) a selection.
func (e *Editor) extend(move func()) {
	if !e.sel {
		e.anchor, e.sel = e.cur, true
	}
	move()
	if e.anchor == e.cur {
		e.sel = false
	}
}

func (e *Editor) SelectLeft()     { e.extend(e.stepLeft) }
func (e *Editor) SelectRight()    { e.extend(e.stepRight) }
func (e *Editor) SelectUp()       { e.extend(func() { e.moveVert(-1) }) }
func (e *Editor) SelectDown()     { e.extend(func() { e.moveVert(1) }) }
func (e *Editor) SelectPageUp()   { e.extend(func() { e.page(-1) }) }
func (e *Editor) SelectPageDown() { e.extend(func() { e.page(1) }) }
func (e *Editor) SelectHome()     { e.extend(e.home) }
func (e *Editor) SelectEnd()      { e.extend(e.lineEnd) }

func (e *Editor) SelectAll() {
	e.anchor, e.cur = pos{}, e.end()
	e.sel = e.anchor != e.cur
	e.settle()
}

func isWord(c string) bool {
	r, _ := utf8.DecodeRuneInString(c) // the first rune decides; "" gives RuneError
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// clusterBefore and clusterAfter return the neighbouring cluster; a line break
// counts as a space. ok is false at the start or end of the document.
func (e *Editor) clusterBefore() (string, bool) {
	switch {
	case e.cur.c > 0:
		return e.lines[e.cur.r].cl[e.cur.c-1], true
	case e.cur.r > 0:
		return " ", true
	}
	return "", false
}

func (e *Editor) clusterAfter() (string, bool) {
	switch {
	case e.cur.c < len(e.lines[e.cur.r].cl):
		return e.lines[e.cur.r].cl[e.cur.c], true
	case e.cur.r < len(e.lines)-1:
		return " ", true
	}
	return "", false
}

// wordLeft moves to the start of the word before the cursor; wordRight to the end of the next one.
func (e *Editor) wordLeft() {
	for c, ok := e.clusterBefore(); ok && !isWord(c); c, ok = e.clusterBefore() {
		e.back()
	}
	for c, ok := e.clusterBefore(); ok && isWord(c); c, ok = e.clusterBefore() {
		e.back()
	}
	e.settle()
}

func (e *Editor) wordRight() {
	for c, ok := e.clusterAfter(); ok && !isWord(c); c, ok = e.clusterAfter() {
		e.fwd()
	}
	for c, ok := e.clusterAfter(); ok && isWord(c); c, ok = e.clusterAfter() {
		e.fwd()
	}
	e.settle()
}

func (e *Editor) WordLeft()        { e.sel = false; e.wordLeft() }
func (e *Editor) WordRight()       { e.sel = false; e.wordRight() }
func (e *Editor) SelectWordLeft()  { e.extend(e.wordLeft) }
func (e *Editor) SelectWordRight() { e.extend(e.wordRight) }

// Copy returns the selected text ("" if nothing is selected).
func (e *Editor) Copy() string {
	a, b, ok := e.selection()
	if !ok {
		return ""
	}
	return e.textOf(a, b)
}

// Cut removes the selected text and returns it ("" if nothing is selected).
func (e *Editor) Cut() string {
	text := e.Copy()
	e.deleteSelection()
	return text
}

func (e *Editor) deleteSelection() bool {
	a, b, ok := e.selection()
	if !ok {
		return false
	}
	e.do(edit{at: a, del: e.textOf(a, b), delEnd: b, before: e.cur})
	return true
}
