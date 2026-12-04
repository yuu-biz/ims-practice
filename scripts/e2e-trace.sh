#!/usr/bin/env bash
# End-to-end check: a subscriber trace records the calls of its target
# and of nobody else. The OAM activates a trace job for UE 1 on every
# S-CSCF and P-CSCF of its inventory. UE 1 registers, calls UE 2 and
# deregisters; UE 2 then calls UE 3, a call that does not involve UE 1.
# The S-CSCF and the P-CSCF send what they recorded to the TCE over FTP,
# one TS 32.423 file per Trace Recording Session, and the checks read
# the files through the OAM API: exactly the files that one call of
# UE 1 makes in this deployment, from the P-CSCF on Gm and Mw, from the
# S-CSCF on Mw, with nothing between the S-CSCF and an application
# server (ISC), and no message of UE 2's call. The Lab reads the same
# files from the TCE and marks the copies of its ladder of UE 1's call
# that a file holds, on Gm and Mw, none on Cx or ISC, and no copy of
# UE 2's call. After the OAM deactivates the job, a call of UE 1 adds
# no file. The capture shows the activation, the call, the upload of
# the files over FTP and the deactivation, and the HEP copies of UE 2's
# call that the trace left out.
#
# The deployment is the one of compose.yaml. Neither the OAM API nor the
# API of the TCE is published on the host, so every request goes from
# inside the container of the OAM node, as the guides show.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/e2e-lib.sh
export MSYS_NO_PATHCONV=1
# Use the project's own builder when it exists, so the build
# cache stays separate from other projects. CI has no such builder.
if docker buildx inspect ims-practice >/dev/null 2>&1; then
	export BUILDX_BUILDER=ims-practice
fi

docker compose up -d --build

# wait_for_open SERVICE [PEERS] waits until the node has opened its
# Diameter connections to PEERS peers, one by default. A connection
# comes back to I-Open after each answer to a watchdog request, so the
# peers are counted, not the lines.
wait_for_open() {
	local service="$1" peers="${2:-1}" opened=0
	# Up to two minutes: a node that tried before its peer listened
	# tries again after Tc, 30 s (RFC 6733 2.1).
	for _ in $(seq 1 120); do
		opened="$(docker compose logs --no-color "$service" 2>/dev/null | grep '"to":"I-Open (OKAY)"' |
			grep -o '"peer":"[^"]*"' | sort -u | wc -l || true)"
		if [ "${opened:-0}" -ge "$peers" ]; then
			return 0
		fi
		sleep 1
	done
	echo "FAIL $service opened ${opened:-none} of its $peers Diameter connections within 120 s" >&2
	exit 1
}
wait_for_open icscf
wait_for_open scscf
wait_for_open mmtel
# The S-CSCF registers UE 1 at the IP-SM-GW too, and the IP-SM-GW then
# subscribes to UE 1's registration state: one of the files that the
# checks expect. So the IP-SM-GW has to run, with its connections to the
# HSS and the SC open, before UE 1 registers.
wait_for_open ipsmgw 2
wait_for_oam || exit 1

domain=ims.mnc001.mcc001.3gppnetwork.org
# The target is subscriber 1, a test user of the HSS of this deployment,
# whom the UE simulator of the ue service registers by default.
number=+12025550101
target="sip:$number@$domain"
ue2=(--impi "001010000000002@$domain" --impu "sip:+12025550102@$domain" --password test-password-2)
ue3=(--impi "001010000000003@$domain" --impu "sip:+12025550103@$domain" --password test-password-3)
ue1ip=172.28.0.100
pcscf=172.28.0.40
scscf=172.28.0.30
oam=172.28.0.65
tce=172.28.0.67
lab=172.28.0.60

# A file of a Trace Recording Session reaches the TCE T4, 5 s, after
# the response that ended the recording, once an instance of the role
# has claimed it: each instance looks for the recordings that are due
# every second. One upload over FTP takes at most 20 s, and the first
# upload that fails is tried again 10 s later. 60 s covers the first
# two attempts with room to spare; a file that has not come by then
# has not come at all.
files_within=60

out=e2e-out/trace
rm -rf "$out"
mkdir -p "$out"
remember_nodes
fail=0

# body prints the body of an answer of oam_request: what follows the
# first empty line.
body() { awk 'seen { print } /^$/ { seen = 1 }'; }

# The nodes that a job goes to: every node of the inventory with the
# role scscf or pcscf, once for each of those roles, as "node:role".
want_nodes="$(oam_request GET /oam/v1/inventory | body | "$python" -c '
import json, sys
inventory = json.load(sys.stdin)
for node in inventory["nodes"]:
    for role in node["roles"]:
        if role in ("scscf", "pcscf"):
            print("%s:%s" % (node["name"], role))
' | sort)" || true
if [ -z "$want_nodes" ]; then
	echo "FAIL the inventory of the OAM lists no S-CSCF or P-CSCF: $(oam_request GET /oam/v1/inventory | tail -n 1)"
	exit 1
fi

# job_nodes reads a trace job and prints, for each node that it went to,
# "node:role" and what the node answered to STEP (activation or
# deactivation): ok, the error, or "no answer".
job_nodes() {
	"$python" -c '
import json, sys
job = json.load(sys.stdin)
for node in job["nodes"]:
    step = node.get(sys.argv[1])
    if step is None:
        result = "no answer"
    elif step.get("error") or step.get("not_in_inventory"):
        result = "failed: %s" % json.dumps(step.get("error") or "not in the inventory")
    else:
        result = "ok"
    print("%s:%s %s" % (node["node"], node["role"], result))
' "$1" | sort
}
# all_ok WANT NODES: every node of WANT, and none other, answered ok.
all_ok() { [ "$(sed 's/$/ ok/' <<<"$1")" = "$2" ]; }

echo "activate a trace job for $target"
request="$(printf '{"trace_target":{"trace_target_type":"PUBLIC_ID","trace_target_value_list":["%s"]},"trace_depth":"Maximum","triggering_events":["SIPSESSION_STANDALONETRANSACTION"],"job_type":"TRACE_ONLY","trace_reporting_format":"FILE_BASED","operator":"e2e"}' "$target")"
answer="$(oam_request POST /oam/v1/trace-jobs "$request")" || true
if [ "$(oam_status <<<"$answer")" != 201 ]; then
	echo "FAIL the OAM did not make the job: $(tail -n 1 <<<"$answer")"
	exit 1
fi
body <<<"$answer" >"$out/job.json"
ref="$("$python" -c 'import json, sys; print(json.load(sys.stdin)["trace_reference"])' <"$out/job.json" 2>/dev/null)" || true
if [ -z "$ref" ]; then
	echo "FAIL the job that the OAM made has no Trace Reference: $(cat "$out/job.json")"
	exit 1
fi
echo "ok   the OAM made the job $ref"
activated="$(job_nodes activation <"$out/job.json")" || true
if all_ok "$want_nodes" "$activated"; then
	echo "ok   every S-CSCF and P-CSCF of the inventory activated the Trace Session: $(tr '\n' ' ' <<<"$want_nodes")"
else
	echo "FAIL the activation, node by node:"
	echo "$activated" | sed 's/^/     /'
	echo "     want each of: $(tr '\n' ' ' <<<"$want_nodes")"
	fail=1
fi

# answer_call NAME SERVICE ARGS... has that UE wait, as container NAME, for
# one call, which it answers after 500 ms of ringing.
answer_call() {
	local name="$1" service="$2"
	shift 2
	if ! docker compose run --no-deps -d --name "$name" "$service" answer "$@" --ring 500ms --tone 1s >/dev/null ||
		! wait_log "$name" '"msg":"waiting for a call"'; then
		echo "FAIL $name did not register"
		fail=1
	fi
}
# call LOG SERVICE ARGS... runs "ue call" as that UE, which registers,
# calls, hangs up after a second of tone and deregisters, and keeps its
# log in LOG.
call() {
	local log="$1" service="$2"
	shift 2
	docker compose run --no-deps --rm "$service" call --tone 1s "$@" >"$log" 2>&1 || true
	grep -q '"msg":"call answered"' "$log"
}
# call_ids LOG prints the Call-IDs that a UE logged, each once.
call_ids() { grep -o '"call_id":"[^"]*"' "$1" | cut -d'"' -f4 | sort -u; }
# call_id_of LOG METHOD prints the Call-ID of the first request of that
# method that the UE sent.
call_id_of() {
	{ grep '"msg":"sip message"' "$1" | grep '"direction":"send"' | grep "\"method\":\"$2\"" |
		grep -o '"call_id":"[^"]*"' | cut -d'"' -f4 || true; } | first_line
}

echo "UE 1, the target, calls UE 2"
answer_call ims-practice-trace-ue2 ue2 "${ue2[@]}"
if call "$out/ue1-call.log" ue tel:+12025550102 && [ "$(ended ims-practice-trace-ue2)" = 0 ]; then
	echo "ok   UE 1 called UE 2, which answered"
else
	echo "FAIL UE 1's call: $(grep -E '"msg":"(call progress|ue failed)"' "$out/ue1-call.log" | tail -n 2)"
	fail=1
fi
mv e2e-out/ims-practice-trace-ue2.log "$out/ue2-answer.log" 2>/dev/null || true

echo "UE 2 calls UE 3, a call without the target"
answer_call ims-practice-trace-ue3 ue3 "${ue3[@]}"
if call "$out/ue2-call.log" ue2 "${ue2[@]}" tel:+12025550103 && [ "$(ended ims-practice-trace-ue3)" = 0 ]; then
	echo "ok   UE 2 called UE 3, which answered"
else
	echo "FAIL UE 2's call: $(grep -E '"msg":"(call progress|ue failed)"' "$out/ue2-call.log" | tail -n 2)"
	fail=1
fi
# A file of UE 2's call, had a node recorded it, would be in the TCE by
# then.
leak_visible=$((SECONDS + files_within))
mv e2e-out/ims-practice-trace-ue3.log "$out/ue3-answer.log" 2>/dev/null || true

# The files that one call of UE 1 makes in this deployment, as
# trace_summary below prints them, from a run of this scenario. One
# file per Trace Recording Session: for a request other than INVITE,
# one transaction, so each REGISTER of the registration (CSeq 1, the 401
# of SIP Digest; CSeq 2, the 200) and the deregistration (CSeq 3) has a
# file of its own, and so does each SUBSCRIBE to the registration state
# of UE 1: that of UE 1 itself, and those that the P-CSCF and the
# IP-SM-GW send through the I-CSCF, which reach the S-CSCF alone. For an
# INVITE, the whole call of one Call-ID. The MMTel AS is a B2BUA and
# gives the call a new Call-ID on the leg it sends back to the S-CSCF;
# the S-CSCF records that leg apart, without its messages to and from
# the AS on ISC. The leg that the AS of UE 2 makes towards UE 2 serves
# UE 2, and no file holds it.
want_files="$(cat <<'EOF'
PCSCF pcscf INVITE CSeq=1 call-id-of=ue interfaces=Gm,Mw
PCSCF pcscf REGISTER CSeq=1 call-id-of=ue interfaces=Gm,Mw
PCSCF pcscf REGISTER CSeq=2 call-id-of=ue interfaces=Gm,Mw
PCSCF pcscf REGISTER CSeq=3 call-id-of=ue interfaces=Gm,Mw
PCSCF pcscf SUBSCRIBE CSeq=1 call-id-of=ue interfaces=Gm,Mw
SCSCF scscf INVITE CSeq=1 call-id-of=mmtel interfaces=Mw
SCSCF scscf INVITE CSeq=1 call-id-of=ue interfaces=Mw
SCSCF scscf REGISTER CSeq=1 call-id-of=ue interfaces=Mw
SCSCF scscf REGISTER CSeq=2 call-id-of=ue interfaces=Mw
SCSCF scscf REGISTER CSeq=3 call-id-of=ue interfaces=Mw
SCSCF scscf SUBSCRIBE CSeq=1 call-id-of=ipsmgw interfaces=Mw
SCSCF scscf SUBSCRIBE CSeq=1 call-id-of=pcscf interfaces=Mw
SCSCF scscf SUBSCRIBE CSeq=1 call-id-of=ue interfaces=Mw
EOF
)"
want_count="$(wc -l <<<"$want_files" | tr -d ' ')"

# file_names prints the names of the files of the job that the TCE
# holds, as the OAM lists them, or nothing when the OAM cannot read
# them.
file_names() {
	oam_request GET "/oam/v1/trace-jobs/$ref/files" | body | "$python" -c '
import json, sys
for f in json.load(sys.stdin)["files"]:
    print(f["file_name"])
' 2>/dev/null || true
}
has_files() { [ "$(file_names | awk 'NF { n++ } END { print n + 0 }')" -ge "$1" ]; }

if wait_for "$files_within" has_files "$want_count"; then
	echo "ok   the TCE holds $want_count files of the job"
else
	echo "FAIL gave up after $files_within s waiting for the $want_count files of UE 1's call in the TCE; it holds:"
	file_names | sed 's/^/     /'
	fail=1
fi

# The files as the TCE took them, and their messages, for the checks
# and for the CI artifact.
#
# fetch_files DIR reads the list of the files of the job into
# DIR/files.json and DIR/files.txt, and the messages of each file into
# DIR/messages/, and leaves the names in the array names. The requests
# go through "docker compose exec", which reads the input of the
# script, so the names are read into the array first.
fetch_files() {
	local dir="$1" name
	mkdir -p "$dir/messages"
	{ oam_request GET "/oam/v1/trace-jobs/$ref/files" || true; } | body >"$dir/files.json"
	"$python" -c '
import json, sys
for f in json.load(sys.stdin)["files"]:
    print(f["file_name"])
' <"$dir/files.json" >"$dir/files.txt" 2>/dev/null || : >"$dir/files.txt"
	mapfile -t names <"$dir/files.txt"
	for name in "${names[@]}"; do
		{ oam_request GET "/oam/v1/trace-jobs/$ref/files/$name/messages" || true; } | body >"$dir/messages/$name.json"
	done
}
# call_ids_in DIR prints the Call-IDs of the messages of the files in
# DIR/messages/, each once, or fails.
call_ids_in() {
	"$python" -c '
import json, pathlib, re, sys
ids = set()
for path in pathlib.Path(sys.argv[1]).glob("*.json"):
    for message in json.loads(path.read_text())["messages"]:
        m = re.search(r"^(?:Call-ID|i)[ \t]*:[ \t]*(\S+)", message["sip"], re.M | re.I)
        if m:
            ids.add(m.group(1))
print("\n".join(sorted(ids)))
' "$1/messages"
}
fetch_files "$out"
for name in "${names[@]}"; do
	{ oam_request GET "/oam/v1/trace-jobs/$ref/files/$name" || true; } | body >"$out/$name.xml"
done
if [ "${#names[@]}" -eq 0 ]; then
	echo "FAIL the OAM lists no file of the job $ref: $(tail -c 300 "$out/files.json")"
	fail=1
fi

pcap="$(docker compose exec -T capture sh -c 'ls -t /captures/ims-*.pcap | head -n 1' | tr -d '\r')" || true
if [ -z "$pcap" ]; then
	echo "FAIL the capture container holds no pcap file in /captures"
	exit 1
fi
echo "reading $pcap"
last=0

# The 200 OK to the deregistration of UE 1's call is the last SIP frame
# that the checks of the files read.
await "the 200 OK to UE 1's deregistration" "sip.Status-Code == 200 && sip.CSeq.method == \"REGISTER\" && sip.CSeq.seq == 3 && ip.src == $pcscf && ip.dst == $ue1ip"

# The summary of a file names the node that chose the Call-ID it
# records: the source of the first SIP frame of that Call-ID in the
# capture.
node_of() {
	case "$1" in
	"$ue1ip") echo ue ;;
	172.28.0.101) echo ue2 ;;
	172.28.0.103) echo ue3 ;;
	"$pcscf") echo pcscf ;;
	172.28.0.20) echo icscf ;;
	"$scscf") echo scscf ;;
	172.28.0.70) echo ipsmgw ;;
	172.28.0.75) echo mmtel ;;
	"") echo unknown ;;
	*) echo "$1" ;;
	esac
}
: >"$out/call-ids.txt"
if ! ids="$(call_ids_in "$out")"; then
	echo "FAIL the messages of the files could not be read in $out/messages"
	fail=1
fi
for id in $ids; do
	src="$(tshark_fields "sip.Call-ID == \"$id\"" ip.src | first_line)" || src=""
	echo "$id $(node_of "$src")" >>"$out/call-ids.txt"
done

# trace_summary prints one line for each file: its sender type and
# sender name, the method and CSeq of its first message, the node that
# chose its Call-ID, and the interfaces of its messages. It also checks
# each message of each file, and prints a line that starts with FAIL
# for each that breaks a rule:
# - one Call-ID in a file;
# - the number of the target in the From or the To of every message;
# - each end the address and port of a host: no unspecified address,
#   such as the 0.0.0.0 of a socket that listens on every interface,
#   and no IPv4 address in its IPv6 form;
# - no message to or from the MMTel AS or the IP-SM-GW: ISC is not an
#   interface of TS 32.422 5.5 (the recorder sees SIP alone, so Cx and
#   Rx cannot be in a file to begin with);
# - every message on an interface that its sender records here: Gm and
#   Mw at the P-CSCF, Mw alone at the S-CSCF.
trace_summary() {
	"$python" -c '
import ipaddress, json, pathlib, re, sys

files = json.loads(pathlib.Path(sys.argv[1]).read_text())["files"]
messages = pathlib.Path(sys.argv[2])
nodes = dict(line.split() for line in pathlib.Path(sys.argv[3]).read_text().splitlines() if line)
target = sys.argv[4]
not_recorded = {"172.28.0.75": "the MMTel AS (ISC)", "172.28.0.70": "the IP-SM-GW (ISC)"}
recorded = {"PCSCF": {"Gm", "Mw"}, "SCSCF": {"Mw"}}

def header(sip, names):
    m = re.search(r"^(?:%s)[ \t]*:[ \t]*(.*)$" % names, sip, re.M | re.I)
    return m.group(1).strip() if m else ""

lines = []
for f in files:
    name = f["file_name"]
    msgs = json.loads((messages / (name + ".json")).read_text())["messages"]
    if not msgs:
        print("FAIL %s holds no message" % name)
        continue
    ids = {header(m["sip"], "Call-ID|i") for m in msgs}
    if len(ids) != 1:
        print("FAIL %s holds the Call-IDs %s" % (name, " ".join(sorted(ids))))
    interfaces = set()
    for m in msgs:
        interfaces.add(m["interface"])
        if target not in header(m["sip"], "From|f") and target not in header(m["sip"], "To|t"):
            print("FAIL %s: %s names the target in neither From nor To" % (name, m["name"]))
        for end in (m["initiator"]["address"], m["target"]["address"]):
            host = end.rsplit(":", 1)[0].strip("[]")
            if host in not_recorded:
                print("FAIL %s: %s to or from %s" % (name, m["name"], not_recorded[host]))
            address = ipaddress.ip_address(host)
            if address.is_unspecified or getattr(address, "ipv4_mapped", None):
                print("FAIL %s: %s has the end %s, which is no address of a host" % (name, m["name"], end))
    if not interfaces <= recorded.get(f["sender_type"], set()):
        print("FAIL %s: on the interfaces %s" % (name, ",".join(sorted(interfaces))))
    cseq = header(msgs[0]["sip"], "CSeq").split()
    lines.append("%s %s %s CSeq=%s call-id-of=%s interfaces=%s" % (
        f["sender_type"], f["sender_name"], cseq[1], cseq[0],
        nodes.get(ids.pop(), "unknown"), ",".join(sorted(interfaces))))
print("\n".join(sorted(lines)))
' "$out/files.json" "$out/messages" "$out/call-ids.txt" "$number"
}
if ! summary="$(trace_summary)"; then
	echo "FAIL the files of $out could not be summed up; trace_summary ended with an error"
	fail=1
fi
grep '^FAIL' <<<"$summary" && fail=1
files="$(grep -v '^FAIL' <<<"$summary" || true)"
printf '%s\n' "$files" >"$out/summary.txt"
if [ "$files" = "$want_files" ]; then
	echo "ok   the files are those of one call of UE 1, and no other:"
	sed 's/^/     /' <<<"$files"
else
	echo "FAIL the files are not those of one call of UE 1 (< wanted, > found):"
	diff <(echo "$want_files") <(echo "$files") | sed 's/^/     /' || true
	fail=1
fi
if [ -n "$files" ] && ! grep -q -e ': on the interfaces ' -e '(ISC)' <<<"$summary"; then
	echo "ok   every message is on an interface that its sender records here, Gm and Mw at the P-CSCF and Mw at the S-CSCF, and none is ISC"
fi
if [ -n "$files" ] && ! grep -q 'which is no address of a host' <<<"$summary"; then
	echo "ok   every end of every message is the address and port of a host"
fi

# The HEP copies hold every message of every node, UE 2's call too: the
# lab chooses nothing, the trace does. Wireshark has no HEP dissector,
# so the check reads the bytes of the copies to the lab.
invite2="$(call_id_of "$out/ue2-call.log" INVITE)" || true
if [ -n "$invite2" ] && [ "$(count "udp.dstport == 9060 && udp contains \"$invite2\"")" -gt 0 ]; then
	echo "ok   the HEP copies in the capture hold UE 2's call, $invite2"
else
	echo "FAIL no HEP copy of UE 2's call in the capture: ${invite2:-UE 2 logged no INVITE}"
	fail=1
fi

# The Lab reads the files from the TCE and marks, on the copies of a
# ladder, those that a file holds; the ladder stays as the copies make
# it. Of UE 1's call, the P-CSCF's copies are in its file on Gm and Mw,
# the S-CSCF's on Mw. No copy on Cx, nor on ISC between the S-CSCF and
# the MMTel AS, is in a file: TS 32.422 5.5 lists neither for the
# S-CSCF or the P-CSCF. No file covers UE 2's call to UE 3.
echo "the trace files on the ladders of the Lab"
invite1="$(call_id_of "$out/ue1-call.log" INVITE)" || true
# lab_overlay CALL-ID OUT keeps in OUT the legs of the call that has the
# Call-ID among its dialogs, the overlay of the trace files on them, and
# their copies, as the page of the Lab reads them.
lab_overlay() {
	"$python" - "$1" "$2" <<'PY'
import json, sys, urllib.parse, urllib.request
call_id, out = sys.argv[1], sys.argv[2]
get = lambda path: json.load(urllib.request.urlopen("http://localhost:8080" + path, timeout=30))
legs = next((c["legs"] for c in get("/api/calls") if call_id in c["legs"]), [call_id])
query = urllib.parse.urlencode([("call_id", leg) for leg in legs])
with open(out, "w") as f:
    json.dump({"legs": legs, "overlay": get("/api/trace-overlay?" + query), "copies": get("/api/messages?" + query)}, f, indent=1)
PY
}
# overlay_check FILE target|other prints what the overlay in FILE shows,
# a FAIL line for each check that it does not pass.
overlay_check() {
	"$python" - "$1" "$2" <<'PY'
import json, sys
seen = json.load(open(sys.argv[1]))
overlay, copies, mode = seen["overlay"], seen["copies"], sys.argv[2]
if mode == "other":
    if overlay["files"] or overlay["copies"] or not copies:
        print("FAIL the overlay of UE 2's call to UE 3 is %d files and %d marked copies, of %d copies; want no file" % (len(overlay["files"]), len(overlay["copies"]), len(copies)))
    else:
        print("ok   no trace file covers UE 2's call to UE 3, and the Lab draws its %d copies as they are" % len(copies))
    sys.exit()
host = lambda address: address.rsplit(":", 1)[0]
own = lambda c: host(c["src"] if c["direction"] == "send" else c["dst"])
mmtel = {own(c) for c in copies if c["node"] == "mmtel"}
marks = {c["id"]: c for c in overlay["copies"]}
if overlay.get("incomplete"):
    print("FAIL the overlay is incomplete: " + overlay["incomplete"])
senders = sorted({f["sender_type"] for f in overlay["files"]})
if senders != ["PCSCF", "SCSCF"]:
    print("FAIL the files of UE 1's call are of %s, want the P-CSCF and the S-CSCF" % senders)
for m in overlay["unmatched"]:
    print("FAIL %s, message %d, %s on %s, %s -> %s, is no copy of the Lab" % (m["file_name"], m["index"], m["name"], m["interface"], m["initiator"], m["target"]))
interfaces, recorded, cx, isc = {"pcscf": set(), "scscf": set()}, 0, 0, 0
for c in copies:
    mark = marks.get(c["id"])
    if mark is None:
        print("FAIL the overlay says nothing of the %s's copy of %s" % (c["node"], c["summary"]))
        continue
    on = {r["interface"] for r in mark["recorded"]}
    if c["protocol"] == "diameter":
        cx += 1
        if on or not mark.get("reason"):
            print("FAIL the %s's copy of %s is in a file on %s, or has no reason: %s" % (c["node"], c["summary"], sorted(on), mark))
        continue
    if c["node"] == "mmtel" or (c["node"] == "scscf" and {host(c["src"]), host(c["dst"])} & mmtel):
        isc += 1
        if on:
            print("FAIL the %s's copy of %s, %s -> %s, on ISC is in a file on %s" % (c["node"], c["summary"], c["src"], c["dst"], sorted(on)))
        continue
    if on:
        recorded += 1
        if c["node"] in interfaces:
            interfaces[c["node"]] |= on
        else:
            print("FAIL the %s, which records no trace, has its copy of %s in a file" % (c["node"], c["summary"]))
if interfaces["pcscf"] != {"Gm", "Mw"} or interfaces["scscf"] != {"Mw"}:
    print("FAIL the copies are in the files on %s at the P-CSCF and %s at the S-CSCF, want Gm and Mw, and Mw" % (sorted(interfaces["pcscf"]), sorted(interfaces["scscf"])))
else:
    print("ok   %d of the %d copies of UE 1's call are in %d trace files: the P-CSCF's on Gm and Mw, the S-CSCF's on Mw" % (recorded, len(copies), len(overlay["files"])))
if cx and isc:
    print("ok   none of the %d copies on Cx and the %d on ISC is in a file" % (cx, isc))
else:
    print("FAIL the ladder of UE 1's call has %d copies on Cx and %d on ISC, so the check looks for nothing" % (cx, isc))
PY
}
if [ -z "$invite1" ] || [ -z "$invite2" ] || ! lab_overlay "$invite1" "$out/lab-overlay-ue1.json" ||
	! lab_overlay "$invite2" "$out/lab-overlay-ue2.json"; then
	echo "FAIL the Lab did not answer the overlay of the calls ${invite1:-(UE 1 logged no INVITE)} and ${invite2:-(UE 2 logged no INVITE)}"
	fail=1
else
	for check in "$out/lab-overlay-ue1.json target" "$out/lab-overlay-ue2.json other"; do
		# shellcheck disable=SC2086 # the file and the mode, two words
		result="$(overlay_check $check)" || result="FAIL the overlay in ${check% *} could not be read"
		echo "$result"
		grep -q '^FAIL' <<<"$result" && fail=1
	done
fi

echo "deactivate the job"
answer="$(oam_request POST "/oam/v1/trace-jobs/$ref/deactivate" '{"operator":"e2e"}')" || true
body <<<"$answer" >"$out/job-deactivated.json"
state="$("$python" -c 'import json, sys; print(json.load(sys.stdin).get("state", ""))' <"$out/job-deactivated.json" 2>/dev/null || true)"
deactivated="$(job_nodes deactivation <"$out/job-deactivated.json" 2>/dev/null || true)"
if [ "$(oam_status <<<"$answer")" = 200 ] && [ "$state" = DEACTIVATED ] && all_ok "$want_nodes" "$deactivated"; then
	echo "ok   the job is DEACTIVATED, and every node deactivated its Trace Session"
else
	echo "FAIL the deactivation: $(oam_status <<<"$answer") $state"
	echo "$deactivated" | sed 's/^/     /'
	fail=1
fi

echo "UE 1 calls UE 2 again, after the deactivation"
answer_call ims-practice-trace-ue2-again ue2 "${ue2[@]}"
if call "$out/ue1-call-after.log" ue tel:+12025550102 && [ "$(ended ims-practice-trace-ue2-again)" = 0 ]; then
	echo "ok   UE 1 called UE 2 again, which answered"
else
	echo "FAIL UE 1's call after the deactivation: $(grep -E '"msg":"(call progress|ue failed)"' "$out/ue1-call-after.log" | tail -n 2)"
	fail=1
fi
rm -f e2e-out/ims-practice-trace-ue2-again.log
# A file of this call would have come within files_within.
sleep "$files_within"
fetch_files "$out/final"
if [ "${#names[@]}" -eq "$want_count" ] && cmp -s "$out/files.txt" "$out/final/files.txt"; then
	echo "ok   $files_within s after the call, the TCE holds the same $want_count files"
else
	echo "FAIL the files changed after the deactivation, or are not the $want_count of UE 1's call (< before, > now):"
	diff "$out/files.txt" "$out/final/files.txt" | sed 's/^/     /' || true
	fail=1
fi

# Nothing of UE 2's call is in a file: no Call-ID that UE 2 or UE 3
# logged for it, and none of a SIP message that names UE 3, such as the
# legs that the MMTel AS made for the call. The check reads the files
# that the TCE holds once a file of that call would have come.
while [ "$SECONDS" -lt "$leak_visible" ]; do sleep 1; done
others="$(
	call_ids "$out/ue2-call.log"
	call_ids "$out/ue3-answer.log"
	tshark_fields 'sip contains "+12025550103"' sip.Call-ID
)" || others=""
others="$(sort -u <<<"$others" | awk NF)"
if ! in_files="$(call_ids_in "$out/final")"; then
	echo "FAIL the messages of the files could not be read in $out/final/messages"
	fail=1
fi
leaked="$(comm -12 <(echo "$others") <(sort -u <<<"$in_files"))"
if [ -z "$others" ]; then
	echo "FAIL the Call-IDs of UE 2's call to UE 3 are unknown: no UE logged one, and no SIP frame names UE 3"
	fail=1
elif [ -z "$in_files" ]; then
	echo "FAIL the files of the job hold no Call-ID at all, so nothing can be told of UE 2's call"
	fail=1
elif [ -n "$leaked" ]; then
	echo "FAIL the files hold Call-IDs of UE 2's call to UE 3, which does not involve the target: $(tr '\n' ' ' <<<"$leaked")"
	fail=1
else
	echo "ok   none of the $(wc -l <<<"$others" | tr -d ' ') Call-IDs of UE 2's call to UE 3 is in a file, $files_within s after that call"
fi

same_nodes

# The capture: the OAM activates the Trace Session on the P-CSCF and the
# S-CSCF over their maintenance API, port 8085, which not every
# Wireshark decodes as HTTP, so the checks read the bytes of the
# requests; UE 1's
# call; the file of the call, which the P-CSCF sends T4 after the 200 OK
# to the BYE, over FTP; and the deactivation.
await "the 200 OK to UE 1's last deregistration" "sip.Status-Code == 200 && sip.CSeq.method == \"REGISTER\" && sip.CSeq.seq == 3 && ip.src == $pcscf && ip.dst == $ue1ip" 2
maintenance="tcp.dstport == 8085 && ip.src == $oam"
echo "the trace in the capture"
mark
expect "PUT of the Trace Session OAM -> S-CSCF" "$maintenance && ip.dst == $scscf && tcp contains \"PUT /maintenance/v1/functions/scscf/trace-sessions/$ref \""
put_scscf="$last"
back
expect "PUT of the Trace Session OAM -> P-CSCF" "$maintenance && ip.dst == $pcscf && tcp contains \"PUT /maintenance/v1/functions/pcscf/trace-sessions/$ref \""
[ "$put_scscf" -le "$last" ] || last="$put_scscf"
expect "INVITE UE 1 -> P-CSCF" "sip.Method == \"INVITE\" && ip.src == $ue1ip && ip.dst == $pcscf"
call1="$(field sip.Call-ID)"
if [ -z "$call1" ]; then
	echo "FAIL no INVITE of UE 1 in the capture, so the checks of its call look for nothing"
	fail=1
fi
expect "BYE UE 1 -> P-CSCF" "sip.Method == \"BYE\" && sip.Call-ID == \"$call1\" && ip.src == $ue1ip"
expect "200 OK to the BYE P-CSCF -> UE 1" "sip.Status-Code == 200 && sip.CSeq.method == \"BYE\" && sip.Call-ID == \"$call1\" && ip.dst == $ue1ip"
bye_ok="$(field frame.time_epoch)"
call_file="$( { grep -l -F "${call1:-no Call-ID}" "$out"/messages/*PCSCF*.json 2>/dev/null || true; } | first_line)"
call_file="$(basename "${call_file%.json}")"
if [ -z "$call_file" ]; then
	echo "FAIL no file of the P-CSCF in $out/messages holds the Call-ID ${call1:-(none)} of UE 1's call"
	fail=1
fi
expect "STOR of the file of the call P-CSCF -> TCE" "ftp.request.command == \"STOR\" && ftp.request.arg == \"$call_file\" && ip.src == $pcscf && ip.dst == $tce"
stor="$(field frame.time_epoch)"
stream="$(field tcp.stream)"
expect "226 TCE -> P-CSCF: the TCE has the file" "ftp.response.code == 226 && ip.src == $tce && tcp.stream == ${stream:-0}"
mark
expect "DELETE of the Trace Session OAM -> S-CSCF" "$maintenance && ip.dst == $scscf && tcp contains \"DELETE /maintenance/v1/functions/scscf/trace-sessions/$ref \""
back
expect "DELETE of the Trace Session OAM -> P-CSCF" "$maintenance && ip.dst == $pcscf && tcp contains \"DELETE /maintenance/v1/functions/pcscf/trace-sessions/$ref \""
# T4 after the 200 OK to the BYE the recording ends; only then does a
# node send its file.
if [ -n "$stor" ] && [ -n "$bye_ok" ] && "$python" -c 'import sys; sys.exit(0 if float(sys.argv[2]) - float(sys.argv[1]) >= 5 else 1)' "$bye_ok" "$stor"; then
	echo "ok   the P-CSCF sent the file $("$python" -c 'import sys; print("%.1f" % (float(sys.argv[2]) - float(sys.argv[1])))' "$bye_ok" "$stor") s after the 200 OK to the BYE, T4 or more"
else
	echo "FAIL the P-CSCF sent the file of the call before T4 had passed since the 200 OK to the BYE"
	fail=1
fi

# Every file came over FTP once its sender had logged in, on a control
# connection to port 21 that ends the STOR with 226, and on a data
# connection to a port of 30000 to 30009 that the TCE named in its
# reply to EPSV. And no STOR names a file that the TCE does not list.
for name in "${names[@]}"; do
	case "$name" in
	*-PCSCF.*) from="$pcscf" ;;
	*) from="$scscf" ;;
	esac
	stream="$(tshark_fields "ftp.request.command == \"STOR\" && ftp.request.arg == \"$name\" && ip.src == $from && ip.dst == $tce" tcp.stream | first_line)" || stream=""
	# Each count must come out as the number that holds: a count that
	# tshark could not make is empty, and fails the test as well.
	if [ -z "$stream" ]; then
		echo "FAIL no STOR of $name in the capture"
		fail=1
	elif [ "$(count "ftp.response.code == 226 && tcp.stream == $stream && ip.src == $tce")" -eq 1 ] &&
		[ "$(count "ftp.request.command == \"PASS\" && tcp.stream == $stream")" -eq 1 ] &&
		[ "$(count "ftp.response.code == 229 && tcp.stream == $stream && ip.src == $tce")" -eq 1 ] &&
		[ "$(count "ftp-data.command == \"STOR $name\" && ip.src == $from && ip.dst == $tce && tcp.dstport >= 30000 && tcp.dstport <= 30009")" -ge 1 ]; then
		:
	else
		echo "FAIL the upload of $name: no login, no reply 229 to EPSV, no 226, or no data connection"
		fail=1
	fi
done
stored="$(tshark_fields 'ftp.request.command == "STOR"' ftp.request.arg | sort -u)" || stored=""
if [ -n "$stored" ] && [ "$(wc -l <"$out/final/files.txt")" -eq "$want_count" ] && [ "$stored" = "$(sort "$out/final/files.txt")" ]; then
	echo "ok   each of the $want_count files went over FTP to the TCE, which answered 226, and no other file did"
else
	echo "FAIL the files sent over FTP are not those of the TCE (< in the TCE, > in a STOR):"
	diff <(sort "$out/final/files.txt") <(echo "$stored") | sed 's/^/     /' || true
	fail=1
fi

# No FTP reply refused a login or a file, and the OAM and the Lab read
# the files of the job from the TCE over HTTP: the two rows of the
# guide's table of filters that the checks above do not read already.
none "FTP replies that refuse a login or a file" 'ftp.response.code >= 400'
if [ "$(count "http.request.method == \"GET\" && http.request.uri contains \"/tce/v1/trace-sessions/$ref/files\" && ip.src == $oam && ip.dst == $tce")" -ge 1 ]; then
	echo "ok   the OAM read the files of the job from the TCE over HTTP"
else
	echo "FAIL no HTTP request of the OAM for the files of $ref at the TCE in the capture"
	fail=1
fi
if [ "$(count "http.request.method == \"GET\" && http.request.uri contains \"/tce/v1/trace-sessions/$ref/files/\" && ip.src == $lab && ip.dst == $tce")" -ge 1 ]; then
	echo "ok   the Lab read the trace files from the TCE over HTTP"
else
	echo "FAIL no HTTP request of the Lab for a file of $ref at the TCE in the capture"
	fail=1
fi

# Every display filter that the guide shows its readers finds something
# in this capture, but the one that must find nothing.
guide_filters docs/guide/en/trace.md

if [ "$fail" -ne 0 ]; then
	docker compose logs --no-color pcscf scscf tce oam | grep -E '"level":"(WARN|ERROR)"' | tail -n 40
fi
exit "$fail"
