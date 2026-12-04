package tce

import (
	"testing"

	"github.com/yuu-biz/ims-practice/internal/openapitest"
)

// TestOpenAPI sends a request to each operation of openapi.yaml, with
// the answers that the description of the operation names, and checks
// that the handler takes exactly the methods of the document. The files
// that the requests read come over FTP first.
func TestOpenAPI(t *testing.T) {
	n := newNode(t, t.TempDir())
	doc := openapitest.Load(t, "openapi.yaml")
	h := doc.Handler(t, n.tce.Handler())

	r := newRecording(0x1F, register, unauthorized)
	name := r.name()
	if err := upload(n.ftp, name, r.file(t)); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		method, path string
		status       int
	}{
		{"GET", TraceSessionFilesPath(tracedHex), 200},
		{"HEAD", TraceSessionFilesPath(tracedHex), 200},
		{"GET", TraceSessionFilesPath("00F11000FFFF"), 200},
		{"GET", TraceSessionFilesPath("00F1100012A"), 400},
		{"GET", TraceSessionFilePath(tracedHex, name), 200},
		{"GET", TraceSessionFilePath(tracedHex, "B"+name[1:]), 400},
		{"GET", TraceSessionFilePath("00F11000012B", name), 404},
		{"GET", MessagesPath(tracedHex, name), 200},
		{"GET", MessagesPath("00F11000012a", name), 400},
		{"GET", MessagesPath(tracedHex, newRecording(0x21).name()), 404},
		{"DELETE", TraceSessionPath(tracedHex), 204},
		{"DELETE", TraceSessionPath(tracedHex), 204},
		{"DELETE", TraceSessionPath("trace"), 400},
		{"PUT", TraceSessionFilePath(tracedHex, name), 405},
		{"POST", TraceSessionFilesPath(tracedHex), 405},
		{"PUT", PathPrefix + "files/" + name, 404},
		{"GET", TraceSessionsPath, 200},
		{"GET", TraceSessionsPath + "?limit=0", 400},
		{"POST", TraceSessionsPath, 405},
		{"GET", PathPrefix + "trace-sessions/", 404},
	} {
		if a := send(h, step.method, step.path); a.status != step.status {
			t.Errorf("%s %s = %d %s, want %d", step.method, step.path, a.status, a.body, step.status)
		}
	}
	doc.CheckRoutes(t, n.tce.Handler())
	doc.CheckCovered(t)
}
