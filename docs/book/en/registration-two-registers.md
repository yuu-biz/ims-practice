# Why a UE sends REGISTER twice

[The first registration](first-registration.md) showed a first IMS AKA registration complete in four messages: REGISTER, 401, REGISTER, 200 OK. This chapter follows the same exchange with SIP Digest, which the softphone UE of this configuration uses, and checks against the clauses and the functions how the two REGISTERs differ, how the serving S-CSCF is chosen, and what each node records before and after the 401.

On initial registration with SIP Digest, the UE puts its identity in Authorization. The S-CSCF has yet to issue the nonce, so the first REGISTER has no Digest response. The 401 supplies that nonce. The UE computes the response and sends it in a REGISTER with the next CSeq. Between these requests the HSS records the serving S-CSCF. The S-CSCF saves the binding only after verifying the response and obtaining the profile from the HSS.

## The setup of this chapter

The example in this chapter is the `deploy/compose` setup, with a softphone UE that has no SIM card and registers with SIP Digest. There are five nodes: the UE, the P-CSCF, the I-CSCF, the S-CSCF and the HSS. This chapter leaves out how the P-CSCF finds the I-CSCF with DNS. The figure where the I-CSCF chooses an S-CSCF shows DNS too, but no arrow of this exchange goes to it. A VoLTE phone that registers with IMS AKA has an exchange of the same shape; the content of the challenge in the 401 and the security associations with the P-CSCF differ, which [Registration and calls over VoLTE](volte.md) covers.

This chapter cites TS 24.229 V18.11.0, TS 29.228 V18.0.0 and TS 29.229 V18.1.0. The figures are diagrams of how this setup behaves, drawn from the guide. They are not captures.

## The whole exchange

![From the UE, the exchange is REGISTER, 401, REGISTER and 200 OK. Inside the network, the I-CSCF sends the HSS two UARs, and the S-CSCF sends one MAR and one SAR](figures/04-registration.overview.done.svg)

From the UE, the exchange is four messages: REGISTER, 401, REGISTER and 200 OK. Inside the network, the HSS is asked four times: two UARs from the I-CSCF, and one MAR and one SAR from the S-CSCF. Both REGISTERs pass the P-CSCF and the I-CSCF to reach the S-CSCF. The 401 and the 200 OK take the same path back to the UE.

The two REGISTERs differ in three headers: Authorization, Call-ID and CSeq. These are lines of the first REGISTER that the softphone UE 1 (`ue` of Compose) sent, of the 401 that reached UE 1, and of the second REGISTER that UE 1 sent. They come from the record that a test compares with the messages that the UEs send and receive, and `…` leaves out the lines, and the parts of lines, that are not read here. The nonce, `response`, `cnonce` and Call-ID change from one run to the next; these are the values of the run that took the record.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0
…
Call-ID: 67GBTOJJC7SWDSN7IBLTZPGEYP
CSeq: 1 REGISTER
…
Authorization: Digest username="001010000000001@ims.mnc001.mcc001.3gppnetwork.org", … nonce="", … response=""
```

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 401 Unauthorized
…
WWW-Authenticate: Digest realm="ims.mnc001.mcc001.3gppnetwork.org", nonce="D5QPMNLETTJYWJRK3NNCEHSEG4", algorithm=MD5, qop="auth"
```

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0
…
Call-ID: 67GBTOJJC7SWDSN7IBLTZPGEYP
CSeq: 2 REGISTER
…
Authorization: Digest username="001010000000001@ims.mnc001.mcc001.3gppnetwork.org", … nonce="D5QPMNLETTJYWJRK3NNCEHSEG4", … response="0cef25cbd0467775d747b768d3cbe0e5", algorithm=MD5, cnonce="WT7LVQLX62YSZL5B", qop=auth, nc=00000001
```

The first Authorization leaves `nonce` and `response` empty (TS 24.229 5.1.1.2.3). The `nonce` of the 401, `D5QPMNLETTJYWJRK3NNCEHSEG4`, is a value the S-CSCF made (RFC 7616 3.3), and the same value is in the `nonce` of the second Authorization. The UE stores the nonce of the 401 and puts the answer made with it in a REGISTER with the Call-ID of the 401 (TS 24.229 5.1.1.5.4). The table sums up how the three headers differ.

| Header | First | Second |
| --- | --- | --- |
| Authorization | The private identity in `username`. `nonce` and `response` are empty | The `nonce` from the 401 and the `response` to it. Also `cnonce`, `nc=00000001` and `qop=auth` |
| Call-ID | A value the UE chose | The same as the first |
| CSeq | 1 | One higher, 2 |

The three parameters of the second Authorization are those of RFC 7616 3.4. `cnonce` is a random value the UE chooses; it goes into the computation of `response` together with the S-CSCF's nonce. `response` is not the password itself but a hash computed from the password, the nonce, `cnonce`, `nc`, `qop` and more (RFC 7616 3.4.1). `nc` (nonce count) is the number, in hexadecimal, of requests the UE has sent with that nonce. This is the first use of the nonce from the 401, so it is `00000001`. `qop` (quality of protection) names the protection; `auth` means authentication only, with no integrity protection of the body.

The first Authorization is not empty. It gives the network the private identity used for the authentication before any challenge comes. The S-CSCF asks the HSS for the authentication data with this identity.

## The I-CSCF chooses the S-CSCF

The I-CSCF that receives the first REGISTER does not know which S-CSCF serves this user. So it sends the HSS a UAR (User-Authorization-Request) (TS 29.228 6.1.1).

No S-CSCF is assigned yet, so the HSS answers DIAMETER_FIRST_REGISTRATION (2001). The answer has no S-CSCF name in it. It carries Server-Capabilities, the capabilities that the serving S-CSCF needs. The I-CSCF chooses the S-CSCF (TS 29.228 6.7).

![The I-CSCF receives the Server-Capabilities of the UAA and chooses, among the configured S-CSCFs, one that has the mandatory capabilities](figures/04-registration.select.choose.svg)

In the code of the I-CSCF, this branch is a few lines.

[internal/icscf/icscf.go](../../../internal/icscf/icscf.go)

```go
	server := uaa.ServerName
	if server == "" {
		server = i.choose(uaa.ServerCapabilities)
		if server == "" {
			// 5.3.1.3: no S-CSCF has the mandatory capabilities.
			log.Warn("no S-CSCF has the capabilities", "capabilities", uaa.ServerCapabilities)
			st.Respond(sip.NewResponse(req, 600, sip.NewTag()))
			return
		}
	}
	log.Info("selected S-CSCF", "server_name", server, "result", uaa.Result.String())
```

The input is the answer of the HSS, `uaa`. If it has a Server-Name, the I-CSCF uses it. If not, `choose` picks, from the configured list of S-CSCFs, one that has every mandatory capability and the most optional ones. If no S-CSCF has the mandatory capabilities, the I-CSCF answers 600. The first REGISTER has no Server-Name, so it takes the `choose` side.

The I-CSCF does not remember the S-CSCF it chose. It keeps no registration state, and its choice only becomes the target of the REGISTER. The second REGISTER still reaches the same S-CSCF, because the HSS records the assignment, as the next section shows.

## What the HSS and the S-CSCF record before the 401

The S-CSCF that receives the REGISTER sends the HSS a MAR (Multimedia-Auth-Request) (TS 24.229 5.4.1.2.1, TS 29.228 6.3). The REGISTER has no `integrity-protected` parameter, so the S-CSCF sets the authentication scheme to `Unknown` and lets the HSS choose. The HSS chooses SIP Digest and answers with a MAA (Multimedia-Auth-Answer).

Here the two nodes each record something different.

![The HSS receives the MAR, records this S-CSCF as the one that serves the user, and marks the authentication as pending](figures/04-registration.challenge.assign.svg)

- **The HSS** records the S-CSCF that sent the MAR as the one that serves this user, and marks the authentication as pending. The registration is not done yet.
- **The S-CSCF** stores the nonce it generated and the H(A1) it got from the HSS as the pending authentication, the challenge. It also stores the Call-ID of the REGISTER it challenged and the algorithm that the 401 offers. Then it starts the timer reg-await-auth, which waits for the answer (4 minutes in TS 24.229 Table 7.8.1).

The MAA carries H(A1), not the password itself. H(A1) is a hash computed from the user name, the realm and the password (RFC 7616 3.4.2). With it alone, the S-CSCF can check the UE's answer. But anyone who knows H(A1) can compute a correct answer in the same realm. It is not the password, yet it is a secret used for the authentication and is handled as one.

![The S-CSCF copies its nonce into the pending challenge. N1 denotes the generated value in this example](figures/04-registration.challenge.store.svg)

The S-CSCF answers 401 Unauthorized. TS 24.229 5.4.1.2.1B asks for one WWW-Authenticate for each digest algorithm the S-CSCF supports, the most preferred first. Each carries the realm, the nonce, the algorithm and the qop. The digest rules are those of RFC 7616 and RFC 8760 (5.4.1.2.2A), where MD5 is kept only for backward compatibility. This S-CSCF offers MD5 alone. The HSS stub hands out only the MD5 H(A1), so this is a simplification. As the line of the 401 in [The whole exchange](#the-whole-exchange) shows, its one WWW-Authenticate carries the realm, the nonce, `algorithm=MD5` and `qop="auth"`. `N1` in the figure is a value made up for the explanation; in the 401 of the record it is `D5QPMNLETTJYWJRK3NNCEHSEG4`. In this procedure, the 401 means that things go as planned. The response code 401 does not always mean success, but a 401 to the first REGISTER is a fixed step: it asks the user for an answer before the registration is accepted.

## Why the second REGISTER reaches the same S-CSCF

The UE computes the answer from the password and the nonce, and sends the second REGISTER. The P-CSCF adds `integrity-protected="ip-assoc-pending"` to Authorization (TS 24.229 5.2.2.3). It tells the S-CSCF that this request answers a challenge and that no IP association exists yet.

The I-CSCF does not remember the first REGISTER, so it sends another UAR. This time the HSS answers differently.

![To the second UAR, the HSS returns DIAMETER_SUBSEQUENT_REGISTRATION and the Server-Name. The tables below set the first UAA (DIAMETER_FIRST_REGISTRATION and Server-Capabilities) beside the second](figures/04-registration.second-register.compare.svg)

The answer changes because the record of the HSS has changed. In the code of the HSS, the answer to a UAR ends like this.

[internal/hss/hss.go](../../../internal/hss/hss.go)

```go
	case u.ServerName != "":
		// Not registered, but an S-CSCF was stored by a MAR whose
		// authentication is still pending: send the user there again.
		return cx.UserAuthorizationAnswer{Result: diameter.Experimental(cx.DiameterSubsequentRegistration), ServerName: u.ServerName}
	}
	caps := h.config.ServerCapabilities
	return cx.UserAuthorizationAnswer{Result: diameter.Experimental(cx.DiameterFirstRegistration), ServerCapabilities: &caps}
```

The user is not registered yet, but there is the name of the S-CSCF recorded at the MAR, `u.ServerName`. So the HSS answers DIAMETER_SUBSEQUENT_REGISTRATION (2002) with the Server-Name (TS 29.228 6.1.1.1). The first answer had no name, so it was the last line, DIAMETER_FIRST_REGISTRATION with Server-Capabilities.

The I-CSCF takes the Server-Name side of the branch in the previous section, and forwards the request to that S-CSCF without calling `choose`. The second REGISTER reaches the same S-CSCF because the HSS records the assignment, not because the I-CSCF remembers its earlier choice. If another I-CSCF receives the second REGISTER, it reaches the same S-CSCF too.

## The response is checked before registering

The S-CSCF that receives the second REGISTER compares it with the stored challenge.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) check(req *sip.Message, c sip.Credentials, ch Challenge) verdict {
	if req.Get("Call-ID") != ch.CallID || c.Realm != ch.Realm || c.CNonce == "" || c.NC == "" {
		return wrong
	}
	// Step 3: the algorithm is one that the 401 offered.
	if !ch.offers(c.Algorithm) {
		return wrong
	}
	want, err := sip.DigestResponse(ch.digestHA1(c.Algorithm), sip.REGISTER, c)
	if err != nil || subtle.ConstantTimeCompare([]byte(want), []byte(c.Response)) != 1 {
		return wrong
	}
	// A fresh nonce is answered with the first nonce count.
	if c.Nonce != ch.Nonce || c.NC != "00000001" {
		return stale
	}
	return valid
}
```

The inputs are the REGISTER that arrived, `req`, the value of its Authorization, `c`, and the stored challenge, `ch`. The function checks four things in order.

1. Is the Call-ID the same as in the challenged REGISTER, is the realm the one the S-CSCF gave out, and do `cnonce` and `nc` come with the answer? If not, the request does not answer the challenge (TS 24.229 5.4.1.2.2A).
2. Is the algorithm that the UE named in its Authorization one the 401 offered? Here that is MD5, and an answer that names no algorithm counts as MD5: RFC 7616 takes a missing `algorithm` as MD5 (3.3). An answer for an algorithm that was not offered is `wrong` at this condition, before any H(A1) is looked up.
3. Does the answer computed from the H(A1) of that algorithm match the UE's `response`? If not, the password is wrong. For SIP Digest, what `ch.digestHA1` returns is the H(A1) from the HSS itself. For IMS AKA, the same function makes the H(A1) from the authentication vector ([Registration and calls over VoLTE](volte.md)).
4. Is this the first answer to the nonce that is pending now? An `nc` of `00000001` says that the UE uses that nonce for the first time. If the password is right but the nonce is old, the S-CSCF treats it as stale, not wrong, and challenges again with a new nonce (TS 24.229 5.4.1.2.3B).

If the verdict is `valid`, the S-CSCF removes the challenge and sends the HSS a SAR (Server-Assignment-Request) with Server-Assignment-Type `REGISTRATION` (1). The HSS records that the user is registered at this S-CSCF and returns the user profile in the User-Data of the SAA. The profile holds the identities registered together and the iFCs. After that, the S-CSCF stores the binding and answers 200 OK. On the 200 OK, the P-CSCF stores the Service-Route and the identities of P-Associated-URI (TS 24.229 5.2.2.1), and makes an IP association that binds the UE's source IP address and port to those identities (5.2.2.3).

![The S-CSCF checks the answer and stores the binding after the SAR and the SAA. On the 200 OK, the P-CSCF stores the routes and the IP association, and the 200 OK goes back to the UE](figures/04-registration.accept.registered.svg)

In this flow, what the three nodes know does not change at the same moment.

| Point | What the HSS records | What the S-CSCF stores | What the UE knows |
| --- | --- | --- | --- |
| First UAR and UAA | The subscriber exists. The capabilities needed | Nothing yet | It sent a REGISTER |
| MAR, MAA, 401 | This S-CSCF serves the user. Authentication pending | The challenge (nonce, H(A1), Call-ID, algorithm) and the deadline for the answer | It received the nonce in the 401 |
| The answer is right, and the SAR and the SAA are done | Registered at this S-CSCF. The profile | The binding (Contact, Path, expiry, identities, iFCs, Call-ID and CSeq) | It still waits for the response |
| The 200 OK reached the UE | The same | The same | It is registered. With rspauth, it confirms that the S-CSCF knows H(A1) too, and it receives the Service-Route and the expiry |

The HSS marking the user as registered, the S-CSCF storing the binding and the UE receiving the 200 OK happen at different moments. If a node stops in between, the nodes are left out of step. [What several nodes and failures hand over](design-shared-state.md) looks at how that is handled.

The `rspauth` in the Authentication-Info of the 200 OK proves that the S-CSCF knows H(A1) too (RFC 7616 3.5). The UE checks it and learns that the network side is genuine as well.

## 401 and 403

With a wrong password, everything up to the second REGISTER goes the same way. The paths split in `check` in the S-CSCF: the answer does not match, so the verdict is `wrong`. TS 24.229 5.4.1.2.3B allows two answers here: a 403, or a 401 with a new challenge. This implementation chooses the 403. The S-CSCF answers 403 Forbidden and sends the HSS a SAR with Server-Assignment-Type AUTHENTICATION_FAILURE (9). For an initial registration, the HSS removes the S-CSCF it recorded, so the next attempt starts again from the first UAR.

A 401 says "give me an answer". A 403 says "the answer is wrong". An answer on a Call-ID other than that of the challenged REGISTER also fails the first condition in `check` and gets a 403.

## How SIP Digest and IMS AKA differ

The shape of the exchange and the steps of `check` are the same with IMS AKA. What differs is what the S-CSCF receives from the HSS, and when the UE checks the network.

| | SIP Digest | IMS AKA |
| --- | --- | --- |
| What the HSS gives in the MAA | H(A1) | An authentication vector (RAND, AUTN, XRES, CK, IK) |
| The nonce of the 401 | A random value the S-CSCF makes | The base64 of RAND and AUTN together (RFC 3310 3.2) |
| When the UE checks the network | On the `rspauth` of the 200 OK | On checking the AUTN of the 401 |
| The password of the response | The user's password | RES (AKAv1-MD5, RFC 3310 3.3), or a value made from RES, IK and CK (AKAv2-SHA-256) |
| Algorithms the 401 offers | MD5 | AKAv2-SHA-256, then AKAv1-MD5 |
| What remains after registration | The registration | The registration, and the security associations with the P-CSCF made from CK and IK |

How the password is made from RES, IK and CK is RFC 4169 2.1. The only algorithm RFC 4169 names as an example is `AKAv2-MD5`; the name `AKAv2-SHA-256` is the one TS 24.229 uses (5.4.1.2.1A).

On the S-CSCF's side, the difference fits in one function that picks the expected H(A1).

[internal/scscf/store.go](../../../internal/scscf/store.go)

```go
func (c Challenge) digestHA1(algorithm string) string {
	switch {
	case !c.offers(algorithm):
		return ""
	case strings.EqualFold(algorithm, sip.AlgorithmAKAv1MD5):
		return sip.HA1(algorithm, c.PrivateIdentity, c.Realm, aka.DigestPassword(c.XRES))
	case strings.EqualFold(algorithm, sip.AlgorithmAKAv2SHA256):
		return sip.HA1(algorithm, c.PrivateIdentity, c.Realm, aka.AKAv2DigestPassword(c.XRES, c.IK, c.CK))
	}
	return c.HA1
}
```

For SIP Digest it returns the H(A1) of the MAA as it is; for IMS AKA it makes the password from XRES (with IK and CK) for the algorithm the UE chose, and computes H(A1) from it. An answer for an algorithm the 401 did not offer is `wrong` at the second condition of `check` (`offers`), before `check` calls `digestHA1`. `digestHA1` too returns nothing for such an algorithm. The 401 of IMS AKA and the security associations with the P-CSCF are in [Registration and calls over VoLTE](volte.md).

## When there are not two REGISTERs

This chapter followed a normal initial registration. In these cases, the number of REGISTERs changes.

- **A stale answer.** If the password is right but the nonce is old, the S-CSCF challenges again with a new 401 that has `stale=true`. There are three REGISTERs or more.
- **An answer after the deadline.** When reg-await-auth runs out, the authentication has failed (TS 24.229 5.4.1.2.3). The S-CSCF sends the HSS a SAR with Server-Assignment-Type AUTHENTICATION_TIMEOUT. How it sends the SAR, and when it removes the challenge, depend on which comes first: the handling of the deadline, or the late REGISTER.
  - The deadline first: the S-CSCF sends the SAR, and removes the challenge once the HSS has answered. When no answer comes, it keeps the challenge and sends the same SAR again a while later.
  - The late REGISTER first: the S-CSCF removes the challenge first, then sends the SAR once and does not send it again even if the HSS does not answer. The REGISTER is handled as one with no authentication pending. It carries a digest response, so the S-CSCF challenges again with a new nonce and `stale=true` (5.4.1.2.2A step 1). The MAR of the new challenge marks the authentication as pending at the HSS again.
- **Deregistration.** If the P-CSCF holds an IP association, the deregistering REGISTER carries `ip-assoc-yes`, and the S-CSCF handles it without a challenge. One REGISTER is enough.
- **Re-registration.** The S-CSCF removed the challenge when it accepted the registration. So a SIP Digest re-registration is challenged with a new 401 too, and there are two REGISTERs again. The 401 to a REGISTER that answers with the earlier nonce has `stale=true` (TS 24.229 5.4.1.2.2A).

## What the tests check

- `TestRegistrationWithSIPDigest` in `internal/scscf/scscf_test.go`. The first REGISTER gets a 401, and the REGISTER that answers gets a 200 OK.
- `TestFirstRegistrationChoosesAnSCSCFByCapability` in `internal/icscf/icscf_test.go`. An I-CSCF that receives a UAA without a Server-Name chooses an S-CSCF by its capabilities.
- `TestWrongPasswordIsForbidden` and `TestAnswerOnAnotherCallIDIsForbidden` in `internal/scscf/scscf_test.go`. A wrong password leads to a 403 and a SAR with AUTHENTICATION_FAILURE, and an answer on another Call-ID gets a 403.
- `TestRegistrationRejectsExpiredChallengeBeforeSweep` in `internal/scscf/challenge_deadline_test.go`. An answer that comes after reg-await-auth gets a 401 with a new nonce and `stale=true`, and the HSS receives a SAR with AUTHENTICATION_TIMEOUT.
- `TestRegisterRefreshAndDeregisterThroughTheWholeIMS` in `internal/ue/ue_test.go`. It runs every node from the P-CSCF to the HSS in one process, and registration, re-registration and deregistration go through.

The steps to see the same exchange in a real capture are in [Run a registration](../../guide/en/registration.md#run-a-registration) and [Open the capture](../../guide/en/registration.md#open-the-capture) of the guide. In the slides, the scenes of the [registration deck](../../../slides/decks/en/04-registration.md) from "The shape of the whole" to "SAR and the 200 OK" go one leg at a time, in the same order as this chapter.

The next chapter looks at the two routes that this 200 OK carries, Path and Service-Route. [Which request follows Path and which follows Service-Route](registration-routes.md)
