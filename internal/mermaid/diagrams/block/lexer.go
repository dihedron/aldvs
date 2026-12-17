package block

import (
	"regexp"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/jison"
)

type kind uint8

const (
	tEOF kind = iota
	tSkip
	// tBad is a token no rule of the grammar takes (MD_STR, LINKSTYLE,
	// acc_title, ...): as in mermaid.js, a diagram with one is an error.
	tBad
	tKey     // block, block-beta
	tIDBlock // block:
	tColumns // text: the number, -1 for auto
	tSpaceBlock
	tDefault
	tClassDef
	tClassDefID
	tClassDefOpts
	tClass
	tClassIDs
	tStyleClass
	tStyle
	tStyleIDs
	tStyleData
	tEnd
	tDStart
	tDEnd
	tArrowStart
	tArrowEnd
	tDir
	tNodeID
	tStr
	tLink
	tStartLink
	tLinkLabel
	tSize
)

type token = jison.Token[kind]

var names = map[kind]string{
	tEOF: "end of input", tBad: "unsupported text", tKey: "block", tIDBlock: "block:",
	tColumns: "columns", tSpaceBlock: "space", tDefault: "default", tClassDef: "classDef",
	tClassDefID: "class name", tClassDefOpts: "class styles", tClass: "class",
	tClassIDs: "block ids", tStyleClass: "class name", tStyle: "style", tStyleIDs: "block id",
	tStyleData: "styles", tEnd: "end", tDStart: "shape start", tDEnd: "shape end",
	tArrowStart: "block arrow start", tArrowEnd: "block arrow end", tDir: "direction",
	tNodeID: "block id", tStr: "string", tLink: "link", tStartLink: "link", tLinkLabel: "link label",
	tSize: "size",
}

// lexer is block.jison's lexer, in its order (the rules no state reaches
// left out).
var lexer = jison.New(jison.Options[kind]{Skip: tSkip, EOF: tEOF}, rules()...)

func rules() []jison.Rule[kind] {
	strip := func(re string) func(*jison.Scanner[kind], *token) {
		r := regexp.MustCompile(re)
		return func(_ *jison.Scanner[kind], t *token) { t.Text = r.ReplaceAllString(t.Text, "") }
	}
	popTwice := func(s *jison.Scanner[kind], _ *token) { s.Pop() }
	rs := []jison.Rule[kind]{
		jison.On("", `block-beta\b`, tKey),
		jison.On("", `block:`, tIDBlock),
		jison.On("", `block\b`, tKey),
		jison.On("", `[\s]+`, tSkip),
		jison.On("", `columns\s+auto\b`, tColumns).Text("-1"),
		jison.On("", `columns\s+[\d]+`, tColumns).Do(strip(`^columns\s+`)),
		jison.On("", "[\"][`]", tSkip).Push("md_string"),
		jison.On("md_string", "[^`\"]+", tBad),
		jison.On("md_string", "[`][\"]", tSkip).Pop(),
		jison.On("", `["]`, tSkip).Push("string"),
		jison.On("string", `["]`, tSkip).Pop(),
		jison.On("string", `[^"]*`, tStr),
		jison.On("", `space[:]\d+`, tSpaceBlock).Do(strip(`^space:`)),
		jison.On("", `space\b`, tSpaceBlock).Text("1"),
		jison.On("", `default\b`, tDefault),
		jison.On("", `linkStyle\b`, tBad),
		jison.On("", `interpolate\b`, tBad),
		jison.On("", `classDef\s+`, tClassDef).Push("CLASSDEF"),
		jison.On("CLASSDEF", `DEFAULT\s+`, tBad).Switch("CLASSDEFID"),
		jison.On("CLASSDEF", `\w+\s+`, tClassDefID).Switch("CLASSDEFID"),
		jison.On("CLASSDEFID", `[^\n]*`, tClassDefOpts).Pop(),
		jison.On("", `class\s+`, tClass).Push("CLASS"),
		jison.On("CLASS", `(\w+)+((,\s*\w+)*)`, tClassIDs).Switch("CLASS_STYLE"),
		jison.On("CLASS_STYLE", `[^\n]*`, tStyleClass).Pop(),
		jison.On("", `style\s+`, tStyle).Push("STYLE_STMNT"),
		jison.On("STYLE_STMNT", `(\w+)+((,\s*\w+)*)`, tStyleIDs).Switch("STYLE_DEFINITION"),
		jison.On("STYLE_DEFINITION", `[^\n]*`, tStyleData).Pop(),
		jison.On("", `accTitle\s*:\s*`, tBad).Push("acc_title"),
		jison.On("acc_title", `[^\n]*`, tBad).Pop(),
		jison.On("", `accDescr\s*:\s*`, tBad).Push("acc_descr"),
		jison.On("acc_descr", `[^\n]*`, tBad).Pop(),
		jison.On("", `accDescr\s*\{\s*`, tSkip).Push("acc_descr_multiline"),
		jison.On("acc_descr_multiline", `[\}]`, tSkip).Pop(),
		jison.On("acc_descr_multiline", `[^\}]*`, tBad),
		jison.On("", `end\b\s*`, tEnd),
	}
	for _, p := range []string{`\(\(\(`, `\)\)\)`, `[\)]\)`, `\}\}`, `\}`, `\(-`, `-\)`, `\(\(`, `\]\]`, `\(`,
		`\]\)`, `\\\]`, `\/\]`, `\)\]`, `[\)]`, `\]>`, `[\]]`} {
		rs = append(rs, jison.On("NODE", p, tDEnd).Pop())
	}
	for _, p := range []string{`-\)`, `\(-`, `\)\)`, `\)`, `\(\(\(`, `\(\(`, `\{\{`, `\{`, `>`, `\(\[`, `\(`,
		`\[\[`, `\[\|`, `\[\(`, `\)\)\)`, `\[\\`, `\[\/`, `\[\\`, `\[`} {
		rs = append(rs, jison.On("", p, tDStart).Push("NODE"))
	}
	rs = append(rs,
		jison.On("", `<\[`, tArrowStart).Push("BLOCK_ARROW"),
		jison.On("", `[^\(\[\n\-\)\{\}\s\<\>:=]+`, tNodeID),
		jison.On("", `$`, tEOF),
		jison.On("BLOCK_ARROW", "[\"][`]", tSkip).Push("md_string"),
		jison.On("NODE", "[\"][`]", tSkip).Push("md_string"),
		jison.On("NODE", `["]`, tSkip).Push("string"),
		jison.On("BLOCK_ARROW", `["]`, tSkip).Push("string"),
		jison.On("BLOCK_ARROW", `\]>\s*\(`, tSkip).Push("ARROW_DIR"),
	)
	for _, d := range []string{"right", "left", "x", "y", "up", "down"} {
		rs = append(rs, jison.On("ARROW_DIR", `,?\s*`+d+`\s*`, tDir).Do(strip(`^,\s*`)))
	}
	links := []string{`\s*[xo<]?--+[-xo>]\s*`, `\s*[xo<]?==+[=xo>]\s*`, `\s*[xo<]?-?\.+-[xo>]?\s*`}
	rs = append(rs, jison.On("ARROW_DIR", `\)\s*`, tArrowEnd).Text("]>").Pop().Do(popTwice))
	for _, p := range links {
		rs = append(rs, jison.On("", p, tLink))
	}
	rs = append(rs, jison.On("", `\s*~~[\~]+\s*`, tLink))
	for _, p := range []string{`\s*[xo<]?--\s*`, `\s*[xo<]?==\s*`, `\s*[xo<]?-\.\s*`} {
		rs = append(rs, jison.On("", p, tStartLink).Push("LLABEL"))
	}
	rs = append(rs,
		jison.On("LLABEL", "[\"][`]", tSkip).Push("md_string"),
		jison.On("LLABEL", `["]`, tLinkLabel).Push("string"),
	)
	for _, p := range links {
		rs = append(rs, jison.On("LLABEL", p, tLink).Pop())
	}
	return append(rs, jison.On("", `:\d+`, tSize).Do(strip(`^:`)))
}

// trim is JavaScript's String.prototype.trim.
func trim(s string) string { return strings.TrimSpace(s) }
