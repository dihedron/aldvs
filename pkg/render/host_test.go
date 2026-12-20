package render

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func newHost(t *testing.T) (*DirHost, string, string) {
	t.Helper()
	dest, assets := t.TempDir(), t.TempDir()
	h, err := NewDirHost(dest, assets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	t.Cleanup(func() { h.Abort() })
	return h, dest, assets
}

func TestCreateWritesNothingVisibleUntilCommit(t *testing.T) {
	h, dest, _ := newHost(t)
	w, err := h.Create(context.Background(), "sub/out.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "sub", "out.txt")); err == nil {
		t.Error("the file is visible before Commit")
	}
	if err := h.Commit(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "sub", "out.txt"))
	if err != nil || string(b) != "hello" {
		t.Errorf("after Commit: %q, %v", b, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dest, "sub", "*partial*")); len(left) != 0 {
		t.Errorf("staging files left: %v", left)
	}
}

func TestAbortLeavesNoFile(t *testing.T) {
	h, dest, _ := newHost(t)
	w, _ := h.Create(context.Background(), "out.txt")
	_, _ = io.WriteString(w, "half")
	h.Abort()
	if ents, _ := os.ReadDir(dest); len(ents) != 0 {
		t.Errorf("Abort left %d entries in the destination", len(ents))
	}
}

// INV-4: no output file is created outside the destination.
func TestCreateRefusesNamesOutsideTheDestination(t *testing.T) {
	h, dest, _ := newHost(t)
	outside := filepath.Join(filepath.Dir(dest), "escaped.txt")
	for _, name := range []string{"", ".", "..", "../escaped.txt", "a/../../escaped.txt", "/etc/passwd", outside, "a//b", "a/./b"} {
		if w, err := h.Create(context.Background(), name); err == nil {
			w.Close()
			t.Errorf("Create(%q) was accepted", name)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("a file was written outside the destination")
	}
}

func TestCreateRefusesASymlinkOutTheDestination(t *testing.T) {
	h, dest, _ := newHost(t)
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dest, "link")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if w, err := h.Create(context.Background(), "link/out.txt"); err == nil {
		w.Close()
		t.Error("Create followed a symlink out of the destination")
	}
}

func TestCreateRefusesTheSameNameTwice(t *testing.T) {
	h, _, _ := newHost(t)
	if _, err := h.Create(context.Background(), "a.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Create(context.Background(), "a.txt"); err == nil {
		t.Error("a second Create of the same name was accepted")
	}
}

func TestAssetReadsOnlyUnderTheAssetDirectory(t *testing.T) {
	h, _, assets := newHost(t)
	if err := os.WriteFile(filepath.Join(assets, "logo.svg"), []byte("<svg/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(filepath.Dir(assets), "secret.txt")
	if err := os.WriteFile(secret, []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(secret) })
	r, err := h.Asset(context.Background(), "logo.svg")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	r.Close()
	if string(b) != "<svg/>" {
		t.Errorf("asset = %q", b)
	}
	for _, ref := range []string{"../secret.txt", "/etc/passwd", secret, "", "nope.svg"} {
		if r, err := h.Asset(context.Background(), ref); err == nil {
			r.Close()
			t.Errorf("Asset(%q) was accepted", ref)
		}
	}
}

func TestAssetWithoutADirectoryIsRefused(t *testing.T) {
	h, err := NewDirHost(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	if _, err := h.Asset(context.Background(), "a.png"); err == nil {
		t.Error("Asset worked with no asset directory")
	}
}

func TestReportCollectsDiagnostics(t *testing.T) {
	h, _, _ := newHost(t)
	h.Report(Diagnostic{Severity: SeverityWarning, Code: "x", Message: "m"})
	got := h.Diagnostics()
	if len(got) != 1 || got[0].Code != "x" {
		t.Errorf("Diagnostics = %+v", got)
	}
	got[0].Code = "changed"
	if h.Diagnostics()[0].Code != "x" {
		t.Error("Diagnostics returns the internal slice")
	}
}

func TestNewDirHostRefusesMissingDirectories(t *testing.T) {
	if _, err := NewDirHost(filepath.Join(t.TempDir(), "nope"), ""); err == nil {
		t.Error("a missing destination was accepted")
	}
	if _, err := NewDirHost(t.TempDir(), filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("a missing asset directory was accepted")
	}
}

func TestCloseReleasesTheDirectories(t *testing.T) {
	h, dest, _ := newHost(t)
	if _, err := h.Create(context.Background(), "a.txt"); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if ents, _ := os.ReadDir(dest); len(ents) != 0 {
		t.Errorf("Close left %d entries", len(ents))
	}
}

func TestCommitFailsWhenAStagedFileIsGone(t *testing.T) {
	h, dest, _ := newHost(t)
	if _, err := h.Create(context.Background(), "a.txt"); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(dest, "a.txt"+stagingSuffix+"*"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("staged files = %v, %v", matches, err)
	}
	if err := os.Remove(matches[0]); err != nil {
		t.Fatal(err)
	}
	if err := h.Commit(); err == nil {
		t.Error("Commit succeeded with its staged file removed")
	}
}

func TestAUD07StagingHandlesStalePartialAndConcurrentHosts(t *testing.T) {
	dest := t.TempDir()
	// A stale partial left behind by a prior crash must not block Create.
	if err := os.WriteFile(filepath.Join(dest, "out.txt"+stagingSuffix), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	h1, err := NewDirHost(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h1.Close() }()
	h2, err := NewDirHost(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h2.Close() }()

	w1, err := h1.Create(context.Background(), "out.txt")
	if err != nil {
		t.Fatalf("h1.Create failed with stale partial present: %v", err)
	}
	w2, err := h2.Create(context.Background(), "out.txt")
	if err != nil {
		t.Fatalf("concurrent h2.Create collided with h1: %v", err)
	}
	_, _ = io.WriteString(w1, "one")
	_, _ = io.WriteString(w2, "two")
	if err := h1.Commit(); err != nil {
		t.Fatalf("h1.Commit: %v", err)
	}
	if err := h2.Commit(); err != nil {
		t.Fatalf("h2.Commit: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "out.txt"))
	if err != nil || string(b) != "two" {
		t.Fatalf("final output = %q, %v", b, err)
	}
}

// cancelling renderer writes a file, then sees its context cancelled.
type cancelling struct{ cancel context.CancelFunc }

func (cancelling) Info(context.Context) (Info, error) { return Info{Name: "cancelling"}, nil }
func (c cancelling) Render(ctx context.Context, _ Request, h Host) error {
	w, err := h.Create(ctx, "out.txt")
	if err != nil {
		return err
	}
	_, _ = io.WriteString(w, "half")
	c.cancel() // Ctrl+C arrives while the output is staged
	return nil
}

// AUD-07: a cancelled conversion removes its staged files and writes nothing.
func TestAUD07CancellationRemovesStagedFiles(t *testing.T) {
	h, dest, _ := newHost(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := Run(ctx, cancelling{cancel}, Request{Document: &ast.Document{}}, h); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run = %v, want context.Canceled", err)
	}
	if ents, _ := os.ReadDir(dest); len(ents) != 0 {
		t.Errorf("a cancelled run left %d entries in the destination", len(ents))
	}
}

func TestAUD11AssetAcceptsDotRelativePaths(t *testing.T) {
	h, _, assets := newHost(t)
	if err := os.WriteFile(filepath.Join(assets, "logo.svg"), []byte("<svg/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"./logo.svg", "sub/../logo.svg", "./sub/../logo.svg"} {
		r, err := h.Asset(context.Background(), ref)
		if err != nil {
			t.Fatalf("Asset(%q) failed: %v", ref, err)
		}
		b, _ := io.ReadAll(r)
		_ = r.Close()
		if string(b) != "<svg/>" {
			t.Errorf("Asset(%q) = %q", ref, b)
		}
	}
	for _, bad := range []string{"../secret.txt", "./../secret.txt", "/etc/passwd", ".", ""} {
		if r, err := h.Asset(context.Background(), bad); err == nil {
			_ = r.Close()
			t.Errorf("Asset(%q) unexpectedly succeeded", bad)
		}
	}
}

func TestFailedPublicationPreservesAssets(t *testing.T) {
	for _, failure := range []string{"directory", "missing staged file"} {
		t.Run(failure, func(t *testing.T) {
			h, dir, _ := newHost(t)
			css := filepath.Join(dir, "style.css")
			if err := os.WriteFile(css, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"style.css", "new.png", "page.html"} {
				w, err := h.Create(t.Context(), name)
				if err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if failure == "directory" {
				if err := os.Mkdir(filepath.Join(dir, "page.html"), 0700); err != nil {
					t.Fatal(err)
				}
			} else if err := h.out.Remove(h.files[2].staged); err != nil {
				t.Fatal(err)
			}
			if err := h.Commit(); err == nil {
				t.Fatal("expected publication failure")
			}
			if b, err := os.ReadFile(css); err != nil || string(b) != "original" {
				t.Fatalf("stylesheet %q: %v", b, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "new.png")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("new image: %v", err)
			}
			if files, err := filepath.Glob(filepath.Join(dir, "*partial*")); err != nil || len(files) != 0 {
				t.Fatalf("leftovers %v: %v", files, err)
			}
		})
	}
}

func TestOutputNamesReset(t *testing.T) {
	h, _, _ := newHost(t)
	for i := range 3 {
		if _, err := h.Create(t.Context(), "out"); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Create(t.Context(), "out"); err == nil {
			t.Fatal("duplicate accepted")
		}
		if i == 0 {
			h.Abort()
		} else if err := h.Commit(); err != nil {
			t.Fatal(err)
		}
	}
}
