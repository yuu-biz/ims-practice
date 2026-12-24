# Connect two IMS networks

[日本語](../ja/interconnect.md)

> In the example call from network A to network B, the INVITE on the interconnect runs from one IBCF to the other. The audio from the same call crosses between the two TrGWs.

This guide joins two IMS networks of two operators and follows a call, a call back and short messages in both directions between them. On the border of each network sit an IBCF, which handles the SIP, a TrGW, which relays the media, and a Diameter Edge Agent (DEA), which relays the Diameter that the short messages take between the networks. The guide shows what each of them changes in the messages, what each network sees of the other in its capture, and what happens when the agreements of the two operators do not match.

The guide follows these editions: TS 24.229 V20.1.0, TS 29.165 V20.0.0 (the II-NNI), TS 23.204 V19.1.0 and TS 24.341 V19.0.0 (SMS over IP), TS 23.040 V20.0.0, TS 29.338 V19.3.0 (S6c and SGd), TS 23.003 V20.1.0, GSMA IR.88 v28.0 (the Diameter between networks), TS 32.409 V19.0.0 (performance measurements), TS 24.147 V19.0.0 (conferences), RFC 3261, RFC 3312, RFC 3966 and RFC 6733. Clause numbers below refer to those editions.

## Before you start

- You have read [Follow a voice call through the IMS](call.md), [Follow a short message through the IMS](sms.md) and [Supplementary services with the MMTel AS](mmtel.md). This guide reuses what they show, and every INVITE of network A still goes through its MMTel AS.
- The abbreviations are explained in the [glossary](../../glossary.md).

## The two networks

Network A is the network of `compose.yaml`, the home network of the other guides. Network B, the peer network, is a second IMS of another operator: the same image with other settings, another domain, other numbers and other subscribers. `deploy/interconnect/compose.yaml` adds it on top of `compose.yaml`, which stays as it is. Every service of network B ends in `-b`, so `scscf-b` is its S-CSCF and `scscf` network A's, and the node files of the two networks are in `deploy/interconnect/a` and `deploy/interconnect/b`.

```text
       network A (ims0)                link (nni0)                network B (ims1)
     172.28.0.0/24                   172.28.2.0/24               172.28.1.0/24

 UE A1  P-CSCF  S-CSCF            .10         .20               I-CSCF  S-CSCF  P-CSCF  UE B1
   |      |       |    IBCF-A  ---------- Ici ----------  IBCF-B    |       |       |      |
   |      |       |-----(.90)                                (.90)--|       |       |      |
   |     AGW            TrGW-A ---------- Izi ----------  TrGW-B                          |
   |    (.50)-----------(.91) .11                    .21  (.91)---------------------------|
   |
  IP-SM-GW  SC         DEA-A  -------- Diameter --------  DEA-B    HSS  SC  IP-SM-GW
   (.70)   (.71)-------(.92) .12                    .22  (.92)------(.10)(.71) (.70)
```

Only the IBCFs, the TrGWs and the DEAs are on the link between the networks, `nni0`. A node inside network A cannot reach a node inside network B at all; everything goes through the border. Each bridge has a capture of its own: `captures/ims-*.pcap` for network A, `captures/b/ims-*.pcap` for network B and `captures/nni/ims-*.pcap` for the link.

| Node | Network A | Network B |
| --- | --- | --- |
| Domain | `ims.mnc001.mcc001.3gppnetwork.org` (test PLMN 001/01) | `ims.mnc002.mcc001.3gppnetwork.org` (test PLMN 001/02) |
| UE 1 | UE A1, 172.28.0.100, `+1-202-555-0101` | UE B1, 172.28.1.100, `+1-202-555-0151` |
| UE 2 | UE A2, 172.28.0.101, `+1-202-555-0102` | UE B2, 172.28.1.101, `+1-202-555-0152` |
| P-CSCF | 172.28.0.40, with the media relay at 172.28.0.50 | 172.28.1.40, no media relay |
| I-CSCF | 172.28.0.20 | 172.28.1.20 |
| S-CSCF | 172.28.0.30 | 172.28.1.30 |
| MMTel AS | 172.28.0.75 | none |
| IP-SM-GW | 172.28.0.70 | 172.28.1.70 |
| SC | 172.28.0.71, `+12025550100` | 172.28.1.71, `+12025550150` |
| HSS | 172.28.0.10 | 172.28.1.10 |
| DNS | 172.28.0.2 | 172.28.1.2 |
| IBCF | IBCF-A: 172.28.0.90 inside, 172.28.2.10 on the link | IBCF-B: 172.28.1.90 inside, 172.28.2.20 on the link |
| TrGW | TrGW-A: 172.28.0.91 inside, 172.28.2.11 on the link | TrGW-B: 172.28.1.91 inside, 172.28.2.21 on the link |
| DEA | DEA-A: 172.28.0.92 inside, 172.28.2.12 on the link, `dea.epc.mnc001.mcc001.3gppnetwork.org` | DEA-B: 172.28.1.92 inside, 172.28.2.22 on the link, `dea.epc.mnc002.mcc001.3gppnetwork.org` |

Network B is kept as small as the scenarios allow. It has no MMTel AS, no EPC with its PCRF, no media relay at its P-CSCF and no Lab. All numbers are in the 555-0100 to 555-0199 range that the North American Numbering Plan keeps for fiction, and all keys are test values.

## What the IBCF and the TrGW do

TS 29.165 calls the interface between two IMS networks the II-NNI. It has two reference points (TS 29.165 5.1): Ici between the IBCFs, for the SIP, and Izi between the TrGWs, for the media. Inside its own network the IBCF talks to the CSCFs over Mx, and the reference point towards its TrGW is Ix (TS 29.165 3.2).

An IBCF has two sides. In this project it is a **B2BUA** (TS 24.229 5.10.5, TS 29.165 5.2.1) with a user agent on each side: the internal one listens on the address in its own network, and the external one on the address on the link. A request that reaches the internal side leaves the network, and the IBCF is its **exit point** (TS 24.229 5.10.2). A request that reaches the external side enters the network, and the IBCF is its **entry point** (5.10.3). The IBCF ends the request in a dialog with the side it came from, and sends a new request in a dialog of its own with the other side. Each dialog has its own Call-ID, tags, CSeq, Via and Contact. What the IBCF copies from one dialog to the other is decided by the agreement with the other network, the **interconnect profile** of this project:

- it removes the header fields that must not leave the trust domain (TS 24.229 4.4),
- it screens the methods, the option tags and the header fields (5.10.6),
- it writes the numbers in the form that the agreement asks for (TS 29.165 8.1),
- it takes the codecs that the other network does not take out of the SDP (TS 29.165 7.1),
- and it puts the media through its TrGW, whose address it writes into the SDP (TS 24.229 6.7.1.4.1).

Nothing that routes a message inside one network belongs to the dialog with the other network: the Via, Route, Record-Route and Contact of the nodes of network A, and its Call-IDs and tags, never reach network B. That is how the B2BUA hides the topology of its network. TS 24.229 5.10.4 describes another way, for an IBCF that passes the requests on as a proxy: it seals those entries into encrypted tokens. A B2BUA has nothing to seal. The one Contact that does cross as it came is that of a GRUU (a URI that reaches one device of a user) or a conference focus (see "A conference across the border").

The TrGW is the media relay of the `agw` role again, on both networks. Its `core` termination faces its own network, and its `access` termination the TrGW of the other network. TS 29.165 3.2 names the reference point between the IBCF and the TrGW Ix, whose protocol is H.248 (TS 29.238). In this project the IBCF drives the relay over the same HTTP control API, with the same client, that the P-CSCF uses for its media relay. The operations carry the names of the H.248 commands: Add reserves a context with a termination on each side, Modify tells a termination where its side takes the media, and Subtract releases the context (the `TrGW` interface in `internal/ibcf/trgw.go`). The relay writes one address for both terminations, so the IBCF shows the TrGW's address in each network in the SDP of that side, with the port that the relay chose.

Neither termination of the TrGW **latches**: each sends where the latest SDP of its side says, not to the source of the packets it receives. On the P-CSCF's media relay, the termination towards the UE latches, since a UE may be behind a NAT that its SDP does not show. At the border, the standard sets the destinations by the SDP: the IBCF, as the IMS-ALG, gives the TrGW the addresses of the SDP as the destinations (TS 29.162 9.1.1.2), and when a later SDP of a side moves its media to another address or port, the binding in the TrGW follows (9.1.3). The protocol between the IBCF and the TrGW has no way to ask for latching: its H.248 profile leaves out the package of H.248.37 that carries latching (TS 29.238 Tables 5.14.1.1 and 5.14.2.1). In this project, the IBCF sends the TrGW a `Modify` with the new address for each such SDP, and the media relay, which does not latch on these terminations, sends there. The test `TestTrGWPeerSendsToTheNewAddressOfThePeer` in `internal/ibcf/relay_trgw_test.go` moves the media of the peer this way.

The two dialogs of a call live in the IBCF process that took the INVITE. Each IBCF instance writes its own name in the Contact of its dialogs, so the later requests of the call come back to it, while a new call may go to any instance of the network. So that several instances can share the work, the IBCF keeps nothing in a table of all calls: each instance keeps a record of each of its calls under its own name.

## Run it

`scripts/e2e-interconnect.sh` does everything in this guide and checks it in the three captures. To run the steps by hand:

1. Start both networks:

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml up -d --build
   ```

   The IBCFs log `"msg":"IBCF ready"` with their two URIs and the name of their peer network.

2. In one terminal, let UE B1 wait for a call. The UE simulator takes the settings of network B as flags:

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue-b1 answer \
     -domain ims.mnc002.mcc001.3gppnetwork.org \
     -impi 001020000000001@ims.mnc002.mcc001.3gppnetwork.org \
     -impu sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org \
     -password test-password-b1 \
     -pcscf 172.28.1.40:5060 -pcscf-uri sip:pcscf.ims.mnc002.mcc001.3gppnetwork.org:5060
   ```

3. In another terminal, call it from UE A1 by its number:

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue call tel:+12025550151
   ```

   UE A1 logs `183`, `180` and `200`, then `"msg":"call answered"` with the media relay of network A, `172.28.0.50`, as the far end. UE B1 logs `"msg":"media negotiated"` with TrGW-B, `172.28.1.91`, as the far end. Neither UE learns an address of the other network.

4. To call back, let UE A2 wait (`run --rm ue2 answer -impi 001010000000002@... -impu sip:+12025550102@... -password test-password-2`) and call `tel:+12025550102` from UE B1 with the flags of step 2.

5. To send a short message, keep UE B1 registered (`run --rm ue-b1 register` with the flags of step 2) and send one from UE A1:

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue sms -status-report +12025550151 "Hello UE-B1"
   ```

   UE A1 logs `"msg":"status report"` with `"status":0`: UE B1 received it.

6. To send one back, stop UE B1's registration of step 5, keep UE A1 registered (`run --rm ue register`) and send from UE B1 with the flags of step 2 and `-sc +12025550150`, the number of the SC of network B:

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue-b1 sms <flags of step 2> -sc +12025550150 -status-report +12025550101 "Hello UE-A1"
   ```

   UE B1 sends from a registration of its own. With a second one still there, the status report could go to that one instead.

7. To see a short message wait for UE B1, first stop the UE A1 registration of step 6, so that two `ue` services never run at once. Then run UE B1 as a phone that stays up, with its control API, and stop it taking short messages:

   ```sh
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run -d --name ue-b1 ue-b1 serve -control 0.0.0.0:8090 <flags of step 2>
   docker exec ue-b1 ue ctl sms-availability off
   docker compose -f compose.yaml -f deploy/interconnect/compose.yaml run --rm ue sms +12025550151 "Are you back yet?"
   ```

   UE B1 answers the short message with 480, and the SC of network A keeps it. `docker exec ue-b1 ue ctl sms-availability on` and then `docker exec ue-b1 ue ctl register` bring it to UE B1 ([When the recipient takes no short message](#when-the-recipient-takes-no-short-message)). `docker rm -f ue-b1` ends that UE.

## A call from network A to network B

```text
UE A1  P-CSCF  S-CSCF  MMTel  DNS-A  IBCF-A ║ IBCF-B  I-CSCF  HSS-B  S-CSCF  P-CSCF  UE B1
  |INVITE |      |       |      |      |    ║   |       |       |       |       |      |
  |------>|----->|------>| (1)  |      |    ║   |       |       |       |       |      |
  |       |      |<------|      |      |    ║   |       |       |       |       |      |
  |       |      | ENUM (2)     |      |    ║   |       |       |       |       |      |
  |       |      |------------->|      |    ║   |       |       |       |       |      |
  |       |      |   INVITE (3) |      |    ║   |       |       |       |       |      |
  |       |      |-------------------->|    ║   |       |       |       |       |      |
  |       |      |       |      |      |  INVITE (4)    |       |       |       |      |
  |       |      |       |      |      |=============>|(5)     |       |       |      |
  |       |      |       |      |      |    ║   |------>| LIR (6)       |       |      |
  |       |      |       |      |      |    ║   |       |<----->|       |       |      |
  |       |      |       |      |      |    ║   |       |-------------->|------>|----->|
  |       |      |       |      |      |    ║   |       |       |  183  |       | (7)  |
  |       |      |       |      |      |    ║   |<------|<--------------|<------|<-----|
  |<------|<-----|<------|<-----------------|<=============|      |       |       |      |
  | PRACK, 180, PRACK, 200, ACK (8): in each of four dialogs, A1-AS, AS-IBCF-A, IBCF-A-IBCF-B, IBCF-B-B1 |
  |<=================== RTP: AGW, TrGW-A, TrGW-B (9) ===================================>|
```

The double line marks the interconnect, `nni0`. The Call-ID of the INVITE crossing it does not appear in a capture at either UE. It belongs to the dialog between IBCF-A and IBCF-B.

The call has four dialogs: UE A1 and the MMTel AS, the MMTel AS and IBCF-A, IBCF-A and IBCF-B, and IBCF-B and UE B1. The MMTel AS and each IBCF are B2BUAs: each ends one dialog and starts the next with a Call-ID of its own. The P-CSCF, the S-CSCF and the I-CSCF are proxies and keep the dialog they pass on. Network B has no AS in the path of this call, so its side adds no dialog.

### 1. UE A1 calls a number

UE A1 sends the INVITE to `tel:+12025550151` as in any call. The P-CSCF passes it to the S-CSCF, which sends it to the MMTel AS by the iFC of the originating case, and the AS sends it back (see the MMTel guide). Nothing so far knows that the number is in another network.

### 2. ENUM finds network B

Once no AS is left, the S-CSCF translates the number with ENUM (TS 24.229 5.4.3.2 step 10). The DNS of network A holds a zone for network B's numbers, `5.1.0.5.5.5.2.0.2.1.e164.arpa`, and answers `1.5.1.0.5.5.5.2.0.2.1.e164.arpa` with:

```text
NAPTR 10 100 "u" "E2U+sip" "!^.*$!sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone!" .
```

The result is the global number in a SIP URI of network B's domain with `user=phone`, the form that every non-roaming II-NNI supports (TS 29.165 8.1). The record names the number, not the private identity of the subscriber, which network B keeps to itself.

### 3. The S-CSCF sends the call to IBCF-A

The domain is not network A's. TS 24.229 5.4.3.2 step 11 has the S-CSCF send a request whose destination needs the interconnect functions through an IBCF of its own network, and step 12 puts the IBCF on top of Route when the network hides its topology. The `ibcf` setting of the S-CSCF names it (`deploy/interconnect/a/scscf.yaml`):

```text
INVITE sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone SIP/2.0
Route: <sip:ibcf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
Record-Route: <sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>
```

The S-CSCF still record-routes (step 13), so the requests of the dialog come back through it. Without an `ibcf` setting, the S-CSCF would send the request to network B's domain itself, which it cannot reach.

### 4. IBCF-A: the exit point

IBCF-A takes the request on its internal side, as the UAS of a dialog with network A, and does the steps of TS 24.229 5.10.2.2:

- It removes its own URI from the top of Route (step 1A).
- It finds the peer network from the host of the Request-URI, and with it the profile `deploy/interconnect/profiles/network-b.yaml`.
- It applies the profile (the sections below) to a copy of the request: the trust domain, the header rules, the numbers and the codecs. P-Charging-Function-Addresses goes (step 9).
- It reserves a context in TrGW-A, tells the `core` termination where network A takes the media (the media relay, 172.28.0.50), and writes the address of the other termination, 172.28.2.11, into the SDP: in `c=` and `o=` (TS 24.229 6.7.1.4.1).
- It sends a new INVITE from its external side, as the UAC of a dialog with network B: a new Call-ID and From tag, its own Via and Contact, CSeq 1, and IBCF-B, the entry point that its profile names, in Route (5.10.2.2 NOTE 3). The new INVITE carries the header fields of the copy that do not belong to one dialog, the body, and the Supported and Session-Expires of the caller.

It does not record-route (step 2B): the later requests of the call reach it as the far end of each dialog. The one exception is a Contact that it passes on as it came (see "A conference across the border"). An INVITE with SDP is longer than 1300 bytes, so it goes over TCP (RFC 3261 18.1.1, which TS 24.229 4.2A points to).

### 5. IBCF-B: the entry point

IBCF-B takes the request on its external side. It tells the peer by the address the request came from, 172.28.2.10, which its profile for network A lists. It applies the profile `deploy/interconnect/profiles/network-a.yaml`, removes its own URI from Route (TS 24.229 5.10.3.2 step 1C), and, with no Route left, sends a new INVITE in a dialog of its own to its preconfigured I-CSCF (step 4). It puts the media through TrGW-B in the same way: the SDP that network B gets points at 172.28.1.91.

### 6. The I-CSCF of network B finds the callee

The Request-URI is a SIP URI with a global number and `user=phone`. The HSS knows UE B1 by its tel URI, not by that SIP URI, so the I-CSCF replaces the Request-URI with `tel:+12025550151` (TS 24.229 5.3.2.1 item 1 b) before it asks the HSS with an LIR. The S-CSCF of network B gets the tel URI, and the call reaches UE B1 through the P-CSCF of network B as any call does.

### 7. The answer comes back

UE B1 answers with a reliable 183 that has the SDP answer. Each IBCF passes it on as a 183 of its own in its other dialog, with the header fields that the profile lets across: IBCF-B gives TrGW-B the address of UE B1 and writes 172.28.2.21 into the SDP; IBCF-A gives TrGW-A the address 172.28.2.21 and writes 172.28.0.91 into the SDP for network A.

### 8. The rest of the call

Each dialog has its own PRACKs, ACK and BYE. An IBCF acknowledges a reliable response of the callee's side once the caller's side has acknowledged its copy, so the PRACKs still go from end to end (RFC 3262).

It copies a provisional response reliably only when the response came reliably and the caller's INVITE offered 100rel. One that came without 100rel is copied without it too: its SDP is no answer, and a reliable copy would have the caller take it for the answer and leave the answer in the 2xx unread (RFC 3261 13.2.1). RFC 3262 3 leaves the choice to the UAS, which the IBCF is in the caller's dialog. A caller that offered no 100rel gets every copy unreliably and takes its answer from the 2xx alone, so when the callee's answer went in a reliable 183 and its 200 carries none, the 200 that the IBCF sends that caller carries the answer of the 183 (`TestAnUnreliable183IsCopiedUnreliably` and `TestThe2xxCarriesTheAnswerThatTheCallerGotUnreliably` in `internal/b2bua`).

A PRACK, an UPDATE or a re-INVITE with SDP goes through the TrGW like the INVITE (see "When the TrGW does not take an SDP"). When one side hangs up, the IBCF answers the BYE in that dialog and sends a BYE of its own in the other, with the same Reason (RFC 3326). It does the same when one dialog fails, for instance when the far end answers a request with 481 (RFC 3261 12.2.1.2). Then it releases the TrGW context.

The INVITE that an IBCF sends may fork beyond it: several UEs of one user may answer it, each with an early dialog of its own (RFC 3261 13.2.2.4). The IBCF is one UAS to the caller's side, and a UAS gives all its responses to a request one To tag (8.2.6.2), so the caller has one early dialog with the IBCF however many the other side has. The caller takes the first session description of that dialog as the answer and ignores any later one (13.2.1). The IBCF therefore passes on the session description of the first dialog that sent one, and the responses of the other dialogs without theirs, which it keeps for each dialog.

All this lasts while that first dialog does: once a 199 has ended it (RFC 6228), the next session description that answers the caller's offer goes to the caller as it comes, since with preconditions its UAS alerts its user only once the caller has confirmed its resources, which needs that answer (RFC 3312). The caller never sees that 199, as its one early dialog with the IBCF goes on, so a caller that already has an answer to its offer keeps it and ignores this next session description (13.2.1); the IBCF counts it as the one the caller has, and sends no offer of its own for that dialog when it answers.

When a dialog answers with its 200, the IBCF points the TrGW at that dialog, from the SDP of the 200 or the last one that dialog sent. The 200 of another dialog than the one whose session description the caller got reaches the caller without its SDP. When no reliable provisional response has carried the answer, as when the first dialog sent its session description in a 183 without 100rel, the 200 still has to carry it (13.2.1), and carries the answer of the first dialog again (`TestAnswerAfterAnUnreliableSessionOfAnotherEarlyDialog` in `internal/b2bua`).

When the dialog that answered is not the one whose session description the caller got, the IBCF also offers the caller the session of the dialog that answered, once the caller has acknowledged the 200: in an UPDATE when the caller's INVITE listed UPDATE in its Allow (RFC 3311), and otherwise in a re-INVITE (RFC 3261 14.1). Without that offer the caller's media would stay on the codec that the first dialog chose. The offer keeps the `o=` line of the session description that the caller got, with the version one up (RFC 3264 8), and its SDP goes through the TrGW like any other.

After an INVITE without an offer, the 200 of that dialog carries the offer of its UAS, and the caller's answer then goes to that UAS in the ACK (13.2.2.4). An offer that crosses one of the caller gets a 491 (Request Pending) and goes again a little later, three times in all (14.1). The tests of `internal/ibcf` show both cases (`TestForkBeyondTheBorder`); no scenario of the script forks.

### 9. The media

The RTP goes from UE A1 to the media relay of network A, to TrGW-A, over the link to TrGW-B, and to UE B1. The script checks that UE B1 received the same PCMU payloads that UE A1 sent.

The call back from UE B1 to UE A2 is the same with the roles of the networks swapped: ENUM in network B gives `sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org;user=phone`, the S-CSCF of network B sends it to IBCF-B, and the I-CSCF of network A turns it into `tel:+12025550102`. In network A the call then visits the MMTel AS of UE A2, in the terminating case.

## What each capture shows

| Capture | What is there | What must not be there |
| --- | --- | --- |
| `captures/ims-*.pcap` (network A) | ENUM for network B's number, the INVITE from the S-CSCF to IBCF-A with the IBCF in Route, and the messages of network B as IBCF-A passes them on; the SRRs, TFRs and RDRs of the SC to DEA-A, and what DEA-A brings from network B | Any address of 172.28.1.0/24, and any host name of a node of network B in SIP and SDP |
| `captures/nni/ims-*.pcap` (the link) | Only the two IBCFs, the two TrGWs and the two DEAs: one Via and a Contact with the external name of an IBCF, Call-IDs of the IBCFs' own, SDP with the addresses of the TrGWs on the link, RTP between the TrGWs, and the S6c and SGd between the DEAs, with the TPDU in the SM-RP-UI of each TFR | Any address of either network's inside, in Diameter too, any host name of their nodes in SIP and SDP, any identity made from an IMSI of network A, and any Record-Route |
| `captures/b/ims-*.pcap` (network B) | The INVITE from IBCF-B to the I-CSCF and on, the tel URI, the SDP with TrGW-B; the requests of the SC of network A from DEA-B, and the SRR that the HSS forwards to the IP-SM-GW | Any address of 172.28.0.0/24, any host name of a node of network A in SIP and SDP, and any identity made from an IMSI of network A |

These checks show the topology hiding: the capture of the peer network has no internal address of the home network. The script looks for the addresses in the IP headers and anywhere in the frames, as text and, in Diameter, as the four octets of an address, and for the names `pcscf`, `scscf`, `icscf`, `mmtel`, `agw`, `ipsmgw`, `hss`, `ibcf`, `trgw` and the others in front of the other network's domain in SIP and SDP. It also looks in the SIP of network B's capture and of the link for a user part that begins with network A's IMSIs, and in their Diameter for the IMSIs of network A themselves, and finds none; it looks for those of network B in network A's capture and on the link the same way.

Some names of the home network do show in the peer network, and should: the domain itself, in the identities of the users, such as `sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org` in From and P-Asserted-Identity. The identities that cross are those of the users' numbers, which the peer network needs in order to call back. A number and a domain tell nothing of the nodes inside, and nothing of the IMSI.

The Diameter of the short messages carries the names of the nodes of the sender's network to the other network, and the reverse: the Origin-Host and the Session-Id of the SC, the Route-Records, the name of the IP-SM-GW in the SRA and in the TFR, and the name of the SC in the alert. A relay agent passes Origin-Host on as it came (RFC 6733 6.3), and the DEAs of this project replace no name. Their addresses do not cross, since only the DEAs connect to the other network. The script looks for the names of nodes in SIP and SDP alone for this reason ([What this project simplifies](#what-this-project-simplifies)). The IMSIs do not cross: the SRA and the TFR name the recipient by an MT Correlation ID, which begins with the same six digits as the IMSI and goes on with nine of its own (TS 23.040 3.2.7a).

## Three dialogs around the border in the captures

The call of UE A1 to UE B1 has four dialogs (see "A call from network A to network B"). This section and the script compare the three around the border, one in each capture: the INVITE from the S-CSCF to IBCF-A in the capture of network A, which is the second dialog and the MMTel AS made it; the INVITE on the link, the third; and the INVITE from IBCF-B to the I-CSCF in the capture of network B, the fourth. The first dialog, between UE A1 and the MMTel AS, is in the capture of network A as well. It does not cross the border, so the comparison leaves it out.

Open the capture of the link and look at the INVITE from 172.28.2.10. Its header fields, shortened:

```text
INVITE sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone SIP/2.0
Via: SIP/2.0/TCP ibcf.nni.mnc001.example.net:5060;branch=z9hG4bKW6NI6...;rport
Max-Forwards: 65
Route: <sip:ibcf.nni.mnc002.example.net:5060;lr>
From: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;tag=5MWO4Z6R4C
To: <tel:+12025550151>
Call-ID: FMZQJ3BZL2YI4ILP6CEIPAUT5Z
CSeq: 1 INVITE
Contact: <sip:ibcf.nni.mnc001.example.net:5060>
Supported: 100rel, timer, 199, precondition, replaces
```

- **Via.** One entry, IBCF-A's. Network A's nodes put their Via entries on the INVITE that reached IBCF-A, and that INVITE ended there.
- **Record-Route.** None. IBCF-A is the far end of this dialog, so the requests of network B reach it by its Contact.
- **Contact.** IBCF-A's external name. The PRACKs, the ACK and the BYE from network B go there.
- **Call-ID, From tag, CSeq.** IBCF-A's own. Compare the Call-ID with the INVITE from the S-CSCF to IBCF-A in the capture of network A, and with the INVITE from IBCF-B to the I-CSCF in the capture of network B: the three are different. The INVITE of UE A1 to the P-CSCF, also in the capture of network A, has a fourth Call-ID, that of the first dialog.
- **Max-Forwards.** IBCF-A took one hop away, as a proxy would (RFC 3261 16.6 step 3), so that a call that two networks send round in a loop still ends.
- **Supported.** UE A1's, as the profile left it, so that network B uses no extension that UE A1 does not take. `replaces` is among them: each IBCF names the dialog of its other side in a Replaces that it passes on (see "A conference across the border").

The INVITE that UE B1 receives has IBCF-B's internal name in Contact, `sip:ibcf.ims.mnc002.mcc001.3gppnetwork.org:5060`, with the feature tags that the caller's side had there (RFC 3840). Each UE talks only to the IBCF of its own network.

## A conference across the border

Not every Contact is replaced. TS 24.229 5.10.5 has the IBCF pass a Contact on as it came when it is a GRUU, or when it has a feature tag that tells what the far end can do at that URI. Its example is `isfocus`, the tag of a conference focus: the URI in that Contact is the conference URI, which a participant stores and subscribes to (TS 24.147 5.3.1.3.2), and with which it rejoins the conference (the NOTE of 5.10.5). When the IBCF passes such a Contact on, it puts its own URI in Record-Route, so that the requests of the far end, sent to the conference URI, still come to it.

The IBCF stays a B2BUA all the same. Take a focus in network A that invites a user of network B. The focus sends the INVITE on behalf of the conference URI, a PSI that it hosts, to the S-CSCF of network A with `orig`. The S-CSCF serves the PSI with the profile of its PSI user from the HSS and routes the INVITE as a call of UE A1: ENUM gives the number a SIP URI of network B, so the INVITE leaves through IBCF-A ([How the focus invites a peer](mrf.md#how-the-focus-invites-a-peer)):

```text
focus (MMTel AS)  S-CSCF-A   IBCF-A ║ IBCF-B   UE B1
  | INVITE tel:+12025550151 |    ║   |        |
  | Route: <S-CSCF-A;lr;orig>    ║   |        |
  | Contact: <conf>;isfocus |    ║   |        |
  |---------------->|       |    ║   |        |  P-Asserted-Identity: <conf>, the PSI that the S-CSCF serves
  |                 |------>|==========>|------->|  Contact: <conf>;isfocus in each INVITE
  |                 |       | Record-Route:     |  Record-Route: IBCF-A on the link, IBCF-B in network B
  |                 |       |    ║   |        |
  |   SUBSCRIBE sip:conf (within the dialog)     |
  |<----------------|<------|<==========|<-------|
  |   NOTIFY        |       |    ║   |        |
  |---------------->|------>|==========>|------->|
```

- Each INVITE has the conference URI with `isfocus` in Contact: the one on the link and the one that UE B1 gets. UE B1 learns the URI of the conference it is in.
- Each IBCF puts its own name in Record-Route: IBCF-A its external name on the link, IBCF-B its internal name in network B. They are the only Record-Route on the link. Inside network A, S-CSCF-A record-routes too, so the requests within the dialog between IBCF-A and the focus pass it.
- A request of UE B1 within the dialog has the conference URI as its Request-URI and IBCF-B in Route. IBCF-B takes it in its dialog with network B, as it takes every request of a call, and sends a request of its own in its dialog with IBCF-A, to the conference URI again, and IBCF-A does the same towards the focus.
- The focus still sees IBCF-A's internal name as the Contact of UE B1's side: the Contact of UE B1 has no such tag, so IBCF-A replaces it.

The same holds the other way: when a focus answers with `isfocus` in the Contact of its 200, each IBCF passes that Contact on in its own 200 and puts itself in its Record-Route.

In the three-way session of GSMA IR.92 2.3.3, the focus's INVITE also carries a Replaces of the invited user's call with the UE that merges (TS 24.147 5.3.2.5.4), so that the user takes the new call in the place of that one. A Replaces names a dialog by its Call-ID and the tags of its two ends, as the UA that gets the INVITE has them: the to-tag is that UA's own tag (RFC 3891 3). Every B2BUA on the way has a dialog of its own on each side, with a Call-ID and tags of its own, so each one names in the Replaces the dialog of its other side, the one that its next hop knows. The MMTel AS does it for UE A1's call (TS 24.229 5.7.5.1), and each IBCF does it too: as an IMS-ALG, the IBCF correlates the dialog identifiers of its two dialogs (5.10.5). The IBCF finds the call by the dialog that the Replaces names in its `Store`, also when another instance of the IBCF holds the call, and sends the INVITE on with the dialog of the other side. UE B1 then finds its own dialog, takes the new call and ends the old one with a BYE.

```text
UE A1     MMTel AS (focus)   S-CSCF-A   IBCF-A ║ IBCF-B    UE B1
  | REFER: Refer-To B1 with Replaces of dialog 1      |          |
  |-------------->|               |         |  ║   |          |  dialog 1: UE A1 and the AS
  |               | INVITE with Replaces of dialog 2  |          |
  |               |-------------->|-------->|  ║   |          |  dialog 2: the AS and IBCF-A
  |               |               |         | INVITE with Replaces of dialog 3
  |               |               |         |=======>|          |  dialog 3: IBCF-A and IBCF-B, on the link
  |               |               |         |  ║   | INVITE with Replaces of dialog 4
  |               |               |         |  ║   |--------->|  dialog 4: IBCF-B and UE B1
  |               |               |         |  ║   |<---------|  200 OK: UE B1 takes the new call
  |               |               |         |  ║   |<---------|  BYE in dialog 4: the old call ends
```

Dialogs 1 to 4 all belong to the old call between UE A1 and UE B1, which has one dialog between each two of the UAs and B2BUAs on its way; the proxies of each network are left out of the picture. A Replaces that names no call of the IBCF goes on as it came, as TS 24.229 5.7.5.1 has an AS pass on one that names no dialog of its own: a B2BUA beyond the IBCF may hold that dialog. When no node does, the UA at the end answers 481 (Call/Transaction Does Not Exist) (RFC 3891 3). When the IBCF cannot read its `Store`, it cannot tell which, and answers the INVITE with 500 (Server Internal Error).

The script merges UE A1's calls with UE B1 and UE A2 this way. What you see:

- **The capture of network A.** The focus's INVITE from the S-CSCF to IBCF-A, with `isfocus` in Contact and a Replaces whose Call-ID is that of UE A1's call to UE B1 from the S-CSCF to IBCF-A: dialog 2.
- **The capture of the link.** The INVITE from IBCF-A to IBCF-B, whose Replaces has the Call-ID of the same call on the link instead: dialog 3.
- **The capture of network B.** The INVITE that reaches UE B1, whose Replaces has the Call-ID of UE B1's own call: dialog 4. UE B1 answers it with 200, and a BYE ends the old call.

A user of network B joins with an INVITE to the conference URI (TS 24.147 5.3.1.4.1), and a participant that has left comes back the same way. The script runs this after the merge: UE B1 leaves the conference and comes back by calling the conference URI, which the script reads from UE A1 (`ue ctl conference`). The INVITE is a request outside any dialog, a new call, which crosses as any call does: the P-CSCF and the S-CSCF of network B, IBCF-B, the link, IBCF-A. IBCF-A passes it to the I-CSCF of network A. The URI is in a subdomain of public service identities, so the I-CSCF asks the HSS nothing: it looks up the NAPTR and SRV records of `conf.ims.mnc001.mcc001.3gppnetwork.org` (RFC 3263) and sends the INVITE to the MMTel AS that they name (TS 24.229 5.3.2.1 step 3). The focus takes UE B1 in as it takes a user of its own network ([Coming back to the conference](mrf.md#coming-back-to-the-conference)), and answers with the conference URI and `isfocus` in Contact.

```text
UE B1   P-CSCF-B  S-CSCF-B  IBCF-B ║ IBCF-A   I-CSCF-A   DNS    MMTel AS (focus)
  | INVITE sip:conf-...@conf.ims.mnc001.mcc001.3gppnetwork.org     |
  |------->|-------->|------->|=========>|------->|        |        |
  |        |         |        |    ║     |        |------->|        |  NAPTR conf.ims.mnc001...
  |        |         |        |    ║     |        |<-------|        |  SRV _sip._udp.conf...: mmtel
  |        |         |        |    ║     |        |---------------->|  no LIR to the HSS
  |        |         |        |    ║     |        |<----------------|  200 OK, Contact: <conf>;isfocus
  |<-------|<--------|<-------|<=========|<-------|        |        |  Record-Route: IBCF-A on the link, IBCF-B in network B
```

What you see:

- **The capture of network B.** UE B1's INVITE to the conference URI, from the S-CSCF to IBCF-B, and the 200 that reaches UE B1 with the conference URI and `isfocus` in Contact and IBCF-B in Record-Route. When UE A1 leaves, the focus ends UE B1's call with a BYE.
- **The capture of the link.** The INVITE from IBCF-B to IBCF-A, and the 200 of IBCF-A with that Contact and its external name as the only Record-Route.
- **The capture of network A.** The INVITE from IBCF-A to the I-CSCF, the I-CSCF's NAPTR query for the subdomain and the SRV answer that names the MMTel AS, the INVITE from the I-CSCF to the AS and its 200. No LIR asks the HSS about the conference URI.

The IBCF hides nothing in that URI: what the focus writes there, the other network sees. The MMTel AS of this project builds its conference URIs in a subdomain of the home domain, `conf.ims.mnc001.mcc001.3gppnetwork.org`, which is not the name of a node, and with no port, so a conference URI shows network B no name of a node of network A. The script checks each Contact with `isfocus` in the capture of network B and on the link: none names a node or has a port.

A participant first subscribes with a SUBSCRIBE to the conference URI outside the dialog (TS 24.147 5.3.1.2). That one does not cross: the IBCF of the participant's network answers it with 403 (Forbidden) itself, as 5.10.1 lets it reject a request by local policy ([What this project simplifies](#what-this-project-simplifies)). On a 403, TS 24.147 5.3.1.2 has the participant send its SUBSCRIBE within the dialog of the conference session instead, and that one crosses like any other request of a call, when the agreements allow SUBSCRIBE and NOTIFY. Without SUBSCRIBE in the agreement, the IBCF answers 405 (Method Not Allowed) to both, as to any method outside the agreement.

The tests of `internal/ibcf` run a focus's INVITE across the border in both directions, in one process (`TestConferenceFocusAcrossTheBorder`, `TestConferenceFocusAnswersAcrossTheBorder`). `TestConferenceInvitesAUserOfAnotherNetwork` in `internal/mmtel` runs the focus of this project and the S-CSCF of network A in one process, with a UA in the place of IBCF-A for the user of network B: UE A1 merges its call with that user and one with a user of network A, and the three hear one another.

`TestReplacesNamesTheDialogOfTheNextHop` in `internal/ibcf` sends an INVITE with Replaces through both IBCFs, through another instance of IBCF-A than the one that holds the call, and `TestAReplacesOfNoCallCrossesAsItCame` one whose Replaces names no call. `TestConferenceMergesAUserOfTheOtherNetwork` merges the calls through the IBCFs of both networks, with the conference AS of this project as the focus of network A: the user of network B takes the focus's call in the place of its call with network A's UE.

The IBCF does not read the conference state either. The NOTIFYs carry it in their body. TS 24.229 5.10.6.3 has the IBCF change the SDP when it translates the addresses of the media, and leaves any other body to local policy, with passing it on unchanged, removing it and rejecting the request as examples. The IBCF of this project passes every other body on unchanged, so the focus decides what network B sees. RFC 4575 5.7 has the focus make the key of each `<endpoint>`, and gives the Contact and a GRUU as examples. The Contact that the focus of network A has for a participant is the address of a UE of network A, or, for a participant of network B, the internal name of IBCF-A, which took the place of the participant's own. The MMTel AS of this project names each endpoint by a `urn:uuid:` URI instead, so the conference state shows network B no address and no node name of network A. `TestConferenceStateAcrossTheBorder` in `internal/ibcf` checks this with the conference AS of this project as the focus of network A.

## A request from no peer network

IBCF-A takes requests on its external side only from the addresses that its profile of network B lists (`sources` in `ibcf.yaml`). The script sends IBCF-A an INVITE and a MESSAGE from 172.28.2.99, a host on the link that is neither IBCF-B nor a TrGW. IBCF-A drops both without any answer: no 100 (Trying), no error response, nothing at all. A border answers nothing to a sender outside every agreement, so that the sender learns nothing about the network, not even that a SIP node listens there.

```text
host 172.28.2.99            IBCF-A ║ network A
  |  INVITE                    |   ║
  |--------------------------->| x ║   (dropped: no peer sends from 172.28.2.99)
  |  MESSAGE                   |   ║
  |--------------------------->| x ║
  |                            |   ║
  |  (nothing comes back)      |   ║   (nothing enters network A)
```

The SIP stack of IBCF-A asks the IBCF about each request that belongs to no transaction it has, before it does anything with the request (`IBCF.Screen`). For a request from no peer network the answer is no, and the stack drops it: it starts no transaction, sends no response, and does not hand the request on. This holds for every method, CANCEL and ACK too, and for each retransmission, since nothing of the first copy is kept. A request that belongs to a transaction the IBCF already let in, such as the retransmission of a peer's INVITE, is not asked about again.

What you see:

- **The capture of the link.** The INVITE and the MESSAGE from 172.28.2.99 to IBCF-A, and nothing back to 172.28.2.99 but the ARP reply with IBCF-A's MAC address, which any host on the link gets (`ip.dst == 172.28.2.99` finds nothing). **Statistics > Flow Graph** draws each request as an arrow with no answer.
- **The capture of network A.** Nothing of the host: no request with its From, `+12025550198`.
- **The log of IBCF-A.** For each request, `"msg":"discarded a request from an address of no peer network"` with the method, the source and the Call-ID, and then the line of the SIP stack, `"msg":"dropped request that the screen refused"`.

A request from a peer that the border turns away gets a response, such as the 405 of a method outside the agreement: the peer is inside the agreement, and the response tells it what went wrong. TS 24.229 5.10.1 lets an IBCF reject a request with a 4xx response by local policy. TS 24.229 has a similar rule for the P-CSCF (5.2.6.3.2A): a request other than REGISTER that maps to no IP association of a UE is dropped without a 100 (Trying).

## When an IBCF instance starts again

The two dialogs of a call live in the process of the IBCF instance that took its INVITE. When that process stops, its calls stop with it, but their parties do not know: each keeps its dialog, and the TrGW keeps the context of the call. TS 24.229 5.10.2.2 step 2 and 5.10.3.2 step 2 have an IBCF that controls the transport plane save the Contact, CSeq and Record-Route of a call, so that it can release the session by itself (5.10.2.4, 5.10.3.4).

Each IBCF instance keeps such a record of each of its calls in its `Store`, under its own name: the TrGW context, and the two dialogs once the call is answered. It writes the dialogs again after each request within the call, since TS 24.229 5.10.2.3 and 5.10.3.3 have it save the Contact and CSeq of each one: a re-INVITE or an UPDATE can move a party to another Contact (RFC 3261 12.2). When an instance starts again under the same name, it reads its own records first. For each one it releases the TrGW context and sends a BYE in each of the two dialogs, with a CSeq well above the one of the record, since the dialog may have gone on after the record was written (RFC 3261 12.2.2). The IBCF logs `"msg":"ending a call that an earlier process of this instance left"` for each.

The records of one instance are under its name, so an instance reads only its own, once, when it starts: there is no search through the calls of the whole network. Each answered call is also under each of its two dialogs, and an INVITE with a Replaces has an instance read that one record by the dialog that the Replaces names, whichever instance holds the call (see "A conference across the border").

The records last only as long as the `Store` that holds them. A node whose configuration has a `store` section of kind `valkey` gives its IBCF an `ibcfstore.Store`, which keeps the records in that Valkey server: each record under `ibcf:call:<instance>:<ID>`, the IDs of the calls of an instance in the sorted set `ibcf:call-ids:<instance>`, and the instance and ID of the call that has a dialog under `ibcf:dialog:<Call-ID>:<local tag>:<remote tag>`, after the `prefix` of the section. `<instance>` is the host of the IBCF's URI in the home network. A call that starts or ends adds or removes only its own ID in the sorted set, so the calls of one instance never contend for a single list of them. A recreated IBCF container reads the sorted set from the server one page at a time, reads the record of each ID in it, and ends the calls of the process that stopped as above.

The new process reads its records before its UAs start. When it cannot read them, it does not start: an instance that took calls without its records would never end the calls of its earlier process. The node then logs `"msg":"node failed"` with an error that begins `ibcf: cannot read the calls that an earlier process of <instance> left`, and stops. Start it again once the store answers. In a network with several IBCF instances, the others take the new calls meanwhile.

A node without a `store` section keeps the records in the memory of its process (`ibcf.MemoryStore`), and they go with the process. The IBCF nodes of the networks of this guide have no `store` section, so a recreated IBCF container starts with an empty `Store`, reads nothing and ends nothing. If you recreate IBCF-A during a call:

- IBCF-A logs no `"msg":"ending a call that an earlier process of this instance left"`.
- A request of a party within that call, such as the BYE when UE A1 hangs up, gets 481 (Call/Transaction Does Not Exist) from the new process, which knows no such dialog (RFC 3261 12.2.2). The party on the other side of IBCF-A gets no BYE.
- TrGW-A keeps the context of the call reserved: nothing releases it.

The tests of `internal/ibcf` show the release itself. In `TestRestartedInstanceEndsTheCallsItLeft`, the first process of an instance holds a call across the border and stops without ending it; the next one sends a BYE in both dialogs and releases the TrGW contexts. It runs twice: with a `Store` in the program that the processes share, and with each process on an `ibcfstore.Store` of its own over a shared store, in place of the Valkey server. `TestRestartedInstanceEndsACallAtItsNewTarget` shows the BYE going to the Contact that a re-INVITE moved the party to.

## A re-INVITE within the call

A party changes the session of a call it is in with a re-INVITE: UE A1 puts the call on hold (TS 24.610), or moves its media to another port. Each IBCF on the way relays that re-INVITE like any request within the call, and every response to it, not the final one alone.

The far end may answer the offer in a reliable 183 and wait for the resources of the new session to be reserved before it changes anything (RFC 3312, TS 24.229 6.1.4.2 item b). The 183, the PRACK that acknowledges it and the UPDATE that tells that the resources are reserved then all cross both IBCFs, each as a message of its own dialog:

```text
 UE A1         IBCF-A          IBCF-B          UE B1
 |  re-INVITE: offer, Require: precondition     |
 |------------->|  re-INVITE     |              |
 |              |===============>|  re-INVITE   |
 |              |                |------------->|
 |              |                |  183: answer, Require: 100rel, RSeq
 |              |  183: RSeq     |<-------------|
 |              |<===============|              |
 |  183: RSeq   |                |              |
 |<-------------|                |              |
 |  PRACK: RAck |                |              |
 |------------->|                |              |
 |  200         |                |              |
 |<-------------|  PRACK: RAck   |              |
 |              |===============>|              |
 |              |  200           |              |
 |              |<===============|  PRACK: RAck |
 |              |                |------------->|
 |              |                |  200         |
 |              |                |<-------------|
 |  UPDATE: the resources are reserved          |
 |------------->|  UPDATE        |              |
 |              |===============>|  UPDATE      |
 |              |                |------------->|
 |              |                |  200: answer |
 |              |  200: answer   |<-------------|
 |              |<===============|              |
 |  200: answer |                |              |
 |<-------------|                |              |
 |              |                |  200: the re-INVITE
 |              |  200           |<-------------|
 |              |<===============|              |
 |  200         |                |              |
 |<-------------|                |              |
 |  ACK         |                |              |
 |------------->|  ACK           |              |
 |              |===============>|  ACK         |
 |              |                |------------->|
```

- **Each 183 belongs to the dialog it goes in**, with an RSeq of that dialog, and so does the PRACK that acknowledges it. The IBCF acknowledges the 183 of its other leg with a PRACK of its own, once the side that sent the re-INVITE has acknowledged its copy, so the PRACKs go from end to end as they would without the IBCF (RFC 3262 4). Each IBCF answers a PRACK without a body with 200 at once, as a UA does, and then sends its own on: a 200 that waited for the one of the far end would have the side retransmit its PRACK meanwhile (RFC 3261 17.1.2.2). The RAck of each PRACK names the RSeq and the CSeq of its own dialog (RFC 3262 7.2). A new offer that a side puts in its PRACK goes on in that PRACK (RFC 3262 5), through the TrGW like any other SDP.
- **A reliable copy for a reliable response only.** The IBCF copies a provisional response reliably when it came reliably and the re-INVITE offered 100rel. One that came without 100rel is copied without it too, even where the re-INVITE offered it: the session description in such a response is no answer, and a reliable copy would have the side that sent the re-INVITE take it for the answer and leave the answer that follows unread (RFC 3261 13.2.1). RFC 3262 3 leaves the choice to the UAS, which the IBCF is in that dialog. The SDP of such a response still goes through the TrGW, since the side that sent it may receive media there from now on.
- **The answer went in the 183, so the 200 to the re-INVITE carries none** (RFC 3261 13.2.1, RFC 3262 5). A side that offered no 100rel got its copy unreliably, and takes the session description of the 2xx alone: the 200 that the IBCF sends it carries the answer of the reliable 183 instead of the empty body of the 200 that came.
- **The re-INVITE does not hold its own PRACK and UPDATE up.** The IBCF sends the requests of one side on in the order they came, each once the one before has its response, so that the far end never gets them the other way round (RFC 3261 12.2.2). A re-INVITE has its final response only at the end of this flow, so the requests after it may go as soon as the far end has answered it with a reliable provisional response that the IBCF copies reliably: the PRACK of that copy and the UPDATE after it would otherwise wait for the final response, and the far end has the re-INVITE by then, with the CSeq that the IBCF gave it. Without such a response the re-INVITE keeps its turn up to its final response, and up to the ACK when its 2xx carries an offer.
- **No PRACK, no re-INVITE.** When the side that sent the re-INVITE does not acknowledge a reliable 183 within 64\*T1, 32 seconds, the IBCF ends the re-INVITE with 500, as RFC 3262 3 has a UAS do. The 183 of the other leg then gets no PRACK either, and the far end ends its own re-INVITE the same way, 32 seconds after it sent that 183. An error response of the far end does not wait for that PRACK: RFC 3262 3 lets a UAS send a final response other than 2xx before it, and the IBCF passes it on at once.
- **A CANCEL for the re-INVITE crosses as well.** UE A1 may give the change up before it has the answer, because the resources of the new session could not be reserved, and cancel its re-INVITE (RFC 3261 9.1, TS 24.229 6.1.4.2 item b). The IBCF answers that CANCEL with 200 and cancels the re-INVITE of its other dialog with a CANCEL of its own, carrying the Reason of the one it got (RFC 3261 9.2, RFC 3326 2). A CANCEL goes out only once a provisional response to the request it cancels has come (RFC 3261 9.1), so one that reaches the IBCF while its own re-INVITE still waits for the first response of the far end goes as soon as that response arrives.
- **The far end chooses the final response of a cancelled re-INVITE**, and the IBCF invents none. Only the far end can tell whether it has made the change of the session already. It answers 487 (Request Terminated) when it has not, and the session stays as it was (RFC 3261 14.1); it answers 2xx when it has, even after a CANCEL (RFC 6141 3.3, 3.8). The IBCF passes either on, so the two sides stay on the same session. A 487 is a final response other than 2xx like any other, so the terminations of the TrGW go back the same way as after a refused offer, which the next section describes; `TestCancelledReInvitePutsTheTrGWBack` shows it.

In this run UE A1 cancels after the reliable 183 with the answer, and the 487 of UE B1 reaches UE A1:

```text
 UE A1         IBCF-A          IBCF-B          UE B1
 |  the reliable 183 with the answer and its PRACK have crossed
 |  CANCEL: Reason: SIP;cause=487               |
 |------------->|                |              |
 |  200: the CANCEL              |              |
 |<-------------|  CANCEL: Reason: SIP;cause=487
 |              |===============>|              |
 |              |  200: the CANCEL              |
 |              |<===============|  CANCEL: Reason: SIP;cause=487
 |              |                |------------->|
 |              |                |  200: the CANCEL
 |              |                |<-------------|
 |              |                |  487: the re-INVITE
 |              |  487           |<-------------|
 |              |<===============|              |
 |  487         |                |              |
 |<-------------|                |              |
 |  ACK         |                |              |
 |------------->|  ACK           |              |
 |              |===============>|  ACK         |
 |              |                |------------->|
```

The UEs of this project answer a re-INVITE with a final response alone and cancel none, so no capture of the scripts shows these flows. The tests of `internal/b2bua` run them in one process: `TestReliable183ToAReINVITECrossesBothLegs` for the reliable 183, its PRACK, the UPDATE and the 200, `TestAnUnreliable183ToAReINVITEIsCopiedUnreliably` and `TestAReINVITEWithout100relKeepsTheAnswerForThe2xx` for the two copies that do not go reliably, and `TestTheCancelOfARelayedReInviteReachesTheFarLeg`, `TestACancelledRelayedReInviteThatTheFarLegAnswersWith2xx` and `TestACancelledRelayedReInviteBeforeAnyAnswerGetsTheFarLegsFinalResponse` for the CANCEL and the final responses it may get. The MMTel AS relays all of it the same way (see [the supplementary services guide](mmtel.md)).

## When the TrGW does not take an SDP

Every SDP of a call goes through the TrGW: the offer of the INVITE, and each one after it, such as the offer of an UPDATE, that of the re-INVITE of a hold, or the SDP of a PRACK. For each one the IBCF tells the termination that faces the sending side where that side now receives, with a `Modify`, and then writes the address of the TrGW towards the other side into the SDP (TS 24.229 6.7.1.4.1, TS 29.162 9.1.1 and 9.1.3). When the `Modify` fails, the IBCF has no SDP of its own to pass on. The SDP that came names the address of the sending side: that of a node inside the network, or that of the TrGW of the other network. TS 24.229 5.10.6.3 has the IBCF modify the SDP according to 6.7.1 when the TrGW translates the addresses, and the IBCF cannot do that for this SDP, so it does not let the SDP cross. If it did, the other side would send its RTP straight to that address, past the TrGW, and network B would learn an address inside network A.

### An SDP in a request

A request with such an SDP goes no further, and the IBCF answers it itself with 500 (Server Internal Error, RFC 3261 21.5.1). An SDP that the IBCF cannot read at all gets 488 (Not Acceptable Here), as the border answers one, and the TrGW is not asked; that holds also for the first SDP of the call, which the border does not read when the profile lists no codecs. For the INVITE that starts the call, that is all: the caller gets 500 or 488, the other network gets no INVITE, and the IBCF releases any context that it reserved. For a request within the call, what happens next depends on what the TrGW answered.

**The TrGW turns the `Modify` down and changes nothing.** The call stays up:

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B
 | re-INVITE with a new SDP offer |                |
 |------------->|                 |                |
 |              | Modify: where UE A1 now receives |
 |              |---------------->|                |
 |              | error: nothing changed           |
 |              |<----------------|                |
 |  500         |                 |                |  the re-INVITE goes no further
 |<-------------|                 |                |
 |  ACK         |                 |                |
 |------------->|                 |                |
```

- **A final response other than 2xx leaves the session as it was before the request.** RFC 3261 14.1 says so for a re-INVITE, and RFC 3311 5.3 for an UPDATE. Only a 481, a 408 or no answer at all ends the dialog (RFC 3261 12.2.1.2), so the IBCF answers with none of them. The media goes on as the last offer and answer set it up, through the TrGW.
- **An IBCF on the way that passed the offer on puts its TrGW back.** When IBCF-B refuses the offer of UE A1, IBCF-A has told TrGW-A already to send where that offer said, as TS 29.162 9.1.1.2 lets it do on the offer. The 500 leaves UE A1 on the media of the last offer and answer, so IBCF-A has TrGW-A send there again with another `Modify`. The same holds for any final response other than 2xx, such as a 488 of UE B1, or a request that gets no answer. Neither TS 29.162 9.1.3 nor TS 24.229 6.7.1 names a procedure of its own for this; it follows from the session that RFC 3261 14.1 and RFC 3311 5.3 leave. When TrGW-A does not take that `Modify` either, its termination keeps sending where UE A1 no longer receives, and IBCF-A releases the call as below.
- **An answer in a provisional response that is not reliable puts two terminations back.** A far end may show its answer in a 183 that is not reliable, at another port, and then refuse the offer. The IBCF passes that 183 on and its SDP through the TrGW, since the far end may receive media at that port from now on, but the session description of such a response is no answer (RFC 3261 13.2.1): after the error response the session is the one of the last offer and answer. So the IBCF puts both terminations of the call back, the one that the offer moved and the one that the 183 moved.

  After an answer in a reliable 183, with preconditions or without, it puts both back too, where the offer and answer before the re-INVITE said: that offer and answer are done, yet the error leaves the session as it was before the re-INVITE (RFC 3261 14.1, RFC 6337 3.4). An answer with preconditions, as in a VoLTE call, only makes the new media ready (RFC 6141 3.3), and a far end that then answers 580 (Precondition Failure) because its network cannot reserve the resources (TS 24.229 6.1.4.3), or 487 after a CANCEL, has made no change. After an answer without preconditions the change counts as made (the same clause), and a UAS that follows that clause answers the re-INVITE with a 2xx; an error after it comes from a UAS that does not, or after messages that crossed (RFC 6141 3.7). Such an error asks in effect for the session to change back, which the UAC cannot refuse (RFC 6141 3.2), and the UAC then offers the session before the re-INVITE anew (RFC 6141 3.4), an offer that goes through the TrGW like any other. The IBCF follows the session that the error leaves. It cannot tell whether the UAS has gone back too, and that new offer brings a UAS that has not in line. A later reliable 183 at another port does not make a new answer: only the first SDP in a reliable response is the answer (RFC 6337 3.1.1), and the terminations go back from where that later 183 left them. `TestRejectedOfferAfterAPreviewGoesBackToTheLastOfferAndAnswer`, `TestRejectedOfferAfterAReliableAnswerGoesBack` and `TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt` show it.

  The same holds when an UPDATE within the re-INVITE has done an offer and answer before the error. The UPDATE with which a UE tells that its resources are reserved has preconditions, and carries nothing out either (RFC 3312 7, RFC 6141 3.3). One without preconditions, such as an UPDATE that moves the media again, has carried the change out, and the error after it comes, again, from a UAS that does not follow RFC 6141 3.3, or after messages that crossed. Either way the UAC has the session before the re-INVITE again, though offers and answers were done in between (RFC 6337 3.4). So each termination goes back from where it sends now, also one that only the UPDATE moved. `TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt` shows it. An UPDATE that still waits for its answer when the error passes has done nothing within the re-INVITE yet (RFC 3264 4), and its offerer is ready to receive both where it offered and where the last offer and answer said from the moment it sent the offer (RFC 3264 8.3.1), so the termination facing it may stay. It does stay, so that the TrGW matches the offer and answer that the IBCF keeps for the call when the 200 of the UPDATE comes: the error leaves that termination alone, and puts back the other one and that offer and answer. A 200 to the UPDATE that comes after the error then moves the other termination to its answer, and the IBCF keeps the offer and answer of the UPDATE; an error to it puts that termination back as well (RFC 3311 5.3). Where each party ends up after such a crossing is left to the new offer of the UAC (RFC 6141 3.5, 3.4). Letting the UPDATE stand is the choice of this implementation, not a rule of the RFC: a party may as well take the UPDATE as gone with the re-INVITE, and the parties may disagree until that new offer. `TestUPDATEAnsweredAfterTheErrorOfItsReINVITE` shows it.
- **An offer in a reliable 183 and its answer in the PRACK count too.** A far end may answer a re-INVITE without an offer with its offer in a reliable 183, and the PRACK then carries the answer (RFC 3262 5). When a later offer gets an error response, the IBCF puts the terminations back where that 183 and that PRACK said. When the re-INVITE itself fails before the PRACK has answered the offer, which RFC 3262 3 lets the far end do, no offer and answer is done (RFC 6141 3.3), and the termination that faces the far end goes back where the last offer and answer said. Once the PRACK has answered it, that offer and answer are done, and the error takes the session back to that before the re-INVITE all the same, as after an answer in a reliable 183 (RFC 3261 14.1, RFC 6141 3.1): both terminations go back where the offer and answer before the re-INVITE said. `TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack` and `TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack` show the two. The caller may have sent the PRACK with its answer before the error response reached it. When that PRACK reaches the IBCF before the IBCF has passed the error response on, it goes on to the callee, which still processes it (RFC 3262 3). Its SDP answers nothing: it names the TrGW, and the TrGW is told nothing. `TestPRACKAfterTheFailureOfItsReINVITEChangesNothing` shows it. When it comes after that, the IBCF, which is the UAS of that leg, answers it 200 itself. A far end may also answer an INVITE only in a 183 that is not reliable, and send its 200 without SDP, although RFC 3261 13.3.1.4 has that 200 carry the answer. The caller takes the first session description it gets as the answer and keeps it (RFC 3261 13.2.1, RFC 6337 3.1.1), so once the 200 has come, the IBCF counts that 183 as the answer. `TestRejectedOfferGoesBackToTheAnswerInAPRACK` and `TestRejectedOfferAfterAPreviewGoesBackToTheLastOfferAndAnswer` show the two.
- **The last offer and answer are those when the request fails.** The 2xx of a re-INVITE may cross an UPDATE of the other side, which is then turned down with 491 (RFC 6337 4.1). The session after that UPDATE is the one of the re-INVITE and its 2xx (RFC 3311 5.3), so the termination that the offer of the UPDATE moved goes back to the answer of that 2xx. `TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer` shows it.
- **An offer from network B**, such as that of an UPDATE of UE B1, takes the `Modify` of the termination that faces network B. The 500 then goes back to IBCF-B, which passes it on to UE B1, and UE A1 gets nothing.
- **The sending side may send the offer again later** (RFC 3261 21.5.1).
- **Which answers say that nothing changed.** The media relay carries out none of a request that it answers with an error, whether over its control API or in an H.248 Error descriptor. The one exception is an error that says that it has no such context or termination, which comes below.

When IBCF-B refuses the offer of a re-INVITE of UE A1, IBCF-A puts TrGW-A back:

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          TrGW-B
 | re-INVITE with a new SDP offer |                |               |
 |------------->| Modify: where UE A1 now receives |               |
 |              |---------------->|                |               |
 |              |  re-INVITE      |                |               |
 |              |=================================>| Modify        |
 |              |                 |                |-------------->|
 |              |                 |                | error: nothing changed
 |              |                 |                |<--------------|
 |              |  500            |                |               |
 |              |<=================================|               |
 |              | Modify: where UE A1 received before               |
 |              |---------------->|                |               |
 |  500         |                 |                |               |
 |<-------------|                 |                |               |
```

**The TrGW does not answer in time, or has lost the context.** The IBCF answers 500, and then releases the call:

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          UE B1
 | re-INVITE    |                 |                |               |
 |------------->| Modify          |                |               |
 |              |---------------->|                |               |
 |              | no answer in time, or no context |               |
 |  500         |                 |                |               |
 |<-------------|                 |                |               |
 |  BYE         |                 |                |               |
 |<-------------|  BYE            |                |               |
 |              |=================================>|  BYE          |
 |              |                 |                |-------------->|
 |              | Subtract        |                |               |  IBCF-B releases TrGW-B's context too
 |              |---------------->|                |               |
```

- **A TrGW that answers too late may have carried the `Modify` out.** Its termination would then send to the address of the SDP that UE A1 got 500 for, and UE A1 no longer takes media there. The IBCF cannot tell, so it ends the call.
- **A TrGW that has lost the context**, such as one that restarted without it, carries no media of the call any more, and would turn every later offer down in the same way.
- **TS 24.229 5.10.2.4 and 5.10.3.4** let an IBCF that controls the transport plane release a call by itself when the transport plane fails: it sends a BYE to each side, from what it saved of the two dialogs. The IBCF of the other network then ends its own dialogs and context as for any BYE. These clauses ask for no Reason in the BYEs, and the IBCF puts none there.
- **Before the call is answered** there is no dialog for a BYE yet. The caller gets 500 for its INVITE (RFC 3261 21.5.1), and the INVITE towards the other side is cancelled (RFC 3261 9.1). TS 24.229 5.10.2.4 and 5.10.3.4 speak of the BYEs only.

**The request is the PRACK of a reliable response of the callee.** The IBCF ends the INVITE, whatever the TrGW answered. The callee's reliable response would get no PRACK, and the callee would end the INVITE with a 5xx only once that response has waited 64*T1, 32 seconds, for its PRACK (RFC 3262 3). The PRACK of the caller matches the reliable response that the caller got, so the IBCF answers it 200 (RFC 3262 3), and then answers the INVITE 500 and sends the callee a CANCEL: RFC 6337 2.3 lets a UAS that cannot take what a PRACK carries end the INVITE with an error response. A PRACK with a new offer gets 500 instead of the 200, since a 200 to it would have to carry the answer (RFC 3262 5). A caller that requires 100rel gets every provisional response reliably (RFC 3262 3), the copy of one that the callee sent without 100rel among them. A PRACK with a new offer for such a copy goes on as an UPDATE (RFC 3311 5.1), and the IBCF refuses it as an UPDATE: the call may stay.

The tests of `internal/ibcf` run these flows in one process, with a TrGW that turns the `Modify` of one side down: `TestRejectedOfferPutsTheTrGWBack`, `TestRejectedOfferEndsTheCallWhenTheTrGWDoesNotGoBack`, `TestRefusedOfferOfTheINVITEIsRejected`, `TestRefusedOfferWithinTheCallIsRejected`, `TestOfferWithinTheCallEndsTheCallWhenTheTrGWMayHaveTakenIt`, `TestRefusedSDPOfAPRACKEndsTheINVITE` and `TestRefusedOfferOfAPRACKSentOnAsAnUPDATEKeepsTheCall`.

### An SDP in a response or an ACK

Nobody can turn a response or an ACK down, and the side that sent it has taken the session that its SDP describes already: it has answered an offer, or made one in a 2xx. The IBCF still does not pass that SDP on, for the reason above, so the call cannot go on, whatever the TrGW answered. The IBCF releases it, as above: once the call is answered with a BYE to each side, as TS 24.229 5.10.2.4 and 5.10.3.4 let it, and before that with the 500 and the CANCEL of RFC 3261. The response does not cross:

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          UE B1
 | INVITE       |                 |                |               |
 |------------->|=================================>|-------------->|
 |              |                 |                | 183 with the answer
 |              |<=================================|<--------------|
 |              | Modify: where TrGW-B receives    |               |
 |              |---------------->|                |               |
 |              | error           |                |               |
 |              |<----------------|                |               |
 |  500         |                 |                |               |  the 183 goes no further
 |<-------------|  CANCEL         |                |               |
 |              |=================================>|  CANCEL       |
 |              |                 |                |-------------->|
 |              | Subtract        |                |               |
 |              |---------------->|                |               |
```

- **A provisional response to the INVITE**, such as the reliable 183 with the answer: the caller gets 500 for its INVITE, and the INVITE towards the callee is cancelled.
- **The 200 of the INVITE**: the caller gets 500 in its place. The IBCF acknowledges the 200 and sends the callee a BYE.
- **The 2xx of a request within the call**: the request gets 500 in its place, and each side gets a BYE. A request from network B, such as an UPDATE of UE B1, reaches IBCF-A through IBCF-B, which may take the BYE of IBCF-A before the 500 that went ahead of it. IBCF-B then answers the UPDATE 487 (Request Terminated), as a request that the end of its dialog left pending (RFC 3261 15.1.2).
- **The answer in the ACK**, after an INVITE whose 200 carried the offer: the IBCF acknowledges the 200 without that answer, and sends each side a BYE. RFC 3261 13.2.2.4 asks a UAC that does not take the offer of a 2xx for a valid answer in the ACK, so the ACK carries an SDP that rejects every stream of the offer, in the same order and with port 0 (RFC 3264 6), and the BYE follows right after it.

An SDP in a response that the IBCF cannot read ends the call in the same way, such as an offer in the 183 or the 200 of an INVITE without one.

The tests `TestRefusedAnswerOfTheINVITEEndsTheCall`, `TestRefusedAnswerWithinTheCallEndsTheCall` and `TestRefusedAnswerInTheACKEndsTheCall` of `internal/ibcf` show these flows, for an SDP that enters a network and for one that leaves it. `TestUnreadableSDPOfTheINVITEIsRejected`, `TestUnreadableOfferInAResponseEndsTheCall` and `TestUnreadableSDPWithinTheCallGets488` show those for an SDP that the IBCF cannot read.

## Traffic statistics of the border

Each IBCF instance counts what it lets across and what it turns away, per peer network, for the operator. TS 32.409 4.11 has the IBCF count the sessions from and to other network domains and the 403 (Forbidden) responses for them; the counters below split them by peer, and count every other refusal too.

| Counter | Labels | What it counts |
| --- | --- | --- |
| `ims_ibcf_session_attempts_total` | `peer`, `direction` | Initial INVITEs that the IBCF sent on across the border (TS 32.409 4.11.1 and 4.11.3) |
| `ims_ibcf_session_failures_total` | `peer`, `direction`, `status` | Final responses other than 2xx that came back across the border to them, such as the 403 of 4.11.4 |
| `ims_ibcf_requests_rejected_total` | `peer`, `direction`, `method`, `status` | Requests that the IBCF answered itself instead of sending them on: the refusals of the profile (405, 420, 488, 404), the 403 to a SUBSCRIBE outside a dialog, the 504 when the other side does not answer, and the 404 to a request that leaves for no peer network, under the peer `other` |
| `ims_ibcf_requests_discarded_total` | `reason`, `method` | Requests dropped without any response, by reason: `unknown_source` for a request from an address of no peer network. The IBCF counts them when its SIP stack asks it whether a request may come in (`IBCF.Screen`). They have no response, so they do not count in the row above. |

`direction` is `exit` for a request that leaves the home network and `entry` for one that comes in. Every label has a fixed set of values: the names of the configured peers, the methods of TS 29.165 Table 6.1, and the status codes that the IBCF sends; anything else counts under `other`. The IBCF registers them in the `internal/metrics` registry that it is given, which writes them in the Prometheus text format. The IBCF nodes that Compose runs serve no such registry, so the counts stay inside their processes and you do not see them in the networks of this guide; the tests of `internal/ibcf` read them in the registry.

## The trust domain

The two operators have an agreement, so each network is in the other's trust domain (`trusted: true` in the profiles, TS 24.229 4.4.1). P-Asserted-Identity crosses the border: UE B1 learns who calls (4.4.2). P-Access-Network-Info and P-Charging-Vector cross too. P-Charging-Function-Addresses never crosses (5.10.2.2 step 9).

With `trusted: false`, the IBCF removes the header fields of TS 24.229 4.4 at the border: UE B1 would get the call without the caller's number. P-Charging-Vector goes as well (5.10.3.2), and the I-CSCF of the network that the call enters gives it a new icid-value (5.3.2.1). No scenario of the script uses it; try it by editing a profile.

## The profiles

The agreement of network A with network B is `deploy/interconnect/profiles/network-b.yaml`; that of network B with network A is `network-a.yaml`. TS 29.165 Annex C lists such choices as option items that two operators fill in; the fields are the ones the IBCF of this project uses.

| Field | What it decides | Reference |
| --- | --- | --- |
| `name`, `domain` | The peer network, and the host of a number that leaves as a SIP URI | TS 29.165 8.1 |
| `trusted` | Whether the peer is in the trust domain | TS 24.229 4.4 |
| `transports` | The transports to send with, preferred first | TS 29.165 6.2 |
| `methods` | The optional methods that the agreement allows, such as MESSAGE | TS 29.165 Table 6.1 |
| `option_tags` | `pass`, `remove` or `reject` for each option tag: `remove` takes the tag out of the requests that cross and out of everything that the IBCF itself sends the peer, and with `reject` the IBCF answers a request that requires the extension with 420 | TS 29.165 Table 6.1.3.1 (100rel item 18, precondition item 20), RFC 3261 8.2.2.3 |
| `headers` | The operator's rules to remove or rewrite header fields | TS 24.229 5.10.6.2 |
| `number_format`, `local_numbers`, `allow_local_numbers` | The form of the numbers, and how a local number becomes global | TS 29.165 8.1, RFC 3966 5.1.5 |
| `codecs` | The payload formats that the peer takes | TS 29.165 7.1 |

`IBCF_A_PROFILE` and `IBCF_B_PROFILE` pick another file for an IBCF. Compose then starts that IBCF again with it. The calls in progress through it are lost, since their dialogs were in the process that stopped and the new one has no record of them (see "When an IBCF instance starts again"), so change a profile between calls.

`deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` is an example in the style of a Japanese interconnect, after TTC JJ-90.30. It is not used by any scenario, and it shows the format of a profile, not the values of the standard ([TS 29.165, GSMA IR.95 and TTC](#ts-29165-gsma-ir95-and-ttc)).

## When the profiles do not match

These scenarios show agreements that do not match, a call that fails because of them, and an adjusted agreement with which it passes. The script runs these two. Before each command, set `C="docker compose -f compose.yaml -f deploy/interconnect/compose.yaml"`; UE B1 waits for a call, as in "Run it".

| Scenario | Mismatched profile | What happens | Adjusted profile |
| --- | --- | --- | --- |
| Codecs | `IBCF_B_PROFILE=network-a-amr-wb-only.yaml $C up -d ibcf-b` | Network B takes AMR-WB alone, and UE A1 offers PCMU. IBCF-B removes every speech codec from the offer and answers 488 (Not Acceptable Here) (TS 29.165 7.1). | `network-a.yaml`, which lists PCMU |
| Numbers | `IBCF_A_PROFILE=network-b-local-numbers.yaml $C up -d ibcf-a`, then `$C run --rm ue call "sip:2025550151;phone-context=+1@ims.mnc002.mcc001.3gppnetwork.org;user=phone"` | IBCF-A lets the local number cross as it is. Network B's profile allows only global numbers (TS 29.165 8.1), so IBCF-B rejects the INVITE with 404 (Not Found) by local policy (TS 24.229 5.10.1). | `network-b-global-numbers.yaml`: IBCF-A makes the number `+12025550151` before it leaves |

The failures come from the IBCFs, by the agreement, not from the UEs: compare the INVITE on the link with the one that reaches network B, or the 488 in the capture of the IBCF that sent it. A method that the agreement does not list gets 405 (Method Not Allowed) from the IBCF (TS 29.165 Table 6.1); no scenario of the script sends one, and `TestMismatchedProfiles` in `internal/ibcf` shows it for a MESSAGE.

The precondition mechanism is optional at the II-NNI too (TS 29.165 Table 6.1.3.1 item 20), and the operators agree on it (Table C.3.1.2). Whether a call uses it is decided by its two ends, not by the border: an INVITE that only lists `precondition` in Supported gets an answer without preconditions from a callee that lacks them (RFC 3312 11), and one that requires it gets 420 from that callee (RFC 3261 8.2.2.3). With `precondition: reject` in its profile, the IBCF answers that 420 itself, as the UAS of the caller's dialog. A profile cannot `remove` precondition: the tag would go, and the precondition attributes would stay in the SDP.

`remove` is for an extension that lives in the header fields alone, such as `100rel` or `timer`. The IBCF takes the tag out of each request that crosses the border, either way. It also keeps the tag out of what its own UA sends in the dialog with the peer: the Supported of the requests within the dialog and of its responses, and the Require of a reliable provisional response. And it reads the requests of the peer without the tag, so that it does not use the extension with the peer either: with `100rel: remove`, the 183 that the IBCF sends the peer is not reliable, and the peer sends no PRACK for it (RFC 3262 3). In the dialog with the home network, the IBCF uses the extension as before.

## Short messages across

A short message for a user of another network crosses the border in Diameter, not in SIP. The SC of the sender's network acts as the SMS-GMSC of TS 23.204 6.4: it asks the HSS of the recipient's network where to deliver over S6c, and hands the short message to the IP-SM-GW of that network over SGd. Both go through the Diameter Edge Agents (DEAs) of the two networks, the only Diameter nodes on the link ([The Diameter Edge Agent](#the-diameter-edge-agent)). The parts inside each network, between a UE and its IP-SM-GW and between the IP-SM-GW and its SC, are those of the [SMS guide](sms.md).

```text
UE A1  IP-SM-GW-A  SC-A   DEA-A  ║  DEA-B   HSS-B  IP-SM-GW-B   UE B1
  |MESSAGE |         |      |    ║    |       |        |          |
  |------->| OFR (1) |      |    ║    |       |        |          |
  |        |-------->|      |    ║    |       |        |          |
  | submit report    | SRR (2)   ║    |       |        |          |
  |<-------|<--------|----->|==========>| (3) |        |          |
  |        |         |      |    ║    |------>| SRR (4)|          |
  |        |         |      |    ║    |       |------->| (5)      |
  |        |         |  SRA, an MT Correlation ID (6)  |          |
  |        |         |<-----|<==========|<----|<-------|          |
  |        |         | TFR (7)   ║    |       |        |          |
  |        |         |----->|==========>|--------------->| (8)    |
  |        |         |      |    ║    |       |        | MESSAGE  |
  |        |         |      |    ║    |       |        |--------->|
  |        |         |      |    ║    |       |        |<---------|
  |        |         |  TFA (9)  ║    |       | delivery report   |
  |        |         |<-----|<==========|<---------------|        |
  | status report, TP-ST 0  ║    |       |        |          |
  |<-------|<--------|      |    ║    |       |        |          |
```

1. UE A1 submits the short message to its SC, as in the SMS guide: the IP-SM-GW of network A passes it on in an OFR. The SC checks that someone has the number before it takes the message (TS 23.040 8.2.2), with an SRR that goes the same way as the one of step 2, and UE A1 gets the submit report.
2. The SC finds the network of `+12025550151` in its `number_ranges` (`deploy/interconnect/a/sc.yaml`): the range `+1202555015` is network B, MCC 001 and MNC 02. It sends the SRR to DEA-A with the realm of TS 23.003 19.2 of network B, `epc.mnc002.mcc001.3gppnetwork.org`, in Destination-Realm, and no Destination-Host: it knows the MCC and the MNC of the recipient's network, not the name of its HSS (TS 29.338 5.3.1.1.2).
3. DEA-A has a route for that realm to DEA-B, and sends the SRR over the link. It adds a Route-Record of the SC, the peer the request came from, and gives the request a Hop-by-Hop Identifier of its own connection (RFC 6733 6.1.9).
4. DEA-B has a route for that realm and S6c to the HSS of network B, which processes `epc.mnc002.mcc001.3gppnetwork.org` beside its own domain.
5. The IP-SM-GW of network B is registered for UE B1, so the HSS forwards the SRR to it as a Diameter proxy (TS 29.338 5.3.1.1.3).
6. The IP-SM-GW knows UE B1 from its registration, and answers in place of the HSS: its own name as the serving node, and in User-Name an MT Correlation ID in place of the IMSI (TS 23.204 6.4 step 3c, TS 23.040 3.2.7a). The answer goes back the way the request came. The IMSI of UE B1 does not leave network B.
7. The SC sends the TFR to the IP-SM-GW that the SRA names: Destination-Host `ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`, Destination-Realm `ims.mnc002.mcc001.3gppnetwork.org`, and the MT Correlation ID in User-Name (TS 29.338 6.3.1.2). The SC has no connection to that node, so the TFR goes to DEA-A, which has a route for that realm to DEA-B.
8. That IP-SM-GW is connected to DEA-B, so DEA-B sends the TFR to it by its Destination-Host (RFC 6733 6.1.5). The IP-SM-GW finds UE B1 by the MT Correlation ID and delivers the SMS-DELIVER in a MESSAGE, as for a short message of its own network, with the SC of network A in the RP-OA. UE B1 logs `"msg":"sms received"` with `"from":"+12025550101"`.
9. UE B1's delivery report ends the delivery at the IP-SM-GW, which answers the TFA, and the TFA goes back through the DEAs. The SC of network A now knows that the short message arrived, and the status report to UE A1 says TP-ST 0, "short message received by the SME" (TS 23.040 9.2.3.15). The IP-SM-GW of network B reports the delivery to its own HSS, as in its own network.

In the capture of network A, the SRRs, the TFR and their answers are between the SC (172.28.0.71) and DEA-A (172.28.0.92). On the link they are between DEA-A (172.28.2.12) and DEA-B (172.28.2.22), with the TPDU in the SM-RP-UI of the TFR. In network B the SRR goes from DEA-B to the HSS, and from the HSS on to the IP-SM-GW with a Route-Record of DEA-B.

### The other way, from network B to network A

A short message from UE B1 to UE A1 takes the same steps with the networks swapped. UE B1 sends it to the SC of network B, `+12025550150` (`-sc +12025550150`), whose IP-SM-GW passes it on over SGd. The SC of network B finds `+12025550101` in the range `+120255501` of network A, and sends its SRR through DEA-B and DEA-A to the HSS of network A, in the realm `epc.mnc001.mcc001.3gppnetwork.org`. That HSS forwards it to the IP-SM-GW of network A, and the TFR reaches that IP-SM-GW through the DEAs. UE A1 logs `"msg":"sms received"` with `"from":"+12025550151"`, the RP-OA of the SMS-DELIVER is the SC of network B, `12025550150`, and the status report to UE B1 says TP-ST 0.

### When the recipient takes no short message

The script then has UE B1 stay registered and answer each short message with 480 (Temporarily Unavailable), and UE A1 send it one more. The short message waits at the SC of network A, and reaches UE B1 once it is back.

```text
 SC-A    DEA-A  ║  DEA-B   HSS-B  IP-SM-GW-B   UE B1
  | SRR, SRA, TFR as before ║    |        |          |
  |----->|==========>|------------------->| MESSAGE  |
  |      |  ║        |      |        |--------->|
  |      |  ║        |      |        |<---------| 480 (1)
  |  TFA, DIAMETER_ERROR_ABSENT_USER (2)  |          |
  |<-----|<==========|<-------------------|          |
  |      |  ║        |      | RDR (3) |          |
  |      |  ║        |      |<--------|          |
  | RDR (4)  ║       |      |        |          |
  |----->|==========>|----->|        |          |
  |      |  ║        |      |        | REGISTER (5)
  |      |  ║        |      | Ready-For-SM      |<---------|
  |      |  ║        |      |<--------|          |
  |      | ALR (6)   |      |        |          |
  |<-----|<==========|<-----|        |          |
  | SRR, SRA, TFR, TFA (7)   |        |          |
  |----->|==========>|------------------->|--------->|
```

1. The IP-SM-GW of network B delivers the MESSAGE, and UE B1 answers 480. That 480 stands in for the one that the network answers for a UE that a short message cannot reach: the S-CSCF answers 480 when no contact of the user is left to route to (TS 24.229 5.4.3.3 step 10). The IP-SM-GW sees the same 480 on the wire, and takes it for an absent subscriber. A UE that takes the MESSAGE and refuses the short message itself answers with an RP-ERROR in its delivery report instead: RP-Cause 22 is a full memory, which the UE's notification of memory ends ([SMS guide](sms.md)), and another cause is an error that no alert ends.
2. The IP-SM-GW answers the TFR with DIAMETER_ERROR_ABSENT_USER, which goes back through the DEAs. The SC of network A keeps the short message.
3. The IP-SM-GW of network B reports the absent user to its HSS with an RDR, SM-Delivery-Cause ABSENT_USER, and the SC address of the short message, `12025550100` (TS 23.204 6.5a step 17). The HSS writes that address in the message waiting data of UE B1 and sets UNRI.
4. The SC of network A reports the same failure, as an SMS-GMSC does (TS 29.338 5.2.3.2). Its RDR goes through the DEAs to the HSS of network B, in the realm `epc.mnc002.mcc001.3gppnetwork.org` as its SRR did. The HSS answers it and ignores what it says, since the IP-SM-GW has reported (TS 23.204 6.5a step 19).
5. UE B1 takes short messages again and registers again, which is all it does. The third-party REGISTER tells the IP-SM-GW of network B that UE B1 is back, and the IP-SM-GW tells the HSS with Ready-For-SM (TS 23.204 6.5b step 2), as in its own network.
6. The HSS of network B alerts the SC whose address is in the message waiting data. `service_centres` in `deploy/interconnect/b/hss.yaml` gives that address the name `sc.ims.mnc001.mcc001.3gppnetwork.org` and the realm `ims.mnc001.mcc001.3gppnetwork.org`, which is not of network B, so the ALR goes to DEA-B over the connection that DEA-B opened, with that name in Destination-Host and that realm in Destination-Realm (TS 29.338 5.3.1.2). DEA-B sends it to DEA-A, and DEA-A to the SC over the connection that the SC opened to it.
7. The SC delivers again: a new SRR, which the HSS forwards to the IP-SM-GW again, and a new TFR with the MT Correlation ID of that answer. UE B1 takes it this time.

`ue ctl sms-availability off` and `ue ctl register` are the two steps of UE B1 ("Run it" has them). The HSS of network B logs `"msg":"message waiting data"` with `"service_centres":["12025550100"]` and `"unri":true` after step 3, and logs the report of step 4 as one whose content it ignores.

`TestShortMessageFromAnotherNetworkThroughTheDEAs` in `internal/ipsmgw/othernetwork_test.go` runs these steps in one process, with the HSS and the IP-SM-GW of the recipient's network, the SC of the sender's network and the two DEAs on real Diameter connections. It checks the realm and the Route-Records of the SRR at the HSS, the forwarded SRR, the TFR through the DEA with an MT Correlation ID in place of the IMSI, both reports of the absent user, the alert through the DEAs, the second delivery, and the status report of TP-ST 0.

## The Diameter Edge Agent

Each network of this guide runs a Diameter Edge Agent (DEA), a node of the `dea` role: `dea-a` with `deploy/interconnect/a/dea.yaml` and `dea-b` with `deploy/interconnect/b/dea.yaml`. A DEA is a Diameter relay agent at the edge of its network, the one point where Diameter enters and leaves it towards other networks (GSMA IR.88 3.1.3.2). The Diameter nodes of the network that reach another network connect to it: the SC, which sends its requests for other networks through it, and the IP-SM-GW, which takes the TFRs of the SCs of other networks over that connection. The DEA connects to the HSS of its network and to the DEA of each other network. The two DEAs of this guide connect to each other directly over the link, the connectivity that GSMA IR.88 3.1.3.3 calls Bilateral Transport only, with no Diameter agent between the two DEAs. Each connects by the name that the other network publishes in its DNS on the link (`dea.nni.mnc002.example.net` for DEA-B). I-CSCF, S-CSCF and MMTel AS speak Cx and Sh to their HSS as before, not through the DEA: only the Diameter that leaves the network goes through it.

A relay reads the header and the routing AVPs of a request and nothing else (RFC 6733 2.8.1, 6.1.9), so one node relays S6c, SGd and any other application alike. In its CER and CEA it advertises the Relay Application Id, 0xffffffff, in place of any application, and the peer takes it to support all of them (RFC 6733 2.4). GSMA IR.88 3.1.3.4 has a relay advertise it towards other networks.

For each request the DEA decides in this order (`relay` in `internal/diameter/relay.go`):

1. Its own name in a Route-Record means that the request has come round: it answers DIAMETER_LOOP_DETECTED (RFC 6733 6.1.3).
2. A request for the DEA itself, by its Destination-Host, with neither Destination-Host nor Destination-Realm, or with the P bit clear, is for an application of the DEA, which has none: DIAMETER_APPLICATION_UNSUPPORTED (RFC 6733 3, 6.1.4).
3. A Destination-Host that is a peer connected to the DEA is the first next hop (RFC 6733 6.1.5). That is how a request reaches a node that another network knows by name, such as an IP-SM-GW that answered an SRR in its own name.
4. The routing table gives the next hops by the Destination-Realm and the Application Id: the route of the realm for the application, then the route of the realm for every application, then the default route (RFC 6733 2.7, 6.1.6). A realm that no route names gets DIAMETER_REALM_NOT_SERVED.
5. A next hop that is already in a Route-Record of the request, and one that advertised neither the application nor the Relay Application Id, is left out (RFC 6733 6.1.7, 2.7). When none is left, or none takes the request, the answer is DIAMETER_UNABLE_TO_DELIVER.

The request goes on as it came, with a Route-Record of the peer it came from after its AVPs, and with a Hop-by-Hop Identifier of the next connection. Its End-to-End Identifier, its Origin-Host and every other AVP, those of an application that the dictionary of the DEA lacks too, stay as the sender wrote them (RFC 6733 6.1.9, 6.3), an AVP whose data does not decode as the dictionary has it too.

A request with an AVP whose Length runs past the end of the message, or whose header is cut short, cannot go on whole, and the DEA answers it DIAMETER_INVALID_AVP_LENGTH, with a copy of the header of that AVP in a Failed-AVP (RFC 6733 7.1.5, 7.5).

The answer goes back to that peer with the Hop-by-Hop Identifier of the request, and with the Result-Code that the answering node wrote (RFC 6733 6.2.2).

When a next hop closes its connection before the answer comes, the request goes to the next one of the route with the T flag, since the next hop that went away may have taken it (RFC 6733 5.5.4).

A request whose next hop answers DIAMETER_TOO_BUSY goes to the next one of the route too, as RFC 6733 7.1.3 has a node send it to an alternate peer, but the DEA does not set the T flag for it: that answer is an error answer, and RFC 6733 3 forbids the T flag after one. When a next hop before it closed its connection without an answer, the request may have been taken already, and the next hops after the DIAMETER_TOO_BUSY get it with the T flag too. A request that came with the T flag keeps it on every next hop (RFC 6733 3). When no peer is left, the DIAMETER_TOO_BUSY goes back.

The DEA keeps the state of each transaction alone, the request it has sent on and the peer it came from, and keeps it in its process (RFC 6733 2.8.1). It waits for an answer longer than an SC waits for the answer to a TFR, which comes only once the UE has acknowledged the short message, so that the SC gives up first (`deaAnswerTimeout` in `cmd/ims/dea.go`). To run several DEAs, the peers on each side list them as several peers.

The configuration of DEA-A, `deploy/interconnect/a/dea.yaml`, has these sections. The peers are in the `diameter` section, and the routes name them by their `origin_host`. `external_listen` is the side towards the other networks ([The two sides of the DEA](#the-two-sides-of-the-dea)). A route without `peers` serves a realm whose nodes connect to the DEA, by the Destination-Host of each request alone. `applications` takes `cx`, `sh`, `rx`, `s6c` and `sgd`, and a route without it is for every application. A `default_route` with `peers` takes the requests that no route matches.

```yaml
node: dea-a
roles: [dea]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
diameter:
  origin_host: dea.epc.mnc001.mcc001.3gppnetwork.org
  origin_realm: epc.mnc001.mcc001.3gppnetwork.org
  listen: 172.28.0.92:3868
  peers:
    - {address: dea.nni.mnc002.example.net:3868, origin_host: dea.epc.mnc002.mcc001.3gppnetwork.org, kind: dea}
    - {address: hss.ims.mnc001.mcc001.3gppnetwork.org:3868, origin_host: hss.ims.mnc001.mcc001.3gppnetwork.org, kind: hss}
dea:
  external_listen: 172.28.2.12:3868
  routes:
    - realm: epc.mnc002.mcc001.3gppnetwork.org
      peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]
    - realm: ims.mnc002.mcc001.3gppnetwork.org
      peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]
    - realm: epc.mnc001.mcc001.3gppnetwork.org
      applications: [s6c]
      peers: [hss.ims.mnc001.mcc001.3gppnetwork.org]
    - realm: ims.mnc001.mcc001.3gppnetwork.org
      applications: [s6c, sgd]
```

The route of `epc.mnc001.mcc001.3gppnetwork.org` brings the HSS the requests of another network for its users. A node of another network that knows only the MCC and MNC of a user, from the number, names that realm in Destination-Realm (TS 29.338 5.3.1.1.2, TS 23.003 19.2), and GSMA IR.88 3.1.3.4 has the HSS handle every such realm of its subscribers. The HSS therefore processes that realm itself, beside the home network domain and its own Origin-Realm, and makes it from the MCC and MNC of `home_domain`, as TS 23.003 13.2 writes them there (`homeNetworkRealm` in `internal/config/roles.go`); a `home_domain` without them gives no such realm.

A request for any other realm, or one whose Destination-Host names another node, is not for the HSS (RFC 6733 6.1.4). The HSS is no agent, so it can neither forward nor route such a request (`LocalConsumption` in `internal/diameter/messages.go`). It answers one that names no Destination-Host with DIAMETER_REALM_NOT_SERVED, the answer for a realm that is not recognized, as the DEA does for a realm that no route names, and one whose Destination-Host names another node with DIAMETER_UNABLE_TO_DELIVER (RFC 6733 6.1, 7.1.3).

The route of `ims.mnc001.mcc001.3gppnetwork.org` has no `peers`: the TFR of the SC of network B names the IP-SM-GW of network A in Destination-Host, and the alert of the HSS of network B names the SC of network A, and both of these nodes connect to DEA-A. The names of DEA-A are in the realm `epc.mnc001.mcc001.3gppnetwork.org`, which the DNS of network A answers for (`deploy/interconnect/a/dns`), so that the HSS of network A takes DEA-A as a peer of a realm of its own network.

The alerts of the HSS to a Service Centre of another network go back through the DEA. The HSS finds a Service Centre by its number in `service_centres` of its configuration, and an entry for a Service Centre of another network gives the `realm` of that network as well, as in `deploy/interconnect/a/hss.yaml`:

```yaml
hss:
  service_centres:
    - address: "12025550100"
      hosts: [sc.ims.mnc001.mcc001.3gppnetwork.org]
    - address: "12025550150"
      hosts: [sc.ims.mnc002.mcc001.3gppnetwork.org]
      realm: ims.mnc002.mcc001.3gppnetwork.org
```

The Alert-Service-Centre names the Service Centre in Destination-Host and its realm in Destination-Realm, as for one of the home network (TS 29.338 5.3.1.2). For a realm that is not of the home network, the HSS sends it to the DEA, over the connection that the DEA opened, and the DEA relays it there by its realm and then by its Destination-Host. The HSS takes as the DEA a peer of a realm of the home network that advertised the Relay Application Id in its CER (`relays` in `internal/hss/s6c.go`). With no DEA connected to the instance of the HSS, no alert goes out, and the address stays in the message waiting data for the next return of the user. An entry without `realm` is for a Service Centre of the home network, which the HSS alerts over the connection that the Service Centre opened, as the [SMS guide](sms.md) shows.

A node of the `dea` role has no other Diameter role. The DEA counts the requests it gets and sends, and their answers, in `ims_diameter_requests_total` and `ims_diameter_answers_total` with `role="dea"`, at `/metrics` of the maintenance listener.

### The two sides of the DEA

The DEA listens on two sides, each on its address on one network: on `listen` of the `diameter` section, 172.28.0.92 on `ims0`, for the nodes of its network, and on `external_listen` of the `dea` section, 172.28.2.12 on `nni0`, for the DEAs of the other networks. A host on the link reaches the external side alone. RFC 6733 5.3 leaves it to the local policy of a node whether it takes the CER of a peer that it does not know. Each side of the DEA decides by the CER of each new connection (`deaSides` in `cmd/ims/dea.go`):

- The external side takes the peers of kind `dea` of the `diameter` section alone. The Origin-Host of the CER must be the `origin_host` of such a peer, and the connection must come from an address that the host of its `address` resolves to: 172.28.2.22 for `dea.nni.mnc002.example.net`. These are the static entries of the peer table (RFC 6733 2.6) that GSMA IR.88 3.1.3.4 recommends for the peers of other networks, and IR.88 6.5.2.4 has a DEA check the source address of such a peer against the network that its Origin-Host names. Without the check of the address, a host on the link could take the name of DEA-B while DEA-B is not connected.
- The internal side takes the nodes of the network, which the configuration of the DEA does not list: the SC and the IP-SM-GW connect to the DEA without being its peers. It refuses the Origin-Host of a peer of kind `dea`, which connects on the external side alone.

A side answers a CER that it does not take with a CEA of DIAMETER_UNKNOWN_PEER (3010), and closes the connection. RFC 6733 5.3 allows a node to discard such a CER without an answer too, and closes the connection either way; IR.88 6.5.2.4 asks for this answer. The peer gets no state machine and no entry, so no request goes to it or comes from it. DIAMETER_UNKNOWN_PEER is a protocol error, so the CEA has the E bit and holds the Origin-Host, the Origin-Realm and the Result-Code alone (RFC 6733 7.1.3, 7.2). The server of `internal/diameter` asks the policy of its side before it hands the connection to the state machine of the peer (`Admission` and `Server.handshake` in `internal/diameter/peer.go`). A server without a policy, such as that of the HSS, takes every peer. The check is part of the capabilities exchange of the base protocol, which opens every connection. Of the requests on a connection that it took, the DEA still checks nothing but their routing ([What this project simplifies](#what-this-project-simplifies)).

`external_listen` is required. Both listeners take an address and a port, not `0.0.0.0`, and the two addresses differ: a listener on every address would take the connections of the link on the internal side as well.

The script starts three hosts on the link that are not DEA-B, each a node of the `dea` role whose one peer is DEA-A: 172.28.2.96 with the name of a DEA of a third network, `dea.epc.mnc099.mcc001.3gppnetwork.org`, which has no agreement with network A; 172.28.2.97 with the name of the SC of network A; and 172.28.2.98 with the name of DEA-B.

```text
host 172.28.2.98                       DEA-A (172.28.2.12)  ║ network A
  |  CER, Origin-Host dea.epc.mnc002...  |                  ║
  |------------------------------------->|                  ║  (the name of DEA-B, not from 172.28.2.22)
  |  CEA, DIAMETER_UNKNOWN_PEER, E bit   |                  ║
  |<-------------------------------------|                  ║
  |  (DEA-A closes the connection)       |                  ║  (nothing enters network A)
```

What you see:

- **The capture of the link.** The CER of each host to 172.28.2.12, the CEA of DEA-A with Result-Code 3010 and the E bit (`diameter.flags.error == 1`), and the FIN of DEA-A after it. No other Diameter message goes between DEA-A and these hosts. Each host sends a new CER after every Tc, 30 s, for as long as it runs.
- **The capture of network A.** Nothing of these hosts.
- **The log of DEA-A.** For each CER, `"msg":"refused a CER from an unknown peer"` with the `peer` that the CER names, the `remote_addr` and the `reason`: `the Origin-Host is that of no DEA of another network in the configuration` for the first two hosts, and `the connection comes from 172.28.2.98, which is no address of dea.nni.mnc002.example.net` for the third. Then the CEA, `"command":"CEA"` with `"result_code":3010`. The connections of DEA-A with DEA-B stay open.

The IBCF answers nothing to a SIP request from an address of no peer network ([A request from no peer network](#a-request-from-no-peer-network)). The DEA answers the CER, as IR.88 6.5.2.4 asks, and takes nothing else from the host.

`TestTheSidesOfTheDEATakeTheirOwnPeers` and `TestTheDEARefusesUnknownPeersOnTheLink` in `cmd/ims/dea_test.go` check what each side takes, the second over real connections. `TestAServerRefusesTheCERsOfUnknownPeers` in `internal/diameter/peer_test.go` checks the CEA, its E bit and the closed connection.

## The SC towards another network

The SCs of both networks of this guide reach the subscribers of the other network the standard way, as the SMS-GMSC of TS 23.204 6.4: it asks the HSS of the network of the recipient over S6c, and hands the short message over SGd to the serving node that this HSS names, both through the DEA of its own network.

The SC learns the network of the recipient from the number. The `number_ranges` of its `sc` section give the MCC and the MNC of the network of the numbers that begin with each prefix, and the MCC and the MNC in `home_domain` (TS 23.003 13.2) are those of the network of the SC, as for the HSS. For each recipient, the SC takes the range with the longest prefix that the number begins with (`routeTo` in `internal/smsc/networks.go`):

1. A range of its own network: the SRR and the RDR go to the HSS of its network, as they do without ranges.
2. A range of another network: the SC builds the realm of that network, `epc.mnc<MNC>.mcc<MCC>.3gppnetwork.org`, in which both codes have three digits, so an MNC of two digits gets a zero in front (TS 23.003 19.2). The SRR and the RDR carry that realm in Destination-Realm and no Destination-Host, since the SC knows the MCC and the MNC of the recipient and not the name of its HSS (TS 29.338 5.3.1.1.2). They go to a peer of kind `dea`, the DEA of the network of the SC, which relays them by that realm.
3. No range: the SC refuses the short message, with "invalid SME address" in the OFA and TP-FCS 0xC3 in the submit report.

The SRA of the other network names the serving node, such as the IP-SM-GW that answered in place of its HSS, with an MT Correlation ID in User-Name in place of the IMSI (TS 23.204 6.4 step 3c). The TFR names that node in Destination-Host and its realm in Destination-Realm (TS 29.338 6.3.1.2). When the node has a connection to the SC, the TFR goes over it; otherwise it goes to the DEA, which relays it by its Destination-Host and its realm (`mtForward` in the same file). The SC waits for the TFA as long as it does in its own network (`scAnswerTimeout` in `cmd/ims/sc.go`), and the DEA waits longer. With several DEAs, the TFR goes out through one of them, which gets that whole wait, and through the next only when the first did not take it: the IP-SM-GW answers once the UE has acknowledged the short message, and a copy through a second DEA before then would only reach it again. When the recipient was absent, the HSS of the other network later alerts the SC through the DEAs, and the ALR reaches the SC over the connection that the SC opened to its DEA.

Without `number_ranges`, every recipient is a subscriber of the network of the SC, as in `deploy/compose/sc.yaml`. The SC of network A, `deploy/interconnect/a/sc.yaml`, has the settings below. The numbers of network B, `+1202555015x`, lie inside the range of network A, and the longer prefix wins.

```yaml
home_domain: ims.mnc001.mcc001.3gppnetwork.org
sc:
  address: "+12025550100"
  number_ranges:
    - {prefix: "+120255501", mcc: "001", mnc: "01"}
    - {prefix: "+1202555015", mcc: "001", mnc: "02"}
diameter:
  origin_host: sc.ims.mnc001.mcc001.3gppnetwork.org
  origin_realm: ims.mnc001.mcc001.3gppnetwork.org
  listen: 0.0.0.0:3868
  peers:
    - {address: hss.ims.mnc001.mcc001.3gppnetwork.org:3868, origin_host: hss.ims.mnc001.mcc001.3gppnetwork.org, kind: hss}
    - {address: dea.epc.mnc001.mcc001.3gppnetwork.org:3868, origin_host: dea.epc.mnc001.mcc001.3gppnetwork.org, kind: dea}
```

The configuration refuses ranges with a `home_domain` that is not of the form `ims.mnc<MNC>.mcc<MCC>.3gppnetwork.org`, which gives no MCC and MNC for the network of the SC, a prefix listed twice, ranges with none of the network of the SC, a range of another network without a peer of kind `dea`, and a peer of kind `dea` without such a range.

`TestTheSCReachesAnotherNetworkThroughTheDEAs` in `cmd/ims/sc_interconnect_test.go` runs an SC, two DEAs and stand-ins for the HSS and the IP-SM-GW of each network in one process, and follows a short message for an absent subscriber of network B: the SRRs, the TFR and the RDR through the DEAs, the alert back, and the status report once the second TFR is delivered.

`TestInterconnectShortMessagesGoThroughTheDEAs` in `internal/config/interconnect_test.go` reads the files of both networks, and checks that they agree on that way: the number ranges of each SC give the realm that the HSS of the other network processes, each DEA routes the realms of the other network to the other DEA and that realm to its own HSS, the SC and the IP-SM-GW of each network connect to its DEA, and each HSS names the SC of the other network by its name and realm.

## Wireshark display filters

| Filter | What it finds |
| --- | --- |
| `sip.Method == "INVITE" && count(sip.Via) == 1` | On the link: the INVITEs of the IBCFs, each with its own Via alone. |
| `sip.Call-ID == "<Call-ID>"` | One dialog. A Call-ID of the link does not show in the capture of either network. |
| `sip.Route contains "ibcf"` | Requests on their way to or from an IBCF. |
| `sip.r-uri contains "user=phone"` | Requests with a number in a SIP URI, between the S-CSCF and the I-CSCF of the other network. |
| `sip.r-uri == "tel:+12025550151"` | The INVITE after the I-CSCF of network B turned it into a tel URI. |
| `sdp.connection_info.address == 172.28.2.11` | SDP with the address of TrGW-A on the link. |
| `rtp && ip.addr == 172.28.2.0/24` | RTP between the TrGWs (with `rtp.heuristic_rtp` on). |
| `dns.qry.name contains "5.1.0.5.5.5.2.0.2.1.e164.arpa"` | ENUM for network B's numbers. |
| `sip.Replaces` | The focus's INVITE that takes UE B1's call over, in each capture with the Call-ID of that call on its side. |
| `sip.Status-Code in {404, 488}` | The rejections of the mismatch scenarios. |
| `gsm_sms.sms_text` | The short messages, decoded: in the MESSAGEs inside each network, and in the SM-RP-UI of each TFR on the link. |
| `diameter && ip.addr == 172.28.2.0/24` | On the link: the Diameter between the two DEAs. |
| `diameter.Destination-Realm contains "epc.mnc"` | The SRRs and the RDRs that an SC sends to the network of the recipient, by the realm of TS 23.003 19.2 and without a Destination-Host. |
| `diameter.cmd.code == 8388647 && diameter.Route-Record` | The SRRs that a DEA or the HSS has passed on, with a Route-Record of each node they came from. |
| `diameter.cmd.code == 8388648` | The alerts of an HSS: on the link, that of the HSS of network B for the SC of network A. |
| `ip.addr == 172.28.0.0/24 \|\| frame contains "172.28.0."` | In the captures of network B and of the link: anything of network A's inside. It must find nothing. |
| `diameter.Host-IP-Address.IPv4 == 172.28.0.0/24` | In the captures of network B and of the link: the Host-IP-Address of a CER that names a node of network A. It must find nothing. The address is read from the AVP, not as octets anywhere in the frame, where three octets can turn up in a sequence number or a random value. |
| `diameter && frame contains "001010000000001"` | In the captures of network B and of the link: the IMSI of UE A1 in Diameter. It must find nothing. |
| `ip.addr == 172.28.2.99` | On the link: the requests of the host of no peer network. None of them has an answer. |
| `diameter.Result-Code == 3010` | On the link: the CEAs with which DEA-A refuses the CERs of the hosts that are not DEA-B. |

**Statistics > Flow Graph** on the capture of the link draws the ladder between the two IBCFs.

`scripts/e2e-interconnect.sh` runs every filter of this table against the three captures of this scenario. A filter must find a frame in one of them, and the one that must find nothing must find no frame in the captures of network B and of the link; otherwise the run fails. The filter with `<Call-ID>` only has to be one that tshark can read.

## TS 29.165, GSMA IR.95 and TTC

| TS 29.165 | Here |
| --- | --- |
| 5.1, Ici and Izi | The link `nni0` with the two IBCFs and the two TrGWs |
| 6.1.1.2, Table 6.1 (methods) | `methods` in the profile; the mandatory methods need no agreement |
| 6.1.3, Table 6.1.3.1 (capabilities) | `option_tags`, `trusted` and `headers` |
| 6.2 (transport) | `transports`; a message over 1300 bytes goes over TCP all the same |
| 7.1 (codecs) | `codecs`; the IBCF removes codecs, and transcodes none |
| 8.1 (numbers) | `number_format` and `local_numbers`; the I-CSCF's tel URI |
| Annex C (option items) | The profile files as a whole |

GSMA IR.95 is the GSMA's profile of the SIP and SDP between IMS networks. This guide does not show how it narrows TS 29.165.

The Japanese standard for the interconnect between IMS operators is TTC JJ-90.30. `deploy/interconnect/profiles/example-ttc-jj-90.30.yaml` is an example of the kind of choices that such a national standard makes on top of TS 29.165, such as SIP over UDP only and G.711 in every offer. It shows the format, not the standard: read the standard itself for its values. Two kinds of rule that a national standard can make cannot be written in a profile of this project: a session timer on every session, and a limit on the tel URIs in P-Asserted-Identity. JJ-90.31 (carrier ENUM) and JJ-90.32 (DNS between operators) are the Japanese standards for what the DNS of each network does here.

## Where the code is

| Package or file | What it holds |
| --- | --- |
| `internal/interconnect` | The profile, and what the IBCF does to each message: `screen.go` (methods, option tags, header rules), `trust.go` (the trust domain, privacy), `number.go` (numbers), `codec.go` (codecs), `leg.go` (which header fields go from one dialog to the other), `border.go` (the order of TS 24.229 5.10.2 and 5.10.3). |
| `internal/b2bua` | The relay between the two dialogs of a call: the responses and PRACKs, the 2xx and its ACK, the requests within the dialogs, the early dialogs of a fork, and the end of the call. The IBCF tells it what crosses (`Hooks`). |
| `internal/ibcf` | The IBCF role: the two UAs, exit and entry (`ibcf.go`), the INVITE of a call and what crosses between its two dialogs (`call.go`), the short messages (`message.go`), and the TrGW (`trgw.go`, `media.go`). Its tests run two networks in one process. |
| `internal/scscf/session.go` | `exitIBCF`: the request for another network goes to the IBCF. |
| `internal/icscf/session.go` | `telURIOf`: the number in a SIP URI becomes a tel URI. |
| `internal/hss/s6c.go`, `internal/ipsmgw/sgd.go` | The short message from another network: the HSS that forwards the SRR to the IP-SM-GW (`forwardToIPSMGW`) and alerts a Service Centre of another network through the DEA (`alertServiceCentre`), and the IP-SM-GW that answers with an MT Correlation ID and takes the TFR. |
| `internal/config/ibcf.go` | The settings of the ibcf role and the profile files. |
| `internal/diameter/relay.go`, `cmd/ims/dea.go`, `internal/config/dea.go` | The DEA: the routing table and the order in which it chooses the next hop, how long it waits, the peers that each of its sides takes, and the settings of the dea role. |
| `internal/smsc/networks.go`, `cmd/ims/sc.go` | The SC towards another network: the number ranges, the realm of a network, and the way that each request takes. |
| `deploy/interconnect/` | The Compose override, the files of both networks, the DNS of each network with the names on the link, and the profiles. |
| `scripts/e2e-interconnect.sh` | The scenarios and the checks of this guide. |

## What this project simplifies

Each item has a `SIMPLIFIED:` comment in the code; `grep -rn "SIMPLIFIED:" internal/ibcf internal/b2bua internal/interconnect internal/diameter/relay.go internal/smsc` lists them, with those of the SMS guide.

| Where | What is left out | Why |
| --- | --- | --- |
| IBCF, TS 24.229 5.10.2.4, 5.10.3.4 | The IBCF ends a call by itself only when one of its two dialogs fails, when the TrGW does not take an SDP of the call, when an audit finds that the TrGW does not have the context of the call, and when it takes the place of an earlier process of its instance. See [A call whose TrGW context is lost](#a-call-whose-trgw-context-is-lost). | The TrGW of this project reports no failures to the IBCF, and the instances of this project keep their names when they start again. |
| IBCF, TS 24.229 5.10.5 | The Contact of a 3xx does not cross, so a redirection from the other network reaches the caller without its targets. | The Contact of a 3xx names where to try next, not a dialog, and no node of this project answers with a 3xx. |
| IBCF, RFC 3891 3 | A Replaces that names an early dialog goes on as it came, so the UA at the far end does not find that dialog. | The IBCF writes the dialogs of a call in its record once both are confirmed, and no node of this project replaces an early dialog. |
| IBCF, RFC 3515 2.1 | A Refer-To that holds a Replaces goes on as it came. When a user transfers one user of the other network to another user there, the user that gets the INVITE with that Replaces would find no dialog of its own. | This project has no call transfer (TS 24.629). A UE that merges its calls into a conference sends its REFERs to the focus of its own network. |
| IBCF, TS 24.229 5.10.2.2, 5.10.3.2 | Of the requests outside a dialog, only INVITE and MESSAGE cross. The IBCF answers an OPTIONS itself, a SUBSCRIBE with 403, and a PUBLISH with 405: a participant of a conference of the other network subscribes to it within the dialog of its conference session, as TS 24.147 5.3.1.2 has it do after a 403. A provisional response to a MESSAGE stays on its side. | A SUBSCRIBE outside a dialog makes a dialog of its own, which the IBCF would have to hold on each side as it holds those of a call; that part of the B2BUA is not built. |
| IBCF, TS 29.238, TS 29.165 3.2 | The IBCF drives the TrGW over the HTTP control API of the media relay, not over H.248 on Ix. | The relay is the one that the P-CSCF drives over the same API; `internal/h248` shows the H.248 messages. |
| IBCF, TS 24.229 5.10.2.1, 5.10.3.1, TS 29.165 5.3.1 | Only the non-roaming II-NNI. A REGISTER does not cross (405); no Path, no restoration procedures, no `iotl`. | Roaming is out of the scope of this project. |
| IBCF, TS 24.229 5.10.2.2 and 5.10.3.2 | No charging data (P-Charging-Function-Addresses, fe-identifier), private network traffic, emergency calls or calling number verification, and no session timer of the IBCF's own. | No node of this project writes charging records, and the project has none of the others. |
| IBCF, TS 24.229 6.7.1.4.1 | IPv4 only; no translation between IPv4 and IPv6, no `altc`. | Both networks are IPv4. |
| IBCF, TS 24.229 6.7.1.4.1, RFC 3264 6 | Only the first audio stream goes through the TrGW. | The UEs offer one audio stream. |
| IBCF, TS 29.238 Table 5.17.2.1.1 | A release of a TrGW context that fails is not tried again; one IBCF uses one TrGW. | A context left behind holds only its ports in the TrGW, and one TrGW per network is enough to show the interconnect. |
| TrGW, TS 29.162 10.2.0 | The termination of the TrGW towards the peer network filters the packets that reach it by their source port only, not by their source address: it passes, and counts, what comes from another address than the one of the peer's SDP. The termination towards the home network filters by both. A TrGW is to support this filtering, and the IBCF asks for it on a termination when it requires it (TS 29.235 A.7.1.2.2.3, which TS 29.162 10.2.2 applies). | The TrGW of another network need not send from the address of its SDP. It is taken to send from the port of its SDP (symmetric RTP, RFC 4961), and the port tells the calls apart, since every call has the same peer TrGW. |
| IBCF, TS 24.229 Annex I, RFC 4694 | A Request-URI without a host, such as a tel URI or one with `rn`, finds no peer. | The S-CSCF sends a SIP URI from ENUM; there is no table of number ranges. |
| Border, TS 29.165 7.1 | No transcoding, and a response whose SDP has no codec that the peer takes goes on unchanged. | Transcoding needs codecs in the TrGW, and the nodes of this project neither encode nor decode AMR. |
| Border, TS 29.165 6.1.4 | An SDP inside a multipart body is not filtered. | No node of this project sends one across. |
| Border, TS 26.114 6.2.5.2 | `b=AS` is not computed again for the codecs that are left. | The value of the widest codec stays large enough. |
| Border, TS 24.229 5.10.8 | There is no local policy that treats a request without Privacy as one that asks for it. | No scenario needs it. |
| SC, TS 29.338 5.3.1.1.2 | The network of a number comes from the number ranges of the configuration alone. The SC consults no number portability database, which NOTE 2 lets an agent of its network do, so a number that has moved to another network is routed by its range. A number that no range covers is refused, not sent on to MAP through an interworking function. | The numbers of the two networks of this project do not overlap and none of them moves, and this project has no MAP. |
| SC, TS 29.338 6.2.2.3, RFC 6733 5.5.4 | A TFR for an IP-SM-GW of another network goes to no other instance of that IP-SM-GW, even when the one that the SRA named has not begun the delivery. The short message waits for the next retry or for the alert. | The SC knows the serving node that the SRA named, and no other node of that network. |
| DEA, GSMA IR.88 3.1.3.2 | The DEA hides no topology. The Diameter names of the nodes behind it, such as the Origin-Host of a request, the Route-Records, the name of the IP-SM-GW in the SRA and that of the SC in the alert, reach the other network as they came, and show in its capture. Their IP addresses do not, since only the DEA connects to the other network. | A relay must not change Origin-Host (RFC 6733 6.3), and no 3GPP clause says which AVPs an agent that hides the topology rewrites, or how. |
| DEA, GSMA IR.88 3.1.3.2 | The DEA does none of the work of a proxy agent: no admission control, no policy, no inspection of the AVPs of an application, no filtering. | Relaying a request needs none of them. |
| DEA, GSMA IR.88 3.1.3.4 | The DEA takes the next hop from the routing table of its configuration alone, and does not look one up with NAPTR and SRV queries in DNS. | IR.88 recommends the static table for the peers of another network. |

### A call whose TrGW context is lost

A TrGW that keeps its contexts in its process loses them when it restarts. The parties of such a call do not know, and go on sending to ports that the TrGW gives to new calls. The TrGW reports nothing to the IBCF by itself over the HTTP control API, so every 5 seconds the IBCF asks the TrGW for the context of each answered call: an Audit Value of the terminations of the context (TS 29.334 5.17.3.10 on Iq), `GET /contexts/{id}` on the API. A TrGW that answers that it does not have the context has lost the media of the call, and the IBCF releases the call with a BYE to each side, as for an SDP that finds the context gone (TS 24.229 5.10.2.4 and 5.10.3.4). This is what the IMS-ALG does with the calls of terminations that its gateway lost (TS 23.334 6.1.5.1): a gateway that restarts tells its controller over H.248, which may then take all its contexts as gone (RFC 3525 7.2.8). The IBCF of the other network ends its own dialogs and its context as for any BYE, and its TrGW stops sending to the lost ports. A TrGW that does not answer the audit, or answers with another error, may still have the context, as one that keeps its contexts in a store and comes back with them, so the call goes on and the next audit asks again.

```text
 UE A1         IBCF-A          TrGW-A          IBCF-B          UE B1
 |              | GET /contexts/{id} (every 5 s)   |               |
 |              |---------------->|                |               |
 |              |  404 no_context |                |               |  TrGW-A restarted without it
 |              |<----------------|                |               |
 |  BYE         |                 |                |               |
 |<-------------|  BYE            |                |               |
 |              |=================================>|  BYE          |
 |              |                 |                |-------------->|
 |              |                 |                |               |  IBCF-B releases TrGW-B's context
```

The test `TestTheIBCFReleasesACallWhoseTrGWLostTheContext` of `internal/ibcf` shows this flow. The records of an instance that never starts again stay in the Store, with their TrGW contexts.

## Clean up

```sh
docker compose -f compose.yaml -f deploy/interconnect/compose.yaml --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

This stops the nodes and the UEs of every profile and keeps the images, so the next guide starts without a new build. To delete the images as well, see [Stop the system](capture.md#stop-the-system).

`scripts/e2e-interconnect.sh` runs under the project name `ims-practice-interconnect` and takes its containers down by itself, unless `E2E_KEEP=1` is set.
