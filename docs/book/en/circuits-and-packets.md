# Circuit switching and packet switching

The previous chapter showed that voice becomes packets every 20 ms and suffers from delay, jitter and loss. Telephone networks once carried voice in a way that has none of these weaknesses: circuit switching, which keeps a line for the call alone for as long as it lasts. This chapter compares circuit switching with packet switching, and shows how mobile networks moved from circuits to packets over the generations, and why, from 4G on, calls need IMS to carry them.

## Circuit switching keeps a line for the call

Think of an old fixed telephone. When you dial, exchanges connect a line to the callee section by section and give it to this call alone for as long as the call lasts. Digital networks kept the idea: a path of 64 kbit/s is reserved from the start of the call to its end.

Nobody else uses a reserved line, so there is no delay or jitter from congestion; the voice takes the same time to arrive throughout the call. In return, the line stays taken while nobody talks. And when no line can be reserved, the call does not start, and an "all lines are busy" announcement comes back.

## Packet switching carries packet by packet

In packet switching, data is cut into packets, each with its destination written on it. The equipment on the way looks at one packet at a time and sends it on. Many users' packets share the same line; while someone is silent, the line can carry another person's packets.

With no line kept, lines are used efficiently. In return, packets wait in queues inside busy equipment, which brings delay and jitter, and packets that overflow are thrown away. The three weaknesses of the previous chapter are the very nature of packet switching.

![On the left, circuit switching: one path is given to this call alone from its start to its end, and stays taken while nobody talks. On the right, packet switching: the packets of several users share one line, and the next hop is chosen packet by packet](illustrations/circuit-and-packet.svg)

## CS and PS in mobile networks

The standards of mobile networks keep the two apart as well. According to 3.2 and 3.3 of TS 23.002 (V18.0.0), which sets the architecture of 3GPP networks, the centre of the network, the core network, consists of the circuit-switched **CS domain**, the packet-switched **PS domain**, and IMS.

- The CS domain offers connections for which network resources are given at set-up and released at release (3.3.1). It is the part that has carried mobile voice calls through switches, the MSCs.
- The PS domain offers connections that carry data in packets, each routed independently of the one before (3.3.2). It is the part that carries the connection to the internet.

| | CS domain | PS domain |
| --- | --- | --- |
| Use of resources | Given to the connection while it lasts | Shared packet by packet |
| For voice | Constant delay, little jitter or loss | Delay, jitter and loss with congestion |
| Efficiency | Uses resources even in silence | Uses them only when there is something to send |
| What it has carried | Voice calls, short messages | The connection to the internet |

## 4G networks have no CS domain

The mobile networks of 2G (GSM) and 3G (UMTS) have both a CS and a PS domain, and carried voice over CS and data over PS.

What changed with LTE, the 4G radio, is that its access network (E-UTRAN) does not connect to the CS domain. TS 23.002 3.3.1 says that with E-UTRAN access the CS domain is not supported. An LTE network carries only packets. To make calls over LTE, something has to take on the four jobs of a call over packets. That is IMS.

TS 23.002 3.3a describes IMS as the core network elements that provide multimedia services, such as voice, video and text, delivered over the PS domain. And 4.1 of TS 23.228 (V18.12.0) says that IMS is independent of the CS domain: a network does not need a CS domain to build IMS.

Making calls through IMS over LTE is called **VoLTE** (Voice over LTE). The 5G radio (NR) and core network (5GC) also carry only packets, and calls over them are called **VoNR** (Voice over NR). TS 23.228 4.0 gives GPRS (the packets of 2G and 3G), EPC (the 4G packet core) with E-UTRAN (the 4G radio access network), and 5GS (5G) as examples of access that IMS can use. Across generations of access, IMS takes on calls in the same way.

## Mechanisms for the move away from circuits

Not every network and phone moved to IMS at once. A phone attached to LTE may switch to a 3G or 2G network with a CS domain just to make or receive a call; this is called CS fallback (TS 23.272). A VoLTE call that leaves LTE coverage may be handed over to a CS network; this is called SRVCC (TS 23.216). This book covers neither, and explains calls made entirely in IMS.

## What calls over packets need

What circuit switching gave for free has to be provided by someone in a packet network:

- Handling that lets packets of voice through ahead of other data, to keep the three weaknesses of the previous chapter small.
- Signalling that finds the callee from the number and carries ringing and answering. In circuit switching the exchanges did this while connecting the line.

The network that carries packets takes on the first, and IMS the second. The next chapter draws the path from a phone to the other end in three layers, radio, packet core and IMS, and shows which layer does what. [The path from a phone to the other end](network-layers.md)
