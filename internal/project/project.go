package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Vahtera/wordterm/internal/storage"
)

// FormatVersion is the newest project format this build understands.
// Version 1: chapters contain scenes only. Version 2: chapters may contain
// other chapters. Version 3: chapter display names may differ from folder names.
const FormatVersion = 3

// MaxDepth is how many chapter levels may be nested (Windows paths get long).
const MaxDepth = 5

// SceneRef identifies a scene, or a chapter when Scene is empty.
// Chapter is the chapter's path: names joined by "/", e.g. "Part 1/Chapter 2".
// Names cannot contain "/", so the path is unique and is also the folder path.
// Scene is the scene's File key inside that chapter.
type SceneRef struct {
	Chapter string `json:"chapter"`
	Scene   string `json:"scene"`
}

// Node is an entry in the project: a chapter (a folder, holding Kids) or a
// scene (a .txt file). Name is what the user sees; for a scene, File is the file
// stem in its chapter's folder. They differ only when a move had to avoid a
// name clash, e.g. Name "Intro", File "Intro_2".
type Node struct {
	IsChapter bool
	Name      string
	File      string // scenes only
	Dir       string // chapters only: folder name when it differs from Name
	Kids      []Node // chapters only: scenes and sub-chapters, in order
}

func NewScene(name string) Node { return Node{Name: name, File: name} }

func NewChapter(name string, kids ...Node) Node {
	return Node{IsChapter: true, Name: name, Kids: kids}
}

// Folder is the physical directory name of a chapter.
func (n Node) Folder() string {
	if n.Dir != "" {
		return n.Dir
	}
	return n.Name
}

// JSON forms: a scene is a plain string (Name == File) or {"name","file"};
// a chapter is {"name","children":[...]} (version 2) or {"name","scenes":[...]} (version 1).
func (n Node) MarshalJSON() ([]byte, error) {
	if n.IsChapter {
		kids := n.Kids
		if kids == nil {
			kids = []Node{}
		}
		return json.Marshal(struct {
			Name     string `json:"name"`
			Dir      string `json:"dir,omitempty"`
			Children []Node `json:"children"`
		}{n.Name, n.Dir, kids})
	}
	if n.File == "" || n.File == n.Name {
		return json.Marshal(n.Name)
	}
	return json.Marshal(struct {
		Name string `json:"name"`
		File string `json:"file"`
	}{n.Name, n.File})
}

func (n *Node) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*n = Node{Name: s, File: s}
		return nil
	}
	var o struct {
		Name     string `json:"name"`
		File     string `json:"file"`
		Children []Node `json:"children"`
		Scenes   []Node `json:"scenes"` // version 1 chapters
		Dir      string `json:"dir"`    // version 3 folder override
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return err
	}
	if o.File != "" {
		*n = Node{Name: o.Name, File: o.File}
		return nil
	}
	*n = Node{IsChapter: true, Name: o.Name, Dir: o.Dir, Kids: append(o.Children, o.Scenes...)}
	if n.Dir == n.Name {
		n.Dir = ""
	}
	return nil
}

// Meta is the project metadata (the .json file). Chapters are the top-level
// chapters; scenes can only live inside chapters.
type Meta struct {
	Version    int       `json:"format_version"`
	Name       string    `json:"name"`
	Author     string    `json:"author"`
	AuthorInfo string    `json:"author_info"`
	LastOpened *SceneRef `json:"last_opened_scene,omitempty"`
	Chapters   []Node    `json:"chapters"`
}

func hasNesting(chapters []Node) bool {
	for _, c := range chapters {
		for _, k := range c.Kids {
			if k.IsChapter || hasNesting(k.Kids) {
				return true
			}
		}
	}
	return false
}

func hasDirs(nodes []Node) bool {
	for _, n := range nodes {
		if n.IsChapter && (n.Dir != "" && n.Dir != n.Name || hasDirs(n.Kids)) {
			return true
		}
	}
	return false
}

// MarshalJSON writes the oldest layout that can represent the project:
// version 1 for flat projects, version 2 for nested chapters, and version 3
// when a chapter's physical folder differs from its display name.
func (m Meta) MarshalJSON() ([]byte, error) {
	dirs := hasDirs(m.Chapters)
	nested := dirs || hasNesting(m.Chapters)
	w := struct {
		Version    int       `json:"format_version"`
		Name       string    `json:"name"`
		Author     string    `json:"author"`
		AuthorInfo string    `json:"author_info"`
		LastOpened *SceneRef `json:"last_opened_scene,omitempty"`
		Chapters   []any     `json:"chapters"`
	}{Version: 1, Name: m.Name, Author: m.Author, AuthorInfo: m.AuthorInfo, LastOpened: m.LastOpened}
	if nested {
		w.Version = 2
	}
	if dirs {
		w.Version = 3
	}
	w.Chapters = make([]any, 0, len(m.Chapters))
	for _, c := range m.Chapters {
		if nested {
			w.Chapters = append(w.Chapters, c)
			continue
		}
		scenes := c.Kids
		if scenes == nil {
			scenes = []Node{}
		}
		w.Chapters = append(w.Chapters, struct {
			Name   string `json:"name"`
			Scenes []Node `json:"scenes"`
		}{c.Name, scenes})
	}
	return json.Marshal(w)
}

// Validate checks names, uniqueness (case-insensitively, for Windows and
// macOS filesystems), nesting depth and the format version.
func (m *Meta) Validate() error {
	if m.Version < 1 || m.Version > FormatVersion {
		return fmt.Errorf("unsupported project format version %d (supported: 1-%d)", m.Version, FormatVersion)
	}
	if err := ValidateName(m.Name); err != nil {
		return fmt.Errorf("project name: %w", err)
	}
	return validateKids(m.Chapters, "", true)
}

func validateKids(kids []Node, path string, root bool) error {
	chapters, folders, files := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, n := range kids {
		if n.IsChapter {
			if err := ValidateChapterName(n.Name); err != nil {
				return fmt.Errorf("chapter: %w", err)
			}
			if err := ValidateName(n.Folder()); err != nil {
				return fmt.Errorf("folder of chapter %q: %w", n.Name, err)
			}
			p := JoinPath(path, n.Name)
			if Depth(p) > MaxDepth {
				return fmt.Errorf("chapter %q is nested deeper than %d levels", p, MaxDepth)
			}
			if k := strings.ToLower(n.Name); chapters[k] {
				return fmt.Errorf("duplicate chapter %q", p)
			} else {
				chapters[k] = true
			}
			if k := strings.ToLower(n.Folder()); folders[k] {
				return fmt.Errorf("two chapters in %q use the folder %q", path, n.Folder())
			} else {
				folders[k] = true
			}
			if err := validateKids(n.Kids, p, false); err != nil {
				return err
			}
			continue
		}
		if root {
			return fmt.Errorf("scene %q must be inside a chapter", n.Name)
		}
		if err := ValidateDisplayName(n.Name); err != nil {
			return fmt.Errorf("scene in %q: %w", path, err)
		}
		if err := ValidateSceneFile(n.File); err != nil {
			return fmt.Errorf("scene file in %q: %w", path, err)
		}
		if k := strings.ToLower(n.File); files[k] {
			return fmt.Errorf("duplicate scene file %q in chapter %q", n.File, path)
		} else {
			files[k] = true
		}
	}
	return nil
}

// Project is a loaded project rooted at Root (normally the working copy).
type Project struct {
	Root     string
	MetaPath string
	Meta     Meta
}

// ChapterDir is the folder of the chapter at path ("" = the project folder).
func ChapterDir(root, path string) string { return filepath.Join(root, filepath.FromSlash(path)) }

// DirPath translates a logical chapter path (display names) into its physical
// folder path. The empty path denotes the project root.
func (m *Meta) DirPath(path string) (string, bool) {
	if path == "" {
		return "", true
	}
	var cur = m.Chapters
	var out []string
	for _, seg := range strings.Split(path, "/") {
		i := indexChapter(cur, seg)
		if i < 0 {
			return "", false
		}
		out = append(out, cur[i].Folder())
		cur = cur[i].Kids
	}
	return strings.Join(out, "/"), true
}

// ChapterFolder returns the physical folder for a logical chapter path.
func (p *Project) ChapterFolder(path string) string {
	folder, ok := p.Meta.DirPath(path)
	if !ok {
		return ChapterDir(p.Root, path)
	}
	return ChapterDir(p.Root, folder)
}

// SceneFilePath returns the physical file for a logical scene reference.
func (p *Project) SceneFilePath(r SceneRef) string {
	return filepath.Join(p.ChapterFolder(r.Chapter), r.Scene+".txt")
}

func SceneFile(root string, r SceneRef) string {
	return filepath.Join(ChapterDir(root, r.Chapter), r.Scene+".txt")
}

func findMeta(root string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var found []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			found = append(found, e.Name())
		}
	}
	switch len(found) {
	case 0:
		return "", errors.New("no project .json file found")
	case 1:
		return filepath.Join(root, found[0]), nil
	}
	return "", fmt.Errorf("several .json files found (%s); expected exactly one", strings.Join(found, ", "))
}

// IsProjectDir reports whether dir contains exactly one project .json file.
func IsProjectDir(dir string) bool {
	_, err := findMeta(dir)
	return err == nil
}

func verifyFiles(root string, kids []Node, logicalPath, folderPath string, missing *[]error) {
	for _, n := range kids {
		if n.IsChapter {
			lp := JoinPath(logicalPath, n.Name)
			fp := JoinPath(folderPath, n.Folder())
			if st, err := os.Stat(ChapterDir(root, fp)); err != nil || !st.IsDir() {
				*missing = append(*missing, fmt.Errorf("chapter folder missing: %s", fp))
				continue
			}
			verifyFiles(root, n.Kids, lp, fp, missing)
		} else if _, err := os.Stat(filepath.Join(ChapterDir(root, folderPath), n.File+".txt")); err != nil {
			*missing = append(*missing, fmt.Errorf("scene file missing: %s/%s.txt", folderPath, n.File))
		}
	}
}

// Load reads and validates the project in root and checks that every
// chapter folder and scene file exists. Nothing is modified.
func Load(root string) (*Project, error) {
	path, err := findMeta(root)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := &Project{Root: root, MetaPath: path}
	if err := json.Unmarshal(data, &p.Meta); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", filepath.Base(path), err)
	}
	if err := p.Meta.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	var missing []error
	verifyFiles(root, p.Meta.Chapters, "", "", &missing)
	if err := errors.Join(missing...); err != nil {
		return nil, err
	}
	return p, nil
}

// WriteMeta atomically writes the metadata file inside p.Root.
func (p *Project) WriteMeta() error {
	data, err := json.MarshalIndent(&p.Meta, "", "  ")
	if err != nil {
		return err
	}
	return storage.WriteFileAtomic(p.MetaPath, append(data, '\n'), 0o644)
}

// ReadScene returns the text of a scene (must be valid UTF-8).
func (p *Project) ReadScene(r SceneRef) (string, error) {
	data, err := os.ReadFile(p.SceneFilePath(r))
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%s/%s.txt is not valid UTF-8", r.Chapter, r.Scene)
	}
	return string(data), nil
}

// CountWords counts whitespace-separated words (Unicode whitespace).
func CountWords(s string) int { return len(strings.Fields(s)) }

// Counts returns word counts for the scene cur, for the chapter that holds it
// (including its sub-chapters) and for the whole project.
func (p *Project) Counts(cur SceneRef) (scene, chapter, total int, err error) {
	var walk func(kids []Node, path string) (int, error)
	walk = func(kids []Node, path string) (int, error) {
		sum := 0
		for _, n := range kids {
			if n.IsChapter {
				cp := JoinPath(path, n.Name)
				w, err := walk(n.Kids, cp)
				if err != nil {
					return 0, err
				}
				if cp == cur.Chapter {
					chapter = w
				}
				sum += w
				continue
			}
			txt, err := p.ReadScene(SceneRef{path, n.File})
			if err != nil {
				return 0, err
			}
			c := CountWords(txt)
			if path == cur.Chapter && n.File == cur.Scene {
				scene = c
			}
			sum += c
		}
		return sum, nil
	}
	total, err = walk(p.Meta.Chapters, "")
	if err != nil {
		return 0, 0, 0, err
	}
	return
}

// Create makes a new project directory parent/name with one chapter and
// one empty scene. It refuses to touch an existing directory.
func Create(parent, name, author, authorInfo string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return "", fmt.Errorf("destination %q is not an existing directory", parent)
	}
	dir := filepath.Join(parent, name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		if os.IsExist(err) {
			return "", fmt.Errorf("%s already exists; not overwriting", dir)
		}
		return "", err
	}
	fail := func(err error) (string, error) { os.RemoveAll(dir); return "", err }
	first := SceneRef{"Chapter1", "Scene1"}
	p := &Project{Root: dir, MetaPath: filepath.Join(dir, name+".json"), Meta: Meta{
		Version: FormatVersion, Name: name, Author: author, AuthorInfo: authorInfo,
		LastOpened: &first, Chapters: []Node{NewChapter(first.Chapter, NewScene(first.Scene))},
	}}
	if err := os.Mkdir(filepath.Join(dir, first.Chapter), 0o755); err != nil {
		return fail(err)
	}
	if err := storage.WriteFileAtomic(SceneFile(dir, first), nil, 0o644); err != nil {
		return fail(err)
	}
	if err := p.WriteMeta(); err != nil {
		return fail(err)
	}
	return dir, nil
}
