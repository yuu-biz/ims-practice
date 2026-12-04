package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The bounds of what the Lab reads from the TCE for one overlay. Each
// one keeps a request of the page from holding the Lab, or the TCE, for
// long, whatever the TCE holds.
const (
	// tceCallWithin bounds each request to the TCE.
	tceCallWithin = 5 * time.Second
	// maxTraceSessions bounds the Trace References that one overlay
	// looks at: the first page of the list of the TCE, of this length.
	// A network for learning has a few trace jobs, one Trace Reference
	// each.
	maxTraceSessions = 100
	// maxTraceFiles bounds the files that one overlay reads. One call
	// of a traced user leaves a few files at each of the S-CSCF and the
	// P-CSCF, one per Call-ID, and its registration a few more.
	maxTraceFiles = 32
	// maxTraceOctets bounds the octets of all the files that one
	// overlay reads, so four files of the largest size that the TCE
	// takes.
	maxTraceOctets = 4 * tce.MaxFileSize
	// maxReferenceListBody bounds a page of Trace References, one more
	// than maxTraceSessions: 12 digits and 3 octets of JSON each.
	maxReferenceListBody = 4 << 10
	// maxFileListBody bounds the list of the files of one Trace
	// Reference. An entry is about 250 octets, so the bound holds some
	// 4000 files, more than one subscriber's calls and registrations at
	// the scale of this network.
	maxFileListBody = 1 << 20
	// maxErrorText bounds what the Lab keeps of the body of an answer
	// that is not 200, for its log and its own answer: the error text of
	// the TCE is one line.
	maxErrorText = 200
)

// errOverBudget is a file longer than what is left of maxTraceOctets.
var errOverBudget = errors.New("the file is longer than what is left of the octets that one overlay reads")

// tceReader reads the trace files that the Trace Collection Entity
// keeps, over its HTTP API (package tce). It only reads, and keeps
// nothing from one request to the next.
type tceReader struct {
	base string
	http *http.Client
}

// newTCEReader is the TCE at base, or nil for "". Its client follows no
// redirect: the API of the TCE answers with none, and an answer that
// sends the Lab elsewhere is no list of the TCE.
func newTCEReader(base string) (*tceReader, error) {
	if base == "" {
		return nil, nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.Host == "" {
		return nil, fmt.Errorf("lab: TCE %q is not an http URL", base)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: proxyDialTimeout}).DialContext
	return &tceReader{base: strings.TrimSuffix(base, "/"), http: &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// traceReferences reads the first maxTraceSessions of the Trace
// References that the TCE keeps files of, and whether it keeps files of
// more. A page names a next page whenever it is full, also when no
// Trace Reference is left for it, so the Lab asks for one more than it
// reads and looks at whether the TCE gave it.
func (r *tceReader) traceReferences(ctx context.Context) ([]tracefile.TraceReference, bool, error) {
	var page tce.TraceReferenceList
	path := tce.TraceSessionsPath + "?limit=" + strconv.Itoa(maxTraceSessions+1)
	if err := r.getJSON(ctx, path, maxReferenceListBody, &page); err != nil {
		return nil, false, err
	}
	more := len(page.TraceReferences) > maxTraceSessions
	if more {
		page.TraceReferences = page.TraceReferences[:maxTraceSessions]
	}
	refs := make([]tracefile.TraceReference, 0, len(page.TraceReferences))
	for _, s := range page.TraceReferences {
		ref, err := tracefile.ParseTraceReference(s)
		if err != nil {
			return nil, false, fmt.Errorf("the TCE lists %q as a Trace Reference: %v", s, err)
		}
		refs = append(refs, ref)
	}
	return refs, more, nil
}

// files reads the list of the files of ref.
func (r *tceReader) files(ctx context.Context, ref tracefile.TraceReference) ([]tce.StoredFile, error) {
	var list tce.FileList
	err := r.getJSON(ctx, tce.TraceSessionFilesPath(url.PathEscape(ref.String())), maxFileListBody, &list)
	return list.Files, err
}

// file reads the file fileName of ref, as the TCE received it, when it
// is at most limit octets long; errOverBudget when it is longer, and
// errGone when the TCE no longer holds it.
func (r *tceReader) file(ctx context.Context, ref tracefile.TraceReference, fileName string, limit int64) ([]byte, error) {
	b, err := r.get(ctx, tce.TraceSessionFilePath(url.PathEscape(ref.String()), url.PathEscape(fileName)), limit)
	if errors.Is(err, errTooLong) {
		return nil, errOverBudget
	}
	return b, err
}

func (r *tceReader) getJSON(ctx context.Context, path string, limit int64, v any) error {
	b, err := r.get(ctx, path, limit)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("the TCE answered GET %s with no list: %v", path, err)
	}
	return nil
}

var (
	// errTooLong is an answer of the TCE longer than its bound.
	errTooLong = errors.New("the answer of the TCE is too long")
	// errGone is a 404 of the TCE to a path that it listed, such as a
	// file of a Trace Reference that the OAM deleted since.
	errGone = errors.New("the TCE no longer holds it")
)

// get reads the body of the answer to GET path, at most limit octets,
// within tceCallWithin.
func (r *tceReader) get(ctx context.Context, path string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, tceCallWithin)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.base+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the TCE did not answer GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorText+1))
		text := strings.TrimSpace(strings.ToValidUTF8(string(b), "\uFFFD"))
		if len(b) > maxErrorText {
			text = strings.ToValidUTF8(text[:maxErrorText], "") + "..."
		}
		err := fmt.Errorf("the TCE answered GET %s with %d: %s", path, resp.StatusCode, text)
		if resp.StatusCode == http.StatusNotFound {
			err = fmt.Errorf("%w: %v", errGone, err)
		}
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("reading the answer of the TCE to GET %s: %v", path, err)
	case int64(len(b)) > limit:
		return nil, fmt.Errorf("GET %s: %w: more than %d octets", path, errTooLong, limit)
	}
	return b, nil
}
