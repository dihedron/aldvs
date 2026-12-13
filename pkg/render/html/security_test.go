package html

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/render"
)

func TestAUD01EscapesRolesAndFiltersURLs(t *testing.T) {
	t.Run("section role", func(t *testing.T) {
		got := body(page(t, "[role='x\"><script>alert(1)</script>']\n== Heading\n\nBody.\n", nil))
		if strings.Contains(got, "<script>") {
			t.Fatalf("unescaped script tag in section role:\n%s", got)
		}
		has(t, got, `&quot;&gt;&lt;script&gt;alert(1)&lt;/script&gt;`)
	})

	t.Run("inline image role", func(t *testing.T) {
		got := body(page(t, "See image:a.png[alt,role='x\"><img src=x onerror=alert(1)>'].\n", nil))
		if strings.Contains(got, "<img src=x") {
			t.Fatalf("unescaped inline image role:\n%s", got)
		}
		has(t, got, `&lt;img`)
	})

	t.Run("xref javascript scheme", func(t *testing.T) {
		files, diags := run(t, adoc(t, "xref:javascript:alert(1)//.adoc[click]\n"), nil, "")
		got := body(files["document.html"])
		if strings.Contains(got, "javascript:") {
			t.Fatalf("javascript URI in xref:\n%s", got)
		}
		has(t, got, "click")
		if !hasDiag(diags, "html.url") {
			t.Fatalf("expected html.url diagnostic, got %+v", diags)
		}
	})

	t.Run("data-uri image fallback javascript scheme", func(t *testing.T) {
		files, diags := run(t, adoc(t, ":data-uri:\n\nimage::javascript:alert(1)[alt]\n"), nil, "")
		got := body(files["document.html"])
		if strings.Contains(got, "<img") || strings.Contains(got, "javascript:") {
			t.Fatalf("javascript URI in data-uri image fallback:\n%s", got)
		}
		if !hasDiag(diags, "html.url") {
			t.Fatalf("expected html.url diagnostic, got %+v", diags)
		}
	})

	t.Run("image javascript scheme without data-uri", func(t *testing.T) {
		files, diags := run(t, adoc(t, "image::javascript:alert(1)[alt]\n\nSee image:javascript:alert(2)[x].\n"), nil, "")
		got := body(files["document.html"])
		if strings.Contains(got, "javascript:") {
			t.Fatalf("javascript URI in image src:\n%s", got)
		}
		if !hasDiag(diags, "html.url") {
			t.Fatalf("expected html.url diagnostic, got %+v", diags)
		}
	})

	t.Run("iconsdir javascript scheme", func(t *testing.T) {
		files, diags := run(t, adoc(t, ":icons: image\n:iconsdir: javascript:alert(1)/\n\nNOTE: Watch out.\n\nSee icon:star[].\n"), nil, "")
		got := body(files["document.html"])
		if strings.Contains(got, "javascript:") {
			t.Fatalf("javascript URI in icon src:\n%s", got)
		}
		if !hasDiag(diags, "html.url") {
			t.Fatalf("expected html.url diagnostic, got %+v", diags)
		}
	})

	t.Run("video poster javascript scheme", func(t *testing.T) {
		files, diags := run(t, adoc(t, "video::clip.mp4[poster=\"javascript:alert(1)\"]\n"), nil, "")
		got := body(files["document.html"])
		if strings.Contains(got, "javascript:") {
			t.Fatalf("javascript URI in video poster:\n%s", got)
		}
		if !hasDiag(diags, "html.url") {
			t.Fatalf("expected html.url diagnostic, got %+v", diags)
		}
	})
}

func hasDiag(diags []render.Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}
