# The path from a phone to the other end

A smartphone is on the internet and has an IP address before any call is made. Voice can be made into packets, so it seems a call could simply be two phones sending packets to each other, as calling apps do. Yet mobile networks keep a separate system for calls, IMS. This chapter draws the path from a phone to the other end in three layers, shows where the signalling and the voice part, and then looks at the jobs that IMS takes on.

## Three layers

From the phone inwards, a mobile network can be seen in three layers. The 3GPP standards call the phone the UE (User Equipment). 3.2 of TS 23.002 (V18.0.0), which sets the architecture of 3GPP networks, divides the network into access network and core network, and the core network into the CS domain, the PS domain and IMS. 4G has no CS domain ([Circuit switching and packet switching](circuits-and-packets.md)), which leaves these three:

| Layer | Equipment in 4G (LTE) | Equipment in 5G | What it does |
| --- | --- | --- | --- |
| Radio access | eNodeB (the base station of E-UTRAN) | gNB (the base station of NR) | Passes packets to and from the phone over the air |
| Packet core | MME, S-GW, PDN GW (together, the EPC) | AMF, SMF, UPF (together, the 5GC) | Connects the phone to the network, gives it an IP address, and carries packets on paths of a given quality |
| IMS | P-CSCF, I-CSCF, S-CSCF, HSS, application servers | The same | Checks who the user of a call is, finds the callee, carries the signalling, adds services |

Beyond lies the other end. If the callee is with the same operator, the call stays in the same IMS; with another operator, it crosses the border to the callee's IMS; for a fixed phone, it goes through equipment at the border of the telephone network.

The equipment of the packet core is of two kinds: equipment that controls, and equipment that carries the user's packets. The MME (the AMF in 5G) controls the packet core itself: the phone's attachment, mobility and authentication (TS 23.401 V18.8.0 4.4.2, TS 23.501 V18.12.0 6.2.1). The S-GW and the PDN GW (the UPF in 5G) carry the user's packets themselves. The PDN GW is the exit of the packet core as the phone sees it; beyond it are IMS and the internet. In 4G, the PDN GW is also what gives the phone its IP address (TS 23.401 4.4.3.3). In 5G, that job belongs to the SMF, on the control side. The SMF also sets how the UPF forwards the packets (TS 23.501 6.2.2).

## Up to the packet core, signalling and voice share the path

The [first chapter](phone-call.md) said that signalling and voice take different paths. Laid over the three layers, the paths look like this:

![A map of four bands from a phone to the other end: radio access, packet core, IMS and the other end. The signalling goes from the phone through the base station, the S-GW and the PDN GW into the P-CSCF, and through the S-CSCF to the other end. The voice takes the same path up to the PDN GW, and from there goes towards the other phone without entering a CSCF. This implementation runs the IMS part; the packet core is a stub and there is no radio access](illustrations/network-layers.svg)

- **Signalling.** The IMS signalling (SIP) that a phone sends is, to the packet core, just user packets. It passes the base station, the S-GW and the PDN GW, leaves the packet core, and reaches the P-CSCF, the first point of contact of IMS. From there it crosses the CSCFs of IMS towards the other end.
- **Voice.** Packets of voice take the same path up to the PDN GW. From there they do not enter a CSCF, but go as IP packets to the address of the other end that the signalling settled.

The signalling and the voice part where they leave the packet core. Inside the packet core both are user packets. They are, however, carried on different "paths" of handling: the bearers of the next section.

Note that the word "control" comes up in two senses here: the packet core's control, which attaches the phone to the network and sets up its paths (between the phone and the MME), and the control of calls by IMS (SIP between the phone and the CSCFs). The second cannot start before the first is done, but when the first is done calls do not work yet. [Connecting and registering](connect-then-register.md) looks at that difference.

## A bearer is a path of a given quality

The packet core sets up paths called bearers (EPS bearers) between the phone and the PDN GW. According to 4.7.2.1 of TS 23.401 (V18.8.0), a bearer is the unit at which the packet core controls quality: all packets on the same bearer get the same treatment, and packets that need different treatment go on another bearer.

- When the phone connects to the network, its first bearer, the default bearer, is set up and stays for as long as the connection lasts. IMS signalling goes on the default bearer of the connection for IMS.
- When a call starts, a second bearer for the voice, a dedicated bearer, is set up. Packets of voice go on it and are carried ahead of others, so that the network keeps the delay, jitter and loss of the previous chapters small.

What triggers the bearer for voice is IMS. The P-CSCF reads from the call's signalling what flow of voice is needed and tells the policy function of the packet core (the PCRF in 4G) (TS 23.228 V18.12.0 4.6.1). The policy function makes the packet core set up the dedicated bearer. IMS knows what is carried; the packet core decides how it is carried.

## Why IMS is needed when there is IP

Back to the question at the start. Calling apps on the internet carry voice in packets too. A call in a mobile network differs because IMS takes on these jobs:

- **Calls reach the phone by number, at any time.** A phone number does not say where the callee is. When the phone registers, IMS keeps where to deliver to the phone of this number, and sends incoming signalling there ([The first registration](first-registration.md)).
- **Voice gets the network's quality.** As above, IMS knows the call's signalling, so it can make the packet core set up a path for the voice.
- **The network asserts the caller's identity.** IMS puts the identity of the user it checked at registration into the signalling inside the network. The number shown to the callee is not the phone's claim.
- **Calls reach other operators and fixed phones.** Standard procedures exchange calls by number with other operators' IMS and with telephone networks.
- **Telephone services can be added.** Supplementary services such as forwarding, barring incoming calls and announcements.

The network also tells the phone whether IMS calls work. According to 4.3.5.8 of TS 23.401, at attachment the network indicates to the phone whether it can expect IMS voice calls in this network, and the phone takes this into account when deciding whether to make calls over IMS.

## Four kinds of equipment in IMS

Here is the equipment of IMS that takes part in one call, by its job. The formal name is CSCF (Call Session Control Function), split three ways by role.

| Equipment | Role (TS 23.228 V18.12.0) |
| --- | --- |
| P-CSCF | The first point of contact of IMS, as the phone sees it (4.6.1). The phone's signalling enters here, and signalling to the phone leaves from here. It passes the needs of the voice to the packet core |
| I-CSCF | The entry point of the user's home network (4.6.2). It asks the HSS which S-CSCF serves the user, and sends the signalling there |
| S-CSCF | The equipment that serves the user (4.6.3). It accepts registrations, checks who the user is, keeps the phone's contact, and controls the signalling of calls |
| HSS | Holds the subscriber data: identities, what authentication needs, the services the user may have, and the serving S-CSCF |

The CSCFs control signalling; they do not carry packets of voice. The voice flows, as in the figure above, between the phone and the address of the other end. Some networks put equipment on the way that relays the voice at the P-CSCF's command, which makes the address of the voice that of equipment in the network. Even then, the voice never goes through a CSCF.

## What this implementation runs

As the band at the bottom of the figure shows, this repository implements the IMS part.

- **IMS.** The P-CSCF, I-CSCF, S-CSCF, HSS and application servers run as nodes that really exchange SIP and Diameter. Diameter is the protocol that IMS equipment uses, among other things, to ask the HSS for subscriber data. The voice of a call (RTP) goes through a media relay node. This node is the equipment that relays the voice in the previous section: it uses neither SIP nor Diameter, and relays the RTP at the P-CSCF's command.
- **Packet core.** There is a stub of the EPC that plays the MME, S-GW, PDN GW and PCRF in one. The VoLTE UE attaches to the stub over an HTTP API and receives its IP address and the address of the P-CSCF. The stub keeps, as state, the default bearer for signalling and a dedicated bearer for the voice of each call, set up at the P-CSCF's request. The packets themselves do not go through any bearer; they flow directly over the Docker network.
- **Radio access.** None.

Which nodes of this configuration meet at which reference points is in [What IMS does](overview.md).

Each of the three layers has standards that set its rules. The next chapter looks at the documents that settle each part of this map, and how to find them. [Who makes the standards](standards.md)
