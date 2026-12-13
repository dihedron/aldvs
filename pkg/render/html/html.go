// Package html is the HTML5 renderer: semantic HTML with the element
// structure and the CSS class names of Asciidoctor's html5 converter, so that
// the stylesheets, docinfo files and scripts written for Asciidoctor keep
// working (specification .specs/aldvs-html.md).
package html

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
)

const defaultOutput = "document.html"

type renderer struct{}

// New returns the HTML5 renderer.
func New() render.Renderer { return renderer{} }

// Info implements render.Renderer.
func (renderer) Info(context.Context) (render.Info, error) {
	return render.Info{
		Name:       "html5",
		Version:    "1",
		Extensions: []string{".html", ".htm"},
		Options: []render.OptionInfo{
			{Name: "output", Description: "name of the output file", Default: defaultOutput},
			{Name: "embedded", Description: "write the content only, with no html, head, body, header or footer (true or false)", Default: "false"},
			{Name: "stem", Description: "how formulas are written: mathml, mathjax or source", Default: "mathml"},
			{Name: "head", Description: "a snippet to add at the end of the head (the slot of docinfo.html)", Default: ""},
			{Name: "copy-images", Description: "copy the local pictures beside the page, at the same relative path (true or false)", Default: "false"},
			{Name: "admonition", Description: "the layout of admonitions: table (as Asciidoctor) or div", Default: "table"},
			{Name: "allow-remote-scripts", Description: "allow external script URLs (http, https, //) for highlighters and MathJax (true or false)", Default: "false"},
		},
	}, nil
}

// ThemeFormat implements render.Themer: the theme of this renderer is a CSS file.
func (renderer) ThemeFormat() string { return ".css" }

// DefaultTheme implements render.Themer: the default stylesheet, which a theme
// file is added to.
func (renderer) DefaultTheme(context.Context) ([]byte, error) {
	return []byte(defaultCSS), nil
}

// CheckTheme implements render.Themer.
func (renderer) CheckTheme(_ context.Context, css []byte) ([]render.Diagnostic, error) {
	if err := theme.CheckCSS(css); err != nil {
		return []render.Diagnostic{{Severity: render.SeverityError, Code: "html.theme", Message: err.Error()}}, nil
	}
	return nil, nil
}

// Render implements render.Renderer.
func (renderer) Render(ctx context.Context, req render.Request, host render.Host) error {
	if req.Document == nil {
		return errors.New("html5: the request has no document")
	}
	d, err := newDoc(ctx, req, host)
	if err != nil {
		return err
	}
	if err := d.build(); err != nil {
		return err
	}
	name := req.Options["output"]
	if name == "" {
		name = defaultOutput
	}
	w, err := host.Create(ctx, name)
	if err != nil {
		return err
	}
	if _, err := w.Write(d.bytes()); err != nil {
		_ = w.Close()
		return fmt.Errorf("html5: %w", err)
	}
	return w.Close()
}

// loadTheme is the CSS of the theme a request names: the stylesheets of the
// themes of its pack, then a theme file given as it is.
func loadTheme(req render.Request) (string, error) {
	var css bytes.Buffer
	if req.ThemeRef != "" || len(req.ThemePacks) > 0 {
		res, err := resolveTheme(req)
		if err != nil {
			return "", err
		}
		if v := themeVars(res); v != "" {
			css.WriteString(v + "\n")
		}
		css.Write(res.CSS)
	}
	if len(req.Theme) > 0 && strings.TrimSpace(string(req.Theme)) != strings.TrimSpace(defaultCSS) { // the default theme adds nothing
		if err := theme.CheckCSS(req.Theme); err != nil {
			return "", fmt.Errorf("html5: the theme is not valid: %w", err)
		}
		css.Write(req.Theme)
	}
	return strings.TrimSpace(css.String()), nil
}
