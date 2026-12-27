#!/usr/bin/env bash
# Check on the deployment of compose.yaml, after scripts/e2e-call.sh: a
# P-CSCF that keeps its state in its process loses the registrations with
# it. The S-CSCF still has UE 2 registered after the P-CSCF is recreated,
# so a call to UE 2 reaches the P-CSCF, which answers it 480 (Temporarily
# Unavailable). The call goes through again once UE 2 has registered
# again.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/e2e-lib.sh
export MSYS_NO_PATHCONV=1

domain=ims.mnc001.mcc001.3gppnetwork.org
ue2=(--impi "001010000000002@$domain" --impu "sip:+12025550102@$domain" --password test-password-2)
pcscf=172.28.0.40
scscf=172.28.0.30
ue2ip=172.28.0.101
fail=0
mkdir -p e2e-out
remember_nodes
pcap="$(docker compose exec -T capture sh -c 'ls -t /captures/ims-*.pcap | head -n 1' | tr -d '\r')"
echo "reading $pcap"
trap 'docker rm -f ims-practice-ue2-lost ims-practice-ue2-again >/dev/null 2>&1 || true' EXIT

docker compose run --no-deps -d --name ims-practice-ue2-lost ue2 answer "${ue2[@]}" --ring 500ms --tone 3s >/dev/null
wait_log ims-practice-ue2-lost '"msg":"waiting for a call"' || fail=1
wait_log ims-practice-ue2-lost '"msg":"reg event"' || fail=1
registered="$(tshark_fields "frame" | tail -n 1)"
recreate_pcscf

# The UE exits 1 when the call fails, which is expected here.
out="$(docker compose run --no-deps --rm ue call tel:+12025550102 2>/dev/null || true)"
if grep -q '"call failed: 480 ' <<<"$out"; then
	echo "ok   the call to UE 2 failed with 480 once the P-CSCF was recreated"
else
	echo "FAIL the call to UE 2, want 480: $(grep -E '"msg":"(call progress|call answered|ue failed)"' <<<"$out" | tail -n 3)"
	fail=1
fi
await "the 480 to UE 1" "frame.number > $registered && sip.Status-Code == 480 && ip.dst == 172.28.0.100"
last="$registered"
expect "INVITE S-CSCF -> P-CSCF for UE 2" "sip.Method == \"INVITE\" && ip.src == $scscf && ip.dst == $pcscf && sip.P-Called-Party-ID"
expect "480 P-CSCF -> S-CSCF" "sip.Status-Code == 480 && sip.CSeq.method == \"INVITE\" && ip.src == $pcscf && ip.dst == $scscf"
none "INVITE to UE 2" "frame.number > $registered && sip.Method == \"INVITE\" && ip.dst == $ue2ip"

# A new registration of UE 2 gives the P-CSCF its IP association back.
docker rm -f ims-practice-ue2-lost >/dev/null
docker compose run --no-deps -d --name ims-practice-ue2-again ue2 answer "${ue2[@]}" --ring 500ms --tone 3s >/dev/null
wait_log ims-practice-ue2-again '"msg":"waiting for a call"' || fail=1
if docker compose run --no-deps --rm ue call --tone 2s tel:+12025550102 >e2e-out/ue1-to-ue2-again.log 2>&1 &&
	[ "$(ended ims-practice-ue2-again)" = 0 ]; then
	echo "ok   UE 1 called UE 2 once UE 2 had registered again"
else
	echo "FAIL the call to UE 2 after it registered again: $(grep -E '"msg":"(call progress|ue failed)"' e2e-out/ue1-to-ue2-again.log | tail -n 3)"
	fail=1
fi

same_nodes
exit "$fail"
