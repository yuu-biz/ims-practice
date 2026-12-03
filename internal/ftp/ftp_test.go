package ftp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	user     = "trace"
	password = "test-password-trace"
	// limit is the MaxFileSize of the servers of the tests.
	limit = 1 << 16
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// stored is what the Store of a server of the tests was handed.
type stored struct {
	mu    sync.Mutex
	files map[string][]byte
	calls int
}

func (s *stored) get(name string) ([]byte, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.files[name], s.calls
}

// serve runs a server with the account of the tests on a port of the
// loopback that the system picks, and returns its address and what its
// Store was handed. Store answers reply, or 226 when reply is zero.
func serve(t *testing.T, timeout time.Duration, reply Reply) (string, *stored) {
	t.Helper()
	got := &stored{files: map[string][]byte{}}
	s := &Server{User: user, Password: password, MaxFileSize: limit, Timeout: timeout, Log: quiet(),
		Store: func(name string, file []byte) Reply {
			got.mu.Lock()
			defer got.mu.Unlock()
			got.files[name] = bytes.Clone(file)
			got.calls++
			if reply.Code != 0 {
				return reply
			}
			return Reply{226, "Closing data connection. Requested file action successful."}
		}}
	return run(t, s), got
}

// run serves s on a port of the loopback that the system picks, until
// the test ends, and returns its address.
func run(t *testing.T, s *Server) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(l) }()
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() {
			s.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(10 * time.Second):
			t.Error("Close did not return within 10s")
		}
		if err := <-done; !errors.Is(err, net.ErrClosed) {
			t.Errorf("Serve = %v, want net.ErrClosed after Close", err)
		}
	})
	return l.Addr().String()
}

// control is a control connection that a test drives line by line, as
// an independent client would.
type control struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func dialControl(t *testing.T, addr string) *control {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	c := &control{t: t, conn: conn, r: bufio.NewReader(conn)}
	if r := c.read(); r.Code != 220 {
		t.Fatalf("the greeting is %v, want 220", r)
	}
	return c
}

func (c *control) read() Reply {
	c.t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := c.r.ReadString('\n')
	if err != nil {
		c.t.Fatalf("reading a reply: %v", err)
	}
	if !strings.HasSuffix(line, "\r\n") {
		c.t.Fatalf("the reply %q does not end in CRLF", line)
	}
	code, err := strconv.Atoi(line[:3])
	if err != nil || line[3] != ' ' {
		c.t.Fatalf("%q is no reply of one line", line)
	}
	return Reply{code, strings.TrimSuffix(line[4:], "\r\n")}
}

func (c *control) send(line string) Reply {
	c.t.Helper()
	if _, err := io.WriteString(c.conn, line+"\r\n"); err != nil {
		c.t.Fatal(err)
	}
	return c.read()
}

// want sends line and fails unless the reply has the code.
func (c *control) want(line string, code int) Reply {
	c.t.Helper()
	r := c.send(line)
	if r.Code != code {
		c.t.Fatalf("%s = %v, want %d", line, r, code)
	}
	return r
}

func (c *control) login() {
	c.t.Helper()
	c.want("USER "+user, 331)
	c.want("PASS "+password, 230)
}

// epsv sets up a passive data connection with EPSV and returns its
// address.
func (c *control) epsv() string {
	c.t.Helper()
	r := c.want("EPSV", 229)
	port, err := epsvPort(r.Text)
	if err != nil {
		c.t.Fatal(err)
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
}

func dialData(t *testing.T, addr string) net.Conn {
	t.Helper()
	data, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.Close() })
	return data
}

func upload(t *testing.T, addr, name string, file []byte) error {
	t.Helper()
	c, err := Dial(addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Quit()
	if err := c.Login(user, password); err != nil {
		t.Fatal(err)
	}
	return c.Store(name, file)
}

func replyCode(t *testing.T, err error) int {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("%v is no refusing reply", err)
	}
	return e.Reply.Code
}

// TestAClientUploadsWithEPSV: the client logs in, stores two files in
// one session, each over a data connection of its own that EPSV sets
// up, and quits; Store has every octet of each.
func TestAClientUploadsWithEPSV(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	first := bytes.Repeat([]byte("<msg>\r\n\x00\xff</msg>\n"), 3000)
	second := []byte("<traceCollecFile/>\n")
	c, err := Dial(addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Login(user, password); err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string][]byte{"A.first": first, "A.second": second} {
		if err := c.Store(name, file); err != nil {
			t.Fatalf("Store %s: %v", name, err)
		}
		if b, _ := got.get(name); !bytes.Equal(b, file) {
			t.Errorf("Store was handed %d octets for %s, want the %d that were sent", len(b), name, len(file))
		}
	}
	if err := c.Quit(); err != nil {
		t.Errorf("Quit: %v", err)
	}
}

// TestAnUploadWithPASV: a client without EPSV sets up the data
// connection with PASV, whose reply names the address of the control
// connection and the port in two octets.
func TestAnUploadWithPASV(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	c := dialControl(t, addr)
	c.login()
	c.want("TYPE I", 200)
	r := c.want("PASV", 227)
	var h1, h2, h3, h4, p1, p2 int
	if _, err := fmt.Sscanf(r.Text, "Entering Passive Mode (%d,%d,%d,%d,%d,%d).", &h1, &h2, &h3, &h4, &p1, &p2); err != nil {
		t.Fatalf("227 %q: %v", r.Text, err)
	}
	if host := fmt.Sprintf("%d.%d.%d.%d", h1, h2, h3, h4); host != "127.0.0.1" {
		t.Errorf("PASV names %s, want the address of the control connection", host)
	}
	data := dialData(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(p1<<8|p2)))
	c.want("STOR A.pasv", 150)
	file := []byte("<traceCollecFile>\r\n</traceCollecFile>\r\n")
	data.Write(file)
	data.Close()
	if r := c.read(); r.Code != 226 {
		t.Fatalf("the end of STOR = %v, want 226", r)
	}
	if b, _ := got.get("A.pasv"); !bytes.Equal(b, file) {
		t.Errorf("Store was handed %q, want %q", b, file)
	}
	c.want("QUIT", 221)
}

// TestTypeAKeepsTheOctets: TYPE A is the default type, in which a file
// comes as NVT-ASCII with CRLF at the end of each line. Store has the
// octets of the file as they came all the same, CR and bare LF alike.
func TestTypeAKeepsTheOctets(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	c := dialControl(t, addr)
	c.login()
	data := dialData(t, c.epsv())
	c.want("STOR A.ascii", 150)
	file := []byte("<a>\r\n<b/>\n</a>\r\n")
	data.Write(file)
	data.Close()
	if r := c.read(); r.Code != 226 {
		t.Fatalf("the end of STOR = %v, want 226", r)
	}
	if b, _ := got.get("A.ascii"); !bytes.Equal(b, file) {
		t.Errorf("Store was handed %q, want %q as it came", b, file)
	}
	c.want("TYPE A N", 200)
}

// TestAWrongLoginIsRefused: a wrong password, or a name other than that
// of the account, anonymous among them, is answered 530, and the user
// stays logged out.
func TestAWrongLoginIsRefused(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	for _, tt := range []struct{ user, password string }{
		{user, "wrong"},
		{"other", password},
		{"anonymous", "guest@example.com"},
	} {
		c, err := Dial(addr, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Login(tt.user, tt.password); replyCode(t, err) != 530 {
			t.Errorf("Login(%q, %q) = %v, want 530", tt.user, tt.password, err)
		}
		if err := c.Store("A.x", []byte("x")); replyCode(t, err) != 530 {
			t.Errorf("Store after a refused login = %v, want 530", err)
		}
		c.Quit()
	}
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times", calls)
	}
}

// TestCommandsBeforeTheLogin: a user who has not logged in may say
// USER, PASS, NOOP and QUIT; STOR and the rest are answered 530, and
// PASS that does not follow USER at once is out of sequence.
func TestCommandsBeforeTheLogin(t *testing.T) {
	addr, _ := serve(t, 0, Reply{})
	c := dialControl(t, addr)
	c.want("STOR A.x", 530)
	c.want("TYPE I", 530)
	c.want("EPSV", 530)
	c.want("PASS "+password, 503)
	c.want("NOOP", 200)
	c.want("USER", 501)
	// PASS comes right after USER, or not at all.
	c.want("USER "+user, 331)
	c.want("NOOP", 200)
	c.want("PASS "+password, 503)
	c.want("QUIT", 221)
}

// TestCommandsTheServerDoesNotBuild: a command of FTP that the server
// does not carry out is answered 502, an unknown word 500, and an
// argument that it does not take 504 or 501.
func TestCommandsTheServerDoesNotBuild(t *testing.T) {
	addr, _ := serve(t, 0, Reply{})
	c := dialControl(t, addr)
	c.login()
	for _, tt := range []struct {
		line string
		code int
	}{
		{"PORT 127,0,0,1,4,1", 502},
		{"EPRT |1|127.0.0.1|1025|", 502},
		{"RETR A.x", 502},
		{"pwd", 502},
		{"FEAT", 500},
		{"HELLO", 500},
		{"TYPE E", 504},
		{"TYPE L 8", 504},
		{"TYPE X", 501},
		{"type i", 200},
		{"MODE S", 200},
		{"MODE B", 504},
		{"STRU F", 200},
		{"STRU R", 504},
		{"ALLO 4096", 202},
		{"EPSV 2", 522},
		{"EPSV x", 501},
		{"STOR", 501},
		{"STOR " + strings.Repeat("A", maxLine), 500},
		{"NOOP", 200},
	} {
		if r := c.send(tt.line); r.Code != tt.code {
			t.Errorf("%.40s = %v, want %d", tt.line, r, tt.code)
		}
	}
	if r := c.send("EPSV 2"); r.Text != "Network protocol not supported, use (1)" {
		t.Errorf("522 says %q, want the protocol that the server takes (RFC 2428 2)", r.Text)
	}
	// After EPSV ALL, PASV is out of sequence and EPSV still works.
	c.want("EPSV ALL", 200)
	c.want("PASV", 503)
	c.epsv()
}

// TestSTORWithoutADataConnection: a STOR that no PASV or EPSV came
// before is answered 425 at once, without the 150 that announces a data
// connection, since the server does not open one itself. The session
// goes on.
func TestSTORWithoutADataConnection(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	c := dialControl(t, addr)
	c.login()
	if r := c.send("STOR A.x"); r.Code != 425 || !strings.Contains(r.Text, "PASV or EPSV") {
		t.Errorf("STOR = %v, want 425 asking for PASV or EPSV", r)
	}
	c.want("NOOP", 200)
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times", calls)
	}
}

// TestADataConnectionThatNeverComes: the server waits for the data
// connection for its timeout, and then ends the STOR with 425, naming
// the port that it waited on.
func TestADataConnectionThatNeverComes(t *testing.T) {
	addr, got := serve(t, 200*time.Millisecond, Reply{})
	c := dialControl(t, addr)
	c.login()
	_, port, _ := net.SplitHostPort(c.epsv())
	c.want("STOR A.x", 150)
	r := c.read()
	if want := "none came to port " + port + " within 200ms"; r.Code != 425 || !strings.Contains(r.Text, want) {
		t.Errorf("the end of STOR = %v, want 425 saying %q", r, want)
	}
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times", calls)
	}
}

// TestADataConnectionThatStalls: a sender that stops sending in the
// middle of a file is cut off after the timeout with 426, and the part
// that came never reaches Store.
func TestADataConnectionThatStalls(t *testing.T) {
	addr, got := serve(t, 200*time.Millisecond, Reply{})
	c := dialControl(t, addr)
	c.login()
	data := dialData(t, c.epsv())
	c.want("STOR A.x", 150)
	data.Write([]byte("<traceCollecFile>"))
	r := c.read()
	if r.Code != 426 || !strings.Contains(r.Text, "no data came for 200ms") {
		t.Errorf("the end of STOR = %v, want 426 saying that no data came", r)
	}
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times", calls)
	}
	c.want("NOOP", 200)
}

// TestATransferThatTrickles: a sender that sends an octet now and then,
// each within the timeout, is cut off with 426 once the file has taken
// longer than a whole file may, and the part that came never reaches
// Store.
func TestATransferThatTrickles(t *testing.T) {
	const timeout = 200 * time.Millisecond
	addr, got := serve(t, timeout, Reply{})
	c := dialControl(t, addr)
	c.login()
	data := dialData(t, c.epsv())
	c.want("STOR A.x", 150)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(timeout / 2):
			}
			if _, err := data.Write([]byte("a")); err != nil {
				return
			}
		}
	}()
	// The timeout, and the time that a file of limit octets, 64 KiB,
	// takes at 64 KiB a second.
	const bound = timeout + time.Second
	start := time.Now()
	r := c.read()
	if want := fmt.Sprintf("did not come whole within %s", bound); r.Code != 426 || !strings.Contains(r.Text, want) {
		t.Errorf("the end of STOR = %v, want 426 saying %q", r, want)
	}
	if d := time.Since(start); d < bound-timeout {
		t.Errorf("the transfer was cut off after %s, before its bound of %s", d, bound)
	}
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times", calls)
	}
}

// TestAnIdleControlConnectionIsClosed: no command within the timeout is
// answered 421, and the server closes the control connection.
func TestAnIdleControlConnectionIsClosed(t *testing.T) {
	addr, _ := serve(t, 200*time.Millisecond, Reply{})
	c := dialControl(t, addr)
	c.login()
	if r := c.read(); r.Code != 421 || !strings.Contains(r.Text, "no command came within 200ms") {
		t.Errorf("after a silence = %v, want 421", r)
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.r.ReadByte(); err != io.EOF {
		t.Errorf("after 421 the control connection reads %v, want its end", err)
	}
}

// TestTheLoginHasADeadline: the login has to be over within the timeout
// from the connect, and commands before it, which are each answered,
// do not put that off.
func TestTheLoginHasADeadline(t *testing.T) {
	addr, _ := serve(t, 300*time.Millisecond, Reply{})
	c := dialControl(t, addr)
	end := time.Now().Add(5 * time.Second)
	for {
		r := c.send("NOOP")
		if r.Code == 421 {
			if !strings.Contains(r.Text, "no login within 300ms") {
				t.Errorf("421 says %q, want the login awaited", r.Text)
			}
			break
		}
		if r.Code != 200 {
			t.Fatalf("NOOP = %v, want 200", r)
		}
		if time.Now().After(end) {
			t.Fatal("a peer that sends NOOP and never logs in still had its session after 5s")
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.r.ReadByte(); err != io.EOF {
		t.Errorf("after 421 the control connection reads %v, want its end", err)
	}
}

// TestThreeWrongPasswordsCloseTheConnection: RFC 2577 5 asks a server
// to close the control connection after a few wrong passwords, with
// 421. Two are answered 530 and the right one still logs in; the third
// wrong one on a connection is answered 421, and the server closes it.
func TestThreeWrongPasswordsCloseTheConnection(t *testing.T) {
	addr, _ := serve(t, 0, Reply{})
	c := dialControl(t, addr)
	for range 2 {
		c.want("USER "+user, 331)
		c.want("PASS wrong", 530)
	}
	c.login()

	c = dialControl(t, addr)
	for range 2 {
		c.want("USER "+user, 331)
		c.want("PASS wrong", 530)
	}
	c.want("USER "+user, 331)
	if r := c.send("PASS wrong"); r.Code != 421 {
		t.Fatalf("the third wrong PASS = %v, want 421", r)
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.r.ReadByte(); err != io.EOF {
		t.Errorf("after 421 the control connection reads %v, want its end", err)
	}
}

// TestTheSessionsAreBounded: a control connection above MaxSessions is
// answered 421 in place of the greeting and closed, and one that comes
// after a session ended is greeted again.
func TestTheSessionsAreBounded(t *testing.T) {
	s := &Server{User: user, Password: password, MaxFileSize: limit, MaxSessions: 2, Log: quiet(),
		Store: func(string, []byte) Reply { return Reply{226, "ok"} }}
	addr := run(t, s)
	first := dialControl(t, addr)
	dialControl(t, addr).want("NOOP", 200)

	greeting := func() Reply {
		t.Helper()
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return (&control{t: t, conn: conn, r: bufio.NewReader(conn)}).read()
	}
	if r := greeting(); r.Code != 421 || !strings.Contains(r.Text, "2 sessions") {
		t.Errorf("the third control connection is greeted %v, want 421 naming the bound", r)
	}
	first.want("QUIT", 221)
	// The session of first ends just after its connection closes, so the
	// next connection may still find two.
	end := time.Now().Add(5 * time.Second)
	for r := greeting(); r.Code != 220; r = greeting() {
		if r.Code != 421 || time.Now().After(end) {
			t.Fatalf("after a session ended, a control connection is greeted %v, want 220", r)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestAFileAboveTheBound: a file one octet over MaxFileSize ends in
// 552 and never reaches Store; one of MaxFileSize octets does.
func TestAFileAboveTheBound(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	if err := upload(t, addr, "A.big", make([]byte, limit+1)); replyCode(t, err) != 552 {
		t.Errorf("a file of %d octets = %v, want 552", limit+1, err)
	}
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times for a file over the bound", calls)
	}
	if err := upload(t, addr, "A.full", make([]byte, limit)); err != nil {
		t.Errorf("a file of %d octets: %v", limit, err)
	}
}

// TestANameWithADirectory: the server has one directory, so a name with
// a / or \ is answered 553 before 150, and nothing is read.
func TestANameWithADirectory(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	for _, name := range []string{"../A.x", `dir\A.x`} {
		if err := upload(t, addr, name, []byte("x")); replyCode(t, err) != 553 {
			t.Errorf("STOR %s = %v, want 553", name, err)
		}
	}
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times", calls)
	}
}

// TestTheReplyOfStoreEndsTheSTOR: the reply that Store returns for the
// file is the last reply of the STOR, and the client hands it back.
func TestTheReplyOfStoreEndsTheSTOR(t *testing.T) {
	addr, got := serve(t, 0, Reply{451, "Requested action aborted: local error in processing."})
	err := upload(t, addr, "A.x", []byte("x"))
	var e *Error
	if !errors.As(err, &e) || e.Reply.Code != 451 || e.Command != "STOR A.x" {
		t.Errorf("Store = %v, want the 451 of STOR A.x", err)
	}
	if b, calls := got.get("A.x"); calls != 1 || string(b) != "x" {
		t.Errorf("Store was called %d times with %q", calls, b)
	}
}

// TestADataConnectionFromAnotherAddress: a connection to the passive
// port from another address than that of the control connection is no
// data connection of this user. The server closes it, and goes on
// waiting for the user's own.
func TestADataConnectionFromAnotherAddress(t *testing.T) {
	addr, got := serve(t, 0, Reply{})
	c := dialControl(t, addr)
	c.login()
	c.want("TYPE I", 200)
	port := c.epsv()
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)}, Timeout: 5 * time.Second}
	stranger, err := dialer.Dial("tcp", port)
	if err != nil {
		t.Skipf("no second address on the loopback: %v", err)
	}
	defer stranger.Close()
	stranger.Write([]byte("forged"))
	c.want("STOR A.x", 150)
	_ = stranger.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := stranger.Read(make([]byte, 1)); err == nil {
		t.Error("the connection from another address stayed open")
	}
	data := dialData(t, port)
	data.Write([]byte("genuine"))
	data.Close()
	if r := c.read(); r.Code != 226 {
		t.Fatalf("the end of STOR = %v, want 226", r)
	}
	if b, _ := got.get("A.x"); string(b) != "genuine" {
		t.Errorf("Store was handed %q, want the file of the user", b)
	}
}

// TestThePassivePortsOfTheRange: with a range of one port, PASV or EPSV
// of a second session while the first holds the port is answered 425,
// whose first digit tells the user to try again, and the session goes
// on. Once the transfer of the first session ends, the port is free,
// and the second gets it.
func TestThePassivePortsOfTheRange(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	s := &Server{User: user, Password: password, MaxFileSize: limit, Log: quiet(),
		PassivePorts: PortRange{uint16(port), uint16(port)},
		Store:        func(string, []byte) Reply { return Reply{226, "ok"} }}
	addr := run(t, s)
	want := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	first := dialControl(t, addr)
	first.login()
	if r := first.send("EPSV"); r.Code == 425 {
		t.Skipf("another process took port %d: %v", port, r)
	} else if got, err := epsvPort(r.Text); err != nil || got != port {
		t.Fatalf("EPSV = %v, want port %d of the range", r, port)
	}
	second := dialControl(t, addr)
	second.login()
	for _, cmd := range []string{"EPSV", "PASV"} {
		if r := second.send(cmd); r.Code != 425 || !strings.Contains(r.Text, "no passive port is free") {
			t.Errorf("%s while the one port is taken = %v, want 425 saying that no port is free", cmd, r)
		}
	}
	second.want("NOOP", 200)

	data := dialData(t, want)
	first.want("STOR A.x", 150)
	data.Write([]byte("x"))
	data.Close()
	if r := first.read(); r.Code != 226 {
		t.Fatalf("the end of STOR = %v, want 226", r)
	}
	if got := second.epsv(); got != want {
		t.Errorf("EPSV after the transfer = %s, want the freed port %s", got, want)
	}
}

// TestThePassivePortIsFreeOnceTheFileCame: the passive port of a STOR
// is free as soon as the file came, while Store still takes it, so that
// another session gets the port of a range of one.
func TestThePassivePortIsFreeOnceTheFileCame(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	storing, release := make(chan struct{}), make(chan struct{})
	s := &Server{User: user, Password: password, MaxFileSize: limit, Log: quiet(),
		PassivePorts: PortRange{uint16(port), uint16(port)},
		Store: func(string, []byte) Reply {
			close(storing)
			<-release
			return Reply{226, "ok"}
		}}
	addr := run(t, s)
	first := dialControl(t, addr)
	first.login()
	if r := first.send("EPSV"); r.Code == 425 {
		t.Skipf("another process took port %d: %v", port, r)
	}
	data := dialData(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	first.want("STOR A.x", 150)
	data.Write([]byte("x"))
	data.Close()
	select {
	case <-storing:
	case <-time.After(5 * time.Second):
		t.Fatal("Store was not called within 5s")
	}
	second := dialControl(t, addr)
	second.login()
	r := second.send("EPSV")
	close(release)
	if got, err := epsvPort(r.Text); r.Code != 229 || err != nil || got != port {
		t.Errorf("EPSV while Store takes the file of another session = %v, want port %d", r, port)
	}
	if r := first.read(); r.Code != 226 {
		t.Errorf("the end of STOR = %v, want 226", r)
	}
}

// TestCloseCutsAnUploadShort: Close ends a session that is in the
// middle of a file, and the part of the file that came never reaches
// Store.
func TestCloseCutsAnUploadShort(t *testing.T) {
	got := &stored{files: map[string][]byte{}}
	s := &Server{User: user, Password: password, MaxFileSize: limit, Log: quiet(),
		Store: func(string, []byte) Reply {
			got.mu.Lock()
			defer got.mu.Unlock()
			got.calls++
			return Reply{226, "ok"}
		}}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- s.Serve(l) }()
	c := dialControl(t, l.Addr().String())
	c.login()
	data := dialData(t, c.epsv())
	c.want("STOR A.x", 150)
	data.Write([]byte("<traceCollecFile>"))

	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return within 5s while an upload was under way")
	}
	if err := <-served; !errors.Is(err, net.ErrClosed) {
		t.Errorf("Serve = %v, want net.ErrClosed", err)
	}
	if _, calls := got.get(""); calls != 0 {
		t.Errorf("Store was called %d times", calls)
	}
}

// failingListener fails its first Accept calls with err, and accepts
// from then on.
type failingListener struct {
	net.Listener
	mu       sync.Mutex
	failures int
	err      error
}

func (l *failingListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	if l.failures > 0 {
		l.failures--
		l.mu.Unlock()
		return nil, l.err
	}
	l.mu.Unlock()
	return l.Listener.Accept()
}

// TestServeOutlastsATemporaryAcceptError: an accept that fails because
// the process is out of file descriptors for a while does not end
// Serve, which greets the next control connection; any other failure of
// the listener ends Serve with that error.
func TestServeOutlastsATemporaryAcceptError(t *testing.T) {
	emfile := &net.OpError{Op: "accept", Net: "tcp", Err: os.NewSyscallError("accept", syscall.EMFILE)}
	broken := errors.New("the listener broke")
	for _, tt := range []struct {
		name string
		err  error
		// ends is whether Serve returns err.
		ends bool
	}{
		{"EMFILE", emfile, false},
		{"another error", broken, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			s := &Server{User: user, Password: password, MaxFileSize: limit, Log: quiet(),
				Store: func(string, []byte) Reply { return Reply{226, "ok"} }}
			done := make(chan error, 1)
			go func() { done <- s.Serve(&failingListener{Listener: l, failures: 3, err: tt.err}) }()
			defer s.Close()
			if tt.ends {
				select {
				case err := <-done:
					if !errors.Is(err, broken) {
						t.Errorf("Serve = %v, want the error of the listener", err)
					}
				case <-time.After(5 * time.Second):
					t.Error("Serve did not return within 5s after the listener broke")
				}
				return
			}
			c := dialControl(t, l.Addr().String())
			c.want("NOOP", 200)
			select {
			case err := <-done:
				t.Errorf("Serve returned %v", err)
			default:
			}
		})
	}
}

// TestServeTakesATCPListenerOnly: PASV and EPSV name the address and
// port of the control connection, which only TCP has, so Serve turns
// down a listener of another kind at once.
func TestServeTakesATCPListenerOnly(t *testing.T) {
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "ftp.sock"))
	if err != nil {
		t.Skipf("no Unix domain socket here: %v", err)
	}
	defer l.Close()
	s := &Server{User: user, Password: password, MaxFileSize: limit, Log: quiet(),
		Store: func(string, []byte) Reply { return Reply{226, "ok"} }}
	defer s.Close()
	done := make(chan error, 1)
	go func() { done <- s.Serve(l) }()
	select {
	case err := <-done:
		if err == nil || errors.Is(err, net.ErrClosed) {
			t.Errorf("Serve of a Unix domain socket = %v, want an error that says why", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("Serve took a Unix domain socket")
	}
}

// TestTheClientWaitsNoLongerThanItsTimeout: a server that accepts the
// connection and says nothing, or that stops reading a file, fails the
// step of the client after its timeout, with an error that names what
// it waited for.
func TestTheClientWaitsNoLongerThanItsTimeout(t *testing.T) {
	const timeout = 200 * time.Millisecond
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	go func() {
		for {
			conn, err := silent.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	start := time.Now()
	_, err = Dial(silent.Addr().String(), timeout)
	if err == nil || !strings.Contains(err.Error(), "the greeting did not come within 200ms") {
		t.Errorf("Dial to a silent server = %v, want the greeting awaited", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("Dial took %s", d)
	}

	// A server that sets up the data connection and never reads it.
	addr := stalledServer(t)
	c, err := Dial(addr, timeout)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Quit()
	if err := c.Login(user, password); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	err = c.Store("A.x", make([]byte, 64<<20))
	if err == nil || !strings.Contains(err.Error(), "sending A.x") {
		t.Errorf("Store to a server that reads nothing = %v, want the sending named", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("Store took %s", d)
	}
}

// The context of DialContext bounds the whole session: a step ends at
// its deadline, however long the timeout of a step, and once it is done
// no step waits.
func TestTheClientWaitsNoLongerThanItsContext(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	go func() {
		for {
			conn, err := silent.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := DialContext(ctx, silent.Addr().String(), time.Minute); err == nil {
		t.Error("DialContext to a silent server succeeded")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("DialContext with 200ms left took %s", d)
	}

	addr := stalledServer(t)
	ctx, cancel = context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	c, err := DialContext(ctx, addr, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Quit()
	if err := c.Login(user, password); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, cancel)
	start = time.Now()
	if err := c.Store("A.x", make([]byte, 64<<20)); err == nil {
		t.Error("Store to a server that reads nothing succeeded")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("Store took %s after its context ended at 200ms", d)
	}
}

// stalledServer speaks FTP up to 150 for STOR and then reads nothing,
// neither the data connection nor the control connection.
func stalledServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// The server holds both connections open until the test ends.
	end := make(chan struct{})
	t.Cleanup(func() {
		close(end)
		l.Close()
	})
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		data, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return
		}
		defer data.Close()
		go func() {
			if c, err := data.Accept(); err == nil {
				defer c.Close()
				<-end
			}
		}()
		r := bufio.NewReader(conn)
		io.WriteString(conn, "220 ready\r\n")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch verb, _, _ := strings.Cut(strings.TrimSpace(line), " "); verb {
			case "USER":
				io.WriteString(conn, "331 password\r\n")
			case "PASS":
				io.WriteString(conn, "230 in\r\n")
			case "TYPE":
				io.WriteString(conn, "200 ok\r\n")
			case "EPSV":
				fmt.Fprintf(conn, "229 Entering Extended Passive Mode (|||%d|)\r\n", data.Addr().(*net.TCPAddr).Port)
			case "STOR":
				io.WriteString(conn, "150 go\r\n")
				<-end
				return
			}
		}
	}()
	return l.Addr().String()
}

// lineRecorder is a server that greets each control connection, keeps
// every line that it is sent, and answers USER with 331, PASS with 230
// and any other line with 200.
type lineRecorder struct {
	mu    sync.Mutex
	lines []string
}

func (rec *lineRecorder) sent() []string {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return slices.Clone(rec.lines)
}

func recordLines(t *testing.T) (string, *lineRecorder) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	rec := &lineRecorder{}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				io.WriteString(conn, "220 ready\r\n")
				r := bufio.NewReader(conn)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					rec.mu.Lock()
					rec.lines = append(rec.lines, strings.TrimSuffix(line, "\r\n"))
					rec.mu.Unlock()
					switch {
					case strings.HasPrefix(line, "USER "):
						io.WriteString(conn, "331 password\r\n")
					case strings.HasPrefix(line, "PASS "):
						io.WriteString(conn, "230 in\r\n")
					default:
						io.WriteString(conn, "200 ok\r\n")
					}
				}
			}()
		}
	}()
	return l.Addr().String(), rec
}

// TestTheClientSendsNoSecondCommand: CR or LF would end the command
// line, and what follows would be a command of its own; NUL is no
// character of the Telnet stream. The client turns down a user name, a
// password or a file name that holds one, before it sends anything.
func TestTheClientSendsNoSecondCommand(t *testing.T) {
	for _, tt := range []struct {
		name string
		call func(t *testing.T, c *Client) error
		// before is what the server has to have been sent, the login of
		// a Store.
		before []string
	}{
		{"user name with CRLF", func(_ *testing.T, c *Client) error { return c.Login(user+"\r\nNOOP", password) }, nil},
		{"user name with LF", func(_ *testing.T, c *Client) error { return c.Login(user+"\nNOOP", password) }, nil},
		{"password with CR", func(_ *testing.T, c *Client) error { return c.Login(user, password+"\rNOOP") }, nil},
		{"password with NUL", func(_ *testing.T, c *Client) error { return c.Login(user, password+"\x00") }, nil},
		{"file name with CRLF", func(t *testing.T, c *Client) error {
			if err := c.Login(user, password); err != nil {
				t.Fatal(err)
			}
			return c.Store("A.x\r\nNOOP", []byte("x"))
		}, []string{"USER " + user, "PASS " + password}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			addr, rec := recordLines(t)
			c, err := Dial(addr, 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if err := tt.call(t, c); err == nil {
				t.Error("the call went through")
			}
			// QUIT comes after whatever the call sent; the server answers
			// it 200, which Quit turns down.
			c.Quit()
			if got, want := rec.sent(), append(slices.Clone(tt.before), "QUIT"); !slices.Equal(got, want) {
				t.Errorf("the server was sent %q, want %q", got, want)
			}
		})
	}
}

// TestTheReplyToEPSV: the port is read from between the delimiters of
// the reply, whatever the delimiter (RFC 2428 3).
func TestTheReplyToEPSV(t *testing.T) {
	for text, want := range map[string]int{
		"Entering Extended Passive Mode (|||6446|)":  6446,
		"Entering Extended Passive Mode (!!!30001!)": 30001,
		"Entering Extended Passive Mode (|||0|)":     0,
		"Entering Extended Passive Mode (||1|6446|)": 0,
		"Entering Extended Passive Mode":             0,
	} {
		port, err := epsvPort(text)
		if want == 0 && err == nil || want != 0 && (err != nil || port != want) {
			t.Errorf("epsvPort(%q) = %d, %v; want %d", text, port, err, want)
		}
	}
}
