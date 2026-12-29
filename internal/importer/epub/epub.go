// Package epub reads an EPUB 2 or 3 book as a manuscript, as plain text.
//
// The table of contents decides the structure: a top-level entry is a chapter,
// an entry with entries below it a sub-chapter, any other entry a scene. Books
// made by Wordterm say which entry is which, and keep their italic and bold as
// *word* and **word**.
package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/Vahtera/wordterm/internal/importer/tree"
)

// maxFile limits how much of one file inside the book is read.
const maxFile = 32 << 20

type pkg struct {
	Titles   []string `xml:"metadata>title"`
	Creators []string `xml:"metadata>creator"`
	Metas    []struct {
		Name    string `xml:"name,attr"`
		Content string `xml:"content,attr"`
	} `xml:"metadata>meta"`
	Manifest []struct {
		ID         string `xml:"id,attr"`
		Href       string `xml:"href,attr"`
		Type       string `xml:"media-type,attr"`
		Properties string `xml:"properties,attr"`
	} `xml:"manifest>item"`
	Spine struct {
		Toc  string `xml:"toc,attr"`
		Refs []struct {
			ID string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

// entry is one line of the table of contents.
type entry struct {
	title, file, frag string
	chapter, scene    bool // set only by Wordterm's own books
	kids              []*entry

	text   []string // paragraphs that belong to this entry
	placed bool     // its position was found in the book
}

type book struct {
	files map[string]*zip.File
}

func (b *book) read(name string) ([]byte, error) {
	f := b.files[name]
	if f == nil {
		return nil, fmt.Errorf("%s is missing from the book", name)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err == nil && len(data) > maxFile {
		err = fmt.Errorf("%s is too large", name)
	}
	return data, err
}

func decoder(data []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict, d.Entity = false, xml.HTMLEntity
	return d
}

func (b *book) unmarshal(name string, v any) error {
	data, err := b.read(name)
	if err != nil {
		return err
	}
	if err := decoder(data).Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// resolve turns a link found in the file from into a file name and fragment.
func resolve(from, href string) (file, frag string) {
	href, frag, _ = strings.Cut(href, "#")
	if h, err := url.PathUnescape(href); err == nil {
		href = h
	}
	if href == "" {
		return from, frag
	}
	return path.Join(path.Dir(from), href), frag
}

// Load reads the book in the file named name.
func Load(name string) (*tree.Result, error) {
	z, err := zip.OpenReader(name)
	if err != nil {
		return nil, fmt.Errorf("not an ePub file: %w", err)
	}
	defer z.Close()
	b := &book{files: map[string]*zip.File{}}
	for _, f := range z.File {
		b.files[f.Name] = f
	}

	var container struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := b.unmarshal("META-INF/container.xml", &container); err != nil {
		return nil, err
	}
	if len(container.Roots) == 0 {
		return nil, errors.New("the book names no content file")
	}
	opfName := container.Roots[0].Path
	var p pkg
	if err := b.unmarshal(opfName, &p); err != nil {
		return nil, err
	}

	ours := false
	for _, m := range p.Metas {
		ours = ours || m.Name == "generator" && m.Content == "Wordterm"
	}
	hrefs := map[string]string{}
	navFile, ncxFile := "", ""
	for _, it := range p.Manifest {
		file, _ := resolve(opfName, it.Href)
		hrefs[it.ID] = file
		if strings.Contains(" "+it.Properties+" ", " nav ") {
			navFile = file
		}
		if it.ID == p.Spine.Toc || it.Type == "application/x-dtbncx+xml" {
			ncxFile = file
		}
	}
	var spine []string
	for _, ref := range p.Spine.Refs {
		if f := hrefs[ref.ID]; f != "" && f != navFile {
			spine = append(spine, f)
		}
	}
	if len(spine) == 0 {
		return nil, errors.New("the book has no pages")
	}
	if err := b.checkEncryption(spine); err != nil {
		return nil, err
	}

	var toc []*entry
	if navFile != "" {
		data, err := b.read(navFile)
		if err != nil {
			return nil, err
		}
		toc = parseNav(navFile, data)
	}
	if len(toc) == 0 && ncxFile != "" {
		if toc, err = b.parseNCX(ncxFile); err != nil {
			return nil, err
		}
	}

	res := &tree.Result{}
	if len(toc) == 0 {
		res.Warnings = append(res.Warnings, "the book has no table of contents; each page became a chapter")
		for i, f := range spine {
			toc = append(toc, &entry{title: fmt.Sprintf("Chapter%d", i+1), file: f})
		}
	}

	// Walk the pages in reading order, giving each paragraph to the last
	// table of contents entry that was passed.
	starts := map[string][]*entry{}
	var index func([]*entry)
	index = func(es []*entry) {
		for _, e := range es {
			starts[e.file+"#"+e.frag] = append(starts[e.file+"#"+e.frag], e)
			index(e.kids)
		}
	}
	index(toc)

	var cur *entry
	front := false
	for _, file := range spine {
		data, err := b.read(file)
		if err != nil {
			return nil, err
		}
		begin := func(frag string) {
			key := file + "#" + frag
			for _, e := range starts[key] {
				e.placed, cur = true, e
			}
			delete(starts, key)
		}
		begin("")
		err = paragraphs(data, ours, begin, func(text string, heading bool) {
			switch {
			case cur == nil:
				front = true
			case heading && len(cur.text) == 0 && sameTitle(text, cur.title):
				// the entry's own heading
			default:
				cur.text = append(cur.text, text)
			}
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	for _, es := range starts {
		for _, e := range es {
			res.Warnings = append(res.Warnings, fmt.Sprintf("contents entry %q points to a place that was not found", e.title))
		}
	}
	if front && !ours {
		res.Warnings = append(res.Warnings, "text before the first contents entry (title page and the like) was not imported")
	}

	root := &tree.Node{Folder: true}
	if len(p.Titles) > 0 {
		root.Title = strings.TrimSpace(p.Titles[0])
	}
	for _, e := range toc {
		if n := convert(e, ours, true); n != nil {
			root.Children = append(root.Children, n)
		}
	}
	res.Root = root
	var authors []string
	for _, c := range p.Creators {
		if c = strings.TrimSpace(c); c != "" {
			authors = append(authors, c)
		}
	}
	res.Author = strings.Join(authors, ", ")
	return res, nil
}

// convert turns a contents entry into a chapter or scene (nil = nothing in it).
func convert(e *entry, ours, top bool) *tree.Node {
	text := strings.Join(e.text, "\n")
	chapter := top || len(e.kids) > 0
	if ours {
		chapter = e.chapter || !e.scene
	}
	if !chapter {
		return &tree.Node{Title: e.title, Text: text}
	}
	n := &tree.Node{Title: e.title, Folder: true}
	if text != "" {
		title := e.title
		if len(e.kids) > 0 {
			title = "contents"
		}
		n.Children = append(n.Children, &tree.Node{Title: title, Text: text})
	}
	for _, k := range e.kids {
		if c := convert(k, ours, false); c != nil {
			n.Children = append(n.Children, c)
		}
	}
	if len(n.Children) == 0 && !ours {
		return nil // a cover or divider page
	}
	return n
}

func sameTitle(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// checkEncryption refuses a book whose text is encrypted (DRM). Encrypted
// fonts, which many books have, do not matter.
func (b *book) checkEncryption(spine []string) error {
	if b.files["META-INF/encryption.xml"] == nil {
		return nil
	}
	data, err := b.read("META-INF/encryption.xml")
	if err != nil {
		return err
	}
	locked := map[string]bool{}
	d := decoder(data)
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		if s, ok := tok.(xml.StartElement); ok && s.Name.Local == "CipherReference" {
			f, _ := resolve("", attr(s, "URI"))
			locked[f] = true
		}
	}
	for _, f := range spine {
		if locked[f] {
			return errors.New("the book's text is encrypted (DRM) and cannot be imported")
		}
	}
	return nil
}

func attr(s xml.StartElement, name string) string {
	for _, a := range s.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// parseNav reads the table of contents of an EPUB 3 navigation document.
func parseNav(file string, data []byte) []*entry {
	d := decoder(data)
	root := &entry{}
	stack := []*entry{root}
	var label strings.Builder
	inToc, inLabel := 0, false
	for {
		tok, err := d.Token()
		if err != nil {
			return root.kids
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			switch {
			case name == "nav":
				if inToc > 0 || attr(t, "type") == "toc" {
					inToc++
				}
			case inToc == 0:
			case name == "li":
				class := attr(t, "class")
				e := &entry{chapter: class == "wt-chapter", scene: class == "wt-scene"}
				top := stack[len(stack)-1]
				top.kids = append(top.kids, e)
				stack = append(stack, e)
			case (name == "a" || name == "span") && !inLabel && len(stack) > 1 && stack[len(stack)-1].title == "":
				inLabel = true
				label.Reset()
				if href := attr(t, "href"); href != "" {
					e := stack[len(stack)-1]
					e.file, e.frag = resolve(file, href)
				}
			}
		case xml.CharData:
			if inLabel {
				label.Write(t)
			}
		case xml.EndElement:
			switch name := t.Name.Local; {
			case name == "nav" && inToc > 0:
				inToc--
			case inToc == 0:
			case name == "li" && len(stack) > 1:
				stack = stack[:len(stack)-1]
			case (name == "a" || name == "span") && inLabel:
				inLabel = false
				stack[len(stack)-1].title = strings.Join(strings.Fields(label.String()), " ")
			}
		}
	}
}

type navPoint struct {
	Label   string `xml:"navLabel>text"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Points []navPoint `xml:"navPoint"`
}

// parseNCX reads the table of contents of an EPUB 2 book.
func (b *book) parseNCX(file string) ([]*entry, error) {
	var ncx struct {
		Points []navPoint `xml:"navMap>navPoint"`
	}
	if err := b.unmarshal(file, &ncx); err != nil {
		return nil, err
	}
	var walk func([]navPoint) []*entry
	walk = func(ps []navPoint) (out []*entry) {
		for _, p := range ps {
			e := &entry{title: strings.Join(strings.Fields(p.Label), " "), kids: walk(p.Points)}
			e.file, e.frag = resolve(file, p.Content.Src)
			out = append(out, e)
		}
		return out
	}
	return walk(ncx.Points), nil
}

var (
	spaces  = regexp.MustCompile(`[ \t\r\n]+`)
	heading = regexp.MustCompile(`^h[1-6]$`)
	blocks  = map[string]bool{"p": true, "div": true, "li": true, "blockquote": true, "tr": true,
		"section": true, "article": true, "body": true, "ul": true, "ol": true, "table": true, "pre": true}
)

// paragraphs calls text for every paragraph of a page, and at for every
// element id, in reading order. With marks, italic and bold are kept.
func paragraphs(data []byte, marks bool, at func(id string), text func(s string, isHeading bool)) error {
	d := decoder(data)
	var b strings.Builder
	isHeading := false
	skip := 0
	flush := func() {
		s := strings.Trim(spaces.ReplaceAllString(b.String(), " "), " ")
		b.Reset()
		if s != "" {
			text(s, isHeading)
		}
	}
	mark := func(name string) {
		if marks && name == "em" {
			b.WriteString("*")
		}
		if marks && name == "strong" {
			b.WriteString("**")
		}
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			flush()
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if skip > 0 || name == "head" || name == "script" || name == "style" || name == "nav" {
				skip++
				continue
			}
			if blocks[name] || heading.MatchString(name) || name == "br" || name == "hr" {
				flush()
				isHeading = heading.MatchString(name)
			}
			if id := attr(t, "id"); id != "" {
				flush()
				at(id)
			}
			if name == "hr" {
				text("* * *", false)
			}
			mark(name)
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if skip > 0 {
				skip--
				continue
			}
			mark(name)
			if blocks[name] || heading.MatchString(name) {
				flush()
				isHeading = false
			}
		case xml.CharData:
			if skip == 0 {
				b.Write(t)
			}
		}
	}
}
