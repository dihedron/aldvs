package mathtex

import "strings"

// environment reads \begin{name} ... \end{name}; \begin has been read.
func environment(p *parser, _ string) *mnode {
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	name := strings.TrimSpace(plainText(p.s.argument()))
	switch name {
	case "matrix", "smallmatrix", "subarray":
		spec := "c"
		if name == "subarray" {
			spec = strings.TrimSpace(plainText(p.s.argument()))
		}
		return p.table(name, spec)
	case "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix",
		"pmatrix*", "bmatrix*", "Bmatrix*", "vmatrix*", "Vmatrix*":
		spec := "c"
		if strings.HasSuffix(name, "*") {
			if o, ok := p.s.optional(); ok {
				spec = plainText(o)
			}
		}
		pairs := map[string][2]string{"p": {"(", ")"}, "b": {"[", "]"}, "B": {"{", "}"}, "v": {"|", "|"}, "V": {"‖", "‖"}}
		f := pairs[name[:1]]
		return fenced(f[0], f[1], p.table("pmatrix", spec))
	case "cases", "dcases", "cases*":
		return el("mrow", leaf("mo", "{", "fence", "true", "stretchy", "true"), p.table(name, "ll"))
	case "rcases", "drcases":
		return el("mrow", p.table(name, "ll"), leaf("mo", "}", "fence", "true", "stretchy", "true"))
	case "aligned", "align", "align*", "split", "alignat", "alignat*", "alignedat", "flalign", "flalign*", "eqnarray", "eqnarray*":
		if strings.HasPrefix(name, "align") && strings.Contains(name, "at") {
			p.s.argument() // the number of columns
		}
		return p.table("aligned", "rl")
	case "gathered", "gather", "gather*", "multline", "multline*", "equation", "equation*":
		if strings.HasPrefix(name, "equation") {
			items := p.list()
			p.endEnv()
			return row(items)
		}
		return p.table("gathered", "c")
	case "array", "darray":
		spec := plainText(p.s.argument())
		return p.table("array", spec)
	}
	items := p.list()
	p.endEnv()
	return el("mrow", el("merror", leaf("mtext", `\begin{`+name+`}`)), row(items))
}

// endEnv reads the \end{...} that closes an environment, if it is next.
func (p *parser) endEnv() {
	if p.s.peek().is(tCS, "end") {
		p.s.raw()
		p.s.argument()
	}
}

// table reads the rows and cells of an environment up to its \end. spec is
// the alignment of the columns: l, c, r (| between them draws a line); the
// last letter is used for the columns past the spec, "rl" repeats.
func (p *parser) table(kind, spec string) *mnode {
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	aligns, lines := columnSpec(spec)
	t := el("mtable")
	var rows []*mnode
	cells := []*mnode{}
	rowLines := []string{}
	pendingLine := false
	for {
		p.s.skipSpaces()
		if p.s.peek().is(tCS, "hline") {
			p.s.raw()
			pendingLine = true
			continue
		}
		cellItems := p.list()
		cells = append(cells, el("mtd", cellItems...))
		next := p.s.peek()
		switch {
		case next.kind == tAlign:
			p.s.raw()
			continue
		case next.is(tCS, "\\") || next.is(tCS, "cr"):
			p.s.raw()
			p.s.optional() // \\[2pt]
			rows = append(rows, el("mtr", cells...))
			cells = []*mnode{}
			if len(rows) > 1 || pendingLine {
				rowLines = append(rowLines, map[bool]string{true: "solid", false: "none"}[pendingLine])
			}
			pendingLine = false
			continue
		}
		// \end, }, \right or the end of the formula
		if len(cells) > 1 || len(cellItems) > 0 {
			rows = append(rows, el("mtr", cells...))
		}
		if next.is(tCS, "end") {
			p.s.raw()
			p.s.argument()
		}
		break
	}
	for _, r := range rows {
		for i, c := range r.kids {
			a := columnAlign(aligns, i, kind)
			c.kids = []*mnode{row(c.kids)}
			if len(c.kids[0].kids) == 0 && c.kids[0].tag == "mrow" {
				c.kids = nil
			}
			switch kind {
			case "aligned":
				pad := map[string]string{"right": "padding-left:1em;padding-right:0em", "left": "padding-left:0em;padding-right:1em"}[a]
				c.set("columnalign", a).set("style", "text-align:"+a+";"+pad)
			case "cases", "dcases", "cases*", "rcases", "drcases":
				c.set("style", "text-align:left;padding-left:0em;padding-right:1em")
			case "matrix", "subarray", "smallmatrix", "gathered":
			default:
				c.set("style", "text-align:"+a)
			}
		}
	}
	t.kids = rows
	switch kind {
	case "aligned":
		t.set("columnalign", "center").set("displaystyle", "true").set("rowalign", "center")
	case "cases", "dcases", "cases*", "rcases", "drcases":
		t.set("columnalign", "left").set("rowalign", "center")
		if kind == "dcases" || kind == "drcases" {
			t.set("displaystyle", "true")
		}
	case "subarray":
		t.set("columnalign", strings.Join(aligns, " ")).set("displaystyle", "false").set("rowalign", "center").set("rowspacing", "0")
	case "smallmatrix":
		t.set("columnalign", "center").set("displaystyle", "false").set("rowalign", "center").set("scriptlevel", "1")
	case "gathered":
		t.set("columnalign", "center").set("displaystyle", "true").set("rowalign", "center")
	case "array":
		t.set("columnalign", strings.Join(aligns, " "))
		if len(lines) > 0 {
			t.set("columnlines", strings.Join(lines, " "))
		}
		t.set("rowalign", "center")
		if strings.Contains(strings.Join(rowLines, " "), "solid") {
			t.set("rowlines", strings.Join(rowLines, " "))
		}
	default:
		t.set("columnalign", "center").set("rowalign", "center")
	}
	return t
}

// columnSpec reads lcr|... into the alignments and the lines between columns.
func columnSpec(spec string) (aligns, lines []string) {
	names := map[rune]string{'l': "left", 'c': "center", 'r': "right"}
	line := false
	for _, r := range spec {
		if r == '|' {
			line = true
			continue
		}
		a, ok := names[r]
		if !ok {
			continue
		}
		if len(aligns) > 0 {
			lines = append(lines, map[bool]string{true: "solid", false: "none"}[line])
		}
		line = false
		aligns = append(aligns, a)
	}
	if len(aligns) == 0 {
		aligns = []string{"center"}
	}
	return aligns, lines
}

func columnAlign(aligns []string, i int, kind string) string {
	if kind == "aligned" {
		return []string{"right", "left"}[i%2]
	}
	if i < len(aligns) {
		return aligns[i]
	}
	return aligns[len(aligns)-1]
}
