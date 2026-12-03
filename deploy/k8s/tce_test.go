package k8s

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestTheServiceOfTheTCEPassesItsFTPPorts: an upload reaches the TCE at
// the ClusterIP of its Service twice, on port 21 for its control
// connection and on a passive port for the data connection of a file,
// and a Service passes only the ports it lists. So the Service lists 21
// and each port of ftp_passive_ports of the TCE's configuration, and the
// Deployment runs one Pod, which both connections of an upload reach.
func TestTheServiceOfTheTCEPassesItsFTPPorts(t *testing.T) {
	var config struct {
		TCE struct {
			FTPPassivePorts struct{ Min, Max int } `yaml:"ftp_passive_ports"`
		}
	}
	if err := yaml.Unmarshal(readFile(t, ConfigDir+"/tce.yaml"), &config); err != nil {
		t.Fatal(err)
	}
	want := []int{21}
	for p := config.TCE.FTPPassivePorts.Min; p <= config.TCE.FTPPassivePorts.Max; p++ {
		want = append(want, p)
	}

	var service struct{ Spec struct{ Ports []port } }
	var deployment struct{ Spec struct{ Replicas int } }
	decoder := yaml.NewDecoder(bytes.NewReader(readFile(t, "base/tce.yaml")))
	for {
		var doc struct{ Kind string }
		var node yaml.Node
		if err := decoder.Decode(&node); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if err := node.Decode(&doc); err != nil {
			t.Fatal(err)
		}
		switch doc.Kind {
		case "Service":
			if err := node.Decode(&service); err != nil {
				t.Fatal(err)
			}
		case "Deployment":
			if err := node.Decode(&deployment); err != nil {
				t.Fatal(err)
			}
		}
	}
	var got []int
	for _, p := range service.Spec.Ports {
		if p.Port == 21 || p.Port >= config.TCE.FTPPassivePorts.Min && p.Port <= config.TCE.FTPPassivePorts.Max {
			got = append(got, p.Port)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the Service of the TCE passes the FTP ports %v, want 21 and ftp_passive_ports: %v", got, want)
	}
	if deployment.Spec.Replicas != 1 {
		t.Errorf("the TCE runs %d Pods behind its Service, want 1", deployment.Spec.Replicas)
	}
}
