package epub

import (
	"archive/zip"
	"bytes"
	"crypto/sha1" //nolint:gosec // a name-based UUID (version 5) is defined with SHA-1
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// file is a file of the package.
type file struct {
	name string // in OEBPS
	data []byte
}

type item struct{ id, href, mt, props string }

// node is an entry of the table of contents.
type node struct {
	text, href string
	kids       []*node
}

func x(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return strings.ReplaceAll(b.String(), "&#34;", "&quot;")
}

var imageMediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".svg": "image/svg+xml", ".webp": "image/webp",
}

var mediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".svg": "image/svg+xml",
	".webp": "image/webp", ".xhtml": "application/xhtml+xml", ".css": "text/css", ".ncx": "application/x-dtbncx+xml",
}

// uuid5 is the name-based UUID (version 5, namespace URL) of a string.
func uuid5(name string) string {
	h := sha1.New() //nolint:gosec
	h.Write([]byte{0x6b, 0xa7, 0xb8, 0x11, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8})
	h.Write([]byte(name))
	b := h.Sum(nil)[:16]
	b[6], b[8] = b[6]&0x0f|0x50, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// modified is the date of the book: the revision date of the document if it
// is one, else the epoch, so that a build gives the same bytes.
func modified(attrs map[string]string) string {
	for _, k := range []string{"revdate", "docdatetime"} {
		v := strings.TrimSpace(attrs[k])
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05 -0700", "2006-01-02"} {
			if t, err := time.Parse(layout, v); err == nil {
				return t.UTC().Format("2006-01-02T15:04:05Z")
			}
		}
	}
	return "1970-01-01T00:00:00Z"
}

func navList(ns []*node, ind string) string {
	if len(ns) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(ind + "<ol>\n")
	for _, n := range ns {
		b.WriteString(ind + `  <li><a href="` + x(n.href) + `">` + x(n.text) + "</a>")
		if len(n.kids) > 0 {
			b.WriteString("\n" + navList(n.kids, ind+"    ") + ind + "  ")
		}
		b.WriteString("</li>\n")
	}
	b.WriteString(ind + "</ol>\n")
	return b.String()
}

func ncxPoints(ns []*node, n *int, ind string) string {
	var b strings.Builder
	for _, nd := range ns {
		*n++
		fmt.Fprintf(&b, "%s<navPoint id=\"np%d\" playOrder=\"%d\"><navLabel><text>%s</text></navLabel><content src=\"%s\"/>\n", ind, *n, *n, x(nd.text), x(nd.href))
		b.WriteString(ncxPoints(nd.kids, n, ind+"  "))
		b.WriteString(ind + "</navPoint>\n")
	}
	return b.String()
}

// zipBook writes the package: mimetype first and stored, the rest deflated, in
// a fixed order and with a fixed time.
func zipBook(w io.Writer, files []file) error {
	zw := zip.NewWriter(w)
	at := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	add := func(name string, method uint16, data []byte) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: at})
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	if err := add("mimetype", zip.Store, []byte("application/epub+zip")); err != nil {
		return err
	}
	for _, f := range files {
		name := f.name
		if !strings.HasPrefix(name, "META-INF/") {
			name = path.Join("OEBPS", name)
		}
		if err := add(name, zip.Deflate, f.data); err != nil {
			return err
		}
	}
	return zw.Close()
}
