// Package docx is the Word renderer: it writes an Office Open XML package
// (.docx) from a parsed document, with the styles, lists, fields, footnotes
// and captions of Word itself, so that the file can be edited afterwards
// (specification .specs/aldvs-docx.md). The package is a zip of XML parts
// written by hand: no library is used.
package docx

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/dihedron/aldvs/pkg/render"
)

const defaultOutput = "document.docx"

type renderer struct{}

// New returns the Word renderer.
func New() render.Renderer { return renderer{} }

// Info implements render.Renderer.
func (renderer) Info(context.Context) (render.Info, error) {
	return render.Info{
		Name:       "docx",
		Version:    "1",
		Extensions: []string{".docx"},
		Options: []render.OptionInfo{
			{Name: "output", Description: "name of the output file", Default: defaultOutput},
			{Name: "page-size", Description: "A3, A4, A5, Letter or Legal", Default: "A4"},
			{Name: "creation-date", Description: "the creation date (RFC 3339); fix it for output that is the same every time", Default: "now"},
		},
	}, nil
}

// Render implements render.Renderer.
func (renderer) Render(ctx context.Context, req render.Request, host render.Host) error {
	if req.Document == nil {
		return errors.New("docx: the request has no document")
	}
	created := time.Now().UTC().Truncate(time.Second)
	if v := os.Getenv("SOURCE_DATE_EPOCH"); v != "" {
		if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
			created = time.Unix(secs, 0).UTC()
		}
	}
	if v := req.Options["creation-date"]; v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return fmt.Errorf("docx: the option creation-date is %q: write a date like 2026-12-07T10:00:00Z", v)
		}
		created = t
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
	if err := pack(w, d.parts(created), created); err != nil {
		_ = w.Close()
		return fmt.Errorf("docx: %w", err)
	}
	return w.Close()
}

type part struct {
	name string
	data []byte
}

func strPart(name, s string) part { return part{name: name, data: []byte(s)} }

// pack writes the parts as a zip. The parts carry the creation date as their
// time, so the same input gives the same bytes.
func pack(w io.Writer, parts []part, at time.Time) error {
	zw := zip.NewWriter(w)
	for _, p := range parts {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: at})
		if err != nil {
			return err
		}
		if _, err := f.Write(p.data); err != nil {
			return err
		}
	}
	return zw.Close()
}
