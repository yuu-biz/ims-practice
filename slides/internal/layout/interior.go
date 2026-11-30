package layout

import (
	"fmt"
	"math"
	"slices"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
)

// A step that opens a node shows the inside of the node in place of its
// box: a frame with the name of the node at its top, the parts of the
// node on a small grid, the values that the parts hold, one to a chip,
// and the flows of values from one part to another. A value is the
// largest text of the frame: it is what the step is about.
//
// On a map the frame covers the box of its node and grows out of it; it
// keeps one place in every step of the scene. The messages that a step
// draws to or from the open node are drawn to or from the part that
// handles them, or to the frame, and their labels move out of its way.
// On a ladder the frame hangs under the last row that the step draws,
// from the lifeline of its node, where the rows of the later steps will
// come: it moves down as the steps add rows, and the rows keep their
// places.

// Sizes of the inside of a node, in diagram units.
const (
	InteriorNameSize = 24.0
	InteriorRoleSize = 17.0
	PartLabelSize    = 25.0
	ValueSize        = 44.0
	ValueNoteSize    = 18.0

	interiorPad    = 22.0
	interiorHeadH  = 50.0
	interiorColGap = 36.0
	interiorRowGap = 36.0
	partPad        = 14.0
	partHeadH      = 44.0
	partMinW       = 220.0
	partMaxW       = 440.0
	partEmptyH     = 54.0
	chipPadX       = 10.0
	chipH          = 84.0
	chipGap        = 8.0
	// A frame on a map keeps this far from the nodes that it does not
	// cover, and further, room for a label, from the nodes that send to
	// it or take from it; on a ladder it hangs this far under the last
	// row.
	frameClearance = 14.0
	labelRoomX     = 100.0
	labelRoomY     = 66.0
	frameUnderRow  = 30.0
)

// InteriorShape is the inside of a node that some step of a scene opens.
// Its parts, values and flows are placed from the top left corner of its
// frame, which is W by H; each step that opens the node puts the frame
// at its place (Diagram.Opens).
type InteriorShape struct {
	Node  string
	W, H  float64
	Label string
	Role  []deck.Span
	// Head is the box of the name and the role of the node, at the top
	// left of the frame; the role starts at RoleX.
	Head  Box
	RoleX float64
	Parts []PartShape
	// Events are the values and the flows of the node that the scene
	// draws.
	Events []EventShape
	// Through are, on a map, the messages that a step draws to or from
	// the node while it is open: to or from a part, or the frame, with
	// their labels outside it. They are placed on the diagram, not in
	// the frame.
	Through []EventShape
	// Tether, for a frame beside its node, is the line from the node to
	// the frame, placed from the top left corner of the frame.
	Tether [4]float64
}

// PartShape is the box of one part of a node, with its name at its top.
type PartShape struct {
	ID    string
	Box   Box
	Label []deck.Span
}

// Opening is where a step shows the inside of the node it opens: the
// frame with its top left corner at (X, Y), grown out of From. Under are
// the other nodes that the frame covers in part: they are left out while
// it is open, rather than peek out from under it. Aside tells a frame
// beside its node, where the nodes around leave no room over it.
type Opening struct {
	Node  string
	X, Y  float64
	From  Box
	Under []string
	Aside bool
}

// Frame is the box of the frame of the opening.
func (o *Opening) Frame(in *InteriorShape) Box { return Box{o.X, o.Y, in.W, in.H} }

// Interior returns the inside of a node that the scene opens, if any.
func (d *Diagram) Interior(node string) *InteriorShape {
	for _, in := range d.Interiors {
		if in.Node == node {
			return in
		}
	}
	return nil
}

// Through returns the shape of a message drawn while the node is open.
func (in *InteriorShape) through(id string) (EventShape, bool) {
	for _, e := range in.Through {
		if e.ID == id {
			return e, true
		}
	}
	return EventShape{}, false
}

// Shown returns the shapes of the events that a step draws, on the map
// or the ladder: the message to or from an open node as it is drawn
// while the node is open. The values and the flows inside the node are
// not among them; they are in its interior.
func (d *Diagram) Shown(k int, step deck.Step) []EventShape {
	var in *InteriorShape
	if o := d.Opens[k]; o != nil {
		in = d.Interior(o.Node)
	}
	var out []EventShape
	for _, e := range d.Events {
		if !slices.Contains(step.Events, e.ID) {
			continue
		}
		if in != nil {
			if t, ok := in.through(e.ID); ok {
				e = t
			}
		}
		out = append(out, e)
	}
	return out
}

// valueCaption is the small line above a value: the number of its step
// and its note, such as "④ nonce".
func valueCaption(e EventShape) string {
	if e.Number > 0 {
		if e.Note == "" {
			return numberMark(e.Number)
		}
		return numberMark(e.Number) + " " + e.Note
	}
	return e.Note
}

// ValueCaption is the small line above a value in its chip.
func (e EventShape) ValueCaption() string { return valueCaption(e) }

// layoutInterior places the parts of a node, the values that the scene
// draws in them and the flows between them, in a frame of their own.
func layoutInterior(m *deck.Model, s *deck.Scene, node deck.Node, numbers map[string]int) (*InteriorShape, []string) {
	var problems []string
	in := &InteriorShape{Node: node.ID, Label: node.Label, Role: node.Role}
	var events []deck.Event
	for _, id := range s.Events() {
		if e, _ := m.Event(id); e.Kind.Inside() && e.Actor == node.ID {
			events = append(events, e)
		}
	}
	// The slots of each part, in the order in which the scene first
	// fills them, and the widths that their values need.
	slots := map[string][]string{}
	widths := map[string]float64{}
	for _, p := range node.Parts {
		widths[p.ID] = max(partMinW, textWidth(deck.PlainText(p.Label), PartLabelSize, false, true)+2*partPad)
	}
	for _, e := range events {
		if e.Kind != deck.EventValue {
			continue
		}
		if !slices.Contains(slots[e.AtPart], e.Slot) {
			slots[e.AtPart] = append(slots[e.AtPart], e.Slot)
		}
		_, shape := eventShape(m, e.ID, numbers)
		need := max(textWidth(shape.Label, ValueSize, false, true), textWidth(valueCaption(shape), ValueNoteSize, false, false)) + 2*chipPadX
		widths[e.AtPart] = max(widths[e.AtPart], need+2*partPad)
	}
	for _, p := range node.Parts {
		if widths[p.ID] > partMaxW {
			problems = append(problems, fmt.Sprintf("part %s.%s is wider than a part can be; say its name or its values in fewer words", node.ID, p.ID))
			widths[p.ID] = partMaxW
		}
	}
	height := func(part string) float64 {
		n := float64(len(slots[part]))
		if n == 0 {
			return partHeadH + partEmptyH + partPad
		}
		return partHeadH + n*chipH + (n-1)*chipGap + partPad
	}
	// The grid: a column for each column that a part names, a row for
	// each row, as wide and as tall as its largest part.
	var cols, rows []float64
	for _, p := range node.Parts {
		if !slices.Contains(cols, p.Col) {
			cols = append(cols, p.Col)
		}
		if !slices.Contains(rows, p.Row) {
			rows = append(rows, p.Row)
		}
	}
	slices.Sort(cols)
	slices.Sort(rows)
	colW := make([]float64, len(cols))
	rowH := make([]float64, len(rows))
	for _, p := range node.Parts {
		c, r := slices.Index(cols, p.Col), slices.Index(rows, p.Row)
		colW[c] = max(colW[c], widths[p.ID])
		rowH[r] = max(rowH[r], height(p.ID))
	}
	// The gaps between the columns and the rows leave room for the
	// labels of the flows that cross them.
	colGap := make([]float64, max(len(cols)-1, 0))
	rowGap := make([]float64, max(len(rows)-1, 0))
	for i := range colGap {
		colGap[i] = interiorColGap
	}
	for i := range rowGap {
		rowGap[i] = interiorRowGap
	}
	for _, e := range events {
		if e.Kind != deck.EventFlow {
			continue
		}
		a, _ := node.Part(e.FromPart)
		b, _ := node.Part(e.ToPart)
		_, shape := eventShape(m, e.ID, numbers)
		sizeLabel(&shape, false)
		ca, cb := slices.Index(cols, a.Col), slices.Index(cols, b.Col)
		ra, rb := slices.Index(rows, a.Row), slices.Index(rows, b.Row)
		if ra == rb && math.Abs(float64(ca-cb)) == 1 {
			i := min(ca, cb)
			colGap[i] = max(colGap[i], shape.LabelW+32)
		}
		if ca == cb && math.Abs(float64(ra-rb)) == 1 {
			i := min(ra, rb)
			rowGap[i] = max(rowGap[i], shape.LabelH+36)
		}
	}
	gridW, gridH := 0.0, 0.0
	for i, w := range colW {
		gridW += w
		if i > 0 {
			gridW += colGap[i-1]
		}
	}
	for i, h := range rowH {
		gridH += h
		if i > 0 {
			gridH += rowGap[i-1]
		}
	}
	nameW := textWidth(node.Label, InteriorNameSize, false, true)
	roleW := textWidth(deck.PlainText(node.Role), InteriorRoleSize, false, false)
	headW := nameW
	if roleW > 0 {
		headW += 14 + roleW
	}
	in.W = max(gridW, headW) + 2*interiorPad
	in.H = interiorHeadH + gridH + interiorPad
	in.Head = Box{interiorPad, 8, headW, interiorHeadH - 14}
	in.RoleX = interiorPad + nameW + 14
	left := (in.W - gridW) / 2
	parts := map[string]Box{}
	for _, p := range node.Parts {
		c, r := slices.Index(cols, p.Col), slices.Index(rows, p.Row)
		x, y := left, interiorHeadH
		for i := 0; i < c; i++ {
			x += colW[i] + colGap[i]
		}
		for i := 0; i < r; i++ {
			y += rowH[i] + rowGap[i]
		}
		b := Box{x, y, colW[c], rowH[r]}
		parts[p.ID] = b
		in.Parts = append(in.Parts, PartShape{ID: p.ID, Box: b, Label: p.Label})
	}
	// The values, a chip for each slot of their part.
	for _, e := range events {
		if e.Kind != deck.EventValue {
			continue
		}
		_, shape := eventShape(m, e.ID, numbers)
		b := parts[e.AtPart]
		i := float64(slices.Index(slots[e.AtPart], e.Slot))
		shape.Box = Box{b.X + partPad, b.Y + partHeadH + i*(chipH+chipGap), b.W - 2*partPad, chipH}
		shape.Slot, shape.Part = e.Slot, e.AtPart
		shape.LabelX, shape.LabelY = shape.Box.Center()
		shape.LabelW, shape.LabelH = shape.Box.W, shape.Box.H
		in.Events = append(in.Events, shape)
	}
	// The flows, from part to part, with their labels where no part and
	// no other label is.
	var labels []EventShape
	for _, e := range events {
		if e.Kind != deck.EventFlow {
			continue
		}
		_, shape := eventShape(m, e.ID, numbers)
		a, b := parts[e.FromPart], parts[e.ToPart]
		ax, ay := a.Center()
		bx, by := b.Center()
		ux, uy := bx-ax, by-ay
		n := math.Hypot(ux, uy)
		nx, ny := uy/n, -ux/n
		// A flow and a flow back between the same parts get a lane each.
		offset := 0.0
		for _, o := range events {
			if o.Kind == deck.EventFlow && o.FromPart == e.ToPart && o.ToPart == e.FromPart {
				offset = 9
			}
		}
		ox, oy := nx*offset, ny*offset
		x1, y1 := clipToBox(ax+ox, ay+oy, bx+ox, by+oy, a.grow(3, 3))
		x2, y2 := clipToBox(bx+ox, by+oy, ax+ox, ay+oy, b.grow(5, 5))
		shape.X1, shape.Y1, shape.X2, shape.Y2 = x1, y1, x2, y2
		sizeLabel(&shape, false)
		cover := func(box Box) float64 {
			area := overlapArea(box, in.Head)
			for _, p := range parts {
				area += overlapArea(box, p.grow(4, 4))
			}
			for _, l := range labels {
				if drawnTogether(s, l.ID, e.ID) {
					area += overlapArea(box, l.LabelBox().grow(2, 2))
				}
			}
			return area
		}
		lift := 6 + labelReach(shape.LabelW, shape.LabelH, nx, ny)
		placeLabel(&shape, x1, y1, x2, y2, nx, ny, lift, labelSpots, cover)
		if cover(shape.LabelBox()) > 0 {
			problems = append(problems, fmt.Sprintf("the label of the flow %s inside %s covers a part or another label; put its parts further apart", e.ID, node.ID))
		}
		labels = append(labels, shape)
		in.Events = append(in.Events, shape)
	}
	return in, problems
}

// overlapArea is the area that two boxes share.
func overlapArea(a, b Box) float64 {
	if !a.overlaps(b) {
		return 0
	}
	return (min(a.X+a.W, b.X+b.W) - max(a.X, b.X)) * (min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y))
}

// crosses reports whether the segment from (x1, y1) to (x2, y2) passes
// through the box.
func crosses(x1, y1, x2, y2 float64, b Box) bool {
	t0, t1 := 0.0, 1.0
	dx, dy := x2-x1, y2-y1
	for _, c := range [][2]float64{{-dx, x1 - b.X}, {dx, b.X + b.W - x1}, {-dy, y1 - b.Y}, {dy, b.Y + b.H - y1}} {
		p, q := c[0], c[1]
		if p == 0 {
			if q < 0 {
				return false
			}
			continue
		}
		r := q / p
		if p < 0 {
			t0 = max(t0, r)
		} else {
			t1 = min(t1, r)
		}
		if t0 > t1 {
			return false
		}
	}
	return true
}

// openSteps are the steps of a scene that open the node.
func openSteps(s *deck.Scene, node string) []int {
	var out []int
	for k, st := range s.Steps {
		if st.Open == node {
			out = append(out, k)
		}
	}
	return out
}

// openedNodes are the nodes that some step of the scene opens, in the
// order of the model.
func openedNodes(m *deck.Model, s *deck.Scene) []deck.Node {
	var out []deck.Node
	for _, n := range m.Nodes {
		if len(openSteps(s, n.ID)) > 0 {
			out = append(out, n)
		}
	}
	return out
}

// openOnMap places the inside of each node that a step of a map opens:
// its frame over the box of the node, and the messages that the steps
// draw to or from it while it is open.
func (d *Diagram) openOnMap(m *deck.Model, s *deck.Scene, boxes map[string]Box) {
	numbers := s.FirstActive()
	d.Opens = make([]*Opening, len(s.Steps))
	base := map[string]EventShape{}
	for _, e := range d.Events {
		base[e.ID] = e
	}
	for _, node := range openedNodes(m, s) {
		in, problems := layoutInterior(m, s, node, numbers)
		d.Problems = append(d.Problems, problems...)
		steps := openSteps(s, node.ID)
		// What the steps that open the node draw: the messages to and
		// from it, which come out of the frame, and the others, which the
		// frame must leave in sight.
		var touching, others []string
		ends := map[string]bool{}
		for _, k := range steps {
			for _, id := range s.Steps[k].Events {
				e, ok := base[id]
				if !ok || slices.Contains(touching, id) || slices.Contains(others, id) {
					continue
				}
				if e.Kind == deck.EventProcess && e.Nodes[0] == node.ID {
					// Reported where the process is placed.
					continue
				}
				if slices.Contains(e.Nodes, node.ID) {
					touching = append(touching, id)
					for _, n := range e.Nodes {
						ends[n] = true
					}
				} else {
					others = append(others, id)
				}
			}
		}
		var hard, soft []Box
		for _, id := range s.Nodes {
			if id == node.ID {
				continue
			}
			if ends[id] {
				hard = append(hard, boxes[id].grow(labelRoomX, labelRoomY))
			} else {
				soft = append(soft, boxes[id].grow(frameClearance, frameClearance))
			}
		}
		var lines [][4]float64
		for _, id := range others {
			e := base[id]
			if e.Kind == deck.EventProcess {
				hard = append(hard, e.Box)
				continue
			}
			hard = append(hard, e.LabelBox())
			lines = append(lines, [4]float64{e.X1, e.Y1, e.X2, e.Y2})
		}
		nb := boxes[node.ID]
		frame := placeFrame(nb, in.W, in.H, hard, soft, lines)
		// Where the nodes around are too near for the frame to cover its
		// node, it opens beside it, above or below, tied to it.
		aside := false
		if blocked(frame, hard, lines) {
			if f, ok := placeAside(nb, in.W, in.H, hard, soft, lines); ok {
				frame, aside = f, true
			}
		}
		for _, b := range hard {
			if frame.overlaps(b) {
				d.Problems = append(d.Problems, fmt.Sprintf("the inside of %s covers a node, a label or a process that a step draws while it is open; place the nodes further apart, or hide it in those steps", node.ID))
				break
			}
		}
		for _, l := range lines {
			if crosses(l[0], l[1], l[2], l[3], frame) {
				d.Problems = append(d.Problems, fmt.Sprintf("the inside of %s covers a line that a step draws while it is open; hide it in those steps", node.ID))
				break
			}
		}
		var under []string
		for _, id := range s.Nodes {
			if id != node.ID && frame.overlaps(boxes[id]) {
				under = append(under, id)
			}
		}
		if aside {
			in.Tether = tether(nb, frame)
		}
		for _, k := range steps {
			d.Opens[k] = &Opening{Node: node.ID, X: frame.X, Y: frame.Y, From: nb, Under: under, Aside: aside}
		}
		d.through(m, s, in, frame, aside, touching, boxes, base)
		d.Interiors = append(d.Interiors, in)
	}
}

// Whole is the whole diagram as step k leaves it: the map, and the inside
// of the node that the step opens with the labels of the messages
// through its frame. A still page and a figure of a map show it.
func (d *Diagram) Whole(k int) Box {
	view := d.Bounds
	if o := d.Opens[k]; o != nil && d.View == deck.ViewMap {
		in := d.Interior(o.Node)
		view = view.union(o.Frame(in).grow(diagramMargin/2, diagramMargin/2))
		for _, e := range in.Through {
			view = view.union(e.LabelBox().grow(diagramMargin/2, diagramMargin/2))
		}
	}
	return view
}

// blocked reports whether a frame covers a box or a line that it must
// leave in sight.
func blocked(frame Box, hard []Box, lines [][4]float64) bool {
	for _, b := range hard {
		if frame.overlaps(b) {
			return true
		}
	}
	for _, l := range lines {
		if crosses(l[0], l[1], l[2], l[3], frame) {
			return true
		}
	}
	return false
}

// placeAside puts a frame of w by h above or below the box of its node,
// across its middle, where it covers nothing in hard and as little of
// soft as it can, nearest to the node first.
func placeAside(node Box, w, h float64, hard, soft []Box, lines [][4]float64) (Box, bool) {
	cx, _ := node.Center()
	best, bestScore := Box{}, math.Inf(1)
	const step = 10.0
	for gap := asideGap; gap <= asideGap+3*mapCellH; gap += step {
		for _, y := range []float64{node.Y + node.H + gap, node.Y - gap - h} {
			for x := cx - w + 60; x <= cx-60+0.01; x += step {
				b := Box{x, y, w, h}
				if blocked(b, hard, lines) {
					continue
				}
				score := gap + math.Abs(x+w/2-cx)
				for _, o := range soft {
					score += 1e2 * overlapArea(b, o)
				}
				if score < bestScore {
					best, bestScore = b, score
				}
			}
		}
		if bestScore < math.Inf(1) {
			return best, true
		}
	}
	return Box{}, false
}

// tether is the line from the box of a node to the frame beside it, in
// the frame's own place: from the middle of the side of the node that
// faces the frame.
func tether(node, frame Box) [4]float64 {
	cx, _ := node.Center()
	x := min(max(cx, frame.X+24), frame.X+frame.W-24)
	if frame.Y > node.Y {
		return [4]float64{cx - frame.X, node.Y + node.H - frame.Y, x - frame.X, 0}
	}
	return [4]float64{cx - frame.X, node.Y - frame.Y, x - frame.X, frame.H}
}

// asideGap is how far a frame beside its node keeps from it.
const asideGap = 40.0

// placeFrame puts a frame of w by h over the box of its node, as near
// to centred on it as the room allows: where it covers no box in hard,
// then as little of soft and of the lines as it can.
func placeFrame(node Box, w, h float64, hard, soft []Box, lines [][4]float64) Box {
	cx, cy := node.Center()
	x0, y0 := cx-w/2, cy-h/2
	best, bestScore := Box{x0, y0, w, h}, math.Inf(1)
	const step = 10.0
	for x := node.X + node.W - w; x <= node.X+0.01; x += step {
		for y := node.Y + node.H - h; y <= node.Y+0.01; y += step {
			b := Box{x, y, w, h}
			score := math.Abs(x-x0) + math.Abs(y-y0)
			for _, o := range hard {
				score += 1e6 * overlapArea(b, o)
			}
			for _, o := range soft {
				score += 1e2 * overlapArea(b, o)
			}
			for _, l := range lines {
				if crosses(l[0], l[1], l[2], l[3], b) {
					score += 1e9
				}
			}
			if score < bestScore {
				best, bestScore = b, score
			}
		}
	}
	return best
}

// through places the messages that the steps draw to or from an open
// node: from the part that sends them, or to the part that takes them,
// with their labels outside the frame.
func (d *Diagram) through(m *deck.Model, s *deck.Scene, in *InteriorShape, frame Box, aside bool, ids []string, boxes map[string]Box, base map[string]EventShape) {
	partAt := func(id string) (Box, bool) {
		for _, p := range in.Parts {
			if p.ID == id {
				return Box{frame.X + p.Box.X, frame.Y + p.Box.Y, p.Box.W, p.Box.H}, true
			}
		}
		return Box{}, false
	}
	var placed []EventShape
	var lines [][4]float64
	for _, id := range ids {
		e, _ := m.Event(id)
		shape := base[id]
		shape.Part = e.PartAt(in.Node)
		end := frame
		if b, ok := partAt(shape.Part); ok {
			end = b
		}
		from, to := boxes[e.From], boxes[e.To]
		if e.From == in.Node {
			from = end
		} else {
			to = end
		}
		x1, y1, x2, y2, sideX, sideY := laneLine(from, to, shape.lane, shape.Undirected)
		shape.X1, shape.Y1, shape.X2, shape.Y2 = x1, y1, x2, y2
		// The part of the line outside the frame, from the other node to
		// the edge of the frame, holds the label, near the frame.
		var sx1, sy1, sx2, sy2 float64
		spots := []float64{0.7, 0.6, 0.8, 0.5, 0.4, 0.3, 0.2}
		if e.From == in.Node {
			sx1, sy1 = clipToBox(x1, y1, x2, y2, frame)
			sx2, sy2 = x2, y2
			spots = []float64{0.3, 0.4, 0.2, 0.5, 0.6, 0.7, 0.8}
		} else {
			sx1, sy1 = x1, y1
			sx2, sy2 = clipToBox(x2, y2, x1, y1, frame)
		}
		inside := [4]float64{x1, y1, sx1, sy1}
		if e.From != in.Node {
			inside = [4]float64{sx2, sy2, x2, y2}
		}
		for _, p := range in.Parts {
			if p.ID == shape.Part {
				continue
			}
			b, _ := partAt(p.ID)
			if crosses(inside[0], inside[1], inside[2], inside[3], b.grow(-2, -2)) {
				d.Problems = append(d.Problems, fmt.Sprintf("the line of %s crosses the part %s.%s on its way to %s; place the parts so that it reaches its part first", id, in.Node, p.ID, shape.Part))
			}
		}
		lines = append(lines, inside)
		// Outside the frame the line passes no node but its ends; beside
		// its node, the frame leaves the node in sight, and the line has
		// to go round it as well.
		for _, n := range s.Nodes {
			if (n != in.Node || aside) && n != e.From && n != e.To && crosses(sx1, sy1, sx2, sy2, boxes[n]) ||
				aside && n == in.Node && crosses(sx1, sy1, sx2, sy2, boxes[n].grow(-1, -1)) {
				d.Problems = append(d.Problems, fmt.Sprintf("the line of %s crosses node %s while %s is open; place its part elsewhere", id, n, in.Node))
			}
		}
		// A label keeps clear of the nodes, the frame and the other labels;
		// the name of a group it covers only where it finds no other place.
		var cover func(Box) float64
		groups := func(b Box) float64 {
			area := 0.0
			for _, g := range d.Groups {
				w := textWidth(deck.PlainText(g.Label), DiagramGroupSize, false, false)
				area += overlapArea(b, Box{g.LabelX, g.LabelY - DiagramGroupSize, w, DiagramGroupSize * 1.4})
			}
			return area
		}
		blocks := func(b Box) float64 {
			area := overlapArea(b, frame.grow(4, 4))
			for _, n := range s.Nodes {
				if n != in.Node || aside {
					area += overlapArea(b, boxes[n].grow(4, 4))
				}
			}
			for _, o := range placed {
				if drawnTogether(s, o.ID, id) {
					area += overlapArea(b, o.LabelBox().grow(2, 2))
				}
			}
			for _, o := range d.Events {
				if o.ID != id && !slices.Contains(ids, o.ID) && openTogether(s, in.Node, o.ID, id) {
					area += overlapArea(b, o.LabelBox().grow(2, 2))
				}
			}
			return area
		}
		cover = func(b Box) float64 { return 1e3*blocks(b) + groups(b) }
		placeLabel(&shape, sx1, sy1, sx2, sy2, sideX, sideY, labelLift(shape, sideX, sideY), spots, cover)
		if blocks(shape.LabelBox()) > 0 {
			d.Problems = append(d.Problems, fmt.Sprintf("the label of %s covers a node, the inside of %s or another label while %s is open", id, in.Node, in.Node))
		}
		placed = append(placed, shape)
		in.Through = append(in.Through, shape)
	}
	// The name of the node sits at the top of the frame, on the left, or
	// where the lines into the frame leave it room: on the right, or in
	// the middle.
	crossed := func() bool {
		head := Box{frame.X + in.Head.X, frame.Y + in.Head.Y, in.Head.W, in.Head.H}
		for _, l := range lines {
			if crosses(l[0], l[1], l[2], l[3], head) {
				return true
			}
		}
		return false
	}
	nameW := in.RoleX - in.Head.X
	for _, x := range []float64{interiorPad, in.W - interiorPad - in.Head.W, (in.W - in.Head.W) / 2} {
		in.Head.X, in.RoleX = x, x+nameW
		if !crossed() {
			return
		}
	}
	d.Problems = append(d.Problems, fmt.Sprintf("lines into %s cross its name wherever it is at the top; place the parts that they reach elsewhere", in.Node))
}

// openTogether reports whether a step that opens the node draws both
// events.
func openTogether(s *deck.Scene, node, a, b string) bool {
	for _, st := range s.Steps {
		if st.Open == node && slices.Contains(st.Events, a) && slices.Contains(st.Events, b) {
			return true
		}
	}
	return false
}

// openCamera is the view of a step of a map that opens a node: the frame,
// and the labels of the messages that the step draws to or from it, with
// their lines up to the frame; the minimap shows where they come from.
// A node that the view would cut in two is taken in whole where that
// widens the view a little, as the node at the near end of a message
// often is. Under the frame the view leaves the room of the legend.
func (d *Diagram) openCamera(step deck.Step, o *Opening, zoom Box, boxes map[string]Box) Box {
	in := d.Interior(o.Node)
	frame := o.Frame(in)
	view := frame
	for _, e := range in.Through {
		if slices.Contains(step.Events, e.ID) {
			view = view.union(e.LabelBox().grow(30, 16))
		}
	}
	if zoom.W > 0 {
		view = view.union(zoom)
	}
	if o.Aside {
		view = view.union(o.From)
	}
	view = view.grow(40, 30)
	for _, n := range d.Nodes {
		if n.ID == o.Node || slices.Contains(o.Under, n.ID) || !view.overlaps(n.Box) {
			continue
		}
		if wider := view.union(n.Box.grow(12, 12)); wider.W*wider.H <= view.W*view.H*cutNodeGrowth {
			view = wider
		}
	}
	view.H += legendRoom
	return fitAspect(view)
}

// A view under an open frame takes in a node that it would cut where that
// adds no more than this share to its area; it leaves room for the legend
// under the diagram.
const (
	cutNodeGrowth = 1.3
	legendRoom    = 36.0
)

// fitAspect widens a view that is much taller than wide, or the other way
// round, around its middle: it would waste the room of a 16:9 screen.
func fitAspect(view Box) Box {
	const aspect = 1.6
	if view.W < view.H*aspect {
		cx := view.X + view.W/2
		view.W = view.H * aspect
		view.X = cx - view.W/2
	} else if view.H < view.W/aspect*0.6 {
		cy := view.Y + view.H/2
		view.H = view.W / aspect * 0.6
		view.Y = cy - view.H/2
	}
	return view
}

// openOnLadder places the inside of each node that a step of a ladder
// opens: under the last row that the step draws, from the lifeline of the
// node, kept within the width of the ladder.
func (d *Diagram) openOnLadder(m *deck.Model, s *deck.Scene, xs map[string]float64, rowY []float64, width float64) {
	numbers := s.FirstActive()
	d.Opens = make([]*Opening, len(s.Steps))
	for _, node := range openedNodes(m, s) {
		in, problems := layoutInterior(m, s, node, numbers)
		d.Problems = append(d.Problems, problems...)
		if in.W > width-diagramMargin {
			d.Problems = append(d.Problems, fmt.Sprintf("the inside of %s is wider than the ladder; give its parts fewer columns", node.ID))
		}
		for _, k := range openSteps(s, node.ID) {
			last := -1
			for i, e := range d.Events {
				if slices.Contains(s.Steps[k].Events, e.ID) {
					last = i
				}
			}
			top := ladderTop + ladderHeadH
			if last >= 0 {
				top = rowY[last]
			}
			x := min(max(xs[node.ID]-in.W/2, diagramMargin/2), width-diagramMargin/2-in.W)
			o := &Opening{Node: node.ID, X: x, Y: top + frameUnderRow, From: Box{xs[node.ID] - 18, top + 8, 36, 16}}
			d.Opens[k] = o
		}
		d.Interiors = append(d.Interiors, in)
	}
}
