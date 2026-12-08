# galley: boxes with rounded corners, borders and admonition bars

Status: implemented, slices R1 to R4 (R5 is not planned). Replaces the one line of backlog item B-18.

## Today

- A block that holds other blocks (example, sidebar, quote, listing and literal, admonition) is set as a one-cell table (`pkg/render/pdf/boxes.go`): the table draws the background and four straight border lines, the cell holds the content, and the box may break between pages.
- The theme has one shared group, `block` (`padding`, `border-color`, `border-width`, `sidebar-background`, `quote-bar`, `quote-bar-width`), a group `admonition` (`padding`, `bar-width`, `background`, one colour per kind) and `code` (`background`, no border). An admonition is a coloured bar on the left edge, full height, and a label.
- The corners are square.

## Wanted

1. Every box kind may have rounded corners, a border of its own width and colour, and a background.
2. An admonition with rounded corners draws its bar differently: inside the box, a little away from the border, shorter, with round ends that look concentric to the corners of the box.
3. All of it is set in the theme. With the defaults the output does not change: radius 0 is the box of today.

## Theme

The kinds are `example`, `sidebar`, `quote`, `code` (listing and literal blocks) and `admonition`. Each has the keys below; a key that is not set takes the value of its fallback.

| Key | Meaning | Fallback |
|---|---|---|
| `radius` | radius of the four corners; `0pt` is square | `block.radius`, then `0pt` |
| `border-width` | width of the line around the box; `0pt` is none | `block.border-width` (admonition and code: `0pt`) |
| `border-color` | colour of that line | `block.border-color` |
| `background` | fill, or none | the existing key of the kind (`sidebar-background`, `admonition.background`, `code.background`) |
| `padding` | room inside, between the border and the content | `block.padding` |

The group `block` stays and is the default of the kinds, so a theme that only sets `block.radius: 6pt` rounds example, sidebar and quote boxes. The old keys keep working; the theme check does not warn about them.

Admonition only:

| Key | Meaning | Default |
|---|---|---|
| `bar-width` | thickness of the bar (exists) | `3pt` |
| `bar-color` | colour of the bar; today the colour of the kind | the kind's colour (`note`, `tip`, ...) |
| `bar-inset` | distance from the inner edge of the border to the bar, when the corners are rounded | `2pt` |
| `bar-arc` | how far the bar wraps round each corner, in degrees: `0` stops it where the straight side ends, `45` is the most | `0` |

Validation (theme check): lengths are not negative; `radius` is at most half the shorter side of any box it is drawn on, and is cut to that when it is not (reported once as `pdf.box`, severity info, not an error, because the size of a box depends on its content); `bar-arc` is between 0 and 45; `bar-width` plus `bar-inset` plus the border width is less than the padding on the left, else the bar would touch the text (an error of the check).

## Geometry

All figures are measured from the outer edge of the box. `R` is the radius, `w` the border width, `t` the bar width, `g` the bar inset.

- **Border.** A closed path: four straight sides joined by quarter circles of radius `R`, stroked inside the path with width `w` (the stroke follows the edge, half in and half out, and the box is shrunk by `w/2` on each side so that the outer size does not change). `R` is the outer radius; the centre line of the border has radius `R - w/2`.
- **Background.** The same path, filled, under the border and the content.
- **Square admonition (`R = 0`).** As today: the bar is flat, `t` wide, at the left edge, over the full height. `bar-inset` is not used.
- **Rounded admonition (`R > 0`).** The bar is a stroke with round caps, `t` wide, whose axis runs along the left side at the distance `a = w + g + t/2` from the outer edge. The axis begins and ends where the corner arcs begin, that is at the distance `R` from the top and from the bottom edge, so the bar is shorter than the box by `2R` before the caps. The caps are half circles of radius `t/2` centred on those points. The axis is tangent to the circle of radius `R - a` about the centre of the corner, and so the end of the bar sits on a curve that is concentric with the corner. With `bar-arc = φ > 0` the axis goes on along that circle for `φ` degrees at each end, the cap ending the arc. If `R - a < t/2` (the bar would not fit in the corner) `φ` is taken as 0 and the caps are flat, and this is reported once as `pdf.box`.
- **Content.** The left padding of the admonition grows by `g + t` (a rounded bar lies inside the box, not on its edge), so text does not move toward the bar.

## A box that breaks between pages

A box can be split. Where it is split the border is open: the top part has the top corners rounded and no bottom edge, the next part has no top edge and the bottom corners rounded, and a part in the middle has neither. The sides run to the page's text area. The bar of an admonition is cut the same way: its round cap only where the box really begins or ends, and a straight cut at a page break. The background fills each part to its edge.

## Drawing

The one-cell table cannot draw a curved edge. A new drawing step puts the shapes behind the content of the box: a node that paints a path (fill, stroke, round or butt caps) in the page's own coordinates, kept in `pkg/typeset/node`, and written to the content stream as lines and cubic Bézier curves (a quarter circle is four-thirds of `tan(π/8)` times the radius from each end; the constant is 0.5523). The box then is: the shape node, then the content. For a box with square corners and no bar the table's lines and background stay in use, so the output of every existing document is identical, byte for byte.

PDF/UA: the shapes are artifacts (marked content `/Artifact`), not part of the structure tree, as the table borders are now. PDF/A: only vector paths and DeviceRGB colours, which both profiles allow. The colour of a border line may have no alpha.

## Slices

Each slice has tests first and at least 80 per cent patch coverage; each ends with the sample document and veraPDF clean for `pdfa=3b` and `pdfua=1`.

- **R1: the path node.** Rounded rectangle path (fill and stroke) in `node` and in the writer; unit tests of the content stream for radius 0, a normal radius, and a radius cut to half the side.
- **R2: the theme.** The keys, the fallbacks, the checks, `theme dump` and the default theme; tests of each check and of the fallback chain.
- **R3: boxes.** Example, sidebar, quote, code with radius, border width and colour; the split boxes with open edges; sample.
- **R4: admonitions.** The inset bar with round ends, `bar-arc`, the extra padding; sample with the five kinds, at several radii.
- **R5: later.** Rounded outer corners of tables; a different radius per corner; shadows. None is planned.

## Open questions

Decisions (answered by the owner):

1. `quote` stays a plain bar unless `quote.border-width` is above 0 or `quote.background` is set; it is then a box (no bar).
2. `bar-arc` stays, from 0 to 45 degrees, default 0: the owner found the small arc good and larger ones not needed.
3. A box that splits over a page break is open there: square corners, no line, the bar runs to the edge.

Implementation notes (as built): the shape is drawn by the table cell (`TableCell.Decorate`), not a new node, so splits and open edges come from the table's row splitter; the border is an even-odd filled ring, not a stroke; the border width falls back to `block.border-width` for `example` only (sidebar, quote, code, admonition: 0); a radius larger than half the shorter side is cut when drawing and is not reported; the padding of a rounded admonition grows by `bar-width` plus `bar-inset`, so there is no check against the padding.
