# Interconnection between networks

When you call a user of another operator, where do the signalling and the voice leave the home network, and what reaches the other network? The IMS networks of two operators meet only at the nodes of their borders, and a node inside one network cannot reach a node inside the other. The border nodes build each request that arrives again as a request of their own to the other network, apply the agreement between the operators, and hide how the home network is built. This chapter starts from these responsibilities of the border. It then follows, responsibility by responsibility, which condition changes which decision of which node, what state is left, and which response or request comes of it, with the clauses of the specifications, the function that decides, and the test that checks it.

The example is a call from UE A1 of network A to UE B1 of network B. The chapter then looks at short messages, a conference and the restart of an IBCF instance. The INVITE, PRACK and ACK of a call, and the MMTel AS as the B2BUA that serves a call, are explained in [Transactions, dialogs and media negotiation in a call](call-signaling.md) and [iFC and the supplementary services of the MMTel AS](mmtel.md).

## What the border is responsible for

Only the border nodes are on the link between the networks, as the figure below shows.

![The map of the nodes of networks A and B: only the IBCFs, TrGWs and DEAs of the two networks are on the link between them](figures/10-interconnect.networks.border.svg)

The IBCF takes care of the SIP and the TrGW of the media. The Diameter Edge Agent (DEA) relays the Diameter with which the SC of one network asks the HSS of the other where a short message goes, and hands it to the IP-SM-GW there. Calls and short messages always go through the border. For the requests that cross the border, each node has these responsibilities.

| Responsibility | Node | Function that decides | Section that follows it |
| --- | --- | --- | --- |
| Send a request that leaves the network to the IBCF of the home network | S-CSCF | `exitIBCF` | [Until the number turns out to be another network's](#until-the-number-turns-out-to-be-another-networks) |
| Take the request that arrives, and build it again as a request of its own to the other network | IBCF | `IBCF.prepare` | [IBCF-A builds the request again as the exit point](#ibcf-a-builds-the-request-again-as-the-exit-point), [Into network B and on to UE B1](#into-network-b-and-on-to-ue-b1) |
| Apply the agreement between the operators, and refuse with a response what does not fit it | IBCF | `Border.ExitRequest`, `Border.EntryRequest`, `ScreenMethod`, `NormalizeNumber`, `FilterCodecs` | [What the agreement decides](#what-the-agreement-decides), [When the agreements do not match, an IBCF refuses](#when-the-agreements-do-not-match-an-ibcf-refuses) |
| Drop, with no answer, a request from a sender outside every agreement | IBCF | `IBCF.Screen` | [No answer for a sender outside every agreement](#no-answer-for-a-sender-outside-every-agreement) |
| Put the media of a call through the TrGW of the home network | IBCF and TrGW | `throughTrGW` | [The media goes through two TrGWs](#the-media-goes-through-two-trgws) |
| Relay the Diameter between the networks | DEA | `Relay.relay`, `RoutingTable.Lookup` | [Short messages across](#short-messages-across) |

That a number belongs to the other network shows when the S-CSCF looks the number up with ENUM. If the answer is a SIP URI of the other network's domain, the S-CSCF sends the request to the IBCF of its own network. The three responsibilities that come after that are shown first on the example call.

### The border builds requests again

The IBCF of this implementation is a B2BUA. A request that arrives ends there, and a new request of the IBCF's own goes on to the other network.

![The INVITE on the link is a request of IBCF-A, with only the outer name of IBCF-A in its Via and its Contact](figures/10-interconnect.legs.hidden.svg)

So the INVITE on the link carries no Via, Route, Record-Route or Contact of the nodes inside network A. Its Call-ID too is the one the IBCF made. The MMTel AS of network A and the two IBCFs each start a new dialog, so one call has four dialogs. TS 24.229 5.10.4 also has a way for an IBCF that passes requests on as a proxy; how it differs is in [What the other network sees](#what-the-other-network-sees).

### The agreement decides what passes

What an IBCF lets through is decided by the agreement between the operators (the interconnect profile): whether the peer is in the trust domain, which optional methods are allowed (such as MESSAGE), in which form numbers go, and which codecs the peer takes. The IBCF removes from the SDP the codecs that the other network does not take. The IBCF of this setup does not transcode, so a call with no speech codec left is refused with 488.

When the agreements of the two operators do not match, an IBCF refuses with a response such as 405, 488 or 404. A sender with no agreement gets no answer from the IBCF at all.

### Hiding how the network is built

The IBCF puts the media of a call through the TrGW of its network, and writes into the SDP that goes to each network the address of the TrGW in that network.

![Each phone sends its RTP to an address of its own network, and only the RTP between the two TrGWs crosses the border](figures/10-interconnect.media.ends.svg)

Since the requests are built again and the media goes through the TrGWs, what the other network sees is the numbers and the domain of the users, and the outer names and addresses of the border nodes. It does not see the addresses and host names of the nodes inside, or the identities made from the IMSI. The number and the domain are what the other network needs to call back. The DEA that relays the Diameter hides no topology, so the names of the nodes in the Diameter do reach the other network, as the end of [Short messages across](#short-messages-across) shows.

## The setup in this chapter

The example is the network of `compose.yaml` with a second network and the link between the two added by `deploy/interconnect/compose.yaml`. Network A is the network of the other chapters. Network B is a second IMS of another operator: the same image with another domain, other numbers and other subscribers. Network B has only the nodes the scenarios need: no MMTel AS, no EPC and PCRF, no media relay of the P-CSCF.

| | Network A | Network B |
| --- | --- | --- |
| Domain | `ims.mnc001.mcc001.3gppnetwork.org` | `ims.mnc002.mcc001.3gppnetwork.org` |
| Phone | UE A1, 172.28.0.100, `+1-202-555-0101` | UE B1, 172.28.1.100, `+1-202-555-0151` |
| IBCF | 172.28.0.90 inside, 172.28.2.10 on the link | 172.28.1.90 inside, 172.28.2.20 on the link |
| TrGW | 172.28.0.91 inside, 172.28.2.11 on the link | 172.28.1.91 inside, 172.28.2.21 on the link |
| SC of the short messages | `+12025550100`, 172.28.0.71 | `+12025550150`, 172.28.1.71 |
| DEA | 172.28.0.92 inside, 172.28.2.12 on the link | 172.28.1.92 inside, 172.28.2.22 on the link |

Only the two IBCFs, the two TrGWs and the two DEAs are on the bridge of the link (172.28.2.0/24). A node inside network A cannot reach a node inside network B at all. There is one capture per bridge: network A, the link, and network B. The numbers are from the range that the North American Numbering Plan keeps for fictional use.

The specifications are those of the guide: TS 24.229 V20.1.0, TS 29.165 V20.0.0, TS 23.204 V19.1.0, TS 23.040 V20.0.0, TS 29.338 V19.3.0, TS 23.003 V20.1.0, GSMA IR.88 v28.0, TS 24.147 V19.0.0, RFC 3261 and RFC 6733.

## The nodes of the border and the four reference points

TS 29.165 calls the interface between two IMS networks the II-NNI.

![Mx between S-CSCF-A and IBCF-A, Ici between the two IBCFs, Izi between the two TrGWs, and Ix between IBCF-A and TrGW-A](figures/10-interconnect.refpoints.ix.svg)

| Reference point | Between | In this setup |
| --- | --- | --- |
| Mx | A CSCF and the IBCF of its own network | SIP. The setting `ibcf` of the S-CSCF names the IBCF |
| Ici | The IBCFs of the two networks | The SIP of the link. An INVITE with SDP is over 1300 bytes and goes over TCP (RFC 3261 18.1.1) |
| Izi | The TrGWs of the two networks | The RTP that crosses the border |
| Ix | An IBCF and the TrGW of its own network | H.248 in the standard (TS 29.238). Here the same HTTP control API that the P-CSCF uses for its media relay |

Ici and Izi make up the II-NNI (TS 29.165 5.1). Mx and Ix are reference points inside one network (TS 29.165 3.2). Here too the TrGW is a media relay (role `agw`): its termination `core` faces the home network and `access` the TrGW of the other network. The IBCF drives the TrGW with the names of the H.248 commands: Add reserves the context of a call, Modify tells a termination where its side receives, and Subtract releases it.

## Until the number turns out to be another network's

UE A1 sends an INVITE to `tel:+12025550151` as for any call. The INVITE goes through the P-CSCF and the S-CSCF, through the MMTel AS by the originating filter criteria, and back to the S-CSCF. Up to here, nobody knows that the number belongs to another network.

![S-CSCF-A asks DNS-A for the NAPTR of 1.5.1.0.5.5.5.2.0.2.1.e164.arpa and gets a SIP URI of network B's domain](figures/10-interconnect.exit.enum.svg)

No AS is left to invoke, so the S-CSCF translates the number with ENUM (TS 24.229 5.4.3.2 step 10). The DNS of network A has a zone for the numbers of network B, and the answer is this.

```text
NAPTR 10 100 "u" "E2U+sip" "!^.*$!sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone!" .
```

The result is a SIP URI of network B's domain with the number in international form and `user=phone`, the form that every non-roaming II-NNI can use (TS 29.165 8.1). The record holds the number, not a private identity of a subscriber. In the code of the S-CSCF, the ENUM and the decision about the IBCF come one after the other.

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	if number, ok := s.globalNumber(out.RequestURI); ok {
		uri, err := s.resolver.ENUM(context.Background(), number, s.cfg.ENUMSuffix)
		if err != nil {
			log.Info("ENUM has no SIP URI for the number", "number", number, "error", err.Error())
			s.respond(st, 404, nil)
			return
		}
		log.Info("translated the number with ENUM", "number", number, "uri", uri)
		out.RequestURI = uri
	}
	// Steps 11 and 12: a destination in another network needs the
	// interconnect functions, and the home network hides its topology,
	// so the request goes through the IBCF, on top of Route.
	if ibcf, ok := s.exitIBCF(out); ok {
		log.Info("the destination is in another network, leaving through the IBCF", "request_uri", out.RequestURI, "ibcf", ibcf.String())
		out.Prepend("Route", sip.NameAddr{URI: ibcf.String()}.String())
	}
```

`globalNumber` returns the number of a Request-URI that is a tel URI. For a SIP URI, it returns the number only when the URI is of the home domain, has `user=phone`, holds a number in international form, and is no GRUU (a URI with the `gr` parameter). A GRUU reaches one device of the user, so with the answer of ENUM in its place the request would be for the public user identity instead of that device (RFC 5627 3.1). When ENUM has no answer, the S-CSCF answers 404: in the standard such a call leaves the IMS through a BGCF, and this setup has none.

`exitIBCF`, which comes next, decides whether the destination needs the interconnect functions (steps 11 and 12). When the S-CSCF has an IBCF in its settings, no AS has put a Route of its own, and the host of the Request-URI is neither an address nor the home domain, it returns the URI of the IBCF. The S-CSCF puts it on top of Route, and record-routes itself as always (step 13). Without the setting `ibcf`, the S-CSCF tries to send to network B's domain by itself, and with no way onto the link the request reaches nothing.

## What the agreement decides

The agreement of network A with network B is in `deploy/interconnect/profiles/network-b.yaml`. This project calls it the interconnect profile.

[deploy/interconnect/profiles/network-b.yaml](../../../deploy/interconnect/profiles/network-b.yaml)

```yaml
name: network-b
# A number that leaves as a tel URI goes out as a SIP URI of this
# domain with user=phone (TS 29.165 8.1).
domain: ims.mnc002.mcc001.3gppnetwork.org
# The two operators have an interconnect agreement, so network B is in
# the trust domain (TS 24.229 4.4.1): P-Asserted-Identity and the
# other header fields of 4.4 cross the border.
trusted: true
# UDP first, as the SIP of TS 24.229 4.2A; a message longer than 1300
# bytes goes over TCP all the same (RFC 3261 18.1.1).
transports: [udp, tcp]
# The methods of TS 29.165 Table 6.1 that need an agreement. MESSAGE
# carries the short messages between the networks (Table 6.1.3.1 item
# 29).
methods: [MESSAGE]
# 100rel is mandatory at the II-NNI (Table 6.1.3.1 item 18) and the
# precondition mechanism is optional (item 20). Both pass here.
option_tags:
  100rel: pass
  precondition: pass
# Numbers cross in SIP URIs with user=phone, the form that every
# non-roaming II-NNI supports (TS 29.165 8.1).
number_format: sip
# The speech codecs of both networks, with telephone-event for DTMF
# (TS 29.165 7.1 and NOTE 2). Any other payload format is taken out of
# the SDP.
codecs: [AMR-WB, AMR, PCMU, telephone-event]
```

TS 29.165 Annex C lists such choices as option items that two operators fill in. `domain` is the host of a number that leaves as a SIP URI. `trusted` decides whether the peer is in the trust domain. `methods` lists which of the optional methods of TS 29.165 Table 6.1, the ones that need an agreement, are allowed; MESSAGE, which carries short messages, is one of them (Table 6.1.3.1 item 29). `option_tags` says for each option tag whether it passes, is removed or is refused, `number_format` the form of the numbers, and `codecs` the payload formats the peer takes. Network B has its agreement with network A, `network-a.yaml`, which IBCF-B applies.

The agreement is a promise in both directions, but the two files belong to two operators. So a change to one of them alone makes them disagree, as a later section shows.

## IBCF-A builds the request again as the exit point

An IBCF has two sides. The IBCF of this implementation is a B2BUA (TS 24.229 5.10.5, TS 29.165 5.2.1) with one UA per side. The inner UA listens on the home network's address and the outer UA on the link's address, both on port 5060. A request that arrives on the inner side is leaving the network, so the IBCF is its exit point (TS 24.229 5.10.2). A request that arrives on the outer side is coming in, so the IBCF is its entry point (5.10.3).

![IBCF-A applies the agreement with network B to a copy of the INVITE that came, removes P-Charging-Function-Addresses, and puts the numbers and the codecs into the form of the agreement](figures/10-interconnect.exit.border.svg)

IBCF-A takes the INVITE as the UAS of its dialog with network A. It removes its own URI from the top of Route, finds the peer network by the host of the Request-URI, and picks the agreement with that network. It then applies the agreement to a copy of the request, in a fixed order.

[internal/interconnect/border.go](../../../internal/interconnect/border.go)

```go
func (b Border) ExitRequest(req *sip.Message) error {
	if err := b.screenRequest(req); err != nil {
		return err
	}
	RemoveNotApplicable(req)
	ApplyTrustDomain(req, b.Peer, Exit)
	RemoveReceivedRealm(req)
	ApplyPrivacy(req, b.Peer)
	ApplyHeaderRules(req, b.Peer, Exit)
	if err := NormalizeNumbers(req, b.Peer, b.Peer.NumberFormat, b.Peer.Domain, b.HomeDomain); err != nil {
		return err
	}
	return b.filterRequestBody(req)
}

```

1. `screenRequest` checks the method and the option tags (TS 24.229 5.10.6). A method that is optional and not in the agreement is refused here.
2. `RemoveNotApplicable` removes the header fields that the II-NNI does not carry. P-Charging-Function-Addresses is one of them, and crosses towards no one (5.10.2.2 step 9).
3. `ApplyTrustDomain` removes the header fields that must not leave the trust domain (TS 24.229 4.4). The two operators have an agreement, so in this setup each is in the other's trust domain (`trusted: true`, 4.4.1) and P-Asserted-Identity crosses.
4. `RemoveReceivedRealm`, `ApplyPrivacy` and `ApplyHeaderRules` remove the received-realm parameter of Via, and apply the privacy the user asked for and the operator's own rules for header fields (5.10.6.2). The rules of this setup remove User-Agent and Server, so that the names of network A's software do not leave it.
5. `NormalizeNumbers` puts the numbers into the form of the agreement (TS 29.165 8.1).
6. `filterRequestBody` removes from the SDP the codecs that the peer does not take (TS 29.165 7.1). With no speech codec left, it refuses with 488.

When a step refuses, IBCF-A answers with a response of its own and does not pass the request on. When all pass, it makes a context in TrGW-A and rewrites the `c=` of the SDP to 172.28.2.11, the address of TrGW-A on the link (TS 24.229 6.7.1.4.1). It then sends a new INVITE from the outer side, as the UAC of its dialog with network B.

![The INVITE on the link has one Via, the outer name of IBCF-A; its Call-ID is the one IBCF-A made, its CSeq is 1, and its Contact is the outer name of IBCF-A](figures/10-interconnect.exit.send.svg)

The Call-ID and the From tag of the new INVITE are made by IBCF-A, and its CSeq is 1. Its Via and its Contact are the outer name of IBCF-A, `ibcf.nni.mnc001.example.net`. Its Route holds the entry point of the peer network from the agreement, IBCF-B (5.10.2.2 NOTE 3). IBCF-A does not record-route itself (step 2B): the later requests of the call reach the IBCF as the far end of each dialog. It lowers Max-Forwards by one, as a proxy does (RFC 3261 16.6 step 3), so that two networks passing a request back and forth stop at last.

## Into network B and on to UE B1

The INVITE on the link arrives on the outer side of IBCF-B. The source address 172.28.2.10 is in the `sources` that the settings (`ibcf.yaml`) list for network A, so IBCF-B knows the request comes from network A. It applies the agreement `network-a.yaml` with the steps of the entry point, `Border.EntryRequest`, and then removes its own URI from Route (TS 24.229 5.10.3.2 step 1C). Those steps are not in the order of the exit point: `CheckOrig` comes first and refuses with 403 a request outside a dialog from a peer outside the trust domain whose topmost Route has `orig`, and `RemoveReceivedRealm` and `ApplyPrivacy` are not applied. No Route is left, so it sends a new INVITE in a dialog of its own to the I-CSCF of its settings (step 4). The media goes through TrGW-B in the same way, so the SDP that reaches network B names 172.28.1.91, the inner address of TrGW-B.

![The I-CSCF of network B turns the Request-URI, a SIP URI with user=phone, into tel:+12025550151 before it asks the HSS](figures/10-interconnect.entry.tel.svg)

The Request-URI is still the SIP URI with the number in international form and `user=phone`. The HSS of network B knows UE B1 by its tel URI, not by that SIP URI, so the I-CSCF replaces the Request-URI before it sends its LIR to the HSS (TS 24.229 5.3.2.1 item 1 b).

[internal/icscf/session.go](../../../internal/icscf/session.go)

```go
func telURIOf(uri string) (string, bool) {
	n, ok := ims.ParseTelephoneNumber(uri)
	// A Request-URI that is a tel URI already names the user as the HSS
	// knows the number, so only a SIP URI is replaced.
	if !ok || n.SIP == nil || !strings.HasPrefix(n.Number, "+") {
		return "", false
	}
	if _, gruu := n.SIP.Params.Get("gr"); gruu {
		return "", false
	}
	return "tel:" + n.Number + n.Params.String(), true
}
```

The input is the Request-URI that came. Only for a URI that stands for a number, is a SIP URI, has a number that starts with `+` and is no GRUU does it return a tel URI with the number and its parameters. A tel URI is the form the HSS knows already, so it is not replaced. The S-CSCF of network B gets `tel:+12025550151`, and from there the call reaches UE B1 through the P-CSCF of network B as any terminating call does.

UE B1 answers with a reliable 183 that carries the answer. The 183 goes back along the Via, so it passes the I-CSCF too, although the I-CSCF did not record-route. Each IBCF passes the 183 it got on as a 183 of its own in its other dialog. PRACK, ACK and BYE also go dialog by dialog.

## Four dialogs, and three captures

The call has four dialogs. A B2BUA ends the dialog of the side it got the request on, and starts a dialog of its own on the other side. The MMTel AS of network A and the two IBCFs each do so, each adding one dialog. The P-CSCF, the S-CSCF and the I-CSCF are proxies, which pass a dialog on as it is. No AS is on the path in network B, so network B adds no dialog.

![The INVITEs of the four dialogs, UE A1 and the MMTel AS, the MMTel AS and IBCF-A, IBCF-A and IBCF-B, IBCF-B and UE B1, with the Call-ID of each and the capture it shows in](figures/10-interconnect.four-dialogs.all.svg)

| Dialog | Between | In the capture of |
| --- | --- | --- |
| 1 | UE A1 and the MMTel AS | Network A |
| 2 | The MMTel AS and IBCF-A | Network A |
| 3 | IBCF-A and IBCF-B | The link |
| 4 | IBCF-B and UE B1 | Network B |

What the three captures put side by side are the three around the border, 2, 3 and 4: the INVITE from the S-CSCF to IBCF-A in network A's capture, the INVITE on the link, and the INVITE from IBCF-B to the I-CSCF in network B's capture, each with a Call-ID of its own. Dialog 1 is in network A's capture too, but it does not cross the border, so it is not in that comparison. "Three captures, three Call-IDs" counts the legs around the border, not the dialogs of the whole call.

![The three INVITEs around the border, from S-CSCF-A to IBCF-A, from IBCF-A to IBCF-B and from IBCF-B to I-CSCF-B, each in a dialog of its own](figures/10-interconnect.dialogs.compare.svg)

The network of the test `TestCallAcrossTheBorder` in `internal/ibcf` has no MMTel AS, so the call of that test has three dialogs. The "three dialogs" in the description of that test are the number in that network.

## The media goes through two TrGWs

For each SDP, the IBCF tells the termination that faces the sending side, with Modify, where that side will receive. It then writes into the SDP the address of the TrGW that faces the other side (TS 24.229 6.7.1.4.1). The relay writes the same address for both terminations, so it is the IBCF that writes each side's address.

![The RTP goes from UE A1 through the media relay of network A, TrGW-A, the link and TrGW-B to UE B1](figures/10-interconnect.media.rtp.svg)

| Capture | Address in the `c=` of the SDP |
| --- | --- |
| Network A | 172.28.0.50 (the media relay of network A) or 172.28.0.91 (the inner side of TrGW-A) |
| The link | 172.28.2.11 or 172.28.2.21 (the sides of the two TrGWs on the link) |
| Network B | 172.28.1.91 (the inner side of TrGW-B) or the address of UE B1 |

The far end that UE A1 sees is 172.28.0.50, and the one that UE B1 sees is 172.28.1.91: each an address of its own network. The RTP that crosses the border goes between the two TrGWs only, and no address of a phone shows on the link. When a TrGW does not take an SDP, the IBCF does not pass that SDP across the border: the other side would send RTP straight to that address instead of through the TrGW, and the peer network would learn an address of the home network.

## What the other network sees

The values that carry a message inside one network do not go into the dialog with the other network. The Via, Route, Record-Route and Contact of the nodes of network A, and the Call-ID and tags of network A, never reach network B. That is how a B2BUA hides the topology of its network. TS 24.229 5.10.4 has another way for an IBCF that passes requests on as a proxy: it seals such values in encrypted tokens. A B2BUA has nothing to seal.

| Capture | What does not show |
| --- | --- |
| Network A | Addresses of 172.28.1.0/24, and host names of the nodes of network B |
| The link | Addresses and host names of the nodes inside either network, identities made from the IMSIs of network A, and Record-Route (but the one that comes with the Contact of a conference focus) |
| Network B | Addresses of 172.28.0.0/24, host names of the nodes of network A, and identities made from the IMSIs of network A |

The e2e script of the interconnection, `scripts/e2e-interconnect.sh`, makes calls, sends short messages and holds a conference across two joined networks in turn, and checks their signals and results in the three captures. The steps to run it are in ["Run it"](../../guide/en/interconnect.md#run-it) of the guide. The script looks for those addresses in the IP headers and in the whole of each frame, and for names of nodes in front of the peer's domain. If it finds one, the script fails.

Some names of the home network may show to the other network: the domain itself, in the identity `sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org` of From and P-Asserted-Identity. The other network needs the user's number to call back, and the number and the domain tell nothing of the nodes inside or of the IMSI. Some Contacts cross as they came, too: those of a GRUU and of a conference focus, which the section on the conference shows.

## When the agreements do not match, an IBCF refuses

What makes the call fail is not a phone but an IBCF that follows its agreement. The IBCF that refuses answers with a response and does not pass the request on.

![Network B's agreement takes AMR-WB only, so IBCF-B removes every speech codec from UE A1's PCMU offer and returns 488](figures/10-interconnect.mismatch.c488.svg)

| Mismatch | The IBCF that refuses, and its response | The agreement that matches |
| --- | --- | --- |
| Network B takes AMR-WB only (`network-a-amr-wb-only.yaml`) | IBCF-B with 488 (Not Acceptable Here). UE A1 offers PCMU | `network-a.yaml`, which lists PCMU |
| Network A's agreement passes local numbers as they are (`network-b-local-numbers.yaml`) | IBCF-B with 404 (Not Found). Network B allows global numbers only | `network-b-global-numbers.yaml`, with which IBCF-A turns the number into `+12025550151` before it sends |

The check of the method refuses a method that the agreement does not list with 405 (Method Not Allowed), as TS 29.165 Table 6.1 has an optional method need an agreement. None of the scenarios sends one; the test of the IBCF shows it for a MESSAGE.

[internal/interconnect/screen.go](../../../internal/interconnect/screen.go)

```go
func ScreenMethod(req *sip.Message, p Profile) error {
	allowed := p.allowedMethods()
	if slices.Contains(allowed, req.Method) {
		return nil
	}
	names := make([]string, len(allowed))
	for i, m := range allowed {
		names[i] = string(m)
	}
	return reject(405, ErrMethodNotAllowed, sip.HeaderField{Name: "Allow", Value: strings.Join(names, ", ")})
}
```

This implementation answers with a 405 that lists the methods the IBCF allows in `Allow`, as the local policy that TS 24.229 5.10.1 permits. The peer network is inside the agreement, so the response tells it what went wrong.

The check of the numbers tries to turn a number that does not start with `+` into a global one by the agreement's rules for local numbers.

[internal/interconnect/number.go](../../../internal/interconnect/number.go)

```go
func NormalizeNumber(uri string, format NumberFormat, host string, p Profile) (string, error) {
	n, ok := ims.ParseTelephoneNumber(uri)
	if !ok {
		return uri, nil
	}
	number := ims.WithoutVisualSeparators(n.Number)
	if !strings.HasPrefix(number, "+") {
		context, _ := n.Params.Get("phone-context")
		i := slices.IndexFunc(p.LocalNumbers, func(l LocalNumberPlan) bool { return sameContext(l.PhoneContext, context) })
		switch {
		case i >= 0:
			number = p.LocalNumbers[i].GlobalPrefix + number
		case !p.AllowLocalNumbers:
			return "", fmt.Errorf("%w: %s", ErrLocalNumber, uri)
		}
	}
	if strings.HasPrefix(number, "+") {
		// A global number has no phone-context (RFC 3966 3).
		n.Params.Remove("phone-context")
	}
	if format == "" {
		format = NumberFormatTel
		if n.SIP != nil {
			format = NumberFormatSIP
		}
	}
	if format == NumberFormatTel {
		return "tel:" + number + n.Params.String(), nil
	}
	u := sip.URI{Scheme: "sip", Host: host, Params: sip.Params{{Name: "user", Value: "phone"}}}
	if n.SIP != nil {
		u = *n.SIP
	} else if host == "" {
		return "", fmt.Errorf("interconnect: no host for %s as a SIP URI", uri)
	}
	u.User = number + n.Params.String()
	return u.String(), nil
}
```

When the input URI stands for a number and a rule matches its `phone-context`, the global prefix goes in front. When no rule matches and the agreement does not allow local numbers, the result is `ErrLocalNumber`, which `NormalizeNumbers`, its caller, turns into 404 (the local policy of TS 24.229 5.10.1). A number in international form loses its `phone-context`. The number is then written again in the form of `format`: the agreement's `number_format` at the exit point, and the form the home network writes numbers in at the entry point. It becomes a tel URI for tel, a SIP URI with `user=phone` for sip, and keeps the form of the input when `format` is empty. The host of that SIP URI is the input's own when the input is a SIP URI, and `host` when it is a tel URI. Network A's `network-b-local-numbers.yaml` passes local numbers as they are, so IBCF-A does not refuse. Network B's agreement does not allow them, so IBCF-B refuses here.

The check of the codecs, `FilterCodecs`, removes from the m= lines of the SDP the payload formats that the agreement's `codecs` does not list. telephone-event carries no speech, so a stream that has only that left counts as lost too. When a stream in use has no speech codec left, the IBCF refuses with 488. There is no transcoding: it would need codecs in the TrGW, and the nodes of this project neither encode nor decode AMR.

## No answer for a sender outside every agreement

Say a host on the link at 172.28.2.99, neither an IBCF nor a TrGW, sends IBCF-A an INVITE and a MESSAGE. IBCF-A drops both, and answers neither.

![The SIP stack of IBCF-A drops the INVITE and the MESSAGE from 172.28.2.99, and nothing enters network A](figures/10-interconnect.screen.nothing.svg)

When the SIP stack of IBCF-A gets a request that belongs to none of its transactions, it asks the IBCF, before doing anything, whether the request may come in.

[internal/ibcf/ibcf.go](../../../internal/ibcf/ibcf.go)

```go
func (b *IBCF) Screen(req *sip.Message, source sip.Destination) bool {
	if _, ok := b.peers.BySource(source.Addr.Addr()); ok {
		return true
	}
	b.log.Info("discarded a request from an address of no peer network", "method", string(req.Method),
		"source", source.String(), "call_id", req.Get("Call-ID"))
	b.metrics.discard(DiscardUnknownSource, req.Method)
	return false
}
```

The answer is true when the source address is in the `sources` that the settings list for some peer network. Otherwise the IBCF logs the request, counts it as discarded and returns false. For such a request the stack makes no transaction, sends no 100 (Trying) and no error response, and passes nothing on. The same goes for every method and every retransmission; it remembers nothing of a dropped request, so it asks again and drops each retransmission. A sender with no agreement learns not even that a SIP node is there. Network A's capture keeps nothing of that host.

A peer network, inside the agreement, gets its refusals as responses, such as the 405 of the section before.

## Short messages across

A short message for a user of the other network does not cross in SIP. The SC of the sender's network works as the SMS-GMSC of TS 23.204 6.4: it asks the HSS of the recipient's network over S6c where to deliver, and hands the short message over SGd to the IP-SM-GW that this HSS names. Both go through the Diameter Edge Agents (DEAs) of the two networks, the one point of each network where Diameter enters and leaves it (GSMA IR.88 3.1.3.2). Two questions decide the way: how the SC finds the network of the recipient and names it, and how a DEA, which reads no application, finds the next hop.

UE A1 submits the short message to its own SC as in the chapter on short messages, through its IP-SM-GW in an OFR. The SC then has to find the HSS of `+12025550151`, which is not in its own network.

![SC-A finds that +12025550151 is in the range +1202555015 of network B, MCC 001 and MNC 02, and makes the realm epc.mnc002.mcc001.3gppnetwork.org with no Destination-Host](figures/10-interconnect.sms.range.svg)

TS 29.338 5.3.1.1.2 gives an SMS-GMSC that can obtain only the MCC and the MNC of the user's network from the MSISDN one way: it builds the realm of TS 23.003 19.2 from them, puts it in Destination-Realm, and leaves out Destination-Host. The SC of this project gets the MCC and the MNC from the `number_ranges` of its settings, and takes the range whose prefix matches the most leading digits of the number. The numbers of network B, `+1202555015x`, lie inside the range `+120255501` of network A, and the longer prefix wins.

[internal/smsc/networks.go](../../../internal/smsc/networks.go)

```go
	network, ok := o.NetworkOf(msisdn)
	switch {
	case !ok:
		return route{}, false
	// Two ways of writing one MNC, with two digits or with three, make
	// the same realm.
	case network.Realm() == o.Home.Realm():
		return home, true
	}
	// TS 29.338 5.3.1.1.2: the SMS-GMSC knows the MCC and the MNC of the
	// network of the user, and not the name of its HSS, so the request
	// carries the realm of TS 23.003 19.2 without a Destination-Host.
	return route{s6c: o.S6c, header: diameter.Header{DestinationRealm: network.Realm()}, throughDEA: o.SGd}, true
```

`routeTo` decides the way of one attempt. For a number of no range it gives none, and the SC refuses the short message. For a range of its own network the SRR goes to its own HSS. For any other range the SRR goes to the DEA of its own network with `epc.mnc002.mcc001.3gppnetwork.org`, and a TFR that the SC cannot send to the serving node directly goes through that DEA too (`throughDEA`). `Realm` writes the MNC with three digits, so `02` becomes `mnc002`.

![DEA-A relays the SRR of SC-A by its realm to DEA-B, adding a Route-Record of SC-A, and DEA-B relays it to HSS-B](figures/10-interconnect.sms.relay.svg)

A DEA is a relay agent (RFC 6733 2.8.1): it reads the routing AVPs of a request and nothing of its application. A Destination-Host that is a peer connected to the DEA is the next hop first (6.1.5). Otherwise the DEA takes its routing table by the Destination-Realm and the Application Id (6.1.6).

[internal/diameter/relay.go](../../../internal/diameter/relay.go)

```go
func (t RoutingTable) Lookup(realm string, application uint32) (route Route, ok bool) {
	var everyApplication *Route
	for i := range t.Routes {
		r := &t.Routes[i]
		if !strings.EqualFold(r.Realm, realm) {
			continue
		}
		if len(r.Applications) == 0 {
			everyApplication = cmp.Or(everyApplication, r)
			continue
		}
		if slices.Contains(r.Applications, application) {
			return *r, true
		}
	}
	if everyApplication != nil {
		return *everyApplication, true
	}
	if len(t.Default) > 0 {
		return Route{Realm: realm, Peers: t.Default}, true
	}
	return Route{}, false
}
```

The route of a realm for the application comes first, then the route of the realm for every application, then the default entry. DEA-A has a route of `epc.mnc002.mcc001.3gppnetwork.org` for every application to DEA-B, and DEA-B a route of that realm for S6c to the HSS of network B. Each DEA adds a Route-Record of the peer the request came from and gives it a Hop-by-Hop Identifier of its own connection; the Origin-Host and the Session-Id of the SC go on as the SC wrote them (6.1.9, 6.3). The HSS of network B processes the realm `epc.mnc002.mcc001.3gppnetwork.org` beside its own domain, so the SRR is for it.

![HSS-B finds an IP-SM-GW registered for UE B1 and forwards the SRR to it, with Route-Records of the SC, DEA-A and DEA-B](figures/10-interconnect.sms.forward.svg)

TS 29.338 5.3.1.1.3 has the HSS act as a Diameter proxy and forward the SRR to the IP-SM-GW registered for the user. The HSS answers itself only a query that came from that IP-SM-GW (TS 23.204 6.4 NOTE 1).

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
	if !h.fromIPSMGW(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), u) {
		return h.forwardToIPSMGW(ctx, request, r.OriginHost, u, log)
	}
```

Who sent the query is the peer it came from, by the Origin-Host of its CER. Here that is DEA-B, not an IP-SM-GW, so the HSS forwards the query. The IP-SM-GW knows UE B1 from its registration, and answers with its own name as the serving node and an MT Correlation ID in User-Name in place of the IMSI (TS 23.204 6.4 step 3c). TS 23.040 3.2.7a notes that the IMSI is then not shared with the network of the sender.

The answer goes back to the SC through the HSS, DEA-B and DEA-A, the way the request came. The Route-Records do not choose that way. Each node that relayed the request keeps it pending under the Hop-by-Hop Identifier it sent it on with. When the answer arrives, the node finds the pending request by the Hop-by-Hop Identifier of the answer, puts back the Hop-by-Hop Identifier that the request came with, and returns the answer to the peer that sent the request (RFC 6733 6.2.1, 6.2.2). The Route-Records name the peer that each node received the request from, one per hop, which is how a node finds a loop (6.1.3, 6.1.9). So a node on the way that lost its pending request cannot pass the answer back, Route-Records or not.

![SC-A sends the TFR to DEA-A, DEA-A to DEA-B, and DEA-B to IP-SM-GW-B, which is connected to it and named in Destination-Host](figures/10-interconnect.sms-b.host.svg)

The TFR names the IP-SM-GW of the answer in Destination-Host and its realm in Destination-Realm, with the MT Correlation ID in User-Name (TS 29.338 6.3.1.2). The SC has no connection to that node, so the TFR goes to DEA-A, which has the realm of network B in its table towards DEA-B. The IP-SM-GW of network B is connected to DEA-B, so DEA-B sends the TFR to it by the Destination-Host alone. The IP-SM-GW finds UE B1 by the MT Correlation ID and delivers the SMS-DELIVER to it, with the SC of network A in the RP-OA.

![The TFA of IP-SM-GW-B comes back through the DEAs after the delivery report of UE B1, and the status report to UE A1 has TP-ST 0](figures/10-interconnect.sms-b.report.svg)

The IP-SM-GW answers the TFR once UE B1 has sent its delivery report, and the TFA comes back through the DEAs. So the SC of network A learns that the short message arrived, and the status report to UE A1 has TP-ST 0, "short message received by the SME" (TS 23.040 9.2.3.15). The other way, from UE B1 to UE A1, is the same with the networks swapped.

### When the recipient takes none

When UE B1 answers the short message with 480, the IP-SM-GW of network B answers the TFR with DIAMETER_ERROR_ABSENT_USER. It also reports the absent user to its own HSS with an RDR, and the HSS keeps the address of the SC of network A in the message waiting data of UE B1 (TS 23.204 6.5a step 17). The SC of network A reports the same failure as an SMS-GMSC, through the DEAs to the realm of network B, and the HSS answers that report and ignores what it says (step 19).

![When UE B1 is back, HSS-B sends the ALR to DEA-B with the name and the realm of SC-A in Destination-Host and Destination-Realm, and the DEAs bring it to SC-A](figures/10-interconnect.sms-absent.alert.svg)

When UE B1 registers again, the HSS of network B alerts the SC whose address it kept (TS 23.204 6.5b). TS 29.338 5.3.1.2 has the alert carry the Destination-Host and the Destination-Realm of the SC. The HSS takes them from its `service_centres`, where the SC of network A has its name and the realm `ims.mnc001.mcc001.3gppnetwork.org`. That realm is not of network B, so the HSS sends the ALR to its DEA, the peer of a realm of network B that advertised the Relay Application Id, over the connection that the DEA opened. DEA-A brings the ALR to the SC over the connection that the SC opened to DEA-A, and the SC delivers again.

The DEA hides no topology. A relay must not change the Origin-Host (RFC 6733 6.3), and no 3GPP clause says which AVPs an agent that hides the topology rewrites, so the Diameter names of the SC, the HSS and the IP-SM-GW reach the other network. Their addresses do not, since only the DEAs are on the link. The IBCFs still hide the names of the nodes in SIP.

## A conference across the border

An IBCF does not always replace the Contact. TS 24.229 5.10.5 has it pass on as they came the Contact of a GRUU, and a Contact with a feature tag that says what the far end can do with that URI. Its example is `isfocus`, the tag of a conference focus.

![The Contact with isfocus of the INVITE in which a conference focus invites UE B1 crosses the border as it came, and IBCF-B record-routes its inner name](figures/10-interconnect.conference.record-route.svg)

When network A's MMTel AS invites a user of network B as a focus, the Contact of the INVITE is the conference URI with `isfocus`. A participant keeps that URI to subscribe to the state of the conference (TS 24.147 5.3.1.3.2), and uses it to come back to the conference. So it has to reach the participant as it is. When the IBCF passes such a Contact on as it came, it record-routes its own URI, so that requests to the conference URI still go through it. That is the only Record-Route of the INVITE on the link.

The SUBSCRIBE outside a dialog that a participant tries first does not cross the border. IBCF-B answers 403 by local policy, and the participant subscribes again within the dialog of the conference session; TS 24.147 5.3.1.2 has it do so after a 403. A SUBSCRIBE outside a dialog creates a dialog of its own, which the IBCF would have to hold on both sides. This implementation does not have that part, so it does not let it cross.

## When an IBCF instance starts again

The two dialogs of a call are in the process of the IBCF instance that got its INVITE. When that process stops, the call stops with it, but the two sides do not know: each keeps its dialog, and the TrGW keeps the context. TS 24.229 5.10.2.2 step 2 and 5.10.3.2 step 2 have an IBCF that controls the transport plane save the Contact, CSeq and Record-Route of a call, so that it can release the session by itself.

Each IBCF instance puts such a record for each of its calls into its `Store`, under its own name. An instance that starts again under the same name reads its records before its UAs start, and ends them with this function.

[internal/ibcf/recovery.go](../../../internal/ibcf/recovery.go)

```go
func (b *IBCF) ReleaseLeftovers(records []CallRecord) {
	var wg sync.WaitGroup
	for _, r := range records {
		log := b.log.With("call_record", r.ID, "peer", r.Peer, "direction", string(r.Direction))
		log.Info("ending a call that an earlier process of this instance left")
		if r.Media != nil {
			b.releaseMedia(*r.Media, log)
		}
		for _, d := range []struct {
			s      side
			dialog *sip.Dialog
		}{{b.inside(), r.Home}, {b.outside(), r.PeerSide}} {
			if d.dialog == nil {
				continue
			}
			wg.Add(1)
			go func(s side, dialog sip.Dialog) {
				defer wg.Done()
				b.byeInLeftover(s, dialog)
			}(d.s, *d.dialog)
		}
		if err := b.store.DeleteCall(context.Background(), r.Instance, r.ID); err != nil {
			// The record stays for the next process of the instance,
			// whose BYEs get 481 and whose release finds no context.
			log.Warn("cannot remove the record of the ended call", "error", err.Error())
		}
	}
	wg.Wait()
}
```

For each record it releases the TrGW context, sends a BYE in each of the two dialogs (`r.Home` on the home network's side, `r.PeerSide` on the peer's), and deletes the record. `byeInLeftover` sets the CSeq of the BYE 65536 (`staleSeqGap`) above the value of the record, since the dialog may have moved on after the record was written; the far end takes a request whose CSeq is above the last one it saw (RFC 3261 12.2.2). The record of a call not answered yet has no dialogs, so only its context is released. The INVITE of that call gets no final response from the new process and times out. Each instance reads only its own records, so no instance searches the calls of the whole network.

A record lasts only as long as the `Store` that holds it. A node whose settings have a `store` section of kind `valkey` keeps its records there, and a recreated container reads them back. The two IBCFs of this setup have no `store` section, so their records are in the memory of the process. When IBCF-A is recreated during a call, the new process reads nothing and ends nothing: it answers the BYE of one side with 481, and TrGW-A keeps the context of that call.

## Conditions and outcomes

"A choice of this implementation" in the column of the basis is a decision of this implementation where the standard sets none or leaves it to local policy. "A simplification" has its reason in the table of "What this project simplifies" below.

| Condition | Node and function that decide | State | Result | Basis |
| --- | --- | --- | --- | --- |
| ENUM has no answer for a number in international form | S-CSCF (the ENUM after `globalNumber`) | Unchanged | 404 | In the standard the call leaves the IMS through a BGCF; this setup has none |
| The host of the Request-URI is the peer's domain, the setting `ibcf` is there, and no AS has put a Route of its own | S-CSCF (`exitIBCF`) | The S-CSCF is in Record-Route | The request goes out with the IBCF on top of Route | TS 24.229 5.4.3.2 steps 11, 12 and 13 |
| No setting `ibcf` | S-CSCF | Unchanged | The S-CSCF tries to send to network B's domain by itself, and the request reaches nothing | How the networks of this setup are joined |
| An optional method that the agreement does not list | IBCF (`ScreenMethod`) | The request goes no further | 405 with `Allow` | TS 29.165 Table 6.1. The form of the response is the local policy of TS 24.229 5.10.1, a choice of this implementation |
| No rule matches a number that does not start with `+`, and the agreement does not allow local numbers | IBCF (`NormalizeNumber`) | The request goes no further | 404 | The local policy of TS 24.229 5.10.1, a choice of this implementation |
| A stream in use has no speech codec left | IBCF (`FilterCodecs`) | The request goes no further | 488 | TS 29.165 7.1. No transcoding is a simplification |
| Every check of the agreement passes at the exit point | IBCF-A (`IBCF.prepare` removes its own Route, chooses the peer and applies `Border.ExitRequest`; `throughTrGW` makes the context in TrGW-A) | A context of the call in TrGW-A; a dialog with network A and one with network B | A new INVITE with `c=` set to 172.28.2.11 and IBCF-B in Route; IBCF-A does not record-route itself | TS 24.229 5.10.2.2 step 2B and NOTE 3, 6.7.1.4.1 |
| The source is in the `sources` of a peer, and no Route is left once the IBCF removes its own | IBCF-B (`IBCF.prepare` chooses the peer by `sources`, applies `Border.EntryRequest`, then removes the Route; `throughTrGW` makes the context in TrGW-B) | A context of the call in TrGW-B; a dialog | A new INVITE to the I-CSCF of the settings | TS 24.229 5.10.3.2 steps 1C and 4 |
| The source is in the `sources` of no peer | The SIP stack of the IBCF (`IBCF.Screen`) | No transaction, nothing kept; counted as discarded | No answer at all, for retransmissions too | A choice of this implementation |
| The Request-URI is a SIP URI with `user=phone`, its number starts with `+`, and it is no GRUU | I-CSCF (`telURIOf`) | Unchanged | The Request-URI becomes a tel URI before the LIR | TS 24.229 5.3.2.1 item 1 b |
| A TrGW did not take an SDP | IBCF | Unchanged | That SDP is not passed across the border | TS 24.229 6.7.1.4.1 |
| The Contact is a GRUU, or has a feature tag such as the `isfocus` of a conference focus | IBCF | The IBCF is in Record-Route | The Contact is passed on as it came | TS 24.229 5.10.5 |
| A SUBSCRIBE to the conference URI outside a dialog | IBCF-B | Unchanged | 403; the participant subscribes again within the dialog | Local policy, a simplification. Subscribing again is TS 24.147 5.3.1.2 |
| The recipient's number is in a number range of another network | SC (`routeTo`) | Unchanged | An SRR with the realm and no Destination-Host goes to the DEA of the home network; the TFR goes through the DEA too | TS 29.338 5.3.1.1.2, TS 23.003 19.2 |
| The recipient's number is in no range | SC (`routeTo`) | Unchanged | The short message is refused | The number ranges are a simplification |
| A request reaches a DEA | DEA (`Relay.relay`, `RoutingTable.Lookup`) | The request kept pending under the Hop-by-Hop Identifier sent to the next peer; a Route-Record added | To a connected Destination-Host if there is one, otherwise by the order of the routing table | RFC 6733 6.1.5, 6.1.6, 6.1.9 |
| An SRR comes from a node other than the user's IP-SM-GW | HSS | Unchanged | The SRR is forwarded to that IP-SM-GW | TS 29.338 5.3.1.1.3, TS 23.204 6.4 NOTE 1 |
| UE B1 answers the short message with 480 | IP-SM-GW-B and HSS-B | The address of the SC of network A in the message waiting data of UE B1 | DIAMETER_ERROR_ABSENT_USER to the TFR; an ALR when UE B1 registers again | TS 23.204 6.5a step 17, 6.5b, TS 29.338 5.3.1.2 |
| An instance that starts again under the same name can read the records of its calls from its `Store` | IBCF (`ReleaseLeftovers`) | The records are deleted | The TrGW contexts are released, and a BYE goes in each of the two dialogs | TS 24.229 5.10.2.2 step 2, 5.10.3.2 step 2 |
| No `store` section, so the records are only in the memory of the process | IBCF | The new process has no records | 481 to the BYE of one side; TrGW-A keeps the context | The settings of this setup |

## What this project simplifies

The main simplifications that touch this chapter. Each of them has a `SIMPLIFIED:` comment in the code.

| Where | What is left out | Why |
| --- | --- | --- |
| IBCF | Only the non-roaming II-NNI. A REGISTER does not cross (405) | Roaming is outside the scope of this project |
| IBCF | Of the requests outside a dialog, only INVITE and MESSAGE cross. SUBSCRIBE gets 403 | The part that holds the dialog of such a SUBSCRIBE on both sides is not built |
| IBCF | No charging data, and no session timer asked for by the IBCF | The nodes of this project make no charging records |
| The border | No transcoding | It needs codecs in the TrGW, and the nodes neither encode nor decode AMR |
| The border | IPv4 only, and only the first audio stream goes through the TrGW | Both networks are IPv4 only, and a UE offers one audio stream |
| Ix | The TrGW is driven over the HTTP control API of the media relay, not over H.248 | It is the relay that the P-CSCF drives with the same API |
| DEA | The DEA hides no topology: the Diameter names of the nodes behind it reach the other network | A relay must not change the Origin-Host, and no 3GPP clause says how an agent hides the topology |
| SC | The network of a number comes from the number ranges of the SC alone, with no number portability | The numbers of the two networks do not overlap, and none moves |
| IBCF | The records of an instance that never comes back stay in the `Store`, with their TrGW contexts | Instances come back under the same name |

## What the tests check

The explanation in this chapter was checked against the following code and tests. Each test was run and passes as a Go test of this repository.

- `TestOriginatingCallToAnotherNetworkLeavesThroughTheIBCF` and `TestHomeNetworkCallsStayInside` in `internal/scscf/session_test.go`. A number for which ENUM gives a peer's domain, and a SIP URI of that domain, go to the IBCF on top of Route while the S-CSCF still record-routes; calls to a number and to a node of the home network do not go through the IBCF.
- `TestCallToANumberInASIPURIGoesOnAsATelURI` in `internal/icscf/icscf_test.go`. The I-CSCF turns a number that a peer sent in a SIP URI with `user=phone` into a tel URI before it asks the HSS, and the S-CSCF gets the tel URI.
- `TestCallAcrossTheBorder` in `internal/ibcf/network_test.go`. It runs two networks in one process, and checks that each dialog of a call across the border has its own Call-ID, that neither network gets anything that names the inside of the other, that the SDP of each side names its own TrGW, and that the BYE releases both TrGW contexts. Its network has no MMTel AS, so its call has three dialogs.
- `TestTrustedPeerGetsTheAssertedIdentity` in `internal/ibcf/network_test.go`. Towards a trusted peer the header fields of the trust domain cross, and P-Charging-Function-Addresses crosses towards no one.
- `TestMismatchedProfiles` in `internal/ibcf/network_test.go`. With mismatched agreements, the MESSAGE is refused with 405, the codecs with 488 and the number with 404; with the adjusted agreements they get through.
- `TestRequestFromNoPeerIsDiscarded` in `internal/ibcf/network_test.go`. An INVITE from a host outside every agreement, its retransmission, a CANCEL, an ACK and a MESSAGE get nothing back, and nothing enters network A.
- `TestMessageAcrossTheBorder` in `internal/ibcf/network_test.go`. A MESSAGE that the agreement allows crosses the border, with no TrGW.
- `TestShortMessageFromAnotherNetworkThroughTheDEAs` in `internal/ipsmgw/othernetwork_test.go`. It joins the HSS and the IP-SM-GW of the recipient's network to the SC of the sender's network over two DEAs, in one process. The SRR reaches the HSS with the realm of TS 23.003 19.2 and the Route-Records of the SC and the DEA of the sender's network, the HSS forwards it to the IP-SM-GW, and the TFR comes through the DEA with an MT Correlation ID in place of the IMSI. After a 480 both reports of the absent user reach the HSS, the alert reaches the SC through the DEAs, and the second delivery ends with a status report of TP-ST 0.
- `TestTheSCReachesAnotherNetworkThroughTheDEAs` in `cmd/ims/sc_interconnect_test.go`. The SC of the sc role sends both SRRs to its DEA with the realm of the other network and no Destination-Host, and the TFR through the DEAs to the IP-SM-GW by its name.
- `TestRoutingTableLookup` and `TestARelaySendsARequestToTheConnectedDestinationHost` in `internal/diameter/relay_test.go`, and `TestRealm` and `TestNetworkOf` in `internal/smsc/networks_test.go`. The order of the routes of a DEA, the Destination-Host before the table, the realm of an MCC and an MNC, and the longest number range.
- `TestConferenceFocusAcrossTheBorder` in `internal/ibcf/focus_test.go`. The IBCF of network B answers a SUBSCRIBE to the conference URI outside the dialog with 403.
- `TestRestartedInstanceEndsTheCallsItLeft` in `internal/ibcf/network_test.go`. An instance that starts again under the same name releases the TrGW contexts of the calls that its earlier process left, and sends a BYE in their two dialogs, with a `Store` in the process and with a `Store` on a shared store.
- `TestScreenMethod`, `TestFilterCodecs` and `TestNormalizeNumber` in `internal/interconnect`. The checks of the method, the codecs and the numbers, one by one.

The figures are diagrams drawn from the guide's account of this setup, not captures.

## Seeing it in the guides and slides

To see the same flow in real captures, the guide has the steps in ["Run it"](../../guide/en/interconnect.md#run-it) and ["What each capture shows"](../../guide/en/interconnect.md#what-each-capture-shows). How to change the agreements and make them disagree is in ["When the profiles do not match"](../../guide/en/interconnect.md#when-the-profiles-do-not-match). In the slides, the scenes of [the deck on interconnection](../../../slides/decks/en/10-interconnect.md) from "A call from network A to network B" to "A conference across the border" go one step at a time, in nearly the same order as this chapter. The short message for a recipient who takes none is in ["When the recipient takes no short message"](../../guide/en/interconnect.md#when-the-recipient-takes-no-short-message).

The next chapter starts the advanced part. That a deregistration arriving late does not erase a newer registration was shown in the intermediate chapter [Why a late deregistration does not remove a newer registration](registration-stale-deregistration.md), as the comparison of Call-ID and CSeq. The first advanced chapter builds on it and looks at design decisions: where that comparison applies, how the deadline for accepting an answer to a challenge is kept apart from the time a record is kept, the order in which the HSS and subscribers are told, and the lock per user. [Registration order and expiry](design-registration-order.md)
