package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A good diagram gives its SVG, a bad or missing one its error, all in the
// index in list order.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.mmd"), filepath.Join(dir, "bad.mmd")
	if err := os.WriteFile(good, []byte("pie\n\"a\": 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("notadiagram\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "list.txt")
	missing := filepath.Join(dir, "missing.mmd")
	if err := os.WriteFile(list, []byte(good+"\n\n"+bad+"\n"+missing+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := run(list, out, 10*time.Second, log); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rs []result
	if err := json.Unmarshal(b, &rs); err != nil {
		t.Fatal(err)
	}
	if len(rs) != 3 || rs[0].Err != "" || rs[1].Err == "" || rs[2].Err == "" {
		t.Fatalf("%+v", rs)
	}
	if svg, err := os.ReadFile(filepath.Join(out, "0.svg")); err != nil || !strings.Contains(string(svg), "<svg") {
		t.Errorf("0.svg: %v", err)
	}
	if err := run("", out, time.Second, log); err == nil {
		t.Error("no list: no error")
	}
	if err := run(filepath.Join(dir, "nolist.txt"), out, time.Second, log); err == nil {
		t.Error("a missing list: no error")
	}
	fs, err := notoFonts()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := renderWithin("pie\n\"a\": 1\n", fs, -1); err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Errorf("no time: %v", err)
	}
}
