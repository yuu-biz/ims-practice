package tce

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/openapitest"
)

// TestOpenAPI sends a request to each operation of openapi.yaml, with
// the answers that the description of the operation names, and checks
// that the handler takes exactly the methods of the document.
func TestOpenAPI(t *testing.T) {
	tce, err := New(t.TempDir(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	doc := openapitest.Load(t, "openapi.yaml")
	h := doc.Handler(t, tce.Handler())
	api, err := maintenance.New(maintenance.Config{Node: "tce", LogLevel: new(slog.LevelVar),
		Functions: []maintenance.Function{tce.Function()}, Configuration: func() any { return struct{}{} }})
	if err != nil {
		t.Fatal(err)
	}
	managed := api.ManagedFunction("tce")
	tce.Manage(managed)

	r := newRecording(0x1F, register, unauthorized)
	name, file := r.name(), r.file(t)
	other := newRecording(0x1F, register).file(t)
	locked := newRecording(0x20, register)
	big := append(bytes.Clone(file), bytes.Repeat([]byte(" "), MaxFileSize)...)
	for _, step := range []struct {
		method, path string
		body         []byte
		status       int
		before       func()
	}{
		{"PUT", FilePath(name), file, 201, nil},
		{"PUT", FilePath(name), file, 200, nil},
		{"PUT", FilePath(name), other, 409, nil},
		{"PUT", FilePath(name), []byte("<traceCollecFile/>"), 400, nil},
		{"PUT", FilePath("x%2F" + name), file, 400, nil},
		{"PUT", FilePath(name), big, 413, nil},
		{"PUT", FilePath(locked.name()), locked.file(t), 503, func() { managed.Lock() }},
		{"PUT", FilePath(locked.name()), locked.file(t), 201, func() { managed.Unlock() }},
		{"GET", TraceSessionFilesPath(tracedHex), nil, 200, nil},
		{"HEAD", TraceSessionFilesPath(tracedHex), nil, 200, nil},
		{"GET", TraceSessionFilesPath("00F11000FFFF"), nil, 200, nil},
		{"GET", TraceSessionFilesPath("00F1100012A"), nil, 400, nil},
		{"GET", TraceSessionFilePath(tracedHex, name), nil, 200, nil},
		{"GET", TraceSessionFilePath(tracedHex, "B"+name[1:]), nil, 400, nil},
		{"GET", TraceSessionFilePath("00F11000012B", name), nil, 404, nil},
		{"GET", MessagesPath(tracedHex, name), nil, 200, nil},
		{"GET", MessagesPath("00F11000012a", name), nil, 400, nil},
		{"GET", MessagesPath(tracedHex, newRecording(0x21).name()), nil, 404, nil},
		{"DELETE", TraceSessionPath(tracedHex), nil, 204, nil},
		{"DELETE", TraceSessionPath(tracedHex), nil, 204, nil},
		{"DELETE", TraceSessionPath("trace"), nil, 400, nil},
		{"GET", FilePath(name), nil, 405, nil},
		{"POST", TraceSessionFilesPath(tracedHex), nil, 405, nil},
		{"GET", PathPrefix + "trace-sessions", nil, 404, nil},
	} {
		if step.before != nil {
			step.before()
		}
		if a := send(h, step.method, step.path, step.body); a.status != step.status {
			t.Errorf("%s %s = %d %s, want %d", step.method, step.path, a.status, a.body, step.status)
		}
	}
	doc.CheckRoutes(t, tce.Handler())
	doc.CheckCovered(t)
}
