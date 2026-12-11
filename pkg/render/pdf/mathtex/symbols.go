package mathtex

// The symbols of TeX, LaTeX, amssymb and mathtools by command name, with the
// Unicode character and the TeX class that decides the MathML element. The
// names and characters are those of the LaTeX documentation and of the
// Unicode standard (Mathematical Operators, Arrows, Letterlike Symbols...).

// class is the TeX class of a symbol.
type class int

const (
	ord      class = iota // an ordinary symbol: <mi>
	upright               // an ordinary symbol set upright: <mi mathvariant="normal">
	bin                   // a binary operator: <mo>
	rel                   // a relation: <mo>
	punct                 // punctuation: <mo>
	open                  // an opening delimiter: <mo>
	close                 // a closing delimiter: <mo>
	large                 // a large operator: <mo largeop>, limits in a display
	integral              // a large operator whose limits stay at the side
	accentOp              // the mark of an accent (in accents)
)

type symbol struct {
	char  string
	class class
}

var symbols = map[string]symbol{}

func init() {
	add := func(c class, pairs ...string) {
		for i := 0; i+1 < len(pairs); i += 2 {
			symbols[pairs[i]] = symbol{pairs[i+1], c}
		}
	}
	add(ord,
		"alpha", "α", "beta", "β", "gamma", "γ", "delta", "δ", "epsilon", "ϵ", "varepsilon", "ε",
		"zeta", "ζ", "eta", "η", "theta", "θ", "vartheta", "ϑ", "iota", "ι", "kappa", "κ",
		"varkappa", "ϰ", "lambda", "λ", "mu", "μ", "nu", "ν", "xi", "ξ", "omicron", "ο", "pi", "π",
		"varpi", "ϖ", "rho", "ρ", "varrho", "ϱ", "sigma", "σ", "varsigma", "ς", "tau", "τ",
		"upsilon", "υ", "phi", "ϕ", "varphi", "φ", "chi", "χ", "psi", "ψ", "omega", "ω",
		"digamma", "ϝ",
		"varGamma", "Γ", "varDelta", "Δ", "varTheta", "Θ", "varLambda", "Λ", "varXi", "Ξ",
		"varPi", "Π", "varSigma", "Σ", "varUpsilon", "Υ", "varPhi", "Φ", "varPsi", "Ψ", "varOmega", "Ω",
		"infty", "∞", "partial", "∂", "forall", "∀", "exists", "∃", "nexists", "∄",
		"emptyset", "∅", "varnothing", "⌀", "neg", "¬", "lnot", "¬", "prime", "′", "backprime", "‵",
		"hbar", "ℏ", "hslash", "ℏ", "ell", "ℓ", "wp", "℘", "Re", "ℜ", "Im", "ℑ",
		"aleph", "ℵ", "beth", "ℶ", "gimel", "ℷ", "daleth", "ℸ",
		"angle", "∠", "measuredangle", "∡", "sphericalangle", "∢", "triangle", "△",
		"square", "□", "blacksquare", "▪", "lozenge", "◊", "blacklozenge", "⧫", "bigstar", "★",
		"top", "⊤", "bot", "⊥", "clubsuit", "♣", "diamondsuit", "♢", "heartsuit", "♡", "spadesuit", "♠",
		"flat", "♭", "natural", "♮", "sharp", "♯", "surd", "√", "imath", "ı", "jmath", "ȷ",
		"eth", "ð", "mho", "℧", "complement", "∁", "Box", "□", "Diamond", "◊",
		"checkmark", "✓", "maltese", "✠", "circledS", "Ⓢ",
		"dots", "…", "ldots", "…", "cdots", "⋯", "vdots", "⋮", "ddots", "⋱", "iddots", "⋰", "hdots", "…",
		"vert", "|", "Vert", "‖", "|", "‖", "backslash", "\\",
		"S", "§", "P", "¶", "dag", "†", "ddag", "‡", "copyright", "©", "pounds", "£",
		"textasciitilde", "~", "degree", "°", "#", "#", "$", "$", "%", "%", "&", "&", "_", "_",
		"ldotp", ".")
	add(upright,
		"Gamma", "Γ", "Delta", "Δ", "Theta", "Θ", "Lambda", "Λ", "Xi", "Ξ", "Pi", "Π",
		"Sigma", "Σ", "Upsilon", "Υ", "Phi", "Φ", "Psi", "Ψ", "Omega", "Ω", "nabla", "∇")
	add(bin,
		"pm", "±", "mp", "∓", "times", "×", "div", "÷", "cdot", "⋅", "ast", "∗", "star", "⋆",
		"circ", "∘", "bullet", "•", "oplus", "⊕", "ominus", "⊖", "otimes", "⊗", "oslash", "⊘",
		"odot", "⊙", "cap", "∩", "cup", "∪", "uplus", "⊎", "sqcap", "⊓", "sqcup", "⊔",
		"vee", "∨", "lor", "∨", "wedge", "∧", "land", "∧", "setminus", "∖", "smallsetminus", "∖",
		"wr", "≀", "diamond", "⋄", "bigtriangleup", "△", "bigtriangledown", "▽",
		"triangleleft", "◁", "triangleright", "▷", "lhd", "⊲", "rhd", "⊳", "unlhd", "⊴", "unrhd", "⊵",
		"amalg", "⨿", "dagger", "†", "ddagger", "‡", "ltimes", "⋉", "rtimes", "⋊",
		"leftthreetimes", "⋋", "rightthreetimes", "⋌", "curlyvee", "⋎", "curlywedge", "⋏",
		"boxplus", "⊞", "boxminus", "⊟", "boxtimes", "⊠", "boxdot", "⊡",
		"circledast", "⊛", "circledcirc", "⊚", "circleddash", "⊝", "dotplus", "∔",
		"divideontimes", "⋇", "intercal", "⊺", "barwedge", "⌅", "veebar", "⊻", "doublebarwedge", "⩞",
		"Cap", "⋒", "Cup", "⋓", "centerdot", "⋅")
	add(rel,
		"leq", "≤", "le", "≤", "geq", "≥", "ge", "≥", "neq", "≠", "ne", "≠", "equiv", "≡",
		"approx", "≈", "sim", "∼", "simeq", "≃", "cong", "≅", "propto", "∝", "varpropto", "∝",
		"prec", "≺", "succ", "≻", "preceq", "⪯", "succeq", "⪰", "ll", "≪", "gg", "≫",
		"subset", "⊂", "supset", "⊃", "subseteq", "⊆", "supseteq", "⊇",
		"sqsubset", "⊏", "sqsupset", "⊐", "sqsubseteq", "⊑", "sqsupseteq", "⊒",
		"in", "∈", "ni", "∋", "owns", "∋", "notin", "∉", "vdash", "⊢", "dashv", "⊣", "models", "⊧",
		"perp", "⊥", "mid", "∣", "parallel", "∥", "bowtie", "⋈", "Join", "⋈",
		"smile", "⌣", "frown", "⌢", "smallsmile", "⌣", "smallfrown", "⌢", "asymp", "≍", "doteq", "≐",
		"leqq", "≦", "geqq", "≧", "leqslant", "⩽", "geqslant", "⩾", "lesssim", "≲", "gtrsim", "≳",
		"lessgtr", "≶", "gtrless", "≷", "approxeq", "≊", "thicksim", "∼", "thickapprox", "≈",
		"backsim", "∽", "backsimeq", "⋍", "triangleq", "≜", "circeq", "≗", "bumpeq", "≏", "Bumpeq", "≎",
		"doteqdot", "≑", "Doteq", "≑", "fallingdotseq", "≒", "risingdotseq", "≓", "eqcirc", "≖",
		"vDash", "⊨", "Vdash", "⊩", "Vvdash", "⊪",
		"nleq", "≰", "ngeq", "≱", "nless", "≮", "ngtr", "≯", "nsubseteq", "⊈", "nsupseteq", "⊉",
		"subsetneq", "⊊", "supsetneq", "⊋", "nmid", "∤", "nparallel", "∦", "ncong", "≇", "nsim", "≁",
		"lneq", "⪇", "gneq", "⪈", "therefore", "∴", "because", "∵", "between", "≬", "pitchfork", "⋔",
		"shortmid", "∣", "shortparallel", "∥", "trianglelefteq", "⊴", "trianglerighteq", "⊵",
		"vartriangleleft", "⊲", "vartriangleright", "⊳", "ntriangleleft", "⋪", "ntriangleright", "⋫",
		"coloneqq", "≔", "eqqcolon", "≕", "coloneq", "≔",
		"leftarrow", "←", "rightarrow", "→", "to", "→", "gets", "←", "uparrow", "↑", "downarrow", "↓",
		"updownarrow", "↕", "leftrightarrow", "↔", "Leftarrow", "⇐", "Rightarrow", "⇒",
		"Uparrow", "⇑", "Downarrow", "⇓", "Updownarrow", "⇕", "Leftrightarrow", "⇔",
		"longleftarrow", "⟵", "longrightarrow", "⟶", "longleftrightarrow", "⟷",
		"Longleftarrow", "⟸", "Longrightarrow", "⟹", "Longleftrightarrow", "⟺",
		"mapsto", "↦", "longmapsto", "⟼", "hookleftarrow", "↩", "hookrightarrow", "↪",
		"leftharpoonup", "↼", "leftharpoondown", "↽", "rightharpoonup", "⇀", "rightharpoondown", "⇁",
		"rightleftharpoons", "⇌", "leftrightharpoons", "⇋",
		"nearrow", "↗", "searrow", "↘", "swarrow", "↙", "nwarrow", "↖",
		"implies", "⟹", "impliedby", "⟸", "iff", "⟺", "leadsto", "⇝",
		"twoheadrightarrow", "↠", "twoheadleftarrow", "↞", "rightarrowtail", "↣", "leftarrowtail", "↢",
		"curvearrowleft", "↶", "curvearrowright", "↷", "circlearrowleft", "↺", "circlearrowright", "↻",
		"upharpoonleft", "↿", "upharpoonright", "↾", "downharpoonleft", "⇃", "downharpoonright", "⇂",
		"leftleftarrows", "⇇", "rightrightarrows", "⇉", "leftrightarrows", "⇆", "rightleftarrows", "⇄",
		"Lsh", "↰", "Rsh", "↱", "looparrowleft", "↫", "looparrowright", "↬",
		"nleftarrow", "↚", "nrightarrow", "↛", "nLeftarrow", "⇍", "nRightarrow", "⇏",
		"nleftrightarrow", "↮", "nLeftrightarrow", "⇎", "multimap", "⊸")
	add(punct, "colon", ":", "cdotp", "·")
	add(open, "langle", "⟨", "lbrace", "{", "{", "{", "lfloor", "⌊", "lceil", "⌈",
		"lvert", "|", "lVert", "‖", "lbrack", "[", "ulcorner", "⌜", "llcorner", "⌞", "lgroup", "⟮", "lmoustache", "⎰")
	add(close, "rangle", "⟩", "rbrace", "}", "}", "}", "rfloor", "⌋", "rceil", "⌉",
		"rvert", "|", "rVert", "‖", "rbrack", "]", "urcorner", "⌝", "lrcorner", "⌟", "rgroup", "⟯", "rmoustache", "⎱")
	add(large, "sum", "∑", "prod", "∏", "coprod", "∐", "bigcup", "⋃", "bigcap", "⋂",
		"bigvee", "⋁", "bigwedge", "⋀", "bigoplus", "⨁", "bigotimes", "⨂", "bigodot", "⨀",
		"biguplus", "⨄", "bigsqcup", "⨆")
	add(integral, "int", "∫", "iint", "∬", "iiint", "∭", "iiiint", "⨌", "oint", "∮", "oiint", "∯", "oiiint", "∰", "intop", "∫", "smallint", "∫")
}

// functions are the operator names that are set upright; those that take
// their limits below in a display are true.
var functions = map[string]bool{
	"arccos": false, "arcsin": false, "arctan": false, "arg": false, "cos": false, "cosh": false,
	"cot": false, "coth": false, "csc": false, "deg": false, "dim": false, "exp": false,
	"hom": false, "ker": false, "lg": false, "ln": false, "log": false, "sec": false,
	"sin": false, "sinh": false, "tan": false, "tanh": false, "sgn": false,
	"det": true, "gcd": true, "inf": true, "lim": true, "liminf": true, "limsup": true,
	"max": true, "min": true, "Pr": true, "sup": true, "injlim": true, "projlim": true,
}

// accents are the commands that put a mark over (or under) their argument;
// stretchy marks grow with it.
var accents = map[string]struct {
	char    string
	under   bool
	stretch bool
	accent  bool // a true accent, set close to its base
}{
	"hat":                 {"^", false, false, true},
	"widehat":             {"^", false, true, true},
	"check":               {"ˇ", false, false, true},
	"widecheck":           {"ˇ", false, true, true},
	"tilde":               {"~", false, false, true},
	"widetilde":           {"~", false, true, true},
	"acute":               {"´", false, false, true},
	"grave":               {"`", false, false, true},
	"dot":                 {"˙", false, false, true},
	"ddot":                {"¨", false, false, true},
	"dddot":               {"⃛", false, false, true},
	"breve":               {"˘", false, false, true},
	"bar":                 {"¯", false, false, true},
	"vec":                 {"⃗", false, false, true},
	"mathring":            {"˚", false, false, true},
	"overrightarrow":      {"→", false, true, true},
	"overleftarrow":       {"←", false, true, true},
	"overleftrightarrow":  {"↔", false, true, true},
	"underrightarrow":     {"→", true, true, true},
	"underleftarrow":      {"←", true, true, true},
	"underleftrightarrow": {"↔", true, true, true},
	"overbrace":           {"⏞", false, true, false},
	"underbrace":          {"⏟", true, true, false},
	"overparen":           {"⏜", false, true, false},
	"underparen":          {"⏝", true, true, false},
}

// spaces are the widths of the spacing commands, in em.
var spaces = map[string]string{
	",": "0.1667em", "thinspace": "0.1667em", ":": "0.2222em", ">": "0.2222em", "medspace": "0.2222em",
	";": "0.2778em", "thickspace": "0.2778em", "!": "-0.1667em", "negthinspace": "-0.1667em",
	"negmedspace": "-0.2222em", "negthickspace": "-0.2778em", "enspace": "0.5em",
	"quad": "1em", "qquad": "2em", " ": "0.3333em", "nobreakspace": "0.3333em",
}

// fences are the delimiters \left, \right, \big and the rest take, by name.
var fences = map[string]string{
	"(": "(", ")": ")", "[": "[", "]": "]", "\\{": "{", "\\}": "}", "lbrace": "{", "rbrace": "}",
	"{": "{", "}": "}", "langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋",
	"lceil": "⌈", "rceil": "⌉", "|": "|", "\\|": "‖", "vert": "|", "Vert": "‖", "lvert": "|", "rvert": "|",
	"lVert": "‖", "rVert": "‖", "/": "/", "backslash": "\\", "uparrow": "↑", "downarrow": "↓",
	"updownarrow": "↕", "Uparrow": "⇑", "Downarrow": "⇓", "Updownarrow": "⇕", "<": "⟨", ">": "⟩",
	"lbrack": "[", "rbrack": "]", "ulcorner": "⌜", "urcorner": "⌝", "llcorner": "⌞", "lrcorner": "⌟",
	"lgroup": "⟮", "rgroup": "⟯", "lmoustache": "⎰", "rmoustache": "⎱", ".": "",
}
