package theme

import (
	"bytes"
	"testing"

	"github.com/jessevdk/go-flags"

	"github.com/dihedron/aldvs/internal/cli/clitest"
)

func TestAUD10ShowAcceptsNoColorAndNoColour(t *testing.T) {
	for _, flag := range []string{"--no-colour", "--no-color"} {
		t.Run(flag, func(t *testing.T) {
			env, out, _ := clitest.New()
			var cmd Show
			cmd.SetEnv(env)
			p := flags.NewParser(&cmd, flags.None)
			if _, err := p.ParseArgs([]string{flag, "default"}); err != nil {
				t.Fatalf("ParseArgs(%s): %v", flag, err)
			}
			if err := cmd.Execute(nil); err != nil {
				t.Fatalf("Execute(%s): %v", flag, err)
			}
			if bytes.Contains(out.Bytes(), []byte("\033[")) || out.Len() == 0 {
				t.Fatalf("unexpected output for %s: %q", flag, out.String()[:min(out.Len(), 80)])
			}
		})
	}
}
