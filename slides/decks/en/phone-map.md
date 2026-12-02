---
title: The map of a phone call
footer: ims-practice The map of a phone call
lang: en
format: visual
---

```ims-model
nodes:
  # The paths of signalling and voice (the general shape of a phone network)
  - {id: caller, label: UE 1, role: the calling phone, at: [0, 6]}
  - {id: control, label: IMS, role: call control, at: [1, 4]}
  - {id: callee, label: UE 2, role: the called phone, at: [2, 6]}
  # The three layers from a phone to the other end
  - {id: ue, label: UE 1, role: the calling phone, at: [0, 1]}
  - {id: enb, label: eNodeB, role: base station, at: [1, 1]}
  - {id: sgw, label: S-GW, role: carries packets, at: [2, 1]}
  - {id: mme, label: MME, role: controls attachment, at: [2, 0]}
  - {id: pgw, label: PDN GW, role: exit of the core, at: [3, 1]}
  - {id: pcscf, label: P-CSCF, role: entry to IMS, at: [3, 2]}
  - {id: scscf, label: S-CSCF, role: serves the user, at: [4, 2]}
  - {id: peer, label: IMS, role: the callee's network, at: [4, 1]}
  - {id: peer-ue, label: UE 2, role: the called phone, at: [4, 0]}
groups:
  - {id: radio, label: Radio access (none here), nodes: [enb]}
  - {id: core, label: Packet core (a stub here), nodes: [mme, sgw, pgw]}
  - {id: ims, label: IMS (this implementation runs it), nodes: [pcscf, scscf]}
  - {id: far, label: Called side, nodes: [peer, peer-ue]}
events:
  # The paths of signalling and voice
  - id: call-invite-1
    msg: INVITE
    from: caller
    to: control
    proto: SIP
    note: (I want to talk to this number)
    fields:
      - to: the callee's phone number
      - address for the voice: where UE 1 takes voice
  - id: call-find
    do: finds the callee
    at: control
    fields:
      - what it looks up: the phone number in the request
      - what it learns: where to deliver to the phone of that number now
  - id: call-invite-2
    msg: INVITE
    from: control
    to: callee
    proto: SIP
    note: (I want to talk to this number)
  - id: call-180-1
    msg: "180"
    from: callee
    to: control
    proto: SIP
    note: (ringing)
  - id: call-180-2
    msg: "180"
    from: control
    to: caller
    proto: SIP
    note: (ringing)
    fields:
      - meaning: the called phone is ringing
      - voice: none flows yet
  - id: call-200-1
    msg: 200 OK
    from: callee
    to: control
    proto: SIP
    note: (answered)
  - id: call-200-2
    msg: 200 OK
    from: control
    to: caller
    proto: SIP
    note: (answered)
    fields:
      - meaning: the callee answered
      - address for the voice: where UE 2 takes voice
  - id: call-voice-1
    msg: RTP
    from: caller
    to: callee
    proto: RTP
    note: (voice)
    fields:
      - sent to: the address of UE 2 that the 200 OK carried
      - goes through: not the call control
  - id: call-voice-2
    msg: RTP
    from: callee
    to: caller
    proto: RTP
    note: (voice)
    fields:
      - sent to: the address of UE 1 that the INVITE carried
  # Signalling over the three layers
  - id: sig-ue-enb
    msg: INVITE
    from: ue
    to: enb
    proto: SIP
    note: (radio)
  - id: sig-enb-sgw
    msg: INVITE
    from: enb
    to: sgw
    proto: SIP
    note: (default bearer)
  - id: sig-sgw-pgw
    msg: INVITE
    from: sgw
    to: pgw
    proto: SIP
    note: (default bearer)
    fields:
      - carried on: the default bearer of the connection for IMS
      - to the packet core: user packets like any other
      - MME: not on the way. The MME controls the connection itself
  - id: sig-pgw-pcscf
    msg: INVITE
    from: pgw
    to: pcscf
    proto: SIP
    fields:
      - to: the address of the P-CSCF, which the phone got when it attached
      - P-CSCF: the first point of contact of IMS, as the phone sees it
  - id: sig-pcscf-scscf
    msg: INVITE
    from: pcscf
    to: scscf
    proto: SIP
  - id: sig-scscf-peer
    msg: INVITE
    from: scscf
    to: peer
    proto: SIP
    fields:
      - S-CSCF: serves the user and controls the signalling of calls
      - next: the IMS of the callee's network
  - id: sig-peer-ue
    msg: INVITE
    from: peer
    to: peer-ue
    proto: SIP
  - id: pgw-dedicated
    do: sets up a dedicated bearer
    at: pgw
    fields:
      - what starts it: the flow of voice that the P-CSCF read from the call's signalling, passed on through the policy function (PCRF)
      - treatment: packets of voice go ahead of others
      - default bearer: stays. The signalling goes on it
  # Voice over the three layers
  - id: rtp-ue-enb
    msg: RTP
    from: ue
    to: enb
    proto: RTP
    note: (radio)
  - id: rtp-enb-sgw
    msg: RTP
    from: enb
    to: sgw
    proto: RTP
    note: (dedicated bearer)
  - id: rtp-sgw-pgw
    msg: RTP
    from: sgw
    to: pgw
    proto: RTP
    note: (dedicated bearer)
    fields:
      - carried on: the dedicated bearer set up for the call
      - path: the same base station, S-GW and PDN GW as the signalling
  - id: pgw-forward
    do: forwards by destination
    at: pgw
    fields:
      - signalling: to the P-CSCF
      - voice: to the address of the other end that the signalling settled
  - id: rtp-pgw-peer
    msg: RTP
    from: pgw
    to: peer-ue
    proto: RTP
    fields:
      - to: the address of the other end that the signalling settled
      - goes through: no CSCF
```

---

# The map of a phone call

The paths of signalling and voice, and the three layers from a phone to the other end

---

[layout: summary]

## What this deck covers

- Where the signalling and the voice each go between pressing the number and hearing the voice, and how the signalling carries the address for the voice.
- The three layers from a phone to the other end, radio access, packet core and IMS, and what each does.
- How far the signalling and the voice share a path, and where they part. How a default bearer differs from a dedicated bearer.
- What this implementation runs.

> Book: [What happens when you make a call](../../../docs/book/en/phone-call.md), [The path from a phone to the other end](../../../docs/book/en/network-layers.md)
> The nodes and reference points of this implementation's configuration are in deck 2, the map of the network. The abbreviations are in the [glossary](../../../docs/glossary.md).

---

## From pressing the number to the voice

```ims-scene
id: signal-voice
nodes: [caller, control, callee]
basis: illustration
lead: The signalling goes through call control; the voice flows between the phones on a path of its own. What carries the address for the voice is the signalling.
steps:
  - id: question
    title: What happens in the network when you press the number
    whole: true
    focus: [caller, control, callee]
    checkpoint: true
    text: |
      The calling UE 1, the called UE 2, and the equipment in the network that controls the call between them. UE is the word of the 3GPP standards for a phone.
      A call is the unit of one conversation, from dialling to hanging up.
  - id: invite
    title: The caller's INVITE reaches call control
    zoom: [caller, control, callee]
    show: [call-invite-1]
    text: |
      INVITE is the signal that says "I want to talk to this number".
      It also holds the address where UE 1 takes voice.
  - id: find
    title: Call control finds the callee
    zoom: [caller, control, callee]
    show: [call-find]
    focus: [control]
    text: A phone number does not say where the callee is. The network looks up the place to deliver to that it recorded at registration.
  - id: deliver
    title: The INVITE reaches the called phone
    zoom: [caller, control, callee]
    show: [call-invite-2]
    checkpoint: true
    text: So far only signalling has moved. There is no path for the voice yet.
  - id: ringing
    title: A 180 goes back the same way
    zoom: [caller, control, callee]
    hide: [call-find]
    show: [call-180-1, call-180-2]
    active: call-180-2
    text: |
      The 180 is a response to the INVITE; it says that the called phone is ringing.
      A response retraces the path that its request came by.
  - id: answer
    title: The 200 OK carries the address for UE 2's voice
    zoom: [caller, control, callee]
    hide: [call-180-1, call-180-2]
    show: [call-200-1, call-200-2]
    active: call-200-2
    checkpoint: true
    text: |
      When the callee answers, a 200 OK comes back.
      Now each phone knows the address where the other takes voice.
  - id: voice
    title: The voice flows between the phones, not through call control
    show: [call-voice-1, call-voice-2]
    active: call-voice-1
    focus: [caller, callee]
    whole: true
    checkpoint: true
    text: |
      The voice keeps flowing both ways at once, to the addresses that the signalling gave.
      If a few packets of voice are lost, the call goes on as far as the signalling is concerned.
```

The figure is an example made up to explain the idea; the names of its nodes are not those of this implementation's configuration.

| | Signalling | Voice |
| --- | --- | --- |
| Amount and timing | A few short messages at the start and the end of the call | Several dozen small pieces a second in each direction, for as long as the call lasts |
| What matters | Arriving surely and in order | Arriving without delay; losing a little is better than waiting |
| Who deals with it | The equipment in the network that controls calls | The two phones that talk; the network only carries it |

- When SIP really sets up a call, the caller sends an ACK after the 200 OK, and a BYE ends the call. The figure leaves those two out to show how the paths of signalling and voice differ.
- IMS carries signalling in SIP and voice in RTP (TS 23.228 V18.12.0 4.0).

> Book: [What happens when you make a call](../../../docs/book/en/phone-call.md), [One call](../../../docs/book/en/first-call.md)

---

## Where the signalling and the voice go, and where they part

```ims-scene
id: layers
nodes: [ue, enb, sgw, mme, pgw, pcscf, scscf, peer, peer-ue]
basis: standard
lead: Inside the packet core, signalling and voice are both user packets, on bearers of different quality. They part where they leave the PDN GW, and the voice goes through no CSCF.
steps:
  - id: layers
    title: From a phone to the other end through three layers
    whole: true
    focus: [ue, enb, sgw, mme, pgw, pcscf, scscf, peer, peer-ue]
    checkpoint: true
    text: |
      There are three layers, radio access, packet core and IMS, and beyond them the callee's network and phone.
      In the packet core, the MME controls the connection, and the S-GW and the PDN GW carry the user's packets.
  - id: default
    title: The signalling crosses the packet core on the default bearer
    show: [sig-ue-enb, sig-enb-sgw, sig-sgw-pgw]
    active: sig-sgw-pgw
    zoom: [enb, sgw, pgw]
    text: |
      A bearer is the unit at which the packet core controls quality (TS 23.401 V18.8.0 4.7.2.1).
      The default bearer is set up when the phone attaches to the network, and IMS signalling goes on it.
  - id: pcscf
    title: The signalling enters IMS at the P-CSCF
    show: [sig-pgw-pcscf]
    checkpoint: true
    text: |
      The PDN GW is the exit of the packet core as the phone sees it.
      The P-CSCF is the first point of contact of IMS, as the phone sees it (TS 23.228 V18.12.0 4.6.1).
  - id: ims
    title: The signalling goes through the S-CSCF to the called phone
    show: [sig-pcscf-scscf, sig-scscf-peer, sig-peer-ue]
    active: sig-scscf-peer
    checkpoint: true
    text: |
      The S-CSCF serves the user and controls the signalling of calls (TS 23.228 V18.12.0 4.6.3).
      Beyond it is the IMS of the callee's network, which delivers to the called phone.
  - id: dedicated
    title: When a call starts, a dedicated bearer for the voice is set up
    show: [pgw-dedicated]
    focus: [pgw]
    zoom: [sgw, pgw, pcscf]
    text: |
      What asks for the dedicated bearer is IMS. The P-CSCF reads from the call's signalling what flow of voice is needed and tells the policy function.
      IMS knows what is carried; the packet core decides how it is carried.
  - id: voice
    title: Up to the PDN GW, the voice takes the same path
    show: [rtp-ue-enb, rtp-enb-sgw, rtp-sgw-pgw]
    active: rtp-sgw-pgw
    zoom: [enb, sgw, pgw]
    checkpoint: true
    text: |
      Packets of voice go on the dedicated bearer, ahead of others, so that the network keeps delay, jitter and loss small.
      They pass the same base station, S-GW and PDN GW as the signalling.
  - id: split
    title: Signalling and voice part where they leave the PDN GW
    show: [pgw-forward]
    focus: [pgw]
    zoom: [pgw, pcscf, peer, peer-ue]
    text: The PDN GW forwards packets by their destination IP address. The signalling goes to the P-CSCF, the voice to the address of the other end that the signalling settled.
  - id: voice-out
    title: The voice goes to the called phone through no CSCF
    show: [rtp-pgw-peer]
    focus: [pgw, peer-ue]
    zoom: [pgw, pcscf, scscf, peer, peer-ue]
    checkpoint: true
    text: |
      The CSCFs control signalling; they do not carry packets of voice.
      Some networks put equipment on the way that relays the voice; even then the voice goes through no CSCF.
  - id: range
    title: This implementation runs the IMS part
    whole: true
    active: ''
    detail: []
    checkpoint: true
    text: |
      As the names of the bands say, the IMS nodes of this implementation really exchange SIP and Diameter.
      The packet core is one stub that only keeps bearers as state, and there is no radio access.
```

The figure is a schematic of the architecture in the specifications, drawn with the names of the 4G (LTE) equipment. The packet core and the radio access of the called network are left out.

| Layer | Equipment in 4G (LTE) | Equipment in 5G | What it does |
| --- | --- | --- | --- |
| Radio access | eNodeB | gNB | Passes packets to and from the phone over the air |
| Packet core | MME, S-GW, PDN GW | AMF, SMF, UPF | Connects the phone to the network, gives it an IP address, and carries packets with their quality told apart |
| IMS | P-CSCF, I-CSCF, S-CSCF, HSS | The same | Checks who the user is, finds the callee, controls the call |

- The caller's signalling goes from the P-CSCF to the caller's own S-CSCF by the Service-Route received at registration, so it does not pass an I-CSCF. The I-CSCF and the HSS are used when the callee's network looks for the S-CSCF that serves the callee.
- The packet core of this implementation is a stub of the EPC that plays the MME, S-GW, PDN GW and PCRF in one. The phone attaches over an HTTP API and receives its IP address and the address of the P-CSCF. The packets themselves do not go through any bearer; they flow directly over the Docker network.

> Book: [The path from a phone to the other end](../../../docs/book/en/network-layers.md), [Connecting and registering](../../../docs/book/en/connect-then-register.md)
> Guide: [The VoLTE call flow](../../../docs/guide/en/volte.md)
