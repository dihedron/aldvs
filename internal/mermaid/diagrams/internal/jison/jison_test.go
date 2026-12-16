package jison

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func kinds(t *testing.T, lx *Lexer[string], src string) string {
	t.Helper()
	toks, err := lx.Lex(src)
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	var out []string
	for _, tk := range toks {
		out = append(out, fmt.Sprintf("%s:%s", tk.Kind, tk.Text))
	}
	return strings.Join(out, " ")
}

func TestLexer(t *testing.T) {
	lx := New(Options[string]{EOF: "EOF"},
		On("", `\s+`, ""),
		Lit("", "end", "END"), // whole word only
		On("", `"`, "").Push("str"),
		On("str", `"`, "").Pop(),
		On("str", `[^"]*`, "STR"),
		Lit("", "one", "ONE").NotAhead(`-\w`),
		Lit("", "1", "CARD").Ahead(`\s+x`),
		On("", `\w[\w-]*`, "WORD"),
		On("", `\.`, "DOT").Do(func(s *Scanner[string], tk *Token[string]) { s.Pop(); s.Pop() }), // INITIAL stays
		On("", `@@`, "AT").Do(func(s *Scanner[string], tk *Token[string]) { s.Less(1) }),
		On("", `@`, "AT1"),
		On("", `<<EOF>>`, "END_OF_INPUT"),
	)
	for _, c := range []struct{ src, want string }{
		{`end endless`, "END:end WORD:endless END_OF_INPUT: EOF:"},
		{`"a b" one one-x`, "STR:a b ONE:one WORD:one-x END_OF_INPUT: EOF:"},
		{`1 x 1 y`, "CARD:1 WORD:x WORD:1 WORD:y END_OF_INPUT: EOF:"},
		{`. @@`, "DOT:. AT:@ AT1:@ END_OF_INPUT: EOF:"},
	} {
		if got := kinds(t, lx, c.src); got != c.want {
			t.Errorf("%q: %s, want %s", c.src, got, c.want)
		}
	}
	if _, err := lx.Lex("a ~"); err == nil || !strings.Contains(err.Error(), `line 1: unrecognized text "~"`) {
		t.Errorf("error %v", err)
	}
}

func TestJSRegex(t *testing.T) {
	for _, c := range []struct{ pattern, in string }{
		{`\s`, "\u00a0"}, {`[\s]`, "\u3000"}, {`\S`, "x"}, {`.`, "x"}, {`[^\S\n]+`, "\t\v\u00a0"},
	} {
		if !Regexp(`^(?:` + c.pattern + `)$`).MatchString(c.in) {
			t.Errorf("%s does not match %q", c.pattern, c.in)
		}
	}
	for _, c := range []struct{ pattern, in string }{{`.`, "\n"}, {`.`, "\u2028"}, {`[^\S\n]`, "\n"}, {`\S`, "\u00a0"}} {
		if Regexp(`^(?:` + c.pattern + `)$`).MatchString(c.in) {
			t.Errorf("%s matches %q", c.pattern, c.in)
		}
	}
}

func TestCaseInsensitive(t *testing.T) {
	lx := New(Options[string]{EOF: "EOF", CaseInsensitive: true}, Lit("", "end", "END"), On("", `\s+`, ""))
	if got := kinds(t, lx, "END End"); got != "END:END END:End EOF:" {
		t.Error(got)
	}
}

// A .*rest rule answered from one match per line gives what its regexp
// gives at every position, and a long line lexes in linear time.
func TestLineRules(t *testing.T) {
	patterns := []string{`.*direction\s+TB[^\n]*`, `.*<<fork>>`, `.*\[\[choice\]\]`, `.*end`}
	parts := []string{"direction", " ", "  ", "TB", "\n", "\r", "x", "<<fork>>", "[[choice]]", "end", "endx", " ", "é"}
	rnd := rand.New(rand.NewPCG(1, 2))
	for _, p := range patterns {
		match, _ := compile("", p, false, "", "")
		line := compileLine("", p, false, "", "")
		if line == nil {
			t.Fatalf("%s: no line regexp", p)
		}
		for range 2000 {
			var b strings.Builder
			for range rnd.IntN(12) {
				b.WriteString(parts[rnd.IntN(len(parts))])
			}
			src := b.String()
			s := &Scanner[string]{src: src}
			for pos := 0; pos <= len(src); pos++ {
				if got, want := s.matchLine(line, pos), match(src[pos:]); got != want {
					t.Fatalf("%s on %q at %d: %d, want %d", p, src, pos, got, want)
				}
			}
		}
	}
	lx := New(Options[string]{},
		On("", `.*direction\s+TB[^\n]*`, "DIR"),
		On("", `\s+`, ""),
		On("", `\w+`, "WORD"),
	)
	start := time.Now()
	toks, err := lx.Lex(strings.Repeat("a ", 32000) + "direction TB\n")
	if err != nil || len(toks) != 2 || toks[0].Kind != "DIR" {
		t.Fatalf("%d tokens, %v", len(toks), err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("64 KiB line: %v", d)
	}
}
