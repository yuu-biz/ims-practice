#!/usr/bin/env bash
# Check on the deployment of deploy/redundancy, after scripts/e2e-call.sh:
# a P-CSCF recreated under the same name and address goes on from what
# its earlier process left in the shared store.
#
# UE 1 is in a call with UE 2 when the P-CSCF is recreated. The new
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

# recreate_pcscf replaces the container of the P-CSCF and waits for the
# new process: for its Rx connection to the PCRF, and for its
# maintenance listener, which starts after the SIP ones.
pcscf_ready() {
	grep -q '"to":"I-Open (OKAY)"' <<<"$(docker compose logs --no-color pcscf 2>/dev/null)" &&
		[ -n "$(answered_sessions)" ]
}
recreate_pcscf() {
	docker compose up -d --no-deps --force-recreate pcscf
	if ! wait_for 120 pcscf_ready; then
		echo "FAIL the recreated P-CSCF was not ready within 120 s" >&2
		docker compose logs --no-color pcscf | tail -n 20 >&2
		exit 1
	fi
	renew_node pcscf
}

trap 'docker rm -f ims-practice-ue1-long ims-practice-ue2-long >/dev/null 2>&1 || true' EXIT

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
