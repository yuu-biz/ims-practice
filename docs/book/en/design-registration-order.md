# Registration order and expiry

A deregistration with CSeq 3 arrives after the S-CSCF accepted CSeq 5 for the same Contact and Call-ID. Processing the requests in arrival order would erase the newer binding. The S-CSCF compares the incoming CSeq with the stored value, returns 500 and keeps the binding.

CSeq alone cannot distinguish an initial registration from a refresh, or tell whether a challenge was answered in time. The S-CSCF checks the REGISTER’s Call-ID, CSeq, Contact, expiry interval and challenge nonce against the subscriber’s binding and pending authentication record.

The conclusions of this implementation come first.

- Order is compared by the CSeq within one Call-ID only, and only for a request that changes the registration of the stored Contact and for a deregistration with the Contact `*`. Another Call-ID, another Contact and a retransmission that the transaction layer absorbs are outside the comparison.
- An expiry is decided by the time written in the record, not by whether the record is still there. The time until which an answer to a challenge is accepted (reg-await-auth) and the time until which the record stays in the store are two different times. When the handling of expiries runs late, the code that handles the request checks the time itself, so a late answer is not accepted, and a REGISTER after the expiry of a registration finds no binding.
- What makes reading, comparing, telling the HSS and writing one step for one user is the lock per user. The lock holds as long as its holder finishes within the lease. Nothing stops the writes of a holder that goes on after its lease (there is no fencing).

The chapter goes through what the standard fixes, the properties this implementation keeps, the values and the state that tell requests apart, the comparison of the order, the two times, the order of telling the HSS and the subscribers, the lock per user, the ways to choose from, and the choices and limits of this implementation.

It builds on [Why a UE sends REGISTER twice](registration-two-registers.md), [Why a late deregistration does not remove a newer registration](registration-stale-deregistration.md) and [Refresh, deregistration, subscription and removal by the network](registration-lifecycle.md), and restates what it needs from them.

## What the standard fixes

Before comparing design choices, it helps to see what the standard settles. None of this is the implementation's to choose.

| Rule | Source | What it says |
| --- | --- | --- |
| Process in the order received, atomically | RFC 3261 10.3 (the paragraph before the steps) | A registrar processes REGISTER requests in the order it receives them. A REGISTER is processed completely or not at all. |
| Within one Call-ID, change only with a higher CSeq | RFC 3261 10.3 step 7 | For each Contact, the registrar compares the Call-ID of the stored binding. If it differs, the binding is updated, or removed when the expiry is zero. If it is the same, the binding is updated or removed only when the CSeq is higher than the stored one; otherwise the request fails. Each binding records the Call-ID and the CSeq of the request that changed it. |
| The same comparison when `*` removes everything | RFC 3261 10.3 step 6 | A deregistration with the Contact `*` compares the Call-ID and the CSeq of each binding in the same way. |
| Start reg-await-auth after the 401 | TS 24.229 5.4.1.2.1 step 7 | The timer that guards the next REGISTER. |
| The procedure depends on whether the timer runs | TS 24.229 5.4.1.2.2A | If it does not, the authentication starts anew. If it does, the S-CSCF goes on only when the Call-ID of the answer is that of the 401 that carried the last challenge, then stops the timer and checks the answer. |
| An initial REGISTER while the timer runs | TS 24.229 5.4.1.2.3 | Stop the timer and send a new challenge, as if no authentication were going on. |
| Running out is a failed authentication | TS 24.229 5.4.1.2.3 NOTE 2 | A public identity that was registered stays registered. |
| The HSS marks the authentication as pending on a MAR | TS 29.228 6.3.1 | With SIP Digest and IMS AKA, the HSS sets the authentication pending flag of the pair of the private and the public identity in the MAR. It does not when the user is registered and the S-CSCF name is the one it holds. |
| What the HSS does when told | TS 29.228 6.1.2.1 | An HSS that receives a SAR with the Server-Assignment-Type AUTHENTICATION_TIMEOUT keeps the registration state. It clears the S-CSCF name only when the user is Not Registered. It clears the authentication pending flag if the flag is set. |
| An HSS that cannot serve the request | TS 29.228 6.1.2.1 | An HSS that cannot fulfil a SAR, for example because of a database error, answers DIAMETER_UNABLE_TO_COMPLY and changes no registration state. |
| The temporary protection of IMS AKA ends with the same timer | TS 24.229 3.1, 5.2.2.2 | The temporary security associations that the UE and the P-CSCF set up at the 401 have a SIP level lifetime equal to reg-await-auth. |

The standard leaves other things open: whether the timer is a timer of the process or a time in the store; how long a record stays; how several instances that act as one registrar make the processing atomic; which response code a request out of order gets. This chapter compares the choices in that open part. The last one is covered in [Why a late deregistration does not remove a newer registration](registration-stale-deregistration.md): this implementation answers 500.

A way that goes against the standard is not among the choices compared, such as comparing the CSeq without the Call-ID. What happens when the rule is not kept is shown in the section on the comparison, as what the rule protects against.

## The properties this implementation keeps

This implementation is built so that the following properties hold when a request comes late, when the handling of an expiry runs late, and when an instance stops. Each section below is a mechanism that keeps one of them.

1. **A request out of order does not change the registration.** Among the requests with the same Call-ID and Contact, only one with a CSeq higher than the stored one changes the registration. A refused request leaves nothing at the HSS or in the records.
2. **Whether something is accepted is decided by the time written in the record.** A record that is still in the store is not taken to mean that an answer may be accepted, or that there is a binding.
3. **The HSS is told that something has ended before the record goes.** The SARs of a timeout and of an expiry are sent again until the HSS answers, and stop at the time until which the record stays in the store (`KeepUntil`). Each subscriber gets at most one NOTIFY of an expiry.
4. **A failed authentication does not remove the registration.** After a timeout or a wrong answer, an existing registration stays until its own expiry.
5. **The steps of one user go one at a time, and other users do not wait.** Reading, comparing, telling the HSS and writing happen under a lock per private identity.

## The setup of this chapter

The example is the `deploy/compose` setup, with a softphone UE that registers with SIP Digest. The S-CSCF of that setup is one instance and keeps its state in its own process. The later sections put the state of the S-CSCF in a shared store, Valkey (the `deploy/redundancy` setup), and then let several instances share that store. The Compose setup runs one S-CSCF; the behaviour of several instances is what the Go tests check, by running two instances on one store. The S-CSCF of this implementation keeps one Contact for each private identity. The Contact parameter reg-id (RFC 5626) tells apart the registration flows that one device has at the same time. In a registration without reg-id, the S-CSCF replaces the old Contact registered with the same private identity by the new one (TS 24.229 5.4.1.2.2A).

Unless it says otherwise, a time is the default of this implementation. reg-await-auth is 4 minutes (TS 24.229 Table 7.8.1); the sweep that looks for what is due runs every second; the time for which one instance holds an expiry it has found (its claim) and the lease of the lock per user are both 15 seconds. The tests run with shorter values.

The specifications cited are TS 24.229 V18.11.0, TS 29.228 V18.0.0 and RFC 3261.

## The values and the state that tell requests apart

The S-CSCF keeps two records for each user, both looked up by the private identity. The registration, `Registration`, holds the Contact, the expiry `Expires`, the time `KeepUntil` when the store forgets it, and the `CallID` and `CSeq` of the REGISTER that last changed it. The authentication in progress, `Challenge`, holds the nonce of the 401, the Call-ID of the REGISTER that got the 401, the name of the HSS, and two times.

[internal/scscf/store.go](../../../internal/scscf/store.go)

```go
	// Expires is when reg-await-auth runs out (TS 24.229 5.4.1.2.1):
	// the authentication fails then if no REGISTER has answered the
	// challenge.
	Expires time.Time
	// KeepUntil is when the Store forgets the challenge: reg-await-auth
	// after Expires (putChallenge).
	KeepUntil time.Time
```

`Expires` is when reg-await-auth runs out; an answer after it is not accepted. `KeepUntil` is when the store forgets the record. A later section explains why there are two times.

With the two records and the values of the request, the REGISTER requests fall into these cases:

| Case | Values and state that tell it | What it may change | Result in this implementation |
| --- | --- | --- | --- |
| Initial registration | No registration. A REGISTER that carries no answer | Create the authentication record | MAR, 401 |
| Answer to the challenge | An authentication record; now is before `Expires`; the nonce and the Call-ID are those of the record | Remove the authentication record; create or change the registration | SAR, 200 OK |
| Refresh | A registration with the same Contact. With the same Call-ID, a CSeq higher than the stored one | The expiry, the Call-ID, the CSeq | With SIP Digest a new 401, then after the answer a SAR of RE_REGISTRATION and 200 OK |
| Registration with another Contact | A registration with a different Contact | Replace the old Contact with the new one | SAR and 200 OK after the authentication |
| Deregistration | Expiry zero. The stored Contact or `*`. With the same Call-ID, a higher CSeq | Remove the registration | SAR of USER_DEREGISTRATION, 200 OK |
| Deregistration with nothing to remove | No registration, or another Contact | Nothing | 481 |
| Late request | The same Call-ID, and the same Contact or a deregistration with `*`. A CSeq that is not higher than the stored one | Nothing | 500 |
| Retransmission within the transaction | Belongs to the transaction of the earlier request | Nothing | The transaction layer sends the earlier response again |
| Answer after the expiry | An authentication record, but now is past `Expires` | Remove the authentication record. Not the registration | One SAR of AUTHENTICATION_TIMEOUT, whose answer is not read. With SIP Digest, a new 401 with `stale=true` |
| Initial REGISTER while the challenge is pending | An authentication record, and a REGISTER that carries no answer | Replace the authentication record with a new one | MAR, a new 401 |
| Running out with no answer | The `Expires` of the authentication record comes up in the time index | Remove the authentication record once the HSS has answered the SAR. Not the registration | SAR of AUTHENTICATION_TIMEOUT. With no answer or DIAMETER_UNABLE_TO_COMPLY, the instance that claims the expiry again sends it again |
| Expiry of the registration | The `Expires` of the registration comes up in the time index | Remove the registration once the HSS has answered the SAR | NOTIFY and a SAR of TIMEOUT_DEREGISTRATION. With no answer or DIAMETER_UNABLE_TO_COMPLY, the instance that claims the expiry again sends the SAR again, but not the NOTIFY |

Three things follow from the table.

First, what tells an initial registration from a refresh is not a value of the request but whether a registration is stored. The same REGISTER gets a SAR of RE_REGISTRATION when there is one, and of `REGISTRATION` when there is none.

Second, what tells an answer from a new request is the authentication record and its nonce. An answer is not compared by its CSeq: whether it answers the challenge depends on the nonce and the Call-ID (TS 24.229 5.4.1.2.2A). The CSeq is recorded when the answer is accepted and the registration is written.

Third, four cases change nothing, each for a different reason. A late request stops on the order, a retransmission on the transaction, a deregistration with nothing to remove on the Contact, and an answer after the expiry on the time. No single mechanism covers the other cases as well.

## Where the Call-ID and CSeq comparison applies

![The stored registration has Call-ID A and CSeq 5. The late deregistration with CSeq 3 is compared, answered 500, and the Contact, the expiry and the CSeq stay](figures/04-registration.registration-order.refuse.svg)

The REGISTER in the figure reaches the S-CSCF through the P-CSCF and the I-CSCF. Only the S-CSCF compares the order, and the figure leaves out what the two before it do.

The function that compares is `outOfOrder`, called from `accept`, after the authentication is checked, and from `deregister`. `accept` compares a request for the stored Contact. `deregister` compares a deregistration with the Contact `*` as well (RFC 3261 10.3 step 6). Both compare before the SAR to the HSS and before the record changes, so a refused request leaves nothing behind. The chapter on the late deregistration covers that much. This section looks at the requests for which the comparison really matters, and at those to which it does not apply.

**The requests for which it matters.** These go on without a new authentication. One is a deregistration that comes over an IP association of the P-CSCF (`integrity-protected="ip-assoc-yes"`). The other is a protected re-registration with IMS AKA: TS 24.229 5.4.1.2.2 step 1 leaves it to the S-CSCF whether to authenticate again, and this implementation does not, so the request goes on to `accept`. A SIP Digest refresh gets a new 401 each time unless TLS is used (TS 24.229 5.4.1.2.2A step 1). An old answer that arrives late therefore stops before any comparison: the challenge of its nonce is no longer stored, and the S-CSCF answers with a new 401 with `stale=true`.

**Another Call-ID.** By the rule, another Call-ID is another registration procedure. A UE that starts again and registers with a new Call-ID and CSeq 1 is the example. The CSeq is not compared; after the authentication the registration is updated, and its Call-ID and CSeq become the values to compare with from then on.

**Another Contact.** By the rule this is another binding as well. Without reg-id, as here, the new Contact replaces the old one (TS 24.229 5.4.1.2.2A step 6 d). There is no comparison, and still a late request cannot bring an old Contact back. Other checks stop it, not the comparison: a SIP Digest request is accepted only when it answers the challenge that is pending; a protected re-registration with IMS AKA for another Contact gets 403 (`reregister`); a deregistration of another Contact gets 481.

**A retransmission within the transaction.** A copy of the same REGISTER sent over UDP is taken by the SIP transaction layer before it reaches the registration code of the S-CSCF. Until the first response the layer discards the copies; after a response it sends the last response again for each copy (RFC 3261 17.2.2). This lasts while Timer J runs, 64×T1 over UDP. T1 is the estimate of the round-trip time between the transactions, 500 ms by default (RFC 3261 17.1.1.1). The S-CSCF of this implementation uses 500 ms too, so Timer J is 32 seconds. A copy that comes after that reaches the registration code as a new transaction. A copy of a SIP Digest answer finds no challenge pending and gets a new 401, as above. A copy of a deregistration finds no binding to remove and gets 481. A copy of a protected re-registration with IMS AKA does reach the comparison: its CSeq is equal to the stored one, and the comparison refuses it. That is one more reason why an equal CSeq counts as old.

The comparison of the standard is not the implementation's to choose. Still, seeing what happens when it is not kept shows what the rule protects against. Each row goes against RFC 3261 10.3 step 7:

| A comparison outside the standard | What happens |
| --- | --- |
| Compare the CSeq without the Call-ID | A UE that starts again and registers with a new Call-ID and CSeq 1 is refused until the old registration expires. RFC 3261 10.3 says that another Call-ID updates the binding, so this goes against the standard. |
| Take an equal CSeq as newer | A copy of a protected re-registration that arrives after Timer J has run out is carried out again, and the HSS gets one more RE_REGISTRATION SAR. |
| Compare nothing | The case of the chapter on the late deregistration: the late deregistration removes the newer registration, and calls no longer reach the UE. |

## The time until which an answer is accepted, and the time the record stays

When it sends a 401, the S-CSCF writes two times into the authentication record with `putChallenge`.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
// putChallenge stores ch with its expiries, which puts reg-await-auth in
// the store (TS 24.229 5.4.1.2.1). The Store keeps the challenge for
// reg-await-auth again after that, so that the instance which handles
// the expiry still finds it: by then the expiry has ended the challenge,
// or the authentication has.
func (s *SCSCF) putChallenge(ch Challenge) error {
	ch.Expires = time.Now().Add(s.cfg.RegAwaitAuth)
	ch.KeepUntil = ch.Expires.Add(s.cfg.RegAwaitAuth)
	return s.store.PutChallenge(context.Background(), ch)
}
```

`Expires` is reg-await-auth from now, and `KeepUntil` is reg-await-auth after that. As the store writes the record, it also puts one member into the time index, due at `Expires`; the member is named by the private identity and the nonce. The Store on Valkey gives the record itself a time to live until `KeepUntil`, and the Store in the process does not return a record past `KeepUntil` either: it drops such a record when it reads it.

Counted from the 401:

| Time after the 401 | What happens | Authentication record in the store | REGISTER with the answer |
| --- | --- | --- | --- |
| 0 | The 401 goes out. `putChallenge` writes the two times and puts `Expires` in the time index | There | Accepted |
| 4 minutes (`Expires`) | reg-await-auth runs out | There | Not accepted |
| A little after 4 minutes | The sweep of some instance claims the expiry, and `regAwaitAuthExpired` sends a SAR of AUTHENTICATION_TIMEOUT and removes the record once the HSS answers | Gone if the HSS answered; there if it did not | Handled as a REGISTER with no challenge |
| After that, each time the claim runs out | Some instance claims again the expiry whose SAR the HSS did not answer, and sends the same SAR again | There until the HSS answers | Handled as a REGISTER with no challenge |
| 8 minutes (`KeepUntil`) | A record that no instance handled, and one whose SAR the HSS never answered, leave the store as well. The SAR is not sent again after this | Gone | Handled as a REGISTER with no challenge |

The sweep runs every second, so an expiry is usually handled about a second after `Expires`. When the instance that claimed it stops, another instance claims it again once the claim runs out 15 seconds later. While the store does not answer, no instance can finish, and the claims go on. The same holds while the HSS does not answer the SAR of the timeout.

**Why the record stays after `Expires`.** The instance that handles the expiry reads the name of the HSS and the name of the S-CSCF from the authentication record, so that the SAR of AUTHENTICATION_TIMEOUT goes to the right HSS under the right name. If the record were gone right at `Expires`, a handler only a little late would find nothing and send no SAR. The HSS would then never learn that the authentication ended, and for a user who is not registered it would keep the S-CSCF name too. `KeepUntil` gives a late handler one more reg-await-auth. It is also how long the SAR is sent again at most, when the HSS does not answer it.

**A record that is there is not an answer that may be accepted.** The record stays for the clean-up. If the REGISTER code took "there is a record" to mean "an answer is awaited", the time until which an answer is accepted would depend on when the sweep runs: usually about a second longer, 15 seconds longer when an instance stops, and up to `KeepUntil`, 4 minutes longer, when no instance can handle it. When the sweep runs depends on the number of instances, the load, the claims and the state of the store, none of which is part of the SIP procedure. The standard sets the time by the timer. With IMS AKA, the temporary security associations of the UE and the P-CSCF have ended with that timer too (TS 24.229 3.1, 5.2.2.2). So the REGISTER code checks the time itself.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	// The Store keeps a challenge for reg-await-auth after its Expires, so
	// that the expiry is still handled when it comes up late. A challenge
	// past its Expires is no longer one that a REGISTER can answer: the
	// authentication has failed (TS 24.229 5.4.1.2.3), so it ends here,
	// as the expiry would have ended it, and the REGISTER is handled as
	// one with no challenge pending.
	if pending && !time.Now().Before(ch.Expires) {
		if err := s.endRegAwaitAuth(ctx, ch); err != nil {
			s.storeFailed(st, err, log)
			return
		}
		pending = false
	}
```

The input is the authentication record `ch`, read after the lock of the user is taken. `pending` says that there was a record, and `ch.Expires` is the time until which an answer is accepted. When now is past it, the S-CSCF removes the record with `endRegAwaitAuth` and tells the HSS of AUTHENTICATION_TIMEOUT. That is not the function the expiry uses; the difference comes below. Then it sets `pending` to false and handles the REGISTER as one with no challenge pending. A SIP Digest REGISTER carries an answer, so the S-CSCF usually sends a new MAR and answers with a 401 that has a new nonce and `stale=true` (TS 24.229 5.4.1.2.2A step 1). A protected answer with IMS AKA is handled as a protected REGISTER with no challenge pending, and gets 500 for a user who is not registered. The cases that send no MAR come in the section "An answer after the expiry sends the SAR once".

## Telling the HSS that an authentication ran out

The expiry that the sweep claims for an authentication is handled by `regAwaitAuthExpired`. It takes the same lock as the REGISTER code, and reads the record again.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) regAwaitAuthExpired(ctx context.Context, privateID, nonce string) error {
	unlock, err := s.users.Lock(ctx, privateID)
	if err != nil {
		return fmt.Errorf("the lock of the user was not taken: %w", err)
	}
	defer unlock()
	ch, ok, err := s.store.Challenge(ctx, privateID)
	if err != nil {
		return err
	}
	if !ok || ch.Nonce != nonce {
		return nil
	}
	// TS 24.229 5.4.1.2.3 NOTE 2: authentication has failed; a user who
	// was registered stays registered.
	s.log.Info("reg-await-auth expired", "private_identity", privateID)
	if !s.tellAuthenticationTimeout(ctx, ch) {
		return errors.New("the HSS did not answer the SAR of AUTHENTICATION_TIMEOUT")
	}
	return s.store.DeleteChallenge(ctx, privateID)
}
```

`regAwaitAuthExpired` ends the record only when its nonce is the nonce of the expiry it claimed. If the REGISTER code ended it first, there is no record, and nothing happens. If the UE sent a new initial REGISTER while it waited (TS 24.229 5.4.1.2.3), the record has been replaced by one with a new nonce, which it leaves alone too. When the record is still there, it sends the SAR of AUTHENTICATION_TIMEOUT first, and removes the record only when the HSS has answered. When the HSS has not, it returns an error. An expiry that ends in an error is not marked as handled, so some instance claims it again once the claim runs out 15 seconds later. The record is still there as well, so that instance sends the same SAR again.

Whether the HSS counts as having answered is up to `answered`, which `tellAuthenticationTimeout` asks with the SAA it got.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func answered(saa cx.ServerAssignmentAnswer, err error) bool {
	return err == nil && saa.Result != diameter.Base(diameter.DiameterUnableToComply)
}
```

When no answer comes, the S-CSCF cannot tell whether the SAR did not reach the HSS, or the HSS took it and only the answer was lost. DIAMETER_UNABLE_TO_COMPLY says that the HSS could not serve the request and changed no registration state (TS 29.228 6.1.2.1). In both cases the same SAR may still get through when sent again, so `answered` returns false. Any other answer, DIAMETER_SUCCESS or DIAMETER_ERROR_USER_UNKNOWN alike, is the HSS's word on this user. The same SAR would only hear it again, so `answered` returns true and the record is removed.

**Why it sends first and removes afterwards.** Sending the SAR again is safe because an HSS that takes the same SAR twice ends up in the state it reaches when it takes it once. On AUTHENTICATION_TIMEOUT the HSS keeps the registration state, clears the S-CSCF name if the user is Not Registered, and clears the authentication pending flag if it is set (TS 29.228 6.1.2.1). By the time a second SAR arrives, there is nothing left to clear. Not sending it again, on the other hand, leaves nothing else to tell the HSS of a challenge that got no answer. For a user who is not registered, the HSS would keep the S-CSCF name and the pending flag. So the S-CSCF sends the SAR with the record still in place, and removes the record after the HSS has answered. Were it to remove first and send afterwards, the instance that claims the expiry next would find no record after a SAR that did not get through, and could not send it again.

**When the SAR stops going out again.** One claim sends one SAR, so the SAR goes out again once per claim of 15 seconds. Besides the HSS answering, two things stop it. One is `KeepUntil`, when the store forgets the record. An instance that claims the expiry after that finds no record and finishes the expiry without doing anything. Even when the HSS never answers, the number of SARs is bounded, and the expiry does not stay in the store for ever. The other is a REGISTER of the user that takes the record away. An answer after the expiry and an initial REGISTER with no answer both leave the record of a new challenge, whose nonce is not that of the old expiry.

Three tests in `internal/scscf/scscf_test.go` check the sending again. Each runs with a reg-await-auth of 1 second and a claim of 100 milliseconds.

- `TestTheSAROfAnAuthenticationTimeoutIsSentAgain` checks that the S-CSCF sends the SAR of AUTHENTICATION_TIMEOUT twice, both when the SAR does not reach the HSS and when the HSS takes the SAR and only the answer is lost. In both cases the expiry ends up marked as handled. By then the HSS holds the user as Not Registered, with no S-CSCF name and no pending flag, and the record is gone from the store of the S-CSCF.
- `TestTheSAROfAnAuthenticationTimeoutAfterARefusal` checks that the SAR is sent once more when the first one gets DIAMETER_UNABLE_TO_COMPLY, and not when it gets DIAMETER_ERROR_USER_UNKNOWN.
- `TestTheSAROfAnAuthenticationTimeoutStopsWithTheChallenge` checks that the SAR is sent again while the HSS answers nothing, that no more is sent once the store has forgotten the record, and that the expiry is marked as handled.

`TestMemoryStoreForgetsAChallengePastItsKeepUntil` in `internal/scscf/storefailure_test.go` checks that the Store in the process drops a record past its `KeepUntil` when it reads it.

## An answer after the expiry sends the SAR once

`endRegAwaitAuth`, which the REGISTER code uses, removes the record first and sends the SAR once.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) endRegAwaitAuth(ctx context.Context, ch Challenge) error {
	s.log.Info("reg-await-auth expired", "private_identity", ch.PrivateIdentity)
	if err := s.store.DeleteChallenge(ctx, ch.PrivateIdentity); err != nil {
		return err
	}
	s.tellAuthenticationTimeout(ctx, ch)
	return nil
}
```

It does not read what `tellAuthenticationTimeout` returns, because in most cases this REGISTER goes on to send a new MAR and to answer with the 401 of a new challenge. An HSS that receives a MAR stores the S-CSCF name and, but for the case in the table of what the standard fixes, sets the authentication pending flag (TS 29.228 6.3.1). So whether or not the SAR of the old challenge reached the HSS, the HSS is in the same state after the new MAR. From there on, the SAR that ends the new challenge decides where the HSS stands. Keeping the old record to send the SAR again would give no chance to send it either, since the record of the new challenge takes its place at once.

Some REGISTERs end without a MAR. A deregistration (`expires=0`) of a user who is not registered gets 481, and a REGISTER with too short an interval gets 423. A protected REGISTER with IMS AKA gets 500 from `reregister` when there is no registration. A deregistration of a registered user that has an IP association or IMS AKA protection, and a protected re-registration with IMS AKA, go on to `deregister` or `accept` without a new challenge. When they are not refused there, they send a SAR of USER_DEREGISTRATION or RE_REGISTRATION, and that SAR sets the state at the HSS again. In the other cases this REGISTER sends the HSS nothing. If the SAR of the old challenge did not reach the HSS, the HSS keeps what the MAR of the old challenge left: for a user who is not registered, the S-CSCF name and the authentication pending flag. The record is gone already, so the S-CSCF does not send that SAR again.

`TestRegistrationRejectsExpiredChallengeBeforeSweep` in `internal/scscf/challenge_deadline_test.go` checks the case of an answer after the expiry. The test sets reg-await-auth to 200 milliseconds and the sweep to once an hour, so that the sweep never ends the record. A correct answer sent after `Expires` gets a 401 with a new nonce and `stale=true`, and no registration is made. Calling the expiry of the old nonce after that leaves the new challenge in place. The answer to the new challenge gets 200 OK, and the HSS has received two SARs only: AUTHENTICATION_TIMEOUT and `REGISTRATION`. `TestIMSAKARejectsExpiredChallengeBeforeSweep` checks that a protected answer with IMS AKA does not get 200 either. `TestAChallengePastItsExpiresIsNotAnswered` in `internal/kvstore/scscfstore` checks the same result with the Store on Valkey.

## Telling the HSS and the subscribers that a registration expired

`registrationExpired`, which handles the expiry of a registration, keeps the order of `regAwaitAuthExpired` for its SAR. It sends the NOTIFYs to the subscribers and the SAR of TIMEOUT_DEREGISTRATION, and removes the registration only when `tellTimeoutDeregistration` reports, by the same `answered`, that the HSS has answered, or on the last attempt before `KeepUntil` (`lastAttempt`, in the next paragraph). Until the HSS is told, it keeps the user registered at this S-CSCF, and nothing else would tell it. On a second SAR of TIMEOUT_DEREGISTRATION the HSS finds the user Not Registered already, with no S-CSCF name, and leaves the user so (TS 29.228 6.1.2.1). The expiry of a registration sends NOTIFYs as well, and each subscriber gets at most one NOTIFY of it, because whom to tell is not read from the registration. Each subscription is a record of its own, and `endRegistration` removes it from the store before it sends the subscription's last NOTIFY. The expiry handled again finds the registration still there, but no subscription that it has told. The price is a NOTIFY that does not go out: when the instance stops between the removal and the send, or the NOTIFY cannot be sent, that subscriber hears nothing of the expiry, and is not told again. What goes out decides the order for each record: a NOTIFY must reach its subscriber at most once, so its subscription is removed before it is sent; the SAR has the same outcome when it arrives twice, so the registration is removed after the HSS has answered.

The registration has a `KeepUntil` as well. `accept` sets it to reg-await-auth after the `Expires`, the same bound as that of the challenge, and the store gives the record a time to live until then. Its SAR goes out once per claim until the HSS answers, until the record is no longer the expired one, or until `KeepUntil` at the latest. A REGISTER of the user may have stored a new registration, whose own SAR has told the HSS where the user stands, or an RTR may have removed it after the HSS deregistered the user itself. Nor does a SAR sent again take the user from another S-CSCF. When the user has registered at another one in the meantime, the HSS keeps the user there and answers DIAMETER_ERROR_IDENTITY_ALREADY_REGISTERED (TS 29.228 8.1.2). That is an answer, so the registration leaves the store and the SAR is not sent again. When the HSS never answers, the attempt whose claim runs out at `KeepUntil` or after it is the last one (`lastAttempt`): the next claim could only come once the store has forgotten the registration. That attempt removes the registration itself, logs that the HSS was never told, and ends the expiry. The HSS may then keep the user registered at this S-CSCF until a later SAR for the user. So an HSS that cannot be reached costs a bounded number of SARs, about 16 with a claim of 15 seconds, and the expired registration does not stay in the store for ever.

Other tests check the same for the registration.

- `TestTheSAROfATimeoutDeregistrationIsSentAgain` in `internal/scscf/scscf_test.go` loses the first SAR of TIMEOUT_DEREGISTRATION, once on its way to the HSS and once after the HSS has taken it. In both cases the SAR goes out twice, the subscriber gets one NOTIFY with `expired`, the HSS ends with the user Not Registered and no S-CSCF name, and the registration leaves the store.
- `TestARegistrationWhoseExpiryTheHSSHasNotHeardIsNoBinding` in the same file checks that the SAR goes out again while the HSS answers nothing, that the expired registration stays in the store meanwhile but `RegistrationOf` finds no binding, and that the registration leaves the store once the HSS answers.
- `TestAnExpiryHandledAgainLeavesANewRegistration` in `internal/scscf/registration_deadline_test.go` handles an expiry whose SAR got no answer, registers the user again, and handles the same expiry once more: no second SAR of TIMEOUT_DEREGISTRATION goes out, and the new registration stays in the store and at the HSS.
- The case `expiry whose first SAR got no answer` of `TestAnotherSCSCFTookTheUserOver` in `internal/scscf/scscf_test.go` has the user register at another S-CSCF between the two SARs: the second one gets DIAMETER_ERROR_IDENTITY_ALREADY_REGISTERED, the HSS keeps the user at the other S-CSCF, and no third SAR follows.
- `TestAnExpiryWhoseClaimRunsOutWhileItIsHandled` in `internal/kvstore/scscfstore` has the HSS hold the SAR until the claim runs out, so that an instance claims the expiry again and sends the SAR again; the subscriber still gets one NOTIFY.

The following tests check the bound on the sending again.

- `TestTheSAROfATimeoutDeregistrationStopsAtTheKeepUntil` in `internal/scscf/scscf_test.go` runs with a reg-await-auth of 1 second against an HSS that answers nothing: `KeepUntil` is 1 second after `Expires`, the SAR goes out several times, then the registration leaves the store, no more SARs follow, and the expiry is marked as handled.
- `TestTheLastAttemptOfAnExpiryRemovesTheRegistration` in `internal/scscf/registration_deadline_test.go` hands the handler a claim that runs out before `KeepUntil`, which ends in an error and keeps the registration, and then one that runs out at `KeepUntil`, which removes the registration although the SAR got no answer.
- `TestAnExpiryTheHSSNeverAnswersEndsAtItsKeepUntil` in `internal/kvstore/scscfstore` checks the same with two instances on the shared store.
- The case `RegistrationUntilItsKeepUntil` of the suite in `internal/kvstore/storetest` checks that both stores keep a registration until its `KeepUntil` and not after.

## An expired registration that is still stored is no binding

The expiry of a registration follows the same idea as that of a challenge. A registration past its `Expires` also stays in the store until the sweep ends it: the instance that handles the expiry reads from it whom to tell, and the name under which the HSS holds the user. Still, the REGISTER code and the lookup of where to send a call go by the time. The registration procedures read the registration through one function.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
func (s *SCSCF) registration(ctx context.Context, privateID string) (Registration, bool, error) {
	reg, ok, err := s.store.Registration(ctx, privateID)
	return reg, ok && !reg.expired(time.Now()), err
}
```

`register`, `accept`, `deregister` and, for IMS AKA, `reregister` read the registration of the user this way. The record comes back even past its `Expires`, because the Cx requests that follow keep naming the Server-Name it holds, but it no longer counts as a binding. So a REGISTER that comes after the expiry, before any instance has handled it, is handled as if the user had no registration.

- A REGISTER that asks for an interval starts a registration afresh. Its Call-ID and CSeq are not compared with those of the expired binding, its SAR carries `REGISTRATION` and not RE_REGISTRATION, and the binding it makes has a contact id of its own. The HSS takes a SAR of `REGISTRATION` whether or not it still holds the user as registered.
- A REGISTER with `expires=0` has no contact to remove, and gets 481 before any authentication (TS 24.229 5.4.1.4.1).
- A protected REGISTER with IMS AKA, which needs no new challenge while the registration stands, gets 500 (TS 24.229 5.4.1.2.3A). The UE then makes its initial registration again.

The tests in `internal/scscf/registration_deadline_test.go` give a binding of one second and set the sweep to once an hour, so that the record stays past its `Expires`. In `TestRegisterAfterTheBindingExpiredStartsAfresh`, a REGISTER with a new Call-ID, and one with the Call-ID of the expired binding and no higher CSeq, each get 200 OK; the HSS receives two SARs of `REGISTRATION`, and the contact has a new id. `TestDeregisterAfterTheBindingExpiredGets481` checks the 481, with no further Cx request to the HSS, and `TestProtectedRegisterAfterTheBindingExpiredIsRefused` the 500. In both, the expired record stays for the sweep.

Looking up where to send a call goes by the time as well.

[internal/kvstore/scscfstore/scscfstore.go](../../../internal/kvstore/scscfstore/scscfstore.go)

```go
func (s *Store) RegistrationOf(ctx context.Context, publicID string) (scscf.Registration, bool, error) {
	k := ims.PublicIdentityKey(publicID)
	target, ok, err := s.indexTarget(ctx, s.c.Key("impu", k))
	if err != nil || !ok {
		return scscf.Registration{}, false, err
	}
	r, ok, err := s.Registration(ctx, target)
	if err != nil || !ok || !s.c.Now().Before(r.Expires) || !slices.Contains(publicKeys(r.PublicIdentities), k) {
		return scscf.Registration{}, false, err
	}
	return r, true, nil
}
```

`RegistrationOf`, which finds the registration of a public identity, returns none for a registration whose `Expires` has passed by the clock of the store. `TestTerminatingCallAfterTheExpiryDoesNotGoToTheContact` in `internal/scscf/session_test.go` sets the sweep to once an hour and sends a call to a user whose registration has expired but is still stored. The call gets 480 and does not go to the expired Contact.

The NOTIFY that follows the refresh of a subscription to the registration state checks the time the same way (`currentRegInfo` in `internal/scscf/regevent.go`). `TestRegEventRefreshReportsTheBindingAsItIsThen` in `internal/scscf/regevent_test.go` sets the sweep to once an hour and refreshes the subscription of the P-CSCF before and after the `Expires` of the registration. Before, the NOTIFY reports the contact `active` with the seconds it has left. After, it reports the contact `terminated` with `expired` and ends the subscription, although the expiry has not been handled.

The last NOTIFY of a subscription that reaches its own expiry without a refresh checks the time with the same function. `TestRegEventSubscriptionThatExpiresAfterTheBindingReportsTheExpiry` in the same file handles the expiry of a subscription after the `Expires` of the registration, before the sweep has handled that expiry. The last NOTIFY reports the contact `terminated` with `expired`.

`registrationExpired`, which handles the expiry of a registration, reads the registration again under the lock and checks the time once more. It reads the store itself, not through `registration`, because it is the one that needs the expired record.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	reg, ok, err := s.store.Registration(ctx, privateID)
	if err != nil {
		return err
	}
	// Under the lock, the registration may have ended or been refreshed
	// since its expiry came up.
	if !ok || time.Now().Before(reg.Expires) {
		return nil
	}
```

Between the claim of the expiry and the lock, the UE may have refreshed the registration. `Expires` has then moved on, and nothing happens. `TestARegistrationRefreshedBeforeItsExpiryIsHandled` in `internal/kvstore/scscfstore` extends the registration by an hour while the instance that claimed the expiry waits for the lock. Once the lock is free, no SAR and no NOTIFY go out, and the registration stays extended. Without the refresh, a SAR goes out within the same time. A new registration that a REGISTER made after the expiry has a later `Expires` too. `TestTheExpiryOfAReplacedBindingLeavesTheNewRegistration` in `internal/scscf/registration_deadline_test.go` claims the expiry, registers the user again, and then handles the expiry it claimed: the new registration stays, and the HSS gets no SAR of TIMEOUT_DEREGISTRATION.

So whether an answer is accepted, whether a REGISTER finds a binding, whether a contact is a destination, and what a NOTIFY tells of it, is decided each time by the code that uses the record, from the time written in it. The sweep is there to tell the HSS and the subscribers that something has ended, and to clean up. A late sweep never makes a wrong answer right; what it delays is the telling and the clean-up.

## The registration when a re-authentication runs out

This section follows one case exactly: an authentication of a user who is registered ends because the time runs out. It is the case of `TestExpiredChallengeKeepsTheRegistration` in `internal/scscf/challenge_deadline_test.go`.

1. The user is registered with Call-ID A.
2. The UE sends a REGISTER with a new Call-ID B that carries no answer. For the S-CSCF it is a REGISTER of a registered user. The S-CSCF sends a MAR and answers 401. The authentication record holds Call-ID B and a new nonce.
3. The answer of the UE arrives after `Expires`. The sweep has not handled the expiry yet.

| | Before 3 | After 3 |
| --- | --- | --- |
| Registration | Contact, expiry, Call-ID A and its CSeq | Unchanged, with the same expiry |
| Authentication record | Call-ID B and the nonce of 2 | The record of 2 is gone; the record is now that of the new nonce of the 401 with `stale=true` |
| HSS | Registered | Gets the SAR of AUTHENTICATION_TIMEOUT and stays registered |
| What the UE receives | The 401 of 2 | A new 401 with `stale=true` |

The test checks that the answer of 3 gets 401, and that the registration is still there with the same expiry as before 3. The HSS acts as TS 29.228 6.1.2.1 says: the HSS of this implementation does not change the state of a registered user on AUTHENTICATION_TIMEOUT. The registration stays usable until the UE answers the new challenge and refreshes it, or until its own expiry.

When no answer comes at all, the effect on the registration is the same: the sweep sends the SAR of AUTHENTICATION_TIMEOUT in `regAwaitAuthExpired`, removes the authentication record once the HSS has answered, and leaves the registration alone. A wrong answer is different. The S-CSCF answers 403 and sends a SAR of AUTHENTICATION_FAILURE (TS 24.229 5.4.1.2.3B). Even then the registration stays until it expires. `TestFailedReauthenticationKeepsTheRegistrationExpiry` in `internal/scscf/scscf_test.go` checks that the wrong answer gets 403 and that the HSS receives the SARs `REGISTRATION`, AUTHENTICATION_FAILURE and TIMEOUT_DEREGISTRATION in that order. The last one is the SAR of the registration ending at its own expiry.

For a user who is not registered, the HSS clears the S-CSCF name after the timeout. In the case "reg-await-auth at the other instance" of `TestAnotherInstanceNamesTheAssignedSCSCF` in `internal/scscf/instances_test.go`, the instance that sent the 401 stops and another instance handles the expiry. After that the HSS holds no S-CSCF for the user.

## Reading, comparing and writing as one step

RFC 3261 10.3 asks for each REGISTER to be processed atomically. A REGISTER at the S-CSCF goes in this order: read the registration and the authentication record; check the time and the order; send a MAR or a SAR to the HSS and wait for the answer; write the records; answer 200 OK and send the NOTIFYs to the subscribers. TS 24.229 5.4.1.2.2A step 5 also has the S-CSCF store the registration after the procedure with the HSS. If another request of the same user, or an expiry, came in between the read and the write, the comparison would have been made against an old value.

This implementation takes a lock per user at the start of the REGISTER code.

[internal/scscf/scscf.go](../../../internal/scscf/scscf.go)

```go
	ctx := context.Background()
	unlock, err := s.users.Lock(ctx, privateID)
	if err != nil {
		s.lockFailed(st, err, log)
		return
	}
	defer unlock()
```

The lock is named by the private identity, the same identity by which both records are looked up. The expiries (`regAwaitAuthExpired`, `registrationExpired`), the RTR and the PPR from the HSS, and the SUBSCRIBE of the reg event and the expiry of a subscription (`internal/scscf/regevent.go`) take the same lock.

What the lock is depends on the setup. An S-CSCF that keeps its state in the process uses a lock in the process (`ims.UserLocks`). An S-CSCF that keeps its state in a shared store uses a lock in the store (`internal/kvstore/kvlock`). Both have the interface `ims.UserLocker`, so the code of the S-CSCF is the same.

![The REGISTER of user A holds the lock of A, and the SUBSCRIBE of A waits for it. The REGISTER of user B holds the lock of B and does not wait for A](figures/00-go.locks.b.svg)

The figure is a schematic of the idea of a lock per user. The second request of a user waits until the first is done; a request of another user does not wait. A lock in the store has the same shape: the waiting request waits in the same way when it is on another instance.

A lock in the store is one item of the store, written only when it is absent and given a time to live of the lease.

[internal/kvstore/kvlock/kvlock.go](../../../internal/kvstore/kvlock/kvlock.go)

```go
		started := time.Now()
		try, cancel := context.WithTimeout(ctx, l.timeout)
		version, err := l.kv.CompareAndSwap(try, key, "", value, l.lease)
		cancel()
		if err == nil {
			return version, nil
```

Passing an empty version to `CompareAndSwap` means "write only if there is no item". The version written is the proof of holding the lock. When another instance holds it, the write fails, and the instance tries again after a pause. The upper bound of the pause starts at 5 milliseconds and doubles up to 100 milliseconds, and each pause is drawn at random between half that bound and the bound, so that instances that began to wait at the same moment do not try again at the same moment. The release deletes the item only at that version.

[internal/kvstore/kvlock/kvlock.go](../../../internal/kvstore/kvlock/kvlock.go)

```go
func (l *Locker) release(key, version string) {
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()
	switch err := l.kv.CompareAndDelete(ctx, key, version); {
	case err == nil:
	case errors.Is(err, kvstore.ErrConflict):
		l.log.Warn("user lock released after its lease ran out; another instance may have handled the user meanwhile",
			"key", key, "lease", l.lease.String())
	default:
		l.log.Warn("user lock not released; it ends with its lease", "key", key, "lease", l.lease.String(),
			"error", err.Error())
	}
}
```

### What the lock guarantees

- At any time at most one instance holds the lock of a user, as long as each holder finishes within the lease. `TestMutualExclusion` in `internal/kvstore/kvlock` has three goroutines on each of four instances add to one counter 20 times each under the lock, and checks that no increment is lost.
- A holder that stops keeps the others waiting for no longer than the lease. When it goes on after the lease and releases, the lock that the next instance took in the meantime stays, because its version is another. `TestStoppedHolder` checks both.
- Other users do not wait. `TestOnlyOneInstanceHoldsTheLock` checks that while the lock of one user is held, the lock of another user, and the lock of the same user in another role, are had at once. `TestUsersDoNotWaitForEachOther` in `internal/scscf` checks that while the MAA of one user does not come, the REGISTER of another user is answered.
- Without the lock, nothing goes on. The S-CSCF answers 500, since another instance may be handling the user. `TestRegisterWhenTheLockFails` checks it.

### What the lock does not guarantee

The lease is not renewed: the holder is expected to finish within 15 seconds. Under the lock the S-CSCF waits for at most two Diameter answers (each up to 5 seconds), makes a few operations on the store (each up to a second), and sends the NOTIFYs. Two answers happen when an answer after the expiry gets a SAR of AUTHENTICATION_TIMEOUT and then the MAR of a new challenge, or the SAR of a deregistration or a re-registration. A NOTIFY waits for no answer, but finding its destination in DNS and opening a TCP connection take time, and no timer bounds that.

There is also no fencing. The code states this as a simplification:

[internal/kvstore/kvlock/kvlock.go](../../../internal/kvstore/kvlock/kvlock.go)

```go
// SIMPLIFIED: the writes under the lock carry no fencing token:
// a holder that stops for longer than the lease and then goes on may
// overwrite what the next holder wrote. Fencing would make the version
// of the lock a condition of every write of the role's Store, which the
// Store of no role takes; the lease is longer than the longest work under the lock.
```

An order in which this matters, as an illustration: instance X takes the lock of a user, compares a re-registration with CSeq 5 and sends the SAR, and then the process of X stops for longer than 15 seconds. The lease runs out. The UE, which gets no response, registers again with a new REGISTER. Instance Y takes the lock, accepts it, and writes the registration with a higher CSeq. X goes on and writes the registration of CSeq 5 over it. The stored CSeq is back at 5, and the expiry and the Contact are those of CSeq 5. The next comparison is no longer against the newest request. X deletes the lock only at its own version, so the lock of Y stays, but what X wrote cannot be taken back. No test makes this order happen; it is a limit that the code and its comment show.

## Comparing the ways

The mechanisms so far are choices in the part that the standard leaves open. Each way below is within the standard, and each keeps a different part of the properties. A way that does not match the timer of the standard is not among them: accepting an answer while the record is still in the store. The time until which an answer is accepted would then change with when the sweep runs, and would match neither the timer of TS 24.229 nor the lifetime of the temporary security associations of IMS AKA (the section on the time until which an answer is accepted).

### Where an expiry is kept

| Way | What decides the time until which an answer is accepted | When the instance that holds the expiry stops | When it fits |
| --- | --- | --- | --- |
| A timer of the process | The timer of that process | The timer goes with the instance. Even when the records are shared, no other instance learns that the expiry has come | A single instance, where a new registration after it stops is accepted |
| A time written in the store, which the code that uses it checks each time (this implementation) | The `Expires` written in the record | Once the claim runs out, another instance claims the expiry again and handles it | A setup in which the requests of one user may reach any instance |

This implementation writes the time in the record and handles it with the sweep in the setup with the state in the process as well: the Store in the process claims and hands out the expiries as the shared store does.

### The order of telling and of removing the record

| Order | When the instance stops in between | What it fits | What uses it here |
| --- | --- | --- | --- |
| Send, then remove | The record stays, so the instance that claims the expiry again sends again. The other side may get it twice | A message whose receiver ends up in the same state when it gets it twice | The SARs of a timeout and of an expiry |
| Remove, then send | A message that could not be sent is lost. It never arrives twice | A message that must not arrive twice | The NOTIFY of an expiry. The SAR of an answer after the expiry |

The SAR of an answer after the expiry is removed before it is sent not because it must not arrive twice, but because in most cases the MAR that follows sets the state at the HSS again, so there is no need to send it again. After a REGISTER that sends neither a MAR nor a SAR, a SAR that did not get through is not sent again.

### Ways to make reading, comparing and writing one step

Besides a lock per user, there are other ways to keep the same properties.

| Way | What becomes one step | What it needs | What it loses, the limit that stays | When it fits |
| --- | --- | --- | --- | --- |
| A lock per user in the shared store (this implementation) | Reading, comparing, the SAR, writing and the NOTIFYs | One round trip to the store to take the lock and one to release it. Retries of the instances that wait | Without fencing, the writes of a holder past its lease are not stopped. When the store stops, no user can be handled | A setup in which the requests of one user may reach any instance, and the work fits well within the lease |
| Compare in the store and write (a write on the condition of the version) | The write of the record only | A Store that returns versions and takes writes on the condition of a version | The SAR goes before the write (TS 24.229 5.4.1.2.2A step 5), so an instance whose write loses has already told the HSS. The order of the NOTIFYs is not kept either | Work that tells nobody outside, or whose telling gives the same result however often it is done |
| Keep each user at one instance | Everything, with a lock in the process | A route that brings every request of the user, its expiries and the requests from the HSS to the same instance | When that instance stops, the user registers again, unless the state is shared as well | A single instance. A network that picks an instance for each user and accepts a new registration when it stops |
| Add a write on the condition of the lock's version to the lock (fencing) | What the lock does, and also refusing the writes of a holder past its lease | The version of the lock as a condition of every write to the Store of the role | The SARs and NOTIFYs that a holder past its lease sends still go out late | A setup that has to expect a holder to stop for long |

A lock in the process is a special case of the third way: with one instance, as in the Compose setup, every request reaches that instance, and that is enough. This implementation is built for setups in which a request may reach any instance, and takes the first way. It does not build the fourth: the Store of no role takes writes on the condition of a version.

### The scope of the lock

| Scope of the lock | What happens |
| --- | --- |
| One for the whole role | Still correct, but the Cx round trip of one user (up to 5 seconds) makes every user wait, and the wait grows with the number of users. |
| One per Call-ID or per Contact | There is one authentication record per private identity, and an initial REGISTER while it is pending replaces it even with another Call-ID. A registration with another Contact replaces the old Contact. An expiry has no Call-ID. In each case, records of the same user would be read and written under different locks. |
| Taken only for the write | Between the read and the comparison and the write, another instance can change the record. The value compared may be old by the time of the write. The processing is not atomic, as RFC 3261 10.3 asks. |

The scope of the lock matches the scope of the records that one step reads and writes. Here that is the private identity.

## What this implementation chooses, and its limits

- A request out of order gets 500 and changes nothing. The order is compared only for a request with the same Call-ID for the stored Contact, and for a deregistration with the Contact `*`.
- Whether an answer is accepted, whether a REGISTER finds a binding, whether a contact is a destination, and what a NOTIFY tells of it, is checked by the code that uses the record, from the time written in it. The sweep only tells and cleans up, and a late sweep changes no response.
- The SARs of a timeout and of an expiry go out again once per claim until the HSS answers, bounded by the `KeepUntil` of the record. When the HSS does not answer even the last attempt, the S-CSCF removes the registration itself, and the HSS may then keep the user registered at this S-CSCF.
- The NOTIFY of an expiry goes out after its subscription is removed. It never arrives twice, but a NOTIFY that could not be sent is not sent again.
- An answer after the expiry sends one SAR of AUTHENTICATION_TIMEOUT, whose result is not read. When that REGISTER ends with neither a MAR nor a SAR and the SAR did not reach the HSS, the HSS keeps the S-CSCF name and the authentication pending flag of a user who is not registered.
- The lock per user renews no lease and has no fencing. The writes of a holder that stops for longer than the lease are not stopped, and no timer bounds the NOTIFYs sent under the lock.
- When the shared store stops, no lock can be taken, and the REGISTER of every user gets 500.
- The Compose setup runs one S-CSCF. The behaviour of several instances is what the Go tests check by running two instances on one store.

## What the tests check

The account of this chapter was checked against the code and the tests below. Each test was run and passes as a Go test of the repository. The tests of `internal/kvstore` ran on the store in the process; they run on a Valkey server only when the environment variable `KVSTORE_VALKEY_ADDR` is set, which it was not when this chapter was written.

- `TestRegisterOutOfOrderLeavesTheBindingAlone` in `internal/scscf/scscf_test.go`: a deregistration, a refresh and a deregistration with `*` with the same Call-ID and a CSeq that is not higher get 500, the registration and its expiry stay, and no SAR reaches the HSS; a refresh with another Call-ID and a deregistration with a higher CSeq go through.
- `TestServerTransactionAbsorbsRetransmissions` in `internal/sip/stack_test.go`: a server transaction discards retransmissions and sends its last response again.
- `TestRegistrationRejectsExpiredChallengeBeforeSweep`, `TestExpiredChallengeKeepsTheRegistration` and `TestIMSAKARejectsExpiredChallengeBeforeSweep` in `internal/scscf/challenge_deadline_test.go`: an answer after the expiry is not accepted, the registration stays, and the old expiry handled after it does not tell the HSS of the timeout a second time.
- `TestAChallengePastItsExpiresIsNotAnswered` and `TestARegistrationRefreshedBeforeItsExpiryIsHandled` in `internal/kvstore/scscfstore`: with the Store on Valkey too, an answer after the expiry is not accepted; an instance that claimed an expiry does not end a registration that was refreshed.
- `TestTerminatingCallAfterTheExpiryDoesNotGoToTheContact` in `internal/scscf/session_test.go`: a call does not go to the Contact of an expired registration.
- `TestRegEventRefreshReportsTheBindingAsItIsThen` and `TestRegEventSubscriptionThatExpiresAfterTheBindingReportsTheExpiry` in `internal/scscf/regevent_test.go`: the NOTIFY after a refresh of the subscription reports the contact `active` before the expiry, and `terminated` with `expired` after it, and then ends the subscription; when the subscription expires after the registration and before the sweep, its last NOTIFY reports the contact `terminated` with `expired` too.
- `TestRegisterAfterTheBindingExpiredStartsAfresh`, `TestDeregisterAfterTheBindingExpiredGets481`, `TestProtectedRegisterAfterTheBindingExpiredIsRefused` and `TestTheExpiryOfAReplacedBindingLeavesTheNewRegistration` in `internal/scscf/registration_deadline_test.go`: a REGISTER after the expiry of a registration finds no binding, so it makes a new registration, or gets 481 or 500; the expiry handled afterwards leaves the new registration alone.
- `TestRegAwaitAuthExpiry`, `TestTheSAROfAnAuthenticationTimeoutIsSentAgain`, `TestTheSAROfAnAuthenticationTimeoutAfterARefusal`, `TestTheSAROfAnAuthenticationTimeoutStopsWithTheChallenge`, `TestFailedReauthenticationKeepsTheRegistrationExpiry` and `TestUsersDoNotWaitForEachOther` in `internal/scscf/scscf_test.go`: a challenge with no answer leads to a SAR of AUTHENTICATION_TIMEOUT; the SAR is sent again when the HSS does not answer and when it answers DIAMETER_UNABLE_TO_COMPLY, and not after any other answer or once the store has forgotten the record; after a wrong answer the registration stays until it expires; users do not wait for each other.
- `TestTheSAROfATimeoutDeregistrationIsSentAgain`, `TestARegistrationWhoseExpiryTheHSSHasNotHeardIsNoBinding` and `TestAnotherSCSCFTookTheUserOver` in `internal/scscf/scscf_test.go`, `TestAnExpiryHandledAgainLeavesANewRegistration` in `internal/scscf/registration_deadline_test.go`, and `TestAnExpiryWhoseClaimRunsOutWhileItIsHandled` in `internal/kvstore/scscfstore`: the SAR of TIMEOUT_DEREGISTRATION goes out again until the HSS answers, the expired registration stays in the store meanwhile but is no binding, the subscriber gets one NOTIFY, and the SAR sent again removes neither a new registration nor the user's assignment to another S-CSCF.
- `TestTheSAROfATimeoutDeregistrationStopsAtTheKeepUntil` in `internal/scscf/scscf_test.go`, `TestTheLastAttemptOfAnExpiryRemovesTheRegistration` in `internal/scscf/registration_deadline_test.go`, `TestAnExpiryTheHSSNeverAnswersEndsAtItsKeepUntil` in `internal/kvstore/scscfstore`, and the case `RegistrationUntilItsKeepUntil` in `internal/kvstore/storetest`: the SAR of TIMEOUT_DEREGISTRATION stops at the `KeepUntil` of the registration, which then leaves the store, and the expiry is marked as handled.
- `TestAnotherInstanceNamesTheAssignedSCSCF` in `internal/scscf/instances_test.go`: after another instance handles the expiry, the HSS holds no S-CSCF name.
- `TestRegisterWhenTheLockFails` and `TestMemoryStoreForgetsAChallengePastItsKeepUntil` in `internal/scscf/storefailure_test.go`: a REGISTER whose user cannot be locked gets 500; the Store in the process drops a record past its `KeepUntil` when it reads it.
- `TestOnlyOneInstanceHoldsTheLock`, `TestMutualExclusion` and `TestStoppedHolder` in `internal/kvstore/kvlock/kvlock_test.go`.

What the missing fencing can do is read from the code and its comment; no test makes it happen. The ways in which a REGISTER after an expired challenge ends without a MAR are read from the code of `register`, `reregister` and `deregister` too. Of the figures, the one of the registration order is an illustration, and the one of the lock a schematic of the idea. Neither is a capture.

## Seeing it in the guides and slides

To see the challenge, the answer and reg-await-auth in a capture, the guide has the steps in [The S-CSCF challenges the UE](../../guide/en/registration.md#6-the-s-cscf-challenges-the-ue-401) and [The UE answers the challenge](../../guide/en/registration.md#7-the-ue-answers-the-challenge). The setup with the state in a shared store starts as [The state of the users in a store outside the nodes](../../guide/en/README.md#the-state-of-the-users-in-a-store-outside-the-nodes) shows. The tests run with, for example, `go test ./internal/scscf -run 'TestRegistrationRejectsExpiredChallengeBeforeSweep|TestExpiredChallengeKeepsTheRegistration'`.

The next chapter looks at what can be handed over once the state is shared, and what cannot. [What several nodes and failures hand over](design-shared-state.md)
