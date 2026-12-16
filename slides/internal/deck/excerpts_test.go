package deck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckExcerpts(t *testing.T) {
	dir := t.TempDir()
	code := "package peer\n\n" +
		"// Timeout bounds the wait.\n" +
		"func (p *Peer) Request(ctx context.Context) error {\n" +
		"\tctx, cancel := context.WithTimeout(ctx, p.timeout)\n" +
		"\tdefer cancel()\n" +
		"\treturn nil\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(dir, "peer.go"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	source := "---\ntitle: T\nfooter: F\nlang: en\n---\n\n# T\n\n---\n\n## Excerpts\n\n" +
		"[peer.go](peer.go)\n\n" +
		"```go\nfunc (p *Peer) Request(ctx context.Context) error {\n\tctx, cancel := context.WithTimeout(ctx, p.timeout)\n```\n\n" +
		"```go\n\treturn nil\n}\n```\n\n" +
		"```sh\ngo test ./peer\n```\n\n" +
		"```go\nnot = an.excerpt()\n```\n\n" +
		"- A list ends the excerpts of peer.go.\n\n" +
		"```go\nnot = an.excerpt()\n```\n\n" +
		"---\n\n## Drift\n\n" +
		"[peer.go](peer.go)\n\n" +
		"```go\n\tctx, cancel := context.WithTimeout(ctx, p.node.timers.Answer)\n```\n\n" +
		"```go\n\tctx, cancel := context.WithTimeout(ctx, p.timeout)\n\treturn nil\n```\n\n" +
		"[missing.go](missing.go)\n\n" +
		"```go\nfunc gone() {}\n```\n"
	d, err := Parse(filepath.Join(dir, "deck.md"), source)
	if err != nil {
		t.Fatal(err)
	}
	problems := CheckExcerpts(d)
	if len(problems) != 2 {
		t.Fatalf("problems = %v, want two", problems)
	}
	for i, first := range []string{"p.node.timers.Answer", "p.timeout"} {
		if got := problems[i].Error(); !strings.Contains(got, "slide 3") || !strings.Contains(got, first) || !strings.Contains(got, "not in peer.go") {
			t.Errorf("problem %d = %q, want the excerpt of slide 3 with %q, not in peer.go", i, got, first)
		}
	}
}

// TestQuotes covers the omissions of an excerpt: "…" alone on a line
// leaves out lines, within a line it leaves out characters, and what
// the excerpt shows stays in the order of the file and within one part
// of it.
func TestQuotes(t *testing.T) {
	record := []string{
		"=== UE 1 sends",
		"INVITE tel:+12025550102 SIP/2.0",
		"Via: SIP/2.0/UDP 172.28.0.100:5060;branch=z9hG4bKX3J;rport",
		"CSeq: 1 INVITE",
		"Content-Length: 0",
		"",
		"=== UE 1 receives",
		"SIP/2.0 180 Ringing",
		"CSeq: 1 INVITE",
		"Content-Length: 0",
	}
	for _, c := range []struct {
		name    string
		excerpt []string
		want    bool
	}{
		{"lines one after another", []string{"INVITE tel:+12025550102 SIP/2.0", "Via: SIP/2.0/UDP 172.28.0.100:5060;branch=z9hG4bKX3J;rport"}, true},
		{"lines left out within a message", []string{"INVITE tel:+12025550102 SIP/2.0", "…", "Content-Length: 0"}, true},
		{"an indented omission", []string{"INVITE tel:+12025550102 SIP/2.0", "    …", "Content-Length: 0"}, true},
		{"characters left out within a line", []string{"Via: SIP/2.0/UDP 172.28.0.100:5060;branch=z9hG4bK…;rport"}, true},
		{"two omissions within a line", []string{"Via: SIP/2.0/UDP …:5060;branch=…;rport"}, true},
		{"the heading of the next message shown", []string{"INVITE tel:+12025550102 SIP/2.0", "…", "=== UE 1 receives", "SIP/2.0 180 Ringing"}, true},
		{"an omission that leaves out no line", []string{"INVITE tel:+12025550102 SIP/2.0", "…", "Via: SIP/2.0/UDP 172.28.0.100:5060;branch=z9hG4bKX3J;rport"}, false},
		{"an omission that leaves out no character", []string{"CSeq: 1 …INVITE"}, false},
		{"lines out of the order of the file", []string{"Content-Length: 0", "…", "INVITE tel:+12025550102 SIP/2.0"}, false},
		{"characters out of the order of the line", []string{"Via: SIP/2.0/UDP …;rport…:5060"}, false},
		{"an omission across two messages", []string{"INVITE tel:+12025550102 SIP/2.0", "…", "SIP/2.0 180 Ringing"}, false},
		{"an omission at the start", []string{"…", "Content-Length: 0"}, false},
		{"a line that is not in the file", []string{"INVITE tel:+12025550102 SIP/2.0", "…", "Content-Length: 1"}, false},
	} {
		if got := Quotes(record, c.excerpt); got != c.want {
			t.Errorf("%s: Quotes = %v, want %v", c.name, got, c.want)
		}
	}
	// A file can have the omission itself on a line, which an excerpt
	// quotes as it is.
	if !Quotes([]string{`fmt.Println("…")`}, []string{`fmt.Println("…")`}) {
		t.Error("a line with … in the file is not quoted as it is")
	}
}
