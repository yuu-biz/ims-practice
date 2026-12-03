package ftp

import (
	"bufio"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Reply is a reply of FTP (RFC 959 4.2): a code of three digits, whose
// first digit says how the command went, and one line of text for a
// person to read.
type Reply struct {
	Code int
	Text string
}

func (r Reply) String() string { return strconv.Itoa(r.Code) + " " + r.Text }

// PortRange is a range of TCP ports, both ends included.
type PortRange struct{ Min, Max uint16 }

// DefaultTimeout bounds each wait of a Server whose Timeout is zero.
const DefaultTimeout = 30 * time.Second

// DefaultMaxSessions bounds the control connections at once of a Server
// whose MaxSessions is zero. The network here is sized for ten calls at
// once, and the P-CSCF and the S-CSCF of either side may each record a
// call and send its file, so some forty uploads may be under way at the
// same moment. The bound leaves room above that, and keeps peers that
// never log in from holding the memory and the file descriptors of the
// node.
const DefaultMaxSessions = 64

// maxWrongPasswords is how many wrong passwords one control connection
// may send before the server closes it: the fewest of the 3 to 5 that
// RFC 2577 5 suggests.
const maxWrongPasswords = 3

// maxLine bounds a command line, CRLF included. The longest line here is
// STOR with the name of a trace file, well under it.
const maxLine = 512

// Server is the server side of FTP for one account. It takes files in
// with STOR over a passive data connection, and hands each file, whole,
// to Store. It keeps nothing of a file itself.
type Server struct {
	// User and Password are the one account that may log in. No other
	// name logs in, anonymous among them.
	User     string
	Password string
	// PassivePorts are the ports on which the server waits for the data
	// connection that PASV or EPSV announces. With none, the system picks
	// a free port each time.
	PassivePorts PortRange
	// MaxFileSize bounds a file, in octets.
	MaxFileSize int
	// Store takes a file that a STOR brought whole, under the name that
	// the STOR gave, and returns the reply that ends the STOR: one that
	// RFC 959 5.4 lists after 150 for STOR (see the package
	// documentation).
	Store func(name string, file []byte) Reply
	// Timeout bounds each wait of the server: for the login from the
	// connect, for the next command, for the data connection to come,
	// and for each read on it.
	Timeout time.Duration
	// MaxSessions bounds the control connections at once. One above it
	// is answered 421 in place of the greeting, and closed.
	MaxSessions int
	Log         *slog.Logger

	mu       sync.Mutex
	listener net.Listener
	sessions map[*session]struct{}
	closed   bool
	running  sync.WaitGroup
}

func (s *Server) timeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return DefaultTimeout
}

func (s *Server) maxSessions() int {
	if s.MaxSessions > 0 {
		return s.MaxSessions
	}
	return DefaultMaxSessions
}

// maxAcceptPause bounds the pause of Serve after an accept that failed
// for a while, as Serve of net/http does.
const maxAcceptPause = time.Second

// Serve answers each control connection that l accepts, in a goroutine
// of its own, until Close, after which it returns net.ErrClosed. An
// accept that fails for a while, such as when the process is out of
// file descriptors, is tried again after a pause; any other failure of
// l ends Serve with it. l is a TCP listener: PASV and EPSV name the
// address and port of the control connection.
func (s *Server) Serve(l net.Listener) error {
	if _, ok := l.Addr().(*net.TCPAddr); !ok {
		return fmt.Errorf("ftp: the listener is %s, not TCP", l.Addr().Network())
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		l.Close()
		return net.ErrClosed
	}
	s.listener = l
	s.mu.Unlock()
	var pause time.Duration
	for {
		conn, err := l.Accept()
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			if conn != nil {
				conn.Close()
			}
			return net.ErrClosed
		}
		if err != nil {
			s.mu.Unlock()
			// The errors that Serve of net/http waits out: those that the
			// net package calls temporary, EMFILE and ENFILE among them.
			// Ending Serve on one would stop the node for a shortage that
			// the end of other sessions relieves.
			var nerr net.Error
			if !errors.As(err, &nerr) || !nerr.Temporary() {
				return err
			}
			pause = min(max(2*pause, 5*time.Millisecond), maxAcceptPause)
			s.Log.Warn("ftp accept failed, trying again", "error", err.Error(), "pause", pause.String())
			time.Sleep(pause)
			continue
		}
		pause = 0
		if limit := s.maxSessions(); len(s.sessions) >= limit {
			s.mu.Unlock()
			s.Log.Warn("ftp control connection refused: too many sessions", "peer", conn.RemoteAddr().String(), "sessions", limit)
			refuse(conn, s.timeout(), Reply{421, fmt.Sprintf("Service not available, closing control connection: %d sessions are open, the most that this server takes.", limit)})
			continue
		}
		ss := &session{server: s, conn: conn}
		if s.sessions == nil {
			s.sessions = map[*session]struct{}{}
		}
		s.sessions[ss] = struct{}{}
		s.running.Add(1)
		s.mu.Unlock()
		go func() {
			defer s.running.Done()
			ss.serve()
			s.mu.Lock()
			delete(s.sessions, ss)
			s.mu.Unlock()
		}()
	}
}

// refuse answers a control connection that the server does not take
// with r, which RFC 959 5.4 lists for the connection, and closes it.
func refuse(conn net.Conn, timeout time.Duration, r Reply) {
	_ = conn.SetWriteDeadline(time.Now().Add(timeout))
	_, _ = fmt.Fprintf(conn, "%s\r\n", r)
	conn.Close()
}

// Close stops the server. It closes the listener and every connection,
// and waits for the sessions to end. A file whose upload Close cuts
// short never reaches Store.
func (s *Server) Close() error {
	s.mu.Lock()
	s.closed = true
	var err error
	if s.listener != nil {
		err = s.listener.Close()
	}
	for ss := range s.sessions {
		ss.close()
	}
	s.mu.Unlock()
	s.running.Wait()
	return err
}

// login is where a session is in logging in (RFC 959 4.1.1).
type login int

const (
	notLoggedIn login = iota
	// userGiven: USER came, and PASS is next.
	userGiven
	loggedIn
)

// session is one control connection.
type session struct {
	server *Server
	conn   net.Conn
	r      *bufio.Reader
	login  login
	user   string
	// wrongPasswords counts the PASS commands that did not log in.
	wrongPasswords int
	// epsvAll is set by EPSV ALL, after which EPSV alone opens a data
	// connection (RFC 2428 3).
	epsvAll bool

	// mu guards what close, from the goroutine of Close, shuts too.
	mu      sync.Mutex
	passive net.Listener
	data    net.Conn
	closed  bool
}

// command is a command that the server carries out.
type command struct {
	// needsLogin is a command that a user who has not logged in is
	// answered 530 for.
	needsLogin bool
	run        func(ss *session, arg string) bool
}

var commands = map[string]command{
	"USER": {false, (*session).cmdUSER},
	"PASS": {false, (*session).cmdPASS},
	"QUIT": {false, (*session).cmdQUIT},
	"NOOP": {false, (*session).cmdNOOP},
	"TYPE": {true, (*session).cmdTYPE},
	"MODE": {true, (*session).cmdMODE},
	"STRU": {true, (*session).cmdSTRU},
	"ALLO": {true, (*session).cmdALLO},
	"PASV": {true, (*session).cmdPASV},
	"EPSV": {true, (*session).cmdEPSV},
	"STOR": {true, (*session).cmdSTOR},
}

// notBuilt are the commands of RFC 959 4.1 and RFC 2428 that the server
// does not carry out. Each is answered 502, command not implemented; a
// word that is no command of FTP is answered 500 (RFC 959 4.2).
//
// SIMPLIFIED: RFC 959 5.1, 3.2. The minimum implementation of every
// server holds PORT, with which the server opens the data connection
// itself, as it does to the default data port when no PORT came, and
// RETR, with which it sends a file. This server takes files in over
// passive data connections alone, and so leaves out PORT, EPRT and RETR.
// A sender here always opens the data connection itself, with EPSV,
// which RFC 2428 4 asks of a client whose two connections go between
// the same two hosts, so that whatever stands in front of the server
// passes the ports of the server alone; nothing here reads a file back
// over FTP.
var notBuilt = []string{
	"ACCT", "CWD", "CDUP", "SMNT", "REIN", "PORT", "EPRT", "RETR", "STOU", "APPE", "REST",
	"RNFR", "RNTO", "ABOR", "DELE", "RMD", "MKD", "PWD", "LIST", "NLST", "SITE", "SYST", "STAT", "HELP",
}

// errLineTooLong is a command line longer than maxLine.
var errLineTooLong = errors.New("command line too long")

func (ss *session) serve() {
	defer ss.close()
	ss.r = bufio.NewReaderSize(ss.conn, maxLine)
	timeout := ss.server.timeout()
	// The login has to be over within the timeout from the connect,
	// whatever commands come before it, so that a peer that never logs
	// in does not keep its session by sending NOOP.
	loginBy := time.Now().Add(timeout)
	if !ss.reply(220, "Service ready for new user.") {
		return
	}
	for {
		deadline := time.Now().Add(timeout)
		if ss.login != loggedIn {
			deadline = loginBy
		}
		_ = ss.conn.SetReadDeadline(deadline)
		line, err := ss.readLine()
		var nerr net.Error
		switch {
		case errors.Is(err, errLineTooLong):
			if !ss.reply(500, fmt.Sprintf("Syntax error, command unrecognized: a command line is at most %d octets.", maxLine)) {
				return
			}
			continue
		case errors.As(err, &nerr) && nerr.Timeout() && ss.login != loggedIn:
			ss.reply(421, fmt.Sprintf("Service not available, closing control connection: no login within %s.", timeout))
			return
		case errors.As(err, &nerr) && nerr.Timeout():
			ss.reply(421, fmt.Sprintf("Service not available, closing control connection: no command came within %s.", timeout))
			return
		case err != nil:
			return
		}
		verb, arg, _ := strings.Cut(line, " ")
		verb = strings.ToUpper(verb)
		if verb == "PASS" {
			ss.server.Log.Debug("ftp command", "command", verb)
		} else {
			ss.server.Log.Debug("ftp command", "command", verb, "argument", arg)
		}
		if !ss.do(verb, arg) {
			return
		}
	}
}

// readLine reads one command line, without its end of line.
func (ss *session) readLine() (string, error) {
	line, err := ss.r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = ss.r.ReadSlice('\n')
		}
		if err != nil {
			return "", err
		}
		return "", errLineTooLong
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(line), "\r\n"), nil
}

// do carries out one command and tells whether the session goes on.
func (ss *session) do(verb, arg string) bool {
	// PASS comes right after USER (RFC 959 4.1.1), so any other command
	// starts the login over.
	if ss.login == userGiven && verb != "PASS" {
		ss.login = notLoggedIn
	}
	c, known := commands[verb]
	switch {
	case known && c.needsLogin && ss.login != loggedIn:
		return ss.reply(530, "Not logged in.")
	case known:
		return c.run(ss, arg)
	case slices.Contains(notBuilt, verb):
		return ss.reply(502, "Command not implemented.")
	default:
		return ss.reply(500, "Syntax error, command unrecognized.")
	}
}

// reply writes a reply and tells whether it was written. The text is one
// line, so an end of line in it becomes a space.
func (ss *session) reply(code int, text string) bool {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	_ = ss.conn.SetWriteDeadline(time.Now().Add(ss.server.timeout()))
	_, err := fmt.Fprintf(ss.conn, "%d %s\r\n", code, text)
	return err == nil
}

func (ss *session) cmdUSER(arg string) bool {
	if arg == "" {
		return ss.reply(501, "Syntax error in parameters or arguments: USER takes a user name.")
	}
	// The same answer for every name, so that it does not tell which
	// names exist; PASS turns down the pair (RFC 2577 7).
	ss.login, ss.user = userGiven, arg
	return ss.reply(331, "User name okay, need password.")
}

func (ss *session) cmdPASS(arg string) bool {
	if ss.login != userGiven {
		return ss.reply(503, "Bad sequence of commands: USER comes before PASS.")
	}
	user := subtle.ConstantTimeCompare([]byte(ss.user), []byte(ss.server.User))
	password := subtle.ConstantTimeCompare([]byte(arg), []byte(ss.server.Password))
	if user&password == 1 {
		ss.login = loggedIn
		return ss.reply(230, "User logged in, proceed.")
	}
	ss.login = notLoggedIn
	ss.wrongPasswords++
	ss.server.Log.Warn("ftp login refused", "user", ss.user, "peer", ss.conn.RemoteAddr().String(), "attempt", ss.wrongPasswords)
	if ss.wrongPasswords == maxWrongPasswords {
		// RFC 2577 5: after a few wrong passwords the server closes the
		// control connection, and says so with 421 first.
		ss.reply(421, fmt.Sprintf("Service not available, closing control connection: %d wrong logins.", maxWrongPasswords))
		return false
	}
	return ss.reply(530, "Not logged in: the user name or the password is wrong.")
}

func (ss *session) cmdQUIT(string) bool {
	ss.reply(221, "Service closing control connection.")
	return false
}

func (ss *session) cmdNOOP(string) bool { return ss.reply(200, "Command okay.") }

// typeCode is the argument of TYPE (RFC 959 5.3.2).
var typeCode = regexp.MustCompile(`^(?:[AE](?: [NTC])?|I|L [0-9]+)$`)

// cmdTYPE takes TYPE A N, the default type, and TYPE I.
//
// SIMPLIFIED: RFC 959 3.1.1.1, 3.4. In TYPE A a file crosses as
// NVT-ASCII, with CRLF at the end of each line, and the receiver
// converts it to its own form, such as LF at the end of each line.
// This server leaves the conversion out, and hands on the octets of a
// file as they came in either type: a trace file is kept octet for
// octet, so that the TCE can tell a file sent again from another one by
// its octets, and the Client of this package sends TYPE I.
func (ss *session) cmdTYPE(arg string) bool {
	switch arg = strings.ToUpper(arg); {
	case arg == "A" || arg == "A N":
		return ss.reply(200, "Command okay: TYPE A, ASCII Non-print.")
	case arg == "I":
		return ss.reply(200, "Command okay: TYPE I, image.")
	case typeCode.MatchString(arg):
		return ss.reply(504, "Command not implemented for that parameter: TYPE takes A N and I.")
	}
	return ss.reply(501, "Syntax error in parameters or arguments.")
}

func (ss *session) cmdMODE(arg string) bool {
	switch strings.ToUpper(arg) {
	case "S":
		return ss.reply(200, "Command okay: MODE S, stream.")
	case "B", "C":
		return ss.reply(504, "Command not implemented for that parameter: MODE takes S.")
	}
	return ss.reply(501, "Syntax error in parameters or arguments.")
}

func (ss *session) cmdSTRU(arg string) bool {
	switch strings.ToUpper(arg) {
	case "F":
		return ss.reply(200, "Command okay: STRU F, file.")
	case "R", "P":
		// SIMPLIFIED: RFC 959 5.1, 3.1.2.2. The minimum implementation
		// takes the record structure for ASCII files. The files here are
		// one stream of octets each, of the file structure, so this
		// server leaves the record structure out.
		return ss.reply(504, "Command not implemented for that parameter: STRU takes F.")
	}
	return ss.reply(501, "Syntax error in parameters or arguments.")
}

// cmdALLO: the server needs no storage reserved before a file, so ALLO
// is answered 202, as RFC 959 4.2 asks of a command that has no
// relevance to the host.
func (ss *session) cmdALLO(string) bool {
	return ss.reply(202, "Command not implemented, superfluous at this site: no storage allocation necessary.")
}

func (ss *session) cmdPASV(string) bool {
	if ss.epsvAll {
		return ss.reply(503, "Bad sequence of commands: after EPSV ALL only EPSV sets up a data connection.")
	}
	ip := ss.localIP().To4()
	if ip == nil {
		// 227 has room for an IPv4 address only.
		return ss.reply(502, "Command not implemented: PASV names an IPv4 address; this control connection is IPv6, use EPSV.")
	}
	port, failed := ss.listenPassive()
	if failed != nil {
		return ss.reply(failed.Code, failed.Text)
	}
	return ss.reply(227, fmt.Sprintf("Entering Passive Mode (%d,%d,%d,%d,%d,%d).", ip[0], ip[1], ip[2], ip[3], port>>8, port&0xFF))
}

func (ss *session) cmdEPSV(arg string) bool {
	// The address family numbers of IANA that RFC 2428 2 uses: 1 for
	// IPv4, 2 for IPv6. The data connection goes to the address of the
	// control connection, so its family is the only one.
	family := "2"
	if ss.localIP().To4() != nil {
		family = "1"
	}
	switch arg = strings.ToUpper(arg); {
	case arg == "ALL":
		ss.epsvAll = true
		return ss.reply(200, "Command okay: EPSV ALL, only EPSV sets up a data connection from now on.")
	case arg != "" && arg != family && isDigits(arg):
		return ss.reply(522, "Network protocol not supported, use ("+family+")")
	case arg != "" && arg != family:
		return ss.reply(501, "Syntax error in parameters or arguments.")
	}
	port, failed := ss.listenPassive()
	if failed != nil {
		return ss.reply(failed.Code, failed.Text)
	}
	return ss.reply(229, fmt.Sprintf("Entering Extended Passive Mode (|||%d|)", port))
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func (ss *session) localIP() net.IP { return ss.conn.LocalAddr().(*net.TCPAddr).IP }

// listenPassive opens the listener of the next data connection, on the
// address of the control connection, in place of one that an earlier
// PASV or EPSV opened (RFC 959 3.2). It returns the port, or the reply
// that refuses the command.
func (ss *session) listenPassive() (int, *Reply) {
	ss.setPassive(nil)
	host := ss.localIP().String()
	ports := ss.server.PassivePorts
	var l net.Listener
	var err error
	if ports.Min == 0 {
		l, err = net.Listen("tcp", net.JoinHostPort(host, "0"))
	} else {
		// From a random port of the range on, so that a peer cannot
		// guess the next one and connect first (RFC 2577 8).
		n := int(ports.Max-ports.Min) + 1
		first := rand.IntN(n)
		for i := range n {
			port := int(ports.Min) + (first+i)%n
			if l, err = net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port))); err == nil {
				break
			}
		}
	}
	if err != nil {
		// RFC 959 5.4 lists no transient reply for PASV but 421, which
		// closes the control connection. 425 is the reply of a data
		// connection that the server cannot open, and its first digit
		// tells the user to try again.
		ss.server.Log.Warn("ftp passive listener", "error", err.Error())
		return 0, &Reply{425, fmt.Sprintf("Can't open data connection: no passive port is free (%v).", err)}
	}
	if !ss.setPassive(l) {
		return 0, &Reply{421, "Service not available, closing control connection."}
	}
	return l.Addr().(*net.TCPAddr).Port, nil
}

// setPassive keeps l as the listener of the next data connection and
// closes the one before. It tells false when the session is closed, and
// then closes l too.
func (ss *session) setPassive(l net.Listener) bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.passive != nil {
		ss.passive.Close()
	}
	ss.passive = l
	if ss.closed && l != nil {
		l.Close()
		return false
	}
	return true
}

// takePassive hands over the listener of the next data connection; a
// PASV or EPSV opens it for one transfer.
func (ss *session) takePassive() net.Listener {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	l := ss.passive
	ss.passive = nil
	return l
}

func (ss *session) cmdSTOR(name string) bool {
	if name == "" {
		return ss.reply(501, "Syntax error in parameters or arguments: STOR takes a file name.")
	}
	if strings.ContainsAny(name, `/\`) {
		return ss.reply(553, "Requested action not taken. File name not allowed: the server has no directories, so a name holds no / or \\.")
	}
	l := ss.takePassive()
	if l == nil {
		// No data connection can come, so the 425 comes at once. RFC
		// 959 5.4 lists 425 for STOR among the replies after 150, but a
		// 150 here would announce a data connection that never opens.
		return ss.reply(425, "Can't open data connection: no PASV or EPSV came before STOR, and this server opens no data connection itself.")
	}
	if !ss.reply(150, "File status okay; about to open data connection.") {
		l.Close()
		return false
	}
	file, failed := ss.receive(l)
	if failed != nil {
		return ss.reply(failed.Code, failed.Text)
	}
	r := ss.server.Store(name, file)
	return ss.reply(r.Code, r.Text)
}

// receive reads the file of a STOR from the data connection that comes
// to l, to the end that the sender marks by closing the connection (RFC
// 959 3.4.1). It returns the reply that ends the STOR when the file did
// not come. It closes l, so that the port is free before Store takes
// the file.
func (ss *session) receive(l net.Listener) ([]byte, *Reply) {
	defer l.Close()
	timeout := ss.server.timeout()
	port := l.Addr().(*net.TCPAddr).Port
	conn, err := ss.acceptData(l.(*net.TCPListener), timeout)
	if err != nil {
		ss.server.Log.Warn("ftp data connection", "port", port, "error", err.Error())
		return nil, &Reply{425, fmt.Sprintf("Can't open data connection: none came to port %d within %s.", port, timeout)}
	}
	if !ss.setData(conn) {
		return nil, &Reply{426, "Connection closed; transfer aborted."}
	}
	defer ss.setData(nil)
	limit := ss.server.MaxFileSize
	bound := transferBound(timeout, limit)
	end := time.Now().Add(bound)
	file, err := io.ReadAll(io.LimitReader(deadlineReader{conn, timeout, end}, int64(limit)+1))
	var nerr net.Error
	switch {
	case errors.As(err, &nerr) && nerr.Timeout() && !time.Now().Before(end):
		return nil, &Reply{426, fmt.Sprintf("Connection closed; transfer aborted: the file did not come whole within %s.", bound)}
	case errors.As(err, &nerr) && nerr.Timeout():
		return nil, &Reply{426, fmt.Sprintf("Connection closed; transfer aborted: no data came for %s.", timeout)}
	case err != nil:
		return nil, &Reply{426, fmt.Sprintf("Connection closed; transfer aborted: %v.", err)}
	case len(file) > limit:
		return nil, &Reply{552, fmt.Sprintf("Requested file action aborted: a file of more than %d octets is not taken.", limit)}
	}
	return file, nil
}

// acceptData waits for the data connection. One that comes from another
// address than the control connection is no data connection of this
// user, and is closed.
func (ss *session) acceptData(l *net.TCPListener, timeout time.Duration) (net.Conn, error) {
	if err := l.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	peer := ss.conn.RemoteAddr().(*net.TCPAddr).IP
	for {
		conn, err := l.Accept()
		if err != nil {
			return nil, err
		}
		if conn.RemoteAddr().(*net.TCPAddr).IP.Equal(peer) {
			return conn, nil
		}
		ss.server.Log.Warn("ftp data connection from another address", "from", conn.RemoteAddr().String(), "control", peer.String())
		conn.Close()
	}
}

// setData keeps conn as the data connection, which close shuts too, and
// closes the one before. It tells false when the session is closed.
func (ss *session) setData(conn net.Conn) bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.data != nil {
		ss.data.Close()
	}
	ss.data = conn
	if ss.closed && conn != nil {
		conn.Close()
		return false
	}
	return true
}

// close shuts the control connection and the passive listener and the
// data connection of the session, from any goroutine.
func (ss *session) close() {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.closed = true
	ss.conn.Close()
	if ss.passive != nil {
		ss.passive.Close()
	}
	if ss.data != nil {
		ss.data.Close()
	}
}

// slowRate is the rate of a slow link, 64 KiB a second (512 kbit/s), in
// octets a second.
const slowRate = 64 << 10

// transferBound is how long the whole of a file may take to come over
// its data connection: the timeout, and the time that a file of
// maxFileSize octets takes at slowRate. A deadline for each read alone
// would let a sender that sends an octet within each timeout hold the
// data connection and its passive port for as long as it liked.
func transferBound(timeout time.Duration, maxFileSize int) time.Duration {
	return timeout + time.Duration(maxFileSize)*time.Second/slowRate
}

// deadlineReader gives each read its own deadline, so that a transfer
// that stalls fails, however long the file, and lets no read go past
// end, the bound of the whole transfer.
type deadlineReader struct {
	conn    net.Conn
	timeout time.Duration
	end     time.Time
}

func (r deadlineReader) Read(p []byte) (int, error) {
	deadline := time.Now().Add(r.timeout)
	if r.end.Before(deadline) {
		deadline = r.end
	}
	if err := r.conn.SetReadDeadline(deadline); err != nil {
		return 0, err
	}
	return r.conn.Read(p)
}
