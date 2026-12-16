# Refresh, deregistration, subscription and removal by the network

The 200 OK to the initial registration tells the UE how long its binding will last. A UE that wants to keep it registers again before it expires. Who finds out when the binding goes away?

If the UE deregisters or the binding expires without a refresh, the S-CSCF sends a NOTIFY to the subscribers and a SAR to the HSS. Subscribers also get a NOTIFY when the HSS cancels the registration. In that case the HSS started the procedure, so the S-CSCF sends it no SAR.

The subscribers are the P-CSCF, the UE and the application server IP-SM-GW. A NOTIFY says what became of a binding in the value of its `event`. Each subscriber decides what to do next from that value. The P-CSCF ends the IP association, the UE decides whether to register again, and the IP-SM-GW writes into the HSS that it handles the user's short messages, or takes that back.

This chapter follows what happens after the 200 OK in four questions.

1. [Who learns of a change in the registration, and how](#who-learns-of-a-change-in-the-registration-and-how). The subscriptions and the NOTIFYs.
2. [How the application server learns of the registration](#how-the-application-server-learns-of-the-registration). The third-party REGISTER.
3. [What a re-registration changes, and what it leaves](#what-a-re-registration-changes-and-what-it-leaves). The refresh, a wrong answer, and the REGISTER without a Contact.
4. [How a registration ends](#how-a-registration-ends). Deregistration by the UE, expiry, and removal by the network.

Each section follows, condition by condition, which function decides what, which state changes, and what the outcome is (a response, a request sent, a value stored), with the clauses of the specifications and the functions of this implementation. At the end come a summary of the conditions and outcomes, and how the Lab shows a registration.

## The setup of this chapter

As in the earlier chapters, the example is the `deploy/compose` setup, with a softphone UE that registers with SIP Digest. The nodes are the UE, the P-CSCF, the I-CSCF, the S-CSCF and the HSS, joined by the IP-SM-GW, the application server for SMS. The S-CSCF of this setup has 3600 seconds as the maximum expiry of a registration. This chapter builds on the introduction's [The first registration](first-registration.md), and on [Three things that registration settles](registration.md), which follows a registration in this setup.

This chapter cites TS 24.229 V18.11.0, TS 29.228 V18.0.0 and TS 29.229 V18.1.0. The notifications of the registration state use the reg event package of RFC 3680, and the SUBSCRIBE and NOTIFY mechanism of RFC 6665.

## Who learns of a change in the registration, and how

How do the P-CSCF and the UE learn of an end of the registration that the UE did not ask for, such as an expiry or a removal by the network? By subscribing to the registration state. After the registration, three nodes ask the S-CSCF to tell them when the registration of this user changes. They send a SUBSCRIBE with `Event: reg`. As soon as the S-CSCF accepts a subscription, it sends the registration state in a NOTIFY, and it sends another NOTIFY each time the state changes.

### The three subscribers and the path of their SUBSCRIBE

| Subscriber | When it starts | Path of the SUBSCRIBE | P-Asserted-Identity | Expires |
| --- | --- | --- | --- | --- |
| P-CSCF | After it passes the UE the 200 OK to the first registration of the private identity (TS 24.229 5.2.3) | The I-CSCF finds the S-CSCF with a LIR and forwards it | The URI that the P-CSCF put in Path, `sip:term@pcscf...` | 3761 |
| UE | After the 200 OK to its initial registration (TS 24.229 5.1.1.3) | The P-CSCF and the Service-Route. Not through the I-CSCF | The identity of the user, which the P-CSCF adds | 600000 |
| IP-SM-GW | After the third-party REGISTER (TS 24.341 5.3.3.2) | The I-CSCF finds the S-CSCF with a LIR and forwards it | The URI of the IP-SM-GW, the same as the ServerName of the iFC | 3761 |

TS 24.229 5.2.3 has the P-CSCF ask for an Expires higher than the registration interval that the 200 OK gave. 3761 seconds is the default duration of a subscription in RFC 3680 4.4, a little longer than the default registration of 3600 seconds, so that the refreshes of the subscription and of the registration do not coincide. This implementation adds the same margin, 161 seconds, to the registration interval for the Expires of the P-CSCF and of the IP-SM-GW.

The P-CSCF is inside the home network, so it sends the SUBSCRIBE to the I-CSCF at the entry of the home network. The I-CSCF asks the HSS which S-CSCF the user is at with a LIR (Location-Info-Request, TS 29.228 6.1.4), and forwards the SUBSCRIBE to that S-CSCF.

![The SUBSCRIBE of the P-CSCF reaches the S-CSCF through the I-CSCF, and the NOTIFY reaches the P-CSCF without passing the I-CSCF](figures/04-registration.pcscf-subscribe.notify.svg)

Once the 200 OK has made the dialog of the subscription, the NOTIFYs go straight to the address that the P-CSCF wrote in the Contact of the SUBSCRIBE. The I-CSCF did not stay on the route, so it does not relay the NOTIFY. The P-CSCF makes this subscription once per private identity and does not make it again at a re-registration. It refreshes the subscription within the dialog, straight to the S-CSCF: 600 seconds before its expiry if it lasts more than 1200 seconds, or when half of it has passed otherwise (`ims.RefreshAfter`).

The SUBSCRIBE of the UE has the P-CSCF and the Service-Route in its Route, as every other request of the UE. So it does not pass the I-CSCF, and reaches the S-CSCF that holds the registration.

![The SUBSCRIBE of the UE goes from the P-CSCF straight to the S-CSCF, and the NOTIFY comes back to the UE through the P-CSCF](figures/04-registration.ue-subscribe.notify.svg)

The P-CSCF adds a Record-Route to the SUBSCRIBE, and its own Record-Route to the NOTIFY too (TS 24.229 5.2.6.4.5). The UE builds the route of the subscription from the NOTIFY (RFC 6665 4.4.1), so its later refreshes pass the P-CSCF as well.

### Who may subscribe

The S-CSCF does not accept a subscription from anyone. A SUBSCRIBE that comes is checked in this order.

1. If it has an Accept that does not list `application/reginfo+xml`, there is no form the NOTIFYs could carry, and it gets 406 (RFC 3680 4.5).
2. If the identity of the Request-URI has no registration, it gets 480. A barred identity has no binding either, so it gets 480 too.
3. If the subscriber is not allowed, it gets 403 (step 1 of TS 24.229 5.4.2.1.1).

The subscriber is named in P-Asserted-Identity, and this function makes the decision of step 3.

[internal/scscf/regevent.go](../../../internal/scscf/regevent.go)

```go
func authorizedSubscriber(req *sip.Message, reg Registration) (string, bool) {
	asserted, err := sip.ParseNameAddr(req.Get("P-Asserted-Identity"))
	if err != nil {
		return "", false
	}
	for _, own := range reg.NonBarredIdentities() {
		if ims.SamePublicIdentity(own, asserted.URI) {
			return asserted.URI, true
		}
	}
	for _, p := range reg.Path {
		if path, err := sip.ParseNameAddr(p); err == nil && sameURI(path.URI, asserted.URI) {
			return asserted.URI, true
		}
	}
	for _, c := range reg.InitialFilterCriteria {
		if sameURI(c.ApplicationServer.ServerName, asserted.URI) {
			return asserted.URI, true
		}
	}
	return "", false
}
```

The input is the SUBSCRIBE `req` and the registration `reg` of the user. Three cases are accepted. The P-Asserted-Identity is an identity of the user that is not barred (the UE's subscription), the URI of a P-CSCF in the Path of the registration (the P-CSCF's subscription), or an application server of the user's iFCs (the IP-SM-GW's subscription). If none matches, the S-CSCF refuses with 403.

That the URI of another P-CSCF is refused matters. The Path of the registration holds only the P-CSCF that the UE registered through.

### What a NOTIFY says

The body of a NOTIFY is an `application/reginfo+xml` document. It has one `registration` for each identity registered together, and in it one `contact` for each binding. The S-CSCF sends the whole state every time (TS 24.229 5.4.2.1.2). This is the body of the NOTIFY that UE 1 receives after its initial registration. UE 1 registered a SIP URI and a tel URI together, so there are two `registration` elements. It comes from the record that a test compares with the messages that the UEs send and receive, and `…` leaves out the values that change from one run to the next.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```xml
<reginfo xmlns="urn:ietf:params:xml:ns:reginfo" version="0" state="full">
  <registration aor="sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org" id="reg1" state="active">
    <contact id="…" state="active" event="registered" expires="3600" callid="…" cseq="2">
      <uri>sip:4218b61b-4e20-8e1c-872d-5b39fca1e64f@172.28.0.100:5060</uri>
      <unknown-param name="+g.3gpp.smsip"></unknown-param>
    </contact>
  </registration>
  <registration aor="tel:+12025550101" id="reg2" state="active">
    <contact id="…" state="active" event="registered" expires="3600" callid="…" cseq="2">
      <uri>sip:4218b61b-4e20-8e1c-872d-5b39fca1e64f@172.28.0.100:5060</uri>
      <unknown-param name="+g.3gpp.smsip"></unknown-param>
    </contact>
  </registration>
</reginfo>
```

A subscriber reads the `state` of the `registration` and of the `contact` (`active` or `terminated`), and the `event` of the `contact`. The `event` is what brought the binding to its present state.

| event | What happened | state of the binding | What the subscriber does next |
| --- | --- | --- | --- |
| `registered` | A new binding was made | `active` | Starts to use the registration |
| `refreshed` | A re-registration of the same Contact | `active` | Changes nothing |
| `unregistered` | The UE deregistered. An old binding that another Contact replaced gets this too | `terminated` | The P-CSCF ends the IP association |
| `expired` | The expiry passed without a re-registration | `terminated` | The P-CSCF ends the IP association. The UE learns that it is no longer registered |
| `rejected` | The network cancelled it, and registering again would not help | `terminated` | The UE does not register again, and releases its dialogs |
| `deactivated` | The network cancelled it, and asks for a new registration | `terminated` | The UE makes a new initial registration |

What tells `registered` from `refreshed` is these lines of `accept`, where the S-CSCF accepts a registration.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// TS 24.229 5.4.2.1.2: a new binding gets a new contact id and the
	// event registered, and replaces the binding of an older contact; a
	// binding that stays is refreshed.
	var replaced *Registration
	if registered && sameURI(old.Contact, reg.Contact) {
		reg.ContactID, reg.ContactEvent = old.ContactID, reginfo.Refreshed
	} else {
		reg.ContactID, reg.ContactEvent = sip.NewTag(), reginfo.Registered
		if registered {
			replaced = &old
		}
	}
```

If there is a registration already and the Contact that came is the stored one, this is a refresh of the same binding, so the event is `refreshed`, and the binding keeps its id. Otherwise it is a new binding, with a new id and the event `registered`. When the old binding had another Contact, it is kept in `replaced`, and the next NOTIFY lists it once more as `terminated` with `unregistered`.

### The last NOTIFY

When a registration ends, the S-CSCF sends a last NOTIFY to each subscription.

[internal/scscf/regevent.go](../../../internal/scscf/regevent.go)

```go
func (s *SCSCF) endRegistration(ctx context.Context, reg Registration, event reginfo.Event, log *slog.Logger) {
	doc := regInfo(reg, reginfo.Terminated, event, time.Now())
	subs, err := s.store.SubscriptionsOf(ctx, reg.PrivateIdentity)
	if err != nil {
		log.Warn("reg event NOTIFYs not sent: the store failed; the subscriptions end when they expire", "error", err.Error())
		return
	}
	for _, sub := range subs {
		sub.Terminate(sip.ReasonNoResource)
		s.notify(ctx, sub, doc, log)
	}
}
```

The input is the registration `reg` that ended and the event `event` that ended it. `regInfo` builds a document with every identity and binding `terminated`, and the reason of the end in the `event` of the `contact`. Then the function reads all the subscriptions to the user, ends each with the reason `noresource`, and sends the NOTIFY. Its Subscription-State is `terminated;reason=noresource`, and the dialog of the subscription ends here too. A subscriber subscribes again after the next initial registration.

The P-CSCF decides from this NOTIFY whether to end the IP association of the UE, with this function (TS 24.229 5.2.5.2).

[internal/pcscf/regevent.go](../../../internal/pcscf/regevent.go)

```go
func removedByTheNetwork(r reginfo.Registration, c reginfo.Contact) bool {
	if r.State == reginfo.Terminated {
		return true
	}
	if c.State != reginfo.Terminated {
		return false
	}
	switch c.Event {
	case reginfo.Unregistered, reginfo.Rejected, reginfo.Deactivated:
		return true
	}
	return false
}
```

If the `registration` of the identity is `terminated`, the registration is over. Even if not, a `contact` that is `terminated` for `unregistered`, `rejected` or `deactivated` is a binding that the network side has removed. In either case the P-CSCF ends the IP association of that Contact and no longer takes requests from the UE. So that the last NOTIFY still reaches the UE, though, it keeps the association that ended for a while, and lets requests to the UE through meanwhile.

## How the application server learns of the registration

The IP-SM-GW, which handles short messages, is not on the path of the UE's REGISTER. Yet it has to learn that the user can now take short messages over IP, and write that into the HSS. So the S-CSCF sends the IP-SM-GW a REGISTER of its own.

### When the S-CSCF sends a third-party REGISTER

The S-CSCF matches the REGISTER of the UE against the iFCs of the profile it got in the SAA, and sends a REGISTER of its own to the application server of each iFC that matches. This is the third-party REGISTER (TS 24.229 5.4.1.7). The first iFC of the profile of this setup matches every REGISTER and names the IP-SM-GW.

[internal/scscf/thirdparty.go](../../../internal/scscf/thirdparty.go)

```go
func (s *SCSCF) notifyApplicationServers(req *sip.Message, reg Registration, expires time.Duration, log *slog.Logger) {
	for _, c := range ifc.Ordered(reg.InitialFilterCriteria) {
		// TS 23.218 5.2.1 NOTE 2: a REGISTER is part of the originating
		// case.
		if !c.Matches(req, ifc.OriginatingRegistered) {
			continue
		}
		m := s.thirdPartyRegister(req, reg, c.ApplicationServer, expires)
		go s.sendThirdPartyRegister(m, reg, c.ApplicationServer, expires, log)
	}
}
```

The input is the REGISTER `req` of the UE, the accepted registration `reg`, and the expiry `expires` that the UE was given. `ifc.Ordered` puts the iFCs in the order of their priority, and `Matches` checks the REGISTER against each condition. A REGISTER is matched as an originating request. For each iFC that matches, `thirdPartyRegister` builds a REGISTER, which goes out on a goroutine of its own. The UE has its 200 OK already and does not wait for this answer.

The S-CSCF calls this function when it accepts a registration, when the UE deregisters (with Expires 0), and when the network cancels a registration. It does not call it at an expiry. The cases in which TS 24.229 5.4.1.7 sends a third-party REGISTER do not include an expiry, and the application server knows the expiry from the Expires of the third-party REGISTER (TS 23.218 6.3).

![The S-CSCF sends the IP-SM-GW a third-party REGISTER. From and Contact are the S-CSCF, To is the user, and the body has the user's phone number (MSISDN)](figures/04-registration.third-party.register.svg)

The Request-URI of the third-party REGISTER is the ServerName of the iFC. From and Contact are the S-CSCF, To is the default identity of the user, and Expires is 3600, as the UE was given. The body is `application/3gpp-ims+xml` and holds the MSISDN `12025550101` from the ServiceInfo of the iFC (TS 24.229 5.4.1.7A).

If the IP-SM-GW does not answer, the DefaultHandling of the iFC applies. In this setup it is SESSION_CONTINUED, so the registration stays. With an iFC of SESSION_TERMINATED, the S-CSCF would deregister the user and send the UE a NOTIFY with `rejected` (TS 24.229 5.4.1.5).

### When the IP-SM-GW writes to the HSS

The IP-SM-GW answers 200 OK and subscribes to the registration state, as the table in [The three subscribers and the path of their SUBSCRIBE](#the-three-subscribers-and-the-path-of-their-subscribe) shows. On each NOTIFY that keeps the subscription, it checks with this function whether the user can take short messages over IP.

[internal/ipsmgw/regevent.go](../../../internal/ipsmgw/regevent.go)

```go
func takesShortMessages(doc reginfo.Document, publicID string) bool {
	for _, r := range doc.Registrations {
		if r.State != reginfo.Active || !ims.SamePublicIdentity(r.AOR, publicID) {
			continue
		}
		for _, c := range r.Contacts {
			if c.State != reginfo.Active {
				continue
			}
			for _, p := range c.UnknownParams {
				if strings.EqualFold(p.Name, featureSMSOverIP) {
					return true
				}
			}
		}
	}
	return false
}
```

The input is the reginfo document `doc` of the NOTIFY and the identity `publicID` in the To of the third-party REGISTER. The result is `true` when the `registration` of that identity is `active` and holds an `active` `contact` with `+g.3gpp.smsip` among its Contact parameters. This feature tag says that the UE can take SMS over IP (TS 24.341 5.3.2.2). The S-CSCF lists the Contact parameters that RFC 3261 does not define as `unknown-param`, so that is where the function looks.

![The IP-SM-GW writes into the HSS with a PUR that it handles the short messages of this user, and the HSS answers with a PUA](figures/04-registration.third-party.pur.svg)

If the user can, the IP-SM-GW reads the IMSI of the user with an Sh UDR, and sends the HSS a PUR (Profile-Update-Request, Sh command 307, TS 29.328 6.1.2). Its Data-Reference is SMSRegistrationInfo (24), and its Sh-User-Data has the number of the IP-SM-GW, `12025550199`, in `<IP-SM-GW-Number>`. The HSS answers with a PUA of DIAMETER_SUCCESS (2001). From then on, the HSS names this IP-SM-GW as the destination of short messages that come from other networks. If the UE registered without `+g.3gpp.smsip`, no PUR is sent. The IP-SM-GW sends a PUR only when the result of this function changed since the NOTIFY before: none when a NOTIFY of the same state comes again, and one whose `<IP-SM-GW-Number>` is empty when the result turned false. When the last NOTIFY comes, the IP-SM-GW likewise removes its own registration from the HSS with a PUR whose `<IP-SM-GW-Number>` is empty. The delivery of short messages itself is in the [chapter on SMS](sms.md).

## What a re-registration changes, and what it leaves

The UE registers again before its registration expires: 600 seconds before the expiry if the earlier registration was for more than 1200 seconds, or when half of it has passed otherwise (TS 24.229 5.1.1.4.1). For the 3600-second registration of this setup, that is after 3000 seconds. What a re-registration changes is the expiry. With the same Contact the binding stays, and no subscription is made again.

### A re-registration with the right answer

At a re-registration, the following happens.

- A re-registration with SIP Digest is challenged with a 401, as the initial registration was. The S-CSCF removed the challenge when it accepted the registration. A re-registration that an IMS-AKA UE sends over its protected path gets a 200 OK without a new challenge ([The first registration](first-registration.md)).
- If the answer is right, the S-CSCF sends a SAR with RE_REGISTRATION and moves the expiry on. The `contact` of the NOTIFY is `refreshed`. If the Contact differs from before, it is a new binding with `registered`, and the old binding is listed in the same NOTIFY with `unregistered` ([What a NOTIFY says](#what-a-notify-says)).
- The P-CSCF does not subscribe again. It refreshes its subscription on a time of its own, apart from the registration.
- The S-CSCF sends the IP-SM-GW a third-party REGISTER again. The IP-SM-GW refreshes its subscription on it. The state has not changed, so it sends nothing to the HSS.

How a re-registration REGISTER that the network reorders is handled is in [Why a late deregistration does not remove a newer registration](registration-stale-deregistration.md).

### When the answer is wrong

![When the answer to an initial registration does not match, the S-CSCF answers 403, sends a SAR with AUTHENTICATION_FAILURE, and the HSS removes the S-CSCF it recorded](figures/04-registration.failures.forbidden.svg)

With a wrong password, everything up to the second REGISTER goes as in a normal registration, and the paths part at the check of the answer in the S-CSCF. The S-CSCF answers 403 and sends a SAR with AUTHENTICATION_FAILURE (9) (TS 24.229 5.4.1.2.3B). At an initial registration, the HSS removes the serving S-CSCF it recorded (TS 29.228 6.1.2.1), and the next attempt starts again from DIAMETER_FIRST_REGISTRATION. The difference between 401 and 403 was in [Why a UE sends REGISTER twice](registration-two-registers.md).

When an initial registration fails, there is no registration and no subscription yet, so no NOTIFY goes out. When the answer to a re-registration is wrong, the S-CSCF answers 403, but the registration stays as it was. Unless the UE registers again correctly, it ends at its expiry.

### A REGISTER without a Contact

A REGISTER without a Contact changes nothing in the registration. It asks the S-CSCF what it holds for the user (RFC 3261 10.2.3, TS 24.229 5.1.1.4.1). The S-CSCF challenges it with a 401 and checks the answer, as for any other REGISTER. Then it branches at the start of `accept`.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	if req.Get("Contact") == "" {
		s.answerQuery(st, old, registered, c, ch, log)
		return
	}
```

`answerQuery` returns a 200 OK with the stored Contact, and what is left of its expiry in the `expires` of the Contact (step 8 of RFC 3261 10.3). A user with no registration gets a 200 OK without a Contact, and no binding is made. Either way, the Contact and the expiry of the binding stay as they are, and no NOTIFY and no third-party REGISTER go out: there is no change to tell the subscribers.

The Expires header of this request is not an interval, so the S-CSCF does not read it. The I-CSCF does not read it either, and asks the HSS with a UAR of `REGISTRATION` whatever it holds. The P-CSCF passes this 200 OK to the UE and leaves the IP association as it is.

No SAR goes to the HSS either, and that is this implementation's choice. TS 24.229 5.4.1.2.2 and 5.4.1.2.2A step 5 have the S-CSCF send a SAR once it has checked the answer to the challenge, with no exception for a REGISTER without a Contact; RFC 3261 10.3 step 6 skips only the update of the bindings. Taken as written, the SAR would carry `REGISTRATION` for a user with no registration, and the HSS would hold as Registered a user whom the S-CSCF holds no binding for. The guide lists the SAR left out in [What this project simplifies](../../guide/en/registration.md#what-this-project-simplifies). Without it, for a user with no registration, the HSS keeps what the MAR of the challenge left: the name of the S-CSCF, with the authentication marked as pending (TS 29.228 6.3.1). Only a SAR takes that mark away (TS 29.228 6.1.2.1). So a later REGISTER with `*` and Expires 0 gets a different answer after the fetch than before it. Before the fetch, the HSS holds no serving S-CSCF, so the UAA fails and the I-CSCF answers 403 (TS 24.229 5.3.1.3). After the fetch, the UAA of the I-CSCF carries the stored name (TS 29.228 6.1.1.1), and the REGISTER reaches the S-CSCF. The S-CSCF has no contact to remove, so it answers 481 (TS 24.229 5.4.1.4.1). TS 24.229 5.1.1.4.1 says that a UE can fetch its bindings at any time after its initial registration has been completed, and describes no fetch by a user who is not registered; this implementation adds no handling for that case.

## How a registration ends

A registration is ended by the UE, the S-CSCF or the HSS. The UE deregisters with a REGISTER of Expires 0, the S-CSCF ends a registration that is not refreshed at its expiry, and the HSS cancels one with an RTR. Which of them ended it decides whether a 401 comes back, what goes over Cx, the `event` of the NOTIFY, and what the UE does next.

### The UE deregisters

The UE deregisters with a REGISTER whose Contact has `expires=0` (TS 24.229 5.1.1.6.1). Unlike the initial registration, no 401 comes back. One REGISTER is enough.

![The deregistering REGISTER reaches the S-CSCF without a 401, a 200 OK comes back after a SAR with USER_DEREGISTRATION, and the last NOTIFY reaches the UE through the P-CSCF](figures/04-registration.deregister.notify.svg)

Why no 401 comes back lies in one parameter that the P-CSCF adds. Before the P-CSCF forwards a REGISTER, it looks for an IP association with that UE, and rewrites the `integrity-protected` of the Authorization (TS 24.229 5.2.2.3).

[internal/pcscf/pcscf.go](../../../internal/pcscf/pcscf.go)

```go
	switch {
	case protected || asksSecAgree(req):
		var refusal *sip.Message
		if agreement, refusal = p.receiveSecAgree(st, out, privateID, creds, protected, log); refusal != nil {
			respond(refusal)
			return
		}
		integrity = agreement.integrity
	case associated:
		integrity = sip.IPAssociationYes
	case creds != nil && creds.Response != "":
		integrity = sip.IPAssociationPending
	}
```

A SIP Digest UE without the protection of IMS-AKA does not match the first `case`. This UE has registered already, and the P-CSCF made an IP association at that 200 OK, so `associated` is true and `ip-assoc-yes` goes in. With an answer to a challenge but no association yet, it is `ip-assoc-pending`, as in the second REGISTER of the initial registration. Whatever the UE wrote is not used.

The I-CSCF changes the User-Authorization-Type of the UAR, since the REGISTER has an Expires of 0.

[internal/icscf/icscf.go](../../../internal/icscf/icscf.go)

```go
	uat := cx.Registration
	if req.Get("Contact") != "" {
		seconds, _, err := sip.RequestedExpires(req)
		if err != nil {
			st.Respond(sip.NewResponse(req, 400, sip.NewTag()))
			return
		}
		// TS 29.228 6.1.1: DE_REGISTRATION when the REGISTER asks for an
		// interval of zero.
		if seconds == 0 {
			uat = cx.DeRegistration
		}
	}
```

TS 29.228 6.1.1 gives the UAR a type for an interval of zero and for one that is not. It gives none for a REGISTER whose interval cannot be read, such as one with an Expires that does not read or a `*` without an Expires of 0. Of these, RFC 3261 10.3 step 6 has the registrar refuse a REGISTER that puts a `*` together with an interval other than zero with a 400 (`MUST`). This implementation answers 400 to any REGISTER whose interval cannot be read, at the I-CSCF before the HSS is asked. Refusing it at the I-CSCF without asking the HSS is the choice of this implementation: the I-CSCF claims no interval that the REGISTER did not state, and the REGISTER gets the same answer whether the user is registered or not. An `expires` parameter of the Contact that does not read is another case. RFC 3261 10.2 recommends (`SHOULD`) taking it as 3600, so the REGISTER goes on as a registration for an hour. The parameter still decides over the Expires header (RFC 3261 10.3 step 7), so a Contact with `;expires="0"` beside an `Expires: 0` registers for an hour instead of deregistering. The value of an `expires` parameter is digits only (`c-p-expires` and `delta-seconds` in RFC 3261 25.1), so a quoted `"0"` does not fit it and does not read.

A Contact that has a scheme passes the I-CSCF even when it does not read as a SIP URI, since its interval still reads. A Contact with a host in brackets that is no IPv6 address, or with a port above 65535, is one. The I-CSCF reads no interval from a later Contact, so a later one passes the I-CSCF even without a scheme. If any Contact of the REGISTER does not read, `register` of the S-CSCF answers 400 (RFC 3261 21.4.1) and sends neither a MAR nor a SAR. A REGISTER that puts `*` next to another Contact gets the same (RFC 3261 10.3 step 6). The S-CSCF binds only the first Contact, but a REGISTER is processed completely or not at all (RFC 3261 10.3), so it refuses one that does not read wherever it stands. The initial registration, a re-registration and a deregistration all get 400, and the binding of a registered user stays as it was. A deregistration with an interval of 0 by a user who is not registered does not reach the S-CSCF, though: the UAR with DE_REGISTRATION of the I-CSCF fails, and the answer is 403.

The deregistration with an Expires of 0 gets a UAR with DE_REGISTRATION (1) (TS 29.228 6.1.1). The HSS returns the name of the serving S-CSCF, and the I-CSCF sends the REGISTER there. In `register` of the S-CSCF, a request with an Expires of 0 takes this branch before any challenge.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	if expires == 0 {
		// TS 24.229 5.4.1.4.1: nothing to deregister gets 481 before any
		// authentication, and an existing IP association needs no new
		// authentication.
		if !registered {
			s.respond(st, 481, nil)
			return
		}
		// With IMS AKA, a protected REGISTER needs no new authentication
		// either (5.4.1.2.2 step 2).
		if integrity == sip.IPAssociationYes || integrity == sip.IntegrityProtectedYes {
			s.deregister(st, privateID, wildcard, log)
			return
		}
	}
```

A deregistration of a user with no registration gets 481 before any authentication. A registration past its expiry counts as none here, even while the S-CSCF has not handled that expiry yet. With a registration and an `integrity-protected` of `ip-assoc-yes`, the S-CSCF goes on to `deregister` without a new challenge (TS 24.229 5.4.1.4.1). The IP association shows that this UE registered correctly through the P-CSCF. A deregistration that a UE with IMS AKA sends over the protected path (an `integrity-protected` of `yes`) goes on without a new challenge too (TS 24.229 5.4.1.2.2 step 2). A deregistering request with neither mark gets past this branch and is challenged with a 401, as any other REGISTER. When it carries a correct answer to the pending challenge, it goes on to `deregister` once that answer is checked.

`deregister` checks that a Contact other than `*` is the stored binding, and answers 481 if it is not. A deregistration with `*` is compared with no binding. Then it checks that the request is not out of order ([Why a late deregistration does not remove a newer registration](registration-stale-deregistration.md)), and sends the HSS a SAR with Server-Assignment-Type USER_DEREGISTRATION (5). These lines run after the SAA has returned success.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	if err := s.store.DeleteRegistration(ctx, privateID); err != nil {
		s.storeFailed(st, err, log)
		return
	}
	log.Info("deregistered")
	s.respond(st, 200, func(r *sip.Message) {
		r.Add("Contact", fmt.Sprintf("<%s>;expires=0", reg.Contact))
	})
	s.endRegistration(ctx, reg, reginfo.Unregistered, log)
	s.notifyApplicationServers(st.Request, reg, 0, log)
}
```

The S-CSCF removes the registration from the store and answers with a 200 OK whose Contact has `expires=0`. The HSS answers the SAR before the S-CSCF returns the 200 OK, in the order of the procedure of TS 23.228 5.3.1. Then `endRegistration` sends the subscribers the last NOTIFY with `unregistered`, and `notifyApplicationServers` sends the IP-SM-GW a third-party REGISTER with Expires 0. The IP-SM-GW answers 200 OK, and when the last NOTIFY comes, it removes its own registration from the HSS with a PUR whose `<IP-SM-GW-Number>` is empty.

The result of the SAA splits what the S-CSCF does three ways.

- **Success.** As in the lines above, it removes the registration and answers 200 OK.
- **DIAMETER_ERROR_IDENTITY_ALREADY_REGISTERED.** The HSS has the user registered at another S-CSCF and keeps it there (TS 29.228 8.1.2). The registration here is this S-CSCF's own to end, so it removes the registration and answers 200 OK, as on success.
- **No SAA, or the HSS refuses the SAR.** The S-CSCF keeps the registration and answers 500, and sends neither a NOTIFY nor a third-party REGISTER. It cannot tell whether the SAR did not reach the HSS or only the SAA was lost. When the UE sends the deregistration again, the SAR goes out again too.

### A registration that is not refreshed ends at its expiry

When the UE does not register again before the expiry, the registration expires. The S-CSCF looks for registrations that have reached their expiry every second, and handles each one it finds like this.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// Under the lock, the registration may have ended or been refreshed
	// since its expiry came up.
	if !ok || time.Now().Before(reg.Expires) {
		return nil
	}
	log.Info("registration expired")
	s.endRegistration(ctx, reg, reginfo.Expired, log)
	if !s.tellTimeoutDeregistration(ctx, reg) {
		if !lastAttempt(ctx, reg) {
			return errors.New("the HSS did not answer the SAR of TIMEOUT_DEREGISTRATION")
		}
		log.Warn("the HSS was never told of the expiry: the SAR of TIMEOUT_DEREGISTRATION is not sent again, and the HSS may keep the user registered here",
			"keep_until", reg.KeepUntil)
	}
	return s.store.DeleteRegistration(ctx, privateID)
```

This takes the lock of the user and then reads the registration again. After the expiry came up, another instance may have accepted a re-registration, or a new registration after the expiry. If the expiry is still ahead, nothing happens. If it has passed, the S-CSCF sends the last NOTIFY with `expired`, sends the HSS a SAR with TIMEOUT_DEREGISTRATION (4) (TS 24.229 5.4.2.1.2, TS 29.228 6.1.2), and removes the registration from the store once the HSS has answered. It sends no third-party REGISTER ([When the S-CSCF sends a third-party REGISTER](#when-the-s-cscf-sends-a-third-party-register)).

The search runs every second, so these two messages can come about a second after the expiry itself. What comes meanwhile is handled like this.

- **A request for the user.** The S-CSCF does not send it to the binding whose expiry has passed.
- **A REGISTER.** It finds no binding. The S-CSCF takes it for an initial registration, so its SAR carries `REGISTRATION` and not RE_REGISTRATION, and the NOTIFY of the new registration reports a contact with a new id. When the expiry is handled after such a new registration, the registration it reads has a later expiry, so neither the NOTIFY of the expiry nor its SAR goes out.
- **A protected REGISTER with IMS AKA.** It needs no new challenge while the registration stands, but here it gets 500 (TS 24.229 5.4.1.2.3A), and the UE makes its initial registration again.
- **A deregistering REGISTER.** There is no registration, so it gets 481 ([The UE deregisters](#the-ue-deregisters)).
- **A refresh of a subscription to the registration state.** It gets 200 OK, and the NOTIFY that follows it tells the state as it is then (RFC 6665 4.2.1.2). The contact is already `terminated` with `expired`, the event of a binding that was not refreshed (RFC 3680 4.7.1), although no expiry has been handled yet. With every registration terminated, that NOTIFY ends the subscription with `noresource` (TS 24.229 5.4.2.1.2). The NOTIFY of the expiry that follows goes to the subscriptions that are left, so no subscriber gets a NOTIFY of the expiry twice.

When the subscription itself reaches its expiry without a refresh, the S-CSCF also sends a last NOTIFY with the state as it is then (RFC 6665 4.2.1.4), with the reason `timeout`. If the expiry of the registration has passed already, the contact is `terminated` with `expired`.

The order of telling and removing decides what happens when the SAR gets no answer. The S-CSCF cannot tell then whether the SAR did not reach the HSS or only the SAA was lost, and nothing else would tell the HSS that the registration has ended. In that case `tellTimeoutDeregistration` reports that the HSS did not answer, the registration stays in the store, and the function returns an error. The S-CSCF runs as several instances, and every second each of them looks in the store for what is due. So that two instances do not handle the same expiry, an instance first claims the expiry, which gives it alone the right to handle it for 15 seconds ([What several nodes and failures hand over](design-shared-state.md#another-instance-handles-the-expiry)). An expiry that ends in an error is handled again once its claim runs out, about 15 seconds later, by whichever instance claims it, and that instance sends the same SAR again. The HSS sets the user Not Registered whether it takes the SAR once or twice (TS 29.228 6.1.2.1). The registration that stays is no binding meanwhile, because its `Expires` has passed.

The attempts stop at one of these.

- **The HSS answers.** The registration leaves the store.
- **The user registers anew.** The SAR of the new registration has told the HSS where the user stands, so the expiry handled again leaves the new registration and sends no SAR with TIMEOUT_DEREGISTRATION.
- **The `KeepUntil` comes.** The attempts end at the `KeepUntil`, reg-await-auth after the `Expires`, when the store forgets the registration: the last attempt before then removes it and logs that the HSS was never told, so an HSS that cannot be reached costs a bounded number of SARs.

The NOTIFY goes out at most once all the same: `endRegistration` removes each subscription from the store before it sends the subscription's last NOTIFY, so the expiry handled again finds no subscription left to tell. In exchange, a NOTIFY that could not be sent, or that of an instance that stopped between removing the subscription and sending the NOTIFY, is not sent again, and that subscriber does not learn of the end of the registration from a NOTIFY. This is a simplification of this implementation (TS 24.229 5.4.2.1.2). `TestTheSAROfATimeoutDeregistrationIsSentAgain` in `internal/scscf/scscf_test.go` loses the first SAR, once on its way to the HSS and once after the HSS has taken it. In both cases the SAR goes out again, the subscriber gets one NOTIFY with `expired`, the HSS ends with the user Not Registered, and the registration leaves the store.

The P-CSCF that gets the NOTIFY ends the IP association of the UE, as at a deregistration. The UE also learns from the NOTIFY to its own subscription that it is no longer registered.

### The network cancels a registration

The UE is not the only one that ends a registration. When the operator removes a subscription from the HSS, the HSS sends an RTR (Registration-Termination-Request, Cx command 304) to the S-CSCF where the user is registered (TS 29.228 6.1.3). The User-Name is the private identity, and the Reason-Code of the Deregistration-Reason is PERMANENT_TERMINATION (0).

![The HSS sends an RTR, the S-CSCF removes the registration, sends the P-CSCF and the UE a NOTIFY with rejected, and answers with an RTA. The third-party REGISTER to the IP-SM-GW is not drawn](figures/04-registration.failures.rejected.svg)

The S-CSCF decides from the Reason-Code which `event` the NOTIFY tells the UE (TS 24.229 5.4.1.5).

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
var deregistrationEvents = map[cx.ReasonCode]reginfo.Event{
	// TS 29.228 6.1.3.1: no other S-CSCF can be assigned.
	cx.PermanentTermination: reginfo.Rejected,
	// TS 29.228 6.1.3.1: the user is asked to register again.
	cx.ServerChange: reginfo.Deactivated,
}
```

PERMANENT_TERMINATION means that no other S-CSCF can be assigned either. Registering again would not help, so the event is `rejected`. SERVER_CHANGE asks for a new registration, so the event is `deactivated`. An RTR with a Reason-Code that is not in this table gets DIAMETER_UNABLE_TO_COMPLY. TS 29.228 6.1.3.1 also has NEW_SERVER_ASSIGNED and REMOVE_S-CSCF, which this implementation does not handle and refuses. This is a simplification, and the HSS of this setup sends only the two above.

The S-CSCF removes the challenge it waits on and the registration of the user, sends the last NOTIFY, and tells the IP-SM-GW with a third-party REGISTER too. Then it answers with an RTA of DIAMETER_SUCCESS. It sends no SAR, since the HSS has already deregistered the user (TS 29.228 A.4.4.2). An RTR for a user the S-CSCF does not know gets DIAMETER_ERROR_USER_UNKNOWN (TS 29.229 6.2.2.1).

TS 24.229 5.4.1.5 also has the S-CSCF release the sessions of the contact before the NOTIFY (5.4.5.1.2). This S-CSCF keeps no state of the dialogs it relays, so it does not. This is a simplification, and it is the UE that gets the NOTIFY that releases its calls.

The UE decides from the `event` what to do next. In `ue serve`, these are the lines.

[internal/ue/phone.go](../../../internal/ue/phone.go)

```go
		case state := <-r.lost:
			r.unregistered()
			p.ue.Unbind()
			// TS 24.229 5.1.1.7: with the event rejected the UE releases
			// the dialogs of the identities it lost and does not register
			// again. A call that rings is declined with 603 (Decline).
			if state.Event != reginfo.Deactivated {
				p.log.Info("deregistered by the network", "event", string(state.Event))
				if state.Event == reginfo.Rejected {
					p.releaseCalls()
				}
				continue
			}
			// TS 24.229 5.1.1.7: deactivated asks for a new initial
			// registration, after which the UE subscribes again.
			p.log.Info("registering again after a network-initiated deregistration")
			r.register(ctx)
```

`r.lost` delivers the one NOTIFY that takes the registration away. Unless it is `deactivated`, the UE does not register again. With `rejected` it also releases its calls: a BYE for an established call, a CANCEL for a call it made that is ringing, and a 603 for a call it received that is ringing. With `deactivated` it makes a new initial registration, and subscribes again after it (TS 24.229 5.1.1.7). After an `expired`, too, the UE does not register again by itself.

Suppose the user whose subscription was removed sends a REGISTER again. The HSS answers the UAR of the I-CSCF with DIAMETER_ERROR_USER_UNKNOWN (TS 29.228 6.1.1.1), and the I-CSCF turns that into a 403 (TS 24.229 5.3.1.3).

### The ways a registration ends, side by side

| How it ends | The node that starts it | 401 | Cx | event of the NOTIFY | Third-party REGISTER | What the UE does next |
| --- | --- | --- | --- | --- | --- | --- |
| The UE deregisters | UE | None (`ip-assoc-yes`) | UAR with DE_REGISTRATION, SAR with USER_DEREGISTRATION | `unregistered` | Expires 0 | Does not register |
| The expiry passes | S-CSCF | None | SAR with TIMEOUT_DEREGISTRATION | `expired` | None | Does not register again by itself |
| The HSS removes the subscription | HSS | None | RTR (PERMANENT_TERMINATION) and RTA. No SAR | `rejected` | Expires 0 | Does not register again, and releases its dialogs |
| The HSS changes the serving S-CSCF | HSS | None | RTR (SERVER_CHANGE) and RTA | `deactivated` | Expires 0 | Makes a new initial registration |
| A third-party REGISTER fails, and the iFC is SESSION_TERMINATED | S-CSCF | None | SAR with ADMINISTRATIVE_DEREGISTRATION | `rejected` | Expires 0 | Does not register again, and releases its dialogs |

The iFC of this setup is SESSION_CONTINUED, so the case of the last row does not happen here. The HSS of this setup sends an RTR with SERVER_CHANGE when the operator changes the default identity of a registered user. When every identity is barred, it is PERMANENT_TERMINATION, as for the removal of the subscription.

## Conditions and outcomes

| Condition | Where it is decided | State that changes | Outcome | Basis |
| --- | --- | --- | --- | --- |
| The Accept of a SUBSCRIBE to the reg event lacks `application/reginfo+xml` | `subscribe` of the S-CSCF | None | 406 | RFC 3680 4.5 |
| The identity subscribed to has no registration, or is barred | `subscribe` of the S-CSCF | None | 480 | TS 24.229 5.4.2.1.1 |
| The subscriber is neither the user, nor the P-CSCF of the Path, nor an AS of the iFCs | `authorizedSubscriber` | None | 403 | Step 1 of TS 24.229 5.4.2.1.1 |
| The subscription is accepted | `subscribe` of the S-CSCF | The subscription is stored | 200 OK, and a NOTIFY with the whole state | TS 24.229 5.4.2.1.2 |
| The registration has ended | `endRegistration` | The subscriptions are removed | A last NOTIFY with `terminated;reason=noresource` | TS 24.229 5.4.2.1.2 |
| The registration or the contact of a NOTIFY was ended by the network | `removedByTheNetwork` | The P-CSCF ends the IP association | Requests from the UE are refused. Requests to the UE pass for a while | TS 24.229 5.2.5.2 |
| The REGISTER matches an iFC | `notifyApplicationServers` | None | A third-party REGISTER to the AS | TS 24.229 5.4.1.7 |
| A third-party REGISTER fails, and the iFC is SESSION_TERMINATED | S-CSCF | The registration is removed | A NOTIFY with `rejected` | TS 24.229 5.4.1.5 |
| An active contact of the NOTIFY has `+g.3gpp.smsip` | `takesShortMessages` | SMSRegistrationInfo in the HSS | A PUR | TS 24.341 5.3.2.2, TS 29.328 6.1.2 |
| A re-registration of the same Contact | `accept` | The expiry moves on. The contact keeps its id | A SAR with RE_REGISTRATION, a NOTIFY with `refreshed` | TS 24.229 5.4.2.1.2 |
| A re-registration of another Contact | `accept` | The new binding replaces the old | `registered` with a new id, and `unregistered` for the old binding | TS 24.229 5.4.2.1.2 |
| The answer is wrong | `register` of the S-CSCF | At an initial registration the HSS removes the serving S-CSCF. At a re-registration the registration stays | 403, a SAR with AUTHENTICATION_FAILURE | TS 24.229 5.4.1.2.3B, TS 29.228 6.1.2.1 |
| The REGISTER has no Contact | `register` of the I-CSCF, then `accept` and `answerQuery` | None | A UAR with `REGISTRATION` whatever the Expires holds, and a 200 OK with the stored Contact and the expiry left. No SAR, no NOTIFY, no third-party REGISTER | RFC 3261 10.2.3, 10.3 |
| The interval of a REGISTER with a Contact cannot be read: a Contact that is no name-addr, a `*` without an Expires of 0, or an Expires that does not read with no `expires` parameter | `register` of the I-CSCF | None | 400, with no UAR | Refusing it at the I-CSCF is a choice of this implementation: TS 29.228 6.1.1 names no UAR type for it. A `*` with an interval other than zero gets 400 by RFC 3261 10.3 step 6 (RFC 3261 21.4.1) |
| A Contact of a REGISTER with a Contact does not read: it does not read as a sip or sips URI, it is no name-addr, or a `*` stands next to another Contact | `register` of the S-CSCF | None | 400, with no MAR and no SAR | RFC 3261 10.3, 10.3 step 6, 21.4.1 |
| The `expires` parameter of the Contact of a REGISTER does not read | `sip.RequestedExpires` | The binding, as for 3600 | A UAR with `REGISTRATION`, and a 200 OK with `expires=3600`, or the S-CSCF's maximum if that is shorter | RFC 3261 10.2 (`SHOULD`) |
| A deregistration with no registration, or one past its expiry | `register` of the S-CSCF | None | 481 | TS 24.229 5.4.1.4.1 |
| A deregistration with `ip-assoc-yes`, or with the `yes` of IMS AKA protection | `register` of the S-CSCF | None | On to `deregister` without a new challenge | TS 24.229 5.4.1.4.1, 5.4.1.2.2 step 2 |
| A deregistration with neither mark that answers no pending challenge | `register` of the S-CSCF | A challenge is stored | 401 | TS 24.229 5.4.1.4.1 |
| The Contact of a deregistration is not `*` and not the binding | `deregister` | None | 481 | TS 24.229 5.4.1.4.1 |
| The SAA of a deregistration succeeds, or the user is registered at another S-CSCF | `deregister` | The registration is removed | A 200 OK with `expires=0`, a NOTIFY with `unregistered`, a third-party REGISTER with Expires 0 | TS 24.229 5.4.1.4.1, TS 29.228 8.1.2 |
| The SAA of a deregistration does not come, or fails | `deregister` | The registration stays | 500 | TS 29.228 6.1.2.1 |
| The expiry has passed | `registrationExpired` | The registration is removed once the HSS answers | A NOTIFY with `expired`, a SAR with TIMEOUT_DEREGISTRATION | TS 24.229 5.4.2.1.2, TS 29.228 6.1.2 |
| The SAR of the expiry gets no answer | `registrationExpired`, `lastAttempt` | The registration stays. The last attempt before the `KeepUntil` removes it | The SAR is sent again at the next claim. The NOTIFY is not | TS 29.228 6.1.2.1 |
| A REGISTER comes after the expiry, before it is handled | `registration` | A new registration is stored | A SAR with `REGISTRATION`, a contact with a new id | TS 24.229 5.4.1.2.2A |
| A protected REGISTER comes after the expiry, before it is handled | `reregister` | None | 500 | TS 24.229 5.4.1.2.3A |
| An RTR with PERMANENT_TERMINATION or SERVER_CHANGE | `registrationTermination` | The challenge under way and the registration are removed | A NOTIFY with `rejected` or `deactivated`, an RTA of DIAMETER_SUCCESS. No SAR | TS 24.229 5.4.1.5, TS 29.228 6.1.3, A.4.4.2 |
| An RTR with another Reason-Code | `registrationTermination` | None | DIAMETER_UNABLE_TO_COMPLY | A simplification of this implementation (TS 29.228 6.1.3.1) |
| An RTR for a user the S-CSCF does not know | `registrationTermination` | None | DIAMETER_ERROR_USER_UNKNOWN | TS 29.229 6.2.2.1 |
| The UE gets the event `rejected` | `ue serve` | The registration is gone | The calls are released, and the UE does not register again | TS 24.229 5.1.1.7 |
| The UE gets the event `deactivated` | `ue serve` | The registration is gone | A new initial registration, then a new subscription | TS 24.229 5.1.1.7 |

## How the Lab shows a registration

The **Registrations** panel of the Lab has one row for each registered public identity, with its Contact, expiry and S-CSCF. Picking an identity draws the ladder of its last REGISTER. The Lab asks the nodes nothing. It builds this table only from the copies (HEP) of the messages that each node sent and received.

- From a 200 OK to a REGISTER, it makes a row for each identity in P-Associated-URI. It reads the S-CSCF from the Service-Route.
- From a NOTIFY of the reg event, it updates the state and the expiry of each identity. An identity it knows only from NOTIFYs has no Call-ID of a REGISTER, so it has no ladder.
- It does not count a third-party REGISTER as a registration of the user. It tells one by this function.

[internal/lab/registrations.go](../../../internal/lab/registrations.go)

```go
func isThirdPartyRegister(m *sip.Message) bool {
	from, to := m.Get("From"), m.Get("To")
	return from != "" && to != "" && addressURI(from) != addressURI(to)
}
```

A UE registers itself, so the From and the To of its REGISTER are the same identity. In a third-party REGISTER, From is the S-CSCF and To is the user (TS 24.229 5.4.1.7). A REGISTER whose From and To differ, and its 200 OK, neither add a row nor change one. That message stays in the capture under its own Call-ID.

The ladder shows SIP and Cx, not DNS. A Cx message carries nothing that says which SIP request it was sent for, so the Lab ties them by inference: it takes a Cx request to belong to the last REGISTER of the same user that the same node received within 2 seconds. An RTR, which the HSS starts, follows no SIP request, so the ladder does not draw it.

| Tool | Good for |
| --- | --- |
| Wireshark | Every packet: DNS, TCP, the inside of each AVP |
| Lab | One registration as a ladder, at once. The tie to Cx is inferred |

## What the tests check

This chapter was checked against these tests. Each passes as a Go test of this repository.

- `TestRegEventFollowsTheRegistration` in `internal/scscf/regevent_test.go`. The NOTIFYs to the subscription of the P-CSCF say `registered` at the registration, `refreshed` at the re-registration and `terminated` with `unregistered` at the deregistration, and the last Subscription-State is `terminated` with `noresource`.
- `TestRegEventSubscriptionsThatAreRefused` in the same file. A subscription to a user with no registration gets 480, a subscriber that is neither the user nor the P-CSCF of the Path gets 403 and so does another P-CSCF, a subscription that does not accept reginfo gets 406, and the user's own subscription is accepted.
- `TestRegEventReportsAnExpiredContact` in the same file, and `TestRegistrationExpires` in `internal/scscf/scscf_test.go`. At the expiry a NOTIFY with `expired` comes, and the SARs that reach the HSS are `REGISTRATION` and TIMEOUT_DEREGISTRATION.
- `TestRegEventRefreshReportsTheBindingAsItIsThen` in `internal/scscf/regevent_test.go`. With the sweep set to once an hour, the NOTIFY after a refresh of the subscription reports the contact `active` before the expiry, and `terminated` with `expired` after it, with the Subscription-State `terminated` and `noresource`.
- `TestRegEventSubscriptionThatExpiresAfterTheBindingReportsTheExpiry` in the same file. When a subscription reaches its expiry after the expiry of the registration has passed, its last NOTIFY reports the contact `terminated` with `expired`, with the Subscription-State `terminated` and `timeout`.
- `TestRegEventReportsTheExpiryThroughTheWholeIMS` in `internal/ue/regevent_test.go`. It runs the whole IMS in one process: the NOTIFY of the expiry reaches the UE and the P-CSCF, and the P-CSCF ends the IP association.
- `TestRegisterAfterTheBindingExpiredStartsAfresh`, `TestDeregisterAfterTheBindingExpiredGets481`, `TestProtectedRegisterAfterTheBindingExpiredIsRefused` and `TestTheExpiryOfAReplacedBindingLeavesTheNewRegistration` in `internal/scscf/registration_deadline_test.go`. With the sweep set to once an hour, a REGISTER after the expiry gets 200 OK with a SAR of `REGISTRATION` and a contact with a new id, a deregistration gets 481, and a protected REGISTER with IMS AKA gets 500. An expiry handled after the new registration leaves it in place and sends no SAR.
- `TestTheSAROfATimeoutDeregistrationIsSentAgain` and `TestARegistrationWhoseExpiryTheHSSHasNotHeardIsNoBinding` in `internal/scscf/scscf_test.go`. A SAR of the expiry that is lost goes out again, the registration that stays in the store meanwhile is no binding, and once the HSS answers the registration leaves the store and the user is Not Registered.
- `TestAnExpiryHandledAgainLeavesANewRegistration` and `TestTheLastAttemptOfAnExpiryRemovesTheRegistration` in `internal/scscf/registration_deadline_test.go`, and `TestTheSAROfATimeoutDeregistrationStopsAtTheKeepUntil` in `internal/scscf/scscf_test.go`. When the user registers anew before the next attempt, no SAR with TIMEOUT_DEREGISTRATION goes out and the new registration stays; while the HSS answers nothing, the attempts stop at the `KeepUntil`, and the last attempt removes the registration.
- `TestPCSCFSubscribesToTheRegEventAndEndsTheAssociation` in `internal/pcscf/regevent_test.go`. The headers of the SUBSCRIBE of the P-CSCF, no new subscription at a re-registration, and after the last NOTIFY the association that is kept for a while, with requests to the UE let through and requests from the UE dropped. `TestRemovedByTheNetwork` in the same file tests the cases of the function quoted above.
- `TestThirdPartyRegister` in `internal/scscf/services_test.go`. The To, the Contact, the Expires and the MSISDN of the body of the third-party REGISTER, and the third-party REGISTER with Expires 0 at a deregistration.
- `TestThirdPartyRegisterSubscribesToTheRegistrationState` in `internal/ipsmgw/regevent_test.go`. The headers of the SUBSCRIBE of the IP-SM-GW, the PUR after the first NOTIFY, no PUR at a NOTIFY of the same state, and the PUR that takes the registration back at the last NOTIFY. `TestContactWithoutTheFeatureTag` in the same file tests that a binding without `+g.3gpp.smsip` gets no PUR.
- `TestRegistrationWithSIPDigest` in `internal/scscf/scscf_test.go`. A deregistration with `ip-assoc-yes` gets a 200 OK with `expires=0` without a new challenge, and the SARs are `REGISTRATION` and USER_DEREGISTRATION. `TestDeregisteringAnUnregisteredUserGets481` and `TestDeregistrationWithoutAnSAA` in the same file test the 481 of a deregistration with no registration, and the 500 of a deregistration with no SAA. `TestAnotherSCSCFTookTheUserOver` in the same file checks that, when the HSS answers that it has the user registered at another S-CSCF, the registration here is removed both at a deregistration and at an expiry, and the UE that deregisters gets its 200 OK.
- `TestRegistrationTerminationByTheHSS` and `TestRegistrationTerminationReasons` in `internal/scscf/regevent_test.go`. An RTR with PERMANENT_TERMINATION gives a NOTIFY with `rejected`, one with SERVER_CHANGE `deactivated`, the RTA is DIAMETER_SUCCESS with no SAR, and a Reason-Code that is not handled gets DIAMETER_UNABLE_TO_COMPLY. The same test checks that, while the registration stays, a deregistering request without `ip-assoc-yes` gets a 401.
- `TestRemovedSubscriptionIsDeregisteredThroughTheWholeIMS` in `internal/ue/regevent_test.go`. Removing the subscription from the HSS brings the UE a NOTIFY with `rejected`, and the REGISTER after that gets 403.
- `TestFailedReauthenticationKeepsTheRegistrationExpiry` in `internal/scscf/scscf_test.go`. A wrong answer at a re-registration gets 403, and the registration stays until its expiry.
- `TestRegisterWithoutContactFetchesTheBinding` in the same file. A REGISTER without a Contact is authenticated, returns the stored Contact and expiry without changing them, sends no SAR, and gets a 200 OK without a Contact for a user with no registration. An Expires that does not read does not change that. `TestAFetchDoesNotReadItsExpiresThroughTheWholeIMS` in `internal/ue/registercontact_test.go` runs the whole IMS: a REGISTER without a Contact, with an Expires of 0, one that does not read, or none, gets 200 whether the user is registered or not, and the registration state stays as it was. In the same file, `TestAFetchByAUserWhoIsNotRegisteredLeavesTheSCSCFAtTheHSS` checks that after a fetch by a user who is not registered the HSS keeps the name of the S-CSCF with the user Not Registered, that a REGISTER with `*` and Expires 0 then gets 481 where it got 403 before the fetch, and that a registration afterwards goes to that S-CSCF.
- `TestARegisterWhoseIntervalDoesNotReadGets400WithoutAUAR` and `TestTheIntervalOfARegisterPicksTheUserAuthorizationType` in `internal/icscf/expiry_test.go`. A REGISTER whose interval does not read gets 400 and sends no UAR, both for a registered user and for one who is not. An interval of zero gives a UAR with DE_REGISTRATION, and any other interval, or none, a UAR with `REGISTRATION`. An `expires` parameter that does not read counts as 3600, and an `expires` parameter decides over an Expires that does not read. `TestARegisterWhoseIntervalDoesNotReadGetsTheSame400WhetherRegisteredOrNot` in `internal/ue/registercontact_test.go` runs the whole IMS and checks that the 400 leaves the registration state as it was. `TestAMalformedExpiresParameterRegistersForAnHour` in the same file checks that an `expires` parameter that does not read registers the user, whether registered before or not, with a 200 OK that grants `expires=3600`.
- `TestRegisterWithAContactThatIsNoSIPURIGets400` and `TestRegisterWithALaterContactThatDoesNotReadGets400` in `internal/scscf/scscf_test.go`. They check that a REGISTER with a Contact that does not read as a SIP URI, with a later Contact that is no name-addr, or with a `*` next to another Contact gets 400 as an initial registration, a re-registration and a deregistration alike, that the HSS is sent nothing, and that the binding does not change. `TestARegisterWhoseContactIsNoSIPURIChangesNoRegistration` in `internal/ue/registercontact_test.go` runs the whole IMS and checks that, after this 400, a user who was not registered stays Not Registered at the HSS, and that requests to a user who was registered still reach the contact that it registered.
- `TestRegistration` and `TestThirdPartyRegisterIsNoRegistrationOfTheUE` in `internal/lab/registrations_test.go`. The Lab makes a row for each identity from the 200 OK and the NOTIFYs, and a third-party REGISTER changes no row.

That no third-party REGISTER goes out at an expiry was checked in the code of `registrationExpired`; no test checks it directly. The example of the body of a NOTIFY has the values of a capture in the guide, and the figures are diagrams of how this setup behaves, drawn from the guide. Both are examples for this chapter, not values of the tests.

## Seeing it in the guides and slides

To see it in a capture, the guide has the commands and the display filters in [Subscribe to the registration state](../../guide/en/registration.md#subscribe-to-the-registration-state), [Register the user at the application server: third-party REGISTER](../../guide/en/registration.md#register-the-user-at-the-application-server-third-party-register), [Fetch the bindings](../../guide/en/registration.md#fetch-the-bindings), [Deregistration](../../guide/en/registration.md#deregistration), [Remove a subscription: deregistration by the HSS](../../guide/en/registration.md#remove-a-subscription-deregistration-by-the-hss) and [A wrong password](../../guide/en/registration.md#a-wrong-password). For the Lab, the Lab guide has [What each panel shows](../../guide/en/lab.md#what-each-panel-shows) and [The network cancels a registration](../../guide/en/lab.md#the-network-cancels-a-registration). In the slides, the scenes of the [registration deck](../../../slides/decks/en/04-registration.md) from "The P-CSCF subscribes to the registration state" to "Watching it fail" show the figures of this chapter in steps.

The next chapter follows a call over the routes that registration settled: which requests and responses go through which nodes, and what each node keeps. [Transactions, dialogs and media negotiation in a call](call-signaling.md)
