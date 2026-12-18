# Who makes the standards

A smartphone from one company calls a smartphone from another company on another operator's network. The phones, the base stations and the IMS equipment were all built by different makers. They can still talk because all of them exchange signalling and voice by the same agreements. Each part of the map in the previous chapter has bodies that set its agreements. This chapter shows which layer the IETF, 3GPP and the GSMA each take on, and how to read the numbers of the documents that this book cites.

## Different bodies, different layers

| Body | What it sets | Examples in this book |
| --- | --- | --- |
| IETF | The protocols of the internet, used on any IP network, not only mobile ones | SIP (RFC 3261), SDP (RFC 8866), offer and answer (RFC 3264), RTP (RFC 3550), Diameter (RFC 6733), DNS |
| 3GPP | The whole mobile network: the architecture and procedures of radio, packet core and IMS; how IMS uses the IETF protocols, and what it adds to them | The architecture of IMS (TS 23.228), how IMS uses SIP (TS 24.229), authentication and protection in IMS (TS 33.203), Diameter with the HSS (TS 29.228, TS 29.229) |
| GSMA | Profiles that let operators and phone makers interoperate: of the many options of 3GPP, which must be implemented | IR.92 for VoLTE, NG.114 for VoNR |
| ITU-T | Agreements common to telephone networks | Voice coding G.711, the form of phone numbers E.164, guidance on delay G.114 |
| National bodies | Agreements between the operators of one country; in Japan, the TTC | Interconnection of operators' IMS networks (JJ-90.30) |

The IETF and 3GPP relate as parts and assembly drawings. SIP and RTP are IETF parts, and 3GPP decides how IMS puts them together, which headers it adds, and in what order it uses them. 4.0 of TS 23.228 (V18.12.0) says that, to be independent of the access and to work smoothly with terminals on the internet, IMS conforms as far as possible to IETF standards wherever an IETF protocol was chosen.

The GSMA profiles choose further from those drawings. 3GPP specifications have many options so as to suit many networks. If a phone maker and an operator choose different options, both can conform to the specifications and still fail to work together. 1.1 of IR.92 (v24.0), the VoLTE profile, says that it sets, from the 3GPP specifications, the minimum set of features that the phone and the network must implement for an interoperable, high-quality telephony service. The requirement on phones for AMR and AMR-WB in [What voice becomes inside the network](voice-as-data.md), for example, is in 3.2.1 of IR.92.

## The numbers of 3GPP documents

A 3GPP document is named TS (Technical Specification) or TR (Technical Report), followed by a two-digit series and a three-digit number. The series is the subject:

| Series | Subject | Examples |
| --- | --- | --- |
| 21 | Vocabulary | TR 21.905 (vocabulary and abbreviations) |
| 22 | Service requirements | |
| 23 | Architecture and the flow of procedures | TS 23.002 (network architecture), TS 23.228 (IMS), TS 23.401 (EPC) |
| 24 | Protocols between the phone and the network | TS 24.229 (SIP in IMS) |
| 26 | Codecs and media | TS 26.114 (voice and video in IMS) |
| 29 | Protocols inside the core network | TS 29.228, TS 29.229 (Cx with the HSS) |
| 33 | Security | TS 33.203 (authentication and protection in IMS) |

3GPP writes a subject at three levels: what is required, what each piece of equipment does, and what the messages contain. For IMS, TS 23.228 gives what each piece of equipment does and the flow of the procedures, and TS 24.229 gives the SIP headers and the behaviour of each piece of equipment. That is why the introduction of this book often cites the TS 23 series, and the intermediate chapters the TS 24 and TS 29 series.

## Versions and clauses

3GPP specifications come out in sets called Releases, and revision continues within a Release (TR 21.900 V18.2.0 4.0B, 4.10.3.1). A Release is not a generation of mobile phones such as 3G, 4G or 5G. Release 18 contains both TS 23.401, for the packet core of LTE, and TS 23.501, for the 5G system. A chapter of this book cites a document with its version and clause, like this:

`TS 24.229 V18.11.0 5.4.1.2.2F`

- `TS 24.229` is the number of the document.
- `V18.11.0` is the version: the first 18 is Release 18, the 11 counts technical revisions within that Release, and the last 0 counts editorial corrections.
- `5.4.1.2.2F` is the number of the clause.

The same document can renumber its clauses from one version to the next, so this book gives the version it checked whenever it cites a clause.

3GPP specifications are also published as documents of ETSI, a European standards body, numbered differently: TS 24.229 is ETSI TS 124 229. The ETSI versions can be read as PDFs, and many of the versions that the chapters of this book cite were checked in the ETSI PDF. The 3GPP archive of documents holds the same versions.

## The documents behind one registration

One procedure spans several documents. The IMS registration of [The first registration](first-registration.md), for example, is set by these. The names of the protocols and procedures in the table are explained in the chapters that follow.

| What it sets | Document |
| --- | --- |
| The general rules of a SIP REGISTER, the same on any SIP network | RFC 3261, 10 |
| The flow of IMS registration and what each piece of equipment does | TS 23.228, 5.2 |
| The headers of an IMS REGISTER and the behaviour of each piece of equipment | TS 24.229, 5.1.1, 5.2.2, 5.4.1 |
| The authentication method (IMS AKA) and the protection between the phone and the P-CSCF | TS 33.203, 6.1 and 7 |
| How the response to the authentication is made | RFC 3310, RFC 4169 |
| What the I-CSCF, the S-CSCF and the HSS exchange (Cx) | TS 29.228, TS 29.229 |
| What VoLTE phones and networks must implement | GSMA IR.92 |

There is no need to memorize the standards. This book says, as it goes, which document and where a statement comes from, so that readers who want to check the original can find it by its number and version.

The jobs of a call, the shape of voice, the layers of the network and who sets the agreements are now in place. From the next chapter on, the book follows the time from switching the phone on to making a call. First comes the difference between connecting to the network and registering in IMS. [Connecting and registering](connect-then-register.md)
