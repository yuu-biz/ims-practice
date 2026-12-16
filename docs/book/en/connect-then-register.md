# Connecting and registering

Sometimes a smartphone shows signal bars and "4G", the web works, and yet calls do not. Being connected to the network and being able to make calls are different states. This chapter divides the time from switching on to making calls into four procedures: reaching the network by radio, attaching to the packet core, connecting for IMS and discovering the P-CSCF, and registering in IMS. Then it sorts out the kinds of "name" and "destination" that registration uses.

## From switching on to making calls

A VoLTE phone goes through these procedures in order. The connection for IMS may be made within the attach, but as a rule each procedure starts once the one before it is done.

![The time from switching on to making calls. The phone reaches a base station by radio, attaches to the packet core and receives an IP address and a default bearer. Signal bars and 4G now show. If the connection that is not for IMS is made here the web works, but calls do not. Then the phone makes a connection for IMS and receives the address of the P-CSCF, sends an IMS registration to the P-CSCF, and only when the 200 OK comes back can it make and receive calls](illustrations/connect-then-register.svg)

1. **Reach the network by radio.** The phone finds a base station and connects over the air.
2. **Attach to the packet core.** The phone asks the packet core to connect it (on LTE this is called attach). The packet core checks the SIM's subscriber, gives the phone an IP address and sets up a PDN connection. A PDN connection is the association between the phone and an external packet network, which an APN (Access Point Name, the name of the packet network to connect to) stands for. When it is made it comes with its first bearer, the default bearer, which stays for as long as the connection does (TS 23.401 V18.8.0 3.1, 4.7.2.1). If the phone does not give an APN in the attach, the network connects it to the default APN of its subscription data (5.3.2.1, step 12). The phone gives the IMS APN in the attach only when its home operator has configured it beforehand to do so (GSMA IR.92 v24.0 4.4.1). So what the attach makes may be a connection that is not for IMS (for example one for the internet). Here the network also indicates to the phone whether it can expect IMS voice calls in this network (TS 23.401 4.3.5.8).
3. **Connect for IMS and learn its point of contact.** The phone sends its IMS signalling (SIP) over a PDN connection to the IMS APN. It does not let apps that are not IMS, such as the web, use this connection (IR.92 4.4.1). If the attach has not made the connection for IMS, the phone makes it before registering (IR.92 4.4.1). This connection also comes with a default bearer of its own, which carries the SIP signalling (IR.92 4.4.1). When the phone makes the connection it also asks for the address of the P-CSCF, the first point of contact of IMS (IR.92 4.5). 5.1.1.0 of TS 23.228 (V18.12.0) gives three ways to learn the address: receiving it from the network while the connection is set up, receiving it by DHCP (the protocol by which a device asks a server of the network for its IP settings) after the connection, or having it configured in the phone beforehand. A VoLTE phone and its network must support the first way, and the phone uses the addresses it received when it set up the PDN connection to the IMS APN (IR.92 4.5).
4. **Register in IMS.** The phone sends a REGISTER to the P-CSCF to tell IMS that "this user is at this phone now". When the network has checked who it is and a 200 OK comes back, the registration is done. REGISTER is one of the requests of SIP, the signalling protocol of IMS, and the receiver answers with a numbered response: the 200s mean success, the 400s that something is missing on the side of the request.

Only when steps 1 to 4 are done can the phone make and receive calls. The bars and "4G" mean that steps up to 2 are done. The web works because a connection that is not for IMS, such as one for the internet, has been made, over which IP packets can be sent. The illustration draws the case where the attach (step 2) makes that connection. For a phone that gives the IMS APN in the attach, what the attach makes is the connection for IMS. The web may not use the connection for IMS, so the connection for the internet is made separately. The PDN connection to the IMS APN carries more than SIP signalling: when a call starts, the network adds a dedicated bearer for voice to the same connection, and the voice of the call goes on that bearer (TS 23.401 4.7.2.1, IR.92 4.4.2). Calls do not work until step 4 is done. TS 23.228 5.1.0 says that a path for IMS signalling must be available before the phone can ask for IMS services, and 5.2.2.3 says that IMS registration can start once the access registration is done and IP connectivity is gained.

## Two checks of who the user is

At step 2, attaching, and at step 4, registering, the network checks who the user is both times. But the party that checks and the purpose differ.

| | Attaching to the packet core | Registering in IMS |
| --- | --- | --- |
| The equipment that checks | The packet core (the MME in 4G) | The S-CSCF of IMS |
| The name that is checked | The SIM subscriber's number (IMSI) | The private identity of IMS (IMPI) |
| What it makes possible | Sending IP packets | Making and receiving calls by phone number |

6.1.1 of TS 33.203 (V18.1.0) says that, before the IMS services can be used, at least one public identity must be registered and the private identity authenticated in IMS. The result of the check in the packet core does not stand in for IMS registration. IMS, a layer apart from the packet core, checks who the user is by itself.

## Five kinds of name and destination

Registration involves several similar "names". With the example user of this book they line up as follows. The values are the test values of this repository.

| Kind | Example | What it is for | Who decides it |
| --- | --- | --- | --- |
| IMSI | `001010000000001` | The packet core tells the SIM subscriber by it | The operator, who writes it on the SIM |
| Private identity (IMPI) | `001010000000001@ims.mnc001.mcc001.3gppnetwork.org` | Registration and authentication in IMS | The operator; the phone cannot change it |
| Public identity (IMPU) | `sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org`, `tel:+12025550101` | The name by which other users call | The operator |
| Phone number | +1 202 555 0101 | The number people remember and dial; one of the forms of a public identity | The numbering plan (ITU-T E.164) |
| Contact | `sip:…@172.28.0.100:5060` | Where SIP requests reach this phone now | The phone, at each registration |

- The **private identity** is the name for authentication. According to 4.3.3.1 of TS 23.228, it has the form of an NAI, like an email address, which can contain a form of the IMSI. It is in every registration request, but is not used to route signalling. It stands for the subscription, not the person.
- The **public identity** is the name by which other users call (4.3.3.2). A user has at least one in the form of a SIP URI, and may have one in the form of a phone number (a tel URI). A public identity has to be registered before it can be used to make calls. One private identity is linked to several public identities (4.3.3.4). In this example, the SIP URI and the tel URI form a set, and registering one registers both.
- A **phone number** in a tel URI may be written with separators such as hyphens. They are only there to make it easier to read and do not change the number: `tel:+1-202-555-0101` and `tel:+12025550101` name the same number (RFC 3966 4, 5.1.1). A tel URI cannot contain spaces.
- The **Contact** is where the phone receives requests now, an address with its IP address and port. It is not a geographic location. When the phone reconnects and its IP address changes, the Contact changes too.

Delivering an incoming call uses the phone number, the public identity and the Contact of the table, in that order. The number the caller dialled becomes a public identity; the network looks up, from the registration, the Contact of the phone of that public identity, and sends the signalling there. The IMSI and the private identity are never seen by the other party.

## How steps 3 and 4 look in this implementation

The appendix [Go for reading the code](go-reading.md) explains how to read the code, and the story can be followed with the code skipped.

The EPC stub accepts only a PDN connection to the IMS APN (`ims`). The VoLTE UE gives this APN in its first attach request, the case that IR.92 4.4.1 allows when the home operator has configured the phone beforehand that way. The stub returns the IP address and the address of the P-CSCF in this message:

[internal/epc/api.go](../../../internal/epc/api.go)

```go
// ActivateDefaultEPSBearerContextRequest is ACTIVATE DEFAULT EPS BEARER
// CONTEXT REQUEST (TS 24.301 8.3.6). The PDN address is the UE's IP
// address, and the PCO lists the P-CSCFs, the first one preferred (TS
// 24.229 L.2.2.1).
type ActivateDefaultEPSBearerContextRequest struct {
	EPSBearerIdentity            uint8                        `json:"eps_bearer_identity"`
	ProcedureTransactionIdentity uint8                        `json:"procedure_transaction_identity"`
	EPSQoS                       EPSQoS                       `json:"eps_qos"`
	AccessPointName              string                       `json:"access_point_name"`
	PDNAddress                   PDNAddress                   `json:"pdn_address"`
	ProtocolConfigurationOptions ProtocolConfigurationOptions `json:"protocol_configuration_options"`
}
```

This message, which sets up the default bearer, carries the bearer's quality (`EPSQoS`), the name of what the phone connects to (`AccessPointName`), the phone's IP address (`PDNAddress`), and the list of P-CSCF addresses (`ProtocolConfigurationOptions`). The address assignment of step 2 and the connection for IMS and the P-CSCF of step 3 come in one message. The stub leaves out the check of the SIM subscriber, the radio and the forwarding of packets. The softphone UE skips steps 2 and 3 and sends its REGISTER straight to the P-CSCF address in its configuration.

Both UEs do step 4, registration, by the same IMS procedure. The next chapter looks at who checks whom in that registration, and what each node keeps. [The first registration](first-registration.md)
