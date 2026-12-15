package html

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
	"github.com/yuu-biz/ims-practice/slides/internal/layout"
)

const sceneSource = "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n" +
	"```ims-model\n" +
	"nodes:\n" +
	"  - {id: a, label: A, at: [0, 0]}\n" +
	"  - {id: b, label: B, at: [3, 0]}\n" +
	"events:\n" +
	"  - {id: req, msg: REQ, from: a, to: b, proto: SIP, fields: [{Request-URI: \"`sip:b` </script>\"}]}\n" +
	"  - {id: ans, msg: 200 OK, from: b, to: a, proto: SIP}\n" +
	"```\n\n---\n\n# T\n\n---\n\n## A scene\n\n" +
	"```ims-scene\n" +
	"id: flow\n" +
	"steps:\n" +
	"  - {id: send, title: Send, show: [req], text: A sends.}\n" +
	"  - {id: answer, title: Answer, show: [ans], zoom: [a], text: B answers.}\n" +
	"```\n\nThe longer explanation, [with a link](../../../docs/guide/en/x.md).\n"

func buildScene(t *testing.T, o Options) string {
	t.Helper()
	d, err := deck.Parse("scene.md", sceneSource)
	if err != nil {
		t.Fatal(err)
	}
	pages, problems := layout.Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	var out bytes.Buffer
	if err := WriteWith(&out, d, pages, o); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// TestStepsAreInTheData makes sure that the page carries the complete
// state of every step, which the script draws from: an address with a
// step opens that state without stepping to it.
func TestStepsAreInTheData(t *testing.T) {
	page := buildScene(t, Options{})
	m := regexp.MustCompile(`(?s)<script type="application/json" id="data">(.*?)</script>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no data")
	}
	var data struct {
		Scenes []sceneData
	}
	if err := json.Unmarshal([]byte(strings.ReplaceAll(m[1], `<\/`, "</")), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Scenes) != 2 || data.Scenes[0].ID != "1" || data.Scenes[1].ID != "flow" {
		t.Fatalf("scenes = %+v", data.Scenes)
	}
	steps := data.Scenes[1].Steps
	if len(steps) != 2 || strings.Join(steps[1].Events, " ") != "req ans" || steps[1].Active != "ans" {
		t.Errorf("steps = %+v", steps)
	}
	if steps[1].Camera[2] >= steps[0].Camera[2] {
		t.Error("the step that zooms has no smaller view")
	}
	if strings.Contains(m[1], "</script>") {
		t.Error("the data ends its script element early")
	}
}

func TestSceneMarkup(t *testing.T) {
	page := buildScene(t, Options{Repository: "https://example.org/tree", Translation: "../ja/scene.html", TranslationLang: "ja"})
	for _, want := range []string{
		`<section class="slide scene has-detail has-more" id="slide-flow"`,
		`<g class="event sip" data-id="req" data-nodes="a b" data-state="active">`,
		`<g class="event sip" data-id="ans" data-nodes="b a" data-state="off">`,
		`<div class="step" data-step="answer" hidden>`,
		`<a href="https://example.org/tree/docs/guide/en/x.md">`,
		`<a id="translation" href="../ja/scene.html" hreflang="ja" lang="ja">日本語</a>`,
		`<article id="reading" hidden`,
		`<figure class="checkpoint">`,
		// The ends of a message stay on one line: "S-CSCF" breaks after its
		// hyphen in a browser.
		`<h4>REQ (SIP) <span class="ends">A → B</span></h4>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	if regexp.MustCompile(`(?i)<(script|link|img|iframe)[^>]+(src|href)=`).MatchString(page) {
		t.Error("the page loads a file")
	}
}

// TestLadderBandCoversTheRoomAboveTheHeads makes sure that the band
// behind the heads of a ladder reaches above them, into the room that a
// stage of another shape than the camera adds there: a row that the
// view has scrolled past does not show above the heads. The heads say
// the role of each node as well.
func TestLadderBandCoversTheRoomAboveTheHeads(t *testing.T) {
	source := strings.Replace(sceneSource, "id: flow\n", "id: flow\nview: ladder\n", 1)
	source = strings.Replace(source, "{id: a, label: A, at: [0, 0]}", "{id: a, label: A, role: sends, at: [0, 0]}", 1)
	d, err := deck.Parse("ladder.md", source)
	if err != nil {
		t.Fatal(err)
	}
	pages, problems := layout.Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	var out bytes.Buffer
	if err := WriteWith(&out, d, pages, Options{}); err != nil {
		t.Fatal(err)
	}
	band := regexp.MustCompile(`<rect class="band" x="[^"]*" y="(-?[0-9.]+)"`).FindStringSubmatch(out.String())
	if band == nil || !strings.HasPrefix(band[1], "-") {
		t.Errorf("the band starts at %v, not above the heads", band)
	}
	if !strings.Contains(out.String(), `<text class="role"`) || !strings.Contains(out.String(), ">sends</text>") {
		t.Error("the head of a has no role")
	}
}

// TestReadingShowsAWholeLadderWhole makes sure that the reading view
// draws the whole of a ladder at a step that shows the whole, as the
// stage does, and not only its last rows: the text of such a step speaks
// of the whole flow, from its first message.
func TestReadingShowsAWholeLadderWhole(t *testing.T) {
	var events, ids strings.Builder
	for i := range 14 {
		fmt.Fprintf(&events, "  - {id: m%d, msg: M%d, from: a, to: b, proto: SIP}\n", i, i)
		fmt.Fprintf(&ids, "m%d, ", i)
	}
	source := "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n```ims-model\nnodes:\n" +
		"  - {id: a, label: A, at: [0, 0]}\n  - {id: b, label: B, at: [1, 0]}\nevents:\n" + events.String() +
		"```\n\n---\n\n# T\n\n---\n\n## S\n\n```ims-scene\nid: l\nview: ladder\nsteps:\n" +
		"  - {id: all, title: All, show: [" + strings.TrimSuffix(ids.String(), ", ") + "], whole: true, checkpoint: true, text: The whole flow.}\n```\n"
	d, err := deck.Parse("whole.md", source)
	if err != nil {
		t.Fatal(err)
	}
	pages, problems := layout.Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	var out bytes.Buffer
	if err := WriteWith(&out, d, pages, Options{}); err != nil {
		t.Fatal(err)
	}
	page := out.String()
	reading := page[strings.Index(page, `<article id="reading"`):]
	got := regexp.MustCompile(`<figure class="checkpoint"><svg [^>]*viewBox="([^"]*)"`).FindStringSubmatch(reading)
	diagram := layout.Draw(d.Model, d.Slides[1].Scene)
	if want := viewBox(diagram.Cameras[0]); got == nil || got[1] != want {
		t.Errorf("the reading view frames %v, want the whole ladder %s", got, want)
	}
}

// insideSource opens node b: the request enters its part in, where a
// value appears, and the answer leaves from that part.
const insideSource = "---\ntitle: T\nfooter: F\nlang: en\nformat: visual\n---\n\n" +
	"```ims-model\n" +
	"nodes:\n" +
	"  - {id: a, label: A, at: [0, 0]}\n" +
	"  - id: b\n" +
	"    label: B\n" +
	"    at: [1, 1]\n" +
	"    parts:\n" +
	"      - {id: in, label: takes it, at: [0, 0]}\n" +
	"      - {id: store, label: keeps it, at: [1, 0]}\n" +
	"events:\n" +
	"  - {id: req, msg: REQ, from: a, to: b.in, proto: SIP}\n" +
	"  - {id: made, val: N1, note: nonce, at: b.in}\n" +
	"  - {id: put, flow: put, from: b.in, to: b.store}\n" +
	"  - {id: ans, msg: '401', from: b.in, to: a, proto: SIP}\n" +
	"```\n\n---\n\n# T\n\n---\n\n## A scene\n\n" +
	"```ims-scene\n" +
	"id: inside\n" +
	"steps:\n" +
	"  - {id: send, title: Send, show: [req], text: A sends.}\n" +
	"  - {id: open, title: Open, open: b, show: [made], checkpoint: true, text: B makes N1.}\n" +
	"  - {id: keep, title: Keep, open: b, show: [put], trace: [made], checkpoint: true, text: B keeps N1.}\n" +
	"  - {id: answer, title: Answer, show: [ans], text: B answers.}\n" +
	"```\n"

// TestInsideMarkup makes sure that the page holds the inside of the node
// that a step opens, its parts, its values in their slots and its flows,
// the messages to it drawn twice, to the node and to its part, and the
// place of the frame in the data of each step that opens it.
func TestInsideMarkup(t *testing.T) {
	d, err := deck.Parse("inside.md", insideSource)
	if err != nil {
		t.Fatal(err)
	}
	pages, problems := layout.Deck(d)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	var out bytes.Buffer
	if err := WriteWith(&out, d, pages, Options{}); err != nil {
		t.Fatal(err)
	}
	page := out.String()
	for _, want := range []string{
		`<g class="interior" data-id="b" data-state="closed"`,
		`<g class="interior" data-id="b" data-state="open"`,
		`<g class="part" data-id="in">`,
		`<g class="event value inner" data-id="made" data-nodes="b" data-slot="b/in/made"`,
		`<g class="event flow inner" data-id="put" data-nodes="b" data-state="off"><line class="signal"`,
		`<g class="event sip" data-id="req" data-nodes="a b" data-alts="b" data-state="active">`,
		`<g class="event sip through" data-id="req" data-nodes="a b" data-open="b" data-part="in" data-state="off">`,
		`data-slot="b/in/made" data-traced data-state="done"`,
		`>N1</text>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	m := regexp.MustCompile(`(?s)<script type="application/json" id="data">(.*?)</script>`).FindStringSubmatch(page)
	var data struct{ Scenes []sceneData }
	if err := json.Unmarshal([]byte(strings.ReplaceAll(m[1], `<\/`, "</")), &data); err != nil {
		t.Fatal(err)
	}
	steps := data.Scenes[1].Steps
	if steps[0].Open != "" || steps[1].Open != "b" || steps[2].At != steps[1].At || steps[3].Open != "" {
		t.Errorf("steps = %+v", steps)
	}
	// The frame grows out of the box of b, which is inside it.
	if f := steps[1].From; f[0] <= 0 || f[1] <= 0 || f[2] != 200 {
		t.Errorf("the frame grows out of %v, not out of the box of b", f)
	}
}
