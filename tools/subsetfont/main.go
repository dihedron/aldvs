// Command subsetfont makes a small font from a big one: the characters of
// some text files, the printable ASCII characters and any more given with
// -text. The tests of galley use it to get a font that draws Chinese without
// holding a CJK font of many megabytes.
//
//	go run ./tools/subsetfont -font NotoSansCJK-Regular.ttc -index 2 \
//	    -text "中文测试" -o NotoSansCJKsc-Subset.otf pkg/locale/testdata/lang/zh-CN.yaml
//
// The subset keeps the layout and character map tables, so it can be named
// in a theme. Mind the licence of the font you start from: the subset is a
// modified version of it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/dihedron/galley/pkg/text/textshape/ot"
	"github.com/dihedron/galley/pkg/text/textshape/subset"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "subsetfont:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("subsetfont", flag.ContinueOnError)
	fontFile := fs.String("font", "", "the font file (a .ttc too)")
	index := fs.Int("index", 0, "the font of a collection")
	text := fs.String("text", "", "characters to keep, besides those of the files")
	out := fs.String("o", "", "the file to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *fontFile == "" || *out == "" {
		return errors.New("usage: subsetfont -font FILE [-index N] [-text CHARS] -o OUT [TEXTFILE...]")
	}
	data, err := os.ReadFile(*fontFile)
	if err != nil {
		return err
	}
	font, err := ot.ParseFont(data, *index)
	if err != nil {
		return err
	}
	runes := map[rune]bool{}
	for r := rune(0x20); r < 0x7f; r++ {
		runes[r] = true
	}
	for _, r := range *text {
		runes[r] = true
	}
	for _, f := range fs.Args() {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		for _, r := range string(b) {
			if r >= 0x20 {
				runes[r] = true
			}
		}
	}
	list := make([]rune, 0, len(runes))
	for r := range runes {
		list = append(list, r)
	}
	sub, err := subset.Subset(font, list)
	if err != nil {
		return err
	}
	return os.WriteFile(*out, sub, 0o644) //nolint:gosec // a font, not a secret
}
