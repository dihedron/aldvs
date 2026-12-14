package theme

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/renderers"
)

func realEnv(t *testing.T) (*cli.Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	reg, err := renderers.New()
	if err != nil {
		t.Fatal(err)
	}
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	return &cli.Env{Registry: reg, Stdin: strings.NewReader(""), Stdout: out, Stderr: errb}, out, errb
}

func chdir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return d
}

func TestInitPackUnpackCheck(t *testing.T) {
	d := chdir(t)
	env, out, errb := realEnv(t)
	i := Init{Version: "1.2.3", Extends: "default"}
	i.Args.Name = "acme"
	i.SetEnv(env)
	if err := i.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if err := i.Execute(nil); err == nil {
		t.Error("init over an existing directory")
	}
	for _, bad := range []string{"Acme", "a@1.0.0", ""} {
		b := Init{Version: "1.0.0", Extends: "default"}
		b.Args.Name = bad
		b.SetEnv(env)
		if err := b.Execute(nil); err == nil {
			t.Errorf("init %q", bad)
		}
	}
	for name, c := range map[string]Init{"version": {Version: "x", Extends: "default"}, "extends": {Version: "1.0.0", Extends: "A B"}} {
		c.Args.Name = "other"
		c.SetEnv(env)
		if err := c.Execute(nil); err == nil {
			t.Errorf("bad %s accepted", name)
		}
	}
	// the new directory is a good pack
	ck := Check{Format: "pdf"}
	ck.Args.Files = []string{"acme"}
	ck.SetEnv(env)
	if err := ck.Execute(nil); err != nil {
		t.Fatalf("check: %v: %s", err, errb.String())
	}
	// pack it
	pk := Pack{Output: "dist"}
	pk.Args.Dir = "acme"
	pk.SetEnv(env)
	if err := pk.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if err := pk.Execute(nil); err == nil {
		t.Error("pack over an existing zip")
	}
	pk.Force = true
	if err := pk.Execute(nil); err != nil {
		t.Fatal(err)
	}
	zip := filepath.Join("dist", "acme-1.2.3.zip")
	if !strings.Contains(out.String(), zip) {
		t.Errorf("stdout %q", out.String())
	}
	ck.Args.Files = []string{zip}
	if err := ck.Execute(nil); err != nil {
		t.Fatalf("check zip: %v: %s", err, errb.String())
	}
	// a renamed zip does not match its manifest
	if err := os.Rename(zip, filepath.Join("dist", "wrong-1.0.0.zip")); err != nil {
		t.Fatal(err)
	}
	ck.Args.Files = []string{filepath.Join("dist", "wrong-1.0.0.zip")}
	if err := ck.Execute(nil); err == nil || !strings.Contains(errb.String(), "the manifest says acme-1.2.3.zip") {
		t.Errorf("renamed zip: %v: %s", err, errb.String())
	}
	// unpack
	up := Unpack{Output: filepath.Join(d, "again")}
	up.Args.Zip = filepath.Join("dist", "wrong-1.0.0.zip")
	up.SetEnv(env)
	if err := up.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join("again", "theme.yaml")); err != nil {
		t.Error(err)
	}
	if err := up.Execute(nil); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Errorf("unpack over a directory: %v", err)
	}
	up.Output = ""
	if err := up.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("acme-1.2.3"); err != nil {
		t.Error("the default directory is NAME-VERSION")
	}
}

func TestPackRefusals(t *testing.T) {
	chdir(t)
	env, _, _ := realEnv(t)
	for name, mk := range map[string]func(){
		"not a dir":   func() { _ = os.WriteFile("f", nil, 0o600) },
		"no manifest": func() { _ = os.Mkdir("empty", 0o750) },
	} {
		mk()
		p := Pack{Output: "."}
		p.Args.Dir = map[string]string{"not a dir": "f", "no manifest": "empty"}[name]
		p.SetEnv(env)
		if err := p.Execute(nil); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	u := Unpack{}
	u.Args.Zip = "none.zip"
	u.SetEnv(env)
	if err := u.Execute(nil); err == nil {
		t.Error("unpack of a missing zip")
	}
}

func TestCheckPackFindsWhatIsWrong(t *testing.T) {
	chdir(t)
	env, _, errb := realEnv(t)
	_ = os.MkdirAll("bad/fonts", 0o750)
	_ = os.WriteFile("bad/theme.yaml", []byte("name: bad\nversion: 1.0.0\nfonts:\n  f: {regular: x.ttf}\npdf:\n  text: {font: f}\n"), 0o600)
	_ = os.WriteFile("bad/fonts/x.ttf", []byte("no"), 0o600)
	ck := Check{Format: "pdf"}
	ck.Args.Files = []string{"bad"}
	ck.SetEnv(env)
	if err := ck.Execute(nil); err == nil || !strings.Contains(errb.String(), "fonts/x.ttf is not a font") {
		t.Errorf("%v: %s", err, errb.String())
	}
	// a pack whose pdf section is wrong, though its files are fine
	_ = os.MkdirAll("worse", 0o750)
	_ = os.WriteFile("worse/theme.yaml", []byte("name: worse\nversion: 1.0.0\npdf:\n  nope: 1\n"), 0o600)
	errb.Reset()
	ck.Args.Files = []string{"worse"}
	if err := ck.Execute(nil); err == nil || !strings.Contains(errb.String(), "nope") {
		t.Errorf("%v: %s", err, errb.String())
	}
}

func TestShowDefaultAndAPack(t *testing.T) {
	chdir(t)
	env, out, errb := realEnv(t)
	s := Show{}
	s.ThemeDir = "."
	s.Args.Theme = "default"
	s.SetEnv(env)
	if err := s.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "default-serif-font: {regular: NotoSerif-Regular.ttf") || !strings.Contains(out.String(), "size: 11pt  # default") {
		t.Errorf("show default:\n%.600s", out.String())
	}
	// a theme of the directory
	_ = os.MkdirAll("kid/fonts", 0o750)
	_ = os.WriteFile("kid/theme.yaml", []byte("name: kid\nversion: 2.0.0\npdf:\n  text: {size: 13pt}\n"), 0o600)
	pk := Pack{Output: "."}
	pk.Args.Dir = "kid"
	pk.SetEnv(env)
	if err := pk.Execute(nil); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	s.Args.Theme = "kid"
	if err := s.Execute(nil); err != nil {
		t.Fatalf("%v %s", err, errb.String())
	}
	if !strings.Contains(out.String(), "size: 13pt  # kid@2.0.0; overrides 11pt from default@") {
		t.Errorf("show kid:\n%.400s", out.String())
	}
	for _, bad := range []string{"nope", "Bad Name"} {
		s.Args.Theme = bad
		if s.Execute(nil) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if isTerminal(out) || isTerminal(os.Stdout) && false {
		t.Error("a buffer is not a terminal")
	}
}
