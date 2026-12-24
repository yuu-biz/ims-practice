# Supplementary services with the MMTel AS

[日本語](../ja/mmtel.md)

> When a subscriber has unconditional forwarding enabled, a different phone rings. The terminating MMTel AS reads the forwarding rule.

This guide follows the supplementary services of multimedia telephony (MMTel) through the IMS: how the S-CSCF hands every call to the MMTel AS, what the AS does to the call as a B2BUA, how a user sets the services up over Ut with XCAP, and one call per service in the capture: identity presentation and restriction, call forwarding (CFU, CFB, CFNR, CFNL) and barring.

The industry also calls the MMTel AS the TAS (Telephony Application Server) or the T-AS. This guide uses the name of the specifications, the MMTel AS.

The guide follows these editions: TS 24.229 V20.1.0, TS 24.604 V19.0.0 (CDIV), TS 24.607 V19.1.0 (OIP, OIR), TS 24.608 V19.0.0 (TIP, TIR), TS 24.611 V19.0.0 (barring), TS 24.615 V19.0.0 (CW), TS 24.623 V19.0.0 (Ut), TS 29.364 V19.1.0 (the service data), TS 29.328 V20.0.0 (Sh), TS 29.228 (filter criteria) and GSMA IR.92 v24.0. Clause numbers below refer to those editions.

## Before you start

- You have read [Follow a voice call through the IMS](call.md) and [Follow a short message through the IMS](sms.md). This guide reuses what they show: the INVITE, the PRACK and the ACK of a call, and the initial filter criteria (iFCs), the original dialog identifier (ODI) and P-Served-User of the IP-SM-GW.
- The abbreviations are explained in the [glossary](../../glossary.md).

## What MMTel is, and why an application server

A phone call over the IMS is the MMTel service (TS 24.173). Its supplementary services are what a phone network has always offered beside the call itself: showing or hiding who calls (OIP, OIR) and who answers (TIP, TIR), forwarding calls (CDIV), barring calls (CB), holding a call (HOLD) and taking a second call while on one (CW). GSMA IR.92 2.3 lists which of them a VoLTE network must offer.

The CSCFs only route. A service needs a node that knows the user's settings and changes the call by them, so each service is a procedure of an application server (AS): the MMTel AS. The S-CSCF sends it every INVITE of a user by the iFCs, and the AS reads the user's settings from the HSS over Sh for each call (TS 29.364). It keeps no copy of them, so that any instance of the AS can take any call. The user changes the settings over Ut, the HTTP interface between the UE and the AS, with XCAP (TS 24.623). The `mmtel` role runs both: the AS on SIP port 5060, and the XCAP server on HTTP port 80.

MWI and ECT, which IR.92 leaves optional for the network (2.3.5, 2.3.11), are not built.

## The nodes

| Node | Address | What it does for MMTel |
| --- | --- | --- |
| UE 1 | 172.28.0.100 | The caller, `tel:+12025550101`. |
| UE 2 | 172.28.0.101 | The served user who sets up its services, `tel:+12025550102`. |
| UE 3 | 172.28.0.103 | Where UE 2 forwards its calls, `tel:+12025550103`. |
| P-CSCF | 172.28.0.40 | Asserts who calls and who answers, and keeps a withheld identity of the answering user from the UE (TIR). |
| S-CSCF | 172.28.0.30 | Serves all three users. Its iFCs send every INVITE to the MMTel AS. On the terminating side, removes the withheld identity of the caller (OIR). |
| I-CSCF | 172.28.0.20 | Finds the S-CSCF of the callee (LIR), also for a callee who is not registered. |
| MMTel AS | 172.28.0.75 | The `mmtel` role: `mmtel.ims.mnc001.mcc001.3gppnetwork.org` for SIP and `xcap.ims.mnc001.mcc001.3gppnetwork.org` for Ut. |
| HSS | 172.28.0.10 | Holds the iFCs (Cx), and each user's `MMTelServices` document and Ut password as Sh repository data. |

## How the S-CSCF picks the MMTel AS

### The four filter criteria

`deploy/compose/hss.yaml` gives every subscription four criteria for the AS, beside the three of SMS:

```yaml
- priority: 10
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: ORIGINATING_REGISTERED}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_TERMINATED}
- priority: 11
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: TERMINATING_REGISTERED}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_CONTINUED}
- priority: 12
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: TERMINATING_UNREGISTERED}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_CONTINUED}
- priority: 13
  feature: mmtel
  trigger_point: {condition_type_cnf: true, spt: [{group: [0], method: INVITE}, {group: [1], session_case: ORIGINATING_CDIV}]}
  application_server: {server_name: sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_TERMINATED}
```

`feature` is no element of Annex E. It is the operator's word for what these criteria turn on, which the maintenance API of the HSS node reports beside the name of each profile ([the SMS guide](sms.md)).

Element by element (TS 29.228 Annex E; [the SMS guide](sms.md) explains the elements that it shares):

| Element | Value here | Meaning |
| --- | --- | --- |
| `Priority` | 10 to 13 | After the SMS criteria, 0 and 1. A criterion matches only one session case, so the four never compete. |
| `ConditionTypeCNF` | `true` | Group 0 and group 1 are ANDed (TS 29.228 B.2.3). |
| `SPT` with `Method` | `INVITE` | Only calls. The services of the user that the AS runs on these conditions (identity presentation and restriction, call forwarding, barring) act on INVITE alone. The example iFC for CDIV also has INVITE as its Method (TS 24.604 Annex B). |
| `SPT` with `SessionCase` | `0`, `1`, `2`, `4` | ORIGINATING_REGISTERED: a call that the user makes. TERMINATING_REGISTERED: a call to the user. TERMINATING_UNREGISTERED: a call to the user while not registered, which CFNL needs. ORIGINATING_CDIV: a call that the AS forwarded away from the user, which then gets the user's originating services, such as the barring of the forwarded-to number (TS 24.229 5.4.3.3 step 3). |
| `ServerName` | `sip:mmtel...:5060` | The AS, found in DNS. |
| `DefaultHandling` | `1` SESSION_TERMINATED for the originating cases, `0` SESSION_CONTINUED for the terminating ones | Barring must hold, so a call that the user makes ends when the AS does not answer. A call to the user goes on without the AS (TS 24.229 5.4.3.2 step 5, 5.4.3.3 step 4). |

Because the terminating criteria include TERMINATING_UNREGISTERED, the HSS treats every test subscriber as one with services in the unregistered state: an LIR for a user who is not registered gets DIAMETER_UNREGISTERED_SERVICE (2003) and the capabilities of an S-CSCF, not DIAMETER_ERROR_IDENTITY_NOT_REGISTERED (TS 29.228 6.1.4.1 step 3). The S-CSCF then takes the user's profile with a SAR of UNREGISTERED_USER and runs these criteria (TS 29.228 6.1.2.1). Without call forwarding, the AS sends the INVITE back unchanged and the S-CSCF answers 480.

### P-Served-User and the session cases

One AS serves both ends of a call, so it has to know for whom and in which case each INVITE comes. The S-CSCF says so in P-Served-User (RFC 5502, RFC 8498; TS 24.229 5.4.3.2 step 5 b, 5.4.3.3 step 4 c):

```text
P-Served-User: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;sescase=orig;regstate=reg
P-Served-User: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;sescase=term;regstate=reg
P-Served-User: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;sescase=term;regstate=unreg
P-Served-User: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;orig-cdiv;regstate=reg
```

The AS determines the served user from it (TS 24.229 5.7.1.3A) and runs the services of that case in a fixed order (`internal/mmtel/sessioncase.go`):

- **orig**: outgoing barring (OCB) first, then OIR, then TIP for the responses.
- **term**: incoming barring (ICB) and anonymous communication rejection (ACR) first, then CFU and CFNL, then OIP and TIR, then the leg to the user; on how it ends, CFB, CFNR or CFNRc.
- **orig-cdiv**: the OCB of the diverting user.

An INVITE without P-Served-User did not come from the S-CSCF, and the AS answers 403. The S-CSCF removes P-Served-User before a request leaves the network (5.4.3.2 step 14A, 5.4.3.3 step 13A).

### The original dialog identifier

As for the IP-SM-GW, the S-CSCF puts the AS and then itself with an ODI on top of Route (TS 24.229 5.4.3.2 step 5 a):

```text
Route: <sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>,<sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr;odi=...>
```

This time the request comes back. The AS removes its own entry and sends its new INVITE along the rest, which brings it to the S-CSCF with the ODI (TS 24.229 5.7.5.2.1 steps 1 and 4). The S-CSCF recognizes the ODI and goes on with the criterion after the one that matched. When the Request-URI has changed, as after a diversion, it evaluates the criteria of ORIGINATING_CDIV for the diverting user instead (5.4.3.3 step 3).

## A B2BUA, not a proxy: one call, three dialogs

The MMTel AS acts as a routeing B2BUA (TS 24.229 5.7.5): it answers the INVITE that the S-CSCF sends it as a UA, and sends a new INVITE, based on the one it got, with a Call-ID of its own. It passes on what no service changes, keeps the icid-value of P-Charging-Vector, and takes out only the orig-ioi (5.7.5.1). TS 24.604 4.5.2.6.0 lets an AS that diverts a call without changing To act as a proxy instead; this AS is a B2BUA for every service, so that it keeps the caller's dialog when a forwarded call rings somewhere else.

Each user has an AS on the path, so a call from UE 1 to UE 2 is three dialogs, each with its own Call-ID, its own tags and its own CSeq:

```text
 UE 1 ── P-CSCF ── S-CSCF ── MMTel AS ── S-CSCF ── I-CSCF ── S-CSCF ── MMTel AS ── S-CSCF ── P-CSCF ── UE 2
 |<--------- dialog C1 ---------->|<------------ dialog C2 ------------>|<--------- dialog C3 ---------->|
            (UE 1's services: sescase=orig)                (UE 2's services: sescase=term)
```

What this does to the capture:

- **Three Call-IDs per call.** A filter on one Call-ID shows one dialog. Inside the network all three carry the same icid-value (the P-CSCF removes the header that holds it from what it sends to a UE), which is how the Lab lists them as one call (see "How the ladder is built" in [the Lab guide](lab.md)). A diverted call adds three more: the AS's INVITE to the forwarded-to user, the S-CSCF's orig-cdiv pass through the AS, and the forwarded-to user's own AS.
- **The LIR belongs to dialog C2.** It is the AS's INVITE that the S-CSCF sends to the I-CSCF.
- **Requests within the dialog go dialog by dialog, in the order they came.** The PRACK and the ACK of UE 1 end at UE 1's AS, which sends its own on C2; UE 2 gets its PRACK from UE 2's AS. The PRACK that the AS sends carries the header fields of UE 1's that belong to no one leg, the P-Charging-Vector among them, and a new offer that UE 1 puts in its PRACK goes on in that PRACK (RFC 3262 5).

  The AS answers a PRACK without a body at once, as a UA does, and sends the requests of each side on in the order it received them, each once the one before it has its answer: its UPDATE therefore waits for the 200 to its PRACK, as a UE's does. Otherwise the larger UPDATE, over TCP, could reach the callee before the PRACK, over UDP, and the callee would reject the PRACK for its lower CSeq (RFC 3261 12.2.2), or find an offer that crosses the answer in it (RFC 3264).

  The two sides have a line each, so a request of the callee never waits for one of the caller. The AS acknowledges a 2xx on its own leg as soon as it comes, so the ACK can reach UE 2 before the 200 reaches UE 1. A BYE is answered by the AS on the dialog it came on, and the AS sends a new BYE on the next one, with the same Reason (RFC 3326 2).
- **A reliable copy for a reliable response only.** The AS copies a provisional response of the callee reliably when it came reliably and the caller's INVITE offered 100rel. One that came without 100rel goes to the caller without it too, since its session description is no answer, and UE 1 would otherwise take it for the answer and leave the answer in the 2xx unread (RFC 3261 13.2.1, RFC 3262 3). A caller that offered no 100rel takes its answer from the 2xx alone, so when the callee's answer went in a reliable 183 and its 200 carries none, the 200 that the AS sends that caller carries the answer of the 183.
- **A re-INVITE or an UPDATE with SDP goes on to the other leg** and its answer comes back. The re-INVITE of a HOLD goes this way (TS 24.610). A bodyless UPDATE that refreshes a session timer ends at the AS, since each dialog has its own timer.

**Every response to a re-INVITE crosses, not the final one alone.** The callee may answer the offer in a reliable 183 and wait for the resources of the new session to be reserved before it changes anything (RFC 3312, TS 24.229 6.1.4.2 item b). The 183, the PRACK that acknowledges it and the UPDATE that tells that the resources are reserved then all cross the AS, each as a message of its own dialog:

```text
 UE 1        UE 1's AS        UE 2
 |  re-INVITE: offer, Require: precondition
 |------------->|               |
 |              |  re-INVITE    |
 |              |-------------->|
 |              |  183: answer, Require: 100rel, RSeq
 |              |<--------------|
 |  183: RSeq   |               |
 |<-------------|               |
 |  PRACK: RAck |               |
 |------------->|               |
 |  200         |               |
 |<-------------|  PRACK: RAck  |
 |              |-------------->|
 |              |  200          |
 |              |<--------------|
 |  UPDATE: the resources are reserved
 |------------->|  UPDATE       |
 |              |-------------->|
 |              |  200: answer  |
 |              |<--------------|
 |  200: answer |               |
 |<-------------|               |
 |              |  200: the re-INVITE
 |              |<--------------|
 |  200         |               |
 |<-------------|               |
 |  ACK         |  ACK          |
 |------------->|-------------->|
```

### 183 and PRACK on each leg

Each 183 belongs to the dialog it goes in, with an RSeq of that dialog, and the AS acknowledges the 183 of its other leg with a PRACK of its own once UE 1 has acknowledged its copy, so the acknowledgement propagates across the legs (RFC 3262 4). The AS copies a provisional response reliably when it came reliably and the re-INVITE offered 100rel; one that came without 100rel is copied without it too, since the session description in such a response is no answer and UE 1 would otherwise take it for the answer and leave the answer that follows unread (RFC 3261 13.2.1, RFC 3262 3).

### SDP for a leg that did not offer 100rel

The answer went in the 183, so the 200 to the re-INVITE carries none (RFC 3262 5); for a side that offered no 100rel, which takes the session description of the 2xx alone, the AS puts the answer of the reliable 183 in the 200 it sends. The AS lets the requests that follow the re-INVITE on the same leg go as soon as the other leg has answered it with a reliable provisional response that the AS copies reliably, so that the PRACK and the UPDATE do not wait for the final response of the re-INVITE they belong to.

### When PRACK times out

When UE 1 does not acknowledge a reliable 183 within 64\*T1, 32 seconds, the AS ends the re-INVITE with 500, as RFC 3262 3 has a UAS do, and the 183 of the other leg then gets no PRACK either. An error response of the other leg does not wait for that PRACK, since RFC 3262 3 lets a UAS send one before it.

### CANCEL and the final response to the re-INVITE

A CANCEL for the re-INVITE crosses as well: the AS answers it with 200 and cancels the re-INVITE of its other leg with a CANCEL of its own, carrying the Reason of the one it got (RFC 3261 9.1, 9.2, RFC 3326 2). The final response is the far leg's, since only the far end can tell whether it has made the change of the session already: a 487 (Request Terminated) when it has not, and a 2xx when it has, even after the CANCEL (RFC 6141 3.3, 3.8).

### Responses exercised by the tests

The UEs of this project answer a re-INVITE with a final response alone and cancel none, so no capture of the scripts shows these flows; the tests of `internal/b2bua` run them in one process (`TestReliable183ToAReINVITECrossesBothLegs`, `TestAnUnreliable183ToAReINVITEIsCopiedUnreliably`, `TestAReINVITEWithout100relKeepsTheAnswerForThe2xx`, `TestTheCancelOfARelayedReInviteReachesTheFarLeg`, `TestACancelledRelayedReInviteThatTheFarLegAnswersWith2xx`, `TestACancelledRelayedReInviteBeforeAnyAnswerGetsTheFarLegsFinalResponse`). A ladder of the CANCEL is in [the interconnection guide](interconnect.md).

### Early media on a forked call

The INVITE that the AS sends may fork beyond it: several UEs of the callee may answer it, each with an early dialog of its own (RFC 3261 13.2.2.4). The AS is one UAS to the caller, and a UAS gives all its responses to a request one To tag (8.2.6.2), so the caller has one early dialog with the AS however many the other side has. The caller takes the first session description of that dialog as the answer and ignores any later one (13.2.1).

The AS therefore passes on the session description of the first dialog that sent one, and the responses of the other dialogs without theirs; the 200 of another dialog reaches the caller without its SDP too. When no reliable provisional response carried the answer, a 2xx still has to (13.2.1), so that 200 carries the answer of the first dialog again.

All this lasts while the first dialog does: once a 199 (RFC 6228) or a diversion has ended it, the next session description that answers the caller's offer goes to the caller as it comes, since with preconditions its UAS alerts only once the caller has confirmed its resources (RFC 3312).

### Switching media to the branch that answered

The AS keeps the last session description of each dialog, from its responses, its UPDATEs and its answers to the caller's UPDATEs and PRACKs, and moves the caller's media to the dialog that answers with that dialog's. With a CAT, the UPDATE that ends the tone does it (see [the MRF guide](mrf.md)).

Without one, once the caller has acknowledged the 200, the AS offers the caller the session of the dialog that answered: in an UPDATE when the caller lists UPDATE in its Allow (RFC 3311), and otherwise in a re-INVITE (RFC 3261 14.1). The offer keeps the `o=` line of the session description that the caller has, with the version one up (RFC 3264 8). When it crosses an offer of the caller, which answers it with 491 (Request Pending), the AS sends it again after the wait of RFC 3261 14.1.

After an INVITE without an offer, the 200 of that dialog may carry the offer of its UAS; the caller's answer to the AS's offer then goes to that UAS in the ACK (13.2.2.4). The tests of `internal/mmtel` show the case (`TestForkBeyondTheAS`, `TestSessionOfTheBranchThatAnswered`, `TestSessionOfTheBranchThatAnsweredAfterGlare`, `TestOfferOfTheBranchThatAnswered`, `TestToneOfAForkedCall`); no node of this project forks an INVITE.

## Ut: setting up the services with XCAP

### The document

Each user has one XML document of the simservs application usage of XCAP (TS 24.623, RFC 4825). The XCAP server keeps none: for each request it reads the user's `MMTelServices` document from the HSS over Sh as repository data with Service-Indication `MMTEL-Services` (TS 29.364 7.2), shows or changes the user's part of it, and writes it back with a PUR (TS 29.328 6.1.2.1). The repository data has a Sequence Number, which the HSS checks on each update and which the XCAP server uses as the entity tag (ETag) of the document (RFC 4825 7.11).

The document lives at:

```text
http://xcap.ims.mnc001.mcc001.3gppnetwork.org/simservs.ngn.etsi.org/users/sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org/simservs.xml
```

`http://xcap.<home domain>` is the XCAP Root URI a UE builds when none is configured (TS 23.003 13.9.1.2), and the user part is the user's public identity (the XUI). The document that `hss.yaml` provisions has every service that IR.92 asks for. The rules of CDIV and CB are there but deactivated, with `<rule-deactivated/>` and no target, so that a UE switches a service on by changing its rule rather than by adding one (GSMA IR.92 2.3.2 Note 3).

### One change: CFU on

`ue xcap set cfu on tel:+12025550103` sends:

1. **GET** of the whole document, without credentials. The AS answers **401** at once, with two `WWW-Authenticate: Digest` challenges, SHA-256 first and MD5 second (RFC 7616 3.3, TS 24.623 5.2.3.2.1). It sends no UDR first: the server authenticates the request before anything else (TS 24.623 5.3.2.2), and the realm of the challenge is the home domain, the same for every user. So the 401 is the same whether the XUI names a user or not, and it tells no one which users exist.
2. **GET** again, with `Authorization: Digest` for the first challenge. The AS now reads the user's Ut password over Sh, as repository data with Service-Indication `Ut-Digest-Credential`, checks the response against it, reads the document, and answers **200** with the document and `ETag: "0"`. That is two UDRs. Credentials that the AS cannot check get the same 401 as a wrong password: those for an XUI that names no user, for a user without a Ut password, or with the username of another user than the one the XUI names. The 401 that answers such credentials offers the realm and the algorithms of the Ut password that the XUI's user has. The HSS derives each password in the home domain for both algorithms, so the two challenges are alike. A password that an operator provisioned as its H(A1) in another realm, or for MD5 alone, gets a second challenge in that realm or with MD5 alone, and the UE answers it once more (RFC 7616 3.3).
3. **PUT** of one rule, with a node selector after `~~` and `If-Match: "0"` (RFC 4825 6, 7.11; GSMA IR.92 2.3.2):

   ```text
   PUT /simservs.ngn.etsi.org/users/sip:+12025550102@.../simservs.xml/~~/simservs/communication-diversion/cp:ruleset/cp:rule%5B@id=%22cfu%22%5D?xmlns(cp=urn:ietf:params:xml:ns:common-policy)
   Content-Type: application/xcap-el+xml
   If-Match: "0"

   <cp:rule xmlns="http://uri.etsi.org/ngn/params/xml/simservs/xcap" xmlns:cp="urn:ietf:params:xml:ns:common-policy" id="cfu"><cp:conditions/><cp:actions><forward-to><target>tel:+12025550103</target></forward-to></cp:actions></cp:rule>
   ```

   The rule has lost its `<rule-deactivated/>` and has a target. The AS reads the credential and the document again, replaces the rule, checks the result, and writes it with a **PUR** whose Sh-User-Data has `<SequenceNumber>1</SequenceNumber>` (TS 29.328 7.6.1, 6.1.2.1). After the **PUA** it answers **200** with `ETag: "1"`.
4. **GET** of the whole document, which `ue xcap` prints as settings.

If someone else changed the document between the GET and the PUT, the HSS refuses the PUR, the AS answers 412, and the UE reads the document again and retries. `ue xcap noreply 5` replaces the `NoReplyTimer` element the same way: how many seconds a call rings before CFNR diverts it, 5 to 180 (TS 24.604 4.9.1.1A).

## Run it

`scripts/e2e-mmtel.sh` does everything below, checks each message that this guide describes in the capture, and exits with an error if one is missing. It leaves the capture in `captures/`, the frames of the calls, Ut and Sh in `e2e-out/mmtel-ladder.txt`, and the logs of the UEs in `e2e-out/`. The calls take about 90 seconds.

To run one service by hand, start the system and set the service of UE 2. The `ue xcap` command needs no registration:

```sh
docker compose up -d --build
docker compose run --rm ue2 xcap \
  -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
  -password test-password-2 set cfu on tel:+12025550103
```

Then have UE 3 wait for a call. The command stays in the foreground until the call ends:

```sh
docker compose run --rm ue3 answer \
  -impi 001010000000003@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org \
  -password test-password-3
```

In another terminal, call UE 2 from UE 1:

```sh
docker compose run --rm ue call tel:+12025550102
```

UE 1 logs `"msg":"call progress","status":181` and then `"msg":"call answered"`; UE 3 logs the incoming call. To switch the service off again, run `set cfu off` with the same `-impi`, `-impu` and `-password` as when setting it. Without them, `ue xcap` changes the settings of UE 1, its default user.

```sh
docker compose run --rm ue2 xcap \
  -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
  -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
  -password test-password-2 set cfu off
```

The other commands are `ue xcap get`, `set SERVICE on|off [TARGET]` for `cfu`, `cfb`, `cfnr`, `cfnrc`, `cfnl`, `baic`, `bic-roam`, `acr`, `baoc`, `boic` and `boic-exhc`, `oir restricted|not-restricted`, and `noreply SECONDS`. The `ue2` service has a fixed address, so `ue2 xcap` cannot run while another container of `ue2` does.

The Lab does the same from the UE cards: see "Drive the UE simulators" in [the Lab guide](lab.md). Its ladder draws all the dialogs of a call in one diagram, with a column for the MMTel AS.

## Open the capture

Open the newest file in `captures/` in Wireshark with this display filter:

```text
(sip && !(sip.CSeq.method in {"REGISTER", "SUBSCRIBE", "NOTIFY", "MESSAGE"})) || (http && ip.addr == 172.28.0.75) || diameter.cmd.code in {301, 302, 306, 307}
```

It shows the calls, Ut, the Sh reads and updates of the AS, and the LIRs and SARs. **Telephony > VoIP Calls** lists each dialog as a call of its own.

## A plain call through the AS

The first call of the script, with every diversion and barring off and no identity withheld. The frames are from one run of the script:

```text
#468  UE 1   -> P-CSCF  C1 INVITE tel:+12025550102
#589  S-CSCF -> MMTel   C1 INVITE  P-Served-User: <UE 1>;sescase=orig;regstate=reg, Route: mmtel, scscf;odi
#596  MMTel  -> HSS        UDR  Data-Reference 0 (RepositoryData), Service-Indication MMTEL-Services, UE 1
#612  HSS    -> MMTel      UDA 2001 with UE 1's MMTelServices
#618  MMTel  -> S-CSCF  C2 INVITE  same icid-value, Route: scscf;odi
#632  I-CSCF -> HSS        LIR  sip:+12025550102@...
#645  S-CSCF -> MMTel   C2 INVITE  P-Served-User: <UE 2>;sescase=term;regstate=reg
#658  MMTel  -> S-CSCF  C3 INVITE  same icid-value
#670  P-CSCF -> UE 2    C3 INVITE
      ... 183, PRACK, 180, PRACK dialog by dialog ...
#886  P-CSCF -> S-CSCF  C3 200 OK  P-Asserted-Identity: <sip:+12025550102@...>
#941  P-CSCF -> UE 1    C1 200 OK  P-Asserted-Identity: <sip:+12025550102@...>
#1164 UE 1   -> P-CSCF  C1 BYE
#1239 P-CSCF -> UE 2    C3 BYE
```

1. **UE 1's S-CSCF sends the INVITE to the AS** (TS 24.229 5.4.3.2 step 5) with P-Served-User and the ODI.
2. **The AS reads UE 1's services** with a UDR (TS 29.364 7.2.0, TS 29.328 6.1.1). The default document changes nothing in the call.
3. **The AS sends a new INVITE, dialog C2** (TS 24.229 5.7.5.2.1). It copies the rest of the Route, the P-Asserted-Identity and the header fields that no service changes.
4. **The S-CSCF goes on with the call** from the ODI: ENUM, then the I-CSCF and its LIR.
5. **UE 2's S-CSCF sends the INVITE to the AS again**, now `sescase=term` (5.4.3.3 step 4), and the AS sends dialog C3 back. Then the call goes on as in [the call guide](call.md).
6. **The 200 names who answered.** UE 2's P-CSCF puts the P-Called-Party-ID of the INVITE into P-Asserted-Identity of UE 2's responses (TS 24.229 5.2.6.4.4 step 1), and UE 1 gets it: TIP, which every user has by default (TS 24.608 4.5.2.4).

## OIR: the caller withholds its identity

UE 1 sets OIR to restricted by default (`ue xcap oir restricted`, which PUTs `simservs/originating-identity-presentation-restriction/default-behaviour`), then calls. OIR in hss.yaml is in the temporary mode: the user chooses the default, and the UE could still present itself for one call with `Privacy: none` (TS 24.607 4.5.2.4).

- **UE 1's AS** adds `Privacy: id` and sets From to `"Anonymous" <sip:anonymous@anonymous.invalid>` (TS 24.607 4.5.2.4, RFC 3323 4.1.1.3). P-Asserted-Identity stays: inside the network the identity is still asserted.
- **UE 2's AS** runs OIP (TS 24.607 4.5.2.9): UE 2 has it, and keeps `id`, so that UE 2 knows that the caller withheld its identity.
- **UE 2's S-CSCF** removes P-Asserted-Identity, because the UE is outside the trust domain and Privacy has `id` (TS 24.229 5.4.3.3 step 12, 4.4.2; RFC 3325).

The INVITE that reaches UE 2 has the anonymous From and `Privacy: id`, and nothing in it names UE 1. TIR works the same way the other way round: UE 2's AS puts `id` into Privacy of UE 2's responses (TS 24.608 4.5.2.9), and UE 1's P-CSCF removes their P-Asserted-Identity before they reach UE 1 (RFC 3325 7).

## CFU: forwarding every call

UE 2 sets CFU to UE 3 over Ut (above) and stays registered. UE 1 calls UE 2:

```text
UE 1  P-CSCF S-CSCF  MMTel AS(UE 1)  I-CSCF  MMTel AS(UE 2)        UE 3
 |INVITE|     |           |            |          |                 |
 |----->|---->|---------->| C1         |          |                 |
 |      |     |<----------| C2         |          |                 |
 |      |     |------------------------>  LIR     |                 |
 |      |     |<------------------------|         |                 |
 |      |     |----------------------------------->| term: CFU      |
 |      |     |<-----------------------------------| 181 on C2      |
 |<-----|<----|<----------| 181 on C1  |          |                 |
 |      |     |<-----------------------------------| INVITE C4, cause=302, History-Info
 |      |     |----------------------------------->| orig-cdiv (C4) |
 |      |     |<-----------------------------------| INVITE C5      |
 |      |     |  ... I-CSCF, UE 3's S-CSCF, UE 3's AS (C6) ...      |
 |      |     |------------------------------------------------------->| INVITE with History-Info
 |<-----|<----|<---------------------------------------------------------| 200 OK
```

- **UE 2's AS diverts when the INVITE arrives** (TS 24.604 4.5.2.6.3 item 1, 4.6.7). The INVITE does not reach UE 2.
- **The caller is told** with **181 Call Is Being Forwarded** (TS 24.604 4.5.2.6.4), with UE 2 in P-Asserted-Identity and the History-Info of the diversion. The target's entry has `Privacy=history`, because the AS does not know whether UE 3 lets its identity be shown.
- **The diverted INVITE**, dialog C4 (TS 24.604 4.5.2.6.2):
  - the Request-URI is the target as a SIP URI with `user=phone` and the cause of the diversion (RFC 4458): `sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org;user=phone;cause=302`;
  - History-Info has two entries, UE 2 with index 1 and UE 3 with index 1.1 and `mp=1`, which tells that 1.1 was retargeted from 1 (RFC 7044 10.3):

    ```text
    History-Info: <sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org>;index=1
    History-Info: <sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org;user=phone;cause=302>;index=1.1;mp=1
    ```

  - the cause values are 302 for CFU, 486 for CFB, 408 for CFNR, 404 for CFNL and 503 for CFNRc (TS 24.604 Annex C). CFNRc is the diversion when the user cannot be reached. TS 24.604 4.5.2.6.6 recommends that the AS take a 408, 500 or 503 that comes with no provisional response other than 100 before it as a sign that the user is not reachable. This AS also takes no response at all as one (`divertOn` in `internal/mmtel/diversion.go`).
- **The S-CSCF sees a new Request-URI** with the ODI and runs UE 2's originating services after the diversion: the INVITE goes to the AS again with `orig-cdiv` (TS 24.229 5.4.3.3 step 3, RFC 8498). UE 2's outgoing barring would apply here to the call to UE 3 (TS 24.611 4.6.7). Then the S-CSCF turns the number into UE 3's SIP URI with ENUM (5.4.3.2 step 10) and the call goes on to UE 3 like any other call, through UE 3's own AS.

The AS limits a call to 5 diversions, the operator value in hss.yaml, by the entries with a cause in History-Info. After that it answers 480 (486 for CFB) with `Warning: 399 ... "Too many diversions appeared"` (TS 24.604 4.5.2.6.1).

## CFB: the callee is busy

UE 2 answers the INVITE of dialog C3 with **486 Busy Here**. UE 2's AS acknowledges it, sends UE 1 the 181, and diverts with `cause=486`; the entry of UE 2 in History-Info gets the Reason of the response, `Reason=SIP%3Bcause%3D486...` (TS 24.604 4.5.2.6.2.2 b, 4.5.2.6.3).

The 486 may come from a UE whose line is full, or from a user who turns the ringing call down: that user sets User Determined User Busy (UDUB), and the UE sends 486 (IR.92 2.2.4). CFB diverts the call in both cases (TS 22.030 6.4.2.3, TS 24.604 4.9.1.3). It does not divert a call that the callee turns down with another status, such as 603 (Decline).

## CFNR: nobody answers

UE 2 sets CFNR to UE 3 and its no reply timer to 5 seconds, and rings without answering. This is the ladder of one run, the frames of the dialogs numbered C1 to C6 in the order they appear:

```text
#7660  34.861 UE 1   -> P-CSCF C1 INVITE tel:+12025550102
#7775  34.876 S-CSCF -> MMTel  C1 INVITE   P-Served-User: <UE 1>;sescase=orig;regstate=reg
#7779  34.876 MMTel  -> HSS       UDR      (UE 1's MMTEL-Services)
#7803  34.880 MMTel  -> S-CSCF C2 INVITE   tel:+12025550102
#7817  34.884 I-CSCF -> HSS       LIR      (UE 2)
#7830  34.887 S-CSCF -> MMTel  C2 INVITE   P-Served-User: <UE 2>;sescase=term;regstate=reg
#7834  34.887 MMTel  -> HSS       UDR      (UE 2's MMTEL-Services)
#7843  34.891 MMTel  -> S-CSCF C3 INVITE   sip:+12025550102@...
#7855  34.894 P-CSCF -> UE 2   C3 INVITE
#7858  34.896 UE 2   -> P-CSCF C3 183      then PRACK and 200 dialog by dialog
#7953  34.919 UE 2   -> P-CSCF C3 180      UE 2 rings
#7964  34.922 S-CSCF -> MMTel  C3 180      P-Asserted-Identity: <UE 2>; the no reply timer starts
#7990  34.926 P-CSCF -> UE 1   C1 180      then PRACK and 200 dialog by dialog
#8082  39.924 MMTel  -> S-CSCF C3 CANCEL   Reason: SIP;cause=408;text="Request Timeout"
#8094  39.925 P-CSCF -> UE 2   C3 CANCEL   Reason: SIP;cause=408;text="Request Timeout"
#8101  39.926 UE 2   -> P-CSCF C3 487
#8125  39.928 MMTel  -> S-CSCF C2 199      Reason: SIP;cause=408
#8127  39.928 MMTel  -> S-CSCF C2 181      History-Info: <UE 2>;index=1, <...+12025550103...;cause=408?Privacy=history>;index=1.1;mp=1
#8164  39.932 P-CSCF -> UE 1   C1 181
#8256  39.941 MMTel  -> S-CSCF C4 INVITE   sip:+12025550103@...;user=phone;cause=408, History-Info
#8294  39.946 S-CSCF -> MMTel  C4 INVITE   P-Served-User: <UE 2>;orig-cdiv;regstate=reg
#8314  39.950 MMTel  -> S-CSCF C5 INVITE
#8326  39.958 S-CSCF -> I-CSCF C5 INVITE   sip:+12025550103@... (after ENUM)
#8343  39.961 S-CSCF -> MMTel  C5 INVITE   P-Served-User: <UE 3>;sescase=term;regstate=reg
#8356  39.964 MMTel  -> S-CSCF C6 INVITE
#8369  39.968 P-CSCF -> UE 3   C6 INVITE   History-Info
       ... UE 3's 183, 180 and 200 back to UE 1 on C1 ...
```

- **The first 180 starts the no reply timer** (TS 24.604 4.5.2.6.3 item 2); a 180 from another fork would not start it again. UE 2 sends its 180 when it alerts its user: after its 183, and with preconditions once they are met (RFC 3261 21.1.2; step 9 of [the call guide](call.md)). The timer is UE 2's `NoReplyTimer`, or else the operator's default of 20 seconds in hss.yaml (4.8.1).
- **When it expires, the AS cancels the leg to UE 2** with `Reason: SIP;cause=408` (4.5.2.6.3 item 2), 5.0 seconds after the 180 in this run. Each CSCF on the way copies the Reason into its own CANCEL (RFC 3326 2), so UE 2 learns why.
- **The 199 Early Dialog Terminated** ends the early dialog of UE 2 on dialog C2 (RFC 6228). UE 1's AS keeps its one early dialog with UE 1 and does not pass the 199 on, so UE 1 sees the 181 and then UE 3's responses on the same early dialog.
- From the 181 on, the call is diverted as for CFU, with `cause=408`.

If UE 2 answers 480 with Reason Q.850 cause 19 (no answer from the user), the AS takes it as the end of the no reply time too (4.5.2.6.6).

## CFNL: the callee is not registered

UE 2 sets CFNL to UE 3 and is not registered. The flow before the AS is the one of an unregistered callee with services:

1. The I-CSCF's **LIR** for UE 2 gets **DIAMETER_UNREGISTERED_SERVICE (2003)** with the capabilities, and the I-CSCF picks an S-CSCF (TS 29.228 6.1.4.1 step 3, 6.7).
2. That S-CSCF takes UE 2's profile with a **SAR** of **UNREGISTERED_USER** (TS 29.228 6.1.2.1) and evaluates the criteria of TERMINATING_UNREGISTERED (TS 24.229 5.4.3.3).
3. The INVITE reaches the AS with `P-Served-User: <UE 2>;sescase=term;regstate=unreg`. The AS's CFNL rule has the condition `<not-registered/>`, so it diverts at once with `cause=404` (TS 24.604 4.5.2.6.2, 4.6.7).

Without CFNL, the AS sends the INVITE back unchanged and the S-CSCF answers 480, which is what the call to the unregistered subscriber 3 in [Follow a voice call through the IMS](call.md) shows.

## Barring

- **Incoming (BAIC).** UE 2 sets `baic on`. UE 2's AS evaluates the incoming barring rules before any other service (TS 24.611 4.5.2.6.1, 4.6.7) and answers the INVITE with **603 Decline**. The call never reaches UE 2. A rule with the condition `<anonymous/>`, ACR, answers **433 Anonymity Disallowed** instead (RFC 5079).
- **Outgoing (BAOC).** UE 1 sets `baoc on`. UE 1's AS bars the call before it changes anything (TS 24.611 4.5.2.4.1) and answers **603**. It sends no INVITE toward the callee. A call to an emergency service is never barred.

Before either 603, the caller hears an announcement: `deploy/compose/mmtel.yaml` names the MRFC (`mrfc:`) and the announcement (`announcement: notice`). The AS asks the MRFC for it with an INVITE whose Request-URI names the prompt (RFC 4240 3), without SDP, and gives the caller a reliable 183 whose SDP points at the MRFP, with `P-Early-Media: sendonly` (TS 24.628 4.2.4 and Annex G). Once the caller has acknowledged the 183 with PRACK, the AS sends the MRFC its ACK, and the MRFP plays. When the announcement ends, the MRFC sends BYE, and the AS sends the 603 with `Reason: SIP;cause=603`. The incoming case in the capture:

```text
#11978 51.547 UE 1   -> P-CSCF C1 INVITE tel:+12025550102
#12124 51.580 S-CSCF -> MMTel  C2 INVITE   P-Served-User: <UE 2>;sescase=term
#12140 51.584 MMTel  -> MRFC   M  INVITE   sip:annc@mrfc...;play=/provisioned/notice, no SDP
#12161 51.588 MRFC   -> MMTel  M  200 OK   SDP offer: the MRFP 172.28.0.86, PCMU, sendonly
#12164 51.589 MMTel  -> S-CSCF C2 183      SDP answer from the MRFP, P-Early-Media: sendonly
#12187 51.591 P-CSCF -> UE 1   C1 183      then PRACK and 200 dialog by dialog
#12232 51.603 MMTel  -> MRFC   M  ACK      SDP answer: the caller's media, recvonly
#12248 51.626 MRFP   -> agw       RTP      PCMU, the announcement, on to UE 1
#12378 52.709 MRFC   -> MMTel  M  BYE      the announcement has ended
#12383 52.710 MMTel  -> S-CSCF C2 603      Reason: SIP;cause=603;text="Decline"
#12427 52.714 P-CSCF -> UE 1   C1 603      Reason: SIP;cause=603;text="Decline"
```

A caller whose INVITE does not take reliable provisional responses, or requires preconditions, gets the 603 at once, without the announcement. The guide to the MRF follows the MRFC and the MRFP in more detail.

BOIC and BOIC-exHC compare the country code of the called number with that of the home network, `1` in `deploy/compose/mmtel.yaml` (TS 24.611 4.9.1.4).

## CW and HOLD

IR.92 asks for call waiting done by the UE, not by the network (2.3.4). The callee's UE tells that a call waits with a 180 that carries `Alert-Info: <urn:alert:service:call-waiting>` (TS 24.615 4.5.5.3.2, RFC 7462), and the callee's AS passes it on, or takes the Alert-Info out when the operator's setting says that the caller does not learn of it, as in hss.yaml (TS 24.615 4.5.5.2.3).

`ue serve` takes a second call while it has one: it rings with that Alert-Info and does not answer by itself, and `POST /answer` puts the first call on hold and takes the waiting one (TS 24.615 4.5.5.3.3); a third call gets 486.

`scripts/e2e-mrf.sh` shows CW in the capture, and [the MRF guide](mrf.md) follows it; `TestCommunicationWaiting` in `internal/mmtel/waiting_test.go` and `TestServeTwoCalls` in `internal/ue/phone_test.go` check it in one process.

HOLD is a re-INVITE with `a=sendonly` that the AS passes on to the other leg as it came (TS 24.610 4.5.2.1); the in-process test `TestHoldThroughTheIMS` shows it.

## Take the MMTel AS out of service

An operator takes a node out of service without cutting what it serves: the node takes nothing new and goes on with what it has begun, until nothing is left. This is called a drain.

The AS has to go on with what it has begun, because every call it serves lives in the instance that took the INVITE. Both legs of the call carry that instance in their Contact, so the requests within the dialogs come back to it, and DNS leads the URI of a conference to the instance that is its focus. A commercial network runs several instances of the AS behind one server name in the filter criteria, and DNS spreads the new calls over them.

The node of the AS serves a maintenance API for this on port 8085, the listener of the `maintenance` section of `deploy/compose/mmtel.yaml`, next to the metrics that Prometheus scrapes there. The API asks for no password, so the port is not published on the host: send the requests from inside the container of the AS. The administrative state has the values of TS 28.622 5.3.1. In ITU-T X.731 8.1.1.3, `UNLOCKED` permits service to the users, `SHUTTINGDOWN` permits only the existing instances of use, and `LOCKED` prohibits service to the users. This AS refuses only the requests that start something new while it is not `UNLOCKED`, and still goes on with what it has begun once it is `LOCKED` (the lists after step 2).

1. Shut the AS down:

   ```sh
   docker compose exec mmtel sh -c '
   body="{\"administrative_state\":\"SHUTTINGDOWN\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mmtel/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   The answer ends with the state of the AS. With no call in progress it is `LOCKED` at once:

   ```json
   {"role":"mmtel","administrative_state":"LOCKED","operational_state":"ENABLED","users":0}
   ```

   `users` counts the work the AS has taken on and not yet finished: one for every INVITE outside a dialog, and every request of Ut it is answering. A call between two users is one, with the two legs the AS relays between.

   A conference counts as the call of the user that created it, which lasts as long as the conference does: a conference ends when its creator leaves (TS 24.147 5.3.2.7 item 3). Every INVITE that joins a conference here counts as one more, for as long as that participant stays: the one that dials into the focus, and the call of the dialling user's originating services when this same instance runs them too. A participant that the focus invited counts for none of its own, since the focus invites it on a REFER that comes within the dialog of the participant that asked for it.

   A request of Ut is a user while the XCAP server is answering it, which is as long as it takes the HSS to read or write a document.

   With a call up, the shut down leaves the AS `SHUTTINGDOWN`, and it becomes `LOCKED` once the last call has ended.

   `operational_state` says whether the AS can work (TS 28.622 5.3.3): it is `DISABLED` while no instance of the HSS takes its Sh requests, since the AS reads the settings of the served user's services for every initial INVITE and serves no call without them. `docker compose exec mmtel wget -qO- http://127.0.0.1:8085/maintenance/v1/state` shows the whole node.

2. Call UE 2 from UE 1:

   ```sh
   docker compose run --rm ue call tel:+12025550102
   ```

   The call ends with `500 Server Internal Error`.

```text
 UE 1         P-CSCF         S-CSCF         MMTel AS
 |  INVITE      |              |               |
 |------------->|  INVITE      |               |
 |              |------------->|  INVITE       |
 |              |              |-------------->|  P-Served-User: <UE 1>;sescase=orig
 |              |              |  503 Retry-After: 30
 |              |  500         |<--------------|
 |  500         |<-------------|               |
 |<-------------|              |               |
```

- The INVITE reaches the AS as in [A plain call through the AS](#a-plain-call-through-the-as): the S-CSCF matches the criteria of UE 1, the originating ones first, and sends the INVITE to the AS with `P-Served-User` and its original dialog identifier in the Route.
- The AS answers **503 Service Unavailable** with **Retry-After: 30**, and sends no INVITE on. A request outside a dialog starts something new, which the AS does not take while it is not `UNLOCKED`. Retry-After asks the client to send this server no other request for that many seconds (RFC 3261 21.5.4). No specification gives the value; 30 seconds is this project's choice.
- The AS asks the HSS for nothing: the refusal comes before the Sh read, so no UDR goes out for the refused call.
- The S-CSCF reads the 503 as a failure of the application server and sends the INVITE to the next instance that DNS gave it for the server name (RFC 3263 4.3). This network has one instance, so there is no other to try. TS 24.229 5.4.3.2 NOTE 25A describes the case with several: the S-CSCF takes another AS for the user's new sessions, while the one that answered goes on serving the sessions it holds.
- With no instance left, the S-CSCF applies the **default handling** of the criterion that sent the INVITE (TS 24.229 5.4.3.2, 5.4.3.3). `hss.yaml` gives the originating criteria **SESSION_TERMINATED**, so the call ends here: barring has to hold, and a call that went on without the AS would go through although the user barred it. The S-CSCF answers **500 Server Internal Error** of its own, since a proxy does not pass a 503 on (RFC 3261 16.7 step 6), and does not evaluate the criteria of lower priority.
- The criterion of a call **to** the user is **SESSION_CONTINUED** instead, so a call that only the terminating criterion sends to the AS goes on to the callee without the services of this AS: the S-CSCF carries on with the criteria after it, and with none left sends the INVITE to the callee's contact. In this call the originating criterion matches first and ends it, so the terminating one is never reached.
- The P-CSCF passes the 500 on to UE 1.

While it is not `UNLOCKED`, the AS goes on with what it has begun and refuses what would start something new.

It goes on with:

- **Every request within the dialogs it holds**, so the calls it has, their diversions, their holds and the conferences it is the focus of end as they would have. A SUBSCRIBE within the dialog of a subscription the AS has is one of them, so a subscriber can still refresh or end what it has (RFC 6665 4.1.2.3).
- **Every request that names a conference this instance hosts**: the INVITE of a user that dials in or comes back after leaving (TS 24.147 5.3.2.4.1), the INVITE to that same URI that the filter criteria give the AS for the dialling user's originating services, and a SUBSCRIBE that starts a subscription to the conference event package. That conference runs in this instance alone, since DNS leads its URI here and no other instance has its dialogs, so an AS that refused these would keep a conference in progress from its own participants.
- **The INVITE of a call that an AS diverted**, which the S-CSCF hands to the AS again for the originating services of the diverting user, with `orig-cdiv` in P-Served-User (TS 24.229 5.4.3.3 step 3). The call began before the shut down, and the filter criterion of that session case ends the session when the AS fails, so a 503 would end a call in progress.
- **An OPTIONS outside a dialog**, which it answers with 200 as ever (RFC 3261 11.2). The request asks what the node can do, and the node is alive.
- **A request of Ut that the XCAP server has begun to answer.**

It answers 503 to:

- **The INVITE of a new call**, which the filter criteria of a served user send it, as the ladder above shows.
- **The INVITE to the conference factory URI**, which would create a conference here (TS 24.147 5.3.2.3.1).
- **An INVITE or an initial SUBSCRIBE to a conference URI that this instance does not host**, which is as new to it as any other session. A conference gives its URI up when it ends (5.3.2.7).
- **A new request of Ut.** The XCAP server stands beside the AS on a listener of its own, and it takes the administrative state of the AS, so taking the AS out of service takes Ut with it. `docker compose run --rm ue xcap get` then gets a 503 of HTTP, with a Retry-After of its own: the status says that the server cannot take the request now because of scheduled maintenance, and Retry-After how long the client should wait (RFC 9110 15.6.4, 10.2.3). The user loses nothing by it. The documents live in the HSS, which every instance reads and writes, so the same request reaches the same documents through any other instance of the AS. Once a shut down has made the AS `LOCKED`, no request of Ut is left in it, so the operator can stop the node without cutting one short.

3. Unlock the AS with the same request and `UNLOCKED`:

   ```sh
   docker compose exec mmtel sh -c '
   body="{\"administrative_state\":\"UNLOCKED\",\"operator\":\"learner\"}"
   printf "PUT /maintenance/v1/functions/mmtel/administrative-state HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8085'
   ```

   The next call goes through the AS on both legs again.

In Wireshark, `sip.Status-Code == 503 && ip.src == 172.28.0.75` shows the 503 of the AS, and `sip.Status-Code == 500` the 500 after it. The PUT request travels over the loopback interface of the container, so the capture does not hold it.

The administrative state belongs to the process of the node: a node that starts again is `UNLOCKED`. `scripts/e2e-maintenance-sip.sh` runs these steps and checks the capture.

## Wireshark display filters

| Filter | What it finds |
| --- | --- |
| `sip.P-Served-User` | The INVITEs that the S-CSCF sends to the AS. `sip.P-Served-User contains "orig-cdiv"` finds the passes after a diversion, `contains "regstate=unreg"` those for a user who is not registered. |
| `sip.Route contains "odi="` | Requests to an AS, with the S-CSCF's original dialog identifier. |
| `sip.P-Charging-Vector` | The charging information, which stays inside the network: the P-CSCF removes P-Charging-Vector from what it sends to a UE. Add `contains "icid-value=<the value of one call>"` to see every dialog of that call. |
| `sip.History-Info` | Diverted INVITEs, and the 181s and 200s that report a diversion. |
| `sip.r-uri contains "cause="` | Diverted INVITEs, with the cause of RFC 4458. |
| `sip.Status-Code == 181` | The notifications of a diversion. |
| `sip.Status-Code == 199` | Early dialogs that ended. |
| `sip.Privacy` | Requests and responses that withhold an identity. |
| `sip.from.addr == "sip:anonymous@anonymous.invalid"` | Anonymous callers. |
| `sip.Method == "CANCEL" && sip.Reason` | CANCELs with a Reason, such as that of CFNR. |
| `http && ip.addr == 172.28.0.75` | Ut. `http.www_authenticate` finds the challenges, `http.request.method == "PUT"` the changes, `http.response.line matches "^etag:"` the versions. |
| `diameter.cmd.code in {306, 307} && ip.addr == 172.28.0.75` | The UDRs and PURs of the MMTel AS. `diameter.Service-Indication == "MMTEL-Services"` finds the reads of the service data, `== "Ut-Digest-Credential"` those of the Ut passwords. |
| `diameter.Experimental-Result-Code == 2003` | LIAs for a user who has services when not registered. |

`scripts/e2e-mmtel.sh` runs every filter of this table against the capture of this scenario: a filter that finds no frame fails the run.

## Where the code is

| Package or file | What it holds |
| --- | --- |
| `internal/mmtel/mmtel.go`, `call.go` | The AS as a routeing B2BUA: its UA, the order of each call, the leg toward each callee, and the responses of the AS's own. |
| `internal/mmtel/hooks.go`, `fields.go` | What the AS puts into the messages that cross between the two legs: the header fields of the other leg, the charging vector, and the record of the call. |
| `internal/b2bua` | The relay between the two dialogs of a call: the responses and PRACKs, the 2xx and its ACK, the requests within the dialogs in the order they came, the early dialogs of a fork, and the end of the call. The AS tells it what crosses (`Hooks`). |
| `internal/mmtel/sessioncase.go` | The order of the services in each session case. |
| `internal/mmtel/identity.go` | OIP, OIR, TIP, TIR. |
| `internal/mmtel/diversion.go` | CDIV: CFU, CFB, CFNR, CFNRc, CFNL, History-Info, the 181, the no reply timer. |
| `internal/mmtel/barring.go` | OCB, ICB, ACR. |
| `internal/mmtel/waiting.go` | CW. |
| `internal/mmtel/services.go`, `store.go` | The Sh read for each call, and the call records in the Store. |
| `internal/mmtel/maintenance.go` | What the AS tells the maintenance API of its node, and what it refuses while the operator has it out of service. |
| `internal/simservs` | The simservs and MMTelServices documents, their rules (RFC 4745), the XCAP node selectors and how the rules are evaluated. |
| `internal/xcap` | The XCAP server of Ut, HTTP Digest, and the client of the UE. |
| `internal/ue/xcap.go`, `cmd/ue/xcap.go` | `ue xcap` and the UE's supplementary services. |
| `internal/scscf/services.go` | P-Served-User, the ODI and the criteria of ORIGINATING_CDIV. |
| `internal/scscf/session.go` | The services of an unregistered callee, and the identity that the S-CSCF keeps from the callee's UE. |
| `internal/pcscf/identity.go` | The identity that the P-CSCF asserts in the callee's responses, and keeps from the caller's UE. |
| `internal/hss`, `deploy/compose/hss.yaml` | The service data and Ut passwords as repository data, and the four criteria. |
| `internal/mmtel/network_test.go` | Every service through the whole IMS in one process. |

## What this project simplifies

Each item has a `SIMPLIFIED:` comment in the code; `grep -rn "SIMPLIFIED:" internal cmd` lists them all.

| Where | What is left out | Why |
| --- | --- | --- |
| AS, TS 24.604 4.5.2.6.2.3 | The last History-Info entry is taken to be the served user's when it has a cause-param, rather than compared with the served user. | In this network a diverted request reaches the diverted-to user's AS only that way. The comparison would need the user's alias set. |
| AS, TS 24.604 4.5.2.6.4 | The 181 has no announcement (TS 24.628). | The call goes on to the target right after the 181. An announcement first would need the caller's media moved to the MRFP and then to the target, in an early dialog that the diversion may end with a 199. |
| AS, TS 29.364 8.1 | The AS does not subscribe to changes of the service data; it reads them again for each call. | Neither Sh-Subs-Notif nor the notifications are needed then. |
| AS, TS 24.611 4.9.1.4 NOTE 3 | The served user is taken to be at home, so BIC-Roam never holds. | Whether the user roams comes from its registration, which the AS does not get. |
| AS, RFC 3262 5 | When an INVITE without an offer forks beyond the AS, the caller answers the offer of the first early dialog, and the AS does not offer it those of the other early dialogs in an UPDATE of its early dialog. See [What happens to the offers of the other early dialogs](#what-happens-to-the-offers-of-the-other-early-dialogs). | The caller's answer to the first offer may still be on its way then, and a caller that does not allow UPDATE can take no other offer before the 200. No node of this project forks an INVITE. |
| AS, RFC 3261 12.2.2 | An instance of the AS that is created again under the same name does not carry on the calls of the earlier process. Each request within such a call, such as the BYE when a UE hangs up, gets 481 (Call/Transaction Does Not Exist). See [What a stopped AS leaves in the Store](#what-a-stopped-as-leaves-in-the-store). | Carrying a call on means taking a dialog that the UA did not set up, sending CSeq numbers above any that the earlier process sent, and setting up the relaying between the two legs again. The call records of the Store serve only to find the other leg of a dialog that a Replaces names. |
| AS, ITU-T X.731 8.1.1.3 | `LOCKED` prohibits service to the users, but a `LOCKED` AS goes on with what it has begun, as a `SHUTTINGDOWN` one does, and ends none of the calls and conferences it holds. | A shut down never leaves the AS `LOCKED` with any of them, since it becomes `LOCKED` once the last has ended; only a lock with a call up does. Refusing their requests would not end them either: a BYE that the AS refused would end the call for the user who sent it alone (RFC 3261 15.1.1), and the other leg would stay up. |
| XCAP, RFC 4825 8 | The xcap-caps document is read without authentication. | Sh finds a credential by a public identity, which only a document in a user's directory gives. The document holds nothing about any user. |
| XCAP, RFC 7616 3.4 and 5.5 | A nonce count that was seen before is not detected, so a replayed request is accepted until its nonce expires. | Keeping the counts needs a store that every instance shares. The If-Match on every PUT and DELETE turns a replay into 412 once the document has changed. |
| XCAP, TS 24.623 5.2.2 and 5.2.3.1, GSMA IR.92 2.2.2 | No GBA (TS 33.222, TS 24.109) and no authentication proxy. | GBA needs a BSF and Zh, too much to learn from here, and IR.92 only recommends it. |
| XCAP, TS 24.623 5.2.3.2.1 | A user who asks for another user's document with their own right password gets 401, not the 403 of a refused authorization (5.2.3.2.1 b). | Sh finds a Ut credential by the public identity of the XUI only, so the server can authenticate the owner of the document alone. The request is refused all the same. |
| XCAP, TS 24.623 5.2.1.2 and 5.2.3.3 | No subscription to document changes (xcap-diff, RFC 5875). | The UE reads the document again before each change instead. |
| XCAP, TS 24.623 5.3.1.3 and 5.3.2.5 | No password check or change with POST, and no password control of a service; a service under password control cannot be changed. | IR.92 2.3.9 lets the network leave 5.3.2.5 out, and Digest already authenticates the user. |
| XCAP, TS 24.623 5.2.3.1 and RFC 4825 8 | Ut is plain HTTP, without TLS. | The project does not encrypt signalling by default, so that captures can be read, as for SIP and Diameter. |
| simservs, TS 24.604 4.9.1.3, TS 24.611 4.9.1.4 | The conditions cp:sphere, cp:validity, ss:presence-status, ocp:external-list and ocp:other-identity are refused. | IR.92 2.3.8 and 2.3.9 do not ask for them, and there is no presence or list server. |
| simservs, TS 24.623 5.2.3.4 and 6.2 e | No service capability fragments (the *-serv-cap elements). | A change is checked against the services and conditions that the server takes. |
| simservs, TS 24.611 4.9.1.4 | The country of a number is its country code, so the NANP countries under 1 count as one; a number without a country code is in the user's country. | Number plans per country are out of scope. |
| simservs, TS 24.611 4.9.1.4 | The home network of BOIC-exHC is taken to be the home country. | There are no number ranges per network. |
| simservs, RFC 3261 19.1.4, RFC 3966 4 | Numbers are compared without their visual separators and parameters, SIP URIs by scheme, user and host. | The identities that an IMS network asserts need no more. |
| simservs, RFC 4745 7.1.3 | Domains are compared without percent-decoding or the `ToASCII` step. | IMS domains are ASCII. |
| simservs, TS 29.364 7.2.1 | Only OIP, OIR, TIP, TIR, CDIV, CW, HOLD and CB are modelled; the other services of the document are kept but not read. | They are what IR.92 2.3 asks the network for. |
| UE, GSMA IR.92 2.6 | The User-Agent of Ut is a plain product token, not built by the rules of GSMA PRD RCC.07. | No node of this project acts on the User-Agent. |
| UE, GSMA IR.92 2.3.2 | `ue xcap` takes the `-impu` of the command line as the XUI, not the default identity of the last registration. `ue serve` takes the default identity. | `ue xcap` needs no registration. For a softphone the two are the same; a VoLTE UE registers a temporary identity, so its services are set through `ue serve`. |
| S-CSCF, TS 24.229 5.4.3.3 step 12 | The privacy of History-Info entries (RFC 7044 10.1.2) is not applied. | A diverted call carries the entries of the diverting users as the AS wrote them. |
| I-CSCF, TS 24.229 5.3.2.1, 5.3.2.1A and 5.3.2.2 | No "orig" routing for an AS that acts on behalf of a user, and no other S-CSCF when the chosen one does not answer. | The conference focus, the one AS that sends on behalf of someone, sends to the S-CSCF, and this network has no redundant S-CSCF to choose. |
| HSS, TS 29.228 6.1.4.1 steps 2, 2a and 3 | A LIR for a PSI gets DIAMETER_ERROR_USER_UNKNOWN, as the HSS keeps no S-CSCF of a PSI user. No IMS restoration; the Originating-Request AVP is not read. | A request to a PSI finds the AS by DNS, and no I-CSCF of this project routes an originating request. |

### What happens to the offers of the other early dialogs

Such an offer, in a reliable provisional response, gets no answer and the response no PRACK, so that UAS ends its early dialog with a 5xx (RFC 3262 3).

### What a stopped AS leaves in the Store

A node that is told to stop ends its calls without a BYE and then removes their records, but it does not wait for the removals. When the instance is killed, or its process exits first, the record of a call stays in the Store with no time to live.

## Clean up

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

This stops the nodes and the UEs of every profile and keeps the images, so the next guide starts without a new build. To delete the images as well, see [Stop the system](capture.md#stop-the-system).
