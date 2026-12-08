package asciimath

// kind says what a symbol becomes in MathML.
type kind uint8

const (
	kOp     kind = iota // <mo>
	kIdent              // <mi>: Greek letters and the like
	kFunc               // <mi> upright, a function name; limits go above and below it
	kLeft               // an opening bracket
	kRight              // a closing bracket
	kUnary              // takes one argument: sqrt, hat, text...
	kBinary             // takes two: frac, root...
	kBigOp              // <mo> with limits: sum, prod, int
	kSpace              // white space of a given width, in em
)

type symbol struct {
	k    kind
	out  string // the text of the element, the tag or the name of the construct
	attr string // the name of a variant for kUnary, the width for kSpace
}

// table is the symbol table of AsciiMath, as the reference lists it, less the
// constructs galley does not set (the text-only variants, the colour and size
// commands). The longest name that matches wins.
var table = map[string]symbol{}

func init() {
	op := func(m map[string]string) {
		for k, v := range m {
			table[k] = symbol{k: kOp, out: v}
		}
	}
	ident := func(m map[string]string) {
		for k, v := range m {
			table[k] = symbol{k: kIdent, out: v}
		}
	}
	op(map[string]string{
		"+": "+", "-": "−", "*": "⋅", "**": "∗", "//": "/", "\\\\": "\\", "xx": "×", "-:": "÷",
		"@": "∘", "o+": "⊕", "ox": "⊗", "o.": "⊙", "^^": "∧", "vv": "∨", "nn": "∩", "uu": "∪",
		"=": "=", "!=": "≠", "<": "<", ">": ">", "<=": "≤", ">=": "≥", "-<": "≺", ">-": "≻",
		"in": "∈", "!in": "∉", "sub": "⊂", "sup": "⊃", "sube": "⊆", "supe": "⊇",
		"-=": "≡", "~=": "≅", "~~": "≈", "prop": "∝",
		"and": "and", "or": "or", "not": "¬", "=>": "⇒", "if": "if", "iff": "⇔",
		"AA": "∀", "EE": "∃", "_|_": "⊥", "TT": "⊤", "|--": "⊢", "|==": "⊨",
		"+-": "±", "O/": "∅", "oo": "∞", "del": "∂", "grad": "∇", "...": "…", "cdots": "⋯",
		"vdots": "⋮", "ddots": "⋱", "|": "|", "||": "‖", ",": ",", ";": ";", ":": ":", "!": "!", "'": "′",
		"uarr": "↑", "darr": "↓", "rarr": "→", "->": "→", "|->": "↦", "larr": "←",
		"harr": "↔", "rArr": "⇒", "lArr": "⇐", "hArr": "⇔", "to": "→", ">->": "↣",
		"->>": "↠", "-->": "⟶", "<--": "⟵", "|><": "⋉", "bowtie": "⋈", "lt": "<", "gt": ">",
		"diamond": "⋄", "square": "□", "CC": "ℂ", "NN": "ℕ", "QQ": "ℚ", "RR": "ℝ", "ZZ": "ℤ",
		"/_": "∠", "/_\\": "△", "\\ ": " ", "ell": "ℓ", "therefore": "∴", "because": "∵",
		"|__": "⌊", "__|": "⌋", "|~": "⌈", "~|": "⌉", ":.": "∴", ":'": "∵",
	})
	ident(map[string]string{
		"alpha": "α", "beta": "β", "gamma": "γ", "Gamma": "Γ", "delta": "δ", "Delta": "Δ",
		"epsilon": "ϵ", "varepsilon": "ε", "zeta": "ζ", "eta": "η", "theta": "θ", "Theta": "Θ",
		"vartheta": "ϑ", "iota": "ι", "kappa": "κ", "lambda": "λ", "Lambda": "Λ", "mu": "μ",
		"nu": "ν", "xi": "ξ", "Xi": "Ξ", "pi": "π", "Pi": "Π", "rho": "ρ", "sigma": "σ",
		"Sigma": "Σ", "tau": "τ", "upsilon": "υ", "phi": "ϕ", "varphi": "φ", "Phi": "Φ",
		"chi": "χ", "psi": "ψ", "Psi": "Ψ", "omega": "ω", "Omega": "Ω", "aleph": "ℵ",
	})
	for _, f := range []string{"sin", "cos", "tan", "sec", "csc", "cot", "sinh", "cosh", "tanh", "sech", "csch", "coth",
		"arcsin", "arccos", "arctan", "log", "ln", "exp", "det", "dim", "gcd", "lcm", "min", "max", "mod", "Pr", "glb", "lub",
		"lim", "Lim", "liminf", "limsup"} {
		table[f] = symbol{k: kFunc, out: f}
	}
	table["sum"] = symbol{k: kBigOp, out: "∑"}
	table["prod"] = symbol{k: kBigOp, out: "∏"}
	table["^^^"] = symbol{k: kBigOp, out: "⋀"}
	table["vvv"] = symbol{k: kBigOp, out: "⋁"}
	table["nnn"] = symbol{k: kBigOp, out: "⋂"}
	table["uuu"] = symbol{k: kBigOp, out: "⋃"}
	table["int"] = symbol{k: kBigOp, out: "∫", attr: "side"}
	table["oint"] = symbol{k: kBigOp, out: "∮", attr: "side"}
	for k, v := range map[string]string{"(": "(", "[": "[", "{": "{", "(:": "⟨", "{:": "", "<<": "⟨", "left(": "("} {
		table[k] = symbol{k: kLeft, out: v}
	}
	for k, v := range map[string]string{")": ")", "]": "]", "}": "}", ":)": "⟩", ":}": "", ">>": "⟩"} {
		table[k] = symbol{k: kRight, out: v}
	}
	for _, u := range []string{"sqrt", "abs", "floor", "ceil", "norm", "text", "hat", "bar", "vec", "dot", "ddot", "tilde",
		"ul", "bb", "bbb", "cc", "tt", "fr", "sf", "cancel", "mbox"} {
		table[u] = symbol{k: kUnary, out: u}
	}
	for _, b := range []string{"frac", "root", "stackrel", "overset", "underset"} {
		table[b] = symbol{k: kBinary, out: b}
	}
	for k, v := range map[string]string{"quad": "1", "qquad": "2", "\\,": "0.1667", "\\;": "0.2778", "\\:": "0.2222", "\\!": "-0.1667"} {
		table[k] = symbol{k: kSpace, attr: v}
	}
}
