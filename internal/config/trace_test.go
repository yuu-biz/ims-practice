package config

import (
	"strings"
	"testing"
)

const pcscfTraceYAML = `
node: pcscf
roles: [pcscf]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
pcscf:
  sip: {listen: 0.0.0.0:5060, host: pcscf.ims.mnc001.mcc001.3gppnetwork.org}
  visited_network_id: ims.mnc001.mcc001.3gppnetwork.org
  trace: {ftp_user: trace, ftp_password: test-password-trace}
`

// A P-CSCF with a trace section sends its trace files with the account
// of the section; without one it records nothing.
func TestParsePCSCFTrace(t *testing.T) {
	cfg, err := Parse(strings.NewReader(pcscfTraceYAML))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Trace{FTPUser: "trace", FTPPassword: "test-password-trace"}); cfg.PCSCF.Trace == nil || *cfg.PCSCF.Trace != want {
		t.Errorf("pcscf.trace = %+v, want %+v", cfg.PCSCF.Trace, want)
	}
	without := strings.Replace(pcscfTraceYAML, "  trace: {ftp_user: trace, ftp_password: test-password-trace}\n", "", 1)
	if cfg, err := Parse(strings.NewReader(without)); err != nil || cfg.PCSCF.Trace != nil {
		t.Errorf("without the section: trace = %+v, %v; want none", cfg.PCSCF.Trace, err)
	}
}

// The node name is the SenderName of the trace files (TS 32.423 B.1),
// in which a dot would add a field. A node that records turns down a
// name that a file cannot carry; one that records nothing takes it.
func TestParsePCSCFTraceRejects(t *testing.T) {
	for _, tt := range []struct{ name, old, new, want string }{
		{"no user", "ftp_user: trace, ", "", "trace.ftp_user: required"},
		{"no password", ", ftp_password: test-password-trace", "", "trace.ftp_password: required"},
		{"a dot in the node name", "node: pcscf\n", "node: pcscf.ims\n", `node: "pcscf.ims" names the trace files of pcscf.trace`},
		{"a space in the node name", "node: pcscf\n", "node: pcscf 1\n", `node: "pcscf 1"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			yaml := strings.Replace(pcscfTraceYAML, tt.old, tt.new, 1)
			if yaml == pcscfTraceYAML {
				t.Fatalf("test edit %q did not apply", tt.old)
			}
			if _, err := Parse(strings.NewReader(yaml)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
	dotted := strings.Replace(pcscfTraceYAML, "node: pcscf\n", "node: pcscf.ims\n", 1)
	without := strings.Replace(dotted, "  trace: {ftp_user: trace, ftp_password: test-password-trace}\n", "", 1)
	if _, err := Parse(strings.NewReader(without)); err != nil {
		t.Errorf("a node that records nothing, named pcscf.ims: %v", err)
	}
}
