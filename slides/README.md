# Slides

[日本語](README.ja.md)

Slides that show how the IMS works in diagrams and steps. The explanation is in the Book ([docs/book/en/](../docs/book/en/README.md)); the slides show the same questions one step at a time, on the map of the network and on ladder diagrams. Each deck is a text file in a small Markdown-like format. A generator of this repository, [cmd/slides](cmd/slides/main.go), lays out every slide and writes two files of it: a pptx to edit in PowerPoint, and an HTML page to read through on your own. The same generator also draws the figures of the Book from the scenes of the decks.

A slide is either a page of text, tables and code, or a scene: a diagram of the network or of the code that the reader steps through. A scene follows a signal one hop at a time, moves in on the node that handles it, opens that node to show the values it received, what it computes and where it keeps them, and draws the next signal that follows from it. The HTML steps through a scene; the pptx keeps the states of it that a still page can explain, with the text of the steps written out beside the diagram.

The decks are written to be understood by reading alone. A question that a slide asks is answered on the same slide or on the slides right after it. The steps that run the setup are in the guides in [docs/guide/](../docs/guide/), and the decks point to those sections for anyone who wants to run it. The guides also have the full ladder diagrams and the explanation of the headers to look at in the capture.

| Deck | Japanese | English | Guide |
| --- | --- | --- | --- |
| The map of a phone call (the paths of signalling and voice, the three layers) | [decks/ja/phone-map.md](decks/ja/phone-map.md) | [decks/en/phone-map.md](decks/en/phone-map.md) | [volte](../docs/guide/en/volte.md) |
| 0. Go for reading this repository | [decks/ja/00-go.md](decks/ja/00-go.md) | [decks/en/00-go.md](decks/en/00-go.md) | [A Tour of Go](https://go.dev/tour/) |
| 1. Package layout | [decks/ja/01-packages.md](decks/ja/01-packages.md) | [decks/en/01-packages.md](decks/en/01-packages.md) | [README](../README.md) |
| 2. The map of the network | [decks/ja/02-network.md](decks/ja/02-network.md) | [decks/en/02-network.md](decks/en/02-network.md) | [Guides](../docs/guide/en/README.md) |
| 3. Captures and the Lab | [decks/ja/03-captures.md](decks/ja/03-captures.md) | [decks/en/03-captures.md](decks/en/03-captures.md) | [capture](../docs/guide/en/capture.md), [lab](../docs/guide/en/lab.md) |
| 4. Registration | [decks/ja/04-registration.md](decks/ja/04-registration.md) | [decks/en/04-registration.md](decks/en/04-registration.md) | [registration](../docs/guide/en/registration.md) |
| 5. Voice call | [decks/ja/05-call.md](decks/ja/05-call.md) | [decks/en/05-call.md](decks/en/05-call.md) | [call](../docs/guide/en/call.md) |
| 6. SMS over IP | [decks/ja/06-sms.md](decks/ja/06-sms.md) | [decks/en/06-sms.md](decks/en/06-sms.md) | [sms](../docs/guide/en/sms.md) |
| 7. Supplementary services (MMTel AS) | [decks/ja/07-mmtel.md](decks/ja/07-mmtel.md) | [decks/en/07-mmtel.md](decks/en/07-mmtel.md) | [mmtel](../docs/guide/en/mmtel.md) |
| 8. The MRF (announcements, tones, conferences) | [decks/ja/08-mrf.md](decks/ja/08-mrf.md) | [decks/en/08-mrf.md](decks/en/08-mrf.md) | [mrf](../docs/guide/en/mrf.md) |
| 9. VoLTE (access network, IMS AKA, Rx, preconditions) | [decks/ja/09-volte.md](decks/ja/09-volte.md) | [decks/en/09-volte.md](decks/en/09-volte.md) | [volte](../docs/guide/en/volte.md) |
| 10. Two networks joined at the border (the IBCF and the TrGW) | [decks/ja/10-interconnect.md](decks/ja/10-interconnect.md) | [decks/en/10-interconnect.md](decks/en/10-interconnect.md) | [interconnect](../docs/guide/en/interconnect.md) |

The deck on the map of a phone call comes before all the others. It has no number because it shows not the nodes of this configuration but what every phone network shares: the paths of signalling and voice, and the three layers of radio access, packet core and IMS.

Decks 1 to 10 go from the map of the code, the map of the network and the two ways of reading the signaling through registration, the call and SMS to the supplementary services, the media that the network itself plays and mixes, the VoLTE call, and a call that leaves for another operator's network. The numbers are the recommended order:

- The map of the network and the deck on captures and the Lab come before registration, because every deck from there on reads a part of that map in a capture, and most of them open the Lab as well.
- The MRF deck comes after the supplementary services, because the MMTel AS is what drives the MRFC over Mr'.
- The VoLTE deck comes after them, because the VoLTE guide builds on the MMTel AS, and every VoLTE call goes through it.
- The deck on two networks comes last, because it repeats the flows of the decks before it across a border: the call that still visits the MMTel AS and the short messages of the SMS deck, read in the captures of both networks and of the link between them, and the conference of the MRF deck, whose URI has to reach a participant of the other network unchanged.

Deck 0 comes before the other numbered decks: it explains the Go that a reader of this repository meets, with excerpts of the code, for those who have not read Go before.

## The order of reading, and the Book

The numbers are the recommended order. The table of contents of the Book ([docs/book/en/README.md](../docs/book/en/README.md)) gives an order of reading: the introduction, the part that follows the flows in this implementation, intermediate and advanced. In the introduction, the paths of signalling and voice and the three layers use figures drawn from the scenes of the deck on the map of a phone call, and the first registration uses figures drawn from the registration deck. Ideas that make no scene of a deck, such as packets of voice, circuits and packets, and the time from attaching to registering, are explained with figures of the chapters' own. The chapters that show this implementation's signals use figures drawn from the scenes of the decks. Read the chapter and then step through the scenes, or see the scenes first and read the reasons in the chapter; either works.

- Read the deck on the map of a phone call first. The other decks take for granted that signalling and voice go separate ways, and that the P-CSCF is the entry to IMS.
- Read the map of the network and the deck on captures and the Lab before registration. Every deck from there on reads a part of that map in a capture.
- Read the decks on registration and the call before those on SMS, the supplementary services, the MRF, VoLTE and the interconnect. The later decks do not explain again how to read Path, Service-Route, the LIR, INVITE, PRACK, ACK and an iFC.
- The MRF deck comes after the supplementary services, and the VoLTE deck after that. The MMTel AS is what drives the MRFC, and every VoLTE call goes through the MMTel AS.
- The deck on two networks comes last. It runs the flows of the call, SMS and the conference from the decks before it across the border.
- Deck 0, on Go, is optional. It helps those who have not read Go before to read the excerpts of the code in the decks and the Book.

The clause numbers are those of the editions that the guides name. Another edition may number them differently.

To run it yourself, start the setup from the section of the guide that the deck points to, and open the capture. The captures of each scenario are written by the e2e scripts (`scripts/e2e-registration.sh`, `e2e-sms.sh`, `e2e-mmtel.sh`, `e2e-mrf.sh`, `e2e-volte.sh` and `e2e-interconnect.sh`), so reading one takes a run of the script.

## Build

You need Go, the version in [go.mod](../go.mod); with `GOTOOLCHAIN=auto` an older Go fetches it. Nothing else: no Node, no browser, no fonts, no LibreOffice. Run these in this directory.

```sh
GOTOOLCHAIN=auto go run ./cmd/slides check   # check every deck
GOTOOLCHAIN=auto go run ./cmd/slides build   # check, then write dist/
```

Without Go on the host, run the same in the container that builds the rest of the repository, from the root of the repository:

```sh
MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD:/src" -v ims-practice-gomod:/go/pkg/mod \
  -w /src/slides golang:1.27.4-alpine go run ./cmd/slides build
```

`build` writes `dist/ja/` and `dist/en/`, one `.pptx` and one `.html` per deck. It writes nothing when a check fails. `dist/` is not tracked by Git. The output depends only on the sources, so building twice gives the same files.

The links to the guides are relative, so they work in the files that are opened from `dist/` inside a checkout. For files that are copied elsewhere, such as a CI artifact, give the address of the repository tree and the links become absolute:

```sh
go run ./cmd/slides -repo-url https://github.com/<owner>/<repository>/blob/<commit> build
```

## Book

The text of the Book is plain Markdown in [docs/book/](../docs/book/en/README.md), which the repository host shows as it is. The generator reads three shapes in the text:

- An image that points to `figures/<deck>.<scene>.<step>.svg` is a figure. It draws the scene and step from the deck in the same language. Maps normally show the network. On a map without groups, opening a node frames its parts and the endpoints of every visible signal. A ladder diagram shows its first visible row through its last. Below the diagram go the table of the fields that the step shows in `detail`, and below that the legend of the line styles and the basis of the diagram (the behaviour of this implementation, the structure of its code, a procedure of the specification, or an example for the explanation). The SVG uses no CSS and no script, so it opens on its own as an image.
- A code block right below a paragraph that is only a link to a file is an excerpt of that file. As in the decks, it must equal consecutive lines of the file, but for what it leaves out with `…`.
- A link to a chapter file in the same directory is a link to a chapter.

The order of the chapters is in [docs/book/book.yaml](../docs/book/book.yaml), and the `README.md` of each language is the table of contents. [docs/book/units.yaml](../docs/book/units.yaml) lists, for each unit of study, the question, the setup, the chapter, the scenes, the names of the code and the tests that the explanation cites, the clauses, and the commit of the code that was checked.

```sh
GOTOOLCHAIN=auto go run ./cmd/slides figures   # redraw the figures of the text from the decks, and delete those that no chapter uses
GOTOOLCHAIN=auto go run ./cmd/slides check     # check the text along with the decks
```

`check` reports these in the text: a link to a file or heading that does not exist, an excerpt that is no longer in its file, a figure that differs by even one byte from what the current deck draws, a figure file that no chapter uses, a figure whose scene or step does not exist, a chapter that the table of contents does not link, a chapter file that is not in `book.yaml`, a chapter whose figures or excerpts differ between Japanese and English, and a function, type, test or scene that a unit of study names but that no longer exists. It also lists a unit as "to read again" when its code or tests have changed since its `verified` commit. That only lists it and does not fail. Read the chapter again, and if it is still right, move `verified` forward.

### Make a Zenn draft

This writes the Book in the shape of a Zenn book and previews it locally. What it writes is an unpublished draft (`published: false`), and it sends nothing anywhere.

```sh
GOTOOLCHAIN=auto go run ./cmd/slides -repo-url https://github.com/yuu-biz/ims-practice/blob/$(git rev-parse HEAD) zenn
node book-images.js dist/zenn
cd dist/zenn && npx zenn-cli@0.5.14 preview
```

`zenn` writes `config.yaml` and the chapter files to `dist/zenn/books/ims-practice-book/`, and the SVG of the figures to `dist/zenn/images/ims-practice-book/`. The title of a chapter moves into its front matter. A link to a chapter becomes a link to that chapter in the book, and a link to any other file becomes its GitHub address at the commit of `-repo-url`. Each excerpt is also checked against the file at that commit, and if it differs, nothing is written. With `-lang en`, it writes the English text to `books/ims-practice-book-en/`. Zenn does not accept SVG images, so `book-images.js` turns each figure into a PNG at twice the size with Chromium, and also draws the cover `cover.png` (500 × 700). It needs Playwright and its Chromium. The images of the preview load lazily, so scroll before you look at them.

## What is in the pptx

The pptx is an ordinary PowerPoint file. Everything on a slide is a native object that can be edited:

| On the slide | In the pptx |
| --- | --- |
| Title, subtitle, footer, slide number | Placeholders of the slide layouts "Title Slide", "Section Header" and "Title Only". The titles show in PowerPoint's outline. |
| Paragraphs, lists, block quotes | Text boxes. Bullets are bullets of the paragraph, numbers are automatic numbering. |
| Tables | Tables (`a:tbl`), with a header row. |
| Code blocks | Text boxes in a monospace font, on a grey fill. |
| Ladder diagrams | One group of shapes: a box and a line for each participant, an arrow (a connector with an arrowhead) and a text box for each message, a box for each note. Ungroup it to edit a part. |
| The diagram of a scene | One group of shapes named after what they show: a rounded box with its text for each node (`node icscf`), a connector with an arrowhead for each message (`event uar1`) and a text box for its label (`label uar1`), a box for each processing step in a node. The inside of an open node is drawn over the map: its frame (`inside scscf`), a box for each part (`part scscf.store`), a box for each value (`value stored-nonce`) and an arrow for each flow between parts (`event put-challenge`). The names show in PowerPoint's selection pane. |
| Links to the guides | Hyperlinks. The package keeps their addresses as URIs, so a Japanese anchor is percent-encoded (`%E7%99%BB...`). |

There are no pictures, and there are no speaker notes.

A scene gives a page for each of its checkpoints, the states that its source marks to keep, and the last step of the scene is always one. The page draws the diagram as the checkpoint leaves it, numbers each message with the step that is about it, and writes out, beside or below the diagram, the title and the text of every step since the checkpoint before, with the fields of their messages in a table. A page that the learner reads without stepping through the scene so says what the HTML shows one step at a time. A map too large to share a page with that text gets a page of its own, and the text follows on the next page. The longer explanation of the scene follows on a page of its own with the tag "Details". The arrows are not glued to the boxes: moving a node in PowerPoint leaves its arrows where they are.

Known limits:

- The pptx names its fonts: Calibri for Latin text, `Noto Sans CJK JP` for Japanese, Consolas for code. A machine without one of them substitutes another, whose letters may be wider or narrower.
- The generator measures text with the widths of Arial, which are wider than those of Calibri and of the Latin letters of most Japanese fonts. A line therefore fits wherever the fonts are of the usual widths, but the rows of a table may be a little taller than their text needs.
- A slide whose text was made smaller to fit (see "Check") keeps that smaller size in the pptx. Text typed into a box in PowerPoint does not move the boxes below it.

## The HTML

One file per deck, which opens from disk and loads nothing from the network. One slide shows at a time, scaled to the window. A page of text is drawn from the same boxes as the pptx. The heading above a scene diagram names the action in the current step. Message fields appear beside the diagram. The band below it explains the action and its place in the scene.

| Key | What it does |
| --- | --- |
| Right, Down, Page Down, Space, Enter | Next step; after the last step of a slide, the next slide |
| Left, Up, Page Up, Backspace | Back one step; from the first step of a slide, the last step of the slide before |
| Home, End | First slide, last step of the last slide |
| `d` | Open or close the longer explanation of a scene ("Read more"); Escape closes it |
| `p` | Play or pause: the steps go on by themselves, each held until its motion has ended and its text can be read. Any other key or button that moves stops it |
| `m` | Less motion: every change shows at once |
| `r` | The reading view; Escape goes back |
| `f` | Full screen |

The bar under the stage has the same buttons, a list of the slides, and a button for each step of the current scene. Use ↻ to replay the current step, including a step opened by a link. Space or Enter activates the focused button. Leaving the tab stops playback at the selected step.

The address names the slide and the step: `#select/uaa` for the step `uaa` of the scene `select`, `#12` for slide 12 when it is a page of text. A link or a reload opens the same state, and stepping to it, stepping back to it or opening it from its address draw the same picture: each step is drawn from its complete state, not from the step before it. An address that names no slide opens the first. The link to the deck in the other language keeps the address, so it opens the same step.

A step moves in the order of cause and effect. A node that the step before had open closes back into its box; the view glides to what the step is about; a node that the step opens grows out of its box, and then shows its parts and the values they hold; a message is drawn as it leaves, with an arrowhead moving from its sender to its receiver, and its label, the work of the receiver, the values that change and the card of its fields come when it arrives. A node that changes a value before it sends a message changes it first, and then the message leaves. A value that takes the place of another shows the old one for a moment, then strikes it through as the new one comes. "Less motion", or the setting of the system that asks for less motion, leaves all of it out and shows the end state of the step at once; nothing is lost. On a narrow screen, such as a phone, the slides are not scaled down: the text flows, the diagram takes the width of the screen, and the text of the step follows below it. On a landscape phone, a close-up on a ladder keeps the active exchange and its node names in view.

The reading view shows every slide one after the other: a page of text as flowing text, and a scene at each of its checkpoints, as the pptx does, followed by its longer explanation. Printing prints the reading view; "Save as PDF" in the print dialog makes a PDF of it.

With `?check` at the end of the address (`04-registration.html?check`), the page shows every slide, draws every step of every scene, and lists at its bottom each box whose text the browser drew larger than the box, each scene panel whose text does not fit, each node whose name is wider than its box, and each label of a message that covers a node or another label. Inside an open node it lists a name or a value wider than its part or its chip, a label of a flow over a part or another label, and a label of a message on the frame. For each step that is not `whole`, it also measures the label of the active event and the name of each node in focus, which must be at least 13 px and 15 px on the stage of 1280 by 720, 1.5 times that on a video of 1920 by 1080; a smaller one asks for fewer nodes in the view or a step that zooms. It confirms the measure of the build with the fonts of a real browser.

[check-html.js](check-html.js) does this for every deck in a headless Chromium. Run it here after `build`:

```sh
node check-html.js   # reads dist/
```

It prints, for each deck, the number of problems and the fonts that drew the text, and fails when there is a problem, or when more than 1% of the glyphs of a deck come from fonts that the deck does not name: that is what a machine without the fonts of the decks shows, and its measure would say nothing. A symbol that none of the fonts has, such as "⊕", comes from another font on any machine and stays under that share. It needs Node with Playwright and its Chromium, and the fonts: on Ubuntu, the packages `fonts-crosextra-carlito` (`Carlito`, with the widths of `Calibri`), `fonts-noto-cjk` (`Noto Sans CJK JP`) and `fonts-dejavu-core` (`DejaVu Sans Mono`).

### Sizes

The units differ between the outputs, and the same number is not the same length in each.

| Where | Unit | Size |
| --- | --- | --- |
| A page of the layout, and the pptx | point; 1 point is 12700 EMU | 960 by 540 points, 13⅓ by 7½ inches |
| The stage of the HTML | CSS pixel | 1280 by 720, scaled to the window. A page of text is drawn at 4/3 of its points, so that it fills the stage. |
| A diagram | its own unit | A grid of 300 by 160 per node on a map, a column of 168 and a row of 42 on a ladder. Each output scales the diagram to its room. |
| The reading view and the printout | CSS pixel | The width of the window, or of the paper |

## Check

`go run ./cmd/slides check` reports:

- a mistake in a source, with its line: an unknown block, a table row with too many cells, an HTML comment;
- a slide whose content does not fit, even at 80% of the text size. Nothing is cut off or shrunk further in silence: split the slide or shorten it;
- a link to a file that does not exist, and a link to a heading of a guide that no longer exists. The decks link to the steps of the guides by heading, so a renamed heading breaks them;
- a code excerpt that is no longer in its file. An excerpt is a code block right below a paragraph that is only a link to a file, and the code blocks in the same language that follow it, such as a second `go` block; a block in another language, such as the `sh` that runs the code, ends them. Each excerpt has to be lines of the file, one after another, as they are there, tabs and all, so a change of the code that the deck did not follow fails the check. An excerpt may leave text out with `…`: a line of `…` alone leaves out one or more lines, and `…` within a line leaves out one or more characters. What the excerpt shows stays in the order of the file, and the lines left out may not hold a line that begins with `=== `, which starts a message in a record of SIP messages, so that an excerpt does not join the end of one message to the start of the next;
- a deck that is missing in one language, or whose slides differ between the languages in number or in layout, or whose model or scenes differ: the ids, the nodes and their places, the senders and receivers of the events, the names of the signals, the number of fields, and the complete state of each step;
- a mistake in a scene, with its line: an unknown key, an id that is taken, an event that a step shows twice or hides without showing, a node that the scene does not draw, and a checkpoint whose diagram and text do not fit on a page;
- a command of a deck that the repository does not take. The check reads the `sh` blocks and the inline code: for `docker compose`, the services and the profiles of `compose.yaml` (or of the files that `-f` names); for `ue`, also inside `docker compose run`, the subcommands that `ue register -h` lists and, for each subcommand, the flags that `ue SUBCOMMAND -h` prints; for `curl` to the Lab, the method and the path against the routes that `internal/lab` registers, read from its source; and every path under `scripts/`. A `curl` to another address fails until the address and its package are added to `httpHosts` in [internal/facts/routes.go](internal/facts/routes.go).
- a node of a deck that the Compose files no longer run at that address. The check reads every table of a deck and, in each cell, every address of a Compose network and every subnet; a cell may write a list of addresses with the last number only, so `172.28.0.100, 101, 103` is three of them. Each has to be the address of a service, or the subnet of a network, of `compose.yaml` or of `deploy/interconnect/compose.yaml`, which adds the second network and the link between the two. Where the first two columns of a table are the nodes and their addresses, a service that the node column names in code (`` `mrfp` ``) also has to be the service of the addresses of its row. Four numbers outside the range of every Compose network are the clause of a specification, not an address. Only the tables are read: a diagram or a sentence may name an address on purpose that no node has, such as the host of no peer network whose requests a border drops.

A node whose name or role is wider than its box on a map or its head on a ladder, a label of a message that still covers a node or another label after the generator has looked for a free place, and a label wider than its ladder, which the view would cut, fail the check of the deck as well. So does the inside of an open node that covers a node, a label or a line that a step draws with it, a part or a value wider than a part can be, a line that crosses another part on its way to its own, and an inside wider than its ladder. So does a heading of a Japanese deck, of a slide or of a step, with a full stop inside it, such as 「CAT。着信側が選ぶ呼び出し音」: a heading names what the slide shows in one phrase, with a detail in parentheses.

The text of a scene goes through the same checks as the text of a slide: the lead, the title and the text of each step, and the names and values of the fields of the events it draws. A link in a step, or an address or a command in a field, fails as it would in a paragraph or a table.

For each deck it names the slides whose text was made smaller to fit, and by how much. To read the flags of `ue`, the check builds `./cmd/ue` at the root of the repository and runs it, so a check takes longer while Go builds it.

`go test ./...` at the root of the repository runs the same checks on the decks and the Book (the tests `TestDecks` and `TestBook` in `cmd/slides`), so the CI fails on them too.

The tests of `internal/pptx` build every deck as well and check each part of the package: that every part has a content type and every relationship a part, and that each element the writer makes has its children in the order, and the children and attributes, that the schemas of ECMA-376 give its type.

They then hand every part to `xmllint` to validate against those schemas themselves: [internal/pptx/testdata/ecma376](internal/pptx/testdata/ecma376/README.md) holds the Transitional schemas that Ecma International publishes with ECMA-376, the ones for the namespaces the writer makes, and names where each comes from. The schemas catch what a reader of the file would also refuse and the check of the order does not see, such as an attribute whose value is outside the set its type allows. A machine without `xmllint` (the package `libxml2-utils`) skips that test and runs the rest; with `PPTX_XMLLINT=xmllint` in the environment, a missing `xmllint` is a failure instead, which is how the CI runs it.

`python3 scripts/check_links.py` at the root checks the links of every Markdown file of the repository, the decks included.

## Write a deck

A deck is a text file that reads like Markdown in the repository. The format is small on purpose: a few block types, and a layout line where the default does not fit.

````markdown
---
title: A UE registers with the IMS
footer: ims-practice 4. Registration
lang: en
---

# A UE registers with the IMS

Registration with SIP Digest

---

## The shape of the whole

```ladder
UE, P-CSCF, I-CSCF, S-CSCF, HSS
UE -> P-CSCF -> I-CSCF: REGISTER // 1 - 2
I-CSCF <-> HSS: UAR, UAA // 3
UE <-- P-CSCF <-- I-CSCF <-- S-CSCF: 401 // 6
```

- The first REGISTER says who. The second proves it.

---

## Why there are two REGISTERs

The network answers the first REGISTER with a challenge for authentication (the nonce). In the second REGISTER, the UE answers that challenge.
````

- **Front matter.** The file starts with `title` (the name of the deck), `footer` (the text at the foot of each slide) and `lang` (`en` or `ja`, the same as the directory), between two `---` lines. No other key is allowed.
- **Slides.** A line `---` ends a slide. Each slide starts with its heading: `#` for the first slide, the title slide, and for a slide that opens a part of the deck; `##` for every other slide. A title slide and a section slide hold only paragraphs, which become the subtitle.
- **Layout.** A line `[layout: NAME]` before the heading picks a layout other than `content`. A `two-columns` slide has one line `[column]` between its two columns.
- **No comments.** An HTML comment `<!-- ... -->` is an error: the decks have no speaker notes. A question for the reader goes with its answer, on the same slide or on the slide right after it.

### Blocks

| Block | How to write it | On the slide |
| --- | --- | --- |
| Paragraph | Lines of text. A line break in the source is a line break on the slide. | Text |
| List | `- ` for bullets, `1. ` for numbers. A nested item is indented by two spaces, one level deep; an indented line without a marker continues the item above it. | Bullets or automatic numbers |
| Table | `\| a \| b \|` rows, with a delimiter row `\| --- \| ---: \|` after the header. `\|` in a cell is `\\|`. | A table across the whole width |
| Code | A fenced block, ` ``` ` with a word such as `sh` or `go`. Tabs become four spaces. | Monospace text, never wrapped; a wide block gets a smaller font |
| Ladder diagram | A fenced block ` ```ladder `, see below. | Shapes |
| Quote | Lines that start with `> `. The decks use them to point to the guide. | Small grey text with a bar on the left |

Inline: `**bold**`, `` `code` ``, `[text](https://example.org/)` and `<https://example.org/>`. A backslash before a mark makes it plain text.

### Ladder diagrams

The first line names the participants, from left to right, separated by commas. Every other line is one row.

| Row | Drawn as |
| --- | --- |
| `A -> B: label` | A request from A to B, a solid arrow with the label above it |
| `A --> B: label` | A response, a dashed arrow |
| `B <- A: label`, `B <-- A: label` | The same, written from right to left |
| `A -> B -> C: label` | One message that passes B: an arrow for each hop. The participants of one row are in order, left to right or right to left |
| `A <-> B: label` | A request and its answer, such as a Diameter pair: one arrow with a head at each end |
| `note A, C: text` | A box across the participants from A to C (`note A: text` for one) |
| `... // remark` | The remark goes to a column on the right, such as the numbers of the steps of the guide |

A label is plain text. A row with a label wider than the diagram, or a participant whose name is wider than its column, fails the check.

### Layouts

| Layout | Chosen by | What it is |
| --- | --- | --- |
| `title` | `#` on the first slide | The title of the deck, a short rule and the subtitle, beside a band of the accent colour. |
| `section` | `#` on any later slide | Opens a part of the deck, white on the accent colour. |
| `content` | `##`, the default | The title with a rule under it, and the blocks from top to bottom. Tables, code and ladder diagrams take the whole width. |
| `two-columns` | `[layout: two-columns]` | The same, with the blocks in two columns of equal width. |
| `summary` | `[layout: summary]` | The blocks on a tinted panel, for "What this deck covers". |

To keep existing HTML links when inserting slides, put `[page-id: 20]` before the heading (and before a layout hint) of the plain page formerly reached at `#20`. Use the same positive integer in both languages. Visible page numbers follow the reading order. Each address must be unique within the deck. A scene already has its own ID.

Every slide has the footer of the deck at the bottom left, and every slide but the first its number at the bottom right. A slide whose content is too tall gets a smaller text, down to 80%; below that the check fails.

### Scenes

A deck with scenes has `format: visual` in its front matter, and between the front matter and the title slide a block `ims-model`: the nodes and every event that a scene of the deck draws. A slide is a scene when its body starts with a block `ims-scene`. The blocks are YAML; every key is known, and a mistyped key fails the check with its line.

````markdown
---
title: A UE registers with the IMS
footer: ims-practice 4. Registration
lang: en
format: visual
---

```ims-model
nodes:
  - {id: icscf, label: I-CSCF, role: entry of the home network, at: [2, 0]}
  - {id: hss, label: HSS, role: subscriber data, at: [3, 0]}
  - {id: scscf, label: S-CSCF, role: authenticates and registers, at: [3, 1]}
events:
  - id: uar1
    msg: UAR
    from: icscf
    to: hss
    proto: Cx
    note: (1st)
    fields:
      - User-Authorization-Type: REGISTRATION (0)
  - id: uaa1
    msg: UAA
    from: hss
    to: icscf
    proto: Cx
    note: (1st)
    fields:
      - Experimental-Result: DIAMETER_FIRST_REGISTRATION (2001)
  - id: icscf-select
    do: chooses the S-CSCF
    at: icscf
```

---

# A UE registers with the IMS

---

## The I-CSCF asks the HSS with a UAR (3, 4)

```ims-scene
id: select
lead: The first UAA returns capabilities, not the name of an S-CSCF.
steps:
  - id: uar
    title: It asks the HSS (UAR)
    show: [uar1]
    text: Cx command 300.
  - id: uaa
    title: The HSS returns the capabilities needed (UAA)
    show: [uaa1]
    checkpoint: true
    text: No S-CSCF serves the user yet.
  - id: choose
    title: The I-CSCF chooses the S-CSCF
    show: [icscf-select]
    focus: [icscf]
    zoom: [icscf, hss, scscf]
    text: From its configured list.
```

| Look at | What to see |
| --- | --- |
| Result of the UAA | DIAMETER_FIRST_REGISTRATION (2001), inside Experimental-Result. |
````

The text below the scene block is the longer explanation of the scene: the blocks of any slide, which the HTML shows behind "Read more" and the pptx on a page of its own. It keeps what the learner needs beyond the steps: the tables of what to look at in the capture, the filters, the commands, the links to the guide and the clauses.

**The model.**

| Key | What it is |
| --- | --- |
| `nodes` | Each node has an `id`, a `label` (its name, the same in every language), a `role` (a few words, in the language of the deck, said under the name on a map and on the head of a lifeline) and `at: [column, row]`, its place on the grid of the map. A node keeps its place in every scene of the deck. A node may list `parts`, what it is made of inside, each `{id, label, at: [column, row]}` with its name in the language of the deck and its place on a small grid inside the node; an event names a part as `node.part`. |
| `groups` | A frame around nodes that belong together, such as two networks: `{id, label, nodes: [...]}`. |
| `events` | Each event has an `id` and is one of five kinds. `msg: NAME` with `from`, `to` and `proto` is one message over one hop: a request and its answer are two events, and so are the hops of one REGISTER. `do: TEXT` with `at` is what one node does with what it received. `rel: TEXT` with `from` and `to` is a relation that is not a signal, such as an import between packages; it is drawn dashed, with an arrowhead. A relation with `proto` is a reference point, such as `rel: Cx` with `proto: Diameter`: the interface between two nodes, drawn in the line of its protocol and without an arrowhead. `val: VALUE` with `at: node.part` is a value that a part holds, such as the nonce `N1`, drawn large in a chip of its own; its `note` names it, and a later value of the same `slot` of the part takes its place. `flow: TEXT` with `from: node.part` and `to: node.part` moves a value from one part of a node to another. A message or a relation may start or end at a part: it is drawn from or to that part while the node is open, and from or to the node otherwise. |
| `note` | A short qualifier under the name of the event, such as `(2nd)`. |
| `fields` | The headers, AVPs or values that a step can show, one `- name: value` each. A value is a line of inline Markdown; put it in quotes when it starts with a backtick. |

The name of a message is the name of the signal (`REGISTER`, `UAA`, `200 OK`) and is the same in both languages. The protocol of a message picks its line: SIP solid, Diameter (`Cx`, `Sh`, `Rx` and the others) dashed, DNS dotted, HTTP and media in colours of their own. The label of each line also names the protocol, so that neither the colour nor the dash is the only sign.

**The scene.**

| Key | What it is |
| --- | --- |
| `id` | The name of the scene in the address, `#select/uaa`. It is unique in the deck and the same in both languages. |
| `compact` | Set to `true` on a map to close gaps left by omitted rows and columns. The nodes keep their relative order and their positions stay fixed throughout the scene. |
| `view` | `map` (the default): the nodes on their grid, each message between its two nodes. `ladder`: a lifeline for each node and a row for each event, in the order in which the steps show them. |
| `nodes` | The nodes that the scene draws. A map draws every node of the model by default, a ladder those that its events touch. |
| `lead` | One line under the title: the answer to the question of the scene. |
| `basis` | What the diagram is drawn from: `repository` (the default; this implementation, as the guides describe it), `code` (the structure of this implementation's code: how its packages, types and interfaces relate), `standard` (a procedure of a specification) or `illustration` (an example made up to explain an idea). The diagram says it in a line under it, so that no drawing passes for a capture. |
| `steps` | The steps, in order. |

**A step.**

| Key | What it is |
| --- | --- |
| `id`, `title`, `text` | The name of the step in the address, its title (a name of what happens, not a number), and a line or two that say what the diagram now shows. |
| `show`, `hide`, `only` | The events that the step draws: those of the step before, minus `hide`, plus `show`. `only` starts over from its list. |
| `active` | The event that the step is about; it is drawn strongest. By default it is the last message or process that the step adds. `active: ''` makes none. |
| `trace` | Visible value event IDs to follow inside the open node. For example, `trace: [digest-nonce, stored-nonce]` marks both copies of N1 while the storage operation remains active. |
| `focus` | The nodes drawn strongest; by default the ends of the active event. The other nodes that no drawn event touches are drawn faint. |
| `zoom` | The nodes that the HTML closes in on, with the events between them. Without it the view frames the nodes that the step is about, and a step about every node shows the whole diagram. |
| `detail` | The events whose fields the step shows; by default the active event, if it has fields. Two events side by side, such as the first and the second UAA, compare them. |
| `checkpoint` | `true` keeps the state as a page of the pptx and of the reading view. The last step is always a checkpoint. |
| `whole` | `true` makes the step show the whole diagram: the shape and the order of a flow before the steps close in on part of it, or the return to the whole after them. A map shows all of itself, a ladder its rows from the first to those of the step. It goes with neither `zoom` nor `open`. Its labels may be small, and `?check` does not measure their size. |
| `open` | A node with parts that the step shows open: its parts in place of its box, the values they hold and the flows between them. A step that adds a value or a flow opens its node. What a node holds stays drawn while it is closed, so a later step that opens it again shows the same values. Without `zoom`, the view frames the inside and the labels of the messages that run to or from it. |

The parser turns each step into its complete state, so a step means the same whether the learner steps to it or opens it from its address. A scene in one language has the same ids, nodes, events and states as in the other; only the words differ.

How to choose and split the scenes:

- Give each scene one question that the learner can answer from the diagram, and put the answer in `lead`. Let each step add one thing to understand: a hop, a decision, a value that changes.
- A map shows where a signal goes and who decides; a ladder shows who talks to whom, and in which order. A relation shows what depends on what, such as packages; it is not a signal, and a scene does not mix it with messages.
- A step about what a node decides is a `do` event at that node, with its inputs and its result as fields. A step about what a node holds or computes, and where the value goes next, opens the node: the message that brings the value in ends at the part that takes it, the value appears there, a flow moves it to the part that keeps or uses it, and the next message leaves from the part that built it. Close the node again and come back to the whole map once the result has moved on, so that the learner sees where it happened.
- Where many events gather on a map, start a step with `only` to clear what the learner no longer needs.
- Mark a checkpoint where a still page can explain what happened since the one before. A checkpoint whose text and fields do not fit on a page fails the check: mark an earlier step as a checkpoint.
- Keep everything of the old slide that the steps do not say, in the longer explanation or in the text of the Book. For anything moved to another file, write where it went in the table of the migration. Nothing that a reader needs is left out, and nothing goes into speaker notes.

### Add a deck

1. Write the deck in both languages in the same commit: `decks/ja/NN-name.md` and `decks/en/NN-name.md`, with the same slides and the same layouts in the same order, and the same model and scenes. Copy the front matter of an existing deck and change `title` and `footer`.
2. Link to the guides with paths relative to the deck, such as `../../../docs/guide/en/call.md#3-the-s-cscf-turns-the-number-into-a-sip-uri`. Do not copy a ladder diagram of a guide in full; a smaller one is fine when the slide says where the full one is.
3. Cite only the clause numbers that the guide already gives for the step, with the edition the guide names. Telephone numbers are the fictional ones of the guides (+1 202 555 01xx).
4. A code excerpt is a few lines copied exactly from the repository, with a link to its file right above the block. The check fails when the file no longer has those lines in that order, so a change of the code shows which slide to change with it.
5. Run `go run ./cmd/slides build`, `node check-html.js` and `python3 scripts/check_links.py`. Open the HTML and step through every scene, forward and back, on a wide and on a narrow window; open the pptx and read each page of a checkpoint as a learner who has not seen the steps would.

### Change the look, or add a layout

The fonts, type sizes and page dimensions are shared by every theme. [Layout settings](internal/layout/theme.go)

The default `editorial` palette has warm paper and a clay accent. `forest` pairs pale green with pine ink. `graphite` uses a charcoal background and light signals. To render the same source with another palette, run these commands in `slides/`.

```sh
go run ./cmd/slides -theme forest -out dist/forest build
go run ./cmd/slides -theme forest figures
```

The first command writes HTML and editable PowerPoint files to `dist/forest/{ja,en}/`. The second writes the Book’s generated SVGs to `dist/book/forest/{ja,en}/figures/`. Running `figures` with the default theme updates the Book’s checked-in figures.

To add a palette, copy [editorial.json](internal/layout/themes/editorial.json) to another JSON file in the same directory. Its filename without the extension becomes the value of `-theme`. Choose `light` or `dark` for the browser controls under `scheme`. In `primitive`, name each pigment and give six hexadecimal digits for red, green and blue. In `semantic`, assign a pigment to each role. For example, the Editorial theme binds `sip` to `ultramarine`. Keep the role names so HTML arrows, editable lines in PowerPoint and Book legends follow the same choice. Components use the shared [token bindings](internal/layout/colors.go). Scene sources and motion use event IDs.

Run `go test -timeout 500s ./internal/layout -run TestThemeContrast`. Build the new palette and open the same scene at a wide and a narrow width. Check the active and earlier messages, their labels, and the legend.

A new layout takes four places:

1. its name in `Layouts` in [internal/deck/deck.go](internal/deck/deck.go);
2. its boxes in `Slide` in [internal/layout/layout.go](internal/layout/layout.go), with a test in `layout_test.go`;
3. the slide layout of the pptx that it uses, in `layoutOf` in [internal/pptx/slide.go](internal/pptx/slide.go) (the title, section and other slides each have one);
4. a row in the table of layouts above, in both languages.

The HTML needs no change: it draws whatever boxes the layout places.

The diagrams of the scenes are placed in [internal/layout/diagram.go](internal/layout/diagram.go), drawn on the pages of the pptx in [internal/layout/scene.go](internal/layout/scene.go), and drawn on the stage in [internal/html/svg.go](internal/html/svg.go), with the look of the stage in [internal/html/style.go](internal/html/style.go) and its steps in [internal/html/script.go](internal/html/script.go).

[internal/layout/interior.go](internal/layout/interior.go) places the inside of a node. On a map the frame covers the box of its node and keeps the nodes that its steps send to or take from in sight; where they sit too near on both sides, the frame opens beside the node, above or below it, tied to it by a dashed line. A node that a frame covers in part is left out while it is open. On a ladder the frame hangs under the last row that the step draws, in the room of the rows to come.
