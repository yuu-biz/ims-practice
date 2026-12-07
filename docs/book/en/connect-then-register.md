# Connecting and registering

Sometimes a smartphone shows signal bars and "4G", the web works, and yet calls do not. Being connected to the network and being able to make calls are different states. This chapter divides the time from switching on to making calls into four procedures: reaching the network by radio, attaching to the packet core, discovering the P-CSCF, and registering in IMS. Then it sorts out the kinds of "name" and "destination" that registration uses.

## From switching on to making calls

A VoLTE phone goes through these procedures in order. The P-CSCF may be discovered within the attach, but as a rule each procedure starts once the one before it is done.

![The time from switching on to making calls. The phone reaches a base station by radio, attaches to the packet core and receives an IP address, a default bearer and the address of the P-CSCF. Signal bars and 4G now show and the web works, but calls do not. Then the phone sends an IMS registration to the P-CSCF, and only when the 200 OK comes back can it make and receive calls](illustrations/connect-then-register.svg)

1. **Reach the network by radio.** The phone finds a base station and connects over the air.
2. **Attach to the packet core.** The phone asks the packet core to connect it (on LTE this is called attach). The packet core checks the SIM's subscriber, sets up the connection for IMS, and gives the phone an IP address. The connection comes with its first bearer, the default bearer (TS 23.401 V18.8.0 4.7.2.1). Here the network also indicates to the phone whether it can expect IMS voice calls in this network (4.3.5.8).
3. **Learn IMS's point of contact.** The phone learns the address of the P-CSCF, the first point of contact of IMS. 5.1.1.0 of TS 23.228 (V18.12.0) gives three ways: receiving it from the network while the connection is set up, receiving it by DHCP after the connection, or having it configured in the phone beforehand.
4. **Register in IMS.** The phone sends a REGISTER to the P-CSCF to tell IMS that "this user is at this phone now". When the network has checked who it is and a 200 OK comes back, the registration is done. REGISTER is one of the requests of SIP, the signalling protocol of IMS, and the receiver answers with a numbered response: the 200s mean success, the 400s that something is missing on the side of the request.
5. **Make and receive calls.**

The bars and "4G" mean that steps up to 2 are done. The web works too because step 2 made a path for IP. Calls do not work until step 4 is done. TS 23.228 5.1.0 says that a path for IMS signalling must be available before the phone can ask for IMS services, and 5.2.2.3 says that IMS registration can start once the access registration is done and IP connectivity is gained.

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
- The **Contact** is where the phone receives requests now, an address with its IP address and port. It is not a geographic location. When the phone reconnects and its IP address changes, the Contact changes too.

Delivering an incoming call uses the phone number, the public identity and the Contact of the table, in that order. The number the caller dialled becomes a public identity; the network looks up, from the registration, the Contact of the phone of that public identity, and sends the signalling there. The IMSI and the private identity are never seen by the other party.

## How steps 3 and 4 look in this implementation

The appendix [Go for reading the code](go-reading.md) explains how to read the code, and the story can be followed with the code skipped.

When the VoLTE UE attaches to the EPC stub, it receives its IP address and the address of the P-CSCF in this message:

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

This message, which sets up the default bearer, carries the bearer's quality (`EPSQoS`), the name of what the phone connects to (`AccessPointName`), the phone's IP address (`PDNAddress`), and the list of P-CSCF addresses (`ProtocolConfigurationOptions`). The address assignment of step 2 and the P-CSCF of step 3 come in one message. The stub leaves out the check of the SIM subscriber, the radio and the forwarding of packets. The softphone UE skips steps 2 and 3 and sends its REGISTER straight to the P-CSCF address in its configuration.

Both UEs do step 4, registration, by the same IMS procedure. The next chapter looks at who checks whom in that registration, and what each node keeps. [The first registration](first-registration.md)
