package layout

import (
	"math"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
)

// insideSource is a scene that opens node b: a request enters its part
// in, a value appears there and flows to the part store, where it takes
// the place of the value before it, and the answer leaves from in.
const insideSource = "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n" +
	"```ims-model\n" +
	"nodes:\n" +
	"  - {id: a, label: A, role: asks, at: [0, 0]}\n" +
	"  - id: b\n" +
	"    label: B\n" +
	"    role: answers\n" +
	"    at: [1, 1]\n" +
	"    parts:\n" +
	"      - {id: in, label: takes it, at: [0, 0]}\n" +
	"      - {id: store, label: keeps it, at: [1, 0]}\n" +
	"events:\n" +
	"  - {id: req, msg: REQ, from: a, to: b.in, proto: SIP}\n" +
	"  - {id: made, val: N1, note: nonce, at: b.in}\n" +
	"  - {id: put, flow: put, from: b.in, to: b.store}\n" +
	"  - {id: old, val: N0, note: nonce, at: b.store, slot: nonce}\n" +
	"  - {id: kept, val: N1, note: nonce, at: b.store, slot: nonce}\n" +
	"  - {id: ans, msg: '401', from: b.in, to: a, proto: SIP}\n" +
	"```\n\n---\n\n# T\n\n---\n\n## A scene\n\n" +
	"```ims-scene\n" +
	"id: inside\n" +
	"steps:\n" +
	"  - {id: send, title: Send, show: [req], text: A sends.}\n" +
	"  - {id: open, title: Open, open: b, show: [old, made], active: made, checkpoint: true, text: B makes N1.}\n" +
	"  - {id: keep, title: Keep, open: b, show: [put, kept], checkpoint: true, text: B keeps N1.}\n" +
	"  - {id: reply, title: Reply, open: b, show: [ans], text: B answers.}\n" +
	"  - {id: back, title: Back, zoom: [a, b], text: The whole again.}\n" +
	"```\n"

func drawInside(t *testing.T, source string) (*deck.Deck, *Diagram) {
	t.Helper()
	d, err := deck.Parse("inside.md", source)
	if err != nil {
		t.Fatal(err)
	}
	return d, Draw(d.Model, d.Slides[1].Scene)
}

func (b Box) holds(o Box) bool {
	return o.X >= b.X-0.01 && o.Y >= b.Y-0.01 && o.X+o.W <= b.X+b.W+0.01 && o.Y+o.H <= b.Y+b.H+0.01
}

func onEdge(x, y float64, b Box) bool {
	return b.grow(6, 6).contains(x, y) && !b.grow(-1, -1).contains(x, y)
}

// TestInsideOpensInPlace makes sure that the frame of an open node covers
// its box and no other node, that a message to it reaches the part that
// takes it and its answer leaves from that part, with the labels outside
// the frame, and that a value and the value it replaces share a chip.
func TestInsideOpensInPlace(t *testing.T) {
	_, diagram := drawInside(t, insideSource)
	if len(diagram.Problems) > 0 {
		t.Fatal(diagram.Problems)
	}
	o := diagram.Opens[1]
	if o == nil || o.Node != "b" || diagram.Opens[0] != nil || diagram.Opens[4] != nil {
		t.Fatalf("opens = %v", diagram.Opens)
	}
	in := diagram.Interior("b")
	frame := o.Frame(in)
	boxes := map[string]Box{}
	for _, n := range diagram.Nodes {
		boxes[n.ID] = n.Box
	}
	if !frame.holds(boxes["b"]) || frame.overlaps(boxes["a"]) {
		t.Errorf("frame %v does not cover b %v alone (a %v)", frame, boxes["b"], boxes["a"])
	}
	part := map[string]Box{}
	for _, p := range in.Parts {
		part[p.ID] = Box{frame.X + p.Box.X, frame.Y + p.Box.Y, p.Box.W, p.Box.H}
		if !(Box{0, 0, in.W, in.H}).holds(p.Box) {
			t.Errorf("part %s %v is outside the frame", p.ID, p.Box)
		}
	}
	for _, e := range in.Through {
		switch e.ID {
		case "req":
			if !onEdge(e.X2, e.Y2, part["in"]) || !onEdge(e.X1, e.Y1, boxes["a"]) {
				t.Errorf("req runs from (%v, %v) to (%v, %v), not from a to the part in", e.X1, e.Y1, e.X2, e.Y2)
			}
		case "ans":
			if !onEdge(e.X1, e.Y1, part["in"]) {
				t.Errorf("ans leaves from (%v, %v), not from the part in", e.X1, e.Y1)
			}
		}
		if e.LabelBox().overlaps(frame) {
			t.Errorf("the label of %s is on the frame", e.ID)
		}
	}
	chips := map[string]Box{}
	for _, e := range in.Events {
		if e.Kind == deck.EventValue {
			chips[e.ID] = e.Box
			if !in.Parts[0].Box.holds(e.Box) && !in.Parts[1].Box.holds(e.Box) {
				t.Errorf("value %s %v is in no part", e.ID, e.Box)
			}
		}
	}
	if chips["old"] != chips["kept"] || chips["made"] == chips["kept"] {
		t.Errorf("chips = %v; old and kept share their slot, made has its own", chips)
	}
	// The view of a step inside the node is the frame, close; the step
	// after it goes back to the two nodes.
	if c := diagram.Cameras[1]; !c.holds(frame) || c.W > frame.W*1.8 {
		t.Errorf("camera %v does not show the frame %v close", diagram.Cameras[1], frame)
	}
	if c := diagram.Cameras[4]; !c.holds(boxes["a"]) || !c.holds(boxes["b"]) {
		t.Errorf("the last step does not show the whole: %v", c)
	}
	if diagram.Bounds.holds(frame) && !diagram.Whole(1).holds(frame) {
		t.Error("the whole of an open step leaves its frame out")
	}
}

// TestInsideIsNativeShapes makes sure that a page of a step inside a node
// draws the frame, the parts, the values and the flows as named shapes
// over the map, and the message to the node to its part.
func TestInsideIsNativeShapes(t *testing.T) {
	d, _ := drawInside(t, insideSource)
	pages, problems := Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	var page Page
	for _, p := range pages {
		if p.Step == "keep" {
			page = p
		}
	}
	var group *Group
	for _, e := range page.Elements {
		if g, ok := e.(*Group); ok {
			group = g
		}
	}
	if group == nil {
		t.Fatal("no diagram on the page of keep")
	}
	order := map[string]int{}
	for i, e := range group.Elements {
		switch e := e.(type) {
		case *TextBox:
			order[e.Name] = i
		case *Line:
			order[e.Name] = i
		case *Rect:
			order[e.Name] = i
		}
	}
	for _, n := range []string{"inside b", "inside name b", "part b.in", "part b.store", "value made", "value kept", "event put", "label put", "event req", "label req"} {
		if _, ok := order[n]; !ok {
			t.Errorf("no shape %q", n)
		}
	}
	if _, ok := order["value old"]; ok {
		t.Error("the value that kept replaced is drawn")
	}
	if order["inside b"] < order["node b"] || order["event req"] < order["inside b"] {
		t.Error("the inside is not over the map, or the message to it under the inside")
	}
	if !strings.Contains(Text(Page{Elements: group.Elements}), "N1") {
		t.Error("the page does not say the value")
	}
}

// TestInsideOpensBeside makes sure that a node whose neighbours leave no
// room for its frame over it opens beside it, tied to it, covering none
// of them and leaving the node itself in sight.
func TestInsideOpensBeside(t *testing.T) {
	wide := strings.Replace(insideSource, "  - {id: a, label: A, role: asks, at: [0, 0]}\n",
		"  - {id: a, label: A, role: asks, at: [0, 1]}\n  - {id: c, label: C, at: [2, 1]}\n", 1)
	wide = strings.Replace(wide, "  - {id: ans,", "  - {id: tell, msg: TELL, from: b, to: c, proto: SIP}\n  - {id: ans,", 1)
	wide = strings.Replace(wide, "show: [ans]", "show: [ans, tell]", 1)
	wide = strings.Replace(wide, "{id: store, label: keeps it, at: [1, 0]}", "{id: store, label: keeps it, at: [1, 0]}\n      - {id: more, label: and more, at: [2, 0]}", 1)
	_, diagram := drawInside(t, wide)
	if len(diagram.Problems) > 0 {
		t.Fatal(diagram.Problems)
	}
	o := diagram.Opens[1]
	in := diagram.Interior("b")
	frame := o.Frame(in)
	if !o.Aside || in.Tether == [4]float64{} || len(o.Under) > 0 {
		t.Fatalf("opening %+v, tether %v: want b open beside its box", o, in.Tether)
	}
	for _, n := range diagram.Nodes {
		if frame.overlaps(n.Box) {
			t.Errorf("the frame %v covers node %s", frame, n.ID)
		}
	}
}

// TestInsideProblems makes sure that the check reports a part that a
// message has to cross to reach its own.
func TestInsideProblems(t *testing.T) {
	crossing := strings.Replace(insideSource, "{id: in, label: takes it, at: [0, 0]}", "{id: in, label: takes it, at: [1, 0]}", 1)
	crossing = strings.Replace(crossing, "{id: store, label: keeps it, at: [1, 0]}", "{id: store, label: keeps it, at: [0, 0]}", 1)
	crossing = strings.Replace(crossing, "role: asks, at: [0, 0]", "role: asks, at: [0, 1]", 1)
	_, diagram := drawInside(t, crossing)
	if !strings.Contains(strings.Join(diagram.Problems, "\n"), "crosses the part b.store") {
		t.Errorf("problems = %v, want req crossing the part store", diagram.Problems)
	}
}

// TestInsideOnALadder makes sure that on a ladder the frame hangs under
// the last row that the step draws, within the ladder, and moves down as
// the steps add rows, and that a still page keeps every row that its
// steps add.
func TestInsideOnALadder(t *testing.T) {
	source := strings.Replace(insideSource, "id: inside\n", "id: inside\nview: ladder\n", 1)
	source = strings.Replace(source, "{id: back, title: Back, zoom: [a, b], text: The whole again.}", "{id: back, title: Back, open: b, text: Still open.}", 1)
	// Two lifelines leave room for one column of parts.
	source = strings.Replace(source, "{id: store, label: keeps it, at: [1, 0]}", "{id: store, label: keeps it, at: [0, 1]}", 1)
	d, diagram := drawInside(t, source)
	if len(diagram.Problems) > 0 {
		t.Fatal(diagram.Problems)
	}
	in := diagram.Interior("b")
	rowOf := func(id string) float64 {
		for _, e := range diagram.Events {
			if e.ID == id {
				return e.Y1
			}
		}
		t.Fatalf("no row %s", id)
		return 0
	}
	if o := diagram.Opens[1]; o.Y <= rowOf("req") || o.X < 0 || o.X+in.W > diagram.Bounds.W {
		t.Errorf("the frame of step open %v is not under the row of req (%v) within the ladder", o, rowOf("req"))
	}
	if diagram.Opens[3].Y <= rowOf("ans") || diagram.Opens[3].Y <= diagram.Opens[1].Y {
		t.Errorf("the frame does not move down under ans: %v", diagram.Opens[3])
	}
	still := diagram.StillCamera(2, d.Slides[1].Scene.Steps[2], d.Slides[1].Scene, 1)
	if !still.holds(diagram.Opens[2].Frame(in)) || !still.contains(0, rowOf("req")) && math.Abs(still.Y) > 0.01 {
		t.Errorf("still camera %v leaves the frame or the rows out", still)
	}
	pages, problems := Deck(d)
	if len(problems) > 0 || len(pages) == 0 {
		t.Fatal(problems)
	}
}

// TestInsideOnALadderWithoutNewRows makes sure that a still page of an
// open node, for a step that adds no row, shows the last rows of the
// ladder above the frame, as the stage does, and not the ladder from its
// first row.
func TestInsideOnALadderWithoutNewRows(t *testing.T) {
	source := strings.Replace(insideSource, "id: inside\n", "id: inside\nview: ladder\n", 1)
	source = strings.Replace(source, "{id: store, label: keeps it, at: [1, 0]}", "{id: store, label: keeps it, at: [0, 1]}", 1)
	source = strings.Replace(source, "  - {id: req,", "  - {id: hello, msg: HELLO, from: a, to: b.in, proto: SIP}\n  - {id: hi, msg: '200', from: b.in, to: a, proto: SIP}\n  - {id: req,", 1)
	source = strings.Replace(source, "{id: send, title: Send, show: [req], text: A sends.}", "{id: send, title: Send, show: [hello, hi, req], text: A sends.}", 1)
	source = strings.Replace(source, "{id: back, title: Back, zoom: [a, b], text: The whole again.}", "{id: back, title: Back, open: b, text: Still open.}", 1)
	d, diagram := drawInside(t, source)
	if len(diagram.Problems) > 0 {
		t.Fatal(diagram.Problems)
	}
	rowOf := func(id string) float64 {
		for _, e := range diagram.Events {
			if e.ID == id {
				return e.Y1
			}
		}
		t.Fatalf("no row %s", id)
		return 0
	}
	scene := d.Slides[1].Scene
	still := diagram.StillCamera(4, scene.Steps[4], scene, 3)
	// The heads stay at the top of a scrolled view, so the camera's top is
	// how far the rows have scrolled: req takes the place of hello.
	if scrolled := rowOf("req") - rowOf("hello"); math.Abs(still.Y-scrolled) > 0.01 {
		t.Errorf("still camera %v of a step that adds no row scrolls by %v, want %v to start at req", still, still.Y, scrolled)
	}
	if !still.holds(diagram.Opens[4].Frame(diagram.Interior("b"))) {
		t.Errorf("still camera %v leaves the frame out", still)
	}
}

// A printed close-up must keep the sender of an incoming message, while
// distant nodes with no part in this step should not shrink the open node.
func TestStillMapShowsBothEndsOfAMessage(t *testing.T) {
	source := strings.Replace(insideSource, "events:\n", "  - {id: far, label: Far, role: elsewhere, at: [5, 2]}\nevents:\n", 1)
	source = strings.Replace(source, "id: inside\n", "id: inside\nnodes: [a, b, far]\n", 1)
	d, diagram := drawInside(t, source)
	scene := d.Slides[1].Scene
	step := scene.Steps[1]
	camera := diagram.StillCamera(1, step, scene, 0)
	for _, n := range diagram.Nodes {
		if want := n.ID != "far"; camera.holds(n.Box) != want {
			t.Errorf("node %s in still map = %v, want %v", n.ID, !want, want)
		}
	}
	frame := diagram.Opens[1].Frame(diagram.Interior("b"))
	if !camera.holds(frame) {
		t.Fatalf("still map %v clips open node %v", camera, frame)
	}
	for _, event := range diagram.Shown(1, step) {
		if !camera.holds(event.LabelBox()) {
			t.Errorf("still map clips label of %s", event.ID)
		}
	}
}
