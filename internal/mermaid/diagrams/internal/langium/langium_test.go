package langium

import (
	"strings"
	"testing"
)

func kinds(toks []Token) string {
	var out []string
	for _, t := range toks {
		out = append(out, t.Kind+":"+t.Text)
	}
	return strings.Join(out, " ")
}

func TestLexer(t *testing.T) {
	lx := NewLexer("test", "head", []string{"a", "ab", "("},
		Terminal{Kind: "ID", Match: Re(`[a-z]+`)},
		Comment,
		Terminal{Kind: "BLOCK", Match: Re(`/\*[\s\S]*?\*/`), Hidden: true},
	)
	for src, want := range map[string]string{
		"head\ntitle  A  B %% c\naccTitle : t\naccDescr {\n d\n}\naccDescr: e": ":head TITLE:title  A  B  ACC_TITLE:accTitle : t ACC_DESCR:accDescr {\n d\n} ACC_DESCR:accDescr: e EOF:",
		"head%%x\nab abc a ( /* c */":                                          ":head :ab ID:abc :a :( EOF:",
		"headx":                                                                "ID:headx EOF:",
		"head\ntitle":                                                          ":head TITLE:title EOF:",
		"head\ntitlex":                                                         ":head TITLE:title ID:x EOF:",
	} {
		toks, err := lx.Lex(src)
		if err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		got := kinds(toks)
		if got != want {
			t.Errorf("%q:\n got %q\nwant %q", src, got, want)
		}
	}
	if _, err := lx.Lex("head\n1"); err == nil || err.Error() != `test: line 2: unexpected character "1"` {
		t.Errorf("error: %v", err)
	}
}

func TestOrderedLexer(t *testing.T) {
	lx := NewOrderedLexer("test", "head", []string{"x"},
		Terminal{Kind: "ID", Match: Re(`[a-zA-Z]+`)},
		AccDescrRule, AccTitleRule, TitleRule, Whitespace, Comment,
	)
	// Terminals in order: ID before the title rules, so these match only
	// with a blank before them on the line; whitespace includes \f and
	// U+00A0.
	toks, err := lx.Lex("head\ntitle a\fb title c\nx accTitle: d\nx accDescr{e}\u00a0y")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := kinds(toks), ":head ID:title ID:a ID:b TITLE: title c :x ACC_TITLE: accTitle: d :x ACC_DESCR: accDescr{e} ID:y EOF:"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestParser(t *testing.T) {
	lx := NewLexer("test", "head", []string{";"}, Terminal{Kind: "ID", Match: Re(`[a-z]+`)}, Terminal{Kind: "STR", Match: Re(`"[^"]*"`)})
	toks, err := lx.Lex("head\ntitle \"T  \\\"x\\\"\"\naccTitle: a\nfoo ;")
	if err != nil {
		t.Fatal(err)
	}
	p := &Parser{Name: "test", Toks: toks}
	title, err := p.Header("head", DecodeEscaped)
	if err != nil || title != `T "x"` {
		t.Errorf("header: %q %v", title, err)
	}
	if p.Accept(";") || !p.Is("ID") {
		t.Error("accept")
	}
	if tok, err := p.Expect("ID"); err != nil || tok.String() != `ID "foo"` {
		t.Errorf("expect: %v %v", tok, err)
	}
	if _, err := p.Expect("ID"); err == nil || err.Error() != `test: line 4: expecting ID, got ";"` {
		t.Errorf("expect error: %v", err)
	}
	if _, err := p.Expect(":"); err == nil || !strings.Contains(err.Error(), `expecting ":"`) {
		t.Errorf("keyword error: %v", err)
	}
	p.Next()
	if p.Next().String() != "end of input" || p.Peek().Kind != "EOF" {
		t.Error("EOF")
	}
	if _, err := (&Parser{Name: "test", Toks: toks}).Header("other", nil); err == nil {
		t.Error("header keyword")
	}
	if Title("title 'a'", nil) != "'a'" || Title("title 'a'", Unquote) != "a" || DecodeEscaped(`"a\nb\rc\td\\e\"`) != "a\nb\rc\td\\e\\" {
		t.Error("title and strings")
	}
}
