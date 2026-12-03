package recorder

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// export is one recording whose time has come, which this instance has
// claimed: its end, or its guard timer, or the next attempt to send its
// file.
type export struct {
	claim kvstore.Claim
	// again is set once the export has put the recording back into the
	// time index for another attempt, which ended the claim.
	again bool
}

func (e *export) ClaimedUntil() time.Time { return e.claim.Until }

func (e *export) LogFields() []any { return []any{"kind", exportIndex, "member", e.claim.Member} }

// sweep starts the sweep of this instance and returns the function that
// stops it. Every instance claims the recordings that are due, so each
// one is exported by one instance at a time, and by another one if that
// one stops (ims.Sweep).
func (r *Recorder) sweep() (stop func()) {
	return ims.Sweep[*export]{
		Kinds: []string{exportIndex}, Interval: r.t.sweep, Lease: r.t.lease,
		Claim: func(ctx context.Context, kind string, now time.Time, lease time.Duration, limit int) ([]*export, error) {
			claims, err := r.c.ClaimDue(ctx, kind, now, lease, limit)
			exports := make([]*export, len(claims))
			for i, c := range claims {
				exports[i] = &export{claim: c}
			}
			return exports, err
		},
		Handle: r.export,
		Done: func(ctx context.Context, e *export) error {
			if e.again {
				return nil
			}
			return r.c.Done(ctx, e.claim)
		},
		Log: r.log,
	}.Start()
}

// export writes the file of one recording and sends it to the TCE. The
// steps come in an order that another instance can take up from the
// start, should this one stop at any point: the recording, read first,
// goes last.
//
// It returns the failure of the store, after which the claim runs out
// and the export starts again.
func (r *Recorder) export(ctx context.Context, e *export) error {
	n, err := nameOf(e.claim.Member)
	if err != nil {
		r.log.Warn("trace: the export index holds what no recording names", "member", e.claim.Member, "error", err.Error())
		return nil
	}
	var rec recording
	version, err := kvjson.Read(ctx, r.c, r.recordingKey(n), &rec)
	if errors.Is(err, kvstore.ErrNotFound) {
		// Exported already, or never started.
		return nil
	}
	if err != nil {
		return err
	}
	// Marked exported first, so that the writers add no more to what
	// this export reads, and count what comes late as lost.
	err = r.changeGuide(ctx, rec.CallID, func(g *guide) bool {
		i := g.index(n)
		if i < 0 || !g.Entries[i].ExportedAt.IsZero() {
			return false
		}
		g.Entries[i].ExportedAt = time.Now().UTC()
		return true
	})
	if err != nil {
		return err
	}
	messages, elements, err := r.messagesOf(ctx, n)
	if err != nil {
		return err
	}
	if len(messages) > 0 {
		if rec.FirstMessage.IsZero() {
			// The writer that stored the first message stopped before it
			// gave the recording its time.
			if rec, err = r.giveFirstMessage(ctx, n, rec, version, messages[0].Time); err != nil {
				return err
			}
		}
		again, err := r.send(ctx, e, rec, messages)
		if err != nil || again {
			return err
		}
	}
	return r.cleanUp(ctx, n, elements)
}

// messagesOf reads the messages of the recording n in the order of the
// wire, a page of its index at a time, and every element of the index:
// an element whose message is gone counts among the elements and not
// among the messages.
func (r *Recorder) messagesOf(ctx context.Context, n name) ([]message, []string, error) {
	const page = 1000
	var messages []message
	var elements []string
	for after := ""; ; {
		members, err := r.c.MembersAfter(ctx, r.messagesIndex(n), after, page)
		if err != nil {
			return nil, nil, err
		}
		for _, element := range members {
			elements = append(elements, element)
			var m message
			_, err := kvjson.Read(ctx, r.c, r.messageKey(n, element), &m)
			switch {
			case errors.Is(err, kvstore.ErrNotFound):
			case err != nil:
				return nil, nil, err
			default:
				messages = append(messages, m)
			}
		}
		if len(members) < page {
			return messages, elements, nil
		}
		after = members[len(members)-1]
	}
}

// giveFirstMessage writes at as the time of the first message of the
// recording n, which was at version, unless the recording has one by
// the time it is written.
func (r *Recorder) giveFirstMessage(ctx context.Context, n name, rec recording, version string, at time.Time) (recording, error) {
	for range maxAttempts {
		if !rec.FirstMessage.IsZero() {
			return rec, nil
		}
		rec.FirstMessage = at
		_, err := kvjson.CompareAndSwap(ctx, r.c, r.recordingKey(n), version, rec, 0)
		if !errors.Is(err, kvstore.ErrConflict) {
			return rec, err
		}
		if version, err = kvjson.Read(ctx, r.c, r.recordingKey(n), &rec); err != nil {
			return rec, err
		}
	}
	return rec, kvjson.ErrGaveUp
}

// cleanUp removes the messages of the recording n and the elements of
// its index, and then the recording. It reads the index again until it
// is empty, for a writer that added to it after the export read it;
// that writer finds the recording exported and takes its own out too,
// should it add after the last read.
func (r *Recorder) cleanUp(ctx context.Context, n name, elements []string) error {
	for len(elements) > 0 {
		for _, element := range elements {
			if err := r.c.Remove(ctx, r.messageKey(n, element)); err != nil {
				return err
			}
			if err := r.c.RemoveFromIndex(ctx, r.messagesIndex(n), element); err != nil {
				return err
			}
		}
		var err error
		if elements, err = r.c.MembersAfter(ctx, r.messagesIndex(n), "", 1000); err != nil {
			return err
		}
	}
	return r.c.Remove(ctx, r.recordingKey(n))
}

// file names and writes the file of rec, whose messages are in the
// order of the wire. The name and the file come from the store alone,
// so that every instance that exports rec, however often, writes the
// same name, and the same file from the same messages.
//
// The name takes the time of the message that was stored first, which
// the recording holds, and not that of the earliest message that is
// left: an export done again after some messages were removed keeps the
// name of the first. The file begins at the earlier of that time and the
// earliest message, since the clock of another instance may have given
// a message an earlier time than the first one stored.
func (r *Recorder) file(rec recording, messages []message) (tracefile.Name, []byte, error) {
	own := r.cfg.NE.ElementType
	n := tracefile.Name{Start: rec.FirstMessage, SenderType: own, SenderName: r.cfg.SenderName,
		TraceReference: rec.TraceReference, TraceRecordingSessionReference: rec.Reference}
	if err := n.Validate(); err != nil {
		return n, nil, err
	}
	begin := rec.FirstMessage
	if messages[0].Time.Before(begin) {
		begin = messages[0].Time
	}
	f := tracefile.File{SenderType: own, BeginTime: begin,
		Session: tracefile.TraceRecordingSession{Reference: rec.Reference, Start: rec.Started, TraceReference: rec.TraceReference}}
	for _, m := range messages {
		// The node knows its own type, and not that of the node at the
		// other end.
		initiator := tracefile.Endpoint{Address: m.Source.String()}
		target := tracefile.Endpoint{Address: m.Destination.String()}
		if m.Sent {
			initiator.Type = own
		} else {
			target.Type = own
		}
		f.Session.Messages = append(f.Session.Messages, tracefile.Message{
			Interface: string(m.Interface), Time: m.Time, Initiator: initiator, Target: target, Raw: m.Raw})
	}
	body, err := tracefile.Encode(f)
	return n, body, err
}

// send writes the file of rec and sends it to the TCE of its Trace
// Session. It reports whether the recording waits for another attempt,
// and returns the failure of the store; for anything else the recording
// is done with.
//
// The first digit of the reply decides (RFC 959 4.2): 2 is a file that
// the TCE has, 5 one that it will not take however often it is sent. A
// 4, or no reply, is tried again later, a few times.
//
// SIMPLIFIED: TS 32.422 4.12, TS 32.421 5.3.1. A Trace Recording Session
// that fails to start, and a file that is dropped, reach the TCE in no
// Trace failure notification file: they show in the metrics and the log
// of the node alone.
func (r *Recorder) send(ctx context.Context, e *export, rec recording, messages []message) (bool, error) {
	role := r.cfg.NE.Role
	n, body, err := r.file(rec, messages)
	if err != nil {
		// No attempt can do better than this one.
		r.log.Error("trace: the file of a recording cannot be written, and is dropped", "recording", rec.String(), "error", err.Error())
		return false, nil
	}
	tce := netip.AddrPortFrom(rec.TraceCollectionEntityIPAddress, r.cfg.FTPPort)
	// The send has two thirds of the claim, so that it ends within the
	// claim, however slow the TCE, and leaves the store the rest to clean
	// up in. Another instance claims the export only once the claim has
	// run out, so no two sends of one file run at once.
	sendCtx, cancel := context.WithDeadline(ctx, e.claim.Until.Add(-r.t.lease/3))
	defer cancel()
	sendErr := r.upload(sendCtx, tce.String(), n.String(), body)
	var refused *ftp.Error
	switch {
	case sendErr == nil:
		r.counted.sent.Inc(role)
		r.log.Info("trace: file sent", "file", n.String(), "tce", tce.String(), "messages", len(messages))
		return false, nil
	case errors.As(sendErr, &refused) && refused.Reply.Code/100 == 5:
		r.counted.failed.Inc(role, replyPermanent)
		r.log.Warn("trace: the TCE refused the file, which is dropped", "file", n.String(), "tce", tce.String(), "error", sendErr.Error())
		return false, nil
	case errors.As(sendErr, &refused) && refused.Reply.Code/100 == 4:
		r.counted.failed.Inc(role, replyTransient)
	case errors.As(sendErr, &refused):
		r.counted.failed.Inc(role, replyUnexpected)
	default:
		r.counted.failed.Inc(role, replyNone)
	}
	failures := rec.Retries + 1
	if failures >= sends {
		r.log.Warn("trace: the file could not be sent and is dropped", "file", n.String(), "tce", tce.String(),
			"attempts", failures, "error", sendErr.Error())
		return false, nil
	}
	wait := r.t.firstWait << (failures - 1)
	_, err = kvjson.Modify(ctx, r.c, r.recordingKey(rec.name), func(recording) time.Duration { return 0 }, func(held *recording) error {
		held.Retries = failures
		return nil
	})
	if err != nil {
		return false, err
	}
	if err := r.c.WriteDue(ctx, exportIndex, rec.member(), time.Now().Add(wait)); err != nil {
		return false, err
	}
	e.again = true
	r.log.Info("trace: the file could not be sent; it goes again", "file", n.String(), "tce", tce.String(),
		"attempt", failures, "in", wait.String(), "error", sendErr.Error())
	return true, nil
}

// upload logs in to the FTP server at address, stores file under name,
// and quits, all within ctx.
func (r *Recorder) upload(ctx context.Context, address, name string, file []byte) error {
	c, err := ftp.DialContext(ctx, address, r.t.ftpTimeout)
	if err != nil {
		return err
	}
	if err := c.Login(r.cfg.FTPUser, r.cfg.FTPPassword); err != nil {
		c.Quit()
		return err
	}
	if err := c.Store(name, file); err != nil {
		c.Quit()
		return err
	}
	if err := c.Quit(); err != nil {
		// The file is there: STOR has ended in 226.
		r.log.Info("trace: QUIT got no 221 after the file was stored", "file", name, "error", err.Error())
	}
	return nil
}

func (rec recording) String() string {
	return fmt.Sprintf("%s (%s %d)", rec.name, rec.Method, rec.CSeq)
}
