package agw

import (
	"bytes"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/g711"
	"github.com/yuu-biz/ims-practice/internal/mixer"
	"github.com/yuu-biz/ims-practice/internal/rtp"
	"github.com/yuu-biz/ims-practice/internal/rtptest"
	"github.com/yuu-biz/ims-practice/internal/sdp"
)

// speak sends hz as PCMU from conn to dst in packets of ptime ms, one
// every ptime ms, until stop.
func speak(conn *net.UDPConn, dst netip.AddrPort, hz float64, ptime int, stop <-chan struct{}, done *sync.WaitGroup) {
	defer done.Done()
	samples := rtptest.Tone(hz, 2*mixer.SampleRate)
	n := ptime * mixer.SampleRate / 1000
	ticker := time.NewTicker(time.Duration(ptime) * time.Millisecond)
	defer ticker.Stop()
	for i := 0; ; i++ {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		frame := make([]int16, n)
		for j := range frame {
			frame[j] = samples[(i*n+j)%len(samples)]
		}
		p := rtp.Packet{PayloadType: 0, SequenceNumber: uint16(i), Timestamp: uint32(i * n), SSRC: uint32(hz), Payload: g711.Encode(frame)}
		conn.WriteToUDPAddrPort(p.Marshal(), dst)
	}
}

// TestConferenceGivesEachTheMixOfTheOthers is TS 23.333 6.2.9.1: with a
// third termination the context mixes, and each party hears the other
// two and never itself. Party a sends packets of 10, 20 and 40 ms in
// turn, which the a=ptime and a=maxptime of the SDP let it do (RFC 8866
// 6.4 and 6.5), and b and c packets of 20 ms.
func TestConferenceGivesEachTheMixOfTheOthers(t *testing.T) {
	for _, ptime := range []int{10, 20, 40} {
		t.Run(fmt.Sprintf("a sends %d ms", ptime), func(t *testing.T) {
			mixOfTheOthers(t, map[TerminationID]int{"a": ptime, "b": mixer.Ptime, "c": mixer.Ptime})
		})
	}
}

// mixOfTheOthers is a conference of a, b and c over their sockets, in
// which each party sends packets of the length that ptime gives it.
func mixOfTheOthers(t *testing.T, ptime map[TerminationID]int) {
	r := newRelay(t, 20)
	hz := map[TerminationID]float64{"a": 400, "b": 1000, "c": 1700}
	parties := map[TerminationID]*net.UDPConn{"a": udp(t), "b": udp(t), "c": udp(t)}
	c, err := r.Add(TerminationRequest{ID: "a", Remote: addr(parties["a"])})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []TerminationID{"b", "c"} {
		if _, err := r.AddTermination(c.ID, TerminationRequest{ID: id, Remote: addr(parties[id])}); err != nil {
			t.Fatal(err)
		}
	}
	stop := make(chan struct{})
	var speaking sync.WaitGroup
	for _, view := range r.Contexts()[0].Terminations {
		speaking.Add(1)
		go speak(parties[view.ID], view.Local, hz[view.ID], ptime[view.ID], stop, &speaking)
	}
	defer speaking.Wait()
	defer close(stop)

	// Each party's socket keeps what comes while the test reads the
	// others.
	for id, conn := range parties {
		var others []float64
		for other, f := range hz {
			if other != id {
				others = append(others, f)
			}
		}
		samples := rtptest.Heard(t, conn, rtptest.PCMU, others, 30, 10*time.Second)
		for other, f := range hz {
			p := rtptest.Power(samples, f)
			switch {
			case other == id && p > 1e4:
				t.Errorf("%s hears its own %v Hz at %.0f", id, f, p)
			case other != id && p < 1e5:
				t.Errorf("%s hears %s's %v Hz at only %.0f", id, other, f, p)
			}
		}
	}
}

// conferenceOfThree is a conference context of a, b and c without
// sockets or a clock, whose ticks the test makes itself.
func conferenceOfThree() *relayContext {
	rc := &relayContext{id: "1", relay: &Relay{log: quiet()}, terms: map[TerminationID]*relayTermination{}, mix: mixer.NewConference()}
	for _, id := range []TerminationID{"a", "b", "c"} {
		rc.terms[id] = &relayTermination{id: id, ctx: rc, rtp: &channel{}, mode: SendReceive, own: newSource()}
		rc.mix.Join(string(id))
	}
	return rc
}

// speech is n samples that change from one to the next and are never
// silence, so that a test can find each of them, in its place, in what
// a party hears.
func speech(n int) []byte {
	samples := make([]int16, n)
	for i := range samples {
		samples[i] = int16(1000 + i*7919%20000)
	}
	return g711.Encode(samples)
}

// arrival is a packet of n samples of a that reaches the MRFP ms
// milliseconds into a test.
type arrival struct{ ms, n int }

// paced is the arrivals of packets that last the milliseconds of
// lengths, from from on. A party sends a packet once it has the last
// sample of it, so each packet comes as long after the one before as it
// lasts itself.
func paced(from int, lengths ...int) []arrival {
	var out []arrival
	ms := from
	for _, l := range lengths {
		ms += l
		out = append(out, arrival{ms, l * mixer.SampleRate / 1000})
	}
	return out
}

// heardOf is what b hears in a conferenceOfThree in which a's packets
// carry sent, in order, and reach the MRFP as arrivals say, and the
// ticks come every 20 ms from 5 ms on, until well after the last
// packet. Each packet that b gets has to be one of 20 ms.
func heardOf(t *testing.T, arrivals []arrival, sent []byte) []byte {
	t.Helper()
	rc := conferenceOfThree()
	a, b := rc.terms["a"], rc.terms["b"]
	var heard []byte
	next, at := 0, 0
	for ms := 0; ms < arrivals[len(arrivals)-1].ms+400; ms++ {
		for ; next < len(arrivals) && arrivals[next].ms == ms; next++ {
			n := arrivals[next].n
			a.hear((rtp.Packet{PayloadType: rtptest.PCMU, SequenceNumber: uint16(next), Timestamp: uint32(at), SSRC: 1, Payload: sent[at : at+n]}).Marshal())
			at += n
		}
		if ms%mixer.Ptime != 5 {
			continue
		}
		for _, out := range rc.mixTick(uint64(ms/mixer.Ptime + 1)) {
			if out.to != b.rtp {
				continue
			}
			p, err := rtp.Unmarshal(out.packet)
			if err != nil || len(p.Payload) != mixer.FrameSize {
				t.Fatalf("b gets %x (%v), want a packet of 20 ms", out.packet, err)
			}
			heard = append(heard, p.Payload...)
		}
	}
	if at != len(sent) {
		t.Fatalf("the arrivals carry %d samples, want the %d of sent", at, len(sent))
	}
	return heard
}

// samplesOf is what a party heard of a, without the silence. Besides
// a's samples, b hears silence: before a's first packet, after its
// last, and in a tick that finds no whole frame, since the mixer does
// not wait for the packet that would fill one.
func samplesOf(heard []byte) []byte {
	silence := g711.EncodeMuLaw(0)
	return slices.DeleteFunc(slices.Clone(heard), func(b byte) bool { return b == silence })
}

// lengthsOf is the total of samples that arrivals carry.
func lengthsOf(arrivals []arrival) int {
	n := 0
	for _, a := range arrivals {
		n += a.n
	}
	return n
}

// TestConferenceTakesEachPacketDuration is RFC 3551 4.2 and RFC 8866
// 6.5: a party may send packets of any length up to the a=maxptime of
// the SDP, 240 ms, and the mixer works on 20 ms a tick all the same. b
// hears every sample that a sent, in the order a sent them, whatever
// the length of a's packets. A packet of 10 or 30 ms fills a part of a
// frame, and the last of them leaves half a frame, which goes out with
// silence after it once a has stopped.
func TestConferenceTakesEachPacketDuration(t *testing.T) {
	for _, ptime := range []int{10, 20, 30, 40, sdp.MaxPtime} {
		t.Run(fmt.Sprintf("%d ms", ptime), func(t *testing.T) {
			arrivals := paced(0, slices.Repeat([]int{ptime}, 17)...)
			sent := speech(lengthsOf(arrivals))
			if got := samplesOf(heardOf(t, arrivals, sent)); !bytes.Equal(got, sent) {
				t.Errorf("b heard %d samples of a, want the %d that a sent, in order", len(got), len(sent))
			}
		})
	}
}

// TestConferenceKeepsEverySampleWhenThePacketsChangeLength: a party may
// change the length of its packets within the a=maxptime, as after a
// re-INVITE with another a=ptime (RFC 8866 6.4). After a packet of
// 240 ms the MRFP still holds most of it when the first packets of
// 10 ms come, each 10 ms after the one before, and it keeps all of it:
// that audio is due, not jitter.
func TestConferenceKeepsEverySampleWhenThePacketsChangeLength(t *testing.T) {
	for _, c := range []struct {
		name    string
		lengths []int
	}{
		{"240 ms then 10 ms", slices.Concat([]int{240, 240}, slices.Repeat([]int{10}, 40))},
		{"40 ms then 10 ms", slices.Concat(slices.Repeat([]int{40}, 5), slices.Repeat([]int{10}, 20))},
		{"10 ms then 40 ms", slices.Concat(slices.Repeat([]int{10}, 20), slices.Repeat([]int{40}, 5))},
	} {
		t.Run(c.name, func(t *testing.T) {
			arrivals := paced(0, c.lengths...)
			sent := speech(lengthsOf(arrivals))
			if got := samplesOf(heardOf(t, arrivals, sent)); !bytes.Equal(got, sent) {
				t.Errorf("b heard %d samples of a, want the %d that a sent, in order", len(got), len(sent))
			}
		})
	}
}

// TestConferencePadsTheTailOnceAndMixesAgain: a party that stops after
// 50 ms in packets of 10 ms leaves half a frame. It goes out once, with
// silence after it, and when the party speaks again its packets are
// mixed from the start of a frame of their own.
func TestConferencePadsTheTailOnceAndMixesAgain(t *testing.T) {
	arrivals := slices.Concat(paced(0, slices.Repeat([]int{10}, 5)...), paced(600, slices.Repeat([]int{10}, 5)...))
	sent := speech(lengthsOf(arrivals))
	heard := heardOf(t, arrivals, sent)
	if got := samplesOf(heard); !bytes.Equal(got, sent) {
		t.Fatalf("b heard %d samples of a, want the %d that a sent, in order", len(got), len(sent))
	}
	first := len(sent) / 2
	half := mixer.FrameSize / 2
	tail := bytes.Index(heard, sent[first-half:first]) + half - 1
	resumed := bytes.Index(heard, sent[first:first+mixer.FrameSize])
	silence := g711.Encode(make([]int16, half))
	switch {
	case tail%mixer.FrameSize != half-1:
		t.Errorf("the last sample before the pause is sample %d of its frame, want the last of the first half", tail%mixer.FrameSize)
	case !bytes.Equal(heard[tail+1:tail+1+half], silence):
		t.Errorf("the half frame after the last sample before the pause is %x, want silence", heard[tail+1:tail+1+half])
	case resumed%mixer.FrameSize != 0:
		t.Errorf("the first frame after the pause starts at sample %d of a frame, want 0", resumed%mixer.FrameSize)
	}
}

// TestConferenceDropsWhatABurstBringsBeyondTheJitter: packets that come
// at once after a pause in the network came late, and would keep the
// party late all the while it speaks. Of a burst of 20 packets of 20 ms,
// b hears the last, and the 40 ms before it.
func TestConferenceDropsWhatABurstBringsBeyondTheJitter(t *testing.T) {
	arrivals := slices.Repeat([]arrival{{ms: 100, n: mixer.FrameSize}}, 20)
	sent := speech(lengthsOf(arrivals))
	keep := mixer.FrameSize + heardJitter
	if got := samplesOf(heardOf(t, arrivals, sent)); !bytes.Equal(got, sent[len(sent)-keep:]) {
		t.Errorf("b heard %d samples of a, want the last %d that a sent, in order", len(got), keep)
	}
}

// TestConferenceDropsAPacketBeyondMaxptime: a packet longer than the
// a=maxptime of the SDP is not one the party may send (RFC 8866 6.5),
// and nobody hears it.
func TestConferenceDropsAPacketBeyondMaxptime(t *testing.T) {
	rc := conferenceOfThree()
	a, b := rc.terms["a"], rc.terms["b"]
	a.hear((rtp.Packet{PayloadType: rtptest.PCMU, SSRC: 1, Payload: speech(maxHeard + mixer.FrameSize)}).Marshal())
	silence := g711.Encode(make([]int16, mixer.FrameSize))
	for tick := range uint64(3) {
		for _, out := range rc.mixTick(tick + 1) {
			if p, err := rtp.Unmarshal(out.packet); out.to == b.rtp && (err != nil || !bytes.Equal(p.Payload, silence)) {
				t.Fatalf("b gets %x (%v) in tick %d, want silence", out.packet, err, tick+1)
			}
		}
	}
}

// TestConferenceOfTwoRelaysAgain: when a party leaves a conference of
// three, the two left get each other's packets as they are again.
func TestConferenceOfTwoRelaysAgain(t *testing.T) {
	r := newRelay(t, 20)
	a, b, c := udp(t), udp(t), udp(t)
	ctx, err := r.Add(TerminationRequest{ID: "a", Remote: addr(a)}, TerminationRequest{ID: "b", Remote: addr(b)}, TerminationRequest{ID: "c", Remote: addr(c)})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := readRTP(t, a, time.Second); !ok {
		t.Fatal("a conference of three sends nothing")
	}
	if _, _, err := r.SubtractTermination(ctx.ID, "c"); err != nil {
		t.Fatal(err)
	}
	// The mix that went out before the Subtract returned is all in a's
	// socket; with two terminations left the context mixes no more.
	rtptest.Queued(t, a)
	b.WriteToUDPAddrPort((rtp.Packet{PayloadType: 0, SSRC: 42, Payload: []byte("as it is")}).Marshal(), ctx.Terminations["b"].Local)
	p, ok := readRTP(t, a, time.Second)
	if !ok || p.SSRC != 42 || string(p.Payload) != "as it is" {
		t.Errorf("a got %v, %+v; want b's packet as b sent it", ok, p)
	}
}

// TestNoPacketOfASubtractedParty: a packet that the relay had read from
// the socket of a party just before the party was subtracted from a
// conference of three goes to neither of the two left, whose context
// now relays as it is. Once the Subtract has returned, nothing that the
// party sent leaves the context.
func TestNoPacketOfASubtractedParty(t *testing.T) {
	r := newRelay(t, 20)
	a, b, c := udp(t), udp(t), udp(t)
	ctx, err := r.Add(TerminationRequest{ID: "a", Remote: addr(a)}, TerminationRequest{ID: "b", Remote: addr(b)}, TerminationRequest{ID: "c", Remote: addr(c)})
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := r.context(ctx.ID)
	rc.mu.Lock()
	gone := rc.terms["c"]
	rc.mu.Unlock()
	if _, _, err := r.SubtractTermination(ctx.ID, "c"); err != nil {
		t.Fatal(err)
	}
	sent := func() map[TerminationID]uint64 {
		out := map[TerminationID]uint64{}
		for id, view := range r.Contexts()[0].Terminations {
			out[id] = view.PacketsSent
		}
		return out
	}
	before := sent()
	// What the reader of c's socket hands over after the Subtract.
	rc.receive(gone, rtpChannel, gone.rtp, (rtp.Packet{PayloadType: 0, SSRC: 42, Payload: []byte("too late")}).Marshal())
	if after := sent(); after["a"] != before["a"] || after["b"] != before["b"] {
		t.Errorf("packets sent went from %v to %v after the Subtract, want no packet of c", before, after)
	}
}

// TestMixAfterSilenceStartsATalkspurt: a conference that goes down to
// two parties stops mixing, and one that grows to three again mixes
// again from the same RTP source. Its timestamp has gone on over the
// silence, as the sampling clock did (RFC 3550 5.1), and the first
// packet after the silence has the marker set (RFC 3551 4.1).
func TestMixAfterSilenceStartsATalkspurt(t *testing.T) {
	const silence = 300 * time.Millisecond
	r := newRelay(t, 20)
	a, b, c := udp(t), udp(t), udp(t)
	ctx, err := r.Add(TerminationRequest{ID: "a", Remote: addr(a)}, TerminationRequest{ID: "b", Remote: addr(b)}, TerminationRequest{ID: "c", Remote: addr(c)})
	if err != nil {
		t.Fatal(err)
	}
	last := rtptest.Next(t, a, time.Second, "the mix of a conference of three")
	began := time.Now()
	if _, _, err := r.SubtractTermination(ctx.ID, "c"); err != nil {
		t.Fatal(err)
	}
	if queued := rtptest.Queued(t, a); len(queued) > 0 {
		last = queued[len(queued)-1]
	}
	stopped := time.Now()
	time.Sleep(silence)
	resumed := time.Now()
	if _, err := r.AddTermination(ctx.ID, TerminationRequest{ID: "c", Remote: addr(c)}); err != nil {
		t.Fatal(err)
	}
	first := rtptest.Next(t, a, time.Second, "the mix of the conference of three again")
	ended := time.Now()

	if first.SSRC != last.SSRC {
		t.Fatalf("the mix comes from SSRC %d after the silence, %d before; want one RTP source", first.SSRC, last.SSRC)
	}
	if !first.Marker {
		t.Error("the first packet after the silence has no marker")
	}
	frames := func(d time.Duration) uint32 { return uint32(d / tick) }
	advance := first.Timestamp - last.Timestamp
	// The silence lasted at least from the Subtract to the Add, and at
	// most from before the Subtract to the packet after the Add.
	if least, most := frames(resumed.Sub(stopped))*mixer.FrameSize, (frames(ended.Sub(began))+2)*mixer.FrameSize; advance < least || advance > most {
		t.Errorf("the timestamp went on by %d over the silence, want %d to %d", advance, least, most)
	}
}

// TestNoPacketOfASubtractedContext: a Subtract of the whole context
// marks it closed before it closes the sockets. A packet that the
// relay read from a socket just before, and hands over while the
// sockets are still open, is neither counted nor sent on.
func TestNoPacketOfASubtractedContext(t *testing.T) {
	r := newRelay(t, 20)
	a, b := udp(t), udp(t)
	rc := &relayContext{id: "closing", relay: r, terms: map[TerminationID]*relayTermination{}, mix: mixer.NewConference()}
	rc.mu.Lock()
	for id, conn := range map[TerminationID]*net.UDPConn{"a": a, "b": b} {
		if _, err := rc.add(TerminationRequest{ID: id, Remote: addr(conn)}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := rc.terms["a"], rc.terms["b"]
	// What Subtract does before it lets go of rc.mu and closes the
	// sockets.
	rc.closed = true
	rc.mu.Unlock()
	defer rc.close()
	rc.receive(from, rtpChannel, from.rtp, (rtp.Packet{PayloadType: 0, SSRC: 42, Payload: []byte("too late")}).Marshal())
	if got, sent := from.rtp.received.Load(), to.rtp.sent.Load(); got != 0 || sent != 0 {
		t.Errorf("the closed context counted %d packets in and sent %d on, want none", got, sent)
	}
	if p, ok := readRTP(t, b, 100*time.Millisecond); ok {
		t.Errorf("b got %+v from a context that was subtracted", p)
	}
}

// handClocked is a context of three terminations, a, b and c, towards
// the sockets of parties, whose clock does not run: the test calls step
// itself, so that it decides when each tick comes.
func handClocked(t *testing.T, r *Relay) (*relayContext, map[TerminationID]*net.UDPConn) {
	t.Helper()
	parties := map[TerminationID]*net.UDPConn{"a": udp(t), "b": udp(t), "c": udp(t)}
	rc := &relayContext{id: "hand", relay: r, terms: map[TerminationID]*relayTermination{}, mix: mixer.NewConference()}
	rc.mu.Lock()
	for _, id := range []TerminationID{"a", "b", "c"} {
		if _, err := rc.add(TerminationRequest{ID: id, Remote: addr(parties[id])}); err != nil {
			t.Fatal(err)
		}
	}
	rc.mu.Unlock()
	t.Cleanup(func() {
		rc.mu.Lock()
		rc.closed = true
		rc.mu.Unlock()
		rc.close()
	})
	return rc, parties
}

// TestTheTimestampCountsTicksNotTheTimeOfDay: the timestamp of the
// node's own media goes on by the ticks of the clock (RFC 3550 5.1),
// however late or early a tick comes. A tick in which a party gets
// nothing adds a frame however soon the next one follows, and a tick
// that comes late adds no frame of its own.
func TestTheTimestampCountsTicksNotTheTimeOfDay(t *testing.T) {
	r := newRelay(t, 20)
	rc, parties := handClocked(t, r)
	setMode := func(id TerminationID, m Mode) {
		rc.mu.Lock()
		rc.terms[id].mode = m
		rc.mu.Unlock()
	}
	next := func(what string) rtp.Packet { return rtptest.Next(t, parties["a"], time.Second, what) }

	rc.step()
	first := next("the mix of the first tick")
	setMode("a", Inactive)
	rc.step() // a gets nothing in this tick
	setMode("a", SendReceive)
	rc.step() // at once
	after := next("the mix after a tick of silence")
	if !after.Marker || after.Timestamp-first.Timestamp != 2*mixer.FrameSize {
		t.Errorf("after one tick of silence: marker %v, timestamp on by %d; want the marker and %d",
			after.Marker, after.Timestamp-first.Timestamp, 2*mixer.FrameSize)
	}

	// A new announcement starts a talkspurt in the next tick, which
	// comes 31 ms late: the frames are contiguous all the same.
	clip, _ := ramp(t, 4)
	playback, err := clip.Play(mixer.PlayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rc.mu.Lock()
	rc.terms["a"].setSignals(&Signals{Play: &Play{Announcement: "ramp"}}, playback)
	rc.mu.Unlock()
	time.Sleep(tick + 11*time.Millisecond)
	rc.step()
	played := next("the first frame of the announcement")
	if !played.Marker || played.Timestamp-after.Timestamp != mixer.FrameSize {
		t.Errorf("an announcement in the tick after the mix: marker %v, timestamp on by %d; want the marker and %d",
			played.Marker, played.Timestamp-after.Timestamp, mixer.FrameSize)
	}
}
