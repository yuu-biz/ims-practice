# Reading IMS through an implementation

[日本語](../ja/README.md)

You dial a number on a smartphone, the other phone rings, and a voice comes through. This book explains what happens inside a mobile network in between, centred on IMS, the system for calls. Its material is this repository, a learning implementation of 3GPP IMS. It is written to be read: there is nothing to run and no question to answer.

If this is your first time, read the introduction in order, starting with [How to read this book](preface.md). It starts from making a call and goes as far as a first registration and one call, using only words that earlier chapters explained.

## Introduction (from making a call to the first call)

1. [How to read this book](preface.md)
2. [What happens when you make a call](phone-call.md)
3. [What voice becomes inside the network](voice-as-data.md)
4. [Circuit switching and packet switching](circuits-and-packets.md)
5. [The path from a phone to the other end](network-layers.md)
6. [Who makes the standards](standards.md)
7. [Connecting and registering](connect-then-register.md)
8. [The first registration](first-registration.md)
9. [One call](first-call.md)

## Following the flows in this implementation

The registration and the call of the introduction, followed again through the nodes, headers, captures and code of this repository's configuration.

- [What IMS does](overview.md)
- [Watching the signalling](observing.md)
- [Three things that registration settles](registration.md)
- [From a number to the other phone](call.md)
- [What application servers add](services.md)
- [Mobile access and other operators' networks](access-and-borders.md)

## Intermediate (conditions of the specifications and the code)

When a condition changes, which decision, state and message change: followed through the clauses of the specifications, the code that decides, and the tests that check it. Each chapter names at its start the chapters it builds on.

- Registration
  - [Why a UE sends REGISTER twice](registration-two-registers.md)
  - [Which request follows Path and which follows Service-Route](registration-routes.md)
  - [Why a late deregistration does not remove a newer registration](registration-stale-deregistration.md)
  - [Refresh, deregistration, subscription and removal by the network](registration-lifecycle.md)
- [Transactions, dialogs and media negotiation in a call](call-signaling.md)
- [iFC and the supplementary services of the MMTel AS](mmtel.md)
- [Delivering SMS and reporting on it](sms.md)
- [Announcements, ringback tones and conferences of the MRF](mrf.md)
- [Registration and calls over VoLTE](volte.md)
- [Interconnection between networks](interconnect.md)

## Advanced (design decisions within the specifications)

What the standards settle is kept apart from what implementations and operators choose; the ways to choose from are compared, and this implementation's choice and its limits are explained. Each chapter names the intermediate chapters it builds on.

- [Registration order and expiry](design-registration-order.md)
- [What several nodes and failures hand over](design-shared-state.md)
- [When an application server is not available](design-as-unavailable.md)
- [Retransmitted and duplicated SMS](design-sms-duplicates.md)
- [When a media renegotiation fails](design-media-rollback.md)
- [Taking a node out for maintenance, and losing it](design-maintenance.md)

## Appendices

- [Go for reading the code](go-reading.md)
- [Running it yourself](reproduce.md)

## Slides and guides

Slides that show the same questions in figures and steps are in [slides/](../../../slides/README.md). The steps to run the configuration, and the lists of headers to look at in captures, are in the guides [docs/guide/en/](../../guide/en/README.md).
