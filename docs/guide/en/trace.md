# Trace the signalling of one subscriber

[日本語](../ja/trace.md)

The capture and the HEP copies of the Lab hold every message of every user. An operator who has to look into the calls of one subscriber, after a complaint for example, asks the network for that subscriber's signalling alone. 3GPP calls this a subscriber trace. The operator activates it from the management system, the network elements that serve the subscriber record the subscriber's messages, and they send what they recorded as files to a collector. In this network the OAM activates the trace on the S-CSCF and the P-CSCF, the two record, and they send the files over FTP to the `tce` node. The operator reads the files through the OAM.

The guide follows these editions: TS 32.421 V19.4.0 (the requirements of trace), TS 32.422 V20.3.0 (its control and configuration), TS 32.423 V20.1.0 (the trace data and its files), TS 32.441 V19.0.0 (the requirements of trace management), TS 28.622 V20.4.0 (the trace job of the management services), TS 24.229 V20.1.0 and TS 24.323 V19.0.0 (service level tracing, which this network does not implement). The spellings of the values of a trace job are those of the OpenAPI file `TS28623_TraceControlNrm.yaml` 19.5.0 in the archive of TS 28.623 V20.3.0. Clause numbers below refer to those editions.

## Before you start

- You have read [Follow a UE registering with the IMS](registration.md) and [Follow a voice call through the IMS](call.md). The call of this guide is the call of that guide, and it goes through the MMTel AS of each user, as [A B2BUA, not a proxy](mmtel.md#a-b2bua-not-a-proxy-one-call-three-dialogs) shows.
- The abbreviations are explained in the [glossary](../../glossary.md).

Start the network, and wait until the nodes have opened their Diameter connections to the HSS, as [the first commands](README.md#the-first-commands) say:

```sh
docker compose up -d --build
```

## Who does what in a trace

TS 32.422 4.1.1.5 lets the management system activate a trace on the S-CSCF and the P-CSCF directly. This is a management based activation: the element manager sends each network element the parameters of the trace, and the element saves them and records by them.

| Part | In this network | What it does |
| --- | --- | --- |
| The element manager (EM) | The OAM, the `oam` service | Makes a trace job for one subscriber, chooses its Trace Reference, and sends the activation to every S-CSCF and P-CSCF of its inventory over their maintenance API. Reads the files of the job from the TCE for the operator. |
| The network elements (NE) | The S-CSCF and the P-CSCF | Each keeps the Trace Session, records the subscriber's messages on the interfaces of the trace, and sends each recording as one file. |
| The Trace Collection Entity (TCE) | The `tce` service, 172.28.0.67 | Takes the files over FTP, checks them, and keeps them by their Trace Reference. |

Four names come back in every step:

- The **Trace Session** is the trace that the activation starts on the network elements. The **Trace Reference** names it: the MCC and the MNC of the PLMN, then a Trace ID of three octets (TS 32.422 5.6). The OAM of this network is in the test PLMN 001/01, so every Trace Reference starts with `00F110`, the MCC and the MNC in BCD as the file names write them (TS 32.423 B.1).
- A **Trace Recording Session** is one recording inside the Trace Session: here, one call or one other transaction of the subscriber. Each element numbers its recordings with a **Trace Recording Session Reference** of two octets (TS 32.422 5.7), unique within the Trace Session (TS 32.421 5.3.2).
- The **Trace Depth** says how much of each message is recorded (TS 32.421 4.1, TS 32.422 5.3). This network records at `Maximum`: every message whole, as it crossed the wire.
- The **TCE** is where the files go. The activation names it by its IP address (TS 32.422 5.9), which the OAM puts in from its own configuration.

## From the activation to the deactivation

UE 1, subscriber 1, is the target. It calls UE 2 and hangs up. The drawing leaves out the I-CSCF and the MMTel AS, which the call crosses too.

```text
 UE 1         P-CSCF        S-CSCF         TCE           OAM
   |             |             |             |             |  POST /oam/v1/trace-jobs (1)
   |             |<----------------------------------------|  PUT .../pcscf/trace-sessions/00F1102CEE64 (2)
   |             |---------------------------------------->|  201
   |             |             |<--------------------------|  PUT .../scscf/trace-sessions/00F1102CEE64 (2)
   |             |             |-------------------------->|  201
   |-INVITE----->|             |             |             |  (3) the P-CSCF starts a recording
   |             |-INVITE----->|             |             |  (3) the S-CSCF starts a recording
   |<============|=============|             |             |  183, PRACK, 180, 200, ACK, recorded (4)
   |-BYE-------->|-BYE-------->|             |             |  the S-CSCF sends the BYE on to the MMTel AS
   |             |             |             |             |  (5) the 200 (BYE) of the MMTel AS ends the S-CSCF's recording
   |             |<-200 (BYE)--|             |             |  (5) this 200 ends the P-CSCF's recording
   |<-200 (BYE)--|             |             |             |  within T4, so still recorded
   |             |   T4, 5 s later           |             |
   |             |-FTP STOR ...-PCSCF.pcscf.00F1102CEE64.3->|  (6)
   |             |<------------------------226-------------|
   |             |             |-FTP STOR ...-SCSCF...---->|  (6)
   |             |             |<------------226-----------|
   |             |             |             |<------------|  GET /tce/v1/trace-sessions/00F1102CEE64/files (7)
   |             |             |             |------------>|  200
   |             |<----------------------------------------|  DELETE .../pcscf/trace-sessions/00F1102CEE64 (8)
   |             |             |<--------------------------|  DELETE .../scscf/trace-sessions/00F1102CEE64 (8)
```

1. The operator makes a trace job on the OAM: the target, the depth, and the interfaces if not all of them. Making the job is the activation, as making a `TraceJob` is in TS 28.622 4.3.30. The OAM chooses the Trace Reference and writes the job in its own store.
2. The OAM sends the activation to every node of its inventory with the role `scscf` or `pcscf`, with `PUT /maintenance/v1/functions/{role}/trace-sessions/{traceReference}`. Each node starts the Trace Session and saves its parameters (TS 32.422 4.1.1.5). This project saves them in the store of the role, so that every instance of the role reads them.
3. The first INVITE of UE 1 starts a recording at the P-CSCF and at the S-CSCF, each with a Trace Recording Session Reference of its own. TS 32.422 5.1 starts a recording with an initial SIP request that matches the start condition. Which requests match is this project's rule: a request outside a dialog that serves the target.
4. Each node keeps every message of that Call-ID that it sends or receives on the interfaces of the trace, in the store of its role.
5. A recording that an INVITE started ends with the first final response to a BYE that the node sends or receives: at the P-CSCF the 200 (BYE) that comes from the S-CSCF, at the S-CSCF the 200 (BYE) that comes back from the MMTel AS. It also ends when the node sends a final response of 300 or more to that INVITE, as for a call that is turned down. A recording that another request started, such as a REGISTER, ends with the final response that the node sends to that request. Every recording ends an hour after it started at the latest. The recording still takes the messages of its Call-ID for T4, 5 seconds (RFC 3261 17.1.2.2), for those that cross the node a moment late, such as the 200 (BYE) that the P-CSCF sends on to UE 1. TS 32.422 5.1 ends a recording with the sending of a final response to a BYE or another request, the expiry of a timer, or a stop event that the management system sets; the rule above is this project's, and it also counts a final response to a BYE that the node receives, since a node that releases a call itself only receives one.
6. Then one instance of the role writes the recording as an XML file of TS 32.423 Annex A, names it after B.1, and sends it to the TCE over FTP (TS 32.421 5.5), with the command `STOR` (RFC 959 4.1.3). The TCE answers 226 once it has the file. When to send is left to the product (TS 32.422 7.1.1); here a node sends each file once its recording has ended, T4 after the response that ended it.
7. The operator opens the job, and the OAM reads its files from the TCE.
8. The operator deactivates the job. The OAM sends `DELETE` on the same path to the same nodes, which start no recording for it from then on.

## Run it

The OAM API is on no address of the host, since it asks for no password, so the requests go from inside the container of the OAM. BusyBox `wget` sends no method but `GET` and `POST`, and the `DELETE` that removes a job is one it cannot send. So every request here, the `POST` with a body included, is written out to `nc`, as in [Run the network from the OAM](registration.md#run-the-network-from-the-oam).

1. Make the trace job. A job traces one subscriber, given as one Public User Identity, which must be test data:

   ```sh
   docker compose exec oam sh -c '
   body="{\"trace_target\":{\"trace_target_type\":\"PUBLIC_ID\",\"trace_target_value_list\":[\"sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org\"]},\"trace_depth\":\"Maximum\",\"triggering_events\":[\"SIPSESSION_STANDALONETRANSACTION\"],\"job_type\":\"TRACE_ONLY\",\"trace_reporting_format\":\"FILE_BASED\",\"operator\":\"learner\"}"
   printf "POST /oam/v1/trace-jobs HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8080'
   ```

   The names of the attributes are those of TS 28.622, in small letters with `_`: of the `TraceJob` (4.3.30), and `trace_depth`, `list_of_interfaces` and `triggering_events`, which TS 28.622 puts in the `traceConfig` of the job (4.3.57) and this body has at its top level. The values are spelled as in the OpenAPI file of TS 28.623. `SIPSESSION_STANDALONETRANSACTION` is its spelling of the one triggering event of an IMS network element, which TS 32.422 5.1 calls "SIP session or standalone transaction", and `TRACE_ONLY` and `FILE_BASED` say that the job is a trace whose records come as files. Without `list_of_interfaces`, each role records every interface that TS 32.422 5.5 lists for it. The answer is 201 with the job:

   ```json
   {"trace_reference":"00F1102CEE64","state":"ACTIVE",
    "trace_target":{"trace_target_type":"PUBLIC_ID","trace_target_value_list":["sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org"]},
    "trace_depth":"Maximum","triggering_events":["SIPSESSION_STANDALONETRANSACTION"],
    "trace_collection_entity_ip_address":"172.28.0.67","job_type":"TRACE_ONLY","trace_reporting_format":"FILE_BASED",
    "operator":"learner","created_at":"2026-12-04T04:31:56.669143687Z",
    "nodes":[{"node":"scscf","role":"scscf","url":"http://scscf.ims.mnc001.mcc001.3gppnetwork.org:8085","activation":{"at":"2026-12-04T04:31:56.67326394Z"}},
             {"node":"pcscf","role":"pcscf","url":"http://pcscf.ims.mnc001.mcc001.3gppnetwork.org:8085","activation":{"at":"2026-12-04T04:31:56.67326394Z"}}]}
   ```

   Your Trace Reference differs: the OAM picks the Trace ID at random. `nodes` holds what each node answered to the activation; a node that failed has an `error` there, and `POST /oam/v1/trace-jobs/{traceReference}/resend` sends it the activation again. A second job for the same subscriber is refused with 409 until every node has deactivated the first.

2. In one terminal, let UE 2 wait for a call:

   ```sh
   docker compose run --rm ue2 answer \
     -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-2
   ```

3. In another terminal, call UE 2 from UE 1. UE 1 registers, calls, hangs up after a 3-second tone, and deregisters:

   ```sh
   docker compose run --rm ue call -tone 3s tel:+12025550102
   ```

4. About ten seconds after the call, list the files of the job, with the Trace Reference of your job:

   ```sh
   docker compose exec oam wget -qO - http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files
   ```

   The answer lists 13 files, the earliest first. Each entry gives the parts of the name, and the size:

   ```json
   {"files":[{"file_name":"A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.0","start":"2026-12-04T04:32:06Z","sender_type":"PCSCF","sender_name":"pcscf","trace_reference":"00F1102CEE64","trace_recording_session_reference":"0","size":7934},
   ...
   ```

   [What one call leaves in the TCE](#what-one-call-leaves-in-the-tce) says which file holds what.

5. Read the messages of the file of the call at the P-CSCF, the one whose Trace Recording Session Reference is 3 here:

   ```sh
   docker compose exec oam wget -qO - \
     http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files/A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.3/messages
   ```

   Each message has the interface it crossed, its name, its time, the two ends, and its SIP text. The 22 messages of this file, in short:

   ```text
   Gm  INVITE                172.28.0.100:48772 -> 172.28.0.40:5060 (PCSCF)
   Mw  INVITE                172.28.0.40:40420 (PCSCF) -> 172.28.0.30:5060
   Mw  183 Session Progress  172.28.0.30:5060 -> 172.28.0.40:40420 (PCSCF)
   Gm  183 Session Progress  172.28.0.40:5060 (PCSCF) -> 172.28.0.100:48772
   Gm  PRACK                 172.28.0.100:5060 -> 172.28.0.40:5060 (PCSCF)
   Mw  PRACK                 172.28.0.40:5060 (PCSCF) -> 172.28.0.30:5060
   ...
   Gm  BYE                   172.28.0.100:5060 -> 172.28.0.40:5060 (PCSCF)
   Mw  BYE                   172.28.0.40:5060 (PCSCF) -> 172.28.0.30:5060
   Mw  200 OK                172.28.0.30:5060 -> 172.28.0.40:5060 (PCSCF)
   Gm  200 OK                172.28.0.40:5060 (PCSCF) -> 172.28.0.100:5060
   ```

   Each end is the IP address and port of a node. The INVITE and its responses went over TCP, since the INVITE is larger than 1300 bytes (RFC 3261 18.1.1). The node writes its own type, `PCSCF`, beside its own end.

6. The file itself, as the TCE took it, is the same path without `/messages`:

   ```sh
   docker compose exec -T oam wget -qO - \
     http://127.0.0.1:8080/oam/v1/trace-jobs/00F1102CEE64/files/A20261204.043206+0000-PCSCF.pcscf.00F1102CEE64.3 >trace.xml
   ```

   ```xml
   <traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">
     <fileHeader fileFormatVersion="32.423 V20.1">
       <fileSender elementType="PCSCF"></fileSender>
       <traceCollec beginTime="2026-12-04T04:32:06.350148394Z"></traceCollec>
     </fileHeader>
     <traceRecSession traceRecSessionRef="0003" stime="2026-12-04T04:32:06.350148394Z">
       <msg function="Gm" name="INVITE" changeTime="0.000" vendorSpecific="false">
         <initiator>172.28.0.100:48772</initiator>
         <target type="PCSCF">172.28.0.40:5060</target>
         <rawMsg protocol="SIP" version="2.0">494E564954452074656C3A2B...</rawMsg>
   ```

   `rawMsg` is the message in hex, which TS 32.423 A.1 asks for at depth Maximum, and `function` is the interface. The messages answer of step 5 turns the hex back into SIP text.

7. Now have UE 2 call UE 3, a call that does not involve UE 1. In one terminal:

   ```sh
   docker compose run --rm ue3 answer \
     -impi 001010000000003@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550103@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-3
   ```

   In another:

   ```sh
   docker compose run --rm ue2 call \
     -impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org \
     -impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org \
     -password test-password-2 -tone 3s tel:+12025550103
   ```

   The list of step 4 still has 13 files. The trace has nothing of UE 2's call, which the capture and the Lab show in full.

8. Deactivate the job:

   ```sh
   docker compose exec oam sh -c '
   body="{\"operator\":\"learner\"}"
   printf "POST /oam/v1/trace-jobs/00F1102CEE64/deactivate HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#body}\r\n\r\n%s" "$body" |
     nc -w 5 127.0.0.1 8080'
   ```

   The answer is 200 with the job in the state `DEACTIVATED`, and each node with a `deactivation` beside its `activation`. A call of UE 1 now adds no file. The job stays, with its files, so that they can still be read. A Trace Session that a node has deactivated shows as deactivated when the node itself is asked:

   ```sh
   docker compose exec pcscf wget -qO - http://127.0.0.1:8085/maintenance/v1/functions/pcscf/trace-sessions/00F1102CEE64
   ```

9. To remove a job that every node has deactivated, with its files in the TCE, send `DELETE /oam/v1/trace-jobs/{traceReference}`; the answer is 204:

   ```sh
   docker compose exec oam sh -c 'printf "DELETE /oam/v1/trace-jobs/00F1102CEE64 HTTP/1.0\r\n\r\n" | nc -w 5 127.0.0.1 8080'
   ```

## The same steps on the OAM screen

The OAM serves its screen on the listener of its API, port 8080 of its container, and that port is on no address of the host. To look at the screen, publish the port on the loopback address of your machine for as long as you need it, as the Lab is published. This command recreates the OAM container with the port; the jobs stay, since the OAM keeps them in its volume:

```sh
docker compose -f compose.yaml -f - up -d --no-deps oam <<'EOF'
services:
  oam:
    ports:
      - "127.0.0.1:8081:8080"
EOF
```

Open <http://localhost:8081> and go to **Subscriber trace**:

- **New trace job** makes a job. Type the Public User Identity of the subscriber, keep the depth `Maximum`, and tick interfaces only to record fewer than all of them. **Activate…** shows the job and the nodes it goes to before it sends anything.
- **Trace jobs** lists the jobs with their state and what each node answered. **Files** opens the files of a job, **Deactivate…** deactivates it, **Resend…** sends the activation or the deactivation again to a node that did not answer it with success, and **Remove…** removes a deactivated job with its files.
- The files of a job list the sender type, the sender name, the Trace Recording Session Reference, the start and the size of each file. **Messages** lists the messages of a file, **SIP text** shows one message as SIP, and **Save XML** saves the file as the TCE received it.

When you are done, recreate the OAM container without the port:

```sh
docker compose up -d --no-deps oam
```

## What one call leaves in the TCE

The `ue call` of step 3 registers UE 1, subscribes to its registration state, makes the call and deregisters. The trace keeps all of it, in 13 files. Each file is one Trace Recording Session. A recording that an INVITE started holds the whole call of its Call-ID. A recording that another request started holds that one transaction, so each REGISTER with its final response is a file of its own, even with the same Call-ID: SIP Digest asks for the REGISTER twice, once for the 401 and once for the 200 (see [Follow a UE registering with the IMS](registration.md)).

| Sender | First request, CSeq | Whose Call-ID | Interfaces | What it is |
| --- | --- | --- | --- | --- |
| P-CSCF | REGISTER, 1 | UE 1 | Gm, Mw | The first REGISTER and its 401 |
| P-CSCF | REGISTER, 2 | UE 1 | Gm, Mw | The REGISTER with the answer to the challenge, and its 200 |
| P-CSCF | SUBSCRIBE, 1 | UE 1 | Gm, Mw | UE 1 subscribes to its registration state |
| P-CSCF | INVITE, 1 | UE 1 | Gm, Mw | The call, from the INVITE to the 200 OK of the BYE |
| P-CSCF | REGISTER, 3 | UE 1 | Gm, Mw | The deregistration |
| S-CSCF | REGISTER, 1 | UE 1 | Mw | The first REGISTER and its 401 |
| S-CSCF | REGISTER, 2 | UE 1 | Mw | The second REGISTER and its 200 |
| S-CSCF | SUBSCRIBE, 1 | UE 1 | Mw | UE 1's subscription, which the P-CSCF forwards |
| S-CSCF | SUBSCRIBE, 1 | The P-CSCF | Mw | The P-CSCF subscribes to UE 1's registration state |
| S-CSCF | SUBSCRIBE, 1 | The IP-SM-GW | Mw | The IP-SM-GW subscribes to UE 1's registration state |
| S-CSCF | INVITE, 1 | UE 1 | Mw | The call between the P-CSCF and the S-CSCF |
| S-CSCF | INVITE, 1 | The MMTel AS | Mw | The leg that the MMTel AS of UE 1 sends back with a Call-ID of its own, between the S-CSCF and the I-CSCF |
| S-CSCF | REGISTER, 3 | UE 1 | Mw | The deregistration |

- The S-CSCF has more files than the P-CSCF. The SUBSCRIBEs of the P-CSCF and of the IP-SM-GW go to the S-CSCF through the I-CSCF, so the P-CSCF does not see them, and its own SUBSCRIBE is not a request that it receives. The P-CSCF only sees UE 1's leg of the call.
- The MMTel AS is a B2BUA, so one call has a Call-ID on each leg. The S-CSCF records UE 1's leg and the leg that UE 1's AS sends back, because it serves UE 1 on both. It does not record the leg that UE 2's AS makes towards UE 2: there it serves UE 2.
- No message of a file is between the S-CSCF and the MMTel AS or the IP-SM-GW. That is ISC, which TS 32.422 5.5 does not list for the S-CSCF. Diameter, Cx and Rx, is not on the list either.
- The S-CSCF records Mw alone. Of its interfaces Mw, Mg, Mr and Mi (TS 32.422 5.5), this network has only Mw: it has no BGCF and no MGCF, and the MMTel AS reaches the MRFC itself.
- The NOTIFYs of the subscriptions are in no file. A recording that a SUBSCRIBE started ends with the final response that the node sends to that SUBSCRIBE, as the table of simplifications says.

## What the standard fixes and what this project chose

| Subject | What the standard says | What this project does |
| --- | --- | --- |
| How the files travel | FTP or secure FTP for the trace records of file-based reporting (TS 32.421 5.5). | FTP on port 21, in the clear, so that the capture shows each file. The node opens the data connection itself with `EPSV` (RFC 2428). |
| SenderType in the file name | The type of the NE by the attribute `managedElementType` of TS 32.622 (TS 32.423 B.1). | `SCSCF` and `PCSCF`, the names of the managed functions `SCSCFFunction` and `PCSCFFunction` without `Function`. |
| SenderName in the file name | The identifier of the NE that recorded and sent the file (TS 32.423 B.1). | The `node` name of the node's configuration, `scscf` and `pcscf`. The instances of a role that share one store record into the same recordings, so together they are one NE, and any of them may send the file. |
| Keys in a file | 0 in place of the keys of TS 33.401 6.2 and TS 33.501 6.2.2.1, which are the keys of EPS and 5GS, since the TCE may lie outside the secure domain of the operator (TS 32.423 4.1). | The same rule for `ck` and `ik`, the keys of IMS AKA in the 401 that the S-CSCF sends to the P-CSCF: their values become zeros of the same length. The reason of 4.1 holds for them too. |
| The depth | Maximum records the messages whole; Minimum and Medium record a decoded part of them (TS 32.421 4.1). TS 32.423 chapter 4 lists the parts to record for many types of NE, none for the S-CSCF or the P-CSCF, and 4.7 and 4.8 are Void. | `Maximum`, and `MaximumWithoutVendorSpecificExtension`, which records the same here. |
| Which request starts a recording, and which response ends it | An initial SIP request that matches the start event starts it; the sending of a final response to a BYE or another request, the expiry of a timer, or a stop event ends it (TS 32.422 5.1). See [When a recording starts and ends in the standard](#when-a-recording-starts-and-ends-in-the-standard). | This project's rule. A request outside a dialog that serves the target starts it. See [When a recording starts and ends in this project](#when-a-recording-starts-and-ends-in-this-project). |
| What `rawMsg` holds for SIP | The message in hex (TS 32.423 A.1). TS 32.423 says nothing else of SIP. | `protocol="SIP"`, `version="2.0"`, and the octets as they crossed the wire. |
| When a file is sent | Left to the product (TS 32.422 7.1.1). | T4 after the response that ended the recording, by one instance of the role. |
| How the TCE keeps and serves the files | Left to the product (TS 32.423 B.2). | One directory per Trace Reference, and an HTTP API that lists, serves and deletes the files, which the OAM reads for the operator. |
| How a trace job is deactivated | The MnS consumer deletes the `TraceJob` (TS 28.622 4.3.30.1). | The deactivation keeps the job, in the state `DEACTIVATED`, so that its files can still be read; removing it is a step of its own. |
| The traced user in the file | The trace record files identify the subscriber (TS 32.441 5.1). TS 32.423 A.1 lists the Public User Identity as a type of the `ue` element, but the schema of A.2.2 makes its value a number. | No `ue` element: a SIP URI is not a number. The OAM job ties the Trace Reference to the subscriber. |

### When a recording starts and ends in the standard

For the activation by the management system, which this network uses, TS 32.422 5.1 leaves those events to the management system through the Trace IRP, and the Trace IRP points back to TS 32.422 for their values (TS 32.442 5.5.1): neither gives a rule to match a SIP request with.

Service level tracing has such a rule: a start trigger of From, To, ICSI, IARI, method and time (TS 24.323 5.11 to 5.18), which configures a UE or an S-CSCF, and with which logging begins with the initial request that creates a dialog (TS 24.229 4.8.1). This network does not implement service level tracing.

### When a recording starts and ends in this project

The identity compared is the To of a REGISTER; at the P-CSCF otherwise the identity that it asserts for a request from the UE, or the P-Called-Party-ID of a request to the UE; at the S-CSCF otherwise the served user.

A recording of an INVITE ends with the first final response to a BYE that the node sends or receives, or with a final response of 300 or more that the node sends to that INVITE; one of another request with the final response that the node sends to that request; every recording after an hour at the latest.

## The trace and the HEP copies side by side

The nodes of this network send a HEP copy of every message to the Lab (see [Copies for the Lab (HEP)](capture.md#copies-for-the-lab-hep)), and the trace does not replace them. The two answer different questions, and the same call can be read both ways.

| | HEP copies | Subscriber trace |
| --- | --- | --- |
| Who chooses | Nobody at the node. A node with a `hep` section sends every message, and the Lab sorts them by Call-ID. | The NE, which records the calls and transactions of the target that the OAM named. |
| When it arrives | At once, as each message is sent or received. | When the recording ends: one file, T4 after the response that ended it. |
| What it holds | Every SIP and Diameter message: Cx, Rx and ISC too. | The interfaces of TS 32.422 5.5 alone, which are Gm and Mw at the P-CSCF and Mw, Mg, Mr and Mi at the S-CSCF. In this network that is Gm and Mw at the P-CSCF and Mw alone at the S-CSCF: no message here crosses Mg, Mr or Mi. No Diameter. |
| Form | HEP3 over UDP to port 9060. | The XML of TS 32.423, over FTP to the TCE. |
| The standard | Outside 3GPP. | TS 32.421, TS 32.422 and TS 32.423. |
| Who reads it | The ladder and the registrations of the Lab. | The files of a job in the OAM. The Lab reads them too, to mark on its ladder the copies that a file holds. |
| Keys | The `ck` and `ik` of IMS AKA as they are. | The values of `ck` and `ik` as zeros. |
| When it loses something | A copy is dropped when the queue of the sender is full. | A message is lost when the queue of the recorder is full, when the store fails, or when the node cannot tell its interface; a file when every attempt to send it fails or the TCE turns it down. A request that the transaction layer took in as a retransmission is never recorded. |

To read one call both ways:

1. Take the Call-ID of a message of a file, from the messages of step 5, or from the INVITE of UE 1 in the capture.
2. In Wireshark, `sip.Call-ID == "<Call-ID>"` shows the messages of that Call-ID on the wire, and `udp.dstport == 9060 && udp contains "<Call-ID>"` shows the HEP copies of them. Wireshark has no HEP dissector, so the second filter finds the Call-ID in the bytes of the copies.
3. Compare. The capture has the INVITE between the S-CSCF and the MMTel AS; the file of the S-CSCF does not. The leg that the AS sends back has another Call-ID, and it is in another file. UE 2's call to UE 3 is in the capture and in the HEP copies, and in no file.

The Lab does the comparison on its ladder: tick **Trace files** above the ladder of the call, and each copy that a file holds gets a badge with its interface, and every other copy a `no file`. [Mark the copies that a subscriber trace recorded](lab.md#mark-the-copies-that-a-subscriber-trace-recorded) says how to read it, with this call as its example.

The keys show the other difference. In an IMS AKA registration, as in [The VoLTE call flow](volte.md), the 401 that the S-CSCF sends to the P-CSCF has `ck` and `ik` in its WWW-Authenticate header field. The HEP copy and the capture have the values; a trace file of that 401 has the same number of zeros in their place. The function `ZeroKeys` in [`internal/trace/recorder/keys.go`](../../../internal/trace/recorder/keys.go) does it, and its test `TestZeroKeys` in [`internal/trace/recorder/recorder_test.go`](../../../internal/trace/recorder/recorder_test.go) checks that the other octets of the message stay as they were.

## Wireshark display filters

| Filter | What it finds |
| --- | --- |
| `tcp.dstport == 8085 && tcp contains "/trace-sessions/"` | The activations and the deactivations that the OAM sends to the S-CSCF and the P-CSCF over their maintenance API. Not every Wireshark decodes port 8085 as HTTP, so the filter reads the bytes. |
| `ftp` | The control connections of FTP, from the S-CSCF and the P-CSCF to port 21 of the TCE. |
| `ftp.request.command == "PASS"` | The password of the account of the TCE, in the clear. |
| `ftp.response.code == 229` | The answer to `EPSV`, which names the port of the data connection, between 30000 and 30009. |
| `ftp.request.command == "STOR"` | The name of each file that a node sends. |
| `ftp.response.code == 226` | The TCE has the file. |
| `ftp-data` | The data connections, which carry the XML of each file. |
| `ftp.response.code >= 400` | A reply that refuses a login or a file. It must find nothing. |
| `http.request.uri contains "/tce/v1/trace-sessions/"` | The OAM reading the files of a job from the TCE, and the Lab reading them for its ladder. |
| `udp.dstport == 9060 && udp contains "<Call-ID>"` | The HEP copies of the messages of one Call-ID. |

`scripts/e2e-trace.sh` runs the steps of this guide on its own: UE 1's call, UE 2's call to UE 3, the deactivation and a call after it. It checks the 13 files of the table, their interfaces and their messages, that no file holds a Call-ID of UE 2's call, what the Lab marks on the ladders of the two calls, and the activation, the call, the upload and the deactivation in the capture. In that capture it checks what each row of this table finds, and runs the filters of the table themselves too: a filter that finds no frame fails the run, and so does one that finds a frame when its row says it must find nothing. It leaves the capture in `captures/`, and the files, their messages, what the Lab marked and the logs of the UEs in `e2e-out/trace/`.

## Where the code is

- [`internal/oam/tracejob.go`](../../../internal/oam/tracejob.go): the trace jobs of the OAM, and the activation and deactivation that it sends to the nodes. [`internal/oam/openapi.yaml`](../../../internal/oam/openapi.yaml) describes the API.
- [`internal/trace`](../../../internal/trace): the Trace Sessions of a role and the maintenance API that reaches them.
- [`internal/trace/recorder`](../../../internal/trace/recorder): the recordings, when each starts and ends, the files and the upload over FTP.
- [`internal/pcscf/record.go`](../../../internal/pcscf/record.go) and [`internal/scscf/record.go`](../../../internal/scscf/record.go): whom each role serves a request for, and which interface each message crossed.
- [`internal/tracefile`](../../../internal/tracefile): the names, the XML and the checks of the files of TS 32.423.
- [`internal/tce`](../../../internal/tce) and [`internal/ftp`](../../../internal/ftp): the TCE and its FTP server.
- [`web/oam/src/trace-panel.ts`](../../../web/oam/src/trace-panel.ts): the Subscriber trace part of the OAM screen.

The configuration that the trace takes:

- The `trace` section of the S-CSCF in [`deploy/compose/scscf.yaml`](../../../deploy/compose/scscf.yaml), and of the P-CSCF in [`deploy/compose/pcscf.yaml`](../../../deploy/compose/pcscf.yaml): the account, `ftp_user` and `ftp_password`, with which the node sends its files to the TCE. A node without it takes Trace Sessions over its maintenance API all the same, records nothing for them, and says so in a warning when it starts.
- `plmn` and `tce` in the `oam` section of [`deploy/compose/oam.yaml`](../../../deploy/compose/oam.yaml): the MCC and the MNC that begin every Trace Reference, and the URL of the API of the TCE, whose address the OAM puts in each job as the address of the TCE. Without either, the OAM answers every request about trace jobs with 503.
- The `tce` section in [`deploy/compose/tce.yaml`](../../../deploy/compose/tce.yaml): the FTP listener on port 21, the ports of the data connections, the account, the HTTP listener of the API and the directory of the files.

## What this project simplifies

| Where | What is left out | Why |
| --- | --- | --- |
| Recorder, TS 32.421 5.1 | Recording a request that the client sent again and that the transaction layer took in, although at depth Maximum a trace takes every signalling message of the traced user whole. | Such a copy never reaches the role, and a request without a To tag reaches a recording only through the role, which alone can tell whom it is for. |
| Recorder, TS 32.421 5.1 and TS 24.229 4.8.2 | Recording the requests of the dialog that a SUBSCRIBE or a REFER creates, such as the NOTIFYs, although the maximum of TS 24.229 4.8.2 records every request and response of the dialog. A recording that one of them started holds its transaction alone. | To tell when that dialog ends, the recorder would need the state of the subscription. |
| Recorder, the implicit registration set | Starting a recording for another identity of the implicit registration set of the target. A request that a role serves for such an identity starts nothing. | The role names the identities that it uses for the request, and the recorder looks up those alone, so that each lookup is a key of one request. |
| Recorder, TS 32.422 4.12 and TS 32.421 5.3.1 | The Trace failure notification file, which tells the TCE that a Trace Session or a recording failed to start or stop, or that a file is lost. | A failure to activate or deactivate goes back to the OAM in the answer of the maintenance API, and shows in the job. A recording that does not start and a file that is dropped show in the metrics and the log of the node. |
| OAM, TS 28.622 4.3.30.4 and TS 32.442 5.3.1.1 | `notifyFileReady` and `notifyFilePreparationError` for the files of a trace job. | The TCE tells the OAM of no file. The OAM reads the list from the TCE whenever the operator opens the job. |
| Trace file, TS 32.441 5.1 and TS 32.421 5.3.2 | The identity of the traced user in the file: there is no `ue` element. | The `ue` element of TS 32.423 A.1 is for that identity, but the schema of A.2.2 makes its value a number, which a SIP URI is not. The OAM job ties the Trace Reference to the user. |
| Trace file, TS 32.423 A.1 | The name that identifies the element, its Local Distinguished Name (LDN), in `initiator` and `target`: both give the IP address and port of the element. | The nodes here are named by no Network Resource Model, and so have no LDN. |
| FTP, RFC 959 5.1 and 3.2 | The commands `PORT`, `EPRT` and `RETR`. The TCE answers them 502. | The nodes always open the data connection with `EPSV`, and nothing reads a file back over FTP. |
| FTP, RFC 959 5.1 and 3.1.2.2 | The record structure, `STRU R`. The TCE answers it 504. | A trace file is one stream of octets. |
| TCE, TS 32.600 4.2.1.1 | Authentication and authorisation on the HTTP API of the TCE, and TLS on it and on FTP, although the files hold the signalling of the traced users. | The API and port 21 are on the network of the nodes alone and on no address of the host, and every interface here runs in the clear so that a capture can be read. The FTP server asks for its account, whose password FTP sends in the clear. |

## Clean up

```sh
docker compose --profile ue --profile phones --profile volte --profile oss down -v --remove-orphans
```

This stops the nodes and the UEs of every profile and keeps the images, so the next guide starts without a new build. The `-v` deletes the volumes of the OAM and of the TCE, and with them the trace jobs and the trace files.
