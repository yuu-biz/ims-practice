package maintenance

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/openapitest"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// checkedHandler is the handler of n with every exchange checked
// against openapi.yaml, which the tests of the package go through.
func checkedHandler(t *testing.T, n *Node) http.Handler {
	t.Helper()
	return openapitest.Load(t, "openapi.yaml").Handler(t, n.Handler())
}

// TestOpenAPI sends a request to each operation of openapi.yaml, with
// the answers that the description of the operation names, and checks
// that the handler takes exactly the methods of the document.
func TestOpenAPI(t *testing.T) {
	tn := newTestNode(t)
	doc := openapitest.Load(t, "openapi.yaml")
	h := doc.Handler(t, tn.node.Handler())
	mustRaise(t, tn.node, Alarm{AlarmIdentity: pcrfDown, PerceivedSeverity: Major, AdditionalText: "no answer to 3 DWR"})
	id := alarms(t, tn, AlarmFilter{}).AlarmRecords[0].AlarmID
	traceRef := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, 1}}
	otherTraceRef := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, 2}}
	const traceBody = `{"trace_target": {"trace_target_type": "PUBLIC_ID", "trace_target_value_list": ["sip:001010000000001@ims.mnc001.mcc001.3gppnetwork.org"]},
		"trace_depth": "Maximum", "list_of_interfaces": ["Gm"], "triggering_events": ["SIPSESSION_STANDALONETRANSACTION"],
		"trace_collection_entity_ip_address": "192.0.2.80", "job_type": "TRACE_ONLY", "trace_reporting_format": "FILE_BASED"}`

	for _, r := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", StatePath, "", 200},
		{"HEAD", StatePath, "", 200},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "SHUTTINGDOWN", "timeout_seconds": 30, "operator": "alice"}`, 200},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "LOCKED"}`, 200},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "SHUTTINGDOWN"}`, 409},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "UNLOCKED"}`, 200},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "SHUTTINGDOWN", "timeout_seconds": 86401}`, 400},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "SHUTTINGDOWN", "timeout_seconds": 18446744074}`, 400},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "SHUTTINGDOWN", "timeout_seconds": 86400}`, 200},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "LOCKED"}`, 200},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "UNLOCKED"}`, 200},
		{"PUT", AdministrativeStatePath("pcscf"), `{"administrative_state": "OPEN"}`, 400},
		{"PUT", AdministrativeStatePath("mgcf"), `{"administrative_state": "LOCKED"}`, 404},
		{"GET", ConfigurationPath, "", 200},
		{"PATCH", ConfigurationPath, `{"settings": {"pcscf.max_sessions": 50}, "operator": "alice", "comment": "night"}`, 200},
		{"PATCH", ConfigurationPath, `{"settings": {"pcscf.max_sessions": 50}}`, 200},
		{"PATCH", ConfigurationPath, `{"settings": {"pcscf.max_sessions": 0}}`, 400},
		{"PATCH", ConfigurationPath, `{"settings": {"pcscf.retry_after": 10}, "generation": 1}`, 409},
		{"GET", LogLevelPath, "", 200},
		{"PUT", LogLevelPath, `{"level": "DEBUG", "operator": "alice"}`, 200},
		{"PUT", LogLevelPath, `{"level": "LOUD"}`, 400},
		{"PUT", LogLevelPath, `{"operator": "alice"}`, 400},
		{"PUT", LogLevelPath, `{}`, 400},
		{"PUT", LogLevelPath, `null`, 400},
		{"GET", AlarmsPath, "", 200},
		{"GET", AlarmsPath + "?cleared=false&min_severity=MINOR", "", 200},
		{"GET", AlarmsPath + "?cleared=true", "", 200},
		{"GET", AlarmsPath + "?severity=MAJOR", "", 400},
		{"GET", AlarmEventsPath, "", 200},
		{"GET", AlarmEventsPath + "?after=1&wait=0", "", 200},
		{"GET", AlarmEventsPath + "?wait=31", "", 400},
		{"GET", AlarmEventsPath + "?since=1", "", 400},
		{"PATCH", AlarmsPath, `{"ack_states": {"` + id + `": {"ack_state": "UNACKNOWLEDGED", "operator": "alice", "ack_system_id": "oss-1"}}}`, 200},
		{"PATCH", AlarmsPath, `{"ack_states": {"` + id + `": {"ack_state": "SEEN"}}}`, 400},
		{"PATCH", AlarmsPath, `{"ack_states": {"` + id + `": {"ack_state": "ACKNOWLEDGED"}}}`, 400},
		{"PATCH", AlarmsPath, `{"ack_states": {"0000000000000000": {"ack_state": "ACKNOWLEDGED", "operator": "alice"}}}`, 404},
		{"PUT", AckStatePath(id), `{"ack_state": "ACKNOWLEDGED", "operator": "alice"}`, 200},
		{"PUT", AckStatePath(id), `{"ack_state": "SEEN"}`, 400},
		{"PUT", AckStatePath(id), `{"ack_state": "UNACKNOWLEDGED"}`, 400},
		{"PUT", AckStatePath(id), `{"ack_state": "UNACKNOWLEDGED", "operator": ""}`, 400},
		{"PUT", AckStatePath("0000000000000000"), `{"ack_state": "ACKNOWLEDGED", "operator": "alice"}`, 404},
		{"PUT", TraceSessionPath("pcscf", traceRef), traceBody, 201},
		{"PUT", TraceSessionPath("pcscf", traceRef), traceBody, 200},
		{"PUT", TraceSessionPath("pcscf", traceRef), strings.Replace(traceBody, `"Maximum"`, `"MaximumWithoutVendorSpecificExtension"`, 1), 409},
		{"PUT", TraceSessionPath("pcscf", otherTraceRef), traceBody, 409},
		{"PUT", TraceSessionPath("pcscf", otherTraceRef), strings.Replace(traceBody, `"Maximum"`, `"Minimum"`, 1), 400},
		{"PUT", TraceSessionPath("pcscf", otherTraceRef), strings.Replace(traceBody, `"Gm"`, `"Mr"`, 1), 400},
		{"PUT", TraceSessionPath("pcscf", otherTraceRef), strings.Replace(traceBody, `"192.0.2.80"`, `"tce"`, 1), 400},
		{"PUT", TraceSessionPath("pcscf", otherTraceRef), strings.Replace(traceBody, `"job_type"`, `"trace_reference": "00F110000001", "job_type"`, 1), 400},
		{"PUT", TraceSessionsPath("pcscf") + "/00f110000002", traceBody, 400},
		{"PUT", TraceSessionsPath("pcscf") + "/A0F110000002", traceBody, 400},
		{"PUT", TraceSessionPath("icscf", otherTraceRef), traceBody, 404},
		{"PUT", TraceSessionPath("mgcf", otherTraceRef), traceBody, 404},
		{"GET", TraceSessionsPath("pcscf"), "", 200},
		{"GET", TraceSessionsPath("pcscf") + "?limit=1&after=00F110000000", "", 200},
		{"GET", TraceSessionsPath("pcscf") + "?limit=0", "", 400},
		{"GET", TraceSessionsPath("pcscf") + "?limit=1001", "", 400},
		{"GET", TraceSessionsPath("pcscf") + "?after=1", "", 400},
		{"GET", TraceSessionsPath("pcscf") + "?page=2", "", 400},
		{"GET", TraceSessionsPath("icscf"), "", 404},
		{"GET", TraceSessionPath("pcscf", traceRef), "", 200},
		{"GET", TraceSessionPath("pcscf", otherTraceRef), "", 404},
		{"GET", TraceSessionsPath("pcscf") + "/00F11", "", 400},
		{"DELETE", TraceSessionPath("pcscf", traceRef), "", 204},
		{"DELETE", TraceSessionPath("pcscf", traceRef), "", 204},
		{"DELETE", TraceSessionPath("pcscf", otherTraceRef), "", 204},
		{"DELETE", TraceSessionsPath("pcscf") + "/00F11", "", 400},
		{"DELETE", TraceSessionPath("icscf", traceRef), "", 404},
		{"GET", TraceSessionPath("pcscf", traceRef), "", 200},
		{"PUT", TraceSessionPath("pcscf", traceRef), traceBody, 409},
		{"GET", PathPrefix + "counters", "", 404},
		{"DELETE", StatePath, "", 405},
	} {
		rec := httptest.NewRecorder()
		var body io.Reader
		if r.body != "" {
			body = strings.NewReader(r.body)
		}
		h.ServeHTTP(rec, httptest.NewRequest(r.method, r.path, body))
		if rec.Code != r.status {
			t.Errorf("%s %s %s = %d %s, want %d", r.method, r.path, r.body, rec.Code, rec.Body, r.status)
		}
	}
	doc.CheckRoutes(t, tn.node.Handler())
	doc.CheckCovered(t)
}
