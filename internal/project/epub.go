package project

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"regexp"
	"strings"
	"time"
)

// ExportEPUB compiles the entire project into an EPUB 3 book. language is a
// BCP 47 tag such as "en" or "fi" ("" = undetermined).
func (p *Project) ExportEPUB(language string) ([]byte, error) {
	return p.epub(p.Meta.Name, language, p.Meta.Chapters, "")
}

// ExportChapterEPUB compiles one chapter, with its sub-chapters, into a book.
func (p *Project) ExportChapterEPUB(chapterPath, language string) ([]byte, error) {
	parent, idx := p.Meta.IndexOf(SceneRef{Chapter: chapterPath})
	if idx < 0 {
		return nil, fmt.Errorf("chapter %q not found", chapterPath)
	}
	node := (*p.Meta.kids(parent))[idx]
	return p.epub(node.Name, language, []Node{node}, parent)
}

type tocEntry struct {
	name, href string
	chapter    bool
	kids       []*tocEntry
}

type epubBuilder struct {
	p *Project
	n int // last used section number
}

// EPUB readers ignore nothing they are given: text must be valid XML.
func xmlText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 && r != '\t' && r != '\n' || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, s)
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

var (
	sceneBreak = regexp.MustCompile(`^(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|#)$`)
	strongRe   = regexp.MustCompile(`\*\*([^*\s](?:[^*]*[^*\s])?)\*\*`)
	emRe       = regexp.MustCompile(`\*([^*\s](?:[^*]*[^*\s])?)\*`)
)

// sceneXHTML turns scene text into one paragraph per non-empty line. *word*
// and **word** become italic and bold, a line such as "***" a scene break.
func sceneXHTML(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case sceneBreak.MatchString(line):
			fmt.Fprintf(&b, "<p class=\"break\">%s</p>\n", xmlText(line))
		default:
			s := strongRe.ReplaceAllString(xmlText(line), "<strong>$1</strong>")
			fmt.Fprintf(&b, "<p>%s</p>\n", emRe.ReplaceAllString(s, "<em>$1</em>"))
		}
	}
	return b.String()
}

func (e *epubBuilder) section(out *strings.Builder, file string, n Node, path string, level int) (*tocEntry, error) {
	e.n++
	id := fmt.Sprintf("s%d", e.n)
	entry := &tocEntry{name: n.Name, href: file + "#" + id, chapter: n.IsChapter}
	class := "scene"
	if n.IsChapter {
		class = "chapter"
	}
	h := min(level, 6)
	fmt.Fprintf(out, "<section class=\"%s\" id=\"%s\">\n<h%d>%s</h%d>\n", class, id, h, xmlText(n.Name), h)
	if n.IsChapter {
		for _, k := range n.Kids {
			sub, err := e.section(out, file, k, JoinPath(path, n.Name), level+1)
			if err != nil {
				return nil, err
			}
			entry.kids = append(entry.kids, sub)
		}
	} else {
		txt, err := e.p.ReadScene(SceneRef{Chapter: path, Scene: n.File})
		if err != nil {
			return nil, err
		}
		out.WriteString(sceneXHTML(txt))
	}
	out.WriteString("</section>\n")
	return entry, nil
}

func xhtmlPage(lang, title, body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="` + lang + `" lang="` + lang + `">
<head>
<title>` + xmlText(title) + `</title>
<link rel="stylesheet" type="text/css" href="style.css"/>
</head>
<body>
` + body + `</body>
</html>
`
}

const epubCSS = `h1, h2, h3, h4, h5, h6 { text-align: center; }
p { margin: 0; text-indent: 1.4em; }
h1 + p, h2 + p, h3 + p, h4 + p, h5 + p, h6 + p, p.break + p { text-indent: 0; }
p.break { margin: 1em 0; text-align: center; text-indent: 0; }
.title, .author { text-align: center; text-indent: 0; }
`

func navList(b *strings.Builder, entries []*tocEntry) {
	b.WriteString("<ol>\n")
	for _, e := range entries {
		class := "wt-scene"
		if e.chapter {
			class = "wt-chapter"
		}
		fmt.Fprintf(b, "<li class=\"%s\"><a href=\"%s\">%s</a>", class, e.href, xmlText(e.name))
		if len(e.kids) > 0 {
			b.WriteString("\n")
			navList(b, e.kids)
		}
		b.WriteString("</li>\n")
	}
	b.WriteString("</ol>\n")
}

// ncxPoints writes the EPUB 2 table of contents, which older readers use.
func ncxPoints(b *strings.Builder, entries []*tocEntry, order *int) {
	for _, e := range entries {
		*order++
		fmt.Fprintf(b, "<navPoint id=\"n%d\" playOrder=\"%d\"><navLabel><text>%s</text></navLabel><content src=\"%s\"/>\n",
			*order, *order, xmlText(e.name), e.href)
		ncxPoints(b, e.kids, order)
		b.WriteString("</navPoint>\n")
	}
}

func (p *Project) epub(title, language string, nodes []Node, path string) ([]byte, error) {
	if len(nodes) == 0 {
		return nil, fmt.Errorf("nothing to export: the project has no chapters")
	}
	if language == "" {
		language = "und"
	}
	lang := xmlText(language)

	e := &epubBuilder{p: p}
	var toc []*tocEntry
	var files, bodies []string
	for i, n := range nodes {
		file := fmt.Sprintf("chapter%03d.xhtml", i+1)
		var out strings.Builder
		entry, err := e.section(&out, file, n, path, 1)
		if err != nil {
			return nil, err
		}
		toc = append(toc, entry)
		files, bodies = append(files, file), append(bodies, out.String())
	}

	// The same project always gets the same identifier, so readers treat a
	// new export as a new edition of the same book.
	sum := sha1.Sum([]byte("wordterm\x00" + title + "\x00" + p.Meta.Author))
	sum[6], sum[8] = sum[6]&0x0f|0x50, sum[8]&0x3f|0x80
	uid := fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])

	titlePage := "<h1 class=\"title\">" + xmlText(title) + "</h1>\n"
	creator := ""
	if p.Meta.Author != "" {
		titlePage += "<p class=\"author\">" + xmlText(p.Meta.Author) + "</p>\n"
		creator = "<dc:creator>" + xmlText(p.Meta.Author) + "</dc:creator>\n"
	}

	var manifest, spine, nav, ncx strings.Builder
	spine.WriteString("<itemref idref=\"title\"/>\n")
	for i, f := range files {
		fmt.Fprintf(&manifest, "<item id=\"c%d\" href=\"%s\" media-type=\"application/xhtml+xml\"/>\n", i+1, f)
		fmt.Fprintf(&spine, "<itemref idref=\"c%d\"/>\n", i+1)
	}
	nav.WriteString("<nav epub:type=\"toc\" id=\"toc\">\n<h1>Contents</h1>\n")
	navList(&nav, toc)
	nav.WriteString("</nav>\n")
	order := 0
	ncxPoints(&ncx, toc, &order)

	opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="uid">` + uid + `</dc:identifier>
<dc:title>` + xmlText(title) + `</dc:title>
<dc:language>` + lang + `</dc:language>
` + creator + `<meta property="dcterms:modified">` + time.Now().UTC().Format("2006-01-02T15:04:05Z") + `</meta>
<meta name="generator" content="Wordterm"/>
</metadata>
<manifest>
<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
<item id="css" href="style.css" media-type="text/css"/>
<item id="title" href="title.xhtml" media-type="application/xhtml+xml"/>
` + manifest.String() + `</manifest>
<spine toc="ncx">
` + spine.String() + `</spine>
</package>
`
	ncxDoc := `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
<head><meta name="dtb:uid" content="` + uid + `"/></head>
<docTitle><text>` + xmlText(title) + `</text></docTitle>
<navMap>
` + ncx.String() + `</navMap>
</ncx>
`
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)

	// "mimetype" must come first, uncompressed and without extra fields.
	mime := []byte("application/epub+zip")
	w, err := z.CreateRaw(&zip.FileHeader{Name: "mimetype", Method: zip.Store,
		CRC32: crc32.ChecksumIEEE(mime), CompressedSize64: uint64(len(mime)), UncompressedSize64: uint64(len(mime))})
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(mime); err != nil {
		return nil, err
	}

	parts := [][2]string{
		{"META-INF/container.xml", `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>
`},
		{"OEBPS/content.opf", opf},
		{"OEBPS/nav.xhtml", xhtmlPage(lang, title, nav.String())},
		{"OEBPS/toc.ncx", ncxDoc},
		{"OEBPS/style.css", epubCSS},
		{"OEBPS/title.xhtml", xhtmlPage(lang, title, titlePage)},
	}
	for i, f := range files {
		parts = append(parts, [2]string{"OEBPS/" + f, xhtmlPage(lang, nodes[i].Name, bodies[i])})
	}
	for _, part := range parts {
		w, err := z.Create(part[0])
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(part[1])); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
