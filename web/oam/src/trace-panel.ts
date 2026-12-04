// The trace panel: the trace jobs of the OAM, each of which traces one
// subscriber (TS 28.622 4.3.30). Making a job activates its Trace
// Session on every S-CSCF and P-CSCF; the nodes send what they record to
// the TCE in files, which the OAM reads from the TCE when the operator
// opens the job.

import {
  createTraceJob,
  deactivateTraceJob,
  deleteTraceJob,
  fetchTraceFile,
  fetchTraceFiles,
  fetchTraceJobs,
  fetchTraceMessages,
  HttpError,
  resendTraceJob,
  traceDepths,
  traceInterfaces,
  traceRoleInterfaces,
  type Endpoint,
  type TraceDepth,
  type TracedRole,
  type TraceFile,
  type TraceJob,
  type TraceMessage,
} from "./api.ts";
import { confirmAction, describe, el, fillSelect, fillTable, showNote, type Child } from "./dom.ts";
import {
  canRemoveTraceJob,
  describeTraceJobState,
  describeTraceJobTimes,
  describeTraceRecording,
  firstListed,
  formatTime,
  maxListed,
  newTraceJobConfirmation,
  removeTraceJobConfirmation,
  traceActionConfirmation,
  traceFileRow,
  traceMessageRow,
  traceNodeLines,
  traceReach,
  upsertTraceJob,
} from "./view.ts";

// The jobs that one page asks for; More reads the next page.
const pageSize = 20;

const roleNames: Record<TracedRole, string> = { scscf: "S-CSCF", pcscf: "P-CSCF" };

export function mountTracePanel(root: HTMLElement, inventory: readonly Endpoint[], operator: () => string): void {
  const files = filesPart();
  let jobs: TraceJob[] = [];
  let next: string | null = null;
  let reading = false;

  const refresh = el("button", { type: "button", textContent: "Refresh" });
  const read = el("span", { className: "note" });
  const note = el("p", { className: "note", hidden: true });
  const result = el("div", { className: "result" });
  const table = el(
    "table",
    { id: "trace-jobs" },
    el("caption", { className: "visually-hidden", textContent: "Trace jobs" }),
    el("thead", {}, el("tr", {}, ...["Trace Reference", "Subscriber", "State", "Nodes", ""].map((h) => el("th", { textContent: h })))),
  );
  const more = el("button", { type: "button", textContent: "More", hidden: true });
  const count = el("span", { className: "note" });

  root.append(
    el("p", {
      className: "note",
      textContent:
        "A trace job records the SIP messages of one subscriber. Making it activates the trace on every S-CSCF and P-CSCF that records one of its interfaces; each records the subscriber's sessions and standalone transactions, and sends each recording to the TCE as an XML file when the recording ends. Opening a job reads its files from the TCE. A deactivated job stays, with its files, until it is removed.",
    }),
    createForm(inventory, operator, (job) => {
      jobs = upsertTraceJob(jobs, job, next === null);
      render();
    }),
    el("h3", { textContent: "Trace jobs" }),
    el("div", { className: "controls" }, refresh, read),
    note,
    el("div", { className: "scroll" }, table),
    el("div", { className: "controls" }, more, count),
    result,
    files.root,
  );

  // after is null for the first page, which replaces what is listed.
  async function readPage(after: string | null): Promise<void> {
    if (reading) return;
    reading = true;
    refresh.disabled = more.disabled = true;
    try {
      const page = await fetchTraceJobs(after, pageSize);
      jobs = after === null ? page.trace_jobs : [...jobs, ...page.trace_jobs];
      next = page.next;
      showNote(note, null);
      read.textContent = `Read at ${formatTime(new Date().toISOString())}`;
      render();
    } catch (error) {
      if (after === null) fillTable(table, [], "Not available.");
      showNote(note, `Could not read the trace jobs: ${describe(error)}`);
    } finally {
      reading = false;
      refresh.disabled = more.disabled = false;
    }
  }

  function render(): void {
    fillTable(table, jobs.map(row), "No trace job yet.");
    jobs.forEach((j, i) => table.tBodies[0]?.rows[i]?.classList.toggle("selected", files.shows(j.trace_reference)));
    more.hidden = next === null;
    count.textContent = `${jobs.length} ${jobs.length === 1 ? "job" : "jobs"} listed${next === null ? "" : ", more on the next page"}.`;
  }

  function row(job: TraceJob): Child[] {
    const open = el("button", { type: "button", textContent: "Files" });
    open.addEventListener("click", () => {
      void files.open(job);
      render();
    });
    const deactivate = el("button", { type: "button", className: "danger", textContent: "Deactivate…" });
    deactivate.addEventListener("click", () => void act(job, "deactivate"));
    const request = job.state === "ACTIVE" ? "activation" : "deactivation";
    const reach = traceReach(job, request, inventory);
    const resend = el("button", { type: "button", textContent: "Resend…" });
    resend.disabled = reach.send.length + reach.skip.length === 0;
    if (resend.disabled) resend.title = `Every node of the job that the inventory has answered its ${request} with success.`;
    resend.addEventListener("click", () => void act(job, "resend"));
    const remove = el("button", { type: "button", className: "danger", textContent: "Remove…" });
    remove.disabled = !canRemoveTraceJob(job);
    if (remove.disabled) remove.title = "Only a job that every node has deactivated can be removed.";
    remove.addEventListener("click", () => void removeJob(job));
    const actions: HTMLElement[] = [open];
    if (job.state === "ACTIVE") actions.push(deactivate);
    actions.push(resend, remove);
    return [
      job.trace_reference,
      el("div", {}, el("div", { textContent: job.trace_target.trace_target_value_list[0] }), el("div", { className: "aside", textContent: describeTraceRecording(job) })),
      el("div", {}, stateText(job), el("div", { className: "aside", textContent: describeTraceJobTimes(job) })),
      nodeList(job),
      el("div", { className: "actions" }, ...actions),
    ];
  }

  async function act(job: TraceJob, action: "deactivate" | "resend"): Promise<void> {
    const request = action === "deactivate" || job.state === "DEACTIVATED" ? "deactivation" : "activation";
    const title = action === "deactivate" ? "Deactivate the trace job?" : `Send the ${request} again?`;
    if (!(await confirmAction(title, traceActionConfirmation(job, action, inventory), action === "deactivate" ? "Deactivate" : "Send again"))) return;
    try {
      const changed = await (action === "deactivate" ? deactivateTraceJob : resendTraceJob)(job.trace_reference, operator());
      jobs = upsertTraceJob(jobs, changed, next === null);
      files.update(changed);
      render();
      result.replaceChildren(
        el("p", { className: "note", textContent: `Trace job ${changed.trace_reference}: ${describeTraceJobState(changed).replace("\n", ", ")}.` }),
        nodeList(changed),
      );
    } catch (error) {
      result.replaceChildren(el("p", { className: "note error", textContent: `${refusal(error, `Could not ${action === "deactivate" ? "deactivate" : "resend"} the job`)}` }));
    }
  }

  async function removeJob(job: TraceJob): Promise<void> {
    if (!(await confirmAction("Remove the trace job?", removeTraceJobConfirmation(job), "Remove"))) return;
    try {
      await deleteTraceJob(job.trace_reference);
      jobs = jobs.filter((j) => j.trace_reference !== job.trace_reference);
      if (files.shows(job.trace_reference)) files.close();
      render();
      result.replaceChildren(el("p", { className: "note", textContent: `Trace job ${job.trace_reference} and its files are removed.` }));
    } catch (error) {
      result.replaceChildren(el("p", { className: "note error", textContent: refusal(error, "Could not remove the job") }));
    }
  }

  refresh.addEventListener("click", () => void readPage(null));
  more.addEventListener("click", () => void readPage(next));
  void readPage(null);
}

// The OAM's own reason when it refused, as it names what to change.
function refusal(error: unknown, otherwise: string): string {
  return error instanceof HttpError ? `Refused: ${error.message}` : `${otherwise}: ${describe(error)}`;
}

// The state, in the colour of a warning while a node has not answered
// the request of the state with success.
function stateText(job: TraceJob): HTMLSpanElement {
  const text = describeTraceJobState(job);
  return el("span", { className: text === job.state ? `trace-${job.state}` : "trace-pending", textContent: text });
}

function nodeList(job: TraceJob): HTMLUListElement {
  return el("ul", { className: "steps" }, ...traceNodeLines(job).map((l) => el("li", { className: l.ok ? "" : "result-failed", textContent: l.text })));
}

function createForm(inventory: readonly Endpoint[], operator: () => string, made: (job: TraceJob) => void): HTMLFormElement {
  const identity = el("input", { name: "trace-identity", placeholder: "sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org", spellcheck: false, autocomplete: "off" });
  const depth = el("select", { name: "trace-depth" });
  fillSelect(depth, traceDepths, "Maximum");
  const boxes = traceInterfaces.map((i) => {
    const box = el("input", { type: "checkbox", name: "trace-interface", value: i });
    const roles = (Object.keys(traceRoleInterfaces) as TracedRole[]).filter((r) => (traceRoleInterfaces[r] as readonly string[]).includes(i)).map((r) => roleNames[r]);
    return { box, label: el("label", { className: "check" }, box, `${i} (${roles.join(", ")})`) };
  });
  const submit = el("button", { type: "submit", textContent: "Activate…" });
  const note = el("p", { className: "note", hidden: true });
  const result = el("div", { className: "result" });
  const form = el(
    "form",
    {},
    el("h3", { textContent: "New trace job" }),
    el(
      "div",
      { className: "controls" },
      el("label", { className: "wide" }, "Public user identity of the subscriber (test data)", identity),
      el("label", {}, "Depth", depth),
    ),
    el(
      "fieldset",
      { className: "controls" },
      el("legend", { textContent: "Interfaces" }),
      ...boxes.map((b) => b.label),
      el("span", { className: "note", textContent: "None ticked: each role records every interface that it has." }),
    ),
    el("div", { className: "controls" }, submit),
    note,
    result,
  );
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void (async () => {
      const interfaces = boxes.filter((b) => b.box.checked).map((b) => b.box.value as (typeof traceInterfaces)[number]);
      const chosen = depth.value as TraceDepth;
      const asked = newTraceJobConfirmation(identity.value, chosen, interfaces, inventory);
      if ("refused" in asked) {
        showNote(note, asked.refused);
        return;
      }
      showNote(note, null);
      if (!(await confirmAction("Activate a trace job?", asked.scope, "Activate"))) return;
      submit.disabled = true;
      try {
        const job = await createTraceJob({ identity: identity.value.trim(), depth: chosen, interfaces, operator: operator() });
        made(job);
        result.replaceChildren(
          el("p", { className: "note", textContent: `Trace job ${job.trace_reference} made for ${job.trace_target.trace_target_value_list[0]}: ${describeTraceJobState(job).replace("\n", ", ")}.` }),
          nodeList(job),
        );
      } catch (error) {
        result.replaceChildren();
        showNote(note, refusal(error, "Could not make the job"));
      } finally {
        submit.disabled = false;
      }
    })();
  });
  return form;
}

// The files of the job that the operator opened, and the messages of
// the file that they opened, both read when they are opened.
function filesPart(): { root: HTMLElement; open(job: TraceJob): Promise<void>; update(job: TraceJob): void; close(): void; shows(ref: string): boolean } {
  let job: TraceJob | null = null;
  let reads = 0;
  const heading = el("h3", {});
  const facts = el("p", { className: "note" });
  const refresh = el("button", { type: "button", textContent: "Refresh" });
  const read = el("span", { className: "note" });
  const note = el("p", { className: "note", hidden: true });
  const hidden = el("p", { className: "note", hidden: true });
  const table = el(
    "table",
    { id: "trace-files", className: "wrap-head" },
    el("caption", { className: "visually-hidden", textContent: "Files of the trace job" }),
    el("thead", {}, el("tr", {}, ...["Sender type", "Sender name", "Trace Recording Session Reference", "Start", "Bytes", ""].map((h) => el("th", { textContent: h })))),
  );
  const messages = messagesPart();
  const root = el("div", { className: "trace-detail", hidden: true }, heading, facts, el("div", { className: "controls" }, refresh, read), note, el("div", { className: "scroll" }, table), hidden, messages.root);

  const describeJob = (j: TraceJob) => {
    heading.textContent = `Files of trace job ${j.trace_reference}`;
    facts.textContent = `${j.trace_target.trace_target_value_list[0]}, ${describeTraceJobState(j).replace("\n", ", ")}. The files come from the TCE, the earliest first.`;
  };

  async function readFiles(): Promise<void> {
    if (job === null) return;
    const ref = job.trace_reference;
    const mine = ++reads;
    refresh.disabled = true;
    try {
      const list = await fetchTraceFiles(ref);
      if (mine !== reads) return;
      const { shown, hidden: left } = firstListed(list);
      showNote(note, null);
      fillTable(table, shown.map((f) => fileRow(ref, f)), "No file yet: a node sends a recording to the TCE when the recording ends.");
      hidden.hidden = left === 0;
      hidden.textContent = `${left} more not listed: the screen lists the first ${maxListed}.`;
      read.textContent = `Read at ${formatTime(new Date().toISOString())}`;
    } catch (error) {
      if (mine !== reads) return;
      fillTable(table, [], "Not available.");
      showNote(note, `Could not read the files from the TCE: ${describe(error)}`);
    } finally {
      if (mine === reads) refresh.disabled = false;
    }
  }

  function fileRow(ref: string, f: TraceFile): Child[] {
    const open = el("button", { type: "button", textContent: "Messages" });
    open.addEventListener("click", () => void messages.open(ref, f));
    const save = el("button", { type: "button", textContent: "Save XML" });
    save.title = f.file_name;
    save.addEventListener("click", () => void saveXML(ref, f, note));
    return [...traceFileRow(f), el("div", { className: "controls" }, open, save)];
  }

  refresh.addEventListener("click", () => void readFiles());
  return {
    root,
    async open(j) {
      job = j;
      root.hidden = false;
      describeJob(j);
      messages.close();
      fillTable(table, [], "Reading…");
      hidden.hidden = true;
      await readFiles();
    },
    update(j) {
      if (job?.trace_reference !== j.trace_reference) return;
      job = j;
      describeJob(j);
    },
    close() {
      job = null;
      reads++;
      root.hidden = true;
      messages.close();
    },
    shows: (ref) => job?.trace_reference === ref,
  };
}

function messagesPart(): { root: HTMLElement; open(ref: string, f: TraceFile): Promise<void>; close(): void } {
  let reads = 0;
  const heading = el("h4", {});
  const save = el("button", { type: "button", textContent: "Save XML" });
  const note = el("p", { className: "note", hidden: true });
  const hidden = el("p", { className: "note", hidden: true });
  const columns = ["Time", "Interface", "From → to", "Message", ""];
  const table = el(
    "table",
    { id: "trace-messages" },
    el("caption", { className: "visually-hidden", textContent: "Messages of the trace file" }),
    el("thead", {}, el("tr", {}, ...columns.map((h) => el("th", { textContent: h })))),
  );
  const root = el(
    "div",
    { hidden: true },
    heading,
    el("p", { className: "note", textContent: "The file holds each message in hex (rawMsg); here it is the SIP text again. Save XML saves the file as the TCE received it." }),
    el("div", { className: "controls" }, save),
    note,
    el("div", { className: "scroll" }, table),
    hidden,
  );
  let current: { ref: string; file: TraceFile } | null = null;
  save.addEventListener("click", () => {
    if (current !== null) void saveXML(current.ref, current.file, note);
  });

  function render(list: readonly TraceMessage[]): void {
    const { shown, hidden: left } = firstListed(list);
    const body = table.tBodies[0] ?? table.createTBody();
    if (shown.length === 0) {
      fillTable(table, [], "The file has no message.");
    } else {
      body.replaceChildren(...shown.map((m) => messageRow(m, columns.length)));
    }
    hidden.hidden = left === 0;
    hidden.textContent = `${left} more not listed: the screen lists the first ${maxListed}. Save XML for the whole recording.`;
  }

  return {
    root,
    async open(ref, f) {
      const mine = ++reads;
      current = { ref, file: f };
      root.hidden = false;
      heading.textContent = `Messages of ${f.file_name}`;
      showNote(note, null);
      fillTable(table, [], "Reading…");
      hidden.hidden = true;
      try {
        const list = await fetchTraceMessages(ref, f.file_name);
        if (mine === reads) render(list);
      } catch (error) {
        if (mine !== reads) return;
        fillTable(table, [], "Not available.");
        showNote(note, `Could not read the messages from the TCE: ${describe(error)}`);
      }
    },
    close() {
      reads++;
      current = null;
      root.hidden = true;
    },
  };
}

// A row of a message, and below it its SIP text once the operator opens
// it. The text is made only then, so that a long recording stays light.
function messageRow(m: TraceMessage, columns: number): HTMLTableRowElement {
  const toggle = el("button", { type: "button", textContent: "SIP text" });
  toggle.setAttribute("aria-expanded", "false");
  const tr = el("tr", {}, ...traceMessageRow(m).map((c) => el("td", { textContent: c })), el("td", {}, toggle));
  let text: HTMLTableRowElement | null = null;
  toggle.addEventListener("click", () => {
    if (text === null) {
      text = el("tr", { className: "sip" }, el("td", { colSpan: columns }, el("pre", { textContent: m.sip })));
      tr.after(text);
    } else {
      text.remove();
      text = null;
    }
    toggle.setAttribute("aria-expanded", String(text !== null));
  });
  return tr;
}

// The browser saves the file under its own name; the page does not
// navigate to the URL of the API.
async function saveXML(ref: string, f: TraceFile, note: HTMLElement): Promise<void> {
  try {
    const blob = await fetchTraceFile(ref, f.file_name);
    const url = URL.createObjectURL(new Blob([blob], { type: "application/xml" }));
    const link = el("a", { href: url, download: f.file_name, hidden: true });
    document.body.append(link);
    link.click();
    link.remove();
    // Some browsers start reading the URL only after click returns.
    window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
  } catch (error) {
    showNote(note, `Could not read ${f.file_name} from the TCE: ${describe(error)}`);
  }
}
