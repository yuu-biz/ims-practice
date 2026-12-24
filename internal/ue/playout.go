package ue

import (
	"time"

	"github.com/yuu-biz/ims-practice/internal/amr"
	"github.com/yuu-biz/ims-practice/internal/rtp"
)

// playoutDelay is how long the first frame of a call waits before it
// plays. A packet that takes up to this much longer than the first one
// to arrive is still in time, and so is one that another has overtaken.
const playoutDelay = 3 * packetTime

// playout is the jitter buffer of the AMR and AMR-WB frames that a call
// receives (TS 26.114 8.2): it files each frame in its place by the RTP
// timestamp, and has one frame out every 20 ms from the first on,
// whether a packet arrived or not. The timestamp counts the time of
// silence too (RFC 3550 5.1), so the places between two SID frames of
// DTX, which no packet fills, go out as NO_DATA when their time comes.
// A player that takes the frames one after the other then stays at the
// pace of the sender through every silence.
//
// A frame that comes after its time still goes out, as long as nothing
// newer has: the playout falls behind for it, by the NO_DATA that went
// out in its place. It catches up by leaving out as much of the NO_DATA
// that follows, the adaptation during comfort noise of TS 26.114 8.2.1.
//
// SIMPLIFIED: TS 26.114 8.2.2. The delay is fixed, where a terminal
// adapts it to the jitter that it measures, and a sender whose clock is
// faster than that of the UE is not caught up with: a call of the
// simulator is too short for its frames to pile up.
type playout struct {
	recorder *amr.Recorder
	source   uint32    // the SSRC whose timestamps the places follow
	first    time.Time // when the first packet arrived
	next     int       // the place that goes out next
	out      int       // how many frames went out, the pace of the playout
	heard    int       // the place after the last frame with data that went out
}

func newPlayout(c amr.Codec) *playout { return &playout{recorder: amr.NewRecorder(c)} }

// add files the frames of a packet that arrived.
func (p *playout) add(pkt rtp.Packet, payload amr.Payload, arrival time.Time) {
	switch {
	case p.first.IsZero():
		p.first, p.source = arrival, pkt.SSRC
	case pkt.SSRC != p.source:
		// The timestamps of another source start at a random value of
		// their own (RFC 3550 5.1), so its first packet takes the place of
		// the time it arrived at.
		p.source = pkt.SSRC
		p.recorder.Restart(pkt.Timestamp, int((arrival.Sub(p.first)+packetTime/2)/packetTime))
	}
	place := p.recorder.Add(pkt.Timestamp, payload)
	// The places from heard to next went out as NO_DATA. What arrived for
	// one of them goes out now, late, with all that follows it.
	for i := max(place, p.heard); i < min(p.next, place+len(payload.Frames)); i++ {
		if p.has(i) {
			p.next = i
			break
		}
	}
}

// has tells that a frame with data has arrived for a place.
func (p *playout) has(place int) bool {
	frames := p.recorder.Frames()
	return place < len(frames) && frames[place].Type != amr.NoData
}

// nextAt is when the next frame goes out.
func (p *playout) nextAt() time.Time {
	return p.first.Add(playoutDelay + time.Duration(p.out)*packetTime)
}

// due has the frames whose time has come by now go out.
func (p *playout) due(now time.Time) []amr.Frame {
	var frames []amr.Frame
	for ; !p.nextAt().After(now); p.out++ {
		for p.next < p.out && !p.has(p.next) {
			p.next++ // behind: catch up in the silence
		}
		frames = append(frames, p.take())
	}
	return frames
}

// rest has all that arrived and has not gone out yet go out, at the end
// of the call.
func (p *playout) rest() []amr.Frame {
	var frames []amr.Frame
	for p.next < len(p.recorder.Frames()) {
		frames = append(frames, p.take())
		p.out++
	}
	return frames
}

// take is the frame of the next place, NO_DATA when none arrived.
func (p *playout) take() amr.Frame {
	f := amr.Frame{Type: amr.NoData, Quality: true}
	if p.next < len(p.recorder.Frames()) {
		f = p.recorder.Frames()[p.next]
	}
	p.next++
	if f.Type != amr.NoData {
		p.heard = p.next
	}
	return f
}
