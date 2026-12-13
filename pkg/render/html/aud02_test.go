package html

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/render"
)

func TestAUD02RemoteScriptsGatedByDefault(t *testing.T) {
	hasCode := func(diags []render.Diagnostic, code string) bool {
		for _, d := range diags {
			if d.Code == code {
				return true
			}
		}
		return false
	}

	t.Run("highlightjs remote blocked by default", func(t *testing.T) {
		src := ":source-highlighter: highlight.js\n:highlightjsdir: https://evil.example\n\n[source,go]\n----\nx := 1\n----\n"
		files, diags := run(t, adoc(t, src), nil, "")
		got := files["document.html"]
		if strings.Contains(got, "https://evil.example") || strings.Contains(got, "<script") {
			t.Fatalf("remote highlighter script emitted by default:\n%s", got)
		}
		if !hasCode(diags, "html.script") {
			t.Fatalf("expected html.script diagnostic, got %+v", diags)
		}
	})

	t.Run("protocol-relative highlighter blocked by default", func(t *testing.T) {
		src := ":source-highlighter: prettify\n:prettifydir: //evil.example/p\n\n[source,go]\n----\nx := 1\n----\n"
		files, diags := run(t, adoc(t, src), nil, "")
		got := files["document.html"]
		if strings.Contains(got, "evil.example") || strings.Contains(got, "<script") {
			t.Fatalf("protocol-relative script emitted by default:\n%s", got)
		}
		if !hasCode(diags, "html.script") {
			t.Fatalf("expected html.script diagnostic, got %+v", diags)
		}
	})

	t.Run("mathjax remote blocked by default", func(t *testing.T) {
		src := ":mathjax-url: https://evil.example/x.js\n\n[latexmath]\n++++\n\\frac{a}{b}\n++++\n"
		files, diags := run(t, adoc(t, src), map[string]string{"stem": "mathjax"}, "")
		got := files["document.html"]
		if strings.Contains(got, "https://evil.example") || strings.Contains(got, "<script") {
			t.Fatalf("remote mathjax script emitted by default:\n%s", got)
		}
		if !hasCode(diags, "html.script") {
			t.Fatalf("expected html.script diagnostic, got %+v", diags)
		}
	})

	t.Run("local script path allowed without opt-in", func(t *testing.T) {
		src := ":source-highlighter: highlight.js\n:highlightjsdir: assets/hljs\n\n[source,go]\n----\nx := 1\n----\n"
		files, diags := run(t, adoc(t, src), nil, "")
		got := files["document.html"]
		has(t, got, `<script src="assets/hljs/highlight.min.js"></script>`, "hljs.highlightAll();")
		if hasCode(diags, "html.script") {
			t.Fatalf("unexpected html.script diagnostic for local path: %+v", diags)
		}
	})

	t.Run("remote script allowed with option", func(t *testing.T) {
		src := ":source-highlighter: highlight.js\n:highlightjsdir: https://cdn.example/hljs\n\n[source,go]\n----\nx := 1\n----\n"
		files, _ := run(t, adoc(t, src), map[string]string{"allow-remote-scripts": "true"}, "")
		has(t, files["document.html"], `<script src="https://cdn.example/hljs/highlight.min.js"></script>`)
	})
}
