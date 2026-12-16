package c4

import (
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/jison"
)

type kind uint8

const (
	tEOF kind = iota
	tSkip
	tNewline
	tDirection // text: TB, BT, RL or LR
	tTitle
	tAccDescription
	tAccTitle
	tAccTitleValue
	tAccDescr
	tAccDescrValue
	tAccDescrMultiValue
	tDiagram // text: C4Context, C4Container, ...
	tBoundary
	tElement
	tRel
	tRelIndex
	tUpdateElStyle
	tUpdateRelStyle
	tUpdateLayoutConfig
	tEOFInStruct
	tLBrace
	tRBrace
	tStr
	tStrKey
	tStrValue
	tAttributeEmpty
)

type token = jison.Token[kind]

// elementStates are the states a keyword enters, where only its argument
// list may follow.
var elementStates = []string{
	"person", "person_ext", "system", "system_db", "system_queue", "system_ext", "system_ext_db",
	"system_ext_queue", "boundary", "enterprise_boundary", "system_boundary", "container",
	"container_db", "container_queue", "container_ext", "container_ext_db", "container_ext_queue",
	"container_boundary", "component", "component_db", "component_queue", "component_ext",
	"component_ext_db", "component_ext_queue", "node", "node_l", "node_r", "rel", "birel", "rel_u",
	"rel_d", "rel_l", "rel_r", "rel_b", "rel_index", "update_el_style", "update_rel_style",
	"update_layout_config",
}

// keywords are c4Diagram.jison's statement keywords, in its order: the
// token, its text (what the parser calls the db with) and the state it
// enters.
var keywords = []struct {
	word, text, state string
	kind              kind
}{
	{"Person_Ext", "external_person", "person_ext", tElement},
	{"Person", "person", "person", tElement},
	{"SystemQueue_Ext", "external_system_queue", "system_ext_queue", tElement},
	{"SystemDb_Ext", "external_system_db", "system_ext_db", tElement},
	{"System_Ext", "external_system", "system_ext", tElement},
	{"SystemQueue", "system_queue", "system_queue", tElement},
	{"SystemDb", "system_db", "system_db", tElement},
	{"System", "system", "system", tElement},
	{"Boundary", "boundary", "boundary", tBoundary},
	{"Enterprise_Boundary", "enterprise_boundary", "enterprise_boundary", tBoundary},
	{"System_Boundary", "system_boundary", "system_boundary", tBoundary},
	{"ContainerQueue_Ext", "external_container_queue", "container_ext_queue", tElement},
	{"ContainerDb_Ext", "external_container_db", "container_ext_db", tElement},
	{"Container_Ext", "external_container", "container_ext", tElement},
	{"ContainerQueue", "container_queue", "container_queue", tElement},
	{"ContainerDb", "container_db", "container_db", tElement},
	{"Container", "container", "container", tElement},
	{"Container_Boundary", "container_boundary", "container_boundary", tBoundary},
	{"ComponentQueue_Ext", "external_component_queue", "component_ext_queue", tElement},
	{"ComponentDb_Ext", "external_component_db", "component_ext_db", tElement},
	{"Component_Ext", "external_component", "component_ext", tElement},
	{"ComponentQueue", "component_queue", "component_queue", tElement},
	{"ComponentDb", "component_db", "component_db", tElement},
	{"Component", "component", "component", tElement},
	{"Deployment_Node", "node", "node", tBoundary},
	{"Node", "node", "node", tBoundary},
	{"Node_L", "nodeL", "node_l", tBoundary},
	{"Node_R", "nodeR", "node_r", tBoundary},
	{"Rel", "rel", "rel", tRel},
	{"BiRel", "birel", "birel", tRel},
	{"Rel_Up", "rel_u", "rel_u", tRel},
	{"Rel_U", "rel_u", "rel_u", tRel},
	{"Rel_Down", "rel_d", "rel_d", tRel},
	{"Rel_D", "rel_d", "rel_d", tRel},
	{"Rel_Left", "rel_l", "rel_l", tRel},
	{"Rel_L", "rel_l", "rel_l", tRel},
	{"Rel_Right", "rel_r", "rel_r", tRel},
	{"Rel_R", "rel_r", "rel_r", tRel},
	{"Rel_Back", "rel_b", "rel_b", tRel},
	{"RelIndex", "rel", "rel_index", tRelIndex},
	{"UpdateElementStyle", "update_el_style", "update_el_style", tUpdateElStyle},
	{"UpdateRelStyle", "update_rel_style", "update_rel_style", tUpdateRelStyle},
	{"UpdateLayoutConfig", "update_layout_config", "update_layout_config", tUpdateLayoutConfig},
}

// lexer is c4Diagram.jison's lexer (case sensitive), in its order.
var lexer = jison.New(jison.Options[kind]{Skip: tSkip, EOF: tEOF}, rules()...)

func rules() []jison.Rule[kind] {
	inStruct := strings.Join(elementStates, ",")
	popTwice := func(s *jison.Scanner[kind], _ *token) { s.Pop() }
	rs := []jison.Rule[kind]{
		// A line with "direction TB" anywhere is a direction token, which no
		// statement takes: as in mermaid.js, such a line is an error.
		jison.On("", `.*direction\s+TB[^\n]*`, tDirection).Text("TB"),
		jison.On("", `.*direction\s+BT[^\n]*`, tDirection).Text("BT"),
		jison.On("", `.*direction\s+RL[^\n]*`, tDirection).Text("RL"),
		jison.On("", `.*direction\s+LR[^\n]*`, tDirection).Text("LR"),
		jison.On("", `title\s[^#\n;]+`, tTitle),
		jison.On("", `accDescription\s[^#\n;]+`, tAccDescription),
		jison.On("", `accTitle\s*:\s*`, tAccTitle).Push("acc_title"),
		jison.On("acc_title", `[^\n]*`, tAccTitleValue).Pop(),
		jison.On("", `accDescr\s*:\s*`, tAccDescr).Push("acc_descr"),
		jison.On("acc_descr", `[^\n]*`, tAccDescrValue).Pop(),
		jison.On("", `accDescr\s*\{\s*`, tSkip).Push("acc_descr_multiline"),
		jison.On("acc_descr_multiline", `[\}]`, tSkip).Pop(),
		jison.On("acc_descr_multiline", `[^\}]*`, tAccDescrMultiValue),
		// %%(?!\{)*[^\n]*(\r?\n?)+ in the .jison.
		jison.On("", `%%[^\n]*[\r\n]*`, tSkip),
		jison.On("", `\s*(?:\r?\n)+`, tNewline),
		jison.On("", `\s+`, tSkip),
	}
	for _, d := range []string{"C4Context", "C4Container", "C4Component", "C4Dynamic", "C4Deployment"} {
		rs = append(rs, jison.Lit("", d, tDiagram))
	}
	for _, k := range keywords {
		rs = append(rs, jison.Lit("", k.word, k.kind).Text(k.text).Push(k.state))
	}
	return append(rs,
		jison.On(inStruct, `$`, tEOFInStruct),
		jison.On(inStruct, `[(][ ]*[,]`, tAttributeEmpty).Push("attribute"),
		jison.On(inStruct, `[(]`, tSkip).Push("attribute"),
		jison.On(inStruct+",attribute", `[)]`, tSkip).Pop().Do(popTwice),
		jison.Lit("attribute", ",,", tAttributeEmpty),
		jison.Lit("attribute", ",", tSkip),
		jison.On("attribute", `[ ]*["]["]`, tAttributeEmpty),
		jison.On("attribute", `[ ]*["]`, tSkip).Push("string"),
		jison.On("string", `["]`, tSkip).Pop(),
		jison.On("string", `[^"]*`, tStr),
		jison.On("attribute", `[ ]*[\$]`, tSkip).Push("string_kv"),
		jison.On("string_kv", `[^=]*`, tStrKey).Push("string_kv_key"),
		jison.On("string_kv_key", `[=][ ]*["]`, tSkip).Switch("string_kv_value"),
		jison.On("string_kv_value", `[^"]+`, tStrValue),
		jison.On("string_kv_value", `["]`, tSkip).Pop().Do(popTwice),
		jison.On("attribute", `[^,]+`, tStr),
		jison.Lit("", "{", tLBrace),
		jison.Lit("", "}", tRBrace),
		jison.On("", `$`, tEOF),
	)
}
