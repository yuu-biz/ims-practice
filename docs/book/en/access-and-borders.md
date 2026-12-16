# Mobile access and other operators' networks

When a mobile phone uses the IMS, registration and calls keep their shape. The phone registers with two REGISTERs and calls with an INVITE. What changes is what comes before them and lies beneath them. The phone first connects to a mobile access network, which gives it the address of the P-CSCF. In place of a password, the phone and the network prove themselves to each other with the keys of the SIM, and the phone and the P-CSCF agree on a protected path. For the voice of a call the network sets up a transmission path of its own (a bearer), and the other phone does not ring until it is there.

When the other party is a user of another operator, the signalling and the voice go through the border between two networks. The IBCF and the TrGW at the border follow the agreement between the operators: they narrow what may cross, and hide how the home network is built.

This chapter looks at what a mobile access adds, as a whole, with the nodes and the signals of this setup. The order of connecting and registering, the mutual authentication of IMS AKA, and the idea of a bearer were explained in the introduction, in [Connecting and registering](connect-then-register.md), [The first registration](first-registration.md) and [The path from a phone to the other end](network-layers.md). Which condition changes which decision, and the code that decides, are followed in [Registration and calls over VoLTE](volte.md). Of what another operator's network adds, the last section shows only the overall shape; the responsibilities and the decisions of the border are followed in [Interconnection between networks](interconnect.md).

## What a mobile access adds

The phone of the earlier chapters was a softphone with no SIM card. It was given the address of the P-CSCF in its configuration, authenticated with SIP Digest and a password, and spoke G.711 (PCMU). A VoLTE phone (GSMA IR.92) differs in these points.

| | Softphone (SIP Digest, PCMU) | VoLTE phone |
| --- | --- | --- |
| Access network | None; the P-CSCF is configured | Attaches to the EPC; the network names the P-CSCF |
| Authentication | SIP Digest and a password | IMS AKA, and a security agreement with the P-CSCF; no password |
| Resources | There from the start; the preconditions are met with the INVITE and the 183 | The P-CSCF gets the PCRF's authorisation over Rx, and the network sets up a voice bearer for each phone |
| Ringing | Right after the 183 | Once the bearers of both sides are there |
| Voice | PCMU over RTP | AMR-WB, RTCP and telephone-event |
| Release | Only by a phone's BYE | The P-CSCF ends the call when the network loses the bearer |
| Identities | Configured; the one registered is the one used | Made from the IMSI; the network bars the one used to register |

If everything stayed in the left column, the callee could ring before the voice had a transmission path, and a user who answered would hear nothing. Much of the right column is there to prevent that.

![The map of the nodes of the VoLTE setup: VoLTE adds the two VoLTE phones and the EPC stub with the PCRF, and from the P-CSCF on are the I-CSCF, S-CSCF, HSS and MMTel AS as before](figures/09-volte.nodes.added.svg)

In this setup the EPC stub (role `epc`) stands for the access network. In a real network the PDN GW and the PCRF are separate nodes with Gx between them; the stub serves both in one node. There is no radio, and no encoding of NAS, the control signalling between the phone and the packet core. The messages and their fields are named as in the specifications, and go between the phone and the stub as JSON over HTTP. A softphone works as before: the PCRF does not know a phone that does not come through the stub, and the P-CSCF serves it without policy control.

### The attach gives the address of the P-CSCF

A VoLTE phone attaches to the access network before it registers. The network gives it its IP address, a default bearer that carries SIP, and the address of the P-CSCF. The address of the P-CSCF is in the protocol configuration options (PCO) of the answer to the attach. The phone sends its first REGISTER to the standard port 5060 of that address. The type of the message that the stub returns is in [How steps 3 and 4 look in this implementation](connect-then-register.md#how-steps-3-and-4-look-in-this-implementation).

### The keys of the USIM in place of a password

Registration has the same shape as for a softphone: two REGISTERs. What differs is the challenge and the authentication response. The HSS of the network computes an authentication vector, good for one use, from the same keys as the USIM. Before it returns its authentication response, the phone checks, with a value in the challenge, that the network knows the same keys. With the softphone's SIP Digest, this implementation's UE also checks the network, by the `rspauth` of the 200 OK; with IMS AKA the network is checked at the time of the challenge, and the same computation yields the keys of the protection with the P-CSCF. This scheme is called IMS AKA. When each direction of the authentication happens, and what it compares, is explained in [The network and the phone check each other](first-registration.md#the-network-and-the-phone-check-each-other).

### Security associations with the P-CSCF

Between the first REGISTER and the 401, the phone and the P-CSCF agree on security associations (sec-agree). From the second REGISTER on, the protected ports of the phone and of the P-CSCF are used. Each end has a protected server port, on which it receives, and a protected client port, from which it sends. In the standard, the phone sends the second REGISTER from its protected client port to the protected server port of the P-CSCF (TS 33.203 7.1).

![In the default setup, the second REGISTER goes from port 5062, the phone's protected server port, to port 5064, the protected server port of the P-CSCF](figures/09-volte.answer.respond.svg)

The standard protects this path with IPsec ESP. By default this setup agrees on the associations and uses the protected ports, but puts no ESP on them, so that the SIP of a VoLTE phone reads in the captures too. IMS AKA without protection is not in the standard; it is a simplification of this implementation. A phone without ESP only agrees on its protected client port and never opens it, and sends from its protected server port 5062, as in the figure. Another setup (`deploy/esp`) puts ESP with null encryption on them, which protects the integrity and leaves the content readable. There the phone sends from its protected client port 5063, as the standard has it. With `deploy/esp/encryption.yaml` on top of it, the P-CSCF's policy adds AES-CBC encryption, and reading the captures then takes the keys that the P-CSCF writes out.

### The voice bearer and Rx

In a call, the P-CSCF works out from the SDP offer and answer between which addresses how much bandwidth is needed, and asks the PCRF for it over Rx. One end of a voice flow is in the SDP that the phone sent, and the other in the SDP that the phone received, so both ends are known only once the two are there. The P-CSCF is the application function (AF) of policy and charging control; the PCRF decides what the access network carries. Once the PCRF authorises it, the access network sets up a dedicated voice bearer for each phone. The division of work, in which the IMS knows what to carry and the packet core how to carry it, is explained in [A bearer is a path of a given quality](network-layers.md#a-bearer-is-a-path-of-a-given-quality).

![On the callee's side the AAR gets its AAA and then the stub sets up the callee's voice bearer; next, on the caller's side, the AAR gets its AAA and the stub sets up the caller's bearer. The P-CSCF passes the 183 on to the caller once the caller's AAA is back, without waiting for the bearer](figures/09-volte.media.forward.svg)

The called phone does not start ringing until the bearers of both phones are there. This mechanism is called preconditions. The caller tells with an UPDATE that its bearer is there. Calls between softphones use the same mechanism. A softphone has its voice resources from the start, so the preconditions are met with the INVITE and the 183, and the caller sends no UPDATE.

### The network side may end a call

A softphone's call ended only with a BYE of a phone. In VoLTE, when the network loses the voice bearer, as when the radio is lost, the PCRF tells the P-CSCF, and the P-CSCF ends the call from the network side with BYEs.

## What another operator's network adds

Say the other party is a user of another operator. The two networks meet only at the nodes of their borders.

![The map of the nodes of networks A and B: only the IBCFs, TrGWs and DEAs of the two networks are on the link between them](figures/10-interconnect.networks.border.svg)

The IBCF takes care of the SIP, the TrGW of the media, and the Diameter Edge Agent (DEA) of the Diameter of the short messages between the networks. Once a number turns out to belong to the other network, the S-CSCF sends the request to the IBCF of its own network. The IBCF builds the request that arrives again as a request of its own to the other network, applies the agreement between the operators, and puts the media through the TrGW of its network. So what the other network sees is the numbers and the domain of the users, and the outer names and addresses of the border nodes. When the agreements do not match, an IBCF refuses with a response, and a sender with no agreement gets no answer at all. The responsibilities of each border node, and what it refuses under which condition, are followed from the responsibilities of the border on in [Interconnection between networks](interconnect.md#what-the-border-is-responsible-for).

## About the parts of a 5GC

The repository also has a stub of a 5GC access network (`internal/fivegc`) and the parts with which the P-CSCF would talk to the PCF, which handles policy control in a 5GC as the PCRF does in 4G, over the reference point between them, N5 (`internal/n5`). These are parts, and no node runs them. The mobile access in this book is the EPC; calls over a 5GC (VoNR) are not its subject.

The P-CSCF keeps its policy control behind a boundary called `PolicyControl`, and the phone keeps its access network behind a boundary called `AccessNetwork`. Rx and the EPC stub are one implementation behind each. A QoS class is named by a number, called the 5QI in 5GC and the QCI in EPS. In 5GC too, SIP signalling uses a QoS flow of 5QI 5 and voice one of 5QI 1, the same idea as QCI 5 and QCI 1 in EPS.

## What the tests check

The explanation in this chapter was checked against the following tests. Each test was run and passes as a Go test of this repository.

- `TestVoLTECallOverTheEPCStub` in `internal/ue/volte_epc_test.go`. Two phones attach to the EPC stub, the P-CSCF has the PCRF authorise the media of each side, the stub sets up a voice bearer for each phone, and the callee alerts once the resources of both sides are there.
- `TestNetworkEndsTheCallWhenItTakesTheBearer` in `internal/ue/volte_epc_test.go`. When the network releases the voice bearer, the P-CSCF ends the call with a BYE to each side.
- `TestIMSAKAThroughTheWholeIMS` in `internal/ue/aka_ims_test.go`. A phone registered with IMS AKA calls and sends a short message over the protected server port.
- `TestCallAcrossTheBorder` in `internal/ibcf/network_test.go`. In a call across the border, neither network gets anything that names the inside of the other, and the SDP of each side names its own TrGW.
- `TestMismatchedProfiles` and `TestRequestFromNoPeerIsDiscarded` in `internal/ibcf/network_test.go`. With mismatched agreements an IBCF refuses with 405, 488 and 404, and a sender outside every agreement gets nothing back.

The figures are diagrams drawn from the guide's account of this setup, not captures.

## Seeing it in the guides and slides

The registration and calls of the VoLTE phones run as in the guide [The VoLTE call flow](../../guide/en/volte.md#run-it), and the call and short messages between the two networks as in [Connect two IMS networks](../../guide/en/interconnect.md#run-it). In the slides, [the deck on VoLTE](../../../slides/decks/en/09-volte.md) and [the deck on interconnection](../../../slides/decks/en/10-interconnect.md) show the same flows one step at a time.

The next chapter starts the intermediate part. It follows a first registration with SIP Digest, and checks against the clauses and the functions how its two REGISTERs differ. [Why a UE sends REGISTER twice](registration-two-registers.md)
