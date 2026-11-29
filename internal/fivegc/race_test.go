package fivegc_test

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/fivegc"
)

// pausingStore holds the first PDU session write of a PDU session
// establishment until the test lets it go, so that a test chooses what
// happens between the check of the registration and the write. Later
// writes go through.
type pausingStore struct {
	fivegc.Store
	held    atomic.Bool
	reached chan struct{}
	proceed chan struct{}
}

func newPausingStore() *pausingStore {
	return &pausingStore{Store: fivegc.NewMemoryStore(), reached: make(chan struct{}), proceed: make(chan struct{})}
}

func (s *pausingStore) PutPDUSessionIfRegistered(p fivegc.PDUSession, registrationID string) error {
	if s.held.CompareAndSwap(false, true) {
		close(s.reached)
		<-s.proceed
	}
	return s.Store.PutPDUSessionIfRegistered(p, registrationID)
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
	go func() {
		_, err := stub.EstablishPDUSession(t.Context(), imsi1, establishment(fivegc.IPv4))
		established <- err
	}()
	select {
	case <-store.reached:
	case <-time.After(5 * time.Second):
		t.Fatal("the establishment did not reach the write of the PDU session")
	}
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
