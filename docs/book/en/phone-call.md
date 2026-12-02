# What happens when you make a call

You dial a number, and a few seconds later you hear ringing; when the other person answers, their voice comes through. When you hang up, the call disappears from their screen as well. To the user it is one action, but inside the network four jobs of different kinds are going on. This chapter tells the four apart, and shows in particular that the signalling and the voice take different paths. That distinction is the ground that every chapter of this book stands on.

## Four jobs between dialling and hearing a voice

For one call, the network does four jobs:

1. **Check who is calling.** The network checks that the calling phone belongs to a subscriber of this network who may make calls. The number shown to the other person is one the network checked, not one the phone claims.
2. **Find where the callee is now.** A phone number does not say where its owner is. A mobile phone moves with its owner, so the network has to keep, separately, where to deliver to the phone of this number at present.
3. **Carry the signals for ringing, answering and hanging up.** "I want to talk to this number", "it is ringing", "they answered", "they hung up": these notices pass between the two phones and the network. The same signalling also says where the voice should be sent.
4. **Carry the voice.** While the two talk, the network carries the voice both ways without delay, all the time.

Jobs 1 and 2 prepare for delivering the signalling to the right party. The signalling of job 3 settles who talks to whom, from when, and where the voice goes; the voice of job 4 flows as that signalling settled.

## Signalling and voice take different paths

The signalling of job 3 and the voice of job 4 need very different things.

| | Signalling | Voice |
| --- | --- | --- |
| Amount and timing | A few short notices at the start and the end of the call | Several dozen small pieces a second in each direction, for as long as the call lasts |
| What matters | Arriving surely and in order; a little delay does no harm | Arriving without delay; losing a little is better than waiting |
| Who deals with it | The equipment in the network that controls calls | The two phones that talk; the network only carries it |

Carrying notices that must arrive surely and a stream that must not be late in the same way would hurt one of them. So a telephone network passes the signalling through the equipment that controls calls, and lets the voice flow between the phones along the path that the signalling chose.

The figure below calls a phone by the word of the 3GPP standards, UE (User Equipment), and the equipment in the network that controls the call IMS. INVITE and 200 OK on the lines are names of signals, and RTP is the name of the way voice is carried. IMS comes later in this chapter, and INVITE and RTP in later chapters.

![The INVITE of the calling UE 1 reaches the called UE 2 through IMS, the network's call control, and the response, a 200 OK, goes back the same way. The voice, in RTP, flows both ways between UE 1 and UE 2 and does not go through IMS](figures/phone-map.signal-voice.voice.svg)

Users sometimes see this split:

- When the radio signal weakens during a call, the voice breaks up or sounds robotic, yet the call does not end at once. A few pieces of voice are lost, while as far as the signalling is concerned the call goes on.
- When the callee is busy, there is no ringing but a busy notice. The exchange of signalling alone settles the outcome, and no path for the voice is made.
- When the callee's phone is off, the message "the person you are calling is unavailable" is not the callee's voice but audio that the network plays. The network tells, with signalling and audio, that the job of finding the callee failed.

## The names of the four jobs

This book calls the signals **signalling** and the voice **media**. The part of the network that controls calls is drawn apart from the part that carries the voice in the figures as well.

In mobile networks, the four jobs belong to IMS, the subject of this book. TS 23.228 (V18.12.0), which sets the architecture of 3GPP IMS, says in 4.0 that IMS is the collection of network elements for signalling and media, and that it uses a session control capability defined by the IETF for calls and IP transport for media. In practice, signalling goes in a protocol called SIP and voice in a protocol called RTP. Later chapters look inside both.

| Job | What does it in IMS | Chapter |
| --- | --- | --- |
| Check who is calling | The HSS, which holds the subscriber data, and the S-CSCF, which accepts registrations | [The first registration](first-registration.md) |
| Find the callee | The contact learnt at registration | [Connecting and registering](connect-then-register.md), [The first registration](first-registration.md) |
| Carry the signalling | The CSCFs, which relay SIP | [One call](first-call.md) |
| Carry the voice | The two phones; the network carries it as IP packets | [What voice becomes inside the network](voice-as-data.md), [One call](first-call.md) |

Each abbreviation in the table is explained in its chapter, when its job comes up. For now it is enough to keep in mind that the equipment that handles the signalling and the path that carries the voice are apart, and that the signalling decides the path of the voice.

The next chapter turns to the fourth job, carrying the voice: what shape the voice takes inside the network, and what it is vulnerable to. [What voice becomes inside the network](voice-as-data.md)
