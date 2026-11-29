package fivegc_test

import (
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/fivegc"
	"github.com/yuu-biz/ims-practice/internal/n5"
)

// pausingStore holds one call of the Store, the one the test names with
// hold, before it reaches the store, until the test closes proceed. A
// test so chooses what happens between what a procedure has read and
// what it then writes. Other calls go through.
type pausingStore struct {
	fivegc.Store
	reached chan struct{}
	proceed chan struct{}

	mu    sync.Mutex
	armed string
	// done has, for each method a test waits on, the channel that closes
	// when its next call returns.
	done map[string]chan struct{}
}

func newPausingStore() *pausingStore {
	return &pausingStore{Store: fivegc.NewMemoryStore(), reached: make(chan struct{}), proceed: make(chan struct{}), done: map[string]chan struct{}{}}
}

// hold arms the hold for the next call of method.
func (s *pausingStore) hold(method string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.armed = method
}

// returned gives a channel that closes when the next call of method
// returns.
func (s *pausingStore) returned(method string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan struct{})
	s.done[method] = ch
	return ch
}

func (s *pausingStore) call(method string) (end func()) {
	s.mu.Lock()
	held := s.armed == method
	if held {
		s.armed = ""
	}
	s.mu.Unlock()
	if held {
		close(s.reached)
		<-s.proceed
	}
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if ch, ok := s.done[method]; ok {
			delete(s.done, method)
			close(ch)
		}
	}
}

func (s *pausingStore) PutPDUSessionIfRegistered(p fivegc.PDUSession) (*fivegc.PDUSession, error) {
	defer s.call("PutPDUSessionIfRegistered")()
	return s.Store.PutPDUSessionIfRegistered(p)
}

func (s *pausingStore) PDUSession(addr netip.Addr) (fivegc.PDUSession, bool) {
	defer s.call("PDUSession")()
	return s.Store.PDUSession(addr)
}

func (s *pausingStore) TakePDUSession(addr netip.Addr, registrationID string) (fivegc.PDUSession, bool) {
	defer s.call("TakePDUSession")()
	return s.Store.TakePDUSession(addr, registrationID)
}

func (s *pausingStore) UpdatePDUSession(addr netip.Addr, change func(*fivegc.PDUSession) error) (fivegc.PDUSession, error) {
	defer s.call("UpdatePDUSession")()
	return s.Store.UpdatePDUSession(addr, change)
}

func (s *pausingStore) PutBinding(appSessionID string, b fivegc.Binding) {
	defer s.call("PutBinding")()
	s.Store.PutBinding(appSessionID, b)
}

// reach waits until the held call has been made.
func (s *pausingStore) reach(t *testing.T, what string) {
	t.Helper()
	select {
	case <-s.reached:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not reach the store", what)
	}
}

// startHeldEstablishment registers imsi1 and starts the establishment
// of PDU session 1, which the store holds before it is kept. The
// channel gives the result once the test closes store.proceed.
func startHeldEstablishment(t *testing.T, stub *fivegc.FiveGC, store *pausingStore) <-chan error {
	t.Helper()
	if _, err := stub.Register(t.Context(), imsi1, fivegc.RegistrationRequest{FiveGSRegistrationType: fivegc.InitialRegistration}); err != nil {
		t.Fatal(err)
	}
	established := make(chan error, 1)
	store.hold("PutPDUSessionIfRegistered")
	go func() {
		_, err := stub.EstablishPDUSession(t.Context(), imsi1, establishment(fivegc.IPv4))
		established <- err
	}()
	store.reach(t, "the write of the PDU session")
	return established
}

// wantNotRegistered waits for the held establishment, which must fail
// as one of a registration that has ended.
func wantNotRegistered(t *testing.T, established <-chan error) {
	t.Helper()
	select {
	case err := <-established:
		if !errors.Is(err, fivegc.ErrNotRegistered) {
			t.Errorf("establishment of the ended registration: %v, want %v", err, fivegc.ErrNotRegistered)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the held establishment did not finish")
	}
}

func deregister(t *testing.T, stub *fivegc.FiveGC) {
	t.Helper()
	if _, err := stub.Deregister(t.Context(), imsi1, fivegc.DeregistrationRequest{
		DeregistrationType: fivegc.DeregistrationType{AccessType: fivegc.Access3GPP}}); err != nil {
		t.Fatal(err)
	}
}

// A deregistration that completes after the PDU session establishment
// has checked the registration, and before it keeps the session, must
// not leave a PDU session that belongs to the removed registration.
func TestDeregistrationDuringEstablishmentLeavesNoPDUSession(t *testing.T) {
	store := newPausingStore()
	stub := fivegc.New(stubConf, store, quiet())
	established := startHeldEstablishment(t, stub, store)

	deregister(t, stub)
	close(store.proceed)

	wantNotRegistered(t, established)
	if c, ok := store.UEContext(imsi1); ok {
		t.Errorf("UE context after the deregistration = %+v", c)
	}
	if s, ok := store.PDUSession(ue1Addr); ok {
		t.Errorf("PDU session left without a registration = %+v", s)
	}
}

// The UE deregisters while its establishment is held, registers again
// and sets up PDU session 2. The establishment of the first
// registration then goes on: it must not replace session 2, and must
// not succeed, as the registration it belongs to has ended.
func TestEstablishmentOfAnEndedRegistrationKeepsTheNewSession(t *testing.T) {
	store := newPausingStore()
	stub := fivegc.New(stubConf, store, quiet())
	established := startHeldEstablishment(t, stub, store)

	deregister(t, stub)
	if _, err := stub.Register(t.Context(), imsi1, fivegc.RegistrationRequest{FiveGSRegistrationType: fivegc.InitialRegistration}); err != nil {
		t.Fatal(err)
	}
	second := fivegc.NewULNASTransport(2, fivegc.PDUSessionEstablishmentRequest{PDUSessionID: 2, PTI: 1, PDUSessionType: fivegc.IPv4, SSCMode: fivegc.SSCMode1})
	second.RequestType, second.DNN = fivegc.InitialRequest, dnn
	if _, err := stub.EstablishPDUSession(t.Context(), imsi1, second); err != nil {
		t.Fatalf("establishment of PDU session 2: %v", err)
	}
	close(store.proceed)

	wantNotRegistered(t, established)
	if s, ok := store.PDUSession(ue1Addr); !ok || s.PDUSessionID != 2 {
		t.Errorf("PDU session after the held establishment = %+v, %v; want PDU session 2", s, ok)
	}
}

func register(t *testing.T, stub *fivegc.FiveGC) {
	t.Helper()
	if _, err := stub.Register(t.Context(), imsi1, fivegc.RegistrationRequest{FiveGSRegistrationType: fivegc.InitialRegistration}); err != nil {
		t.Fatal(err)
	}
}

func establishSession1(t *testing.T, stub *fivegc.FiveGC) {
	t.Helper()
	if _, err := stub.EstablishPDUSession(t.Context(), imsi1, establishment(fivegc.IPv4)); err != nil {
		t.Fatalf("establishment of PDU session 1: %v", err)
	}
}

// wait gives what the procedure started in the background returned.
func wait(t *testing.T, done <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not finish", what)
	}
	return nil
}

// stillThere reports a failure unless the UE, registered again, still
// has the PDU session it set up in the new registration.
func stillThere(t *testing.T, stub *fivegc.FiveGC) {
	t.Helper()
	st, err := stub.Status(imsi1)
	if err != nil || st.PDUSession == nil || st.PDUSession.PDUSessionID != 1 {
		t.Errorf("status of the new registration = %+v, %v; want PDU session 1", st, err)
	}
}

// A deregistration has taken the UE context, and is about to release the
// PDU session locally. Before it does, the UE registers again and sets
// up PDU session 1 anew. The release of the deregistration must leave
// that session alone.
func TestLocalReleaseOfAnEndedRegistrationKeepsTheNewSession(t *testing.T) {
	store := newPausingStore()
	stub := fivegc.New(stubConf, store, quiet())
	register(t, stub)
	establishSession1(t, stub)

	store.hold("TakePDUSession")
	deregistered := make(chan error, 1)
	go func() {
		_, err := stub.Deregister(t.Context(), imsi1, fivegc.DeregistrationRequest{
			DeregistrationType: fivegc.DeregistrationType{AccessType: fivegc.Access3GPP}})
		deregistered <- err
	}()
	store.reach(t, "the local release of the deregistration")
	register(t, stub)
	establishSession1(t, stub)
	close(store.proceed)

	if err := wait(t, deregistered, "the deregistration"); err != nil {
		t.Fatal(err)
	}
	stillThere(t, stub)
}

// A second establishment of PDU session 1 has read the registration and
// is about to look for the session it replaces (TS 24.501 6.4.1.7 c).
// Meanwhile the UE deregisters, registers again and sets up PDU session
// 1 in the new registration. The establishment of the ended
// registration must neither release nor replace that session.
func TestReplacementOfAnEndedRegistrationKeepsTheNewSession(t *testing.T) {
	store := newPausingStore()
	stub := fivegc.New(stubConf, store, quiet())
	register(t, stub)
	establishSession1(t, stub)

	store.hold("PDUSession")
	established := make(chan error, 1)
	go func() {
		_, err := stub.EstablishPDUSession(t.Context(), imsi1, establishment(fivegc.IPv4))
		established <- err
	}()
	store.reach(t, "the look for the existing PDU session")
	deregister(t, stub)
	register(t, stub)
	establishSession1(t, stub)
	close(store.proceed)

	if err := wait(t, established, "the establishment of the ended registration"); !errors.Is(err, fivegc.ErrNotRegistered) {
		t.Errorf("establishment of the ended registration: %v, want %v", err, fivegc.ErrNotRegistered)
	}
	stillThere(t, stub)
}

// A release of PDU session 1, by the UE or by the network, has read the
// session and is about to take it. Meanwhile the UE deregisters,
// registers again and sets up PDU session 1 anew. The release must not
// take the session of the new registration.
func TestReleaseOfAnEndedRegistrationKeepsTheNewSession(t *testing.T) {
	for name, release := range map[string]func(*fivegc.FiveGC) error{
		"UE-requested": func(stub *fivegc.FiveGC) error {
			_, err := stub.ReleasePDUSession(t.Context(), imsi1, fivegc.NewULNASTransport(1, fivegc.PDUSessionReleaseRequest{PDUSessionID: 1, PTI: 2}))
			return err
		},
		"network-requested": func(stub *fivegc.FiveGC) error {
			return stub.NetworkRequestedPDUSessionRelease(t.Context(), imsi1, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := newPausingStore()
			stub := fivegc.New(stubConf, store, quiet())
			register(t, stub)
			establishSession1(t, stub)

			store.hold("TakePDUSession")
			released := make(chan error, 1)
			go func() { released <- release(stub) }()
			store.reach(t, "the release")
			deregister(t, stub)
			register(t, stub)
			establishSession1(t, stub)
			close(store.proceed)

			if err := wait(t, released, "the release"); !errors.Is(err, fivegc.ErrNoPDUSession) {
				t.Errorf("release of the ended registration: %v, want %v", err, fivegc.ErrNoPDUSession)
			}
			stillThere(t, stub)
		})
	}
}

// The PCF has added the voice QoS flow of a call to PDU session 1 and is
// about to carry out what follows, the PDU SESSION MODIFICATION COMMAND
// to a UE with no event stream, which then fails the flow. Meanwhile
// the UE deregisters, registers again, and has PDU session 1 with a
// voice QoS flow of its own. The failure of the command of the ended
// registration must leave that flow and its context alone.
func TestFailedCommandOfAnEndedRegistrationKeepsTheNewVoiceQoSFlow(t *testing.T) {
	store := newPausingStore()
	stub := fivegc.New(stubConf, store, quiet())
	af := (&network{t: t, stub: stub}).af()
	register(t, stub)
	establishSession1(t, stub)

	store.hold("PutBinding")
	created := make(chan error, 1)
	go func() {
		_, err := af.client.Create(t.Context(), af.call(n5.FailedResourcesAllocation))
		created <- err
	}()
	store.reach(t, "the binding of the call")
	deregister(t, stub)
	if term := af.termination(); term.TermCause != n5.PDUSessionTermination {
		t.Errorf("termination at the deregistration = %+v", term)
	}
	register(t, stub)
	establishSession1(t, stub)
	// The voice QoS flow of a call of the new registration, which the UE
	// has accepted.
	newCall := fivegc.AppSession{AppSessionID: "new-call", ResourceURI: "http://af.invalid/app-sessions/new-call", NotifURI: af.notifURI,
		Rules: []fivegc.PCCRule{{MedCompN: 1, FiveQI: fivegc.FiveQIConversationalVoice}}}
	if _, err := store.Store.UpdatePDUSession(ue1Addr, func(s *fivegc.PDUSession) error {
		s.VoiceQoSFlow = &fivegc.QoSFlow{QFI: 2, FiveQI: fivegc.FiveQIConversationalVoice, QoSRuleIdentifier: 2, QoSRulePrecedence: 1}
		s.AppSessions = append(s.AppSessions, newCall)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	failed := store.returned("UpdatePDUSession")
	close(store.proceed)

	if err := wait(t, created, "the create of the call"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-failed:
	case <-time.After(5 * time.Second):
		t.Fatal("the failure of the command did not reach the PDU session")
	}
	s, ok := store.PDUSession(ue1Addr)
	if !ok || s.VoiceQoSFlow == nil || len(s.AppSessions) != 1 || s.AppSessions[0].AppSessionID != newCall.AppSessionID {
		t.Errorf("PDU session of the new registration = %+v, %v; want its voice QoS flow and its call", s, ok)
	}
	af.quiet()
}

// Two initial registrations of the same UE overlap: the first has ended
// the registration before it and is releasing its PDU session locally,
// while the second completes and the UE sets up PDU session 1 in it. The
// UE then deregisters. The deregistration must release that session:
// the UE context is the one of the registration the session was set up
// in, whichever registration completed last.
func TestOverlappingRegistrationsLeaveNoSessionAfterDeregistration(t *testing.T) {
	store := newPausingStore()
	stub := fivegc.New(stubConf, store, quiet())
	register(t, stub)
	establishSession1(t, stub)

	store.hold("TakePDUSession")
	first := make(chan error, 1)
	go func() {
		_, err := stub.Register(t.Context(), imsi1, fivegc.RegistrationRequest{FiveGSRegistrationType: fivegc.InitialRegistration})
		first <- err
	}()
	store.reach(t, "the local release of the first registration")
	register(t, stub)
	establishSession1(t, stub)
	close(store.proceed)
	if err := wait(t, first, "the first registration"); err != nil {
		t.Fatal(err)
	}

	deregister(t, stub)
	if s, ok := store.PDUSession(ue1Addr); ok {
		t.Errorf("PDU session left after the deregistration = %+v", s)
	}
}
