import { afterEach, describe, expect, it, vi } from "vitest";
import {
  batches,
  createBackup,
  createTraceJob,
  deactivateTraceJob,
  deleteSubscription,
  deleteTraceJob,
  fetchAlarms,
  fetchBackups,
  fetchConfiguration,
  fetchFeature,
  fetchHistory,
  fetchInventory,
  fetchState,
  fetchSubscription,
  fetchTestUsers,
  fetchTraceFile,
  fetchTraceFiles,
  fetchTraceJobs,
  fetchTraceMessages,
  HttpError,
  parseTraceFileList,
  parseTraceJob,
  parseTraceJobList,
  parseTraceMessageList,
  patchConfiguration,
  provision,
  putAckState,
  putAdministrativeState,
  putAlertingTone,
  putLogLevel,
  putSubscription,
  putTestUser,
  readStream,
  resendTraceJob,
  restoreBackup,
  rollbackChange,
  rollbackChangeSet,
  type Outcome,
  type StreamLine,
} from "../src/api.ts";
import {
  alarms,
  backup,
  changeRecord,
  failedBackup,
  featureState,
  hssConfiguration,
  impi1,
  inventory,
  ndjson,
  provisioningLines,
  refusedChange,
  restoreLines,
  rollbackConflict,
  rollbackRecord,
  state,
  subscription,
  testUsers,
  traceFiles,
  traceJob,
  traceJobDeactivated,
  traceJobFailed,
  traceJobList,
  traceMessages,
  traceTarget2,
} from "./fixtures.ts";

interface Asked {
  url: string;
  method: string;
  body: string | null;
}

// serve answers every request with status and body, and records what
// was asked.
function serve(status: number, body: string | (() => BodyInit)): Asked[] {
  const asked: Asked[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    asked.push({ url, method: init.method ?? "GET", body: typeof init.body === "string" ? init.body : null });
    return new Response(typeof body === "string" ? body : body(), { status });
  });
  return asked;
}

// chunks is a body that arrives in the pieces given, each after the one
// before has been read.
function chunks(pieces: readonly (string | Uint8Array)[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  let i = 0;
  return new ReadableStream({
    pull(controller) {
      const piece = pieces[i++];
      if (piece === undefined) {
        controller.close();
        return;
      }
      controller.enqueue(typeof piece === "string" ? encoder.encode(piece) : piece);
    },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("nodes", () => {
  it("reads the inventory", async () => {
    const asked = serve(200, JSON.stringify(inventory));
    expect((await fetchInventory()).map((n) => n.name)).toEqual(["pcscf-1", "pcscf-2", "cscf-1", "hss-1", "hss-2"]);
    expect(asked[0]?.url).toBe("/oam/v1/inventory");
  });

  it("keeps a failed node in the state, with why it failed", async () => {
    serve(200, JSON.stringify(state));
    const f = await fetchState();
    expect([f.succeeded, f.failed, f.nodes.length]).toEqual([4, 1, 5]);
    expect(f.nodes[4]).toEqual({ node: "hss-2", url: "http://hss-2:8085", result: null, error: { status_code: null, error: "no answer within 5s", settings: {} } });
    const drained = f.nodes[1]?.result?.functions[0];
    expect(drained).toMatchObject({ administrative_state: "SHUTTINGDOWN", users: 2, shutdown_deadline: "2026-11-20T09:15:00Z" });
    // A role that counts no users has none, not zero.
    expect(f.nodes[2]?.result?.functions[0]?.users).toBeNull();
    expect(f.nodes[2]?.result?.functions[1]?.users).toBe(0);
  });

  it("reads a node without functions, as Go encodes a nil slice", async () => {
    serve(200, JSON.stringify({ succeeded: 1, failed: 0, nodes: [{ node: "x", url: "http://x", result: { ...state.nodes[0]?.result, functions: null } }] }));
    expect((await fetchState({ kind: "role", role: "pcscf" })).nodes[0]?.result?.functions).toEqual([]);
  });

  it("drains a role with a timeout and the operator", async () => {
    const answer = { succeeded: 1, failed: 0, nodes: [{ node: "pcscf-1", url: "u", result: { role: "pcscf", administrative_state: "LOCKED", operational_state: "ENABLED", users: 0 } }] };
    const asked = serve(200, JSON.stringify(answer));
    const f = await putAdministrativeState({ kind: "role", role: "pcscf" }, "pcscf", "SHUTTINGDOWN", 300, "test-operator");
    expect(f.nodes[0]?.result?.administrative_state).toBe("LOCKED");
    expect(asked[0]).toEqual({
      url: "/oam/v1/roles/pcscf/administrative-state",
      method: "PUT",
      body: JSON.stringify({ administrative_state: "SHUTTINGDOWN", timeout_seconds: 300, operator: "test-operator" }),
    });
  });

  it("cancels the drain of one role of one node, without a timeout", async () => {
    const asked = serve(200, JSON.stringify({ succeeded: 0, failed: 0, nodes: [] }));
    await putAdministrativeState({ kind: "node", node: "cscf-1" }, "scscf", "UNLOCKED", 300, "");
    expect(asked[0]).toEqual({ url: "/oam/v1/nodes/cscf-1/functions/scscf/administrative-state", method: "PUT", body: '{"administrative_state":"UNLOCKED"}' });
  });

  it("sets the log level and reads the level before", async () => {
    const asked = serve(200, JSON.stringify({ succeeded: 1, failed: 0, nodes: [{ node: "pcscf-1", url: "u", result: { level: "DEBUG", previous: "INFO" } }] }));
    const f = await putLogLevel({ kind: "node", node: "pcscf-1" }, "DEBUG", "op");
    expect(f.nodes[0]?.result).toEqual({ level: "DEBUG", previous: "INFO" });
    expect(asked[0]?.url).toBe("/oam/v1/nodes/pcscf-1/log-level");
  });
});

describe("alarms", () => {
  it("reads the merged alarms, a failed node with why and the records with their node", async () => {
    const asked = serve(200, JSON.stringify(alarms));
    const a = await fetchAlarms({ cleared: null, min_severity: null });
    expect(asked[0]?.url).toBe("/oam/v1/alarms");
    expect([a.succeeded, a.failed, a.nodes.length, a.alarms.length]).toEqual([4, 1, 5, 5]);
    expect(a.nodes[4]).toMatchObject({ node: "hss-2", result: null, error: { status_code: null } });
    expect(a.nodes[2]?.result).toEqual({ instance: "cscf-1", num_of_alarm_records: 2, listed: 2, last_modification: "2026-11-20T09:01:00.099482434Z", dropped_records: 3 });
    expect(a.alarms.map((r) => [r.node, r.perceived_severity])).toEqual([
      ["pcscf-1", "CRITICAL"],
      ["cscf-1", "MAJOR"],
      ["cscf-1", "MAJOR"],
      ["pcscf-2", "WARNING"],
      ["hss-1", "CLEARED"],
    ]);
    // Go leaves out what is empty: no role for an alarm of the node, no
    // times that have not happened.
    expect(a.alarms[3]).toMatchObject({ role: "", peer: "lab:9060", alarm_changed_time: null, alarm_cleared_time: null, ack_time: null, ack_user_id: "", ack_system_id: "" });
    expect(a.alarms[1]).toMatchObject({ ack_state: "ACKNOWLEDGED", ack_time: "2026-11-20T09:05:00Z", ack_user_id: "test-operator", ack_system_id: "oam" });
    expect(a.alarms[4]).toMatchObject({ specific_problem: "store unreachable", additional_text: "", alarm_cleared_time: "2026-11-20T09:04:30Z" });
  });

  it("sends the filter as the query", async () => {
    const asked = serve(200, JSON.stringify({ succeeded: 0, failed: 0, nodes: [], alarms: null }));
    expect((await fetchAlarms({ cleared: false, min_severity: "MAJOR" })).alarms).toEqual([]);
    expect(asked[0]?.url).toBe("/oam/v1/alarms?cleared=false&min_severity=MAJOR");
  });

  it("refuses a severity that TS 28.111 does not have", async () => {
    const bad = structuredClone(alarms);
    bad.alarms[0]!.perceived_severity = "SEVERE";
    serve(200, JSON.stringify(bad));
    await expect(fetchAlarms({ cleared: null, min_severity: null })).rejects.toThrow("perceived_severity");
  });

  it("acknowledges an alarm of one node", async () => {
    const record = { ...alarms.alarms[2], node: undefined, ack_state: "ACKNOWLEDGED", ack_time: "2026-11-20T09:06:00Z", ack_user_id: "test-operator" };
    const asked = serve(200, JSON.stringify({ succeeded: 1, failed: 0, nodes: [{ node: "cscf-1", url: "http://cscf-1:8085", result: record }] }));
    const f = await putAckState("cscf-1", "a36a6dd01dd1f143", "ACKNOWLEDGED", "test-operator");
    expect(f.nodes[0]?.result).toMatchObject({ node: "cscf-1", alarm_id: "a36a6dd01dd1f143", ack_state: "ACKNOWLEDGED" });
    expect(asked[0]).toEqual({
      url: "/oam/v1/nodes/cscf-1/alarms/a36a6dd01dd1f143/ack-state",
      method: "PUT",
      body: JSON.stringify({ ack_state: "ACKNOWLEDGED", operator: "test-operator" }),
    });
  });

  it("reports the node's 404 for an alarm that left its list", async () => {
    serve(200, JSON.stringify({ succeeded: 0, failed: 1, nodes: [{ node: "hss-1", url: "u", error: { status_code: 404, error: 'no such alarm in the list: "599ee120c58fc287"' } }] }));
    const f = await putAckState("hss-1", "599ee120c58fc287", "ACKNOWLEDGED", "test-operator");
    expect(f.nodes[0]?.error).toEqual({ status_code: 404, error: 'no such alarm in the list: "599ee120c58fc287"', settings: {} });
  });
});

describe("errors", () => {
  it("reports the error body and its status", async () => {
    serve(404, JSON.stringify({ error: 'not found: no node "x" in the inventory' }) + "\n");
    const failure = fetchState({ kind: "node", node: "x" });
    await expect(failure).rejects.toEqual(new HttpError(404, 'not found: no node "x" in the inventory'));
  });

  it("keeps the settings of a rollback in conflict", async () => {
    serve(409, JSON.stringify(rollbackConflict));
    const error = await rollbackChange(changeRecord.id, { operator: "", comment: "", force: false }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(HttpError);
    expect((error as HttpError).status).toBe(409);
    expect((error as HttpError).settings).toEqual(rollbackConflict.settings);
  });

  it("takes the status as the message of an empty error", async () => {
    serve(500, JSON.stringify({ error: "" }));
    await expect(fetchInventory()).rejects.toThrow(/^500\b/);
  });

  it("takes a body that is not an ErrorBody as the message", async () => {
    serve(502, "Bad Gateway");
    await expect(fetchInventory()).rejects.toEqual(new HttpError(502, "Bad Gateway"));
  });

  it("refuses an answer of the wrong shape", async () => {
    serve(200, JSON.stringify({ succeeded: 1, failed: 0, nodes: [{ node: "a", result: { role: "pcscf", administrative_state: "DRAINING", operational_state: "ENABLED" } }] }));
    await expect(putAdministrativeState({ kind: "role", role: "pcscf" }, "pcscf", "SHUTTINGDOWN", 0, "")).rejects.toThrow(/administrative_state/);
  });
});

describe("configuration", () => {
  it("shows the configuration with its secrets as the node redacted them", async () => {
    serve(200, JSON.stringify({ succeeded: 1, failed: 0, nodes: [{ node: "hss-1", url: "u", result: hssConfiguration }] }));
    const conf = (await fetchConfiguration({ kind: "node", node: "hss-1" })).nodes[0]?.result;
    expect(conf?.configuration).toEqual(hssConfiguration.configuration);
    expect(JSON.stringify(conf?.configuration)).toContain('"k":"REDACTED"');
    expect(conf?.changeable.map((s) => s.name)).toEqual(["hss.admission", "hss.default_service_profile", "hss.test_user_service_profile"]);
  });

  it("sends a change without a generation, and reads each refused setting", async () => {
    const asked = serve(200, JSON.stringify(refusedChange));
    const f = await patchConfiguration({ kind: "role", role: "hss" }, { "hss.admission": "nobody" }, "op", "why");
    expect(asked[0]).toEqual({ url: "/oam/v1/roles/hss/config", method: "PATCH", body: '{"settings":{"hss.admission":"nobody"},"operator":"op","comment":"why"}' });
    expect(f.nodes[0]?.error).toEqual({
      status_code: 400,
      error: "1 of the settings refused, nothing changed: hss.admission",
      settings: { "hss.admission": 'admission: "nobody" is neither all nor test_users' },
    });
  });

  it("reads the history of a node, the newest first", async () => {
    const asked = serve(200, JSON.stringify({ changes: [rollbackRecord, changeRecord] }));
    const h = await fetchHistory("hss-1", 50);
    expect(asked[0]?.url).toBe("/oam/v1/nodes/hss-1/config/history?limit=50");
    expect(h.map((r) => [r.id, r.rollback_of, r.forced])).toEqual([
      [rollbackRecord.id, changeRecord.id, true],
      [changeRecord.id, "", false],
    ]);
    expect(h[1]?.change.changes).toEqual([{ name: "hss.test_user_service_profile", previous: "default", value: "trial" }]);
  });

  it("forces a rollback only when asked", async () => {
    const asked = serve(200, JSON.stringify(rollbackRecord));
    await rollbackChange(changeRecord.id, { operator: "op", comment: "", force: true });
    await rollbackChange(changeRecord.id, { operator: "", comment: "", force: false });
    expect(asked.map((a) => a.body)).toEqual(['{"operator":"op","force":true}', "{}"]);
    expect(asked[0]?.url).toBe(`/oam/v1/config/history/${changeRecord.id}/rollback`);
  });

  it("rolls back a change set node by node", async () => {
    const answer = {
      succeeded: 1,
      failed: 1,
      nodes: [
        { node: "hss-1", url: "u1", result: rollbackRecord },
        { node: "hss-2", url: "u2", error: { status_code: 409, error: rollbackConflict.error, settings: rollbackConflict.settings } },
      ],
    };
    const asked = serve(200, JSON.stringify(answer));
    const f = await rollbackChangeSet(changeRecord.change_set, { operator: "", comment: "", force: false });
    expect(asked[0]?.url).toBe(`/oam/v1/config/change-sets/${changeRecord.change_set}/rollback`);
    expect(f.nodes[1]?.error?.settings).toEqual(rollbackConflict.settings);
  });
});

describe("subscriptions", () => {
  it("escapes the private identity in the path", async () => {
    const asked = serve(200, JSON.stringify(subscription));
    const s = await fetchSubscription(impi1);
    expect(asked[0]?.url).toBe("/oam/v1/subscriptions/001010000000001%40ims.mnc001.mcc001.3gppnetwork.org");
    expect(s).toEqual({ ...subscription, server_name: "", service_profile: "" });
    expect(s.customized_alerting_tone).toEqual({ tone: "cat1", active: false });
  });

  it("replaces a subscription on a dry run and reads the outcome", async () => {
    const asked = serve(200, JSON.stringify({ private_identity: impi1, result: "updated", dry_run: true }));
    const o = await putSubscription({ private_identity: impi1, public_identities: ["tel:+12025550101"], password: "test-password" }, true);
    expect(o).toEqual({ line: 0, private_identity: impi1, result: "updated", reason: "", dry_run: true });
    expect(asked[0]?.url).toMatch(/\?dry_run=true$/);
    expect(asked[0]?.method).toBe("PUT");
  });

  it("reports the HSS's refusal of a record", async () => {
    serve(409, JSON.stringify({ error: "public identity tel:+12025550101 belongs to another subscription" }));
    await expect(putSubscription({ private_identity: impi1, public_identities: ["tel:+12025550101"], password: "p" }, false)).rejects.toHaveProperty("status", 409);
  });

  it("deletes, marks a test user and asks for a feature", async () => {
    const asked = serve(200, JSON.stringify({ private_identity: impi1, result: "deleted" }));
    expect((await deleteSubscription(impi1, false)).result).toBe("deleted");
    serve(200, JSON.stringify(subscription));
    expect((await putTestUser(impi1, true, "op")).test_user).toBe(true);
    serve(200, JSON.stringify(featureState));
    expect(await fetchFeature(impi1, "mmtel")).toEqual({ ...featureState, reason: "" });
    expect(asked[0]?.method).toBe("DELETE");
  });

  it("sets the alerting tone of a subscription and leaves the rest of it", async () => {
    const asked = serve(200, JSON.stringify({ tone: "cat1", active: true }));
    expect(await putAlertingTone(impi1, { tone: "cat1", active: true }, "op")).toEqual({ tone: "cat1", active: true });
    expect(asked[0]?.method).toBe("PUT");
    expect(asked[0]?.url).toBe("/oam/v1/subscriptions/001010000000001%40ims.mnc001.mcc001.3gppnetwork.org/customized-alerting-tone");
    expect(JSON.parse(asked[0]?.body ?? "null")).toEqual({ tone: "cat1", active: true, operator: "op" });
  });

  it("reads the test users' profiles", async () => {
    serve(200, JSON.stringify(testUsers));
    expect(await fetchTestUsers()).toEqual(testUsers);
  });
});

describe("streams", () => {
  it("gives each line as it arrives, across chunks that cut lines and characters", async () => {
    const text = ndjson(provisioningLines);
    const cut = text.indexOf("rejected") + 3;
    // "é" is two octets in UTF-8: the chunks cut it in the middle.
    const accented = new TextEncoder().encode(JSON.stringify({ error: "arrêt" }) + "\n");
    const at = accented.indexOf(0xc3) + 1;
    const seen: StreamLine[] = [];
    const body = chunks([text.slice(0, cut), text.slice(cut), accented.slice(0, at), accented.slice(at)]);
    await readStream(new Response(body), (l) => seen.push(l));
    expect(seen.map((l) => l.kind)).toEqual(["outcome", "outcome", "outcome", "outcome", "summary", "error"]);
    expect(seen[5]).toEqual({ kind: "error", error: "arrêt" });
  });

  it("handles a line before the next one has arrived", async () => {
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    const encoder = new TextEncoder();
    let sent = 0;
    const body = new ReadableStream<Uint8Array>({
      async pull(controller) {
        if (sent === 0) controller.enqueue(encoder.encode(ndjson(provisioningLines.slice(0, 1))));
        if (sent === 1) {
          await gate;
          controller.enqueue(encoder.encode(ndjson(provisioningLines.slice(1))));
        }
        if (sent === 2) controller.close();
        sent++;
      },
    });
    const seen: string[] = [];
    const done = readStream(new Response(body), (l) => {
      seen.push(l.kind);
      if (seen.length === 1) release();
    });
    await done;
    expect(seen).toEqual(["outcome", "outcome", "outcome", "outcome", "summary"]);
  });

  it("refuses a line that is none of the kinds", async () => {
    await expect(readStream(new Response('{"other": 1}\n'), () => {})).rejects.toThrow(/none of/);
    await expect(readStream(new Response("not json\n"), () => {})).rejects.toThrow(/not JSON/);
  });
});

describe("bulk provisioning", () => {
  it("cuts a source into batches of whole lines, the last without its newline too", async () => {
    const lines = Array.from({ length: 5 }, (_, i) => `{"n":${i}}`);
    const got = [];
    for await (const b of batches(chunks([lines.slice(0, 2).join("\n") + "\n{", lines.slice(2).join("\n").slice(1)]), 2, 1 << 20)) got.push(b);
    expect(got).toEqual([
      { text: `${lines[0]}\n${lines[1]}\n`, lines: 2 },
      { text: `${lines[2]}\n${lines[3]}\n`, lines: 2 },
      { text: `${lines[4]}\n`, lines: 1 },
    ]);
  });

  it("starts a new batch before one would pass the byte bound", async () => {
    const got = [];
    for await (const b of batches(chunks(["aaaa\nbbbb\ncccccccccccc\n"]), 100, 10)) got.push(b);
    expect(got.map((b) => b.text)).toEqual(["aaaa\nbbbb\n", "cccccccccccc\n"]);
  });

  it("sends the lines as they are, and counts the outcomes from the start of the file", async () => {
    // 250 lines go as a batch of 200 and one of 50; the blank line 201
    // counts as a line, as the OAM counts it.
    const lines = Array.from({ length: 250 }, (_, i) => (i === 200 ? "" : JSON.stringify({ private_identity: `00101000000${String(i).padStart(4, "0")}@${"x"}` })));
    const bodies: string[] = [];
    vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
      expect(url).toBe("/oam/v1/provisioning?dry_run=true");
      const body = String(init.body);
      bodies.push(body);
      const n = body.split("\n").length - 1;
      const answer = [];
      for (let line = 1; line <= n; line++) {
        if (body.split("\n")[line - 1] === "") continue;
        answer.push({ outcome: { line, result: line === 7 ? "rejected" : "created", reason: line === 7 ? "aka.k: want 16 octets in hexadecimal" : undefined, dry_run: true } });
      }
      const created = answer.filter((a) => a.outcome.result === "created").length;
      answer.push({ summary: { lines: n, created, rejected: answer.length - created, dry_run: true } });
      return new Response(ndjson(answer));
    });
    const outcomes: Outcome[] = [];
    const summary = await provision(chunks([lines.join("\n")]), true, (o) => outcomes.push(o));
    expect(bodies.map((b) => b.split("\n").length - 1)).toEqual([200, 50]);
    expect(bodies[0]?.startsWith(`${lines[0]}\n${lines[1]}\n`)).toBe(true);
    expect(outcomes.length).toBe(249);
    expect(outcomes.filter((o) => o.result === "rejected").map((o) => o.line)).toEqual([7, 207]);
    expect(outcomes.at(-1)?.line).toBe(250);
    expect(summary).toEqual({ lines: 250, created: 247, updated: 0, unchanged: 0, deleted: 0, rejected: 2, failed: 0, dry_run: true });
  });

  it("stops at an answer without its summary, or with an error line", async () => {
    serve(200, () => ndjson(provisioningLines.slice(0, 2)));
    await expect(provision(chunks(["{}\n"]), false, () => {})).rejects.toThrow(/before its summary/);
    serve(200, () => ndjson([{ error: "unexpected EOF" }, provisioningLines[4]]));
    await expect(provision(chunks(["{}\n"]), false, () => {})).rejects.toThrow(/unexpected EOF/);
  });

  it("sends nothing for an empty source", async () => {
    const asked = serve(200, "");
    expect((await provision(chunks([]), false, () => {})).lines).toBe(0);
    expect(asked).toEqual([]);
  });
});

describe("backups", () => {
  it("lists the backups with their steps", async () => {
    serve(200, JSON.stringify({ backups: [backup, failedBackup] }));
    const [ok, failed] = await fetchBackups();
    expect(ok).toMatchObject({ id: backup.id, state: "completed", records: { "hss.subscriptions": 2 }, bytes: 912, restores: [] });
    expect(failed?.steps[0]?.error).toMatch(/upstream failed/);
    expect(failed?.operator).toBe("");
  });

  it("streams the steps of a backup, then its manifest", async () => {
    const lines = [
      { step: { name: "export", section: "hss.subscriptions", state: "running", started: "2026-11-20T09:00:00Z" } },
      { step: backup.steps[0] },
      { step: backup.steps[1] },
      { manifest: backup },
    ];
    const asked = serve(200, () => ndjson(lines));
    const kinds: string[] = [];
    await createBackup("op", "before the trial", (l) => kinds.push(l.kind));
    expect(kinds).toEqual(["step", "step", "step", "manifest"]);
    expect(asked[0]).toEqual({ url: "/oam/v1/backups", method: "POST", body: '{"operator":"op","comment":"before the trial"}' });
  });

  it("streams a dry run of a restore", async () => {
    const asked = serve(200, () => ndjson(restoreLines));
    const seen: StreamLine[] = [];
    await restoreBackup(backup.id, true, "", (l) => seen.push(l));
    expect(asked[0]?.url).toBe(`/oam/v1/backups/${backup.id}/restore?dry_run=true`);
    expect(seen.filter((l) => l.kind === "outcome").map((l) => l.kind === "outcome" && [l.outcome.line, l.outcome.result])).toEqual([
      [2, "unchanged"],
      [3, "created"],
    ]);
    expect(seen.at(-1)).toEqual({ kind: "summary", summary: { lines: 2, created: 1, updated: 0, unchanged: 1, deleted: 0, rejected: 0, failed: 0, dry_run: true } });
  });

  it("refuses to restore a backup that did not complete", async () => {
    serve(409, JSON.stringify({ error: `conflict: backup ${failedBackup.id} is failed, not completed` }));
    await expect(restoreBackup(failedBackup.id, false, "", () => {})).rejects.toHaveProperty("status", 409);
  });
});

describe("trace jobs", () => {
  const fileName = traceFiles.files[0]!.file_name;

  it("reads a page of the jobs, with what each node answered", async () => {
    const asked = serve(200, JSON.stringify(traceJobList));
    const page = await fetchTraceJobs(null, 20);
    expect(asked[0]?.url).toBe("/oam/v1/trace-jobs?limit=20");
    expect(page.next).toBe("00F110000013");
    const [active, failed, deactivated] = page.trace_jobs;
    expect(active).toMatchObject({ trace_reference: "00F110000011", state: "ACTIVE", list_of_interfaces: [], operator: "test-operator", deactivated_at: null });
    expect(active?.nodes.map((n) => [n.node, n.role, n.activation?.error, n.deactivation])).toEqual([
      ["pcscf-1", "pcscf", null, null],
      ["pcscf-2", "pcscf", null, null],
      ["cscf-1", "scscf", null, null],
    ]);
    expect(failed?.list_of_interfaces).toEqual(["Gm"]);
    expect(failed?.operator).toBe("");
    expect(failed?.nodes[1]?.activation).toEqual({
      at: "2026-12-03T01:20:05.1Z",
      error: { status_code: null, error: expect.stringContaining("context deadline exceeded"), settings: {} },
      not_in_inventory: false,
    });
    expect(deactivated?.nodes[1]?.deactivation).toEqual({ at: "2026-12-03T00:30:00.1Z", error: null, not_in_inventory: true });
    expect(deactivated?.deactivated_at).toBe("2026-12-03T00:30:00Z");
  });

  it("asks for the page after the one before, and reads the last page without next", async () => {
    const asked = serve(200, JSON.stringify({ trace_jobs: null }));
    expect(await fetchTraceJobs("00F110000013", 20)).toEqual({ trace_jobs: [], next: null });
    expect(asked[0]?.url).toBe("/oam/v1/trace-jobs?limit=20&after=00F110000013");
  });

  it("makes a job of every interface, with the values that a job here has", async () => {
    const asked = serve(201, JSON.stringify(traceJob));
    const job = await createTraceJob({ identity: traceJob.trace_target.trace_target_value_list[0]!, depth: "Maximum", interfaces: [], operator: "test-operator" });
    expect(job.trace_reference).toBe("00F110000011");
    expect(asked[0]?.method).toBe("POST");
    expect(asked[0]?.url).toBe("/oam/v1/trace-jobs");
    expect(JSON.parse(asked[0]?.body ?? "")).toEqual({
      trace_target: { trace_target_type: "PUBLIC_ID", trace_target_value_list: [traceJob.trace_target.trace_target_value_list[0]] },
      trace_depth: "Maximum",
      triggering_events: ["SIPSESSION_STANDALONETRANSACTION"],
      job_type: "TRACE_ONLY",
      trace_reporting_format: "FILE_BASED",
      operator: "test-operator",
    });
  });

  it("makes a job of the interfaces chosen, without an operator when none is given", async () => {
    const asked = serve(201, JSON.stringify(traceJobFailed));
    await createTraceJob({ identity: traceTarget2, depth: "MaximumWithoutVendorSpecificExtension", interfaces: ["Gm"], operator: "" });
    const body = JSON.parse(asked[0]?.body ?? "") as Record<string, unknown>;
    expect(body["list_of_interfaces"]).toEqual(["Gm"]);
    expect(body["trace_depth"]).toBe("MaximumWithoutVendorSpecificExtension");
    expect("operator" in body).toBe(false);
  });

  it("reports the OAM's reason when it refuses a job", async () => {
    serve(409, JSON.stringify({ error: "conflict: trace job 00F110000011 traces sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org" }));
    await expect(createTraceJob({ identity: "x", depth: "Maximum", interfaces: [], operator: "" })).rejects.toEqual(
      new HttpError(409, "conflict: trace job 00F110000011 traces sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org"),
    );
  });

  it("deactivates and resends a job, with the operator", async () => {
    const asked = serve(200, JSON.stringify(traceJobDeactivated));
    expect((await deactivateTraceJob("00F110000013", "op")).state).toBe("DEACTIVATED");
    await resendTraceJob("00F110000013", "");
    expect(asked).toEqual([
      { url: "/oam/v1/trace-jobs/00F110000013/deactivate", method: "POST", body: '{"operator":"op"}' },
      { url: "/oam/v1/trace-jobs/00F110000013/resend", method: "POST", body: "{}" },
    ]);
  });

  it("removes a job, and reports the 409 of one that a node has not deactivated", async () => {
    const asked = serve(204, () => null as unknown as BodyInit);
    await deleteTraceJob("00F110000013");
    expect(asked[0]).toEqual({ url: "/oam/v1/trace-jobs/00F110000013", method: "DELETE", body: null });
    serve(409, JSON.stringify({ error: "conflict: trace job 00F110000011 is active; deactivate it first" }));
    await expect(deleteTraceJob("00F110000011")).rejects.toHaveProperty("status", 409);
  });

  it("lists the files of a job, and an empty list for one with none yet", async () => {
    const asked = serve(200, JSON.stringify(traceFiles));
    const files = await fetchTraceFiles("00F110000011");
    expect(asked[0]?.url).toBe("/oam/v1/trace-jobs/00F110000011/files");
    expect(files.map((f) => [f.sender_type, f.sender_name, f.trace_recording_session_reference])).toEqual([
      ["PCSCF", "pcscf-1", "1"],
      ["SCSCF", "cscf-1", "1"],
      ["SCSCF", "cscf-1", "2"],
    ]);
    expect(files[0]).toEqual(traceFiles.files[0]);
    serve(200, JSON.stringify({ files: [] }));
    expect(await fetchTraceFiles("00F110000012")).toEqual([]);
  });

  it("escapes the + of a file name in the path of its messages and of its XML", async () => {
    const asked = serve(200, JSON.stringify(traceMessages));
    const messages = await fetchTraceMessages("00F110000011", fileName);
    expect(asked[0]?.url).toBe("/oam/v1/trace-jobs/00F110000011/files/A20261203.101500%2B0900-PCSCF.pcscf-1.00F110000011.1/messages");
    expect(messages.map((m) => [m.interface, m.name, m.initiator.type, m.target.type])).toEqual([
      ["Gm", "INVITE", "UE", "PCSCF"],
      ["Gm", "100 Trying", "PCSCF", "UE"],
      ["Mw", "INVITE", "", ""],
    ]);
    expect(messages[0]?.sip).toBe(traceMessages.messages[0]?.sip);
    const xml = '<?xml version="1.0" encoding="UTF-8"?>\n<traceCollecFile/>\n';
    const fileAsked = serve(200, xml);
    expect(await (await fetchTraceFile("00F110000011", fileName)).text()).toBe(xml);
    expect(fileAsked[0]).toEqual({ url: "/oam/v1/trace-jobs/00F110000011/files/A20261203.101500%2B0900-PCSCF.pcscf-1.00F110000011.1", method: "GET", body: null });
  });

  it("escapes a Trace Reference in the path", async () => {
    const asked = serve(200, JSON.stringify({ files: [] }));
    await fetchTraceFiles("00F1/../x");
    expect(asked[0]?.url).toBe("/oam/v1/trace-jobs/00F1%2F..%2Fx/files");
  });

  it("passes on the 502 of a TCE that did not answer", async () => {
    serve(502, JSON.stringify({ error: "upstream failed: the TCE: no answer within 5s" }));
    await expect(fetchTraceMessages("00F110000011", fileName)).rejects.toEqual(new HttpError(502, "upstream failed: the TCE: no answer within 5s"));
  });
});

describe("trace answers that are refused", () => {
  const without = (o: Record<string, unknown>, key: string) => Object.fromEntries(Object.entries(o).filter(([k]) => k !== key));
  const job = traceJobDeactivated as Record<string, unknown>;

  it("refuses a job without a required attribute", () => {
    for (const key of ["trace_reference", "state", "trace_target", "trace_depth", "triggering_events", "trace_collection_entity_ip_address", "job_type", "trace_reporting_format", "created_at"]) {
      expect(() => parseTraceJob(without(job, key)), key).toThrow();
    }
    expect(() => parseTraceJob({ ...job, nodes: [without(traceJobDeactivated.nodes[0]!, "role")] })).toThrow(/role/);
    expect(() => parseTraceJob({ ...job, nodes: [{ ...traceJobDeactivated.nodes[0], deactivation: {} }] })).toThrow(/at/);
    expect(() => parseTraceJob({ ...job, nodes: [{ ...traceJobFailed.nodes[1], activation: { at: "2026-12-03T01:20:05Z", error: {} } }] })).toThrow(/error/);
  });

  it("refuses a job with an attribute of the wrong type", () => {
    expect(() => parseTraceJob({ ...job, operator: 7 })).toThrow(/operator/);
    expect(() => parseTraceJob({ ...job, nodes: {} })).toThrow(/nodes/);
    expect(() => parseTraceJob({ ...job, trace_target: { trace_target_type: "PUBLIC_ID", trace_target_value_list: "tel:+12025550103" } })).toThrow(/trace_target_value_list/);
    expect(() => parseTraceJob({ ...job, nodes: [{ ...traceJobDeactivated.nodes[1], deactivation: { at: "2026-12-03T00:30:00Z", not_in_inventory: "yes" } }] })).toThrow(/not_in_inventory/);
  });

  it("refuses a job with a value that the API does not have", () => {
    expect(() => parseTraceJob({ ...job, state: "SUSPENDED" })).toThrow(/state/);
    expect(() => parseTraceJob({ ...job, trace_depth: "Medium" })).toThrow(/trace_depth/);
    expect(() => parseTraceJob({ ...job, list_of_interfaces: ["Gm", "Cx"] })).toThrow(/list_of_interfaces/);
    expect(() => parseTraceJob({ ...job, triggering_events: ["MO_MT_CALLS"] })).toThrow(/triggering_events/);
    expect(() => parseTraceJob({ ...job, job_type: "IMMEDIATE_MDT_ONLY" })).toThrow(/job_type/);
    expect(() => parseTraceJob({ ...job, trace_reporting_format: "STREAMING" })).toThrow(/trace_reporting_format/);
    expect(() => parseTraceJob({ ...job, trace_target: { trace_target_type: "IMSI", trace_target_value_list: ["001010000000003"] } })).toThrow(/trace_target_type/);
    expect(() => parseTraceJob({ ...job, nodes: [{ ...traceJobDeactivated.nodes[0], role: "icscf" }] })).toThrow(/role/);
    expect(() => parseTraceJob({ ...job, trace_reference: "00f110000013" })).toThrow(/trace_reference/);
  });

  it("refuses a target of other than one public user identity", () => {
    expect(() => parseTraceJob({ ...job, trace_target: { trace_target_type: "PUBLIC_ID", trace_target_value_list: [] } })).toThrow(/one public user identity/);
    expect(() => parseTraceJob({ ...job, trace_target: { trace_target_type: "PUBLIC_ID", trace_target_value_list: ["tel:+12025550103", "tel:+12025550105"] } })).toThrow(/one public user identity/);
    expect(() => parseTraceJob({ ...job, triggering_events: [] })).toThrow(/triggering_events/);
  });

  it("refuses a page whose next is no Trace Reference", () => {
    expect(() => parseTraceJobList({ trace_jobs: [], next: 12 })).toThrow(/next/);
    expect(() => parseTraceJobList({ trace_jobs: [], next: "../files" })).toThrow(/next/);
    expect(() => parseTraceJobList({ trace_jobs: {} })).toThrow(/trace_jobs/);
  });

  it("refuses a file without a required attribute, of the wrong type, or with a name of no trace file", () => {
    const file = traceFiles.files[0] as Record<string, unknown>;
    for (const key of ["file_name", "start", "sender_type", "sender_name", "trace_reference", "trace_recording_session_reference", "size"]) {
      expect(() => parseTraceFileList({ files: [without(file, key)] }), key).toThrow(new RegExp(key));
    }
    expect(() => parseTraceFileList({ files: [{ ...file, size: "9630" }] })).toThrow(/size/);
    expect(() => parseTraceFileList({ files: [{ ...file, size: -1 }] })).toThrow(/size/);
    expect(() => parseTraceFileList({ files: [{ ...file, size: 1.5 }] })).toThrow(/size/);
    expect(() => parseTraceFileList({ files: [{ ...file, file_name: "../../etc/passwd" }] })).toThrow(/file_name/);
    expect(() => parseTraceFileList({ files: [{ ...file, trace_recording_session_reference: "01" }] })).toThrow(/trace_recording_session_reference/);
    expect(() => parseTraceFileList({ files: "none" })).toThrow(/files/);
  });

  it("refuses a message without a required attribute or of the wrong type", () => {
    const message = traceMessages.messages[0] as Record<string, unknown>;
    for (const key of ["interface", "name", "time", "sip"]) {
      expect(() => parseTraceMessageList({ messages: [without(message, key)] }), key).toThrow(new RegExp(key));
    }
    expect(() => parseTraceMessageList({ messages: [without(message, "initiator")] })).toThrow();
    expect(() => parseTraceMessageList({ messages: [{ ...message, target: {} }] })).toThrow(/address/);
    expect(() => parseTraceMessageList({ messages: [{ ...message, target: { address: "192.0.2.20:5060", type: 1 } }] })).toThrow(/type/);
    expect(() => parseTraceMessageList({ messages: [{ ...message, sip: ["INVITE"] }] })).toThrow(/sip/);
  });
});
