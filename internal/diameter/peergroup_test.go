package diameter

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
)

// farmHost names one instance of the HSS server farm, as the
// configuration of a farm does: an Origin-Host per instance.
func farmHost(i int) string { return fmt.Sprintf("hss-%d.%s", i, realm) }

// openFarmPeer starts an HSS instance with handler and connects node to
// it, with the connection open by the time it returns.
func openFarmPeer(t *testing.T, node *Node, logs *logBuffer, host string, handler Handler) *Peer {
	t.Helper()
	hssNode, _ := newTestNode(host, testTimers)
	hssNode.Handle(handler)
	server, err := hssNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	peer := node.Connect(PeerConfig{Address: server.Addr(), OriginHost: host})
	t.Cleanup(peer.Stop)
	waitForLog(t, logs, fields{"msg": "peer state", "peer": host, "to": "I-Open (OKAY)"})
	return peer
}

// deadFarmPeer is a peer of an instance that is not there: nothing
// listens on the address, so the connection never opens.
func deadFarmPeer(t *testing.T, node *Node, host string) *Peer {
	t.Helper()
	peer := node.Connect(PeerConfig{Address: "127.0.0.1:1", OriginHost: host})
	t.Cleanup(peer.Stop)
	return peer
}

// answering is the handler of the instance named host: it answers
// result and hands the test every request it saw. A protocol error,
// such as DIAMETER_TOO_BUSY, goes in an answer with the E bit, as RFC
// 6733 7.1.3 has it.
func answering(host string, result uint32) (Handler, chan *diam.Message) {
	seen := make(chan *diam.Message, 4)
	return func(req *diam.Message) *diam.Message {
		seen <- req
		if result/1000 == 3 {
			return ProtocolErrorAnswer(Identity{OriginHost: host, OriginRealm: realm}, req, result)
		}
		ans := req.Answer(result)
		ans.NewAVP(avp.OriginHost, avp.Mbit, 0, datatype.DiameterIdentity(host))
		return ans
	}, seen
}

func requestSeen(t *testing.T, seen chan *diam.Message) *diam.Message {
	t.Helper()
	select {
	case m := <-seen:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("the instance saw no request")
		return nil
	}
}

func retransmitted(m *diam.Message) bool {
	return m.Header.CommandFlags&diam.RetransmittedFlag != 0
}

// An instance that is not there never had the request, so the next
// instance gets a first attempt and not a retransmission.
func TestPeerGroupSendsToTheFirstOpenPeer(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	handler, seen := answering(farmHost(2), DiameterSuccess)
	group, _ := countingGroup(t,
		deadFarmPeer(t, node, farmHost(1)),
		openFarmPeer(t, node, logs, farmHost(2), handler),
	)

	answer, err := group.Request(t.Context(), testRequest(node))
	if err != nil {
		t.Fatal(err)
	}
	if originHost(answer) != farmHost(2) {
		t.Errorf("the answer came from %q", originHost(answer))
	}
	if got := requestSeen(t, seen); retransmitted(got) {
		t.Error("T flag set on a request that no other instance had")
	}
}

// RFC 6733 5.5.4: a request that got no answer goes to another peer
// with the T flag set, keeping the End-to-End Identifier that tells the
// receiver it is a duplicate.
func TestPeerGroupFailsOverWhenThePeerDoesNotAnswer(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	silent, silentSeen := answering(farmHost(1), DiameterSuccess)
	release := make(chan struct{})
	defer close(release)
	blocking := func(req *diam.Message) *diam.Message {
		answer := silent(req)
		<-release
		return answer
	}
	handler, seen := answering(farmHost(2), DiameterSuccess)
	group, _ := countingGroup(t,
		openFarmPeer(t, node, logs, farmHost(1), blocking),
		openFarmPeer(t, node, logs, farmHost(2), handler),
	)

	if _, err := group.Request(t.Context(), testRequest(node)); err != nil {
		t.Fatal(err)
	}
	first, second := requestSeen(t, silentSeen), requestSeen(t, seen)
	if retransmitted(first) {
		t.Error("T flag set on the first attempt")
	}
	if !retransmitted(second) {
		t.Error("T flag not set on the retransmission")
	}
	if first.Header.EndToEndID != second.Header.EndToEndID {
		t.Errorf("End-to-End Identifier 0x%08x then 0x%08x; a retransmission keeps it",
			first.Header.EndToEndID, second.Header.EndToEndID)
	}
	if first.Header.HopByHopID == second.Header.HopByHopID {
		t.Error("the two connections used one Hop-by-Hop Identifier")
	}
	waitForLog(t, logs, fields{"msg": "failover", "peer": farmHost(1), "next_peer": farmHost(2)})
}

// RFC 6733 7.1.3: DIAMETER_TOO_BUSY is an answer from an instance that
// is up and cannot serve the request, and tells its sender to try
// another. That instance did not take the request, and the answer is an
// error answer, after which the T flag must not be set (RFC 6733 3): the
// next instance gets the request as a new one, with an End-to-End
// Identifier of its own.
func TestPeerGroupFailsOverOnTooBusy(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	busy, busySeen := answering(farmHost(1), DiameterTooBusy)
	handler, seen := answering(farmHost(2), DiameterSuccess)
	group, _ := countingGroup(t,
		openFarmPeer(t, node, logs, farmHost(1), busy),
		openFarmPeer(t, node, logs, farmHost(2), handler),
	)

	answer, err := group.Request(t.Context(), testRequest(node))
	if err != nil {
		t.Fatal(err)
	}
	if got := resultCode(answer); got != DiameterSuccess {
		t.Errorf("Result-Code = %d, want %d", got, DiameterSuccess)
	}
	first, second := requestSeen(t, busySeen), requestSeen(t, seen)
	if retransmitted(second) {
		t.Errorf("T flag set after a DIAMETER_TOO_BUSY answer (flags %#x)", second.Header.CommandFlags)
	}
	if first.Header.EndToEndID == second.Header.EndToEndID {
		t.Errorf("End-to-End Identifier 0x%08x again on a request sent as a new one", second.Header.EndToEndID)
	}
}

// Once an attempt went out and got no answer, the instance may have
// taken the request, and every attempt after it is a possible duplicate
// of that one: it carries the T flag and the End-to-End Identifier of
// that attempt (RFC 6733 3, 5.5.4), whether a DIAMETER_TOO_BUSY comes in
// between or before.
func TestPeerGroupRetransmitsTheAttemptThatGotNoAnswer(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	silent := func(host string) (Handler, chan *diam.Message) {
		answer, seen := answering(host, DiameterSuccess)
		return func(req *diam.Message) *diam.Message {
			m := answer(req)
			<-release
			return m
		}, seen
	}
	for _, tc := range []struct {
		name string
		// silentFirst puts the instance that does not answer before the
		// one that answers DIAMETER_TOO_BUSY.
		silentFirst bool
	}{{"no answer, then too busy", true}, {"too busy, then no answer", false}} {
		t.Run(tc.name, func(t *testing.T) {
			node, logs := newTestNode(scscf, testTimers)
			quiet, quietSeen := silent(farmHost(1))
			busy, busySeen := answering(farmHost(2), DiameterTooBusy)
			handler, seen := answering(farmHost(3), DiameterSuccess)
			quietPeer := openFarmPeer(t, node, logs, farmHost(1), quiet)
			busyPeer := openFarmPeer(t, node, logs, farmHost(2), busy)
			peers := []*Peer{busyPeer, quietPeer}
			if tc.silentFirst {
				peers = []*Peer{quietPeer, busyPeer}
			}
			group, _ := countingGroup(t, append(peers, openFarmPeer(t, node, logs, farmHost(3), handler))...)

			if _, err := group.Request(t.Context(), testRequest(node)); err != nil {
				t.Fatal(err)
			}
			unanswered, tooBusy, last := requestSeen(t, quietSeen), requestSeen(t, busySeen), requestSeen(t, seen)
			if retransmitted(unanswered) {
				t.Error("T flag set on the attempt that got no answer, which no instance had taken before")
			}
			if !retransmitted(last) || last.Header.EndToEndID != unanswered.Header.EndToEndID {
				t.Errorf("last attempt: T flag %v, End-to-End Identifier 0x%08x; want the T flag and 0x%08x of the attempt that got no answer",
					retransmitted(last), last.Header.EndToEndID, unanswered.Header.EndToEndID)
			}
			// The attempt that got DIAMETER_TOO_BUSY is a retransmission
			// of the one that got no answer when it came after it.
			if tc.silentFirst && (!retransmitted(tooBusy) || tooBusy.Header.EndToEndID != unanswered.Header.EndToEndID) {
				t.Errorf("the request to the busy instance: T flag %v, End-to-End Identifier 0x%08x; want the T flag and 0x%08x",
					retransmitted(tooBusy), tooBusy.Header.EndToEndID, unanswered.Header.EndToEndID)
			}
			if !tc.silentFirst && retransmitted(tooBusy) {
				t.Error("T flag set on the first attempt")
			}
		})
	}
}

// With every instance busy the caller gets the DIAMETER_TOO_BUSY, not
// an error: the group reached the farm and the farm said no.
func TestPeerGroupReturnsTooBusyWhenEveryPeerIsBusy(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	first, _ := answering(farmHost(1), DiameterTooBusy)
	second, _ := answering(farmHost(2), DiameterTooBusy)
	group, _ := countingGroup(t,
		openFarmPeer(t, node, logs, farmHost(1), first),
		openFarmPeer(t, node, logs, farmHost(2), second),
	)

	answer, err := group.Request(t.Context(), testRequest(node))
	if err != nil {
		t.Fatal(err)
	}
	if got := resultCode(answer); got != DiameterTooBusy {
		t.Errorf("Result-Code = %d, want %d", got, DiameterTooBusy)
	}
}

// DIAMETER_UNABLE_TO_DELIVER is an answer that arrived, so it is the
// group's answer: the instance is there and says the request got no
// further.
func TestPeerGroupKeepsAnAnswerThatIsNotTooBusy(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	refusing, _ := answering(farmHost(1), DiameterUnableToDeliver)
	handler, seen := answering(farmHost(2), DiameterSuccess)
	group, _ := countingGroup(t,
		openFarmPeer(t, node, logs, farmHost(1), refusing),
		openFarmPeer(t, node, logs, farmHost(2), handler),
	)

	answer, err := group.Request(t.Context(), testRequest(node))
	if err != nil {
		t.Fatal(err)
	}
	if got := resultCode(answer); got != DiameterUnableToDeliver {
		t.Errorf("Result-Code = %d, want %d", got, DiameterUnableToDeliver)
	}
	select {
	case <-seen:
		t.Error("the second instance saw the request")
	default:
	}
}

// RFC 6733 5.5.4: a request whose Destination-Host names a peer has a
// fixed destination, so no other peer of the group can take it over.
// The Cx requests of a registration the HSS already knows name the
// instance that answered the MAR (TS 29.228 Table 6.1.2.1), and those
// are the requests that cannot fail over.
func TestPeerGroupKeepsToTheDestinationHost(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	first, firstSeen := answering(farmHost(1), DiameterSuccess)
	second, secondSeen := answering(farmHost(2), DiameterSuccess)
	group, _ := countingGroup(t,
		openFarmPeer(t, node, logs, farmHost(1), first),
		openFarmPeer(t, node, logs, farmHost(2), second),
	)

	// A request for the second instance goes there, not to the first,
	// which the group would otherwise have tried first.
	answer, err := group.Request(t.Context(), addressedTo(testRequest(node), farmHost(2)))
	if err != nil {
		t.Fatal(err)
	}
	if originHost(answer) != farmHost(2) {
		t.Errorf("the answer came from %q, want the instance the request named", originHost(answer))
	}
	requestSeen(t, secondSeen)
	select {
	case <-firstSeen:
		t.Error("the request reached an instance it did not name")
	default:
	}

	// No peer of the group is that host, so there is nowhere to send it.
	_, err = group.Request(t.Context(), addressedTo(testRequest(node), farmHost(3)))
	if !errors.Is(err, ErrPeerUnavailable) {
		t.Errorf("a request for a host the group does not hold: %v, want ErrPeerUnavailable", err)
	}
}

// A configuration may name one host at several addresses: RFC 6733 2.1
// allows a connection to each process of a peer that runs several, and
// 6.3 lets one Origin-Host resolve to several addresses. A request whose
// Destination-Host names that host goes over a connection of it that is
// open, and to no other host while none is. RequestOnce chooses its
// peer the way Request does.
func TestPeerGroupSendsToAnOpenConnectionOfTheDestinationHost(t *testing.T) {
	for _, send := range []struct {
		name    string
		request func(*PeerGroup, context.Context, *diam.Message) (*diam.Message, error)
	}{
		{"Request", (*PeerGroup).Request},
		{"RequestOnce", (*PeerGroup).RequestOnce},
	} {
		t.Run(send.name, func(t *testing.T) {
			node, logs := newTestNode(scscf, testTimers)
			named, namedSeen := answering(farmHost(1), DiameterSuccess)
			other, otherSeen := answering(farmHost(2), DiameterSuccess)
			namedOpen := openFarmPeer(t, node, logs, farmHost(1), named)
			group, _ := countingGroup(t,
				deadFarmPeer(t, node, farmHost(1)),
				openFarmPeer(t, node, logs, farmHost(2), other),
				namedOpen,
			)

			// Without a Destination-Host any host may take the request, and
			// the first open connection, of the second host, does.
			answer, err := send.request(group, t.Context(), testRequest(node))
			if err != nil {
				t.Fatal(err)
			}
			if originHost(answer) != farmHost(2) {
				t.Errorf("a request without a Destination-Host was answered by %q, want the first open connection", originHost(answer))
			}
			requestSeen(t, otherSeen)

			// With one, it passes over the open connection of the other host
			// for the open connection of the host it names.
			answer, err = send.request(group, t.Context(), addressedTo(testRequest(node), farmHost(1)))
			if err != nil {
				t.Fatalf("a request for a host with an open connection: %v", err)
			}
			if originHost(answer) != farmHost(1) {
				t.Errorf("the request for %q was answered by %q", farmHost(1), originHost(answer))
			}
			if retransmitted(requestSeen(t, namedSeen)) {
				t.Error("T flag set on a request that the closed connection never took")
			}

			// With no connection of that host open, there is nowhere to send
			// it: the other host does not take it over.
			namedOpen.Stop()
			_, err = send.request(group, t.Context(), addressedTo(testRequest(node), farmHost(1)))
			if !errors.Is(err, ErrPeerUnavailable) {
				t.Errorf("a request for a host with no open connection: %v, want ErrPeerUnavailable", err)
			}
			select {
			case m := <-otherSeen:
				t.Errorf("a host that the request did not name got it: %v", m.Header)
			default:
			}
		})
	}
}

// A relay agent sends a request on to the host that its Destination-Host
// names (RFC 6733 6.1.5, 6.1.6), so a request for a host that the
// group does not hold goes to a peer that advertised the Relay
// Application Id, and one for a host that the group holds goes to that
// host first.
func TestPeerGroupSendsAnAddressedRequestToARelay(t *testing.T) {
	const relayHost = "dea." + realm
	node, logs := newTestNode(scscf, testTimers)
	relayHandler, relaySeen := answering(relayHost, DiameterSuccess)
	relayNode, _ := newRelayNode(relayHost)
	relayNode.Handle(relayHandler)
	relayServer, err := relayNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(relayServer.Stop)
	toRelay := node.Connect(PeerConfig{Address: relayServer.Addr(), OriginHost: relayHost})
	t.Cleanup(toRelay.Stop)
	waitForLog(t, logs, fields{"msg": "peer state", "peer": relayHost, "to": "I-Open (OKAY)"})
	first, firstSeen := answering(farmHost(1), DiameterSuccess)
	group, _ := countingGroup(t, toRelay, openFarmPeer(t, node, logs, farmHost(1), first))

	answer, err := group.Request(t.Context(), addressedTo(testRequest(node), "ipsmgw.other.example"))
	if err != nil {
		t.Fatal(err)
	}
	if originHost(answer) != relayHost {
		t.Errorf("the request for a host of no peer was answered by %q, want the relay", originHost(answer))
	}
	requestSeen(t, relaySeen)

	answer, err = group.Request(t.Context(), addressedTo(testRequest(node), farmHost(1)))
	if err != nil {
		t.Fatal(err)
	}
	if originHost(answer) != farmHost(1) {
		t.Errorf("the request for a peer of the group was answered by %q, want that peer", originHost(answer))
	}
	requestSeen(t, firstSeen)
}

// addressedTo gives request a Destination-Host, as the S-CSCF does once
// it knows which instance of the HSS serves the user.
func addressedTo(request *diam.Message, host string) *diam.Message {
	request.NewAVP(avp.DestinationHost, avp.Mbit, 0, datatype.DiameterIdentity(host))
	return request
}

// The attempts share one Answer timer, so that a request costs the
// caller the same however many instances the group holds: two silent
// instances together take what one takes, not twice as long.
func TestPeerGroupSharesOneAnswerTimerAcrossTheAttempts(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	release := make(chan struct{})
	defer close(release)
	silent := func(host string) Handler {
		answer, _ := answering(host, DiameterSuccess)
		return func(req *diam.Message) *diam.Message {
			m := answer(req)
			<-release
			return m
		}
	}
	group, _ := countingGroup(t,
		openFarmPeer(t, node, logs, farmHost(1), silent(farmHost(1))),
		openFarmPeer(t, node, logs, farmHost(2), silent(farmHost(2))),
	)

	start := time.Now()
	if _, err := group.Request(t.Context(), testRequest(node)); err == nil {
		t.Fatal("two silent instances answered")
	}
	if took := time.Since(start); took > testTimers.Answer*3/2 {
		t.Errorf("two silent instances took %v; the attempts share one Answer timer of %v", took, testTimers.Answer)
	}
}

func TestPeerGroupWithoutAnOpenPeerFailsFast(t *testing.T) {
	node, _ := newTestNode(scscf, testTimers)
	group, _ := countingGroup(t, deadFarmPeer(t, node, farmHost(1)), deadFarmPeer(t, node, farmHost(2)))

	start := time.Now()
	_, err := group.Request(t.Context(), testRequest(node))
	if !errors.Is(err, ErrPeerUnavailable) {
		t.Fatalf("err = %v, want ErrPeerUnavailable", err)
	}
	if time.Since(start) > testTimers.Answer/2 {
		t.Errorf("took %v; no attempt reached a connection", time.Since(start))
	}
}

// A group is available while one of its peers has an open connection,
// and no longer once that one is gone.
func TestPeerGroupIsAvailableWhileAPeerIsOpen(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	dead, _ := countingGroup(t, deadFarmPeer(t, node, farmHost(1)))
	if dead.Available() {
		t.Error("a group whose peer never connected is available")
	}
	handler, _ := answering(farmHost(2), DiameterSuccess)
	open := openFarmPeer(t, node, logs, farmHost(2), handler)
	group, _ := countingGroup(t, deadFarmPeer(t, node, farmHost(3)), open)
	if !group.Available() {
		t.Error("a group with an open peer is not available")
	}
	open.Stop()
	if group.Available() {
		t.Error("a group is available after its open peer stopped")
	}
}

func TestEmptyPeerGroupHasNowhereToSend(t *testing.T) {
	node, _ := newTestNode(scscf, testTimers)
	empty, _ := countingGroup(t)
	if _, err := empty.Request(t.Context(), testRequest(node)); !errors.Is(err, ErrPeerUnavailable) {
		t.Fatalf("err = %v, want ErrPeerUnavailable", err)
	}
}

// RequestOnce gives the peer that took the request the whole Answer
// timer: an answer that comes after more than half of it, when Request
// would have sent a copy to the second peer, still comes back, and the
// second peer sees nothing.
func TestPeerGroupRequestOnceWaitsTheWholeTimerForOnePeer(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	answer, slowSeen := answering(farmHost(1), DiameterSuccess)
	slow := func(req *diam.Message) *diam.Message {
		m := answer(req)
		time.Sleep(testTimers.Answer * 7 / 10)
		return m
	}
	handler, seen := answering(farmHost(2), DiameterSuccess)
	group, _ := countingGroup(t,
		openFarmPeer(t, node, logs, farmHost(1), slow),
		openFarmPeer(t, node, logs, farmHost(2), handler),
	)

	got, err := group.RequestOnce(t.Context(), testRequest(node))
	if err != nil {
		t.Fatalf("the slow peer's answer did not come: %v", err)
	}
	if resultCode(got) != DiameterSuccess {
		t.Errorf("Result-Code = %d, want %d", resultCode(got), DiameterSuccess)
	}
	if retransmitted(requestSeen(t, slowSeen)) {
		t.Error("T flag set on the only attempt")
	}
	select {
	case m := <-seen:
		t.Errorf("the second peer got %v", m.Header)
	default:
	}
}

// RequestOnce goes on to the next peer only when the request did not go
// out: past a peer whose connection is not open, and not past one that
// answered DIAMETER_TOO_BUSY or did not answer at all.
func TestPeerGroupRequestOnceGoesOnOnlyWhenNothingWentOut(t *testing.T) {
	node, logs := newTestNode(scscf, testTimers)
	handler, seen := answering(farmHost(2), DiameterSuccess)
	group, _ := countingGroup(t,
		deadFarmPeer(t, node, farmHost(1)),
		openFarmPeer(t, node, logs, farmHost(2), handler),
	)
	if got, err := group.RequestOnce(t.Context(), testRequest(node)); err != nil || resultCode(got) != DiameterSuccess {
		t.Fatalf("past a peer that is not open: %v", err)
	}
	if retransmitted(requestSeen(t, seen)) {
		t.Error("T flag set on a request that went out once")
	}

	release := make(chan struct{})
	defer close(release)
	for i, tc := range []struct {
		name string
		// silent keeps the first peer from answering.
		silent bool
	}{{"too busy", false}, {"no answer", true}} {
		first, second := farmHost(3+2*i), farmHost(4+2*i)
		busy, busySeen := answering(first, DiameterTooBusy)
		handler := func(req *diam.Message) *diam.Message {
			m := busy(req)
			if tc.silent {
				<-release
			}
			return m
		}
		other, otherSeen := answering(second, DiameterSuccess)
		group, _ := countingGroup(t,
			openFarmPeer(t, node, logs, first, handler),
			openFarmPeer(t, node, logs, second, other),
		)
		got, err := group.RequestOnce(t.Context(), testRequest(node))
		switch {
		case tc.silent && err == nil:
			t.Errorf("%s: an answer came: %v", tc.name, got.Header)
		case !tc.silent && (err != nil || resultCode(got) != DiameterTooBusy):
			t.Errorf("%s: %v, want the DIAMETER_TOO_BUSY of the first peer", tc.name, err)
		}
		requestSeen(t, busySeen)
		select {
		case m := <-otherSeen:
			t.Errorf("%s: the second peer got %v", tc.name, m.Header)
		default:
		}
	}
}
