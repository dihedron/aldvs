package inline

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

type mapAttrs map[string]string

func (m mapAttrs) Get(name string) (string, bool) {
	v, ok := m[name]
	return v, ok
}

func TestAUD03AttributeExpandedURLAndEmailDoNotPanic(t *testing.T) {
	t.Run("full scheme from attr", func(t *testing.T) {
		p := New(mapAttrs{"x": "https"}, Options{})
		nodes, _ := p.Parse("{x}://a.b", nil)
		if len(nodes) != 1 {
			t.Fatalf("got %d nodes: %#v", len(nodes), nodes)
		}
		l, ok := nodes[0].(*ast.Link)
		if !ok || l.Target != "https://a.b" {
			t.Fatalf("got %#v, want Link to https://a.b", nodes[0])
		}
	})

	t.Run("partial scheme from attr", func(t *testing.T) {
		p := New(mapAttrs{"x": "tps"}, Options{})
		nodes, _ := p.Parse("ht{x}://a.b[site]", nil)
		if len(nodes) != 1 {
			t.Fatalf("got %d nodes: %#v", len(nodes), nodes)
		}
		l, ok := nodes[0].(*ast.Link)
		if !ok || l.Target != "https://a.b" {
			t.Fatalf("got %#v, want Link to https://a.b", nodes[0])
		}
	})

	t.Run("email local part from attr", func(t *testing.T) {
		p := New(mapAttrs{"u": "aaaa"}, Options{})
		nodes, _ := p.Parse("{u}@b.co", nil)
		if len(nodes) != 1 {
			t.Fatalf("got %d nodes: %#v", len(nodes), nodes)
		}
		l, ok := nodes[0].(*ast.Link)
		if !ok || l.Target != "mailto:aaaa@b.co" {
			t.Fatalf("got %#v, want mailto:aaaa@b.co", nodes[0])
		}
		if l.Span.Start.Col < 1 {
			t.Fatalf("invalid span start col: %+v", l.Span)
		}
	})
}
