#!/usr/bin/env bash
# Check on the deployment of deploy/redundancy, after scripts/e2e-mrf.sh:
# the MRFC and the MRFP keep their state in the shared store. Without
# this check the scenario would also pass with the MRFC and the MRFP on
# the memory of their own processes. The capture holds what the nodes
# ask of the store (172.28.0.5): the MRFC writes the media of each
# conference under ims:mrfc:conference:, and the MRFP each context of
# an announcement or a conference under ims:agw:<relay>:context:.
#
# Compose reads the files of the project from COMPOSE_FILE, which must
# name deploy/redundancy/redundancy.yaml, as for the scenario before it.
set -e
cd "$(dirname "$0")/.."

pcap="$(docker compose exec -T capture sh -c 'ls -t /captures/ims-*.pcap | head -n 1' | tr -d '\r')"
asked() {
  docker compose exec -T capture tshark -r "$pcap" \
    -Y "ip.src == $1 && ip.dst == 172.28.0.5 && tcp.dstport == 6379 && frame contains \"$2\"" | tr -d '\r' | grep -c . || true
}
mrfc="$(asked 172.28.0.85 ims:mrfc:conference:)"
mrfp="$(asked 172.28.0.86 :context:)"
echo "segments to the store about a conference from the MRFC: $mrfc, about a context from the MRFP: $mrfp"
[ "$mrfc" -gt 0 ] || { echo "the MRFC never asked the store about a conference"; exit 1; }
[ "$mrfp" -gt 0 ] || { echo "the MRFP never asked the store about a context"; exit 1; }
