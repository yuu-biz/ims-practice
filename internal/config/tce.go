package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
)

// TCE is the configuration of the tce role: the Trace Collection
// Entity, which takes the trace files of TS 32.423 that the network
// elements send it and keeps them (internal/tce). It sends no
// signalling.
type TCE struct {
	// FTPListen is where the network elements send their trace files
	// over FTP (TS 32.421 5.5), such as 0.0.0.0:21: the control
	// connection.
	FTPListen string
	// FTPPassiveMin and FTPPassiveMax are the ports, both included, on
	// which the TCE waits for the data connection of each file. A
	// network that passes only the ports it is told of, such as a
	// Service of Kubernetes, has to be told of each.
	FTPPassiveMin, FTPPassiveMax uint16
	// FTPUser and FTPPassword are the one account with which the network
	// elements log in. The password crosses the network in the clear, as
	// FTP sends it.
	FTPUser, FTPPassword string
	// HTTPListen is where the API of the TCE is served, such as
	// 0.0.0.0:8080. It asks for no password and hands out the
	// signalling of the traced users, so this listener belongs on the
	// network of the nodes alone.
	HTTPListen string
	// DataDir is where the TCE keeps the trace files, one directory per
	// Trace Reference. Several instances of the TCE may share it.
	DataDir string
}

type rawTCE struct {
	FTPListen       string `yaml:"ftp_listen"`
	FTPPassivePorts struct {
		Min uint16 `yaml:"min"`
		Max uint16 `yaml:"max"`
	} `yaml:"ftp_passive_ports"`
	FTPUser     string `yaml:"ftp_user"`
	FTPPassword string `yaml:"ftp_password"`
	HTTPListen  string `yaml:"http_listen"`
	DataDir     string `yaml:"data_dir"`
}

func (raw *rawTCE) validate() (TCE, error) {
	if err := checkHostPort(raw.FTPListen); err != nil {
		return TCE{}, fmt.Errorf("ftp_listen: %w", err)
	}
	ports := raw.FTPPassivePorts
	if ports.Min == 0 || ports.Max < ports.Min {
		return TCE{}, fmt.Errorf("ftp_passive_ports: %d-%d must hold at least one port", ports.Min, ports.Max)
	}
	_, control, _ := net.SplitHostPort(raw.FTPListen)
	if n, _ := strconv.ParseUint(control, 10, 16); uint16(n) >= ports.Min && uint16(n) <= ports.Max {
		return TCE{}, fmt.Errorf("ftp_passive_ports: %d-%d holds the port of ftp_listen", ports.Min, ports.Max)
	}
	if raw.FTPUser == "" {
		return TCE{}, errors.New("ftp_user: required, the name with which the network elements log in")
	}
	if raw.FTPPassword == "" {
		return TCE{}, errors.New("ftp_password: required, the password of ftp_user")
	}
	if err := checkHostPort(raw.HTTPListen); err != nil {
		return TCE{}, fmt.Errorf("http_listen: %w", err)
	}
	if raw.DataDir == "" {
		return TCE{}, errors.New("data_dir: required, the directory of the trace files")
	}
	return TCE{
		FTPListen: raw.FTPListen, FTPPassiveMin: ports.Min, FTPPassiveMax: ports.Max,
		FTPUser: raw.FTPUser, FTPPassword: raw.FTPPassword,
		HTTPListen: raw.HTTPListen, DataDir: raw.DataDir,
	}, nil
}
