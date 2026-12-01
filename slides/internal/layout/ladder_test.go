package layout

import (
	"strings"
	"testing"
)

func TestLadderIsShapes(t *testing.T) {
	d := parse(t, "## Ladder\n\n```ladder\nUE, P-CSCF, S-CSCF\n"+
		"UE -> P-CSCF -> S-CSCF: REGISTER // 1\n"+
		"UE <-- P-CSCF: 401\n"+
		"P-CSCF <-> S-CSCF: AAR, AAA\n"+
		"note UE, S-CSCF: registered\n```\n")
	pages, problems := Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	var group *Group
	for _, e := range pages[1].Elements {
		if g, ok := e.(*Group); ok {
			group = g
		}
	}
	if group == nil {
		t.Fatal("no group")
	}
	var lines []*Line
	var texts []string
	for _, e := range group.Elements {
		x, y, w, h := bounds(e)
		if x < group.X-0.01 || y < group.Y-0.01 || x+w > group.X+group.W+0.01 || y+h > group.Y+group.H+0.01 {
			t.Errorf("%T at %.0f,%.0f %.0fx%.0f is outside the group", e, x, y, w, h)
		}
		switch e := e.(type) {
		case *Line:
			lines = append(lines, e)
		case *TextBox:
			texts = append(texts, e.Paragraphs[0].Runs[0].Text)
		}
	}
	// Three lifelines, two segments of the REGISTER, one 401 and one pair.
	if len(lines) != 7 {
		t.Fatalf("%d lines, want 7", len(lines))
	}
	register, unauthorized, pair := lines[3], lines[5], lines[6]
	if !(register.X2 > register.X1) || register.Dash || !register.HeadEnd || register.HeadStart {
		t.Errorf("REGISTER = %+v", register)
	}
	if !(unauthorized.X2 < unauthorized.X1) || !unauthorized.Dash {
		t.Errorf("401 = %+v", unauthorized)
	}
	if !pair.HeadStart || !pair.HeadEnd {
		t.Errorf("AAR, AAA = %+v", pair)
	}
	if got := strings.Join(texts, ","); got != "UE,P-CSCF,S-CSCF,REGISTER,1,401,AAR, AAA,registered" {
		t.Errorf("texts = %s", got)
	}
}

func TestLadderLabelTooWideFails(t *testing.T) {
	d := parse(t, "## Ladder\n\n```ladder\nA, B\nnote A: "+strings.Repeat("wide ", 20)+"\n```\n")
	if _, problems := Deck(d); len(problems) != 1 || !strings.Contains(problems[0].Error(), "wider than the participants") {
		t.Errorf("problems = %v", problems)
	}
}

// TestLadderStepZoomsToItsLifelines makes sure that a step of a ladder
// that names nodes to zoom to is viewed with those lifelines and the rows
// it draws, not the whole width and an empty ladder below.
func TestLadderStepZoomsToItsLifelines(t *testing.T) {
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n" +
		"```ims-model\n" +
		"nodes:\n" +
		"  - {id: a, label: A, role: asks, at: [0, 0]}\n" +
		"  - {id: b, label: B, role: passes, at: [1, 0]}\n" +
		"  - {id: c, label: C, role: answers, at: [2, 0]}\n" +
		"events:\n" +
		"  - {id: one, msg: REQ, from: a, to: b, proto: SIP}\n" +
		"  - {id: two, msg: REQ, from: b, to: c, proto: SIP}\n" +
		"  - {id: three, msg: '200', from: c, to: b, proto: SIP}\n" +
		"  - {id: four, msg: '200', from: b, to: a, proto: SIP}\n" +
		"  - {id: five, msg: ACK, from: a, to: b, proto: SIP}\n" +
		"  - {id: six, msg: ACK, from: b, to: c, proto: SIP}\n" +
		"```\n\n---\n\n# T\n\n---\n\n## A scene\n\n" +
		"```ims-scene\n" +
		"id: ladder\n" +
		"view: ladder\n" +
		"steps:\n" +
		"  - {id: first, title: First, show: [one], zoom: [a, b], text: A sends.}\n" +
		"  - {id: second, title: Second, show: [two, three, four, five, six], text: The rest.}\n" +
		"```\n"
	_, diagram := drawInside(t, source)
	if len(diagram.Problems) > 0 {
		t.Fatal(diagram.Problems)
	}
	head := map[string]Box{}
	for _, l := range diagram.Lines {
		head[l.ID] = l.Head
	}
	first, second := diagram.Cameras[0], diagram.Cameras[1]
	if cx, cy := head["c"].Center(); !first.holds(head["a"]) || !first.holds(head["b"]) || first.contains(cx, cy) {
		t.Errorf("camera %v of the zoomed step does not show just the lifelines of a and b", first)
	}
	if first.H >= second.H {
		t.Errorf("camera %v of the zoomed step is as tall as the one of the whole ladder %v", first, second)
	}
	if !second.holds(head["c"]) {
		t.Errorf("camera %v of the step without zoom leaves out a lifeline", second)
	}
}
