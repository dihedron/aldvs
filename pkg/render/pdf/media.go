package pdf

import (
	"net/url"
	"path"
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

// media sets an audio or video macro. A PDF page cannot play them, so the
// block is a line with a link to the file, or to the video on YouTube or
// Vimeo.
func (b *builder) media(m *ast.Macro, depth int) error {
	kind := "Audio"
	target := m.Target
	if m.Name == "video" {
		kind = "Video"
		switch m.Attributes["poster"] {
		case "youtube":
			target = "https://www.youtube.com/watch?v=" + url.QueryEscape(m.Target)
		case "vimeo":
			target = "https://vimeo.com/" + url.PathEscape(m.Target)
		}
	}
	label := target
	if !strings.Contains(target, "://") { // a file: its name
		label = path.Base(target)
	}
	var content ast.Inlines = ast.Inlines{&ast.Text{Value: label}}
	if strings.Contains(target, "://") {
		content = ast.Inlines{&ast.Link{Target: target, Content: content}}
	}
	line := append(ast.Inlines{&ast.Strong{Content: ast.Inlines{&ast.Text{Value: kind + ": "}}}}, content...)
	return b.paragraph(line, depth)
}
