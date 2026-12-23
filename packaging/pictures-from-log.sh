#!/usr/bin/env bash
# Takes the pictures out of the log of the "safari" job (see
# .github/workflows/checks.yml), where each is printed as text.
#
#   gh api repos/OWNER/NAME/actions/jobs/JOB/logs > log.txt
#   bash packaging/pictures-from-log.sh log.txt some/folder
set -euo pipefail
log=$1
out=$2
mkdir -p "$out"
# GitHub puts the time and a space in front of every line.
sed -E 's/^\xef?\xbb?\xbf?[0-9T:.-]+Z //' "$log" | awk -v out="$out" '
  /^PICTURE look\/[A-Za-z0-9._\/-]+\.png$/ { name = substr($2, 6); gsub("/", "-", name); sub(/\.png$/, ".jpg", name); on = 1; next }
  /^END$/ && on { close(cmd); on = 0; cmd = ""; print name; next }
  on { if (cmd == "") cmd = "base64 -d > \"" out "/" name "\""; print | cmd }
'
