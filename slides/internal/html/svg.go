package html

import (
	"fmt"
	"html"
	"math"
	"slices"
	"strings"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
	"github.com/yuu-biz/ims-practice/slides/internal/layout"
)

// num writes a coordinate of an SVG with two decimals at most.
func num(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func viewBox(b layout.Box) string {
	return num(b.X) + " " + num(b.Y) + " " + num(b.W) + " " + num(b.H)
}

// diagramSVG writes the SVG of a scene as its step k leaves it. Every
// node and every event of the scene is in it, each with its id, and the
// state of the step is in the classes: the script of the page moves from
// step to step by changing them, so the same markup is the still figure
// of the reading view and the first state of the stage.
//
// prefix makes the ids of the SVG unique in the page, which holds the
// same scene more than once.
func diagramSVG(b *strings.Builder, d *deck.Deck, s deck.Slide, diagram *layout.Diagram, k int, prefix string, camera layout.Box) {
	scene := s.Scene
	step := scene.Steps[k]
	fmt.Fprintf(b, `<svg class="diagram view-%s" viewBox="%s" preserveAspectRatio="xMidYMid meet" role="img" aria-label="%s">`,
		diagram.View, viewBox(camera), html.EscapeString(deck.PlainText(s.Title)))
	b.WriteString("<defs>")
	for _, family := range layout.Families {
		color := layout.Colors.FamilyColors[family]
		fmt.Fprintf(b, `<marker id="%s-arrow-%s" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#%s"/></marker>`,
			prefix, family, color)
	}
	b.WriteString("</defs>")
	fmt.Fprintf(b, `<g class="world" id="%s-world">`, prefix)
	for _, g := range diagram.Groups {
		fmt.Fprintf(b, `<g class="group" data-id="%s"><rect x="%s" y="%s" width="%s" height="%s" rx="14"/><text x="%s" y="%s">%s</text></g>`,
			g.ID, num(g.Box.X), num(g.Box.Y), num(g.Box.W), num(g.Box.H), num(g.LabelX), num(g.LabelY), spansText(g.Label))
	}
	touched := map[string]bool{}
	for _, e := range diagram.Events {
		if slices.Contains(step.Events, e.ID) {
			for _, n := range e.Nodes {
				touched[n] = true
			}
		}
	}
	nodeState := func(id string) string {
		switch {
		case diagram.Opens[k] != nil && slices.Contains(diagram.Opens[k].Under, id):
			return "under"
		case slices.Contains(step.Focus, id):
			return "focus"
		case len(step.Focus) > 0 && !touched[id]:
			return "dim"
		}
		return "plain"
	}
	for _, l := range diagram.Lines {
		fmt.Fprintf(b, `<line class="lifeline" data-id="%s" x1="%s" y1="%s" x2="%s" y2="%s"/>`, l.ID, num(l.X), num(l.Y1), num(l.X), num(l.Y2))
	}
	for _, n := range diagram.Nodes {
		cx, cy := n.Box.Center()
		labelY := cy + layout.DiagramNodeSize*0.35
		if len(n.Role) > 0 {
			labelY = cy - 2
		}
		size := ""
		if n.NameSize > 0 && n.NameSize < layout.DiagramNodeSize {
			size = fmt.Sprintf(` style="font-size:%spx"`, num(n.NameSize))
		}
		fmt.Fprintf(b, `<g class="node" data-id="%s" data-state="%s"><rect x="%s" y="%s" width="%s" height="%s" rx="10"/><text class="name" x="%s" y="%s"%s>%s</text>`,
			n.ID, nodeState(n.ID), num(n.Box.X), num(n.Box.Y), num(n.Box.W), num(n.Box.H), num(cx), num(labelY), size, html.EscapeString(n.Label))
		if len(n.Role) > 0 {
			fmt.Fprintf(b, `<text class="role" x="%s" y="%s">%s</text>`, num(cx), num(cy+21), spansText(n.Role))
		}
		b.WriteString("</g>")
	}
	open := diagram.Opens[k]
	stateOf := func(id, node string) string {
		if !slices.Contains(step.Events, id) || (open == nil && node != "") || (open != nil && open.Node != node && node != "") {
			return "off"
		}
		if node == "" && open != nil {
			if _, ok := throughOf(diagram, open.Node, id); ok {
				return "off"
			}
		}
		if id == step.Active {
			return "active"
		}
		return "done"
	}
	for _, e := range diagram.Events {
		attrs := ""
		if alts := alternatives(diagram, e.ID); len(alts) > 0 {
			attrs = fmt.Sprintf(` data-alts="%s"`, strings.Join(alts, " "))
		}
		eventSVG(b, e, prefix, diagram.View, "", attrs, stateOf(e.ID, ""))
	}
	// The insides of the nodes that steps open, over the rest, and the
	// messages to and from an open node over them.
	for _, in := range diagram.Interiors {
		interiorSVG(b, diagram, in, k, prefix, step.Trace, stateOf)
	}
	for _, in := range diagram.Interiors {
		for _, e := range in.Through {
			attrs := fmt.Sprintf(` data-open="%s"`, in.Node)
			if e.Part != "" {
				attrs += fmt.Sprintf(` data-part="%s"`, e.Part)
			}
			eventSVG(b, e, prefix, diagram.View, " through", attrs, stateOf(e.ID, in.Node))
		}
	}
	b.WriteString("</g>")
	if diagram.View == deck.ViewLadder {
		// The heads of the lifelines stay at the top of the view; the
		// script moves them with it.
		fmt.Fprintf(b, `<g class="heads" transform="translate(0 %s)">`, num(camera.Y))
		// A band behind the heads hides the rows that the view has
		// scrolled past. It reaches up past the top of the camera, into
		// the room that the stage adds above the view when its shape is
		// not that of the camera.
		const above = 1000.0
		fmt.Fprintf(b, `<rect class="band" x="%s" y="%s" width="%s" height="%s"/>`, num(diagram.Bounds.X), num(-above), num(diagram.Bounds.W), num(above+diagram.Lines[0].Head.Y+diagram.Lines[0].Head.H+10))
		for _, l := range diagram.Lines {
			cx, cy := l.Head.Center()
			nameY := cy + 6
			if len(l.Role) > 0 {
				nameY = cy - 1
			}
			fmt.Fprintf(b, `<g class="node" data-id="%s" data-state="%s"><rect x="%s" y="%s" width="%s" height="%s" rx="8"/><text class="name" x="%s" y="%s">%s</text>`,
				l.ID, nodeState(l.ID), num(l.Head.X), num(l.Head.Y), num(l.Head.W), num(l.Head.H), num(cx), num(nameY), html.EscapeString(l.Label))
			if len(l.Role) > 0 {
				size := ""
				if l.RoleSize < layout.DiagramRoleSize {
					size = fmt.Sprintf(` style="font-size:%spx"`, num(l.RoleSize))
				}
				fmt.Fprintf(b, `<text class="role" x="%s" y="%s"%s>%s</text>`, num(cx), num(cy+19), size, spansText(l.Role))
			}
			b.WriteString("</g>")
		}
		b.WriteString("</g>")
	}
	b.WriteString("</svg>")
}

// eventSVG writes the group of one event: the box of a process, or the
// line of a message, a relation or a flow with its label.
func eventSVG(b *strings.Builder, e layout.EventShape, prefix string, view deck.View, class, attrs, state string) {
	fmt.Fprintf(b, `<g class="event %s%s" data-id="%s" data-nodes="%s"%s data-state="%s">`, e.Family, class, e.ID, strings.Join(e.Nodes, " "), attrs, state)
	switch e.Kind {
	case deck.EventProcess:
		cx, cy := e.Box.Center()
		fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" rx="8"/><text class="label" x="%s" y="%s">%s</text>`,
			num(e.Box.X), num(e.Box.Y), num(e.Box.W), num(e.Box.H), num(cx), num(cy+5), labelText(e))
	case deck.EventValue:
		cx, _ := e.Box.Center()
		fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" rx="10"/>`, num(e.Box.X), num(e.Box.Y), num(e.Box.W), num(e.Box.H))
		if caption := e.ValueCaption(); caption != "" {
			fmt.Fprintf(b, `<text class="note" x="%s" y="%s">%s</text>`, num(cx), num(e.Box.Y+6+layout.ValueNoteSize), html.EscapeString(caption))
		}
		fmt.Fprintf(b, `<text class="value" x="%s" y="%s">%s</text>`, num(cx), num(e.Box.Y+e.Box.H-14), html.EscapeString(e.Label))
	default:
		length := math.Hypot(e.X2-e.X1, e.Y2-e.Y1)
		marker := fmt.Sprintf(` marker-end="url(#%s-arrow-%s)"`, prefix, e.Family)
		if e.Undirected {
			marker = ""
		}
		motion := ""
		if e.Kind == deck.EventMessage || e.Kind == deck.EventFlow {
			motion = ` class="signal"`
		}
		fmt.Fprintf(b, `<line%s x1="%s" y1="%s" x2="%s" y2="%s" pathLength="%s"%s/>`, motion,
			num(e.X1), num(e.Y1), num(e.X2), num(e.Y2), num(math.Round(length)), marker)
		box := e.LabelBox()
		fmt.Fprintf(b, `<rect class="pill" x="%s" y="%s" width="%s" height="%s" rx="9"/>`,
			num(box.X), num(box.Y), num(box.W), num(box.H))
		if e.LabelLines() == 2 && (view == deck.ViewMap || e.Kind == deck.EventFlow) {
			fmt.Fprintf(b, `<text class="label" x="%s" y="%s">%s</text><text class="sub" x="%s" y="%s">%s</text>`,
				num(e.LabelX), num(box.Y+2+layout.DiagramLabelSize), labelText(e),
				num(e.LabelX), num(box.Y+box.H-5), html.EscapeString(e.SubText()))
		} else {
			fmt.Fprintf(b, `<text class="label" x="%s" y="%s">%s`, num(e.LabelX), num(e.LabelY+5), labelText(e))
			if sub := e.SubText(); sub != "" {
				fmt.Fprintf(b, `<tspan class="sub"> %s</tspan>`, html.EscapeString(sub))
			}
			b.WriteString("</text>")
		}
	}
	b.WriteString("</g>")
}

// interiorSVG writes the inside of a node: a group that the script moves
// to the place of the step that opens it, with the frame, the name of the
// node, its parts, and the values and the flows that the scene draws.
func interiorSVG(b *strings.Builder, diagram *layout.Diagram, in *layout.InteriorShape, k int, prefix string, trace []string, stateOf func(id, node string) string) {
	state, at := "closed", (*layout.Opening)(nil)
	for _, o := range diagram.Opens {
		if o != nil && o.Node == in.Node && at == nil {
			at = o
		}
	}
	if o := diagram.Opens[k]; o != nil && o.Node == in.Node {
		state, at = "open", o
	}
	fmt.Fprintf(b, `<g class="interior" data-id="%s" data-state="%s" data-w="%s" data-h="%s" transform="translate(%s %s)">`,
		in.Node, state, num(in.W), num(in.H), num(at.X), num(at.Y))
	if t := in.Tether; t != [4]float64{} {
		fmt.Fprintf(b, `<line class="tether" x1="%s" y1="%s" x2="%s" y2="%s"/>`, num(t[0]), num(t[1]), num(t[2]), num(t[3]))
	}
	fmt.Fprintf(b, `<rect class="frame" x="0" y="0" width="%s" height="%s" rx="16"/>`, num(in.W), num(in.H))
	b.WriteString(`<g class="inside">`)
	baseline := in.Head.Y + in.Head.H*0.72
	fmt.Fprintf(b, `<text class="name" x="%s" y="%s">%s</text>`, num(in.Head.X), num(baseline), html.EscapeString(in.Label))
	if len(in.Role) > 0 {
		fmt.Fprintf(b, `<text class="role" x="%s" y="%s">%s</text>`, num(in.RoleX), num(baseline), spansText(in.Role))
	}
	for _, p := range in.Parts {
		fmt.Fprintf(b, `<g class="part" data-id="%s"><rect x="%s" y="%s" width="%s" height="%s" rx="12"/><text x="%s" y="%s">%s</text></g>`,
			p.ID, num(p.Box.X), num(p.Box.Y), num(p.Box.W), num(p.Box.H), num(p.Box.X+16), num(p.Box.Y+32), spansText(p.Label))
	}
	for _, e := range in.Events {
		attrs := ""
		if e.Kind == deck.EventValue {
			attrs = fmt.Sprintf(` data-slot="%s/%s/%s"`, in.Node, e.Part, e.Slot)
			if slices.Contains(trace, e.ID) {
				attrs += " data-traced"
			}
		}
		eventSVG(b, e, prefix, deck.ViewMap, " inner", attrs, stateOf(e.ID, in.Node))
	}
	b.WriteString("</g></g>")
}

// throughOf returns the shape of a message drawn while the node is open.
func throughOf(diagram *layout.Diagram, node, id string) (layout.EventShape, bool) {
	if in := diagram.Interior(node); in != nil {
		for _, e := range in.Through {
			if e.ID == id {
				return e, true
			}
		}
	}
	return layout.EventShape{}, false
}

// alternatives are the nodes that, open, draw the event in another way.
func alternatives(diagram *layout.Diagram, id string) []string {
	var out []string
	for _, in := range diagram.Interiors {
		if _, ok := throughOf(diagram, in.Node, id); ok {
			out = append(out, in.Node)
		}
	}
	return out
}

// labelText is the label of a message, escaped, with the number of the
// step that it belongs to in a tspan of its own: the stage, which shows
// one step at a time, leaves the number out, so that the numbers of the
// steps of the guide in a title are the only numbers on it; a still page
// keeps it to tie the arrow to the text of its step.
func labelText(e layout.EventShape) string {
	full := e.LabelText()
	mark := strings.TrimSuffix(full, e.Label)
	if mark == "" || mark == full {
		return html.EscapeString(full)
	}
	return `<tspan class="num">` + html.EscapeString(mark) + `</tspan>` + html.EscapeString(e.Label)
}

// spansText is the text of spans, escaped, without their styles: the
// text of an SVG has no links.
func spansText(spans []deck.Span) string {
	return html.EscapeString(deck.PlainText(spans))
}

// legend lists the kinds of line that a diagram draws.
func legend(b *strings.Builder, lang string, diagram *layout.Diagram) {
	var families []string
	for _, e := range diagram.Events {
		if !slices.Contains(families, e.Family) {
			families = append(families, e.Family)
		}
	}
	for _, in := range diagram.Interiors {
		for _, e := range in.Events {
			if e.Kind == deck.EventFlow && !slices.Contains(families, e.Family) {
				families = append(families, e.Family)
			}
		}
	}
	slices.SortFunc(families, func(a, c string) int { return slices.Index(layout.Families, a) - slices.Index(layout.Families, c) })
	b.WriteString(`<ul class="legend">`)
	for _, f := range families {
		sample := `<line x1="1" y1="5" x2="27" y2="5"/>`
		if f == "process" {
			sample = `<rect x="1" y="1" width="26" height="8" rx="2"/>`
		}
		fmt.Fprintf(b, `<li class="%s"><svg viewBox="0 0 28 10" aria-hidden="true">%s</svg>%s</li>`, f, sample, html.EscapeString(words[lang]["family-"+f]))
	}
	b.WriteString("</ul>")
}

// elementsSVG draws placed elements of the layout, such as a ladder of
// a slide, as an SVG of their own: the reading view flows its text and
// keeps the diagrams as pictures that scale with the page.
func elementsSVG(b *strings.Builder, elements []layout.Element, width, height float64) {
	fmt.Fprintf(b, `<svg class="shapes" viewBox="0 0 %s %s" role="img">`, num(width), num(height+2))
	drawElements(b, elements)
	b.WriteString("</svg>")
}

// drawElements writes placed elements as SVG shapes whose look is in
// their attributes, so that they need no style sheet.
func drawElements(b *strings.Builder, elements []layout.Element) {
	var draw func([]layout.Element)
	draw = func(list []layout.Element) {
		for _, e := range list {
			switch e := e.(type) {
			case *layout.Group:
				draw(e.Elements)
			case *layout.Rect:
				fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="#%s"%s%s/>`, num(e.X), num(e.Y), num(e.W), num(e.H), e.Fill, corner(e.Round), outline(e.Line, 0, e.Dash))
			case *layout.Line:
				dash := ""
				switch {
				case e.Dash:
					dash = fmt.Sprintf(` stroke-dasharray="%s %s"`, num(4*e.Width), num(3*e.Width))
				case e.Dot:
					dash = fmt.Sprintf(` stroke-dasharray="%s %s" stroke-linecap="round"`, num(0.1), num(2.5*e.Width))
				}
				fmt.Fprintf(b, `<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="#%s" stroke-width="%s"%s/>`, num(e.X1), num(e.Y1), num(e.X2), num(e.Y2), e.Color, num(e.Width), dash)
				head := func(x1, y1, x2, y2 float64) {
					length := max(3*e.Width, 5)
					n := max(1e-9, math.Hypot(x2-x1, y2-y1))
					ux, uy := (x2-x1)/n, (y2-y1)/n
					bx, by := x2-ux*length, y2-uy*length
					ox, oy := -uy*length/2, ux*length/2
					fmt.Fprintf(b, `<polygon points="%s,%s %s,%s %s,%s" fill="#%s"/>`, num(x2), num(y2), num(bx+ox), num(by+oy), num(bx-ox), num(by-oy), e.Color)
				}
				if e.HeadEnd {
					head(e.X1, e.Y1, e.X2, e.Y2)
				}
				if e.HeadStart {
					head(e.X2, e.Y2, e.X1, e.Y1)
				}
			case *layout.Table:
				y := e.Y
				for _, row := range e.Rows {
					x := e.X
					for i, cell := range row.Cells {
						w := e.Columns[i]
						fill := "none"
						if row.Header {
							fill = "#" + layout.Colors.ColorHeaderFill
						}
						fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s" stroke="#%s" stroke-width="0.75"/>`, num(x), num(y), num(w), num(row.Height), fill, layout.Colors.ColorRule)
						paragraphText(b, cell, x+e.Padding.X, y+e.Padding.Y, w-2*e.Padding.X, "start")
						x += w
					}
					y += row.Height
				}
			case *layout.TextBox:
				if e.Fill != "" || e.Line != "" {
					fill := "none"
					if e.Fill != "" {
						fill = "#" + e.Fill
					}
					fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"%s%s/>`, num(e.X), num(e.Y), num(e.W), num(e.H), fill, corner(e.Round), outline(e.Line, e.LineWidth, false))
				}
				y := e.Y + e.Inset
				total := 0.0
				for _, p := range e.Paragraphs {
					lines := 1
					if !e.NoWrap {
						lines = len(layout.WrapText(p.Runs, p.Size, e.W-2*e.Inset-p.Indent))
					}
					total += float64(lines) * p.LineHeight
				}
				if e.Anchor == layout.AnchorMiddle {
					y = e.Y + (e.H-total)/2
				}
				for _, p := range e.Paragraphs {
					x, anchor := e.X+e.Inset+p.Indent, "start"
					switch p.Align {
					case layout.AlignCenter:
						x, anchor = e.X+e.W/2, "middle"
					case layout.AlignRight:
						x, anchor = e.X+e.W-e.Inset, "end"
					}
					width := e.W - 2*e.Inset - p.Indent
					if e.NoWrap {
						width = 0
					}
					y += paragraphText(b, p, x, y, width, anchor)
				}
			}
		}
	}
	draw(elements)
}

func stroke(color string) string {
	if color == "" {
		return ""
	}
	return ` stroke="#` + color + `"`
}

// paragraphText writes a paragraph from y down, each line where the
// layout broke it for width (on one line when width is 0), and returns
// the height that it takes.
func paragraphText(b *strings.Builder, p layout.Paragraph, x, y, width float64, anchor string) float64 {
	weight := ""
	if p.Bold {
		weight = ` font-weight="bold"`
	}
	color := p.Color
	if color == "" {
		color = layout.Colors.ColorInk
	}
	var lines []string
	if width > 0 {
		lines = layout.WrapText(p.Runs, p.Size, width)
	} else {
		text := ""
		for _, r := range p.Runs {
			text += r.Text
		}
		lines = []string{text}
	}
	for i, line := range lines {
		fmt.Fprintf(b, `<text x="%s" y="%s" font-size="%s" fill="#%s" text-anchor="%s"%s>%s</text>`,
			num(x), num(y+float64(i)*p.LineHeight+p.LineHeight*0.75), num(p.Size), color, anchor, weight, html.EscapeString(line))
	}
	return float64(len(lines)) * p.LineHeight
}

// outline is the stroke of a box: its colour and width, dashed if asked.
func outline(color string, width float64, dash bool) string {
	if color == "" {
		return ""
	}
	out := stroke(color)
	if width > 0 {
		out += ` stroke-width="` + num(width) + `"`
	}
	if dash {
		out += ` stroke-dasharray="6 4"`
	}
	return out
}

// corner rounds the corners of a box that asks for it.
func corner(round bool) string {
	if round {
		return ` rx="8"`
	}
	return ""
}
