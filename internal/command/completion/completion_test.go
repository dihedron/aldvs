package completion

import (
	"bytes"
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
