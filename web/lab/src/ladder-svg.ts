// Draws a Ladder as SVG, and the details of one arrow for the side panel.

import type { Message, ShortMessage, TraceOverlay } from "./api.ts";
import { clock, el } from "./dom.ts";
import { columnLabel, inferredLink, type Arrow, type Ladder } from "./ladder.ts";
import { badgeText, copyMarks, describeCopy, marksAnything, type CopyMark } from "./trace-overlay.ts";

const svgNs = "http://www.w3.org/2000/svg";

const timeWidth = 80;
const columnWidth = 180;
const headerHeight = 44;
const rowHeight = 28;
// A row with the badges of the trace files under its arrow.
const markedRowHeight = 44;
// Where the arrow of a row runs, from the top of the row.
const wireOffset = 20;
const badgeHeight = 15;
// Average width of a label character at 12px, to cut labels that would
// run past the arrow.
const charWidth = 6.6;

// The key of an arrow that survives a redraw: the id of its first copy.
export const arrowKey = (arrow: Arrow): number => arrow.messages[0]?.id ?? -1;

// With an overlay that holds a file, each copy gets a badge under its
// end of the arrow; without one, the ladder is drawn from the copies
// alone, as it always is.
export function renderLadder(
  ladder: Ladder,
  selectedKey: number | null,
  onSelect: (arrow: Arrow) => void,
  overlay: TraceOverlay | null = null,
): SVGSVGElement {
  const marked = marksAnything(overlay) ? overlay : null;
  const rowStep = marked ? markedRowHeight : rowHeight;
  const width = timeWidth + columnWidth * ladder.columns.length;
  const height = headerHeight + rowStep * ladder.arrows.length + 12;
  const x = new Map(ladder.columns.map((c, i) => [c.host, timeWidth + columnWidth * (i + 0.5)]));
  const start = Date.parse(ladder.arrows[0]?.messages[0]?.time ?? "");

  const svg = svgElement("svg", { width, height, viewBox: `0 0 ${width} ${height}`, role: "img" });
  svg.append(svgElement("title", {}, "Ladder diagram"), markers());

  for (const column of ladder.columns) {
    const cx = x.get(column.host) ?? 0;
    svg.append(
      svgElement("text", { x: cx, y: 16, "text-anchor": "middle", class: "column-name" }, columnLabel(column)),
      svgElement("text", { x: cx, y: 32, "text-anchor": "middle", class: "column-host" }, column.host),
      svgElement("line", { x1: cx, y1: headerHeight - 6, x2: cx, y2: height - 4, class: "lifeline" }),
    );
  }

  const groups: SVGGElement[] = [];
  ladder.arrows.forEach((arrow, row) => {
    const top = headerHeight + rowStep * row;
    const y = top + wireOffset;
    const x1 = x.get(arrow.from) ?? 0;
    const x2 = x.get(arrow.to) ?? 0;
    const elapsed = (Date.parse(arrow.messages[0]?.time ?? "") - start) / 1000;

    const marks = marked ? copyMarks(arrow, marked) : [];
    const said = marks.map((m) => `${columnLabel({ host: "", node: m.copy.node || undefined })}: ${badgeText(m) ?? "not read"}`);
    const group = svgElement("g", {
      class: `arrow ${arrow.protocol}`,
      tabindex: 0,
      role: "button",
      "aria-pressed": String(arrowKey(arrow) === selectedKey),
      "aria-label": `${arrow.summary}, ${arrow.from} to ${arrow.to}${said.length > 0 ? `, trace files: ${said.join(", ")}` : ""}`,
    });
    group.append(
      svgElement("rect", { x: 0, y: top, width, height: rowStep, class: "band" }),
      svgElement("title", {}, `${arrow.summary}\n${arrow.messages[0]?.src} -> ${arrow.messages[0]?.dst}`),
      svgElement("text", { x: 4, y, class: "time" }, Number.isNaN(elapsed) ? "" : `+${elapsed.toFixed(3)}s`),
      ...wire(arrow, x1, x2, y),
      ...badges(marks, x1, x2, y + 5),
    );
    const select = () => {
      for (const g of groups) g.setAttribute("aria-pressed", String(g === group));
      onSelect(arrow);
    };
    group.addEventListener("click", select);
    group.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        select();
      }
    });
    groups.push(group);
    svg.append(group);
  });
  return svg;
}

function wire(arrow: Arrow, x1: number, x2: number, y: number): SVGElement[] {
  const marker = `url(#head-${arrow.protocol})`;
  if (x1 === x2) {
    // A node sending to its own host: a small loop to the right.
    const d = `M ${x1} ${y - 8} h 36 v 10 h -32`;
    return [
      svgElement("path", { d, class: "hit" }),
      svgElement("path", { d, class: "wire", "marker-end": marker }),
      svgElement("text", { x: x1 + 42, y: y - 1, class: "label" }, arrow.summary),
    ];
  }
  // Stop short of the lifeline so that the arrowhead touches it.
  const end = x2 + (x2 > x1 ? -2 : 2);
  const span = Math.abs(x2 - x1) - 8;
  return [
    svgElement("line", { x1, y1: y, x2: end, y2: y, class: "hit" }),
    svgElement("line", { x1, y1: y, x2: end, y2: y, class: "wire", "marker-end": marker }),
    svgElement("text", { x: (x1 + x2) / 2, y: y - 5, "text-anchor": "middle", class: "label" }, fit(arrow.summary, span)),
  ];
}

// The badges of the copies of an arrow, each under the end of the
// arrow where its node stands, inside the arrow; both to the left of the
// lifeline for an arrow that turns back to its own column.
function badges(marks: CopyMark[], x1: number, x2: number, top: number): SVGElement[] {
  const out: SVGElement[] = [];
  let loopRight = x1 - 6;
  for (const mark of marks) {
    const text = badgeText(mark);
    if (text === null) continue;
    const w = text.length * charWidth + 10;
    let left: number;
    if (x1 === x2) {
      left = loopRight - w;
      loopRight = left - 4;
    } else if (mark.end === "from") {
      left = x2 > x1 ? x1 + 6 : x1 - 6 - w;
    } else {
      left = x2 > x1 ? x2 - 12 - w : x2 + 12;
    }
    const kind = mark.trace?.recorded.length ? "recorded" : "none";
    const g = svgElement("g", { class: `badge ${kind}` });
    g.append(
      svgElement("rect", { x: left, y: top, width: w, height: badgeHeight, rx: 3 }),
      svgElement("text", { x: left + w / 2, y: top + badgeHeight - 4, "text-anchor": "middle" }, text),
    );
    out.push(g);
  }
  return out;
}

function fit(label: string, width: number): string {
  const max = Math.max(4, Math.floor(width / charWidth));
  return label.length <= max ? label : `${label.slice(0, max - 1)}…`;
}

function markers(): SVGDefsElement {
  const defs = svgElement("defs", {});
  for (const protocol of ["sip", "diameter"]) {
    const marker = svgElement("marker", {
      id: `head-${protocol}`,
      class: protocol,
      viewBox: "0 0 10 10",
      refX: 10,
      refY: 5,
      markerWidth: 8,
      markerHeight: 8,
      orient: "auto",
    });
    marker.append(svgElement("path", { d: "M 0 0 L 10 5 L 0 10 z" }));
    defs.append(marker);
  }
  return defs;
}

function svgElement<K extends keyof SVGElementTagNameMap>(
  tag: K,
  attributes: Record<string, string | number>,
  text?: string,
): SVGElementTagNameMap[K] {
  const element = document.createElementNS(svgNs, tag);
  for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, String(value));
  if (text !== undefined) element.textContent = text;
  return element;
}

// The side panel for one arrow: where it went, who reported it, what
// the trace files hold of each copy when they are overlaid, its spec
// references and its payload.
export function renderDetail(arrow: Arrow, ladder: Ladder, overlay: TraceOverlay | null = null): Node[] {
  const first = arrow.messages[0] as Message;
  const label = (host: string) => {
    const column = ladder.columns.find((c) => c.host === host);
    return column ? `${columnLabel(column)} ` : "";
  };
  const link = inferredLink(first);
  const refs = first.refs.map((ref) =>
    el("li", {}, `${ref.spec} ${ref.clause}${ref.title ? `, ${ref.title}` : ""}`),
  );
  return [
    el("h3", {}, arrow.summary),
    el(
      "dl",
      {},
      el("dt", {}, "Time (UTC)"),
      el("dd", {}, clock(first.time)),
      el("dt", {}, "Protocol"),
      el("dd", {}, `${first.protocol === "sip" ? "SIP" : "Diameter"} over ${first.transport.toUpperCase()}`),
      el("dt", {}, "From"),
      el("dd", {}, `${label(arrow.from)}${first.src}`),
      el("dt", {}, "To"),
      el("dd", {}, `${label(arrow.to)}${first.dst}`),
      el("dt", {}, "Reported by"),
      el("dd", {}, arrow.messages.map((m) => `${m.node} (${m.direction})`).join(", ")),
      ...(first.correlation_id && first.protocol === "diameter"
        ? [el("dt", {}, "Session-Id"), el("dd", {}, first.correlation_id)]
        : []),
      ...(link === null ? [] : [el("dt", {}, "Link to this ladder"), el("dd", {}, link)]),
    ),
    ...(marksAnything(overlay) ? renderTraceFiles(arrow, overlay) : []),
    el("h4", {}, "Spec references"),
    refs.length > 0 ? el("ul", {}, ...refs) : el("p", { className: "note" }, "None given."),
    ...(first.sms === null ? [] : renderShortMessage(first.sms)),
    el("h4", {}, "Payload"),
    el("pre", {}, readablePayload(first)),
  ];
}

// Of each copy of the arrow, the trace files that hold it, or that none
// does.
function renderTraceFiles(arrow: Arrow, overlay: TraceOverlay): Node[] {
  return [
    el("h4", {}, "Trace files"),
    el(
      "dl",
      { className: "trace-files" },
      ...copyMarks(arrow, overlay).flatMap((mark) => {
        const { who, lines } = describeCopy(mark, overlay);
        return [el("dt", {}, who), ...lines.map((line) => el("dd", {}, line))];
      }),
    ),
  ];
}

// The body of SMS over IP, which the payload shows only as raw octets:
// the RP message, the TPDU inside it, and the text (TS 24.341).
function renderShortMessage(sms: ShortMessage): Node[] {
  return [
    el("h4", {}, "Short message"),
    el(
      "dl",
      {},
      ...sms.fields.flatMap((f) => [el("dt", {}, f.name), el("dd", {}, f.value)]),
      ...(sms.text === "" ? [] : [el("dt", {}, "Text"), el("dd", {}, sms.text)]),
    ),
    ...(sms.error === "" ? [] : [el("p", { className: "note error" }, `Could not decode the rest: ${sms.error}`)]),
    el("h4", {}, "Body (hex)"),
    el("pre", {}, sms.hex),
  ];
}

// The server sends Diameter as one line of JSON; indent it for reading.
function readablePayload(m: Message): string {
  if (m.protocol !== "diameter") return m.payload;
  try {
    return JSON.stringify(JSON.parse(m.payload), null, 2);
  } catch {
    return m.payload;
  }
}
