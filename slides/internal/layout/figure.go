package layout

import (
	"fmt"
	"slices"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
)

// Figure draws one step of a scene as a still figure of its own, for a
// page that is not a slide, such as a chapter of the book. It draws the
// diagram as the step leaves it: the events of that step, its main
// event, its nodes in focus. The step does not have to be a checkpoint,
// and the figure does not depend on the steps before it.
//
// A map is drawn whole, as on the pages of the pptx; a ladder from the
// first row to the last row that the step draws, without scrolling. The
// steps are not numbered on the figure: the text beside it is the
// chapter, not the list of the steps of the scene. Under the diagram are
// the fields of the events that the step details, as on its page of the
// pptx: on paper, the values that a step shows have to be there too.
func Figure(m *deck.Model, s *deck.Scene, stepID string) (*FigureShapes, error) {
	k := slices.IndexFunc(s.Steps, func(st deck.Step) bool { return st.ID == stepID })
	if k < 0 {
		return nil, fmt.Errorf("scene %s has no step %s", s.ID, stepID)
	}
	diagram := Draw(m, s)
	if len(diagram.Problems) > 0 {
		return nil, fmt.Errorf("scene %s: %v", s.ID, diagram.Problems)
	}
	for i := range diagram.Events {
		diagram.Events[i].Number = 0
	}
	for _, in := range diagram.Interiors {
		for i := range in.Events {
			in.Events[i].Number = 0
		}
		for i := range in.Through {
			in.Through[i].Number = 0
		}
	}
	step := s.Steps[k]
	if step.State != nil {
		return StateFigure(step.State, 0, 0, 420), nil
	}
	camera := diagram.Whole(k)
	if diagram.View == deck.ViewLadder {
		// The rows from the first that the step draws to the last: a
		// step that starts again with "only" leaves no empty rows above
		// its own.
		first, last := -1, 0
		for i, e := range diagram.Events {
			if slices.Contains(step.Events, e.ID) {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		first = max(first, 0)
		head := ladderTop + ladderHeadH + ladderRowH*0.9
		camera.Y = float64(first) * ladderRowH
		camera.H = min(head+float64(last-first+1)*ladderRowH, diagram.Bounds.Y+diagram.Bounds.H-camera.Y)
		// The inside of an open node hangs under the last row.
		if o := diagram.Opens[k]; o != nil {
			frame := o.Frame(diagram.Interior(o.Node))
			camera.H = frame.Y + frame.H + diagramMargin/2 - camera.Y
		}
	}
	f := &FigureShapes{Elements: drawDiagram(diagram, s, k, camera, 1, 0, 0), W: camera.W, H: camera.H}
	if fields := (builder{scale: figureFieldScale}).fields(m, step.Detail); len(fields) > 0 {
		top := camera.H + figureFieldGap
		f.Elements = append(f.Elements, placeFields(fields, 0, top, camera.W)...)
		f.H = top + fieldsHeight(fields, camera.W)
	}
	shown := diagram.Shown(k, step)
	if o := diagram.Opens[k]; o != nil {
		for _, e := range diagram.Interior(o.Node).Events {
			if e.Kind == deck.EventFlow && slices.Contains(step.Events, e.ID) {
				shown = append(shown, e)
			}
		}
	}
	for _, e := range shown {
		if e.Kind != deck.EventProcess && !slices.Contains(f.Families, e.Family) {
			f.Families = append(f.Families, e.Family)
		}
	}
	slices.SortFunc(f.Families, func(a, b string) int { return slices.Index(Families, a) - slices.Index(Families, b) })
	return f, nil
}

// The fields under a figure are drawn larger than on a page of the pptx,
// since a figure is scaled down to the width of a column of text.
const (
	figureFieldScale = 1.5
	figureFieldGap   = 20.0
)

// FigureShapes is a still figure: its shapes, its size in diagram units,
// and the families of the lines that it draws, for its legend.
type FigureShapes struct {
	Elements []Element
	W, H     float64
	Families []string
}
