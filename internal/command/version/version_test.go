package version

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/cli/clitest"
)

func TestVersionCompactAndVerbose(t *testing.T) {
	env, out, _ := clitest.New()
	var c Version
	c.SetEnv(env)
	if err := c.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "v0.0.0") {
		t.Errorf("compact output should be one line with the version: %q", got)
	}
	out.Reset()
	c.Verbose = true
	if err := c.Execute(nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Name", "License", "BSD-3-Clause", "Version", "Build Commit", "Compiler"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("verbose output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestVersionSaysWhenAssumed(t *testing.T) {
	t.Setenv("ALDVS_ASSUME_VERSION", "0.4.2")
	env, out, _ := clitest.New()
	var c Version
	c.SetEnv(env)
	if err := c.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "(assumed 0.4.2)") {
		t.Errorf("no note: %q", out.String())
	}
}

func TestVersionWithoutAnEnvironmentFails(t *testing.T) {
	var c Version
	if err := c.Execute(nil); err == nil {
		t.Error("Execute worked with no environment")
	}
}
