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
	rowTop := 50.0
	if len(state.Stops) > 1 {
		const boxW = 90.0
		gap := (designWidth - boxW) / float64(len(state.Stops)-1)
		for i, name := range state.Stops {
			col := i
			if state.Reverse {
				col = len(state.Stops) - 1 - i
			}
			left := float64(col) * gap
			cell(name, left, 52, boxW, 40, 16, ColorNodeFill, ColorInk, true)
			if i+1 < len(state.Stops) {
				from, to := left+boxW, left+gap
				if state.Reverse {
					from, to = left, left-gap+boxW
				}
				figure.Elements = append(figure.Elements, &Line{X1: x + from*scale, X2: x + to*scale, Y1: y + 72*scale, Y2: y + 72*scale, Color: ColorAccent, Width: 2 * scale, HeadEnd: true})
			}
		}
		rowTop = 99
	}
	for i, row := range state.Rows {
		top := rowTop + float64(i)*43
		cell(row.Label, 0, top, 198, 40, 16, ColorStage, ColorInk, false)
		cell(row.Value, 201, top, 219, 40, 17, ColorFocusFill, ColorInk, true)
	}
	figure.H = (rowTop + float64(len(state.Rows))*43) * scale
	return figure
}
