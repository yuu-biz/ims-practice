#!/bin/bash
# Runs one heavy job (a render or an encode) under the lock that the two
# production sessions on this machine share. Lock and guard locations
# come from the environment so that no machine path is kept in git:
#   IMS_COORD_DIR  shared lock directory, the same one both sessions use
#   IMS_GUARD      path to resource_guard.py
#   IMS_NODE       path to node.exe (not a shim or .cmd: the guard starts it without a shell)
#   IMS_LOCK_OWNER who holds the lock, as the other sessions see it (default video)
#   IMS_LOCK_RESOURCE the resource name agreed with them (default gpu0)
#   IMS_JOB_LOG    where each job's start, end and exit code are appended (default out/resource_jobs.tsv)
# Usage: tools/locked.sh <job-id> <wait-seconds> <node script> [args...]
set -euo pipefail
job=$1; wait=$2; shift 2
: "${IMS_COORD_DIR:?set IMS_COORD_DIR}" "${IMS_GUARD:?set IMS_GUARD}" "${IMS_NODE:?set IMS_NODE}"
start=$(date -Iseconds)
set +e
python -I "$IMS_GUARD" --coord-dir "$IMS_COORD_DIR" --resource "${IMS_LOCK_RESOURCE:-gpu0}" --owner "${IMS_LOCK_OWNER:-video}" --job-id "$job" \
  --wait-seconds "$wait" --foreground-only -- "$IMS_NODE" "$@"
code=$?
set -e
printf '%s\t%s\t%s\t%s\n' "$job" "$start" "$(date -Iseconds)" "$code" >> "${IMS_JOB_LOG:-out/resource_jobs.tsv}"
exit $code
