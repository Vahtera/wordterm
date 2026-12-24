package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Vahtera/wordterm/internal/storage"
)

// All operations here act on p.Root (the working copy). Each one changes the
// filesystem and the metadata together and rolls both back if anything fails.
// Paths of chapters are "/"-separated names (see SceneRef).

// ErrNoMove is returned when an item cannot be moved in the requested direction.
var ErrNoMove = errors.New("cannot move further")

func (p *Project) snapshot() func() {
	chapters := cloneNodes(p.Meta.Chapters)
	var last *SceneRef
	if p.Meta.LastOpened != nil {
		v := *p.Meta.LastOpened
		last = &v
	}
	name := p.Meta.Name
	return func() { p.Meta.Chapters, p.Meta.LastOpened, p.Meta.Name = chapters, last, name }
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (p *Project) chapterNameFree(kids []Node, name string, except int) error {
	if err := ValidateChapterName(name); err != nil {
		return err
	}
	for i, k := range kids {
		if k.IsChapter && i != except && strings.EqualFold(k.Name, name) {
			return fmt.Errorf("chapter %q already exists", k.Name)
		}
	}
	return nil
}

// sceneNameFree checks a new display name; display names stay unique per
// chapter when adding or renaming (only moves may create look-alikes).
func (p *Project) sceneNameFree(kids []Node, name string, except int) error {
	if err := ValidateDisplayName(name); err != nil {
		return err
	}
	for i, k := range kids {
		if !k.IsChapter && i != except && strings.EqualFold(k.Name, name) {
			return fmt.Errorf("scene %q already exists in this chapter", k.Name)
		}
	}
	return nil
}

// freeFile returns a file stem for base that is unused in the chapter, adding
// _2, _3, ... on a clash. self is the index of the scene being renamed (or -1).
func (p *Project) freeFile(chapter string, kids []Node, base string, self int) string {
	for n := 1; ; n++ {
		cand := base
		if n > 1 {
			cand = fmt.Sprintf("%s_%d", base, n)
		}
		taken := false
		for i, k := range kids {
			if !k.IsChapter && i != self && strings.EqualFold(k.File, cand) {
				taken = true
			}
		}
		if !taken && exists(filepath.Join(p.ChapterFolder(chapter), cand+".txt")) &&
			!(self >= 0 && strings.EqualFold(kids[self].File, cand)) {
			taken = true
		}
		if !taken {
			return cand
		}
	}
}

// freeDir chooses a physical folder name unused by sibling chapters and on disk.
func (p *Project) freeDir(kids []Node, parentFolder, base string, self int) string {
	for n := 1; ; n++ {
		cand := base
		if n > 1 {
			cand = fmt.Sprintf("%s_%d", base, n)
		}
		taken := false
		for i, k := range kids {
			if k.IsChapter && i != self && strings.EqualFold(k.Folder(), cand) {
				taken = true
			}
		}
		path := filepath.Join(p.Root, filepath.FromSlash(JoinPath(parentFolder, cand)))
		if !taken && exists(path) && !(self >= 0 && strings.EqualFold(kids[self].Folder(), cand)) {
			taken = true
		}
		if !taken {
			return cand
		}
	}
}

func (p *Project) RenameProject(name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	restore := p.snapshot()
	p.Meta.Name = name
	if err := p.WriteMeta(); err != nil {
		restore()
		return err
	}
	return nil
}

// AddChapter creates a chapter inside the chapter at parent ("" = project level)
// at position at (or last if out of range) and returns its path.
func (p *Project) AddChapter(parent string, at int, name string) (string, error) {
	kids := p.Meta.kids(parent)
	if kids == nil {
		return "", fmt.Errorf("no chapter %q", parent)
	}
	if Depth(parent)+1 > MaxDepth {
		return "", fmt.Errorf("chapters can be nested at most %d levels deep", MaxDepth)
	}
	if err := p.chapterNameFree(*kids, name, -1); err != nil {
		return "", err
	}
	path := JoinPath(parent, name)
	parentFolder, ok := p.Meta.DirPath(parent)
	if !ok {
		return "", fmt.Errorf("no chapter %q", parent)
	}
	folder := p.freeDir(*kids, parentFolder, FolderNameFor(name), -1)
	dir := ChapterDir(p.Root, JoinPath(parentFolder, folder))
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", err
	}
	restore := p.snapshot()
	if at < 0 || at > len(*kids) {
		at = len(*kids)
	}
	node := NewChapter(name)
	if folder != name {
		node.Dir = folder
	}
	*kids = slices.Insert(*kids, at, node)
	if err := p.WriteMeta(); err != nil {
		restore()
		os.Remove(dir)
		return "", err
	}
	return path, nil
}

// AddScene creates an empty scene inside a chapter at position at (or last).
func (p *Project) AddScene(chapter string, at int, name string) (SceneRef, error) {
	kids := p.Meta.kids(chapter)
	if chapter == "" || kids == nil {
		return SceneRef{}, errors.New("a scene must be added inside a chapter")
	}
	if err := p.sceneNameFree(*kids, name, -1); err != nil {
		return SceneRef{}, err
	}
	ref := SceneRef{chapter, p.freeFile(chapter, *kids, FileStem(name), -1)}
	path := p.SceneFilePath(ref)
	if err := storage.WriteFileAtomic(path, nil, 0o644); err != nil {
		return SceneRef{}, err
	}
	restore := p.snapshot()
	if at < 0 || at > len(*kids) {
		at = len(*kids)
	}
	*kids = slices.Insert(*kids, at, Node{Name: name, File: ref.Scene})
	if err := p.WriteMeta(); err != nil {
		restore()
		os.Remove(path)
		return SceneRef{}, err
	}
	return ref, nil
}

// Rename renames a chapter (ref.Scene == "") or a scene and returns the new
// reference. A chapter's folder (and so every path beneath it) changes with it.
func (p *Project) Rename(ref SceneRef, name string) (SceneRef, error) {
	if ref.Scene == "" {
		return p.renameChapter(ref, name)
	}
	return p.renameScene(ref, name)
}

func (p *Project) renameChapter(ref SceneRef, name string) (SceneRef, error) {
	parent, i := p.Meta.IndexOf(ref)
	if i < 0 {
		return ref, fmt.Errorf("no chapter %q", ref.Chapter)
	}
	kids := p.Meta.kids(parent)
	old := (*kids)[i].Name
	if old == name {
		return ref, nil
	}
	if err := p.chapterNameFree(*kids, name, i); err != nil {
		return ref, err
	}
	nw := SceneRef{Chapter: JoinPath(parent, name)}
	parentFolder, ok := p.Meta.DirPath(parent)
	if !ok {
		return ref, fmt.Errorf("no chapter %q", parent)
	}
	oldFolder := (*kids)[i].Folder()
	newFolder := p.freeDir(*kids, parentFolder, FolderNameFor(name), i)
	from := ChapterDir(p.Root, JoinPath(parentFolder, oldFolder))
	to := ChapterDir(p.Root, JoinPath(parentFolder, newFolder))
	renameFolder := newFolder != oldFolder
	if renameFolder {
		if !strings.EqualFold(oldFolder, newFolder) && exists(to) {
			return ref, fmt.Errorf("%s already exists", to)
		}
		if err := os.Rename(from, to); err != nil {
			return ref, err
		}
	}
	restore := p.snapshot()
	(*kids)[i].Name = name
	(*kids)[i].Dir = ""
	if newFolder != name {
		(*kids)[i].Dir = newFolder
	}
	if l := p.Meta.LastOpened; l != nil {
		l.Chapter = Rebase(l.Chapter, ref.Chapter, nw.Chapter)
	}
	if err := p.WriteMeta(); err != nil {
		restore()
		if renameFolder {
			os.Rename(to, from)
		}
		return ref, err
	}
	return nw, nil
}

// renameScene renames the scene; its file is renamed to match (with a _2, _3...
// suffix if that stem is taken).
func (p *Project) renameScene(old SceneRef, name string) (SceneRef, error) {
	kids := p.Meta.kids(old.Chapter)
	if kids == nil {
		return old, fmt.Errorf("no chapter %q", old.Chapter)
	}
	si := indexScene(*kids, old.Scene)
	if si < 0 {
		return old, fmt.Errorf("no scene %q in %q", old.Scene, old.Chapter)
	}
	if (*kids)[si].Name == name {
		return old, nil
	}
	if err := p.sceneNameFree(*kids, name, si); err != nil {
		return old, err
	}
	nw := SceneRef{old.Chapter, p.freeFile(old.Chapter, *kids, FileStem(name), si)}
	if nw != old {
		if err := os.Rename(p.SceneFilePath(old), p.SceneFilePath(nw)); err != nil {
			return old, err
		}
	}
	restore := p.snapshot()
	(*kids)[si] = Node{Name: name, File: nw.Scene}
	if l := p.Meta.LastOpened; l != nil && *l == old {
		*l = nw
	}
	if err := p.WriteMeta(); err != nil {
		restore()
		if nw != old {
			os.Rename(p.SceneFilePath(nw), p.SceneFilePath(old))
		}
		return old, err
	}
	return nw, nil
}

// Delete removes a scene, or a chapter that has nothing in it.
func (p *Project) Delete(ref SceneRef) error {
	if ref.Scene == "" {
		return p.deleteChapter(ref)
	}
	return p.deleteScene(ref)
}

func (p *Project) deleteScene(ref SceneRef) error {
	kids := p.Meta.kids(ref.Chapter)
	if kids == nil {
		return fmt.Errorf("no chapter %q", ref.Chapter)
	}
	si := indexScene(*kids, ref.Scene)
	if si < 0 {
		return fmt.Errorf("no scene %q in %q", ref.Scene, ref.Chapter)
	}
	path := p.SceneFilePath(ref)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	restore := p.snapshot()
	*kids = slices.Delete(*kids, si, si+1)
	if l := p.Meta.LastOpened; l != nil && *l == ref {
		p.Meta.LastOpened = nil
	}
	if err := p.WriteMeta(); err != nil {
		restore()
		storage.WriteFileAtomic(path, data, 0o644)
		return err
	}
	return nil
}

func (p *Project) deleteChapter(ref SceneRef) error {
	parent, i := p.Meta.IndexOf(ref)
	if i < 0 {
		return fmt.Errorf("no chapter %q", ref.Chapter)
	}
	kids := p.Meta.kids(parent)
	if len((*kids)[i].Kids) > 0 {
		return fmt.Errorf("chapter %q is not empty: delete its contents first", BaseName(ref.Chapter))
	}
	dir := p.ChapterFolder(ref.Chapter)
	if err := os.Remove(dir); err != nil { // fails if the folder holds anything
		return err
	}
	restore := p.snapshot()
	*kids = slices.Delete(*kids, i, i+1)
	if err := p.WriteMeta(); err != nil {
		restore()
		os.Mkdir(dir, 0o755)
		return err
	}
	return nil
}

// move puts ref at position dstIndex inside the chapter dstParent ("" = project
// level, chapters only) and returns its new reference. Within one chapter only
// the metadata changes; between chapters the file or folder moves too.
func (p *Project) move(ref SceneRef, dstParent string, dstIndex int) (SceneRef, error) {
	srcParent, si := p.Meta.IndexOf(ref)
	if si < 0 {
		return ref, errors.New("item not found")
	}
	srcKids := p.Meta.kids(srcParent)
	node := (*srcKids)[si]
	if p.Meta.kids(dstParent) == nil {
		return ref, fmt.Errorf("no chapter %q", dstParent)
	}
	if dstParent == "" && !node.IsChapter {
		return ref, errors.New("a scene must be inside a chapter")
	}

	if srcParent == dstParent { // reorder only
		restore := p.snapshot()
		*srcKids = slices.Delete(*srcKids, si, si+1)
		*srcKids = slices.Insert(*srcKids, min(max(dstIndex, 0), len(*srcKids)), node)
		if err := p.WriteMeta(); err != nil {
			restore()
			return ref, err
		}
		return ref, nil
	}

	newRef := ref
	var undoFS func()
	if node.IsChapter {
		if dstParent == ref.Chapter || strings.HasPrefix(dstParent, ref.Chapter+"/") {
			return ref, errors.New("a chapter cannot be moved into itself")
		}
		if Depth(dstParent)+height(node) > MaxDepth {
			return ref, fmt.Errorf("chapters can be nested at most %d levels deep", MaxDepth)
		}
		if err := p.chapterNameFree(*p.Meta.kids(dstParent), node.Name, -1); err != nil {
			return ref, err
		}
		newRef = SceneRef{Chapter: JoinPath(dstParent, node.Name)}
		dstFolder, ok := p.Meta.DirPath(dstParent)
		if !ok {
			return ref, fmt.Errorf("no chapter %q", dstParent)
		}
		dstKids := *p.Meta.kids(dstParent)
		newFolder := p.freeDir(dstKids, dstFolder, node.Folder(), -1)
		node.Dir = ""
		if newFolder != node.Name {
			node.Dir = newFolder
		}
		from, to := p.ChapterFolder(ref.Chapter), ChapterDir(p.Root, JoinPath(dstFolder, newFolder))
		if exists(to) {
			return ref, fmt.Errorf("%s already exists", to)
		}
		if err := os.Rename(from, to); err != nil {
			return ref, err
		}
		undoFS = func() { os.Rename(to, from) }
	} else {
		// A name clash in the target chapter is allowed: the file gets a suffix
		// (Intro_2.txt) while the scene keeps its name in the metadata.
		node.File = p.freeFile(dstParent, *p.Meta.kids(dstParent), FileStem(node.Name), -1)
		newRef = SceneRef{dstParent, node.File}
		from, to := p.SceneFilePath(ref), p.SceneFilePath(newRef)
		if err := os.Rename(from, to); err != nil {
			return ref, err
		}
		undoFS = func() { os.Rename(to, from) }
	}

	restore := p.snapshot()
	*srcKids = slices.Delete(*srcKids, si, si+1)
	dst := p.Meta.kids(dstParent) // look it up again: the removal may have shifted things
	*dst = slices.Insert(*dst, min(max(dstIndex, 0), len(*dst)), node)
	if l := p.Meta.LastOpened; l != nil {
		if node.IsChapter {
			l.Chapter = Rebase(l.Chapter, ref.Chapter, newRef.Chapter)
		} else if *l == ref {
			*l = newRef
		}
	}
	if err := p.WriteMeta(); err != nil {
		restore()
		undoFS()
		return ref, err
	}
	return newRef, nil
}

// Step moves an item one place up (d = -1) or down (d = +1) among its siblings.
// A scene at the edge of its chapter hops into the neighbouring chapter (last
// place going up, first going down). ErrNoMove means it cannot move.
func (p *Project) Step(ref SceneRef, d int) (SceneRef, error) {
	parent, i := p.Meta.IndexOf(ref)
	if i < 0 {
		return ref, errors.New("item not found")
	}
	kids := *p.Meta.kids(parent)
	if j := i + d; j >= 0 && j < len(kids) {
		return p.move(ref, parent, j)
	}
	if ref.Scene == "" {
		return ref, ErrNoMove
	}
	gp := ParentPath(parent)
	gkids := *p.Meta.kids(gp)
	for k := indexChapter(gkids, BaseName(parent)) + d; k >= 0 && k < len(gkids); k += d {
		if !gkids[k].IsChapter {
			continue
		}
		at := 0
		if d < 0 {
			at = len(gkids[k].Kids)
		}
		return p.move(ref, JoinPath(gp, gkids[k].Name), at)
	}
	return ref, ErrNoMove
}

// Indent makes the item the last child of the chapter just before it.
func (p *Project) Indent(ref SceneRef) (SceneRef, error) {
	parent, i := p.Meta.IndexOf(ref)
	if i < 0 {
		return ref, errors.New("item not found")
	}
	kids := *p.Meta.kids(parent)
	if i == 0 || !kids[i-1].IsChapter {
		return ref, ErrNoMove
	}
	return p.move(ref, JoinPath(parent, kids[i-1].Name), len(kids[i-1].Kids))
}

// Outdent moves the item out of its chapter, to just after that chapter.
func (p *Project) Outdent(ref SceneRef) (SceneRef, error) {
	container := ref.Chapter // the chapter the item sits in
	if ref.Scene == "" {
		container = ParentPath(ref.Chapter)
	}
	if container == "" { // a top-level chapter has nowhere to go
		return ref, ErrNoMove
	}
	gp := ParentPath(container)
	if gp == "" && ref.Scene != "" { // scenes cannot sit at project level
		return ref, ErrNoMove
	}
	_, ci := p.Meta.IndexOf(SceneRef{Chapter: container})
	return p.move(ref, gp, ci+1)
}
