import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchTraceOverlay, HttpError, parseTraceOverlay, traceOverlayAvailable, type TraceOverlay } from "../src/api.ts";
import { buildLadder, type Arrow, type Ladder } from "../src/ladder.ts";
import { badgeText, copyMarks, describeCopy, marksAnything, overlayNotes, Reads, unmatchedLines } from "../src/trace-overlay.ts";
import { callCallId, callMessages, callOverlay, hosts, noTraceFile, pcscfTraceFile, scscfTraceFile } from "./fixtures.ts";

const copies = callMessages.filter((m) => m.call_id === callCallId);
const ladder = buildLadder(copies);
const overlay = callOverlay(copies);

const arrowOf = (l: Ladder, from: string, to: string, summary: string): Arrow => {
  const arrow = l.arrows.find((a) => a.from === from && a.to === to && a.summary.startsWith(summary));
  if (arrow === undefined) throw new Error(`no arrow ${summary} from ${from} to ${to}`);
  return arrow;
};

describe("the marks of the trace files on a ladder", () => {
  it("puts each copy at the end of its node, with what the files hold of it", () => {
    const invite = arrowOf(ladder, hosts.ue1, hosts.pcscf, "INVITE");
    const marks = copyMarks(invite, overlay);
    expect(marks.map((m) => [m.copy.node, m.end, badgeText(m)])).toEqual([
      ["ue", "from", "no file"],
      ["pcscf", "to", "Gm"],
    ]);
    const toSCSCF = copyMarks(arrowOf(ladder, hosts.pcscf, hosts.scscf, "INVITE"), overlay);
    expect(toSCSCF.map((m) => badgeText(m))).toEqual(["Mw", "Mw"]);
  });

  it("reads a Diameter copy, and one of a node that records no trace, as in no file", () => {
    const lir = copyMarks(arrowOf(ladder, hosts.icscf, hosts.hss, "LIR"), overlay);
    expect(lir.map((m) => [badgeText(m), m.trace?.reason])).toEqual([
      ["no file", "Here only the S-CSCF and the P-CSCF record a trace, and another node made this copy."],
      ["no file", "Here only the S-CSCF and the P-CSCF record a trace, and another node made this copy."],
    ]);
  });

  it("counts the files that hold a copy, and gives no badge to a copy that came after the files were read", () => {
    const [first] = copyMarks(arrowOf(ladder, hosts.pcscf, hosts.scscf, "INVITE"), overlay);
    if (first === undefined) throw new Error("no copy");
    const recorded = [
      { file_name: "a", index: 0, interface: "Mw" },
      { file_name: "b", index: 4, interface: "Mw" },
    ];
    const twice = { ...first, trace: { id: first.copy.id, reason: "", recorded } };
    expect(badgeText(twice)).toBe("Mw ×2");
    expect(badgeText({ ...first, trace: undefined })).toBeNull();
  });

  it("draws nothing over a ladder that no file covers", () => {
    expect(marksAnything(null)).toBe(false);
    expect(marksAnything(noTraceFile)).toBe(false);
    expect(marksAnything(overlay)).toBe(true);
    expect(overlayNotes(noTraceFile, ladder)).toEqual(["No trace file of the TCE covers this ladder yet."]);
  });

  it("says how many copies the files hold, and which came after they were read", () => {
    const held = overlay.copies.filter((c) => c.recorded.length > 0).length;
    const all = ladder.arrows.flatMap((a) => a.messages).length;
    expect(overlayNotes(overlay, ladder)[0]).toBe(
      `2 trace files hold ${held} of the ${all} copies on this ladder. The badge at the end of an arrow is that node's copy: the interface it was recorded on, or "no file".`,
    );
    const earlier = callOverlay(copies.slice(0, -2));
    expect(overlayNotes(earlier, ladder)).toContain(
      "2 copies came after the files were read, and have no badge. Read the files again to mark them.",
    );
    const cut = { ...overlay, incomplete: "33 files may hold messages of this ladder; the Lab read the 32 that start nearest to its copies." };
    const notes = overlayNotes(cut, ladder);
    expect(notes).toContain(cut.incomplete);
    expect(notes[0]).toMatch(/so "no file" means in none of the files that it read\.$/);
    expect(overlayNotes(overlay, ladder)[0]).not.toMatch(/files that it read/);
  });

  it("lists the messages of the files that no copy is", () => {
    expect(unmatchedLines(overlay)).toEqual([
      `200 OK on Mw, ${hosts.scscf}:5060 -> ${hosts.pcscf}:5060: message ${(overlay.unmatched[0]?.index ?? 0) + 1} of ${pcscfTraceFile.file_name}`,
    ]);
  });

  it("describes each copy for the details of an arrow", () => {
    const [ueCopy, pcscfCopy] = copyMarks(arrowOf(ladder, hosts.ue1, hosts.pcscf, "INVITE"), overlay);
    if (ueCopy === undefined || pcscfCopy === undefined) throw new Error("no copies");
    expect(describeCopy(pcscfCopy, overlay)).toEqual({
      who: "P-CSCF (recv)",
      lines: [
        `Recorded on Gm: message 1 of ${pcscfTraceFile.file_name}`,
        "Trace Reference 00F1102CEE64, Trace Recording Session Reference 3, sent by PCSCF pcscf",
      ],
    });
    expect(describeCopy(ueCopy, overlay)).toEqual({
      who: "UE (send)",
      lines: ["Not in a trace file.", "Here only the S-CSCF and the P-CSCF record a trace, and another node made this copy."],
    });
    const lost = copyMarks(arrowOf(ladder, hosts.scscf, hosts.icscf, "100 Trying"), overlay)[0];
    if (lost === undefined) throw new Error("no copy");
    expect(describeCopy(lost, overlay)).toEqual({ who: "S-CSCF (send)", lines: ["Not in a trace file."] });
    expect(describeCopy({ ...lost, trace: undefined }, overlay).lines).toEqual(["Came after the files were read."]);
    expect(scscfTraceFile.sender_type).toBe("SCSCF");
  });
});

describe("the reads of the trace files", () => {
  it("draws the answer of the latest read alone", () => {
    const reads = new Reads();
    const first = reads.begin();
    const second = reads.begin();
    expect([reads.latest(first), reads.latest(second)]).toEqual([false, true]);
    reads.cancel();
    expect(reads.latest(second)).toBe(false);
  });
});

describe("the overlay from the server", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("reads the answer, with a reason and the bound left out when there is none", () => {
    const parsed: TraceOverlay = parseTraceOverlay({
      files: [{ ...pcscfTraceFile, size: 7934 }],
      copies: [
        { id: 3, recorded: [{ file_name: pcscfTraceFile.file_name, index: 0, interface: "Gm" }] },
        { id: 4, recorded: [], reason: "why" },
      ],
      unmatched: [],
    });
    expect(parsed).toEqual({
      files: [pcscfTraceFile],
      copies: [
        { id: 3, recorded: [{ file_name: pcscfTraceFile.file_name, index: 0, interface: "Gm" }], reason: "" },
        { id: 4, recorded: [], reason: "why" },
      ],
      unmatched: [],
      incomplete: "",
    });
  });

  it("asks for the Call-IDs of the ladder", async () => {
    const asked: string[] = [];
    vi.stubGlobal("fetch", async (path: string) => {
      asked.push(path);
      return new Response(JSON.stringify(noTraceFile), { status: 200 });
    });
    await fetchTraceOverlay(["a@1", "b;2"]);
    expect(asked).toEqual(["/api/trace-overlay?call_id=a%401&call_id=b%3B2"]);
  });

  it("is available when the server has a TCE, and not when it answers 503", async () => {
    vi.stubGlobal("fetch", async () => new Response(JSON.stringify(noTraceFile), { status: 200 }));
    await expect(traceOverlayAvailable()).resolves.toBe(true);
    vi.stubGlobal("fetch", async () => new Response('{"error":"no TCE is configured"}', { status: 503 }));
    await expect(traceOverlayAvailable()).resolves.toBe(false);
    vi.stubGlobal("fetch", async () => new Response('{"error":"the TCE did not answer"}', { status: 502 }));
    await expect(traceOverlayAvailable()).rejects.toBeInstanceOf(HttpError);
  });
});
