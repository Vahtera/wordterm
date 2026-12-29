package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Vahtera/wordterm/internal/importer"
	"github.com/Vahtera/wordterm/internal/importer/epub"
	"github.com/Vahtera/wordterm/internal/importer/mdimport"
	"github.com/Vahtera/wordterm/internal/importer/scriv"
	"github.com/Vahtera/wordterm/internal/importer/tree"
	"github.com/Vahtera/wordterm/internal/settings"
)

// importSource is one of the formats under File > Import.
type importSource struct {
	title  string
	exts   []string
	folder bool // the source is a folder (Scrivener), not a file
	load   func(m *Model, path string, done func(*Model, []*tree.Result))
}

func (s *importSource) matches(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, e := range s.exts {
		if ext == e {
			return true
		}
	}
	return false
}

var scrivenerSource = importSource{title: "Import Scrivener project", exts: []string{".scriv"}, folder: true,
	load: func(m *Model, path string, done func(*Model, []*tree.Result)) {
		res, err := scriv.Load(path, scriv.Options{})
		if err != nil {
			m.fail(err)
			return
		}
		res.Root.Title = strings.TrimSpace(res.Root.Title)
		done(m, []*tree.Result{res})
	}}

var markdownSource = importSource{title: "Import Markdown", exts: []string{".md", ".markdown"},
	load: func(m *Model, path string, done func(*Model, []*tree.Result)) {
		data, err := os.ReadFile(path)
		if err != nil {
			m.fail(err)
			return
		}
		parse := func(m *Model, strip bool) {
			res, err := mdimport.Parse(data, fileStem(path), mdimport.Options{StripCitations: strip})
			if err != nil {
				m.fail(err)
				return
			}
			done(m, res)
		}
		if !mdimport.HasCitations(data) {
			parse(m, false)
			return
		}
		m.ask("Remove source references such as [4, 6]? (y/n)", "yn", func(m *Model, a string) tea.Cmd {
			parse(m, a == "y")
			return nil
		})
	}}

var epubSource = importSource{title: "Import ePub", exts: []string{".epub"},
	load: func(m *Model, path string, done func(*Model, []*tree.Result)) {
		res, err := epub.Load(path)
		if err != nil {
			m.fail(err)
			return
		}
		done(m, []*tree.Result{res})
	}}

func (m *Model) importScrivener() tea.Cmd { return m.browseImport(&scrivenerSource) }
func (m *Model) importMarkdown() tea.Cmd  { return m.browseImport(&markdownSource) }
func (m *Model) importEPUB() tea.Cmd      { return m.browseImport(&epubSource) }

func (m *Model) browseImport(src *importSource) tea.Cmd {
	return m.confirmLeave(func(m *Model) tea.Cmd {
		b := &browseState{source: src}
		if m.importDir == "" || b.cd(m.importDir, "") != nil {
			if err := b.cd(m.browseStart(), ""); err != nil {
				return m.fail(err)
			}
		}
		m.browse = b
		return nil
	})
}

func fileStem(path string) string {
	base := filepath.Base(filepath.Clean(path))
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// importFrom reads the chosen source and goes on to ask where to put it.
func (m *Model) importFrom(src *importSource, path string) {
	src.load(m, path, func(m *Model, results []*tree.Result) {
		// Scrivener projects are named after their folder, ePubs after the
		// book's title, Markdown files after their "#" heading.
		var names []string
		for _, r := range results {
			title := r.Root.Title
			if src == &scrivenerSource || title == "" {
				title = fileStem(path)
			}
			names = append(names, importer.ProjectName(title))
		}
		m.importDestination(results, names)
	})
}

// importDestination uses the Default Save Path, or asks if there is none.
func (m *Model) importDestination(results []*tree.Result, names []string) {
	if parent := settings.ExpandPath(m.cfg.DefaultSavePath); parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			m.fail(err)
			return
		}
		m.importName(results, names, parent, "")
		return
	}
	home, _ := os.UserHomeDir()
	m.askText("Destination directory:", home, func(m *Model, d string) tea.Cmd {
		m.importName(results, names, settings.ExpandPath(d), "")
		return nil
	})
}

// importName shows what will be imported and lets the name be changed. A file
// with several "#" headings makes several projects, which keep their names.
func (m *Model) importName(results []*tree.Result, names []string, parent, problem string) {
	var chapters, scenes, words int
	for i, r := range results {
		rep, err := importer.Preview(r, importer.Options{Name: names[i]})
		if err != nil {
			m.fail(err)
			return
		}
		chapters, scenes, words = chapters+rep.Chapters, scenes+rep.Scenes, words+rep.Words
	}
	size := fmt.Sprintf("%d chapters, %d scenes, %d words", chapters, scenes, words)
	if len(results) > 1 {
		m.ask(fmt.Sprintf("Import %d projects (%s)? (y/n)", len(results), size), "yn", func(m *Model, a string) tea.Cmd {
			if a == "y" {
				return m.writeImport(results, names, parent)
			}
			return nil
		})
		return
	}
	label := "Import " + size + " as:"
	if problem != "" {
		label = problem + " New name:"
	}
	m.askText(label, names[0], func(m *Model, name string) tea.Cmd {
		name = importer.ProjectName(name)
		if _, err := os.Stat(filepath.Join(parent, name)); err == nil {
			m.importName(results, []string{name}, parent, name+" already exists.")
			return nil
		}
		return m.writeImport(results, []string{name}, parent)
	})
}

// writeImport creates the projects, opens the first and reports any warnings.
func (m *Model) writeImport(results []*tree.Result, names []string, parent string) tea.Cmd {
	var reports []*importer.Report
	var notes []string
	for i, r := range results {
		author := r.Author
		if author == "" {
			author = m.cfg.AuthorName
		}
		rep, err := importer.Write(r, parent, importer.Options{Name: names[i], Author: author})
		if err != nil {
			notes = append(notes, names[i]+": not imported: "+err.Error())
			continue
		}
		reports = append(reports, rep)
		notes = append(notes, rep.Warnings...)
	}
	if len(reports) == 0 {
		m.msg = strings.Join(notes, "; ")
		return nil
	}
	cmd := m.switchProject(reports[0].Dir)
	summary := fmt.Sprintf("Imported %d chapters, %d scenes, %d words", reports[0].Chapters, reports[0].Scenes, reports[0].Words)
	if len(reports) > 1 {
		summary = fmt.Sprintf("Imported %d projects", len(reports))
	}
	if !strings.HasPrefix(m.msg, "Error") {
		m.msg = summary
	}
	if len(notes) > 0 {
		m.report = append([]string{summary, ""}, notes...)
		m.overlay, m.helpTop = ovReport, 0
	}
	return cmd
}

// reportLines is the report wrapped to the screen.
func (m Model) reportLines() []string {
	w := min(max(m.width-8, 24), 64)
	var out []string
	for _, l := range m.report {
		out = append(out, strings.Split(ansi.Wrap(l, w, " "), "\n")...)
	}
	return out
}

// overlayLen is the number of scrollable lines of the open overlay.
func (m Model) overlayLen() int {
	if m.overlay == ovReport {
		return len(m.reportLines())
	}
	return len(m.helpLines())
}

func (m Model) reportBox() string {
	all := m.reportLines()
	footer := "Esc or Q closes"
	if vis := m.helpVisible(); len(all) > vis {
		top := min(m.helpTop, len(all)-vis)
		all = all[top : top+vis]
		footer = "Up/Down scroll   Esc or Q closes"
	}
	return m.theme.Box(strings.Join(append(all, "", footer), "\n"))
}
