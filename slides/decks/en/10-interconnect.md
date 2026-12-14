---
title: Two IMS networks joined at the border
footer: ims-practice 10. Two networks
lang: en
format: visual
---

```ims-model
nodes:
  # Network A (ims0, 172.28.0.0/24)
  - {id: mmtel-a, label: MMTel AS, role: services and conferences, at: [0, 0]}
  - {id: dns-a, label: DNS-A, role: answers the ENUM, at: [0.9, 0]}
  - {id: ue-a1, label: UE A1, role: the UE that calls, at: [0, 1]}
  - {id: scscf-a, label: S-CSCF-A, role: the originating side, at: [0.9, 1]}
  - id: ibcf-a
    label: IBCF-A
    role: the border of network A
    at: [1.8, 1]
    parts:
      - {id: inner, label: Internal UA, at: [0, 0]}
      - {id: outer, label: External UA, at: [1, 0]}
  - {id: ipsmgw-a, label: IP-SM-GW-A, role: the SMS AS of network A, at: [0, 2]}
  - {id: agw-a, label: IMS-AGW, role: the relay of network A, at: [0.9, 2]}
  - {id: trgw-a, label: TrGW-A, role: the media of network A, at: [1.8, 2]}
  - {id: sc-a, label: SC-A, role: the SC of network A, at: [0.9, 3]}
  - {id: dea-a, label: DEA-A, role: the Diameter of network A, at: [1.8, 3]}
  # A host on the link (nni0, 172.28.2.0/24) that belongs to neither network
  - {id: host99, label: 172.28.2.99, role: in no agreement, at: [2.25, 0]}
  # Network B (ims1, 172.28.1.0/24)
  - {id: icscf-b, label: I-CSCF-B, role: the entry of network B, at: [3.6, 0]}
  - id: hss-b
    label: HSS-B
    role: the subscriber data
    at: [4.5, 0]
    parts:
      - {id: sender, label: Sender and IP-SM-GW, at: [0, 0]}
  - {id: ibcf-b, label: IBCF-B, role: the border of network B, at: [2.7, 1]}
  - {id: scscf-b, label: S-CSCF-B, role: the terminating side, at: [3.6, 1]}
  - {id: ue-b1, label: UE B1, role: the UE that is called, at: [4.5, 1]}
  - {id: trgw-b, label: TrGW-B, role: the media of network B, at: [2.7, 2]}
  - {id: ipsmgw-b, label: IP-SM-GW-B, role: the SMS AS of network B, at: [3.7, 2]}
  - {id: dea-b, label: DEA-B, role: the Diameter of network B, at: [2.7, 3]}
groups:
  - {id: net-a, label: network A (ims0), nodes: [mmtel-a, dns-a, ue-a1, scscf-a, ibcf-a, ipsmgw-a, agw-a, trgw-a, sc-a, dea-a]}
  - {id: net-b, label: network B (ims1), nodes: [icscf-b, hss-b, ibcf-b, scscf-b, ue-b1, trgw-b, ipsmgw-b, dea-b]}
events:
  # The four reference points of the border
  - id: mx
    rel: Mx
    from: scscf-a
    to: ibcf-a
    proto: SIP
  - id: ici
    rel: Ici
    from: ibcf-a
    to: ibcf-b
    proto: SIP
  - id: izi
    rel: Izi
    from: trgw-a
    to: trgw-b
    proto: RTP
  - id: ix
    rel: Ix
    from: ibcf-a
    to: trgw-a
    proto: HTTP
  # The call, up to where it leaves network A (steps 1 to 4)
  - id: inv-ue-s
    msg: INVITE
    from: ue-a1
    to: scscf-a
    proto: SIP
    note: (via the P-CSCF)
    fields:
      - Request-URI: "`tel:+12025550151`"
      - the AS on the way: the MMTel AS of the originating filter criteria
  - id: enum-q
    msg: NAPTR
    from: scscf-a
    to: dns-a
    proto: DNS
    note: (query)
    fields:
      - name: "`1.5.1.0.5.5.5.2.0.2.1.e164.arpa`"
  - id: enum-a
    msg: NAPTR
    from: dns-a
    to: scscf-a
    proto: DNS
    note: (answer)
    fields:
      - service: "`E2U+sip`"
      - what the rewrite gives: a SIP URI of network B's domain with `user=phone`
  - id: scscf-exit
    do: send it through an IBCF of its own network
    at: scscf-a
    fields:
      - the domain of the destination: not one of network A
      - on top of Route: "`sip:ibcf.ims.mnc001.mcc001.3gppnetwork.org:5060;lr`"
      - Record-Route: its own URI, as always
  - id: inv-s-ia
    msg: INVITE
    from: scscf-a
    to: ibcf-a.inner
    proto: SIP
    fields:
      - Request-URI: the number in a SIP URI with `user=phone`
      - Call-ID: the one of the dialog in network A
      - Via: one entry for each node of network A
  - id: ibcfa-exit
    do: build the request again as the exit point
    at: ibcf-a
    fields:
      - Route: its own URI comes off the top
      - the peer network: the host of the Request-URI picks `network-b.yaml`
      - the header it removes: P-Charging-Function-Addresses
      - numbers and codecs: in the form of the agreement, without what the peer does not take
      - Max-Forwards: one hop off
  - id: trgw-add
    msg: Add
    from: ibcf-a
    to: trgw-a
    proto: HTTP
    note: (Ix)
    fields:
      - the terminations: "`core` faces its own network, `access` the peer"
      - the context: one for the call
  - id: trgw-mod-a
    msg: Modify
    from: ibcf-a
    to: trgw-a
    proto: HTTP
    note: (Ix)
    fields:
      - where core sends: 172.28.0.50, the media relay of network A
      - the address in the SDP on the link: 172.28.2.11
  - id: inv-nni
    msg: INVITE
    from: ibcf-a.outer
    to: ibcf-b
    proto: SIP
    note: (on the link)
    fields:
      - Via: the external name of IBCF-A alone
      - Call-ID: made by IBCF-A, and CSeq is 1
      - Contact: its own external name `ibcf.nni.mnc001.example.net`
  # The call, once it is in network B (steps 5 to 7)
  - id: ibcfb-entry
    do: build the request again as the entry point
    at: ibcf-b
    fields:
      - the source 172.28.2.10: it is in the `sources` of network A's agreement
      - Route: its own URI comes off the top
      - the next hop: the I-CSCF of the configuration
      - the media: through TrGW-B, so the SDP of network B points at 172.28.1.91
  - id: inv-ib-i
    msg: INVITE
    from: ibcf-b
    to: icscf-b
    proto: SIP
    fields:
      - Via: the internal name of IBCF-B alone
      - Call-ID: made by IBCF-B
  - id: icscfb-tel
    do: put a tel URI in the Request-URI
    at: icscf-b
    fields:
      - the Request-URI that arrived: the number in a SIP URI with `user=phone`
      - after the change: "`tel:+12025550151`"
      - why: the HSS knows UE B1 by its tel URI
  - id: lir
    msg: LIR
    from: icscf-b
    to: hss-b
    proto: Cx
    fields:
      - Public-Identity: "`tel:+12025550151`"
  - id: lia
    msg: LIA
    from: hss-b
    to: icscf-b
    proto: Cx
    fields:
      - Server-Name: the S-CSCF that UE B1 is registered with
  - id: inv-i-sb
    msg: INVITE
    from: icscf-b
    to: scscf-b
    proto: SIP
    fields:
      - Request-URI: "`tel:+12025550151`"
  - id: inv-sb-ue
    msg: INVITE
    from: scscf-b
    to: ue-b1
    proto: SIP
    note: (via the P-CSCF)
    fields:
      - the way: along the Path of UE B1, to the P-CSCF of network B
      - SDP: "`c=` is 172.28.1.91, TrGW-B"
  # The call, as the answer comes back (step 7)
  - id: r183-ue-sb
    msg: "183"
    from: ue-b1
    to: scscf-b
    proto: SIP
    note: (answer)
    fields:
      - SDP: the address and the port of UE B1
  - id: r183-sb-i
    msg: "183"
    from: scscf-b
    to: icscf-b
    proto: SIP
    note: (along the Via)
  - id: r183-i-ib
    msg: "183"
    from: icscf-b
    to: ibcf-b
    proto: SIP
  - id: r183-ib-ia
    msg: "183"
    from: ibcf-b
    to: ibcf-a
    proto: SIP
    note: (on the link)
    fields:
      - SDP: "`c=` is 172.28.2.21, the link side of TrGW-B"
  - id: r183-ia-s
    msg: "183"
    from: ibcf-a
    to: scscf-a
    proto: SIP
    fields:
      - SDP: "`c=` is 172.28.0.91, the network A side of TrGW-A"
  - id: r183-s-ue
    msg: "183"
    from: scscf-a
    to: ue-a1
    proto: SIP
    note: (via the P-CSCF)
    fields:
      - SDP: "`c=` is 172.28.0.50, the media relay of network A"
  # The media (step 9)
  - id: trgwb-mod
    msg: Modify
    from: ibcf-b
    to: trgw-b
    proto: HTTP
    note: (Ix)
    fields:
      - where core sends: 172.28.1.100, UE B1
      - the address in the SDP on the link: 172.28.2.21
  - id: trgwa-mod-back
    msg: Modify
    from: ibcf-a
    to: trgw-a
    proto: HTTP
    note: (Ix)
    fields:
      - where access sends: 172.28.2.21, TrGW-B
      - the address in the SDP for network A: 172.28.0.91
  - id: rtp-ue-agw
    msg: RTP
    from: ue-a1
    to: agw-a
    proto: RTP
    note: (the speech)
  - id: rtp-agw-trgw
    msg: RTP
    from: agw-a
    to: trgw-a
    proto: RTP
  - id: rtp-nni
    msg: RTP
    from: trgw-a
    to: trgw-b
    proto: RTP
    note: (Izi)
  - id: rtp-trgw-ue
    msg: RTP
    from: trgw-b
    to: ue-b1
    proto: RTP
  # The two sides of an IBCF
  - id: ia-inner
    val: network A's
    note: Call-ID, Via, Contact
    at: ibcf-a.inner
  - id: ia-dialog
    val: a new dialog
    note: Call-ID, tags, CSeq
    at: ibcf-a.outer
  - id: ia-name
    val: external name
    note: Via, Contact
    at: ibcf-a.outer
  - id: ia-new-request
    flow: a new request
    from: ibcf-a.inner
    to: ibcf-a.outer
    fields:
      - what goes over: the number of the callee in the Request-URI
      - what each side has of its own: Call-ID, tags, CSeq, Via, Contact
  - id: ibcfa-legs
    do: end it, and send a new request
    at: ibcf-a
    fields:
      - the internal UA: listens on an address of its own network
      - the external UA: listens on an address of the link
      - what each side has of its own: Call-ID, tags, CSeq, Via, Contact
  - id: ibcfb-legs
    do: end it, and send a new request
    at: ibcf-b
    fields:
      - the side that ends it: the dialog on the link
      - the side that sends: the dialog in network B
  # When the two agreements do not match
  - id: ibcfb-codec
    do: remove the codecs the agreement does not allow
    at: ibcf-b
    fields:
      - the codecs of network B's agreement: AMR-WB alone
      - the offer of UE A1: PCMU
      - the speech codecs left: none
  - id: r488
    msg: "488"
    from: ibcf-b
    to: ibcf-a
    proto: SIP
    note: (Not Acceptable Here)
  - id: inv-nni-local
    msg: INVITE
    from: ibcf-a
    to: ibcf-b
    proto: SIP
    note: (a local number)
    fields:
      - Request-URI: "a local number with `phone-context=+1`"
      - the agreement of network A: "`network-b-local-numbers.yaml` passes it as it is"
  - id: ibcfb-number
    do: reject a number that is not global
    at: ibcf-b
    fields:
      - the agreement of network B: global numbers only
      - the response it sends: 404 (Not Found), by local policy
  - id: r404
    msg: "404"
    from: ibcf-b
    to: ibcf-a
    proto: SIP
    note: (Not Found)
  # A request from no peer network
  - id: inv-99
    msg: INVITE
    from: host99
    to: ibcf-a
    proto: SIP
    note: (from outside every agreement)
  - id: msg-99
    msg: MESSAGE
    from: host99
    to: ibcf-a
    proto: SIP
    note: (from outside every agreement)
  - id: ibcfa-screen
    do: ask whether the request may come in
    at: ibcf-a
    fields:
      - what asks: the SIP stack calls `IBCF.Screen`
      - the address it came from: in the `sources` of no peer network
      - what the stack does: drops it, with no transaction and no response
  # Short messages across: S6c and SGd through the two DEAs
  - id: sms-ue-ip
    msg: MESSAGE
    from: ue-a1
    to: ipsmgw-a
    proto: SIP
    note: (via the CSCFs)
    fields:
      - Request-URI: "`tel:+12025550100`, the PSI of the SC"
      - the body: an SMS-SUBMIT whose TP-DA is `+12025550151`
  - id: sms-ofr
    msg: OFR
    from: ipsmgw-a
    to: sc-a
    proto: Diameter
    note: (SGd)
  - id: sc-range
    do: find the network of the number
    at: sc-a
    fields:
      - the number: "`+12025550151`"
      - the longest range it begins with: "`+1202555015`: MCC 001, MNC 02, not the network of the SC"
      - Destination-Realm: "`epc.mnc002.mcc001.3gppnetwork.org` (TS 23.003 19.2)"
      - Destination-Host: none, since the SC does not know the name of that HSS
  - id: sms-srr-sc
    msg: SRR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (S6c)
  - id: dea-a-from
    do: remembers where the request came from
    at: dea-a
    fields:
      - what it remembers: the Hop-by-Hop Identifier of the request, and the peer it came from
  - id: dea-a-route
    do: relay by the realm
    at: dea-a
    fields:
      - the route of that realm: DEA-B, for every application
      - what it adds: a Route-Record of the SC, the peer it came from
      - what it keeps: the Origin-Host and the Session-Id of the SC
  - id: sms-srr-nni
    msg: SRR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (on the link)
  - id: sms-srr-hss
    msg: SRR
    from: dea-b
    to: hss-b.sender
    proto: Diameter
    fields:
      - the route of DEA-B: "`epc.mnc002.mcc001.3gppnetwork.org` and S6c to the HSS"
      - Route-Record: the SC, and DEA-A
  - id: hss-b-from
    val: DEA-B
    note: sent the request
    at: hss-b.sender
    fields:
      - the sender: known by the Origin-Host of its CER
      - the realm at the HSS: one that it processes beside its own domain
  - id: hss-b-reg
    val: IP-SM-GW
    note: registered for UE B1
    at: hss-b.sender
    fields:
      - UE B1: an IP-SM-GW is registered for it
      - where the query came from: DEA-B, not that IP-SM-GW
  - id: sms-srr-fwd
    msg: SRR
    from: hss-b
    to: ipsmgw-b
    proto: Diameter
    note: (forwarded)
    fields:
      - what the HSS does: forwards the query, as a proxy
      - Destination-Host: "`ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`"
      - Route-Record: the SC, DEA-A and DEA-B, one for each peer it came from
  - id: sms-sra-ip
    msg: SRA
    from: ipsmgw-b
    to: hss-b.sender
    proto: Diameter
    fields:
      - IP-SM-GW-Name: its own name, as the serving node
      - User-Name: an MT Correlation ID in place of the IMSI of UE B1
  - id: sms-sra-hss
    msg: SRA
    from: hss-b
    to: dea-b
    proto: Diameter
    fields:
      - where it goes: DEA-B, which the HSS took the query from
  - id: sms-sra-nni
    msg: SRA
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (on the link)
    fields:
      - where it goes: DEA-A, which DEA-B took the request from
  - id: dea-a-back
    do: matches the answer to its pending request
    at: dea-a
    fields:
      - by what: the Hop-by-Hop Identifier that DEA-A gave the request on its connection to DEA-B
      - the routing table: not looked up; the answer goes back by the request
  - id: sms-sra-sc
    msg: SRA
    from: dea-a
    to: sc-a
    proto: Diameter
    fields:
      - Hop-by-Hop Identifier: back to the value of the request from SC-A
      - where it goes: SC-A, which the pending request came from
      - Result-Code and the rest: as the answering node wrote them
  - id: sms-tfr-sc
    msg: TFR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (SGd)
    fields:
      - Destination-Host: "`ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`, the node of the SRA"
      - Destination-Realm: "`ims.mnc002.mcc001.3gppnetwork.org`"
      - User-Name: the MT Correlation ID
  - id: sms-tfr-nni
    msg: TFR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (on the link)
    fields:
      - SM-RP-UI: the SMS-DELIVER, which Wireshark decodes
  - id: dea-b-host
    do: send it to the Destination-Host
    at: dea-b
    fields:
      - Destination-Host: "`ipsmgw.ims.mnc002.mcc001.3gppnetwork.org`, a peer connected to DEA-B (RFC 6733 6.1.5)"
      - the peers of the routing table: tried after the peer of Destination-Host
  - id: sms-tfr-ip
    msg: TFR
    from: dea-b
    to: ipsmgw-b
    proto: Diameter
  - id: sms-deliver-ue
    msg: MESSAGE
    from: ipsmgw-b
    to: ue-b1
    proto: SIP
    note: (SMS-DELIVER, via the CSCFs)
    fields:
      - the user: found by the MT Correlation ID
      - RP-OA: the SC of network A, `12025550100`
      - the log of UE B1: the sender is `+12025550101`
  - id: sms-dr
    msg: MESSAGE
    from: ue-b1
    to: ipsmgw-b
    proto: SIP
    note: (delivery report)
  - id: sms-tfa-ip
    msg: TFA
    from: ipsmgw-b
    to: dea-b
    proto: Diameter
    fields:
      - Result-Code: 2001, the short message arrived
  - id: sms-tfa-nni
    msg: TFA
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (on the link)
  - id: sms-tfa-sc
    msg: TFA
    from: dea-a
    to: sc-a
    proto: Diameter
  - id: sms-report-tfr
    msg: TFR
    from: sc-a
    to: ipsmgw-a
    proto: Diameter
    note: (status report)
  - id: sms-report-ue
    msg: MESSAGE
    from: ipsmgw-a
    to: ue-a1
    proto: SIP
    note: (status report, via the CSCFs)
    fields:
      - TP-ST: 0, the short message was received by the SME
  # A short message that UE B1 does not take
  - id: abs-msg
    msg: MESSAGE
    from: ipsmgw-b
    to: ue-b1
    proto: SIP
    note: (SMS-DELIVER, via the CSCFs)
  - id: abs-480
    msg: "480"
    from: ue-b1
    to: ipsmgw-b
    proto: SIP
    note: (Temporarily Unavailable)
  - id: abs-tfa-ip
    msg: TFA
    from: ipsmgw-b
    to: dea-b
    proto: Diameter
    fields:
      - Experimental-Result-Code: DIAMETER_ERROR_ABSENT_USER (5550)
  - id: abs-tfa-nni
    msg: TFA
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (on the link)
  - id: abs-tfa-sc
    msg: TFA
    from: dea-a
    to: sc-a
    proto: Diameter
  - id: abs-rdr-ip
    msg: RDR
    from: ipsmgw-b
    to: hss-b
    proto: Diameter
    fields:
      - SM-Delivery-Cause: ABSENT_USER
      - SC-Address: "`12025550100`, the SC of network A"
  - id: hss-b-keep
    do: keep the address of the SC
    at: hss-b
    fields:
      - message waiting data of UE B1: "`12025550100`"
      - UNRI: set
  - id: abs-rdr-sc
    msg: RDR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (the report of the SMS-GMSC)
    fields:
      - Destination-Realm: "`epc.mnc002.mcc001.3gppnetwork.org`, as for the SRR"
  - id: abs-rdr-nni
    msg: RDR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (on the link)
  - id: abs-rdr-hss
    msg: RDR
    from: dea-b
    to: hss-b
    proto: Diameter
  - id: hss-b-ignore
    do: answer, and ignore what it says
    at: hss-b
    fields:
      - the report that counts: that of the IP-SM-GW (TS 23.204 6.5a step 19)
  - id: abs-register
    msg: REGISTER
    from: ue-b1
    to: ipsmgw-b
    proto: SIP
    note: (third-party, via the S-CSCF)
  - id: abs-ready
    msg: Ready-For-SM
    from: ipsmgw-b
    to: hss-b
    proto: Diameter
  - id: abs-alr-hss
    msg: ALR
    from: hss-b
    to: dea-b
    proto: Diameter
    fields:
      - Destination-Host: "`sc.ims.mnc001.mcc001.3gppnetwork.org`, from `service_centres`"
      - Destination-Realm: "`ims.mnc001.mcc001.3gppnetwork.org`, not a realm of network B"
      - why DEA-B: the realm of the SC is not one of network B
  - id: abs-alr-nni
    msg: ALR
    from: dea-b
    to: dea-a
    proto: Diameter
    note: (on the link)
  - id: abs-alr-sc
    msg: ALR
    from: dea-a
    to: sc-a
    proto: Diameter
    note: (over the connection of the SC)
  - id: abs-tfr2-sc
    msg: TFR
    from: sc-a
    to: dea-a
    proto: Diameter
    note: (after a new SRR)
  - id: abs-tfr2-nni
    msg: TFR
    from: dea-a
    to: dea-b
    proto: Diameter
    note: (on the link)
  - id: abs-tfr2-ip
    msg: TFR
    from: dea-b
    to: ipsmgw-b
    proto: Diameter
  - id: abs-msg2
    msg: MESSAGE
    from: ipsmgw-b
    to: ue-b1
    proto: SIP
    note: (the short message that waited)
  # A conference across the border
  - id: conf-inv-m-s
    msg: INVITE
    from: mmtel-a
    to: scscf-a
    proto: SIP
    note: (the focus)
    fields:
      - Request-URI: "`tel:+12025550151`"
      - Route: the S-CSCF of its own network, with `orig`
      - Contact: the conference URI with `isfocus`
  - id: conf-inv-s-ia
    msg: INVITE
    from: scscf-a
    to: ibcf-a
    proto: SIP
    fields:
      - P-Asserted-Identity: the conference URI, a PSI that the S-CSCF serves
  - id: conf-inv-nni
    msg: INVITE
    from: ibcf-a
    to: ibcf-b
    proto: SIP
    note: (on the link)
    fields:
      - Contact: as it came, with `isfocus` on it
      - Record-Route: IBCF-A puts its own external name in
      - the Record-Route on the link: this one only
  - id: conf-inv-ib-i
    msg: INVITE
    from: ibcf-b
    to: icscf-b
    proto: SIP
    fields:
      - Contact: as it came, with `isfocus` on it
      - Record-Route: IBCF-B puts its own internal name in
  - id: conf-sub
    msg: SUBSCRIBE
    from: scscf-b
    to: ibcf-b
    proto: SIP
    note: (outside the dialog)
    fields:
      - Request-URI: the conference URI
  - id: ibcfb-sub
    do: reject a subscription outside the dialog
    at: ibcf-b
    fields:
      - the response it sends: 403 (Forbidden), by local policy
      - the participant: subscribes again within the dialog of the conference session
  - id: conf-403
    msg: "403"
    from: ibcf-b
    to: scscf-b
    proto: SIP
    note: (Forbidden)
  # The four dialogs of one call
  - id: dlg1-inv
    msg: INVITE
    from: ue-a1
    to: mmtel-a
    proto: SIP
    note: (dialog 1, network A)
    fields:
      - Call-ID: made by UE A1
  - id: dlg2-inv
    msg: INVITE
    from: mmtel-a
    to: ibcf-a
    proto: SIP
    note: (dialog 2, network A)
    fields:
      - Call-ID: made by the MMTel AS
  - id: dlg3-inv
    msg: INVITE
    from: ibcf-a
    to: ibcf-b
    proto: SIP
    note: (dialog 3, on the link)
    fields:
      - Call-ID: made by IBCF-A
  - id: dlg4-inv
    msg: INVITE
    from: ibcf-b
    to: ue-b1
    proto: SIP
    note: (dialog 4, network B)
    fields:
      - Call-ID: made by IBCF-B
```

---

# Two IMS networks joined at the border

(the IBCF and the TrGW, the agreement between two operators, a call and short messages across)

---

[layout: summary]

## What this deck covers

To begin: a call leaves for another operator's network. What does that operator get to see of this one? The numbers and the domain of the users, and the outer names and addresses of the border nodes, nothing else. The addresses and names of the nodes inside stay hidden.

- What stands on the border: the IBCF for the SIP, the TrGW for the media, the DEA for the Diameter of the short messages.
- Which reference points join two networks, and which join an IBCF to its own network.
- Why the border is a B2BUA, and what that hides.
- What the agreement between two operators decides, and what fails when the two do not match.
- Where the call, the short messages and the host that no agreement covers show in three captures.

> Guide: [Connect two IMS networks](../../../docs/guide/en/interconnect.md) (`docs/guide/en/interconnect.md`)
> The editions are named at the top of the guide, among them TS 24.229 V20.1.0, TS 29.165 V20.0.0, TS 23.204 V19.1.0, TS 24.341 V19.0.0, TS 23.040 V20.0.0, TS 29.338 V19.3.0, TS 23.003 V20.1.0, GSMA IR.88 v28.0, TS 32.409 V19.0.0, TS 24.147 V19.0.0, RFC 3261, RFC 3312, RFC 3966 and RFC 6733.
> Book: [Interconnection between networks](../../../docs/book/en/interconnect.md), [Mobile access and other operators' networks](../../../docs/book/en/access-and-borders.md)

---

## The two networks

```ims-scene
id: networks
nodes: [mmtel-a, dns-a, ue-a1, scscf-a, ibcf-a, ipsmgw-a, agw-a, trgw-a, sc-a, dea-a, icscf-b, hss-b, ibcf-b, scscf-b, ue-b1, trgw-b, ipsmgw-b, dea-b]
lead: Only the nodes of the border join the two networks. A node inside one of them cannot reach a node inside the other at all.
steps:
  - id: net-a
    title: Network A is the one the other decks used
    focus: [mmtel-a, dns-a, ue-a1, scscf-a, ibcf-a, ipsmgw-a, agw-a, trgw-a, sc-a, dea-a]
    whole: true
    checkpoint: true
    text: |
      Its domain is `ims.mnc001.mcc001.3gppnetwork.org` and the number of UE A1 is `+1-202-555-0101`.
      Only the nodes of this deck are drawn. The P-CSCF and the HSS are there as always.
  - id: net-b
    title: Network B is the network of another operator
    focus: [icscf-b, hss-b, ibcf-b, scscf-b, ue-b1, trgw-b, ipsmgw-b, dea-b]
    whole: true
    checkpoint: true
    text: |
      The same image runs with another domain, other numbers and other subscribers.
      It is as small as the scenarios allow: no MMTel AS, no EPC with its PCRF, no media relay at its P-CSCF and no Lab.
  - id: border
    title: Only the nodes of the border are on the link
    focus: [ibcf-a, trgw-a, dea-a, ibcf-b, trgw-b, dea-b]
    zoom: [ibcf-a, trgw-a, dea-a, ibcf-b, trgw-b, dea-b]
    checkpoint: true
    text: |
      The bridge `nni0` holds the IBCFs, the TrGWs and the DEAs of both networks.
      The IBCFs carry the SIP, the TrGWs the media, and the DEAs the Diameter of the short messages.
  - id: both
    title: Every signal goes through the border
    focus: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      A node of network A cannot reach an address of network B. The calls and the short messages all cross at the border.
      Each bridge has a capture of its own.
```

```text
     network A (ims0)          the link (nni0)         network B (ims1)
     172.28.0.0/24              172.28.2.0/24           172.28.1.0/24

  S-CSCF --- IBCF-A (.90) --- .10 -- Ici -- .20 --- IBCF-B (.90) --- I-CSCF
     agw --- TrGW-A (.91) --- .11 -- Izi -- .21 --- TrGW-B (.91) --- UE B1
      SC --- DEA-A  (.92) --- .12 - Diameter - .22 --- DEA-B  (.92) --- HSS
```

- Network A is the network of `compose.yaml`, the one the other decks used. Network B is a second IMS of another operator: the same image with another domain, other numbers and other subscribers.
- Only the IBCFs, the TrGWs and the DEAs are on the link. A node inside network A cannot reach a node inside network B at all.
- Network B is as small as the scenarios allow: no MMTel AS, no EPC with its PCRF, no media relay at its P-CSCF and no Lab.
- Each bridge has a capture of its own: `captures/` for network A, `captures/b/` for network B and `captures/nni/` for the link.

> Guide: ["The two networks"](../../../docs/guide/en/interconnect.md#the-two-networks)

---

## The IBCF is a B2BUA

```ims-scene
id: legs
nodes: [scscf-a, ibcf-a, ibcf-b]
lead: An IBCF has a user agent on each side. A request that arrives ends there, and what goes out on the other side is a new request of the IBCF's own.
steps:
  - id: sides
    title: It listens on two sides
    focus: [ibcf-a]
    zoom: [scscf-a, ibcf-a, ibcf-b]
    text: |
      The internal UA listens on 172.28.0.90, an address of its own network, the external one on 172.28.2.10, an address of the link.
      Both take the standard port 5060.
  - id: exit
    title: A request on the internal side leaves through the exit point
    open: ibcf-a
    show: [inv-s-ia, ia-inner]
    active: inv-s-ia
    checkpoint: true
    text: |
      The request leaves the network, so IBCF-A is its exit point (TS 24.229 5.10.2).
      The S-CSCF has finished the originating side and sends it to an IBCF of its own network.
  - id: b2bua
    title: It ends the request on one side and sends it again on the other
    open: ibcf-a
    show: [ia-new-request, ia-dialog, ia-name]
    active: ia-new-request
    focus: [ibcf-a]
    text: |
      IBCF-A ends the request it received in its dialog with network A.
      What goes to network B is a request of its own, in its dialog with network B.
  - id: entry
    title: A request on the external side comes in through the entry point
    show: [inv-nni]
    focus: [ibcf-b]
    checkpoint: true
    text: |
      The request on the link arrives on the external side of IBCF-B. It enters that network, so IBCF-B is its entry point (5.10.3).
      Not one Via, Route, Record-Route or Contact of a node of network A is in it.
  - id: hidden
    title: What the request on the link carries
    open: ibcf-a
    only: [inv-s-ia, inv-nni, ia-inner, ia-dialog, ia-name]
    active: inv-nni
    detail: [inv-nni]
    checkpoint: true
    text: |
      Nothing that routes a message inside one network belongs to the dialog with the other network.
      That is how the B2BUA hides the topology of its network.
```

- TS 29.165 calls the interface between two IMS networks the II-NNI. The node that stands there is the IBCF, with a user agent on each side: the internal one listens in its own network, the external one on the link.
- A request that reaches the internal side leaves the network, and the IBCF is its **exit point** (TS 24.229 5.10.2). One that reaches the external side enters, and the IBCF is the **entry point** (5.10.3).
- The IBCF ends the request in a dialog with the side it came from, and sends a new request in a dialog of its own with the other side (TS 24.229 5.10.5, TS 29.165 5.2.1). Each dialog has its own Call-ID, tags, CSeq, Via and Contact.
- Nothing that routes a message inside one network belongs to the dialog with the other network. That is how the B2BUA hides the topology of its network.
- The TrGW is the media relay of the `agw` role again. Its `core` termination faces its own network, and its `access` termination the TrGW of the other network.

> Guide: ["What the IBCF and the TrGW do"](../../../docs/guide/en/interconnect.md#what-the-ibcf-and-the-trgw-do)

---

## The four reference points of the border

```ims-scene
id: refpoints
nodes: [scscf-a, ibcf-a, trgw-a, ibcf-b, trgw-b]
lead: Two of them are between the networks and two are inside one network. The II-NNI is made of the two between.
steps:
  - id: mx
    title: Mx is between a CSCF and the IBCF of its own network
    show: [mx]
    text: |
      It carries SIP. The `ibcf` setting of the S-CSCF names it, and it goes on top of Route of a request that leaves.
      It is a reference point inside one network (TS 29.165 3.2).
  - id: ici
    title: Ici is between the IBCFs of two networks
    show: [ici]
    checkpoint: true
    text: |
      This is the SIP on the link. An INVITE with SDP is over 1300 bytes, so it goes over TCP (RFC 3261 18.1.1).
  - id: izi
    title: Izi is between the TrGWs of two networks
    show: [izi]
    checkpoint: true
    text: |
      The RTP that crosses the border runs here. Ici and Izi make up the II-NNI (TS 29.165 5.1).
  - id: ix
    title: Ix is between an IBCF and the TrGW of its own network
    show: [ix]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a, ibcf-b, trgw-b]
    checkpoint: true
    text: |
      H.248 in the standard (TS 29.238). Here it is the HTTP control API that the P-CSCF uses for its own relay.
      This one is inside one network too.
```

| Reference point | Between | In this project |
| --- | --- | --- |
| Mx | a CSCF and the IBCF of its own network | SIP. The `ibcf` setting of the S-CSCF names it, and it goes on top of Route. |
| Ici | the IBCFs of two networks | SIP on the link. An INVITE with SDP is over 1300 bytes, so it goes over TCP (RFC 3261 18.1.1). |
| Izi | the TrGWs of two networks | The RTP that crosses the border. |
| Ix | the IBCF and its TrGW | H.248 in the standard (TS 29.238). Here the HTTP control API that the P-CSCF uses for its own relay. |

- Ici and Izi make up the II-NNI (TS 29.165 5.1). Mx and Ix are inside one network (TS 29.165 3.2).
- The deck on the map of the network draws these four on the map. This deck shows what they carry.

> Guide: ["What the IBCF and the TrGW do"](../../../docs/guide/en/interconnect.md#what-the-ibcf-and-the-trgw-do)

---

## A call from network A to network B

```ims-scene
id: overview
view: ladder
nodes: [ue-a1, scscf-a, ibcf-a, ibcf-b, icscf-b, hss-b, scscf-b, ue-b1]
lead: One call runs in two networks and on the link between them. At each border the request ends and is built again.
steps:
  - id: out
    title: Through network A, up to the border (1 to 3)
    show: [inv-ue-s, inv-s-ia]
    detail: []
    whole: true
    checkpoint: true
    text: |
      UE A1 sends an INVITE to a number, as in any other call. The P-CSCF and the MMTel AS are not drawn here.
      Once the S-CSCF sees that the number is not its own network's, it sends the call to an IBCF of its own. The ENUM in between is not drawn either.
  - id: across
    title: Across the border, to the entry of network B (4, 5)
    show: [inv-nni, inv-ib-i]
    detail: []
    whole: true
    checkpoint: true
    text: |
      The INVITE on the link is IBCF-A's own, and the one that enters network B is IBCF-B's own.
      Each IBCF ends the dialog it received and starts one of its own. With the dialog of the MMTel AS that this picture leaves out, the whole call has four.
  - id: find
    title: Network B finds the callee (6)
    show: [lir, lia, inv-i-sb, inv-sb-ue]
    active: lir
    detail: []
    whole: true
    checkpoint: true
    text: |
      The I-CSCF turns the number into a tel URI before it asks the HSS, which names the S-CSCF of UE B1.
      From there it is an ordinary call to a user of network B.
  - id: answer
    title: The answer comes back to UE A1 (7)
    only: [r183-ue-sb, r183-sb-i, r183-i-ib, r183-ib-ia, r183-ia-s, r183-s-ue]
    active: r183-s-ue
    detail: []
    whole: true
    checkpoint: true
    text: |
      The 183 goes back along the Via, so it passes the I-CSCF, which put nothing in Record-Route.
      Each IBCF passes the 183 it received on as a 183 of its own, in its other dialog.
  - id: rest
    title: Each dialog has its own PRACKs, ACK and BYE
    only: [inv-s-ia, inv-nni, inv-ib-i]
    active: inv-nni
    detail: []
    whole: true
    checkpoint: true
    text: |
      Each of the four dialogs of the call has its own PRACKs, ACK and BYE (8). The ladder marks the three around the border. The fourth is between UE A1 and the MMTel AS.
      The RTP runs from UE A1 to the media relay of network A, to TrGW-A, to TrGW-B and to UE B1 (9).
```

```ladder
UE A1, S-CSCF, DNS-A, IBCF-A, IBCF-B, I-CSCF, UE B1
UE A1 -> S-CSCF: INVITE tel:+12025550151, through the P-CSCF and the MMTel AS // 1
S-CSCF <-> DNS-A: ENUM, which gives a SIP URI of network B's domain // 2
S-CSCF -> IBCF-A: INVITE, the IBCF on top of Route // 3
IBCF-A -> IBCF-B: INVITE on the link, in a dialog of IBCF-A's own // 4
IBCF-B -> I-CSCF: INVITE, the number in a SIP URI // 5
I-CSCF -> UE B1: INVITE tel:+12025550151, through the S-CSCF and the P-CSCF // 6
UE A1 <-- S-CSCF <-- IBCF-A <-- IBCF-B <-- I-CSCF <-- UE B1: 183 with the answer // 7
```

- The S-CSCF translates the number with ENUM once no AS is left (TS 24.229 5.4.3.2 step 10), and sends what is not its own domain through an IBCF of its own network (step 11).
- The HSS of network B knows UE B1 by its tel URI, so the I-CSCF puts the tel URI in the Request-URI before it asks with an LIR (TS 24.229 5.3.2.1 item 1 b).
- Each dialog has its own PRACKs, ACK and BYE. The RTP runs from UE A1 to the media relay of network A, to TrGW-A, over the link to TrGW-B, and to UE B1.
- Neither UE learns anything of the other network: the far end of UE A1 is 172.28.0.50, that of UE B1 is 172.28.1.91.

> Guide: ["A call from network A to network B"](../../../docs/guide/en/interconnect.md#a-call-from-network-a-to-network-b)

---

## Network A finds the peer and sends the request out (1 to 4)

```ims-scene
id: exit
nodes: [dns-a, ue-a1, scscf-a, ibcf-a, trgw-a, ibcf-b]
lead: The answer of the ENUM is what tells that the number belongs to another network. From there the destination is an IBCF of its own network.
steps:
  - id: invite
    title: UE A1 calls a number
    show: [inv-ue-s]
    checkpoint: true
    text: |
      The INVITE of any other call. It goes through the P-CSCF and, by the originating filter criteria, through the MMTel AS and back to the S-CSCF.
      Up to here nobody knows that the number belongs to another network.
  - id: enum
    title: The ENUM gives the domain of network B
    hide: [inv-ue-s]
    show: [enum-q, enum-a]
    active: enum-a
    detail: [enum-q, enum-a]
    zoom: [dns-a, scscf-a, ibcf-a]
    checkpoint: true
    text: |
      No AS is left to invoke, so the S-CSCF translates the number with ENUM.
      What the record holds is the number, not the private identity of a subscriber.
  - id: route
    title: The S-CSCF puts its own IBCF on top of Route
    show: [scscf-exit]
    focus: [scscf-a]
    zoom: [dns-a, scscf-a, ibcf-a]
    text: |
      The domain is not its own, so the call goes through an IBCF of its own network, which has the interconnect function.
      Without the `ibcf` setting the S-CSCF would send it to network B's domain itself, and it would reach nothing.
  - id: arrive
    title: The request arrives on the internal side of IBCF-A
    hide: [enum-q, enum-a]
    show: [inv-s-ia]
    checkpoint: true
    text: The S-CSCF put its own URI in Record-Route as always, so the requests within the dialog pass the S-CSCF too.
  - id: border
    title: IBCF-A builds the request again as the exit point
    show: [ibcfa-exit]
    focus: [ibcf-a]
    zoom: [scscf-a, ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      It applies the agreement with the peer network to a copy of the request it received.
      What it copies, what it removes and what it rewrites is what that agreement decides.
  - id: trgw
    title: It reserves a context in the TrGW of its own network
    show: [trgw-add]
    detail: [trgw-add]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a]
    checkpoint: true
    text: |
      The media of the call goes through two terminations, one facing each network.
      There is one context for the call, reserved when the IBCF sees the first SDP.
  - id: trgw-sdp
    title: It writes one address per side
    hide: [trgw-add]
    show: [trgw-mod-a]
    detail: [trgw-mod-a]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a]
    checkpoint: true
    text: |
      The relay writes the same address on both of its terminations, so the IBCF writes one address per side.
      The SDP that leaves for the link carries the link side address of TrGW-A.
  - id: send
    title: IBCF-A sends an INVITE of its own onto the link
    only: [inv-s-ia, inv-nni]
    detail: [inv-nni]
    checkpoint: true
    text: |
      Route holds IBCF-B, the entry point of the peer that the agreement names.
      It puts nothing of itself in Record-Route: the requests of network B reach IBCF-A by its Contact.
```

The agreement with the other network, the interconnect profile, decides what the IBCF copies from one dialog to the other.

| What | Reference |
| --- | --- |
| It removes the header fields that must not leave the trust domain | TS 24.229 4.4 |
| It screens the methods, the option tags and the header fields | TS 24.229 5.10.6 |
| It writes the numbers in the form that the agreement asks for | TS 29.165 8.1 |
| It takes the codecs that the other network does not take out of the SDP | TS 29.165 7.1 |
| It puts the media through its TrGW and writes that address into the SDP | TS 24.229 6.7.1.4.1 |

- The two operators have an agreement, so each network is in the other's trust domain (`trusted: true`, TS 24.229 4.4.1). P-Asserted-Identity crosses, and UE B1 learns who calls (4.4.2).
- P-Charging-Function-Addresses never crosses (5.10.2.2 step 9). With `trusted: false`, UE B1 would get the call without the caller's number.

> Guide: [2](../../../docs/guide/en/interconnect.md#2-enum-finds-network-b), [3](../../../docs/guide/en/interconnect.md#3-the-s-cscf-sends-the-call-to-ibcf-a), [4](../../../docs/guide/en/interconnect.md#4-ibcf-a-the-exit-point) and ["The trust domain"](../../../docs/guide/en/interconnect.md#the-trust-domain)

---

## From the border of network B to UE B1 (5 to 7)

```ims-scene
id: entry
nodes: [ibcf-a, ibcf-b, trgw-b, icscf-b, hss-b, scscf-b, ue-b1]
lead: The address it came from is what tells that the request is a peer network's. From there it is an ordinary call to a user of network B.
steps:
  - id: arrive
    title: The request arrives on the external side of IBCF-B
    show: [inv-nni]
    zoom: [ibcf-a, ibcf-b, icscf-b]
    checkpoint: true
    text: It comes from the address of IBCF-A on the link. Nothing inside network B sees this request.
  - id: border
    title: IBCF-B builds the request again as the entry point
    show: [ibcfb-entry]
    focus: [ibcf-b]
    zoom: [ibcf-a, ibcf-b, icscf-b]
    checkpoint: true
    text: |
      The address it came from names the peer, so it applies the agreement with network A.
      No Route is left, so the next hop is the I-CSCF of its configuration.
  - id: icscf
    title: The request enters at the entry of network B
    show: [inv-ib-i]
    text: From here on it is inside network B. Via and Call-ID hold nothing but what IBCF-B made.
  - id: tel
    title: The I-CSCF puts a tel URI in the Request-URI
    show: [icscfb-tel]
    focus: [icscf-b]
    zoom: [icscf-b, hss-b, scscf-b]
    checkpoint: true
    text: |
      A number from a peer network arrives in a SIP URI with `user=phone`.
      The HSS does not know the user in that form, so the change comes before the question.
  - id: lir
    title: It asks the HSS where the callee is (LIR and LIA)
    show: [lir, lia]
    active: lia
    detail: [lia]
    zoom: [icscf-b, hss-b, scscf-b]
    text: The same Cx question as in the decks on registration and on a call. A call from network A changes nothing about it.
  - id: deliver
    title: Through network B to UE B1
    show: [inv-i-sb, inv-sb-ue]
    active: inv-sb-ue
    detail: [inv-sb-ue]
    checkpoint: true
    text: |
      The S-CSCF takes the terminating side and sends the call along the Path of UE B1, to the P-CSCF of network B.
      The SDP that reaches UE B1 points at TrGW-B. No address of the other network is in it.
  - id: answer
    title: UE B1 answers with a 183 that carries the answer
    show: [r183-ue-sb, r183-sb-i, r183-i-ib]
    active: r183-i-ib
    detail: [r183-ue-sb]
    checkpoint: true
    text: |
      A reliable 183. It goes back along the Via, so it passes the I-CSCF.
      IBCF-B passes it on as a 183 of its own, in its dialog on the link.
```

- IBCF-B takes the request on its external side, and the address it came from is in network A's agreement, so it knows the request is network A's. It applies the profile `network-a.yaml` and removes its own URI from Route (TS 24.229 5.10.3.2 step 1C).
- No Route is left, so it sends a new INVITE in a dialog of its own to the I-CSCF of its configuration (step 4). The media goes through TrGW-B the same way, so the SDP that reaches network B points at 172.28.1.91.
- The HSS of network B knows UE B1 by its tel URI, not by a SIP URI with `user=phone`. So the I-CSCF puts `tel:+12025550151` in the Request-URI before it sends the LIR (TS 24.229 5.3.2.1 item 1 b).
- The S-CSCF of network B gets the tel URI, and from there the call reaches UE B1 through the P-CSCF of network B, as any other terminating call.

> Guide: [5](../../../docs/guide/en/interconnect.md#5-ibcf-b-the-entry-point), [6](../../../docs/guide/en/interconnect.md#6-the-i-cscf-of-network-b-finds-the-callee) and [7](../../../docs/guide/en/interconnect.md#7-the-answer-comes-back)

---

## The four dialogs of one call

```ims-scene
id: four-dialogs
view: ladder
nodes: [ue-a1, mmtel-a, ibcf-a, ibcf-b, ue-b1]
lead: "A call is made of four dialogs: the MMTel AS and the two IBCFs are B2BUAs, and each ends one dialog and starts the next."
steps:
  - id: d1
    title: The dialog of UE A1 and the MMTel AS
    show: [dlg1-inv]
    checkpoint: true
    text: |
      The P-CSCF and the S-CSCF are proxies, so they pass the dialog on as it is.
      This dialog does not cross the border.
  - id: d2
    title: The dialog of the MMTel AS and IBCF-A
    show: [dlg2-inv]
    checkpoint: true
    text: |
      The MMTel AS is a B2BUA and sends a new INVITE with a Call-ID of its own.
      The S-CSCF sends the number, which ENUM found in network B, to the IBCF of its own network.
  - id: d3
    title: The dialog on the link
    show: [dlg3-inv]
    checkpoint: true
    text: Only the capture of the link shows it. Its Call-ID is the one IBCF-A made.
  - id: d4
    title: The dialog of IBCF-B and UE B1
    show: [dlg4-inv]
    checkpoint: true
    text: |
      It passes the I-CSCF, the S-CSCF and the P-CSCF, but no AS is on the path in network B, so network B adds no dialog.
      What the three captures show side by side are dialogs 2, 3 and 4.
  - id: all
    title: The four Call-IDs side by side
    active: ''
    detail: [dlg1-inv, dlg2-inv, dlg3-inv, dlg4-inv]
    whole: true
    checkpoint: true
    text: Each dialog has a Call-ID of its own. To follow the call in the captures, take the Call-ID again for each dialog.
```

- The capture of network A shows dialogs 1 and 2, the capture of the link dialog 3, and the capture of network B dialog 4.
- The next slide compares the three around the border (2, 3 and 4), one per capture. Dialog 1 does not cross the border, so it is not in that comparison.
- PRACK, ACK and BYE are separate in each dialog.

> Guide: ["A call from network A to network B"](../../../docs/guide/en/interconnect.md#a-call-from-network-a-to-network-b)

---

## Three dialogs around the border, three Call-IDs

```ims-scene
id: dialogs
view: ladder
nodes: [scscf-a, ibcf-a, ibcf-b, icscf-b]
lead: Three of the four dialogs of the call are around the border, one in each capture, each with a Call-ID of its own. The fourth is between UE A1 and the MMTel AS.
steps:
  - id: first
    title: The INVITE in the capture of network A
    show: [inv-s-ia]
    detail: [inv-s-ia]
    checkpoint: true
    text: |
      The INVITE from the S-CSCF to IBCF-A, the second dialog of the call: the MMTel AS made it. Its Call-ID and its Via entries are network A's.
      This INVITE ends at IBCF-A.
  - id: legs-a
    title: IBCF-A ends it and sends it again
    show: [ibcfa-legs]
    focus: [ibcf-a]
    text: What it copies between its two UAs is what the agreement with the peer network decides.
  - id: nni
    title: The INVITE in the capture of the link
    show: [inv-nni]
    detail: [inv-nni]
    checkpoint: true
    text: |
      Via holds the external name of IBCF-A alone, and there is no Record-Route.
      Max-Forwards is one lower, so a call that two networks send round in a loop still ends.
  - id: legs-b
    title: IBCF-B does the same
    show: [ibcfb-legs]
    focus: [ibcf-b]
    text: It ends the request in its dialog on the link and sends one of its own in its dialog with network B.
  - id: third
    title: The INVITE in the capture of network B
    show: [inv-ib-i]
    detail: [inv-ib-i]
    checkpoint: true
    text: Via and Call-ID are IBCF-B's. Not one value of network A is in it.
  - id: compare
    title: The three INVITEs side by side
    active: ''
    detail: []
    whole: true
    checkpoint: true
    text: |
      The Via and the Call-ID are those of the nodes of network A in network A, of IBCF-A on the link, and of IBCF-B in network B.
      To follow the call, take the Call-ID again in each capture.
```

The INVITE on the link, shortened.

```text
INVITE sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone SIP/2.0
Via: SIP/2.0/TCP ibcf.nni.mnc001.example.net:5060;branch=z9hG4bKW6NI6...;rport
Max-Forwards: 65
Route: <sip:ibcf.nni.mnc002.example.net:5060;lr>
From: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;tag=5MWO4Z6R4C
Call-ID: FMZQJ3BZL2YI4ILP6CEIPAUT5Z
Contact: <sip:ibcf.nni.mnc001.example.net:5060>
```

- **Via.** One entry, IBCF-A's. The nodes of network A put theirs on the INVITE that reached IBCF-A, and that INVITE ended there.
- **Record-Route.** None. IBCF-A is the far end of this dialog, so the requests of network B reach it by its Contact.
- **Call-ID.** IBCF-A's own, unlike the INVITE to IBCF-A and the one from IBCF-B: the three are different. The INVITE of UE A1 to the P-CSCF, in the capture of network A too, has a fourth.
- **Max-Forwards.** IBCF-A took one hop off, as a proxy would (RFC 3261 16.6 step 3), so a call that two networks send round in a loop still ends.

> Guide: ["Three dialogs around the border in the captures"](../../../docs/guide/en/interconnect.md#three-dialogs-around-the-border-in-the-captures)

---

## The media goes through two TrGWs (9)

```ims-scene
id: media
nodes: [ue-a1, scscf-a, ibcf-a, agw-a, trgw-a, ibcf-b, trgw-b, ue-b1]
lead: Each UE sends its media to an address of its own network. No address of the other network is in either SDP.
steps:
  - id: modify-b
    title: IBCF-B tells TrGW-B the address of UE B1
    show: [trgwb-mod]
    focus: [ibcf-b, trgw-b]
    zoom: [ibcf-b, trgw-b, ue-b1]
    checkpoint: true
    text: |
      The answer of UE B1 has come back to IBCF-B through the P-CSCF, the S-CSCF and the I-CSCF of network B. Those hops are not drawn here.
      The SDP in network B points at UE B1: network B has no media relay at its P-CSCF.
  - id: nni
    title: The 183 on the link carries the address of TrGW-B
    show: [r183-ib-ia]
    detail: [r183-ib-ia]
    zoom: [ibcf-a, ibcf-b, trgw-a, trgw-b]
    checkpoint: true
    text: The SDP that leaves for the link carries the link side address of TrGW-B.
  - id: modify-a
    title: IBCF-A tells TrGW-A about the TrGW of the peer
    show: [trgwa-mod-back]
    focus: [ibcf-a, trgw-a]
    zoom: [ibcf-a, trgw-a, trgw-b]
    text: The access side of TrGW-A now sends to TrGW-B.
  - id: to-a
    title: The 183 that goes back into network A carries the address of TrGW-A
    show: [r183-ia-s, r183-s-ue]
    active: r183-s-ue
    detail: [r183-ia-s, r183-s-ue]
    checkpoint: true
    text: |
      The SDP for network A carries the network A side address of TrGW-A, and the P-CSCF rewrites it once more, to the relay of its own network.
      The address that UE A1 receives is 172.28.0.50.
  - id: rtp
    title: The RTP runs over four hops
    only: [rtp-ue-agw, rtp-agw-trgw, rtp-nni, rtp-trgw-ue]
    active: rtp-nni
    whole: true
    checkpoint: true
    text: |
      This is the direction from UE A1 to UE B1. The other direction takes the same hops back.
      The script checks that the PCMU payload UE A1 sent is the one UE B1 received.
  - id: ends
    title: Neither UE learns anything of the other network
    focus: [ue-a1, ue-b1]
    whole: true
    checkpoint: true
    text: |
      The far end of UE A1 is 172.28.0.50, that of UE B1 is 172.28.1.91: an address of its own network in both cases.
      On the hop that crosses the border, the only addresses are those of the two TrGWs.
```

| What to look at | What to see |
| --- | --- |
| The SDP in the capture of network A | `c=` is 172.28.0.50 or 172.28.0.91: addresses inside network A only. |
| The SDP in the capture of the link | `c=` is 172.28.2.11 or 172.28.2.21: the link side of the two TrGWs. |
| The SDP in the capture of network B | `c=` is 172.28.1.91 or the address of UE B1. |
| The RTP that crosses the border | Between the two TrGWs only. No address of a UE shows up. |

The filters are `sdp.connection_info.address == 172.28.2.11` and `rtp && ip.addr == 172.28.2.0/24`.

- For each SDP the IBCF tells the termination that faces where the SDP comes from where that side takes its media from now on. Then it writes the address of the TrGW that faces the other side into the SDP (TS 24.229 6.7.1.4.1).
- When that fails, the IBCF does not pass the SDP across the border. If it crossed, the far side would send its RTP to that address directly, past the TrGW, and the peer network would learn an address of this one. "When the TrGW does not take an SDP" in the guide has it.

> Guide: [7](../../../docs/guide/en/interconnect.md#7-the-answer-comes-back) and [9](../../../docs/guide/en/interconnect.md#9-the-media)

---

## When the two agreements do not match

```ims-scene
id: mismatch
nodes: [scscf-a, ibcf-a, ibcf-b]
lead: The failures come from the IBCFs, by the agreement, not from the UEs. The node that rejected is the source of the first packet that carries the response.
steps:
  - id: codec
    title: Network B takes AMR-WB alone
    only: [inv-nni, ibcfb-codec]
    focus: [ibcf-b]
    zoom: [ibcf-a, ibcf-b]
    text: |
      The codecs that the peer takes are in `codecs` of the agreement.
      IBCF-B removes from the offer every codec that is not there.
  - id: c488
    title: IBCF-B answers 488
    show: [r488]
    detail: [ibcfb-codec]
    zoom: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      Not one speech codec is left, so there is no session to set up.
      It does not transcode: that needs codecs in the TrGW, and the nodes of this project neither encode nor decode AMR.
  - id: number
    title: A local number crosses as it is
    only: [inv-nni-local, ibcfb-number]
    active: inv-nni-local
    detail: [inv-nni-local]
    focus: [ibcf-a, ibcf-b]
    zoom: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      Network A's agreement passes a local number as it is, so the number that crossed the border is still a local one.
      Network B's agreement allows global numbers only.
  - id: n404
    title: IBCF-B answers 404
    show: [r404]
    detail: [ibcfb-number]
    zoom: [ibcf-a, ibcf-b]
    checkpoint: true
    text: |
      A rejection by local policy (TS 24.229 5.10.1).
      With `network-b-global-numbers.yaml`, IBCF-A makes the number global before it leaves.
```

| Mismatch | What happens | Adjusted agreement |
| --- | --- | --- |
| Network B takes AMR-WB alone | IBCF-B removes every speech codec from UE A1's offer of PCMU and answers 488 (Not Acceptable Here). | `network-a.yaml`, which lists PCMU |
| A local number crosses as it is | Network B's agreement allows only global numbers, so IBCF-B rejects the INVITE with 404 (Not Found) by local policy. | `network-b-global-numbers.yaml`: IBCF-A makes the number global before it leaves |

- The failures come from the IBCFs, by the agreement, not from the UEs. The source of the first packet of the response names the IBCF that refused. A method outside the agreement gets 405 (Method Not Allowed) the same way (TS 29.165 Table 6.1). An IBCF does not pass on a request it refuses, so an INVITE that got 488 or 404 never reaches the inside of network B.
- The script runs each mismatch and then the agreement that fits, so the capture holds the call that failed and the one that went through, one after the other.

> Guide: ["When the profiles do not match"](../../../docs/guide/en/interconnect.md#when-the-profiles-do-not-match). TS 29.165 7.1, Table 6.1. TS 24.229 5.10.1.

---

## A request from no peer network

```ims-scene
id: screen
nodes: [host99, ibcf-a, scscf-a]
lead: The border answers nothing at all to a sender it has no agreement with, not even that a SIP node listens there.
steps:
  - id: invite
    title: A host on the link sends an INVITE
    show: [inv-99]
    zoom: [host99, ibcf-a]
    text: |
      172.28.2.99 is on the link, and it is neither IBCF-B nor a TrGW.
      The script sends an INVITE and a MESSAGE from that address to IBCF-A.
  - id: screen
    title: The stack asks the IBCF whether it may come in
    show: [ibcfa-screen]
    focus: [ibcf-a]
    zoom: [host99, ibcf-a]
    checkpoint: true
    text: |
      Every request that belongs to no transaction the stack has goes through this question before anything else.
      When the answer is no, the stack drops the request.
  - id: message
    title: The MESSAGE is dropped the same way
    show: [msg-99]
    active: msg-99
    zoom: [host99, ibcf-a]
    text: |
      That holds for every method and for each retransmission: it remembers nothing of a request it dropped.
      No 100 (Trying) and no error response come back.
  - id: nothing
    title: Nothing enters network A
    focus: [scscf-a]
    checkpoint: true
    text: |
      The capture of network A holds nothing of this host.
      The capture of the link holds two arrows with no answer.
```

```text
host 172.28.2.99            IBCF-A ║ network A
  |  INVITE                    |   ║
  |--------------------------->| x ║   (dropped: no peer sends from 172.28.2.99)
  |  MESSAGE                   |   ║
  |--------------------------->| x ║
  |                            |   ║
  |  (nothing comes back)      |   ║   (nothing enters network A)
```

- IBCF-A takes requests on its external side only from the addresses that its profile of network B lists (`sources` in `ibcf.yaml`).
- It drops both without any answer: no 100 (Trying), no error response, nothing at all, so the sender learns nothing of the network, not even that a SIP node listens there.
- The SIP stack asks the IBCF about each request that belongs to no transaction it has, before it does anything with it (`IBCF.Screen`). That holds for every method and for each retransmission.
- A peer inside the agreement does get a response, such as the 405 of a method outside it: TS 24.229 5.10.1 lets an IBCF reject a request with a 4xx by local policy.

> Guide: ["A request from no peer network"](../../../docs/guide/en/interconnect.md#a-request-from-no-peer-network)

---

## Short messages across

```ims-scene
id: sms
nodes: [ue-a1, ipsmgw-a, sc-a, dea-a, dea-b, hss-b, ipsmgw-b]
lead: The SC asks the other network's HSS by its realm, through the DEAs. The HSS forwards it to the recipient's IP-SM-GW.
steps:
  - id: path
    title: The query goes through two DEAs to the HSS of network B
    focus: [sc-a, dea-a, dea-b, hss-b, ipsmgw-b]
    whole: true
    text: |
      A short message does not cross the border in SIP. The SC of network A asks the HSS of network B over S6c where to deliver it.
      Diameter enters and leaves a network only between the two DEAs.
  - id: submit
    title: UE A1 sends a short message to its own SC
    show: [sms-ue-ip, sms-ofr]
    active: sms-ofr
    detail: [sms-ue-ip]
    text: |
      The MESSAGE of the deck on SMS. The IP-SM-GW of network A hands the SMS-SUBMIT to the SC in an OFR.
      The SC checks the number with the same query that the steps below follow, and takes the message on.
  - id: range
    title: The SC finds network B by the number range
    show: [sc-range]
    detail: [sc-range]
    checkpoint: true
    text: |
      The SC knows the MCC and the MNC of the network of the number, and not the name of its HSS.
      So the routing query carries the realm of that network and no Destination-Host (TS 29.338 5.3.1.1.2).
  - id: srr
    title: DEA-A remembers where the request came from
    show: [sms-srr-sc, dea-a-from]
    active: dea-a-from
    checkpoint: true
    text: |
      The SC has no connection to the nodes of network B, so the SRR goes to DEA-A of its own network.
      DEA-A keeps SC-A, the peer to answer, and the Hop-by-Hop Identifier of the request until the answer comes.
  - id: dea-a
    title: DEA-A sends it to DEA-B by the route of the realm
    show: [dea-a-route, sms-srr-nni]
    active: dea-a-route
    detail: [dea-a-route, dea-a-from]
    checkpoint: true
    text: |
      A relay reads the routing AVPs alone, and passes everything else on as it came (RFC 6733 6.1.9).
      The route of the Destination-Realm is DEA-B. The SRR crosses the link.
  - id: relay
    title: DEA-B sends it to the HSS of its network
    open: hss-b
    show: [sms-srr-hss, hss-b-from]
    active: sms-srr-hss
    checkpoint: true
    text: |
      DEA-B routes the S6c of this realm to the HSS, adding a Route-Record.
      HSS-B keeps DEA-B as the sender.
  - id: hss
    title: HSS-B compares the sender with the IP-SM-GW of UE B1
    open: hss-b
    show: [hss-b-reg]
    text: The registration of UE B1 recorded IP-SM-GW-B. The sender of the query is not that IP-SM-GW.
  - id: forward
    title: The HSS of network B forwards the SRR to the IP-SM-GW
    show: [sms-srr-fwd]
    detail: [hss-b-reg, sms-srr-fwd]
    checkpoint: true
    text: |
      The sender is not the IP-SM-GW of UE B1, so the HSS acts as a proxy and does not answer itself.
      The Route-Records show each node that the query has passed.
  - id: answer
    title: The IP-SM-GW answers with an MT Correlation ID
    hide: [sms-ue-ip, sms-ofr, sc-range, sms-srr-sc, dea-a-from, dea-a-route, sms-srr-nni, sms-srr-hss, sms-srr-fwd]
    show: [sms-sra-ip]
    detail: [sms-sra-ip]
    checkpoint: true
    text: |
      The IMSI of UE B1 stays in network B: the SC gets an MT Correlation ID in its place (TS 23.040 3.2.7a).
  - id: back
    title: The SRA goes back hop by hop, to the peer each request came from
    show: [sms-sra-hss, sms-sra-nni]
    active: sms-sra-nni
    detail: [sms-sra-hss, sms-sra-nni]
    whole: true
    text: |
      HSS-B answers DEA-B, which it took the query from, and DEA-B answers DEA-A, which it took the request from.
      The way back is set by the request each node waits on, not by a name in the answer.
  - id: match
    title: DEA-A matches the answer to its pending request
    show: [dea-a-back]
    detail: [dea-a-back]
    text: The answer matches by the Hop-by-Hop Identifier that DEA-A gave the request on its connection to DEA-B. No routing table is looked up.
  - id: back-sc
    title: DEA-A answers SC-A, where the request came from
    show: [sms-sra-sc]
    checkpoint: true
    text: |
      It restores the Hop-by-Hop Identifier that SC-A gave, and answers SC-A, the peer it took the request from (RFC 6733 6.2.2).
      The Result-Code and the rest stay as the answering IP-SM-GW wrote them.
  - id: whole
    title: The way of the query and of its answer
    only: [sms-ue-ip, sms-ofr, sms-srr-sc, sms-srr-nni, sms-srr-hss, sms-srr-fwd, sms-sra-ip, sms-sra-hss, sms-sra-nni, sms-sra-sc]
    active: ''
    whole: true
    checkpoint: true
    text: |
      The request went on by the route of the realm and by the registration; the answer came back hop by hop, by the requests each node kept.
      The TFR of the next scene names the IP-SM-GW that the SRA gave.
```

```ladder
UE A1, IP-SM-GW-A, SC-A, DEA-A, DEA-B, HSS-B, IP-SM-GW-B
UE A1 -> IP-SM-GW-A: MESSAGE with the SMS-SUBMIT // 1
IP-SM-GW-A -> SC-A: OFR
SC-A -> DEA-A -> DEA-B -> HSS-B: SRR to epc.mnc002.mcc001.3gppnetwork.org // 2 to 4
HSS-B -> IP-SM-GW-B: SRR, forwarded // 5
SC-A <-- DEA-A <-- DEA-B <-- HSS-B <-- IP-SM-GW-B: SRA, an MT Correlation ID // 6
```

- The SC takes the longest of its `number_ranges` that the number begins with. `+1202555015` is network B, MCC 001 and MNC 02, so the realm is `epc.mnc002.mcc001.3gppnetwork.org` (TS 23.003 19.2).
- DEA-A has that realm in its routing table towards DEA-B. DEA-B has it, for S6c, towards its HSS, which processes it beside its own domain.
- The HSS forwards the query to the IP-SM-GW of UE B1 (TS 29.338 5.3.1.1.3), which answers with its own name and an MT Correlation ID in place of the IMSI.
- The answer does not follow the Route-Records. Each node that sent the request on returns the answer to the peer it took the request from, with the Hop-by-Hop Identifier of that pending request restored (RFC 6733 6.2.2).

> Guide: ["Short messages across"](../../../docs/guide/en/interconnect.md#short-messages-across)

---

## The TFR goes to the IP-SM-GW by its name

```ims-scene
id: sms-b
nodes: [ue-a1, ipsmgw-a, sc-a, dea-a, dea-b, ipsmgw-b, ue-b1]
lead: The TFR names the IP-SM-GW that answered, and its TFA comes back after the delivery report of UE B1, so the status report says that the short message arrived.
steps:
  - id: tfr
    title: The SC sends the TFR through its DEA
    show: [sms-tfr-sc, sms-tfr-nni]
    active: sms-tfr-sc
    detail: [sms-tfr-sc, sms-tfr-nni]
    checkpoint: true
    text: |
      The SC has no connection to the IP-SM-GW of network B, so the TFR goes to DEA-A, which sends the realm of network B to DEA-B.
      On the link, the TPDU is in the SM-RP-UI.
  - id: host
    title: DEA-B sends it to the Destination-Host
    show: [dea-b-host, sms-tfr-ip]
    active: dea-b-host
    detail: [dea-b-host]
    checkpoint: true
    text: |
      The IP-SM-GW is connected to DEA-B, so the Destination-Host itself is the first next hop.
      The IP-SM-GW finds UE B1 by the MT Correlation ID.
  - id: deliver
    title: The IP-SM-GW of network B delivers the SMS-DELIVER
    show: [sms-deliver-ue, sms-dr]
    active: sms-deliver-ue
    detail: [sms-deliver-ue]
    checkpoint: true
    text: |
      As for a short message of its own network. The SC of network A stays in the RP-OA.
      UE B1 sends its delivery report to the IP-SM-GW.
  - id: tfa
    title: The TFA comes back through the DEAs
    show: [sms-tfa-ip, sms-tfa-nni, sms-tfa-sc]
    active: sms-tfa-ip
    detail: [sms-tfa-ip]
    whole: true
    text: |
      The IP-SM-GW answers the TFR once it knows that UE B1 took the short message.
      Like the SRA, the TFA goes to the peer each node took the request from, and reaches the SC of network A.
  - id: report
    title: The status report in network A gets TP-ST 0
    show: [sms-report-tfr, sms-report-ue]
    active: sms-report-ue
    detail: [sms-report-ue]
    checkpoint: true
    text: |
      TP-ST 0 says that the short message was received by the SME (TS 23.040 9.2.3.15).
      The status report reaches UE A1 inside network A, as in the deck on SMS.
```

```ladder
UE A1, IP-SM-GW-A, SC-A, DEA-A, DEA-B, IP-SM-GW-B, UE B1
SC-A -> DEA-A -> DEA-B -> IP-SM-GW-B: TFR to ipsmgw.ims.mnc002.mcc001.3gppnetwork.org // 7, 8
IP-SM-GW-B -> UE B1: MESSAGE with the SMS-DELIVER
IP-SM-GW-B <- UE B1: MESSAGE with the delivery report
SC-A <-- DEA-A <-- DEA-B <-- IP-SM-GW-B: TFA, 2001 // 9
IP-SM-GW-A <- SC-A: TFR with the status report
UE A1 <- IP-SM-GW-A: MESSAGE with the status report, TP-ST 0
```

- The TFR names the IP-SM-GW of the SRA in Destination-Host and its realm in Destination-Realm, with the MT Correlation ID in User-Name (TS 29.338 6.3.1.2).
- DEA-B sends a request whose Destination-Host is connected to it straight to that peer (RFC 6733 6.1.5).
- The other way, from UE B1 to UE A1, works the same with the networks swapped: the SC of network B sends its SRR to the realm of network A through DEA-B and DEA-A.

> Guide: ["Short messages across"](../../../docs/guide/en/interconnect.md#short-messages-across) and ["The other way, from network B to network A"](../../../docs/guide/en/interconnect.md#the-other-way-from-network-b-to-network-a)

---

## When UE B1 takes no short message

```ims-scene
id: sms-absent
nodes: [sc-a, dea-a, dea-b, hss-b, ipsmgw-b, ue-b1]
lead: The IP-SM-GW of network B reports the absent user to its HSS, and the alert of that HSS reaches the SC of network A through the DEAs, by the name and the realm of the SC.
steps:
  - id: refused
    title: UE B1 answers 480
    show: [abs-msg, abs-480]
    active: abs-480
    checkpoint: true
    text: |
      The SRR and the TFR came as in the scenes before. UE B1 is registered, but takes no short message.
  - id: absent
    title: The TFA goes back and says the user is absent
    show: [abs-tfa-ip, abs-tfa-nni, abs-tfa-sc]
    active: abs-tfa-ip
    detail: [abs-tfa-ip]
    whole: true
    checkpoint: true
    text: |
      The TFA goes back to the SC of network A through the DEAs.
      The SC of network A keeps the short message.
  - id: reported
    title: The IP-SM-GW reports the absent user to its HSS
    only: [abs-rdr-ip, hss-b-keep]
    active: hss-b-keep
    detail: [abs-rdr-ip, hss-b-keep]
    checkpoint: true
    text: |
      The HSS keeps the address of the SC of network A in the message waiting data of UE B1 (TS 23.204 6.5a step 17).
  - id: ignored
    title: The report of the SC crosses too, and the HSS ignores it
    only: [abs-rdr-sc, abs-rdr-nni, abs-rdr-hss, hss-b-ignore]
    active: hss-b-ignore
    detail: [abs-rdr-sc, hss-b-ignore]
    whole: true
    checkpoint: true
    text: |
      The SC reports as an SMS-GMSC does, to the realm of network B as its SRR did.
      The HSS answers it, and keeps what the IP-SM-GW reported.
  - id: back
    title: UE B1 registers again
    only: [abs-register, abs-ready]
    active: abs-ready
    text: |
      The third-party REGISTER tells the IP-SM-GW that UE B1 is back, and the IP-SM-GW tells the HSS (TS 23.204 6.5b).
  - id: alert
    title: The HSS alerts the SC of network A through the DEAs
    only: [abs-alr-hss, abs-alr-nni, abs-alr-sc]
    active: abs-alr-hss
    detail: [abs-alr-hss]
    whole: true
    checkpoint: true
    text: |
      `service_centres` gives the address of that SC its name and its realm. The realm is not of network B, so the alert goes to DEA-B (TS 29.338 5.3.1.2).
  - id: again
    title: The SC delivers again
    only: [abs-tfr2-sc, abs-tfr2-nni, abs-tfr2-ip, abs-msg2]
    active: abs-msg2
    whole: true
    checkpoint: true
    text: |
      A new SRR, which the HSS forwards again, and a new TFR. UE B1 takes the short message this time.
```

- After the 480, the IP-SM-GW answers the TFR with DIAMETER_ERROR_ABSENT_USER, and reports to the HSS of its own network. The HSS sets UNRI and keeps the address `12025550100`.
- The SC of network A reports the same failure through the DEAs; the HSS answers it and ignores what it says (TS 23.204 6.5a step 19).
- When UE B1 registers again, the HSS sends the ALR to DEA-B over the connection that DEA-B opened, and DEA-A brings it to the SC over the connection that the SC opened.

> Guide: ["When the recipient takes no short message"](../../../docs/guide/en/interconnect.md#when-the-recipient-takes-no-short-message)

---

## A conference across the border

```ims-scene
id: conference
nodes: [mmtel-a, scscf-a, ibcf-a, ibcf-b, icscf-b, scscf-b, ue-b1]
lead: "Not every Contact is replaced: the conference URI has to reach the participant unchanged."
steps:
  - id: invite
    title: The focus invites a user of the peer network
    show: [conf-inv-m-s, conf-inv-s-ia]
    active: conf-inv-s-ia
    detail: [conf-inv-m-s]
    zoom: [mmtel-a, scscf-a, ibcf-a]
    checkpoint: true
    text: |
      On behalf of the conference URI, a PSI that it serves, the focus sends the INVITE to the S-CSCF of its own network with `orig`.
      The ENUM turns the number into a SIP URI of network B, so the INVITE leaves through IBCF-A.
  - id: contact
    title: A Contact with isfocus passes on as it came
    show: [conf-inv-nni]
    detail: [conf-inv-nni]
    checkpoint: true
    text: |
      TS 24.229 5.10.5 has the IBCF pass a Contact on as it came when it is a GRUU, or when a feature tag tells what the far end can do at that URI.
      Its example is `isfocus`, the tag of a conference focus.
  - id: record-route
    title: An IBCF that passes such a Contact puts itself in Record-Route
    show: [conf-inv-ib-i]
    detail: [conf-inv-ib-i]
    focus: [ibcf-b, icscf-b]
    checkpoint: true
    text: |
      So that the requests to the conference URI still come to it. In network B, IBCF-B puts its own internal name in.
      From here the INVITE goes through network B to UE B1, as any other call.
  - id: subscribe
    title: A SUBSCRIBE outside the dialog does not cross
    only: [conf-sub, ibcfb-sub]
    focus: [ibcf-b]
    zoom: [ibcf-a, ibcf-b, scscf-b, ue-b1]
    text: |
      UE B1 sends a SUBSCRIBE to the conference URI it stored (TS 24.147 5.3.1.2).
      IBCF-B does not pass it across the border.
  - id: forbidden
    title: IBCF-B answers 403 itself
    show: [conf-403]
    detail: [ibcfb-sub]
    checkpoint: true
    text: |
      The participant that gets the 403 subscribes again within the dialog of its conference session.
      That one crosses like any other request of the call, as long as the agreement allows SUBSCRIBE and NOTIFY.
```

- Not every Contact is replaced. TS 24.229 5.10.5 has the IBCF pass a Contact on as it came when it is a GRUU, or when a feature tag tells what the far end can do at that URI. Its example is `isfocus`, the tag of a conference focus.
- The URI in that Contact is the conference URI, which a participant stores, subscribes to and rejoins the conference with (TS 24.147 5.3.1.3.2), so it has to reach the participant unchanged.
- When the IBCF passes such a Contact on, it puts its own URI in Record-Route, so that the requests to the conference URI still come to it. They are the only Record-Route on the link.
- A SUBSCRIBE outside the dialog does not cross: the IBCF answers it with 403, and the participant then subscribes within the dialog of its conference session, as TS 24.147 5.3.1.2 has it do after a 403.
- The focus of this project names each endpoint of the conference state by a `urn:uuid:` URI, so network B sees no address and no node name of network A in the NOTIFYs.

> Guide: ["A conference across the border"](../../../docs/guide/en/interconnect.md#a-conference-across-the-border). No scenario of the script holds such a conference; the tests of `internal/ibcf` run it in one process.

---

# Reference

Reading the captures, the items of the agreements, the code, what is simplified, how to run it

---

## The nodes of both networks

| | Network A | Network B |
| --- | --- | --- |
| Domain | `ims.mnc001.mcc001.3gppnetwork.org` | `ims.mnc002.mcc001.3gppnetwork.org` |
| The UE that calls | UE A1, 172.28.0.100, `+1-202-555-0101` | UE B1, 172.28.1.100, `+1-202-555-0151` |
| IBCF | 172.28.0.90 inside, 172.28.2.10 on the link | 172.28.1.90 inside, 172.28.2.20 on the link |
| TrGW | 172.28.0.91 inside, 172.28.2.11 on the link | 172.28.1.91 inside, 172.28.2.21 on the link |
| SC of the short messages | `+12025550100`, 172.28.0.71 | `+12025550150`, 172.28.1.71 |
| DEA | 172.28.0.92 inside, 172.28.2.12 on the link | 172.28.1.92 inside, 172.28.2.22 on the link |

- `deploy/interconnect/compose.yaml` adds network B and the link on top of `compose.yaml`, which stays as it is. Every service of network B ends in `-b`, so `scscf-b` is its S-CSCF and `scscf` network A's.
- The node files of the two networks are in `deploy/interconnect/a` and `deploy/interconnect/b`. The numbers of both networks are in the range that the North American Numbering Plan keeps for fiction, and the keys are test values.

> Guide: ["The two networks"](../../../docs/guide/en/interconnect.md#the-two-networks)

---

## What the three captures hold

| Capture | What is in it |
| --- | --- |
| `captures/ims-*.pcap` | Network A: the ENUM, the INVITE from the S-CSCF to IBCF-A, and the messages of network B as IBCF-A passes them on; the S6c and SGd between the SC and DEA-A. |
| `captures/nni/ims-*.pcap` | The link: the two IBCFs, the two TrGWs and the two DEAs, and nothing else. |
| `captures/b/ims-*.pcap` | Network B: the INVITE from IBCF-B to the I-CSCF and on, and the RTP of TrGW-B; the requests of the SC of network A from DEA-B, and the SRR that the HSS forwards to the IP-SM-GW. |

- Three capture containers, one per bridge. The same call is in each of them, under a Call-ID of its own.
- The filters of the other decks work in each file. `sip.Method == "INVITE" && count(sip.Via) == 1` picks the INVITEs of the IBCFs out of the link.
- **Statistics > Flow Graph** on the capture of the link draws the sequence diagram between the two IBCFs.

> Guide: ["What each capture shows"](../../../docs/guide/en/interconnect.md#what-each-capture-shows)

---

## Topology hiding

| Capture | What must not be there |
| --- | --- |
| Network A | Any address of 172.28.1.0/24, and any host name of a node of network B in SIP and SDP. |
| The link | Any address of either network's inside, in Diameter too, any host name of their nodes in SIP and SDP, any identity made from an IMSI of network A, and any Record-Route. |
| Network B | Any address of 172.28.0.0/24, any host name of a node of network A in SIP and SDP, and any identity made from an IMSI of network A. |

- The script looks for the addresses in the IP headers and anywhere in the frames, and for the names of the nodes in front of the other network's domain in SIP and SDP. It finds none.
- The DEAs replace no name: the Diameter names of the SC, the HSS and the IP-SM-GW reach the other network, in Origin-Host, Route-Record and the SRA. Their addresses do not, since only the DEAs are on the link.
- Some names of the home network do show in the peer network, and should: the domain itself, in From and P-Asserted-Identity. The peer network needs the users' numbers in order to call back.
- A number and a domain tell nothing of the nodes inside, and nothing of the IMSI.

> Guide: ["What each capture shows"](../../../docs/guide/en/interconnect.md#what-each-capture-shows)

---

## The agreement of two operators

| Field | What it decides |
| --- | --- |
| `name`, `domain` | The peer network, and the host of a number that leaves as a SIP URI (TS 29.165 8.1). |
| `trusted` | Whether the peer is in the trust domain (TS 24.229 4.4). |
| `transports`, `methods` | The transports to send with, and the optional methods that the agreement allows, such as MESSAGE (TS 29.165 6.2, Table 6.1). |
| `option_tags` | `pass`, `remove` or `reject` for each option tag. With `reject` the IBCF answers 420 to a request that requires the extension. |
| `headers` | The operator's rules to remove or rewrite header fields (TS 24.229 5.10.6.2). |
| `number_format`, `local_numbers` | The form of the numbers, and how a local number becomes global (TS 29.165 8.1). |
| `codecs` | The payload formats that the peer takes (TS 29.165 7.1). |

- `profiles/network-b.yaml` is network A's agreement with network B, `network-a.yaml` network B's with network A. TS 29.165 Annex C lists such choices as option items that two operators fill in.
- `IBCF_A_PROFILE` and `IBCF_B_PROFILE` pick another file for an IBCF, which Compose then starts again with it.

> Guide: ["The profiles"](../../../docs/guide/en/interconnect.md#the-profiles)

---

## When an IBCF instance starts again

- The two dialogs of a call live in the process of the IBCF instance that took its INVITE. When that process stops, its calls stop with it, and their parties do not know: each keeps its dialog, and the TrGW keeps the context.
- TS 24.229 5.10.2.2 step 2 and 5.10.3.2 step 2 have an IBCF that controls the transport plane save the Contact, CSeq and Record-Route of a call, so that it can release the session by itself.
- Each instance keeps such a record of each of its own calls under its own name. One that starts again reads its own records, releases each TrGW context and sends a BYE in both dialogs. No instance searches through the calls of the whole network.
- A node whose configuration has a `store` section of kind `valkey` keeps those records in that server, and a recreated container reads them from there.
- The IBCFs of these two networks have no `store` section. Recreate IBCF-A during a call and nothing ends it: a BYE of a party gets 481 from the new process, and TrGW-A keeps the context of the call reserved.

> Guide: ["When an IBCF instance starts again"](../../../docs/guide/en/interconnect.md#when-an-ibcf-instance-starts-again)

---

## Wireshark display filters

| Filter | What it finds |
| --- | --- |
| `sip.Method == "INVITE" && count(sip.Via) == 1` | On the link: the INVITEs of the IBCFs, each with its own Via alone. |
| `sip.Route contains "ibcf"` | Requests on their way to or from an IBCF. |
| `sip.r-uri contains "user=phone"` | Requests with a number in a SIP URI. |
| `sip.r-uri == "tel:+12025550151"` | The INVITE after the I-CSCF of network B turned it into a tel URI. |
| `sdp.connection_info.address == 172.28.2.11` | SDP with the address of TrGW-A on the link. |
| `rtp && ip.addr == 172.28.2.0/24` | RTP between the TrGWs, with the RTP heuristic on. |
| `dns.qry.name contains "5.1.0.5.5.5.2.0.2.1.e164.arpa"` | ENUM for network B's numbers. |
| `sip.Status-Code in {404, 488}` | The rejections of the mismatch scenarios. |
| `diameter && ip.addr == 172.28.2.0/24` | On the link: the Diameter between the two DEAs. |

- The guide has nine more, among them the short messages decoded, the SRRs to the realm of the other network, and the one that looks for anything of network A's inside in the other two captures. That one must find nothing.
- Each filter belongs to one of the three captures. The script checks the frames of each capture in the order of the scenarios, and the frames that must not be there at all.

> Guide: ["Wireshark display filters"](../../../docs/guide/en/interconnect.md#wireshark-display-filters)

---

## What this project simplifies

| Where | The main items |
| --- | --- |
| IBCF | Only the non-roaming II-NNI: a REGISTER does not cross (405), and there is no Path and no `iotl`. Of the requests outside a dialog, only INVITE and MESSAGE cross. No charging data and no session timer of its own. |
| The border | No transcoding: a codec that the peer does not take is removed. IPv4 only, and only the first audio stream goes through the TrGW. |
| Ix | The IBCF drives the TrGW over the HTTP control API of the media relay, not over H.248. |
| SMS between networks | The DEA hides no topology: the Diameter names of the nodes behind it reach the other network. It does none of the work of a proxy agent, and takes its routes from its configuration alone. The network of a number comes from the number ranges of the SC alone, with no number portability. |

- Each item has a comment in the code that starts with `SIMPLIFIED:`.
- Why no transcoding: it needs codecs in the TrGW, and the nodes of this project neither encode nor decode AMR.

> Guide: ["What this project simplifies"](../../../docs/guide/en/interconnect.md#what-this-project-simplifies). The table there gives the clause and the reason of each item.

---

## Where the code is

| What | Where | The function that decides |
| --- | --- | --- |
| The profile, and what the IBCF does to each message | `screen.go`, `trust.go`, `number.go`, `codec.go`, `leg.go`, `border.go` in `internal/interconnect` | `Border.ExitRequest`, `Border.EntryRequest`, `ScreenMethod`, `FilterCodecs`, `NormalizeNumber` |
| The relay between the two dialogs of a call | `internal/b2bua` | |
| The IBCF role: the two UAs, the call, the short messages, the TrGW | `internal/ibcf` | `IBCF.prepare`, `IBCF.Screen`, `IBCF.ReleaseLeftovers` |
| The request that leaves the network | `exitIBCF` in `internal/scscf/session.go` | `exitIBCF` |
| The number in a SIP URI becoming a tel URI | `telURIOf` in `internal/icscf/session.go` | `telURIOf` |
| Short messages: the SC, the DEA, the HSS | `internal/smsc`, `internal/diameter`, `internal/hss` | `SMSC.routeTo`, `RoutingTable.Lookup` |
| The two networks, their nodes and the agreements | `deploy/interconnect/` | |

- The tests of `internal/ibcf` run two networks in one process: a fork beyond the border, a conference across it, and an instance that starts again and ends the calls it left.

> Guide: ["Where the code is"](../../../docs/guide/en/interconnect.md#where-the-code-is)

---

## If you want to run it yourself

You need not run anything to read this deck. To see the same call and short messages in captures of your own, the guide has the steps.

- ["Run it"](../../../docs/guide/en/interconnect.md#run-it). It starts the two networks, has UE B1 wait for a call, and calls its number from UE A1. The UE simulator takes network B's settings as flags, and `ue sms` of network B takes `-sc`, the number of the SC of that network, too. `ue ctl sms-availability off` makes UE B1 take no short message, for the scene of the absent user. `scripts/e2e-interconnect.sh` runs everything of this deck and checks it in the three captures.
- ["When the profiles do not match"](../../../docs/guide/en/interconnect.md#when-the-profiles-do-not-match). The commands that start an IBCF again with another agreement.
- ["Clean up"](../../../docs/guide/en/interconnect.md#clean-up). It stops the nodes and UEs of both networks and of the link.

---

## Where to go from here

- Each guide ends with what this project simplifies and where its code is.

| Document | Place |
| --- | --- |
| What the project is, and how to run it | [README.md](../../../README.md) |
| Book | [docs/book/en/](../../../docs/book/en/README.md) |
| Glossary | [docs/glossary.md](../../../docs/glossary.md) |
| Guides | [docs/guide/en/](../../../docs/guide/en/) |
