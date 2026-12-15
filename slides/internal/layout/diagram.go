package layout

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
)

// A Diagram is a scene with every shape placed: the boxes of its nodes,
// the frames of its groups, a line or a box for each event, and for each
// step the part of the diagram that the view shows. The HTML draws it
// as an SVG and moves the view from step to step; the pptx draws the
// shapes of a step as native shapes. Both read the same positions, so a
// node stays where it is from one step, one scene and one output to the
// next.
//
// The unit is the diagram unit. The writers scale it to their room.
type Diagram struct {
	View    deck.View
	Bounds  Box
	Nodes   []NodeShape
	Groups  []GroupShape
	Events  []EventShape
	Lines   []LifelineShape
	Cameras []Box
	// Interiors are the insides of the nodes that steps open, and Opens,
	// for each step, where the node that it opens shows: nil for a step
	// that opens none.
	Interiors []*InteriorShape
	Opens     []*Opening
	// Problems are the texts that do not fit in their shapes, such as
	// a role wider than the box of its node.
	Problems []string
}

// Box is a rectangle of a diagram.
type Box struct{ X, Y, W, H float64 }

// Center is the middle of the box.
func (b Box) Center() (float64, float64) { return b.X + b.W/2, b.Y + b.H/2 }

func (b Box) union(o Box) Box {
	if b.W == 0 && b.H == 0 {
		return o
	}
	x, y := min(b.X, o.X), min(b.Y, o.Y)
	return Box{x, y, max(b.X+b.W, o.X+o.W) - x, max(b.Y+b.H, o.Y+o.H) - y}
}

func (b Box) grow(dx, dy float64) Box { return Box{b.X - dx, b.Y - dy, b.W + 2*dx, b.H + 2*dy} }

// NodeShape is the box of a node.
type NodeShape struct {
	ID    string
	Box   Box
	Label string
	Role  []deck.Span
	// NameSize is the size of the name: DiagramNodeSize, or smaller for
	// a long name, such as that of a field of a Go type.
	NameSize float64
}

// GroupShape is the frame around the nodes of a group, with its name in
// its bottom left corner.
type GroupShape struct {
	ID     string
	Box    Box
	Label  []deck.Span
	LabelX float64
	LabelY float64
}

// LifelineShape is the head and the line of a node in a ladder.
type LifelineShape struct {
	ID    string
	Head  Box
	Label string
	// Role is said under the name, at RoleSize, as on a map: two
	// nodes of one name, such as one AS in two roles, stay apart.
	Role     []deck.Span
	RoleSize float64
	X        float64
	Y1, Y2   float64
}

// EventShape is the line of a message or a relation, from (X1, Y1) to
// the arrowhead at (X2, Y2), or the box of a process. The label sits
// with its center at (LabelX, LabelY). Number is the step that first
// makes the event the active one, 0 for none.
type EventShape struct {
	ID     string
	Nodes  []string
	Kind   deck.EventKind
	Family string
	X1, Y1 float64
	X2, Y2 float64
	Box    Box
	Label  string
	Note   string
	Proto  string
	// The label is centered at (LabelX, LabelY) and is LabelW wide and
	// LabelH tall. On a map it has two lines, the name over the note and
	// the protocol, so that it fits between two nodes; on a ladder one.
	LabelX float64
	LabelY float64
	LabelW float64
	LabelH float64
	Number int
	// Undirected is a reference point: a relation with a protocol, the
	// interface between two nodes, which has no arrowhead.
	Undirected bool
	// Slot is the row of a value in its part; Part is that part, or
	// the part of an open node that a message comes from or goes to.
	Slot string
	Part string
	// lane is the lane of a message among those of its direction
	// between its two nodes.
	lane int
}

// Sizes of the diagrams, in diagram units. A map node is a box on a
// grid; a ladder has a column for each node and a row for each event.
const (
	diagramMargin = 36.0
	mapCellW      = 360.0
	mapCellH      = 180.0
	mapNodeW      = 200.0
	mapNodeH      = 76.0
	mapLane       = 8.0
	mapLaneStep   = 14.0
	ladderColW    = 196.0
	ladderHeadW   = 184.0
	ladderHeadH   = 62.0
	ladderRowH    = 50.0
	ladderTop     = 30.0

	// DiagramLabelSize is the size of the label of an event; the role
	// of a node is a little smaller than its name.
	DiagramLabelSize = 18.0
	DiagramSubSize   = 13.5
	DiagramNodeSize  = 23.0
	DiagramRoleSize  = 15.0
	DiagramGroupSize = 15.0
	processPadX      = 14.0
	processH         = 36.0
	processMaxW      = 270.0

	// LadderRows is the number of rows that a view of a ladder shows at
	// most; a longer ladder scrolls with its steps.
	LadderRows = 10
)

// Family is the kind of line an event gets: the protocols of a family
// share a colour and a dash, and the label names the protocol, so that
// neither the colour nor the dash alone tells them apart.
func Family(e deck.Event) string {
	switch {
	case e.Kind == deck.EventProcess:
		return "process"
	case e.Kind == deck.EventValue:
		return "value"
	case e.Kind == deck.EventFlow:
		return "flow"
	case e.Kind == deck.EventRelation && e.Protocol == "":
		return "relation"
	}
	p := strings.ToUpper(strings.Fields(e.Protocol + " x")[0])
	switch p {
	case "SIP":
		return "sip"
	case "DIAMETER", "CX", "SH", "RX", "GX", "SGD", "S6A", "S6C", "S6D", "RO", "RF", "DX":
		return "diameter"
	case "DNS":
		return "dns"
	case "HTTP", "HTTPS", "UT", "XCAP", "REST":
		return "http"
	case "RTP", "RTCP", "MSRP":
		return "media"
	}
	return "other"
}

// Families lists the families in the order of a legend.
var Families = []string{"sip", "diameter", "dns", "http", "media", "other", "relation", "process", "flow"}

// Draw places a scene.
func Draw(m *deck.Model, s *deck.Scene) *Diagram {
	var diagram *Diagram
	if s.View == deck.ViewLadder {
		diagram = drawLadder(m, s)
	} else {
		diagram = drawMap(m, s)
	}
	return diagram
}

func eventShape(m *deck.Model, id string, numbers map[string]int) (deck.Event, EventShape) {
	e, _ := m.Event(id)
	shape := EventShape{ID: id, Nodes: e.Nodes(), Kind: e.Kind, Family: Family(e), Label: deck.PlainText(e.Label),
		Note: deck.PlainText(e.Note), Number: numbers[id]}
	if e.Kind != deck.EventProcess {
		shape.Proto = e.Protocol
	}
	shape.Undirected = e.Kind == deck.EventRelation && e.Protocol != ""
	return e, shape
}

// LabelText is the first line of the label of an event: the number of
// its step and its name.
func (e EventShape) LabelText() string {
	if e.Number > 0 {
		return numberMark(e.Number) + " " + e.Label
	}
	return e.Label
}

// SubText is the second line of the label of a message: its note and
// its protocol, such as "(2nd) Cx".
func (e EventShape) SubText() string {
	return strings.TrimSpace(e.Note + " " + e.Proto)
}

// numberMark is the number of a step as the diagrams print it.
func numberMark(n int) string {
	if n >= 1 && n <= 20 {
		return string(rune('①' + n - 1))
	}
	return fmt.Sprintf("(%d)", n)
}

// LabelLines reports whether the label of an event has a second line.
func (e EventShape) LabelLines() int {
	if e.Kind != deck.EventProcess && e.SubText() != "" {
		return 2
	}
	return 1
}

func sizeLabel(e *EventShape, oneLine bool) {
	title := textWidth(e.LabelText(), DiagramLabelSize, false, true)
	sub := textWidth(e.SubText(), DiagramSubSize, false, false)
	if oneLine {
		e.LabelW = title + 12
		if e.SubText() != "" {
			e.LabelW += sub + 6
		}
		e.LabelH = DiagramLabelSize * 1.4
		return
	}
	e.LabelW = max(title, sub) + 14
	e.LabelH = DiagramLabelSize*1.3 + 4
	if e.LabelLines() == 2 {
		e.LabelH += DiagramSubSize * 1.3
	}
}

// LabelBox is the box of the label of an event.
func (e EventShape) LabelBox() Box {
	return Box{e.LabelX - e.LabelW/2, e.LabelY - e.LabelH/2, e.LabelW, e.LabelH}
}

func drawMap(m *deck.Model, s *deck.Scene) *Diagram {
	d := &Diagram{View: deck.ViewMap}
	// Most scenes use the coordinates of the full network. A compact map
	// keeps node order but closes space left by omitted rows and columns.
	minCol, minRow := math.Inf(1), math.Inf(1)
	for _, n := range m.Nodes {
		minCol, minRow = min(minCol, n.Col), min(minRow, n.Row)
	}
	var cols, rows []float64
	if s.Compact {
		for _, id := range s.Nodes {
			n, _ := m.Node(id)
			cols, rows = append(cols, n.Col), append(rows, n.Row)
		}
		slices.Sort(cols)
		slices.Sort(rows)
		cols, rows = slices.Compact(cols), slices.Compact(rows)
	}
	boxes := map[string]Box{}
	for _, id := range s.Nodes {
		n, _ := m.Node(id)
		col, row := n.Col-minCol, n.Row-minRow
		if s.Compact {
			col, row = float64(slices.Index(cols, n.Col)), float64(slices.Index(rows, n.Row))
		}
		cx := diagramMargin + (col+0.5)*mapCellW
		cy := diagramMargin + (row+0.5)*mapCellH
		b := Box{cx - mapNodeW/2, cy - mapNodeH/2, mapNodeW, mapNodeH}
		boxes[id] = b
		// A long name gets smaller, down to 70% of the size; below that
		// it is too small next to the others, and the check fails.
		size := DiagramNodeSize
		if w := textWidth(n.Label, size, false, true); w > mapNodeW-8 {
			size = math.Floor(size*(mapNodeW-8)/w*2) / 2
			if size < DiagramNodeSize*0.7 {
				d.Problems = append(d.Problems, fmt.Sprintf("the name of node %s is wider than its box", id))
			}
		}
		d.Nodes = append(d.Nodes, NodeShape{ID: id, Box: b, Label: n.Label, Role: n.Role, NameSize: size})
		d.Bounds = d.Bounds.union(b)
		if w := textWidth(deck.PlainText(n.Role), DiagramRoleSize, false, false); w > mapNodeW-8 {
			d.Problems = append(d.Problems, fmt.Sprintf("the role of node %s is wider than its box; say it in fewer words", id))
		}
	}
	for _, g := range m.Groups {
		var frame Box
		for _, id := range g.Nodes {
			if b, ok := boxes[id]; ok {
				frame = frame.union(b)
			}
		}
		if frame.W == 0 {
			continue
		}
		frame = Box{frame.X - 24, frame.Y - 22, frame.W + 48, frame.H + 54}
		d.Groups = append(d.Groups, GroupShape{ID: g.ID, Box: frame, Label: g.Label, LabelX: frame.X + 12, LabelY: frame.Y + frame.H - 12})
		d.Bounds = d.Bounds.union(frame)
	}
	numbers := s.FirstActive()
	// Labels and the boxes of the processes keep clear of the nodes and
	// of each other. Each is placed at the first free place of a short
	// list: a process below, above, right or left of its node; a label
	// at the middle of its line, then further along it, then further out.
	// A place taken by an event is in the way only of the events that
	// some step draws with it; the nodes are in the way of all.
	type claim struct {
		box   Box
		event string
	}
	var taken []claim
	for _, id := range s.Nodes {
		taken = append(taken, claim{boxes[id].grow(4, 4), ""})
	}
	inTheWay := func(c claim, id string) bool {
		return c.event == "" || drawnTogether(s, c.event, id)
	}
	free := func(b Box, id string) bool {
		for _, t := range taken {
			if inTheWay(t, id) && b.overlaps(t.box) {
				return false
			}
		}
		return true
	}
	cover := func(b Box, id string) float64 {
		area := 0.0
		for _, c := range taken {
			if t := c.box; inTheWay(c, id) && b.overlaps(t) {
				area += (min(b.X+b.W, t.X+t.W) - max(b.X, t.X)) * (min(b.Y+b.H, t.Y+t.H) - max(b.Y, t.Y))
			}
		}
		return area
	}
	// The events of one direction of a pair of nodes that some step
	// draws together get lanes side by side; the others share a lane.
	// The lines are placed first, so that the box of a process keeps
	// off the lines drawn with it, such as the tip of the message that
	// its node takes.
	shapes := map[string]EventShape{}
	sides := map[string][2]float64{}
	lanes := map[[2]string]map[string]int{}
	for _, id := range s.Events() {
		e, shape := eventShape(m, id, numbers)
		if e.Kind.Inside() || e.Kind == deck.EventProcess {
			continue
		}
		key := [2]string{e.From, e.To}
		if lanes[key] == nil {
			lanes[key] = map[string]int{}
		}
		k := 0
		for lane := true; lane; {
			lane = false
			for other, l := range lanes[key] {
				if l == k && drawnTogether(s, other, id) {
					k, lane = k+1, true
				}
			}
		}
		lanes[key][id] = k
		shape.lane = k
		x1, y1, x2, y2, sx, sy := laneLine(boxes[e.From], boxes[e.To], k, shape.Undirected)
		shape.X1, shape.Y1, shape.X2, shape.Y2 = x1, y1, x2, y2
		shapes[id], sides[id] = shape, [2]float64{sx, sy}
	}
	crossesLine := func(b Box, id string) bool {
		for other, l := range shapes {
			if l.Kind != deck.EventProcess && drawnTogether(s, other, id) && b.crosses(l.X1, l.Y1, l.X2, l.Y2) {
				return true
			}
		}
		return false
	}
	for _, id := range s.Events() {
		e, shape := eventShape(m, id, numbers)
		if e.Kind != deck.EventProcess {
			continue
		}
		if slices.Contains(openNodes(s), e.Actor) && openTogether(s, e.Actor, id, id) {
			d.Problems = append(d.Problems, fmt.Sprintf("the process %s is at %s, which a step opens while it draws it; show what the node does with a value or a flow inside it", id, e.Actor))
		}
		b := boxes[e.Actor]
		w := min(processMaxW, textWidth(shape.LabelText(), DiagramLabelSize, false, false)+2*processPadX)
		cx, cy := b.Center()
		candidates := []Box{
			{cx - w/2, b.Y + b.H + 10, w, processH},
			{cx - w/2, b.Y - 10 - processH, w, processH},
			{b.X + b.W + 10, cy - processH/2, w, processH},
			{b.X - 10 - w, cy - processH/2, w, processH},
		}
		for extra := 1.0; extra <= 3; extra++ {
			candidates = append(candidates, Box{cx - w/2, b.Y + b.H + 10 + extra*(processH+6), w, processH})
		}
		// The first place that keeps clear of the lines too; where every
		// place is on a line, the first that keeps clear of the boxes.
		shape.Box = candidates[0]
		placed := false
		for _, clearOfLines := range []bool{true, false} {
			for _, c := range candidates {
				if !placed && free(c, id) && !(clearOfLines && crossesLine(c.grow(3, 3), id)) {
					shape.Box, placed = c, true
				}
			}
		}
		taken = append(taken, claim{shape.Box.grow(3, 3), id})
		shape.LabelX, shape.LabelY = shape.Box.Center()
		shape.LabelW, shape.LabelH = w, processH
		shapes[id] = shape
	}
	for _, id := range s.Events() {
		e, ok := m.Event(id)
		if !ok || e.Kind.Inside() {
			continue
		}
		shape := shapes[id]
		if e.Kind == deck.EventProcess {
			d.Events = append(d.Events, shape)
			d.Bounds = d.Bounds.union(shape.Box)
			continue
		}
		x1, y1, x2, y2 := shape.X1, shape.Y1, shape.X2, shape.Y2
		sx, sy := sides[id][0], sides[id][1]
		sizeLabel(&shape, false)
		placeLabel(&shape, x1, y1, x2, y2, sx, sy, labelLift(shape, sx, sy), labelSpots, func(b Box) float64 { return cover(b, id) })
		taken = append(taken, claim{shape.LabelBox().grow(2, 2), id})
		d.Events = append(d.Events, shape)
		d.Bounds = d.Bounds.union(Box{min(x1, x2), min(y1, y2), math.Abs(x2 - x1), math.Abs(y2 - y1)})
		d.Bounds = d.Bounds.union(shape.LabelBox())
	}
	// A label that still covers a node or another label is a problem
	// of the scene: its nodes need other places on the grid, or the
	// scene fewer events.
	for i, e := range d.Events {
		for _, n := range d.Nodes {
			if e.Kind != deck.EventProcess && e.LabelBox().overlaps(n.Box) {
				d.Problems = append(d.Problems, fmt.Sprintf("the label of %s covers node %s", e.ID, n.ID))
			}
		}
		for _, o := range d.Events[:i] {
			if e.LabelBox().overlaps(o.LabelBox()) && drawnTogether(s, e.ID, o.ID) {
				d.Problems = append(d.Problems, fmt.Sprintf("the labels of %s and %s overlap", o.ID, e.ID))
			}
		}
	}
	d.openOnMap(m, s, boxes)
	d.Bounds = d.Bounds.grow(diagramMargin/2, diagramMargin/2)
	for i, step := range s.Steps {
		var before []string
		if i > 0 {
			before = s.Steps[i-1].Events
		}
		if o := d.Opens[i]; o != nil {
			var zoom Box
			if len(step.Zoom) > 0 {
				zoom = d.camera(step, before, boxes)
			}
			d.Cameras = append(d.Cameras, d.openCamera(step, o, zoom, boxes))
			continue
		}
		d.Cameras = append(d.Cameras, d.camera(step, before, boxes))
	}
	return d
}

// openNodes are the nodes that some step of the scene opens.
func openNodes(s *deck.Scene) []string {
	var out []string
	for _, st := range s.Steps {
		if st.Open != "" && !slices.Contains(out, st.Open) {
			out = append(out, st.Open)
		}
	}
	return out
}

// laneLine is the line of a message in lane k from the box a to the box
// b, and the side (sx, sy) of its lane. Both directions of a pair of
// boxes get lanes of their own, on either side of the line between their
// centers: a request and its answer never share a line.
func laneLine(a, b Box, k int, undirected bool) (x1, y1, x2, y2, sx, sy float64) {
	ax, ay := a.Center()
	bx, by := b.Center()
	forward := ax < bx || (ax == bx && ay < by)
	ux, uy := bx-ax, by-ay
	if !forward {
		ux, uy = -ux, -uy
	}
	n := math.Hypot(ux, uy)
	ux, uy = ux/n, uy/n
	nx, ny := uy, -ux // the side of the forward lane
	side := 1.0
	if !forward {
		side = -1
	}
	offset := side * (mapLane + float64(k)*mapLaneStep)
	if undirected {
		// A reference point is one line between the two nodes.
		offset = side * float64(k) * mapLaneStep
	}
	ox, oy := nx*offset, ny*offset
	x1, y1 = clipToBox(ax+ox, ay+oy, bx+ox, by+oy, a.grow(3, 3))
	x2, y2 = clipToBox(bx+ox, by+oy, ax+ox, ay+oy, b.grow(5, 5))
	return x1, y1, x2, y2, nx * side, ny * side
}

// labelLift is how far the label of a message sits from its line, on
// the outer side of its lane, far enough that it does not cover the
// line; the labels of more lanes in one direction stack outwards, one
// right after the other. The line of a lane further out is already
// mapLaneStep further from the lines inside it, so its label comes that
// much less far from it.
func labelLift(e EventShape, sx, sy float64) float64 {
	reach := labelReach(e.LabelW, e.LabelH, sx, sy)
	return mapLane + 4 + reach + float64(e.lane)*(2*reach+4-mapLaneStep)
}

// labelSpots are the places along a line, from its start, that a label
// tries in turn: the middle first.
var labelSpots = []float64{0.5, 0.42, 0.58, 0.35, 0.65, 0.28, 0.72, 0.22, 0.78}

// placeLabel puts the label of a line from (x1, y1) to (x2, y2) beside
// it, lift away from it on the side (nx, ny) first, at the first of the
// spots along the line where cover is 0. Where a node is in the way on
// that side, it tries further out, then the other side of the line; where
// no place is free, it takes the one that covers least.
func placeLabel(shape *EventShape, x1, y1, x2, y2, nx, ny, lift float64, spots []float64, cover func(Box) float64) {
	place := func(t, extra, toward float64) {
		px, py := x1+(x2-x1)*t, y1+(y2-y1)*t
		shape.LabelX, shape.LabelY = px+nx*toward*(lift+extra), py+ny*toward*(lift+extra)
	}
	best, bestCover := [3]float64{spots[0], 0, 1}, math.Inf(1)
search:
	for _, toward := range []float64{1, -1} {
		for _, extra := range []float64{0, 14, 28, 42, 56, 70} {
			for _, t := range spots {
				place(t, extra, toward)
				if c := cover(shape.LabelBox()); c < bestCover {
					best, bestCover = [3]float64{t, extra, toward}, c
					if c == 0 {
						break search
					}
				}
			}
		}
	}
	place(best[0], best[1], best[2])
}

// drawnTogether reports whether a step of the scene draws both events.
func drawnTogether(s *deck.Scene, a, b string) bool {
	for _, st := range s.Steps {
		if slices.Contains(st.Events, a) && slices.Contains(st.Events, b) {
			return true
		}
	}
	return false
}

// labelReach is how far the center of a label of width w and height h
// has to sit from a line, along the normal (nx, ny), for the label to
// clear it.
func labelReach(w, h, nx, ny float64) float64 {
	return math.Abs(nx)*w/2 + math.Abs(ny)*h/2
}

// clipToBox returns the point where the segment from (x1, y1) inside the
// box to (x2, y2) outside it leaves the box.
func clipToBox(x1, y1, x2, y2 float64, b Box) (float64, float64) {
	dx, dy := x2-x1, y2-y1
	t := 1.0
	if dx > 0 {
		t = min(t, (b.X+b.W-x1)/dx)
	} else if dx < 0 {
		t = min(t, (b.X-x1)/dx)
	}
	if dy > 0 {
		t = min(t, (b.Y+b.H-y1)/dy)
	} else if dy < 0 {
		t = min(t, (b.Y-y1)/dy)
	}
	return x1 + dx*t, y1 + dy*t
}

// camera is the part of a map that a step shows: the whole diagram, or
// the nodes it zooms to with the events between them.
//
// A step that names no nodes to zoom to is framed on what it is about:
// the nodes of its active event, of the events it adds and of those it
// draws strongest. A frame of a video shows what it talks about large,
// and follows a signal from hop to hop; the small map in the corner
// shows where that is. A step about every node shows the whole.
func (d *Diagram) camera(step deck.Step, before []string, boxes map[string]Box) Box {
	if step.Whole {
		return d.Bounds
	}
	zoom := step.Zoom
	if len(zoom) == 0 {
		zoom = d.storyNodes(step, before)
		if len(zoom) == 0 || len(zoom) == len(boxes) {
			return d.Bounds
		}
	}
	var view Box
	for _, id := range zoom {
		view = view.union(boxes[id])
	}
	for _, e := range d.Events {
		if !slices.Contains(step.Events, e.ID) {
			continue
		}
		if e.Kind == deck.EventProcess {
			// A process sits beside its node, often outside the box of
			// the nodes; the view keeps it whole with its node.
			if view.contains(e.Box.Center()) || slices.ContainsFunc(e.Nodes, func(n string) bool { return slices.Contains(zoom, n) }) {
				view = view.union(e.Box)
			}
			continue
		}
		if view.contains(e.X1, e.Y1) && view.contains(e.X2, e.Y2) {
			view = view.union(e.LabelBox())
		}
	}
	view = view.grow(70, 56)
	// A view of one node is no nearer than about two cells of the grid:
	// closer, the node fills the frame and its neighbours, the places
	// that its signals come from, leave it.
	if minW := 2.2 * mapCellW; view.W < minW {
		view.X -= (minW - view.W) / 2
		view.W = minW
	}
	return fitAspect(view)
}

// storyNodes are the nodes that a step is about, in the order of the
// diagram: those it draws strongest, and those of its active event and
// of the events it adds to the ones the step before drew.
func (d *Diagram) storyNodes(step deck.Step, before []string) []string {
	in := map[string]bool{}
	for _, id := range step.Focus {
		in[id] = true
	}
	for _, e := range d.Events {
		if e.ID == step.Active || (slices.Contains(step.Events, e.ID) && !slices.Contains(before, e.ID)) {
			for _, n := range e.Nodes {
				in[n] = true
			}
		}
	}
	var out []string
	for _, n := range d.Nodes {
		if in[n.ID] {
			out = append(out, n.ID)
		}
	}
	return out
}

func (b Box) overlaps(o Box) bool {
	return b.X < o.X+o.W && o.X < b.X+b.W && b.Y < o.Y+o.H && o.Y < b.Y+b.H
}

// crosses reports whether the segment from (x1, y1) to (x2, y2) passes
// through the box, by clipping it to each of its sides in turn.
func (b Box) crosses(x1, y1, x2, y2 float64) bool {
	t0, t1 := 0.0, 1.0
	dx, dy := x2-x1, y2-y1
	for _, side := range [4][2]float64{{-dx, x1 - b.X}, {dx, b.X + b.W - x1}, {-dy, y1 - b.Y}, {dy, b.Y + b.H - y1}} {
		p, q := side[0], side[1]
		switch {
		case p == 0:
			if q < 0 {
				return false
			}
		case p < 0:
			t0 = max(t0, q/p)
		default:
			t1 = min(t1, q/p)
		}
		if t0 > t1 {
			return false
		}
	}
	return true
}

func (b Box) contains(x, y float64) bool {
	return x >= b.X-1 && x <= b.X+b.W+1 && y >= b.Y-1 && y <= b.Y+b.H+1
}

func drawLadder(m *deck.Model, s *deck.Scene) *Diagram {
	d := &Diagram{View: deck.ViewLadder}
	xs := map[string]float64{}
	for i, id := range s.Nodes {
		n, _ := m.Node(id)
		x := diagramMargin + (float64(i)+0.5)*ladderColW
		xs[id] = x
		head := Box{x - ladderHeadW/2, ladderTop, ladderHeadW, ladderHeadH}
		if w := textWidth(n.Label, DiagramNodeSize*0.85, false, true); w > ladderHeadW-10 {
			d.Problems = append(d.Problems, fmt.Sprintf("the name of node %s is wider than its head on the ladder", id))
		}
		// A long role gets smaller, down to 70% of the size, as a long
		// name does on a map.
		roleSize := DiagramRoleSize
		if w := textWidth(deck.PlainText(n.Role), roleSize, false, false); w > ladderHeadW-8 {
			roleSize = math.Floor(roleSize*(ladderHeadW-8)/w*2) / 2
			if roleSize < DiagramRoleSize*0.7 {
				d.Problems = append(d.Problems, fmt.Sprintf("the role of node %s is wider than its head on the ladder; say it in fewer words", id))
			}
		}
		d.Lines = append(d.Lines, LifelineShape{ID: id, Head: head, Label: n.Label, Role: n.Role, RoleSize: roleSize, X: x, Y1: ladderTop + ladderHeadH})
		d.Bounds = d.Bounds.union(head)
	}
	numbers := s.FirstActive()
	y := ladderTop + ladderHeadH + ladderRowH*0.9
	var rowY []float64
	for _, id := range s.Events() {
		e, shape := eventShape(m, id, numbers)
		if e.Kind.Inside() {
			continue
		}
		rowY = append(rowY, y)
		if e.Kind == deck.EventProcess {
			x := xs[e.Actor]
			w := min(processMaxW, textWidth(shape.LabelText(), DiagramLabelSize, false, false)+2*processPadX)
			shape.Box = Box{x - w/2, y - processH/2, w, processH}
			shape.LabelX, shape.LabelY = x, y
			shape.LabelW, shape.LabelH = w, processH
		} else {
			shape.X1, shape.Y1, shape.X2, shape.Y2 = xs[e.From], y, xs[e.To], y
			sizeLabel(&shape, true)
			shape.LabelX, shape.LabelY = (xs[e.From]+xs[e.To])/2, y-shape.LabelH/2-1
		}
		d.Events = append(d.Events, shape)
		y += ladderRowH
	}
	for i := range d.Lines {
		d.Lines[i].Y2 = y
	}
	width := diagramMargin*2 + float64(len(s.Nodes))*ladderColW
	d.Bounds = d.Bounds.union(Box{0, 0, width, y + diagramMargin/2})
	// A label that reaches past the sides of the ladder would be cut by
	// the view: the HTML hides the label of an event outside the camera.
	for _, e := range d.Events {
		if b := e.LabelBox(); e.Kind != deck.EventProcess && (b.X < 0 || b.X+b.W > width) {
			d.Problems = append(d.Problems, fmt.Sprintf("the label of %s is wider than the room of the ladder; put its two nodes nearer the middle, or say it in fewer words", e.ID))
		}
	}
	d.openOnLadder(m, s, xs, rowY, width)
	for k, step := range s.Steps {
		d.Cameras = append(d.Cameras, d.ladderCamera(k, step))
	}
	return d
}

// A still has no minimap. Its close-up includes both ends of every visible
// message, even when the animated camera can leave its sender off screen.
func (d *Diagram) stillMap(k int, step deck.Step) Box {
	open := d.Opens[k]
	if open == nil || step.Whole || len(d.Groups) > 0 {
		return d.Whole(k)
	}
	view := open.Frame(d.Interior(open.Node))
	wanted := map[string]bool{open.Node: true}
	for _, id := range step.Focus {
		wanted[id] = true
	}
	for _, id := range step.Zoom {
		wanted[id] = true
	}
	for _, e := range d.Shown(k, step) {
		view = view.union(e.LabelBox())
		if e.Kind == deck.EventProcess {
			view = view.union(e.Box)
		}
		for _, id := range e.Nodes {
			wanted[id] = true
		}
	}
	for _, n := range d.Nodes {
		if wanted[n.ID] {
			view = view.union(n.Box)
		}
	}
	return view.grow(diagramMargin/2, diagramMargin/2)
}

// StillCamera is the part of a diagram that a still page of step k shows,
// for the steps since the step before (a checkpoint before it, or -1):
// a map or a local view of its open node, or the visible rows of a ladder.
// Under the inside of an open node, a ladder shows the rows from the
// first one that those steps add, so that the page tells of no message
// that it does not draw.
//
// A step that shows the whole ladder on the stage shows on a page the
// rows that any other step shows: the stage shows the shape of a long
// ladder at once, small, while a page is read beside the text of its
// steps, which leaves no room for every row.
func (d *Diagram) StillCamera(k int, step deck.Step, s *deck.Scene, before int) Box {
	if d.View != deck.ViewLadder {
		return d.stillMap(k, step)
	}
	o := d.Opens[k]
	if o == nil {
		if step.Whole {
			step.Whole = false
			return d.ladderCamera(k, step)
		}
		return d.Cameras[k]
	}
	var drawn []string
	if before >= 0 {
		drawn = s.Steps[before].Events
	}
	first, last := -1, 0
	for i, e := range d.Events {
		if !slices.Contains(step.Events, e.ID) {
			continue
		}
		last = i
		if first < 0 && !slices.Contains(drawn, e.ID) {
			first = i
		}
	}
	if first < 0 {
		first = last - openLadderRows + 1
	}
	first = max(0, min(first, last-openLadderRows+1))
	frame := o.Frame(d.Interior(o.Node))
	top := float64(first) * ladderRowH
	return Box{d.Bounds.X, top, d.Bounds.W, frame.Y + frame.H + diagramMargin/2 - top}
}

// ladderCamera shows the heads of the lifelines and the rows of a ladder
// down to the last one that the step draws, at most LadderRows of them:
// the ladder grows as the steps add rows, and scrolls when it is long.
// The writers draw the heads at the top of the view, wherever it is, so
// that a scrolled ladder still names its lifelines.
//
// A step that opens a node shows the last rows that it draws, the frame
// under them, and no more: the inside of the node is what it is about.
func (d *Diagram) ladderCamera(k int, step deck.Step) Box {
	last := 0
	for i, e := range d.Events {
		if slices.Contains(step.Events, e.ID) {
			last = i
		}
	}
	head := ladderTop + ladderHeadH + ladderRowH*0.9
	if step.Whole {
		// The whole ladder down to the last row that the step draws, so
		// that the shape of the flow so far is in one view.
		return Box{d.Bounds.X, 0, d.Bounds.W, min(head+float64(max(last+1, 6))*ladderRowH, d.Bounds.Y+d.Bounds.H)}
	}
	if o := d.Opens[k]; o != nil {
		frame := o.Frame(d.Interior(o.Node))
		first := max(0, last-openLadderRows+1)
		top := float64(first) * ladderRowH
		return Box{d.Bounds.X, top, d.Bounds.W, frame.Y + frame.H + diagramMargin/2 + legendRoom - top}
	}
	// A step that names the nodes to zoom to shows their lifelines and
	// the rows it draws, as a map shows only those nodes: early in a
	// ladder the rows are few, and the view of a whole ladder would leave
	// most of it empty.
	var cols Box
	for _, l := range d.Lines {
		if slices.Contains(step.Zoom, l.ID) {
			cols = cols.union(l.Head)
		}
	}
	first := max(0, last-LadderRows+1)
	rows := max(last-first+1, 6)
	if cols.W > 0 {
		rows = max(last-first+1, 3)
	}
	top := float64(first) * ladderRowH
	height := head + float64(rows)*ladderRowH
	view := Box{d.Bounds.X, top, d.Bounds.W, min(height, d.Bounds.Y+d.Bounds.H-top)}
	if cols.W > 0 {
		view.X, view.W = cols.X-diagramMargin, cols.W+2*diagramMargin
	}
	return view
}

// openLadderRows is the number of rows that a view of a ladder shows
// over the inside of an open node: the message that the node takes and
// the one before it. With a third row the heads, the rows and a frame
// with two values in a part are taller than the stage can show with
// the names of the nodes at 15 px.
const openLadderRows = 2
