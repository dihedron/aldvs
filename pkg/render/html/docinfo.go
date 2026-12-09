package html

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

const maxDocinfoBytes = 4 << 20

// plain is the text of inlines.
func plain(in ast.Inlines) string { return ast.PlainText(in) }

// readFile reads a file of the document's directory through the host, which
// decides what the safe mode allows. A file that is not there is os.ErrNotExist.
func (d *doc) readFile(name string) ([]byte, error) {
	rc, err := d.host.Asset(d.ctx, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxDocinfoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDocinfoBytes {
		return nil, os.ErrInvalid
	}
	return data, nil
}

// docinfoWanted says which docinfo files :docinfo: asks for: the value is a
// list of private, shared, and one slot of one kind (private-head,
// shared-footer ...); an empty value is private.
func (d *doc) docinfoWanted(kind, slot string) bool {
	if !d.has("docinfo") {
		return false
	}
	v := d.attrs["docinfo"]
	if strings.TrimSpace(v) == "" {
		v = "private"
	}
	for _, w := range strings.Split(v, ",") {
		if w = strings.TrimSpace(w); w == kind || w == kind+"-"+slot {
			return true
		}
	}
	return false
}

// docinfo is the content of the docinfo files of a slot (head, header or
// footer): the shared file first, then the one of the document, each with
// the substitutions :docinfosubs: names.
func (d *doc) docinfo(slot string) string {
	if !d.has("docinfo") {
		return ""
	}
	suffix := map[string]string{"head": "docinfo.html", "header": "docinfo-header.html", "footer": "docinfo-footer.html"}[slot]
	dir := d.attrs["docinfodir"]
	var b strings.Builder
	for _, kind := range []string{"shared", "private"} {
		if !d.docinfoWanted(kind, slot) {
			continue
		}
		name := suffix
		if kind == "private" {
			base := d.attrs["docname"]
			if base == "" {
				continue
			}
			name = base + "-" + suffix
		}
		data, err := d.readFile(path.Join(dir, name))
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				d.note(render.SeverityWarning, "html.docinfo", d.root.Span, "the docinfo file %s is not used: %v", name, err)
			}
			continue
		}
		b.WriteString(d.docinfoSubs(string(data)))
		if !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// docinfoSubs applies the substitutions of :docinfosubs:. Only attributes is
// done: {name} is the value of the attribute; the others are told about once.
func (d *doc) docinfoSubs(s string) string {
	subs := d.attrs["docinfosubs"]
	if subs == "" {
		return s
	}
	for _, sub := range strings.Split(subs, ",") {
		sub = strings.TrimSpace(sub)
		if sub != "attributes" {
			d.note(render.SeverityInfo, "html.docinfo", d.root.Span, "the substitution %q of docinfosubs is not done: only attributes is", sub)
			continue
		}
		var out strings.Builder
		for i := 0; i < len(s); {
			if s[i] == '{' {
				if j := strings.IndexByte(s[i:], '}'); j > 1 {
					name := s[i+1 : i+j]
					if v, ok := d.attrs[name]; ok && !strings.ContainsAny(name, " \t\n") {
						out.WriteString(v)
						i += j + 1
						continue
					}
				}
			}
			out.WriteByte(s[i])
			i++
		}
		s = out.String()
	}
	return s
}
