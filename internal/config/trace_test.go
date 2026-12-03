package config

import (
	"strings"
	"testing"
)

const traceSection = "  trace: {ftp_user: trace, ftp_password: test-password-trace}\n"

// tracing are the roles that record a subscriber trace, each with a node
// of the role alone whose configuration has the trace section, and how
// to read that section.
var tracing = []struct {
	role  string
	yaml  string
	trace func(Config) *Trace
}{
	{"pcscf", `
node: pcscf
roles: [pcscf]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
pcscf:
  sip: {listen: 0.0.0.0:5060, host: pcscf.ims.mnc001.mcc001.3gppnetwork.org}
  visited_network_id: ims.mnc001.mcc001.3gppnetwork.org
` + traceSection, func(c Config) *Trace { return c.PCSCF.Trace }},
	{"scscf", `
node: scscf
roles: [scscf]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
diameter:
  origin_host: scscf.ims.mnc001.mcc001.3gppnetwork.org
  origin_realm: ims.mnc001.mcc001.3gppnetwork.org
  peers:
    - {address: hss.ims.mnc001.mcc001.3gppnetwork.org:3868, origin_host: hss.ims.mnc001.mcc001.3gppnetwork.org, kind: hss}
scscf:
  sip: {listen: 0.0.0.0:5060, host: scscf.ims.mnc001.mcc001.3gppnetwork.org}
` + traceSection, func(c Config) *Trace { return c.SCSCF.Trace }},
}

// A P-CSCF or an S-CSCF with a trace section sends its trace files with
// the account of the section; without one it records nothing.
func TestParseTrace(t *testing.T) {
	for _, r := range tracing {
		t.Run(r.role, func(t *testing.T) {
			cfg, err := Parse(strings.NewReader(r.yaml))
			if err != nil {
				t.Fatal(err)
			}
			if want := (Trace{FTPUser: "trace", FTPPassword: "test-password-trace"}); r.trace(cfg) == nil || *r.trace(cfg) != want {
				t.Errorf("%s.trace = %+v, want %+v", r.role, r.trace(cfg), want)
			}
			without := strings.Replace(r.yaml, traceSection, "", 1)
			if cfg, err := Parse(strings.NewReader(without)); err != nil || r.trace(cfg) != nil {
				t.Errorf("without the section: trace = %+v, %v; want none", r.trace(cfg), err)
			}
		})
	}
}

// The node name is the SenderName of the trace files (TS 32.423 B.1),
// in which a dot would add a field. A node that records turns down a
// name that a file cannot carry; one that records nothing takes it.
func TestParseTraceRejects(t *testing.T) {
	for _, r := range tracing {
		t.Run(r.role, func(t *testing.T) {
			node := "node: " + r.role + "\n"
			for _, tt := range []struct{ name, old, new, want string }{
				{"no user", "ftp_user: trace, ", "", "trace.ftp_user: required"},
				{"no password", ", ftp_password: test-password-trace", "", "trace.ftp_password: required"},
				{"a dot in the node name", node, "node: " + r.role + ".ims\n", `node: "` + r.role + `.ims" names the trace files of ` + r.role + `.trace`},
				{"a space in the node name", node, "node: " + r.role + " 1\n", `node: "` + r.role + ` 1"`},
			} {
				t.Run(tt.name, func(t *testing.T) {
					yaml := strings.Replace(r.yaml, tt.old, tt.new, 1)
					if yaml == r.yaml {
						t.Fatalf("test edit %q did not apply", tt.old)
					}
					if _, err := Parse(strings.NewReader(yaml)); err == nil || !strings.Contains(err.Error(), tt.want) {
						t.Errorf("err = %v, want it to mention %q", err, tt.want)
					}
				})
			}
			dotted := strings.Replace(r.yaml, node, "node: "+r.role+".ims\n", 1)
			without := strings.Replace(dotted, traceSection, "", 1)
			if _, err := Parse(strings.NewReader(without)); err != nil {
				t.Errorf("a node that records nothing, named %s.ims: %v", r.role, err)
			}
		})
	}
}

// TestTheTraceAccountIsTheOneOfTheTCE: every deployment gives the
// P-CSCF and the S-CSCF the account that its tce node takes, so that the
// files of a trace get there. Network A of the interconnection is the
// network of compose.yaml, with its tce node.
func TestTheTraceAccountIsTheOneOfTheTCE(t *testing.T) {
	for tce, nodes := range map[string][]string{
		"../../deploy/compose/tce.yaml": {"../../deploy/compose/pcscf.yaml", "../../deploy/compose/scscf.yaml",
			"../../deploy/redundancy/pcscf.yaml", "../../deploy/redundancy/scscf.yaml",
			"../../deploy/esp/pcscf.yaml", "../../deploy/esp/pcscf-encryption.yaml", "../../deploy/h248/pcscf.yaml",
			"../../deploy/interconnect/a/scscf.yaml"},
		"../../deploy/k8s/base/config/tce.yaml": {"../../deploy/k8s/base/config/pcscf.yaml", "../../deploy/k8s/base/config/scscf.yaml"},
	} {
		collector, err := Load(tce)
		if err != nil {
			t.Fatal(err)
		}
		want := Trace{FTPUser: collector.TCE.FTPUser, FTPPassword: collector.TCE.FTPPassword}
		for _, file := range nodes {
			cfg, err := Load(file)
			if err != nil {
				t.Fatal(err)
			}
			var got *Trace
			switch {
			case cfg.PCSCF != nil:
				got = cfg.PCSCF.Trace
			case cfg.SCSCF != nil:
				got = cfg.SCSCF.Trace
			}
			if got == nil || *got != want {
				t.Errorf("%s: trace %+v, want the account of %s", file, got, tce)
			}
		}
	}
}
