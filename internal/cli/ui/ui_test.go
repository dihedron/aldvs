package ui

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func env(k, v string) func(string) string {
	return func(n string) string {
		if n == k {
			return v
		}
		return ""
	}
}

func plain(o Options) (*UI, *bytes.Buffer) {
	b := &bytes.Buffer{}
	o.Getenv = func(n string) string {
		if n == "LANG" {
			return "en_US.UTF-8"
		}
		return ""
	}
	return New(b, o), b
}

func TestPlainModeIsOneLineEach(t *testing.T) {
	u, b := plain(Options{})
	u.Theme("default", nil)
	u.Theme("default", nil) // told once
	u.Theme("broken", errors.New("no theme.yaml"))
	u.File("a.adoc")
	u.Diagnostic(Diag{File: "a.adoc", Line: 3, Col: 1, Code: "pdf.math", Message: "bad", Severity: "warning"})
	u.Diagnostic(Diag{File: "a.adoc", Line: 4, Col: 2, Code: "id.duplicate", Message: "twice"})
	u.Diagnostic(Diag{File: "a.adoc", Code: "pdf.overfull", Message: "wide", Severity: "info"}) // not shown without -v
	u.Pages(3)
	u.Done("a.pdf", nil)
	want := "✓ loaded theme default\n✗ theme broken: no theme.yaml\n" +
		"a.adoc:3:1: warning: pdf.math: bad\na.adoc:4:2: id.duplicate: twice\n"
	if got := b.String(); !strings.HasPrefix(got, want) || !strings.Contains(got, "✓ a.adoc → a.pdf  3 pages, ") || strings.Contains(got, "\033") {
		t.Errorf("plain output:\n%q", got)
	}
}

func TestQuietShowsNoWarningsAndVerboseShowsInfo(t *testing.T) {
	u, b := plain(Options{Quiet: true})
	u.Theme("default", nil)
	u.File("a.adoc")
	u.Diagnostic(Diag{File: "a.adoc", Line: 1, Code: "x", Message: "m", Severity: "warning"})
	u.Done("a.pdf", nil)
	u.Summary(2, 0)
	if b.Len() != 0 {
		t.Errorf("quiet prints %q", b)
	}
	u, b = plain(Options{Verbose: true})
	u.Diagnostic(Diag{File: "a.adoc", Code: "pdf.overfull", Message: "wide", Severity: "info"})
	if !strings.Contains(b.String(), "info: pdf.overfull") {
		t.Errorf("verbose lacks the information diagnostic: %q", b)
	}
}

func TestTerminalDrawsLiveLineAndPutsWarningsAboveIt(t *testing.T) {
	u, b := plain(Options{Progress: "always"})
	clock := time.Unix(0, 0)
	u.now = func() time.Time { return clock }
	u.File("a.adoc")
	defer u.Done("a.pdf", nil)
	u.Begin(10)
	u.Step(5)
	u.mu.Lock()
	u.draw()
	if b.Len() != 0 {
		t.Errorf("drawn before the threshold: %q", b)
	}
	clock = clock.Add(time.Second)
	u.draw()
	u.mu.Unlock()
	if got := b.String(); !strings.Contains(got, "a.adoc") || !strings.Contains(got, "50%") || !strings.Contains(got, "\033[?25l") {
		t.Errorf("live line: %q", got)
	}
	b.Reset()
	u.Diagnostic(Diag{File: "a.adoc", Line: 7, Message: "the image is left out", Severity: "warning"})
	got := b.String()
	i := strings.Index(got, "a.adoc, line 7 - the image is left out\n")
	if !strings.HasPrefix(got, clearEOL) || i < 0 || !strings.Contains(got[i:], "50%") {
		t.Errorf("a warning clears the live line, stays, and the live line comes back: %q", got)
	}
	if !strings.Contains(got, yellow+"!") {
		t.Errorf("the sign is yellow: %q", got)
	}
}

func TestMarqueeWhenTheSizeIsNotKnownAndTheCursorComesBack(t *testing.T) {
	u, b := plain(Options{Progress: "always"})
	clock := time.Unix(0, 0)
	u.now = func() time.Time { return clock }
	u.File("-")
	clock = clock.Add(time.Second)
	u.mu.Lock()
	u.draw()
	u.mu.Unlock()
	if !strings.Contains(b.String(), "████") || strings.Contains(b.String(), "%") {
		t.Errorf("no total: a moving block and no percentage: %q", b)
	}
	u.Done("stdout", nil)
	if !strings.Contains(b.String(), "\033[?25h") {
		t.Errorf("the cursor is not shown again: %q", b)
	}
}

func TestNoColourAndAsciiSigns(t *testing.T) {
	b := &bytes.Buffer{}
	u := New(b, Options{Progress: "always", Getenv: env("NO_COLOR", "1")})
	u.utf8 = false
	u.Theme("t", nil)
	u.Theme("u", errors.New("x"))
	if got := b.String(); got != "V loaded theme t\nX theme u: x\n" {
		t.Errorf("%q", got)
	}
}

func TestNeverDrawsEvenOnATerminalStream(t *testing.T) {
	u, b := plain(Options{Progress: "never"})
	u.File("a")
	u.Begin(3)
	time.Sleep(2 * time.Millisecond)
	u.mu.Lock()
	u.draw()
	u.mu.Unlock()
	if b.Len() != 0 {
		t.Errorf("%q", b)
	}
}

func TestSummaryCountsFailures(t *testing.T) {
	u, b := plain(Options{})
	u.Summary(1, 0)
	if b.Len() != 0 {
		t.Errorf("one file has no summary: %q", b)
	}
	u.Summary(2, 1)
	if b.String() != "2 documents converted, 1 failed\n" {
		t.Errorf("%q", b)
	}
}
