// Command ims is one IMS node. Its roles come from the configuration
// file, so the same binary and image serve as HSS, I-CSCF,
// S-CSCF, P-CSCF, or several of them at once.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/config"
	"github.com/yuu-biz/ims-practice/internal/cx"
	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/epc"
	"github.com/yuu-biz/ims-practice/internal/fault"
	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/h248"
	"github.com/yuu-biz/ims-practice/internal/h248/mediactl"
	"github.com/yuu-biz/ims-practice/internal/hepagent"
	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/ibcf"
	"github.com/yuu-biz/ims-practice/internal/icscf"
	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/ipsec"
	"github.com/yuu-biz/ims-practice/internal/ipsmgw"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/agwstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/hssstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/ibcfstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/ipsmgwstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvlock"
	"github.com/yuu-biz/ims-practice/internal/kvstore/mmtelstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/mrfcstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/oamstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/pcscfstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/scscfstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/scstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/smscstore"
	"github.com/yuu-biz/ims-practice/internal/lab"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/mmtel"
	"github.com/yuu-biz/ims-practice/internal/mrfc"
	"github.com/yuu-biz/ims-practice/internal/oam"
	"github.com/yuu-biz/ims-practice/internal/pcscf"
	"github.com/yuu-biz/ims-practice/internal/rx"
	"github.com/yuu-biz/ims-practice/internal/sc"
	"github.com/yuu-biz/ims-practice/internal/scscf"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sh"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/sipdns"
	"github.com/yuu-biz/ims-practice/internal/smsc"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
	"github.com/yuu-biz/ims-practice/internal/xcap"
)

func main() {
	configPath := flag.String("config", "/etc/ims/node.yaml", "path to the node's YAML configuration")
	flag.Parse()

	// The maintenance API reads and sets the level of the log.
	level := new(slog.LevelVar)
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	if err := run(*configPath, log, level); err != nil {
		log.Error("node failed", "error", err.Error())
		os.Exit(1)
	}
}

func run(configPath string, log *slog.Logger, level *slog.LevelVar) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	log = log.With("node", cfg.Node)
	for _, section := range cfg.Unread() {
		log.Warn("configuration section that no role reads; the node runs as if it were left out", "section", section)
	}
	if err := diameter.LoadDictionary(); err != nil {
		return err
	}
	applications := diameterApplications(cfg)
	// The DEA relays the requests of every application, and decodes the
	// AVPs of those its dictionary has, so that its log and its HEP copies
	// name the commands of S6c and SGd that cross between networks.
	if slices.Contains(applications, sgd.ApplicationIDS6c) || slices.Contains(applications, sgd.ApplicationIDSGd) ||
		cfg.HasRole(config.RoleDEA) {
		if err := sgd.LoadDictionary(); err != nil {
			return err
		}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	stores, closeStores := newRoleStores(cfg.Store)
	defer closeStores()
	// One registry for the node: each role registers its own metrics in
	// it, under its own role label, and the maintenance listener serves
	// them all at /metrics.
	registry := metrics.NewRegistry()
	// managed are the roles that the maintenance API of the node serves.
	var managed []managedRole

	// agent stays nil without a hep section, and then observes nothing.
	var agent *hepagent.Agent
	if h := cfg.HEP; h != nil {
		if agent, err = hepagent.New(h.Collector, h.AgentID, log); err != nil {
			return fmt.Errorf("hep: %w", err)
		}
		defer agent.Close()
	}

	var node *diameter.Node
	var server *diameter.Server
	// external is the side of the dea role towards other networks, where
	// their DEAs connect; server is then the side of its own network.
	var external *diameter.Server
	var peers []*diameter.Peer
	var hssRole *hss.HSS
	var scscfRole atomic.Pointer[scscf.SCSCF]
	var epcRole *epc.EPC
	// The IP-SM-GW takes the short messages that a Service Centre brings
	// over SGd. Like the S-CSCF it is made after its peer, so the handler
	// finds it here.
	var ipsmgwRole atomic.Pointer[ipsmgw.IPSMGW]
	// The Service Centre takes the short messages that a serving node
	// brings over SGd and the alerts of the HSS over S6c. It is made
	// after the server it sends on, so the handler finds it here.
	var scRole atomic.Pointer[smsc.SMSC]
	// The P-CSCF's Rx client takes the RARs and ASRs of the PCRF. Like
	// the S-CSCF it is made after its peer, so the handler finds it here.
	var policyControl atomic.Pointer[rx.Client]
	// The relay of the dea role sends on over the connections of the
	// node, so it is made after them, and the handler finds it here.
	var deaRole atomic.Pointer[diameter.Relay]
	var stacks []*sip.Stack
	var mmtelRole *mmtel.AS
	// work is the work that the roles do of their own accord (stopNode).
	var work []func()
	// shutdown stops the node in the order of stopNode, once: when the
	// node is told to stop, and as run returns on an error that ends the
	// start of the node, for what of it has started by then.
	shutdown := sync.OnceFunc(func() {
		var sipStops []func()
		for _, s := range stacks {
			sipStops = append(sipStops, s.Close)
		}
		if mmtelRole != nil {
			sipStops = append(sipStops, mmtelRole.Close)
		}
		stopNode(work, sipStops, func() {
			diameter.StopAll(peers)
			for _, s := range []*diameter.Server{server, external} {
				if s != nil {
					s.Stop()
				}
			}
		})
	})
	defer shutdown()
	if d := cfg.Diameter; d != nil {
		node = diameter.NewNode(d.Identity, applications, d.Timers, log)
		node.Observe(agent.Diameter(diameterNodeName(cfg)))
		if cfg.HSS != nil {
			roleLog := log.With("role", config.RoleHSS)
			locks := stores.locks(config.RoleHSS, roleLog)
			store, err := hssStore(ctx, *cfg.HSS, stores, locks, roleLog)
			if err != nil {
				return err
			}
			hssConfig := *cfg.HSS
			hssConfig.UserLocks = locks
			hssConfig.Metrics = registry
			if hssRole, err = hss.New(hssConfig, store, node, roleLog); err != nil {
				return err
			}
			// The alerts to the service centres that are on their way
			// finish before the node stops.
			defer hssRole.Close()
		}
		if cfg.EPC != nil {
			epcRole = epc.New(cfg.EPC.Config, epc.NewMemoryStore(), node, log.With("role", config.RoleEPC))
		}
		if cfg.DEA != nil {
			node.Handle(relayHandler(node, &deaRole))
		} else {
			node.Handle(diameterHandler(node, hssRole, &scscfRole, epcRole, &ipsmgwRole, &scRole, &policyControl, log))
		}
		if d.Listen != "" {
			var internal diameter.Admission
			if c := cfg.DEA; c != nil {
				var outside diameter.Admission
				internal, outside = deaSides(d.Peers, net.DefaultResolver.LookupNetIP, d.Timers.Answer)
				if external, err = node.ListenAdmitting(c.ExternalListen, outside); err != nil {
					return err
				}
			}
			server, err = node.ListenAdmitting(d.Listen, internal)
			if err != nil {
				if external != nil {
					external.Stop()
				}
				return err
			}
		}
		if hssRole != nil && server != nil {
			// What the operator takes out of service on an HSS is its
			// Diameter listener and the connections on it, so a node
			// that listens for none has nothing to drain.
			managed = append(managed, managedRole{function: hssRole.Function(server),
				manage: hssRole.Manage, settings: hssRole.Settings()})
			// The S-CSCF and the service centres connect to the HSS, so
			// the RTR and the ALR go back over the server's connections.
			// A nil server would be a Peers that is not nil.
			hssRole.SetPeers(withOwnIPSMGW{Peers: server, self: node.Identity().OriginHost, ipsmgw: &ipsmgwRole})
		}
		if epcRole != nil {
			epcRole.SetAFs(server)
		}
		// One connection per entry of the diameter section, in its order,
		// so that peersOfKind finds each peer at the entry's index.
		for _, p := range d.Peers {
			peers = append(peers, node.Connect(p.PeerConfig))
		}
		// The gauge over the state of the connections belongs to the
		// node, not to a role: the roles of the node send over the same
		// connections.
		if err := diameter.RegisterPeerUp(registry, peers); err != nil {
			return err
		}
		if c := cfg.DEA; c != nil {
			relay, err := startDEA(*c, node, peers, []*diameter.Server{server, external}, registry, log.With("role", config.RoleDEA))
			if err != nil {
				return err
			}
			deaRole.Store(relay)
		}
	}
	if hssRole != nil && cfg.HSS.ProvisioningListen != "" {
		api := &http.Server{Addr: cfg.HSS.ProvisioningListen, Handler: hssRole.Provisioning(server)}
		if err := serveHTTP(api, "hss provisioning API", log, cancel); err != nil {
			return err
		}
		defer api.Close()
		log.Info("hss provisioning API listening", "address", cfg.HSS.ProvisioningListen)
	}

	// startProtectedSIP starts a stack on c with stack, a sip.Config
	// that lacks only the sent-by, for the CSCFs, whose stacks forward
	// CANCELs statelessly and, at the P-CSCF, screen requests. With
	// clientPort it binds the protected client port of TS 33.203 7.1
	// beside the port it listens on, and the requests to a peer that
	// protected reports on leave from there.
	// observe sees every message of the stack beside the HEP agent, as
	// the recorder of a subscriber trace does; nil for none.
	startProtectedSIP := func(role config.Role, c config.SIP, clientPort uint16, protected func(netip.AddrPort) bool, observe sip.Observer, stack sip.Config) (*sip.Stack, error) {
		roleLog := log.With("role", role)
		transport, err := sip.ListenProtected(c.Listen.String(), clientPort, protected, roleLog, sip.Observers(agent.SIP(string(role)), observe))
		if err != nil {
			return nil, err
		}
		stack.SentBy = c.Host + ":" + strconv.Itoa(int(c.Listen.Port()))
		stack.Timers = c.Timers()
		s, err := sip.NewStack(transport, stack, roleLog)
		if err != nil {
			transport.Close()
			return nil, err
		}
		stacks = append(stacks, s)
		return s, nil
	}
	// startSIPWith is startProtectedSIP for the stacks that send from
	// the port they listen on, which is every stack but the protected
	// one of a P-CSCF with ESP.
	startSIPWith := func(role config.Role, c config.SIP, stack sip.Config) (*sip.Stack, error) {
		return startProtectedSIP(role, c, 0, nil, nil, stack)
	}
	startSIP := func(role config.Role, c config.SIP, onRequest func(*sip.ServerTransaction), onACK func(*sip.Message)) (*sip.Stack, error) {
		return startSIPWith(role, c, sip.Config{OnRequest: onRequest, OnACK: onACK})
	}
	var resolver *sipdns.Resolver
	if cfg.PCSCF != nil || cfg.ICSCF != nil || cfg.SCSCF != nil || cfg.IPSMGW != nil || cfg.MMTel != nil || cfg.MRFC != nil || cfg.IBCF != nil {
		resolver, err = sipdns.NewResolver(cfg.DNSServer, []sip.Transport{sip.UDP, sip.TCP}, log)
		if err != nil {
			return err
		}
	}

	if c := cfg.SCSCF; c != nil {
		roleLog := log.With("role", config.RoleSCSCF)
		hss, err := hssPeers(cfg, peers, registry, config.RoleSCSCF)
		if err != nil {
			return err
		}
		traceKV, traceCfg := traceStore(stores, roleLog)
		s, err := scscf.New(scscf.Config{
			ServerName:    c.SIP.URI(),
			Host:          c.SIP.Host,
			Port:          int(c.SIP.Listen.Port()),
			HomeDomain:    cfg.HomeDomain,
			MinExpires:    c.MinExpires,
			MaxExpires:    c.MaxExpires,
			IBCF:          c.IBCF,
			UserLocks:     stores.locks(config.RoleSCSCF, roleLog),
			Metrics:       registry,
			TraceSessions: trace.New(traceKV, traceCfg, trace.SCSCF),
			Recording:     traceRecording(cfg, config.RoleSCSCF, c.Trace, traceKV, traceCfg, roleLog),
		}, hss, node, scscfStore(stores, roleLog), resolver, roleLog)
		if err != nil {
			return err
		}
		// The sweep that handles the expiries of the users runs until the
		// node stops its work.
		work = append(work, s.Close)
		scscfRole.Store(s)
		managed = append(managed, managedRole{function: s.Function(hss.Available), manage: s.Manage, diameterPeers: hss.Peers()})
		stack, err := startProtectedSIP(config.RoleSCSCF, c.SIP, 0, nil, s.TraceObserver(),
			sip.Config{OnRequest: s.OnRequest, OnACK: s.OnACK, OnCANCEL: s.OnCANCEL})
		if err != nil {
			return err
		}
		s.SetStack(stack)
	}
	if c := cfg.ICSCF; c != nil {
		var scscfs []icscf.SCSCF
		for _, e := range c.SCSCFs {
			scscfs = append(scscfs, icscf.SCSCF{Name: e.Name, Capabilities: e.Capabilities})
		}
		hss, err := hssPeers(cfg, peers, registry, config.RoleICSCF)
		if err != nil {
			return err
		}
		i, err := icscf.New(icscf.Config{HomeDomain: cfg.HomeDomain, SCSCFs: scscfs, Host: c.SIP.Host, Port: int(c.SIP.Listen.Port()),
			PSISubdomains: c.PSISubdomains, Metrics: registry},
			hss, node, resolver,
			log.With("role", config.RoleICSCF))
		if err != nil {
			return err
		}
		managed = append(managed, managedRole{function: i.Function(hss.Available), manage: i.Manage, diameterPeers: hss.Peers()})
		stack, err := startSIPWith(config.RoleICSCF, c.SIP, sip.Config{OnRequest: i.OnRequest, OnCANCEL: i.OnCANCEL})
		if err != nil {
			return err
		}
		i.SetStack(stack)
	}
	if c := cfg.PCSCF; c != nil {
		pc := pcscf.Config{Host: c.SIP.Host, Port: int(c.SIP.Listen.Port()), ProtectedServerPort: int(c.ProtectedServerPort),
			VisitedNetworkID: c.VisitedNetworkID, RelayFailureRetryAfter: c.RelayFailureRetryAfter, Metrics: registry}
		if port := c.ProtectedClientPort; port != 0 {
			// TS 33.203 6.3: IPsec ESP protects the signalling of the UEs
			// that register with IMS AKA. config has made sure that
			// sip.listen names this P-CSCF's own address, which the
			// security associations are bound to.
			espLog := log.With("role", config.RolePCSCF)
			pc.ESP = &pcscf.ESP{Address: c.SIP.Listen.Addr(), ProtectedClientPort: port,
				Confidentiality: ims.Confidentiality(c.Confidentiality),
				Kernel:          ipsec.NewKernel(espLog)}
			if file := c.WiresharkSAFile; file != "" {
				// The keys of the security associations, for a reader of
				// the capture of this deployment (TS 33.203 6.2, 6.3).
				pc.ESP.SAFile = ipsec.NewSAFile(file, espLog)
			}
		}
		if h := c.HostAccess; h != nil {
			pc.HostAccess = &pcscf.HostAccess{Gateway: h.Gateway, Address: h.Address}
		}
		roleLog := log.With("role", config.RolePCSCF)
		traceKV, traceCfg := traceStore(stores, roleLog)
		pc.TraceSessions = trace.New(traceKV, traceCfg, trace.PCSCF)
		pc.Recording = traceRecording(cfg, config.RolePCSCF, c.Trace, traceKV, traceCfg, roleLog)
		var relays []pcscf.MediaRelay
		if m := c.MediaController; m != nil {
			controller, stop, err := startMediaController(*m, c.SIP.Host, roleLog, cancel)
			if err != nil {
				return err
			}
			defer stop()
			relays = []pcscf.MediaRelay{{Name: iqRelay, Control: controller}}
		}
		for _, u := range c.MediaRelays {
			relays = append(relays, pcscf.MediaRelay{Name: u, Control: agw.NewClient(u)})
		}
		p, err := pcscf.New(pc, resolver, pcscfStore(stores, roleLog), relays, roleLog)
		if err != nil {
			return err
		}
		// The sweep that handles the expiries of the reg event
		// subscriptions runs until the node stops its work.
		work = append(work, p.Close)
		managed = append(managed, managedRole{function: p.Function(), manage: p.Manage})
		// Without a PCRF in the diameter section the P-CSCF asks no
		// policy control of the network. The PCRF serves
		// the network the P-CSCF is in, so its realm is the node's own.
		pcrf, err := pcrfPeers(cfg, peers, registry)
		if err != nil {
			return err
		}
		if pcrf != nil {
			client := rx.NewClient(node, pcrf, cfg.Diameter.Identity.OriginRealm, p.PolicyEvent, roleLog)
			policyControl.Store(client)
			p.SetPolicyControl(client)
			roleLog.Info("policy control over Rx")
		}
		stack, err := startProtectedSIP(config.RolePCSCF, c.SIP, 0, nil, p.TraceObserver(),
			sip.Config{Admit: p.AdmitUnprotected, OnRequest: p.OnRequest, OnACK: p.OnACK, OnCANCEL: p.OnCANCEL})
		if err != nil {
			return err
		}
		p.SetStack(stack)
		if port := c.ProtectedServerPort; port != 0 {
			// TS 33.203 7.1: the protected server port, on the same address.
			// It sends only to UEs, each at the one address of its security
			// associations, so its transaction timeout stays 64*T1: there
			// is no other target to move on to. With ESP its requests
			// leave from the protected client port, which the security
			// associations of each UE are bound to.
			protected := config.SIP{Listen: netip.AddrPortFrom(c.SIP.Listen.Addr(), port), Host: c.SIP.Host}
			stack, err := startProtectedSIP(config.RolePCSCF, protected, c.ProtectedClientPort, p.ProtectedPeer, p.TraceObserver(),
				sip.Config{Admit: p.AdmitProtected, OnRequest: p.OnProtectedRequest,
					OnACK: p.OnProtectedACK, OnCANCEL: p.OnProtectedCANCEL})
			if err != nil {
				return err
			}
			p.SetProtectedStack(stack)
		}
	}
	if c := cfg.IPSMGW; c != nil {
		roleLog := log.With("role", config.RoleIPSMGW)
		hss, err := hssPeers(cfg, peers, registry, config.RoleIPSMGW)
		if err != nil {
			return err
		}
		users := sh.NewClient(node, hss, cfg.HomeDomain)
		// With a Service Centre among the Diameter peers the IP-SM-GW
		// hands the short messages of its UEs to it over SGd; without one
		// it uses the stub of the SC inside this process.
		var centre ipsmgw.ServiceCentre
		var stub *sc.ServiceCentre
		if scPeers := peersOfKind(cfg, peers, config.PeerSC); len(scPeers) > 0 {
			group, err := diameter.NewPeerGroup(registry, string(config.RoleIPSMGW), scPeers...)
			if err != nil {
				return err
			}
			// The SC is in the realm of this node, which is where an OFR
			// goes; it names no instance of the SC, so whichever of them
			// answers takes the short message.
			centre = ipsmgw.NewSMSIWMSC(sgd.NewMOClient(node, group), c.ServiceCentre.Digits,
				cfg.Diameter.Identity.OriginRealm, roleLog.With("function", "sgd"))
			roleLog.Info("the short messages of the UEs go to the service centre over SGd",
				"service_centre", c.ServiceCentre.String())
		} else {
			centreLog := roleLog.With("function", "sc")
			stub = sc.New(users, scStore(stores, centreLog), centreLog)
			centre = stub
		}
		g := ipsmgw.New(ipsmgw.Config{
			URI:           c.SIP.URI(),
			HomeDomain:    cfg.HomeDomain,
			Number:        c.Number,
			ServiceCentre: c.ServiceCentre,
			UserLocks:     stores.locks(config.RoleIPSMGW, roleLog),
			Diameter:      diameterIdentity(node),
			// The ipsmgw role needs the diameter section, so the node is
			// there.
			AfterAnswer: node.AfterAnswer,
		}, centre, ipsmgwStore(stores, roleLog), ipsmgw.HSSClients{Client: users, S6cClient: sgd.NewS6cClient(node, hss)}, resolver, roleLog)
		ipsmgwRole.Store(g)
		// The sweep that ends the deliveries whose TR1N has run out runs
		// until the node stops its work.
		work = append(work, g.Close)
		managed = append(managed, managedRole{function: g.Function(hss.Available), manage: g.Manage, diameterPeers: hss.Peers()})
		if stub != nil {
			stub.SetIPSMGW(g)
		}
		stack, err := startSIP(config.RoleIPSMGW, c.SIP, g.OnRequest, nil)
		if err != nil {
			return err
		}
		g.SetStack(stack)
	}
	if c := cfg.SC; c != nil {
		roleLog := log.With("role", config.RoleSC)
		hss, err := hssPeers(cfg, peers, registry, config.RoleSC)
		if err != nil {
			return err
		}
		var dea *diameter.PeerGroup
		deaPeers := peersOfKind(cfg, peers, config.PeerDEA)
		if len(deaPeers) > 0 {
			if dea, err = diameter.NewPeerGroup(registry, string(config.RoleSC), deaPeers...); err != nil {
				return err
			}
		}
		centre, stop := startSC(ctx, *c, cfg.HomeDomain, cfg.Diameter.Timers.Answer, smscStore(stores, roleLog), node, server, hss, dea, roleLog)
		// The deliveries of this instance end with the work of the node,
		// before its Diameter connections, which the attempts send on.
		work = append(work, stop)
		scRole.Store(centre)
		managed = append(managed, managedRole{function: scFunction(centre, server, hss.Available, roleLog), manage: centre.Manage,
			diameterPeers: append(hss.Peers(), deaPeers...)})
	}
	if c := cfg.IBCF; c != nil {
		roleLog := log.With("role", config.RoleIBCF)
		listen := func(s config.SIP) (*sip.TransportLayer, error) {
			return sip.ListenObserved(s.Listen.String(), roleLog, agent.SIP(string(config.RoleIBCF)))
		}
		b, err := startIBCF(cfg.HomeDomain, *c, ibcfStore(stores, roleLog), resolver, registry, listen, roleLog)
		if err != nil {
			return err
		}
		defer b.Close()
	}
	if c := cfg.MMTel; c != nil {
		roleLog := log.With("role", config.RoleMMTel)
		// The AS is a UA on both legs of each call (TS 24.229 5.7.5), so
		// its stack belongs to a sip.UA rather than to startSIP.
		transport, err := sip.ListenObserved(c.SIP.Listen.String(), roleLog, agent.SIP(string(config.RoleMMTel)))
		if err != nil {
			return err
		}
		hss, err := hssPeers(cfg, peers, registry, config.RoleMMTel)
		if err != nil {
			return err
		}
		users := sh.NewClient(node, hss, cfg.HomeDomain)
		store := mmtelStore(stores, roleLog)
		mmtelRole = mmtel.New(mmtel.Config{
			Host:             c.SIP.Host,
			Port:             int(c.SIP.Listen.Port()),
			HomeDomain:       cfg.HomeDomain,
			HomeCountryCode:  c.HomeCountryCode,
			MRFC:             c.MRFC,
			Announcement:     c.Announcement,
			ConferenceDomain: c.ConferenceDomain,
			Timers:           c.SIP.Timers(),
		}, users, store, store, resolver, roleLog)
		managed = append(managed, managedRole{function: mmtelRole.Function(hss.Available), manage: mmtelRole.Manage, diameterPeers: hss.Peers()})
		if err := mmtelRole.Listen(transport); err != nil {
			transport.Close()
			return err
		}
		// Ut: the users change the same documents over XCAP that the AS
		// reads for each call, in the HSS over Sh. AS.Ut puts it under the
		// administrative state of the AS, so that taking the AS out of
		// service takes Ut with it.
		ut := &http.Server{Addr: c.XCAP.Listen.String(),
			Handler: mmtelRole.Ut(xcap.NewHandler(users, c.XCAP.RootPath, cfg.HomeDomain, c.XCAP.NonceKey, roleLog.With("function", "xcap")))}
		if err := serveHTTP(ut, "XCAP server", roleLog, cancel); err != nil {
			return err
		}
		defer ut.Close()
		roleLog.Info("XCAP server listening", "address", c.XCAP.Listen.String())
	}
	if c := cfg.MRFC; c != nil {
		roleLog := log.With("role", config.RoleMRFC)
		transport, err := sip.ListenObserved(c.SIP.Listen.String(), roleLog, agent.SIP(string(config.RoleMRFC)))
		if err != nil {
			return err
		}
		var processors []mrfc.Processor
		for _, url := range c.MRFPs {
			client := agw.NewClient(url)
			processors = append(processors, mrfc.Processor{Name: url, Control: client, Announcements: client})
		}
		m, err := mrfc.New(mrfc.Config{Host: c.SIP.Host, Port: int(c.SIP.Listen.Port()), NotifyURL: c.NotifyURL(), Timers: c.SIP.Timers()},
			processors, mrfcStore(stores, roleLog), resolver, roleLog)
		if err != nil {
			transport.Close()
			return err
		}
		managed = append(managed, managedRole{function: m.Function(), manage: m.Manage})
		if err := m.Listen(transport); err != nil {
			transport.Close()
			return err
		}
		defer m.Close()
		// Mp: the MRFPs report the end of each announcement here.
		notify := &http.Server{Addr: c.Notify.String(), Handler: m.NotifyHandler()}
		if err := serveHTTP(notify, "Notify server", roleLog, cancel); err != nil {
			return err
		}
		defer notify.Close()
		roleLog.Info("Notify server listening", "address", c.Notify.String(), "mrfp", c.MRFPs)
	}
	if c := cfg.AGW; c != nil {
		roleLog := log.With("role", config.RoleAGW)
		store, err := agwStore(stores, cfg.Node, config.RoleAGW, roleLog)
		if err != nil {
			return err
		}
		relay, stop, err := startMediaNode(*c, nil, store, roleLog, cancel)
		if err != nil {
			return err
		}
		managed = append(managed, managedRole{function: relay.Function(string(config.RoleAGW)), manage: relay.Manage})
		defer stop()
	}
	if c := cfg.MRFP; c != nil {
		roleLog := log.With("role", config.RoleMRFP)
		announcements, err := agw.LoadAnnouncements(c.Announcements)
		if err != nil {
			return err
		}
		store, err := agwStore(stores, cfg.Node, config.RoleMRFP, roleLog)
		if err != nil {
			return err
		}
		relay, stop, err := startMediaNode(c.AGW, announcements, store, roleLog, cancel)
		if err != nil {
			return err
		}
		managed = append(managed, managedRole{function: relay.Function(string(config.RoleMRFP)), manage: relay.Manage})
		defer stop()
	}
	if epcRole != nil {
		// Close, not Shutdown, on the way out: a UE's event stream never
		// finishes by itself.
		api := &http.Server{Addr: cfg.EPC.API.String(), Handler: epcRole.Handler()}
		if err := serveHTTP(api, "epc API", log, cancel); err != nil {
			return err
		}
		defer api.Close()
		log.Info("epc API listening", "address", cfg.EPC.API.String())
	}
	if c := cfg.Lab; c != nil {
		roleLog := log.With("role", config.RoleLab)
		var ues []lab.UESimulator
		for _, u := range c.UEs {
			ues = append(ues, lab.UESimulator{Name: u.Name, Control: u.Control})
		}
		l, err := lab.New(lab.Config{MaxMessages: labMessages, HSSProvisioning: c.HSSProvisioning, EPC: c.EPC, FaultAgent: c.FaultAgent, TCE: c.TCE, UEs: ues,
			NodeAddresses: c.NodeAddresses}, roleLog)
		if err != nil {
			return err
		}
		addr, err := net.ResolveUDPAddr("udp", c.HEPListen)
		if err != nil {
			return err
		}
		collector, err := net.ListenUDP("udp", addr)
		if err != nil {
			return err
		}
		defer collector.Close()
		go func() {
			if err := l.ServeHEP(collector); err != nil {
				roleLog.Error("HEP collector failed", "error", err.Error())
				cancel()
			}
		}()
		// Close, not Shutdown, on the way out: an open /api/events stream
		// never finishes by itself.
		web := &http.Server{Addr: c.HTTPListen, Handler: l.Handler()}
		if err := serveHTTP(web, "lab HTTP server", roleLog, cancel); err != nil {
			return err
		}
		defer web.Close()
		roleLog.Info("lab listening", "hep", c.HEPListen, "http", c.HTTPListen)
	}
	if c := cfg.OAM; c != nil {
		roleLog := log.With("role", config.RoleOAM)
		server, err := newOAM(cfg.Node, *c, stores, registry, roleLog)
		if err != nil {
			return err
		}
		// The watchers of the nodes stop with the node, and the role
		// waits for them, so that each has saved how far it sent.
		notifications := make(chan struct{})
		go func() {
			defer close(notifications)
			if err := server.RunNotifications(ctx); err != nil {
				roleLog.Info("no alarm notifications", "reason", err.Error())
			}
		}()
		defer func() {
			cancel()
			<-notifications
		}()
		// Close, not Shutdown, on the way out: a bulk provisioning or a
		// backup streams its answer, and the node must not wait for one
		// to finish. A backup cut short leaves no archive, since the
		// store makes one readable only once it is whole.
		api := &http.Server{Addr: c.HTTPListen, Handler: oamHandler(server)}
		if err := serveHTTP(api, "oam HTTP server", roleLog, cancel); err != nil {
			return err
		}
		defer api.Close()
		roleLog.Info("oam listening", "http", c.HTTPListen, "nodes", len(c.Nodes))
	}
	if c := cfg.Fault; c != nil {
		roleLog := log.With("role", config.RoleFault)
		api, err := net.Listen("tcp", c.HTTPListen)
		if err != nil {
			return fmt.Errorf("fault API: %w", err)
		}
		stop := startFaultAgent(ctx, api, *c, roleLog, cancel)
		defer stop()
	}
	if c := cfg.TCE; c != nil {
		roleLog := log.With("role", config.RoleTCE)
		collector, err := tce.New(c.DataDir, roleLog)
		if err != nil {
			return err
		}
		managed = append(managed, managedRole{function: collector.Function(), manage: collector.Manage})
		// The network elements send the trace files over FTP. Close on
		// the way out cuts an upload short; such a file never reaches the
		// TCE, so no file is left half written, and its sender gets no
		// 226 and sends it again.
		files := collector.FTPServer(c.FTPUser, c.FTPPassword, ftp.PortRange{Min: c.FTPPassiveMin, Max: c.FTPPassiveMax})
		l, err := net.Listen("tcp", c.FTPListen)
		if err != nil {
			return fmt.Errorf("tce FTP server: %w", err)
		}
		go func() {
			if err := files.Serve(l); err != nil && !errors.Is(err, net.ErrClosed) {
				roleLog.Error("tce FTP server failed", "error", err.Error())
				cancel()
			}
		}()
		defer files.Close()
		// The HTTP API reads the files and deletes them.
		api := &http.Server{Addr: c.HTTPListen, Handler: collector.Handler()}
		if err := serveHTTP(api, "tce HTTP server", roleLog, cancel); err != nil {
			return err
		}
		defer api.Close()
		roleLog.Info("tce listening", "ftp", c.FTPListen, "http", c.HTTPListen, "data_dir", c.DataDir)
	}
	if c := cfg.Maintenance; c != nil {
		l, err := net.Listen("tcp", c.Listen)
		if err != nil {
			return fmt.Errorf("maintenance listener: %w", err)
		}
		stop, err := startMaintenance(l, cfg, managed, registry, level, log, cancel)
		if err != nil {
			return err
		}
		defer stop()
	}
	log.Info("node started", "roles", cfg.Roles)

	<-ctx.Done()
	log.Info("node stopping")
	shutdown()
	log.Info("node stopped")
	return nil
}

// stopNode stops what the node runs, in the order that keeps intact the
// state that it shares with the other instances of its roles.
//
// First the work that the roles do of their own accord: the sweeps of
// the expiries and the deliveries of the SC. Each part stops at once
// and the node waits for all of them, since none waits for another. A
// sweep claims nothing more and finishes the expiries it has claimed,
// whose NOTIFYs and SARs go out while the stacks and the connections
// are still open; an expiry that falls due from then on is another
// instance's. The SC cuts its attempts short and leaves their
// recipients due at once for an instance in service.
//
// Then the SIP stacks. They end the transactions still running, which
// the roles take for no answer of the peer, so they leave what they
// share as it is (sip.ErrStackClosed). Then Diameter, which the requests
// that came over SIP may still be using. The store closes last, as run
// returns.
func stopNode(work, stacks []func(), stopDiameter func()) {
	var stopping sync.WaitGroup
	for _, stop := range work {
		stopping.Go(stop)
	}
	stopping.Wait()
	for _, stop := range stacks {
		stop()
	}
	stopDiameter()
}

// roleStores is where the roles of the node keep their state. With a
// store section of kind valkey that is the shared store: every role of
// the node takes its own adapter (internal/kvstore/<role>store) on one
// client to that server, so that a node recreated under the same name
// finds what its earlier process left. Without a store section, or with
// kind memory, each role keeps its state in the memory of the process,
// which goes with it.
type roleStores struct {
	// kv is nil when the roles keep their state in the process.
	kv      kvstore.Store
	section config.Store
}

// newRoleStores opens the client of the store section, one for the
// whole node: the roles share it, and it connects when the first
// operation of a role needs a connection. The caller calls the returned
// function when the node stops.
func newRoleStores(s *config.Store) (roleStores, func()) {
	if s == nil || s.Kind != config.StoreValkey {
		return roleStores{}, func() {}
	}
	kv := kvstore.NewValkey(kvstore.ValkeyConfig{Address: s.Address, Timeout: s.Timeout})
	return roleStores{kv: kv, section: *s}, kv.Close
}

// adapter gives the client and the configuration of the adapter of the
// role that logs to log, and false when that role keeps its state in
// the process.
func (r roleStores) adapter(log *slog.Logger) (kvstore.Store, kvjson.Config, bool) {
	if r.kv == nil {
		return nil, kvjson.Config{}, false
	}
	return r.kv, kvjson.Config{Prefix: r.section.Prefix, Timeout: r.section.Timeout, Log: log}, true
}

// locks is the lock per user of role: a lock in the shared store, under
// the prefix of the store section and the name of the role, so that the
// instances of the role exclude each other over one user and the roles
// do not. It is nil when the role keeps its state in the process, which
// gives the role the lock per user of its own process (ims.UserLocks).
func (r roleStores) locks(role config.Role, log *slog.Logger) ims.UserLocker {
	kv, cfg, ok := r.adapter(log)
	if !ok {
		return nil
	}
	return kvlock.New(kv, kvlock.Config{Prefix: cfg.Prefix, Role: string(role), Timeout: cfg.Timeout, Log: log})
}

// hssStore is where the HSS keeps its subscribers: the credentials,
// the user profile and the registration state of each one. The
// subscribers of the configuration outlive the process in the shared
// store, so an instance that starts adds the ones that are not there
// and leaves the stored ones as they are: the provisioning API and Cx
// have changed them since (TS 29.228 6.1.2), and a change of such a
// subscriber in the configuration does not reach the store. A public
// identity of the configuration that another subscriber holds in the
// store keeps the HSS from starting.
//
// Each Add runs under the lock of its subscriber in locks, which the
// HSS takes for every change of a subscriber (hss.Store.Add). Another
// instance that starts at the same moment with the same configuration
// then waits for the lock, and finds the subscriber stored once it has
// it.
func hssStore(ctx context.Context, c hss.Config, stores roleStores, locks ims.UserLocker, log *slog.Logger) (hss.Store, error) {
	kv, cfg, ok := stores.adapter(log)
	if !ok {
		return hss.NewMemoryStore(c.Subscriptions...)
	}
	store := hssstore.New(kv, cfg)
	for _, sub := range c.Subscriptions {
		if err := addConfigured(ctx, store, locks, sub, log); err != nil {
			return nil, fmt.Errorf("hss: cannot store the subscriber %s of the configuration: %w", sub.PrivateIdentity, err)
		}
	}
	return store, nil
}

// addConfigured adds sub, a subscriber of the configuration, or keeps
// the stored subscriber of its private identity. An Add that finds the
// private identity taken waits for the Add of another instance that may
// hold it (hssstore.Store.WaitForAdd): one that stopped halfway leaves
// a provisional record, which holds the identity until it runs out. If
// no subscriber is stored once that Add has gone, the subscriber is
// added once more, and a second refusal is that of a public identity
// that another subscriber holds.
func addConfigured(ctx context.Context, store *hssstore.Store, locks ims.UserLocker, sub hss.Subscription, log *slog.Logger) error {
	var err error
	for range 2 {
		err = addUnderLock(ctx, store, locks, sub)
		if !errors.Is(err, hss.ErrIdentityTaken) {
			return err
		}
		// Outside the lock: the record may last longer than its lease.
		stored, waitErr := store.WaitForAdd(ctx, sub.PrivateIdentity)
		if waitErr != nil {
			return waitErr
		}
		if stored {
			log.Info("subscriber of the configuration already stored; the stored one is kept", "private_identity", sub.PrivateIdentity)
			return nil
		}
	}
	return err
}

// configuredLockWait is how long an instance that starts waits for the
// lock of a subscriber of its configuration. The instance that holds it
// may have stopped, and then the lock stays taken until its lease runs
// out (ims.UserLockLease); the second more covers the pause before the
// last try.
const configuredLockWait = ims.UserLockLease + time.Second

// addUnderLock adds sub to store under the lock of its subscriber.
func addUnderLock(ctx context.Context, store *hssstore.Store, locks ims.UserLocker, sub hss.Subscription) error {
	wait, cancel := context.WithTimeout(ctx, configuredLockWait)
	defer cancel()
	unlock, err := locks.Lock(wait, sub.PrivateIdentity)
	if err != nil {
		return err
	}
	defer unlock()
	return store.Add(ctx, sub)
}

// mmtelStores is what the MMTel AS keeps outside the dialogs of its
// own process: the record of each two-party call, and of each
// conference whose focus it is. mmtel.MemoryStore and mmtelstore.Store
// are each both.
type mmtelStores interface {
	mmtel.Store
	mmtel.ConferenceStore
}

// mmtelStore is where the MMTel AS keeps those records. The AS is a
// UA on both legs of a call (TS 24.229 5.7.5), so an instance recreated
// under the same name needs the record to build the two dialogs again
// and go on with the call.
func mmtelStore(stores roleStores, log *slog.Logger) mmtelStores {
	if kv, cfg, ok := stores.adapter(log); ok {
		return mmtelstore.New(kv, cfg)
	}
	return mmtel.NewMemoryStore()
}

// mrfcStore is where the MRFC keeps which MRFP and which context hold
// the mix of each conference, so that a party who reaches any instance
// joins the same mix (TS 29.333 5.17.2.30).
func mrfcStore(stores roleStores, log *slog.Logger) mrfc.Store {
	if kv, cfg, ok := stores.adapter(log); ok {
		return mrfcstore.New(kv, cfg)
	}
	return mrfc.NewMemoryStore()
}

// ipsmgwStore is where the IP-SM-GW keeps the deliveries it is waiting
// for a report on, the RP-MR counter of each recipient and its
// subscriptions to the reg event of the users (TS 24.341 5.3.3).
// Whichever instance a report or a NOTIFY reaches then finds what
// another one stored.
func ipsmgwStore(stores roleStores, log *slog.Logger) ipsmgw.Store {
	if kv, cfg, ok := stores.adapter(log); ok {
		return ipsmgwstore.New(kv, cfg)
	}
	return ipsmgw.NewMemoryStore()
}

// scStore is where the SC stub keeps the status report that each
// delivery owes its sender, so that the instance which hears the
// outcome sends it (TS 23.040 3.2.6).
func scStore(stores roleStores, log *slog.Logger) sc.Store {
	if kv, cfg, ok := stores.adapter(log); ok {
		return scstore.New(kv, cfg)
	}
	return sc.NewMemoryStore()
}

// smscStore is where the Service Centre of the sc role keeps the short
// messages it holds and how far their delivery has got, so that any
// instance may take a short message and any instance may deliver it (TS
// 23.040 6.1).
func smscStore(stores roleStores, log *slog.Logger) smsc.Store {
	if kv, cfg, ok := stores.adapter(log); ok {
		return smscstore.New(kv, cfg)
	}
	return smsc.NewMemoryStore()
}

// pcscfStore is where the P-CSCF keeps the IP association of each
// registered UE, the dialogs of its calls and its table of security
// associations (TS 24.229 5.2.2.1, 5.2.6.3, TS 33.203 7.1).
func pcscfStore(stores roleStores, log *slog.Logger) pcscf.Store {
	if kv, cfg, ok := stores.adapter(log); ok {
		return pcscfstore.New(kv, cfg)
	}
	return pcscf.NewMemoryStore()
}

// traceStore is where a role keeps its Trace Sessions and the
// recordings of its subscriber trace: in the shared store beside the
// rest of its state, or in a store of the process when the role keeps
// its state there, so that the maintenance API of a node without a
// store section still takes them.
func traceStore(stores roleStores, log *slog.Logger) (kvstore.Store, kvjson.Config) {
	if kv, cfg, ok := stores.adapter(log); ok {
		return kv, cfg
	}
	return kvstore.NewMemoryStore(nil), kvjson.Config{Log: log}
}

// traceRecording is what the recorder of a subscriber trace of role
// takes from the configuration: the account of t, its trace section,
// and the store of its Trace Sessions. A role without the section
// records nothing; a node with a maintenance API says so at start, as
// that API takes Trace Sessions all the same.
func traceRecording(cfg config.Config, role config.Role, t *config.Trace, kv kvstore.Store, kc kvjson.Config, log *slog.Logger) *recorder.Config {
	if t == nil {
		if cfg.Maintenance != nil {
			log.Warn(string(role) + ".trace is not set: the maintenance API takes Trace Sessions, and the role records nothing for them")
		}
		return nil
	}
	// The host name tells the instances of the node apart in the keys of
	// the messages that each of them stores.
	instance, _ := os.Hostname()
	return &recorder.Config{SenderName: cfg.Node, Instance: instance, Store: kv, KV: kc, FTPUser: t.FTPUser, FTPPassword: t.FTPPassword}
}

// scscfStore is where the S-CSCF keeps its registrar state: the
// challenges it is waiting on, the registrations with their user
// profiles, the subscriptions to the reg event of each registration,
// and the original dialog identifiers of the requests it sent to an
// application server (TS 24.229 5.4.1.2.2A, 5.4.2.1.2, 5.4.3.3).
func scscfStore(stores roleStores, log *slog.Logger) scscf.Store {
	if kv, cfg, ok := stores.adapter(log); ok {
		return scscfstore.New(kv, cfg)
	}
	return scscf.NewMemoryStore()
}

// ibcfStore is where the IBCF keeps the records of its calls, so that a
// node that is recreated under the same name finds the calls that its
// earlier process left, and ends them (TS 24.229 5.10.2.4, 5.10.3.4).
func ibcfStore(stores roleStores, log *slog.Logger) ibcf.Store {
	if kv, cfg, ok := stores.adapter(log); ok {
		return ibcfstore.New(kv, cfg)
	}
	return ibcf.NewMemoryStore()
}

// agwStore is where a media relay keeps its contexts: for each pass of
// a call, the ports it reserved and the address and mode of each
// termination. A node recreated under the same name opens those ports
// again, so that the media of the calls through it goes on.
//
// The contexts of a relay are under the name of its node and its role,
// and no other relay reads or writes them. The role is in the name
// because a node may have both media roles: the relay of its agw role
// and the relay of its mrfp role are two relays, each with its own
// ports, and one that opened the contexts of the other would hold ports
// outside its range and give those contexts up.
func agwStore(stores roleStores, node string, role config.Role, log *slog.Logger) (agw.ContextStore, error) {
	kv, cfg, ok := stores.adapter(log)
	if !ok {
		return agw.NewMemoryContextStore(), nil
	}
	return agwstore.New(kv, agwstore.Config{Config: cfg, Relay: node + "-" + string(role)})
}

// startIBCF makes the IBCF and its two UAs: the internal one on Mx,
// towards the home network, and the external one on Ici, towards the
// peers (TS 29.165 3.2). The IBCF is a B2BUA (TS 24.229 5.10.5), so its
// transports belong to the UAs rather than to startSIP. It counts in
// registry, the registry of the node. The caller closes the IBCF when
// the node stops.
func startIBCF(homeDomain string, c config.IBCF, store ibcf.Store, locator ims.Locator, registry *metrics.Registry,
	listen func(config.SIP) (*sip.TransportLayer, error), log *slog.Logger) (*ibcf.IBCF, error) {
	internal := sip.URI{Scheme: "sip", Host: c.SIP.Host, Port: int(c.SIP.Listen.Port())}
	external := sip.URI{Scheme: "sip", Host: c.ExternalSIP.Host, Port: int(c.ExternalSIP.Listen.Port())}
	peers, err := ibcf.NewPeerTable(c.Peers...)
	if err != nil {
		return nil, err
	}
	b, err := ibcf.New(ibcf.Config{
		Internal:         internal,
		External:         external,
		InternalPool:     c.Pool,
		ExternalPool:     c.ExternalPool,
		HomeDomain:       homeDomain,
		HomeNumberFormat: c.HomeNumberFormat,
		ICSCF:            c.ICSCF,
		TrGWCoreAddress:  c.TrGW.CoreAddress,
		TrGWPeerAddress:  c.TrGW.PeerAddress,
		InternalTimers:   c.SIP.Timers(),
		ExternalTimers:   c.ExternalSIP.Timers(),
		Metrics:          registry,
	}, peers, agw.NewClient(c.TrGW.Control), store, locator, log)
	if err != nil {
		return nil, err
	}
	in, err := listen(c.SIP)
	if err != nil {
		return nil, err
	}
	out, err := listen(c.ExternalSIP)
	if err != nil {
		in.Close()
		return nil, err
	}
	if err := b.Listen(in, out); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	var names []string
	for _, p := range c.Peers {
		names = append(names, p.Profile.Name)
	}
	log.Info("IBCF ready", "internal", internal.String(), "external", external.String(), "peers", names, "trgw", c.TrGW.Control)
	return b, nil
}

// roleApplications are the Diameter applications each role speaks.
var roleApplications = map[config.Role][]uint32{
	// The HSS answers the routing info query and the delivery status
	// report of the SMS central functions over S6c, and alerts them over
	// it.
	config.RoleHSS:   {diameter.ApplicationIDCx, diameter.ApplicationIDSh, sgd.ApplicationIDS6c},
	config.RoleICSCF: {diameter.ApplicationIDCx},
	config.RoleSCSCF: {diameter.ApplicationIDCx},
	// The IP-SM-GW registers itself and finds users over Sh, tells the
	// HSS over S6c that a user can take short messages again, and takes
	// the short messages that a Service Centre brings over SGd.
	config.RoleIPSMGW: {diameter.ApplicationIDSh, sgd.ApplicationIDS6c, sgd.ApplicationIDSGd},
	// The Service Centre asks the HSS where a user is and reports a
	// delivery that failed over S6c, and carries the short messages
	// themselves to and from the serving nodes over SGd.
	config.RoleSC: {sgd.ApplicationIDS6c, sgd.ApplicationIDSGd},
	// The MMTel AS reads the settings of the services over Sh.
	config.RoleMMTel: {diameter.ApplicationIDSh},
	// The P-CSCF has Diameter only to reach the PCRF, and the epc role's
	// PCRF serves it (TS 29.214).
	config.RolePCSCF: {diameter.ApplicationIDRx},
	config.RoleEPC:   {diameter.ApplicationIDRx},
	// The DEA relays every application, which a relay advertises with the
	// Relay Application Id alone (RFC 6733 2.4).
	config.RoleDEA: {diameter.ApplicationIDRelay},
}

// diameterApplications are the applications the node advertises in its
// CER and CEA: those of its roles, and no others.
// startMediaNode serves the control API of a media node: the IMS-AGW,
// or the MRFP with its announcements. Both are the same relay. It opens
// the ports of the contexts that an earlier process of this relay left
// in store, so a store that cannot be read keeps the relay from
// starting. It returns the relay, which the caller gives the
// maintenance API of the node so that an operator can take it out of
// service, and the function that stops the control API and the relay
// and leaves its contexts in the store for the next process.
func startMediaNode(c config.AGW, announcements agw.Announcements, store agw.ContextStore, log *slog.Logger, cancel context.CancelFunc) (*agw.Relay, func(), error) {
	relay, err := agw.NewRelay(c.RTPAddress, c.MinPort, c.MaxPort, announcements, store, c.LatchConfirmation, log)
	if err != nil {
		return nil, nil, err
	}
	if g := c.MediaGateway; g != nil {
		stop, err := startMediaGateway(*g, relay, log, cancel)
		if err != nil {
			relay.Close()
			return nil, nil, err
		}
		return relay, func() {
			stop()
			relay.Close()
		}, nil
	}
	control := &http.Server{Addr: c.Control.String(), Handler: agw.Handler(relay)}
	if err := serveHTTP(control, "control API", log, cancel); err != nil {
		relay.Close()
		return nil, nil, err
	}
	log.Info("control API listening", "address", c.Control.String(), "announcements", len(announcements))
	return relay, func() {
		control.Close()
		relay.Close()
	}, nil
}

// serveHTTP opens the listener of server at its Addr and serves server
// on it. The listener opens before serveHTTP returns, so that a node
// whose listener cannot open fails to start and says which one, rather
// than starting and stopping at once. A listener that fails after it
// opened stops the node, as a signal does.
func serveHTTP(server *http.Server, name string, log *slog.Logger, cancel context.CancelFunc) error {
	l, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	go func() {
		if err := server.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error(name+" failed", "error", err.Error())
			cancel()
		}
	}()
	return nil
}

// faultExpiryInterval is how often the agent looks for the faults whose
// time is up, so that a fault ends within a second of its expires_at.
const faultExpiryInterval = time.Second

// startFaultAgent serves the fault API on l and ends each fault when
// its duration is up. The agent is not an IMS node: it breaks the
// others on purpose, so that a learner can watch what a failure does.
// It reaches their containers through the Engine's socket, which gives
// it the power of root on the host, so only deploy/chaos/agent.yaml
// hands that socket over and no IMS node gets it.
//
// The function it returns stops the API. A fault that is still in place
// then stays, as one does when the agent dies, until something removes
// it (deploy/chaos/fault.sh heal).
func startFaultAgent(ctx context.Context, l net.Listener, c config.Fault, log *slog.Logger, cancel context.CancelFunc) func() {
	manager := fault.NewManager(fault.Config{
		Executor: fault.NewDocker(c.DockerSocket, c.ComposeProject, c.ToolsImage, log),
		Logger:   log,
	})
	go manager.Run(ctx, faultExpiryInterval)
	// Close, not Shutdown, on the way out: a request that is waiting for
	// a node to stop would hold the agent back.
	api := &http.Server{Handler: manager.Handler()}
	go func() {
		if err := api.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("fault API failed", "error", err.Error())
			cancel()
		}
	}()
	log.Info("fault API listening", "address", l.Addr().String(), "project", c.ComposeProject, "tools_image", c.ToolsImage)
	return func() { api.Close() }
}

// oamHandler serves what the oam role serves on its listener: the OAM
// API, the 3GPP management services when the configuration names a
// SubNetwork, and the OAM screen. The screen calls the API at
// /oam/v1/..., so it is served beside it, from the same origin.
func oamHandler(server *oam.Server) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(oam.PathPrefix, server.Handler())
	if prefix := server.MnSPathPrefix(); prefix != "" {
		mux.Handle(prefix, server.MnSHandler())
	}
	mux.Handle("/", oam.UIHandler())
	return mux
}

// newOAM makes the OAM server of the oam role. node, the node name of
// the configuration file, names the OAM as the system through which its
// operators acknowledge alarms. The inventory becomes the endpoints it
// operates, and the data directory the two stores it keeps itself: the
// history of the configuration changes it made, in one file, and the
// backups, each an archive and its manifest. Without a directory it
// keeps neither, and refuses those operations with 503.
//
// The subscriptions of the OSSs to the alarm notifications, and the
// watch of each node, which instance sends its alarm notifications and
// how far it has sent them, are in the shared store when the node has
// one, so that several OAM instances share the subscriptions and the
// nodes, and otherwise in files of the data directory, for one
// instance. Without either, the OAM takes no subscription and sends no
// notification.
func newOAM(node string, c config.OAM, stores roleStores, registry *metrics.Registry, log *slog.Logger) (*oam.Server, error) {
	cfg := oam.Config{Name: node, HSSProvisioning: c.HSSProvisioning, SubNetwork: c.SubNetwork, MnSRoot: c.MnSRoot,
		MaxNtfSubscriptions: c.MaxNtfSubscriptions, TCE: c.TCE, Metrics: registry, Log: log}
	for _, n := range c.Nodes {
		cfg.Nodes = append(cfg.Nodes, oam.Endpoint{Name: n.Name, Roles: n.Roles, URL: n.Maintenance})
	}
	if c.PLMN != nil {
		cfg.PLMN = oam.PLMN{MCC: c.PLMN.MCC, MNC: c.PLMN.MNC}
	}
	// The trace jobs are where the subscriptions of the OSSs are: in the
	// shared store, which several instances share, or in the directory
	// of one instance.
	if c.PLMN != nil || c.TCE != "" {
		if kv, kvCfg, ok := stores.adapter(log); ok {
			cfg.TraceJobs = oamstore.New(kv, kvCfg)
		} else if c.DataDir != "" {
			jobs, err := oam.NewFileTraceJobStore(c.DataDir)
			if err != nil {
				return nil, fmt.Errorf("oam: the trace jobs: %w", err)
			}
			cfg.TraceJobs = jobs
		}
	}
	if c.DataDir != "" {
		history, err := oam.NewFileChangeStore(filepath.Join(c.DataDir, "config-history.jsonl"))
		if err != nil {
			return nil, fmt.Errorf("oam: the configuration history: %w", err)
		}
		backups, err := oam.NewFileBackupStore(filepath.Join(c.DataDir, "backups"))
		if err != nil {
			return nil, fmt.Errorf("oam: the backups: %w", err)
		}
		cfg.History, cfg.Backups = history, backups
	}
	if c.SubNetwork != "" {
		if kv, kvCfg, ok := stores.adapter(log); ok {
			store := oamstore.New(kv, kvCfg)
			cfg.NtfSubscriptions, cfg.AlarmWatches = store, store
		} else if c.DataDir != "" {
			subs, err := oam.NewFileNtfSubscriptionStore(filepath.Join(c.DataDir, "ntf-subscriptions.json"))
			if err != nil {
				return nil, fmt.Errorf("oam: the subscriptions to the alarm notifications: %w", err)
			}
			watches, err := oam.NewFileAlarmWatchStore(filepath.Join(c.DataDir, "alarm-watch"), log)
			if err != nil {
				return nil, fmt.Errorf("oam: the watches of the nodes: %w", err)
			}
			cfg.NtfSubscriptions, cfg.AlarmWatches = subs, watches
		}
	}
	return oam.New(cfg)
}

// managedRole is a role that the maintenance API of the node serves:
// what the role tells the API, and how it learns the administrative
// state that the API keeps for it.
type managedRole struct {
	function maintenance.Function
	manage   func(*maintenance.ManagedFunction)
	// settings are the parts of the node's configuration that this role
	// changes while the node runs (maintenance.NewSetting). The rest of
	// its configuration changes only with the file and a restart.
	settings []maintenance.Setting
	// diameterPeers are the Diameter peers that the role sends its
	// requests to: the instances of the HSS, and for the SC the DEAs as
	// well. The role raises an alarm
	// while it cannot reach one of them (raiseDiameterPeerAlarms).
	diameterPeers []*diameter.Peer
}

// startMaintenance serves the maintenance listener of the node on l: the
// metrics of its roles at /metrics, in the text format that Prometheus
// scrapes, and, when roles has any, the maintenance API of those roles
// under maintenance.PathPrefix, whose alarm list holds the alarms that
// the roles raise about their Diameter peers. The function it returns
// stops the listener.
func startMaintenance(l net.Listener, cfg config.Config, roles []managedRole, registry *metrics.Registry,
	level *slog.LevelVar, log *slog.Logger, cancel context.CancelFunc) (func(), error) {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics.NewHandler(registry))
	if len(roles) > 0 {
		var functions []maintenance.Function
		var settings []maintenance.Setting
		for _, r := range roles {
			functions = append(functions, r.function)
			settings = append(settings, r.settings...)
		}
		// The host name tells apart the processes that run the same
		// configuration file.
		instance, _ := os.Hostname()
		api, err := maintenance.New(maintenance.Config{
			Node:          cfg.Node,
			Instance:      instance,
			Build:         maintenance.ReadBuild(),
			LogLevel:      level,
			Functions:     functions,
			Configuration: func() any { return newConfigurationView(cfg) },
			Settings:      settings,
			Log:           log,
		})
		if err != nil {
			l.Close()
			return nil, err
		}
		for _, r := range roles {
			r.manage(api.ManagedFunction(r.function.Role))
			raiseDiameterPeerAlarms(api, r.function.Role, r.diameterPeers, log)
		}
		mux.Handle(maintenance.PathPrefix, api.Handler())
	}
	server := &http.Server{Handler: mux}
	go func() {
		if err := server.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("maintenance listener failed", "error", err.Error())
			cancel()
		}
	}()
	log.Info("maintenance listener listening", "address", l.Addr().String(), "maintenance_api", len(roles) > 0)
	return func() { server.Close() }, nil
}

// configurationView is the configuration of the node as its maintenance
// API shows it, under the names of the configuration file: the node's
// name, roles, home domain and maintenance listener, and the section of
// each role that the API serves. None of them holds a secret.
type configurationView struct {
	Node        string        `json:"node"`
	Roles       []config.Role `json:"roles"`
	HomeDomain  string        `json:"home_domain"`
	Maintenance struct {
		Listen string `json:"listen"`
	} `json:"maintenance"`
	HSS    *hssView    `json:"hss,omitempty"`
	PCSCF  *pcscfView  `json:"pcscf,omitempty"`
	ICSCF  *icscfView  `json:"icscf,omitempty"`
	SCSCF  *scscfView  `json:"scscf,omitempty"`
	MMTel  *mmtelView  `json:"mmtel,omitempty"`
	MRFC   *mrfcView   `json:"mrfc,omitempty"`
	IPSMGW *ipsmgwView `json:"ipsmgw,omitempty"`
	SC     *scView     `json:"sc,omitempty"`
	AGW    *agwView    `json:"agw,omitempty"`
	MRFP   *agwView    `json:"mrfp,omitempty"`
	TCE    *tceView    `json:"tce,omitempty"`
}

// tceView is the TCE of the configuration view: where it takes the
// trace files over FTP and with which account, where its API listens,
// and where it keeps the files. The password is a secret, so the API
// shows only whether it is set.
type tceView struct {
	FTPListen       string             `json:"ftp_listen"`
	FTPPassivePorts tcePortsView       `json:"ftp_passive_ports"`
	FTPUser         string             `json:"ftp_user"`
	FTPPassword     maintenance.Secret `json:"ftp_password"`
	HTTPListen      string             `json:"http_listen"`
	DataDir         string             `json:"data_dir"`
}

// tcePortsView is the range of the passive data ports of the TCE.
type tcePortsView struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// hssView is the HSS of the configuration view: where its provisioning
// API listens, and the service profiles of the network by name, each
// with the features its criteria turn on. An operator reads the
// features to see which profile to give a subscription.
//
// It holds no subscriber. The credentials of one are secrets, and the
// subscribers are provisioning data that the provisioning API changes
// one at a time, not configuration. Nor does it hold the settings that
// the maintenance API changes while the HSS runs, the admission policy
// and the two profile names: those are in the changeable settings of
// the same answer, with the value in force, and this section is what
// the file alone decides.
type hssView struct {
	ProvisioningListen string                        `json:"provisioning_listen,omitempty"`
	ServiceProfiles    map[string]serviceProfileView `json:"service_profiles"`
}

// serviceProfileView is one service profile as the API shows it: its
// features, and not its criteria. The criteria are long, and what an
// operator decides is which profile a subscription gets, not what a
// profile holds (hss.ServiceProfile).
type serviceProfileView struct {
	Features []string `json:"features"`
}

type pcscfView struct {
	SIP              sipView   `json:"sip"`
	VisitedNetworkID string    `json:"visited_network_id"`
	MediaRelays      []string  `json:"media_relays,omitempty"`
	H248             *h248View `json:"h248,omitempty"`
	// RelayFailureRetryAfter is in seconds; zero adds no Retry-After.
	RelayFailureRetryAfter int             `json:"relay_failure_retry_after,omitempty"`
	HostAccess             *hostAccessView `json:"host_access,omitempty"`
	SecAgree               *secAgreeView   `json:"sec_agree,omitempty"`
	Trace                  *traceView      `json:"trace,omitempty"`
}

// traceView is the trace section of a role: the account of the TCE.
// The password is a secret, so the API shows only whether it is set.
type traceView struct {
	FTPUser     string             `json:"ftp_user"`
	FTPPassword maintenance.Secret `json:"ftp_password"`
}

type h248View struct {
	Listen string `json:"listen"`
}

type hostAccessView struct {
	Gateway string `json:"gateway"`
	Address string `json:"address"`
}

type secAgreeView struct {
	ProtectedServerPort int      `json:"protected_server_port"`
	ESP                 *espView `json:"esp,omitempty"`
}

type espView struct {
	ProtectedClientPort int    `json:"protected_client_port"`
	Confidentiality     bool   `json:"confidentiality,omitempty"`
	WiresharkSAFile     string `json:"wireshark_sa_file,omitempty"`
}

type icscfView struct {
	SIP           sipView      `json:"sip"`
	SCSCFs        []scscfEntry `json:"scscfs,omitempty"`
	PSISubdomains []string     `json:"psi_subdomains,omitempty"`
}

// scscfEntry is one S-CSCF that the I-CSCF may choose, with the
// capabilities it offers (TS 29.228 6.7).
type scscfEntry struct {
	Name         string   `json:"name"`
	Capabilities []uint32 `json:"capabilities,omitempty"`
}

type scscfView struct {
	SIP        sipView    `json:"sip"`
	MinExpires int        `json:"min_expires"`
	MaxExpires int        `json:"max_expires"`
	IBCF       string     `json:"ibcf,omitempty"`
	Trace      *traceView `json:"trace,omitempty"`
}

type mmtelView struct {
	SIP             sipView  `json:"sip"`
	HomeCountryCode string   `json:"home_country_code,omitempty"`
	XCAP            xcapView `json:"xcap"`
	MRFC            string   `json:"mrfc,omitempty"`
	Announcement    string   `json:"announcement,omitempty"`
	// ConferenceDomain is the subdomain whose public service identities
	// are the conferences of this instance (TS 23.003 13.5).
	ConferenceDomain string `json:"conference_domain,omitempty"`
}

// ipsmgwView is the IP-SM-GW with the SC stub beside it. None of its
// settings is a secret.
type ipsmgwView struct {
	SIP sipView `json:"sip"`
	// Number is the E.164 number that the IP-SM-GW registers in the HSS
	// for each user it serves, and ServiceCentre the address of the SC.
	Number        string `json:"number"`
	ServiceCentre string `json:"service_centre"`
}

// scView is the Service Centre of the sc role: its own number and how
// long it waits before it tries a delivery that failed again. Neither
// is a secret.
type scView struct {
	Address string `json:"address"`
	// RetryDelays are written out as "30s" and the like, the form the
	// configuration file uses.
	RetryDelays []string `json:"retry_delays,omitempty"`
}

type mrfcView struct {
	SIP sipView `json:"sip"`
	// Notify is where the MRFPs report the end of an announcement, and
	// MRFPs the control APIs of the MRFPs this instance may use.
	Notify string   `json:"notify"`
	MRFPs  []string `json:"mrfp,omitempty"`
}

// agwView is a media relay of the configuration view: where the
// controller reaches it, the address its terminations have, the range of
// RTP ports it hands out, and, for the mrfp role, the names of the
// announcements it can play. The same type serves both media roles,
// which the one relay carries out.
type agwView struct {
	// Control is where the HTTP control API listens, and H248 is set
	// instead when the relay takes its commands over H.248.
	Control       string            `json:"control,omitempty"`
	H248          *mediaGatewayView `json:"h248,omitempty"`
	RTPAddress    string            `json:"rtp_address"`
	RTPPorts      rtpPortsView      `json:"rtp_ports"`
	Announcements []string          `json:"announcements,omitempty"`
}

type mediaGatewayView struct {
	Listen     string `json:"listen"`
	Host       string `json:"host"`
	Controller string `json:"controller"`
}

type rtpPortsView struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// xcapView is the XCAP server of Ut. The key that signs its nonces is a
// secret, so the API shows only whether it is set.
type xcapView struct {
	Listen   string             `json:"listen"`
	RootPath string             `json:"root_path,omitempty"`
	NonceKey maintenance.Secret `json:"nonce_key"`
}

type sipView struct {
	Listen             string `json:"listen"`
	Host               string `json:"host"`
	TransactionTimeout string `json:"transaction_timeout,omitempty"`
}

func newConfigurationView(cfg config.Config) configurationView {
	v := configurationView{Node: cfg.Node, Roles: cfg.Roles, HomeDomain: cfg.HomeDomain}
	if m := cfg.Maintenance; m != nil {
		v.Maintenance.Listen = m.Listen
	}
	if c := cfg.HSS; c != nil {
		v.HSS = &hssView{ProvisioningListen: c.ProvisioningListen, ServiceProfiles: map[string]serviceProfileView{}}
		for name, p := range c.ServiceProfiles {
			// A profile whose criteria name no feature answers with an
			// empty list rather than null, so that every profile of the
			// answer reads the same way.
			features := p.Features
			if features == nil {
				features = []string{}
			}
			v.HSS.ServiceProfiles[name] = serviceProfileView{Features: features}
		}
	}
	if c := cfg.PCSCF; c != nil {
		v.PCSCF = &pcscfView{SIP: newSIPView(c.SIP), VisitedNetworkID: c.VisitedNetworkID, MediaRelays: c.MediaRelays,
			RelayFailureRetryAfter: c.RelayFailureRetryAfter}
		if m := c.MediaController; m != nil {
			v.PCSCF.H248 = &h248View{Listen: m.Listen.String()}
		}
		if h := c.HostAccess; h != nil {
			v.PCSCF.HostAccess = &hostAccessView{Gateway: h.Gateway.String(), Address: h.Address.String()}
		}
		if c.ProtectedServerPort != 0 {
			v.PCSCF.SecAgree = &secAgreeView{ProtectedServerPort: int(c.ProtectedServerPort)}
			if c.ProtectedClientPort != 0 {
				v.PCSCF.SecAgree.ESP = &espView{ProtectedClientPort: int(c.ProtectedClientPort),
					Confidentiality: c.Confidentiality, WiresharkSAFile: c.WiresharkSAFile}
			}
		}
		if t := c.Trace; t != nil {
			v.PCSCF.Trace = &traceView{FTPUser: t.FTPUser, FTPPassword: maintenance.Redacted(t.FTPPassword)}
		}
	}
	if c := cfg.ICSCF; c != nil {
		v.ICSCF = &icscfView{SIP: newSIPView(c.SIP), PSISubdomains: c.PSISubdomains}
		for _, e := range c.SCSCFs {
			v.ICSCF.SCSCFs = append(v.ICSCF.SCSCFs, scscfEntry{Name: e.Name, Capabilities: e.Capabilities})
		}
	}
	if c := cfg.SCSCF; c != nil {
		v.SCSCF = &scscfView{
			SIP:        newSIPView(c.SIP),
			MinExpires: int(c.MinExpires / time.Second),
			MaxExpires: int(c.MaxExpires / time.Second),
		}
		if c.IBCF.Host != "" {
			v.SCSCF.IBCF = c.IBCF.String()
		}
		if t := c.Trace; t != nil {
			v.SCSCF.Trace = &traceView{FTPUser: t.FTPUser, FTPPassword: maintenance.Redacted(t.FTPPassword)}
		}
	}
	if c := cfg.MMTel; c != nil {
		v.MMTel = &mmtelView{
			SIP:             newSIPView(c.SIP),
			HomeCountryCode: c.HomeCountryCode,
			XCAP: xcapView{Listen: c.XCAP.Listen.String(), RootPath: c.XCAP.RootPath,
				NonceKey: maintenance.Redacted(string(c.XCAP.NonceKey))},
			MRFC:             c.MRFC,
			Announcement:     c.Announcement,
			ConferenceDomain: c.ConferenceDomain,
		}
	}
	if c := cfg.MRFC; c != nil {
		v.MRFC = &mrfcView{SIP: newSIPView(c.SIP), Notify: c.Notify.String(), MRFPs: c.MRFPs}
	}
	if c := cfg.IPSMGW; c != nil {
		v.IPSMGW = &ipsmgwView{SIP: newSIPView(c.SIP), Number: c.Number, ServiceCentre: c.ServiceCentre.String()}
	}
	if c := cfg.SC; c != nil {
		v.SC = &scView{Address: c.Address}
		for _, d := range c.RetryDelays {
			v.SC.RetryDelays = append(v.SC.RetryDelays, d.String())
		}
	}
	if c := cfg.AGW; c != nil {
		v.AGW = newAGWView(*c)
	}
	if c := cfg.MRFP; c != nil {
		v.MRFP = newAGWView(c.AGW)
		for name := range c.Announcements {
			v.MRFP.Announcements = append(v.MRFP.Announcements, name)
		}
		slices.Sort(v.MRFP.Announcements)
	}
	if c := cfg.TCE; c != nil {
		v.TCE = &tceView{
			FTPListen:       c.FTPListen,
			FTPPassivePorts: tcePortsView{Min: int(c.FTPPassiveMin), Max: int(c.FTPPassiveMax)},
			FTPUser:         c.FTPUser, FTPPassword: maintenance.Redacted(c.FTPPassword),
			HTTPListen: c.HTTPListen, DataDir: c.DataDir,
		}
	}
	return v
}

// newAGWView is the media relay of c as the maintenance API shows it.
// The paths of the announcement files are left out: what an MRFC asks
// for is the name of an announcement, which is what an operator reads
// here (RFC 4240 3.3).
func newAGWView(c config.AGW) *agwView {
	v := &agwView{
		RTPAddress: c.RTPAddress.String(),
		RTPPorts:   rtpPortsView{Min: int(c.MinPort), Max: int(c.MaxPort)},
	}
	if g := c.MediaGateway; g != nil {
		v.H248 = &mediaGatewayView{Listen: g.Listen.String(), Host: g.Host, Controller: g.Controller}
	} else {
		v.Control = c.Control.String()
	}
	return v
}

func newSIPView(c config.SIP) sipView {
	v := sipView{Listen: c.Listen.String(), Host: c.Host}
	if c.TransactionTimeout != 0 {
		v.TransactionTimeout = c.TransactionTimeout.String()
	}
	return v
}

// iqRelay is the name by which a dialog of the P-CSCF remembers the
// media relay that holds its context (pcscf.RelayContext) when the
// P-CSCF controls media over H.248. One controller stands for every
// media gateway that has registered with it, and the ID of a context
// names the gateway that holds it, so what the dialog has to remember
// is the reference point and not a gateway.
const iqRelay = "iq"

// startMediaController serves the controller side of Iq, the IMS-ALG of
// the P-CSCF (TS 29.334 5.17.2): the media gateways register with it,
// and the P-CSCF sends them the commands of a call through it in place
// of the HTTP client of a media node. The controller names itself by
// host, which is the name DNS resolves to this node, so that a gateway
// provisioned with that name reaches it.
//
// It passes no TerminationHeartbeat, so every context counts as in use:
// mediactl.ControllerConfig says what that leaves out, in the comment
// on that field. The function it returns stops the controller. The
// contexts stay in the gateways, which register again as soon as a
// controller answers at the same name.
//
// SIMPLIFIED: a node that stops sends no ServiceChange to say that it
// is going out of service. A controller and a gateway of a real network
// tell each other, so that the other side knows at once rather than
// after its timers run out; here the socket closes and the other side
// finds out from the keep-alive or the inactivity timer.
func startMediaController(c config.MediaController, host string, log *slog.Logger, cancel context.CancelFunc) (*mediactl.Controller, func(), error) {
	conn, err := net.ListenPacket("udp", c.Listen.String())
	if err != nil {
		return nil, nil, err
	}
	controller, err := mediactl.NewController(conn, mediactl.ControllerConfig{
		Endpoint: h248.EndpointConfig{MId: h248.MId{DomainName: host}, Logger: log},
	})
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	go func() {
		if err := controller.Serve(); err != nil {
			log.Error("H.248 controller failed", "error", err.Error())
			cancel()
		}
	}()
	log.Info("H.248 controller listening", "address", c.Listen.String(), "name", host)
	return controller, func() { controller.Close() }, nil
}

// startMediaGateway serves the media gateway side of Iq, the IMS-AGW
// (TS 29.334 5.17.3.5): it registers with the controller that c names,
// and carries out the commands it receives by calling relay, in place
// of the control API, which such a node does not serve. The relay is in
// this process, so the gateway reaches it through agw.Direct and
// nothing of the commands goes over HTTP.
//
// The controller's name is resolved again before each registration, to
// the one address that net.ResolveUDPAddr returns, so a gateway follows
// a controller whose address has changed. The function it returns stops
// the gateway, which sends no ServiceChange for it (see
// startMediaController); the caller closes the relay after it.
func startMediaGateway(c config.MediaGateway, relay *agw.Relay, log *slog.Logger, cancel context.CancelFunc) (func(), error) {
	conn, err := net.ListenPacket("udp", c.Listen.String())
	if err != nil {
		return nil, err
	}
	gateway, err := mediactl.NewGateway(conn, mediactl.GatewayConfig{
		Endpoint:         h248.EndpointConfig{MId: h248.MId{DomainName: c.Host}, Logger: log},
		LocateController: func() (net.Addr, error) { return net.ResolveUDPAddr("udp", c.Controller) },
		Relay:            agw.NewDirect(relay),
	})
	if err != nil {
		conn.Close()
		return nil, err
	}
	go func() {
		if err := gateway.Serve(); err != nil {
			log.Error("H.248 gateway failed", "error", err.Error())
			cancel()
		}
	}()
	log.Info("H.248 gateway started", "address", c.Listen.String(), "name", c.Host, "controller", c.Controller)
	return func() { gateway.Close() }, nil
}

func diameterApplications(cfg config.Config) []uint32 {
	var apps []uint32
	for _, r := range cfg.Roles {
		for _, id := range roleApplications[r] {
			if !slices.Contains(apps, id) {
				apps = append(apps, id)
			}
		}
	}
	return apps
}

// diameterNodeName labels the HEP copies of the Diameter node. Every
// Diameter role of the node shares that one node, so a node with more
// than one is labeled with all of them, such as "icscf+scscf".
func diameterNodeName(cfg config.Config) string {
	var roles []string
	for _, r := range cfg.Roles {
		if len(roleApplications[r]) > 0 {
			roles = append(roles, string(r))
		}
	}
	return strings.Join(roles, "+")
}

// labMessages bounds the messages the Lab keeps. Each
// message counts once per node that sent or received it.
const labMessages = 10000

// hssPeers are the Cx and Sh peers of the I-CSCF, the S-CSCF, the
// IP-SM-GW and the MMTel AS: the instances of the HSS, in the order of
// the configuration. Every instance holds every subscriber, so a
// request that one of them does not answer goes to the next (TS 29.228
// 6.4).
//
// role is the role that sends through the group, which counts the
// requests and the answers under it in the registry of the node. Each
// role of the node has its own group, and they count in one pair of
// counters.
func hssPeers(cfg config.Config, peers []*diameter.Peer, registry *metrics.Registry, role config.Role) (*diameter.PeerGroup, error) {
	return diameter.NewPeerGroup(registry, string(role), peersOfKind(cfg, peers, config.PeerHSS)...)
}

// pcrfPeers is the Rx peer of the P-CSCF as a group of one, in which
// the P-CSCF counts the requests and the answers of its policy control,
// or nil when the configuration names no PCRF, which leaves the P-CSCF
// without policy control. The group holds the first PCRF of the
// configuration and no other: the P-CSCF sends to the one PCRF that
// serves its network (internal/rx), so there is no second one to send
// to when that one does not answer.
func pcrfPeers(cfg config.Config, peers []*diameter.Peer, registry *metrics.Registry) (*diameter.PeerGroup, error) {
	if !cfg.HasRole(config.RolePCSCF) {
		return nil, nil
	}
	pcrfs := peersOfKind(cfg, peers, config.PeerPCRF)
	if len(pcrfs) == 0 {
		return nil, nil
	}
	return diameter.NewPeerGroup(registry, string(config.RolePCSCF), pcrfs[0])
}

// peersOfKind are the connections to the peers that the diameter
// section calls kind, in its order. peers holds one connection per
// entry of that section, so the entry and the connection share an
// index.
func peersOfKind(cfg config.Config, peers []*diameter.Peer, kind config.PeerKind) []*diameter.Peer {
	if cfg.Diameter == nil {
		return nil
	}
	var found []*diameter.Peer
	for i, p := range cfg.Diameter.Peers {
		if p.Kind == kind && i < len(peers) {
			found = append(found, peers[i])
		}
	}
	return found
}

// diameterHandler gives each request that reaches the node to the role
// of its application: Cx and Sh as cxHandler does, Rx to the PCRF of the
// epc role, except the two requests that a PCRF sends, RAR and ASR (TS
// 29.214 4.4.6), which are for the P-CSCF's Rx client, and SGd and S6c
// to the role that each command belongs to.
//
// Of SGd, the short message of a UE (OFR) is for the Service Centre and
// the one for a UE (TFR) for the IP-SM-GW, which are the two ends of
// that reference point (TS 29.338 6.2). Of S6c, the alert (ALR) is for
// the Service Centre, which it tells that a user is reachable again, and
// every other command is one that a Service Centre (5.2) or the
// IP-SM-GW sends the HSS. The routing info query (SRR) that reaches a
// node with the IP-SM-GW and without the HSS is one that the HSS
// forwarded to the IP-SM-GW (TS 29.338 5.3.1.1.3), and is for the
// IP-SM-GW. On a node with both, the HSS of the node takes every query,
// a forwarded one too, and hands the IP-SM-GW of the node what it
// forwards to it (withOwnIPSMGW). epcRole is nil on a node without the epc role, ipsmgwRole and
// scRole are empty on a node without the ipsmgw and the sc role, and
// policyControl is empty on a node whose P-CSCF has no PCRF.
func diameterHandler(node *diameter.Node, hssRole *hss.HSS, scscfRole *atomic.Pointer[scscf.SCSCF], epcRole *epc.EPC,
	ipsmgwRole *atomic.Pointer[ipsmgw.IPSMGW], scRole *atomic.Pointer[smsc.SMSC],
	policyControl *atomic.Pointer[rx.Client], log *slog.Logger) diameter.Handler {
	cx := cxHandler(node, hssRole, scscfRole)
	// forServiceCentre answers request with the SC of this node, or says
	// that the node does not serve the command when it has no sc role.
	forServiceCentre := func(request *diam.Message) *diam.Message {
		if centre := scRole.Load(); centre != nil {
			return serviceCentreHandler(node, centre, request, log.With("role", config.RoleSC))
		}
		return diameter.CommandUnsupportedAnswer(node.Identity(), request)
	}
	return func(request *diam.Message) *diam.Message {
		if request.Header.ApplicationID == sgd.ApplicationIDSGd {
			if request.Header.CommandCode == sgd.CommandMOForwardShortMessage {
				return forServiceCentre(request)
			}
			if g := ipsmgwRole.Load(); g != nil {
				return g.Handle(request)
			}
			return diameter.CommandUnsupportedAnswer(node.Identity(), request)
		}
		if request.Header.ApplicationID == sgd.ApplicationIDS6c && request.Header.CommandCode == sgd.CommandAlertServiceCentre {
			return forServiceCentre(request)
		}
		if request.Header.ApplicationID == sgd.ApplicationIDS6c && request.Header.CommandCode == sgd.CommandSendRoutingInfoForSM && hssRole == nil {
			if g := ipsmgwRole.Load(); g != nil {
				return g.Handle(request)
			}
		}
		if request.Header.ApplicationID != diameter.ApplicationIDRx {
			return cx(request)
		}
		fromPCRF := request.Header.CommandCode == rx.CommandReAuth || request.Header.CommandCode == rx.CommandAbortSession
		if client := policyControl.Load(); client != nil && fromPCRF {
			return client.Handle(request)
		}
		if epcRole != nil {
			return epcRole.HandleRx(request)
		}
		return diameter.CommandUnsupportedAnswer(node.Identity(), request)
	}
}

// withOwnIPSMGW are the peers of the HSS of a node, through which the HSS
// forwards a routing info query to the IP-SM-GW registered for the user
// (TS 29.338 5.3.1.1.3). An IP-SM-GW of the same node has the node's
// Diameter identity and no connection to it, so the HSS hands it the
// query in the process; the IP-SM-GW answers it as a query that came on
// no connection. A node without the ipsmgw role has no such IP-SM-GW,
// and the query goes out as to any other host.
type withOwnIPSMGW struct {
	hss.Peers
	self   string
	ipsmgw *atomic.Pointer[ipsmgw.IPSMGW]
}

func (p withOwnIPSMGW) Forward(ctx context.Context, host string, request *diam.Message) (*diam.Message, error) {
	if g := p.ipsmgw.Load(); g != nil && strings.EqualFold(host, p.self) {
		return g.Handle(request), nil
	}
	return p.Peers.Forward(ctx, host, request)
}

// diameterIdentity is how the node names itself on Diameter, and the
// zero identity on a node without a Diameter section, which answers no
// Diameter request to put it in.
func diameterIdentity(node *diameter.Node) diameter.Identity {
	if node == nil {
		return diameter.Identity{}
	}
	return node.Identity()
}

// cxHandler answers the Cx and Sh requests that reach the node. The HSS
// sends the S-CSCF the RTR (TS 29.228 6.1.3) and the PPR (6.2.2); every
// other request is for the HSS. A node with both roles gets both. The S-CSCF is made
// after its Cx peer, and the handler has to be set before that peer, so
// the handler finds the S-CSCF in scscfRole once it exists. hssRole is
// nil on a node without the hss role.
func cxHandler(node *diameter.Node, hssRole *hss.HSS, scscfRole *atomic.Pointer[scscf.SCSCF]) diameter.Handler {
	return func(request *diam.Message) *diam.Message {
		if s := scscfRole.Load(); s != nil && fromHSS(request) {
			return s.Handle(request)
		}
		if hssRole != nil {
			return hssRole.Handle(request)
		}
		return diameter.CommandUnsupportedAnswer(node.Identity(), request)
	}
}

// fromHSS reports whether request is one that the HSS sends an S-CSCF.
func fromHSS(request *diam.Message) bool {
	switch request.Header.CommandCode {
	case cx.CommandRegistrationTermination, cx.CommandPushProfile:
		return request.Header.ApplicationID == diameter.ApplicationIDCx
	}
	return false
}
