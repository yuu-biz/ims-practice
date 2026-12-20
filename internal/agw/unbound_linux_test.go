package agw

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/rtptest"
)

// fdLimitChild names the run of TestARelayShortOfFileDescriptors that
// lowers its own limit, in a process of its own so that the limit does
// not reach the other tests.
const fdLimitChild = "AGW_TEST_FD_LIMIT_CHILD"

// TestARelayShortOfFileDescriptors: a relay that starts with too few
// file descriptors for its range binds what it can, keeps the rest out
// of the range and counts them, and gives them back once it can bind
// and hold them back.
func TestARelayShortOfFileDescriptors(t *testing.T) {
	if os.Getenv(fdLimitChild) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestARelayShortOfFileDescriptors$", "-test.timeout=60s", "-test.v")
		cmd.Env = append(os.Environ(), fdLimitChild+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("the run with a lowered limit failed: %v\n%s", err, out)
		}
		t.Logf("the run with a lowered limit:\n%s", out)
		return
	}

	minPort, maxPort := rtptest.PortRange(t, 8) // four pairs
	open, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skipf("cannot count the open file descriptors: %v", err)
	}
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	// Room for two of the four pairs: ReadDir held one descriptor more
	// than there are now, and two pairs take four.
	low := limit
	low.Cur = uint64(len(open)) - 1 + 4
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &low); err != nil {
		t.Fatal(err)
	}
	r := newRelayOn(t, minPort, maxPort)
	unbound, free := unboundPorts(r), freePorts(r)
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	t.Logf("with room for two pairs: %d unbound, %d free", unbound, free)
	if unbound == 0 || unbound+free != 4 {
		t.Fatalf("with room for two pairs: %d unbound and %d free pairs, want the four pairs split between them, some unbound", unbound, free)
	}
	if counts := r.GuardCounts(); counts.UnboundPorts != uint64(unbound) {
		t.Errorf("counts %+v, want %d unbound pairs", counts, unbound)
	}
	waitForFreePorts(t, r, 4, 2*portCooldown+time.Second)
}
