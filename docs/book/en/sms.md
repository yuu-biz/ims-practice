# Delivering SMS and reporting on it

UE 1 sends a short message not to UE 2 but to the Service Centre (SC). The S-CSCF knows nothing of SMS, but the iFCs it got from the HSS have it pass the MESSAGE to the IP-SM-GW. The IP-SM-GW hands what it carries to the SC over SGd, and the SC holds the short message. The SC asks the HSS over S6c which node serves the recipient, and has the IP-SM-GW that the HSS names deliver it. That IP-SM-GW sends a new MESSAGE to UE 2.

On this way there are three kinds of "received", and they mean different things.

- The SIP 202 and 200 only say that the node the MESSAGE was for (the IP-SM-GW or a UE) got that MESSAGE.
- An RP-ACK says that the other side took the short message on. The RP-ACK of the submit report to the sender says that the SC took it on; the RP-ACK of the delivery report from the recipient says that UE 2 got it.
- The status report tells the sender, afterwards, that the SC delivered the message to the recipient.

When UE 2 cannot take it, the SC does not drop the short message but holds it. On the report of the IP-SM-GW, the HSS writes the SC's address into UE 2's message waiting data (MWD) and keeps a flag, UNRI or MCEF, for why the delivery failed. When the IP-SM-GW reports that UE 2 is back, the HSS alerts the SC, and the SC sends the message again. When no alert comes, the retry of the SC ends the wait, and when the validity period passes, its end does.

This chapter follows that way in three questions.

1. [Who accepts the short message a UE sends, and on what conditions](#who-accepts-the-short-message-a-ue-sends-and-on-what-conditions). The iFCs, the checks of the IP-SM-GW, the decision of the SC, and the submit report.
2. [How the SC delivers to the recipient, and what is kept when it cannot](#how-the-sc-delivers-to-the-recipient-and-what-is-kept-when-it-cannot). The registration of the IP-SM-GW, the routing info query, the TFR and the delivery report, holding, alerts and retries.
3. [When and how the sender learns whether the message arrived](#when-and-how-the-sender-learns-whether-the-message-arrived). The status report and the validity period.

Before the three questions, [Three kinds of "received"](#three-kinds-of-received) shows the shape of the whole, in which one SMS becomes six MESSAGEs. Each section follows, condition by condition, which function of which node decides what, which state changes, and what the outcome is (a response, a request sent, a value stored), with the clauses of the specifications and the tests that check it. At the end come a summary of the conditions and results, and a table that separates what the standards settle from what this implementation chooses.

## The setup of this chapter

The example is the `deploy/compose` setup. UE 1 (`+1-202-555-0101`) sends "Hello UE-B, this is UE-A." to UE 2 (`+1-202-555-0102`) and asks for a status report. The SC's address is `+12025550100`, and the IP-SM-GW's number is `+12025550199`. All of them are in the range that the North American Numbering Plan keeps for fictional use.

This chapter takes the registration and the call as known. REGISTER, Path and Service-Route are in [Why a UE sends REGISTER twice](registration-two-registers.md) and [Which request follows Path and which follows Service-Route](registration-routes.md); how the I-CSCF finds a user's S-CSCF with an LIR is in [From a number to the other phone](call.md).

The editions of the specifications that this chapter cites are TS 24.341 V19.0.0 and TS 23.204 V19.1.0 (SMS over IP), TS 24.011 V20.0.0 (relay layer), TS 23.040 V20.0.0 (transfer layer), TS 23.038 V20.0.0 (character coding), TS 29.338 V19.3.0 (SGd and S6c), TS 29.328 V20.0.0 (Sh), TS 24.229 V20.1.0 and TS 29.228 V20.0.0 (iFCs).

Besides the IMS, a short message can reach a phone over NAS, through an MSC, an MME or an SMSF. This implementation covers the IMS alone. Whichever way it travels, the short message inside is made of the same two layers.

## What the IP-SM-GW and the SC each take care of

The CSCFs only relay SIP, and do not read what a short message carries. A node has to speak the language of SIP and that of the SMS network both. That node is the IP-SM-GW, the application server (AS) of SMS over IP (TS 24.341 5.3.3).

| Node | What it takes care of | Whom it talks to |
| --- | --- | --- |
| IP-SM-GW | Turns a MESSAGE of a UE into a short message for the SC, and one from the SC into a MESSAGE for the UE. Learns from the registration state whether a user can take short messages, and writes into the HSS that it serves that user. | The S-CSCF and the I-CSCF (SIP), the SC (SGd), the HSS (Sh) |
| SC | Takes short messages, holds them until they are delivered or their validity period ends, and delivers them (TS 23.040 6.1). It is the SMS-IWMSC that takes them and the SMS-GMSC that delivers them as well (TS 23.040 4.1 lets them be one node). | The IP-SM-GW (SGd), the HSS (S6c) |
| HSS | Gives the S-CSCF the iFCs. Takes the IP-SM-GW's registration, and answers the SC's question with the IP-SM-GW that serves the recipient. Keeps an SC that could not deliver in the MWD when the IP-SM-GW reports the failure, and alerts it when the user is back. | The S-CSCF (Cx), the IP-SM-GW (Sh and S6c), the SC (S6c) |

The body of a MESSAGE is made of two layers, the relay layer (RP, TS 24.011) and the transfer layer (TP, TS 23.040). RP stands for "one hand-over between two nodes of the network", TP for "the short message from the sender to the recipient".

| Layer | Message | Used for |
| --- | --- | --- |
| RP | RP-DATA | Carries a short message or a status report |
| RP | RP-ACK, RP-ERROR | The answer to an RP-DATA: taken, or refused and why (RP-Cause) |
| RP | RP-SMMA | The notice that the UE has memory again |
| TP | SMS-SUBMIT, SMS-DELIVER | What the sender gives the SC, what the SC gives the recipient |
| TP | SMS-SUBMIT-REPORT, SMS-DELIVER-REPORT | The answer inside an RP-ACK or RP-ERROR, with the reason of a refusal (TP-FCS) |
| TP | SMS-STATUS-REPORT | Tells the sender whether the message reached the recipient |

SIP only takes the place of what carries these two layers. The Content-Type of the body is `application/vnd.3gpp.sms`.

## Three kinds of "received"

The IP-SM-GW and the SC hand short messages to each other over SGd, a Diameter interface. The request that hands the sender's short message to the SC is the OFR, and its answer the OFA. The request with which the SC hands a short message on for delivery to the recipient is the TFR, and its answer the TFA.

![Between UE 1 and UE 2 there are six MESSAGEs. The 202 and 200 are the answers to each MESSAGE; the OFA and the submit report are the SC's acceptance; the delivery report and the TFA are the outcome of the delivery; the last status report says that the message reached the recipient](figures/06-sms.overview.all.svg)

The figure leaves out the CSCFs and draws only what passes between the UEs, the IP-SM-GW, the SC and the HSS. UE 1 sent one short message, but there are six independent MESSAGE requests in the figure. Each has its own Call-ID. Following just the first one would miss the delivery status that reaches UE 1 later.

| No. | Direction | Body | SIP response to it |
| --- | --- | --- | --- |
| 1 | UE 1 to IP-SM-GW | RP-DATA with SMS-SUBMIT | 202 |
| 2 | IP-SM-GW to UE 1 | Submit report: RP-ACK with SMS-SUBMIT-REPORT | 200 |
| 3 | IP-SM-GW to UE 2 | RP-DATA with SMS-DELIVER | 200 |
| 4 | UE 2 to IP-SM-GW | Delivery report: RP-ACK with SMS-DELIVER-REPORT | 202 |
| 5 | IP-SM-GW to UE 1 | Status report: RP-DATA with SMS-STATUS-REPORT | 200 |
| 6 | UE 1 to IP-SM-GW | Delivery report: RP-ACK with SMS-DELIVER-REPORT | 202 |

The SIP response of the IP-SM-GW is 202, not 200. It says that the MESSAGE was received, and that what it carries has not been delivered anywhere yet (RFC 3428 7, TS 24.341 5.3.3.4.1). The IP-SM-GW returns the 202 before it reads what the MESSAGE carries.

[internal/ipsmgw/message.go](../../../internal/ipsmgw/message.go)

```go
	if callID := req.Get("In-Reply-To"); callID != "" {
		g.deliveryReport(st, callID, log)
		return
	}
	g.respond(st, 202, nil)

	// Steps b and c: the RPDU type, and the format of the SC address.
	rp, err := sms.ParseRP(req.Body)
	if err != nil {
		g.refuseUndecodable(req, sender, err, log)
		return
	}
	switch m := rp.(type) {
	case sms.RPDataMSToNetwork:
		g.submit(req, sender, m, log)
	case sms.RPSMMA:
		g.memoryAvailable(req, sender, m, log)
```

The input is a MESSAGE from a UE. With In-Reply-To it is the delivery report for a MESSAGE that the IP-SM-GW sent earlier, and `deliveryReport` takes it. Without, the IP-SM-GW first answers 202, and only then reads the body as RP. When it cannot, `refuseUndecodable` writes an RP-ERROR, which goes back to the UE in a MESSAGE of its own. When it can, an RP-DATA goes on to `submit` as a short message for the SC, and an RP-SMMA to `memoryAvailable` as the notice about memory.

So the 202 does not even say whether the body is sound. An RP-DATA with a broken body gets the 202 too, and then a submit report that is an RP-ERROR with RP-Cause 96 (invalid mandatory information). `TestShortMessagesThatFail` in `internal/ipsmgw/network_test.go` checks this order, with the S-CSCF and the IP-SM-GW running in one process.

The same holds on the UE's side. The 200 that UE 2 returns to the third MESSAGE only says that the MESSAGE reached UE 2 (TS 24.341 5.3.2.3). Whether UE 2 could take the short message is in the RP-ACK or RP-ERROR of the fourth MESSAGE, the delivery report.

In short, the sender, UE 1, learns things in three steps.

| What UE 1 gets | Node that sends it | What it says | What it does not say yet |
| --- | --- | --- | --- |
| The 202 to the first MESSAGE | IP-SM-GW | The IP-SM-GW got the MESSAGE | Whether the SC accepted it |
| The second MESSAGE, the RP-ACK of the submit report | IP-SM-GW (carrying the SC's answer) | The SC took the short message on | Whether it reached the recipient |
| The fifth MESSAGE, the status report | SC (carried by the IP-SM-GW) | It reached the recipient (TP-ST 0x00) | ― |

UE 1 keeps the Call-ID of the MESSAGE it sent and compares it with the In-Reply-To of the submit report (TS 24.341 5.3.1.2). A status report it matches by TP-MR, TP-RA and TP-SCTS, which [Until the status report reaches the sender](#until-the-status-report-reaches-the-sender) shows.

## Who accepts the short message a UE sends, and on what conditions

The first MESSAGE of UE 1 passes the decisions of three nodes in turn: the S-CSCF, the IP-SM-GW and the SC. The S-CSCF decides by the conditions of its iFCs whether to pass the MESSAGE to the IP-SM-GW. The IP-SM-GW answers 202, then checks the RP-DATA and hands the SMS-SUBMIT to the SC. The SC checks the recipient's number with the HSS and decides whether to take the message on or refuse it. The SC's decision goes back to UE 1 as the submit report. What is settled here is whether the SC holds the short message; whether it reaches the recipient is not settled yet.

### The iFCs that bring in the IP-SM-GW

The S-CSCF decides which request goes to which AS by the iFCs that came in the User-Data of the SAA at registration (TS 29.228 B.2.2). The iFCs of this setup are in `deploy/compose/hss.yaml`, and two of them concern SMS over IP.

| Priority | Requests it matches | Where they go, and DefaultHandling |
| --- | --- | --- |
| 0 | Every REGISTER | A third-party REGISTER to the IP-SM-GW, with the user's MSISDN in ServiceInfo. SESSION_CONTINUED |
| 1 | A MESSAGE that a registered user sends, with Content-Type `application/vnd.3gpp.sms` | The IP-SM-GW. SESSION_TERMINATED |

The first MESSAGE comes from UE 1, so it matches priority 1. Its Request-URI is the SC's `tel:+12025550100`, but the S-CSCF does not send it there: it puts the IP-SM-GW at the top of Route and sends it on (TS 24.229 5.4.3.2). The delivery reports, the fourth and the sixth MESSAGE, are MESSAGEs with an SMS body that UE 2 and UE 1 send, so each matches priority 1 of the UE that sent it and reaches the IP-SM-GW.

The criterion of priority 1 is this.

[deploy/compose/hss.yaml](../../../deploy/compose/hss.yaml)

```yaml
      - priority: 1
        feature: sms
        trigger_point:
          condition_type_cnf: true
          spt:
            - {group: [0], method: MESSAGE}
            # The media type in any case (RFC 2045 5.1), with or without
            # parameters. Annex F of TS 29.228 matches the content with
            # case, and its regular expressions have no flag to fold it.
            - {group: [1], sip_header: {header: ^Content-Type$, content: '^[Aa][Pp][Pp][Ll][Ii][Cc][Aa][Tt][Ii][Oo][Nn]/[Vv][Nn][Dd]\.3[Gg][Pp][Pp]\.[Ss][Mm][Ss]([[:space:]]*;.*)?$'}}
            - {group: [2], session_case: ORIGINATING_REGISTERED}
        application_server: {server_name: sip:ipsmgw.ims.mnc001.mcc001.3gppnetwork.org:5060, default_handling: SESSION_TERMINATED}
```

The three SPTs are in three groups, and `condition_type_cnf: true` makes the criterion match only when all three hold: the method is MESSAGE, the Content-Type is the media type of SMS over IP, and the session case is that of a request that a registered user sends. A MESSAGE with another body, such as a text chat, does not go to the IP-SM-GW.

The S-CSCF evaluates the combination like this.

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

The result of each SPT is inverted by `ConditionNegated` first, so that a negated SPT holds when its condition does not, then gathered by group. In conjunctive normal form, every group needs one SPT that holds: the SPTs of one group are joined by OR, and the groups by AND (TS 29.228 B.2.3). Priority 1 has one SPT in each group, so it is the AND of three.

The second, third and fifth MESSAGE, from the IP-SM-GW to a UE, are new requests that the IP-SM-GW starts as a UA. The IP-SM-GW sends them to the entry point of the home network, the I-CSCF, which finds the user's S-CSCF with an LIR (TS 24.229 5.7.3). For the S-CSCF, each is a MESSAGE to the user, of the terminating case. No criterion of the user is for that case, so the S-CSCF calls no AS and goes on to the contacts of the user (TS 24.229 5.4.3.3 step 4). A criterion that matched a MESSAGE with an SMS body to the user would bring each of these MESSAGEs back to the IP-SM-GW that sent it (TS 23.218 5.2.3 NOTE 5). A short message for the user from another network does not come in a MESSAGE either: the SC of that network hands it to the IP-SM-GW over SGd, which is the subject of [Interconnection between networks](interconnect.md).

![The third MESSAGE, which the IP-SM-GW sends to UE 2, matches no criterion of UE 2 and goes from the S-CSCF on to the P-CSCF](figures/06-sms.ifc.deliver-on.svg)

DefaultHandling says what happens when the AS does not answer. The operator chooses it, not the specification. In this setup the criterion of the registration is SESSION_CONTINUED: the registration stays when the IP-SM-GW does not answer. The criterion of a MESSAGE that a UE sends is SESSION_TERMINATED. No other node can take a short message, so when the IP-SM-GW does not answer, the S-CSCF ends the MESSAGE there, and the UE gets a failure response. With SESSION_CONTINUED, the S-CSCF would try to send the MESSAGE to the SC's number in the Request-URI and answer 404, for a number that ENUM does not have.

`TestSMSCriteria` in `internal/ifc/ifc_test.go` checks which requests match the criterion of priority 1 and which do not, including the ways of writing Content-Type (a header name in lower case, a media type with parameters). `TestShortMessageThroughTheWholeIMS` in `internal/ue/sms_ims_test.go` runs the P-CSCF to the S-CSCF in one process, with the IP-SM-GW as the test's stand-in, and checks that UE-A's MESSAGE reaches the IP-SM-GW by UE-A's criteria and UE-B's delivery report by UE-B's. The iFC of that test is a criterion of the same shape as priority 1, written in the test.

### Until the SC takes the message on (submit report)

After its 202, the IP-SM-GW checks the RP-DATA: that RP-DA is the number of its SC, that the SMS-SUBMIT inside decodes, and that P-Asserted-Identity has a tel URI of the sender. The S-CSCF adds the tel URI as a second P-Asserted-Identity when it serves the sender (TS 24.229 5.4.3.2). The SC deals with the sender by telephone number, and the IP-SM-GW passes that number on (TS 24.341 5.3.1.2 NOTE 2).

The IP-SM-GW hands the SMS-SUBMIT to the SC in an OFR (MO-Forward-Short-Message, SGd; TS 23.204 6.3, TS 29.338 6.2.1). Before the SC takes it, it asks the HSS with an SRR (Send-Routing-Info-for-SM, S6c) whether a user has the recipient's number. TS 23.040 8.2.2 lets the SMS-IWMSC make that query as an option. There it retrieves the recipient's IMSI from the HLR (the subscriber database of 2G and 3G) to check that an SMS interworking agreement exists, and returns an error when the HLR returns one. This SC uses the query to refuse a number that the HSS does not know. For UE 2, which has an IP-SM-GW registered, the HSS does not answer the query itself but forwards it to that IP-SM-GW, which answers in its place; [Until the SC delivers it](#until-the-sc-delivers-it-delivery-report-and-tfa) shows how.

![The IP-SM-GW hands the message to the SC in an OFR; the SC checks the recipient's number with the HSS in an SRR, the HSS forwards it to UE 2's IP-SM-GW, whose SRA comes back with its address and an MT Correlation ID, so the SC takes the message on in the OFA](figures/06-sms.sc-accept.ofa.svg)

The SC's decision depends on the HSS's answer. When the HSS does not know the number (DIAMETER_ERROR_USER_UNKNOWN), the SC refuses in the OFA. It refuses as well when the recipient is barred from short messages that come in (DIAMETER_ERROR_SERVICE_BARRED), and when the HSS does not answer (`checkRecipient` in `internal/smsc/submit.go`). The HSS of this setup bars no one. On any other answer a user has the number, and the SC takes the message on, whether that user can be reached now or not: that is for the delivery to find out. The SC stamps the message with the time it took it, TP-SCTS, holds it, and returns an SMS-SUBMIT-REPORT in the OFA. From here on, the short message is the SC's.

The IP-SM-GW turns this answer into the submit report.

[internal/ipsmgw/message.go](../../../internal/ipsmgw/message.go)

```go
	// Step e: the short message goes to the SC.
	report, err := g.sc.Submit(context.Background(), originator, submit)
	var answer sms.RPMessage
	var refusal *Refusal
	switch {
	case err == nil:
		log.Info("SC accepted the short message")
		answer, err = ackWith(rp.MessageReference, report)
	case errors.As(err, &refusal):
		log.Info("SC refused the short message", "reason", refusal.Error())
		answer, err = errorWith(rp.MessageReference, refusal)
	default:
		// The SC could not be asked. TS 24.011 Table 8.4 part 1: cause 41
		// is a failure that the sender may try again soon.
		log.Warn("SC did not answer", "error", err.Error())
		answer, err = sms.RPError{Direction: sms.NetworkToMS, MessageReference: rp.MessageReference, Cause: sms.RPCauseTemporaryFailure}, nil
	}
```

`g.sc.Submit` sends the OFR and reads the OFA. On success it writes an RP-ACK with the SC's SMS-SUBMIT-REPORT. When the SC refused (`*Refusal`), it writes an RP-ERROR with the RP-Cause the SC chose and an SMS-SUBMIT-REPORT with TP-FCS. When the SC could not be asked, it answers RP-Cause 41 (temporary failure), a failure the sender may try again (TS 24.011 Table 8.4). In every case `g.answer` then sends a new MESSAGE to UE 1. That is the submit report, with the Call-ID of the first MESSAGE in In-Reply-To (TS 24.341 5.3.3.4.3).

| Recipient | The SC's decision | The submit report UE 1 gets |
| --- | --- | --- |
| A registered subscriber | Takes it on | RP-ACK, with TP-SCTS in the SMS-SUBMIT-REPORT |
| A subscriber who is not registered (`+12025550103`) | Takes it on; the delivery finds the user absent, and the SC holds it | RP-ACK |
| No subscriber has the number (`+12025550198`) | Refuses: the SRA is DIAMETER_ERROR_USER_UNKNOWN (5001) | RP-ERROR with RP-Cause 1 (unassigned number) and TP-FCS 0xC3 (invalid SME address; an SME is anything that sends or receives short messages) |

A sender who mistyped the number learns of the failure in the submit report, without waiting for a status report. `TestRefusals` in `internal/smsc/smsc_test.go` checks the answer and the TP-FCS of each case in which the SC refuses, among them the number that no user has.

The table of [Three kinds of "received"](#three-kinds-of-received) is in the order in which the IP-SM-GW sends, but each MESSAGE stands alone, with no tie to another MESSAGE or its response (RFC 3428 2), so the submit report can reach UE 1 before the 202. UE 1 keeps the Call-ID from the moment it sends, so it takes such a report all the same. The RP-ACK answers the RP-DATA, and once it has come the UE's relay layer has left its Wait for RP-ACK state (TS 24.011 6.3.1). The 202 that follows says nothing new, and a first MESSAGE that fails after the report, by a final response that is no 2xx or by no response at all, does not take back that the SC took the short message on. `SendSMS` in `internal/ue/sms.go` therefore keeps a short message that has its submit report, and drops only one that failed before any report came. `TestASubmitReportBeforeTheResponseToTheSubmission` in `internal/ue/sms_test.go` checks both reports against each way the wait for the response can end.

## How the SC delivers to the recipient, and what is kept when it cannot

To deliver a short message it has taken on, the SC has to learn which IP-SM-GW serves the recipient. The IP-SM-GW writes itself into the HSS at the user's registration. The query that the SC sends before the delivery goes from the HSS on to that IP-SM-GW, which answers it. The SC sends a TFR to that IP-SM-GW, and the IP-SM-GW sends a MESSAGE to UE 2. Whether the message got through is settled by the SIP response to that MESSAGE or by the delivery report, and goes back to the SC in the TFA. When it did not, the SC holds the short message. On the report of the IP-SM-GW, the HSS keeps the SC's address and a flag, and alerts the SC when UE 2 is back.

### Until the IP-SM-GW serves the user

When the SC asks the HSS where to deliver, the HSS can name the IP-SM-GW because the IP-SM-GW has written itself into the HSS beforehand. That happens at the user's registration (TS 24.341 5.3.3.2).

1. UE 2 registers with the feature tag `+g.3gpp.smsip` in the Contact of its REGISTER (TS 24.341 5.3.2.2). The tag says that this contact can take short messages over IP (R1).
2. Once the registration is done, the S-CSCF sends a third-party REGISTER to the IP-SM-GW by the criterion of priority 0 (TS 24.229 5.4.1.7). The user's MSISDN is in `<service-info>` of the body (R2).
3. The third-party REGISTER has no Contact of the UE, so it does not tell whether the UE set the feature tag. The IP-SM-GW therefore subscribes to the reg event of the user (TS 24.229 5.7.1.1). In the reginfo of the S-CSCF's NOTIFY, the feature tags of each contact are listed as `<unknown-param>` (R3, R4).
4. When there is an active contact with the feature tag, the IP-SM-GW reads the user's IMSI with a UDR over Sh, and writes its own number into the HSS with a PUR (R5; TS 29.328 6.1.2, 7.6.16).

R1 to R5 are the names that the guide and the slides give these steps.

Step 3 decides in this function.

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

The input is the reginfo of the NOTIFY and the public user identity of the user it subscribed to. It is true when an active contact of an active registration has `+g.3gpp.smsip`. The IP-SM-GW updates the HSS only when this result changed since the NOTIFY before: a PUR with its number when it turned true, one with an empty number when it turned false.

![The IP-SM-GW writes its number into the HSS with a PUR: Data-Reference 24, SMSRegistrationInfo, with 12025550199 in IP-SM-GW-Number](figures/06-sms.register.pur.svg)

The IMSI that the UDR reads is what the IP-SM-GW later answers the routing info query of the SC with, hidden behind an MT Correlation ID, and what the TFR of the SC leads back to. The IP-SM-GW stores the IMSI with the state of the subscription before it sends the PUR. An HSS that gets the PUR may alert a waiting SC at once, and the TFR that follows may arrive before the answer to the PUR; the IP-SM-GW finds the user all the same.

A UE that registered without the feature tag gets no PUR. The HSS has no IP-SM-GW for that user, so the SC gets no node to deliver to, and holds the short message. `TestContactWithoutTheFeatureTag` in `internal/ipsmgw/regevent_test.go` checks that a NOTIFY without the feature tag sends no PUR and one with it does. `TestRegistrationWithoutTheFeatureTag` in `internal/ipsmgw/network_test.go` checks the same with the S-CSCF and the HSS in the loop.

### Until the SC delivers it (delivery report and TFA)

The SC rewrites the SMS-SUBMIT into an SMS-DELIVER. In place of the recipient's number, TP-DA, it puts the sender's number, TP-OA, and it adds TP-SCTS. The text stays as it is. The sender asked for a status report, so the SC sets TP-SRI too.

Before the delivery, the SC sends another SRR, this time as the SMS-GMSC that delivers (TS 23.040 8.1.1): the user may have moved or gone since the message was taken. The HSS decides with this function whether a node is registered for the user.

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
func servingNode(u Subscriber) *sgd.ServingNode {
	if u.IPSMGWNumber == "" || u.IPSMGW.OriginHost == "" || u.UNRI {
		return nil
	}
	return &sgd.ServingNode{
		IPSMGWNumber: u.IPSMGWNumber,
		IPSMGWName:   u.IPSMGW.OriginHost,
		IPSMGWRealm:  u.IPSMGW.OriginRealm,
	}
}
```

The HSS names a node to deliver to (the serving node) when the IP-SM-GW wrote its number with a PUR, the HSS knows its Diameter name, and UNRI is not set. UNRI is the flag of an earlier delivery that found the user absent, which a later section covers. When it names none, the SRA is DIAMETER_ERROR_ABSENT_USER (5550), and the SC sends no TFR (TS 29.338 5.2.1.3). The HSS then puts the address of the SC that asked into the MWD and sets UNRI, so that it can alert that SC once a node is registered for the user. When the query asks in SRR-Flags for a single delivery attempt, it puts in nothing, since an alert would come too late (the same 5.2.1.3). Where an HSS of the CS and PS domains would set MNRF or MNRG, this HSS, which keeps no MSC, SGSN or MME, sets UNRI in their place. The SC takes the 5550 for a temporary failure and holds the short message (`routingFailure` in `internal/smsc/deliver.go`). A short message to subscriber 3, who is not registered, is such a case, and when subscriber 3 registers, the HSS alerts that SC ([The news that the UE is back, and the resend](#the-news-that-the-ue-is-back-and-the-resend)).

When there is a node, the HSS does not answer the SMS-GMSC itself. TS 29.338 5.3.1.1.3 has an HSS that has an IP-SM-GW registered for the user act as a Diameter proxy and forward the query to that IP-SM-GW, and TS 23.204 6.4 step 3a has the same. A query that came from an IP-SM-GW is not forwarded (6.4 NOTE 1). `TestSendRoutingInfoOfTheIPSMGWIsNotForwarded` in `internal/hss/s6c_test.go` checks that the HSS answers the query of the IP-SM-GW itself, with the IMSI and the serving node.

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
func (h *HSS) routeToServingNode(ctx context.Context, request *diam.Message, r sgd.SendRoutingInfoForSMRequest, u Subscriber, log *slog.Logger) *diam.Message {
	node := servingNode(u)
	// Who sent the query is the peer it came from, by the Origin-Host of
	// its CER (RFC 6733 6.7.1), not the Origin-Host the query writes: an
	// SMS-GMSC that wrote the name of the IP-SM-GW there would get the
	// IMSI, which the MT Correlation ID keeps from it (TS 23.040 3.2.7a).
	// A query handed to the HSS on no connection of its node has no such
	// peer, and its Origin-Host stands in for it.
	if !h.fromIPSMGW(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), u) {
		return h.forwardToIPSMGW(ctx, request, r.OriginHost, u, log)
	}
```

`fromIPSMGW` takes the peer that the query came from, not the Origin-Host that the query writes, for an IP-SM-GW when it is the IP-SM-GW of the registration or another of its instances: a peer of its realm that announced both Sh and S6c in its CER, which of the nodes that connect to an HSS only an IP-SM-GW does. `forwardToIPSMGW` writes the IP-SM-GW in Destination-Host, appends a Route-Record of the peer the query came from, keeps the Origin-Host and the End-to-End Identifier of the SMS-GMSC, and restores the Hop-by-Hop Identifier of the query in the answer it passes back (RFC 6733 6.1.9, 6.2.2). A query that has passed this HSS already is a loop and gets DIAMETER_LOOP_DETECTED (6.1.3). The HSS reaches the IP-SM-GW over the connection that the IP-SM-GW opened to it. When the IP-SM-GW of the registration is not connected to this instance of the HSS, or answers DIAMETER_TOO_BUSY, the HSS forwards the query to another IP-SM-GW of the same realm that is connected: the HSS chooses the destination of a query it forwards, and the instances of the IP-SM-GW share the state of their users. When every one it forwards the query to answers DIAMETER_TOO_BUSY, the HSS passes the last DIAMETER_TOO_BUSY back to the SC as it is. The HSS answers DIAMETER_UNABLE_TO_DELIVER when no IP-SM-GW of the realm is connected, and when the one it forwarded the query to does not answer. When an instance that was handed the query does not answer, the HSS tries no other. `TestSendRoutingInfoIsForwardedToTheRegisteredIPSMGW`, `TestSendRoutingInfoGoesToAnotherInstanceOfTheIPSMGW`, `TestSendRoutingInfoLeavesAnIPSMGWThatIsTooBusy`, `TestSendRoutingInfoWithNoIPSMGWConnected`, `TestSendRoutingInfoThatLoops` and `TestSendRoutingInfoThatNamesTheIPSMGWFromAnotherPeerIsForwarded` in `internal/hss/s6c_test.go` check each of these.

The IP-SM-GW answers in place of the HSS. Whether it asks the HSS first is where the standards part: TS 23.204 6.4 step 3b and TS 29.338 5.2.1.4 have it always send an SRR of its own, while TS 24.341 5.3.3.3, the procedure of the IP-SM-GW itself, has it answer at once when it knows a public user identity of the number, and ask the HSS only when it knows none. This IP-SM-GW follows TS 24.341 5.3.3.3. It read the IMSI over Sh at the registration, and it reaches no other domain. An SRR of its own would gain it nothing: this HSS, which keeps no MSC, SGSN or MME, answers for a registered user only with this IP-SM-GW itself as the serving node (`routeToServingNode` in `internal/hss/s6c.go`).

[internal/ipsmgw/routing.go](../../../internal/ipsmgw/routing.go)

```go
	sub, ok, err := g.store.RegSubscriptionOfMSISDN(ctx, r.MSISDN)
	switch {
	case err != nil:
		log.Warn("the user of the routing info query was not read: the store failed", "error", err.Error())
		return "", diameter.Base(diameter.DiameterUnableToComply)
	case ok && sub.IMSI != "":
		return sub.IMSI, diameter.Base(diameter.DiameterSuccess)
	}
```

A user that the IP-SM-GW does not know gets the query of its own, and an error of the HSS goes back to the SC as it is. For the user it knows, the IP-SM-GW gives the SC its own address and, in User-Name, an MT Correlation ID in place of the IMSI (TS 23.204 6.4 step 3c, TS 29.338 Table 5.2.1.1-2).

[internal/ipsmgw/routing.go](../../../internal/ipsmgw/routing.go)

```go
func mtCorrelationID(imsi string) (string, error) {
	if len(imsi) < 6 || !sgd.ValidE164(imsi) {
		return "", fmt.Errorf("ipsmgw: %q is not an IMSI", imsi)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%09d", imsi[:6], n.Int64()), nil
}
```

TS 23.040 3.2.7a builds the ID from the MCC and the MNC of the recipient's home network in six digits, with the first digit of the MSIN after an MNC of two digits, and a Sender ID of nine digits. It asks that the Sender ID be unique while it lives, and be a number drawn at random rather than in sequence. This IP-SM-GW draws the nine digits with a cryptographic random number generator. Either way the six digits are the first six of the IMSI. The IP-SM-GW keeps the ID with the IMSI in the store that its instances share, for five minutes, and writes it only where no live ID of the same digits is, so that one ID names one user while it lives. The SC never learns the IMSI of the recipient. `TestARoutingInfoQueryIsAnsweredWithAnMTCorrelationID` and `TestARoutingInfoQueryForAUserTheIPSMGWDoesNotKnow` in `internal/ipsmgw/routing_test.go` check both cases.

The SRA gives the name of the IP-SM-GW and the MT Correlation ID. The SC sends a TFR (MT-Forward-Short-Message, SGd) with that IP-SM-GW in Destination-Host. A TFR always names the node it is for (TS 29.338 6.3.1.2), and it names the recipient by what the SRA gave in User-Name, here the MT Correlation ID (TS 23.204 6.4 step 4).

![The SC asks the HSS with the SRR of the delivery, the HSS forwards it to the IP-SM-GW, which gives an MT Correlation ID, and the SC sends the TFR with that ID to the IP-SM-GW that the SRA named](figures/06-sms.sc-deliver.tfr.svg)

The IP-SM-GW turns the MT Correlation ID back into the IMSI in its store (`recipientOfUserName` in `internal/ipsmgw/routing.go`), finds UE 2 by the IMSI it read with the UDR at registration, and sends the third MESSAGE to UE 2's tel URI. The MESSAGE carries `Accept-Contact: *;+g.3gpp.smsip;require;explicit`. UE 2's S-CSCF matches it against the parameters of the contacts that UE 2 registered (RFC 3841 7.2.4), and for a UE that did not register the feature tag it sends nothing and answers 480. The same MESSAGE carries `Request-Disposition: no-fork` as well, which asks that it go to one contact only, even when the user has several (TS 24.341 5.3.3.4.2, RFC 3841 9.1). This S-CSCF keeps one contact for each private user identity, so without the directive the MESSAGE would reach the same contact. `TestShortMessageToAUEWithoutSMSOverIP` in `internal/ue/sms_ims_test.go` checks that a MESSAGE to a UE that registered only MMTel gets a 480, and that the UE gets nothing.

UE 2 answers 200, then sends the fourth MESSAGE, the delivery report. The IP-SM-GW finds the delivery by the Call-ID in In-Reply-To and answers 202. Only now does the answer to the TFR, the TFA, go back to the SC. After it, the IP-SM-GW reports the delivery to the HSS, as [When the recipient cannot take it](#when-the-recipient-cannot-take-it) and [Retries when no news comes, and clearing the flag](#retries-when-no-news-comes-and-clearing-the-flag) show.

![The IP-SM-GW finds the delivery by the delivery report and ends it, and returns the TFA (2001) to the TFR it held to the SC](figures/06-sms.delivery-report.tfa.svg)

The TFA carries the outcome of the delivery, so the IP-SM-GW holds the TFR unanswered until the delivery report comes. It waits up to 64 seconds for the delivery report. That wait is the time the network side waits for the RP-ACK, which here is twice Timer F (32 seconds): the MESSAGE with the RP-DATA and the MESSAGE with the report may each take that long. The answer to the TFR takes up to 66 seconds: the 64 seconds, up to 1 second until the sweep, which runs every second, ends the delivery, and 1 second for the store operations of that round (`outcomeWait` in [internal/ipsmgw/sgd.go](../../../internal/ipsmgw/sgd.go)). A delivery whose wait runs out reaches the SC as one whose outcome could not be confirmed. The state of a delivery in progress is in a store that the instances share, so that any instance of the IP-SM-GW that gets the delivery report can end the delivery (`TestDeliveryReportThroughAnotherIPSMGW` in `internal/ipsmgw/network_test.go`).

The outcome of the delivery comes from the SIP response to the MESSAGE or from the RP of the delivery report. How a failure response of the MESSAGE maps is in TS 29.311 6.1.4.4.1, and the IP-SM-GW keeps that table.

[internal/ipsmgw/servicecentre.go](../../../internal/ipsmgw/servicecentre.go)

```go
var failedMessageOutcomes = map[int]Outcome{
	401: IllegalSubscriber,
	404: UnidentifiedSubscriber,
	407: IllegalSubscriber,
	480: AbsentSubscriber,
	486: SubscriberBusy,
	600: SubscriberBusy,
	603: SubscriberBusy,
	604: UnidentifiedSubscriber,
}
```

A response that is not in the table, such as 408 or 500, is a system failure. When the MESSAGE got a 200 and the delivery report came, its RP decides: an RP-ACK is delivered, an RP-ERROR with RP-Cause 22 (memory capacity exceeded) is a full memory, any other RP-ERROR is an error of the phone.

| Outcome | The TFA of the IP-SM-GW | What the SC keeps |
| --- | --- | --- |
| The delivery report is an RP-ACK | DIAMETER_SUCCESS (2001) | Delivered. Off the queue, and a status report if asked for |
| The MESSAGE got 480 | DIAMETER_ERROR_ABSENT_USER (5550) | The recipient is absent. Holds it, and reports to the HSS |
| The delivery report is an RP-ERROR with RP-Cause 22 | DIAMETER_ERROR_SM_DELIVERY_FAILURE (5555) with MEMORY_CAPACITY_EXCEEDED | No memory. Holds it, and reports to the HSS |

`TestMTForwardShortMessageFailures` in `internal/ipsmgw/sgd_test.go` checks the result of the TFA for each combination of the response to the MESSAGE and the delivery report.

### When the recipient cannot take it

A registered UE cannot always take a short message. The UE simulator of this implementation can be put in two such states through its control API: one in which it takes no short message, and one with no memory left. In both the SC does not drop the short message but holds it, but the HSS keeps a different flag (TS 23.040 3.2.6). In the labels of the figures that follow, A1 to A9, B1 to B8 and D1 to D3 are the names of the steps in the guide and the slides: A for a UE that takes none, B for a full memory, D for a lost notice of free memory.

| State | UE 2 answers | TFA | `SM-Delivery-Cause` of the IP-SM-GW's RDR | Flag in the HSS |
| --- | --- | --- | --- | --- |
| Takes none | 480 (Temporarily Unavailable) to the MESSAGE | DIAMETER_ERROR_ABSENT_USER (5550) | ABSENT_USER | UNRI |
| No memory left | 200 to the MESSAGE, then an RP-ERROR with RP-Cause 22 | DIAMETER_ERROR_SM_DELIVERY_FAILURE (5555) with MEMORY_CAPACITY_EXCEEDED | UE_MEMORY_CAPACITY_EXCEEDED | MCEF |

A 480 means "it reached the other side, which cannot take the request in its present state". The IP-SM-GW reports it to the SC as an absent subscriber (TS 24.341 5.3.3.4.2, TS 29.311 6.1.4.4.1, TS 29.338 7.3.3), and raises its own UNRI (UE-Not-Reachable-for-IP) too. MCEF, which the HSS raises when no memory is left, is the MobileStationMemoryCapacityExceededFlag: the mark that a delivery failed because the memory of the UE was full (TS 23.040 3.2.6). The IP-SM-GW is the only node that knows that the delivery in the IMS failed, so it is also the node that tells when the UE is back.

The SC treats both failures as ones that may pass, and keeps holding the short message. Who tells the HSS is the IP-SM-GW: once the TFA is on its way, it reports how the delivery ended with a Report-SM-Delivery-Status (RDR, S6c; TS 23.204 6.5a step 17, TS 29.338 5.2.3). This table decides the `SM-Delivery-Cause` of the report.

[internal/ipsmgw/sgd.go](../../../internal/ipsmgw/sgd.go)

```go
var reportedCauses = map[Outcome]sgd.SMDeliveryCause{
	Delivered:              sgd.SMDeliveryCauseSuccessfulTransfer,
	AbsentSubscriber:       sgd.SMDeliveryCauseAbsentUser,
	UnidentifiedSubscriber: sgd.SMDeliveryCauseAbsentUser,
	MemoryCapacityExceeded: sgd.SMDeliveryCauseUEMemoryCapacityExceeded,
}
```

TS 29.338 has three causes, a full memory, an absent user and a short message that got through (5.3.3.19). A user that the IMS does not know, a 404 or 604, is reported as absent too: TS 23.040 lists an unidentified subscriber among the reasons of an absent subscriber (Table 1 in 3.3.2), and TS 29.338 5.2.3.3 has the IP-SM-GW report it. A busy UE, a protocol error and a system failure are not reported; the short message waits for the retry of the SC alone. The IP-SM-GW does not ask the HSS (the section before), so it does not know whether the HSS holds the SC's address already, and reports every such outcome. This function does it.

[internal/ipsmgw/sgd.go](../../../internal/ipsmgw/sgd.go)

```go
func (g *IPSMGW) afterDelivery(ctx context.Context, message *diam.Message, sub RegSubscription, scAddress string, outcome Outcome, log *slog.Logger) {
	cause, ok := reportedCauses[outcome]
	if !ok {
		return
	}
	if cause == sgd.SMDeliveryCauseAbsentUser {
		g.setNotReachable(ctx, sub, log)
	}
	g.afterAnswer(message, func() { g.reportDeliveryOf(context.Background(), sub, scAddress, cause, log) })
}
```

For an absent user the IP-SM-GW raises its own UNRI first, before the TFA. The report waits until the TFA has been written (`afterAnswer`), so the capture shows the TFA and then the RDR.

The registration of UE 2 may also end after the IP-SM-GW answered the routing info query and before the TFR arrives. The MT Correlation ID of the TFR was given out for a user the IP-SM-GW knew, and the store keeps the MSISDN of the query with it. The IP-SM-GW therefore answers DIAMETER_ERROR_ABSENT_USER, as a serving node does for an IMSI it knows and a UE it cannot reach (TS 29.338 6.2.2.2), and reports the absent user by that MSISDN. Without the report, the HSS, which ignores the SC's, would keep no SC to alert. An IMSI that the IP-SM-GW never gave an ID for still gets DIAMETER_ERROR_USER_UNKNOWN. `TestAnMTCorrelationIDOfAUserWhoDeregisteredSince` in `internal/ipsmgw/routing_test.go` checks both.

UE 2 may also come back between the TFA and the answer to the report. Its request takes the UNRI of the IP-SM-GW and sends a Ready-For-SM, which finds no SC in the MWD yet, and the report that comes after it sets UNRI in the HSS. Once the report is answered, the IP-SM-GW looks at its own UNRI (`reachableMeanwhile` in `internal/ipsmgw/sgd.go`). When it is gone, the IP-SM-GW sends the HSS a Ready-For-SM with UE_PRESENT again, which clears UNRI and alerts the SC (TS 23.204 6.5b step 2). `TestTheUEComesBackWhileItsAbsenceIsReported` in `internal/ipsmgw/sgd_test.go` takes the flag while the report is on its way and checks that notification, and that none goes out when the flag stays.

The SC reports the same failure with an RDR of its own, as an SMS-GMSC does (TS 29.338 5.2.3.2). For a delivery through an IP-SM-GW, the HSS takes the report of the IP-SM-GW instead of the one of the SMS-GMSC, and ignores what the SMS-GMSC says (TS 23.204 6.5 step 8, 6.5a step 19, 5.3.2). Such a report carries IP-SM-GW-SM-Delivery-Outcome. It still answers that report: success for a user it knows, DIAMETER_ERROR_USER_UNKNOWN for one it does not (TS 29.338 5.2.3.4). A report of the SMS-GMSC about a delivery through an MME or an SMSF alone has no IP-SM-GW that reports in its place, and the HSS acts on it, although no such delivery happens in this setup. Which node a report came from, the HSS tells by the peer that sent it, not by the Origin-Host that the report writes. That holds while the IP-SM-GW is connected to its HSS directly, as in this network: a Diameter agent in between would be the peer.

[internal/hss/s6c.go](../../../internal/hss/s6c.go)

```go
	if r.SMDeliveryOutcome.IPSMGWSMDeliveryOutcome != nil &&
		!h.fromIPSMGWOfRealm(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), r.OriginRealm, u) {
		log.Info("delivery status report of an SMS-GMSC: the HSS ignores what it says, since the IP-SM-GW reports itself")
		return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterSuccess)}
	}
```

![After the TFA of the absent user, the IP-SM-GW's RDR with ABSENT_USER has the HSS put the SC in the MWD; the SC's RDR of the same failure gets an RDA and changes nothing](figures/06-sms.absent.ignored.svg)

`fromIPSMGWOfRealm` takes the report of the IP-SM-GW that the user is registered with, and of any other IP-SM-GW of the realm that is connected to this HSS: an IP-SM-GW may report about a user whose registration with it has gone, such as a UE registered without SMS over IP. The HSS records the report of the IP-SM-GW with this function.

[internal/hss/store.go](../../../internal/hss/store.go)

```go
func (s *Subscriber) addMessageWaiting(scAddress string, cause DeliveryFailure) bool {
	switch cause {
	case MemoryCapacityExceeded:
		s.MCEF, s.UNRI = true, false
	default:
		s.UNRI = true
	}
	if slices.Contains(s.MessageWaitingData, scAddress) {
		return true
	}
	if len(s.MessageWaitingData) >= maxMessageWaitingData {
		return false
	}
	s.MessageWaitingData = append(s.MessageWaitingData, scAddress)
	return true
}
```

It puts the SC's address in the MWD and sets the flag that the reason asks for. An absent user sets UNRI. A full memory sets MCEF and clears UNRI: the message reached the UE, which only had no room for it. When the MWD is full, the SC's address does not go in, and the SC has only its own retries left.

![After the IP-SM-GW's report of the absent user, the HSS holds UNRI and the SC's address in the MWD, and names no serving node in an SRA](figures/06-sms.absent.hold.svg)

The difference between the flags shows in the next answers to an SRR. While UNRI is set, `servingNode` of the section before names no node, so that the SC is not sent to an IP-SM-GW where it would only fail again. With MCEF, UNRI is clear, so a node is there, and the HSS forwards the query to the IP-SM-GW. That answer carries no MWD-Status, so the SC does not learn that MCEF is set.

`TestReportSMDeliveryStatusKeepsTheSCAddress` in `internal/hss/s6c_test.go` checks that an RDR of the IP-SM-GW for an absent user leaves the SC's address and UNRI, and one for a full memory MCEF, with UNRI cleared. `TestReportSMDeliveryStatusOfTheSMSGMSCChangesNothing` in the same file checks that the RDRs of the SC get 2001 and change nothing, also one that writes the IP-SM-GW's name in Origin-Host, and `TestReportSMDeliveryStatusOfTheSMSGMSCForAnotherNodeIsKept` that one about an MME or an SMSF still counts. `TestMTForwardShortMessageFailures` in `internal/ipsmgw/sgd_test.go` checks, for each answer of the UE or its network, the result of the TFA, the UNRI of the IP-SM-GW and the cause of its report. `TestDeliveryFailures` in `internal/smsc/smsc_test.go` checks, for each result of the TFA, whether the SC holds the short message and tries again, or drops it and sends a status report. `TestSendRoutingInfoLeavesOutANodeMarkedNotReachable`, also in `internal/hss/s6c_test.go`, checks that the SRR after a report of an absent user gets 5550, and that the node comes back once the user registers again.

### The news that the UE is back, and the resend

The SC sends a held short message again as soon as the HSS alerts it (Alert-Service-Centre, ALR, S6c; TS 29.338 5.2.2, TS 23.040 3.2.6). What makes the HSS alert is the news from the IP-SM-GW that the user can take short messages again.

The IP-SM-GW knows that the UE is back as soon as anything from UE 2 reaches it, whatever it is: a short message of UE 2's own, or the third-party REGISTER of a re-registration (TS 23.204 6.5b). If its own UNRI is set, the IP-SM-GW clears it and tells the HSS. For a user that the IP-SM-GW had not written into the HSS yet, such as subscriber 3 who was not registered, the PUR of the registration is itself the news, and the HSS alerts the waiting SC (TS 23.040 3.2.6; `TestRegistrationAlertsTheServiceCentre` in `internal/hss/s6c_test.go`). For the memory, UE 2 says in an RP-SMMA that it has room again (TS 24.011 7.3.2, TS 23.204 6.6).

A real network carries this news in the READY_FOR_SM of MAP. Neither S6c nor Sh has a command for it, and this project does not speak MAP, so the IP-SM-GW sends a command of this project's own over S6c, Ready-For-SM (command code 16777214, a value that RFC 6733 keeps for experiments). `Alert-Reason` gives the reason, UE_PRESENT or UE_MEMORY_AVAILABLE. The HSS decides with this function which flags to clear and whether to alert the SC.

[internal/hss/store.go](../../../internal/hss/store.go)

```go
func (s *Subscriber) readyForShortMessages(reason sgd.AlertReason) bool {
	switch reason {
	case sgd.AlertReasonUEPresent:
		// Item 2c: the UE is reachable over IP again, so UNRI goes. While
		// MCEF is set the service centres wait for free memory instead.
		s.UNRI = false
		return len(s.MessageWaitingData) > 0 && !s.MCEF
	case sgd.AlertReasonUEMemoryAvailable:
		// Item 2f alerts the service centres when the UE has memory
		// again, and clears UNRI, since a UE that says so is reachable.
		// MCEF goes too: TS 23.040 3.2.8 Case 1 has the HLR clear it on
		// the MS Memory Capacity Available message, together with UNRI
		// for a UE reachable via the IP-SM-GW.
		s.MCEF, s.UNRI = false, false
		return len(s.MessageWaitingData) > 0
	}
	return false
}
```

UE_PRESENT clears UNRI, but while MCEF is set it alerts no one: that the UE is there does not help an SC that waits for free memory. UE_MEMORY_AVAILABLE clears MCEF and UNRI both. In either case, when an SC is left in the MWD, the HSS sends it an ALR. `TestReadyForShortMessages` in `internal/hss/s6c_test.go` checks this outcome for each combination of flags and MWD.

![The IP-SM-GW sends the HSS a Ready-For-SM with Alert-Reason UE_PRESENT; the HSS answers and alerts the SC with an ALR](figures/06-sms.alert.alert.svg)

The alerted SC puts the queue of that number up for delivery at once, without waiting for its retry. The SRR now goes on to the IP-SM-GW, and the delivery goes as in [Until the SC delivers it](#until-the-sc-delivers-it-delivery-report-and-tfa).

The notice about memory has one more condition. The IP-SM-GW answers the MESSAGE that carried the RP-SMMA with 202 at once, but sends the RP-ACK to the RP-SMMA, in a MESSAGE of its own, only after the HSS has answered the Ready-For-SM with success (`memoryAvailable` in `internal/ipsmgw/message.go`). That way it never tells the UE that a notice got through when it did not. When the HSS does not answer, it returns an RP-ERROR with RP-Cause 38 (network out of order), and the UE keeps the notice as one it still owes (TS 23.040 11.2). `TestMemoryAvailableThatTheHSSRefuses` in `internal/ipsmgw/ipsmgw_test.go` checks the RP-Cause of the RP-ERROR for each answer of the HSS.

![After the HSS has answered the Ready-For-SM, the IP-SM-GW sends UE 2 a MESSAGE with the RP-ACK to the RP-SMMA](figures/06-sms.memory-back.ack.svg)

Three tests in `internal/ipsmgw/chain_test.go` check this flow with the IP-SM-GW, the SC and the HSS joined by real Diameter connections. `TestAbsentUserIsAlertedThroughTheServiceCentre` does it with a MESSAGE of the UE's own after the 480, `TestAbsentUserWhoRegistersAgainIsAlertedThroughTheServiceCentre` with a re-registration alone, and `TestMemoryFullIsAlertedThroughTheServiceCentre` with an RP-SMMA; each checks that the MWD and the flags in the HSS end up clear and that the held short message reaches the UE.

### Retries when no news comes, and clearing the flag

Besides the alerts, the SC retries on its own. The interval of the retries is the operator's choice (TS 23.040 3.2.7 NOTE 5), and in this setup it is one hour, from `retry_delays` in `deploy/compose/sc.yaml`. What delivers a held short message is normally the alert; the retry is there for an alert that never comes.

A retry matters, for example, when the RP-SMMA is lost on the way. UE 2 has memory again, but MCEF stays set in the HSS. While MCEF is set, a re-registration of UE 2 sends no alert. At the retry, the HSS forwards the SRR to the IP-SM-GW, whose answer carries no MWD-Status, and the delivery succeeds. What tells the HSS is the report of the IP-SM-GW.

After each TFR whose short message got through, `afterDelivery` (in [When the recipient cannot take it](#when-the-recipient-cannot-take-it)) sends the HSS an RDR whose IP-SM-GW-SM-Delivery-Outcome has `SM-Delivery-Cause` SUCCESSFUL_TRANSFER, once the TFA is on its way (TS 23.204 6.5 step 7; the HSS takes the reports of the IP-SM-GW, 5.3.2). It does not know whether the HSS holds a flag for the user, so it reports every delivery that got through. The HSS clears UNRI and MCEF and takes the SC's address out of the MWD. When other SCs are left in the MWD, it alerts them with an ALR (TS 23.040 3.2.6 items 2g and 2h; `shortMessageDelivered` in `internal/hss/store.go`). Without this report MCEF would stay set, and when UE 2 later became unreachable and came back, no one would be alerted. `TestARetryAfterAFullMemoryClearsTheFlag` in `internal/ipsmgw/chain_test.go` sets the retry to one second and checks that this report leaves MCEF and the MWD clear.

The SC can report a delivery too, when the MWD-Status of an SRA shows a flag (TS 23.040 10.1 operation 3; `reportDelivered` in `internal/smsc/deliver.go`). In this network the SRA that names a node comes from the IP-SM-GW, which does not ask the HSS, so the SC never sees such an MWD-Status, and the HSS would ignore its report anyway, as it ignores the SC's report of a delivery that failed.

![After the delivery at the retry, the IP-SM-GW reports it in an RDR with SUCCESSFUL_TRANSFER; the HSS clears MCEF and takes the SC's address out of the MWD](figures/06-sms.retry.clear.svg)

## When and how the sender learns whether the message arrived

When the sender asked for a status report with TP-SRR in the SMS-SUBMIT, the SC writes an SMS-STATUS-REPORT once the fate of the short message is settled: when it reached the recipient, when the SC decides that sending it again would not get it through, and when its validity period ends. The status report reaches the sender the way any short message does, and the sender matches it with a short message it sent. When the sender did not ask, the submit report is the last it learns.

### Until the status report reaches the sender

When the TFA comes back with 2001, the SC takes the short message off the queue. If the sender asked for it with TP-SRR in the SMS-SUBMIT, the SC writes an SMS-STATUS-REPORT and puts it in the queue of the sender's number. From there on it is like any short message: the SC sends an SRR about the sender, a TFR to the IP-SM-GW that serves UE 1, and the IP-SM-GW delivers it to UE 1 in the fifth MESSAGE (TS 24.341 5.3.3.4.4).

![The IP-SM-GW sends the status report to UE 1's tel URI, and the I-CSCF finds UE 1's S-CSCF with an LIR so that it reaches UE 1; TP-ST is 0x00](figures/06-sms.status-report.send.svg)

The status report carries the TP-MR of the SMS-SUBMIT, the recipient's number in TP-RA, and the time the SC took the message in TP-SCTS. TP-ST 0x00 says that the recipient got it (TS 23.040 9.2.3.15). UE 1 decides with this function which short message a report is for.

[internal/ue/sms.go](../../../internal/ue/sms.go)

```go
func statusReportIsFor(s SentSMS, r sms.StatusReport) bool {
	if !s.StatusReportRequested || s.MessageReference != r.MessageReference {
		return false
	}
	if r.RecipientAddress.TypeOfNumber != sms.TONInternational || r.RecipientAddress.String() != s.To {
		return false
	}
	return s.ServiceCentreTimeStamp == nil || s.ServiceCentreTimeStamp.Equal(r.ServiceCentreTimeStamp)
}
```

TP-MR has 8 bits and wraps, so by TP-MR alone an old report that comes late could pass for the outcome of a newer short message. The UE therefore compares TP-RA as well, and TP-SCTS once the submit report has given it. It records the report when exactly one short message matches all three. UE 1 then says in the sixth MESSAGE, a delivery report, that it got the status report (TS 24.341 5.3.1.3).

`TestStatusReport` in `internal/smsc/smsc_test.go` checks that the SC puts the TP-MR and TP-DA of the SMS-SUBMIT and the time it took it into the status report. `TestShortMessageThroughTheIMS` in `internal/ipsmgw/network_test.go` checks the six MESSAGEs, from the registration to the status report, through an S-CSCF with the iFCs of `deploy/compose`.

When the SC decides that sending a message again would not get it through, a status report still comes, if the sender asked for one. The SC drops the short message from the queue and writes a status report with TP-ST `Not obtainable` (0x43). 0x43 is a value of a failure that is not tried again (TS 23.040 9.2.3.15). In `TestDeliveryFailures` in `internal/smsc/smsc_test.go`, a TFA of DIAMETER_ERROR_ILLEGAL_USER or DIAMETER_ERROR_ILLEGAL_EQUIPMENT is such a failure, and this status report goes to the sender. With the other results, the SC holds the short message and tries again.

### When the validity period ends

The SC is responsible for a short message until its validity period ends (TS 23.040 6.1). When the SMS-SUBMIT asks for no validity period in TP-VP, the SC holds it for its default of 72 hours. The UE of this implementation asks for none, so every short message gets 72 hours.

Each time the SC takes a queue up for delivery, it looks at the periods first.

[internal/smsc/deliver.go](../../../internal/smsc/deliver.go)

```go
	for _, m := range queue {
		if now.Before(m.Expires) {
			live = append(live, m)
			continue
		}
		if err := c.store.Remove(ctx, l, m.ID); err != nil {
			log.Warn("cannot discard a message", "message_id", m.ID, "error", err.Error())
			return false
		}
		// TS 23.040 6.1: the SC is responsible for the message only
		// until its validity period ends.
		log.Info("short message discarded: its validity period ended", "message_id", m.ID, "expires", m.Expires)
		c.reportStatus(ctx, m, statusValidityPeriodExpired, now)
	}
```

A short message whose period has ended leaves the queue, and if the sender asked for one, the SC writes a status report. Its TP-ST is `SM Validity Period Expired` (0x46), a failure that is not tried again (TS 23.040 9.2.3.15). `TestValidityPeriodExpires` in `internal/smsc/smsc_test.go` gives a short message a validity period of five minutes and a recipient that it never reaches, and checks that the status report goes out exactly at the end of the period and that nothing is sent after it.

So the sender of a short message to subscriber 3, who is not registered, gets nothing for a while after the RP-ACK of the submit report. The status report comes when subscriber 3 registers and the message is delivered, or when 72 hours have passed.

## Conditions and results

| Condition | Decision | State | Result |
| --- | --- | --- | --- |
| A registered UE sends a MESSAGE with Content-Type `application/vnd.3gpp.sms` | `TriggerPoint.matches` of the S-CSCF matches priority 1 | None | Sent with the IP-SM-GW at the top of Route |
| The IP-SM-GW sends a MESSAGE to a UE | No criterion matches a terminating MESSAGE | None | No AS; on to the contacts of the user |
| The IP-SM-GW does not answer a MESSAGE that a UE sends | The DefaultHandling of priority 1 (SESSION_TERMINATED) | None | The S-CSCF ends the MESSAGE, and the UE gets a failure response |
| A MESSAGE without In-Reply-To reaches the IP-SM-GW | `message` of the IP-SM-GW | None | 202, before the body is read |
| The body does not read as RP | `refuseUndecodable` | None | After the 202, an RP-ERROR with RP-Cause 96 in a MESSAGE of its own |
| The IP-SM-GW cannot ask the SC | `submit` of the IP-SM-GW | None | A submit report that is an RP-ERROR with RP-Cause 41 |
| No user has the recipient's number | `checkRecipient` of the SC reads DIAMETER_ERROR_USER_UNKNOWN in the SRA | The SC does not hold it | Refused in the OFA; the submit report is an RP-ERROR with RP-Cause 1 and TP-FCS 0xC3 |
| A user has the recipient's number | `checkRecipient` | The SC queues it with TP-SCTS | An SMS-SUBMIT-REPORT in the OFA; the submit report is an RP-ACK |
| An active contact of the UE has `+g.3gpp.smsip` | `takesShortMessages` of the IP-SM-GW is true | The IP-SM-GW stores the IMSI, and writes its number into the HSS with a PUR | If an SC waits, the HSS alerts it |
| The contact has no feature tag | `takesShortMessages` is false | The HSS has no IP-SM-GW for the user | The SC's query gets no node to deliver to |
| An SRR of the SMS-GMSC, for a user with a serving node | `servingNode` and `routeToServingNode` of the HSS | None | The query goes on to the IP-SM-GW, which answers with its address and an MT Correlation ID |
| The IP-SM-GW of the registration is not connected, or answers DIAMETER_TOO_BUSY | `forwardToIPSMGW` of the HSS | None | The query goes to another IP-SM-GW of the realm. When all answer DIAMETER_TOO_BUSY, the last of those answers goes back; when none is connected, or the one forwarded to does not answer, DIAMETER_UNABLE_TO_DELIVER |
| An SRR of the SMS-GMSC, for a user without a serving node (no PUR, or UNRI set) | `servingNode` names no node | The HSS puts the SC's address into the MWD and sets UNRI | The SRA is 5550; the SC sends no TFR and holds the message |
| The MESSAGE to UE 2 gets a 480 | `failedMessageOutcomes` of the IP-SM-GW | UNRI of the IP-SM-GW; with the RDR of ABSENT_USER, the MWD and UNRI of the HSS | The TFA is 5550; the SC holds the message |
| The delivery report is an RP-ERROR with RP-Cause 22 | The IP-SM-GW reads the RP of the delivery report | With the RDR of UE_MEMORY_CAPACITY_EXCEEDED, the MWD and MCEF of the HSS; UNRI cleared | The TFA is 5555 with MEMORY_CAPACITY_EXCEEDED; the SC holds the message |
| The delivery report is an RP-ACK | As above | With the RDR of SUCCESSFUL_TRANSFER, the HSS clears UNRI and MCEF and takes the SC out of the MWD; other SCs left there get an ALR | The TFA is 2001; the SC takes the message off the queue |
| The SMS-GMSC sends an RDR about a delivery through an IP-SM-GW | `fromIPSMGWOfRealm` of the HSS is false | Nothing changes | The RDA is success |
| The IP-SM-GW sends a Ready-For-SM with UE_PRESENT | `readyForShortMessages` of the HSS | UNRI cleared | An ALR when the MWD holds an SC and MCEF is not set |
| The IP-SM-GW sends a Ready-For-SM with UE_MEMORY_AVAILABLE | As above | MCEF and UNRI cleared | An ALR when the MWD holds an SC; the IP-SM-GW answers the RP-SMMA with an RP-ACK |
| The HSS does not answer the Ready-For-SM | `memoryAvailable` of the IP-SM-GW | The UE keeps the notice as one it still owes | An RP-ERROR with RP-Cause 38 |
| No alert comes | The retry interval of the SC (`retry_delays`) | None | A delivery attempt every hour |
| The TFA is 2001, and the sender asked for a status report | The SC | A status report goes into the queue of the sender's number | A status report with TP-ST 0x00 |
| A TFA of a failure that sending again would not get through (DIAMETER_ERROR_ILLEGAL_USER and the like) | The SC | The short message is dropped | A status report with TP-ST 0x43 |
| The validity period ends | The delivery loop of the SC | Taken off the queue | A status report with TP-ST 0x46; nothing is sent after it |
| The TP-MR, TP-RA and TP-SCTS of a status report fit one short message that was sent | `statusReportIsFor` of the UE | The report is recorded | A delivery report goes back |

## What the standard settles, and what this implementation chooses

| Item | The standard | This implementation |
| --- | --- | --- |
| The node that takes short messages and the node that delivers them | the SMS-IWMSC and the SMS-GMSC may be one node (TS 23.040 4.1) | one SC is both |
| The query of the SMS-IWMSC before it takes a message | optional (TS 23.040 8.2.2) | an SRR is sent, and a number that the HSS does not know is refused |
| What happens when the AS does not answer | the operator chooses with the DefaultHandling of the iFC | SESSION_CONTINUED for the criterion of the registration, SESSION_TERMINATED for that of the MESSAGE |
| Whether the IP-SM-GW asks the HSS before it answers a routing info query | TS 23.204 6.4 step 3b and TS 29.338 5.2.1.4 have it always ask; TS 24.341 5.3.3.3 only for a user it does not know | as TS 24.341 5.3.3.3 has it |
| The flag for a user without a serving node | an HSS of the CS and PS domains sets MNRF or MNRG (TS 29.338 5.2.1.3) | UNRI in their place |
| The news that the UE can take short messages again | a real network carries it in the READY_FOR_SM of MAP; S6c and Sh have no command for it | a command of this project's own over S6c, Ready-For-SM (command code 16777214) |
| How long the IP-SM-GW waits for the delivery report | the time the network side waits for the RP-ACK | 64 seconds, twice Timer F (32 seconds) |
| The retry interval | the operator's choice (TS 23.040 3.2.7 NOTE 5) | one hour (`retry_delays` in `deploy/compose/sc.yaml`) |
| The validity period | asked for in TP-VP of the SMS-SUBMIT | the UE asks for none; the SC's default of 72 hours |

The telephone numbers of this chapter are examples for the explanation, taken from the range that the North American Numbering Plan keeps for fictional use.

## Retransmissions and duplicates

So far, every request has got its answer. In fact the answer to an OFR or a TFR can be lost, and the sender of the request sends it again. When the copy reaches another instance, what tells the instances that they must not hold the same short message twice, or deliver it twice, and how far that holds, is the subject of [Retransmitted and duplicated SMS](design-sms-duplicates.md).

## Reading the body of the first MESSAGE

The body of the first MESSAGE has 47 octets. It is the sequence that the guide shows, which the UE simulator wrote with `internal/sms`.

```text
00 00 00 07 91 21 20 55 05 01 f0 23 21 00 0b 91 21 20 55 05 01 f2 00 00 19 c8 32 9b fd 06 55 8b 2d 21 0b
44 47 a7 e7 a0 f4 1c 54 2d b6 82 2e
```

The first 12 octets are the RP-DATA (TS 24.011 7.3.1.2, 8.2).

| Octets | Field | Meaning |
| --- | --- | --- |
| `00` | RP-MTI | The lowest 3 bits are 0: RP-DATA from the phone to the network |
| `00` | RP-MR | 0. The RP-ACK or RP-ERROR that answers carries the same value |
| `00` | Length of RP-OA | 0. An RP-DATA from the phone has an empty originator address |
| `07` | Length of RP-DA | 7 octets follow |
| `91` | Type of address | International number, numbering plan E.164 |
| `21 20 55 05 01 f0` | Digits of RP-DA | Two digits per octet, the lower half first, and `f` for the one left over: 1 2 0 2 5 5 5 0 1 0 0, the SC's `+12025550100` |
| `23` | Length of RP-User-Data | 35 octets follow: the TPDU |

The remaining 35 octets are the SMS-SUBMIT (TS 23.040 9.2.2.2, 9.2.3).

| Octets | Field | Meaning |
| --- | --- | --- |
| `21` | First octet | `0010 0001`: TP-MTI 01 is SMS-SUBMIT, TP-VPF 00 is no validity period, TP-SRR 1 asks for a status report |
| `00` | TP-MR | 0. The status report repeats this value |
| `0b` | Length of TP-DA | 11 digits |
| `91` | Type of address | International number, E.164 |
| `21 20 55 05 01 f2` | Digits of TP-DA | The recipient's `+12025550102` |
| `00` | TP-PID | 0. A plain short message |
| `00` | TP-DCS | 0. The GSM 7 bit default alphabet |
| `19` | TP-UDL | 25 septets: 25 characters |
| `c8 32 9b fd ... b6 82 2e` | TP-UD | The text packed into 22 octets |

The same 11-digit number has length 7 in RP-DA and 11 in TP-DA. RP counts the octets that follow the length, the type of address included, and TP counts the digits. TP-MTI 01 is SMS-SUBMIT from a phone and SMS-SUBMIT-REPORT from the network; the direction of the RP message around it tells which.

The 7-bit characters of the text (septets) are packed into octets from the lowest bit up (TS 23.038 6.1.2.1.1). The first two octets come out like this.

```text
H = 100 1000, e = 110 0101, l = 110 1100
octet 1: lowest bit of 'e' (1), then 'H' (1001000)            = 1100 1000 = c8
octet 2: lowest 2 bits of 'l' (00), then rest of 'e' (110010) = 0011 0010 = 32
```

25 septets are 175 bits, which fit in 22 octets. The sequence matches what these rules give for the text. A text with characters that the default alphabet does not have, such as Japanese, goes in UCS2: TP-DCS becomes `08`, a character takes two octets, and TP-UDL counts octets. In the example of the guide, `こんにちは、UE-A さん` has TP-UDL `1a` (26 octets).

## What the tests check

What this chapter says was checked against the following code and tests. Each test passes as a Go test of this repository.

- `TestShortMessageThroughTheServiceCentre` in `internal/ipsmgw/chain_test.go`. The UE's MESSAGE reaches the SC over SGd, the SC asks the HSS and brings the message back to the IP-SM-GW, the submit report is an RP-ACK, the delivery report ends the delivery, and no SC is left waiting in the HSS. The S-CSCF and the UE of this test are stand-ins; the IP-SM-GW, the SC and the HSS are the real ones.
- `TestAbsentUserIsAlertedThroughTheServiceCentre`, `TestAbsentUserWhoRegistersAgainIsAlertedThroughTheServiceCentre`, `TestMemoryFullIsAlertedThroughTheServiceCentre` and `TestARetryAfterAFullMemoryClearsTheFlag` in the same file: holding, the flags, the alerts, the resend, and the report of the IP-SM-GW after a retry.
- `TestShortMessageThroughTheIMS`, `TestShortMessagesThatFail`, `TestRegistrationWithoutTheFeatureTag` and `TestDeliveryReportThroughAnotherIPSMGW` in `internal/ipsmgw/network_test.go`. They run the S-CSCF, the IP-SM-GW and the HSS in one process, with a stand-in in place of the SC that collects the outcomes. What the SC does in these tests is therefore not what the `sc` node does.
- `TestMTForwardShortMessage`, `TestMTForwardShortMessageFailures` and `TestTheUEComesBackWhileItsAbsenceIsReported` in `internal/ipsmgw/sgd_test.go`, `TestARoutingInfoQueryIsAnsweredWithAnMTCorrelationID`, `TestARoutingInfoQueryForAUserTheIPSMGWDoesNotKnow` and `TestAnMTCorrelationIDOfAUserWhoDeregisteredSince` in `internal/ipsmgw/routing_test.go`, `TestContactWithoutTheFeatureTag` in `internal/ipsmgw/regevent_test.go` and `TestMemoryAvailableThatTheHSSRefuses` in `internal/ipsmgw/ipsmgw_test.go`.
- `TestRefusals`, `TestStatusReport`, `TestDeliveryFailures` and `TestValidityPeriodExpires` in `internal/smsc/smsc_test.go`. They check the decisions of the SC with stand-ins for the nodes it talks to.
- `TestSendRoutingInfoIsForwardedToTheRegisteredIPSMGW`, `TestSendRoutingInfoOfTheIPSMGWIsNotForwarded`, `TestSendRoutingInfoGoesToAnotherInstanceOfTheIPSMGW`, `TestSendRoutingInfoLeavesAnIPSMGWThatIsTooBusy`, `TestSendRoutingInfoWithNoIPSMGWConnected`, `TestSendRoutingInfoThatLoops`, `TestSendRoutingInfoThatNamesTheIPSMGWFromAnotherPeerIsForwarded`, `TestReportSMDeliveryStatusKeepsTheSCAddress`, `TestReportSMDeliveryStatusOfTheSMSGMSCChangesNothing`, `TestReportSMDeliveryStatusOfTheSMSGMSCForAnotherNodeIsKept`, `TestSendRoutingInfoLeavesOutANodeMarkedNotReachable`, `TestReadyForShortMessages` and `TestRegistrationAlertsTheServiceCentre` in `internal/hss/s6c_test.go`.
- `TestSMSCriteria` in `internal/ifc/ifc_test.go`, `TestShortMessageThroughTheWholeIMS` and `TestShortMessageToAUEWithoutSMSOverIP` in `internal/ue/sms_ims_test.go`, and `TestASubmitReportBeforeTheResponseToTheSubmission` in `internal/ue/sms_test.go`.

The figures are diagrams of how this setup behaves, drawn from the guide. They are not captures. The octets of the body are those of the guide, and they match what the text and the coding rules give.

## Seeing it in the guides and slides

To see the same flow in a real capture, the guide has the steps in [Send a short message](../../guide/en/sms.md#send-a-short-message) and [Open the capture](../../guide/en/sms.md#open-the-capture). How to put the UE in the states where it cannot take a message, with their ladders, is in [When the UE cannot take it: hold, alert and resend](../../guide/en/sms.md#when-the-ue-cannot-take-it-hold-alert-and-resend), and every field of the body and the display filters are in [Read the body](../../guide/en/sms.md#read-the-body). How to send from a UE's card in the Lab is in the Lab guide, [Drive the UE simulators](../../guide/en/lab.md#drive-the-ue-simulators). In the slides, the [SMS deck](../../../slides/decks/en/06-sms.md) goes through the same flow one leg at a time.

The next intermediate chapter returns to calls, and follows the audio that the MMTel AS asks the MRF for. [Announcements, ringback tones and conferences of the MRF](mrf.md)
