# Metrics with Prometheus and Grafana

[日本語](README.ja.md)

This directory adds [Prometheus](https://github.com/prometheus/prometheus) and [Grafana](https://github.com/grafana/grafana) to the Docker Compose project, so that the counts of the IMS nodes can be seen over time with widely used tools. Of the IMS nodes, the P-CSCF, the I-CSCF, the S-CSCF, the HSS, the MMTel AS, the IP-SM-GW, the Service Centre of SMS and the OAM serve their metrics (see [Limits](#limits)). The nodes of the MRFC, the media relay and the MRFP show as up with no metric of their own: they serve the same listener for their maintenance API, through which an operator takes those roles out of service. The EPC and the Lab have no such listener, so the dashboard shows them as down. The metric names follow the measurements of TS 32.409, and `internal/metrics` writes them.

| Path | What it is |
| --- | --- |
| `compose.observability.yaml` | The two services, as a file to add to the root `compose.yaml` |
| `prometheus/prometheus.yml` | What Prometheus scrapes, and how often. The `ims` job in it is generated |
| `prometheus.go`, `genprometheus/` | The generator of the `ims` job, from the services of the root `compose.yaml` |
| `grafana/provisioning/` | The Prometheus data source and the dashboard folder, loaded when Grafana starts |
| `grafana/dashboards/ims-overview.json` | One dashboard: node up, registrations, sessions with their success ratio, Diameter results |
| `observability_test.go` | Checks that `prometheus.yml` is up to date with `compose.yaml` and that the dashboard uses the provisioned data source |

## Start and stop

Run from the root of the repository. The second `-f` adds the two services to the IMS; `compose.yaml` itself is not changed.

```sh
docker compose -f compose.yaml -f deploy/observability/compose.observability.yaml up -d
```

- Prometheus: <http://localhost:9090>. The page <http://localhost:9090/targets> lists every node with the result of its last scrape.
- Grafana: <http://localhost:3000>. The home page is the dashboard **IMS overview**. You can look without signing in; to change things, sign in as `admin` with the password `admin` and choose a new one.

Both ports are published on `127.0.0.1` only, because neither tool asks for a password here.

Register a UE to see a count:

```sh
docker compose run --rm ue register -deregister-after 5s
```

Prometheus scrapes every 15 seconds. Within that time the registration shows in these panels:

| Panel | What it shows |
| --- | --- |
| **REGISTER attempts and successes** | The registration and the deregistration that the P-CSCF and the S-CSCF counted, each under its own `role`. |
| **Initial registration success ratio** | The share of the initial registrations that succeeded. |
| **Initial registration set-up time** | How long the initial registration took at the P-CSCF. |
| **Diameter answers by result** | The same registration over Cx. The I-CSCF asks the HSS where the user may register (UAR). The S-CSCF asks for the authentication vector (MAR) and tells the HSS that it serves the user (SAR). Each shows under its own `role` and with the result the HSS answered. |
| **Diameter peers** | The connections that each node opens towards the peers of its configuration, 1 while the connection takes requests. The value is read from the state of each connection at the scrape, so a node whose HSS is out of service drops to 0 and comes back by itself. |
| **Registered identities** | The same registration from the HSS. The SIP URI and the tel URI of the subscriber enter the registered state together and leave it at the deregistration. |
| **Provisioned subscriptions and identities** | What the HSS holds, whether anyone is registered or not. |

A call, as in [Follow a voice call through the IMS](../../docs/guide/en/call.md), shows in the first three panels below. The P-CSCF and the S-CSCF count the call on both its legs, the caller's and the callee's. The I-CSCF counts it once, as the terminating session establishment that enters the home network.

| Panel | What it shows |
| --- | --- |
| **Session attempts and answers** | The initial INVITEs and their 200 (OK), per second. |
| **Answered sessions** | The sessions answered and not yet released, sampled at each scrape. |
| **Session establishment success ratio** | The successes divided by the attempts. A session counts as successful on the first response that says so: the 180 (Ringing) of a callee that alerts its user, or the 200 (OK) only for a session answered without ringing. Only a session that fails before the callee is alerted, with neither a 180 nor a 2xx, brings the ratio below 1. The panel divides how far each of the two counters rose over the time range it is shown for, so a role and a direction get no value there until a second session has moved them within that range. |
| **Session failures by cause** | The final error responses to initial INVITEs, by status code. A call that rings and is then never answered counts here as well, on the final response that ended it. That call has already counted its success on the 180, so the successes and the failures of one role can add up to more than its attempts. |

To stop and remove everything, including the pulled images and Prometheus's data:

```sh
docker compose -f compose.yaml -f deploy/observability/compose.observability.yaml down --rmi all -v --remove-orphans
```

## After changing compose.yaml

The `ims` job of `prometheus/prometheus.yml`, between the lines `# BEGIN generated` and `# END generated`, is made from the root `compose.yaml`. After adding or removing a node there, run from the root of the repository:

```sh
go generate ./deploy/observability/...
```

and commit the changed `prometheus.yml`. `go generate ./deploy/...` does the same and also makes the copies of `deploy/k8s` (`go generate ./deploy/k8s/...`), so one command brings both up to date. Until then, `observability_test.go` fails and says which command to run.

A service counts as a node when it runs the image built from the `Dockerfile` at the root of the repository (the image that runs the IMS roles, which the service with `build: .` builds and the others run by its name) and is in no profile, so that `docker compose up` starts it. No list of nodes is kept by hand. The UE simulators use the same image but only start in a profile, so they are left out. Everything outside the two marker lines, such as `global`, is written by hand and kept as it is.

## Limits

The P-CSCF, the I-CSCF, the S-CSCF, the HSS, the MMTel AS, the IP-SM-GW, the Service Centre of SMS, the IBCF and the OAM count with `internal/metrics`. In the Compose project, a node serves its counts only on a listener of its configuration:

| Node | Listener | What it serves |
| --- | --- | --- |
| P-CSCF | `http://pcscf:8085/metrics`, the `maintenance` section of `deploy/compose/pcscf.yaml` | Its counts |
| I-CSCF | `http://icscf:8085/metrics`, the `maintenance` section of `deploy/compose/icscf.yaml` | Its counts |
| S-CSCF | `http://scscf:8085/metrics`, the `maintenance` section of `deploy/compose/scscf.yaml` | Its counts |
| HSS | `http://hss:8085/metrics`, the `maintenance` section of `deploy/compose/hss.yaml` | Its counts |
| MMTel AS | `http://mmtel:8085/metrics`, the `maintenance` section of `deploy/compose/mmtel.yaml` | Its counts |
| IP-SM-GW | `http://ipsmgw:8085/metrics`, the `maintenance` section of `deploy/compose/ipsmgw.yaml` | Its counts |
| Service Centre | `http://sc:8085/metrics`, the `maintenance` section of `deploy/compose/sc.yaml` | Its counts |
| MRFC, media relay, MRFP, TCE | The same listener, in `deploy/compose/mrfc.yaml`, `deploy/compose/agw.yaml`, `deploy/compose/mrfp.yaml` and `deploy/compose/tce.yaml`, for the maintenance API that takes those roles out of service | An empty `/metrics`: none of the four counts a measurement, so only `up` tells of them |
| OAM | `http://oam:8085/metrics`, the listener of `deploy/compose/oam.yaml` | `oam_alarm_notifications_total`: the alarm notifications that it sent to the OSSs, by type and by whether the OSS answered with 204. The OAM role has no maintenance API, so that listener serves the metrics alone, and no panel of the dashboard shows them |
| IBCF, in `deploy/interconnect` | None | Nothing: its counts stay inside the process |

The other nodes serve no metrics either.

The panel **Dropped sessions** stays empty: neither the P-CSCF nor the I-CSCF lets a session expire, so neither has one to count.

The MMTel AS and the IP-SM-GW count the Diameter they speak over Sh, the IP-SM-GW also the short messages it hands the Service Centre over SGd, and the Service Centre what it asks the HSS over S6c. The panels **Diameter answers by result** and **Diameter peers** show each of them under its own `role`.

`prometheus/prometheus.yml` is written for nodes that serve their metrics at `http://<service name>:8085/metrics`, on the listener of their maintenance API. No specification gives a port for this; 8085 is this project's choice, kept in `MetricsPort` in `prometheus.go`. To use another port, change `MetricsPort` and run the command above.

`ims_diameter_peer_up` covers the peers that a node is configured to connect to. The connections that a node accepts, those of the HSS and of the PCRF, are not among them: a node learns of such a peer when it connects, so there is no fixed set of them to name in a label, and the node that opened the connection reports it from its own side.

The metrics are written by `internal/metrics` in the Prometheus text format, version 0.0.4. Its labels take values from a closed set only, so no series is ever made per subscriber, and the number of series stays the same however many subscribers the network has.

The code leaves out these things that the Prometheus documents and TS 32.409 describe. Each place has a `SIMPLIFIED:` comment.

| Where | What is left out | Why |
| --- | --- | --- |
| `metrics.NewHandler`, prometheus/docs instrumenting/content_negotiation.md | Choosing among the formats in the Accept header, and gzip. The handler always answers in the text format 0.0.4, uncompressed. | Every Prometheus asks for the text format, and gzip is optional. The other formats carry nothing these metrics use. |
| `metrics.Histogram`, prometheus/docs instrumenting/exposition_formats.md | A consistent snapshot of the buckets, the sum and the count while observations go on. The "+Inf" bucket always equals `_count`, but `_sum` may already include an observation that the buckets do not, until the next scrape. | The snapshot needs a second set of counters and a swap. The mean is off by at most one observation, for one scrape. |
| P-CSCF, TS 32.409 4.1.1.1.1 and 4.1.1.1.3 | A REGISTER that the P-CSCF answers before it has read the IP association of the UE counts in no registration measurement: one that it cannot read, which gets 400, one that has used up its Max-Forwards, which gets 483, and one whose association it cannot read, which gets 500. | Whether a REGISTER starts an initial registration or a re-registration depends on whether the UE has an IP association with the P-CSCF. |
| I-CSCF, TS 32.409 4.1.2.8 | The I-CSCF counts no dropped sessions, the sessions removed when they expire. | It does not record-route, so it sees no request of a dialog after the first and keeps no session that could expire. |
| I-CSCF, TS 32.409 4.1.2.11 | An initial INVITE that the I-CSCF refuses while it is shut down or locked counts in no measurement. | Its sender tries the next I-CSCF, which counts it, so the instances add up to the attempts of the network. |
| S-CSCF, TS 32.409 4.1.1.1.1 and 4.1.1.1.3 | A REGISTER that the S-CSCF answers before it has read what it holds for the user counts in no registration measurement: one that it cannot read, which gets 400, one whose user it cannot lock, which gets 500, and one that it refuses while the operator has it shut down or locked, which gets 503. | Whether a REGISTER is an initial registration or a re-registration depends on whether the S-CSCF holds a registration of the user. |
| S-CSCF, TS 32.409 4.1.2.1 | An initial INVITE that the S-CSCF answers before it has read the Route that brought it counts in no session measurement: one that it refuses while the operator has it shut down or locked, which gets 503, and one whose Max-Forwards is used up, which gets 483. | The Route tells an originating session establishment from a terminating one, and that is the direction the attempt counts under. |
| HSS, TS 32.409 4.2.1.1.2, 4.2.1.1.5, 4.2.1.1.6 and 4.2.1.1.7 | The HSS counts neither the provisioned Private User Identities nor the Private and Public Service Identities. | A subscription here has exactly one private user identity, so that number would be the subscriptions under a second name. The Public Service Identities are wildcarded ranges, one of which stands for every conference URI of a subdomain, so the HSS holds no number of them. |
| HSS, TS 32.409 4.2.1.2.2 | The HSS does not count the Public User Identities in the unregistered state, those whose profile an S-CSCF holds for services to a user who is not registered. | No panel reads them. |
| Diameter, TS 32.409 4.2.12.1, 4.2.12.2, 4.1.1.3.2.2 and 4.1.7.2 | A role counts the requests that reach it and the answers it hands back, not what the connections of its node carry. The CER, DWR and DPR of the base protocol count in no request, and an answer that its connection dropped before writing it out, because the peer went away just then, is counted although it was never transmitted. | Those three requests belong to a connection, and they reach no role: a role never sees them. An answer is counted where the role hands it over, which is the last place that knows which role made it. |
| HSS, TS 32.409 4.2.1.1 and 4.2.1.2 | An HSS whose subscribers live in a store outside its process serves none of the database usage gauges, so `http://hss:8085/metrics` then holds no `ims_hss_` series and the two HSS panels stay empty. | The numbers belong to that store, which every instance shares. An instance that starts and finds the subscribers of its configuration already there has added none of them, so it cannot work the numbers out from what it did itself. |

## Things to know

- **The scrapes show in the capture.** Prometheus joins the `ims` network, so every 15 seconds it sends one HTTP request to each node across the `ims0` bridge. In Wireshark, hide them with the display filter `!(tcp.port == 8085)`.
- **`ims_answered_sessions` is kept with the dialogs.** The P-CSCF counts a session from the 200 (OK) to the BYE (TS 32.409 4.1.2.7) under the instance that forwarded the INVITE, in the place where it keeps the dialogs. A call between two UEs of one P-CSCF counts twice, once for each leg. With [the shared store](../../docs/guide/en/README.md#the-state-of-the-users-in-a-store-outside-the-nodes), a P-CSCF recreated under the same `sip.host` goes on from the calls that are up, a call that ends at another instance leaves the number of the first, and the sum over the instances is the number of answered sessions. The calls of an instance that is down are missing from the sum until it is back, since nobody serves its number. While the store cannot be read, the P-CSCF serves no sample of this gauge. Without the store, the dialogs and the number go with the process, and the gauge starts from 0 again.
- **Target label `node`, not `role`.** The nodes put a `role` label on their own metrics, because one node can have several roles. Prometheus adds `job` and `instance` to every series; `prometheus.yml` adds `node` as well.
- **A failover counts twice.** `ims_diameter_requests_total` counts every attempt that goes out, which is where TS 32.409 counts a request: on its transmission. A request that the first instance of the HSS does not answer, or answers with DIAMETER_TOO_BUSY, goes to the next one and counts again, and `ims_diameter_answers_total` counts each answer that came back. Within one direction, the requests of a command less its answers are therefore the attempts that got no answer at all, which TS 32.409 4.1.6.3 calls the cause 'No Reply'.
- **An answer is counted under the command of its request.** The answer to a UAR counts under `command="UAR"`, not "UAA", so that the answers of a command divide into its requests. The `result` label names the result rather than numbering it, because a 3GPP application carries its own codes in Experimental-Result: 2001 there is DIAMETER_FIRST_REGISTRATION, while 2001 in Result-Code is DIAMETER_SUCCESS.
- **Counters do not go back to zero.** A Cumulative Counter of TS 32.401 starts from 0 at each granularity period. A Prometheus counter only grows, and Prometheus works out the increase over a period (`increase()`, `rate()`). The dashboard divides two increases to get the success ratio of TS 32.454.
- **Grafana does not phone home.** The environment variables turn off usage reporting, update checks and the news feed, and keep Grafana from downloading plugins from grafana.com at every start. The dashboard reads the Prometheus data source that the image brings, so it needs none of those plugins. Were they downloaded, that traffic would cross the `ims` network and fill the capture.

## Licences

| Image | Licence | Where it was checked |
| --- | --- | --- |
| `prom/prometheus:v3.15.1` | Apache-2.0 | `LICENSE` in the prometheus repository at the tag `v3.15.1`, and the label `org.opencontainers.image.licenses` in its `Dockerfile`. The footer of every page of prometheus.io says that all components are under the Apache 2 License |
| `grafana/grafana:13.3.0` | AGPL-3.0-only, with some directories under Apache-2.0 | `LICENSE` and `LICENSING.md` in the grafana repository at the tag `v13.3.0`, and the page "Licensing" on grafana.com |

**Which edition the Grafana image is.** The page "Run Grafana Docker image" in the Grafana documentation names two editions: `grafana/grafana` is Grafana Open Source and `grafana/grafana-enterprise` is Grafana Enterprise. The same page says that `grafana/grafana-oss` is no longer updated from 12.4.0 on and held the same images as `grafana/grafana`; Docker Hub has no tag `13.3.0` in `grafana/grafana-oss`. So `grafana/grafana:13.3.0` is the open source (AGPL) edition. The page calls Enterprise the recommended and default edition; it is free to run without a licence key. The FAQ of the page "Licensing" calls the Enterprise download a free-to-use binary under a proprietary licence, offered to users who do not mean to change Grafana's code. This directory uses the open source edition so that what runs is the code of the public repository.

**Base images.** The images also contain the packages of their base images, whose licences were not checked one by one. The layers listed on Docker Hub show that `prom/prometheus:v3.15.1` is built on a BusyBox root file system (BusyBox 1.38.0 with uClibc, made with Buildroot), and that `grafana/grafana:13.3.0` (amd64) is built on Alpine Linux 3.24.3 with a glibc added; the page "Configure a Grafana Docker image" says that the default images use Alpine. The project only runs the images and does not change or ship Grafana's code.

These are facts from public pages, not legal advice.
