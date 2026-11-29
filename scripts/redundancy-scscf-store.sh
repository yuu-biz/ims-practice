#!/usr/bin/env bash
# Check on the deployment of deploy/redundancy, after
# scripts/e2e-registration.sh: the S-CSCF keeps its registrations in the
# shared store. Without this check the scenario would also pass with
# every role on the memory of its own process, which is what a node does
# when it reads no store section.
#
# Compose reads the files of the project from COMPOSE_FILE, which must
# name deploy/redundancy/redundancy.yaml, as for the scenario before it.
set -e
cd "$(dirname "$0")/.."

# A UE that stays registered, so that the registration is in the store
# while valkey-cli looks for it: the scenario before leaves its own UE
# deregistered.
docker compose run --no-deps -d --name ims-practice-ue-store ue register >/dev/null
registered=
for i in $(seq 1 30); do
  if grep -q '"msg":"registered"' <<<"$(docker logs ims-practice-ue-store 2>/dev/null)"; then
    registered=yes
    break
  fi
  sleep 1
done
if [ -z "$registered" ]; then
  echo "the UE did not register within 30 s"
  docker logs ims-practice-ue-store
  docker rm -f ims-practice-ue-store >/dev/null
  exit 1
fi
keys="$(docker compose exec -T valkey valkey-cli --scan --pattern 'ims:*' | tr -d '\r' | sort)"
docker rm -f ims-practice-ue-store >/dev/null
echo "$keys"
impi=001010000000001@ims.mnc001.mcc001.3gppnetwork.org
grep -Fqx "ims:scscf:registration:$impi" <<<"$keys" ||
  { echo "no registration of $impi in the store"; exit 1; }
