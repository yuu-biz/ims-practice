package config

import (
	"errors"
	"fmt"
)

// TCE is the configuration of the tce role: the Trace Collection
// Entity, which takes the trace files of TS 32.423 that the network
// elements send it and keeps them (internal/tce). It sends no
// signalling.
type TCE struct {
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
	HTTPListen string `yaml:"http_listen"`
	DataDir    string `yaml:"data_dir"`
}

func (raw *rawTCE) validate() (TCE, error) {
	if err := checkHostPort(raw.HTTPListen); err != nil {
		return TCE{}, fmt.Errorf("http_listen: %w", err)
	}
	if raw.DataDir == "" {
		return TCE{}, errors.New("data_dir: required, the directory of the trace files")
	}
	return TCE{HTTPListen: raw.HTTPListen, DataDir: raw.DataDir}, nil
}
