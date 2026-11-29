package interconnect

import "github.com/yuu-biz/ims-practice/internal/yamledit"

// changes is every difference between a role file of deploy/compose and
// its copy in a: the IBCF through which network A's S-CSCF sends what is
// for another network, and the address of that IBCF on the link, which
// the Lab needs (steps 11 and 12 of TS 24.229 5.4.3.2); and the
// Diameter Edge Agent (DEA) of network A, through which the SC, the
// IP-SM-GW and the HSS of network A reach network B for the short
// messages of the users of the other network (TS 23.204 6.4, GSMA IR.88
// 3.1.3.2).
//
// After changing this table or a file in deploy/compose, run
//
//	go generate ./deploy/interconnect/...
var changes = []yamledit.Change{
	{
		File: "scscf.yaml",
		Key:  "scscf.ibcf",
		Add:  true,
		Comment: `A number that ENUM maps to network B's domain, or a SIP URI of
another domain, goes here, on top of Route (TS 24.229 5.4.3.2
steps 11 and 12).`,
		Value: ibcf,
	},
	{
		File: "ipsmgw.yaml",
		Key:  "diameter.peers",
		Comment: `The HSS, the Service Centre, and the DEA of network A. The SC of
network B sends the short messages for the users of network A
through the DEAs of both networks, and DEA-A brings each one to
this IP-SM-GW by the Destination-Host of the TFR, over this
connection (RFC 6733 6.1.5). The IP-SM-GW sends nothing to the DEA.`,
		Value: []peer{
			{Address: hssAddress, OriginHost: hssHost, Kind: "hss"},
			{Address: scAddress, OriginHost: scHost, Kind: "sc"},
			{Address: deaAddress, OriginHost: deaHost, Kind: "dea"},
		},
	},
	{
		File: "sc.yaml",
		Key:  "sc.number_ranges",
		Add:  true,
		Comment: `The networks of the numbers: the MCC and the MNC of the network of
the numbers that begin with each prefix. The range of a number is
the one with the longest prefix that the number begins with, so
network B's numbers, +1202555015x, are network B's although they lie
inside the range of network A. The SC sends the SRR and the RDR for
a recipient of network B through the DEA, to the realm
epc.mnc002.mcc001.3gppnetwork.org with no Destination-Host
(TS 29.338 5.3.1.1.2, TS 23.003 19.2), and the TFR to the serving
node that the answer names, through the DEA as well.`,
		Value: []numberRange{
			{Prefix: "+120255501", MCC: "001", MNC: "01"},
			{Prefix: "+1202555015", MCC: "001", MNC: "02"},
		},
	},
	{
		File: "sc.yaml",
		Key:  "diameter.peers",
		Comment: `The HSS of network A, and its DEA, which the requests for the
recipients of network B go through. The HSS of network B alerts
this SC through the DEAs too, over the connection to the DEA.`,
		Value: []peer{
			{Address: hssAddress, OriginHost: hssHost, Kind: "hss"},
			{Address: deaAddress, OriginHost: deaHost, Kind: "dea"},
		},
	},
	{
		File: "hss.yaml",
		Key:  "hss.service_centres",
		Comment: `The Service Centres this HSS can alert, by the SC address that the
SC-Address of an S6c request carries (TS 29.338 5.3.1.2): that of
network A, alerted over the connection it opened, and that of
network B, whose realm is not of network A, alerted through the DEA
of network A over the connection that the DEA opened. Network B's
SC holds the short messages of its users for the users of network
A that were absent.`,
		Value: []serviceCentre{
			{Address: "12025550100", Hosts: []string{scHost}},
			{Address: "12025550150", Hosts: []string{"sc.ims.mnc002.mcc001.3gppnetwork.org"}, Realm: "ims.mnc002.mcc001.3gppnetwork.org"},
		},
	},
	{
		File: "lab.yaml",
		Key:  "lab.node_addresses",
		Add:  true,
		Comment: `IBCF-A and DEA-A send their HEP copies from their addresses on
ims0. Their addresses on nni0 are their own ends of the messages
with network B, which tells the Lab whether each of them sent or
received each of those (a/ibcf.yaml, a/dea.yaml).`,
		Value: map[string][]string{"ibcf-a": {"172.28.2.10"}, "dea-a": {"172.28.2.12"}},
	},
}

// peer is one entry of the diameter.peers sequence, with its keys in the
// order the files of deploy/compose write them.
type peer struct {
	Address    string `yaml:"address"`
	OriginHost string `yaml:"origin_host"`
	Kind       string `yaml:"kind"`
}

// numberRange is one entry of sc.number_ranges.
type numberRange struct {
	Prefix string `yaml:"prefix"`
	MCC    string `yaml:"mcc"`
	MNC    string `yaml:"mnc"`
}

// serviceCentre is one entry of hss.service_centres.
type serviceCentre struct {
	Address string   `yaml:"address"`
	Hosts   []string `yaml:"hosts,flow"`
	Realm   string   `yaml:"realm,omitempty"`
}

// The HSS and the SC of network A, as deploy/compose names them, and
// the DEA of network A (a/dea.yaml), by its name in the realm of TS
// 23.003 19.2 of network A.
const (
	hssHost    = "hss.ims.mnc001.mcc001.3gppnetwork.org"
	hssAddress = hssHost + ":3868"
	scHost     = "sc.ims.mnc001.mcc001.3gppnetwork.org"
	scAddress  = scHost + ":3868"
	deaHost    = "dea.epc.mnc001.mcc001.3gppnetwork.org"
	deaAddress = deaHost + ":3868"
)

// ibcf is the IBCF of network A (a/ibcf.yaml).
const ibcf = "sip:ibcf.ims.mnc001.mcc001.3gppnetwork.org:5060"
