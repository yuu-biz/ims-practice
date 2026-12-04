import { describe, expect, it } from "vitest";
import {
  parseAlarms,
  parseChangeRecord,
  parseFanOut,
  parseManifest,
  parseNodeState,
  parseOutcome,
  parseStreamLine,
  parseTraceFileList,
  parseTraceJob,
  parseTraceMessageList,
  type Endpoint,
  type Outcome,
  type TraceJob,
} from "../src/api.ts";
import {
  ackAction,
  ackConfirmation,
  alarmFilter,
  describeAck,
  describeAlarm,
  droppingNodes,
  severityCounts,
  unknownAlarmNodes,
  describeChanges,
  describeConflicts,
  describeRecords,
  describeStep,
  mergeStep,
  describeScope,
  describeTally,
  fanOutLines,
  formatTime,
  isChange,
  isProblem,
  maxListed,
  nodeRows,
  outcomeTally,
  recordFromFields,
  refusedSettings,
  roleSummaries,
  columnNotes,
  scopeNodes,
  settingEdits,
  canRemoveTraceJob,
  describeEndpoint,
  describeTraceJobState,
  describeTraceJobTimes,
  describeTraceRecording,
  describeTraceStep,
  firstListed,
  formatMilliTime,
  newTraceJobConfirmation,
  removeTraceJobConfirmation,
  traceActionConfirmation,
  traceFileRow,
  traceJobTargets,
  traceMessageRow,
  traceNodeLines,
  traceReach,
  upsertTraceJob,
  type RecordFields,
} from "../src/view.ts";
import {
  alarms,
  backup,
  changeRecord,
  failedBackup,
  hssConfiguration,
  impi1,
  inventory,
  provisioningLines,
  refusedChange,
  restoreLines,
  rollbackConflict,
  state,
  traceFiles,
  traceJob,
  traceJobDeactivated,
  traceJobFailed,
  traceMessages,
} from "./fixtures.ts";

const nodes: Endpoint[] = inventory.nodes;
const rows = nodeRows(nodes, parseFanOut(state, parseNodeState));

describe("node state", () => {
  it("keeps every node of the inventory, a failed one with why", () => {
    expect(rows.map((r) => [r.name, r.state === null, r.error])).toEqual([
      ["pcscf-1", false, null],
      ["pcscf-2", false, null],
      ["cscf-1", false, null],
      ["hss-1", false, null],
      ["hss-2", true, "no answer within 5s"],
    ]);
    // The roles of a failed node come from the inventory.
    expect(rows[4]?.roles).toEqual(["hss"]);
  });

  it("marks a node that the answer left out as failed", () => {
    const partial = parseFanOut({ succeeded: 0, failed: 0, nodes: [] }, parseNodeState);
    expect(nodeRows(nodes.slice(0, 1), partial)[0]?.error).toBe("not in the answer of the OAM");
  });

  it("sums each role over its nodes, counting a failed node apart", () => {
    const byRole = Object.fromEntries(roleSummaries(rows).map((s) => [s.role, s]));
    expect(byRole["pcscf"]).toEqual({
      role: "pcscf",
      nodes: ["pcscf-1", "pcscf-2"],
      failed: [],
      administrative: { UNLOCKED: 1, SHUTTINGDOWN: 1 },
      operational: { ENABLED: 2 },
      users: 5,
      generations: [3],
    });
    expect(byRole["hss"]).toMatchObject({ nodes: ["hss-1", "hss-2"], failed: ["hss-2"], users: null, generations: [5] });
    // A role that counts no users has none; one that counts zero has 0.
    expect([byRole["icscf"]?.users, byRole["scscf"]?.users]).toEqual([null, 0]);
    expect(Object.keys(byRole)).toEqual(["pcscf", "icscf", "scscf", "hss"]);
  });

  it("says what Users counts for each role, and what Generation is", () => {
    expect(columnNotes(roleSummaries(rows))).toEqual([
      {
        column: "Users",
        meaning:
          "What a role still serves on a node; a drain locks the role there once this is 0. The Roles table adds up its nodes. " +
          "pcscf: counted by the role. scscf: the SIP requests it is still serving. icscf, hss: not counted, so a drain locks them at once.",
      },
      {
        column: "Generation",
        meaning:
          'The configuration generation of the node, which each configuration change raises. The nodes of a role keep the same one; "(differ)" marks a node that missed a change.',
      },
    ]);
  });

  it("leaves out of the Users note a role that no node reported", () => {
    const users = columnNotes([
      { role: "scscf", nodes: ["scscf-1"], failed: ["scscf-1"], administrative: {}, operational: {}, users: null, generations: [] },
    ])[0];
    expect(users?.meaning).toBe("What a role still serves on a node; a drain locks the role there once this is 0. The Roles table adds up its nodes.");
  });

  it("shows the generations of a role that differ", () => {
    const answer = structuredClone(state);
    (answer.nodes[1] as { result: { configuration_generation: number } }).result.configuration_generation = 2;
    const byRole = roleSummaries(nodeRows(nodes, parseFanOut(answer, parseNodeState)));
    expect(byRole.find((s) => s.role === "pcscf")?.generations).toEqual([3, 2]);
  });
});

describe("scope", () => {
  it("names every node of a role in the confirmation", () => {
    expect(scopeNodes(nodes, { kind: "role", role: "hss" })).toEqual(["hss-1", "hss-2"]);
    expect(describeScope(nodes, { kind: "role", role: "pcscf" })).toBe("Every node of role pcscf: 2 nodes (pcscf-1, pcscf-2)");
    expect(describeScope(nodes, { kind: "role", role: "icscf" })).toBe("Every node of role icscf: 1 node (cscf-1)");
    expect(describeScope(nodes, { kind: "node", node: "cscf-1" })).toBe("Node cscf-1");
  });

  it("says what each node of a fan-out did, and why one failed", () => {
    const f = parseFanOut(
      {
        succeeded: 1,
        failed: 1,
        nodes: [
          { node: "a", url: "u", result: { level: "DEBUG", previous: "INFO" } },
          { node: "b", url: "u", error: { status_code: 404, error: "no such role on this node" } },
        ],
      },
      (v) => v as { level: string; previous: string },
    );
    expect(fanOutLines(f, (r) => `${r.previous} -> ${r.level}`)).toEqual([
      { node: "a", ok: true, text: "INFO -> DEBUG" },
      { node: "b", ok: false, text: "failed: 404: no such role on this node" },
    ]);
  });
});

describe("configuration", () => {
  const current = hssConfiguration.changeable;

  it("sends only the settings whose typed value differs, and refuses text that is not JSON", () => {
    const typed = { "hss.admission": '"test_users"', "hss.default_service_profile": ' "default" ', "hss.test_user_service_profile": "trial" };
    expect(settingEdits(current, typed)).toEqual({
      settings: { "hss.admission": "test_users" },
      errors: { "hss.test_user_service_profile": 'not JSON: a string needs its quotes, such as "all"' },
    });
    expect(settingEdits(current, { "hss.admission": "" })).toEqual({ settings: {}, errors: {} });
  });

  it("puts each node's refusal next to its setting", () => {
    const f = parseFanOut(refusedChange, parseChangeRecord);
    expect(refusedSettings(f)).toEqual({ "hss.admission": ['hss-1: admission: "nobody" is neither all nor test_users'] });
  });

  it("describes a change, and what its rollback would put back", () => {
    const r = parseChangeRecord(changeRecord);
    expect(describeChanges(r.change.changes)).toEqual(['hss.test_user_service_profile: "default" -> "trial"']);
    expect(describeChanges(r.change.changes, true)).toEqual(['hss.test_user_service_profile: "trial" -> "default"']);
    expect(describeChanges([])).toEqual(["no setting changed"]);
    expect(describeConflicts(rollbackConflict.settings)).toEqual(["hss.test_user_service_profile: changed again by 0a0b0c0d0e0f1011 (generation 6)"]);
  });
});

describe("outcomes", () => {
  const outcome = (line: number, result: Outcome["result"]): Outcome => ({ line, private_identity: "", result, reason: "", dry_run: false });

  it("counts every outcome and lists the problems only", () => {
    const t = outcomeTally(isProblem);
    for (const o of provisioningLines.flatMap((l) => ("outcome" in l ? [parseOutcome(l.outcome)] : []))) t.add(o);
    expect(t.counts).toEqual({ created: 1, updated: 0, unchanged: 1, deleted: 0, rejected: 2, failed: 0 });
    expect(t.listed.map((o) => o.line)).toEqual([4, 5]);
    expect(describeTally(t.counts)).toBe("created 1, unchanged 1, rejected 2");
    expect(describeTally(outcomeTally(isProblem).counts)).toBe("no records");
  });

  it("stops listing at the bound and counts the rest", () => {
    const t = outcomeTally(isChange);
    // Every other line would change something: maxListed + 3 of them.
    for (let i = 1; i <= 2 * (maxListed + 3); i++) t.add(outcome(i, i % 2 === 0 ? "unchanged" : "created"));
    expect(t.listed.length).toBe(maxListed);
    expect(t.unlisted).toBe(3);
    expect(t.counts.unchanged).toBe(maxListed + 3);
    expect(t.listed.every((o) => o.result === "created")).toBe(true);
  });
});

describe("the single-record form", () => {
  const empty: RecordFields = {
    private_identity: "",
    public_identities: "",
    tel: "",
    password: "",
    k: "",
    opc: "",
    amf: "",
    sqn: "",
    ut_password: "",
    mmtel_services: "",
    test_user: false,
    service_profile: "",
  };

  it("builds a record with only the fields typed", () => {
    const { record } = recordFromFields({ ...empty, private_identity: ` ${impi1} `, public_identities: "sip:a@x\n\n tel:+12025550101 \n", password: "test-password" });
    expect(record).toEqual({ private_identity: impi1, public_identities: ["sip:a@x", "tel:+12025550101"], password: "test-password" });
  });

  it("takes AKA credentials with the optional AMF, and the test user mark", () => {
    const { record } = recordFromFields({ ...empty, private_identity: impi1, public_identities: "tel:+12025550101", k: "00".repeat(16), opc: "11".repeat(16), amf: "8000", test_user: true });
    expect(record).toEqual({ private_identity: impi1, public_identities: ["tel:+12025550101"], aka: { k: "00".repeat(16), opc: "11".repeat(16), amf: "8000" }, test_user: true });
  });

  it("asks for the credentials again, as the HSS shows none", () => {
    expect(recordFromFields(empty).errors).toMatchObject({ private_identity: "required", public_identities: "at least one", password: expect.stringMatching(/typed again/) });
    expect(recordFromFields({ ...empty, private_identity: impi1, public_identities: "tel:+12025550101", k: "00" }).errors).toEqual({ k: "AKA needs both K and OPc" });
  });
});

describe("backup steps", () => {
  const lines = restoreLines.flatMap((l) => ("step" in l ? [parseStreamLine(l)] : []));
  const steps = lines.flatMap((l) => (l.kind === "step" ? [l.step] : []));

  it("keeps the latest report of each step, in the order they started", () => {
    const merged = steps.reduce(mergeStep, []);
    expect(merged.map((s) => [s.name, s.state, s.records])).toEqual([
      ["verify", "completed", 2],
      ["diff", "completed", 2],
    ]);
  });

  it("describes a step with its section, records and error", () => {
    expect(describeStep(parseManifest(backup).steps[0]!)).toBe("export hss.subscriptions: completed, 2 records");
    expect(describeStep(steps[0]!)).toBe("verify: running");
    expect(describeStep(parseManifest(failedBackup).steps[0]!)).toMatch(/^export hss.subscriptions: failed: upstream failed/);
    expect(describeRecords({ "hss.subscriptions": 2 })).toBe("hss.subscriptions 2");
  });
});

describe("times", () => {
  it("shows a time in UTC to the second", () => {
    expect(formatTime("2026-11-20T09:00:00.123456789Z")).toBe("2026-11-20 09:00:00 UTC");
    expect(formatTime("2026-11-20T18:00:00+09:00")).toBe("2026-11-20 09:00:00 UTC");
    expect(formatTime("soon")).toBe("soon");
  });
});

describe("alarms", () => {
  const a = parseAlarms(alarms);

  it("counts the records of each severity, in the order of TS 28.111", () => {
    expect(severityCounts(a.alarms)).toEqual([
      { severity: "CRITICAL", count: 1 },
      { severity: "MAJOR", count: 2 },
      { severity: "WARNING", count: 1 },
      { severity: "CLEARED", count: 1 },
    ]);
    expect(severityCounts([])).toEqual([]);
  });

  it("names the nodes whose alarms are unknown, and those whose list dropped records", () => {
    expect(unknownAlarmNodes(a)).toEqual([{ node: "hss-2", why: 'Get "http://hss-2:8085/maintenance/v1/alarms": dial tcp 10.0.0.12:8085: connect: connection refused' }]);
    expect(droppingNodes(a)).toEqual([{ node: "cscf-1", dropped: 3 }]);
  });

  it("builds the filter of the view and the minimum severity", () => {
    expect(alarmFilter("all", "")).toEqual({ cleared: null, min_severity: null });
    expect(alarmFilter("not-cleared", "MAJOR")).toEqual({ cleared: false, min_severity: "MAJOR" });
    expect(alarmFilter("cleared", "CLEARED")).toEqual({ cleared: true, min_severity: null });
  });

  it("says what an acknowledgement does", () => {
    const [critical, acknowledged, , , cleared] = a.alarms;
    expect(ackAction(critical!)).toMatchObject({ to: "ACKNOWLEDGED", label: "Acknowledge" });
    expect(ackAction(critical!).effect).toContain("leaves it when its condition clears");
    expect(ackAction(cleared!).effect).toContain("it leaves the alarm list");
    expect(ackAction(acknowledged!)).toMatchObject({ to: "UNACKNOWLEDGED", label: "Unacknowledge" });
    expect(describeAlarm(acknowledged!)).toBe("MAJOR COMMUNICATIONS_ALARM COMMUNICATIONS_SUBSYSTEM_FAILURE: Diameter peer down");
  });

  it("asks for the operator before an acknowledgement", () => {
    const [critical, acknowledged] = a.alarms;
    for (const operator of ["", "  "]) {
      expect(ackConfirmation(critical!, operator)).toEqual({
        refused: "To acknowledge an alarm, enter your name in Operator first: the alarm record keeps who changed its acknowledgement.",
      });
    }
    expect(ackConfirmation(acknowledged!, "")).toEqual({
      refused: "To unacknowledge an alarm, enter your name in Operator first: the alarm record keeps who changed its acknowledgement.",
    });
    const asked = ackConfirmation(critical!, "test-operator");
    expect("scope" in asked && asked.scope).toContain("Operator test-operator");
  });

  it("says who last changed an acknowledgement and through which system", () => {
    const [critical, acknowledged] = a.alarms;
    expect(describeAck(critical!)).toBe("no");
    expect(describeAck(acknowledged!)).toBe("yes\nby test-operator via oam\n2026-11-20 09:05:00 UTC");
    const takenBack = { ...acknowledged!, ack_state: "UNACKNOWLEDGED" as const, ack_user_id: "night-operator", ack_system_id: "oss-1", ack_time: "2026-11-20T09:07:00Z" };
    expect(describeAck(takenBack)).toBe("no, taken back\nby night-operator via oss-1\n2026-11-20 09:07:00 UTC");
  });
});

describe("trace jobs", () => {
  const active = parseTraceJob(traceJob);
  const failed = parseTraceJob(traceJobFailed);
  const deactivated = parseTraceJob(traceJobDeactivated);
  const names = (list: readonly { node: string; role: string }[]) => list.map((n) => `${n.node} ${n.role}`);

  it("sends a new job to each S-CSCF and P-CSCF that records an interface of it", () => {
    expect(names(traceJobTargets(nodes, []))).toEqual(["pcscf-1 pcscf", "pcscf-2 pcscf", "cscf-1 scscf"]);
    expect(names(traceJobTargets(nodes, ["Gm"]))).toEqual(["pcscf-1 pcscf", "pcscf-2 pcscf"]);
    expect(names(traceJobTargets(nodes, ["Mg", "Mi"]))).toEqual(["cscf-1 scscf"]);
    expect(names(traceJobTargets(nodes, ["Mw"]))).toEqual(["pcscf-1 pcscf", "pcscf-2 pcscf", "cscf-1 scscf"]);
    expect(traceJobTargets(nodes.filter((n) => n.roles.includes("hss")), [])).toEqual([]);
  });

  it("asks to confirm a new job with its nodes, and nothing without a subscriber or a node", () => {
    expect(newTraceJobConfirmation("  ", "Maximum", [], nodes)).toHaveProperty("refused");
    expect(newTraceJobConfirmation("tel:+12025550102", "Maximum", ["Mg"], nodes.filter((n) => n.name !== "cscf-1"))).toEqual({
      refused: "No S-CSCF or P-CSCF of the inventory records these interfaces.",
    });
    const asked = newTraceJobConfirmation(" tel:+12025550102 ", "MaximumWithoutVendorSpecificExtension", ["Gm"], nodes);
    expect("scope" in asked && asked.scope.slice(0, 4)).toEqual([
      "Subscriber tel:+12025550102",
      "Depth MaximumWithoutVendorSpecificExtension",
      "Interfaces: Gm",
      "The activation goes to 2 nodes: pcscf-1 (pcscf), pcscf-2 (pcscf)",
    ]);
    const all = newTraceJobConfirmation("tel:+12025550102", "Maximum", [], nodes);
    expect("scope" in all && all.scope[2]).toBe("Interfaces: every interface of each role");
  });

  it("reaches the nodes that have not answered the request with success", () => {
    expect(names(traceReach(failed, "activation", nodes).send)).toEqual(["pcscf-2 pcscf"]);
    expect(names(traceReach(active, "activation", nodes).send)).toEqual([]);
    // The first deactivation goes to every node.
    expect(names(traceReach(active, "deactivation", nodes).send)).toEqual(["pcscf-1 pcscf", "pcscf-2 pcscf", "cscf-1 scscf"]);
    // pcscf-3 left the inventory: its deactivation counts as done.
    expect(traceReach(deactivated, "deactivation", nodes)).toEqual({ send: [], skip: [] });
  });

  it("sends nothing to a node that left the inventory, and again to one that is back", () => {
    const gone = nodes.filter((n) => n.name !== "pcscf-2");
    expect(names(traceReach(failed, "activation", gone).skip)).toEqual(["pcscf-2 pcscf"]);
    expect(traceReach(failed, "activation", gone).send).toEqual([]);
    const back = [...nodes, { name: "pcscf-3", roles: ["pcscf"], url: "http://pcscf-3:8085" }];
    expect(names(traceReach(deactivated, "deactivation", back).send)).toEqual(["pcscf-3 pcscf"]);
    const marked: TraceJob = { ...failed, nodes: failed.nodes.map((n) => (n.node === "pcscf-2" ? { ...n, activation: { at: "2026-12-03T01:30:00Z", error: { status_code: null, error: "gone", settings: {} }, not_in_inventory: true } } : n)) };
    expect(traceReach(marked, "activation", gone)).toEqual({ send: [], skip: [] });
  });

  it("removes a job only once every node has deactivated it", () => {
    expect(canRemoveTraceJob(deactivated)).toBe(true);
    expect(canRemoveTraceJob(active)).toBe(false);
    const halfway: TraceJob = { ...active, state: "DEACTIVATED", nodes: active.nodes.map((n, i) => (i === 0 ? { ...n, deactivation: { at: "2026-12-03T02:00:00Z", error: null, not_in_inventory: false } } : n)) };
    expect(canRemoveTraceJob(halfway)).toBe(false);
    expect(canRemoveTraceJob({ ...active, nodes: [] })).toBe(false);
    // The resend of a deactivated job sends the deactivation again.
    expect(traceActionConfirmation(halfway, "resend", nodes).slice(1, 4)).toEqual([
      "The deactivation goes to 2 nodes:",
      "pcscf-2 (pcscf), now: deactivation: no answer yet",
      "cscf-1 (scscf), now: deactivation: no answer yet",
    ]);
  });

  it("describes what each node answered", () => {
    expect(describeTraceStep("activation", null)).toEqual({ text: "activation: no answer yet", ok: false });
    expect(describeTraceStep("deactivation", deactivated.nodes[0]!.deactivation)).toEqual({ text: "deactivated 2026-12-03 00:30:00 UTC", ok: true });
    expect(describeTraceStep("deactivation", deactivated.nodes[1]!.deactivation)).toEqual({
      text: "deactivation counts as done 2026-12-03 00:30:00 UTC: no longer in the inventory, so nothing was sent",
      ok: true,
    });
    expect(describeTraceStep("activation", { at: "2026-12-03T01:30:00Z", error: { status_code: null, error: "the inventory has no node pcscf-2", settings: {} }, not_in_inventory: true })).toEqual({
      text: "activation failed 2026-12-03 01:30:00 UTC: no longer in the inventory, so nothing was sent",
      ok: false,
    });
    expect(describeTraceStep("activation", { at: "2026-12-03T01:30:00Z", error: { status_code: 400, error: "list_of_interfaces: Mg", settings: {} }, not_in_inventory: false })).toEqual({
      text: "activation failed 2026-12-03 01:30:00 UTC: 400: list_of_interfaces: Mg",
      ok: false,
    });
  });

  it("gives a line for each node, its deactivation once the job is deactivated", () => {
    expect(traceNodeLines(failed)).toEqual([
      { text: "pcscf-1 (pcscf)\nactivated 2026-12-03 01:20:00 UTC", ok: true },
      { text: expect.stringMatching(/^pcscf-2 \(pcscf\)\nactivation failed 2026-12-03 01:20:05 UTC: Put .*context deadline exceeded$/), ok: false },
    ]);
    expect(traceNodeLines(deactivated).map((l) => l.text)).toEqual([
      "pcscf-1 (pcscf)\nactivated 2026-12-02 23:00:00 UTC\ndeactivated 2026-12-03 00:30:00 UTC",
      "pcscf-3 (pcscf)\nactivated 2026-12-02 23:00:00 UTC\ndeactivation counts as done 2026-12-03 00:30:00 UTC: no longer in the inventory, so nothing was sent",
      "cscf-1 (scscf)\nactivated 2026-12-02 23:00:00 UTC\ndeactivated 2026-12-03 00:30:00 UTC",
    ]);
    const just: TraceJob = { ...active, state: "DEACTIVATED" };
    expect(traceNodeLines(just)[0]).toEqual({ text: "pcscf-1 (pcscf)\nactivated 2026-12-03 01:10:00 UTC\ndeactivation: no answer yet", ok: false });
  });

  it("states the job with the nodes that have not answered its request", () => {
    expect(describeTraceJobState(active)).toBe("ACTIVE");
    expect(describeTraceJobState(failed)).toBe("ACTIVE\nnot activated on 1 of 2");
    expect(describeTraceJobState(deactivated)).toBe("DEACTIVATED");
    expect(describeTraceJobState({ ...active, state: "DEACTIVATED" })).toBe("DEACTIVATED\nnot deactivated on 3 of 3");
    expect(describeTraceRecording(failed)).toBe("MaximumWithoutVendorSpecificExtension\nGm\nfiles to the TCE at 192.0.2.67");
    expect(describeTraceRecording(active)).toContain("every interface of each role");
    expect(describeTraceJobTimes(active)).toBe("made 2026-12-03 01:10:00 UTC\nby test-operator");
    expect(describeTraceJobTimes(failed)).toBe("made 2026-12-03 01:20:00 UTC");
    expect(describeTraceJobTimes(deactivated)).toBe("made 2026-12-02 23:00:00 UTC\nby test-operator\ndeactivated 2026-12-03 00:30:00 UTC");
  });

  it("confirms a deactivation and a resend with the nodes that they reach", () => {
    const off = traceActionConfirmation(active, "deactivate", nodes);
    expect(off.slice(0, 5)).toEqual([
      "Trace job 00F110000011 of sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org",
      "The deactivation goes to 3 nodes:",
      "pcscf-1 (pcscf), now: deactivation: no answer yet",
      "pcscf-2 (pcscf), now: deactivation: no answer yet",
      "cscf-1 (scscf), now: deactivation: no answer yet",
    ]);
    expect(off.at(-1)).toMatch(/stays in the list/);
    const again = traceActionConfirmation(failed, "resend", nodes);
    expect(again[1]).toBe("The activation goes to 1 node:");
    expect(again[2]).toMatch(/^pcscf-2 \(pcscf\), now: activation failed .*context deadline exceeded$/);
    expect(traceActionConfirmation(failed, "resend", nodes.filter((n) => n.name !== "pcscf-2")).slice(1)).toEqual([
      "The activation goes to no node",
      "No longer in the inventory, so sent nothing (its activation fails): pcscf-2 (pcscf)",
    ]);
    expect(removeTraceJobConfirmation(deactivated)[1]).toBe("Every file of the job in the TCE is removed too");
  });

  it("puts a job in the list in the order of the Trace References, or leaves it to a later page", () => {
    const refs = (jobs: readonly TraceJob[]) => jobs.map((j) => j.trace_reference);
    const made = { ...active, trace_reference: "00F110000005" };
    expect(refs(upsertTraceJob([active, deactivated], made, false))).toEqual(["00F110000005", "00F110000011", "00F110000013"]);
    const later = { ...active, trace_reference: "00F1100000FF" };
    expect(refs(upsertTraceJob([active, deactivated], later, false))).toEqual(["00F110000011", "00F110000013"]);
    expect(refs(upsertTraceJob([active, deactivated], later, true))).toEqual(["00F110000011", "00F110000013", "00F1100000FF"]);
    expect(refs(upsertTraceJob([], later, true))).toEqual(["00F1100000FF"]);
    const changed = upsertTraceJob([active, failed], { ...active, state: "DEACTIVATED" }, false);
    expect(changed.map((j) => [j.trace_reference, j.state])).toEqual([
      ["00F110000011", "DEACTIVATED"],
      ["00F110000012", "ACTIVE"],
    ]);
  });

  it("shows each file with its sender and its Trace Recording Session Reference", () => {
    expect(parseTraceFileList(traceFiles).map(traceFileRow)).toEqual([
      ["PCSCF", "pcscf-1", "1", "2026-12-03 01:15:00 UTC", "9630"],
      ["SCSCF", "cscf-1", "1", "2026-12-03 01:15:00 UTC", "5120"],
      ["SCSCF", "cscf-1", "2", "2026-12-03 01:15:01 UTC", "4211"],
    ]);
  });

  it("shows each message with its time to the millisecond, who sent it to whom, and its name", () => {
    expect(parseTraceMessageList(traceMessages).map(traceMessageRow)).toEqual([
      ["2026-12-03 01:15:00.120 UTC", "Gm", "192.0.2.10:5060 (UE) → 192.0.2.20:5060 (PCSCF)", "INVITE"],
      ["2026-12-03 01:15:00.121 UTC", "Gm", "192.0.2.20:5060 (PCSCF) → 192.0.2.10:5060 (UE)", "100 Trying"],
      ["2026-12-03 01:15:00.125 UTC", "Mw", "192.0.2.20:5060 → 192.0.2.30:5060", "INVITE"],
    ]);
    expect(describeEndpoint({ address: "", type: "UE" })).toBe("UE");
    expect(describeEndpoint({ address: "", type: "" })).toBe("(no address)");
    expect(formatMilliTime("2026-12-03T10:15:00.120+09:00")).toBe("2026-12-03 01:15:00.120 UTC");
  });

  it("lists the first messages of a long recording and counts the rest", () => {
    const many = Array.from({ length: maxListed + 7 }, (_, i) => i);
    const { shown, hidden } = firstListed(many);
    expect([shown.length, shown[0], shown.at(-1), hidden]).toEqual([maxListed, 0, maxListed - 1, 7]);
    expect(firstListed([1, 2])).toEqual({ shown: [1, 2], hidden: 0 });
  });
});
