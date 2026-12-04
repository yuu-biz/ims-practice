// The trace jobs of the mock OAM API (oam.ts), with the files that the
// TCE holds for them, in the shapes of internal/oam/openapi.yaml and
// internal/tce/openapi.yaml. It starts from the jobs of
// test/fixtures.ts and 25 older deactivated jobs, so that the list has
// a second page. pcscf-2 fails the first request of each job that is
// sent to it, so that the resend can be tried. A job for a subscriber
// that another job traces is refused with 409, and one for an identity
// that is not test data with 400. Each job keeps its nodes and their
// answers as the OAM does: a node that left the inventory is sent
// nothing.

import {
  inventory,
  realm,
  sipText,
  traceAddresses,
  traceFiles,
  traceJob,
  traceJobDeactivated,
  traceJobFailed,
  traceMessages,
  traceTarget1,
} from "../test/fixtures.ts";

type Json = Record<string, unknown>;

interface Step {
  at: string;
  error?: { error: string };
  not_in_inventory?: true;
}

interface JobNode {
  node: string;
  role: string;
  url: string;
  activation?: Step;
  deactivation?: Step;
}

interface Job extends Json {
  trace_reference: string;
  state: "ACTIVE" | "DEACTIVATED";
  trace_target: { trace_target_type: string; trace_target_value_list: string[] };
  list_of_interfaces?: string[];
  deactivated_at?: string;
  nodes: JobNode[];
}

interface Endpoint {
  address: string;
  type?: string;
}

interface Message {
  interface: string;
  name: string;
  time: string;
  initiator: Endpoint;
  target: Endpoint;
  sip: string;
}

interface StoredFile {
  file_name: string;
  start: string;
  sender_type: string;
  sender_name: string;
  trace_reference: string;
  trace_recording_session_reference: string;
  size: number;
  messages: Message[];
  xml: string;
}

export interface TraceAnswer {
  status: number;
  json?: unknown;
  xml?: string;
}

const tceAddress = "192.0.2.67";
const roleInterfaces: Record<string, string[]> = { scscf: ["Mw", "Mg", "Mr", "Mi"], pcscf: ["Gm", "Mw"] };
const referencePattern = /^[0-9A-F]{12}$/;
const refused = (status: number, error: string) => ({ status, error });

export function createMockTrace(): (method: string, route: string, query: URLSearchParams, body: () => Promise<Json>) => Promise<TraceAnswer | null> {
  const jobs = new Map<string, Job>();
  for (const j of [traceJob, traceJobFailed, traceJobDeactivated]) jobs.set(j.trace_reference, structuredClone(j) as unknown as Job);
  for (let i = 1; i <= 25; i++) {
    const ref = `00F110F${i.toString(16).toUpperCase().padStart(5, "0")}`;
    const made = new Date(Date.UTC(2026, 10, i, 9, 0, 0)).toISOString();
    const done = new Date(Date.UTC(2026, 10, i, 10, 0, 0)).toISOString();
    jobs.set(ref, {
      ...(structuredClone(traceJobDeactivated) as unknown as Job),
      trace_reference: ref,
      trace_target: { trace_target_type: "PUBLIC_ID", trace_target_value_list: [`tel:+120255501${String(9 + i).padStart(2, "0")}`] },
      created_at: made,
      deactivated_at: done,
      nodes: ["pcscf-1", "pcscf-2", "cscf-1"].map((node) => {
        const e = inventory.nodes.find((n) => n.name === node)!;
        const role = e.roles.includes("scscf") ? "scscf" : "pcscf";
        return { node, role, url: e.url, activation: { at: made }, deactivation: { at: done } };
      }),
    });
  }
  // The subscriber of each job that is not deactivated on every node.
  const targets = new Map<string, string>([
    [traceTarget1, traceJob.trace_reference],
    [traceJobFailed.trace_target.trace_target_value_list[0]!, traceJobFailed.trace_reference],
  ]);
  // The jobs that pcscf-2 has failed a request of once already.
  const failedOnce = new Set<string>(jobs.keys());
  failedOnce.add(traceJobFailed.trace_reference);
  const files = new Map<string, StoredFile[]>([
    [traceJob.trace_reference, callFiles()],
    [traceJobDeactivated.trace_reference, [ivrFile()]],
  ]);

  const succeeded = (s?: Step) => s !== undefined && s.error === undefined;
  const answered = (s?: Step) => succeeded(s) && s!.not_in_inventory !== true;
  const managed = (n: JobNode) => inventory.nodes.some((e) => e.name === n.node && e.roles.includes(n.role));
  const deactivatedEverywhere = (j: Job) => j.state === "DEACTIVATED" && j.nodes.every((n) => succeeded(n.deactivation));

  // send is the OAM's pushTraceJob: the request that the state of the
  // job asks for, to each node that has not answered it with success.
  function send(j: Job): void {
    const activate = j.state === "ACTIVE";
    const at = new Date().toISOString();
    for (const n of j.nodes) {
      const step = activate ? n.activation : n.deactivation;
      if (!managed(n)) {
        if (activate && step?.not_in_inventory !== true) {
          n.activation = { at, error: { error: `the inventory has no node ${n.node} with the role ${n.role}, so the OAM sent nothing` }, not_in_inventory: true };
        }
        if (!activate && !succeeded(step)) n.deactivation = { at, not_in_inventory: true };
        continue;
      }
      if (activate ? succeeded(step) : answered(step)) continue;
      let answer: Step = { at };
      if (n.node === "pcscf-2" && !failedOnce.has(j.trace_reference)) {
        failedOnce.add(j.trace_reference);
        const method = activate ? "Put" : "Delete";
        answer = { at, error: { error: `${method} "${n.url}/maintenance/v1/functions/${n.role}/trace-sessions/${j.trace_reference}": context deadline exceeded` } };
      }
      if (activate) n.activation = answer;
      else n.deactivation = answer;
    }
    if (deactivatedEverywhere(j) && targets.get(j.trace_target.trace_target_value_list[0]!) === j.trace_reference) {
      targets.delete(j.trace_target.trace_target_value_list[0]!);
    }
  }

  function create(b: Json): Job {
    for (const key of ["trace_reference", "trace_collection_entity_ip_address"]) {
      if (key in b) throw refused(400, `invalid request: ${key}: the OAM chooses it`);
    }
    const t = (b["trace_target"] ?? {}) as Json;
    const list = (t["trace_target_value_list"] ?? []) as string[];
    if (t["trace_target_type"] !== "PUBLIC_ID") {
      throw refused(400, `invalid request: trace_target.trace_target_type ${JSON.stringify(t["trace_target_type"] ?? "")} is not PUBLIC_ID, the public user identity that the S-CSCF and the P-CSCF trace`);
    }
    if (list.length !== 1) {
      throw refused(400, `invalid request: trace_target.trace_target_value_list holds ${list.length} public user identities, and a job traces one: the files do not name the subscriber, and the job is what tells whose they are`);
    }
    const identity = list[0]!;
    const why = testDataProblem(identity);
    if (why !== null) throw refused(400, `invalid request: trace_target.trace_target_value_list: ${why}`);
    if (b["trace_depth"] !== "Maximum" && b["trace_depth"] !== "MaximumWithoutVendorSpecificExtension") {
      throw refused(400, `invalid request: trace_depth ${JSON.stringify(b["trace_depth"] ?? "")}: the S-CSCF and the P-CSCF record Maximum or MaximumWithoutVendorSpecificExtension, whole messages in their encoded form`);
    }
    const interfaces = (b["list_of_interfaces"] ?? []) as string[];
    for (const [i, name] of interfaces.entries()) {
      if (!["Mw", "Mg", "Mr", "Mi", "Gm"].includes(name)) throw refused(400, `invalid request: list_of_interfaces: the S-CSCF and the P-CSCF record ["Mw" "Mg" "Mr" "Mi" "Gm"], not ${JSON.stringify(name)}`);
      if (interfaces.slice(0, i).includes(name)) throw refused(400, `invalid request: list_of_interfaces: ${JSON.stringify(name)} twice`);
    }
    const nodes: JobNode[] = inventory.nodes.flatMap((e) =>
      e.roles
        .filter((role) => role in roleInterfaces && (interfaces.length === 0 || interfaces.some((i) => roleInterfaces[role]!.includes(i))))
        .map((role) => ({ node: e.name, role, url: e.url })),
    );
    if (nodes.length === 0) throw refused(503, "not configured: no node of the inventory has a role that records the interfaces of the job");
    const held = targets.get(identity);
    if (held !== undefined) throw refused(409, `conflict: ${identity} is the target of trace job ${held}, which is active or not deactivated on every node yet`);
    let ref: string;
    do {
      // The OAM chooses the Trace ID at random. Here it stays below the
      // older jobs, so that a new job is on the first page.
      ref = `00F110${(0x100 + Math.floor(Math.random() * 0xeff00)).toString(16).toUpperCase().padStart(6, "0")}`;
    } while (jobs.has(ref));
    const operator = typeof b["operator"] === "string" && b["operator"] !== "" ? { operator: b["operator"] } : {};
    const job: Job = {
      trace_reference: ref,
      state: "ACTIVE",
      trace_target: { trace_target_type: "PUBLIC_ID", trace_target_value_list: [identity] },
      trace_depth: b["trace_depth"],
      ...(interfaces.length > 0 ? { list_of_interfaces: interfaces } : {}),
      triggering_events: ["SIPSESSION_STANDALONETRANSACTION"],
      trace_collection_entity_ip_address: tceAddress,
      job_type: "TRACE_ONLY",
      trace_reporting_format: "FILE_BASED",
      ...operator,
      created_at: new Date().toISOString(),
      nodes,
    };
    jobs.set(ref, job);
    targets.set(identity, ref);
    send(job);
    return job;
  }

  function page(query: URLSearchParams): Json {
    const after = query.get("after") ?? "";
    const limitText = query.get("limit");
    if (after !== "" && !referencePattern.test(after)) throw refused(400, `invalid request: after: ${JSON.stringify(after)} is no Trace Reference of 12 upper-case hex digits`);
    const limit = limitText === null ? 1000 : Number(limitText);
    if (!Number.isInteger(limit) || limit < 1 || limit > 1000) throw refused(400, `invalid request: limit: ${JSON.stringify(limitText)} is not a whole number of 1 to 1000`);
    const refs = [...jobs.keys()].sort().filter((r) => r > after).slice(0, limit);
    return { trace_jobs: refs.map((r) => jobs.get(r)), ...(refs.length === limit ? { next: refs.at(-1) } : {}) };
  }

  function remove(j: Job): void {
    if (j.state === "ACTIVE") throw refused(409, `conflict: trace job ${j.trace_reference} is active; deactivate it first`);
    const left = j.nodes.filter((n) => !succeeded(n.deactivation)).map((n) => `${n.node} (${n.role})`);
    if (left.length > 0) throw refused(409, `conflict: trace job ${j.trace_reference} is not deactivated on ${left.join(", ")} yet; resend it`);
    files.delete(j.trace_reference);
    if (targets.get(j.trace_target.trace_target_value_list[0]!) === j.trace_reference) targets.delete(j.trace_target.trace_target_value_list[0]!);
    jobs.delete(j.trace_reference);
  }

  return async (method, route, query, body) => {
    const m = /^trace-jobs(?:\/([^/]+)(?:\/(deactivate|resend|files)(?:\/([^/]+)(\/messages)?)?)?)?$/.exec(route);
    if (!m) return null;
    const [, refText, action, fileText, messages] = m;
    if (refText === undefined) {
      if (method === "GET") return { status: 200, json: page(query) };
      if (method === "POST") return { status: 201, json: create(await body()) };
      throw refused(405, `method ${method} not allowed`);
    }
    const ref = decodeURIComponent(refText);
    if (!referencePattern.test(ref)) throw refused(400, `invalid request: ${JSON.stringify(ref)} is no Trace Reference of 12 upper-case hex digits`);
    const job = jobs.get(ref);
    if (job === undefined) throw refused(404, `not found: no trace job ${ref}`);
    if (action === undefined) {
      if (method === "GET") return { status: 200, json: job };
      if (method === "DELETE") {
        remove(job);
        return { status: 204 };
      }
    }
    if (method === "POST" && (action === "deactivate" || action === "resend")) {
      await body();
      if (action === "deactivate" && job.state === "ACTIVE") Object.assign(job, { state: "DEACTIVATED", deactivated_at: new Date().toISOString() });
      if (action === "resend" && job.state === "ACTIVE" && targets.get(job.trace_target.trace_target_value_list[0]!) !== ref) {
        throw refused(409, `conflict: trace job ${ref} does not hold its subscriber, whom another job may trace; deactivate it`);
      }
      send(job);
      return { status: 200, json: job };
    }
    if (method === "GET" && action === "files") {
      const list = files.get(ref) ?? [];
      if (fileText === undefined) return { status: 200, json: { files: list.map(({ messages: _m, xml: _x, ...f }) => f) } };
      const name = decodeURIComponent(fileText);
      const f = list.find((x) => x.file_name === name);
      if (f === undefined) throw refused(404, `not found: the TCE: no trace file ${name}`);
      return messages ? { status: 200, json: { messages: f.messages } } : { status: 200, xml: f.xml };
    }
    throw refused(405, `method ${method} not allowed`);
  };
}

// The checks of the OAM on a public user identity, in short: a number
// in it must be a test IMSI of PLMN 001/01 or a fictional NANP number.
function testDataProblem(identity: string): string | null {
  const tel = /^tel:(\+?[0-9().-]+)$/.exec(identity);
  const sip = /^sips?:([^@;]+)@[^@]+$/.exec(identity);
  if (!tel && !sip) return `${JSON.stringify(identity)} is not a SIP or tel URI`;
  const number = (tel?.[1] ?? sip?.[1] ?? "").replace(/[-.()]/g, "");
  if (tel && !number.startsWith("+")) return "test data: a tel URI must be a global number, a fictional +1 NXX 555 01XX one";
  const digits = number.replace(/^\+/, "");
  if (!/^\d+$/.test(digits)) return null;
  if (/^1[2-9]\d\d55501\d\d$/.test(digits) || /^00101\d{10}$/.test(digits)) return null;
  return `test data: ${number} is not a fictional +1 NXX 555 01XX number or a test IMSI of PLMN 001/01`;
}

const ue: Endpoint = { address: traceAddresses.ue, type: "UE" };
const pcscf: Endpoint = { address: traceAddresses.pcscf, type: "PCSCF" };
const pcscfOnMw: Endpoint = { address: traceAddresses.pcscf };
const scscf: Endpoint = { address: traceAddresses.scscf };
const terminating: Endpoint = { address: "192.0.2.21:5060" };

// A message at ms after start, with the headers of one dialog of user.
function message(iface: string, startMs: number, ms: number, from: Endpoint, to: Endpoint, startLine: string, cseq: string, body = "", user = traceTarget1, callee = "tel:+12025550104"): Message {
  const name = startLine.startsWith("SIP/2.0 ") ? startLine.slice("SIP/2.0 ".length) : startLine.split(" ")[0]!;
  const headers = [`Via: SIP/2.0/UDP ${from.address};branch=z9hG4bK${(startMs + ms).toString(36)}`, `From: <${user}>;tag=1928301774`, `To: <${callee}>;tag=a6c85cf`, `Call-ID: ${user === traceTarget1 ? "a84b4c76e66710" : "b19c2d3e4f5a61"}@192.0.2.10`, `CSeq: ${cseq}`];
  if (body !== "") headers.push("Content-Type: application/sdp");
  return { interface: iface, name, time: new Date(startMs + ms).toISOString(), initiator: from, target: to, sip: sipText(startLine, headers, body) };
}

const answerSDP = ["v=0", "o=- 2 1 IN IP4 192.0.2.40", "s=-", "c=IN IP4 192.0.2.40", "t=0 0", "m=audio 30000 RTP/AVP 0", "a=rtpmap:0 PCMU/8000", ""].join("\r\n");

// The files of traceJob: the call of traceMessages, which the P-CSCF
// recorded on Gm and Mw, and the S-CSCF on Mw in two Trace Recording
// Sessions, the second after the MMTel AS sent the call back to it.
function callFiles(): StoredFile[] {
  const [first, second, third] = traceFiles.files;
  const t0 = Date.parse(first!.start);
  const invite = "INVITE tel:+12025550104 SIP/2.0";
  const pcscfMessages: Message[] = [
    ...(traceMessages.messages as Message[]),
    message("Mw", t0, 126, scscf, pcscfOnMw, "SIP/2.0 100 Trying", "1 INVITE"),
    message("Mw", t0, 1450, scscf, pcscfOnMw, "SIP/2.0 180 Ringing", "1 INVITE"),
    message("Gm", t0, 1452, pcscf, ue, "SIP/2.0 180 Ringing", "1 INVITE"),
    message("Mw", t0, 4800, scscf, pcscfOnMw, "SIP/2.0 200 OK", "1 INVITE", answerSDP),
    message("Gm", t0, 4803, pcscf, ue, "SIP/2.0 200 OK", "1 INVITE", answerSDP),
    message("Gm", t0, 4850, ue, pcscf, "ACK tel:+12025550104 SIP/2.0", "1 ACK"),
    message("Mw", t0, 4852, pcscfOnMw, scscf, "ACK tel:+12025550104 SIP/2.0", "1 ACK"),
  ];
  const scscfMessages: Message[] = [
    { ...(traceMessages.messages[2] as Message) },
    message("Mw", t0, 126, scscf, pcscfOnMw, "SIP/2.0 100 Trying", "1 INVITE"),
    message("Mw", t0, 1450, scscf, pcscfOnMw, "SIP/2.0 180 Ringing", "1 INVITE"),
    message("Mw", t0, 4800, scscf, pcscfOnMw, "SIP/2.0 200 OK", "1 INVITE", answerSDP),
    message("Mw", t0, 4852, pcscfOnMw, scscf, "ACK tel:+12025550104 SIP/2.0", "1 ACK"),
  ];
  const t1 = Date.parse(third!.start);
  const terminatingMessages: Message[] = [
    message("Mw", t1, 10, scscf, terminating, invite, "1 INVITE"),
    message("Mw", t1, 449, terminating, scscf, "SIP/2.0 180 Ringing", "1 INVITE"),
    message("Mw", t1, 3799, terminating, scscf, "SIP/2.0 200 OK", "1 INVITE", answerSDP),
    message("Mw", t1, 3853, scscf, terminating, "ACK tel:+12025550104 SIP/2.0", "1 ACK"),
  ];
  return [stored(first!, pcscfMessages), stored(second!, scscfMessages), stored(third!, terminatingMessages)];
}

// The file of traceJobDeactivated: an hour of a call to a voice menu,
// with a SIP INFO for each key the caller pressed, longer than the
// screen lists.
function ivrFile(): StoredFile {
  const start = "2026-12-02T23:05:00Z";
  const t0 = Date.parse(start);
  const user = traceJobDeactivated.trace_target.trace_target_value_list[0]!;
  const menu = `sip:menu@${realm}`;
  const at = (ms: number, from: Endpoint, to: Endpoint, line: string, cseq: string, body = "") => message("Gm", t0, ms, from, to, line, cseq, body, user, menu);
  const list: Message[] = [at(0, ue, pcscf, `INVITE ${menu} SIP/2.0`, "1 INVITE"), at(2, pcscf, ue, "SIP/2.0 100 Trying", "1 INVITE"), at(900, pcscf, ue, "SIP/2.0 200 OK", "1 INVITE", answerSDP), at(950, ue, pcscf, `ACK ${menu} SIP/2.0`, "1 ACK")];
  for (let i = 0; i < 260; i++) {
    const ms = 5000 + i * 12_000;
    list.push(at(ms, ue, pcscf, `INFO ${menu} SIP/2.0`, `${i + 2} INFO`), at(ms + 40, pcscf, ue, "SIP/2.0 200 OK", `${i + 2} INFO`));
  }
  list.push(at(3_200_000, ue, pcscf, `BYE ${menu} SIP/2.0`, "262 BYE"), at(3_200_030, pcscf, ue, "SIP/2.0 200 OK", "262 BYE"));
  const name = `A${local(start)}-PCSCF.pcscf-1.${traceJobDeactivated.trace_reference}.1`;
  return stored(
    { file_name: name, start, sender_type: "PCSCF", sender_name: "pcscf-1", trace_reference: traceJobDeactivated.trace_reference, trace_recording_session_reference: "1", size: 0 },
    list,
  );
}

// The start in the +0900 of the nodes, as a file name writes it.
function local(start: string): string {
  const t = new Date(Date.parse(start) + 9 * 3600_000).toISOString();
  return `${t.slice(0, 10).replace(/-/g, "")}.${t.slice(11, 19).replace(/:/g, "")}+0900`;
}

// The file as a node writes it (internal/tracefile): the XML of TS
// 32.423 A.2.2 with each message in hex, and its size in octets.
function stored(f: Omit<StoredFile, "messages" | "xml">, messages: Message[]): StoredFile {
  const begin = Date.parse(f.start);
  const offset = (ms: number) => {
    const t = new Date(ms + 9 * 3600_000).toISOString().replace(/Z$/, "+09:00");
    return t.replace(".000+", "+");
  };
  const ref = f.trace_reference;
  const escape = (s: string) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/"/g, "&quot;");
  const endpoint = (tag: string, e: Endpoint) => `      <${tag}${e.type ? ` type="${escape(e.type)}"` : ""}>${escape(e.address)}</${tag}>`;
  const lines = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">',
    '  <fileHeader fileFormatVersion="32.423 V20.1">',
    `    <fileSender elementType="${f.sender_type}"></fileSender>`,
    `    <traceCollec beginTime="${offset(begin)}"></traceCollec>`,
    "  </fileHeader>",
    `  <traceRecSession traceRecSessionRef="${f.trace_recording_session_reference.padStart(4, "0")}" stime="${offset(begin)}">`,
    ...messages.flatMap((m) => {
      const ms = Date.parse(m.time) - begin;
      return [
        `    <msg function="${m.interface}" name="${escape(m.name)}" changeTime="${Math.floor(ms / 1000)}.${String(ms % 1000).padStart(3, "0")}" vendorSpecific="false">`,
        endpoint("initiator", m.initiator),
        endpoint("target", m.target),
        `      <rawMsg protocol="SIP" version="2.0">${Buffer.from(m.sip, "utf8").toString("hex").toUpperCase()}</rawMsg>`,
        "    </msg>",
      ];
    }),
    `    <traceSessionRef>`,
    `      <MCC>001</MCC>`,
    `      <MNC>01</MNC>`,
    `      <TRACE_ID>${ref.slice(6)}</TRACE_ID>`,
    `    </traceSessionRef>`,
    "  </traceRecSession>",
    "</traceCollecFile>",
    "",
  ];
  const xml = lines.join("\n");
  return { ...f, size: Buffer.byteLength(xml, "utf8"), messages, xml };
}
