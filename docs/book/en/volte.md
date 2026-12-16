# Registration and calls over VoLTE

A VoLTE phone, like a softphone, registers by sending REGISTER twice and calls the other party with an INVITE. Yet its captures hold messages that a softphone's do not: the attach before the registration, RAND and AUTN in the 401, a second REGISTER that moves to protected ports, the AAR and AAA of Rx, the UPDATE of the preconditions, and a BYE that comes from the network. The question of this chapter is which decisions of which nodes change, and on which conditions, once a mobile access network is added.

The answer falls into three parts.

- **Connecting.** The phone attaches to the access network before it registers, and gets the addresses of the P-CSCF in the PCO of ATTACH ACCEPT. It sends its first REGISTER to the first address of the list.
- **Authentication and protection.** The S-CSCF looks at `integrity-protected` in the REGISTER, picks IMS AKA, and challenges with an authentication vector that is good for one use. The phone authenticates the network from the AUTN before it answers, and agrees on security associations with the P-CSCF. When the MAC or the SQN does not match, or the offers of protection disagree, the result is another response.
- **Quality.** The P-CSCF looks at the SDP answer and asks the PCRF over Rx for resources for the voice. The network sets up a voice bearer for each phone, and the callee does not ring until the resources of both sides are there. When the network takes a bearer away, the P-CSCF ends the call although no phone hung up.

The chapter takes the three in that order. For each condition it follows the function that decides, the state that changes, and the result (a response, a request sent, a value stored), with the clauses of the specifications and the tests. At the end are the table of [conditions and results](#conditions-and-results) and the table of [what the standard fixes and what this implementation chose](#what-the-standard-fixes-and-what-this-implementation-chose).

Why the attach and the discovery of the P-CSCF come before the registration is explained in the introduction, in [Connecting and registering](connect-then-register.md); the default bearer and the dedicated bearer in [The path from a phone to the other end](network-layers.md); and how the network and the phone authenticate each other with IMS AKA, and the state each node keeps, in [The first registration](first-registration.md). The shape of a registration with SIP Digest is explained in [Why a UE sends REGISTER twice](registration-two-registers.md), and the INVITE, PRACK and ACK of a call in [Transactions, dialogs and media negotiation in a call](call-signaling.md). This chapter covers only what differs.

## The setup in this chapter

The example is the setup of `deploy/compose` with the two phones of the profile `volte` added.

| Node | Address | Its part in this chapter |
| --- | --- | --- |
| volte10 | 172.28.0.120 | The calling phone, number `tel:+12025550110`. Its USIM holds K and OPc (the operator's value OP transformed with K) |
| volte12 | 172.28.0.121 | The called phone, number `tel:+12025550112` |
| ue2 | 172.28.0.101 | A softphone that does not attach, number `tel:+12025550102`. It offers PCMU only and registers with SIP Digest. Used to compare with a phone that does not come through the EPC stub |
| EPC stub and PCRF | 172.28.0.80 | Stands for the access network. It answers the phones over HTTP and the P-CSCF over Rx |
| P-CSCF | 172.28.0.40 | Listens on 5060 and on 5064, the protected server port for phones with IMS AKA. A client of Rx |
| I-CSCF, S-CSCF, HSS | 172.28.0.20, 30, 10 | As in the chapters on registration. The HSS makes the authentication vectors |
| MMTel AS, media relay | 172.28.0.75, 50 | Every call goes through the MMTel AS, and the voice through the relay |

K and OPc are values of the MILENAGE test sets (TS 35.208 4.3.1, 4.3.3). The EPC stub is not a real EPC. Its messages and their fields are the EMM and ESM ones of TS 24.301, but there is no radio and no NAS encoding: the phones talk to it in JSON over HTTP. The PCRF and the PDN GW share their state inside one node, with no Gx between them.

The specifications are those of the guide: TS 24.229 V20.1.0, TS 29.214 V20.0.0, TS 24.301 V20.1.0, TS 33.203 V20.0.0, TS 33.102 V19.1.0, RFC 3310, RFC 3329, RFC 3312, RFC 4867 and GSMA IR.92 v24.0.

## Where does the phone learn the address of the P-CSCF

A softphone is given the address of the P-CSCF in its configuration. A VoLTE phone gets it from the access network. The ways of discovery that TS 23.228 lists are in [Connecting and registering](connect-then-register.md#from-switching-on-to-making-calls), and the type of the message that the stub returns in [How steps 3 and 4 look in this implementation](connect-then-register.md#how-steps-3-and-4-look-in-this-implementation) of the same chapter. This part follows the conditions on which the phone picks where to send.

### The attach gives the address of the P-CSCF

![volte10 reads the system information of the EPC stub, opens its event stream, sends ATTACH REQUEST, and gets the default bearer, the PDN address and the P-CSCF address in the PCO with ATTACH ACCEPT](figures/09-volte.attach.accept.svg)

The phone first reads the cell, and opens the event stream on which the network sends what it starts by itself. It opens it before the attach so that nothing the network sends right after the attach is lost. It then asks with ATTACH REQUEST for a PDN connection to the IMS APN (`ims`), and asks for the P-CSCF address in the protocol configuration options (PCO).

ATTACH ACCEPT holds three things. EPS bearer 5 is the default bearer, with QCI 5, the class for IMS signalling (IR.92 4.4.1). The PDN address is the subscriber's static address. The container with identifier `000CH` in the PCO carries the P-CSCF address 172.28.0.40 (TS 24.008 10.5.6.3). Giving the P-CSCF in the PCO is method II of TS 24.229 L.2.2.1, the one that IR.92 4.5 asks for.

How the phone uses that address is decided in these lines of the UE simulator.

[cmd/ue/main.go](../../../cmd/ue/main.go)

```go
		// TS 24.229 L.2.2.1: the first P-CSCF of the PCO is the most
		// preferred. The PCO gives an address only, so the port is the
		// one of -pcscf, 5060 by default.
		//
		// SIMPLIFIED: TS 24.229 L.2.2.1. The PCO may give a list of
		// P-CSCF addresses, and the UE takes the first one and drops the
		// rest. Where TS 24.229 5.1.1.2.1 and 5.1.2A.1.6 have the UE
		// register through another P-CSCF of the list, it registers
		// through the same one again (ue.RegistrationBackoff). The EPC
		// stub of each deployment of this project gives one address.
		target = netip.AddrPortFrom(attached.PCSCFs[0], target.Port())
```

The input is the list of P-CSCF addresses from ATTACH ACCEPT. The first one of the list is the most preferred (TS 24.229 L.2.2.1), so the phone uses it. The PCO carries no port, so the port stays the standard 5060. The standard has cases where a failed registration makes the phone try another P-CSCF of the list; this implementation takes the first and drops the rest, because in every setup the EPC stub gives one address.

### When the PDN address is not the address the P-CSCF sees

The phone then checks that the PDN address is the address it reaches the P-CSCF from, and stops if not (the error `the PDN address ... is not the address` in the same file). The stub has no tunnel, and the phone's packets reach the P-CSCF with the address of the container, so if the two differ the PCRF cannot find the phone. This check is no procedure of the standard: it keeps an assumption of this setup, which has no tunnel.

## How do the phone and the network check each other, and what protects the signalling

The order in which the network and the phone authenticate each other with IMS AKA, the values compared at the 401 and at the second REGISTER, and the challenge that the S-CSCF keeps after the 401 are explained in [The first registration](first-registration.md#the-network-and-the-phone-check-each-other). This part follows the conditions that split that flow, with the functions that decide.

### The first REGISTER of IMS AKA, and the 401

The first REGISTER only says who, as with SIP Digest. Three things differ: the REGISTER carries `Security-Client`, and `sec-agree` in both `Require` and `Proxy-Require`; the P-CSCF keeps that offer and adds `integrity-protected="no"`; and the S-CSCF sees that mark and picks IMS AKA as the scheme.

In the code of the S-CSCF, this fork is these lines.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// 5.4.1.1 items 1 and 2.
	if integrity == sip.IntegrityProtectedNo || integrity == sip.IntegrityProtectedYes {
		s.registerAKA(st, privateID, publicID, current.ServerName, *creds, integrity == sip.IntegrityProtectedYes, min(expires, s.cfg.MaxExpires), ch, pending, log)
		return
	}
```

`integrity` is the value of `integrity-protected` that the P-CSCF wrote into Authorization. `no` means the first registration of IMS AKA, `yes` a REGISTER that came protected (TS 24.229 5.4.1.1). Anything else goes on to the handling of SIP Digest further down. For a registration with SIP Digest, the S-CSCF left the scheme `Unknown` for the HSS to choose. For IMS AKA, `challengeAKA`, which `registerAKA` calls, asks in the MAR for one item of the scheme `Digest-AKAv1-MD5` (TS 29.229 6.3.9). That name covers both versions of Digest AKA. The HSS builds the same vector for either version; the version only decides how the Digest password is made from the vector.

![The S-CSCF sends a MAR, the HSS computes an authentication vector and returns RAND and AUTN, XRES, CK and IK in the MAA](figures/09-volte.challenge.maa.svg)

The MAA in the figure carries RAND, AUTN, XRES, CK and IK. Together they form the vector for this one authentication. The HSS does not send the subscriber’s secret key K in the MAA. An SQN joins two parts: SEQ, which goes up one at a time, and IND, which picks the place in an array where the USIM keeps the SEQ values it has accepted (TS 33.102 C.1.1.1, C.1.2). The HSS steps the SEQ of SQN_HE once, moves IND to the next place (C.1.1.2, C.3.4), picks a new RAND, and computes the other values from the subscriber's K and OPc with MILENAGE (TS 33.102 6.3.2, TS 35.206).

[internal/aka/aka.go](../../../internal/aka/aka.go)

```go
func NewAuthenticationVector(secret Secret, rand RAND, sqn SQN, amf AMF) AuthenticationVector {
	m := secret.milenage()
	mac := m.F1(rand, sqn.octets(), amf)
	res := m.F2(rand)
	return AuthenticationVector{
		RAND: rand,
		XRES: res[:],
		CK:   m.F3(rand),
		IK:   m.F4(rand),
		AUTN: newAUTN(conceal(sqn, m.F5(rand)), amf, mac),
	}
}
```

f1 to f5 are the functions of MILENAGE. f1 makes the MAC that authenticates the network, f2 the XRES that the phone's answer should match, f3 and f4 the keys CK and IK of the associations, and f5 the key AK that hides the SQN. AUTN is SQN ⊕ AK (6 octets), the AMF (the authentication management field of 2 octets, not the AMF of the 5GC) and the MAC (8 octets) in a row. A USIM with the same K and OPc can redo the same computation once it has RAND and AUTN.

The S-CSCF puts RAND and AUTN side by side in base64 as the nonce of the 401 (RFC 3310 3.2). It hands CK and IK to the P-CSCF in the parameters `ik` and `ck` (TS 24.229 5.4.1.2.1A). With the challenge it stores RAND, XRES, IK and CK: RAND to hand back to the HSS for a re-synchronisation, the other three to check the answer. The 401 has one WWW-Authenticate for each algorithm it offers.

[internal/scscf/aka.go](../../../internal/scscf/aka.go)

```go
	s.respond(st, 401, func(r *sip.Message) {
		for _, algorithm := range ch.Algorithms {
			challenge := sip.Challenge{Realm: ch.Realm, Nonce: ch.Nonce, Stale: stale, Algorithm: algorithm, QOP: []string{"auth"}}
			// 5.4.1.2.1A item 1 c: IK and CK for the P-CSCF (7.2A.1).
			challenge.SetKeys(hex.EncodeToString(av.IK[:]), hex.EncodeToString(av.CK[:]))
			r.Add("WWW-Authenticate", challenge.String())
		}
	})
```

`ch.Algorithms` is the list that the same function chose with `akaAlgorithms`, the most preferred first. A REGISTER whose Authorization names no algorithm is offered two: `AKAv2-SHA-256` first, then `AKAv1-MD5`, which is kept for backward compatibility (TS 33.203 6.1.1). A REGISTER that names one of them is offered that one alone (TS 24.229 5.4.1.2.1A). The VoLTE phones of this setup name no algorithm in their first REGISTER, so their 401 has two WWW-Authenticate. Both stand for the one authentication vector, so they carry the same nonce and the same `ik` and `ck`.

`ch.Nonce` is the value the same function made with `aka.Nonce(av.RAND, av.AUTN)`. Decoded from base64, the nonce is the same 32 octets as the SIP-Authenticate of the MAA. The first 16 octets are RAND and the rest AUTN, whose octets 7 and 8 are the AMF. For the subscribers of this setup the AMF is `0000`.

### The P-CSCF takes the keys out and offers protection

The 401 comes back to the P-CSCF through the I-CSCF. The P-CSCF does not pass it to the phone as it is.

![The P-CSCF takes ik and ck out of the 401 and adds a Security-Server that names the protected server port 5064](figures/09-volte.challenge.strip.svg)

[internal/pcscf/secagree.go](../../../internal/pcscf/secagree.go)

```go
func (p *PCSCF) challenged(st *sip.ServerTransaction, final *sip.Message, a *secAgreement, log *slog.Logger) (*sip.Message, error) {
	var ik aka.IK
	var ck aka.CK
	found := false
	challenges := final.GetAll("WWW-Authenticate")
	final.Remove("WWW-Authenticate")
	for _, v := range challenges {
		if ch, err := sip.ParseChallenge(v); err == nil {
			if hexIK, hexCK, ok := ch.Keys(); ok {
				found = found || (decodeKey(ik[:], hexIK) && decodeKey(ck[:], hexCK))
				ch.RemoveKeys()
				v = ch.String()
			}
		}
		final.Add("WWW-Authenticate", v)
	}
	if !found {
		log.Warn("401 without ik and ck")
		return sip.NewResponse(st.Request, 500, sip.NewTag()), nil
	}
```

The P-CSCF reads each WWW-Authenticate of the 401, takes `ik` and `ck` out when they are there, and writes the value again without them. The keys never travel to the phone: it can compute the same keys from its own K and RAND, so there is no need to send them. TS 24.229 5.2.2.2 item 2 has the P-CSCF forward the 401 only if it has removed `ck` and `ik`, so a 401 without the keys does not reach the phone. The clause does not say what the P-CSCF sends instead. This implementation answers 500, because it could not set up associations with the phone.

These are the two WWW-Authenticate lines of the 401 that reached UE 1 of the record (volte10). They come from the record that a test compares with the messages that the UEs send and receive, and `…` leaves out the lines that are not read here. The nonce changes from one run to the next; this is the value of the run that took the record.

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 401 Unauthorized
…
WWW-Authenticate: Digest realm="scscf.ims.mnc001.mcc001.3gppnetwork.org", nonce="3EZGSdlMsNc+wB3ysIt6lJZWOsJoOQAAmLRjc4E/Vac=", algorithm=AKAv2-SHA-256, qop="auth"
WWW-Authenticate: Digest realm="scscf.ims.mnc001.mcc001.3gppnetwork.org", nonce="3EZGSdlMsNc+wB3ysIt6lJZWOsJoOQAAmLRjc4E/Vac=", algorithm=AKAv1-MD5, qop="auth"
```

The two lines differ only in `algorithm`; `realm` and `nonce` are the same. The realm of IMS AKA is the name of the S-CSCF (TS 24.229 5.4.1.2.1A). The top line is `AKAv2-SHA-256`, which the S-CSCF prefers. Which one the phone chooses is in [The phone checks the network and answers](#the-phone-checks-the-network-and-answers). Neither line has `ik` or `ck`, because what reaches the phone is the 401 after the P-CSCF has taken the keys out.

Decoded from base64, this nonce is 32 octets, which split in the order that the previous section explained (RFC 3310 3.2).

| Part | Octets | Value (hexadecimal) |
| --- | --- | --- |
| RAND | 1 to 16 | `dc464649d94cb0d73ec01df2b08b7a94` |
| SQN ⊕ AK of AUTN | 17 to 22 | `96563ac26839` |
| AMF of AUTN | 23 to 24 | `0000` |
| MAC of AUTN | 25 to 32 | `98b46373813f55a7` |

volte10 of the test has the K and OPc of the Compose setup (the values of test set 1, TS 35.208 4.3.1). Computing f1 and f5 from this RAND again with these keys gives a MAC equal to the one in the table. The SQN recovered from SQN ⊕ AK has SEQ 1 and IND 1. The HSS moved SEQ and IND of SQN_HE, which starts at 0, one step each, so this is the first authentication vector of this subscriber.

In the rest of `challenged`, the P-CSCF chooses its SPIs (the numbers that name the security associations) and protected ports, and adds them to the 401 in `Security-Server`. The protected server port is 5064. At the same time it puts temporary associations with IK and CK into the SA table, with the time to wait for the answer as their expiry (TS 33.203 7.2). The 401 reaches the phone over the same pair of ports 5060 as the REGISTER that went out.

### The phone checks the network and answers

With IMS AKA, the phone checks the network when it receives the 401, before it answers. This implementation's SIP Digest UE checks the network too, by the `rspauth` of the 200 OK, but only once the registration has been accepted. With IMS AKA the network is checked first, by the AUTN in the challenge, and the same step yields the RES of the answer and CK and IK, the keys of the protection with the P-CSCF.

![volte10 gets the 401, compares the MAC of the AUTN with its own computation, checks that the SQN is fresh, and computes RES, CK and IK](figures/09-volte.answer.verify.svg)

The check of the USIM is this function (TS 33.102 6.3.3).

[internal/aka/usim.go](../../../internal/aka/usim.go)

```go
func (u *USIM) Authenticate(rand RAND, autn AUTN) (Response, error) {
	m := u.secret.milenage()
	concealed, amf, mac := autn.parts()
	sqn := reveal(concealed, m.F5(rand))
	xmac := m.F1(rand, sqn.octets(), amf)
	if subtle.ConstantTimeCompare(mac[:], xmac[:]) != 1 {
		return Response{}, ErrMACFailure
	}
	if !u.fresh(sqn) {
		return Response{}, SynchronisationFailure{AUTS: newAUTS(m, rand, u.SQNMS())}
	}
	u.seqMS[sqn.IND()] = sqn.SEQ()
	res := m.F2(rand)
	return Response{RES: res[:], CK: m.F3(rand), IK: m.F4(rand)}, nil
}
```

The input is the RAND and AUTN taken out of the nonce. The function recovers the SQN that AK hides, computes the MAC again with its own K, and compares it with the MAC of the AUTN. If they match, the network knows the same K. If not, it fails with `ErrMACFailure` and the phone makes no answer. It then checks that the SQN is fresh (TS 33.102 C.2), and returns `SynchronisationFailure` if not. That failure carries an AUTS, which the phone puts into its next REGISTER. What the S-CSCF does after either failure is followed in [the next section](#when-a-challenge-or-an-offer-of-protection-is-not-accepted). Only a challenge that passes both checks moves the USIM's SQN forward and gives RES, CK and IK.

The phone takes the topmost algorithm of the 401 that it supports, here `AKAv2-SHA-256`, and names it in its Authorization (TS 24.229 5.1.1.5.1). The password of that version is made from an HMAC keyed with RES, IK and CK (RFC 4169 2.1). RFC 4169 2.1 has that HMAC use the same hash as the Digest, and gives `AKAv2-MD5` as its example. The name `AKAv2-SHA-256`, and that the S-CSCF offers it as the most preferred, come from TS 33.203 6.1.1. The algorithm value puts the hash of the Digest after the AKA version (RFC 3310 3.1), and RFC 7616 3.3 defines the Digest with SHA-256. So in this version both the HMAC and the Digest use SHA-256. The response shows that the phone holds the session keys and not RES alone. With `AKAv1-MD5` the password is RES itself and the Digest is MD5 (RFC 3310 3.3). In the standard, the phone sends what it protects from its protected client port to the P-CSCF's protected server port (TS 33.203 7.1). In the default setup without ESP, the phone does not use its protected client port, and sends the second REGISTER from its protected server port 5062 to the P-CSCF's protected server port 5064. This is a simplification of this implementation, and [No ESP by default](#no-esp-by-default) gives the reason. The phone puts its Security-Client in again and copies the Security-Server it got into `Security-Verify`, so that the P-CSCF can check that nobody on the way removed a stronger offer (RFC 3329).

The P-CSCF checks that the REGISTER came to the protected port, that the associations have the same private user identity, and that Security-Verify and Security-Client are those it kept, and forwards it with `integrity-protected="yes"` (TS 24.229 5.2.2.2). If one of them differs, it refuses with 403 or 494.

The S-CSCF checks that the algorithm the phone named is one the 401 offered, and then makes the H(A1) of that algorithm from the challenge it stored. The function that picks the H(A1), `digestHA1` (`internal/scscf/store.go`), is in the chapter [Why a UE sends REGISTER twice](registration-two-registers.md#how-sip-digest-and-ims-aka-differ). What AKA changes from SIP Digest is how the password is made.

The password is made as the phone makes it, with XRES in place of RES: XRES alone for `AKAv1-MD5`, XRES, IK and CK for `AKAv2-SHA-256`. A response for an algorithm the 401 did not offer is found wrong by `check` (`internal/scscf/scscf.go`) before any H(A1) is made. `registerAKA` treats it as any other wrong answer: it deletes the challenge, sends a SAR of AUTHENTICATION_FAILURE, and refuses with 403 (TS 24.229 5.4.1.2.3A). The S-CSCF computes the Digest with the H(A1) it made and compares it with the phone's response; if they match, it tells the HSS of the registration with a SAR (TS 24.229 5.4.1.2.2).

![The 200 OK goes back from port 5064 of the P-CSCF to port 5062 of the phone, and the associations are established](figures/09-volte.answer.ok.svg)

The 200 OK comes back over the associations, and the P-CSCF turns the temporary associations into established ones, which last as long as the registration plus 30 seconds (TS 24.229 5.2.2.2). From then on the phone sends every request to port 5064, and the only REGISTER it sends to port 5060 is the first. Re-registration and deregistration go over these associations, with no new challenge (TS 24.229 5.1.1.4.2, 5.1.1.6.2). Step 1 of TS 24.229 5.4.1.2.2 leaves it to the S-CSCF whether to authenticate a re-registration that came over the protected path again. The S-CSCF of this implementation (`reregister`) does not challenge it.

### When a challenge or an offer of protection is not accepted

A registration gets as far as the 200 OK only when the checks of the USIM, the P-CSCF and the S-CSCF all pass. Each condition that fails leads to its own result.

When the USIM returns `ErrMACFailure`, the phone sends a REGISTER with neither a response nor auts, with a new Security-Client. On `SynchronisationFailure` it sends a REGISTER with auts (TS 24.229 5.1.1.5.3, RFC 3310 3.4). Both are unprotected REGISTERs, which use no temporary associations, and their Authorization carries the nonce of the challenge (`internal/ue/aka.go`). The S-CSCF sorts an unprotected REGISTER as follows.

[internal/scscf/aka.go](../../../internal/scscf/aka.go)

```go
	if !protected {
		// 5.4.1.2.1, last paragraph: an unprotected REGISTER that names the
		// nonce of the pending challenge tells that the UE found the
		// challenge invalid. Any other one starts an initial registration,
		// even while a challenge is pending (5.4.1.2.3). The response of an
		// unprotected REGISTER does not count (5.4.1.2.1).
		if !pending || c.Nonce != ch.Nonce {
			s.challengeAKA(st, privateID, publicID, serverName, c.Algorithm, nil, false, log)
			return
		}
		if err := s.store.DeleteChallenge(ctx, privateID); err != nil {
			s.storeFailed(st, err, log)
			return
		}
		if auts, ok := c.AUTS(); ok {
			s.resynchronise(st, ch, c.Algorithm, auts, log)
			return
		}
		// TS 33.203 6.1.2.2: without auts, the UE could not authenticate
		// the network, from the MAC of the AUTN (TS 24.229 5.1.1.5.3).
		s.authenticationFailed(st, privateID, publicID, ch, "the UE found the challenge invalid", log)
		return
	}
```

`protected` says whether the `integrity-protected` that the P-CSCF wrote is `yes`. `pending` says whether the S-CSCF holds a challenge of IMS AKA for this user. An unprotected REGISTER that does not name the nonce of the pending challenge is a new initial registration, and gets a new challenge (TS 24.229 5.4.1.2.3). One that does name it says that the phone did not accept the challenge (5.4.1.2.1). The S-CSCF deletes the challenge it stored. With auts, `resynchronise` hands the RAND it stored and the AUTS to the HSS in a MAR, and the S-CSCF challenges again with a vector for which the HSS has set SQN_HE right (5.4.1.2.3A, TS 33.203 6.1.3). Without auts, the phone could not authenticate the network from the MAC of the AUTN (TS 33.203 6.1.2.2): `authenticationFailed` sends the HSS a SAR of AUTHENTICATION_FAILURE and answers 403.

For a REGISTER that came protected, the rest of the same function checks the answer. A wrong response or Call-ID gets 403 (5.4.1.2.3A). When the response is right but the nonce is not the one of the pending challenge, or the nonce count is not the expected `00000001`, `check` returns `stale`. The S-CSCF then challenges again with a 401 that carries a new nonce and `stale=true`, as the procedure of SIP Digest does (5.4.1.2.3B). The procedure of IMS AKA (5.4.1.2.3A) does not cover this case.

Before it forwards the REGISTER to the S-CSCF, the P-CSCF checks the offer of protection in `receiveSecAgree`.

| Condition | The P-CSCF answers | Basis |
| --- | --- | --- |
| No Security-Client, or none with a usable mechanism | 494 | TS 24.229 5.2.2.2 items 2 a, 3 a and 3 b |
| No algorithm in common with the phone | 494 | TS 33.203 7.3.2.1 |
| Came to the protected port, but the phone has no associations | 403 | Item 1 of the port list in TS 33.203 7.1 says that the protected ports take no unprotected message. Refusing it with 403 is this implementation's choice |
| With ESP, came from a port that is not a protected port of the phone (port-c or port-s) in the associations | 403 | TS 33.203 7.1 rules 1 and 4 |
| The private user identity of the associations is not that of the REGISTER | 403 | TS 24.229 5.2.2.2 item 3 c |
| Over temporary associations, Security-Verify or Security-Client differs from what the P-CSCF kept | 494 | TS 24.229 5.2.2.2 item 3 a, TS 33.203 Annex H |

A 494 carries the list of mechanisms that the P-CSCF supports in Security-Server (RFC 3329 2.3.1). In every case the REGISTER does not reach the S-CSCF.

### The identities of a phone without an ISIM

The card of volte10 has a USIM and no ISIM. The USIM holds the IMSI and the keys, but no IMS identity, so the phone makes its identities from the IMSI (TS 24.229 5.1.1.1A, TS 23.003 13.2, 13.3, 13.4B).

| Identity | Value | Where it shows |
| --- | --- | --- |
| Private user identity | `001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | The `username` of Authorization, and the User-Name of Cx |
| Temporary public user identity | `sip:001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | From and To of the REGISTER, and the Public-Identity of Cx |
| Default public user identity | `sip:+12025550110@ims.mnc001.mcc001.3gppnetwork.org` | The first P-Associated-URI of the 200 OK, and From and P-Asserted-Identity after it |

The temporary public user identity holds the IMSI, so the HSS of this network bars it. The S-CSCF lists in the P-Associated-URI of the 200 OK only the identities that are not barred, the default one first (TS 24.229 5.4.1.2.2F). The phone keeps the first as its default identity and uses it as the From of its calls and short messages. So the IMSI shows in no request but the REGISTER.

### No ESP by default

The standard protects the messages after the 401 with IPsec ESP, with keys derived from IK and CK (TS 33.203 7.1). By default this setup agrees on the associations, keeps them, and uses the protected ports, but puts no ESP on the signalling, so that the SIP of a registered VoLTE phone reads in the captures too. IMS AKA without protection is not in the standard: it is a simplification of this implementation. So, by default, the protected client ports (`port-c`) are agreed on but never used, and the P-CSCF takes a message as protected because it came to the protected server port.

The setup in `deploy/esp` puts ESP between the UE and the P-CSCF. It protects the integrity with the algorithm the two ends agreed on, and encrypts with null (`ealg=null`). TS 33.203 6.3 asks for the integrity protection of ESP in every case, and confidentiality only when the P-CSCF's policy asks for it (6.2), so this is a form a real network can run. As the encryption is null, the SIP in the captures reads in this setup too. How to read it, and how the associations in the kernel look, is in ["The same agreement with ESP"](../../guide/en/volte.md#the-same-agreement-with-esp) of the guide.

With `deploy/esp/encryption.yaml` on top of it, the P-CSCF's policy asks for confidentiality, and ESP encrypts too, with AES-CBC. The P-CSCF offers `ealg=aes-cbc` before `ealg=null`, and selects AES-CBC for a phone that offers aes-cbc too (TS 33.203 7.2). The phones' settings do not change: a phone that sets up ESP offers the encryption algorithms it supports from the start. In the capture, the only things left readable between a phone and the P-CSCF are the first REGISTER and its 401. The keys are not in the capture, so Wireshark decrypts with the keys that the P-CSCF writes to a file. How is in ["The signalling encrypted"](../../guide/en/volte.md#the-signalling-encrypted) of the guide.

## How does the network secure the quality of the voice, and what happens when it is lost

A bearer is the unit by which the packet core controls quality, and it is the IMS side that asks for the dedicated bearer of the voice. That split is explained in [The path from a phone to the other end](network-layers.md#a-bearer-is-a-path-of-a-given-quality). This part follows, condition by condition, when the P-CSCF asks the PCRF, when the network sets up a bearer, when the callee rings, and when the network ends the call.

### The Rx session that watches the signalling path

The P-CSCF is the application function (AF) of policy and charging control; the PCRF decides what the access network carries (TS 29.214 clause 4). Once a registration succeeds, the P-CSCF sends an AAR over Rx and asks the PCRF to tell it when the phone loses its signalling bearer (TS 29.214 A.4). It has one Media-Component-Description, number 0, with `Flow-Usage` AF_SIGNALLING. The PCRF finds the phone's IP-CAN session by `Framed-IP-Address` and binds the two.

![After the registration of ue2, a softphone that did not attach, the PCRF answers the AAR with IP-CAN_SESSION_NOT_AVAILABLE](figures/09-volte.signalling-path.notfound.svg)

The P-CSCF sends the same AAR for a softphone that did not attach. The PCRF has no PDN connection for that address and answers 5065 (IP-CAN_SESSION_NOT_AVAILABLE). The P-CSCF does not treat that answer as a failure: it serves the phone without policy control. The registration succeeds, and the calls of that phone get no AAR. That is why every capture of a softphone's registration shows this AAR and its 5065.

### The AAR for the media of a call

In a call, the P-CSCF of each side sends an AAR once it sees the SDP answer (TS 29.214 A.1). The callee's P-CSCF gets the answer in the 183 from volte12, the caller's in the same 183 on its way to volte10. One call makes one Rx session for the media on each side, apart from the sessions of the signalling path.

[internal/pcscf/setup.go](../../../internal/pcscf/setup.go)

```go
func (s *setup) authorize(answer []byte) error {
	if s.p.policy == nil || bytes.Equal(answer, s.authorized) {
		return nil
	}
	// The P-CSCF subscribes to the signalling path after its 200 to the
	// REGISTER (watchSignallingPath), so the INVITE of a UE that calls at
	// once, and even the answer of a call to a UE that has just
	// registered, can come before the PCRF has answered. The answer comes
	// back through the callee, so the registration is read as it is now,
	// not as it was when the INVITE came.
	a, ok, err := s.p.store.Association(context.Background(), s.ue.Source)
	if err != nil {
		return storeError(err)
	}
	if !ok || (a.SignallingSession == "" && !a.signallingPathPending(time.Now())) {
		return nil
	}
	session, err := s.p.policy.AuthorizeMedia(context.Background(), policy.MediaRequest{
		Session:       s.session,
		UE:            s.ue.Source.Addr.Addr(),
		SDP:           policy.OfferAnswer{Offer: s.offered, Answer: answer, UEOffered: !s.toUE()},
		ApplicationID: s.communicationService(),
		Subscribe:     mediaEvents,
	})
	if errors.Is(err, policy.ErrIPCANSessionNotAvailable) && a.SignallingSession == "" {
		s.log.Info("the PCRF knows no IP-CAN session for the UE, the call goes on without policy control")
		return nil
	}
	if err != nil {
		s.log.Warn("the network has no resources for the media", "error", err.Error())
		return fmt.Errorf("%w: %w", errResources, err)
	}
	s.log.Info("media authorised", "policy_session", string(session))
	s.session, s.authorized = session, answer
	return nil
}
```

The input `answer` is the SDP answer as the phone sees it. The first condition does nothing for an answer that was authorised already: the same answer comes again in the 2xx after an unreliable 183, and in each retransmission of the 2xx. Next it reads what the registration knows of its signalling path. With a policy session, `AuthorizeMedia` sends the AAR with the offer and the answer, the phone's address, and the events to be told about (the loss of a bearer, its release, and a failed allocation). If the PCRF refuses, `authorize` returns `errResources` and the P-CSCF ends the call there: it answers the INVITE with 500 (on the caller's side with a Reason that says the media bearer or QoS was lost, TS 24.229 5.2.7.2, 7.2A.18.12.2) and sends a CANCEL onward. With no policy session and no answer awaited, this implementation leaves out policy control: `authorize` returns at its second condition.

Between the two is a registration whose subscription is still pending: the P-CSCF has sent its 200 to the REGISTER and the AAR of the signalling path, and the AAA has not come yet. The P-CSCF records in the registration until when that answer may still come (`SignallingPathPendingUntil`): the time at which it stops waiting for the answer to this AAR. A time rather than a flag ends by itself, also when no answer is ever written, as when the P-CSCF that sent the AAR stops before the AAA comes. A call can reach a phone that has just registered in that time, and the phone can answer it in its 183. The P-CSCF cannot tell yet whether the phone came through the EPC, so it sends the AAR for the media all the same. The PCRF binds it to the phone's IP-CAN session, or answers 5065 (IP-CAN_SESSION_NOT_AVAILABLE) for a phone that did not attach, and the call then goes on without policy control. Were the AAR left out here, the callee would get no voice bearer, its resources would never be ready, and it would never ring.

A registration with no policy session and no answer awaited is no proof that the phone did not come through the EPC. The session of a registration can end up empty by several ways. When the PCRF answers 5065, the P-CSCF learns that the PCRF knows no IP-CAN session for the phone, as for a softphone on the host, which does not come through the EPC. The session is empty as well when the PCRF answers with another error, when no answer comes by `SignallingPathPendingUntil`, when the P-CSCF could not write the outcome into the registration, and when the session ended because the phone lost its signalling bearer (`watchSignallingPath` in `internal/pcscf/policy.go` and `signallingPathLost` in `internal/pcscf/release.go`). `authorize` does not tell these apart and leaves out policy control for each: a failure or a slow answer of the PCRF also lets the call go on without policy control. How the P-CSCF should behave on such a failure is a design question apart from this one.

The content of the AAR comes from the SDP (TS 29.213 6.2). In the callee's AAR, one `Flow-Description` is `permit in 17 from 172.28.0.121 to 172.28.0.50 40004`: the other end of the media is the relay, not the other phone. `Max-Requested-Bandwidth-UL` and `-DL` are 80000 and 41000 from b=AS, in bit/s, and `Flow-Status` is `ENABLED` from sendrecv. On hold, the caller's `Flow-Status` becomes `ENABLED-UPLINK` and the callee's `ENABLED-DOWNLINK`. Only the callee's P-CSCF sends `AF-Application-Identifier`, which is a simplification: the caller's would take it from Feature-Caps, and no node writes that.

### The order of the AAA and the bearer

The PCRF authorises the voice with QCI 1, and the EPC stub sets up a dedicated bearer. The order of the two is fixed.

![On the callee's side the AAR gets its AAA and then the stub sets up the callee's voice bearer; next, on the caller's side, the AAR gets its AAA and the stub sets up the caller's bearer. The P-CSCF passes the 183 on to the caller once the caller's AAA is back, without waiting for the bearer](figures/09-volte.media.forward.svg)

[internal/epc/pcrf.go](../../../internal/epc/pcrf.go)

```go
	// TS 29.214 4.4.1: the AAA goes before, or in parallel with, the
	// provisioning of the PCC rules, which here is the bearer for the UE.
	e.node.AfterAnswer(request, func() { e.carryOut(context.Background(), fx) })
	return answer(diameter.Base(diameter.DiameterSuccess))
```

The PCRF returns the AAA first, and runs `carryOut`, which sets up the bearer, after the answer has gone. TS 29.214 4.4.1 has the AAA go before the provisioning of the PCC rules, or in parallel with it. On the P-CSCF's side, `authorize` returns once the AAA has come, and the 183 goes on only after that. The P-CSCF waits for the AAA only, not for the bearer, so either the news of the bearer or the 183 may reach the calling phone first.

The bearer reaches the phone on the event stream. EPS bearer 6 is the voice bearer, and its `linked_eps_bearer_identity` is the default bearer, 5. Its traffic flow template (TFT) has four packet filters, for RTP and RTCP up and down between the phone and the relay. Once the phone has the bearer, it takes the resources of its own segment as reserved (TS 24.229 L.2.2.5.1B, IR.92 2.4.3.1).

In a call to ue2, which did not attach, the side of ue2 has no Rx session for its signalling path, so `authorize` returns at its second condition: only volte10's side has an AAR for the call. ue2 knows PCMU only, so its answer is `RTP/AVP 0 101` and the VoLTE phone speaks PCMU.

### No ringing until the resources are there

If the callee rings before the voice has a path, the user who answers hears nothing. Preconditions (RFC 3312) have each side show the state of its resources in the SDP, and the callee alert only once the mandatory ones are met. IR.92 2.4.1 asks for them, with UPDATE for the update of the status.

| SDP | Sent by | `curr` local | `curr` remote | `des` strength (local, remote) | `conf` |
| --- | --- | --- | --- | --- | --- |
| INVITE | volte10 | none | none | mandatory, optional | |
| 183 | volte12 | none | none | mandatory, mandatory | remote |
| UPDATE | volte10 | sendrecv | none | mandatory, mandatory | |
| 200 to the UPDATE | volte12 | sendrecv | sendrecv | mandatory, mandatory | |

The values are those of the side that sent the SDP. Each phone uses the segmented status type, which reserves its own segment only (TS 24.229 6.1.2).

The values of the table can be followed in the record that the tests compare with the messages the UEs send and receive. In the record, UE 1 is volte10 and UE 2 is volte12. Lines not read here are left out with `…`. First comes the INVITE that volte10 sent.

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
INVITE tel:+12025550112 SIP/2.0
…
Supported: 100rel, timer, 199, precondition, replaces
…
a=curr:qos local none
a=curr:qos remote none
a=des:qos mandatory local sendrecv
a=des:qos optional remote sendrecv
```

volte10 has not reserved its own segment (local) yet, so it writes `none`, and makes that segment `mandatory`. volte12's segment (remote) is `optional`. volte12 returns the answer to this offer in the 183.

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 183 Session Progress
…
Require: precondition
Content-Type: application/sdp
Require: 100rel
RSeq: 154347424
…
a=curr:qos local none
a=curr:qos remote none
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
a=conf:qos remote sendrecv
```

`local` and `remote` in an SDP name the segments as seen from the side that wrote it (RFC 3312 4). Between an offer and its answer, the same segment takes the opposite name (RFC 3312 5.2). So `remote` in volte12's 183 is volte10's segment. volte12 raises the strength of that segment from `optional` to `mandatory`: an answer may raise a strength, and must not lower one (RFC 3312 5.2). The last line, `a=conf:qos remote sendrecv`, asks to be told once the resources of volte10's segment are there in both directions, sending and receiving (RFC 3312 7). A terminating phone asks for this confirmation when it answers an offer whose originating side showed its own segment as not met (TS 24.229 6.1.3). volte10's INVITE had `a=curr:qos local none`, so volte12 adds the `conf`.

Once volte10 gets its voice bearer, it takes its own segment as met. After the 200 to the PRACK of the 183 comes back, volte10 sends an UPDATE.

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
UPDATE sip:6935c182-21cf-85c6-ac40-ce069ac5613a@172.28.0.121:5062 SIP/2.0
…
CSeq: 3 UPDATE
…
Require: precondition
…
a=curr:qos local sendrecv
a=curr:qos remote none
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
```

The segment that volte12 called `remote` in the 183 is `local` as seen from volte10. So what volte12 asked to be told is the line `a=curr:qos local sendrecv` of the UPDATE. The side that reaches the asked state must report the current state in a new offer (RFC 3312 7). The answer to the offer of the INVITE came in a reliable 183, so volte10 can send the new offer in an UPDATE even before the INVITE transaction ends (RFC 3311 5.1). `a=curr:qos remote none` repeats the state that volte12 showed for its own segment in the 183.

![volte10 gets its dedicated bearer, sets local in its table to sendrecv, and sends an UPDATE with curr:qos local sendrecv through the P-CSCF to volte12](figures/09-volte.precondition.update.svg)

volte12 returns the answer in the 200 OK to the UPDATE.

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 200 OK
…
CSeq: 3 UPDATE
…
Require: precondition
…
a=curr:qos local sendrecv
a=curr:qos remote sendrecv
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
```

In this answer too `local` and `remote` swap, and volte12's `remote` is volte10's segment, which the UPDATE reported as `sendrecv`. `local` is volte12's own segment, and in the 200 of the record it is `sendrecv` as well. Both `a=des` lines are `mandatory`, so, seen from volte12, every mandatory row is met, and volte12 may alert its user (RFC 3312 6).

The option tag `precondition` goes in different header fields in different messages. volte10's INVITE puts it in Supported only; volte12's 183, volte10's UPDATE and volte12's 200 to the UPDATE carry `Require: precondition`. RFC 3312 11 asks a side that sends an offer with a `mandatory` strength to put the tag in Require. volte10's INVITE has `a=des:qos mandatory local sendrecv`, so under RFC 3312 alone it would go in Require. TS 24.229 5.1.3.1, on the other hand, has an IMS phone show preconditions in the Supported of the initial INVITE and keep them out of Require. When an INVITE has `precondition` in Supported or Require and the terminating phone uses preconditions, the phone puts `Require: precondition` in the responses with SDP to that INVITE, and in the responses to requests with SDP that it gets in the same dialog (TS 24.229 5.1.4.1). The 183 and the 200 to the UPDATE are of this kind. When a response with SDP has `Require: precondition`, the originating phone puts it in the requests with SDP that it sends in the same dialog (TS 24.229 5.1.3.1). The UPDATE is of this kind.

A call between softphones uses preconditions too. But the callee's 183 has no `conf` line, and the caller sends no UPDATE: the softphone's INVITE already has `a=curr:qos local sendrecv` in the offer, so there is nothing to wait for. Here is the 183 that UE 2 sent, from the record of the softphones.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 183 Session Progress
…
a=curr:qos local sendrecv
a=curr:qos remote sendrecv
a=des:qos mandatory local sendrecv
a=des:qos mandatory remote sendrecv
```

The caller showed its own segment as met, so the callee asks for no confirmation, and every mandatory row is met when it sends the 183. The callee returns the 180 as soon as the PRACK of the 183 arrives.

![With the 200 to the UPDATE both segments are met; the callee finds every mandatory precondition met and returns 180](figures/09-volte.precondition.alert.svg)

Whether the callee may ring is decided by this function of the precondition table (RFC 3312 clause 6).

[internal/precondition/table.go](../../../internal/precondition/table.go)

```go
func (t *Table) Met() bool {
	for _, r := range t.rows {
		if r.Strength == Mandatory && !r.Current {
			return false
		}
	}
	return true
}
```

A row of the table is a segment (local or remote) and a direction (send or recv). One row that is mandatory and has no resources yet (`Current` false) makes it false. The called phone sends no 180 and does not alert its user until it is true. So, seen from the callee, the 180 always comes after the 200 to the UPDATE. At the caller, the 180 may arrive before the 200 to the UPDATE: the P-CSCF holds that 200 while it sends the AAR of the new answer.

The 200 (INVITE) has no SDP: the answer came in the reliable 183.

### Speaking AMR-WB

The offer of a VoLTE phone lists AMR-WB first and AMR next, each in the two payload formats of RFC 4867. Here is the offer that volte10 puts in the INVITE, from the same record as in the previous section. The port of `m=` changes from run to run.

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
INVITE tel:+12025550112 SIP/2.0
…
m=audio 46524 RTP/AVP 96 97 98 99 0 100 101
b=AS:80
…
a=rtpmap:96 AMR-WB/16000/1
a=fmtp:96 mode-change-capability=2; max-red=0
a=rtpmap:97 AMR-WB/16000/1
a=fmtp:97 mode-change-capability=2; max-red=0; octet-align=1
a=rtpmap:98 AMR/8000/1
a=fmtp:98 mode-change-capability=2; max-red=0
a=rtpmap:99 AMR/8000/1
a=fmtp:99 mode-change-capability=2; max-red=0; octet-align=1
a=rtpmap:0 PCMU/8000
a=rtpmap:100 telephone-event/16000
a=fmtp:100 0-15
a=rtpmap:101 telephone-event/8000
a=fmtp:101 0-15
```

The numbers of `m=` come in order of preference (RFC 3264 5.1). For each number, `a=rtpmap` gives the encoding name and clock rate, and `a=fmtp` the parameters of that format (RFC 8866 6.6, 6.15). 96 and 97 are both AMR-WB, and differ only in `octet-align=1`: 96, without `octet-align`, is bandwidth-efficient, and 97 is octet-aligned (RFC 4867 8.2). 98 and 99 are the same pair for AMR. Bandwidth-efficient goes before octet-aligned because IR.92 3.2.5 has the caller prefer it. There is no mode-set, so every mode may be used (IR.92 2.4.3.2). PCMU (0) stays, so that the phone can talk to a softphone that knows PCMU only. There is one telephone-event for each clock rate of the voice codecs: 100 at 16000 Hz and 101 at 8000 Hz (TS 24.229 6.1.1).

Keeping PCMU makes b=AS the value for PCMU, 80. TS 29.213 6.2, Table 6.2.1, takes the b=AS of an SDP that goes from the phone to the network for the downlink, and that of an SDP that goes from the network to the phone for the uplink. So this 80 is the downlink bandwidth in the caller's AAR and the uplink bandwidth in the callee's AAR.

volte12 puts this answer in the 183.

[internal/ue/testdata/messages/volte.txt](../../../internal/ue/testdata/messages/volte.txt)

```text
SIP/2.0 183 Session Progress
…
m=audio 36010 RTP/AVP 96 100
b=AS:41
…
a=rtpmap:96 AMR-WB/16000/1
a=fmtp:96 mode-change-capability=2; max-red=0
a=rtpmap:100 telephone-event/16000
a=fmtp:100 0-15
```

Of the seven numbers, two stay in the answer: 96 and 100.

![Of the seven numbers of volte10's offer, volte12's answer keeps two with the same numbers: 96, AMR-WB in bandwidth-efficient mode, and 100, telephone-event at 16000 Hz](illustrations/volte-codec-answer.svg)

- 96: volte12 takes the first voice codec of the offer, in the offer's order, that it can use, and answers with the offer's number for it (RFC 3264 6.1). The terminating UE chooses exactly one voice codec for each media line (TS 24.229 6.1.3).
- The `a=fmtp` of 96: `octet-align` goes back unmodified from the offer, so 96 in the answer is bandwidth-efficient too (RFC 4867 8.3.1). The b=AS becomes 41, the value for AMR-WB.
- 100: TS 24.229 6.1.3 lets the UE add the in-band DTMF codec to the codec it chose. This phone keeps 100, at the 16000 Hz of the chosen AMR-WB. 101, at 8000 Hz, goes with AMR and PCMU at 8000 Hz.

This UE neither encodes nor decodes AMR. It sends frames prepared in the storage format of RFC 4867 clause 5, one 20 ms frame per packet. So it cannot follow the CMR, in which the receiving side asks the sending side for a codec mode. That is one of the simplifications. RTCP goes on the port above RTP (RFC 3550 11, IR.92 3.2.4), and DTMF as telephone-events (RFC 4733).

### When the network takes the bearer, the P-CSCF ends the call

A softphone's call ended only with a BYE of a phone. In VoLTE the network side ends the call when the network loses the resources (TS 24.229 5.2.8.1.2, IR.92 2.4.2.3).

![The network takes the voice bearer down, the PCRF ends the Rx session with an ASR, and the P-CSCF builds BYEs from the dialog it saved and sends them to the other side and to volte10](figures/09-volte.release.ue.svg)

The stub deactivates the EPS bearer context as the network does when the radio is lost (TS 24.301 6.4.4.2). The voice bearer carried all the media of the session, so the PCRF does not report the lost flows with an RAR: it ends the whole Rx session with an ASR (TS 29.214 4.4.6.1, 4.4.6.2), with `Abort-Cause` BEARER_RELEASED. The P-CSCF answers with an ASA, ends the session with an STR, and releases the call itself. volte10 sends no BYE of its own.

When the dialog is confirmed, the P-CSCF sends two BYEs with this function.

[internal/pcscf/release.go](../../../internal/pcscf/release.go)

```go
func (p *PCSCF) sendBYEs(d Dialog, log *slog.Logger) {
	toRemote := p.sendBYE(releaseBYE(d, d.remote(), d.ue()), "the other party", log)
	toUE := p.sendBYE(releaseBYE(d, d.ue(), d.remote()), "the served UE", log)
	go func() {
		logAnswer(toRemote, "the other party", log)
		logAnswer(toUE, "the served UE", log)
		p.endDialog(d.Key, d, log)
	}()
}
```

The BYEs are built from the Contact, the tags, the CSeq and the route of the dialog that the P-CSCF saved in its `Store`. The first goes to the other side in the name of the served phone; that is the BYE the standard asks for. The second goes to the served phone in the name of the other side. This implementation adds it, and the code says so with a `SIMPLIFIED:` note: a phone that lost only its voice bearer still has its signalling path, and without a BYE it would stay in a call that the network has ended. Both BYEs carry `Reason: SIP;cause=503;text="Service Unavailable"`. Once both have their answers, the P-CSCF deletes the dialog. While the ACK for the 2xx has not yet passed the P-CSCF, the BYEs wait for it, for 64×T1 at most (RFC 3261 13.3.1.4, 15): a BYE in the callee's name that overtook the 2xx would get a 481 from the caller, which has no dialog yet, and the caller would stay in the call.

When the voice bearer is lost before the call is answered, the P-CSCF gives up the INVITE: it answers the INVITE with 500 and cancels it towards the callee. TS 24.229 5.2.8.1.1 asks for both steps when the resources for the media are gone, whichever side the P-CSCF serves. It splits them by side only when the signalling bearer is lost: then the P-CSCF of the calling user sends the CANCEL, and the P-CSCF of the called user answers with 500. The P-CSCF of this implementation keeps no index of the dialogs by phone, so it does not look for the calls of a phone that lost its signalling bearer itself. The PCRF ends the Rx session of each call too (TS 29.214 4.4.6.1), and the P-CSCF releases each call on that news. This is a simplification with a `SIMPLIFIED:` note as well. In a call that ends with an ordinary BYE, the P-CSCF of each side ends its Rx session with an STR, with `Termination-Cause` DIAMETER_LOGOUT (TS 29.214 4.4.4).

The standard has the P-CSCF wait, for a time the operator sets, for a SIP message that removes the media whose resources are gone, and release only then (TS 24.229 5.2.8.1.1, 5.2.8.1.2 item 1). A call here has one audio stream, so the P-CSCF releases at once. This too is a simplification with a `SIMPLIFIED:` note.

## Conditions and results

| Condition | The function that decides | What changes | Result | Basis |
| --- | --- | --- | --- | --- |
| The PCO of ATTACH ACCEPT lists P-CSCF addresses | The UE simulator (`cmd/ue/main.go`) | It takes the first address and drops the rest | The first REGISTER goes to port 5060 of that address | TS 24.229 L.2.2.1 |
| The PDN address is not the address the P-CSCF sees | The same | — | The phone stops | An assumption of this setup |
| `integrity-protected` of the REGISTER is `no` or `yes` | `register` of the S-CSCF | — | It goes to `registerAKA`; an initial one asks in a MAR for one vector of `Digest-AKAv1-MD5` | TS 24.229 5.4.1.1, TS 29.229 6.3.9 |
| Authorization names no algorithm | `akaAlgorithms` | RAND, XRES, IK and CK are stored as the challenge | The 401 has two WWW-Authenticate, `AKAv2-SHA-256` then `AKAv1-MD5` | TS 33.203 6.1.1 |
| Authorization names an algorithm | The same | The same | That one alone | TS 24.229 5.4.1.2.1A |
| The 401 has `ik` and `ck` | `challenged` of the P-CSCF | Temporary associations go into the SA table | The keys are taken out, a Security-Server is added, and the 401 goes to the phone | TS 24.229 5.2.2.2, TS 33.203 7.2 |
| The 401 has no `ik` and `ck` | The same | — | 500 to the phone | This implementation's choice |
| The MAC of the AUTN does not match | `USIM.Authenticate` | The USIM's SQN does not move | The phone sends a REGISTER with neither a response nor auts; the S-CSCF sends a SAR of AUTHENTICATION_FAILURE and answers 403 | TS 33.102 6.3.3, TS 24.229 5.1.1.5.3, TS 33.203 6.1.2.2 |
| The SQN is stale | `USIM.Authenticate` and `resynchronise` | The S-CSCF deletes the challenge, and the HSS sets SQN_HE right | A REGISTER with auts; the S-CSCF hands RAND and AUTS over in a MAR and challenges again | TS 33.102 C.2, TS 24.229 5.4.1.2.3A, TS 33.203 6.1.3 |
| The offers of protection disagree | `receiveSecAgree` of the P-CSCF | — | 403 or 494; the REGISTER does not reach the S-CSCF | TS 24.229 5.2.2.2, TS 33.203 7.1, 7.3.2.1 |
| The response or the Call-ID is wrong | `registerAKA` | The challenge is deleted | A SAR of AUTHENTICATION_FAILURE and 403 | TS 24.229 5.4.1.2.3A |
| A response for an algorithm the 401 did not offer | `check` and `registerAKA` | The challenge is deleted | A SAR of AUTHENTICATION_FAILURE, and 403 | TS 24.229 5.4.1.2.3A |
| The response matches | `registerAKA` and `accept` | The registration is stored, and the P-CSCF establishes the associations (registration plus 30 seconds) | A SAR, then 200 OK | TS 24.229 5.4.1.2.2, 5.2.2.2 |
| A re-registration over established associations | `reregister` | The registration's expiry moves on | 200 OK with no challenge | TS 24.229 5.4.1.2.2 step 1 |
| A registration has succeeded | `watchSignallingPath` of the P-CSCF | It records until when it waits for the answer (`SignallingPathPendingUntil`) | An AAR with AF_SIGNALLING | TS 29.214 A.4 |
| The PCRF answers that AAR with 5065 | The same | The registration's Rx session is empty | The registration succeeds, and the phone is served without policy control | This implementation's choice |
| An answer comes, and the registration has an Rx session or awaits one | `setup.authorize` | The authorised answer and the session are kept | An AAR for the media; the 183 goes on after the AAA | TS 29.214 A.1, TS 29.213 6.2 |
| 5065 to the AAR of a registration that awaits its answer | The same | — | The call goes on without policy control | This implementation's choice |
| The registration has no Rx session and awaits none | The same | — | No AAR | This implementation's choice |
| The PCRF refuses the AAR for the media | The same (`errResources`) | — | 500 to the INVITE, a CANCEL onward | TS 24.229 5.2.7.2, 7.2A.18.12.2 |
| The PCRF authorises the media | The PCRF (`internal/epc/pcrf.go`) | After the AAA, `carryOut` sets up the bearer | The AAA, then EPS bearer 6 with QCI 1 | TS 29.214 4.4.1 |
| A mandatory row has no resources yet | `Table.Met` | — | No 180 | RFC 3312 6 |
| Every mandatory row is met | The same | — | 180, and the phone alerts | RFC 3312 6 |
| The voice bearer is lost after the dialog is confirmed | `PolicyEvent` and `sendBYEs` of the P-CSCF | The dialog is deleted once both BYEs have answers | ASA and STR, and BYEs with `Reason: SIP;cause=503` to both sides | TS 29.214 4.4.6.1, 4.4.6.2, TS 24.229 5.2.8.1.2 |
| The voice bearer is lost before the answer | `PolicyEvent` of the P-CSCF | — | 500 to the INVITE, a CANCEL towards the callee | TS 24.229 5.2.8.1.1 |
| The phone loses its signalling bearer | `signallingPathLost` of the P-CSCF | The registration's Rx session is emptied, and a mark refuses requests to the phone until it registers again | 500 to requests to the phone. Each call is left to the news that the PCRF ends its Rx session | TS 29.214 4.4.6.1, TS 24.229 5.2.6.4.3 item 1, a simplification of this implementation |
| A phone ends the call with a BYE | The P-CSCF | The Rx session ends | An STR with DIAMETER_LOGOUT | TS 29.214 4.4.4 |

## What the standard fixes and what this implementation chose

| Item | The standard | This implementation |
| --- | --- | --- |
| Discovery of the P-CSCF | TS 24.229 L.2.2.1 lists the methods, and IR.92 4.5 asks for method II, in the PCO. The first of the list is the most preferred | Takes it from the PCO and uses only the first. After a failed registration it registers through the same P-CSCF again (a simplification) |
| The algorithms of the 401 | TS 33.203 6.1.1 puts `AKAv2-SHA-256` first. A REGISTER that names an algorithm gets that one (TS 24.229 5.4.1.2.1A) | Two when none is named, that one when one is |
| A 401 without the keys | TS 24.229 5.2.2.2 item 2 sends it to the phone only once the keys are removed, and names no response to send instead | 500 |
| A protected re-registration | Step 1 of TS 24.229 5.4.1.2.2 leaves it to the S-CSCF whether to authenticate again | No new challenge |
| Protection of SIP | TS 33.203 7.1 protects it with ESP: integrity in every case (6.3), confidentiality when the P-CSCF's policy asks for it (6.2) | None by default (a simplification). `deploy/esp` encrypts with null, and `encryption.yaml` on top of it with AES-CBC |
| The PCRF knows no IP-CAN session of the phone (5065) | — | Registration and calls go on without policy control |
| A call to a registration that awaits the answer to the AAR of its signalling path | — | It sends the AAR for the media, and the PCRF's answer decides |
| The order of the AAA and the bearer | TS 29.214 4.4.1 has the AAA go before the provisioning of the PCC rules, or in parallel with it | The AAA first, then the bearer |
| Loss of the signalling bearer | TS 24.229 5.2.8.1.1 and 5.2.8.1.2 item 2 cancel or release every session of the phone. Before the answer, the P-CSCF of the calling user sends the CANCEL and the P-CSCF of the called user answers 500 | No index of the dialogs by phone; each call is left to the news that the PCRF ends its Rx session (a simplification) |
| Release when resources are lost | TS 24.229 5.2.8.1.1 and 5.2.8.1.2 wait for a SIP message for a time the operator sets. The BYE goes to the other side | Releases at once, and sends a BYE to the served phone too (a simplification) |
| The order of the codecs | IR.92 3.2.5 has the caller prefer bandwidth-efficient; no mode-set (2.4.3.2) | As the standard, with PCMU kept last so that the phone can talk to a softphone |

## What this project simplifies

The main simplifications that touch this chapter. Each of them has a `SIMPLIFIED:` comment in the code.

| Where | What is left out | Why |
| --- | --- | --- |
| EPC stub | No NAS encoding, S1-AP, radio, GTP-U, Gx or authentication of the attach. A bearer is a record, and no QoS is enforced | What is read is the procedure, not the encoding. The PCRF and the PDN GW are in one node |
| PCRF | Audio only, with QCI 1. No DRA, which sends the Diameter of one UE to the same PCRF when there are several PCRFs | A call of this network has one audio stream |
| P-CSCF and UE | No ESP by default (the setup in `deploy/esp` has it) | So that the captures read |
| UE | Uses only the first P-CSCF of the list in the PCO | In every setup the stub gives one address |
| P-CSCF | Releases at once when a bearer is lost, and sends a BYE to the served phone too | A call has one audio stream. Without the BYE the phone would stay in the call |
| UE and AMR | The CMR and the mode-set are not followed | The UE cannot encode |

## What the tests check

The explanation in this chapter was checked against the following code and tests. Each test was run and passes as a Go test of this repository. The functions that decide are those in the column of the table of conditions and results; the main ones are `USIM.Authenticate`, `registerAKA`, `challenged`, `setup.authorize`, `Table.Met` and `sendBYEs`.

- `TestVoLTECallOverTheEPCStub` in `internal/ue/volte_epc_test.go`. Both phones attach to the EPC stub, the P-CSCF has the PCRF authorise the media of each side from the answer in the 183, the stub sets up a voice bearer for each phone, the caller reports its reservation in an UPDATE, and the callee alerts. It also checks that the caller's signalling goes INVITE, 183, PRACK, UPDATE, 180, 200, ACK, BYE in that order.
- `TestNetworkEndsTheCallWhenItTakesTheBearer` in `internal/ue/volte_epc_test.go`. When the stub releases the caller's voice bearer, the PCRF tells the P-CSCF, and the P-CSCF ends the call with a BYE to each side.
- `TestCallReachesAUEWhoseSubscriptionIsUnanswered` in `internal/ue/volte_epc_test.go`. A call that reaches the callee before the answer to the AAR of its signalling path has reached the P-CSCF still has the P-CSCF ask for the callee's media; the stub sets up the voice bearer, the callee alerts once both sides have their resources, and the call is answered.
- `TestIMSAKAThroughTheWholeIMS` in `internal/ue/aka_ims_test.go`. Through every node, a phone whose USIM is ahead of the HSS registers after one re-synchronisation, then calls and sends a short message, all over the protected server port.
- `TestRegistrationWithIMSAKA`, `TestIMSAKAResynchronisation` and `TestIMSAKANetworkAuthenticationFailure` in `internal/scscf/aka_test.go`. The S-CSCF challenges with RAND and AUTN and with IK and CK for the P-CSCF and checks the answer against XRES; it challenges again with the AUTS; and it answers 403 to a phone that could not authenticate the network.
- `TestIMSAKAOfferedAlgorithms` and `TestIMSAKAAcceptsTheAlgorithmTheUEChose` in `internal/scscf/aka_test.go`. The 401 to a REGISTER that names no algorithm offers two challenges, `AKAv2-SHA-256` then `AKAv1-MD5`, with the same nonce and with `ik` and `ck`; a REGISTER that names an algorithm is offered that one alone; and the answer of either version that the phone chose is accepted.
- `TestIMSAKAAnswersWithAKAv2` in `internal/ue/aka_ims_test.go`. The first REGISTER has no algorithm, and the phone chooses `AKAv2-SHA-256` and answers with a SHA-256 response of 64 hex digits.
- `TestIMSAKASecurityAgreement` in `internal/pcscf/secagree_test.go`. The Security-Client stays at the P-CSCF, the 401 loses `ik` and `ck` and gains Security-Server, and the answer that comes protected goes on with `integrity-protected="yes"`.
- `TestUSIMAcceptsTheNetworksVector` and `TestResynchronisation` in `internal/aka/aka_test.go`. The USIM accepts the network's vector and gives the same RES and keys, and an SQN out of step is set right with the AUTS.
- `TestAKAv2DigestPasswordFromTestSet1` in `internal/aka/digest_test.go`. The password of AKAv2-SHA-256 is made from the RES, IK and CK of a vector of the TS 35.208 test data as RFC 4169 2.1 says, with SHA-256 as the hash.
- `TestESPConfidentialityPolicy` and `TestESPKeysForWireshark` in `internal/pcscf/esp_test.go`. A P-CSCF whose policy asks for confidentiality offers `ealg=aes-cbc` before `ealg=null` and selects AES-CBC, and writes the keys of each set of associations to the configured file, as rows of Wireshark's ESP SAs table.
- `TestUEWithoutIPCANSessionRegistersWithoutPolicyControl` and `TestTerminatingCallHasItsMediaAuthorised` in `internal/pcscf/policy_test.go`. A phone the PCRF does not know registers all the same, and the callee's P-CSCF asks for the media of a call with the answer.
- `TestCallToAUEWhoseSubscriptionIsPendingHasItsMediaAuthorised` in `internal/pcscf/policy_test.go`. When a phone whose registration awaits the answer to the AAR of its signalling path answers a call, the P-CSCF asks the PCRF for the media, and when the PCRF finds no IP-CAN session, the call goes on without policy control.
- `TestAttachGivesTheAddressAndTheP_CSCFs` and `TestTheMediaOfACallGetAVoiceBearer` in `internal/epc/epc_test.go`. ATTACH ACCEPT gives the default bearer with QCI 5, the static address and the P-CSCF address, and the AAR of a call makes a voice bearer with QCI 1.
- `TestVoLTEFlow` in `internal/precondition/precondition_test.go`. The precondition lines of the four SDPs of the table above.
- `TestReleasedBearerEndsTheCallWithBYEs` in `internal/pcscf/release_test.go`. When the PCRF reports that the bearer was released, the P-CSCF builds a BYE with `Reason: SIP;cause=503` from the dialog it saved.

The figures are diagrams drawn from the guide's account of this setup, not captures.

## Seeing it in the guide and the slides

To see the same flow in a real capture, the guide has the steps in ["Run it"](../../guide/en/volte.md#run-it) and ["Open the capture"](../../guide/en/volte.md#open-the-capture). How to compute the vector and the response again by hand is in ["Check the vector by hand"](../../guide/en/volte.md#check-the-vector-by-hand), and how to have the network take a bearer down in ["The network takes the bearer"](../../guide/en/volte.md#the-network-takes-the-bearer). In the slides, the scenes of [the deck on VoLTE](../../../slides/decks/en/09-volte.md) from "Attach, and finding the P-CSCF" to "The network takes the bearer" go one step at a time in the same order as this chapter.

What joining this network to another operator's network adds is the subject of [Interconnection between networks](interconnect.md).
