// Package text is the plain-text renderer: the reference implementation of
// render.Renderer and the test double of the conformance suite.
package text

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
)

const defaultOutput = "document.txt"

type renderer struct{}

// New returns the text renderer.
func New() render.Renderer { return renderer{} }

// Info implements render.Renderer.
func (renderer) Info(context.Context) (render.Info, error) {
	return render.Info{
		Name:       "text",
		Version:    "1",
		Extensions: []string{".txt"},
		Options: []render.OptionInfo{
			{Name: "output", Description: "name of the output file", Default: defaultOutput},
		},
	}, nil
}

type writer struct {
	ctx    context.Context
	req    render.Request
	host   render.Host
	sigReg *common.SignatureRegistry
}

func (wr *writer) label(key string) string {
	return common.Label(key, wr.req.Document.Attributes, wr.req.Labels)
}

func (wr *writer) formatSignature(m *ast.Macro, inHeader bool) (string, error) {
	if inHeader {
		err := errors.New("signature:: is not allowed inside a repeating table header")
		wr.host.Report(render.Diagnostic{Severity: render.SeverityError, Code: "signature.in-header", Message: err.Error(), Span: m.Span})
		return "", err
	}
	if wr.sigReg == nil {
		wr.sigReg = common.NewSignatureRegistry()
	}
	spec, code, err := wr.sigReg.ParseSignature(m, wr.label("signature.label"))
	if err != nil {
		wr.host.Report(render.Diagnostic{Severity: render.SeverityError, Code: code, Message: err.Error(), Span: m.Span})
		return "", err
	}
	label := spec.Label
	if label == "" {
		label = spec.ID
	}
	var sb strings.Builder
	sb.WriteString("[Signature: ")
	sb.WriteString(label)
	if spec.Name != "" {
		sb.WriteString(" — ")
		sb.WriteString(spec.Name)
		if spec.Role != "" {
			sb.WriteString(" (")
			sb.WriteString(spec.Role)
			sb.WriteString(")")
		}
	} else if spec.Role != "" {
		sb.WriteString(" — ")
		sb.WriteString(spec.Role)
	}
	sb.WriteString("]")
	return sb.String(), nil
}

// Render implements render.Renderer: the title, then the blocks, one blank
// line between them; a section title is its level in "#", then the title.
func (renderer) Render(ctx context.Context, req render.Request, host render.Host) error {
	if req.Document == nil {
		return errors.New("text: the request has no document")
	}
	wr := &writer{ctx: ctx, req: req, host: host}
	var parts []string
	if title := ast.PlainText(req.Document.Title); title != "" {
		parts = append(parts, title)
	}
	if err := wr.blocks(req.Document.Blocks, &parts); err != nil {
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
	text := strings.Join(parts, "\n\n")
	if text != "" {
		text += "\n"
	}
	if _, err := w.Write([]byte(text)); err != nil {
		w.Close()
		return fmt.Errorf("text: %w", err)
	}
	return w.Close()
}

func (wr *writer) blocks(bs ast.Blocks, parts *[]string) error {
	for _, b := range bs {
		if err := wr.ctx.Err(); err != nil {
			return err
		}
		switch b := b.(type) {
		case *ast.Paragraph:
			*parts = append(*parts, ast.PlainText(b.Content))
		case *ast.Section:
			*parts = append(*parts, strings.Repeat("#", max(b.Level, 1))+" "+ast.PlainText(b.Title))
			if err := wr.blocks(b.Blocks, parts); err != nil {
				return err
			}
		case *ast.BlockNode:
			switch b.Name {
			case "listing", "literal", "pass", "stem":
				*parts = append(*parts, b.Lines)
			case "open":
				if b.Style == "signatures" {
					if err := wr.signaturesBlock(b, parts); err != nil {
						return err
					}
					continue
				}
				if err := wr.blocks(b.Blocks, parts); err != nil {
					return err
				}
			default:
				if b.Name == "admonition" {
					*parts = append(*parts, strings.ToUpper(b.Style)+":")
				}
				if err := wr.blocks(b.Blocks, parts); err != nil {
					return err
				}
			}
		case *ast.List:
			*parts = append(*parts, strings.Join(listLines(b, 0), "\n"))
		case *ast.Table:
			lines, err := wr.tableLines(b)
			if err != nil {
				return err
			}
			*parts = append(*parts, strings.Join(lines, "\n"))
		case *ast.Break:
			*parts = append(*parts, "---")
		case *ast.Macro:
			if b.Name == "signature" {
				line, err := wr.formatSignature(b, false)
				if err != nil {
					return err
				}
				*parts = append(*parts, line)
				continue
			}
			*parts = append(*parts, "["+b.Name+": "+b.Target+"]")
		default:
			// FR-15: say so, and do not drop the content silently
			wr.host.Report(render.Diagnostic{
				Severity: render.SeverityWarning, Code: "text.unsupported",
				Message: fmt.Sprintf("the text renderer does not support %q", b.Kind()), Span: b.Pos(),
			})
		}
	}
	return nil
}

func (wr *writer) signaturesBlock(blk *ast.BlockNode, parts *[]string) error {
	var lines []string
	for _, child := range blk.Blocks {
		m, ok := child.(*ast.Macro)
		if !ok || m.Name != "signature" {
			wr.host.Report(render.Diagnostic{
				Severity: render.SeverityWarning, Code: "signature.unexpected-block",
				Message: fmt.Sprintf("a [signatures] block holds only signature:: macros: %s is ignored", child.Kind()),
				Span:    child.Pos(),
			})
			continue
		}
		line, err := wr.formatSignature(m, false)
		if err != nil {
			return err
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		wr.host.Report(render.Diagnostic{
			Severity: render.SeverityWarning, Code: "signature.empty",
			Message: "empty [signatures] block: nothing is drawn", Span: blk.Span,
		})
		return nil
	}
	*parts = append(*parts, strings.Join(lines, "\n"))
	return nil
}

// listLines writes a list, one line per line of text, nested lists indented.
func listLines(l *ast.List, depth int) []string {
	var out []string
	pad := strings.Repeat("  ", depth)
	for i, it := range l.Items {
		mark := "*"
		switch l.Variant {
		case "ordered":
			mark = fmt.Sprintf("%d.", i+1)
		case "callout":
			mark = fmt.Sprintf("<%d>", i+1)
		case "description":
			mark = ""
		}
		var head string
		for _, t := range it.Terms {
			head += ast.PlainText(t)
		}
		first := true
		line := func(text string) {
			switch {
			case first && l.Variant == "description":
				out = append(out, pad+head+":")
				out = append(out, pad+"  "+text)
			case first:
				out = append(out, pad+mark+" "+text)
			default:
				out = append(out, pad+"  "+text)
			}
			first = false
		}
		if l.Variant == "description" && len(it.Blocks) == 0 {
			out = append(out, pad+head+":")
		}
		for _, b := range it.Blocks {
			switch b := b.(type) {
			case *ast.Paragraph:
				for _, t := range strings.Split(ast.PlainText(b.Content), "\n") {
					line(t)
				}
			case *ast.List:
				out = append(out, listLines(b, depth+1)...)
			case *ast.BlockNode:
				for _, t := range strings.Split(b.Lines, "\n") {
					line(t)
				}
			}
		}
	}
	return out
}

// tableLines writes a table: one line per row, cells separated by " | ", a
// line of dashes under the header.
func (wr *writer) tableLines(t *ast.Table) ([]string, error) {
	var out []string
	row := func(r *ast.Row, inHeader bool) (string, error) {
		cells := make([]string, len(r.Cells))
		for i, c := range r.Cells {
			var parts []string
			for _, b := range c.Blocks {
				switch b := b.(type) {
				case *ast.Paragraph:
					parts = append(parts, strings.ReplaceAll(ast.PlainText(b.Content), "\n", " "))
				case *ast.BlockNode:
					parts = append(parts, strings.ReplaceAll(b.Lines, "\n", " "))
				case *ast.Macro:
					if b.Name == "signature" {
						line, err := wr.formatSignature(b, inHeader)
						if err != nil {
							return "", err
						}
						parts = append(parts, line)
					}
				}
			}
			cells[i] = strings.Join(parts, " ")
		}
		return strings.Join(cells, " | "), nil
	}
	for _, r := range t.Header {
		line, err := row(r, true)
		if err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	if len(t.Header) > 0 {
		out = append(out, "---")
	}
	for _, r := range t.Body {
		line, err := row(r, false)
		if err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	if len(t.Footer) > 0 {
		out = append(out, "---")
	}
	for _, r := range t.Footer {
		line, err := row(r, false)
		if err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, nil
}
