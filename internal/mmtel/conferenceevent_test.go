package mmtel_test

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/confinfo"
	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/mmtel"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// This file tries the conference event package at the focus with
// subscribers on bare sockets, which answer each NOTIFY only when the
// test says so, or never.

// bareSubscriber is a subscriber to a conference on a bare socket.
type bareSubscriber struct {
	t    *testing.T
	conn *net.UDPConn
	// focus is where the NOTIFYs come from, and their responses go.
	focus netip.AddrPort
	// cseq is the CSeq number of the last NOTIFY that awaitNotify read.
	cseq uint32
}

// subscribeBare sends the SUBSCRIBE of user to the conference URI uri
// from a bare socket, as the S-CSCF passes it on, with the identity
// that the network asserts.
func subscribeBare(t *testing.T, as testAS, user, uri string) *bareSubscriber {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	self := conn.LocalAddr().String()
	subscribe := fmt.Sprintf("SUBSCRIBE %[1]s SIP/2.0\r\n"+
		"Via: SIP/2.0/UDP %[2]s;branch=z9hG4bK-%[3]s-1\r\n"+
		"Max-Forwards: 70\r\n"+
		"From: <sip:%[3]s@%[4]s>;tag=%[3]s\r\n"+
		"To: <%[1]s>\r\n"+
		"Call-ID: %[3]s-1@127.0.0.1\r\n"+
		"CSeq: 1 SUBSCRIBE\r\n"+
		"Contact: <sip:%[3]s@%[2]s>\r\n"+
		"Event: %[5]s\r\n"+
		"Accept: %[6]s\r\n"+
		"Expires: 3600\r\n"+
		"P-Asserted-Identity: <sip:%[3]s@%[4]s>\r\n"+
		"Content-Length: 0\r\n\r\n",
		uri, self, user, domain, confinfo.EventPackage, confinfo.ContentType)
	if _, err := conn.WriteToUDPAddrPort([]byte(subscribe), as.addr); err != nil {
		t.Fatal(err)
	}
	return &bareSubscriber{t: t, conn: conn, focus: as.addr}
}

// nextNotify reads up to the next NOTIFY, one with a CSeq number above
// that of the last one: it passes over the responses to the SUBSCRIBE
// and the retransmissions of a NOTIFY that it read before. It returns
// nil when none comes within d.
func (b *bareSubscriber) nextNotify(d time.Duration) *sip.Message {
	b.conn.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 65535)
	for {
		n, err := b.conn.Read(buf)
		if err != nil {
			return nil
		}
		m, err := sip.Parse(buf[:n])
		if err != nil || m.Method != sip.NOTIFY {
			continue
		}
		cseq, err := sip.ParseCSeq(m.Get("CSeq"))
		if err != nil || cseq.Number <= b.cseq {
			continue
		}
		b.cseq = cseq.Number
		return m
	}
}

// awaitNotify is nextNotify, which fails the test when no NOTIFY comes.
func (b *bareSubscriber) awaitNotify(what string) *sip.Message {
	b.t.Helper()
	n := b.nextNotify(10 * time.Second)
	if n == nil {
		b.t.Fatalf("no %s", what)
	}
	return n
}

// answer sends the response with code to notify.
func (b *bareSubscriber) answer(notify *sip.Message, code int) {
	b.t.Helper()
	if _, err := b.conn.WriteToUDPAddrPort(sip.NewResponse(notify, code, "").Bytes(), b.focus); err != nil {
		b.t.Fatal(err)
	}
}

// hookHandler hands each record to the function, and takes no lock of
// its own, as quiet takes none.
type hookHandler func(slog.Record)

func (h hookHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h hookHandler) Handle(_ context.Context, r slog.Record) error {
	h(r)
	return nil
}
func (h hookHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h hookHandler) WithGroup(string) slog.Handler      { return h }

// TestASubscriptionExpiresWhileAnotherIsRemoved: a subscription expires
// while a NOTIFY to another is on its way, and that NOTIFY gets a 481,
// which removes the other subscription (RFC 6665 4.2.2). The one that
// expired still gets its last NOTIFY, with reason timeout (4.2.1.4).
//
// The focus keeps the subscriptions in a list, and the removal moves up
// those that come after the one removed. Under -race, this tries that
// the expiry reads its subscription only while it holds the lock of the
// conference. The logger holds the expiry up where it logs, between the
// lock that it lets go and the one that it takes to notify, until the
// 481 has removed the other subscription. The 481 goes over a socket,
// which gives the race detector no order between the test and the
// focus, so the removal stays unordered with what the expiry reads
// past the lock.
func TestASubscriptionExpiresWhileAnotherIsRemoved(t *testing.T) {
	// expiring is closed once the expiry logs, and removed once the 481
	// has removed xavier's subscription.
	expiring, removed := make(chan struct{}), make(chan struct{})
	log := slog.New(hookHandler(func(r slog.Record) {
		switch r.Message {
		case "conference subscription expired":
			close(expiring)
			select {
			case <-removed:
			case <-time.After(10 * time.Second):
			}
		case "conference subscription removed after a failed NOTIFY":
			close(removed)
		}
	}))
	mrfc := startConferenceMRFC(t)
	timer := newHandTimer()
	as := startASOn(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua), AfterFunc: timer.afterFunc},
		mmtel.NewMemoryStore(), log)
	conf, focus, _ := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	// expiry is the expiry of the subscription that came last, which the
	// test fires by hand.
	expiry := func(what string) func() {
		t.Helper()
		receive(t, timer.set, what)
		return receive(t, timer.fire, what)
	}
	expiry("expiry timer of alice's subscription")
	xavier := subscribeBare(t, as, "xavier", focus.URI)
	expiry("expiry timer of xavier's subscription")
	xavier.answer(xavier.awaitNotify("first NOTIFY to xavier"), 200)
	yvonne := subscribeBare(t, as, "yvonne", focus.URI)
	expire := expiry("expiry timer of yvonne's subscription")
	yvonne.answer(yvonne.awaitNotify("first NOTIFY to yvonne"), 200)
	zoe := subscribeBare(t, as, "zoe", focus.URI)
	expiry("expiry timer of zoe's subscription")
	zoe.answer(zoe.awaitNotify("first NOTIFY to zoe"), 200)

	// Alice holds the conference, which each subscriber is told of.
	if resp, err := conf.ReInvite(audio("42000", "sendonly")); err != nil || resp.StatusCode != 200 {
		t.Fatalf("hold got %v, %v", resp, err)
	}
	held := xavier.awaitNotify("NOTIFY of the hold to xavier")
	go expire()
	receive(t, expiring, "expiry of yvonne's subscription")
	xavier.answer(held, 481)

	yvonne.answer(yvonne.awaitNotify("NOTIFY of the hold to yvonne"), 200)
	zoe.answer(zoe.awaitNotify("NOTIFY of the hold to zoe"), 200)
	last := yvonne.awaitNotify("NOTIFY at the expiry of yvonne's subscription")
	yvonne.answer(last, 200)
	if state, err := sip.ParseSubscriptionState(last.Get("Subscription-State")); err != nil ||
		state.State != sip.SubscriptionTerminated || state.Reason != sip.ReasonTimeout {
		t.Errorf("NOTIFY at the expiry has Subscription-State %q, want terminated with reason timeout", last.Get("Subscription-State"))
	}
	if body := string(last.Body); !strings.Contains(body, "sip:alice@"+domain) {
		t.Errorf("NOTIFY at the expiry has\n%s\nwant the state of the conference", body)
	}
}

// TestAFailedLastNOTIFYRemovesNothing: the focus logs that a failed
// NOTIFY has removed a subscription only when the subscription was
// still there. A 481 to the NOTIFY of a hold removes xavier's (RFC 6665
// 4.2.2). A 481 to the last NOTIFY of yvonne's, which left the record
// as it expired (4.2.1.4), removes nothing.
func TestAFailedLastNOTIFYRemovesNothing(t *testing.T) {
	removals := make(chan struct{}, 4)
	log := slog.New(hookHandler(func(r slog.Record) {
		if r.Message == "conference subscription removed after a failed NOTIFY" {
			removals <- struct{}{}
		}
	}))
	mrfc := startConferenceMRFC(t)
	timer := newHandTimer()
	as := startASOn(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua), AfterFunc: timer.afterFunc},
		mmtel.NewMemoryStore(), log)
	conf, focus, _ := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	// expiry is the expiry of the subscription that came last, which the
	// test fires by hand.
	expiry := func(what string) func() {
		t.Helper()
		receive(t, timer.set, what)
		return receive(t, timer.fire, what)
	}
	expiry("expiry timer of alice's subscription")
	xavier := subscribeBare(t, as, "xavier", focus.URI)
	expiry("expiry timer of xavier's subscription")
	xavier.answer(xavier.awaitNotify("first NOTIFY to xavier"), 200)
	yvonne := subscribeBare(t, as, "yvonne", focus.URI)
	expire := expiry("expiry timer of yvonne's subscription")
	yvonne.answer(yvonne.awaitNotify("first NOTIFY to yvonne"), 200)

	if resp, err := conf.ReInvite(audio("42000", "sendonly")); err != nil || resp.StatusCode != 200 {
		t.Fatalf("hold got %v, %v", resp, err)
	}
	xavier.answer(xavier.awaitNotify("NOTIFY of the hold to xavier"), 481)
	receive(t, removals, "removal of xavier's subscription")
	yvonne.answer(yvonne.awaitNotify("NOTIFY of the hold to yvonne"), 200)

	expire()
	yvonne.answer(yvonne.awaitNotify("NOTIFY at the expiry of yvonne's subscription"), 481)
	select {
	case <-removals:
		t.Error("the focus logged a removal after the 481 to the last NOTIFY of a subscription that had expired")
	case <-time.After(500 * time.Millisecond):
	}
}

// TestASubscriberThatDoesNotAnswerLosesItsSubscription: a NOTIFY that
// has no response when Timer F fires ends its subscription (RFC 6665
// 4.2.2): the focus sends that subscriber nothing after it, and takes
// the subscription out of the record of the conference. Timer F
// is short here, so that the test need not wait 32 seconds for it.
func TestASubscriberThatDoesNotAnswerLosesItsSubscription(t *testing.T) {
	mrfc := startConferenceMRFC(t)
	timers := sip.DefaultTimers()
	timers.TransactionTimeout = 500 * time.Millisecond
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua), Timers: timers})
	_, focus, notifications := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	receive(t, notifications, "first NOTIFY to alice")
	xavier := subscribeBare(t, as, "xavier", focus.URI)
	xavier.awaitNotify("first NOTIFY to xavier")

	carol := newParticipant(t, as, "carol", func(c *sip.IncomingCall) { c.Reject(480) })
	in, err := carol.Invite(joining("carol", focus.URI))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Bye() })
	if got := statuses(readAll(t, in)); got[len(got)-1] != 200 {
		t.Fatalf("carol got %v, want 200", got)
	}
	awaitNotification(t, notifications, "to alice with carol", func(_ sip.Notification, d confinfo.Document) bool {
		return statusOf(d)["sip:carol@"+domain] == confinfo.Connected
	})
	if n := xavier.nextNotify(3 * timers.TransactionTimeout); n != nil {
		t.Errorf("xavier got a NOTIFY with CSeq %q and Subscription-State %q after one that timed out",
			n.Get("CSeq"), n.Get("Subscription-State"))
	}

	// The record in the store, which the other instances read, has the
	// subscription no more, and still has alice's. No message on the
	// wire tells when the focus writes it.
	id, err := sip.ParseURI(focus.URI)
	if err != nil {
		t.Fatal(err)
	}
	subscribed := func(r mmtel.ConferenceRecord, user string) bool {
		return slices.ContainsFunc(r.Subscriptions, func(s mmtel.ConferenceSubscription) bool { return s.Subscriber == "sip:"+user+"@"+domain })
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r, ok := conferenceOf(t, as, id.User)
		if !ok {
			t.Fatal("the store has no record of the conference")
		}
		if !subscribed(r, "alice") {
			t.Fatal("the record has no subscription of alice")
		}
		if !subscribed(r, "xavier") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the record still has xavier's subscription after Timer F")
		}
	}
}

// TestASubscriberThatDoesNotAnswerHoldsUpNoOneElse: while a NOTIFY to
// one subscriber waits for its response, with Timer F at its default of
// 32 seconds, a user who dials in gets the 200 at once, and the other
// subscribers are told at once, both one that subscribed before and one
// that subscribed after. The NOTIFYs of one subscription go one after
// the other: the subscriber that has not answered gets the next only
// once it answers the one before.
func TestASubscriberThatDoesNotAnswerHoldsUpNoOneElse(t *testing.T) {
	mrfc := startConferenceMRFC(t)
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
	_, focus, notifications := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	receive(t, notifications, "first NOTIFY to alice")
	xavier := subscribeBare(t, as, "xavier", focus.URI)
	first := xavier.awaitNotify("first NOTIFY to xavier")

	carol := newParticipant(t, as, "carol", func(c *sip.IncomingCall) { c.Reject(480) })
	in, err := carol.Invite(joining("carol", focus.URI))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Bye() })
	if got := statuses(readAll(t, in)); got[len(got)-1] != 200 {
		t.Fatalf("carol got %v, want 200", got)
	}
	awaitNotification(t, notifications, "to alice with carol", func(_ sip.Notification, d confinfo.Document) bool {
		return statusOf(d)["sip:carol@"+domain] == confinfo.Connected
	})
	carolNotifications := make(chan sip.Notification, 8)
	if _, err := carol.Subscribe(sip.SubscribeRequest{RequestURI: focus.URI, From: "sip:carol@" + domain, Event: confinfo.EventPackage,
		Accept: confinfo.ContentType, Expires: time.Hour,
		Headers:  []sip.HeaderField{{Name: "P-Asserted-Identity", Value: "<sip:carol@" + domain + ">"}},
		OnNotify: func(n sip.Notification, _ *sip.Message) { carolNotifications <- n }}); err != nil {
		t.Fatal(err)
	}
	receive(t, carolNotifications, "first NOTIFY to carol")

	if n := xavier.nextNotify(100 * time.Millisecond); n != nil {
		t.Errorf("xavier got the NOTIFY with CSeq %q before he answered the one before", n.Get("CSeq"))
	}
	xavier.answer(first, 200)
	next := xavier.awaitNotify("NOTIFY to xavier once he answered the first")
	firstCSeq, _ := sip.ParseCSeq(first.Get("CSeq"))
	if cseq, _ := sip.ParseCSeq(next.Get("CSeq")); cseq.Number != firstCSeq.Number+1 {
		t.Errorf("xavier's next NOTIFY has CSeq %q after %q, want the one after it", next.Get("CSeq"), first.Get("CSeq"))
	}
	if got := statusOf(conferenceDocument(t, next.Body)); got["sip:carol@"+domain] != confinfo.Connected {
		t.Errorf("xavier's next NOTIFY has users %v, want carol connected", got)
	}
}

// TestTheLastNOTIFYWithinADialogComesBeforeTheBYE: when the conference
// ends, a participant that subscribed within the dialog of its
// conference session gets the NOTIFY that ends the subscription, with
// reason noresource (TS 24.147 5.3.3.4), before the BYE that removes it
// from the conference (5.3.2.7) and ends the dialog. So it does when
// the NOTIFY before that one still waits for the participant's response
// as the conference ends. A BYE alone would not end the subscription,
// which shares the dialog with the session (RFC 5057 5.5). So it goes
// for a participant whose identity the network asserts, and for one
// that asked for privacy and came in without an asserted identity (TS
// 24.229 5.7.1.4 a).
func TestTheLastNOTIFYWithinADialogComesBeforeTheBYE(t *testing.T) {
	t.Run("identified", func(t *testing.T) { lastNOTIFYWithinADialogBeforeTheBYE(t, false) })
	t.Run("anonymous", func(t *testing.T) { lastNOTIFYWithinADialogBeforeTheBYE(t, true) })
}

func lastNOTIFYWithinADialogBeforeTheBYE(t *testing.T, anonymous bool) {
	mrfc := startConferenceMRFC(t)
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
	conf, focus, notifications := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	receive(t, notifications, "first NOTIFY to alice")

	// within takes the requests of the focus within carol's dialog, which
	// the test answers when it wants.
	within := make(chan *sip.InDialogRequest, 4)
	carol := newParticipant(t, as, "carol", func(c *sip.IncomingCall) { c.Reject(480) })
	inv := joining("carol", focus.URI)
	if anonymous {
		inv.Headers = slices.DeleteFunc(inv.Headers, func(h sip.HeaderField) bool { return h.Name == "P-Asserted-Identity" })
		inv.Headers = append(inv.Headers, sip.HeaderField{Name: "Privacy", Value: sip.PrivacyID})
	}
	inv.OnRequest = func(r *sip.InDialogRequest) { within <- r }
	in, err := carol.Invite(inv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Bye() })
	if got := statuses(readAll(t, in)); got[len(got)-1] != 200 {
		t.Fatalf("carol got %v, want 200", got)
	}
	if resp, err := in.Send(sip.SUBSCRIBE, sip.Body{}, sip.HeaderField{Name: "Event", Value: confinfo.EventPackage},
		sip.HeaderField{Name: "Expires", Value: "600"}); err != nil || resp.StatusCode != 200 {
		t.Fatalf("SUBSCRIBE within carol's dialog got %v, %v", resp, err)
	}
	first := receive(t, within, "first NOTIFY within carol's dialog")

	// Alice leaves, which ends the conference. Her subscription ends in
	// the same round of NOTIFYs as carol's, so once alice has her last
	// NOTIFY, carol's waits behind the first, which carol has not
	// answered.
	if err := conf.Bye(); err != nil {
		t.Fatal(err)
	}
	awaitNotification(t, notifications, "that ends alice's subscription", func(n sip.Notification, _ confinfo.Document) bool {
		return n.State.State == sip.SubscriptionTerminated
	})
	// A BYE that came first has answered the NOTIFY with 487 already
	// (RFC 3261 15.1.2), and ended the dialog, which the select finds.
	first.Accept(sip.Body{})
	var last *sip.InDialogRequest
	select {
	case last = <-within:
	case <-in.Done():
		t.Fatal("the focus ended carol's dialog before the NOTIFY that ends her subscription")
	case <-time.After(10 * time.Second):
		t.Fatal("no NOTIFY that ends carol's subscription")
	}
	if state, err := sip.ParseSubscriptionState(last.Request.Get("Subscription-State")); last.Request.Method != sip.NOTIFY ||
		err != nil || state.State != sip.SubscriptionTerminated || state.Reason != sip.ReasonNoResource {
		t.Errorf("carol got %s with Subscription-State %q, want a NOTIFY that says terminated with reason noresource",
			last.Request.Method, last.Request.Get("Subscription-State"))
	}
	select {
	case <-in.Done():
		t.Error("the focus ended carol's dialog before she answered the NOTIFY that ends her subscription")
	default:
	}
	last.Accept(sip.Body{})
	receive(t, in.Done(), "BYE to carol")
	if bye := in.EndedBy(); bye == nil || bye.Method != sip.BYE {
		t.Errorf("carol's dialog ended with %v, want the BYE of the focus", bye)
	}
}

// TestAParticipantThatLeavesGetsTheLastNOTIFYWithinItsDialog is TS
// 24.147 5.3.3.3: a participant that subscribed within the dialog of its
// conference session and leaves with a BYE gets the NOTIFY that ends
// the subscription in that dialog, once its BYE has had its 200. The
// BYE ends the session, not the subscription that shares the dialog
// (RFC 5057 5.5, RFC 6665 4.5.2). Once the participant has answered
// that NOTIFY, the focus no longer knows the dialog. A participant that
// joined leaves a conference that goes on, whose other subscribers see
// it disconnected. The creator ends the conference as it leaves (TS
// 24.147 5.3.2.7), and its NOTIFY is the last of the conference
// (5.3.3.4). Either gets reason noresource, as a subscriber outside a
// dialog that leaves does.
func TestAParticipantThatLeavesGetsTheLastNOTIFYWithinItsDialog(t *testing.T) {
	t.Run("joined", func(t *testing.T) {
		mrfc := startConferenceMRFC(t)
		as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
		_, focus, notifications := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
		receive(t, notifications, "first NOTIFY to alice")

		within := make(chan *sip.InDialogRequest, 4)
		carol := newParticipant(t, as, "carol", func(c *sip.IncomingCall) { c.Reject(480) })
		inv := joining("carol", focus.URI)
		inv.OnRequest = func(r *sip.InDialogRequest) { within <- r }
		in, err := carol.Invite(inv)
		if err != nil {
			t.Fatal(err)
		}
		if got := statuses(readAll(t, in)); got[len(got)-1] != 200 {
			t.Fatalf("carol got %v, want 200", got)
		}
		awaitNotification(t, notifications, "with carol connected", func(_ sip.Notification, d confinfo.Document) bool {
			return statusOf(d)["sip:carol@"+domain] == confinfo.Connected
		})
		end := subscribeWithinTheSession(t, in, within, "carol")

		leaveWithTheSubscription(t, as, carol, in, within, "carol", end)
		n := awaitNotification(t, notifications, "with carol disconnected", func(_ sip.Notification, d confinfo.Document) bool {
			return statusOf(d)["sip:carol@"+domain] == confinfo.Disconnected
		})
		if n.State.State != sip.SubscriptionActive {
			t.Errorf("alice's subscription is %s once carol left, want active", n.State.State)
		}
	})
	t.Run("creator", func(t *testing.T) {
		mrfc := startConferenceMRFC(t)
		as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
		within := make(chan *sip.InDialogRequest, 4)
		callee := newUA(t, "bob", func(c *sip.IncomingCall) { c.Reject(480) })
		alice := newParticipant(t, as, "alice", func(c *sip.IncomingCall) { c.Reject(480) })
		inv := viaAS(t, as, callee, "orig", audio("42000", "sendrecv"))
		inv.RequestURI, inv.To = ims.ConferenceFactoryURI(domain), ims.ConferenceFactoryURI(domain)
		inv.OnRequest = func(r *sip.InDialogRequest) { within <- r }
		conf, err := alice.Invite(inv)
		if err != nil {
			t.Fatal(err)
		}
		resps := readAll(t, conf)
		focus, err := sip.ParseNameAddr(resps[len(resps)-1].Get("Contact"))
		if err != nil {
			t.Fatalf("alice got %v with Contact %q: %v", statuses(resps), resps[len(resps)-1].Get("Contact"), err)
		}
		carol := newParticipant(t, as, "carol", func(c *sip.IncomingCall) { c.Reject(480) })
		in, err := carol.Invite(joining("carol", focus.URI))
		if err != nil {
			t.Fatal(err)
		}
		if got := statuses(readAll(t, in)); got[len(got)-1] != 200 {
			t.Fatalf("carol got %v, want 200", got)
		}
		end := subscribeWithinTheSession(t, conf, within, "alice")

		leaveWithTheSubscription(t, as, alice, conf, within, "alice", end)
		receive(t, in.Done(), "BYE to carol at the end of the conference")
	})
}

// TestA481ToANOTIFYWithinTheDialogEndsOnlyThatSubscription is RFC 6665
// 4.2.2 with RFC 5057 5.1: a 481 to a NOTIFY within the dialog of a
// participant's conference session ends the subscription, with no last
// NOTIFY, and nothing else. The participant stays in the conference and
// holds it with a re-INVITE in the same dialog, which the other
// subscribers see, while the focus sends the participant no NOTIFY of
// it.
func TestA481ToANOTIFYWithinTheDialogEndsOnlyThatSubscription(t *testing.T) {
	mrfc := startConferenceMRFC(t)
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
	_, focus, notifications := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	receive(t, notifications, "first NOTIFY to alice")

	within := make(chan *sip.InDialogRequest, 4)
	carol := newParticipant(t, as, "carol", func(c *sip.IncomingCall) { c.Reject(480) })
	inv := joining("carol", focus.URI)
	inv.OnRequest = func(r *sip.InDialogRequest) { within <- r }
	in, err := carol.Invite(inv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Bye() })
	if got := statuses(readAll(t, in)); got[len(got)-1] != 200 {
		t.Fatalf("carol got %v, want 200", got)
	}
	end := subscribeWithinTheSession(t, in, within, "carol")

	// A refresh has the focus send carol the state again (RFC 6665
	// 4.2.1.2), which carol answers as one that has lost the
	// subscription.
	if resp, err := in.Send(sip.SUBSCRIBE, sip.Body{}, sip.HeaderField{Name: "Event", Value: confinfo.EventPackage},
		sip.HeaderField{Name: "Expires", Value: "600"}); err != nil || resp.StatusCode != 200 {
		t.Fatalf("refresh within carol's dialog got %v, %v", resp, err)
	}
	receive(t, within, "NOTIFY of the refresh").Reject(481)
	end()

	if resp, err := in.ReInvite(audio("42002", "sendonly")); err != nil || resp.StatusCode != 200 {
		t.Fatalf("re-INVITE of carol after the 481 got %v, %v; want 200", resp, err)
	}
	awaitNotification(t, notifications, "with carol on hold", func(_ sip.Notification, d confinfo.Document) bool {
		return statusOf(d)["sip:carol@"+domain] == confinfo.OnHold
	})
	select {
	case r := <-within:
		t.Errorf("carol got %s with Subscription-State %q after the 481, want nothing", r.Request.Method, r.Request.Get("Subscription-State"))
	case <-in.Done():
		t.Fatal("the 481 to the NOTIFY ended carol's session")
	case <-time.After(200 * time.Millisecond):
	}
}

// TestNoNOTIFYWithinTheDialogGoesAfterA481: the state of the conference
// changes while a NOTIFY within the dialog of a participant's session
// is on its way, and the focus builds the NOTIFY of that change behind
// it. A 481 to the one on its way then removes the subscription (RFC
// 6665 4.2.2), and the NOTIFY behind it does not go. Carol answers the
// NOTIFY of the refresh only once the other subscriber has seen her
// hold, by which time the focus has built the NOTIFY of the hold.
func TestNoNOTIFYWithinTheDialogGoesAfterA481(t *testing.T) {
	mrfc := startConferenceMRFC(t)
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
	_, focus, notifications := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	receive(t, notifications, "first NOTIFY to alice")

	within := make(chan *sip.InDialogRequest, 4)
	carol := newParticipant(t, as, "carol", func(c *sip.IncomingCall) { c.Reject(480) })
	inv := joining("carol", focus.URI)
	inv.OnRequest = func(r *sip.InDialogRequest) { within <- r }
	in, err := carol.Invite(inv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Bye() })
	if got := statuses(readAll(t, in)); got[len(got)-1] != 200 {
		t.Fatalf("carol got %v, want 200", got)
	}
	end := subscribeWithinTheSession(t, in, within, "carol")

	if resp, err := in.Send(sip.SUBSCRIBE, sip.Body{}, sip.HeaderField{Name: "Event", Value: confinfo.EventPackage},
		sip.HeaderField{Name: "Expires", Value: "600"}); err != nil || resp.StatusCode != 200 {
		t.Fatalf("refresh within carol's dialog got %v, %v", resp, err)
	}
	refresh := receive(t, within, "NOTIFY of the refresh")
	if resp, err := in.ReInvite(audio("42002", "sendonly")); err != nil || resp.StatusCode != 200 {
		t.Fatalf("re-INVITE of carol with the NOTIFY of the refresh unanswered got %v, %v; want 200", resp, err)
	}
	awaitNotification(t, notifications, "with carol on hold", func(_ sip.Notification, d confinfo.Document) bool {
		return statusOf(d)["sip:carol@"+domain] == confinfo.OnHold
	})
	refresh.Reject(481)
	end()

	select {
	case r := <-within:
		t.Errorf("carol got %s with Subscription-State %q after the 481, want nothing", r.Request.Method, r.Request.Get("Subscription-State"))
	case <-in.Done():
		t.Fatal("the 481 to the NOTIFY ended carol's session")
	case <-time.After(200 * time.Millisecond):
	}
}

// subscribeWithinTheSession subscribes to the conference within the
// dialog of out, the conference session of user, as a UE does when its
// SUBSCRIBE outside that dialog gets 403 (TS 24.147 5.3.1.2). The UA of
// the user keeps the dialog for the subscription until end.
func subscribeWithinTheSession(t *testing.T, out *sip.OutgoingCall, within <-chan *sip.InDialogRequest, user string) (end func()) {
	t.Helper()
	if resp, err := out.Send(sip.SUBSCRIBE, sip.Body{}, sip.HeaderField{Name: "Event", Value: confinfo.EventPackage},
		sip.HeaderField{Name: "Expires", Value: "600"}); err != nil || resp.StatusCode != 200 {
		t.Fatalf("SUBSCRIBE within %s's dialog got %v, %v", user, resp, err)
	}
	end, err := out.AddSubscriptionUsage()
	if err != nil {
		t.Fatal(err)
	}
	first := receive(t, within, "first NOTIFY within "+user+"'s dialog")
	if _, err := first.Accept(sip.Body{}); err != nil {
		t.Fatal(err)
	}
	return end
}

// leaveWithTheSubscription has user leave the conference with a BYE on
// out, and checks that the last NOTIFY of its subscription comes within
// the dialog after that, and that the focus then forgets the dialog.
func leaveWithTheSubscription(t *testing.T, as testAS, ua *sip.UA, out *sip.OutgoingCall, within <-chan *sip.InDialogRequest, user string, end func()) {
	t.Helper()
	d, _ := out.Dialog()
	if err := out.Bye(); err != nil {
		t.Fatalf("BYE of %s: %v", user, err)
	}
	var last *sip.InDialogRequest
	for last == nil {
		r := receive(t, within, "NOTIFY within "+user+"'s dialog after the BYE")
		if _, err := r.Accept(sip.Body{}); err != nil {
			t.Fatal(err)
		}
		if state, _ := sip.ParseSubscriptionState(r.Request.Get("Subscription-State")); state.State == sip.SubscriptionTerminated {
			last = r
		}
	}
	end()
	if state, err := sip.ParseSubscriptionState(last.Request.Get("Subscription-State")); last.Request.Method != sip.NOTIFY ||
		last.Request.Get("Call-ID") != d.ID.CallID || err != nil || state.Reason != sip.ReasonNoResource {
		t.Errorf("%s got %s in Call-ID %q with Subscription-State %q, want a NOTIFY in %q that says terminated with reason noresource",
			user, last.Request.Method, last.Request.Get("Call-ID"), last.Request.Get("Subscription-State"), d.ID.CallID)
	}
	if got := statusOf(conferenceDocument(t, last.Request.Body))["sip:"+user+"@"+domain]; got != confinfo.Disconnected {
		t.Errorf("the last NOTIFY to %s has it %q, want disconnected", user, got)
	}

	// RFC 3261 12.2.2: a request within a dialog that the focus no
	// longer knows gets 481. An OPTIONS is answered within any dialog
	// that it knows (11.2).
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		ct, err := ua.Stack().SendRequest(d.NewRequest(sip.OPTIONS), sip.Destination{Transport: sip.UDP, Addr: as.addr})
		if err != nil {
			t.Fatal(err)
		}
		var final *sip.Message
		for resp := range ct.Responses() {
			final = resp
		}
		if final != nil && final.StatusCode == 481 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("an OPTIONS within %s's dialog still gets %v 5 s after the last NOTIFY, want 481", user, final)
		}
	}
}

// refresh sends a SUBSCRIBE within the dialog of the subscription that
// notify belongs to, with cseq and contact, and returns the status code
// of the final response.
func (b *bareSubscriber) refresh(focusURI string, notify *sip.Message, cseq int, contact string) int {
	b.t.Helper()
	to, _ := sip.ParseNameAddr(notify.Get("From"))
	tag, _ := to.Params.Get("tag")
	self := b.conn.LocalAddr().String()
	subscribe := fmt.Sprintf("SUBSCRIBE %[1]s SIP/2.0\r\n"+
		"Via: SIP/2.0/UDP %[2]s;branch=z9hG4bK-refresh-%[3]d\r\n"+
		"Max-Forwards: 70\r\n"+
		"From: %[4]s\r\n"+
		"To: <%[1]s>;tag=%[5]s\r\n"+
		"Call-ID: %[6]s\r\n"+
		"CSeq: %[3]d SUBSCRIBE\r\n"+
		"Contact: %[7]s\r\n"+
		"Event: %[8]s\r\n"+
		"Accept: %[9]s\r\n"+
		"Expires: 600\r\n"+
		"Content-Length: 0\r\n\r\n",
		focusURI, self, cseq, notify.Get("To"), tag, notify.Get("Call-ID"), contact, confinfo.EventPackage, confinfo.ContentType)
	if _, err := b.conn.WriteToUDPAddrPort([]byte(subscribe), b.focus); err != nil {
		b.t.Fatal(err)
	}
	b.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 65535)
	for {
		n, err := b.conn.Read(buf)
		if err != nil {
			b.t.Fatalf("no final response to the SUBSCRIBE with CSeq %d: %v", cseq, err)
		}
		m, err := sip.Parse(buf[:n])
		if err != nil || m.IsRequest() || m.StatusCode < 200 {
			continue
		}
		if got, err := sip.ParseCSeq(m.Get("CSeq")); err == nil && got.Number == uint32(cseq) {
			return m.StatusCode
		}
	}
}

// TestARefreshWhoseContactDoesNotReadGets400AtTheFocus: a SUBSCRIBE
// within the dialog refreshes its remote target (RFC 3261 12.2.2), so one
// whose Contact is a sip URI that does not read is refused with 400 and
// changes nothing: the subscription stays, and a refresh with a Contact
// that reads gets 200. One with a CSeq below the last gets 500, as
// 12.2.2 says.
func TestARefreshWhoseContactDoesNotReadGets400AtTheFocus(t *testing.T) {
	mrfc := startConferenceMRFC(t)
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
	_, focus, notifications := aliceConference(t, as, func(c *sip.IncomingCall) { c.Reject(480) })
	receive(t, notifications, "first NOTIFY to alice")
	x := subscribeBare(t, as, "xavier", focus.URI)
	first := x.awaitNotify("first NOTIFY to xavier")
	x.answer(first, 200)
	for i, contact := range []string{"<sip:xavier@192.0.2.10:99999>", "<sip:xavier@[192.0.2.10]:5060>"} {
		if got := x.refresh(focus.URI, first, 2+i, contact); got != 400 {
			t.Errorf("refresh with Contact %s got %d, want 400", contact, got)
		}
	}
	own := "<sip:xavier@" + x.conn.LocalAddr().String() + ">"
	if got := x.refresh(focus.URI, first, 5, own); got != 200 {
		t.Errorf("refresh with a Contact that reads got %d, want 200", got)
	}
	if got := x.refresh(focus.URI, first, 4, own); got != 500 {
		t.Errorf("refresh with a CSeq below the last one got %d, want 500", got)
	}
}
