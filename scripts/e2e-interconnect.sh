#!/usr/bin/env bash
# End-to-end check: two IMS networks joined by their IBCFs and TrGWs,
# and by their Diameter Edge Agents (DEAs) (deploy/interconnect).
# Network A is compose.yaml, network B the peer network of
# deploy/interconnect/compose.yaml. A UE of each network registers; UE
# A1 calls UE B1 by number, and UE B1 calls UE A2. UE A1 sends UE B1 a
# short message, and UE B1 answers UE A1 with one, each with a status
# report that says it arrived: the SC of the sender's network asks the
# HSS of the recipient's network over S6c and hands the short message to
# its IP-SM-GW over SGd, both through the two DEAs. Then UE B1 takes no
# short message for a while: the one that UE A1 sends waits at the SC
# of network A, and reaches UE B1 once it registers again. Then the
# mismatch scenarios switch the interconnect profiles: a mismatch
# fails with the status it should, and the adjusted profile passes. UE
# A1 merges its calls with UE B1 and UE A2 into a conference, which
# brings UE B1 in with a Replaces that each IBCF maps to the dialog of
# its other side; UE B1 leaves and comes back with an INVITE to the
# conference URI. A host on the link that belongs to no peer sends
# IBCF-A requests, which get no answer and do not get into network A,
# and hosts on the link that are not DEA-B send DEA-A CERs, which DEA-A
# refuses with DIAMETER_UNKNOWN_PEER.
# Last, the captures of
# the three bridges are read: each IBCF is a B2BUA, so the INVITEs on
# either side of it have Call-IDs of their own; the Diameter of the
# short messages crosses between the two DEAs alone; the conference URI
# that reaches network B names no node; network B's capture and the
# link's hold no address of network A, in Diameter too, and no node name
# and no identity made from an IMSI of network A in SIP; and network A's
# capture holds no address of network B, and no node name of network B
# in SIP. The DEAs pass the Diameter names of the nodes behind them on as
# they are, so the node names are looked for in SIP and SDP alone. Every
# node of both networks and of the
# link must keep its container, apart from the IBCF that a mismatch
# scenario starts again with another agreement: that IBCF gets a new
# container each time, and no other node changes with it.
#
# The script builds the images, as the other e2e scripts do. With
# IMS_IMAGE and CAPTURE_IMAGE it builds none and uses those images
# instead, tagged as compose.yaml names them. E2E_KEEP=1 leaves the
# networks up afterwards; otherwise they are taken down, and the pcaps
# stay in captures/, captures/b/ and captures/nni/.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/e2e-lib.sh
export MSYS_NO_PATHCONV=1
# Use the project's own builder when it exists, so the build
# cache stays separate from other projects. CI has no such builder.
if docker buildx inspect ims-practice >/dev/null 2>&1; then
	export BUILDX_BUILDER=ims-practice
fi

project=ims-practice-interconnect
# Both networks and the link are one Compose project. It is named in the
# environment rather than in flags, so that the "docker compose" of
# scripts/e2e-lib.sh finds its nodes too.
export COMPOSE_PROJECT_NAME="$project" COMPOSE_FILE=compose.yaml:deploy/interconnect/compose.yaml COMPOSE_PATH_SEPARATOR=:
c() { docker compose "$@"; }
# The default agreements; the scenarios below change them one at a time.
export IBCF_A_PROFILE=network-b.yaml IBCF_B_PROFILE=network-a.yaml

tagged=()
# The hosts of the link that send DEA-A a CER (cer_host below).
cer_hosts=()
build=(--build)
if [ -n "${IMS_IMAGE:-}" ] && [ -n "${CAPTURE_IMAGE:-}" ]; then
	for pair in "$IMS_IMAGE ims-practice/ims:dev" "$CAPTURE_IMAGE ims-practice/capture:dev"; do
		read -r image name <<<"$pair"
		if ! docker image inspect "$image" >/dev/null 2>&1; then
			echo "FAIL there is no image $image" >&2
			exit 2
		fi
		if [ "$image" != "$name" ]; then
			docker tag "$image" "$name"
			tagged+=("$name")
		fi
	done
	build=()
fi

# docker rm -f, docker stop and docker image rm fail on a container or
# an image that is gone already, which is no error here, hence their
# "|| true" in this script.
cleanup() {
	docker rm -f "${project}-ue-b1" "${project}-ue-a1" "${project}-ue-a2" >/dev/null 2>&1 || true
	for name in "${cer_hosts[@]}"; do
		docker rm -f "${project}-$name" >/dev/null 2>&1 || true
	done
	if [ "${E2E_KEEP:-0}" != 1 ]; then
		c --profile ue down -v --remove-orphans >/dev/null 2>&1 || true
		for name in "${tagged[@]}"; do
			docker image rm "$name" >/dev/null 2>&1 || true
		done
	fi
}
trap cleanup EXIT

c up -d "${build[@]}"

# wait_for_open waits for service to open its Diameter connection to
# peer, a Diameter identity.
wait_for_open() {
	local service="$1" peer="$2" i
	# Up to two minutes: a node that tried before its peer listened
	# tries again after Tc, 30 s (RFC 6733 2.1).
	for i in $(seq 1 120); do
		if grep -q "\"peer\":\"$peer\".*\"to\":\"I-Open (OKAY)\"" <<<"$(c logs --no-color "$service" 2>/dev/null)"; then
			return 0
		fi
		sleep 1
	done
	echo "FAIL $service never opened its Diameter connection to $peer" >&2
	exit 1
}
hss_a_host=hss.ims.mnc001.mcc001.3gppnetwork.org
hss_b_host=hss.ims.mnc002.mcc001.3gppnetwork.org
sc_a_host=sc.ims.mnc001.mcc001.3gppnetwork.org
sc_b_host=sc.ims.mnc002.mcc001.3gppnetwork.org
dea_a_host=dea.epc.mnc001.mcc001.3gppnetwork.org
dea_b_host=dea.epc.mnc002.mcc001.3gppnetwork.org
for pair in "icscf $hss_a_host" "scscf $hss_a_host" "sc $hss_a_host" "sc $dea_a_host" \
	"ipsmgw $hss_a_host" "ipsmgw $sc_a_host" "ipsmgw $dea_a_host" "dea-a $hss_a_host" "dea-a $dea_b_host" \
	"icscf-b $hss_b_host" "scscf-b $hss_b_host" "sc-b $hss_b_host" "sc-b $dea_b_host" \
	"ipsmgw-b $hss_b_host" "ipsmgw-b $sc_b_host" "ipsmgw-b $dea_b_host" "dea-b $hss_b_host" "dea-b $dea_a_host"; do
	read -r service peer <<<"$pair"
	wait_for_open "$service" "$peer"
done
# wait_ibcf waits for the IBCF of service to log that it is ready, since
# the time since.
wait_ibcf() {
	local service="$1" since="$2" i
	for i in $(seq 1 30); do
		if grep -q '"msg":"IBCF ready"' <<<"$(c logs --no-color --since "$since" "$service" 2>/dev/null)"; then
			return 0
		fi
		sleep 1
	done
	echo "FAIL $service did not start" >&2
	exit 1
}
wait_ibcf ibcf-a 1970-01-01T00:00:00Z
wait_ibcf ibcf-b 1970-01-01T00:00:00Z

# The UEs of network B are subscribers 1 and 2 of
# deploy/interconnect/b/hss.yaml, behind network B's P-CSCF.
network_b=(--domain ims.mnc002.mcc001.3gppnetwork.org
	--pcscf 172.28.1.40:5060 --pcscf-uri sip:pcscf.ims.mnc002.mcc001.3gppnetwork.org:5060)
# Only "ue sms" has -sc: the SC that UE B1's short messages go to.
sc_b=(--sc +12025550150)
ue_b1=("${network_b[@]}" --impi 001020000000001@ims.mnc002.mcc001.3gppnetwork.org
	--impu sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org --password test-password-b1)
ue_a2=(--impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org
	--impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org --password test-password-2)
gsm_text='Hello UE-B1, this is UE-A1 in another network.'
gsm_text_back='Hello UE-A1, this is UE-B1 answering.'
away_text='Are you back yet, UE-B1?'
local_number='sip:2025550151;phone-context=+1@ims.mnc002.mcc001.3gppnetwork.org;user=phone'
rm -f captures/interconnect-a1-sent.raw captures/interconnect-b1-received.raw
mkdir -p e2e-out
fail=0
remember_nodes
# Every node of the default profile must be among those remembered:
# those of network A, of network B and of the link.
running="$(c ps --services | sort)"
not_running="$(comm -23 <(c config --services | sort) <(echo "$running"))"
if [ -z "$not_running" ]; then
	echo "ok   remembered the $(grep -c . <<<"$running") nodes of both networks and the link"
else
	echo "FAIL nodes that do not run: ${not_running//$'\n'/ }"
	fail=1
fi

# answer_b1 has UE B1 wait in the background for one call; the flags go
# before those of the call.
answer_b1() {
	docker rm -f "${project}-ue-b1" >/dev/null 2>&1 || true
	c run --no-deps -d --name "${project}-ue-b1" ue-b1 answer "${ue_b1[@]}" --ring 1s --tone 4s "$@" >/dev/null
	wait_log "${project}-ue-b1" '"msg":"waiting for a call"' || fail=1
}
# call_status calls uri from UE A1 and prints the status it ended with:
# 200 for a call that was answered and ended.
call_status() {
	local out
	if out="$(c run --no-deps --rm ue call --tone 2s "$@" 2>&1)" && grep -q '"msg":"call ended"' <<<"$out"; then
		echo 200
		return
	fi
	grep -o '"call failed: [0-9]*' <<<"$out" | grep -o '[0-9]*$' || echo none
}
# use_profile starts the IBCF of service with the agreement in profile.
# Compose makes a new container for it, as one of its volumes changed:
# the one node that the script recreates on purpose. renew_node checks
# that no other node changed with it.
use_profile() {
	local service="$1" profile="$2" since
	echo "$service takes the agreement $profile"
	since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
	if [ "$service" = ibcf-a ]; then
		IBCF_A_PROFILE="$profile" c up -d --no-deps ibcf-a >/dev/null 2>&1
	else
		IBCF_B_PROFILE="$profile" c up -d --no-deps ibcf-b >/dev/null 2>&1
	fi
	wait_ibcf "$service" "$since"
	renew_node "$service"
}

echo "call from network A to network B"
answer_b1 --received-out /captures/interconnect-b1-received.raw
if c run --no-deps --rm ue call --tone 3s --sent-out /captures/interconnect-a1-sent.raw tel:+12025550151 >/dev/null 2>&1; then
	echo "ok   UE A1 called UE B1 by number"
else
	echo "FAIL UE A1 to UE B1"
	fail=1
fi
if [ "$(timeout 60 docker wait "${project}-ue-b1")" = "0" ]; then
	echo "ok   UE B1 answered and the call ended"
else
	echo "FAIL UE B1"
	docker logs "${project}-ue-b1" 2>&1 | tail -n 20
	fail=1
fi
sent="$(od -An -v -tx1 captures/interconnect-a1-sent.raw 2>/dev/null | tr -d ' \n')"
received="$(od -An -v -tx1 captures/interconnect-b1-received.raw 2>/dev/null | tr -d ' \n')"
if [ -n "$sent" ] && [ "$sent" = "$received" ]; then
	echo "ok   UE B1 received the ${#sent} hex digits of PCMU that UE A1 sent, through both TrGWs"
else
	echo "FAIL payloads differ: sent ${#sent}, received ${#received} hex digits"
	fail=1
fi

echo "call from network B to network A"
docker rm -f "${project}-ue-a2" >/dev/null 2>&1 || true
c run --no-deps -d --name "${project}-ue-a2" ue2 answer "${ue_a2[@]}" --ring 1s --tone 4s >/dev/null
wait_log "${project}-ue-a2" '"msg":"waiting for a call"' || fail=1
if c run --no-deps --rm ue-b1 call "${ue_b1[@]}" --tone 3s tel:+12025550102 >/dev/null 2>&1 &&
	[ "$(timeout 60 docker wait "${project}-ue-a2")" = "0" ]; then
	echo "ok   UE B1 called UE A2 by number, and UE A2 answered"
else
	echo "FAIL UE B1 to UE A2"
	docker logs "${project}-ue-a2" 2>&1 | tail -n 20
	fail=1
fi
docker rm -f "${project}-ue-a2" >/dev/null 2>&1 || true

# sms_registered SERVICE MSISDN SINCE: the IP-SM-GW of SERVICE has
# logged, since the time SINCE, that it registered itself in the HSS for
# MSISDN.
sms_registered() {
	grep -q "\"msg\":\"SMS registration sent to the HSS\".*\"msisdn\":\"$2\"" <<<"$(c logs --no-color --since "$3" "$1" 2>/dev/null)"
}
# wait_sms_registration SERVICE MSISDN SINCE waits up to 30 s for that.
# The IP-SM-GW registers itself for a user after the third-party
# REGISTER, the Sh read of the IMSI and the reg event NOTIFY that says
# the UE takes short messages over IP (TS 24.341 5.3.3.2), a moment
# after the UE has logged its registration. Until then the HSS has no
# IP-SM-GW to forward the routing query of an SC to, and answers it
# DIAMETER_ERROR_ABSENT_USER itself.
wait_sms_registration() {
	wait_for 30 sms_registered "$1" "$2" "$3" && return 0
	echo "FAIL $1 did not log within 30 s that it registered itself in the HSS for $2"
	return 1
}

echo "short message from network A to network B"
docker rm -f "${project}-ue-b1" >/dev/null 2>&1 || true
since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
c run --no-deps -d --name "${project}-ue-b1" ue-b1 register "${ue_b1[@]}" >/dev/null
wait_log "${project}-ue-b1" '"msg":"registered"' || fail=1
wait_sms_registration ipsmgw-b 12025550151 "$since" || fail=1
# TP-ST 0: the short message reached UE B1 (TS 23.040 9.2.3.15). The TFA
# of the IP-SM-GW of network B comes back through the DEAs once UE B1
# has sent its delivery report.
if out="$(c run --no-deps --rm ue sms --status-report +12025550151 "$gsm_text" 2>&1)" &&
	grep -q '"msg":"status report".*"status":0,' <<<"$out"; then
	echo "ok   UE A1 sent UE B1 a short message, and the status report says UE B1 received it"
else
	echo "FAIL UE A1 to UE B1"
	# grep finds nothing when the UE logged none of these lines.
	grep -E '"msg":"(sms sent|submit report|status report|ue failed)"' <<<"$out" || true
	fail=1
fi
if wait_log "${project}-ue-b1" "\"msg\":\"sms received\",.*\"from\":\"+12025550101\",\"text\":\"$gsm_text\"" &&
	wait_log "${project}-ue-b1" '"msg":"delivery report sent"'; then
	echo "ok   UE B1 received the text from UE A1"
else
	echo "FAIL UE B1 did not receive the text"
	fail=1
fi

echo "short message from network B to network A"
# UE B1 sends from a registration of its own, so that its status report
# has one contact to go to. The registration of the section above ends
# first.
docker stop "${project}-ue-b1" >/dev/null 2>&1 || true
docker rm -f "${project}-ue-b1" "${project}-ue-a1" >/dev/null 2>&1 || true
since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
c run --no-deps -d --name "${project}-ue-a1" ue register >/dev/null
wait_log "${project}-ue-a1" '"msg":"registered"' || fail=1
wait_sms_registration ipsmgw 12025550101 "$since" || fail=1
# TP-ST 0 again: the SC of network B delivered it to network A.
if out="$(c run --no-deps --rm ue-b1 sms "${ue_b1[@]}" "${sc_b[@]}" --status-report +12025550101 "$gsm_text_back" 2>&1)" &&
	grep -q '"msg":"status report".*"status":0,' <<<"$out"; then
	echo "ok   UE B1 sent UE A1 a short message, and the status report says UE A1 received it"
else
	echo "FAIL UE B1 to UE A1"
	# grep finds nothing when the UE logged none of these lines.
	grep -E '"msg":"(sms sent|submit report|status report|ue failed)"' <<<"$out" || true
	fail=1
fi
if wait_log "${project}-ue-a1" "\"msg\":\"sms received\",.*\"from\":\"+12025550151\",\"text\":\"$gsm_text_back\"" &&
	wait_log "${project}-ue-a1" '"msg":"delivery report sent"'; then
	echo "ok   UE A1 received the text from UE B1"
else
	echo "FAIL UE A1 did not receive the text"
	docker logs "${project}-ue-a1" 2>&1 | tail -n 20
	fail=1
fi
docker stop "${project}-ue-a1" >/dev/null 2>&1 || true
docker rm -f "${project}-ue-a1" >/dev/null 2>&1 || true

a1="${project}-ue-a1" a2="${project}-ue-a2" b1="${project}-ue-b1"
# serve NAME SERVICE FLAGS... starts the UE of SERVICE as a phone that
# stays up, with its control API on port 8090 of its container.
serve() {
	local name="$1" service="$2"
	shift 2
	docker rm -f "$name" >/dev/null 2>&1 || true
	c run --no-deps -d --name "$name" "$service" serve -control 0.0.0.0:8090 "$@" >/dev/null
}
# ctl NAME ACTION... is "ue ctl" in the container of the phone NAME. It
# prints the JSON answer of the control API, and fails on an answer
# other than 2xx.
ctl() {
	local name="$1"
	shift
	docker exec "$name" ue ctl "$@"
}
# phone NAME prints "registered|unregistered CALLS USERS" for the phone:
# CALLS is the state of each call on its line, joined by "+", with
# "/held" for a call it holds, or "idle"; USERS is the number of users
# of its conference that are connected. Until the control API answers,
# it prints "unreachable".
phone() {
	ctl "$1" status 2>/dev/null | "$python" -c '
import json, sys
s = json.load(sys.stdin)
calls = "+".join(c["state"] + ("/held" if (c.get("session") or {}).get("held") else "")
                 for c in s.get("calls") or []) or "idle"
users = sum(1 for u in (s.get("conference") or {}).get("users") or [] if u.get("status") == "connected")
print("registered" if s["registered"] else "unregistered", calls, users)
' 2>/dev/null | tr -d '\r' || echo unreachable
}
phone_is() { [ "$(phone "$1")" = "$2" ]; }
# wait_phone NAME STATE waits up to 30 s for phone to print STATE, and
# says what it printed when it does not.
wait_phone() {
	wait_for 30 phone_is "$1" "$2" && return 0
	echo "FAIL ${1#"$project"-} is \"$(phone "$1")\" after 30 s, want \"$2\""
	return 1
}

echo "a short message for UE B1 while it takes none"
# UE B1 stays registered and answers each short message with 480
# (Temporarily Unavailable, RFC 3261 21.4.18). That 480 stands in for
# the one that the network answers for a UE that a short message cannot
# reach: the S-CSCF answers 480 when no contact of the user is left to
# route to (TS 24.229 5.4.3.3 step 10), and the P-CSCF when the contact
# has no registration. The IP-SM-GW sees the same 480 on the wire and
# takes it for an absent subscriber, as from the network. A UE that
# takes the MESSAGE and refuses the short message itself answers with
# an RP-ERROR in its delivery report instead: with RP-Cause 22 that is
# the memory capacity exceeded of scripts/e2e-sms.sh, alerted by the
# UE's notification of memory, and with any other cause an error that
# no alert ends, so neither shows an absent user. The IP-SM-GW of network B answers the TFR with
# DIAMETER_ERROR_ABSENT_USER and reports the absent user to the HSS of
# network B, which keeps the address of the SC of network A; the SC of
# network A reports the same failure through the DEAs, and that HSS
# ignores what it says (TS 23.204 6.5a steps 17 to 19). UE B1 then takes
# short messages again and only registers again: the HSS of network B
# alerts the SC of network A through the DEAs, and the SC delivers (TS
# 23.204 6.5b, TS 23.040 3.2.6 item 2c).
since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
serve "$b1" ue-b1 "${ue_b1[@]}"
wait_phone "$b1" "registered idle 0" || fail=1
wait_sms_registration ipsmgw-b 12025550151 "$since" || fail=1
if ctl "$b1" sms-availability off >/dev/null; then
	echo "ok   UE B1 takes no short message"
else
	echo "FAIL UE B1 did not take sms-availability off"
	fail=1
fi
# No status report is asked for: UE A1 deregisters when "ue sms" ends,
# before the short message is delivered.
if c run --no-deps --rm ue sms +12025550151 "$away_text" >/dev/null 2>&1; then
	echo "ok   the SC of network A took the short message for UE B1"
else
	echo "FAIL the SC of network A did not take the short message for UE B1"
	fail=1
fi
hss_b_logs() { c logs --no-color hss-b 2>/dev/null; }
# The HSS of network B logs the message waiting data of a user each time
# it changes. The change comes from the report of the IP-SM-GW of
# network B; the report of the SC of network A it logs as one whose
# content it ignores.
waits_for_sc_a() {
	grep -q '"msg":"message waiting data".*"service_centres":\["12025550100"\].*"unri":true' <<<"$(hss_b_logs)"
}
ignored_sc_a() {
	grep -q '"msg":"delivery status report of an SMS-GMSC: the HSS ignores what it says, since the IP-SM-GW reports itself".*"origin_host":"sc.ims.mnc001.mcc001.3gppnetwork.org"' <<<"$(hss_b_logs)"
}
if wait_for 60 waits_for_sc_a; then
	echo "ok   the HSS of network B keeps the address of the SC of network A for UE B1, with the unreachable flag"
else
	echo "FAIL the HSS of network B did not keep the address of the SC of network A"
	fail=1
fi
if wait_for 30 ignored_sc_a; then
	echo "ok   the HSS of network B ignored what the SC of network A reported of the same failure"
else
	echo "FAIL the HSS of network B did not log the report of the SC of network A as one it ignores"
	fail=1
fi
# A re-registration and nothing else tells the IP-SM-GW of network B that
# UE B1 is back (TS 23.204 6.5b step 2a).
if ctl "$b1" sms-availability on >/dev/null && ctl "$b1" register >/dev/null; then
	echo "ok   UE B1 takes short messages again, and registered again"
else
	echo "FAIL UE B1 did not take sms-availability on and register"
	fail=1
fi
if wait_log "$b1" "\"msg\":\"sms received\",.*\"from\":\"+12025550101\",\"text\":\"$away_text\""; then
	echo "ok   the alert of the HSS of network B delivered the short message that the SC of network A held"
else
	echo "FAIL the short message held for UE B1 was not delivered after its re-registration"
	fail=1
fi
docker stop "$b1" >/dev/null 2>&1 || true
docker logs "$b1" >"e2e-out/ue-b1-absent.log" 2>&1 || true
docker rm -f "$b1" >/dev/null 2>&1 || true

echo "mismatched profiles"
# 1. Codecs: network B takes AMR-WB alone, UE A1 offers PCMU: 488 from
# IBCF-B. The UE B1 that waits is still waiting afterwards.
answer_b1
use_profile ibcf-b network-a-amr-wb-only.yaml
status="$(call_status tel:+12025550151)"
if [ "$status" = 488 ]; then
	echo "ok   with no common codec the call failed with 488"
else
	echo "FAIL no common codec: $status, want 488"
	fail=1
fi
use_profile ibcf-b network-a.yaml
status="$(call_status tel:+12025550151)"
if [ "$status" = 200 ]; then
	echo "ok   with PCMU in the agreement the call went through"
else
	echo "FAIL with PCMU in the agreement: $status"
	fail=1
fi

# 2. Number format: a local number crosses as it is, and IBCF-B, whose
# agreement has no local numbers, answers 404; made global at IBCF-A,
# the number is found.
answer_b1
use_profile ibcf-a network-b-local-numbers.yaml
status="$(call_status "$local_number")"
if [ "$status" = 404 ]; then
	echo "ok   a local number that crossed as it is failed with 404"
else
	echo "FAIL local number: $status, want 404"
	fail=1
fi
use_profile ibcf-a network-b-global-numbers.yaml
status="$(call_status "$local_number")"
if [ "$status" = 200 ]; then
	echo "ok   the local number made global at IBCF-A went through"
else
	echo "FAIL local number made global: $status"
	fail=1
fi
use_profile ibcf-a network-b.yaml

docker rm -f "${project}-ue-b1" >/dev/null 2>&1 || true

echo "a conference of network A with UE B1 of network B"
# UE A1 calls UE B1, holds the call, calls UE A2 and merges the two
# calls into a conference (GSMA IR.92 2.3.3). The focus's INVITE to UE
# B1 carries a Replaces of UE B1's call with UE A1 (TS 24.147
# 5.3.2.5.4), which each IBCF passes on naming the dialog of its other
# side (TS 24.229 5.10.5), so UE B1 takes it in the place of that call.
# UE B1 then leaves and comes back with an INVITE to the conference URI
# (TS 24.147 5.3.1.4.1): a request outside a dialog, which crosses
# IBCF-B and IBCF-A and goes from the I-CSCF of network A to the focus
# by DNS. Each UE runs "ue serve" and takes each step from "ue ctl" in
# its container.
# json_field FIELD... prints a field of the JSON on its input, such as
# "uri", or "call" "call_id"; nothing when it has none.
json_field() {
	"$python" -c '
import json, sys
v = json.load(sys.stdin)
for k in sys.argv[1:]:
    v = (v or {}).get(k)
print(v or "")
' "$@" 2>/dev/null | tr -d '\r'
}
serve "$a1" ue
serve "$a2" ue2 "${ue_a2[@]}"
serve "$b1" ue-b1 "${ue_b1[@]}"
registered=1
for name in "$a1" "$a2" "$b1"; do
	wait_phone "$name" "registered idle 0" || registered=0
done
if [ "$registered" = 1 ]; then
	echo "ok   UE A1, UE A2 and UE B1 registered"
else
	fail=1
fi
if ctl "$a1" call tel:+12025550151 >/dev/null && wait_phone "$a1" "registered active 0" &&
	wait_phone "$b1" "registered active 0"; then
	echo "ok   UE A1 called UE B1, which answered"
else
	echo "FAIL UE A1's call to UE B1"
	fail=1
fi
if ctl "$a1" hold >/dev/null && wait_phone "$a1" "registered active/held 0"; then
	echo "ok   UE A1 held its call with UE B1"
else
	echo "FAIL UE A1 did not hold its call"
	fail=1
fi
if ctl "$a1" call tel:+12025550102 >/dev/null && wait_phone "$a1" "registered active/held+active 0" &&
	wait_phone "$a2" "registered active 0"; then
	echo "ok   UE A1 called UE A2, which answered"
else
	echo "FAIL UE A1's call to UE A2"
	fail=1
fi
# The merge answers once the focus has invited both peers. Each peer
# takes the focus's call in the place of its call with UE A1, so each
# has one call again. UE A2 then subscribes to the conference URI of the
# focus's Contact and sees its three users. UE B1 sees none: its
# SUBSCRIBE outside the dialog gets 403 at IBCF-B, and the agreement
# with network A does not let one within the dialog cross either.
if ctl "$a1" merge >/dev/null && wait_phone "$a1" "registered active 3" &&
	wait_phone "$b1" "registered active 0" && wait_phone "$a2" "registered active 3"; then
	echo "ok   UE A1 merged its calls, and UE B1 of network B is in the conference with UE A2"
else
	echo "FAIL the merge: UE A1 is \"$(phone "$a1")\", UE B1 \"$(phone "$b1")\""
	fail=1
fi
# A conference URI is a PSI of the subdomain of the conference URIs,
# with no port (TS 23.003 13.5): it names no node of network A.
conference_uri="$(ctl "$a1" conference 2>/dev/null | json_field uri)" || conference_uri=
if [[ "$conference_uri" =~ ^sip:conf-[^@:]+@conf\.ims\.mnc001\.mcc001\.3gppnetwork\.org$ ]]; then
	echo "ok   the conference URI is $conference_uri, in the subdomain of the conference URIs"
else
	echo "FAIL the conference URI is \"$conference_uri\""
	fail=1
fi
if ctl "$b1" hangup >/dev/null && wait_phone "$b1" "registered idle 0" && wait_phone "$a1" "registered active 2"; then
	echo "ok   UE B1 left the conference"
else
	echo "FAIL UE B1 did not leave the conference: UE B1 is \"$(phone "$b1")\", UE A1 \"$(phone "$a1")\""
	fail=1
fi
if ctl "$b1" call "$conference_uri" >/dev/null && wait_phone "$b1" "registered active 0" &&
	wait_phone "$a1" "registered active 3"; then
	echo "ok   UE B1 called the conference URI from network B, and is in the conference again"
else
	echo "FAIL UE B1 did not come back to the conference: UE B1 is \"$(phone "$b1")\", UE A1 \"$(phone "$a1")\""
	fail=1
fi
b1_call="$(ctl "$b1" status 2>/dev/null | json_field call call_id)" || b1_call=
# The creator leaves, and the focus ends the call of every other user
# (TS 24.147 5.3.2.7), UE B1's across the border too.
if ctl "$a1" hangup >/dev/null && wait_phone "$a1" "registered idle 0" &&
	wait_phone "$b1" "registered idle 0" && wait_phone "$a2" "registered idle 0"; then
	echo "ok   UE A1 left, and the conference ended for all three"
else
	echo "FAIL ending the conference"
	fail=1
fi
for name in "$a1" "$a2" "$b1"; do
	docker stop "$name" >/dev/null 2>&1 || true
	docker logs "$name" >"e2e-out/${name#"$project"-}-conference.log" 2>&1 || true
	docker rm -f "$name" >/dev/null 2>&1 || true
done

echo "requests from an address of no peer network"
# A host on the link that is neither IBCF-B nor a TrGW sends IBCF-A an
# INVITE and a MESSAGE over UDP. IBCF-A finds no peer for the address
# and drops both without any answer, not even the 100 (Trying) of the
# INVITE, so that the host learns nothing about network A.
stranger=172.28.2.99
stranger_from='<sip:+12025550198@example.invalid>;tag=no-peer'
since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
# stranger_request prints a request of method from the stranger, with
# a Call-ID and a branch of its own, and a body of type when there is
# one.
stranger_request() {
	local method="$1" type="${2:-}" body="${3:-}"
	printf '%s\r\n' \
		"$method sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org;user=phone SIP/2.0" \
		"Via: SIP/2.0/UDP $stranger:5070;branch=z9hG4bK-no-peer-$method;rport" \
		"Max-Forwards: 70" \
		"From: $stranger_from" \
		"To: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org;user=phone>" \
		"Call-ID: no-peer-$method-$(date +%s)@$stranger" \
		"CSeq: 1 $method" \
		"Contact: <sip:$stranger:5070>"
	if [ -n "$type" ]; then
		printf 'Content-Type: %s\r\n' "$type"
	fi
	printf 'Content-Length: %d\r\n\r\n%s' "${#body}" "$body"
}
# send_as_stranger sends what comes on its input from port 5070 of the
# stranger, and prints what comes back to that port within two seconds.
# nc may end with an error when nothing comes back, which is the outcome
# wanted here, hence "|| true".
send_as_stranger() {
	docker run --rm -i --network "${project}_nni" --ip "$stranger" --entrypoint nc ims-practice/ims:dev \
		-u -w 2 -p 5070 172.28.2.10 5060 2>&1 || true
}
answers="$(stranger_request INVITE | send_as_stranger)
$(stranger_request MESSAGE text/plain hello | send_as_stranger)"
answers="$(tr -d '\r' <<<"$answers")"
if [ -z "${answers//$'\n'/}" ]; then
	echo "ok   $stranger got no answer to its INVITE and MESSAGE"
else
	echo "FAIL $stranger got an answer: ${answers%%$'\n'*}"
	fail=1
fi
# Empty when IBCF-A logged no discard; the checks below say which is
# missing.
discarded="$(grep '"msg":"discarded a request from an address of no peer network"' <<<"$(c logs --no-color --since "$since" ibcf-a 2>/dev/null)" || true)"
for method in INVITE MESSAGE; do
	if grep -q "\"method\":\"$method\"" <<<"$discarded"; then
		echo "ok   IBCF-A logged the $method from $stranger as discarded"
	else
		echo "FAIL IBCF-A did not log the $method from $stranger as discarded"
		fail=1
	fi
done
same_nodes

echo "CERs on the link from hosts that are not DEA-B"
# DEA-A takes a CER on the link only from DEA-B, by its Origin-Host and
# from the address of dea.nni.mnc002.example.net, and answers any other
# with DIAMETER_UNKNOWN_PEER and closes the connection (RFC 6733 5.3,
# GSMA IR.88 6.5.2.4). Each host below is a node of the dea role whose
# one peer is DEA-A, on an address of its own on the link: a DEA of a
# third network, MNC 099, with which network A has no agreement; a host
# that takes the name of the SC of network A; and one that takes the
# name of DEA-B. Each sends its CER as soon as it starts, and again
# after each Tc.
cer_from_third=172.28.2.96
cer_from_sc_name=172.28.2.97
cer_from_dea_b_name=172.28.2.98
third_host=dea.epc.mnc099.mcc001.3gppnetwork.org
since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
# cer_host starts the host name on address, with host and realm as the
# Origin-Host and the Origin-Realm of its CER. Its own two listeners are
# on the loopback address and on address; nothing connects to them.
cer_host() {
	local name="$1" address="$2" host="$3" realm="$4"
	cer_hosts+=("$name")
	printf '%s\n' \
		"node: $name" \
		"roles: [dea]" \
		"home_domain: ims.mnc099.mcc001.3gppnetwork.org" \
		"diameter:" \
		"  origin_host: $host" \
		"  origin_realm: $realm" \
		"  listen: 127.0.0.1:3868" \
		"  peers:" \
		"    - {address: \"172.28.2.12:3868\", origin_host: $dea_a_host, kind: dea}" \
		"dea:" \
		"  external_listen: $address:3868" \
		"  default_route: {peers: [$dea_a_host]}" >"e2e-out/$name.yaml"
	docker run -d --name "${project}-$name" --network "${project}_nni" --ip "$address" \
		-v "$PWD/e2e-out/$name.yaml:/etc/ims/node.yaml:ro" ims-practice/ims:dev >/dev/null
}
cer_host cer-from-third "$cer_from_third" "$third_host" epc.mnc099.mcc001.3gppnetwork.org
cer_host cer-from-sc-name "$cer_from_sc_name" "$sc_a_host" ims.mnc001.mcc001.3gppnetwork.org
cer_host cer-from-dea-b-name "$cer_from_dea_b_name" "$dea_b_host" epc.mnc002.mcc001.3gppnetwork.org
# refused_by_dea_a waits up to 30 s for DEA-A to log that it refused the
# CER of host from address.
refused_by_dea_a() {
	local host="$1" address="$2" i
	for i in $(seq 1 30); do
		if grep '"msg":"refused a CER from an unknown peer"' <<<"$(c logs --no-color --since "$since" dea-a 2>/dev/null)" |
			grep "\"peer\":\"$host\"" | grep -q "\"remote_addr\":\"$address:"; then
			return 0
		fi
		sleep 1
	done
	return 1
}
for pair in "$cer_from_third $third_host" "$cer_from_sc_name $sc_a_host" "$cer_from_dea_b_name $dea_b_host"; do
	read -r address host <<<"$pair"
	if refused_by_dea_a "$host" "$address"; then
		echo "ok   DEA-A refused the CER of $host from $address"
	else
		echo "FAIL DEA-A did not log that it refused the CER of $host from $address"
		fail=1
	fi
done
# got_unknown_peer NAME: the host NAME has logged a CEA with
# DIAMETER_UNKNOWN_PEER. It logs the CEA a moment after DEA-A has logged
# that it refused the CER.
got_unknown_peer() {
	docker logs "${project}-$1" >"e2e-out/$1.log" 2>&1 || true
	grep '"command":"CEA"' "e2e-out/$1.log" | grep -q '"result_code":3010'
}
for name in "${cer_hosts[@]}"; do
	if wait_for 30 got_unknown_peer "$name"; then
		echo "ok   $name got a CEA with DIAMETER_UNKNOWN_PEER"
	else
		echo "FAIL $name logged no CEA with DIAMETER_UNKNOWN_PEER within 30 s (e2e-out/$name.log)"
		fail=1
	fi
	docker rm -f "${project}-$name" >/dev/null 2>&1 || true
done
# The host that took the name of DEA-B took nothing from DEA-B: DEA-A
# kept its connections with DEA-B.
if grep "\"peer\":\"$dea_b_host\"" <<<"$(c logs --no-color --since "$since" dea-a 2>/dev/null)" | grep '"msg":"peer state"' |
	grep -q '"to":"Closed"'; then
	echo "FAIL a connection of DEA-A with DEA-B closed while DEA-A refused the hosts"
	fail=1
else
	echo "ok   DEA-A kept its connections with DEA-B"
fi
same_nodes

echo "TrGW contexts"
# Every call above has ended, failed or never started, so each IBCF has
# released the context it reserved in its TrGW (TS 29.238 Table
# 5.17.2.1.1, Release TrGW Termination). The control API of the TrGW
# lists the contexts it holds; the IBCF releases a context once both
# dialogs of its call have ended, a moment after the UEs exit.
for trgw in trgw-a trgw-b; do
	open=
	for i in $(seq 1 10); do
		open="$(c exec -T "$trgw" wget -qO- http://127.0.0.1:8080/contexts 2>&1 | tr -d '\r\n ')"
		case "$open" in '[]' | null) break ;; esac
		sleep 1
	done
	case "$open" in
	'[]' | null) echo "ok   $trgw holds no context: the IBCF released each one it reserved" ;;
	*)
		echo "FAIL $trgw still holds contexts: $open"
		fail=1
		;;
	esac
done

echo "captures"
pcap_in() {
	c exec -T capture sh -c "ls -t /captures/$1ims-*.pcap | head -n 1" | tr -d '\r'
}
pcap_a="$(pcap_in "")"
pcap_b="$(pcap_in b/)"
pcap_nni="$(pcap_in nni/)"
echo "reading $pcap_a, $pcap_b and $pcap_nni"
# The requests of the host of no peer network are the last frames that
# the checks read.
pcap="$pcap_nni" await "the MESSAGE from the host of no peer network" \
	"sip.Method == \"MESSAGE\" && ip.src == $stranger && ip.dst == 172.28.2.10"
pcap="$pcap_nni" await "the CEA of DEA-A to the host that took the name of DEA-B" \
	"diameter.cmd.code == 257 && ip.src == 172.28.2.12 && ip.dst == $cer_from_dea_b_name"

# The checks below read the capture that pcap names, with the helpers of
# scripts/e2e-lib.sh. Each capture has an order of its own, so the
# checks of each start again at its first frame; then they follow the
# scenarios, which ran one after the other, and within a scenario what
# each message causes. RTP flows before tshark sees the SDP of some of
# its ports.
tshark_options=(-o rtp.heuristic_rtp:TRUE)

hss=172.28.0.10
icscf=172.28.0.20
scscf=172.28.0.30
ipsmgw=172.28.0.70
sc=172.28.0.71
mmtel=172.28.0.75
ibcf_a=172.28.0.90
dea_a=172.28.0.92
ibcf_a_nni=172.28.2.10
ibcf_b_nni=172.28.2.20
trgw_a_nni=172.28.2.11
trgw_b_nni=172.28.2.21
dea_a_nni=172.28.2.12
dea_b_nni=172.28.2.22
hss_b=172.28.1.10
ibcf_b=172.28.1.90
icscf_b=172.28.1.20
scscf_b=172.28.1.30
ipsmgw_b=172.28.1.70
sc_b=172.28.1.71
trgw_b=172.28.1.91
dea_b=172.28.1.92
ue_b1_ip=172.28.1.100
ue_a1_ip=172.28.0.100
invite='sip.Method == "INVITE"'
ok200='sip.Status-Code == 200 && sip.CSeq.method == "INVITE"'
home_domain=ims.mnc001.mcc001.3gppnetwork.org
domain_b=ims.mnc002.mcc001.3gppnetwork.org
ipsmgw_a_host=ipsmgw.ims.mnc001.mcc001.3gppnetwork.org
ipsmgw_b_host=ipsmgw.ims.mnc002.mcc001.3gppnetwork.org
epc_a=epc.mnc001.mcc001.3gppnetwork.org
epc_b=epc.mnc002.mcc001.3gppnetwork.org
# The commands of S6c and SGd (TS 29.338 Table 5.3.2.2/1, Table
# 6.3.2.2/1), and Ready-For-SM, the command of this project's own on S6c
# with which the IP-SM-GW tells the HSS that a user can take short
# messages again (scripts/e2e-sms.sh).
req='diameter.flags.request == 1'
ans='diameter.flags.request == 0'
ofr="diameter.cmd.code == 8388645 && $req"
tfr="diameter.cmd.code == 8388646 && $req"
tfa="diameter.cmd.code == 8388646 && $ans"
srr="diameter.cmd.code == 8388647 && $req"
sra="diameter.cmd.code == 8388647 && $ans"
alr="diameter.cmd.code == 8388648 && $req"
rdr="diameter.cmd.code == 8388649 && $req"
ready="diameter.cmd.code == 16777214 && diameter.applicationId == 16777312 && $req"
# mt_id_of IMSI is a filter for a User-Name that is an MT Correlation ID
# for the user of IMSI: the MCC and the MNC of the IMSI as six digits,
# nine digits more, and not the IMSI itself (TS 23.040 3.2.7a).
mt_id_of() { echo "diameter.User-Name matches \"^${1:0:6}[0-9]{9}\$\" && diameter.User-Name != \"$1\""; }
# decoded_text TEXT checks that Wireshark decodes the TPDU in the
# SM-RP-UI of the frame that the last expect found, with TEXT in it.
decoded_text() {
	local frame="$last"
	last=$((frame - 1))
	expect "the SM-RP-UI of that TFR holds the SMS-DELIVER, decoded with \"$1\"" \
		"frame.number == $frame && gsm_sms.sms_text contains \"$1\""
	last="$frame"
}
# The nodes of each network, as host names in SIP and SDP. A name counts
# only after a character that cannot be part of a host name, so that a
# longer name that ends the same does not count.
node_names='(pcscf|scscf|icscf|mmtel|xcap|agw|ipsmgw|hss|ibcf|trgw|epc|pcrf|dns|lab)'

echo "network A (ims0)"
pcap="$pcap_a"
last=0
# UE A1 calls UE B1: the S-CSCF finds network B by ENUM and sends the
# INVITE out of network A through IBCF-A.
expect "ENUM gives network B's domain for +1 202 555 0151" \
	'dns.qry.name == "1.5.1.0.5.5.5.2.0.2.1.e164.arpa" && dns.naptr.regex contains "ims.mnc002"'
expect "INVITE S-CSCF -> IBCF-A with the IBCF on top of Route" \
	"$invite && ip.src == $scscf && ip.dst == $ibcf_a && sip.Route contains \"ibcf.ims.mnc001\""
# UE B1 calls UE A2.
expect "INVITE IBCF-A -> I-CSCF from network B" \
	"$invite && ip.src == $ibcf_a && ip.dst == $icscf && sip.r-uri.user == \"+12025550102\""
# UE A1 sends UE B1 a short message. The SC of network A takes it over
# SGd, and asks for the routing of UE B1 twice: once when it takes the
# short message, to know that the recipient exists, and once when it
# delivers it. Each query goes to DEA-A, to the realm of TS 23.003 19.2
# of network B and with no Destination-Host (TS 29.338 5.3.1.1.2).
expect "OFR IP-SM-GW -> SC with UE A1's short message" "$ofr && ip.src == $ipsmgw && ip.dst == $sc && e164.msisdn == \"12025550101\""
expect "SRR SC -> DEA-A for UE B1, to the realm of network B with no Destination-Host" \
	"$srr && ip.src == $sc && ip.dst == $dea_a && e164.msisdn == \"12025550151\" && diameter.Destination-Realm == \"$epc_b\" && !diameter.Destination-Host"
expect "SRA 2001 DEA-A -> SC: the IP-SM-GW of network B as the serving node, an MT Correlation ID in place of the IMSI" \
	"$sra && ip.src == $dea_a && ip.dst == $sc && diameter.Result-Code == 2001 && diameter.IP-SM-GW-Name == \"$ipsmgw_b_host\" && $(mt_id_of 001020000000001)"
expect "TFR SC -> DEA-A to the IP-SM-GW of network B by its name" \
	"$tfr && ip.src == $sc && ip.dst == $dea_a && diameter.Destination-Host == \"$ipsmgw_b_host\" && diameter.Destination-Realm == \"$domain_b\""
expect "TFA 2001 DEA-A -> SC: UE B1 received it" "$tfa && ip.src == $dea_a && ip.dst == $sc && diameter.Result-Code == 2001"
expect "status report IP-SM-GW -> I-CSCF for UE A1: TP-ST 0, received by the SME" \
	"sip.Method == \"MESSAGE\" && ip.src == $ipsmgw && sip.r-uri == \"tel:+12025550101\" && gsm_sms.tp-mti == 2 && gsm_sms.tp-ra == \"12025550151\" && gsm_sms.dis_field.st_error == 0 && gsm_sms.dis.field_st_reason == 0"
# UE B1 answers with one. The SC of network B asks the HSS of network A
# through both DEAs, and the HSS forwards the query to the IP-SM-GW
# (TS 29.338 5.3.1.1.3).
expect "SRR DEA-A -> HSS from the SC of network B, for UE A1 in the realm of network A" \
	"$srr && ip.src == $dea_a && ip.dst == $hss && e164.msisdn == \"12025550101\" && diameter.Origin-Host == \"$sc_b_host\" && diameter.Destination-Realm == \"$epc_a\""
expect "SRR HSS -> IP-SM-GW: that query forwarded, with a Route-Record of DEA-A" \
	"$srr && ip.src == $hss && ip.dst == $ipsmgw && diameter.Origin-Host == \"$sc_b_host\" && diameter.Route-Record == \"$dea_a_host\" && diameter.Destination-Host == \"$ipsmgw_a_host\""
expect "TFR DEA-A -> IP-SM-GW from the SC of network B" \
	"$tfr && ip.src == $dea_a && ip.dst == $ipsmgw && diameter.Origin-Host == \"$sc_b_host\" && $(mt_id_of 001010000000001)"
expect "MESSAGE IP-SM-GW of network A -> UE A1 path, network B's SC in the RP-OA" \
	"sip.Method == \"MESSAGE\" && ip.dst == $ue_a1_ip && gsm_sms.sms_text contains \"UE-A1\" && sip.P-Asserted-Identity contains \"ipsmgw.ims.mnc001\" && gsm_a.dtap.clg_party_bcd_num == \"12025550150\""
expect "TFA 2001 IP-SM-GW -> DEA-A" "$tfa && ip.src == $ipsmgw && ip.dst == $dea_a && diameter.Result-Code == 2001"
# The short message for UE B1 while it takes none: the TFA says that
# UE B1 is absent, the SC reports it to the HSS of network B, and the
# alert of that HSS comes back through DEA-A.
expect "TFA DIAMETER_ERROR_ABSENT_USER DEA-A -> SC for the short message that UE B1 does not take" \
	"$tfa && ip.src == $dea_a && ip.dst == $sc && diameter.Experimental-Result-Code == 5550"
expect "RDR SC -> DEA-A for UE B1, to the realm of network B" \
	"$rdr && ip.src == $sc && ip.dst == $dea_a && e164.msisdn == \"12025550151\" && diameter.Destination-Realm == \"$epc_b\" && diameter.SM-Delivery-Cause == 1"
expect "ALR DEA-A -> SC from the HSS of network B, for UE B1" \
	"$alr && ip.src == $dea_a && ip.dst == $sc && diameter.Origin-Host == \"$hss_b_host\" && diameter.Destination-Host == \"$sc_a_host\" && e164.msisdn == \"12025550151\""
alerted="$last"
expect "ALA 2001 SC -> DEA-A" "$(answer_to) && ip.src == $sc && diameter.Result-Code == 2001"
# The SC starts the delivery as soon as it has the alert, so its query
# may come before that answer.
last="$alerted"
expect "SRR SC -> DEA-A for UE B1 after the alert" "$srr && ip.src == $sc && ip.dst == $dea_a && e164.msisdn == \"12025550151\""
expect "TFR SC -> DEA-A: the short message it held" "$tfr && ip.src == $sc && ip.dst == $dea_a && diameter.Destination-Host == \"$ipsmgw_b_host\""
expect "TFA 2001 DEA-A -> SC: UE B1 took it this time" "$tfa && ip.src == $dea_a && ip.dst == $sc && diameter.Result-Code == 2001"

echo "the link between the networks (nni0)"
pcap="$pcap_nni"
last=0
# UE A1 calls UE B1. Each IBCF is a B2BUA: the INVITE on the link starts
# a dialog of IBCF-A's own, with its Via and its Contact only, and no
# Record-Route. The three checks of that INVITE start at the same frame.
mark
expect "INVITE IBCF-A -> IBCF-B with the Via of IBCF-A alone" \
	"$invite && ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni && sip.Via contains \"ibcf.nni.mnc001.example.net\" && count(sip.Via) == 1"
back
expect "Contact of the caller is IBCF-A" \
	"$invite && ip.src == $ibcf_a_nni && sip.Contact contains \"sip:ibcf.nni.mnc001.example.net:5060\""
back
expect "SDP of the offer points at TrGW-A" \
	"$invite && ip.src == $ibcf_a_nni && sdp.connection_info.address == $trgw_a_nni"
# The answer and the media of each way follow the offer side by side.
mark
expect "SDP of the answer points at TrGW-B" \
	"sip.Status-Code == 183 && ip.src == $ibcf_b_nni && sdp.connection_info.address == $trgw_b_nni"
back
expect "RTP TrGW-A -> TrGW-B" "rtp && ip.src == $trgw_a_nni && ip.dst == $trgw_b_nni"
back
expect "RTP TrGW-B -> TrGW-A" "rtp && ip.src == $trgw_b_nni && ip.dst == $trgw_a_nni"
# The short messages, from network A and back, come after the call.
# Their Diameter crosses between the two DEAs alone: each DEA puts a
# Route-Record of the peer that a request came from, and passes the
# Origin-Host and the Session-Id on as the sender wrote them (RFC 6733
# 6.1.9, 6.3).
back
expect "SRR DEA-A -> DEA-B from the SC of network A, for UE B1 in the realm of network B" \
	"$srr && ip.src == $dea_a_nni && ip.dst == $dea_b_nni && e164.msisdn == \"12025550151\" && diameter.Destination-Realm == \"$epc_b\" && diameter.Origin-Host == \"$sc_a_host\" && diameter.Route-Record == \"$sc_a_host\""
expect "SRA 2001 DEA-B -> DEA-A, the answer of the IP-SM-GW of network B" \
	"$sra && ip.src == $dea_b_nni && ip.dst == $dea_a_nni && diameter.Result-Code == 2001 && diameter.Origin-Host == \"$ipsmgw_b_host\""
expect "TFR DEA-A -> DEA-B with the SMS-DELIVER in SM-RP-UI" \
	"$tfr && ip.src == $dea_a_nni && ip.dst == $dea_b_nni && diameter.Destination-Host == \"$ipsmgw_b_host\" && diameter.SM-RP-UI"
decoded_text "UE-B1"
expect "TFA 2001 DEA-B -> DEA-A" "$tfa && ip.src == $dea_b_nni && ip.dst == $dea_a_nni && diameter.Result-Code == 2001"
expect "SRR DEA-B -> DEA-A from the SC of network B, for UE A1 in the realm of network A" \
	"$srr && ip.src == $dea_b_nni && ip.dst == $dea_a_nni && e164.msisdn == \"12025550101\" && diameter.Destination-Realm == \"$epc_a\" && diameter.Origin-Host == \"$sc_b_host\""
expect "TFR DEA-B -> DEA-A with the SMS-DELIVER for UE A1" \
	"$tfr && ip.src == $dea_b_nni && ip.dst == $dea_a_nni && diameter.Destination-Host == \"$ipsmgw_a_host\" && diameter.SM-RP-UI"
decoded_text "UE-A1"
expect "TFA 2001 DEA-A -> DEA-B" "$tfa && ip.src == $dea_a_nni && ip.dst == $dea_b_nni && diameter.Result-Code == 2001"
# The short message that UE B1 did not take, its reports and the alert.
expect "TFA DIAMETER_ERROR_ABSENT_USER DEA-B -> DEA-A" "$tfa && ip.src == $dea_b_nni && ip.dst == $dea_a_nni && diameter.Experimental-Result-Code == 5550"
expect "RDR DEA-A -> DEA-B of the SC of network A, for UE B1" \
	"$rdr && ip.src == $dea_a_nni && ip.dst == $dea_b_nni && diameter.Origin-Host == \"$sc_a_host\" && diameter.Destination-Realm == \"$epc_b\" && e164.msisdn == \"12025550151\""
expect "ALR DEA-B -> DEA-A of the HSS of network B, to the SC of network A by its name" \
	"$alr && ip.src == $dea_b_nni && ip.dst == $dea_a_nni && diameter.Origin-Host == \"$hss_b_host\" && diameter.Destination-Host == \"$sc_a_host\" && diameter.Destination-Realm == \"$home_domain\""
alerted="$last"
expect "SRR DEA-A -> DEA-B after the alert" "$srr && ip.src == $dea_a_nni && ip.dst == $dea_b_nni && e164.msisdn == \"12025550151\""
expect "TFR DEA-A -> DEA-B with the short message that waited" \
	"$tfr && ip.src == $dea_a_nni && ip.dst == $dea_b_nni && diameter.Destination-Host == \"$ipsmgw_b_host\" && diameter.SM-RP-UI"
decoded_text "$away_text"
# The mismatches come after the short messages; their INVITEs crossed
# the link once UE B1 had the one that waited.
last="$alerted"
# The mismatches on the link: no common codec, then the local number.
expect "488 from IBCF-B when no codec is left" \
	"sip.Status-Code == 488 && ip.src == $ibcf_b_nni && sip.CSeq.method == \"INVITE\""
expect "404 from IBCF-B for the local number" \
	"sip.Status-Code == 404 && ip.src == $ibcf_b_nni && sip.CSeq.method == \"INVITE\""
mismatched="$last"
# Only a focus's Contact crosses as it came, with the IBCF that passes it
# on in Record-Route (TS 24.229 5.10.5): that of the conference below.
# The responses to the focus's INVITE to UE B1 carry that Record-Route
# too (RFC 3261 12.1.1), with IBCF-B's own Contact.
focus_to_b1="$(tshark_fields "$invite && ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni && sip.Replaces" sip.Call-ID | first_line)"
none "Record-Route on the link, other than with the Contact of a focus and in the dialog that its INVITE to UE B1 starts" \
	"sip.Record-Route && !(sip.Contact contains \"isfocus\") && sip.Call-ID != \"$focus_to_b1\""
none "P-Charging-Function-Addresses" 'sip.P-Charging-Function-Addresses'

echo "network B (ims1)"
pcap="$pcap_b"
last=0
# UE A1 calls UE B1.
expect "INVITE IBCF-B -> I-CSCF with the number in a SIP URI" \
	"$invite && ip.src == $ibcf_b && ip.dst == $icscf_b && sip.r-uri.user == \"+12025550151\" && sip.r-uri contains \"user=phone\""
expect "INVITE I-CSCF -> S-CSCF with the tel URI" \
	"$invite && ip.src == $icscf_b && ip.dst == $scscf_b && sip.r-uri == \"tel:+12025550151\""
expect "INVITE to UE B1 with TrGW-B in the SDP" \
	"$invite && ip.dst == $ue_b1_ip && sdp.connection_info.address == $trgw_b"
expect "RTP TrGW-B -> UE B1" "rtp && ip.src == $trgw_b && ip.dst == $ue_b1_ip"
# UE A1 sends UE B1 a short message. DEA-B brings the queries of the SC
# of network A to the HSS of network B, which forwards each one to the
# IP-SM-GW of UE B1 as a proxy (TS 29.338 5.3.1.1.3).
expect "SRR DEA-B -> HSS-B from the SC of network A, for UE B1 in the realm of network B" \
	"$srr && ip.src == $dea_b && ip.dst == $hss_b && e164.msisdn == \"12025550151\" && diameter.Origin-Host == \"$sc_a_host\" && diameter.Destination-Realm == \"$epc_b\""
expect "SRR HSS-B -> IP-SM-GW-B: the query forwarded, with a Route-Record of DEA-B" \
	"$srr && ip.src == $hss_b && ip.dst == $ipsmgw_b && diameter.Origin-Host == \"$sc_a_host\" && diameter.Route-Record == \"$dea_b_host\" && diameter.Destination-Host == \"$ipsmgw_b_host\""
expect "SRA 2001 IP-SM-GW-B -> HSS-B with an MT Correlation ID in place of the IMSI of UE B1" \
	"$sra && ip.src == $ipsmgw_b && ip.dst == $hss_b && diameter.Result-Code == 2001 && $(mt_id_of 001020000000001)"
expect "TFR DEA-B -> IP-SM-GW-B from the SC of network A, by the Destination-Host" \
	"$tfr && ip.src == $dea_b && ip.dst == $ipsmgw_b && diameter.Origin-Host == \"$sc_a_host\" && $(mt_id_of 001020000000001)"
expect "MESSAGE IP-SM-GW of network B -> UE B1 path, network A's SC in the RP-OA" \
	"sip.Method == \"MESSAGE\" && ip.dst == $ue_b1_ip && gsm_sms.sms_text contains \"UE-B1\" && gsm_a.dtap.clg_party_bcd_num == \"12025550100\""
expect "TFA 2001 IP-SM-GW-B -> DEA-B, after the delivery report of UE B1" "$tfa && ip.src == $ipsmgw_b && ip.dst == $dea_b && diameter.Result-Code == 2001"
# UE B1 answers with one, through the SC of network B, which asks the HSS
# of network A through DEA-B.
expect "OFR IP-SM-GW-B -> SC-B with UE B1's short message" "$ofr && ip.src == $ipsmgw_b && ip.dst == $sc_b && e164.msisdn == \"12025550151\""
expect "SRR SC-B -> DEA-B for UE A1, to the realm of network A with no Destination-Host" \
	"$srr && ip.src == $sc_b && ip.dst == $dea_b && e164.msisdn == \"12025550101\" && diameter.Destination-Realm == \"$epc_a\" && !diameter.Destination-Host"
expect "TFR SC-B -> DEA-B to the IP-SM-GW of network A by its name" \
	"$tfr && ip.src == $sc_b && ip.dst == $dea_b && diameter.Destination-Host == \"$ipsmgw_a_host\""
expect "TFA 2001 DEA-B -> SC-B: UE A1 received it" "$tfa && ip.src == $dea_b && ip.dst == $sc_b && diameter.Result-Code == 2001"
# The short message that UE B1 does not take (TS 23.204 6.5a): its 480,
# the TFA, and the two reports of the absent user to the HSS of network
# B, that of the IP-SM-GW and that of the SC of network A, which come
# in either order once the TFA is on its way.
expect "MESSAGE to UE B1 with the short message it does not take" "sip.Method == \"MESSAGE\" && ip.dst == $ue_b1_ip && gsm_sms.sms_text == \"$away_text\""
expect "480 Temporarily Unavailable from UE B1" "sip.Status-Code == 480 && ip.src == $ue_b1_ip && sip.CSeq.method == \"MESSAGE\""
expect "TFA DIAMETER_ERROR_ABSENT_USER IP-SM-GW-B -> DEA-B" "$tfa && ip.src == $ipsmgw_b && ip.dst == $dea_b && diameter.Experimental-Result-Code == 5550"
mark
expect "RDR IP-SM-GW-B -> HSS-B with SM-Delivery-Cause ABSENT_USER for UE B1: the report that keeps the SC's address" \
	"$rdr && ip.src == $ipsmgw_b && ip.dst == $hss_b && e164.msisdn == \"12025550151\" && diameter.SM-Delivery-Cause == 1"
reported="$last"
back
expect "RDR DEA-B -> HSS-B of the SC of network A with ABSENT_USER, which the HSS ignores" \
	"$rdr && ip.src == $dea_b && ip.dst == $hss_b && diameter.Origin-Host == \"$sc_a_host\" && e164.msisdn == \"12025550151\" && diameter.SM-Delivery-Cause == 1"
expect "RDA 2001 HSS-B -> DEA-B" "$(answer_to) && ip.src == $hss_b && diameter.Result-Code == 2001"
[ "$last" -gt "$reported" ] || last="$reported"
# UE B1 registers again, which is all it does to show that it is back
# (TS 23.204 6.5b step 2a).
expect "Ready-For-SM IP-SM-GW-B -> HSS-B for UE B1, set off by the re-registration" \
	"$ready && ip.src == $ipsmgw_b && ip.dst == $hss_b && e164.msisdn == \"12025550151\""
expect "ALR HSS-B -> DEA-B to the SC of network A, by the name and the realm in its service_centres" \
	"$alr && ip.src == $hss_b && ip.dst == $dea_b && diameter.Destination-Host == \"$sc_a_host\" && diameter.Destination-Realm == \"$home_domain\" && e164.msisdn == \"12025550151\""
expect "SRR HSS-B -> IP-SM-GW-B: the query of the resend, forwarded" \
	"$srr && ip.src == $hss_b && ip.dst == $ipsmgw_b && diameter.Origin-Host == \"$sc_a_host\" && e164.msisdn == \"12025550151\""
expect "MESSAGE reaches UE B1 with the short message that waited" "sip.Method == \"MESSAGE\" && ip.dst == $ue_b1_ip && gsm_sms.sms_text == \"$away_text\""

echo "one icid-value in both networks, with the IOIs of each (TS 24.229 5.4.3.2 step 7, 5.4.3.3 step 7)"
# The first call is UE A1's to UE B1. Network A's P-CSCF wrote its
# icid-value, and each network writes its own domain in the IOIs.
pcscf_b=172.28.1.40
icid="$(pcap="$pcap_a" tshark_fields "$invite && ip.src == $scscf && ip.dst == $ibcf_a" sip.P-Charging-Vector | first_line |
	sed -n 's/^icid-value=\([^;]*\);.*/\1/p')"
[ -n "$icid" ] || icid=none
pcap="$pcap_nni"
last=0
expect "INVITE IBCF-A -> IBCF-B with network A's icid-value and orig-ioi" \
	"$invite && ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni && sip.P-Charging-Vector == \"icid-value=$icid;orig-ioi=$home_domain\""
expect "200 OK IBCF-B -> IBCF-A with network A's orig-ioi and network B's term-ioi" \
	"sip.Status-Code == 200 && sip.CSeq.method == \"INVITE\" && ip.src == $ibcf_b_nni && sip.P-Charging-Vector == \"icid-value=$icid;orig-ioi=$home_domain;term-ioi=$domain_b\""
pcap="$pcap_b"
last=0
expect "INVITE S-CSCF -> P-CSCF of network B with the same icid-value and network B's orig-ioi" \
	"$invite && ip.src == $scscf_b && ip.dst == $pcscf_b && sip.P-Charging-Vector == \"icid-value=$icid;orig-ioi=$domain_b\""
pcap="$pcap_b" none "P-Charging-Vector to UE B1" "ip.dst == $ue_b1_ip && sip.P-Charging-Vector"

echo "the dialogs of the B2BUAs"
# call_ids prints the Call-IDs of the INVITEs that filter finds in pcap.
call_ids() {
	pcap="$1" tshark_fields "$invite && $2" sip.Call-ID | grep . | sort -u
}
ids_a="$(call_ids "$pcap_a" "ip.src == $scscf && ip.dst == $ibcf_a")"
ids_nni="$(call_ids "$pcap_nni" "ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni")"
ids_b="$(call_ids "$pcap_b" "ip.src == $ibcf_b && ip.dst == $icscf_b")"
if [ -n "$ids_a" ] && [ -n "$ids_nni" ] && [ -n "$ids_b" ] &&
	[ -z "$(comm -12 <(printf '%s\n' "$ids_a") <(printf '%s\n' "$ids_nni"))" ] &&
	[ -z "$(comm -12 <(printf '%s\n' "$ids_nni") <(printf '%s\n' "$ids_b"))" ]; then
	echo "ok   the INVITEs to IBCF-A, between the IBCFs and from IBCF-B have Call-IDs of their own ($(wc -l <<<"$ids_nni") on the link)"
else
	echo "FAIL a Call-ID crossed an IBCF: network A $(wc -w <<<"$ids_a"), link $(wc -w <<<"$ids_nni"), network B $(wc -w <<<"$ids_b")"
	fail=1
fi

# dialog_of prints the Call-ID of the first INVITE that filter finds in
# the capture that pcap names.
dialog_of() {
	tshark_fields "$invite && $1" sip.Call-ID | first_line
}
# in_dialog checks, in the capture that pcap names, the dialog of the
# first call from UE A1 to UE B1 on one side of an IBCF: the INVITE that
# filter finds, then the 200 to it and the ACK, then the BYE, from
# whichever party hung up, and the 200 to the BYE. Each step follows
# from the one before it. from_callee and to_callee are filters for the
# messages that come from the callee's side and go to it.
in_dialog() {
	local where="$1" filter="$2" from_callee="$3" to_callee="$4" id
	id="$(dialog_of "$filter")"
	if [ -z "$id" ]; then
		echo "FAIL $where: no INVITE"
		fail=1
		return
	fi
	local call="sip.Call-ID == \"$id\""
	last=0
	expect "$where: INVITE" "$invite && $call"
	expect "$where: 200 to the INVITE" "sip.Status-Code == 200 && sip.CSeq.method == \"INVITE\" && $from_callee && $call"
	expect "$where: ACK of the 200" "sip.Method == \"ACK\" && $to_callee && $call"
	expect "$where: BYE" "sip.Method == \"BYE\" && $call"
	expect "$where: 200 to the BYE" "sip.Status-Code == 200 && sip.CSeq.method == \"BYE\" && $call"
}

echo "the call from network A to network B, dialog by dialog"
# Each IBCF ends the BYE of one dialog and sends one of its own in the
# other, so the BYE shows in each of the three dialogs around the border.
pcap="$pcap_a" in_dialog "network A, S-CSCF and IBCF-A" "ip.src == $scscf && ip.dst == $ibcf_a" \
	"ip.src == $ibcf_a" "ip.dst == $ibcf_a"
pcap="$pcap_nni" in_dialog "the link, IBCF-A and IBCF-B" "ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni" \
	"ip.src == $ibcf_b_nni" "ip.dst == $ibcf_b_nni"
pcap="$pcap_b" in_dialog "network B, IBCF-B and the I-CSCF" "ip.src == $ibcf_b && ip.dst == $icscf_b" \
	"ip.dst == $ibcf_b" "ip.src == $ibcf_b"
# Within the dialog on the link, the reliable 183 of the callee's side
# gets its PRACK from IBCF-A, after the caller's PRACK (RFC 3262).
pcap="$pcap_nni"
link_call="sip.Call-ID == \"$(dialog_of "ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni")\""
last=0
expect "the link: INVITE" "$invite && $link_call"
expect "the link: reliable 183 IBCF-B -> IBCF-A" "sip.Status-Code == 183 && sip.Require contains \"100rel\" && ip.src == $ibcf_b_nni && $link_call"
expect "the link: PRACK IBCF-A -> IBCF-B" "sip.Method == \"PRACK\" && ip.src == $ibcf_a_nni && $link_call"
expect "the link: 200 to the PRACK" "sip.Status-Code == 200 && sip.CSeq.method == \"PRACK\" && ip.src == $ibcf_b_nni && $link_call"

echo "the host of no peer network"
# The host sent its INVITE and then its MESSAGE after the mismatches.
pcap="$pcap_nni"
last="$mismatched"
expect "INVITE from the host of no peer network on the link" \
	"$invite && ip.src == $stranger && ip.dst == $ibcf_a_nni"
expect "MESSAGE from the host of no peer network on the link" \
	"sip.Method == \"MESSAGE\" && ip.src == $stranger && ip.dst == $ibcf_a_nni"
pcap="$pcap_nni" none "packets to the host of no peer network" "ip.dst == $stranger"
pcap="$pcap_a" none "requests of the host of no peer network inside network A" \
	'sip.From contains "+12025550198"'

echo "the CERs of the hosts that are not DEA-B (RFC 6733 5.3, 7.1.3, 7.2)"
# Each host sends its CER to the external side of DEA-A, and gets a CEA
# with the E bit and DIAMETER_UNKNOWN_PEER; then the connection closes,
# with no other Diameter message on it.
pcap="$pcap_nni"
cer_hosts_on_link="ip.addr in {$cer_from_third, $cer_from_sc_name, $cer_from_dea_b_name}"
for pair in "$cer_from_third $third_host" "$cer_from_sc_name $sc_a_host" "$cer_from_dea_b_name $dea_b_host"; do
	read -r address host <<<"$pair"
	last=0
	expect "CER $address -> DEA-A on the link, with the Origin-Host $host" \
		"diameter.cmd.code == 257 && diameter.flags.request == 1 && ip.src == $address && ip.dst == $dea_a_nni && diameter.Origin-Host == \"$host\""
	expect "CEA DEA-A -> $address: DIAMETER_UNKNOWN_PEER, with the E bit" \
		"diameter.cmd.code == 257 && diameter.flags.request == 0 && diameter.flags.error == 1 && ip.src == $dea_a_nni && ip.dst == $address && diameter.Result-Code == 3010"
	expect "DEA-A closes the connection with $address" "tcp.flags.fin == 1 && ip.src == $dea_a_nni && ip.dst == $address"
done
pcap="$pcap_nni" none "Diameter between DEA-A and the hosts that are not DEA-B, other than their CERs and CEAs" \
	"diameter && $cer_hosts_on_link && diameter.cmd.code != 257"
pcap="$pcap_nni" none "CEAs to the hosts that are not DEA-B that let them in" \
	"diameter.cmd.code == 257 && diameter.flags.request == 0 && $cer_hosts_on_link && diameter.Result-Code != 3010"
pcap="$pcap_a" none "Diameter of the hosts that are not DEA-B inside network A" \
	"diameter.Origin-Host == \"$third_host\" || diameter.Route-Record == \"$third_host\""

echo "the merge takes UE B1's call over (TS 24.147 5.3.2.5.4; RFC 3891 3; TS 24.229 5.7.5.1, 5.10.5)"
# The focus's INVITE to UE B1 is the one INVITE with a Replaces in each
# capture. Its Replaces names UE B1's call with UE A1 by the Call-ID of
# the dialog on that side of each B2BUA: the MMTel AS and IBCF-A in
# network A, the two IBCFs on the link, IBCF-B and UE B1 in network B.
# replaced_call prints the Call-ID in the Replaces of frame $last: the
# part before its first ";".
replaced_call() {
	local value
	value="$(field sip.Replaces | first_line)"
	printf '%s\n' "${value%%;*}"
}
pcap="$pcap_a"
last=0
expect "INVITE S-CSCF -> IBCF-A from the focus, isfocus in Contact and a Replaces" \
	"$invite && ip.src == $scscf && ip.dst == $ibcf_a && sip.Replaces && sip.Contact contains \"isfocus\""
replaced_a="$(replaced_call)"
last=0
expect "the Replaces names UE A1's call with UE B1 as it reached IBCF-A" \
	"$invite && ip.src == $scscf && ip.dst == $ibcf_a && sip.Call-ID == \"$replaced_a\" && !sip.Replaces"
pcap="$pcap_nni"
last=0
expect "INVITE IBCF-A -> IBCF-B from the focus, with a Replaces" \
	"$invite && ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni && sip.Replaces"
replaced_nni="$(replaced_call)"
last=0
expect "the Replaces names that call on the link, IBCF-A's own dialog with IBCF-B" \
	"$invite && ip.src == $ibcf_a_nni && ip.dst == $ibcf_b_nni && sip.Call-ID == \"$replaced_nni\" && !sip.Replaces"
pcap="$pcap_b"
last=0
expect "INVITE to UE B1 from the focus, with a Replaces" "$invite && ip.dst == $ue_b1_ip && sip.Replaces"
replaced_b="$(replaced_call)"
taken_over="sip.Call-ID == \"$(field sip.Call-ID | first_line)\""
expect "200 OK from UE B1: it takes the focus's call" "$ok200 && ip.src == $ue_b1_ip && $taken_over"
last=0
expect "the Replaces names UE B1's own call with UE A1" \
	"$invite && ip.dst == $ue_b1_ip && sip.Call-ID == \"$replaced_b\" && !sip.Replaces"
expect "a BYE ends that call" "sip.Method == \"BYE\" && sip.Call-ID == \"$replaced_b\""
if [ -n "$replaced_a" ] && [ -n "$replaced_nni" ] && [ -n "$replaced_b" ] &&
	[ "$replaced_a" != "$replaced_nni" ] && [ "$replaced_nni" != "$replaced_b" ] && [ "$replaced_a" != "$replaced_b" ]; then
	echo "ok   each IBCF passed the Replaces on with the Call-ID of its other side"
else
	echo "FAIL the Replaces crossed an IBCF as it came: network A \"$replaced_a\", link \"$replaced_nni\", network B \"$replaced_b\""
	fail=1
fi

echo "UE B1 joins the conference of network A (TS 24.147 5.3.1.4.1, 5.3.2.4.1; TS 24.229 5.3.2.1 step 3, 5.10.5)"
# Each capture is read from its first frame: the filters name the
# conference URI, which no other scenario uses. The INVITE crosses from
# network B, and the answer of the focus comes back with the conference
# URI and isfocus in Contact.
b1_dialog="sip.Call-ID == \"$b1_call\""
# A Contact with isfocus that names a node or a port: a conference URI
# names neither.
focus_naming_a_node="sip.Contact contains \"isfocus\" && (sip.Contact matches \"@$node_names\\\\.\" || sip.Contact matches \"@[^>]*:[0-9]+>\")"
pcap="$pcap_b"
last=0
expect "INVITE UE B1 -> P-CSCF of network B to the conference URI" \
	"$invite && ip.src == $ue_b1_ip && sip.r-uri == \"$conference_uri\" && $b1_dialog"
expect "INVITE S-CSCF -> IBCF-B: the conference URI is in network A's domain" \
	"$invite && ip.src == $scscf_b && ip.dst == $ibcf_b && sip.r-uri == \"$conference_uri\""
expect "200 OK reaches UE B1: the conference URI with isfocus in Contact, IBCF-B in Record-Route" \
	"$ok200 && ip.dst == $ue_b1_ip && $b1_dialog && sip.Contact contains \"<$conference_uri>\" && sip.Contact contains \"isfocus\" && sip.Record-Route contains \"ibcf.ims.mnc002\""
expect "BYE reaches UE B1: the conference ends when UE A1 leaves" \
	"sip.Method == \"BYE\" && ip.dst == $ue_b1_ip && $b1_dialog"
none "Contacts with isfocus in network B that name a node or a port" "$focus_naming_a_node"
pcap="$pcap_nni"
last=0
expect "INVITE IBCF-B -> IBCF-A to the conference URI" \
	"$invite && ip.src == $ibcf_b_nni && ip.dst == $ibcf_a_nni && sip.r-uri == \"$conference_uri\""
link_conference="sip.Call-ID == \"$(field sip.Call-ID | first_line)\""
expect "200 OK IBCF-A -> IBCF-B: the conference URI with isfocus in Contact, IBCF-A's external name alone in Record-Route" \
	"$ok200 && ip.src == $ibcf_a_nni && $link_conference && sip.Contact contains \"<$conference_uri>\" && sip.Contact contains \"isfocus\" && sip.Record-Route contains \"ibcf.nni.mnc001.example.net\" && count(sip.Record-Route) == 1"
expect "BYE IBCF-A -> IBCF-B: the focus ends UE B1's call" \
	"sip.Method == \"BYE\" && ip.src == $ibcf_a_nni && $link_conference"
none "Contacts with isfocus on the link that name a node or a port" "$focus_naming_a_node"
pcap="$pcap_a"
last=0
expect "INVITE IBCF-A -> I-CSCF to the conference URI" \
	"$invite && ip.src == $ibcf_a && ip.dst == $icscf && sip.r-uri == \"$conference_uri\""
# TS 23.228 5.4.12.3: the I-CSCF finds the AS that hosts the PSI by the
# NAPTR and SRV records of its subdomain (RFC 3263), not by the HSS.
expect "NAPTR query of the I-CSCF for conf.$home_domain" \
	"dns.flags.response == 0 && dns.qry.type == 35 && dns.qry.name == \"conf.$home_domain\" && ip.src == $icscf"
expect "SRV answer to the I-CSCF: _sip._udp.conf.$home_domain is the MMTel AS" \
	"dns.flags.response == 1 && dns.qry.type == 33 && dns.qry.name == \"_sip._udp.conf.$home_domain\" && dns.srv.target == \"mmtel.$home_domain\" && ip.dst == $icscf"
expect "INVITE I-CSCF -> MMTel AS to the conference URI" \
	"$invite && ip.src == $icscf && ip.dst == $mmtel && sip.r-uri == \"$conference_uri\""
expect "200 OK MMTel AS -> I-CSCF: the conference URI with isfocus in Contact" \
	"$ok200 && ip.src == $mmtel && ip.dst == $icscf && sip.Contact contains \"<$conference_uri>\" && sip.Contact contains \"isfocus\""
none "LIRs for the conference URI" "diameter.cmd.code == 302 && diameter.Public-Identity contains \"@conf.\""

echo "topology hiding"
# Over the whole captures, so for the short messages of both directions
# and the conference as much as for the calls. An address is looked for
# in the IP headers, as text anywhere in a frame, and in the Diameter
# frames as the value of an Address AVP too, such as the Host-IP-Address
# of a CER. The Address AVP is read where the dissector decodes it, never
# as octets anywhere in the frame: three octets such as ac:1c:00 turn up
# by chance in a TCP sequence number or a random value (RAND, AUTN, an
# identifier) about once in 16 million positions, so that a long capture
# fails on a leak that is not there. Host-IP-Address is the only Address
# AVP the nodes send; the other addresses in Diameter are text (the
# Origin-Host and Session-Id are covered by the text search above).
pcap="$pcap_b" none "addresses of network A in network B's capture" 'ip.addr == 172.28.0.0/24 || frame contains "172.28.0."'
pcap="$pcap_nni" none "addresses of network A on the link" 'ip.addr == 172.28.0.0/24 || frame contains "172.28.0."'
pcap="$pcap_b" none "addresses of network A in the Diameter of network B's capture" 'diameter.Host-IP-Address.IPv4 == 172.28.0.0/24'
pcap="$pcap_nni" none "addresses of network A in the Diameter of the link" 'diameter.Host-IP-Address.IPv4 == 172.28.0.0/24'
pcap="$pcap_a" none "addresses of network B in network A's capture" 'ip.addr == 172.28.1.0/24 || frame contains "172.28.1."'
pcap="$pcap_nni" none "addresses of network B on the link" 'ip.addr == 172.28.1.0/24 || frame contains "172.28.1."'
pcap="$pcap_a" none "addresses of network B in the Diameter of network A's capture" 'diameter.Host-IP-Address.IPv4 == 172.28.1.0/24'
pcap="$pcap_nni" none "addresses of network B in the Diameter of the link" 'diameter.Host-IP-Address.IPv4 == 172.28.1.0/24'
# The hosts that are not DEA-B got as far as their CERs, checked above.
pcap="$pcap_nni" none "Diameter on the link between other nodes than the two DEAs, but for the refused CERs" \
	"diameter && !(ip.addr == $dea_a_nni && ip.addr == $dea_b_nni) && !(diameter.cmd.code == 257 && $cer_hosts_on_link)"
# The DEAs pass the Diameter names of the nodes behind them on as they
# came: a relay does not change Origin-Host (RFC 6733 6.3), and the SRA
# names the IP-SM-GW of the recipient's network. So the names of the
# nodes are looked for in SIP and SDP, where the IBCFs hide them.
pcap="$pcap_b" none "node names of network A in the SIP and SDP of network B's capture" \
	"(sip || sdp) && frame matches \"[@/: <]$node_names\\\\.ims\\\\.mnc001\""
pcap="$pcap_nni" none "node names of network A in the SIP and SDP of the link" \
	"(sip || sdp) && frame matches \"[@/: <]$node_names\\\\.ims\\\\.mnc001\""
pcap="$pcap_a" none "node names of network B in the SIP and SDP of network A's capture" \
	"(sip || sdp) && frame matches \"[@/: <]$node_names\\\\.ims\\\\.mnc002\""
pcap="$pcap_nni" none "node names of network B in the SIP and SDP of the link" \
	"(sip || sdp) && frame matches \"[@/: <]$node_names\\\\.ims\\\\.mnc002\""

# The public identities of network A hold its users' numbers, so no
# identity made from an IMSI of network A leaves it. 001010 begins
# network A's test IMSIs: its private identities carry one, and so does
# the temporary public identity that a phone without an ISIM derives,
# which the operator bars (TS 23.228 E.3.1).
no_imsi_identity() {
	local where="$1" filter='sip && frame contains "sip:001010"' frames
	frames="$(tshark_fields "$filter" | awk NF | tr '\n' ' ')"
	if [ -z "$frames" ]; then
		echo "ok   no identity made from an IMSI of network A in $where"
		return
	fi
	echo "FAIL an identity made from an IMSI of network A is in $where, in frames ${frames% }:" \
		"$(tshark_fields "$filter" sip.r-uri sip.From sip.To sip.P-Asserted-Identity | first_line)"
	fail=1
}
pcap="$pcap_b" no_imsi_identity "network B's capture"
pcap="$pcap_nni" no_imsi_identity "the link"
# Nor in Diameter: the SRA and the TFR name the recipient by an MT
# Correlation ID, which begins with the same six digits as its IMSI and
# goes on with nine of its own (TS 23.040 3.2.7a), so the whole IMSIs
# are looked for. UE A1 and UE A2 are 001010000000001 and
# 001010000000002, UE B1 and UE B2 001020000000001 and 001020000000002.
imsis_a='diameter && (frame contains "001010000000001" || frame contains "001010000000002")'
imsis_b='diameter && (frame contains "001020000000001" || frame contains "001020000000002")'
pcap="$pcap_b" none "IMSIs of network A in the Diameter of network B's capture" "$imsis_a"
pcap="$pcap_nni" none "IMSIs of network A in the Diameter of the link" "$imsis_a"
pcap="$pcap_a" none "IMSIs of network B in the Diameter of network A's capture" "$imsis_b"
pcap="$pcap_nni" none "IMSIs of network B in the Diameter of the link" "$imsis_b"

# Every display filter that the guide shows its readers finds something
# in one of the three captures. The one that finds network A inside the
# captures of network B and of the link must find nothing there.
none_in="$pcap_b $pcap_nni" guide_filters docs/guide/en/interconnect.md "$pcap_a" "$pcap_b" "$pcap_nni"

# Wireshark warns of a command that its dictionary does not have, which
# Ready-For-SM is (scripts/e2e-sms.sh). A frame passes only where that
# warning is all that Wireshark says of it.
unknown_command='Unknown command, if you know what this is you can add it to dictionary.xml'
for pcap in "$pcap_a" "$pcap_b" "$pcap_nni"; do
	none "malformed SIP, SDP, DNS, Diameter or SMS packets in $pcap" \
		"(sip || sdp || dns || diameter || gsm_sms) && (_ws.malformed || (_ws.expert.severity >= warning && !(all _ws.expert.message == \"$unknown_command\")))"
done

if [ "$fail" -ne 0 ]; then
	c logs --no-color | grep -E '"level":"(WARN|ERROR)"' | tail -n 40
fi
exit "$fail"
