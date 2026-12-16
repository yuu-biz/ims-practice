# What application servers add

You call a phone that forwards its calls, and another phone rings. You call someone who bars incoming calls, and the call is rejected after an announcement. You call with your number withheld, and the other party sees an anonymous caller. The users see only the results, and what decides them is not the CSCFs on the path of the INVITE. The CSCFs do not hold the settings, such as which subscriber enabled forwarding and which number they chose. What decides is the application server (AS) that the S-CSCF invokes. Application servers also handle outgoing call barring, number withholding, short messages and announcements played before rejecting a call.

This chapter follows at which node of this setup each service that users see is added, and in which signal it shows. The first half maps forwarding, barring, withholding, announcements and short messages to the nodes that add them and to the signals. The second half follows, in the Route and P-Served-User headers, how the S-CSCF hands the INVITE to the AS and how the call goes on with the INVITE that the AS sends back. The S-CSCF matches each request against the initial filter criteria (iFCs) in the user's profile, and hands the request to the AS of the criterion that matched. It puts the AS first in Route and itself second, with an original dialog identifier (ODI) on its own URI. When the AS sends the request back, the request comes to the S-CSCF with the ODI, and the S-CSCF goes on matching after the criterion that matched.

The function that evaluates the conditions of the iFCs, the order in which the AS runs the services, and the decisions on the diversion timer and on updates of the settings are explained in the intermediate chapter [iFC and the supplementary services of the MMTel AS](mmtel.md), tied to the clauses of the specifications and to the functions.

## The setup of this chapter

The example is the `deploy/compose` setup. The flow of setting up and ending a call is in the introductory chapter [One call](first-call.md), and the nodes that an INVITE goes through in this setup, with the headers that decide their roles, are in [From a number to the other phone](call.md). This chapter builds on [Three things that registration settles](registration.md) for how the S-CSCF gets the user's profile at registration. UE 1 (`tel:+12025550101`) calls UE 2 (`tel:+12025550102`), and UE 3 (`tel:+12025550103`) is where UE 2's calls are forwarded. The service nodes of this chapter are these three.

| Node | Role in Compose | What it takes care of |
| --- | --- | --- |
| MMTel AS | `mmtel` | The supplementary services of telephony: presenting and withholding identities, call forwarding, barring, call waiting and hold. Their settings over Ut. The focus of a conference. |
| IP-SM-GW | `ipsmgw` | The bridge between short messages carried in SIP MESSAGEs and the service centre (SC) of the SMS network. |
| MRF | `mrfc` and `mrfp` | The audio that the network plays itself: announcements, alerting tones and the mix of a conference. The MMTel AS asks for it. |

The MRF is not a server that an iFC invokes. The MMTel AS asks the MRF for audio on its own decision. This chapter treats it with the ASs as a resource that the AS uses.

## The services users see, and the nodes that add them

For each result that users see, the table gives the node that adds it and what shows in the signalling.

| What the users see | The node that adds it | What shows in the signalling |
| --- | --- | --- |
| UE 1 calls UE 2, and UE 3, the forwarding target, rings (call forwarding) | the MMTel AS for UE 2 | A 181 Call Is Being Forwarded to the caller. `cause=302` on the Request-URI of the diverted INVITE |
| A call to UE 2, who bars incoming calls, is rejected after an announcement (incoming barring) | the MMTel AS for UE 2, and the MRF | A 183 with the SDP of the announcement and `P-Early-Media: sendonly`, then 603 Decline |
| A call from UE 1, who bars outgoing calls, is rejected after an announcement (outgoing barring) | the MMTel AS for UE 1, and the MRF | A 183, then 603. The AS sends no INVITE of its own onwards |
| A call with the number withheld shows the other party an anonymous caller | the MMTel AS for UE 1, and UE 2's S-CSCF | `Privacy: id` and an anonymous From. The INVITE that reaches UE 2 has no P-Asserted-Identity |
| The caller sees the number of the party that answered | UE 2's P-CSCF | The P-Asserted-Identity of UE 2's 200 OK |
| While the call alerts, the caller hears the alerting tone that the callee chose | the MMTel AS for UE 2, and the MRF | An INVITE from the AS to the MRFC |
| Sending and receiving short messages | the IP-SM-GW | SIP MESSAGE |

Each result is decided by the settings of a user. Whether to forward, to bar, or to withhold the number is set by the user over Ut, and the settings are in the HSS. The AS reads them for each call and, by them, changes the INVITE, rejects it, or sends it to another target. The CSCFs do not read the settings; they only hand requests to the AS by the iFCs. Within one call, outgoing barring and withholding are added by the AS acting for the caller, and forwarding and incoming barring by the AS acting for the callee. What tells the AS which of the two it is acting as is P-Served-User, in the second half of the chapter.

### The supplementary services of the MMTel AS

Telephony in IMS is the MMTel service (TS 24.173). The MMTel AS takes care of the supplementary services that the telephone network has offered besides the call itself. Which of them a VoLTE network offers is in GSMA IR.92 2.3.

| Service | What it does | Which side runs it |
| --- | --- | --- |
| OIP, OIR | present or withhold the caller's identity | withholding on the originating side, presenting on the terminating side |
| TIP, TIR | present or withhold the identity of the party that answered | presenting on the originating side, withholding on the terminating side |
| CDIV (CFU, CFB, CFNR, CFNRc, CFNL) | forward a call to another number | terminating side |
| CB (BAOC, BOIC, BAIC, ACR and others) | bar outgoing or incoming calls | outgoing barring on the originating side, incoming barring on the terminating side |
| HOLD, CW | hold, and call waiting | the re-INVITE of a hold is passed on; call waiting is done by the UE, and the AS decides what the caller is told |

For each call, the AS reads the settings of the served user (the user of P-Served-User) from the HSS over Sh. The settings are an XML document of XCAP simservs, and the user turns a service on by changing a rule of that document over Ut. The AS keeps no copy, so any instance of the AS can take any call. How each service decides, and how the settings document is updated, are followed in the chapter [iFC and the supplementary services of the MMTel AS](mmtel.md).

### The MRF that the MMTel AS uses

Some supplementary services need audio: the announcement before a barred call is rejected, the alerting tone that the callee chose (CAT), and the conference of three. The AS makes no audio. The node of the IMS that makes media of its own is the MRF (TS 23.228 4.7).

![The MMTel AS asks the MRFC over Mr', the MRFC drives the MRFP over Mp, and the RTP of the MRFP reaches the UE through the IMS-AGW](figures/08-mrf.roles.media.svg)

The MRF has two parts. The MRFC talks SIP, takes the INVITE of the AS, and decides which media resources it needs. The MRFP handles RTP: it plays audio and mixes the voices of the parties of a conference. The AS names what to play in the Request-URI.

| A Request-URI that the AS sends | What it asks for |
| --- | --- |
| `sip:annc@mrfc...;play=/provisioned/notice` | play the announcement `notice` once |
| `sip:annc@mrfc...;play=/provisioned/cat1;repeat=forever` | play the alerting tone `cat1` until the AS stops it |
| `sip:conf=conf-...@mrfc...` | join the mix of a conference |

The AS decides to play, and the MRFP plays. With this split, the decision on which call hears what and when stays in the AS, which reads the user's settings. The chapter [Announcements, ringback tones and conferences of the MRF](mrf.md) has the details.

### The role of the IP-SM-GW

A short message travels in the body of a SIP MESSAGE. But the node that stores and delivers short messages is the service centre of the SMS network. The IP-SM-GW is the AS that stands between the two networks.

- When the user registers, the S-CSCF sends the IP-SM-GW a third-party REGISTER by the criterion of priority 0. That tells the IP-SM-GW that the user can take short messages in the IMS.
- A MESSAGE that the user sends reaches the IP-SM-GW by the originating criterion of priority 1. The IP-SM-GW takes the MESSAGE and ends it there, and passes the short message in it to the service centre.
- A short message for the user comes from the service centre to the IP-SM-GW, which builds a MESSAGE of its own and sends it to the user.

This chapter names only the role of the IP-SM-GW. Reports, storing and sending again are in the intermediate chapter [Delivering SMS and reporting on it](sms.md).

## The reference points of an AS

![The S-CSCF hands requests to the MMTel AS over ISC; the AS reads settings from the HSS over Sh, the UE changes them over Ut, and the AS asks the MRFC for audio over Mr'](figures/07-mmtel.where.mrf.svg)

An AS talks SIP with no UE directly. A request of the UE reaches the P-CSCF over Gm and the S-CSCF over Mw, and the S-CSCF hands it to the AS over ISC. ISC is the SIP reference point between the S-CSCF and an AS.

The user's settings, on which the AS decides, are in the HSS, not in the AS. The AS reads them from the HSS over Sh for each call. To change them, the UE sends HTTP requests to the AS over Ut. The MMTel AS takes the Ut requests as an XCAP server and writes the same settings to the HSS over Sh. When audio is needed, the AS asks the MRFC over Mr'.

| Reference point | Between | Protocol | What it carries |
| --- | --- | --- | --- |
| ISC | the S-CSCF and an AS | SIP | the requests that match an iFC |
| Cx | the S-CSCF and the HSS | Diameter | the profile with the iFCs, at registration |
| Sh | an AS and the HSS | Diameter | the service settings of each user |
| Ut | the UE and an AS | HTTP (XCAP) | the settings that the user changes |
| Mr' | an AS and the MRFC | SIP | requests for announcements, tones and conferences |

## How the S-CSCF hands a request to an AS

### The iFCs arrive with registration

When the S-CSCF accepts a registration, it gets the user's profile from the HSS with a SAR ([Why a UE sends REGISTER twice](registration-two-registers.md)). The profile lists iFCs. Each iFC says which requests go to which server (TS 29.228 Annex E). The HSS of this setup gives every subscriber these six criteria.

| Priority | Matching requests | Destination |
| --- | --- | --- |
| 0 | REGISTER | IP-SM-GW |
| 1 | a MESSAGE with a short message that the user sends | IP-SM-GW |
| 10 | an INVITE that a registered user makes | MMTel AS |
| 11 | an INVITE to a registered user | MMTel AS |
| 12 | an INVITE to a user who is not registered | MMTel AS |
| 13 | an INVITE that the AS diverted away from a call to the user | MMTel AS |

The four criteria for INVITE are split by what the request is to the user (the session case). So the INVITE of one call reaches the AS acting for the caller by the criterion of priority 10 at the caller's S-CSCF, and the AS acting for the callee by the criterion of priority 11 at the callee's S-CSCF. Whether the call ends or goes on when the AS does not answer is also set per criterion. How the criteria are written, the function that evaluates them, and what happens when the AS does not answer are followed in the chapter [iFC and the supplementary services of the MMTel AS](mmtel.md#when-a-criterion-matches).

### The request goes to the AS of the matching criterion

The S-CSCF orders the criteria by priority, smallest first, and tries them from the top. When UE 1 calls UE 2, the INVITE matches the criterion of priority 10 at the caller's S-CSCF.

![The S-CSCF matches UE 1's INVITE against the iFCs, adds P-Served-User, a Route with the ODI and a Record-Route, and sends it to the MMTel AS](figures/07-mmtel.ifc.send.svg)

The INVITE that the S-CSCF sends to the AS gets two headers for invoking the AS. One is Route: the AS first, then the S-CSCF's own URI with the ODI.

```text
Route: <sip:mmtel.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>,<sip:scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr;odi=...>
```

The INVITE reaches the AS first, and when the AS sends it back it comes to the S-CSCF. The ODI is a random string, and the S-CSCF stores how far it got with the criteria under that value (TS 24.229 5.4.3.4).

The other is P-Served-User. It tells the AS whom the request is for, and in which case. One MMTel AS serves both ends of a call, so the AS reads this to decide whether to run the originating services or the terminating ones.

```text
P-Served-User: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;sescase=orig;regstate=reg
```

Besides these, the S-CSCF adds a Record-Route with its own URI when the request creates a dialog, as an INVITE does. TS 24.229 leaves it to operator policy whether a request to an AS in the trust domain is record-routed (5.4.3.2 step 13, 5.4.3.3 step 13), and this S-CSCF always adds it. So the later requests inside the dialog pass the S-CSCF too. How Record-Route decides the path of a dialog is in the chapter [Transactions, dialogs and media negotiation in a call](call-signaling.md#the-nodes-that-add-record-route-and-what-each-keeps-during-the-call).

The code that makes Route and P-Served-User, and how the AS reads the P-Served-User it gets, are in the chapter [iFC and the supplementary services of the MMTel AS](mmtel.md#the-as-learns-the-side-from-p-served-user).

## When the AS sends the request back, the S-CSCF goes on with the next criterion

What an AS does differs from AS to AS. The S-CSCF does not know what is inside an AS, so it sends every AS the request with an ODI in the same way.

- **The MMTel AS sends it back.** The AS answers the INVITE it got as a UA, and sends a new INVITE with a Call-ID of its own along the rest of the Route. The new INVITE comes back to the S-CSCF with the ODI. An AS of this kind is a routeing B2BUA (TS 24.229 5.7.5).
- **The IP-SM-GW does not.** It takes the MESSAGE as a UA and ends it there (TS 24.229 5.7.2), and passes the short message on to the service centre.

The S-CSCF reads the state it stored under the ODI of the request that came back, and goes on matching after the criterion that matched. The same request never goes to the same AS again. When no criterion is left, the request goes on to its destination: on the originating side, to the network of the number; on the terminating side, to the callee's UE.

So one call goes through the MMTel AS twice: first the S-CSCF of UE 1 sends it there with an originating criterion, then the S-CSCF of UE 2 with a terminating criterion.

![UE 1's INVITE goes from the S-CSCF to the MMTel AS for UE 1 and back, through the I-CSCF to the S-CSCF of UE 2, to the MMTel AS for UE 2 and back, and then to UE 2](figures/07-mmtel.odi.whole.svg)

In the capture of the guide, the frames of a plain call with every service off that concern the AS come in this order (the frame numbers are left out).

```text
UE 1   -> P-CSCF  C1 INVITE tel:+12025550102
S-CSCF -> MMTel   C1 INVITE  P-Served-User: <UE 1>;sescase=orig;regstate=reg, Route: mmtel, scscf;odi
MMTel  -> HSS        UDR  Data-Reference 0 (RepositoryData), Service-Indication MMTEL-Services, UE 1
HSS    -> MMTel      UDA 2001 with UE 1's MMTelServices
MMTel  -> S-CSCF  C2 INVITE  same icid-value, Route: scscf;odi
I-CSCF -> HSS        LIR  sip:+12025550102@...
S-CSCF -> MMTel   C2 INVITE  P-Served-User: <UE 2>;sescase=term;regstate=reg
MMTel  -> S-CSCF  C3 INVITE  same icid-value
P-CSCF -> UE 2    C3 INVITE
```

Each time the AS gets an INVITE, it reads the settings of the served user with a UDR. With the default settings it changes nothing and sends a new INVITE back. The Route of the INVITE that the AS sends back holds only the S-CSCF with the ODI.

Each new INVITE of the AS splits off a dialog. UE 1 to UE 1's AS is the first dialog, UE 1's AS to UE 2's AS the second, and UE 2's AS to UE 2 the third. These are C1, C2 and C3 in the frames above. Each has its own Call-ID, tags and CSeq. A capture filtered on one Call-ID shows a third of the call. Inside the network, all three dialogs carry the same icid-value of the P-Charging-Vector, which ties them into one call.

The figure draws the MMTel AS in two places, but in this setup it is one instance: above when it runs UE 1's services, below when it runs UE 2's.

With forwarding, the AS acting for UE 2 sends the INVITE back to UE 3 instead of UE 2. The S-CSCF takes it as a diversion and sends the INVITE to the AS once more by the criterion of priority 13. So a diverted call has more dialogs. Which condition changes what is followed in the chapter [iFC and the supplementary services of the MMTel AS](mmtel.md).

## What the standard settles, and what this implementation chooses

| Item | The standard | This implementation |
| --- | --- | --- |
| The order of the iFCs, and how a request goes to an AS | TS 24.229 5.4.3.2 (originating) and 5.4.3.3 (terminating): by priority, with the AS and the S-CSCF with an ODI in Route | as the standard says |
| `sescase` and `regstate` of P-Served-User | operator policy decides whether to add them | the S-CSCF always adds them |
| Record-Route on a request to an AS | for an AS in the trust domain, operator policy decides whether to add it (TS 24.229 5.4.3.2 and 5.4.3.3, step 13) | the S-CSCF always adds it to a request that creates a dialog |
| How an AS acts | an AS may act as a UA, a proxy or a B2BUA (TS 24.229 5.7) | the MMTel AS is a B2BUA for every service; the IP-SM-GW is a UA |
| The settings that the AS reads | after an AS has read the settings from the HSS, it should subscribe to notifications of their changes (TS 29.364 8.1); the subscription is Sh-Subs-Notif, SNR and SNA in Diameter (TS 29.328 6.1.3) | it does not subscribe and reads them for each call, a simplification that leaves out the subscription |
| Which calls an AS gets | the operator writes the iFCs | every INVITE of every subscriber goes through the MMTel AS |

## What the tests check

- `TestPServedUser` in `internal/scscf/services_test.go`. A request that the S-CSCF sends to an AS carries the served user, the session case and the registration state in P-Served-User, and a request that leaves for the destination or the UE carries none.
- `TestRequestBackFromAProxyAS` in the same file. When an AS sends back a request with the ODI, the S-CSCF goes on with the next criterion, and with none left sends it to the destination. `TestTerminatingApplicationServer` checks the same on the terminating side.
- `TestPlainCallThroughTheAS` in `internal/mmtel/network_test.go`. With the default settings document, a call goes through the MMTel AS on both sides and connects, media and all, as it would without it.
- `TestOneICIDThroughTheIMS` in `internal/mmtel/charging_network_test.go`. Every node of the three dialogs gets the same icid-value, and no UE gets a P-Charging-Vector.

The author ran these tests and saw them pass. The values in the tables are those of `deploy/compose/hss.yaml` and of the guide. The order of the frames is that of the capture in the guide. The figures are diagrams of how this setup behaves, drawn from the guide. They are not captures. The clause numbers are those of TS 24.229 V20.1.0, the edition of the guide.

## Seeing it in the guides and slides

To see P-Served-User and the ODI in a real INVITE, the section "A plain call through the AS" of the guide [Supplementary services with the MMTel AS](../../guide/en/mmtel.md#a-plain-call-through-the-as) lists the frames of a capture. The third-party REGISTER to the IP-SM-GW is in the guide [Follow a short message through the IMS](../../guide/en/sms.md). In the slides, the scenes "Where supplementary services run" and "The ODI, and three dialogs for one call" of the [supplementary services deck](../../../slides/decks/en/07-mmtel.md) show the figures of this chapter step by step.

The conditions of the iFCs and the decisions behind each service of the MMTel AS are traced in detail in the intermediate chapter [iFC and the supplementary services of the MMTel AS](mmtel.md).

The next chapter looks at what changes before and beneath registration and calls when a mobile phone uses the IMS, and at the border with another operator's network. [Mobile access and other operators' networks](access-and-borders.md)
