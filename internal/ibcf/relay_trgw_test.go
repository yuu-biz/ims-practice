package ibcf

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/b2bua"
	"github.com/yuu-biz/ims-practice/internal/interconnect"
	"github.com/yuu-biz/ims-practice/internal/openapitest"
	"github.com/yuu-biz/ims-practice/internal/rtp"
	"github.com/yuu-biz/ims-practice/internal/rtptest"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// The media relay of internal/agw serves as the TrGW over its HTTP API,
// as it does in the deployment: its core termination faces the home
// network and its access termination the peer network. The relay
// writes one address for both, and the SDP of each side shows the
// TrGW's address in that network from Config, with the port that the
// relay chose.
func TestTheMediaRelayAsTheTrGW(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 8)
	relay, err := agw.NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, nil, 0, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	server := httptest.NewServer(openapitest.Load(t, "../agw/openapi.yaml").Handler(t, agw.Handler(relay)))
	defer server.Close()
	core, peer := netip.MustParseAddr("192.0.2.50"), netip.MustParseAddr("198.51.100.50")
	b := &IBCF{cfg: Config{TrGWCoreAddress: core, TrGWPeerAddress: peer}, trgw: agw.NewClient(server.URL)}
	ctx := context.Background()

	c, err := b.reserveMedia(ctx)
	if err != nil {
		t.Fatal(err)
	}
	contexts := relay.Contexts()
	if len(contexts) != 1 || contexts[0].ID != c.ID || len(contexts[0].Terminations) != 2 {
		t.Fatalf("the relay has %+v after the IBCF reserved %s", contexts, c.ID)
	}
	terms := contexts[0].Terminations
	if terms[agw.Core] == nil || terms[agw.Access] == nil {
		t.Fatalf("the relay has the terminations %+v, want core and access", terms)
	}
	if c.Core != netip.AddrPortFrom(core, terms[agw.Core].Local.Port()) || c.Peer != netip.AddrPortFrom(peer, terms[agw.Access].Local.Port()) {
		t.Errorf("the IBCF shows core %s and peer %s for the relay's %+v", c.Core, c.Peer, terms)
	}

	// An offer enters from the peer network: the access termination
	// learns where the peer takes its media, and the offer goes on into
	// the home network with the core address of the TrGW.
	sender := netip.MustParseAddrPort("198.51.100.60:30002")
	offer := &sip.Message{Method: sip.INVITE, Body: []byte("v=0\r\no=- 1 1 IN IP4 198.51.100.60\r\ns=-\r\nc=IN IP4 198.51.100.60\r\nt=0 0\r\nm=audio 30002 RTP/AVP 0\r\n")}
	if _, err := b.throughTrGW(offer, c, interconnect.Entry); err != nil {
		t.Fatal(err)
	}
	if got := relay.Contexts()[0].Terminations[agw.Access].Remote; got != sender {
		t.Errorf("the access termination sends to %s, want %s", got, sender)
	}
	description, err := sdp.Parse(offer.Body)
	if err != nil {
		t.Fatal(err)
	}
	if shown, _, err := description.Audio(); err != nil || shown != c.Core {
		t.Errorf("the offer shows %s (%v), want %s", shown, err, c.Core)
	}

	b.releaseMedia(c, slog.New(slog.DiscardHandler))
	if contexts := relay.Contexts(); len(contexts) != 0 {
		t.Errorf("the relay still has %+v after the release", contexts)
	}

	// Without addresses in Config, the SDP shows the relay's own.
	b.cfg = Config{}
	c, err = b.reserveMedia(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.releaseMedia(c, slog.New(slog.DiscardHandler))
	if loopback := netip.MustParseAddr("127.0.0.1"); c.Core.Addr() != loopback || c.Peer.Addr() != loopback {
		t.Errorf("the IBCF shows core %s and peer %s, want the relay's address", c.Core, c.Peer)
	}
}

// TestTrGWCoreSendsToTheNewPartyOfTheHomeNetwork: within a call, the
// party of the home network can change, as when the MMTel AS ends a
// customized alerting tone that an MRFP played and gives the peer the
// SDP of the callee who answered. The core termination sends to the
// address of the new SDP, also after it has received from the MRFP.
func TestTrGWCoreSendsToTheNewPartyOfTheHomeNetwork(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 4)
	relay, err := agw.NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, nil, 0, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	server := httptest.NewServer(openapitest.Load(t, "../agw/openapi.yaml").Handler(t, agw.Handler(relay)))
	defer server.Close()
	b := &IBCF{trgw: agw.NewClient(server.URL)}
	c, err := b.reserveMedia(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer b.releaseMedia(c, slog.New(slog.DiscardHandler))
	peer, mrfp, callee := mediaSocket(t), mediaSocket(t), mediaSocket(t)
	cross := func(d interconnect.Direction, media netip.AddrPort) {
		t.Helper()
		m := &sip.Message{Method: sip.UPDATE, Body: sdp.Offer("1", media).Bytes()}
		if _, err := b.throughTrGW(m, c, d); err != nil {
			t.Fatal(err)
		}
	}
	cross(interconnect.Entry, socketAddr(peer))
	cross(interconnect.Exit, socketAddr(mrfp))

	sendRTP(t, peer, c.Peer, []byte("caller"))
	if got := rtptest.Next(t, mrfp, 2*time.Second, "the caller's voice at the MRFP"); !bytes.Equal(got.Payload, []byte("caller")) {
		t.Fatalf("the MRFP got %q", got.Payload)
	}
	sendRTP(t, mrfp, c.Core, []byte("tone"))
	if got := rtptest.Next(t, peer, 2*time.Second, "the tone at the peer"); !bytes.Equal(got.Payload, []byte("tone")) {
		t.Fatalf("the peer got %q, want the tone", got.Payload)
	}

	cross(interconnect.Exit, socketAddr(callee))
	sendRTP(t, peer, c.Peer, []byte("hello"))
	if got := rtptest.Next(t, callee, 2*time.Second, "the caller's voice at the callee"); !bytes.Equal(got.Payload, []byte("hello")) {
		t.Errorf("the callee got %q, want the caller's voice", got.Payload)
	}
}

// TestTrGWPeerSendsToTheNewAddressOfThePeer: the termination towards
// the peer sends where the SDP of the peer says, not to the source of
// the packets that reach it. When the peer moves its media to another
// port and says so in a new SDP, the media of the home network goes to
// the new port, though the last packet came from the old one.
func TestTrGWPeerSendsToTheNewAddressOfThePeer(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 4)
	relay, err := agw.NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, nil, 0, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	server := httptest.NewServer(openapitest.Load(t, "../agw/openapi.yaml").Handler(t, agw.Handler(relay)))
	defer server.Close()
	b := &IBCF{trgw: agw.NewClient(server.URL)}
	c, err := b.reserveMedia(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer b.releaseMedia(c, slog.New(slog.DiscardHandler))
	before, after, home := mediaSocket(t), mediaSocket(t), mediaSocket(t)
	cross := func(d interconnect.Direction, media netip.AddrPort) {
		t.Helper()
		m := &sip.Message{Method: sip.UPDATE, Body: sdp.Offer("1", media).Bytes()}
		if _, err := b.throughTrGW(m, c, d); err != nil {
			t.Fatal(err)
		}
	}
	cross(interconnect.Entry, socketAddr(before))
	cross(interconnect.Exit, socketAddr(home))
	sendRTP(t, before, c.Peer, []byte("first"))
	if got := rtptest.Next(t, home, 2*time.Second, "the peer's voice in the home network"); !bytes.Equal(got.Payload, []byte("first")) {
		t.Fatalf("the home network got %q", got.Payload)
	}

	cross(interconnect.Entry, socketAddr(after))
	sendRTP(t, home, c.Core, []byte("reply"))
	if got := rtptest.Next(t, after, 2*time.Second, "the home network's voice at the peer's new port"); !bytes.Equal(got.Payload, []byte("reply")) {
		t.Errorf("the peer's new port got %q, want the reply", got.Payload)
	}
	sendRTP(t, after, c.Peer, []byte("moved"))
	if got := rtptest.Next(t, home, 2*time.Second, "the peer's voice from its new port"); !bytes.Equal(got.Payload, []byte("moved")) {
		t.Fatalf("the home network got %q", got.Payload)
	}
}

// TestTrGWPeerGoesBackWhenTheMoveOfThePeerFails: a re-INVITE of the
// peer moves its media to another port, and the termination towards the
// peer sends there while the offer is on its way (TS 29.162 9.1.1.2).
// The offer then gets no 2xx beyond the IBCF, as a 488 or a 487 after a
// CANCEL, which leaves the session on the old port (RFC 3261 14.1). So
// the termination sends to the old port again, though the last packet of
// the peer came from the new one.
func TestTrGWPeerGoesBackWhenTheMoveOfThePeerFails(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 4)
	relay, err := agw.NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, nil, 0, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	server := httptest.NewServer(openapitest.Load(t, "../agw/openapi.yaml").Handler(t, agw.Handler(relay)))
	defer server.Close()
	b := &IBCF{trgw: agw.NewClient(server.URL), store: NewMemoryStore()}
	c := &call{b: b, crossing: &crossing{direction: interconnect.Entry, log: slog.New(slog.DiscardHandler)}}
	before, after, home := mediaSocket(t), mediaSocket(t), mediaSocket(t)
	withSDP := func(m *sip.Message, media netip.AddrPort) *sip.Message {
		m.Set("Content-Type", "application/sdp")
		m.Body = sdp.Offer("1", media).Bytes()
		return m
	}
	offer := func(media netip.AddrPort) *sip.Message { return withSDP(&sip.Message{Method: sip.INVITE}, media) }
	cross := func(m *sip.Message, d interconnect.Direction) {
		t.Helper()
		if err := c.throughTrGW(m.Clone(), d); err != nil {
			t.Fatal(err)
		}
	}
	invite := offer(socketAddr(before))
	cross(invite, interconnect.Entry)
	defer b.releaseMedia(*c.media, slog.New(slog.DiscardHandler))
	cross(withSDP(&sip.Message{StatusCode: 200}, socketAddr(home)), interconnect.Exit)
	c.agree(interconnect.Exit, offerOf(invite))
	sendRTP(t, before, c.media.Peer, []byte("hello"))
	if got := rtptest.Next(t, home, 2*time.Second, "the peer's voice in the home network"); !bytes.Equal(got.Payload, []byte("hello")) {
		t.Fatalf("the home network got %q", got.Payload)
	}

	reinvite := offer(socketAddr(after))
	cross(reinvite, interconnect.Entry)
	sendRTP(t, home, c.media.Core, []byte("pending"))
	if got := rtptest.Next(t, after, 2*time.Second, "the home network's voice at the port of the pending offer"); !bytes.Equal(got.Payload, []byte("pending")) {
		t.Fatalf("the port of the pending offer got %q", got.Payload)
	}
	sendRTP(t, after, c.media.Peer, []byte("moved"))
	if got := rtptest.Next(t, home, 2*time.Second, "the peer's voice from the port of the pending offer"); !bytes.Equal(got.Payload, []byte("moved")) {
		t.Fatalf("the home network got %q", got.Payload)
	}

	if !c.Unanswered(reinvite, b2bua.ToCallee) {
		t.Fatal("the TrGW did not go back")
	}
	sendRTP(t, home, c.media.Core, []byte("back"))
	if got := rtptest.Next(t, before, 2*time.Second, "the home network's voice at the agreed port"); !bytes.Equal(got.Payload, []byte("back")) {
		t.Errorf("the agreed port got %q, want the voice of the home network", got.Payload)
	}
}

// TestTrGWPeerFollowsTheSDPAfterARestart: the TrGW stops while a call
// goes through it, and is created again on the same ports and the same
// store. The termination towards the peer sends where the last SDP of
// the peer said before the restart, and still does not latch: a packet
// from another source does not move it, nor does it pass the filter on
// the port of the SDP, and the next SDP of the peer moves it.
func TestTrGWPeerFollowsTheSDPAfterARestart(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 4)
	store := agw.NewMemoryContextStore()
	serve := func() (*agw.Relay, *httptest.Server) {
		t.Helper()
		relay, err := agw.NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, store, 0, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		return relay, httptest.NewServer(openapitest.Load(t, "../agw/openapi.yaml").Handler(t, agw.Handler(relay)))
	}
	relay, server := serve()
	b := &IBCF{trgw: agw.NewClient(server.URL)}
	c, err := b.reserveMedia(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	before, after, home := mediaSocket(t), mediaSocket(t), mediaSocket(t)
	cross := func(d interconnect.Direction, media netip.AddrPort) {
		t.Helper()
		m := &sip.Message{Method: sip.UPDATE, Body: sdp.Offer("1", media).Bytes()}
		if _, err := b.throughTrGW(m, c, d); err != nil {
			t.Fatal(err)
		}
	}
	cross(interconnect.Entry, socketAddr(before))
	cross(interconnect.Exit, socketAddr(home))
	server.Close()
	relay.Close()

	relay, server = serve()
	defer relay.Close()
	defer server.Close()
	b.trgw = agw.NewClient(server.URL)
	defer b.releaseMedia(c, slog.New(slog.DiscardHandler))
	sendRTP(t, after, c.Peer, []byte("from another port"))
	sendRTP(t, before, c.Peer, []byte("first"))
	if got := rtptest.Next(t, home, 2*time.Second, "the first packet after the restart in the home network"); !bytes.Equal(got.Payload, []byte("first")) {
		t.Fatalf("the home network got %q, want only the packet from the port of the peer's SDP", got.Payload)
	}
	sendRTP(t, home, c.Core, []byte("saved"))
	if got := rtptest.Next(t, before, 2*time.Second, "the home network's voice at the port of the peer's SDP"); !bytes.Equal(got.Payload, []byte("saved")) {
		t.Errorf("the port of the peer's SDP got %q, want the voice of the home network", got.Payload)
	}

	cross(interconnect.Entry, socketAddr(after))
	sendRTP(t, home, c.Core, []byte("moved"))
	if got := rtptest.Next(t, after, 2*time.Second, "the home network's voice at the peer's new port"); !bytes.Equal(got.Payload, []byte("moved")) {
		t.Errorf("the peer's new port got %q, want the voice of the home network", got.Payload)
	}
}

func mediaSocket(t *testing.T) *net.UDPConn {
	t.Helper()
	c, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:0")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func socketAddr(c *net.UDPConn) netip.AddrPort { return c.LocalAddr().(*net.UDPAddr).AddrPort() }

func sendRTP(t *testing.T, from *net.UDPConn, to netip.AddrPort, payload []byte) {
	t.Helper()
	p := rtp.Packet{PayloadType: sdp.PCMU, Payload: payload}
	if _, err := from.WriteToUDPAddrPort(p.Marshal(), to); err != nil {
		t.Fatal(err)
	}
}

// TestTrGWKeepsTheOtherStreamsOfTheOffer: a stream that has no c= line
// of its own goes by the session-level address (RFC 8866 5.7). Only the
// audio stream goes through the TrGW, so the video stream still goes to
// the address that the peer offered.
func TestTrGWKeepsTheOtherStreamsOfTheOffer(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 4)
	relay, err := agw.NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, nil, 0, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	server := httptest.NewServer(openapitest.Load(t, "../agw/openapi.yaml").Handler(t, agw.Handler(relay)))
	defer server.Close()
	b := &IBCF{trgw: agw.NewClient(server.URL)}
	c, err := b.reserveMedia(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer b.releaseMedia(c, slog.New(slog.DiscardHandler))

	offer := &sip.Message{Method: sip.INVITE, Body: []byte("v=0\r\no=- 1 1 IN IP4 198.51.100.60\r\ns=-\r\nc=IN IP4 198.51.100.60\r\nt=0 0\r\n" +
		"m=audio 30002 RTP/AVP 0\r\nm=video 30004 RTP/AVP 96\r\n")}
	if _, err := b.throughTrGW(offer, c, interconnect.Entry); err != nil {
		t.Fatal(err)
	}
	description, err := sdp.Parse(offer.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got := description.Address(description.Media[0]); got != c.Core {
		t.Errorf("the audio stream goes to %s, want %s", got, c.Core)
	}
	if got, want := description.Address(description.Media[1]), netip.MustParseAddrPort("198.51.100.60:30004"); got != want {
		t.Errorf("the video stream goes to %s, want %s", got, want)
	}
}

// TestTrGWPassesAPeerThatSendsFromAnotherAddress: the TrGW of a peer
// network need not send from the address of its SDP, so the termination
// towards the peer passes its media from the port of its SDP and counts
// it, and the call goes on both ways. A packet from another port, as one
// that the peer still sends for a call that a restarted TrGW lost,
// reaches nobody. The termination towards the home network passes only
// the address and the port of the home network's SDP: a packet from
// another address, as one of a UE whose call a restarted relay lost, or
// from another port of the same relay, as one of another of its
// contexts, reaches nobody.
func TestTrGWPassesAPeerThatSendsFromAnotherAddress(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 4)
	relay, err := agw.NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, nil, 0, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	server := httptest.NewServer(openapitest.Load(t, "../agw/openapi.yaml").Handler(t, agw.Handler(relay)))
	defer server.Close()
	b := &IBCF{trgw: agw.NewClient(server.URL)}
	c, err := b.reserveMedia(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer b.releaseMedia(c, slog.New(slog.DiscardHandler))
	// The peer receives on one address and sends from another, from the
	// port of its SDP.
	peerSends, stale, lostCall := otherAddress(t), otherAddress(t), otherAddress(t)
	home, otherContext := mediaSocket(t), mediaSocket(t)
	peerReceives := sameAddress(t, socketAddr(home).Addr(), socketAddr(peerSends).Port())
	cross := func(d interconnect.Direction, media netip.AddrPort) {
		t.Helper()
		m := &sip.Message{Method: sip.UPDATE, Body: sdp.Offer("1", media).Bytes()}
		if _, err := b.throughTrGW(m, c, d); err != nil {
			t.Fatal(err)
		}
	}
	cross(interconnect.Entry, socketAddr(peerReceives))
	cross(interconnect.Exit, socketAddr(home))

	sendRTP(t, peerSends, c.Peer, []byte("from the peer"))
	if got := rtptest.Next(t, home, 2*time.Second, "the peer's voice at home"); !bytes.Equal(got.Payload, []byte("from the peer")) {
		t.Fatalf("the home network got %q", got.Payload)
	}
	sendRTP(t, home, c.Core, []byte("to the peer"))
	if got := rtptest.Next(t, peerReceives, 2*time.Second, "the home voice at the peer"); !bytes.Equal(got.Payload, []byte("to the peer")) {
		t.Fatalf("the peer got %q", got.Payload)
	}
	sendRTP(t, stale, c.Core, []byte("a stale UE"))
	sendRTP(t, otherContext, c.Core, []byte("another context of the relay"))
	peerReceives.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if n, _, err := peerReceives.ReadFromUDPAddrPort(make([]byte, 1500)); err == nil {
		t.Errorf("the peer got a packet of %d bytes from another source than the home network's SDP", n)
	}
	sendRTP(t, lostCall, c.Peer, []byte("the peer, for a lost call"))
	home.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if n, _, err := home.ReadFromUDPAddrPort(make([]byte, 1500)); err == nil {
		t.Errorf("the home network got a packet of %d bytes from another port than the peer's SDP", n)
	}
	terms := relay.Contexts()[0].Terminations
	if peer := terms[agw.Access]; !peer.RemoteSourcePortFiltering || peer.RemoteSourceAddressFiltering || peer.OtherSources != 1 || peer.Discarded != 1 {
		t.Errorf("the termination towards the peer filters ports %v and addresses %v, counts %d packets from other addresses and discarded %d, want a port filter only, 1 and 1",
			peer.RemoteSourcePortFiltering, peer.RemoteSourceAddressFiltering, peer.OtherSources, peer.Discarded)
	}
	if home := terms[agw.Core]; !home.RemoteSourceAddressFiltering || !home.RemoteSourcePortFiltering || home.Discarded != 2 {
		t.Errorf("the termination towards the home network filters addresses %v and ports %v and discarded %d, want both filters and 2",
			home.RemoteSourceAddressFiltering, home.RemoteSourcePortFiltering, home.Discarded)
	}
}

// sameAddress is a socket on address with port, skipping the test when
// that port is taken there.
func sameAddress(t *testing.T, address netip.Addr, port uint16) *net.UDPConn {
	t.Helper()
	c, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(address, port)))
	if err != nil {
		t.Skipf("port %d is taken on %s: %v", port, address, err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// otherAddress is a socket on 127.0.0.2, a source whose address differs
// from that of the sockets on 127.0.0.1. A system that routes only
// 127.0.0.1 to the loopback interface skips the test.
func otherAddress(t *testing.T) *net.UDPConn {
	t.Helper()
	c, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.2:0")))
	if err != nil {
		t.Skipf("no second loopback address: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
