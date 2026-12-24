package ue

import (
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/amr"
	"github.com/yuu-biz/ims-practice/internal/rtp"
)

// arrival is an RTP packet of the tests below: frames from place on, as
// the sender counts them, that arrive late after they were sent.
type arrival struct {
	ssrc   uint32
	place  int
	late   time.Duration
	frames []amr.Frame
}

// heardFrame is a frame that went out, and when, from the time the first
// packet arrived.
type heardFrame struct {
	at    time.Duration
	frame amr.Frame
}

// playThrough has the packets arrive at p, each when it was sent plus
// what it is late, and collects what goes out until end.
func playThrough(p *playout, c amr.Codec, base map[uint32]uint32, packets []arrival, end time.Duration) []heardFrame {
	start := time.Unix(0, 0)
	var heard []heardFrame
	for now := time.Duration(0); now <= end; now += time.Millisecond {
		for _, a := range packets {
			if time.Duration(a.place)*packetTime+a.late == now {
				ts := base[a.ssrc] + uint32(a.place)*c.SamplesPerFrame()
				p.add(rtp.Packet{SSRC: a.ssrc, Timestamp: ts}, amr.Payload{Frames: a.frames}, start.Add(now))
			}
		}
		if p.first.IsZero() {
			continue
		}
		for _, f := range p.due(start.Add(now)) {
			heard = append(heard, heardFrame{now, f})
		}
	}
	return heard
}

// speechAt is a speech frame that names its place, for the tests to tell
// one from another.
func speechAt(c amr.Codec, place int) amr.Frame {
	mode := amr.FrameType(c.Modes() - 1)
	bits, _ := c.FrameBits(mode)
	data := make([]byte, (bits+7)/8)
	data[0], data[1] = byte(place>>8), byte(place)
	return amr.Frame{Type: mode, Quality: true, Data: data}
}

func placeOf(f amr.Frame) int { return int(f.Data[0])<<8 | int(f.Data[1]) }

func sidOf(c amr.Codec) amr.Frame {
	return amr.Frame{Type: c.SID(), Quality: true, Data: make([]byte, 5)}
}

// talk is a packet of speech for each place from from to to-1.
func talk(c amr.Codec, ssrc uint32, from, to int, late time.Duration) []arrival {
	var packets []arrival
	for i := from; i < to; i++ {
		packets = append(packets, arrival{ssrc, i, late, []amr.Frame{speechAt(c, i)}})
	}
	return packets
}

// silence is the packets of DTX: a SID frame every 160 ms (TS 26.093
// 5.1.2.1) and nothing in between.
func silence(c amr.Codec, ssrc uint32, from, to int) []arrival {
	var packets []arrival
	for i := from; i < to; i += 8 {
		packets = append(packets, arrival{ssrc, i, 0, []amr.Frame{sidOf(c)}})
	}
	return packets
}

func join(parts ...[]arrival) []arrival {
	var all []arrival
	for _, p := range parts {
		all = append(all, p...)
	}
	return all
}

// speechDelays is, for each speech frame that went out, how long after
// its place in the sender's time it did.
func speechDelays(c amr.Codec, heard []heardFrame) map[int]time.Duration {
	delays := map[int]time.Duration{}
	for _, h := range heard {
		if c.IsSpeech(h.frame.Type) {
			place := placeOf(h.frame)
			delays[place] = h.at - time.Duration(place)*packetTime
		}
	}
	return delays
}

// steady checks that one frame went out every 20 ms: what a player that
// takes them one after the other needs to stay on time.
func steady(t *testing.T, heard []heardFrame) {
	t.Helper()
	for i, h := range heard {
		if want := playoutDelay + time.Duration(i)*packetTime; h.at != want {
			t.Fatalf("frame %d went out at %v, want %v", i, h.at, want)
		}
	}
}

// TestPlayoutStaysOnTimeThroughDTX: the speech after a silence goes out
// as long after it was sent as the speech before it, in both codecs, and
// while the RTP timestamp wraps.
func TestPlayoutStaysOnTimeThroughDTX(t *testing.T) {
	for _, c := range []amr.Codec{amr.AMR, amr.AMRWB} {
		packets := join(talk(c, 1, 0, 20, 0), silence(c, 1, 20, 85), talk(c, 1, 85, 95, 0), silence(c, 1, 95, 160), talk(c, 1, 160, 170, 0))
		base := map[uint32]uint32{1: 0 - 90*c.SamplesPerFrame()} // wraps within the second talkspurt
		heard := playThrough(newPlayout(c), c, base, packets, 172*packetTime)
		steady(t, heard)
		delays := speechDelays(c, heard)
		if len(delays) != 40 {
			t.Errorf("%s: %d speech frames went out, want the 40 sent", c, len(delays))
		}
		for place, d := range delays {
			if d != playoutDelay {
				t.Errorf("%s: the speech of place %d went out %v after it was sent, want %v", c, place, d, playoutDelay)
			}
		}
		// Each place holds what the sender had there: a SID frame, or
		// nothing.
		for i, h := range heard {
			want := amr.NoData
			for _, a := range packets {
				if a.place == i {
					want = a.frames[0].Type
				}
			}
			if h.frame.Type != want {
				t.Errorf("%s: place %d holds a frame of type %d, want %d", c, i, h.frame.Type, want)
			}
		}
	}
}

// TestPlayoutPutsPacketsInOrder: a packet that another overtook goes out
// in its place, one that was lost leaves NO_DATA there, and one that
// comes after newer speech has gone out is only in the recording.
func TestPlayoutPutsPacketsInOrder(t *testing.T) {
	const c = amr.AMRWB
	packets := talk(c, 1, 0, 30, 0)
	packets[5].late = 45 * time.Millisecond   // after places 6 and 7
	packets[10].late = time.Hour              // lost
	packets[20].late = 150 * time.Millisecond // after place 21 has gone out
	p := newPlayout(c)
	heard := playThrough(p, c, nil, packets, 32*packetTime)
	steady(t, heard)
	for i := range 30 {
		f := heard[i].frame
		if i == 10 || i == 20 {
			if f.Type != amr.NoData {
				t.Errorf("place %d holds a frame of type %d, want NO_DATA", i, f.Type)
			}
		} else if f.Type == amr.NoData || placeOf(f) != i {
			t.Errorf("place %d holds %+v, want its own speech", i, f)
		}
	}
	if recorded := p.recorder.Frames(); placeOf(recorded[20]) != 20 || recorded[10].Type != amr.NoData {
		t.Errorf("the recording holds %+v and %+v at places 20 and 10, want the late frame and NO_DATA", recorded[20], recorded[10])
	}
}

// TestPlayoutCatchesUpInTheSilence: the packets of a talkspurt that all
// come 200 ms late go out late, and none is lost. The silence after it
// makes up for the delay, so the next talkspurt is on time.
func TestPlayoutCatchesUpInTheSilence(t *testing.T) {
	const c = amr.AMR
	const late = 200 * time.Millisecond
	packets := join(talk(c, 1, 0, 10, 0), talk(c, 1, 10, 30, late), silence(c, 1, 30, 70), talk(c, 1, 70, 80, 0))
	heard := playThrough(newPlayout(c), c, nil, packets, 82*packetTime)
	steady(t, heard)
	delays := speechDelays(c, heard)
	if len(delays) != 40 {
		t.Errorf("%d speech frames went out, want the 40 sent", len(delays))
	}
	for place, d := range delays {
		want := playoutDelay
		if place >= 10 && place < 30 {
			want = late
		}
		if d != want {
			t.Errorf("the speech of place %d went out %v after it was sent, want %v", place, d, want)
		}
	}
}

// TestPlayoutTakesANewSourceWhereItStarts: the timestamps of another
// SSRC have nothing to do with those before (RFC 3550 5.1). Its packets
// go out as they come, wherever its timestamps start.
func TestPlayoutTakesANewSourceWhereItStarts(t *testing.T) {
	const c = amr.AMRWB
	for _, base := range []uint32{0, 1 << 20, 1 << 31, 3 << 30} {
		packets := join(talk(c, 1, 0, 10, 0), silence(c, 1, 10, 20), talk(c, 2, 45, 55, 0), silence(c, 2, 55, 65), talk(c, 2, 65, 75, 0))
		p := newPlayout(c)
		heard := playThrough(p, c, map[uint32]uint32{1: 12345, 2: base}, packets, 78*packetTime)
		steady(t, heard)
		delays := speechDelays(c, heard)
		if len(delays) != 30 {
			t.Errorf("base %d: %d speech frames went out, want the 30 sent", base, len(delays))
		}
		for place, d := range delays {
			if d != playoutDelay {
				t.Errorf("base %d: the speech of place %d went out %v after it was sent, want %v", base, place, d, playoutDelay)
			}
		}
		if n := len(p.recorder.Frames()); n != 75 {
			t.Errorf("base %d: the recording holds %d places, want the 75 of the call", base, n)
		}
	}
}

// TestPlayoutTakesPacketsOfManyFrames: with a packet of 240 ms, the
// largest a=maxptime of the UE's SDP allows, the frames still go out one
// every 20 ms.
func TestPlayoutTakesPacketsOfManyFrames(t *testing.T) {
	const c = amr.AMR
	var packets []arrival
	for i := 0; i < 48; i += 12 {
		a := arrival{ssrc: 1, place: i}
		for n := range 12 {
			a.frames = append(a.frames, speechAt(c, i+n))
		}
		packets = append(packets, a)
	}
	heard := playThrough(newPlayout(c), c, nil, packets, 50*packetTime)
	steady(t, heard)
	if delays := speechDelays(c, heard); len(delays) != 48 {
		t.Errorf("%d speech frames went out, want the 48 sent", len(delays))
	}
}

// TestPlayoutEndsWithTheCall: a call may end in a silence, with nothing
// left to go out, or while its last speech still waits.
func TestPlayoutEndsWithTheCall(t *testing.T) {
	const c = amr.AMRWB
	p := newPlayout(c)
	playThrough(p, c, nil, join(talk(c, 1, 0, 10, 0), silence(c, 1, 10, 18)), 25*packetTime)
	if rest := p.rest(); len(rest) != 0 {
		t.Errorf("%d frames are left at the end of a silence, want none", len(rest))
	}
	p = newPlayout(c)
	heard := playThrough(p, c, nil, talk(c, 1, 0, 10, 0), 9*packetTime)
	rest := p.rest()
	if len(heard)+len(rest) != 10 || len(rest) == 0 || placeOf(rest[len(rest)-1]) != 9 {
		t.Errorf("%d frames went out in the call and %d at its end, want the 10 sent in all", len(heard), len(rest))
	}
}
