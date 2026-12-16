# Which request follows Path and which follows Service-Route

Suppose an INVITE for a UE reaches its S-CSCF after registration. The S-CSCF has never talked to the UE directly: the REGISTER came through the P-CSCF and the I-CSCF. Yet the S-CSCF delivers the INVITE to the UE through the P-CSCF that the UE registered through. The other way round, when the UE makes a call, the INVITE goes straight to the S-CSCF that serves the UE, without visiting the I-CSCF.

Both happen because, by the 200 OK of registration, one route was left for each direction: Path, the way from the network to the UE, and Service-Route, the way from the UE to the network. Routes that are merely there do not deliver a request correctly, though. Each node has to tell which direction an arriving request goes, check that the registration still holds, and compare the route the UE put in with the one registration settled; only then is the route used. This chapter follows, condition by condition, how the decision, the state and the outcome change, with the clauses of TS 24.229 (V18.11.0) and the functions of this implementation.

It builds on the introduction's [The first registration](first-registration.md) and [One call](first-call.md). The example is the `deploy/compose` configuration, on the stretch between the UE, the P-CSCF and the S-CSCF. None of it depends on the authentication method: it is the same for the softphone that registers with SIP Digest and for the VoLTE UE that registers with IMS AKA.

## The two routes that registration leaves

![The S-CSCF stores the Path of the REGISTER with the binding, the UE stores the Service-Route of the 200 OK, and the P-CSCF records the same Service-Route](figures/04-registration.routes.register.svg)

Different nodes make the two routes, and different nodes store them.

- **Path.** Before forwarding the REGISTER to the I-CSCF, the P-CSCF puts its own URI in a Path (TS 24.229 5.2.2.1). In this configuration the value is `sip:term@pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr` for a UE that registers with SIP Digest. For a UE that registers with IMS AKA, the REGISTER arrives at the protected port, so the P-CSCF puts in the URI of its protected server port (`...:5064;lr`), so that terminating requests come to that port too. The `;lr` at the end marks the node of this URI as one that follows loose routing (RFC 3261 19.1.1). With loose routing, the Request-URI stays the final destination, and the URIs in Route name only the hops on the way (RFC 3261 6). When it accepts the registration, the S-CSCF stores the list of Paths with the Contact and the expiry. RFC 3327 5.3 has the registrar store the Path list bound to the registration of that Contact.
- **Service-Route.** The S-CSCF puts its own URI in the 200 OK as a Service-Route (TS 24.229 5.4.1.2.2F). The UE stores it, and the P-CSCF records it from the same 200 OK.

These two come first where the S-CSCF builds the 200 OK:

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) bindingResponse(reg Registration, expires time.Duration, c sip.Credentials, ch Challenge) func(*sip.Message) {
	return func(r *sip.Message) {
		for _, p := range reg.Path {
			r.Add("Path", p)
		}
		r.Add("Service-Route", fmt.Sprintf("<sip:orig@%s:%d;lr>", s.cfg.Host, s.cfg.Port))
```

`reg` is the stored registration. The Path goes back as received in the REGISTER; the S-CSCF makes the Service-Route from its own host name and port. The user parts of the two URIs, `term` and `orig`, are marks for telling the direction of requests later, as the next section shows.

| | Path | Service-Route |
| --- | --- | --- |
| Node that makes the value | The P-CSCF puts it in the REGISTER | The S-CSCF puts it in the 200 OK |
| Node that stores it | The S-CSCF, as part of the registration | The UE; the P-CSCF records it too |
| Requests that use it | New requests to the registered UE | New requests from the UE |
| Mark of the direction | User part `term` | User part `orig` |

## The topmost Route decides the direction

The P-CSCF and the S-CSCF both receive requests from the UE and requests towards it. Which they take a request for changes everything that follows. Both nodes decide by whether the topmost Route is one of the URIs they handed out at registration.

5.2.6.2 of TS 24.229 has the P-CSCF treat a request as terminating if it uses the information for terminating calls that the P-CSCF added to its Path entry at registration, and as originating if not. The information may take any form: the port the request arrived at, or a user part or a parameter of the topmost Route. This implementation uses the user part `term`.

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	out := req.Clone()
	top, popped := sip.PopOwnRoute(out, p.ownURIs()...)
	// The Path URI that the P-CSCF put in the REGISTER marks requests to
	// the UE (5.2.6.2).
	l := originating
	if popped && top.User == "term" {
		l = terminating
	}
```

`PopOwnRoute` removes the topmost Route if it is one of the P-CSCF's own URIs, and returns it. If that is `term`, the request is terminating (`terminating`); if not, originating (`originating`). The P-CSCF URI that the UE puts first in an outgoing INVITE has no user part, so it is originating.

The S-CSCF works the same way, by 5.4.3.1 of TS 24.229: a request that uses the information for originating calls that it put in its Service-Route entry is originating, one that does not is terminating. The S-CSCF has two more cases: the `orig` parameter, which marks a request that an application server sends on behalf of the user, and a request coming back from an application server.

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	top, popped := sip.PopOwnRoute(out, s.ownURI())
	log := s.log.With("method", string(out.Method), "call_id", out.Get("Call-ID"))
	odi, returned := top.Params.Get(odiParam)
	if !ims.IsInDialog(st.Request) {
		s.chargeRequest(out)
	}
	switch {
	case ims.IsInDialog(st.Request):
		// A request within a dialog follows the route set the dialog
		// already has (RFC 3261 16.12).
		s.forward(st, out, nil, log)
	case popped && returned:
		s.fromApplicationServer(st, out, odi, log)
	case popped && top.User == "orig":
		s.startedSession(st, ims.OriginatingSession)
		s.originating(st, out, false, log)
	case popped && onBehalf(top):
		s.startedSession(st, ims.OriginatingSession)
		s.originating(st, out, true, log)
	default:
		s.startedSession(st, ims.TerminatingSession)
		s.terminating(st, out, log)
	}
```

As at the P-CSCF, `top` and `popped` come from `PopOwnRoute`; `returned` says whether the removed Route has the `odi` parameter. When a request outside a dialog has a P-Charging-Vector, `chargeRequest` rewrites its IOIs before the direction is decided. The P-Charging-Vector is the header that carries values with which the charging records of the nodes are matched up. Its orig-ioi identifies the operator network that sent the request (TS 24.229 4.5.4). The S-CSCF is the node of the network that sends this request on, to an AS or towards the callee. So it removes the IOIs that came, and puts this network's home domain in the orig-ioi. The `switch` looks at its cases from the top. A request within a dialog (one with a tag in To) is the one case split off before the topmost Route is looked at (`ims.IsInDialog`): its route was set by the dialog, not by registration.

| The arriving request | What the S-CSCF decides |
| --- | --- |
| A request within a dialog | No direction; forward along the dialog's route |
| The topmost Route is its own URI, with the mark of a return from an application server (`odi`) | The rest of a service under way |
| The topmost Route is its own URI, with the user part `orig` (the Service-Route) | A call from a registered UE |
| The topmost Route is its own URI, with the `orig` parameter | A call that an application server makes on behalf of the user |
| None of these | Terminating; deliver to the stored registration |

So Path and Service-Route do more than name where to go: they also tell the receiver which direction an arriving request goes.

## A terminating request goes along the stored Path

Having decided a request is terminating, the S-CSCF adds services and then works out the final destination and the hops on the way from the stored registration, by the procedure of 5.4.3.3 of TS 24.229. Three conditions split the outcome here:

1. **Does the request already have a Route?** A request that an application server returned with a route it chose follows that Route.
2. **Is there a registration?** With no registration, or one past its expiry, there is nowhere to deliver.
3. **Does the Contact meet the caller's preferences?** If the caller asked for capabilities with Accept-Contact and the registered Contact does not meet them, there is nowhere to deliver (TS 24.229 5.4.3.3 step 9, RFC 3841 7.2.4).

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	reg, ok, err := s.store.RegistrationOf(context.Background(), d.ServedUser)
	if err != nil {
		s.storeFailed(st, err, log)
		return
	}
	if !ok {
		// Step 10: no contact to route to. The user may have gone while
		// an application server held the request.
		log.Info("callee has no registration", "callee", d.ServedUser)
		s.respond(st, 480, nil)
		return
	}
```

`d.ServedUser` is the callee's public identity. `RegistrationOf` looks up that identity's registration in the store; if none is found, the answer is 480. With a registration whose Contact does not meet the Accept-Contact, the answer is 480 as well. When the store itself cannot be read (`err`), the answer is a different one (500), so that a failure is not mistaken for "no registration". A registration past its expiry counts here as none, even before the clean-up has come round to it.

With the conditions met, the S-CSCF rewrites the Request-URI and the Route:

[internal/scscf/session.go](../../../internal/scscf/session.go)

```go
	out.RequestURI = reg.Contact
	for i := len(reg.Path) - 1; i >= 0; i-- {
		out.Prepend("Route", reg.Path[i])
	}
```

`reg.Contact` is the address the UE registered, and becomes the final destination. `reg.Path` is the hops on the way, put at the top of Route in the order stored; prepending from the back keeps that order. RFC 3327 5.4 also has the home proxy rewrite the Request-URI to the registered Contact and make the stored Path its Route.

![A terminating INVITE goes from the S-CSCF through the P-CSCF of the stored Path to the UE](figures/04-registration.routes.path.svg)

The Request-URI in the next table is the test Contact that the test `TestTerminatingCallFollowsThePath` registers. When a call comes to UE 2 in the `deploy/compose` setup, the Request-URI is the Contact that UE 2 registered. As [Three things that registration settles](registration.md) shows, the Contact of a UE in this setup has a UUID in the user part; for UE 2 it is `sip:...@172.28.0.101:5060`.

| Header | Value | Its part |
| --- | --- | --- |
| Request-URI | `sip:001010000000001@192.0.2.10:5060` | The registered Contact; the final destination |
| Route | `<sip:term@pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>` | The stored Path; the hop on the way |

The INVITE reaches the P-CSCF of the Route, which takes it for terminating by the `term` of the topmost Route. The P-CSCF has conditions of its own here. The Request-URI of a terminating request should be a Contact that the UE registered, and the P-CSCF first checks that it can read it. If it does not read as a SIP URI, or is text with no scheme, this implementation answers 400 (step 1 of RFC 3261 16.3 says such a request cannot be proxied, but names no status code). If its scheme is none of SIP, SIPS and tel, the P-CSCF answers 416 (step 2 of RFC 3261 16.3). Either way, nothing goes on to the UE. A UE registers only SIP URIs as its Contact (item c of TS 24.229 5.1.1.2.1), so a tel URI matches no record. When it has no record of a registration for the Contact in the Request-URI, this implementation answers 480. Even with a record, if the policy function has told it that the UE's signalling bearer is lost, it answers 500 (step 1 of TS 24.229 5.2.6.4.3). Otherwise, it sends the request to the address the UE's REGISTER came from, since a UE behind NAT cannot be reached at the address in its Contact. Because the request always passes the P-CSCF that the UE registered through, that P-CSCF can keep the IP association with the UE and the control of the voice relay.

## An originating request goes along the Service-Route

In the other direction, the UE makes the route. The UE sets the Route of an outgoing INVITE with this function:

[internal/ue/call.go](../../../internal/ue/call.go)

```go
// routeSet is the preloaded Route of a request from the UE: the P-CSCF,
// then the Service-Route of the registration (TS 24.229 5.1.2A.1.1).
func (u *UE) routeSet(reg Registration) []string {
	return append([]string{"<" + u.pcscfURI() + ";lr>"}, reg.ServiceRoute...)
}
```

`reg.ServiceRoute` is the value received in the 200 OK. The P-CSCF's URI goes first, then the Service-Route in the order received. 5.1.2A.1.1 of TS 24.229 has the UE build the Route of a request for a new dialog or a standalone transaction in this order, and RFC 3608 6.1 says the UE uses the Service-Route in the Route of the initial requests it sends later.

![An originating INVITE goes from the UE through the P-CSCF to the caller's S-CSCF, without the I-CSCF](figures/04-registration.routes.service-route.svg)

The condition here is whether the route the UE put in is the one registration settled. Even if the UE puts in an old or a different route, the request has to reach the S-CSCF it registered with. The P-CSCF compares what is left after removing its own Route with the Service-Route it recorded:

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
		// Step 1 has already removed the P-CSCF's own Route. Step 2 ii:
		// the rest must be the Service-Route of the registration; option
		// b puts it there when the UE did not preload it right.
		if !equalRoutes(out.GetAll("Route"), a.ServiceRoute) {
			log.Info("replaced the preloaded Route with the Service-Route", "route", out.GetAll("Route"))
			out.Remove("Route")
			for _, r := range a.ServiceRoute {
				out.Add("Route", r)
			}
		}
```

`a` is what the P-CSCF recorded at this UE's registration. If the remaining Route differs from the Service-Route, the P-CSCF removes it and puts the Service-Route in its place. Step 2 ii of 5.2.6.3.3 of TS 24.229 gives both rejecting such a request with 400 and replacing the route; this implementation replaces. Either way, a call from the UE reaches no S-CSCF other than the one the UE registered with.

| Header | Value | Its part |
| --- | --- | --- |
| Request-URI | `tel:+1-202-555-0102` | The callee's number; the UE does not know where the callee is |
| Route | `<sip:pcscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>`, `<sip:orig@scscf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr>` | The P-CSCF, and the stored Service-Route |

The S-CSCF takes the request for originating by the `orig` of the topmost Route. On this stretch the request does not pass the I-CSCF, because the I-CSCF is the node that asks the HSS for the serving S-CSCF, and the caller's is already known from the Service-Route. At the entry of the callee's network, the callee's I-CSCF asks for the callee's.

## Conditions and outcomes

| Node | Condition | Outcome | Basis |
| --- | --- | --- | --- |
| P-CSCF | The topmost Route is its own `term` | The terminating procedure | TS 24.229 5.2.6.2 |
| P-CSCF | Originating, and the remaining Route differs from the Service-Route | Replace it with the Service-Route | TS 24.229 5.2.6.3.3 |
| P-CSCF | Terminating, and the Request-URI does not read as a SIP URI | 400 | This implementation's choice (step 1 of RFC 3261 16.3 names no code) |
| P-CSCF | Terminating, and the Request-URI has a scheme that is none of SIP, SIPS and tel | 416 | Step 2 of RFC 3261 16.3 |
| P-CSCF | Terminating, and the signalling bearer is lost | 500 | TS 24.229 5.2.6.4.3 |
| P-CSCF | Terminating, and no record for the Contact | 480 | This implementation's choice |
| S-CSCF | The topmost Route is its own `orig` | The originating procedure | TS 24.229 5.4.3.1 |
| S-CSCF | Terminating, and no registration or one past its expiry | 480 | TS 24.229 5.4.3.3 |
| S-CSCF | Terminating, and no Contact meets the Accept-Contact | 480 | TS 24.229 5.4.3.3, RFC 3841 7.2.4 |
| S-CSCF | Terminating, and a registration | Request-URI to the Contact, Route to the Path | TS 24.229 5.4.3.3, RFC 3327 5.4 |

## What the standard asks, and this implementation's value

c) A) of 5.4.1.2.2F of TS 24.229 asks for the S-CSCF's URI in the Service-Route to carry an indication that requests coming along that route were sent by the UE from its registered Contact (or, with multiple registrations, from that registration flow and its Contact) and are treated as originating. The indication may be a URI parameter, a string in the user part, or a port.

This implementation's indication is the user part `orig`, and every registration gets the same value. From the URI, the S-CSCF therefore learns only that a request is originating, not which registration's Contact it came from. Who the caller is, the S-CSCF decides by step 1 of 5.4.3.2 of TS 24.229: the P-Served-User if there is one, and the P-Asserted-Identity otherwise. A call from a UE has no P-Served-User, so the S-CSCF takes the P-Asserted-Identity that the P-CSCF put in. Do not read this Service-Route value as the standard form that every network uses.

## Via and Record-Route do other jobs

The two routes of this chapter are both routes for "new requests sent later". Two other headers should not be confused with them:

- **Via** is the way back of the response to the request being sent now. Each node adds its Via when it forwards a request and removes it as the response goes back. The 200 OK to a REGISTER comes back to the UE by Via, not by Path or Service-Route.
- **Record-Route** is what a node writes into a request that creates a dialog, saying "send the requests within this dialog through me too". It becomes the route of the requests within the dialog (ACK, BYE and so on), and is set per call. That is also why the S-CSCF puts itself into a terminating INVITE with Record-Route.

| Route | When it is set | Requests that use it |
| --- | --- | --- |
| Via | Each time a request is forwarded | The responses to that request |
| Path | At registration | New requests to the registered UE |
| Service-Route | At registration | New requests from the UE |
| Record-Route | At a request that creates a dialog | The requests within that dialog |

## What the tests check

`TestTerminatingCallFollowsThePath` in `internal/scscf/session_test.go` sends a terminating INVITE to a registered S-CSCF, and checks that the INVITE reaching the test's stand-in P-CSCF has the Contact as its Request-URI and the Path as its Route. The stand-in answers 486, so this is not a call that completes; what it checks is the route. `TestTerminatingCallAfterTheExpiryDoesNotGoToTheContact` in the same file checks that a registration past its expiry gets no INVITE, even before the clean-up, and the call gets 480. `TestOriginatingCallGoesThroughTheRelay` in `internal/pcscf/session_test.go` checks that when the UE sends an INVITE with only the P-CSCF in its Route, the INVITE reaching the S-CSCF has had the Service-Route put into its Route. `TestARequestWhoseNextHopDoesNotReadGets400` and `TestARequestURIOfAnotherSchemeGets416AtThePCSCF` in `internal/pcscf/brackets_test.go` check that, for a MESSAGE from the network to the UE, the P-CSCF answers 400 when the Request-URI does not read and 416 when its scheme is none of SIP, SIPS and tel, and sends nothing on to the UE. The values in the tables are those of these tests and of the `deploy/compose` configuration.

To see the Route of a real INVITE, "1. UE 1 sends the INVITE" and "6. The callee's S-CSCF sends the INVITE along the Path" of the guide [Following a voice call](../../guide/en/call.md) say which headers to look at.

The next chapter on registration looks at how the stored registration is protected from old requests that arrive late in the network. [Why a late deregistration does not remove a newer registration](registration-stale-deregistration.md)
