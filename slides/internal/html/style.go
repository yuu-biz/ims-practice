package html

import (
	"fmt"
	"strings"

	"github.com/yuu-biz/ims-practice/slides/internal/layout"
)

// The stage is 1280 by 720 CSS pixels before it is scaled to the window,
// 16:9 as the pptx. A slide of blocks is laid out at 960 by 540 points
// and drawn at 4/3 of that, so that it fills the stage; a point of the
// layout is then 4/3 of a pixel of the stage, as a point is 4/3 of a CSS
// pixel. The diagrams have units of their own, which the SVG scales to
// its box.
const (
	stageWidth  = 1280.0
	stageHeight = 720.0
)

// style is the style sheet of a deck. The sizes and the colours of the
// boxes of a slide of blocks are on the boxes, from the layout; the
// sheet holds what they share, and the look of the scenes.
func style() string {
	families := ""
	for _, f := range layout.Families {
		families += fmt.Sprintf(".event.%[1]s line, .legend .%[1]s line { stroke: #%[2]s; }\n", f, layout.Colors.FamilyColors[f])
	}
	r := strings.NewReplacer(
		"$SCHEME", layout.Colors.Scheme, "$SANS", layout.CSSSans, "$MONO", layout.CSSMono,
		"$TEXT", "#"+layout.Colors.ColorText, "$MUTED", "#"+layout.Colors.ColorMuted, "$ACCENT", "#"+layout.Colors.ColorAccent,
		"$LINK", "#"+layout.Colors.ColorLink, "$RULE", "#"+layout.Colors.ColorRule, "$HEADFILL", "#"+layout.Colors.ColorHeaderFill,
		"$CODEFILL", "#"+layout.Colors.ColorCodeFill, "$CODELINE", "#"+layout.Colors.ColorCodeLine,
		"$STAGEFILL", "#"+layout.Colors.ColorStage, "$INK", "#"+layout.Colors.ColorInk,
		"$NODEFILL", "#"+layout.Colors.ColorNodeFill, "$NODELINE", "#"+layout.Colors.ColorNodeLine,
		"$FOCUSFILL", "#"+layout.Colors.ColorFocusFill, "$FOCUSLINE", "#"+layout.Colors.ColorFocusLine,
		"$GROUPLINE", "#"+layout.Colors.ColorGroupLine, "$PROCFILL", "#"+layout.Colors.ColorProcessFill, "$PROCLINE", "#"+layout.Colors.ColorProcessLine,
		"$PAPER", "#"+layout.Colors.ColorPaper, "$CHROME", "#"+layout.Colors.ColorChrome, "$ONCHROME", "#"+layout.Colors.ColorOnChrome,
		"$DIM", "#"+layout.Colors.ColorDimText, "$LIFELINE", "#"+layout.Colors.ColorLifeline,
		"$PAGEW", px(layout.SlideWidth), "$PAGEH", px(layout.SlideHeight),
		"$PAGESCALE", fmt.Sprintf("%.6f", stageWidth/layout.SlideWidth),
		"$CODESCALE", fmt.Sprintf("%gem", layout.CodeScale),
		"$NODESIZE", px(layout.DiagramNodeSize), "$LADDERNAME", px(layout.DiagramNodeSize*0.85), "$ROLESIZE", px(layout.DiagramRoleSize),
		"$LABELSIZE", px(layout.DiagramLabelSize), "$SUBSIZE", px(layout.DiagramSubSize), "$GROUPSIZE", px(layout.DiagramGroupSize),
		"$INAME", px(layout.InteriorNameSize), "$IROLE", px(layout.InteriorRoleSize), "$PARTSIZE", px(layout.PartLabelSize),
		"$VALUESIZE", px(layout.ValueSize), "$VNOTESIZE", px(layout.ValueNoteSize),
		"$FIGTOP", "98px", "$BAND", "150px", "$PANELTOP", "570px", "$CARDW", "360px", "$CARDROOM", "400px",
		"$FAMILIES", families,
	)
	return r.Replace(css)
}

const css = `:root { color-scheme: $SCHEME; }
html, body { margin: 0; height: 100%; }
body { font-family: $SANS; color: $TEXT; background: $CHROME; }
[hidden] { display: none !important; }
.sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.skip { position: absolute; left: 8px; top: -40px; background: $PAPER; color: $INK; padding: 6px 10px; z-index: 20; }
.skip:focus { top: 8px; }
a { color: $LINK; }
code, .mono, kbd { font-family: $MONO; }
:focus-visible { outline: 3px solid currentColor; outline-offset: 2px; }

/* The app: the stage over the bar of controls. */
#app { position: fixed; inset: 0; display: flex; flex-direction: column; }
#viewport { position: relative; flex: 1; overflow: hidden; }
#stage { position: absolute; left: 50%; top: 50%; width: 1280px; height: 720px;
  transform: translate(-50%, -50%) scale(var(--scale, 1)); background: $PAPER; }
.slide { position: absolute; inset: 0; overflow: hidden; background: $PAPER; }

/* A slide of blocks: the boxes of the layout, scaled to the stage. */
.page .fixed { position: absolute; left: 0; top: 0; width: $PAGEW; height: $PAGEH; overflow: hidden;
  transform: scale($PAGESCALE); transform-origin: 0 0; }
.page .flow { display: none; }
.box, .rect, .line, .fixed table { position: absolute; box-sizing: border-box; margin: 0; }
.box { display: flex; flex-direction: column; }
.box.middle { justify-content: center; }
.box.bottom { justify-content: flex-end; }
.box p { position: relative; margin: 0; overflow-wrap: anywhere; }
.box.nowrap p { white-space: pre; overflow-wrap: normal; }
.marker { position: absolute; top: 0; }
.marker.bullet { color: $ACCENT; }
/* Smaller inline code would move the baseline and make the line taller. */
.box p code, .fixed td code, .fixed th code { font-size: $CODESCALE; line-height: 0; }
.line { overflow: visible; }
.fixed table { border-collapse: collapse; table-layout: fixed; }
.fixed th, .fixed td { vertical-align: top; overflow-wrap: anywhere; border-bottom: 1px solid $RULE; }
.fixed th { background: $HEADFILL; border-bottom: 1.5px solid $ACCENT; text-align: left; }

/* The current action heads the picture. The explanation stays in its
   own band, below the geometry. Only steps with fields reserve a right
   margin, so an open node can take the full width. */
.scene { background: $STAGEFILL; }
.scene .head { position: absolute; left: 40px; right: 40px; top: 18px; margin: 0; }
.kicker { margin: 0 0 4px; font: 13px/1.2 $MONO; letter-spacing: .08em; color: $MUTED; }
.scene .head .kicker { float: left; color: $ACCENT; font-weight: 700; margin: 2px 12px 0 0; }
.scene h2 { margin: 0; font-size: 17px; line-height: 1.3; font-weight: 600; color: $MUTED; letter-spacing: .01em; }
.lead { margin: 0 0 4px; font-size: 18px; line-height: 1.35; font-weight: 600; color: $MUTED; }
.action { clear: both; margin: 4px 0 0; font-size: 29px; line-height: 1.16; color: $INK; }
.panel .lead { padding-left: 10px; border-left: 3px solid $ACCENT; }
.figure { position: absolute; left: 24px; right: 24px; top: $FIGTOP; bottom: $BAND; display: flex; flex-direction: column; min-height: 0; }
.scene.has-detail:not(.without-fields) .figure { right: $CARDROOM; }
.diagram { flex: 1; width: 100%; min-height: 0; display: block; }
.under { flex: none; display: flex; justify-content: flex-end; align-items: baseline; gap: 4px 16px; flex-wrap: wrap; padding: 2px 16px 0; pointer-events: none; }
.caption { margin: 0; font-size: 12.5px; line-height: 1.4; color: $MUTED; }
.scene .head .caption { position: absolute; right: 0; top: 2px; max-width: 46%; text-align: right; }
.scene .head h2 { padding-right: 48%; }
.legend { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 4px 14px; margin: 0; padding: 0; list-style: none;
  font-size: 12.5px; color: $MUTED; white-space: nowrap; }
/* An item of a family is named after it, and the family of a flow
   inside a node shares its name with the flowing text. */
.legend .flow { font-size: inherit; line-height: inherit; }
.legend svg { width: 26px; height: 10px; margin-right: 5px; vertical-align: middle; overflow: visible; }
.legend line { stroke-width: 2.4; }
.legend .diameter line { stroke-dasharray: 6 3; }
.legend .dns line, .legend .relation line { stroke-dasharray: 2 3; }
.legend .process rect { fill: $PROCFILL; stroke: $PROCLINE; stroke-width: 1.5; }

.panel { position: absolute; left: 40px; right: 40px; bottom: 0; height: $BAND; box-sizing: border-box; padding: 9px 0 8px;
  border-top: 1px solid $RULE; }
.where { float: right; margin: 2px 0 4px 16px; font: 14px/1.5 $MONO; color: $MUTED; }
.scene .num { display: none; }
.step p { margin: 0 0 3px; font-size: 20px; line-height: 1.36; }
.detail { position: absolute; right: -16px; top: calc($FIGTOP - $PANELTOP); width: $CARDW; max-height: calc($PANELTOP - $FIGTOP - 12px);
  display: flex; flex-direction: column; gap: 10px; }
.fields { padding: 10px 16px; border-top: 2px solid $ACCENT; background: $PAPER; }
.fields h4 { border-bottom: 1px solid $RULE; padding-bottom: 6px; margin: 0 0 8px; font-size: 16px; line-height: 1.3; color: $INK; }
.fields h4 .ends { white-space: nowrap; }
.fields dl { display: grid; grid-template-columns: minmax(0, 1fr); gap: 2px; margin: 0; }
.fields dt { font: 13.5px/1.4 $MONO; color: $MUTED; overflow-wrap: anywhere; }
.fields dd { margin: 0 0 6px; font-size: 18px; line-height: 1.4; font-weight: 600; color: $INK; overflow-wrap: anywhere; }
/* Paired request and response fields share one vertical measure. */
.detail:has(.fields:not([hidden]) ~ .fields:not([hidden])) { gap: 5px; }
.detail:has(.fields:not([hidden]) ~ .fields:not([hidden])) .fields { padding: 6px 12px; }
.detail:has(.fields:not([hidden]) ~ .fields:not([hidden])) h4 { padding-bottom: 4px; margin-bottom: 4px; }
.detail:has(.fields:not([hidden]) ~ .fields:not([hidden])) dl { gap: 0; }
.detail:has(.fields:not([hidden]) ~ .fields:not([hidden])) dd { margin-bottom: 2px; }
.fields dd:last-child { margin-bottom: 0; }
.more { position: absolute; right: 0; bottom: 16px; font: inherit; font-size: 14px; padding: 6px 12px; border-radius: 8px;
  border: 1px solid $ACCENT; background: $PAPER; color: $ACCENT; cursor: pointer; }
.more kbd { font-size: 12px; color: $MUTED; }
.scene.has-more .step { padding-right: 150px; }

/* Motion is in the order of cause and effect: the view moves, the signal
   travels, and only when it has arrived do its label, the work of the
   node and the card of its fields appear. */
.event.pending .pill, .event.pending text, .event.pending.process { opacity: 0; }
.event .pill, .event text { transition: opacity .25s ease; }
.scene.pending .detail { opacity: 0; transform: translateY(6px); }
.detail { transition: opacity .3s ease, transform .3s ease; }
.node.arrived rect { animation: arrive .5s ease; }
@keyframes arrive { 40% { stroke-width: 5; } }

/* The shapes of the diagrams. */
.group rect { fill: $CODEFILL; stroke: $GROUPLINE; stroke-width: 1.5; stroke-dasharray: 7 5; }
.group text { font-size: $GROUPSIZE; fill: $MUTED; }
.lifeline { stroke: $LIFELINE; stroke-width: 1.5; }
.node rect { fill: $NODEFILL; stroke: $NODELINE; stroke-width: 1.5; }
.node .name { font-size: $NODESIZE; font-weight: 700; text-anchor: middle; fill: $INK; }
.view-ladder .node .name { font-size: $LADDERNAME; }
.node .role { font-size: $ROLESIZE; text-anchor: middle; fill: $MUTED; }
.node[data-state=focus] rect { fill: $FOCUSFILL; stroke: $FOCUSLINE; stroke-width: 2.5; }
.node[data-state=dim] text, .event[data-state=done] text { fill: $DIM; }
.node[data-state=dim] rect { fill: $STAGEFILL; stroke: $GROUPLINE; }
/* A node that the inside of an open node covers in part is left out. */
.node[data-state=under], .world > .node.clipped { visibility: hidden; }
.heads .node rect { fill: $PAPER; }
.heads .band { fill: $STAGEFILL; }
.event.clipped .pill, .event.clipped text { visibility: hidden; }
.heads .node[data-state=focus] rect { fill: $FOCUSFILL; }
.event { transition: opacity .35s ease; }
.event[data-state=off] { opacity: 0; visibility: hidden; }
.event[data-state=done] line { stroke-width: 1.8; }
/* A relation lasts; it is not a message that a later step has passed. */
.event.relation[data-state=done] line { stroke-width: 2.2; }
.event line { stroke-width: 2.2; }
.event[data-state=active] line { stroke-width: 3.6; }
.event.diameter line { stroke-dasharray: 9 5; }
.event.dns line { stroke-dasharray: 2 5; stroke-linecap: round; }
.event.relation line { stroke-dasharray: 6 6; }
$FAMILIES.event .pill { fill: $STAGEFILL; opacity: .94; }
.event[data-state=active] .pill { fill: $PAPER; stroke: $RULE; }
.event .label { font-size: $LABELSIZE; text-anchor: middle; fill: $INK; }
.event[data-state=active] .label { font-weight: 700; }
.event .sub { font-size: $SUBSIZE; font-weight: 400; fill: $MUTED; text-anchor: middle; }
.event.process rect { fill: $PROCFILL; stroke: $PROCLINE; stroke-width: 1.3; }
.event.process[data-state=active] rect { stroke-width: 2.6; }
.traveller { fill: $FOCUSLINE; stroke: $PAPER; stroke-width: 1.75; stroke-linejoin: round; }

/* The inside of a node: a frame that grows out of the box of the node,
   its parts, a chip for each value, the flows between the parts. A value
   is the largest text of the frame. */
.interior[data-state=closed] { display: none; }
.interior .frame { fill: $PAPER; stroke: $FOCUSLINE; stroke-width: 2.5; }
.interior .inside, .interior .tether { transition: opacity .25s ease; }
.interior .tether { stroke: $INK; stroke-width: 2; stroke-dasharray: 5 5; }
.interior.opening .tether { opacity: 0; transition: none; }
.interior.opening .inside { opacity: 0; transition: none; }
.interior.emptying .inside { opacity: 0; transition-duration: .15s; }
.interior .name { font-size: $INAME; font-weight: 700; fill: $INK; }
.interior .role { font-size: $IROLE; fill: $MUTED; }
.part rect { fill: $STAGEFILL; stroke: $NODELINE; stroke-width: 1.5; }
.part text { font-size: $PARTSIZE; font-weight: 700; fill: $MUTED; }
.part.arrived rect { animation: arrive .5s ease; }
.event.value, .ghost { transform-box: fill-box; transform-origin: center; }
.event.value rect, .ghost rect { fill: $PAPER; stroke: $NODELINE; stroke-width: 1.5; }
.event.value[data-state=active] rect, .event.value[data-traced] rect { fill: $FOCUSFILL; stroke: $FOCUSLINE; stroke-width: 2.5; }
/* A value that a node holds is its state now, not a message passed. */
.event.value[data-state=done] { opacity: 1; }
.event.value .note, .ghost .note { font-size: $VNOTESIZE; text-anchor: middle; fill: $MUTED; }
.event.value .value, .ghost .value { font-size: $VALUESIZE; font-weight: 700; text-anchor: middle; fill: $INK; }
.event.pending.value, .event.veiled, .event.unsent { opacity: 0; }
.event.popped { animation: pop .42s ease-out; }
@keyframes pop { 0% { transform: scale(.7); opacity: 0; } 60% { transform: scale(1.06); opacity: 1; } 100% { transform: scale(1); } }
.ghost.struck { opacity: 0; transition: opacity .42s ease .12s; }
.ghost.struck .value { text-decoration: line-through; }
.event.flow line { stroke-width: 3; }
.event.flow[data-state=active] line { stroke-width: 4; }

/* The bar of controls. */
#bar { display: flex; align-items: center; gap: 8px; padding: 8px 12px; background: $CHROME; color: $ONCHROME; flex: none;
  font-size: 14px; min-height: 40px; flex-wrap: wrap; }
#bar button, #bar select, #bar a { font: inherit; color: $ONCHROME; background: $CHROME; border: 1px solid color-mix(in srgb, $ONCHROME 45%, $CHROME); border-radius: 6px;
  padding: 6px 10px; cursor: pointer; text-decoration: none; }
#bar select { max-width: 34ch; }
#bar button[aria-pressed=true] { background: $FOCUSFILL; color: $INK; border-color: $FOCUSFILL; }
#bar .spacer { flex: 1; }
#steps { display: flex; gap: 4px; margin: 0; padding: 0; list-style: none; flex-wrap: wrap; }
#steps button { min-width: 30px; padding: 5px 8px; }
#steps button[aria-current=step] { background: $ONCHROME; color: $CHROME; }

/* The drawer with the longer explanation of a scene. */
#drawer { position: fixed; top: 0; right: 0; bottom: 0; width: min(620px, 94vw); background: $PAPER; z-index: 10;
  border-left: 1px solid $RULE; display: flex; flex-direction: column; }
.drawer-head { display: flex; align-items: flex-start; gap: 12px; padding: 18px 22px 10px; border-bottom: 1px solid $RULE; }
.drawer-head h2 { flex: 1; margin: 0; font-size: 20px; line-height: 1.35; color: $INK; }
#drawer-close { font-size: 24px; line-height: 1; border: 0; background: none; cursor: pointer; color: $MUTED; padding: 0 4px; }
#drawer-body { overflow: auto; padding: 8px 22px 28px; }

/* Flowing text: the drawer, the reading view, a narrow screen. */
.flow, #drawer-body, #reading { font-size: 16.5px; line-height: 1.65; }
.flow p, #drawer-body p, #reading p { margin: .5em 0; }
.flow ul, .flow ol, #drawer-body ul, #drawer-body ol, #reading ul, #reading ol { padding-left: 1.5em; margin: .5em 0; }
.flow .table, #drawer-body .table, #reading .table { overflow-x: auto; margin: .8em 0; }
.flow table, #drawer-body table, #reading table { border-collapse: collapse; width: 100%; font-size: 15px; line-height: 1.5; }
.flow th, .flow td, #drawer-body th, #drawer-body td, #reading th, #reading td { border-bottom: 1px solid $RULE; padding: 5px 8px; vertical-align: top; text-align: left; overflow-wrap: anywhere; }
.flow th, #drawer-body th, #reading th { background: $HEADFILL; border-bottom: 1.5px solid $ACCENT; }
.flow pre, #drawer-body pre, #reading pre { background: $CODEFILL; border: 1px solid $CODELINE; border-radius: 6px; padding: 10px 12px;
  overflow-x: auto; font-size: 14px; line-height: 1.5; }
.flow code, #drawer-body code, #reading code { font-size: .92em; }
.flow blockquote, #drawer-body blockquote, #reading blockquote { margin: .8em 0; padding: 2px 0 2px 14px; border-left: 4px solid $ACCENT; color: $MUTED; font-size: 15px; }
.ladder svg, .shapes { width: 100%; height: auto; }

/* The reading view, which is also what is printed. */
#reading { background: $PAPER; color: $TEXT; max-width: 960px; margin: 0 auto; padding: 24px 28px 60px; box-sizing: border-box; min-height: 100%; }
body.reading { background: $PAPER; overflow: auto; }
body.reading #app { display: none !important; }
.reading-head { display: flex; align-items: baseline; gap: 16px; border-bottom: 2px solid $ACCENT; margin-bottom: 18px; }
.reading-head h1 { flex: 1; font-size: 28px; margin: 8px 0; color: $INK; }
.reading-head button { font: inherit; padding: 6px 12px; }
.read { padding: 18px 0 10px; border-bottom: 1px solid $RULE; }
.read h2 { margin: 0 0 6px; font-size: 26px; line-height: 1.3; color: $INK; }
.read h3.details { font-size: 18px; margin: 1.2em 0 .2em; color: $ACCENT; }
.checkpoint { margin: 14px 0 6px; break-inside: avoid; }
.checkpoint svg { width: 100%; height: auto; max-height: 70vh; }
.checkpoint figcaption { font-size: 12.5px; color: $MUTED; }
.read-steps { padding-left: 1.6em; }
.read-steps li p { margin: .2em 0 .6em; }
.read .fields { margin: 8px 0; break-inside: avoid; }

/* A narrow screen: the slides flow, nothing is scaled down. */
body.narrow #app { position: static; display: block; }
body.narrow { background: $PAPER; }
body.narrow #viewport { overflow: visible; }
body.narrow #stage { position: static; transform: none; width: auto; height: auto; }
body.narrow .slide { position: static; }
body.narrow .page .fixed { display: none; }
body.narrow .page .flow { display: block; padding: 16px; }
body.narrow .flow h2 { font-size: 24px; line-height: 1.3; margin: 0 0 8px; }
body.narrow .scene { display: block; padding: 16px; background: $PAPER; }
body.narrow .scene .head, body.narrow .figure, body.narrow .panel, body.narrow .detail, body.narrow .under, body.narrow .more { position: static; }
body.narrow .scene h2 { color: $INK; }
body.narrow .scene .head .caption { position: static; max-width: none; text-align: left; }
body.narrow .scene .head h2 { padding-right: 0; }
body.narrow .lead { font-size: 17px; font-weight: 400; color: $MUTED; }
body.narrow .figure { display: block; }
body.narrow .where { float: none; margin: 6px 0; }
body.narrow .scene .head .kicker { float: none; margin: 0 0 4px; }
body.narrow .detail { width: auto; max-height: none; overflow: visible; }
body.narrow .panel { height: auto; border-top: 0; padding: 0; }
body.narrow .scene.has-more .step { padding-right: 0; }
body.narrow .step p { font-size: 17px; }
body.narrow .more { margin-top: 10px; }
body.narrow .scene h2 { font-size: 16px; }
body.narrow .action { font-size: 24px; margin: 6px 0 12px; }
body.narrow .diagram { height: auto; aspect-ratio: var(--aspect, 1.6); }
body.narrow .under { flex-direction: column; }
body.narrow .legend { justify-content: flex-start; }
body.narrow .panel { display: block; margin-top: 14px; }
body.narrow .detail { margin-top: 10px; }
body.narrow #bar { position: relative; }
body.narrow #bar select { max-width: 100%; flex: 1 1 100%; order: -1; }

/* Keep the active exchange above the fold on a landscape phone. Details
   and the reading controls remain in document order below the picture. */
body.landscape .scene { padding: 8px 16px; }
body.landscape .scene .head .kicker { float: left; margin: 1px 8px 0 0; }
body.landscape .head h2 { font-size: 14px; }
body.landscape .action { font-size: 21px; margin: 3px 0; }
body.landscape .figure svg.diagram { max-height: 64svh; }
body.landscape .head .caption { font-size: 12px; margin-bottom: 3px; }

/* Less motion: every change shows at once. */
html.still *, html.still *::before, html.still *::after { transition: none !important; animation: none !important; }

/* The check mode (?check) shows every slide at its own size. */
body.check #app { position: static; display: block; }
body.check #viewport { overflow: visible; }
body.check #stage { position: static; transform: none; background: none; height: auto; }
body.check .slide { position: relative; height: 720px; margin-bottom: 8px; }
body.check .page { display: block; }
body.check #bar { display: none; }
#check { white-space: pre-wrap; background: $PAPER; padding: 8px; }

@page { margin: 12mm; }
@media print {
  html, body { height: auto; background: $PAPER; }
  #app, #check { display: none !important; }
  #reading { display: block !important; max-width: none; padding: 0; }
  .reading-head button { display: none; }
  .read { break-inside: auto; }
  a { color: inherit; }
  * { print-color-adjust: exact; -webkit-print-color-adjust: exact; }
}
`
