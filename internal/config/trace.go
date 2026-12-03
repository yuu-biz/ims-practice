package config

import (
	"errors"
	"fmt"

	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// Trace is the trace section of an S-CSCF or a P-CSCF: the account with
// which the network element logs in to the Trace Collection Entity to
// send it the files of its subscriber trace over FTP (TS 32.421 5.5).
// The address of the TCE comes with each Trace Session (TS 32.422 5.9),
// and the port is that of FTP, 21 (RFC 959 8). A role without the
// section records nothing, whatever Trace Sessions it takes.
type Trace struct {
	FTPUser, FTPPassword string
}

type rawTrace struct {
	FTPUser     string `yaml:"ftp_user"`
	FTPPassword string `yaml:"ftp_password"`
}

func (raw *rawTrace) validate() (Trace, error) {
	if raw.FTPUser == "" {
		return Trace{}, errors.New("trace.ftp_user: required, the name with which the files go to the TCE")
	}
	if raw.FTPPassword == "" {
		return Trace{}, errors.New("trace.ftp_password: required, the password of trace.ftp_user")
	}
	return Trace{FTPUser: raw.FTPUser, FTPPassword: raw.FTPPassword}, nil
}

// checkSenderName reports whether node may name the files of a
// subscriber trace, whose names give it as their SenderName (TS 32.423
// B.1): only letters, digits, "-" and "_", since a dot separates the
// fields of the name. section names the trace section that asks for it.
func checkSenderName(node, section string) error {
	if err := tracefile.CheckSender(node); err != nil {
		return fmt.Errorf("node: %q names the trace files of %s, and may hold only letters, digits, - and _: %w", node, section, err)
	}
	return nil
}
