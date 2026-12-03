package pcscf

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests of this file have the P-CSCF trace its registered user, and
// read the files that a TCE of internal/tce takes from it. A recording
// that has ended goes to the TCE T4 after its end, at the next round of
// the sweep, so each file takes some 6 seconds to come.

// tracing is a P-CSCF that records for its Trace Sessions, with a
// registered UE, a fake S-CSCF that answers 200 to everything, and a
// TCE.
type tracing struct {
	p        *PCSCF
	pcscf    *sip.Stack
	ue       *sip.Stack
	network  *sip.Stack
	sessions *trace.Sessions
	tce      *tce.TCE
	metrics  *metrics.Registry
	// store is the Store of the P-CSCF, which another instance writes as
	// well.
	store *MemoryStore
}

var traced = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, 1}}

func newTracing(t *testing.T) *tracing {
	t.Helper()
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	kv, kvcfg := kvstore.NewMemoryStore(nil), kvjson.Config{Prefix: "record-test:"}
	h := &tracing{sessions: trace.New(kv, kvcfg, trace.PCSCF), metrics: metrics.NewRegistry(), store: NewMemoryStore()}
	collector, err := tce.New(t.TempDir(), discard)
	if err != nil {
		t.Fatal(err)
	}
	h.tce = collector
	files := collector.FTPServer("trace", "test-password-trace", ftp.PortRange{})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go files.Serve(l)
	t.Cleanup(func() { files.Close() })

	answer := func(st *sip.ServerTransaction) { st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag())) }
	scscf := newStack(t, answer)
	h.ue = newStack(t, answer)
	h.network = newStack(t, func(*sip.ServerTransaction) {})
	locate := locatorFunc(func(string) []sip.Destination {
		return []sip.Destination{{Transport: sip.UDP, Addr: scscf.LocalAddr()}}
	})
	h.p = newPCSCF(t, Config{Host: "pcscf." + domain, Port: 5060, VisitedNetworkID: domain, Metrics: h.metrics,
		TraceSessions: h.sessions,
		Recording: &recorder.Config{SenderName: "pcscf", Instance: "test", Store: kv, KV: kvcfg,
			FTPUser: "trace", FTPPassword: "test-password-trace", FTPPort: uint16(l.Addr().(*net.TCPAddr).Port)},
	}, locate, h.store, nil, quiet())
	t.Cleanup(h.p.Close)
	tr, err := sip.ListenObserved("127.0.0.1:0", quiet(), h.p.TraceObserver())
	if err != nil {
		t.Fatal(err)
	}
	h.pcscf, err = sip.NewStack(tr, sip.Config{Timers: sip.DefaultTimers(), SentBy: tr.LocalAddr().String(),
		Admit: h.p.AdmitUnprotected, OnRequest: h.p.OnRequest}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.pcscf.Close)
	h.p.SetStack(h.pcscf)
	h.p.store.PutAssociation(context.Background(), Association{
		Source:           sip.Destination{Transport: sip.UDP, Addr: h.ue.LocalAddr()},
		SentBy:           h.ue.LocalAddr().String(),
		Contact:          "sip:001010000000001@" + h.ue.LocalAddr().String(),
		PrivateIdentity:  impi,
		PublicIdentities: []string{impu, "tel:+12025550101"},
		ServiceRoute:     []string{"<sip:orig@scscf." + domain + ":5060;lr>"},
		Expires:          time.Now().Add(time.Hour),
	})
	return h
}

// activate has the P-CSCF trace identity.
func (h *tracing) activate(t *testing.T, ref tracefile.TraceReference, identity string) {
	t.Helper()
	p := traceOf()
	p.TraceTarget.TraceTargetValueList = []string{identity}
	p.TraceCollectionEntityIPAddress = netip.MustParseAddr("127.0.0.1")
	if _, _, err := h.sessions.Activate(t.Context(), ref, p); err != nil {
		t.Fatal(err)
	}
}

// relay sends m from from through the P-CSCF and waits for its final
// response.
func (h *tracing) relay(t *testing.T, from *sip.Stack, m *sip.Message) {
	t.Helper()
	ct, err := from.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: h.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the %s got %d, want 200", m.Method, r.StatusCode)
	}
}

// count is the counter name of the P-CSCF.
func (h *tracing) count(t *testing.T, name string) float64 {
	t.Helper()
	var b bytes.Buffer
	if err := h.metrics.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(b.String()) {
		if v, ok := strings.CutPrefix(line, name+`{role="pcscf"} `); ok {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
	}
	return 0
}

// file waits for the file of the recording reference of ref, and gives
// its messages as interface and name.
func (h *tracing) file(t *testing.T, ref tracefile.TraceReference, reference uint16) []string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		list, err := h.tce.Files(ref)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range list.Files {
			if f.TraceRecordingSessionReference != strconv.FormatUint(uint64(reference), 16) &&
				f.TraceRecordingSessionReference != strings.ToUpper(strconv.FormatUint(uint64(reference), 16)) {
				continue
			}
			if f.SenderType != "PCSCF" || f.SenderName != "pcscf" {
				t.Errorf("%s: sent by %s %s, want PCSCF pcscf", f.FileName, f.SenderType, f.SenderName)
			}
			messages, err := h.tce.Messages(ref, f.FileName)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range messages.Messages {
				got = append(got, m.Interface+" "+m.Name)
			}
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("no file of %s %X at the TCE after 15s", ref, reference)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestThePCSCFRecordsWhomItServes: the P-CSCF starts a recording for a
// request from the UE when it asserts the traced user for it, and for a
// request to the UE when its P-Called-Party-ID names the traced user.
// The messages from and to the UE are Gm, those of the network Mw. A
// request to the UE without a P-Called-Party-ID starts nothing, and is
// counted; nor does a request of another user, to the traced user.
func TestThePCSCFRecordsWhomItServes(t *testing.T) {
	t.Parallel()
	h := newTracing(t)
	// The user that the UE sends to is traced, and only appears as the
	// other party.
	other := "sip:" + sip.NewTag() + "@" + domain
	h.activate(t, tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, 2}}, other)
	h.relay(t, h.ue, message(other, "<sip:pcscf."+domain+":5060;lr>"))
	if got := h.count(t, "ims_trace_recordings_started_total"); got != 0 {
		t.Errorf("recordings started = %v for a request that serves no traced user, want 0", got)
	}

	h.activate(t, traced, impu)
	h.relay(t, h.ue, message("sip:sc@"+domain, "<sip:pcscf."+domain+":5060;lr>"))
	toUE := message("sip:001010000000001@"+h.ue.LocalAddr().String(), "<sip:term@pcscf."+domain+":5060;lr>")
	toUE.Add("P-Called-Party-ID", "<"+impu+">")
	h.relay(t, h.network, toUE)
	if got := h.count(t, "ims_trace_recordings_started_total"); got != 2 {
		t.Errorf("recordings started = %v, want 2", got)
	}
	unnamed := message("sip:001010000000001@"+h.ue.LocalAddr().String(), "<sip:term@pcscf."+domain+":5060;lr>")
	h.relay(t, h.network, unnamed)
	if got := h.count(t, "ims_trace_requests_without_called_party_total"); got != 1 {
		t.Errorf("requests without P-Called-Party-ID = %v, want 1", got)
	}
	if got := h.count(t, "ims_trace_recordings_started_total"); got != 2 {
		t.Errorf("recordings started = %v after a request without P-Called-Party-ID, want 2", got)
	}

	if got, want := h.file(t, traced, 0), []string{"Gm MESSAGE", "Mw MESSAGE", "Mw 200 OK", "Gm 200 OK"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("the file of the request from the UE holds %q, want %q", got, want)
	}
	if got, want := h.file(t, traced, 1), []string{"Mw MESSAGE", "Gm MESSAGE", "Gm 200 OK", "Mw 200 OK"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("the file of the request to the UE holds %q, want %q", got, want)
	}
}

// TestThePCSCFTellsAUEThatAnotherInstanceRegistered: a request to a UE
// that registered through another instance of the P-CSCF, whose IP
// association this instance has never read, is recorded with Gm towards
// the UE all the same: the recorder reads the association from the
// store.
func TestThePCSCFTellsAUEThatAnotherInstanceRegistered(t *testing.T) {
	t.Parallel()
	h := newTracing(t)
	h.activate(t, traced, impu)
	elsewhere := newStack(t, func(st *sip.ServerTransaction) { st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag())) })
	// Written by the other instance, so not in what this one holds of
	// the associations.
	if err := h.store.PutAssociation(t.Context(), Association{
		Source:           sip.Destination{Transport: sip.UDP, Addr: elsewhere.LocalAddr()},
		SentBy:           elsewhere.LocalAddr().String(),
		Contact:          "sip:001010000000001@" + elsewhere.LocalAddr().String(),
		PrivateIdentity:  impi,
		PublicIdentities: []string{impu},
		Expires:          time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	toUE := message("sip:001010000000001@"+elsewhere.LocalAddr().String(), "<sip:term@pcscf."+domain+":5060;lr>")
	toUE.Add("P-Called-Party-ID", "<"+impu+">")
	h.relay(t, h.network, toUE)
	if got, want := h.file(t, traced, 0), []string{"Mw MESSAGE", "Gm MESSAGE", "Gm 200 OK", "Mw 200 OK"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("the file holds %q, want %q", got, want)
	}
}
