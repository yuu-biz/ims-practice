# Helpers for the end-to-end scripts, which source this file. It is not
# a scenario of its own.
#
# A check is only worth something if the network it looks at is the one
# that was started. Every "run" and "up" after the start takes
# --no-deps: without it, Compose recreates each node that a UE depends
# on whose container was made from another digest of ims-practice/ims:dev
# than the tag has now. After a fresh build that is most of them, as
# each service builds the tag on its own. A recreated node has lost its
# Diameter connections and whatever it kept in memory, so the checks
# after it would look at another network. remember_nodes and same_nodes
# prove that no node was recreated or restarted.

# Some of the checks need a little Python, and every scenario finds it
# here. Windows has a python3 stub that only opens the Store.
python=python3
"$python" -c 1 2>/dev/null || python=python

# nodes prints the containers of the given services, one line each: the
# service, the container ID and the time the container last started. A
# node that exits is started again in the same container (restart:
# unless-stopped), so the ID alone does not show it; the start time does.
nodes() {
	local ids
	ids="$(docker compose ps -q "$@")"
	[ -n "$ids" ] || return 0
	# shellcheck disable=SC2086 # one argument per container ID
	docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}} {{.Id}} {{.State.StartedAt}}' $ids | sort
}

# wait_for_h248_relay waits, on a deployment whose media relay takes its
# commands over H.248, for the relay to register with the P-CSCF. Until
# it has, the P-CSCF has no gateway to add a context on and answers the
# first INVITE with 500. A registration that reaches no controller is
# given up on after T-MAX, 25 s, and tried again after a random wait of
# up to 5 s (H.248.1 (05/2002) Annex D.1.5, 9.2), so the relay may need
# a minute when it started before the P-CSCF listened. Call it after
# every "up" that may have recreated the relay or the P-CSCF: the log of
# a recreated container starts empty, so an old registration does not
# count. On a deployment whose relay serves its HTTP control API, it
# does nothing.
wait_for_h248_relay() {
	local i
	grep -q '^ *h248:' <<<"$(docker compose exec -T agw cat /etc/ims/node.yaml 2>/dev/null)" || return 0
	for i in $(seq 1 120); do
		if grep -q '"msg":"mediactl: registered"' <<<"$(docker compose logs --no-color agw 2>/dev/null)"; then
			echo "ok   the media relay registered with the P-CSCF over H.248"
			return 0
		fi
		sleep 1
	done
	echo "FAIL the media relay never registered with the P-CSCF over H.248 within 120 s" >&2
	docker compose logs --no-color agw | tail -n 20 >&2
	exit 1
}

# remember_nodes keeps the nodes that run now. Call it once the network
# is up and before the first UE starts.
remember_nodes() {
	# shellcheck disable=SC2207 # service names have no spaces
	node_services=($(docker compose ps --services))
	nodes_at_start="$(nodes "${node_services[@]}")"
}

# renew_node accepts that the script recreated one service on purpose,
# for example to start it with another configuration. It checks that the
# service runs in a new container and that no other node changed, and
# then remembers the nodes as they are now. grep ends with 1 when it
# selects no line, and diff when the lists differ, which is what it shows
# here; hence their "|| true", here and in same_nodes.
renew_node() {
	local service="$1" before="$nodes_at_start" now
	now="$(nodes "${node_services[@]}")"
	if [ "$(grep -v "^$service " <<<"$before" || true)" = "$(grep -v "^$service " <<<"$now" || true)" ] &&
		[ -n "$(grep "^$service " <<<"$now" || true)" ] &&
		[ "$(grep "^$service " <<<"$before" || true)" != "$(grep "^$service " <<<"$now" || true)" ]; then
		echo "ok   $service runs in a new container and no other node changed"
	else
		echo "FAIL $service is not in a new container, or other nodes changed:"
		diff <(echo "$before") <(echo "$now") || true
		fail=1
	fi
	nodes_at_start="$now"
}

# recreate_pcscf replaces the container of the P-CSCF, under the same
# name and address, and waits for the new process: for its Rx connection
# to the PCRF, and for its maintenance listener, which starts after the
# SIP ones. Call it after remember_nodes.
recreate_pcscf() {
	docker compose up -d --no-deps --force-recreate pcscf
	if ! wait_for 120 pcscf_ready; then
		echo "FAIL the recreated P-CSCF was not ready within 120 s" >&2
		docker compose logs --no-color pcscf | tail -n 20 >&2
		exit 1
	fi
	renew_node pcscf
}
pcscf_ready() {
	grep -q '"to":"I-Open (OKAY)"' <<<"$(docker compose logs --no-color pcscf 2>/dev/null)" &&
		docker compose exec -T pcscf wget -qO- http://127.0.0.1:8085/metrics >/dev/null 2>&1
}

# same_nodes checks that every node remembered still runs in the same
# container, never started again. After renew_node, that is the
# container the renewed service got then. The services given as arguments are
# the ones the script stopped on purpose: they must be gone.
same_nodes() {
	local want="$nodes_at_start" service
	for service in "$@"; do
		want="$(grep -v "^$service " <<<"$want" || true)"
	done
	local now
	now="$(nodes "${node_services[@]}")"
	if [ "$now" = "$want" ]; then
		echo "ok   every node kept its container, apart from those renewed on purpose"
	else
		echo "FAIL nodes were recreated, restarted or stopped during the test:"
		diff <(echo "$want") <(echo "$now") || true
		fail=1
	fi
}

# The guides also run a UE outside the containers, on the machine that
# runs Docker. It reaches the P-CSCF and the media relay at the ports
# that compose.yaml publishes on 127.0.0.1, its requests arrive at the
# P-CSCF from the gateway of the compose bridge, and the P-CSCF gives
# such a UE the published address of the relay in place of the relay's
# own (host_access in deploy/compose/pcscf.yaml).
#
# host_ue copies the UE simulator out of a node that runs into
# host_ue_bin, so that the UE on the host is the same build as the UEs
# in the containers. It fails, and says why, when this machine cannot
# run that build: the image is built for the machine the engine runs on,
# which is a virtual machine on Windows and on macOS. The guides show
# such a learner how to build the UE for the machine itself. A caller
# that gets nothing leaves its checks of the UE on the host out.
host_ue_bin=
host_ue() {
	mkdir -p e2e-out
	if ! docker compose cp pcscf:/usr/local/bin/ue e2e-out/ue >/dev/null; then
		echo "FAIL the UE simulator could not be copied out of the running P-CSCF"
		fail=1
		return 1
	fi
	chmod +x e2e-out/ue
	# "ue -h" prints the usage and ends with 0, so it fails only where
	# the binary itself cannot run.
	if ! ./e2e-out/ue -h >/dev/null 2>&1; then
		echo "skip the UE on the host: this machine cannot run the UE simulator of the image; the guides show how to build one for the machine itself"
		return 1
	fi
	host_ue_bin=./e2e-out/ue
}

# wait_for SECONDS COMMAND... runs the command once a second until it
# succeeds, and fails when it has not within that many seconds. The
# caller says what it waited for.
wait_for() {
	local deadline=$((SECONDS + $1))
	shift
	until "$@"; do
		[ "$SECONDS" -lt "$deadline" ] || return 1
		sleep 1
	done
}

# wait_log NAME PATTERN waits up to 30 s for the log of the container
# NAME, started with "run -d", to match the pattern. When it does not, it
# says so with the last lines of the log, and fails.
wait_log() {
	local name="$1" pattern="$2"
	wait_for 30 logged "$name" "$pattern" && return 0
	echo "FAIL $name logged no line that matches $pattern within 30 s; its last lines:"
	docker logs "$name" 2>&1 | tail -n 5
	return 1
}
logged() { grep -q "$2" <<<"$(docker logs "$1" 2>/dev/null)"; }

# answered_sessions prints the gauge of the P-CSCF, or nothing while the
# P-CSCF does not answer.
answered_sessions() {
	docker compose exec -T pcscf wget -qO- http://127.0.0.1:8085/metrics 2>/dev/null |
		tr -d '\r' | sed -n 's/^ims_answered_sessions{role="pcscf"} //p' || true
}
sessions_are() { [ "$(answered_sessions)" = "$1" ]; }
# want_sessions N WHEN checks that the gauge comes to N within 15 s.
want_sessions() {
	if wait_for 15 sessions_are "$1"; then
		echo "ok   ims_answered_sessions of the P-CSCF is $1 $2"
	else
		echo "FAIL ims_answered_sessions of the P-CSCF is \"$(answered_sessions)\" $2, want $1"
		fail=1
	fi
}

# ended NAME waits for the container to end, keeps its log in e2e-out/,
# removes it, and prints its exit status, or "timeout". docker logs and
# docker rm fail on a container that is gone already, which is no error
# here.
ended() {
	local status
	status="$(timeout 60 docker wait "$1" 2>/dev/null || echo timeout)"
	docker logs "$1" >"e2e-out/$1.log" 2>&1 || true
	docker rm -f "$1" >/dev/null 2>&1 || true
	echo "$status"
}

# first_line prints the first line of its input. It reads the input to
# the end: "head -n 1" stops reading after one line, the program that
# writes then dies of SIGPIPE, and pipefail turns that into a failure
# of the whole script.
first_line() {
	local all
	all="$(cat)"
	printf '%s\n' "${all%%$'\n'*}"
}

# The checks of a capture read the pcap file named by $pcap in the
# capture container. A script sets pcap once the scenario has run,
# starts last and fail at 0, and may set tshark_options: for example
# (-o rtp.heuristic_rtp:TRUE) finds RTP that flows before tshark has
# seen the SDP that names its port.
tshark_options=()

# tshark_fields prints the fields of the frames that pass the filter, one
# frame per line, the fields separated by "|". Without fields it prints
# the frame number.
tshark_fields() {
	local filter="$1" out args=() f
	shift
	for f in "${@:-frame.number}"; do args+=(-e "$f"); done
	if ! out="$(docker compose exec -T capture tshark -r "$pcap" ${tshark_options[@]+"${tshark_options[@]}"} \
		-Y "$filter" -T fields -E separator='|' "${args[@]}" 2>&1)"; then
		echo "tshark failed on filter: $filter" >&2
		echo "$out" >&2
		exit 2
	fi
	printf '%s\n' "$out" | tr -d '\r'
}

# expect finds the first frame after the previous match that passes the
# filter, so that a run of expects checks the order of a flow. It leaves
# the frame in $last.
expect() {
	local label="$1" filter="$2" frame
	frame="$(tshark_fields "frame.number > $last && ($filter)" | first_line)"
	if [ -n "$frame" ]; then
		echo "ok   #$frame $label"
		last="$frame"
	else
		echo "FAIL $label (after frame $last)"
		fail=1
	fi
}

# field prints a field of the frame that the last expect found.
field() { tshark_fields "frame.number == $last" "$1"; }

# Some steps run side by side, such as the Rx answer and the bearer
# that the PCRF sets up for it. mark remembers where the steps fork, and
# back returns there, so that each branch is checked in its own order.
mark() { fork="$last"; }
back() { last="$fork"; }

# count prints the number of frames that pass the filter. A filter that
# tshark cannot read stops the script, as in tshark_fields.
count() {
	local frames
	frames="$(tshark_fields "$1")" || exit 2
	awk 'NF { n++ } END { print n + 0 }' <<<"$frames"
}

# await LABEL FILTER [MIN [SECONDS]] waits for the capture to hold at
# least MIN frames, 1 by default, that pass the filter, for up to SECONDS,
# 30 by default. tcpdump writes as it goes, so the last frames of a
# scenario may not be in the file the moment the scenario ends, and a
# node may still be sending. It writes the frames in the order they
# crossed the bridge, so once the last frame that the checks read is in
# the file, so is every frame before it. When the frames do not come,
# await fails the run and says what it waited for.
await() {
	local label="$1" filter="$2" min="${3:-1}" seconds="${4:-30}"
	wait_for "$seconds" holds "$min" "$filter" && return 0
	echo "FAIL gave up waiting $seconds s for $label in $pcap: $(count "$filter") frames, want $min"
	fail=1
}
# holds MIN FILTER: the capture holds MIN frames or more that pass the
# filter. tshark may fail on a frame that tcpdump is still writing, so a
# failure here only means "not yet".
holds() {
	local n
	n="$(count "$2" 2>/dev/null)" && [ "$n" -ge "$1" ]
}

# none checks that no frame passes the filter. The capture is not kept
# after a CI run, so a failure lists the first 20 frames, with the
# expert information that made each one match, for the reader of the log.
none() {
	local label="$1" filter="$2" n
	n="$(count "$filter")" || exit 2
	if [ "$n" -eq 0 ]; then
		echo "ok   $label: none"
	else
		echo "FAIL $label: $n, want none"
		echo "     frame|time|src|dst|protocol|severity|message"
		tshark_fields "$filter" frame.number frame.time_relative ip.src ip.dst _ws.col.protocol \
			_ws.expert.severity _ws.expert.message | head -n 20 | sed 's/^/     /' || true
		fail=1
	fi
}

# guide_filters GUIDE [CAPTURE ...] checks the Wireshark display
# filters that the guide shows its readers, against the captures it
# names, or the one that pcap names. The guides say that this scenario's
# script checks them. A filter is expected to find a frame in one of the
# captures; one whose row says "It must find nothing." is expected to
# find none in any of the captures that none_in names (all of them when
# it is empty), such as the captures in which the row says so; and one
# with a placeholder for the reader to fill in, such as "<Call-ID>", only
# has to be one that tshark can read. A filter that does not do what is
# expected of it, and one that tshark cannot read, fail the run.
# scripts/guide_filters.py holds the rule that reads the filters out of
# the guide's table and prints them one per line, after the place each
# comes from and what is expected of it.
#
# It reads the captures itself rather than through tshark_fields, which
# ends the run on a filter tshark cannot read: here that is one of the
# findings, and the run goes on to the filters after it. Call it after
# the checks of the flow, which have waited for the last frames they
# read; tcpdump writes the frames in the order they crossed the bridge,
# so every frame before those is in the file too.
#
# The loop reads the filters on descriptor 3, not on its standard input.
# "docker compose exec -T" passes its standard input on to the command
# in the container and reads it to the end, so on the standard input it
# would take every filter after the first one; and so would any other
# command that reads its standard input, in the loop now or added later.
# The count of filters checked against the count of filters read catches
# whatever else leaves the loop early.
guide_filters() {
	local guide="$1" filters version where expect filter frames n found capture unreadable
	shift
	local captures=("$@") nothing in rows checked=0
	[ "${#captures[@]}" -gt 0 ] || captures=("$pcap")
	read -r -a nothing <<<"${none_in:-${captures[*]}}"
	if ! filters="$("$python" scripts/guide_filters.py "$guide")"; then
		echo "FAIL the display filters of $guide could not be read"
		fail=1
		return
	fi
	rows="$(awk 'NF { n++ } END { print n + 0 }' <<<"$filters")"
	version="$(docker compose exec -T capture tshark --version | tr -d '\r' | first_line)"
	echo "the display filters of $guide, read by the capture image's $version in ${captures[*]}"
	while IFS=' ' read -r -u 3 where expect filter; do
		checked=$((checked + 1))
		case "$expect" in
		none) in=("${nothing[@]}") ;;
		template) in=("${captures[0]}") ;;
		*) in=("${captures[@]}") ;;
		esac
		found="" unreadable=""
		for capture in "${in[@]}"; do
			# Only what tshark writes to its output is counted. Anything
			# it says on its error output is not a frame, and shows only
			# when the filter itself is the trouble.
			if ! frames="$(pcap="$capture" frames_passing "$filter" 2>/dev/null)"; then
				unreadable="$capture"
				break
			fi
			n="$(awk 'NF { n++ } END { print n + 0 }' <<<"$frames")"
			if [ "$n" -gt 0 ]; then
				found="$found $capture: $n frames,"
			fi
		done
		if [ -n "$unreadable" ]; then
			echo "FAIL $where $filter: tshark cannot read this filter"
			# This shows what tshark says of the filter. tshark fails
			# again, as it did above, and with pipefail that failure
			# would end the run here, before the filters after this one.
			pcap="$unreadable" frames_passing "$filter" 2>&1 >/dev/null | sed 's/^/     /' || true
			fail=1
			continue
		fi
		case "$expect" in
		some)
			if [ -n "$found" ]; then
				echo "ok   $where $filter:${found%,}"
			else
				echo "FAIL $where $filter: matched no frame"
				fail=1
			fi
			;;
		none)
			if [ -z "$found" ]; then
				echo "ok   $where $filter: no frame in ${in[*]}, as the guide says"
			else
				echo "FAIL $where $filter: the guide says it finds nothing, but it found${found%,}"
				fail=1
			fi
			;;
		template)
			echo "ok   $where $filter: tshark reads it; the reader fills in the placeholder"
			;;
		*)
			echo "FAIL $where $filter: scripts/guide_filters.py expects \"$expect\" of it, which this script does not know"
			fail=1
			;;
		esac
	done 3<<<"$filters"
	if [ "$checked" -eq "$rows" ]; then
		echo "ok   $guide: all $rows display filters checked"
	else
		echo "FAIL $guide: checked $checked display filters, but scripts/guide_filters.py gives $rows"
		fail=1
	fi
}

# frames_passing FILTER prints the number of each frame of the capture
# that passes the filter, and fails when tshark cannot read the filter.
frames_passing() {
	docker compose exec -T capture tshark -r "$pcap" ${tshark_options[@]+"${tshark_options[@]}"} \
		-Y "$1" -T fields -e frame.number
}

# answer_to is the filter of the Diameter answer to the request that the
# last expect found: the same command code and Session-Id, with the R
# bit clear. A TCP segment may carry more than one message; the first
# one counts.
answer_to() {
	local code sid
	code="$(field diameter.cmd.code | cut -d, -f1)"
	sid="$(field diameter.Session-Id | cut -d, -f1)"
	if [ -z "$code" ]; then
		# The request was not found, so neither is its answer.
		echo "frame.number == 0"
		return
	fi
	echo "diameter.flags.request == 0 && diameter.cmd.code == $code && diameter.Session-Id == \"$sid\""
}

# oam_request METHOD PATH [BODY] sends one request to the OAM API of the
# deployment and prints the whole answer, the HTTP headers included. The
# API is on no address of the host, so the request goes from inside the
# container of the OAM node, as the guides show. BusyBox wget sends no
# method but GET and POST and no body of its own, hence the request
# written out to nc. The answer of an operation that streams comes line
# by line until the OAM closes the connection, which it does at the end
# of an HTTP/1.0 answer.
oam_request() {
	docker compose exec -T oam sh -c '
		if [ -n "$3" ]; then
			printf "%s %s HTTP/1.0\r\nContent-Type: application/json\r\nContent-Length: ${#3}\r\n\r\n%s" "$1" "$2" "$3"
		else
			printf "%s %s HTTP/1.0\r\n\r\n" "$1" "$2"
		fi | nc -w 30 127.0.0.1 8080' sh "$1" "$2" "${3:-}" | tr -d '\r'
}

# oam_status reads such an answer and prints its status code, such as
# 200. It reads the answer to its end: a reader that stopped at the
# first line would close the pipe under the request, which fails the
# pipeline and, with "set -o pipefail", the whole scenario.
oam_status() {
	awk 'NR == 1 {status = $2} END {print status}'
}

# wait_for_oam waits up to a minute for the OAM to answer. Its inventory
# comes from its configuration, so this only says that the role started.
wait_for_oam() {
	local i
	for i in $(seq 1 60); do
		grep -q '"nodes"' <<<"$(oam_request GET /oam/v1/inventory 2>/dev/null || true)" && return 0
		sleep 1
	done
	echo "FAIL the OAM never answered" >&2
	return 1
}
