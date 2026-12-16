# Announcements, ringback tones and conferences of the MRF

A caller hears a short tune while the callee's phone rings, and the callee chose that tune. The callee's MMTel AS decided to play it, and the MRFP of the MRF plays it. The AS reads the user's settings and decides what to play and when. The MRF plays the audio it is asked for, and in a conference it mixes the voices of the parties.

The AS sends the MRFC an INVITE whose Request-URI names what to play, without SDP. The MRFC answers with a 200 that has the offer of a termination of the MRFP, and the AS answers the caller's offer itself with that SDP. The audio comes before anyone has answered the call, so the AS allows it as early media with a reliable provisional response and `P-Early-Media: sendonly`. Only when the AS knows from the PRACK that the caller has that response does it send the ACK to the MRFC, and that is when the MRFP starts to play.

This chapter follows the uses of the MRF in three questions.

1. [How does the AS play audio before the answer, and choose when the play starts](#how-does-the-as-play-audio-before-the-answer-and-choose-when-the-play-starts). The INVITE without SDP, early media, and the announcement before a barred call is rejected.
2. [Who asks for the tone the callee chose, when, and how does it reach the caller](#who-asks-for-the-tone-the-callee-chose-when-and-how-does-it-reach-the-caller). CAT, and what happens when the call waits.
3. [How is a conference of three made, and when does it end](#how-is-a-conference-of-three-made-and-when-does-it-end). The conference URI, the mix, the conference event package, a party that comes back, and the end of the conference.

The split between the MRFC and the MRFP and how the AS asks with a Request-URI are common to the three parts, and come first. Each part starts with the chapters it builds on. Each part follows, condition by condition, which function decides what, which state changes, and what the outcome is (a response, a request sent, a resource held), with the clauses of the specifications and the functions of this implementation. At the end come tables of the lifetime of the resources of the MRF, of the conditions and outcomes, and of what the standard asks and what this implementation chooses.

## The setup and the editions of this chapter

The example is the `deploy/compose` setup. For the announcement and the ringback tone, UE 1 (`tel:+12025550101`, 172.28.0.100) is the caller and UE 2 (`tel:+12025550102`, 172.28.0.101) the callee. The conference is made with phone1, phone2 and phone3 of the `phones` profile, because it needs UEs that keep two calls and are put on hold and merged from the Lab screen. UE 1 and UE 2 are UE simulators that start for one command and end, while phone1 to phone3 stay up and do what the Lab asks. The MMTel AS is 172.28.0.75, the MRFC 172.28.0.85, the MRFP 172.28.0.86.

The whole chapter builds on two things. The AS as a B2BUA that holds three dialogs for a call is in the chapter [iFC and the supplementary services of the MMTel AS](mmtel.md#the-odi-and-three-dialogs), and the contexts and terminations of the media relay (the IMS-AGW) are in the chapter [From a number to the other phone](call.md#the-voice-goes-through-the-relay). Why the AS uses the MRF at all is in [What application servers add](services.md#the-mrf-that-the-mmtel-as-uses).

The figures and the lists of frames name the dialogs as that chapter does: `C1` is the dialog between UE 1 and the originating AS, and `C3` the one between the terminating AS and UE 2. The dialog between an AS and the MRFC is `M`.

The clause numbers are those of the editions of the guide: TS 23.228 V20.1.0, TS 24.229 V20.1.0, TS 24.182 V19.0.0 (CAT), TS 24.628 V19.0.0 (announcements and early media), TS 24.611 V19.0.0 (barring), TS 24.615 V19.0.0 (CW), TS 24.147 V19.0.0 (conferences), TS 23.333 V19.0.0 (MRFP), RFC 4240, RFC 4575 and GSMA IR.92 v24.0.

## The MRFC and the MRFP

![The MMTel AS asks the MRFC over Mr', the MRFC drives the MRFP over Mp, and the RTP of the MRFP reaches UE 1 through the IMS-AGW](figures/08-mrf.roles.media.svg)

The MRF is the node of the IMS that makes media of its own (TS 23.228 4.7). It has a SIP side, the MRFC, and an RTP side, the MRFP.

- The **MRFC** speaks SIP. An AS asks it for a service with an INVITE, and the MRFC decides which media resources that takes and has the MRFP make the terminations.
- The **MRFP** handles RTP. It plays audio on a termination, and adds up the audio of several terminations to give each of them a mix (TS 23.333 6.2.9).

| Reference point | Between | In this project |
| --- | --- | --- |
| Mr' | the AS and the MRFC | SIP, straight from the MMTel AS. Mr, from the S-CSCF, is not used. |
| Mp | the MRFC and the MRFP | H.248 in the standard (TS 29.333). Here a small HTTP API on port 8080, with one operation per H.248 command. |
| Cr | the AS and the MRFC | Prompts and media control commands. Not built: the MRFP plays the WAV files it has. |

The operations of Mp are to add a termination, to modify one (its mode, its peer address, what it plays), to subtract one, and a Notify that a play has ended. The AS asks for media, not the S-CSCF (TS 23.218). The MRFP is the same relay as the media relay that the P-CSCF controls (the IMS-AGW), with announcements and mixing added. RTP between a UE and the MRFP goes through the IMS-AGW.

## The AS asks with a Request-URI

The AS names the service in the user part of the Request-URI of its INVITE to the MRFC. RFC 4240 sets the form.

| Request-URI | Service |
| --- | --- |
| `sip:annc@mrfc...:5060;play=/provisioned/notice` | Play `notice` once. |
| `sip:annc@...;play=/provisioned/cat1;repeat=forever` | Play `cat1` until the AS ends the dialog. |
| `sip:conf=conf-dqbrsch57wy3@mrfc...` | Join that conference, which the first INVITE creates. |

`annc` plays, and `conf=` joins a conference (RFC 4240 3, 5). `play=` names a file in the configuration of the MRFP: `deploy/compose/mrfp.yaml` maps `notice`, `cat1` and `cat2` to the WAV files of `deploy/announcements`. The AS builds this URI in the following function.

[internal/mmtel/mrf.go](../../../internal/mmtel/mrf.go)

```go
func (as *AS) announcementURI(name string, repeat int) (string, error) {
	if as.cfg.MRFC == "" {
		return "", errNoMRFC
	}
	u, err := sip.ParseURI(as.cfg.MRFC)
	if err != nil {
		return "", err
	}
	u.User = "annc"
	u.Params.Set("play", "/provisioned/"+name)
	switch {
	case repeat < 0:
		u.Params.Set("repeat", "forever")
	case repeat > 0:
		u.Params.Set("repeat", strconv.Itoa(repeat))
	}
	return u.String(), nil
}
```

The inputs are the name of what to play, `name`, and how many times, `repeat`. From the URI of the MRFC in the configuration, it sets the user part to `annc`, and `play` to `/provisioned/` and the name. A negative `repeat` gives `repeat=forever`, a positive one that count. An announcement asks with 0 (once), a ringback tone with -1 (until stopped). The `conf=` URI of a conference comes in the part on conferences.

## How does the AS play audio before the answer, and choose when the play starts

This part follows, with the announcement before a barred call is rejected, how the AS orders its steps with the MRFC and its steps with the caller. It builds on how an SDP offer and answer are settled in a reliable 183 that a PRACK confirms ([Transactions, dialogs and media negotiation in a call](call-signaling.md#a-prack-confirms-the-183-that-carries-the-answer)), and on when the barring services have the AS reject a call ([iFC and the supplementary services of the MMTel AS](mmtel.md#barring)).

The answer first. The AS sends the MRFC an INVITE without SDP, and gets the offer of the MRFP in the 200. It answers the caller itself with that SDP, and `P-Early-Media: sendonly` shows that the network allows the audio. Once the caller has sent its PRACK, the AS sends the ACK, and the MRFP starts to play at that ACK. What decides when the play starts is when the AS sends the ACK.

### An INVITE without SDP lets the AS choose when the play starts

![The MRFC answers the INVITE without SDP with a 200 that has the offer of a termination of the MRFP](figures/08-mrf.early.offer.svg)

The INVITE that the AS sends the MRFC has no SDP.

[internal/mmtel/mrf.go](../../../internal/mmtel/mrf.go)

```go
	inv := sip.Invitation{RequestURI: uri, From: c.as.uri()}
	if pcv := chargingVector(c.in.Request); pcv != "" {
		inv.Headers = append(inv.Headers, sip.HeaderField{Name: "P-Charging-Vector", Value: pcv})
	}
	out, err := ua.Invite(inv)
```

The `sip.Invitation` has a Request-URI, a From and a P-Charging-Vector, and no body. An MRFC that gets an INVITE without an offer has the MRFP make a termination, and returns its offer (the MRFP's 172.28.0.86, PCMU, `sendonly`) in the 200. The answer then goes in the ACK that the AS sends. The MRFP starts to play once the ACK arrives (TS 24.229 5.8.2.2.1). So an INVITE without an offer lets the AS choose, by when it sends the ACK, when the play starts. With the P-Charging-Vector, the dialog with the MRFC has the icid-value of the caller's call too, and the Lab draws it in the ladder of that call.

### Early media and P-Early-Media

![The AS answers the caller's offer itself with the SDP of the MRFP, and a 183 with P-Early-Media reaches UE 1](figures/08-mrf.early.early.svg)

No one has answered the call yet, so the audio to the caller is early media. The AS uses the gateway model of TS 24.628 Annex G: it answers the caller's offer itself with the SDP of the MRFP. It puts `P-Early-Media: sendonly` on the provisional response with that answer, to show that the network allows the audio (RFC 5009). The caller's UE plays the audio that arrives instead of a ringing tone of its own (TS 24.628 4.7.2.1).

The model needs a caller that takes reliable provisional responses. The AS checks that first.

[internal/mmtel/announcement.go](../../../internal/mmtel/announcement.go)

```go
// earlyMediaOffer is the caller's SDP offer when the MRF can play early
// media to it: the INVITE has an offer with PCMU, and the caller
// takes reliable provisional responses, which the gateway model needs
// (TS 24.628 G.1). A caller that requires preconditions gets none: the
// MRFC writes no precondition attributes.
func (c *call) earlyMediaOffer() (sdp.Session, bool) {
	req := c.in.Request
	if !req.Supports(sip.Option100rel) && !req.Requires(sip.Option100rel) || req.Requires(sip.OptionPrecondition) {
		return sdp.Session{}, false
	}
	offer, err := sdp.Parse(req.Body)
	if err != nil || !hasPCMU(offer) {
		return sdp.Session{}, false
	}
	return offer, true
}
```

The input is the caller's INVITE. A caller without `100rel` in Supported or Require, and a caller that requires preconditions, get no early media from the MRF. The MRFC writes no precondition attributes, so it cannot answer a caller that requires them. An offer without PCMU gets none either: the MRFP plays PCMU only. In any of these cases the AS plays nothing and goes on at once; for barring, it answers 603 at once. The ringback tone of the next part uses this function in the same way. To require preconditions is to put `precondition` in the `Require` of the INVITE. A caller that lists it only in `Supported` uses preconditions and still gets the early media of the MRF; UE 1 in the next part is one.

### An announcement before a barred call is rejected

When UE 1 bars its own outgoing calls with `ue xcap set baoc on` and calls UE 2, UE 1's AS rejects the call (TS 24.611 4.5.2.4.1). Before that, it plays `notice` (TS 24.628 4.2.4).

![Only after UE 1's PRACK reaches the AS does the AS send the ACK to the MRFC, and the MRFP starts the announcement](figures/08-mrf.announce.ack.svg)

These are the steps of the AS.

[internal/mmtel/announcement.go](../../../internal/mmtel/announcement.go)

```go
	c.mu.Lock()
	c.toCaller, c.sessionToCaller = true, true
	c.mu.Unlock()
	fields := []sip.HeaderField{sip.PEarlyMedia{Directions: []string{sip.EarlyMediaSendonly}}.Header()}
	if pcv := responseChargingVector(c.in.Request, c.as.cfg.HomeDomain); pcv != "" {
		fields = append(fields, sip.HeaderField{Name: "P-Charging-Vector", Value: pcv})
	}
	if err := c.legs.Progress(183, sdpBody(answer), fields...); err != nil {
		c.log.Info("announcement not offered to the caller", "error", err.Error())
		return false
	}
	if err := media.start(offer.Address(*offer.AudioMedia())); err != nil {
		c.log.Warn("announcement not started", "error", err.Error())
		return false
	}
	c.actedOn("announcement")
	select {
	case <-media.dialog.Done():
	case <-c.in.Done():
	case <-time.After(maxAnnouncement):
		c.log.Warn("the announcement did not end", "announcement", name)
	}
	return true
```

`c.legs.Progress(183, ...)` sends the caller a 183 with the MRFP's answer and P-Early-Media. The caller's INVITE offered `100rel`, so this 183 is a reliable provisional response, and the caller acknowledges it with a PRACK. `media.start` sends the ACK to the MRFC, with the address of the caller's media in its answer. The `select` then waits until the MRFC ends the dialog, the caller goes away, or a minute has passed.

The AS waits for the PRACK before it sends the ACK so that no frame of the announcement is lost before UE 1 has the SDP. Until UE 1 has read the SDP of the 183, it does not know where audio will come from. With the ACK first, UE 1 could drop the first frames that the MRFP plays.

![The MRFC sends a BYE 1.11 s after the ACK, once notice has played](figures/08-mrf.announce.bye.svg)

When a play of limited length ends, the MRFC ends the dialog with a BYE (TS 24.229 5.8.3.2.1). In the capture of the guide, the AS's ACK to the MRFC's BYE takes 1.11 s. The WAV file of `notice` is 1.08 s long: the MRFC sends the BYE when the play ends.

![On the BYE, the AS rejects UE 1's call with a 603 that carries a Reason](figures/08-mrf.announce.reject.svg)

On the BYE, the AS answers 603 with `Reason: SIP;cause=603;text="Decline"`. The caller has an early dialog already, so the reason for the rejection goes there (TS 24.628 4.2.4).

```text
#688  MMTel  -> MRFC   M  INVITE   sip:annc@mrfc...;play=/provisioned/notice, no SDP
#710  MRFC   -> MMTel  M  200 OK   SDP offer: the MRFP 172.28.0.86, PCMU, sendonly
#723  P-CSCF -> UE 1   C1 183      Require: 100rel, P-Early-Media: sendonly, SDP answer from the MRFP
#727  UE 1   -> P-CSCF C1 PRACK
#747  MMTel  -> MRFC   M  ACK      SDP answer: UE 1's media, recvonly
#894  MRFC   -> MMTel  M  BYE      notice has played, 1.11 s after the ACK
#915  P-CSCF -> UE 1   C1 603      Reason: SIP;cause=603;text="Decline"
```

These lines are copied from the capture of one run of `scripts/e2e-mrf.sh`. This e2e script makes the calls of the announcement, the alerting tone, the waiting call and the conference in turn, and checks their signals and the audio that UE 1 received in the capture. The steps to run it are in ["Run it"](../../guide/en/mrf.md#run-it) of the guide. The frame numbers change from run to run.

## Who asks for the tone the callee chose, when, and how does it reach the caller

This part follows CAT, the tone that the callee chooses. It builds on the steps of the previous part: the AS asks the MRFC with an INVITE without SDP and answers the caller in the gateway model (`reserveMedia` and `earlyMediaOffer`). It also uses preconditions (RFC 3312): the caller and the callee show the state of their voice resources in SDP, and the callee does not start ringing (does not send a 180) until the mandatory resources are there. A caller whose resources the network sets up, as for a VoLTE phone, tells that they are there with an UPDATE. An UPDATE (RFC 3311) is a request that exchanges SDP again within a dialog, even before the call is established. UE 1 and UE 2 in this part are softphones, which have their voice resources from the start. So the mandatory resources are there with the INVITE and the 183, and UE 1 sends no UPDATE about its resources. The UPDATEs of this part come from the AS: one brings the SDP of the tone to the caller, and one moves the caller's media to the callee at the answer. [Registration and calls over VoLTE](volte.md#no-ringing-until-the-resources-are-there) follows the values of the preconditions. Besides, it uses how the AS reads the user's settings from the HSS ([iFC and the supplementary services of the MMTel AS](mmtel.md#the-settings-are-one-document-in-the-hss)), and the Alert-Info of a waiting call ([CW and HOLD](mmtel.md#cw-and-hold) in the same chapter).

The answer first. The terminating AS asks for the tone: before it sends the INVITE to the callee, it asks the MRFC with `repeat=forever`. When the caller uses preconditions, the SDP of the MRFP reaches the caller in an UPDATE that the AS sends on the callee's 180, ahead of that 180; when it does not, in the 18x itself. When the callee answers, the AS stops the tone and moves the caller's media to the callee. A call that waits gets no tone.

### The terminating AS asks before it alerts

![The terminating AS asks the MRFC for a tone with repeat=forever before it alerts UE 2](figures/08-mrf.cat.ask.svg)

The operator provisions a user's tone in the HSS (TS 24.182 4.5.2); here the OAM does it. There is no standard way for a user to set it (4.8). The terminating AS decides the tone. For each incoming call it reads the setting with a UDR of the Service-Indication `Customized-Alerting-Tone`, and asks the MRFC before it sends the INVITE to UE 2 (4.5.5.3.7).

[internal/mmtel/cat.go](../../../internal/mmtel/cat.go)

```go
func (c *call) startAlertingTone(fields *sip.Message) {
	if c.as.cfg.MRFC == "" || c.withhold {
		return
	}
	offer, ok := c.earlyMediaOffer()
	if !ok {
		return
	}
	tone := c.alertingToneName()
	if tone == "" {
		return
	}
	media, err := c.reserveMedia(tone, -1)
	if err != nil {
		c.log.Warn("CAT: no tone from the MRF", "tone", tone, "error", err.Error())
		return
	}
	fields.Remove("P-Early-Media")
	c.cat = &alertingTone{media: media, callerOffer: offer, content: catContent}
	c.actedOn("CAT")
	c.log.Info("CAT: the tone is reserved", "tone", tone)
}

```

Nothing happens when the configuration has no MRFC, when the AS withholds the callee's answer for a diversion (`c.withhold`), or when the caller cannot take the early media of the MRF (`earlyMediaOffer`). The HSS is asked for the tone only for a call that could have one. With a tone, `reserveMedia(tone, -1)` asks the MRFC with `repeat=forever`. P-Early-Media is taken out of the INVITE to the callee, and the state of the tone goes in `c.cat`. Nothing plays yet: there has been no ACK.

### How the SDP of the tone reaches the caller

![After UE 2 starts to alert, the AS sends UE 1 an UPDATE with the SDP of the MRFP and a=content:g.3gpp.cat](figures/08-mrf.cat.tone.svg)

UE 1 uses preconditions. So UE 2's 183 reaches UE 1 as it came, with the table of preconditions (TS 24.182 4.5.5.3.7 b 1). On the 180 that says that UE 2 alerts, the AS sends UE 1 an UPDATE with the SDP of the MRFP before it passes the 180 on. UE 1 gets the UPDATE before the 180. For a caller without preconditions, the SDP of the tone goes in the 18x itself.

The attribute `a=content:g.3gpp.cat` (RFC 4796) marks the SDP as that of the tone, and the header `P-Early-Media: sendonly` allows the audio (TS 24.182 4.5.5.3.7 b 2). When UE 1 answers the UPDATE, the AS sends the ACK to the MRFC, and only then passes the 180 on to UE 1. The audio of the MRFP reaches UE 1 through the IMS-AGW before the answer.

### The answer stops it and moves the media to the callee

![When UE 2's 200 arrives, the AS stops the tone with a BYE to the MRFC](figures/08-mrf.cat.answer.svg)

When UE 2's 200 arrives, the AS sends a BYE to the MRFC, which stops the tone. Then, before it sends UE 1 the 200, it sends an UPDATE with UE 2's SDP, which moves UE 1's media to UE 2. This too is the gateway model of TS 24.628 Annex G.

| Look at | With `cat1` | With the tone off |
| --- | --- | --- |
| UE 1's log | `"ringback":"network"` | `"ringback":"local"` |
| What reaches UE 1 | an UPDATE with P-Early-Media | the 180, without it |
| The MRFC | an INVITE with `repeat=forever` | none |
| The MRFP | RTP to UE 1 before the answer | none |

Side by side with a call to a subscriber whose tone is off, the tone adds only the dialog with the MRFC, the UPDATE and the RTP of the MRFP; nothing else of the call changes. The e2e script compares the first second that UE 1 received with `cat1.wav` as the MRFP encodes it to PCMU, and finds them equal byte for byte.

### When the call waits

For a second call to a user who is in a call, the callee's UE answers with a 180 that has the call-waiting Alert-Info (TS 24.615 4.5.5.3.2). The terminating AS then plays no tone: a call that waits gets the waiting indication instead of a ringback tone (the second option of TS 24.182 4.6.11). If the AS had asked the MRFC for a tone already, it ends that dialog without playing the tone. The document of this network does not tell the caller, so the AS takes the Alert-Info out before it passes the 180 on, and no audio of the MRF reaches the caller. With a setting that tells the caller, and an announcement configured, the AS passes that Alert-Info on and plays the waiting caller the announcement once (TS 24.615 4.5.5.2.3): `announceWaiting` gives `reserveMedia` a repeat count of 0. That setting is when the MRF comes in.

## How is a conference of three made, and when does it end

This part follows phone1 merging two calls into a conference of three, and answers these questions. Who finds the conference URI, and how? Whose audio does the MRFP give to whom? How does the state of the parties reach whom? When a party that left comes back, how does the AS tell apart the two INVITEs that reach it for the same URI? When a party leaves, when does the conference end?

Its steps do not depend on the two parts before it. The AS asks the MRFC with a `conf=` URI. For the creator, and for a party that sends an INVITE to the conference URI to join (one that comes back included), it sends that party's offer with it. For a peer invited by REFER, it sends an INVITE without SDP, and puts the offer of the MRFP from the 200 in its INVITE to the peer; the peer's answer goes in the ACK to the MRFC. This part uses [The MRFC and the MRFP](#the-mrfc-and-the-mrfp) and [The AS asks with a Request-URI](#the-as-asks-with-a-request-uri) from the start of the chapter, and [the INVITE without SDP](#an-invite-without-sdp-lets-the-as-choose-when-the-play-starts) from the first part. It also builds on these chapters.

- P-Served-User and the session case, which tell apart the INVITEs of a party that comes back: [iFC and the supplementary services of the MMTel AS](mmtel.md#the-session-case-and-p-served-user).
- How SUBSCRIBE and NOTIFY carry the state of an event, with the registration event as the example: [Refresh, deregistration, subscription and removal by the network](registration-lifecycle.md#who-learns-of-a-change-in-the-registration-and-how).
- How the S-CSCF looks up the entry of a domain with NAPTR and SRV: [From a number to the other phone](call.md#the-number-becomes-a-sip-uri-enum).
- How an invited peer returns its answer in a reliable 183: [Transactions, dialogs and media negotiation in a call](call-signaling.md#a-prack-confirms-the-183-that-carries-the-answer).
- The packets of 20 ms and the jitter that the mix deals with: [What voice becomes inside the network](voice-as-data.md#packets-of-20-milliseconds).

REFER and Replaces are explained in this part.

### The factory URI and the REFERs

When phone1 has two answered calls and presses **Merge**, the conference is made in these steps.

| Step | What to see |
| --- | --- |
| 1 | An INVITE to the conference factory URI, `sip:mmtel@conf-factory...`. |
| 2 | The AS asks the MRFC with `conf=` and phone1's offer, and answers phone1 with the conference URI in Contact, with `isfocus`. |
| 3 | phone1 SUBSCRIBEs to that conference URI, Event `conference`. |
| 4 | A REFER per peer, whose Refer-To carries a Replaces of phone1's call with that peer. |
| 5 | The focus INVITEs each peer with that Replaces and a new offer of the MRFP. The peer ends the call that was replaced with BYE. |

A REFER is a request that has its recipient send a request to the target in Refer-To (RFC 3515). Replaces is a header that says which dialog a new INVITE replaces (RFC 3891). The creator brings each peer in with a REFER: option 2b of TS 24.147 5.3.1.3.3, which IR.92 2.3.3 asks for. The focus accepts a REFER with 200, not 202, because RFC 7647 5 changed the 202 of RFC 3515.

### The conference URI is a PSI, and DNS points to the focus

![The S-CSCF looks up the NAPTR and SRV records of the subdomain of the conference URI, and the answer points to the AS that hosts the conferences](figures/08-mrf.psi.srv.svg)

The conference URI is a public service identity (PSI) of the home network (TS 23.228 4.3.6). Its form is `sip:conf-<id>@conf.ims.mnc001.mcc001.3gppnetwork.org`, with a domain that the operator chooses. It names no node and has no port, since a PSI that may leave the network had better have none (TS 23.003 13.5). The NAPTR and SRV records of this subdomain point to the AS that hosts the conferences, and the S-CSCF finds the focus with RFC 3263 as for any other host (TS 23.228 5.4.12.3). The S-CSCF does not ask the HSS.

### The focus and the mix

![The MRFP makes, for each party, the sum of the audio of the other parties](figures/08-mrf.mix.sum.svg)

The AS is the focus of the conference and its notification service too (TS 24.147 4). It holds a dialog with each party, and, for the media of each party, a dialog with the MRFC. The MRFC makes the mix on the first `conf=` INVITE, and adds a termination for each INVITE after it. The MRFP sends each party the sum of the audio of the other parties, and never a party's own voice back to it (TS 23.333 6.2.9).

A party chooses how much audio it puts in a packet, up to the 240 ms of the `a=maxptime:240` in the MRFC's answer (RFC 8866 6.5). The mixer works on 20 ms all the same: the MRFP collects the samples of each party's packets into frames of 20 ms, mixes one frame of each party every 20 ms, and sends each mix in packets of 20 ms. A party sends a packet once it has its last sample, so after a packet of 240 ms the next packets come while most of it still waits to be mixed. That audio is due, not jitter, and it stays when the party changes to shorter packets. Only what comes earlier than the pace of the packets explains, as a burst after a pause in the network does, is cut beyond 40 ms.

So a conference of three has three RTP streams between the MRFP and the IMS-AGW in each direction: there are three parties, each sends its own voice to the MRFP and gets the sum of the other two. The mix a party gets is louder than the tone of any one party. The invited peers use preconditions too, so each answers the offer of the MRFP in a reliable 183 and sends its 200 without SDP (RFC 3262 5). The AS passes that answer to the MRFC in the ACK (the same order as RFC 3725 4.1).

### The conference event package

| Look at | What to see |
| --- | --- |
| The NOTIFYs | conference-info XML (RFC 4575), with a `<user>` per party and an `<endpoint>` of status `connected`. |
| The `entity` of a `<user>` | The identity that the network asserted for the party, or an anonymous URI for one that asks for privacy (RFC 4575 8.2). |
| The `entity` of an `<endpoint>` | A key that the focus makes, a `urn:uuid:` URI. RFC 4575 5.7 leaves the key to the focus. |
| maximum-user-count | Six. The seventh participant gets 403. |

The key of an `<endpoint>` is not the Contact of the UE because the Contact is the address of that UE, and the NOTIFYs reach every subscriber of the conference, in other networks too. With the Contact as the key, the address of every party's UE would show to every other subscriber.

The limit of six is a policy of this AS. Neither TS 24.147 nor IR.92 names a number, and the AS tells the number it chose as maximum-user-count (IR.92 2.3.3).

### Coming back to the conference

![Two INVITEs with the same Request-URI reach the AS, and the focus takes the one without P-Served-User as its own](figures/08-mrf.rejoin.tell.svg)

A party that has left can come back while the conference goes on, with an INVITE to the conference URI that it learned from the Contact of the focus (TS 24.147 5.3.1.4.1). That INVITE goes the way of any other call of that user. The S-CSCF hands it to the AS for the originating services, with a P-Served-User of `sescase=orig`. The AS, a B2BUA, sends a new INVITE to the same URI back to the S-CSCF, which finds the focus by DNS. So two INVITEs with the same Request-URI reach the AS.

The AS tells them apart by whether there is a P-Served-User. This decision is at the start of `serve`, which runs first when an INVITE reaches the AS. The whole function, and the 403 for an INVITE without P-Served-User that is not for a conference URI, are in the chapter [iFC and the supplementary services of the MMTel AS](mmtel.md#the-as-learns-the-side-from-p-served-user). The branch for the conference is this one.

[internal/mmtel/call.go](../../../internal/mmtel/call.go)

```go
	served, err := sip.ParsePServedUser(req.Get("P-Served-User"))
	if err != nil || served.SessionCase == sip.SessionCaseNone {
		if _, ok := as.conferenceID(req.RequestURI); ok {
			as.joinConference(in, log)
			return
		}
```

The first INVITE is the one that the S-CSCF hands to the AS by the originating iFC, and it carries a P-Served-User with `sescase=orig`. The second is the one that the AS sent back and that the S-CSCF takes to the focus by DNS. It was not handed to the AS by an iFC, so the S-CSCF removes P-Served-User before it sends it, and an INVITE for the focus has no P-Served-User. When `served.SessionCase` is empty and the Request-URI is a conference URI, it goes to `joinConference`. With a P-Served-User, it is an INVITE for the user's services, and the AS, as a B2BUA, sends it back to the same URI.

The focus takes the party in as it takes the creator (TS 24.147 5.3.2.4.1). It asks the MRFC for a new termination with the party's offer, and answers with a 200 whose Contact has `isfocus`. The NOTIFYs list the party as `connected` again, with the joining-method `dialed-in`, not `dialed-out`.

### When a party leaves, and when the conference ends

This function handles a party that leaves.

[internal/mmtel/conference.go](../../../internal/mmtel/conference.go)

```go
func (f *conference) left(p *party) {
	if err := p.media.Bye(); err != nil && !errors.Is(err, sip.ErrCallEnded) {
		f.log.Warn("BYE to the MRFC failed", "error", err.Error())
	}
	f.mu.Lock()
	f.setStatus(p, confinfo.Disconnected)
	if f.ended {
		f.mu.Unlock()
		return
	}
	connected := 0
	for _, o := range f.record.Participants {
		if o.Status != confinfo.Disconnected {
			connected++
		}
	}
	ends := p.creator || connected == 0
	var others []*party
	if ends {
		f.ended = true
		others = slices.Clone(f.parties)
	}
	f.writeRecord()
	f.mu.Unlock()
	f.log.Info("participant left", "creator", p.creator, "connected", connected)
	if !ends {
		f.notify(nil)
		f.mu.Lock()
		f.remove(p)
		f.mu.Unlock()
		return
	}
	f.end(others)
}
```

`p` is the party that left. First `p.media.Bye()` ends that party's dialog with the MRFC, which gives up the termination of the MRFP. The party's status becomes `disconnected`, and the parties still connected are counted. `ends` is true when the party that left is the creator, or none is left. If it is false, a NOTIFY goes to the other subscribers and only that party is removed. If it is true, `end` follows. `end` first ends every subscription to the conference event package with a last NOTIFY. Then it sends a BYE to every remaining party. For a party that subscribed within the dialog of its conference session, the BYE goes behind that NOTIFY: a BYE ends only the session, not the subscription in the same dialog (RFC 5057 5.5). After each BYE, that party's dialog with the MRFC ends too. Once every BYE is done, `end` gives the conference URI up (TS 24.147 5.3.2.7).

Since the URI is given up, a call to the URI of a conference that has ended gets 404. The same goes for the creator who tries to come back.

[internal/mmtel/conference.go](../../../internal/mmtel/conference.go)

```go
	f := as.conferenceAt(req.RequestURI)
	if f == nil {
		// Step 1: no conference has this URI, or none has it any more.
		log.Info("INVITE to a conference URI that is not allocated", "request_uri", req.RequestURI)
		in.Reject(404)
		return
	}
```

When `conferenceAt` finds no conference with that URI, the focus answers 404 (Not Found) (TS 24.147 5.3.2.4.1 step 1).

## The lifetime of the resources: contexts and parties

A resource of the MRF lasts as long as its dialog with the MRFC. When it is made and who ends it is set for each use.

| Use | The dialog with the MRFC is made | The audio starts | What ends it |
| --- | --- | --- | --- |
| The announcement before barring | when the AS decides to reject | at the ACK after the caller's PRACK | the BYE of the MRFC when the play ends |
| CAT | before the INVITE to the callee | at the ACK after the caller has the SDP of the tone | the BYE that the AS sends on the callee's answer or the end of the call |
| A party of a conference | when the party joins (the first one makes the mix) | when the dialog with the MRFC is set up; for an invited peer, at the ACK with its answer | the BYE that the AS sends when the party leaves |

The resources of the parties of a conference are tied to the end of the conference too. When the creator leaves, or none is left, the focus sends a BYE to every remaining party, and each dialog with the MRFC ends too. The focus then gives the conference URI up, so an INVITE to the URI of a conference that has ended gets 404 ([When a party leaves, and when the conference ends](#when-a-party-leaves-and-when-the-conference-ends)).

## Conditions and outcomes

| Condition | Decision | State | Outcome | Basis |
| --- | --- | --- | --- | --- |
| The caller's INVITE has no `100rel`, requires preconditions, or offers no PCMU | `earlyMediaOffer` is false | no dialog with the MRFC | no audio of the MRF; for barring, 603 at once | TS 24.628 G.1 |
| The AS has decided to reject for barring, an announcement is configured, and the caller can take early media | `announce` | a dialog with the MRFC (`play=/provisioned/notice`) | an INVITE without SDP; a 200 with the offer of the MRFP; a reliable 183 with P-Early-Media | TS 24.611 4.5.2.4.1, TS 24.628 4.2.4, Annex G |
| The caller has acknowledged the 183 with a PRACK | `media.start` | the MRFP starts to play | an ACK whose answer has the address of the caller's media | TS 24.229 5.8.2.2.1 |
| A play of limited length is over | the MRFC | the dialog with the MRFC ends | the BYE of the MRFC; a 603 with a Reason | TS 24.229 5.8.3.2.1, TS 24.628 4.2.4 |
| The callee has a tone, the caller can take early media, and the AS does not withhold the answer for a diversion | `startAlertingTone` | the state of the tone in `c.cat`; a dialog with the MRFC | an INVITE with `repeat=forever`; P-Early-Media taken out of the INVITE to the callee | TS 24.182 4.5.5.3.7 |
| There is a tone, and the callee's 18x requires preconditions (the caller uses them) | `alertWithTone`, `offerTone` | the callee's 183 goes on as it came; the AS waits for the 180 | on the 180, before it goes on, an UPDATE with the SDP of the MRFP, `a=content:g.3gpp.cat` and P-Early-Media; the ACK to the MRFC after its 200; then the 180 | TS 24.182 4.5.5.3.7 b 1, b 2 |
| There is a tone, and the callee's 18x requires no preconditions | `alertWithTone` | the tone plays | the SDP of the MRFP and P-Early-Media in the 18x; the ACK to the MRFC | TS 24.182 4.5.5.3.7 b 1, b 2 |
| The callee answers with 200 while the tone plays | `answerAfterTone` | the tone stops | a BYE to the MRFC; an UPDATE with the callee's SDP to the caller, then the 200 | TS 24.182 4.5.5.3.7, TS 24.628 Annex G |
| The callee's 180 has the call-waiting Alert-Info, and the setting does not tell the caller | `alertWithTone`, `notifyWaiting` | a tone asked for already stops without playing | the 180 goes on without the Alert-Info; no audio of the MRF | TS 24.182 4.6.11, TS 24.615 4.5.5.2.3 |
| The same 180, with a setting that tells the caller and an announcement configured | `announceWaiting` | a dialog with the MRFC for the announcement | the Alert-Info goes on, and the waiting caller hears the announcement once | TS 24.615 4.5.5.2.3 |
| phone1, with two answered calls, sends an INVITE to the factory URI | the focus | the conference, and the mix of the MRFP (the first `conf=`) | a 200 with the conference URI and `isfocus` in Contact; a REFER per peer, and an INVITE with a Replaces | TS 24.147 5.3.1.3.3, IR.92 2.3.3 |
| A REFER reaches the focus | the focus | none | 200, not 202 | RFC 7647 5 |
| An INVITE without P-Served-User whose Request-URI is a conference URI | `serve` | none | goes to `joinConference` | TS 24.229 5.7.1.3A |
| An INVITE to a conference URI with a P-Served-User | `serve` | none | the originating services run, and the AS, as a B2BUA, sends it back to the same URI | TS 24.229 5.7.1.3A |
| No conference has that URI | `conferenceAt` is nil | none | 404 | TS 24.147 5.3.2.4.1 step 1 |
| The conference has six parties | the focus | none | 403 | a policy of this AS |
| A party that is not the creator leaves, and others are still there | `ends` in `left` is false | that party becomes `disconnected` and is removed | a BYE to the MRFC; a NOTIFY to the other subscribers | TS 24.147 5.3.2.7 |
| The creator leaves, or none is left | `ends` in `left` is true; `end` | the conference ends, and its URI is given up | the last NOTIFYs; a BYE to every remaining party; 404 to any INVITE after that | TS 24.147 5.3.2.7 |

## What the standard asks, and what this implementation chooses

| Item | The standard | This implementation |
| --- | --- | --- |
| The reference point to the MRFC | Mr' from an AS, Mr from the S-CSCF | Mr', straight from the MMTel AS |
| The control of the MRFP by the MRFC | H.248 (TS 29.333) | an HTTP API on port 8080 (a simplification) |
| When the play starts | for an INVITE without an offer, the MRFP plays once the ACK arrives (TS 24.229 5.8.2.2.1) | the AS waits for the caller's PRACK before it sends the ACK, so that no frame is lost before UE 1 has the SDP |
| Early media to the caller | the gateway model (TS 24.628 Annex G), which needs reliable provisional responses (G.1), with P-Early-Media to allow it (RFC 5009) | as the standard says, and only for a caller that offers PCMU and does not require preconditions: the MRFP plays PCMU only, and the MRFC writes no precondition attributes |
| Setting the tone | the operator provisions it in the HSS (TS 24.182 4.5.2); there is no standard way for a user to set it (4.8) | the OAM sets it |
| The tone for a call that waits | one of the options of TS 24.182 4.6.11 | the second option: the waiting indication instead of a tone |
| How a conference is made | IR.92 2.3.3 asks for option 2b of TS 24.147 5.3.1.3.3 | as the standard says: the creator brings each peer in with a REFER |
| Accepting a REFER | RFC 7647 5 changed the 202 of RFC 3515 | 200 |
| The key of an `<endpoint>` | left to the focus (RFC 4575 5.7) | a `urn:uuid:` URI, not the Contact |
| The limit on parties | neither TS 24.147 nor IR.92 names a number; maximum-user-count tells it (IR.92 2.3.3) | six |
| The conference URI | a PSI of the home network (TS 23.228 4.3.6), with a domain that the operator chooses; a PSI that may leave the network had better have no port (TS 23.003 13.5) | `sip:conf-<id>@conf.ims.mnc001.mcc001.3gppnetwork.org`, with no node name and no port |
| How the focus is found | DNS with RFC 3263 (TS 23.228 5.4.12.3) | NAPTR and SRV records point to the AS that hosts the conferences; the S-CSCF does not ask the HSS |

The lines of frames and the 1.11 s of this chapter are values of the capture of the guide, and the figures are diagrams of how this setup behaves. Both are examples for the explanation, not values that the standard sets.

## What this project simplifies

| Where | The main items |
| --- | --- |
| MRFC | PCMU only, and no transcoding: an offer without PCMU gets 488 with a Warning. Only provisioned announcements, so no Cr. The Contact is the URI of the instance, not a GRUU (a URI that reaches one particular UA only). |
| MRFP | The mixer takes PCMU, keeps no more than 40 ms of a party for jitter beyond what the pace of its packets accounts for, writes no CSRC list and sends no RTCP. |
| AS, the tone | The callee's 183 with preconditions goes to the caller as it came, and the tone starts without a look at the caller's preconditions. |
| AS, the conference | Every served user may create one; there is no conference policy. A REFER that asks the focus to remove a participant is refused with 403. |

PCMU only, because a conference mixes decoded speech, and this repository has no AMR decoder. The UE simulators offer PCMU. Each item has a comment that starts with `SIMPLIFIED:` in the code, and the table of the guide gives the clause and the reason of each.

## What the tests check

The author ran these tests and saw them pass.

- `TestAnnouncementBeforeBarring` in `internal/mmtel/mrf_network_test.go`. The AS of a callee with BAIC plays the caller the announcement before the 603. The caller gets a 183 and then the 603; the 183 has an answer from the MRFP with PCMU and `sendonly`, `Require: 100rel` and `P-Early-Media: sendonly`; the 603 has a Reason of SIP cause 603; every frame of the announcement reaches the caller, in order, before the 603, and none after; and the MRFP holds no context afterwards. The side that bars differs from the example of this chapter (BAOC), but the steps of the AS are the same `reject`. `TestBarringWithoutPCMU` checks that a caller without PCMU gets the 603 alone at once.
- `TestGatewayModelOrder` in `internal/mmtel/cat_test.go`. With a test MRFC, the INVITE to the MRF goes before the INVITE to the callee; the tone starts with the ACK only after the caller has acknowledged the 180 with the SDP of the MRFP; and on the answer, the MRFC gets its BYE and the caller an UPDATE with the callee's SDP, then the 200. `TestNoToneForAWaitingCall` and `TestAnnouncementForAWaitingCall` check a call that waits.
- `TestCustomizedAlertingTone`, `TestCustomizedAlertingToneWithPreconditions` and `TestLocalRingbackWithoutCAT` in `mrf_network_test.go`. The tone reaches a caller without preconditions and one with them before the answer; for a subscriber whose tone is off, the caller gets the 180 alone and no RTP before the answer.
- `TestThreeWayConference` in `internal/mmtel/conference_network_test.go`. The MRFP holds one context with three terminations; every leg runs PCMU; each party hears the other two; the conference goes on with two when one leaves; and when the creator leaves, the conference ends and the MRFP holds no context.
- `TestRejoinWithTheConferenceURI` in the same file. A party that left sends an INVITE to the conference URI, which goes through its originating services and then by DNS to the focus, and the party is back in the conference. `TestJoinWithTheConferenceURI` in `internal/mmtel/conference_test.go` checks that the focus takes in parties that join with the conference URI until the conference is full.
- `TestConferenceTakesEachPacketDuration` in `internal/agw/mix_test.go`. A party that sends packets of 10, 20, 30, 40 or 240 ms is heard by another party sample for sample, in order, in packets of 20 ms; `TestConferenceKeepsEverySampleWhenThePacketsChangeLength` checks the same when a party goes from 240 or 40 ms to 10 ms, or from 10 to 40 ms; `TestConferencePadsTheTailOnceAndMixesAgain` that the half frame left when a party stops goes out once with silence after it; `TestConferenceDropsWhatABurstBringsBeyondTheJitter` that of a burst of 20 packets only the last and the 40 ms before it are heard; and `TestConferenceDropsAPacketBeyondMaxptime` that a packet longer than 240 ms is not heard.
- The tests of the `internal/mrfc` and `internal/netann` packages. They check the MRFC and the reading of the Request-URIs of RFC 4240.

The 1.11 s and the lines of frames are copied from the capture of the guide; the author did not measure them for this chapter. The figures are diagrams of how this setup behaves, drawn from the guide. They are not captures.

## Seeing it in the guides and slides

The steps to run the announcement, the tone, the waiting call and the conference yourself are in "Run it" of the guide [Announcements, alerting tones and conferences with the MRF](../../guide/en/mrf.md#run-it), and the display filters in its "Wireshark display filters". The Lab is in [Watch the IMS in the Lab](../../guide/en/lab.md#drive-the-ue-simulators). A conference with parties in two networks is in the guide [Connect two IMS networks](../../guide/en/interconnect.md#a-conference-across-the-border). In the slides, the [MRF deck](../../../slides/decks/en/08-mrf.md) shows the figures of this chapter as the steps of its scenes.

The next intermediate chapter looks at the authentication and resource control that mobile access adds. VoLTE calls go through the MMTel AS of this chapter too. [Registration and calls over VoLTE](volte.md)
