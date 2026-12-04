package oam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// tceClient is the TCE as the OAM knows it: the API that it reads the
// trace files from (internal/tce), and the host that the nodes send the
// files to.
type tceClient struct {
	base string
	http *http.Client
	// host is the host of the URL of the API, which the nodes reach on
	// port 21 to send the files over FTP.
	host string
	// addr is the host when the URL names it by an IP address.
	addr netip.Addr
}

// newTCEClient is the TCE at base. Its client follows no redirect, as
// that of the notifications does not: the API of the TCE answers with
// none, and an answer that sends the OAM elsewhere is no file of the
// TCE.
func newTCEClient(base string, httpClient *http.Client) (*tceClient, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("oam: TCE %q is not an http or https URL", base)
	}
	client := *httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c := &tceClient{base: strings.TrimSuffix(base, "/"), http: &client, host: u.Hostname()}
	if a, err := netip.ParseAddr(c.host); err == nil {
		if c.addr, err = trace.CollectionEntityAddress(a); err != nil {
			return nil, fmt.Errorf("oam: TCE %q: the address %v", base, err)
		}
	}
	return c, nil
}

// The API of the TCE (internal/tce) as the OAM reads it:
//
//	GET    /tce/v1/trace-sessions/{traceReference}/files
//	GET    /tce/v1/trace-sessions/{traceReference}/files/{fileName}
//	GET    /tce/v1/trace-sessions/{traceReference}/files/{fileName}/messages
//	DELETE /tce/v1/trace-sessions/{traceReference}

// The bounds of the answers that the OAM reads. A file is at most
// tce.MaxFileSize. Its messages are in it as hex, two octets for each
// octet of a message, and come back as SIP text in JSON, in which a line
// break takes four octets, so they are at most about twice as long as
// the file. An entry of the list of files is about 250 octets, so the
// bound of the list holds some 30 000 files, one per recording, far more
// than one subscriber's calls and registrations at the scale of this
// network.
const (
	maxMessagesBody = 2 * tce.MaxFileSize
	maxFileListBody = 8 << 20
)

// files reads the list of the files of ref.
func (c *tceClient) files(ctx context.Context, ref tracefile.TraceReference) (tce.FileList, error) {
	var list tce.FileList
	err := c.getJSON(ctx, tce.TraceSessionFilesPath(ref.String()), false, maxFileListBody, &list)
	return list, err
}

// file reads the file fileName of ref as the TCE received it.
func (c *tceClient) file(ctx context.Context, ref tracefile.TraceReference, fileName string) ([]byte, error) {
	resp, err := c.send(ctx, http.MethodGet, tce.TraceSessionFilePath(ref.String(), url.PathEscape(fileName)), true)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return readBounded(resp, tce.MaxFileSize)
}

// messages reads the messages of the file fileName of ref.
func (c *tceClient) messages(ctx context.Context, ref tracefile.TraceReference, fileName string) (tce.MessageList, error) {
	var list tce.MessageList
	err := c.getJSON(ctx, tce.MessagesPath(ref.String(), url.PathEscape(fileName)), true, maxMessagesBody, &list)
	return list, err
}

// deleteFiles removes every file of ref, which the TCE does also when it
// has none.
func (c *tceClient) deleteFiles(ctx context.Context, ref tracefile.TraceReference) error {
	resp, err := c.send(ctx, http.MethodDelete, tce.TraceSessionPath(ref.String()), false)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *tceClient) getJSON(ctx context.Context, path string, aboutFile bool, limit int64, v any) error {
	resp, err := c.send(ctx, http.MethodGet, path, aboutFile)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := readBounded(resp, limit)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%w: the TCE answered GET %s with no list: %v", ErrUpstream, path, err)
	}
	return nil
}

func readBounded(resp *http.Response, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w: reading the answer of the TCE: %v", ErrUpstream, err)
	case int64(len(b)) > limit:
		return nil, fmt.Errorf("%w: the answer of the TCE is longer than %d octets", ErrUpstream, limit)
	}
	return b, nil
}

// send makes the request and returns an answer with a success status,
// or the error. A request about one file passes the 400 and the 404 of
// the TCE on, as a file name that the TCE does not take and a file that
// it does not hold. Any other failure, a 404 to a list or a removal
// among them, as those are of every Trace Reference, is ErrUpstream.
func (c *tceClient) send(ctx context.Context, method, path string, aboutFile bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w: the TCE did not answer %s %s in time", ErrUpstream, method, path)
		}
		return nil, fmt.Errorf("%w: the TCE did not answer %s %s: %v", ErrUpstream, method, path, err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	var body maintenance.ErrorBody
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxRequestBody))
	if json.Unmarshal(b, &body) != nil || body.Error == "" {
		body.Error = strings.TrimSpace(string(b))
	}
	switch {
	case aboutFile && resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: the TCE: %s", ErrNotFound, body.Error)
	case aboutFile && resp.StatusCode == http.StatusBadRequest:
		return nil, fmt.Errorf("%w: the TCE: %s", ErrInvalidRequest, body.Error)
	}
	return nil, fmt.Errorf("%w: the TCE answered %s %s with %d: %s", ErrUpstream, method, path, resp.StatusCode, body.Error)
}
