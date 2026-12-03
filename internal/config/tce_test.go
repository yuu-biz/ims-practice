package config

import (
	"net"
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const tceYAML = `
node: tce
roles: [tce]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
tce:
  ftp_listen: 0.0.0.0:21
  ftp_passive_ports: {min: 30000, max: 30009}
  ftp_user: trace
  ftp_password: test-password-trace
  http_listen: 0.0.0.0:8080
  data_dir: /var/lib/ims/tce
maintenance: {listen: 0.0.0.0:8085}
`

func TestParseTCE(t *testing.T) {
	cfg, err := Parse(strings.NewReader(tceYAML))
	if err != nil {
		t.Fatal(err)
	}
	want := TCE{FTPListen: "0.0.0.0:21", FTPPassiveMin: 30000, FTPPassiveMax: 30009,
		FTPUser: "trace", FTPPassword: "test-password-trace",
		HTTPListen: "0.0.0.0:8080", DataDir: "/var/lib/ims/tce"}
	if cfg.TCE == nil || *cfg.TCE != want {
		t.Errorf("tce = %+v, want %+v", cfg.TCE, want)
	}
	// The TCE speaks neither SIP nor Diameter.
	if cfg.Diameter != nil || !slices.Equal(cfg.Roles, []Role{RoleTCE}) {
		t.Errorf("roles %v, diameter %+v; want the tce role alone and no Diameter", cfg.Roles, cfg.Diameter)
	}
}

func TestParseRejectsTCE(t *testing.T) {
	for _, tt := range []struct {
		name, old, new, wantErr string
	}{
		{"listen without a port", "http_listen: 0.0.0.0:8080", "http_listen: 0.0.0.0", "tce: http_listen"},
		{"no directory", "  data_dir: /var/lib/ims/tce\n", "", "tce: data_dir"},
		{"the maintenance listener on the port of the API", "{listen: 0.0.0.0:8085}", "{listen: 0.0.0.0:8080}",
			"the API of the tce role and the maintenance listener both listen on port 8080"},
		{"no FTP listener", "  ftp_listen: 0.0.0.0:21\n", "", "tce: ftp_listen"},
		{"no passive ports", "  ftp_passive_ports: {min: 30000, max: 30009}\n", "", "tce: ftp_passive_ports: 0-0"},
		{"passive ports the wrong way round", "{min: 30000, max: 30009}", "{min: 30009, max: 30000}", "tce: ftp_passive_ports: 30009-30000"},
		{"the control port among the passive ports", "{min: 30000, max: 30009}", "{min: 20, max: 30}", "holds the port of ftp_listen"},
		{"a passive port on the port of the API", "{min: 30000, max: 30009}", "{min: 8080, max: 8089}",
			"the API of the tce role and a passive data port of the tce role both listen on port 8080"},
		{"no user", "  ftp_user: trace\n", "", "tce: ftp_user"},
		{"no password", "  ftp_password: test-password-trace\n", "", "tce: ftp_password"},
		{"the FTP listener on the port of the API", "ftp_listen: 0.0.0.0:21", "ftp_listen: 0.0.0.0:8080",
			"the FTP server of the tce role and the API of the tce role both listen on port 8080"},
		{"a Diameter peer", "tce:\n", "diameter:\n  origin_host: a\n  origin_realm: b\ntce:\n", "diameter"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			edited := strings.Replace(tceYAML, tt.old, tt.new, 1)
			if edited == tceYAML {
				t.Fatalf("the document has no %q to replace", tt.old)
			}
			if _, err := Parse(strings.NewReader(edited)); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Parse = %v, want an error about %s", err, tt.wantErr)
			}
		})
	}

	// The section belongs to the role, both ways round.
	roleOnly := tceYAML[:strings.Index(tceYAML, "tce:\n")] + tceYAML[strings.Index(tceYAML, "maintenance:"):]
	if _, err := Parse(strings.NewReader(roleOnly)); err == nil || !strings.Contains(err.Error(), "tce: required for the tce role") {
		t.Errorf("the tce role without its section: %v", err)
	}
	sectionOnly := labYAML + tceYAML[strings.Index(tceYAML, "tce:\n"):strings.Index(tceYAML, "maintenance:")]
	if _, err := Parse(strings.NewReader(sectionOnly)); err == nil || !strings.Contains(err.Error(), "only the tce role") {
		t.Errorf("the tce section on a node without the role: %v", err)
	}
}

// One node may run the TCE beside another role that serves HTTP, on
// another port.
func TestParseRefusesTheTCEOnThePortOfTheOAM(t *testing.T) {
	const both = `
node: management
roles: [oam, tce]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
oam:
  http_listen: 0.0.0.0:8080
  nodes:
    - {name: hss, roles: [hss], maintenance: "http://hss:8085"}
tce:
  ftp_listen: 0.0.0.0:21
  ftp_passive_ports: {min: 30000, max: 30009}
  ftp_user: trace
  ftp_password: test-password-trace
  http_listen: 0.0.0.0:8081
  data_dir: /var/lib/ims/tce
`
	if _, err := Parse(strings.NewReader(both)); err != nil {
		t.Fatal(err)
	}
	clash := strings.Replace(both, "0.0.0.0:8081", "127.0.0.1:8080", 1)
	if _, err := Parse(strings.NewReader(clash)); err == nil ||
		!strings.Contains(err.Error(), "the HTTP server of the oam role and the API of the tce role both listen on port 8080") {
		t.Errorf("the TCE on the port of the OAM: %v", err)
	}
}

// The TCE keeps its files in its data directory, so a node of this
// role alone runs as it would without the store section.
func TestUnreadNamesTheStoreOfTheTCE(t *testing.T) {
	cfg := Config{Store: &Store{Kind: StoreValkey, Address: "valkey:6379"}, TCE: &TCE{}}
	if got, want := cfg.Unread(), []string{"store"}; !slices.Equal(got, want) {
		t.Errorf("Unread() = %v, want %v", got, want)
	}
}

// TestTCEConfigFollowsCompose: deploy/compose/tce.yaml loads, takes the
// files over FTP on its standard port, and its data directory is where
// compose.yaml mounts a named volume into the tce service, so that the
// files outlive the container. The service publishes no port: the API
// asks for no password.
func TestTCEConfigFollowsCompose(t *testing.T) {
	cfg, err := Load("../../deploy/compose/tce.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Roles, []Role{RoleTCE}) || cfg.Maintenance == nil {
		t.Fatalf("roles = %v, maintenance %+v; want the tce role alone, with the maintenance API", cfg.Roles, cfg.Maintenance)
	}
	if _, port, _ := net.SplitHostPort(cfg.TCE.FTPListen); port != "21" {
		t.Errorf("ftp_listen is %s, want port 21, the port of FTP (RFC 959 8)", cfg.TCE.FTPListen)
	}
	b, err := os.ReadFile("../../compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var compose struct {
		Services map[string]struct {
			Volumes []string `yaml:"volumes"`
			Ports   []string `yaml:"ports"`
		} `yaml:"services"`
		Volumes map[string]any `yaml:"volumes"`
	}
	if err := yaml.Unmarshal(b, &compose); err != nil {
		t.Fatal(err)
	}
	service, ok := compose.Services["tce"]
	if !ok {
		t.Fatal("compose.yaml has no service tce")
	}
	if len(service.Ports) != 0 {
		t.Errorf("the tce service publishes %v, want no port on the host", service.Ports)
	}
	mounted := false
	for _, v := range service.Volumes {
		source, target, _ := strings.Cut(v, ":")
		if _, named := compose.Volumes[source]; named && target == cfg.TCE.DataDir {
			mounted = true
		}
	}
	if !mounted {
		t.Errorf("the tce service mounts %v, want a named volume at %s", service.Volumes, cfg.TCE.DataDir)
	}
}
