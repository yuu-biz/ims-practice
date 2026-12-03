package main

import (
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/config"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/tce"
)

// TestMaintenanceAPILocksTheTCE: on the maintenance listener of a node
// with the tce role, the API shows the TCE, with no users to count, and
// its configuration. A shut down locks it at once, since a drain has
// nothing to wait for, and the TCE then takes no trace file.
func TestMaintenanceAPILocksTheTCE(t *testing.T) {
	dir := t.TempDir()
	collector, err := tce.New(dir, quiet())
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Node: "tce", Roles: []config.Role{config.RoleTCE}, HomeDomain: domain,
		Maintenance: &config.Maintenance{Listen: l.Addr().String()},
		TCE:         &config.TCE{HTTPListen: "0.0.0.0:8080", DataDir: dir}}
	roles := []managedRole{{function: collector.Function(), manage: collector.Manage}}
	stop, err := startMaintenance(l, cfg, roles, metrics.NewRegistry(), new(slog.LevelVar), quiet(), func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	ctx := t.Context()
	oam := maintenance.NewClient("http://"+l.Addr().String(), http.DefaultClient)

	state, err := oam.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	functions := state.Functions
	if len(functions) != 1 || functions[0].Role != string(config.RoleTCE) ||
		functions[0].OperationalState != maintenance.Enabled || functions[0].Users != nil {
		t.Errorf("functions %+v, want the TCE ENABLED and no count of users", functions)
	}
	conf, err := oam.Configuration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"tce":{"http_listen":"0.0.0.0:8080","data_dir":"` + dir + `"}`; !strings.Contains(string(conf.Configuration), want) {
		t.Errorf("configuration %s, want %s in it", conf.Configuration, want)
	}

	shut, err := oam.SetAdministrativeState(ctx, string(config.RoleTCE),
		maintenance.AdministrativeStateRequest{AdministrativeState: maintenance.ShuttingDown})
	if err != nil || shut.AdministrativeState != maintenance.Locked {
		t.Fatalf("shut down gave %+v (%v), want LOCKED at once", shut, err)
	}
	api := httptest.NewServer(collector.Handler())
	defer api.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut,
		api.URL+tce.FilePath("A20261203.101500+0900-S-CSCF.scscf-1.00F11000012A.1F"), strings.NewReader("<traceCollecFile/>"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("a trace file to the locked TCE = %s, want 503", resp.Status)
	}
}
