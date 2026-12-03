package ftp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Client is the user side of FTP for uploads: it logs in, stores files
// by name, and quits. Each step, from connecting to the reply of QUIT,
// fails when it takes longer than the timeout that Dial was given, or
// goes on past the deadline of the context of DialContext.
type Client struct {
	conn    net.Conn
	r       *bufio.Reader
	timeout time.Duration
	ctx     context.Context
	// stop ends the watch on ctx, which cuts a step short once ctx is
	// done.
	stop func() bool
}

// Error is a reply that turned a command down. Its first digit tells the
// sender what to do (RFC 959 4.2): 4 to send the same command again
// later, 5 not to.
type Error struct {
	// Command is the command that the reply answered, without the
	// password of PASS.
	Command string
	Reply   Reply
}

func (e *Error) Error() string { return "ftp: " + e.Command + ": " + e.Reply.String() }

// Dial opens the control connection to the server at address and waits
// for its greeting.
func Dial(address string, timeout time.Duration) (*Client, error) {
	return DialContext(context.Background(), address, timeout)
}

// DialContext is Dial for a session that ends with ctx: no step of the
// Client waits past the deadline of ctx, and a step under way when ctx
// is done ends then, so that the whole of an upload fits in the time
// that its caller has.
func DialContext(ctx context.Context, address string, timeout time.Duration) (*Client, error) {
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("ftp: connecting to %s: %w", address, err)
	}
	c := &Client{conn: conn, r: bufio.NewReader(conn), timeout: timeout, ctx: ctx}
	c.stop = context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	r, err := c.read("the greeting")
	// 120 says that the server will be ready later, and the 220 follows
	// (RFC 959 5.4).
	if err == nil && r.Code == 120 {
		r, err = c.read("the greeting after 120")
	}
	if err == nil && r.Code != 220 {
		err = &Error{Command: "the greeting", Reply: r}
	}
	if err != nil {
		c.stop()
		conn.Close()
		return nil, err
	}
	return c, nil
}

// deadline is when the step that starts now has to end: after the
// timeout of a step, or at the deadline of the context, whichever comes
// first, and at once when the context is done.
func (c *Client) deadline() time.Time {
	if c.ctx.Err() != nil {
		return time.Now()
	}
	d := time.Now().Add(c.timeout)
	if end, ok := c.ctx.Deadline(); ok && end.Before(d) {
		d = end
	}
	return d
}

// Login logs in with USER and PASS. A user name or a password that
// holds CR, LF or NUL is turned down before anything is sent.
func (c *Client) Login(user, password string) error {
	if err := checkArgument("user name", user); err != nil {
		return err
	}
	if err := checkArgument("password", password); err != nil {
		return err
	}
	r, err := c.command("USER "+user, "USER "+user)
	if err != nil {
		return err
	}
	switch r.Code {
	case 230:
		return nil // no password needed
	case 331:
	default:
		return &Error{Command: "USER " + user, Reply: r}
	}
	r, err = c.command("PASS "+password, "PASS")
	if err != nil {
		return err
	}
	if r.Code != 230 && r.Code != 202 {
		return &Error{Command: "PASS", Reply: r}
	}
	return nil
}

// Store sends file under name with STOR, in TYPE I, so that the server
// gets every octet as it is, over a data connection that EPSV sets up. A
// reply that refuses the STOR comes back as an *Error. A name that holds
// CR, LF or NUL is turned down before anything is sent.
func (c *Client) Store(name string, file []byte) error {
	if err := checkArgument("file name", name); err != nil {
		return err
	}
	if err := c.expect("TYPE I", 200); err != nil {
		return err
	}
	// The data connection goes between the same two hosts as the
	// control connection, for which RFC 2428 4 asks the client for EPSV.
	r, err := c.command("EPSV", "EPSV")
	if err != nil {
		return err
	}
	if r.Code != 229 {
		return &Error{Command: "EPSV", Reply: r}
	}
	port, err := epsvPort(r.Text)
	if err != nil {
		return err
	}
	address := net.JoinHostPort(c.conn.RemoteAddr().(*net.TCPAddr).IP.String(), strconv.Itoa(port))
	dialer := net.Dialer{Deadline: c.deadline()}
	data, err := dialer.DialContext(c.ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("ftp: opening the data connection to %s: %w", address, err)
	}
	defer data.Close()
	defer context.AfterFunc(c.ctx, func() { data.SetDeadline(time.Now()) })()
	stor := "STOR " + name
	r, err = c.command(stor, stor)
	if err != nil {
		return err
	}
	if r.Code/100 != 1 {
		return &Error{Command: stor, Reply: r}
	}
	sent := c.send(data, file)
	// Closing the data connection marks the end of the file in stream
	// mode (RFC 959 3.4.1).
	if err := data.Close(); sent == nil {
		sent = err
	}
	// The reply tells more than a failed write: a server that stops
	// reading a file too large says so, and then the write fails.
	r, err = c.read("the reply to " + stor)
	switch {
	case err != nil && sent != nil:
		return fmt.Errorf("ftp: sending %s: %w", name, sent)
	case err != nil:
		return err
	case r.Code/100 != 2:
		return &Error{Command: stor, Reply: r}
	case sent != nil:
		return fmt.Errorf("ftp: sending %s: %w", name, sent)
	}
	return nil
}

// checkArgument turns down an argument of a command that holds CR or
// LF, which RFC 959 5.3.2 keeps out of every argument: either ends the
// command line, and what came after it would reach the server as a
// command of its own. It turns down NUL as well, which no file name
// holds, and at which a server that keeps its strings in C would read
// the argument as ended.
func checkArgument(what, v string) error {
	if strings.ContainsAny(v, "\r\n\x00") {
		return fmt.Errorf("ftp: the %s holds CR, LF or NUL, which an argument of a command may not hold", what)
	}
	return nil
}

// Quit sends QUIT and closes the control connection, which it closes
// whatever the server answers.
func (c *Client) Quit() error {
	defer c.stop()
	defer c.conn.Close()
	return c.expect("QUIT", 221)
}

// send writes file to the data connection, with a deadline for each
// part, so that a transfer that stalls fails, however long the file.
func (c *Client) send(data net.Conn, file []byte) error {
	const part = 64 << 10
	for len(file) > 0 {
		n := min(len(file), part)
		if err := data.SetWriteDeadline(c.deadline()); err != nil {
			return err
		}
		if _, err := data.Write(file[:n]); err != nil {
			return err
		}
		file = file[n:]
	}
	return nil
}

func (c *Client) expect(cmd string, code int) error {
	r, err := c.command(cmd, cmd)
	if err != nil {
		return err
	}
	if r.Code != code {
		return &Error{Command: cmd, Reply: r}
	}
	return nil
}

// command sends a command line and reads its reply. shown is the command
// as errors name it.
func (c *Client) command(line, shown string) (Reply, error) {
	if err := c.conn.SetWriteDeadline(c.deadline()); err != nil {
		return Reply{}, err
	}
	if _, err := c.conn.Write([]byte(line + "\r\n")); err != nil {
		return Reply{}, fmt.Errorf("ftp: sending %s: %w", shown, err)
	}
	return c.read("the reply to " + shown)
}

// read reads one reply, of one line or of several (RFC 959 4.2): the
// first line of several has a hyphen after the code, and the last one
// the same code and a space.
func (c *Client) read(what string) (Reply, error) {
	if err := c.conn.SetReadDeadline(c.deadline()); err != nil {
		return Reply{}, err
	}
	line, err := c.line(what)
	if err != nil {
		return Reply{}, err
	}
	if len(line) < 4 || (line[3] != ' ' && line[3] != '-') {
		return Reply{}, fmt.Errorf("ftp: waiting for %s: %q is no reply", what, line)
	}
	code, err := strconv.Atoi(line[:3])
	if err != nil || code < 100 || code > 599 {
		return Reply{}, fmt.Errorf("ftp: waiting for %s: %q is no reply", what, line)
	}
	text := line[4:]
	if line[3] == '-' {
		last := line[:3] + " "
		for !strings.HasPrefix(line, last) {
			if line, err = c.line(what); err != nil {
				return Reply{}, err
			}
			text += "\n" + strings.TrimPrefix(line, last)
		}
	}
	return Reply{Code: code, Text: text}, nil
}

func (c *Client) line(what string) (string, error) {
	line, err := c.r.ReadString('\n')
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return "", fmt.Errorf("ftp: %s did not come within %s: %w", what, c.timeout, err)
	}
	if err != nil {
		return "", fmt.Errorf("ftp: waiting for %s: %w", what, err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// epsvPort reads the port of a reply to EPSV, the text of which holds
// (|||port|) with some delimiter in place of | (RFC 2428 3).
func epsvPort(text string) (int, error) {
	open, end := strings.IndexByte(text, '('), strings.LastIndexByte(text, ')')
	if open < 0 || end < open+6 {
		return 0, fmt.Errorf("ftp: the reply to EPSV names no port: %q", text)
	}
	inner := text[open+1 : end]
	fields := strings.Split(inner, inner[:1])
	if len(fields) != 5 || fields[1] != "" || fields[2] != "" || fields[4] != "" {
		return 0, fmt.Errorf("ftp: the reply to EPSV names no port: %q", text)
	}
	port, err := strconv.Atoi(fields[3])
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("ftp: the reply to EPSV names no port: %q", text)
	}
	return port, nil
}
