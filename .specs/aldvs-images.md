# Images: alignment, border, width and text wrap

Status: implemented (PR to follow). Backlog: B-16 (images part).

## Theme

The group `image`:

| key | meaning | default |
|---|---|---|
| `align` | `left`, `center` or `right` | `center` |
| `width` | the most of the text width an image takes; a smaller image is not enlarged | `100%` |
| `border-width` | line round the image, inside its edge; `0pt` is none | `0pt` |
| `border-color` | colour of that line | `#cccccc` |
| `wrap-gap` | space between a floated image and the text | `10pt` |

`caption.align` (`left`, `center` or `right`, default `center`) places the caption of a figure against the picture: it is as wide as the picture, or half the text when the picture is narrower, and sits at the picture's left edge, middle or right edge, with its text aligned the same way. It stays inside the text.

An image macro may override `align` (`align=left|center|right`) and `width`. 
## Wrap

`float=left` or `float=right` (or the role `left` or `right`) sets the image at that edge, and the paragraph that follows runs round it: its first lines are as much narrower as the image and the gap are wide, for as many lines as the image and its caption are tall, then the lines are full width again. The text is above (blocks before), beside, and below (the rest of the paragraph).

Limits, by design of the first version:

- Only the paragraph right after the image runs round it. If that paragraph is shorter than the image, the room under it is kept, so the next block does not run into the image.
- When another kind of block follows (a list, a table, a heading, a box), or nothing does, the image is set as a plain figure at its edge.
- The lines beside the image stay together on one page (orphans = their number).
- An image as wide as the text is not floated.
- The caption sits under the image, in the width of the image.
