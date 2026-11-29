package diameter

const (
	// ApplicationIDCx is the Cx application (IANA AAA parameters,
	// 3GPP TS 29.228 and TS 29.229).
	ApplicationIDCx uint32 = 16777216
	// ApplicationIDSh is the Sh application (IANA AAA parameters,
	// 3GPP TS 29.328 and TS 29.329 6.4.4).
	ApplicationIDSh uint32 = 16777217
	// ApplicationIDRx is the Rx application between the P-CSCF and the
	// PCRF (TS 29.214 5.1). go-diameter's default dictionary has it.
	ApplicationIDRx uint32 = 16777236
	// ApplicationIDRelay is the Application Id that a relay agent
	// advertises in its capabilities exchange in place of the
	// applications it relays, since it relays every one (RFC 6733 2.4).
	ApplicationIDRelay uint32 = 0xffffffff
	// VendorID3GPP is the IANA enterprise number of 3GPP.
	VendorID3GPP uint32 = 10415
)

// Result-Code values (RFC 6733 7.1).
const (
	DiameterSuccess            uint32 = 2001 // 7.1.2
	DiameterCommandUnsupported uint32 = 3001 // 7.1.3
	// DiameterTooBusy is the answer of a node that is up but cannot
	// serve this request. RFC 6733 7.1.3 tells its sender to try an
	// alternate peer.
	DiameterTooBusy uint32 = 3004 // 7.1.3
	// DiameterUnableToDeliver says that the request got no further, not
	// that the node that answered it is gone (7.1.3).
	DiameterUnableToDeliver uint32 = 3002 // 7.1.3
	// DiameterRealmNotServed is the answer of an agent that has no
	// route for the Destination-Realm of a request (6.1.6).
	DiameterRealmNotServed uint32 = 3003 // 7.1.3
	// DiameterLoopDetected is the answer of an agent that finds its own
	// identity in the Route-Record of a request (6.1.3).
	DiameterLoopDetected uint32 = 3005 // 7.1.3
	// DiameterApplicationUnsupported is the answer to a request for an
	// application that the node does not support, such as one for a
	// relay agent itself, which supports none of its own (6.1.4).
	DiameterApplicationUnsupported uint32 = 3007 // 7.1.3
	// DiameterUnknownPeer is the answer to a CER from a peer that the
	// local policy of the node does not take (5.3).
	DiameterUnknownPeer           uint32 = 3010 // 7.1.3
	DiameterUnknownSessionID      uint32 = 5002 // 7.1.5
	DiameterAuthorizationRejected uint32 = 5003 // 7.1.5
	DiameterAVPOccursTooManyTimes uint32 = 5009 // 7.1.5
	DiameterNoCommonApplication   uint32 = 5010 // 7.1.5
	// DiameterInvalidAVPLength is the answer to a request with an AVP
	// whose length does not fit it, which names that AVP in a Failed-AVP
	// (7.1.5, 7.5).
	DiameterInvalidAVPLength uint32 = 5014 // 7.1.5
	DiameterUnableToComply   uint32 = 5012 // 7.1.5
)

// DisconnectCause is the Disconnect-Cause AVP of a DPR (RFC 6733 5.4.3).
type DisconnectCause uint32

const (
	Rebooting            DisconnectCause = 0
	Busy                 DisconnectCause = 1
	DoNotWantToTalkToYou DisconnectCause = 2
)
