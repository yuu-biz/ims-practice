package tce

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The paths of the API (see the package documentation).
const (
	PathPrefix        = "/tce/v1/"
	TraceSessionsPath = PathPrefix + "trace-sessions"

	sessionPattern      = TraceSessionsPath + "/{traceReference}"
	sessionFilesPattern = sessionPattern + "/files"
	sessionFilePattern  = sessionFilesPattern + "/{fileName}"
	messagesPattern     = sessionFilePattern + "/messages"
)

// TraceSessionPath is the path of the files of the Trace Reference ref,
// in its 12 hex digits, which a DELETE removes.
func TraceSessionPath(ref string) string { return TraceSessionsPath + "/" + ref }

// TraceSessionFilesPath is the list of the files of ref.
func TraceSessionFilesPath(ref string) string { return TraceSessionPath(ref) + "/files" }

// TraceSessionFilePath is the path of the stored file fileName of ref.
func TraceSessionFilePath(ref, fileName string) string {
	return TraceSessionFilesPath(ref) + "/" + fileName
}

// MessagesPath is the path of the messages of the stored file fileName
// of ref.
func MessagesPath(ref, fileName string) string {
	return TraceSessionFilePath(ref, fileName) + "/messages"
}

// Handler serves the API at the paths of the package documentation.
// It reads and deletes the files; they come over FTP (FTPServer).
func (t *TCE) Handler() http.Handler {
	rt := newRoutes()
	rt.handle(http.MethodGet, TraceSessionsPath, t.listTraceSessions)
	rt.handle(http.MethodGet, sessionFilesPattern, t.listFiles)
	rt.handle(http.MethodDelete, sessionPattern, t.deleteFiles)
	rt.handle(http.MethodGet, sessionFilePattern, t.getFile)
	rt.handle(http.MethodGet, messagesPattern, t.getMessages)
	return rt.handler()
}

// listTraceSessions answers a page of the Trace References, which the
// query asks for as a page of the Trace Sessions of the maintenance API
// is asked for: after and limit.
func (t *TCE) listTraceSessions(w http.ResponseWriter, r *http.Request) {
	q, err := maintenance.ParseTraceSessionsQuery(r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, maintenance.ErrorBody{Error: err.Error()})
		return
	}
	limit := q.Limit
	if limit == 0 {
		limit = maintenance.MaxTraceSessionsLimit
	}
	list, err := t.TraceReferences(q.After, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (t *TCE) listFiles(w http.ResponseWriter, r *http.Request) {
	ref, err := traceReference(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := t.Files(ref)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (t *TCE) deleteFiles(w http.ResponseWriter, r *http.Request) {
	ref, err := traceReference(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := t.Delete(ref); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (t *TCE) getFile(w http.ResponseWriter, r *http.Request) {
	ref, err := traceReference(r)
	if err != nil {
		writeError(w, err)
		return
	}
	b, err := t.Read(ref, r.PathValue("fileName"))
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func (t *TCE) getMessages(w http.ResponseWriter, r *http.Request) {
	ref, err := traceReference(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := t.Messages(ref, r.PathValue("fileName"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// traceReference reads the Trace Reference of the path, in the 12 hex
// digits of a file name.
func traceReference(r *http.Request) (tracefile.TraceReference, error) {
	ref, err := tracefile.ParseTraceReference(r.PathValue("traceReference"))
	if err != nil {
		return tracefile.TraceReference{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	return ref, nil
}

// routes is the mux of the API, which also answers a method that a path
// does not take with 405 and Allow, and an unknown path with 404, both
// with an ErrorBody like every other error.
type routes struct {
	mux   *http.ServeMux
	allow map[string][]string
	order []string
}

func newRoutes() *routes {
	return &routes{mux: http.NewServeMux(), allow: map[string][]string{}}
}

func (rt *routes) handle(method, path string, h http.HandlerFunc) {
	rt.mux.HandleFunc(method+" "+path, h)
	if _, seen := rt.allow[path]; !seen {
		rt.order = append(rt.order, path)
	}
	rt.allow[path] = append(rt.allow[path], method)
	if method == http.MethodGet {
		rt.allow[path] = append(rt.allow[path], http.MethodHead)
	}
}

func (rt *routes) handler() http.Handler {
	for _, path := range rt.order {
		allow := strings.Join(slices.Sorted(slices.Values(rt.allow[path])), ", ")
		rt.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", allow)
			writeJSON(w, http.StatusMethodNotAllowed, maintenance.ErrorBody{Error: r.Method + " is not allowed on " + r.URL.Path})
		})
	}
	rt.mux.HandleFunc(PathPrefix, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, maintenance.ErrorBody{Error: "no such resource: " + r.URL.Path})
	})
	return rt.mux
}

// writeJSON answers with v as JSON. It encodes v first, so that a body
// that cannot be written is answered 500 with an ErrorBody, and not with
// status and no body.
func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		status = http.StatusInternalServerError
		body, _ = json.Marshal(maintenance.ErrorBody{Error: "tce: writing the answer as JSON: " + err.Error()})
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

// writeError answers an error of the operations with its status.
func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrInvalidRequest):
		status = http.StatusBadRequest
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	}
	writeJSON(w, status, maintenance.ErrorBody{Error: err.Error()})
}
