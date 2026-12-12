package completion

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jessevdk/go-flags"
)

type tree struct {
	Doc struct {
		Convert struct {
			Out string `short:"o" long:"output" description:"The output file." value-name:"FILE"`
		} `command:"convert" description:"Convert it."`
	} `command:"document" description:"Documents."`
}

func parser() *flags.Parser { return flags.NewParser(&tree{}, flags.HelpFlag) }

func TestEachShellListsCommandsAndOptions(t *testing.T) {
	for _, sh := range Shells {
		var b bytes.Buffer
		if err := Write(&b, sh, parser()); err != nil {
			t.Fatal(sh, err)
		}
		out := b.String()
		for _, want := range []string{"document", "convert", "output"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: no %q in the script", sh, want)
			}
		}
	}
}

func TestAnUnknownShellIsRefused(t *testing.T) {
	if err := Write(&bytes.Buffer{}, "tcsh", parser()); err == nil {
		t.Error("tcsh was accepted")
	}
}

// zsh's path is $PATH: the scripts must not use it as a variable.
func TestNoPathVariable(t *testing.T) {
	for _, sh := range Shells {
		var b bytes.Buffer
		if err := Write(&b, sh, parser()); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(b.String(), "local path") || strings.Contains(b.String(), `path+=`) {
			t.Errorf("%s: uses a variable called path", sh)
		}
	}
}

// The bash script finds the command after an option's value.
func TestBashSkipsOptionValues(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	var b bytes.Buffer
	if err := Write(&b, "bash", parser()); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "aldvs.bash")
	if err := os.WriteFile(f, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string]string{
		"aldvs doc":                          "document",
		"aldvs document conv":                "convert",
		"aldvs document convert -o out --ou": "--output",
	} {
		cmd := `source "$1"; COMP_WORDS=(` + line + `); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _aldvs; printf '%s\n' "${COMPREPLY[@]}"`
		out, err := exec.Command(bash, "-c", cmd, "x", f).CombinedOutput()
		if err != nil || !strings.Contains("\n"+string(out), "\n"+want+"\n") {
			t.Errorf("%q: %v\n%s", line, err, out)
		}
	}
}
