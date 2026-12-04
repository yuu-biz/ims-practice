package sip

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// receivedBy starts a stack whose TU hands the capture of each request
// it gets to the channel it returns, and answers 200.
func receivedBy(t *testing.T) (*Stack, <-chan Capture) {
	t.Helper()
	captures := make(chan Capture, 4)
	s := newStack(t, testTimers, func(st *ServerTransaction) {
		c, ok := st.Received()
		if !ok {
			t.Errorf("the transaction of %s has no capture", st.Request.Method)
		}
		if c.Message != st.Request {
			t.Errorf("the capture holds %v, want the request of the transaction", c.Message)
		}
		if got, ok := (&ServerTransaction{Request: st.Request.Clone()}).Received(); !ok || !bytes.Equal(got.Wire, c.Wire) {
			t.Errorf("a clone of the request keeps %q, %v; want the wire bytes", got.Wire, ok)
		}
		captures <- c
		st.Respond(NewResponse(st.Request, 200, NewTag()))
	})
	return s, captures
}

func awaitCapture(t *testing.T, captures <-chan Capture) Capture {
	t.Helper()
	select {
	case c := <-captures:
		return c
	case <-time.After(2 * time.Second):
		t.Fatal("the TU got no request within 2s")
		return Capture{}
	}
}

// The TU reads the request as it came off the wire, before received and
// rport went into its Via, over UDP and over TCP.
func TestTheServerTransactionKeepsTheRequestAsItCame(t *testing.T) {
	s, captures := receivedBy(t)
	// The extra space after the colon is on the wire, and not in
	// Message.Bytes.
	widen := func(via string) []byte {
		return []byte(strings.Replace(requestWithVia(via), "CSeq: ", "CSeq:  ", 1))
	}

	peer := rawSocket(t)
	wire := widen("SIP/2.0/UDP " + addrOf(peer).String() + ";branch=z9hG4bKudp;rport")
	if _, err := peer.WriteToUDPAddrPort(wire, s.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	c := awaitCapture(t, captures)
	checkCapture(t, c, UDP, false, addrOf(peer), s.LocalAddr(), wire)
	if !strings.Contains(c.Message.Get("Via"), "received=") {
		t.Errorf("the request of the transaction has Via %q, want received in it", c.Message.Get("Via"))
	}

	conn := dial(t, s.LocalAddr())
	wire = widen("SIP/2.0/TCP " + conn.localAddr().String() + ";branch=z9hG4bKtcp")
	if _, err := conn.conn.Write(wire); err != nil {
		t.Fatal(err)
	}
	checkCapture(t, awaitCapture(t, captures), TCP, false, conn.localAddr(), s.LocalAddr(), wire)
}

// A request that no transport layer read has no capture.
func TestARequestThatNoTransportReadHasNoCapture(t *testing.T) {
	req, err := Parse([]byte(requestWithVia("SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK1")))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := (&ServerTransaction{Request: req}).Received(); ok {
		t.Errorf("Received = %+v, want none", c)
	}
}

// A downstream node may write received into this stack's Via with the
// IPv6 address in brackets (RFC 5118 4.5). The response still goes to
// its client transaction, which matches it by branch and sent-by.
func TestAResponseWithReceivedInBracketsReachesItsTransaction(t *testing.T) {
	client := newStack(t, testTimers, ignoreRequests)
	peer := rawSocket(t)
	ct, err := client.SendRequest(registerRequest(), udpTo(addrOf(peer)))
	if err != nil {
		t.Fatal(err)
	}
	resp := NewResponse(readDatagram(t, peer), 200, "x")
	resp.SetFirst("Via", resp.Get("Via")+";received=[2001:db8::9:255]")
	peer.WriteToUDPAddrPort(resp.Bytes(), client.transport.LocalAddr())

	got := collect(t, ct)
	if len(got) != 1 || got[0].StatusCode != 200 || ct.Err() != nil {
		t.Fatalf("responses = %v, err = %v; want the 200", got, ct.Err())
	}
}
