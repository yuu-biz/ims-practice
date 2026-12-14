# What voice becomes inside the network

The previous chapter showed that, of the four jobs of a call, the voice takes a path apart from the signalling. What shape does the voice on that path have? This chapter shows that the voice becomes a sequence of numbers, cut into small packets, and what carrying it in packets makes it vulnerable to. The three weaknesses that come up here, delay, jitter and loss, are why the network later gives the voice special handling.

## Turning voice into numbers

Voice is a change of air pressure, which a microphone turns into an electrical wave. To carry the wave over a digital network, its height is measured at fixed intervals and each measurement becomes a number. Measuring is called sampling, and rounding each value to one of a fixed set of steps is called quantization.

ITU-T G.711, the basic method of the telephone, measures 8000 times a second and makes each value an 8-bit number: 8000 × 8 = 64000 bits a second, or 64 kbit/s. Measuring 8000 times a second can represent pitches up to half of that, 4 kHz, which holds what matters most for telling speech sounds apart.

The appendix [Go for reading the code](go-reading.md) explains how to read the code, and the story can be followed with the code skipped.

[internal/g711/g711.go](../../../internal/g711/g711.go)

```go
// Package g711 encodes and decodes G.711 mu-law (ITU-T G.711), the
// PCMU payload of RTP (RFC 3551 4.5.14). Each 16-bit linear sample
// becomes one byte: a sign bit, a 3-bit segment and a 4-bit step,
// stored inverted.
package g711
```

The G.711 of this implementation makes one byte of each sample. The mu-law mapping takes finer steps for quiet sounds and coarser ones for loud sounds, so that 8 bits do not flatten a quiet voice.

Mobile networks usually carry the same voice in fewer bits with other methods, called codecs. Voice calls carried over a 4G network are called VoLTE ([Circuits and packets](circuits-and-packets.md) explains it). The GSMA, the industry body of mobile operators, sets out what VoLTE phones and networks must do in a document called IR.92, which requires phones to support AMR and AMR-WB (IR.92 v24.0 3.2.1). [Who makes the standards](standards.md) explains the GSMA and where this document stands. AMR-WB carries sound up to 7 kHz in far fewer bits than G.711. Whatever the codec, the shape is the same: cut time into pieces, make numbers of them, carry the numbers.

## Packets of 20 milliseconds

Sending the numbers one at a time would make the header, with its address and sequence number, bigger than the content. So a fixed stretch of time goes into one packet. When RTP carries audio, the default stretch is 20 ms (RFC 3551 4.2). With G.711, the 160 samples of 20 ms become 160 bytes of content, and 50 packets flow each second.

![The voice wave is measured 8000 times a second and turned into numbers, and every 20 ms 160 of them go into a packet with a number and a time. In the network the gaps between packets become uneven and one is lost; the receiver waits a little, puts them back at even intervals, and plays them](illustrations/voice-to-packets.svg)

The top half of the figure is the sender, the bottom half the receiver. The sender sends a packet exactly every 20 ms, but after the network the gaps between arrivals are no longer even.

## Three weaknesses of carrying voice in packets

Packets share the same lines with other people's packets as they cross the network (the next chapter looks at this more closely). Three things therefore happen to packets of voice:

- **Delay.** The time from speaking to being heard: the time to gather the samples, to encode them, to cross the network, and to wait at the receiver. With a long delay, one party starts talking thinking the other has finished, and the voices overlap. ITU-T G.114 gives guidance on the one-way delay of a conversation.
- **Jitter.** The variation in the gaps between arrivals. In the queues of busy equipment one packet waits long and the next one briefly. Played as it arrives, the sound would bunch up and break up.
- **Loss.** A packet that does not arrive. Losing one loses 20 ms of voice.

The answer to these three is the opposite of the answer for signalling. The receiver holds the packets that arrive for a short while and plays them at even intervals. The place where it holds them is called the jitter buffer. Holding longer copes with more jitter but adds delay. A lost packet is not asked for again: by the time a resent copy arrived, the moment to play those 20 ms would have passed. The receiver fills the gap from the sound around it and goes on. Signalling is resent to be sure; voice is not resent, to keep time.

## Why RTP adds a number and a time

To put packets back in order and notice losses, the receiver needs to know which place each packet has and what time its sound is from. RTP, which carries packets of voice, has a number and a time in its header for that.

[internal/rtp/rtp.go](../../../internal/rtp/rtp.go)

```go
// Packet is one RTP packet (RFC 3550 5.1).
type Packet struct {
	Marker         bool
	PayloadType    uint8
	SequenceNumber uint16
	Timestamp      uint32
	SSRC           uint32
	Payload        []byte
}
```

These are the fields of the RFC 3550 5.1 header that this implementation handles:

- `SequenceNumber` goes up by one with each packet. A gap in the numbers tells the receiver of a loss, and the numbers put the packets back in order.
- `Timestamp` is when the first sample of the content was measured. With G.711 it goes up by one per sample, so by 160 every 20 ms. The receiver spaces playback by it, and measures jitter from its difference with the time of arrival.
- `PayloadType` names the codec of the content. G.711 mu-law (PCMU) is 0 (RFC 3551 4.5.14).
- `SSRC` is a number for the sender of the stream.

RTP leaves delivery to the layer below and only adds what is needed to restore timing and order. It has no resending, because, as above, resending does not help voice.

## What the network does for voice

What the receiver can absorb is limited to some jitter and some loss. If the network is busy and delay and loss grow, the receiver cannot win them back. So a mobile network gives packets of voice, call by call, handling that lets them through ahead of other data. Where that handling is made, and on whose request, is in [The path from a phone to the other end](network-layers.md).

Over any network, voice is a stream of packets, one every 20 ms. How has the network itself carried such streams? The next chapter compares circuit switching, which keeps a line for the call, with packet switching, which carries packet by packet. [Circuit switching and packet switching](circuits-and-packets.md)
