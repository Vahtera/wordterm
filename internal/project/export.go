package project

import (
	"fmt"
	"strings"
)

// ExportMarkdown compiles the entire project into a single Markdown document.
func (p *Project) ExportMarkdown() (string, error) {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s #\n\n", p.Meta.Name)

	if err := p.writeNodesMD(&out, p.Meta.Chapters, "", 2); err != nil {
		return "", err
	}
	return out.String(), nil
}

// ExportChapterMarkdown compiles a single chapter (and any nested sub-chapters) into Markdown.
func (p *Project) ExportChapterMarkdown(chapterPath string) (string, error) {
	parent, idx := p.Meta.IndexOf(SceneRef{Chapter: chapterPath})
	if idx < 0 {
		return "", fmt.Errorf("chapter %q not found", chapterPath)
	}
	node := (*p.Meta.kids(parent))[idx]

	var out strings.Builder
	fmt.Fprintf(&out, "# %s #\n\n", node.Name)

	if err := p.writeNodesMD(&out, node.Kids, chapterPath, 2); err != nil {
		return "", err
	}
	return out.String(), nil
}

func (p *Project) writeNodesMD(out *strings.Builder, kids []Node, path string, level int) error {
	hashes := strings.Repeat("#", level)
	for _, n := range kids {
		if n.IsChapter {
			fmt.Fprintf(out, "%s %s %s\n\n", hashes, n.Name, hashes)
			if err := p.writeNodesMD(out, n.Kids, JoinPath(path, n.Name), level+1); err != nil {
				return err
			}
			continue
		}

		fmt.Fprintf(out, "%s %s %s\n\n", hashes, n.Name, hashes)
		txt, err := p.ReadScene(SceneRef{Chapter: path, Scene: n.File})
		if err != nil {
			return err
		}
		if trimmed := strings.TrimSpace(txt); trimmed != "" {
			out.WriteString(trimmed + "\n\n")
		}
	}
	return nil
}
