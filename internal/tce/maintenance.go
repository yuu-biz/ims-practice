package tce

import "github.com/yuu-biz/ims-practice/internal/maintenance"

// role is the name of the TCE in the configuration file, and the path
// segment of the maintenance API.
const role = "tce"

// Function is what the TCE tells the maintenance API of its node.
//
// It counts no users, so a shut down locks it at once: a trace file
// comes whole in one request, and the TCE holds nothing between
// requests that a later one goes on with, so there is nothing for a
// drain to wait for. While it is not UNLOCKED it takes no trace file,
// and answers 503, the status of a server that cannot handle the
// request for now (RFC 9110 15.6.4). The 503 carries no Retry-After:
// when to send a file again is the sender's to decide. The TCE goes on
// serving the files it holds and deleting them, since those requests
// come from the operator, not from the network elements whose files it
// collects. It is ENABLED while the node runs.
func (t *TCE) Function() maintenance.Function {
	return maintenance.Function{Role: role}
}

// Manage gives the TCE the administrative state that the maintenance
// API of its node keeps for it. Until then, and in a node without the
// API, the TCE is UNLOCKED.
func (t *TCE) Manage(m *maintenance.ManagedFunction) { t.managed.Store(m) }
