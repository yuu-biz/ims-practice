package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
)

const sceneSource = "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n" +
	"```ims-model\n" +
	"nodes:\n" +
	"  - {id: a, label: A, role: the first, at: [0, 0]}\n" +
	"  - {id: b, label: B, role: the second, at: [1, 0]}\n" +
	"  - {id: c, label: C, at: [1, 1]}\n" +
	"events:\n" +
	"  - {id: req, msg: REQ, from: a, to: b, proto: SIP, fields: [{Request-URI: \"`sip:b`\"}]}\n" +
	"  - {id: ask, msg: ASK, from: b, to: c, proto: Cx}\n" +
	"  - {id: tell, msg: TELL, from: c, to: b, proto: Cx}\n" +
	"  - {id: work, do: thinks, at: b}\n" +
	"  - {id: ans, msg: 200 OK, from: b, to: a, proto: SIP}\n" +
	"```\n\n---\n\n# T\n\n---\n\n## A scene\n\n" +
	"```ims-scene\n" +
	"id: flow\n" +
	"lead: What happens.\n" +
	"steps:\n" +
	"  - {id: send, title: Send, show: [req], checkpoint: true, text: A sends.}\n" +
	"  - {id: ask, title: Ask, show: [ask, tell], active: ask, text: B asks C.}\n" +
	"  - {id: think, title: Think, show: [work], text: B thinks.}\n" +
	"  - {id: answer, title: Answer, show: [ans], text: B answers.}\n" +
	"```\n\nThe longer explanation.\n"

func TestSceneGivesAPagePerCheckpointAndOneForItsText(t *testing.T) {
	d, err := deck.Parse("scene.md", sceneSource)
	if err != nil {
		t.Fatal(err)
	}
	pages, problems := Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if len(pages) != 4 {
		t.Fatalf("%d pages, want the title, two checkpoints and the text", len(pages))
	}
	if pages[1].Step != "send" || pages[2].Step != "answer" || pages[3].Step != "" || pages[3].Slide != 2 {
		t.Errorf("pages = %+v", []Page{pages[1], pages[2], pages[3]})
	}
	for i, p := range pages {
		if p.Number != i+1 {
			t.Errorf("page %d has number %d", i+1, p.Number)
		}
	}
	// The second checkpoint keeps the text of the three steps since the
	// first, numbered as the diagram numbers the events.
	text := Text(pages[2])
	for _, want := range []string{"② Ask", "B asks C.", "③ Think", "④ Answer", "B answers.", "What happens."} {
		if !strings.Contains(text, want) {
			t.Errorf("the page of the checkpoint has no %q:\n%s", want, text)
		}
	}
	if !strings.Contains(Text(pages[3]), "Details") || !strings.Contains(Text(pages[3]), "The longer explanation.") {
		t.Error("the page of the text has no tag or no text")
	}
}

// TestDiagramIsNativeShapes makes sure that a diagram is drawn as shapes
// that PowerPoint can edit, each named after its node or event: a node
// is one box with its text, a message a line with an arrowhead.
func TestDiagramIsNativeShapes(t *testing.T) {
	d, err := deck.Parse("scene.md", sceneSource)
	if err != nil {
		t.Fatal(err)
	}
	pages, _ := Deck(d)
	var group *Group
	for _, e := range pages[2].Elements {
		if g, ok := e.(*Group); ok {
			group = g
		}
	}
	if group == nil || group.Name != "diagram flow" {
		t.Fatal("the page has no group of the diagram")
	}
	names := map[string]Element{}
	for _, e := range group.Elements {
		switch e := e.(type) {
		case *TextBox:
			names[e.Name] = e
		case *Line:
			names[e.Name] = e
		}
	}
	for _, n := range []string{"node a", "node b", "node c", "event req", "label req", "event ans", "event work"} {
		if names[n] == nil {
			t.Errorf("no shape %q", n)
		}
	}
	if l, ok := names["event ans"].(*Line); !ok || !l.HeadEnd || l.Width <= names["event req"].(*Line).Width {
		t.Error("the active message is not the strongest arrow")
	}
	if l, ok := names["event ask"].(*Line); !ok || !l.Dash {
		t.Error("a Diameter message is not dashed")
	}
	if box := names["node a"].(*TextBox); !box.Round || !strings.Contains(Text(Page{Elements: []Element{box}}), "the first") {
		t.Error("a node is not a rounded box with its name and role")
	}
}

func TestLabelsKeepClearOfNodes(t *testing.T) {
	d, err := deck.Parse("scene.md", sceneSource)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	for _, e := range diagram.Events {
		for _, n := range diagram.Nodes {
			if e.Kind != deck.EventProcess && e.LabelBox().overlaps(n.Box) {
				t.Errorf("the label of %s covers node %s", e.ID, n.ID)
			}
		}
		for _, o := range diagram.Events {
			if o.ID < e.ID && e.LabelBox().overlaps(o.LabelBox()) {
				t.Errorf("the labels of %s and %s overlap", e.ID, o.ID)
			}
		}
	}
}

// TestLargeDiagramGetsAPageOfItsOwn makes sure that a map too large to
// share a page with the text of its steps is drawn on a page of its
// own, followed by a page with the text, both of the same checkpoint.
func TestLargeDiagramGetsAPageOfItsOwn(t *testing.T) {
	var nodes, steps strings.Builder
	for c := 0; c < 5; c++ {
		for r := 0; r < 4; r++ {
			fmt.Fprintf(&nodes, "  - {id: n%d%d, label: N%d%d, at: [%d, %d]}\n", c, r, c, r, c, r)
		}
	}
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&steps, "  - {id: s%d, title: Step %d, focus: [n0%d], text: A line of text that says what the step shows on the map.}\n", i, i, i)
	}
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" + nodes.String() + "```\n\n---\n\n# T\n\n---\n\n## Big\n\n```ims-scene\nid: big\nsteps:\n" + steps.String() + "```\n"
	d, err := deck.Parse("big.md", source)
	if err != nil {
		t.Fatal(err)
	}
	pages, problems := Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if len(pages) != 3 || pages[1].Step != "s3" || pages[2].Step != "s3" {
		t.Fatalf("pages = %d, want the title and two pages of checkpoint s3", len(pages))
	}
	if !strings.Contains(Text(pages[2]), "Step 0") || strings.Contains(Text(pages[1]), "Step 0") {
		t.Error("the text of the steps is not on the second page alone")
	}
}

// TestReferencePointHasNoArrowhead makes sure that a relation with a
// protocol, an interface between two nodes, is drawn in the style of
// its protocol and without an arrowhead.
func TestReferencePointHasNoArrowhead(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\nevents:\n" +
		"  - {id: cx, rel: Cx, from: a, to: b, proto: Diameter}\n  - {id: uses, rel: uses, from: a, to: b}\n```\n\n---\n\n# T\n\n---\n\n## S\n\n" +
		"```ims-scene\nid: s\nsteps:\n  - {id: x, title: X, show: [cx, uses], text: Y}\n```\n"
	d, err := deck.Parse("ref.md", source)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	for _, e := range diagram.Events {
		switch e.ID {
		case "cx":
			if !e.Undirected || e.Family != "diameter" || e.SubText() != "Diameter" {
				t.Errorf("cx = %+v", e)
			}
		case "uses":
			if e.Undirected || e.Family != "relation" {
				t.Errorf("uses = %+v", e)
			}
		}
	}
}

// TestLinesThatNoStepDrawsTogetherShareALane makes sure that two
// messages of one direction between two nodes take lanes side by side
// only when a step draws them together, so that a scene that clears the
// map with only does not push a later label out onto another node.
func TestLinesThatNoStepDrawsTogetherShareALane(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\nevents:\n" +
		"  - {id: first, msg: ONE, from: a, to: b, proto: SIP}\n" +
		"  - {id: second, msg: TWO, from: a, to: b, proto: SIP}\n" +
		"  - {id: third, msg: THREE, from: a, to: b, proto: SIP}\n```\n\n---\n\n# T\n\n---\n\n## S\n\n" +
		"```ims-scene\nid: s\nsteps:\n" +
		"  - {id: x, title: X, only: [first], text: Y}\n" +
		"  - {id: y, title: Y, only: [second], text: Y}\n" +
		"  - {id: z, title: Z, show: [third], text: Y}\n```\n"
	d, err := deck.Parse("lanes.md", source)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	y := map[string]float64{}
	for _, e := range diagram.Events {
		y[e.ID] = e.Y1
	}
	if y["first"] != y["second"] {
		t.Errorf("first and second are never drawn together but take lanes at %v and %v", y["first"], y["second"])
	}
	if y["second"] == y["third"] {
		t.Errorf("second and third are drawn together but share the lane at %v", y["second"])
	}
	if len(diagram.Problems) > 0 {
		t.Error(diagram.Problems)
	}
}

// TestLadderHeadsSayTheRole makes sure that the head of a lifeline says
// the role of its node, so that one AS in two roles makes two heads
// that a reader can tell apart, and that the pptx writes it too.
func TestLadderHeadsSayTheRole(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: s, label: S-CSCF, at: [0, 0]}\n" +
		"  - {id: as, label: MMTel AS, role: the user's services, at: [1, 0]}\n" +
		"  - {id: focus, label: MMTel AS, role: conference focus, at: [2, 0]}\nevents:\n" +
		"  - {id: inv, msg: INVITE, from: s, to: focus, proto: SIP}\n```\n\n---\n\n# T\n\n---\n\n## S\n\n" +
		"```ims-scene\nid: l\nview: ladder\nnodes: [s, as, focus]\nsteps:\n  - {id: x, title: X, show: [inv], text: Y}\n```\n"
	d, err := deck.Parse("heads.md", source)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	roles := map[string]string{}
	for _, l := range diagram.Lines {
		roles[l.ID] = deck.PlainText(l.Role)
	}
	if roles["as"] != "the user's services" || roles["focus"] != "conference focus" || roles["s"] != "" {
		t.Errorf("roles = %v", roles)
	}
	pages, problems := Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	found := false
	for _, e := range pages[1].Elements {
		if g, ok := e.(*Group); ok {
			for _, e := range g.Elements {
				if box, ok := e.(*TextBox); ok && box.Name == "node focus" {
					found = strings.Contains(Text(Page{Elements: []Element{box}}), "conference focus")
				}
			}
		}
	}
	if !found {
		t.Error("the head of focus on the page does not say its role")
	}
}

// TestS6cIsDiameter makes sure that the interface of the SMS router and
// the HSS is drawn in the style of Diameter.
func TestS6cIsDiameter(t *testing.T) {
	if f := Family(deck.Event{Kind: deck.EventMessage, Protocol: "S6c"}); f != "diameter" {
		t.Errorf("S6c is %s", f)
	}
}

// TestLadderLabelWiderThanTheLadderFails makes sure that a label of a
// message that reaches past the sides of a ladder fails the check: the
// view would cut it, and the message would show without its name.
func TestLadderLabelWiderThanTheLadderFails(t *testing.T) {
	source := func(name string) string {
		return "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
			"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\nevents:\n" +
			"  - {id: m, msg: " + name + ", from: a, to: b, proto: SIP}\n```\n\n---\n\n# T\n\n---\n\n## S\n\n" +
			"```ims-scene\nid: l\nview: ladder\nsteps:\n  - {id: x, title: X, show: [m], text: Y}\n```\n"
	}
	for name, want := range map[string]bool{
		"INVITE": false,
		"ACTIVATE DEDICATED EPS BEARER CONTEXT REQUEST": true,
	} {
		d, err := deck.Parse("wide.md", source(name))
		if err != nil {
			t.Fatal(err)
		}
		diagram := Draw(d.Model, d.Slides[1].Scene)
		if got := len(diagram.Problems) > 0; got != want {
			t.Errorf("%s: problems %v, want some: %v", name, diagram.Problems, want)
		}
	}
}

// TestWholeLongLadderFitsAPage makes sure that a step which shows the
// whole of a long ladder on the stage still gets a page: the page shows
// the last rows, as for any other step, and the stage the whole.
func TestWholeLongLadderFitsAPage(t *testing.T) {
	var events, first, second strings.Builder
	for i := range 18 {
		fmt.Fprintf(&events, "  - {id: m%d, msg: M%d, from: a, to: e, proto: SIP}\n", i, i)
		shown := &first
		if i >= 9 {
			shown = &second
		}
		fmt.Fprintf(shown, "m%d, ", i)
	}
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\n  - {id: c, label: C, at: [2, 0]}\n" +
		"  - {id: d, label: D, at: [3, 0]}\n  - {id: e, label: E, at: [4, 0]}\nevents:\n" + events.String() +
		"```\n\n---\n\n# T\n\n---\n\n## S\n\n```ims-scene\nid: l\nview: ladder\nnodes: [a, b, c, d, e]\nsteps:\n" +
		"  - {id: half, title: Half, show: [" + strings.TrimSuffix(first.String(), ", ") + "], checkpoint: true, text: Half of it.}\n" +
		"  - {id: all, title: All, show: [" + strings.TrimSuffix(second.String(), ", ") + "], whole: true, text: The whole flow.}\n```\n"
	d, err := deck.Parse("whole.md", source)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	step := d.Slides[1].Scene.Steps[1]
	still := diagram.StillCamera(1, step, d.Slides[1].Scene, 0)
	if stage := diagram.Cameras[1]; still.H >= stage.H || still.Y+still.H < stage.Y+stage.H-0.01 {
		t.Errorf("the page shows %v of the whole %v, not its last rows", still, stage)
	}
	if _, problems := Deck(d); len(problems) > 0 {
		t.Fatal(problems)
	}
}

// TestWholeLadderThatFitsIsWholeOnItsPage makes sure that a page of a step
// that shows the whole of a ladder a little longer than a view draws its
// first rows too, when the page has room for them: a page that names the
// whole flow does not leave out its start.
func TestWholeLadderThatFitsIsWholeOnItsPage(t *testing.T) {
	var events, first, second strings.Builder
	for i := range 12 {
		fmt.Fprintf(&events, "  - {id: m%d, msg: M%d, from: a, to: e, proto: SIP}\n", i, i)
		shown := &first
		if i >= 6 {
			shown = &second
		}
		fmt.Fprintf(shown, "m%d, ", i)
	}
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\n  - {id: c, label: C, at: [2, 0]}\n" +
		"  - {id: d, label: D, at: [3, 0]}\n  - {id: e, label: E, at: [4, 0]}\nevents:\n" + events.String() +
		"```\n\n---\n\n# T\n\n---\n\n## S\n\n```ims-scene\nid: l\nview: ladder\nnodes: [a, b, c, d, e]\nsteps:\n" +
		"  - {id: half, title: Half, show: [" + strings.TrimSuffix(first.String(), ", ") + "], checkpoint: true, text: Half of it.}\n" +
		"  - {id: all, title: All, show: [" + strings.TrimSuffix(second.String(), ", ") + "], whole: true, checkpoint: true, text: The whole flow.}\n```\n"
	d, err := deck.Parse("whole.md", source)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := scenePages(d, d.Slides[1])
	if err != nil {
		t.Fatal(err)
	}
	var all []Page
	for _, p := range pages {
		if p.Step == "all" {
			all = append(all, p)
		}
	}
	if len(all) != 1 {
		t.Fatalf("the whole step has %d pages, want 1", len(all))
	}
	names := shapeNames(all[0].Elements)
	for i := range 12 {
		if !names[fmt.Sprintf("event m%d", i)] {
			t.Errorf("the page of the whole ladder does not draw m%d", i)
		}
	}
}

// TestProcessKeepsOffTheLinesDrawnWithIt makes sure that the box of a
// process is not put on a line that a step draws with it: below its node
// is the first place it tries, and there a message leaves the node.
func TestProcessKeepsOffTheLinesDrawnWithIt(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [0, 1]}\nevents:\n" +
		"  - {id: down, msg: DOWN, from: a, to: b, proto: SIP}\n" +
		"  - {id: work, do: thinks, at: a}\n```\n\n---\n\n# T\n\n---\n\n## S\n\n```ims-scene\nid: s\nnodes: [a, b]\nsteps:\n" +
		"  - {id: both, title: Both, show: [down, work], text: A thinks and sends.}\n```\n"
	d, err := deck.Parse("process.md", source)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	var line, process EventShape
	for _, e := range diagram.Events {
		switch e.ID {
		case "down":
			line = e
		case "work":
			process = e
		}
	}
	if process.Box.crosses(line.X1, line.Y1, line.X2, line.Y2) {
		t.Errorf("the process at %v is on the line from (%.0f, %.0f) to (%.0f, %.0f)", process.Box, line.X1, line.Y1, line.X2, line.Y2)
	}
}

// TestCameraKeepsTheProcessesOfItsNodes makes sure that a step framed on
// a node shows whole the processes that it draws at that node, also one
// put beside the node, outside the box of the nodes in view: the stage
// does not cut what the node did.
func TestCameraKeepsTheProcessesOfItsNodes(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: i, label: I-CSCF, at: [2, 0]}\n  - {id: h, label: HSS, at: [3, 0]}\n  - {id: s, label: S-CSCF, at: [3, 1]}\nevents:\n" +
		"  - {id: stored, do: \"Stored: Call-ID A, CSeq 5\", at: s}\n" +
		"  - {id: late, msg: REGISTER, from: i, to: s, proto: SIP}\n" +
		"  - {id: compare, do: Compares the order, at: s}\n" +
		"  - {id: refused, msg: \"500\", from: s, to: i, proto: SIP}\n" +
		"  - {id: kept, do: Keeps the registration as it is, at: s}\n```\n\n---\n\n# T\n\n---\n\n## S\n\n" +
		"```ims-scene\nid: order\nnodes: [i, h, s]\nsteps:\n" +
		"  - {id: stored, title: Stored, only: [stored], focus: [s], text: S keeps it.}\n" +
		"  - {id: late, title: Late, show: [late], text: A late one.}\n" +
		"  - {id: compare, title: Compare, show: [compare], text: S compares.}\n" +
		"  - {id: refuse, title: Refuse, show: [refused, kept], active: refused, text: S refuses.}\n```\n"
	d, err := deck.Parse("processes.md", source)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	if len(diagram.Problems) > 0 {
		t.Fatal(diagram.Problems)
	}
	camera := diagram.Cameras[3]
	if camera == diagram.Bounds {
		t.Fatalf("the step refuse shows the whole diagram %v; the test needs a step framed on its nodes", camera)
	}
	for _, e := range diagram.Events {
		if e.Kind == deck.EventProcess && slices.Contains(d.Slides[1].Scene.Steps[3].Events, e.ID) && !camera.holds(e.Box) {
			t.Errorf("the view %v of the step refuse cuts the process %s at %v", camera, e.ID, e.Box)
		}
	}
}

// TestLabelsOfLanesStackTogether makes sure that the labels of two
// messages of one direction that a step draws together sit one right
// after the other, so that the label of the outer one stays near its
// line rather than a gap away from the label of the inner one.
func TestLabelsOfLanesStackTogether(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\nevents:\n" +
		"  - {id: second, msg: UAA, from: b, to: a, proto: Cx, note: (2nd)}\n" +
		"  - {id: first, msg: UAA, from: b, to: a, proto: Cx, note: (1st)}\n```\n\n---\n\n# T\n\n---\n\n## S\n\n```ims-scene\nid: s\nnodes: [a, b]\nsteps:\n" +
		"  - {id: both, title: Both, show: [second, first], text: The two answers.}\n```\n"
	d, err := deck.Parse("lanes.md", source)
	if err != nil {
		t.Fatal(err)
	}
	diagram := Draw(d.Model, d.Slides[1].Scene)
	labels := map[string]Box{}
	for _, e := range diagram.Events {
		labels[e.ID] = e.LabelBox()
	}
	inner, outer := labels["second"], labels["first"]
	if inner.overlaps(outer) {
		t.Fatalf("the labels %v and %v overlap", inner, outer)
	}
	if gap := outer.Y - (inner.Y + inner.H); gap > 6 {
		t.Errorf("the label of the outer lane is %.0f below the label of the inner one, want them one right after the other", gap)
	}
}

// TestTextStaysInItsBoxOnASmallPage makes sure that the name and the
// role of a node, and the words of a process, stay on one line in their
// box when a wide diagram is drawn small on its page: the box follows the
// scale of the diagram, so the text has to follow it too, even below the
// least sizes of a page. Otherwise a role wraps and runs out of the
// bottom of its box.
func TestTextStaysInItsBoxOnASmallPage(t *testing.T) {
	// Seven heads of a ladder, or six boxes of a map, side by side draw
	// the diagram at less than half its size.
	for view, width := range map[string]int{"ladder": 7, "map": 6} {
		var nodes, ids, events, shown strings.Builder
		for i := range width {
			fmt.Fprintf(&nodes, "  - {id: n%d, label: MMTel AS, role: entry of the home network, at: [%d, 0]}\n", i, i)
			fmt.Fprintf(&ids, "n%d, ", i)
		}
		for i := range 12 {
			fmt.Fprintf(&events, "  - {id: m%d, msg: INVITE, from: n0, to: n%d, proto: SIP}\n", i, width-1)
			fmt.Fprintf(&shown, "m%d, ", i)
		}
		events.WriteString("  - {id: check, do: checks the authentication response, at: n1}\n")
		shown.WriteString("check, ")
		source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" + nodes.String() +
			"events:\n" + events.String() + "```\n\n---\n\n# T\n\n---\n\n## S\n\n```ims-scene\nid: l\nview: " + view +
			"\nnodes: [" + strings.TrimSuffix(ids.String(), ", ") + "]\nsteps:\n" +
			"  - {id: all, title: All, show: [" + strings.TrimSuffix(shown.String(), ", ") + "], active: check, whole: true, checkpoint: true, text: The whole flow.}\n```\n"
		d, err := deck.Parse("small.md", source)
		if err != nil {
			t.Fatal(err)
		}
		pages, problems := Deck(d)
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		heads := 0
		var walk func([]Element)
		walk = func(list []Element) {
			for _, e := range list {
				switch e := e.(type) {
				case *Group:
					walk(e.Elements)
				case *TextBox:
					if !strings.HasPrefix(e.Name, "node ") && e.Name != "event check" {
						continue
					}
					heads++
					for _, p := range e.Paragraphs {
						if n := countLines(p.Runs, p.Size, e.W-2*e.Inset); n != 1 {
							t.Errorf("%s: %s says %q at %.1f points in %d lines of a box %.1f wide", view, e.Name, p.Runs[0].Text, p.Size, n, e.W)
						}
					}
					if h := paragraphsHeight(e.Paragraphs, e.W-2*e.Inset); h > e.H-2*e.Inset {
						t.Errorf("%s: the text of %s is %.1f high in a box %.1f high", view, e.Name, h, e.H)
					}
				}
			}
		}
		for _, p := range pages {
			walk(p.Elements)
		}
		if heads != width+1 {
			t.Fatalf("%s: %d boxes of nodes and processes drawn on the pages, want %d", view, heads, width+1)
		}
	}
}

// A local comparison closes gaps without changing the global network map.
func TestCompactMapKeepsNodeOrder(t *testing.T) {
	source := strings.ReplaceAll(sceneSource, "at: [1,", "at: [3,")
	d, err := deck.Parse("map.md", source)
	if err != nil {
		t.Fatal(err)
	}
	scene := d.Slides[1].Scene
	whole := Draw(d.Model, scene)
	scene.Compact = true
	local := Draw(d.Model, scene)
	for _, diagram := range []*Diagram{whole, local} {
		a, b, c := diagram.Nodes[0].Box, diagram.Nodes[1].Box, diagram.Nodes[2].Box
		if !(a.X < b.X && b.X == c.X && a.Y == b.Y && b.Y < c.Y) {
			t.Fatalf("lost relative position of nodes: %v", diagram.Nodes)
		}
	}
	gap := func(d *Diagram) float64 { return d.Nodes[1].Box.X - d.Nodes[0].Box.X }
	if gap(whole) != 3*gap(local) {
		t.Errorf("whole map spacing %v; local map spacing %v", gap(whole), gap(local))
	}
}

// TestEventHeadingCarriesTheNote makes sure that the detail of a step
// tells two messages of the same name apart by their notes, as their
// lines do.
func TestEventHeadingCarriesTheNote(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\nevents:\n" +
		"  - {id: one, msg: UAA, from: b, to: a, proto: Cx, note: (1st)}\n" +
		"  - {id: two, msg: UAA, from: b, to: a, proto: Cx, note: (2nd)}\n" +
		"  - {id: plain, msg: UAR, from: a, to: b, proto: Cx}\n```\n\n---\n\n# T\n"
	d, err := deck.Parse("heading.md", source)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		"one":   "UAA (1st) (Cx)  B → A",
		"two":   "UAA (2nd) (Cx)  B → A",
		"plain": "UAR (Cx)  A → B",
	} {
		e, _ := d.Model.Event(id)
		if got := EventHeading(d.Model, e); got != want {
			t.Errorf("the heading of %s is %q, want %q", id, got, want)
		}
	}
}

// shapeNames are the names of the shapes of a page, those inside its
// groups included.
func shapeNames(elements []Element) map[string]bool {
	names := map[string]bool{}
	var walk func([]Element)
	walk = func(list []Element) {
		for _, e := range list {
			switch e := e.(type) {
			case *Group:
				walk(e.Elements)
			case *TextBox:
				names[e.Name] = true
			case *Line:
				names[e.Name] = true
			case *Rect:
				names[e.Name] = true
			}
		}
	}
	walk(elements)
	return names
}
