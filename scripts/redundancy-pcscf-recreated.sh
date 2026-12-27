#!/usr/bin/env bash
# Check on the deployment of deploy/redundancy, after scripts/e2e-call.sh:
# a P-CSCF recreated under the same name and address goes on from what
# its earlier process left in the shared store.
#
# A UE that has registered and then sends nothing takes a call through the
# recreated P-CSCF: UE 2, registered with SIP Digest, and volte12, a UE on
# the EPC stub registered with IMS AKA. Neither sends a REGISTER between
# its registration and the call, and each call carries RTP in both
# directions.
#
# Then UE 1 is in a call with UE 2 when the P-CSCF is recreated. The new
# process counts that call among its answered sessions (TS 32.409
# 4.1.2.5, 4.1.2.7), passes its BYE on, and then no longer counts it.
#
# Compose reads the files of the project from COMPOSE_FILE, which must
# name deploy/redundancy/redundancy.yaml, as for the scenario before it.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/e2e-lib.sh
export MSYS_NO_PATHCONV=1

ue2=(--impi 001010000000002@ims.mnc001.mcc001.3gppnetwork.org
	--impu sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org --password test-password-2)
domain=ims.mnc001.mcc001.3gppnetwork.org
# The USIMs of the two VoLTE UEs, as in compose.yaml and hss.yaml.
volte10=(-epc http://172.28.0.80:8080 -impi "001010000000010@$domain" -impu "sip:001010000000010@$domain"
	-k 465b5ce8b199b49faa5f0a2ee238a6bc -opc cd63cb71954a9f4e48a5994e37a02baf)
volte12=(-epc http://172.28.0.80:8080 -impi "001010000000012@$domain" -impu "sip:001010000000012@$domain"
	-k fec86ba6eb707ed08905757b1bb44b8f -opc 1006020f0a478bf6b699f15c062e42b3)
pcscf=172.28.0.40
agw=172.28.0.50
fail=0
mkdir -p e2e-out
remember_nodes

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

trap 'docker rm -f ims-practice-ue2-idle ims-practice-volte12-idle ims-practice-ue1-long ims-practice-ue2-long >/dev/null 2>&1 || true' EXIT

pcap="$(docker compose exec -T capture sh -c 'ls -t /captures/ims-*.pcap | head -n 1' | tr -d '\r')"
echo "reading $pcap"
# Some RTP flows before tshark has seen its SDP.
tshark_options=(-o rtp.heuristic_rtp:TRUE)

# called_after_recreation CALLEE IP CALLER-IP reads the call to
# the UE CALLEE at IP out of the capture: the frames after $registered,
# the last frame of before the P-CSCF was recreated.
called_after_recreation() {
	local callee="$1" ip="$2" caller="$3"
	await "the BYE to $callee" "frame.number > $registered && sip.Method == \"BYE\" && ip.src == $pcscf && ip.dst == $ip"
	last="$registered"
	expect "INVITE P-CSCF -> $callee" "sip.Method == \"INVITE\" && ip.src == $pcscf && ip.dst == $ip"
	expect "200 OK to the INVITE from $callee" "sip.Status-Code == 200 && sip.CSeq.method == \"INVITE\" && ip.src == $ip && ip.dst == $pcscf"
	mark
	expect "RTP $callee -> relay" "rtp && !icmp && ip.src == $ip && ip.dst == $agw"
	back
	expect "RTP relay -> $callee" "rtp && !icmp && ip.src == $agw && ip.dst == $ip"
	back
	expect "RTP relay -> the caller" "rtp && !icmp && ip.src == $agw && ip.dst == $caller"
	back
	expect "BYE P-CSCF -> $callee" "sip.Method == \"BYE\" && ip.src == $pcscf && ip.dst == $ip"
	# The UE deregisters once the call has ended, with a REGISTER of its
	# own, so the frames up to the BYE are the ones to look at.
	none "REGISTER from $callee between its registration and the end of the call" \
		"frame.number > $registered && frame.number <= $last && sip.Method == \"REGISTER\" && ip.src == $ip"
}

echo "UEs that have registered take a call through the recreated P-CSCF"
docker compose run --no-deps -d --name ims-practice-ue2-idle ue2 answer "${ue2[@]}" --ring 500ms --tone 4s >/dev/null
docker compose run --no-deps -d --name ims-practice-volte12-idle volte12 answer "${volte12[@]}" --ring 500ms --tone 4s >/dev/null
# The NOTIFY of the subscription to its own registration state is the
# last the network has for a UE that does nothing.
for ue in ue2 volte12; do
	wait_log "ims-practice-$ue-idle" '"msg":"waiting for a call"' || fail=1
	wait_log "ims-practice-$ue-idle" '"msg":"reg event"' || fail=1
done
registered="$(tshark_fields "frame" | tail -n 1)"
recreate_pcscf
if docker compose run --no-deps --rm ue call --tone 3s tel:+12025550102 >e2e-out/ue1-to-idle.log 2>&1 &&
	[ "$(ended ims-practice-ue2-idle)" = 0 ]; then
	echo "ok   UE 1 called UE 2, registered with SIP Digest before the P-CSCF was recreated"
else
	echo "FAIL the call to UE 2: $(grep -E '"msg":"(call progress|ue failed)"' e2e-out/ue1-to-idle.log | tail -n 3)"
	fail=1
fi
if docker compose run --no-deps --rm volte10 call "${volte10[@]}" --tone 3s tel:+12025550112 >e2e-out/volte10-to-idle.log 2>&1 &&
	[ "$(ended ims-practice-volte12-idle)" = 0 ]; then
	echo "ok   volte10 called volte12, registered with IMS AKA before the P-CSCF was recreated"
else
	echo "FAIL the call to volte12: $(grep -E '"msg":"(call progress|ue failed)"' e2e-out/volte10-to-idle.log | tail -n 3)"
	fail=1
fi
called_after_recreation "UE 2" 172.28.0.101 172.28.0.100
called_after_recreation volte12 172.28.0.121 172.28.0.120

echo "the P-CSCF is recreated in the middle of a call"
# The scenario before this one may leave a session: the P-CSCF discards
# the BYE to a softphone whose 200 (OK) names another contact than the
# one it registered, so that dialog stays in the store. What counts here
# is what this call adds and takes away.
before="$(answered_sessions)"
if ! [[ "$before" =~ ^[0-9]+$ ]]; then
	echo "FAIL ims_answered_sessions of the P-CSCF is \"$before\" before the call, want a number"
	exit 1
fi
echo "ims_answered_sessions of the P-CSCF is $before before the call"
docker compose run --no-deps -d --name ims-practice-ue2-long ue2 answer "${ue2[@]}" --ring 500ms --tone 75s >/dev/null
wait_log ims-practice-ue2-long '"msg":"waiting for a call"' || fail=1
# UE 1 ends the call when its tone is over, which leaves the P-CSCF the
# time to be recreated before the BYE.
docker compose run --no-deps -d --name ims-practice-ue1-long ue call --tone 60s tel:+12025550102 >/dev/null
wait_log ims-practice-ue1-long '"msg":"call answered"' || fail=1
# Both UEs are behind this P-CSCF, so the call is two sessions of it.
want_sessions $((before + 2)) "during the call"
recreate_pcscf
want_sessions $((before + 2)) "during the call, once the P-CSCF is recreated"
if [ "$(ended ims-practice-ue1-long)" = 0 ] && [ "$(ended ims-practice-ue2-long)" = 0 ]; then
	echo "ok   the BYE of UE 1 ended the call through the recreated P-CSCF"
else
	echo "FAIL the call did not end as it should:"
	tail -n 5 e2e-out/ims-practice-ue1-long.log e2e-out/ims-practice-ue2-long.log
	fail=1
fi
want_sessions "$before" "after the call"

same_nodes
if [ "$fail" -ne 0 ]; then
	docker compose logs --no-color pcscf | grep -E '"level":"(WARN|ERROR)"' | tail -n 40 || true
fi
exit "$fail"
