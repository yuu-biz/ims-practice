# Guides

[日本語](../ja/README.md)

> Start with [the registration ladder](registration.md#the-sequence). The 401 and the later 200 OK in the UE column show what happens between the first REGISTER and successful registration. The guides include commands for reproducing the examples.

These guides run the IMS on your machine and follow its messages in a capture, one procedure at a time. Start here: this page gives the order to read them in, the first commands, how to clean up, and what the Docker Compose project starts.

## The order to read them in

1. [Capture signaling and open it in Wireshark](capture.md). Start the system, open the capture, and see the Diameter connections come up.
2. [Follow a UE registering with the IMS](registration.md). REGISTER through the P-CSCF, the I-CSCF and the S-CSCF, with SIP Digest and Cx. It also provisions the subscriptions, pushes another service profile to a registered user, and holds the network to the test users.
3. [Follow a voice call through the IMS](call.md). An INVITE from one UE to another by telephone number, ENUM, and the media relay.
4. [Follow a short message through the IMS](sms.md). SMS over IP through the IP-SM-GW, with the reports.
5. [Supplementary services with the MMTel AS](mmtel.md). Identity presentation, call forwarding and barring, set up over Ut. The industry also calls the MMTel AS the TAS (Telephony Application Server) or the T-AS.
6. [Announcements, alerting tones and conferences with the MRF](mrf.md). An announcement before a barred call, the customized alerting tone, call waiting and a conference of three.
7. [The VoLTE call flow](volte.md). The EPC stub, IMS AKA, policy control over Rx, and a call in AMR-WB with preconditions.
8. [Connect two IMS networks](interconnect.md). The IBCF and the TrGW at the border, topology hiding, the interconnect profiles, and the short messages between the networks through the Diameter Edge Agents.
9. [Watch the IMS in the Lab](lab.md). The ladder diagrams of the HEP copies, the subscribers, UE simulators driven from the browser, the bearers of the access network, and faults on purpose.
10. [Hand the alarms to an OSS](oss.md). The OAM towards the operator's network management: the alarm list of the whole network, its acknowledgement, and the notifications of each alarm, as 3GPP defines them.
11. [Trace the signalling of one subscriber](trace.md). A subscriber trace that the OAM activates on the S-CSCF and the P-CSCF: the files of TS 32.423 that the two send to the TCE over FTP, which hold the calls of that subscriber and nobody else's, and how they differ from the HEP copies.

The [glossary](../../glossary.md) explains the abbreviations.

### The UE of the first guides has no access network

The UE in guides 2 to 6 is a softphone, as on a fixed access or a computer. It has no SIM card and no radio access: it reaches the P-CSCF over the Docker network, registers with SIP Digest, and calls in G.711. So the first guides show the IMS alone, without the EPC, IMS AKA or a voice bearer to wait for.

A mobile phone does more before and around each of those steps. It attaches to the EPC, which gives it an address and the P-CSCF, registers with IMS AKA from its USIM, and waits for a voice bearer before the callee rings. [The VoLTE call flow](volte.md) adds those steps on top of what the first guides have shown.

## The first commands

Run these at the root of the repository. The first build takes several minutes.

```sh
docker compose up -d --build
docker compose run --rm ue register -deregister-after 5s
```

The first command starts the nodes and the capture. Before the second, wait until the I-CSCF and the S-CSCF have opened their Diameter connections to the HSS. A node that starts before the HSS accepts connections tries again after 30 seconds (Tc, RFC 6733 2.1), so allow up to a minute. `docker compose logs scscf | grep I-Open` prints a line once that has happened. The second command registers subscriber 1 and deregisters it 5 seconds later. Then open the newest file in `captures/` in Wireshark, as [Capture signaling and open it in Wireshark](capture.md) shows.

## Clean up

Each guide ends by stopping everything it started:

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

This keeps the images, so the next guide starts without a new build. When you have finished with the guides, delete the images too:

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down --rmi all -v --remove-orphans
```

The capture files stay in `captures/` until you delete them.

When you started the project with override files through `COMPOSE_FILE`, as for [the redundancy deployment](#the-state-of-the-users-in-a-store-outside-the-nodes) and [H.248](#the-media-relay-controlled-over-h248) below, clean up with the variables still set: `docker compose` reads the same files as at the start to find the containers to stop and the volumes to delete. Once it is clean, remove the variables:

```sh
unset COMPOSE_FILE COMPOSE_PATH_SEPARATOR
```

Left set, they make every `docker compose` of the next guide in that shell read the same override files.

## What the Compose project starts

`docker compose up` starts these services. Each IMS node runs the same image, and its configuration file in `deploy/compose/` selects its role.

| Service | Address | What it is |
| --- | --- | --- |
| `dns` | 172.28.0.2 | DNS of the home network domain: NAPTR, SRV and A records, and ENUM. |
| `hss` | 172.28.0.10 | HSS stub. Cx for the CSCFs, Sh for the application servers, S6c for the Service Centre of SMS and the IP-SM-GW. |
| `icscf` | 172.28.0.20 | I-CSCF. |
| `scscf` | 172.28.0.30 | S-CSCF. |
| `pcscf` | 172.28.0.40 | P-CSCF. |
| `agw` | 172.28.0.50 | Media relay in the IMS-AGW role, controlled by the P-CSCF. |
| `lab` | 172.28.0.60 | The Lab at http://localhost:8080, and the HEP collector. |
| `oam` | 172.28.0.65 | The OAM server, which operates the nodes through their maintenance API and the subscribers through the provisioning API of the HSS. |
| `tce` | 172.28.0.67 | The TCE, the Trace Collection Entity, which takes the trace files of TS 32.423 over FTP and keeps them by their Trace Reference. |
| `ipsmgw` | 172.28.0.70 | IP-SM-GW, the application server of SMS over IP. |
| `sc` | 172.28.0.71 | Service Centre of SMS, which holds the short messages and delivers them. |
| `mmtel` | 172.28.0.75 | MMTel AS, the application server of the supplementary services. |
| `epc` | 172.28.0.80 | EPC stub with a PCRF, for the VoLTE UEs. |
| `mrfc` | 172.28.0.85 | MRFC, the control side of the MRF. |
| `mrfp` | 172.28.0.86 | MRFP, which plays and mixes the media. |
| `capture` | host network | tcpdump, which writes the capture files to `captures/`. |

### Profiles

The UEs are in profiles, so `docker compose up` does not start them.

| Profile | Services | How they run |
| --- | --- | --- |
| `ue` | `ue`, `ue2`, `ue3`, `softphone` | One command each, with `docker compose run --rm ue register` and the like. `softphone` holds pjsua, a softphone, and SIPp, a SIP test tool, both written by others. |
| `phones` | `phone1`, `phone2`, `phone3` | They stay up and do what the Lab asks. `docker compose --profile phones up -d`. |
| `volte` | `volte10`, `volte12` | VoLTE UEs that stay up, like those of `phones`. `docker compose --profile volte up -d`. |
| `oss` | `oss` | A stand-in for the OSS, which takes the alarm notifications of the OAM and sends its requests. `docker compose --profile oss up -d`. |

`ue` and `phones` use the same subscribers, so run one of the two at a time.

### Subscribers, UEs and services

The test subscribers of this network are in `deploy/compose/hss.yaml`, those of network B of the interconnect guide in `deploy/interconnect/b/hss.yaml`. The guides call a UE by the subscriber it uses, UE 1 for subscriber 1, and write the name of the service where a command or a card of the Lab needs it. Where two networks are in play, the letter of the network comes first: UE A1 is UE 1 of network A, and UE B1 the UE of network B's first subscriber. A service of network B ends in `-b`, as `scscf-b` does, and a digit in the name of a UE is the subscriber it uses.

| Subscriber | IMPI (private identity) | Number | Services | Called in the guides |
| --- | --- | --- | --- | --- |
| 1 | `001010000000001@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0101 | `ue`, `phone1` | UE 1, UE A1 in the interconnect guide |
| 2 | `001010000000002@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0102 | `ue2`, `phone2` | UE 2, UE A2 in the interconnect guide |
| 3 | `001010000000003@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0103 | `ue3`, `phone3` | UE 3 |
| 4 | `+12025550104@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0104 | `softphone` (pjsua) | pjsua |
| 10 | `001010000000010@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0110 | `volte10` | `volte10` |
| 11 | `001010000000011@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0111 | `softphone` (SIPp) | SIPp |
| 12 | `001010000000012@ims.mnc001.mcc001.3gppnetwork.org` | +1-202-555-0112 | `volte12` | `volte12` |
| 1 of network B | `001020000000001@ims.mnc002.mcc001.3gppnetwork.org` | +1-202-555-0151 | `ue-b1` | UE B1 |
| 2 of network B | `001020000000002@ims.mnc002.mcc001.3gppnetwork.org` | +1-202-555-0152 | `ue-b2` | UE B2 |

### Code that no node runs

Some packages under `internal` are in the repository but in none of the nodes above: no binary in `cmd` builds them in, so nothing they do shows in the capture. Each package says so in its documentation.

| Package | What it is |
| --- | --- |
| `fivegc`, `n5`, `nhss`, `sbi` | The 5GS side: a 5GC stub, the N5 policy API of the PCF, the service based interface of the HSS, and what those APIs share. |
| `nas` | SMS without the IMS: the NAS messages that carry a short message between the UE and the MME, or the AMF in 5GS. |
| `h248/h248test`, `kvstore/storetest`, `openapitest`, `rtptest` | Helpers that only the tests use. |
| `yamledit` | Edits the text of a configuration file in place, keeping its comments, for the generators that write the copies of `deploy/compose` in `deploy/k8s` and `deploy/interconnect`. |

### The HTTP APIs

Besides SIP and Diameter, the nodes talk HTTP: the maintenance API of each node, the OAM API and the interface of the OAM towards an OSS, the provisioning API of the HSS, the API of the TCE, the Lab, the UE simulators and the media relays. [The HTTP APIs](apis.md) tells which of them follow a 3GPP specification and which are this project's own, each with its OpenAPI file.

## Other ways to run it

| Directory | What it does |
| --- | --- |
| [deploy/chaos](../../../deploy/chaos/README.md) | Faults on purpose: a node that stops or freezes, lost packets, a network split. |
| [deploy/observability](../../../deploy/observability/README.md) | Prometheus and Grafana beside the Compose project. |
| [deploy/k8s](../../../deploy/k8s/README.md) | The same IMS on a local Kubernetes cluster made with kind. |
| [deploy/cloud](../../../deploy/cloud/README.md) | Definitions for cloud resources. Applying them costs money. |

### The state of the users in a store outside the nodes

`deploy/redundancy/redundancy.yaml` adds a Valkey server to the project, and gives a `store` section that names it to every node that holds the state of users: the HSS, the S-CSCF, the P-CSCF, the IP-SM-GW, the Service Centre of SMS, the MMTel AS, the MRFC and the two media relays, the IMS-AGW and the MRFP. Start the project with that file on top of `compose.yaml`:

```sh
export COMPOSE_FILE=compose.yaml:deploy/redundancy/redundancy.yaml COMPOSE_PATH_SEPARATOR=:
docker compose up -d --build
```

Every command of the guides then runs on that deployment. In a shell without the variable, pass `-f compose.yaml -f deploy/redundancy/redundancy.yaml` to each `docker compose` instead. The nodes keep their addresses, their configuration apart from the `store` section, and their messages, so the capture reads as it does in the guides. What changes is where each node puts what it learns.

Before a UE registers, wait until the I-CSCF and the S-CSCF have opened their Diameter connections to the HSS, as in [The first commands](#the-first-commands): `docker compose logs icscf | grep I-Open` and `docker compose logs scscf | grep I-Open` each print a line once they have. Then run a UE that stays registered, in the background:

```sh
docker compose run -d --name registered-ue ue register
```

`ue register` with no `-deregister-after` stays registered until it is stopped. Read before the registration has finished, the store may not hold its key yet, so wait for the end of the registration in the log of the UE: `docker logs registered-ue | grep '"msg":"registered"'` prints a line once the UE is registered. Then read the keys of the store:

```sh
docker compose exec valkey valkey-cli --scan --pattern 'ims:*'
```

The registration stays while you look. Each key is the prefix of this deployment, the role that wrote it, the kind of item, and the name it is found by. Among them are these three, each found by the private identity of subscriber 1:

```text
ims:hss:subscriber:001010000000001@ims.mnc001.mcc001.3gppnetwork.org
ims:scscf:registration:001010000000001@ims.mnc001.mcc001.3gppnetwork.org
ims:pcscf:reg-subscription:001010000000001@ims.mnc001.mcc001.3gppnetwork.org
```

A `:` inside a name, as in a SIP URI or a Call-ID, is written `%3A`, so that the parts of a key stay apart. An item is kept as a hash with the value and a version, and the value is JSON:

```sh
docker compose exec valkey valkey-cli hget \
  ims:scscf:registration:001010000000001@ims.mnc001.mcc001.3gppnetwork.org value
```

That is the registration the S-CSCF would otherwise hold in its own memory: the contact of the UE, when the registration expires, and the user profile that the HSS sent over Cx. `docker stop registered-ue` deregisters the UE, and the next scan finds the registration gone, while the subscriber of the HSS stays.

A node recreated under the same name and address goes on from the store. [Calls to a UE after the P-CSCF is recreated](registration.md#calls-to-a-ue-after-the-p-cscf-is-recreated) compares that with the default deployment. Afterwards, clean up as the guides do, with the variable still set:

```sh
docker rm registered-ue
docker compose --profile ue down -v --remove-orphans
unset COMPOSE_FILE COMPOSE_PATH_SEPARATOR
```

The `-v` deletes the volume of the store with the nodes, so the next start begins with nothing stored. `deploy/redundancy/redundancy.yaml` defines that volume, so the variables go only after the clean-up.

### The media relay controlled over H.248

A media relay is a media gateway that the node handling the call drives from outside. The P-CSCF does that over a small HTTP control API of this project, and `deploy/h248/h248.yaml` switches it to H.248 (ITU-T H.248.1), the standard protocol for the task, which 3GPP profiles for this reference point as Iq (TS 29.334). The messages carry the same procedures, so the same call looks the same everywhere else and only the control between the two nodes changes. Start the project with that file on top of `compose.yaml`:

```sh
export COMPOSE_FILE=compose.yaml:deploy/h248/h248.yaml COMPOSE_PATH_SEPARATOR=:
docker compose up -d --build
```

Every command of the guides then runs on that deployment. In a shell without the variable, pass `-f compose.yaml -f deploy/h248/h248.yaml` to each `docker compose` instead.

Two sections change. The P-CSCF reads `h248` in place of `media_relays`:

```yaml
pcscf:
  h248:
    listen: 0.0.0.0:2944
```

It names no relay. Each relay registers with the P-CSCF itself, and the ID of a context names the relay that holds it, so relays can be added and taken away without this file. A relay registers with one P-CSCF, though, and only that one can change or release the contexts it holds there. So a P-CSCF that controls media this way runs as one node, and its configuration does not take the store of the deployment above; it refuses it rather than let a call reach a node that cannot release its context. The media relay reads `h248` in place of `control`, the address of the HTTP API, which it then does not serve:

```yaml
agw:
  h248:
    listen: 0.0.0.0:2944
    host: agw.ims.mnc001.mcc001.3gppnetwork.org
    controller: pcscf.ims.mnc001.mcc001.3gppnetwork.org:2944
```

Port 2944 is the standard port for the text encoding of H.248, and nothing encrypts the messages, so Wireshark reads them in the capture as `megaco`. First make one call as [Follow a voice call through the IMS](call.md#make-a-call) shows, then look at the control of H.248 with this command:

```sh
docker compose exec capture sh -c 'tshark -r "$(ls -t /captures/ims-*.pcap | head -n 1)" -Y megaco'
```

The output holds the whole life of the control between the two nodes:

- `ServiceChange=ROOT` from the relay, which is how it tells the P-CSCF that it has started and has no contexts, and the P-CSCF's reply accepting it. `ROOT` is the termination that stands for the whole gateway.
- `Modify=ROOT` from the P-CSCF, which asks the relay to report when it has heard nothing from the P-CSCF for a while.
- `AuditValue` on `ROOT` from the P-CSCF every ten seconds, asking for nothing: the message it sends when it has nothing else to send, so that neither side takes the other for lost.
- For each call, `Add=ip/1/access/$` and `Add=ip/1/core/$` in one transaction: the P-CSCF asks for a context with a termination towards the UE and one towards the rest of the network, and leaves the identifiers, the address and the ports to the relay, which is what `$` means. The relay answers with what it chose, and the P-CSCF writes that address and port into the SDP it passes on, as it does with the HTTP API.
- `Modify=ip/1/access/…` and `Modify=ip/1/core/…`, which tell each termination where its party takes the media, from the SDP of that party.
- `Subtract=*` when the call ends, which releases both terminations of the context at once.

The same call over the HTTP API is in [a voice call](call.md). Reading the two captures side by side shows one call controlled in two protocols: `Add`, `Modify` and `Subtract` here, and the requests of the HTTP API there.

When you are done, clean up with the variables still set, then remove them:

```sh
docker compose --profile ue down -v --remove-orphans
unset COMPOSE_FILE COMPOSE_PATH_SEPARATOR
```

## How the whole setup is built

These choices hold in every guide.

- **Signaling is not encrypted by default.** Wireshark decodes every SIP, Diameter and DNS message in the capture without keys or extra settings.
- **The nodes use the standard port numbers.** SIP on 5060, Diameter on 3868, DNS on 53, so Wireshark picks the right dissector by the port.
- **Configuration selects the role.** One image runs every IMS role. The file of a node says whether it is a P-CSCF, an I-CSCF, an S-CSCF, an application server or something else, so a node can take several roles at once.
- **A role can grow to several nodes.** A commercial network runs many nodes of each role, and the roles here are built for that too. The Compose project runs one node of each, which is enough to follow the messages.

  A node that reaches the HSS over Cx or Sh can name several instances of it under `peers`, each with its own `origin_host` and with `kind: hss`, which tells them from the `kind: pcrf` peer that a P-CSCF on the same node reaches over Rx: every instance serves every subscriber, so the node sends to the first one whose connection is open, and sends the request again to the next one when that instance does not answer, has closed its connection, or answers DIAMETER_TOO_BUSY. The request it sends again carries the T bit of the Diameter header, which tells the instance that gets it that it may be a copy of one the first instance is still working on (RFC 6733 5.5.4).

  Once the S-CSCF knows which instance serves a user, it names that instance in the Destination-Host of the requests of that registration (TS 29.229 5.5), and those go to that instance alone: a request with a fixed destination cannot be taken over. So a registration that has begun stays with the instance that answered, and a user whose instance stops registers again, which starts at whichever instance answers next.
- **Where a node keeps the state of its users is configuration.** The roles that hold such state keep it behind a `Store`:

  | Role | What it keeps behind the `Store` |
  | --- | --- |
  | S-CSCF | Its registrations. |
  | P-CSCF | The IP association of each UE, and its own subscription to that UE's registration state. |
  | HSS | Its subscribers, and the settings that its maintenance API changes. |
  | IP-SM-GW | Its short messages on their way. |
  | Service Centre of SMS | The short messages it holds for each recipient. |
  | MMTel AS | Its calls, and the conferences it is the focus of, with their participants and subscriptions. |
  | IBCF | Its calls. |
  | MRFC | The context of the MRFP that mixes each conference. |
  | Media relay | The contexts whose RTP ports it holds. |

  A node whose configuration file has a `store` section of kind `valkey` keeps it in the Valkey server the section names, where a node recreated under the same name finds what the earlier one left. Without the section, as in the Compose project of these guides, each node keeps the state in the memory of its own process, and it goes with the process.

  The S-CSCF, the HSS and the IP-SM-GW also take the lock of a user there, so that only one node of the role handles the registration or the subscription data of a given user at a time, while the others go on serving everybody else.

  An expiry that calls for an action when its time comes, such as the end of a registration or of a subscription to one, is kept with that state as a time: each node looks once a second for the ones whose time has come and takes on those it finds, so a node that starts in place of another handles the expiries that one was watching.
