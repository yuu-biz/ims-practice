// The IMS Lab. It shows what the Lab server derived from the
// HEP copies that the nodes send: the calls, the registrations and the
// subscriptions the HSS holds, and for a selected call or registration
// a ladder diagram of its SIP and Cx messages with each message's
// payload and spec
// references. When the reader asks, it marks on the ladder the copies
// that a trace file of the TCE holds. Through the server it also drives
// the UE simulators, the procedures that the EPC stub starts on its own,
// and the faults of the fault agent.

import "./style.css";
import {
  fetchCallMessages,
  fetchCalls,
  fetchRegistrations,
  fetchSubscribers,
  fetchTraceOverlay,
  HttpError,
  ladderCallIds,
  parseMessage,
  traceOverlayAvailable,
  type Call,
  type Message,
  type Registration,
  type Subscriber,
  type TraceOverlay,
} from "./api.ts";
import { byId, clock, el, fillTable, type Child } from "./dom.ts";
import { mountEPCPanel } from "./epc-panel.ts";
import { mountFaultPanel } from "./fault-panel.ts";
import { buildLadder, type Ladder } from "./ladder.ts";
import { arrowKey, renderDetail, renderLadder } from "./ladder-svg.ts";
import { ladderText } from "./ladder-text.ts";
import { marksAnything, overlayNotes, Reads, unmatchedLines } from "./trace-overlay.ts";
import { mountUEPanel } from "./ue-cards.ts";

const view = {
  // The calls last loaded.
  calls: [] as Call[],
  // The Call-ID of the call or the registration whose ladder is drawn,
  // and the Call-IDs of all the dialogs of that call.
  selectedCallId: null as string | null,
  selectedLegs: [] as string[],
  callMessages: [] as Message[],
  // The ladder now drawn, which the Copy as text button writes out.
  ladder: { columns: [], arrows: [] } as Ladder,
  selectedArrow: null as number | null,
  // The trace files over the ladder: off for each ladder until the
  // reader switches them on, and read again only when the reader asks.
  traceOn: false,
  overlay: null as TraceOverlay | null,
  // The HSS subscriptions last loaded, which give the UE panel the tel
  // URI to call.
  subscribers: [] as Subscriber[],
};

const callsTable = byId<HTMLTableElement>("calls");
const ladderBox = byId<HTMLDivElement>("ladder");
const detailBox = byId<HTMLElement>("detail");
const copyButton = byId<HTMLButtonElement>("ladder-copy");
const copyNote = byId<HTMLSpanElement>("ladder-copy-note");
const ladderTextBox = byId<HTMLPreElement>("ladder-text");
const traceControl = byId<HTMLSpanElement>("ladder-trace-control");
const traceBox = byId<HTMLInputElement>("ladder-trace");
const traceRefresh = byId<HTMLButtonElement>("ladder-trace-refresh");
const traceNote = byId<HTMLDivElement>("ladder-trace-note");
// The reads of the trace files. Switching the overlay, or another
// ladder, makes the reads that are under way stale.
const traceReads = new Reads();
const registrationsTable = byId<HTMLTableElement>("registrations");
const subscribersTable = byId<HTMLTableElement>("subscribers");

function showNote(id: string, text: string | null, isError = true): void {
  const note = byId<HTMLParagraphElement>(id);
  note.hidden = text === null;
  note.textContent = text ?? "";
  note.classList.toggle("error", isError);
}

function describe(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

async function refreshCalls(): Promise<void> {
  try {
    const calls = await fetchCalls();
    view.calls = calls;
    showNote("calls-note", null);
    fillTable(callsTable, calls.map(callRow), "No calls captured yet.");
    // A call through an application server gets its next dialog while
    // its ladder is open.
    const selected = view.selectedCallId;
    if (selected !== null && ladderCallIds(calls, selected).join(" ") !== view.selectedLegs.join(" ")) {
      void selectCall(selected);
    }
  } catch (error) {
    showNote("calls-note", `Could not load the calls: ${describe(error)}`);
  }
}

// A button that draws the ladder of callId.
function ladderButton(label: string, callId: string): HTMLButtonElement {
  const select = el("button", { type: "button", className: "link", textContent: label });
  select.dataset["callId"] = callId;
  select.setAttribute("aria-current", String(callId === view.selectedCallId));
  select.addEventListener("click", () => void selectCall(callId));
  return select;
}

function callRow(call: Call): (string | Node)[] {
  return [
    ladderButton(call.call_id, call.call_id),
    String(call.legs.length),
    call.from,
    call.to,
    call.state,
    call.status === null ? "" : String(call.status),
    clock(call.started),
    call.ended === null ? "" : clock(call.ended),
    String(call.messages),
  ];
}

// selectCall draws the ladder of the call that dialogCallId is one
// dialog of, such as the dialog that a UE card knows, or of the
// registration with that Call-ID.
async function selectCall(dialogCallId: string): Promise<void> {
  const legs = ladderCallIds(view.calls, dialogCallId);
  const callId = legs[0] ?? dialogCallId;
  if (view.selectedCallId !== callId) {
    view.selectedArrow = null;
    setTrace(false);
  }
  traceBox.disabled = false;
  copyNote.textContent = "";
  ladderTextBox.hidden = true;
  view.selectedCallId = callId;
  view.selectedLegs = legs;
  for (const button of document.querySelectorAll<HTMLButtonElement>("button[data-call-id]")) {
    button.setAttribute("aria-current", String(button.dataset["callId"] === callId));
  }
  byId("ladder-call").textContent = legs.length > 1 ? `${callId} and ${legs.length - 1} more dialogs` : callId;
  let messages: Message[];
  try {
    messages = await fetchCallMessages(legs);
  } catch (error) {
    if (view.selectedCallId !== callId) return;
    view.callMessages = [];
    view.ladder = { columns: [], arrows: [] };
    copyButton.disabled = true;
    showNote("ladder-note", `Could not load the messages of ${callId}: ${describe(error)}`);
    ladderBox.replaceChildren();
    detailBox.hidden = true;
    return;
  }
  // A later selection wins over a slow answer for an earlier one.
  if (view.selectedCallId !== callId) return;
  view.callMessages = messages;
  drawLadder();
}

// The ladder as the monospace text of the guides' ladder diagrams. The
// clipboard needs a secure context, which the Lab has on localhost but
// not over plain HTTP from another machine; there the page shows the
// text instead, for the reader to select and copy.
async function copyLadderAsText(): Promise<void> {
  const text = ladderText(view.ladder);
  try {
    await navigator.clipboard.writeText(text);
    ladderTextBox.hidden = true;
    copyNote.textContent = "The ladder is on the clipboard as text.";
  } catch {
    ladderTextBox.textContent = text;
    ladderTextBox.hidden = false;
    copyNote.textContent = "This browser gave the page no clipboard. Select the text below and copy it.";
  }
}

function drawLadder(): void {
  if (view.selectedCallId === null) return;
  const ladder = buildLadder(view.callMessages);
  view.ladder = ladder;
  copyButton.disabled = ladder.arrows.length === 0;
  // The ladder of a call that goes on grows; the text shown for copying
  // grows with it.
  if (!ladderTextBox.hidden) ladderTextBox.textContent = ladderText(ladder);
  const overlay = view.traceOn ? view.overlay : null;
  const legend = el(
    "p",
    { className: "legend" },
    el("span", { className: "sip" }, "SIP"),
    el("span", { className: "diameter" }, "Diameter (Cx)"),
    ...(marksAnything(overlay)
      ? [
          el("span", {}, el("span", { className: "badge-key recorded" }, "Gm"), " in a trace file, on that interface"),
          el("span", {}, el("span", { className: "badge-key none" }, "no file"), " in none"),
        ]
      : []),
  );
  ladderBox.replaceChildren(
    legend,
    renderLadder(
      ladder,
      view.selectedArrow,
      (arrow) => {
        view.selectedArrow = arrowKey(arrow);
        detailBox.replaceChildren(...renderDetail(arrow, ladder, overlay));
        detailBox.hidden = false;
      },
      overlay,
    ),
  );
  const selected = ladder.arrows.find((a) => arrowKey(a) === view.selectedArrow);
  detailBox.hidden = selected === undefined;
  if (selected) detailBox.replaceChildren(...renderDetail(selected, ladder, overlay));
  showTraceNotes(ladder, overlay);
  showNote(
    "ladder-note",
    `${ladder.arrows.length} messages. Select an arrow to see its payload and spec references.`,
    false,
  );
}

// setTrace switches the overlay of the trace files on or off for the
// ladder now drawn. Off, the ladder is the one of the copies alone.
function setTrace(on: boolean): void {
  traceReads.cancel();
  view.traceOn = on;
  view.overlay = null;
  traceBox.checked = on;
  traceRefresh.hidden = !on;
  traceNote.hidden = true;
  traceNote.replaceChildren();
}

// readTraceFiles asks the server which copies of the ladder a trace
// file holds. The server reads the files from the TCE for each request
// and keeps none of them, so the page asks when the reader switches the
// overlay on and when the reader asks again, and at no other time.
// Only the answer of the latest read is drawn, and the reader can ask
// again once it has come: an earlier read may answer after a later one.
async function readTraceFiles(): Promise<void> {
  if (view.selectedCallId === null || !view.traceOn) return;
  const read = traceReads.begin();
  traceRefresh.disabled = true;
  traceNote.hidden = false;
  traceNote.replaceChildren(el("p", { className: "note" }, "Reading the trace files of the TCE..."));
  try {
    const overlay = await fetchTraceOverlay(view.selectedLegs);
    if (!traceReads.latest(read)) return;
    view.overlay = overlay;
    drawLadder();
  } catch (error) {
    if (!traceReads.latest(read)) return;
    view.overlay = null;
    drawLadder();
    traceNote.hidden = false;
    traceNote.replaceChildren(el("p", { className: "note error" }, `Could not read the trace files: ${describe(error)}`));
  } finally {
    if (traceReads.latest(read)) traceRefresh.disabled = false;
  }
}

// The notes under the ladder of what the trace files cover, and the
// messages of the files that no copy on the ladder is.
function showTraceNotes(ladder: Ladder, overlay: TraceOverlay | null): void {
  if (overlay === null) {
    if (!view.traceOn) traceNote.hidden = true;
    return;
  }
  const unmatched = unmatchedLines(overlay);
  traceNote.hidden = false;
  traceNote.replaceChildren(
    ...overlayNotes(overlay, ladder).map((text, i) =>
      el("p", { className: i > 0 && text === overlay.incomplete ? "note error" : "note" }, text),
    ),
    ...(unmatched.length === 0
      ? []
      : [
          el(
            "p",
            { className: "note" },
            `${unmatched.length === 1 ? "1 message" : `${unmatched.length} messages`} of the files ${unmatched.length === 1 ? "is" : "are"} no copy on this ladder:`,
          ),
          el("ul", { className: "unmatched" }, ...unmatched.map((line) => el("li", {}, line))),
        ]),
  );
}

async function refreshRegistrations(): Promise<void> {
  try {
    const registrations = await fetchRegistrations();
    showNote("registrations-note", null);
    fillTable(registrationsTable, registrations.map(registrationRow), "No registrations captured yet.");
  } catch (error) {
    showNote("registrations-note", `Could not load the registrations: ${describe(error)}`);
  }
}

// The IMPU draws the ladder of the registration, when the server saw its
// REGISTER.
function registrationRow(r: Registration): (string | Node)[] {
  const impu = r.call_id === "" ? r.impu : ladderButton(r.impu, r.call_id);
  return [impu, r.impi, r.contact, clock(r.expires), r.state, r.scscf];
}

async function refreshSubscribers(): Promise<void> {
  try {
    const subscribers = await fetchSubscribers();
    showNote("subscribers-note", null);
    view.subscribers = subscribers;
    renderUEPanel();
    fillTable(subscribersTable, subscribers.map(subscriberRow), "The HSS has no subscribers.");
  } catch (error) {
    fillTable(subscribersTable, [], "Not available.");
    showNote(
      "subscribers-note",
      error instanceof HttpError && error.status === 503
        ? "The subscriber list is not configured. Set lab.hss_provisioning in the Lab config to list what the HSS holds."
        : `Could not load the subscribers: ${describe(error)}`,
    );
  }
}

// One row per subscription, as the HSS holds it now. The Lab changes
// none of them: an operator provisions a subscription, and the page
// shows what that did.
function subscriberRow(s: Subscriber): (string | Node)[] {
  return [s.private_identity, identities(s), s.test_user ? "yes" : "no", profileCell(s), toneCell(s)];
}

// The public identities of a subscription, the barred ones marked. The
// S-CSCF lets a barred identity register and keeps it out of every
// other IMS communication (TS 29.228 B.2.1).
function identities(s: Subscriber): HTMLElement {
  const lines: Child[] = [];
  for (const id of s.public_identities) {
    if (lines.length > 0) lines.push("\n");
    lines.push(id);
    if (s.barred_identities.includes(id)) lines.push(el("span", { className: "muted", textContent: " (barred)" }));
  }
  return el("div", {}, ...lines);
}

// The service profile decides which filter criteria the S-CSCF gets for
// the user, and so which application server each of the user's requests
// reaches. The cell shows the name the subscription carries, and for one
// that carries none the profile that the settings of the HSS give it.
function profileCell(s: Subscriber): string | Node {
  if (s.service_profile !== "") return s.service_profile;
  return el("span", { className: "muted", textContent: `from the settings: ${s.effective_service_profile}` });
}

// The customized alerting tone of a subscriber: what its callers hear
// while it rings (TS 24.182). A tone that is provisioned and off leaves
// them their own ringing tone.
function toneCell(s: Subscriber): string {
  const tone = s.customized_alerting_tone;
  if (tone === null) return "none";
  return tone.active ? tone.tone : `${tone.tone} (off)`;
}

// A Cx copy that arrived before the server could link it comes without a
// call_id; the next reload of the ladder has it.
function onMessage(m: Message): void {
  if (m.call_id === "" || !view.selectedLegs.includes(m.call_id)) return;
  if (view.callMessages.some((seen) => seen.id === m.id)) return;
  view.callMessages = [...view.callMessages, m];
  drawLadder();
}

// The server pushes every captured message and a "state" event whenever
// the calls or registrations change. EventSource reconnects by itself;
// after a gap the page reloads everything, since events sent during the
// gap are lost.
function listen(): void {
  const live = byId("live");
  const setLive = (state: "live" | "down", text: string) => {
    live.dataset["state"] = state;
    live.textContent = text;
  };
  let missedEvents = false;
  const events = new EventSource("/api/events");
  events.addEventListener("open", () => {
    setLive("live", "live");
    if (!missedEvents) return;
    missedEvents = false;
    void refreshCalls();
    void refreshRegistrations();
    if (view.selectedCallId !== null) void selectCall(view.selectedCallId);
  });
  events.addEventListener("error", () => {
    missedEvents = true;
    setLive("down", "disconnected, retrying");
  });
  events.addEventListener("state", () => {
    void refreshCalls();
    void refreshRegistrations();
  });
  events.addEventListener("message", (event) => {
    let m: Message;
    try {
      m = parseMessage(JSON.parse(event.data as string));
    } catch (error) {
      console.warn("ignoring a malformed message event", error);
      return;
    }
    onMessage(m);
  });
}

copyButton.addEventListener("click", () => void copyLadderAsText());
traceBox.addEventListener("change", () => {
  setTrace(traceBox.checked);
  if (traceBox.checked) void readTraceFiles();
  else drawLadder();
});
traceRefresh.addEventListener("click", () => void readTraceFiles());
// The switch is there only when the server has a TCE to read.
void traceOverlayAvailable().then(
  (available) => {
    traceControl.hidden = !available;
  },
  () => {
    traceControl.hidden = true;
  },
);

const renderUEPanel = mountUEPanel(byId("ues"), byId("ues-note"), {
  subscribers: () => view.subscribers,
  selectCall: (callId) => void selectCall(callId),
});
mountEPCPanel(byId("epc-ues"), byId("epc-note"));
mountFaultPanel(byId("fault-form"), byId("faults"), byId("faults-note"));
void refreshCalls();
void refreshRegistrations();
void refreshSubscribers();
listen();
