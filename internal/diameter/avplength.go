package diameter

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
	"github.com/fiorix/go-diameter/v4/diam/dict"
)

// This file is what a relay agent does with a message whose AVPs
// go-diameter could not read to the end. A relay sends the AVPs that it
// does not read on as they came (RFC 6733 2.7, 6.1.9), so it takes a
// message of which go-diameter read every AVP, those that did not decode
// as the dictionary has them among them (framed). It does not take one
// of which go-diameter dropped AVPs: an AVP whose length runs past the
// end of the message, or a header of an AVP cut short, stops the reading
// there, and the AVPs from that one on are gone. Sending the rest on
// would send another request than the one that came. The relay answers
// such a request DIAMETER_INVALID_AVP_LENGTH instead (7.1.5).

// readFrame reads one message from r as the octets that came: the
// header, and the rest of the octets that its Message Length counts (RFC
// 6733 3).
func readFrame(r io.Reader) ([]byte, error) {
	header := make([]byte, diam.HeaderLength)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	length := int(header[1])<<16 | int(header[2])<<8 | int(header[3])
	if length < diam.HeaderLength {
		return nil, fmt.Errorf("diameter: Message Length %d is shorter than the header", length)
	}
	frame := make([]byte, length)
	copy(frame, header)
	if _, err := io.ReadFull(r, frame[diam.HeaderLength:]); err != nil {
		return nil, err
	}
	return frame, nil
}

// avpOctets are the octets of the AVPs that go-diameter read of m, each
// with its padding (RFC 6733 4).
func avpOctets(m *diam.Message) int {
	n := 0
	for _, a := range m.AVP {
		n += a.Len()
	}
	return n
}

// framed reports whether go-diameter read every AVP of frame into m: the
// AVPs it read, padding included, fill the octets that the Message Length
// of the header counts. An AVP that did not decode as the dictionary has
// it is among them, as the octets that came (datatype.Unknown).
func framed(m *diam.Message, frame []byte) bool {
	return m != nil && m.Header != nil && diam.HeaderLength+avpOctets(m) == len(frame)
}

// failedAVPOfLength is the Failed-AVP of the answer DIAMETER_INVALID_AVP_LENGTH
// to frame, of which go-diameter read the AVPs of m and stopped at the next
// one (RFC 6733 7.1.5, 7.5). The length of that AVP runs past the end of
// the message, or its header is cut short, so the Failed-AVP holds a copy
// of the header, with zeros in place of what is cut off, and a payload of
// zeros of the least length of its data type. A type that the dictionary
// does not name, and a Grouped AVP, get no payload.
func failedAVPOfLength(m *diam.Message, frame []byte) *diam.AVP {
	rest := frame[diam.HeaderLength+avpOctets(m):]
	header := make([]byte, 8)
	copy(header, rest)
	var vendor uint32
	if header[4]&avp.Vbit != 0 {
		header = make([]byte, 12)
		copy(header, rest)
		vendor = binary.BigEndian.Uint32(header[8:12])
	}
	code := binary.BigEndian.Uint32(header[0:4])
	payload := 0
	if a, err := dict.Default.FindAVPByCode(m.Header.ApplicationID, code, vendor); err == nil {
		payload = leastLength(a.Data.Type)
	}
	offending := append(header, make([]byte, payload)...)
	return diam.NewAVP(avp.FailedAVP, avp.Mbit, 0, datatype.Unknown(offending))
}

// leastLength is the least length of the data of an AVP of type t (RFC
// 6733 4.2, 4.3.1): the fixed length of a number, and none for a string
// or a group of AVPs.
func leastLength(t datatype.TypeID) int {
	switch t {
	case datatype.Integer32Type, datatype.Unsigned32Type, datatype.Float32Type, datatype.EnumeratedType, datatype.TimeType:
		return 4
	case datatype.Integer64Type, datatype.Unsigned64Type, datatype.Float64Type:
		return 8
	}
	return 0
}

// invalidAVPLengthAnswer is the answer of local to request, which has an
// AVP of an invalid length: Result-Code DIAMETER_INVALID_AVP_LENGTH, a
// permanent failure whose answer has no E bit, and the Failed-AVP that
// names the AVP (RFC 6733 7.1.5, 7.2, 7.5).
func invalidAVPLengthAnswer(local Identity, request *diam.Message, failed *diam.AVP) *diam.Message {
	m := NewAnswer(request)
	local.AddOrigin(m)
	m.NewAVP(avp.ResultCode, avp.Mbit, 0, datatype.Unsigned32(DiameterInvalidAVPLength))
	m.AddAVP(failed)
	return m
}
