#!/usr/bin/env bash
# End-to-end check: a subscriber trace records the calls of its target
# and of nobody else. The OAM activates a trace job for UE 1 on every
# S-CSCF and P-CSCF of its inventory. UE 1 registers, calls UE 2 and
# deregisters; UE 2 then calls UE 3, a call that does not involve UE 1.
# The S-CSCF and the P-CSCF send what they recorded to the TCE over FTP,
# one TS 32.423 file per Trace Recording Session, and the checks read
# the files through the OAM API: exactly the files that one call of
# UE 1 makes in this deployment, from the P-CSCF on Gm and Mw, from the
# S-CSCF on Mw, with no Cx, Rx or ISC, and no message of UE 2's call.
# After the OAM deactivates the job, a call of UE 1 adds no file. The
# capture shows the activation, the call, the upload of the files over
# FTP and the deactivation, and the HEP copies of UE 2's call that the
# trace left out.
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

wait_for_open() {
	local service="$1"
	# Up to two minutes: a node that tried before the HSS listened
	# tries again after Tc, 30 s (RFC 6733 2.1).
	for _ in $(seq 1 120); do
		if grep -q '"to":"I-Open (OKAY)"' <<<"$(docker compose logs --no-color "$service" 2>/dev/null)"; then
			return 0
		fi
		sleep 1
	done
	echo "FAIL $service never opened its Diameter connection" >&2
	exit 1
}
wait_for_open icscf
wait_for_open scscf
wait_for_open mmtel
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
' | sort)"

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
answer="$(oam_request POST /oam/v1/trace-jobs "$request")"
if [ "$(oam_status <<<"$answer")" != 201 ]; then
	echo "FAIL the OAM did not make the job: $(tail -n 1 <<<"$answer")"
	exit 1
fi
body <<<"$answer" >"$out/job.json"
ref="$("$python" -c 'import json, sys; print(json.load(sys.stdin)["trace_reference"])' <"$out/job.json")"
echo "ok   the OAM made the job $ref"
activated="$(job_nodes activation <"$out/job.json")"
if [ -n "$want_nodes" ] && all_ok "$want_nodes" "$activated"; then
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
	grep '"msg":"sip message"' "$1" | grep '"direction":"send"' | grep "\"method\":\"$2\"" |
		grep -o '"call_id":"[^"]*"' | cut -d'"' -f4 | first_line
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
# and for the CI artifact. The requests go through "docker compose
# exec", which reads the input of the script, so the names are read
# into an array first.
oam_request GET "/oam/v1/trace-jobs/$ref/files" | body >"$out/files.json"
"$python" -c '
import json, sys
for f in json.load(sys.stdin)["files"]:
    print(f["file_name"])
' <"$out/files.json" >"$out/files.txt"
mapfile -t names <"$out/files.txt"
mkdir -p "$out/messages"
for name in "${names[@]}"; do
	oam_request GET "/oam/v1/trace-jobs/$ref/files/$name/messages" | body >"$out/messages/$name.json"
	oam_request GET "/oam/v1/trace-jobs/$ref/files/$name" | body >"$out/$name.xml"
done

pcap="$(docker compose exec -T capture sh -c 'ls -t /captures/ims-*.pcap | head -n 1' | tr -d '\r')"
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
	*) echo "$1" ;;
	esac
}
: >"$out/call-ids.txt"
for id in $("$python" -c '
import json, pathlib, re, sys
ids = set()
for path in pathlib.Path(sys.argv[1]).glob("*.json"):
    for message in json.loads(path.read_text())["messages"]:
        m = re.search(r"^(?:Call-ID|i)[ \t]*:[ \t]*(\S+)", message["sip"], re.M | re.I)
        if m:
            ids.add(m.group(1))
print("\n".join(sorted(ids)))
' "$out/messages"); do
	echo "$id $(node_of "$(tshark_fields "sip.Call-ID == \"$id\"" ip.src | first_line)")" >>"$out/call-ids.txt"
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
# - no message to or from the HSS (Cx), the PCRF of the EPC stub (Rx),
#   the MMTel AS or the IP-SM-GW (ISC): the files hold the interfaces of
#   TS 32.422 5.5 alone;
# - interfaces Gm and Mw at the P-CSCF, Mw alone at the S-CSCF.
trace_summary() {
	"$python" -c '
import ipaddress, json, pathlib, re, sys

files = json.loads(pathlib.Path(sys.argv[1]).read_text())["files"]
messages = pathlib.Path(sys.argv[2])
nodes = dict(line.split() for line in pathlib.Path(sys.argv[3]).read_text().splitlines() if line)
target = sys.argv[4]
not_recorded = {"172.28.0.10": "the HSS (Cx)", "172.28.0.80": "the PCRF (Rx)",
                "172.28.0.75": "the MMTel AS (ISC)", "172.28.0.70": "the IP-SM-GW (ISC)"}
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
        print("FAIL %s: interfaces %s" % (name, ",".join(sorted(interfaces))))
    cseq = header(msgs[0]["sip"], "CSeq").split()
    lines.append("%s %s %s CSeq=%s call-id-of=%s interfaces=%s" % (
        f["sender_type"], f["sender_name"], cseq[1], cseq[0],
        nodes.get(ids.pop(), "unknown"), ",".join(sorted(interfaces))))
print("\n".join(sorted(lines)))
' "$out/files.json" "$out/messages" "$out/call-ids.txt" "$number"
}
summary="$(trace_summary)"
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
grep -q '^PCSCF .* interfaces=Gm,Mw$' <<<"$files" && grep -q '^SCSCF .* interfaces=Mw$' <<<"$files" &&
	echo "ok   the P-CSCF recorded Gm and Mw, the S-CSCF Mw alone, and no file holds Cx, Rx or ISC"
grep -q 'which is no address of a host' <<<"$summary" ||
	echo "ok   every end of every message is the address and port of a host"

# Nothing of UE 2's call is in a file: no Call-ID that UE 2 or UE 3
# logged for it, and none of a SIP message that names UE 3, such as the
# legs that the MMTel AS made for the call.
others="$(
	call_ids "$out/ue2-call.log"
	call_ids "$out/ue3-answer.log"
	tshark_fields 'sip contains "+12025550103"' sip.Call-ID
)"
others="$(sort -u <<<"$others" | awk NF)"
in_files="$(cut -d' ' -f1 "$out/call-ids.txt")"
leaked="$(comm -12 <(echo "$others") <(sort -u <<<"$in_files"))"
if [ -n "$others" ] && [ -z "$leaked" ]; then
	echo "ok   none of the $(wc -l <<<"$others" | tr -d ' ') Call-IDs of UE 2's call to UE 3 is in a file"
else
	echo "FAIL Call-IDs of UE 2's call are in the files: ${leaked:-no Call-ID of that call found}"
	fail=1
fi
# The HEP copies hold every message of every node, UE 2's call too: the
# lab chooses nothing, the trace does. Wireshark has no HEP dissector,
# so the check reads the bytes of the copies to the lab.
invite2="$(call_id_of "$out/ue2-call.log" INVITE)"
if [ -n "$invite2" ] && [ "$(count "udp.dstport == 9060 && udp contains \"$invite2\"")" -gt 0 ]; then
	echo "ok   the HEP copies in the capture hold UE 2's call, $invite2, which no file holds"
else
	echo "FAIL no HEP copy of UE 2's call in the capture: ${invite2:-UE 2 logged no INVITE}"
	fail=1
fi

echo "deactivate the job"
answer="$(oam_request POST "/oam/v1/trace-jobs/$ref/deactivate" '{"operator":"e2e"}')"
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
if [ "$(file_names)" = "$(cat "$out/files.txt")" ]; then
	echo "ok   $files_within s after the call, the TCE holds the same $want_count files"
else
	echo "FAIL the files changed after the deactivation (< before, > now):"
	diff "$out/files.txt" <(file_names) | sed 's/^/     /' || true
	fail=1
fi

same_nodes

# The capture: the OAM activates the Trace Session on the P-CSCF and the
# S-CSCF over their maintenance API, port 8085, which Wireshark does not
# decode as HTTP, so the checks read the bytes of the requests; UE 1's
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
expect "BYE UE 1 -> P-CSCF" "sip.Method == \"BYE\" && sip.Call-ID == \"$call1\" && ip.src == $ue1ip"
expect "200 OK to the BYE P-CSCF -> UE 1" "sip.Status-Code == 200 && sip.CSeq.method == \"BYE\" && sip.Call-ID == \"$call1\" && ip.dst == $ue1ip"
bye_ok="$(field frame.time_epoch)"
call_file="$(grep -l "$call1" "$out"/messages/*PCSCF*.json 2>/dev/null | first_line)"
call_file="$(basename "${call_file%.json}")"
expect "STOR of the file of the call P-CSCF -> TCE" "ftp.request.command == \"STOR\" && ftp.request.arg == \"$call_file\" && ip.src == $pcscf && ip.dst == $tce"
stor="$(field frame.time_epoch)"
stream="$(field tcp.stream)"
expect "226 TCE -> P-CSCF: the TCE has the file" "ftp.response.code == 226 && ip.src == $tce && tcp.stream == ${stream:-0}"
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
	stream="$(tshark_fields "ftp.request.command == \"STOR\" && ftp.request.arg == \"$name\" && ip.src == $from && ip.dst == $tce" tcp.stream | first_line)"
	if [ -z "$stream" ]; then
		echo "FAIL no STOR of $name in the capture"
		fail=1
	elif [ "$(count "ftp.response.code == 226 && tcp.stream == $stream && ip.src == $tce")" -ne 1 ] ||
		[ "$(count "ftp.request.command == \"PASS\" && tcp.stream == $stream")" -ne 1 ] ||
		[ "$(count "ftp-data.command == \"STOR $name\" && ip.src == $from && ip.dst == $tce && tcp.dstport >= 30000 && tcp.dstport <= 30009")" -eq 0 ]; then
		echo "FAIL the upload of $name: no login, no 226, or no data connection"
		fail=1
	fi
done
stored="$(tshark_fields 'ftp.request.command == "STOR"' ftp.request.arg | sort -u)"
if [ "$stored" = "$(sort "$out/files.txt")" ]; then
	echo "ok   each of the $want_count files went over FTP to the TCE, which answered 226, and no other file did"
else
	echo "FAIL the files sent over FTP are not those of the TCE (< in the TCE, > in a STOR):"
	diff <(sort "$out/files.txt") <(echo "$stored") | sed 's/^/     /' || true
	fail=1
fi

# Every display filter that the guide shows its readers finds something
# in this capture, but the one that must find nothing.
guide_filters docs/guide/en/trace.md

if [ "$fail" -ne 0 ]; then
	docker compose logs --no-color pcscf scscf tce oam | grep -E '"level":"(WARN|ERROR)"' | tail -n 40
fi
exit "$fail"
