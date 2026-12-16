package deck

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// CheckExcerpts reports the excerpts of a deck that are no longer in the
// file they name. An excerpt is a code block right below a paragraph that
// is nothing but a link to a file, or right below another excerpt of the
// same file in the same language, such as two "go" blocks; a block in
// another language, such as the "sh" command that runs the excerpt, ends
// the excerpts of the file. The lines of an excerpt have to be lines of
// that file, one after another, as they are, except where Quotes lets
// it leave lines or characters out. A code change that the deck did not
// follow would otherwise leave the slide showing code that is not
// there.
//
// A link to a file that does not exist is left to CheckLinks.
func CheckExcerpts(d *Deck) []error {
	var problems []error
	files := map[string][]string{}
	for _, slide := range d.Slides {
		for _, column := range d.Sections(slide) {
			target, info := "", ""
			for _, b := range column {
				switch b := b.(type) {
				case Paragraph:
					target, info = linkedFile(b), ""
				case Code:
					if target == "" || (info != "" && b.Info != info) {
						target = ""
						continue
					}
					info = b.Info
					file := filepath.Join(filepath.Dir(d.Path), filepath.FromSlash(target))
					lines, ok := files[file]
					if !ok {
						lines = ReadLines(file)
						files[file] = lines
					}
					if lines != nil && !Quotes(lines, b.Lines) {
						problems = append(problems, fmt.Errorf("%s: slide %d: the excerpt that starts %q is not in %s, line for line", d.Path, slide.Number, firstLine(b.Lines), target))
					}
				default:
					target, info = "", ""
				}
			}
		}
	}
	return problems
}

// linkedFile returns the file that a paragraph of one link names, or ""
// for any other paragraph.
func linkedFile(p Paragraph) string {
	if len(p.Lines) != 1 || len(p.Lines[0]) != 1 {
		return ""
	}
	href := p.Lines[0][0].Href
	if href == "" || strings.Contains(href, "://") || strings.Contains(href, "#") {
		return ""
	}
	return href
}

// ReadLines returns the lines of a file the way the parser keeps the
// lines of a code block: tabs as four spaces, without trailing blanks.
// It returns nil for a file that cannot be read.
func ReadLines(file string) []string {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return CodeLines(string(text))
}

// CodeLines splits text into lines the way the parser keeps the lines of
// a code block.
func CodeLines(text string) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.ReplaceAll(strings.TrimRight(l, " \t"), "\t", "    ")
	}
	return lines
}

// Omission is what an excerpt writes for text that it leaves out. A
// line of it alone leaves out one or more lines of the file; within a
// line it leaves out one or more characters.
const Omission = "…"

// PartHeading starts a line that begins a part of a file, such as a
// message of a record of SIP messages. The lines that an omission
// leaves out may not hold one: an excerpt shows one part, or parts
// whose headings it shows.
const PartHeading = "=== "

// Quotes reports whether part quotes whole: its lines are lines of
// whole, one after another, except where part leaves lines or
// characters out with Omission. What part shows comes in the order of
// whole, and no omitted lines cross from one part of whole to the next.
func Quotes(whole, part []string) bool {
	var runs [][]string
	run := []string{}
	for _, l := range part {
		if strings.TrimSpace(l) == Omission {
			runs = append(runs, run)
			run = []string{}
			continue
		}
		run = append(run, l)
	}
	runs = append(runs, run)
	if len(runs) == 1 {
		return len(part) == 0 || matchesFrom(whole, part, 0, len(whole)) >= 0
	}
	if slices.ContainsFunc(runs, func(r []string) bool { return len(r) == 0 }) {
		return false // an omission at either end, or two in a row, leave out nothing that the excerpt shows the bounds of
	}
	return quotesFrom(whole, runs, 0, true)
}

// quotesFrom reports whether the runs match whole in order from line
// from on: the first anywhere at or after from when anywhere is true,
// each one after it past at least one omitted line, none of which
// begins a part.
func quotesFrom(whole []string, runs [][]string, from int, anywhere bool) bool {
	if len(runs) == 0 {
		return true
	}
	limit := len(whole)
	if !anywhere {
		// The omitted lines end before the next part.
		for i := from; i < len(whole); i++ {
			if strings.HasPrefix(whole[i], PartHeading) {
				limit = i
				break
			}
		}
		from++ // an omission leaves out one line at least
	}
	for i := from; i < limit+1 && i+len(runs[0]) <= len(whole); i++ {
		if j := matchesFrom(whole, runs[0], i, i+1); j >= 0 && quotesFrom(whole, runs[1:], j+len(runs[0]), false) {
			return true
		}
	}
	return false
}

// matchesFrom is the first line of whole, from from and before before,
// at which the lines of run match one after another; -1 if there is
// none.
func matchesFrom(whole, run []string, from, before int) int {
	for i := from; i < before && i+len(run) <= len(whole); i++ {
		if slices.EqualFunc(whole[i:i+len(run)], run, lineQuotes) {
			return i
		}
	}
	return -1
}

// lineQuotes reports whether the line of an excerpt quotes the line of
// a file: it is that line, or it is that line with one or more
// characters left out at each Omission.
func lineQuotes(file, excerpt string) bool {
	if file == excerpt {
		return true
	}
	pieces := strings.Split(excerpt, Omission)
	if len(pieces) == 1 || !strings.HasPrefix(file, pieces[0]) {
		return false
	}
	rest := file[len(pieces[0]):]
	for _, p := range pieces[1 : len(pieces)-1] {
		// At least one character goes before the piece.
		i := strings.Index(rest[min(1, len(rest)):], p)
		if i < 0 {
			return false
		}
		rest = rest[min(1, len(rest))+i+len(p):]
	}
	last := pieces[len(pieces)-1]
	return len(rest) > len(last) && strings.HasSuffix(rest, last)
}

func firstLine(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[0])
}
