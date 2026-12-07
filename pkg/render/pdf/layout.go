package pdf

// setLayout makes the builder set for a portrait or a landscape page, as the
// page-layout attribute of a section says; "" keeps the layout. The next
// block carries the new area, which starts a page. It returns the layout
// before, for restoreLayout.
func (b *builder) setLayout(name string) (previous bool) {
	previous = b.landscape
	switch name {
	case "landscape":
		b.useLayout(true)
	case "portrait":
		b.useLayout(false)
	}
	return previous
}

// restoreLayout goes back to the layout before a section.
func (b *builder) restoreLayout(landscape bool) { b.useLayout(landscape) }

func (b *builder) useLayout(landscape bool) {
	if landscape == b.landscape {
		return
	}
	b.landscape = landscape
	i := 0
	if landscape {
		i = 1
	}
	a := b.areas[i]
	b.width, b.areaH, b.noteWidth = a.Width, a.Height, a.Width
	b.pendingArea = &a
}
