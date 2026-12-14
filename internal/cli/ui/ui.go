// Package ui is what the command line shows while it converts: the themes
// loaded, a spinner and a bar for the file being converted, and the
// warnings, all on standard error (see .specs/aldvs-cli-experience.md).
//
// On a terminal the signs are coloured and the live line is redrawn in
// place; in a pipe or a log the same facts are plain lines, and a diagnostic
// keeps the form that editors and CI problem matchers read.
package ui

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// What the live line waits for and how often it is drawn.
var (
	threshold = 200 * time.Millisecond // nothing is drawn before this
	interval  = 100 * time.Millisecond // one tick of the spinner
)

const (
	spinner  = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	barWidth = 20
	green    = "\033[32m"
	red      = "\033[31m"
	yellow   = "\033[33m"
	reset    = "\033[0m"
	clearEOL = "\r\033[K"
)

// Options say how much to show.
type Options struct {
	Quiet    bool   // errors only
	Verbose  bool   // information diagnostics, with their codes
	Progress string // "auto" (or ""), "always" or "never": the live line
	Getenv   func(string) string
}

// Diag is a diagnostic to show.
type Diag struct {
	File      string
	Line, Col int
	Severity  string // "warning", "info", "error"; "" for a parser's, which has none
	Code      string
	Message   string
}

// UI writes to one stream; its methods may be called from several goroutines.
type UI struct {
	w       io.Writer
	o       Options
	live    bool // the live line is drawn on a terminal
	colour  bool
	utf8    bool
	now     func() time.Time
	mu      sync.Mutex
	themes  map[string]bool
	file    string
	start   time.Time
	total   int
	done    int
	phase   string
	pages   int
	tick    int
	drawn   bool // the live line is on the screen
	hidden  bool // the cursor is hidden
	stop    chan struct{}
	stopped chan struct{}
	sigs    chan os.Signal
}

// New makes the UI for w, normally standard error.
func New(w io.Writer, o Options) *UI {
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	u := &UI{w: w, o: o, now: time.Now, themes: map[string]bool{}}
	term := false
	if f, ok := w.(*os.File); ok {
		if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			term = o.Getenv("TERM") != "dumb" && enableVT(f)
		}
	}
	switch o.Progress {
	case "always":
		term = true
	case "never":
		term = false
	}
	u.live = term
	u.colour = term && o.Getenv("NO_COLOR") == ""
	loc := o.Getenv("LC_ALL") + o.Getenv("LC_CTYPE") + o.Getenv("LANG")
	u.utf8 = strings.Contains(strings.ToLower(loc), "utf") || runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	return u
}

func (u *UI) sign(kind byte) string {
	glyph := map[byte]string{'+': "✓", '-': "✗", '!': "!"}[kind]
	if !u.utf8 {
		glyph = map[byte]string{'+': "V", '-': "X", '!': "!"}[kind]
	}
	if !u.colour {
		return glyph
	}
	c := map[byte]string{'+': green, '-': red, '!': yellow}[kind]
	return c + glyph + reset
}

// line prints one line that stays, above the live line.
func (u *UI) line(s string) {
	u.clear()
	_, _ = fmt.Fprintln(u.w, s)
	u.draw()
}

// clear removes the live line.
func (u *UI) clear() {
	if u.drawn {
		_, _ = io.WriteString(u.w, clearEOL)
		u.drawn = false
	}
}

// Theme says a theme was loaded, or why it was not. A theme is told once.
func (u *UI) Theme(name string, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	key := name
	if err != nil {
		key += "\x00" + err.Error()
	}
	if u.themes[key] || (u.o.Quiet && err == nil) {
		return
	}
	u.themes[key] = true
	if err != nil {
		u.line(u.sign('-') + " theme " + name + ": " + err.Error())
		return
	}
	u.line(u.sign('+') + " loaded theme " + name)
}

// Fetched says a remote theme pack was downloaded, or taken from the cache.
func (u *UI) Fetched(key string, cached bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.o.Quiet {
		return
	}
	if cached {
		u.line(u.sign('+') + " loaded theme " + key + " (cached)")
		return
	}
	u.line(u.sign('+') + " fetched theme " + key)
}

// Diagnostic shows a problem in the document, or in the conversion.
func (u *UI) Diagnostic(d Diag) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.o.Quiet || (d.Severity == "info" && !u.o.Verbose) {
		return
	}
	if !u.live { // the form that tools read
		pos := d.File
		if d.Line > 0 {
			pos = fmt.Sprintf("%s:%d:%d", d.File, d.Line, d.Col)
		}
		if d.Severity == "" {
			u.line(fmt.Sprintf("%s: %s: %s", pos, d.Code, d.Message))
		} else {
			u.line(fmt.Sprintf("%s: %s: %s: %s", pos, d.Severity, d.Code, d.Message))
		}
		return
	}
	where := d.File
	if d.Line > 0 {
		where += fmt.Sprintf(", line %d", d.Line)
	}
	msg := d.Message
	if u.o.Verbose && d.Code != "" {
		msg = "[" + d.Code + "] " + msg
	}
	if where == "" {
		u.line(u.sign('!') + " " + msg)
		return
	}
	u.line(u.sign('!') + " " + where + " - " + msg)
}

// File starts the live line of a file being converted.
func (u *UI) File(name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.file, u.start, u.total, u.done, u.phase, u.tick, u.pages = name, u.now(), 0, 0, "", 0, 0
	if !u.live || u.o.Quiet {
		return
	}
	u.stop, u.stopped = make(chan struct{}), make(chan struct{})
	u.sigs = make(chan os.Signal, 1)
	signal.Notify(u.sigs, os.Interrupt, syscall.SIGTERM)
	go u.run(u.stop, u.stopped, u.sigs)
}

func (u *UI) run(stop, stopped chan struct{}, sigs chan os.Signal) {
	defer close(stopped)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-sigs: // restore the cursor and let the caller's context abort cleanly
			u.mu.Lock()
			u.clear()
			u.showCursor()
			u.mu.Unlock()
			return
		case <-t.C:
			u.mu.Lock()
			u.tick++
			u.draw()
			u.mu.Unlock()
		}
	}
}

// Begin gives the size of the work: the blocks of the document.
func (u *UI) Begin(total int) { u.mu.Lock(); u.total, u.done = total, 0; u.mu.Unlock() }

// Step says how many blocks are done.
func (u *UI) Step(done int) { u.mu.Lock(); u.done = min(done, max(u.total, 0)); u.mu.Unlock() }

// Phase names what is being done, such as "pass 2".
func (u *UI) Phase(name string) { u.mu.Lock(); u.phase = name; u.mu.Unlock() }

// Pages gives the page count for the result line.
func (u *UI) Pages(n int) { u.mu.Lock(); u.pages = n; u.mu.Unlock() }

// draw redraws the live line, once the threshold is over.
func (u *UI) draw() {
	if !u.live || u.stop == nil || u.now().Sub(u.start) < threshold {
		return
	}
	if !u.hidden {
		_, _ = io.WriteString(u.w, "\033[?25l")
		u.hidden = true
	}
	seq := []rune(spinner)
	if !u.utf8 {
		seq = []rune(`|/-\`)
	}
	var bar string
	if u.total > 0 {
		n := u.done * barWidth / u.total
		bar = fmt.Sprintf("%s%s %3d%%", strings.Repeat("█", n), strings.Repeat("░", barWidth-n), u.done*100/u.total)
	} else { // the length is not known: a block that moves
		at := u.tick % (2*barWidth - 8)
		if at > barWidth-4 {
			at = 2*(barWidth-4) - at
		}
		bar = strings.Repeat("░", at) + "████" + strings.Repeat("░", barWidth-4-at)
	}
	s := fmt.Sprintf("%c %s  %s", seq[u.tick%len(seq)], u.file, bar)
	if u.phase != "" {
		s += "  " + u.phase
	}
	_, _ = io.WriteString(u.w, clearEOL+s)
	u.drawn = true
}

func (u *UI) showCursor() {
	if u.hidden {
		_, _ = io.WriteString(u.w, "\033[?25h")
		u.hidden = false
	}
}

// Done ends a file: the live line goes, and a line stays with the result
// when it succeeded.
func (u *UI) Done(out string, err error) {
	u.mu.Lock()
	stop, stopped, sigs := u.stop, u.stopped, u.sigs
	u.stop = nil
	u.mu.Unlock()
	if stop != nil {
		close(stop)
		<-stopped
		signal.Stop(sigs)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.clear()
	u.showCursor()
	took := u.now().Sub(u.start).Round(10 * time.Millisecond)
	switch {
	case err != nil: // the error is returned and printed by the command
	case !u.o.Quiet:
		pages := ""
		if u.pages > 0 {
			pages = fmt.Sprintf("%d pages, ", u.pages)
		}
		_, _ = fmt.Fprintf(u.w, "%s %s → %s  %s%v\n", u.sign('+'), u.file, out, pages, took)
	}
}

// Summary closes a run of several files.
func (u *UI) Summary(converted, failed int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.o.Quiet || converted+failed < 2 {
		return
	}
	s := fmt.Sprintf("%d documents converted", converted)
	if failed > 0 {
		s += fmt.Sprintf(", %d failed", failed)
	}
	_, _ = fmt.Fprintln(u.w, s)
}
