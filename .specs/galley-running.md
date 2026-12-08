# Running heads and feet: separator and zone styles

Status: implemented. The groups `header` and `footer` of the theme.

## Separator

`rule` sits between the line and the text of the page: above a foot, below a head.

| key | meaning | default |
|---|---|---|
| `width` | share of the text width, centred | `100%` |
| `thickness` | thickness of the line; `0pt` is none | `0pt` |
| `color` | colour of the line | `#999999` |
| `gap` | space between the line and the text of the head or foot | `3mm` |
| `image` | a PNG, JPEG or SVG instead of the line, centred; an unreadable file is left out and reported (`pdf.image`) | none |
| `image-height` | height of that picture | `8mm` |

The line and the picture take no room: the head and foot stay where they are, and the gap is measured outwards from the text.

## Zone styles

`font` (serif, sans or mono, default serif) joins `size` and `color` as the style of the whole line. `left`, `center` and `right` each take `font`, `size` and `color`, and a key left out takes the value of the line. A larger size in one zone makes the line taller.
