#!/bin/bash
# watchrun.sh <commit> : follows GitHub's run for a commit until every job
# has ended, and prints how each one went. A Mac job that GitHub could not
# find a machine for ends within a minute or so without a single step; such
# a job is asked for again (at most 25 times).
R=repos/Matiaspnyhus/Local-media-project; asked=0
for i in $(seq 1 60); do ID=$(gh api "$R/actions/runs?head_sha=$1&per_page=1" --jq '.workflow_runs[0].id // empty' 2>/dev/null); [ -n "$ID" ] && break; sleep 10; done
[ -n "$ID" ] || { echo "no run for $1"; exit 1; }
echo "run $ID"
while :; do
  J=$(gh api "$R/actions/runs/$ID/jobs?per_page=50" 2>/dev/null) || { sleep 60; continue; }
  if [ "$(echo "$J" | python3 -c 'import json,sys; d=json.load(sys.stdin)["jobs"]; print(sum(j["status"]!="completed" for j in d) if d else 1)')" = 0 ]; then
    # Jobs that never got a machine: failed with no steps run.
    N=$(echo "$J" | python3 -c 'import json,sys
for j in json.load(sys.stdin)["jobs"]:
    if j["conclusion"] in ("failure","cancelled") and not j.get("steps") and "macos" in " ".join(j.get("labels") or []): print(j["id"])')
    if [ -n "$N" ] && [ $asked -lt 25 ]; then
      asked=$((asked+1)); for j in $N; do gh api -X POST "$R/actions/jobs/$j/rerun" >/dev/null 2>&1; sleep 5; done; sleep 90; continue
    fi
    echo "$J" | python3 -c 'import json,sys
for j in json.load(sys.stdin)["jobs"]:
    bad=[s["name"] for s in j.get("steps") or [] if s["conclusion"] not in ("success","skipped",None)]
    print(j["id"], j["name"], j["conclusion"], "failed at: "+"; ".join(bad) if bad else "")'
    echo "asked again $asked times"; exit 0
  fi
  sleep 60
done
