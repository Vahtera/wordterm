package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Vahtera/wordterm/internal/importer"
	"github.com/Vahtera/wordterm/internal/project"
)

func write(t *testing.T, files map[string]string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "book.epub")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for n, s := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}

// An EPUB 2 book as other programs make them: NCX only, a title page, a
// chapter split over two files, and an anchor inside a file.
func TestLoadForeignEPUB2(t *testing.T) {
	name := write(t, map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="O/b.opf"/></rootfiles></container>`,
		"O/b.opf": `<package><metadata><title>Book</title><creator>Me</creator></metadata><manifest>
<item id="n" href="t.ncx" media-type="application/x-dtbncx+xml"/>
<item id="a" href="a.html"/><item id="b" href="b%20b.html"/><item id="c" href="c.html"/></manifest>
<spine toc="n"><itemref idref="a"/><itemref idref="b"/><itemref idref="c"/></spine></package>`,
		"O/t.ncx": `<ncx><navMap>
<navPoint><navLabel><text>One</text></navLabel><content src="b%20b.html"/></navPoint>
<navPoint><navLabel><text>Two</text></navLabel><content src="c.html#two"/></navPoint></navMap></ncx>`,
		"O/a.html":   `<html><body><h1>Book</h1></body></html>`,
		"O/b b.html": `<html><head><style>p{}</style></head><body><h2>One</h2><p>Hello&nbsp;<em>there</em>,<br>friend.</p><hr/></body></html>`,
		"O/c.html":   `<html><body><p>still one</p><h2 id="two">Two</h2><p>last</p></body></html>`,
	})
	res, err := Load(name)
	if err != nil {
		t.Fatal(err)
	}
	if res.Root.Title != "Book" || res.Author != "Me" || len(res.Root.Children) != 2 {
		t.Fatalf("%+v %+v", res, res.Root)
	}
	one, two := res.Root.Children[0], res.Root.Children[1]
	if got, want := one.Children[0].Text, "Hello\u00a0there,\nfriend.\n* * *\nstill one"; got != want {
		t.Errorf("one: %q, want %q", got, want)
	}
	if got := two.Children[0].Text; got != "last" {
		t.Errorf("two: %q", got)
	}
	if len(res.Warnings) != 1 {
		t.Errorf("warnings: %v", res.Warnings)
	}
}

func TestRoundTrip(t *testing.T) {
	parent := t.TempDir()
	dir, err := project.Create(parent, "Novel", "Anna & Co", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	text := "He said <no> & left.\n\n***\n\nIt was *very* **late**, 2 * 3 * 4.\n"
	if err := os.WriteFile(p.SceneFilePath(project.SceneRef{Chapter: "Chapter1", Scene: "Scene1"}), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	sub, err := p.AddChapter("Chapter1", -1, "What? Now")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.AddScene(sub, -1, "Why?"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.AddChapter("", -1, "Empty"); err != nil {
		t.Fatal(err)
	}

	data, err := p.ExportEPUB("en")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data[30:]), "mimetypeapplication/epub+zip") {
		t.Error("mimetype must be the first, uncompressed entry")
	}
	book := filepath.Join(parent, "n.epub")
	os.WriteFile(book, data, 0o644)
	res, err := Load(book)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("warnings: %v", res.Warnings)
	}
	rep, err := importer.Write(res, t.TempDir(), importer.Options{Name: res.Root.Title, Author: res.Author})
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.Load(rep.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := p.ExportMarkdown()
	b, _ := got.ExportMarkdown()
	if a != b || got.Meta.Author != "Anna & Co" {
		t.Errorf("round trip differs:\n%s\n---\n%s", a, b)
	}

	if _, err := p.ExportChapterEPUB("Chapter1", ""); err != nil {
		t.Error(err)
	}
}
