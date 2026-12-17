// Command gorender draws Mermaid diagrams with internal/mermaid, measured
// with Noto Sans as aldvs measures them, for tools/mermaidlab. It reads the
// paths of .mmd files, one per line, from -list, and writes OUT/<n>.svg for
// the n-th and OUT/index.json with the error and time of each.
//
//	go run ./tools/mermaidlab/gorender -list files.txt -out build/mermaidlab/go
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dihedron/aldvs/internal/mermaid"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams"
	"github.com/dihedron/aldvs/internal/mermaid/text"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
)

// result is a diagram's outcome, in index.json.
type result struct {
	File string  `json:"file"`
	Err  string  `json:"err,omitempty"`
	Ms   float64 `json:"ms"`
}

func main() {
	list := flag.String("list", "", "file with the paths of the diagrams, one per line")
	out := flag.String("out", "", "output directory")
	limit := flag.Duration("timeout", 30*time.Second, "time allowed per diagram")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(*list, *out, *limit, log); err != nil {
		log.Error("gorender", "err", err)
		os.Exit(1)
	}
	// A diagram that ran out of time may still be running.
	os.Exit(0)
}

func run(list, out string, limit time.Duration, log *slog.Logger) error {
	if list == "" || out == "" {
		return fmt.Errorf("-list and -out are required")
	}
	files, err := readList(list)
	if err != nil {
		return err
	}
	fs, err := notoFonts()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return fmt.Errorf("output directory: %w", err)
	}
	results := make([]result, len(files))
	for i, f := range files {
		results[i] = result{File: f}
		src, err := os.ReadFile(f)
		if err != nil {
			results[i].Err = err.Error()
			log.Error("read", "path", f, "err", err)
			continue
		}
		start := time.Now()
		svg, err := renderWithin(string(src), fs, limit)
		results[i].Ms = float64(time.Since(start).Microseconds()) / 1000
		if err != nil {
			results[i].Err = err.Error()
			continue
		}
		if err := os.WriteFile(filepath.Join(out, fmt.Sprintf("%d.svg", i)), []byte(svg), 0o600); err != nil {
			return fmt.Errorf("write: %w", err)
		}
	}
	b, err := json.MarshalIndent(results, "", " ")
	if err != nil {
		return fmt.Errorf("index: %w", err)
	}
	return os.WriteFile(filepath.Join(out, "index.json"), b, 0o600)
}

func readList(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	defer f.Close()
	var files []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			files = append(files, l)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	return files, nil
}

// notoFonts are pkg/render/pdf's mermaidFonts.
func notoFonts() (*text.Fonts, error) {
	faces, ok := fonts.Family("Noto Sans")
	if !ok {
		return nil, fmt.Errorf("no font family Noto Sans")
	}
	fs := text.NewFonts()
	for _, name := range []string{"trebuchet ms", "verdana", "arial", "sans-serif"} {
		for _, f := range faces {
			if err := fs.Add(name, f.Data); err != nil {
				return nil, fmt.Errorf("font: %w", err)
			}
		}
	}
	// HTML labels' <code> (eventmodeling's data) asks for monospace.
	mono, ok := fonts.Family("Noto Sans Mono")
	if !ok {
		return nil, fmt.Errorf("no font family Noto Sans Mono")
	}
	for _, f := range mono {
		if err := fs.Add("monospace", f.Data); err != nil {
			return nil, fmt.Errorf("font: %w", err)
		}
	}
	return fs, nil
}

// renderWithin draws src, or gives up after limit (the goroutine is left
// running: a layout cannot be stopped from outside), or reports a panic.
func renderWithin(src string, fs *text.Fonts, limit time.Duration) (string, error) {
	type res struct {
		svg string
		err error
	}
	done := make(chan res, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- res{err: fmt.Errorf("panic: %v", p)}
			}
		}()
		s, err := mermaid.Render(src, mermaid.Options{Fonts: fs})
		if err != nil {
			done <- res{err: err}
			return
		}
		done <- res{svg: s.SVG()}
	}()
	select {
	case r := <-done:
		return r.svg, r.err
	case <-time.After(limit):
		return "", fmt.Errorf("timeout after %v", limit)
	}
}
