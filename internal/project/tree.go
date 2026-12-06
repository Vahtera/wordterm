package project

import "strings"

// ---- chapter paths ("Part 1/Chapter 2"; "" is the project itself) ----

func JoinPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

func ParentPath(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return ""
}

func BaseName(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// Depth is the number of chapter levels in a path ("" = 0).
func Depth(p string) int {
	if p == "" {
		return 0
	}
	return strings.Count(p, "/") + 1
}

// Rebase rewrites p after the chapter at old was renamed or moved to nw:
// p itself or anything inside it follows; other paths are returned unchanged.
func Rebase(p, old, nw string) string {
	if p == old {
		return nw
	}
	if strings.HasPrefix(p, old+"/") {
		return nw + p[len(old):]
	}
	return p
}

// ---- looking things up ----

func indexChapter(nodes []Node, name string) int {
	for i, n := range nodes {
		if n.IsChapter && n.Name == name {
			return i
		}
	}
	return -1
}

func indexScene(nodes []Node, file string) int {
	for i, n := range nodes {
		if !n.IsChapter && n.File == file {
			return i
		}
	}
	return -1
}

// kids points at the child list of the chapter at path (nil if there is none).
// Do not keep the pointer across changes to the tree.
func (m *Meta) kids(path string) *[]Node {
	cur := &m.Chapters
	if path == "" {
		return cur
	}
	for _, seg := range strings.Split(path, "/") {
		i := indexChapter(*cur, seg)
		if i < 0 {
			return nil
		}
		cur = &(*cur)[i].Kids
	}
	return cur
}

// Kids returns the entries of the chapter at path ("" = the top-level chapters).
func (m *Meta) Kids(path string) []Node {
	if k := m.kids(path); k != nil {
		return *k
	}
	return nil
}

func (m *Meta) ChapterExists(path string) bool { return m.kids(path) != nil }

// IndexOf returns the chapter that holds ref and ref's position in it
// (-1 if it does not exist). ref names a chapter when ref.Scene is empty.
func (m *Meta) IndexOf(ref SceneRef) (parent string, idx int) {
	if ref.Scene == "" {
		parent = ParentPath(ref.Chapter)
		if k := m.kids(parent); k != nil {
			return parent, indexChapter(*k, BaseName(ref.Chapter))
		}
		return parent, -1
	}
	if k := m.kids(ref.Chapter); k != nil {
		return ref.Chapter, indexScene(*k, ref.Scene)
	}
	return ref.Chapter, -1
}

func (m *Meta) HasScene(r SceneRef) bool {
	if r.Scene == "" {
		return false
	}
	_, i := m.IndexOf(r)
	return i >= 0
}

// SceneName returns the display name of the scene with the given File key.
func (m *Meta) SceneName(chapter, file string) string {
	if k := m.kids(chapter); k != nil {
		if i := indexScene(*k, file); i >= 0 {
			return (*k)[i].Name
		}
	}
	return file
}

func firstScene(kids []Node, path string) (SceneRef, bool) {
	for _, n := range kids {
		if n.IsChapter {
			if ref, ok := firstScene(n.Kids, JoinPath(path, n.Name)); ok {
				return ref, true
			}
		} else {
			return SceneRef{path, n.File}, true
		}
	}
	return SceneRef{}, false
}

// Resolve returns the last opened scene, or the first scene (depth first) if
// that no longer exists. ok is false when the project has no scenes.
func (m *Meta) Resolve() (ref SceneRef, ok bool) {
	if m.LastOpened != nil && m.HasScene(*m.LastOpened) {
		return *m.LastOpened, true
	}
	return firstScene(m.Chapters, "")
}

// height is the number of chapter levels in n's subtree (n included).
func height(n Node) int {
	h := 0
	for _, k := range n.Kids {
		if k.IsChapter {
			h = max(h, height(k))
		}
	}
	return h + 1
}

func cloneNodes(ns []Node) []Node {
	if ns == nil {
		return nil
	}
	out := make([]Node, len(ns))
	for i, n := range ns {
		out[i] = n
		out[i].Kids = cloneNodes(n.Kids)
	}
	return out
}
