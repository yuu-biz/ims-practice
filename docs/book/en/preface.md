# How to read this book

You dial a number on a smartphone, the other phone rings, and when it is answered you hear a voice. This book explains what happens inside the network in between, centred on IMS (IP Multimedia Subsystem), the system that mobile networks use for calls. Its material is this repository, a learning implementation of 3GPP IMS.

You need not run anything or write any code to read it. When a chapter asks a question, it answers it within the chapter. The code and the tests are what the author checked the explanation against, and the text points to them for those who want to read them.

## Who this book is for

It is for people who have made phone calls but do not know mobile networks, core networks or IMS. Words such as IP address, request and response are explained briefly where they are needed. People who work in telecommunications but do not know IMS can read it too. The abbreviations are in the [glossary](../../glossary.md).

## Four parts

The right-hand column uses terms that the chapters of each part explain for the first time, such as packet core, reference point, header and capture. You need not know them yet. After finishing a part, come back to the table to check what you can now explain.

| Part | The question it answers | What you can explain after reading it |
| --- | --- | --- |
| Introduction | In one call, what goes where, and who does what | The paths of signalling and voice, circuits and packets, how radio access, the packet core and IMS share the work, how to read the standards, connecting versus registering, a first registration, one call |
| Following the flows in this implementation | Which nodes, headers and code of this configuration carry the flows of the introduction | The nodes and reference points of this configuration, how to read a capture, the headers of registration and calls, supplementary services, mobile access and the borders between networks |
| Intermediate | When a condition changes, which decision, state and message change | Which function decides which condition of the specification, which state it changes, and what the response is |
| Advanced | Where, within the specifications, does design choose | What the standards settle and what implementations and operators choose; the properties to keep, the methods to choose from, this implementation's choice and its limits |

The introduction is written to be read in order. No chapter uses a word that only a later chapter explains. Readers who already know circuits, packets and the standards may skip [Circuit switching and packet switching](circuits-and-packets.md) and [Who makes the standards](standards.md) and still read what follows; where a later chapter uses a word from them, its link leads back. The intermediate and advanced chapters name the chapters they build on at their start. The [contents](README.md) list the chapters of each part.

## Standard, implementation and example are kept apart

The text keeps these four apart:

- What the standards require. The document, its version and the clause come with it.
- What this implementation chose.
- What this implementation simplified. The same is in the "What is simplified" tables of the guides and in the `SIMPLIFIED:` comments of the code.
- Examples made up for the explanation. Shortened values are said to be shortened.

The introduction also covers parts that this implementation does not have, such as the radio access that reaches the phone over the air and the packet core behind it. The implementation leaves them out to look at IMS, but a picture of the whole call needs them, so they are explained as the standards describe them.

## How to read the figures

There are two kinds of figure:

- Figures drawn for a chapter. They compare ideas or moments, such as the jobs of a call, circuits and packets, the layers of the network, or the state before and after a registration.
- Figures drawn from a step of a scene of the repository's slides ([slides/](../../../slides/README.md)). They show the nodes and signals of this configuration under the same names as the slides. In the HTML of the slides, the same scene can be stepped through.

In figures drawn from the slides, the kind of line is the protocol: SIP is solid, Diameter dashed, DNS dotted, and HTTP and media have colours of their own. A box inside a node is a decision or step that the node takes. The table below a figure has the headers, AVPs and values of that step. An AVP is an item of a Diameter message that pairs a name with a value (RFC 6733 4).

The last line of every figure says what it was drawn from.

| Basis line | Meaning |
| --- | --- |
| A schematic of what this implementation does, drawn from the guide | What this implementation does, in the order and with the values checked in the guide and the code |
| The structure of this implementation's code: how its packages, types and interfaces relate | How the code of this implementation is put together; not an order of signals but the relations of packages, types and interfaces |
| A schematic of the procedure of the specification, a schematic of the architecture of the specification | A procedure or architecture that the specifications define; not limited to this implementation |
| An example made up to explain the idea | An example made up for the explanation; the values are shortened and are not those of this configuration |

Every figure is a schematic, not a capture.

## Excerpts of code

A code block right below a paragraph that is nothing but a link to a file copies consecutive lines of that file as they are. The slide generator checks that the excerpt is in the file as it is now. The text around an excerpt says what goes in, which condition is looked at, what changes and what happens next, so the story can be followed with the code skipped. The Go in the excerpts is explained in the appendix [Go for reading the code](go-reading.md).

## The example configuration

The examples of this implementation are from `deploy/compose` unless a chapter says otherwise. One node of each role sits on one Docker network. So that a capture can be read, the signalling is not encrypted by default. The ports are the standard ones, such as 5060 for SIP and 3868 for Diameter.

The list below uses terms that the introduction explains in turn, such as EPC, attach, IMS AKA, SIP Digest and the P-CSCF. You need not remember them now. Skip the list on a first reading and come back to it after the introduction, as a summary of the configuration.

- **The softphone UE.** It has no SIM, knows the P-CSCF, the entrance to IMS, from its configuration, and registers with SIP Digest, which authenticates with a password. This leaves out the procedures for connecting to the network to look at IMS alone.
- **The VoLTE UE.** Like a mobile phone, it first connects to the network (it attaches to the EPC) and registers with IMS AKA, the authentication that uses the keys of its USIM. The EPC is the 4G core network that handles the connection of the phone. In this implementation it is a stub that does only the minimum.
- **Values.** The phone numbers are fictitious, +1 202 555 01xx; the subscriber identities and keys are test values; the domain is `ims.mnc001.mcc001.3gppnetwork.org`.

## Versions of the specifications

A clause number in a chapter belongs to the version that the chapter names. The introduction was checked against the text of Release 18 versions (TS 23.002 V18.0.0, TS 23.228 V18.12.0, TS 23.401 V18.8.0, TS 23.501 V18.12.0, TS 33.203 V18.1.0, TS 24.229 V18.11.0), of GSMA IR.92 v24.0 and of the RFCs it names. An intermediate chapter uses the version of the guide it points to, and was checked against that text. Another version may number its clauses differently. How to find the documents and read their numbers is in [Who makes the standards](standards.md).

The first chapter starts with the four jobs of a phone call. [What happens when you make a call](phone-call.md)
