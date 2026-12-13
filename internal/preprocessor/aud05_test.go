package preprocessor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type mapAttrs map[string]string

func (m mapAttrs) Get(n string) (string, bool) {
	v, ok := m[n]
	return v, ok
}

func TestAUD05ExpandAndReindentBombsBounded(t *testing.T) {
	t.Run("include expand capped", func(t *testing.T) {
		big := strings.Repeat("a", 4096)
		line := "include::" + strings.Repeat("{x}", 200) + "[]\n"
		r := New("t.adoc", []byte(line), Options{Attrs: mapAttrs{"x": big}})
		for {
			_, ok := r.Next()
			if !ok {
				break
			}
		}
		found := false
		for _, d := range r.Diagnostics() {
			if d.Code == "include.target" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected include.target diagnostic, got %+v", r.Diagnostics())
		}
	})

	t.Run("ifeval expand capped", func(t *testing.T) {
		big := strings.Repeat("a", 8192)
		line := "ifeval::[\"" + strings.Repeat("{x}", 300) + "\" == \"\"]\nok\nendif::[]\n"
		r := New("t.adoc", []byte(line), Options{Attrs: mapAttrs{"x": big}})
		for {
			_, ok := r.Next()
			if !ok {
				break
			}
		}
		found := false
		for _, d := range r.Diagnostics() {
			if d.Code == "limit.expand" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected limit.expand diagnostic, got %+v", r.Diagnostics())
		}
	})

	t.Run("reindent respects MaxTotalBytes", func(t *testing.T) {
		dir := t.TempDir()
		// 1000 short lines = 2 KB file, but indent=1000 would turn it into ~1 MB.
		if err := os.WriteFile(filepath.Join(dir, "sub.adoc"), []byte(strings.Repeat("a\n", 1000)), 0o600); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = root.Close() }()
		r := New("main.adoc", []byte("include::sub.adoc[indent=1000]\n"), Options{
			Root:          root,
			MaxTotalBytes: 64 * 1024,
			MaxFileBytes:  64 * 1024,
		})
		totalOut := 0
		for {
			l, ok := r.Next()
			if !ok {
				break
			}
			totalOut += len(l.Text)
		}
		if totalOut > 128*1024 {
			t.Fatalf("reindent amplified output to %d bytes past MaxTotalBytes", totalOut)
		}
		found := false
		for _, d := range r.Diagnostics() {
			if d.Code == "limit.bytes" || d.Code == "include.indent" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected limit diagnostic for indent bomb, got %+v", r.Diagnostics())
		}
	})
}
