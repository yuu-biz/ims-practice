package tce

import (
	"log/slog"

	"github.com/yuu-biz/ims-practice/internal/ftp"
)

// FTPServer is the server through which the network elements send the
// TCE their trace files, over FTP as TS 32.421 5.5 asks for file-based
// reporting. A network element logs in with the account of user and
// password and stores each file under its own name; the data
// connections come to the ports of passive. Each file that comes whole
// goes to take, and the reply that ends its STOR says what came of it
// (see the package documentation).
func (t *TCE) FTPServer(user, password string, passive ftp.PortRange) *ftp.Server {
	return &ftp.Server{
		User: user, Password: password, PassivePorts: passive,
		MaxFileSize: MaxFileSize,
		Store:       t.storeReply,
		Log:         t.log.With(slog.String("interface", "ftp")),
	}
}

// storeReply takes a file that a STOR brought, and answers the STOR with
// one of the replies that RFC 959 5.4 lists for it after 150. The first
// digit tells the sender what to do (RFC 959 4.2): 2, the file is
// there; 4, send it again later; 5, do not send it again.
func (t *TCE) storeReply(name string, file []byte) ftp.Reply {
	outcome, err := t.take(name, file)
	switch outcome {
	case outcomeStored:
		return ftp.Reply{Code: 226, Text: "Closing data connection. Requested file action successful: stored " + name + "."}
	case outcomeAlreadyStored:
		return ftp.Reply{Code: 226, Text: "Closing data connection. Requested file action successful: the TCE holds " + name + " with the same octets already."}
	case outcomeNotStored:
		return ftp.Reply{Code: 451, Text: "Requested action aborted: local error in processing: " + err.Error() + "."}
	// After 150, RFC 959 5.4 lists two permanent replies for STOR, 551
	// and 552. RFC 959 4.2 asks a server to adapt a reply already defined
	// rather than make up a new one for a case a little different.
	case outcomeNotAcceptable:
		// 551, page type unknown: a file of a kind the TCE does not take.
		return ftp.Reply{Code: 551, Text: "Requested action aborted: not a trace file that the TCE takes: " + err.Error() + "."}
	default: // outcomeConflict
		// 552, storage allocation exceeded: the one place of the name is
		// taken. STOR would replace the file (RFC 959 4.1.3); the TCE
		// turns the STOR down instead, so that the first file stays.
		return ftp.Reply{Code: 552, Text: "Requested file action aborted: " + err.Error() + "."}
	}
}
