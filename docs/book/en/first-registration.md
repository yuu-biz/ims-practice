# The first registration

The previous chapter showed that, once connected to the network, the phone sends a REGISTER to the P-CSCF to register in IMS. The answer to the first REGISTER is not a 200 OK for success but a 401 Unauthorized. This response, which looks like a failure, is a question that the network puts to the phone. The phone sends a second REGISTER with the answer, the network checks it, and a 200 OK comes back. This chapter shows who checks whom during that exchange, and what each node keeps.

## The case of this chapter

The case is a VoLTE phone that registers in IMS for the first time after being switched on, and succeeds at once.

- Attaching to the packet core and finding the P-CSCF are done ([Connecting and registering](connect-then-register.md)).
- The subscription and the long-term key used for authentication are already in place, in the USIM on the phone's SIM (or the ISIM, its counterpart for IMS) and in the HSS of the home network. Registration does not create a subscriber.
- The authentication method is IMS AKA, the standard method of IMS on mobile phones.
- The sequence numbers of the keys of the phone and the network (the SQN, explained below) are in step.

In this case there are four messages, REGISTER, 401, REGISTER and 200 OK, and the network asks once. With the sequence numbers out of step, one more round to resynchronize comes in. A refresh before expiry may skip the question. Two REGISTERs is not a fixed number that every registration follows.

## What registration creates

Registration creates this state in the network:

> The user of this public identity is now at this phone (Contact), and can be reached along this route for the time being. This holds until the agreed expiry.

When a call comes in after registration, the network looks this state up to deliver the signalling to the phone. When the phone makes a call, it uses the route it received at this registration. Registration neither sets up a call with anyone nor starts packets of voice.

## The flow of the four messages

![The sequence diagram of the UE, the P-CSCF, the I-CSCF, the S-CSCF and the HSS. The UE's REGISTER reaches the I-CSCF through the P-CSCF, and the I-CSCF asks the HSS for the serving S-CSCF in a UAR and forwards the REGISTER to the S-CSCF after the UAA. On the S-CSCF's MAR, the HSS records the serving S-CSCF and returns an authentication vector in the MAA. The S-CSCF keeps the challenge and returns a 401, and the P-CSCF takes CK and IK out of the 401. The UE checks the network by AUTN and sends a second REGISTER with its authentication response. After a second UAR and UAA, the I-CSCF forwards the second REGISTER to the same S-CSCF, which checks the authentication response. On the SAR the HSS marks the user registered, and after the SAA the S-CSCF stores the registration. On the way back of the 200 OK the P-CSCF keeps the association and the route, and last the UE stores the expiry and the route](figures/04-registration.aka-overview.done.svg)

The steps follow the figure. The I-CSCF and the S-CSCF talk to the HSS not in SIP but in Diameter (the dashed lines of the figure). The reference point between them is called Cx, and the requests and answers on Cx have names such as UAR and UAA. The whole flow of registration is in 5.2.2.3 of TS 23.228 (V18.12.0), and the authentication part in 6.1.1 of TS 33.203 (V18.1.0).

1. **The first REGISTER.** The phone sends the P-CSCF the public identity it wants to register, the private identity used for authentication, its Contact and the expiry it would like. It has not been asked anything yet, so there is no answer in it. The P-CSCF finds the I-CSCF, the entry point of the home network, from the home domain that the REGISTER is addressed to, and forwards it there. On the way it adds its own URI (the Path), so that requests to the phone are later delivered through it.
2. **Deciding the serving S-CSCF.** The I-CSCF asks the HSS which S-CSCF serves this user (the request is a UAR, the answer a UAA). At a first registration there is none yet. The HSS returns the capabilities needed to serve the user, and the I-CSCF picks an S-CSCF that has them and sends it the REGISTER.
3. **Getting the material for the question.** The S-CSCF asks the HSS for an authentication vector (the request is a MAR, the answer a MAA). From the long-term key, the HSS makes five values for one use and returns them: a random number RAND, the proof that the network is genuine AUTN, the expected answer XRES, and two keys CK and IK (TS 33.203 6.1.1). The long-term key itself never leaves the HSS. At this point the HSS records that this S-CSCF serves the user and that its registration is under way.
4. **Asking with a 401.** The S-CSCF returns a 401 with RAND and AUTN joined in its question, the nonce (the parameter of the authentication header that carries a value the network makes fresh for each question). It also puts CK and IK into the 401, but those are for the P-CSCF: the P-CSCF takes the keys out and keeps them, and sends the phone the 401 without them.
5. **The phone checks the network.** The phone's USIM checks two values in AUTN. One is the MAC (message authentication code), which the HSS computed with the long-term key from RAND, the sequence number (the SQN) and other values. It is not a MAC address of a network interface. The USIM does the same computation with its own long-term key and checks that the result equals the MAC. The other is the SQN, which it checks is in range. If both hold, whoever asked the question is a genuine network holding the same key. The USIM computes the answer RES and the keys CK and IK from RAND and the key (TS 33.203 6.1.1). Checking AUTN is how the phone checks the network, and it ends here. RES is the base of the value that the phone sends in 6, so that the network can check the phone. From CK and IK the phone prepares the agreement that protects SIP between it and the P-CSCF, its security associations.
6. **The REGISTER with the answer.** The phone sends a second REGISTER with a response made from RES (`response`), over the protection it prepared. It too passes the I-CSCF, which asks the HSS again (a second UAR and UAA). Now the assignment recorded at step 3 is there, so the HSS returns that S-CSCF's name, and the REGISTER reaches the same S-CSCF.
7. **The network checks the phone.** The S-CSCF computes the expected response from XRES and compares it with the response that arrived. If they match, this phone is a genuine subscriber holding the same key. The S-CSCF tells the HSS of the registration in a SAR, and receives in the answer, the SAA, the user profile (the set of public identities and the conditions for adding services). It then stores the Contact, the Path and the expiry as the registration.
8. **200 OK.** The S-CSCF returns a 200 OK with the registered Contact and its expiry, the Path, the route the phone uses to make calls (the Service-Route, explained in a later section), and the set of public identities. The phone takes it and keeps the expiry and the route.

## The network and the phone check each other

IMS AKA checks in two directions, each at a different time.

| Direction | When | By what |
| --- | --- | --- |
| The phone checks the network | On receiving the 401 (step 5) | The MAC and SQN of AUTN, which only a network holding the same long-term key can make |
| The network checks the phone | On receiving the second REGISTER (step 7) | The response made from RES, and the expected response made from XRES |

6.1.0 of TS 33.203 says that IMS AKA achieves mutual authentication between the ISIM and the home network. 8.0 also allows a USIM to serve as the ISIM, so in a phone without an ISIM, such as the VoLTE UE of this project, the USIM and the home network authenticate each other. With a USIM, IMS uses the same long-term key and the same check of sequence numbers as the packet core does. AKA is still run separately in each, so the CK and IK they get are different (8.2). In neither direction is the long-term key sent; what is sent are values that only someone who knows the key can make.

The appendix [Go for reading the code](go-reading.md) explains how to read the code, and the story can be followed with the code skipped.

The `response` of the second REGISTER is not RES itself. It is a value made from RES by the Digest computation, the hash of a password and a question that SIP authentication uses. This implementation's UE chooses the value that its response starts from with this function:

[internal/ue/aka.go](../../../internal/ue/aka.go)

```go
// akaPassword is the Digest password of the AKA version that algorithm
// names: RES for AKAv1-MD5 (RFC 3310 3.3), and RES with IK and CK for
// AKAv2-SHA-256 (RFC 4169 2.1).
func akaPassword(algorithm string, res aka.Response) string {
	if strings.EqualFold(algorithm, sip.AlgorithmAKAv2SHA256) {
		return aka.AKAv2DigestPassword(res.RES, res.IK, res.CK)
	}
	return aka.DigestPassword(res.RES)
}
```

The 401 offers two methods of computation, AKAv2-SHA-256 and AKAv1-MD5, in that order (TS 33.203 6.1.1 asks for the former first). A phone that chooses AKAv2-SHA-256 starts its response from RES combined with IK and CK. The S-CSCF on the network side does the same computation with XRES and its own IK and CK, and compares. A response is good for one question only, so a response overheard cannot be used for another registration.

This implementation also has a softphone UE with no SIM, which registers with a SIP Digest password instead of IMS AKA. With SIP Digest too, this implementation's network puts a value called `rspauth` into the Authentication-Info of the 200 OK, and the UE uses it to check that the network knows the password information. What differs is the material and the moment. With IMS AKA, the network is checked at the time of the 401, and the keys of the protection with the P-CSCF come out of the same step. What the network and the UE record in a SIP Digest registration is in [Why a UE sends REGISTER twice](registration-two-registers.md).

## What the S-CSCF keeps after the 401

From the 401 until the answer arrives, the S-CSCF keeps the question and the material to check the answer. This is the record that this implementation's S-CSCF makes before it returns the 401:

[internal/scscf/aka.go](../../../internal/scscf/aka.go)

```go
	av := maa.AuthenticationVector
	ch := Challenge{
		PrivateIdentity: privateID,
		PublicIdentity:  publicID,
		CallID:          st.Request.Get("Call-ID"),
		// 5.4.1.2.1A item 1 a: a globally unique name of the S-CSCF.
		Realm:      s.cfg.Host,
		Nonce:      aka.Nonce(av.RAND, av.AUTN),
		Algorithms: akaAlgorithms(named),
		// The RAND of the newest 401 replaces any stored before
		// (5.4.1.2.1A).
		RAND:       av.RAND,
		XRES:       av.XRES,
		IK:         av.IK,
		CK:         av.CK,
		HSSHost:    originHost(answer),
		ServerName: serverName,
	}
```

`maa` is the MAA that the HSS returned at step 3, and `av` the authentication vector in it. The question (`Nonce`) is made from RAND and AUTN, and kept with the material for the expected answer, `XRES`, `IK` and `CK`. `CallID` is kept to check that the answer continues the same registration. `HSSHost` and `ServerName` are there so that, in the SAR of step 7, the S-CSCF tells the same HSS, under the same name, as when it asked.

When it checks the second REGISTER, the S-CSCF looks not only at the response but also at whether the request agrees with this record. A different Call-ID gets a 403; a stale question gets a new question. The same nonce alone does not make the phone the subscriber.

## Before, during, after

The table below compares what the four nodes hold at three moments. In the figure, a box on the line of a node marks when its record changes.

| Node | Before registration | After the 401 | After the 200 OK |
| --- | --- | --- | --- |
| UE | IP address and P-CSCF address; the long-term key of the USIM | The result of checking the network; RES, CK, IK; temporary protection with the P-CSCF | The expiry, the Service-Route, the set of public identities; established protection |
| P-CSCF | Nothing | CK and IK from the S-CSCF; temporary protection | The phone's IP address matched to its public identities; the Service-Route; established protection |
| S-CSCF | Nothing | The question, XRES, CK, IK, the Call-ID; still no contact to deliver calls to | The Contact, the Path, the expiry, the user profile |
| HSS | The subscription and the long-term key | The serving S-CSCF (registration under way) | The serving S-CSCF (registered) |

Three things are worth noticing:

- The HSS records the serving S-CSCF before the 401. An S-CSCF name in the HSS does not mean the registration is done.
- After the 401, the S-CSCF has no contact to deliver calls to yet. A call that came in at this moment would not be delivered to the phone.
- The lasting state is held by the HSS, the S-CSCF, the P-CSCF and the UE, each holding something different. The I-CSCF keeps no lasting state per user. The second REGISTER reaches the same S-CSCF not because the I-CSCF remembers, but because the HSS does.

## Path and Service-Route are routes for later requests

The two routes settled by the 200 OK are for new requests that come after registration.

- **Path** is the route by which later requests go from the network to this phone. When an INVITE for the phone comes in, the S-CSCF delivers it along the stored Path, through the P-CSCF that the phone registered through.
- **Service-Route** is the route by which later requests go from this phone to its S-CSCF. When it makes a call, the phone puts this route after the P-CSCF and sends the request straight to its S-CSCF, without the I-CSCF.

Neither is the way the response to the REGISTER just sent comes back. A response retraces the path its request came along. Who makes the two routes, which requests use them and on what conditions, is in the intermediate chapter [Which request follows Path and which follows Service-Route](registration-routes.md).

## Registration has an expiry

A registration does not last for ever. When the expiry that the network accepted comes, the registration ends, and calls to the phone are no longer delivered. The phone sends a REGISTER again before the expiry to extend it. This implementation's S-CSCF caps the expiry at 3600 seconds, a value of this configuration's settings that differs from network to network.

A refresh before expiry goes over the existing protection. Step 1 of 5.4.1.2.2 of TS 24.229 (V18.11.0) leaves it to the S-CSCF whether to authenticate again a REGISTER that came over the protection, and requires a REGISTER without protection to be authenticated always. This implementation's S-CSCF answers a refresh that came over the protection with a 200 OK, without a new question.

## What was checked in this implementation

Steps 1 to 8 above are checked by Go tests. `TestIMSAKAAnswersWithAKAv2` in `internal/ue/aka_ims_test.go` runs the UE and the whole of IMS in one process, and checks that the first REGISTER gets a 401, that the 401 offers AKAv2-SHA-256 and AKAv1-MD5 in that order, and that the UE registers with a second REGISTER that chose AKAv2-SHA-256. `TestRegistrationWithIMSAKA` in `internal/scscf/aka_test.go` checks, from the S-CSCF's side, the 401, the 200 OK after authentication, a refresh over the protection, and deregistration.

So that a capture can be read, this configuration does not really encrypt between the phone and the P-CSCF by default. The agreement on protection and its keys are kept as state, but only the overlay configuration made for it puts IPsec ESP on the packets to protect them (ESP is the protocol that, packet by packet, detects changes to the IP packets carrying SIP, and encrypts their content if the policy of the P-CSCF asks for it; TS 33.203 6.2, 6.3) (the guide [Following a VoLTE call](../../guide/en/volte.md)). A capture of the default configuration is not a measurement of protected VoLTE traffic.

A registered phone can make and receive calls. The next chapter looks at how one call starts and ends on the routes that registration prepared. [One call](first-call.md)
