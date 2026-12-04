// Marks, on the arrows of a ladder, the copies that a trace file of the
// TCE holds. The ladder itself is built from the copies alone
// (ladder.ts) and stays as it is: this only reads, for each copy, what
// the server found of it in the files. Pure, so that the tests need no
// browser.

import type { CopyInTrace, Message, TraceFile, TraceOverlay } from "./api.ts";
import { columnLabel, type Arrow, type Ladder } from "./ladder.ts";

// One copy of an arrow and what the files hold of it.
export interface CopyMark {
  copy: Message;
  // The end of the arrow where the node that made the copy stands: the
  // sender's for a copy it sent, the receiver's for one it received. A
  // copy whose direction the server could not tell stands at the
  // sender's.
  end: "from" | "to";
  // Undefined for a copy that came after the files were read.
  trace: CopyInTrace | undefined;
}

// Whether the overlay has anything to mark: with no file, the ladder is
// drawn as it is without the overlay.
export function marksAnything(overlay: TraceOverlay | null): overlay is TraceOverlay {
  return overlay !== null && overlay.files.length > 0;
}

export function copyMarks(arrow: Arrow, overlay: TraceOverlay): CopyMark[] {
  const byId = new Map(overlay.copies.map((c) => [c.id, c]));
  return arrow.messages.map((copy) => ({
    copy,
    end: copy.direction === "recv" ? "to" : "from",
    trace: byId.get(copy.id),
  }));
}

// The text of the badge of a copy: the interface that the node recorded
// it on, with the number of files when more than one holds it, or "no
// file". A copy that came after the files were read has none.
export function badgeText(mark: CopyMark): string | null {
  if (mark.trace === undefined) return null;
  const interfaces = [...new Set(mark.trace.recorded.map((r) => r.interface))];
  if (interfaces.length === 0) return "no file";
  const times = mark.trace.recorded.length;
  return times > 1 ? `${interfaces.join("/")} ×${times}` : interfaces.join("/");
}

// The lines under the ladder: what the files cover, and what the reader
// should know about the marks.
export function overlayNotes(overlay: TraceOverlay, ladder: Ladder): string[] {
  if (overlay.files.length === 0) {
    return [
      "No trace file of the TCE covers this ladder yet.",
      ...(overlay.incomplete === "" ? [] : [overlay.incomplete]),
    ];
  }
  const copies = ladder.arrows.flatMap((a) => a.messages);
  const marked = new Map(overlay.copies.map((c) => [c.id, c]));
  const held = copies.filter((m) => (marked.get(m.id)?.recorded.length ?? 0) > 0).length;
  const files = overlay.files.length === 1 ? "1 trace file holds" : `${overlay.files.length} trace files hold`;
  const notes = [
    `${files} ${held} of the ${copies.length} copies on this ladder. The badge at the end of an arrow is that node's copy: the interface it was recorded on, or "no file".` +
      (overlay.incomplete === ""
        ? ""
        : ` The Lab did not read every file that may hold these copies, so "no file" means in none of the files that it read.`),
  ];
  const late = copies.filter((m) => !marked.has(m.id)).length;
  if (late > 0) {
    notes.push(`${late} ${late === 1 ? "copy" : "copies"} came after the files were read, and have no badge. Read the files again to mark them.`);
  }
  if (overlay.incomplete !== "") notes.push(overlay.incomplete);
  return notes;
}

// The messages of the files that no copy on the ladder is, one line
// each.
export function unmatchedLines(overlay: TraceOverlay): string[] {
  return overlay.unmatched.map(
    (m) => `${m.name} on ${m.interface}, ${m.initiator} -> ${m.target}: message ${m.index + 1} of ${m.file_name}`,
  );
}

// What the details of an arrow say of one copy: who made it, and the
// files that hold it or that none does.
export function describeCopy(mark: CopyMark, overlay: TraceOverlay): { who: string; lines: string[] } {
  const who = `${columnLabel({ host: "", node: mark.copy.node === "" ? undefined : mark.copy.node })} (${mark.copy.direction || "direction not known"})`;
  const trace = mark.trace;
  if (trace === undefined) return { who, lines: ["Came after the files were read."] };
  if (trace.recorded.length === 0) {
    return { who, lines: ["Not in a trace file.", ...(trace.reason === "" ? [] : [trace.reason])] };
  }
  const files = new Map<string, TraceFile>(overlay.files.map((f) => [f.file_name, f]));
  return {
    who,
    lines: trace.recorded.flatMap((r) => {
      const f = files.get(r.file_name);
      return [
        `Recorded on ${r.interface}: message ${r.index + 1} of ${r.file_name}`,
        ...(f === undefined
          ? []
          : [
              `Trace Reference ${f.trace_reference}, Trace Recording Session Reference ${f.trace_recording_session_reference}, sent by ${f.sender_type} ${f.sender_name}`,
            ]),
      ];
    }),
  };
}

// Reads numbers the reads of the trace files of a ladder, so that the
// page draws the answer of the latest alone: two reads may answer in
// either order. Cancelling makes every read under way stale.
export class Reads {
  private last = 0;

  begin(): number {
    this.last += 1;
    return this.last;
  }

  cancel(): void {
    this.last += 1;
  }

  latest(read: number): boolean {
    return read === this.last;
  }
}
