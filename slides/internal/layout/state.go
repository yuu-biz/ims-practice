package layout

import "github.com/yuu-biz/ims-practice/slides/internal/deck"

// StateFigure places the owner above the values that a reader must compare.
// The same text boxes are SVG elements in HTML and editable shapes in PPTX.
func StateFigure(state *deck.StatePanel, x, y, width float64) *FigureShapes {
	const designWidth = 420.0
	scale := width / designWidth
	figure := &FigureShapes{W: width}
	cell := func(text string, left, top, w, h, size float64, fill, ink string, bold bool) {
		figure.Elements = append(figure.Elements, &TextBox{
			Name: text, X: x + left*scale, Y: y + top*scale, W: w * scale, H: h * scale,
			Inset: 8 * scale, Fill: fill, Anchor: AnchorMiddle,
			Paragraphs: []Paragraph{{Runs: []Run{{Text: text}}, Size: size * scale,
				LineHeight: size * 1.2 * scale, Color: ink, Bold: bold}},
		})
	}
	cell(state.Owner, 0, 0, designWidth, 46, 20, ColorInk, ColorWhite, true)
	for i, row := range state.Rows {
		top := 50 + float64(i)*43
		cell(row.Label, 0, top, 198, 40, 16, ColorStage, ColorInk, false)
		cell(row.Value, 201, top, 219, 40, 17, ColorFocusFill, ColorInk, true)
	}
	figure.H = (50 + float64(len(state.Rows))*43) * scale
	return figure
}
