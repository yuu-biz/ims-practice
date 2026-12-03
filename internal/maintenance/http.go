package maintenance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// maxRequestBody bounds the body of a request; the largest, a
// configuration change, is far smaller.
const maxRequestBody = 64 << 10

// Handler serves the API at the paths of the package documentation.
// The node mounts it on its maintenance listener under PathPrefix,
// next to its /metrics.
func (n *Node) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+StatePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, n.State())
	})
	mux.HandleFunc("PUT "+administrativeStatePattern, func(w http.ResponseWriter, r *http.Request) {
		var req AdministrativeStateRequest
		if err := readJSON(w, r, &req); err != nil {
			writeError(w, err)
			return
		}
		s, err := n.SetAdministrativeState(r.PathValue("role"), req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, s)
	})
	mux.HandleFunc("GET "+ConfigurationPath, func(w http.ResponseWriter, r *http.Request) {
		c, err := n.Configuration()
		if err != nil {
			n.internalError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, c)
	})
	mux.HandleFunc("PATCH "+ConfigurationPath, func(w http.ResponseWriter, r *http.Request) {
		var req ConfigurationChangeRequest
		if err := readJSON(w, r, &req); err != nil {
			writeError(w, err)
			return
		}
		change, err := n.ChangeConfiguration(req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, change)
	})
	mux.HandleFunc("GET "+LogLevelPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, LogLevel{Level: n.logLevel.Level()})
	})
	mux.HandleFunc("PUT "+LogLevelPath, func(w http.ResponseWriter, r *http.Request) {
		var req LogLevelRequest
		if err := readJSON(w, r, &req); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, n.SetLogLevel(req))
	})

	mux.HandleFunc("GET "+AlarmsPath, func(w http.ResponseWriter, r *http.Request) {
		f, err := ParseAlarmFilter(r.URL.Query())
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, n.Alarms(f))
	})
	mux.HandleFunc("GET "+AlarmEventsPath, func(w http.ResponseWriter, r *http.Request) {
		q, err := ParseAlarmEventsQuery(r.URL.Query())
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, n.AlarmEvents(r.Context(), q.After, q.Wait))
	})
	mux.HandleFunc("PATCH "+AlarmsPath, func(w http.ResponseWriter, r *http.Request) {
		var req AckStatesRequest
		if err := readJSON(w, r, &req); err != nil {
			writeError(w, err)
			return
		}
		change, err := n.SetAckStates(req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, change)
	})
	mux.HandleFunc("PUT "+ackStatePattern, func(w http.ResponseWriter, r *http.Request) {
		var req AckStateRequest
		if err := readJSON(w, r, &req); err != nil {
			writeError(w, err)
			return
		}
		a, err := n.SetAckState(r.PathValue("id"), req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, a)
	})

	mux.HandleFunc("GET "+traceSessionsPattern, func(w http.ResponseWriter, r *http.Request) {
		role := r.PathValue("role")
		if _, err := n.traceSessions(role); err != nil {
			writeError(w, err)
			return
		}
		q, err := ParseTraceSessionsQuery(r.URL.Query())
		if err != nil {
			writeError(w, err)
			return
		}
		list, err := n.TraceSessions(r.Context(), role, q)
		if err != nil {
			n.writeTraceError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
	mux.HandleFunc("PUT "+traceSessionPattern, func(w http.ResponseWriter, r *http.Request) {
		role, ref, ok := n.traceSessionOf(w, r)
		if !ok {
			return
		}
		var p trace.Parameters
		if err := readJSON(w, r, &p); err != nil {
			writeError(w, err)
			return
		}
		s, created, err := n.ActivateTraceSession(r.Context(), role, ref, p)
		if err != nil {
			n.writeTraceError(w, r, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		writeJSON(w, status, s)
	})
	mux.HandleFunc("GET "+traceSessionPattern, func(w http.ResponseWriter, r *http.Request) {
		role, ref, ok := n.traceSessionOf(w, r)
		if !ok {
			return
		}
		s, err := n.TraceSession(r.Context(), role, ref)
		if err != nil {
			n.writeTraceError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, s)
	})
	mux.HandleFunc("DELETE "+traceSessionPattern, func(w http.ResponseWriter, r *http.Request) {
		role, ref, ok := n.traceSessionOf(w, r)
		if !ok {
			return
		}
		if err := n.DeactivateTraceSession(r.Context(), role, ref); err != nil {
			n.writeTraceError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// The patterns without a method take the methods that the ones
	// above do not, so that a 405 has a JSON body like every other
	// error.
	for path, allow := range map[string]string{
		StatePath:                  "GET, HEAD",
		ConfigurationPath:          "GET, HEAD, PATCH",
		administrativeStatePattern: "PUT",
		LogLevelPath:               "GET, HEAD, PUT",
		AlarmsPath:                 "GET, HEAD, PATCH",
		AlarmEventsPath:            "GET, HEAD",
		ackStatePattern:            "PUT",
		traceSessionsPattern:       "GET, HEAD",
		traceSessionPattern:        "DELETE, GET, HEAD, PUT",
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", allow)
			writeJSON(w, http.StatusMethodNotAllowed, ErrorBody{Error: r.Method + " is not allowed on " + r.URL.Path})
		})
	}
	mux.HandleFunc(PathPrefix, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, ErrorBody{Error: "no such resource: " + r.URL.Path})
	})
	return mux
}

// traceSessionOf reads the role and the Trace Reference of the path of
// a Trace Session. For a role without Trace Sessions it answers 404,
// and then for a Trace Reference that does not read 400, and returns
// false.
func (n *Node) traceSessionOf(w http.ResponseWriter, r *http.Request) (string, tracefile.TraceReference, bool) {
	role := r.PathValue("role")
	if _, err := n.traceSessions(role); err != nil {
		writeError(w, err)
		return "", tracefile.TraceReference{}, false
	}
	ref, err := parseTraceReference(r.PathValue("traceReference"))
	if err != nil {
		writeError(w, err)
		return "", tracefile.TraceReference{}, false
	}
	return role, ref, true
}

// readJSON decodes the body of r into v, refusing unknown fields and
// anything after the value.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: body: %v", ErrInvalidRequest, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: body: more than one JSON value", ErrInvalidRequest)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeError answers an error of the operations with its status.
func writeError(w http.ResponseWriter, err error) {
	status, body := errorAnswer(err)
	writeJSON(w, status, body)
}

// errorAnswer is the status and the body of the answer to err. An error
// that none of the operations names, such as a failure of a store, is
// 500.
func errorAnswer(err error) (int, ErrorBody) {
	status := http.StatusInternalServerError
	body := ErrorBody{Error: err.Error()}
	var refused *SettingsRefusedError
	switch {
	case errors.As(err, &refused):
		status = http.StatusBadRequest
		body.Settings = refused.Settings
	case errors.Is(err, ErrInvalidRequest), errors.Is(err, trace.ErrInvalidParameters):
		status = http.StatusBadRequest
	case errors.Is(err, ErrUnknownFunction), errors.Is(err, ErrUnknownAlarm),
		errors.Is(err, ErrNoTraceSessions), errors.Is(err, trace.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrInvalidTransition), errors.Is(err, ErrStaleGeneration), errors.Is(err, trace.ErrConflict):
		status = http.StatusConflict
	}
	return status, body
}

// writeTraceError answers an error of the Trace Sessions of a role as
// writeError does. A 500 there is a failure of the store of the role,
// which the element manager can only send its request again for, so the
// node also logs it for its operator.
func (n *Node) writeTraceError(w http.ResponseWriter, r *http.Request, err error) {
	status, body := errorAnswer(err)
	if status == http.StatusInternalServerError {
		n.log.Error("maintenance API failed", "method", r.Method, "path", r.URL.Path, "error", err.Error())
	}
	writeJSON(w, status, body)
}

// internalError answers a failure of the node's own callbacks, such as
// a view that holds a secret. The details go to the log, where the
// node's operator can read them, but not the secret's value, which
// CheckRedacted never puts in its error.
func (n *Node) internalError(w http.ResponseWriter, r *http.Request, err error) {
	n.log.Error("maintenance API failed", "method", r.Method, "path", r.URL.Path, "error", err.Error())
	writeJSON(w, http.StatusInternalServerError, ErrorBody{Error: "the node could not build the answer: " + err.Error()})
}
