# iFC and the supplementary services of the MMTel AS

You call a phone that forwards its calls, and another phone rings. You call someone who bars incoming calls, and the call is rejected after an announcement. You call with your number withheld, and the other party sees an anonymous caller. These results are decided by the MMTel AS, acting for each of the two users of the call. The S-CSCF only hands the INVITE to the AS by the conditions of an iFC, and says in P-Served-User whose call it is and on which side. The AS reads that and runs the services of that side in a fixed order. Which services act is decided by the rules of the user's document in the HSS, and the user changes those rules with XCAP over Ut.

This chapter starts from the services that users see, and follows the conditions that decide their results. When the session case of the iFC changes, the services that the AS runs change. When a rule of the document changes, the answer of the AS to the same INVITE changes. With CFNR, the length of a timer decides when the CANCEL goes. When two parties change the same document at once, one PUT gets 412. Each is tied to the function that decides it and the test that checks it.

## The setup and the editions of this chapter

The example is the `deploy/compose` setup. UE 1 (`tel:+12025550101`) calls, UE 2 (`tel:+12025550102`) is the user who sets the services (the served user), and UE 3 (`tel:+12025550103`) is where UE 2's calls are forwarded. The S-CSCF serves all three, and there is one MMTel AS. The figures draw the AS in two places, once for each user it serves.

The nodes that add the services users see, the reference points of the AS, and the Route and P-Served-User of the INVITE that the S-CSCF sends to the AS are in the chapter [What application servers add](services.md). This chapter goes on from there and follows the functions that decide each of them. It takes the reading of INVITE, PRACK and ACK from the chapter [From a number to the other phone](call.md).

The clause numbers are those of the editions of the guide: TS 24.229 V20.1.0, TS 24.604 V19.0.0 (CDIV), TS 24.607 V19.1.0 (OIP, OIR), TS 24.608 V19.0.0 (TIP, TIR), TS 24.611 V19.0.0 (barring), TS 24.615 V19.0.0 (CW), TS 24.623 V19.0.0 (Ut), TS 29.364 V19.1.0 (service data), TS 29.328 V20.0.0 (Sh) and GSMA IR.92 v24.0.

## The services users see, and the conditions that decide them

When UE 1 calls UE 2, the settings of UE 1 and UE 2 change what the users see as follows.

| Setting | What the users see | What decides it |
| --- | --- | --- |
| Both left at the defaults | UE 2 rings. When UE 2 answers, UE 1 learns who answered (TIP) | UE 2's P-CSCF puts P-Asserted-Identity in the 200 OK |
| UE 1 withholds its number with OIR | UE 2 sees an anonymous caller | UE 1's AS makes From anonymous, and UE 2's S-CSCF removes P-Asserted-Identity |
| UE 2 has CFU | UE 2 does not ring, and UE 3 rings. UE 1 gets a 181 | `divertAtSetup` of UE 2's AS, before UE 2 is alerted |
| UE 2 has CFB | When UE 2 is busy, UE 3 rings | `divertOn` of UE 2's AS, after UE 2's 486 |
| UE 2 has CFNR | UE 2 rings, and when the timer expires with no answer, UE 3 rings | The timer that `attempt` of UE 2's AS starts, and `divertOn` |
| UE 2 has CFNL | When UE 2 is not registered, UE 3 rings | The criterion of priority 12, and `divertAtSetup` of UE 2's AS |
| UE 2 has BAIC | UE 1 hears an announcement and the call is rejected with 603. It is not diverted either | `barIncoming` of UE 2's AS, before any other service |
| UE 1 has BAOC | UE 1 hears an announcement and the call is rejected with 603 | UE 1's AS, which sends no INVITE of its own |
| UE 1 calls UE 2 during a call | UE 2 gets the call as a waiting call. UE 1 is not told | UE 2 answers with a 180 that has the call-waiting Alert-Info, and the AS takes the Alert-Info out by the operator's setting |

These results are decided at three levels.

1. **Whether the S-CSCF hands the INVITE to the AS, and as a call of which side.** These are the conditions of the iFCs and the session case in P-Served-User. For the same INVITE, the caller's S-CSCF hands it over by an originating criterion and the callee's S-CSCF by a terminating one.
2. **Whose settings the AS reads.** It is the document in the HSS of the user of P-Served-User. The rules of the document decide which services are on.
3. **The order in which the AS runs the services, and how the leg to the user ended.** Barring is evaluated before diversion. CFU is decided before the user is alerted, CFB and CFNR after.

The sections below go in this order. Then they look at how each service decides and at the conditions when the document is changed over Ut, and last they sum up the conditions and results in a table.

## The conditions of the iFCs, and what happens when the AS does not answer

### When a criterion matches

The S-CSCF tries the iFCs of the user's profile in the order of their priority, smallest first (TS 24.229 5.4.3.2 step 3, 5.4.3.3 step 2A). The profile comes from the HSS with a SAR when the S-CSCF accepts a registration. Each iFC says which requests go to which server (TS 29.228 Annex E). The HSS of this setup gives every subscriber these four criteria for the MMTel AS.

[deploy/compose/hss.yaml](../../../deploy/compose/hss.yaml)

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

A criterion has a priority (`priority`), the points a request has to meet (`trigger_point`), and a destination (`application_server`).

- **trigger_point** ANDs two conditions: the method is INVITE, and the session case (`condition_type_cnf: true`, TS 29.228 B.2.3). The session case is what the request is to the user. `ORIGINATING_REGISTERED` is a call that a registered user makes, `TERMINATING_REGISTERED` a call to a registered user, `TERMINATING_UNREGISTERED` a call to a user who is not registered, and `ORIGINATING_CDIV` a call to the user that the AS diverted.
- **server_name** is the SIP URI of the AS. The S-CSCF looks up its address in DNS.
- **default_handling** is what the S-CSCF does when the AS does not answer. `SESSION_TERMINATED` ends the request, and `SESSION_CONTINUED` skips that AS and goes on to the next criterion. Why the value differs between the originating and the terminating side is in the next section.

The trigger point of a criterion is a set of SPTs (Service Point Triggers). The criteria of this setup put an SPT on the method in group 0 and an SPT on the session case in group 1, with `ConditionTypeCNF` true. Then the criterion matches when every group has one SPT that holds.

[internal/ifc/ifc.go](../../../internal/ifc/ifc.go)

```go
func (t TriggerPoint) matches(req *sip.Message, sc SessionCase) bool {
	groups := map[int][]bool{}
	for _, spt := range t.SPT {
		result := spt.matches(req, sc) != spt.ConditionNegated
		for _, g := range spt.Group {
			groups[g] = append(groups[g], result)
		}
	}
	if t.ConditionTypeCNF {
		// Every group needs one SPT that holds.
		for _, results := range groups {
			if !slices.Contains(results, true) {
				return false
			}
		}
		return true
	}
	// One group needs all of its SPTs to hold.
	for _, results := range groups {
		if !slices.Contains(results, false) {
			return true
		}
	}
	return false
}
```

The inputs are the request `req` and the session case `sc` that the S-CSCF is handling. For each SPT, `spt.matches` gives a result, turned over when `ConditionNegated` is set (a negated SPT holds when its condition does not), and the results are collected by group. When `ConditionTypeCNF` is true, a group in which no SPT holds makes it return `false`: the SPTs of one group are joined by OR, and the groups by AND (TS 29.228 B.2.3). When it is false, one group in which every SPT holds makes it `true`. The SPT of a session case only compares `*s.SessionCase == sc`, so the same INVITE matches priority 10 at the caller's S-CSCF and priority 11 at the callee's. Each criterion matches one session case only, so the four never compete. The two criteria of SMS (priorities 0 and 1) are for REGISTER and MESSAGE, and match no INVITE.

### Why DefaultHandling differs between the two sides

![When the AS does not answer, the S-CSCF ends the call for an originating criterion and goes on without the AS for a terminating one](figures/07-mmtel.ifc.default.svg)

DefaultHandling is what applies when the AS cannot be reached, or answers 408 or a 5xx before any provisional response. The originating criteria (priorities 10 and 13) are SESSION_TERMINATED; the terminating ones (11 and 12) are SESSION_CONTINUED.

Only the originating side ends, so that barring holds. Outgoing barring (BAOC and the like) is applied by the AS on the originating side. If the call went on without the AS when it does not answer, a call that the user has barred would connect. The AS on the terminating side runs forwarding, incoming barring and the handling of identities. Ending the terminating side would turn a failure of the AS into a failed incoming call, so this setup goes on to the callee without the AS. In exchange, incoming barring and forwarding do not apply meanwhile.

Which responses make DefaultHandling apply, which do not, and what each choice gives up, are compared in the chapter [When an application server is not available](design-as-unavailable.md).

## The session case and P-Served-User

### The AS learns the side from P-Served-User

Before the S-CSCF sends a request to the AS of the matching criterion, it adds Route and P-Served-User. These lines do it.

[internal/scscf/services.go](../../../internal/scscf/services.go)

```go
	own := s.ownURI()
	own.Params.Set(odiParam, d.ID)
	toAS.Prepend("Route", sip.NameAddr{URI: own.String()}.String())
	toAS.Prepend("Route", sip.NameAddr{URI: server.String()}.String())
	// 5.4.3.2 step 5 b and 5.4.3.3 step 4 c: whom the server serves, and
	// in which session case, so that one server can tell its originating
	// services from its terminating ones (5.7.1.3A). Those steps leave
	// sescase and regstate to operator policy; this S-CSCF always adds
	// them.
	// There is one value, never two (RFC 8498 5).
	toAS.Set("P-Served-User", d.pServedUser().String())
```

`own` is the S-CSCF's own URI, and the `odi` parameter gets the value of the ODI. `Prepend` adds at the top of Route, so after the two lines Route holds the AS and then the S-CSCF with the ODI. The INVITE reaches the AS first, and when the AS sends it back it comes to the S-CSCF. `d` is the state stored under the ODI. Before these lines, `invoke` makes the value of the ODI a random string, puts the number of the matching criterion in `d.Invoked`, and stores it with `PutOriginalDialog` (TS 24.229 5.4.3.4).

The S-CSCF writes the session case of the matching criterion in P-Served-User for the AS (TS 24.229 5.4.3.2 step 5 b, 5.4.3.3 step 4 c).

```text
P-Served-User: <sip:+12025550101@…>;sescase=orig;regstate=reg
P-Served-User: <sip:+12025550102@…>;sescase=term;regstate=reg
P-Served-User: <sip:+12025550102@…>;sescase=term;regstate=unreg
P-Served-User: <sip:+12025550102@…>;orig-cdiv;regstate=reg
```

![The callee's S-CSCF sends an INVITE with sescase=term; the AS takes UE 2 as the served user and term as the case, and runs the terminating services](figures/07-mmtel.sescase.term.svg)

UE 1 placed this call, yet the AS needs UE 2’s settings here. The URI in P-Served-User names that subscriber, and `sescase=term` in the same header selects terminating services.

[internal/mmtel/call.go](../../../internal/mmtel/call.go)

```go
func (as *AS) serve(in *sip.IncomingCall) {
	req := in.Request
	log := as.log.With("call_id", req.Get("Call-ID"))
	// TS 24.229 5.7.1.3A: the S-CSCF names the served user in
	// P-Served-User, and this S-CSCF always adds the session case. A
	// request without one came by no filter criterion. The INVITE to a
	// conference URI comes that way, by DNS (conference.go).
	served, err := sip.ParsePServedUser(req.Get("P-Served-User"))
	if err != nil || served.SessionCase == sip.SessionCaseNone {
		if _, ok := as.conferenceID(req.RequestURI); ok {
			as.joinConference(in, log)
			return
		}
		log.Info("INVITE without a served user and its session case", "p_served_user", req.Get("P-Served-User"))
		in.Reject(403, as.warning("No served user"))
		return
	}
```

`sip.ParsePServedUser` reads P-Served-User, and when `served.SessionCase` is not empty, `run` later goes to the steps of that case. An INVITE without P-Served-User did not come by an iFC. The AS joins it to a conference if it is for a conference URI ([Announcements, ringback tones and conferences of the MRF](mrf.md)), and otherwise rejects it with 403: it cannot tell whose services to run.

### The order of the services in each case

In the table, OCB is the barring of outgoing calls, ICB the barring of incoming calls, and ACR the rejection of anonymous calls.

| Case | The order of the services the AS runs |
| --- | --- |
| orig | OCB, OIR, then TIP for the responses |
| term | ICB and ACR, CFU and CFNL, OIP, CAT, the leg to the user; by how it ends, CFB, CFNRc or CFNR; then TIR and CW for the responses (and History-Info for a diverted-to user) |
| orig-cdiv | The OCB of the diverting user |

This function holds the steps of the terminating case.

[internal/mmtel/sessioncase.go](../../../internal/mmtel/sessioncase.go)

```go
func (c *call) terminating() {
	inv, fields, err := c.newInvitation(c.in.Request.RequestURI)
	if err != nil {
		c.storeFailed(err)
		return
	}
	// ICB and ACR first: they decide on the caller's identity, which OIP
	// may take out of the request (TS 24.607 4.3.3 NOTE 2), and they come
	// before diversion (TS 24.611 4.6.7).
	info := c.callInfo(fields, inv.RequestURI)
	if c.barIncoming(info) {
		return
	}
	// CFU, and CFNL for a user who is not registered (TS 24.604 4.6.7).
	if d, ok := c.divertAtSetup(info); ok {
		c.divert(d)
		return
	}
	// OIP (TS 24.607 4.5.2.9), then TIR (TS 24.608 4.5.2.9) for the
	// responses.
	c.presentOriginatingIdentity(&inv, fields)
	c.withholdTerminatingIdentity(fields)
	c.withhold = c.withholdSession(info)
	// CAT (TS 24.182 4.5.5.3.7), from the MRF before the INVITE goes on.
	c.startAlertingTone(fields)
	inv.Headers = fields.Headers
	r := c.attempt(inv, c.noReplyTimer(info))
	// The callee did not answer: the tone stops before the caller hears
	// how the call goes on.
	c.stopAlertingTone("the leg to the served user ended")
	// CFB, CFNRc and CFNR, on how the leg to the served user ended (TS
	// 24.604 4.5.2.6.3).
	if d, ok := c.divertOn(r, info); ok {
		c.divert(d)
		return
	}
	c.finish(r)
}
```

Barring comes first (TS 24.611 4.6.7). When `barIncoming` rejects the call, it ends there, with no diversion and no alerting. Next, `divertAtSetup` evaluates CFU, and CFNL for a user who is not registered. Both divert when the INVITE arrives, so the user is not alerted. Then OIP, TIR and CAT act on the INVITE, and `c.attempt` tries the leg to the user. Its result `r` is how the user answered. `divertOn` evaluates the rules as CFB for a 486, CFNR when the no reply timer expired, and CFNRc when the user could not be reached. When none applies, `c.finish(r)` passes the user's answer to the caller as it is. The services that act on the responses run in another function, `servicesOnResponse`. On the terminating side, TIR puts `id` into the Privacy of a response, and CW handles the Alert-Info of a 180 for a waiting call.

Because of this order, a call to a user who bars incoming calls and also has CFU set is rejected, not diverted. And UE 2's phone does not ring with CFU but does with CFNR: CFU is decided before `attempt`, CFNR after it.

## The ODI and three dialogs

### The AS is a routeing B2BUA

![The INVITE that the AS sends back reaches the S-CSCF with the ODI, and the S-CSCF goes on matching after the criterion that matched](figures/07-mmtel.odi.odi.svg)

The MMTel AS is a routeing B2BUA (TS 24.229 5.7.5). It answers the INVITE it got as a UA, and sends a new INVITE with its own Call-ID along the rest of the Route. The new INVITE comes back to the S-CSCF with the ODI, and the S-CSCF goes on matching after the criterion that matched. The IP-SM-GW ([Delivering SMS and reporting on it](sms.md)) sends nothing back; the MMTel AS does.

It is a B2BUA and not a proxy because every service needs one. With CFNR, the AS cancels the leg that rings itself and sends a new INVITE to another target. A diversion that changes To, an OIR that makes From anonymous, a barring that plays the caller an announcement before the rejection, and a conference all need the AS to hold dialogs of its own. TS 24.604 4.5.2.6.0 lets an AS that diverts without changing To act as a proxy, but this AS acts as a B2BUA for every service.

### The S-CSCF goes on from the state stored under the ODI

The S-CSCF that gets the request back reads the state it stored under the ODI, and goes on matching. This function goes on.

[internal/scscf/services.go](../../../internal/scscf/services.go)

```go
func (s *SCSCF) invokeApplicationServers(st *sip.ServerTransaction, out *sip.Message, d OriginalDialog, log *slog.Logger) {
	for i := d.Invoked + 1; i < len(d.Criteria); i++ {
		if !d.Criteria[i].Matches(out, d.SessionCase) {
			continue
		}
		if s.invoke(st, out, d, i, log) {
			return
		}
		// The server failed and its criterion says SESSION_CONTINUED: the
		// evaluation goes on from step 5 (5.4.3.2) or step 4 (5.4.3.3)
		// with the criteria after it.
	}
```

`d` is the state stored under the ODI, and `d.Invoked` is the number of the criterion that sent the request away before. The loop starts at `d.Invoked + 1`, so the same request never goes to the same AS again. A criterion that `Matches` does not hold for is skipped, and when `invoke` sends the request to the AS of a matching one, the function returns. If the AS does not answer and its criterion is `SESSION_CONTINUED`, `invoke` returns `false` and the loop goes on to the next criterion. When no criterion is left, the request goes on to its destination after the loop: on the originating side, to the network of the number; on the terminating side, to the callee's UE.

### What the capture shows

A call from UE 1 to UE 2 becomes three dialogs, C1, C2 and C3.

```text
 UE 1 ... S-CSCF -- AS(UE 1) -- S-CSCF ... I-CSCF ... S-CSCF -- AS(UE 2) -- S-CSCF ... UE 2
 |<------ C1 ------>|<------------------ C2 ------------------->|<--------- C3 ---------->|
```

| What to see | What to look for |
| --- | --- |
| Call-ID | Three per call. A diverted call has up to six (five with CFU, which does not alert UE 2 and so has no C3). |
| icid-value of P-Charging-Vector | The same in all three, inside the network. The Lab joins them into one call by it. |
| LIR | It belongs to dialog C2. |
| PRACK and ACK | They go dialog by dialog. The ACK can reach UE 2 before the 200 reaches UE 1. |
| BYE | The AS answers it, and sends a new BYE with the same Reason on the next dialog. |

The LIR belongs to C2 because what the S-CSCF sends to the I-CSCF after ENUM is the INVITE that UE 1's AS sent back. The ACK can reach UE 2 before the 200 reaches UE 1 because the AS acknowledges each 2xx on its own side at once. The P-CSCF removes P-Charging-Vector from what it sends to a UE, so it does not show on the legs to the UEs.

A diverted call has up to six dialogs: C1 on UE 1's originating side, C2 up to UE 2's AS, C3 from UE 2's AS to UE 2, then C4 for the diverted INVITE, C5 after the originating services of the diverting user, and C6 from UE 3's AS to UE 3. CFU does not alert UE 2, so it makes no C3 and has five. The CFNR ladder of the guide shows C1 to C6.

### The S-CSCF notices a diversion

When the AS sends a terminating INVITE back to another target, the S-CSCF takes it as a diversion and stops evaluating the iFCs of the terminating case (TS 24.229 5.4.3.3 step 3). Whether it then runs the originating services of the diverting user is not fixed by the standard. The S-CSCF chooses by its configuration: it either sends the request on (a) or evaluates the originating services after retargeting (b). This S-CSCF chooses by the user's iFCs (NOTE 6 of the same step). In this setup the diverting user has criteria of ORIGINATING_CDIV, so the S-CSCF goes on with the originating services.

[internal/scscf/services.go](../../../internal/scscf/services.go)

```go
	if d.terminating() && !sameTarget(out.RequestURI, d) {
		s.retargeted(st, out, d, log)
		return
	}
```

The inputs are the request that came back, `out`, and the state stored under the ODI, `d`. In the terminating case, when the Request-URI is not the stored target (or an alias of the served user), it goes to `retargeted`. When the served user has criteria of ORIGINATING_CDIV, `retargeted` evaluates them for the diverting user. Without them, it routes the request as the originating case does. In this setup priority 13 matches, and the INVITE comes to the AS once more with `orig-cdiv`. There the AS runs only the OCB of the diverting user, so a diversion to a target that UE 2 has barred stops here (TS 24.611 4.6.7).

## The settings are one document in the HSS

![On an incoming INVITE the AS reads UE 2's document with a UDR, and keeps no copy](figures/07-mmtel.document.nocopy.svg)

Each user has one XML document, of XCAP simservs (TS 24.623, RFC 4825). It lives only in the HSS, as Sh repository data under the Service-Indication `MMTEL-Services` (TS 29.364 7.2). The AS reads it with a UDR for each call and keeps no copy, so that any instance of the AS can take any call. With several instances of the AS, nothing about the settings has to be kept in step between them.

The first document has rules for every service that IR.92 asks for. The rules of CDIV and CB are switched off with the condition `rule-deactivated`, and have an empty target.

[deploy/compose/hss.yaml](../../../deploy/compose/hss.yaml)

```yaml
            <cp:rule id="cfu">
              <cp:conditions><rule-deactivated/></cp:conditions>
              <cp:actions><forward-to><target/></forward-to></cp:actions>
            </cp:rule>
```

The UE adds no rule. It turns a service on by changing a rule (GSMA IR.92 2.3.2 Note 3). To turn CFU on, it takes `<rule-deactivated/>` out of this rule and puts the target in `<target>`. The address of the document is `http://xcap.ims.mnc001.mcc001.3gppnetwork.org/simservs.ngn.etsi.org/users/<XUI>/simservs.xml`, where the XUI is the user's public identity.

## How each service decides

### A plain call, and TIP

![The P-CSCF that gets UE 2's 200 OK puts the P-Called-Party-ID of the INVITE into the P-Asserted-Identity of that 200 OK](figures/07-mmtel.normal.answer.svg)

With the default document, the AS changes nothing in the call. Still, the INVITE goes through the AS twice, and each time the AS reads the document of the served user with a UDR. Every user has TIP by default: UE 2's P-CSCF puts the P-Called-Party-ID of the INVITE into the P-Asserted-Identity of UE 2's 200 OK (TS 24.229 5.2.6.4.4 step 1, TS 24.608 4.5.2.4). That is how UE 1 learns who answered.

### OIR and OIP

![UE 2's S-CSCF removes P-Asserted-Identity from an INVITE with id in Privacy, and UE 2 gets an anonymous From that does not point to UE 1](figures/07-mmtel.oir.deliver.svg)

When UE 1 sets its default to restricted with `ue xcap oir restricted` and calls, these nodes each change one thing.

| Node | What it does |
| --- | --- |
| UE 1's AS | Adds `Privacy: id` and sets From to `"Anonymous" <sip:anonymous@anonymous.invalid>`. Keeps P-Asserted-Identity. |
| UE 2's AS | Runs OIP and keeps `id`. |
| UE 2's S-CSCF | Removes P-Asserted-Identity: the UE is outside the trust domain. |

Inside the network, the identity stays as the network asserted it. It is hidden only from a UE outside the trust domain (TS 24.229 5.4.3.3 step 12, 4.4.2). OIR is in the temporary mode, so the UE can present its number for one call with `Privacy: none` (TS 24.607 4.5.2.4). TIR is the same mechanism the other way round: UE 2's AS puts `id` in the Privacy of the response, and UE 1's P-CSCF removes P-Asserted-Identity (TS 24.608 4.5.2.9, RFC 3325 7).

### CFU, CFB and CFNL

![The diverted INVITE comes back to the AS with orig-cdiv, and the AS runs only the outgoing barring of UE 2, the diverting user](figures/07-mmtel.cfu.ocb.svg)

With CFU, UE 2's AS diverts the call when the INVITE arrives (TS 24.604 4.5.2.6.3 item 1). It tells the caller with 181 Call Is Being Forwarded (4.5.2.6.4), and puts the reason for the diversion on the Request-URI of the diverted INVITE, C4 (RFC 4458).

| What to see | What to look for |
| --- | --- |
| Request-URI of the diverted INVITE (C4) | `sip:+12025550103@…;user=phone;cause=302` |
| History-Info | Index 1 is UE 2; index 1.1 is UE 3, with `mp=1`. |
| 181 | The target's entry has `Privacy=history`: UE 2's AS does not know whether UE 3 allows its number to be shown. |

The reasons are the constants of `internal/mmtel/diversion.go`: 302 for CFU, 486 for CFB, 408 for CFNR, 404 for CFNL and 503 for CFNRc (TS 24.604 Annex C). A call can be diverted five times at most (the operator setting of `hss.yaml`); beyond that, the AS answers 480 (486 for CFB) with `Warning: 399` (4.5.2.6.1).

With CFB, the AS first alerts UE 2. When UE 2 answers C3 with 486 Busy Here, the AS acknowledges it, sends the 181, and diverts with `cause=486`. With CFNL, a call to UE 2, who is not registered, reaches the AS by the TERMINATING_UNREGISTERED criterion of priority 12.

![For a call to UE 2, who is not registered, the LIR of the I-CSCF gets 2003, and the S-CSCF takes the profile with a SAR of UNREGISTERED_USER](figures/07-mmtel.cfnl.sar.svg)

| Step | What to see | What to look for |
| --- | --- | --- |
| 1 | The I-CSCF's LIR | DIAMETER_UNREGISTERED_SERVICE (2003) with the S-CSCF capabilities. |
| 2 | The S-CSCF's SAR | UNREGISTERED_USER, for the profile. |
| 3 | INVITE to the AS | `sescase=term;regstate=unreg` |
| 4 | The AS diverts | By the rule with `<not-registered/>`, at once, `cause=404`. |

The LIA is 2003 because every test subscriber has an iFC of TERMINATING_UNREGISTERED (TS 29.228 6.1.4.1 step 3). A subscriber without it would get DIAMETER_ERROR_IDENTITY_NOT_REGISTERED, and the I-CSCF would answer 480. Without CFNL, the AS sends the INVITE back unchanged and the S-CSCF answers 480.

### CFNR: a timer decides when the CANCEL goes

![When UE 2's first 180 reaches the AS, the AS starts a no reply timer as long as UE 2's NoReplyTimer](figures/07-mmtel.cfnr.timer.svg)

With CFNR, the AS times the call while it alerts UE 2. The timer starts when the first 180 of the leg to UE 2 reaches the AS (TS 24.604 4.5.2.6.3 item 2).

[internal/mmtel/call.go](../../../internal/mmtel/call.go)

```go
			if code == 180 && noReply > 0 && timer == nil {
				// TS 24.604 4.5.2.6.3 item 2: the first 180 starts the no
				// reply timer, and a 180 of another fork does not start
				// it again.
				timedOut = make(chan struct{})
				timer = c.as.cfg.AfterFunc(noReply, func() { close(timedOut) })
				go c.cancelOnNoReply(out, timedOut, settled)
			}
```

`attempt` takes the responses of the leg to UE 2 one by one. Only when `code == 180`, the length `noReply` is not zero and there is no timer yet does it start one with `AfterFunc`. Because of the `timer == nil` condition, a second 180 from another branch of a fork does not start the timer again. When the timer expires, `cancelOnNoReply` sends a CANCEL with `Reason: SIP;cause=408;text="Request Timeout"` on the leg to UE 2.

This function decides the length.

[internal/mmtel/diversion.go](../../../internal/mmtel/diversion.go)

```go
// noReplyTimer is how long the leg to the served user may ring before
// CFNR diverts the call: the NoReplyTimer of the user, or else the
// operator's default (TS 24.604 4.8.1, 4.9.1.1A). It is 0 when no rule
// for no answer can match this call, so that no timer runs. An operator
// default below the least time a user may set (5 s) counts as that
// time.
func (c *call) noReplyTimer(info simservs.CallInfo) time.Duration {
	cdiv := c.communicationDiversion()
	if cdiv == nil || !simservs.EvaluateDiversion(&cdiv.CommunicationDiversion, simservs.OnNoAnswer, info).Diverts() {
		return 0
	}
	return time.Duration(max(cdiv.NoReplyTimer(), simservs.MinNoReplyTimer)) * time.Second
}
```

For a call that no rule for no answer matches, it returns 0, and no timer runs. With such a rule, it takes the user's `NoReplyTimer`, and without one the operator's default (TS 24.604 4.8.1). In the `hss.yaml` of this setup, both the `NoReplyTimer` of the user's document and the operator's default are 20 seconds. The user can change it with `ue xcap noreply` to any value from 5 to 180 seconds (4.9.1.1A).

So the time from the 180 to the CANCEL is that value itself: 5 s with `noreply 5`, and about 10 s after a change to `noreply 10`. `scripts/e2e-mmtel.sh` is the e2e script: it makes the calls of each supplementary service in turn and checks their signals in the capture. The steps to run it are in ["Run it"](../../guide/en/mmtel.md#run-it) of the guide. The script sets the no reply timer to 5 seconds, and in the capture of the guide the CANCEL comes 5.0 s after the first 180. The 10 s example is derived from this function and the test; the author did not measure it in a capture.

![After the timer expires, UE 2's AS sends a 199 on C2, and UE 1's AS keeps its one early dialog by not passing it to UE 1](figures/07-mmtel.cfnr-divert.early.svg)

After the CANCEL, UE 2 answers 487 and the leg to UE 2 ends. UE 2's AS sends 199 Early Dialog Terminated on C2 to end UE 2's early dialog (RFC 6228). UE 1's AS keeps its one early dialog with UE 1 and does not send the 199 on to UE 1. So UE 1 gets the 181 and UE 3's responses on the same early dialog. From the 181 on it goes as with CFU, diverting with `cause=408`.

### Barring

![UE 2's AS, with incoming barring set, evaluates the barring before any other service and keeps the call from UE 2](figures/07-mmtel.barring.bar.svg)

| Service | Setting | What to see |
| --- | --- | --- |
| BAIC | UE 2's `baic on` | UE 2's AS answers 603 Decline, before any other service. |
| ACR | The rule with `<anonymous/>` | 433 Anonymity Disallowed. |
| BAOC | UE 1's `baoc on` | UE 1's AS answers 603 and sends no INVITE of its own. Emergency calls are never barred. |
| BOIC, BOIC-exHC | `boic on` and so on | The callee's country code against the home network's, `1`. |

Before the 603 or 433, the caller hears an announcement. The AS sends the MRFC an INVITE without SDP, and answers the caller with a 183 that has the SDP of the MRFP and `P-Early-Media: sendonly`. The chapter [Announcements, ringback tones and conferences of the MRF](mrf.md) follows that flow.

BOIC bars outgoing international calls. Whether a call is international is decided from the country code of the callee's number by this function.

[internal/simservs/evaluate.go](../../../internal/simservs/evaluate.go)

```go
// SIMPLIFIED: TS 24.611 4.9.1.4. The country of a number is read from
// its country code, so countries that share a code (the NANP countries
// under 1) count as one. A number without a country code (a local number
// with phone-context) is taken to be in the country of the served user.
// Number plans per country are out of scope.
func international(call CallInfo) bool {
	number, ok := telephoneNumber(call.CalledIdentity)
	if !ok || call.HomeCountryCode == "" || !strings.HasPrefix(number, "+") {
		return false
	}
	located := call.VisitedCountryCode
	if located == "" {
		located = call.HomeCountryCode
	}
	return !strings.HasPrefix(number[1:], located)
}
```

The input is the call information `call`, with the callee's number `CalledIdentity` and the home network's country code `HomeCountryCode`. In this setup that code is the `1` of `deploy/compose/mmtel.yaml`. When the user is not abroad, `located` is the home country code. A number that starts with `+1` is not international. So when UE 1 sets `boic on` and calls UE 2 (`tel:+12025550102`), the call is not barred: UE 2's country code is 1, the same as the home network's. As the comment says, treating the North American Numbering Plan countries that share code 1 as one country is a simplification.

### CW and HOLD

![During a call, UE 2 answers a second call with a 180 that has the call-waiting Alert-Info, and the AS takes the Alert-Info out by the operator's setting before passing it on](figures/07-mmtel.cw-hold.cw.svg)

IR.92 asks for call waiting to be done by the UE, not the network (2.3.4). During a call, UE 2 answers a second call with a 180 that has `Alert-Info: <urn:alert:service:call-waiting>` (TS 24.615 4.5.5.3.2, RFC 7462). The AS passes it on, or takes the Alert-Info out by the operator's setting (4.5.5.2.3). The document of this network has `calling-user-receives-notification-his-call-is-waiting` set to `false`: the caller is not told. A hold is a re-INVITE with `a=sendonly`, which the AS passes on to the other leg as it came (TS 24.610 4.5.2.1).

## Changing a rule over Ut: ETags and conditional updates

### What one change sends

`ue xcap set cfu on tel:+12025550103` sends these requests.

| Step | Request | Response, and the Sh in between |
| --- | --- | --- |
| 1 | GET, no credentials | No UDR. 401 with two challenges, SHA-256 then MD5, the same for every user. |
| 2 | GET with `Authorization: Digest` | Two UDRs: the Ut password, then the document. 200 with `ETag: "0"`. |
| 3 | PUT of one rule, a node selector after `~~`, `If-Match: "0"` | A PUR with `<SequenceNumber>1</SequenceNumber>`. After the PUA, 200 with `ETag: "1"`. |
| 4 | GET | The document, printed as settings. |

The AS sends the first 401 without reading anything about the user. The realm of the challenges is the home domain, the same for every user, so the 401 is the same whether or not the XUI names a real user (TS 24.623 5.3.2.2). The two challenges come SHA-256 first, then MD5 (RFC 7616 3.3), and the UE answers the first it supports, here SHA-256. The Authorization of the second GET reads `algorithm=SHA-256`. Only now does the AS read the repository data with the Service-Indication `Ut-Digest-Credential`, which holds H(A1) values and not the password, and checks the answer.

The ETag is the Sequence Number of the repository data in the HSS. The AS sends the number it read, moved on by one, in the PUR, and the HSS stores the update only after checking that this number comes next after its own (TS 29.328 6.1.2.1).

### 412 when the version does not match

![On a PUT the AS reads the credential and the document again, and checks that If-Match matches the version it read before it replaces the rule](figures/07-mmtel.ut-change.reread.svg)

On a PUT, the AS reads the document again and compares If-Match with the ETag of the version it read.

[internal/xcap/handler.go](../../../internal/xcap/handler.go)

```go
		etag := entityTag(stored.SequenceNumber)
		if status := precondition(r, etag, true); status != 0 {
			w.Header().Set("ETag", etag)
			h.answer(w, r, t, status, "")
			return
		}
```

`stored.SequenceNumber` is the version read from the HSS, and `entityTag` makes an ETag such as `"0"` of it. `precondition` returns 412 (Precondition Failed) when If-Match does not match this ETag (RFC 4825 7.11). The AS then sends no PUR, and the document does not change.

Another write can also come in between the read of the document and the PUR. Then the HSS refuses the PUR.

[internal/xcap/handler.go](../../../internal/xcap/handler.go)

```go
		err = h.repo.UpdateRepositoryData(r.Context(), t.xui, simservs.ServiceIndication, stored.SequenceNumber, next.RootElement())
		if isResult(err, diameter.Experimental(sh.DiameterErrorTransparentDataOutOfSync)) {
			if conditional {
				h.answer(w, r, t, http.StatusPreconditionFailed, "the document changed meanwhile")
				return
			}
			if attempt < maxAttempts {
				continue
			}
			w.Header().Set("Retry-After", "1")
			h.answer(w, r, t, http.StatusServiceUnavailable, "the document keeps changing")
			return
		}
```

When the HSS answers DIAMETER_ERROR_TRANSPARENT_DATA_OUT_OF_SYNC (5105), the version that was read is out of date. A conditional request, with If-Match or If-None-Match, gets 412 from the AS here too. A request without a condition reads the newer document and makes the same change again, up to a fixed number of attempts. The UE's `ue xcap` always puts If-Match on a PUT, so what the UE gets is 412.

Take two parties who change the settings at once. Two devices of the same user both read the document with `ETag: "0"`. The first PUTs the CFU rule with `If-Match: "0"`, and the document moves on to version 1. The second PUTs the CFB rule with the same `If-Match: "0"`; the version does not match, so it gets 412. The second reads the document again, PUTs with `"1"`, and succeeds. The final document holds both the CFU and the CFB rules, at version 2. Neither change silently overwrites the other.

The ladders of the Lab show neither XCAP nor Sh: neither belongs to a SIP request. The capture has them, as HTTP on port 80 and Diameter on port 3868. Turning CFU on in the Lab makes the ETag in its list go up by one.

## Conditions and results

| Condition | Decision | State | Result | Basis |
| --- | --- | --- | --- | --- |
| An INVITE of a registered user reaches the caller's S-CSCF | `TriggerPoint.matches` matches priority 10 | The number of the matching criterion is stored under the ODI | Route with the AS and the S-CSCF with the ODI; to the AS with a P-Served-User of `sescase=orig` | TS 24.229 5.4.3.2 steps 3 and 5 |
| An INVITE to the user reaches the callee's S-CSCF | Priority 11 matches if the user is registered, 12 if not | As above | To the AS with a P-Served-User of `sescase=term` | TS 24.229 5.4.3.3 steps 2A and 4 |
| The AS cannot be reached, or answers 408 or a 5xx before any provisional response | The DefaultHandling of the matching criterion | None | For an originating criterion the call ends; for a terminating one it goes on to the callee without the AS | The iFCs of this setup |
| The AS sends the request back | `invokeApplicationServers` matches from `d.Invoked + 1` | The state stored under the ODI is read | To the AS of the next matching criterion, or to the destination when none is left | TS 24.229 5.4.3.4 |
| An INVITE without P-Served-User reaches the AS | `serve` | None | Joined to a conference if it is for a conference URI; otherwise 403 | TS 24.229 5.7.1.3A |
| A rule of incoming barring matches | `barIncoming` | None | An announcement, then 603 (433 for ACR). No diversion and no alerting | TS 24.611 4.6.7 |
| The CFU rule is on | `divertAtSetup` | None | A 181, and the diverted INVITE with `cause=302`. UE 2 does not ring | TS 24.604 4.5.2.6.3 item 1 |
| A user who is not registered has a CFNL rule | The criterion of priority 12, and `divertAtSetup` | The LIA's 2003, the SAR of UNREGISTERED_USER | Diverted at once with `cause=404` | TS 29.228 6.1.4.1 step 3 |
| The user answers 486, with a CFB rule | `divertOn` | None | ACK, 181, diverted with `cause=486` | TS 24.604 4.5.2.6.3 |
| A rule for no answer, and the first 180 arrives | `noReplyTimer` and `attempt` | The no reply timer | On expiry, a CANCEL with Reason 408, a 199, and diversion with `cause=408` | TS 24.604 4.5.2.6.3 item 2 |
| No rule for no answer matches | `noReplyTimer` gives 0 | No timer runs | The user's answer is passed on as it is | The choice of this implementation |
| The terminating AS sends the request back to another target | `sameTarget` is false, so `retargeted` | The terminating evaluation stops | To the AS with `orig-cdiv`, which runs only the OCB of the diverting user | TS 24.229 5.4.3.3 step 3 |
| The call is diverted more than five times | The operator's limit (`hss.yaml`) | None | 480 (486 for CFB) with `Warning: 399` | TS 24.604 4.5.2.6.1 |
| BOIC, and the callee's country code is the home network's | `international` | None | Not barred | TS 24.611 4.9.1.4 |
| The If-Match of a PUT differs from the ETag of the version read | `precondition` | The document does not change | 412, and no PUR | RFC 4825 7.11 |
| Another write comes between the read and the PUR | The HSS refuses the PUR with 5105 | The version in the HSS has moved on by the other write | 412 for a conditional PUT; an unconditional one reads again and tries again | TS 29.328 6.1.2.1 |

## What the standard settles, and what this implementation chooses

| Item | The standard | This implementation |
| --- | --- | --- |
| What happens when the AS does not answer | the operator decides with the DefaultHandling of the iFC | SESSION_TERMINATED for the originating criteria, SESSION_CONTINUED for the terminating ones |
| `sescase` and `regstate` of P-Served-User | operator policy decides whether to add them | the S-CSCF always adds them |
| The originating services of the diverting user after a diversion | the configuration of the S-CSCF chooses between sending the request on (a) and evaluating the originating services (b) (TS 24.229 5.4.3.3 step 3) | chosen by the user's iFCs (NOTE 6 of the same step); in this setup the criterion of ORIGINATING_CDIV evaluates them |
| How the AS acts | an AS that diverts without changing To may act as a proxy (TS 24.604 4.5.2.6.0) | a B2BUA for every service |
| The length of the no reply timer | the user's NoReplyTimer, or else the operator's default (TS 24.604 4.8.1); the user chooses from 5 to 180 seconds (4.9.1.1A) | 20 seconds both in the document and as the default |
| Call waiting | done by the UE (GSMA IR.92 2.3.4); the AS passes on the Alert-Info or takes it out by the operator's setting (TS 24.615 4.5.5.2.3) | the caller is not told |
| The first 401 of Ut | the same challenges for every user, sent without reading anything about the user (TS 24.623 5.3.2.2) | as the standard says; SHA-256 first, then MD5 (RFC 7616 3.3) |

## Each service in the capture

| Service | Trigger | What the capture shows |
| --- | --- | --- |
| OIR | The caller restricts by default | An anonymous From, `Privacy: id` |
| CFU, CFB, CFNR, CFNL | A call, 486, no answer, not registered | 181, History-Info, `cause=` |
| BAIC, ACR, BAOC | A call, an anonymous call, an outgoing call | An announcement in a 183, then 603 or 433 |

The e2e script leaves every service in one capture. The display filters for each service are in the table "Wireshark display filters" of the guide.

## What this project simplifies

| Where | The main items |
| --- | --- |
| AS | No announcement on the 181. No subscription to the settings; read for each call. The barring of incoming calls while roaming (BIC-Roam) never holds. |
| XCAP | No GBA. Plain HTTP, so that the capture shows the XML. A replayed nonce count is not detected. No subscription to xcap-diff, which reports changes of the settings. |
| simservs | Some conditions and the serv-cap are missing. A country is its country code, so the countries under 1 count as one. |
| CSCFs and HSS | No privacy on History-Info entries. No public service identities, no ORIGINATING_UNREGISTERED. |

The nonce count is not checked so that the AS can run as several instances: keeping the counts would need a Store that every instance shares. A PUT always has If-Match, so a replay after the document has changed gets 412. Each item has a comment that starts with `SIMPLIFIED:` in the code, and the table of the guide gives the clause and the reason of each.

The announcements, alerting tones and conferences of the MRF chapter are asked for by this MMTel AS too. Every VoLTE call also goes through this AS.

## What the tests check

The author ran these tests and saw them pass.

- The tests of the `internal/ifc` package. They check how trigger points match.
- `TestPServedUser`, `TestTerminatingApplicationServer` and `TestDefaultHandling` in `internal/scscf/services_test.go`. They check P-Served-User, the route when a terminating AS changes the target, and the result of each DefaultHandling. `TestDefaultHandling` uses an SMS criterion, and the 486 that its test peer answers is not a general response.
- `TestINVITEWithoutAServedUser` in `internal/mmtel/relay_test.go`. An INVITE without P-Served-User gets 403.
- `TestCommunicationForwardingNoReply` in `internal/mmtel/diversion_test.go`. The test runs only UE 2's AS, and its caller takes the responses where UE 1's AS would, so the 199 that UE 2's AS sends on C2 reaches the caller. The test checks that the no reply timer starts with the first 180 and runs for the user's 5 s; when it expires, a CANCEL with Reason SIP cause 408 goes out, the caller gets 199 and 181, and the diverted INVITE has `cause=408`. The test fires the timer by hand, so it does not wait 5 s. `TestNoReplyTimerOnlyWithARule` checks that no timer runs without a rule for no answer.
- `TestCFUSetOverUt`, `TestCFBThroughTheIMS`, `TestCFNRThroughTheIMS`, `TestCFNLThroughTheIMS`, `TestBarringThroughTheIMS` and `TestHoldThroughTheIMS` in `internal/mmtel/network_test.go`. They run the whole IMS in one process and check the result of each service.
- `TestConcurrentWritersRetry` and `TestWriterBetweenReadAndWrite` in `internal/xcap/handler_test.go`. A PUT on an old version gets 412 and a PUT after a new read goes through; when another write comes between the read and the write, a conditional PUT gets 412 and an unconditional one tries again and goes through. The example of the two devices above is the first of these tests.
- `TestChallengeOrder` in `internal/xcap/digest_test.go`. The challenges come SHA-256 first, then MD5.
- `TestEvaluateOutgoingBarring` in `internal/simservs/evaluate_test.go`. With home country code 1, BOIC does not bar a call to `tel:+12025550180`.

The values in the tables are those of the tests, the `deploy/compose` configuration and the guide. The figures are diagrams of how this setup behaves, drawn from the guide. They are not captures.

## Seeing it in the guides and slides

The steps to start the setup and try the services one at a time are in "Run it" of the guide [Supplementary services with the MMTel AS](../../guide/en/mmtel.md#run-it), and the display filters in its "Wireshark display filters". Setting them from the Lab is in [Watch the IMS in the Lab](../../guide/en/lab.md#drive-the-ue-simulators). In the slides, the [supplementary services deck](../../../slides/decks/en/07-mmtel.md) shows the figures of this chapter as the steps of its scenes.

The next intermediate chapter uses the same registration and iFCs to follow a short message through the Service Centre to the other party. [Delivering SMS and reporting on it](sms.md)
