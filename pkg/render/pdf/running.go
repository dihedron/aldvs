package pdf

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// running makes the function that sets a running head or foot: from the
// theme's zones, the page number and the section the page is in.
func (b *builder) running(ps []flow.Placement, doc *ast.Document) func(r Running, foot bool) func(int) *node.VList {
	pages := 0
	first := map[int]string{} // the title of the first section that began on a page
	last := map[int]string{}  // and of the last
	// the running head names the top sections: the shallowest level the
	// document has
	byID := map[string]string{}
	top := 99
	for _, h := range b.outline {
		top = min(top, h.level)
	}
	for _, h := range b.outline {
		if h.level == top {
			byID[h.id] = h.title
		}
	}
	// chapters are the level 1 sections: their number and title, in order
	chNum, chTitle := map[string]int{}, map[string]string{}
	for _, h := range b.outline {
		if h.level == 1 {
			chNum[h.id], chTitle[h.id] = len(chNum)+1, h.title
		}
	}
	opener := map[int]bool{}      // pages where a chapter begins
	chapterOn := map[int]string{} // the id of the last chapter that began on a page
	bare := map[int]bool{}        // pages with no head or foot
	used := map[int]bool{}        // pages with something on them: the others are left empty (pagebreak-odd::[]) and stay blank
	widths := map[int]bag.ScaledPoint{}
	for _, p := range ps {
		pages = max(pages, p.Page)
		used[p.Page] = true
		widths[p.Page] = p.Area.Width
		if tag, ok := p.Tag.(blockTag); ok && tag.bare {
			bare[p.Page] = true
		}
		if tag, ok := p.Tag.(blockTag); ok && tag.section != "" && !p.Continued && !p.Repeated {
			if _, ok := chNum[tag.section]; ok {
				opener[p.Page], chapterOn[p.Page] = true, tag.section
			}
			if t, ok := byID[tag.section]; ok {
				if _, seen := first[p.Page]; !seen {
					first[p.Page] = t
				}
				last[p.Page] = t
			}
		}
	}
	// the head names the first section that begins on the page; a page where
	// none begins names the one the text is in, the last begun before it
	section := make([]string, pages+1)
	carry := ""
	for n := 1; n <= pages; n++ {
		section[n] = carry
		if t, ok := first[n]; ok {
			section[n], carry = t, last[n]
		}
	}
	chapter := make([]string, pages+1) // the id of the chapter each page is in
	for n, carry := 1, ""; n <= pages; n++ {
		if id, ok := chapterOn[n]; ok {
			carry = id
		}
		chapter[n] = carry
	}
	// the folio does not count the pages with no head or foot (covers, title
	// page): the first page of the text is page 1
	folio := make([]int, pages+1)
	for n := 1; n <= pages; n++ {
		folio[n] = folio[n-1]
		if !bare[n] {
			folio[n]++
		}
	}
	title, author := ast.PlainText(doc.Title), doc.Attributes["author"]
	return func(r Running, foot bool) func(int) *node.VList {
		if r.Recto.empty() && r.Verso.empty() {
			return nil
		}
		return func(page int) *node.VList {
			if bare[page] || !used[page] || (r.FirstPage == "hide" && opener[page]) {
				return nil
			}
			z := r.Recto
			if page%2 == 0 { // the side of the sheet, whatever the folio says
				z = r.Verso
			}
			if z.empty() {
				return nil
			}
			ch := chapter[min(page, pages)]
			chn := ""
			if ch != "" {
				chn = strconv.Itoa(chNum[ch])
			}
			sub := strings.NewReplacer("{chapter-number}", chn, "{chapter-title}", chTitle[ch], "{page-number}", strconv.Itoa(folio[min(page, pages)]), "{page-count}", strconv.Itoa(folio[pages]),
				"{doctitle}", title, "{author}", author, "{section-title}", section[min(page, pages)]).Replace
			width := b.width
			if w := widths[page]; w > 0 {
				width = w
			}
			var items []any
			items = append(items, b.zone(sub(z.Left), r.Left, width)...)
			items = append(items, "\t")
			items = append(items, b.zone(sub(z.Center), r.Center, width)...)
			items = append(items, "\t")
			items = append(items, b.zone(sub(z.Right), r.Right, width)...)
			vl, err := b.format(items, frontend.TypesettingSettings{
				frontend.SettingColor: string(r.Color),
				frontend.SettingTabStops: []frontend.TabStop{
					{Fraction: 0.5, Align: node.TabAlignCenter},
					{Fraction: 1, Align: node.TabAlignRight},
				},
			}, r.Font, r.Size.SP, r.Size.SP+r.Size.SP/4, width, frontend.HAlignLeft)
			if err != nil {
				return nil
			}
			b.separator(vl, r, width, foot)
			return vl
		}
	}
}

// titlePage sets the title, the author and the revision alone on the first
// page, and starts the next block on a new one.
func (b *builder) titlePage(doc *ast.Document) error {
	th := b.th
	tp := th.TitlePage
	// a block that holds the room above the title: the page builder drops
	// the space before a block at the top of a page
	r := node.NewRule()
	r.Hide, r.Height, r.Width = true, tp.Top.SP, 1
	hold := b.add(node.Vpack(r), 0, 0, 0)
	hold.KeepTogether, hold.Bare, hold.Tag = true, true, blockTag{bare: true}
	if v := strings.TrimSpace(doc.Attributes["title-logo-image"]); v != "" {
		b.titleLogo(v)
	}

	vl, err := b.format(b.inlines(doc.Title), frontend.TypesettingSettings{
		frontend.SettingFontWeight: frontend.FontWeight700, frontend.SettingColor: string(th.Title.Color),
	}, th.Title.Font, tp.TitleSize.SP, tp.TitleLeadng.SP, b.width, frontend.HAlignCenter)
	if err != nil {
		return err
	}
	b.add(vl, 0, tp.Gap.SP, 0)
	b.retag(vl, "H1", "")
	for _, line := range titleDetails(doc) {
		vl, err := b.format([]any{line}, frontend.TypesettingSettings{frontend.SettingColor: string(th.Base.Color)},
			th.Base.Font, tp.DetailSize.SP, tp.DetailSize.SP*14/10, b.width, frontend.HAlignCenter)
		if err != nil {
			return err
		}
		b.add(vl, 0, bag.MustSP("2pt"), 0)
	}
	b.pageBreak = true
	return nil
}

// titleLogo sets the picture of :title-logo-image: (a path or the macro
// image:path[width=40mm,alt=...]) centred above the title, tagged as a figure.
// One that cannot be read is reported and left out.
func (b *builder) titleLogo(v string) {
	target := coverTarget(v)
	attrs := macroAttrs(v)
	tp := b.th.TitlePage
	if attrs["width"] == "" && tp.LogoWidth.SP > 0 {
		attrs["width"] = strconv.FormatFloat(tp.LogoWidth.SP.ToPT(), 'f', 2, 64) + "pt"
	}
	pic, err := b.loadImage(target, attrs, b.width)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the title logo %q is left out: %v", target, err)
		return
	}
	alt := firstNonEmpty(attrs["alt"], "Logo")
	vl := node.Vpack(pic.node)
	b.add(vl, 0, tp.LogoGap.SP, (b.width-pic.w)/2).KeepTogether = true
	b.retag(vl, "Figure", alt)
}

// macroAttrs reads the options of image:path[a=b,c=d].
func macroAttrs(v string) map[string]string {
	out := map[string]string{}
	i := strings.IndexByte(v, '[')
	if i < 0 {
		return out
	}
	for _, kv := range strings.Split(strings.TrimSuffix(strings.TrimSpace(v[i+1:]), "]"), ",") {
		if k, val, ok := strings.Cut(strings.TrimSpace(kv), "="); ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(val), `"`)
		}
	}
	return out
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func versionLabel(v string) string {
	if v == "" {
		return ""
	}
	return "Version " + strings.TrimPrefix(v, "v")
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// imageMacro is image:target[options] in the text of a zone.
var imageMacro = regexp.MustCompile(`image:([^\s\[]+)\[([^\]]*)\]`)

// zoneItems turns the text of a zone of a running head or foot into items of a
// line: the text, and a small picture where the text has image:file[height=12pt].
// A picture that cannot be loaded is left out, and reported once.
func (b *builder) zoneItems(text string, width bag.ScaledPoint) []any {
	var items []any
	for {
		loc := imageMacro.FindStringSubmatchIndex(text)
		if loc == nil {
			break
		}
		if loc[0] > 0 {
			items = append(items, text[:loc[0]])
		}
		attrs := map[string]string{}
		for _, kv := range strings.Split(text[loc[4]:loc[5]], ",") {
			if k, v, ok := strings.Cut(strings.TrimSpace(kv), "="); ok {
				attrs[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		target := text[loc[2]:loc[3]]
		if pic, err := b.loadThemeImage(target, attrs, width/3); err != nil {
			if !b.warned["zone:"+target] {
				b.warned["zone:"+target] = true
				b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the image %q of the running head or foot is left out: %v", target, err)
			}
		} else {
			items = append(items, inlinePicture(pic))
		}
		text = text[loc[1]:]
	}
	if text != "" {
		items = append(items, text)
	}
	return items
}

// zone is the items of a zone, in the font, size and colour its style sets.
func (b *builder) zone(text string, zs ZoneStyle, width bag.ScaledPoint) []any {
	items := b.zoneItems(text, width)
	if len(items) == 0 || (zs.Font == "" && zs.Size == nil && zs.Color == nil) {
		return items
	}
	t := frontend.NewText()
	if zs.Font != "" {
		t.Settings[frontend.SettingFontFamily] = b.fam[zs.Font]
	}
	if zs.Size != nil {
		t.Settings[frontend.SettingSize] = zs.Size.SP
	}
	if zs.Color != nil {
		t.Settings[frontend.SettingColor] = string(*zs.Color)
	}
	t.Items = items
	return []any{t}
}

// separator puts the line or the picture between a running line and the
// text of the page: above a foot, below a head. It hangs on the line as nodes
// with no size, so the line stays where it is.
func (b *builder) separator(vl *node.VList, r Running, width bag.ScaledPoint, foot bool) {
	ru := r.Rule
	gap := ru.Gap.SP
	below := -(vl.Height + vl.Depth) - gap // y of the line, from the top of the text, for a head
	above := gap
	switch {
	case ru.Image != "":
		pic, err := b.loadThemeImage(ru.Image, map[string]string{"height": strconv.FormatFloat(ru.ImageHeight.SP.ToPT(), 'f', 3, 64) + "pt"}, width)
		if err != nil {
			if !b.warned["rule:"+ru.Image] {
				b.warned["rule:"+ru.Image] = true
				b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the separator image %q of the running head or foot is left out: %v", ru.Image, err)
			}
			return
		}
		k := node.NewKern()
		k.Kern = (width - pic.w) / 2
		box := node.Hpack(node.InsertAfter(k, k, pic.node))
		switch {
		case foot && pic.hangs:
			box.Shift = above + pic.h
		case foot:
			box.Shift = above
		case pic.hangs:
			box.Shift = below
		default:
			box.Shift = below - pic.h
		}
		hang(vl, box)
	case ru.Thickness.SP > 0:
		c := rgb(ru.Color)
		w := bag.ScaledPoint(float64(width) * float64(ru.Width) / 100)
		y := below
		if foot {
			y = above
		}
		x := (width - w) / 2
		rule := node.NewRule()
		rule.Hide = true
		rule.Pre = fmt.Sprintf("q %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f Q", c.R, c.G, c.B,
			x.ToPT(), y.ToPT()-ru.Thickness.SP.ToPT()/2, w.ToPT(), ru.Thickness.SP.ToPT())
		rule.Attributes = node.H{"origin": "running rule"}
		hang(vl, rule)
	}
}

// hang puts n, which takes no room, at the head of vl.
func hang(vl *node.VList, n node.Node) {
	holder := node.Hpack(n)
	holder.Width, holder.Height, holder.Depth = 0, 0, 0
	vl.List = node.InsertBefore(vl.List, vl.List, holder)
}

// titleDetails are the lines under the title: the author, the version and
// date, the remark of the revision.
func titleDetails(doc *ast.Document) []string {
	var lines []string
	if a := doc.Attributes["author"]; a != "" {
		lines = append(lines, a)
	}
	rev := strings.TrimSpace(strings.Join(nonEmpty(versionLabel(doc.Attributes["revnumber"]), doc.Attributes["revdate"]), ", "))
	if rev != "" {
		lines = append(lines, rev)
	}
	if r := doc.Attributes["revremark"]; r != "" {
		lines = append(lines, r)
	}
	return lines
}
